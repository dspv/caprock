package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/serverorder"
)

// saleSite is a caprock.dev that answers GET /api/server-order with body,
// counting the requests and failing the test on anything a plain GET would
// not carry.
func saleSite(t *testing.T, status int, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/api/server-order" || r.URL.RawQuery != "" {
			t.Errorf("asked %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ContentLength > 0 {
			t.Errorf("the question carried something: %v", r.Header)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

// shortDay is a last week in which this computer ran short of memory on
// five of its seven days (one episode each); calm one in which it never did.
func shortDay(now time.Time, short bool) []serverorder.LoadBucket {
	var out []serverorder.LoadBucket
	start := now.Add(-7 * 24 * time.Hour).Truncate(serverorder.BucketSpan).Add(serverorder.BucketSpan)
	for i, at := 0, start; at.Before(now); i, at = i+1, at.Add(serverorder.BucketSpan) {
		b := serverorder.LoadBucket{At: at.UnixMilli(), Minutes: 10, Agents: 6, AgentBytes: 12 << 30, Total: 16 << 30}
		if short && i%144 == 70 && i/144 < 5 {
			b.Short = 4
		}
		out = append(out, b)
	}
	return out
}

func gateAlways(time.Time) bool { return true }

var saleNow = time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)

// Not overloaded: caprock.dev is never asked, however often the advice is read.
func TestNoSaleQuestionWhileNotOverloaded(t *testing.T) {
	srv, asked := saleSite(t, http.StatusOK, `{"on_sale":true}`)
	a := &orderAdapter{hc: srv.Client(), base: srv.URL, dataDir: t.TempDir()}
	for i := range 10 {
		now := saleNow.Add(time.Duration(i) * 24 * time.Hour)
		if got := a.advise(context.Background(), now, "Mac", shortDay(now, false), gateAlways); got.Suggest {
			t.Fatalf("suggested on a calm day: %+v", got)
		}
	}
	// Overloaded, but the gate is shut (switched off, a computer linked,
	// Not now pressed): still not asked.
	shut := func(time.Time) bool { return false }
	if got := a.advise(context.Background(), saleNow, "Mac", shortDay(saleNow, true), shut); got.Suggest {
		t.Fatalf("suggested through a shut gate: %+v", got)
	}
	if asked.Load() != 0 {
		t.Fatalf("asked %d times", asked.Load())
	}
}

// Overloaded: one question, the banner shows on its yes; not asked again for
// seven days, a restart included; asked again after them.
func TestTheSaleIsAskedOnceAWeekWhenTheBannerWouldShow(t *testing.T) {
	srv, asked := saleSite(t, http.StatusOK, `{"on_sale":true}`)
	dir := t.TempDir()
	a := &orderAdapter{hc: srv.Client(), base: srv.URL, dataDir: dir}
	got := a.advise(context.Background(), saleNow, "Mac", shortDay(saleNow, true), gateAlways)
	if !got.Suggest || got.SuggestReason == "" || asked.Load() != 1 {
		t.Fatalf("asked %d, %+v", asked.Load(), got)
	}
	for _, after := range []time.Duration{time.Minute, time.Hour, 24 * time.Hour, 6*24*time.Hour + 23*time.Hour} {
		now := saleNow.Add(after)
		if !a.advise(context.Background(), now, "Mac", shortDay(now, true), gateAlways).Suggest {
			t.Fatalf("no banner %v later", after)
		}
	}
	// A restart reads the kept answer rather than asking.
	b := &orderAdapter{hc: srv.Client(), base: srv.URL, dataDir: dir}
	if !b.advise(context.Background(), saleNow.Add(3*24*time.Hour), "Mac", shortDay(saleNow.Add(3*24*time.Hour), true), gateAlways).Suggest {
		t.Fatal("the kept yes was lost on a restart")
	}
	if asked.Load() != 1 {
		t.Fatalf("asked %d times within the week", asked.Load())
	}
	week := saleNow.Add(7 * 24 * time.Hour)
	b.advise(context.Background(), week, "Mac", shortDay(week, true), gateAlways)
	if asked.Load() != 2 {
		t.Fatalf("not asked again after a week: %d", asked.Load())
	}
}

// Off, an unknown answer, or no answer: no banner, and that answer too is
// kept for the week.
func TestNotOnSaleOrUnknownIsNoBanner(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		body   string
	}{
		{"off", http.StatusOK, `{"on_sale":false}`},
		{"not answered yet", http.StatusMethodNotAllowed, `{"error":"method not allowed"}`},
		{"garbled", http.StatusOK, `on sale`},
		{"down", http.StatusBadGateway, ``},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, asked := saleSite(t, c.status, c.body)
			a := &orderAdapter{hc: srv.Client(), base: srv.URL, dataDir: t.TempDir()}
			for _, after := range []time.Duration{0, time.Hour, 5 * 24 * time.Hour} {
				now := saleNow.Add(after)
				if got := a.advise(context.Background(), now, "Mac", shortDay(now, true), gateAlways); got.Suggest {
					t.Fatalf("banner on %s: %+v", c.name, got)
				}
			}
			if asked.Load() != 1 {
				t.Fatalf("asked %d times", asked.Load())
			}
		})
	}
	// Unreachable: no banner either.
	a := &orderAdapter{hc: &http.Client{Timeout: time.Second}, base: "http://127.0.0.1:1", dataDir: t.TempDir()}
	if a.advise(context.Background(), saleNow, "Mac", shortDay(saleNow, true), gateAlways).Suggest {
		t.Fatal("banner with caprock.dev unreachable")
	}
}
