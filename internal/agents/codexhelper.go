package agents

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/internal/probe"
	"github.com/dspv/caprock/internal/userenv"
)

// Codex as Claude's helper in a project (issue #1351). The switch registers
// Caprock's own small MCP server, `caprock mcp codex`, with Claude Code for
// one project at local scope: `claude mcp add -s local codex -- <caprock>
// mcp codex`, run in the session's folder on its sign-in. Its one tool runs
// `codex exec` there on the user's own Codex sign-in.
//
// Why not Codex's own MCP server: `codex mcp-server` was removed from the
// Codex CLI (learn.chatgpt.com/docs/mcp-server, read 2026-12-10: "The `codex
// mcp-server` command and the standalone `codex-mcp-server` binary have been
// removed"). Why local scope: it is kept in Claude Code's own config under
// that project's path, not in a file in the repository (.mcp.json is project
// scope, committed, and asks for approval in each interactive session),
// and it wins over a server of the same name at project or user scope
// (code.claude.com/docs/en/mcp, read 2026-12-10). It takes effect in a new
// Claude Code session.

// CodexHelperServer is the name the helper is registered under; a server of
// this name starting `<caprock> mcp codex` in `claude mcp list` is the switch
// on.
const CodexHelperServer = "codex"

// Codex's readiness for the helper on this computer.
const (
	CodexReady        = "ready"
	CodexNotInstalled = "not_installed"
	CodexSignedOut    = "signed_out"
)

// CodexHelper is the switch's state for one session's project.
type CodexHelper struct {
	// On: Caprock's own helper is in the session's `claude mcp list`
	// (MCPList.WithoutCodexHelper).
	On bool `json:"on"`
	// Codex is CodexReady, CodexNotInstalled or CodexSignedOut.
	Codex string `json:"codex"`
	// Install and SignIn are this computer's setup checklist commands for
	// Codex, for the row's Install or Sign in.
	Install string `json:"install,omitempty"`
	SignIn  string `json:"sign_in,omitempty"`
}

// CodexHelperTimeout bounds one `claude mcp add` or `remove`.
var CodexHelperTimeout = 30 * time.Second

// CodexHelperAddArgs is the argv after `claude` that registers exe's helper.
func CodexHelperAddArgs(exe string) []string {
	return []string{"mcp", "add", "-s", "local", CodexHelperServer, "--", exe, "mcp", "codex"}
}

// CodexHelperRemoveArgs is the argv after `claude` that removes it.
func CodexHelperRemoveArgs() []string {
	return []string{"mcp", "remove", "-s", "local", CodexHelperServer}
}

// SetCodexHelper turns the helper on or off for Claude Code in cwd on the
// sign-in in configDir ("" is the user's own), with Claude Code's own CLI
// run there, so it writes its config the way it always does. On removes a
// local-scope codex first (a stale path), then adds exe's; off removes the
// local-scope one. The kept `claude mcp list` for that folder and sign-in is
// forgotten, so the next read is fresh.
func (m *Manager) SetCodexHelper(ctx context.Context, cwd, configDir, exe string, on bool) error {
	bin := m.ClaudeBinary()
	if bin == "" {
		return ErrNoClaude
	}
	env := childEnv(userenv.Environ(m.log))
	if configDir != "" {
		env = onSubscription(env, AgentClaude, configDir)
	}
	// Caprock's own probe, not a session of the user's (internal/probe).
	env = probe.Mark(withEnv(env, []string{"NO_COLOR=1", "FORCE_COLOR=0"}))
	defer m.mcpLists.forget(cwd, configDir)
	if on {
		// Nothing there to remove is the usual answer, and not an error.
		_ = runClaudeIn(ctx, bin, cwd, env, CodexHelperRemoveArgs())
		return runClaudeIn(ctx, bin, cwd, env, CodexHelperAddArgs(exe))
	}
	return runClaudeIn(ctx, bin, cwd, env, CodexHelperRemoveArgs())
}

// runClaudeIn runs claude with args in dir and returns what it printed on a
// failure.
func runClaudeIn(ctx context.Context, bin, dir string, env, args []string) error {
	ctx, cancel := context.WithTimeout(ctx, CodexHelperTimeout)
	defer cancel()
	cmd := hidewin.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.WaitDelay = 2 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("claude %s did not finish in %s", strings.Join(args[:2], " "), CodexHelperTimeout)
		}
		if msg := clipOutput(out.String()); msg != "" {
			return fmt.Errorf("claude %s: %s", strings.Join(args[:2], " "), msg)
		}
		return fmt.Errorf("claude %s: %w", strings.Join(args[:2], " "), err)
	}
	return nil
}

// HasServer reports whether the list has a server named name.
func (l MCPList) HasServer(name string) bool {
	for _, s := range l.Servers {
		if s.Name == name {
			return true
		}
	}
	return false
}

// WithoutCodexHelper is the list without Caprock's own Codex helper, and
// whether it was there: the Connectors section shows the helper as its
// switch, not as a row or in the count. A server named codex that starts
// something else (the user's own) stays. The list is copied, never changed:
// it may be the kept answer.
func (l MCPList) WithoutCodexHelper() (MCPList, bool) {
	out, found := make([]MCPServer, 0, len(l.Servers)), false
	for _, s := range l.Servers {
		if s.codexHelper {
			found = true
			continue
		}
		out = append(out, s)
	}
	l.Servers = out
	return l, found
}

// isCodexHelper reports whether a `claude mcp list` line is the helper this
// file registers: named codex, starting `<caprock> mcp codex`. The binary's
// name is not checked: the desktop app's daemon runs from a copy of its own,
// and a path may hold spaces; `mcp codex` after it is Caprock's alone.
func isCodexHelper(name, target string) bool {
	return name == CodexHelperServer && strings.HasSuffix(strings.TrimSpace(target), " mcp codex")
}

// forget drops the kept answer for a folder and sign-in, unless a run is in
// flight for it (that run's answer is new enough).
func (c *mcpListCache) forget(cwd, configDir string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := cwd + "\x00" + configDir
	if e := c.m[key]; e != nil && e.done == nil {
		delete(c.m, key)
	}
}
