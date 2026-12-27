package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// The status bar's answer: who waits, the plan windows and today's cost, each
// equal to what the screen it comes from says, and none of the words said.
func TestStatusBarAnswer(t *testing.T) {
	ctx := context.Background()
	var raw map[string]json.RawMessage
	if code := newEnv(t).get(t, "/v1/status-bar", &raw); code != 200 || string(raw["waiting"]) != "[]" || raw["claude"] != nil || raw["codex"] != nil {
		t.Fatalf("empty: %d %v", code, raw)
	}

	e := newEnv(t)
	e.seed(t, t.TempDir())
	if err := store.UpsertSession(ctx, e.st.DB(), "asks", store.SessionPatch{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []event.Event{
		{Kind: event.KindTurnUser, Ts: e.now.Add(-3 * time.Minute)},
		{Kind: event.KindAgentStop, Ts: e.now.Add(-2 * time.Minute), Payload: json.RawMessage(`{"last_assistant_message":"Should I push the secret branch?"}`)},
	} {
		ev.SessionID, ev.Source = "asks", event.SourceHook
		if _, err := store.InsertEvent(ctx, e.st.DB(), &ev); err != nil {
			t.Fatal(err)
		}
	}
	err := e.st.WithTx(ctx, func(q store.Querier) error {
		_, err := store.ReplaceRateLimits(ctx, q, store.CodexRateLimitPrefix, "codex-s", []store.RateLimitSnapshot{
			{Window: "seven_day", Ts: 1790000000000, UsedPercentage: 5, ResetsAt: 1791067416},
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	var got StatusBarAnswer
	if code := e.get(t, "/v1/status-bar", &got); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(got.Waiting) != 1 || got.Waiting[0].SessionID != "asks" || got.Waiting[0].Reason != "asks" {
		t.Fatalf("waiting: %+v", got.Waiting)
	}
	if got.Claude != nil || got.Codex == nil || got.Codex.SevenDay == nil || got.Codex.SevenDay.UsedPercentage != 5 {
		t.Fatalf("limits: %+v %+v", got.Claude, got.Codex)
	}
	var sum SummaryResponse
	if code := e.get(t, "/v1/stats/summary?range=today", &sum); code != 200 || got.TodayUSD <= 0 || got.TodayUSD != sum.CostUSD {
		t.Fatalf("today: %d %v, the summary says %v", code, got.TodayUSD, sum.CostUSD)
	}
	if got.Version != "test" {
		t.Fatalf("version %q", got.Version)
	}
}
