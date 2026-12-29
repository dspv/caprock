package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/remote"
)

// Hand-overs (ADR-127): an agent session asks, through the MCP tool
// hand_over, to give another session a task on the user's behalf. Nothing
// is delivered until the user approves it — on a paired phone, which signs
// the approval (internal/handover) with a key made on the phone, or, since
// 2026-12-08, with one click on this computer's dashboard — or a standing
// rule the user set that way matches it; only then is the task typed into
// the receiving session as the user's own input.
//
// Who may approve is the point of the feature. A phone's approval is
// accepted only when
//
//   - it is signed by the Ed25519 key a phone enrolled, which never leaves
//     the phone (the daemon stores the public half only); and
//   - it reached the daemon from that phone: over the network from an
//     address that is not this computer's own, or through the relay channel,
//     whose replayed requests carry a mark (remote.Relayed) made with a
//     secret held in this process's memory alone. A request on loopback
//     carrying a device token never passes for the phone, and never enrols
//     a key.
//
// The computer's approval (amended 2026-12-08, the owner: approving every
// hand-over on the phone was too inconvenient) is accepted only from a
// browser-shaped, same-origin request of the dashboard on loopback
// (handoverComputer): Sec-Fetch-Site same-origin, a loopback Origin and
// Host, no device token, no bearer token, nothing forwarded. That keeps out
// the MCP server (a Go client: no browser marks, and its post allowlist
// does not name the route), the CLI and a plain curl, and any other web
// page (the CSRF guard). It cannot keep out an agent that runs shell
// commands and sets those headers itself or drives a browser — such an
// agent could already do the task itself (ADR-127's T2/T3), and the owner
// accepted that risk for one-click approval on the computer.
//
// Declining is open to the computer as well: a forged decline only fails
// safe. Plain tell_session messages are untouched by any of this and stay a
// colleague's note.

// Handover is one hand-over as the API shows it.
type Handover struct {
	ID             int64  `json:"id"`
	Ts             int64  `json:"ts"`
	From           string `json:"from"`
	FromName       string `json:"from_name"`
	FromRepository string `json:"from_repository,omitempty"`
	To             string `json:"to"`
	ToName         string `json:"to_name"`
	ToRepository   string `json:"to_repository,omitempty"`
	// Repository is the one both work in, when they share it (then the two
	// above are empty).
	Repository string `json:"repository,omitempty"`
	Task       string `json:"task"`
	TaskSHA256 string `json:"task_sha256"`
	Why        string `json:"why,omitempty"`
	// OwnerPrompt is the newest prompt the person typed into the asking
	// session when it asked: a hint for the decision, never proof (the
	// asking agent could have shaped the conversation around it).
	OwnerPrompt string `json:"owner_prompt,omitempty"`
	// Status is pending, approved, declined, expired or failed.
	Status    string `json:"status"`
	ExpiresAt int64  `json:"expires_at"`
	DecidedAt int64  `json:"decided_at,omitempty"`
	// ApprovedByOwner is true only for a hand-over the user approved: signed
	// under an enrolled phone's key, approved on the computer's dashboard,
	// under the hour's trust such an approval granted, or by a standing rule
	// the user set.
	ApprovedByOwner bool `json:"approved_by_owner"`
	// ApprovedVia is "phone" (signed on the phone), "computer" (one click on
	// the computer's dashboard), "trust" (under the hour's trust granted by
	// hand-over TrustedBy), "rule" (standing rule RuleID) or
	// "other_computer" (on the user's computer ApprovedOn, where the asking
	// session runs; amended 2026-12-30).
	ApprovedVia string `json:"approved_via,omitempty"`
	// ApprovedOn names the phone that signed it, or that computer.
	ApprovedOn  string `json:"approved_on,omitempty"`
	TrustUntil  int64  `json:"trust_until,omitempty"`
	TrustedBy   int64  `json:"trusted_by,omitempty"`
	RuleID      int64  `json:"rule_id,omitempty"`
	DeliveredAt int64  `json:"delivered_at,omitempty"`
	Note        string `json:"note,omitempty"`
	// What became of it after the decision (2026-12-24): DeliveredVia is
	// "typed" (at its prompt), "hook" (at its next step, beside its context)
	// or "queued" (waiting for its turn's end); TakenAt the receiver's first
	// step on it, TakenVia "step" or "verify" (it called verify_assignment);
	// FinishedAt the end of its turn on it, FinishedVia "turn" or "ended"
	// (its session ended), Outcome the last line it wrote then.
	DeliveredVia string `json:"delivered_via,omitempty"`
	TakenAt      int64  `json:"taken_at,omitempty"`
	TakenVia     string `json:"taken_via,omitempty"`
	FinishedAt   int64  `json:"finished_at,omitempty"`
	FinishedVia  string `json:"finished_via,omitempty"`
	Outcome      string `json:"outcome,omitempty"`
}

