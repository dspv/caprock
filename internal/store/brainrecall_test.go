package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// recallFixture is a brain where another project, zen-onboard-1, knows a
// product called VoxDei, and "work" is everywhere.
func recallFixture(t *testing.T) (*Store, []BrainNode) {
	t.Helper()
	s := openTest(t)
	ctx := context.Background()
	var vox []BrainNode
	for i, title := range []string{"VoxDei onboarding asks for the voice sample first", "VoxDei pricing is per seat", "VoxDei voice model runs on the phone"} {
		n := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: title, Summary: "Why it matters for the onboarding flow.",
			Keywords: BrainKeywords{"VoxDei", "onboarding"},
			Source:   BrainSource{SessionID: fmt.Sprintf("zen-s%d", i), Project: "zen-onboard-1", Ts: 1764000000000}})
		vox = append(vox, n)
	}
	for i := range 30 {
		mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: fmt.Sprintf("Work item %d", i), Keywords: BrainKeywords{"work", "Werkzeug" + fmt.Sprint(i%2)},
			Source: BrainSource{SessionID: fmt.Sprintf("w%d", i), Project: "caprock"}})
	}
	// A person linked to one memory: names trigger through the graph too.
	p, err := EnsureBrainEntity(ctx, s.db, BrainPerson, "Mikita Ostrova", BrainSource{}, true, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := LinkBrain(ctx, s.db, vox[1].ID, p, "relates", 1, 1); err != nil {
		t.Fatal(err)
	}
	return s, vox
}

