package brainsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/store"
)

func open(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "caprock.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func memory(t *testing.T, s *store.Store, kind, title, project string) store.BrainNode {
	t.Helper()
	n, _, err := store.InsertBrainNode(context.Background(), s.DB(), store.BrainNode{Kind: kind, Title: title, Source: store.BrainSource{Project: project}}, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func has(t *testing.T, s *store.Store, title string) (bool, string) {
	t.Helper()
	var origin string
	err := s.DB().QueryRow(`SELECT origin FROM brain_nodes WHERE title = ?`, title).Scan(&origin)
	if err != nil {
		return false, ""
	}
	return true, origin
}

// fakeLink is the end-to-end link to one computer: each request goes to that
// computer's Reader as the paired device "dev-home" would, through JSON, as
// the channel carries it. offline drops it before it arrives; lose drops
// the answer after the reader acted on it.
type fakeLink struct {
	reader  *Reader
	id      string
	offline atomic.Bool
	lose    atomic.Bool
	calls   atomic.Int32
	// onWire, when set, runs after the reader answered and before the
	// answer reaches the home: the moment the round is on the network.
	onWire func()
}

func (l *fakeLink) List() []peers.Status {
	return []peers.Status{{ID: l.id, Name: "PC1", Kind: "machine", Status: "online"}}
}

func (l *fakeLink) Check(context.Context, string) (peers.Status, error) { return l.List()[0], nil }

func (l *fakeLink) Do(id string, r *http.Request) (*http.Response, error) {
	l.calls.Add(1)
	if id != l.id || l.offline.Load() {
		return nil, errors.New("offline: the relay says the computer is not connected")
	}
	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, err
	}
	res, err := l.reader.Serve(r.Context(), Caller{Device: "dev-home", Name: "MacBook"}, req)
	if err != nil {
		return nil, err
	}
	if l.onWire != nil {
		l.onWire()
	}
	if l.lose.Load() {
		return nil, errors.New("the channel closed before the answer")
	}
	b, _ := json.Marshal(res)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(b))}, nil
}

type pair struct {
	home   *Home
	reader *Reader
	link   *fakeLink
	hs, rs *store.Store
	now    time.Time
	mu     sync.Mutex
	rHome  string
	rOn    atomic.Bool
}

func newPair(t *testing.T) *pair {
	p := &pair{hs: open(t), rs: open(t), now: time.Now(), rHome: "dev-home"}
	p.rOn.Store(true)
	clock := func() time.Time { p.mu.Lock(); defer p.mu.Unlock(); return p.now }
	p.reader = &Reader{Store: p.rs, On: p.rOn.Load, Name: func() string { return "PC1" }, Now: clock,
		Home:  func() (string, string) { p.mu.Lock(); defer p.mu.Unlock(); return p.rHome, "MacBook" },
		Scope: func() store.BrainSyncScope { return store.BrainSyncScope{} }}
	p.link = &fakeLink{reader: p.reader, id: "machine-pc1"}
	p.home = &Home{Store: p.hs, Link: p.link, On: func() bool { return true }, Shares: func(context.Context, peers.Status) bool { return true }, Name: func() string { return "MacBook" }, Now: clock,
		Scope: func() store.BrainSyncScope { return store.BrainSyncScope{} }}
	return p
}

func (p *pair) state(t *testing.T) MachineState {
	t.Helper()
	st := p.home.States()
	if len(st) != 1 {
		t.Fatalf("states: %+v", st)
	}
	return st[0]
}

