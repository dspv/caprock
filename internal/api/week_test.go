package api

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

func TestWeekDefaultsToTheSevenDaysEndingToday(t *testing.T) {
	e := newEnv(t)
	cost := 4.0
	ev := event.Event{SessionID: "w1", Source: event.SourceTranscript, Kind: event.KindTurnAssistant,
		Ts: e.now, Key: "t1", Model: "claude-opus-5", CostUSD: &cost, Tokens: &event.TokenDelta{In: 1, Out: 1, CacheRead: 1_000_000}}
	if _, err := store.InsertEvent(context.Background(), e.st.DB(), &ev); err != nil {
		t.Fatal(err)
	}
	var w WeekResponse
	if code := e.get(t, "/v1/week", &w); code != 200 {
		t.Fatalf("status %d", code)
	}
	// The env's clock is 2026-08-18 UTC; the window ends on that day.
	if w.Start != "2026-08-12" || w.End != "2026-08-18" || !w.Partial {
		t.Fatalf("window %s..%s partial=%v", w.Start, w.End, w.Partial)
	}
	if w.CostUSD != 4 || w.Turns != 1 {
		t.Fatalf("cost %v turns %d", w.CostUSD, w.Turns)
	}
	if w.Tax == nil || w.Tax.TaxUSD <= 0 {
		t.Fatalf("tax %+v", w.Tax)
	}
	// Nothing merged: no cost per PR, and it is not listed as an estimate.
	if w.CostPerMergedPR != nil {
		t.Fatalf("cost per PR %v with nothing merged", *w.CostPerMergedPR)
	}
	for _, f := range w.Estimates {
		if f == "cost_per_merged_pr" {
			t.Fatal("cost_per_merged_pr listed with nothing merged")
		}
	}
}

// The Week screen's default and the share card's 7d are the same seven days,
// counted once: the second ask is the first's answer with its own period.
func TestWeekDefaultAndSevenDaysAreOneCount(t *testing.T) {
	e := newEnv(t)
	cost := 2.0
	ev := event.Event{SessionID: "w1", Source: event.SourceTranscript, Kind: event.KindTurnAssistant,
		Ts: e.now, Key: "t1", Model: "claude-opus-5", CostUSD: &cost, Tokens: &event.TokenDelta{In: 1, Out: 1}}
	if _, err := store.InsertEvent(context.Background(), e.st.DB(), &ev); err != nil {
		t.Fatal(err)
	}
	var plain, seven WeekResponse
	if code := e.get(t, "/v1/week", &plain); code != 200 {
		t.Fatalf("status %d", code)
	}
	if code := e.get(t, "/v1/week?period=7d", &seven); code != 200 {
		t.Fatalf("status %d", code)
	}
	e.api.week.mu.Lock()
	n := len(e.api.week.m)
	e.api.week.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d Weeks counted for one window", n)
	}
	if plain.Period != "" || seven.Period != "7d" {
		t.Fatalf("periods %q and %q", plain.Period, seven.Period)
	}
	seven.Period = ""
	if !reflect.DeepEqual(plain, seven) {
		t.Fatalf("default %+v\n     7d %+v", plain, seven)
	}
	if plain.CostUSD != 2 {
		t.Fatalf("cost %v", plain.CostUSD)
	}
}

func TestWeekStartIsALocalDate(t *testing.T) {
	e := newEnv(t)
	var w WeekResponse
	if code := e.get(t, "/v1/week?start=2026-07-01", &w); code != 200 {
		t.Fatalf("status %d", code)
	}
	if w.Start != "2026-07-01" || w.End != "2026-07-07" || w.Partial {
		t.Fatalf("window %s..%s partial=%v", w.Start, w.End, w.Partial)
	}
	if got := time.UnixMilli(w.ToMs).Sub(time.UnixMilli(w.FromMs)); got != 7*24*time.Hour {
		t.Fatalf("window is %v long", got)
	}
	if code := e.get(t, "/v1/week?start=yesterday", nil); code != 400 {
		t.Fatalf("bad start answered %d, want 400", code)
	}
}

