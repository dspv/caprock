package daemon

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/store"
)

// The current decisions a new session is handed are queued for the
// conflict check on use (ADR-063, amended 2026-12-01, third); the other
// memories handed are not, and nothing is called on the handoff's path.
func TestAHandoffQueuesItsDecisionsForTheCheckOnUse(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	auto := true
	calls := 0
	d.brain = &brain.Engine{Store: d.store, Now: func() time.Time { return now },
		Config: func() config.BrainConfig { return config.BrainConfig{Auto: &auto} },
		Runner: brain.RunnerFunc(func(context.Context, brain.Request) (brain.Result, error) { calls++; return brain.Result{}, nil })}
	said(t, d, "caprock", strings.Repeat("We settled on process liveness rather than a timeout. ", 12), now.Add(-2*time.Hour))
	dec, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: store.BrainDecision, Title: "Keep SQLite in WAL mode",
		Source: store.BrainSource{Project: "caprock"}, Manual: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: store.BrainFinding, Title: "The cache test shared a fixture",
		Source: store.BrainSource{Project: "caprock"}, Manual: true}, 2); err != nil {
		t.Fatal(err)
	}
	got := contextOf(t, d.handoff(ctx, hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock", SessionID: "s-new"}))
	if !strings.Contains(got, "Keep SQLite in WAL mode") {
		t.Fatalf("the decision was not handed: %q", got)
	}
	if q := d.brain.Queued(); !slices.Equal(q, []int64{dec.ID}) {
		t.Errorf("queued %v, want the decision %d only", q, dec.ID)
	}
	if calls != 0 {
		t.Errorf("%d calls on the handoff's path", calls)
	}
}
