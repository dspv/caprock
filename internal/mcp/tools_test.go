package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/loop"
	"github.com/dspv/caprock/internal/obsidian"
	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
)

// fixture is a real daemon API over an in-memory store, seeded with one
// repository's sessions, prose, memories, daily totals and a loop alert,
// with three installed modules (seedModules).
type fixture struct {
	st      *store.Store
	srv     *httptest.Server
	c       *Client
	repo    string // a directory inside the repository
	project string
	tools   map[string]Tool
}

// fixturePID is the agent process of the fixture's s-new: the parent its
// tools report, so whoami finds s-new.
const fixturePID = 4242

// toolsWith is the fixture's tools started in cwd under the given parent
// processes.
func (f *fixture) toolsWith(cwd string, parents ...int) map[string]Tool {
	tl := &tools{c: f.c, cwd: cwd, now: time.Now, parents: func() []int { return parents }}
	out := map[string]Tool{}
	for _, x := range tl.list() {
		out[x.Name] = x
	}
	return out
}

// leakedKey is a credential-shaped string planted in prose; no tool may
// return it.
const leakedKey = "sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123"

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	db := st.DB()

	root := filepath.Join(t.TempDir(), "acme-api")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "cmd")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	project := store.ProjectFromCwd(root)
	now := time.Now()
	ms := now.UnixMilli()
	mustUpsert := func(id, cwd, title string, at int64) {
		t.Helper()
		if err := store.UpsertSession(ctx, db, id, store.SessionPatch{Cwd: cwd, Title: title, GitBranch: "main", Model: "claude-opus-4-1", LastEventAt: at, StartedAt: at - 60_000, FromHook: true, Agent: "claude"}); err != nil {
			t.Fatal(err)
		}
	}
	mustUpsert("s-old", sub, "Refactor the router", ms-3_600_000)
	mustUpsert("s-new", root, "Fix the login flow", ms)
	mustUpsert("s-other", other, "Unrelated work", ms)
	if err := store.UpsertSession(ctx, db, "s-new", store.SessionPatch{PID: fixturePID}); err != nil {
		t.Fatal(err)
	}

	prose := func(id, key, text string, at int64) {
		t.Helper()
		ev := event.Event{SessionID: id, Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Ts: time.UnixMilli(at), Key: key,
			Payload: []byte(`{"text":` + string(mustJSON(t, text)) + `}`)}
		if _, err := store.InsertEvent(ctx, db, &ev); err != nil {
			t.Fatal(err)
		}
	}
	prose("s-new", "a1", "The login flow now refreshes the SSO token before it expires. The old key "+leakedKey+" was rotated.", ms-1000)
	prose("s-new", "a2", "Let me check that", ms-500)
	prose("s-other", "b1", "Nothing about tokens here, only pagination.", ms-2000)

	mem, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: store.BrainDecision, Title: "Refresh SSO tokens early", Summary: "Refresh one minute before expiry; the IdP clock drifts.", Source: store.BrainSource{Project: project, SessionID: "s-new"}}, ms-10_000)
	if err != nil {
		t.Fatal(err)
	}
	topic, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: store.BrainTopic, Title: "sso"}, ms-10_000)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkBrain(ctx, db, mem.ID, topic.ID, store.EdgePartOf, 1, ms); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: store.BrainDecision, Title: "Paginate with cursors", Source: store.BrainSource{Project: "elsewhere"}}, ms-20_000); err != nil {
		t.Fatal(err)
	}

	today := now.Format("2006-01-02")
	for _, d := range []struct {
		project, model string
		tokens         int64
		usd            float64
	}{{project, "claude-opus-4-1", 1000, 1.25}, {project, "claude-haiku-4-5", 500, 0.25}, {"elsewhere", "claude-opus-4-1", 9000, 9}} {
		if err := store.AddDaily(ctx, db, today, d.project, d.model, d.tokens, d.usd, true); err != nil {
			t.Fatal(err)
		}
	}

	tb, _ := cost.Embedded()
	alert := &loop.Alert{Kind: "loop", SessionID: "s-new", Tool: "Bash", Count: 7, WindowMin: 5, Sample: "go test ./... " + leakedKey, FirstTs: now.Add(-4 * time.Minute), LastTs: now, TaxUSD: 0.4242}
	dataDir, admin, verify := seedModules(t, db, ms)
	srv := httptest.NewServer(api.New(api.Deps{
		Store: st, Bus: bus.New(), Table: tb, Version: "test", Now: time.Now,
		DataDir: dataDir, Admin: admin, AdminVerify: verify,
		Omi: &omi.Service{Store: st, Secret: secret.File{Path: filepath.Join(dataDir, omi.SecretItem.File)}, DataDir: dataDir},
		ActiveLoops: func(id string) *loop.Alert {
			if id == "s-new" {
				return alert
			}
			return nil
		},
	}))
	t.Cleanup(srv.Close)
	c := &Client{Base: func() (string, error) { return srv.URL, nil }}
	f := &fixture{st: st, srv: srv, c: c, repo: sub, project: project}
	f.tools = f.toolsWith(sub, fixturePID)
	return f
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// call runs a tool through the server's own result shaping (redaction and
// the size cap), as an agent would see it, and decodes the JSON text.
func (f *fixture) call(t *testing.T, name string, args any) (map[string]any, string) {
	t.Helper()
	return callTool(t, f.tools, name, args)
}

