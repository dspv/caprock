package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// stubNeighbours is a daemon that knows one session (pid 4242, "me") with
// one neighbour, and records what the tools post.
type stubNeighbours struct {
	mu    sync.Mutex
	posts []string
	gets  []string // the query of each GET /v1/neighbours
	on    bool
	procs bool // neighbours lists a local process
}

func (s *stubNeighbours) handler(t *testing.T) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pid") == "4242" {
			_, _ = io.WriteString(w, `[{"session_id":"me","pid":4242,"status":"active","name":"Checkout lead","title":"Agent title","description":"Checkout lead"}]`)
			return
		}
		_, _ = io.WriteString(w, `[]`)
	})
	m.HandleFunc("GET /v1/neighbours", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("session") != "me" {
			t.Errorf("neighbours asked for %q", r.URL.RawQuery)
		}
		s.mu.Lock()
		s.gets = append(s.gets, r.URL.RawQuery)
		s.mu.Unlock()
		if !s.on {
			_, _ = io.WriteString(w, `{"on":false,"neighbours":[],"messages":[],"notes":[]}`)
			return
		}
		elsewhere := ""
		if r.URL.Query().Get("scope") == "computer" {
			elsewhere = `,"elsewhere":[{"session_id":"far-1","name":"Pricing copy","agent":"claude","subscription_label":"own sign-in","files":[],"receives":"hooks","repository":"site","checkout":"/r/site"}]`
		}
		if s.procs {
			elsewhere += `,"processes":[{"name":"deploy-bot","id":"process:deploy-bot","last_posted":1764763200000,
				"notes":[{"id":6,"ts":1764763200000,"from":"process:deploy-bot","from_name":"deploy-bot","from_process":true,"to":"me","to_name":"Checkout","text":"staging is green"}]}]`
		}
		_, _ = io.WriteString(w, `{"on":true,"session_id":"me","checkout":"/r/shop","neighbours":[{"session_id":"nb-1","name":"Fix login","agent":"claude","subscription_label":"Zen","files":["a.go"],"receives":"hooks"}],
			"notes":[{"id":1,"ts":1764763200000,"from":"nb-1","from_name":"Fix login","to":"me","to_name":"Checkout","text":"I own a.go"},
			{"id":2,"ts":1764763100000,"from":"far-1","from_name":"Pricing copy","to":"me","to_name":"Checkout","text":"prices are final","from_repository":"site","to_repository":"shop"}]`+elsewhere+`}`)
	})
	post := func(w http.ResponseWriter, r *http.Request, reply string) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s without a JSON content type", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.posts = append(s.posts, r.URL.Path+" "+string(b))
		s.mu.Unlock()
		_, _ = io.WriteString(w, reply)
	}
	m.HandleFunc("POST /v1/neighbours/tell", func(w http.ResponseWriter, r *http.Request) {
		post(w, r, `{"sent":[{"message_id":3,"to":"nb-1","name":"Fix login","status":"waiting","note":"waiting for \"Fix login\"'s next step"}]}`)
	})
	m.HandleFunc("POST /v1/neighbours/inbox", func(w http.ResponseWriter, r *http.Request) {
		post(w, r, `{"messages":[{"id":4,"ts":1764763200000,"from":"nb-1","from_name":"Fix login","text":"done with a.go"},
			{"id":5,"ts":1764763300000,"from":"far-1","from_name":"Pricing copy","text":"see site/pricing.md","from_repository":"site","to_repository":"shop"},
			{"id":7,"ts":1764763400000,"from":"process:deploy-bot","from_name":"deploy-bot","from_process":true,"text":"deploy done"}]}`)
	})
	return m
}

func neighbourTools(t *testing.T, s *stubNeighbours, pid int) map[string]Tool {
	t.Helper()
	srv := httptest.NewServer(s.handler(t))
	t.Cleanup(srv.Close)
	tl := &tools{c: &Client{Base: func() (string, error) { return srv.URL, nil }}, cwd: t.TempDir(), now: time.Now, parents: func() []int { return []int{pid} }}
	out := map[string]Tool{}
	for _, x := range tl.neighbourTools() {
		out[x.Name] = x
	}
	for _, x := range tl.jarvisTools() {
		if x.Name == "whoami" {
			out[x.Name] = x
		}
	}
	return out
}

