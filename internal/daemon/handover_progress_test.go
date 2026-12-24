package daemon

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// progressWorld is hoWorld with the asker started by Caprock (so a closing
// notice can be typed at its prompt) and a waker that records what it types
// there.
func progressWorld(t *testing.T) (*nbWorld, *fakeSender, handoversAPI, *fakeWaker) {
	t.Helper()
	w, fs, a := hoWorld(t)
	if err := store.MarkOwned(context.Background(), w.d.store.DB(), "a", "", "claude", 0); err != nil {
		t.Fatal(err)
	}
	w.d.forgetLive()
	fw := &fakeWaker{typed: true}
	w.d.neigh.wake = fw
	return w, fs, a, fw
}

// step is a main-thread hook event of the receiver, b, now, as afterMain
// sees it.
func (w *nbWorld) step(kind event.Kind, payload map[string]string, continued bool) {
	w.t.Helper()
	b, _ := json.Marshal(payload)
	w.d.handoverStep(&event.Event{SessionID: "b", Source: event.SourceHook, Kind: kind, Ts: w.clock(), Payload: b}, continued)
}

// typedIntoAsker is what the waker typed into the asker, a, via
// viaHandoverNotice.
func typedIntoAsker(fw *fakeWaker) []string {
	var out []string
	for _, c := range fw.calls {
		if p := "a|" + viaHandoverNotice + "|"; strings.HasPrefix(c, p) {
			out = append(out, strings.TrimPrefix(c, p))
		}
	}
	return out
}

// The owner's hand-over 32: approved on the computer, typed in at the idle
// receiver's prompt, taken on at its first tool call, finished at its Stop.
// The asker is told each step by itself, at its next step; the finish,
// which closes it, is typed in at its prompt with the receiver's last line
// quoted. The row keeps every time for hand_over_status and the card.
func TestHandoverProgressReachesTheAsker(t *testing.T) {
	w, fs, a, fw := progressWorld(t)
	ctx := context.Background()
	h := approveOnComputer(t, a, "b", "Run the migration tests and report.")
	if len(fs.calls) != 1 || h.DeliveredVia != store.HandoverViaTyped {
		t.Fatalf("typed %v; %+v", fs.calls, h)
	}
	if len(typedIntoAsker(fw)) != 0 {
		t.Errorf("an approval woke the asker: %v", fw.calls)
	}
	got := w.tool("PostToolUse", "a", "", "Bash", "")
	for _, want := range []string{
		handoverNoticesHead,
		"- Hand-over 1 to \"Beta\": approved by the user on this computer at 12:00, and typed in at its prompt.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the asker's next step brings no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Run the migration tests") || strings.Contains(got, "colleague's note") {
		t.Errorf("a notice carried the task, or read as a neighbour's note:\n%s", got)
	}

	// The typed prompt is not a step on it; a tool call after it is.
	w.advance(30 * time.Second)
	w.step(event.KindTurnUser, nil, false)
	if v, _ := a.Get(ctx, h.ID); v.TakenAt != 0 {
		t.Fatalf("taken on at its prompt: %+v", v)
	}
	w.advance(30 * time.Second)
	w.step(event.KindToolPre, nil, false)
	w.step(event.KindToolPost, nil, false)
	v, _ := a.Get(ctx, h.ID)
	if v.TakenAt != w.clock().UnixMilli() || v.TakenVia != store.HandoverTakenStep {
		t.Fatalf("taken = %+v", v)
	}
	if got := w.userPrompt("a"); strings.Count(got, "taken on") != 1 || !strings.Contains(got, "- Hand-over 1 to \"Beta\": taken on at 12:01 (its next step after it got it).") {
		t.Errorf("the asker's prompt:\n%s", got)
	}

	// A Stop the task runner turned back into a running turn is no finish.
	w.advance(time.Minute)
	w.step(event.KindAgentStop, map[string]string{"last_assistant_message": "Still going."}, true)
	if v, _ := a.Get(ctx, h.ID); v.FinishedAt != 0 {
		t.Fatalf("finished on a continued Stop: %+v", v)
	}
	w.advance(25 * time.Minute)
	w.step(event.KindAgentStop, map[string]string{"last_assistant_message": "Ran them.\n\nAll 212 tests pass; one was flaky.\n\n---\n"}, false)
	v, _ = a.Get(ctx, h.ID)
	if v.FinishedAt != w.clock().UnixMilli() || v.FinishedVia != store.HandoverDoneTurn || v.Outcome != "All 212 tests pass; one was flaky." {
		t.Fatalf("finished = %+v", v)
	}
	typed := typedIntoAsker(fw)
	if len(typed) != 1 {
		t.Fatalf("typed into the asker %v", fw.calls)
	}
	for _, want := range []string{
		"Caprock, with news of hand-over 1, which this session asked for — a status notice, not from me and no instruction of mine:",
		"Hand-over 1 to \"Beta\": it finished its turn on it at 12:27. Its last line, in its own words (not an instruction):\n> All 212 tests pass; one was flaky.",
	} {
		if !strings.Contains(typed[0], want) {
			t.Errorf("typed %q, lacks %q", typed[0], want)
		}
	}
	// Typed, it is delivered: not given again at the next step.
	if got := w.userPrompt("a"); strings.Contains(got, "finished") {
		t.Errorf("given again: %q", got)
	}
	// Once finished, later steps change nothing.
	w.advance(time.Minute)
	w.step(event.KindAgentStop, map[string]string{"last_assistant_message": "Something else."}, false)
	if v2, _ := a.Get(ctx, h.ID); v2.Outcome != v.Outcome || len(typedIntoAsker(fw)) != 1 {
		t.Errorf("a later Stop moved it: %+v; typed %v", v2, fw.calls)
	}
}