// callTool is fixture.call over any set of tools.
func callTool(t *testing.T, ts map[string]Tool, name string, args any) (map[string]any, string) {
	t.Helper()
	tl, ok := ts[name]
	if !ok {
		t.Fatalf("no tool %q", name)
	}
	s := &Server{}
	res := s.call(context.Background(), tl, mustJSON(t, args))
	text := res["content"].([]map[string]any)[0]["text"].(string)
	if strings.Contains(text, leakedKey) || strings.Contains(text, "sk-ant-") {
		t.Fatalf("%s returned a credential: %s", name, text)
	}
	if res["isError"] == true {
		return nil, text
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%s: not JSON: %v\n%s", name, err, text)
	}
	return out, ""
}

func TestToolsAreReadOnlyAndDescribed(t *testing.T) {
	f := newFixture(t)
	if len(f.tools) != 27 {
		t.Errorf("%d tools, want 27", len(f.tools))
	}
	for name, tl := range f.tools {
		if tl.Description == "" || tl.Schema["type"] != "object" {
			t.Errorf("%s: missing description or object schema", name)
		}
		// The writes: a message left for a neighbour (ADR-123), asking the
		// user to approve a hand-over, which delivers nothing itself (ADR-127),
		// and starting a teammate from the project's Team (ADR-131).
		if want := name == "tell_session" || name == "inbox" || name == "hand_over" || name == "start_teammate"; tl.Writes != want {
			t.Errorf("%s: Writes = %v", name, tl.Writes)
		}
	}
}

func TestSearchMemories(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "search_memories", map[string]any{"query": "sso"})
	if errText != "" {
		t.Fatal(errText)
	}
	mems := out["memories"].([]any)
	if len(mems) != 1 {
		t.Fatalf("memories %v", mems)
	}
	m := mems[0].(map[string]any)
	if m["title"] != "Refresh SSO tokens early" || m["project"] != f.project || m["session_id"] != "s-new" {
		t.Errorf("memory %v", m)
	}
	if tp, _ := m["topics"].([]any); len(tp) != 1 || tp[0] != "sso" {
		t.Errorf("topics %v", m["topics"])
	}
	// No query: newest, project-filtered.
	out, _ = f.call(t, "search_memories", map[string]any{"project": "elsewhere"})
	if mems := out["memories"].([]any); len(mems) != 1 || mems[0].(map[string]any)["title"] != "Paginate with cursors" {
		t.Errorf("project filter %v", mems)
	}
}

