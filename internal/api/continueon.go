package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/dspv/caprock/internal/subs"
)

// Continue a session on another provider or sign-in (ADR-090): what the
// limit strip's buttons and the automatic move call. The daemon does the
// work (daemon/continueon.go); this is the contract.

// ContinueOnResult is what POST /v1/sessions/{id}/continue-on answers, and
// what the "continued" live frame carries.
type ContinueOnResult struct {
	// SessionID is the session now carrying the work: the tab to show in
	// place of ContinuedFrom's.
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	// ContinuedFrom is the session it continues (also its parent_session,
	// or its relay_from for a summary).
	ContinuedFrom string `json:"continued_from"`
	// Target is what it runs on now: a subscription id, "default",
	// "deepseek", "kimi", "openrouter" or "codex".
	Target string `json:"target"`
	// From is what ContinuedFrom ran on, in the same terms: the target that
	// undoes this move.
	From string `json:"from"`
	// How it was carried: "resume" (the same conversation, resumed from its
	// transcript in the same configuration directory), "copy" (the same
	// conversation, its transcript copied into the other sign-in's
	// directory first) or "summary" (a new Codex session given a brief of
	// the work — not the conversation).
	How string `json:"how"`
	// SameConversation is true for "resume" and "copy".
	SameConversation bool `json:"same_conversation"`
	// StoppedOriginal says Caprock ended ContinuedFrom's process.
	StoppedOriginal bool `json:"stopped_original"`
	// LeftRunning says ContinuedFrom was not Caprock's and still runs: it
	// was copied and resumed elsewhere, and never stopped, signalled or
	// typed into (rule 7). Since 2026-12-01; before, such a session was
	// refused with 409.
	LeftRunning bool `json:"left_running,omitempty"`
	// Auto marks a move Caprock made by itself (limit_action "auto").
	Auto bool `json:"auto,omitempty"`
	// ReturnAt is when an automatic move goes back to From (unix ms):
	// limit_return_after_reset is on and the limit's reset is known.
	ReturnAt int64 `json:"return_at,omitempty"`
	// Note says, in plain words, what the user has now.
	Note string `json:"note"`
}

// Errors a SessionContinuer returns, mapped to statuses by the handler.
var (
	// ErrContinueNotFound: no such session.
	ErrContinueNotFound = errors.New("no such session")
)

// ContinueRefusal is a request that cannot be carried out as asked, with
// the reason to show (400).
type ContinueRefusal struct{ Msg string }

func (e ContinueRefusal) Error() string { return e.Msg }

// SessionContinuer is the daemon side of continue-on, implemented by the
// agent controller.
type SessionContinuer interface {
	ContinueOn(ctx context.Context, id, target string) (ContinueOnResult, error)
}

