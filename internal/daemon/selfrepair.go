package daemon

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/version"
)

// releaseVersion is a tagged release's version, with or without the v.
var releaseVersion = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+$`)

// isRelease reports whether v is a released build's version (`0.147.0`,
// `v0.147.0`), not `dev` or a `git describe` of an untagged commit.
func isRelease(v string) bool { return releaseVersion.MatchString(v) }

// repairHookPaths is the start-up self-repair of what Caprock itself wrote
// for Claude Code: the data-dir shim brought up to this binary
// (hooks.EnsureShim), then our hook and statusLine commands in
// ~/.claude/settings.json pointed at this install when they run a binary
// that is gone or is another one (hooks.RepairPaths). A user's 0.147.0 daemon
// was fed by a 0.31.2 shim and its status line ran an uninstalled Homebrew
// caprock; nothing had replaced either since August.
//
// Only a released caprock binary does this. A test binary, a renamed
// preview build, or a development build (`make dev`, a worktree's daemon:
// version `dev` or a `git describe` with a suffix) must not rewrite anyone's
// settings.json: it would point the machine's hooks at a binary that goes
// away with the worktree.
func (d *Daemon) repairHookPaths() {
	self, err := os.Executable()
	if err != nil || strings.TrimSuffix(filepath.Base(self), ".exe") != "caprock" || !isRelease(version.Version) {
		return
	}
	if err := hooks.EnsureShim(d.opt.DataDir); err != nil {
		d.log.Warn("hook shim not refreshed", "component", "hooks", "err", err)
	}
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return
	}
	statusline := hooks.ShellCommand(stablePath(self)) + " statusline"
	r, err := hooks.RepairPaths(sp, hooks.ShimCommand(d.opt.DataDir), statusline)
	if err != nil {
		d.log.Warn("hook paths not repaired", "component", "hooks", "settings", sp, "err", err)
		return
	}
	if r.Changed() {
		d.log.Info("hook paths repaired", "component", "hooks", "settings", sp, "hooks", r.Hooks, "statusline", r.Statusline)
	}
	if st, err := hooks.Inspect(sp, hooks.ShimCommand(d.opt.DataDir)); err == nil && slices.Contains(st.Installed, "SessionStart") {
		d.ensureStatusline(sp)
	}
}

// ensureStatusline registers Caprock's status line in the Claude Code
// settings at sp when no status line is set there and Settings → Status line
// is not Off. A status line the user set (ccusage, their own script) is left
// alone, as everywhere else.
//
// The desktop app starts the daemon with `up --no-hooks` and installs the
// hooks through Install hooks (POST /v1/hooks/install), which never added the
// status line: only `caprock up` in a terminal offered it, and an added
// sign-in got it when it was added. So the sign-in in ~/.claude reported no
// plan limits while the added ones did — the owner's Plan limits showed Zen2's
// figures and a dash for Zen1 with nine sessions running on it (2026-12-22).
func (d *Daemon) ensureStatusline(sp string) {
	d.cfgMu.RLock()
	mode := d.opt.Config.StatuslineMode
	d.cfgMu.RUnlock()
	if !config.StatuslineRegistered(mode) {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := hooks.ShellCommand(config.LinkedStablePath(self)) + " statusline"
	if changed, err := hooks.SetStatuslineOn(sp, cmd, true); err != nil {
		d.log.Warn("status line not added", "component", "statusline", "settings", sp, "err", err)
	} else if changed {
		d.log.Info("status line added", "component", "statusline", "settings", sp)
	}
}
