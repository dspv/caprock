package store

import (
	"context"
	"sort"
	"strings"
)

// What each pull request cost, for a terminal (`caprock cost --by pr`). The
// figures are the Pipeline's: KnownPRs finds and charges the pull requests,
// SessionsOnPRs says which sessions worked on one. Nothing is counted here a
// second way, so the terminal and the screen agree.

// PRUsageRow is one pull request and all the agent work recorded for it, from
// before the range too, as the Pipeline shows it.
type PRUsageRow struct {
	Repo   string `json:"repo"` // owner/name
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title,omitempty"`
	// State is KnownPR.State: open, merged, closed, or absent when not known.
	State string `json:"state,omitempty"`
	// At is KnownPR.At (unix ms): merged, else closed, else last active.
	At     int64    `json:"at"`
	Agents []string `json:"agents"`

	TokensIn   int64   `json:"tokens_in"`
	TokensOut  int64   `json:"tokens_out"`
	CacheWrite int64   `json:"cache_write"`
	CacheRead  int64   `json:"cache_read"`
	CostUSD    float64 `json:"cost_usd"`
	Sessions   int     `json:"sessions"`
	OwnFigure  bool    `json:"own_figure,omitempty"`
	// CloudAgent opened it where Caprock does not run: what it spent there is
	// not in CostUSD.
	CloudAgent string `json:"cloud_agent,omitempty"`
}

// PRUsageTable is the pull requests that moved since the range's start and
// have agent work recorded, dearest first. Total is every turn in the range,
// the same as any other grouping's; NoPR the part of it by sessions that
// worked on no pull request.
//
// The rows do not add up to Total less NoPR, and are not meant to: a pull
// request's cost is all its work, and a session in the range may have worked
// on one that moved before it. SpendByPR also cuts a session that worked in
// two repositories by what it learned of the one it is asked through, so part
// of such a session can be in both repositories' figures, here as on the
// Pipeline.
type PRUsageTable struct {
	Rows        []PRUsageRow
	Total, NoPR UsageRow
	RecordsFrom int64
	// Repos are the GitHub repositories the range's sessions ran in.
	Repos []string
}

// UsageByPRs is the table. slugsOf names the GitHub repository of each root
// in order ("owner/name", or "" for none).
func UsageByPRs(ctx context.Context, q Querier, f UsageFilter, slugsOf func(context.Context, []string) []string) (PRUsageTable, error) {
	out := PRUsageTable{Rows: []PRUsageRow{}}
	used, err := Usage(ctx, q, UsageBySession, f)
	if err != nil {
		return out, err
	}
	out.Total, out.RecordsFrom = used.Total, used.RecordsFrom

	sessions, rootCost, err := usagePlaces(ctx, q, used.Rows)
	if err != nil {
		return out, err
	}
	// Clones of one repository are one: its pull requests are charged through
	// the root with the most spend in the range, as the work report and a
	// Week do.
	roots := make([]string, 0, len(used.roots))
	for r := range used.roots {
		roots = append(roots, r)
	}
	sort.Slice(roots, func(a, b int) bool {
		if x, y := rootCost[roots[a]], rootCost[roots[b]]; x != y {
			return x > y
		}
		return roots[a] < roots[b]
	})
	slugs := slugsOf(ctx, roots)
	known := map[string][]KnownPR{}
	inRange := map[string]bool{}
	onPR := map[string]bool{}
	for i, slug := range slugs {
		at := used.roots[roots[i]]
		if !at.kept {
			continue
		}
		if slug != "" {
			if at.used && !inRange[slug] {
				inRange[slug] = true
				out.Repos = append(out.Repos, slug)
			}
			if _, read := known[slug]; !read {
				if known[slug], err = KnownPRs(ctx, q, roots[i], slug); err != nil {
					return out, err
				}
				for _, p := range known[slug] {
					out.add(f.From, slug, p)
				}
			}
		}
		tied, err := SessionsOnPRs(ctx, q, roots[i], known[slug], sessions)
		if err != nil {
			return out, err
		}
		for id := range tied {
			onPR[id] = true
		}
	}
	if err := out.elsewhere(ctx, q, f, used.roots, roots, slugs, known, onPR); err != nil {
		return out, err
	}
	for _, s := range used.Rows {
		if !onPR[s.SessionID] {
			out.NoPR.merge(s)
		}
	}
	sort.SliceStable(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if a.CostUSD != b.CostUSD {
			return a.CostUSD > b.CostUSD
		}
		if a.Repo != b.Repo {
			return a.Repo < b.Repo
		}
		return a.Number > b.Number
	})
	return out, nil
}

// add puts p in the table when it moved in the range and has work recorded.
func (t *PRUsageTable) add(from int64, repo string, p KnownPR) {
	if p.At >= from && p.Spend.Sessions > 0 {
		t.Rows = append(t.Rows, prUsageRow(repo, p))
	}
}

