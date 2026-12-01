package mcp

import (
	"context"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// While a conflict is open, search_memories and current_decisions say so
// on each memory in it, with the other memory, and add a note telling the
// agent to ask the user; once it is resolved, both stop.
func TestMemoryResultsCarryAnOpenConflictUntilItIsResolved(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	db := f.st.DB()
	s, _ := f.call(t, "search_memories", map[string]any{"query": "sso"})
	early := int64(s["memories"].([]any)[0].(map[string]any)["id"].(float64))
	late, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: store.BrainDecision, Title: "Refresh SSO tokens only on a 401",
		Summary: "Never refresh ahead of expiry.", Source: store.BrainSource{Project: f.project}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddBrainConflict(ctx, db, early, late.ID, "refresh early vs only on a 401", 0, 2); err != nil {
		t.Fatal(err)
	}

	conflictOf := func(out map[string]any, list string, id int64) map[string]any {
		t.Helper()
		for _, x := range out[list].([]any) {
			m := x.(map[string]any)
			if int64(m["id"].(float64)) != id {
				continue
			}
			cs, _ := m["conflicts"].([]any)
			if len(cs) == 0 {
				return nil
			}
			return cs[0].(map[string]any)
		}
		t.Fatalf("memory %d not in %s: %v", id, list, out[list])
		return nil
	}
	check := func(open bool) {
		t.Helper()
		out, errText := f.call(t, "search_memories", map[string]any{"query": "sso"})
		if errText != "" {
			t.Fatal(errText)
		}
		c := conflictOf(out, "memories", early)
		_, noted := out["conflict_note"]
		if open {
			with, _ := c["with"].(map[string]any)
			if c == nil || c["reason"] != "refresh early vs only on a 401" || with["title"] != "Refresh SSO tokens only on a 401" || !noted {
				t.Errorf("search_memories while open: %v, note %v", c, out["conflict_note"])
			}
		} else if c != nil || noted {
			t.Errorf("search_memories after the resolve still notes it: %v %v", c, out["conflict_note"])
		}
		out, errText = f.call(t, "current_decisions", map[string]any{"project": f.project})
		if errText != "" {
			t.Fatal(errText)
		}
		_, noted = out["conflict_note"]
		if open {
			if conflictOf(out, "decisions", late.ID) == nil || conflictOf(out, "decisions", early) == nil || !noted {
				t.Errorf("current_decisions while open: %v", out)
			}
		} else if noted || conflictOf(out, "decisions", late.ID) != nil {
			t.Errorf("current_decisions after the resolve: %v", out)
		}
	}
	check(true)

	open, err := store.ListBrainConflicts(ctx, db, store.BrainConflictOpen, 0)
	if err != nil || len(open) != 1 {
		t.Fatalf("open: %+v %v", open, err)
	}
	if _, err := store.ResolveBrainConflict(ctx, db, open[0].ID, late.ID, 3); err != nil {
		t.Fatal(err)
	}
	check(false)
}
