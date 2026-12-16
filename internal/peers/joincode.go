package peers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/remote"
)

// Join codes (ADR-108, amended 2026-12-15): Add a computer by a short code.
//
// The new computer shows a code (CodeDesk, POST /v1/machines/join-code) and
// waits at its relay under the identity the code's nameplate names
// (remote.CodeKeys). The computer the user works on, given the code (SendCode,
// POST /v1/machines/add-by-code), dials that identity and the two run a PAKE
// with the code's password through it:
//
//   - POST /v1/code/pake {v: 1, a} → {b, confirm, sid}: a is the typing
//     side's CPace message, b the answer, confirm the showing side's proof of
//     the key. Every exchange counts; after CodeTries the code is burned.
//   - POST /v1/code/key {sid, confirm, sealed} → {name}: confirm is the
//     typing side's proof (a wrong one counts as a wrong try), sealed the
//     join key it made and its name under the exchange's key. The showing
//     side then joins with that key as `caprock join` does (CodeOptions.Use).
//
// The typing side sends the sealed key only after the showing side's confirm
// checks, so a party that does not know the password — the relay included —
// learns nothing but whether one guess was right. The code, the password and
// the keys derived from them are in no log, event or file.
//
// Either side may host (amended 2026-12-16: one *Connect a computer* screen
// on both, showing this computer's code and taking the other's). A typing
// side that can join as well says so in its first message (r: 1); a showing
// side that can host answers with its standing, sealed (stand). The typing
// side then decides with ChooseHost, and either
//
//   - hosts, as above: POST /v1/code/key with the sealed key; or
//   - joins: POST /v1/code/give {sid, confirm, stand} → {sealed, name}: its
//     confirm, its own standing sealed, and back the showing side's join key
//     and name sealed under the exchange's key; the typing side then joins
//     with it as `caprock join` does; or
//   - stops: POST /v1/code/end {sid, confirm, notice} — the two cannot be
//     connected this way (already connected, or each to others); the notice,
//     sealed, is shown on both screens and the code keeps waiting, the try
//     not counted as wrong.
//
// A side that does not say r: 1, or answers no stand, is a Caprock from
// before: the typing side hosts, as it always did.

// CodeTTL is how long a code is shown: as long as a join key works.
const CodeTTL = JoinTTL

// CodeTries is how many exchanges one code takes: the right one is the
// first, normally; a third wrong one burns it.
const CodeTries = 3

// codeSessionTTL bounds the wait between an exchange and its key.
const codeSessionTTL = time.Minute

// codeRoutePath is all a code's rendezvous answers.
const codeRoutePath = "/v1/code/"

// codeVersion is the exchange's version; another is refused with 400.
const codeVersion = 1

// CodeOptions configure the new computer's side.
type CodeOptions struct {
	// Relay is where the code waits: this computer's own relay, the hosted
	// one unless the owner chose another.
	Relay   func() string
	Name    string
	Log     *slog.Logger
	Base    context.Context
	TTL     time.Duration
	Version string
	// Use joins with the key a code delivered, as POST /v1/join does. It is
	// called once per code, in the background, bounded by ctx.
	Use func(ctx context.Context, key string) (Joined, error)
	// UseWait bounds Use; two minutes when zero.
	UseWait time.Duration
	// Standing is how this computer stands now (CodeStanding; Join is filled
	// in by the desk from the shown code). Nil: this desk never hosts, and
	// answers as a Caprock before 2026-12-16 did.
	Standing func() CodeStanding
	// Linked says whether the computer with relay id is linked with this
	// one already, either way.
	Linked func(id string) bool
	// Host makes a join key for the computer that typed the code, when this
	// one hosts: with the plan the user ticked here.
	Host func() (string, error)
}

// CodeStanding is what each side of a code tells the other, sealed under
// the exchange's key, so the two agree which one hosts (ChooseHost).
type CodeStanding struct {
	// ID is its relay id (remote.HostID), which every link to it names.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Reaches counts the computers it reaches (GET /v1/machines).
	Reaches int `json:"reaches"`
	// ReachedBy counts the computers that reach it, allowed there.
	ReachedBy int `json:"reached_by"`
	// Hub names one computer that reaches it, when one does.
	Hub string `json:"hub,omitempty"`
	// Join says its user chose to join another computer with it (the first
	// open's *I use Caprock on another computer*).
	Join bool `json:"join,omitempty"`
}

func (s CodeStanding) linked() bool { return s.Reaches > 0 || s.ReachedBy > 0 }

