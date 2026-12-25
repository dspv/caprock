package store

import (
	"context"
	"time"
)

// LiveShareLogKeep is how long a line of the live links' log is kept.
const LiveShareLogKeep = 90 * 24 * time.Hour

// LiveShareEntry is one row of live_share_log (migration 0120).
type LiveShareEntry struct {
	ID        int64  `json:"id"`
	Ts        int64  `json:"ts"`
	ShareID   string `json:"share_id"`
	SessionID string `json:"session_id"`
	Actor     string `json:"actor"` // "" is the owner
	Member    string `json:"member,omitempty"`
	Action    string `json:"action"`
	Target    string `json:"target,omitempty"`
	Text      string `json:"text,omitempty"`
}

// AddLiveShareEntry writes one line and drops those past LiveShareLogKeep.
func AddLiveShareEntry(ctx context.Context, q Querier, e LiveShareEntry) error {
	if _, err := q.ExecContext(ctx, `INSERT INTO live_share_log (ts, share_id, session_id, actor, member, action, target, text)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, e.Ts, e.ShareID, e.SessionID, e.Actor, e.Member, e.Action, e.Target, e.Text); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `DELETE FROM live_share_log WHERE ts < ?`, e.Ts-LiveShareLogKeep.Milliseconds())
	return err
}

// LiveShareLog is a session's newest n lines, newest first.
func LiveShareLog(ctx context.Context, q Querier, session string, n int) ([]LiveShareEntry, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, ts, share_id, session_id, actor, member, action, target, text
		FROM live_share_log WHERE session_id = ? ORDER BY id DESC LIMIT ?`, session, n)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []LiveShareEntry{}
	for rows.Next() {
		var e LiveShareEntry
		if err := rows.Scan(&e.ID, &e.Ts, &e.ShareID, &e.SessionID, &e.Actor, &e.Member, &e.Action, &e.Target, &e.Text); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
