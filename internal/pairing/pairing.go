// Package pairing lets a second device — a tablet, a phone — reach a daemon
// that is otherwise bound to loopback.
//
// It is the store behind LAN access (ADR-029): `caprock up --lan` or the
// Settings screen's Connect a phone opens a second listener, internal/api's gate checks
// every request from the network against the tokens kept here, and the status
// screen issues codes and lists devices. It was built and tested before that
// feature, because it is the part that decides who gets in.
//
// A token makes a device a reader, not the owner — unless the owner, at the
// machine, gives that one device the controller role (ADR-034): afterwards,
// or when showing the code, by leaving *This phone can type and start agents*
// ticked (the code then carries the role, NewCodeAs). What each role
// may do is decided in internal/api (pairedDeviceRoutes, controllerRoutes), not
// here: this package answers "which device is this, and which role did the
// owner give it", never "what may it do".
//
// The rule that shapes everything here is rule 4: all data stays on the
// machine. Nothing in this package reaches the network, registers a name, or
// opens a tunnel. What it does is narrower: when the user explicitly turns it
// on, the daemon also listens on the machine's LAN address, and a device on
// that same network can connect after proving it knows a code the user read
// off their own screen.
//
// That is a real reduction in safety and it is stated plainly rather than
// smoothed over. Bound to loopback, nothing outside the machine can connect at
// all. Bound to the LAN, everything on that network can *try* — the guest on
// the home wifi, the stranger in the coworking space. So:
//
//   - It is off until switched on, never a default, never remembered across a
//     daemon that was started without it.
//   - A device proves itself once with a short code the user reads aloud or
//     scans, and is issued a long random token it keeps.
//   - Codes are single-use and expire in minutes. A device token does not.
//   - Every paired device is listed, with when it was last seen, and can be
//     revoked one by one.
//
// Codes are short because a person has to type them on a tablet. Short means
// guessable, so the code is useless after one use or five minutes, whichever
// comes first, and repeated wrong guesses burn it. The device token that
// replaces it is full length.
package pairing

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// CodeTTL is how long a pairing code stays usable. Long enough to walk to the
// other device, short enough that a code left on screen is not a standing
// invitation.
const CodeTTL = 5 * time.Minute

// MaxAttempts is how many wrong guesses a code survives. A six-digit code has
// a million values, and this makes brute force pointless while leaving room
// for a person mistyping twice.
const MaxAttempts = 5

// Errors callers distinguish. Everything else is a bug.
var (
	// ErrNoCode means no code is outstanding: either none was issued, or the
	// last one was used or expired.
	ErrNoCode = errors.New("no pairing code is active")
	// ErrBadCode means the code did not match. The caller must not say
	// whether the code was wrong or expired — that is one bit an attacker
	// would otherwise get for free.
	ErrBadCode = errors.New("that code is not valid")
	// ErrUnknownDevice means the token does not belong to a paired device,
	// which is also what a revoked device gets.
	ErrUnknownDevice = errors.New("this device is not paired")
)

// The roles a paired device can hold (ADR-034).
//
// A device is paired as a viewer and stays one until the owner, on the machine
// Caprock runs on, makes it a controller. An empty Role is a viewer: every
// devices.json written before roles existed reads as "viewer", which is what
// those devices were.
const (
	// RoleViewer reads figures and nothing else (ADR-029).
	RoleViewer = "viewer"
	// RoleController may also start sessions in known projects, type into the
	// sessions Caprock started, stop them, and answer task approvals.
	RoleController = "controller"
)

// How a device last reached the machine. Recorded by internal/api's gate on
// every request, so the owner's list can say which phones work off the home
// Wi-Fi and which do not (owner, 2026-10-14: his phone was paired on the
// Wi-Fi address minutes before he turned on access from anywhere, kept that
// link, and nothing told him why it went dead on mobile data). Empty means
// not seen since this was recorded.
const (
	// ViaLAN is the network listener, from an ordinary private address: the
	// same Wi-Fi only.
	ViaLAN = "lan"
	// ViaTailscale is the network listener, from a Tailscale address: anywhere
	// Tailscale is on.
	ViaTailscale = "tailscale"
	// ViaRelay is access from anywhere through the relay (ADR-058).
	ViaRelay = "relay"
)