// HandoverRule is a standing rule: every hand-over from a session of
// FromRepository named FromName (any when "") to a session of ToRepository
// named ToName (any when "") is delivered at once.
type HandoverRule struct {
	ID int64 `json:"id"`
	// FromRepository is the repository's folder name; FromRepositoryPath
	// its root, which is what the rule matches.
	FromRepository     string `json:"from_repository"`
	FromRepositoryPath string `json:"from_repository_path"`
	FromName           string `json:"from_name,omitempty"`
	ToRepository       string `json:"to_repository"`
	ToRepositoryPath   string `json:"to_repository_path"`
	ToName             string `json:"to_name,omitempty"`
	CreatedAt          int64  `json:"created_at"`
	// CreatedVia is where the user approved the hand-over that set it:
	// "computer" or "phone".
	CreatedVia   string `json:"created_via"`
	FromHandover int64  `json:"from_handover,omitempty"`
	Uses         int64  `json:"uses"`
	LastUsedAt   int64  `json:"last_used_at,omitempty"`
}

// HandoverApproval is one press of Approve.
type HandoverApproval struct {
	// Computer is the dashboard on this computer (handoverComputer); else a
	// phone, with its device and signature.
	Computer   bool
	DeviceID   string
	DeviceName string
	PublicKey  string
	Signature  string
	// TrustMinutes is 0 or handover.TrustMinutes.
	TrustMinutes int
	// Always is "" or a standing rule to set (handover.AlwaysPair,
	// handover.AlwaysRepository); a phone's signature covers it.
	Always string
}

// HandoverApprover is a phone whose key approves hand-overs.
type HandoverApprover struct {
	DeviceID   string `json:"device_id"`
	Name       string `json:"name"`
	EnrolledAt int64  `json:"enrolled_at"`
	PublicKey  string `json:"-"`
}

// HandoversView answers GET /v1/handovers.
type HandoversView struct {
	Handovers []Handover         `json:"handovers"`
	Approvers []HandoverApprover `json:"approvers"`
	// Rules are the standing rules, oldest first.
	Rules []HandoverRule `json:"rules"`
	// Here says what the asking screen may do: approve (the computer's
	// dashboard, or a phone that reached the daemon as one), and whether a
	// phone's key is enrolled.
	Here HandoverHere `json:"here"`
}

// HandoverHere is the asking screen's part in a hand-over.
type HandoverHere struct {
	CanApprove bool `json:"can_approve"`
	// Via is how this screen approves: "computer" (one click) or "phone"
	// (signed).
	Via string `json:"via,omitempty"`
	// Why the screen cannot approve, in a sentence for the card.
	Why string `json:"why,omitempty"`
	// Enrolled says this phone's key is the one pinned for it.
	Enrolled bool `json:"enrolled"`
}

// HandoverController is what the routes need from the daemon.
type HandoverController interface {
	// Ask stores a pending hand-over from one live session to another
	// (resolved as tell_session resolves `to`), or approves it at once under
	// a trust still holding.
	Ask(ctx context.Context, from, to, task, why string) (Handover, error)
	// List is the hand-overs with status (all when ""), newest first.
	List(ctx context.Context, status string) ([]Handover, error)
	Get(ctx context.Context, id int64) (Handover, error)
	// Verified is the receiving session asking verify_assignment for its
	// hand-over: that takes a delivered one on, when nothing did before.
	// Any other session is ignored.
	Verified(ctx context.Context, id int64, session string)
	// Approve delivers: for a phone, once the signature verifies under its
	// device's key (enrolling PublicKey first when that device holds none);
	// for the computer's dashboard, at once — the route checked where the
	// press came from. A.Always also sets that standing rule.
	Approve(ctx context.Context, id int64, a HandoverApproval) (Handover, error)
	Decline(ctx context.Context, id int64, by string) (Handover, error)
	Approvers(ctx context.Context) ([]HandoverApprover, error)
	ForgetApprover(ctx context.Context, deviceID string) (bool, error)
	Rules(ctx context.Context) ([]HandoverRule, error)
	RemoveRule(ctx context.Context, id int64) (bool, error)
}

