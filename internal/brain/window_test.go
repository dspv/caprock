package brain

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/config"
)

// The recent window (ADR-063, amended 2026-12-01): the reads take the
// sessions that ended in the last RecentWindow, newest first; older unread
// ones are counted on their own, never read or counted as waiting, until
// the user asks for them too — then newest first, after the recent ones.

const day = 24 * time.Hour

// readOrder is which sessions the reads asked about, in order, by the
// prompt each session's turns carry ("q-<id>").
func readOrder(e *env, ids ...string) []string {
	var out []string
	for _, r := range e.reqs {
		for _, id := range ids {
			if strings.Contains(r.Prompt, "q-"+id+" ") {
				out = append(out, id)
			}
		}
	}
	return out
}

func windowEnv(t *testing.T) (*env, []string) {
	t.Helper()
	e := newEnv(t, twoMemories)
	// In reach since 60 days back, as an old backfill left it.
	e.cfg.BackfillSince = e.now.Add(-60 * day).UnixMilli()
	ids := []string{"fresh", "week", "edge", "old", "older"}
	for id, ago := range map[string]time.Duration{"fresh": time.Hour, "week": 7 * day, "edge": 13 * day, "old": 20 * day, "older": 40 * day} {
		e.session(t, id, "p", ago, [2]string{"q-" + id + " what now", long})
	}
	return e, ids
}

func TestOnlyTheRecentWindowIsReadNewestFirst(t *testing.T) {
	e, ids := windowEnv(t)
	ctx := context.Background()

	st := e.eng.Status(ctx)
	if st.WindowDays != 14 || st.ReadOlder {
		t.Fatalf("window %d days, read older %v", st.WindowDays, st.ReadOlder)
	}
	if st.Pending != 3 || st.Older != 2 || st.OlderTruncated {
		t.Fatalf("pending %d, older %d: three ended in the window, two before it", st.Pending, st.Older)
	}
	if st.Build == nil || st.Build.Sessions != 3 || st.Build.From != e.now.Add(-RecentWindow).UnixMilli() {
		t.Fatalf("the build counts the window only: %+v", st.Build)
	}

	if n, err := e.eng.Wake(ctx); err != nil || n != 3 {
		t.Fatalf("read %d (%v); the three in the window", n, err)
	}
	if got := readOrder(e, ids...); strings.Join(got, ",") != "fresh,week,edge" {
		t.Fatalf("read %v; newest first, the window only", got)
	}
	if n, _ := e.eng.Wake(ctx); n != 0 {
		t.Fatalf("read %d more; the older ones wait for the user", n)
	}
	st = e.eng.Status(ctx)
	if st.Pending != 0 || st.Older != 2 || st.Stage != StageUpToDate {
		t.Errorf("after the window: pending %d, older %d, stage %s — up to date, the older ones not a backlog", st.Pending, st.Older, st.Stage)
	}
	if st.Build.Read != 3 || st.Build.Sessions != 3 {
		t.Errorf("build %d of %d", st.Build.Read, st.Build.Sessions)
	}

	// Read them too: the older ones, newest first.
	e.cfg.ReadOlder = on()
	st = e.eng.Status(ctx)
	if !st.ReadOlder || st.Pending != 2 || st.Older != 2 {
		t.Fatalf("with read older: pending %d, older %d", st.Pending, st.Older)
	}
	if n, _ := e.eng.Wake(ctx); n != 2 {
		t.Fatalf("read %d of the older two", n)
	}
	if got := readOrder(e, ids...); strings.Join(got, ",") != "fresh,week,edge,old,older" {
		t.Errorf("read %v", got)
	}
	if st := e.eng.Status(ctx); st.Older != 0 || st.Pending != 0 {
		t.Errorf("all read: older %d, pending %d", st.Older, st.Pending)
	}
}

// With the older ones asked for, the reads still keep to the one daily
// limit, and the recent ones still come first.
func TestReadingOlderKeepsTheDailyLimit(t *testing.T) {
	e := newEnv(t, func(Request) (Result, error) {
		r, _ := twoMemories(Request{})
		r.TokensIn = 600 // with 200 out: the second read crosses 1000
		return r, nil
	})
	e.cfg.DailyTokens = 1000
	e.cfg.BackfillSince = e.now.Add(-60 * day).UnixMilli()
	e.cfg.ReadOlder = on()
	for id, ago := range map[string]time.Duration{"a": 2 * day, "b": 3 * day, "c": 30 * day, "d": 31 * day} {
		e.session(t, id, "p", ago, [2]string{"q-" + id + " what now", long})
	}
	ctx := context.Background()
	if n, _ := e.eng.Wake(ctx); n != 2 {
		t.Fatalf("read %d; the second read crosses the limit", n)
	}
	if got := readOrder(e, "a", "b", "c", "d"); strings.Join(got, ",") != "a,b" {
		t.Fatalf("read %v; the recent ones first", got)
	}
	st := e.eng.Status(ctx)
	if st.Stage != StageLimit || st.Pending != 2 || st.Older != 2 {
		t.Fatalf("stage %s, pending %d, older %d", st.Stage, st.Pending, st.Older)
	}
	if n, _ := e.eng.Wake(ctx); n != 0 {
		t.Fatalf("read %d past the limit", n)
	}
	e.now = e.now.Add(25 * time.Hour)
	if n, _ := e.eng.Wake(ctx); n != 2 {
		t.Fatalf("read %d after the day rolled over", n)
	}
	if got := readOrder(e, "a", "b", "c", "d"); strings.Join(got, ",") != "a,b,c,d" {
		t.Errorf("read %v; the older ones newest first", got)
	}
}

// Turned on recently with no backfill, nothing in reach is older than the
// window: there is no line to show.
func TestNoOlderCountBeforeTheReach(t *testing.T) {
	e := newEnv(t, twoMemories)
	e.cfg = config.BrainConfig{Auto: on(), Since: e.now.Add(-3 * day).UnixMilli()}
	e.session(t, "before", "p", 20*day, [2]string{"q-before what now", long})
	e.session(t, "after", "p", day, [2]string{"q-after what now", long})
	if st := e.eng.Status(context.Background()); st.Older != 0 || st.Pending != 1 {
		t.Errorf("older %d, pending %d", st.Older, st.Pending)
	}
}
