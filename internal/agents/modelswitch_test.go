package agents

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeModelMenu behaves as Claude Code 2.1.358 was measured to: /model opens
// the menu, the arrows move the marker and the effort, s takes the pick for
// the session, and a cached conversation asks first.
type fakeModelMenu struct {
	rows    []string // the numbered rows' texts
	efforts []string // what ←/→ goes through; none hides the line
	at, eff int
	draft   string
	cached  bool
	noS     bool // an older menu, with no "this session only"

	open, asking bool
	said         []string
	saved        bool // Enter in the menu: the default for new sessions
}

var modelRows = []string{
	"Default (recommended) ✔  Use the default model (currently Opus 5.6) · $4/$20 per Mtok",
	"Opus                     Opus 5.6 · For complex work and everyday tasks",
	"Fable                    Fable 5.2 · For your toughest challenges",
	"Sonnet                   Sonnet 5.6 · Most efficient for simpler tasks",
	"Haiku                    Haiku 5.5 · Fastest for quick answers",
}

func (f *fakeModelMenu) draw() string {
	var l []string
	l = append(l, f.said...)
	switch {
	case f.asking:
		l = append(l, "", "  Switch model?", "  Your next response will be slower and use more tokens", "", "  ❯ 1. Yes, switch to it", "    2. No, go back", "", "  enter to confirm · esc to cancel")
	case f.open:
		l = append(l, "", "  Select model", "  Your pick is the default for new sessions. For other models, use --model.", "")
		for i, r := range f.rows {
			mark := "  "
			if i == f.at {
				mark = "❯ "
			}
			l = append(l, fmt.Sprintf("  %s%d. %s", mark, i+1, r))
		}
		if len(f.efforts) > 0 {
			l = append(l, "", "  ◐ "+f.efforts[f.eff]+" effort (default) ←/→ to adjust")
		}
		if f.noS {
			l = append(l, "", "  enter to confirm · esc to cancel")
		} else {
			l = append(l, "", "  ↑/↓ to navigate · s to use this session only · enter to save · esc to cancel")
		}
	default:
		rule := strings.Repeat("─", 40)
		l = append(l, rule, "❯ "+f.draft, rule, "  ⏵⏵ auto mode on (shift+tab to cycle)")
	}
	return "\x1b[2J\x1b[H" + strings.Join(l, "\r\n")
}

func (f *fakeModelMenu) take() {
	label := modelLabel.FindString(f.rows[f.at])
	line := "  ⎿  Set model to " + label + " for this session only"
	if len(f.efforts) > 0 {
		line += " with " + strings.ToLower(f.efforts[f.eff]) + " effort"
	}
	f.said = append(f.said, line)
	f.open, f.asking = false, false
}

func (f *fakeModelMenu) key(p string) {
	switch {
	case f.asking && p == "\r":
		f.take()
	case f.asking && p == keyEsc, f.open && p == keyEsc:
		f.open, f.asking = false, false
	case f.open && p == keyDown:
		f.at = min(f.at+1, len(f.rows)-1)
	case f.open && p == keyUp:
		f.at = max(f.at-1, 0)
	case f.open && p == keyRight:
		f.eff = min(f.eff+1, max(len(f.efforts)-1, 0))
	case f.open && p == keyLeft:
		f.eff = max(f.eff-1, 0)
	case f.open && p == keySession && f.cached:
		f.open, f.asking = false, true
	case f.open && p == keySession:
		f.take()
	case f.open && p == "\r":
		f.saved = true
	case p == "\r" && f.draft == modelCommand:
		f.draft, f.open = "", true
	case strings.Trim(p, "\x7f") == "":
		f.draft = f.draft[:max(0, len(f.draft)-len(p))]
	default:
		f.draft += p
	}
}

func startModelMenu(t *testing.T, menu *fakeModelMenu) (*Manager, *fakePTY) {
	t.Helper()
	defer func(d time.Duration) { t.Cleanup(func() { modelWait = d }) }(modelWait)
	modelWait = 1500 * time.Millisecond
	m, f, _ := spawnOwned(t)
	a, _ := m.Get("fixed-session-id")
	if menu.rows == nil {
		menu.rows = modelRows
	}
	a.ring.write([]byte(menu.draw()))
	f.session.mu.Lock()
	f.session.onWrite = func(p []byte) {
		menu.key(string(p))
		a.ring.write([]byte(menu.draw()))
	}
	f.session.mu.Unlock()
	return m, f
}

var allEfforts = []string{"Low", "Medium", "High", "xHigh", "Max"}

