package daemon

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// drainSteps runs background steps until none is left to do, as the job
// would over many pauses.
func drainSteps(t *testing.T, d *Daemon) {
	t.Helper()
	var ms maintainState
	drainWith(t, d, &ms)
}

// drainWith is drainSteps keeping the job's memory in ms.
func drainWith(t *testing.T, d *Daemon, ms *maintainState) {
	t.Helper()
	ctx := context.Background()
	for i := 0; ; i++ {
		if i > 100000 {
			t.Fatal("the background job never ran out of work")
		}
		did, yielded := d.maintainStep(ctx, ms)
		if yielded {
			t.Fatal("a step yielded with nothing writing")
		}
		if !did {
			break
		}
	}
	d.maintainSay(ms)
}

// progress is where the job's two passes have got to, and how many rows are
// compressed: a step that did its work moves at least one of them.
func progress(t *testing.T, d *Daemon) string {
	t.Helper()
	ctx := context.Background()
	compact, err := d.store.GetMeta(ctx, store.MetaPayloadCompactCursor)
	if err != nil {
		t.Fatal(err)
	}
	zstd, err := d.store.PayloadZstdCursor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("compact %s, zstd %d, blobs %d", compact, zstd, blobs(t, d))
}

// The owner's case: agents never let the daemon be idle for 30 minutes, but
// writes pause for a moment now and then. Over a busy spell of turns — events
// arriving, a pause, sometimes a write landing in the middle of a step — the
// job compresses everything, and the 30-minute rule never once holds:
//
//   - while events arrive, no step runs and the job waits for the pause, not
//     for maintainRecheck;
//   - a write during a step makes it yield with nothing written;
//   - every pause a step gets through moves the work forward, so the whole
//     pass takes a bounded number of pauses, however slow the disk.
//
// Time is the daemon's clock of writes, set by the test: no sleeps and no
// deadline, so a slow runner changes nothing (it used to count rows
// compressed in 30 s of wall clock, and a loaded Windows runner got through
// 7 steps of the duty cycle in that time).
func TestStepsRunWhileAgentsWork(t *testing.T) {
	withFreeSpace(t, 1<<50)
	const rows = 2000
	d := zstdDaemon(t, true, rows)
	ctx := context.Background()
	var ms maintainState
	// Compaction and compression each go zstdWindow ids a step; the bound
	// leaves room for the step that finds a pass done.
	maxPauses := 2 * (rows/zstdWindow + 2)
	pauses := 0
	for turn := 0; blobs(t, d) < rows; turn++ {
		// A turn's hooks and transcript lines: busy.
		d.activity.Store(time.Now().UnixMilli())
		before, steps, yielded := progress(t, d), ms.steps, ms.yielded
		rest := d.maintainOnce(ctx, &ms)
		if ms.steps != steps || ms.yielded != yielded || progress(t, d) != before {
			t.Fatalf("turn %d: a step ran while events were arriving", turn)
		}
		if rest <= 0 || rest > calmFor {
			t.Fatalf("turn %d: rest %s while busy: want at most calmFor (%s)", turn, rest, calmFor)
		}
		// A pause between turns, long enough for a step, far short of idleFor.
		past := time.Now().Add(-2 * calmFor).UnixMilli()
		d.activity.Store(past)
		d.writes.last.Store(past)
		if d.quiet(time.Now()) {
			t.Fatal("the daemon was idle for idleFor: the test is not busy")
		}
		if turn%3 == 2 {
			// A hook lands in the middle of the step: it yields, writing nothing.
			beforeStep = d.writes.want
			before, steps = progress(t, d), ms.steps
			d.maintainOnce(ctx, &ms)
			beforeStep = nil
			if ms.yielded != yielded+1 || ms.steps != steps || progress(t, d) != before {
				t.Fatalf("turn %d: a write during the step: yielded %d→%d, steps %d→%d, %s → %s",
					turn, yielded, ms.yielded, steps, ms.steps, before, progress(t, d))
			}
			continue
		}
		pauses++
		if pauses > maxPauses {
			t.Fatalf("%d of %d rows compressed after %d pauses: the job does not progress (%s)", blobs(t, d), rows, maxPauses, progress(t, d))
		}
		before, steps = progress(t, d), ms.steps
		d.maintainOnce(ctx, &ms)
		if ms.steps != steps+1 {
			t.Fatalf("turn %d: no step in a pause (steps %d, yielded %d)", turn, ms.steps, ms.yielded)
		}
		if progress(t, d) == before {
			t.Fatalf("turn %d: a step in a pause moved nothing (%s)", turn, before)
		}
	}
	if ms.yielded == 0 {
		t.Fatal("no step yielded: the test never wrote during one")
	}
}

// A write that wants the database during a step interrupts it: the step
// yields, and nothing it read is written.
func TestStepYieldsToAWrite(t *testing.T) {
	withFreeSpace(t, 1<<50)
	d := zstdDaemon(t, true, 600)
	beforeStep = d.writes.want
	t.Cleanup(func() { beforeStep = nil })
	var ms maintainState
	did, yielded := d.maintainStep(context.Background(), &ms)
	if did || !yielded {
		t.Fatalf("did=%v yielded=%v: want a yield", did, yielded)
	}
	if got := blobs(t, d); got != 0 {
		t.Fatalf("%d rows compressed by a step that yielded", got)
	}
	if cur, _ := d.store.PayloadZstdCursor(context.Background()); cur != 0 {
		t.Fatalf("cursor moved to %d", cur)
	}
	beforeStep = nil
	d.activity.Store(time.Now().Add(-time.Hour).UnixMilli())
	d.writes.last.Store(0)
	drainSteps(t, d)
	if got := blobs(t, d); got != 600 {
		t.Fatalf("%d of 600 compressed after the write had gone", got)
	}
}

// The job rests nine times as long as each step took: over a whole pass it
// is busy for at most a tenth of the time.
func TestDutyCycleAtMostATenth(t *testing.T) {
	withFreeSpace(t, 1<<50)
	d := zstdDaemon(t, true, 2000)
	ctx := context.Background()
	var ms maintainState
	var rest time.Duration
	for i := 0; i < 1000 && blobs(t, d) < 2000; i++ {
		rest += d.maintainOnce(ctx, &ms)
	}
	if ms.steps == 0 {
		t.Fatal("no step ran")
	}
	if rest < dutyRest*ms.busy {
		t.Fatalf("rested %s after %s of steps: more than a tenth busy", rest, ms.busy)
	}
	if share := float64(ms.busy) / float64(ms.busy+rest); share > 0.1 {
		t.Fatalf("busy share %.3f", share)
	}
}

// With nothing to do the job sleeps long, not in a spin.
func TestNothingToDoSleeps(t *testing.T) {
	withFreeSpace(t, 1<<50)
	d := zstdDaemon(t, false, 10)
	var ms maintainState
	ctx := context.Background()
	drainSteps(t, d)
	if rest := d.maintainOnce(ctx, &ms); rest != maintainRecheck {
		t.Fatalf("rest %s with nothing to do", rest)
	}
}
