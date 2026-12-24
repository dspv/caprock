package daemon

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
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
	if got := typedTexts(typedNow(t, q)); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("typed %q", got)
	}
	hook(t, q, d, "s1", event.KindTurnUser, map[string]any{"prompt": "first\nsecond"}, false)
	if got := typedNow(t, q); len(got) != 0 {
		t.Fatalf("one joined prompt left %+v", got)
	}

	unlock = q.lock("s1")
	if err := q.typeLocked("s1", "taken mid-turn", ""); err != nil {
		t.Fatal(err)
	}
	unlock()
	q.afterStop = 5 * time.Millisecond
	// hook stamps its events a little ahead (evSeq ms): the mark comes after
	// every one of them, as a real mark comes after the prompts before it.
	q.now = func() time.Time { return time.Now().Add(time.Minute) }
	hook(t, q, d, "s1", event.KindAgentStop, nil, false)
	waitQueue(t, "the unrecorded message to leave typed after the Stop", func() bool { return len(typedNow(t, q)) == 0 })
	// It does not vanish: it is listed as unrecorded, sent and not shown in
	// the transcript (2026-12-01).
	if got := typedTexts(unrecordedNow(t, q, "s1")); len(got) != 1 || got[0] != "taken mid-turn" {
		t.Fatalf("unrecorded %q", got)
	}
}

// typedNow is s1's typed list and unrecordedNow a session's unrecorded one, as the queue shows them.
func typedNow(t *testing.T, q *msgQueue) []api.TypedMessage {
	t.Helper()
	typed, _ := q.typedLists(context.Background(), "s1")
	return typed
}

func unrecordedNow(t *testing.T, q *msgQueue, id string) []api.TypedMessage {
	t.Helper()
	_, un := q.typedLists(context.Background(), id)
	return un
}

// record stores a main-thread event at ts, as the transcript tailer or a
// hook would, without telling the queue (the tailer never does).
func record(t *testing.T, d *Daemon, id string, src event.Source, kind event.Kind, ts time.Time, payload map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(payload)
	if _, err := store.InsertEvent(context.Background(), d.store.DB(), &event.Event{SessionID: id, Source: src, Kind: kind, Ts: ts, Payload: raw}); err != nil {
		t.Fatal(err)
	}
}

// typeIn types a message into s1 at its prompt, as Send does.
func typeIn(t *testing.T, q *msgQueue, id, text string) {
	t.Helper()
	unlock := q.lock(id)
	defer unlock()
	if err := q.typeLocked(id, text, ""); err != nil {
		t.Fatal(err)
	}
}

// A message Claude Code takes in mid-turn is written to the transcript as a
// queued_command attachment, which the tailer records as a main-thread
// turn.user with no hook: that record settles it, when the queue is read and
// when the turn's Stop is reviewed — it never turns unrecorded (gap 1 of
// #1191).
func TestQueueTypedSettledByAMidTurnTranscriptRecord(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)

	typeIn(t, q, "s1", "also check  the\nlogs")
	typeIn(t, q, "s1", "and the tests")
	record(t, d, "s1", event.SourceTranscript, event.KindTurnUser, time.Now(), map[string]any{"prompt": "also check the logs", "queued": true, "_from": "transcript"})
	v, err := q.View(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if got := typedTexts(v.Typed); len(got) != 1 || got[0] != "and the tests" {
		t.Fatalf("after the transcript's record the queue shows %q", got)
	}

	// The second one's record comes just before the Stop is reviewed: it is
	// settled, not marked unrecorded.
	q.afterStop = 20 * time.Millisecond
	hook(t, q, d, "s1", event.KindAgentStop, nil, false)
	record(t, d, "s1", event.SourceTranscript, event.KindTurnUser, time.Now(), map[string]any{"prompt": "and the tests", "queued": true})
	time.Sleep(60 * time.Millisecond)
	waitQueue(t, "the reviewed Stop to leave nothing", func() bool {
		return len(typedNow(t, q)) == 0 && len(unrecordedNow(t, q, "s1")) == 0
	})
}

