package agents

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/dspv/caprock/internal/termbuf"
)

// Permission dialogs read off the screen of a Claude Code session Caprock
// started, for the ones no hook reports (ADR-035, amended 2026-11-29).
//
// Claude Code draws some dialogs without a PermissionRequest hook Caprock
// can count on — the shell-parsing safety check ("Claude Code can't be sure
// it read this command the way the shell will…") fires even under
// --dangerously-skip-permissions — and a subagent's prompt that a hook did
// report could be cleared by the main thread's Stop while its dialog was
// still on the screen: a background subagent keeps asking after the main
// turn ends (owner, 2026-11-29: "waiting on you" on the subagent's row, no
// Yes/No card). The screen is the one place every dialog shows.
//
// **Read only when a dialog may be up.** Output that carries "proceed?" —
// the word every "Do you want to proceed?" dialog draws whole, even when its
// line is written word by word between cursor moves — schedules one read of
// the screen a moment later, and so does any output while a prompt read off
// the screen, or kept to be checked against it, is outstanding. A read
// replays the session's ring (termbuf.Screen), so it is never on the output
// path itself and never more often than permScanEvery.
//
// **Added only when no hook said anything.** A dialog on the screen while no
// prompt is queued becomes one, marked FromScreen; a PermissionRequest that
// arrives later replaces it. One read off the screen goes when the menu does
// — the next read finds none — and is never stored: after a restart the ring
// starts mid-frame and the next read says what is there.
//
// **Answered like any other.** The buttons read the same menu
// (permmenu.go) and press the key a person would, so Yes types the number of
// the plain "Yes" and No is Esc; nothing is typed without the menu on the
// screen. Only sessions Caprock started have a ring to read and a terminal to
// type into (rule 7); a session started elsewhere gets no card from here.

// permHint is the text that makes a chunk of output worth a screen read.
var permHint = []byte("proceed?")

// permQuestion is the question line above the menus read off the screen.
const permQuestion = "Do you want to proceed?"

// permScanEvery is how long after output a scheduled screen read runs, and
// so the most often a session's screen is read.
const permScanEvery = 400 * time.Millisecond

// permDialogRows bounds how far above its question a dialog's text is read.
const permDialogRows = 16

// permWatch schedules the screen reads of one session.
type permWatch struct {
	// tail is the end of the previous chunk, for a hint split across two
	// reads; touched only by pump.
	tail []byte
	// watching is set while a prompt read off the screen, or one kept to be
	// checked against it, is outstanding: any output then schedules a read.
	watching atomic.Bool
	mu       sync.Mutex
	pending  bool
	// scan reads the screen; nil leaves the session unwatched (a shell, a
	// non-Claude agent).
	scan func()
	// answeredAt is the session's output offset when a prompt was last
	// answered — a button, Telegram or a key typed into its menu — or 0.
	// The dialog stays on the screen until Claude Code redraws after the
	// key, so a read in that moment finds the very dialog just answered; a
	// dialog is new only if "proceed?" was drawn after this offset.
	answeredAt atomic.Uint64
}

// noteAnswered records that a prompt of this session was just answered,
// before the key that answers it is written.
func (a *Agent) noteAnswered() {
	a.perm.answeredAt.Store(a.ring.r.Total())
}

// drawnSinceAnswer reports whether a dialog was drawn after the last answer:
// "proceed?" in the output since then, or more output than the ring keeps.
func (a *Agent) drawnSinceAnswer() bool {
	at := a.perm.answeredAt.Load()
	if at == 0 {
		return true
	}
	since, ok := a.ring.r.Since(at)
	if !ok {
		return true
	}
	return bytes.Contains(since, permHint)
}