// rawTool is a tool's answer text as the agent reads it.
func rawTool(t *testing.T, ts map[string]Tool, name string, args any) string {
	t.Helper()
	res := (&Server{}).call(context.Background(), ts[name], mustJSON(t, args))
	return res["content"].([]map[string]any)[0]["text"].(string)
}

// Issue #1254: every answer that names a session leads with the name its
// card shows now (a rename in Caprock first), its session id beside it.
func TestNeighbourToolsLeadWithTheName(t *testing.T) {
	ts := neighbourTools(t, &stubNeighbours{on: true}, 4242)
	for _, c := range []struct{ tool, want string }{
		{"whoami", `{"title":"Checkout lead","session_id":"me",`},
		{"neighbours", `"neighbours":[{"name":"Fix login","session_id":"nb-1",`},
		{"neighbours", `"notes":[{"from":"Fix login","from_session":"nb-1","to":"Checkout","to_session":"me",`},
		{"inbox", `"messages":[{"from":"Fix login","from_session":"nb-1",`},
	} {
		if got := rawTool(t, ts, c.tool, map[string]any{}); !strings.Contains(got, c.want) {
			t.Errorf("%s answers\n%s\nwithout %s", c.tool, got, c.want)
		}
	}
	if got := rawTool(t, ts, "tell_session", map[string]any{"to": "nb-1", "message": "hi"}); !strings.Contains(got, `"sent":[{"name":"Fix login","to":"nb-1",`) {
		t.Errorf("tell_session answers %s", got)
	}
}

