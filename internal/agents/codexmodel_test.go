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

// fakeCodexMenu behaves as Codex 0.178.0 was measured to: /model opens the
// models, eight on the screen at once, going round at the ends; Enter opens a
// model's levels; s takes the marked one for the session.
type fakeCodexMenu struct {
	models  []string
	current int
	levels  []string // the first list's; "More reasoning…" leads to Max, Ultra
	auto    bool     // a short menu stands first
	old     bool     // no "s session" among the keys
	mark    string   // the marker; "" is Codex's

	draft string
	open  string // "", "auto", "models", "levels", "more"
	at    int
	top   int
	model int
	said  []string
	saved bool // Enter on a level
	stray int  // Escapes with no menu open: they interrupt a turn
}

var codexModels = []string{
	"GPT-6.3-Astra", "GPT-6.2-Sol", "GPT-6.2-Astra", "GPT-6.1 Terra", "GPT-6.1-Sol", "GPT-6-Astra", "GPT-6-Sol", "GPT-6-Luna", "GPT-5.6-Sol", "GPT-5.6-Terra", "GPT-5.6-Luna",
}
var codexFour = []string{"Low (default)", "Medium", "High", "Extra high", "More reasoning…"}

func (f *fakeCodexMenu) list() (title string, rows []string, keys string) {
	switch f.open {
	case "auto":
		return "Select Model", []string{"Auto", "All models"}, "enter select · esc back"
	case "models":
		rows = slices.Clone(f.models)
		rows[f.current] += " (current)"
		return "Select Model and Effort", rows, "enter select · esc back"
	case "levels":
		keys = "enter default · s session · esc back"
		if f.old {
			keys = "enter confirm · esc back"
		}
		if strings.HasPrefix(f.levels[f.at], "More") {
			keys = "enter select · esc back"
		}
		return "Select Reasoning Level for " + f.models[f.model], f.levels, keys
	case "more":
		return "Advanced Reasoning", []string{"Max", "Ultra"}, "enter session · esc back"
	}
	return "", nil, ""
}

func (f *fakeCodexMenu) draw() string {
	l := append([]string{"› an earlier message", ""}, f.said...)
	if title, rows, keys := f.list(); f.open != "" {
		l = append(l, "", "  "+title, "")
		f.top = min(f.top, f.at)
		f.top = max(f.top, f.at-7)
		for i := f.top; i < min(f.top+8, len(rows)); i++ {
			mark := "  "
			if i == f.at {
				if mark = "› "; f.mark != "" {
					mark = f.mark
				}
			}
			// The tenth and on carry no number.
			no := fmt.Sprintf("%d. ", i+1)
			if i > 8 {
				no = "    "
			}
			l = append(l, fmt.Sprintf("%s%s%-24s  what it is for", mark, no, rows[i]), strings.Repeat(" ", 28)+"in a second line")
		}
		if f.top+8 < len(rows) {
			l = append(l, "↓")
		}
		l = append(l, "", "  "+keys)
	} else {
		rule, text := strings.Repeat("─", 40), f.draft
		if strings.HasPrefix(text, "/") {
			l = append(l, "› /model  choose what model and reasoning effort to use", "")
		}
		if text == "" {
			text = "Ask Codex to do anything"
		}
		l = append(l, rule, "› "+text, rule, "  GPT-6-Astra low · ~/proj")
	}
	return "\x1b[2J\x1b[H" + strings.Join(l, "\r\n")
}

func (f *fakeCodexMenu) show(open string, at int) { f.open, f.at, f.top = open, at, 0 }

func (f *fakeCodexMenu) key(p string) {
	_, rows, keys := f.list()
	switch {
	case f.open == "" && p == keyEsc:
		f.stray++
	case f.open == "" && p == "\r" && f.draft == modelCommand:
		f.draft = ""
		if f.auto {
			f.show("auto", 0)
		} else {
			f.show("models", f.current)
		}
	case f.open == "" && strings.Trim(p, "\x7f") == "":
		f.draft = f.draft[:max(0, len(f.draft)-len(p))]
	case f.open == "":
		f.draft += p
	case p == keyDown:
		f.at = (f.at + 1) % len(rows)
	case p == keyUp:
		f.at = (f.at + len(rows) - 1) % len(rows)
	case p == keyEsc && f.open == "more":
		f.show("levels", len(f.levels)-1)
	case p == keyEsc && f.open == "levels":
		f.show("models", f.model)
	case p == keyEsc:
		f.open = ""
	case p == "\r" && f.open == "auto" && f.at == 1:
		f.show("models", f.current)
	case p == "\r" && f.open == "models":
		f.model = f.at
		f.show("levels", 0)
	case p == "\r" && f.open == "levels" && strings.HasPrefix(rows[f.at], "More"):
		f.show("more", 0)
	case p == "\r":
		f.saved = true
	case p == keySession && strings.Contains(keys, "session"):
		level := codexLevels[strings.ToLower(strings.TrimSuffix(rows[f.at], " (default)"))]
		f.current, f.open = f.model, ""
		f.said = append(f.said, "• Model changed to "+codexSlug(f.models[f.model])+" "+level+" for this", "session only")
	}
}

