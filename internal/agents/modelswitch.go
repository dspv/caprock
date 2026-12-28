package agents

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Changing the model and the reasoning effort of a Claude Code session
// Caprock started, while it runs (ADR-135).
//
// What Claude Code allows, measured with 2.1.358 on 2026-12-26 against a
// local stand-in for its API:
//
//   - `/model <name>` and `/effort <level>` switch at once, but also save the
//     pick as the default for every new session.
//   - `/model` alone opens a menu: a numbered row per model, the effort under
//     them ("◐ Medium effort (default) ←/→ to adjust"), and "s to use this
//     session only", which saves nothing.
//   - Switching a conversation that is cached for the current model asks
//     "Switch model?" first, because the next reply re-reads all of it.
//   - The menu opens while a turn runs too; the request in flight finishes on
//     the old model.
//
// So the menu is driven a key at a time, the screen read after each, and
// Escape closes it when anything is not as expected.

// ModelFamilies are the models a session can be switched to, by the names
// Claude Code's own menu gives them.
var ModelFamilies = []string{"fable", "opus", "sonnet", "haiku"}

// ModelFamily is model ("opus", "claude-opus-5-6") as one of ModelFamilies,
// or "" for anything else.
func ModelFamily(model string) string {
	word, _, _ := strings.Cut(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "claude-"), "-")
	if slices.Contains(ModelFamilies, word) {
		return word
	}
	return ""
}

// PickedModel is what a session was switched to.
type PickedModel struct {
	// Family is the menu's name for the model, lower case; "" when only the
	// effort was changed.
	Family string
	// Label is the model with its version, as Claude Code named it.
	Label string
	// Effort is the level the session was left at; "" when the model takes none.
	Effort string
}

// Errors a model switch reports. The menu is closed after any of them, and
// the session's model is what it was.
var (
	ErrModelDraft   = errors.New("there is text in the session's prompt; send it or clear it first")
	ErrModelStuck   = errors.New("the model menu did not open; look at the session")
	ErrModelOld     = errors.New("this version of the agent cannot change the model for one session only; update it, or type /model in the session")
	ErrModelMissing = errors.New("that model is not in this session's /model menu")
	ErrModelEffort  = errors.New("that model does not take this effort")
	ErrModelUnsure  = errors.New("the switch was not confirmed; look at the session")
)

const (
	modelCommand = "/model"
	keyUp        = "\x1b[A"
	keyDown      = "\x1b[B"
	keyRight     = "\x1b[C"
	keyLeft      = "\x1b[D"
	keyEsc       = "\x1b"
	keySession   = "s"
)

// modelWait is how long one key may take to show on the screen.
var modelWait = 3 * time.Second

// modelSettle is how long after the last key Claude Code may still ask
// about the cache.
const modelSettle = 600 * time.Millisecond

// modelRow is one model of the menu.
type modelRow struct {
	name string // "opus", "default (recommended)"
	text string // the row as drawn
}

// modelMenu is Claude Code's /model menu as read off the screen.
type modelMenu struct {
	rows    []modelRow
	marked  int    // the row the marker is on
	effort  string // "" when the model takes none
	session bool   // "s to use this session only" is offered
}

var (
	menuEffort = regexp.MustCompile(`(?i)\b(low|medium|high|xhigh|max) effort\b.*?to adjust`)
	menuName   = regexp.MustCompile(`\s{2,}|\s*✔`)
	setModel   = regexp.MustCompile(`Set model to (.+?) for this session only(?: with (\w+) effort)?`)
	modelLabel = regexp.MustCompile(`\b(?:Fable|Opus|Sonnet|Haiku) \d+(?:\.\d+)*`)
)

// readModelMenu finds the model menu at the bottom of a screen: its title,
// the numbered models with the marker on one, then the effort and the keys.
func readModelMenu(screen []string) (modelMenu, bool) {
	top := -1
	for i, l := range screen {
		if strings.TrimSpace(l) == "Select model" {
			top = i
		}
	}
	if top < 0 {
		return modelMenu{}, false
	}
	m := modelMenu{marked: -1}
	for _, l := range screen[top+1:] {
		o := optionLine.FindStringSubmatch(l)
		if o == nil {
			continue
		}
		if o[2] != "" {
			m.marked = len(m.rows)
		}
		text := strings.TrimSpace(o[4])
		m.rows = append(m.rows, modelRow{name: strings.ToLower(strings.TrimSpace(menuName.Split(text, 2)[0])), text: text})
	}
	if len(m.rows) == 0 || m.marked < 0 {
		return modelMenu{}, false
	}
	rest := collapse(strings.Join(screen[top+1:], " "))
	m.session = strings.Contains(rest, "s to use this session only")
	if e := menuEffort.FindStringSubmatch(rest); e != nil {
		m.effort = strings.ToLower(e[1])
	}
	return m, true
}

