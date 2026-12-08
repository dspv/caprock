package github

import (
	"testing"
	"time"
)

// The newest run of each workflow on the branch decides: red when it
// finished red, not when a newer one is still going, never for another
// branch, and not for jobs GitHub never gave a machine.
func TestRedOnBranch(t *testing.T) {
	run := func(id, wf int64, name, branch, status, concl string, created int64, jobs ...CIJob) CIRun {
		return CIRun{ID: id, WorkflowID: wf, Name: name, HeadBranch: branch, Status: status, Conclusion: concl,
			CreatedAt: created, UpdatedAt: created + 10, HTMLURL: "https://github.com/a/b/actions/runs/1", HeadSHA: "abc", Jobs: jobs}
	}
	failed := CIJob{Name: "test (windows)", Status: "completed", Conclusion: "failure", HTMLURL: "https://github.com/a/b/job/9"}
	runs := []CIRun{
		run(1, 1, "CI", "main", "completed", "success", 100),
		run(2, 1, "CI", "main", "completed", "failure", 200, CIJob{Name: "lint", Status: "completed", Conclusion: "success"}, failed),
		run(3, 2, "Docs", "main", "completed", "failure", 300),
		run(4, 2, "Docs", "main", "in_progress", "", 400),
		run(5, 3, "Release", "feat/x", "completed", "failure", 500),
		run(6, 4, "Nightly", "main", "completed", "cancelled", 600),
		run(7, 5, "Queue", "main", "completed", "failure", 700, CIJob{Name: "mac", Status: "completed", Conclusion: "failure", NoRunner: true}),
	}
	got := RedOnBranch(runs, "main")
	if len(got) != 1 {
		t.Fatalf("red: %+v", got)
	}
	want := RedRun{Workflow: "CI", Job: "test (windows)", URL: "https://github.com/a/b/job/9", At: 210, SHA: "abc", Branch: "main"}
	if got[0] != want {
		t.Fatalf("got %+v, want %+v", got[0], want)
	}
	// Fixed by a newer green run: nothing.
	if got := RedOnBranch(append(runs, run(8, 1, "CI", "main", "completed", "success", 800)), "main"); len(got) != 0 {
		t.Fatalf("after the fix: %+v", got)
	}
}

// Only what was kept is read: the default branch's CI when MainCI read it,
// else the repository's runs list; neither, no answer.
func TestKeptRedOnBranch(t *testing.T) {
	s := &Service{}
	repo := Repo{Owner: "a", Name: "b"}
	if _, _, ok := s.KeptRedOnBranch(repo, "main"); ok {
		t.Fatal("nothing kept, yet an answer")
	}
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	s.repoRuns.m = map[string]repoRunsEntry{"a/b": {at: at, runs: []CIRun{{WorkflowID: 1, Name: "CI", HeadBranch: "main", Status: "completed", Conclusion: "failure", CreatedAt: 5}}}}
	red, got, ok := s.KeptRedOnBranch(repo, "main")
	if !ok || !got.Equal(at) || len(red) != 1 || red[0].Workflow != "CI" || red[0].Job != "" {
		t.Fatalf("from the runs list: %v %v %+v", ok, got, red)
	}
	// No branch recorded: the runs list cannot be filtered.
	if _, _, ok := s.KeptRedOnBranch(repo, ""); ok {
		t.Fatal("the runs list answered without a branch")
	}
	// MainCI's read wins, and answers without a branch too.
	s.repoCI.mu.Lock()
	s.repoCI.lazy()
	s.repoCI.main["a/b@master"] = mainEntry{at: at.Add(time.Hour), ci: CI{Branch: "master", Runs: []CIRun{{WorkflowID: 2, Name: "Build", HeadBranch: "master", Status: "completed", Conclusion: "timed_out", CreatedAt: 7,
		Jobs: []CIJob{{Name: "linux", Status: "completed", Conclusion: "timed_out"}}}}}}
	s.repoCI.mu.Unlock()
	for _, b := range []string{"master", ""} {
		red, got, ok = s.KeptRedOnBranch(repo, b)
		if !ok || !got.Equal(at.Add(time.Hour)) || len(red) != 1 || red[0].Workflow != "Build" || red[0].Job != "linux" || red[0].Branch != "master" {
			t.Fatalf("branch %q: %v %v %+v", b, ok, got, red)
		}
	}
}
