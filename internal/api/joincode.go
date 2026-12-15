package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
)

// Join codes (ADR-108, amended 2026-12-15): Add a computer by a short code
// the new computer shows, typed on the computer the user works on.
//
//   - On the new computer: POST /v1/machines/join-code shows a code (single
//     use, 15 minutes, CodeTries exchanges), GET says how it stands — the
//     code itself while it waits, since this screen shows it — and DELETE
//     withdraws it. Once a computer proved the code, this one joins with the
//     key it handed over, as POST /v1/join does, and GET follows that.
//   - On the computer the user works on: POST /v1/machines/add-by-code
//     {code, plan?} proves the code to the computer showing it and hands it a
//     join key made with the plan; GET /v1/machines/join-key follows it from
//     there as it follows any key.
//
// Every route is loopback only and on no device's allowlist, like the join
// key routes.

// CodeControl is the daemon's side of join codes.
type CodeControl interface {
	NewJoinCode() (peers.CodeState, error)
	JoinCodeState() peers.CodeState
	WithdrawJoinCode()
	// AddByCode proves code to the computer showing it and hands it a join
	// key carrying plan.
	AddByCode(ctx context.Context, code string, plan joinplan.Plan, steps []joinplan.Step) (AddByCodeResult, error)
}

// AddByCodeResult is POST /v1/machines/add-by-code's answer: the new
// computer's name, and the key it now holds as GET /v1/machines/join-key
// says it stands.
type AddByCodeResult struct {
	peers.JoinState
	Name string `json:"name"`
}

// codeLocal refuses anything but this machine's own clients.
func (s *Server) codeLocal(w http.ResponseWriter, r *http.Request) bool {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("computers are linked from the machine Caprock runs on"))
		return false
	}
	if s.d.Codes == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this build cannot link computers with a code"))
		return false
	}
	return true
}

func (s *Server) handleNewJoinCode(w http.ResponseWriter, r *http.Request) {
	if !s.codeLocal(w, r) {
		return
	}
	st, err := s.d.Codes.NewJoinCode()
	if err != nil {
		s.failCode(w, http.StatusBadGateway, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleJoinCodeState(w http.ResponseWriter, r *http.Request) {
	if !s.codeLocal(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.d.Codes.JoinCodeState())
}

func (s *Server) handleWithdrawJoinCode(w http.ResponseWriter, r *http.Request) {
	if !s.codeLocal(w, r) {
		return
	}
	s.d.Codes.WithdrawJoinCode()
	writeJSON(w, http.StatusOK, map[string]bool{"withdrawn": true})
}

// addByCodeWait bounds finding the new computer at a relay or two and one
// exchange with it.
const addByCodeWait = 60 * time.Second

// handleAddByCode types a code: the plan is the one POST
// /v1/machines/join-key takes, checked the same way.
func (s *Server) handleAddByCode(w http.ResponseWriter, r *http.Request) {
	if !s.codeLocal(w, r) {
		return
	}
	var req struct {
		Code string `json:"code"`
		joinplan.Plan
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); (err != nil && !errors.Is(err, io.EOF)) || strings.TrimSpace(req.Code) == "" {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"code": "<the code the new computer shows>", "tools"?: [...], "sign_ins"?: true, "accept_bypass"?: true, "repos"?: [...]}`))
		return
	}
	if _, err := remote.ParseJoinCode(req.Code); err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	plan, steps, err := s.NewJoinPlan(req.Plan)
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), addByCodeWait)
	defer cancel()
	res, err := s.d.Codes.AddByCode(ctx, req.Code, plan, steps)
	if err != nil {
		code := http.StatusBadGateway
		switch {
		case errors.Is(err, remote.ErrNotJoinCode), errors.Is(err, remote.ErrJoinCodeTypo):
			code = http.StatusBadRequest
		case errors.Is(err, peers.ErrCodeGone):
			code = http.StatusNotFound
		case errors.Is(err, peers.ErrCodeMismatch):
			code = http.StatusForbidden
		case errors.Is(err, peers.ErrCodeSpent):
			code = http.StatusGone
		case errors.Is(err, peers.ErrNoIdentity):
			code = http.StatusConflict
		case errors.Is(err, context.DeadlineExceeded):
			code = http.StatusGatewayTimeout
		}
		s.failCode(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
