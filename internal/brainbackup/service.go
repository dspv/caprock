package brainbackup

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

// Item is where the recovery key is kept on this computer: the login
// keychain on macOS, else a 0600 file in the data directory (internal/secret).
var Item = secret.Item{Service: "dev.caprock.brainbackup", Label: "Caprock 2nd Brain backup recovery key", File: "brain-backup-key", Noun: "key"}

// StateFile, in the data directory, is the switch and what the last backup
// did. It holds no key.
const StateFile = "brain-backup.json"

// The schedule: the brain is looked at every Tick, and a backup is made
// when it changed since the last one and that one is at least MinGap old.
// So a day with changes gets at most four backups, and the server keeps the
// newest of each day (ADR-119). An unchanged brain is not uploaded again,
// which would push older versions out of what the server keeps.
const (
	DefaultTick   = 15 * time.Minute
	DefaultMinGap = 6 * time.Hour
	firstLook     = 2 * time.Minute
)

// beforeRestoreKeep is how many local copies made before a restore are kept.
const beforeRestoreKeep = 5

type state struct {
	On      bool `json:"on"`
	Pending bool `json:"pending,omitempty"` // a key was made and shown, not yet confirmed saved
	// The last upload.
	LastAt   int64  `json:"last_at,omitempty"` // unix ms
	LastID   string `json:"last_id,omitempty"`
	LastSize int64  `json:"last_size,omitempty"`
	// LastHash is SHA-256 over the last uploaded export, its time left out;
	// Fingerprint is store.BrainFingerprint when it was taken.
	LastHash    string `json:"last_hash,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	CheckedAt   int64  `json:"checked_at,omitempty"`
	Error       string `json:"error,omitempty"`
	ErrorAt     int64  `json:"error_at,omitempty"`
}

// Status is GET /v1/brain/backup.
type Status struct {
	On      bool `json:"on"`
	Pending bool `json:"pending"`
	HasKey  bool `json:"has_key"`
	// KeyWhere says where the recovery key is kept on this computer.
	KeyWhere  secret.Where `json:"key_where"`
	LastAt    int64        `json:"last_at,omitempty"`
	LastID    string       `json:"last_id,omitempty"`
	LastSize  int64        `json:"last_size,omitempty"`
	CheckedAt int64        `json:"checked_at,omitempty"`
	Error     string       `json:"error,omitempty"`
	ErrorAt   int64        `json:"error_at,omitempty"`
	// Server is the host backups go to, for the disclosure line.
	Server string `json:"server"`
	// MinGapHours is the shortest time between two backups.
	MinGapHours int `json:"min_gap_hours"`
}

// Service runs the backup.
type Service struct {
	Store   *store.Store
	Secret  secret.Store
	DataDir string
	Client  *Client
	Log     *slog.Logger
	Now     func() time.Time
	Tick    time.Duration // DefaultTick when 0
	MinGap  time.Duration // DefaultMinGap when 0

	mu   sync.Mutex // the state file
	work sync.Mutex // one backup, restore or delete at a time
	kick chan struct{}
	once sync.Once
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) minGap() time.Duration {
	if s.MinGap > 0 {
		return s.MinGap
	}
	return DefaultMinGap
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s *Service) kicker() chan struct{} {
	s.once.Do(func() { s.kick = make(chan struct{}, 1) })
	return s.kick
}

func (s *Service) load() state {
	var st state
	b, err := os.ReadFile(filepath.Join(s.DataDir, StateFile))
	if err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func (s *Service) save(st state) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(s.DataDir, StateFile)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// update changes the state under the lock and saves it.
func (s *Service) update(fn func(*state)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.load()
	fn(&st)
	return s.save(st)
}

func (s *Service) key(ctx context.Context) (Key, bool, error) {
	if s.Secret == nil {
		return Key{}, false, errors.New("this build has no secret store")
	}
	v, err := s.Secret.Get(ctx)
	if err != nil {
		return Key{}, false, err
	}
	if strings.TrimSpace(v) == "" {
		return Key{}, false, nil
	}
	k, err := ParseKey(v)
	if err != nil {
		return Key{}, false, fmt.Errorf("the recovery key kept on this computer does not read: %w", err)
	}
	return k, true, nil
}

func (s *Service) server() string {
	u := s.Client.base()
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	host, _, _ := strings.Cut(u, "/")
	return host
}

// Status is the switch, the key's place and the last backup.
func (s *Service) Status(ctx context.Context) Status {
	s.mu.Lock()
	st := s.load()
	s.mu.Unlock()
	_, has, _ := s.key(ctx)
	return Status{
		On: st.On, Pending: st.Pending, HasKey: has, KeyWhere: secret.Locate(s.Secret),
		LastAt: st.LastAt, LastID: st.LastID, LastSize: st.LastSize, CheckedAt: st.CheckedAt,
		Error: st.Error, ErrorAt: st.ErrorAt, Server: s.server(), MinGapHours: int(s.minGap() / time.Hour),
	}
}

// TurnOn starts the backup. With no key on this computer it makes one,
// keeps it in the secret store and returns it to be shown once; nothing is
// uploaded until Confirm says the user saved it. With a key already here
// it switches on again with that key and returns "".
func (s *Service) TurnOn(ctx context.Context) (string, error) {
	s.work.Lock()
	defer s.work.Unlock()
	_, has, err := s.key(ctx)
	if err != nil {
		return "", err
	}
	st := s.load()
	if has && !st.Pending {
		if err := s.update(func(st *state) { st.On = true }); err != nil {
			return "", err
		}
		s.Kick()
		return "", nil
	}
	k, err := NewKey()
	if err != nil {
		return "", err
	}
	if err := s.Secret.Set(ctx, k.String()); err != nil {
		return "", fmt.Errorf("the recovery key could not be kept on this computer: %w", err)
	}
	if err := s.update(func(st *state) { st.On, st.Pending = false, true }); err != nil {
		return "", err
	}
	return k.String(), nil
}

// Confirm is the user's "I saved it": the backup is on, and the first one
// is made now.
func (s *Service) Confirm(ctx context.Context) error {
	if _, has, err := s.key(ctx); err != nil {
		return err
	} else if !has {
		return errors.New("there is no recovery key on this computer; turn the backup on first")
	}
	if err := s.update(func(st *state) { st.On, st.Pending = true, false }); err != nil {
		return err
	}
	s.Kick()
	return nil
}

// TurnOff stops backing up. The key and the backups already made stay, so
// turning it on again carries on with the same key.
func (s *Service) TurnOff() error {
	err := s.update(func(st *state) { st.On, st.Pending = false, false })
	return err
}

// RevealKey is the recovery key kept here, for the owner who lost the copy
// they saved.
func (s *Service) RevealKey(ctx context.Context) (string, error) {
	k, has, err := s.key(ctx)
	if err != nil {
		return "", err
	}
	if !has {
		return "", errors.New("there is no recovery key on this computer")
	}
	return k.String(), nil
}

// Kick asks the loop to look now.
func (s *Service) Kick() {
	select {
	case s.kicker() <- struct{}{}:
	default:
	}
}

// Run looks at the brain every Tick until ctx ends, and backs it up when
// due. It does nothing while the backup is off.
func (s *Service) Run(ctx context.Context) {
	tick := s.Tick
	if tick <= 0 {
		tick = DefaultTick
	}
	t := time.NewTimer(firstLook)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.kicker():
		}
		if _, err := s.backup(ctx, false); err != nil && !errors.Is(err, errOff) && ctx.Err() == nil {
			s.log().Info("brain backup", "err", err)
		}
		t.Reset(tick)
	}
}

var errOff = errors.New("the cloud backup of 2nd Brain is off")

// BackupNow makes a backup at once, changed or not, gap or not.
func (s *Service) BackupNow(ctx context.Context) (Status, error) {
	_, err := s.backup(ctx, true)
	return s.Status(ctx), err
}

// exportHash is the export's digest with its time left out, so an unchanged
// brain hashes the same.
func exportHash(ex store.BrainSnapshot) string {
	ex.CreatedAt = 0
	b, _ := json.Marshal(ex)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// backup uploads one when due (or when forced) and reports whether it did.
func (s *Service) backup(ctx context.Context, force bool) (bool, error) {
	s.work.Lock()
	defer s.work.Unlock()
	st := s.load()
	if !st.On || st.Pending {
		return false, errOff
	}
	now := s.now()
	if !force && st.LastAt > 0 && now.Sub(time.UnixMilli(st.LastAt)) < s.minGap() {
		return false, nil
	}
	fp, err := store.BrainFingerprint(ctx, s.Store.DB())
	if err != nil {
		return false, err
	}
	if !force && fp == st.Fingerprint && st.LastAt > 0 {
		err := s.update(func(st *state) { st.CheckedAt = now.UnixMilli() })
		return false, err
	}
	k, has, err := s.key(ctx)
	if err != nil || !has {
		if err == nil {
			err = errors.New("the recovery key is missing from this computer's secret store; turn the backup off and on to make a new one")
		}
		return false, s.fail(now, err)
	}
	ex, err := store.SnapshotBrain(ctx, s.Store.DB(), now.UnixMilli())
	if err != nil {
		return false, s.fail(now, err)
	}
	hash := exportHash(ex)
	if !force && hash == st.LastHash {
		err := s.update(func(st *state) { st.Fingerprint, st.CheckedAt = fp, now.UnixMilli() })
		return false, err
	}
	d := k.Derive()
	file, err := Seal(d, ex)
	if err != nil {
		return false, s.fail(now, err)
	}
	id := IDFor(now)
	if err := s.Client.Put(ctx, d, id, file); err != nil {
		return false, s.fail(now, err)
	}
	err = s.update(func(st *state) {
		st.LastAt, st.LastID, st.LastSize = now.UnixMilli(), id, int64(len(file))
		st.LastHash, st.Fingerprint, st.CheckedAt = hash, fp, now.UnixMilli()
		st.Error, st.ErrorAt = "", 0
	})
	return true, err
}

func (s *Service) fail(now time.Time, err error) error {
	_ = s.update(func(st *state) { st.Error, st.ErrorAt, st.CheckedAt = err.Error(), now.UnixMilli(), now.UnixMilli() })
	return err
}

// derived is the typed key's, or this computer's when typed is "".
func (s *Service) derived(ctx context.Context, typed string) (Key, error) {
	if strings.TrimSpace(typed) != "" {
		return ParseKey(typed)
	}
	k, has, err := s.key(ctx)
	if err != nil {
		return Key{}, err
	}
	if !has {
		return Key{}, errors.New("type the recovery key you saved")
	}
	return k, nil
}

// List is the backups the key opens, newest first.
func (s *Service) List(ctx context.Context, typed string) (Listing, error) {
	k, err := s.derived(ctx, typed)
	if err != nil {
		return Listing{}, err
	}
	l, err := s.Client.List(ctx, k.Derive())
	if err != nil {
		return l, err
	}
	sort.Slice(l.Backups, func(i, j int) bool { return l.Backups[i].ID > l.Backups[j].ID })
	return l, nil
}

// RestoreResult is what a restore did.
type RestoreResult struct {
	store.BrainRestore
	// Before is the local copy of the brain taken first, a gzip'd export.
	Before string `json:"before"`
	// Kept is true when the typed key now backs up this computer too.
	KeptKey bool `json:"kept_key"`
}

// Restore downloads one backup, opens it with the key, copies this
// computer's brain aside, and writes the backup in: merged, or replacing
// what a backup holds. keep adopts the typed key for this computer's own
// backups when it has none yet.
func (s *Service) Restore(ctx context.Context, typed, id string, replace, keep bool) (RestoreResult, error) {
	var res RestoreResult
	k, err := s.derived(ctx, typed)
	if err != nil {
		return res, err
	}
	s.work.Lock()
	defer s.work.Unlock()
	d := k.Derive()
	file, err := s.Client.Get(ctx, d, id)
	if err != nil {
		return res, err
	}
	ex, err := Open(d, file)
	if err != nil {
		return res, err
	}
	now := s.now()
	before, err := s.copyBefore(ctx, now)
	if err != nil {
		return res, fmt.Errorf("the brain here could not be copied aside first, so nothing was restored: %w", err)
	}
	res.Before = before
	r, err := s.Store.RestoreBrain(ctx, ex, replace, now.UnixMilli())
	if err != nil {
		return res, err
	}
	res.BrainRestore = r
	if keep && strings.TrimSpace(typed) != "" {
		if _, has, err := s.key(ctx); err == nil && !has {
			if err := s.Secret.Set(ctx, k.String()); err == nil {
				res.KeptKey = true
				_ = s.update(func(st *state) { *st = state{On: true} })
				s.Kick()
			}
		}
	}
	return res, nil
}

// copyBefore writes the brain as it is now to the data directory, gzip'd
// JSON readable by this user only, and keeps the newest few.
func (s *Service) copyBefore(ctx context.Context, now time.Time) (string, error) {
	ex, err := store.SnapshotBrain(ctx, s.Store.DB(), now.UnixMilli())
	if err != nil {
		return "", err
	}
	dir := filepath.Join(s.DataDir, "brain-backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(dir, "before-restore-"+IDFor(now)+".json.gz")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	gz := gzip.NewWriter(f)
	err = json.NewEncoder(gz).Encode(ex)
	if cerr := gz.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "before-restore-*.json.gz"))
	sort.Strings(old)
	for len(old) > beforeRestoreKeep {
		_ = os.Remove(old[0])
		old = old[1:]
	}
	return p, nil
}

// DeleteCloud removes every backup of this computer's key from the server,
// then forgets the key here and turns the backup off.
func (s *Service) DeleteCloud(ctx context.Context) error {
	s.work.Lock()
	defer s.work.Unlock()
	k, has, err := s.key(ctx)
	if err != nil {
		return err
	}
	if !has {
		return errors.New("there is no recovery key on this computer, so no backups to delete from here")
	}
	if err := s.Client.DeleteAll(ctx, k.Derive()); err != nil {
		return err
	}
	if err := s.Secret.Delete(ctx); err != nil {
		return fmt.Errorf("the backups were deleted, but the key could not be removed from this computer: %w", err)
	}
	err = s.update(func(st *state) { *st = state{} })
	return err
}
