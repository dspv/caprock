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

// start_teammate posts from this session's own id to the one team route and
// answers the new session; the daemon's refusal is the tool's error, and
// nothing is posted without a self.
func TestStartTeammate(t *testing.T) {
	var mu sync.Mutex
	var posts []string
	m := http.NewServeMux()
	m.HandleFunc("GET /v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pid") == "4242" {
			_, _ = io.WriteString(w, `[{"session_id":"lead-1","pid":4242,"status":"active"}]`)
			return
		}
		_, _ = io.WriteString(w, `[]`)
	})
	m.HandleFunc("POST /v1/team/start", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		posts = append(posts, string(b))
		mu.Unlock()
		if strings.Contains(string(b), `"agent":"gemini"`) {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":"gemini is not on this project's team; agent is one of: codex, claude"}`)
			return
		}
		_, _ = io.WriteString(w, `{"session_id":"mate-1","agent":"codex","name":"Codex · content","kind":"teammate"}`)
	})
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	mk := func(pid int) map[string]Tool {
		tl := &tools{c: &Client{Base: func() (string, error) { return srv.URL, nil }}, cwd: t.TempDir(), now: time.Now, parents: func() []int { return []int{pid} }}
		return map[string]Tool{"start_teammate": tl.teamTools()[0]}
	}
	out, errText := callTool(t, mk(4242), "start_teammate", map[string]any{"agent": " Codex ", "task": "Write the copy."})
	if errText != "" || out["session_id"] != "mate-1" || out["name"] != "Codex · content" {
		t.Fatalf("start = %v %s", out, errText)
	}
	if len(posts) != 1 || posts[0] != `{"agent":"codex","from":"lead-1","task":"Write the copy."}` {
		t.Fatalf("posted %q", posts)
	}
	if _, errText := callTool(t, mk(4242), "start_teammate", map[string]any{"agent": "gemini", "task": "x"}); !strings.Contains(errText, "not on this project's team") {
		t.Errorf("refusal: %q", errText)
	}
	if _, errText := callTool(t, mk(1), "start_teammate", map[string]any{"agent": "codex", "task": "x"}); !strings.Contains(errText, "could not tell which session") {
		t.Errorf("no self: %q", errText)
	}
	if _, errText := callTool(t, mk(4242), "start_teammate", map[string]any{"agent": "codex"}); errText == "" {
		t.Error("a start with no task")
	}
	if len(posts) != 2 {
		t.Errorf("posts %q", posts)
	}
}
