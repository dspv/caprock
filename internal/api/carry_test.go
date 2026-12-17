package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/dspv/caprock/internal/carry"
	"github.com/dspv/caprock/internal/readiness"
)

// A token made at run time, so nothing here scans as a real one.
var fakeGHToken = "gho_" + strings.Repeat("FAKE", 9)

// fakeCarrier is one daemon's side: what it has to bring, what arrived, and
// what it kept of the sends. No CLI runs.
type fakeCarrier struct {
	mu      sync.Mutex
	auto    bool
	offer   carry.Offer
	token   string
	applied []carry.Payload
	removed []string
	ledger  map[string][]carry.Sent
	fail    error
	// included is the last read's include list.
	included []string
}

func (f *fakeCarrier) CarryOffer() carry.Offer { return f.offer }
func (f *fakeCarrier) CarryRead(_ context.Context, what, host string, include []string) (carry.Payload, error) {
	f.mu.Lock()
	f.included = include
	f.mu.Unlock()
	switch what {
	case carry.WhatGit:
		if f.offer.Git == nil {
			return carry.Payload{}, carry.ErrNothing
		}
		return carry.Payload{What: what, Name: f.offer.Git.Name, Email: f.offer.Git.Email}, nil
	case carry.WhatGitHub:
		if f.offer.GitHub == nil {
			return carry.Payload{}, carry.ErrNothing
		}
		return carry.Payload{What: what, Host: host, User: f.offer.GitHub.User, Token: f.token}, nil
	case carry.WhatTerminal:
		if f.offer.Terminal == nil {
			return carry.Payload{}, carry.ErrNothing
		}
		return carry.Payload{What: what, Terminal: &carry.Terminal{Dotfiles: []carry.File{{Path: ".zshrc", Data: []byte("plugins=(git)\n")}}}}, nil
	case carry.WhatAWS, carry.WhatHcloud, carry.WhatWrangler:
		for _, c := range f.offer.Cloud {
			if c.Provider == what {
				return carry.Payload{What: what, Cloud: &carry.Cloud{Files: []carry.File{{Path: "config", Data: []byte("[default]\nregion = eu-west-1\n")}}}}, nil
			}
		}
		return carry.Payload{}, carry.ErrNothing
	}
	return carry.Payload{What: what}, nil
}
func (f *fakeCarrier) CarryApply(_ context.Context, p carry.Payload) (carry.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return carry.Result{}, f.fail
	}
	f.applied = append(f.applied, p)
	if p.What == carry.WhatGitHub {
		return carry.Result{What: p.What, Detail: "signed in to github.com as " + p.User}, nil
	}
	if carry.Copies(p.What) {
		return carry.Result{What: p.What, Detail: p.What + " copied"}, nil
	}
	return carry.Result{What: p.What, Detail: p.Name + " <" + p.Email + ">"}, nil
}
func (f *fakeCarrier) CarryRemove(_ context.Context, what, host string) error {
	f.removed = append(f.removed, what+"@"+host)
	return nil
}
func (f *fakeCarrier) CarrySent(id string) []carry.Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]carry.Sent{}, f.ledger[id]...)
}
func (f *fakeCarrier) CarryRecord(id string, s carry.Sent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ledger == nil {
		f.ledger = map[string][]carry.Sent{}
	}
	var keep []carry.Sent
	for _, x := range f.ledger[id] {
		if x.What != s.What || x.Host != s.Host {
			keep = append(keep, x)
		}
	}
	f.ledger[id] = append(keep, s)
	return nil
}
func (f *fakeCarrier) CarryAuto() bool { return f.auto }

// carryPair is a laptop's API and a computer's behind a fake channel that
// delivers each request as the laptop's paired computer there.
func carryPair(t *testing.T, here, far *fakeCarrier) *Server {
	t.Helper()
	rs, ps, _, _ := pairedPhones(t, Deps{Carry: far})
	dev := pairedComputer(t, ps, "MacBook", true)
	fm := &fakeMachines{status: "online", far: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		r.RemoteAddr = testPhone
		r.Header.Set(deviceTokenHeader, dev.Token)
		rs.ServeHTTP(w, r)
	})}
	return New(Deps{Machines: fm, Carry: here})
}

