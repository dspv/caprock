package gitdiff

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if _, err := Diff(context.Background(), dir); !errors.Is(err, ErrNotARepo) {
		t.Fatalf("non-repo: %v", err)
	}
	run(t, dir, "init", "-q")
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o600)
	run(t, dir, "add", "a.txt")
	run(t, dir, "commit", "-q", "-m", "init")
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\nthree\nfour\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "new.txt"), []byte("hi\n"), 0o600)
	res, err := Diff(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 2 {
		t.Fatalf("files: %+v", res.Files)
	}
	var mod, unt *FileDiff
	for i := range res.Files {
		switch res.Files[i].Path {
		case "a.txt":
			mod = &res.Files[i]
		case "new.txt":
			unt = &res.Files[i]
		}
	}
	if mod == nil || mod.Status != "modified" || mod.Additions != 2 || mod.Deletions != 1 || mod.Patch == "" {
		t.Fatalf("modified: %+v", mod)
	}
	if unt == nil || unt.Status != "untracked" {
		t.Fatalf("untracked: %+v", unt)
	}
	if res.Stat == "" || res.Root == "" {
		t.Fatalf("stat/root missing: %+v", res)
	}
	// Subdirectory cwd resolves to the same repo.
	sub := filepath.Join(dir, "sub")
	_ = os.MkdirAll(sub, 0o700)
	res2, err := Diff(context.Background(), sub)
	if err != nil || len(res2.Files) != 2 {
		t.Fatalf("subdir: %v %+v", err, res2)
	}
}

// An untracked file's content is its change. The panel used to say
// "untracked — no diff against HEAD": true, and an answer to a question the
// reader did not ask. git will not diff an untracked file, so Diff asks it to
// diff against the null device — which exits 1 whenever the inputs differ,
// i.e. always here, and that exit status once threw the patch away.
func TestUntrackedFileCarriesItsContent(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	_ = os.WriteFile(filepath.Join(dir, "seed.txt"), []byte("seed\n"), 0o600)
	run(t, dir, "add", "seed.txt")
	run(t, dir, "commit", "-q", "-m", "init")
	_ = os.WriteFile(filepath.Join(dir, "fresh.txt"), []byte("alpha\nbeta\ngamma\n"), 0o600)

	res, err := Diff(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	var fd *FileDiff
	for i := range res.Files {
		if res.Files[i].Path == "fresh.txt" {
			fd = &res.Files[i]
		}
	}
	if fd == nil {
		t.Fatalf("untracked file missing: %+v", res.Files)
	}
	if fd.Status != "untracked" {
		t.Errorf("status %q, want untracked", fd.Status)
	}
	if fd.Additions != 3 {
		t.Errorf("additions %d, want 3", fd.Additions)
	}
	if !strings.Contains(fd.Patch, "+alpha") || !strings.Contains(fd.Patch, "+gamma") {
		t.Errorf("patch does not carry the file's lines:\n%s", fd.Patch)
	}
	// The `diff --git` line names the file on both sides, the way an ordinary
	// patch does. `--- /dev/null` stays: that is git's own notation for "this
	// file did not exist before", and every diff viewer expects it.
	if !strings.Contains(fd.Patch, "diff --git a/fresh.txt b/fresh.txt") {
		t.Errorf("header does not read like an ordinary patch:\n%s", fd.Patch)
	}
}

// A branch is measured from where it forked, not from its own tip. Diffing
// against HEAD alone reported "no changes" for a branch whose work was
// committed — the exact case a session panel exists to show.
func TestBranchDiffCoversItsOwnCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "master")
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o600)
	run(t, dir, "add", "a.txt")
	run(t, dir, "commit", "-q", "-m", "init")

	// On the trunk itself, its commits are history rather than changes.
	res, err := Diff(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 0 || res.BaseBranch != "" {
		t.Fatalf("clean trunk: files=%d base=%q", len(res.Files), res.BaseBranch)
	}

	run(t, dir, "checkout", "-q", "-b", "feature")
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "b.txt"), []byte("new\n"), 0o600)
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-q", "-m", "work")

	// Everything is committed, so a HEAD-based diff is empty. The branch's
	// two files must still be reported.
	res, err = Diff(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 2 {
		t.Fatalf("committed branch work missing: %+v", res.Files)
	}
	if res.BaseBranch != "master" {
		t.Errorf("base branch %q, want master", res.BaseBranch)
	}
	if res.Base == "" {
		t.Error("base not named for the reader")
	}
}

func branchRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "master")
	run(t, dir, "config", "core.autocrlf", "false")
	put(t, dir, "old name.txt", strings.Repeat("same\n", 20))
	put(t, dir, "gone.txt", "x\n")
	put(t, dir, "edit b/it.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	put(t, dir, ".gitignore", ".env\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "init")
	run(t, dir, "switch", "-qc", "feat")
	return dir
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Every kind of change, read from the one git: statuses, counts, first
// changed line and patch under the right file, whatever its name.
func TestEveryKindOfChangeIsRead(t *testing.T) {
	dir := branchRepo(t)
	// Settings of the user's that change what git prints.
	run(t, dir, "config", "diff.noprefix", "true")
	run(t, dir, "config", "diff.mnemonicPrefix", "true")
	if err := os.MkdirAll(filepath.Join(dir, "né b"), 0o700); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "mv", "old name.txt", "né b/new name.txt")
	put(t, dir, "edit b/it.txt", "1\n2\n3\n4\n5\n6\nseven\n8\n9\n")
	put(t, dir, "bin", "a\x00b")
	put(t, dir, "empty", "")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "work")
	run(t, dir, "rm", "-q", "gone.txt")
	put(t, dir, "fresh.txt", "a\nb")
	put(t, dir, "fresh.bin", "\x00")
	put(t, dir, ".env", "SECRET=1\n")

	full, err := Diff(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	short, err := Summary(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]FileDiff{
		"né b/new name.txt": {Status: "renamed", From: "old name.txt"},
		"edit b/it.txt":     {Status: "modified", Additions: 1, Deletions: 1, Line: 7},
		"bin":               {Status: "added", Binary: true},
		"empty":             {Status: "added"},
		"gone.txt":          {Status: "deleted", Deletions: 1},
		"fresh.txt":         {Status: "untracked", Additions: 2, Line: 1},
		"fresh.bin":         {Status: "untracked", Binary: true, Line: 1},
	}
	if len(short.Files) != len(want) || len(full.Files) != len(want) {
		t.Fatalf("files: %+v", short.Files)
	}
	for i, f := range short.Files {
		w := want[f.Path]
		if f.Status != w.Status || f.Additions != w.Additions || f.Deletions != w.Deletions || f.Binary != w.Binary || f.From != w.From || f.Line != w.Line {
			t.Errorf("%s: %+v, want %+v", f.Path, f, w)
		}
		if f.Patch != "" {
			t.Errorf("%s: a summary carries a patch", f.Path)
		}
		if (f.Rev == "") != (f.Status == "deleted") {
			t.Errorf("%s: rev %q", f.Path, f.Rev)
		}
		g := full.Files[i]
		if g.Path != f.Path || g.Additions != f.Additions || !strings.HasPrefix(g.Patch, "diff --git ") {
			t.Errorf("%s: full %+v", f.Path, g)
		}
		one, err := File(context.Background(), dir, f.Path, f.From)
		if err != nil || one.Patch != g.Patch || one.Status != g.Status {
			t.Errorf("%s alone: %+v %v", f.Path, one, err)
		}
	}
	if short.Stat != full.Stat || !strings.Contains(short.Stat, "5 files changed") {
		t.Errorf("stat %q", short.Stat)
	}
}

// A path is asked for by whoever may read the diff: nothing outside it, and
// nothing git ignores, is ever read for them.
func TestFileReadsOnlyWhatTheDiffShows(t *testing.T) {
	dir := branchRepo(t)
	put(t, dir, ".env", "SECRET=1\n")
	put(t, dir, "fresh.txt", "a\n")
	outside := filepath.Join(filepath.Dir(dir), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{".env", "../outside.txt", outside, "edit b/it.txt", "nope", "*", ":(glob)**", "--output=x", "."} {
		if fd, err := File(context.Background(), dir, p, ""); err == nil {
			t.Errorf("%s: %+v", p, fd)
		}
	}
}

func TestAWrittenFileHasANewRevAndCount(t *testing.T) {
	dir := branchRepo(t)
	put(t, dir, "fresh.txt", "a\n")
	one := func() FileDiff {
		t.Helper()
		r, err := Summary(context.Background(), dir)
		if err != nil || len(r.Files) != 1 {
			t.Fatalf("%+v %v", r, err)
		}
		return r.Files[0]
	}
	a := one()
	if b := one(); b != a {
		t.Errorf("unchanged: %+v then %+v", a, b)
	}
	put(t, dir, "fresh.txt", "a\nb\n")
	if b := one(); b.Rev == a.Rev || b.Additions != 2 {
		t.Errorf("written: %+v then %+v", a, b)
	}
}

func TestAnUnbornBranchListsItsFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	put(t, dir, "a.txt", "a\n")
	r, err := Summary(context.Background(), dir)
	if err != nil || len(r.Files) != 1 || r.Files[0].Status != "untracked" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestALongPatchIsCut(t *testing.T) {
	dir := branchRepo(t)
	put(t, dir, "edit b/it.txt", strings.Repeat("long line of text\n", 20000))
	put(t, dir, "fresh.txt", strings.Repeat("x", 3*MaxPatchBytes))
	r, err := Diff(context.Background(), dir)
	if err != nil || len(r.Files) != 2 {
		t.Fatalf("%v", err)
	}
	for _, f := range r.Files {
		if len(f.Patch) > MaxPatchBytes+300 || !strings.HasSuffix(f.Patch, "… [patch truncated]\n") {
			t.Errorf("%s: %d bytes", f.Path, len(f.Patch))
		}
	}
	if r.Files[0].Additions != 20000 || r.Files[1].Additions != 1 {
		t.Errorf("counts %d %d", r.Files[0].Additions, r.Files[1].Additions)
	}
}

// A branch cut from a fetched trunk is measured from there, not from a local
// trunk nobody pulled; and from origin's alone when there is no local one.
func TestAStaleLocalTrunkDoesNotInflateTheBranch(t *testing.T) {
	dir := branchRepo(t)
	put(t, dir, "theirs.txt", "someone else's\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "theirs")
	run(t, dir, "update-ref", "refs/remotes/origin/master", "HEAD") // fetched, master not pulled
	put(t, dir, "mine.txt", "mine\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "mine")
	check := func(what string, want ...string) {
		t.Helper()
		r, err := Summary(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range r.Files {
			got = append(got, f.Path)
		}
		if strings.Join(got, ",") != strings.Join(want, ",") || r.BaseBranch != "master" {
			t.Errorf("%s: %v since %q, want %v", what, got, r.BaseBranch, want)
		}
	}
	check("a stale local trunk", "mine.txt")
	run(t, dir, "branch", "-qD", "master")
	check("no local trunk", "mine.txt")
	// A local trunk ahead of what was pushed counts too.
	run(t, dir, "branch", "-q", "master", "HEAD")
	put(t, dir, "more.txt", "more\n")
	check("a local trunk ahead of origin", "more.txt")
}
