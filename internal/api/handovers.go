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
// is delivered until the user approves it on a paired phone, which signs
// the approval (internal/handover) with a key made on the phone; only then
// is the task typed into the receiving session as the user's own input.
//
// Who may approve is the point of the feature. Everything on this computer
// runs as the user: an agent can read the data directory (runtime.json's
// token, devices.json's device tokens), curl loopback with any header, and
// drive the dashboard. So an approval is accepted only when
//
//   - it is signed by the Ed25519 key a phone enrolled, which never leaves
//     the phone (the daemon stores the public half only); and
//   - it reached the daemon from that phone: over the network from an
//     address that is not this computer's own, or through the relay channel,
//     whose replayed requests carry a mark (remote.Relayed) made with a
//     secret held in this process's memory alone. A request on loopback —
//     the dashboard, the desktop app, curl with a stolen device token and a
//     Via header — is never an approval, and never enrols a key.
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
	Task           string `json:"task"`
	TaskSHA256     string `json:"task_sha256"`
	Why            string `json:"why,omitempty"`
	// OwnerPrompt is the newest prompt the person typed into the asking
	// session when it asked: a hint for the decision, never proof (the
	// asking agent could have shaped the conversation around it).
	OwnerPrompt string `json:"owner_prompt,omitempty"`
	// Status is pending, approved, declined, expired or failed.
	Status    string `json:"status"`
	ExpiresAt int64  `json:"expires_at"`
	DecidedAt int64  `json:"decided_at,omitempty"`
	// ApprovedByOwner is true only for a hand-over whose approval signature
	// verifies under an enrolled phone's key, or that was approved under the
	// trust such an approval granted.
	ApprovedByOwner bool `json:"approved_by_owner"`
	// ApprovedVia is "phone" (signed on the phone) or "trust" (under the
	// hour's trust granted by hand-over TrustedBy).
	ApprovedVia string `json:"approved_via,omitempty"`
	// ApprovedOn names the phone that signed it.
	ApprovedOn  string `json:"approved_on,omitempty"`
	TrustUntil  int64  `json:"trust_until,omitempty"`
	TrustedBy   int64  `json:"trusted_by,omitempty"`
	DeliveredAt int64  `json:"delivered_at,omitempty"`
	Note        string `json:"note,omitempty"`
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
	// Here says what the asking screen may do: approve (a phone that
	// reached the daemon as one), and whether its key is enrolled.
	Here HandoverHere `json:"here"`
}

// HandoverHere is the asking screen's part in a hand-over.
type HandoverHere struct {
	CanApprove bool `json:"can_approve"`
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
	// Approve checks the signature under deviceID's key — enrolling
	// publicKey first when that device holds none — and delivers.
	Approve(ctx context.Context, id int64, deviceID, deviceName, publicKey, signature string, trustMinutes int) (Handover, error)
	Decline(ctx context.Context, id int64, by string) (Handover, error)
	Approvers(ctx context.Context) ([]HandoverApprover, error)
	ForgetApprover(ctx context.Context, deviceID string) (bool, error)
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
		return nil, "Approve on your phone: a hand-over carries your authority only when your paired phone signs it. Caprock on this computer can decline it, never approve it."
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
	dev, why := s.handoverPhone(r)
	v.Here = HandoverHere{CanApprove: dev != nil, Why: why}
	if dev != nil {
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

// handleHandover serves GET /v1/handovers/{id}: what verify_assignment
// answers from.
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

// handleHandoverApprove serves POST /v1/handovers/{id}/approve {public_key,
// signature, trust_minutes}: from a paired phone only (handoverPhone).
func (s *Server) handleHandoverApprove(w http.ResponseWriter, r *http.Request) {
	if s.d.Handovers == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("hand-overs are not available"))
		return
	}
	dev, why := s.handoverPhone(r)
	if dev == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "a hand-over is approved on your paired phone", "detail": why})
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
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("parse body: %w", err))
		return
	}
	h, err := s.d.Handovers.Approve(r.Context(), id, dev.ID, dev.Name, in.PublicKey, in.Signature, in.TrustMinutes)
	if err != nil {
		s.handoverFail(w, err)
		return
	}
	h.ApprovedOn = dev.Name
	writeJSON(w, http.StatusOK, h)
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
