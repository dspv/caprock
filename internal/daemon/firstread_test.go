package daemon

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

func TestDoubled(t *testing.T) {
	for _, c := range []struct {
		at, v int64
		want  bool
	}{{0, 0, false}, {0, 1, true}, {1, 1, false}, {100, 199, false}, {100, 200, true}, {500_000, 510_000, false}} {
		if got := doubled(c.at, c.v); got != c.want {
			t.Errorf("doubled(%d, %d) = %v", c.at, c.v, got)
		}
	}
}

// Two importers read at once: each one's end drops the answers when events
// were stored since the last drop, the watch ends with the last of them, and
// a read that stored nothing (every ordinary start) drops nothing.
func TestFirstReadsDropTheAnswers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := store.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tb, _ := cost.Embedded()
	b := bus.New()
	rec := rollup.New(st, tb, b, nil)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := &Daemon{log: log, store: st, baseCtx: ctx}
	d.api = api.New(api.Deps{Store: st, Bus: b, Table: tb, Version: "test", Token: "tok", Now: time.Now})
	n := 0
	put := func() {
		n++
		ev := event.Event{SessionID: "s", Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Ts: time.Now(),
			Key: fmt.Sprint(n), Model: "claude-opus-5", Tokens: &event.TokenDelta{In: 10, Out: 20}}
		if _, err := rec.Record(ctx, &ev, rollup.SessionInfo{}); err != nil {
			t.Fatal(err)
		}
	}
	at := func() int64 { d.reads.mu.Lock(); defer d.reads.mu.Unlock(); return d.reads.at }
	version := func() int64 {
		v, err := store.EventsVersion(ctx, st.DB())
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	claude, codex := d.beginFirstRead(ctx), d.beginFirstRead(ctx)
	put()
	claude()
	claude() // the pass ended, then Run returned
	if at() != version() {
		t.Fatalf("answers dropped at %d, the store is at %d", at(), version())
	}
	d.reads.mu.Lock()
	pending := d.reads.pending
	d.reads.mu.Unlock()
	if pending != 1 {
		t.Fatalf("%d reads pending, want the other one", pending)
	}
	put()
	codex()
	if at() != version() {
		t.Fatalf("answers dropped at %d after the second read, the store is at %d", at(), version())
	}
	d.bg.Wait() // the watch counted the answers again and ended

	was := at()
	d.beginFirstRead(ctx)()
	d.bg.Wait()
	if at() != was {
		t.Fatal("a read that stored nothing dropped the answers")
	}
}

// An importer still waiting to start counts as reading: until it has said
// there is nothing to read, or its own first read ended, no one may take the
// computer for read.
func TestAReaderStillToStartIsReading(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := store.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tb, _ := cost.Embedded()
	d := &Daemon{log: slog.New(slog.NewTextHandler(io.Discard, nil)), store: st, baseCtx: ctx, whole: make(chan struct{})}
	d.api = api.New(api.Deps{Store: st, Bus: bus.New(), Table: tb, Version: "test", Token: "tok", Now: time.Now})
	if d.reads.going() {
		t.Fatal("reading before anything began")
	}
	own, handed := make(chan func(), 1), make(chan struct{})
	d.afterMoveRead(ctx, func(begun func()) {
		own <- d.beginFirstRead(ctx) // the importer's own
		begun()
		close(handed)
	})
	if !d.reads.going() {
		t.Error("not reading while the importer waits to start")
	}
	close(d.whole)
	<-handed
	if !d.reads.going() {
		t.Error("not reading during the importer's first read")
	}
	(<-own)()
	if d.reads.going() {
		t.Error("still reading after it")
	}
	d.bg.Wait()
}
