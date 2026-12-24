package daemon

import (
	"context"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/mcpreg"
	"github.com/dspv/caprock/internal/projteam"
	"github.com/dspv/caprock/internal/store"
)

// A project's Team (ADR-131): every session Caprock starts in a project with
// a team is told who is responsible for what, its own part and the teammates
// running now (agents.Manager.ProjectTeam), and is given the caprock MCP
// server when 2nd Brain gave it none (TeamMCP), so a lead reaches
// start_teammate and every teammate tell_session.

// projectTeamRoster is the roster for a session of agent starting in cwd;
// "" outside a listed project, or in one with no team.
func (d *Daemon) projectTeamRoster(cwd, agent string) string {
	if d.projs == nil {
		return ""
	}
	p, ok := d.projs.ProjectFor(cwd)
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	team, err := store.ProjectTeam(ctx, d.store.DB(), p.ID)
	if err != nil || len(team) == 0 {
		return ""
	}
	sessions, _ := store.LiveTeamSessions(ctx, d.store.DB(), p.ID)
	live := make([]projteam.Live, 0, len(sessions))
	for _, s := range sessions {
		live = append(live, projteam.Live{SessionID: s.SessionID, Agent: s.Agent})
	}
	return projteam.Roster(team, agent, live)
}

// teamMCP is the caprock MCP server for a team's session of agent: this
// binary, unless the agent's own settings start one already or the binary
// is not one that will still be there (a translocated app, go run).
func (d *Daemon) teamMCP(agent, configDir string) string {
	switch agent {
	case agents.AgentClaude, agents.AgentCodex, agents.AgentOpenCode:
	default:
		return ""
	}
	exe := stableExecutable()
	if exe == "" || !mcpreg.Stable(exe) || d.mcpRegistrar().Starts(agent, configDir) {
		return ""
	}
	return exe
}
