package api

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/relplan"
	"github.com/dspv/caprock/internal/store"
)

// The PRs & CI tab's Board (owner, 2026-10-14, translated: "I want to see
// something like a KANBAN: how tasks come in, what stage they're in, maybe
// how many agents are working, even some costs, and how they move through
// stages — essentially accounting of releases and commits-PRs"). Composed
// from what the tab already reads — the repository's pull request list, its
// runs, the open pull requests' checks (the deck's kept reads) — plus its
// newest releases, and the sessions Caprock recorded on each pull request
// (store.SpendByPR). Nothing here is estimated but the release a merge
// shipped in, which is matched by time and labelled so.

// Board stages, in the order a pull request moves through them.
const (
	StageDraft    = "draft"
	StageOpen     = "open"  // open, its checks running (or not read)
	StageFix      = "fix"   // a red check, a conflict or changes requested
	StageReady    = "ready" // green or no checks: waiting for a review or a merge
	StageMerged   = "merged"
	StageReleased = "released"
)

// boardLivePRs is how many open pull requests' checks the board reads (the
// newest updated first): each is the deck's own kept read, four calls to
// GitHub when it has expired. boardLiveParallel of them are read at once:
// read one after another, a dozen open pull requests with running checks
// took longer than the composition's deadline on every refresh, so the board
// never got a new answer and froze on the last one (owner, 2026-10-14).
const (
	boardLivePRs      = 12
	boardLiveParallel = 4
)

// boardReleasesShown is how many releases the Releases panel lists.
const boardReleasesShown = 6

// How merged work ships in a repository (PRBoard.ShipsBy; owner,
// 2026-10-18, translated: "why isn't merged the final state — there's one
// more step after it"). A site deployed on every merge publishes no
// release, so its merges never wait for one.
const (
	ShipsByRelease = "release" // a published release or a version tag within shipsRecentDays
	ShipsByMerge   = "merge"   // neither, both read: merged is the last step
)

// shipsRecentDays is how far back a release or a version tag counts as the
// repository still cutting releases.
const shipsRecentDays = 180

// versionTag is a tag that names a version: "v0.132.0", "1.4", "app-v2.0.1".
var versionTag = regexp.MustCompile(`^(?:[A-Za-z][A-Za-z_-]*)?\d+\.\d+`)

// PRBoard is the Board view's answer.
type PRBoard struct {
	Cards    []BoardCard    `json:"cards"`
	Releases []BoardRelease `json:"releases"`
	Flow     BoardFlow      `json:"flow"`
	// DefaultBranch is the branch a merge must land on to ship in a release.
	DefaultBranch string `json:"default_branch,omitempty"`
	// ShipsBy is how merged work ships here: ShipsByRelease when a published
	// release or a version tag is dated within shipsRecentDays, ShipsByMerge
	// when the release list and the local tags were both read and neither
	// is; absent when that cannot be said.
	ShipsBy string `json:"ships_by,omitempty"`
	// Closed are the pull requests closed without a merge in the window:
	// not on the board, but what the agents spent on them was spent, so it
	// is in Flow.CostUSD and the list can say it (owner, 2026-10-24).
	Closed []BoardClosed `json:"closed"`
}

// BoardClosed is a pull request closed unmerged in the window, and the
// agent work Caprock recorded for it.
type BoardClosed struct {
	Number int `json:"number"`
	// ClosedAt is GitHub's closing stamp (unix ms); absent when only a live
	// read said it closed.
	ClosedAt int64         `json:"closed_at,omitempty"`
	Spend    store.PRSpend `json:"spend"`
}

