package liveshare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/teamapi"
)

// handsSource is a session Caprock started, which records what is done to it.
type handsSource struct {
	fakeSource
	hm      sync.Mutex
	did     []string
	notOurs bool
	busy    bool  // messages queue
	fail    error // the session takes nothing
	waiting *Waiting
	onSay   func()
	next    int64
}

func (h *handsSource) LiveState(ctx context.Context, id string, hist bool) (State, error) {
	st, err := h.fakeSource.LiveState(ctx, id, hist)
	h.hm.Lock()
	defer h.hm.Unlock()
	st.Waiting = h.waiting
	return st, err
}
func (h *handsSource) LiveCanType(string) bool { h.hm.Lock(); defer h.hm.Unlock(); return !h.notOurs }
func (h *handsSource) LiveSay(_ context.Context, _, name, text string) (int64, error) {
	h.hm.Lock()
	defer h.hm.Unlock()
	if h.fail != nil {
		return 0, h.fail
	}
	h.did = append(h.did, name+": "+text)
	if h.onSay != nil {
		h.onSay()
	}
	if h.busy {
		h.next++
		return h.next, nil
	}
	return 0, nil
}
func (h *handsSource) LiveWithdraw(_ context.Context, _ string, id int64) error {
	h.hm.Lock()
	defer h.hm.Unlock()
	h.did = append(h.did, fmt.Sprintf("withdrawn %d", id))
	return nil
}
func (h *handsSource) LiveAnswer(_ context.Context, _, prompt string, allow bool) error {
	h.hm.Lock()
	defer h.hm.Unlock()
	h.did = append(h.did, fmt.Sprintf("answered %s %v", prompt, allow))
	return nil
}
func (h *handsSource) done() string {
	h.hm.Lock()
	defer h.hm.Unlock()
	return strings.Join(h.did, "|")
}

// fakeTeam takes "<member>/<name>/<pass id>" for a pass.
type fakeTeam struct {
	mu   sync.Mutex
	id   string
	link string
}

func (f *fakeTeam) Joined() string { f.mu.Lock(); defer f.mu.Unlock(); return f.id }
func (f *fakeTeam) set(id string)  { f.mu.Lock(); defer f.mu.Unlock(); f.id = id }
func (f *fakeTeam) CheckPass(_ context.Context, pass, link string) (teamapi.PassClaims, error) {
	p := strings.Split(pass, "/")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.link = link
	if len(p) != 3 {
		return teamapi.PassClaims{}, teamapi.ErrPass
	}
	return teamapi.PassClaims{Member: p[0], Name: p[1], ID: p[2], Link: link}, nil
}

type teamRig struct {
	*rig
	h    *handsSource
	team *fakeTeam
	sh   Share
	mu   sync.Mutex
	log  []string
	bad  bool // the log cannot be written
}

func newTeamRig(t *testing.T) *teamRig {
	t.Helper()
	r := &teamRig{rig: newRig(t), h: &handsSource{}, team: &fakeTeam{id: "t1"}}
	r.Close()
	r.restart(t)
	sh, err := r.Create(context.Background(), "s1", Request{History: true})
	if err != nil {
		t.Fatal(err)
	}
	r.sh = sh
	return r
}

func (r *teamRig) restart(t *testing.T) {
	t.Helper()
	r.Manager = New(Options{Dir: r.dir, Now: r.clock.now, Team: r.team,
		Relay: func() (string, string) { return r.relay, "https://m.example" },
		Record: func(e Entry) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.bad {
				return errors.New("the disk is full")
			}
			r.log = append(r.log, strings.Join([]string{e.Name, e.Member, e.Action, e.Target, e.Text}, ","))
			return nil
		}})
	r.Start(context.Background(), r.h)
	t.Cleanup(r.Close)
}

func (r *teamRig) logged(want string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.log {
		if l == want {
			return true
		}
	}
	return false
}

// member joins with a pass and answers the viewer's id.
func (r *teamRig) member(t *testing.T, name string) (*guest, string) {
	t.Helper()
	g := r.open(t, r.List()[0].Link)
	b, _ := json.Marshal(map[string]string{"secret": g.secret, "name": "somebody else", "pass": "m-" + name + "/" + name + "/pass-" + name})
	res := g.do("POST", "/v1/watch/join", string(b))
	var out struct{ Token, Name string }
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Name != name || out.Token == "" {
		t.Fatalf("join: %d %+v %v", res.StatusCode, out, err)
	}
	g.token = out.Token
	return g, r.viewer(t, name).ID
}

