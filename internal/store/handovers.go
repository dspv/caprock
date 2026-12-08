package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Hand-overs (ADR-127, migration 0110): one session asks to give another a
// task on the user's behalf; the user approves it on a paired phone, which
// signs; only then is it typed into the receiver as the user's own input.
// This file keeps the rows and the phones' keys; internal/daemon decides.

// Hand-over statuses.
const (
	HandoverPending  = "pending"
	HandoverApproved = "approved"
	HandoverDeclined = "declined"
	HandoverExpired  = "expired"
	HandoverFailed   = "failed" // approved, and the receiver could not be given it
)

// HandoverByTrust is decided_by for a hand-over approved under an hour's
// trust the user granted on an earlier, signed approval.
const HandoverByTrust = "trust"

// Handover is one row of handovers.
type Handover struct {
	ID          int64
	Ts          int64
	From        string
	To          string
	Task        string
	Why         string
	OwnerPrompt string
	Status      string
	DecidedAt   int64
	DecidedBy   string
	Signature   string
	TrustUntil  int64
	TrustedBy   int64
	DeliveredAt int64
	Note        string
}

const handoverCols = `id, ts, from_session, to_session, task, why, owner_prompt, status, decided_at, decided_by, signature, trust_until, trusted_by, delivered_at, note`

func scanHandover(sc interface{ Scan(...any) error }) (Handover, error) {
	var h Handover
	err := sc.Scan(&h.ID, &h.Ts, &h.From, &h.To, &h.Task, &h.Why, &h.OwnerPrompt, &h.Status, &h.DecidedAt, &h.DecidedBy, &h.Signature, &h.TrustUntil, &h.TrustedBy, &h.DeliveredAt, &h.Note)
	return h, err
}

// ErrNoHandover is a hand-over number nobody asked for.
var ErrNoHandover = errors.New("no such hand-over")

// AddHandover stores a pending hand-over and returns it with its number.
func AddHandover(ctx context.Context, q Querier, h Handover) (Handover, error) {
	h.Status = HandoverPending
	res, err := q.ExecContext(ctx, `INSERT INTO handovers (ts, from_session, to_session, task, why, owner_prompt, status) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		h.Ts, h.From, h.To, h.Task, h.Why, h.OwnerPrompt, h.Status)
	if err != nil {
		return h, err
	}
	h.ID, err = res.LastInsertId()
	return h, err
}

// GetHandover is one hand-over by its number.
func GetHandover(ctx context.Context, q Querier, id int64) (Handover, error) {
	h, err := scanHandover(q.QueryRowContext(ctx, `SELECT `+handoverCols+` FROM handovers WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNoHandover
	}
	return h, err
}

