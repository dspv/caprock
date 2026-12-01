package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/dspv/caprock/internal/team"
)

// Caprock Teams on the laptop (ADR-120). Every route answers 404 until this
// computer has joined a Teams server with `caprock team join`, so a solo
// install has no Teams surface; the dashboard shows its Teams section only
// when /v1/status carries `teams`. POST /v1/team/reload answers the local
// CLI's token only: `caprock team join` and `leave` call it so the daemon
// starts or stops reporting without a restart.

func (s *Server) teamCtl(w http.ResponseWriter) (*team.Controller, bool) {
	if s.d.Team == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return nil, false
	}
	return s.d.Team, true
}

func (s *Server) teamFail(w http.ResponseWriter, err error) {
	if errors.Is(err, team.ErrNotEnrolled) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	s.failCode(w, http.StatusInternalServerError, err)
}

// GET /v1/team: the enrolment, without its secret.
func (s *Server) handleTeam(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	v, err := c.View(r.Context())
	if err != nil {
		s.teamFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// PUT /v1/team: switches and exclusions; fields not named are kept.
func (s *Server) handleTeamPatch(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	var p team.Patch
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&p); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("body must be a JSON object of Teams switches"))
		return
	}
	v, err := c.Patch(r.Context(), p)
	if err != nil {
		s.teamFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// GET /v1/team/preview: the next report, as it would be sent.
func (s *Server) handleTeamPreview(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	p, err := c.Preview(r.Context())
	if err != nil {
		s.teamFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// POST /v1/team/leave {keep_server_data?}: leave the team from the dashboard.
func (s *Server) handleTeamLeave(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	var body struct {
		KeepServerData bool `json:"keep_server_data"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&body)
	serverErr, err := c.Leave(r.Context(), body.KeepServerData)
	if err != nil {
		s.teamFail(w, err)
		return
	}
	out := map[string]any{"left": true, "server_deleted": serverErr == nil && !body.KeepServerData}
	if serverErr != nil {
		out["server_error"] = serverErr.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /v1/team/reload: the CLI's, Bearer-gated like /v1/shutdown.
func (s *Server) handleTeamReload(w http.ResponseWriter, r *http.Request) {
	if s.d.Token == "" || r.Header.Get("Authorization") != "Bearer "+s.d.Token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	running, err := c.Reload(r.Context())
	if err != nil {
		s.failCode(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"running": running})
}