func TestGetMemoryAndTopics(t *testing.T) {
	f := newFixture(t)
	s, _ := f.call(t, "search_memories", map[string]any{"query": "sso"})
	id := s["memories"].([]any)[0].(map[string]any)["id"]
	out, errText := f.call(t, "get_memory", map[string]any{"id": id})
	if errText != "" {
		t.Fatal(errText)
	}
	links := out["links"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["title"] != "sso" {
		t.Errorf("links %v", links)
	}
	if _, errText := f.call(t, "get_memory", map[string]any{"id": 99999}); !strings.Contains(errText, "not found") {
		t.Errorf("unknown id: %q", errText)
	}
	out, errText = f.call(t, "memory_topics", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	if tp := out["topics"].([]any); len(tp) != 1 || tp[0].(map[string]any)["title"] != "sso" {
		t.Errorf("topics %v", tp)
	}
	if out["memories"].(float64) != 2 {
		t.Errorf("memories %v", out["memories"])
	}
}

func TestNextSessionHandoff(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "next_session_handoff", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	if out["project"] != f.project {
		t.Errorf("project %v, want %v", out["project"], f.project)
	}
	// The repository's one memory is a decision: it goes first, as a
	// current decision, and is not repeated among the memories.
	if decs := out["current_decisions"].([]any); len(decs) != 1 || decs[0].(map[string]any)["title"] != "Refresh SSO tokens early" {
		t.Errorf("current decisions %v", decs)
	}
	if mems := out["memories"].([]any); len(mems) != 0 {
		t.Errorf("memories %v", mems)
	}
}

// current_decisions is the registry: the project's decisions nothing
// supersedes, newest first; a superseded one is marked in a search and
// ranked after the current ones.
func TestCurrentDecisionsAndSupersededInSearch(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	db := f.st.DB()
	s, _ := f.call(t, "search_memories", map[string]any{"query": "sso"})
	oldID := s["memories"].([]any)[0].(map[string]any)["id"]
	newer, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: store.BrainDecision, Title: "Refresh SSO tokens on every request",
		Keywords: []string{"sso", "token refresh"}, Source: store.BrainSource{Project: f.project}}, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.BrainSupersede(ctx, db, newer.ID, int64(oldID.(float64)), time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	out, errText := f.call(t, "current_decisions", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	decs := out["decisions"].([]any)
	if len(decs) != 1 || decs[0].(map[string]any)["title"] != newer.Title || out["project"] != f.project {
		t.Errorf("current decisions %v", out)
	}
	if kw, _ := decs[0].(map[string]any)["keywords"].([]any); len(kw) != 2 {
		t.Errorf("keywords %v", decs[0])
	}
	s, _ = f.call(t, "search_memories", map[string]any{"query": "sso"})
	mems := s["memories"].([]any)
	if len(mems) != 2 || mems[0].(map[string]any)["title"] != newer.Title || mems[1].(map[string]any)["superseded_by"] != float64(newer.ID) {
		t.Errorf("superseded last and marked: %v", mems)
	}
	if out, _ := f.call(t, "search_memories", map[string]any{"query": "zebra"}); out["hint"] == nil {
		t.Errorf("an empty search says to rephrase: %v", out)
	}
}

func TestRecentSessionsOfThisRepository(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "recent_sessions", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	rows := out["sessions"].([]any)
	if len(rows) != 2 {
		t.Fatalf("sessions %v", rows)
	}
	first := rows[0].(map[string]any)
	if first["id"] != "s-new" || first["title"] != "Fix the login flow" || first["branch"] != "main" {
		t.Errorf("first %v", first)
	}
	if first["loop"] == nil {
		t.Errorf("the loop alert is missing on %v", first)
	}
	for _, k := range []string{"transcript_path", "spawn_command", "pid"} {
		if _, ok := first[k]; ok {
			t.Errorf("%s leaked", k)
		}
	}
	out, _ = f.call(t, "recent_sessions", map[string]any{"all_repos": true, "limit": 1})
	if rows := out["sessions"].([]any); len(rows) != 1 {
		t.Errorf("limit: %v", rows)
	}
}

func TestSessionSummaryAndProse(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "session_summary", map[string]any{"session_id": "s-new"})
	if errText != "" {
		t.Fatal(errText)
	}
	if out["session"].(map[string]any)["title"] != "Fix the login flow" {
		t.Errorf("summary %v", out)
	}
	if _, errText := f.call(t, "session_summary", map[string]any{"session_id": "../settings"}); errText == "" {
		t.Error("a path in session_id was accepted")
	}
	out, errText = f.call(t, "session_prose", map[string]any{"session_id": "s-new"})
	if errText != "" {
		t.Fatal(errText)
	}
	notes := out["notes"].([]any)
	if len(notes) != 2 {
		t.Fatalf("notes %v", notes)
	}
	if n := notes[0].(map[string]any); n["fragment"] != true {
		t.Errorf("newest first, marked fragment: %v", n)
	}
	if txt := notes[1].(map[string]any)["text"].(string); !strings.Contains(txt, "[redacted: ") {
		t.Errorf("not redacted: %q", txt)
	}
}

func TestSearchProse(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "search_prose", map[string]any{"query": "pagination"})
	if errText != "" {
		t.Fatal(errText)
	}
	notes := out["notes"].([]any)
	if len(notes) != 1 || notes[0].(map[string]any)["session_id"] != "s-other" {
		t.Errorf("notes %v", notes)
	}
	if _, errText := f.call(t, "search_prose", map[string]any{}); errText == "" {
		t.Error("an empty query was accepted")
	}
}

func TestCost(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "cost", map[string]any{"days": 3})
	if errText != "" {
		t.Fatal(errText)
	}
	total := out["total"].(map[string]any)
	if total["cost_usd"].(float64) != 1.5 || total["tokens"].(float64) != 1500 {
		t.Errorf("this repository's total %v", total)
	}
	if bm := out["by_model"].([]any); len(bm) != 2 || bm[0].(map[string]any)["model"] != "claude-opus-4-1" {
		t.Errorf("by model %v", bm)
	}
	out, _ = f.call(t, "cost", map[string]any{"all_repos": true})
	if out["total"].(map[string]any)["cost_usd"].(float64) != 10.5 {
		t.Errorf("all repos %v", out["total"])
	}
	if bp := out["by_project"].([]any); len(bp) != 2 || bp[0].(map[string]any)["project"] != "elsewhere" {
		t.Errorf("by project %v", bp)
	}
}

