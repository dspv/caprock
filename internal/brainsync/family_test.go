package brainsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/store"
)

// box is one computer with both sides: it answers the computers allowed on
// it and drives rounds with those it links. A link's id is the other box's
// name; the device it arrives as is "dev-" and the caller's name.
type box struct {
	name    string
	s       *store.Store
	reader  *Reader
	home    *Home
	links   []*box
	unknown map[string]bool // linked, but what this one is there is not known yet
	off     bool
	checks  int
	device  string          // the device it takes as its home
	kept    map[string]bool // linked, and the user did not choose it for the brain
	calls   int
}

func (b *box) List() []peers.Status {
	out := []peers.Status{}
	for _, o := range b.links {
		kind := "machine"
		if b.unknown[o.name] {
			kind = ""
		}
		out = append(out, peers.Status{ID: o.name, Name: o.name, Kind: kind, Status: "online"})
	}
	return out
}

func (b *box) Check(_ context.Context, id string) (peers.Status, error) {
	b.checks++
	for _, o := range b.links {
		if o.name == id && o.off {
			return peers.Status{}, errors.New("offline")
		}
	}
	delete(b.unknown, id)
	for _, m := range b.List() {
		if m.ID == id {
			return m, nil
		}
	}
	return peers.Status{}, errors.New("no such computer")
}

func (b *box) Do(id string, r *http.Request) (*http.Response, error) {
	for _, o := range b.links {
		if o.name != id {
			continue
		}
		if o.off {
			return nil, errors.New("offline")
		}
		b.calls++
		var req Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		res, err := o.reader.Serve(r.Context(), Caller{Device: "dev-" + b.name, Name: b.name}, req)
		if err != nil {
			return nil, err
		}
		body, _ := json.Marshal(res)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
	}
	return nil, errors.New("no such computer")
}

// newBox is a computer whose first allowed computer is home ("" for none).
func newBox(t *testing.T, name, home string) *box {
	b := &box{name: name, s: open(t), unknown: map[string]bool{}, kept: map[string]bool{}}
	if home != "" {
		b.device = "dev-" + home
	}
	on := func() bool { return true }
	scope := func() store.BrainSyncScope { return store.BrainSyncScope{} }
	me := func() string { return name }
	b.reader = &Reader{Store: b.s, On: on, Scope: scope, Name: me, Now: time.Now,
		Home: func() (string, string) { return b.device, home },
		Links: func(id string) bool {
			for _, m := range b.List() {
				if m.ID == id {
					return Eligible(m)
				}
			}
			return false
		}}
	b.home = &Home{Store: b.s, Link: b, On: on, Shares: func(_ context.Context, m peers.Status) bool { return !b.kept[m.ID] }, Scope: scope, Name: me, Now: time.Now}
	return b
}

func (b *box) stateOf(t *testing.T, name string) string {
	t.Helper()
	for _, s := range b.home.States() {
		if s.Machine == name {
			return s.State
		}
	}
	return ""
}

