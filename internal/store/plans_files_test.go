package store

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hexSum(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }

// The golden plans live one file a statement, so two pull requests that each
// add a statement add two different files and merge without a conflict, and
// the check still fails on a plan that loses its index.
func TestPlanFilesOneAStatement(t *testing.T) {
	const (
		a = "SELECT id FROM events WHERE sid = ?"
		b = "SELECT title FROM sessions WHERE session_id = ?"
	)
	// Two parallel additions land on two paths.
	if planFile(a) == planFile(b) {
		t.Fatalf("two statements share %s", planFile(a))
	}
	if got := planFile(a); !strings.HasPrefix(got, "select-events-") || filepath.Ext(got) != ".txt" {
		t.Errorf("planFile(%q) = %q, want select-events-<hash>.txt", a, got)
	}
	// The name is pinned: it is the path committed in testdata.
	if got := planFile(a); got != "select-events-"+hexSum(a)[:12]+".txt" {
		t.Errorf("planFile(%q) = %q", a, got)
	}

	file := func(callers, query, plan string) string { return callersPrefix + callers + "\n" + query + "\n" + plan }
	searched := file("store.x", a, "    SEARCH events USING INDEX idx_events_session_id (sid=?)\n")
	have := map[string]string{planFile(a): searched}

	cases := []struct {
		name string
		got  map[string]string
		want string // a substring of the one failure; "" for none
	}{
		{"same", map[string]string{planFile(a): searched}, ""},
		{"a new caller moves no plan", map[string]string{planFile(a): file("store.x, store.y", a, "    SEARCH events USING INDEX idx_events_session_id (sid=?)\n")}, ""},
		{"lost index", map[string]string{planFile(a): file("store.x", a, "    SCAN events\n")}, "the plan changed"},
		{"no golden file", map[string]string{planFile(a): searched, planFile(b): file("store.z", b, "    SCAN sessions\n")}, "is missing for a statement the tests run; run `make plans`"},
		{"stale golden file", map[string]string{}, "matches no statement the tests run; run `make plans` to delete it"},
	}
	for _, c := range cases {
		d := planDiff(have, c.got)
		switch {
		case c.want == "" && len(d) != 0:
			t.Errorf("%s: want no failure, got %q", c.name, d)
		case c.want != "" && (len(d) != 1 || !strings.Contains(d[0], c.want)):
			t.Errorf("%s: want one failure with %q, got %q", c.name, c.want, d)
		}
	}

	// `make plans` writes the new file, rewrites the changed one and deletes
	// the stale one.
	dir := t.TempDir()
	stale := file("store.old", "SELECT 1 FROM gone", "")
	if err := writePlanFiles(dir, map[string]string{"stale.txt": stale, planFile(a): searched}, nil); err != nil {
		t.Fatal(err)
	}
	disk, err := readPlanFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	next := map[string]string{planFile(a): file("store.x", a, "    SCAN events\n"), planFile(b): file("store.z", b, "")}
	if err := writePlanFiles(dir, next, disk); err != nil {
		t.Fatal(err)
	}
	disk, err = readPlanFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d := planDiff(disk, next); len(d) != 0 || len(disk) != 2 {
		t.Errorf("after writing: %d files, diff %q", len(disk), d)
	}
	if _, err := os.Stat(filepath.Join(dir, "stale.txt")); !os.IsNotExist(err) {
		t.Errorf("stale file kept: %v", err)
	}
}
