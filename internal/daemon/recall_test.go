package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/store"
)

// recallDaemon is a daemon whose Second Brain holds three findings from
// app-onboard-1 about a product called LuxRea, and thirty caprock findings
// about "work". The rebuild and the record run inline, so a test sees them.
func recallDaemon(t *testing.T) *Daemon {
	t.Helper()
	d := handoffDaemon(t, time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	d.recall.inline = true
	ctx := context.Background()
	for i, title := range []string{"LuxRea asks for a voice sample first", "LuxRea is priced per seat", "LuxRea runs its model on the phone"} {
		if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "finding", Title: title, Summary: "Found in onboarding.",
			Keywords: store.BrainKeywords{"LuxRea"},
			Source:   store.BrainSource{SessionID: fmt.Sprintf("zen-%d", i), Project: "app-onboard-1", Ts: time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC).UnixMilli()}}, 1); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 30 {
		if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "finding", Title: fmt.Sprintf("Work note %d", i),
			Keywords: store.BrainKeywords{"work"}, Source: store.BrainSource{SessionID: fmt.Sprintf("w-%d", i), Project: "caprock"}}, 1); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func prompt(session, text string) hookd.Payload {
	return hookd.Payload{HookEventName: "UserPromptSubmit", SessionID: session, Cwd: "/home/u/caprock", Prompt: text}
}

// recallOf reads a UserPromptSubmit reply in the shape Claude Code reads.
func recallOf(t *testing.T, reply []byte) string {
	t.Helper()
	if len(reply) == 0 {
		return ""
	}
	var out struct {
		H struct {
			Event string `json:"hookEventName"`
			Ctx   string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(reply, &out); err != nil {
		t.Fatalf("reply is not the shape Claude Code reads: %v (%s)", err, reply)
	}
	if out.H.Event != "UserPromptSubmit" {
		t.Fatalf("hookEventName = %q, want UserPromptSubmit", out.H.Event)
	}
	return out.H.Ctx
}

// The case this exists for: a caprock session asks about a product only
// app-onboard-1's sessions knew, and the prompt goes with what they found.
func TestAPromptNamingAnotherProjectsProductBringsItsMemories(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	got := recallOf(t, d.promptRecall(ctx, prompt("s-1", "have we looked at LuxRea before?")))
	if !strings.HasPrefix(got, store.BrainRecallHeader) {
		t.Fatalf("no recall, or no header: %q", got)
	}
	if n := strings.Count(got, "(app-onboard-1, 2026-11-24)"); n != 3 {
		t.Errorf("app-onboard-1 memories = %d, want 3: %q", n, got)
	}
	ins, err := store.BrainInjectionsOf(ctx, d.store.DB(), "s-1")
	if err != nil || len(ins) != 1 || len(ins[0].NodeIDs) != 3 || ins[0].Kind != store.BrainInjectionPrompt || ins[0].Runes == 0 {
		t.Fatalf("recorded %+v, %v", ins, err)
	}
	if p, m, _ := store.BrainRecalledSince(ctx, d.store.DB(), 0); p != 1 || m != 3 {
		t.Errorf("status counts %d prompts, %d memories", p, m)
	}
}

// "Werk" is not "work", and "work" is in thirty memories: neither names
// anything, and nothing is added or recorded.
func TestANearOrCommonWordBringsNothing(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	for _, text := range []string{"Werk on the voice sample", "let's get back to work", "/review LuxRea", "  "} {
		if reply := d.promptRecall(ctx, prompt("s-2", text)); reply != nil {
			t.Errorf("%q brought %s", text, reply)
		}
	}
	if ins, _ := store.BrainInjectionsOf(ctx, d.store.DB(), "s-2"); len(ins) != 0 {
		t.Errorf("recorded %+v", ins)
	}
}

// Each memory and each name at most once per session — kept across a
// daemon restart by brain_injections — and another session gets them anew.
func TestRecallIsOncePerSession(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	if recallOf(t, d.promptRecall(ctx, prompt("s-3", "LuxRea"))) == "" {
		t.Fatal("first prompt brought nothing")
	}
	if reply := d.promptRecall(ctx, prompt("s-3", "LuxRea again")); reply != nil {
		t.Errorf("a name came twice in a session: %s", reply)
	}
	d.recall = recallState{inline: true} // a restart forgets the memory, not the table
	if reply := d.promptRecall(ctx, prompt("s-3", "LuxRea once more")); reply != nil {
		t.Errorf("after a restart the name came again: %s", reply)
	}
	if recallOf(t, d.promptRecall(ctx, prompt("s-4", "LuxRea"))) == "" {
		t.Error("another session got nothing")
	}
}

// compacted is the SessionStart Claude Code sends once a session's context
// was compacted, and what it is answered.
func compacted(t *testing.T, d *Daemon, session string) string {
	t.Helper()
	return contextOf(t, d.handoff(context.Background(), hookd.Payload{
		HookEventName: "SessionStart", Source: "compact", SessionID: session, Cwd: "/home/u/caprock",
	}))
}

// A compaction takes the memories out of the context with everything else.
// The session gets back its repository's current decisions and what its
// prompts had brought, and the prompt after it neither repeats those nor is
// barred from anything else — a daemon restart in between included.
func TestACompactionGivesBackWhatTheSessionWasBrought(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "decision", Title: "Keep SQLite in WAL mode",
		Source: store.BrainSource{SessionID: "old", Project: "caprock"}}, 1); err != nil {
		t.Fatal(err)
	}
	if recallOf(t, d.promptRecall(ctx, prompt("s-c", "have we looked at LuxRea before?"))) == "" {
		t.Fatal("the prompt brought nothing")
	}
	for round := range 2 {
		got := compacted(t, d, "s-c")
		if !strings.HasPrefix(got, store.BrainPreamble) || !strings.Contains(got, "Keep SQLite in WAL mode") {
			t.Fatalf("round %d: no preamble or no current decision: %q", round, got)
		}
		if n := strings.Count(got, "(app-onboard-1, 2026-11-24)"); n != 3 || !strings.Contains(got, store.BrainRestoreHeader) {
			t.Errorf("round %d: %d of the prompt's memories came back, want 3: %q", round, n, got)
		}
		if reply := d.promptRecall(ctx, prompt("s-c", "LuxRea again")); reply != nil {
			t.Errorf("round %d: what was just given back came again: %s", round, reply)
		}
		d.recall = recallState{inline: true} // a daemon restart
		if reply := d.promptRecall(ctx, prompt("s-c", "and LuxRea once more")); reply != nil {
			t.Errorf("round %d: came again after a restart: %s", round, reply)
		}
	}
	if _, _, c, err := store.BrainUseSince(ctx, d.store.DB(), 0); err != nil || c.Injections != 2 || c.Memories != 8 {
		t.Errorf("counted %+v, %v; want 2 injections of 4 memories", c, err)
	}
}