func TestWeekPeriodsAreWholeLocalDaysEndingToday(t *testing.T) {
	e := newEnv(t)
	cost := 2.0
	old := event.Event{SessionID: "w2", Source: event.SourceTranscript, Kind: event.KindTurnAssistant,
		Ts: e.now.AddDate(0, 0, -40), Key: "old", Model: "claude-opus-5", CostUSD: &cost, Tokens: &event.TokenDelta{In: 1, Out: 1}}
	now := event.Event{SessionID: "w2", Source: event.SourceTranscript, Kind: event.KindTurnAssistant,
		Ts: e.now, Key: "now", Model: "claude-opus-5", CostUSD: &cost, Tokens: &event.TokenDelta{In: 1, Out: 1}}
	for _, ev := range []*event.Event{&old, &now} {
		if _, err := store.InsertEvent(context.Background(), e.st.DB(), ev); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		period, start string
		days          int
		cost          float64
	}{
		{"today", "2026-08-18", 1, 2},
		{"7d", "2026-08-12", 7, 2},
		{"30d", "2026-07-20", 30, 2},
		{"all", e.now.AddDate(0, 0, -40).Format("2006-01-02"), 41, 4},
	}
	for _, c := range cases {
		var w WeekResponse
		if code := e.get(t, "/v1/week?period="+c.period, &w); code != 200 {
			t.Fatalf("%s: status %d", c.period, code)
		}
		if w.Period != c.period || w.Start != c.start || w.End != "2026-08-18" || len(w.Days) != c.days || w.CostUSD != c.cost {
			t.Fatalf("%s: period=%q %s..%s days=%d cost=%v", c.period, w.Period, w.Start, w.End, len(w.Days), w.CostUSD)
		}
	}
	if code := e.get(t, "/v1/week?period=year", nil); code != 400 {
		t.Fatalf("unknown period answered %d, want 400", code)
	}
	if code := e.get(t, "/v1/week?period=7d&start=2026-08-01", nil); code != 400 {
		t.Fatalf("period and start together answered %d, want 400", code)
	}
}

// A year is its calendar year, clipped to the first event and to today: the
// year card's window (issue #1178).
func TestWeekYearIsTheCalendarYearClipped(t *testing.T) {
	e := newEnv(t)
	cost := 3.0
	at := func(ts time.Time, key string) {
		ev := event.Event{SessionID: "y-" + key, Source: event.SourceTranscript, Kind: event.KindTurnAssistant,
			Ts: ts, Key: key, Model: "claude-opus-5", CostUSD: &cost, Tokens: &event.TokenDelta{In: 1, Out: 1}}
		if _, err := store.InsertEvent(context.Background(), e.st.DB(), &ev); err != nil {
			t.Fatal(err)
		}
	}
	// The env's clock is 2026-08-18 UTC.
	at(time.Date(2025, 12, 20, 12, 0, 0, 0, time.UTC), "old")
	at(time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC), "march")
	at(e.now, "now")
	cases := []struct {
		period, start, end string
		days               int
		partial            bool
		cost               float64
	}{
		// This year: from 1 January (the first event is the year before) to today.
		{"2026", "2026-01-01", "2026-08-18", 230, true, 6},
		// Last year: from the first event's day to 31 December, finished.
		{"2025", "2025-12-20", "2025-12-31", 12, false, 3},
	}
	for _, c := range cases {
		var w WeekResponse
		if code := e.get(t, "/v1/week?period="+c.period, &w); code != 200 {
			t.Fatalf("%s: status %d", c.period, code)
		}
		if w.Period != c.period || w.Start != c.start || w.End != c.end || len(w.Days) != c.days || w.Partial != c.partial || w.CostUSD != c.cost {
			t.Fatalf("%s: period=%q %s..%s days=%d partial=%v cost=%v", c.period, w.Period, w.Start, w.End, len(w.Days), w.Partial, w.CostUSD)
		}
		// Only what the year card shows is counted.
		if len(w.Models) != 0 || w.Tax != nil || w.CostPerMergedPR != nil || len(w.Estimates) != 0 {
			t.Fatalf("%s carries more than the year card shows: %+v", c.period, w)
		}
	}
	// A year is a long window: kept in the long cache, not the week's.
	e.api.weekLong.mu.Lock()
	n := len(e.api.weekLong.m)
	e.api.weekLong.mu.Unlock()
	if n != 2 {
		t.Fatalf("%d years in the long cache, want 2", n)
	}
	for _, p := range []string{"2027", "1999", "20x6", "02026"} {
		if code := e.get(t, "/v1/week?period="+p, nil); code != 400 {
			t.Fatalf("period %q answered %d, want 400", p, code)
		}
	}
}

// A start does not compute the share dialog's long Weeks. They read the
// payload of every Bash, Edit and Write result in the window — the startup's
// biggest reads on the owner's 2.2 GB database (2026-10-13) — for a dialog
// most starts never open; the dialog pays for it when it is opened.
func TestWarmLeavesTheLongWeeksToTheDialog(t *testing.T) {
	e := newEnv(t)
	e.api.Warm(context.Background())
	e.api.weekLong.mu.Lock()
	n := len(e.api.weekLong.m)
	e.api.weekLong.mu.Unlock()
	if n != 0 {
		t.Errorf("Warm computed %d long Weeks", n)
	}
}
