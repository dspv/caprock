package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Sessions on the user's other computers (ADR-123, amended 2026-12-30,
// migration 0124): a message's or a hand-over's side there is named
// "far:<computer>:<session id>", and this file keeps what it was called.

// FarPrefix starts such a side; no agent's session id starts so.
const FarPrefix = "far:"

// FarKeepMs is how long a far session is remembered after it was last seen.
const FarKeepMs = 7 * 24 * 60 * 60 * 1000

// FarSession is one row of far_sessions.
type FarSession struct {
	Computer     string
	ComputerName string
	SessionID    string
	Name         string
	Repository   string
	Checkout     string
	Agent        string
	Subscription string
	SeenAt       int64
}

// ID is how messages and hand-overs name it.
func (f FarSession) ID() string { return FarPrefix + f.Computer + ":" + f.SessionID }

// SplitFarID is the computer and the session a far id names.
func SplitFarID(id string) (computer, session string, ok bool) {
	rest, ok := strings.CutPrefix(id, FarPrefix)
	if !ok {
		return "", "", false
	}
	computer, session, ok = strings.Cut(rest, ":")
	return computer, session, ok && computer != "" && session != ""
}

// SaveFarSession records a session of another computer as it is now.
func SaveFarSession(ctx context.Context, q Querier, f FarSession) error {
	_, err := q.ExecContext(ctx, `INSERT INTO far_sessions (id, computer, computer_name, session_id, name, repository, checkout, agent, subscription, seen_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET computer_name = excluded.computer_name, name = excluded.name, repository = excluded.repository,
		  checkout = excluded.checkout, agent = excluded.agent, subscription = excluded.subscription, seen_at = excluded.seen_at`,
		f.ID(), f.Computer, f.ComputerName, f.SessionID, f.Name, f.Repository, f.Checkout, f.Agent, f.Subscription, f.SeenAt)
	return err
}

// GetFarSession is the far session id names; false when none is kept.
func GetFarSession(ctx context.Context, q Querier, id string) (FarSession, bool, error) {
	var f FarSession
	err := q.QueryRowContext(ctx, `SELECT computer, computer_name, session_id, name, repository, checkout, agent, subscription, seen_at
		FROM far_sessions WHERE id = ?`, id).
		Scan(&f.Computer, &f.ComputerName, &f.SessionID, &f.Name, &f.Repository, &f.Checkout, &f.Agent, &f.Subscription, &f.SeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return f, false, nil
	}
	return f, err == nil, err
}

// PruneFarSessions forgets those last seen before beforeMs that no kept
// hand-over names: its card still says who it was.
func PruneFarSessions(ctx context.Context, q Querier, beforeMs int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM far_sessions WHERE seen_at < ?
		AND id NOT IN (SELECT from_session FROM handovers) AND id NOT IN (SELECT to_session FROM handovers)`, beforeMs)
	return err
}

// AddFarHandover stores, on the receiving computer, a hand-over the user
// approved on the asking one (decided_by HandoverByFar). FarID is its number
// there: the same one sent again, after a lost answer, returns the row it
// made, and false.
func AddFarHandover(ctx context.Context, q Querier, h Handover) (Handover, bool, error) {
	if had, ok, err := FarHandoverOf(ctx, q, h); err != nil || ok {
		return had, false, err
	}
	h.Status, h.DecidedBy = HandoverApproved, HandoverByFar
	res, err := q.ExecContext(ctx, `INSERT INTO handovers (ts, from_session, to_session, task, why, owner_prompt, status, decided_at, decided_by, far_id, approved_how)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		h.Ts, h.From, h.To, h.Task, h.Why, h.OwnerPrompt, h.Status, h.DecidedAt, h.DecidedBy, h.FarID, h.ApprovedHow)
	if err != nil {
		return h, false, err
	}
	h.ID, err = res.LastInsertId()
	return h, true, err
}

// SetHandoverFarID records, on the asking computer, the number the
// receiving one gave it.
func SetHandoverFarID(ctx context.Context, q Querier, id, far int64) error {
	_, err := q.ExecContext(ctx, `UPDATE handovers SET far_id = ? WHERE id = ?`, far, id)
	return err
}

// FarHandoverOf is the hand-over the same task from the same session under
// the same number there already made here; false when none did.
func FarHandoverOf(ctx context.Context, q Querier, h Handover) (Handover, bool, error) {
	had, err := scanHandover(q.QueryRowContext(ctx, `SELECT `+handoverCols+` FROM handovers
		WHERE from_session = ? AND to_session = ? AND far_id = ? AND task = ? AND decided_by = 'far' ORDER BY id DESC LIMIT 1`, h.From, h.To, h.FarID, h.Task))
	if errors.Is(err, sql.ErrNoRows) {
		return had, false, nil
	}
	return had, err == nil, err
}