// neighbours lists this session's neighbours and the notes; tell_session
// posts from this session's own id; inbox reads this session's messages.
func TestNeighbourToolsSpeakForTheirOwnSession(t *testing.T) {
	s := &stubNeighbours{on: true}
	ts := neighbourTools(t, s, 4242)
	out, errText := callTool(t, ts, "neighbours", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	nbs := out["neighbours"].([]any)
	if len(nbs) != 1 || nbs[0].(map[string]any)["name"] != "Fix login" || out["session_id"] != "me" {
		t.Fatalf("neighbours = %v", out)
	}
	if notes := out["notes"].([]any); len(notes) != 2 || notes[0].(map[string]any)["text"] != "I own a.go" {
		t.Errorf("notes = %v", out["notes"])
	}
	out, errText = callTool(t, ts, "tell_session", map[string]any{"to": "Fix login", "message": "I take b.go"})
	if errText != "" || !strings.Contains(string(mustJSON(t, out)), `"status":"waiting"`) {
		t.Fatalf("tell_session = %v %s", out, errText)
	}
	out, errText = callTool(t, ts, "inbox", map[string]any{})
	if errText != "" || len(out["messages"].([]any)) != 3 {
		t.Fatalf("inbox = %v %s", out, errText)
	}
	var tell map[string]string
	if err := json.Unmarshal([]byte(strings.TrimPrefix(s.posts[0], "/v1/neighbours/tell ")), &tell); err != nil || tell["from"] != "me" || tell["to"] != "Fix login" || tell["text"] != "I take b.go" {
		t.Errorf("posted %q", s.posts)
	}
	if s.posts[1] != `/v1/neighbours/inbox {"session":"me"}` {
		t.Errorf("inbox posted %q", s.posts[1])
	}
}

// Issue #1267: neighbours answers as before unless asked for the computer's
// scope, which adds the sessions of other repositories as elsewhere, each
// with its repository and without files; a message between two
// repositories names them in notes and inbox, and tell_session's answer
// names the recipient's.
func TestNeighbourToolsAcrossRepositories(t *testing.T) {
	s := &stubNeighbours{on: true}
	ts := neighbourTools(t, s, 4242)
	out, errText := callTool(t, ts, "neighbours", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	if _, ok := out["elsewhere"]; ok {
		t.Errorf("the default scope lists other repositories: %v", out)
	}
	if got := rawTool(t, ts, "neighbours", map[string]any{"scope": "computer"}); !strings.Contains(got, `"elsewhere":[{"name":"Pricing copy","session_id":"far-1","repository":"site",`) || strings.Contains(got, `"files":[]`) {
		t.Errorf("computer scope answers %s", got)
	}
	if s.gets[0] != "session=me" || s.gets[1] != "scope=computer&session=me" {
		t.Errorf("asked %q", s.gets)
	}
	if got := rawTool(t, ts, "neighbours", map[string]any{}); !strings.Contains(got, `"from_repository":"site"`) || !strings.Contains(got, `"to_repository":"shop"`) {
		t.Errorf("a note across repositories does not name them: %s", got)
	}
	if got := rawTool(t, ts, "inbox", map[string]any{}); !strings.Contains(got, `{"from":"Pricing copy","from_session":"far-1","from_repository":"site",`) ||
		strings.Contains(got, `"from_session":"nb-1","from_repository"`) {
		t.Errorf("inbox answers %s", got)
	}
	if _, errText := callTool(t, ts, "neighbours", map[string]any{"scope": "galaxy"}); !strings.Contains(errText, "scope is") {
		t.Errorf("an unknown scope: %q", errText)
	}
}

// ADR-123, amended 2026-12-13: a local process that is no session is
// listed under its own heading, and wherever a tool names it as a sender it
// says it is a local process, not a session.
func TestNeighbourToolsNameALocalProcess(t *testing.T) {
	ts := neighbourTools(t, &stubNeighbours{on: true, procs: true}, 4242)
	got := rawTool(t, ts, "neighbours", map[string]any{})
	if !strings.Contains(got, `"processes":[{"name":"deploy-bot","what":"a local process, not a session","last_posted":`) ||
		!strings.Contains(got, `"from":"deploy-bot (a local process, not a session)","from_session":"process:deploy-bot"`) {
		t.Errorf("neighbours answers %s", got)
	}
	if got := rawTool(t, ts, "neighbours", map[string]any{"scope": "computer"}); !strings.Contains(got, `"processes":[`) {
		t.Errorf("computer scope answers %s", got)
	}
	if got := rawTool(t, ts, "inbox", map[string]any{}); !strings.Contains(got, `{"from":"deploy-bot (a local process, not a session)","from_session":"process:deploy-bot",`) {
		t.Errorf("inbox answers %s", got)
	}
	if got := rawTool(t, neighbourTools(t, &stubNeighbours{on: true}, 4242), "neighbours", map[string]any{}); strings.Contains(got, `"processes"`) {
		t.Errorf("no process, yet a heading: %s", got)
	}
}

// A server that cannot tell which session runs it writes nothing; one over
// the size or switched off says so.
func TestNeighbourToolsRefuseWithoutASelf(t *testing.T) {
	s := &stubNeighbours{on: false}
	ts := neighbourTools(t, s, 9999)
	if _, errText := callTool(t, ts, "tell_session", map[string]any{"to": "x", "message": "hi"}); !strings.Contains(errText, "could not tell which session") {
		t.Errorf("tell without a self: %q", errText)
	}
	if _, errText := callTool(t, ts, "inbox", map[string]any{}); !strings.Contains(errText, "could not tell which session") {
		t.Errorf("inbox without a self: %q", errText)
	}
	if len(s.posts) != 0 {
		t.Errorf("posted %q", s.posts)
	}
	ts = neighbourTools(t, s, 4242)
	if _, errText := callTool(t, ts, "tell_session", map[string]any{"to": "x", "message": strings.Repeat("x", 3000)}); !strings.Contains(errText, "over 2 KB") {
		t.Errorf("long message: %q", errText)
	}
	out, _ := callTool(t, ts, "neighbours", map[string]any{})
	if out["on"] != false || !strings.Contains(out["note"].(string), "Turned off") {
		t.Errorf("off: %v", out)
	}
}

// post reaches the neighbours' two routes and nothing else, whatever the
// caller asks.
func TestClientPostReachesOnlyTheNeighbours(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer srv.Close()
	c := &Client{Base: func() (string, error) { return srv.URL, nil }}
	for _, p := range []string{"/v1/agents", "/v1/settings", "/v1/agents/x/input", "/v1/neighbours"} {
		if err := c.post(context.Background(), p, map[string]string{}, &struct{}{}); err == nil {
			t.Errorf("post %s went through", p)
		}
	}
	if called {
		t.Error("the daemon was reached")
	}
}