func recallPick(t *testing.T, s *Store, ask BrainRecallAsk) BrainRecallPick {
	t.Helper()
	ctx := context.Background()
	v, err := BuildBrainRecallVocab(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	p, err := BrainRecall(ctx, s.db, v.Match(ask), ask.Project)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The case this exists for: a session in caprock names a product another
// project's sessions knew, and is handed what they found.
func TestARareNameBringsAnotherProjectsMemories(t *testing.T) {
	s, vox := recallFixture(t)
	p := recallPick(t, s, BrainRecallAsk{Prompt: "what do we know about VoxDei?", Project: "caprock"})
	if len(p.Memories) != 3 {
		t.Fatalf("memories = %d, want the three VoxDei findings: %q", len(p.Memories), p.Text)
	}
	for _, n := range p.Memories {
		if n.Source.Project != "zen-onboard-1" {
			t.Errorf("brought %q from %q", n.Title, n.Source.Project)
		}
	}
	if !strings.HasPrefix(p.Text, BrainRecallHeader) {
		t.Errorf("no header saying where it is from: %q", p.Text)
	}
	for _, w := range []string{"the user did not write this", "may be stale", "get_memory", "2nd Brain"} {
		if !strings.Contains(p.Text, w) {
			t.Errorf("header lacks %q: %q", w, p.Text)
		}
	}
	line := fmt.Sprintf("- #%d finding (zen-onboard-1, 2025-11-24): ", vox[0].ID)
	if !strings.Contains(p.Text, line) {
		t.Errorf("line shape: want %q in %q", line, p.Text)
	}
	if n := utf8.RuneCountInString(p.Text); n > BrainRecallRunes {
		t.Errorf("text is %d runes, over %d", n, BrainRecallRunes)
	}
	if len(p.Terms) != 1 || p.Terms[0] != "voxdei" {
		t.Errorf("terms = %q", p.Terms)
	}
}

// No fuzzy matching and no common words: "Werk" is not "work", and "work"
// is in thirty memories, so it names none of them.
func TestACommonOrNearWordBringsNothing(t *testing.T) {
	s, _ := recallFixture(t)
	for _, prompt := range []string{"Werk on it", "let's work on it", "WORK", "Voxdeis", "vox dei", "/voxdei"} {
		p := recallPick(t, s, BrainRecallAsk{Prompt: prompt, Project: "caprock"})
		// "/voxdei" is a slash command: the daemon skips those before
		// matching; as text the word is still whole and matches.
		if prompt == "/voxdei" {
			continue
		}
		if p.Text != "" {
			t.Errorf("%q brought %q", prompt, p.Text)
		}
	}
}

// A name linked to a memory through the graph triggers as a phrase.
func TestALinkedPersonsNameTriggers(t *testing.T) {
	s, vox := recallFixture(t)
	p := recallPick(t, s, BrainRecallAsk{Prompt: "Ask mikita ostrova about it", Project: "caprock"})
	if len(p.Memories) != 1 || p.Memories[0].ID != vox[1].ID {
		t.Fatalf("got %+v", p.Memories)
	}
}

// The session's own project's name never triggers, and a name or memory a
// session was already given does not come again.
func TestOwnProjectAndUsedNamesDoNotTrigger(t *testing.T) {
	s, vox := recallFixture(t)
	if p := recallPick(t, s, BrainRecallAsk{Prompt: "back in zen-onboard-1 again", Project: "zen-onboard-1"}); p.Text != "" {
		t.Errorf("own project's name brought %q", p.Text)
	}
	if p := recallPick(t, s, BrainRecallAsk{Prompt: "VoxDei", Project: "caprock", UsedTerms: map[string]bool{"voxdei": true}}); p.Text != "" {
		t.Errorf("a used name brought %q", p.Text)
	}
	p := recallPick(t, s, BrainRecallAsk{Prompt: "VoxDei", Project: "caprock", UsedNodes: map[int64]bool{vox[0].ID: true, vox[1].ID: true}})
	if len(p.Memories) != 1 || p.Memories[0].ID != vox[2].ID {
		t.Errorf("used memories came again: %+v", p.Memories)
	}
}

// At most one memory per source session, and a superseded one never.
func TestRecallPicksOnePerSessionAndNothingSuperseded(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	a := mustBrain(t, s, BrainNode{Kind: BrainDecision, Title: "Quarkle ships weekly", Keywords: BrainKeywords{"Quarkle"}, Source: BrainSource{SessionID: "one", Project: "x"}})
	mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Quarkle build is slow", Keywords: BrainKeywords{"Quarkle"}, Source: BrainSource{SessionID: "one", Project: "x"}})
	b := mustBrain(t, s, BrainNode{Kind: BrainDecision, Title: "Quarkle ships daily", Keywords: BrainKeywords{"Quarkle"}, Source: BrainSource{SessionID: "two", Project: "x"}})
	if err := LinkBrain(ctx, s.db, b.ID, a.ID, "supersedes", 1, 1); err != nil {
		t.Fatal(err)
	}
	p := recallPick(t, s, BrainRecallAsk{Prompt: "how often does Quarkle ship", Project: "y"})
	if len(p.Memories) != 2 {
		t.Fatalf("got %d: %q", len(p.Memories), p.Text)
	}
	for _, n := range p.Memories {
		if n.ID == a.ID {
			t.Errorf("superseded memory brought: %q", p.Text)
		}
	}
}

// A short word triggers only when the prompt writes it as a name.
func TestAShortNameNeedsCapitals(t *testing.T) {
	s := openTest(t)
	mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Zed editor keymap", Keywords: BrainKeywords{"Zed"}, Source: BrainSource{Project: "x"}})
	for prompt, want := range map[string]bool{
		"open it in zed":       false,
		"Zed. That is all":     false, // a sentence's first word
		"open it in Zed":       true,
		"what about ZED today": true,
	} {
		got := recallPick(t, s, BrainRecallAsk{Prompt: prompt, Project: "y"}).Text != ""
		if got != want {
			t.Errorf("%q: triggered = %v, want %v", prompt, got, want)
		}
	}
}

func TestBrainInjectionsRoundTrip(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	if err := InsertBrainInjection(ctx, s.db, BrainInjection{SessionID: "s", Ts: 10, Kind: BrainInjectionPrompt, NodeIDs: []int64{4, 5}, Terms: []string{"voxdei"}, Runes: 300, Ms: 3}); err != nil {
		t.Fatal(err)
	}
	got, err := BrainInjectionsOf(ctx, s.db, "s")
	if err != nil || len(got) != 1 || len(got[0].NodeIDs) != 2 || got[0].Terms[0] != "voxdei" {
		t.Fatalf("%+v %v", got, err)
	}
	prompts, mems, err := BrainRecalledSince(ctx, s.db, 0)
	if err != nil || prompts != 1 || mems != 2 {
		t.Errorf("counted %d prompts, %d memories, %v", prompts, mems, err)
	}
}

// The prompts that brought noise on the owner's machine (2026-11-29): each
// was matched by a dictionary word or a phrase of them, some written with a
// capital. None names anything, so none brings anything.
func TestDictionaryWordsNeverTrigger(t *testing.T) {
	s := openTest(t)
	for i, kw := range []string{"runbook", "content", "alert", "social", "schedule", "cross session", "fast forward",
		"weekly limit", "integration", "merge target", "gitlab", "scope"} {
		mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Note on " + kw, Keywords: BrainKeywords{kw},
			Source: BrainSource{SessionID: fmt.Sprintf("n%d", i), Project: "elsewhere"}})
	}
	for _, prompt := range []string{
		"write the runbook for the content alert",
		"Update the Runbook so the Content Alert fires once",
		"draft the social schedule for next week",
		"cross session messages should fast forward",
		"Cross Session should Fast Forward",
		"we hit the weekly limit again",
		"Integration: pick the merge target for GitLab and keep the scope small",
		"what is the SCOPE here",
	} {
		if p := recallPick(t, s, BrainRecallAsk{Prompt: prompt, Project: "caprock"}); p.Text != "" {
			t.Errorf("%q brought %q", prompt, p.Text)
		}
	}
}