// ListHandovers is the hand-overs with one of statuses (all when none),
// newest first, at most limit.
func ListHandovers(ctx context.Context, q Querier, limit int, statuses ...string) ([]Handover, error) {
	query := `SELECT ` + handoverCols + ` FROM handovers`
	args := []any{}
	if len(statuses) > 0 {
		query += ` WHERE status IN (?` + strings.Repeat(`, ?`, len(statuses)-1) + `)`
		for _, s := range statuses {
			args = append(args, s)
		}
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Handover{}
	for rows.Next() {
		h, err := scanHandover(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// CountPendingFrom is how many hand-overs a session asked for wait now.
func CountPendingFrom(ctx context.Context, q Querier, from string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM handovers WHERE from_session = ? AND status = 'pending'`, from).Scan(&n)
	return n, err
}

// DecideHandover moves a pending hand-over to status, with who decided and
// when, the signature and any trust granted; false when it was no longer
// pending (another tap decided it first).
func DecideHandover(ctx context.Context, q Querier, id int64, status string, at int64, by, signature string, trustUntil, trustedBy int64) (bool, error) {
	res, err := q.ExecContext(ctx, `UPDATE handovers SET status = ?, decided_at = ?, decided_by = ?, signature = ?, trust_until = ?, trusted_by = ?
		WHERE id = ? AND status = 'pending'`, status, at, by, signature, trustUntil, trustedBy, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// NoteHandoverDelivery records how an approved hand-over reached its
// receiver; failed turns it to HandoverFailed.
func NoteHandoverDelivery(ctx context.Context, q Querier, id, at int64, note string, failed bool) error {
	if failed {
		_, err := q.ExecContext(ctx, `UPDATE handovers SET status = 'failed', note = ? WHERE id = ?`, note, id)
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE handovers SET delivered_at = ?, note = ? WHERE id = ?`, at, note, id)
	return err
}

// ExpireHandovers turns hand-overs pending since before cutoff to expired,
// and says how many.
func ExpireHandovers(ctx context.Context, q Querier, cutoff, at int64) (int64, error) {
	res, err := q.ExecContext(ctx, `UPDATE handovers SET status = 'expired', decided_at = ? WHERE status = 'pending' AND ts < ?`, at, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ActiveTrust is the signed approval whose trust from -> to still holds at
// now, if any.
func ActiveTrust(ctx context.Context, q Querier, from, to string, now int64) (Handover, bool, error) {
	h, err := scanHandover(q.QueryRowContext(ctx, `SELECT `+handoverCols+` FROM handovers
		WHERE from_session = ? AND to_session = ? AND trust_until > ? AND decided_by <> 'trust' AND signature <> ''
		ORDER BY trust_until DESC LIMIT 1`, from, to, now))
	if errors.Is(err, sql.ErrNoRows) {
		return h, false, nil
	}
	return h, err == nil, err
}

// HandoverApprover is a phone whose key approves hand-overs.
type HandoverApprover struct {
	DeviceID   string
	PublicKey  string
	EnrolledAt int64
}

// GetHandoverApprover is the key a device enrolled; false when none.
func GetHandoverApprover(ctx context.Context, q Querier, device string) (HandoverApprover, bool, error) {
	var a HandoverApprover
	err := q.QueryRowContext(ctx, `SELECT device_id, public_key, enrolled_at FROM handover_approvers WHERE device_id = ?`, device).
		Scan(&a.DeviceID, &a.PublicKey, &a.EnrolledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

// ListHandoverApprovers is every enrolled phone, oldest first.
func ListHandoverApprovers(ctx context.Context, q Querier) ([]HandoverApprover, error) {
	rows, err := q.QueryContext(ctx, `SELECT device_id, public_key, enrolled_at FROM handover_approvers ORDER BY enrolled_at, device_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []HandoverApprover{}
	for rows.Next() {
		var a HandoverApprover
		if err := rows.Scan(&a.DeviceID, &a.PublicKey, &a.EnrolledAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// EnrollHandoverApprover pins a device's key; false when the device already
// holds one (a key is never replaced in place: forget it first).
func EnrollHandoverApprover(ctx context.Context, q Querier, a HandoverApprover) (bool, error) {
	res, err := q.ExecContext(ctx, `INSERT INTO handover_approvers (device_id, public_key, enrolled_at) VALUES (?, ?, ?) ON CONFLICT(device_id) DO NOTHING`,
		a.DeviceID, a.PublicKey, a.EnrolledAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ForgetHandoverApprover drops a device's key; true when it held one.
func ForgetHandoverApprover(ctx context.Context, q Querier, device string) (bool, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM handover_approvers WHERE device_id = ?`, device)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// LatestOwnerPrompt is the newest prompt the person typed into a session's
// main thread — LatestTypedPrompt without the ones Caprock typed for
// someone else (a neighbour's message, an approved hand-over, an automatic
// resume): what the hand-over card shows the user beside the task, so they
// can tell whether they asked for it. A prompt from Telegram is the user's
// own and counts. "" when none.
func LatestOwnerPrompt(ctx context.Context, q Querier, id string) (string, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT COALESCE(json_extract(`+ZPayload+`,'$.prompt'), json_extract(`+ZPayload+`,'$.text'), ''),
		       COALESCE(json_extract(`+ZPayload+`,'$.via'), '')
		FROM events INDEXED BY idx_events_user_turn WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND kind = 'turn.user'
		  AND COALESCE(agent_id, '') = ''
		ORDER BY ts DESC, id DESC LIMIT 12`, id)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var p, via string
		if err := rows.Scan(&p, &via); err != nil {
			return "", err
		}
		if via != "" && via != "telegram" {
			continue
		}
		if t := strings.TrimSpace(BrainRecallTyped(p)); t != "" && !strings.HasPrefix(t, "/") {
			return t, nil
		}
	}
	return "", rows.Err()
}
