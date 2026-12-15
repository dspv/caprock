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
}

// CodeState is GET /v1/machines/join-code.
type CodeState struct {
	// State is none, waiting, joining (a computer proved the code and
	// handed over its key), joined, expired or failed.
	State string `json:"state"`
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
}

type codeSession struct {
	secrets remote.CodeSecrets
	at      time.Time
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
func (d *CodeDesk) New() (CodeState, error) {
	c, err := remote.MakeJoinCode()
	if err != nil {
		return CodeState{}, err
	}
	return d.show(c)
}

// show starts waiting for c.
func (d *CodeDesk) show(c remote.JoinCode) (CodeState, error) {
	relay := remote.DefaultRelay
	if d.opt.Relay != nil && d.opt.Relay() != "" {
		relay = d.opt.Relay()
	}
	if err := remote.CheckRelayURL(relay); err != nil {
		return CodeState{}, err
	}
	k := &shownCode{code: c, expires: time.Now().Add(d.opt.TTL), relay: relay, state: JoinWaiting, sessions: map[string]codeSession{}}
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
	st := CodeState{State: k.state, Relay: k.relay, Wrong: k.wrong, From: k.from, Joined: k.joined, Error: k.err}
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
	V       int    `json:"v,omitempty"`
	A       string `json:"a,omitempty"`
	SID     string `json:"sid,omitempty"`
	Confirm string `json:"confirm,omitempty"`
	Sealed  string `json:"sealed,omitempty"`
}

// codePayload is what the sealed message holds.
type codePayload struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

const codeGone = "that code no longer works: show a new one on the new computer"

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
	k.sessions[id] = codeSession{secrets: secrets, at: time.Now()}
	joinAnswer(w, http.StatusOK, map[string]string{
		"b":       base64.RawURLEncoding.EncodeToString(answer),
		"confirm": base64.RawURLEncoding.EncodeToString(secrets.ConfirmShown[:]),
		"sid":     id,
	})
}

// key takes the sealed join key, once the typing side proved the code.
func (d *CodeDesk) key(w http.ResponseWriter, k *shownCode, req codeRequest) {
	confirm, _ := base64.RawURLEncoding.DecodeString(req.Confirm)
	sealed, _ := base64.RawURLEncoding.DecodeString(req.Sealed)
	d.mu.Lock()
	if !d.openLocked(k) {
		d.mu.Unlock()
		joinAnswer(w, http.StatusGone, map[string]string{"error": codeGone})
		return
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
		d.mu.Unlock()
		joinAnswer(w, http.StatusGone, map[string]string{"error": "that exchange is over: type the code again"})
		return
	}
	if !remote.SameConfirm(confirm, s.secrets.ConfirmTyped[:]) {
		k.wrong++
		if k.wrong >= CodeTries {
			d.burnLocked(k)
		}
		d.mu.Unlock()
		joinAnswer(w, http.StatusForbidden, map[string]string{"error": "the code did not match"})
		return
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
	k.state, k.from = JoinJoining, cleanName(p.Name)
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
	// HTTPClient dials the relay; nil is the default.
	HTTPClient *http.Client
	Log        *slog.Logger
}

// CodeSent is what typing a code did.
type CodeSent struct {
	// Name is what the new computer calls itself.
	Name string `json:"name"`
	// Relay is where it was found.
	Relay string `json:"relay"`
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
	}
	if err := codeCall(ctx, c, "pake", codeRequest{V: codeVersion, A: base64.RawURLEncoding.EncodeToString(msg)}, &ans); err != nil {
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
	return CodeSent{Name: cleanName(got.Name), Relay: relay}, nil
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
