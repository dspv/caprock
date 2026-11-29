package brainbackup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

func TestKeyRoundTripsAndForgivesHowItIsTyped(t *testing.T) {
	k, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	s := k.String()
	if len(strings.ReplaceAll(s, "-", "")) != 56 || strings.Count(s, "-") != 13 {
		t.Fatalf("key text %q: want 56 characters in 14 groups", s)
	}
	for _, typed := range []string{s, strings.ToLower(s), strings.ReplaceAll(s, "-", " "), strings.ReplaceAll(s, "-", "\n")} {
		got, err := ParseKey(typed)
		if err != nil || got != k {
			t.Fatalf("ParseKey(%q) = %v, %v", typed, got, err)
		}
	}
	// 0 and 1 typed as O and I or L read back.
	swapped := strings.NewReplacer("0", "O", "1", "l").Replace(s)
	if got, err := ParseKey(swapped); err != nil || got != k {
		t.Fatalf("O for 0 and l for 1: %v", err)
	}
	// One wrong character is caught by the checksum.
	b := []byte(s)
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	if _, err := ParseKey(string(b)); !errors.Is(err, ErrBadKey) {
		t.Fatalf("a mistyped key read: %v", err)
	}
	for _, bad := range []string{"", s[:20], s + "A", "UUUU"} {
		if _, err := ParseKey(bad); !errors.Is(err, ErrBadKey) {
			t.Fatalf("ParseKey(%q) took it", bad)
		}
	}
}

func TestDeriveSeparatesTheKeys(t *testing.T) {
	var k Key
	k[0] = 1
	d := k.Derive()
	if len(d.Account) != 32 || len(d.Auth) != 64 {
		t.Fatalf("account %q auth %q", d.Account, d.Auth)
	}
	if AccountFor(d.Auth) != d.Account {
		t.Fatal("the account is not the hash of the auth token")
	}
	if strings.Contains(d.Auth, d.Account) || bytes.Contains([]byte(d.Auth), d.enc[:4]) {
		t.Fatal("derived values overlap")
	}
	var k2 Key
	k2[0] = 2
	if k2.Derive().Account == d.Account {
		t.Fatal("two keys share an account")
	}
	// Known answer, so the site's copy of AccountFor (caprock-web
	// functions/_lib/brainbackup.ts) can be held to the same bytes.
	if got := AccountFor("00"); got != "027d933f1b906b2db872432ef54ddf39" {
		t.Fatalf("AccountFor(\"00\") = %s", got)
	}
}

func sampleExport() store.BrainSnapshot {
	return store.BrainSnapshot{Format: 1, CreatedAt: 7, Nodes: []store.BrainSnapshotNode{
		{ID: 1, Kind: "decision", Title: "Back up 2nd Brain encrypted", CreatedAt: 1, UpdatedAt: 2},
		{ID: 2, Kind: "topic", Title: "Backups", CreatedAt: 1, UpdatedAt: 1},
	}, Edges: []store.BrainEdge{{From: 1, To: 2, Kind: "part_of", Weight: 1}}}
}

func TestSealOpensOnlyWithItsKeyAndUnchanged(t *testing.T) {
	k, _ := NewKey()
	d := k.Derive()
	file, err := Seal(d, sampleExport())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file, []byte("Backups")) || bytes.Contains(file, []byte("encrypted")) {
		t.Fatal("plaintext in the sealed file")
	}
	got, err := Open(d, file)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Nodes) != 2 || got.Nodes[0].Title != "Back up 2nd Brain encrypted" || len(got.Edges) != 1 {
		t.Fatalf("opened: %+v", got)
	}
	// Two seals of the same brain differ (a fresh nonce each time).
	again, _ := Seal(d, sampleExport())
	if bytes.Equal(again, file) {
		t.Fatal("the same nonce twice")
	}

	other, _ := NewKey()
	if _, err := Open(other.Derive(), file); !errors.Is(err, ErrOpen) {
		t.Fatalf("another key opened it: %v", err)
	}
	// Every byte flipped, header and body, fails to open.
	for _, i := range []int{4, 5, 10, headerLen, len(file) / 2, len(file) - 1} {
		bad := append([]byte{}, file...)
		bad[i] ^= 0x40
		if _, err := Open(d, bad); err == nil {
			t.Fatalf("a flipped byte at %d opened", i)
		}
	}
	// The same file filed under another account fails: the account is bound.
	moved := d
	moved.Account = other.Derive().Account
	if _, err := Open(moved, file); !errors.Is(err, ErrOpen) {
		t.Fatalf("a file moved to another account opened: %v", err)
	}
	if _, err := Open(d, file[:20]); !errors.Is(err, ErrFormat) {
		t.Fatalf("a short file: %v", err)
	}
}