// One round makes the two brains one: the home's memories reach the reader
// and the reader's reach the home, each marked with where it came from; a
// second round moves nothing.
func TestOneRoundMakesOneBrain(t *testing.T) {
	ctx := context.Background()
	p := newPair(t)
	memory(t, p.hs, store.BrainDecision, "VoxDei ships on Fridays", "voxdei")
	memory(t, p.rs, store.BrainFinding, "The PC build needs CGO off", "app")
	p.home.RoundAll(ctx)
	if st := p.state(t); st.State != "sharing" || st.Sent != 1 || st.Taken != 1 {
		t.Fatalf("after a round: %+v", st)
	}
	hid, _ := store.BrainSyncID(ctx, p.hs.DB())
	rid, _ := store.BrainSyncID(ctx, p.rs.DB())
	if ok, origin := has(t, p.rs, "VoxDei ships on Fridays"); !ok || origin != hid {
		t.Fatalf("the reader lacks the home's memory (%v, %q)", ok, origin)
	}
	if ok, origin := has(t, p.hs, "The PC build needs CGO off"); !ok || origin != rid {
		t.Fatalf("the home did not learn the reader's (%v, %q)", ok, origin)
	}
	h1, _ := store.BrainChangesHead(ctx, p.hs.DB())
	r1, _ := store.BrainChangesHead(ctx, p.rs.DB())
	p.home.RoundAll(ctx)
	h2, _ := store.BrainChangesHead(ctx, p.hs.DB())
	r2, _ := store.BrainChangesHead(ctx, p.rs.DB())
	if st := p.state(t); st.Sent != 1 || st.Taken != 1 || h1 != h2 || r1 != r2 {
		t.Fatalf("a second round moved something: %+v, heads %d→%d %d→%d", st, h1, h2, r1, r2)
	}
	// The reader says who its home is and that it was heard from now.
	hs, err := HomeOf(ctx, p.rs.DB(), "dev-home", "MacBook", false, p.now)
	if err != nil || hs.Stale || hs.Memories != 1 || hs.LastHeard == 0 {
		t.Fatalf("the reader's home: %+v %v", hs, err)
	}
}

