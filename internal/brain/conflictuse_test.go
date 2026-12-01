package brain

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// useRuns counts the checks on use recorded, by status.
func useRuns(t *testing.T, e *env) map[string]int {
	t.Helper()
	rows, err := e.st.DB().Query(`SELECT status, COUNT(*) FROM brain_runs WHERE session_id = ? GROUP BY status`, store.BrainConflictsUseSession)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			t.Fatal(err)
		}
		out[s] = n
	}
	return out
}

// An old decision — kept before the check after the reads began — is
// queued when it is used and compared with the newer current decisions on
// its topics after the next wake's reads. A contradiction is an open
// conflict in line from the use; the queue is emptied; the check is a
// brain_runs row of its own with its tokens, so it counts toward the limit.
func TestAnOldDecisionIsCheckedWhenUsed(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	db := w.e.st.DB()
	old := w.decision(t, "acme-api", "All API errors return 400", true)
	newer := w.decision(t, "acme-api", "Validation errors return 422", true)
	w.decision(t, "acme-api", "Deploy on Fridays", false)
	w.startHere(t)

	usedAt := w.e.now.UnixMilli()
	w.e.eng.MemoriesUsed([]store.BrainNode{old, {ID: 999, Kind: store.BrainIdea, Source: store.BrainSource{Project: "acme-api"}}})
	if q := w.e.eng.Queued(); !slices.Equal(q, []int64{old.ID}) {
		t.Fatalf("queued %v, want only the decision %d", q, old.ID)
	}
	w.e.conflicts = answerBy(map[int64][2]string{old.ID: {ConflictContradicts, "400 for every error vs 422 for validation"}})
	w.e.now = w.e.now.Add(time.Minute)
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 {
		t.Fatalf("%d checks, want 1 (the one on use)", len(w.e.checks))
	}
	sent := sentPairs(w.e.checks[0].Prompt)
	if len(sent) != 1 || sent[1] != [2]int64{newer.ID, old.ID} {
		t.Fatalf("sent %v, want the newer against the old one", sent)
	}
	open, err := store.BrainConflictsTurn(ctx, db, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].UsedAt != usedAt {
		t.Fatalf("open %+v, want one in line at the use (%d)", open, usedAt)
	}
	if q := w.e.eng.Queued(); len(q) != 0 {
		t.Errorf("the queue keeps %v", q)
	}
	if runs := useRuns(t, w.e); runs[store.BrainRunOK] != 1 {
		t.Errorf("runs %v, want one ok", runs)
	}
	if spent := w.e.eng.spent(ctx); spent != 960 {
		t.Errorf("spent %d, want the check's 960 tokens", spent)
	}
}