func TestCIStatusWithoutARemote(t *testing.T) {
	f := newFixture(t)
	_, errText := f.call(t, "ci_status", map[string]any{})
	if !strings.Contains(errText, "no git remote") {
		t.Errorf("want the no-remote answer, got %q", errText)
	}
	_, errText = f.call(t, "ci_status", map[string]any{"repo": t.TempDir()})
	if !strings.Contains(errText, "no session") {
		t.Errorf("want the no-session answer, got %q", errText)
	}
}

func TestLoopAlerts(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "loop_alerts", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	alerts := out["alerts"].([]any)
	if len(alerts) != 1 {
		t.Fatalf("alerts %v", alerts)
	}
	a := alerts[0].(map[string]any)
	l := a["loop"].(map[string]any)
	if a["session_id"] != "s-new" || l["tool"] != "Bash" || l["count"].(float64) != 7 || l["reread_tax_usd"].(float64) != 0.42 {
		t.Errorf("alert %v", a)
	}
	if !strings.Contains(l["sample"].(string), "[redacted: ") {
		t.Errorf("sample not redacted: %v", l["sample"])
	}
}

func TestDaemonDownIsAToolError(t *testing.T) {
	c := &Client{Base: func() (string, error) { return "", ErrNotRunning }}
	s := &Server{}
	for _, tl := range Tools(c, t.TempDir()) {
		args := `{"session_id":"x","query":"x","id":1}`
		res := s.call(context.Background(), tl, json.RawMessage(args))
		if res["isError"] != true {
			t.Errorf("%s: not an error while the daemon is down", tl.Name)
			continue
		}
		if txt := res["content"].([]map[string]any)[0]["text"].(string); !strings.Contains(txt, "caprock up") {
			t.Errorf("%s: %q does not say how to start it", tl.Name, txt)
		}
	}
}