// The kinds of paired device (ADR-067). A phone or a tablet is the default and
// is stored without a kind; a computer — another Caprock daemon that reaches
// this one through the relay — is KindMachine. The kind is the owner's choice
// when showing the code (NewCodeFor), never the redeeming device's: a device
// cannot call itself a computer to get a computer's rights, exactly as it
// cannot name its own role.
const (
	// KindPhone is a phone, a tablet or a browser: ADR-034's limits.
	KindPhone = ""
	// KindMachine is another computer's Caprock: full controller scope, but
	// only after the owner allows it by name on this machine (Pending).
	KindMachine = "machine"
	// KindPerson is another person's Caprock, linked for Talks (ADR-110):
	// role RoleTalk, which reaches internal/api's personRoutes and nothing
	// else. Only a Talks invitation makes one (NewCodeForKeyKind), and its
	// token is bound to that person's relay key from the start.
	KindPerson = "person"
)

// RoleTalk is a person's role (ADR-110): deliver Talk envelopes, read their
// delivery state. Never a role the owner sets (ValidRole refuses it), and
// never one a person device can be moved out of: SetRole refuses one.
const RoleTalk = "talk"

// ValidRole reports whether r names a role a device may be given.
func ValidRole(r string) bool { return r == RoleViewer || r == RoleController }

// roleOf is the role a stored device holds, with "" read as a viewer.
func roleOf(d *Device) string {
	if d.Kind == KindPerson {
		return RoleTalk
	}
	if d.Role == RoleController && !d.Pending {
		return RoleController
	}
	return RoleViewer
}

// Device is one thing that has been let in.
type Device struct {
	// ID identifies the device in the UI and for revocation. Not a secret.
	ID string `json:"id"`
	// Name is what the user sees: taken from the browser, so "iPad" or
	// "Android tablet" rather than anything the device asserts about itself.
	Name string `json:"name"`
	// Token is what the device presents on every request. Never sent to the
	// UI after the moment of pairing.
	Token string `json:"token"`
	// PairedAt and LastSeen are unix milliseconds.
	PairedAt int64 `json:"paired_at"`
	LastSeen int64 `json:"last_seen"`
	// Role is RoleViewer or RoleController; empty reads as a viewer. Set only
	// by the owner on loopback, never by the device: by SetRole, or by the
	// code the owner issued (NewCodeAs), which carries the role it pairs as.
	Role string `json:"role,omitempty"`
	// Via is how the device last reached the machine: ViaLAN, ViaTailscale,
	// ViaRelay, or empty when not seen since it was first recorded.
	Via string `json:"via,omitempty"`
	// App says the device last reported running as the installed app
	// (display-mode standalone, or Chrome's record that it is installed).
	// A label for the owner's checklist, never an authorisation.
	App bool `json:"app,omitempty"`
	// Kind is KindPhone (empty) or KindMachine, from the code it redeemed.
	Kind string `json:"kind,omitempty"`
	// Pending is a computer that redeemed a code and waits for the owner to
	// allow it by name (ADR-067). Until then its token reaches nothing but
	// GET /v1/pair/me, and it holds no role (roleOf reads it as a viewer).
	Pending bool `json:"pending,omitempty"`
	// Key is the relay key (remote.HostID) a computer's token is bound to:
	// the key its channel proved on the first request that carried a proof
	// (ADR-067, Phase 4). Set once, by HoldKey; from then the token works on
	// no channel that proved another key or none. Empty for a phone, and for
	// a computer whose Caprock predates the proof.
	Key string `json:"key,omitempty"`
	// By is the device that introduced this computer here (NewCodeForKeyBy),
	// empty for one the owner let in on this machine. Removing that device
	// removes this one too, so no computer outlives its own removal through
	// one it brought.
	By string `json:"by,omitempty"`
	// Computers says this phone may be let into the user's other computers
	// through this one: their tick here (SetComputers).
	Computers bool `json:"computers,omitempty"`
	// Ref is a phone's id on the computer that let it in (By), so that one
	// can take it back (RevokeRef).
	Ref string `json:"ref,omitempty"`
}

