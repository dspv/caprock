package store

import (
	"context"
	"fmt"
	"sort"
)

// The work report's reads (GET /v1/work-report, ADR-134): what each
// repository's agent sessions cost in a period, and which of those sessions
// worked on a pull request at all. The pull requests' own costs are KnownPRs',
// the Pipeline's figures, so the report and the screen never disagree.

// ReportSession is one hand-run session's turns in a period.
type ReportSession struct {
	ID    string
	Agent string
	// Root is the repository root it ran in; "" outside a repository, with
	// Cwd the folder it ran in.
	Root   string
	Cwd    string
	Branch string
	// CostUSD is the stored list-price cost of its turns in the period;
	// Unpriced the turns with tokens and no price, which CostUSD leaves out.
	CostUSD  float64
	Unpriced int64
}

// ReportSessions is every session with a turn in [o.From, o.To), without the
// scheduled ones a Week leaves out (scheduledSkip), dearest first.
func ReportSessions(ctx context.Context, q Querier, o WeekOptions) ([]ReportSession, error) {
	_, skipE, err := scheduledSkip(ctx, q, o)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `
		SELECT s.session_id, COALESCE(NULLIF(s.agent,''),'claude'), COALESCE(s.repo_root,''), COALESCE(s.cwd,''), COALESCE(s.git_branch,''),
		       COALESCE(SUM(e.cost_usd),0),
		       COALESCE(SUM(e.cost_usd IS NULL AND COALESCE(e.tokens_in,0)+COALESCE(e.tokens_out,0)+COALESCE(e.cache_read,0)+COALESCE(e.cache_write,0) > 0),0)
		FROM events e INDEXED BY idx_events_turn_agent JOIN sessions s ON s.sid = e.sid
		WHERE e.kind = 'turn.assistant' AND e.ts >= ? AND e.ts < ?`+nonInternalEventE+skipE+`
		GROUP BY e.sid ORDER BY 6 DESC, 1`, o.From.UnixMilli(), o.To.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("work report sessions: %w", err)
	}
	defer rows.Close()
	var out []ReportSession
	for rows.Next() {
		var r ReportSession
		if err := rows.Scan(&r.ID, &r.Agent, &r.Root, &r.Cwd, &r.Branch, &r.CostUSD, &r.Unpriced); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SessionsOnPRs is which sessions worked on a pull request, in the ways
// SpendByPR charges one: recorded opening, pushing to or merging it
// (session_prs, any repository), matched to GitHub's stamp of one
// (learnPRs), or on the head branch of one of known. A session cut between
// several pull requests is charged to them whole (the newest takes what
// follows it), so a session on any is wholly tied to pull requests and the
// rest are tied to none.
func SessionsOnPRs(ctx context.Context, q Querier, repoRoot string, known []KnownPR, sessions []ReportSession) (map[string]bool, error) {
	out := map[string]bool{}
	heads := map[string]bool{}
	refs := make([]PRRef, len(known))
	for i, p := range known {
		refs[i] = PRRef{URL: p.URL, Branch: p.head}
		if p.head != "" {
			heads[p.head] = true
		}
	}
	learned, err := learnPRs(ctx, q, repoRoot, refs)
	if err != nil {
		return nil, err
	}
	for _, l := range learned {
		out[l.session] = true
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT session_id FROM session_prs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, s := range sessions {
		if s.Root == repoRoot && s.Branch != "" && heads[s.Branch] {
			out[s.ID] = true
		}
	}
	return out, nil
}

// MergedIn is the pull requests of known merged in [from, to) that a
// recorded session worked on, newest first.
func MergedIn(known []KnownPR, from, to int64) []KnownPR {
	var out []KnownPR
	for _, p := range known {
		if p.State == "merged" && p.At >= from && p.At < to && p.Spend.Sessions > 0 {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].At > out[b].At })
	return out
}
