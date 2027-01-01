package antigravity

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// The transcripts here are made up, in the shapes Orca's source parses
// (.ai/31-antigravity.md): no Antigravity was at hand.

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func logs(home, id string) string {
	return filepath.Join(home, "brain", id, ".system_generated", "logs")
}

const talk = `{"step_index":0,"created_at":"2026-12-30T10:00:00Z","source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>\n<orca_context>notes</orca_context>\nFix the lamp\n</USER_REQUEST>\n<ADDITIONAL_METADATA>time</ADDITIONAL_METADATA>"}
{"step_index":1,"created_at":"2026-12-30T10:00:05Z","source":"MODEL","type":"PLANNER_RESPONSE","status":"RUNNING","content":"I will"}
{"step_index":1,"created_at":"2026-12-30T10:00:05Z","source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","content":"I will look at the lamp.","thinking":"THOUGHT-NEVER-SHOWN","model":"gemini-helium","input_tokens":1000,"cache_read_tokens":200,"output_tokens":50,"tool_calls":[{"name":"run_command","args":{"CommandLine":"\"git status\"","Cwd":"\"/w\""}},{"name":"mcp_thing","args":{"n":1}}]}
{"step_index":2,"created_at":"2026-12-30T10:00:06Z","source":"MODEL","type":"RUN_COMMAND","status":"DONE","content":"clean"}
not json
{"step_index":3,"created_at":"2026-12-30T10:00:09Z","source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","content":"The lamp works."}
{"step_index":4,"created_at":"2026-12-30T10:00:10Z","source":"MODEL","type":"PLANNER_RES`

