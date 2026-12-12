package brain

import (
	"context"
	"testing"
	"time"
)

// The status's counted figures are kept while 2nd Brain's own tables stand
// still: new events in a session already read do not count everything
// again on the next ask, only once statusCountsMaxAge has passed, and a read
// recorded counts again at once.
func TestTheStatusCountsAreKeptUntilTheBrainMoves(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, twoMemories)
	e.eng.ClaudeFound = func() bool { return true }
	e.session(t, "a", "p", 20*time.Minute, [2]string{"q", long})
	if st := e.eng.Status(ctx); st.Pending != 1 {
		t.Fatalf("pending %d before the read", st.Pending)
	}
	if n, err := e.eng.Wake(ctx); err != nil || n != 1 {
		t.Fatalf("read %d (%v)", n, err)
	}
	// The read moved the brain's tables: counted again at once.
	if st := e.eng.Status(ctx); st.Pending != 0 || st.Build == nil || st.Build.Read != 1 {
		t.Fatalf("after the read: pending %d, build %+v", st.Pending, st.Build)
	}

	// New turns in the session read: nothing of 2nd Brain moved, so the
	// kept count stands until it is statusCountsMaxAge old.
	e.session(t, "a", "p", 20*time.Minute, [2]string{"q again", long})
	if st := e.eng.Status(ctx); st.Pending != 0 {
		t.Fatalf("counted again on new events alone: pending %d", st.Pending)
	}
	e.now = e.now.Add(statusCountsMaxAge)
	if st := e.eng.Status(ctx); st.Pending != 1 {
		t.Fatalf("past the age: pending %d, want the session with new turns", st.Pending)
	}

	// What is not counted is always current: the switch, the running read.
	off := false
	e.cfg.Auto = &off
	if st := e.eng.Status(ctx); st.On || st.Pending != 0 || st.Stage != StageOff {
		t.Fatalf("off: on %v, pending %d, stage %q", st.On, st.Pending, st.Stage)
	}
}