// A name with a digit triggers as a phrase however it is cased; "Win" alone
// is a word.
func TestANameWithADigitTriggers(t *testing.T) {
	s := openTest(t)
	mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Win PC1 runs the Windows checks", Keywords: BrainKeywords{"Win PC1"}, Source: BrainSource{Project: "x"}})
	for prompt, want := range map[string]bool{
		"is Win PC1 online?":         true,
		"start the tests on win pc1": true,
		"did we win the deal":        false,
	} {
		if got := recallPick(t, s, BrainRecallAsk{Prompt: prompt, Project: "y"}).Text != ""; got != want {
			t.Errorf("%q: triggered = %v, want %v", prompt, got, want)
		}
	}
}

// An entity's name triggers written plainly; a common word of one written
// plainly does not.
func TestAnEntityNameTriggersAsWritten(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	m := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Servers come from a reseller", Source: BrainSource{Project: "x"}})
	e, err := EnsureBrainEntity(ctx, s.db, BrainTopic, "Contabo", BrainSource{}, true, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE brain_nodes SET entity_type = 'company' WHERE id = ?`, e); err != nil {
		t.Fatal(err)
	}
	if err := LinkBrain(ctx, s.db, m.ID, e, "mentions", 1, 1); err != nil {
		t.Fatal(err)
	}
	if p := recallPick(t, s, BrainRecallAsk{Prompt: "contabo is down again", Project: "y"}); len(p.Memories) != 1 {
		t.Errorf("an entity's name written plainly brought %q", p.Text)
	}
}

// One good hit goes alone: a memory scoring under half the best is left
// out rather than padding the answer.
func TestAWeakMatchDoesNotPadAGoodOne(t *testing.T) {
	s := openTest(t)
	best := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "VoxDei hosts on Hetzner", Keywords: BrainKeywords{"VoxDei", "Hetzner"},
		Source: BrainSource{SessionID: "a", Project: "x"}})
	for i := range 20 {
		mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: fmt.Sprintf("Hetzner note %d", i), Keywords: BrainKeywords{"Hetzner"},
			Source: BrainSource{SessionID: fmt.Sprintf("h%d", i), Project: "x"}})
	}
	for i := range 30 {
		mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: fmt.Sprintf("Filler %d", i), Keywords: BrainKeywords{"filler"},
			Source: BrainSource{SessionID: fmt.Sprintf("f%d", i), Project: "x"}})
	}
	p := recallPick(t, s, BrainRecallAsk{Prompt: "move VoxDei off Hetzner", Project: "y"})
	if len(p.Memories) != 1 || p.Memories[0].ID != best.ID {
		t.Errorf("want the one VoxDei memory alone, got %q", p.Text)
	}
}

// What Claude Code wraps into a prompt itself is cut out; what the user
// pasted stays.
func TestBrainRecallTypedCutsTheHarnessBlocks(t *testing.T) {
	for in, want := range map[string]string{
		`<system-reminder>VoxDei is due</system-reminder>`:                           "",
		"<cross-session-message from=\"s-2\">\nask VoxDei\n</cross-session-message>": "",
		"<task-notification><task-id>1</task-id>VoxDei done</task-notification>  ":   "",
		"look at VoxDei <system-reminder>Contabo</system-reminder> today":            "look at VoxDei   today",
		"<system-reminder>never closed VoxDei":                                       "",
		"<agent-result id=\"3\">VoxDei</agent-result> and Contabo":                   "and Contabo",
		"<pasted_content>VoxDei pricing</pasted_content>":                            "<pasted_content>VoxDei pricing</pasted_content>",
		"if a <b and c > d then <my-tag> stays":                                      "if a <b and c > d then <my-tag> stays",
		"plain prompt":                                                               "plain prompt",
	} {
		if got := BrainRecallTyped(in); got != want {
			t.Errorf("BrainRecallTyped(%q) = %q, want %q", in, got, want)
		}
	}
}