// What the reader learns while its home is offline waits and goes on the
// next round; an answer lost after the reader acted is not taken twice.
func TestReaderQueuesWhileHomeIsOffline(t *testing.T) {
	ctx := context.Background()
	p := newPair(t)
	memory(t, p.rs, store.BrainIdea, "first idea", "")
	p.home.RoundAll(ctx)
	p.link.offline.Store(true)
	memory(t, p.rs, store.BrainIdea, "learned while offline", "")
	p.home.RoundAll(ctx)
	if st := p.state(t); st.State != "offline" || st.Error == "" {
		t.Fatalf("offline: %+v", st)
	}
	if ok, _ := has(t, p.hs, "learned while offline"); ok {
		t.Fatal("arrived through an offline link")
	}
	// The reader, a quarter of an hour on, says its home is offline.
	p.mu.Lock()
	p.now = p.now.Add(15 * time.Minute)
	p.mu.Unlock()
	if hs, _ := HomeOf(ctx, p.rs.DB(), "dev-home", "MacBook", false, p.now); !hs.Stale {
		t.Fatalf("not stale after 15 minutes: %+v", hs)
	}
	// Back, but the first answer is lost after the reader sent its page.
	p.link.offline.Store(false)
	p.link.lose.Store(true)
	p.home.RoundAll(ctx)
	p.link.lose.Store(false)
	p.home.RoundAll(ctx)
	if ok, _ := has(t, p.hs, "learned while offline"); !ok {
		t.Fatal("the queued memory never arrived")
	}
	var n int
	_ = p.hs.DB().QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE title = 'learned while offline'`).Scan(&n)
	if n != 1 {
		t.Fatalf("taken %d times", n)
	}
	if st := p.state(t); st.State != "sharing" {
		t.Fatalf("after coming back: %+v", st)
	}
}

// A reader that takes another computer as its home, or has sharing off,
// exchanges nothing and says why.
func TestReaderOfAnotherHomeOrOffExchangesNothing(t *testing.T) {
	ctx := context.Background()
	p := newPair(t)
	memory(t, p.hs, store.BrainIdea, "home only", "")
	memory(t, p.rs, store.BrainIdea, "reader only", "")
	p.mu.Lock()
	p.rHome = "dev-mini"
	p.mu.Unlock()
	p.home.RoundAll(ctx)
	if st := p.state(t); st.State != "other_home" || st.HomeName != "MacBook" {
		t.Fatalf("another home: %+v", st)
	}
	p.mu.Lock()
	p.rHome = "dev-home"
	p.mu.Unlock()
	p.rOn.Store(false)
	p.home.RoundAll(ctx)
	if st := p.state(t); st.State != "off" {
		t.Fatalf("off there: %+v", st)
	}
	if ok, _ := has(t, p.rs, "home only"); ok {
		t.Fatal("a memory went to a reader that did not take it")
	}
	if ok, _ := has(t, p.hs, "reader only"); ok {
		t.Fatal("a memory came from a reader that did not send it")
	}
}

// A big first round is spread over pages, and the reader's own prompt
// recall keeps its 150 ms budget all the while: the round holds the
// database only for one page at a time, never across the network.
func TestRecallKeepsItsBudgetDuringARound(t *testing.T) {
	ctx := context.Background()
	p := newPair(t)
	tx := func(s *store.Store, n int, prefix string) {
		if err := s.WithTx(ctx, func(q store.Querier) error {
			for i := range n {
				if _, _, err := store.InsertBrainNode(ctx, q, store.BrainNode{Kind: store.BrainFinding,
					Title: fmt.Sprintf("%s finding number %d", prefix, i), Keywords: store.BrainKeywords{fmt.Sprintf("Kw%d", i)}}, 1); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	tx(p.hs, 1200, "home")
	tx(p.rs, 30, "reader")
	ix, _ := store.LoadBrainEntityIndex(ctx, p.hs.DB())
	if _, _, err := ix.Keep(ctx, p.hs.DB(), store.BrainNamedEntity{Name: "VoxDei", Type: store.EntityProduct, What: "the voice app"}, 0, 1); err != nil {
		t.Fatal(err)
	}
	// The daemon rebuilds the vocabulary in the background (recall.go);
	// what a prompt waits for is the match and the read.
	recall := func() error {
		v, err := store.BuildBrainRecallVocab(ctx, p.rs.DB())
		if err != nil {
			return err
		}
		_, err = store.BrainRecall(ctx, p.rs.DB(), v.Match(store.BrainRecallAsk{Prompt: "what about Kw7 and VoxDei?"}), "other")
		return err
	}
	// The budget is kept by an ordering, not a stopwatch (a loaded machine
	// makes any wall-clock bound flaky): while the round is on the network
	// both databases are free — a write lock is taken and given back on
	// each, and a recall answers — before the round may go on. A round
	// that held either database across the network would leave these
	// waiting out the busy timeout and failing.
	errProbe := errors.New("probe")
	onWire := 0
	p.link.onWire = func() {
		onWire++
		for _, s := range []*store.Store{p.rs, p.hs} {
			if err := s.WithTx(ctx, func(store.Querier) error { return errProbe }); !errors.Is(err, errProbe) {
				t.Errorf("page %d: the database is held across the network: %v", onWire, err)
			}
		}
		if err := recall(); err != nil {
			t.Errorf("page %d: a recall on the network: %v", onWire, err)
		}
	}
	// Recalls also run alongside the round's page writes, and every one
	// answers.
	done := make(chan struct{})
	go func() { p.home.RoundAll(ctx); close(done) }()
	runs := 0
	for running := true; running; runs++ {
		select {
		case <-done:
			running = false
		default:
		}
		if err := recall(); err != nil {
			t.Fatalf("a recall during the round (run %d): %v", runs, err)
		}
	}
	p.link.onWire = nil
	if onWire == 0 {
		t.Fatal("the round never went on the network")
	}
	if st := p.state(t); st.State != "sharing" || st.Sent == 0 {
		t.Fatalf("round: %+v", st)
	}
	// Spread over pages: 1,200 memories at 200 a page.
	if c := p.link.calls.Load(); c < 6 {
		t.Fatalf("%d requests for 1,200 memories", c)
	}
	for p.state(t).Sent < 1200 {
		before := p.state(t).Sent
		p.home.RoundAll(ctx)
		if p.state(t).Sent == before {
			t.Fatalf("stuck at %d sent", before)
		}
	}
	v, _ := store.BuildBrainRecallVocab(ctx, p.rs.DB())
	m := v.Match(store.BrainRecallAsk{Prompt: "is Kw1199 known?"})
	pick, err := store.BrainRecall(ctx, p.rs.DB(), m, "other")
	if err != nil || len(pick.Memories) == 0 {
		t.Fatalf("the home's memory is not recalled on the reader: %+v %v", pick, err)
	}
}
