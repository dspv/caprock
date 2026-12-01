package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/dspv/caprock/internal/redact"
)

// Conflicting decisions (migration 0104; 03-contracts.md § 2nd Brain,
// *Conflicts*; ADR-063 amended 2026-12-01). When a decision is kept, the
// extraction compares it with the project's current decisions that share a
// topic or a named entity with it — the same registry a read supersedes
// from — and the reader classes each pair: the same, an update, a
// contradiction or unrelated. A contradiction is a brain_conflicts row,
// open until the user keeps one of the two or dismisses it; a dismissed
// pair is never raised again. The checks are brain_runs rows with
// session_id BrainConflictsSession, from_event_id and through_event_id the
// first and last decision a check covered, nodes the conflicts it found,
// and their tokens counted like a read's.

// BrainConflictsSession is the brain_runs.session_id of a conflict check.
// No session has it.
const BrainConflictsSession = "caprock:conflicts"

// metaBrainConflictsFrom is the meta key migration 0104 wrote: the newest
// memory id then, where the check starts.
const metaBrainConflictsFrom = "brain_conflicts_from"

// The states of a conflict.
const (
	BrainConflictOpen      = "open"
	BrainConflictResolved  = "resolved"
	BrainConflictDismissed = "dismissed"
)

// BrainConflictReasonRunes caps a conflict's reason, and
// BrainConflictNoteRunes the note a dismissal gives.
const (
	BrainConflictReasonRunes = 200
	BrainConflictNoteRunes   = 200
)

// brainConflictLive is the condition, over brain_conflicts c, that a
// conflict is still open: its state says so and neither memory has been
// superseded since by any means.
const brainConflictLive = `c.state = 'open'
	AND NOT EXISTS (SELECT 1 FROM brain_edges s WHERE s.dst = c.a AND s.kind = 'supersedes')
	AND NOT EXISTS (SELECT 1 FROM brain_edges s WHERE s.dst = c.b AND s.kind = 'supersedes')`

// BrainConflictSide is the other memory of an open conflict, as a memory
// in it names it.
type BrainConflictSide struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Project   string `json:"project,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

// BrainConflictRef is an open conflict a memory is in: the conflict's id,
// the one line saying what clashes, and the other memory.
type BrainConflictRef struct {
	ID     int64             `json:"id"`
	Reason string            `json:"reason"`
	With   BrainConflictSide `json:"with"`
}

// BrainConflict is one conflict, both memories whole. A is the lower id.
type BrainConflict struct {
	ID     int64     `json:"id"`
	A      BrainNode `json:"a"`
	B      BrainNode `json:"b"`
	Reason string    `json:"reason"`
	// State is open, resolved or dismissed; an open one whose memory was
	// superseded since reads as resolved.
	State string `json:"state"`
	// Kept is the memory kept when resolved — one of the two, or the new
	// rule written to replace both (RuleBrainConflict); Note why it was
	// dismissed.
	Kept     int64  `json:"kept,omitempty"`
	Note     string `json:"note,omitempty"`
	RunID    int64  `json:"run_id,omitempty"`
	FoundAt  int64  `json:"found_at"`
	ClosedAt int64  `json:"closed_at,omitempty"`
	// UsedAt is its place in line (migration 0107): when the use that
	// queued its old decision happened, else when it was found.
	UsedAt int64 `json:"used_at,omitempty"`
}

// ErrBrainConflictNotFound is returned for an id no conflict has.
var ErrBrainConflictNotFound = errors.New("no such conflict")

// ErrBrainConflictClosed is returned when a conflict that is no longer open
// is resolved or dismissed.
var ErrBrainConflictClosed = errors.New("the conflict is no longer open")

func brainPair(x, y int64) (int64, int64) {
	if x < y {
		return x, y
	}
	return y, x
}

// BrainConflictCursor is the highest memory id a conflict check went
// through without failing (answered, or given up), and never below where
// migration 0104 started the check: the next check goes on above it.
func BrainConflictCursor(ctx context.Context, q Querier) (int64, error) {
	var from int64
	var v string
	err := q.QueryRowContext(ctx, `SELECT v FROM meta WHERE k = ?`, metaBrainConflictsFrom).Scan(&v)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return 0, err
	default:
		from, _ = strconv.ParseInt(v, 10, 64)
	}
	var n int64
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(through_event_id), 0) FROM brain_runs
		WHERE session_id = ? AND status != 'failed'`, BrainConflictsSession).Scan(&n); err != nil {
		return 0, err
	}
	return max(n, from), nil
}