// The page's automatic try: the identity and the GitHub sign-in reach the
// computer, the token in no answer; a second try is skipped; Remove signs
// it out there and keeps it from coming back by itself.
func TestCarryToAComputer(t *testing.T) {
	here := &fakeCarrier{auto: true, token: fakeGHToken, offer: carry.Offer{
		Git:    &carry.Identity{Name: "Ada", Email: "ada@example.com"},
		GitHub: &readiness.ForgeHost{Host: "github.com", User: "octo"},
		GitLab: []readiness.ForgeHost{},
	}}
	far := &fakeCarrier{}
	s := carryPair(t, here, far)

	w := serve(s, local("GET", "/v1/machines/mini/carry", ""))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"auto":true`) || !strings.Contains(w.Body.String(), `"user":"octo"`) {
		t.Fatalf("state: %d %s", w.Code, w.Body)
	}
	for _, what := range []string{"git", "github"} {
		w = serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"`+what+`","auto":true}`))
		if w.Code != 200 || strings.Contains(w.Body.String(), "FAKE") || strings.Contains(w.Body.String(), "skipped") {
			t.Fatalf("%s: %d %s", what, w.Code, w.Body)
		}
	}
	if len(far.applied) != 2 || far.applied[1].Token != fakeGHToken || far.applied[1].Host != "github.com" {
		t.Fatalf("applied %+v", far.applied)
	}
	if !strings.Contains(w.Body.String(), "signed in to github.com as octo") {
		t.Fatalf("answer %s", w.Body)
	}
	if w = serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"github","auto":true}`)); !strings.Contains(w.Body.String(), `"skipped":true`) || len(far.applied) != 2 {
		t.Fatalf("second auto try sent again: %s", w.Body)
	}
	if w = serve(s, local("POST", "/v1/machines/mini/carry/remove", `{"what":"github"}`)); w.Code != 200 || len(far.removed) != 1 || far.removed[0] != "github@github.com" {
		t.Fatalf("remove: %d %s %v", w.Code, w.Body, far.removed)
	}
	sent, _ := carry.Find(here.CarrySent("mini"), "github", "github.com")
	if sent.Removed == 0 {
		t.Fatalf("not kept as removed: %+v", sent)
	}
	if w = serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"github","auto":true}`)); !strings.Contains(w.Body.String(), `"skipped":true`) {
		t.Fatalf("came back by itself after Remove: %s", w.Body)
	}
	// A click brings it again.
	if w = serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"github"}`)); w.Code != 200 || len(far.applied) != 3 {
		t.Fatalf("click: %d %s", w.Code, w.Body)
	}
	b, _ := json.Marshal(here.CarrySent("mini"))
	if strings.Contains(string(b), "FAKE") {
		t.Fatalf("the ledger holds the token: %s", b)
	}
}

// With the switch off, nothing goes by itself; a click still does.
func TestCarryAutoOff(t *testing.T) {
	here := &fakeCarrier{offer: carry.Offer{Git: &carry.Identity{Name: "Ada", Email: "a@x.io"}}}
	far := &fakeCarrier{}
	s := carryPair(t, here, far)
	if w := serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"git","auto":true}`)); w.Code != http.StatusConflict || len(far.applied) != 0 {
		t.Fatalf("auto while off: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"git"}`)); w.Code != 200 || len(far.applied) != 1 {
		t.Fatalf("click: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"github"}`)); w.Code != http.StatusConflict {
		t.Fatalf("nothing to bring: %d %s", w.Code, w.Body)
	}
}

// An automatic try that failed there is kept and not tried again by itself.
func TestCarryFailureIsKept(t *testing.T) {
	here := &fakeCarrier{auto: true, offer: carry.Offer{Git: &carry.Identity{Name: "Ada", Email: "a@x.io"}}}
	far := &fakeCarrier{fail: errors.New("git config: could not lock config file")}
	s := carryPair(t, here, far)
	w := serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"git","auto":true}`))
	if w.Code < 400 || !strings.Contains(w.Body.String(), "could not lock") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if s, ok := carry.Find(here.CarrySent("mini"), "git", ""); !ok || s.Error == "" {
		t.Fatalf("not kept: %+v", here.ledger)
	}
	if w = serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"git","auto":true}`)); !strings.Contains(w.Body.String(), `"skipped":true`) {
		t.Fatalf("tried again by itself: %s", w.Body)
	}
}