// Public is a Device without its token, for listing in the dashboard.
type Public struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	PairedAt int64  `json:"paired_at"`
	LastSeen int64  `json:"last_seen"`
	// Role is always set here: "viewer" or "controller", or "talk" for a
	// person (KindPerson, ADR-110).
	Role string `json:"role"`
	// Via is how it last reached the machine; see Device.Via.
	Via string `json:"via,omitempty"`
	// App is Device.App.
	App bool `json:"app,omitempty"`
	// Kind is Device.Kind: "machine" for a computer, absent for a phone.
	Kind string `json:"kind,omitempty"`
	// Pending is Device.Pending.
	Pending bool `json:"pending,omitempty"`
	// Bound says a computer's token is held to its own key (Device.Key).
	Bound bool `json:"bound,omitempty"`
	// Computers is Device.Computers.
	Computers bool `json:"computers,omitempty"`
	// Brought says another of the user's computers let this phone in.
	Brought bool `json:"brought,omitempty"`
}

// Store holds the pairing state. The zero value is not usable; call New.
type Store struct {
	// Now is injectable so expiry is testable without sleeping.
	Now func() time.Time

	mu       sync.Mutex
	code     string
	codeRole string // the role a device pairing with code gets
	codeKind string // the kind it pairs as: KindPhone or KindMachine
	// codeKey is the relay key a join's code pre-approves (NewCodeForKey):
	// only a computer whose channel proved it may redeem the code, and it is
	// allowed at once. Empty for every other code.
	codeKey  string
	codeBy   string // the device that asked for it (NewCodeForKeyBy)
	codeRef  string // the phone it was asked for (NewPhoneCodeBy)
	codeAt   time.Time
	attempts int
	devices  map[string]*Device // by token
}

// New returns an empty Store with no code and no devices.
func New() *Store {
	return &Store{Now: time.Now, devices: map[string]*Device{}}
}

// NewCode issues a fresh six-digit code, replacing any outstanding one.
//
// Replacing rather than refusing: a user who cannot find the code they were
// shown will press the button again, and the sensible reading of that is "the
// old one no longer counts", not "you already have one somewhere".
func (s *Store) NewCode() (string, error) {
	return s.NewCodeAs(RoleViewer)
}

// NewCodeAs issues a code that pairs a device with role: the owner's choice
// at the machine, made before the phone exists (ADR-034, amended
// 2026-10-14). The person showing the code is the person at the machine, so
// the decision is still theirs and still made there; the phone only carries
// it out by redeeming. An invalid role is a viewer.
func (s *Store) NewCodeAs(role string) (string, error) {
	return s.NewCodeFor(role, KindPhone)
}

// NewCodeFor issues a code that pairs a device of kind with role. A code for
// KindMachine pairs a computer (ADR-067): always as a controller, and pending
// until the owner allows it by name (Allow). An unknown kind is a phone.
func (s *Store) NewCodeFor(role, kind string) (string, error) {
	if !ValidRole(role) {
		role = RoleViewer
	}
	if kind != KindMachine {
		kind = KindPhone
	} else {
		role = RoleController
	}
	code, err := randomDigits(6)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.codeRole, s.codeKind, s.codeKey, s.codeBy, s.codeRef, s.codeAt, s.attempts = code, role, kind, "", "", "", s.Now(), 0
	return code, nil
}

// NewCodeForKey issues a code for a computer that is allowed the moment it
// redeems it — but only by the computer whose channel proves key (its relay
// id, remote.HostID), and by no other (ADR-108). It is what `caprock join`
// does on this machine: running it here, with the key the user carried from
// the computer they work on, is the owner's Allow for that one computer,
// given before it asks, exactly as `caprock machines allow` is after. The
// token it pairs is bound to key at once (Device.Key). A redeem that proves
// another key, or none, burns the code.
func (s *Store) NewCodeForKey(key string) (string, error) {
	return s.NewCodeForKeyKind(key, KindMachine)
}

// NewCodeForKeyBy is NewCodeForKey asked by a computer already allowed here,
// device by, for another of the owner's computers (ADR-067, amended
// 2026-12-29). The computer it pairs carries by (Device.By).
func (s *Store) NewCodeForKeyBy(key, by string) (string, error) {
	code, err := s.NewCodeForKey(key)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codeBy = by
	return code, nil
}

// NewPhoneCodeBy issues a code for a phone another of the user's computers,
// device by, lets in here: a controller, since only such a phone is let in.
// ref is the phone's id there. Redeeming it replaces the pairing the same
// phone had through the same computer, so asking again leaves no second row.
func (s *Store) NewPhoneCodeBy(by, ref string) (string, error) {
	if by == "" || ref == "" {
		return "", errors.New("a phone is let in by a computer, by its id there")
	}
	code, err := s.NewCodeFor(RoleController, KindPhone)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codeBy, s.codeRef = by, ref
	return code, nil
}

