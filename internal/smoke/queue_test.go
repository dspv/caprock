//go:build smoke

package smoke

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// The message queue (ADR-053), end to end on the real binary with the fake
// claude: a message sent mid-turn (as the phone and the chat field send it,
// POST /v1/agents/{id}/queue) is typed in when the turn's Stop arrives, and
// one sent to a session already at its prompt is typed in at once.
func TestQueuedMessageIsTypedInWhenTheTurnEnds(t *testing.T) {
	root := t.TempDir()
	bin, home, data, proj := filepath.Join(root, "bin"), filepath.Join(root, "home"), filepath.Join(root, "data"), filepath.Join(root, "proj")
	for _, d := range []string{bin, home, data, proj} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	caprock := filepath.Join(bin, "caprock"+exe)
	goBuild(t, caprock, "./cmd/caprock")
	goBuild(t, filepath.Join(bin, "claude"+exe), "./testdata/fakeclaude")
	t.Cleanup(func() {
		killHolders(t, data)
		if runtime.GOOS == "windows" {
			time.Sleep(2 * time.Second)
		}
	})
	port := freePort(t)
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	env := daemonEnv(bin, home, data)
	d := startBinary(t, caprock, env, port, data, "queue")

	body, _ := json.Marshal(map[string]any{"cwd": proj})
	var spawned struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(post(t, base+"/v1/agents", string(body)), &spawned); err != nil || spawned.SessionID == "" {
		t.Fatalf("spawn: %v %+v", err, spawned)
	}
	id := spawned.SessionID
	hook := func(name, extra string) {
		t.Helper()
		postHook(t, base, data, `{"session_id":"`+id+`","hook_event_name":"`+name+`"`+extra+`}`)
	}
	send := func(text string) (sent bool, queued bool) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"text": text})
		var res struct {
			Sent   bool            `json:"sent"`
			Queued json.RawMessage `json:"queued"`
		}
		raw := post(t, base+"/v1/agents/"+id+"/queue", string(b))
		if err := json.Unmarshal(raw, &res); err != nil {
			t.Fatalf("send %q: %v %s", text, err, raw)
		}
		return res.Sent, len(res.Queued) > 0 && string(res.Queued) != "null"
	}

	term := attachTerm(t, base, id)
	defer term.close()
	term.waitFor(t, "fake-claude ready")
	hook("SessionStart", `,"source":"startup"`)

	// Mid-turn: held.
	hook("UserPromptSubmit", `,"prompt":"a long job"`)
	hook("PreToolUse", `,"tool_name":"Bash","tool_input":{"command":"true"},"tool_use_id":"t1"`)
	hook("PostToolUse", `,"tool_name":"Bash","tool_input":{"command":"true"},"tool_use_id":"t1","tool_response":{}`)
	if sent, queued := send("held until the turn ends"); sent || !queued {
		t.Fatalf("mid-turn: sent=%v queued=%v\ndaemon log:\n%s", sent, queued, d.log())
	}
	// The turn ends: it goes in.
	hook("Stop", "")
	term.waitFor(t, "you-said:held until the turn ends")

	// Its turn runs and ends; the session sits at its prompt.
	hook("UserPromptSubmit", `,"prompt":"held until the turn ends"`)
	hook("Stop", "")
	// At its prompt: typed in at once, never held.
	if sent, queued := send("straight in"); !sent || queued {
		t.Fatalf("at the prompt: sent=%v queued=%v\ndaemon log:\n%s", sent, queued, d.log())
	}
	term.waitFor(t, "you-said:straight in")
}
