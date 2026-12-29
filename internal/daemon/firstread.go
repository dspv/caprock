package daemon

import (
	"context"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// firstReads keeps the cached totals honest while importers read a history
// for the first time.
//
// The answer caches (internal/api/answercache.go) are not told about writes:
// an all-time total a minute behind is not a figure anyone sees move. That
// does not hold for the first read of a computer's sessions: the totals are
// warmed as the daemon starts, before a single turn is stored, and that empty
// answer was then served for its minute and once more after it. A new user's
// Cost screen said "nothing measured in this range" over sessions already
// read (2026-12-26).
//
// So the answers are dropped when an importer's first pass ends, if it stored
// anything, before anything says that the read is done; and while one runs,
// each time the store has doubled, which is a handful of recounts however
// long the history is.
type firstReads struct {
	mu      sync.Mutex
	pending int
	// from is the events version when the first of the pending reads began;
	// at is the one the answers were last dropped at.
	from, at int64
	// idle is closed when the last pending read ends.
	idle chan struct{}
}

// firstReadCheck is how often the store's size is looked at while a first
// read runs: one MAX(id).
const firstReadCheck = time.Second

// beginFirstRead says an importer is about to make its first pass. The func
// it returns says the pass ended, however it ended; calling it again does
// nothing.
func (d *Daemon) beginFirstRead(ctx context.Context) (done func()) {
	if d.store == nil || d.api == nil {
		return func() {} // no totals to keep
	}
	r := &d.reads
	v, _ := store.EventsVersion(ctx, d.store.DB())
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pending++
	if r.pending == 1 {
		r.from, r.at, r.idle = v, v, make(chan struct{})
		life, idle := ctx, r.idle
		if d.baseCtx != nil {
			life = d.baseCtx // a subscription's own ctx ends with it, and others may still be reading
		}
		d.goBg(func() { d.watchFirstReads(life, idle) })
	}
	return sync.OnceFunc(func() { d.endFirstRead(ctx) })
}

// going is whether a first read has begun and not ended.
func (r *firstReads) going() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pending > 0
}

// afterMoveRead is afterMove for what starts an importer. The read counts as
// begun at once, so nothing takes this computer's sessions for read while the
// importer is still to start; f calls begun when its own first read has begun
// or there is nothing to read.
func (d *Daemon) afterMoveRead(ctx context.Context, f func(begun func())) {
	begun := d.beginFirstRead(ctx)
	d.afterMove(ctx, func() { f(begun) })
}

func (d *Daemon) endFirstRead(ctx context.Context) {
	r := &d.reads
	d.dropAnswers(ctx, func(at, v int64) bool { return v != at })
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending--; r.pending == 0 {
		close(r.idle)
	}
}

// dropAnswers drops the cached totals when moved says the events version went
// far enough from the one they were last dropped at.
func (d *Daemon) dropAnswers(ctx context.Context, moved func(at, v int64) bool) {
	v, err := store.EventsVersion(ctx, d.store.DB())
	if err != nil {
		return
	}
	d.reads.mu.Lock()
	defer d.reads.mu.Unlock()
	if moved(d.reads.at, v) {
		d.reads.at = v
		d.api.ForgetAnswers()
	}
}

// doubled is whether a store at version v holds at least twice what it held
// at version at.
func doubled(at, v int64) bool { return v > at && v >= 2*at }

// watchFirstReads drops the answers as the store doubles, and counts them
// again once every pending first read has ended.
func (d *Daemon) watchFirstReads(ctx context.Context, idle <-chan struct{}) {
	t := time.NewTicker(firstReadCheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.dropAnswers(ctx, doubled)
		case <-idle:
			d.reads.mu.Lock()
			stored := d.reads.at != d.reads.from
			d.reads.mu.Unlock()
			if stored && ctx.Err() == nil {
				d.api.Warm(ctx)
			}
			return
		}
	}
}