// find is the row of a family: the one named after it, else the default row
// when that is the family's model now.
func (m modelMenu) find(family string) int {
	for i, r := range m.rows {
		if r.name == family {
			return i
		}
	}
	for i, r := range m.rows {
		if strings.HasPrefix(r.name, "default") && strings.Contains(strings.ToLower(r.text), "currently "+family) {
			return i
		}
	}
	return -1
}

// readSetModel is the newest "Set model to … for this session only" on a
// screen, and how many there are.
func readSetModel(screen []string) (label, effort string, n int) {
	all := setModel.FindAllStringSubmatch(collapse(strings.Join(screen, " ")), -1)
	if len(all) == 0 {
		return "", "", 0
	}
	last := all[len(all)-1]
	return last[1], strings.ToLower(last[2]), len(all)
}

// asksSwitch is the "Switch model?" question with its marker on Yes.
func asksSwitch(screen []string) bool {
	opts, marked, ok := readMenuMarked(screen)
	return ok && marked == 1 && strings.HasPrefix(opts[0].text, "Yes, switch") &&
		strings.Contains(strings.Join(screen, "\n"), "Switch model?")
}

// SwitchModel puts an owned Claude Code or Codex session on another model,
// another effort, or both, for this session only. model is one of
// ModelFamilies, or a Codex model id for a Codex session, or "" to keep the
// model; effort is a level or "" to leave it to the model. Nothing is typed
// into a session showing a prompt.
func (m *Manager) SwitchModel(ctx context.Context, sessionID, model, effort string) (PickedModel, error) {
	a, ok := m.Get(sessionID)
	if !ok {
		return PickedModel{}, errNotOwned(sessionID)
	}
	if a.Kind != "" && a.Kind != AgentClaude && a.Kind != AgentCodex {
		return PickedModel{}, errModelAgent(a.Kind)
	}
	if _, waiting := m.PendingPermission(sessionID); waiting {
		return PickedModel{}, ErrModeMenu
	}
	screen := m.screen(a)
	if _, menu := readMenu(screen); menu {
		return PickedModel{}, ErrModeMenu
	}
	if a.Kind == AgentCodex {
		return m.switchCodexModel(ctx, a, model, effort)
	}
	family := model
	_, _, said := readSetModel(screen)

	menu, err := m.openModelMenu(ctx, a)
	if err != nil {
		return PickedModel{}, err
	}
	got, err := m.pickModel(ctx, a, menu, family, effort, said)
	if err != nil {
		return PickedModel{}, err
	}
	got.Family = family
	m.notePicked(sessionID, got)
	return got, nil
}

// openModelMenu types /model at the prompt and waits for its menu. A draft
// already in the prompt is left as it was.
func (m *Manager) openModelMenu(ctx context.Context, a *Agent) (modelMenu, error) {
	if err := a.press(modelCommand); err != nil {
		return modelMenu{}, err
	}
	typed := ""
	if err := m.untilScreen(ctx, a, func(s []string) bool {
		typed = collapse(strings.Join(inputRegion(s), " "))
		return strings.Contains(typed, modelCommand)
	}); err != nil || typed != modelCommand {
		_ = a.press(strings.Repeat("\x7f", len(modelCommand)))
		if err == nil {
			err = ErrModelDraft
		}
		return modelMenu{}, err
	}
	if err := a.press("\r"); err != nil {
		return modelMenu{}, err
	}
	return m.menuWhere(ctx, a, func(modelMenu) bool { return true })
}

