package otherapps

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
)

// Orca's SQLite stores (read from its source at v1.4.329, 2026-12-31).
//
// profiles/<profile>/profile-state.db, schema 3, holds what orca-data.json
// held, one row per top-level key ("domain") of it
// (src/main/persistence/profile-state/database/profile-state-database-schema.ts):
//
//   - profile_state_documents: domain, payload (the key's JSON), revision;
//   - profile_state_document_parts: the large maps split one row per entry,
//     part_key being the JSON array of the keys leading to it, in order of
//     ordinal. They are the domain's value only while
//     profile_state_document_parts_meta.legacy_revision equals the document's
//     revision (document-parts/profile-state-document-parts.ts); else an older
//     Orca wrote the document since, and the document is.
//
// Only the domains orcaFile names are queried, so Orca's settings, with their
// environment values and cookie, are not even read from the disk's pages into
// a value here; within workspaceSession only the two maps orcaWorkspace
// decodes.
//
// agent-session-domain.db, beside the profiles, holds Orca's own chats
// (src/shared/agent-session/lifecycle/agent-session-record.ts). A chat can go
// on from one agent to another: its providerHandleChain is each agent
// conversation it has been, in order, and pastConversations those it left.
// Every one of them is a session in that agent's own files, so each is
// attributed to Orca and carries the chat's name; only the last is what the
// chat's tab shows.

const (
	orcaProfileDB = "profile-state.db"
	orcaChatsDB   = "agent-session-domain.db"
	// maxOrcaChats bounds the chats read, newest first.
	maxOrcaChats = 5000
)