// ErrCodeRoles is two computers that cannot be connected by a code the way
// they stand; the error says why in one sentence.
var ErrCodeRoles = errors.New("these two computers cannot be connected this way")

type roleError struct{ msg string }

func (e *roleError) Error() string        { return e.msg }
func (e *roleError) Is(target error) bool { return target == ErrCodeRoles }

// ChooseHost is the rule that decides which of two computers hosts — makes
// the join key and reaches the other — whichever typed the code:
//
//  1. Two computers already linked with each other: stop.
//  2. Both linked with others: stop; one of them is disconnected first.
//  3. One linked with others: it hosts if it reaches computers; if it only is
//     reached, stop and name the computer that reaches it, where the new one
//     is to be connected from.
//  4. Neither linked: the one whose user said it joins another (the first
//     open's *I use Caprock on another computer*) does not host.
//  5. Otherwise the computer that shows the code hosts.
func ChooseHost(typed, shown CodeStanding, linked bool) (typedHosts bool, err error) {
	if linked {
		return false, &roleError{"these two computers are already connected"}
	}
	tl, sl := typed.linked(), shown.linked()
	switch {
	case tl && sl:
		return false, &roleError{"both computers are already connected to others: disconnect one of them first, then connect again"}
	case tl || sl:
		x := shown
		if tl {
			x = typed
		}
		if x.Reaches > 0 {
			return tl, nil
		}
		name, hub := x.Name, x.Hub
		if name == "" {
			name = "the other computer"
		}
		if hub == "" {
			hub = "the computer it is connected to"
		}
		return false, &roleError{fmt.Sprintf("%s is connected to %s: connect the new computer from %s", name, hub, hub)}
	case typed.Join != shown.Join:
		return shown.Join, nil
	}
	return false, nil
}

// CodeState is GET /v1/machines/join-code.
type CodeState struct {
	// State is none, waiting, joining (a computer proved the code and
	// handed over its key, or this one typed another's code and joins it),
	// joined, hosted (a computer proved the code and was handed this one's
	// key: GET /v1/machines/join-key follows it), expired or failed.
	State string `json:"state"`
	// Join echoes that the code was shown to join another computer.
	Join bool `json:"join,omitempty"`
	// Notice is why the last exchange stopped without linking, in one
	// sentence (ErrCodeRoles); the code keeps waiting.
	Notice string `json:"notice,omitempty"`
	// Code is the code to show, while it waits. Answered only on this
	// computer's loopback, where it is on the screen anyway.
	Code string `json:"code,omitempty"`
	// ExpiresAt is unix milliseconds, this computer's clock.
	ExpiresAt   int64  `json:"expires_at,omitempty"`
	Relay       string `json:"relay,omitempty"`
	RelayStatus string `json:"relay_status,omitempty"`
	// Wrong counts the exchanges that ended without the right code.
	Wrong int `json:"wrong,omitempty"`
	// From is the name the other computer gave once the code matched.
	From string `json:"from,omitempty"`
	// Joined is what the join did, once it did.
	Joined *Joined `json:"joined,omitempty"`
	Error  string  `json:"error,omitempty"`
}

// CodeDesk holds the code this computer shows, if any.
type CodeDesk struct {
	opt CodeOptions
	log *slog.Logger

	mu  sync.Mutex
	cur *shownCode
}

type shownCode struct {
	code     remote.JoinCode
	expires  time.Time
	relay    string
	host     *remote.Host
	stop     context.CancelFunc
	runs     int
	wrong    int
	sessions map[string]codeSession
	state    string
	from     string
	joined   *Joined
	err      string
	join     bool
	notice   string
}

// CodeHosted is a code whose computer was handed this one's join key.
const CodeHosted = "hosted"

type codeSession struct {
	secrets remote.CodeSecrets
	at      time.Time
	// roles: the typing side said it can join as well (r: 1).
	roles bool
}

// NewCodeDesk makes the desk; nothing is dialled until New.
func NewCodeDesk(opt CodeOptions) *CodeDesk {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.Base == nil {
		opt.Base = context.Background()
	}
	if opt.TTL <= 0 {
		opt.TTL = CodeTTL
	}
	if opt.UseWait <= 0 {
		opt.UseWait = 2 * time.Minute
	}
	return &CodeDesk{opt: opt, log: opt.Log}
}

// New makes a code, replacing any shown one, and starts waiting for it.
func (d *CodeDesk) New() (CodeState, error) { return d.NewFor(false) }

