package jarvis

import (
	"strings"
	"testing"
)

// The fixtures are built from \u escapes: the repository holds no Cyrillic
// (CLAUDE.md rule 5). Each names what it says in English.
const (
	// "I did the commit" / with the feminine ending.
	ruIDid  = "\u044f \u0441\u0434\u0435\u043b\u0430\u043b \u043a\u043e\u043c\u043c\u0438\u0442"
	ruIDidF = "\u044f \u0441\u0434\u0435\u043b\u0430\u043b\u0430 \u043a\u043e\u043c\u043c\u0438\u0442"
	// "I already asked you" / feminine: a filler between pronoun and verb.
	ruIAsked  = "\u044f \u0443\u0436\u0435 \u043f\u0440\u043e\u0441\u0438\u043b \u0442\u0435\u0431\u044f"
	ruIAskedF = "\u044f \u0443\u0436\u0435 \u043f\u0440\u043e\u0441\u0438\u043b\u0430 \u0442\u0435\u0431\u044f"
	// "I am ready" / feminine: a short adjective.
	ruReady  = "\u044f \u0433\u043e\u0442\u043e\u0432"
	ruReadyF = "\u044f \u0433\u043e\u0442\u043e\u0432\u0430"
	// "fix the tests" / "check the build": Russian with no gendered form.
	ruFix   = "\u043f\u043e\u0447\u0438\u043d\u0438 \u0442\u0435\u0441\u0442\u044b"
	ruCheck = "\u043f\u0440\u043e\u0432\u0435\u0440\u044c \u0441\u0431\u043e\u0440\u043a\u0443"
)

func TestInferRussianMasculine(t *testing.T) {
	got := Infer([]string{ruIDid, ruIAsked, ruReady, ruFix, ruCheck, "ok"})
	if got.Lang != LangRU || got.Gender != GenderMasculine || got.GenderEvidence != 3 || got.GenderConfidence != 1 {
		t.Fatalf("got %+v", got)
	}
	if got.LangConfidence < 0.8 {
		t.Fatalf("language confidence %v", got.LangConfidence)
	}
}

func TestInferRussianFeminine(t *testing.T) {
	got := Infer([]string{ruIDidF, ruIAskedF, ruReadyF, ruFix})
	if got.Lang != LangRU || got.Gender != GenderFeminine || got.GenderEvidence != 3 {
		t.Fatalf("got %+v", got)
	}
}

// Too little evidence, or a split, is neutral.
func TestInferGenderNeedsEvidence(t *testing.T) {
	if got := Infer([]string{ruIDid, ruIAsked, ruFix}); got.Gender != GenderNeutral || got.GenderEvidence != 2 {
		t.Fatalf("two forms: %+v", got)
	}
	if got := Infer([]string{ruIDid, ruIAsked, ruReady, ruIDidF, ruIAskedF}); got.Gender != GenderNeutral || got.GenderConfidence != 0.6 {
		t.Fatalf("split: %+v", got)
	}
}

// English prompts are English, neutral; code, paths and injected blocks do
// not vote.
func TestInferEnglishAndNoise(t *testing.T) {
	got := Infer([]string{"Fix the login test", "Please rebase on master", ruFix,
		"<task-notification>" + strings.Repeat(ruFix+" ", 20) + "</task-notification>",
		"```\n" + strings.Repeat(ruCheck+"\n", 20) + "```\nship it"})
	if got.Lang != LangEN || got.Gender != GenderNeutral {
		t.Fatalf("got %+v", got)
	}
	if got.Prompts != 4 {
		t.Fatalf("an injected block was read: %d prompts", got.Prompts)
	}
	if empty := Infer(nil); empty.Lang != LangEN || empty.Gender != GenderNeutral || empty.Prompts != 0 {
		t.Fatalf("nothing: %+v", empty)
	}
}
