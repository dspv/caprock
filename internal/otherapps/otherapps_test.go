package otherapps

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Every name, path and id here is made up; nothing comes from a real HOME.

var now = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func ms(d time.Duration) int64 { return now.Add(-d).UnixMilli() }

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeHome lays out a macOS HOME with Orca, the Claude and Codex apps,
// T3 Code and a Codex thread list.
func fakeHome(t *testing.T) (home string, rows []Row) {
	t.Helper()
	home = t.TempDir()
	support := filepath.Join(home, "Library", "Application Support")
	wt := filepath.Join(home, "orca", "workspaces", "lantern", "otter")
	orcaData := map[string]any{
		"schemaVersion": 1,
		"settings": map[string]any{
			"opencodeSessionCookie": "COOKIE-SHOULD-NEVER-SHOW",
			"agentDefaultEnv":       map[string]any{"API_TOKEN": "TOKEN-SHOULD-NEVER-SHOW"},
		},
		"worktreeMeta": map[string]any{
			"repo-1::" + wt: map[string]any{"displayName": "otter", "orcaCreatedAt": 1790000000000, "isPinned": true, "isArchived": false},
			"repo-1::" + filepath.Join(home, "dev", "lantern"): map[string]any{"displayName": "lantern", "isArchived": true},
		},
		"workspaceSession": map[string]any{
			"tabsByWorktree": map[string]any{
				"repo-1::" + wt: []any{
					map[string]any{"id": "tab-1", "worktreeId": "repo-1::" + wt, "customTitle": nil, "aiVaultTitle": map[string]any{"agent": "claude", "sessionId": "orca-tab-1", "title": "Fix the lamp"}},
					map[string]any{"id": "tab-2", "worktreeId": "repo-1::" + wt, "customTitle": "Live pane", "isPinned": true},
				},
				"repo-1::" + filepath.Join(home, "dev", "lantern"): []any{
					map[string]any{"id": "tab-3", "customTitle": "Shelved", "aiVaultTitle": map[string]any{"sessionId": "oc-1", "title": "auto"}},
				},
			},
			"sleepingAgentSessionsByPaneKey": map[string]any{
				"pane-1": map[string]any{
					"agent":           "claude",
					"tabId":           "tab-9",
					"providerSession": map[string]any{"key": "session_id", "id": "orca-gone-1", "transcriptPath": filepath.Join(home, "nowhere", "orca-gone-1.jsonl")},
					"launchConfig":    map[string]any{"agentEnv": map[string]any{"SECRET": "ENV-SHOULD-NEVER-SHOW"}},
				},
				"pane-2": map[string]any{
					"tabId":           "tab-2",
					"providerSession": map[string]any{"id": "orca-live-1"},
				},
			},
		},
		"claudeLivePtySessionIds": []string{"orca-live-1"},
	}
	b, _ := json.Marshal(orcaData)
	write(t, filepath.Join(support, "orca", "profiles", "local-default", "orca-data.json"), string(b))

	claudeDesk := filepath.Join(home, ".claude", "projects", "-x", "desk-1.jsonl")
	write(t, claudeDesk, `{"type":"user","entrypoint":"claude-desktop","sessionId":"desk-1"}`+"\n")
	claudeCLI := filepath.Join(home, ".claude", "projects", "-x", "cli-1.jsonl")
	write(t, claudeCLI, `{"type":"user","entrypoint":"cli","sessionId":"cli-1"}`+"\n")
	codexDesk := filepath.Join(home, ".codex", "sessions", "2026", "12", "04", "rollout-cx-desk.jsonl")
	write(t, codexDesk, `{"type":"session_meta","payload":{"id":"cx-desk","originator":"Codex Desktop","instructions":"`+strings.Repeat("x", 100_000)+`"}}`+"\n")
	write(t, filepath.Join(support, "Claude", "config.json"), "{}")
	// Codex's thread list (the columns read, as in its state_5 schema): one
	// thread Caprock holds, named and pinned in the Codex app; two whose
	// files are gone (one from the Codex app); one archived.
	sqliteFile(t, filepath.Join(home, ".codex", "state_5.sqlite"),
		`CREATE TABLE threads (id TEXT PRIMARY KEY, rollout_path TEXT NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
			cwd TEXT NOT NULL, title TEXT NOT NULL, archived INTEGER NOT NULL DEFAULT 0, name TEXT, is_pinned INTEGER NOT NULL DEFAULT 0, originator TEXT)`,
		`INSERT INTO threads VALUES ('cx-desk', '`+codexDesk+`', 1, 1790000000, '/w/c', 'a title', 0, 'Kiln report', 1, 'Codex Desktop')`,
		`INSERT INTO threads VALUES ('cx-old-1', '/gone/rollout-1.jsonl', 1, 1780000000, '/w/f', 'Old heron work', 0, NULL, 0, 'codex-tui')`,
		`INSERT INTO threads VALUES ('cx-old-2', '/gone/rollout-2.jsonl', 1, 1781000000, '/w/g', 'a title', 0, 'Desk thread', 0, 'codex_work_desktop')`,
		`INSERT INTO threads VALUES ('cx-arch', '/gone/rollout-3.jsonl', 1, 1782000000, '/w/h', 'a title', 1, NULL, 0, 'codex-tui')`,
	)
	// Codex's history store, for the gone thread (thread_items, as in
	// thread_history_1).
	sqliteFile(t, filepath.Join(home, ".codex", "thread_history_1.sqlite"),
		`CREATE TABLE thread_items (thread_id TEXT NOT NULL, turn_id TEXT NOT NULL, item_id TEXT NOT NULL, rollout_ordinal INTEGER NOT NULL,
			created_at_ms INTEGER NOT NULL, item_json TEXT NOT NULL, item_type TEXT NOT NULL DEFAULT '', PRIMARY KEY (thread_id, turn_id, item_id))`,
		`INSERT INTO thread_items VALUES ('cx-old-1', 't1', 'i1', 1, 1000, '{"type":"userMessage","content":[{"type":"text","text":"Tidy the heron module"}]}', 'userMessage')`,
		`INSERT INTO thread_items VALUES ('cx-old-1', 't1', 'i2', 2, 2000, '{"type":"commandExecution","command":"ls","aggregatedOutput":"OUTPUT-NOT-SHOWN"}', 'commandExecution')`,
		`INSERT INTO thread_items VALUES ('cx-old-1', 't1', 'i3', 3, 3000, '{"type":"agentMessage","text":"Done: two files moved."}', 'agentMessage')`,
	)
	// T3 Code's store, the two tables read, as its migrations make them
	// (055_OrchestrationV2.ts; pinnedAt in the payload, 098).
	sqliteFile(t, filepath.Join(home, ".t3", "userdata", "statev2.sqlite"),
		`CREATE TABLE orchestration_v2_projection_threads (thread_id TEXT PRIMARY KEY, project_id TEXT NOT NULL, title TEXT NOT NULL,
			default_provider TEXT NOT NULL, runtime_mode TEXT NOT NULL, interaction_mode TEXT NOT NULL, active_provider_thread_id TEXT,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL, archived_at TEXT, deleted_at TEXT, payload_json TEXT NOT NULL)`,
		`CREATE TABLE orchestration_v2_projection_provider_threads (provider_thread_id TEXT PRIMARY KEY, thread_id TEXT, owner_node_id TEXT,
			provider TEXT NOT NULL, provider_session_id TEXT, status TEXT NOT NULL, first_run_ordinal INTEGER, last_run_ordinal INTEGER,
			updated_at TEXT NOT NULL, payload_json TEXT NOT NULL)`,
		`INSERT INTO orchestration_v2_projection_threads VALUES ('t3-a', 'p1', 'Weave the loom docs', 'claudeAgent', 'full', 'default', NULL, 'x', 'x', NULL, NULL, '{"pinnedAt":"2026-12-01T00:00:00Z"}')`,
		`INSERT INTO orchestration_v2_projection_threads VALUES ('t3-b', 'p1', 'Removed chat', 'codex', 'full', 'default', NULL, 'x', 'x', NULL, 'x', '{}')`,
		`INSERT INTO orchestration_v2_projection_provider_threads VALUES ('pt-a', 't3-a', NULL, 'claudeAgent', NULL, 'idle', 1, 1, 'x', '{"nativeThreadRef":{"driver":"claudeAgent","nativeId":"t3-sess-1","strength":"strong"}}')`,
		`INSERT INTO orchestration_v2_projection_provider_threads VALUES ('pt-b', 't3-b', NULL, 'codex', NULL, 'idle', 1, 1, 'x', '{"nativeThreadRef":{"driver":"codex","nativeId":"cli-1","strength":"strong"}}')`,
	)

	rows = []Row{
		{SessionID: "orca-tab-1", Agent: "claude", Cwd: wt, Title: "Lamp fix", Status: "ended", LastEventAt: ms(2 * time.Hour)},
		{SessionID: "orca-wt-1", Agent: "codex", Cwd: filepath.Join(wt, "sub"), Title: "Otter tests", Status: "ended", LastEventAt: ms(3 * 24 * time.Hour)},
		{SessionID: "orca-live-1", Agent: "claude", Cwd: wt, Title: "Live in Orca", Status: "idle", LastEventAt: ms(2 * time.Hour)},
		{SessionID: "desk-1", Agent: "claude", Cwd: "/w/a", Title: "From the app", Status: "ended", TranscriptPath: claudeDesk, LastEventAt: ms(time.Hour)},
		{SessionID: "cli-1", Agent: "claude", Cwd: "/w/b", Title: "From a terminal", Status: "active", TranscriptPath: claudeCLI, LastEventAt: ms(time.Minute)},
		{SessionID: "cx-desk", Agent: "codex", Cwd: "/w/c", Title: "Codex app", Status: "ended", TranscriptPath: codexDesk, LastEventAt: ms(5 * time.Hour)},
		{SessionID: "old-1", Agent: "claude", Cwd: "/w/d", Title: "Last month", Status: "ended", LastEventAt: ms(40 * 24 * time.Hour)},
		{SessionID: "oc-1", Agent: "opencode", Cwd: "/w/e", Title: "OpenCode one", Status: "ended", LastEventAt: ms(6 * 24 * time.Hour)},
		{SessionID: "t3-sess-1", Agent: "claude", Cwd: "/w/i", Title: "Loom", Status: "ended", LastEventAt: ms(30 * time.Minute)},
	}
	return home, rows
}

