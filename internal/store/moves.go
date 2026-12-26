package store

import (
	"context"
	"database/sql"
	"errors"
)

// SessionMove is where a session went on: another of the owner's computers
// (ADR-137, migration 0122).
type SessionMove struct {
	// Machine is that computer's id as this one links to it, "" when only
	// that computer links to this one: there is nothing to open then.
	Machine string `json:"machine,omitempty"`
	Name    string `json:"name"`
	// SessionID is the session's id there.
	SessionID string `json:"session_id"`
	At        int64  `json:"at"`
}

// SetSessionMove records where session id went on; a later move replaces it.
func SetSessionMove(ctx context.Context, q Querier, id string, m SessionMove) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO session_moves(session_id, machine, name, remote_session, at) VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET machine = excluded.machine, name = excluded.name,
			remote_session = excluded.remote_session, at = excluded.at`, id, m.Machine, m.Name, m.SessionID, m.At)
	return err
}

// GetSessionMove is where session id went on; ok is false when nowhere.
func GetSessionMove(ctx context.Context, q Querier, id string) (m SessionMove, ok bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT machine, name, remote_session, at FROM session_moves WHERE session_id = ?`, id).
		Scan(&m.Machine, &m.Name, &m.SessionID, &m.At)
	if errors.Is(err, sql.ErrNoRows) {
		return m, false, nil
	}
	return m, err == nil, err
}

// AddTurnsPaidAway records the replies a session brought from another
// computer, which counted them. A reply this computer already holds with
// usage is its own — the session has been here before — and is left out.
func AddTurnsPaidAway(ctx context.Context, q Querier, msgs []string) error {
	for _, m := range msgs {
		if _, err := q.ExecContext(ctx, `
			INSERT OR IGNORE INTO turns_paid_away(msg_id)
			SELECT ? WHERE NOT EXISTS (
				SELECT 1 FROM events INDEXED BY idx_events_turn_msg
				WHERE kind = 'turn.assistant' AND msg_id = ?
				  AND COALESCE(tokens_in,0)+COALESCE(tokens_out,0)+COALESCE(cache_read,0)+COALESCE(cache_write,0) > 0)`, m, m); err != nil {
			return err
		}
	}
	return nil
}
