package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/dspv/caprock/internal/contexttax"
	"github.com/dspv/caprock/internal/store"
)

// WeekResponse is GET /v1/week: seven local days of what this machine's agents
// did, for the Week screen's shareable card. Contract: .ai/03-contracts.md.
//
// Everything is computed from the local database; nothing here asks GitHub.
// Pull requests are GitHub's record where the daemon already holds it
// (github_prs, the lists the Pipeline read) and merges the agents ran
// elsewhere (prs_source). Sessions started at a root or in the home
// directory itself — scheduled scripts — are left out of every figure
// (scheduled_sessions counts them). Nothing in it names a repository, a
// path, a prompt or a session title: the card is made to be posted.
type WeekResponse struct {
	store.Week
	// Period is the named window asked for (today, 7d, 30d, all, or a
	// calendar year such as 2026), or empty for a week picked by its first
	// day.
	Period string `json:"period,omitempty"`
	// Start and End are the first and last local day, inclusive.
	Start string `json:"start"`
	End   string `json:"end"`
	// Partial is true while the window has not finished: it reaches today.
	Partial bool `json:"partial"`
	// Tax is the share of the cost that went on re-reading context, priced
	// per model exactly as the Lifetime screen prices it. Absent without a
	// pricing table.
	Tax *contexttax.Lifetime `json:"tax,omitempty"`
	// PRsSource says where prs_opened and prs_merged came from: "github"
	// (github_prs, the pull request lists the Pipeline read and the older
	// ones a Week read, weekbackfill.go, for every repository counted), "agents" (the agents' own `gh pr` commands, no
	// GitHub record held), or "both". Absent with no pull request counted
	// and no GitHub record.
	PRsSource string `json:"prs_source,omitempty"`
	// CostPerMergedPR is an estimate, absent when nothing was merged: with
	// GitHub's record, the mean of what the Pipeline charges each pull
	// request merged in the window (store.KnownPRs; one with no agent work
	// recorded counts as $0); with the agents' count only, all of the
	// window's cost over its merges.
	CostPerMergedPR *float64 `json:"cost_per_merged_pr,omitempty"`
	// prSlugs are the GitHub repositories counted, for the read that makes
	// github_prs cover the window (weekbackfill.go). Never sent.
	prSlugs []string
	// SubagentSaving is what the window's subagents on a pricier model than
	// Haiku cost, against the same tokens on Haiku. An estimate at list
	// prices; absent unless the difference is a dollar or more.
	SubagentSaving *SubagentSaving `json:"subagent_saving,omitempty"`
	// Estimates names the fields that are estimates rather than counts or
	// sums, so a renderer cannot forget the "≈" on one.
	Estimates []string `json:"estimates"`
	Pricing   string   `json:"pricing_version,omitempty"`
}

// weekTTL is how long a computed week may be reused. A past week never
// changes; the current one moves by a turn at a time, and the screen is
// opened, not polled.
const weekTTL = 30 * time.Second

// weekLongTTL holds the long windows a little longer: a month or all of
// history costs seconds to count on a large database, and the share dialog
// may ask for it again as the reader flips between periods.
const weekLongTTL = 2 * time.Minute