// elsewhere adds the pull requests sessions recorded in a repository none of
// roots is on GitHub: a merge request on GitLab, a pull request to a project
// worked on from another folder. The Pipeline has no page for one, but its
// session's spend is charged to it all the same (SpendByPR), so without them
// that part would be linked to a pull request and in no row. Every session
// that recorded any pull request is marked in onPR.
func (t *PRUsageTable) elsewhere(ctx context.Context, q Querier, f UsageFilter, at map[string]usageRoot, roots, slugs []string, known map[string][]KnownPR, onPR map[string]bool) error {
	own := map[string]bool{}
	slugOf := map[string]string{}
	for i, slug := range slugs {
		own[slug], slugOf[roots[i]] = true, slug
	}
	rows, err := q.QueryContext(ctx, `
		SELECT p.session_id, p.url, p.number, p.title, p.merged_at, p.closed_at, p.last_at, COALESCE(s.repo_root,'')
		FROM session_prs p JOIN sessions s ON s.session_id = p.session_id ORDER BY p.url, p.session_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type found struct {
		KnownPR
		repo                 string
		merged, closed, last int64
	}
	prs := map[string]*found{}
	byRoot := map[string][]*found{} // the root its first session ran in, which SpendByPR is asked through
	for rows.Next() {
		var id, root string
		var x found
		if err := rows.Scan(&id, &x.URL, &x.Number, &x.Title, &x.merged, &x.closed, &x.last, &root); err != nil {
			return err
		}
		onPR[id] = true
		if x.repo = prRepoName(x.URL); x.repo == "" || own[strings.ToLower(x.repo)] || (root == "" && f.Project != "") || (root != "" && !at[root].kept) {
			continue
		}
		p := prs[x.URL]
		if p == nil {
			p = &x
			prs[x.URL] = p
			byRoot[root] = append(byRoot[root], p)
		}
		p.Title = max(p.Title, x.Title)
		p.merged, p.closed, p.last = max(p.merged, x.merged), max(p.closed, x.closed), max(p.last, x.last)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_ = rows.Close()
	for root, found := range byRoot {
		// With the root's own pull requests, so a session that worked on both
		// is cut as the Pipeline cuts it.
		var refs []PRRef
		for _, p := range known[slugOf[root]] {
			refs = append(refs, PRRef{URL: p.URL, Branch: p.head})
		}
		for _, p := range found {
			refs = append(refs, PRRef{URL: p.URL})
		}
		spend, err := SpendByPR(ctx, q, root, refs)
		if err != nil {
			return err
		}
		for _, p := range found {
			p.At = movedAt(p.merged, p.closed, p.last)
			switch {
			case p.merged > 0:
				p.State = "merged"
			case p.closed > 0:
				p.State = "closed"
			}
			p.Spend = spend[p.URL]
			t.add(f.From, p.repo, p.KnownPR)
		}
	}
	return nil
}

// prRepoName is the repository in a pull or merge request's address:
// "owner/name", with GitLab's groups when it has them, or "".
func prRepoName(url string) string {
	_, rest, ok := strings.Cut(url, "://")
	if !ok {
		return ""
	}
	_, path, _ := strings.Cut(rest, "/")
	for _, mark := range []string{"/-/merge_requests/", "/pull/"} {
		if repo, _, ok := strings.Cut(path, mark); ok {
			return repo
		}
	}
	return ""
}

func prUsageRow(repo string, p KnownPR) PRUsageRow {
	r := PRUsageRow{Repo: repo, Number: p.Number, URL: p.URL, Title: p.Title, State: p.State, At: p.At, Agents: p.Spend.Agents,
		TokensIn: p.Spend.TokensIn, TokensOut: p.Spend.TokensOut, CacheWrite: p.Spend.CacheWrite, CacheRead: p.Spend.CacheRead,
		CostUSD: p.Spend.CostUSD, Sessions: p.Spend.Sessions, CloudAgent: p.CloudAgent}
	for _, part := range p.Spend.Parts {
		r.OwnFigure = r.OwnFigure || (part.CostUSD > 0 && ownFigureAgents[part.Agent])
	}
	return r
}

// merge adds another row's figures to r.
func (r *UsageRow) merge(x UsageRow) {
	r.TokensIn += x.TokensIn
	r.TokensOut += x.TokensOut
	r.CacheWrite += x.CacheWrite
	r.CacheRead += x.CacheRead
	r.CostUSD += x.CostUSD
	r.Sessions += x.Sessions
	r.UnpricedTokens += x.UnpricedTokens
	r.OwnFigure = r.OwnFigure || x.OwnFigure
}

// usagePlaces is where each of rows' sessions ran, as SessionsOnPRs asks for
// it, and what each repository root's sessions among them cost.
func usagePlaces(ctx context.Context, q Querier, rows []UsageRow) ([]ReportSession, map[string]float64, error) {
	res, err := q.QueryContext(ctx, `SELECT session_id, COALESCE(repo_root,''), COALESCE(git_branch,'') FROM sessions`)
	if err != nil {
		return nil, nil, err
	}
	defer res.Close()
	at := map[string]ReportSession{}
	for res.Next() {
		var s ReportSession
		if err := res.Scan(&s.ID, &s.Root, &s.Branch); err != nil {
			return nil, nil, err
		}
		at[s.ID] = s
	}
	cost := map[string]float64{}
	var out []ReportSession
	for _, r := range rows {
		if s, ok := at[r.SessionID]; ok {
			cost[s.Root] += r.CostUSD
			out = append(out, s)
		}
	}
	return out, cost, res.Err()
}
