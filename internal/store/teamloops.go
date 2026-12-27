package store

import (
	"context"
	"sort"
	"strconv"
	"time"
)

// LoopEpisode is one loop in one session: k or more calls of one signature,
// each within the window of the one before — the rule weekLoop and the live
// detector use. Tool is the tool's name; the input is never returned.
type LoopEpisode struct {
	Tool    string
	Calls   int
	FirstMs int64
	LastMs  int64
}

// SessionLoops replays the loop rule over one session's tool calls in
// [fromMs, toMs), for Caprock Teams' report (ADR-120): the live alerts live
// only in the daemon's memory, and a report must be rebuildable from the
// database alone so `caprock team preview` shows what is sent.
func SessionLoops(ctx context.Context, q Querier, sid int64, fromMs, toMs int64, k int, win time.Duration) ([]LoopEpisode, error) {
	if k <= 0 {
		k = 5
	}
	if win <= 0 {
		win = 3 * time.Minute
	}
	scan, err := scanLoopSeries(ctx, q, fromMs, toMs, " AND e.sid = "+strconv.FormatInt(sid, 10), nil)
	if err != nil {
		return nil, err
	}
	winMs := win.Milliseconds()
	var out []LoopEpisode
	for _, key := range scan.order {
		s := scan.series[key]
		sort.SliceStable(s.hits, func(i, j int) bool { return s.hits[i].ts < s.hits[j].ts })
		var hits []loopHit
		seenMsg := map[string]bool{}
		for _, h := range s.hits {
			if h.msg != "" {
				if seenMsg[h.msg] {
					continue
				}
				seenMsg[h.msg] = true
			}
			hits = append(hits, h)
		}
		for start := 0; start < len(hits); {
			end := start + 1
			for end < len(hits) && hits[end].ts-hits[end-1].ts <= winMs {
				end++
			}
			ep := hits[start:end]
			if len(ep) >= k && maxInWindow(ep, winMs, func(h loopHit) int64 { return h.ts }) >= k {
				out = append(out, LoopEpisode{Tool: s.tool, Calls: len(ep), FirstMs: ep[0].ts, LastMs: ep[len(ep)-1].ts})
			}
			start = end
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FirstMs < out[j].FirstMs })
	return out, nil
}
