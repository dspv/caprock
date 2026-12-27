package api

import "testing"

// The progress of a count is that period's own, and gone with the count.
func TestWeekProgressSaysOnlyWhatIsBeingCounted(t *testing.T) {
	e := newEnv(t)
	ask := func(period string) WeekProgressResponse {
		t.Helper()
		var p WeekProgressResponse
		if code := e.get(t, "/v1/week/progress?period="+period, &p); code != 200 {
			t.Fatalf("%s: status %d", period, code)
		}
		return p
	}
	if p := ask("30d"); p.Counting {
		t.Fatalf("nothing is counted yet: %+v", p)
	}
	from, to, err := e.api.weekPeriod(t.Context(), "30d")
	if err != nil {
		t.Fatal(err)
	}
	key := weekKey("30d", from, to)
	c := e.api.weekCounts.start(key)
	if p := ask("30d"); !p.Counting || p.Total != 0 {
		t.Fatalf("a count just begun: %+v", p)
	}
	if p := ask("today"); p.Counting {
		t.Fatalf("another period's: %+v", p)
	}
	e.api.weekCounts.end(key, c)
	if p := ask("30d"); p.Counting {
		t.Fatalf("a finished count: %+v", p)
	}
	for _, q := range []string{"", "?period=year"} {
		if code := e.get(t, "/v1/week/progress"+q, nil); code != 400 {
			t.Fatalf("%q answered %d, want 400", q, code)
		}
	}
}