// sqliteFile makes a SQLite file from statements.
func sqliteFile(t *testing.T, path string, stmts ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func ids(ss []Session) []string {
	var out []string
	for _, s := range ss {
		out = append(out, s.SessionID)
	}
	return out
}

func source(t *testing.T, r Report, id string) Source {
	t.Helper()
	for _, s := range r.Sources {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no source %q", id)
	return Source{}
}

func TestScanAttributesOnlyWhatTheToolsProve(t *testing.T) {
	home, rows := fakeHome(t)
	r := Scan(Env{Home: home, GOOS: "darwin", Now: now, Rows: rows, Applications: filepath.Join(home, "Applications")})

	if r.Sessions != 9 || r.Recent7d != 8 {
		t.Fatalf("totals = %d, %d; want 9, 8", r.Sessions, r.Recent7d)
	}
	orca := source(t, r, Orca)
	// The tabs' sessions, the live one and the one in a worktree Orca made;
	// not the one in a worktree it did not make.
	if !orca.Installed || orca.Sessions != 4 || orca.Recent7d != 4 {
		t.Fatalf("orca = %+v", orca)
	}
	if orca.NotRead != 1 || !strings.Contains(orca.NotReadWhy, "deleted") {
		t.Fatalf("orca not read = %d %q", orca.NotRead, orca.NotReadWhy)
	}
	if ca := source(t, r, ClaudeApp); !ca.Installed || ca.Sessions != 1 || ca.CountedSince == 0 {
		t.Fatalf("claude app = %+v", ca)
	}
	xa := source(t, r, CodexApp)
	if xa.Sessions != 1 || xa.NotRead != 1 {
		t.Fatalf("codex app = %+v", xa)
	}
	if cx := source(t, r, Codex); cx.Sessions != 2 || cx.NotRead != 2 || !strings.Contains(cx.NotReadWhy, "database") {
		t.Fatalf("codex = %+v", cx)
	}
	if cc := source(t, r, ClaudeCode); cc.Sessions != 6 || cc.Recent7d != 5 {
		t.Fatalf("claude code = %+v", cc)
	}
	// T3 Code: its live chat's session; not the one of a chat it deleted.
	if t3 := source(t, r, T3Code); !t3.Installed || !t3.Imported || t3.Sessions != 1 || t3.Note != "" {
		t.Fatalf("t3 = %+v", t3)
	}
	if cd := source(t, r, Conductor); cd.Installed {
		t.Fatalf("conductor should not be found: %+v", cd)
	}

	// Running first (the one Orca lists as live, pinned there, then the one
	// its agent wrote a minute ago), then what is pinned in its app, then the
	// newest; none archived in its app.
	want := []string{"orca-live-1", "cli-1", "t3-sess-1", "cx-desk", "desk-1", "orca-tab-1", "orca-wt-1"}
	if got := ids(r.Recent); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("recent = %v, want %v", got, want)
	}
	if r.Recent[0].RunningIn != "Orca" || r.Recent[1].RunningIn != "Claude Code" || r.Recent[2].Running {
		t.Fatalf("running = %+v", r.Recent[:3])
	}
	by := map[string]Session{}
	for _, s := range r.Recent {
		by[s.SessionID] = s
	}
	if s := by["orca-tab-1"]; s.Name != "Fix the lamp" || s.Group != "otter" || !s.Open || s.Pinned {
		t.Fatalf("orca tab = %+v", s)
	}
	if s := by["orca-live-1"]; s.Name != "Live pane" || !s.Pinned {
		t.Fatalf("orca pane = %+v", s)
	}
	if s := by["cx-desk"]; s.Name != "Kiln report" || !s.Pinned || s.Source != CodexApp {
		t.Fatalf("codex app thread = %+v", s)
	}
	if s := by["t3-sess-1"]; s.Name != "Weave the loom docs" || !s.Pinned || s.Source != T3Code {
		t.Fatalf("t3 chat = %+v", s)
	}

	// What was open in Orca, workspace by workspace (pinned workspaces
	// first), pinned tabs first in each; the archived workspace's tab is
	// there and says so.
	if got := strings.Join(ids(r.Open), " "); got != "orca-live-1 orca-tab-1 oc-1" {
		t.Fatalf("open = %s", got)
	}
	if l := r.Open[2]; !l.Archived || l.Group != "lantern" || l.Name != "Shelved" {
		t.Fatalf("open[2] = %+v", l)
	}

	// Codex's threads whose files are gone, newest first; not the archived.
	if len(r.History) != 2 || r.History[0].ID != "cx-old-2" || r.History[0].Source != CodexApp || r.History[0].Title != "Desk thread" || r.History[1].Title != "Old heron work" {
		t.Fatalf("history = %+v", r.History)
	}

	// Names to carry into Caprock: every session another app names.
	carry := map[string]string{}
	for _, n := range r.Names {
		carry[n.SessionID] = n.Source + ":" + n.Name
	}
	if len(carry) != 5 || carry["oc-1"] != "orca:Shelved" || carry["cx-desk"] != "codex-app:Kiln report" || carry["t3-sess-1"] != "t3code:Weave the loom docs" {
		t.Fatalf("names = %v", carry)
	}

	out, _ := json.Marshal(r)
	for _, secret := range []string{"COOKIE-SHOULD-NEVER-SHOW", "TOKEN-SHOULD-NEVER-SHOW", "ENV-SHOULD-NEVER-SHOW"} {
		if strings.Contains(string(out), secret) {
			t.Fatalf("the report carries %q", secret)
		}
	}
}

func TestScanSwitchedOffReadsNothingThere(t *testing.T) {
	home, rows := fakeHome(t)
	off := map[string]bool{Orca: true, ClaudeApp: true, CodexApp: true, Codex: true, T3Code: true}
	r := Scan(Env{Home: home, GOOS: "darwin", Now: now, Rows: rows, Off: off})
	for _, id := range []string{Orca, ClaudeApp, CodexApp} {
		if s := source(t, r, id); s.Sessions != 0 || s.NotRead != 0 || !s.Off {
			t.Fatalf("%s = %+v", id, s)
		}
	}
	if cx := source(t, r, Codex); cx.NotRead != 0 || cx.Sessions != 2 {
		t.Fatalf("codex = %+v", cx)
	}
	// Off sends the sessions back under their agents, nothing lost.
	if cc := source(t, r, ClaudeCode); cc.Sessions != 6 {
		t.Fatalf("claude code = %+v", cc)
	}
	if t3 := source(t, r, T3Code); t3.Sessions != 0 || t3.Installed {
		t.Fatalf("t3 = %+v", t3)
	}
	if len(r.Open) != 0 || len(r.History) != 0 || len(r.Names) != 0 {
		t.Fatalf("open %v, history %v, names %v", r.Open, r.History, r.Names)
	}
	if _, ok, _ := CodexHistory(Env{Home: home, Off: off}, "cx-old-1"); ok {
		t.Fatal("Codex's history read while Codex is off")
	}
}

// A gone thread's messages: what was typed and answered, never tool output.
func TestCodexHistory(t *testing.T) {
	home, _ := fakeHome(t)
	items, ok, err := CodexHistory(Env{Home: home}, "cx-old-1")
	if err != nil || !ok || len(items) != 2 {
		t.Fatalf("items = %+v, %v, %v", items, ok, err)
	}
	if items[0].Role != "user" || items[0].Text != "Tidy the heron module" || items[1].Role != "agent" || items[1].Text != "Done: two files moved." {
		t.Fatalf("items = %+v", items)
	}
	if _, ok, _ := CodexHistory(Env{Home: home}, "no-such-thread"); ok {
		t.Fatal("found a thread that is not there")
	}
}

func TestScanToleratesBrokenAndChangedFiles(t *testing.T) {
	home, rows := fakeHome(t)
	support := filepath.Join(home, "Library", "Application Support", "orca", "profiles")
	write(t, filepath.Join(support, "local-default", "orca-data.json"), `{"workspaceSession": 7, "claudeLivePtySessionIds": {"a": 1}, "worktreeMeta": []}`)
	write(t, filepath.Join(support, "second", "orca-data.json"), `not json at all`)
	write(t, filepath.Join(home, ".codex", "state_9.sqlite"), "not a database")
	r := Scan(Env{Home: home, GOOS: "darwin", Now: now, Rows: rows})
	orca := source(t, r, Orca)
	if !orca.Installed || orca.Sessions != 0 || len(orca.Problems) != 4 {
		t.Fatalf("orca = %+v", orca)
	}
	if cx := source(t, r, Codex); len(cx.Problems) != 1 {
		t.Fatalf("codex = %+v", cx)
	}
}

func TestScanEmptyHome(t *testing.T) {
	r := Scan(Env{Home: t.TempDir(), GOOS: "linux", Now: now})
	if r.Sessions != 0 || len(r.Recent) != 0 {
		t.Fatalf("report = %+v", r)
	}
	for _, s := range r.Sources {
		if s.Installed || s.Sessions != 0 || len(s.Problems) != 0 {
			t.Fatalf("%s = %+v", s.ID, s)
		}
	}
}

func TestPerOSFolders(t *testing.T) {
	home := t.TempDir()
	win := Env{Home: home, GOOS: "windows", AppData: filepath.Join(home, "Roaming")}
	if got := orcaDirs(win)[0]; got != filepath.Join(home, "Roaming", "orca") {
		t.Fatalf("windows orca = %s", got)
	}
	lin := Env{Home: home, GOOS: "linux"}
	if got := orcaDirs(lin)[0]; got != filepath.Join(home, ".config", "orca") {
		t.Fatalf("linux orca = %s", got)
	}
	if claudeAppDirs(lin) != nil || conductorDirs(lin) != nil {
		t.Fatal("no Claude app or Conductor on Linux")
	}
}

func TestTranscriptOrigin(t *testing.T) {
	for in, want := range map[string]string{
		`{"type":"session_meta","payload":{"originator":"codex_work_desktop"}}`: originCodexDesktop,
		`{"type":"session_meta","payload":{"originator":"codex-tui"}}`:          "codex:codex-tui",
		"junk\n{\"entrypoint\":\"claude-desktop\"}":                             originClaudeDesktop,
		`{"entrypoint":"sdk-cli"}`:                                              "claude:sdk-cli",
		"":                                                                      "",
	} {
		if got := transcriptOrigin(strings.NewReader(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
