package hookd

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// A process table for agentPID: pid → name, parent, start.
type procTable map[int]procInfo

func (t procTable) look(pid int) (procInfo, bool) {
	p, ok := t[pid]
	return p, ok
}

// Claude Code on Windows runs a hook through Git Bash: bin\bash.exe starts
// usr\bin\bash.exe, which starts the shim. The shim's parent is that inner
// bash, gone a moment later; the session's process is claude.exe above both
// (#1299). On macOS and Linux `sh -c` execs the shim, whose parent is the
// agent already, and nothing is climbed.
func TestAgentPIDClimbsPastTheHookShells(t *testing.T) {
	table := procTable{
		100: {name: "explorer.exe", ppid: 4, start: 1},
		200: {name: "claude.exe", ppid: 100, start: 10},
		300: {name: "bash.exe", ppid: 200, start: 20}, // C:\Program Files\Git\bin\bash.exe
		301: {name: "bash.exe", ppid: 300, start: 21}, // …\Git\usr\bin\bash.exe
		400: {name: "node", ppid: 1, start: 5},        // an npm-installed claude
		401: {name: "sh", ppid: 400, start: 6},
		500: {name: "zsh", ppid: 1, start: 1}, // a terminal's shell
		501: {name: "claude", ppid: 500, start: 2},
		600: {name: "cmd.exe", ppid: 700, start: 50},  // its parent pid was reused…
		700: {name: "claude.exe", ppid: 1, start: 90}, // …by a process started later
		800: {name: "pwsh.exe", ppid: 999, start: 3},  // a parent that cannot be read
		900: {name: "bash", ppid: 901, start: 9},
		901: {name: "bash", ppid: 902, start: 8},
		902: {name: "bash", ppid: 903, start: 7},
		903: {name: "bash", ppid: 904, start: 6},
		904: {name: "bash", ppid: 905, start: 5},
		905: {name: "claude", ppid: 1, start: 4},
	}
	cases := []struct {
		name      string
		pid, want int
	}{
		{"Git Bash on Windows", 301, 200},
		{"one shell", 300, 200},
		{"the agent itself", 200, 200},
		{"a shell under node", 401, 400},
		{"exec'd on macOS and Linux", 501, 501},
		{"a parent younger than its child is a stranger", 600, 600},
		{"an unreadable parent stops the climb", 800, 800},
		{"an unknown pid stays as reported", 4242, 4242},
		{"the climb is bounded", 900, 904},
		{"no pid", 0, 0},
	}
	for _, c := range cases {
		if got := agentPID(c.pid, table.look); got != c.want {
			t.Errorf("%s: agentPID(%d) = %d, want %d", c.name, c.pid, got, c.want)
		}
	}
}

func TestIsShell(t *testing.T) {
	for _, n := range []string{"bash", "bash.exe", "BASH.EXE", `C:\Program Files\Git\usr\bin\bash.exe`, "/bin/sh", "cmd.exe", "pwsh", "powershell.exe", "zsh"} {
		if !isShell(n) {
			t.Errorf("%q is a shell", n)
		}
	}
	for _, n := range []string{"claude", "claude.exe", "node", "2.1.334", "caprock.exe", "bashful", ""} {
		if isShell(n) {
			t.Errorf("%q is not a shell", n)
		}
	}
}

// The real reader on this OS: the test binary is no shell, so it is its own
// agent, and a pid that names nothing stays as given.
func TestAgentPIDOfARealProcess(t *testing.T) {
	if got := AgentPID(os.Getpid()); got != os.Getpid() {
		t.Fatalf("AgentPID(self) = %d, want %d", got, os.Getpid())
	}
}

// The pid the session is recorded with is the agent's, not the shell's the
// shim reported.
func TestHandlerRecordsTheAgentPID(t *testing.T) {
	h, st := newHandler(t)
	h.AgentPID = func(pid int) int {
		if pid == 301 {
			return 200
		}
		return pid
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/hook", bytes.NewReader(fixture(t, "session_start.json")))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-Caprock-Ppid", strconv.Itoa(301))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	s, err := store.GetSession(context.Background(), st.DB(), "sess-abc")
	if err != nil || s.PID != 200 {
		t.Fatalf("session pid = %d (%v), want 200", s.PID, err)
	}
}