// Only a computer allowed there may hand it a sign-in: not its own
// clients, not a phone. The laptop's routes are its own.
func TestCarryReceivingIsAComputers(t *testing.T) {
	far := &fakeCarrier{}
	rs, ps, viewer, controller := pairedPhones(t, Deps{Carry: far})
	dev := pairedComputer(t, ps, "MacBook", true)
	body := `{"what":"github","token":"` + fakeGHToken + `"}`
	for name, r := range map[string]*http.Request{
		"loopback":         local("POST", "/v1/setup/carry", body),
		"viewer phone":     fromDevice("POST", "/v1/setup/carry", body, viewer.Token),
		"controller phone": fromDevice("POST", "/v1/setup/carry", body, controller.Token),
		"loopback remove":  local("POST", "/v1/setup/carry/remove", `{"what":"github"}`),
	} {
		if w := serve(rs, r); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(far.applied) != 0 || len(far.removed) != 0 {
		t.Fatal("a refused caller's item was set")
	}
	if w := serve(rs, fromDevice("POST", "/v1/setup/carry", body, dev.Token)); w.Code != 200 || strings.Contains(w.Body.String(), "FAKE") {
		t.Fatalf("computer: %d %s", w.Code, w.Body)
	}
	if w := serve(rs, fromDevice("POST", "/v1/machines/mini/carry", `{"what":"git"}`, dev.Token)); w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
		t.Fatalf("a computer sent from this one: %d", w.Code)
	}
}

// An agent's sign-in run carries the URL it printed, joined back where the
// terminal wrapped it; a localhost callback is not offered.
func TestSetupRunAgentSignInURL(t *testing.T) {
	sh := &runShells{}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: winFacts()}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"claude"}`))
	long := "https://claude.ai/oauth/authorize?code=true&client_id=fake&redirect_uri=https%3A%2F%2Fconsole.anthropic.com%2Foauth%2Fcode%2Fcallback&scope=user%3Ainference&state=abc"
	first, rest := long[:setupCols-len("Visit: ")], long[setupCols-len("Visit: "):]
	sh.program = "claude"
	sh.screen = []string{"Opening browser to sign in…", "Visit: " + first, rest, "", "Paste code here if prompted >"}
	var b struct{ Runs []SetupRunView }
	_ = json.Unmarshal(serve(s, local("GET", "/v1/setup/runs", "")).Body.Bytes(), &b)
	if len(b.Runs) != 1 || b.Runs[0].URL != long {
		t.Fatalf("url %+v", b.Runs)
	}
}

func TestSignInURL(t *testing.T) {
	for _, tc := range []struct {
		screen []string
		want   string
	}{
		{[]string{"go to https://auth.openai.com/codex/device and enter ABCD-1234."}, "https://auth.openai.com/codex/device"},
		{[]string{"listening on https://localhost:1455/auth/callback"}, ""},
		{[]string{"nothing here"}, ""},
		{[]string{"(https://example.com/a)"}, "https://example.com/a"},
	} {
		if got := signInURL(tc.screen, setupCols); got != tc.want {
			t.Errorf("%q: %q", tc.screen, got)
		}
	}
}
