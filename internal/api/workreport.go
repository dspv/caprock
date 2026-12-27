package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// The work report (ADR-134): what a developer's agents did in a period, to
// show the person who pays for them. The merged pull requests and what each
// cost, by repository and agent, and the spend tied to none. It names
// repositories and pull request titles, so the person sees it whole and takes
// out what they like before a picture is made of it; the daemon sends it
// nowhere, and it is not served to paired devices.

// WorkReport is GET /v1/work-report.
type WorkReport struct {
	Days  int    `json:"days"`
	Start string `json:"start"` // local dates, both included
	End   string `json:"end"`
	// RecordedFrom is the local date Caprock's record starts on, when that is
	// later than Start: the report covers less than the period says.
	RecordedFrom string `json:"recorded_from,omitempty"`
	// GitHubConnected false: only the merges the agents ran themselves are
	// known. Reading: the period's pull requests are still being read from
	// GitHub, so the next answer may hold more.
	GitHubConnected bool             `json:"github_connected"`
	Reading         bool             `json:"reading,omitempty"`
	Repos           []WorkReportRepo `json:"repos"`
	Pricing         string           `json:"pricing_version,omitempty"`
	slugs           []string
	fromMs          int64
}

// WorkReportRepo is one repository, or the sessions outside any.
type WorkReportRepo struct {
	// Key names it for the page's own choices: the GitHub owner/name, else
	// its folder; "" for the sessions outside a repository.
	Key  string `json:"key"`
	Name string `json:"name"`
	// GitHub false: its pull requests are not known, so its spend is tied to
	// one only where an agent recorded it.
	GitHub bool              `json:"github"`
	Agents []WorkReportAgent `json:"agents"`
	PRs    []WorkReportPR    `json:"prs"`
	// UnpricedTurns carry tokens and no price: the spend leaves them out.
	UnpricedTurns int64 `json:"unpriced_turns,omitempty"`
}

// WorkReportAgent is one agent's spend in the period, and the part of it by
// sessions that worked on no pull request.
type WorkReportAgent struct {
	Agent   string  `json:"agent"`
	CostUSD float64 `json:"cost_usd"`
	NoPRUSD float64 `json:"no_pr_usd"`
}

// WorkReportPR is one pull request merged in the period that a recorded
// session worked on. CostUSD is all its agent work, before the period too.
type WorkReportPR struct {
	Number   int                `json:"number"`
	Title    string             `json:"title,omitempty"`
	MergedAt int64              `json:"merged_at"`
	CostUSD  float64            `json:"cost_usd"`
	Agents   map[string]float64 `json:"agents"` // agent -> its part of CostUSD
	// CloudAgent opened it where Caprock does not run: CostUSD leaves out
	// what it spent there (store.KnownPR.CloudAgent).
	CloudAgent string `json:"cloud_agent,omitempty"`
}

var workReportDays = map[string]int{"": 30, "7": 7, "30": 30, "90": 90}