func TestSwitchModelTakesThePickForThisSessionOnly(t *testing.T) {
	menu := &fakeModelMenu{efforts: allEfforts, eff: 1, cached: true}
	m, f := startModelMenu(t, menu)
	got, err := m.SwitchModel(context.Background(), "fixed-session-id", "sonnet", "xhigh")
	if err != nil {
		t.Fatal(err)
	}
	if want := (PickedModel{Family: "sonnet", Label: "Sonnet 5.6", Effort: "xhigh"}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	want := modelCommand + "\r" + strings.Repeat(keyDown, 3) + strings.Repeat(keyRight, 2) + keySession + "\r"
	if typed := f.session.typed(); typed != want || menu.saved {
		t.Fatalf("typed %q (saved as the default: %v), want %q", typed, menu.saved, want)
	}
	if p, ok := m.Picked("fixed-session-id"); !ok || p != got {
		t.Fatalf("picked %+v, %v", p, ok)
	}

	// The effort alone keeps the model, and is remembered beside it.
	got, err = m.SwitchModel(context.Background(), "fixed-session-id", "", "low")
	if err != nil || got.Effort != "low" || got.Label != "Sonnet 5.6" {
		t.Fatalf("effort alone: %+v, %v", got, err)
	}
	if p, _ := m.Picked("fixed-session-id"); p.Family != "sonnet" || p.Effort != "low" {
		t.Fatalf("picked %+v", p)
	}
}

// An account whose menu names no "Opus" of its own still has it as the default.
func TestSwitchModelFindsAModelThatIsTheDefault(t *testing.T) {
	menu := &fakeModelMenu{rows: []string{modelRows[0], modelRows[3]}, at: 1}
	m, _ := startModelMenu(t, menu)
	got, err := m.SwitchModel(context.Background(), "fixed-session-id", "opus", "")
	if err != nil || got.Label != "Opus 5.6" || got.Effort != "" {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestSwitchModelLeavesTheSessionAsItWas(t *testing.T) {
	for _, tc := range []struct {
		name           string
		menu           *fakeModelMenu
		family, effort string
		want           error
		draft          string
	}{
		{"a draft in the prompt", &fakeModelMenu{draft: "half a thought"}, "sonnet", "", ErrModelDraft, "half a thought"},
		{"a model the menu lacks", &fakeModelMenu{rows: modelRows[3:]}, "fable", "", ErrModelMissing, ""},
		{"no session-only pick", &fakeModelMenu{noS: true}, "sonnet", "", ErrModelOld, ""},
		{"a model without effort", &fakeModelMenu{}, "haiku", "max", ErrModelEffort, ""},
		{"an effort past the last", &fakeModelMenu{efforts: allEfforts[:3]}, "", "max", ErrModelEffort, ""},
		{"an effort it skips", &fakeModelMenu{efforts: []string{"High", "Max"}}, "", "xhigh", ErrModelEffort, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, f := startModelMenu(t, tc.menu)
			_, err := m.SwitchModel(context.Background(), "fixed-session-id", tc.family, tc.effort)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
			if tc.menu.open || tc.menu.asking || tc.menu.saved || len(tc.menu.said) > 0 || tc.menu.draft != tc.draft {
				t.Fatalf("left at %+v after typing %q", tc.menu, f.session.typed())
			}
		})
	}
}

func TestSwitchModelTypesNothingUnderAPrompt(t *testing.T) {
	m, f, _ := spawnOwned(t)
	show(t, m, bashRuleMenu)
	if _, err := m.SwitchModel(context.Background(), "fixed-session-id", "sonnet", ""); !errors.Is(err, ErrModeMenu) {
		t.Fatalf("err %v", err)
	}
	if typed := f.session.typed(); typed != "" {
		t.Fatalf("typed %q", typed)
	}
}

// The menu as 2.1.358 draws it in a terminal 44 columns wide.
func TestReadModelMenuInANarrowTerminal(t *testing.T) {
	screen := strings.Split(`❯ hello
  Select model
  Your pick is the default for new
  sessions. For other models, use --model.

    1. Default           ✔  Use the
       (recommended)        default model
                            (currently
                            Opus 5.6)
  ❯ 2. Opus                 Opus 5.6
    3. Fable                Fable 5.2
    4. Sonnet               Sonnet 5.6
    5. Haiku                Haiku 5.5

  For complex work and everyday tasks ·
  $4/$20 per Mtok

  ◐ Medium effort (default) ←/→ to adjust

  s to use this session only · enter to
  save · esc to cancel`, "\n")
	m, ok := readModelMenu(screen)
	if !ok || m.marked != 1 || m.effort != "medium" || !m.session {
		t.Fatalf("%+v, %v", m, ok)
	}
	var names []string
	for _, r := range m.rows {
		names = append(names, r.name)
	}
	if !slices.Equal(names, []string{"default", "opus", "fable", "sonnet", "haiku"}) {
		t.Fatalf("names %q", names)
	}
	if label, effort, n := readSetModel([]string{"  ⎿  Set model to Opus 5.6 for this session", "     only with high effort"}); label != "Opus 5.6" || effort != "high" || n != 1 {
		t.Fatalf("%q %q %d", label, effort, n)
	}
}

func TestModelFamily(t *testing.T) {
	for in, want := range map[string]string{"opus": "opus", "claude-opus-5-6": "opus", "Claude-Haiku-5-5": "haiku", "gpt-6": "", "": "", "claude-mythos-5-2": ""} {
		if got := ModelFamily(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
