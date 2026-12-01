package team

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestRealGitCommitsByAuthorAndWindow(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	run := func(env []string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(cmd.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run(nil, "init", "-q")
	at := func(who string, ts time.Time) []string {
		d := ts.Format(time.RFC3339)
		return []string{"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=" + who, "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=" + who,
			"GIT_AUTHOR_DATE=" + d, "GIT_COMMITTER_DATE=" + d}
	}
	run(at("me@ex.com", t0.Add(10*time.Minute)), "commit", "-q", "--allow-empty", "-m", "mine, inside")
	run(at("other@ex.com", t0.Add(20*time.Minute)), "commit", "-q", "--allow-empty", "-m", "someone else's")
	run(at("me@ex.com", t0.Add(3*time.Hour)), "commit", "-q", "--allow-empty", "-m", "mine, outside")

	cs := RealGit().Commits(context.Background(), dir, "me@ex.com", t0, t0.Add(time.Hour))
	if len(cs) != 1 || len(cs[0].SHA) != 40 || !cs[0].At.Equal(t0.Add(10*time.Minute)) {
		t.Fatalf("commits = %+v", cs)
	}
}
