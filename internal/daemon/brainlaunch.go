package daemon

import (
	"os"
	"path/filepath"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/mcpreg"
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
		}
	})
	return d.mcpReg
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
