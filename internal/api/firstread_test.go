package api

import (
	"context"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// The totals are warmed before the first read of a computer's sessions has
// stored anything. Once it has, and says so (ForgetAnswers), the first ask
// has them: a new user's Cost screen said "nothing measured in this range"
// for half a minute over sessions already read (2026-12-26).
func TestTotalsWarmedEmptyAreCountedAgainAfterTheFirstRead(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.api.Warm(ctx)
	c := 2.0
	ev := event.Event{SessionID: "s", Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Ts: e.now.Add(-48 * time.Hour),
		Key: "k", Model: "claude-opus-5", CostUSD: &c, Tokens: &event.TokenDelta{In: 10, Out: 20}}
	if _, err := e.rec.Record(ctx, &ev, rollup.SessionInfo{}); err != nil {
		t.Fatal(err)
	}
	ask := func() (sum, hist float64) {
		var s store.Summary
		if code := e.get(t, "/v1/stats/summary?range=all", &s); code != 200 {
			t.Fatalf("summary: status %d", code)
		}
		var h struct {
			Totals struct {
				CostUSD float64 `json:"cost_usd"`
			} `json:"totals"`
		}
		if code := e.get(t, "/v1/history?range=all", &h); code != 200 {
			t.Fatalf("history: status %d", code)
		}
		return s.CostUSD, h.Totals.CostUSD
	}
	e.api.ForgetAnswers()
	// The slower baselines too: the 30-day usual is otherwise kept for
	// minutes, and handed back for a day after.
	for name, cache := range map[string]*answerCache{"usual": e.api.usual, "trends": e.api.trends} {
		cache.mu.Lock()
		n := len(cache.m)
		cache.mu.Unlock()
		if n != 0 {
			t.Errorf("%s kept %d answers counted before the read", name, n)
		}
	}
	if s, h := ask(); s <= 0 || h != s {
		t.Fatalf("after the first read: summary $%v, history $%v", s, h)
	}
}
