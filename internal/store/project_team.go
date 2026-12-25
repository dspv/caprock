package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// A project's Team (migration 0119, ADR-131): which agent is responsible for
// what in one project, and the sessions Caprock started for it. The rules a
// team must keep (one row per agent, one lead, a role's length) are checked
// by internal/projteam before a row is written; this file only keeps them.

// TeamMember is one row of a project's team.
type TeamMember struct {
	Agent string `json:"agent"`
	Role  string `json:"role"`
	Lead  bool   `json:"lead"`
}

// TeamSession is a session Caprock started for a project's team: its lead,
// started by a task, or a teammate one session started for another's part.
type TeamSession struct {
	SessionID string `json:"session_id"`
	ProjectID int64  `json:"project_id"`
	Agent     string `json:"agent"`
	Role      string `json:"role"`
	Kind      string `json:"kind"` // lead | teammate
	StartedBy string `json:"started_by,omitempty"`
	StartedAt int64  `json:"started_at"`
	// Status is the session's own (active, idle, ended), read with it; ""
	// when the session has no row yet.
	Status string `json:"status,omitempty"`
}

// Team session kinds.
const (
	TeamLead     = "lead"
	TeamTeammate = "teammate"
)

// ProjectTeam is project id's team in its order; empty when it has none.
func ProjectTeam(ctx context.Context, q Querier, id int64) ([]TeamMember, error) {
	rows, err := q.QueryContext(ctx, `SELECT agent, role, lead FROM project_team WHERE project_id = ? ORDER BY pos`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamMember{}
	for rows.Next() {
		var m TeamMember
		var lead int
		if err := rows.Scan(&m.Agent, &m.Role, &lead); err != nil {
			return nil, err
		}
		m.Lead = lead == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetProjectTeam replaces project id's team with members, in their order.
// An empty list removes the team. Run it inside a transaction (Store.WithTx)
// so the card never reads half a team.
func SetProjectTeam(ctx context.Context, q Querier, id int64, members []TeamMember) error {
	if _, err := GetProject(ctx, q, id); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM project_team WHERE project_id = ?`, id); err != nil {
		return err
	}
	for i, m := range members {
		lead := 0
		if m.Lead {
			lead = 1
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO project_team(project_id, pos, agent, role, lead) VALUES (?, ?, ?, ?, ?)`,
			id, i, m.Agent, strings.TrimSpace(m.Role), lead); err != nil {
			return err
		}
	}
	return nil
}

// AddTeamSession records a session Caprock started for a team.
func AddTeamSession(ctx context.Context, q Querier, s TeamSession) error {
	if s.Kind != TeamLead && s.Kind != TeamTeammate {
		return errors.New("store: a team session is a lead or a teammate")
	}
	_, err := q.ExecContext(ctx, `INSERT OR REPLACE INTO project_team_sessions(session_id, project_id, agent, role, kind, started_by, started_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, s.SessionID, s.ProjectID, s.Agent, s.Role, s.Kind, s.StartedBy, s.StartedAt)
	return err
}

// GetTeamSession is the team session sessionID, or false when Caprock did
// not start it for a team.
func GetTeamSession(ctx context.Context, q Querier, sessionID string) (TeamSession, bool, error) {
	var s TeamSession
	err := q.QueryRowContext(ctx, `SELECT t.session_id, t.project_id, t.agent, t.role, t.kind, t.started_by, t.started_at, COALESCE(s.status, '')
		FROM project_team_sessions t LEFT JOIN sessions s ON s.session_id = t.session_id WHERE t.session_id = ?`, sessionID).
		Scan(&s.SessionID, &s.ProjectID, &s.Agent, &s.Role, &s.Kind, &s.StartedBy, &s.StartedAt, &s.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return TeamSession{}, false, nil
	}
	return s, err == nil, err
}

// LiveTeamSessions are project id's team sessions that have not ended,
// oldest first. A session whose row is not written yet (it is starting)
// counts as live.
func LiveTeamSessions(ctx context.Context, q Querier, id int64) ([]TeamSession, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.session_id, t.project_id, t.agent, t.role, t.kind, t.started_by, t.started_at, COALESCE(s.status, '')
		FROM project_team_sessions t LEFT JOIN sessions s ON s.session_id = t.session_id
		WHERE t.project_id = ? AND COALESCE(s.status, '') != ?
		ORDER BY t.started_at, t.session_id`, id, StatusEnded)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamSession{}
	for rows.Next() {
		var s TeamSession
		if err := rows.Scan(&s.SessionID, &s.ProjectID, &s.Agent, &s.Role, &s.Kind, &s.StartedBy, &s.StartedAt, &s.Status); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
