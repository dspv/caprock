//go:build smoke

package smoke

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/ingest"
)

// A session continued on another computer and brought back (ADR-137), over
// two real daemons and the relay: the conversation, an unpushed commit and
// the uncommitted changes arrive; the session it left ends; what it had
// spent is not counted twice.
func TestASessionMovesToAnotherComputerAndBack(t *testing.T) {
	l := linkTwoDaemons(t)
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@example.com", "-c", "user.name=T", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// One repository, a copy on each computer, listed as a project on both.
	here, there := filepath.Join(l.cHome, "app"), filepath.Join(l.tHome, "code", "app")
	write(filepath.Join(here, "a.txt"), "one\n")
	git(here, "init", "-q", "-b", "main")
	git(here, "config", "core.autocrlf", "false")
	git(here, "add", "-A")
	git(here, "commit", "-qm", "first")
	if err := os.MkdirAll(filepath.Dir(there), 0o755); err != nil {
		t.Fatal(err)
	}
	git(l.tHome, "clone", "-q", "-c", "core.autocrlf=false", here, there)
	git(there, "remote", "remove", "origin")
	git(here, "switch", "-qc", "feat/x")
	write(filepath.Join(here, "b.txt"), "unpushed\n")
	git(here, "add", "-A")
	git(here, "commit", "-qm", "unpushed")
	write(filepath.Join(here, "a.txt"), "one\nedited\n")
	write(filepath.Join(here, "new.txt"), "new\n")

	var spawned struct {
		SessionID string `json:"session_id"`
	}
	if code := callJSON(t, "POST", l.cBase+"/v1/agents", `{"cwd":`+strconv.Quote(here)+`}`, &spawned); code != 200 {
		t.Fatalf("spawn: %d\n%s", code, l.controller.log())
	}
	first := spawned.SessionID
	ask := func(from, session, to string) string {
		b, _ := json.Marshal(map[string]string{"session": session, "from": from, "to": to})
		return string(b)
	}
	type check struct {
		Refusal  string `json:"refusal"`
		State    string `json:"state"`
		Unpushed int    `json:"unpushed"`
		Changed  int    `json:"changed"`
		New      int    `json:"new"`
		Repo     string `json:"repo"`
		Branch   string `json:"branch"`
	}
	var c check
	callJSON(t, "POST", l.cBase+"/v1/moves/check", ask("", first, l.st.ID), &c)
	if !strings.Contains(c.Refusal, "nothing has been said") {
		t.Fatalf("an empty session: %+v", c)
	}
	transcript := func(home, cwd, id string) string {
		return filepath.Join(home, ".claude", "projects", ingest.ProjectDirName(cwd), id+".jsonl")
	}
	say := func(path, cwd, id, msg, text string) {
		t.Helper()
		now := time.Now().UTC()
		q, _ := json.Marshal(map[string]any{"type": "user", "uuid": msg + "-q", "sessionId": id, "cwd": cwd, "timestamp": now.Add(-time.Second), "message": map[string]any{"role": "user", "content": text}})
		a, _ := json.Marshal(map[string]any{"type": "assistant", "uuid": msg + "-a", "parentUuid": msg + "-q", "sessionId": id, "cwd": cwd, "timestamp": now,
			"message": map[string]any{"id": msg, "role": "assistant", "model": "claude-opus-5-6", "stop_reason": "end_turn", "content": []any{map[string]any{"type": "text", "text": "reply to " + text}},
				"usage": map[string]any{"input_tokens": 1000, "output_tokens": 500}}})
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(append(append(q, '\n'), append(a, '\n')...))
		_ = f.Close()
	}
	type session struct {
		Status  string `json:"status"`
		Cwd     string `json:"cwd"`
		MovedTo *struct {
			Machine   string `json:"machine"`
			SessionID string `json:"session_id"`
			Name      string `json:"name"`
		} `json:"moved_to"`
		Stats struct {
			Turns     int64 `json:"turns"`
			TokensOut int64 `json:"tokens_out"`
		} `json:"stats"`
	}
	read := func(base, id string) (s session) {
		callJSON(t, "GET", base+"/v1/sessions/"+id, "", &s)
		return s
	}
	await := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(moveWait); !ok(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s\ncontroller:\n%s\ntarget:\n%s", what, l.controller.log(), l.target.log())
			}
		}
	}
	say(transcript(l.cHome, here, first), here, first, "msg_first", "hello")
	defer func() {
		if t.Failed() {
			res, err := http.Get(l.cBase + "/v1/sessions/" + first)
			if err == nil {
				b, _ := io.ReadAll(res.Body)
				_ = res.Body.Close()
				t.Logf("the first session: %s", b)
			}
		}
	}()
	await("the first turn was not counted here", func() bool { return read(l.cBase, first).Stats.TokensOut == 500 })

	// Its turn is still open: it waits. Claude Code's Stop closes it.
	stop := func(base, data, path, cwd, id string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"session_id": id, "transcript_path": path, "cwd": cwd, "hook_event_name": "Stop"})
		postHook(t, base, data, string(b))
	}
	c = check{}
	if callJSON(t, "POST", l.cBase+"/v1/moves/check", ask("", first, l.st.ID), &c); c.State != "wait" {
		t.Fatalf("in the middle of a turn: %+v", c)
	}
	stop(l.cBase, l.cData, transcript(l.cHome, here, first), here, first)

	// Not a project there yet: said, with nothing sent.
	c = check{}
	callJSON(t, "POST", l.cBase+"/v1/moves/check", ask("", first, l.st.ID), &c)
	if c.State != "missing" || c.Unpushed != 2 || c.Changed != 1 || c.New != 1 || c.Branch != "feat/x" {
		t.Fatalf("before it is a project there: %+v", c)
	}
	for base, dir := range map[string]string{l.tBase: there, l.cBase: here} {
		if code := callJSON(t, "POST", base+"/v1/projects", `{"path":`+strconv.Quote(dir)+`}`, nil); code != 200 {
			t.Fatalf("add %s: %d", dir, code)
		}
	}
	c = check{}
	if callJSON(t, "POST", l.cBase+"/v1/moves/check", ask("", first, l.st.ID), &c); c.Refusal != "" || c.State != "" || c.Repo == "" {
		t.Fatalf("check: %+v\n%s", c, l.target.log())
	}

	type moved struct {
		SessionID     string `json:"session_id"`
		Cwd           string `json:"cwd"`
		Branch        string `json:"branch"`
		Renamed       string `json:"renamed"`
		Machine       string `json:"machine"`
		Stopped       bool   `json:"stopped"`
		LeftRunning   bool   `json:"left_running"`
		UsedMeanwhile bool   `json:"used_meanwhile"`
	}
	run := func(body string) moved {
		t.Helper()
		res, err := http.Post(l.cBase+"/v1/moves", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		var all bytes.Buffer
		_, _ = all.ReadFrom(res.Body)
		lines := strings.Split(strings.TrimSpace(all.String()), "\n")
		var last struct {
			Moved *moved `json:"moved"`
		}
		_ = json.Unmarshal([]byte(lines[len(lines)-1]), &last)
		if last.Moved == nil {
			t.Fatalf("not moved: %s\ncontroller:\n%s\ntarget:\n%s", all.String(), l.controller.log(), l.target.log())
		}
		return *last.Moved
	}

	// There.
	m := run(ask("", first, l.st.ID))
	if m.Branch != "feat/x" || m.Renamed != "" || !m.Stopped || m.Machine != l.st.ID {
		t.Fatalf("moved: %+v", m)
	}
	if got := git(m.Cwd, "status", "--porcelain"); got != "M a.txt\n?? new.txt" {
		t.Errorf("uncommitted there: %q", got)
	}
	if git(m.Cwd, "rev-parse", "HEAD") != git(here, "rev-parse", "HEAD") {
		t.Error("the unpushed commit did not arrive")
	}
	if got := git(there, "status", "--porcelain"); got != "" {
		t.Errorf("the checkout that was there changed: %q", got)
	}
	b, err := os.ReadFile(transcript(l.tHome, m.Cwd, m.SessionID))
	if err != nil || !strings.Contains(string(b), "reply to hello") || strings.Contains(string(b), first) {
		t.Fatalf("the conversation there: %v\n%s", err, b)
	}
	await("the session here did not end", func() bool {
		s := read(l.cBase, first)
		return s.Status == "ended" && s.MovedTo != nil && s.MovedTo.SessionID == m.SessionID && s.MovedTo.Machine == l.st.ID
	})
	// The agent is told, once, what did not come with it.
	start, _ := json.Marshal(map[string]string{"session_id": m.SessionID, "cwd": m.Cwd, "hook_event_name": "SessionStart", "source": "resume"})
	if got := postHook(t, l.tBase, l.tData, string(start)); !strings.Contains(got, "moved this conversation here") || !strings.Contains(got, "feat/x") {
		t.Errorf("what the agent was told: %q", got)
	}
	if got := postHook(t, l.tBase, l.tData, string(start)); strings.Contains(got, "moved this conversation here") {
		t.Errorf("told twice: %q", got)
	}
	term := proxyTerm(t, l.proxy, l.cBase, m.SessionID)
	term.send(t, "argv\r")
	term.waitFor(t, "--resume")
	await("the conversation was not read there", func() bool { return read(l.tBase, m.SessionID).Stats.Turns > 0 })
	if s := read(l.tBase, m.SessionID); s.Stats.TokensOut != 0 {
		t.Errorf("what was spent here was counted there too: %+v", s.Stats)
	}

	// It works there, then comes back: the same steps, asked from here.
	say(transcript(l.tHome, m.Cwd, m.SessionID), m.Cwd, m.SessionID, "msg_second", "more")
	await("the second turn was not counted there", func() bool { return read(l.tBase, m.SessionID).Stats.TokensOut == 500 })
	stop(l.tBase, l.tData, transcript(l.tHome, m.Cwd, m.SessionID), m.Cwd, m.SessionID)
	write(filepath.Join(m.Cwd, "there.txt"), "made there\n")
	back := run(ask(l.st.ID, m.SessionID, ""))
	if back.Machine != "" || !back.Stopped {
		t.Fatalf("back: %+v", back)
	}
	// feat/x is still checked out here, so it has a branch of its own.
	if back.Renamed != "in use" || back.Branch != "caprock/moved-feat-x" {
		t.Errorf("the branch it came back on: %+v", back)
	}
	if got, err := os.ReadFile(filepath.Join(back.Cwd, "there.txt")); err != nil || strings.TrimSpace(string(got)) != "made there" {
		t.Errorf("what was made there: %q %v", got, err)
	}
	await("the conversation was not read back here", func() bool { return read(l.cBase, back.SessionID).Stats.Turns > 0 })
	if s := read(l.cBase, back.SessionID); s.Stats.TokensOut != 0 {
		t.Errorf("counted twice after coming back: %+v", s.Stats)
	}
	if s := read(l.cBase, first); s.Stats.TokensOut != 500 {
		t.Errorf("the original's own count changed: %+v", s.Stats)
	}
	for _, d := range []string{l.cData, l.tData} {
		if left, _ := filepath.Glob(filepath.Join(d, "moves", "*")); len(left) != 0 {
			t.Errorf("left behind: %v", left)
		}
	}
	post(t, l.cBase+"/v1/agents/"+back.SessionID+"/signal", `{"action":"kill"}`)
	l.relay.stop()
	l.controller.stop(t, true)
	l.target.stop(t, true)
}

// moveWait bounds one thing the test waits for; a loaded CI machine takes long.
const moveWait = 12 * time.Second