// BrainConflictQueue returns the current decisions with a project above a
// memory id, lowest id first, at most limit: what the check compares next.
func BrainConflictQueue(ctx context.Context, q Querier, after int64, limit int) ([]BrainNode, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.id > ? AND n.kind = 'decision' AND n.project != '' AND `+brainNotSuperseded+`
		ORDER BY n.id LIMIT ?`, after, limit)
	if err != nil {
		return nil, err
	}
	return scanBrainRows(rows)
}

// BrainConflictCandidates returns what a decision is compared with: the
// current decisions of its project that share a topic or a named entity
// with it, newest first, at most limit — never one it supersedes or that
// supersedes it, and never one it is already paired with in a conflict of
// any state, so a dismissed pair is not asked about again.
func BrainConflictCandidates(ctx context.Context, q Querier, n BrainNode, limit int) ([]BrainNode, error) {
	if n.Source.Project == "" {
		return []BrainNode{}, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.project = ? AND n.kind = 'decision' AND n.id != ? AND `+brainNotSuperseded+`
		  AND n.id IN (
		    SELECT e2.src FROM brain_edges e1
		    JOIN brain_nodes t ON t.id = e1.dst
		    JOIN brain_edges e2 ON e2.dst = e1.dst AND e2.src != e1.src AND e2.kind IN ('part_of','mentions')
		    WHERE e1.src = ? AND ((e1.kind = 'part_of' AND t.kind = 'topic') OR e1.kind = 'mentions'))
		  AND NOT EXISTS (SELECT 1 FROM brain_conflicts c WHERE c.a = MIN(n.id, ?) AND c.b = MAX(n.id, ?))
		  AND NOT EXISTS (SELECT 1 FROM brain_edges s WHERE s.kind = 'supersedes'
		    AND ((s.src = n.id AND s.dst = ?) OR (s.src = ? AND s.dst = n.id)))
		ORDER BY n.created_at DESC, n.id DESC LIMIT ?`,
		n.Source.Project, n.ID, n.ID, n.ID, n.ID, n.ID, n.ID, limit)
	if err != nil {
		return nil, err
	}
	return scanBrainRows(rows)
}

// AddBrainConflict records that two memories contradict each other, open,
// with the reason (redacted, flattened and clipped). It reports whether it
// did: a pair already recorded, in any state, is left as it is — a
// dismissed pair stays dismissed.
func AddBrainConflict(ctx context.Context, q Querier, x, y int64, reason string, runID, now int64) (bool, error) {
	return AddBrainConflictUsed(ctx, q, x, y, reason, runID, now, now)
}

// AddBrainConflictUsed is AddBrainConflict with the conflict's place in
// line (used_at, migration 0107): when the use that queued its old decision
// happened; 0 or less is now.
func AddBrainConflictUsed(ctx context.Context, q Querier, x, y int64, reason string, runID, now, usedAt int64) (bool, error) {
	if x == y || x <= 0 || y <= 0 {
		return false, brainInvalid("a conflict needs two memories")
	}
	if usedAt <= 0 {
		usedAt = now
	}
	a, b := brainPair(x, y)
	reason = ClipRunes(strings.Join(strings.Fields(redact.String(reason)), " "), BrainConflictReasonRunes)
	res, err := q.ExecContext(ctx, `INSERT INTO brain_conflicts (a, b, reason, run_id, found_at, used_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (a, b) DO NOTHING`, a, b, reason, runID, now, usedAt)
	if err != nil {
		return false, err
	}
	c, err := res.RowsAffected()
	return c > 0, err
}

