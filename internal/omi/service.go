package omi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

// SecretItem is where the Omi credential is kept: the macOS login keychain,
// or a 0600 file in the data directory (internal/secret). Never the
// database, config.json or a log.
var SecretItem = secret.Item{Service: "dev.caprock.omi", Label: "Caprock Omi sign-in", File: "omi-credential", Noun: "key"}

// StateFile is the connection's state in the data directory: no secret in it.
const StateFile = "omi.json"

// How often Omi is read while connected, and how much one read may take.
const (
	Interval = 30 * time.Minute
	// FirstLook is how long after the daemon starts the first read waits.
	FirstLook = 2 * time.Minute
	// MaxPages caps one read: 50 pages of 100 is Omi's own scan cap of
	// 5000 memories.
	MaxPages = 50
	// refreshEarly is how long before its expiry an access token is renewed.
	refreshEarly = 2 * time.Minute
	// flowTTL is how long a started sign-in waits for the browser.
	flowTTL = 10 * time.Minute
)

// Auth kinds.
const (
	AuthOAuth = "oauth"
	AuthKey   = "key"
)

// keyPattern is an Omi MCP key's shape (backend/utils/api_key_families.py).
var keyPattern = regexp.MustCompile(`^omi_mcp_[0-9a-f]{32}$`)

// credential is what the secret store holds, as JSON.
type credential struct {
	Auth    string `json:"auth"`
	Key     string `json:"key,omitempty"`
	Access  string `json:"access_token,omitempty"`
	Refresh string `json:"refresh_token,omitempty"`
	Expiry  int64  `json:"expiry,omitempty"` // unix ms
}

// state is omi.json.
type state struct {
	Auth        string `json:"auth"`
	ConnectedAt int64  `json:"connected_at"`
	LastReadAt  int64  `json:"last_read_at,omitempty"`
	LastOKAt    int64  `json:"last_ok_at,omitempty"`
	LastError   string `json:"last_error,omitempty"`
	// SignInAgain is set when Omi no longer takes the sign-in: reads stop
	// until the user connects again.
	SignInAgain bool `json:"sign_in_again,omitempty"`
	// FullRead is set once a read went through every page: later reads stop
	// at the first page with nothing new.
	FullRead bool `json:"full_read,omitempty"`
	// Filter is the FilterVersion that full read was filed under. An older
	// one makes the next read a full one again, so memories already in 2nd
	// Brain are sorted by the newer rule too.
	Filter int `json:"filter,omitempty"`
	// WaitUntil is when Omi asked to be read again (unix ms).
	WaitUntil int64 `json:"wait_until,omitempty"`
	LastAdded int   `json:"last_added,omitempty"`
	// Hint is a pasted key's first and last characters, so Settings never
	// reads the keychain to draw itself.
	Hint string `json:"hint,omitempty"`
	// Scope is what Omi granted the sign-in; "" for a key, and for a sign-in
	// made before 2026-12-18, which has memories alone.
	Scope string    `json:"scope,omitempty"`
	More  moreState `json:"more,omitzero"`
}

// Status is what Settings shows.
type Status struct {
	Connected   bool          `json:"connected"`
	Auth        string        `json:"auth,omitempty"`
	Hint        string        `json:"hint,omitempty"`
	Where       *secret.Where `json:"where,omitempty"`
	ConnectedAt int64         `json:"connected_at,omitempty"`
	LastReadAt  int64         `json:"last_read_at,omitempty"`
	LastOKAt    int64         `json:"last_ok_at,omitempty"`
	LastError   string        `json:"last_error,omitempty"`
	SignInAgain bool          `json:"sign_in_again,omitempty"`
	Reading     bool          `json:"reading,omitempty"`
	LastAdded   int           `json:"last_added,omitempty"`
	// Memories is how many Omi memories 2nd Brain holds; Read how many were
	// ever read from Omi, Skipped how many of them were left out as noise
	// (Memory.Noise, duplicates), SkippedBy by reason.
	Memories  int            `json:"memories"`
	Read      int            `json:"read"`
	Skipped   int            `json:"skipped"`
	SkippedBy map[string]int `json:"skipped_by,omitempty"`
	// Project is the 2nd Brain project Omi memories are filed under.
	Project  string `json:"project"`
	Host     string `json:"host"`
	ClientID string `json:"client_id"`
	// More is conversations and to-dos (more.go).
	More MoreStatus `json:"more"`
}

