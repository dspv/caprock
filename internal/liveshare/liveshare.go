// Package liveshare lets the owner show one session, live and read-only, to
// other people by a link (ADR-131, .ai/30-share-live.md).
//
// Every link is a relay identity of its own: its own Ed25519 id, its own
// X25519 key and its own connection to the relay (internal/remote.Host),
// alive only while the link is. A viewer's requests are answered by this
// package's small handler, in process. They are never replayed onto the
// daemon's API, so there is no route, token or role by which a link could
// reach another session, a setting or a file. The handler can only watch,
// unless the owner gave this person, confirmed by the team's server, a right
// to suggest or to control (people.go); then it can hand over one whole
// message, or one Yes or No, and never a key press.
//
// A viewer sees what Source projects: the conversation's words and one line
// per tool call, past redaction, never a tool's output or the terminal.
package liveshare

import (
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/remote"
)

const (
	// file holds the links and their keys, 0600, beside remote.json.
	file = "live-shares.json"

	// DefaultHours is how long a link lives unless the owner picks another
	// time; MaxHours the longest they may.
	DefaultHours = 24
	MaxHours     = 7 * 24

	// maxShares bounds the relay connections one machine holds for links.
	maxShares = 20
	// maxViewers bounds the names one link collects. The relay holds at most
	// 32 connections per link at once.
	maxViewers = 50
	maxName    = 40

	// endGrace is how long a link that ended keeps its relay connection, so
	// open pages hear why. Nothing of the session is sent in it.
	endGrace = 1500 * time.Millisecond
	// sweepEvery is how often ended times are checked. Every request and
	// every open stream checks its own too, by the wall clock: a laptop that
	// slept past the end serves nothing when it wakes.
	sweepEvery = 15 * time.Second
)

// Errors the API answers in words.
var (
	ErrNoSession = errors.New("that session is not on this computer")
	ErrExists    = errors.New("this session already has a live link")
	ErrTooMany   = fmt.Errorf("%d sessions are shared already: stop one first", maxShares)
	ErrHours     = fmt.Errorf("a link lives 1 to %d hours", MaxHours)
	ErrNotFound  = errors.New("that link is not live any more")
	ErrClosed    = errors.New("the daemon is not serving")
)

// State is the session as a viewer sees it now.
type State struct {
	Title   string `json:"title"`
	Project string `json:"project,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Model   string `json:"model,omitempty"`
	// Health is narrate's: working, idle, waiting-on-you, done, looping,
	// error, ended. "you" is the owner.
	Health string `json:"health"`
	Phrase string `json:"phrase,omitempty"`
	// Waiting is what the session waits for the owner to answer.
	Waiting *Waiting `json:"waiting,omitempty"`
	// CostUSD is set only on a link made with the cost shown.
	CostUSD *float64 `json:"cost_usd,omitempty"`
}

// Waiting is the question a session stopped on.
type Waiting struct {
	Reason string `json:"reason"`
	Tool   string `json:"tool,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Prompt names the permission question on the screen, so a Yes answers
	// the question the person read and no other.
	Prompt string `json:"prompt,omitempty"`
	// Whole says Detail is the question as the owner reads it, nothing hidden
	// or cut.
	// Without it nobody but the owner may say Yes.
	Whole bool `json:"whole,omitempty"`
}

