package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/liveshare"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

// What somebody on a link writes reaches the agent under their name, and can
// never be a slash command or a "!" shell line.
func TestALiveMessageCarriesItsName(t *testing.T) {
	e := newEnv(t)
	q := &fakeQueue{}
	e.api.d.Queue = q
	ctx := context.Background()
	e.api.d.Agents = &permAgents{}
	if _, err := e.api.LiveSay(ctx, "s1", "Ana", "hi"); !errors.Is(err, liveshare.ErrCantType) || len(q.sent) != 0 {
		t.Fatalf("typed into a session Caprock did not start: %v %q", err, q.sent)
	}
	a := &permAgents{fakeAgents: fakeAgents{held: map[string]bool{"s1": true}}}
	e.api.d.Agents = a
	for _, text := range []string{"/clear", "!rm -rf .", "use the new button"} {
		id, err := e.api.LiveSay(ctx, "s1", "Ana Pérez", text)
		if err != nil || id != 1 {
			t.Fatal(id, err)
		}
		if got := q.sent[len(q.sent)-1]; got != "[Ana Pérez, by live link] "+text {
			t.Errorf("%q", got)
		}
	}
	a.pending = &agents.Permission{ID: "p1", Tool: "Bash", Detail: "make"}
	if err := e.api.LiveAnswer(ctx, "s1", "p0", true); err == nil {
		t.Error("an older question was answered")
	}
	if err := e.api.LiveAnswer(ctx, "s1", "p1", true); err != nil || strings.Join(a.answered, ",") != "allow" {
		t.Error(err, a.answered)
	}
}

// Yes from afar only to a question shown complete, and never to one of
// several.
func TestWhichQuestionAViewerCanAnswer(t *testing.T) {
	e := newEnv(t)
	e.seed(t, t.TempDir())
	for name, c := range map[string]struct {
		p      agents.Permission
		prompt string
		whole  bool
	}{
		"plain":       {agents.Permission{Detail: "make test"}, "p1", true},
		"a secret":    {agents.Permission{Detail: "curl -H 'x: sk-ant-api03-FAKE0123456789xyzXYZ_abcdEFGH'"}, "p1", false},
		"long":        {agents.Permission{Detail: strings.Repeat("a b ", 400)}, "p1", false},
		"cut already": {agents.Permission{Detail: "make && rm…"}, "p1", false},
		"no words":    {agents.Permission{}, "p1", false},
		"several":     {agents.Permission{Detail: "make", Queued: 1}, "", false},
		"off screen":  {agents.Permission{Detail: "make", FromScreen: true}, "", false},
	} {
		c.p.ID, c.p.Tool = "p1", "Bash"
		e.api.d.Agents = &permAgents{pending: &c.p}
		st, err := e.api.LiveState(context.Background(), "s1", true)
		if err != nil || st.Waiting == nil || st.Waiting.Prompt != c.prompt || st.Waiting.Whole != c.whole {
			t.Errorf("%s: %v %+v", name, err, st.Waiting)
		}
	}
}

func TestLivePeopleRoutesAreTheMachines(t *testing.T) {
	e := newEnv(t)
	e.seed(t, t.TempDir())
	m := liveshare.New(liveshare.Options{Dir: t.TempDir(), Relay: func() (string, string) { return "ws://127.0.0.1:1", "https://m.example/" }})
	defer m.Close()
	tc := &team.Controller{DataDir: t.TempDir()}
	s, _, _, controller := pairedPhones(t, Deps{Store: e.st, Table: e.api.d.Table, Now: e.api.d.Now, Remote: &fakeRemote{on: true}, LiveShare: m, Team: tc})
	m.Start(context.Background(), s)
	if err := store.AddLiveShareEntry(context.Background(), e.st.DB(), store.LiveShareEntry{Ts: 1, ShareID: "x", SessionID: "s1", Actor: "Ana", Action: "said", Text: "hello there"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		route, body string
		code        int
	}{
		{"PUT /v1/live-shares/x/viewers/y/right", `{"right":"control"}`, 404},
		{"PUT /v1/live-shares/x/viewers/y/right", `{"right":"root"}`, 400},
		{"PUT /v1/live-shares/x/driver", `{"viewer":"y"}`, 404},
		{"POST /v1/live-shares/x/suggestions/z", `{"send":true}`, 404},
		{"GET /v1/sessions/s1/live-log", "", 200},
		{"POST /v1/team/live-pass", `{"link":"x"}`, 404},
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, relayedRequest(c.route, controller.Token, "Via", "1.1 caprock-remote"))
		if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "hello") {
			t.Errorf("a paired phone, %s: %d %s", c.route, w.Code, w.Body)
		}
		method, path, _ := strings.Cut(c.route, " ")
		w = httptest.NewRecorder()
		s.ServeHTTP(w, localJSON(method, path, c.body))
		if w.Code != c.code {
			t.Errorf("%s: %d, want %d: %s", c.route, w.Code, c.code, w.Body)
		}
	}
}

// A teammate's link opens this computer's own page with the pass, whatever
// page the pasted link names.
func TestOpeningALinkAsAMember(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case teamapi.PathHello:
			_ = json.NewEncoder(w).Encode(teamapi.Hello{Majors: []int{1}, Features: []string{teamapi.FeaturePasses}})
		case teamapi.PathPass:
			_ = json.NewEncoder(w).Encode(teamapi.PassResponse{Pass: "the.pass"})
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	if err := team.Save(dir, team.State{Server: srv.URL, Team: "Platform", MachineID: "m"}); err != nil {
		t.Fatal(err)
	}
	m := liveshare.New(liveshare.Options{Dir: dir, Relay: func() (string, string) { return "", "https://m.example/" }})
	defer m.Close()
	s := New(Deps{Version: "t", LiveShare: m, Team: &team.Controller{DataDir: dir, Secret: secret.File{Path: filepath.Join(dir, "secret")}}})
	k := strings.Repeat("a", 43)
	for link, code := range map[string]int{
		"https://evil.example/#/watch?r=wss://relay.example&h=" + k + "&k=" + k + "&s=" + k: 200,
		"https://m.example/#/watch?r=wss://relay.example&h=" + k + "&k=" + k:                400,
		"https://m.example/": 400,
	} {
		b, _ := json.Marshal(map[string]string{"link": link})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, localJSON("POST", "/v1/team/live-pass", string(b)))
		var out struct{ URL string }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != code || code == 200 && (!strings.HasPrefix(out.URL, "https://m.example/#/watch?") || !strings.Contains(out.URL, "p=the.pass")) {
			t.Errorf("%s: %d %s", link, w.Code, w.Body)
		}
	}
}
