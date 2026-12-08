package store

import (
	"context"
	"database/sql"
	"errors"
)

// The Jarvis conversation (migrations 0083 and 0112, ADR-128): one thread of
// messages, Jarvis's and the person's, oldest first. A Jarvis message about
// one item (a needs-you item, the day's brief, a batch of finished work) is
// one row found by its key and edited in place.

// Jarvis thread roles.
const (
	JarvisRoleUser   = "user"
	JarvisRoleJarvis = "jarvis"
)

// Jarvis needs-you statuses; ” is a plain message.
const (
	JarvisOpen     = "open"
	JarvisSnoozed  = "snoozed"
	JarvisResolved = "resolved"
)

// JarvisThreadKeep is how many rows the thread keeps; older ones are pruned
// as new ones arrive.
const JarvisThreadKeep = 2000

// JarvisMessage is one row of the thread.
type JarvisMessage struct {
	ID          int64
	At          int64
	UpdatedAt   int64
	Role        string
	Kind        string
	Key         string
	Status      string
	SnoozeUntil int64
	// Data is the message's facts as JSON; Text is what the person typed.
	Data      string
	Text      string
	Project   string
	SessionID string
}

const jarvisCols = `id, at, updated_at, role, kind, key, status, snooze_until, data, text, project, session_id`

func scanJarvis(sc interface{ Scan(...any) error }) (JarvisMessage, error) {
	var m JarvisMessage
	err := sc.Scan(&m.ID, &m.At, &m.UpdatedAt, &m.Role, &m.Kind, &m.Key, &m.Status, &m.SnoozeUntil, &m.Data, &m.Text, &m.Project, &m.SessionID)
	return m, err
}

// PutJarvisMessage inserts m when its ID is 0 (setting it) and replaces the
// row otherwise. An insert prunes the thread to JarvisThreadKeep rows every
// hundredth row.
func PutJarvisMessage(ctx context.Context, q Querier, m *JarvisMessage) error {
	if m.ID != 0 {
		_, err := q.ExecContext(ctx, `UPDATE jarvis_thread SET at = ?, updated_at = ?, role = ?, kind = ?, key = ?, status = ?, snooze_until = ?, data = ?, text = ?, project = ?, session_id = ? WHERE id = ?`,
			m.At, m.UpdatedAt, m.Role, m.Kind, m.Key, m.Status, m.SnoozeUntil, m.Data, m.Text, m.Project, m.SessionID, m.ID)
		return err
	}
	res, err := q.ExecContext(ctx, `INSERT INTO jarvis_thread (at, updated_at, role, kind, key, status, snooze_until, data, text, project, session_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, m.At, m.UpdatedAt, m.Role, m.Kind, m.Key, m.Status, m.SnoozeUntil, m.Data, m.Text, m.Project, m.SessionID)
	if err != nil {
		return err
	}
	if m.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	if m.ID%100 == 0 {
		_, _ = q.ExecContext(ctx, `DELETE FROM jarvis_thread WHERE id <= ?`, m.ID-JarvisThreadKeep)
	}
	return nil
}

// JarvisWaiting is every needs-you message still open or snoozed.
func JarvisWaiting(ctx context.Context, q Querier) ([]JarvisMessage, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+jarvisCols+` FROM jarvis_thread INDEXED BY idx_jarvis_thread_waiting
		WHERE status IN ('open', 'snoozed') ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JarvisMessage{}
	for rows.Next() {
		m, err := scanJarvis(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// JarvisByKey is the newest message with this key; found is false with none.
func JarvisByKey(ctx context.Context, q Querier, key string) (JarvisMessage, bool, error) {
	m, err := scanJarvis(q.QueryRowContext(ctx, `SELECT `+jarvisCols+` FROM jarvis_thread WHERE key = ? ORDER BY id DESC LIMIT 1`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return JarvisMessage{}, false, nil
	}
	return m, err == nil, err
}

// JarvisLastOfKind is the newest message of a kind; found is false with none.
func JarvisLastOfKind(ctx context.Context, q Querier, kind string) (JarvisMessage, bool, error) {
	m, err := scanJarvis(q.QueryRowContext(ctx, `SELECT `+jarvisCols+` FROM jarvis_thread WHERE kind = ? ORDER BY id DESC LIMIT 1`, kind))
	if errors.Is(err, sql.ErrNoRows) {
		return JarvisMessage{}, false, nil
	}
	return m, err == nil, err
}

// JarvisMessageByID is one message; found is false with none.
func JarvisMessageByID(ctx context.Context, q Querier, id int64) (JarvisMessage, bool, error) {
	m, err := scanJarvis(q.QueryRowContext(ctx, `SELECT `+jarvisCols+` FROM jarvis_thread WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return JarvisMessage{}, false, nil
	}
	return m, err == nil, err
}

// JarvisThread is the newest limit rows (at most 200), in the order they
// show: by at, then id — a needs-you item that comes back after Not now moves
// its at, and so moves down.
func JarvisThread(ctx context.Context, q Querier, limit int) ([]JarvisMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	rows, err := q.QueryContext(ctx, `SELECT `+jarvisCols+` FROM (SELECT * FROM jarvis_thread ORDER BY id DESC LIMIT ?) ORDER BY at, id`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JarvisMessage{}
	for rows.Next() {
		m, err := scanJarvis(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UserPrompts is the newest limit prompts the person typed themselves, newest
// first: turn.user events with no via (a neighbour's note, an automatic
// resume and other injected prompts carry one), for inferring how Jarvis
// speaks to them (ADR-128). Read through idx_events_kind_ts.
func UserPrompts(ctx context.Context, q Querier, limit int) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT COALESCE(json_extract(payload,'$.prompt'), '') FROM events INDEXED BY idx_events_kind_ts
		WHERE kind = 'turn.user' AND COALESCE(json_extract(payload,'$.via'), '') = '' ORDER BY ts DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		if p != "" {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}
