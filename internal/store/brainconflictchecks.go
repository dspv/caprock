package store

import (
	"context"
	"slices"
	"strings"
)

// Conflicting decisions, second step (migration 0107; 03-contracts.md § 2nd
// Brain, *Conflicts*; ADR-063 amended 2026-12-01, third). The check after
// the reads compares only the decisions kept since it began; an older
// decision is compared when it is used instead — handed to a new session,
// brought to a prompt, or returned by search_memories, current_decisions or
// get_memory — against the newer current decisions on its topics, in the
// background, from what the daily limit leaves. Every pair classed is
// recorded in brain_conflict_checks with both memories' updated_at, so it
// is asked about again only once one of them changes. The open conflicts
// wait their turn, the lowest used_at first, at most BrainConflictsShown at
// a time. And a conflict can be closed by a new rule that replaces both
// (RuleBrainConflict).

// BrainConflictsUseSession is the brain_runs.session_id of a check made on
// use, BrainRuleSession of a new rule's draft and BrainInstructionsSession
// of a project instructions' draft (ADR-122). No session has any of them.
const (
	BrainConflictsUseSession = "caprock:conflicts-use"
	BrainRuleSession         = "caprock:rule"
	BrainInstructionsSession = "caprock:instructions"
)

// BrainConflictsShown is the most open conflicts the screen shows at once;
// the rest wait their turn.
const BrainConflictsShown = 2

