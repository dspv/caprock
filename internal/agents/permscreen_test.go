package agents

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/termbuf"
)

// Claude Code's shell-parsing safety check as the owner's screen showed it on
// 2026-11-29, in a session started with --dangerously-skip-permissions: a
// background subagent's Bash call with a python heredoc. No PermissionRequest
// card came for it.
var safetyCheckLines = []string{
	" Claude Code can't be sure it read this command the way the shell will, so it can't rule out a",
	" dangerous removal. Read the command, and don't go ahead if you can't tell what it does.",
	"",
	" Do you want to proceed?",
	" ❯ 1. Yes",
	"   2. No",
}

var safetyCheckScreen = transcriptBefore + diffed(0, safetyCheckLines...)

func screenOf(out string) []string { return termbuf.Screen([]byte(out), 120, 30) }

func TestTheSafetyCheckIsReadOffTheScreen(t *testing.T) {
	sp, ok := readScreenPrompt(screenOf(safetyCheckScreen))
	if !ok {
		t.Fatalf("no dialog read off %q", screenOf(safetyCheckScreen))
	}
	if sp.tool != "Bash" || sp.always {
		t.Fatalf("got %+v", sp)
	}
	if !strings.HasPrefix(sp.detail, "Claude Code can't be sure it read this command") || !strings.HasSuffix(sp.detail, "can't tell what it does.") {
		t.Fatalf("detail %q", sp.detail)
	}
	if strings.Contains(sp.detail, "tests first") {
		t.Fatalf("the transcript above the dialog was read as its text: %q", sp.detail)
	}
}

func TestOnlyAProceedDialogIsReadOffTheScreen(t *testing.T) {
	for name, out := range map[string]string{
		"a Bash dialog": bashRuleMenu,
		"auto mode":     autoModeMenu,
	} {
		if _, ok := readScreenPrompt(screenOf(out)); !ok {
			t.Errorf("%s: not read", name)
		}
	}
	if sp, _ := readScreenPrompt(screenOf(bashRuleMenu)); sp.tool != "Bash" || sp.detail != `python3 -c "print(1)"` || !sp.always {
		t.Errorf("a Bash dialog: %+v", sp)
	}
	for name, out := range map[string]string{
		"an empty screen":    "",
		"a question":         diffed(0, " Which one?", " ❯ 1. Red", "   2. Blue", "   3. No preference"),
		"a list being typed": diffed(0, "> 1. Yes", "  2. No"),
		"answered, scrolled up": safetyCheckScreen + diffed(0, "⏺ Bash(python3 - <<EOF)", "  ⎿  ok", "", "a", "b", "c", "d", "e", "f",
			"✻ Working… (3s)"),
		"another question above the menu": diffed(0, " Do you want to make this edit?", " ❯ 1. Yes", "   2. No"),
	} {
		if sp, ok := readScreenPrompt(screenOf(out)); ok {
			t.Errorf("%s: read as %+v", name, sp)
		}
	}
}

func scan(t *testing.T, m *Manager) {
	t.Helper()
	a, ok := m.Get("fixed-session-id")
	if !ok {
		t.Fatal("no session")
	}
	m.scanPermScreen(a)
}

// The safety check reaches no hook: the card comes from the screen, Yes types
// the number of its "Yes", and the card goes when the menu does.
func TestADialogNoHookReportedGetsACard(t *testing.T) {
	m, f, seen := spawnOwned(t)
	show(t, m, safetyCheckScreen)
	scan(t, m)
	p, ok := m.PendingPermission("fixed-session-id")
	if !ok || !p.FromScreen || p.Tool != "Bash" || !strings.Contains(p.Detail, "dangerous removal") {
		t.Fatalf("got %+v, %v", p, ok)
	}
	if len(*seen) != 1 || (*seen)[0] == nil {
		t.Fatalf("announced %v", *seen)
	}
	scan(t, m)
	if again, _ := m.PendingPermission("fixed-session-id"); again.ID != p.ID {
		t.Fatalf("a second read queued another prompt: %+v", again)
	}
	if err := m.AnswerPermission("fixed-session-id", p.ID, PermissionAllow); err != nil {
		t.Fatal(err)
	}
	if got := f.session.typed(); got != "1" {
		t.Fatalf("typed %q, want 1", got)
	}
}

func TestADialogReadOffTheScreenIsAnsweredNo(t *testing.T) {
	m, f, _ := spawnOwned(t)
	show(t, m, safetyCheckScreen)
	scan(t, m)
	p, _ := m.PendingPermission("fixed-session-id")
	if err := m.AnswerPermission("fixed-session-id", p.ID, PermissionDeny); err != nil {
		t.Fatal(err)
	}
	if got := f.session.typed(); got != "\x1b" {
		t.Fatalf("typed %q, want Esc", got)
	}
}