// BoardCard is one pull request on the board; its title, author and link are
// the prs entry with the same number.
type BoardCard struct {
	Number int    `json:"number"`
	Stage  string `json:"stage"`
	// StageAt is since when it is in the stage (unix ms): opened, its checks'
	// start or end, merged, released. Absent when not known.
	StageAt int64 `json:"stage_at,omitempty"`
	// CI is its head commit's checks: running | fail | no_runner | pass |
	// none; absent when not read. no_runner: none failed, but GitHub gave
	// some job no machine, so its code was not tested (github.Check.NoRunner).
	CI string `json:"ci,omitempty"`
	// Why is what put it in fix: ci | conflict | changes_requested.
	Why string `json:"why,omitempty"`
	// Failed names what failed when Why is ci: the failed checks (or, read
	// from the runs list, workflows), at most failedNames, so the Pipeline
	// row can say which without opening the pull request.
	Failed []string `json:"failed,omitempty"`
	// OS is its checks by the OS their names say — "go (windows-latest)",
	// "test (macos)" — one entry per OS named (linux, macos, windows, in that
	// order), so the release plan can draw a dot per OS and say which one it
	// waits for. Absent without a live read, or when no check names an OS.
	OS []BoardOS `json:"os,omitempty"`
	// CIMS is how long its head commit's checks took, the first one's start
	// to the last one's finish (unix ms span), once they are all done; absent
	// while they run or when the stamps were not read.
	CIMS   int64  `json:"ci_ms,omitempty"`
	Review string `json:"review,omitempty"`
	// Release is the tag it shipped in (released only).
	Release string `json:"release,omitempty"`
	// CIRun is how long the CI workflow ran for it, merged or released only,
	// from the runs list (prcitime.go); absent when the list has none of its runs.
	CIRun *RunTime `json:"ci_run,omitempty"`
	// Spend is the agent work Caprock recorded for it (store.SpendByPR).
	Spend store.PRSpend `json:"spend"`
	// CloudAgent opened it where Caprock does not run: Spend leaves out what
	// it spent there (github.BranchPR.CloudAgent).
	CloudAgent string `json:"cloud_agent,omitempty"`
	// Stale says its checks are from an earlier read: this composition could
	// not read them again in time (or GitHub refused), so the card is drawn
	// as not re-confirmed.
	Stale bool `json:"stale,omitempty"`
}

// BoardOS is one OS's checks on a pull request's head commit.
type BoardOS struct {
	OS string `json:"os"` // linux | macos | windows
	// State is fail when any of its checks failed, else running while any
	// is unfinished, else pass.
	State string `json:"state"`
	// Since is, while running, the earliest start of its unfinished checks
	// (unix ms); absent when none has started.
	Since int64 `json:"since,omitempty"`
	// Checks is how many of its checks there are (skipped ones left out),
	// the ones that name no OS among them.
	Checks int `json:"checks"`
	// Names are the checks that hold it in its state, at most osNames: the
	// failed ones when fail, the unfinished ones (started first) when
	// running; absent otherwise. The release panel's squares name them on
	// hover (2026-11-23).
	Names []string `json:"names,omitempty"`
}

// osNames is how many check names a BoardOS carries.
const osNames = 3

// BoardRelease is one published release and the merges it shipped.
type BoardRelease struct {
	github.RepoRelease
	// PRs are the pull requests merged into the default branch after the
	// release before it was published and up to this one: matched by time,
	// from the listed pull requests.
	PRs      []int   `json:"prs"`
	CostUSD  float64 `json:"cost_usd"`
	Sessions int     `json:"sessions"`
	// Parts splits CostUSD by sign-in, the sum of its pull requests' parts
	// (store.PRSpend.Parts), for the plan figures.
	Parts store.SpendParts `json:"parts,omitempty"`
	// Partial says the listed pull requests may not reach back to the
	// release before it, so some of its merges may be missing.
	Partial bool `json:"partial,omitempty"`
	// CIRun is how long the release workflow ran for its tag, from the runs
	// list (prcitime.go); absent when the list has none of its runs.
	CIRun *RunTime `json:"ci_run,omitempty"`
}