// BrainConflictsTurn returns the open conflicts next in line, the lowest
// used_at first, at most n.
func BrainConflictsTurn(ctx context.Context, q Querier, n int) ([]BrainConflict, error) {
	if n <= 0 {
		n = BrainConflictsShown
	}
	rows, err := q.QueryContext(ctx, `SELECT c.id FROM brain_conflicts c WHERE `+brainConflictLive+`
		ORDER BY c.used_at, c.id LIMIT ?`, n)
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

// RecordBrainConflictCheck records that a pair was classed, with each
// memory's updated_at as given: the pair is not asked about again until one
// of them changes.
func RecordBrainConflictCheck(ctx context.Context, q Querier, x, y BrainNode, now int64) error {
	if x.ID == y.ID || x.ID <= 0 || y.ID <= 0 {
		return brainInvalid("a check needs two memories")
	}
	if x.ID > y.ID {
		x, y = y, x
	}
	_, err := q.ExecContext(ctx, `INSERT INTO brain_conflict_checks (a, b, a_updated, b_updated, checked_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (a, b) DO UPDATE SET a_updated = excluded.a_updated, b_updated = excluded.b_updated, checked_at = excluded.checked_at`,
		x.ID, y.ID, x.UpdatedAt, y.UpdatedAt, now)
	return err
}

// BrainNewerConflictCandidates returns what an old decision is compared with
// when it is used: the current decisions of its project newer than it that
// share a topic or a named entity with it, newest first, at most limit —
// never one it supersedes or that supersedes it, never one it is paired with
// in a conflict of any state, and never one it was already checked against
// while neither has changed since.
func BrainNewerConflictCandidates(ctx context.Context, q Querier, n BrainNode, limit int) ([]BrainNode, error) {
	if n.Source.Project == "" {
		return []BrainNode{}, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.project = ? AND n.kind = 'decision' AND n.id != ? AND `+brainNotSuperseded+`
		  AND (n.created_at > ? OR (n.created_at = ? AND n.id > ?))
		  AND n.id IN (
		    SELECT e2.src FROM brain_edges e1
		    JOIN brain_nodes t ON t.id = e1.dst
		    JOIN brain_edges e2 ON e2.dst = e1.dst AND e2.src != e1.src AND e2.kind IN ('part_of','mentions')
		    WHERE e1.src = ? AND ((e1.kind = 'part_of' AND t.kind = 'topic') OR e1.kind = 'mentions'))
		  AND NOT EXISTS (SELECT 1 FROM brain_conflicts c WHERE c.a = MIN(n.id, ?) AND c.b = MAX(n.id, ?))
		  AND NOT EXISTS (SELECT 1 FROM brain_edges s WHERE s.kind = 'supersedes'
		    AND ((s.src = n.id AND s.dst = ?) OR (s.src = ? AND s.dst = n.id)))
		  AND NOT EXISTS (SELECT 1 FROM brain_conflict_checks k WHERE k.a = MIN(n.id, ?) AND k.b = MAX(n.id, ?)
		    AND k.a_updated = CASE WHEN k.a = n.id THEN n.updated_at ELSE ? END
		    AND k.b_updated = CASE WHEN k.b = n.id THEN n.updated_at ELSE ? END)
		ORDER BY n.created_at DESC, n.id DESC LIMIT ?`,
		n.Source.Project, n.ID, n.CreatedAt, n.CreatedAt, n.ID, n.ID, n.ID, n.ID, n.ID, n.ID, n.ID, n.ID, n.UpdatedAt, n.UpdatedAt, limit)
	if err != nil {
		return nil, err
	}
	return scanBrainRows(rows)
}

// BrainUsedDecisions returns, of the ids given, the current decisions with
// a project — what a check on use may compare — in no particular order.
func BrainUsedDecisions(ctx context.Context, q Querier, ids []int64) ([]BrainNode, error) {
	if len(ids) == 0 {
		return []BrainNode{}, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.id IN (SELECT value FROM json_each(?)) AND n.kind = 'decision' AND n.project != '' AND `+brainNotSuperseded, idList(ids))
	if err != nil {
		return nil, err
	}
	return scanBrainRows(rows)
}

// BrainLastRunAt is when the latest brain_runs row of a session finished,
// unix ms; 0 when it has none.
func BrainLastRunAt(ctx context.Context, q Querier, sessionID string) (int64, error) {
	var at int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(finished_at), 0) FROM brain_runs WHERE session_id = ?`, sessionID).Scan(&at)
	return at, err
}

// BrainRuleTitleRunes and BrainRuleSummaryRunes are what a new rule's title
// and text may hold: a memory's.
const (
	BrainRuleTitleRunes   = BrainTitleRunes
	BrainRuleSummaryRunes = BrainSummaryRunes
)

// RuleBrainConflict closes an open conflict with a new rule that replaces
// both of its memories: a new decision of their project, by hand, with the
// title and text given (redacted and clipped as any memory), the keywords
// of both, and their topics, project and named entities; it supersedes both
// (BrainSupersede, which closes every open conflict of each, this one
// included), and the conflict is resolved with kept the new rule.
func RuleBrainConflict(ctx context.Context, q Querier, id int64, title, summary string, now int64) (BrainConflict, BrainNode, error) {
	c, err := GetBrainConflict(ctx, q, id)
	if err != nil {
		return c, BrainNode{}, err
	}
	if c.State != BrainConflictOpen {
		return c, BrainNode{}, ErrBrainConflictClosed
	}
	if strings.TrimSpace(title) == "" {
		return c, BrainNode{}, brainInvalid("the new rule needs a title")
	}
	kw := slices.Concat(c.A.Keywords, c.B.Keywords)
	rule, _, err := InsertBrainNode(ctx, q, BrainNode{
		Kind: BrainDecision, Title: title, Summary: summary, Manual: true, Keywords: kw,
		Source: BrainSource{Project: c.A.Source.Project},
	}, now)
	if err != nil {
		return c, BrainNode{}, err
	}
	// Where both hung — their project, topics and the names they mention —
	// the rule hangs too, so it is found where they were.
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT dst, kind FROM brain_edges
		WHERE src IN (?, ?) AND kind IN ('part_of', 'mentions')`, c.A.ID, c.B.ID)
	if err != nil {
		return c, rule, err
	}
	type link struct {
		dst  int64
		kind string
	}
	var links []link
	for rows.Next() {
		var l link
		if err := rows.Scan(&l.dst, &l.kind); err != nil {
			rows.Close()
			return c, rule, err
		}
		links = append(links, l)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return c, rule, err
	}
	if err := rows.Close(); err != nil {
		return c, rule, err
	}
	for _, l := range links {
		if err := LinkBrain(ctx, q, rule.ID, l.dst, l.kind, 1, now); err != nil {
			return c, rule, err
		}
	}
	for _, old := range []int64{c.A.ID, c.B.ID} {
		if err := BrainSupersede(ctx, q, rule.ID, old, now); err != nil {
			return c, rule, err
		}
	}
	if _, err := q.ExecContext(ctx, `UPDATE brain_conflicts SET state = 'resolved', kept = ?, closed_at = ? WHERE id = ?`, rule.ID, now, id); err != nil {
		return c, rule, err
	}
	if rule, err = GetBrainNode(ctx, q, rule.ID); err != nil {
		return c, rule, err
	}
	c, err = GetBrainConflict(ctx, q, id)
	return c, rule, err
}