func TestADialogReadOffTheScreenGoesWithItsMenu(t *testing.T) {
	m, _, _ := spawnOwned(t)
	show(t, m, safetyCheckScreen)
	scan(t, m)
	if _, ok := m.PendingPermission("fixed-session-id"); !ok {
		t.Fatal("no prompt")
	}
	// Claude Code erases the dialog and goes on.
	show(t, m, diffed(len(safetyCheckLines), "⏺ Bash(python3 - <<EOF)", "  ⎿  done"))
	scan(t, m)
	if p, ok := m.PendingPermission("fixed-session-id"); ok {
		t.Fatalf("still pending: %+v", p)
	}
}

// A hook that does come names the call: it replaces the screen's stand-in,
// and while a hook's prompt is queued the screen adds none of its own.
func TestAHookReplacesTheScreensPrompt(t *testing.T) {
	m, _, _ := spawnOwned(t)
	show(t, m, bashRuleMenu)
	scan(t, m)
	m.ObserveHook(signalFrom(t, "fixed-session-id", bashRule))
	p, ok := m.PendingPermission("fixed-session-id")
	if !ok || p.FromScreen || p.Queued != 0 {
		t.Fatalf("got %+v", p)
	}
	scan(t, m)
	if p, _ := m.PendingPermission("fixed-session-id"); p.FromScreen || p.Queued != 0 {
		t.Fatalf("the screen added one beside the hook's: %+v", p)
	}
}

// The owner's case: a background subagent asks, and the main thread's turn
// ends while its dialog is still up. The card stays while the screen shows a
// menu.
func TestASubagentsPromptOutlivesTheMainThreadsStop(t *testing.T) {
	m, _, _ := spawnOwned(t)
	sig := signalFrom(t, "fixed-session-id", bashRule)
	sig.AgentID, sig.AgentType = "sub-1", "general-purpose"
	m.ObserveHook(sig)
	show(t, m, bashRuleMenu)
	m.ObserveHook(HookSignal{SessionID: "fixed-session-id", Event: "Stop"})
	scan(t, m)
	p, ok := m.PendingPermission("fixed-session-id")
	if !ok || p.AgentID != "sub-1" || p.FromScreen {
		t.Fatalf("got %+v, %v", p, ok)
	}
}

// A prompt answered with a button leaves its dialog on the screen until
// Claude Code redraws after the key; a read in that moment must not bring
// the same dialog back as a new card (CI on Windows, PR #1168: Approve from
// Telegram, then "permission prompt present = true"). A dialog drawn after
// the answer is new and gets one.
func TestTheDialogJustAnsweredIsNotReadBackAsANewPrompt(t *testing.T) {
	m, f, _ := spawnOwned(t)
	show(t, m, bashRuleMenu)
	m.ObserveHook(signalFrom(t, "fixed-session-id", bashRule))
	p, ok := m.PendingPermission("fixed-session-id")
	if !ok || p.FromScreen {
		t.Fatalf("got %+v, %v", p, ok)
	}
	if err := m.AnswerPermission("fixed-session-id", p.ID, PermissionAllow); err != nil {
		t.Fatal(err)
	}
	if got := f.session.typed(); got != "1" {
		t.Fatalf("typed %q, want 1", got)
	}
	// The screen has not changed yet: the answered dialog is still up.
	scan(t, m)
	if p, ok := m.PendingPermission("fixed-session-id"); ok {
		t.Fatalf("the answered dialog came back as a prompt: %+v", p)
	}
	// Claude Code asks again, a dialog no hook reports.
	show(t, m, safetyCheckScreen)
	scan(t, m)
	if p, ok := m.PendingPermission("fixed-session-id"); !ok || !p.FromScreen {
		t.Fatalf("a new dialog after the answer got no card: %+v, %v", p, ok)
	}
}

// Rows read off the screen are never stored: after a restart the ring starts
// mid-frame, and the next read says what is there.
func TestAScreenPromptIsNotStored(t *testing.T) {
	m, _, _ := spawnOwned(t)
	show(t, m, safetyCheckScreen)
	scan(t, m)
	if _, ok := m.PendingPermission("fixed-session-id"); !ok {
		t.Fatal("no prompt")
	}
	m.persistPermission("fixed-session-id")
	rows, err := store.ListPendingPermissions(context.Background(), m.store.DB(), "fixed-session-id")
	if err != nil || len(rows) != 0 {
		t.Fatalf("stored %+v, %v", rows, err)
	}
}

// Output that draws a dialog schedules a read, once, a moment later.
func TestOutputWithTheHintSchedulesOneRead(t *testing.T) {
	a := &Agent{Kind: AgentClaude}
	reads := make(chan struct{}, 4)
	a.perm.scan = func() { reads <- struct{}{} }
	a.watchPermScreen([]byte("\x1b[16Gpro"))
	a.watchPermScreen([]byte("ceed?\x1b[39m"))
	a.watchPermScreen([]byte("proceed?"))
	select {
	case <-reads:
	case <-time.After(5 * time.Second):
		t.Fatal("no read")
	}
	select {
	case <-reads:
		t.Fatal("two reads for one burst")
	case <-time.After(2 * permScanEvery):
	}
	a.watchPermScreen([]byte("✻ Thinking…"))
	select {
	case <-reads:
		t.Fatal("a read without the hint")
	case <-time.After(2 * permScanEvery):
	}
}
