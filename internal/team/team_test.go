package team

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

type fakeGit map[string][2]string // root → {remote, email}

func (f fakeGit) Remote(_ context.Context, root string) string { return f[root][0] }
func (f fakeGit) Email(_ context.Context, root string) string  { return f[root][1] }
func (f fakeGit) Commits(_ context.Context, root, _ string, from, to time.Time) []Commit {
	var out []Commit
	for _, c := range fakeCommits[root] {
		if !c.At.Before(from) && c.At.Before(to) {
			out = append(out, c)
		}
	}
	return out
}

var fakeCommits = map[string][]Commit{}

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "c.db"), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func addSession(t *testing.T, st *store.Store, sid int64, id, agent, cwd, root, branch string) {
	t.Helper()
	_, err := st.DB().Exec(`INSERT INTO sessions(sid, session_id, agent, cwd, repo_root, git_branch, started_at, last_event_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, sid, id, agent, cwd, root, branch, t0.UnixMilli(), t0.Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
}

// addTurn stores one assistant turn; cost < 0 stores it unpriced.
func addTurn(t *testing.T, st *store.Store, sid int64, ts time.Time, model string, in, out, cr int64, cost float64) int64 {
	t.Helper()
	var c any = cost
	if cost < 0 {
		c = nil
	}
	r, err := st.DB().Exec(`INSERT INTO events(ts, sid, source, kind, payload, tokens_in, tokens_out, cache_read, cache_write, cost_usd, model)
		VALUES (?, ?, 'transcript', 'turn.assistant', '{"text":"SECRET PROMPT TEXT"}', ?, ?, ?, 0, ?, ?)`,
		ts.UnixMilli(), sid, in, out, cr, c, model)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

func table(t *testing.T) *cost.Table {
	t.Helper()
	tb, err := cost.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func baseState() State {
	return State{Server: "https://teams.example.com", MachineID: "m1", Report: true, Receive: true}
}

func TestBuildAggregatesPerSessionHourModel(t *testing.T) {
	st := openStore(t)
	addSession(t, st, 1, "sess-a", "claude", "/Users/dev/work/service", "/Users/dev/work/service", "feat/x")
	addTurn(t, st, 1, t0.Add(5*time.Minute), "claude-opus-4-5", 10, 20, 1000, 0.5)
	addTurn(t, st, 1, t0.Add(10*time.Minute), "claude-opus-4-5", 1, 2, 3, 0.25)
	addTurn(t, st, 1, t0.Add(70*time.Minute), "claude-opus-4-5", 1, 1, 0, -1)
	g := fakeGit{"/Users/dev/work/service": {"https://github.com/example/service", "dev@example.com"}}

	b, err := Build(context.Background(), st.DB(), Params{Table: table(t), Git: g, Now: t0.Add(2 * time.Hour)}, baseState())
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Buckets) != 2 {
		t.Fatalf("buckets = %d, want 2 (two hours): %+v", len(b.Buckets), b.Buckets)
	}
	h := b.Buckets[0]
	if h.Hour != t0.Unix() || h.Turns != 2 || h.TokensIn != 11 || h.CacheRead != 1003 || h.CostUSD != 0.75 {
		t.Errorf("first hour = %+v", h)
	}
	if h.Repo != "https://github.com/example/service" || h.Email != "dev@example.com" || h.Branch != "feat/x" || h.Dir != "service" {
		t.Errorf("identifiers = %+v", h)
	}
	if h.RereadUSD <= 0 {
		t.Errorf("reread_usd = %v, want priced", h.RereadUSD)
	}
	if b.Buckets[1].UnpricedTurns != 1 || b.Buckets[1].CostUSD != 0 {
		t.Errorf("unpriced hour = %+v", b.Buckets[1])
	}
}

// The payload never carries an event's payload, a full path or a prompt.
func TestBuildCarriesNoContentOrPath(t *testing.T) {
	st := openStore(t)
	addSession(t, st, 1, "sess-a", "claude", "/Users/alice/secret-client/app", "/Users/alice/secret-client/app", "main")
	addTurn(t, st, 1, t0, "claude-opus-4-5", 1, 1, 0, 0.1)
	b, err := Build(context.Background(), st.DB(), Params{Table: table(t), Git: fakeGit{}, Now: t0.Add(time.Hour)}, baseState())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(Pages(baseState(), b, "test"))
	for _, bad := range []string{"SECRET PROMPT", "/Users/alice", "secret-client"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("payload carries %q: %s", bad, raw)
		}
	}
}

func TestBuildHidesAndExcludes(t *testing.T) {
	st := openStore(t)
	addSession(t, st, 1, "a", "claude", "/w/service", "/w/service", "feat/secret-deal")
	addSession(t, st, 2, "b", "codex", "/w/excluded", "/w/excluded", "main")
	addSession(t, st, 3, "c", "claude", "/home/me/diary", "", "")
	for sid := int64(1); sid <= 3; sid++ {
		addTurn(t, st, sid, t0, "claude-opus-4-5", 1, 1, 0, 0.1)
	}
	if _, err := st.DB().Exec(`INSERT INTO folder_labels(dir, label, updated_at) VALUES ('/home/me', 'personal', 1)`); err != nil {
		t.Fatal(err)
	}
	g := fakeGit{"/w/service": {"https://github.com/ex/service", "me@ex.com"}, "/w/excluded": {"https://github.com/ex/excluded", "me@ex.com"}}
	s := baseState()
	s.HideEmail, s.HideBranch, s.HideDir = true, true, true
	s.Exclude = []string{"https://github.com/ex/excluded.git"}

	b, err := Build(context.Background(), st.DB(), Params{Table: table(t), Git: g, Now: t0.Add(time.Hour)}, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Buckets) != 1 || b.Skipped.Personal != 1 || b.Skipped.Excluded != 1 {
		t.Fatalf("buckets = %+v skipped = %+v", b.Buckets, b.Skipped)
	}
	bk := b.Buckets[0]
	if bk.Email != "" || !strings.HasPrefix(bk.Branch, "h:") || !strings.HasPrefix(bk.Dir, "h:") || strings.Contains(bk.Branch, "secret") {
		t.Errorf("hidden fields leaked: %+v", bk)
	}
}

// A turn that arrives late for an hour already reported re-sends that whole
// hour (the server replaces it), and nothing else.
func TestBuildResendsOnlyTouchedHoursInFull(t *testing.T) {
	st := openStore(t)
	addSession(t, st, 1, "a", "claude", "/w/s", "/w/s", "main")
	addTurn(t, st, 1, t0, "m", 1, 1, 0, 1)
	last := addTurn(t, st, 1, t0.Add(2*time.Hour), "m", 1, 1, 0, 1)
	s := baseState()
	s.Cursor = last
	addTurn(t, st, 1, t0.Add(10*time.Minute), "m", 1, 1, 0, 2) // late, first hour
	b, err := Build(context.Background(), st.DB(), Params{Table: nil, Git: fakeGit{}, Now: t0.Add(3 * time.Hour)}, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Buckets) != 1 || b.Buckets[0].Hour != t0.Unix() || b.Buckets[0].Turns != 2 || b.Buckets[0].CostUSD != 3 {
		t.Fatalf("buckets = %+v", b.Buckets)
	}
}

func TestBuildBackfillFloor(t *testing.T) {
	st := openStore(t)
	addSession(t, st, 1, "a", "claude", "/w/s", "/w/s", "main")
	addTurn(t, st, 1, t0.Add(-Backfill-time.Hour), "m", 1, 1, 0, 1)
	addTurn(t, st, 1, t0, "m", 1, 1, 0, 1)
	b, err := Build(context.Background(), st.DB(), Params{Table: nil, Git: fakeGit{}, Now: t0.Add(time.Hour)}, baseState())
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Buckets) != 1 {
		t.Fatalf("buckets = %d, want only the one inside the backfill window", len(b.Buckets))
	}
}

func TestCheckServerURL(t *testing.T) {
	ok := []string{"https://teams.example.com", "https://teams.example.com/", "http://127.0.0.1:8080", "http://localhost:9"}
	bad := []string{"http://teams.example.com", "ftp://x", "teams.example.com", "https://u:p@x.com", "https://x.com/?a=1"}
	for _, u := range ok {
		if _, err := CheckServerURL(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, u := range bad {
		if _, err := CheckServerURL(u); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
}

// fakeServer is a minimal Teams server that records what it received.
type fakeServer struct {
	mu      sync.Mutex
	reports []teamapi.UsageReport
	auth    []string
	status  int
}

func (f *fakeServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(teamapi.PathReport, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		if f.status != 0 {
			w.WriteHeader(f.status)
			_ = json.NewEncoder(w).Encode(teamapi.Error{Code: teamapi.CodeRevoked, Message: "revoked"})
			return
		}
		var rep teamapi.UsageReport
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &rep); err != nil {
			w.WriteHeader(400)
			return
		}
		f.reports = append(f.reports, rep)
		_ = json.NewEncoder(w).Encode(teamapi.ReportResponse{Accepted: len(rep.Buckets)})
	})
	return mux
}

func enrolledService(t *testing.T, srvURL string) (*Service, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st := openStore(t)
	s := baseState()
	s.Server = srvURL
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	sec := secret.File{Path: filepath.Join(dir, SecretItem.File)}
	if err := sec.Set(context.Background(), "machine-secret"); err != nil {
		t.Fatal(err)
	}
	return &Service{DataDir: dir, Store: st, Secret: sec, Git: fakeGit{}, Version: "test", Now: func() time.Time { return t0.Add(time.Hour) }}, st
}

func TestRoundSendsMovesCursorAndKeepsLastSent(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs.handler())
	defer srv.Close()
	svc, st := enrolledService(t, srv.URL)
	addSession(t, st, 1, "a", "claude", "/w/s", "/w/s", "main")
	last := addTurn(t, st, 1, t0, "m", 1, 1, 0, 1)

	if err := svc.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fs.reports) != 1 || len(fs.reports[0].Buckets) != 1 || fs.auth[0] != "Bearer machine-secret" {
		t.Fatalf("server got %+v auth %v", fs.reports, fs.auth)
	}
	s, _ := Load(svc.DataDir)
	if s.Cursor != last || s.LastSent == 0 || s.LastErr != "" {
		t.Errorf("state after round = %+v", s)
	}
	if _, err := os.Stat(filepath.Join(svc.DataDir, LastSentFile)); err != nil {
		t.Errorf("last sent copy: %v", err)
	}
	// Nothing new: nothing sent.
	if err := svc.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fs.reports) != 1 {
		t.Errorf("an unchanged database was sent again")
	}
}

func TestRoundStopsReportingWhenRevoked(t *testing.T) {
	fs := &fakeServer{status: http.StatusUnauthorized}
	srv := httptest.NewServer(fs.handler())
	defer srv.Close()
	svc, st := enrolledService(t, srv.URL)
	addSession(t, st, 1, "a", "claude", "/w/s", "/w/s", "main")
	addTurn(t, st, 1, t0, "m", 1, 1, 0, 1)
	if err := svc.Round(context.Background()); err == nil {
		t.Fatal("want an error")
	}
	s, _ := Load(svc.DataDir)
	if s.Report || s.Cursor != 0 || s.LastErr == "" {
		t.Errorf("state after revoke = %+v", s)
	}
}

func TestReportPagesAtMaxBuckets(t *testing.T) {
	b := Batch{Buckets: make([]teamapi.Bucket, teamapi.MaxBuckets*2+1)}
	pages := Pages(baseState(), b, "v")
	if len(pages) != 3 || len(pages[2].Buckets) != 1 {
		t.Fatalf("pages = %d", len(pages))
	}
}

// Commits (hashes only) and loops (tool, calls, re-read tax) land on the
// bucket of the hour they happened in; the command never does.
func TestBuildAttachesCommitsAndLoops(t *testing.T) {
	st := openStore(t)
	addSession(t, st, 1, "a", "claude", "/w/s", "/w/s", "main")
	addTurn(t, st, 1, t0.Add(time.Minute), "claude-opus-4-5", 1, 1, 0, 0.1)
	for i := 0; i < 6; i++ {
		if _, err := st.DB().Exec(`INSERT INTO events(ts, sid, source, kind, tool, payload) VALUES (?, 1, 'hook', 'tool.pre', 'Bash', ?)`,
			t0.Add(2*time.Minute+time.Duration(i)*20*time.Second).UnixMilli(), `{"tool_input":{"command":"go test ./secret-pkg/..."}}`); err != nil {
			t.Fatal(err)
		}
	}
	sha := strings.Repeat("ab", 20)
	fakeCommits["/w/s"] = []Commit{{SHA: sha, At: t0.Add(20 * time.Minute)}, {SHA: strings.Repeat("cd", 20), At: t0.Add(-3 * time.Hour)}}
	t.Cleanup(func() { delete(fakeCommits, "/w/s") })
	g := fakeGit{"/w/s": {"https://github.com/ex/s", "me@ex.com"}}

	b, err := Build(context.Background(), st.DB(), Params{Table: table(t), Git: g, LoopK: 5, LoopWindow: 3 * time.Minute, Now: t0.Add(time.Hour)}, baseState())
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Buckets) != 1 {
		t.Fatalf("buckets = %+v", b.Buckets)
	}
	bk := b.Buckets[0]
	if len(bk.Commits) != 1 || bk.Commits[0] != sha {
		t.Errorf("commits = %v, want only the one inside the hour", bk.Commits)
	}
	if len(bk.Loops) != 1 || bk.Loops[0].Tool != "Bash" || bk.Loops[0].Calls != 6 {
		t.Errorf("loops = %+v", bk.Loops)
	}
	raw, _ := json.Marshal(b.Buckets)
	if strings.Contains(string(raw), "secret-pkg") || strings.Contains(string(raw), "go test") {
		t.Errorf("a loop's command left the laptop: %s", raw)
	}
}
