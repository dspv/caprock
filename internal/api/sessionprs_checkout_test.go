package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// A session's pull request is found by the branch a checkout it works in is
// on, wherever that checkout lives (owner, 2026-12-01: a session started in
// one repository edited a worktree of another outside its folder, pushed it
// with `git -C <dir> push -q`, which records no branch, and its CI block said
// "no PR yet" while the branch's pull request was open). Real repositories
// and a linked worktree outside the repository's folder, in a temp HOME; the
// fake GitHub lists #17 open on feat/new and #15 merged long ago on feat/old.
func TestSessionPRsFoundByCheckoutBranch(t *testing.T) {
	var lists atomic.Int32
	var listDown atomic.Bool
	s, _, _, repo, _, _ := githubServer(t, branchPRRoutes(&lists, &listDown))
	ctx := context.Background()
	db := s.d.Store.DB()
	git := func(a ...string) {
		t.Helper()
		c := exec.Command("git", a...)
		c.Env = s.d.Projects.Env()
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", a, err, out)
		}
	}
	// Worktrees of ada/repo beside it, not under it, the way
	// ~/dev/caprock-wt-teams sits beside ~/dev/caprock.
	base := filepath.Dir(filepath.Dir(repo))
	wtNew := filepath.Join(base, "elsewhere", "repo-wt-new")
	wtOld := filepath.Join(base, "elsewhere", "repo-wt-old")
	git("-C", repo, "worktree", "add", "-q", "-b", "feat/new", wtNew)
	git("-C", repo, "worktree", "add", "-q", "-b", "feat/old", wtOld)
	// Another repository on its default branch: where the second session started.
	other := filepath.Join(base, "dev", "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	git("-C", other, "init", "-q", "-b", "main")
	git("-C", other, "commit", "-q", "--allow-empty", "-m", "init")
	git("-C", other, "remote", "add", "origin", "https://github.com/ada/other.git")

	for _, x := range []struct{ id, cwd string }{{"inwt", wtNew}, {"edits", other}, {"old", other}, {"none", other}} {
		if err := store.UpsertSession(ctx, db, x.id, store.SessionPatch{Cwd: x.cwd, Agent: "claude", StartedAt: 1000, LastEventAt: 9000}); err != nil {
			t.Fatal(err)
		}
	}
	// "edits" wrote a file in the feat/new worktree by its absolute path; "old"
	// one in the feat/old worktree, whose pull request merged weeks ago.
	if _, err := store.TouchFile(ctx, db, "edits", filepath.Join(wtNew, "internal", "x.go"), 8000); err != nil {
		t.Fatal(err)
	}
	if _, err := store.TouchFile(ctx, db, "old", filepath.Join(wtOld, "y.go"), 8000); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, machine, "", "POST", "/v1/github/connect", `{"source":"token","token":"ghp_good"}`); w.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", w.Code, w.Body.String())
	}
	prsOf := func(id string) SessionPRs {
		t.Helper()
		w := call(t, s, machine, "", "GET", "/v1/sessions/"+id+"/prs", "")
		var got SessionPRs
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", id, w.Code, w.Body.String())
		}
		return got
	}

	// Its own directory is the worktree, on feat/new: #17, read live, and its CI.
	got := prsOf("inwt")
	if len(got.PRs) != 1 || got.PRs[0].Number != 17 || got.PRs[0].Live == nil || got.PRs[0].Live.State != "open" || got.PRs[0].LastAt != 9000 {
		t.Fatalf("session in the worktree: %+v", got.PRs)
	}
	w := call(t, s, machine, "", "GET", "/v1/sessions/inwt/ci", "")
	var ci SessionCI
	if err := json.Unmarshal(w.Body.Bytes(), &ci); err != nil || w.Code != http.StatusOK {
		t.Fatalf("ci: %d %s", w.Code, w.Body.String())
	}
	if ci.PR == nil || ci.PR.Number != 17 || ci.PR.Repo != "ada/repo" {
		t.Fatalf("ci picked %+v", ci.PR)
	}

	// Started in another repository, editing the worktree: #17 of ada/repo,
	// as of the edit.
	got = prsOf("edits")
	if len(got.PRs) != 1 || got.PRs[0].Number != 17 || got.PRs[0].URL != "https://github.com/ada/repo/pull/17" || got.PRs[0].LastAt != 8000 {
		t.Fatalf("session editing the worktree: %+v", got.PRs)
	}

	// A branch whose only pull request merged weeks ago names none.
	if got = prsOf("old"); len(got.PRs) != 0 {
		t.Fatalf("old merged branch: %+v", got.PRs)
	}
	// Its own directory on the default branch, nothing edited elsewhere: none.
	if got = prsOf("none"); len(got.PRs) != 0 {
		t.Fatalf("on the default branch: %+v", got.PRs)
	}
}

// CheckoutTop stops at a linked worktree's own top, not the repository that
// owns it: that is where its branch is checked out.
func TestCheckoutTopOfAWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	wt := filepath.Join(base, "repo-wt")
	env := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	for _, a := range [][]string{{"init", "-q", "-b", "main", repo}, {"-C", repo, "commit", "-q", "--allow-empty", "-m", "init"}, {"-C", repo, "worktree", "add", "-q", "-b", "feat/x", wt}} {
		c := exec.Command("git", a...)
		c.Env = env
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", a, err, out)
		}
	}
	deep := filepath.Join(wt, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	top, ok := store.CheckoutTop(deep)
	if !ok || dirKey(top) != dirKey(wt) {
		t.Fatalf("CheckoutTop(%s) = %q %v, want %s", deep, top, ok, wt)
	}
	if b, ok := store.BranchAt(deep); !ok || b != "feat/x" {
		t.Fatalf("BranchAt = %q %v", b, ok)
	}
}
