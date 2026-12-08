package github

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// RedRun is a workflow whose newest run on a branch finished red: what the
// Jarvis digest's CI row names (.ai/03-contracts.md § Jarvis).
type RedRun struct {
	// Workflow is the run's name; Job the first failed job's, "" when the
	// read that kept the run listed no jobs.
	Workflow string `json:"workflow"`
	Job      string `json:"job,omitempty"`
	// URL is the failed job's page on GitHub, else the run's.
	URL string `json:"url,omitempty"`
	// At is when the run finished (its updated_at, unix ms).
	At     int64  `json:"at"`
	SHA    string `json:"sha,omitempty"`
	Branch string `json:"branch"`
}

// KeptRedOnBranch is the red workflows of a branch from what Caprock already
// read, however it was asked: the default branch's CI (MainCI, with its
// jobs) when it was read for that branch, else the repository's newest runs
// (RepoRuns, without jobs). Nothing is sent to GitHub. at is when that read
// was made; ok is false when neither was. With branch "" — a project whose
// default branch is not recorded — the newest kept MainCI read of the
// repository answers (MainCI is only asked for a default branch), and the
// runs list, which needs a branch to filter on, does not.
func (s *Service) KeptRedOnBranch(repo Repo, branch string) (reds []RedRun, at time.Time, ok bool) {
	s.repoCI.mu.Lock()
	s.repoCI.lazy()
	e, have := s.repoCI.main[repo.FullName()+"@"+branch]
	if branch == "" {
		prefix := repo.FullName() + "@"
		for k, v := range s.repoCI.main {
			if strings.HasPrefix(k, prefix) && (!have || v.at.After(e.at)) {
				e, have = v, true
			}
		}
	}
	s.repoCI.mu.Unlock()
	if have {
		return RedOnBranch(e.ci.Runs, e.ci.Branch), e.at, true
	}
	if branch == "" {
		return nil, time.Time{}, false
	}
	s.repoRuns.mu.Lock()
	r, have := s.repoRuns.m[repo.FullName()]
	s.repoRuns.mu.Unlock()
	if have {
		return RedOnBranch(r.runs, branch), r.at, true
	}
	return nil, time.Time{}, false
}

// RedOnBranch takes the newest run of each workflow on the branch and keeps
// those that finished red (failure, timed out, could not start). A workflow
// whose newest run is still going is not red: its fix may be in it. A run
// that failed only for jobs GitHub never gave a machine (noRunnerOnly) is
// not red either: its code was not tested. Newest first.
func RedOnBranch(runs []CIRun, branch string) []RedRun {
	sorted := append([]CIRun(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CreatedAt > sorted[j].CreatedAt })
	seen := map[string]bool{}
	out := []RedRun{}
	for _, r := range sorted {
		if r.HeadBranch != branch {
			continue
		}
		key := workflowKey(r)
		if seen[key] {
			continue
		}
		seen[key] = true
		if isRed, known := red(r); !known || !isRed || noRunnerOnly(r) {
			continue
		}
		rr := RedRun{Workflow: r.Name, URL: r.HTMLURL, At: r.UpdatedAt, SHA: r.HeadSHA, Branch: branch}
		if rr.At == 0 {
			rr.At = r.CreatedAt
		}
		for _, j := range r.Jobs {
			if j.Status == "completed" && (j.Conclusion == "failure" || j.Conclusion == "timed_out") {
				rr.Job = j.Name
				if j.HTMLURL != "" {
					rr.URL = j.HTMLURL
				}
				break
			}
		}
		out = append(out, rr)
	}
	return out
}

// workflowKey tells one workflow from another: its id, else its file, else
// its name.
func workflowKey(r CIRun) string {
	switch {
	case r.WorkflowID != 0:
		return "id:" + strconv.FormatInt(r.WorkflowID, 10)
	case r.Path != "":
		return "path:" + r.Path
	}
	return "name:" + r.Name
}
