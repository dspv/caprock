package peers

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/remote"
)

// Join keys, the issuing side (ADR-108): Add with a key on the computer the
// user works on. One key is open at a time. While it is, this machine waits
// at its relay under an identity made for that key alone (remote.MakeJoinKey)
// and answers two routes, and nothing else, to whoever dials it there:
//
//   - POST /v1/join/hello {secret, name}: the secret checks against the hash
//     kept here; the answer is this machine's relay key (the one every
//     channel to a computer proves) and its name, so the new computer can
//     mint a code that pre-approves this machine and no other — and, for a
//     key made with a plan (ADR-108 amended 2026-12-10), the plan's steps,
//     so `caprock join` there can wait for them and print each.
//   - POST /v1/join/link {secret, link}: the new computer's pairing link
//     with that code. This machine pairs with it as `caprock machines add`
//     does (Manager.Pair); the key is spent once that succeeds.
//
// Only a hash of the secret is kept, in memory: the key itself is shown
// once, in the answer that made it, and is in no log, event or file. After
// JoinTTL, JoinTries wrong secrets, a join, or Withdraw, the rendezvous is
// hung up and its keys are dropped.

// JoinTTL is how long a join key works: long enough to install Caprock on
// the new computer first.
const JoinTTL = 15 * time.Minute

// ServerJoinTTL is how long a key made by New server works (ADR-108 amended
// by ADR-109): it waits inside a setup script while the user signs up at a
// provider, picks a server and the server boots and installs its tools, and
// an expired key in a server's user data cannot be replaced without SSH.
const ServerJoinTTL = 60 * time.Minute

// JoinTries is how many wrong secrets burn a key.
const JoinTries = 5

// joinBurnGrace is how long a burned key's rendezvous stays connected,
// refusing everything, so the try that burned it hears its refusal.
const joinBurnGrace = 2 * time.Second

// The states of a join key (JoinState.State).
const (
	JoinNone      = "none"      // no key was made, or it was withdrawn
	JoinWaiting   = "waiting"   // open, nobody has used it yet
	JoinJoining   = "joining"   // a computer proved the secret and is linking
	JoinJoined    = "joined"    // linked: Machine says which computer
	JoinExpired   = "expired"   // JoinTTL passed unused
	JoinFailed    = "failed"    // burned by wrong secrets, or the link failed
	joinRoutePath = "/v1/join/" // the rendezvous answers nothing else
)

// JoinOptions configure the join desk.
type JoinOptions struct {
	// Relay is where the rendezvous waits: this machine's own relay, the
	// one access from anywhere uses (Settings → Use on your phone).
	Relay func() string
	// Controller is this machine's relay key, remote.HostID of the key its
	// channels prove (Options.Identity); "" refuses to make a key, since the
	// new computer could pre-approve nothing.
	Controller func() string
	Name       string
	Version    string
	Log        *slog.Logger
	// Pair links the computer a link names: Manager.Pair.
	Pair func(ctx context.Context, link string) (Status, error)
	// Base bounds every rendezvous: the daemon's life.
	Base context.Context
	// TTL overrides JoinTTL, and ServerTTL ServerJoinTTL, for tests — and
	// for a Talks invitation's desk (ADR-110), whose keys live a day.
	TTL       time.Duration
	ServerTTL time.Duration
	// Back makes a link symmetric (a Talks invitation, ADR-110): after Pair
	// links the other side, Back mints this side's own pairing link with a
	// code that pre-approves proven — the relay key the other side's
	// rendezvous channel proved — and the link's answer carries it, so the
	// other side pairs back. With Back set, a link is paired only when it
	// names the very key its channel proved.
	Back func(ctx context.Context, proven string) (string, error)
	// Joined is told, once, that a key made with a plan (NewPlanned) has
	// linked computer st, with the plan and its steps: the daemon drives
	// the setup from there (ADR-108 amended 2026-12-10). Never called for a
	// key without one.
	Joined func(st Status, plan joinplan.Plan, steps []joinplan.Step)
	// Server is told that computer id joined with a server's key (NewServer,
	// NewKept), so it is listed under Settings → Servers.
	Server func(id string)
	// ByHand is told, for a server's key, whether it was made by *Only
	// install Caprock, change nothing else* (NewByHand, ADR-133). It is
	// called before the key reads as joined, so no page can open on the
	// computer and set it up first.
	ByHand func(id string, on bool)
}