func readOrcaProfileDB(path string, st *orcaState) map[string]orcaWorktree {
	name := "Orca's " + filepath.Base(path)
	db, err := openReadOnly(path)
	if err != nil {
		st.problems = append(st.problems, name+": could not be opened")
		return nil
	}
	defer db.Close()
	domain := func(d string, keys ...string) json.RawMessage {
		raw, err := orcaDomain(db, d, keys)
		if err != nil {
			st.problems = append(st.problems, name+": its "+d+" could not be read")
			return nil
		}
		return raw
	}
	var n int
	ctx, cancel := queryCtx()
	defer cancel()
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM profile_state_documents`).Scan(&n); err != nil {
		st.problems = append(st.problems, name+": not in a format Caprock knows")
		return nil
	}
	return readOrcaState(name, orcaFile{
		WorkspaceSession: domain("workspaceSession", "tabsByWorktree", "sleepingAgentSessionsByPaneKey"),
		WorktreeMeta:     domain("worktreeMeta"),
		LivePty:          domain("claudeLivePtySessionIds"),
		Repos:            domain("repos"),
		Projects:         domain("projects"),
	}, st)
}

// orcaDomain is one domain's JSON, nil when Orca has none. With keys, only
// those keys of a split domain are read.
func orcaDomain(db *sql.DB, domain string, keys []string) (json.RawMessage, error) {
	ctx, cancel := queryCtx()
	defer cancel()
	// Both reads in one transaction: Orca may be saving meanwhile.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var revision int64
	switch err := tx.QueryRowContext(ctx, `SELECT revision FROM profile_state_documents WHERE domain = ?`, domain).Scan(&revision); {
	case err == sql.ErrNoRows:
		return nil, nil
	case err != nil:
		return nil, err
	}
	// An Orca from before the split has no parts tables.
	var tables, split int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'
		AND name IN ('profile_state_document_parts', 'profile_state_document_parts_meta')`).Scan(&tables); err != nil {
		return nil, err
	}
	if tables == 2 {
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM profile_state_document_parts_meta
			WHERE domain = ? AND legacy_revision = ?`, domain, revision).Scan(&split); err != nil {
			return nil, err
		}
	}
	if split == 0 {
		var payload string
		err := tx.QueryRowContext(ctx, `SELECT payload FROM profile_state_documents WHERE domain = ? AND length(payload) <= ?`, domain, maxOrcaFile).Scan(&payload)
		return json.RawMessage(payload), err
	}
	q := `SELECT part_key, payload FROM profile_state_document_parts WHERE domain = ?`
	args := []any{domain}
	if len(keys) > 0 {
		q += ` AND json_extract(part_key, '$[0]') IN (?` + strings.Repeat(", ?", len(keys)-1) + `)`
		for _, k := range keys {
			args = append(args, k)
		}
	}
	rows, err := tx.QueryContext(ctx, q+` ORDER BY ordinal`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	root := map[string]any{}
	for rows.Next() {
		var key, payload string
		if err := rows.Scan(&key, &payload); err != nil {
			return nil, err
		}
		var path []string
		if err := json.Unmarshal([]byte(key), &path); err != nil {
			return nil, err
		}
		if len(path) == 0 { // the whole value in one part
			return json.RawMessage(payload), rows.Err()
		}
		at := root
		for _, k := range path[:len(path)-1] {
			next, ok := at[k].(map[string]any)
			if !ok {
				next = map[string]any{}
				at[k] = next
			}
			at = next
		}
		at[path[len(path)-1]] = json.RawMessage(payload)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return json.Marshal(root)
}

// orcaChatRow is the part of a chat's record read: never its launch
// arguments, options or account.
type orcaChatRow struct {
	Chain []struct {
		Handle struct {
			NativeID  string `json:"nativeId"`
			SessionID string `json:"sessionId"` // Claude Code's
			ThreadID  string `json:"threadId"`  // Codex's
		} `json:"handle"`
	}
	Past []struct {
		NativeID string `json:"nativeId"`
	}
}

func readOrcaChats(path string, wts map[string]orcaWorktree, st *orcaState) {
	name := "Orca's " + filepath.Base(path)
	db, err := openReadOnly(path)
	if err != nil {
		st.problems = append(st.problems, name+": could not be opened")
		return
	}
	defer db.Close()
	ctx, cancel := queryCtx()
	defer cancel()
	// A chat the user deleted keeps its record under a mark until Orca
	// clears it. Chats on another host are not in this computer's files.
	rows, err := db.QueryContext(ctx, `SELECT
			COALESCE(json_extract(r.record_json, '$.providerHandleChain'), '[]'),
			COALESCE(json_extract(r.record_json, '$.pastConversations'), '[]'),
			COALESCE(json_extract(r.record_json, '$.conversationName'), ''),
			COALESCE(json_extract(r.record_json, '$.location.workspaceId'), ''),
			COALESCE(json_extract(r.record_json, '$.lease.claimStatus'), '') = 'live',
			(SELECT MIN(t.position) FROM agent_session_tabs t WHERE t.session_id = r.session_id)
		FROM agent_session_records r
		WHERE json_valid(r.record_json)
		  AND COALESCE(json_extract(r.record_json, '$.location.executionHostId'), 'local') = 'local'
		  AND NOT EXISTS (SELECT 1 FROM agent_session_store_meta m WHERE m.key = 'journal.forgotten-chat:' || r.session_id)
		ORDER BY json_extract(r.record_json, '$.updatedAt') DESC, r.session_id LIMIT ?`, maxOrcaChats)
	if err != nil {
		st.problems = append(st.problems, name+": not in a format Caprock knows")
		return
	}
	defer rows.Close()
	// Chats come after the terminal tabs, in their own order.
	base := 0
	for _, t := range st.tabs {
		base = max(base, t.order+1)
	}
	n := 0
	for rows.Next() {
		var chain, past, title, workspace string
		var live bool
		var position sql.NullInt64
		if rows.Scan(&chain, &past, &title, &workspace, &live, &position) != nil {
			continue
		}
		var c orcaChatRow
		if json.Unmarshal([]byte(chain), &c.Chain) != nil || json.Unmarshal([]byte(past), &c.Past) != nil {
			n++
			continue
		}
		w := wts[workspace]
		tab := orcaTab{name: strings.TrimSpace(title), group: w.DisplayName, groupID: workspace, archived: w.IsArchived, closed: true, order: base}
		if tab.group == "" && strings.Contains(workspace, "::") {
			tab.group = filepath.Base(worktreePath(workspace))
		}
		add := func(id string, t orcaTab) {
			if id == "" {
				return
			}
			st.sessions[id] = struct{}{}
			if have, ok := st.tabs[id]; !ok || have.closed && !t.closed {
				st.tabs[id] = t
			}
		}
		for _, p := range c.Past {
			add(p.NativeID, tab)
		}
		for i, l := range c.Chain {
			id := firstNonEmpty(l.Handle.NativeID, l.Handle.SessionID, l.Handle.ThreadID)
			t := tab
			if i == len(c.Chain)-1 {
				if position.Valid {
					t.closed, t.order = false, base+int(position.Int64)
				}
				if live && id != "" {
					st.live[id] = struct{}{}
				}
			}
			add(id, t)
		}
	}
	if rows.Err() != nil || n > 0 {
		st.problems = append(st.problems, name+": some of its chats are in a format Caprock does not know")
	}
}

// OrcaChatFolders is the folder each agent conversation of Orca's own chats
// on this computer runs in, by the agent's conversation id.
func OrcaChatFolders(env Env) map[string]string {
	out := map[string]string{}
	for _, dir := range OrcaDirs(env) {
		if exists(dir, orcaChatsDB) {
			orcaChatFolders(filepath.Join(dir, orcaChatsDB), out)
		}
	}
	return out
}

func orcaChatFolders(path string, out map[string]string) {
	db, err := openReadOnly(path)
	if err != nil {
		return
	}
	defer db.Close()
	ctx, cancel := queryCtx()
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT
			COALESCE(json_extract(record_json, '$.providerHandleChain'), '[]'),
			COALESCE(json_extract(record_json, '$.launchDirectory'), ''),
			COALESCE(json_extract(record_json, '$.location.workspaceId'), '')
		FROM agent_session_records
		WHERE json_valid(record_json)
		  AND COALESCE(json_extract(record_json, '$.location.executionHostId'), 'local') = 'local'
		ORDER BY json_extract(record_json, '$.updatedAt') DESC LIMIT ?`, maxOrcaChats)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var chain, folder, workspace string
		if rows.Scan(&chain, &folder, &workspace) != nil {
			continue
		}
		if folder == "" && strings.Contains(workspace, "::") {
			folder = worktreePath(workspace)
		}
		var c orcaChatRow
		if folder == "" || json.Unmarshal([]byte(chain), &c.Chain) != nil {
			continue
		}
		for _, l := range c.Chain {
			if id := firstNonEmpty(l.Handle.NativeID, l.Handle.SessionID, l.Handle.ThreadID); id != "" && out[id] == "" {
				out[id] = folder
			}
		}
	}
	_ = rows.Err() // what was read stands
}
