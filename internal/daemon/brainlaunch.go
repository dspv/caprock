package daemon

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/mcpreg"
	"github.com/dspv/caprock/internal/subs"
	"github.com/dspv/caprock/internal/userenv"
)

// mcpRegistrar is the one Registrar Settings and the launches share, so its
// parse cache of ~/.claude.json serves both.
func (d *Daemon) mcpRegistrar() *mcpreg.Registrar {
	d.mcpOnce.Do(func() {
		d.mcpReg = &mcpreg.Registrar{
			Exe:       stableExecutable,
			Env:       func() []string { return userenv.Environ(d.log) },
			CachedEnv: userenv.Cached,
			Find:      agents.FindBinary,
			Home:      os.UserHomeDir,
			Profiles:  d.claudeProfiles,
		}
	})
	return d.mcpReg
}

// claudeProfiles is the added Claude Code subscriptions, whose directories
// Connect and Disconnect for Claude Code follow (ADR-048, ADR-078).
func (d *Daemon) claudeProfiles() []mcpreg.Profile {
	var out []mcpreg.Profile
	for _, s := range d.config().Subscriptions {
		if s.Agent == subs.AgentClaude {
			out = append(out, mcpreg.Profile{ID: s.ID, Label: s.Label, Dir: subs.Dir(d.opt.DataDir, s.ID)})
		}
	}
	return out
}

// connectSubMCP registers caprock in a just-added Claude Code subscription's
// directory when the user's own Claude Code has it connected: the same
// `claude mcp add -s user`, with CLAUDE_CONFIG_DIR pointing there. Only
// that entry; nothing else of the user's config is copied. It runs in the
// background of the Add click, so a slow CLI does not hold the reply; a
// failure is logged and the user's Connect in Settings → 2nd Brain retries.
func (d *Daemon) connectSubMCP(p mcpreg.Profile) {
	base := d.baseCtx
	if base == nil {
		base = context.Background()
	}
	go func() {
		ctx, cancel := context.WithTimeout(base, 2*time.Minute)
		defer cancel()
		did, err := d.mcpRegistrar().ConnectSubscription(ctx, p)
		switch {
		case err != nil:
			d.log.Warn("could not connect 2nd Brain to a new subscription", "component", "subs", "subscription", p.ID, "err", err)
		case did:
			d.log.Info("connected 2nd Brain to a new subscription", "component", "subs", "subscription", p.ID)
		}
	}()
}

// brainLaunch is what 2nd Brain gives a session of agent that Caprock
// starts (ADR-115), while Memory between sessions is on: the preamble, and
// the caprock MCP server for that run unless the agent's own config already
// starts one or this caprock's path would not last. A part that cannot be
// prepared is left out and logged; the session starts either way.
func (d *Daemon) brainLaunch(agent, configDir string) agents.BrainLaunch {
	pre := d.sessionPreamble()
	if pre == "" {
		return agents.BrainLaunch{}
	}
	bl := agents.BrainLaunch{Preamble: pre}
	if exe := stableExecutable(); exe != "" && mcpreg.Stable(exe) && !d.mcpRegistrar().Starts(agent, configDir) {
		switch agent {
		case agents.AgentClaude, agents.AgentCodex, agents.AgentOpenCode, agents.AgentGemini:
			bl.MCP = exe
		}
	}
	switch agent {
	case agents.AgentOpenCode:
		if p, err := d.preambleFile(pre); err != nil {
			d.log.Warn("could not write the 2nd Brain preamble for OpenCode", "component", "daemon", "err", err)
		} else {
			bl.PreambleFile = p
		}
	case agents.AgentGemini:
		p, err := d.geminiSystemSettings(bl.MCP)
		if err != nil {
			d.log.Warn("could not prepare Gemini CLI's 2nd Brain settings; the session starts without them", "component", "daemon", "err", err)
		} else if p != "" {
			bl.Env = append(bl.Env, "GEMINI_CLI_SYSTEM_SETTINGS_PATH="+p)
		}
		bl.MCP = "" // carried by the settings file, not a flag
	}
	return bl
}

// preambleFile is the preamble as a file in the data directory, written
// when it differs: OpenCode reads instructions from files.
func (d *Daemon) preambleFile(pre string) (string, error) {
	if d.opt.DataDir == "" {
		return "", os.ErrNotExist
	}
	p := filepath.Join(d.opt.DataDir, "brain-preamble.md")
	if b, err := os.ReadFile(p); err == nil && string(b) == pre+"\n" { //nolint:gosec // Caprock's own file
		return p, nil
	}
	return p, config.WriteFileAtomic(p, []byte(pre+"\n"), 0o600)
}