func (s *Server) handleWorkReport(w http.ResponseWriter, r *http.Request) {
	days, ok := workReportDays[r.URL.Query().Get("days")]
	if !ok {
		s.failCode(w, http.StatusBadRequest, errors.New("days must be 7, 30 or 90"))
		return
	}
	now := s.d.Now()
	y, m, d := now.Date()
	from := time.Date(y, m, d-(days-1), 0, 0, 0, 0, now.Location())
	to := time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
	key := "work-report:" + from.Format("2006-01-02") + ":" + to.Format("2006-01-02")
	v, err := s.weekLong.get(r.Context(), key, func() (any, error) {
		return s.buildWorkReport(context.WithoutCancel(r.Context()), days, from, to)
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	rep, ok := v.(WorkReport)
	if !ok {
		s.fail(w, errors.New("work report: unexpected answer"))
		return
	}
	// As a Week does, on every ask: what github_prs lacks of the period is
	// read in the background, and the caches dropped when it brought any.
	s.fillWeekPRs(r.Context(), rep.slugs, rep.fromMs)
	rep.GitHubConnected = s.githubConnected()
	rep.Reading = s.readingPRs(rep.slugs)
	writeJSON(w, http.StatusOK, rep)
}

// readingPRs reports whether a read of any of slugs is in flight.
func (s *Server) readingPRs(slugs []string) bool {
	s.prsFill.mu.Lock()
	defer s.prsFill.mu.Unlock()
	for _, slug := range slugs {
		if s.prsFill.running[slug] {
			return true
		}
	}
	return false
}

func (s *Server) buildWorkReport(ctx context.Context, days int, from, to time.Time) (WorkReport, error) {
	out := WorkReport{Days: days, Start: from.Format("2006-01-02"), End: to.AddDate(0, 0, -1).Format("2006-01-02"),
		Repos: []WorkReportRepo{}, fromMs: from.UnixMilli()}
	if s.d.Table != nil {
		out.Pricing = s.d.Table.Version
	}
	db := s.d.Store.DB()
	first, err := store.FirstEventTs(ctx, db)
	if err != nil {
		return out, err
	}
	if day := time.UnixMilli(first).In(from.Location()).Format("2006-01-02"); first > 0 && day > out.Start {
		out.RecordedFrom = day
	}
	home, _ := os.UserHomeDir()
	sessions, err := store.ReportSessions(ctx, db, store.WeekOptions{From: from, To: to, Loc: from.Location(), Home: home, Windows: runtime.GOOS == "windows"})
	if err != nil {
		return out, err
	}

	// The repositories, clones of one GitHub repository together: by slug,
	// else by root. The dearest root of a slug is the one its pull requests
	// are charged through, as a Week does.
	var roots []string
	rootCost := map[string]float64{}
	for _, x := range sessions {
		if _, seen := rootCost[x.Root]; !seen && x.Root != "" {
			roots = append(roots, x.Root)
		}
		rootCost[x.Root] += x.CostUSD
	}
	sort.SliceStable(roots, func(a, b int) bool { return rootCost[roots[a]] > rootCost[roots[b]] })
	keyOf := map[string]string{"": ""}
	repos := map[string]*WorkReportRepo{}
	onPR := map[string]bool{}
	known := map[string][]store.KnownPR{}
	slugs := s.slugsOf(ctx, roots)
	for i, root := range roots {
		slug := slugs[i]
		if slug == "" {
			keyOf[root] = root
			repos[root] = &WorkReportRepo{Key: root, Name: filepath.Base(root), PRs: []WorkReportPR{}}
		} else {
			keyOf[root] = slug
			if repos[slug] == nil {
				out.slugs = append(out.slugs, slug)
				ks, err := store.KnownPRs(ctx, db, root, slug, s.slugOf)
				if err != nil {
					return out, err
				}
				known[slug] = ks
				r := &WorkReportRepo{Key: slug, Name: slug[strings.IndexByte(slug, '/')+1:], GitHub: true, PRs: []WorkReportPR{}}
				for _, p := range store.MergedIn(ks, from.UnixMilli(), to.UnixMilli()) {
					pr := WorkReportPR{Number: p.Number, Title: p.Title, MergedAt: p.At, CostUSD: p.Spend.CostUSD, Agents: map[string]float64{}, CloudAgent: p.CloudAgent}
					for _, a := range p.Spend.Agents {
						pr.Agents[a] = 0
					}
					for _, part := range p.Spend.Parts {
						pr.Agents[part.Agent] += part.CostUSD
					}
					r.PRs = append(r.PRs, pr)
				}
				repos[slug] = r
			}
		}
		tied, err := store.SessionsOnPRs(ctx, db, root, known[slug], sessions)
		if err != nil {
			return out, err
		}
		for id := range tied {
			onPR[id] = true
		}
	}

	byAgent := map[string]map[string]*WorkReportAgent{}
	for _, x := range sessions {
		key := keyOf[x.Root]
		r := repos[key]
		if r == nil { // outside any repository
			r = &WorkReportRepo{Key: "", PRs: []WorkReportPR{}}
			repos[key] = r
		}
		if byAgent[key] == nil {
			byAgent[key] = map[string]*WorkReportAgent{}
		}
		a := byAgent[key][x.Agent]
		if a == nil {
			a = &WorkReportAgent{Agent: x.Agent}
			byAgent[key][x.Agent] = a
		}
		a.CostUSD += x.CostUSD
		if !onPR[x.ID] {
			a.NoPRUSD += x.CostUSD
		}
		r.UnpricedTurns += x.Unpriced
	}
	cost := map[string]float64{}
	names := map[string]int{}
	for key, r := range repos {
		r.Agents = []WorkReportAgent{}
		for _, a := range byAgent[key] {
			r.Agents = append(r.Agents, *a)
			cost[key] += a.CostUSD
		}
		sort.Slice(r.Agents, func(i, j int) bool {
			if r.Agents[i].CostUSD != r.Agents[j].CostUSD {
				return r.Agents[i].CostUSD > r.Agents[j].CostUSD
			}
			return r.Agents[i].Agent < r.Agents[j].Agent
		})
		names[strings.ToLower(r.Name)]++
	}
	for key, r := range repos {
		if r.GitHub && names[strings.ToLower(r.Name)] > 1 {
			r.Name = key // two of one name: said in full
		}
		out.Repos = append(out.Repos, *r)
	}
	sort.Slice(out.Repos, func(i, j int) bool {
		a, b := out.Repos[i], out.Repos[j]
		if len(a.PRs) != len(b.PRs) {
			return len(a.PRs) > len(b.PRs)
		}
		if cost[a.Key] != cost[b.Key] {
			return cost[a.Key] > cost[b.Key]
		}
		return a.Key < b.Key
	})
	return out, nil
}