// NewFor is New, join saying the user chose to join another computer with
// this one (ChooseHost's rule 4).
func (d *CodeDesk) NewFor(join bool) (CodeState, error) {
	c, err := remote.MakeJoinCode()
	if err != nil {
		return CodeState{}, err
	}
	return d.show(c, join)
}

// WantsJoin says the shown code was shown to join another computer.
func (d *CodeDesk) WantsJoin() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cur != nil && d.cur.join
}

// Adopt is the typing side's join (ChooseHost chose the other side to
// host): any code shown here is withdrawn, and this desk follows the join
// with key, as it follows one a code delivered.
func (d *CodeDesk) Adopt(from, key string) CodeState {
	k := &shownCode{state: JoinJoining, from: cleanName(from), stop: func() {}, sessions: map[string]codeSession{}}
	d.mu.Lock()
	if old := d.cur; old != nil {
		k.join = old.join
		old.stop()
	}
	d.cur = k
	d.mu.Unlock()
	go d.use(k, key)
	return d.State()
}

// show starts waiting for c.
func (d *CodeDesk) show(c remote.JoinCode, join bool) (CodeState, error) {
	relay := remote.DefaultRelay
	if d.opt.Relay != nil && d.opt.Relay() != "" {
		relay = d.opt.Relay()
	}
	if err := remote.CheckRelayURL(relay); err != nil {
		return CodeState{}, err
	}
	k := &shownCode{code: c, expires: time.Now().Add(d.opt.TTL), relay: relay, state: JoinWaiting, join: join, sessions: map[string]codeSession{}}
	ctx, stop := context.WithDeadline(d.opt.Base, k.expires)
	k.stop = stop
	// No name and no version: the channel a nameplate names is one the relay
	// can read, so it is told nothing about this computer.
	k.host = remote.NewHost(remote.Options{
		Relay:  relay,
		Keys:   remote.CodeKeys(c.Nameplate),
		Local:  "http://code.invalid",
		Log:    d.log,
		Client: remote.HandlerClient(d.handler(k)),
	})
	d.mu.Lock()
	if old := d.cur; old != nil {
		old.stop()
	}
	d.cur = k
	d.mu.Unlock()
	go k.host.Run(ctx)
	go func() {
		<-ctx.Done()
		d.mu.Lock()
		if k.state == JoinWaiting {
			if time.Now().Before(k.expires) {
				k.state = JoinNone // withdrawn, or the daemon stopping
			} else {
				k.state = JoinExpired
			}
		}
		d.mu.Unlock()
	}()
	d.log.Info("a join code is shown", "component", "peers", "relay", relay, "expires_in", d.opt.TTL.Round(time.Second).String())
	return d.State(), nil
}

// State is how the shown code stands.
func (d *CodeDesk) State() CodeState {
	d.mu.Lock()
	defer d.mu.Unlock()
	k := d.cur
	if k == nil {
		return CodeState{State: JoinNone}
	}
	st := CodeState{State: k.state, Join: k.join, Notice: k.notice, Relay: k.relay, Wrong: k.wrong, From: k.from, Joined: k.joined, Error: k.err}
	if k.state == JoinWaiting && !time.Now().Before(k.expires) {
		st.State = JoinExpired
	}
	if st.State == JoinNone {
		return CodeState{State: JoinNone}
	}
	if st.State == JoinWaiting {
		st.Code = k.code.String()
		st.ExpiresAt = k.expires.UnixMilli()
		hs := k.host.State()
		st.RelayStatus = hs.Status
		if hs.Error != "" && hs.Status != "online" {
			st.Error = hs.Error
		}
	}
	return st
}

// Withdraw stops showing the code: it stops working at once.
func (d *CodeDesk) Withdraw() {
	d.mu.Lock()
	k := d.cur
	d.cur = nil
	d.mu.Unlock()
	if k != nil {
		k.stop()
	}
}

// Close is Withdraw, for the daemon's shutdown.
func (d *CodeDesk) Close() { d.Withdraw() }

// burnLocked ends a code after too many wrong tries. The rendezvous hangs up
// a moment later, so the try that burned it hears its refusal.
func (d *CodeDesk) burnLocked(k *shownCode) {
	k.state, k.err = JoinFailed, "the code was typed wrong too many times: show a new one"
	k.sessions = map[string]codeSession{}
	time.AfterFunc(joinBurnGrace, k.stop)
	d.log.Info("a join code was burned by wrong tries", "component", "peers", "wrong", k.wrong)
}

// open reports whether k still takes exchanges.
func (d *CodeDesk) openLocked(k *shownCode) bool {
	return d.cur == k && k.state == JoinWaiting && time.Now().Before(k.expires)
}

