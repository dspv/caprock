package otherapps

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// orcaProfileTables are Orca's own statements (profile-state-database-schema.ts,
// v1.4.329), without its automation tables.
var orcaProfileTables = []string{
	`CREATE TABLE profile_state_meta (key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL)`,
	`CREATE TABLE profile_state_documents (domain TEXT PRIMARY KEY NOT NULL, payload TEXT NOT NULL,
		domain_version INTEGER NOT NULL, revision INTEGER NOT NULL, updated_at INTEGER NOT NULL, content_hash TEXT NOT NULL)`,
	`CREATE TABLE profile_state_document_parts_meta (domain TEXT PRIMARY KEY NOT NULL, domain_version INTEGER NOT NULL,
		revision INTEGER NOT NULL, updated_at INTEGER NOT NULL, content_hash TEXT NOT NULL, legacy_revision INTEGER)`,
	`CREATE TABLE profile_state_document_parts (domain TEXT NOT NULL, part_key TEXT NOT NULL, ordinal INTEGER NOT NULL,
		payload TEXT NOT NULL, content_hash TEXT NOT NULL, PRIMARY KEY (domain, part_key))`,
}

var orcaChatTables = []string{
	`CREATE TABLE agent_session_records (session_id TEXT PRIMARY KEY, record_json TEXT NOT NULL)`,
	`CREATE TABLE agent_session_tabs (tab_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, position INTEGER NOT NULL)`,
	`CREATE TABLE agent_session_store_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
}

func js(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "'", "''")
}

func document(domain, payload string, revision string) string {
	return `INSERT INTO profile_state_documents VALUES ('` + domain + `', '` + payload + `', 1, ` + revision + `, 0, '')`
}

// orcaSQLiteHome is a Windows home with an Orca that keeps its state in
// SQLite, the stale JSON it imported still beside it.
func orcaSQLiteHome(t *testing.T) (Env, string) {
	t.Helper()
	home := t.TempDir()
	orca := filepath.Join(home, "AppData", "Roaming", "orca")
	profile := filepath.Join(orca, "profiles", "local-default")
	wt := filepath.Join(home, "orca", "workspaces", "lantern", "otter")
	repo := filepath.Join(home, "dev", "lantern")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(profile, "orca-data.json"), `{"workspaceSession":{"tabsByWorktree":{"r::/x":[{"id":"t","aiVaultTitle":{"sessionId":"stale-1","title":"Old"}}]}}}`)
	tabs := js(t, []any{map[string]any{"id": "tab-1", "worktreeId": "repo-1::" + wt, "customTitle": "Fix the lamp", "isPinned": true, "aiVaultTitle": map[string]any{"sessionId": "term-1", "title": "auto"}}})
	sleeping := js(t, map[string]any{"tabId": "tab-1", "providerSession": map[string]any{"id": "term-2"}, "launchConfig": map[string]any{"agentEnv": map[string]any{"SECRET": "ENV-SHOULD-NEVER-SHOW"}}})
	part := func(domain string, ordinal string, payload string, key ...string) string {
		return `INSERT INTO profile_state_document_parts VALUES ('` + domain + `', '` + js(t, key) + `', ` + ordinal + `, '` + payload + `', '')`
	}
	sqliteFile(t, filepath.Join(profile, orcaProfileDB), append(append([]string{}, orcaProfileTables...),
		document("settings", js(t, map[string]any{"opencodeSessionCookie": "COOKIE-SHOULD-NEVER-SHOW"}), "7"),
		document("repos", js(t, []any{map[string]any{"id": "repo-1", "path": repo, "displayName": "lantern", "kind": "git"}}), "3"),
		document("projects", js(t, []any{map[string]any{"displayName": "Lantern works", "sourceRepoIds": []string{"repo-1"}}}), "3"),
		// Split, and current: the document row's own payload is old.
		document("workspaceSession", `{"tabsByWorktree":{}}`, "7"),
		`INSERT INTO profile_state_document_parts_meta VALUES ('workspaceSession', 1, 7, 0, '', 7)`,
		part("workspaceSession", "1", `"repo-1"`, "activeRepoId"),
		part("workspaceSession", "2", tabs, "tabsByWorktree", "repo-1::"+wt),
		part("workspaceSession", "3", sleeping, "sleepingAgentSessionsByPaneKey", "pane-1"),
		// Split, but an older Orca wrote the document since: the document wins.
		document("worktreeMeta", js(t, map[string]any{"repo-1::" + wt: map[string]any{"displayName": "otter", "orcaCreatedAt": 1790000000000}}), "9"),
		`INSERT INTO profile_state_document_parts_meta VALUES ('worktreeMeta', 1, 4, 0, '', 4)`,
		part("worktreeMeta", "1", `{"displayName":"gone"}`, "repo-1::/gone"),
	)...)
	record := func(id, name, host string, updated int, chain ...any) string {
		links := []any{}
		for _, h := range chain {
			links = append(links, map[string]any{"handle": h})
		}
		return `INSERT INTO agent_session_records VALUES ('` + id + `', '` + js(t, map[string]any{
			"sessionId": id, "conversationName": name, "updatedAt": updated, "providerHandleChain": links,
			"pastConversations": []any{map[string]any{"provider": "codex", "nativeId": id + "-past"}},
			"location":          map[string]any{"executionHostId": host, "workspaceId": "repo-1::" + wt},
			"launchArgs":        []string{"ARG-SHOULD-NEVER-SHOW"},
		}) + `')`
	}
	sqliteFile(t, filepath.Join(orca, orcaChatsDB), append(append([]string{}, orcaChatTables...),
		record("chat-1", "Rename the otter", "local", 5,
			map[string]any{"provider": "codex", "threadId": "chat-codex"},
			map[string]any{"provider": "claude", "sessionId": "chat-claude", "leafUuid": nil},
			map[string]any{"transport": "acp", "agent": "antigravity", "nativeId": "chat-agy"}),
		record("chat-2", "Elsewhere", "ssh:box", 4, map[string]any{"provider": "codex", "threadId": "remote-1"}),
		record("chat-3", "Deleted", "local", 3, map[string]any{"provider": "codex", "threadId": "deleted-1"}),
		`INSERT INTO agent_session_tabs VALUES ('ct-1', 'chat-1', 0)`,
		`INSERT INTO agent_session_store_meta VALUES ('journal.forgotten-chat:chat-3', '1')`,
	)...)
	var rows []Row
	for _, r := range [][2]string{{"term-1", "claude"}, {"term-2", "codex"}, {"chat-codex", "codex"}, {"chat-claude", "claude"}, {"chat-1-past", "codex"}, {"remote-1", "codex"}, {"deleted-1", "codex"}, {"stale-1", "claude"}} {
		rows = append(rows, Row{SessionID: r[0], Agent: r[1], Cwd: "/w/x", Status: "ended", LastEventAt: ms(time.Hour)})
	}
	rows = append(rows, Row{SessionID: "in-worktree", Agent: "codex", Cwd: wt, Status: "ended", LastEventAt: ms(time.Hour)})
	return Env{Home: home, GOOS: "windows", Now: now, Rows: rows}, orca
}

