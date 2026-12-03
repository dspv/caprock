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
	on    bool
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
		if !s.on {
			_, _ = io.WriteString(w, `{"on":false,"neighbours":[],"messages":[],"notes":[]}`)
			return
		}
		_, _ = io.WriteString(w, `{"on":true,"session_id":"me","checkout":"/r/shop","neighbours":[{"session_id":"nb-1","name":"Fix login","agent":"claude","subscription_label":"Zen","files":["a.go"],"receives":"hooks"}],
			"notes":[{"id":1,"ts":1764763200000,"from":"nb-1","from_name":"Fix login","to":"me","to_name":"Checkout","text":"I own a.go"}]}`)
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
		post(w, r, `{"messages":[{"id":4,"ts":1764763200000,"from":"nb-1","from_name":"Fix login","text":"done with a.go"}]}`)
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
	if notes := out["notes"].([]any); len(notes) != 1 || notes[0].(map[string]any)["text"] != "I own a.go" {
		t.Errorf("notes = %v", out["notes"])
	}
	out, errText = callTool(t, ts, "tell_session", map[string]any{"to": "Fix login", "message": "I take b.go"})
	if errText != "" || !strings.Contains(string(mustJSON(t, out)), `"status":"waiting"`) {
		t.Fatalf("tell_session = %v %s", out, errText)
	}
	out, errText = callTool(t, ts, "inbox", map[string]any{})
	if errText != "" || len(out["messages"].([]any)) != 1 {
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
