package hermes

import "testing"

// A pass with state.db and its -wal as the last complete pass read them asks
// the database nothing; a write to it opens the next pass. The reader's
// handle is closed in between, so a pass that asked would fail.
func TestAPassOverAnUnchangedDatabaseAsksNothing(t *testing.T) {
	h := newHarness(t)
	h.in.Gate.Path = h.path
	h.session(t, map[string]any{"id": "s1"})
	h.once(t)
	if n := h.in.Stats().Sessions; n != 1 {
		t.Fatalf("%d sessions read, want 1", n)
	}

	if err := h.in.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.in.Once(h.ctx); err != nil {
		t.Fatalf("a pass over an unchanged database asked it: %v", err)
	}

	h.session(t, map[string]any{"id": "s2"})
	if err := h.in.Once(h.ctx); err == nil {
		t.Fatal("a pass after Hermes wrote did not read the database")
	}
	// A pass that failed left the gate open.
	if err := h.in.Once(h.ctx); err == nil {
		t.Fatal("the pass after a failed one was skipped")
	}
}
