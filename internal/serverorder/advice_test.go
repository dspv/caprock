package serverorder

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const gib = uint64(1) << 30

var adviceNow = time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)

// week is a history of a working week: buckets every BucketSpan from
// `days` days ago, each with minutes sampled, agents and memory from f.
func week(days int, f func(i int, at time.Time) LoadBucket) []LoadBucket {
	var out []LoadBucket
	start := adviceNow.Add(-time.Duration(days) * 24 * time.Hour).Truncate(BucketSpan)
	for i, at := 0, start; at.Before(adviceNow); i, at = i+1, at.Add(BucketSpan) {
		b := f(i, at)
		b.At = at.UnixMilli()
		out = append(out, b)
	}
	return out
}

// A light week: two or three agents, under 8 GB, never short: 24 GB.
func TestAdviseALightWeekIsTheSmallerServer(t *testing.T) {
	h := week(7, func(i int, at time.Time) LoadBucket {
		return LoadBucket{Minutes: 10, Agents: 2 + i%2, AgentBytes: 5*gib + uint64(i%3)*gib, Total: 16 * gib}
	})
	a := Advise(h, adviceNow, "Mac")
	if a.Recommend != "24" || a.NoAdvice != "" {
		t.Fatalf("%+v", a)
	}
	if a.Stats.PeakAgents != 3 || a.Stats.PeakBytes != 7*gib || a.Stats.ShortTimes != 0 || a.Stats.Days != 7 {
		t.Fatalf("stats: %+v", a.Stats)
	}
	if a.Reason != "You ran up to 3 agents at once, they held up to 7.0 GB together this week: 24 GB holds that with room to spare." {
		t.Fatalf("reason: %q", a.Reason)
	}
}

// The owner's case: six to eight agents and the Mac short of memory five
// times: 48 GB, the reason naming every measured figure.
func TestAdviseManyAgentsAndAShortMacIsTheBiggerServer(t *testing.T) {
	h := week(7, func(i int, at time.Time) LoadBucket {
		b := LoadBucket{Minutes: 10, Agents: 6, AgentBytes: 11 * gib, Total: 16 * gib}
		if i%100 == 0 {
			b.Agents, b.AgentBytes = 8, 14*gib
		}
		// Five episodes, each two buckets back to back.
		if i%200 == 50 || i%200 == 51 {
			b.Short = 4
		}
		return b
	})
	a := Advise(h, adviceNow, "Mac")
	if a.Recommend != "48" {
		t.Fatalf("%+v", a)
	}
	if a.Stats.ShortTimes != 5 {
		t.Fatalf("episodes: %+v", a.Stats)
	}
	if a.Reason != "You usually run 6–8 agents at once, they held up to 14 GB together, and this Mac ran short of memory 5 times this week: more than a 24 GB server leaves them." {
		t.Fatalf("reason: %q", a.Reason)
	}
}

// Eight agents at once is the bigger server even with little memory each.
func TestAdviseEightAgentsIsTheBiggerServer(t *testing.T) {
	h := week(3, func(int, time.Time) LoadBucket { return LoadBucket{Minutes: 10, Agents: 8, AgentBytes: 6 * gib} })
	if a := Advise(h, adviceNow, "computer"); a.Recommend != "48" || !strings.Contains(a.Reason, "in the last 3 days") {
		t.Fatalf("%+v", a)
	}
}

// Under a day of history, or a day mostly asleep: no recommendation, and why.
func TestAdviseTooLittleHistoryRecommendsNothing(t *testing.T) {
	h := week(1, func(int, time.Time) LoadBucket { return LoadBucket{Minutes: 10, Agents: 4, AgentBytes: 30 * gib} })
	a := Advise(h[6:], adviceNow, "Mac")
	if a.Recommend != "" || a.Reason != "" || !strings.Contains(a.NoAdvice, "for 23 hours") {
		t.Fatalf("%+v", a)
	}
	// A day old, but only an hour of it sampled.
	sparse := week(2, func(i int, at time.Time) LoadBucket {
		if i%48 == 0 {
			return LoadBucket{Minutes: 10, Agents: 1, AgentBytes: gib}
		}
		return LoadBucket{}
	})
	if a := Advise(sparse, adviceNow, "Mac"); a.Recommend != "" || a.NoAdvice == "" {
		t.Fatalf("sparse: %+v", a)
	}
	if a := Advise(nil, adviceNow, "Mac"); a.Recommend != "" || !strings.Contains(a.NoAdvice, "no time yet") {
		t.Fatalf("empty: %+v", a)
	}
}