// JoinState is GET /v1/machines/join-key: never the key.
type JoinState struct {
	State string `json:"state"`
	// ExpiresAt is unix milliseconds, this machine's clock; 0 with no key.
	ExpiresAt int64 `json:"expires_at,omitempty"`
	// Relay is where the rendezvous waits, and RelayStatus how its
	// connection there stands (connecting, online, offline).
	Relay       string `json:"relay,omitempty"`
	RelayStatus string `json:"relay_status,omitempty"`
	// Joiner is the name the new computer gave, once it proved the secret.
	Joiner string `json:"joiner,omitempty"`
	// Machine is the computer that joined, as GET /v1/machines lists it.
	Machine *Status `json:"machine,omitempty"`
	Error   string  `json:"error,omitempty"`
	// Server says the key was made by New server (ServerJoinTTL), so the
	// screen that made the other kind knows its own key was withdrawn.
	Server bool `json:"server,omitempty"`
	// Setup says the key carries a plan: what it sets up once used.
	Setup bool `json:"setup,omitempty"`
}

// NewJoinKey is POST /v1/machines/join-key's answer: the key, once.
type NewJoinKey struct {
	JoinState
	Key string `json:"key"`
}

// JoinDesk holds the open join key, if any.
type JoinDesk struct {
	opt JoinOptions
	log *slog.Logger

	mu  sync.Mutex
	cur *joinKey
}

type joinKey struct {
	hash    [32]byte
	expires time.Time
	relay   string
	host    *remote.Host
	stop    context.CancelFunc
	tries   int
	server  bool
	byHand  bool
	plan    joinplan.Plan
	steps   []joinplan.Step
	state   string
	joiner  string
	machine *Status
	err     string
	// linking is held while one link is paired, so two arrive one by one.
	linking sync.Mutex
}

// NewJoinDesk makes the desk; nothing is dialled until New.
func NewJoinDesk(opt JoinOptions) *JoinDesk {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.Base == nil {
		opt.Base = context.Background()
	}
	if opt.TTL <= 0 {
		opt.TTL = JoinTTL
	}
	if opt.ServerTTL <= 0 {
		opt.ServerTTL = ServerJoinTTL
	}
	return &JoinDesk{opt: opt, log: opt.Log}
}

// ErrNoIdentity is a machine with no relay key to pre-approve.
var ErrNoIdentity = errors.New("this computer has no relay key yet: open Settings → Use on your phone once, or run `caprock remote on` and off")

// New makes a key, replacing any open one, and starts waiting for it.
func (j *JoinDesk) New() (NewJoinKey, error) { return j.open(false) }

// NewServer is New for a key that goes into a server's setup script: the
// same key, open for ServerJoinTTL. It replaces any open key, of either kind.
func (j *JoinDesk) NewServer() (NewJoinKey, error) { return j.open(true) }

// NewByHand is NewServer for a machine on which nothing is to be set up by
// itself once it has joined (ADR-133).
func (j *JoinDesk) NewByHand() (NewJoinKey, error) {
	nk, _, err := j.make(true, true, joinplan.Plan{}, nil)
	return nk, err
}

func (j *JoinDesk) open(server bool) (NewJoinKey, error) {
	nk, _, err := j.make(server, false, joinplan.Plan{}, nil)
	return nk, err
}

// NewPlanned is New for a key that sets the new computer up once used: the
// plan the user ticked and its steps stay here, beside the key's hash, for
// as long as the key is open; the new computer is told the steps on hello,
// and Joined is called once it has linked.
func (j *JoinDesk) NewPlanned(plan joinplan.Plan, steps []joinplan.Step) (NewJoinKey, error) {
	nk, _, err := j.make(false, false, plan, steps)
	return nk, err
}

// OrderJoinTTL is how long a key made for a server bought from Caprock
// works (ADR-114): it waits while the buyer pays at Stripe and the server is
// created, boots and installs its tools, and it survives this daemon's
// restarts in that time (KeptJoinKey). A desk opened with ServerTTL set to it
// holds such keys.
const OrderJoinTTL = 24 * time.Hour