func TestParse(t *testing.T) {
	home := t.TempDir()
	put(t, filepath.Join(logs(home, "c1"), "transcript.jsonl"), "{}\n")
	put(t, filepath.Join(logs(home, "c1"), "transcript_full.jsonl"), talk)
	l := List([]string{home})
	if len(l) != 1 || len(l[0].Files) != 1 || filepath.Base(l[0].Files[0]) != "transcript_full.jsonl" {
		t.Fatalf("list: %+v", l)
	}
	s, err := Parse(l[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Users) != 1 || s.Users[0].Text != "Fix the lamp" {
		t.Errorf("prompts: %+v", s.Users)
	}
	if len(s.Turns) != 2 || s.Model != "gemini-helium" || s.Subagent {
		t.Fatalf("turns: %+v", s.Turns)
	}
	a, b := s.Turns[0], s.Turns[1]
	if a.In != 1000 || a.CacheRead != 200 || a.Out != 50 || !a.Counted || b.Counted {
		t.Errorf("tokens: %+v / %+v", a, b)
	}
	if len(a.Tools) != 2 || a.Tools[0].Name != "Bash" || a.Tools[0].Input["command"] != "git status" || a.Tools[1].Name != "mcp_thing" {
		t.Errorf("tools: %+v", a.Tools)
	}
}

func TestParseChunksInOrder(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(logs(home, "c1"), "chunks", "transcript_full")
	line := func(n, text string) string {
		return `{"step_index":` + n + `,"created_at":"2026-12-30T10:00:0` + n + `Z","source":"MODEL","type":"PLANNER_RESPONSE","content":"` + text + `"}` + "\n"
	}
	put(t, filepath.Join(dir, "chunk_10.jsonl"), line("3", "three"))
	put(t, filepath.Join(dir, "chunk_2.jsonl"), line("2", "two"))
	put(t, filepath.Join(dir, "chunk_1.jsonl"), line("1", "one"))
	s, err := Parse(List([]string{home})[0])
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range s.Turns {
		got = append(got, x.Text)
	}
	if strings.Join(got, " ") != "one two three" {
		t.Errorf("read %v", got)
	}
}

func TestHomes(t *testing.T) {
	gemini, orca := t.TempDir(), t.TempDir()
	slot := strings.Repeat("a1", 16)
	for _, h := range []string{filepath.Join(gemini, "antigravity-cli"), filepath.Join(gemini, "sessions", slot), filepath.Join(orca, "agy-sessions", slot), filepath.Join(orca, "agy-sessions", "not-a-slot")} {
		if err := os.MkdirAll(filepath.Join(h, "brain"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := Homes(gemini, []string{orca}); len(got) != 3 {
		t.Errorf("homes: %v", got)
	}
	if got := Homes(gemini, nil); len(got) != 2 {
		t.Errorf("homes without Orca: %v", got)
	}
	if got := Homes(filepath.Join(gemini, "nothing"), nil); len(got) != 0 {
		t.Errorf("homes of nothing: %v", got)
	}
}

func TestMeta(t *testing.T) {
	home := t.TempDir()
	put(t, filepath.Join(home, "history.jsonl"), `{"display":"x","workspace":"/w/lantern","conversationId":"by-history"}
{"display":"no id","workspace":"/w/other"}
{"display":"y","workspace":"/w/later","conversationId":"by-history"}
`)
	put(t, filepath.Join(home, "cache", "last_conversations.json"), `{"C:\\dev\\otter":"by-last","/a":"twice","/b":"twice"}`)
	put(t, filepath.Join(home, "cache", "projects.json"), `{"/w/heron":"p1"}`)
	put(t, filepath.Join(home, "cache", "conversation_metadata.json"), `{"conversations":{
		"by-uri":{"summary":{"WorkspaceURIs":["file:///c%3A/dev/kite"],"Title":"Kite"}},
		"by-project":{"summary":{"ProjectID":"p1"}},
		"two-uris":{"summary":{"WorkspaceURIs":["file:///x","file:///y"]}}}}`)
	put(t, filepath.Join(home, "conversations", "by-server.meta"), `{"cwd":"/w/server/"}`)
	m := readMeta(home, "")
	for id, want := range map[string]string{"by-history": "/w/lantern", "by-last": `C:\dev\otter`, "twice": "", "by-uri": `c:\dev\kite`, "by-project": "/w/heron", "two-uris": ""} {
		if m.folder[id] != want {
			t.Errorf("%s is in %q, want %q", id, m.folder[id], want)
		}
	}
	if m.title["by-uri"] != "Kite" || serverFolder(home, "by-server") != "/w/server" {
		t.Errorf("title %q, server folder %q", m.title["by-uri"], serverFolder(home, "by-server"))
	}
}

func harness(t *testing.T) (*Ingester, *store.Store, string) {
	t.Helper()
	lg := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "caprock.db"), lg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	table, err := cost.Load("")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	in := NewIngester(func() []string { return []string{home} }, rollup.New(st, table, nil, lg), lg, time.Second)
	return in, st, home
}

func TestIngest(t *testing.T) {
	ctx := context.Background()
	in, st, home := harness(t)
	in.now = func() time.Time { return time.Date(2026, 12, 30, 10, 1, 0, 0, time.UTC) }
	put(t, filepath.Join(logs(home, "c1"), "transcript_full.jsonl"), talk)
	put(t, filepath.Join(logs(home, "child"), "transcript_full.jsonl"), `{"step_index":0,"created_at":"2026-12-30T10:00:00Z","source":"SYSTEM","type":"SYSTEM_MESSAGE","content":"The following is a <SYSTEM_MESSAGE> not actually sent by the user."}
{"step_index":1,"created_at":"2026-12-30T10:00:01Z","source":"MODEL","type":"PLANNER_RESPONSE","content":"child"}
`)
	count := func(q string) (n int) {
		if err := st.DB().QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// A minute old and no folder known yet: not stored without one.
	if n, err := in.once(ctx); err != nil || n != 2 || count(`SELECT COUNT(*) FROM sessions`) != 0 {
		t.Fatalf("first pass: %d, %v", n, err)
	}
	put(t, filepath.Join(home, "history.jsonl"), `{"workspace":"/w/lantern","conversationId":"c1"}`+"\n")
	if _, err := in.once(ctx); err != nil {
		t.Fatal(err)
	}
	var agent, cwd string
	if err := st.DB().QueryRow(`SELECT agent, cwd FROM sessions`).Scan(&agent, &cwd); err != nil || agent != Agent || cwd != "/w/lantern" {
		t.Errorf("session: %q in %q, %v", agent, cwd, err)
	}
	// A prompt, two replies, two tool calls; the subagent's are not stored.
	if n := count(`SELECT COUNT(*) FROM events`); n != 5 {
		t.Errorf("%d events", n)
	}
	if n := count(`SELECT COUNT(*) FROM events WHERE cost_usd > 0`); n != 1 {
		t.Errorf("%d priced replies, want the one that names its model and tokens", n)
	}
	if n := count(`SELECT COUNT(*) FROM events WHERE payload LIKE '%THOUGHT%'`); n != 0 {
		t.Error("the model's thinking was stored")
	}
	// The same file again, and then one more step.
	in.seen = map[string]fileState{}
	if _, err := in.once(ctx); err != nil || count(`SELECT COUNT(*) FROM events`) != 5 {
		t.Errorf("read twice: %d events, %v", count(`SELECT COUNT(*) FROM events`), err)
	}
	put(t, filepath.Join(logs(home, "c1"), "transcript_full.jsonl"), talk[:strings.LastIndex(talk, "\n")+1]+
		`{"step_index":4,"created_at":"2026-12-30T10:00:10Z","source":"MODEL","type":"PLANNER_RESPONSE","content":"Anything else?"}`+"\n")
	if _, err := in.once(ctx); err != nil || count(`SELECT COUNT(*) FROM events`) != 6 {
		t.Errorf("after one more step: %d events, %v", count(`SELECT COUNT(*) FROM events`), err)
	}
	if st := in.Stats(); st.Sessions != 2 || st.Events != 6 {
		t.Errorf("stats: %+v", st)
	}
}

// Without any folder named, a conversation is stored after the wait; Orca
// names it when Orca ran it.
func TestIngestFolder(t *testing.T) {
	ctx := context.Background()
	in, st, home := harness(t)
	put(t, filepath.Join(logs(home, "c1"), "transcript_full.jsonl"), talk)
	put(t, filepath.Join(logs(home, "c2"), "transcript_full.jsonl"), talk)
	in.OrcaFolders = func() map[string]string { return map[string]string{"c2": "/w/otter"} }
	if _, err := in.once(ctx); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	rows, err := st.DB().Query(`SELECT session_id, COALESCE(cwd, '') FROM sessions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, cwd string
		if err := rows.Scan(&id, &cwd); err != nil {
			t.Fatal(err)
		}
		got[id] = cwd
	}
	if err := rows.Err(); err != nil || len(got) != 2 || got["c1"] != "" || got["c2"] != "/w/otter" {
		b, _ := json.Marshal(got)
		t.Errorf("sessions %s, %v", b, err)
	}
}