type codeRequest struct {
	V int    `json:"v,omitempty"`
	A string `json:"a,omitempty"`
	// R is 1 from a typing side that can join as well as host.
	R       int    `json:"r,omitempty"`
	SID     string `json:"sid,omitempty"`
	Confirm string `json:"confirm,omitempty"`
	Sealed  string `json:"sealed,omitempty"`
	// Stand is the typing side's standing (give), Notice why it stopped
	// (end): each sealed under the exchange's key for its purpose.
	Stand  string `json:"stand,omitempty"`
	Notice string `json:"notice,omitempty"`
}

// codePayload is what the sealed message holds.
type codePayload struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

const codeGone = "that code no longer works: show a new one on the new computer"

// olderTyper is a code typed by a Caprock from before 2026-12-16 on a
// computer that links others already (ChooseHost: it must host).
const olderTyper = "the computer that showed the code links others already, so it has to add the other one: update Caprock on the computer that typed the code, or use a key"

// handler is everything a code's rendezvous answers.
func (d *CodeDesk) handler(k *shownCode) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, codeRoutePath) {
			joinAnswer(w, http.StatusNotFound, map[string]string{"error": "a code's rendezvous answers nothing else"})
			return
		}
		var req codeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
			joinAnswer(w, http.StatusBadRequest, map[string]string{"error": "send JSON"})
			return
		}
		switch strings.TrimPrefix(r.URL.Path, codeRoutePath) {
		case "pake":
			d.pake(w, k, req)
		case "key":
			d.key(w, k, req)
		case "give":
			d.give(w, k, req)
		case "end":
			d.end(w, k, req)
		default:
			joinAnswer(w, http.StatusNotFound, map[string]string{"error": "a code's rendezvous answers nothing else"})
		}
	})
}

