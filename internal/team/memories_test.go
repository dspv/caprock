package team

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

// memServer is a team server that keeps what it was sent, byte for byte.
type memServer struct {
	features  []string
	memories  teamapi.MemoriesResponse
	states    []teamapi.ProposalState
	proposals []string
	asked304  int
}

func (m *memServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("GET "+teamapi.PathHello, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, teamapi.Hello{Product: "caprock-teams", Majors: []int{1}, Features: m.features})
	})
	mux.HandleFunc("GET "+teamapi.PathMemories, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"`+m.memories.Version+`"` {
			m.asked304++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		reply(w, m.memories)
	})
	mux.HandleFunc("GET "+teamapi.PathProposals, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, teamapi.ProposalsResponse{Proposals: m.states})
	})
	mux.HandleFunc("POST "+teamapi.PathProposals, func(w http.ResponseWriter, r *http.Request) {
		var raw json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&raw)
		m.proposals = append(m.proposals, string(raw))
		reply(w, teamapi.ProposalState{State: teamapi.ProposalPending})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type fixedSecret struct{}

func (fixedSecret) Get(context.Context) (string, error) { return "sec", nil }
func (fixedSecret) Set(context.Context, string) error   { return nil }
func (fixedSecret) Kind() string                        { return "file" }
func (fixedSecret) Delete(context.Context) error        { return nil }

func memCtl(t *testing.T, m *memServer, edit func(*State)) *Controller {
	t.Helper()
	srv := m.start(t)
	dir := t.TempDir()
	st := State{Server: srv.URL, Team: "Platform", MachineID: "m1", Receive: true}
	if edit != nil {
		edit(&st)
	}
	if err := Save(dir, st); err != nil {
		t.Fatal(err)
	}
	return &Controller{DataDir: dir, Store: openStore(t), Secret: fixedSecret{}, Git: fakeGit{"/w/svc": {"https://github.com/ex/svc", "me@ex.com"}}}
}

func addMemory(t *testing.T, st *store.Store, n store.BrainNode) int64 {
	t.Helper()
	var id int64
	if err := st.WithTx(context.Background(), func(q store.Querier) error {
		got, _, err := store.InsertBrainNode(context.Background(), q, n, 1)
		id = got.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func round(t *testing.T, c *Controller) {
	t.Helper()
	s := &Service{DataDir: c.DataDir, Store: c.Store, Secret: c.Secret, Git: c.Git, Now: func() time.Time { return t0 }}
	if err := s.Round(context.Background()); err != nil && !errors.Is(err, errOff) {
		t.Fatal(err)
	}
}

func TestTeamMemoriesComeDownWithinTheLimitsAndGo(t *testing.T) {
	m := &memServer{memories: teamapi.MemoriesResponse{Version: "v1", Memories: []teamapi.Memory{
		{ID: "a", Kind: "decision", Title: "Errors are 422", Text: "Validation errors return 422.", UpdatedAt: 2},
		{ID: "b", Kind: "decision", Title: "Errors are 400", SupersededBy: "a", UpdatedAt: 1},
		{ID: "c", Kind: "odd", Title: strings.Repeat("x", 300), Text: strings.Repeat("y", 9000)},
		{ID: "", Title: "no id"}, {ID: "d", Title: "  "},
	}}}
	c := memCtl(t, m, nil)
	round(t, c)
	got, err := LoadMemories(c.DataDir)
	if err != nil || len(got.Memories) != 3 {
		t.Fatalf("%v %+v", err, got)
	}
	if x := got.Memories[2]; len(x.Title) != teamapi.MaxMemoryTitle || len(x.Text) != teamapi.MaxMemoryText || x.Kind != teamapi.MemoryFinding {
		t.Errorf("limits: %d %d %s", len(x.Title), len(x.Text), x.Kind)
	}
	round(t, c)
	if m.asked304 != 1 {
		t.Errorf("an unchanged set was sent again: %d", m.asked304)
	}
	if v, err := c.Shared(context.Background()); err != nil || len(v.Memories) != 2 {
		t.Errorf("current = %+v %v", v.Memories, err)
	}
	off := false
	if _, err := c.Patch(context.Background(), Patch{Receive: &off}); err != nil {
		t.Fatal(err)
	}
	round(t, c)
	if _, err := os.Stat(filepath.Join(c.DataDir, MemoriesFile)); !os.IsNotExist(err) {
		t.Errorf("Receive off left the memories: %v", err)
	}
}

func TestSearchMemoriesRanksByWords(t *testing.T) {
	all := []teamapi.Memory{
		{ID: "old", Title: "Errors are 400", Text: "every API error", SupersededBy: "new", UpdatedAt: 1},
		{ID: "new", Title: "Validation errors are 422", Text: "the API answers 422", UpdatedAt: 2},
		{ID: "dep", Title: "Deployments go out on Tuesday", UpdatedAt: 3},
	}
	ids := func(q string) string {
		var out []string
		for _, m := range SearchMemories(all, q, 5) {
			out = append(out, m.ID)
		}
		return strings.Join(out, ",")
	}
	for q, want := range map[string]string{"validation errors": "new,old", "deploy": "dep", "ERRORS": "new,old", "nothing": "", "": "dep,new", "a": "dep,new"} {
		if got := ids(q); got != want {
			t.Errorf("%q = %s, want %s", q, got, want)
		}
	}
}

// What is sent is what the form held, and nothing else of the memory.
func TestAProposalIsExactlyTheForm(t *testing.T) {
	ctx := context.Background()
	m := &memServer{features: []string{teamapi.FeatureProposals}}
	c := memCtl(t, m, nil)
	addSession(t, c.Store, 1, "sess-1", "claude", "/w/svc", "/w/svc", "feat/x")
	id := addMemory(t, c.Store, store.BrainNode{Kind: store.BrainDecision, Title: "Errors are 422", Summary: "Validation errors return 422.",
		Source: store.BrainSource{SessionID: "sess-1", Project: "svc"}})
	d, err := c.Draft(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != "decision" || d.Title != "Errors are 422" || d.Text != "Validation errors return 422." || d.Repo == "" || d.Team != "Platform" {
		t.Fatalf("draft = %+v", d)
	}
	if len(m.proposals) != 0 {
		t.Fatal("asking for the form sent something")
	}
	got, err := c.Propose(ctx, Proposing{Memory: id, Kind: "convention", Title: " Errors are 422 ", Text: "They return 422.", Supersedes: "old", Base: 3})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"` + got.ID + `","kind":"convention","title":"Errors are 422","text":"They return 422.","repo":"` + d.Repo + `","supersedes":"old","base":3}`
	if len(m.proposals) != 1 || m.proposals[0] != want {
		t.Fatalf("sent %v\nwant %s", m.proposals, want)
	}
	var why ErrPropose
	if _, err := c.Propose(ctx, Proposing{Memory: id, Kind: "decision", Title: "Again"}); !errors.As(err, &why) {
		t.Errorf("a second one while the first waits: %v", err)
	}
	// The answer comes with a round, even with nothing else switched on.
	off := false
	if _, err := c.Patch(ctx, Patch{Receive: &off}); err != nil {
		t.Fatal(err)
	}
	m.states = []teamapi.ProposalState{{ID: got.ID, State: teamapi.ProposalRejected, Reason: "only for tests", UpdatedAt: 9}}
	round(t, c)
	v, err := c.Shared(ctx)
	if err != nil || len(v.Proposals) != 1 || v.Proposals[0].State != teamapi.ProposalRejected || v.Proposals[0].Reason != "only for tests" {
		t.Fatalf("%+v %v", v.Proposals, err)
	}
	if n, err := store.GetBrainNode(ctx, c.Store.DB(), id); err != nil || n.Title != "Errors are 422" || n.SupersededBy != 0 {
		t.Errorf("the user's own memory changed: %+v %v", n, err)
	}
	if _, err := c.Propose(ctx, Proposing{Memory: id, Kind: "decision", Title: "Errors are 422", Everywhere: true}); err != nil {
		t.Errorf("after a no it can be proposed again: %v", err)
	}
	if last := m.proposals[len(m.proposals)-1]; strings.Contains(last, "repo") {
		t.Errorf("everywhere still names the repository: %s", last)
	}
	if err := Forget(ctx, c.DataDir, nil); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(c.DataDir); slices.ContainsFunc(left, func(e os.DirEntry) bool { return strings.HasPrefix(e.Name(), "team") }) {
		t.Errorf("leaving left %v", left)
	}
}

