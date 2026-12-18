package omi

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"sync"
	"time"
)

// A started sign-in, kept in memory only, by its state. A state is used
// once: taken out on the first callback that names it, whatever happens
// next. How each sign-in ended is kept by flow id for flowTTL, so Settings
// can say connected or why not.

type flow struct {
	id       string // what the screen polls, never the state
	verifier string
	redirect string
	scope    string
	expires  time.Time
}

// FlowStatus is how a sign-in is going.
type FlowStatus struct {
	Status string `json:"status"` // pending | ok | error | expired
	Error  string `json:"error,omitempty"`
	at     time.Time
}

type flows struct {
	mu    sync.Mutex
	open  map[string]flow
	ended map[string]FlowStatus
}

func (f *flows) put(state string, fl flow) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.open == nil {
		f.open = map[string]flow{}
	}
	now := time.Now()
	for k, v := range f.open {
		if now.After(v.expires) {
			delete(f.open, k)
		}
	}
	f.open[state] = fl
}

func (f *flows) take(state string) (flow, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fl, ok := f.open[state]
	delete(f.open, state)
	if !ok || state == "" || time.Now().After(fl.expires) {
		return flow{}, false
	}
	if f.ended == nil {
		f.ended = map[string]FlowStatus{}
	}
	f.ended[fl.id] = FlowStatus{Status: "pending", at: time.Now()}
	return fl, true
}

func (f *flows) finish(id string, st FlowStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ended == nil {
		f.ended = map[string]FlowStatus{}
	}
	now := time.Now()
	for k, v := range f.ended {
		if now.Sub(v.at) > flowTTL {
			delete(f.ended, k)
		}
	}
	st.at = now
	f.ended[id] = st
}

func (f *flows) status(id string) FlowStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	if st, ok := f.ended[id]; ok && time.Since(st.at) <= flowTTL {
		return st
	}
	now := time.Now()
	for _, fl := range f.open {
		if fl.id == id && id != "" && now.Before(fl.expires) {
			return FlowStatus{Status: "pending"}
		}
	}
	return FlowStatus{Status: "expired", Error: "The sign-in was not finished in time. Start it again."}
}

// StartSignIn begins a sign-in for a daemon listening on port and returns
// Omi's consent page and the flow id the screen polls. more asks for
// conversations and to-dos too.
func (s *Service) StartSignIn(port string, more bool) (authURL, flowID string) {
	scope := Scope
	if more {
		scope = MoreScope
	}
	state := RandomString(24)
	verifier := RandomString(48) // 64 characters; RFC 7636 wants 43–128
	redirect := RedirectURI(port)
	flowID = RandomString(12)
	s.flows.put(state, flow{id: flowID, verifier: verifier, redirect: redirect, scope: scope, expires: time.Now().Add(flowTTL)})
	return s.client().AuthURL(state, verifier, redirect, scope), flowID
}

// SignInStatus is how the sign-in flowID is going.
func (s *Service) SignInStatus(flowID string) FlowStatus { return s.flows.status(flowID) }

// ErrFlowUnknown is a callback whose state no started sign-in has.
var ErrFlowUnknown = errors.New("this sign-in link has expired or was already used: start again from Settings → Omi in Caprock")

// Finish completes the sign-in Omi sent the browser back with: the
// callback's state, code, iss, and error fields as Omi gave them.
func (s *Service) Finish(ctx context.Context, state, code, iss, oauthErr, oauthErrDesc string) error {
	fl, ok := s.flows.take(state)
	if !ok {
		return ErrFlowUnknown
	}
	fail := func(err error) error {
		s.flows.finish(fl.id, FlowStatus{Status: "error", Error: err.Error()})
		return err
	}
	if oauthErr != "" {
		msg := oauthErrDesc
		if msg == "" {
			msg = oauthErr
		}
		if oauthErr == "access_denied" {
			msg = "you did not allow Caprock to read your memories"
		}
		return fail(fmt.Errorf("not connected to Omi: %s", clip(msg, 200)))
	}
	// RFC 9207: Omi names itself on the way back; another issuer is a mix-up.
	if iss != "" && iss != s.client().base() {
		return fail(errors.New("the answer came from another sign-in server than Omi's"))
	}
	if code == "" {
		return fail(errors.New("the answer from Omi carried no code: start again from Settings → Omi"))
	}
	t, err := s.client().Exchange(ctx, code, fl.verifier, fl.redirect)
	if err != nil {
		return fail(err)
	}
	if t.Refresh == "" {
		return fail(errors.New("no refresh token came from Omi, so Caprock could not stay connected: try again"))
	}
	if t.Scope == "" {
		t.Scope = fl.scope // RFC 6749 §5.1: unsaid means as asked
	}
	more := fl.scope == MoreScope && grantsMore(t.Scope)
	if err := s.connect(ctx, credential{Auth: AuthOAuth, Access: t.Access, Refresh: t.Refresh, Expiry: t.Expiry}, t.Scope, more); err != nil {
		return fail(err)
	}
	s.flows.finish(fl.id, FlowStatus{Status: "ok"})
	return nil
}

// ResultPage is the small page the browser lands on after Omi's consent:
// self-contained, no script, nothing loaded from anywhere.
func ResultPage(w http.ResponseWriter, code int, ok bool, msg string) {
	title, mark := "Could not connect Omi", "&#x2715;"
	if ok {
		title, mark = "Omi is connected", "&#x2713;"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(code)
	fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s · Caprock</title>
<style>body{font:16px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;margin:0;min-height:100vh;display:grid;place-items:center;background:#f6f5f2;color:#1d1d1b}@media(prefers-color-scheme:dark){body{background:#1b1b1a;color:#ecebe7}}main{max-width:32rem;padding:2rem}h1{font-size:1.4rem;margin:0 0 .5rem}.m{font-size:2rem}</style></head>
<body><main><div class="m">%s</div><h1>%s</h1><p>%s</p></main></body></html>`, title, mark, title, html.EscapeString(msg))
}