// NewCodeForKeyKind is NewCodeForKey for a device of kind: KindMachine (a
// join, ADR-108) or KindPerson (a Talks invitation, ADR-110), which pairs a
// person with RoleTalk, bound to key and allowed at once. Any other kind is
// KindMachine.
func (s *Store) NewCodeForKeyKind(key, kind string) (string, error) {
	if kind != KindPerson {
		kind = KindMachine
	}
	if key == "" {
		return "", errors.New("a join needs the key of the computer it lets in")
	}
	code, err := s.NewCodeFor(RoleController, KindMachine)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codeKey, s.codeKind = key, kind
	if kind == KindPerson {
		s.codeRole = RoleTalk
	}
	return code, nil
}

// CodeKind is the kind the outstanding code pairs as — KindMachine for a
// computer, KindPhone (empty) otherwise and when there is no live code.
func (s *Store) CodeKind() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || s.Now().Sub(s.codeAt) > CodeTTL {
		return KindPhone
	}
	return s.codeKind
}

// CodeRole is the role the outstanding code pairs as, or "" when there is no
// live code.
func (s *Store) CodeRole() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || s.Now().Sub(s.codeAt) > CodeTTL {
		return ""
	}
	if s.codeRole == RoleController {
		return RoleController
	}
	return RoleViewer
}

// ClearCode withdraws the outstanding code, if any.
func (s *Store) ClearCode() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.codeKey, s.attempts = "", "", 0
}

// Code returns the outstanding code, or "" when there is none or it has
// expired.
//
// For showing the owner what to type into the other device — which is the only
// way pairing works — and for nothing else. It is never sent to anything but a
// loopback request, and never used to decide access: Redeem is what checks a
// code, in constant time, with the attempt counter behind it.
func (s *Store) Code() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || s.Now().Sub(s.codeAt) > CodeTTL {
		return ""
	}
	return s.code
}

// CodeActive reports whether a code is outstanding and still valid, and how
// long it has left. For showing a countdown, never for deciding access.
func (s *Store) CodeActive() (bool, time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" {
		return false, 0
	}
	left := CodeTTL - s.Now().Sub(s.codeAt)
	if left <= 0 {
		return false, 0
	}
	return true, left
}

// Redeem exchanges a pairing code for a device token.
//
// The comparison is constant-time. Six digits is small enough that timing a
// character-by-character compare is not far-fetched, and the cost of doing it
// properly is nothing.
func (s *Store) Redeem(code, name string) (*Device, error) {
	return s.RedeemFrom(code, name, "")
}

// RedeemFrom is Redeem for a request whose channel proved peer, its relay
// key (remote.PeerKey; "" for none). Only a code from NewCodeForKey looks at
// it: that code is redeemed by the key it names alone.
func (s *Store) RedeemFrom(code, name, peer string) (*Device, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.code == "" {
		return nil, ErrNoCode
	}
	if s.Now().Sub(s.codeAt) > CodeTTL {
		s.code, s.attempts = "", 0
		return nil, ErrNoCode
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(s.code)) != 1 {
		s.attempts++
		if s.attempts >= MaxAttempts {
			// Burn it. A code being guessed at is a code that must stop
			// existing, whether the guesser is an attacker or a person
			// reading the wrong screen.
			s.code, s.attempts = "", 0
		}
		return nil, ErrBadCode
	}
	if s.codeKey != "" && subtle.ConstantTimeCompare([]byte(peer), []byte(s.codeKey)) != 1 {
		// The right code from the wrong computer: it travelled to one
		// computer only, inside the join's encrypted channel, so this is
		// not a mistyping. Burned, and the join fails rather than letting
		// anyone else in pending.
		s.code, s.codeKey, s.attempts = "", "", 0
		return nil, ErrBadCode
	}

	tok, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	now := s.Now().UnixMilli()
	// The role the owner chose when issuing this code, on the machine; a
	// viewer unless they left *This phone can type and start agents* ticked.
	// The device never names its own role: knowing a code proves presence,
	// and the owner's tick is the intent (ADR-034, amended 2026-10-14).
	role := RoleViewer
	if s.codeRole == RoleController {
		role = RoleController
	}
	d := &Device{ID: id, Name: cleanName(name), Token: tok, PairedAt: now, LastSeen: now, Role: role}
	// A code for a computer pairs one that waits for the owner's Allow, by
	// its name, on this machine (ADR-067): knowing the code proves only that
	// someone saw it.
	if s.codeKind == KindMachine {
		d.Kind, d.Pending = KindMachine, true
	}
	if s.codeKind == KindPerson && s.codeKey != "" {
		// A Talks invitation (ADR-110): the narrowest role, never pending.
		d.Kind, d.Role = KindPerson, RoleTalk
	}
	if s.codeKey != "" {
		// A join's code (NewCodeForKey): the owner allowed exactly this
		// computer here before it asked, and its token is held to its key
		// from the first request.
		d.Pending, d.Key, d.By = false, s.codeKey, s.codeBy
	}
	if s.codeRef != "" {
		s.revokeRefLocked(s.codeBy, s.codeRef)
		d.By, d.Ref = s.codeBy, s.codeRef
	}
	s.devices[tok] = d
	// Single use: the code is spent whether or not another device is waiting.
	s.code, s.codeKind, s.codeKey, s.codeRef, s.attempts = "", KindPhone, "", "", 0
	cp := *d
	return &cp, nil
}

