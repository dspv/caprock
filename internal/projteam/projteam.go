// Package projteam is a project's Team (ADR-131): which coding agent is
// responsible for what in one project, set by the user on the project's page.
//
// It owns the rules a team keeps and the words agents are given — the roster
// every session started in the project gets in its start context, the brief
// that starts the lead on a task given to the team, and the brief a teammate
// starts with when a session gives it its part (the caprock MCP tool
// start_teammate). The daemon keeps the rows (store/project_team.go) and
// starts the sessions; nothing here touches a process or the network.
//
// Not Caprock Teams (ADR-120, internal/team): that is people sharing rules
// through a server; this is agents on one computer sharing a project.
package projteam

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/store"
)

const (
	// RoleMax caps what one row says an agent is responsible for.
	RoleMax = 300
	// TaskMax caps a task given to the team, or a teammate's part.
	TaskMax = 8 << 10
	// MaxLiveTeammates is how many teammates started by start_teammate may
	// run at once in one project: a lead that loops cannot start a fleet.
	MaxLiveTeammates = 4
)

// labels are the agents' names as the app shows them.
var labels = map[string]string{
	agents.AgentClaude:   "Claude Code",
	agents.AgentCodex:    "Codex",
	agents.AgentOpenCode: "OpenCode",
	agents.AgentGemini:   "Gemini CLI",
	agents.AgentGrok:     "Grok",
	agents.AgentHermes:   "Hermes",
	agents.AgentCursor:   "Cursor",
}

// Label is an agent's name as people say it ("Codex", "Claude Code").
func Label(agent string) string {
	if l, ok := labels[agent]; ok {
		return l
	}
	return agent
}

// Check makes members a team the daemon keeps: each row a different agent
// Caprock can start, its role one line of at most RoleMax bytes, and exactly
// one lead — the first row when none is marked. An empty list is no team.
func Check(members []store.TeamMember) ([]store.TeamMember, error) {
	if len(members) > len(agents.Spawnable) {
		return nil, fmt.Errorf("a team has at most %d rows, one per agent", len(agents.Spawnable))
	}
	out := make([]store.TeamMember, 0, len(members))
	seen := map[string]bool{}
	leads := 0
	for _, m := range members {
		a := strings.TrimSpace(m.Agent)
		if a == "" || !agents.IsSpawnable(a) {
			return nil, fmt.Errorf("caprock cannot start %q sessions; a team row is one of %s", a, strings.Join(agents.Spawnable, ", "))
		}
		if seen[a] {
			return nil, fmt.Errorf("%s is on the team twice: one row per agent, with everything it is responsible for", Label(a))
		}
		seen[a] = true
		role := strings.Join(strings.Fields(m.Role), " ")
		if len(role) > RoleMax {
			return nil, fmt.Errorf("what %s is responsible for is longer than %d bytes", Label(a), RoleMax)
		}
		if !utf8.ValidString(role) {
			return nil, errors.New("a role is text")
		}
		if m.Lead {
			leads++
		}
		out = append(out, store.TeamMember{Agent: a, Role: role, Lead: m.Lead})
	}
	if leads > 1 {
		return nil, errors.New("a team has one lead")
	}
	if leads == 0 && len(out) > 0 {
		out[0].Lead = true
	}
	return out, nil
}

// Lead is the team's lead; false for no team.
func Lead(team []store.TeamMember) (store.TeamMember, bool) {
	for _, m := range team {
		if m.Lead {
			return m, true
		}
	}
	if len(team) > 0 {
		return team[0], true
	}
	return store.TeamMember{}, false
}

// Member is agent's row on the team; false when it is not on it.
func Member(team []store.TeamMember, agent string) (store.TeamMember, bool) {
	for _, m := range team {
		if m.Agent == agent {
			return m, true
		}
	}
	return store.TeamMember{}, false
}

// SessionName is the name a session Caprock starts for the team is given, so
// the sidebar says whose part it is: "Codex · data scraping, content", with
// "lead" for the lead.
func SessionName(m store.TeamMember, lead bool) string {
	n := Label(m.Agent)
	if lead {
		n += " (lead)"
	}
	if m.Role != "" {
		n += " · " + m.Role
	}
	return n
}

// Live is a teammate session running now, for the roster.
type Live struct {
	SessionID string
	Agent     string
}

