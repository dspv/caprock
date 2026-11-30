package brainbackup

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

func TestSubHashKnownAnswer(t *testing.T) {
	// The site's braincloud.ts is held to the same bytes.
	if got := SubHash(strings.Repeat("0", 64)); got != "60e05bd1b195af2f94112fa7197a5c88" {
		t.Fatalf("SubHash = %s", got)
	}
	if SubRef(strings.Repeat("0", 64)) != "brain-60e05bd1b195af2f94112fa7197a5c88" {
		t.Fatal("SubRef is not brain-<hash>")
	}
	tok, err := NewToken()
	if err != nil || !Token.MatchString(tok) {
		t.Fatalf("NewToken = %q, %v", tok, err)
	}
}

func TestSubscribeOpensTheLinkWithTheHashOnly(t *testing.T) {
	ctx := context.Background()
	fake := newFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	clock := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	s := newService(t, srv, &clock)

	if _, err := s.Subscribe(ctx, "week"); err == nil {
		t.Fatal("a period that is not month or year was taken")
	}
	u, err := s.Subscribe(ctx, "month")
	if err != nil {
		t.Fatal(err)
	}
	pu, _ := url.Parse(u)
	tok, _ := s.token(ctx)
	if pu.Host != "buy.example" || pu.Path != "/month" || pu.Query().Get("client_reference_id") != SubRef(tok) {
		t.Fatalf("payment link %s", u)
	}
	if strings.Contains(u, tok) {
		t.Fatal("the token itself is in the payment link")
	}
	// The token is in the secret store, never in the state file.
	b, _ := os.ReadFile(filepath.Join(s.DataDir, StateFile))
	if strings.Contains(string(b), tok) {
		t.Fatal("the token is in the state file")
	}
	v := s.Cloud(ctx)
	if !v.Waiting || v.Active || !v.HasToken || !v.OnSale {
		t.Fatalf("after Subscribe: %+v", v)
	}
	// A second click keeps the same token: one subscription per computer.
	u2, _ := s.Subscribe(ctx, "year")
	if p2, _ := url.Parse(u2); p2.Query().Get("client_reference_id") != SubRef(tok) || p2.Path != "/year" {
		t.Fatalf("second Subscribe: %s", u2)
	}
	// Paid: the poll sees it, and the wait is over.
	fake.mu.Lock()
	fake.paid[SubHash(tok)] = true
	fake.mu.Unlock()
	v, err = s.Refresh(ctx)
	if err != nil || !v.Active || v.Waiting || v.Period != "year" || v.RenewsAt != 1827532800 || v.ManageURL == "" {
		t.Fatalf("after paying: %+v %v", v, err)
	}
	if _, err := s.Subscribe(ctx, "year"); err == nil {
		t.Fatal("Subscribe again while active opened a second payment")
	}
	// The wait ends by itself after an hour unpaid.
	fake.paid = map[string]bool{}
	s2 := newService(t, srv, &clock)
	if _, err := s2.Subscribe(ctx, "year"); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(WaitFor + time.Minute)
	if v := s2.Cloud(ctx); v.Waiting {
		t.Fatal("still waiting after an hour")
	}

	// No payment links on the site: not on sale, nothing charged.
	fake.links = false
	s3 := newService(t, srv, &clock)
	if _, err := s3.Subscribe(ctx, "year"); !errors.Is(err, ErrNotOnSale) {
		t.Fatalf("no links: %v", err)
	}
}