func TestMCPRespectsVaultConsent(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Private journal.md"), []byte("Vaultconfidentialword #private-tag"), 0600); err != nil {
		t.Fatal(err)
	}
	svc := &obsidian.Service{Store: f.st}
	v, _, err := svc.Add(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := f.st.DB().QueryRow(`SELECT id FROM brain_nodes WHERE kind = 'note'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	out, msg := f.call(t, "search_memories", map[string]any{"query": "Vaultconfidentialword"})
	if msg != "" || len(out["memories"].([]any)) != 0 {
		t.Fatalf("private search: %v %s", out, msg)
	}
	if _, msg := f.call(t, "get_memory", map[string]any{"id": id}); !strings.Contains(msg, "not found") {
		t.Fatalf("private id: %s", msg)
	}
	if _, err := svc.SetAgents(context.Background(), v.ID, true); err != nil {
		t.Fatal(err)
	}
	out, msg = f.call(t, "get_memory", map[string]any{"id": id})
	if msg != "" || !strings.Contains(out["memory"].(map[string]any)["summary"].(string), "Vaultconfidentialword") {
		t.Fatalf("allowed read: %v %s", out, msg)
	}
	if _, err := svc.SetAgents(context.Background(), v.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, msg := f.call(t, "get_memory", map[string]any{"id": id}); !strings.Contains(msg, "not found") {
		t.Fatalf("revoked read: %s", msg)
	}
}

func TestMemoryTopicsOfOneProject(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "memory_topics", map[string]any{"project": "elsewhere"})
	if errText != "" {
		t.Fatal(errText)
	}
	if out["memories"].(float64) != 1 {
		t.Errorf("memories %v, want the project's 1, not the global 2", out["memories"])
	}
	ps := out["projects"].([]any)
	if len(ps) != 1 || ps[0].(map[string]any)["project"] != "elsewhere" {
		t.Errorf("projects %v, want only elsewhere", ps)
	}
	if _, errText := f.call(t, "memory_topics", map[string]any{"project": "no-such-project"}); !strings.Contains(errText, "no project named") || !strings.Contains(errText, "elsewhere") {
		t.Errorf("unknown project: %q", errText)
	}
}

// A project name 2nd Brain does not hold is an error that names the ones it
// does, not an empty list that reads as "nothing was decided".
func TestUnknownProjectNamesTheKnownOnes(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"search_memories", "current_decisions", "memory_topics"} {
		_, errText := f.call(t, name, map[string]any{"project": "Elsewhere"})
		if !strings.Contains(errText, `no project named "Elsewhere"`) || !strings.Contains(errText, `Did you mean "elsewhere"?`) ||
			!strings.Contains(errText, f.project) || !strings.Contains(errText, "Omit project") {
			t.Errorf("%s: %q", name, errText)
		}
	}
	// A known project with nothing that matches is an ordinary empty answer.
	out, errText := f.call(t, "search_memories", map[string]any{"project": "elsewhere", "query": "zebra"})
	if errText != "" || len(out["memories"].([]any)) != 0 {
		t.Errorf("known project, no match: %v %q", out, errText)
	}
	// The repository the server runs in, with no decision, says where else to look.
	ctx := context.Background()
	if _, err := f.st.DB().ExecContext(ctx, `DELETE FROM brain_nodes WHERE kind = 'decision' AND project = ?`, f.project); err != nil {
		t.Fatal(err)
	}
	out, errText = f.call(t, "current_decisions", map[string]any{})
	if errText != "" || !strings.Contains(out["note"].(string), "search_memories") {
		t.Errorf("no decisions here: %v %q", out, errText)
	}
}

// A word 2nd Brain does not hold finds its near spellings; each memory says
// it matched close, and the answer says the word itself was not found, so an
// agent does not take "work" for "werk".
func TestSearchMemoriesSaysWhenAWordHasNoExactMatch(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, title := range []string{"Work queue drains on restart", "Deploy from the work branch"} {
		if _, _, err := store.InsertBrainNode(ctx, f.st.DB(), store.BrainNode{Kind: store.BrainFinding, Title: title, Source: store.BrainSource{Project: "elsewhere"}}, time.Now().UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	out, errText := f.call(t, "search_memories", map[string]any{"query": "werk"})
	if errText != "" {
		t.Fatal(errText)
	}
	mems := out["memories"].([]any)
	if len(mems) != 2 {
		t.Fatalf("memories %v", mems)
	}
	for _, x := range mems {
		m := x.(map[string]any)
		if m["match"] != "close" || fmt.Sprint(m["matched_words"]) != "[work]" {
			t.Errorf("memory %v", m)
		}
	}
	tm := out["term_matches"].([]any)
	if len(tm) != 1 || tm[0].(map[string]any)["term"] != "werk" || tm[0].(map[string]any)["exact"] != 0.0 || tm[0].(map[string]any)["close"] != 2.0 {
		t.Errorf("term_matches %v", tm)
	}
	if h, _ := out["hint"].(string); h != "'werk' has no exact match; results are near spellings ('work'). Treat as not found unless one plainly fits." {
		t.Errorf("hint %q", h)
	}
	out, _ = f.call(t, "search_memories", map[string]any{"query": "work"})
	if _, ok := out["hint"]; ok {
		t.Errorf("an exact search has no hint: %v", out["hint"])
	}
	if m := out["memories"].([]any)[0].(map[string]any); m["match"] != "exact" || fmt.Sprint(m["matched_words"]) != "[work]" {
		t.Errorf("exact memory %v", m)
	}
	out, _ = f.call(t, "search_memories", map[string]any{})
	if _, ok := out["term_matches"]; ok || out["memories"].([]any)[0].(map[string]any)["match"] != nil {
		t.Errorf("no query, no match fields: %v", out)
	}
}

// cost says what it was priced with, and that a repository's figure is
// partial when some of its tokens are of a model with no price.
func TestCostSaysPricingVersionAndPartial(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "cost", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	if v, _ := out["pricing_version"].(string); v == "" || out["partial"] != false {
		t.Errorf("priced: %v %v", out["pricing_version"], out["partial"])
	}
	day := time.Now().Format("2006-01-02")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/stats/daily", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `[{"day":%q,"project":"acme-api","model":"claude-opus-4-1","tokens_total":100,"cost_usd":1},`+
			`{"day":%q,"project":"acme-api","model":"mystery-9","tokens_total":40,"cost_usd":0},`+
			`{"day":%q,"project":"other","model":"other-model","tokens_total":7,"cost_usd":0}]`, day, day, day)
	})
	mux.HandleFunc("GET /v1/stats/summary", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"pricing_version":"2026-11-01","unpriced":{"turns":3,"tokens":47,"models":["mystery-9","other-model"]}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	root := filepath.Join(t.TempDir(), "acme-api")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	var costTool Tool
	for _, tl := range Tools(&Client{Base: func() (string, error) { return srv.URL, nil }}, root) {
		if tl.Name == "cost" {
			costTool = tl
		}
	}
	res := (&Server{}).call(context.Background(), costTool, json.RawMessage(`{}`))
	var got map[string]any
	if err := json.Unmarshal([]byte(res["content"].([]map[string]any)[0]["text"].(string)), &got); err != nil {
		t.Fatal(err)
	}
	if got["pricing_version"] != "2026-11-01" || got["partial"] != true || fmt.Sprint(got["unpriced"]) != "map[models:[mystery-9] tokens:40]" {
		t.Errorf("partial: %v", got)
	}
}

// cost says whose sessions it counts only when asked about a whole team, and
// where a team's total is depends on whether this computer has joined one.
func TestCostSaysWhoseSessionsForAWholeTeam(t *testing.T) {
	f := newFixture(t)
	const own = "These figures count the sessions recorded by this Caprock only, not teammates'."
	solo, joined, broken := t.TempDir(), t.TempDir(), t.TempDir()
	if err := team.Save(joined, team.State{Server: "https://teams.example.com", MachineID: "m1"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, team.StateFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	in := func(dir string, err error) map[string]Tool {
		ts := &tools{c: f.c, cwd: f.repo, now: time.Now, dataDir: func() (string, error) { return dir, err }}
		out := map[string]Tool{}
		for _, tl := range ts.list() {
			out[tl.Name] = tl
		}
		return out
	}
	for _, args := range []map[string]any{{}, {"whole_team": false}} {
		out, errText := callTool(t, in(solo, nil), "cost", args)
		if errText != "" {
			t.Fatal(errText)
		}
		if v, ok := out["scope"]; ok {
			t.Errorf("%v: scope %v", args, v)
		}
	}
	for _, c := range []struct {
		name string
		ts   map[string]Tool
		want string
	}{
		{"not joined", in(solo, nil), own + " A whole team's total comes from a Caprock Teams server, which a team runs itself, " +
			"free for up to 5 developers: https://caprock.dev/teams/?ref=mcp-team#pricing"},
		{"joined", in(joined, nil), own + " Your team's total is on your Caprock Teams server."},
		{"state unreadable", in(broken, nil), own},
		{"no data directory", in("", errors.New("no home")), own},
	} {
		out, errText := callTool(t, c.ts, "cost", map[string]any{"whole_team": true})
		if errText != "" {
			t.Fatal(errText)
		}
		if out["scope"] != c.want {
			t.Errorf("%s: %q, want %q", c.name, out["scope"], c.want)
		}
	}
}

func TestSessionSummaryCapsTheFileList(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const n = 4172
	for i := range n {
		if _, err := store.TouchFile(ctx, f.st.DB(), "s-new", fmt.Sprintf("/repo/file-%04d.go", i), int64(1000+i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.AddStats(ctx, f.st.DB(), store.Stats{SessionID: "s-new", FilesTouched: n}); err != nil {
		t.Fatal(err)
	}
	out, errText := f.call(t, "session_summary", map[string]any{"session_id": "s-new"})
	if errText != "" {
		t.Fatal(errText)
	}
	files := out["files"].([]any)
	if len(files) != maxFiles || files[0] != fmt.Sprintf("/repo/file-%04d.go", n-1) {
		t.Fatalf("files: %d, first %v; want %d, the latest first", len(files), files[0], maxFiles)
	}
	if out["files_not_shown"].(float64) != n-maxFiles {
		t.Errorf("files_not_shown %v, want %d", out["files_not_shown"], n-maxFiles)
	}
	if note, _ := out["files_note"].(string); !strings.Contains(note, fmt.Sprintf("+%d more", n-maxFiles)) {
		t.Errorf("files_note %q", note)
	}
	if b, _ := json.Marshal(out); len(b) > 8<<10 {
		t.Errorf("answer is %d bytes", len(b))
	}
}
