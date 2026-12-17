package peers_test

import (
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/peers"
)

// One name for a computer (2026-12-17): the owner renamed a new Mac from his
// laptop, and the phone he paired with it afterwards showed its host name,
// because the rename was a label on the laptop only. The name the computer
// keeps for itself is the one source of truth: a label renamed here is
// handed to it, and a name it took since (renamed there, or from another
// computer) becomes the label here.
func TestAComputersOwnNameIsTheOneEveryoneSays(t *testing.T) {
	tg := newTarget(t)
	tg.computer = "Mac mini"
	tg.takesName = true
	dir := t.TempDir()
	m := open(t, dir)
	st, err := m.Pair(ctx5(t), tg.link("444444"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Name != "Mac mini" || len(tg.named) != 0 {
		t.Fatalf("paired: %+v, named %v", st, tg.named)
	}

	// Renamed there (or by another computer linked with it): the label follows.
	tg.mu.Lock()
	tg.computer = "Studio"
	tg.mu.Unlock()
	if st, _ = m.Check(ctx5(t), st.ID); st.Name != "Studio" {
		t.Fatalf("renamed there, listed as %q", st.Name)
	}

	// Renamed here: the next check hands the name over, and keeps it.
	if err := m.Rename(st.ID, "MBP-M5"); err != nil {
		t.Fatal(err)
	}
	if st, _ = m.Check(ctx5(t), st.ID); st.Name != "MBP-M5" {
		t.Fatalf("renamed here, listed as %q", st.Name)
	}
	tg.mu.Lock()
	named, computer := strings.Join(tg.named, ","), tg.computer
	tg.mu.Unlock()
	if named != "MBP-M5" || computer != "MBP-M5" {
		t.Fatalf("handed over %q, it is called %q", named, computer)
	}
	// Nothing more to hand over once both say it.
	if _, err := m.Check(ctx5(t), st.ID); err != nil {
		t.Fatal(err)
	}
	tg.mu.Lock()
	n := len(tg.named)
	tg.mu.Unlock()
	if n != 1 {
		t.Fatalf("handed over again: %v", tg.named)
	}
	if saved, _ := peers.Read(dir); saved[0].Name != "MBP-M5" || saved[0].FarName != "MBP-M5" {
		t.Fatalf("kept %+v", saved[0])
	}
}

// A Caprock from before says no name of its own, and one that cannot take a
// name keeps its own: the label here stands either way.
func TestALabelStandsWhereTheComputerKeepsNoName(t *testing.T) {
	tg := newTarget(t)
	m := open(t, t.TempDir())
	st, err := m.Pair(ctx5(t), tg.link("555555"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Rename(st.ID, "Den"); err != nil {
		t.Fatal(err)
	}
	if st, _ = m.Check(ctx5(t), st.ID); st.Name != "Den" {
		t.Fatalf("an older Caprock: %q", st.Name)
	}

	tg.mu.Lock()
	tg.computer = "mini-host"
	tg.mu.Unlock()
	if st, _ = m.Check(ctx5(t), st.ID); st.Name != "Den" {
		t.Fatalf("one that cannot take a name: %q", st.Name)
	}
}