func TestAnEndedSubscriptionStopsUploads(t *testing.T) {
	ctx := context.Background()
	fake := newFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	clock := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	s := newService(t, srv, &clock)
	if _, err := s.TurnOn(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	subscribe(t, s, fake)
	addMemory(t, s, "Paid for")
	if did, err := s.backup(ctx, false); !did || err != nil {
		t.Fatalf("paid backup: %v %v", did, err)
	}
	// Stripe ends it; the cached answer still says active until the server
	// refuses, and then it does not.
	fake.mu.Lock()
	fake.paid = map[string]bool{}
	fake.mu.Unlock()
	addMemory(t, s, "After the end")
	clock = clock.Add(DefaultMinGap)
	if _, err := s.backup(ctx, false); !errors.Is(err, ErrNotSubscribed) {
		t.Fatalf("upload after the end: %v", err)
	}
	if v := s.Cloud(ctx); v.Active {
		t.Fatal("a 402 left the subscription active")
	}
	clock = clock.Add(DefaultMinGap)
	if _, err := s.backup(ctx, false); !errors.Is(err, errUnpaid) {
		t.Fatalf("the next try: %v", err)
	}
	if _, err := s.SyncNow(ctx); !errors.Is(err, ErrNotSubscribed) {
		t.Fatalf("sync after the end: %v", err)
	}
	// Reading what is there stays allowed (the server decides for how long).
	if l, err := s.List(ctx, ""); err != nil || len(l.Backups) != 1 {
		t.Fatalf("list after the end: %+v %v", l, err)
	}
}

// The app shows the promised date, ended_at + 30 days, even when the site
// does not send it; the site's own restore_until (90 days) passes through.
func TestCloudViewPromisesThirtyDays(t *testing.T) {
	s := &Service{}
	ended := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC).Unix()
	v := s.cloudView(state{Cloud: cloudState{Sub: &CloudSub{Status: "canceled", EndedAt: ended, RestoreUntil: ended + 90*86400}}}, true)
	if v.RestorePromisedUntil != ended+30*86400 || v.RestoreUntil != ended+90*86400 {
		t.Fatalf("view: %+v", v)
	}
	v = s.cloudView(state{Cloud: cloudState{Sub: &CloudSub{Status: "canceled", EndedAt: ended, RestorePromisedUntil: ended + 31*86400}}}, true)
	if v.RestorePromisedUntil != ended+31*86400 {
		t.Fatalf("the site's date: %+v", v)
	}
	if v = s.cloudView(state{Cloud: cloudState{Sub: &CloudSub{Active: true}}}, true); v.RestorePromisedUntil != 0 {
		t.Fatalf("active: %+v", v)
	}
}

func uidOf(t *testing.T, s *Service, title string) string {
	t.Helper()
	var uid string
	if err := s.Store.DB().QueryRow(`SELECT uid FROM brain_nodes WHERE title = ?`, title).Scan(&uid); err != nil {
		t.Fatalf("%q: %v", title, err)
	}
	return uid
}

