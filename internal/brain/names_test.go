package brain

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// night is 03:00 local on t0's day: inside the quiet hours.
var night = time.Date(2026, 10, 14, 3, 0, 0, 0, time.Local)

// namesEnv is an env at night with n memories kept before entity
// extraction, every third naming the product Zenboard; it returns their ids.
func namesEnv(t *testing.T, n int, run func(r Request) (Result, error)) (*env, []int64) {
	t.Helper()
	e := newEnv(t, run)
	e.now = night
	var ids []int64
	for i := range n {
		title := fmt.Sprintf("Note %d about the cache", i)
		if i%3 == 0 {
			title = fmt.Sprintf("Note %d: Zenboard ships the beta", i)
		}
		node, _, err := store.InsertBrainNode(context.Background(), e.st.DB(), store.BrainNode{Kind: store.BrainFinding, Title: title,
			Summary: "Kept before names.", Keywords: store.BrainKeywords{"cache", "beta"}, Source: store.BrainSource{Project: "caprock"}}, e.now.Add(-48*time.Hour).UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, node.ID)
	}
	if _, err := e.st.DB().Exec(`UPDATE meta SET v = ? WHERE k = 'brain_names_upto'`, fmt.Sprint(ids[len(ids)-1])); err != nil {
		t.Fatal(err)
	}
	return e, ids
}

// nameAll answers a names batch: Zenboard, with a Japanese alias, for the
// notes that name it, plus git, which the stop-list drops.
func nameAll(r Request) (Result, error) {
	var zen []int64
	for _, line := range strings.Split(r.Prompt, "\n") {
		if strings.Contains(line, "Zenboard") {
			if ids := sentIDs(line); len(ids) == 1 {
				zen = append(zen, ids[0])
			}
		}
	}
	ents := []NamedEntity{{Name: "git", Type: "product", Notes: zen}}
	if len(zen) > 0 {
		ents = append(ents, NamedEntity{Name: "Zenboard", Type: "product", Aliases: []string{"ゼンボード"}, What: "The onboarding product.", Notes: zen[:1]})
	}
	b, _ := json.Marshal(map[string]any{"entities": ents})
	return Result{JSON: b, TokensIn: 5000, TokensOut: 300}, nil
}

