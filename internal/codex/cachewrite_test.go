package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

const writingModel = "gpt-6-sol" // a model whose row prices cache writes

var writtenAt = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

// putWriting is a transcript of one turn that read and wrote the cache.
func (h *harness) putWriting(in, read, written, out int64) {
	h.t.Helper()
	at := writtenAt.Format(time.RFC3339)
	text := fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"id":"w1","timestamp":%q,"cwd":"/Users/dev/proj","originator":"codex_cli_rs"}}
{"timestamp":%q,"type":"turn_context","payload":{"cwd":"/Users/dev/proj","model":%q}}
{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":%d,"cached_input_tokens":%d,"cache_write_input_tokens":%d,"output_tokens":%d,"reasoning_output_tokens":0,"total_tokens":%d}}}}
`, at, at, at, writingModel, at, in, read, written, out, in+out)
	dir := filepath.Join(h.dir, "2026", "12", "20")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rollout-w1.jsonl"), []byte(text), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

// wantUsage holds the one turn, its session and its day to the same tokens
// and to the price of exactly those.
func (h *harness) wantUsage(sid string, want event.TokenDelta) {
	h.t.Helper()
	ctx := context.Background()
	usd, ok := h.in.rec.Table.PriceAt(writingModel, want, writtenAt)
	if !ok || usd <= 0 {
		h.t.Fatal("the model has no price, so this proves nothing")
	}
	var got event.TokenDelta
	var cost, dayCost float64
	var day int64
	if err := h.out.QueryRow(`SELECT tokens_in, tokens_out, cache_read, cache_write, cost_usd FROM events WHERE kind='turn.assistant'`).
		Scan(&got.In, &got.Out, &got.CacheRead, &got.CacheWrite, &cost); err != nil {
		h.t.Fatal(err)
	}
	if err := h.out.QueryRow(`SELECT SUM(tokens_total), SUM(cost_usd) FROM daily_stats`).Scan(&day, &dayCost); err != nil {
		h.t.Fatal(err)
	}
	st, err := store.GetStats(ctx, h.out, sid)
	if err != nil {
		h.t.Fatal(err)
	}
	if got != want {
		h.t.Errorf("the turn: %+v, want %+v", got, want)
	}
	if s := (event.TokenDelta{In: st.TokensIn, Out: st.TokensOut, CacheRead: st.CacheRead, CacheWrite: st.CacheWrite}); s != want {
		h.t.Errorf("the session: %+v, want %+v", s, want)
	}
	if day != want.Total() {
		h.t.Errorf("the day: %d tokens, want %d", day, want.Total())
	}
	for what, c := range map[string]float64{"turn": cost, "session": st.CostUSD, "day": dayCost} {
		if math.Abs(c-usd) > 1e-12 {
			h.t.Errorf("the %s cost %g, want %g", what, c, usd)
		}
	}
}

// OpenAI bills an input token at one rate: uncached, cached or cache write.
// The first case is openai/codex's own (parses_cache_write_token_usage); the
// second is under the 272K tier only while its writes are counted once.
func TestCacheWritesAreCountedOnce(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, read, written, out, fresh int64 }{
		{100, 40, 60, 10, 0},
		{200_000, 20_000, 150_000, 1_000, 30_000},
		{100, 40, 70, 10, 0}, // more than the input holds: never below zero
	} {
		h := newHarness(t)
		h.putWriting(tc.in, tc.read, tc.written, tc.out)
		h.poll()
		h.wantUsage("w1", event.TokenDelta{In: tc.fresh, Out: tc.out, CacheRead: tc.read, CacheWrite: tc.written})
		// And the recount leaves a turn stored right as it is.
		if n, err := RepairCacheWrites(context.Background(), h.in.rec); err != nil || n != 0 {
			t.Fatalf("recounted %d turns stored right, %v", n, err)
		}
		h.wantUsage("w1", event.TokenDelta{In: tc.fresh, Out: tc.out, CacheRead: tc.read, CacheWrite: tc.written})
	}
}

// Turns stored before the fix, whose input still holds what they wrote, are
// recounted once: the turn, its session and its day.
func TestStoredCacheWritesAreRecounted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, tc := range []struct {
		name         string
		stored, want event.TokenDelta
	}{
		{"all of it written", event.TokenDelta{In: 60, Out: 10, CacheRead: 40, CacheWrite: 60}, event.TokenDelta{Out: 10, CacheRead: 40, CacheWrite: 60}},
		{"over the tier by the mistake alone", event.TokenDelta{In: 180_000, Out: 1_000, CacheRead: 20_000, CacheWrite: 150_000},
			event.TokenDelta{In: 30_000, Out: 1_000, CacheRead: 20_000, CacheWrite: 150_000}},
		{"nothing written", event.TokenDelta{In: 60, Out: 10, CacheRead: 40}, event.TokenDelta{In: 60, Out: 10, CacheRead: 40}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			payload, err := json.Marshal(map[string]any{"model": writingModel, "cwd": "/Users/dev/proj"})
			if err != nil {
				t.Fatal(err)
			}
			ev := &event.Event{SessionID: "old", Source: event.SourceCodex, Kind: event.KindTurnAssistant, Key: "L3:turn",
				Model: writingModel, Ts: writtenAt, Tokens: &tc.stored, Payload: payload}
			if _, err := h.in.rec.Record(ctx, ev, rollup.SessionInfo{Agent: Agent, Cwd: "/Users/dev/proj"}); err != nil {
				t.Fatal(err)
			}
			n := 1
			if tc.stored == tc.want {
				n = 0
			}
			for _, wantN := range []int{n, 0} { // the second run finds it done
				if got, err := RepairCacheWrites(ctx, h.in.rec); err != nil || got != wantN {
					t.Fatalf("recounted %d, %v; want %d", got, err, wantN)
				}
				h.wantUsage("old", tc.want)
			}
		})
	}
}