// BoardFlow is the strip above the board.
type BoardFlow struct {
	Counts map[string]int `json:"counts"`
	Days   int            `json:"days"`
	// Merged counts the merges in the window; TTMMedianMS is opened to
	// merged (github.TimeToMerge).
	Merged      int   `json:"merged"`
	TTMMedianMS int64 `json:"ttm_median_ms,omitempty"`
	TTMCount    int   `json:"ttm_count"`
	// ReleaseLagMedianMS is merged to released, over the window's released
	// cards: an estimate, the release matched by time. Absent with fewer
	// than two.
	ReleaseLagMedianMS int64 `json:"release_lag_median_ms,omitempty"`
	ReleaseLagCount    int   `json:"release_lag_count"`
	// ReleaseGapMedianMS is the median time between consecutive published
	// releases among those already read (the newest ten): how often the
	// repository ships, measured, never a date for the next one (ADR-064).
	// Absent with fewer than three gaps.
	ReleaseGapMedianMS int64 `json:"release_gap_median_ms,omitempty"`
	ReleaseGapCount    int   `json:"release_gap_count"`
	// CIMedianMS is the busiest workflow's median successful run.
	CIMedianMS int64 `json:"ci_median_ms,omitempty"`
	// CostUSD sums the cards' agent cost and the closed ones' (PRBoard.Closed).
	CostUSD float64 `json:"cost_usd"`
	// Series is each figure's day by day over the window, keyed by the
	// figure (flight, throughput, ci, ttm, lag, cost; prboardseries.go).
	// Needs a fix and Ready have none: a past day's check state is not read.
	Series map[string][]FlowPoint `json:"series"`
}

// boardInput is what a board is built from.
type boardInput struct {
	prs  []github.BranchPR
	live map[int]github.PR
	// stale are the open pull requests whose live read is an earlier one.
	stale    map[int]bool
	runs     []github.CIRun
	releases []github.RepoRelease
	// releasesRead: the release list was read (a failed read is no list).
	releasesRead bool
	// tags are the repository's newest local tags, newest first; tagsRead
	// says they were read (no checkout, or git failing, is not "no tags").
	tags          []relplan.Tag
	tagsRead      bool
	defaultBranch string
	spend         map[string]store.PRSpend
	now           time.Time
	days          int
	// listedAll says the pull request list is shorter than a page: every
	// pull request of the repository is in it.
	listedAll bool
}

