package daemon

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// recordOnly stores a main-thread hook event without telling the queue: a
// Stop whose one delivery attempt found the turn still busy, or one that came
// while no daemon was listening.
func recordOnly(t *testing.T, d *Daemon, id string, kind event.Kind) {
	t.Helper()
	evSeq++
	raw, _ := json.Marshal(map[string]any{})
	ev := &event.Event{SessionID: id, Source: event.SourceHook, Kind: kind, Ts: time.Now().Add(time.Duration(evSeq) * time.Millisecond), Payload: raw}
	if _, err := store.InsertEvent(context.Background(), d.store.DB(), ev); err != nil {
		t.Fatal(err)
	}
}

// The owner, 2026-12-13 (translated): messages sent from the phone "get
// queued, hang there, and in the end are never sent". A message left in the
// queue of a session that sits at its prompt must not wait for a Stop that
// will not come: the next message sent goes after it at once, and the sweep
// types it in without one.
func TestQueueStrandedAtAnIdlePromptGoesInOnTheNextSend(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	hook(t, q, d, "s1", event.KindTurnUser, nil, false)
	if res, err := q.Send(ctx, "s1", "from the phone"); err != nil || res.Queued == nil {
		t.Fatalf("mid-turn = %+v, %v", res, err)
	}
	// The turn ended, but its delivery never ran.
	recordOnly(t, d, "s1", event.KindAgentStop)

	res, err := q.SendVia(ctx, "s1", "second from the phone", "phone")
	if err != nil {
		t.Fatal(err)
	}
	waitQueue(t, "the stranded message", func() bool { return f.got("s1") == "from the phone\r" })
	if res.Queued == nil || res.Queued.Text != "second from the phone" {
		t.Fatalf("the new message = %+v: it waits for the turn the stranded one started", res)
	}
	if l := queued(t, d, "s1"); len(l) != 1 || l[0].Text != "second from the phone" {
		t.Fatalf("queue = %+v", l)
	}
	// Its turn ends as usual: the next one goes in.
	hook(t, q, d, "s1", event.KindTurnUser, nil, false)
	hook(t, q, d, "s1", event.KindAgentStop, nil, false)
	waitQueue(t, "the second message", func() bool { return f.got("s1") == "from the phone\rsecond from the phone\r" })
}

func TestQueueSweepTypesAStrandedMessageIn(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	set(f, f.owned, "busy", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	hook(t, q, d, "busy", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	for _, id := range []string{"s1", "busy"} {
		hook(t, q, d, id, event.KindTurnUser, nil, false)
		if res, err := q.Send(ctx, id, "waiting in "+id); err != nil || res.Queued == nil {
			t.Fatalf("mid-turn = %+v, %v", res, err)
		}
	}
	recordOnly(t, d, "s1", event.KindAgentStop)
	// A session still starting (no hook yet) is left to its SessionStart.
	set(f, f.owned, "new", agents.AgentClaude)
	if _, err := store.AddQueuedVia(ctx, d.store.DB(), "new", "for the new one", "", time.Now()); err != nil {
		t.Fatal(err)
	}

	q.sweep(ctx)
	if got := f.got("new"); got != "" {
		t.Fatalf("typed into a session still starting: %q", got)
	}
	if got := f.got("s1"); got != "waiting in s1\r" {
		t.Fatalf("typed into the idle session: %q", got)
	}
	if got := f.got("busy"); got != "" {
		t.Fatalf("typed into a running turn: %q", got)
	}
	if l := queued(t, d, "busy"); len(l) != 1 {
		t.Fatalf("busy queue = %+v", l)
	}
	// Once typed, its turn counts as running: a second sweep adds nothing.
	q.sweep(ctx)
	if got := f.got("s1"); got != "waiting in s1\r" {
		t.Fatalf("typed twice: %q", got)
	}
}
