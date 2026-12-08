package store

import "context"

// The Jarvis brief and Handled for you (.ai/03-contracts.md § Jarvis): what
// ended, what Caprock ended on its own and what the day before cost, read
// from what is already recorded.

// EndedSession is one session that ended in a window.
type EndedSession struct {
	SessionID string
	Project   string
	Agent     string
	// Name, Title and Prompt describe it, as the session list does.
	Name   string
	Title  string
	Prompt string
	// LastEventAt is when it ended, as near as the events say (unix ms).
	LastEventAt int64
	ExitCode    int
	// LimitHitAt is set when it ended refused at a plan's usage limit.
	LimitHitAt int64
	// IdleEndedAt is set when Caprock ended it for sitting idle with no tab.
	IdleEndedAt    int64
	IdleEndedAfter int64
}

// Errored says it exited with an error code (1 to 127); 128 and over, or
// -1, is a signal — a stop someone asked for — as the Morning summary counts.
func (e EndedSession) Errored() bool { return e.ExitCode >= 1 && e.ExitCode <= 127 }

// EndedSince is the sessions that ended with their last event in [fromMs,
// toMs) and did work on or after fromDay (a local date, daily_sessions.day),
// newest first, at most limit. Chats are left out, as FinishedSince leaves
// them: the day range on daily_sessions' key leads, so the statement never
// reads all of sessions or of events.
func EndedSince(ctx context.Context, q Querier, fromDay string, fromMs, toMs int64, limit int) ([]EndedSession, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.session_id, COALESCE(s.project, ''), COALESCE(s.agent, 'claude'), COALESCE(s.name, ''),
		COALESCE(s.title, ''), COALESCE(s.prompt, ''), COALESCE(s.last_event_at, 0), COALESCE(s.exit_code, 0),
		COALESCE(s.limit_hit_at, 0), COALESCE(s.idle_ended_at, 0), COALESCE(s.idle_ended_after, 0)
		FROM (SELECT DISTINCT session_id FROM daily_sessions WHERE day >= ?) d
		JOIN sessions s ON s.session_id = d.session_id
		WHERE s.status = 'ended' AND s.last_event_at >= ? AND s.last_event_at < ? AND COALESCE(s.chat, 0) = 0
		ORDER BY s.last_event_at DESC LIMIT ?`,
		fromDay, fromMs, toMs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EndedSession
	for rows.Next() {
		e, err := scanEnded(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// IdleEndedSince is the sessions Caprock ended on its own for sitting idle
// with no tab (migration 0067) at or after fromMs, newest first, at most
// limit. A scan of sessions, which holds one row per session ever recorded:
// measured on a copy of the owner's database in the Jarvis contract.
func IdleEndedSince(ctx context.Context, q Querier, fromMs int64, limit int) ([]EndedSession, error) {
	rows, err := q.QueryContext(ctx, `SELECT session_id, COALESCE(project, ''), COALESCE(agent, 'claude'), COALESCE(name, ''),
		COALESCE(title, ''), COALESCE(prompt, ''), COALESCE(last_event_at, 0), COALESCE(exit_code, 0),
		COALESCE(limit_hit_at, 0), idle_ended_at, idle_ended_after
		FROM sessions WHERE idle_ended_at >= ? ORDER BY idle_ended_at DESC LIMIT ?`, fromMs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EndedSession
	for rows.Next() {
		e, err := scanEnded(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// scanEnded reads one row of the columns both reads select, in order.
func scanEnded(row interface{ Scan(dest ...any) error }) (EndedSession, error) {
	var e EndedSession
	err := row.Scan(&e.SessionID, &e.Project, &e.Agent, &e.Name, &e.Title, &e.Prompt, &e.LastEventAt, &e.ExitCode,
		&e.LimitHitAt, &e.IdleEndedAt, &e.IdleEndedAfter)
	return e, err
}

// SpendBetween is every session's priced cost in [fromMs, toMs), internal
// model work left out: DaySpend's range scan over idx_events_ts_cover, closed
// at both ends (yesterday's spend for the Jarvis brief).
func SpendBetween(ctx context.Context, q Querier, fromMs, toMs int64) (usd float64, err error) {
	err = q.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(cost_usd), 0) FROM events INDEXED BY idx_events_ts_cover WHERE ts >= ? AND ts < ?`+nonInternalEvent,
		fromMs, toMs).Scan(&usd)
	return usd, err
}