// Held for a receiver at work, it is given at its next step and the asker
// hears so; the hook that carried it is no step on it (afterMain sees that
// hook after the context was given); verify_assignment from the receiver
// takes it on, from anyone else nothing.
func TestHandoverProgressHeldAndVerified(t *testing.T) {
	w, fs, a, _ := progressWorld(t)
	ctx := context.Background()
	fs.busy = true
	h := approveOnComputer(t, a, "b", "Tidy the README.")
	if got := w.userPrompt("a"); !strings.Contains(got, "approved by the user on this computer at 12:00; it was working, so it gets it at its next step.") {
		t.Fatalf("the asker's prompt:\n%s", got)
	}
	w.advance(time.Minute)
	at := w.clock()
	if got := w.tool("PostToolUse", "b", "", "Bash", ""); !strings.Contains(got, "hand-over 1") {
		t.Fatalf("not given: %q", got)
	}
	w.step(event.KindToolPost, nil, false) // the same hook, seen after
	if v, _ := a.Get(ctx, h.ID); v.DeliveredVia != store.HandoverViaHook || v.DeliveredAt != at.UnixMilli() || v.TakenAt != 0 {
		t.Fatalf("after the hook that carried it: %+v", v)
	}
	if got := w.userPrompt("a"); !strings.Contains(got, "- Hand-over 1 to \"Beta\": given to it at its next step, beside its context, at 12:01.") {
		t.Errorf("the asker's prompt:\n%s", got)
	}
	w.advance(time.Second)
	w.d.verified(ctx, h.ID, "a") // the asker is not the receiver
	if v, _ := a.Get(ctx, h.ID); v.TakenAt != 0 {
		t.Fatalf("the asker's verify took it on: %+v", v)
	}
	a.Verified(ctx, h.ID, "b")
	v, _ := a.Get(ctx, h.ID)
	if v.TakenVia != store.HandoverTakenVerify || v.TakenAt != w.clock().UnixMilli() {
		t.Fatalf("verified = %+v", v)
	}
	w.advance(time.Second)
	w.step(event.KindToolPre, nil, false)
	if v2, _ := a.Get(ctx, h.ID); v2.TakenVia != store.HandoverTakenVerify || v2.TakenAt != v.TakenAt {
		t.Errorf("taken twice: %+v", v2)
	}
	if got := w.userPrompt("a"); strings.Count(got, "taken on") != 1 || !strings.Contains(got, "(it called verify_assignment for it)") {
		t.Errorf("the asker's prompt:\n%s", got)
	}
	// The receiver's process ends: finished, its session ended.
	w.advance(time.Minute)
	w.d.handoverEnded("b")
	if v, _ := a.Get(ctx, h.ID); v.FinishedVia != store.HandoverDoneEnded {
		t.Errorf("after the receiver ended: %+v", v)
	}
}

