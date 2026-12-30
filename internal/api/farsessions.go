package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/peers"
)

// Sessions across the user's own computers (ADR-123 and ADR-127, amended
// 2026-12-30). tell_session, neighbours and hand_over reach a live session on
// another of *My computers*. These are the routes one computer asks another
// through their link: who is live there, a note for one of them, and a task
// the user has already approved on the computer that asks.
//
// Both have to be the user's own to each other: the asking one ticked here,
// under *My computers*, as well as allowed here. A work server or somebody
// else's computer is asked nothing and answers nothing. None of it is more
// than the asking computer could do already: an allowed computer lists the
// sessions here and types into them as the user.

// FarSender is the session a note or a task comes from, as its own computer
// describes it.
type FarSender struct {
	SessionID    string `json:"session_id"`
	Name         string `json:"name"`
	Repository   string `json:"repository,omitempty"`
	Checkout     string `json:"checkout,omitempty"`
	Agent        string `json:"agent,omitempty"`
	Subscription string `json:"subscription,omitempty"`
}

// FarSessions is GET /v1/computers/sessions.
type FarSessions struct {
	// On is that computer's *Sessions in one repository* switch.
	On       bool        `json:"on"`
	Sessions []Neighbour `json:"sessions"`
}

// FarHandover is a task the user approved on the computer that asks.
type FarHandover struct {
	// ID is its number there, so a repeat of a lost answer is not a second task.
	ID          int64     `json:"id"`
	From        FarSender `json:"from"`
	To          string    `json:"to"`
	Task        string    `json:"task"`
	Why         string    `json:"why,omitempty"`
	OwnerPrompt string    `json:"owner_prompt,omitempty"`
	DecidedAt   int64     `json:"decided_at"`
	// How is the approval in the user's voice, as the first line of the
	// assignment gives it: "approved on my phone in Caprock at 12:03".
	How string `json:"how"`
}

// FarComputer is the computer that asks, as this one knows it.
type FarComputer struct{ ID, Name string }

// FarController is what the routes need from the daemon.
type FarController interface {
	LiveForFar(ctx context.Context) (FarSessions, error)
	TellFromFar(ctx context.Context, c FarComputer, from FarSender, to, text string) (TellOutcome, error)
	HandoverFromFar(ctx context.Context, c FarComputer, h FarHandover) (Handover, error)
	// HandoverForFar is one that computer c gave here; ErrNoHandover for any other.
	HandoverForFar(ctx context.Context, c FarComputer, id int64) (Handover, error)
}

// daemonOnlyFar are the paths this computer's own daemon alone asks another
// for: they carry who sent a note and that the user approved a task, which a
// local client going through the proxy must not be able to state.
var daemonOnlyFar = map[string]bool{"/v1/computers/tell": true, "/v1/computers/handovers": true}

// ErrFarSession is a note or a task for a session that is not live here.
var ErrFarSession = errors.New("that session is not live on that computer any more")

// mineAsker is the user's own computer behind a request: allowed here and
// ticked under My computers. Anything else is answered 403 and false.
func (s *Server) mineAsker(w http.ResponseWriter, r *http.Request) (*pairing.Device, FarComputer, bool) {
	dev := fromAllowedComputer(r)
	if dev == nil {
		s.failCode(w, http.StatusForbidden, errors.New(mineRefusal))
		return nil, FarComputer{}, false
	}
	for _, m := range s.mineHere() {
		if dev.Key != "" && m.ID == dev.Key && m.Status != peers.StatusRevoked {
			return dev, FarComputer{ID: m.ID, Name: m.Name}, true
		}
	}
	s.failCode(w, http.StatusForbidden, errors.New("that computer does not have this one under My computers: link them with each other in Settings → Devices → Computers"))
	return nil, FarComputer{}, false
}

// farAsker is mineAsker for the routes about sessions.
func (s *Server) farAsker(w http.ResponseWriter, r *http.Request) (FarComputer, bool) {
	if s.d.Far == nil && fromAllowedComputer(r) != nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("sessions across computers are not available"))
		return FarComputer{}, false
	}
	_, c, ok := s.mineAsker(w, r)
	return c, ok
}

func (s *Server) farFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrFarSession):
		s.failCode(w, http.StatusGone, err)
	case errors.Is(err, ErrNeighboursOff), errors.Is(err, ErrHandoverNotOwned):
		s.failCode(w, http.StatusConflict, err)
	case errors.Is(err, ErrNoHandover):
		s.failCode(w, http.StatusGone, err)
	case errors.Is(err, ErrBadMessage), errors.Is(err, ErrHandoverBad):
		s.failCode(w, http.StatusBadRequest, err)
	default:
		s.fail(w, err)
	}
}

func (s *Server) handleFarSessions(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.farAsker(w, r); !ok {
		return
	}
	v, err := s.d.Far.LiveForFar(r.Context())
	if err != nil {
		s.farFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleFarTell(w http.ResponseWriter, r *http.Request) {
	c, ok := s.farAsker(w, r)
	if !ok {
		return
	}
	var in struct {
		From FarSender `json:"from"`
		To   string    `json:"to"`
		Text string    `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil || in.From.SessionID == "" || in.To == "" || in.Text == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("from, to and text are required"))
		return
	}
	out, err := s.d.Far.TellFromFar(r.Context(), c, in.From, in.To, in.Text)
	if err != nil {
		s.farFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleFarHandover(w http.ResponseWriter, r *http.Request) {
	c, ok := s.farAsker(w, r)
	if !ok {
		return
	}
	var in FarHandover
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("parse body: %w", err))
		return
	}
	if in.ID <= 0 || in.From.SessionID == "" || in.To == "" || in.Task == "" || in.How == "" || in.DecidedAt <= 0 {
		s.failCode(w, http.StatusBadRequest, errors.New("id, from, to, task, how and decided_at are required"))
		return
	}
	h, err := s.d.Far.HandoverFromFar(r.Context(), c, in)
	if err != nil {
		s.farFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) handleFarHandoverState(w http.ResponseWriter, r *http.Request) {
	c, ok := s.farAsker(w, r)
	if !ok {
		return
	}
	id, ok := handoverID(r)
	if !ok {
		s.farFail(w, ErrNoHandover)
		return
	}
	h, err := s.d.Far.HandoverForFar(r.Context(), c, id)
	if err != nil {
		s.farFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}
