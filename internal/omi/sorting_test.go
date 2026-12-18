package omi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// The noise rule (Memory.Noise), one reason a row. Omi's fields as its
// MemoryDB document carries them (backend/models/memories.py).
func TestNoiseRule(t *testing.T) {
	no := false
	yes := true
	for _, c := range []struct {
		name string
		m    Memory
		want string
	}{
		{"a fact about the user", Memory{Content: "Works in DevOps at two companies", Category: "system"}, ""},
		{"advice heard", Memory{Content: "A mentor said to talk to users every week", Category: "interesting"}, ""},
		{"a workflow", Memory{Content: "Reviews pull requests every morning before standup", Category: "workflow"}, ""},
		{"a legacy category", Memory{Content: "Enjoys long walks along the river on Sundays", Category: "hobbies"}, ""},
		{"accepted on review", Memory{Content: "Prefers tea over coffee in the evening", UserReview: &yes}, ""},
		{"locked", Memory{Content: "Prefers tea over coffee in the evening...", Locked: true}, store.OmiSkipLocked},
		{"deleted in Omi", Memory{Content: "Prefers tea over coffee in the evening", Deleted: true}, store.OmiSkipRemoved},
		{"dismissed", Memory{Content: "Prefers tea over coffee in the evening", Dismissed: true}, store.OmiSkipRemoved},
		{"rejected on review", Memory{Content: "Prefers tea over coffee in the evening", UserReview: &no}, store.OmiSkipRemoved},
		{"invalidated", Memory{Content: "Lives in Lisbon for the winter", InvalidAt: json.RawMessage(`"2026-12-01T10:00:00+00:00"`)}, store.OmiSkipOutdated},
		{"not invalidated", Memory{Content: "Lives in Lisbon for the winter", InvalidAt: json.RawMessage(`null`)}, ""},
		{"superseded", Memory{Content: "Lives in Lisbon for the winter", SupersededBy: "m2"}, store.OmiSkipOutdated},
		{"activity text", Memory{Content: "Focused on VS Code for 25 minutes"}, store.OmiSkipActivity},
		{"activity tag", Memory{Content: "Spent the afternoon in the terminal app", Tags: []string{"Screen"}}, store.OmiSkipActivity},
		{"activity source", Memory{Content: "Spent the afternoon in the terminal app", Source: "rewind"}, store.OmiSkipActivity},
		{"two words", Memory{Content: "Likes sushi"}, store.OmiSkipShort},
		{"few letters", Memory{Content: "ok so yes no"}, store.OmiSkipShort},
		{"punctuation", Memory{Content: "... ?? !! -- ..."}, store.OmiSkipShort},
		{"empty", Memory{Content: "   "}, store.OmiSkipShort},
		{"short but typed by the user", Memory{Content: "Likes sushi", Manual: true}, ""},
		{"short, manual category", Memory{Content: "Likes sushi", Category: "manual"}, ""},
		{"accented Latin", Memory{Content: "Préfère le café très serré le matin"}, ""},
		{"Greek", Memory{Content: "Του αρέσει ο καφές το πρωί"}, ""},
		{"Japanese, no spaces", Memory{Content: "毎朝コーヒーを飲みながら設計書を読むのが好き"}, ""},
		{"Japanese, too short", Memory{Content: "寿司が好き"}, store.OmiSkipShort},
	} {
		if got := c.m.Noise(); got != c.want {
			t.Errorf("%s: noise %q, want %q", c.name, got, c.want)
		}
	}
}

