package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/liveshare"
)

// A live link is made, listed and ended at the machine: never from a paired
// phone, whatever its role, nor through the relay (ADR-131).
func TestLiveShareFromTheMachineOnly(t *testing.T) {
	e := newEnv(t)
	e.seed(t, t.TempDir())
	m := liveshare.New(liveshare.Options{Dir: t.TempDir(), Relay: func() (string, string) { return "ws://127.0.0.1:1", "https://m.example" }})
	defer m.Close()
	s, _, viewer, controller := pairedPhones(t, Deps{Store: e.st, Table: e.api.d.Table, Now: e.api.d.Now, Remote: &fakeRemote{on: true}, LiveShare: m})
	m.Start(context.Background(), s)

	w := httptest.NewRecorder()
	s.ServeHTTP(w, localJSON("POST", "/v1/sessions/s1/live-share", `{"hours":4,"history":true}`))
	var sh liveshare.Share
	if err := json.Unmarshal(w.Body.Bytes(), &sh); w.Code != http.StatusOK || err != nil || !strings.HasPrefix(sh.Link, "https://m.example/#/watch?") {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	routes := []string{"GET /v1/live-shares", "POST /v1/sessions/s1/live-share", "DELETE /v1/live-shares/" + sh.ID, "DELETE /v1/live-shares/" + sh.ID + "/viewers/x"}
	for name, tok := range map[string]string{"viewer": viewer.Token, "controller": controller.Token} {
		for _, rt := range routes {
			w = httptest.NewRecorder()
			s.ServeHTTP(w, relayedRequest(rt, tok, "Via", "1.1 caprock-remote"))
			if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "/#/watch") {
				t.Errorf("%s through the relay, %s: %d %s", name, rt, w.Code, w.Body)
			}
		}
	}
	for _, c := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/v1/live-shares", "", 200},
		{"POST", "/v1/sessions/s1/live-share", `{}`, 409},
		{"POST", "/v1/sessions/none/live-share", `{}`, 404},
		{"POST", "/v1/sessions/s1/live-share", `{"hours":9999}`, 400},
		{"DELETE", "/v1/live-shares/" + sh.ID + "/viewers/x", "", 404},
		{"DELETE", "/v1/live-shares/" + sh.ID, "", 204},
		{"DELETE", "/v1/live-shares/" + sh.ID, "", 404},
	} {
		w = httptest.NewRecorder()
		s.ServeHTTP(w, localJSON(c.method, c.path, c.body))
		if w.Code != c.code {
			t.Errorf("%s %s: %d, want %d: %s", c.method, c.path, w.Code, c.code, w.Body)
		}
	}
}

// What a viewer is sent is chosen here, so this is the test that nothing else
// leaves: no tool output, no file contents, no subagent, no harness-written
// turn, no secret redaction knows, no home folder.
func TestWhatALiveViewerSees(t *testing.T) {
	e := newEnv(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	cwd := filepath.Join(home, "work", "shop")
	e.seed(t, cwd)
	const key = "sk-ant-api03-AbCdEf0123456789xyzXYZ_abcdEFGH"
	add := func(kind event.Kind, tool, agent string, payload any) {
		b, _ := json.Marshal(payload)
		e.event(t, event.Event{SessionID: "s1", AgentID: agent, Source: event.SourceHook, Kind: kind, Tool: tool, Ts: e.now.Add(3 * time.Second), Payload: b})
	}
	input := func(m map[string]any) map[string]any { return map[string]any{"tool_input": m} }
	add(event.KindTurnUser, "", "", map[string]string{"prompt": "use " + key + " please<system-reminder>REMINDER</system-reminder>"})
	add(event.KindTurnUser, "", "", map[string]string{"prompt": "<bash-stdout>HARNESS</bash-stdout>"})
	// A page of that one alone reads on to the message before it.
	if msgs, more, err := e.api.LiveMessages(context.Background(), "s1", 0, 1); err != nil || !more || len(msgs) != 1 || msgs[0].Kind != "user" {
		t.Errorf("a page of nothing shown: %v %v %+v", err, more, msgs)
	}
	add(event.KindTurnAssistant, "", "", map[string]string{"text": "Look in " + filepath.Join(cwd, "main.go")})
	add(event.KindToolPre, "Bash", "", input(map[string]any{"command": "deploy --token " + key}))
	add(event.KindToolPost, "Bash", "", map[string]any{"tool_response": "TOOLOUTPUT"})
	add(event.KindToolPre, "Write", "", input(map[string]any{"file_path": cwd + "/.env", "content": "FILECONTENT"}))
	add(event.KindTurnAssistant, "", "agent-1", map[string]string{"text": "SUBAGENT"})
	add(event.KindToolPre, "AskUserQuestion", "", input(map[string]any{"questions": []map[string]any{{"question": "Ship it on Friday?"}}}))

	ctx := context.Background()
	msgs, more, err := e.api.LiveMessages(ctx, "s1", 0, 50)
	if err != nil || more {
		t.Fatal(err, more)
	}
	st, err := e.api.LiveState(ctx, "s1", true)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"m": msgs, "s": st})
	for _, never := range []string{key, "REMINDER", "HARNESS", "TOOLOUTPUT", "FILECONTENT", "SUBAGENT", home, filepath.ToSlash(home)} {
		if strings.Contains(string(b), strings.Trim(strconvQuote(never), `"`)) {
			t.Errorf("a viewer was sent %q: %s", never, b)
		}
	}
	for _, want := range []string{"Look in ~", "writing .env", "asks: Ship it on Friday?"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("a viewer is not told %q: %s", want, b)
		}
	}

	// Without the earlier conversation the title is not the first prompt.
	if st, err = e.api.LiveState(ctx, "s1", false); err != nil || st.Title != "shop" {
		t.Errorf("title %q %v", st.Title, err)
	}
	if _, err := e.api.LiveState(ctx, "none", true); !errors.Is(err, liveshare.ErrNoSession) {
		t.Errorf("no session: %v", err)
	}
	// A page is n events, newest last, and says there are older ones.
	msgs, more, err = e.api.LiveMessages(ctx, "s1", 0, 1)
	if err != nil || !more || len(msgs) != 1 || !strings.HasPrefix(msgs[0].Text, "asks:") {
		t.Errorf("%v %v %+v", err, more, msgs)
	}
}

// strconvQuote is s as JSON spells it, so a Windows path is looked for the
// way the answer carries it.
func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestALiveViewerSeesThePermissionAsked(t *testing.T) {
	e := newEnv(t)
	e.seed(t, t.TempDir())
	e.api.d.Agents = &permAgents{fakeAgents: fakeAgents{avail: true}, pending: &agents.Permission{ID: "p1", Tool: "Bash", Detail: "date > out.txt"}}
	st, err := e.api.LiveState(context.Background(), "s1", true)
	if err != nil || st.Waiting == nil || st.Waiting.Reason != "permission" || st.Waiting.Detail != "date > out.txt" {
		t.Fatalf("%v %+v", err, st.Waiting)
	}
}