// Hand-over errors, each with its status.
var (
	ErrNoHandover        = errors.New("no such hand-over")
	ErrHandoverDecided   = errors.New("this hand-over was already decided")
	ErrHandoverSignature = errors.New("the approval's signature does not verify under this phone's key")
	ErrHandoverNotOwned  = errors.New("an assignment is typed in as the user's own input, which Caprock does only into a session it started")
	ErrHandoverTooMany   = errors.New("this session already has 3 hand-overs waiting for the user")
	ErrHandoverBad       = errors.New("the hand-over cannot be asked")
)

func (s *Server) handoverFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNoHandover), errors.Is(err, ErrNotANeighbour), errors.Is(err, ErrAmbiguousSession):
		s.failCode(w, http.StatusNotFound, err)
	case errors.Is(err, ErrHandoverDecided), errors.Is(err, ErrHandoverNotOwned), errors.Is(err, ErrNeighboursOff):
		s.failCode(w, http.StatusConflict, err)
	case errors.Is(err, ErrHandoverSignature):
		s.failCode(w, http.StatusForbidden, err)
	case errors.Is(err, ErrHandoverTooMany):
		s.failCode(w, http.StatusTooManyRequests, err)
	case errors.Is(err, ErrHandoverBad), errors.Is(err, ErrBadMessage):
		s.failCode(w, http.StatusBadRequest, err)
	default:
		s.fail(w, err)
	}
}

// handoverPhone is the paired phone a request truly came from, or why it
// is not one (ADR-127). Never a request from this computer: not loopback
// (unless the relay's own mark is on it), not a network request from one of
// this computer's own addresses, not a linked computer, not a viewer.
func (s *Server) handoverPhone(r *http.Request) (*pairing.Device, string) {
	dev := deviceFrom(r)
	if dev == nil {
		return nil, "not a paired phone"
	}
	if dev.Kind != pairing.KindPhone {
		return nil, "only a paired phone approves a hand-over, not another computer"
	}
	if dev.Role != pairing.RoleController || dev.Pending {
		return nil, "this phone can read Caprock, not control it; allow control for it on the computer first"
	}
	if fromLoopback(r) {
		if !remote.Relayed(r) {
			return nil, "this request came from the computer itself, not through the relay channel; approve on your phone"
		}
		return dev, ""
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip == nil || ownAddress(ip) {
		return nil, "this request came from the computer itself; approve on your phone"
	}
	return dev, ""
}

// handoverComputer reports whether r is the dashboard on this computer —
// the browser page or the desktop app's window — pressing Approve, or why
// it is not (amended 2026-12-08). Every mark it asks for is one a browser
// sets on a same-origin fetch and script on another page cannot: a
// loopback peer that nothing forwarded, a loopback Host, Sec-Fetch-Site
// same-origin and a loopback Origin; and none a dashboard never sends: no
// device token (a phone, or a token read from devices.json) and no bearer
// token (the CLI, or a script holding runtime.json's). The MCP server is a
// Go client — no Sec-Fetch-Site, no Origin — so it never passes, whatever
// path it posted to. A program that sets these headers itself passes; that
// is the risk ADR-127's amendment accepts for one click on the computer.
func handoverComputer(r *http.Request) (bool, string) {
	const not = "this request is not the Caprock dashboard on this computer"
	switch {
	case deviceFrom(r) != nil || deviceTokenOf(r) != "":
		return false, "a paired device approves as a phone, with its signature"
	case !isLocal(r):
		return false, not + ": it did not come from this computer itself"
	case r.Header.Get("Authorization") != "":
		return false, not + ": the dashboard sends no token (a script or the CLI does)"
	case r.Header.Get("Sec-Fetch-Site") != "same-origin" || !isLoopbackOrigin(r.Header.Get("Origin")) || !isLoopbackHost(r.Host):
		return false, not + ": it lacks a browser's same-origin marks, so no agent tool or script approves by it"
	}
	return true, ""
}

// ownAddresses caches this computer's interface addresses for a few
// seconds: a request from one of them is from this computer, whatever
// listener it reached.
var ownAddresses struct {
	mu   sync.Mutex
	at   time.Time
	list []net.IP
}

// ownAddressesOf is replaced in a test.
var ownAddressesOf = func() []net.IP {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			out = append(out, n.IP)
		}
	}
	return out
}

