package peers_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
)

// ADR-108 amended 2026-12-16: one Connect screen on both computers, and
// whichever side types the code, the two choose which one hosts.

func TestChooseHostRule(t *testing.T) {
	fresh := peers.CodeStanding{ID: "f", Name: "New Mac"}
	hub := peers.CodeStanding{ID: "h", Name: "MacBook", Reaches: 2}
	spoke := peers.CodeStanding{ID: "s", Name: "Win PC", ReachedBy: 1, Hub: "MacBook"}
	joiner := peers.CodeStanding{ID: "j", Name: "New Mac", Join: true}
	for _, c := range []struct {
		name         string
		typed, shown peers.CodeStanding
		linked       bool
		typedHosts   bool
		stop         string
	}{
		{"the typing side links others", hub, fresh, false, true, ""},
		{"the showing side links others", fresh, hub, false, false, ""},
		{"both fresh: the showing side hosts", fresh, fresh, false, false, ""},
		{"both fresh, the showing side said it joins", fresh, joiner, false, true, ""},
		{"both fresh, the typing side said it joins", joiner, fresh, false, false, ""},
		{"already linked", hub, fresh, true, false, "already connected"},
		{"each links others", hub, peers.CodeStanding{Name: "Office", Reaches: 1}, false, false, "both computers are already connected to others"},
		{"a hub and a spoke of another", hub, spoke, false, false, "both computers"},
		{"a spoke and a fresh one", spoke, fresh, false, false, "Win PC is connected to MacBook: connect the new computer from MacBook"},
	} {
		got, err := peers.ChooseHost(c.typed, c.shown, c.linked)
		if c.stop != "" {
			if !errors.Is(err, peers.ErrCodeRoles) || !strings.Contains(err.Error(), c.stop) {
				t.Errorf("%s: err %v, want one saying %q", c.name, err, c.stop)
			}
			continue
		}
		if err != nil || got != c.typedHosts {
			t.Errorf("%s: typed hosts %v (%v), want %v", c.name, got, err, c.typedHosts)
		}
	}
}

// hostingDesk is a code desk that can host: its key is recorded.
type hostingDesk struct {
	*shownAt
	mu    sync.Mutex
	stand peers.CodeStanding
	made  []string
}

func newHostingDesk(t *testing.T, relay string, stand peers.CodeStanding) *hostingDesk {
	t.Helper()
	h := &hostingDesk{shownAt: &shownAt{}, stand: stand}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h.desk = peers.NewCodeDesk(peers.CodeOptions{
		Relay: func() string { return relay },
		Name:  stand.Name,
		Base:  ctx,
		Use: func(_ context.Context, key string) (peers.Joined, error) {
			h.shownAt.mu.Lock()
			h.keys = append(h.keys, key)
			h.shownAt.mu.Unlock()
			return peers.Joined{Controller: "ctrl", ControllerName: "MacBook", Status: "online"}, nil
		},
		Standing: func() peers.CodeStanding {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.stand
		},
		Linked: func(string) bool { return false },
		Host: func() (string, error) {
			_, jk, err := remote.MakeJoinKey(remote.DefaultRelay)
			if err != nil {
				return "", err
			}
			h.mu.Lock()
			h.made = append(h.made, jk.String())
			h.mu.Unlock()
			return jk.String(), nil
		},
	})
	t.Cleanup(h.desk.Close)
	return h
}

func (h *hostingDesk) hosted() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.made...)
}

// typingAs is typing with a standing: a Caprock from 2026-12-16 on.
func (ty *typing) as(stand peers.CodeStanding, relays ...string) peers.CodeSendOptions {
	o := ty.opts(relays...)
	o.Name = stand.Name
	o.Standing = func() peers.CodeStanding { return stand }
	o.Linked = func(string) bool { return false }
	return o
}

