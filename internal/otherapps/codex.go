package otherapps

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strings"
)

// Codex keeps its own list of threads beside the transcripts:
// ~/.codex/state_<n>.sqlite, table threads (seen, schema 5): id,
// rollout_path, cwd, title, name (the user's name for it), archived,
// is_pinned, updated_at (seconds), originator ("Codex Desktop" and
// "codex_work_desktop" from the Codex app). The CLI and the Codex app share
// it. Only those columns are read.
//
// A thread whose transcript file Codex has deleted lives on only in
// ~/.codex/thread_history_<n>.sqlite (thread_items: item_type, item_json per
// turn item). Caprock cannot continue such a thread, since the agent itself
// has no transcript to resume; it shows it as read-only history (History,
// CodexHistory).

// HistoryThread is a Codex thread whose transcript is gone: readable, never
// continued.
type HistoryThread struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Cwd        string `json:"cwd,omitempty"`
	Source     string `json:"source"`
	SourceName string `json:"source_name"`
	UpdatedAt  int64  `json:"updated_at"` // unix ms
}

// HistoryMax is how many gone threads the report lists, newest first.
const HistoryMax = 50

type codexState struct {
	meta     map[string]sessionMeta // threads Caprock holds, by id
	gone     []HistoryThread
	desktop  int // how many gone threads the Codex app started
	problems []string
}

func readCodexThreads(env Env, have map[string]int) codexState {
	st := codexState{meta: map[string]sessionMeta{}}
	path := newest(filepath.Join(env.Home, ".codex", "state_*.sqlite"))
	if path == "" {
		return st
	}
	db, err := openReadOnly(path)
	if err != nil {
		st.problems = append(st.problems, "Codex's thread list: could not be opened")
		return st
	}
	defer db.Close()
	ctx, cancel := queryCtx()
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT id, rollout_path, COALESCE(originator, ''), COALESCE(name, ''), archived, is_pinned, COALESCE(cwd, ''), COALESCE(title, ''), updated_at FROM threads`)
	if err != nil {
		// Older schemas have no originator, name or is_pinned.
		rows, err = db.QueryContext(ctx, `SELECT id, rollout_path, '', '', archived, 0, '', '', 0 FROM threads`)
	}
	if err != nil {
		st.problems = append(st.problems, "Codex's thread list: not in a format Caprock knows")
		return st
	}
	defer rows.Close()
	for rows.Next() {
		var id, rollout, originator, name, cwd, title string
		var archived, pinned int
		var updated int64
		if rows.Scan(&id, &rollout, &originator, &name, &archived, &pinned, &cwd, &title, &updated) != nil {
			continue
		}
		src := Codex
		if isCodexDesktop(originator) {
			src = CodexApp
		}
		if _, ok := have[id]; ok {
			st.meta[id] = sessionMeta{source: src, name: strings.TrimSpace(name), pinned: pinned != 0, archived: archived != 0}
			continue
		}
		if archived != 0 || rollout == "" || exists(rollout) {
			continue
		}
		st.gone = append(st.gone, HistoryThread{
			ID: id, Title: firstNonEmpty(strings.TrimSpace(name), strings.TrimSpace(title)), Cwd: cwd,
			Source: src, SourceName: names[src], UpdatedAt: updated * 1000,
		})
		if src == CodexApp {
			st.desktop++
		}
	}
	if rows.Err() != nil {
		st.problems = append(st.problems, "Codex's thread list: stopped part way")
	}
	sort.SliceStable(st.gone, func(a, b int) bool { return st.gone[a].UpdatedAt > st.gone[b].UpdatedAt })
	return st
}

// HistoryItem is one message of a gone Codex thread.
type HistoryItem struct {
	Role string `json:"role"` // "user" or "agent"
	Text string `json:"text"`
	At   int64  `json:"at"` // unix ms
}

// historyMaxItems bounds one thread's messages read.
const historyMaxItems = 2000

// CodexHistory reads the messages of one Codex thread from Codex's history
// store, read-only: what the user typed and what the agent answered, never
// tool output. ok is false when Codex holds no such thread.
func CodexHistory(env Env, id string) (items []HistoryItem, ok bool, err error) {
	if env.Off[Codex] {
		return nil, false, nil
	}
	path := newest(filepath.Join(env.Home, ".codex", "thread_history_*.sqlite"))
	if path == "" || id == "" {
		return nil, false, nil
	}
	db, err := openReadOnly(path)
	if err != nil {
		return nil, false, errors.New("the history store of Codex could not be opened")
	}
	defer db.Close()
	ctx, cancel := queryCtx()
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT item_type, item_json, created_at_ms FROM thread_items
		WHERE thread_id = ? AND item_type IN ('userMessage', 'agentMessage')
		ORDER BY rollout_ordinal, created_at_ms LIMIT ?`, id, historyMaxItems)
	if err != nil {
		return nil, false, errors.New("the history store of Codex is in a format Caprock does not know")
	}
	defer rows.Close()
	for rows.Next() {
		ok = true
		var typ, raw string
		var at int64
		if rows.Scan(&typ, &raw, &at) != nil {
			continue
		}
		var it struct {
			Text    string `json:"text"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		if json.Unmarshal([]byte(raw), &it) != nil {
			continue
		}
		h := HistoryItem{Role: "agent", Text: it.Text, At: at}
		if typ == "userMessage" {
			h.Role = "user"
			var parts []string
			for _, c := range it.Content {
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
			h.Text = strings.Join(parts, "\n")
		}
		if strings.TrimSpace(h.Text) != "" {
			items = append(items, h)
		}
	}
	return items, ok, rows.Err()
}
