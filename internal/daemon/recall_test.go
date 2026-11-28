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
// zen-onboard-1 about a product called VoxDei, and thirty caprock findings
// about "work". The rebuild and the record run inline, so a test sees them.
func recallDaemon(t *testing.T) *Daemon {
	t.Helper()
	d := handoffDaemon(t, time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	d.recall.inline = true
	ctx := context.Background()
	for i, title := range []string{"VoxDei asks for a voice sample first", "VoxDei is priced per seat", "VoxDei runs its model on the phone"} {
		if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "finding", Title: title, Summary: "Found in onboarding.",
			Keywords: store.BrainKeywords{"VoxDei"},
			Source:   store.BrainSource{SessionID: fmt.Sprintf("zen-%d", i), Project: "zen-onboard-1", Ts: time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC).UnixMilli()}}, 1); err != nil {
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
// zen-onboard-1's sessions knew, and the prompt goes with what they found.
func TestAPromptNamingAnotherProjectsProductBringsItsMemories(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	got := recallOf(t, d.promptRecall(ctx, prompt("s-1", "have we looked at VoxDei before?")))
	if !strings.HasPrefix(got, store.BrainRecallHeader) {
		t.Fatalf("no recall, or no header: %q", got)
	}
	if n := strings.Count(got, "(zen-onboard-1, 2026-11-24)"); n != 3 {
		t.Errorf("zen-onboard-1 memories = %d, want 3: %q", n, got)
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
	for _, text := range []string{"Werk on the voice sample", "let's get back to work", "/review VoxDei", "  "} {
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
	if recallOf(t, d.promptRecall(ctx, prompt("s-3", "VoxDei"))) == "" {
		t.Fatal("first prompt brought nothing")
	}
	if reply := d.promptRecall(ctx, prompt("s-3", "VoxDei again")); reply != nil {
		t.Errorf("a name came twice in a session: %s", reply)
	}
	d.recall = recallState{inline: true} // a restart forgets the memory, not the table
	if reply := d.promptRecall(ctx, prompt("s-3", "VoxDei once more")); reply != nil {
		t.Errorf("after a restart the name came again: %s", reply)
	}
	if recallOf(t, d.promptRecall(ctx, prompt("s-4", "VoxDei"))) == "" {
		t.Error("another session got nothing")
	}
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
		"memory off": func(d *Daemon) hookd.Payload { d.opt.Config.Memory = &off; return prompt("a", "VoxDei") },
		"recall off": func(d *Daemon) hookd.Payload { d.opt.Config.MemoryRecall = &off; return prompt("a", "VoxDei") },
		"automation": func(d *Daemon) hookd.Payload {
			if err := store.MarkBrainAutomation(ctx, d.store.DB(), "job", 1); err != nil {
				t.Fatal(err)
			}
			return prompt("job", "VoxDei")
		},
		"held back": func(d *Daemon) hookd.Payload {
			if err := store.UpsertSession(ctx, d.store.DB(), "held", store.SessionPatch{Project: "caprock"}); err != nil {
				t.Fatal(err)
			}
			if err := store.SetHandoff(ctx, d.store.DB(), "held", store.HandoffWithheld); err != nil {
				t.Fatal(err)
			}
			return prompt("held", "VoxDei")
		},
		"excluded": func(d *Daemon) hookd.Payload {
			d.opt.Config.Brain.Exclude = []string{"/home/u/caprock"}
			return prompt("a", "VoxDei")
		},
		"no project": func(d *Daemon) hookd.Payload { p := prompt("a", "VoxDei"); p.Cwd = "/"; return p },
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
	if d.promptRecall(ctx, prompt("served", "VoxDei")) == nil {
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
	if reply := d.promptRecall(ctx, prompt("s-late", "VoxDei")); reply != nil {
		t.Fatalf("answered past the deadline: %s", reply)
	}
	if ins, _ := store.BrainInjectionsOf(context.Background(), d.store.DB(), "s-late"); len(ins) != 0 {
		t.Errorf("recorded %+v", ins)
	}
	if recallOf(t, d.promptRecall(context.Background(), prompt("s-late", "VoxDei"))) == "" {
		t.Error("the next prompt in time got nothing")
	}
}

// A name asked about in another script's sentence, or alone, brings what is
// known; the same name inside a block Claude Code injected does not — the
// user did not type it.
func TestOnlyWhatTheUserTypedIsRead(t *testing.T) {
	d := recallDaemon(t)
	ctx := context.Background()
	// "what do you know about VoxDei?", in Russian.
	asked := "\u0447\u0442\u043e \u0442\u044b \u0437\u043d\u0430\u0435\u0448\u044c \u043f\u0440\u043e VoxDei?"
	for i, text := range []string{asked, "VoxDei"} {
		got := recallOf(t, d.promptRecall(ctx, prompt(fmt.Sprintf("typed-%d", i), text)))
		if n := strings.Count(got, "(zen-onboard-1, 2026-11-24)"); n != 3 {
			t.Errorf("%q brought %d VoxDei memories: %q", text, n, got)
		}
	}
	for i, text := range []string{
		"<cross-session-message from=\"caprock-7\">Is VoxDei priced per seat?</cross-session-message>",
		"<system-reminder>VoxDei</system-reminder>",
		"<task-notification>\n<summary>VoxDei research done</summary>\n</task-notification>",
	} {
		if reply := d.promptRecall(ctx, prompt(fmt.Sprintf("injected-%d", i), text)); reply != nil {
			t.Errorf("%q brought %s", text, reply)
		}
	}
}