// Older than a week does not count.
func TestAdviseReadsOnlyTheLastWeek(t *testing.T) {
	h := week(7, func(int, time.Time) LoadBucket { return LoadBucket{Minutes: 10, Agents: 2, AgentBytes: 4 * gib} })
	old := LoadBucket{At: adviceNow.Add(-8 * 24 * time.Hour).UnixMilli(), Minutes: 10, Agents: 20, AgentBytes: 90 * gib}
	if a := Advise(append([]LoadBucket{old}, h...), adviceNow, "Mac"); a.Recommend != "24" || a.Stats.PeakAgents != 2 {
		t.Fatalf("%+v", a)
	}
}

// The banner's threshold: memory short on 3 or more of the last 7 days.
func TestSuggestNeedsShortMemoryOnThreeOfTheLastSevenDays(t *testing.T) {
	quiet := week(7, func(int, time.Time) LoadBucket { return LoadBucket{Minutes: 10, Agents: 5, AgentBytes: 12 * gib} })
	if ok, why := Suggest(quiet, adviceNow); ok || why != "" {
		t.Fatalf("quiet: %v %q", ok, why)
	}
	// One episode of `short` minutes on each of the first n of the last
	// seven days.
	days := func(n, short int) []LoadBucket {
		return week(7, func(i int, at time.Time) LoadBucket {
			b := LoadBucket{Minutes: 10, Agents: 7, AgentBytes: 13 * gib}
			if i%144 == 72 && i/144 < n {
				b.Short = short
			}
			return b
		})
	}
	if ok, _ := Suggest(days(2, 10), adviceNow); ok {
		t.Fatal("two days: suggested")
	}
	ok, why := Suggest(days(3, 2), adviceNow)
	if !ok || why != "Memory ran short on 3 of the last 7 days." {
		t.Fatalf("three: %v %q", ok, why)
	}
	if n := ShortDays(days(4, 2), adviceNow); n != 4 {
		t.Fatalf("four days: %d", n)
	}
	if _, why := Suggest(days(7, 5), adviceNow); why != "Memory ran short on 7 of the last 7 days." {
		t.Fatalf("seven: %q", why)
	}
	// One short minute per bucket is not an episode, however many days.
	if ok, _ := Suggest(days(7, 1), adviceNow); ok {
		t.Fatal("single short minutes: suggested")
	}
	// Many episodes on one day are one day.
	oneDay := week(1, func(i int, at time.Time) LoadBucket {
		b := LoadBucket{Minutes: 10, Agents: 7}
		if i%20 == 5 {
			b.Short = 5
		}
		return b
	})
	if ok, _ := Suggest(oneDay, adviceNow); ok || ShortDays(oneDay, adviceNow) != 1 {
		t.Fatal("one bad day: suggested")
	}
	// Short eight or more days ago: not counted.
	old := days(5, 5)
	for i := range old {
		old[i].At -= (8 * 24 * time.Hour).Milliseconds()
	}
	if ok, _ := Suggest(old, adviceNow); ok {
		t.Fatal("old episodes: suggested")
	}
}

func TestShortMinute(t *testing.T) {
	for _, c := range []struct {
		crit, swap  bool
		used, total uint64
		want        bool
	}{
		{false, false, 8, 16, false},
		{true, false, 8, 16, true},
		{false, true, 8, 16, true},
		{false, false, 95, 100, true},
		{false, false, 94, 100, false},
		{false, false, 5, 0, false},
	} {
		if got := ShortMinute(c.crit, c.swap, c.used, c.total); got != c.want {
			t.Fatalf("%+v: %v", c, got)
		}
	}
}

// OnSale is yes only on {"on_sale": true}; the site's 405 of today, an
// error, an unreachable site are no. Nothing is sent with the question.
func TestOnSaleIsYesOnlyWhenTheSiteSaysSo(t *testing.T) {
	answer, code := `{"on_sale":true}`, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/server-order" || r.URL.RawQuery != "" || r.ContentLength > 0 {
			t.Errorf("asked %s %s", r.Method, r.URL)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	ctx := context.Background()
	if !OnSale(ctx, srv.Client(), srv.URL) {
		t.Fatal("on sale: no")
	}
	for _, c := range []struct {
		body string
		code int
	}{{`{"on_sale":false}`, 200}, {`{"error":"method_not_allowed"}`, 405}, {`{"on_sale":true}`, 503}, {`nope`, 200}} {
		answer, code = c.body, c.code
		if OnSale(ctx, srv.Client(), srv.URL) {
			t.Fatalf("%d %s: yes", c.code, c.body)
		}
	}
	if OnSale(ctx, srv.Client(), "http://127.0.0.1:1") {
		t.Fatal("unreachable: yes")
	}
}