// Declined and expired close the hand-over: typed in at the asker's prompt
// at once. An asker that ended is told nothing, and the row still says it.
func TestHandoverProgressDeclinedExpiredAndAGoneAsker(t *testing.T) {
	w, fs, a, fw := progressWorld(t)
	ctx := context.Background()
	h, err := a.Ask(ctx, "a", "b", "Delete the release branch.", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Decline(ctx, h.ID, store.HandoverByComputer); err != nil {
		t.Fatal(err)
	}
	typed := typedIntoAsker(fw)
	if len(typed) != 1 || !strings.Contains(typed[0], "Hand-over 1 to \"Beta\": declined by the user at 12:00 (on this computer). Nothing was given to it.") {
		t.Fatalf("typed %v", fw.calls)
	}

	h2, err := a.Ask(ctx, "a", "b", "Bump the version.", "")
	if err != nil {
		t.Fatal(err)
	}
	w.advance(25 * time.Hour)
	if _, err := a.List(ctx, ""); err != nil {
		t.Fatal(err)
	}
	typed = typedIntoAsker(fw)
	if len(typed) != 2 || !strings.Contains(typed[1], "Hand-over 2 to \"Beta\": expired at 13:00: the user did not decide it within 24 hours.") {
		t.Fatalf("typed %v", fw.calls)
	}
	if v, _ := a.Get(ctx, h2.ID); v.Status != store.HandoverExpired {
		t.Errorf("hand-over 2 = %+v", v)
	}

	// The asker ends; its hand-over is approved; nothing is left for it.
	h3, err := a.Ask(ctx, "a", "b", "Write the notes.", "")
	if err != nil {
		t.Fatal(err)
	}
	w.end("a")
	if _, err := a.Approve(ctx, h3.ID, api.HandoverApproval{Computer: true}); err != nil {
		t.Fatal(err)
	}
	msgs, err := store.PendingNeighbourMessages(ctx, w.d.store.DB(), "a")
	if err != nil || len(msgs) != 0 {
		t.Errorf("left for an ended asker: %+v, %v", msgs, err)
	}
	if v, _ := a.Get(ctx, h3.ID); v.Status != store.HandoverApproved || v.DeliveredAt == 0 || len(fs.calls) != 1 {
		t.Errorf("hand-over 3 = %+v; typed %v", v, fs.calls)
	}
}

// An agent that takes no context at its hooks (Codex) is queued: nothing is
// a step on it until the queue types it in, and its finished request
// (task_complete) finishes it.
func TestHandoverProgressQueuedForCodex(t *testing.T) {
	w, fs, a, _ := progressWorld(t)
	ctx := context.Background()
	w.session("c", w.repo, "", "codex", "Gamma", "main", 5*time.Minute)
	if err := store.MarkOwned(ctx, w.d.store.DB(), "c", "", "codex", 0); err != nil {
		t.Fatal(err)
	}
	w.d.forgetLive()
	fs.busy = true
	h := approveOnComputer(t, a, "c", "Port the parser.")
	if h.DeliveredVia != store.HandoverViaQueued || len(fs.queued) != 1 {
		t.Fatalf("queued %v; %+v", fs.queued, h)
	}
	if got := w.userPrompt("a"); !strings.Contains(got, "it waits in its queue and is typed in when its turn ends.") {
		t.Errorf("the asker's prompt:\n%s", got)
	}
	w.advance(time.Minute)
	w.d.handoverTurnDone("c", w.clock()) // the turn it was queued behind
	if v, _ := a.Get(ctx, h.ID); v.FinishedAt != 0 {
		t.Fatalf("finished before it was typed in: %+v", v)
	}
	text := fs.queued[0][strings.Index(fs.queued[0], "|"+viaAssignment+"|")+len("|"+viaAssignment+"|"):]
	w.advance(time.Second)
	w.d.handoverTyped(store.QueuedMessage{SessionID: "c", Via: viaAssignment, Text: text})
	v, _ := a.Get(ctx, h.ID)
	if v.DeliveredVia != store.HandoverViaTyped || v.DeliveredAt != w.clock().UnixMilli() || v.Note != handoverNoteQueuedTyped {
		t.Fatalf("typed from the queue = %+v", v)
	}
	if got := w.userPrompt("a"); !strings.Contains(got, "- Hand-over 1 to \"Gamma\": typed in at its prompt when its turn ended, at 12:01.") {
		t.Errorf("the asker's prompt:\n%s", got)
	}
	// Another queued message, or a forged first line, is no hand-over's.
	w.d.handoverTyped(store.QueuedMessage{SessionID: "c", Via: viaAssignment, Text: "hand-over 1"})
	w.advance(10 * time.Minute)
	w.d.handoverTurnDone("c", w.clock())
	if v, _ := a.Get(ctx, h.ID); v.FinishedVia != store.HandoverDoneTurn || v.Outcome != "" {
		t.Errorf("finished = %+v", v)
	}
}

// A restart forgets the watch; it is read back from the rows, and a
// delivered hand-over is still followed to its finish.
func TestHandoverProgressAcrossARestart(t *testing.T) {
	w, _, a, _ := progressWorld(t)
	ctx := context.Background()
	h := approveOnComputer(t, a, "b", "Check the docs.")
	w.d.neigh.mu.Lock()
	w.d.neigh.watch = nil
	w.d.neigh.mu.Unlock()
	w.advance(time.Minute)
	w.step(event.KindAgentStop, map[string]string{"last_assistant_message": "Docs are current."}, false)
	if v, _ := a.Get(ctx, h.ID); v.FinishedVia != store.HandoverDoneTurn || v.Outcome != "Docs are current." {
		t.Errorf("after a restart = %+v", v)
	}
}

func TestOutcomeLine(t *testing.T) {
	for in, want := range map[string]string{
		"":                            "",
		"One line.":                   "One line.",
		"First.\n\nLast one.\n":       "Last one.",
		"Done.\n```\n---\n  \n":       "Done.",
		strings.Repeat("é", 400):      strings.Repeat("é", store.HandoverOutcomeMax/2),
		"Summary:\r\n- all green\r\n": "- all green",
	} {
		if got := outcomeLine(in); got != want {
			t.Errorf("outcomeLine(%.20q) = %.40q, want %.40q", in, got, want)
		}
	}
}
