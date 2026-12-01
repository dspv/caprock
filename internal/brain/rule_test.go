package brain

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// ruleConflict is an open conflict between two decisions of one project on
// one topic.
func ruleConflict(t *testing.T, w *conflictWorld) store.BrainConflict {
	t.Helper()
	ctx := context.Background()
	db := w.e.st.DB()
	a := w.decision(t, "acme-api", "All API errors return 400", true)
	b := w.decision(t, "acme-api", "Validation errors return 422", true)
	if _, err := store.AddBrainConflict(ctx, db, a.ID, b.ID, "400 for every error vs 422 for validation", 0, 1); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := db.QueryRow(`SELECT id FROM brain_conflicts`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	c, err := store.GetBrainConflict(ctx, db, id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ruleRuns(t *testing.T, e *env, status string) (n int, tokens int64) {
	t.Helper()
	if err := e.st.DB().QueryRow(`SELECT COUNT(*), COALESCE(SUM(tokens_in + tokens_out), 0) FROM brain_runs WHERE session_id = ? AND status = ?`,
		store.BrainRuleSession, status).Scan(&n, &tokens); err != nil {
		t.Fatal(err)
	}
	return n, tokens
}

// The draft is written by the reader in use, sent both decisions (older
// first) and what clashes, and comes back redacted and clipped; its call is
// a brain_runs row of its own whose tokens count toward the daily limit.
func TestARuleIsDraftedByTheReader(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	c := ruleConflict(t, w)
	var got Request
	w.e.eng.Runner = RunnerFunc(func(_ context.Context, r Request) (Result, error) {
		got = r
		return Result{JSON: []byte(`{"title":"Validation errors return 422; every other client error returns 400","summary":"422 says what failed; 400 stays for the rest."}`),
			TokensIn: 700, TokensOut: 40, UsageReported: true}, nil
	})
	d := w.e.eng.DraftRule(ctx, c)
	if !d.Drafted || d.Why != "" || !strings.HasPrefix(d.Title, "Validation errors return 422") || d.Summary == "" {
		t.Fatalf("draft %+v", d)
	}
	if got.System != RuleSystem || got.Schema != RuleSchema {
		t.Errorf("not the rule's instructions: %q", got.System)
	}
	older := strings.Index(got.Prompt, "Older (#")
	newer := strings.Index(got.Prompt, "Newer (#")
	if older < 0 || newer < older || !strings.Contains(got.Prompt, "All API errors return 400") ||
		!strings.Contains(got.Prompt, "What clashes: 400 for every error vs 422 for validation") || !strings.Contains(got.Prompt, "Project: acme-api") {
		t.Errorf("prompt:\n%s", got.Prompt)
	}
	if n, tokens := ruleRuns(t, w.e, store.BrainRunOK); n != 1 || tokens != 740 {
		t.Errorf("recorded %d runs, %d tokens", n, tokens)
	}
	if w.e.eng.spent(ctx) != 740 {
		t.Errorf("the draft is not counted toward the limit: %d", w.e.eng.spent(ctx))
	}
}

// With no model, past the limit, with the extraction off, or when the call
// fails, there is no draft and it says why — never an error, never a wait
// on a call that is not made.
func TestWithoutADraftTheEditorOpensEmpty(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	c := ruleConflict(t, w)
	calls := 0
	// The reader answers raw, or fails with fail when it is set.
	var raw string
	var fail error
	w.e.eng.Runner = RunnerFunc(func(context.Context, Request) (Result, error) {
		calls++
		return Result{JSON: []byte(raw), UsageReported: true}, fail
	})

	fail = errors.New("not logged in")
	if d := w.e.eng.DraftRule(ctx, c); d.Drafted || d.Why != RuleFailed || d.Title != "" {
		t.Errorf("failed call: %+v", d)
	}
	if n, _ := ruleRuns(t, w.e, store.BrainRunFailed); n != 1 {
		t.Errorf("the failed draft is not recorded: %d", n)
	}
	fail, raw = nil, `{"title":"  ","summary":"x"}`
	if d := w.e.eng.DraftRule(ctx, c); d.Drafted || d.Why != RuleFailed {
		t.Errorf("no title: %+v", d)
	}

	calls = 0
	w.e.eng.ClaudeFound = func() bool { return false }
	if d := w.e.eng.DraftRule(ctx, c); d.Drafted || d.Why != RuleNoReader {
		t.Errorf("no reader: %+v", d)
	}
	w.e.eng.ClaudeFound = nil

	off := false
	w.e.cfg.Auto = &off
	if d := w.e.eng.DraftRule(ctx, c); d.Drafted || d.Why != RuleOff {
		t.Errorf("off: %+v", d)
	}
	w.e.cfg.Auto = on()

	if _, err := store.InsertBrainRun(ctx, w.e.st.DB(), store.BrainRun{SessionID: "s-spent", Status: store.BrainRunOK,
		TokensIn: DefaultDailyTokens, StartedAt: w.e.now.UnixMilli(), FinishedAt: w.e.now.UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	if d := w.e.eng.DraftRule(ctx, c); d.Drafted || d.Why != RuleLimit {
		t.Errorf("past the limit: %+v", d)
	}
	if calls != 0 {
		t.Errorf("%d calls made without a reader, off or past the limit", calls)
	}
}

// Saving a rule keeps a new decision of the project, by hand, on both
// decisions' topics with their keywords; it supersedes both, closes the
// conflict with kept the rule, and closes every other open conflict of
// either. A closed conflict takes no second rule; a rule needs a title.
func TestSavingARuleSupersedesBothAndClosesTheConflict(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	db := w.e.st.DB()
	c := ruleConflict(t, w)
	third := w.decision(t, "acme-api", "Auth errors return 400", true)
	if _, err := store.AddBrainConflict(ctx, db, c.A.ID, third.ID, "400 vs 401", 0, 2); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.RuleBrainConflict(ctx, db, c.ID, "  ", "", 10); !errors.Is(err, store.ErrBrainInvalid) {
		t.Errorf("a rule without a title: %v", err)
	}
	got, rule, err := store.RuleBrainConflict(ctx, db, c.ID, "Validation errors return 422; the rest 400", "422 names the field.", 10)
	if err != nil {
		t.Fatal(err)
	}
	if rule.Kind != store.BrainDecision || !rule.Manual || rule.Source.Project != "acme-api" || len(rule.Keywords) == 0 {
		t.Errorf("rule %+v", rule)
	}
	if got.State != store.BrainConflictResolved || got.Kept != rule.ID || got.ClosedAt != 10 {
		t.Errorf("conflict %+v", got)
	}
	for _, id := range []int64{c.A.ID, c.B.ID} {
		n, _ := store.GetBrainNode(ctx, db, id)
		if n.SupersededBy != rule.ID {
			t.Errorf("#%d superseded by %d, want the rule %d", id, n.SupersededBy, rule.ID)
		}
	}
	var onTopic int
	if err := db.QueryRow(`SELECT COUNT(*) FROM brain_edges WHERE src = ? AND dst = ? AND kind = 'part_of'`, rule.ID, w.topic).Scan(&onTopic); err != nil || onTopic != 1 {
		t.Errorf("the rule is not on the topic: %d %v", onTopic, err)
	}
	if open, _ := store.CountOpenBrainConflicts(ctx, db); open != 0 {
		t.Errorf("%d conflicts still open", open)
	}
	if _, _, err := store.RuleBrainConflict(ctx, db, c.ID, "Again", "", 11); !errors.Is(err, store.ErrBrainConflictClosed) {
		t.Errorf("a second rule: %v", err)
	}
}
