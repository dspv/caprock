package daemon

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
)

// Turning building on wakes the reader at once, on the engine's own
// goroutine; saying yes again (a double click) or changing a limit while it
// is on does not wake it a second time.
func TestBrainTurnedOnWakesOnceAtOnce(t *testing.T) {
	d := &Daemon{log: quietLog(), store: memStore(t), bus: bus.New(), opt: Options{DataDir: t.TempDir()}}
	// Every reading of the clock is a millisecond later, so each wake leaves
	// its own last_wake.
	var tick atomic.Int64
	base := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	eng := &brain.Engine{
		Store: d.store, Bus: d.bus, Log: d.log,
		Now:    func() time.Time { return base.Add(time.Duration(tick.Add(1)) * time.Millisecond) },
		Config: func() config.BrainConfig { return d.config().Brain },
		Runner: brain.RunnerFunc(func(context.Context, brain.Request) (brain.Result, error) {
			t.Error("the real reader must not be called here")
			return brain.Result{}, nil
		}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	eng.Start(ctx)
	b := &brainAdapter{d: d, eng: eng}

	if st := eng.Status(ctx); st.LastWake != 0 || st.NextWake != 0 {
		t.Fatalf("before the yes: last_wake %d, next_wake %d", st.LastWake, st.NextWake)
	}
	yes := true
	// The request's context ends as soon as the handler returns; the wake
	// must not depend on it.
	reqCtx, reqDone := context.WithCancel(context.Background())
	if err := b.Configure(reqCtx, api.BrainSettings{Auto: &yes}); err != nil {
		t.Fatal(err)
	}
	reqDone()
	waitFor(t, "the first wake", func() bool { return eng.Status(ctx).LastWake != 0 })
	waitFor(t, "the wake to finish", func() bool { return !eng.Status(ctx).Running })
	first := eng.Status(ctx).LastWake
	if d.config().Brain.Since == 0 {
		t.Error("since was not set on the yes")
	}

	model := "sonnet"
	for _, set := range []api.BrainSettings{{Auto: &yes}, {Auto: &yes}, {Model: &model}} {
		if err := b.Configure(context.Background(), set); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(150 * time.Millisecond)
	st := eng.Status(ctx)
	if st.LastWake != first {
		t.Fatalf("a repeated yes woke the reader again: last_wake %d, then %d", first, st.LastWake)
	}
	if st.NextWake == 0 {
		t.Error("on, but no next_wake")
	}
}

// Read with and the models per agent are kept in config.json: "auto" is
// kept as "" (the default), a model set to "" goes back to the CLI's own,
// and a model for one agent leaves the others' as they were (ADR-103).
func TestBrainReaderSettingsAreKept(t *testing.T) {
	d := &Daemon{log: quietLog(), store: memStore(t), bus: bus.New(), opt: Options{DataDir: t.TempDir()}}
	eng := &brain.Engine{Store: d.store, Bus: d.bus, Log: d.log, Config: func() config.BrainConfig { return d.config().Brain }}
	b := &brainAdapter{d: d, eng: eng}
	ctx := context.Background()
	cursor, auto, reads := "cursor", "auto", 60
	if err := b.Configure(ctx, api.BrainSettings{Reader: &cursor, Models: &map[string]string{"cursor": "sonnet-4", "codex": "gpt-5-mini"}, DailyReads: &reads}); err != nil {
		t.Fatal(err)
	}
	c := d.config().Brain
	if c.Reader != "cursor" || c.Models["cursor"] != "sonnet-4" || c.Models["codex"] != "gpt-5-mini" || c.DailyReads != 60 {
		t.Fatalf("kept: %+v", c)
	}
	held := c.Models
	if err := b.Configure(ctx, api.BrainSettings{Reader: &auto, Models: &map[string]string{"cursor": ""}}); err != nil {
		t.Fatal(err)
	}
	c = d.config().Brain
	if c.Reader != "" || c.Models["cursor"] != "" || c.Models["codex"] != "gpt-5-mini" {
		t.Errorf("after auto and a cleared model: %+v", c)
	}
	if held["cursor"] != "sonnet-4" {
		t.Error("a config handed out before was written under its reader")
	}
	if c.ReadOlderOn() {
		t.Error("older sessions are read only once asked for")
	}
	yes, no := true, false
	if err := b.Configure(ctx, api.BrainSettings{ReadOlder: &yes}); err != nil {
		t.Fatal(err)
	}
	if loaded, err := config.Load(d.opt.DataDir); err != nil || !loaded.Brain.ReadOlderOn() {
		t.Errorf("read_older not kept: %+v %v", loaded.Brain, err)
	}
	if err := b.Configure(ctx, api.BrainSettings{ReadOlder: &no}); err != nil || d.config().Brain.ReadOlderOn() {
		t.Errorf("read_older not turned off: %v", err)
	}
	loaded, err := config.Load(d.opt.DataDir)
	if err != nil || loaded.Brain.Models["codex"] != "gpt-5-mini" || loaded.Brain.DailyReads != 60 {
		t.Errorf("saved: %+v %v", loaded.Brain, err)
	}
}

// A backfill within the recent window leaves the older sessions unread;
// one asked for past it, after its estimate, is the opt-in to them too
// (ADR-063, amended 2026-12-01).
func TestBrainBackfillPastTheWindowReadsOlderToo(t *testing.T) {
	d := &Daemon{log: quietLog(), store: memStore(t), bus: bus.New(), opt: Options{DataDir: t.TempDir()}}
	eng := &brain.Engine{Store: d.store, Bus: d.bus, Log: d.log, Config: func() config.BrainConfig { return d.config().Brain }}
	b := &brainAdapter{d: d, eng: eng}
	ctx := context.Background()
	yes := true
	if err := b.Configure(ctx, api.BrainSettings{Auto: &yes}); err != nil {
		t.Fatal(err)
	}
	days := int(brain.RecentWindow / (24 * time.Hour))
	if err := b.Backfill(ctx, days); err != nil {
		t.Fatal(err)
	}
	if c := d.config().Brain; c.BackfillSince == 0 || c.ReadOlderOn() {
		t.Fatalf("a backfill of the window: %+v", c)
	}
	if err := b.Backfill(ctx, 30); err != nil {
		t.Fatal(err)
	}
	if !d.config().Brain.ReadOlderOn() {
		t.Error("30 days asked for, yet the older sessions are left")
	}
}