// buildBoard lays the pull requests out by stage. Closed unmerged ones are
// left out of the stages (their cost is kept: PRBoard.Closed), and so are
// merges before the window.
func buildBoard(in boardInput) PRBoard {
	out := PRBoard{Cards: []BoardCard{}, Releases: []BoardRelease{}, Closed: []BoardClosed{}, DefaultBranch: in.defaultBranch, ShipsBy: shipsBy(in),
		Flow: BoardFlow{Counts: map[string]int{StageDraft: 0, StageOpen: 0, StageFix: 0, StageReady: 0, StageMerged: 0, StageReleased: 0}, Days: in.days}}
	start := time.Date(in.now.Year(), in.now.Month(), in.now.Day(), 0, 0, 0, 0, in.now.Location()).AddDate(0, 0, -(in.days - 1)).UnixMilli()
	// Releases oldest first, for "the first published after the merge".
	rels := append([]github.RepoRelease(nil), in.releases...)
	sort.SliceStable(rels, func(a, b int) bool { return rels[a].PublishedAt < rels[b].PublishedAt })
	shippedIn := func(p github.BranchPR) *github.RepoRelease {
		if p.MergedAt == 0 || (in.defaultBranch != "" && p.Base != in.defaultBranch) {
			return nil
		}
		for i := range rels {
			if rels[i].PublishedAt >= p.MergedAt {
				return &rels[i]
			}
		}
		return nil
	}
	byTag := map[string]*BoardRelease{}
	shipped := map[int]github.RepoRelease{}
	var lags []int64
	for _, p := range in.prs {
		c := BoardCard{Number: p.Number, Spend: in.spend[p.URL], CloudAgent: p.CloudAgent}
		if c.Spend.Agents == nil {
			c.Spend.Agents = []string{}
		}
		// A pull request read on its own just now, merged or closed since the
		// list was read, leaves the open stages at once.
		justClosed := false
		if live, ok := in.live[p.Number]; ok && p.State == "open" && !in.stale[p.Number] && live.State != "" && live.State != "open" {
			p.State = live.State
			justClosed = true
			if p.MergedAt == 0 {
				p.MergedAt = live.MergedAt
			}
		}
		switch p.State {
		case "merged":
			rel := shippedIn(p)
			if rel != nil {
				shipped[p.Number] = *rel
				b := byTag[rel.Tag]
				if b == nil {
					b = &BoardRelease{RepoRelease: *rel, PRs: []int{}}
					byTag[rel.Tag] = b
				}
				b.PRs = append(b.PRs, p.Number)
				b.CostUSD += c.Spend.CostUSD
				b.Sessions += c.Spend.Sessions
				b.Parts = b.Parts.Merge(c.Spend.Parts).Sorted()
			}
			if p.MergedAt < start {
				continue
			}
			c.Stage, c.StageAt = StageMerged, p.MergedAt
			c.CIRun = prRunTime(p, in.runs)
			if rel != nil {
				c.Stage, c.StageAt, c.Release = StageReleased, rel.PublishedAt, rel.Tag
				lags = append(lags, rel.PublishedAt-p.MergedAt)
			}
		case "open":
			c.Stage, c.StageAt = openStage(p, in.live[p.Number], in.runs, &c)
			c.Stale = in.stale[p.Number]
		case "closed":
			// Closed in the window (or just now, by a live read with no
			// stamp): its agent cost is real spend, so the window's cost
			// counts it; it is in no stage.
			if p.ClosedAt >= start || (p.ClosedAt == 0 && justClosed) {
				out.Closed = append(out.Closed, BoardClosed{Number: p.Number, ClosedAt: p.ClosedAt, Spend: c.Spend})
				out.Flow.CostUSD += c.Spend.CostUSD
			}
			continue
		default:
			continue
		}
		out.Flow.Counts[c.Stage]++
		out.Flow.CostUSD += c.Spend.CostUSD
		out.Cards = append(out.Cards, c)
	}
	// Waiting stages longest-waiting first; merges newest first.
	rank := map[string]int{StageDraft: 0, StageOpen: 1, StageFix: 2, StageReady: 3, StageMerged: 4, StageReleased: 5}
	sort.SliceStable(out.Cards, func(a, b int) bool {
		x, y := out.Cards[a], out.Cards[b]
		if x.Stage != y.Stage {
			return rank[x.Stage] < rank[y.Stage]
		}
		if x.Stage == StageMerged || x.Stage == StageReleased {
			return x.StageAt > y.StageAt
		}
		return x.StageAt < y.StageAt
	})

	// The releases, newest first; the oldest shown is partial when the list
	// may not reach back to the release before it.
	var oldestListed int64
	for _, p := range in.prs {
		if p.CreatedAt > 0 && (oldestListed == 0 || p.CreatedAt < oldestListed) {
			oldestListed = p.CreatedAt
		}
	}
	for i := len(rels) - 1; i >= 0 && len(out.Releases) < boardReleasesShown; i-- {
		b := byTag[rels[i].Tag]
		if b == nil {
			b = &BoardRelease{RepoRelease: rels[i], PRs: []int{}}
		}
		var prev int64
		if i > 0 {
			prev = rels[i-1].PublishedAt
		}
		b.Partial = !in.listedAll && (prev == 0 || prev < oldestListed)
		b.CIRun = releaseRunTime(b.Tag, in.runs)
		out.Releases = append(out.Releases, *b)
	}

	out.Flow.Merged = sumInts(github.MergesPerDay(in.prs, in.now, in.days))
	out.Flow.TTMMedianMS, out.Flow.TTMCount = github.TimeToMerge(in.prs, in.now, in.days)
	out.Flow.ReleaseLagMedianMS, out.Flow.ReleaseLagCount = medianMS(lags), len(lags)
	out.Flow.ReleaseGapMedianMS, out.Flow.ReleaseGapCount = releaseGap(rels)
	var workflow string
	if st := github.RunStats(in.runs, in.now, in.days); len(st.Workflows) > 0 {
		out.Flow.CIMedianMS = st.Workflows[0].MedianMS
		workflow = st.Workflows[0].Name
	}
	c := out.Flow.Counts
	out.Flow.Series = flowSeries(seriesInput{in: in, shipped: shipped, workflow: workflow,
		openNow: c[StageDraft] + c[StageOpen] + c[StageFix] + c[StageReady]})
	return out
}

