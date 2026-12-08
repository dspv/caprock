package mcp

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// stubHandovers is a daemon that knows this session ("me", pid 4242), one
// approved hand-over (7, to "me") and one declined (8), and records posts.
type stubHandovers struct {
	mu    sync.Mutex
	posts []string
}

func (s *stubHandovers) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pid") == "4242" {
			_, _ = io.WriteString(w, `[{"session_id":"me","pid":4242,"status":"active"}]`)
			return
		}
		_, _ = io.WriteString(w, `[]`)
	})
	m.HandleFunc("POST /v1/handovers", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.posts = append(s.posts, string(b))
		s.mu.Unlock()
		_, _ = io.WriteString(w, `{"id":9,"ts":1764763200000,"from":"me","to":"nb-1","to_name":"Fix login","task":"Run the tests.","task_sha256":"abc","status":"pending","approved_by_owner":false}`)
	})
	m.HandleFunc("GET /v1/handovers/{id}", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("id") {
		case "7":
			_, _ = io.WriteString(w, `{"id":7,"ts":1764763200000,"from":"nb-1","from_name":"Fix login","to":"me","task":"Run the tests.","task_sha256":"abc","status":"approved","approved_by_owner":true,"approved_via":"phone","decided_at":1764763260000}`)
		case "8":
			_, _ = io.WriteString(w, `{"id":8,"from":"nb-1","to":"other","task":"Delete it.","status":"declined","approved_by_owner":false}`)
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no such hand-over"}`)
		}
	})
	return m
}

func handoverToolsFor(t *testing.T, s *stubHandovers) map[string]Tool {
	t.Helper()
	srv := httptest.NewServer(s.handler())
	t.Cleanup(srv.Close)
	tl := &tools{c: &Client{Base: func() (string, error) { return srv.URL, nil }}, cwd: t.TempDir(), now: time.Now, parents: func() []int { return []int{4242} }}
	out := map[string]Tool{}
	for _, x := range tl.handoverTools() {
		out[x.Name] = x
	}
	return out
}

// hand_over asks from this session's own id and says nothing was sent;
// verify_assignment says approved only for what the daemon says the user
// approved, and whether it was meant for this session — an unknown number
// or a declined one is no authority.
func TestHandoverTools(t *testing.T) {
	s := &stubHandovers{}
	ts := handoverToolsFor(t, s)
	out, errText := callTool(t, ts, "hand_over", map[string]any{"to": "Fix login", "task": "Run the tests.", "why": "it owns them"})
	if errText != "" || out["status"] != "pending" || out["approved_by_owner"] != false || !strings.Contains(out["note"].(string), "Nothing was sent") {
		t.Fatalf("hand_over = %v %s", out, errText)
	}
	if len(s.posts) != 1 || s.posts[0] != `{"from":"me","task":"Run the tests.","to":"Fix login","why":"it owns them"}` {
		t.Errorf("posted %q", s.posts)
	}

	out, errText = callTool(t, ts, "verify_assignment", map[string]any{"id": 7})
	if errText != "" || out["approved_by_owner"] != true || out["for_this_session"] != true || out["task"] != "Run the tests." || out["approved_via"] != "phone" {
		t.Errorf("verify 7 = %v %s", out, errText)
	}
	out, _ = callTool(t, ts, "verify_assignment", map[string]any{"id": 8})
	if out["approved_by_owner"] != false || out["for_this_session"] != false || !strings.Contains(out["note"].(string), "Not approved") {
		t.Errorf("verify 8 = %v", out)
	}
	out, errText = callTool(t, ts, "verify_assignment", map[string]any{"id": 99})
	if errText != "" || out["approved_by_owner"] != false || out["status"] != "unknown" {
		t.Errorf("verify 99 = %v %s", out, errText)
	}
}

// No tool reaches the approval: the client posts to its allowlist only.
func TestNoToolApproves(t *testing.T) {
	c := &Client{Base: func() (string, error) { return "http://127.0.0.1:1", nil }}
	if err := c.post(t.Context(), "/v1/handovers/1/approve", map[string]string{}, nil); err == nil || !strings.Contains(err.Error(), "does not write to") {
		t.Errorf("post to approve: %v", err)
	}
}
