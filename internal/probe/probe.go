// Package probe marks the short agent CLI runs Caprock makes for itself —
// `claude mcp list` for the inspector's Connectors section, `claude mcp
// add/remove`, `--version`, `codex login status` — so Caprock does not record
// them as the user's sessions.
//
// Claude Code runs a SessionStart and a SessionEnd hook even for a
// subcommand such as `claude mcp list`, and the hook it runs is Caprock's
// own shim, so every probe used to arrive as an empty session that began and
// ended in the same second in the folder it was run in, every minute or so
// while an inspector was open (the empty sessions #1439 hides). A hook inherits the environment of the `claude` that
// runs it, so a probe started with Env set carries the mark down to the
// shim, which drops the event there, before anything reaches the daemon.
//
// Mark only what Caprock runs for its own bookkeeping. A session the user
// asked for — a spawned session, a headless task, the Codex helper's
// `codex exec` — is the user's work and is recorded as usual.
package probe

import (
	"os"
	"strings"
)

// Env is the variable that marks a probe. Any non-empty value marks it.
const Env = "CAPROCK_PROBE"

// Marked reports whether this process runs under a probe of Caprock's.
func Marked() bool { return os.Getenv(Env) != "" }

// Mark is env with the probe mark set. A nil env is this process's own
// environment, the one exec.Cmd would have used, so a caller that left
// cmd.Env nil keeps everything it had.
func Mark(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := Unmark(env)
	return append(out, Env+"=1")
}

// Unmark is env without the probe mark: a session the user asked for must
// never inherit it, or Caprock would not see that session at all.
func Unmark(env []string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); strings.EqualFold(k, Env) {
			continue
		}
		out = append(out, kv)
	}
	return out
}
