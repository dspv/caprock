package projects

import (
	"context"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// Sessions' activity is summed again only when a session started or ended,
// at midnight, or once the kept answer is dirActivityKept old — a new event
// alone waits for that; the pull request tracker's list never sums it. A
// project frame on every .git change and the tracker every 15 s read it for
// the same answer on an idle machine, and on every event with agents
// working.
func TestSessionActivityIsKeptUntilSomethingMoves(t *testing.T) {
	s, st, _ := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)
	s.Now = func() time.Time { return now }
	reads := func(want int64, after string) {
		t.Helper()
		if got := s.dirActivityReads.Load(); got != want {
			t.Fatalf("after %s: %d activity reads, want %d", after, got, want)
		}
	}
	list := func() {
		t.Helper()
		if _, err := s.List(ctx); err != nil {
			t.Fatal(err)
		}
	}

	session(t, st, "a", t.TempDir())
	list()
	reads(1, "the first list")
	list()
	reads(1, "a second list with nothing moved")

	usd := 1.0
	if _, err := store.InsertEvent(ctx, st.DB(), &event.Event{SessionID: "a", Kind: event.KindTurnAssistant, Model: "claude-opus-4-1", CostUSD: &usd, Ts: now}); err != nil {
		t.Fatal(err)
	}
	list()
	reads(1, "an event alone")

	session(t, st, "b", t.TempDir())
	list()
	reads(2, "a new session with no event")

	if err := store.SetSessionStatus(ctx, st.DB(), "a", store.StatusEnded); err != nil {
		t.Fatal(err)
	}
	list()
	reads(3, "a session ended")

	now = now.Add(dirActivityKept - time.Millisecond)
	list()
	reads(3, "a list inside dirActivityKept")
	now = now.Add(time.Millisecond)
	list()
	reads(4, "dirActivityKept passed")

	if _, err := s.ListGit(ctx); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if _, err := s.ListGit(ctx); err != nil {
		t.Fatal(err)
	}
	reads(4, "the tracker's lists")
}