// A compaction starts the session's allowance anew: the eight prompts that
// used it up are no longer in the context.
func TestACompactionStartsTheAllowanceAnew(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	for i := range recallMaxPerSession + 1 {
		name := fmt.Sprintf("Blorbix%d", i)
		if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "idea", Title: name + " idea",
			Keywords: store.BrainKeywords{name}, Source: store.BrainSource{Project: "other"}}, 1); err != nil {
			t.Fatal(err)
		}
	}
	d.recall.markDirty()
	d.recall.builtAt = time.Time{}
	for i := range recallMaxPerSession {
		if d.promptRecall(ctx, prompt("s-a", fmt.Sprintf("about Blorbix%d", i))) == nil {
			t.Fatalf("prompt %d brought nothing", i)
		}
	}
	last := prompt("s-a", fmt.Sprintf("about Blorbix%d", recallMaxPerSession))
	if d.promptRecall(ctx, last) != nil {
		t.Fatal("given past the limit")
	}
	if got := compacted(t, d, "s-a"); strings.Count(got, "idea (other") != store.BrainRestoreMax {
		t.Errorf("want the last %d memories back: %q", store.BrainRestoreMax, got)
	}
	if d.promptRecall(ctx, last) == nil {
		t.Error("the allowance did not start anew")
	}
}