func entityNamed(t *testing.T, e *env, name string) store.BrainNode {
	t.Helper()
	var id int64
	if err := e.st.DB().QueryRow(`SELECT id FROM brain_nodes WHERE title = ? AND entity_type != ''`, name).Scan(&id); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	n, err := store.GetBrainNode(context.Background(), e.st.DB(), id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func mentions(t *testing.T, e *env, entity int64) []int64 {
	t.Helper()
	rows, err := e.st.DB().Query(`SELECT src FROM brain_edges WHERE dst = ? AND kind = 'mentions' ORDER BY src`, entity)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

func TestNamesBackfillReadsOlderMemoriesAtNight(t *testing.T) {
	e, ids := namesEnv(t, 50, nameAll)
	ctx := context.Background()
	st := e.eng.Status(ctx)
	if st.Names == nil || st.Names.Done != 0 || st.Names.Total != 50 || st.Names.Waiting != "" || !st.NamesOn {
		t.Fatalf("before: %+v on %v", st.Names, st.NamesOn)
	}
	n, err := e.eng.Wake(ctx)
	if err != nil || n != 2 {
		t.Fatalf("wake: %d, %v", n, err)
	}
	for i, want := range []int{40, 10} {
		if r := e.reqs[i]; len(sentIDs(r.Prompt)) != want || r.System != NamesSystem || r.Schema != NamesSchema {
			t.Errorf("call %d sent %d", i, len(sentIDs(r.Prompt)))
		}
	}
	zen := entityNamed(t, e, "Zenboard")
	if zen.EntityType != store.EntityProduct || !slices.Contains([]string(zen.Keywords), "ゼンボード") {
		t.Fatalf("entity %+v", zen)
	}
	// Every note that names it, by the answer or by its title.
	var want []int64
	for i, id := range ids {
		if i%3 == 0 {
			want = append(want, id)
		}
	}
	if got := mentions(t, e, zen.ID); !slices.Equal(got, want) {
		t.Fatalf("mentions %v, want %v", got, want)
	}
	if c := e.st.DB().QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE title = 'git'`); c != nil {
		var k int
		if _ = c.Scan(&k); k != 0 {
			t.Error("git is on the stop-list")
		}
	}
	// One entity, not one per batch: the second batch merged into it.
	var k int
	_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE title = 'Zenboard'`).Scan(&k)
	st = e.eng.Status(ctx)
	if k != 1 || st.Names != nil || st.Spent != 2*5300 {
		t.Fatalf("zenboards %d, names %+v, spent %d", k, st.Names, st.Spent)
	}
	for _, r := range st.Recent {
		if r.SessionID == store.BrainNamesSession {
			t.Error("a names batch is not listed among the reads")
		}
	}
	// Done: nothing more is sent.
	e.now = e.now.Add(time.Hour)
	if n, _ := e.eng.Wake(ctx); n != 0 {
		t.Errorf("a finished backfill called %d times", n)
	}
}

// It resumes from its cursor after a restart, and merges a name into the
// entity a live read already kept.
func TestNamesBackfillResumesAndMergesByAlias(t *testing.T) {
	e, ids := namesEnv(t, 200, nameAll)
	ctx := context.Background()
	ix, err := store.LoadBrainEntityIndex(ctx, e.st.DB())
	if err != nil {
		t.Fatal(err)
	}
	had, _, err := ix.Keep(ctx, e.st.DB(), store.BrainNamedEntity{Name: "ゼンボード", Type: store.EntityProduct}, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := e.eng.Wake(ctx); err != nil || n != Batch {
		t.Fatalf("wake %d, %v", n, err)
	}
	if st := e.eng.Status(ctx); st.Names == nil || st.Names.Done != 160 || st.Names.Total != 200 {
		t.Fatalf("progress %+v", st.Names)
	}
	// A new engine over the same database: the cursor is in it.
	e2 := &Engine{Store: e.st, Now: func() time.Time { return night }, Config: e.eng.Config, Runner: RunnerFunc(func(_ context.Context, r Request) (Result, error) {
		e.reqs = append(e.reqs, r)
		return nameAll(r)
	})}
	if n, err := e2.Wake(ctx); err != nil || n != 1 {
		t.Fatalf("second wake %d, %v", n, err)
	}
	if got := sentIDs(e.reqs[len(e.reqs)-1].Prompt)[0]; got != ids[160] {
		t.Errorf("resumed at %d, want %d", got, ids[160])
	}
	var k int
	_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE entity_type != ''`).Scan(&k)
	if k != 1 || len(mentions(t, e, had)) != 67 {
		t.Fatalf("entities %d, mentions %d", k, len(mentions(t, e, had)))
	}
}

func TestNamesBackfillWaitsForNightIdleAndRoom(t *testing.T) {
	e, _ := namesEnv(t, 5, nameAll)
	ctx := context.Background()
	check := func(want string) {
		t.Helper()
		calls := e.calls
		st := e.eng.Status(ctx)
		if st.Names == nil || st.Names.Waiting != want {
			t.Fatalf("waiting %+v, want %q", st.Names, want)
		}
		if _, err := e.eng.Wake(ctx); err != nil || e.calls != calls {
			t.Fatalf("a waiting backfill called (%d → %d), %v", calls, e.calls, err)
		}
	}
	e.now = time.Date(2026, 10, 14, 12, 0, 0, 0, time.Local)
	check(NamesWaitNight)
	e.now = time.Date(2026, 10, 14, 6, 0, 0, 0, time.Local)
	check(NamesWaitNight)
	e.now = night
	// A session at work, quiet for less than IdleAfter.
	if err := store.UpsertSession(ctx, e.st.DB(), "busy", store.SessionPatch{Project: "caprock", StartedAt: night.Add(-time.Hour).UnixMilli(),
		LastEventAt: night.Add(-2 * time.Minute).UnixMilli(), FromHook: true}); err != nil {
		t.Fatal(err)
	}
	check(NamesWaitBusy)
	e.now = night.Add(15 * time.Minute)
	// Yesterday's reads of sessions spent most of the limit: tonight leaves
	// that much free for tomorrow's.
	if _, err := store.InsertBrainRun(ctx, e.st.DB(), store.BrainRun{SessionID: "busy", Status: store.BrainRunOK, TokensIn: DefaultDailyTokens - 5_000,
		StartedAt: e.now.Add(-30 * time.Hour).UnixMilli(), FinishedAt: e.now.Add(-30 * time.Hour).UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	check(NamesWaitLimit)
	e.cfg.DailyTokens = 2 * DefaultDailyTokens
	off := false
	e.cfg.Names = &off
	check(NamesWaitOff)
	e.cfg.Names = nil
	if n, err := e.eng.Wake(ctx); err != nil || n != 1 {
		t.Fatalf("with room, at night, idle: %d, %v", n, err)
	}
}

func TestParseNamesKeepsOnlySentIDs(t *testing.T) {
	sent := []store.BrainNode{{ID: 4}, {ID: 5}}
	got, err := ParseNames(json.RawMessage(`{"entities":[{"name":"Mikita","type":"person","notes":[4,99,4,5]}]}`), sent)
	if err != nil || len(got) != 1 || !slices.Equal(got[0].Notes, []int64{4, 5}) {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ParseNames(json.RawMessage(`[]`), sent); err == nil {
		t.Error("a wrong shape is an error")
	}
}