// What the owner saw (2026-12-16): Omi memories in 2nd Brain with no
// project and nothing saying they were Omi's, and much of it noise. A read
// files the useful ones under the project Omi, skips the noise and the
// same memory said twice, counts both, and a second read changes nothing.
func TestReadSortsOmiApartAndSkipsNoise(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 0)
	no := false
	r.fake.memories = []map[string]any{
		{"id": "a", "content": "Dmitry works in DevOps at two companies", "category": "system"},
		{"id": "b", "content": "dmitry works in DevOps, at two companies!", "category": "system"},
		{"id": "c", "content": "Likes sushi", "category": "system"},
		{"id": "d", "content": "Focused on Slack for 12 minutes", "category": "system"},
		{"id": "e", "content": "Is constantly looking for new startup ideas", "category": "system", "is_dismissed": true},
		{"id": "f", "content": "Wants to ship the Kw7 release before the holidays", "category": "system", "user_review": no},
		{"id": "g", "content": "Short note typed by hand", "category": "manual", "manually_added": true},
		{"id": "h", "content": "Locked memory cut to seventy...", "is_locked": true},
	}
	if err := r.svc.SetKey(ctx, r.fake.key, false); err != nil {
		t.Fatal(err)
	}
	res, err := r.svc.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 2 || res.Skipped != 6 {
		t.Fatalf("first read %+v", res)
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_nodes WHERE imported_from = 'omi' AND project = 'Omi'`); n != 2 {
		t.Fatalf("Omi memories in the project Omi: %d", n)
	}
	st := r.svc.Status(ctx)
	want := map[string]int{store.OmiSkipDuplicate: 1, store.OmiSkipShort: 1, store.OmiSkipActivity: 1, store.OmiSkipRemoved: 2, store.OmiSkipLocked: 1}
	if st.Memories != 2 || st.Read != 8 || st.Skipped != 6 || st.Project != "Omi" || len(st.SkippedBy) != len(want) {
		t.Fatalf("status %+v", st)
	}
	for k, v := range want {
		if st.SkippedBy[k] != v {
			t.Fatalf("skipped by %s: %d, want %d (%v)", k, st.SkippedBy[k], v, st.SkippedBy)
		}
	}

	// Again: idempotent, the same counts, nothing written.
	r.svc.mu.Lock()
	cur, _ := r.svc.loadState()
	cur.FullRead = false // walk every page again
	_ = r.svc.saveState(cur)
	r.svc.mu.Unlock()
	res, err = r.svc.Read(ctx)
	if err != nil || res.Added != 0 || res.Updated != 0 || res.Removed != 0 || res.Skipped != 6 || res.Unchanged != 2 {
		t.Fatalf("second read %+v %v", res, err)
	}
	if st2 := r.svc.Status(ctx); st2.Read != 8 || st2.Skipped != 6 || st2.Memories != 2 {
		t.Fatalf("status after the second read %+v", st2)
	}

	// The user dismisses a kept one in Omi: it leaves 2nd Brain. One they
	// pinned in Caprock stays whatever Omi says. A skipped one edited into
	// something worth keeping comes in.
	var pinned int64
	if err := r.st.DB().QueryRow(`SELECT node_id FROM brain_omi WHERE omi_id = 'g'`).Scan(&pinned); err != nil {
		t.Fatal(err)
	}
	pin := true
	if _, err := store.UpdateBrainNode(ctx, r.st.DB(), pinned, store.BrainPatch{Pinned: &pin}, 2); err != nil {
		t.Fatal(err)
	}
	r.fake.mu.Lock()
	r.fake.memories[0]["is_dismissed"] = true
	r.fake.memories[6]["is_dismissed"] = true
	r.fake.memories[2]["content"] = "Likes sushi from the place near the office on Fridays"
	r.fake.mu.Unlock()
	res, err = r.svc.Read(ctx)
	if err != nil || res.Removed != 1 || res.Added != 2 {
		// a removed; c added; b, a's duplicate, now kept since a is gone.
		t.Fatalf("third read %+v %v", res, err)
	}
	for id, kept := range map[string]bool{"a": false, "b": true, "c": true, "g": true} {
		n := r.count(t, `SELECT COUNT(*) FROM brain_omi WHERE node_id IS NOT NULL AND omi_id = '`+id+`'`)
		if (n == 1) != kept {
			t.Fatalf("%s kept=%v", id, n == 1)
		}
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_changes WHERE deleted = 1`); n != 0 {
		t.Fatalf("a removal would reach other computers: %d", n)
	}
}

// A connection whose full read was filed under an older filter (or none:
// before 2026-12-16) reads every page again, so the noise already in 2nd
// Brain is sorted out too.
func TestNewerFilterRereadsEverything(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 150)
	if err := r.svc.SetKey(ctx, r.fake.key, false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Read(ctx); err != nil {
		t.Fatal(err)
	}
	r.svc.mu.Lock()
	cur, _ := r.svc.loadState()
	if !cur.FullRead || cur.Filter != FilterVersion {
		r.svc.mu.Unlock()
		t.Fatalf("state %+v", cur)
	}
	cur.Filter = 0
	_ = r.svc.saveState(cur)
	r.svc.mu.Unlock()
	// The oldest memory, on the last page, is noise by today's rule.
	r.fake.mu.Lock()
	r.fake.memories[149]["content"] = "Focused on Finder"
	r.fake.mu.Unlock()
	calls := r.fake.calls
	res, err := r.svc.Read(ctx)
	if err != nil || res.Pages != 2 || res.Removed != 1 || r.fake.calls != calls+2 {
		t.Fatalf("re-read %+v %v", res, err)
	}
}