// rosterLines are the team's rows, one a line, marking the lead and self.
func rosterLines(team []store.TeamMember, self string) string {
	var b strings.Builder
	for _, m := range team {
		b.WriteString("- ")
		b.WriteString(Label(m.Agent))
		var tags []string
		if m.Lead {
			tags = append(tags, "lead")
		}
		if m.Agent == self {
			tags = append(tags, "you")
		}
		if len(tags) > 0 {
			b.WriteString(" (" + strings.Join(tags, ", ") + ")")
		}
		b.WriteString(": ")
		if m.Role != "" {
			b.WriteString(m.Role)
		} else {
			b.WriteString("no part written yet")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Roster is what every session of agent started in a project with a team is
// told at its start, after the project's own instructions: who is on the
// team and responsible for what, its own part, which teammates run now, and
// how to reach them. "" for no team.
func Roster(team []store.TeamMember, agent string, live []Live) string {
	if len(team) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("This project has a team of coding agents, set up by the user in Caprock:\n")
	b.WriteString(rosterLines(team, agent))
	if m, ok := Member(team, agent); ok {
		if m.Role != "" {
			fmt.Fprintf(&b, "You are %s: your part is %s. Do your part; leave a teammate's part to that teammate.\n", Label(agent), m.Role)
		} else {
			fmt.Fprintf(&b, "You are %s on this team. Leave a teammate's part to that teammate.\n", Label(agent))
		}
	} else {
		fmt.Fprintf(&b, "You (%s) are not on this team: before doing a part that belongs to a teammate, ask the user.\n", Label(agent))
	}
	var running []string
	for _, l := range live {
		running = append(running, fmt.Sprintf("%s (session %s)", Label(l.Agent), l.SessionID))
	}
	if len(running) > 0 {
		b.WriteString("Teammates running now: " + strings.Join(running, ", ") + ".\n")
	}
	b.WriteString("To give a teammate its part, call the caprock MCP tool start_teammate with {agent, task}: Caprock starts it in this folder. " +
		"To message a teammate that is already running, use tell_session with its session id.")
	return b.String()
}

// LeadBrief is the first message of the lead a task given to the team
// starts: the task as the user wrote it, then the team and what the lead is
// asked to do with it.
func LeadBrief(team []store.TeamMember, task string) string {
	lead, _ := Lead(team)
	var b strings.Builder
	b.WriteString(strings.TrimSpace(task))
	b.WriteString("\n\n---\n")
	fmt.Fprintf(&b, "The user gave this task to the project's team in Caprock. You are its lead, %s", Label(lead.Agent))
	if lead.Role != "" {
		fmt.Fprintf(&b, ", responsible for %s", lead.Role)
	}
	b.WriteString(".\nThe team:\n")
	b.WriteString(rosterLines(team, lead.Agent))
	b.WriteString("Do your own part yourself. For each part that belongs to a teammate, call the caprock MCP tool start_teammate once with that teammate's agent " +
		"and a clear, self-contained sub-task: what to do, where in this folder, and what done looks like. " +
		"Caprock starts it here and tells it to report back to you with tell_session; its messages reach you at your next step, and inbox reads them. " +
		"If the whole task is yours, do it all and start no one. When every part is done, say in a few lines what each of you did.")
	return b.String()
}

// TeammateBrief is the first message of a teammate a session started with
// start_teammate: its part, from whom, the team, and how to report back.
func TeammateBrief(team []store.TeamMember, agent, task, fromID, fromAgent string) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(task))
	b.WriteString("\n\n---\n")
	who := Label(fromAgent)
	if who == "" {
		who = "A session"
	}
	fmt.Fprintf(&b, "Caprock started you for this project's team: %s (session %s) gave you this part. You are %s", who, fromID, Label(agent))
	if m, ok := Member(team, agent); ok && m.Role != "" {
		fmt.Fprintf(&b, ", responsible for %s", m.Role)
	}
	b.WriteString(".\nThe team:\n")
	b.WriteString(rosterLines(team, agent))
	fmt.Fprintf(&b, "Do only this part. When it is done, or if you are stuck, tell that session in one or two lines with the caprock MCP tool tell_session (to: %q). "+
		"You cannot start teammates yourself: ask that session for anything outside your part.", fromID)
	return b.String()
}