// Message is one line of the conversation: Kind is "user", "assistant" or
// "tool" (one line saying what was called, never what it answered).
type Message struct {
	ID   int64     `json:"id"`
	Kind string    `json:"kind"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Source projects a session for viewers. Everything it returns may leave the
// machine: the redaction and the choice of fields are its job (api.Server).
type Source interface {
	// LiveState answers ErrNoSession for a session that is gone. With
	// history false the title must not come from earlier prompts.
	LiveState(ctx context.Context, session string, history bool) (State, error)
	// LiveMessages is up to n messages before the event id before (0: the
	// newest), oldest first, and whether older ones exist.
	LiveMessages(ctx context.Context, session string, before int64, n int) (msgs []Message, more bool, err error)
}

// Options configure a Manager.
type Options struct {
	Dir string
	// Relay answers the relay new links wait at and the page they open.
	Relay func() (relay, app string)
	// Changed is called after anything the owner's list shows has changed.
	Changed func()
	// Team confirms people; nil in a build without it: everybody watches.
	Team Team
	// Record keeps the log of who did what. An input that cannot be recorded
	// is refused.
	Record func(Entry) error
	Log    *slog.Logger
	Now    func() time.Time
}

// record is one link as kept on disk.
type record struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	Relay   string `json:"relay"`
	App     string `json:"app"`
	// Created and Expires are Unix milliseconds.
	Created int64 `json:"created"`
	Expires int64 `json:"expires"`
	Cost    bool  `json:"cost"`
	History bool  `json:"history"`
	// Sign and Static are the link's own keys (remote.Keys), never the
	// machine's.
	Sign   []byte `json:"sign"`
	Static []byte `json:"static"`
	// Secret lets a new viewer in. Removing a viewer replaces it.
	Secret  []byte   `json:"secret"`
	Viewers []viewer `json:"viewers"`
	// Driver is the viewer who alone may type from afar; "" is the owner.
	Driver string `json:"driver,omitempty"`
	// Suggestions wait for the owner, oldest first.
	Suggestions []Suggestion `json:"suggestions,omitempty"`
}

type viewer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Token    []byte `json:"token"` // SHA-256 of the viewer's token
	Joined   int64  `json:"joined"`
	LastSeen int64  `json:"last_seen"`
	// Member and Pass are set when the team's server confirmed who this is:
	// its id for the person, and the pass that said so, good once.
	Member string `json:"member,omitempty"`
	Pass   string `json:"pass,omitempty"`
	// Team is the membership of this computer that vouched (Team.Joined).
	Team string `json:"team,omitempty"`
	// Right is what the owner allowed beyond watching; only for a member.
	Right string `json:"right,omitempty"`
	// Queued are this person's messages still waiting in the session's
	// queue: withdrawn when the right goes.
	Queued []int64 `json:"queued,omitempty"`
}

// Share is a link as the owner sees it.
type Share struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	// Title is what the owner calls the session, filled by the API: it is
	// the owner's own list, not what viewers are sent.
	Title     string    `json:"title"`
	Link      string    `json:"link"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Cost      bool      `json:"cost"`
	History   bool      `json:"history"`
	// Status is the link's relay connection: connecting, online or offline.
	Status  string   `json:"status"`
	Error   string   `json:"error,omitempty"`
	Viewers []Viewer `json:"viewers"`
	// Team says this computer is in a team, so rights can be given at all;
	// CanType that Caprock started the session, so anybody can type into it.
	Team        bool         `json:"team"`
	CanType     bool         `json:"can_type"`
	Driver      string       `json:"driver,omitempty"`
	Suggestions []Suggestion `json:"suggestions"`
}

// Viewer is one person on a link. Name is what they typed, not an identity,
// unless Member says the team's server confirmed it.
type Viewer struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	JoinedAt time.Time `json:"joined_at"`
	LastSeen time.Time `json:"last_seen"`
	Watching bool      `json:"watching"`
	Member   bool      `json:"member,omitempty"`
	Right    string    `json:"right,omitempty"`
}

// Manager holds the links.
type Manager struct {
	opt Options
	log *slog.Logger

	mu     sync.Mutex
	src    Source
	ctx    context.Context // links live under it; nil until Start
	cancel context.CancelFunc
	closed bool
	links  map[string]*link
}

// New makes a manager with no link running; Start brings the kept ones back.
func New(opt Options) *Manager {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Changed == nil {
		opt.Changed = func() {}
	}
	return &Manager{opt: opt, log: opt.Log, links: map[string]*link{}}
}

// Start serves links from src: those kept on disk that have not ended, then
// every new one, until ctx ends or Close.
func (m *Manager) Start(ctx context.Context, src Source) {
	recs, err := m.load()
	if err != nil {
		m.log.Warn("could not read the live links; none is running", "component", "liveshare", "err", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx != nil {
		return
	}
	m.src = src
	m.ctx, m.cancel = context.WithCancel(ctx)
	now := m.opt.Now().UnixMilli()
	for _, r := range recs {
		if r.Expires <= now {
			continue
		}
		if err := m.runLocked(r); err != nil {
			m.log.Warn("a live link could not start again", "component", "liveshare", "err", err)
		}
	}
	if len(recs) != len(m.links) && err == nil {
		_ = m.saveLocked()
	}
	go m.sweep(m.ctx)
}

// Close stops serving. Links not ended come back with the next Start.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	if m.ctx != nil {
		_ = m.saveLocked()
		m.cancel()
	}
	m.closed = true
}

func (m *Manager) sweep(ctx context.Context) {
	t := time.NewTicker(sweepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.endExpired()
		}
	}
}

