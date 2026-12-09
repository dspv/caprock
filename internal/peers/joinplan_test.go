package peers_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
)

// A key made with a plan (ADR-108 amended 2026-12-10): the plan stays on the
// computer that made it, not in the key; the new computer is told its steps
// over the rendezvous; and once it has linked, the desk hands the plan to the
// daemon, once, for that computer.
func TestAPlannedKeyCarriesItsStepsAndHandsThePlanOver(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	type handed struct {
		st    peers.Status
		plan  joinplan.Plan
		steps []joinplan.Step
	}
	got := make(chan handed, 2)
	d := peers.NewJoinDesk(peers.JoinOptions{
		Relay:      func() string { return tg.set.Relay },
		Controller: func() string { return remote.HostID(pub) },
		Name:       "MacBook",
		Pair:       m.Pair,
		Base:       ctx,
		Joined: func(st peers.Status, plan joinplan.Plan, steps []joinplan.Step) {
			got <- handed{st, plan, steps}
		},
	})
	t.Cleanup(d.Close)
	plan := joinplan.Plan{Tools: []string{joinplan.ToolNode}, AcceptBypass: true, Repos: []string{"https://github.com/o/private-app"}}
	steps := joinplan.Steps(plan, joinplan.Offer{})
	k, err := d.NewPlanned(plan, steps)
	if err != nil {
		t.Fatal(err)
	}
	if !k.Setup {
		t.Fatalf("the key's state does not say it sets up: %+v", k.JoinState)
	}
	// Nothing of the plan is in the key a person carries.
	jk, err := remote.ParseJoinKey(k.Key)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(k.Key, "private-app") || len(k.Key) > 140 || jk.Secret == nil {
		t.Fatalf("the key carries the plan: %q", k.Key)
	}
	waitDesk(t, d)

	j, err := peers.Join(ctx5(t), k.Key, peers.JoinWithOptions{Name: "pc", Link: func(context.Context, string) (string, error) {
		return tg.link("123456"), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range j.Steps {
		ids = append(ids, s.ID+"="+s.State)
	}
	if strings.Join(ids, ",") != "tool:node=pending,bypass=pending,repo:1=pending" {
		t.Fatalf("the new computer was told %v", ids)
	}
	h := <-got
	if h.st.ID != tg.keys.HostID() || len(h.plan.Repos) != 1 || !h.plan.AcceptBypass || len(h.steps) != 3 {
		t.Fatalf("handed over: %+v", h)
	}
	select {
	case again := <-got:
		t.Fatalf("handed over twice: %+v", again)
	default:
	}
	// The state never carries the plan's contents.
	b, _ := json.Marshal(d.State())
	if strings.Contains(string(b), "private-app") {
		t.Fatalf("the state carries the plan: %s", b)
	}
}

// A key without a plan tells the new computer no steps and hands nothing over.
func TestAPlainKeyHasNoSteps(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	d, _ := desk(t, tg, m, 0)
	k, err := d.New()
	if err != nil || k.Setup {
		t.Fatalf("%+v %v", k, err)
	}
	waitDesk(t, d)
	j, err := peers.Join(ctx5(t), k.Key, peers.JoinWithOptions{Name: "pc", Link: func(context.Context, string) (string, error) {
		return tg.link("123456"), nil
	}})
	if err != nil || len(j.Steps) != 0 {
		t.Fatalf("%+v %v", j, err)
	}
}
