package peers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/remote/relaysrv"
)

// codeRelay is a relay on loopback, never the hosted one.
func codeRelay(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(relaysrv.New(nil))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// shownAt is a new computer's code desk at relay, whose joins are recorded.
type shownAt struct {
	desk *peers.CodeDesk
	mu   sync.Mutex
	keys []string
}

func (s *shownAt) used() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.keys...)
}

func codeDesk(t *testing.T, relay string, ttl time.Duration, joinErr error) *shownAt {
	t.Helper()
	s := &shownAt{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s.desk = peers.NewCodeDesk(peers.CodeOptions{
		Relay: func() string { return relay },
		Name:  "Mac mini",
		Base:  ctx,
		TTL:   ttl,
		Use: func(_ context.Context, key string) (peers.Joined, error) {
			s.mu.Lock()
			s.keys = append(s.keys, key)
			s.mu.Unlock()
			if joinErr != nil {
				return peers.Joined{}, joinErr
			}
			return peers.Joined{Controller: "ctrl", ControllerName: "MacBook", Status: "online"}, nil
		},
	})
	t.Cleanup(s.desk.Close)
	return s
}

func waitCode(t *testing.T, d *peers.CodeDesk, want func(peers.CodeState) bool, what string) peers.CodeState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := d.State()
		if want(st) {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: the code stands %+v", what, st)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func online(st peers.CodeState) bool { return st.RelayStatus == "online" }

// typing is the computer that types a code, at relay, counting the keys it
// made and withdrew.
type typing struct {
	made, withdrawn int
	key             string
}

func (ty *typing) opts(relays ...string) peers.CodeSendOptions {
	return peers.CodeSendOptions{
		Relays: relays,
		Name:   "MacBook",
		Key: func() (string, error) {
			ty.made++
			_, jk, err := remote.MakeJoinKey(remote.DefaultRelay)
			if err != nil {
				return "", err
			}
			ty.key = jk.String()
			return ty.key, nil
		},
		Withdraw: func() { ty.withdrawn++ },
	}
}

func TestACodeHandsOverAJoinKeyOnceAndOnlyToItsComputer(t *testing.T) {
	relay := codeRelay(t)
	s := codeDesk(t, relay, 0, nil)
	st, err := s.desk.New()
	if err != nil {
		t.Fatal(err)
	}
	if st.State != peers.JoinWaiting || st.ExpiresAt == 0 || st.Code == "" {
		t.Fatalf("new code = %+v", st)
	}
	waitCode(t, s.desk, online, "reaching the relay")

	ty := &typing{}
	// The hosted relay is listed second and never dialled: the code is found
	// at the first.
	sent, err := peers.SendCode(ctx5(t), strings.ToLower(st.Code), ty.opts(relay, "wss://relay.invalid"))
	if err != nil {
		t.Fatal(err)
	}
	if sent.Name != "Mac mini" || sent.Relay != relay || ty.made != 1 || ty.withdrawn != 0 {
		t.Fatalf("sent = %+v, made %d, withdrawn %d", sent, ty.made, ty.withdrawn)
	}
	got := waitCode(t, s.desk, func(c peers.CodeState) bool { return c.State == peers.JoinJoined }, "joining")
	if got.From != "MacBook" || got.Joined == nil || got.Joined.ControllerName != "MacBook" || got.Code != "" {
		t.Fatalf("after the join: %+v", got)
	}
	if keys := s.used(); len(keys) != 1 || keys[0] != ty.key {
		t.Fatalf("joined with %v, want the key %s", keys, ty.key)
	}
	// The state never carries the key.
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), ty.key) {
		t.Fatalf("the state carries the key: %s", b)
	}

	// Single use: the same code again reaches nothing, and no key is made.
	ty2 := &typing{}
	if _, err := peers.SendCode(ctx5(t), st.Code, ty2.opts(relay)); !errors.Is(err, peers.ErrCodeGone) && !errors.Is(err, peers.ErrCodeSpent) {
		t.Fatalf("a spent code: %v", err)
	}
	if ty2.made != 0 {
		t.Fatal("a spent code made a key")
	}
}

// What a compromised relay can do: it knows the nameplate (the rendezvous
// id is derived from it), so it can stand where the new computer waits and
// run the exchange with a password it guessed. The computer typing the code
// sees the confirmation fail, makes no key and sends nothing sealed; and a
// guess sent the other way is one wrong try of CodeTries.
func TestAPartyThatKnowsOnlyTheNameplateGetsNothing(t *testing.T) {
	relay := codeRelay(t)
	real := remote.JoinCode{Nameplate: "K7Q", Password: "4MZ81"}
	impostor := codeDesk(t, relay, 0, nil)
	if _, err := impostor.desk.Show(remote.JoinCode{Nameplate: real.Nameplate, Password: "ZZZZZ"}); err != nil {
		t.Fatal(err)
	}
	waitCode(t, impostor.desk, online, "the impostor reaching the relay")
	ty := &typing{}
	if _, err := peers.SendCode(ctx5(t), real.String(), ty.opts(relay)); !errors.Is(err, peers.ErrCodeMismatch) {
		t.Fatalf("against an impostor: %v", err)
	}
	if ty.made != 0 || len(impostor.used()) != 0 {
		t.Fatalf("an impostor got a key: made %d, used %v", ty.made, impostor.used())
	}
	if st := impostor.desk.State(); st.Wrong != 1 || st.State != peers.JoinWaiting {
		t.Fatalf("the impostor's desk: %+v", st)
	}
}

