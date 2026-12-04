package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Neighbours (ADR-123): live agent sessions in one checkout, whatever
// subscription or config directory each runs on, see each other and leave
// each other short messages through Caprock. The daemon tells each session
// at its hooks; these routes serve the MCP tools `neighbours`,
// `tell_session` and `inbox`, and the inspector's Neighbours line and the
// chat's system rows.

// Neighbour is another live session in the same checkout.
type Neighbour struct {
	SessionID         string `json:"session_id"`
	Name              string `json:"name"`
	Agent             string `json:"agent"`
	AgentLabel        string `json:"agent_label"`
	Subscription      string `json:"subscription,omitempty"`
	SubscriptionLabel string `json:"subscription_label"`
	Branch            string `json:"branch,omitempty"`
	Status            string `json:"status"`
	// Doing is the newest prompt the person typed into it, cut short.
	Doing string `json:"doing,omitempty"`
	// Files it edited in the last 30 minutes, relative to the checkout,
	// newest first.
	Files            []string `json:"files"`
	StartedByCaprock bool     `json:"started_by_caprock"`
	// Receives says how a message reaches it: "hooks" (Claude Code, at its
	// next prompt or tool call), "typed" (another agent Caprock started:
	// typed at its prompt) or "inbox" (only when it asks, with the inbox tool).
	Receives string `json:"receives"`
	// Repository and Checkout name a session in another checkout on this
	// computer (NeighboursView.Elsewhere, issue #1267): its checkout's folder
	// name and path. Empty for a neighbour in the session's own checkout.
	Repository string `json:"repository,omitempty"`
	Checkout   string `json:"checkout,omitempty"`
}

// Ways a neighbour receives a message (Neighbour.Receives).
const (
	ReceivesHooks = "hooks"
	ReceivesTyped = "typed"
	ReceivesInbox = "inbox"
)

// NeighbourMessage is a message between two sessions, as one of them sees
// it: Direction is "sent" or "received" from the session asked about, and
// "" in a checkout's notes.
type NeighbourMessage struct {
	ID           int64  `json:"id"`
	Ts           int64  `json:"ts"`
	From         string `json:"from"`
	FromName     string `json:"from_name"`
	To           string `json:"to"`
	ToName       string `json:"to_name"`
	Text         string `json:"text"`
	DeliveredAt  int64  `json:"delivered_at"`
	DeliveredVia string `json:"delivered_via,omitempty"`
	Direction    string `json:"direction,omitempty"`
	// FromRepository and ToRepository name each side's repository (its
	// checkout's folder name) on a message between two checkouts (issue
	// #1267); both are absent on a message inside one.
	FromRepository string `json:"from_repository,omitempty"`
	ToRepository   string `json:"to_repository,omitempty"`
}

// Neighbour scopes (GET /v1/neighbours?scope=).
const (
	ScopeRepository = "repository" // the session's own checkout (the default)
	ScopeComputer   = "computer"   // and the live sessions of every other checkout here
)

// NeighboursView answers GET /v1/neighbours.
type NeighboursView struct {
	// On is the Settings switch; off, every list is empty.
	On        bool   `json:"on"`
	SessionID string `json:"session_id"`
	Checkout  string `json:"checkout"`
	// Neighbours is every other live session in the checkout, oldest first.
	Neighbours []Neighbour `json:"neighbours"`
	// Messages is what this session sent and received, oldest first.
	Messages []NeighbourMessage `json:"messages"`
	// Notes is the checkout's kept messages, newest first: who said they
	// work on what (with q, those holding every word of it), and the
	// messages between this session and another checkout.
	Notes []NeighbourMessage `json:"notes"`
	// Elsewhere is, with scope "computer" only, every live session in
	// another checkout on this computer, each naming its repository, by
	// repository then start; absent otherwise.
	Elsewhere []Neighbour `json:"elsewhere,omitempty"`
}

