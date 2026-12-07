package hookd

import (
	"context"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// The shim reports its parent as the session's process (X-Caprock-Ppid), and
// on macOS and Linux that is Claude Code: it runs a hook through `sh -c`,
// which execs the one command it was given. On Windows it is not. Claude Code
// runs every hook through Git Bash, which cannot exec — Git's bin\bash.exe
// starts usr\bin\bash.exe, which starts the shim and waits — so the parent the
// shim reports is a bash that is gone a moment after the hook. The session was
// recorded with that pid, the sweep found it dead and ended a session still
// running, and the MCP server, which finds its session by its own parent
// (Claude Code), matched nothing: whoami answered matched_by "none" and
// tell_session could not name its sender (#1299).
//
// AgentPID climbs from the reported pid past the shells between a hook and
// the agent that ran it. Only a shell is climbed past, so on macOS and Linux,
// where the parent is the agent already, the answer is the pid it was given.

// maxShellHops bounds the climb: Git Bash is two shells deep, and a hook a
// user wrapped in another shell one more.
const maxShellHops = 4

// procInfo is what the climb reads of one process.
type procInfo struct {
	name  string
	ppid  int
	start int64 // creation time, unix ms; 0 when unknown
}

// hookShells are the shells Claude Code runs a hook through, by base name
// without ".exe", lower-cased.
var hookShells = map[string]bool{
	"sh": true, "bash": true, "dash": true, "zsh": true, "ash": true, "ksh": true,
	"cmd": true, "powershell": true, "pwsh": true,
}

// isShell reports whether a process name is one of hookShells.
func isShell(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if i := strings.LastIndexAny(n, `/\`); i >= 0 {
		n = n[i+1:]
	}
	n = strings.TrimSuffix(n, ".exe")
	return hookShells[n]
}

// AgentPID is the agent process behind the pid a hook reported: pid itself
// unless it is a shell, else the first parent above the shells. Any process
// it cannot read ends the climb at the last one it could; it never answers
// less than it was given.
func AgentPID(pid int) int {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	return agentPID(pid, func(p int) (procInfo, bool) { return readProc(ctx, p) })
}

// agentPID is AgentPID over a process reader, for tests.
func agentPID(pid int, look func(int) (procInfo, bool)) int {
	if pid <= 1 {
		return pid
	}
	cur, ok := look(pid)
	if !ok {
		return pid
	}
	at := pid
	for hops := 0; hops < maxShellHops && isShell(cur.name); hops++ {
		if cur.ppid <= 1 || cur.ppid == at {
			break
		}
		parent, ok := look(cur.ppid)
		// Windows never clears a parent pid and reuses pids: a "parent" that
		// started after its child is a stranger that drew the number later.
		if !ok || (parent.start > 0 && cur.start > 0 && parent.start > cur.start) {
			break
		}
		at, cur = cur.ppid, parent
	}
	return at
}

// readProc reads one process's name, parent and start; false when it is gone
// or unreadable.
func readProc(ctx context.Context, pid int) (procInfo, bool) {
	p := &process.Process{Pid: int32(pid)}
	name, err := p.NameWithContext(ctx)
	if err != nil {
		return procInfo{}, false
	}
	info := procInfo{name: name}
	if pp, err := p.PpidWithContext(ctx); err == nil {
		info.ppid = int(pp)
	}
	if ms, err := p.CreateTimeWithContext(ctx); err == nil {
		info.start = ms
	}
	return info, true
}
