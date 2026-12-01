package brain

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// conflictWorld is a project's decisions on one topic, kept before the
// check starts, and helpers to add more after.
type conflictWorld struct {
	e     *env
	topic int64
}

func newConflictWorld(t *testing.T) *conflictWorld {
	t.Helper()
	e := newEnv(t, func(Request) (Result, error) { return Result{}, nil })
	tp, _, err := store.InsertBrainNode(context.Background(), e.st.DB(), store.BrainNode{Kind: store.BrainTopic, Title: "api errors"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return &conflictWorld{e: e, topic: tp.ID}
}

// decision keeps a decision in a project, on the world's topic when onTopic.
func (w *conflictWorld) decision(t *testing.T, project, title string, onTopic bool) store.BrainNode {
	t.Helper()
	ctx := context.Background()
	db := w.e.st.DB()
	w.e.now = w.e.now.Add(time.Second)
	n, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: store.BrainDecision, Title: title, Summary: title + ".",
		Keywords: []string{"api", "errors"}, Source: store.BrainSource{Project: project}}, w.e.now.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if onTopic {
		if err := store.LinkBrain(ctx, db, n.ID, w.topic, store.EdgePartOf, 1, 1); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

// startHere makes the check start after everything kept so far, as
// migration 0104 does on a database with memories.
func (w *conflictWorld) startHere(t *testing.T) {
	t.Helper()
	var max int64
	if err := w.e.st.DB().QueryRow(`SELECT MAX(id) FROM brain_nodes`).Scan(&max); err != nil {
		t.Fatal(err)
	}
	if err := w.e.st.SetMeta(context.Background(), "brain_conflicts_from", strconv.FormatInt(max, 10)); err != nil {
		t.Fatal(err)
	}
}

var pairRe = regexp.MustCompile(`Pair (\d+)\nNewer: #(\d+) [^\n]*\nOlder: #(\d+)`)

// sentPairs reads a check's prompt back: pair number to [newer, older].
func sentPairs(prompt string) map[int][2]int64 {
	out := map[int][2]int64{}
	for _, m := range pairRe.FindAllStringSubmatch(prompt, -1) {
		i, _ := strconv.Atoi(m[1])
		a, _ := strconv.ParseInt(m[2], 10, 64)
		b, _ := strconv.ParseInt(m[3], 10, 64)
		out[i] = [2]int64{a, b}
	}
	return out
}

// answerBy answers a check: each pair classed by its older decision's id.
func answerBy(classes map[int64][2]string) func(Request) (Result, error) {
	return func(r Request) (Result, error) {
		var verdicts []map[string]any
		for i, p := range sentPairs(r.Prompt) {
			c, ok := classes[p[1]]
			if !ok {
				c = [2]string{ConflictUnrelated, ""}
			}
			verdicts = append(verdicts, map[string]any{"pair": i, "class": c[0], "reason": c[1]})
		}
		b, _ := json.Marshal(map[string]any{"pairs": verdicts})
		return Result{JSON: b, TokensIn: 900, TokensOut: 60, CostUSD: 0.001, UsageReported: true}, nil
	}
}

// A new decision is compared with its project's current decisions on the
// same topic, never another project's or one on no shared topic. The same
// and an update supersede the older one, as a read's supersedes do; a
// contradiction with a reason is one open conflict; one without a reason
// and an unrelated pair are nothing. The check is a brain_runs row of its
// own, its tokens counted with the reads', and the cursor moves past it.
func TestTheConflictCheckClassesEachPair(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	db := w.e.st.DB()
	same := w.decision(t, "acme-api", "API errors carry a JSON body", true)
	upd := w.decision(t, "acme-api", "Rate limit errors return 503", true)
	con := w.decision(t, "acme-api", "All API errors return 400", true)
	unr := w.decision(t, "acme-api", "Log API errors to stderr", true)
	bare := w.decision(t, "acme-api", "Contradicts but says no why", true)
	offTopic := w.decision(t, "acme-api", "Deploy on Fridays", false)
	elsewhere := w.decision(t, "web", "All web errors return 500", true)
	w.startHere(t)
	fresh := w.decision(t, "acme-api", "Validation errors return 422", true)

	w.e.conflicts = answerBy(map[int64][2]string{
		same.ID: {ConflictSame, ""},
		upd.ID:  {ConflictUpdates, ""},
		con.ID:  {ConflictContradicts, "400 for every error vs 422 for validation errors"},
		unr.ID:  {ConflictUnrelated, ""},
		bare.ID: {ConflictContradicts, ""},
	})
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 {
		t.Fatalf("%d checks, want 1", len(w.e.checks))
	}
	sent := sentPairs(w.e.checks[0].Prompt)
	olds := map[int64]bool{}
	for _, p := range sent {
		if p[0] != fresh.ID {
			t.Errorf("the newer of a pair is %d, want %d", p[0], fresh.ID)
		}
		olds[p[1]] = true
	}
	for _, n := range []store.BrainNode{same, upd, con, unr, bare} {
		if !olds[n.ID] {
			t.Errorf("%q was not compared", n.Title)
		}
	}
	if olds[offTopic.ID] || olds[elsewhere.ID] || len(sent) != 5 {
		t.Errorf("compared with %v; never another project's or one on no shared topic", olds)
	}

	cur := func(n store.BrainNode) store.BrainNode {
		t.Helper()
		got, err := store.GetBrainNode(ctx, db, n.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if cur(same).SupersededBy != fresh.ID || cur(upd).SupersededBy != fresh.ID {
		t.Errorf("the same and an update are superseded: %d %d", cur(same).SupersededBy, cur(upd).SupersededBy)
	}
	if cur(con).SupersededBy != 0 || cur(unr).SupersededBy != 0 || cur(bare).SupersededBy != 0 {
		t.Error("a contradiction and an unrelated pair stay current")
	}
	open, err := store.ListBrainConflicts(ctx, db, store.BrainConflictOpen, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].A.ID != con.ID || open[0].B.ID != fresh.ID || !strings.Contains(open[0].Reason, "422") {
		t.Fatalf("open conflicts: %+v", open)
	}

	// The run: its own session id, the conflicts it found, its tokens in
	// the day's spend; the next wake has nothing to check.
	var nodes, tokens int
	var status string
	if err := db.QueryRow(`SELECT status, nodes, tokens_in + tokens_out FROM brain_runs WHERE session_id = ?`, store.BrainConflictsSession).
		Scan(&status, &nodes, &tokens); err != nil {
		t.Fatal(err)
	}
	if status != store.BrainRunOK || nodes != 1 || tokens != 960 {
		t.Errorf("the check's run: %s, %d conflicts, %d tokens", status, nodes, tokens)
	}
	if st := w.e.eng.Status(ctx); st.Spent < 960 {
		t.Errorf("the check's tokens are not in the day's spend: %d", st.Spent)
	}
	w.e.now = w.e.now.Add(time.Minute)
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 {
		t.Errorf("a decision checked once is not checked again: %d checks", len(w.e.checks))
	}

	// The graph read and the current decisions name the other memory.
	decs, err := store.BrainCurrentDecisions(ctx, db, "acme-api", 30, false)
	if err != nil {
		t.Fatal(err)
	}
	marked := 0
	for _, d := range decs {
		for _, c := range d.Conflicts {
			marked++
			if (d.ID == fresh.ID && c.With.ID != con.ID) || (d.ID == con.ID && c.With.ID != fresh.ID) || c.Reason == "" {
				t.Errorf("%q conflicts with %+v", d.Title, c)
			}
		}
	}
	if marked != 2 {
		t.Errorf("%d conflict notes on the current decisions, want one on each of the two", marked)
	}
}

// Nothing to compare — no current decision shares a topic — calls no one,
// and the cursor still moves past it.
func TestNothingToCompareCallsNoOne(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	w.decision(t, "acme-api", "Use cursors for pagination", true)
	w.startHere(t)
	alone := w.decision(t, "acme-api", "Ship on Tuesdays", false)
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 0 {
		t.Errorf("%d checks for a decision with nothing to compare", len(w.e.checks))
	}
	cur, err := store.BrainConflictCursor(ctx, w.e.st.DB())
	if err != nil || cur != alone.ID {
		t.Errorf("cursor %d, want %d: %v", cur, alone.ID, err)
	}
}

// A dismissed pair is never raised again: it is not sent again even when
// the check reads every decision afresh, and an answer that calls it a
// contradiction anyway leaves it dismissed. Keeping one memory of another
// conflict supersedes the other and closes it.
func TestADismissedPairIsNeverRaisedAgainAndKeepingOneResolves(t *testing.T) {
	ctx := context.Background()
	w := newConflictWorld(t)
	db := w.e.st.DB()
	a := w.decision(t, "acme-api", "All API errors return 400", true)
	w.startHere(t)
	b := w.decision(t, "acme-api", "Validation errors return 422", true)
	contradict := func(r Request) (Result, error) {
		var v []map[string]any
		for i := range sentPairs(r.Prompt) {
			v = append(v, map[string]any{"pair": i, "class": ConflictContradicts, "reason": "they disagree"})
		}
		raw, _ := json.Marshal(map[string]any{"pairs": v})
		return Result{JSON: raw, UsageReported: true}, nil
	}
	w.e.conflicts = contradict
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	open, err := store.ListBrainConflicts(ctx, db, "", 0)
	if err != nil || len(open) != 1 {
		t.Fatalf("open: %+v %v", open, err)
	}
	if _, err := store.DismissBrainConflict(ctx, db, open[0].ID, "different status codes for different errors", w.e.now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.CountOpenBrainConflicts(ctx, db); n != 0 {
		t.Errorf("%d open after the dismissal", n)
	}

	// Read every decision afresh: the dismissed pair is not sent.
	if _, err := db.Exec(`DELETE FROM brain_runs WHERE session_id = ?`, store.BrainConflictsSession); err != nil {
		t.Fatal(err)
	}
	if err := w.e.st.SetMeta(ctx, "brain_conflicts_from", "0"); err != nil {
		t.Fatal(err)
	}
	c := w.decision(t, "acme-api", "Auth errors return 401", true)
	w.e.checks = nil
	if _, err := w.e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.e.checks) != 1 {
		t.Fatalf("%d checks", len(w.e.checks))
	}
	for _, p := range sentPairs(w.e.checks[0].Prompt) {
		if (p[0] == a.ID && p[1] == b.ID) || (p[0] == b.ID && p[1] == a.ID) {
			t.Errorf("the dismissed pair was sent again:\n%s", w.e.checks[0].Prompt)
		}
	}
	if added, err := store.AddBrainConflict(ctx, db, a.ID, b.ID, "again", 0, 1); err != nil || added {
		t.Errorf("a dismissed pair was raised again: %v %v", added, err)
	}
	all, _ := store.ListBrainConflicts(ctx, db, "all", 0)
	var dismissed int
	for _, x := range all {
		if x.State == store.BrainConflictDismissed {
			dismissed++
		}
	}
	if dismissed != 1 {
		t.Errorf("%d dismissed, want 1: %+v", dismissed, all)
	}

	// Keep A: the other is superseded, the conflict resolved, no longer
	// named on either memory.
	open, _ = store.ListBrainConflicts(ctx, db, "", 0)
	if len(open) != 2 {
		t.Fatalf("open after the second check: %+v", open)
	}
	var withC store.BrainConflict
	for _, x := range open {
		if x.B.ID == c.ID && x.A.ID == a.ID {
			withC = x
		}
	}
	if withC.ID == 0 {
		t.Fatalf("no conflict between %d and %d in %+v", a.ID, c.ID, open)
	}
	got, err := store.ResolveBrainConflict(ctx, db, withC.ID, c.ID, w.e.now.UnixMilli())
	if err != nil || got.State != store.BrainConflictResolved || got.Kept != c.ID {
		t.Fatalf("resolve: %+v %v", got, err)
	}
	old, _ := store.GetBrainNode(ctx, db, a.ID)
	if old.SupersededBy != c.ID {
		t.Errorf("keeping one supersedes the other: %d", old.SupersededBy)
	}
	if _, err := store.ResolveBrainConflict(ctx, db, withC.ID, c.ID, 1); err == nil {
		t.Error("a resolved conflict was resolved again")
	}
	g, err := store.ReadBrainGraph(ctx, db, store.BrainFilter{Project: "acme-api"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range g.Nodes {
		for _, x := range n.Conflicts {
			if x.ID == withC.ID {
				t.Errorf("%q still names the resolved conflict", n.Title)
			}
		}
	}
	// The b–c conflict, if any, is still open: only a's are closed.
	left, _ := store.ListBrainConflicts(ctx, db, "", 0)
	for _, x := range left {
		if x.A.ID == a.ID || x.B.ID == a.ID {
			t.Errorf("a conflict of the superseded memory is still open: %+v", x)
		}
	}
}

func TestParseConflictsKeepsOnlyKnownPairsAndClasses(t *testing.T) {
	v, err := ParseConflicts([]byte(`{"pairs":[{"pair":1,"class":"Contradicts","reason":"x"},{"pair":1,"class":"same"},{"pair":2,"class":"maybe"},{"pair":9,"class":"same"},{"pair":3,"class":"unrelated"}]}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 2 || v[1].Class != ConflictContradicts || v[3].Class != ConflictUnrelated {
		t.Errorf("%+v", v)
	}
	if _, err := ParseConflicts([]byte(`nope`), 1); err == nil {
		t.Error("a malformed answer parsed")
	}
	p := ConflictPrompt([]ConflictPair{{Newer: store.BrainNode{ID: 2, Title: "B", Source: store.BrainSource{Project: "p"}}, Older: store.BrainNode{ID: 1, Title: "A"}}})
	if !strings.Contains(p, "Pair 1\nNewer: #2 B\nOlder: #1 A") {
		t.Errorf("prompt:\n%s", p)
	}
}