// pickModel moves the open menu to family and effort, takes them for this
// session only, answers the question about the cache, and reads what Claude
// Code says it did. said is how many times the screen had said so before.
func (m *Manager) pickModel(ctx context.Context, a *Agent, menu modelMenu, family, effort string, said int) (PickedModel, error) {
	leave := func(err error) (PickedModel, error) {
		_ = a.press(keyEsc)
		return PickedModel{}, err
	}
	if !menu.session {
		return leave(ErrModelOld)
	}
	if family != "" {
		to := menu.find(family)
		if to < 0 {
			return leave(ErrModelMissing)
		}
		for menu.marked != to {
			key, next := keyDown, menu.marked+1
			if to < menu.marked {
				key, next = keyUp, menu.marked-1
			}
			if err := a.press(key); err != nil {
				return PickedModel{}, err
			}
			var err error
			if menu, err = m.menuWhere(ctx, a, func(n modelMenu) bool { return n.marked == next }); err != nil {
				return leave(err)
			}
		}
	}
	levels := EffortLevels(AgentClaude)
	for effort != "" && menu.effort != effort {
		at, to := slices.Index(levels, menu.effort), slices.Index(levels, effort)
		if at < 0 || to < 0 {
			return leave(ErrModelEffort)
		}
		key := keyRight
		if to < at {
			key = keyLeft
		}
		if err := a.press(key); err != nil {
			return PickedModel{}, err
		}
		was := menu.effort
		var err error
		// A level the model lacks is skipped; past the last one nothing moves.
		if menu, err = m.menuWhere(ctx, a, func(n modelMenu) bool { return n.effort != was }); err != nil {
			return leave(ErrModelEffort)
		}
		if now := slices.Index(levels, menu.effort); (to > at && now > to) || (to < at && now < to) {
			return leave(ErrModelEffort)
		}
	}
	want := PickedModel{Label: modelLabel.FindString(menu.rows[menu.marked].text), Effort: menu.effort}
	if err := a.press(keySession); err != nil {
		return PickedModel{}, err
	}
	asked, pressed := false, time.Now()
	if err := m.untilScreen(ctx, a, func(s []string) bool {
		if asksSwitch(s) {
			if !asked {
				asked = true
				_ = a.press("\r")
			}
			return false
		}
		if _, open := readModelMenu(s); open {
			return false
		}
		label, eff, n := readSetModel(s)
		if l := modelLabel.FindString(label); l != "" {
			label = l
		}
		// A line more than before is this switch's. With an older one
		// scrolled away the count stays, so the right model is taken too,
		// once the question about the cache has had time to come up.
		if n == 0 || (n <= said && (label != want.Label || time.Since(pressed) < modelSettle)) {
			return false
		}
		want.Label = label
		if eff != "" {
			want.Effort = eff
		}
		return true
	}); err != nil {
		s := m.screen(a)
		if _, open := readModelMenu(s); open || asksSwitch(s) {
			return leave(ErrModelUnsure)
		}
		return PickedModel{}, ErrModelUnsure
	}
	return want, nil
}

// press types raw keys into the session's terminal.
func (a *Agent) press(keys string) error {
	_, err := a.sess.Write([]byte(keys))
	return err
}

// menuWhere waits for the model menu to be on the screen as ok wants it.
func (m *Manager) menuWhere(ctx context.Context, a *Agent, ok func(modelMenu) bool) (modelMenu, error) {
	var got modelMenu
	err := m.untilScreen(ctx, a, func(s []string) bool {
		menu, open := readModelMenu(s)
		got = menu
		return open && ok(menu)
	})
	return got, err
}

// untilScreen reads the session's screen until ok, for at most modelWait.
func (m *Manager) untilScreen(ctx context.Context, a *Agent, ok func([]string) bool) error {
	deadline := time.Now().Add(modelWait)
	t := time.NewTicker(40 * time.Millisecond)
	defer t.Stop()
	for {
		if ok(m.screen(a)) {
			return nil
		}
		if time.Now().After(deadline) {
			return ErrModelStuck
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-a.done:
			return errors.New("the session ended")
		case <-t.C:
		}
	}
}

// notePicked remembers what an owned session was switched to.
func (m *Manager) notePicked(sessionID string, p PickedModel) {
	m.modeMu.Lock()
	defer m.modeMu.Unlock()
	if m.picked == nil {
		m.picked = map[string]PickedModel{}
	}
	if p.Family == "" {
		p.Family = m.picked[sessionID].Family
	}
	m.picked[sessionID] = p
}

// Picked is what a session was last switched to from Caprock while its
// process runs, so a restart in another permission mode keeps it.
func (m *Manager) Picked(sessionID string) (PickedModel, bool) {
	m.modeMu.Lock()
	defer m.modeMu.Unlock()
	p, ok := m.picked[sessionID]
	return p, ok
}