// KeptJoinKey is what reopens a server key after this daemon restarts
// (ADR-114): the rendezvous identity made for that key alone, the SHA-256 of
// its secret (never the secret, so the key cannot be rebuilt from it), the
// relay and when it expires. It is kept in a 0600 file in the data directory
// until the key is spent, withdrawn or expired.
type KeptJoinKey struct {
	Sign   []byte `json:"sign"`
	Static []byte `json:"static"`
	Hash   []byte `json:"hash"`
	Relay  string `json:"relay"`
	// Expires is unix milliseconds.
	Expires int64 `json:"expires"`
}

// NewKept is NewServer for a key that must outlive this daemon: the same key,
// and what Reopen needs to open it again after a restart.
func (j *JoinDesk) NewKept() (NewJoinKey, KeptJoinKey, error) {
	return j.make(true, false, joinplan.Plan{}, nil)
}

// ErrKeptExpired is a kept key whose time is up.
var ErrKeptExpired = errors.New("that key has expired")

// Reopen opens a kept server key again, replacing any open key, as it was:
// the same rendezvous id, the same secret's hash, the same expiry. A server
// that boots while this daemon was restarting finds it waiting again.
func (j *JoinDesk) Reopen(kk KeptJoinKey) (JoinState, error) {
	expires := time.UnixMilli(kk.Expires)
	if !time.Now().Before(expires) {
		return JoinState{}, ErrKeptExpired
	}
	if len(kk.Sign) != ed25519.SeedSize || len(kk.Hash) != sha256.Size {
		return JoinState{}, errors.New("not a kept join key")
	}
	st, err := ecdh.X25519().NewPrivateKey(kk.Static)
	if err != nil {
		return JoinState{}, fmt.Errorf("not a kept join key: %w", err)
	}
	if err := remote.CheckRelayURL(kk.Relay); err != nil {
		return JoinState{}, err
	}
	keys := &remote.Keys{Sign: ed25519.NewKeyFromSeed(kk.Sign), Static: st}
	var hash [32]byte
	copy(hash[:], kk.Hash)
	j.start(keys, hash, kk.Relay, expires, true, false, joinplan.Plan{}, nil)
	return j.State(), nil
}

// make makes a key and opens it; the kept form is filled for any key.
func (j *JoinDesk) make(server, byHand bool, plan joinplan.Plan, steps []joinplan.Step) (NewJoinKey, KeptJoinKey, error) {
	if j.opt.Controller == nil || j.opt.Controller() == "" {
		return NewJoinKey{}, KeptJoinKey{}, ErrNoIdentity
	}
	relay := remote.DefaultRelay
	if j.opt.Relay != nil && j.opt.Relay() != "" {
		relay = j.opt.Relay()
	}
	keys, jk, err := remote.MakeJoinKey(relay)
	if err != nil {
		return NewJoinKey{}, KeptJoinKey{}, err
	}
	ttl := j.opt.TTL
	if server {
		ttl = j.opt.ServerTTL
	}
	hash := sha256.Sum256(jk.Secret)
	expires := time.Now().Add(ttl)
	j.start(keys, hash, relay, expires, server, byHand, plan, steps)
	kk := KeptJoinKey{
		Sign:    keys.Sign.Seed(),
		Static:  keys.Static.Bytes(),
		Hash:    hash[:],
		Relay:   relay,
		Expires: expires.UnixMilli(),
	}
	return NewJoinKey{JoinState: j.State(), Key: jk.String()}, kk, nil
}

