package store

import (
	"context"
	"sync/atomic"
)

// WeekProgress is how far a Week's count has got, for a screen that waits for
// it. The payload readers are nearly all of a long wait, so what is counted is
// the tool calls they read: Total once each reader has asked an index how many
// it will read, Done as they are read. Safe for concurrent use; nil counts
// nothing.
type WeekProgress struct {
	total, done atomic.Int64
	// asked counts the readers that said how many they read, of readers.
	asked, readers atomic.Int32
}

// Read is the calls read so far and all there are to read; total is 0 until
// every reader has said its share, so a bar never runs backwards.
func (p *WeekProgress) Read() (done, total int64) {
	if p == nil || p.readers.Load() == 0 || p.asked.Load() < p.readers.Load() {
		return 0, 0
	}
	total = p.total.Load()
	return min(p.done.Load(), total), total
}

func (p *WeekProgress) expect(readers int32) {
	if p != nil {
		p.readers.Store(readers)
	}
}

func (p *WeekProgress) step() {
	if p != nil {
		p.done.Add(1)
	}
}

// plan adds one reader's share: the calls of kind in the window its clause on
// the tool keeps, counted from one covering index.
func (p *WeekProgress) plan(ctx context.Context, q Querier, kind, tools string, from, to int64) error {
	if p == nil {
		return nil
	}
	var n int64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM events INDEXED BY idx_events_tool_dist
		WHERE kind = ? AND ts >= ? AND ts < ? AND internal = 0 AND COALESCE(tool,'') `+tools, kind, from, to).Scan(&n); err != nil {
		return err
	}
	p.total.Add(n)
	p.asked.Add(1)
	return nil
}
