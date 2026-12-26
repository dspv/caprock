package projects

import (
	"testing"
	"time"
)

// An edit asks git after the debounce where git is quick, and leaves it alone
// for a while where it is slow.
func TestASlowGitStatusRestsBetweenEdits(t *testing.T) {
	for took, want := range map[time.Duration]time.Duration{
		20 * time.Millisecond: 400 * time.Millisecond,
		time.Second:           20 * time.Second,
		5 * time.Second:       gitWaitMax,
	} {
		if got := restAfter(took); got != want {
			t.Errorf("after %v: %v, want %v", took, got, want)
		}
	}
}
