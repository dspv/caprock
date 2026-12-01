package store

import (
	"context"
	"testing"
	"time"
)

// An id is never handed out twice, even once the table has emptied: a page
// remembers the ids it saw recorded and would hide a new message reusing one
// (migration 0106, AUTOINCREMENT).
func TestTypedIDsAreNeverReused(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	db := st.DB()
	now := time.Now()
	a, err := AddTyped(ctx, db, "s1", "first", now)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := DeleteTyped(ctx, db, "s1", []int64{a.ID}); err != nil || n != 1 {
		t.Fatalf("delete: %d %v", n, err)
	}
	b, err := AddTyped(ctx, db, "s1", "second", now)
	if err != nil {
		t.Fatal(err)
	}
	if b.ID <= a.ID {
		t.Fatalf("id %d after %d was deleted", b.ID, a.ID)
	}
	if n, err := MarkTypedUnrecorded(ctx, db, "s1", []int64{b.ID}, now); err != nil || n != 1 {
		t.Fatalf("mark: %d %v", n, err)
	}
	list, err := ListTyped(ctx, db, "s1")
	if err != nil || len(list) != 1 || list[0].UnrecordedAt.IsZero() || list[0].Text != "second" {
		t.Fatalf("list %+v %v", list, err)
	}
	if n, err := PruneTyped(ctx, db, now.Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
}