func (r *teamRig) viewer(t *testing.T, name string) Viewer {
	t.Helper()
	for _, v := range r.List()[0].Viewers {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("%s is not on the link", name)
	return Viewer{}
}

func (g *guest) post(path string, body any) string {
	g.t.Helper()
	b, _ := json.Marshal(body)
	res := g.do("POST", path, string(b))
	return fmt.Sprintf("%d %s", res.StatusCode, strings.TrimSpace(text(res)))
}

func (g *guest) say(s string) string {
	return g.post("/v1/watch/say", map[string]string{"text": s})
}

func expect(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %s, want %s", what, got, want)
	}
}

const (
	noRight = `403 {"error":"right"}`
	driving = `409 {"error":"driving"}`
	sent    = `200 {"state":"sent"}`
)

func TestATypedNameNeverGetsARight(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	g := r.open(t, r.sh.Link)
	g.join("Ana")
	id := r.viewer(t, "Ana").ID
	for _, right := range []string{RightSuggest, RightControl} {
		if _, err := r.SetRight(r.sh.ID, id, right); !errors.Is(err, ErrNotMember) {
			t.Errorf("%s: %v", right, err)
		}
	}
	if _, err := r.SetDriver(r.sh.ID, id); !errors.Is(err, ErrNoControl) {
		t.Error(err)
	}
	expect(t, "say", g.say("hello"), noRight)
	expect(t, "answer", g.post("/v1/watch/answer", map[string]any{"prompt": "p", "allow": true}), noRight)
	expect(t, "drive", g.post("/v1/watch/driver", map[string]string{"to": id}), noRight)
	expect(t, "done", r.h.done(), "")

	// The same person proves who they are: one viewer, now by the team's name.
	expect(t, "a false pass", g.post("/v1/watch/join", map[string]string{"secret": g.secret, "pass": "no"}), `403 {"error":"pass"}`)
	b := map[string]string{"secret": g.secret, "pass": "m1/Ana Pérez/x"}
	if got := g.post("/v1/watch/join", b); !strings.HasPrefix(got, "200 ") {
		t.Fatal(got)
	}
	if v := r.viewer(t, "Ana Pérez"); v.ID != id || !v.Member || len(r.List()[0].Viewers) != 1 {
		t.Errorf("%+v", v)
	}
	// The pass is good once, also for somebody who got hold of it.
	thief := r.open(t, r.sh.Link)
	expect(t, "the same pass", thief.post("/v1/watch/join", b), `403 {"error":"pass"}`)
	if r.team.link == "" || r.team.link != fingerprintOf(r.sh.Link) {
		t.Errorf("the pass was checked for %q", r.team.link)
	}
}

func fingerprintOf(link string) string {
	_, f, _ := strings.Cut(link, "?")
	q := map[string]string{}
	for _, kv := range strings.Split(f, "&") {
		k, v, _ := strings.Cut(kv, "=")
		q[k] = v
	}
	return teamapi.LinkFingerprint(q["h"], q["k"])
}

