package brain

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

func TestTheReaderComparesAMemoryWithTheTeams(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	theirs := []Said{{"All errors return 400", ""}, {"Deploy on Tuesday", ""}, {"Validation answers 422", "with a list"}, {"Errors are JSON", ""}}
	calls := 0
	w.e.eng.Runner = RunnerFunc(func(_ context.Context, r Request) (Result, error) {
		calls++
		if r.System != ConflictSystem || !strings.Contains(r.Prompt, "Pair 3\nNewer: Validation errors return 422 — always\nOlder: Validation answers 422 — with a list") {
			t.Errorf("prompt:\n%s", r.Prompt)
		}
		return Result{JSON: []byte(`{"pairs":[{"pair":1,"class":"contradicts","reason":"422 against 400"},{"pair":2,"class":"unrelated"},{"pair":3,"class":"same"},{"pair":4,"class":"contradicts","reason":" "}]}`),
			TokensIn: 100, TokensOut: 10, UsageReported: true}, nil
	})
	mine := Said{"Validation errors return 422", "always"}
	got, why := w.e.eng.CompareTeam(ctx, 5, mine, theirs)
	if why != "" || len(got) != 2 || got[0] != (Clash{0, ConflictContradicts, "422 against 400"}) || got[1] != (Clash{2, ConflictSame, ""}) {
		t.Errorf("%q %+v", why, got)
	}
	if n, tokens := ruleRuns(t, w.e, store.BrainRunOK); n != 1 || tokens != 110 {
		t.Errorf("recorded %d runs, %d tokens", n, tokens)
	}
	if got, why := w.e.eng.CompareTeam(ctx, 5, mine, nil); got != nil || why != "" || calls != 1 {
		t.Errorf("nothing to compare: %v %q, %d calls", got, why, calls)
	}
	w.e.eng.Runner = RunnerFunc(func(context.Context, Request) (Result, error) { return Result{}, errors.New("signed out") })
	if got, why := w.e.eng.CompareTeam(ctx, 5, mine, theirs); got != nil || why != RuleFailed {
		t.Errorf("a failure: %v %q", got, why)
	}
}