func ownAddress(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsUnspecified() {
		return true
	}
	ownAddresses.mu.Lock()
	if time.Since(ownAddresses.at) > 5*time.Second || ownAddresses.list == nil {
		ownAddresses.list, ownAddresses.at = ownAddressesOf(), time.Now()
	}
	list := ownAddresses.list
	ownAddresses.mu.Unlock()
	for _, o := range list {
		if o.Equal(ip) {
			return true
		}
	}
	return false
}

// deviceNames is each paired device's name by id.
func (s *Server) deviceNames() map[string]string {
	out := map[string]string{}
	if ps, _ := s.lanState(); ps != nil {
		for _, d := range ps.Devices() {
			out[d.ID] = d.Name
		}
	}
	return out
}

// handleHandovers serves GET /v1/handovers?status=.
func (s *Server) handleHandovers(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	switch status {
	case "", "pending", "approved", "declined", "expired", "failed":
	default:
		s.failCode(w, http.StatusBadRequest, errors.New("status is pending, approved, declined, expired or failed"))
		return
	}
	list, err := s.d.Handovers.List(r.Context(), status)
	if err != nil {
		s.fail(w, err)
		return
	}
	approvers, err := s.d.Handovers.Approvers(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	names := s.deviceNames()
	v := HandoversView{Handovers: list, Approvers: []HandoverApprover{}}
	for _, a := range approvers {
		// A key whose phone was unpaired approves nothing: the phone's token
		// is gone. Not listed.
		if n, ok := names[a.DeviceID]; ok {
			a.Name = n
			v.Approvers = append(v.Approvers, a)
		}
	}
	for i := range v.Handovers {
		if v.Handovers[i].ApprovedOn != "" {
			if n, ok := names[v.Handovers[i].ApprovedOn]; ok {
				v.Handovers[i].ApprovedOn = n
			}
		}
	}
	if rules, err := s.d.Handovers.Rules(r.Context()); err == nil {
		v.Rules = rules
	}
	if v.Rules == nil {
		v.Rules = []HandoverRule{}
	}
	// The computer's screen approves with one click: a read carries no Origin
	// (a browser sends none on a same-origin GET), so here it is enough that
	// the screen is on this computer; the press itself is checked in full.
	if deviceFrom(r) == nil && deviceTokenOf(r) == "" && isLocal(r) {
		v.Here = HandoverHere{CanApprove: true, Via: "computer"}
		writeJSON(w, http.StatusOK, v)
		return
	}
	dev, why := s.handoverPhone(r)
	v.Here = HandoverHere{CanApprove: dev != nil, Why: why}
	if dev != nil {
		v.Here.Via = "phone"
		for _, a := range v.Approvers {
			if a.DeviceID == dev.ID {
				v.Here.Enrolled = true
			}
		}
	}
	writeJSON(w, http.StatusOK, v)
}

func handoverID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// handleHandover serves GET /v1/handovers/{id}[?verifier=<session>]: what
// verify_assignment and hand_over_status answer from. verifier is the
// session asking verify_assignment, read only from this computer and never
// from a paired device: the receiver's call takes the hand-over on.
func (s *Server) handleHandover(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	id, ok := handoverID(r)
	if !ok {
		s.failCode(w, http.StatusNotFound, ErrNoHandover)
		return
	}
	if v := strings.TrimSpace(r.URL.Query().Get("verifier")); v != "" && deviceFrom(r) == nil && deviceTokenOf(r) == "" && isLocal(r) {
		s.d.Handovers.Verified(r.Context(), id, v)
	}
	h, err := s.d.Handovers.Get(r.Context(), id)
	if err != nil {
		s.handoverFail(w, err)
		return
	}
	if h.ApprovedOn != "" {
		if n, ok := s.deviceNames()[h.ApprovedOn]; ok {
			h.ApprovedOn = n
		}
	}
	writeJSON(w, http.StatusOK, h)
}

// handleHandoverAsk serves POST /v1/handovers {from, to, task, why?}: the
// MCP tool hand_over. It delivers nothing unless a trust holds.
func (s *Server) handleHandoverAsk(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
		Task string `json:"task"`
		Why  string `json:"why"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("parse body: %w", err))
		return
	}
	in.From, in.To = strings.TrimSpace(in.From), strings.TrimSpace(in.To)
	if in.From == "" || in.To == "" || strings.TrimSpace(in.Task) == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("from, to and task are required"))
		return
	}
	h, err := s.d.Handovers.Ask(r.Context(), in.From, in.To, in.Task, in.Why)
	if err != nil {
		s.handoverFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

// handoverApprover is who pressed Approve: a paired phone that reached the
// daemon as one (handoverPhone), or the dashboard on this computer
// (handoverComputer); otherwise why neither.
func (s *Server) handoverApprover(r *http.Request) (dev *pairing.Device, computer bool, why string) {
	if deviceFrom(r) != nil {
		dev, why = s.handoverPhone(r)
		return dev, false, why
	}
	computer, why = handoverComputer(r)
	return nil, computer, why
}

// handleHandoverApprove serves POST /v1/handovers/{id}/approve
// {public_key?, signature?, trust_minutes, always?}: from a paired phone,
// signed (handoverPhone), or from the dashboard on this computer, one click
// (handoverComputer). Never from an MCP tool, the CLI or a plain loopback
// request. `always` also sets a standing rule, which is therefore made only
// by the same human press.
func (s *Server) handleHandoverApprove(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	dev, computer, why := s.handoverApprover(r)
	if dev == nil && !computer {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "a hand-over is approved by you, on Caprock's dashboard on this computer or on your paired phone", "detail": why})
		return
	}
	id, ok := handoverID(r)
	if !ok {
		s.failCode(w, http.StatusNotFound, ErrNoHandover)
		return
	}
	var in struct {
		PublicKey    string `json:"public_key"`
		Signature    string `json:"signature"`
		TrustMinutes int    `json:"trust_minutes"`
		Always       string `json:"always"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("parse body: %w", err))
		return
	}
	a := HandoverApproval{Computer: computer, TrustMinutes: in.TrustMinutes, Always: strings.TrimSpace(in.Always)}
	if dev != nil {
		a.DeviceID, a.DeviceName, a.PublicKey, a.Signature = dev.ID, dev.Name, in.PublicKey, in.Signature
	}
	h, err := s.d.Handovers.Approve(r.Context(), id, a)
	if err != nil {
		s.handoverFail(w, err)
		return
	}
	if dev != nil {
		h.ApprovedOn = dev.Name
	}
	writeJSON(w, http.StatusOK, h)
}