// A prompt with the same words that was recorded well before the message
// was typed ("continue", sent twice) is an earlier message, not its record.
func TestQueueTypedNotSettledByAnOlderPrompt(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	record(t, d, "s1", event.SourceTranscript, event.KindTurnUser, time.Now().Add(-time.Minute), map[string]any{"prompt": "continue"})
	typeIn(t, q, "s1", "continue")
	v, err := q.View(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if got := typedTexts(v.Typed); len(got) != 1 {
		t.Fatalf("an older prompt settled it: %q", got)
	}
}

// Unrecorded is a clear end state, not a slow disappearance: it stays until
// a newer prompt is recorded (the conversation moved on), and an older page
// that reads only typed sees it go from there as before.
func TestQueueUnrecordedUntilANewerPrompt(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	typeIn(t, q, "s1", "lost one")
	q.afterStop = 5 * time.Millisecond
	sub := d.bus.Subscribe(64)
	defer sub.Unsubscribe()
	hook(t, q, d, "s1", event.KindAgentStop, nil, false)
	waitQueue(t, "a queue frame with the message unrecorded", func() bool {
		for {
			select {
			case fr := <-sub.C:
				if qv, ok := fr.Data.(api.QueueView); ok && qv.SessionID == "s1" && len(qv.Typed) == 0 && len(qv.Unrecorded) == 1 {
					return true
				}
			default:
				return false
			}
		}
	})
	if v, _ := q.View(ctx, "s1"); len(v.Unrecorded) != 1 || v.Unrecorded[0].Text != "lost one" {
		t.Fatalf("a reload reads %+v", v.Unrecorded)
	}
	hook(t, q, d, "s1", event.KindTurnUser, map[string]any{"prompt": "something else"}, false)
	waitQueue(t, "a newer prompt to clear it", func() bool { return len(unrecordedNow(t, q, "s1")) == 0 })
}

// The list outlives a restart of the daemon (gap 2 of #1191): a new queue on
// the same database lists the same messages under the same ids; a session
// that did not survive loses its own; and a Stop that came while no daemon
// listened is reviewed on start.
func TestQueueTypedRestoredAfterARestart(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	for _, id := range []string{"s1", "s2", "s3"} {
		set(f, f.owned, id, agents.AgentClaude)
		hook(t, q, d, id, event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	}
	res, err := q.Send(ctx, "s1", "still held")
	if err != nil || res.Typed == nil {
		t.Fatalf("send: %+v %v", res, err)
	}
	typeIn(t, q, "s2", "session gone")
	typeIn(t, q, "s3", "turn ended meanwhile")
	record(t, d, "s3", event.SourceHook, event.KindAgentStop, time.Now().Add(time.Second), nil)

	// The daemon restarts: s2's process did not survive it.
	f.mu.Lock()
	delete(f.owned, "s2")
	f.mu.Unlock()
	q2 := newMsgQueue(d)
	q2.sess = f
	q2.settle, q2.gap, q2.confirm, q2.startSettle, q2.noHooks = time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond, time.Hour
	q2.afterStop = time.Millisecond
	q2.now = func() time.Time { return time.Now().Add(time.Minute) }
	q2.startup(ctx)

	v, err := q2.View(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Typed) != 1 || v.Typed[0].ID != res.Typed.ID || v.Typed[0].Text != "still held" {
		t.Fatalf("after a restart s1 shows %+v, want id %d", v.Typed, res.Typed.ID)
	}
	if left, _ := store.ListTyped(ctx, d.store.DB(), "s2"); len(left) != 0 {
		t.Fatalf("the gone session kept %+v", left)
	}
	if got := typedTexts(unrecordedNow(t, q2, "s3")); len(got) != 1 || got[0] != "turn ended meanwhile" {
		t.Fatalf("s3 unrecorded %q", got)
	}
	// Still settled by the same rules: its prompt carries it.
	hook(t, q2, d, "s1", event.KindTurnUser, map[string]any{"prompt": "still held"}, false)
	if got := typedNow(t, q2); len(got) != 0 {
		t.Fatalf("restored, then recorded, still typed: %+v", got)
	}
	// A new message after the restart never reuses an id a page may hold.
	typeIn(t, q2, "s1", "after the restart")
	if got := typedNow(t, q2); len(got) != 1 || got[0].ID <= res.Typed.ID {
		t.Fatalf("the next id %+v after %d", got, res.Typed.ID)
	}
}

// A message typed 2 hours ago is no longer listed, and the sweep deletes it;
// a session's end deletes its own at once.
func TestQueueTypedExpiresAndEndsWithItsSession(t *testing.T) {
	q, f, d := newTestQueue(t)
	ctx := context.Background()
	set(f, f.owned, "s1", agents.AgentClaude)
	hook(t, q, d, "s1", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	typeIn(t, q, "s1", "old one")
	q.now = func() time.Time { return time.Now().Add(typedMaxAge + time.Minute) }
	if got := typedNow(t, q); len(got) != 0 {
		t.Fatalf("2 hours on, still listed: %+v", got)
	}
	q.prune(ctx)
	if left, _ := store.ListTyped(ctx, d.store.DB(), "s1"); len(left) != 0 {
		t.Fatalf("the sweep left %+v", left)
	}

	q.now = time.Now
	typeIn(t, q, "s1", "ends with it")
	f.mu.Lock()
	delete(f.owned, "s1")
	f.mu.Unlock()
	q.ended("s1")
	if left, _ := store.ListTyped(ctx, d.store.DB(), "s1"); len(left) != 0 {
		t.Fatalf("the ended session kept %+v", left)
	}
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

// A record that differs from what was typed in everything but its words
// still carries it: photos ahead of the words as `[Image #N]`, the words in
// a paste's tags, an emoji or a dash a terminal changed, a paste split in
// two (a stand's chat, 2026-12-24: a message sent with four photos stayed
// unrecorded after its reply). A message with no letter or digit is matched
// as before, and a prompt without the words carries nothing.
func TestCarriesTheWordsWhateverTheRecordAddsAround(t *testing.T) {
	at := time.Date(2026, 12, 24, 10, 14, 0, 0, time.UTC)
	typed := "[24.12.2026 12:34] R e d F o x 💄: Θέλω και μπλουζάκια \nΚαι τσάντες — και κάρτες\n> τι θέλεις να δείξεις στους πίνακες;"
	m := api.TypedMessage{ID: 1, Text: typed, At: at}
	records := map[string]string{
		"photos and paste tags":       "[Image #1] [Image #2] [Image #3] [Image #4] \n\n<pasted_content id=\"99f3\">\n" + typed + "\n</pasted_content id=\"99f3\">\n",
		"an emoji and a dash changed": "[24.12.2026 12:34] R e d F o x ??: Θέλω και μπλουζάκια Και τσάντες - και κάρτες > τι θέλεις να δείξεις στους πίνακες;",
		"a paste split in two":        "<pasted_content id=\"a\">[24.12.2026 12:34] R e d F o x 💄: Θέλω και μπλουζάκια</pasted_content id=\"a\"><pasted_content id=\"b\">Και τσάντες — και κάρτες\n> τι θέλεις να δείξεις στους πίνακες;</pasted_content id=\"b\">",
	}
	for name, prompt := range records {
		if !carries(prompt, at.Add(time.Second), m) {
			t.Errorf("%s: the record does not carry the message", name)
		}
	}
	if carries("[Image #1] something else entirely", at.Add(time.Second), m) {
		t.Error("a prompt without the words carries the message")
	}
	if carries(records["photos and paste tags"], at.Add(-time.Minute), m) {
		t.Error("a prompt older than the message carries it")
	}
	thumb := api.TypedMessage{ID: 2, Text: "👍", At: at}
	if !carries("👍", at, thumb) || carries("👎", at, thumb) {
		t.Error("a message with no letter or digit is not matched by its text")
	}
}