func TestTheComputerThatShowsTheCodeHostsWhenItLinksOthers(t *testing.T) {
	relay := codeRelay(t)
	main := newHostingDesk(t, relay, peers.CodeStanding{ID: "main", Name: "MacBook", Reaches: 1})
	st, err := main.desk.New()
	if err != nil {
		t.Fatal(err)
	}
	waitCode(t, main.desk, online, "reaching the relay")

	// The new computer types the main one's code: it joins.
	ty := &typing{}
	sent, err := peers.SendCode(ctx5(t), st.Code, ty.as(peers.CodeStanding{ID: "new", Name: "Mac mini"}, relay))
	if err != nil {
		t.Fatal(err)
	}
	made := main.hosted()
	if sent.Direction != peers.CodeJoin || sent.Name != "MacBook" || len(made) != 1 || sent.Key != made[0] {
		t.Fatalf("sent = %+v, the main one made %v", sent, made)
	}
	if ty.made != 0 {
		t.Fatal("the joining side made a key of its own")
	}
	got := waitCode(t, main.desk, func(c peers.CodeState) bool { return c.State == peers.CodeHosted }, "hosting")
	if got.From != "Mac mini" || got.Code != "" || len(main.used()) != 0 {
		t.Fatalf("the main one after handing its key: %+v, used %v", got, main.used())
	}

	// Its own desk then follows the join with that key.
	nd := codeDesk(t, relay, 0, nil)
	if _, err := nd.desk.New(); err != nil {
		t.Fatal(err)
	}
	nd.desk.Adopt(sent.Name, sent.Key)
	joined := waitCode(t, nd.desk, func(c peers.CodeState) bool { return c.State == peers.JoinJoined }, "joining")
	if joined.From != "MacBook" || joined.Code != "" {
		t.Fatalf("the new one after adopting the key: %+v", joined)
	}
	if keys := nd.used(); len(keys) != 1 || keys[0] != sent.Key {
		t.Fatalf("the new one joined with %v", keys)
	}

	// Single use either way.
	if _, err := peers.SendCode(ctx5(t), st.Code, ty.as(peers.CodeStanding{ID: "x", Name: "Other"}, relay)); !errors.Is(err, peers.ErrCodeGone) && !errors.Is(err, peers.ErrCodeSpent) {
		t.Fatalf("a hosted code again: %v", err)
	}
}

func TestTheTypingSideHostsWhenItLinksOthers(t *testing.T) {
	relay := codeRelay(t)
	fresh := newHostingDesk(t, relay, peers.CodeStanding{ID: "new", Name: "Mac mini"})
	st, _ := fresh.desk.New()
	waitCode(t, fresh.desk, online, "reaching the relay")
	ty := &typing{}
	sent, err := peers.SendCode(ctx5(t), st.Code, ty.as(peers.CodeStanding{ID: "main", Name: "MacBook", Reaches: 2}, relay))
	if err != nil {
		t.Fatal(err)
	}
	if sent.Direction != peers.CodeHost || sent.Key != "" || ty.made != 1 || len(fresh.hosted()) != 0 {
		t.Fatalf("sent = %+v, made here %d, there %v", sent, ty.made, fresh.hosted())
	}
	waitCode(t, fresh.desk, func(c peers.CodeState) bool { return c.State == peers.JoinJoined }, "joining")
}

func TestTwoFreshComputersFollowTheWelcomeAnswerElseTheShowingSideHosts(t *testing.T) {
	relay := codeRelay(t)
	// Shown from the welcome's *I use Caprock on another computer*: it joins.
	welcome := newHostingDesk(t, relay, peers.CodeStanding{ID: "w", Name: "New Mac"})
	st, _ := welcome.desk.NewFor(true)
	if !st.Join {
		t.Fatalf("shown to join: %+v", st)
	}
	waitCode(t, welcome.desk, online, "reaching the relay")
	ty := &typing{}
	sent, err := peers.SendCode(ctx5(t), st.Code, ty.as(peers.CodeStanding{ID: "old", Name: "Old Mac"}, relay))
	if err != nil || sent.Direction != peers.CodeHost {
		t.Fatalf("typed into a code shown to join: %+v %v", sent, err)
	}

	// Neither said so: the showing side hosts.
	plain := newHostingDesk(t, relay, peers.CodeStanding{ID: "p", Name: "Studio"})
	st2, _ := plain.desk.New()
	waitCode(t, plain.desk, online, "reaching the relay")
	sent2, err := peers.SendCode(ctx5(t), st2.Code, ty.as(peers.CodeStanding{ID: "q", Name: "Air"}, relay))
	if err != nil || sent2.Direction != peers.CodeJoin || len(plain.hosted()) != 1 {
		t.Fatalf("two fresh: %+v %v", sent2, err)
	}
}

