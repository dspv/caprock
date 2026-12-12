package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A summary labels its parts with every session row, and the rows are read
// again only once they are the parts' throttle old, after a Hurry, or when
// the parts name a session started since: asked every two or three seconds
// with agents working, the whole sessions table was read on every ask.
func TestSummariesKeepTheSessionRowsForTheThrottle(t *testing.T) {
	f := newPartsFixture(t)
	f.fill()
	ctx := context.Background()
	cache := NewPartsCache()
	at := f.now
	cache.now = func() time.Time { return at }
	rowsRead := func(step string, want bool) {
		t.Helper()
		rec := &planRecorder{Querier: f.s.DB()}
		if _, _, err := cache.Summary(ctx, rec, 0, SparkSpec{}, ""); err != nil {
			t.Fatal(err)
		}
		read := false
		for _, r := range rec.seen {
			if strings.Contains(r.sql, "FROM sessions ORDER BY sid") {
				read = true
			}
		}
		if read != want {
			t.Fatalf("%s: session rows read %v, want %v", step, read, want)
		}
	}
	rowsRead("the first summary", true)
	at = at.Add(time.Second)
	rowsRead("a second summary inside the throttle", false)
	cache.Hurry()
	rowsRead("after a Hurry", true)
	at = at.Add(partsThrottle)
	rowsRead("past the throttle", true)
	at = at.Add(time.Second)
	rowsRead("then kept again", false)
}

// Parts that name a session newer than every kept row read the rows again,
// so a session started since is never summed as one whose row is gone.
func TestSessionRowsAreReadForASessionNewerThanTheKeptOnes(t *testing.T) {
	f := newPartsFixture(t)
	f.fill()
	ctx := context.Background()
	cache := NewPartsCache()
	at := f.now
	cache.now = func() time.Time { return at }
	rp := rangeParts{sids: map[int64]*sessionPart{}}
	m, order, err := cache.sessionInfos(ctx, f.s.DB(), rp)
	if err != nil || len(order) == 0 {
		t.Fatalf("rows %d, %v", len(order), err)
	}
	newest := order[len(order)-1]
	f.turn("brand-new", "codex", 1, f.now.Add(-time.Minute))
	rp.sids[newest+1] = &sessionPart{}
	m2, order2, err := cache.sessionInfos(ctx, f.s.DB(), rp)
	if err != nil {
		t.Fatal(err)
	}
	if len(order2) != len(order)+1 || len(m2) != len(m)+1 {
		t.Fatalf("a newer session's row was not read: %d rows, then %d", len(order), len(order2))
	}
	// An older sid without a row is a session whose row is gone: kept.
	delete(rp.sids, newest+1)
	rp.sids[-1] = &sessionPart{}
	if _, order3, _ := cache.sessionInfos(ctx, f.s.DB(), rp); &order3[0] != &order2[0] {
		t.Fatal("a sid with no row and older than the kept ones read the rows again")
	}
}
