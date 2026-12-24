package liveshare

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/remote/relaysrv"
)

// fakeSource is one session, "s1", whose words a test sets.
type fakeSource struct {
	mu   sync.Mutex
	msgs []Message
	gone bool
}

func (f *fakeSource) LiveState(_ context.Context, id string, _ bool) (State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone || !strings.HasPrefix(id, "s") {
		return State{}, ErrNoSession
	}
	c := 1.25
	return State{Title: "Fix the build", Health: "working", CostUSD: &c}, nil
}

func (f *fakeSource) LiveMessages(_ context.Context, _ string, before int64, n int) ([]Message, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Message
	for _, m := range f.msgs {
		if before == 0 || m.ID < before {
			out = append(out, m)
		}
	}
	if len(out) > n {
		return append([]Message(nil), out[len(out)-n:]...), true, nil
	}
	return out, false, nil
}

func (f *fakeSource) say(id int64, text string, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.msgs {
		if f.msgs[i].ID == id {
			f.msgs[i].Text = text
			return
		}
	}
	f.msgs = append(f.msgs, Message{ID: id, Kind: "assistant", Text: text, At: at})
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type rig struct {
	*Manager
	src   *fakeSource
	clock *clock
	dir   string
	relay string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	srv := httptest.NewServer(relaysrv.New(nil))
	t.Cleanup(srv.Close)
	r := &rig{src: &fakeSource{}, clock: &clock{t: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}, dir: t.TempDir(), relay: "ws" + strings.TrimPrefix(srv.URL, "http")}
	r.start(t)
	return r
}

func (r *rig) start(t *testing.T) {
	t.Helper()
	r.Manager = New(Options{Dir: r.dir, Now: r.clock.now, Relay: func() (string, string) { return r.relay, "https://m.example" }})
	r.Start(context.Background(), r.src)
	t.Cleanup(r.Close)
}

func (r *rig) share(t *testing.T, req Request) Share {
	t.Helper()
	sh, err := r.Create(context.Background(), "s1", req)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// guest is somebody holding a link, reaching the machine through the relay.
type guest struct {
	t      *testing.T
	c      *http.Client
	secret string
	token  string
}

func (r *rig) open(t *testing.T, link string) *guest {
	t.Helper()
	// Once the link waits at the relay: a client that finds nobody backs off.
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		on := false
		for _, sh := range r.List() {
			on = on || sh.Link == link && sh.Status == "online"
		}
		if on {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the link never reached the relay")
		}
	}
	_, frag, ok := strings.Cut(link, "/#/watch?")
	if !ok {
		t.Fatalf("link %q", link)
	}
	q, err := url.ParseQuery(frag)
	if err != nil {
		t.Fatal(err)
	}
	rc, err := remote.NewClient(remote.ClientOptions{Target: remote.Target{Relay: q.Get("r"), HostID: q.Get("h"), Key: q.Get("k")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rc.Close)
	return &guest{t: t, c: &http.Client{Transport: rc}, secret: q.Get("s")}
}

// do retries while the link's connection to the relay is still being made.
func (g *guest) do(method, path, body string) *http.Response {
	g.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		req, _ := http.NewRequest(method, "http://share"+path, strings.NewReader(body))
		if g.token != "" {
			req.Header.Set(tokenHeader, g.token)
		}
		res, err := g.c.Do(req)
		if err == nil {
			g.t.Cleanup(func() { _ = res.Body.Close() })
			return res
		}
		if time.Now().After(deadline) {
			g.t.Fatalf("%s %s: %v", method, path, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func text(res *http.Response) string {
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func (g *guest) join(name string) string {
	g.t.Helper()
	b, _ := json.Marshal(map[string]string{"secret": g.secret, "name": name})
	res := g.do("POST", "/v1/watch/join", string(b))
	var out struct{ Token, Name string }
	raw := text(res)
	if err := json.Unmarshal([]byte(raw), &out); err != nil || res.StatusCode != 200 || out.Token == "" {
		g.t.Fatalf("join: %d %s", res.StatusCode, raw)
	}
	g.token = out.Token
	return out.Name
}

type watching struct {
	t  *testing.T
	sc *bufio.Scanner
}

func (g *guest) watch() *watching {
	g.t.Helper()
	res := g.do("GET", "/v1/watch/stream", "")
	if res.StatusCode != 200 {
		g.t.Fatalf("stream: %d %s", res.StatusCode, text(res))
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(nil, 1<<20)
	return &watching{t: g.t, sc: sc}
}

// next is the next frame that is not a beat.
func (w *watching) next() frame {
	w.t.Helper()
	for w.sc.Scan() {
		var f frame
		if err := json.Unmarshal(w.sc.Bytes(), &f); err != nil {
			w.t.Fatal(err)
		}
		if f.Type != "beat" {
			return f
		}
	}
	w.t.Fatalf("the stream closed without a last word: %v", w.sc.Err())
	return frame{}
}

func TestSeveralPeopleWatchLive(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.src.say(1, "Reading the log.", r.clock.now().Add(-time.Hour))
	sh := r.share(t, Request{History: true})
	if got := sh.ExpiresAt.Sub(sh.CreatedAt); got != DefaultHours*time.Hour {
		t.Fatalf("lives %v by default", got)
	}
	ana, li := r.open(t, sh.Link), r.open(t, sh.Link)
	if n := ana.join("  Ana\u202e \n Μαρία "); n != "Ana Μαρία" {
		t.Fatalf("name %q", n)
	}
	if n := li.join("Ana Μαρία"); n != "Ana Μαρία (2)" {
		t.Fatalf("a second person with the name is told apart, got %q", n)
	}
	a, l := ana.watch(), li.watch()
	for _, w := range []*watching{a, l} {
		f := w.next()
		if !f.Reset || f.State == nil || f.State.Title != "Fix the build" || len(f.Messages) != 1 || f.ExpiresAt == nil {
			t.Fatalf("first frame %+v", f)
		}
		if f.State.CostUSD != nil {
			t.Fatal("the cost was not allowed and was sent")
		}
	}
	r.src.say(2, "Found it.", r.clock.now())
	r.Touch("s1")
	for _, w := range []*watching{a, l} {
		if f := w.next(); f.Reset || len(f.Messages) != 1 || f.Messages[0].Text != "Found it." {
			t.Fatalf("live frame %+v", f)
		}
	}
	// A reply rewritten in place is sent again.
	r.src.say(2, "Found it. A missing flag.", r.clock.now())
	r.Touch("s1")
	if f := a.next(); len(f.Messages) != 1 || f.Messages[0].ID != 2 || f.Messages[0].Text != "Found it. A missing flag." {
		t.Fatalf("rewritten %+v", f)
	}
	vs := r.List()[0].Viewers
	if len(vs) != 2 || !vs[0].Watching || !vs[1].Watching {
		t.Fatalf("the owner sees %+v", vs)
	}
}

func TestTheCostIsShownOnlyWhenAllowed(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	g := r.open(t, r.share(t, Request{Cost: true}).Link)
	g.join("Ana")
	if f := g.watch().next(); f.State.CostUSD == nil || *f.State.CostUSD != 1.25 {
		t.Fatalf("%+v", f.State)
	}
}

// Without a name and the link's secret there is nothing: the handshake alone
// opens no session, and nothing but the three watch routes exists.
func TestALinkReachesNothingElse(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	g := r.open(t, r.share(t, Request{}).Link)
	for _, c := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/v1/watch/stream", "", 403},
		{"GET", "/v1/watch/messages?before=9", "", 403},
		{"POST", "/v1/watch/join", `{"secret":"AAAA","name":"Ana"}`, 403},
		{"POST", "/v1/watch/join", `{"name":"Ana"}`, 403},
		{"GET", "/v1/sessions", "", 404},
		{"POST", "/v1/agents/s1/input", `{"text":"rm"}`, 404},
		{"GET", "/v1/live-shares", "", 404},
		{"DELETE", "/v1/watch/stream", "", 405},
		{"GET", "/healthz", "", 200},
	} {
		if res := g.do(c.method, c.path, c.body); res.StatusCode != c.code {
			t.Errorf("%s %s: %d, want %d", c.method, c.path, res.StatusCode, c.code)
		}
	}
	if len(r.List()[0].Viewers) != 0 {
		t.Error("a refused visitor is on the list")
	}
	g.token = "made-up"
	if res := g.do("GET", "/v1/watch/stream", ""); res.StatusCode != 403 {
		t.Errorf("a made-up token: %d", res.StatusCode)
	}
	g.token = ""
	b, _ := json.Marshal(map[string]string{"secret": g.secret, "name": " \u200b\t"})
	if res := g.do("POST", "/v1/watch/join", string(b)); res.StatusCode != 400 {
		t.Errorf("an invisible name: %d", res.StatusCode)
	}
}

func TestStoppingEndsItAtOnce(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	sh := r.share(t, Request{})
	g := r.open(t, sh.Link)
	g.join("Ana")
	w := g.watch()
	w.next()
	l := r.links[sh.ID]
	if err := r.End(sh.ID); err != nil {
		t.Fatal(err)
	}
	// Refused by the handler itself, before the relay connection is gone.
	req := httptest.NewRequest("GET", "/v1/watch/messages?before=5", nil)
	req.Header.Set(tokenHeader, g.token)
	rec := httptest.NewRecorder()
	l.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusGone {
		t.Fatalf("after the end: %d %s", rec.Code, rec.Body)
	}
	if f := w.next(); f.Type != "end" || f.Why != EndStopped {
		t.Fatalf("%+v", f)
	}
	if len(r.List()) != 0 {
		t.Fatal("still listed")
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, file)); strings.Contains(string(b), sh.ID) {
		t.Fatal("still on disk")
	}
	if err := r.End(sh.ID); err == nil {
		t.Fatal("ended twice")
	}
}

func TestRemovingAViewerClosesTheOldLink(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	sh := r.share(t, Request{})
	ana, li := r.open(t, sh.Link), r.open(t, sh.Link)
	ana.join("Ana")
	li.join("Li")
	a, l := ana.watch(), li.watch()
	a.next()
	l.next()
	after, err := r.RemoveViewer(sh.ID, r.List()[0].Viewers[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if f := a.next(); f.Type != "end" || f.Why != EndRemoved {
		t.Fatalf("%+v", f)
	}
	if res := ana.do("GET", "/v1/watch/stream", ""); res.StatusCode != 403 {
		t.Fatalf("the removed viewer reads on: %d", res.StatusCode)
	}
	b, _ := json.Marshal(map[string]string{"secret": ana.secret, "name": "Somebody else"})
	if res := ana.do("POST", "/v1/watch/join", string(b)); res.StatusCode != 403 {
		t.Fatalf("the removed viewer came back by the old link: %d", res.StatusCode)
	}
	if after.Link == sh.Link || len(after.Viewers) != 1 {
		t.Fatalf("%+v", after)
	}
	r.src.say(7, "Still going.", r.clock.now())
	r.Touch("s1")
	if f := l.next(); len(f.Messages) != 1 {
		t.Fatalf("the other viewer lost the session: %+v", f)
	}
	r.open(t, after.Link).join("Zoë")
}

// The end is by the wall clock, on every request, not only by the sweep.
func TestAnExpiredLinkShowsNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	sh := r.share(t, Request{Hours: 1})
	g := r.open(t, sh.Link)
	g.join("Ana")
	w := g.watch()
	w.next()
	r.clock.add(time.Hour)
	r.src.say(3, "said after the end", r.clock.now())
	if res := g.do("GET", "/v1/watch/messages?before=9", ""); res.StatusCode != http.StatusGone {
		t.Fatalf("%d", res.StatusCode)
	}
	r.Touch("s1")
	if f := w.next(); f.Type != "end" || f.Why != EndExpired || len(f.Messages) > 0 {
		t.Fatalf("%+v", f)
	}
	if len(r.List()) != 0 {
		t.Fatal("still listed")
	}
}

func TestEarlierWordsAreLeftOut(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.src.say(1, "before", r.clock.now().Add(-time.Minute))
	r.src.say(2, "after", r.clock.now().Add(time.Second))
	g := r.open(t, r.share(t, Request{History: false}).Link)
	g.join("Ana")
	if f := g.watch().next(); len(f.Messages) != 1 || f.Messages[0].Text != "after" || f.More {
		t.Fatalf("%+v", f)
	}
	if body := text(g.do("GET", "/v1/watch/messages?before=2", "")); strings.Contains(body, "before") {
		t.Fatalf("paging back shows it: %s", body)
	}
}

func TestPagingBack(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for i := int64(1); i <= page+5; i++ {
		r.src.say(i, "line", r.clock.now())
	}
	g := r.open(t, r.share(t, Request{History: true}).Link)
	g.join("Ana")
	f := g.watch().next()
	if len(f.Messages) != page || !f.More || f.Messages[0].ID != 6 {
		t.Fatalf("%d messages from %d, more %v", len(f.Messages), f.Messages[0].ID, f.More)
	}
	var out struct {
		Messages []Message
		More     bool
	}
	if err := json.Unmarshal([]byte(text(g.do("GET", "/v1/watch/messages?before=6", ""))), &out); err != nil || len(out.Messages) != 5 || out.More {
		t.Fatalf("%v %+v", err, out)
	}
}

func TestLinksSurviveARestart(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	sh := r.share(t, Request{Hours: 2})
	g := r.open(t, sh.Link)
	g.join("Ana")
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(filepath.Join(r.dir, file)); err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("%v %v", st, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, file)); strings.Contains(string(b), g.token) {
		t.Fatal("a viewer's token is on disk")
	}
	r.Close()
	r.start(t)
	got := r.List()
	if len(got) != 1 || got[0].Link != sh.Link || len(got[0].Viewers) != 1 {
		t.Fatalf("%+v", got)
	}
	again := r.open(t, sh.Link)
	again.token = g.token
	again.watch().next()

	r.Close()
	r.clock.add(3 * time.Hour)
	r.start(t)
	if len(r.List()) != 0 {
		t.Fatal("an ended link came back")
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, file)); strings.Contains(string(b), sh.ID) {
		t.Fatal("its keys stayed on disk")
	}
}

func TestWhatALinkRefusesToBe(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	if _, err := r.Create(ctx, "nope", Request{}); !errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
	for _, h := range []int{-1, MaxHours + 1} {
		if _, err := r.Create(ctx, "s1", Request{Hours: h}); !errors.Is(err, ErrHours) {
			t.Fatal(h, err)
		}
	}
	r.share(t, Request{})
	if _, err := r.Create(ctx, "s1", Request{}); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	if _, err := r.Create(ctx, "s2", Request{}); err != nil {
		t.Fatal(err)
	}
	r.EndAll()
	if len(r.List()) != 0 {
		t.Fatal("EndAll left one")
	}
}

// A session removed from Caprock takes its link with it.
func TestARemovedSessionEndsItsLink(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	g := r.open(t, r.share(t, Request{}).Link)
	g.join("Ana")
	w := g.watch()
	w.next()
	r.src.mu.Lock()
	r.src.gone = true
	r.src.mu.Unlock()
	r.Touch("s1")
	if f := w.next(); f.Type != "end" {
		t.Fatalf("%+v", f)
	}
	deadline := time.Now().Add(20 * time.Second)
	for len(r.List()) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the link outlived the session")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
