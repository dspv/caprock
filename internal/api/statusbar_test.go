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
	// Titled, and known by its first prompt alone: only the title may show.
	title := "Release notes"
	if err := store.UpsertSession(ctx, e.st.DB(), "titled", store.SessionPatch{Cwd: t.TempDir(), Title: title}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"asks", "titled"} {
		for _, ev := range []event.Event{
			{Kind: event.KindTurnUser, Key: "prompt:" + id, Ts: e.now.Add(-3 * time.Minute), Payload: json.RawMessage(`{"prompt":"Push the secret branch to the customer"}`)},
			{Kind: event.KindAgentStop, Key: "stop:" + id, Ts: e.now.Add(time.Duration(i-2) * time.Minute), Payload: json.RawMessage(`{"last_assistant_message":"Should I push the secret branch?"}`)},
		} {
			ev.SessionID, ev.Source = id, event.SourceHook
			if _, err := store.InsertEvent(ctx, e.st.DB(), &ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The prompt does name it elsewhere, so an empty title below is the rule.
	var det SessionDetail
	if code := e.get(t, "/v1/sessions/asks", &det); code != 200 || det.DescriptionSource != DescriptionPrompt {
		t.Fatalf("detail: %d %q (%s)", code, det.Description, det.DescriptionSource)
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
	titles := map[string]string{}
	for _, w := range got.Waiting {
		if w.Reason != "asks" {
			t.Fatalf("reason: %+v", w)
		}
		titles[w.SessionID] = w.Title
	}
	if len(titles) != 2 || titles["asks"] != "" || titles["titled"] != title {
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