// shipsBy says how merged work ships (PRBoard.ShipsBy), from the releases
// and tags read: one dated within shipsRecentDays is enough to say
// releases; saying there are none needs both reads.
func shipsBy(in boardInput) string {
	cut := in.now.AddDate(0, 0, -shipsRecentDays).UnixMilli()
	for _, r := range in.releases {
		if r.PublishedAt >= cut {
			return ShipsByRelease
		}
	}
	for _, t := range in.tags {
		if t.At >= cut && versionTag.MatchString(t.Name) {
			return ShipsByRelease
		}
	}
	if in.releasesRead && in.tagsRead {
		return ShipsByMerge
	}
	return ""
}

// openStage is an open pull request's stage and since when, from its
// checks as the deck read them, else from the repository's runs list.
func openStage(p github.BranchPR, live github.PR, runs []github.CIRun, c *BoardCard) (string, int64) {
	if p.Draft {
		return StageDraft, p.CreatedAt
	}
	ci, from, to := "", int64(0), int64(0)
	if live.Number != 0 {
		switch live.Checks.State {
		case "pending":
			ci = "running"
		case "fail":
			ci = "fail"
		case "no_runner":
			ci = "no_runner" // not red: GitHub never ran a job; a re-run is the fix
		case "pass":
			ci = "pass"
		case "none":
			ci = "none"
		}
		for _, k := range live.Checks.Items {
			if k.StartedAt > 0 && (from == 0 || k.StartedAt < from) {
				from = k.StartedAt
			}
			to = max(to, k.CompletedAt)
		}
		c.Review = live.Review
		c.OS = checksByOS(live.Checks.Items)
	} else if p.HeadSHA != "" {
		ci, from, to = runsState(p.HeadSHA, runs)
	}
	c.CI = ci
	if (ci == "pass" || ci == "fail") && from > 0 && to > from {
		c.CIMS = to - from
	}
	conflict := live.Number != 0 && ((live.Mergeable != nil && !*live.Mergeable) || live.MergeableState == "dirty")
	switch {
	case ci == "fail":
		c.Why = "ci"
		c.Failed = failedChecks(p.HeadSHA, live, runs)
	case conflict:
		c.Why = "conflict"
	case c.Review == "changes_requested":
		c.Why = "changes_requested"
	}
	since := func(t int64) int64 {
		if t > 0 {
			return t
		}
		return p.CreatedAt
	}
	switch {
	case c.Why != "":
		return StageFix, since(to)
	case ci == "running":
		return StageOpen, since(from)
	case ci == "pass" || ci == "none":
		return StageReady, since(to)
	}
	return StageOpen, p.CreatedAt
}

// checkOS is the OS a check's name says, as a matrix job names it: "go
// (windows-latest)", "test (ubuntu-24.04)", "build-macos".
var checkOS = []struct {
	os string
	re *regexp.Regexp
}{
	{"linux", regexp.MustCompile(`(?i)(^|[^a-z])(ubuntu|linux)`)},
	{"macos", regexp.MustCompile(`(?i)(^|[^a-z])(macos|mac|osx)([^a-z]|$)`)},
	{"windows", regexp.MustCompile(`(?i)(^|[^a-z])(windows|win)([^a-z]|$)`)},
}

// osOfCheck is the OS a check's name says, "" when it says none.
func osOfCheck(name string) string {
	for _, o := range checkOS {
		if o.re.MatchString(name) {
			return o.os
		}
	}
	return ""
}

