package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// tokens turns Google's counts into Caprock's, each token once and at the
// price it is billed at. Read 2026-12-26 from
// https://ai.google.dev/api/generate-content.md.txt (UsageMetadata) and the
// pricing page:
//
//   - promptTokenCount is the whole prompt: "this includes the number of
//     tokens in the cached content". TokenDelta.In is the part paid at the
//     input price, so the cached part comes out, as Gemini CLI takes it out
//     before it shows "input" (telemetry/uiTelemetry.ts).
//   - thoughtsTokenCount stands beside candidatesTokenCount, not inside it
//     (the total is "prompt + tool-use prompt + thoughts + response
//     candidates"), and is billed as output ("Output price (including
//     thinking tokens)").
//   - toolUsePromptTokenCount is likewise beside the prompt, and counts as
//     input (url-context: "as part of the input tokens").
//
// Google reports no cache-write figure, so that stays zero rather than being
// invented.
func tokens(prompt, cached, candidates, thoughts, tool int64) event.TokenDelta {
	cached = min(cached, prompt)
	return event.TokenDelta{In: prompt - cached + tool, CacheRead: cached, Out: candidates + thoughts}
}

// Tokens is what the answer used.
func (u Usage) Tokens() event.TokenDelta {
	return tokens(u.PromptTokens, u.CachedTokens, u.OutputTokens, u.ThoughtsTokens, 0)
}

// Tokens is what an api_response used, zero for any other event.
func (e TelemetryEvent) Tokens() event.TokenDelta {
	return tokens(int64(e.TokensIn), int64(e.CacheRead), int64(e.TokensOut), int64(e.Thoughts), int64(e.ToolTokens))
}

// RepairTokens recounts the turns stored before tokens was the rule: the
// cached part of a prompt was counted in both columns, and a Gemini CLI turn's
// thoughts in neither. Every turn's payload holds what Google reported, so the
// answer is in the database: a CLI turn keeps the whole telemetry record, and
// one of the Gemini screen the prompt and the cached part it was stored with.
//
// The turn, its session and its day move by the same difference in one
// transaction, and the cost is that of the table's row in force when the turn
// ran. Run once (store.MetaGeminiTokensRepaired).
func RepairTokens(ctx context.Context, r *rollup.Recorder) (repaired int, err error) {
	if done, _ := r.Store.GetMeta(ctx, store.MetaGeminiTokensRepaired); done == "1" {
		return 0, nil
	}
	loc := r.Location
	if loc == nil {
		loc = time.Local
	}
	type turn struct {
		id, ts                       int64
		session, key, model, project string
		cwd, payload                 string
		internal                     bool
		tokens                       event.TokenDelta
		cost                         *float64
	}
	err = r.Store.WithTx(ctx, func(q store.Querier) error {
		// The marker first, which also takes the write lock (as
		// rollup.RepairForkedTurns).
		if _, err := q.ExecContext(ctx, `INSERT INTO meta(k, v) VALUES(?, '1') ON CONFLICT(k) DO UPDATE SET v = excluded.v`, store.MetaGeminiTokensRepaired); err != nil {
			return err
		}
		rows, err := q.QueryContext(ctx, `
			SELECT e.id, e.ts, s.session_id, COALESCE(e.key,''), COALESCE(e.model,''), COALESCE(s.project,''), COALESCE(s.cwd,''),
			       `+store.ZPayloadE+`, e.internal, COALESCE(e.tokens_in,0), COALESCE(e.tokens_out,0), COALESCE(e.cache_read,0), e.cost_usd
			FROM sessions s JOIN events e INDEXED BY idx_events_session_ts ON e.sid = s.sid
			WHERE s.agent = ? AND e.kind = 'turn.assistant' AND e.source = ?`, Agent, string(event.SourceGemini))
		if err != nil {
			return err
		}
		defer rows.Close()
		var turns []turn
		for rows.Next() {
			var t turn
			var internal int
			if err := rows.Scan(&t.id, &t.ts, &t.session, &t.key, &t.model, &t.project, &t.cwd,
				&t.payload, &internal, &t.tokens.In, &t.tokens.Out, &t.tokens.CacheRead, &t.cost); err != nil {
				return err
			}
			t.internal = internal == 1
			turns = append(turns, t)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		_ = rows.Close()
		for _, t := range turns {
			want, ok := recount(t.key, t.payload, t.tokens)
			if !ok || want == t.tokens {
				continue
			}
			var usd, was float64
			cost := t.cost
			if t.cost != nil {
				usd, was = *t.cost, *t.cost
				if r.Table != nil {
					if v, ok := r.Table.PriceAt(t.model, want, time.UnixMilli(t.ts)); ok {
						usd, cost = v, &v
					}
				}
			}
			if _, err := q.ExecContext(ctx, `UPDATE events SET tokens_in = ?, tokens_out = ?, cache_read = ?, cost_usd = ? WHERE id = ?`,
				want.In, want.Out, want.CacheRead, cost, t.id); err != nil {
				return err
			}
			repaired++
			if t.internal {
				continue // added nothing to the rollups
			}
			if _, err := store.AddStats(ctx, q, store.Stats{
				SessionID: t.session,
				TokensIn:  want.In - t.tokens.In, TokensOut: want.Out - t.tokens.Out,
				CacheRead: want.CacheRead - t.tokens.CacheRead, CostUSD: usd - was,
			}); err != nil {
				return err
			}
			// UPDATE, never AddDaily: a difference is not a day's row of its
			// own. The day is filed under the project the turn's folder
			// resolved to, else the session's.
			day := time.UnixMilli(t.ts).In(loc).Format("2006-01-02")
			for _, p := range []string{store.ProjectFromCwd(t.cwd), t.project} {
				if p == "" {
					continue
				}
				res, err := q.ExecContext(ctx, `UPDATE daily_stats SET tokens_total = tokens_total + ?, cost_usd = cost_usd + ?
					WHERE day = ? AND project = ? AND model = ?`, want.Total()-t.tokens.Total(), usd-was, day, p, t.model)
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n > 0 {
					break
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("recount gemini tokens: %w", err)
	}
	if r.Log != nil && repaired > 0 {
		r.Log.Info("recounted Gemini turns whose cached tokens were counted twice", "component", "gemini", "turns", repaired)
	}
	return repaired, nil
}

// recount is what a stored turn used, from what it kept of Google's own
// counts; ok is false when it kept none.
func recount(key, payload string, stored event.TokenDelta) (event.TokenDelta, bool) {
	var raw map[string]any
	if json.Unmarshal([]byte(payload), &raw) != nil {
		return stored, false
	}
	if strings.HasPrefix(key, "otel:") {
		if _, ok := raw["input_token_count"]; !ok {
			return stored, false
		}
		return usageOf(raw).Tokens(), true
	}
	if _, ok := raw["prompt_tokens"]; ok || !strings.HasPrefix(key, "gem-ans:") {
		return stored, false // counted right when it was stored
	}
	return tokens(stored.In, stored.CacheRead, stored.Out, 0, 0), true // its thoughts were in the output
}
