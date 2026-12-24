package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/dspv/caprock/internal/projteam"
	"github.com/dspv/caprock/internal/store"
)

// A project's Team (ADR-131; contract in 03-contracts.md § Project team).
//
// The user says on the project's page which agent is responsible for what.
// Every session started there is told (internal/daemon/projteam.go). A task
// given to the team starts its lead with the task and the roster; the lead
// starts a teammate for each part that is the teammate's with the caprock
// MCP tool start_teammate, which posts POST /v1/team/start. Caprock starts
// every one of them, in the project's folder, so typing into them later is
// rule 7's own case. Every route here is the machine's: none is in the
// paired-device lists (lanauth.go).

// teamView is GET and PUT /v1/projects/{id}/team's answer.
type teamView struct {
	Team []store.TeamMember `json:"team"`
	// Live are the sessions Caprock started for the team that have not
	// ended: the leads tasks started and the teammates they started.
	Live []store.TeamSession `json:"live"`
}

// teamProject is the listed project of the request's {id}, answered as 404
// when there is none.
func (s *Server) teamProject(w http.ResponseWriter, r *http.Request) (store.Project, bool) {
	if !s.requireProjects(w) {
		return store.Project{}, false
	}
	id, ok := pathID(r)
	if ok {
		if p, listed := s.d.Projects.Project(id); listed {
			return p, true
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such project"})
	return store.Project{}, false
}

func (s *Server) teamOf(ctx context.Context, id int64) (teamView, error) {
	team, err := store.ProjectTeam(ctx, s.d.Store.DB(), id)
	if err != nil {
		return teamView{}, err
	}
	live, err := store.LiveTeamSessions(ctx, s.d.Store.DB(), id)
	if err != nil {
		return teamView{}, err
	}
	return teamView{Team: team, Live: live}, nil
}

// handleProjectTeam is GET /v1/projects/{id}/team.
func (s *Server) handleProjectTeam(w http.ResponseWriter, r *http.Request) {
	p, ok := s.teamProject(w, r)
	if !ok {
		return
	}
	v, err := s.teamOf(r.Context(), p.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleSetProjectTeam is PUT /v1/projects/{id}/team {team: [{agent, role,
// lead?}]}: the whole team, in order; an empty list removes it.
func (s *Server) handleSetProjectTeam(w http.ResponseWriter, r *http.Request) {
	p, ok := s.teamProject(w, r)
	if !ok {
		return
	}
	var in struct {
		Team *[]store.TeamMember `json:"team"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil || in.Team == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {team: [{agent, role, lead?}]}"})
		return
	}
	team, err := projteam.Check(*in.Team)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.d.Store.WithTx(r.Context(), func(q store.Querier) error {
		return store.SetProjectTeam(r.Context(), q, p.ID, team)
	}); err != nil {
		projectErr(w, err)
		return
	}
	v, err := s.teamOf(r.Context(), p.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// startForTeam starts one session for a project's team and records it. The
// spawn is the same one POST /v1/agents makes: the permission mode given, or
// the spawn preference, and the bypass consent asked first.
func (s *Server) startForTeam(ctx context.Context, w http.ResponseWriter, p store.Project, cwd string, m store.TeamMember, kind, startedBy, prompt, mode string) {
	req := map[string]any{
		"agent":  m.Agent,
		"cwd":    cwd,
		"prompt": prompt,
		"name":   sessionName(projteam.SessionName(m, kind == store.TeamLead)),
	}
	if mode != "" {
		req["permission_mode"] = mode
	}
	s.defaultSpawnMode(ctx, req)
	if s.needsBypassConsent(req) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": bypassConsentMsg, "code": "bypass_consent"})
		return
	}
	id, _, err := s.d.Agents.Spawn(context.WithoutCancel(ctx), req)
	if err != nil {
		spawnFail(w, err)
		return
	}
	ts := store.TeamSession{SessionID: id, ProjectID: p.ID, Agent: m.Agent, Role: m.Role, Kind: kind, StartedBy: startedBy, StartedAt: s.d.Now().UnixMilli()}
	if err := store.AddTeamSession(context.WithoutCancel(ctx), s.d.Store.DB(), ts); err != nil {
		// The session runs; only the team's count of it is lost.
		s.d.Log.Warn("could not record a team session", "component", "api", "session", id, "err", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"session_id": id, "agent": m.Agent, "name": req["name"], "kind": kind})
}

// handleTeamTask is POST /v1/projects/{id}/team/task {task}: the lead starts
// in the project's folder with the task, the team, and the way to start a
// teammate for each part that is the teammate's.
func (s *Server) handleTeamTask(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgents(w) {
		return
	}
	p, ok := s.teamProject(w, r)
	if !ok {
		return
	}
	var in struct {
		Task string `json:"task"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {task}"})
		return
	}
	task := strings.TrimSpace(in.Task)
	if task == "" || len(task) > projteam.TaskMax {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("task is text of 1 byte to %d KB", projteam.TaskMax>>10)})
		return
	}
	team, err := store.ProjectTeam(r.Context(), s.d.Store.DB(), p.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	lead, ok := projteam.Lead(team)
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this project has no team yet: set one up first"})
		return
	}
	s.startForTeam(r.Context(), w, p, filepath.FromSlash(p.Root), lead, store.TeamLead, "", projteam.LeadBrief(team, task), "")
}

// errTeamStart is a refusal of start_teammate the asking agent can act on.
type errTeamStart struct{ msg string }

func (e errTeamStart) Error() string { return e.msg }

// handleTeamStart is POST /v1/team/start {from, agent, task}: the caprock
// MCP tool start_teammate. from is the asking session, found by its process
// as every MCP tool finds it. It is refused unless from is a live session in
// a listed project with a team, agent is on that team and is not from's own,
// from is not itself a teammate start_teammate started (one level), no live
// teammate from started runs that agent already, and fewer than
// projteam.MaxLiveTeammates teammates run in the project. The teammate starts
// in from's folder, in from's permission mode, told whom to report to.
func (s *Server) handleTeamStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgents(w) || !s.requireProjects(w) {
		return
	}
	var in struct {
		From  string `json:"from"`
		Agent string `json:"agent"`
		Task  string `json:"task"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {from, agent, task}"})
		return
	}
	in.From, in.Agent, in.Task = strings.TrimSpace(in.From), strings.TrimSpace(in.Agent), strings.TrimSpace(in.Task)
	if in.From == "" || in.Agent == "" || in.Task == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from, agent and task are required"})
		return
	}
	if len(in.Task) > projteam.TaskMax {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("task is over %d KB: say less, or point at a file", projteam.TaskMax>>10)})
		return
	}
	p, team, from, cwd, err := s.teamStartCheck(r.Context(), in.From, in.Agent)
	var refusal errTeamStart
	switch {
	case errors.As(err, &refusal):
		writeJSON(w, http.StatusConflict, map[string]string{"error": refusal.msg})
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	m, _ := projteam.Member(team, in.Agent)
	brief := projteam.TeammateBrief(team, in.Agent, in.Task, from.SessionID, from.Agent)
	s.startForTeam(r.Context(), w, p, cwd, m, store.TeamTeammate, from.SessionID, brief, s.continueMode(r.Context(), from.SessionID))
}

// teamStartCheck applies handleTeamStart's rules and answers the project, its
// team, the asking session and the folder to start in.
func (s *Server) teamStartCheck(ctx context.Context, fromID, agent string) (store.Project, []store.TeamMember, store.Session, string, error) {
	db := s.d.Store.DB()
	from, err := store.GetSession(ctx, db, fromID)
	if err != nil || from.Status == store.StatusEnded {
		return store.Project{}, nil, store.Session{}, "", errTeamStart{"caprock knows no live session " + fromID}
	}
	if from.Agent == "" {
		from.Agent = "claude"
	}
	cwd := filepath.FromSlash(from.Cwd)
	p, ok := s.d.Projects.ProjectFor(cwd)
	if !ok || from.Cwd == "" {
		return store.Project{}, nil, store.Session{}, "", errTeamStart{"this session is in no project listed in Caprock, so it has no team"}
	}
	team, err := store.ProjectTeam(ctx, db, p.ID)
	if err != nil {
		return store.Project{}, nil, store.Session{}, "", err
	}
	if len(team) == 0 {
		return store.Project{}, nil, store.Session{}, "", errTeamStart{"project " + p.Name + " has no team: the user sets one up on the project's page in Caprock"}
	}
	if _, ok := projteam.Member(team, agent); !ok {
		var names []string
		for _, m := range team {
			names = append(names, m.Agent)
		}
		return store.Project{}, nil, store.Session{}, "", errTeamStart{fmt.Sprintf("%s is not on this project's team; agent is one of: %s", agent, strings.Join(names, ", "))}
	}
	if agent == from.Agent {
		return store.Project{}, nil, store.Session{}, "", errTeamStart{"that is your own part: do it yourself"}
	}
	if own, ok, err := store.GetTeamSession(ctx, db, from.SessionID); err != nil {
		return store.Project{}, nil, store.Session{}, "", err
	} else if ok && own.Kind == store.TeamTeammate {
		return store.Project{}, nil, store.Session{}, "", errTeamStart{"a teammate cannot start another: tell session " + own.StartedBy + " what you need with tell_session"}
	}
	live, err := store.LiveTeamSessions(ctx, db, p.ID)
	if err != nil {
		return store.Project{}, nil, store.Session{}, "", err
	}
	mates := 0
	for _, l := range live {
		if l.Kind != store.TeamTeammate {
			continue
		}
		mates++
		if l.StartedBy == from.SessionID && l.Agent == agent {
			return store.Project{}, nil, store.Session{}, "", errTeamStart{fmt.Sprintf("you started %s already: it runs as session %s, so give it this part with tell_session", projteam.Label(agent), l.SessionID)}
		}
	}
	if mates >= projteam.MaxLiveTeammates {
		return store.Project{}, nil, store.Session{}, "", errTeamStart{fmt.Sprintf("%d teammates run in this project already, the most Caprock starts at once: give the part to one of them with tell_session, or wait for one to finish", mates)}
	}
	return p, team, from, cwd, nil
}
