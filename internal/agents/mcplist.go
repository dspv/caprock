package agents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/internal/probe"
	"github.com/dspv/caprock/internal/userenv"
)

// A session's MCP servers and claude.ai connectors, as `claude mcp list`
// reports them on the machine the session runs on (#1345). Claude Code has no
// JSON form of the list (code.claude.com/docs/en/cli-reference and
// /docs/en/mcp, read 2026-12-10), so its text is parsed, defensively: a line
// this does not understand is a server of unknown kind and state, never an
// error. The command health-checks every server, which takes seconds, so an
// answer is kept per (folder, configuration directory) for MCPListTTL and
// concurrent asks share one run.

// MCP server kinds.
const (
	MCPKindConnector = "connector" // a claude.ai connector, named "claude.ai <Name>"
	MCPKindHTTP      = "http"
	MCPKindSSE       = "sse"
	MCPKindWS        = "ws"
	MCPKindStdio     = "stdio"
	MCPKindUnknown   = "unknown"
)

// MCP server states.
const (
	MCPConnected = "connected"
	MCPFailed    = "failed"
	MCPNeedsAuth = "needs-auth"
	MCPPending   = "pending"  // waiting for approval, not checked, still connecting
	MCPDisabled  = "disabled" // off for this project, rejected, blocked by policy
	MCPUnknown   = "unknown"
)

// MCPServer is one line of `claude mcp list`. The command or URL the line
// names is not kept: either can carry a token.
type MCPServer struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
	// codexHelper: this is Caprock's own Codex helper (`codex: <caprock>
	// mcp codex`, codexhelper.go), which the Connectors section shows as
	// its switch rather than as a row.
	codexHelper bool
}

// MCPList is what a session's folder and sign-in see.
type MCPList struct {
	Servers   []MCPServer `json:"servers"`
	CheckedAt int64       `json:"checked_at"` // unix ms of the run this came from
	Cached    bool        `json:"cached"`     // kept from an earlier run, not run for this ask
}

// MCPListTTL is how long one run's answer is served again.
const MCPListTTL = 60 * time.Second

// MCPListTimeout bounds one run of `claude mcp list`.
var MCPListTimeout = 20 * time.Second

// ErrNoClaude is a machine without Claude Code to ask.
var ErrNoClaude = errors.New("this computer has no Claude Code installed")

// mcpRunner runs `claude mcp list` with bin in dir under env.
type mcpRunner func(ctx context.Context, bin, dir string, env []string) ([]byte, error)

type mcpListEntry struct {
	list MCPList
	at   time.Time
	done chan struct{} // closed when the run in flight ends; nil when none is
	err  error
	// asked counts the askers that waited on this entry's run; tests read it.
	asked int
}

// mcpListCache keeps answers per folder and configuration directory.
type mcpListCache struct {
	mu  sync.Mutex
	m   map[string]*mcpListEntry
	run mcpRunner // nil runs the real command; tests set it
	now func() time.Time
}

// MCPList is the MCP servers and connectors a Claude Code session in cwd sees
// on the sign-in in configDir ("" is the user's own), as `claude mcp list`
// reports them here. refresh runs it again unless a run is already in flight.
func (m *Manager) MCPList(ctx context.Context, cwd, configDir string, refresh bool) (MCPList, error) {
	bin := m.ClaudeBinary()
	if bin == "" {
		return MCPList{}, ErrNoClaude
	}
	env := childEnv(userenv.Environ(m.log))
	if configDir != "" {
		env = onSubscription(env, AgentClaude, configDir)
	}
	// Plain text: no colour codes to strip, no spinner. Marked as Caprock's
	// own probe: Claude Code runs the SessionStart and SessionEnd hooks even
	// for `claude mcp list`, and without the mark each run was recorded as an
	// empty session in this folder (internal/probe).
	env = probe.Mark(withEnv(env, []string{"NO_COLOR=1", "FORCE_COLOR=0"}))
	return m.mcpLists.get(ctx, bin, cwd, configDir, env, refresh)
}

func (c *mcpListCache) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *mcpListCache) get(ctx context.Context, bin, cwd, configDir string, env []string, refresh bool) (MCPList, error) {
	key := cwd + "\x00" + configDir
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]*mcpListEntry{}
	}
	e := c.m[key]
	switch {
	case e != nil && e.done != nil:
		// A run is in flight: wait for it, whatever refresh says.
	case e != nil && e.err == nil && !refresh && c.clock().Sub(e.at) < MCPListTTL:
		l := e.list
		c.mu.Unlock()
		l.Cached = true
		return l, nil
	default:
		e = &mcpListEntry{done: make(chan struct{})}
		c.m[key] = e
		run := c.run
		if run == nil {
			run = runMCPList
		}
		// Not tied to the first asker: the others wait on the same run.
		go func(done chan struct{}) {
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), MCPListTimeout)
			out, err := run(rctx, bin, cwd, env)
			timedOut := errors.Is(rctx.Err(), context.DeadlineExceeded)
			cancel()
			var list MCPList
			if timedOut {
				err = fmt.Errorf("claude mcp list did not finish in %s", MCPListTimeout)
			}
			if err == nil || len(out) > 0 {
				list = MCPList{Servers: ParseMCPList(string(out))}
				if len(list.Servers) > 0 || noServers(string(out)) {
					err = nil
				} else if err != nil {
					err = fmt.Errorf("claude mcp list: %w: %s", err, clipOutput(string(out)))
				}
			}
			c.mu.Lock()
			e.list, e.err, e.at, e.done = list, err, c.clock(), nil
			e.list.CheckedAt = e.at.UnixMilli()
			c.mu.Unlock()
			close(done)
		}(e.done)
	}
	done := e.done
	e.asked++
	c.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
		return MCPList{}, ctx.Err()
	}
	c.mu.Lock()
	l, err := e.list, e.err
	c.mu.Unlock()
	return l, err
}