// pake answers one exchange. Each counts against the code, whatever follows.
func (d *CodeDesk) pake(w http.ResponseWriter, k *shownCode, req codeRequest) {
	if req.V != codeVersion {
		joinAnswer(w, http.StatusBadRequest, map[string]string{"error": "this computer's Caprock speaks another version of codes: update Caprock on both, or use a key instead"})
		return
	}
	msg, err := base64.RawURLEncoding.DecodeString(req.A)
	if err != nil {
		joinAnswer(w, http.StatusBadRequest, map[string]string{"error": "not an exchange"})
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.openLocked(k) {
		joinAnswer(w, http.StatusGone, map[string]string{"error": codeGone})
		return
	}
	// An exchange left without its key was a wrong one.
	for id := range k.sessions {
		delete(k.sessions, id)
		k.wrong++
	}
	if k.wrong >= CodeTries || k.runs >= CodeTries {
		d.burnLocked(k)
		joinAnswer(w, http.StatusGone, map[string]string{"error": k.err})
		return
	}
	k.runs++
	answer, secrets, err := remote.AnswerCode(k.code, msg)
	if err != nil {
		k.wrong++
		if k.wrong >= CodeTries {
			d.burnLocked(k)
		}
		joinAnswer(w, http.StatusBadRequest, map[string]string{"error": "not an exchange"})
		return
	}
	sid := make([]byte, 16)
	_, _ = rand.Read(sid)
	id := hex.EncodeToString(sid)
	k.sessions[id] = codeSession{secrets: secrets, at: time.Now(), roles: req.R == 1}
	out := map[string]string{
		"b":       base64.RawURLEncoding.EncodeToString(answer),
		"confirm": base64.RawURLEncoding.EncodeToString(secrets.ConfirmShown[:]),
		"sid":     id,
	}
	// A typing side that can join as well is told how this one stands,
	// sealed: only a party that knew the password opens it.
	if req.R == 1 && d.opt.Standing != nil && d.opt.Host != nil {
		mine := d.opt.Standing()
		mine.Join = k.join
		plain, _ := json.Marshal(mine)
		if sealed, err := remote.SealCodeFor(secrets, remote.CodePurposeShownStanding, plain); err == nil {
			out["stand"] = base64.RawURLEncoding.EncodeToString(sealed)
		}
	}
	joinAnswer(w, http.StatusOK, out)
}

// session takes the exchange req names and checks the typing side's
// confirmation: ok is false when the answer was written (gone, or a wrong
// try counted). The caller holds d.mu and keeps it.
func (d *CodeDesk) sessionLocked(w http.ResponseWriter, k *shownCode, req codeRequest) (codeSession, bool) {
	confirm, _ := base64.RawURLEncoding.DecodeString(req.Confirm)
	if !d.openLocked(k) {
		joinAnswer(w, http.StatusGone, map[string]string{"error": codeGone})
		return codeSession{}, false
	}
	s, ok := k.sessions[req.SID]
	delete(k.sessions, req.SID)
	if !ok || time.Since(s.at) > codeSessionTTL {
		if ok {
			k.wrong++
		}
		if k.wrong >= CodeTries {
			d.burnLocked(k)
		}
		joinAnswer(w, http.StatusGone, map[string]string{"error": "that exchange is over: type the code again"})
		return codeSession{}, false
	}
	if !remote.SameConfirm(confirm, s.secrets.ConfirmTyped[:]) {
		k.wrong++
		if k.wrong >= CodeTries {
			d.burnLocked(k)
		}
		joinAnswer(w, http.StatusForbidden, map[string]string{"error": "the code did not match"})
		return codeSession{}, false
	}
	return s, true
}

// give hands this computer's join key to the computer that typed the code,
// once it proved the code and the rule says this one hosts.
func (d *CodeDesk) give(w http.ResponseWriter, k *shownCode, req codeRequest) {
	d.mu.Lock()
	s, ok := d.sessionLocked(w, k, req)
	if !ok {
		d.mu.Unlock()
		return
	}
	if d.opt.Standing == nil || d.opt.Host == nil {
		d.mu.Unlock()
		joinAnswer(w, http.StatusNotImplemented, map[string]string{"error": "this computer cannot hand out a key"})
		return
	}
	join := k.join
	d.mu.Unlock()
	var theirs CodeStanding
	sealed, _ := base64.RawURLEncoding.DecodeString(req.Stand)
	plain, err := remote.OpenCodeFor(s.secrets, remote.CodePurposeTypedStanding, sealed)
	if err == nil {
		err = json.Unmarshal(plain, &theirs)
	}
	if err != nil {
		joinAnswer(w, http.StatusBadRequest, map[string]string{"error": "the other computer sent something this Caprock cannot read: update Caprock on both, or use a key instead"})
		return
	}
	mine := d.opt.Standing()
	mine.Join = join
	linked := d.opt.Linked != nil && d.opt.Linked(theirs.ID)
	typedHosts, err := ChooseHost(theirs, mine, linked)
	if err == nil && typedHosts {
		err = &roleError{"the other computer is the one to host: type its code here instead"}
	}
	if err != nil {
		d.mu.Lock()
		if d.cur == k {
			k.notice = err.Error()
			k.runs-- // proved, so not a guess
		}
		d.mu.Unlock()
		joinAnswer(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	key, err := d.opt.Host()
	if err != nil {
		joinAnswer(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	out, _ := json.Marshal(codePayload{Key: key, Name: d.opt.Name})
	box, err := remote.SealCodeFor(s.secrets, remote.CodePurposeGive, out)
	if err != nil {
		joinAnswer(w, http.StatusInternalServerError, map[string]string{"error": "could not seal the key"})
		return
	}
	d.mu.Lock()
	if d.cur == k {
		k.state, k.from, k.notice = CodeHosted, cleanName(theirs.Name), ""
		k.sessions = map[string]codeSession{}
	}
	d.mu.Unlock()
	d.log.Info("a join code matched; this computer handed its key to the one that typed it", "component", "peers", "to", cleanName(theirs.Name))
	joinAnswer(w, http.StatusOK, map[string]string{"sealed": base64.RawURLEncoding.EncodeToString(box), "name": d.opt.Name})
	time.AfterFunc(joinBurnGrace, k.stop)
}

// end is a typing side that proved the code but found the two cannot be
// connected this way: the try is not a wrong one, the code keeps waiting,
// and its screen says why.
func (d *CodeDesk) end(w http.ResponseWriter, k *shownCode, req codeRequest) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, ok := d.sessionLocked(w, k, req)
	if !ok {
		return
	}
	sealed, _ := base64.RawURLEncoding.DecodeString(req.Notice)
	if plain, err := remote.OpenCodeFor(s.secrets, remote.CodePurposeNotice, sealed); err == nil && len(plain) <= 400 {
		k.notice = string(plain)
	}
	// Proved, so not a guess: the exchange is given back.
	k.runs--
	joinAnswer(w, http.StatusOK, map[string]bool{"ended": true})
}

// key takes the sealed join key, once the typing side proved the code.
func (d *CodeDesk) key(w http.ResponseWriter, k *shownCode, req codeRequest) {
	sealed, _ := base64.RawURLEncoding.DecodeString(req.Sealed)
	d.mu.Lock()
	s, ok := d.sessionLocked(w, k, req)
	if !ok {
		d.mu.Unlock()
		return
	}
	// A typing side from before 2026-12-16 can only host. When this computer
	// is the one to host (it is linked with others), it is not joined to that
	// one: its user is told to update it, or to add it from here with a key.
	if !s.roles && d.opt.Standing != nil {
		if mine := d.opt.Standing(); mine.linked() {
			k.notice = olderTyper
			k.runs-- // proved, so not a guess
			d.mu.Unlock()
			joinAnswer(w, http.StatusConflict, map[string]string{"error": olderTyper})
			return
		}
	}
	plain, err := remote.OpenCode(s.secrets, sealed)
	var p codePayload
	if err == nil {
		err = json.Unmarshal(plain, &p)
	}
	if err == nil {
		_, err = remote.ParseJoinKey(p.Key)
	}
	if err != nil {
		k.state, k.err = JoinFailed, "the other computer sent something this Caprock cannot read: update Caprock on both, or use a key instead"
		time.AfterFunc(joinBurnGrace, k.stop)
		d.mu.Unlock()
		joinAnswer(w, http.StatusBadRequest, map[string]string{"error": k.err})
		return
	}
	k.state, k.from, k.notice = JoinJoining, cleanName(p.Name), ""
	k.sessions = map[string]codeSession{}
	d.mu.Unlock()
	d.log.Info("a join code matched; joining with the key it carried", "component", "peers", "from", k.from)
	joinAnswer(w, http.StatusOK, map[string]string{"name": d.opt.Name})
	// The code is spent: its rendezvous hangs up once the answer is out, and
	// the join runs on the key's own channel.
	time.AfterFunc(joinBurnGrace, k.stop)
	go d.use(k, p.Key)
}

// use joins with the delivered key and keeps how it went.
func (d *CodeDesk) use(k *shownCode, key string) {
	var (
		j   Joined
		err = errors.New("this computer cannot join with a key")
	)
	if d.opt.Use != nil {
		ctx, cancel := context.WithTimeout(d.opt.Base, d.opt.UseWait)
		j, err = d.opt.Use(ctx, key)
		cancel()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err != nil {
		k.state, k.err = JoinFailed, err.Error()
		d.log.Info("joining with a code's key failed", "component", "peers", "err", err)
		return
	}
	j.Link = ""
	k.state, k.joined = JoinJoined, &j
	d.log.Info("joined another computer with a code", "component", "peers", "controller_name", j.ControllerName, "steps", len(j.Steps))
}

// Typing the code, on the computer the user works on.

// Errors a code tells apart.
var (
	// ErrCodeGone is a code no computer shows at its relay: mistyped
	// nameplate, expired, used, withdrawn, that computer off — or a Caprock
	// there too old to show codes.
	ErrCodeGone = errors.New("no computer is showing that code now: check it on the new computer's screen. If Caprock there is older, use a key instead")
	// ErrCodeMismatch is a code whose password did not match.
	ErrCodeMismatch = errors.New("that code did not match: check it on the new computer's screen and type it again")
	// ErrCodeSpent is a code the new computer no longer takes.
	ErrCodeSpent = errors.New("that code no longer works: show a new one on the new computer")
)

// CodeSendOptions are what typing a code needs of the daemon it runs in.
type CodeSendOptions struct {
	// Relays are tried in order, the next only when the code is not found at
	// one or it cannot be reached: the daemon passes its own relay, then the
	// hosted one, since a new computer shows its code at its own relay, the
	// hosted one until its owner chose another.
	Relays []string
	// Name is what this computer calls itself to the new one.
	Name string
	// Key makes the join key the new computer will use, once the code
	// matched; Withdraw withdraws it when it could not be handed over.
	Key      func() (string, error)
	Withdraw func()
	// Standing is how this computer stands; with it, this side offers to
	// join as well and the two choose with ChooseHost. Nil: it only hosts,
	// as before 2026-12-16.
	Standing func() CodeStanding
	// Linked says whether the computer with relay id is linked with this
	// one already, either way.
	Linked func(id string) bool
	// HTTPClient dials the relay; nil is the default.
	HTTPClient *http.Client
	Log        *slog.Logger
}

// The directions a code can link two computers in (CodeSent.Direction).
const (
	// CodeHost: this computer handed the other its join key, and reaches it.
	CodeHost = "host"
	// CodeJoin: the other computer handed this one its key (Key); this one
	// joins it with that key, and is reached from there.
	CodeJoin = "join"
)

// CodeSent is what typing a code did.
type CodeSent struct {
	// Name is what the other computer calls itself.
	Name string `json:"name"`
	// Relay is where it was found.
	Relay string `json:"relay"`
	// Direction is CodeHost or CodeJoin.
	Direction string `json:"direction"`
	// Key is the join key the other computer handed over (CodeJoin): never
	// written anywhere, used once by the caller.
	Key string `json:"-"`
}

// SendCode finds the computer showing raw, proves the code to it, and hands
// it a fresh join key sealed under the exchange's key.
func SendCode(ctx context.Context, raw string, opt CodeSendOptions) (CodeSent, error) {
	code, err := remote.ParseJoinCode(raw)
	if err != nil {
		return CodeSent{}, err
	}
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	relays := []string{}
	for _, r := range opt.Relays {
		if r == "" || remote.CheckRelayURL(r) != nil {
			continue
		}
		dup := false
		for _, x := range relays {
			dup = dup || x == r
		}
		if !dup {
			relays = append(relays, r)
		}
	}
	var unreachable error
	for _, relay := range relays {
		sent, err := sendCodeAt(ctx, code, relay, opt)
		switch {
		case err == nil:
			return sent, nil
		case errors.Is(err, ErrCodeGone):
			continue
		case errors.Is(err, remote.ErrRelayUnreachable):
			if unreachable == nil {
				unreachable = err
			}
			continue
		}
		return sent, err
	}
	if unreachable != nil {
		return CodeSent{}, unreachable
	}
	return CodeSent{}, ErrCodeGone
}

func sendCodeAt(ctx context.Context, code remote.JoinCode, relay string, opt CodeSendOptions) (CodeSent, error) {
	c, err := remote.NewClient(remote.ClientOptions{Target: code.Target(relay), Log: opt.Log, HTTPClient: opt.HTTPClient})
	if err != nil {
		return CodeSent{}, err
	}
	defer c.Close()
	msg, start, err := remote.StartCode(code)
	if err != nil {
		return CodeSent{}, err
	}
	var ans struct {
		B       string `json:"b"`
		Confirm string `json:"confirm"`
		SID     string `json:"sid"`
		Stand   string `json:"stand"`
	}
	first := codeRequest{V: codeVersion, A: base64.RawURLEncoding.EncodeToString(msg)}
	if opt.Standing != nil {
		first.R = 1
	}
	if err := codeCall(ctx, c, "pake", first, &ans); err != nil {
		return CodeSent{}, err
	}
	b, err1 := base64.RawURLEncoding.DecodeString(ans.B)
	confirm, err2 := base64.RawURLEncoding.DecodeString(ans.Confirm)
	if err1 != nil || err2 != nil {
		return CodeSent{}, errors.New("the new computer's answer is not one this Caprock reads: update Caprock on both, or use a key instead")
	}
	s, err := start.Finish(b)
	if err != nil || !remote.SameConfirm(confirm, s.ConfirmShown[:]) {
		// Tell it the exchange failed, so its screen counts the wrong try at
		// once. Nothing is sealed, and no key is made.
		var zero [32]byte
		_ = codeCall(ctx, c, "key", codeRequest{SID: ans.SID, Confirm: base64.RawURLEncoding.EncodeToString(zero[:])}, &struct{}{})
		return CodeSent{}, ErrCodeMismatch
	}
	// The other side told how it stands: the two choose who hosts. No
	// standing is a Caprock from before, and this side hosts as it did.
	if ans.Stand != "" && opt.Standing != nil {
		typedHosts, err := chooseWith(s, ans.Stand, opt)
		if err != nil {
			box, _ := remote.SealCodeFor(s, remote.CodePurposeNotice, []byte(err.Error()))
			_ = codeCall(ctx, c, "end", codeRequest{
				SID:     ans.SID,
				Confirm: base64.RawURLEncoding.EncodeToString(s.ConfirmTyped[:]),
				Notice:  base64.RawURLEncoding.EncodeToString(box),
			}, &struct{}{})
			return CodeSent{}, err
		}
		if !typedHosts {
			return takeKey(ctx, c, s, ans.SID, relay, opt)
		}
	}
	// Only now, with the other side proved, is a join key made for it.
	key, err := opt.Key()
	if err != nil {
		var zero [32]byte
		_ = codeCall(ctx, c, "key", codeRequest{SID: ans.SID, Confirm: base64.RawURLEncoding.EncodeToString(zero[:])}, &struct{}{})
		return CodeSent{}, err
	}
	withdraw := func() {
		if opt.Withdraw != nil {
			opt.Withdraw()
		}
	}
	plain, _ := json.Marshal(codePayload{Key: key, Name: opt.Name})
	sealed, err := remote.SealCode(s, plain)
	if err != nil {
		withdraw()
		return CodeSent{}, err
	}
	var got struct {
		Name string `json:"name"`
	}
	if err := codeCall(ctx, c, "key", codeRequest{
		SID:     ans.SID,
		Confirm: base64.RawURLEncoding.EncodeToString(s.ConfirmTyped[:]),
		Sealed:  base64.RawURLEncoding.EncodeToString(sealed),
	}, &got); err != nil {
		withdraw()
		if errors.Is(err, ErrCodeGone) {
			// It was there a moment ago: it hung up, or the relay dropped it.
			return CodeSent{}, ErrCodeSpent
		}
		return CodeSent{}, err
	}
	return CodeSent{Name: cleanName(got.Name), Relay: relay, Direction: CodeHost}, nil
}

// chooseWith opens the showing side's standing and applies ChooseHost.
func chooseWith(s remote.CodeSecrets, stand string, opt CodeSendOptions) (bool, error) {
	var theirs CodeStanding
	sealed, _ := base64.RawURLEncoding.DecodeString(stand)
	plain, err := remote.OpenCodeFor(s, remote.CodePurposeShownStanding, sealed)
	if err == nil {
		err = json.Unmarshal(plain, &theirs)
	}
	if err != nil {
		return false, errors.New("the other computer's answer is not one this Caprock reads: update Caprock on both, or use a key instead")
	}
	linked := opt.Linked != nil && opt.Linked(theirs.ID)
	return ChooseHost(opt.Standing(), theirs, linked)
}

// takeKey is the typing side joining: it proves the code with its own
// standing, and is handed the showing side's join key.
func takeKey(ctx context.Context, c *remote.Client, s remote.CodeSecrets, sid, relay string, opt CodeSendOptions) (CodeSent, error) {
	plain, _ := json.Marshal(opt.Standing())
	box, err := remote.SealCodeFor(s, remote.CodePurposeTypedStanding, plain)
	if err != nil {
		return CodeSent{}, err
	}
	var got struct {
		Sealed string `json:"sealed"`
	}
	if err := codeCall(ctx, c, "give", codeRequest{
		SID:     sid,
		Confirm: base64.RawURLEncoding.EncodeToString(s.ConfirmTyped[:]),
		Stand:   base64.RawURLEncoding.EncodeToString(box),
	}, &got); err != nil {
		if errors.Is(err, ErrCodeGone) {
			return CodeSent{}, ErrCodeSpent
		}
		return CodeSent{}, err
	}
	sealed, _ := base64.RawURLEncoding.DecodeString(got.Sealed)
	open, err := remote.OpenCodeFor(s, remote.CodePurposeGive, sealed)
	var p codePayload
	if err == nil {
		err = json.Unmarshal(open, &p)
	}
	if err == nil {
		_, err = remote.ParseJoinKey(p.Key)
	}
	if err != nil {
		return CodeSent{}, errors.New("the other computer sent something this Caprock cannot read: update Caprock on both, or use a key instead")
	}
	return CodeSent{Name: cleanName(p.Name), Relay: relay, Direction: CodeJoin, Key: p.Key}, nil
}

// spentError is a code the new computer refused as spent, in its words.
type spentError struct{ why string }

func (e *spentError) Error() string        { return e.why }
func (e *spentError) Is(target error) bool { return target == ErrCodeSpent }

// codeCall is one POST to a code's rendezvous.
func codeCall(ctx context.Context, c *remote.Client, route string, body codeRequest, out any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://code"+codeRoutePath+route, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.RoundTrip(req)
	if err != nil {
		if errors.Is(err, remote.ErrMachineOffline) {
			return ErrCodeGone
		}
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		switch res.StatusCode {
		case http.StatusForbidden:
			return ErrCodeMismatch
		case http.StatusConflict:
			if e.Error != "" {
				return &roleError{e.Error}
			}
		case http.StatusGone:
			if e.Error == "" {
				return ErrCodeSpent
			}
			return &spentError{why: e.Error}
		case http.StatusNotFound:
			// Something answered at the nameplate that is not a code's
			// rendezvous.
			return ErrCodeGone
		}
		if e.Error == "" {
			e.Error = fmt.Sprintf("it answered %d", res.StatusCode)
		}
		return errors.New(e.Error)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("the new computer's answer is not one this Caprock reads: update Caprock on both, or use a key instead")
	}
	return nil
}
