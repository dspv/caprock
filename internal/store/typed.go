package store

import (
	"context"
	"strings"
	"time"
)

// TypedMessage is a message the daemon typed into a session's prompt that no
// recorded prompt has carried yet (migration 0106; 03-contracts.md § Queued
// messages, `typed`). The JSON is the queue's: {id, text, at}.
type TypedMessage struct {
	ID   int64     `json:"id"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// SessionID is the session it was typed into; not sent, the queue is
	// already that session's.
	SessionID string `json:"-"`
	// UnrecordedAt is when the turn it waited in had ended without a
	// prompt carrying it (zero while it waits): the queue lists it as
	// `unrecorded`, not `typed`.
	UnrecordedAt time.Time `json:"-"`
}

const typedCols = `id, session_id, text, typed_at, unrecorded_at`

// AddTyped keeps a message just typed into a session's prompt and returns it
// with its id, which stays the same across a restart of the daemon.
func AddTyped(ctx context.Context, q Querier, sessionID, text string, at time.Time) (TypedMessage, error) {
	res, err := q.ExecContext(ctx, `INSERT INTO typed_messages (session_id, text, typed_at) VALUES (?, ?, ?)`, sessionID, text, at.UnixMilli())
	if err != nil {
		return TypedMessage{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return TypedMessage{}, err
	}
	return TypedMessage{ID: id, SessionID: sessionID, Text: text, At: time.UnixMilli(at.UnixMilli()).UTC()}, nil
}

// ListTyped returns a session's typed messages, waiting and unrecorded,
// oldest first.
func ListTyped(ctx context.Context, q Querier, sessionID string) ([]TypedMessage, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+typedCols+` FROM typed_messages WHERE session_id = ? ORDER BY id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TypedMessage{}
	for rows.Next() {
		var m TypedMessage
		var at, un int64
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Text, &at, &un); err != nil {
			return nil, err
		}
		m.At = time.UnixMilli(at).UTC()
		if un > 0 {
			m.UnrecordedAt = time.UnixMilli(un).UTC()
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// TypedSessions returns every session that has a typed message kept.
func TypedSessions(ctx context.Context, q Querier) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT session_id FROM typed_messages ORDER BY session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DeleteTyped drops these typed messages of a session and says how many went.
func DeleteTyped(ctx context.Context, q Querier, sessionID string, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	args := make([]any, 0, len(ids)+1)
	args = append(args, sessionID)
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := q.ExecContext(ctx, `DELETE FROM typed_messages WHERE session_id = ? AND id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)`, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteSessionTyped drops every typed message of a session (it ended, or a
// /clear replaced it) and says how many went.
func DeleteSessionTyped(ctx context.Context, q Querier, sessionID string) (int64, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM typed_messages WHERE session_id = ?`, sessionID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MarkTypedUnrecorded marks these waiting typed messages of a session as
// unrecorded since now and says how many changed.
func MarkTypedUnrecorded(ctx context.Context, q Querier, sessionID string, ids []int64, now time.Time) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	args := make([]any, 0, len(ids)+2)
	args = append(args, now.UnixMilli(), sessionID)
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := q.ExecContext(ctx, `UPDATE typed_messages SET unrecorded_at = ? WHERE session_id = ? AND unrecorded_at = 0 AND id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)`, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneTyped deletes the typed messages typed before cutoff, and says how
// many.
func PruneTyped(ctx context.Context, q Querier, cutoff time.Time) (int64, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM typed_messages WHERE typed_at < ?`, cutoff.UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
