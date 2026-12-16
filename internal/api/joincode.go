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

// Join codes (ADR-108, amended 2026-12-15 and 2026-12-16): Connect a
// computer by a short code. The same screen on both computers shows this
// one's code and takes the other's; whichever is typed, the two choose which
// one hosts (peers.ChooseHost).
//
//   - POST /v1/machines/join-code {join?, tools?, sign_ins?, accept_bypass?,
//     repos?} shows a code (single use, 15 minutes, CodeTries exchanges);
//     join says the user chose to join another computer with this one, and
//     the plan is what this computer's key carries if it hosts. PUT changes
//     the plan and keeps the code. GET says how it stands — the code itself
//     while it waits, since this screen shows it — and DELETE withdraws it.
//     Once a computer proved the code, this one joins with the key it handed
//     over (joining → joined), or hands that one its own key (hosted:
//     GET /v1/machines/join-key follows it).
//   - POST /v1/machines/add-by-code {code, plan?} proves the code to the
//     computer showing it. direction "host": it was handed a join key made
//     with the plan, followed by GET /v1/machines/join-key; direction "join":
//     this computer was handed that one's key and joins with it, followed by
//     GET /v1/machines/join-code.
//
// Every route is loopback only and on no device's allowlist, like the join
// key routes.

// CodeControl is the daemon's side of join codes.
type CodeControl interface {
	NewJoinCode(plan joinplan.Plan, steps []joinplan.Step, join bool) (peers.CodeState, error)
	SetJoinCodePlan(plan joinplan.Plan, steps []joinplan.Step)
	JoinCodeState() peers.CodeState
	WithdrawJoinCode()
	// AddByCode proves code to the computer showing it; the two choose
	// which hosts, and the host's key carries its plan.
	AddByCode(ctx context.Context, code string, plan joinplan.Plan, steps []joinplan.Step) (AddByCodeResult, error)
}

// AddByCodeResult is POST /v1/machines/add-by-code's answer: the other
// computer's name, the direction (peers.CodeHost or peers.CodeJoin), and,
// hosting, the key it now holds as GET /v1/machines/join-key says it stands.
type AddByCodeResult struct {
	peers.JoinState
	Name      string `json:"name"`
	Direction string `json:"direction"`
}

// codeShowRequest is the body POST and PUT /v1/machines/join-code take.
type codeShowRequest struct {
	Join bool `json:"join"`
	joinplan.Plan
}

func (s *Server) readCodeShow(w http.ResponseWriter, r *http.Request) (codeShowRequest, joinplan.Plan, []joinplan.Step, bool) {
	var req codeShowRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"join"?: true, "tools"?: [...], "sign_ins"?: true, "accept_bypass"?: true, "repos"?: [...]}`))
		return req, joinplan.Plan{}, nil, false
	}
	plan, steps, err := s.NewJoinPlan(req.Plan)
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return req, joinplan.Plan{}, nil, false
	}
	return req, plan, steps, true
}

func (s *Server) handleJoinCodePlan(w http.ResponseWriter, r *http.Request) {
	if !s.codeLocal(w, r) {
		return
	}
	_, plan, steps, ok := s.readCodeShow(w, r)
	if !ok {
		return
	}
	s.d.Codes.SetJoinCodePlan(plan, steps)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.d.Codes.JoinCodeState())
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
	req, plan, steps, ok := s.readCodeShow(w, r)
	if !ok {
		return
	}
	st, err := s.d.Codes.NewJoinCode(plan, steps, req.Join)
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
		case errors.Is(err, peers.ErrNoIdentity), errors.Is(err, peers.ErrCodeRoles):
			code = http.StatusConflict
		case errors.Is(err, context.DeadlineExceeded):
			code = http.StatusGatewayTimeout
		}
		s.failCode(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