// watchPermScreen looks at one chunk of output. Only pump calls it.
func (a *Agent) watchPermScreen(chunk []byte) {
	w := &a.perm
	if w.scan == nil {
		return
	}
	// After a reattach the pty-host first replays the screen as it was. A
	// dialog in that replay was drawn before this daemon: one answered before
	// a crash (still on the screen until Claude Code redraws), or one restored
	// from the store (restorePermission). Neither is new, so the replay counts
	// as seen. Without this, a crash right after an answer brought the
	// answered dialog back as a card (TestOwnedSessionSurvivesDaemonRestart,
	// 2026-11-30).
	if time.Now().UnixNano() < a.quietUntil {
		w.answeredAt.Store(a.ring.r.Total())
	}
	hint := bytes.Contains(chunk, permHint)
	if !hint && len(w.tail) > 0 {
		joined := append(append([]byte(nil), w.tail...), chunk[:min(len(chunk), len(permHint))]...)
		hint = bytes.Contains(joined, permHint)
	}
	keep := min(len(chunk), len(permHint)-1)
	w.tail = append(w.tail[:0], chunk[len(chunk)-keep:]...)
	if hint || w.watching.Load() {
		a.schedulePermScan()
	}
}

// schedulePermScan runs one screen read permScanEvery from now, unless one
// is already due.
func (a *Agent) schedulePermScan() {
	w := &a.perm
	if w.scan == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending {
		return
	}
	w.pending = true
	time.AfterFunc(permScanEvery, func() {
		w.mu.Lock()
		w.pending = false
		w.mu.Unlock()
		w.scan()
	})
}

// watchPermissions makes a Claude Code session's screen a source of
// permission prompts. Called before its output is first read.
func (m *Manager) watchPermissions(a *Agent) {
	if a.Kind != AgentClaude {
		return
	}
	a.perm.scan = func() {
		// A read must never take the daemon down with it.
		defer func() {
			if r := recover(); r != nil {
				m.log.Warn("reading a session's screen for a permission dialog failed", "component", "agents", "session_id", a.SessionID, "err", r)
			}
		}()
		m.scanPermScreen(a)
	}
}

// screenPrompt is a permission dialog read off a screen.
type screenPrompt struct {
	tool, detail string
	always       bool
}

// readScreenPrompt finds a "Do you want to proceed?" dialog at the bottom of
// a screen: the question, then a permission menu (readMenu) with a plain
// "Yes" and a "No". The text above the question, up to the dialog's top,
// is what it asks about.
func readScreenPrompt(screen []string) (screenPrompt, bool) {
	rows := make([]string, len(screen))
	for i, l := range screen {
		rows[i] = trimFrame(l)
	}
	opts, _, start, ok := findMenu(rows)
	if !ok {
		return screenPrompt{}, false
	}
	q := start - 1
	for q >= 0 && strings.TrimSpace(rows[q]) == "" {
		q--
	}
	if q < 0 || strings.TrimSpace(rows[q]) != permQuestion {
		return screenPrompt{}, false
	}
	var sp screenPrompt
	yes := false
	for _, o := range opts {
		yes = yes || isPlainYes(o.text)
		sp.always = sp.always || isAlwaysYes(o.text)
	}
	if !yes {
		return screenPrompt{}, false
	}
	// The dialog's text: the rows above the question, up to a rule, a line
	// of the transcript ("⏺ …") or permDialogRows.
	var text []string
	for i := q - 1; i >= 0 && i >= q-permDialogRows; i-- {
		t := strings.TrimSpace(rows[i])
		if isBoxRow(strings.TrimSpace(screen[i])) || strings.HasPrefix(t, "⏺") || strings.HasPrefix(t, "⎿") {
			break
		}
		text = append([]string{t}, text...)
	}
	for len(text) > 0 && text[0] == "" {
		text = text[1:]
	}
	for len(text) > 0 && text[len(text)-1] == "" {
		text = text[:len(text)-1]
	}
	// "Bash command" heads Claude Code's dialog for a shell call; anything
	// else is left to the card, which says the dialog was read off the
	// terminal.
	if len(text) > 0 {
		if title, ok := strings.CutSuffix(text[0], " command"); ok && title != "" && !strings.ContainsRune(title, ' ') {
			sp.tool, text = title, text[1:]
		}
	}
	if sp.tool == "" {
		low := strings.ToLower(strings.Join(text, " "))
		if strings.Contains(low, "command") || strings.Contains(low, "shell") {
			sp.tool = "Bash"
		}
	}
	sp.detail = clip(strings.TrimSpace(strings.Join(text, "\n")), detailMax)
	return sp, true
}