func TestASuggestionWaitsForTheOwner(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	g, id := r.member(t, "Ana")
	expect(t, "before the right", g.say("try the old name"), noRight)
	if _, err := r.SetRight(r.sh.ID, id, RightSuggest); err != nil {
		t.Fatal(err)
	}
	for i := range maxWaiting {
		expect(t, "suggest", g.say(fmt.Sprint("idea ", i)), `200 {"state":"suggested"}`)
	}
	expect(t, "one too many", g.say("more"), `429 {"error":"waiting"}`)
	expect(t, "answering", g.post("/v1/watch/answer", map[string]any{"prompt": "p"}), noRight)
	expect(t, "nothing reached the session", r.h.done(), "")

	ss := r.List()[0].Suggestions
	if len(ss) != maxWaiting || ss[0].Name != "Ana" || ss[0].Text != "idea 0" {
		t.Fatalf("%+v", ss)
	}
	ctx := context.Background()
	if _, err := r.Decide(ctx, r.sh.ID, ss[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Decide(ctx, r.sh.ID, ss[1].ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Decide(ctx, r.sh.ID, ss[0].ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("sent twice: %v", err)
	}
	expect(t, "sent", r.h.done(), "Ana: idea 0")
	for _, l := range []string{"Ana,m-Ana,joined,,", ",,right,Ana,suggest", "Ana,m-Ana,suggested,,idea 0", ",,accepted,Ana,idea 0", ",,dropped,Ana,idea 1"} {
		if !r.logged(l) {
			t.Errorf("not in the log: %s", l)
		}
	}
	// A suggestion that did not reach the session is still there.
	r.h.hm.Lock()
	r.h.fail = errors.New("ended")
	r.h.hm.Unlock()
	if _, err := r.Decide(ctx, r.sh.ID, ss[2].ID, true); err == nil || len(r.List()[0].Suggestions) != 3 {
		t.Errorf("%v, %d left", err, len(r.List()[0].Suggestions))
	}
	// They go with the right.
	if sh, err := r.SetRight(r.sh.ID, id, ""); err != nil || len(sh.Suggestions) != 0 {
		t.Errorf("%v %+v", err, sh.Suggestions)
	}
}

func TestControlIsNamedLoggedAndTakenBackAtOnce(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	g, id := r.member(t, "Ana")
	if _, err := r.SetRight(r.sh.ID, id, RightControl); err != nil {
		t.Fatal(err)
	}
	expect(t, "say", g.say("use the new button"), sent)
	expect(t, "an escape sequence", g.say("a\x1b[2Jb"), `400 {"error":"input"}`)
	expect(t, "too long", g.say(strings.Repeat("x", maxText+1)), `400 {"error":"input"}`)

	answer := func(p string, allow bool) string {
		return g.post("/v1/watch/answer", map[string]any{"prompt": p, "allow": allow})
	}
	set := func(w *Waiting) { r.h.hm.Lock(); r.h.waiting = w; r.h.hm.Unlock() }
	expect(t, "no question", answer("p1", true), `409 {"error":"gone"}`)
	set(&Waiting{Prompt: "p2", Tool: "Bash", Detail: "make", Whole: true})
	expect(t, "an older question", answer("p1", true), `409 {"error":"gone"}`)
	expect(t, "the question shown", answer("p2", true), `200 {"state":"answered"}`)
	set(&Waiting{Prompt: "p3", Tool: "Bash", Detail: "make […]"})
	expect(t, "yes to what is not all shown", answer("p3", true), `403 {"error":"partly"}`)
	expect(t, "no to it", answer("p3", false), `200 {"state":"answered"}`)
	expect(t, "done", r.h.done(), "Ana: use the new button|answered p2 true|answered p3 false")
	if !r.logged("Ana,m-Ana,said,,use the new button") || !r.logged("Ana,m-Ana,allowed,,Bash make") || !r.logged("Ana,m-Ana,denied,,Bash make […]") {
		t.Errorf("log: %q", r.log)
	}

	// What cannot be written down is not done.
	r.mu.Lock()
	r.bad = true
	r.mu.Unlock()
	expect(t, "no log", g.say("quietly"), `503 {"error":"unavailable"}`)
	expect(t, "no log, answer", answer("p3", false), `503 {"error":"unavailable"}`)
	r.mu.Lock()
	r.bad = false
	r.mu.Unlock()

	// A message still queued goes with the right.
	r.h.hm.Lock()
	r.h.busy, r.h.did = true, nil
	r.h.hm.Unlock()
	expect(t, "queued", g.say("later"), `200 {"state":"queued"}`)
	if _, err := r.SetRight(r.sh.ID, id, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return r.h.done() == "Ana: later|withdrawn 1" })
	expect(t, "after", g.say("again"), noRight)
	expect(t, "after, answer", answer("p3", false), noRight)
}

// The right goes while the message is on its way into the queue.
func TestAMessageInFlightGoesWithTheRight(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	g, id := r.member(t, "Ana")
	if _, err := r.SetRight(r.sh.ID, id, RightControl); err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	r.h.busy = true
	r.h.onSay = func() {
		go func() { _ = r.End(r.sh.ID); close(gone) }()
		<-r.endedSoon()
	}
	g.say("late")
	<-gone
	waitFor(t, func() bool { return strings.Contains(r.h.done(), "withdrawn 1") })
}

// endedSoon closes once the link is off the list.
func (r *teamRig) endedSoon() chan struct{} {
	c := make(chan struct{})
	go func() {
		for {
			r.Manager.mu.Lock()
			n := len(r.links)
			r.Manager.mu.Unlock()
			if n == 0 {
				close(c)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	return c
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("it did not happen")
		}
	}
}

func TestOnePersonDrivesAtATime(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	ana, anaID := r.member(t, "Ana")
	bo, boID := r.member(t, "Bo")
	cy, cyID := r.member(t, "Cy")
	for id, right := range map[string]string{anaID: RightControl, boID: RightControl, cyID: RightSuggest} {
		if _, err := r.SetRight(r.sh.ID, id, right); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.SetDriver(r.sh.ID, cyID); !errors.Is(err, ErrNoControl) {
		t.Errorf("somebody who may only suggest drives: %v", err)
	}
	drive := func(g *guest, to string) string { return g.post("/v1/watch/driver", map[string]string{"to": to}) }
	expect(t, "nobody takes it", drive(ana, anaID), noRight)
	if sh, err := r.SetDriver(r.sh.ID, anaID); err != nil || sh.Driver != anaID {
		t.Fatal(sh.Driver, err)
	}
	expect(t, "the driver", ana.say("one"), sent)
	expect(t, "another", bo.say("two"), driving)
	expect(t, "a suggestion still waits", cy.say("three"), `200 {"state":"suggested"}`)

	w := ana.watch()
	if y := w.next().You; y == nil || !y.Driving || !y.MayType || len(y.Pass) != 1 || y.Pass[0].Name != "Bo" {
		t.Errorf("what the driver is told: %+v", y)
	}
	expect(t, "to somebody without control", drive(ana, cyID), `409 {"error":"right"}`)
	expect(t, "passed on", drive(ana, boID), `200 {"state":"passed"}`)
	expect(t, "the new driver", bo.say("four"), sent)
	expect(t, "the old one", ana.say("five"), driving)
	if !r.logged("Ana,m-Ana,driver,Bo,") {
		t.Errorf("log: %q", r.log)
	}
	// Losing control gives the place back to the owner.
	if sh, err := r.SetRight(r.sh.ID, boID, RightSuggest); err != nil || sh.Driver != "" {
		t.Errorf("%v driver %q", err, sh.Driver)
	}
	if _, err := r.SetDriver(r.sh.ID, anaID); err != nil {
		t.Fatal(err)
	}
	if sh, err := r.RemoveViewer(r.sh.ID, anaID); err != nil || sh.Driver != "" {
		t.Errorf("%v driver %q", err, sh.Driver)
	}
	expect(t, "removed", ana.say("six"), `403 {"error":"removed"}`)
	expect(t, "done", r.h.done(), "Ana: one|Bo: four")
}

func TestLeavingTheTeamEndsEveryRight(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	g, id := r.member(t, "Ana")
	if _, err := r.SetRight(r.sh.ID, id, RightControl); err != nil {
		t.Fatal(err)
	}
	r.team.set("")
	expect(t, "say", g.say("still here?"), noRight)
	if _, err := r.SetRight(r.sh.ID, id, RightSuggest); !errors.Is(err, ErrNoTeam) {
		t.Error(err)
	}
	// Joining again, any team, brings nothing back.
	r.team.set("t2")
	expect(t, "say in the next team", g.say("and now?"), noRight)
	if _, err := r.SetRight(r.sh.ID, id, RightSuggest); !errors.Is(err, ErrNotMember) {
		t.Error(err)
	}
	if got := g.post("/v1/watch/join", map[string]string{"secret": g.secret, "pass": "m9/Ana/y"}); !strings.HasPrefix(got, "200 ") {
		t.Fatal(got)
	}
	if v := r.viewer(t, "Ana"); !v.Member || v.Right != "" {
		t.Errorf("%+v", v)
	}
	expect(t, "done", r.h.done(), "")
}

func TestNobodyTypesIntoASessionCaprockDidNotStart(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	_, id := r.member(t, "Ana")
	r.h.notOurs = true
	if _, err := r.SetRight(r.sh.ID, id, RightControl); !errors.Is(err, ErrCantType) {
		t.Error(err)
	}
}

func TestRightsSurviveARestartAndEndWithTheLink(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t)
	_, id := r.member(t, "Ana")
	if _, err := r.SetRight(r.sh.ID, id, RightControl); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetDriver(r.sh.ID, id); err != nil {
		t.Fatal(err)
	}
	r.Close()
	r.restart(t)
	if sh := r.List()[0]; sh.Driver != id || sh.Viewers[0].Right != RightControl {
		t.Errorf("%+v", sh)
	}
	if err := r.End(r.sh.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, file)); strings.Contains(string(b), "Ana") {
		t.Errorf("kept after the end: %s", b)
	}
	if !r.logged(",,stopped,,") {
		t.Errorf("log: %q", r.log)
	}
}
