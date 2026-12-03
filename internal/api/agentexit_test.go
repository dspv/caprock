package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/dspv/caprock/internal/agents"
)

// exitAgents is v2Agents that remembers how sessions ended.
type exitAgents struct {
	*v2Agents
	exits map[string]agents.ExitReport
}

func (a *exitAgents) Exit(id string) (agents.ExitReport, bool) {
	r, ok := a.exits[id]
	return r, ok
}

func exitServer(t *testing.T, exits map[string]agents.ExitReport) (*exitAgents, *httptest.Server) {
	t.Helper()
	e := newEnv(t)
	// No termCh: the daemon holds no session, as after a program exited.
	ag := &exitAgents{v2Agents: &v2Agents{fakeAgents: &fakeAgents{avail: true}}, exits: exits}
	h := New(Deps{Store: e.st, Version: "t", Token: "tok", Now: func() time.Time { return e.now }, Agents: ag})
	e.srv.Config.Handler = h
	return ag, e.srv
}

// A session whose program exited at once is answered with the exit frame,
// early, and a normal close — not refused, which a tab read as "Can't
// connect · next try in 5 s" for good.
func TestTermV2SaysAnEarlyExitInsteadOfRefusing(t *testing.T) {
	_, srv := exitServer(t, map[string]agents.ExitReport{"s1": {SessionID: "s1", Agent: "claude", Code: 1, Early: true, Tail: "No conversation found"}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := dialV2(ctx, t, srv, "")
	f, err := readFrame(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if raw := string(f.text["exit"]); raw != `{"code":1,"early":1}` {
		t.Fatalf("first frame %+v", f)
	}
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatalf("close = %v; want 1000", err)
	}

	// The report itself, for the tab.
	resp, err := srv.Client().Get(srv.URL + "/v1/agents/s1/exit")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var rep agents.ExitReport
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&rep) != nil || rep.Tail != "No conversation found" || rep.Code != 1 {
		t.Fatalf("GET exit: %d %+v", resp.StatusCode, rep)
	}
}

// An exit that was not early, and a session with none recorded, are refused
// as before: the tab turns into the conversation with Continue here.
// An agent Caprock ended to free memory is answered with the exit frame,
// freed, so its tab shows the conversation with Continue at once instead
// of "Can't connect · next try in 10 s" (owner, 2026-10-25).
func TestTermV2SaysAFreedSessionEnded(t *testing.T) {
	_, srv := exitServer(t, map[string]agents.ExitReport{"s1": {SessionID: "s1", Agent: "claude", Code: -1, Freed: true}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := dialV2(ctx, t, srv, "")
	f, err := readFrame(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if raw := string(f.text["exit"]); raw != `{"code":-1,"freed":1}` {
		t.Fatalf("first frame %+v", f)
	}
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatalf("close = %v; want 1000", err)
	}
}

// A session somebody ended on purpose while its tab here was out of sight
// (End on a phone; owner, 2026-12-03) is answered with the exit frame,
// stopped, so the tab closes as the one that ended it did — not 409, which
// it read as a connection error.
func TestTermV2SaysAStoppedSessionEnded(t *testing.T) {
	_, srv := exitServer(t, map[string]agents.ExitReport{"s1": {SessionID: "s1", Agent: "claude", Code: 0, Stopped: true}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := dialV2(ctx, t, srv, "")
	f, err := readFrame(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if raw := string(f.text["exit"]); raw != `{"code":0,"stopped":1}` {
		t.Fatalf("first frame %+v", f)
	}
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatalf("close = %v; want 1000", err)
	}
	resp, err := srv.Client().Get(srv.URL + "/v1/agents/s1/exit")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var raw map[string]any
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&raw) != nil || raw["stopped"] != true {
		t.Fatalf("GET exit: %d %+v", resp.StatusCode, raw)
	}
}

func TestTermV2StillRefusesALateExitOrAnUnknownSession(t *testing.T) {
	for _, exits := range []map[string]agents.ExitReport{
		{"s1": {SessionID: "s1", Code: 0, Early: false}},
		{},
	} {
		_, srv := exitServer(t, exits)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if c, err := dialV2Err(ctx, srv, ""); err == nil {
			_ = c.CloseNow()
			t.Fatalf("%v: the socket was accepted", exits)
		}
		cancel()
		resp, err := srv.Client().Get(srv.URL + "/v1/agents/s2/exit")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("unknown session's exit: %d", resp.StatusCode)
		}
	}
}

// A running session has no exit yet; one whose exit is recorded is
// answered even in the moment the manager still holds it.
func TestAgentExitWhileRunningIs409(t *testing.T) {
	ag, srv := exitServer(t, map[string]agents.ExitReport{"s1": {SessionID: "s1", Code: 1, Early: true}})
	ag.held = map[string]bool{"s1": true, "s2": true}
	for id, want := range map[string]int{"s1": http.StatusOK, "s2": http.StatusConflict} {
		resp, err := srv.Client().Get(srv.URL + "/v1/agents/" + id + "/exit")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s: got %d, want %d", id, resp.StatusCode, want)
		}
	}
}

// The ended-tabs watch asks quietly: no report is 204, never 409 or 404,
// which the browser logs as errors.
func TestAgentExitQuietIs204WithoutAReport(t *testing.T) {
	ag, srv := exitServer(t, map[string]agents.ExitReport{"s1": {SessionID: "s1", Code: 0}})
	ag.held = map[string]bool{"s2": true}
	for id, want := range map[string]int{"s1": http.StatusOK, "s2": http.StatusNoContent, "s3": http.StatusNoContent} {
		resp, err := srv.Client().Get(srv.URL + "/v1/agents/" + id + "/exit?quiet=1")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s: got %d, want %d", id, resp.StatusCode, want)
		}
	}
}

// A session nobody asked to end says so (owner, 2026-11-20): the tab that
// falls back to a shell reads `unexpected` and offers Resume. A clean exit
// leaves the field out.
func TestAgentExitSaysUnexpected(t *testing.T) {
	_, srv := exitServer(t, map[string]agents.ExitReport{
		"s1": {SessionID: "s1", Agent: "claude", Code: -1, Unexpected: true, At: 1795198101896},
		"s2": {SessionID: "s2", Agent: "claude", Code: 0},
	})
	for id, want := range map[string]bool{"s1": true, "s2": false} {
		resp, err := srv.Client().Get(srv.URL + "/v1/agents/" + id + "/exit")
		if err != nil {
			t.Fatal(err)
		}
		var raw map[string]any
		err = json.NewDecoder(resp.Body).Decode(&raw)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", id, resp.StatusCode, err)
		}
		got, present := raw["unexpected"]
		if want && got != true || !want && present {
			t.Fatalf("%s: unexpected = %v (present %v)", id, got, present)
		}
	}
}
