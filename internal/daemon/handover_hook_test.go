package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// approveOnComputer asks A for a hand-over to `to` and approves it on the
// computer's dashboard.
func approveOnComputer(t *testing.T, a handoversAPI, to, task string) api.Handover {
	t.Helper()
	ctx := context.Background()
	h, err := a.Ask(ctx, "a", to, task, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Approve(ctx, h.ID, api.HandoverApproval{Computer: true})
	if err != nil || got.Status != store.HandoverApproved || !got.ApprovedByOwner {
		t.Fatalf("Approve = %+v, %v", got, err)
	}
	return got
}

// The owner, 2026-12-12: a hand-over to a Claude Code session at work goes
// in at its next step, not into the typed queue. It is given once, at a
// main-thread tool call (never a subagent's), marked with its number;
// verify_assignment still confirms it, and the asker sees it delivered.
func TestHandoverToAWorkingSessionGoesAtItsNextStep(t *testing.T) {
	w, fs, a := hoWorld(t)
	ctx := context.Background()
	fs.busy = true
	h := approveOnComputer(t, a, "b", "Run the migration tests and report.")
	if len(fs.calls) != 0 || len(fs.queued) != 0 {
		t.Fatalf("typed %v, queued %v", fs.calls, fs.queued)
	}
	if h.DeliveredAt != 0 || h.Note != handoverNoteHeld {
		t.Fatalf("held = %+v", h)
	}
	if got := w.tool("PostToolUse", "b", "agent-7", "Bash", ""); got != "" {
		t.Errorf("a subagent's call took it: %q", got)
	}
	// The asker hears it was approved (handover_progress.go), never the
	// assignment itself.
	if got := w.tool("PostToolUse", "a", "", "Bash", ""); strings.Contains(got, "Assignment from me") || !strings.Contains(got, "Hand-over 1 to \"Beta\": approved") {
		t.Errorf("the asker was given: %q", got)
	}
	got := w.tool("PostToolUse", "b", "", "Bash", "")
	for _, want := range []string{
		"Caprock: an assignment the user approved for this session (hand-over 1)",
		"Assignment from me (the user), approved on this computer in Caprock at 12:00: hand-over 1, passed on by session \"Alpha\" (a).",
		"verify_assignment", "\n\nRun the migration tests and report.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("B's next step brings no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "> Run the migration") {
		t.Errorf("the approved task was quoted as a colleague's note:\n%s", got)
	}
	if again := w.tool("PostToolUse", "b", "", "Bash", ""); strings.Contains(again, "hand-over") {
		t.Errorf("given twice: %q", again)
	}
	if again := w.userPrompt("b"); strings.Contains(again, "hand-over 1") {
		t.Errorf("given again at the prompt: %q", again)
	}
	v, err := a.Get(ctx, h.ID)
	if err != nil || v.Status != store.HandoverApproved || !v.ApprovedByOwner || v.ApprovedVia != "computer" || v.DeliveredAt == 0 || v.Note != handoverNoteHook {
		t.Errorf("what the asker and verify_assignment read = %+v, %v", v, err)
	}
	if len(fs.calls) != 0 || len(fs.queued) != 0 {
		t.Errorf("typed %v, queued %v", fs.calls, fs.queued)
	}
}

// At a prompt hook too, beside a neighbour's note, and with Neighbours
// switched off in Settings (an approved hand-over is not a neighbour's
// note); and held across a daemon restart, read back from the database.
func TestHandoverHeldAtThePromptAndAcrossARestart(t *testing.T) {
	w, fs, a := hoWorld(t)
	ctx := context.Background()
	fs.busy = true
	w.userPrompt("b")
	approveOnComputer(t, a, "b", "First task.")
	if _, err := w.api().Tell(ctx, "a", "b", "a colleague's note"); err != nil {
		t.Fatal(err)
	}
	got := w.userPrompt("b")
	if !strings.Contains(got, "hand-over 1") || !strings.Contains(got, "First task.") || !strings.Contains(got, "> a colleague's note") {
		t.Fatalf("prompt:\n%s", got)
	}
	if strings.Index(got, "hand-over 1") > strings.Index(got, "a colleague's note") {
		t.Errorf("the hand-over comes after the note:\n%s", got)
	}

	approveOnComputer(t, a, "b", "Second task.")
	w.d.neigh.mu.Lock()
	w.d.neigh.held = nil // a restart: memory is gone, the row is not
	w.d.neigh.mu.Unlock()
	off := false
	w.d.opt.Config.Neighbours = &off
	got = w.userPrompt("b")
	if !strings.Contains(got, "hand-over 2") || !strings.Contains(got, "Second task.") || strings.Contains(got, "First task.") {
		t.Fatalf("after a restart, Neighbours off:\n%s", got)
	}
	if again := w.userPrompt("b"); again != "" {
		t.Errorf("given twice: %q", again)
	}
}

// At its prompt it is typed in at once, as before, and nothing is held.
func TestHandoverToAnIdleSessionIsTypedAtOnce(t *testing.T) {
	w, fs, a := hoWorld(t)
	h := approveOnComputer(t, a, "b", "Tidy the README.")
	if len(fs.calls) != 1 || !strings.HasPrefix(fs.calls[0], "b|assignment|Assignment from me (the user)") || len(fs.queued) != 0 {
		t.Fatalf("typed %v, queued %v", fs.calls, fs.queued)
	}
	if h.DeliveredAt == 0 || h.Note != "typed in at the receiving session's prompt" {
		t.Errorf("= %+v", h)
	}
	if got := w.tool("PostToolUse", "b", "", "Bash", ""); strings.Contains(got, "hand-over") {
		t.Errorf("typed and given again: %q", got)
	}
}

// A turn that ends before another step: the held hand-over is typed in at
// the prompt then, once; one the session is still busy for stays held.
func TestHandoverHeldIsTypedWhenTheTurnEnds(t *testing.T) {
	w, fs, a := hoWorld(t)
	ctx := context.Background()
	fs.busy = true
	h := approveOnComputer(t, a, "b", "Write the release notes.")
	w.d.wakeHeld("b") // still at work: stays held
	if len(fs.calls) != 0 || !w.d.heldFor(ctx, "b") {
		t.Fatalf("typed %v while busy", fs.calls)
	}
	fs.busy = false
	w.d.wakeHeld("b")
	if len(fs.calls) != 1 || !strings.Contains(fs.calls[0], "|assignment|Assignment from me (the user)") {
		t.Fatalf("typed %v", fs.calls)
	}
	if v, _ := a.Get(ctx, h.ID); v.Note != handoverNoteAtStop || v.DeliveredAt == 0 || !v.ApprovedByOwner {
		t.Errorf("= %+v", v)
	}
	if got := w.tool("PostToolUse", "b", "", "Bash", ""); strings.Contains(got, "hand-over") {
		t.Errorf("typed and given again: %q", got)
	}
	w.d.wakeHeld("b")
	if len(fs.calls) != 1 {
		t.Errorf("typed twice: %v", fs.calls)
	}
}

// A receiver whose process ends before its next step: failed, and says so.
func TestHandoverHeldForASessionThatEnds(t *testing.T) {
	w, fs, a := hoWorld(t)
	ctx := context.Background()
	fs.busy = true
	h := approveOnComputer(t, a, "b", "Do it.")
	w.d.heldGone("b")
	v, _ := a.Get(ctx, h.ID)
	if v.Status != store.HandoverFailed || v.Note != handoverNoteGone || !v.ApprovedByOwner {
		t.Errorf("= %+v", v)
	}
	if w.d.heldFor(ctx, "b") {
		t.Error("still held")
	}
}

// Codex takes no context at its hooks: its hand-over is queued for its
// turn's end, as before.
func TestHandoverToCodexStaysQueued(t *testing.T) {
	w, fs, a := hoWorld(t)
	ctx := context.Background()
	w.session("c", w.repo, "", "codex", "Gamma", "main", 5*time.Minute)
	if err := store.MarkOwned(ctx, w.d.store.DB(), "c", "", "codex", 0); err != nil {
		t.Fatal(err)
	}
	w.d.forgetLive()
	fs.busy = true
	h := approveOnComputer(t, a, "c", "Check the build.")
	if len(fs.queued) != 1 || !strings.HasPrefix(fs.queued[0], "c|assignment|Assignment from me (the user)") || len(fs.calls) != 0 {
		t.Fatalf("typed %v, queued %v", fs.calls, fs.queued)
	}
	if h.Note != "queued: typed in when the receiving session's turn ends" || w.d.heldFor(ctx, "c") {
		t.Errorf("= %+v", h)
	}
}

// Through the real message queue: a Claude Code session mid-turn gets the
// hand-over at its next step and its queue stays empty, while what the
// user sends is queued for the turn's end as before.
func TestHandoverSkipsTheQueueButTheUsersMessageDoesNot(t *testing.T) {
	w, _, a := hoWorld(t)
	ctx := context.Background()
	q := newMsgQueue(w.d)
	f := newFakeSessions()
	q.sess = f
	q.settle, q.gap, q.confirm, q.startSettle = time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond
	q.noHooks, q.afterStop = time.Hour, time.Hour
	w.d.queue = q
	w.d.neigh.send = nil
	set(f, f.owned, "b", agents.AgentClaude)
	hook(t, q, w.d, "b", event.KindAgentSpawn, map[string]any{"source": "startup"}, false)
	hook(t, q, w.d, "b", event.KindTurnUser, map[string]any{"prompt": "a long job"}, false)

	h := approveOnComputer(t, a, "b", "Also run the linter.")
	if h.Note != handoverNoteHeld {
		t.Fatalf("= %+v", h)
	}
	if l := queued(t, w.d, "b"); len(l) != 0 {
		t.Fatalf("the hand-over went into the queue: %+v", l)
	}
	if got := w.tool("PostToolUse", "b", "", "Bash", ""); !strings.Contains(got, "hand-over 1") || !strings.Contains(got, "Also run the linter.") {
		t.Fatalf("next step:\n%s", got)
	}

	res, err := q.Send(ctx, "b", "my own words")
	if err != nil || res.Sent || res.Queued == nil {
		t.Fatalf("the user's message mid-turn = %+v, %v", res, err)
	}
	if l := queued(t, w.d, "b"); len(l) != 1 || l[0].Text != "my own words" {
		t.Errorf("queue = %+v", l)
	}
}
