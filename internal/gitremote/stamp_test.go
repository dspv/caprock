package gitremote

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStampMovesWithWhatLookupReads(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := filepath.Join(t.TempDir(), "r")
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if Stamp(dir) != "" {
		t.Error("a folder that is no checkout has a stamp")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	run("init", "-q", "-b", "main", "--ref-format=files")
	run("commit", "-q", "--allow-empty", "-m", "a")
	last := Stamp(dir)
	if last == "" || last != Stamp(dir) {
		t.Fatalf("stamp %q then %q", last, Stamp(dir))
	}
	run("commit", "-q", "--allow-empty", "-m", "b")
	if s := Stamp(dir); s != last {
		t.Errorf("a commit on the same branch moved it: %q then %q", last, s)
	}
	moved := func(what, root string) {
		t.Helper()
		s := Stamp(root)
		if s == "" || s == last {
			t.Errorf("%s: %q then %q", what, last, s)
		}
		last = s
	}
	run("switch", "-qc", "feat")
	moved("another branch", dir)
	run("remote", "add", "origin", "https://github.com/ada/app.git")
	moved("a remote", dir)
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	run("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	moved("the remote's default branch", dir)

	tree := filepath.Join(filepath.Dir(dir), "tree")
	run("worktree", "add", "-q", "-b", "side", tree)
	moved("a linked worktree", tree)
	run("remote", "set-url", "origin", "https://github.com/ada/application.git")
	moved("its repository's remote", tree)
}
