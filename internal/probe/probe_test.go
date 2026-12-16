package probe

import (
	"slices"
	"testing"
)

func TestMarkSetsTheMarkOnce(t *testing.T) {
	got := Mark([]string{"PATH=/bin", Env + "=0", "HOME=/h"})
	want := []string{"PATH=/bin", "HOME=/h", Env + "=1"}
	if !slices.Equal(got, want) {
		t.Errorf("Mark = %q; want %q", got, want)
	}
}

func TestMarkOfNilKeepsThisProcessEnvironment(t *testing.T) {
	t.Setenv("CAPROCK_PROBE_TEST_KEEP", "yes")
	got := Mark(nil)
	if !slices.Contains(got, "CAPROCK_PROBE_TEST_KEEP=yes") {
		t.Error("Mark(nil) dropped this process's environment; exec.Cmd would have inherited it")
	}
	if !slices.Contains(got, Env+"=1") {
		t.Errorf("Mark(nil) = %q; want the mark in it", got)
	}
}

func TestUnmarkDropsEverySpelling(t *testing.T) {
	got := Unmark([]string{Env + "=1", "caprock_probe=1", "A=b"})
	if !slices.Equal(got, []string{"A=b"}) {
		t.Errorf("Unmark = %q; want only A=b", got)
	}
}

func TestMarked(t *testing.T) {
	t.Setenv(Env, "")
	if Marked() {
		t.Error("Marked with an empty value")
	}
	t.Setenv(Env, "1")
	if !Marked() {
		t.Error("not Marked with the mark set")
	}
}