// start opens the rendezvous for a key, replacing any open one.
func (j *JoinDesk) start(keys *remote.Keys, hash [32]byte, relay string, expires time.Time, server, byHand bool, plan joinplan.Plan, steps []joinplan.Step) {
	k := &joinKey{hash: hash, expires: expires, relay: relay, server: server, byHand: byHand, plan: plan, steps: steps, state: JoinWaiting}
	ctx, stop := context.WithDeadline(j.opt.Base, k.expires)
	k.stop = stop
	k.host = remote.NewHost(remote.Options{
		Relay:   relay,
		Keys:    keys,
		Local:   "http://join.invalid",
		Version: j.opt.Version,
		Name:    j.opt.Name,
		Log:     j.log,
		Client:  remote.HandlerClient(j.handler(k)),
	})
	j.mu.Lock()
	if old := j.cur; old != nil {
		old.stop()
	}
	j.cur = k
	j.mu.Unlock()
	go k.host.Run(ctx)
	go func() {
		<-ctx.Done()
		j.mu.Lock()
		if k.state == JoinWaiting || k.state == JoinJoining {
			if time.Now().Before(k.expires) {
				k.state = JoinNone // withdrawn, or the daemon stopping
			} else {
				k.state = JoinExpired
			}
		}
		j.mu.Unlock()
	}()
	j.log.Info("a join key is open", "component", "peers", "relay", relay, "expires_in", time.Until(expires).Round(time.Second).String(), "server", server, "steps", len(steps))
}

// State is how the open key stands.
func (j *JoinDesk) State() JoinState {
	j.mu.Lock()
	defer j.mu.Unlock()
	k := j.cur
	if k == nil {
		return JoinState{State: JoinNone}
	}
	st := JoinState{State: k.state, Relay: k.relay, Joiner: k.joiner, Machine: k.machine, Error: k.err, Server: k.server, Setup: len(k.steps) > 0}
	if k.state == JoinWaiting && !time.Now().Before(k.expires) {
		st.State = JoinExpired
	}
	if st.State == JoinNone {
		return JoinState{State: JoinNone}
	}
	if st.State == JoinWaiting || st.State == JoinJoining {
		st.ExpiresAt = k.expires.UnixMilli()
		st.RelayStatus = k.host.State().Status
		if e := k.host.State().Error; e != "" && st.RelayStatus != "online" {
			st.Error = e
		}
	}
	return st
}

// Withdraw closes the open key: it stops working at once.
func (j *JoinDesk) Withdraw() {
	j.mu.Lock()
	k := j.cur
	j.cur = nil
	j.mu.Unlock()
	if k != nil {
		k.stop()
	}
}

// Close is Withdraw, for the daemon's shutdown.
func (j *JoinDesk) Close() { j.Withdraw() }

// check holds a secret against k: true when it is k's. A wrong one counts,
// and JoinTries of them burn the key.
func (j *JoinDesk) check(k *joinKey, secret []byte) (ok bool, why string) {
	h := sha256.Sum256(secret)
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cur != k || (k.state != JoinWaiting && k.state != JoinJoining) || !time.Now().Before(k.expires) {
		return false, "that key no longer works: make a new one on the computer you work on"
	}
	if subtle.ConstantTimeCompare(h[:], k.hash[:]) != 1 {
		k.tries++
		if k.tries >= JoinTries {
			k.state, k.err = JoinFailed, "too many wrong keys were tried: make a new one"
			// Refused from now on (the state check above), but the rendezvous
			// hangs up only after joinBurnGrace: stopped at once, it raced the
			// answer to this very try, which then arrived as "not waiting"
			// instead of a refusal (Windows CI, 2026-11-27).
			time.AfterFunc(joinBurnGrace, k.stop)
		}
		return false, "that key is not this computer's"
	}
	return true, ""
}

type joinRequest struct {
	Secret string `json:"secret"`
	Name   string `json:"name"`
	Link   string `json:"link"`
}

