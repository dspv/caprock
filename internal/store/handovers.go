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

// decided_by for an approval that is not a phone's (whose decided_by is its
// device id): under an hour's trust the user granted on an earlier
// approval, on the computer's dashboard (amended 2026-12-08; also who
// declined there), or by a standing rule.
const (
	HandoverByTrust    = "trust"
	HandoverByComputer = "computer"
	HandoverByRule     = "rule"
	// HandoverByFar is, on the receiving computer, the user's approval on the
	// asking one of their computers (amended 2026-12-30).
	HandoverByFar = "far"
)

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
	// RuleID is the standing rule that approved it (decided_by "rule").
	RuleID int64
	// What became of it after the decision (migration 0118): how it was
	// delivered, the receiver's first step on it, and the end of its turn
	// on it (or of the session), with the receiver's last line then.
	DeliveredVia string
	TakenAt      int64
	TakenVia     string
	FinishedAt   int64
	FinishedVia  string
	Outcome      string
	// FarID is its number on the other computer, when one side is there
	// (migration 0124); ApprovedHow how it was approved there.
	FarID       int64
	ApprovedHow string
}

// How a hand-over reached its receiver (delivered_via).
const (
	HandoverViaTyped  = "typed"  // typed in at its prompt
	HandoverViaHook   = "hook"   // given at its next step, beside its context
	HandoverViaQueued = "queued" // queued for its turn's end (an agent that takes no context at its hooks)
)

// How the receiver was seen taking it on (taken_via), and how it finished
// (finished_via).
const (
	HandoverTakenStep   = "step"   // its next step after it got it
	HandoverTakenVerify = "verify" // it called verify_assignment for it
	HandoverDoneTurn    = "turn"   // its turn on it ended
	HandoverDoneEnded   = "ended"  // its session ended
)

// HandoverNoticeFrom is the from_session of a neighbour_messages row that
// is Caprock's own notice to a session about a hand-over it asked for
// (migration 0118): no session's id is this, so it names no sender, and
// such a row is pruned with its receiver like any message.
const HandoverNoticeFrom = "caprock:handover"

// HandoverOutcomeMax bounds the receiver's last line kept as the outcome.
const HandoverOutcomeMax = 300

const handoverCols = `id, ts, from_session, to_session, task, why, owner_prompt, status, decided_at, decided_by, signature, trust_until, trusted_by, delivered_at, note, rule_id, delivered_via, taken_at, taken_via, finished_at, finished_via, outcome, far_id, approved_how`

