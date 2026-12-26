package pocket

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

// SecretItem is where the Pocket API key is kept: the macOS login keychain,
// or a 0600 file in the data directory (internal/secret). Never the
// database, config.json or a log.
var SecretItem = secret.Item{Service: "dev.caprock.pocket", Label: "Caprock Pocket key", File: "pocket-credential", Noun: "key"}

// StateFile is the connection's state in the data directory: no secret in it.
const StateFile = "pocket.json"

// How often Pocket is read while connected, and how much one read may take.
const (
	Interval = 30 * time.Minute
	// FirstLook is how long after the daemon starts the first read waits.
	FirstLook = 2 * time.Minute
	// MaxPages caps one read's listing: 50 pages of 100 recordings.
	MaxPages = 50
	// MaxDetails caps how many recordings one read opens for their summary;
	// the rest wait for the next read.
	MaxDetails = 200
	// settle is how long a recording may have no summary before it is filed
	// as having none: Pocket writes the summary after the upload.
	settle = 24 * time.Hour
)

// keyPattern is a Pocket API key's shape: pk_ and the rest, no spaces. Pocket
// documents only the prefix.
//
// Its length is bounded apart from it, in validKey: {8,500} compiles to five
// hundred copies of the class, 0.7 ms of every start of this program, each
// hook of every session included (2026-12-26).
var keyPattern = regexp.MustCompile(`^pk_[A-Za-z0-9._~+/=-]{8,}$`)

func validKey(key string) bool { return len(key) <= len("pk_")+500 && keyPattern.MatchString(key) }

// ErrNotConnected is a read asked for while Pocket is not connected.
var ErrNotConnected = errors.New("not connected to Pocket")

// ErrBadKey is a pasted key that is not a Pocket API key.
var ErrBadKey = errors.New("that is not a Pocket API key: it starts with pk_")

// state is pocket.json.
type state struct {
	ConnectedAt int64  `json:"connected_at"`
	LastReadAt  int64  `json:"last_read_at,omitempty"`
	LastOKAt    int64  `json:"last_ok_at,omitempty"`
	LastError   string `json:"last_error,omitempty"`
	// KeyRefused is set when Pocket no longer takes the key: reads stop
	// until the user pastes a new one.
	KeyRefused bool `json:"key_refused,omitempty"`
	// WaitUntil is when Pocket asked to be read again (unix ms).
	WaitUntil int64 `json:"wait_until,omitempty"`
	LastAdded int   `json:"last_added,omitempty"`
	// Hint is the key's first and last characters, so Settings never reads
	// the keychain to draw itself.
	Hint string `json:"hint,omitempty"`
	// Seen is each recording filed, by id, with the updated_at it had then:
	// one unchanged since is not opened again.
	Seen map[string]string `json:"seen,omitempty"`
}

// Status is what Settings shows.
type Status struct {
	Connected   bool          `json:"connected"`
	Hint        string        `json:"hint,omitempty"`
	Where       *secret.Where `json:"where,omitempty"`
	ConnectedAt int64         `json:"connected_at,omitempty"`
	LastReadAt  int64         `json:"last_read_at,omitempty"`
	LastOKAt    int64         `json:"last_ok_at,omitempty"`
	LastError   string        `json:"last_error,omitempty"`
	KeyRefused  bool          `json:"key_refused,omitempty"`
	Reading     bool          `json:"reading,omitempty"`
	LastAdded   int           `json:"last_added,omitempty"`
	// Memories is how many Pocket recordings 2nd Brain holds; Read how many
	// were ever read, Skipped how many of them were left out as noise,
	// SkippedBy by reason.
	Memories  int            `json:"memories"`
	Read      int            `json:"read"`
	Skipped   int            `json:"skipped"`
	SkippedBy map[string]int `json:"skipped_by,omitempty"`
	// Project is the 2nd Brain project Pocket recordings are filed under.
	Project string `json:"project"`
	Host    string `json:"host"`
}

