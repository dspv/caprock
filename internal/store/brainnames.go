package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// Second Brain's names backfill (ADR-112, amended 2026-11-29): the memories
// kept before entity extraction (migration 0099) are read again, in batches
// of their titles and summaries, for the people, products, companies,
// projects and services they name (internal/brain, names.go). Migration
// 0100 recorded how far that reaches (meta brain_names_upto, the newest
// memory then); a batch is a brain_runs row with session_id
// BrainNamesSession, from_event_id and through_event_id the first and last
// memory id it covered, nodes the entities it named, and its tokens counted
// like a read's. The cursor is the highest through_event_id of a batch that
// did not fail, as the re-tag's is.

// BrainNamesSession is the brain_runs.session_id of a names batch. No
// session has it.
const BrainNamesSession = "caprock:names"

// metaBrainNamesUpto is the meta key migration 0100 wrote.
const metaBrainNamesUpto = "brain_names_upto"

// brainNamesWhere is a memory the backfill reads: a memory (not an entity,
// not an imported note) up to the reach, with no mentions edge yet — one
// that has one was read with entity extraction already.
const brainNamesWhere = `n.kind IN ('idea','decision','finding','question') AND n.id > ? AND n.id <= ?
	AND NOT EXISTS (SELECT 1 FROM brain_edges m WHERE m.src = n.id AND m.kind = 'mentions')`

// BrainNamesUpto is the newest memory id the backfill reaches; 0 when there
// is nothing to backfill.
func BrainNamesUpto(ctx context.Context, q Querier) (int64, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT v FROM meta WHERE k = ?`, metaBrainNamesUpto).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n, nil
}

// BrainNamesCursor is the highest memory id a names batch went through
// without failing (answered, or given up): the backfill goes on above it.
func BrainNamesCursor(ctx context.Context, q Querier) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(through_event_id), 0) FROM brain_runs
		WHERE session_id = ? AND status != 'failed'`, BrainNamesSession).Scan(&n)
	return n, err
}

// BrainNamesBatch returns the memories the backfill reads next above a
// memory id, lowest id first, at most limit.
func BrainNamesBatch(ctx context.Context, q Querier, after, upto int64, limit int) ([]BrainNode, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE `+brainNamesWhere+` ORDER BY n.id LIMIT ?`, after, upto, limit)
	if err != nil {
		return nil, err
	}
	return scanBrainRows(rows)
}

// BrainNamesProgress is the backfill's progress: Total the memories in its
// reach that exist now, Done those it has no more to do for (read, or read
// with entity extraction already), Found the entities its batches named.
type BrainNamesProgress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
	Found int `json:"found"`
}

// BrainNamesProgressOf counts the backfill's progress up to a reach.
func BrainNamesProgressOf(ctx context.Context, q Querier, upto int64) (BrainNamesProgress, error) {
	var p BrainNamesProgress
	cur, err := BrainNamesCursor(ctx, q)
	if err != nil {
		return p, err
	}
	var left int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes n WHERE `+brainNamesWhere, cur, upto).Scan(&left); err != nil {
		return p, err
	}
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes
		WHERE kind IN ('idea','decision','finding','question') AND id <= ?`, upto).Scan(&p.Total); err != nil {
		return p, err
	}
	p.Done = max(0, p.Total-left)
	err = q.QueryRowContext(ctx, `SELECT COALESCE(SUM(nodes), 0) FROM brain_runs
		WHERE session_id = ? AND status = 'ok'`, BrainNamesSession).Scan(&p.Found)
	return p, err
}

// BrainLiveSpendMax is the most the reads of sessions — no re-tag or names
// batch — spent in any one of the last `days` spans of 24 hours back from
// now: tokens, and calls whose agent reported none. A batch that runs
// tonight keeps this much of the daily limit free for tomorrow's reads.
func BrainLiveSpendMax(ctx context.Context, q Querier, now int64, days int) (tokens int64, reads int, err error) {
	const day = int64(24 * 60 * 60 * 1000)
	err = q.QueryRowContext(ctx, `SELECT COALESCE(MAX(t), 0), COALESCE(MAX(c), 0) FROM (
		SELECT (? - finished_at) / ? AS b, SUM(tokens_in + tokens_out) AS t, SUM(no_usage = 1 AND status != 'skipped') AS c
		FROM brain_runs WHERE finished_at > ? AND session_id NOT IN (?, ?) GROUP BY b)`,
		now, day, now-int64(days)*day, BrainRetagSession, BrainNamesSession).Scan(&tokens, &reads)
	return tokens, reads, err
}

// LastSessionActivity is when any session last did something, unix ms; 0
// with none.
func LastSessionActivity(ctx context.Context, q Querier) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(last_event_at), 0) FROM sessions`).Scan(&n)
	return n, err
}
