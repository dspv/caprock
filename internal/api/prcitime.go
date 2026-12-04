package api

import (
	"path"
	"sort"
	"strings"

	"github.com/dspv/caprock/internal/github"
)

// The CI run time beside a merged pull request's and a release's agent cost
// in the right panel (owner, 2026-12-04): how long the CI workflow ran for
// the pull request, and the release workflow for the release. Read from the
// runs list the board is already composed from (github.RepoRuns: the
// repository's newest 100 runs, every workflow and event), so nothing more is
// asked of GitHub. That list carries each run's latest attempt only: a re-run
// is one run with its attempt number, the earlier attempts' times are not in
// it and are not read.

// The workflow files whose runs are timed, by file name.
const (
	prWorkflowFile      = "ci.yml"
	releaseWorkflowFile = "release.yml"
)

// RunTime is how long a workflow ran for a pull request or a release.
type RunTime struct {
	// MS is the newest successful run's span, run_started_at to its end
	// (updated_at, GitHub's own stamps, as every run time here); absent when
	// no run finished green.
	MS int64 `json:"ms,omitempty"`
	// Runs are all its runs in the list, newest first: each with its result
	// and its span once finished.
	Runs []RunSpan `json:"runs"`
}

// RunSpan is one run of a RunTime.
type RunSpan struct {
	ID int64 `json:"id"`
	// Attempt is the run's latest attempt; above 1 it was re-run.
	Attempt    int    `json:"attempt,omitempty"`
	Event      string `json:"event,omitempty"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	StartedAt  int64  `json:"started_at,omitempty"`
	// MS is its span once completed with both stamps; absent while it runs.
	MS  int64  `json:"ms,omitempty"`
	URL string `json:"url,omitempty"`
}

// isWorkflow says whether a run is of the workflow in file name (its path
// ".github/workflows/ci.yml", a ref after "@" ignored).
func isWorkflow(r github.CIRun, name string) bool {
	p, _, _ := strings.Cut(r.Path, "@")
	return p != "" && path.Base(p) == name
}

// runSpan is a finished run's wall-clock span, 0 while it runs or without
// both stamps: no figure is made up for a run without an end.
func runSpan(r github.CIRun) int64 {
	if r.Status != "completed" || r.StartedAt <= 0 || r.UpdatedAt < r.StartedAt {
		return 0
	}
	return r.UpdatedAt - r.StartedAt
}

// runTime is the RunTime of runs, nil when there are none.
func runTime(runs []github.CIRun) *RunTime {
	if len(runs) == 0 {
		return nil
	}
	at := func(r github.CIRun) int64 {
		if r.StartedAt > 0 {
			return r.StartedAt
		}
		return r.CreatedAt
	}
	sort.SliceStable(runs, func(a, b int) bool { return at(runs[a]) > at(runs[b]) })
	out := &RunTime{Runs: make([]RunSpan, 0, len(runs))}
	for _, r := range runs {
		ms := runSpan(r)
		if out.MS == 0 && r.Conclusion == "success" && ms > 0 {
			out.MS = ms
		}
		out.Runs = append(out.Runs, RunSpan{ID: r.ID, Attempt: r.Attempt, Event: r.Event, Status: r.Status,
			Conclusion: r.Conclusion, StartedAt: r.StartedAt, MS: ms, URL: r.HTMLURL})
	}
	return out
}

// prRunTime is the CI workflow's runs for a merged pull request: those on its
// head commit, and those on its head branch made while it was open (the
// commits before its last); nil when the list has none of them. The green
// one timed is the newest green, so a red run re-run green counts as green.
func prRunTime(p github.BranchPR, runs []github.CIRun) *RunTime {
	if p.HeadSHA == "" && p.Head == "" {
		return nil
	}
	var mine []github.CIRun
	for _, r := range runs {
		if !isWorkflow(r, prWorkflowFile) {
			continue
		}
		onHead := p.HeadSHA != "" && r.HeadSHA == p.HeadSHA
		// A fork's "master" is not the base's: the base branch's own runs are never its.
		onBranch := p.Head != "" && p.Head != p.Base && r.HeadBranch == p.Head &&
			r.CreatedAt >= p.CreatedAt && (p.MergedAt == 0 || r.CreatedAt <= p.MergedAt)
		if onHead || onBranch {
			mine = append(mine, r)
		}
	}
	return runTime(mine)
}

// releaseRunTime is the release workflow's runs for a release's tag (GitHub
// names a tag push's tag in head_branch); nil when the list has none.
func releaseRunTime(tag string, runs []github.CIRun) *RunTime {
	if tag == "" {
		return nil
	}
	var mine []github.CIRun
	for _, r := range runs {
		if isWorkflow(r, releaseWorkflowFile) && r.HeadBranch == tag {
			mine = append(mine, r)
		}
	}
	return runTime(mine)
}
