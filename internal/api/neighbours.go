package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"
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
	// Computer names the user's other computer it runs on (ADR-123, amended
	// 2026-12-30), ComputerID that computer's id. Empty for one here.
	Computer   string `json:"computer,omitempty"`
	ComputerID string `json:"computer_id,omitempty"`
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
	// FromComputer and ToComputer name the user's other computer a side
	// runs on (amended 2026-12-30); from or to is then its session id there.
	FromComputer string `json:"from_computer,omitempty"`
	ToComputer   string `json:"to_computer,omitempty"`
	// FromProcess and ToProcess mark a side that is a local process, not an
	// agent session (ADR-123, amended 2026-12-13): its from or to is
	// "process:<name, lower case>" and its name is the one it posted under.
	FromProcess bool `json:"from_process,omitempty"`
	ToProcess   bool `json:"to_process,omitempty"`
}

// NeighbourProcess is a local process that is not an agent session — a bot
// or runner on this computer talking to the loopback API — that posted
// neighbour notes under a name in the last day (ADR-123, amended
// 2026-12-13).
type NeighbourProcess struct {
	Name string `json:"name"`
	// ID is how messages name it: "process:<name, lower case>".
	ID         string `json:"id"`
	LastPosted int64  `json:"last_posted"`
	// Notes is what it said, newest first, at most 3.
	Notes []NeighbourMessage `json:"notes"`
}

// ProcessNameMax is the longest name a local process may post under, in
// characters.
const ProcessNameMax = 40

// ProcessName is a local process's name as it is kept: trimmed, 1 to 40
// characters, each a letter, a digit, a space, "-" or "_", and not "all".
func ProcessName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := 0
	for _, r := range name {
		n++
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_' {
			return "", fmt.Errorf("%w: a name holds only letters, digits, spaces, - and _", ErrBadName)
		}
	}
	switch {
	case n == 0 || n > ProcessNameMax:
		return "", fmt.Errorf("%w: a name is 1 to %d characters", ErrBadName, ProcessNameMax)
	case strings.EqualFold(name, "all"):
		return "", fmt.Errorf("%w: \"all\" means every session", ErrBadName)
	}
	return name, nil
}

// Neighbour scopes (GET /v1/neighbours?scope=).
const (
	ScopeRepository = "repository" // the session's own checkout (the default)
	ScopeComputer   = "computer"   // and the live sessions of every other checkout here
	ScopeComputers  = "computers"  // and those of the user's other computers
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
	// Computers is, with scope "computers" only, each of the user's other
	// computers (My computers) and the live sessions on it, or why it did
	// not say.
	Computers []NeighbourComputer `json:"computers,omitempty"`
	// Processes is every local process (not an agent session) that posted
	// in the last day — to this checkout's sessions, or with scope
	// "computer" to any — by name; absent when none did.
	Processes []NeighbourProcess `json:"processes,omitempty"`
}

// NeighbourComputer is one of the user's other computers in a view.
type NeighbourComputer struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Sessions []Neighbour `json:"sessions"`
	// Error is why its sessions are not known: offline, an older Caprock,
	// or the switch turned off there.
	Error string `json:"error,omitempty"`
}

// TellOutcome is what became of a message to one neighbour.
type TellOutcome struct {
	MessageID int64  `json:"message_id"`
	To        string `json:"to"`
	Name      string `json:"name"`
	// Repository is the recipient's repository when it works in another
	// checkout than the sender (issue #1267).
	Repository string `json:"repository,omitempty"`
	// Computer is the user's other computer it runs on (amended 2026-12-30).
	Computer string `json:"computer,omitempty"`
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
	// TellAsProcess is a tell from a local process that is not a session,
	// under the name it gives (ProcessName already checked).
	TellAsProcess(ctx context.Context, name, to, text string) ([]TellOutcome, error)
	Inbox(ctx context.Context, session string) ([]NeighbourMessage, error)
	// ProcessInbox is what sessions left for a local process's name.
	ProcessInbox(ctx context.Context, name string) ([]NeighbourMessage, error)
	// Renamed is told of a session the user renamed, with the name its card
	// showed before and shows now: the session and its live neighbours are
	// told at their next hook (issue #1254).
	Renamed(ctx context.Context, id, was, now string)
}

