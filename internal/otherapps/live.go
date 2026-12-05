package otherapps

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/procstat"
)

// Whether a session another tool started is still running there is read from
// the process table, not guessed from how long it has been quiet: ten quiet
// minutes often mean the person walked away with the session still open in a
// terminal, and continuing it then would put two processes on one thread.
//
// The check only reads (procstat; rule 7). For Codex, OpenCode, Cursor and
// Hermes, whose sessions Caprock reads from their files and whose processes it
// did not start, it looks for a live process of that agent:
//
//   - whose command line carries the session's id (`codex resume <id>`,
//     `opencode --session <id>`): Running;
//   - whose working folder is the session's folder: Running too, since a
//     process there may hold this very session and nothing tells which;
//   - that hosts many sessions and names none (`codex app-server`, which the
//     Codex app, the IDE extensions and T3 Code drive; `opencode serve`):
//     CannotTell, since any session might be open in it;
//   - of the agent, owned by this user, whose command line or folder cannot
//     be read: CannotTell.
//
// No table at all (the platform or a permission withholds it) is NoTable.
// Callers never read NoTable or CannotTell as "not running".

// LiveState is what the process table says about one session.
type LiveState int

const (
	// NotRunning: the table was read and no process of the agent is on it.
	NotRunning LiveState = iota
	// Running: a process of the agent carries its id or runs in its folder.
	Running
	// CannotTell: a process of the agent could hold it, and nothing says
	// whether it does.
	CannotTell
	// NoTable: the process table is not available here.
	NoTable
)

// Live is the check's answer, with what decided it.
type Live struct {
	State LiveState
	// ByID is whether the session's id is on the process's command line (as
	// opposed to its folder only).
	ByID bool
	// Host names a process that serves many sessions ("codex app-server").
	Host string
}

// Process is one live process as the check needs it.
type Process struct {
	PID   int32
	Agent string // "codex", "opencode", "cursor", "hermes"
	Argv  []string
	// Cwd is its working folder; "" when it could not be read.
	Cwd string
	// Unread is whether its command line could not be read.
	Unread bool
}

// Procs is the agents' processes at one moment. A nil *Procs is a table that
// could not be read.
type Procs struct {
	list []Process
}

// NewProcs builds a table from known processes (tests, and ReadProcs).
func NewProcs(list []Process) *Procs { return &Procs{list: list} }

// agentBins is each agent's program name, as the process table and argv
// show it.
var agentBins = map[string]string{
	"codex":        "codex",
	"opencode":     "opencode",
	"cursor-agent": "cursor",
	"hermes":       "hermes",
}

// hostArgs are the subcommands that make an agent's process serve many
// sessions without naming one on its command line.
var hostArgs = map[string][]string{
	"codex":    {"app-server", "mcp-server"},
	"opencode": {"serve", "web", "acp"},
}

// ChecksProcess is whether an agent's sessions are judged by this check
// (the agents whose processes Caprock cannot otherwise see).
func ChecksProcess(agent string) bool {
	switch agent {
	case "codex", "opencode", "cursor", "hermes":
		return true
	}
	return false
}

// Check is what the table says about the session ids (Caprock's and the
// agent's own) of agent, run in cwd.
func (p *Procs) Check(agent, cwd string, ids ...string) Live {
	if p == nil {
		return Live{State: NoTable}
	}
	out := Live{State: NotRunning}
	for _, pr := range p.list {
		if pr.Agent != agent {
			continue
		}
		for _, id := range ids {
			if hasID(pr.Argv, id) {
				return Live{State: Running, ByID: true}
			}
		}
		if cwd != "" && pr.Cwd != "" && samePath(pr.Cwd, cwd) {
			out = Live{State: Running}
			continue
		}
		if out.State == Running {
			continue
		}
		if h := hostOf(agent, pr.Argv); h != "" {
			out = Live{State: CannotTell, Host: h}
			continue
		}
		if pr.Unread || pr.Cwd == "" {
			if out.State != CannotTell {
				out = Live{State: CannotTell}
			}
		}
	}
	return out
}

func hasID(argv []string, id string) bool {
	if len(id) < 8 {
		return false
	}
	for _, a := range argv {
		if strings.Contains(a, id) {
			return true
		}
	}
	return false
}

func hostOf(agent string, argv []string) string {
	for _, a := range argv {
		for _, h := range hostArgs[agent] {
			if a == h {
				return agent + " " + h
			}
		}
	}
	return ""
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb || (runtime.GOOS == "windows" && strings.EqualFold(ca, cb)) {
		return true
	}
	ra, ea := filepath.EvalSymlinks(ca)
	rb, eb := filepath.EvalSymlinks(cb)
	return ea == nil && eb == nil && ra == rb
}

// agentOf is which agent a process runs, from its short name and command
// line: the program itself, or the script an interpreter runs (`node
// …/bin/codex.js`, `python3 …/hermes`).
func agentOf(name string, argv []string) string {
	if a := agentBins[progName(name)]; a != "" {
		return a
	}
	for i, arg := range argv {
		if i > 2 {
			break
		}
		if a := agentBins[progName(arg)]; a != "" {
			return a
		}
	}
	return ""
}

func progName(p string) string {
	b := strings.ToLower(filepath.Base(strings.ReplaceAll(p, `\`, "/")))
	for _, ext := range []string{".exe", ".js", ".mjs", ".cjs", ".py"} {
		b = strings.TrimSuffix(b, ext)
	}
	return b
}

// ReadProcs reads the agents' processes from the machine's table: only this
// user's, and only command lines and folders, never their environment.
func ReadProcs(ctx context.Context) (*Procs, error) {
	t, err := procstat.Read(ctx)
	if err != nil {
		return nil, err
	}
	uid := int64(os.Getuid()) // -1 on Windows, where the table says -1 too
	var list []Process
	for pid, pr := range t.Procs {
		if pr.UID >= 0 && uid >= 0 && pr.UID != uid {
			continue
		}
		byName := agentBins[progName(pr.Name)]
		if byName == "" && !procstat.IsInterpreter(pr.Name) {
			continue
		}
		argv := procstat.Cmdline(ctx, pid)
		agent := agentOf(pr.Name, argv)
		if agent == "" {
			continue
		}
		list = append(list, Process{PID: pid, Agent: agent, Argv: argv, Cwd: procstat.Cwd(ctx, pid), Unread: len(argv) == 0})
	}
	return &Procs{list: list}, nil
}

// ProcsCache reads the table at most once a few seconds: one answer serves
// every row of a card, and every resume check made while it is fresh.
type ProcsCache struct {
	mu   sync.Mutex
	at   time.Time
	p    *Procs
	err  error
	read func(context.Context) (*Procs, error)
	ttl  time.Duration
}

// NewProcsCache caches ReadProcs for ttl.
func NewProcsCache(ttl time.Duration) *ProcsCache {
	return &ProcsCache{read: ReadProcs, ttl: ttl}
}

// Get is the table, nil when it cannot be read.
func (c *ProcsCache) Get(ctx context.Context) *Procs {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at.IsZero() || time.Since(c.at) > c.ttl {
		c.p, c.err = c.read(ctx)
		c.at = time.Now()
	}
	if c.err != nil {
		return nil
	}
	return c.p
}