func (m *Manager) endExpired() {
	now := m.opt.Now().UnixMilli()
	m.mu.Lock()
	var ended []string
	for id, l := range m.links {
		if l.rec.Expires <= now {
			ended = append(ended, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ended {
		m.end(id, EndExpired)
	}
}

// Request is what the owner chose for a link.
type Request struct {
	Hours   int  `json:"hours"`
	Cost    bool `json:"cost"`
	History bool `json:"history"`
}

// Create makes a live link to a session and waits at the relay for viewers.
func (m *Manager) Create(ctx context.Context, session string, req Request) (Share, error) {
	if req.Hours == 0 {
		req.Hours = DefaultHours
	}
	if req.Hours < 1 || req.Hours > MaxHours {
		return Share{}, ErrHours
	}
	m.mu.Lock()
	src := m.src
	m.mu.Unlock()
	if src == nil {
		return Share{}, ErrClosed
	}
	if _, err := src.LiveState(ctx, session, req.History); err != nil {
		return Share{}, err
	}
	relay, app := m.opt.Relay()
	now := m.opt.Now()
	r := record{
		ID: randomID(9), Session: session, Relay: relay, App: app,
		Created: now.UnixMilli(), Expires: now.Add(time.Duration(req.Hours) * time.Hour).UnixMilli(),
		Cost: req.Cost, History: req.History,
		Sign: randomBytes(ed25519.SeedSize), Secret: randomBytes(32), Viewers: []viewer{},
	}
	st, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return Share{}, err
	}
	r.Static = st.Bytes()

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx == nil {
		return Share{}, ErrClosed
	}
	for _, l := range m.links {
		if l.rec.Session == session {
			return Share{}, ErrExists
		}
	}
	if len(m.links) >= maxShares {
		return Share{}, ErrTooMany
	}
	if err := m.runLocked(r); err != nil {
		return Share{}, err
	}
	l := m.links[r.ID]
	if err := m.saveLocked(); err != nil {
		// A link the next start would not know about must not exist now.
		l.stop()
		delete(m.links, r.ID)
		return Share{}, err
	}
	m.note(l.rec, nil, ActShared, "", "")
	m.log.Info("a session is shared live by link", "component", "liveshare", "session", session, "hours", req.Hours)
	m.opt.Changed()
	return l.viewLocked(), nil
}

// runLocked connects a link to its relay. Callers hold m.mu.
func (m *Manager) runLocked(r record) error {
	set := remote.Settings{Sign: r.Sign, Static: r.Static}
	keys, err := set.Keys()
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(m.ctx)
	l := &link{m: m, rec: r, keys: keys, stop: stop, streams: map[*stream]struct{}{}}
	l.host = remote.NewHost(remote.Options{
		Relay: r.Relay, Keys: keys, Log: m.log,
		// The base never resolves: Client answers every request in process.
		Local: "http://live-share.invalid",
		// Nothing about the machine: whoever holds the link can handshake
		// before giving a name.
		Name: "Caprock", Version: "",
		Client:         &http.Client{Transport: inProcess{h: l.handler()}},
		MaxRequestBody: 16 << 10, MaxStreams: 8,
	})
	m.links[r.ID] = l
	go l.host.Run(ctx)
	return nil
}

// List is every live link, oldest first.
func (m *Manager) List() []Share {
	m.endExpired()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Share, 0, len(m.links))
	for _, l := range m.links {
		out = append(out, l.viewLocked())
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Why a stream or a link ended, as the viewer's page is told.
const (
	EndStopped = "stopped" // the owner stopped sharing
	EndExpired = "expired" // the link's time ran out
	EndRemoved = "removed" // the owner removed this viewer
)

// End stops a link at once: no request is answered from here on.
func (m *Manager) End(id string) error {
	if !m.end(id, EndStopped) {
		return ErrNotFound
	}
	return nil
}

// EndAll stops every link: turning access from anywhere off means nothing on
// this machine is reachable through a relay.
func (m *Manager) EndAll() {
	for _, s := range m.List() {
		m.end(s.ID, EndStopped)
	}
}

func (m *Manager) end(id, why string) bool {
	m.mu.Lock()
	l := m.links[id]
	if l == nil {
		m.mu.Unlock()
		return false
	}
	delete(m.links, id)
	l.ended = why
	waiting := l.dropRightsLocked()
	m.note(l.rec, nil, why, "", "")
	open := make([]*stream, 0, len(l.streams))
	for st := range l.streams {
		st.end(why)
		open = append(open, st)
	}
	// Kept off the disk even when the write fails: this run serves it no
	// more, and the failure is logged.
	_ = m.saveLocked()
	m.mu.Unlock()
	m.withdraw(l.rec.Session, waiting)
	go func() {
		deadline := time.NewTimer(endGrace)
		defer deadline.Stop()
	wait:
		for _, st := range open {
			select {
			case <-st.done:
			case <-deadline.C:
				break wait
			}
		}
		// The last frame has been handed to the relay connection; a moment
		// for the relay to pass it on before the connection goes.
		time.Sleep(200 * time.Millisecond)
		l.stop()
	}()
	m.log.Info("a live link ended", "component", "liveshare", "session", l.rec.Session, "why", why)
	m.opt.Changed()
	return true
}

// RemoveViewer puts one viewer out at once and closes the link to newcomers:
// they still have it, so its secret is replaced. Everyone else keeps
// watching. The answer carries the new link.
func (m *Manager) RemoveViewer(id, viewerID string) (Share, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.links[id]
	if l == nil {
		return Share{}, ErrNotFound
	}
	if v := l.viewerLocked(viewerID); v != nil {
		waiting := l.setRightLocked(v, "")
		defer m.withdraw(l.rec.Session, waiting)
		m.note(l.rec, nil, ActRemoved, v.Name, "")
	}
	at := -1
	for i, v := range l.rec.Viewers {
		if v.ID == viewerID {
			at = i
		}
	}
	if at < 0 {
		return Share{}, ErrNotFound
	}
	l.rec.Viewers = append(l.rec.Viewers[:at:at], l.rec.Viewers[at+1:]...)
	l.rec.Secret = randomBytes(32)
	for st := range l.streams {
		if st.viewer == viewerID {
			st.end(EndRemoved)
		}
	}
	err := m.saveLocked()
	m.opt.Changed()
	return l.viewLocked(), err
}

// Touch says a session changed, so its viewers are sent what is new. An empty
// id touches every link.
func (m *Manager) Touch(session string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range m.links {
		if session == "" || l.rec.Session == session {
			l.gen++
			for st := range l.streams {
				st.wake()
			}
		}
	}
}

func (l *link) viewLocked() Share {
	hs := l.host.State()
	s := Share{
		ID: l.rec.ID, SessionID: l.rec.Session, Link: l.urlLocked(),
		CreatedAt: time.UnixMilli(l.rec.Created), ExpiresAt: time.UnixMilli(l.rec.Expires),
		Cost: l.rec.Cost, History: l.rec.History, Status: hs.Status, Error: hs.Error, Viewers: []Viewer{},
		Team: l.m.team() != "", CanType: l.m.canType(l.rec.Session), Driver: l.rec.Driver,
		Suggestions: append([]Suggestion{}, l.rec.Suggestions...),
	}
	watching := map[string]bool{}
	for st := range l.streams {
		watching[st.viewer] = true
	}
	for _, v := range l.rec.Viewers {
		s.Viewers = append(s.Viewers, Viewer{ID: v.ID, Name: v.Name, JoinedAt: time.UnixMilli(v.Joined), LastSeen: time.UnixMilli(v.LastSeen), Watching: watching[v.ID], Member: l.confirmedLocked(&v), Right: l.rightLocked(&v)})
	}
	return s
}

// urlLocked is the link: everything after the #, which a browser never sends
// to the page's server.
func (l *link) urlLocked() string {
	q := url.Values{}
	q.Set("r", l.rec.Relay)
	q.Set("h", l.keys.HostID())
	q.Set("k", l.keys.StaticPublic())
	q.Set("s", base64.RawURLEncoding.EncodeToString(l.rec.Secret))
	return strings.TrimRight(l.rec.App, "/") + "/#/watch?" + q.Encode()
}

func (m *Manager) load() ([]record, error) {
	b, err := os.ReadFile(filepath.Join(m.opt.Dir, file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var recs []record
	if err := json.Unmarshal(b, &recs); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return recs, nil
}

func (m *Manager) saveLocked() error {
	recs := make([]record, 0, len(m.links))
	for _, l := range m.links {
		recs = append(recs, l.rec)
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].ID < recs[j].ID })
	b, err := json.MarshalIndent(recs, "", "  ")
	if err == nil {
		err = config.WriteFileAtomic(filepath.Join(m.opt.Dir, file), b, 0o600)
	}
	if err != nil {
		m.log.Error("could not save the live links", "component", "liveshare", "err", err)
	}
	return err
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails (crypto/rand, Go 1.24)
	return b
}

func randomID(n int) string { return base64.RawURLEncoding.EncodeToString(randomBytes(n)) }

func hashToken(tok string) []byte {
	h := sha256.Sum256([]byte(tok))
	return h[:]
}

func same(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// cleanName is a typed name fit to show: no control, direction or invisible
// characters, one line, at most maxName characters.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > maxName {
		r = r[:maxName]
	}
	return strings.TrimSpace(string(r))
}