func TestWrongCodesBurnItAfterThreeTries(t *testing.T) {
	relay := codeRelay(t)
	s := codeDesk(t, relay, 0, nil)
	right := remote.JoinCode{Nameplate: "M2P", Password: "QRS45"}
	if _, err := s.desk.Show(right); err != nil {
		t.Fatal(err)
	}
	waitCode(t, s.desk, online, "reaching the relay")
	ty := &typing{}
	for i := range peers.CodeTries {
		wrong := remote.JoinCode{Nameplate: right.Nameplate, Password: "QRS4" + string("6789"[i])}
		_, err := peers.SendCode(ctx5(t), wrong.String(), ty.opts(relay))
		if i < peers.CodeTries-1 && !errors.Is(err, peers.ErrCodeMismatch) {
			t.Fatalf("wrong try %d: %v", i+1, err)
		}
		if i == peers.CodeTries-1 && !errors.Is(err, peers.ErrCodeMismatch) && !errors.Is(err, peers.ErrCodeSpent) {
			t.Fatalf("the burning try: %v", err)
		}
		if i < peers.CodeTries-1 {
			if st := s.desk.State(); st.Wrong != i+1 || st.State != peers.JoinWaiting {
				t.Fatalf("after %d wrong: %+v", i+1, st)
			}
		}
	}
	st := waitCode(t, s.desk, func(c peers.CodeState) bool { return c.State == peers.JoinFailed }, "burning")
	if !strings.Contains(st.Error, "too many times") || st.Code != "" {
		t.Fatalf("burned: %+v", st)
	}
	// The right code no longer works either, and no key was ever made.
	if _, err := peers.SendCode(ctx5(t), right.String(), ty.opts(relay)); !errors.Is(err, peers.ErrCodeSpent) && !errors.Is(err, peers.ErrCodeGone) {
		t.Fatalf("the right code after the burn: %v", err)
	}
	if ty.made != 0 || len(s.used()) != 0 {
		t.Fatalf("a burned code made or used a key: made %d, used %v", ty.made, s.used())
	}
}

func TestACodeExpiresAndCanBeWithdrawn(t *testing.T) {
	relay := codeRelay(t)
	s := codeDesk(t, relay, 400*time.Millisecond, nil)
	st, err := s.desk.New()
	if err != nil {
		t.Fatal(err)
	}
	waitCode(t, s.desk, func(c peers.CodeState) bool { return c.State == peers.JoinExpired }, "expiring")
	ty := &typing{}
	if _, err := peers.SendCode(ctx5(t), st.Code, ty.opts(relay)); !errors.Is(err, peers.ErrCodeGone) && !errors.Is(err, peers.ErrCodeSpent) {
		t.Fatalf("an expired code: %v", err)
	}

	s2 := codeDesk(t, relay, 0, nil)
	st2, _ := s2.desk.New()
	waitCode(t, s2.desk, online, "reaching the relay")
	s2.desk.Withdraw()
	if got := s2.desk.State(); got.State != peers.JoinNone {
		t.Fatalf("withdrawn: %+v", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := peers.SendCode(ctx5(t), st2.Code, ty.opts(relay))
		if errors.Is(err, peers.ErrCodeGone) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a withdrawn code still answers: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if ty.made != 0 {
		t.Fatal("a code nobody shows made a key")
	}
}

func TestAJoinThatFailsAfterTheCodeSaysWhy(t *testing.T) {
	relay := codeRelay(t)
	s := codeDesk(t, relay, 0, errors.New("could not reach its relay"))
	st, _ := s.desk.New()
	waitCode(t, s.desk, online, "reaching the relay")
	ty := &typing{}
	if _, err := peers.SendCode(ctx5(t), st.Code, ty.opts(relay)); err != nil {
		t.Fatal(err)
	}
	got := waitCode(t, s.desk, func(c peers.CodeState) bool { return c.State == peers.JoinFailed }, "failing")
	if got.Error != "could not reach its relay" {
		t.Fatalf("failed join: %+v", got)
	}
}

// Mixed versions: a typed code whose nameplate nobody shows — a mistyped
// one, or a new computer whose Caprock is too old to show codes — is "not
// found", never an error that looks like a fault; something at the nameplate
// that is not a code's rendezvous is the same; and an exchange of another
// version is refused by name.
func TestCodesAcrossVersionsFallBackCleanly(t *testing.T) {
	relay := codeRelay(t)
	ty := &typing{}
	if _, err := peers.SendCode(ctx5(t), remote.JoinCode{Nameplate: "N0N", Password: "EEEEE"}.String(), ty.opts(relay)); !errors.Is(err, peers.ErrCodeGone) {
		t.Fatalf("nobody at the nameplate: %v", err)
	}
	if !strings.Contains(peers.ErrCodeGone.Error(), "use a key instead") {
		t.Fatal("the not-found message does not point at the key")
	}

	// Something else at the nameplate: answers 404 to the code's routes.
	code := remote.JoinCode{Nameplate: "01D", Password: "AAAAA"}
	h := remote.NewHost(remote.Options{
		Relay:  relay,
		Keys:   remote.CodeKeys(code.Nameplate),
		Local:  "http://old.invalid",
		Client: remote.HandlerClient(http.NotFoundHandler()),
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.Run(ctx)
	deadline := time.Now().Add(5 * time.Second)
	for h.State().Status != "online" {
		if time.Now().After(deadline) {
			t.Fatal("the old host never reached the relay")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := peers.SendCode(ctx5(t), code.String(), ty.opts(relay)); !errors.Is(err, peers.ErrCodeGone) {
		t.Fatalf("an old Caprock at the nameplate: %v", err)
	}
	if ty.made != 0 {
		t.Fatal("a key was made for nobody")
	}
	if _, err := peers.SendCode(ctx5(t), "not a code", ty.opts(relay)); !errors.Is(err, remote.ErrNotJoinCode) {
		t.Fatalf("not a code: %v", err)
	}
}