// isBoxRow is a row drawn of box characters alone: a dialog's top edge.
func isBoxRow(t string) bool {
	if t == "" {
		return false
	}
	for _, r := range t {
		if !isBoxRune(r) && !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// scanPermScreen reads an owned session's screen and settles the prompts it
// decides: a dialog with nothing queued becomes a prompt; a prompt read off
// the screen, or one kept to be checked against it, goes when no menu is up.
func (m *Manager) scanPermScreen(a *Agent) {
	id := a.Current()
	if _, ok := m.Get(id); !ok {
		return
	}
	m.permMu.Lock()
	var at uint64
	for _, p := range m.perms[id] {
		if p.ringAt > 0 && (at == 0 || p.ringAt < at) {
			at = p.ringAt
		}
	}
	m.permMu.Unlock()
	cols, rows := a.size()
	screen := termbuf.Screen(a.ring.snapshot(), cols, rows)
	_, menu := readMenu(screen)
	if !menu && at > 0 {
		// The ring can start mid-frame and hide the dialog under an
		// overlay; the bytes since the oldest prompt's hook draw it whole.
		if since, ok := a.ring.r.Since(at); ok && len(since) > 0 {
			screen = termbuf.Screen(since, cols, rows)
			_, menu = readMenu(screen)
		}
	}
	if !menu {
		m.dropPermissions(id, func(p *Permission, _ bool) bool { return p.FromScreen || p.checkScreen })
		a.perm.watching.Store(false)
		return
	}
	m.permMu.Lock()
	queued := len(m.perms[id]) > 0
	m.permMu.Unlock()
	// A dialog drawn before the last answer is the one answered, still on
	// the screen until Claude Code redraws: not a new prompt.
	if !queued && a.drawnSinceAnswer() {
		if sp, ok := readScreenPrompt(screen); ok {
			m.addPermission(id, newScreenPermission(sp))
		}
	}
	a.perm.watching.Store(m.watchesScreen(id))
}

// watchesScreen reports whether any outstanding prompt of a session is
// settled by its screen.
func (m *Manager) watchesScreen(sessionID string) bool {
	m.permMu.Lock()
	defer m.permMu.Unlock()
	for _, p := range m.perms[sessionID] {
		if p.FromScreen || p.checkScreen {
			return true
		}
	}
	return false
}

func newScreenPermission(sp screenPrompt) *Permission {
	var id [6]byte
	_, _ = rand.Read(id[:])
	p := &Permission{
		ID:         hex.EncodeToString(id[:]),
		Tool:       sp.tool,
		Detail:     sp.detail,
		Since:      time.Now().UTC(),
		FromScreen: true,
	}
	if sp.always {
		p.Always = "Yes, and don’t ask again"
	}
	return p
}

// checkAgainstScreen marks the prompts of a session's subagents, which the
// main thread's Stop or next prompt does not answer, to be settled by its
// screen, and reads it soon.
func (m *Manager) checkAgainstScreen(sessionID string) {
	a, ok := m.Get(sessionID)
	if !ok {
		return
	}
	m.permMu.Lock()
	found := false
	for _, p := range m.perms[sessionID] {
		if p.AgentID != "" {
			p.checkScreen, found = true, true
		}
		found = found || p.FromScreen
	}
	m.permMu.Unlock()
	if !found {
		return
	}
	if a.perm.scan == nil {
		// Nothing reads this session's screen: the old rule, the main
		// thread's end clears them.
		m.clearPermission(sessionID)
		return
	}
	a.perm.watching.Store(true)
	a.schedulePermScan()
}
