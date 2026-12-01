package daemon

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/event"
)

func typedTexts(v []api.TypedMessage) []string {
	out := make([]string, 0, len(v))
	for _, m := range v {
		out = append(out, m.Text)
	}
	return out
}

// A message typed in is on the queue's typed list, with the id the send
// answered, until the session records a prompt that carries its words; a
// page loaded meanwhile reads it from GET …/queue (2026-12-01).
func TestQueueTypedUntilThePromptIsRecorded(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)

	res, err := q.Send(ctx, "s1", "run  the\ntests")
	if err != nil || !res.Sent || res.Typed == nil {
		t.Fatalf("send at the prompt: %+v %v", res, err)
	}
	if got := typedTexts(res.Queue.Typed); len(got) != 1 || got[0] != "run  the\ntests" {
		t.Fatalf("the answer's typed list: %q", got)
	}
	v, err := q.View(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Typed) != 1 || v.Typed[0].ID != res.Typed.ID {
		t.Fatalf("a reload reads %+v, want id %d", v.Typed, res.Typed.ID)
	}

	// Claude Code records it (spacing folded): it leaves the list, and the
	// change is published.
	sub := d.bus.Subscribe(64)
	defer sub.Unsubscribe()
	hook(t, q, d, "s1", event.KindTurnUser, map[string]any{"prompt": "run the tests"}, false)
	if v, _ := q.View(ctx, "s1"); len(v.Typed) != 0 {
		t.Fatalf("recorded, still typed: %+v", v.Typed)
	}
	waitQueue(t, "a queue frame with nothing typed", func() bool {
		for {
			select {
			case fr := <-sub.C:
				if qv, ok := fr.Data.(api.QueueView); ok && qv.SessionID == "s1" && qv.Typed != nil && len(qv.Typed) == 0 {
					return true
				}
			default:
				return false
			}
		}
	})
}

// Claude Code holds what is typed while its turn runs and submits it, joined
// into one prompt, when the turn ends: one prompt settles several; a slash
// command is never kept; and what no prompt carried goes once the turn that
// was running when it was typed has ended (typedAfterStop).
func TestQueueTypedSettledByAJoinedPromptOrAfterTheStop(t *testing.T) {
	q, f, d := newTestQueue(t)
	set(f, f.owned, "s1", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)

	unlock := q.lock("s1")
	for _, s := range []string{"first", "second", "/compact"} {
		if err := q.typeLocked("s1", s, ""); err != nil {
			t.Fatal(err)
		}
	}
	unlock()
	if got := typedTexts(q.typedList("s1")); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("typed %q", got)
	}
	hook(t, q, d, "s1", event.KindTurnUser, map[string]any{"prompt": "first\nsecond"}, false)
	if got := q.typedList("s1"); len(got) != 0 {
		t.Fatalf("one joined prompt left %+v", got)
	}

	unlock = q.lock("s1")
	if err := q.typeLocked("s1", "taken mid-turn", ""); err != nil {
		t.Fatal(err)
	}
	unlock()
	q.afterStop = 5 * time.Millisecond
	hook(t, q, d, "s1", event.KindAgentStop, nil, false)
	waitQueue(t, "the unrecorded message to go after the Stop", func() bool { return len(q.typedList("s1")) == 0 })
}

// An older page reads the queue as before; a newer one finds the typed key
// in every answer, empty when nothing waits — which tells it the daemon
// keeps the list.
func TestQueueViewAlwaysCarriesTyped(t *testing.T) {
	q, f, _ := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	for _, id := range []string{"s1", "gone"} {
		v, err := q.View(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(v)
		var m map[string]json.RawMessage
		_ = json.Unmarshal(raw, &m)
		if string(m["typed"]) != "[]" {
			t.Fatalf("%s: typed is %s, want []", id, m["typed"])
		}
	}
}