// fakeServer is caprock-web's brain-backup functions as the client sees
// them: auth by the token's hash, a list, put, get and delete all.
type fakeServer struct {
	mu      sync.Mutex
	objects map[string][]byte // account/id
	off     bool
	calls   []string
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	if f.off {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":"not_enabled"}`)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/brain-backup/"), "/")
	account := parts[0]
	if AccountFor(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) != account {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		l := Listing{Backups: []Remote{}}
		for k, v := range f.objects {
			if a, id, _ := strings.Cut(k, "/"); a == account {
				l.Backups = append(l.Backups, Remote{ID: id, Size: int64(len(v))})
			}
		}
		_ = json.NewEncoder(w).Encode(l)
	case len(parts) == 1 && r.Method == http.MethodDelete:
		for k := range f.objects {
			if strings.HasPrefix(k, account+"/") {
				delete(f.objects, k)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	case len(parts) == 2 && r.Method == http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		f.objects[account+"/"+parts[1]] = b
		w.WriteHeader(http.StatusCreated)
	case len(parts) == 2 && r.Method == http.MethodGet:
		b, ok := f.objects[account+"/"+parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(b)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func newService(t *testing.T, srv *httptest.Server, clock *time.Time) *Service {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "caprock.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &Service{
		Store: st, Secret: secret.File{Path: filepath.Join(dir, Item.File)}, DataDir: dir,
		Client: &Client{Base: srv.URL + "/api/brain-backup"},
		Now:    func() time.Time { return *clock },
	}
}

func addMemory(t *testing.T, s *Service, title string) {
	t.Helper()
	if _, _, err := store.InsertBrainNode(context.Background(), s.Store.DB(), store.BrainNode{Kind: store.BrainIdea, Title: title}, s.now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func TestServiceBacksUpOnChangeAndRestoresElsewhere(t *testing.T) {
	ctx := context.Background()
	fake := &fakeServer{objects: map[string][]byte{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	clock := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	a := newService(t, srv, &clock)

	// Off: nothing goes.
	if did, err := a.backup(ctx, false); did || !errors.Is(err, errOff) {
		t.Fatalf("backup while off: %v %v", did, err)
	}
	key, err := a.TurnOn(ctx)
	if err != nil || key == "" {
		t.Fatalf("turn on: %q %v", key, err)
	}
	// Until "I saved it", still nothing.
	if did, _ := a.backup(ctx, false); did {
		t.Fatal("uploaded before the key was confirmed saved")
	}
	if err := a.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	addMemory(t, a, "The first memory")
	if did, err := a.backup(ctx, false); !did || err != nil {
		t.Fatalf("first backup: %v %v", did, err)
	}
	// The key never reaches the server, nor the memory in the clear.
	for k, v := range fake.objects {
		if strings.Contains(k, strings.ReplaceAll(key, "-", "")) || bytes.Contains(v, []byte("first memory")) {
			t.Fatal("the server saw the key or the brain")
		}
	}
	// Changed, but inside the gap: no second upload.
	addMemory(t, a, "A second memory")
	clock = clock.Add(time.Hour)
	if did, _ := a.backup(ctx, false); did {
		t.Fatal("a second backup within the gap")
	}
	clock = clock.Add(DefaultMinGap)
	if did, err := a.backup(ctx, false); !did || err != nil {
		t.Fatalf("backup after the gap: %v %v", did, err)
	}
	// Unchanged after the gap: not uploaded again.
	clock = clock.Add(DefaultMinGap)
	if did, _ := a.backup(ctx, false); did {
		t.Fatal("an unchanged brain was uploaded again")
	}
	if len(fake.objects) != 2 {
		t.Fatalf("%d objects on the server, want 2", len(fake.objects))
	}
	st := a.Status(ctx)
	if !st.On || !st.HasKey || st.LastID == "" || st.Error != "" || st.Server != strings.TrimPrefix(srv.URL, "http://") {
		t.Fatalf("status: %+v", st)
	}
	if got, _ := a.RevealKey(ctx); got != key {
		t.Fatal("the kept key is not the one shown")
	}

	// Another computer, with a brain of its own, restores with the typed key.
	b := newService(t, srv, &clock)
	addMemory(t, b, "Only on the second computer")
	l, err := b.List(ctx, strings.ToLower(key))
	if err != nil || len(l.Backups) != 2 || l.Backups[0].ID < l.Backups[1].ID {
		t.Fatalf("list: %+v %v", l, err)
	}
	res, err := b.Restore(ctx, key, l.Backups[0].ID, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 2 || !res.KeptKey {
		t.Fatalf("restore: %+v", res)
	}
	if _, err := os.Stat(res.Before); err != nil {
		t.Fatalf("no local copy before the restore: %v", err)
	}
	if n, _ := store.CountBrainMemories(ctx, b.Store.DB(), false); n != 3 {
		t.Fatalf("%d memories after merge, want 3", n)
	}
	if !b.Status(ctx).On {
		t.Fatal("keep did not turn the second computer's backup on")
	}
	// Replace leaves only the backup's.
	if _, err := b.Restore(ctx, "", l.Backups[1].ID, true, false); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.CountBrainMemories(ctx, b.Store.DB(), false); n != 1 {
		t.Fatalf("%d memories after replace, want 1", n)
	}
	// A wrong key lists nothing of this account and opens nothing.
	other, _ := NewKey()
	if l, err := b.List(ctx, other.String()); err != nil || len(l.Backups) != 0 {
		t.Fatalf("another key's list: %+v %v", l, err)
	}

	// Delete from cloud: every backup goes, and the key with it.
	if err := a.DeleteCloud(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.objects) != 0 {
		t.Fatalf("%d objects left after delete", len(fake.objects))
	}
	if st := a.Status(ctx); st.On || st.HasKey {
		t.Fatalf("after delete: %+v", st)
	}
}

func TestServiceSaysWhenTheServerIsOff(t *testing.T) {
	ctx := context.Background()
	fake := &fakeServer{objects: map[string][]byte{}, off: true}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	clock := time.Now()
	s := newService(t, srv, &clock)
	if _, err := s.TurnOn(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	addMemory(t, s, "x")
	if _, err := s.backup(ctx, false); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("server off: %v", err)
	}
	if st := s.Status(ctx); st.Error == "" {
		t.Fatal("the failure is not in the status")
	}
	// Turning off and on again keeps the key: no new one is shown.
	key, _ := s.RevealKey(ctx)
	_ = s.TurnOff()
	again, err := s.TurnOn(ctx)
	if err != nil || again != "" {
		t.Fatalf("turn on again: %q %v", again, err)
	}
	if k2, _ := s.RevealKey(ctx); k2 != key {
		t.Fatal("turning on again changed the key")
	}
}