// ReadResult is what one read did.
type ReadResult struct {
	Pages     int `json:"pages"`
	Added     int `json:"added"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Deleted   int `json:"deleted"`
	// Skipped is how many of the memories read were left out as noise;
	// Removed how many of those were in 2nd Brain until this read.
	Skipped int `json:"skipped"`
	Removed int `json:"removed"`
}

// FilterVersion is the noise filter's version (Memory.Noise, duplicates).
// Raising it makes the next read a full one, so what an older rule kept is
// sorted again.
const FilterVersion = 1

// ErrNotConnected is a read asked for while Omi is not connected.
var ErrNotConnected = errors.New("not connected to Omi")

// ErrBadKey is a pasted key that is not an Omi MCP key.
var ErrBadKey = errors.New("that is not an Omi MCP key: it starts with omi_mcp_ and has 32 more letters and digits")

// Service connects Omi, keeps its credential and reads its memories.
type Service struct {
	Store   *store.Store
	Secret  secret.Store
	DataDir string
	Client  *Client
	Log     *slog.Logger
	// Changed is told after a read changed 2nd Brain or the connection
	// changed, to publish a frame.
	Changed func(nodes []int64)
	Now     func() time.Time

	mu      sync.Mutex // one read, one credential change at a time
	reading bool
	wake    chan struct{}
	once    sync.Once
	flows   flows
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.Log
}

func (s *Service) client() *Client {
	if s.Client == nil {
		s.Client = &Client{}
	}
	return s.Client
}

func (s *Service) wakeCh() chan struct{} {
	s.once.Do(func() { s.wake = make(chan struct{}, 1) })
	return s.wake
}

func (s *Service) statePath() string { return filepath.Join(s.DataDir, StateFile) }

func (s *Service) loadState() (state, bool) {
	var st state
	b, err := os.ReadFile(s.statePath())
	if err != nil {
		return st, false
	}
	if json.Unmarshal(b, &st) != nil {
		return state{}, false
	}
	return st, true
}

func (s *Service) saveState(st state) error {
	b, _ := json.MarshalIndent(st, "", "  ")
	return config.WriteFileAtomic(s.statePath(), append(b, '\n'), 0o600)
}

func (s *Service) loadCred(ctx context.Context) (credential, error) {
	var c credential
	if s.Secret == nil {
		return c, ErrNotConnected
	}
	v, err := s.Secret.Get(ctx)
	if err != nil {
		return c, err
	}
	if v == "" {
		return c, ErrNotConnected
	}
	if err := json.Unmarshal([]byte(v), &c); err != nil {
		return credential{}, errors.New("the stored Omi credential could not be read; connect Omi again")
	}
	return c, nil
}

func (s *Service) saveCred(ctx context.Context, c credential) error {
	b, _ := json.Marshal(c)
	return s.Secret.Set(ctx, string(b))
}

func (s *Service) changed(nodes []int64) {
	if s.Changed != nil {
		s.Changed(nodes)
	}
}

// hint is a key's first and last characters, the only part ever shown.
func hint(key string) string {
	if len(key) < 16 {
		return "omi_mcp_…"
	}
	return key[:10] + "…" + key[len(key)-4:]
}

// Status reports the connection for Settings.
func (s *Service) Status(ctx context.Context) Status {
	out := Status{Host: s.client().base(), ClientID: ClientID, Project: store.OmiProject}
	if u, err := url.Parse(out.Host); err == nil && u.Host != "" {
		out.Host = u.Host
	}
	if s.Store != nil {
		if c, err := store.CountOmi(ctx, s.Store.DB()); err == nil {
			out.Memories, out.Read, out.Skipped, out.SkippedBy = c.Memories, c.Read, c.Skipped, c.SkippedBy
		}
		if c, err := store.CountOmiMore(ctx, s.Store.DB()); err == nil {
			out.More.OmiMoreCounts = c
		}
	}
	st, ok := s.loadState()
	s.mu.Lock()
	out.Reading = s.reading
	s.mu.Unlock()
	if !ok {
		return out
	}
	out.Connected = true
	out.Auth, out.ConnectedAt, out.LastReadAt, out.LastOKAt = st.Auth, st.ConnectedAt, st.LastReadAt, st.LastOKAt
	out.LastError, out.SignInAgain, out.LastAdded, out.Hint = st.LastError, st.SignInAgain, st.LastAdded, st.Hint
	out.More.On, out.More.Error = st.More.On, st.More.Error
	out.More.NeedsSignIn = st.Auth == AuthOAuth && !grantsMore(st.Scope)
	w := secret.Locate(s.Secret)
	out.Where = &w
	return out
}

// connect stores a credential, writes a fresh state and starts a read. more
// switches conversations and to-dos on.
func (s *Service) connect(ctx context.Context, c credential, scope string, more bool) error {
	s.mu.Lock()
	if err := s.saveCred(ctx, c); err != nil {
		s.mu.Unlock()
		return err
	}
	st := state{Auth: c.Auth, ConnectedAt: s.now().UnixMilli(), Scope: scope, More: moreState{On: more}}
	if c.Auth == AuthKey {
		st.Hint = hint(c.Key)
	}
	err := s.saveState(st)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.log().Info("Omi connected", "component", "omi", "auth", c.Auth)
	s.changed(nil)
	s.ReadSoon()
	return nil
}

// SetKey checks a pasted Omi MCP key with one small read and, when Omi
// takes it, keeps it and starts the first read; more switches conversations
// and to-dos on.
func (s *Service) SetKey(ctx context.Context, key string, more bool) error {
	key = strings.TrimSpace(key)
	if !keyPattern.MatchString(key) {
		return ErrBadKey
	}
	if _, err := s.client().Memories(ctx, key, "", 1); err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return errors.New("this key was not accepted by Omi: copy it again in the Omi app")
		}
		return err
	}
	return s.connect(ctx, credential{Auth: AuthKey, Key: key}, "", more)
}

// Disconnect stops the reads and deletes the stored credential and state;
// with memories, also every Omi memory in 2nd Brain. It never writes to
// Omi: the access is withdrawn there by the user (Omi offers apps no
// revocation endpoint).
func (s *Service) Disconnect(ctx context.Context, memories bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Secret != nil {
		if err := s.Secret.Delete(ctx); err != nil {
			return 0, err
		}
	}
	if err := os.Remove(s.statePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	n := 0
	if memories && s.Store != nil {
		err := s.Store.WithTx(ctx, func(q store.Querier) error {
			var err error
			if n, err = store.DeleteOmiMemories(ctx, q); err != nil {
				return err
			}
			m, err := store.DeleteOmiMore(ctx, q)
			n += m
			return err
		})
		if err != nil {
			return 0, err
		}
	}
	s.log().Info("Omi disconnected", "component", "omi", "memories_removed", n)
	s.changed(nil)
	return n, nil
}

// bearer is the credential to send, renewing an OAuth access token that is
// about to expire. Called under s.mu.
func (s *Service) bearer(ctx context.Context, force bool) (string, error) {
	c, err := s.loadCred(ctx)
	if err != nil {
		return "", err
	}
	if c.Auth == AuthKey {
		return c.Key, nil
	}
	if !force && c.Access != "" && time.UnixMilli(c.Expiry).Sub(s.now()) > refreshEarly {
		return c.Access, nil
	}
	if c.Refresh == "" {
		return "", ErrSignInAgain
	}
	t, err := s.client().Refresh(ctx, c.Refresh)
	if err != nil {
		return "", err
	}
	// Kept before it is used: Omi has already retired the old refresh token.
	c.Access, c.Refresh, c.Expiry = t.Access, t.Refresh, t.Expiry
	if err := s.saveCred(ctx, c); err != nil {
		return "", err
	}
	return c.Access, nil
}

// Read reads Omi's memories now and files what is new or changed.
func (s *Service) Read(ctx context.Context) (ReadResult, error) {
	s.mu.Lock()
	if s.reading {
		s.mu.Unlock()
		return ReadResult{}, errors.New("a read is already running")
	}
	st, ok := s.loadState()
	if !ok {
		s.mu.Unlock()
		return ReadResult{}, ErrNotConnected
	}
	s.reading = true
	s.mu.Unlock()
	s.changed(nil)

	tok := &token{s: s}
	res, nodes, err := s.read(ctx, tok, st.FullRead && st.Filter >= FilterVersion)
	more := st.More
	if err == nil && more.On {
		var changed []int64
		changed, err = s.readMore(ctx, tok, &more)
		nodes = append(nodes, changed...)
	}

	s.mu.Lock()
	defer func() {
		s.reading = false
		s.mu.Unlock()
		s.changed(nodes)
	}()
	cur, ok := s.loadState()
	if !ok {
		// Disconnected while reading.
		return res.ReadResult, ErrNotConnected
	}
	now := s.now().UnixMilli()
	cur.LastReadAt = now
	if cur.More.On && st.More.On {
		cur.More = more // how far it got, also when it did not end
	}
	var rl *RateLimited
	switch {
	case err == nil:
		cur.LastOKAt, cur.LastError, cur.SignInAgain, cur.WaitUntil = now, "", false, 0
		cur.LastAdded = res.Added
		if res.Pages > 0 && res.full {
			cur.FullRead, cur.Filter = true, FilterVersion
		}
	case errors.As(err, &rl):
		cur.LastError = err.Error()
		cur.WaitUntil = now + rl.After.Milliseconds()
	case errors.Is(err, ErrSignInAgain), errors.Is(err, ErrUnauthorized):
		cur.SignInAgain = true
		if cur.Auth == AuthKey {
			cur.LastError = "Omi no longer accepts this key: paste a new one, or connect Omi again."
		} else {
			cur.LastError = ErrSignInAgain.Error()
		}
	case errors.Is(err, ErrForbidden):
		cur.LastError = "Omi did not allow reading your memories: connect Omi again and allow memories."
	default:
		cur.LastError = err.Error()
	}
	if serr := s.saveState(cur); serr != nil {
		s.log().Warn("could not save the Omi state", "component", "omi", "err", serr)
	}
	if err != nil {
		s.log().Warn("Omi read failed", "component", "omi", "err", err)
	} else if res.Added+res.Updated+res.Removed > 0 {
		s.log().Info("Omi read", "component", "omi", "added", res.Added, "updated", res.Updated,
			"skipped", res.Skipped, "removed", res.Removed, "pages", res.Pages)
	}
	return res.ReadResult, err
}

type readOutcome struct {
	ReadResult
	full bool
}

// token is the credential one read sends. An access token Omi stops taking
// early is renewed once; a key has nothing to renew.
type token struct {
	s       *Service
	value   string
	renewed bool
}

// do calls fn with the credential, and once more with a renewed one after a
// refusal.
func (t *token) do(ctx context.Context, fn func(bearer string) error) error {
	if t.value == "" {
		t.s.mu.Lock()
		v, err := t.s.bearer(ctx, false)
		t.s.mu.Unlock()
		if err != nil {
			return err
		}
		t.value = v
	}
	err := fn(t.value)
	if !errors.Is(err, ErrUnauthorized) || t.renewed {
		return err
	}
	t.renewed = true
	t.s.mu.Lock()
	c, cerr := t.s.loadCred(ctx)
	if cerr != nil || c.Auth != AuthOAuth {
		t.s.mu.Unlock()
		return err
	}
	v, rerr := t.s.bearer(ctx, true)
	t.s.mu.Unlock()
	if rerr != nil {
		return rerr
	}
	t.value = v
	return fn(v)
}

// read pages through get_memories, newest change first, filing each page in
// its own transaction. Once a full read is done, it stops at the first page
// with nothing new or changed.
func (s *Service) read(ctx context.Context, tok *token, fullDone bool) (readOutcome, []int64, error) {
	var out readOutcome
	var nodes []int64
	cursor := ""
	for out.Pages < MaxPages {
		var page Page
		err := tok.do(ctx, func(bearer string) (err error) {
			page, err = s.client().Memories(ctx, bearer, cursor, PageSize)
			return err
		})
		if err != nil {
			return out, nodes, err
		}
		out.Pages++
		mems := make([]store.OmiMemory, 0, len(page.Memories))
		for _, m := range page.Memories {
			if strings.TrimSpace(m.ID) == "" {
				out.Skipped++
				continue
			}
			// A noisy one is filed too, as a row with its reason and no
			// memory, so it is counted once and decided again on an edit.
			mems = append(mems, store.OmiMemory{ID: m.ID, Content: m.Content, Category: m.Category, At: m.At(), Noise: m.Noise()})
		}
		var saved store.OmiSaved
		if len(mems) > 0 {
			err = s.Store.WithTx(ctx, func(q store.Querier) error {
				var err error
				saved, err = store.SaveOmiMemories(ctx, q, mems, s.now().UnixMilli())
				return err
			})
			if err != nil {
				return out, nodes, err
			}
		}
		out.Added += saved.Added
		out.Updated += saved.Updated
		out.Unchanged += saved.Unchanged
		out.Deleted += saved.Deleted
		out.Skipped += saved.Skipped
		out.Removed += saved.Removed
		nodes = append(nodes, saved.Nodes...)
		if !page.More() {
			out.full = true
			break
		}
		if fullDone && saved.Seen() {
			break
		}
		cursor = page.NextCursor
	}
	return out, nodes, nil
}

// ReadSoon asks the loop for a read now (a connect, Read now in Settings).
// Before Run started, the read happens when it does.
func (s *Service) ReadSoon() {
	select {
	case s.wakeCh() <- struct{}{}:
	default:
	}
}

// Run reads Omi every Interval while connected, and at once when asked.
func (s *Service) Run(ctx context.Context) {
	wake := s.wakeCh()
	first := time.NewTimer(FirstLook)
	defer first.Stop()
	tick := time.NewTicker(Interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-first.C:
		case <-tick.C:
		}
		st, ok := s.loadState()
		if !ok || st.SignInAgain {
			continue
		}
		if st.WaitUntil > s.now().UnixMilli() {
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		_, _ = s.Read(rctx)
		cancel()
	}
}