// Check validates a device token and records that the device was seen.
//
// It returns a copy: the role can change under a request in flight (the owner
// revokes control while the phone is typing), and a pointer into the store
// would be read without the lock. A caller that needs the role *now* — a
// terminal socket that stays open for an hour — asks again.
func (s *Store) Check(token string) (*Device, error) {
	d, _, err := s.CheckVia(token, "")
	return d, err
}

// CheckVia is Check that also records how the device reached the machine
// (ViaLAN, ViaTailscale, ViaRelay). An empty via records nothing: a request
// whose route cannot be told apart keeps what was known. changed reports that
// the recorded route is new, so the caller can save the guest list — which it
// does not do for LastSeen, as that changes on every request.
func (s *Store) CheckVia(token, via string) (dev *Device, changed bool, err error) {
	if token == "" {
		return nil, false, ErrUnknownDevice
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[token]
	if !ok {
		return nil, false, ErrUnknownDevice
	}
	d.LastSeen = s.Now().UnixMilli()
	if via != "" && d.Via != via {
		d.Via, changed = via, true
	}
	cp := *d
	cp.Role = roleOf(d)
	return &cp, changed, nil
}

// HoldKey holds the token of a computer to the key its channel proved (key,
// "" for none): the first key it is seen with binds it, and from then only
// that key is ok. bound reports a new binding, so the caller saves the guest
// list. A token never bound and seen with no key is ok: a computer from
// before the proof, which this cannot tell from anything else.
func (s *Store) HoldKey(token, key string) (ok, bound bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, found := s.devices[token]
	if !found {
		return false, false
	}
	switch {
	case d.Key == "" && key == "":
		return true, false
	case d.Key == "":
		d.Key = key
		return true, true
	}
	return subtle.ConstantTimeCompare([]byte(d.Key), []byte(key)) == 1, false
}

// RoleOf is the current role of the device holding token, or "" when the
// token is unknown or revoked. It does not touch LastSeen: it is asked once
// per keystroke on an open terminal, which is not the device being seen again.
func (s *Store) RoleOf(token string) string {
	if token == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[token]
	if !ok {
		return ""
	}
	return roleOf(d)
}

// SetApp records whether the device holding token runs as the installed app.
// changed reports a new value, so the caller can save the guest list.
func (s *Store) SetApp(token string, on bool) (changed bool) {
	if token == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[token]
	if !ok || d.App == on {
		return false
	}
	d.App = on
	return true
}

// SetRole gives one device, by id, a role. It reports false when there is no
// such device or the role is not one ValidRole accepts. Takes effect on that
// device's next request, and on its next keystroke into an open terminal.
func (s *Store) SetRole(id, role string) bool {
	if !ValidRole(role) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.ID == id {
			if d.Kind == KindPerson {
				// A person is never a viewer or a controller here (ADR-110).
				return false
			}
			d.Role = role
			if role != RoleController {
				d.Computers = false
			}
			return true
		}
	}
	return false
}

// SetComputers sets whether phone id may be let into the user's other
// computers. False when it is no phone paired here by the user, or may not
// control sessions here.
func (s *Store) SetComputers(id string, on bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.ID == id && d.Kind == KindPhone && d.Ref == "" && (!on || d.Role == RoleController) {
			d.Computers = on
			return true
		}
	}
	return false
}

