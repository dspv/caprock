package agents

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Changing the model and the reasoning effort of a Codex session Caprock
// started, while it runs (ADR-135, amended 2026-12-28).
//
// Measured with Codex 0.178.0 against a local stand-in for its API:
//
//   - `/model` alone opens "Select Model and Effort": a numbered row per
//     model (the tenth and on without a number), eight on the screen at
//     once, the current one marked "(current)" and the marker on it; it
//     opens while a turn runs too.
//   - Enter on a model opens "Select Reasoning Level for …": Low, Medium,
//     High, Extra high, and "More reasoning…", which leads to Max and Ultra.
//   - There `s` takes the pick for the session: "Model changed to
//     gpt-6-astra high for this session only", config.toml untouched. Enter
//     may save it as the default, so Enter is never pressed on a level.
//   - Escape goes one menu back. With no menu open it interrupts a running
//     turn, so it is pressed only while one is on the screen.

// PickedModel.Label of a Codex session is the menu's name for its model.

const (
	codexModelTitle    = "Select Model and Effort"
	codexAutoTitle     = "Select Model"
	codexLevelTitle    = "Select Reasoning Level for "
	codexAdvancedTitle = "Advanced Reasoning"
	codexAllModels     = "all models"
	codexMore          = "more reasoning"
)

// codexMaxRows bounds the walk down a menu.
const codexMaxRows = 60

// codexLevels are Codex's own names for the levels Caprock switches to.
var codexLevels = map[string]string{"low": "low", "medium": "medium", "high": "high", "extra high": "xhigh", "max": "max", "ultra": "ultra", "minimal": "minimal", "none": "none"}

var (
	// A row without a number starts where the numbered ones' names do; a
	// description wrapped onto the next line stands much further in.
	codexRow  = regexp.MustCompile(`^(?:\s{0,3}([›»❯]\s*)?\d{1,2}\.\s+|\s{0,1}([›»❯])\s{3,6}|\s{5,7})(\S.*)$`)
	codexNote = regexp.MustCompile(`\s*\((?:current|default)[^)]*\)`)
	codexSet  = regexp.MustCompile(`Model changed to (\S+)(?: (\w+))? for this session only`)
)

// codexMenu is one of Codex's /model menus as read off the screen.
type codexMenu struct {
	title   string
	rows    []string // the names, their notes and descriptions left out
	marked  int
	session bool // the marked row can be taken for the session
}

func (m codexMenu) at() string { return m.rows[m.marked] }

// findCodexMenu is the title and the row of the /model menu at the bottom of
// a screen, however much of it can be read.
func findCodexMenu(screen []string) (title string, top int) {
	top = -1
	for i, l := range screen {
		switch t := strings.TrimSpace(l); {
		case t == codexModelTitle, t == codexAutoTitle, t == codexAdvancedTitle, strings.HasPrefix(t, codexLevelTitle):
			top = i
		}
	}
	// The keys stand under the rows; with none the menu is still being drawn,
	// or is an old one left above the prompt.
	if top < 0 || !strings.Contains(collapse(strings.Join(screen[top+1:], " ")), "esc back") {
		return "", -1
	}
	return strings.TrimSpace(screen[top]), top
}

// readCodexMenu reads the menu of Codex's /model at the bottom of a screen.
func readCodexMenu(screen []string) (codexMenu, bool) {
	title, top := findCodexMenu(screen)
	if top < 0 {
		return codexMenu{}, false
	}
	m := codexMenu{title: title, marked: -1}
	for _, l := range screen[top+1:] {
		r := codexRow.FindStringSubmatch(l)
		if r == nil {
			continue
		}
		if r[1] != "" || r[2] != "" {
			m.marked = len(m.rows)
		}
		name := menuName.Split(strings.TrimSpace(r[3]), 2)[0]
		m.rows = append(m.rows, strings.TrimSpace(codexNote.ReplaceAllString(name, "")))
	}
	if m.marked < 0 {
		return codexMenu{}, false
	}
	rest := collapse(strings.Join(screen[top+1:], " "))
	m.session = strings.Contains(rest, "s session ·") || strings.Contains(rest, "enter session ·")
	return m, true
}

func (m codexMenu) levels() bool {
	return m.title == codexAdvancedTitle || strings.HasPrefix(m.title, codexLevelTitle)
}