// runMCPList runs the real command. WaitDelay: a stdio server the health
// check started can hold the output pipe after claude itself is gone.
func runMCPList(ctx context.Context, bin, dir string, env []string) ([]byte, error) {
	cmd := hidewin.CommandContext(ctx, bin, "mcp", "list")
	cmd.Dir, cmd.Env = dir, env
	cmd.WaitDelay = 2 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.Bytes(), err
}

func clipOutput(s string) string {
	s = strings.TrimSpace(ansiRE.ReplaceAllString(s, ""))
	const most = 400
	if len(s) > most {
		s = "…" + s[len(s)-most:]
	}
	return s
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// noServers is the answer of a machine with nothing configured.
func noServers(out string) bool {
	return strings.Contains(out, "No MCP servers configured")
}

// ParseMCPList reads `claude mcp list`. Its lines are
//
//	Checking MCP server health…
//
//	notes: node notes-server.mjs - ✔ Connected
//	sentry: https://mcp.sentry.dev/mcp (HTTP) - ! Needs authentication
//	claude.ai Gmail: https://gmail.mcp.claude.com/mcp - ! Needs authentication
//	broken: npx broken-mcp - ✘ Failed to connect
//
// name, then ": ", then the command or URL (an "(HTTP)" or "(SSE)" after a
// URL), then " - " and the status with its sign. A failure carries its
// detail after the status (code.claude.com/docs/en/mcp, read 2026-12-10).
func ParseMCPList(out string) []MCPServer {
	servers := []MCPServer{}
	for _, raw := range strings.Split(ansiRE.ReplaceAllString(out, ""), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "Checking MCP server health") || noServers(line) {
			continue
		}
		servers = append(servers, parseMCPLine(line))
	}
	return servers
}

func parseMCPLine(line string) MCPServer {
	name, rest, ok := strings.Cut(line, ": ")
	if !ok || strings.TrimSpace(name) == "" {
		return MCPServer{Name: clipName(line), Kind: MCPKindUnknown, State: MCPUnknown}
	}
	name = strings.TrimSpace(name)
	target, status := splitStatus(rest)
	if status == "" {
		return MCPServer{Name: clipName(name), Kind: MCPKindUnknown, State: MCPUnknown, Detail: clipName(rest)}
	}
	s := MCPServer{Name: clipName(name), Kind: mcpKind(name, target), codexHelper: isCodexHelper(name, target)}
	s.State, s.Detail = mcpState(status)
	return s
}

// splitStatus cuts "target - status" at the first " - " that a status
// follows; a URL or command with " - " in it stays whole.
func splitStatus(rest string) (target, status string) {
	from := 0
	for {
		i := strings.Index(rest[from:], " - ")
		if i < 0 {
			return rest, ""
		}
		i += from
		if st := strings.TrimSpace(rest[i+3:]); looksLikeStatus(st) {
			return strings.TrimSpace(rest[:i]), st
		}
		from = i + 3
	}
}

// statusSigns are the signs Claude Code puts before a status.
var statusSigns = []string{"✔", "✓", "✘", "✗", "×", "!", "⏸", "⊘", "⚠", "…", "◯", "○"}

var statusWords = []string{"connected", "failed", "needs auth", "pending", "disabled", "rejected",
	"blocked", "not checked", "not configured", "connecting", "session token rejected"}

func looksLikeStatus(s string) bool {
	for _, sign := range statusSigns {
		if strings.HasPrefix(s, sign) {
			return true
		}
	}
	low := strings.ToLower(s)
	for _, w := range statusWords {
		if strings.HasPrefix(low, w) {
			return true
		}
	}
	return false
}

func mcpKind(name, target string) string {
	if strings.HasPrefix(name, "claude.ai ") {
		return MCPKindConnector
	}
	t := strings.TrimSpace(target)
	switch {
	case strings.HasSuffix(t, "(HTTP)"):
		return MCPKindHTTP
	case strings.HasSuffix(t, "(SSE)"):
		return MCPKindSSE
	case strings.HasSuffix(t, "(WS)"), strings.HasPrefix(t, "ws://"), strings.HasPrefix(t, "wss://"):
		return MCPKindWS
	case strings.HasPrefix(t, "http://"), strings.HasPrefix(t, "https://"):
		return MCPKindHTTP
	case t != "":
		return MCPKindStdio
	}
	return MCPKindUnknown
}

// mcpState maps a status to a state, with the status's words (sign dropped)
// as the detail.
func mcpState(status string) (state, detail string) {
	for _, sign := range statusSigns {
		if strings.HasPrefix(status, sign) {
			status = strings.TrimSpace(strings.TrimPrefix(status, sign))
			break
		}
	}
	detail = clipName(status)
	low := strings.ToLower(status)
	switch {
	case strings.Contains(low, "needs auth"), strings.Contains(low, "session token rejected"):
		return MCPNeedsAuth, detail
	case strings.HasPrefix(low, "connected"):
		return MCPConnected, detail
	case strings.HasPrefix(low, "failed"), strings.HasPrefix(low, "not configured"):
		return MCPFailed, detail
	case strings.HasPrefix(low, "pending"), strings.HasPrefix(low, "not checked"),
		strings.Contains(low, "connecting"):
		return MCPPending, detail
	case strings.HasPrefix(low, "disabled"), strings.HasPrefix(low, "rejected"),
		strings.HasPrefix(low, "blocked"):
		return MCPDisabled, detail
	}
	return MCPUnknown, detail
}

// clipName bounds a name or detail for the screen.
func clipName(s string) string {
	s = strings.TrimSpace(s)
	const most = 300
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + "…"
	}
	return s
}