// ReadResult is what one read did.
type ReadResult struct {
	Pages     int `json:"pages"`
	Opened    int `json:"opened"`
	Added     int `json:"added"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Deleted   int `json:"deleted"`
	Skipped   int `json:"skipped"`
	// Waiting is recordings with no summary yet, read again next time.
	Waiting int `json:"waiting"`
}

// Service connects Pocket, keeps its key and reads its recordings.
type Service struct {
	Store   *store.Store
	Secret  secret.Store
	DataDir string
	Client  *Client
	Log     *slog.Logger
	// Changed is told after a read changed 2nd Brain or the connection
	// changed, to publish a frame.
	Changed func()
	Now     func() time.Time

	mu      sync.Mutex // one read, one key change at a time
	reading bool
	wake    chan struct{}
	once    sync.Once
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

func (s *Service) key(ctx context.Context) (string, error) {
	if s.Secret == nil {
		return "", ErrNotConnected
	}
	v, err := s.Secret.Get(ctx)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", ErrNotConnected
	}
	return v, nil
}

func (s *Service) changed() {
	if s.Changed != nil {
		s.Changed()
	}
}

// hint is a key's first and last characters, the only part ever shown.
func hint(key string) string {
	if len(key) < 16 {
		return "pk_…"
	}
	return key[:6] + "…" + key[len(key)-4:]
}

// Status reports the connection for Settings.
func (s *Service) Status(ctx context.Context) Status {
	out := Status{Host: s.client().Host(), Project: store.ImportProjects[store.ImportedFromPocket]}
	if s.Store != nil {
		if c, err := store.CountImportSource(ctx, s.Store.DB(), store.ImportedFromPocket); err == nil {
			out.Memories, out.Read, out.Skipped = c.Memories, c.Read, c.Skipped
			if len(c.SkippedBy) > 0 {
				out.SkippedBy = c.SkippedBy
			}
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
	out.ConnectedAt, out.LastReadAt, out.LastOKAt = st.ConnectedAt, st.LastReadAt, st.LastOKAt
	out.LastError, out.KeyRefused, out.LastAdded, out.Hint = st.LastError, st.KeyRefused, st.LastAdded, st.Hint
	w := secret.Locate(s.Secret)
	out.Where = &w
	return out
}

// SetKey checks a pasted Pocket API key with one small read and, when Pocket
// takes it, keeps it and starts the first read. A new key keeps what was
// read with the one before.
func (s *Service) SetKey(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	key = strings.TrimSpace(strings.TrimPrefix(key, "Bearer "))
	if !validKey(key) {
		return ErrBadKey
	}
	if s.Secret == nil {
		return errors.New("no place to keep the key on this computer")
	}
	if _, err := s.client().List(ctx, key, 1, 1); err != nil {
		switch {
		case errors.Is(err, ErrUnauthorized):
			return errors.New("this key was not accepted by Pocket: copy it again in the Pocket app")
		case errors.Is(err, ErrForbidden):
			return errors.New("this key may not read recordings: make one with read access in the Pocket app")
		}
		return err
	}
	s.mu.Lock()
	if err := s.Secret.Set(ctx, key); err != nil {
		s.mu.Unlock()
		return err
	}
	old, _ := s.loadState()
	st := state{ConnectedAt: s.now().UnixMilli(), Hint: hint(key), Seen: old.Seen}
	err := s.saveState(st)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.log().Info("Pocket connected", "component", "pocket")
	s.changed()
	s.ReadSoon()
	return nil
}

// Disconnect stops the reads and deletes the stored key and state; with
// memories, also every Pocket recording in 2nd Brain. It never writes to
// Pocket: the key is deleted there by the user.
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
			n, err = store.DeleteImports(ctx, q, store.ImportedFromPocket)
			return err
		})
		if err != nil {
			return 0, err
		}
	}
	s.log().Info("Pocket disconnected", "component", "pocket", "memories_removed", n)
	s.changed()
	return n, nil
}

// Read reads Pocket's recordings now and files what is new or changed.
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
	key, err := s.key(ctx)
	if err != nil {
		s.mu.Unlock()
		return ReadResult{}, err
	}
	s.reading = true
	s.mu.Unlock()
	s.changed()

	seen := map[string]string{}
	for k, v := range st.Seen {
		seen[k] = v
	}
	res, err := s.read(ctx, key, seen)

	s.mu.Lock()
	defer func() {
		s.reading = false
		s.mu.Unlock()
		s.changed()
	}()
	cur, ok := s.loadState()
	if !ok {
		// Disconnected while reading.
		return res, ErrNotConnected
	}
	now := s.now().UnixMilli()
	cur.LastReadAt = now
	cur.Seen = seen // how far it got, also when it did not end
	var rl *RateLimited
	switch {
	case err == nil:
		cur.LastOKAt, cur.LastError, cur.KeyRefused, cur.WaitUntil = now, "", false, 0
		cur.LastAdded = res.Added
	case errors.As(err, &rl):
		cur.LastError = err.Error()
		cur.WaitUntil = now + rl.After.Milliseconds()
	case errors.Is(err, ErrUnauthorized):
		cur.KeyRefused = true
		cur.LastError = "Pocket no longer accepts this key: paste a new one."
	case errors.Is(err, ErrForbidden):
		cur.LastError = "Pocket did not allow this key to read recordings: paste a key with read access."
	default:
		cur.LastError = err.Error()
	}
	if serr := s.saveState(cur); serr != nil {
		s.log().Warn("could not save the Pocket state", "component", "pocket", "err", serr)
	}
	if err != nil {
		s.log().Warn("Pocket read failed", "component", "pocket", "err", err)
	} else if res.Added+res.Updated > 0 {
		s.log().Info("Pocket read", "component", "pocket", "added", res.Added, "updated", res.Updated,
			"skipped", res.Skipped, "pages", res.Pages)
	}
	return res, err
}

// read lists every recording, page by page, and files each one that is new
// or changed since it was filed (seen, updated in place). A recording whose
// summary the list does not carry is opened for it, at most MaxDetails a read.
func (s *Service) read(ctx context.Context, key string, seen map[string]string) (ReadResult, error) {
	var out ReadResult
	listed := map[string]bool{}
	complete := false
	for page := 1; page <= MaxPages; page++ {
		p, err := s.client().List(ctx, key, page, PageSize)
		if err != nil {
			return out, err
		}
		out.Pages++
		var items []store.ImportItem
		var marks [][2]string
		for _, r := range p.Data {
			id := strings.TrimSpace(r.ID)
			if id == "" {
				continue
			}
			listed[id] = true
			if v, ok := seen[id]; ok && v == r.UpdatedAt && r.UpdatedAt != "" {
				out.Unchanged++
				continue
			}
			sum := r.Summary()
			if sum.Empty() && len(r.SummaryErrors) == 0 && out.Opened < MaxDetails {
				full, err := s.client().Recording(ctx, key, id)
				if errors.Is(err, ErrNotFound) {
					continue
				}
				if err != nil {
					return out, err
				}
				out.Opened++
				sum = full.Summary()
				if len(full.SummaryErrors) > 0 {
					r.SummaryErrors = full.SummaryErrors
				}
			}
			it, ready := s.item(r, sum)
			if !ready {
				out.Waiting++
				continue
			}
			items = append(items, it)
			marks = append(marks, [2]string{id, r.UpdatedAt})
		}
		if len(items) > 0 {
			var saved store.ImportSaved
			err := s.Store.WithTx(ctx, func(q store.Querier) error {
				var err error
				saved, err = store.SaveImportItems(ctx, q, store.ImportedFromPocket, items, s.now().UnixMilli())
				return err
			})
			if err != nil {
				return out, err
			}
			out.Added += saved.Added
			out.Updated += saved.Updated
			out.Unchanged += saved.Unchanged
			out.Deleted += saved.Deleted
			out.Skipped += saved.Skipped
			for _, m := range marks {
				seen[m[0]] = m[1]
			}
		}
		if !p.More() {
			complete = true
			break
		}
	}
	if complete {
		// A recording no longer listed was deleted in Pocket: forget it was
		// seen, so the map does not grow forever. Its memory stays until
		// the user deletes it (docs/pocket.md).
		for id := range seen {
			if !listed[id] {
				delete(seen, id)
			}
		}
	}
	return out, nil
}

// item is what 2nd Brain files of a recording; ready is false while Pocket
// may still be writing its summary.
func (s *Service) item(r Recording, sum Summary) (store.ImportItem, bool) {
	it := store.ImportItem{ID: r.ID, Title: sum.Title, At: r.At()}
	if it.Title == "" {
		it.Title = r.Title
	}
	if sum.Empty() {
		at := r.At()
		if c := parseTime(r.CreatedAt); c > at {
			at = c
		}
		if len(r.SummaryErrors) == 0 && (at == 0 || s.now().Sub(time.UnixMilli(at)) < settle) {
			return it, false
		}
		it.Noise = store.OmiSkipShort
		return it, true
	}
	it.Body = sum.Body()
	if omi.TooShort(strings.TrimSpace(sum.Markdown + " " + strings.Join(sum.Bullets, " "))) {
		it.Noise = store.OmiSkipShort
	}
	return it, true
}

// ReadSoon asks the loop for a read now (a connect, Read now in Settings).
// Before Run started, the read happens when it does.
func (s *Service) ReadSoon() {
	select {
	case s.wakeCh() <- struct{}{}:
	default:
	}
}

// Run reads Pocket every Interval while connected, and at once when asked.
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
		if !ok || st.KeyRefused {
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