// handler is everything the rendezvous answers.
func (j *JoinDesk) handler(k *joinKey) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, joinRoutePath) {
			joinAnswer(w, http.StatusNotFound, map[string]string{"error": "a join rendezvous answers nothing else"})
			return
		}
		var req joinRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
			joinAnswer(w, http.StatusBadRequest, map[string]string{"error": "send JSON"})
			return
		}
		secret, err := decodeSecret(req.Secret)
		if err != nil {
			joinAnswer(w, http.StatusUnauthorized, map[string]string{"error": "that key is not this computer's"})
			return
		}
		if ok, why := j.check(k, secret); !ok {
			joinAnswer(w, http.StatusUnauthorized, map[string]string{"error": why})
			return
		}
		switch strings.TrimPrefix(r.URL.Path, joinRoutePath) {
		case "hello":
			j.mu.Lock()
			if j.cur == k && k.state == JoinWaiting {
				k.state, k.joiner = JoinJoining, cleanName(req.Name)
			}
			j.mu.Unlock()
			hello := map[string]any{"controller": j.opt.Controller(), "name": j.opt.Name}
			if len(k.steps) > 0 {
				hello["steps"] = k.steps
			}
			joinAnswer(w, http.StatusOK, hello)
		case "link":
			j.link(w, r, k, req.Link)
		default:
			joinAnswer(w, http.StatusNotFound, map[string]string{"error": "a join rendezvous answers nothing else"})
		}
	})
}