func scanHandover(sc interface{ Scan(...any) error }) (Handover, error) {
	var h Handover
	err := sc.Scan(&h.ID, &h.Ts, &h.From, &h.To, &h.Task, &h.Why, &h.OwnerPrompt, &h.Status, &h.DecidedAt, &h.DecidedBy, &h.Signature, &h.TrustUntil, &h.TrustedBy, &h.DeliveredAt, &h.Note, &h.RuleID,
		&h.DeliveredVia, &h.TakenAt, &h.TakenVia, &h.FinishedAt, &h.FinishedVia, &h.Outcome, &h.FarID, &h.ApprovedHow)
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
// receiver — via is HandoverViaTyped, HandoverViaHook, HandoverViaQueued,
// or "" while it is held; failed turns it to HandoverFailed.
func NoteHandoverDelivery(ctx context.Context, q Querier, id, at int64, note, via string, failed bool) error {
	if failed {
		_, err := q.ExecContext(ctx, `UPDATE handovers SET status = 'failed', note = ? WHERE id = ?`, note, id)
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE handovers SET delivered_at = ?, note = ?, delivered_via = ? WHERE id = ?`, at, note, via, id)
	return err
}

// TypedQueuedHandover records that a hand-over queued for its receiver's
// turn's end was typed in at; false when it was not one waiting so.
func TypedQueuedHandover(ctx context.Context, q Querier, id, at int64, note string) (bool, error) {
	res, err := q.ExecContext(ctx, `UPDATE handovers SET delivered_at = ?, note = ?, delivered_via = 'typed'
		WHERE id = ? AND status = 'approved' AND delivered_via = 'queued'`, at, note, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// TakeHandover records the receiver's first step on a delivered hand-over;
// false when it was already taken on, or not delivered.
func TakeHandover(ctx context.Context, q Querier, id, at int64, via string) (bool, error) {
	res, err := q.ExecContext(ctx, `UPDATE handovers SET taken_at = ?, taken_via = ?
		WHERE id = ? AND status = 'approved' AND delivered_at > 0 AND taken_at = 0`, at, via, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// FinishHandover records the end of the receiver's turn on a delivered
// hand-over (or of its session), with its last line; false when it was
// already finished, or not delivered.
func FinishHandover(ctx context.Context, q Querier, id, at int64, via, outcome string) (bool, error) {
	res, err := q.ExecContext(ctx, `UPDATE handovers SET finished_at = ?, finished_via = ?, outcome = ?
		WHERE id = ? AND status = 'approved' AND delivered_at > 0 AND finished_at = 0`, at, via, ClipBytes(outcome, HandoverOutcomeMax), id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// UnfinishedHandovers is the approved hand-overs asked at or after sinceMs
// whose receiver has not finished them, oldest first: the ones whose next
// steps Caprock still watches for.
func UnfinishedHandovers(ctx context.Context, q Querier, sinceMs int64) ([]Handover, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+handoverCols+` FROM handovers
		WHERE status = 'approved' AND ts >= ? AND finished_at = 0 ORDER BY id`, sinceMs)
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

// ExpireHandovers turns hand-overs pending since before cutoff to expired,
// and returns them as they now are.
func ExpireHandovers(ctx context.Context, q Querier, cutoff, at int64) ([]Handover, error) {
	rows, err := q.QueryContext(ctx, `UPDATE handovers SET status = 'expired', decided_at = ? WHERE status = 'pending' AND ts < ?
		RETURNING `+handoverCols, at, cutoff)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Handover
	for rows.Next() {
		h, err := scanHandover(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// DecideHandoverByRule approves a pending hand-over under a standing rule;
// false when it was no longer pending.
func DecideHandoverByRule(ctx context.Context, q Querier, id, at, ruleID int64) (bool, error) {
	res, err := q.ExecContext(ctx, `UPDATE handovers SET status = 'approved', decided_at = ?, decided_by = 'rule', rule_id = ?
		WHERE id = ? AND status = 'pending'`, at, ruleID, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ActiveTrust is the user's own approval — signed on a phone, or made on the
// computer's dashboard — whose trust from -> to still holds at now, if any.
func ActiveTrust(ctx context.Context, q Querier, from, to string, now int64) (Handover, bool, error) {
	h, err := scanHandover(q.QueryRowContext(ctx, `SELECT `+handoverCols+` FROM handovers
		WHERE from_session = ? AND to_session = ? AND trust_until > ? AND decided_by NOT IN ('trust', 'rule', 'far')
		  AND (signature <> '' OR decided_by = 'computer')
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

// HandoverRule is one standing rule (migration 0111): every hand-over from
// a session of FromRepo named FromName (any when "") to a session of ToRepo
// named ToName (any when "") is delivered at once. Names are case-folded.
type HandoverRule struct {
	ID           int64
	CreatedAt    int64
	FromRepo     string
	FromName     string
	ToRepo       string
	ToName       string
	CreatedVia   string
	CreatedBy    string
	FromHandover int64
	Uses         int64
	LastUsedAt   int64
}

const handoverRuleCols = `id, created_at, from_repo, from_name, to_repo, to_name, created_via, created_by, from_handover, uses, last_used_at`

// AddHandoverRule stores a rule and returns it with its number; a rule with
// the same key already there is returned as it is.
func AddHandoverRule(ctx context.Context, q Querier, r HandoverRule) (HandoverRule, error) {
	if _, err := q.ExecContext(ctx, `INSERT INTO handover_rules (created_at, from_repo, from_name, to_repo, to_name, created_via, created_by, from_handover)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(from_repo, from_name, to_repo, to_name) DO NOTHING`,
		r.CreatedAt, r.FromRepo, r.FromName, r.ToRepo, r.ToName, r.CreatedVia, r.CreatedBy, r.FromHandover); err != nil {
		return r, err
	}
	var out HandoverRule
	err := q.QueryRowContext(ctx, `SELECT `+handoverRuleCols+` FROM handover_rules WHERE from_repo = ? AND from_name = ? AND to_repo = ? AND to_name = ?`,
		r.FromRepo, r.FromName, r.ToRepo, r.ToName).Scan(&out.ID, &out.CreatedAt, &out.FromRepo, &out.FromName, &out.ToRepo, &out.ToName,
		&out.CreatedVia, &out.CreatedBy, &out.FromHandover, &out.Uses, &out.LastUsedAt)
	return out, err
}

// ListHandoverRules is every standing rule, oldest first.
func ListHandoverRules(ctx context.Context, q Querier) ([]HandoverRule, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+handoverRuleCols+` FROM handover_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []HandoverRule{}
	for rows.Next() {
		var r HandoverRule
		if err := rows.Scan(&r.ID, &r.CreatedAt, &r.FromRepo, &r.FromName, &r.ToRepo, &r.ToName,
			&r.CreatedVia, &r.CreatedBy, &r.FromHandover, &r.Uses, &r.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteHandoverRule removes a rule; true when there was one.
func DeleteHandoverRule(ctx context.Context, q Querier, id int64) (bool, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM handover_rules WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// UseHandoverRule counts a hand-over a rule delivered.
func UseHandoverRule(ctx context.Context, q Querier, id, at int64) error {
	_, err := q.ExecContext(ctx, `UPDATE handover_rules SET uses = uses + 1, last_used_at = ? WHERE id = ?`, at, id)
	return err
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