// ErrNeighboursOff is every write's answer while the switch is off.
var ErrNeighboursOff = errors.New("turned off: Settings → Sessions in one repository lets sessions see and message each other")

// ErrNotANeighbour is a tell to a session that is not live in the sender's
// checkout, nor (by id, its start or its name) anywhere else on the computer.
var ErrNotANeighbour = errors.New("no live session matches")

// ErrAmbiguousSession is a tell whose `to` fits several sessions; the
// error names them, and nothing is sent.
var ErrAmbiguousSession = errors.New("more than one session matches")

// ErrBadMessage is a tell whose text cannot be sent (over the size limit).
var ErrBadMessage = errors.New("the message cannot be sent")

// ErrBadName is a local process's name that cannot be used (ProcessName).
var ErrBadName = errors.New("the name cannot be used")

// ErrNameTaken is a local process posting under the name of a live session.
var ErrNameTaken = errors.New("a live session has this name")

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
	case "", ScopeRepository, ScopeComputer, ScopeComputers:
	default:
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("scope is %q, %q or %q", ScopeRepository, ScopeComputer, ScopeComputers))
		return
	}
	v, err := s.d.Neighbours.View(r.Context(), session, dir, q.Get("q"), scope)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleNeighbourTell serves POST /v1/neighbours/tell {from | from_name,
// to, text}: from a session by its id, or from a local process that is not
// a session under the name it gives (ADR-123, amended 2026-12-13).
func (s *Server) handleNeighbourTell(w http.ResponseWriter, r *http.Request) {
	if s.d.Neighbours == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("neighbours are not available"))
		return
	}
	var in struct {
		From     string `json:"from"`
		FromName string `json:"from_name"`
		To       string `json:"to"`
		Text     string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("parse body: %w", err))
		return
	}
	from, fromName := strings.TrimSpace(in.From), strings.TrimSpace(in.FromName)
	if (from == "") == (fromName == "") {
		s.failCode(w, http.StatusBadRequest, errors.New("one of from (a session) or from_name (a local process) is required, not both"))
		return
	}
	if strings.TrimSpace(in.To) == "" || strings.TrimSpace(in.Text) == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("to and text are required"))
		return
	}
	var out []TellOutcome
	var err error
	if fromName != "" {
		if fromName, err = ProcessName(fromName); err != nil {
			s.failCode(w, http.StatusBadRequest, err)
			return
		}
		out, err = s.d.Neighbours.TellAsProcess(r.Context(), fromName, strings.TrimSpace(in.To), in.Text)
	} else {
		out, err = s.d.Neighbours.Tell(r.Context(), from, strings.TrimSpace(in.To), in.Text)
	}
	switch {
	case errors.Is(err, ErrNeighboursOff), errors.Is(err, ErrNameTaken):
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

// handleNeighbourInbox serves POST /v1/neighbours/inbox {session | name}:
// the messages waiting for a session, or for a local process's name,
// marked delivered (hence a POST).
func (s *Server) handleNeighbourInbox(w http.ResponseWriter, r *http.Request) {
	if s.d.Neighbours == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("neighbours are not available"))
		return
	}
	var in struct {
		Session string `json:"session"`
		Name    string `json:"name"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in)
	session, name := strings.TrimSpace(in.Session), strings.TrimSpace(in.Name)
	if err != nil || (session == "") == (name == "") {
		s.failCode(w, http.StatusBadRequest, errors.New("one of session or name (a local process) is required"))
		return
	}
	var out []NeighbourMessage
	if name != "" {
		if name, err = ProcessName(name); err != nil {
			s.failCode(w, http.StatusBadRequest, err)
			return
		}
		out, err = s.d.Neighbours.ProcessInbox(r.Context(), name)
	} else {
		out, err = s.d.Neighbours.Inbox(r.Context(), session)
	}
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