func (s *Server) handleWeek(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	period, raw := q.Get("period"), q.Get("start")
	if period != "" && raw != "" {
		s.failCode(w, http.StatusBadRequest, errors.New("ask for a period or a start, not both"))
		return
	}
	var (
		from, to time.Time
		err      error
	)
	if period != "" {
		from, to, err = s.weekPeriod(r.Context(), period)
	} else {
		from, err = s.weekStart(raw)
		to = time.Date(from.Year(), from.Month(), from.Day()+7, 0, 0, 0, 0, from.Location())
	}
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	v, err := s.weekAnswer(r.Context(), period, from, to)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// weekAnswer is the cached Week for one window.
func (s *Server) weekAnswer(ctx context.Context, period string, from, to time.Time) (any, error) {
	cache := s.week
	if period == "30d" || period == "all" || isYearPeriod(period) {
		cache = s.weekLong
	}
	// Keyed by the window alone: the Week screen's default (no start) and the
	// share card's 7d are the same seven days, and were counted twice. The
	// period is the one field that differs, set on the copy handed back.
	key := weekKey(period, from, to)
	v, err := cache.get(ctx, key, func() (any, error) {
		c := s.weekCounts.start(key)
		defer s.weekCounts.end(key, c)
		return s.buildWeek(context.WithoutCancel(ctx), from, to, isYearPeriod(period), &c.p)
	})
	resp, ok := v.(WeekResponse)
	if !ok || err != nil {
		return v, err
	}
	// On every ask, not only on a count: the cache keeps an answer while no
	// event is written, and github_prs is not an event. What is already
	// covered costs a meta read per repository and sends nothing.
	s.fillWeekPRs(ctx, resp.prSlugs, resp.FromMs)
	resp.Period = period
	return resp, nil
}

// weekKey is a window's key in the caches. The year card shows pull requests,
// sessions, days and agents: only those are counted for it, so its answer is
// no other window's.
func weekKey(period string, from, to time.Time) string {
	key := "week:" + from.Format("2006-01-02") + ":" + to.Format("2006-01-02")
	if isYearPeriod(period) {
		return "year:" + key
	}
	return key
}

// weekPeriod is the window a named period covers, in whole local days ending
// today: the same days the Cost screen's ranges use. "all" starts on the day
// of the first event recorded. A year ("2026") is that calendar year, from
// 1 January or the first event's day if later, to 31 December or today if
// sooner (the year card, issue #1178).
func (s *Server) weekPeriod(ctx context.Context, period string) (time.Time, time.Time, error) {
	now := s.d.Now()
	loc := now.Location()
	y, m, d := now.Date()
	day := func(n int) time.Time { return time.Date(y, m, d+n, 0, 0, 0, 0, loc) }
	to := day(1)
	if isYearPeriod(period) {
		return s.yearPeriod(ctx, period, now, to)
	}
	switch period {
	case "today":
		return day(0), to, nil
	case "7d":
		return day(-6), to, nil
	case "30d":
		return day(-29), to, nil
	case "all":
		first, err := store.FirstEventTs(ctx, s.d.Store.DB())
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		if first <= 0 {
			return day(0), to, nil
		}
		f := time.UnixMilli(first).In(loc)
		return time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, loc), to, nil
	}
	return time.Time{}, time.Time{}, errors.New("period must be today, 7d, 30d, all or a year (YYYY)")
}

