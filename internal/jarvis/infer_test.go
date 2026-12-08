package jarvis

import (
	"strings"
	"testing"
)

// The fixtures are built from \u escapes: the repository holds no Cyrillic
// (CLAUDE.md rule 5). Each names what it says in English.
const (
	// "I did the commit" / with the feminine ending.
	ruIDid  = "я сделал коммит"
	ruIDidF = "я сделала коммит"
	// "I already asked you" / feminine: a filler between pronoun and verb.
	ruIAsked  = "я уже просил тебя"
	ruIAskedF = "я уже просила тебя"
	// "I am ready" / feminine: a short adjective.
	ruReady  = "я готов"
	ruReadyF = "я готова"
	// "fix the tests" / "check the build": Russian with no gendered form.
	ruFix   = "почини тесты"
	ruCheck = "проверь сборку"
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
