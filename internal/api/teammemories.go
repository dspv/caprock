package api

import (
	"encoding/json"
	"errors"
	"fmt"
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

// POST /v1/team/proposal/compare: whether the form's words repeat, update or
// contradict what the team holds, asked of the user's own agent. It spends
// tokens, within 2nd Brain's daily limit, and sends the team nothing.
func (s *Server) handleTeamCompare(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamProposing(w, r)
	if !ok {
		return
	}
	var in team.Proposing
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("expected {memory, title, text}"))
		return
	}
	v, err := c.Rivals(r.Context(), in)
	if err != nil {
		s.proposeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// GET /v1/team/rule-drafts?dir=: the rules in the instructions files of the
// repository dir is in, as an import would offer them. Sends nothing.
func (s *Server) handleTeamRuleDrafts(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamProposing(w, r)
	if !ok {
		return
	}
	d, err := c.RuleDrafts(r.Context(), store.RepoFromCwd(r.URL.Query().Get("dir")).Root)
	if err != nil {
		s.proposeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// POST /v1/team/rule-drafts {dir, ids, everywhere}: propose the ones named,
// by the ids that listing gave them. The caller never says a rule's words.
func (s *Server) handleTeamProposeRules(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamProposing(w, r)
	if !ok {
		return
	}
	var in struct {
		Dir        string   `json:"dir"`
		IDs        []string `json:"ids"`
		Everywhere bool     `json:"everywhere"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("expected {dir, ids}"))
		return
	}
	n, err := c.ProposeRules(r.Context(), store.RepoFromCwd(in.Dir).Root, in.IDs, in.Everywhere)
	if err != nil && n > 0 {
		err = fmt.Errorf("%d of %d were proposed, then: %w", n, len(in.IDs), err)
	}
	if err != nil {
		s.proposeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"proposed": n})
}

// GET /v1/team/given?session=: the team rules a session was given at its
// start, from this computer's own record.
func (s *Server) handleTeamGiven(w http.ResponseWriter, r *http.Request) {
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	v, err := team.ViewGiven(c.DataDir, r.URL.Query().Get("session"))
	if err != nil {
		s.teamFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
