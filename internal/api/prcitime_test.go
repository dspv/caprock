package api

import (
	"testing"
	"time"

	"github.com/dspv/caprock/internal/github"
)

const ciPath = ".github/workflows/ci.yml"
const relPath = ".github/workflows/release.yml"

func ciRun(id int64, path, branch, sha, status, conclusion string, attempt int, created, started, updated int64) github.CIRun {
	return github.CIRun{ID: id, Path: path, HeadBranch: branch, HeadSHA: sha, Status: status, Conclusion: conclusion,
		Attempt: attempt, CreatedAt: created, StartedAt: started, UpdatedAt: updated, Event: "pull_request"}
}

// The newest green run of ci.yml is the time, re-runs and red runs listed
// with it; other workflows and the base branch's runs are not its.
func TestPRRunTimePicksTheNewestGreenRun(t *testing.T) {
	p := github.BranchPR{Number: 7, State: "merged", Base: "master", Head: "feat/x", HeadSHA: "bbb", CreatedAt: 1_000, MergedAt: 90_000}
	runs := []github.CIRun{
		// An earlier commit's run, green, on the branch while it was open.
		ciRun(1, ciPath, "feat/x", "aaa", "completed", "success", 1, 2_000, 2_000, 9_000),
		// The head commit's run: red once, re-run green (attempt 2).
		ciRun(2, ciPath, "feat/x", "bbb", "completed", "success", 2, 10_000, 30_000, 42_000),
		// The head commit's other ci.yml run, red.
		ciRun(3, ciPath, "feat/x", "bbb", "completed", "failure", 1, 11_000, 11_000, 15_000),
		// Another workflow on the same commit.
		ciRun(4, ".github/workflows/docs.yml", "feat/x", "bbb", "completed", "success", 1, 10_000, 10_000, 99_000),
		// master's own push run.
		ciRun(5, ciPath, "master", "ccc", "completed", "success", 1, 91_000, 91_000, 99_000),
		// The branch name reused after the merge.
		ciRun(6, ciPath, "feat/x", "ddd", "completed", "success", 1, 95_000, 95_000, 99_500),
	}
	got := prRunTime(p, runs)
	if got == nil {
		t.Fatal("no run time")
	}
	if got.MS != 12_000 {
		t.Fatalf("MS = %d, want 12000 (the re-run green run, its start to its end)", got.MS)
	}
	if len(got.Runs) != 3 {
		t.Fatalf("runs = %+v, want 3 (ids 2, 3, 1)", got.Runs)
	}
	if got.Runs[0].ID != 2 || got.Runs[0].Attempt != 2 || got.Runs[1].ID != 3 || got.Runs[1].Conclusion != "failure" || got.Runs[1].MS != 4_000 || got.Runs[2].ID != 1 {
		t.Fatalf("runs = %+v, want newest first: 2 (attempt 2), 3 (failure, 4s), 1", got.Runs)
	}
}

// A run still going, or without an end stamp, has no duration; with no green
// run finished there is no time at all.
func TestPRRunTimeRunWithoutEnd(t *testing.T) {
	p := github.BranchPR{Number: 8, State: "merged", Base: "master", Head: "fix/y", HeadSHA: "eee", CreatedAt: 1_000, MergedAt: 50_000}
	runs := []github.CIRun{
		ciRun(1, ciPath, "fix/y", "eee", "in_progress", "", 1, 5_000, 5_000, 20_000),
		ciRun(2, ciPath, "fix/y", "eee", "completed", "success", 1, 4_000, 0, 20_000),
	}
	got := prRunTime(p, runs)
	if got == nil || len(got.Runs) != 2 {
		t.Fatalf("got %+v, want both runs listed", got)
	}
	if got.MS != 0 {
		t.Fatalf("MS = %d, want 0: no green run with both stamps", got.MS)
	}
	for _, r := range got.Runs {
		if r.MS != 0 {
			t.Fatalf("run %d has MS %d, want none", r.ID, r.MS)
		}
	}
	if prRunTime(github.BranchPR{Number: 9, Head: "other", HeadSHA: "zzz", Base: "master"}, runs) != nil {
		t.Fatal("a pull request with none of its runs listed has a run time")
	}
}

// A release's time is its tag's release.yml run.
func TestReleaseRunTime(t *testing.T) {
	runs := []github.CIRun{
		ciRun(1, relPath, "v0.2.0", "s2", "completed", "success", 1, 100, 100, 600_100),
		ciRun(2, relPath, "v0.1.0", "s1", "completed", "success", 1, 50, 50, 1_000),
		ciRun(3, ciPath, "v0.2.0", "s2", "completed", "success", 1, 100, 100, 900),
		ciRun(4, relPath+"@refs/tags/v0.3.0", "v0.3.0", "s3", "in_progress", "", 1, 200, 200, 300),
	}
	got := releaseRunTime("v0.2.0", runs)
	if got == nil || got.MS != 600_000 || len(got.Runs) != 1 || got.Runs[0].ID != 1 {
		t.Fatalf("got %+v, want run 1 at 600000 ms", got)
	}
	running := releaseRunTime("v0.3.0", runs)
	if running == nil || running.MS != 0 || len(running.Runs) != 1 || running.Runs[0].MS != 0 {
		t.Fatalf("got %+v, want the running run listed without a time", running)
	}
	if releaseRunTime("v9.9.9", runs) != nil {
		t.Fatal("a tag with no run has a run time")
	}
}

// The board carries the times on merged cards and on releases only.
func TestBoardCarriesRunTimes(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	prs := []github.BranchPR{
		{Number: 1, URL: "u1", State: "merged", Base: "master", Head: "a", HeadSHA: "s1", CreatedAt: ms(5 * time.Hour), MergedAt: ms(3 * time.Hour)},
		{Number: 2, URL: "u2", State: "open", Base: "master", Head: "b", HeadSHA: "s2", CreatedAt: ms(2 * time.Hour)},
	}
	runs := []github.CIRun{
		ciRun(10, ciPath, "a", "s1", "completed", "success", 1, ms(4*time.Hour), ms(4*time.Hour), ms(4*time.Hour)+300_000),
		ciRun(11, ciPath, "b", "s2", "completed", "success", 1, ms(time.Hour), ms(time.Hour), ms(time.Hour)+200_000),
		ciRun(12, relPath, "v1.0.0", "s9", "completed", "success", 1, ms(2*time.Hour), ms(2*time.Hour), ms(2*time.Hour)+420_000),
	}
	rels := []github.RepoRelease{{Tag: "v1.0.0", PublishedAt: ms(90 * time.Minute)}}
	b := buildBoard(boardInput{prs: prs, runs: runs, releases: rels, releasesRead: true, defaultBranch: "master", now: now, days: 14, live: map[int]github.PR{}, stale: map[int]bool{}})
	for _, c := range b.Cards {
		switch c.Number {
		case 1:
			if c.CIRun == nil || c.CIRun.MS != 300_000 {
				t.Fatalf("merged card's run time = %+v, want 300000", c.CIRun)
			}
		case 2:
			if c.CIRun != nil {
				t.Fatalf("open card has a run time %+v", c.CIRun)
			}
		}
	}
	if len(b.Releases) != 1 || b.Releases[0].CIRun == nil || b.Releases[0].CIRun.MS != 420_000 {
		t.Fatalf("release run time = %+v, want 420000", b.Releases)
	}
}