// codexSlug is a model's name as its id is written: "GPT-6.1 Terra" is
// gpt-6.1-terra.
func codexSlug(name string) string {
	return strings.ReplaceAll(strings.ToLower(collapse(name)), " ", "-")
}

// codexPrompt is what stands in Codex's composer: the lowest row its prompt
// mark begins, with the rows it wraps onto.
func codexPrompt(screen []string) string {
	for i := len(screen) - 1; i >= 0; i-- {
		t := strings.Trim(screen[i], " │┃▌")
		for _, mark := range []string{"›", "»"} {
			if !strings.HasPrefix(t, mark) {
				continue
			}
			text := []string{strings.TrimPrefix(t, mark)}
			for _, l := range screen[i+1:] {
				if isRule(l) || strings.TrimSpace(l) == "" {
					break
				}
				text = append(text, l)
			}
			return collapse(strings.Join(text, " "))
		}
	}
	return ""
}

// readCodexSet is the newest "Model changed to … for this session only" on a
// screen, and how many there are.
func readCodexSet(screen []string) (slug, effort string, n int) {
	all := codexSet.FindAllStringSubmatch(collapse(strings.Join(screen, " ")), -1)
	if len(all) == 0 {
		return "", "", 0
	}
	last := all[len(all)-1]
	return last[1], strings.ToLower(last[2]), len(all)
}

// switchCodexModel is SwitchModel for a Codex session: slug is a Codex model
// id or "" to keep the model, effort a level or "" for the one Codex gives.
func (m *Manager) switchCodexModel(ctx context.Context, a *Agent, slug, effort string) (PickedModel, error) {
	_, _, said := readCodexSet(m.screen(a))
	if err := m.openCodexMenu(ctx, a); err != nil {
		m.closeCodexMenu(ctx, a)
		return PickedModel{}, err
	}
	got, err := m.pickCodexModel(ctx, a, slug, effort, said)
	if err != nil {
		m.closeCodexMenu(ctx, a)
		return PickedModel{}, err
	}
	return got, nil
}

// openCodexMenu types /model at the prompt and waits for its menu. A draft
// already in the prompt is left as it was.
func (m *Manager) openCodexMenu(ctx context.Context, a *Agent) error {
	if err := a.press(modelCommand); err != nil {
		return err
	}
	typed := ""
	if err := m.untilScreen(ctx, a, func(s []string) bool {
		typed = codexPrompt(s)
		return strings.HasSuffix(typed, modelCommand)
	}); err != nil || typed != modelCommand {
		_ = a.press(strings.Repeat("\x7f", len(modelCommand)))
		if err == nil {
			err = ErrModelDraft
		}
		return err
	}
	if err := a.press("\r"); err != nil {
		return err
	}
	_, err := m.codexMenuWhere(ctx, a, func(codexMenu) bool { return true })
	return err
}

