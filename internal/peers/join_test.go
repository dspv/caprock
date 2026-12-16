package peers_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
)

// desk is a join desk on the target's relay, pairing through m, with a
// controller key made here.
func desk(t *testing.T, tg *target, m *peers.Manager, ttl time.Duration) (*peers.JoinDesk, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ctrl := remote.HostID(pub)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	d := peers.NewJoinDesk(peers.JoinOptions{
		Relay:      func() string { return tg.set.Relay },
		Controller: func() string { return ctrl },
		Name:       "MacBook",
		Pair:       m.Pair,
		Base:       ctx,
		TTL:        ttl,
	})
	t.Cleanup(d.Close)
	return d, ctrl
}

// waitDesk waits for the rendezvous to reach its relay.
func waitDesk(t *testing.T, d *peers.JoinDesk) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for d.State().RelayStatus != "online" {
		if time.Now().After(deadline) {
			t.Fatalf("the rendezvous never reached the relay: %+v", d.State())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAJoinKeyLinksTheComputerOnceAndPreApprovesOnlyTheIssuer(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	d, ctrl := desk(t, tg, m, 0)
	k, err := d.New()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(k.Key, remote.JoinKeyPrefix) || k.State != peers.JoinWaiting || k.ExpiresAt == 0 {
		t.Fatalf("new key = %+v", k)
	}
	waitDesk(t, d)
	// The key is in the answer that made it and in no later one.
	st, _ := json.Marshal(d.State())
	jk, _ := remote.ParseJoinKey(k.Key)
	if strings.Contains(string(st), k.Key) || strings.Contains(string(st), string(jk.Secret)) {
		t.Fatalf("the state carries the key: %s", st)
	}

	var asked string
	j, err := peers.Join(ctx5(t), k.Key, peers.JoinWithOptions{
		Name: "mini",
		Link: func(_ context.Context, controller string) (string, error) {
			asked = controller
			return tg.link("123456"), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if asked != ctrl || j.Controller != ctrl || j.ControllerName != "MacBook" || j.Status != "online" {
		t.Fatalf("joined = %+v, asked for %q, want %q", j, asked, ctrl)
	}
	got := d.State()
	if got.State != peers.JoinJoined || got.Machine == nil || got.Machine.ID != tg.keys.HostID() || got.Joiner != "mini" {
		t.Fatalf("desk after the join = %+v", got)
	}
	if list := m.List(); len(list) != 1 || list[0].ID != tg.keys.HostID() {
		t.Fatalf("machines = %+v", list)
	}

	// Single use: the same key again reaches nothing.
	_, err = peers.Join(ctx5(t), k.Key, peers.JoinWithOptions{Name: "mini", Link: func(context.Context, string) (string, error) {
		t.Fatal("a spent key minted a second link")
		return "", nil
	}})
	if !errors.Is(err, peers.ErrJoinGone) && !errors.Is(err, peers.ErrJoinRefused) {
		t.Fatalf("a spent key: %v", err)
	}
}

func TestWrongSecretsBurnAJoinKey(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	d, _ := desk(t, tg, m, 0)
	k, err := d.New()
	if err != nil {
		t.Fatal(err)
	}
	waitDesk(t, d)
	jk, _ := remote.ParseJoinKey(k.Key)
	jk.Secret[0] ^= 0xff
	wrong := jk.String()
	for i := 0; i < peers.JoinTries; i++ {
		_, err := peers.Join(ctx5(t), wrong, peers.JoinWithOptions{Link: func(context.Context, string) (string, error) {
			t.Fatal("a wrong secret minted a link")
			return "", nil
		}})
		if !errors.Is(err, peers.ErrJoinRefused) {
			t.Fatalf("try %d: %v", i, err)
		}
	}
	if st := d.State(); st.State != peers.JoinFailed {
		t.Fatalf("after %d wrong secrets: %+v", peers.JoinTries, st)
	}
	// The right one no longer works either.
	if _, err := peers.Join(ctx5(t), k.Key, peers.JoinWithOptions{Link: func(context.Context, string) (string, error) { return tg.link("1"), nil }}); err == nil {
		t.Fatal("a burned key still joined")
	}
}

func TestAJoinKeyExpiresAndCanBeWithdrawn(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	d, _ := desk(t, tg, m, 400*time.Millisecond)
	if _, err := d.New(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for d.State().State != peers.JoinExpired {
		if time.Now().After(deadline) {
			t.Fatalf("never expired: %+v", d.State())
		}
		time.Sleep(20 * time.Millisecond)
	}

	d2, _ := desk(t, tg, m, 0)
	k, err := d2.New()
	if err != nil {
		t.Fatal(err)
	}
	waitDesk(t, d2)
	d2.Withdraw()
	if st := d2.State(); st.State != peers.JoinNone {
		t.Fatalf("after withdraw: %+v", st)
	}
	_, err = peers.Join(ctx5(t), k.Key, peers.JoinWithOptions{Link: func(context.Context, string) (string, error) { return tg.link("1"), nil }})
	if !errors.Is(err, peers.ErrJoinGone) {
		t.Fatalf("a withdrawn key: %v", err)
	}
}

// ADR-109: a key made for a server's setup script lives ServerJoinTTL, says
// it is a server's, and replaces an ordinary key (and the other way round).
func TestAServerKeyLivesAnHourAndReplacesTheOtherKind(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	d, _ := desk(t, tg, m, 0)
	plain, err := d.New()
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now()
	srv, err := d.NewServer()
	if err != nil {
		t.Fatal(err)
	}
	left := time.UnixMilli(srv.ExpiresAt).Sub(before)
	if !srv.Server || left < peers.ServerJoinTTL-time.Minute || left > peers.ServerJoinTTL+time.Minute {
		t.Fatalf("a server key: server=%v, open for %s", srv.Server, left)
	}
	if plain.Server || time.UnixMilli(plain.ExpiresAt).Sub(before) > peers.JoinTTL+time.Minute {
		t.Fatalf("an ordinary key: %+v", plain.JoinState)
	}
	if st := d.State(); !st.Server || st.State != peers.JoinWaiting {
		t.Fatalf("the open key: %+v", st)
	}
	// The ordinary key was withdrawn by the server's.
	_, err = peers.Join(ctx5(t), plain.Key, peers.JoinWithOptions{Link: func(context.Context, string) (string, error) { return tg.link("1"), nil }})
	if !errors.Is(err, peers.ErrJoinGone) {
		t.Fatalf("an ordinary key after a server's: %v", err)
	}
	if _, err := d.New(); err != nil {
		t.Fatal(err)
	}
	if st := d.State(); st.Server {
		t.Fatalf("an ordinary key after a server's still says server: %+v", st)
	}
}

func TestNoKeyWithoutAControllerIdentity(t *testing.T) {
	d := peers.NewJoinDesk(peers.JoinOptions{Controller: func() string { return "" }})
	if _, err := d.New(); !errors.Is(err, peers.ErrNoIdentity) {
		t.Fatalf("err = %v", err)
	}
}

// A server bought from Caprock (ADR-114) may boot while the daemon that made
// its key is restarting: the kept form reopens the same key on a new desk,
// and the original key string joins through it.
func TestAKeptServerKeyReopensAfterARestartAndStillJoinsOnce(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ctrl := remote.HostID(pub)
	newDesk := func() (*peers.JoinDesk, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		d := peers.NewJoinDesk(peers.JoinOptions{
			Relay:      func() string { return tg.set.Relay },
			Controller: func() string { return ctrl },
			Name:       "MacBook",
			Pair:       m.Pair,
			Base:       ctx,
			ServerTTL:  peers.OrderJoinTTL,
			// A server's key lists the computer under Servers.
			Server: func(id string) { _ = m.SetServer(id, true) },
		})
		return d, cancel
	}
	first, stop := newDesk()
	k, kept, err := first.NewKept()
	if err != nil {
		t.Fatal(err)
	}
	if !k.Server || time.Until(time.UnixMilli(kept.Expires)) < 23*time.Hour || kept.Expires != k.ExpiresAt {
		t.Fatalf("kept key = %+v, made %+v", kept, k.JoinState)
	}
	// Only the hash is kept: the secret is not in the kept form.
	jk, _ := remote.ParseJoinKey(k.Key)
	b, _ := json.Marshal(kept)
	if strings.Contains(string(b), k.Key) || bytesContain(kept.Hash, jk.Secret) || bytesContain(kept.Sign, jk.Secret) {
		t.Fatalf("the kept form carries the secret: %s", b)
	}
	// The daemon stops: the rendezvous is gone.
	first.Close()
	stop()

	second, stop2 := newDesk()
	t.Cleanup(stop2)
	t.Cleanup(second.Close)
	st, err := second.Reopen(kept)
	if err != nil || st.State != peers.JoinWaiting || st.ExpiresAt != kept.Expires || !st.Server {
		t.Fatalf("reopen = %+v, %v", st, err)
	}
	waitDesk(t, second)
	if _, err := peers.Join(ctx5(t), k.Key, peers.JoinWithOptions{Name: "ready-1", Link: func(context.Context, string) (string, error) {
		return tg.link("123456"), nil
	}}); err != nil {
		t.Fatal(err)
	}
	if got := second.State(); got.State != peers.JoinJoined || got.Machine == nil || !got.Machine.Server {
		t.Fatalf("after the join = %+v", got)
	}
	if list := m.List(); len(list) != 1 || !list[0].Server {
		t.Fatalf("a server that joined is not listed as one: %+v", list)
	}

	// An expired kept key does not open.
	kept.Expires = time.Now().Add(-time.Minute).UnixMilli()
	if _, err := second.Reopen(kept); !errors.Is(err, peers.ErrKeptExpired) {
		t.Fatalf("an expired kept key: %v", err)
	}
}

func bytesContain(b, sub []byte) bool {
	return len(sub) > 0 && strings.Contains(string(b), string(sub))
}
