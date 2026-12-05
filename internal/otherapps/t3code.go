package otherapps

import (
	"database/sql"
	"path/filepath"
	"strings"
)

// T3 Code (github.com/pingdotgg/t3code, read from source at commit
// 78f3c7da6db3, 2026-12-04; not run with a live chat) drives Claude Code
// through the Claude Agent SDK and Codex through `codex app-server`. Unless
// its settings give either agent a home of its own, they use ~/.claude and
// ~/.codex (apps/server/src/provider/Drivers/ClaudeHome.ts,
// CodexHomeLayout.ts), so its chats are in the agents' own files, which
// Caprock reads already. What only T3 Code knows is which of them it started
// and what it calls them. Its store is <base>/userdata/statev2.sqlite, base
// being $T3CODE_HOME or ~/.t3 (apps/server/src/config.ts); the tables read
// are, from its migrations (055_OrchestrationV2.ts, 098_ActiveShellIndexIndexes.ts):
//
//   - orchestration_v2_projection_threads: thread_id, title, archived_at,
//     deleted_at, payload_json ($.pinnedAt);
//   - orchestration_v2_projection_provider_threads: thread_id, payload_json
//     ($.nativeThreadRef.nativeId: the agent's own session or thread id).
//
// Only those columns are read. The older state.sqlite of T3 Code before its
// v2 store is not read.

type t3State struct {
	meta     map[string]sessionMeta // by the agent's session id
	found    bool
	problems []string
}

func t3Stores(env Env) []string {
	var out []string
	for _, dir := range t3Dirs(env) {
		p := filepath.Join(dir, "userdata", "statev2.sqlite")
		if exists(p) {
			out = append(out, p)
		}
	}
	return out
}

func readT3(env Env) t3State {
	st := t3State{meta: map[string]sessionMeta{}}
	for _, path := range t3Stores(env) {
		st.found = true
		db, err := openReadOnly(path)
		if err != nil {
			st.problems = append(st.problems, "T3 Code's store: could not be opened")
			continue
		}
		readT3DB(db, &st)
		_ = db.Close()
	}
	return st
}

func readT3DB(db *sql.DB, st *t3State) {
	ctx, cancel := queryCtx()
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT json_extract(p.payload_json, '$.nativeThreadRef.nativeId'),
			t.title, t.archived_at IS NOT NULL, json_extract(t.payload_json, '$.pinnedAt') IS NOT NULL
		FROM orchestration_v2_projection_provider_threads p
		JOIN orchestration_v2_projection_threads t ON t.thread_id = p.thread_id
		WHERE t.deleted_at IS NULL AND json_valid(p.payload_json) AND json_valid(t.payload_json)`)
	if err != nil {
		st.problems = append(st.problems, "T3 Code's store: not in a format Caprock knows")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var native sql.NullString
		var title string
		var archived, pinned bool
		if rows.Scan(&native, &title, &archived, &pinned) != nil || !native.Valid || native.String == "" {
			continue
		}
		st.meta[native.String] = sessionMeta{source: T3Code, name: strings.TrimSpace(title), pinned: pinned, archived: archived}
	}
	if rows.Err() != nil {
		st.problems = append(st.problems, "T3 Code's store: stopped part way")
	}
}
