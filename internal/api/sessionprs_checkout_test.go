package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/gitremote"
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
	// The composed answer is under test, not the quick one. Composing for a
	// session runs gitremote.Lookup in each checkout it has not read yet —
	// five git processes — which on a Windows runner (about 130 ms a git
	// process) outlasts deckBudget (300 ms), and the request then gets the
	// recorded pull requests alone: none, for a session that never ran `gh pr`
	// (master's windows-latest, run 46697422827: "session editing the
	// worktree: []"). TestSessionPRsComposedNotQuick pins that cause on every OS.
	s.deck.budget = 10 * time.Second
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

// A composition slower than deckBudget — git on Windows, the first time a
// checkout is read — answers the recorded pull requests at once, marked
// refreshing, and the next poll (the deck asks again after 1.5 s) finds the
// edited worktree's #17. No git: the lookups are stand-ins, the session's
// own one slow, so this runs the same on every OS.
func TestSessionPRsComposedNotQuick(t *testing.T) {
	var lists atomic.Int32
	var listDown atomic.Bool
	s, _, _, _, _, _ := githubServer(t, branchPRRoutes(&lists, &listDown))
	s.deck.budget = 50 * time.Millisecond
	ctx := context.Background()
	base := t.TempDir()
	home := filepath.Join(base, "dev", "other")
	wt := filepath.Join(base, "elsewhere", "repo-wt-new")
	for _, d := range []string{home, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, ".git"), []byte("gitdir: x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.repos.lookup = func(_ context.Context, dir string) (gitremote.Repo, bool) {
		if filepath.Base(dir) == "other" {
			time.Sleep(300 * time.Millisecond)
			return gitremote.Repo{Root: dir, URL: "https://github.com/ada/other", Branch: "main", DefaultBranch: "main"}, true
		}
		return gitremote.Repo{Root: dir, URL: "https://github.com/ada/repo", Branch: "feat/new", DefaultBranch: "main"}, true
	}
	if err := store.UpsertSession(ctx, s.d.Store.DB(), "edits", store.SessionPatch{Cwd: home, Agent: "claude", StartedAt: 1000, LastEventAt: 9000}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.TouchFile(ctx, s.d.Store.DB(), "edits", filepath.Join(wt, "x.go"), 8000); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, machine, "", "POST", "/v1/github/connect", `{"source":"token","token":"ghp_good"}`); w.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", w.Code, w.Body.String())
	}
	get := func() SessionPRs {
		t.Helper()
		w := call(t, s, machine, "", "GET", "/v1/sessions/edits/prs", "")
		var got SessionPRs
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return got
	}
	if got := get(); !got.Refreshing || len(got.PRs) != 0 {
		t.Fatalf("first answer should be the quick one, refreshing: %+v", got)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := get()
		if !got.Refreshing {
			if len(got.PRs) != 1 || got.PRs[0].Number != 17 || got.PRs[0].LastAt != 8000 {
				t.Fatalf("composed answer: %+v", got.PRs)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("never composed")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// pathKey spells Windows paths the same on every OS: Linux and macOS CI catch
// a regression in how a path recorded on Windows compares.
func TestPathKeyWindowsShapes(t *testing.T) {
	for _, c := range []struct {
		in   string
		fold bool
		want string
	}{
		{`C:\Users\runneradmin\dev\repo`, false, "c:/Users/runneradmin/dev/repo"},
		{`c:/Users/runneradmin/dev/repo/`, false, "c:/Users/runneradmin/dev/repo"},
		{`C:\Users\runneradmin\dev\repo\.\internal\..`, false, "c:/Users/runneradmin/dev/repo"},
		{`C:/Users\runneradmin//dev\repo`, false, "c:/Users/runneradmin/dev/repo"},
		{`C:\Users\RunnerAdmin\Dev\Repo`, true, "c:/users/runneradmin/dev/repo"},
		{`D:\`, false, "d:"},
		{`/private/var/folders/x/repo/`, false, "/private/var/folders/x/repo"},
		{`/Users/Ada/Dev`, true, "/users/ada/dev"},
		{` `, false, ""},
	} {
		if got := pathKey(c.in, c.fold); got != c.want {
			t.Errorf("pathKey(%q, %v) = %q, want %q", c.in, c.fold, got, c.want)
		}
	}
	// One checkout, spelled the way git prints it and the way an agent wrote
	// a file under it, is one key.
	for _, pair := range [][2]string{
		{`C:/Users/runneradmin/dev/repo`, `c:\Users\runneradmin\dev\repo\`},
		{`C:\Users\runneradmin\dev\repo`, `C:/Users/runneradmin/dev/x/../repo`},
	} {
		if a, b := pathKey(pair[0], true), pathKey(pair[1], true); a != b {
			t.Errorf("%q and %q: %q != %q", pair[0], pair[1], a, b)
		}
	}
}

// A file the session edited in its own checkout, by a path spelled another
// way than git prints the checkout (a symbolic link here; on Windows an 8.3
// short name such as RUNNER~1, on macOS /var for /private/var), is not
// another checkout: it takes none of sessionCheckoutsMax's places.
func TestSessionCheckoutsOwnCheckoutByAnotherSpelling(t *testing.T) {
	s, _, _, _, _, _ := githubServer(t, fakeRoutes)
	ctx := context.Background()
	base := t.TempDir()
	repo := filepath.Join(base, "dev", "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git"), []byte("gitdir: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(repo, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("no symbolic links without the privilege:", err)
		}
		t.Fatal(err)
	}
	if err := store.UpsertSession(ctx, s.d.Store.DB(), "s", store.SessionPatch{Cwd: repo, Agent: "claude", StartedAt: 1000, LastEventAt: 9000}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.TouchFile(ctx, s.d.Store.DB(), "s", filepath.Join(link, "x.go"), 8000); err != nil {
		t.Fatal(err)
	}
	if got := s.sessionCheckouts(ctx, "s", repo, true); len(got) != 0 {
		t.Fatalf("own checkout counted again: %+v", got)
	}
	// The real path of the checkout, as git prints it, the same.
	resolved, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.sessionCheckouts(ctx, "s", resolved, true); len(got) != 0 {
		t.Fatalf("own checkout by its real path counted again: %+v", got)
	}
}