// A memory replaced since, a session the experiment holds back and an
// excluded folder bring nothing back; recall switched off leaves the
// decisions alone.
func TestWhatACompactionDoesNotGiveBack(t *testing.T) {
	ctx := context.Background()
	brought := func(t *testing.T) *Daemon {
		d := recallDaemon(t)
		if d.promptRecall(ctx, prompt("s-n", "LuxRea?")) == nil {
			t.Fatal("the prompt brought nothing")
		}
		return d
	}
	t.Run("held back", func(t *testing.T) {
		d := brought(t)
		if err := store.UpsertSession(ctx, d.store.DB(), "s-n", store.SessionPatch{Project: "caprock"}); err != nil {
			t.Fatal(err)
		}
		if err := store.SetHandoff(ctx, d.store.DB(), "s-n", store.HandoffWithheld); err != nil {
			t.Fatal(err)
		}
		if got := compacted(t, d, "s-n"); got != store.BrainPreamble {
			t.Errorf("a held-back session got %q", got)
		}
	})
	t.Run("excluded folder", func(t *testing.T) {
		d := brought(t)
		d.opt.Config.Brain.Exclude = []string{"/home/u/caprock"}
		if got := compacted(t, d, "s-n"); got != store.BrainPreamble {
			t.Errorf("an excluded folder got %q", got)
		}
	})
	t.Run("recall off", func(t *testing.T) {
		d := brought(t)
		off := false
		d.opt.Config.MemoryRecall = &off
		if got := compacted(t, d, "s-n"); got != store.BrainPreamble {
			t.Errorf("with recall off and no decisions got %q", got)
		}
	})
	t.Run("replaced since", func(t *testing.T) {
		d := brought(t)
		if _, err := d.store.DB().ExecContext(ctx, `INSERT INTO brain_edges (src, dst, kind, weight, created_at)
			SELECT (SELECT MAX(id) FROM brain_nodes), id, 'supersedes', 1, 1 FROM brain_nodes WHERE title = 'LuxRea is priced per seat'`); err != nil {
			t.Fatal(err)
		}
		if got := compacted(t, d, "s-n"); strings.Contains(got, "priced per seat") || !strings.Contains(got, "voice sample") {
			t.Errorf("want the two memories that still hold: %q", got)
		}
	})
}

// At most recallMaxPerSession prompts of one session are given anything.
func TestRecallStopsAfterEightPrompts(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	for i := range recallMaxPerSession + 2 {
		name := fmt.Sprintf("Blorbix%d", i)
		if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "idea", Title: name + " idea",
			Keywords: store.BrainKeywords{name}, Source: store.BrainSource{Project: "other"}}, 1); err != nil {
			t.Fatal(err)
		}
	}
	d.recall.markDirty()
	d.recall.builtAt = time.Time{} // let the rebuild run now
	given := 0
	for i := range recallMaxPerSession + 2 {
		if d.promptRecall(ctx, prompt("s-5", fmt.Sprintf("about Blorbix%d", i))) != nil {
			given++
		}
	}
	if given != recallMaxPerSession {
		t.Errorf("given %d prompts, want %d", given, recallMaxPerSession)
	}
}

