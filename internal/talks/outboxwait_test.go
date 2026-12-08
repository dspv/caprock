package talks

import (
	"context"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// The outbox sleeps until its earliest due try, a Talk's oldest waiting
// envelope deciding for that Talk, within outboxMinWait and outboxMaxWait;
// with nothing waiting it sleeps until a send wakes it, where it used to ask
// the database every two seconds for the life of the daemon.
func TestOutboxSleepsUntilTheNextTry(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	e := New(Options{DB: st.DB(), Now: func() time.Time { return now },
		Deliver: func(context.Context, string, []byte) (int, []byte, error) { return 200, nil, nil }})
	at := func(d time.Duration) int64 { return now.Add(d).UnixMilli() }
	wait := func(want time.Duration, wantOK bool, after string) {
		t.Helper()
		got, ok := e.outboxWait(ctx)
		if ok != wantOK || (ok && got != want) {
			t.Fatalf("after %s: wait %v %v, want %v %v", after, got, ok, want, wantOK)
		}
	}

	wait(0, false, "nothing queued")

	if err := store.QueueTalkOutbox(ctx, st.DB(), "t1", 1, "p", at(90*time.Second)); err != nil {
		t.Fatal(err)
	}
	wait(90*time.Second, true, "one envelope due in 90 s")

	// A later envelope of the same Talk waits behind its first, however
	// early its own time: it does not wake the outbox.
	if err := store.QueueTalkOutbox(ctx, st.DB(), "t1", 2, "p", at(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	wait(90*time.Second, true, "a second envelope behind the first")

	if err := store.QueueTalkOutbox(ctx, st.DB(), "t2", 1, "p", at(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	wait(outboxMinWait, true, "another Talk's envelope overdue")

	if err := store.DropTalkOutboxFor(ctx, st.DB(), "p"); err != nil {
		t.Fatal(err)
	}
	if err := store.QueueTalkOutbox(ctx, st.DB(), "t3", 1, "p", at(time.Hour)); err != nil {
		t.Fatal(err)
	}
	wait(outboxMaxWait, true, "an envelope due in an hour")

	e.opt.Deliver = nil
	wait(0, false, "no way to deliver")
}
