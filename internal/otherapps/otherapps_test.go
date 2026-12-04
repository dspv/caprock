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
			"repo-1::" + wt: map[string]any{"displayName": "otter", "orcaCreatedAt": 1790000000000},
			"repo-1::" + filepath.Join(home, "dev", "lantern"): map[string]any{"displayName": "lantern"},
		},
		"workspaceSession": map[string]any{
			"tabsByWorktree": map[string]any{
				"repo-1::" + wt: []any{map[string]any{"id": "tab-1", "aiVaultTitle": map[string]any{"agent": "claude", "sessionId": "orca-tab-1", "title": "Fix the lamp"}}},
			},
			"sleepingAgentSessionsByPaneKey": map[string]any{
				"pane-1": map[string]any{
					"agent":           "claude",
					"providerSession": map[string]any{"key": "session_id", "id": "orca-gone-1", "transcriptPath": filepath.Join(home, "nowhere", "orca-gone-1.jsonl")},
					"launchConfig":    map[string]any{"agentEnv": map[string]any{"SECRET": "ENV-SHOULD-NEVER-SHOW"}},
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
	write(t, filepath.Join(home, ".t3", "keybindings.json"), "[]")

	// Codex's thread list: one thread Caprock holds, two whose files are gone
	// (one from the Codex app), one whose file is still there.
	dbPath := filepath.Join(home, ".codex", "state_5.sqlite")
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(dbPath)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE threads (id TEXT PRIMARY KEY, rollout_path TEXT NOT NULL, archived INTEGER NOT NULL DEFAULT 0, originator TEXT, title TEXT)`,
		`INSERT INTO threads VALUES ('cx-desk', '` + codexDesk + `', 0, 'Codex Desktop', 'a title')`,
		`INSERT INTO threads VALUES ('cx-old-1', '/gone/rollout-1.jsonl', 0, 'codex-tui', 'a title')`,
		`INSERT INTO threads VALUES ('cx-old-2', '/gone/rollout-2.jsonl', 0, 'codex_work_desktop', 'a title')`,
		`INSERT INTO threads VALUES ('cx-arch', '/gone/rollout-3.jsonl', 1, 'codex-tui', 'a title')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	rows = []Row{
		{SessionID: "orca-tab-1", Agent: "claude", Cwd: wt, Title: "Lamp fix", Status: "ended", LastEventAt: ms(2 * time.Hour)},
		{SessionID: "orca-wt-1", Agent: "codex", Cwd: filepath.Join(wt, "sub"), Title: "Otter tests", Status: "ended", LastEventAt: ms(3 * 24 * time.Hour)},
		{SessionID: "orca-live-1", Agent: "claude", Cwd: wt, Title: "Live in Orca", Status: "idle", LastEventAt: ms(2 * time.Hour)},
		{SessionID: "desk-1", Agent: "claude", Cwd: "/w/a", Title: "From the app", Status: "ended", TranscriptPath: claudeDesk, LastEventAt: ms(time.Hour)},
		{SessionID: "cli-1", Agent: "claude", Cwd: "/w/b", Title: "From a terminal", Status: "active", TranscriptPath: claudeCLI, LastEventAt: ms(time.Minute)},
		{SessionID: "cx-desk", Agent: "codex", Cwd: "/w/c", Title: "Codex app", Status: "ended", TranscriptPath: codexDesk, LastEventAt: ms(5 * time.Hour)},
		{SessionID: "old-1", Agent: "claude", Cwd: "/w/d", Title: "Last month", Status: "ended", LastEventAt: ms(40 * 24 * time.Hour)},
		{SessionID: "oc-1", Agent: "opencode", Cwd: "/w/e", Title: "OpenCode one", Status: "ended", LastEventAt: ms(6 * 24 * time.Hour)},
	}
	return home, rows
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

	if r.Sessions != 8 || r.Recent7d != 7 {
		t.Fatalf("totals = %d, %d; want 8, 7", r.Sessions, r.Recent7d)
	}
	orca := source(t, r, Orca)
	// The tab's session, the live one and the one in a worktree Orca made;
	// not the one in a worktree it did not make.
	if !orca.Installed || orca.Sessions != 3 || orca.Recent7d != 3 {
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
	if cc := source(t, r, ClaudeCode); cc.Sessions != 5 || cc.Recent7d != 4 {
		t.Fatalf("claude code = %+v", cc)
	}
	if t3 := source(t, r, T3Code); !t3.Installed || t3.Imported || t3.Note == "" {
		t.Fatalf("t3 = %+v", t3)
	}
	if cd := source(t, r, Conductor); cd.Installed {
		t.Fatalf("conductor should not be found: %+v", cd)
	}

	// Running first, newest first: the one its agent wrote a minute ago,
	// then the one Orca lists as live though quiet for two hours.
	if len(r.Recent) != 7 || r.Recent[0].SessionID != "cli-1" || !r.Recent[0].Running || r.Recent[0].RunningIn != "Claude Code" {
		t.Fatalf("recent = %+v", r.Recent)
	}
	if r.Recent[1].SessionID != "orca-live-1" || !r.Recent[1].Running || r.Recent[1].RunningIn != "Orca" {
		t.Fatalf("recent[1] = %+v", r.Recent[1])
	}
	for _, s := range r.Recent[2:] {
		if s.Running {
			t.Fatalf("%s should not be running", s.SessionID)
		}
	}

	out, _ := json.Marshal(r)
	for _, secret := range []string{"COOKIE-SHOULD-NEVER-SHOW", "TOKEN-SHOULD-NEVER-SHOW", "ENV-SHOULD-NEVER-SHOW", "Fix the lamp"} {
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
	if cc := source(t, r, ClaudeCode); cc.Sessions != 5 {
		t.Fatalf("claude code = %+v", cc)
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