// checksByOS groups a pull request's checks by the OS their names say. A
// check that names no OS (lint, docs, an e2e job) runs for the change as a
// whole, so it counts toward every OS the other checks name: a red lint makes
// every square red rather than leaving three green ones over a red pull
// request (2026-11-23). With no check naming an OS there is nothing to
// group, and nothing is returned.
func checksByOS(items []github.Check) []BoardOS {
	named := map[string]bool{}
	for _, k := range items {
		if k.State != "skipped" {
			if o := osOfCheck(k.Name); o != "" {
				named[o] = true
			}
		}
	}
	var out []BoardOS
	for _, o := range checkOS {
		if !named[o.os] {
			continue
		}
		b := BoardOS{OS: o.os}
		fail, running, blocked := false, false, false
		var failed, pending []github.Check
		for _, k := range items {
			if k.State == "skipped" {
				continue
			}
			if on := osOfCheck(k.Name); on != "" && on != o.os {
				continue
			}
			b.Checks++
			switch k.State {
			case "fail":
				if k.NoRunner {
					blocked = true
				} else {
					fail = true
					failed = append(failed, k)
				}
			case "pending":
				running = true
				pending = append(pending, k)
				if k.StartedAt > 0 && (b.Since == 0 || k.StartedAt < b.Since) {
					b.Since = k.StartedAt
				}
			}
		}
		switch {
		case fail:
			b.State, b.Since, b.Names = "fail", 0, checkNames(failed)
		case running:
			// Started ones first: they are what it is doing now.
			slices.SortStableFunc(pending, func(x, y github.Check) int {
				return cmpBool(x.StartedAt == 0, y.StartedAt == 0)
			})
			b.State, b.Names = "running", checkNames(pending)
		case blocked:
			b.State, b.Since = "no_runner", 0
		default:
			b.State, b.Since = "pass", 0
		}
		out = append(out, b)
	}
	return out
}

// checkNames are the first osNames distinct names of checks.
func checkNames(ks []github.Check) []string {
	var out []string
	for _, k := range ks {
		if len(out) == osNames {
			break
		}
		if k.Name != "" && !slices.Contains(out, k.Name) {
			out = append(out, k.Name)
		}
	}
	return out
}

// cmpBool orders false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// failedNames is how many failed checks a card names.
const failedNames = 3

