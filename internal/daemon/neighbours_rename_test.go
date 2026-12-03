package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/store"
)

// rename is the user renaming a session from its tab, as PUT
// /v1/sessions/{id}/name does it: the card's name before and after, and the
// daemon told.
func (w *nbWorld) rename(id, name string) {
	w.t.Helper()
	ctx := context.Background()
	q := w.d.store.DB()
	before, err := store.GetSession(ctx, q, id)
	if err != nil {
		w.t.Fatal(err)
	}
	if ok, err := store.SetName(ctx, q, id, name); err != nil || !ok {
		w.t.Fatalf("SetName(%s) = %v, %v", id, ok, err)
	}
	after, err := store.GetSession(ctx, q, id)
	if err != nil {
		w.t.Fatal(err)
	}
	w.api().Renamed(ctx, id, api.Describe(ctx, q, before), api.Describe(ctx, q, after))
}

// Issue #1254: a session renamed in Caprock is told its new name at its next
// hook, once; each live neighbour is told the old name's new one, once; a
// message sent before the rename reaches its recipient under the sender's
// name now; the awareness block and the inbox name it so too.
func TestRenameReachesTheSessionAndItsNeighbours(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	far := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.MkdirAll(far, 0o755); err != nil {
		t.Fatal(err)
	}
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	w.session("cx", w.repo, "", "codex", "Codex work", "main", 5*time.Minute)
	w.session("far", far, "", "claude", "Far away", "main", 5*time.Minute)
	w.userPrompt("a")
	w.userPrompt("b") // both know their neighbours, and "Alpha" is in the name cache
	if _, err := w.api().Tell(ctx, "a", "b", "I take api/checkout.go"); err != nil {
		t.Fatal(err)
	}

	w.rename("a", "Checkout lead")

	got := w.userPrompt("a")
	if !strings.Contains(got, `You are now called "Checkout lead" (was "Alpha")`) {
		t.Fatalf("the renamed session is not told its name:\n%s", got)
	}
	if got := w.userPrompt("a"); strings.Contains(got, "now called") {
		t.Errorf("told twice: %q", got)
	}

	got = w.userPrompt("b")
	for _, want := range []string{`"Alpha" is now called "Checkout lead"`, `From "Checkout lead" (session a;`, `- "Checkout lead" (session a;`} {
		if !strings.Contains(got, want) {
			t.Errorf("B's prompt brings no %q:\n%s", want, got)
		}
	}
	if i, j := strings.Index(got, "now called"), strings.Index(got, "I take api/checkout.go"); i < 0 || j < 0 || i > j {
		t.Errorf("the rename does not lead the hook's context:\n%s", got)
	}
	if got := w.userPrompt("b"); strings.Contains(got, "now called") {
		t.Errorf("B told twice: %q", got)
	}

	// Codex takes no context at its hooks: the inbox hands it over, once.
	in, err := w.api().Inbox(ctx, "cx")
	if err != nil || len(in) != 1 || in[0].FromName != "Checkout lead" || !strings.Contains(in[0].Text, `"Alpha" is now called "Checkout lead"`) {
		t.Fatalf("Codex's inbox = %+v, %v", in, err)
	}
	if in, _ := w.api().Inbox(ctx, "cx"); len(in) != 0 {
		t.Errorf("inbox twice: %+v", in)
	}
	// Another repository's session is nobody's neighbour here.
	w.d.neigh.mu.Lock()
	left := len(w.d.neigh.notices["far"])
	w.d.neigh.mu.Unlock()
	if left != 0 {
		t.Errorf("a session in another repository was queued %d notices", left)
	}

	// Two renames before a hook fold into one; a busy turn hears it after a
	// main-thread tool call, never a subagent's.
	w.rename("a", "Draft")
	w.rename("a", "Payments")
	if got := w.tool("PostToolUse", "b", "agent-7", "Bash", ""); got != "" {
		t.Errorf("a subagent's call took the notice: %q", got)
	}
	got = w.tool("PostToolUse", "b", "", "Bash", "")
	if !strings.Contains(got, `"Checkout lead" is now called "Payments"`) || strings.Contains(got, "Draft") {
		t.Errorf("folded renames read:\n%s", got)
	}
	// A message typed into a session Caprock started names its sender, then
	// its session id.
	fw := &fakeWaker{typed: true}
	w.d.neigh.wake = fw
	if err := store.MarkOwned(ctx, w.d.store.DB(), "b", "", "claude", 0); err != nil {
		t.Fatal(err)
	}
	w.d.forgetLive()
	if _, err := w.api().Tell(ctx, "a", "b", "ping"); err != nil || len(fw.calls) != 1 || !strings.Contains(fw.calls[0], `from "Payments" (session a,`) {
		t.Errorf("typed message = %v, %v", fw.calls, err)
	}

	// Renamed and renamed back before a hook: nothing to say.
	w.userPrompt("a")
	w.rename("a", "Scratch")
	w.rename("a", "Payments")
	if got := w.userPrompt("a"); strings.Contains(got, "now called") {
		t.Errorf("a rename undone is still news: %q", got)
	}
	start := w.d.neighbourStart(ctx, hookd.Payload{HookEventName: "SessionStart", SessionID: "a", Cwd: w.repo, Source: "resume"})
	if strings.Contains(start, "now called") {
		t.Errorf("a rename undone is told at start: %q", start)
	}
}

// Off, a rename queues nothing, though the name cache still forgets the old
// name.
func TestRenameQueuesNothingWhenOff(t *testing.T) {
	w := newNbWorld(t)
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	off := false
	w.d.opt.Config.Neighbours = &off
	if got := w.d.nameOf(context.Background(), "b"); got != "Beta" {
		t.Fatalf("name before rename = %q", got)
	}
	w.rename("b", "Checkout lead")
	w.d.neigh.mu.Lock()
	n := len(w.d.neigh.notices)
	w.d.neigh.mu.Unlock()
	if n != 0 {
		t.Errorf("off, %d sessions queued a notice", n)
	}
	if got := w.d.nameOf(context.Background(), "b"); got != "Checkout lead" {
		t.Errorf("name after rename = %q", got)
	}
}
