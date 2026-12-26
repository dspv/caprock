package api

import (
	"context"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/gitremote"
)

// git is asked again when the repository's files moved or the answer is old,
// and otherwise the kept answer stands.
func TestRepoCacheAsksGitOnlyWhenTheRepositoryChanged(t *testing.T) {
	now := time.Unix(1000, 0)
	stamp, asked, known := "a", 0, true
	c := newRepoCache()
	c.now = func() time.Time { return now }
	c.stamp = func(string) string { return stamp }
	c.lookup = func(_ context.Context, dir string) (gitremote.Repo, bool) {
		asked++
		return gitremote.Repo{Root: dir, Branch: stamp}, known
	}
	step := func(what string, after time.Duration, want int) {
		t.Helper()
		now = now.Add(after)
		if r, _ := c.get(context.Background(), "/r"); asked != want || r.Branch != stamp {
			t.Errorf("%s: git asked %d times, want %d; branch %q", what, asked, want, r.Branch)
		}
	}
	step("first", 0, 1)
	step("at once", time.Second, 1)
	step("unchanged", 2*repoTTL, 1)
	stamp = "b"
	step("another branch", 2*repoTTL, 2)
	step("unchanged again", 2*repoTTL, 2)
	step("old", repoMaxAge, 3)
	stamp = ""
	step("no stamp", 2*repoTTL, 4)
	step("no stamp again", 2*repoTTL, 5)
	stamp, known = "c", false
	step("not a repository", 2*repoTTL, 6)
	step("still not one", 2*repoTTL, 7)
}