// closeBrainConflictsOf marks every open conflict of a memory that has just
// been superseded resolved, kept the other memory of each: the superseded
// one no longer holds, so the clash is over. BrainSupersede calls it.
func closeBrainConflictsOf(ctx context.Context, q Querier, older, now int64) error {
	_, err := q.ExecContext(ctx, `UPDATE brain_conflicts
		SET state = 'resolved', kept = CASE WHEN a = ? THEN b ELSE a END, closed_at = ?
		WHERE state = 'open' AND (a = ? OR b = ?)`, older, now, older, older)
	return err
}

// CountOpenBrainConflicts counts the conflicts still open.
func CountOpenBrainConflicts(ctx context.Context, q Querier) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_conflicts c WHERE `+brainConflictLive).Scan(&n)
	return n, err
}

// BrainConflictsMax is the most conflicts one listing returns.
const BrainConflictsMax = 200

// ListBrainConflicts returns conflicts in a state — open (the default),
// resolved, dismissed, or "all" — newest found first, at most limit, each
// with both memories whole. An open one whose memory was superseded since
// is listed as resolved.
func ListBrainConflicts(ctx context.Context, q Querier, state string, limit int) ([]BrainConflict, error) {
	if limit <= 0 || limit > BrainConflictsMax {
		limit = BrainConflictsMax
	}
	cond := brainConflictLive
	args := []any{}
	switch state {
	case "", BrainConflictOpen:
	case "all":
		cond = "1"
	case BrainConflictResolved:
		cond = `(c.state = 'resolved' OR (c.state = 'open' AND NOT (` + brainConflictLive + `)))`
	case BrainConflictDismissed:
		cond = `c.state = ?`
		args = append(args, state)
	default:
		return nil, brainInvalid("state is open, resolved, dismissed or all")
	}
	rows, err := q.QueryContext(ctx, `SELECT c.id FROM brain_conflicts c WHERE `+cond+`
		ORDER BY c.found_at DESC, c.id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	out := make([]BrainConflict, 0, len(ids))
	for _, id := range ids {
		c, err := GetBrainConflict(ctx, q, id)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// GetBrainConflict returns one conflict with both memories;
// ErrBrainConflictNotFound when unknown.
func GetBrainConflict(ctx context.Context, q Querier, id int64) (BrainConflict, error) {
	var c BrainConflict
	var a, b int64
	var live bool
	err := q.QueryRowContext(ctx, `SELECT c.id, c.a, c.b, c.reason, c.state, c.kept, c.note, c.run_id, c.found_at, c.closed_at, c.used_at,
		`+brainConflictLive+` FROM brain_conflicts c WHERE c.id = ?`, id).
		Scan(&c.ID, &a, &b, &c.Reason, &c.State, &c.Kept, &c.Note, &c.RunID, &c.FoundAt, &c.ClosedAt, &c.UsedAt, &live)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrBrainConflictNotFound
	}
	if err != nil {
		return c, err
	}
	if c.State == BrainConflictOpen && !live {
		c.State = BrainConflictResolved
	}
	if c.A, err = GetBrainNode(ctx, q, a); err != nil {
		return c, err
	}
	c.B, err = GetBrainNode(ctx, q, b)
	return c, err
}