func TestOrcaSQLite(t *testing.T) {
	env, _ := orcaSQLiteHome(t)
	rep := Scan(env)
	o := source(t, rep, Orca)
	// The two terminal sessions, the chat's three conversations Caprock holds
	// and the one in Orca's worktree; not the remote, deleted or stale ones.
	if o.Sessions != 6 || len(o.Problems) != 0 {
		t.Fatalf("Orca: %d sessions, problems %v; want 6 and none", o.Sessions, o.Problems)
	}
	if o.NotRead != 1 { // chat-agy
		t.Errorf("not read %d, want 1", o.NotRead)
	}
	names := map[string]string{}
	for _, n := range rep.Names {
		names[n.SessionID] = n.Name
	}
	for id, want := range map[string]string{"term-1": "Fix the lamp", "chat-codex": "Rename the otter", "chat-claude": "Rename the otter", "chat-1-past": "Rename the otter", "stale-1": ""} {
		if names[id] != want {
			t.Errorf("%s is named %q, want %q", id, names[id], want)
		}
	}
	// The chat is on its third agent, which Caprock does not hold here, so
	// only the terminal tab's sessions are open.
	var open []string
	for _, s := range rep.Open {
		open = append(open, s.SessionID)
		if s.Group != "otter" {
			t.Errorf("%s is in %q, want otter", s.SessionID, s.Group)
		}
	}
	if strings.Join(open, " ") != "term-1 term-2" && strings.Join(open, " ") != "term-2 term-1" {
		t.Errorf("open: %v", open)
	}
	if len(rep.Projects) != 1 || rep.Projects[0].Name != "Lantern works" {
		t.Errorf("projects: %+v", rep.Projects)
	}
	b, _ := json.Marshal(rep)
	if strings.Contains(string(b), "SHOULD-NEVER-SHOW") {
		t.Error("a secret reached the report")
	}
}

