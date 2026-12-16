package daemon

import (
	"context"
	"os"
	"time"

	"github.com/dspv/caprock/internal/agentcat"
	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/internal/probe"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
	"github.com/dspv/caprock/internal/userenv"
)

// Codex as Claude's helper in a project (issue #1351; agents/codexhelper.go
// says why it is Caprock's own MCP server at local scope).

// codexHelper is whether Codex can be a helper on this computer, with the
// setup checklist's commands for what it lacks. The switch's own state (on)
// comes from the session's `claude mcp list` (api).
func (d *Daemon) codexHelper(ctx context.Context) agents.CodexHelper {
	env := agentcat.DefaultEnv(userenv.Cached())
	if !d.mgr.AgentAvailable(agents.AgentCodex) {
		h := agents.CodexHelper{Codex: agents.CodexNotInstalled}
		for _, e := range agentcat.Builtins(env, d.mgr.AgentAvailable) {
			if e.ID == agents.AgentCodex && e.Setup != nil {
				h.Install = e.Setup.Command
			}
		}
		return h
	}
	if codexSignedIn(ctx, env, agents.FindBinary(agents.AgentCodex), nil) {
		return agents.CodexHelper{Codex: agents.CodexReady}
	}
	return agents.CodexHelper{Codex: agents.CodexSignedOut, SignIn: subs.LoginCommandHere(agents.AgentCodex, "")}
}

// codexSignedIn reports whether the user's own Codex is signed in: its
// auth.json or a credential the login shell exports, read without running
// anything (subs.Status). Codex can keep the sign-in in the OS keyring
// instead, which no file shows, so with neither `codex login status` is
// asked, which exits 0 when signed in (learn.chatgpt.com/docs/auth: "Run
// `codex login status` to see the active authentication method"). run nil
// runs the real one; tests set it.
func codexSignedIn(ctx context.Context, env agentcat.Env, bin string, run func(ctx context.Context, bin string, env []string) error) bool {
	getenv := func(k string) string { return envVar(env.Vars, k) }
	if subs.Status(subs.DefaultPaths(agents.AgentCodex, env.Home, getenv)).SignedIn {
		return true
	}
	if len(subs.CredentialEnvSet(agents.AgentCodex, env.Vars)) > 0 {
		return true
	}
	if bin == "" {
		return false
	}
	if run == nil {
		run = codexLoginStatus
	}
	return run(ctx, bin, env.Vars) == nil
}

func codexLoginStatus(ctx context.Context, bin string, env []string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := hidewin.CommandContext(ctx, bin, "login", "status")
	cmd.Env = probe.Mark(env) // not a session of the user's (internal/probe)
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

// setCodexHelper turns the helper on or off for a Claude Code session's
// project, on its sign-in, with this caprock's path in the registration.
func (d *Daemon) setCodexHelper(ctx context.Context, sess store.Session, on bool) error {
	dir, err := d.sessionConfigDir(sess)
	if err != nil {
		return err
	}
	exe := ""
	if on {
		if exe, err = d.mcpRegistrar().Executable(); err != nil {
			return err
		}
	}
	return d.mgr.SetCodexHelper(ctx, sess.Cwd, dir, exe, on)
}