// handleContinueOn is POST /v1/sessions/{id}/continue-on {target}. On the
// machine only: it stops a process and starts another on another account,
// which is the machine's owner's to do (not in controllerRoutes, and
// refused here for any paired device besides).
func (s *Server) handleContinueOn(w http.ResponseWriter, r *http.Request) {
	if deviceFrom(r) != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "a session is moved to another account on the machine Caprock runs on"})
		return
	}
	c, ok := s.d.Agents.(SessionContinuer)
	if s.d.Agents == nil || !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "continuing a session elsewhere is unavailable"})
		return
	}
	var body struct {
		Target string `json:"target"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&body); err != nil || body.Target == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `say where: {"target": "<subscription id>" | "default" | "deepseek" | "kimi" | "openrouter" | "codex"}`})
		return
	}
	res, err := c.ContinueOn(r.Context(), r.PathValue("id"), body.Target)
	var refusal ContinueRefusal
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, res)
	case errors.Is(err, ErrContinueNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.As(err, &refusal):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": refusal.Msg})
	default:
		s.fail(w, err)
	}
}

// PendingMove is an automatic move Caprock is holding back (ADR-090 amended
// 2026-12-02): the move at a limit, or the return after the reset, of a
// session that runs background work the move would stop. The daemon makes it
// once that work has ended and the session is between turns; POST
// /v1/sessions/{id}/pending-move makes it now, or records that the user
// waits.
type PendingMove struct {
	// Reason is "limit" (From hit its limit) or "return" (Target, the
	// sign-in it left, has reset).
	Reason string `json:"reason"`
	// From is what the session runs on, Target where the move takes it, in
	// continue-on's terms; the labels are their names as Settings shows them.
	From        string `json:"from"`
	FromLabel   string `json:"from_label"`
	Target      string `json:"target"`
	TargetLabel string `json:"target_label"`
	// The background work the move would stop, by kind, as of the
	// watcher's last look.
	Agents   int `json:"agents"`
	Shells   int `json:"shells"`
	Monitors int `json:"monitors"`
	// Since is when the move was first held (unix ms).
	Since int64 `json:"since"`
	// Waiting says the user chose Wait. No answer waits all the same.
	Waiting bool `json:"waiting,omitempty"`
}

// The actions POST /v1/sessions/{id}/pending-move takes.
const (
	PendingNow  = "now"
	PendingWait = "wait"
)

// PendingMoveResult is what POST /v1/sessions/{id}/pending-move answers:
// the move made ("now"), or the move still held ("wait").
type PendingMoveResult struct {
	Moved   *ContinueOnResult `json:"moved,omitempty"`
	Pending *PendingMove      `json:"pending,omitempty"`
}

// ErrNoPendingMove: the session has no held move (it already moved, or the
// move was dropped).
var ErrNoPendingMove = errors.New("no move is waiting for this session")

// PendingMover is the optional half of the agent controller that holds
// automatic moves back.
type PendingMover interface {
	PendingMove(id string) (PendingMove, bool)
	ResolvePendingMove(ctx context.Context, id, action string) (PendingMoveResult, error)
}

// handlePendingMove is POST /v1/sessions/{id}/pending-move {action: "now" |
// "wait"}. On the machine only, as continue-on.
func (s *Server) handlePendingMove(w http.ResponseWriter, r *http.Request) {
	if deviceFrom(r) != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "a session is moved to another account on the machine Caprock runs on"})
		return
	}
	p, ok := s.d.Agents.(PendingMover)
	if s.d.Agents == nil || !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "moving a session elsewhere is unavailable"})
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&body); err != nil || (body.Action != PendingNow && body.Action != PendingWait) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `say what: {"action": "now" | "wait"}`})
		return
	}
	res, err := p.ResolvePendingMove(r.Context(), r.PathValue("id"), body.Action)
	var refusal ContinueRefusal
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, res)
	case errors.Is(err, ErrNoPendingMove), errors.Is(err, ErrContinueNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.As(err, &refusal):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": refusal.Msg})
	default:
		s.fail(w, err)
	}
}

// LimitTargets are the fixed targets limit_fallbacks may name besides an
// added sign-in's id.
var LimitTargets = []string{subs.DefaultID, subs.DeepSeekID, subs.KimiID, subs.OpenRouterID, "codex"}

// maxLimitFallbacks bounds the list; there are not this many accounts.
const maxLimitFallbacks = 16

// cleanLimitFallbacks holds limit_fallbacks to ids that could name a
// target: the fixed ones and well-formed subscription ids, each once, in
// the order given. Whether one is available is decided when it is used.
func cleanLimitFallbacks(in []string) ([]string, error) {
	out := []string{}
	for _, id := range in {
		if !slices.Contains(LimitTargets, id) && !subs.ValidID(id) {
			return nil, fmt.Errorf("limit_fallbacks: %q is not a subscription id, %q, %q, %q, %q or %q", id, subs.DefaultID, subs.DeepSeekID, subs.KimiID, subs.OpenRouterID, "codex")
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(out) > maxLimitFallbacks {
		return nil, fmt.Errorf("limit_fallbacks: at most %d", maxLimitFallbacks)
	}
	return out, nil
}