// isYearPeriod is whether a period names a calendar year: four digits.
func isYearPeriod(p string) bool {
	if len(p) != 4 {
		return false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// yearPeriod is the window of one calendar year, clipped to what this machine
// can have recorded: it starts on the later of 1 January and the first
// event's day, and ends with the earlier of 31 December and today. A year
// still to come, or one before 2000, is refused.
func (s *Server) yearPeriod(ctx context.Context, period string, now, tomorrow time.Time) (time.Time, time.Time, error) {
	loc := now.Location()
	year := 0
	for _, c := range period {
		year = year*10 + int(c-'0')
	}
	if year < 2000 || year > now.Year() {
		return time.Time{}, time.Time{}, errors.New("a year period must be a year from 2000 to this one")
	}
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	to := time.Date(year+1, time.January, 1, 0, 0, 0, 0, loc)
	if tomorrow.Before(to) {
		to = tomorrow
	}
	first, err := store.FirstEventTs(ctx, s.d.Store.DB())
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if first > 0 {
		f := time.UnixMilli(first).In(loc)
		if fd := time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, loc); fd.After(from) && fd.Before(to) {
			from = fd
		}
	}
	return from, to, nil
}

// weekStart reads `start` as a local date. Unset means the seven days ending
// today -- the same window as the Cost screen's 7d range.
func (s *Server) weekStart(raw string) (time.Time, error) {
	now := s.d.Now()
	loc := now.Location()
	if raw == "" {
		y, m, d := now.Date()
		return time.Date(y, m, d-6, 0, 0, 0, 0, loc), nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, loc)
	if err != nil {
		return time.Time{}, errors.New("start must be a date, YYYY-MM-DD")
	}
	return t, nil
}

// buildWeek counts one window; brief leaves out what the year card does not
// show (store.WeekOptions.PRsOnly) and everything priced from it.
func (s *Server) buildWeek(ctx context.Context, from, to time.Time, brief bool, p *store.WeekProgress) (WeekResponse, error) {
	loc := from.Location()
	home, _ := os.UserHomeDir()
	wk, err := store.WeekStats(ctx, s.d.Store.DB(), store.WeekOptions{
		From: from, To: to, Loc: loc,
		LoopK: s.d.LoopK, LoopWindow: s.d.LoopWindow,
		Home: home, TempDirs: store.DefaultTempDirs(), Windows: runtime.GOOS == "windows",
		PRsOnly: brief, Progress: p,
	})
	if err != nil {
		return WeekResponse{}, err
	}
	resp := WeekResponse{
		Week:      wk,
		Start:     from.Format("2006-01-02"),
		End:       to.AddDate(0, 0, -1).Format("2006-01-02"),
		Partial:   s.d.Now().Before(to),
		Estimates: []string{},
	}
	if !brief {
		resp.Estimates = append(resp.Estimates, "lines_added", "lines_removed")
	}
	// The agents' own count is replaced by GitHub's record wherever the
	// daemon holds one (weekprs.go); the transcripts' unresolved merges stay
	// as they were counted.
	prs, err := s.countWeekPRs(ctx, wk, loc, !brief)
	if err != nil {
		return WeekResponse{}, err
	}
	resp.PRsOpened, resp.PRsMerged, resp.PRsSource, resp.prSlugs = prs.opened, prs.merged, prs.source, prs.slugs
	for i := range resp.Days {
		resp.Days[i].PRsOpened = prs.days[i]
	}
	if prs.perMerged != nil {
		resp.CostPerMergedPR = prs.perMerged
		resp.Estimates = append(resp.Estimates, "cost_per_merged_pr")
	}
	if s.d.Table != nil && !brief {
		resp.Pricing = s.d.Table.Version
		models := make([]contexttax.ModelTax, 0, len(wk.Models))
		for _, m := range wk.Models {
			models = append(models, contexttax.ModelTax{Model: m.Model, CacheRead: m.CacheRead, CostUSD: m.CostUSD})
		}
		lt := contexttax.Sum(models, s.d.Table)
		resp.Tax = &lt
		subs, err := store.SubagentTokensByModelSkip(ctx, s.d.Store.DB(), from.UnixMilli(), to.UnixMilli(), wk.SkipSQL)
		if err != nil {
			return WeekResponse{}, err
		}
		if resp.SubagentSaving = subagentSaving(subs, s.d.Table); resp.SubagentSaving != nil {
			resp.Estimates = append(resp.Estimates, "subagent_saving")
		}
		if l := resp.Loop; l != nil {
			calls, _, err := store.LoopTaxCalls(ctx, s.d.Store.DB(), l.SessionID, time.UnixMilli(l.FirstMs), time.UnixMilli(l.LastMs))
			if err != nil {
				return WeekResponse{}, err
			}
			priced, prices := contexttax.PriceSeries(store.TimedCalls(calls), s.d.Table)
			if len(priced) > 0 {
				l.TaxUSD = contexttax.TaxOf(priced, prices)
				l.TaxPricedCalls = len(priced)
				resp.Estimates = append(resp.Estimates, "loop.tax_usd")
			}
		}
	}
	return resp, nil
}