func startCodexMenu(t *testing.T, menu *fakeCodexMenu) (*Manager, *fakePTY) {
	t.Helper()
	defer func(d time.Duration) { t.Cleanup(func() { modelWait = d }) }(modelWait)
	modelWait = 1500 * time.Millisecond
	m, f, _ := spawnOwned(t)
	a, _ := m.Get("fixed-session-id")
	a.Kind = AgentCodex
	if menu.models == nil {
		menu.models, menu.current = codexModels, 5
	}
	if menu.levels == nil {
		menu.levels = codexFour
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

func TestSwitchCodexModelForThisSessionOnly(t *testing.T) {
	for _, tc := range []struct {
		name          string
		menu          *fakeCodexMenu
		model, effort string
		want          PickedModel
	}{
		{"the effort alone", &fakeCodexMenu{}, "", "high", PickedModel{Label: "GPT-6-Astra", Effort: "high"}},
		{"extra high", &fakeCodexMenu{}, "", "xhigh", PickedModel{Label: "GPT-6-Astra", Effort: "xhigh"}},
		{"max, behind More reasoning", &fakeCodexMenu{}, "", "max", PickedModel{Label: "GPT-6-Astra", Effort: "max"}},
		{"a model above", &fakeCodexMenu{}, "gpt-6.1-terra", "medium", PickedModel{Label: "GPT-6.1 Terra", Effort: "medium"}},
		{"a model off the screen", &fakeCodexMenu{}, "gpt-5.6-terra", "", PickedModel{Label: "GPT-5.6-Terra", Effort: "low"}},
		{"past the last to the first", &fakeCodexMenu{models: codexModels, current: 10}, "gpt-6.3-astra", "", PickedModel{Label: "GPT-6.3-Astra", Effort: "low"}},
		{"after the short menu", &fakeCodexMenu{auto: true}, "gpt-6.2-sol", "low", PickedModel{Label: "GPT-6.2-Sol", Effort: "low"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, f := startCodexMenu(t, tc.menu)
			// Twice: the second finds the first one's words on the screen.
			for range 2 {
				got, err := m.SwitchModel(context.Background(), "fixed-session-id", tc.model, tc.effort)
				if err != nil || got != tc.want {
					t.Fatalf("got %+v, %v after typing %q", got, err, f.session.typed())
				}
			}
			if tc.menu.saved || tc.menu.open != "" || tc.menu.draft != "" || tc.menu.stray > 0 {
				t.Fatalf("left at %+v", tc.menu)
			}
		})
	}
}

func TestSwitchCodexModelLeavesTheSessionAsItWas(t *testing.T) {
	for _, tc := range []struct {
		name          string
		menu          *fakeCodexMenu
		model, effort string
		want          error
		draft         string
	}{
		{"a draft in the prompt", &fakeCodexMenu{draft: "half a thought"}, "", "high", ErrModelDraft, "half a thought"},
		{"a model the menu lacks", &fakeCodexMenu{}, "gpt-4", "", ErrModelMissing, ""},
		{"a level the model lacks", &fakeCodexMenu{levels: codexFour[:3]}, "", "max", ErrModelEffort, ""},
		{"no session-only pick", &fakeCodexMenu{old: true}, "", "high", ErrModelOld, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, f := startCodexMenu(t, tc.menu)
			_, err := m.SwitchModel(context.Background(), "fixed-session-id", tc.model, tc.effort)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
			// An Escape too many would interrupt a running turn.
			if tc.menu.open != "" || tc.menu.saved || len(tc.menu.said) > 0 || tc.menu.draft != tc.draft || tc.menu.stray > 0 {
				t.Fatalf("left at %+v after typing %q", tc.menu, f.session.typed())
			}
		})
	}
}

func TestCodexMenuThatCannotBeReadIsClosed(t *testing.T) {
	// The marker is nowhere to be seen: a version that draws it otherwise.
	menu := &fakeCodexMenu{mark: "* "}
	m, f := startCodexMenu(t, menu)
	if _, err := m.SwitchModel(context.Background(), "fixed-session-id", "", "high"); !errors.Is(err, ErrModelStuck) {
		t.Fatalf("err %v", err)
	}
	if menu.open != "" || menu.stray > 0 || menu.saved {
		t.Fatalf("left at %+v after typing %q", menu, f.session.typed())
	}
}

// The menus as 0.178.0 draws them in a terminal 44 columns wide.
func TestReadCodexMenuInANarrowTerminal(t *testing.T) {
	models := strings.Split(`  Select Model and Effort

  4. GPT-6.1 Terra
  5. GPT-6.1-Sol
› 6. GPT-6-Astra (current)
↓

  enter select · esc back`, "\n")
	m, ok := readCodexMenu(models)
	if !ok || m.at() != "GPT-6-Astra" || m.session || !slices.Equal(m.rows, []string{"GPT-6.1 Terra", "GPT-6.1-Sol", "GPT-6-Astra"}) {
		t.Fatalf("%+v, %v", m, ok)
	}
	levels := strings.Split(`  Select Reasoning Level for GPT-6-Astra

  1. Low (default)
› 2. Medium (current)

  enter scope · s session · esc back`, "\n")
	if m, ok := readCodexMenu(levels); !ok || m.at() != "Medium" || !m.session || !m.levels() {
		t.Fatalf("%+v, %v", m, ok)
	}
	if slug, effort, n := readCodexSet([]string{"• Model changed to gpt-6-astra low for this", "session only"}); slug != "gpt-6-astra" || effort != "low" || n != 1 {
		t.Fatalf("%q %q %d", slug, effort, n)
	}
}
