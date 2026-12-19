package daemon

import (
	"context"

	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/store"
)

// observeExec is the Codex importers' OnExec: it remembers the run as one a
// script started (scriptRun) and hands it to the linker (ADR-121).
func (d *Daemon) observeExec(ctx context.Context, run codex.ExecRun) {
	if run.SessionID != "" {
		d.execRuns.Store(run.SessionID, struct{}{})
	}
	if d.execLink != nil {
		d.execLink.Observe(ctx, run)
	}
}

// scriptRun reports whether a live session was started by a script or another
// program rather than by a person: a `codex exec` run, or a Claude Code
// print-mode or SDK run (`claude -p`, entrypoint "sdk-*"; isHeadless). These
// answer one request and exit, so the sidebar folds a project's into one row
// while they run and drops each as it ends (.ai/04-ui.md § Sidebar, *Runs a
// script started*). A session Caprock started is never one: it was started
// from a tab or a prompt the user typed. Other agents' non-interactive runs
// say nothing Caprock can read, so they are not told apart. An ended session
// is not asked: nothing lists it as running.
func (d *Daemon) scriptRun(s store.Session) bool {
	if s.Owned || s.Status == store.StatusEnded {
		return false
	}
	switch s.Agent {
	case "codex":
		_, ok := d.execRuns.Load(s.SessionID)
		return ok
	case "", "claude":
		return d.isHeadless(&s)
	}
	return false
}

// unattended reports whether nobody can answer a session's permission dialog:
// a `claude -p` run somebody other than Caprock started. Claude Code fires the
// PermissionRequest hook there too, then refuses the tool by itself and goes
// on, so a notification led the owner to a session with nothing to answer
// (2026-12-19). Narrower than scriptRun on purpose: an SDK run ("sdk-ts",
// "sdk-py") may be another app's own chat, whose user does answer.
func (d *Daemon) unattended(ctx context.Context, id string) bool {
	s, err := store.GetSession(ctx, d.store.DB(), id)
	if err != nil || s.Owned || (s.Agent != "" && s.Agent != "claude") {
		return false
	}
	return d.entrypoint(&s) == "sdk-cli"
}
