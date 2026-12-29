package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
)

// Team memories (contract 1.6): the ones taken from the team's server, and
// proposing one of the user's own. Proposing sends words, so it is this
// computer's alone: no paired phone or linked computer may do it.

// GET /v1/team/memories: the team's current memories here, and this user's
// proposals with what became of each.
func (s *Server) handleTeamMemories(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	v, err := c.Shared(r.Context())
	if err != nil {
		s.teamFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) teamProposing(w http.ResponseWriter, r *http.Request) (*team.Controller, bool) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a memory is proposed to a team from this computer"))
		return nil, false
	}
	return s.teamCtl(w)
}

func (s *Server) proposeFail(w http.ResponseWriter, err error) {
	var why team.ErrPropose
	switch {
	case errors.As(err, &why):
		s.failCode(w, http.StatusConflict, err)
	case errors.Is(err, store.ErrBrainNotFound):
		s.failCode(w, http.StatusNotFound, err)
	case errors.Is(err, team.ErrNotEnrolled):
		s.teamFail(w, err)
	default:
		s.failCode(w, http.StatusBadGateway, err)
	}
}

// GET /v1/team/proposal?memory=: what proposing that memory would send, to
// show and edit first. Nothing of it is sent by asking.
func (s *Server) handleTeamDraft(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamProposing(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("memory"), 10, 64)
	if err != nil || id <= 0 {
		s.failCode(w, http.StatusBadRequest, errors.New("memory is a memory's id"))
		return
	}
	d, err := c.Draft(r.Context(), id)
	if err != nil {
		s.proposeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// POST /v1/team/proposals: send one memory, as the form showed it.
func (s *Server) handleTeamPropose(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamProposing(w, r)
	if !ok {
		return
	}
	var in team.Proposing
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("expected {memory, kind, title, text}"))
		return
	}
	p, err := c.Propose(r.Context(), in)
	if err != nil {
		s.proposeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