// handleHandoverRuleRemove serves DELETE /v1/handovers/rules/{id}: on the
// computer, remove a standing rule; its hand-overs wait for the user again.
// Removing grants nothing (a forged removal only fails safe), but it is the
// computer's, as Settings is.
func (s *Server) handleHandoverRuleRemove(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a standing rule is removed on the computer Caprock runs on"))
		return
	}
	id, ok := handoverID(r)
	if !ok {
		s.failCode(w, http.StatusNotFound, errors.New("no such rule"))
		return
	}
	done, err := s.d.Handovers.RemoveRule(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !done {
		s.failCode(w, http.StatusNotFound, errors.New("no such rule"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleHandoverDecline serves POST /v1/handovers/{id}/decline: from the
// computer or a controlling phone. Declining needs no proof — a forged
// decline only fails safe.
func (s *Server) handleHandoverDecline(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	id, ok := handoverID(r)
	if !ok {
		s.failCode(w, http.StatusNotFound, ErrNoHandover)
		return
	}
	by := "computer"
	if d := deviceFrom(r); d != nil {
		by = d.ID
	}
	h, err := s.d.Handovers.Decline(r.Context(), id, by)
	if err != nil {
		s.handoverFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

// handleHandoverForget serves DELETE /v1/handovers/approvers/{device}: on
// the computer, forget a phone's key — a phone whose storage was cleared
// enrols a new key at its next Approve. Forgetting grants nothing: a key is
// enrolled only from the phone itself (handoverPhone).
func (s *Server) handleHandoverForget(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a phone's approval key is forgotten on the computer Caprock runs on"))
		return
	}
	ok, err := s.d.Handovers.ForgetApprover(r.Context(), r.PathValue("device"))
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		s.failCode(w, http.StatusNotFound, errors.New("that phone holds no approval key"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
