package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This computer's own name is the one every place says (pairing link,
// Welcome, hellos), kept across a restart; empty goes back to the host name.
func TestThisComputersOwnNameIsKeptAndSaid(t *testing.T) {
	t.Cleanup(func() { ownName.Store(nil) })
	ownName.Store(nil)
	host := machineName()
	dir := t.TempDir()

	n, err := saveComputerName(dir, "  MBP-M5\x07 ")
	if err != nil || n != "MBP-M5" || machineName() != "MBP-M5" {
		t.Fatalf("saved %q (%v), says %q", n, err, machineName())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, computerNameFile)); strings.TrimSpace(string(b)) != "MBP-M5" {
		t.Fatalf("kept %q", b)
	}

	// A restart reads it back.
	ownName.Store(nil)
	loadComputerName(dir)
	if machineName() != "MBP-M5" {
		t.Fatalf("after a restart: %q", machineName())
	}

	// Clipped to what a label holds.
	long := strings.Repeat("é", computerNameMax+5)
	if n, _ := saveComputerName(dir, long); len([]rune(n)) != computerNameMax {
		t.Fatalf("not clipped: %d runes", len([]rune(n)))
	}

	// Empty: the host name again, and no file.
	if n, err := saveComputerName(dir, "   "); err != nil || n != host || machineName() != host {
		t.Fatalf("cleared to %q (%v), says %q, host %q", n, err, machineName(), host)
	}
	if _, err := os.Stat(filepath.Join(dir, computerNameFile)); !os.IsNotExist(err) {
		t.Fatalf("file left: %v", err)
	}
}