// pickCodexModel walks the open menu to the model, then to the level, and
// takes both for this session only.
func (m *Manager) pickCodexModel(ctx context.Context, a *Agent, slug, effort string, said int) (PickedModel, error) {
	menu, err := m.codexMenuWhere(ctx, a, func(codexMenu) bool { return true })
	if err != nil {
		return PickedModel{}, err
	}
	if menu.title == codexAutoTitle {
		// The short menu Codex may put first: its quick modes, then all models.
		if menu, err = m.walkCodex(ctx, a, menu, func(name string) bool { return strings.HasPrefix(strings.ToLower(name), codexAllModels) }, ErrModelMissing); err != nil {
			return PickedModel{}, err
		}
		if menu, err = m.enterCodex(ctx, a, func(n codexMenu) bool { return n.title == codexModelTitle }); err != nil {
			return PickedModel{}, err
		}
	}
	if slug != "" {
		if menu, err = m.walkCodex(ctx, a, menu, func(name string) bool { return codexSlug(name) == codexSlug(slug) }, ErrModelMissing); err != nil {
			return PickedModel{}, err
		}
	}
	want := PickedModel{Label: menu.at(), Effort: effort}
	if menu, err = m.enterCodex(ctx, a, codexMenu.levels); err != nil {
		return PickedModel{}, err
	}
	isLevel := func(name string) bool { return codexLevels[strings.ToLower(name)] == effort }
	isMore := func(name string) bool { return strings.HasPrefix(strings.ToLower(name), codexMore) }
	if effort != "" {
		to := isLevel
		if !hasRow(menu.rows, isLevel) {
			to = isMore
		}
		if menu, err = m.walkCodex(ctx, a, menu, to, ErrModelEffort); err != nil {
			return PickedModel{}, err
		}
	}
	if isMore(menu.at()) {
		if menu, err = m.enterCodex(ctx, a, func(n codexMenu) bool { return n.title == codexAdvancedTitle }); err != nil {
			return PickedModel{}, err
		}
		if effort != "" {
			if menu, err = m.walkCodex(ctx, a, menu, isLevel, ErrModelEffort); err != nil {
				return PickedModel{}, err
			}
		}
	}
	if !menu.session {
		return PickedModel{}, ErrModelOld
	}
	want.Effort = codexLevels[strings.ToLower(menu.at())]
	if err := a.press(keySession); err != nil {
		return PickedModel{}, err
	}
	pressed := time.Now()
	if err := m.untilScreen(ctx, a, func(s []string) bool {
		if _, top := findCodexMenu(s); top >= 0 {
			return false
		}
		got, eff, n := readCodexSet(s)
		if n == 0 || got != codexSlug(want.Label) || (eff != "" && eff != want.Effort) {
			return false
		}
		// With an older line scrolled away the count stays, so the right
		// words are taken too, once this switch has had time to be said.
		return n > said || time.Since(pressed) >= modelSettle
	}); err != nil {
		return PickedModel{}, ErrModelUnsure
	}
	return want, nil
}

func hasRow(rows []string, ok func(string) bool) bool {
	for _, r := range rows {
		if ok(r) {
			return true
		}
	}
	return false
}

// walkCodex moves the marker until it is on a row ok wants: up when one is
// on the screen above it, else down. The list goes round and shows only part
// of itself, so it ends where it began.
func (m *Manager) walkCodex(ctx context.Context, a *Agent, menu codexMenu, ok func(string) bool, missing error) (codexMenu, error) {
	first := menu.at()
	for i := 0; i < codexMaxRows; i++ {
		was := menu.at()
		if ok(was) {
			return menu, nil
		}
		if len(menu.rows) == 1 {
			return menu, missing
		}
		key := keyDown
		if hasRow(menu.rows[:menu.marked], ok) {
			key = keyUp
		}
		if err := a.press(key); err != nil {
			return menu, err
		}
		next, err := m.codexMenuWhere(ctx, a, func(n codexMenu) bool { return n.title == menu.title && n.at() != was })
		if err != nil {
			return menu, err
		}
		if menu = next; menu.at() == first {
			return menu, missing
		}
	}
	return menu, missing
}

// enterCodex opens what stands behind the marked row. It is never pressed on
// a level: there Enter may save the pick for every new session.
func (m *Manager) enterCodex(ctx context.Context, a *Agent, ok func(codexMenu) bool) (codexMenu, error) {
	if err := a.press("\r"); err != nil {
		return codexMenu{}, err
	}
	return m.codexMenuWhere(ctx, a, ok)
}

// closeCodexMenu goes back out of the menus, one Escape for each.
func (m *Manager) closeCodexMenu(ctx context.Context, a *Agent) {
	for i := 0; i < 4; i++ {
		was, top := findCodexMenu(m.screen(a))
		if top < 0 {
			return
		}
		if a.press(keyEsc) != nil {
			return
		}
		_ = m.untilScreen(ctx, a, func(s []string) bool {
			now, _ := findCodexMenu(s)
			return now != was
		})
	}
}

// codexMenuWhere waits for a menu to be on the screen as ok wants it.
func (m *Manager) codexMenuWhere(ctx context.Context, a *Agent, ok func(codexMenu) bool) (codexMenu, error) {
	var got codexMenu
	err := m.untilScreen(ctx, a, func(s []string) bool {
		menu, open := readCodexMenu(s)
		got = menu
		return open && ok(menu)
	})
	return got, err
}

// errModelAgent is a session whose agent Caprock has no menu for.
func errModelAgent(kind string) error {
	return fmt.Errorf("caprock does not change the model of a %s session", kind)
}
