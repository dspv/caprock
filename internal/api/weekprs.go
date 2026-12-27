package api

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/store"
)

// The Week's pull requests from GitHub's record where the daemon holds one
// (owner, 2026-10-25: the card said "5 PRs" in a week GitHub merged 59). For
// each repository the window's hand-run sessions worked in, mapped to its
// GitHub owner/name the way the Pipeline maps a session (repoCache, then
// github.ParseRemote), the pull requests merged and opened in the window come
// from github_prs; the transcripts' count stands only for a repository with
// no such record. github_prs holds the lists the Pipeline read, and what of
// the window they miss is read from GitHub once (fillWeekPRs, weekAnswer),
// never while the answer waits.

// PR sources a Week says its counts came from.
const (
	prsFromGitHub = "github" // github_prs, for every repository counted
	prsFromAgents = "agents" // the agents' own `gh pr` commands only
	prsFromBoth   = "both"   // GitHub where it was read, the agents' elsewhere
)

// weekPRs is the window's pull request counts, their source, and the cost
// per merged pull request.
type weekPRs struct {
	opened, merged int
	days           []int
	source         string
	// perMerged is absent (nil) with nothing merged or nothing spent.
	perMerged *float64
	// slugs are the GitHub repositories the window's sessions worked in.
	slugs []string
}

// slugOf is a repository root's GitHub owner/name, lower case, or "".
func (s *Server) slugOf(ctx context.Context, root string) string {
	r, ok := s.repos.get(ctx, root)
	if !ok || r.URL == "" {
		return ""
	}
	repo, ok := github.ParseRemote(r.URL)
	if !ok {
		return ""
	}
	return strings.ToLower(repo.FullName())
}

// slugWorkers bounds the git lookups slugsOf runs at once.
const slugWorkers = 4

// slugsOf is slugOf for each root, in order. A root not yet in the repository
// cache costs a git call (15–80 ms each on the owner's Mac); a cold Week
// asked for fourteen of them one after another, half a second of its
// answer (2026-11-24), so they run a few at a time.
func (s *Server) slugsOf(ctx context.Context, roots []string) []string {
	out := make([]string, len(roots))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(slugWorkers, len(roots)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				out[i] = s.slugOf(ctx, roots[i])
			}
		}()
	}
	for i := range roots {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

// countWeekPRs combines GitHub's record and the agents' own for wk.
//
// The cost per merged pull request, when GitHub's record has merges, is the
// mean of what the Pipeline charges each of them (store.KnownPRs, the figure
// its Most expensive list shows), so the card and the Pipeline never
// disagree; a pull request with no agent work recorded counts as $0. With
// the agents' count alone it is the window's cost over its merges, as before.
// Without priced no pull request is charged, and that figure is absent.
func (s *Server) countWeekPRs(ctx context.Context, wk store.Week, loc *time.Location, priced bool) (weekPRs, error) {
	out := weekPRs{days: make([]int, len(wk.Days))}
	dayIdx := make(map[string]int, len(wk.Days))
	for i, d := range wk.Days {
		dayIdx[d.Day] = i
	}
	db := s.d.Store.DB()

	// The roots of each GitHub repository, dearest first (wk.Repos' order).
	var slugs []string
	rootOf := map[string]string{}
	roots := make([]string, len(wk.Repos))
	for i, r := range wk.Repos {
		roots[i] = r.Root
	}
	for i, slug := range s.slugsOf(ctx, roots) {
		r := wk.Repos[i]
		if slug == "" {
			continue
		}
		if _, seen := rootOf[slug]; !seen {
			rootOf[slug] = r.Root
			slugs = append(slugs, slug)
		}
	}
	out.slugs = slugs
	ghWin := map[string]store.GitHubWindow{}
	var spent float64
	ghMerged := 0
	for _, slug := range slugs {
		gw, err := store.GitHubPRsIn(ctx, db, slug, wk.FromMs, wk.ToMs)
		if err != nil {
			return out, err
		}
		if !gw.Known {
			continue
		}
		ghWin[slug] = gw
		out.merged += len(gw.Merged)
		out.opened += len(gw.OpenedAt)
		for _, at := range gw.OpenedAt {
			if i, ok := dayIdx[time.UnixMilli(at).In(loc).Format("2006-01-02")]; ok {
				out.days[i]++
			}
		}
		if len(gw.Merged) == 0 {
			continue
		}
		if !priced {
			continue
		}
		ghMerged += len(gw.Merged)
		known, err := store.KnownPRs(ctx, db, rootOf[slug], slug, s.slugOf)
		if err != nil {
			return out, err
		}
		merged := make(map[int]bool, len(gw.Merged))
		for _, n := range gw.Merged {
			merged[n] = true
		}
		for _, p := range known {
			if merged[p.Number] {
				spent += p.Spend.CostUSD
			}
		}
	}

	// The agents' own count, for the repositories GitHub's record does not
	// cover. A merge by number in a directory no URL named carries the
	// directory; it is GitHub's when that directory is a known repository.
	agents := 0
	agentMerged := 0
	for _, p := range wk.AgentPRs {
		repo := strings.ToLower(p.Repo)
		if root, ok := strings.CutPrefix(p.Repo, "dir:"); ok {
			if slug := s.slugOf(ctx, root); slug != "" {
				repo = slug
			}
		}
		if _, covered := ghWin[repo]; covered {
			continue
		}
		if p.Opened {
			out.opened++
			agents++
			if p.Day >= 0 && p.Day < len(out.days) {
				out.days[p.Day]++
			}
		}
		if p.Merged {
			out.merged++
			agentMerged++
			agents++
		}
	}

	switch {
	case len(ghWin) > 0 && agents > 0:
		out.source = prsFromBoth
	case len(ghWin) > 0:
		out.source = prsFromGitHub
	case agents > 0:
		out.source = prsFromAgents
	}
	switch {
	case ghMerged > 0 && spent > 0:
		v := spent / float64(ghMerged)
		out.perMerged = &v
	case priced && ghMerged == 0 && agentMerged > 0 && wk.CostUSD > 0:
		v := wk.CostUSD / float64(agentMerged)
		out.perMerged = &v
	}
	return out, nil
}