func has(t *testing.T, s *Service, title string) bool {
	t.Helper()
	var n int
	if err := s.Store.DB().QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE title = ?`, title).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func titleOf(t *testing.T, s *Service, uid string) string {
	t.Helper()
	var title string
	if err := s.Store.DB().QueryRow(`SELECT title FROM brain_nodes WHERE uid = ?`, uid).Scan(&title); err != nil {
		t.Fatalf("uid %s: %v", uid, err)
	}
	return title
}

func idOfTitle(t *testing.T, s *Service, title string) int64 {
	t.Helper()
	var id int64
	if err := s.Store.DB().QueryRow(`SELECT id FROM brain_nodes WHERE title = ?`, title).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Two computers of one brain, never on together: what each learns reaches
// the other through the cloud, merged by ADR-118's rules.
func TestCloudSyncTwoComputersThroughTheCloud(t *testing.T) {
	ctx := context.Background()
	fake := newFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	clock := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	// The Mac: backup on, subscribed.
	mac := newService(t, srv, &clock)
	mac.Name = func() string { return "Mac" }
	key, err := mac.TurnOn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := mac.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	subscribe(t, mac, fake)
	addMemory(t, mac, "Ship 2nd Brain Cloud on Monday")
	mac.round(ctx) // seals the token, pushes its changes, backs up
	if len(fake.sync) < 2 {
		t.Fatalf("after the Mac's round the server holds %d sync objects", len(fake.sync))
	}
	for k, v := range fake.sync {
		if strings.Contains(string(v), "Monday") || strings.Contains(k, "Monday") {
			t.Fatal("the server saw a memory in the clear")
		}
	}
	macTok, _ := mac.token(ctx)
	// The Mac goes to sleep. A PC restores with the key and keeps it: it
	// adopts the brain's subscription sealed in the account.
	pc := newService(t, srv, &clock)
	pc.Name = func() string { return "PC" }
	l, err := pc.List(ctx, key)
	if err != nil || len(l.Backups) != 1 {
		t.Fatalf("PC list: %+v %v", l, err)
	}
	if _, err := pc.Restore(ctx, key, l.Backups[0].ID, false, true); err != nil {
		t.Fatal(err)
	}
	pcTok, _ := pc.token(ctx)
	if pcTok != macTok || !pc.Cloud(ctx).Active {
		t.Fatalf("the PC did not adopt the subscription: %+v", pc.Cloud(ctx))
	}
	// The PC's own round pulls the Mac's segment (already merged by the
	// restore: nothing doubles), learns, and edits the Mac's memory.
	if _, err := pc.SyncRound(ctx); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.CountBrainMemories(ctx, pc.Store.DB(), false); n != 1 {
		t.Fatalf("PC holds %d memories after restore and sync, want 1", n)
	}
	uid := uidOf(t, mac, "Ship 2nd Brain Cloud on Monday")
	if uidOf(t, pc, "Ship 2nd Brain Cloud on Monday") != uid {
		t.Fatal("the PC holds the Mac's memory under another uid")
	}
	time.Sleep(3 * time.Millisecond) // changed_at is the store's real clock
	newTitle := "Ship 2nd Brain Cloud on Tuesday"
	if _, err := store.UpdateBrainNode(ctx, pc.Store.DB(), idOfTitle(t, pc, "Ship 2nd Brain Cloud on Monday"), store.BrainPatch{Title: &newTitle}, clock.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	addMemory(t, pc, "Learned on the PC while the Mac slept")
	res, err := pc.SyncRound(ctx)
	if err != nil || res.Pushed == 0 || res.Computers != 1 {
		t.Fatalf("PC round: %+v %v", res, err)
	}
	// The PC goes off; the Mac wakes and takes it all from the cloud.
	res, err = mac.SyncRound(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Updated counts the PC's edit, and may count the restored copy once
	// (a restore stamps it newer); the content is the same.
	if res.Added != 1 || res.Updated < 1 || !has(t, mac, "Learned on the PC while the Mac slept") || titleOf(t, mac, uid) != newTitle {
		t.Fatalf("Mac after the PC's changes: %+v, title %q", res, titleOf(t, mac, uid))
	}
	peer, _ := store.GetBrainSyncPeer(ctx, mac.Store.DB(), mustID(t, pc))
	if peer.Name != "PC" {
		t.Fatalf("the Mac knows the PC as %q", peer.Name)
	}
	// A second round finds nothing new either way: no echo.
	for i := 0; i < 2; i++ {
		r1, _ := mac.SyncRound(ctx)
		r2, _ := pc.SyncRound(ctx)
		if r1.Added+r1.Updated+r1.Deleted+r2.Added+r2.Updated+r2.Deleted != 0 {
			t.Fatalf("round %d changed something again: %+v %+v", i, r1, r2)
		}
	}
	// A delete on the Mac sticks on the PC.
	if err := store.DeleteBrainNode(ctx, mac.Store.DB(), idOfTitle(t, mac, "Learned on the PC while the Mac slept")); err != nil {
		t.Fatal(err)
	}
	if _, err := mac.SyncRound(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := pc.SyncRound(ctx); err != nil || res.Deleted != 1 || has(t, pc, "Learned on the PC while the Mac slept") {
		t.Fatalf("PC after the Mac's delete: %+v %v", res, err)
	}
	if _, err := pc.SyncRound(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mac.SyncRound(ctx); err != nil || has(t, mac, "Learned on the PC while the Mac slept") {
		t.Fatal("the delete came back")
	}

	// ADR-118's switch off on the PC: nothing moves from or to it.
	pc.ShareOn = func() bool { return false }
	addMemory(t, pc, "Kept on the PC")
	before := len(fake.sync)
	if _, err := pc.SyncRound(ctx); err != nil || len(fake.sync) != before {
		t.Fatalf("switch off still synced: %v", err)
	}
}

func mustID(t *testing.T, s *Service) string {
	t.Helper()
	id, err := store.BrainSyncID(context.Background(), s.Store.DB())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Many small rounds compact into one full segment, and a computer that
// joins late still gets everything.
func TestCloudSyncCompactsAndALateComputerGetsAll(t *testing.T) {
	ctx := context.Background()
	old := compactAt
	compactAt = 4
	defer func() { compactAt = old }()
	fake := newFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	clock := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	a := newService(t, srv, &clock)
	key, _ := a.TurnOn(ctx)
	_ = a.Confirm(ctx)
	subscribe(t, a, fake)
	for i := 0; i < 10; i++ {
		addMemory(t, a, "Memory number "+string(rune('A'+i)))
		if _, err := a.SyncRound(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.sealToken(ctx); err != nil {
		t.Fatal(err)
	}
	self := mustID(t, a)
	segs := 0
	for k := range fake.sync {
		if strings.Contains(k, "/"+self+"/") {
			segs++
		}
	}
	if segs > 4 {
		t.Fatalf("%d segments of one computer: not compacted", segs)
	}
	b := newService(t, srv, &clock)
	if err := b.Secret.Set(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := b.update(func(st *state) { st.On = true }); err != nil {
		t.Fatal(err)
	}
	b.adoptDue(ctx)
	if !b.Cloud(ctx).Active {
		t.Fatal("the late computer did not adopt the subscription")
	}
	if _, err := b.SyncRound(ctx); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.CountBrainMemories(ctx, b.Store.DB(), false); n != 10 {
		t.Fatalf("the late computer holds %d memories, want 10", n)
	}
}