// TellOutcome is what became of a message to one neighbour.
type TellOutcome struct {
	MessageID int64  `json:"message_id"`
	To        string `json:"to"`
	Name      string `json:"name"`
	// Repository is the recipient's repository when it works in another
	// checkout than the sender (issue #1267).
	Repository string `json:"repository,omitempty"`
	// Status is "delivered" (typed into it now) or "waiting" (it gets it at
	// its next step, or when it reads its inbox).
	Status string `json:"status"`
	Note   string `json:"note"`
}

// NeighboursController is what the routes need from the daemon.
type NeighboursController interface {
	// View is a session's (or a folder's) neighbours, messages and notes;
	// scope ScopeComputer adds the live sessions of other checkouts.
	View(ctx context.Context, session, dir, query, scope string) (NeighboursView, error)
	Tell(ctx context.Context, from, to, text string) ([]TellOutcome, error)
	Inbox(ctx context.Context, session string) ([]NeighbourMessage, error)
	// Renamed is told of a session the user renamed, with the name its card
	// showed before and shows now: the session and its live neighbours are
	// told at their next hook (issue #1254).
	Renamed(ctx context.Context, id, was, now string)
}

// ErrNeighboursOff is every write's answer while the switch is off.
var ErrNeighboursOff = errors.New("turned off: Settings → Sessions in one repository lets sessions see and message each other")

// ErrNotANeighbour is a tell to a session that is not live in the sender's
// checkout, nor (by id, its start or its name) anywhere else on the computer.
var ErrNotANeighbour = errors.New("no live session on this computer matches")

// ErrAmbiguousSession is a tell whose `to` fits several sessions; the
// error names them, and nothing is sent.
var ErrAmbiguousSession = errors.New("more than one session matches")

// ErrBadMessage is a tell whose text cannot be sent (over the size limit).
var ErrBadMessage = errors.New("the message cannot be sent")

// handleNeighbours serves GET /v1/neighbours?session=&dir=&q=&scope=.
func (s *Server) handleNeighbours(w http.ResponseWriter, r *http.Request) {
	if s.d.Neighbours == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("neighbours are not available"))
		return
	}
	q := r.URL.Query()
	session, dir := strings.TrimSpace(q.Get("session")), strings.TrimSpace(q.Get("dir"))
	if session == "" && dir == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("session or dir is required"))
		return
	}
	scope := strings.TrimSpace(q.Get("scope"))
	switch scope {
	case "", ScopeRepository, ScopeComputer:
	default:
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("scope is %q or %q", ScopeRepository, ScopeComputer))
		return
	}
	v, err := s.d.Neighbours.View(r.Context(), session, dir, q.Get("q"), scope)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleNeighbourTell serves POST /v1/neighbours/tell {from, to, text}.
func (s *Server) handleNeighbourTell(w http.ResponseWriter, r *http.Request) {
	if s.d.Neighbours == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("neighbours are not available"))
		return
	}
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("parse body: %w", err))
		return
	}
	if strings.TrimSpace(in.From) == "" || strings.TrimSpace(in.To) == "" || strings.TrimSpace(in.Text) == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("from, to and text are required"))
		return
	}
	out, err := s.d.Neighbours.Tell(r.Context(), strings.TrimSpace(in.From), strings.TrimSpace(in.To), in.Text)
	switch {
	case errors.Is(err, ErrNeighboursOff):
		s.failCode(w, http.StatusConflict, err)
		return
	case errors.Is(err, ErrNotANeighbour), errors.Is(err, ErrAmbiguousSession):
		s.failCode(w, http.StatusNotFound, err)
		return
	case errors.Is(err, ErrBadMessage):
		s.failCode(w, http.StatusBadRequest, err)
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": out})
}

// handleNeighbourInbox serves POST /v1/neighbours/inbox {session}: the
// messages waiting for it, marked delivered (hence a POST).
func (s *Server) handleNeighbourInbox(w http.ResponseWriter, r *http.Request) {
	if s.d.Neighbours == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("neighbours are not available"))
		return
	}
	var in struct {
		Session string `json:"session"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || strings.TrimSpace(in.Session) == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("session is required"))
		return
	}
	out, err := s.d.Neighbours.Inbox(r.Context(), strings.TrimSpace(in.Session))
	if errors.Is(err, ErrNeighboursOff) {
		s.failCode(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": out})
}