// Nothing when Memory between sessions or its recall switch is off, for a
// scheduled job's session, a session the handoff experiment held back, an
// excluded folder, or outside any project.
func TestRecallStaysOutWhereItMust(t *testing.T) {
	ctx := context.Background()
	off := false
	cases := map[string]func(d *Daemon) hookd.Payload{
		"memory off": func(d *Daemon) hookd.Payload { d.opt.Config.Memory = &off; return prompt("a", "LuxRea") },
		"recall off": func(d *Daemon) hookd.Payload { d.opt.Config.MemoryRecall = &off; return prompt("a", "LuxRea") },
		"automation": func(d *Daemon) hookd.Payload {
			if err := store.MarkBrainAutomation(ctx, d.store.DB(), "job", 1); err != nil {
				t.Fatal(err)
			}
			return prompt("job", "LuxRea")
		},
		"held back": func(d *Daemon) hookd.Payload {
			if err := store.UpsertSession(ctx, d.store.DB(), "held", store.SessionPatch{Project: "caprock"}); err != nil {
				t.Fatal(err)
			}
			if err := store.SetHandoff(ctx, d.store.DB(), "held", store.HandoffWithheld); err != nil {
				t.Fatal(err)
			}
			return prompt("held", "LuxRea")
		},
		"excluded": func(d *Daemon) hookd.Payload {
			d.opt.Config.Brain.Exclude = []string{"/home/u/caprock"}
			return prompt("a", "LuxRea")
		},
		"no project": func(*Daemon) hookd.Payload { p := prompt("a", "LuxRea"); p.Cwd = "/"; return p },
	}
	for name, setup := range cases {
		d := recallDaemon(t)
		if reply := d.promptRecall(ctx, setup(d)); reply != nil {
			t.Errorf("%s: brought %s", name, reply)
		}
	}
	// The served group gets it: recall follows the holdout, it does not add one.
	d := recallDaemon(t)
	if err := store.UpsertSession(ctx, d.store.DB(), "served", store.SessionPatch{Project: "caprock"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetHandoff(ctx, d.store.DB(), "served", store.HandoffServed); err != nil {
		t.Fatal(err)
	}
	if d.promptRecall(ctx, prompt("served", "LuxRea")) == nil {
		t.Error("a served session got nothing")
	}
}

// A change to Second Brain said on the live socket rebuilds the
// vocabulary; the handoff's own frame does not.
func TestABrainFrameRebuildsTheVocabulary(t *testing.T) {
	d := recallDaemon(t)
	b := bus.New()
	sub := b.Subscribe(16)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { d.watchBrainForRecall(ctx, sub); close(done) }()
	d.ensureVocab(ctx, time.Now(), true)
	b.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "handoff"}})
	b.Publish(bus.Frame{Type: bus.FrameSession, Data: map[string]any{}})
	time.Sleep(50 * time.Millisecond)
	d.recall.mu.Lock()
	dirty := d.recall.dirty
	d.recall.mu.Unlock()
	if dirty {
		t.Fatal("the handoff's frame marked the vocabulary stale")
	}
	b.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "added", "id": 9}})
	deadline := time.Now().Add(2 * time.Second)
	for {
		d.recall.mu.Lock()
		dirty = d.recall.dirty
		d.recall.mu.Unlock()
		if dirty || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !dirty {
		t.Fatal("an added memory did not mark the vocabulary stale")
	}
	cancel()
	<-done
}

// Past the deadline the answer is silence and nothing counts as given: the
// shim has hung up, and the prompt went as typed.
func TestALateRecallIsSilentAndUnrecorded(t *testing.T) {
	d := recallDaemon(t)
	d.ensureVocab(context.Background(), time.Now(), true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if reply := d.promptRecall(ctx, prompt("s-late", "LuxRea")); reply != nil {
		t.Fatalf("answered past the deadline: %s", reply)
	}
	if ins, _ := store.BrainInjectionsOf(context.Background(), d.store.DB(), "s-late"); len(ins) != 0 {
		t.Errorf("recorded %+v", ins)
	}
	if recallOf(t, d.promptRecall(context.Background(), prompt("s-late", "LuxRea"))) == "" {
		t.Error("the next prompt in time got nothing")
	}
}

// A name asked about in another script's sentence, or alone, brings what is
// known; the same name inside a block Claude Code injected does not — the
// user did not type it.
func TestOnlyWhatTheUserTypedIsRead(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	// "what do you know about LuxRea?", in Russian.
	asked := "\u0447\u0442\u043e \u0442\u044b \u0437\u043d\u0430\u0435\u0448\u044c \u043f\u0440\u043e LuxRea?"
	for i, text := range []string{asked, "LuxRea"} {
		got := recallOf(t, d.promptRecall(ctx, prompt(fmt.Sprintf("typed-%d", i), text)))
		if n := strings.Count(got, "(app-onboard-1, 2026-11-24)"); n != 3 {
			t.Errorf("%q brought %d LuxRea memories: %q", text, n, got)
		}
	}
	for i, text := range []string{
		"<cross-session-message from=\"caprock-7\">Is LuxRea priced per seat?</cross-session-message>",
		"<system-reminder>LuxRea</system-reminder>",
		"<task-notification>\n<summary>LuxRea research done</summary>\n</task-notification>",
	} {
		if reply := d.promptRecall(ctx, prompt(fmt.Sprintf("injected-%d", i), text)); reply != nil {
			t.Errorf("%q brought %s", text, reply)
		}
	}
}
