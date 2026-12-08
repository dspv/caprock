package dbsig

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The gate opens for the first pass, closes once a pass read the database,
// and opens again when the database or its -wal changes; a gate with no
// path never closes.
func TestGate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(path, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := &Gate{Path: path}
	sig, changed := g.Changed()
	if !changed {
		t.Fatal("the first pass was skipped")
	}
	if _, changed := g.Changed(); !changed {
		t.Fatal("a pass that never finished closed the gate")
	}
	g.Read(sig)
	if _, changed := g.Changed(); changed {
		t.Fatal("an unchanged database opened the gate")
	}

	// A commit lands in the -wal; the main file is untouched.
	if err := os.WriteFile(path+"-wal", []byte("w"), 0o600); err != nil {
		t.Fatal(err)
	}
	sig, changed = g.Changed()
	if !changed {
		t.Fatal("a new -wal did not open the gate")
	}
	g.Read(sig)
	// Same size, a later modification time: a checkpoint rewriting a page.
	later := time.Now().Add(time.Hour)
	if err := os.WriteFile(path, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if _, changed := g.Changed(); !changed {
		t.Fatal("a rewritten database did not open the gate")
	}

	var open Gate
	open.Read("x")
	if _, changed := open.Changed(); !changed {
		t.Fatal("a gate with no path closed")
	}
}