func wantTitles(t *testing.T, where string, s *store.Store, titles ...string) {
	t.Helper()
	for _, title := range titles {
		var n int
		if err := s.DB().QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE title = ?`, title).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%s holds %q %d times (%v), want once", where, title, n, err)
		}
	}
}

// After a restart the daemon does not know yet what its links are. The round
// asks; it once waited for a screen to ask, and a computer nobody sat at
// shared nothing for five days (2026-12-29).
func TestARoundAsksWhatALinkIsAfterARestart(t *testing.T) {
	ctx := context.Background()
	mini, pc := newBox(t, "mini", ""), newBox(t, "pc", "mini")
	mini.links = []*box{pc}
	mini.unknown["pc"] = true
	memory(t, pc.s, store.BrainFinding, "learned on the PC", "")
	pc.off = true
	mini.home.RoundAll(ctx)
	if st := mini.stateOf(t, "pc"); st != "offline" {
		t.Fatalf("a link that does not answer reads %q, want offline", st)
	}
	pc.off = false
	mini.home.RoundAll(ctx)
	wantTitles(t, "mini", mini.s, "learned on the PC")
	n := mini.checks
	mini.home.RoundAll(ctx)
	if mini.checks != n {
		t.Fatal("a known link is asked again each round")
	}
}

// Three computers of one person, as the owner has them: the mini links the
// laptop and the PC, the laptop links both back. The mini's first allowed
// computer is a dead entry, the others' is the mini. All three become one
// brain, and the laptop and the PC stay level with the mini switched off.
func TestComputersWithOneBrainShareWithoutTheHome(t *testing.T) {
	ctx := context.Background()
	mini, laptop, pc := newBox(t, "mini", "old browser"), newBox(t, "laptop", "mini"), newBox(t, "pc", "mini")
	mini.links, laptop.links = []*box{pc, laptop}, []*box{mini, pc}
	memory(t, mini.s, store.BrainDecision, "decided on the mini", "")
	memory(t, laptop.s, store.BrainIdea, "thought of on the laptop", "")
	memory(t, pc.s, store.BrainFinding, "found on the PC", "")

	// Before the mini has said who shares its brain, the PC refuses the laptop.
	laptop.home.RoundAll(ctx)
	if st := laptop.stateOf(t, "pc"); st != "other_home" {
		t.Fatalf("the PC took a computer nobody vouched for: %q", st)
	}
	for range 2 { // the second carries what the first learned, and the whole family
		mini.home.RoundAll(ctx)
	}
	laptop.home.RoundAll(ctx)
	for _, b := range []*box{mini, laptop, pc} {
		wantTitles(t, b.name, b.s, "decided on the mini", "thought of on the laptop", "found on the PC")
	}
	if a, b := laptop.stateOf(t, "mini"), laptop.stateOf(t, "pc"); a != "sharing" || b != "sharing" {
		t.Fatalf("the laptop shares with the mini %q and the PC %q", a, b)
	}

	// The mini is off.
	mini.off = true
	memory(t, pc.s, store.BrainFinding, "found while the mini slept", "")
	laptop.home.RoundAll(ctx)
	wantTitles(t, "laptop", laptop.s, "found while the mini slept")

	// It is back, and everything settles: rounds stop moving anything.
	mini.off = false
	heads := func() (out [3]int64) {
		for i, b := range []*box{mini, laptop, pc} {
			out[i], _ = store.BrainChangesHead(ctx, b.s.DB())
		}
		return out
	}
	for range 3 {
		mini.home.RoundAll(ctx)
		laptop.home.RoundAll(ctx)
	}
	wantTitles(t, "mini", mini.s, "found while the mini slept")
	before := heads()
	mini.home.RoundAll(ctx)
	laptop.home.RoundAll(ctx)
	if after := heads(); after != before {
		t.Fatalf("a settled brain keeps moving: %v → %v", before, after)
	}

	// The laptop knows its home by the device it arrives as, though it links
	// the mini too and the same row holds both ids.
	if hs, err := HomeOf(ctx, laptop.s.DB(), "dev-mini", "mini", false, time.Now()); err != nil || hs.LastHeard == 0 || hs.Stale {
		t.Fatalf("the laptop's home: %+v %v", hs, err)
	}

	// The mini stops linking the laptop: its word for it goes with it.
	mini.links = []*box{pc}
	mini.home.RoundAll(ctx)
	memory(t, pc.s, store.BrainFinding, "found after the laptop was removed", "")
	laptop.home.RoundAll(ctx)
	if st := laptop.stateOf(t, "pc"); st != "other_home" {
		t.Fatalf("the PC still takes the laptop: %q", st)
	}
}

// A server two people reach: the second person's computer exchanges nothing,
// however often each asks.
func TestASecondPersonsComputerOnASharedServerGetsNothing(t *testing.T) {
	ctx := context.Background()
	mine, theirs, server := newBox(t, "mine", ""), newBox(t, "theirs", ""), newBox(t, "server", "mine")
	mine.links, theirs.links = []*box{server}, []*box{server}
	memory(t, mine.s, store.BrainDecision, "my decision", "")
	memory(t, theirs.s, store.BrainDecision, "their decision", "")
	for range 3 {
		mine.home.RoundAll(ctx)
		theirs.home.RoundAll(ctx)
	}
	if st := theirs.stateOf(t, "server"); st != "other_home" {
		t.Fatalf("the second person's computer reads %q", st)
	}
	if ok, _ := has(t, theirs.s, "my decision"); ok {
		t.Fatal("my memory reached the second person's computer")
	}
	for _, b := range []*box{mine, server} {
		if ok, _ := has(t, b.s, "their decision"); ok {
			t.Fatalf("their memory reached %s", b.name)
		}
	}
	// Nor by calling itself a brain the server shares with: only the home's
	// word counts, and a word from anyone else is not taken.
	id, _ := store.BrainSyncID(ctx, theirs.s.DB())
	if _, err := server.reader.Serve(ctx, Caller{Device: "dev-theirs"}, Request{From: Peer{ID: id}, Family: []Peer{{ID: id}}}); err != nil {
		t.Fatal(err)
	}
	if res, err := server.reader.Serve(ctx, Caller{Device: "dev-theirs"}, Request{From: Peer{ID: id}}); err != nil || res.Home {
		t.Fatalf("a computer vouched for itself: %+v %v", res, err)
	}
}

// Linked is not chosen: a stand linked for its agents is not even asked, its
// own memories stay there, and nobody else is told it holds the brain.
// Chosen later, it gets the brain; unchosen, it leaves the list.
func TestALinkedComputerGetsNothingUntilChosen(t *testing.T) {
	ctx := context.Background()
	mini, pc, stand := newBox(t, "mini", ""), newBox(t, "pc", "mini"), newBox(t, "stand", "mini")
	mini.links = []*box{stand}
	mini.kept["stand"] = true
	memory(t, mini.s, store.BrainDecision, "decided on the mini", "")
	memory(t, stand.s, store.BrainFinding, "found on the stand", "")
	mini.home.RoundAll(ctx)
	if mini.calls != 0 {
		t.Fatalf("the stand was asked %d times", mini.calls)
	}
	if ok, _ := has(t, stand.s, "decided on the mini"); ok {
		t.Fatal("a memory reached a computer the user did not choose")
	}
	if ok, _ := has(t, mini.s, "found on the stand"); ok {
		t.Fatal("the stand's memory came here")
	}

	mini.kept["stand"] = false
	mini.home.RoundAll(ctx)
	wantTitles(t, "stand", stand.s, "decided on the mini")
	mini.kept["stand"] = true
	mini.links = []*box{pc, stand}
	memory(t, mini.s, store.BrainDecision, "decided after the stand was unchosen", "")
	for range 2 {
		mini.home.RoundAll(ctx)
	}
	wantTitles(t, "pc", pc.s, "decided after the stand was unchosen")
	if ok, _ := has(t, stand.s, "decided after the stand was unchosen"); ok {
		t.Fatal("an unchosen computer still gets the brain")
	}
	if st := mini.stateOf(t, "stand"); st != "" {
		t.Fatalf("an unchosen computer is still listed: %q", st)
	}
	fam, err := mini.home.family(ctx, "")
	if err != nil || len(fam) != 1 || fam[0].Name != "pc" || fam[0].Machine != "pc" {
		t.Fatalf("the family names %+v (%v), want the PC alone", fam, err)
	}
	mini.links = nil
	if got := mini.home.States(); len(got) != 0 {
		t.Fatalf("a forgotten computer is still listed: %+v", got)
	}
}

// A Caprock from before the choice shares with every computer it links. This
// one takes it only when the two already exchanged.
func TestAnOlderHomeIsTakenOnlyWhenItAlreadyShared(t *testing.T) {
	ctx := context.Background()
	pc := newBox(t, "pc", "old")
	memory(t, pc.s, store.BrainFinding, "found on the PC", "")
	req := Request{From: Peer{ID: "old-brain", Name: "old"}, Family: []Peer{}}
	res, err := pc.reader.Serve(ctx, Caller{Device: "dev-old"}, req)
	if err != nil || res.Home || res.Batch != nil {
		t.Fatalf("a computer nobody chose was answered %+v (%v)", res, err)
	}
	req.Chosen = true
	if res, err = pc.reader.Serve(ctx, Caller{Device: "dev-old"}, req); err != nil || !res.Home || res.Batch == nil {
		t.Fatalf("a chosen home was answered %+v (%v)", res, err)
	}
	req.Chosen = false
	if res, err = pc.reader.Serve(ctx, Caller{Device: "dev-old"}, req); err != nil || !res.Home {
		t.Fatalf("a home that already shared was answered %+v (%v)", res, err)
	}
}