// Two computers that cannot be connected this way stop with one sentence on
// both screens; the try is not a wrong one, and the code keeps waiting.
func TestComputersLinkedToOthersStopWithOneSentence(t *testing.T) {
	relay := codeRelay(t)
	office := newHostingDesk(t, relay, peers.CodeStanding{ID: "o", Name: "Office", Reaches: 1})
	st, _ := office.desk.New()
	waitCode(t, office.desk, online, "reaching the relay")
	ty := &typing{}
	for range peers.CodeTries + 1 {
		_, err := peers.SendCode(ctx5(t), st.Code, ty.as(peers.CodeStanding{ID: "h", Name: "MacBook", Reaches: 2}, relay))
		if !errors.Is(err, peers.ErrCodeRoles) || !strings.Contains(err.Error(), "both computers are already connected to others") {
			t.Fatalf("two hubs: %v", err)
		}
	}
	got := waitCode(t, office.desk, func(c peers.CodeState) bool { return c.Notice != "" }, "the notice")
	if got.State != peers.JoinWaiting || got.Wrong != 0 || !strings.Contains(got.Notice, "already connected to others") {
		t.Fatalf("the code after the stop: %+v", got)
	}
	if ty.made != 0 || len(office.hosted()) != 0 {
		t.Fatal("a stopped exchange made a key")
	}
	// Already linked with each other.
	o := ty.as(peers.CodeStanding{ID: "n", Name: "Mac mini"}, relay)
	o.Linked = func(id string) bool { return id == "o" }
	if _, err := peers.SendCode(ctx5(t), st.Code, o); !errors.Is(err, peers.ErrCodeRoles) || !strings.Contains(err.Error(), "already connected") {
		t.Fatalf("already linked: %v", err)
	}
}

// Mixed versions: either side from before 2026-12-16 links as it did — the
// typing side hosts — except that a showing side linked with others does not
// join an older typing side: it says to update it, or to use a key.
func TestCodesAcrossVersionsKeepTheOldDirection(t *testing.T) {
	relay := codeRelay(t)

	// A new typing side, an older showing side (no standing in its answer).
	old := codeDesk(t, relay, 0, nil)
	st, _ := old.desk.New()
	waitCode(t, old.desk, online, "reaching the relay")
	ty := &typing{}
	sent, err := peers.SendCode(ctx5(t), st.Code, ty.as(peers.CodeStanding{ID: "n", Name: "Mac mini"}, relay))
	if err != nil || sent.Direction != peers.CodeHost || ty.made != 1 {
		t.Fatalf("new typing into old: %+v %v made %d", sent, err, ty.made)
	}
	waitCode(t, old.desk, func(c peers.CodeState) bool { return c.State == peers.JoinJoined }, "the old one joining")

	// An older typing side (no r: 1), a new showing side that is fresh.
	fresh := newHostingDesk(t, relay, peers.CodeStanding{ID: "f", Name: "New Mac"})
	st2, _ := fresh.desk.New()
	waitCode(t, fresh.desk, online, "reaching the relay")
	oldTy := &typing{}
	sent2, err := peers.SendCode(ctx5(t), st2.Code, oldTy.opts(relay))
	if err != nil || sent2.Direction != peers.CodeHost || oldTy.made != 1 || len(fresh.hosted()) != 0 {
		t.Fatalf("old typing into new: %+v %v", sent2, err)
	}
	waitCode(t, fresh.desk, func(c peers.CodeState) bool { return c.State == peers.JoinJoined }, "the new one joining")

	// An older typing side, a new showing side that links others: refused,
	// pointing at an update or a key; the key the old side made is withdrawn.
	hub := newHostingDesk(t, relay, peers.CodeStanding{ID: "h", Name: "MacBook", Reaches: 1})
	st3, _ := hub.desk.New()
	waitCode(t, hub.desk, online, "reaching the relay")
	oldTy2 := &typing{}
	if _, err := peers.SendCode(ctx5(t), st3.Code, oldTy2.opts(relay)); err == nil || !strings.Contains(err.Error(), "use a key") {
		t.Fatalf("old typing into a hub: %v", err)
	}
	if oldTy2.withdrawn != 1 || len(hub.used()) != 0 {
		t.Fatalf("the refused key: withdrawn %d, used %v", oldTy2.withdrawn, hub.used())
	}
	if got := hub.desk.State(); got.State != peers.JoinWaiting || got.Wrong != 0 || got.Notice == "" {
		t.Fatalf("the hub after an older typing side: %+v", got)
	}
}