// failedChecks names a red pull request's failed checks: from its live read,
// else the failed workflows of its head commit in the runs list.
func failedChecks(sha string, live github.PR, runs []github.CIRun) []string {
	var out []string
	add := func(name string) {
		if name != "" && len(out) < failedNames && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	if live.Number != 0 {
		for _, k := range live.Checks.Items {
			if k.State == "fail" && !k.NoRunner {
				add(k.Name)
			}
		}
		return out
	}
	for _, r := range runs {
		if r.HeadSHA == sha && r.Status == "completed" {
			switch r.Conclusion {
			case "failure", "timed_out", "startup_failure":
				add(r.Name)
			}
		}
	}
	return out
}

// runsState is a head commit's state from the runs list: running while one
// is unfinished, fail when one failed, pass when one passed; "" when the
// list has none of its runs (it holds the newest 100 only).
func runsState(sha string, runs []github.CIRun) (state string, from, to int64) {
	var running, failed, passed bool
	for _, r := range runs {
		if r.HeadSHA != sha {
			continue
		}
		if r.Status != "completed" {
			running = true
			if t := r.StartedAt; t > 0 && (from == 0 || t < from) {
				from = t
			}
			continue
		}
		to = max(to, r.UpdatedAt)
		switch r.Conclusion {
		case "failure", "timed_out", "startup_failure":
			failed = true
		case "success":
			passed = true
		}
	}
	switch {
	case running:
		return "running", from, to
	case failed:
		return "fail", from, to
	case passed:
		return "pass", from, to
	}
	return "", 0, 0
}

func sumInts(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

// medianMS is the median of xs, 0 with fewer than two (rule 6).
func medianMS(xs []int64) int64 {
	if len(xs) < 2 {
		return 0
	}
	s := append([]int64(nil), xs...)
	sort.Slice(s, func(a, b int) bool { return s[a] < s[b] })
	if n := len(s); n%2 == 1 {
		return s[n/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

// releaseGapMin is how many gaps between releases a median needs (rule 6).
const releaseGapMin = 3

// releaseGap is the median gap between consecutive releases (rels oldest
// first) and how many gaps there are; the median is 0 with fewer than
// releaseGapMin. Releases without a publish stamp are skipped.
func releaseGap(rels []github.RepoRelease) (int64, int) {
	var gaps []int64
	var prev int64
	for _, r := range rels {
		if r.PublishedAt <= 0 {
			continue
		}
		if prev > 0 && r.PublishedAt > prev {
			gaps = append(gaps, r.PublishedAt-prev)
		}
		prev = r.PublishedAt
	}
	if len(gaps) < releaseGapMin {
		return 0, len(gaps)
	}
	return medianMS(gaps), len(gaps)
}

// prRefs is the pull requests as SpendByPR takes them: for a head branch two
// share, the open one first, then the most recently updated (prs' order).
func prRefs(prs []github.BranchPR) []store.PRRef {
	out := make([]store.PRRef, 0, len(prs))
	for _, p := range prs {
		if p.State == "open" {
			out = append(out, store.PRRef{URL: p.URL, Branch: p.Head})
		}
	}
	for _, p := range prs {
		if p.State != "open" {
			out = append(out, store.PRRef{URL: p.URL, Branch: p.Head})
		}
	}
	return out
}

// composeBoard reads what the board needs beyond the tab's own list and
// runs: the newest releases, the open pull requests' checks and the
// recorded agent work. GitHub is asked under gh, the store under ctx, so a
// slow GitHub leaves cards marked stale instead of failing the whole answer.
// A failed release list is no releases, not an error.
func (s *Server) composeBoard(ctx, gh context.Context, repo github.Repo, repoRoot, localDefault string, prs []github.BranchPR, runs []github.CIRun, now time.Time) (*PRBoard, error) {
	in := boardInput{prs: prs, runs: runs, now: now, days: github.StatsDays, live: map[int]github.PR{}, stale: map[int]bool{}, listedAll: len(prs) < 50}
	if rels, e := s.d.GitHub.RepoReleases(gh, repo); e == nil {
		in.releases, in.releasesRead = rels, true
	}
	if repoRoot != "" {
		if tags, e := relplan.Tags(ctx, repoRoot); e == nil {
			in.tags, in.tagsRead = tags, true
		}
	}
	if def, e := s.defaultBranch(gh, repo, localDefault); e == nil {
		in.defaultBranch = def
	}
	var open []github.BranchPR
	for _, p := range prs {
		if p.State == "open" && len(open) < boardLivePRs {
			open = append(open, p)
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, boardLiveParallel)
	for _, p := range open {
		wg.Add(1)
		go func(p github.BranchPR) {
			defer wg.Done()
			var live github.PR
			var stale bool
			select {
			case sem <- struct{}{}:
				var e *github.Error
				live, e = s.d.GitHub.PullByURL(gh, p.URL)
				<-sem
				// PullByURL hands back its last good read with the refusal
				// beside it when the read fails.
				stale = e != nil || live.Error != nil
				if e != nil {
					live = github.PR{}
				}
			case <-gh.Done():
				stale = true
			}
			if live.Number == 0 {
				if c, _, ok := s.d.GitHub.CachedPull(p.URL); ok {
					live = c
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if live.Number != 0 {
				in.live[p.Number] = live
			}
			if stale {
				in.stale[p.Number] = true
			}
		}(p)
	}
	wg.Wait()
	spend, err := store.SpendByPR(ctx, s.d.Store.DB(), repoRoot, prRefs(prs), s.slugOf)
	if err != nil {
		return nil, err
	}
	in.spend = spend
	b := buildBoard(in)
	return &b, nil
}
