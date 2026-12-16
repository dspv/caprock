package shim

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/probe"
)

// A `claude` Caprock runs for itself — `claude mcp list` for the inspector's
// Connectors section, once a minute per folder — fires SessionStart and
// SessionEnd like any session, and its hooks inherit CAPROCK_PROBE. Each used
// to reach the daemon and be recorded as an empty session that began and
// ended in the same second. A marked hook never reaches the daemon: no
// request, nothing on stdout but the reply an agent expects with no daemon.
func TestAProbesHooksNeverReachTheDaemon(t *testing.T) {
	dir := isolate(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"decision":"block","reason":"keep going"}`)
	}))
	defer srv.Close()
	runtimeFor(t, dir, srv.URL)
	t.Setenv(probe.Env, "1")

	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "Stop", "SessionEnd"} {
		if out := runShim(t, hookBody(t, ev), 5*time.Second); out != "" {
			t.Errorf("%s: stdout = %q; a probe's hook prints nothing", ev, out)
		}
	}
	var out bytes.Buffer
	RunCursor(strings.NewReader(`{"hook_event_name":"sessionStart","conversation_id":"c"}`), &out)
	if got := strings.TrimSpace(out.String()); got != cursorReply("sessionStart") {
		t.Errorf("cursor: stdout = %q; want Cursor's neutral reply", got)
	}
	out.Reset()
	RunBrain(GeminiArg, strings.NewReader(`{"hook_event_name":"SessionStart","session_id":"g"}`), &out)
	if got := strings.TrimSpace(out.String()); got != "{}" {
		t.Errorf("gemini: stdout = %q; want {}", got)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the daemon got %d requests from a probe's hooks; want none", n)
	}

	// The same hook without the mark is the user's session, and is sent.
	t.Setenv(probe.Env, "")
	if out := runShim(t, hookBody(t, "SessionEnd"), 5*time.Second); out != "" {
		t.Errorf("SessionEnd printed %q", out)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("an unmarked hook made %d requests; want 1", n)
	}
}