// RevokeRef removes the phone computer by let in here as ref, and answers how
// many rows went.
func (s *Store) RevokeRef(by, ref string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if by != "" && s.codeBy == by && s.codeRef == ref {
		s.code, s.codeBy, s.codeRef, s.attempts = "", "", "", 0
	}
	return s.revokeRefLocked(by, ref)
}

func (s *Store) revokeRefLocked(by, ref string) int {
	n := 0
	for _, d := range s.devices {
		if by != "" && ref != "" && d.By == by && d.Ref == ref && s.revokeLocked(d.ID) {
			n++
		}
	}
	return n
}

// Devices lists what is paired, without tokens, oldest first.
func (s *Store) Devices() []Public {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Public, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, Public{ID: d.ID, Name: d.Name, PairedAt: d.PairedAt, LastSeen: d.LastSeen, Role: roleOf(d), Via: d.Via, App: d.App, Kind: d.Kind, Pending: d.Pending, Bound: d.Key != "", Computers: d.Computers, Brought: d.Ref != ""})
	}
	// Stable order so the list does not shuffle between polls.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].PairedAt < out[j-1].PairedAt; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// Allow lets a pending computer in, by id: the owner's Allow on this machine
// (ADR-067) — the button, the prompt of `caprock pair --computer`, or
// `caprock machines allow` over SSH. It reports false when there is no such
// device or it is not waiting.
func (s *Store) Allow(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.ID == id && d.Pending {
			d.Pending, d.Role = false, RoleController
			return true
		}
	}
	return false
}

// Revoke removes one device by id. Its token stops working immediately.
func (s *Store) Revoke(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revokeLocked(id)
}

// revokeLocked removes device id, everything it introduced here (Device.By),
// and a code it asked for that is still live.
func (s *Store) revokeLocked(id string) bool {
	if id == "" {
		return false
	}
	found := false
	for tok, d := range s.devices {
		if d.ID == id {
			delete(s.devices, tok)
			found = true
		}
	}
	if !found {
		return false
	}
	if s.codeBy == id {
		s.code, s.codeKey, s.codeBy, s.codeRef, s.attempts = "", "", "", "", 0
	}
	for _, d := range s.devices {
		if d.By == id {
			s.revokeLocked(d.ID)
		}
	}
	return true
}

// RevokeKey removes the computers whose token is bound to key and answers
// their ids.
func (s *Store) RevokeKey(key string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for _, d := range s.devices {
		if key != "" && d.Key == key && d.Kind == KindMachine {
			ids = append(ids, d.ID)
		}
	}
	for _, id := range ids {
		s.revokeLocked(id)
	}
	return ids
}

// RevokeAll unpairs everything. What the user reaches for when they no longer
// trust the network they are on.
func (s *Store) RevokeAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.devices)
	s.devices = map[string]*Device{}
	s.code, s.attempts = "", 0
	return n
}

// Load restores devices from disk at start-up. Codes are deliberately not
// persisted: an outstanding code must not survive a restart.
func (s *Store) Load(ds []Device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.devices = make(map[string]*Device, len(ds))
	for i := range ds {
		d := ds[i]
		if d.Token == "" {
			continue
		}
		s.devices[d.Token] = &d
	}
}

// Snapshot returns every device, tokens included, for persisting.
func (s *Store) Snapshot() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Device, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, *d)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].PairedAt < out[j-1].PairedAt; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// cleanName keeps a device label short and free of anything that would be
// awkward on screen. The name comes from a request body, so it is untrusted
// text — it is shown, never interpreted.
func cleanName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if s == "" {
		return "a device"
	}
	if len([]rune(s)) > 40 {
		return string([]rune(s)[:40])
	}
	return s
}

// randomDigits returns n cryptographically random decimal digits.
//
// Rejection sampling rather than modulo: `b % 10` over bytes makes 0–5 more
// likely than 6–9, which is a real bias in a six-digit secret.
func randomDigits(n int) (string, error) {
	var sb strings.Builder
	buf := make([]byte, 1)
	for sb.Len() < n {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("generate code: %w", err)
		}
		if buf[0] >= 250 { // 250..255 would skew the distribution
			continue
		}
		sb.WriteByte('0' + buf[0]%10)
	}
	return sb.String(), nil
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