// A pair classed once is not asked about again: used again, the decision
// leaves the queue without a call. Once one side changes, it is asked again.
func TestAPairCheckedOnceIsNotCheckedAgainUntilOneChanges(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	old := w.decision(t, "acme-api", "All API errors return 400", true)
	newer := w.decision(t, "acme-api", "Errors carry a JSON body", true)
	w.startHere(t)
	w.e.conflicts = answerBy(nil) // every pair unrelated

	w.e.eng.MemoriesUsed([]store.BrainNode{old})
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 {
		t.Fatalf("%d checks, want 1", len(w.e.checks))
	}
	w.e.now = w.e.now.Add(2 * UseCheckEvery)
	w.e.eng.MemoriesUsed([]store.BrainNode{old})
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 {
		t.Fatalf("the same pair was asked again: %d checks", len(w.e.checks))
	}
	if q := w.e.eng.Queued(); len(q) != 0 {
		t.Errorf("with nothing to compare it leaves the queue: %v", q)
	}

	w.e.now = w.e.now.Add(time.Minute)
	text := "Errors carry a JSON body with a code"
	if _, err := store.UpdateBrainNode(ctx, w.e.st.DB(), newer.ID, store.BrainPatch{Title: &text}, w.e.now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	w.e.now = w.e.now.Add(2 * UseCheckEvery)
	w.e.eng.MemoriesUsed([]store.BrainNode{old})
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 2 {
		t.Errorf("a changed side is asked again: %d checks, want 2", len(w.e.checks))
	}
}

// The check on use runs from leftover budget only and at most once every
// UseCheckEvery; while it waits the queue keeps its decisions. With the
// extraction off nothing is queued.
func TestTheCheckOnUseIsGatedByBudgetAndRate(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	db := w.e.st.DB()
	a := w.decision(t, "acme-api", "All API errors return 400", true)
	b := w.decision(t, "acme-api", "Auth errors return 400", true)
	w.decision(t, "acme-api", "Validation errors return 422", true)
	w.startHere(t)

	// 85% of the daily limit spent: under the cap, past the share.
	if _, err := store.InsertBrainRun(ctx, db, store.BrainRun{SessionID: "s-spent", Status: store.BrainRunOK,
		TokensIn: int64(0.85 * float64(DefaultDailyTokens)), StartedAt: w.e.now.UnixMilli(), FinishedAt: w.e.now.UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	w.e.eng.MemoriesUsed([]store.BrainNode{a})
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 0 || len(w.e.eng.Queued()) != 1 {
		t.Fatalf("past the share: %d checks, queue %v", len(w.e.checks), w.e.eng.Queued())
	}

	// A day later the budget is back: one check, then none within the hour.
	w.e.now = w.e.now.Add(25 * time.Hour)
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 {
		t.Fatalf("%d checks, want 1", len(w.e.checks))
	}
	w.e.eng.MemoriesUsed([]store.BrainNode{b})
	w.e.now = w.e.now.Add(UseCheckEvery / 2)
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 || !slices.Equal(w.e.eng.Queued(), []int64{b.ID}) {
		t.Fatalf("within the rate: %d checks, queue %v", len(w.e.checks), w.e.eng.Queued())
	}
	w.e.now = w.e.now.Add(UseCheckEvery)
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 2 {
		t.Errorf("after the rate: %d checks, want 2", len(w.e.checks))
	}

	off := false
	w.e.cfg.Auto = &off
	w.e.eng.MemoriesUsed([]store.BrainNode{a})
	if q := w.e.eng.Queued(); len(q) != 0 {
		t.Errorf("queued with the extraction off: %v", q)
	}
}

// Queuing never waits: while a check on use is out at the reader, a use
// is queued at once.
func TestQueuingNeverWaitsForACheck(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	old := w.decision(t, "acme-api", "All API errors return 400", true)
	w.decision(t, "acme-api", "Validation errors return 422", true)
	other := w.decision(t, "acme-api", "Auth errors return 400", true)
	w.startHere(t)

	in, release := make(chan struct{}), make(chan struct{})
	w.e.conflicts = func(Request) (Result, error) {
		close(in)
		<-release
		return Result{JSON: []byte(`{"pairs":[]}`), UsageReported: true}, nil
	}
	w.e.eng.MemoriesUsed([]store.BrainNode{old})
	done := make(chan error, 1)
	go func() {
		_, err := w.e.eng.Wake(ctx)
		done <- err
	}()
	<-in
	// The check is held at the reader until release, which comes only after
	// these return: had queuing waited for the wake, this would never end.
	w.e.eng.MemoriesUsed([]store.BrainNode{other})
	queued := w.e.eng.Queued()
	if !slices.Contains(queued, other.ID) {
		t.Errorf("queue %v lacks the new use", queued)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// At most BrainConflictsShown open conflicts are in turn, the oldest used
// first; a closed one makes way for the next.
func TestAtMostTwoConflictsAreShownOldestUsedFirst(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	db := w.e.st.DB()
	base := w.decision(t, "acme-api", "All API errors return 400", true)
	var ids []int64
	for i, used := range []int64{300, 100, 200} {
		n := w.decision(t, "acme-api", []string{"Validation errors return 422", "Auth errors return 401", "Missing ones return 404"}[i], true)
		if _, err := store.AddBrainConflictUsed(ctx, db, base.ID, n.ID, "status codes clash", 0, 1000, used); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := db.QueryRow(`SELECT id FROM brain_conflicts WHERE b = ?`, n.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	turn, err := store.BrainConflictsTurn(ctx, db, store.BrainConflictsShown)
	if err != nil {
		t.Fatal(err)
	}
	if store.BrainConflictsShown != 2 || len(turn) != 2 || turn[0].ID != ids[1] || turn[1].ID != ids[2] {
		t.Fatalf("turn %+v, want %d then %d", turn, ids[1], ids[2])
	}
	if _, err := store.DismissBrainConflict(ctx, db, ids[1], "", 2000); err != nil {
		t.Fatal(err)
	}
	turn, _ = store.BrainConflictsTurn(ctx, db, store.BrainConflictsShown)
	if len(turn) != 2 || turn[0].ID != ids[2] || turn[1].ID != ids[0] {
		t.Errorf("after one closed, turn %+v, want %d then %d", turn, ids[2], ids[0])
	}
}
