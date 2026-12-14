package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// fakeProcesses records the tells and inbox reads of local processes.
type fakeProcesses struct {
	NeighboursController
	mu    sync.Mutex
	calls []string
	err   error
}

func (f *fakeProcesses) TellAsProcess(_ context.Context, name, to, text string) ([]TellOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "tell|"+name+"|"+to+"|"+text)
	if f.err != nil {
		return nil, f.err
	}
	return []TellOutcome{{MessageID: 1, To: "s1", Name: "Alpha", Status: "waiting", Note: "waiting"}}, nil
}

func (f *fakeProcesses) ProcessInbox(_ context.Context, name string) ([]NeighbourMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "inbox|"+name)
	if f.err != nil {
		return nil, f.err
	}
	return []NeighbourMessage{{ID: 2, From: "s1", FromName: "Alpha", To: "process:deploy-bot", ToName: "deploy-bot", ToProcess: true, Text: "thanks"}}, nil
}

// A local process posts and polls exactly as other local clients POST:
// JSON over loopback with no token. The name is checked here; a name a
// live session has and the switch being off are 409.
func TestNeighbourRoutesForALocalProcess(t *testing.T) {
	e := newEnv(t)
	f := &fakeProcesses{}
	e.api.d.Neighbours = f

	var sent struct {
		Sent []TellOutcome `json:"sent"`
	}
	if code := e.send(t, http.MethodPost, "/v1/neighbours/tell", `{"from_name":"  deploy-bot ","to":"repo:shop","text":"done"}`, &sent); code != http.StatusOK || len(sent.Sent) != 1 {
		t.Fatalf("tell: %d %+v", code, sent)
	}
	var inbox struct {
		Messages []NeighbourMessage `json:"messages"`
	}
	if code := e.send(t, http.MethodPost, "/v1/neighbours/inbox", `{"name":"deploy-bot"}`, &inbox); code != http.StatusOK || len(inbox.Messages) != 1 || !inbox.Messages[0].ToProcess {
		t.Fatalf("inbox: %d %+v", code, inbox)
	}
	f.mu.Lock()
	if got := strings.Join(f.calls, ";"); got != "tell|deploy-bot|repo:shop|done;inbox|deploy-bot" {
		t.Errorf("calls = %q", got)
	}
	f.mu.Unlock()

	for _, c := range []struct {
		path, body string
		want       int
	}{
		{"/v1/neighbours/tell", `{"from":"s1","from_name":"deploy-bot","to":"s2","text":"hi"}`, http.StatusBadRequest},
		{"/v1/neighbours/tell", `{"to":"s2","text":"hi"}`, http.StatusBadRequest},
		{"/v1/neighbours/tell", `{"from_name":"deploy/bot","to":"s2","text":"hi"}`, http.StatusBadRequest},
		{"/v1/neighbours/tell", `{"from_name":"all","to":"s2","text":"hi"}`, http.StatusBadRequest},
		{"/v1/neighbours/tell", `{"from_name":"` + strings.Repeat("b", ProcessNameMax+1) + `","to":"s2","text":"hi"}`, http.StatusBadRequest},
		{"/v1/neighbours/inbox", `{"name":"deploy:bot"}`, http.StatusBadRequest},
		{"/v1/neighbours/inbox", `{"session":"s1","name":"deploy-bot"}`, http.StatusBadRequest},
	} {
		if code := e.send(t, http.MethodPost, c.path, c.body, nil); code != c.want {
			t.Errorf("%s %s: %d, want %d", c.path, c.body, code, c.want)
		}
	}

	for _, c := range []struct {
		err  error
		want int
	}{
		{fmt.Errorf("%w: Alpha", ErrNameTaken), http.StatusConflict},
		{ErrNeighboursOff, http.StatusConflict},
		{fmt.Errorf("%w: nobody", ErrNotANeighbour), http.StatusNotFound},
		{fmt.Errorf("%w: a process addresses a session, a name, or repo:<repository>", ErrBadMessage), http.StatusBadRequest},
	} {
		f.mu.Lock()
		f.err = c.err
		f.mu.Unlock()
		if code := e.send(t, http.MethodPost, "/v1/neighbours/tell", `{"from_name":"deploy-bot","to":"x","text":"hi"}`, nil); code != c.want {
			t.Errorf("tell with %v: %d, want %d", c.err, code, c.want)
		}
	}
	f.mu.Lock()
	f.err = ErrNeighboursOff
	f.mu.Unlock()
	if code := e.send(t, http.MethodPost, "/v1/neighbours/inbox", `{"name":"deploy-bot"}`, nil); code != http.StatusConflict {
		t.Errorf("inbox off: %d", code)
	}
}

func TestProcessName(t *testing.T) {
	for _, c := range []struct{ in, want string }{{"deploy-bot", "deploy-bot"}, {" local runner_2 ", "local runner_2"}, {"Βοτ", "Βοτ"}} {
		if got, err := ProcessName(c.in); err != nil || got != c.want {
			t.Errorf("ProcessName(%q) = %q, %v", c.in, got, err)
		}
	}
	for _, in := range []string{"", "   ", "ALL", "a.b", "process:x", strings.Repeat("x", 41)} {
		if _, err := ProcessName(in); err == nil {
			t.Errorf("ProcessName(%q) passed", in)
		}
	}
}