// The last conversation of a chat is the one its tab shows.
func TestOrcaChatOpenIsItsLastConversation(t *testing.T) {
	env, _ := orcaSQLiteHome(t)
	env.Rows = append(env.Rows, Row{SessionID: "chat-agy", Agent: "codex", Cwd: "/w/x", Status: "ended", LastEventAt: ms(time.Hour)})
	rep := Scan(env)
	n := 0
	for _, s := range rep.Open {
		if strings.HasPrefix(s.SessionID, "chat-") {
			n++
			if s.SessionID != "chat-agy" {
				t.Errorf("%s is open", s.SessionID)
			}
		}
	}
	if n != 1 || source(t, rep, Orca).NotRead != 0 {
		t.Errorf("%d chats open, %d not read", n, source(t, rep, Orca).NotRead)
	}
}

// While Orca runs, its newest rows are only in the -wal file.
func TestOrcaSQLiteReadsTheWAL(t *testing.T) {
	env, orca := orcaSQLiteHome(t)
	path := filepath.Join(orca, orcaChatsDB)
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=journal_mode(WAL)&_pragma=wal_autocheckpoint(0)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`UPDATE agent_session_records SET record_json = json_set(record_json, '$.conversationName', 'Fresh name') WHERE session_id = 'chat-1'`); err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, n := range Scan(env).Names {
		if n.SessionID == "chat-codex" {
			got = n.Name
		}
	}
	if got != "Fresh name" {
		t.Errorf("read %q, not the name in the WAL", got)
	}
}

// An Orca that was killed leaves its -wal and -shm behind: reading them
// changes neither Orca's database nor the rows only the -wal holds.
func TestOrcaSQLiteAfterACrash(t *testing.T) {
	env, orca := orcaSQLiteHome(t)
	path := filepath.Join(orca, orcaChatsDB)
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=journal_mode(WAL)&_pragma=wal_autocheckpoint(0)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`UPDATE agent_session_records SET record_json = json_set(record_json, '$.conversationName', 'Fresh name') WHERE session_id = 'chat-1'`); err != nil {
		t.Fatal(err)
	}
	kept := map[string][]byte{}
	for _, s := range []string{"", "-wal", "-shm"} {
		b, err := os.ReadFile(path + s)
		if err != nil {
			t.Skip("this system does not share an open database's files")
		}
		kept[s] = b
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for s, b := range kept {
		if err := os.WriteFile(path+s, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // the second scan still finds what the first read
		got := ""
		for _, n := range Scan(env).Names {
			if n.SessionID == "chat-codex" {
				got = n.Name
			}
		}
		if got != "Fresh name" {
			t.Errorf("read %q, not the name in the WAL", got)
		}
		for _, s := range []string{"", "-wal"} {
			if b, err := os.ReadFile(path + s); err != nil || string(b) != string(kept[s]) {
				t.Errorf("Orca's database%s changed: %v", s, err)
			}
		}
	}
}

// Nothing is left beside Orca's files, and a store it cannot read is named.
func TestOrcaSQLiteUnreadable(t *testing.T) {
	env, orca := orcaSQLiteHome(t)
	_ = Scan(env)
	for _, p := range []string{filepath.Join(orca, orcaChatsDB), filepath.Join(orca, "profiles", "local-default", orcaProfileDB)} {
		if exists(p+"-shm") || exists(p+"-wal") {
			t.Errorf("a file was made beside %s", filepath.Base(p))
		}
		if err := os.WriteFile(p, []byte(strings.Repeat("not a database ", 100)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if o := source(t, Scan(env), Orca); len(o.Problems) != 2 {
		t.Errorf("problems: %v", o.Problems)
	}
}

func TestOrcaChatFolders(t *testing.T) {
	env, _ := orcaSQLiteHome(t)
	got := OrcaChatFolders(env)
	want := filepath.Join(env.Home, "orca", "workspaces", "lantern", "otter")
	if got["chat-agy"] != want || got["chat-codex"] != want || got["remote-1"] != "" {
		t.Errorf("folders: %v", got)
	}
	env.Off = map[string]bool{Orca: true}
	if got := OrcaChatFolders(env); len(got) != 0 {
		t.Errorf("read Orca's folder though it is off: %v", got)
	}
}