// ResolveBrainConflict keeps one memory of an open conflict: the kept one
// supersedes the other (BrainSupersede, which closes every open conflict of
// the one superseded, this one included), and the conflict is resolved
// with it. keep must be one of the two.
func ResolveBrainConflict(ctx context.Context, q Querier, id, keep, now int64) (BrainConflict, error) {
	c, err := GetBrainConflict(ctx, q, id)
	if err != nil {
		return c, err
	}
	if c.State != BrainConflictOpen {
		return c, ErrBrainConflictClosed
	}
	other := c.B.ID
	switch keep {
	case c.A.ID:
	case c.B.ID:
		other = c.A.ID
	default:
		return c, brainInvalid("keep is one of the conflict's two memories")
	}
	if err := BrainSupersede(ctx, q, keep, other, now); err != nil {
		return c, err
	}
	if _, err := q.ExecContext(ctx, `UPDATE brain_conflicts SET state = 'resolved', kept = ?, closed_at = ? WHERE id = ?`, keep, now, id); err != nil {
		return c, err
	}
	return GetBrainConflict(ctx, q, id)
}

// DismissBrainConflict says an open conflict is none, with an optional
// note: the pair stays recorded as dismissed and is never raised again.
func DismissBrainConflict(ctx context.Context, q Querier, id int64, note string, now int64) (BrainConflict, error) {
	c, err := GetBrainConflict(ctx, q, id)
	if err != nil {
		return c, err
	}
	if c.State != BrainConflictOpen {
		return c, ErrBrainConflictClosed
	}
	note = ClipRunes(strings.Join(strings.Fields(redact.String(note)), " "), BrainConflictNoteRunes)
	if _, err := q.ExecContext(ctx, `UPDATE brain_conflicts SET state = 'dismissed', note = ?, closed_at = ? WHERE id = ?`, note, now, id); err != nil {
		return c, err
	}
	return GetBrainConflict(ctx, q, id)
}

// markBrainConflicts fills Conflicts on the nodes in an open conflict,
// with the other memory of each; one read for all of them, none while no
// conflict is open.
func markBrainConflicts(ctx context.Context, q Querier, nodes []BrainNode) error {
	if len(nodes) == 0 {
		return nil
	}
	var has int
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM brain_conflicts WHERE state = 'open')`).Scan(&has); err != nil || has == 0 {
		return err
	}
	ids := idList(nodeIDs(nodes))
	rows, err := q.QueryContext(ctx, `SELECT c.id, c.a, c.b, c.reason FROM brain_conflicts c
		WHERE `+brainConflictLive+` AND (c.a IN (SELECT value FROM json_each(?)) OR c.b IN (SELECT value FROM json_each(?)))
		ORDER BY c.found_at DESC, c.id DESC`, ids, ids)
	if err != nil {
		return err
	}
	type row struct {
		id, a, b int64
		reason   string
	}
	var found []row
	var others []int64
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.a, &r.b, &r.reason); err != nil {
			rows.Close()
			return err
		}
		found = append(found, r)
		others = append(others, r.a, r.b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(found) == 0 {
		return nil
	}
	side, err := brainNodesByID(ctx, q, others)
	if err != nil {
		return err
	}
	byID := make(map[int64]BrainNode, len(side))
	for _, n := range side {
		byID[n.ID] = n
	}
	at := make(map[int64][]int, len(nodes))
	for i, n := range nodes {
		at[n.ID] = append(at[n.ID], i)
	}
	for _, r := range found {
		for _, p := range [][2]int64{{r.a, r.b}, {r.b, r.a}} {
			o, ok := byID[p[1]]
			if !ok {
				continue
			}
			ref := BrainConflictRef{ID: r.id, Reason: r.reason, With: BrainConflictSide{
				ID: o.ID, Kind: o.Kind, Title: o.Title, Summary: o.Summary, Project: o.Source.Project, CreatedAt: o.CreatedAt}}
			for _, i := range at[p[0]] {
				nodes[i].Conflicts = append(nodes[i].Conflicts, ref)
			}
		}
	}
	return nil
}

// BrainNodeConflicts is a node's own read of its open conflicts.
func BrainNodeConflicts(ctx context.Context, q Querier, n *BrainNode) error {
	one := []BrainNode{*n}
	if err := markBrainConflicts(ctx, q, one); err != nil {
		return err
	}
	n.Conflicts = one[0].Conflicts
	return nil
}