func TestWhatCannotBeProposed(t *testing.T) {
	ctx := context.Background()
	m := &memServer{features: []string{teamapi.FeatureProposals}}
	c := memCtl(t, m, func(s *State) { s.Exclude = []string{"/w/secret"} })
	addSession(t, c.Store, 1, "s-home", "claude", "/home/me/diary", "", "")
	addSession(t, c.Store, 2, "s-secret", "claude", "/w/secret/api", "/w/secret/api", "")
	if _, err := c.Store.DB().ExecContext(ctx, `INSERT INTO folder_labels(dir, label, updated_at) VALUES ('/home/me', 'personal', 1)`); err != nil {
		t.Fatal(err)
	}
	mem := func(kind, title, session, imported string) int64 {
		id := addMemory(t, c.Store, store.BrainNode{Kind: kind, Title: title, Source: store.BrainSource{SessionID: session}})
		if imported != "" {
			if _, err := c.Store.DB().ExecContext(ctx, `UPDATE brain_nodes SET imported_from = ? WHERE id = ?`, imported, id); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	for name, id := range map[string]int64{
		"a folder labelled Personal": mem(store.BrainDecision, "one", "s-home", ""),
		"an excluded folder":         mem(store.BrainDecision, "two", "s-secret", ""),
		"a session not here":         mem(store.BrainDecision, "three", "s-elsewhere", ""),
		"read from Omi":              mem(store.BrainFinding, "four", "", store.ImportedFromOmi),
		"a topic":                    mem(store.BrainTopic, "five", "", ""),
	} {
		var why ErrPropose
		if _, err := c.Draft(ctx, id); !errors.As(err, &why) {
			t.Errorf("%s: the form opened (%v)", name, err)
		}
		if _, err := c.Propose(ctx, Proposing{Memory: id, Kind: "decision", Title: "T"}); !errors.As(err, &why) {
			t.Errorf("%s: it was sent (%v)", name, err)
		}
	}
	ok := mem(store.BrainDecision, "fine", "", "")
	for name, in := range map[string]Proposing{
		"a key typed into the form": {Memory: ok, Kind: "decision", Title: "Key", Text: "password: hunter2hunter2"},
		"an unknown kind":           {Memory: ok, Kind: "rumour", Title: "T"},
		"no title":                  {Memory: ok, Kind: "decision", Title: "  "},
		"too long":                  {Memory: ok, Kind: "decision", Title: "T", Text: strings.Repeat("x", teamapi.MaxMemoryText+1)},
	} {
		var why ErrPropose
		if _, err := c.Propose(ctx, in); !errors.As(err, &why) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(m.proposals) != 0 {
		t.Errorf("sent: %v", m.proposals)
	}
	m.features = nil
	var why ErrPropose
	if _, err := c.Draft(ctx, ok); !errors.As(err, &why) {
		t.Errorf("an older server: %v", err)
	}
}
