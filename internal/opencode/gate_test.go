package opencode

import (
	"context"
	"testing"
)

// A poll with opencode.db and its -wal as the last complete poll read them
// asks the database nothing; a write to it opens the next poll. The reader's
// handle is closed in between, so a poll that asked would fail.
func TestAPollOverAnUnchangedDatabaseAsksNothing(t *testing.T) {
	h := newHarness(t)
	h.in.Gate.Path = h.f.path
	h.f.session(sessionOpts{ID: "s1", Directory: "/d", Title: "t", Model: "claude-opus-5"})
	h.poll()
	if n := h.in.Stats().Sessions; n != 1 {
		t.Fatalf("%d sessions read, want 1", n)
	}

	ctx := context.Background()
	if err := h.in.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.in.once(ctx); err != nil {
		t.Fatalf("a poll over an unchanged database asked it: %v", err)
	}

	h.f.session(sessionOpts{ID: "s2", Directory: "/d", Title: "u", Model: "claude-opus-5"})
	if err := h.in.once(ctx); err == nil {
		t.Fatal("a poll after OpenCode wrote did not read the database")
	}
	if err := h.in.once(ctx); err == nil {
		t.Fatal("the poll after a failed one was skipped")
	}
}