// link pairs with the new computer's link, once.
func (j *JoinDesk) link(w http.ResponseWriter, r *http.Request, k *joinKey, link string) {
	k.linking.Lock()
	defer k.linking.Unlock()
	j.mu.Lock()
	spent := k.state == JoinJoined
	j.mu.Unlock()
	if spent {
		joinAnswer(w, http.StatusGone, map[string]string{"error": "that key was used already"})
		return
	}
	if j.opt.Pair == nil {
		joinAnswer(w, http.StatusNotImplemented, map[string]string{"error": "this computer cannot link others"})
		return
	}
	proven := ""
	if j.opt.Back != nil {
		// Symmetric: the link must be the proving side's own, or a key passed
		// on would let a third Caprock in on the second's invitation.
		proven = remote.PeerKey(r)
		info, err := remote.ParsePairLink(link)
		if proven == "" || err != nil || info.HostID != proven {
			joinAnswer(w, http.StatusUnauthorized, map[string]string{"error": "that link is not the Caprock that proved itself on this key"})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	st, err := j.opt.Pair(ctx, link)
	if err != nil {
		j.mu.Lock()
		if j.cur == k {
			k.err = err.Error()
		}
		j.mu.Unlock()
		j.log.Info("a join key's link did not pair", "component", "peers", "err", err)
		joinAnswer(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	answer := map[string]string{"id": st.ID, "name": st.Name, "status": st.Status}
	if j.opt.Back != nil {
		back, err := j.opt.Back(ctx, proven)
		if err != nil {
			j.mu.Lock()
			if j.cur == k {
				k.err = err.Error()
			}
			j.mu.Unlock()
			j.log.Info("a symmetric link could not be offered back", "component", "peers", "err", err)
			joinAnswer(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		answer["link"] = back
	}
	if k.server && j.opt.Server != nil {
		j.opt.Server(st.ID)
		st.Server = true
	}
	if k.server && j.opt.ByHand != nil {
		j.opt.ByHand(st.ID, k.byHand)
		st.ByHand = k.byHand
	}
	j.mu.Lock()
	if j.cur == k {
		k.state, k.machine, k.err = JoinJoined, &st, ""
	}
	j.mu.Unlock()
	j.log.Info("a computer joined with a key", "component", "peers", "machine", st.ID, "name", st.Name, "status", st.Status, "steps", len(k.steps))
	joinAnswer(w, http.StatusOK, answer)
	if len(k.steps) > 0 && j.opt.Joined != nil {
		go j.opt.Joined(st, k.plan, append([]joinplan.Step(nil), k.steps...))
	}
	// Spent: the rendezvous hangs up once the answer is on its way.
	go func() {
		time.Sleep(2 * time.Second)
		k.stop()
	}()
}

func joinAnswer(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// decodeSecret reads the secret as the joining side sends it, base64url.
func decodeSecret(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) != remote.JoinSecretSize {
		return nil, errors.New("not a join secret")
	}
	return b, nil
}

// Joining, the new computer's side: `caprock join <key>` (POST /v1/join).

// JoinWithOptions are what joining needs of the daemon it runs in.
type JoinWithOptions struct {
	// Name is what this computer calls itself to the issuer.
	Name string
	// Link mints this computer's pairing link with a code that pre-approves
	// controller (pairing.Store.NewCodeForKey) and returns it, access from
	// anywhere on and connected to its relay. Cancel withdraws that code
	// when the join fails after it.
	Link   func(ctx context.Context, controller string) (string, error)
	Cancel func()
	// HTTPClient dials the relay; nil is the default.
	HTTPClient *http.Client
	Log        *slog.Logger
	// Identity, when set, is proved on the rendezvous channel (a Talks
	// invitation, ADR-110): the issuer pairs only with the link of the key
	// proved, and answers a link of its own for it (JoinOptions.Back).
	Identity ed25519.PrivateKey
}

// Joined says what a join did.
type Joined struct {
	// Controller is the issuing computer's relay key, and ControllerName
	// what it calls itself: the one computer now allowed here.
	Controller     string `json:"controller"`
	ControllerName string `json:"controller_name"`
	// Status is this computer as the issuer lists it after pairing
	// (online, normally).
	Status string `json:"status"`
	// Link is the issuer's own pairing link for this side, when the issuer
	// offers one back (JoinOptions.Back): a Talks invitation's other half.
	// Holds a code, so never answered on.
	Link string `json:"-"`
	// Steps are what the issuer sets up here now, for a key made with a
	// plan (ADR-108 amended 2026-12-10): `caprock join` waits for them.
	Steps []joinplan.Step `json:"steps,omitempty"`
}

// Errors a join tells apart.
var (
	// ErrJoinGone is a key whose rendezvous is not there: expired, used,
	// withdrawn, or the issuing computer offline.
	ErrJoinGone = errors.New("that key's computer is not waiting for it: the key expired (15 minutes, or 60 for a server's), was used, or was withdrawn, or that computer is off. Make a new key there")
	// ErrJoinRefused is a key the rendezvous refused.
	ErrJoinRefused = errors.New("that computer did not accept the key")
)

// Join uses a join key: proves it to the issuer's rendezvous, mints this
// computer's link for the issuer alone, and hands it over; the issuer pairs
// with it, and is allowed here the moment it does.
func Join(ctx context.Context, raw string, opt JoinWithOptions) (Joined, error) {
	jk, err := remote.ParseJoinKey(raw)
	if err != nil {
		return Joined{}, err
	}
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	c, err := remote.NewClient(remote.ClientOptions{Target: jk.Target, Log: opt.Log, HTTPClient: opt.HTTPClient, Identity: opt.Identity})
	if err != nil {
		return Joined{}, err
	}
	defer c.Close()
	secret := base64.RawURLEncoding.EncodeToString(jk.Secret)

	var hello struct {
		Controller string          `json:"controller"`
		Name       string          `json:"name"`
		Steps      []joinplan.Step `json:"steps"`
	}
	if err := joinCall(ctx, c, "hello", joinRequest{Secret: secret, Name: opt.Name}, &hello); err != nil {
		return Joined{}, err
	}
	if _, err := remote.ParseHostID(hello.Controller); err != nil {
		return Joined{}, errors.New("that computer answered without its key: update Caprock there")
	}
	link, err := opt.Link(ctx, hello.Controller)
	if err != nil {
		return Joined{}, err
	}
	var got struct {
		Status string `json:"status"`
		Link   string `json:"link"`
	}
	if err := joinCall(ctx, c, "link", joinRequest{Secret: secret, Link: link}, &got); err != nil {
		if opt.Cancel != nil {
			opt.Cancel()
		}
		return Joined{}, err
	}
	return Joined{Controller: hello.Controller, ControllerName: cleanName(hello.Name), Status: got.Status, Link: got.Link, Steps: hello.Steps}, nil
}

// joinCall is one POST to the rendezvous.
func joinCall(ctx context.Context, c *remote.Client, route string, body joinRequest, out any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://join"+joinRoutePath+route, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.RoundTrip(req)
	if err != nil {
		if errors.Is(err, remote.ErrMachineOffline) {
			return ErrJoinGone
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
		if e.Error == "" {
			e.Error = fmt.Sprintf("it answered %d", res.StatusCode)
		}
		if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusGone {
			return fmt.Errorf("%w: %s", ErrJoinRefused, e.Error)
		}
		return errors.New(e.Error)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("that computer's answer is not one this Caprock reads: update Caprock on both")
	}
	return nil
}
