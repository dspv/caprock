package gemini

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// A turn as Gemini CLI reports one that read most of its prompt from cache
// and thought before it answered. input_token_count is the whole prompt, the
// cached part in it; output_token_count leaves the thoughts out; and
// total_token_count is input + output + thoughts + tool.
const cachedTurn = `{
  "_body": "",
  "attributes": {
    "event.name": "gemini_cli.api_response",
    "session.id": "s1",
    "model": "gemini-3.5-flash-lite",
    "event.timestamp": "2026-12-20T10:00:00.000Z",
    "input_token_count": 10000,
    "cached_content_token_count": 8000,
    "output_token_count": 50,
    "thoughts_token_count": 300,
    "tool_token_count": 7,
    "total_token_count": 10357
  }
}`

var cachedTurnTokens = event.TokenDelta{In: 2007, CacheRead: 8000, Out: 350}

// figures is what a session's row, its day and its one turn say was used.
func figures(t *testing.T, st *store.Store, sid string) (stats store.Stats, dayTokens int64, dayCost float64, turn event.TokenDelta, turnCost float64) {
	t.Helper()
	ctx := context.Background()
	stats, err := store.GetStats(ctx, st.DB(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().QueryRowContext(ctx, `SELECT SUM(tokens_total), SUM(cost_usd) FROM daily_stats`).Scan(&dayTokens, &dayCost); err != nil {
		t.Fatal(err)
	}
	if err := st.DB().QueryRowContext(ctx, `SELECT tokens_in, tokens_out, cache_read, COALESCE(cost_usd,-1) FROM events WHERE kind = 'turn.assistant'`).
		Scan(&turn.In, &turn.Out, &turn.CacheRead, &turnCost); err != nil {
		t.Fatal(err)
	}
	return stats, dayTokens, dayCost, turn, turnCost
}

func wantFigures(t *testing.T, g *Ingester, st *store.Store, sid string, want event.TokenDelta) {
	t.Helper()
	stats, dayTokens, dayCost, turn, turnCost := figures(t, st, sid)
	usd, ok := g.rec.Table.PriceAt("gemini-3.5-flash-lite", want, time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC))
	if !ok || usd <= 0 {
		t.Fatal("the model has no price, so this proves nothing")
	}
	if turn != want {
		t.Errorf("the turn: %+v, want %+v", turn, want)
	}
	if stats.TokensIn != want.In || stats.TokensOut != want.Out || stats.CacheRead != want.CacheRead {
		t.Errorf("the session: %+v, want %+v", stats, want)
	}
	if dayTokens != want.Total() {
		t.Errorf("the day: %d tokens, want %d", dayTokens, want.Total())
	}
	for what, got := range map[string]float64{"turn": turnCost, "session": stats.CostUSD, "day": dayCost} {
		if math.Abs(got-usd) > 1e-12 {
			t.Errorf("the %s cost %g, want %g", what, got, usd)
		}
	}
}

// The cached part was counted twice, once at the full input price, and the
// thoughts, which Google bills as output, not at all.
func TestCachedAndThoughtTokensAreCountedOnce(t *testing.T) {
	g, st, dir := newIngester(t)
	writeTelemetry(t, dir, "s1", cachedTurn)
	if _, err := g.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	wantFigures(t, g, st, "s1", cachedTurnTokens)
}

// Turns stored before the fix are recounted from what they kept: the turn,
// its session and its day, once, and a turn stored right stays as it is.
func TestStoredTurnsAreRecounted(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, key string
		payload   map[string]any
		stored    event.TokenDelta
		want      event.TokenDelta
	}{
		{"a CLI turn", "otel:1",
			map[string]any{"input_token_count": 10000, "cached_content_token_count": 8000, "output_token_count": 50, "thoughts_token_count": 300, "tool_token_count": 7},
			event.TokenDelta{In: 10000, CacheRead: 8000, Out: 50}, cachedTurnTokens},
		{"a turn of the Gemini screen", "gem-ans:1", map[string]any{"text": "hi", "thoughts_tokens": 300},
			event.TokenDelta{In: 10000, CacheRead: 8000, Out: 350}, event.TokenDelta{In: 2000, CacheRead: 8000, Out: 350}},
		{"one counted right", "gem-ans:1", map[string]any{"text": "hi", "prompt_tokens": 10000, "cached_tokens": 8000},
			event.TokenDelta{In: 2000, CacheRead: 8000, Out: 350}, event.TokenDelta{In: 2000, CacheRead: 8000, Out: 350}},
		{"one that kept no counts", "otel:1", map[string]any{},
			event.TokenDelta{In: 10000, CacheRead: 8000, Out: 50}, event.TokenDelta{In: 10000, CacheRead: 8000, Out: 50}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, st, _ := newIngester(t)
			g.rec.Location = time.UTC
			payload, err := json.Marshal(tc.payload)
			if err != nil {
				t.Fatal(err)
			}
			ev := &event.Event{SessionID: "s1", Source: event.SourceGemini, Kind: event.KindTurnAssistant, Key: tc.key, Model: "gemini-3.5-flash-lite",
				Ts: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), Tokens: &tc.stored, Payload: payload}
			if _, err := g.rec.Record(ctx, ev, rollup.SessionInfo{Agent: Agent, Cwd: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
			want := 1
			if tc.stored == tc.want {
				want = 0
			}
			for _, wantN := range []int{want, 0} { // the second run finds it done
				if n, err := RepairTokens(ctx, g.rec); err != nil || n != wantN {
					t.Fatalf("recounted %d, %v; want %d", n, err, wantN)
				}
				wantFigures(t, g, st, "s1", tc.want)
			}
		})
	}
}

func TestAnAnswersTokens(t *testing.T) {
	u := Usage{PromptTokens: 12, OutputTokens: 5, CachedTokens: 8, ThoughtsTokens: 3, TotalTokens: 20}
	if got := u.Tokens(); got != (event.TokenDelta{In: 4, CacheRead: 8, Out: 8}) || got.Total() != u.TotalTokens {
		t.Errorf("%+v", got)
	}
	// More cached than prompt is no count at all; it must not go below zero.
	if got := (Usage{PromptTokens: 5, CachedTokens: 9}).Tokens(); got != (event.TokenDelta{CacheRead: 5}) {
		t.Errorf("%+v", got)
	}
}
