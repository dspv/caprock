package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/sessionmove"
	"github.com/dspv/caprock/internal/store"
)

func moveAdapter(t *testing.T) (*Daemon, *agentAdapter) {
	t.Helper()
	d := continueDaemon(t)
	was := moveSettle
	moveSettle = time.Millisecond
	t.Cleanup(func() { moveSettle = was })
	return d, &agentAdapter{m: d.mgr, d: d}
}

// movedIn is a move as it reached this computer: its folder of files, the
// repository here and the manifest.
func movedIn(t *testing.T) (repo, dir string, m api.MoveManifest) {
	t.Helper()
	repo, dir = t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-qb", "main"}, {"add", "-A"}, {"commit", "-qm", "first"}} {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.email=t@example.com", "-c", "user.name=T", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	c, err := sessionmove.Inspect(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	talk := filepath.Join(t.TempDir(), "old.jsonl")
	if err := os.WriteFile(talk, []byte(`{"type":"user","sessionId":"old","cwd":"/x","message":{"role":"user","content":"hi"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionmove.PackTranscript(talk, filepath.Join(dir, api.MoveTalkFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, api.MoveGitFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return repo, dir, api.MoveManifest{V: api.MoveVersion, Session: "old", Computer: "M1", Checkout: c, Work: sessionmove.Work{Head: c.Head}}
}

// A /clear leaves the terminal filed under the old id but running the session
// that followed: moving the old one must not end that.
func TestAMoveDoesNotEndTheSessionAClearStarted(t *testing.T) {
	d, a := moveAdapter(t)
	ctx := context.Background()
	id := startOwned(t, d, t.TempDir())
	if err := store.UpsertSession(ctx, d.store.DB(), "after-clear", store.SessionPatch{Cwd: "/x"}); err != nil {
		t.Fatal(err)
	}
	if !d.mgr.Follow("after-clear", id) {
		t.Fatal("not followed")
	}
	if _, err := d.store.DB().ExecContext(ctx, `UPDATE sessions SET status = 'ended' WHERE session_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	end, err := a.MoveFinished(ctx, api.MoveManifest{Session: id, ConversationBytes: 1 << 30}, store.SessionMove{Name: "M5", SessionID: "there"})
	if err != nil || end.Stopped {
		t.Fatalf("%+v %v", end, err)
	}
	if ag, ok := d.mgr.Get("after-clear"); !ok {
		t.Fatal("the session after the /clear is gone")
	} else if _, exited := ag.Exited(); exited {
		t.Fatal("the session after the /clear was ended")
	}
}

// A project's setup command runs before Claude Code in the same terminal:
// the session has not arrived until that is over.
func TestAMoveWaitsForTheProjectsSetup(t *testing.T) {
	// Built before moveAdapter moves HOME, which holds the module cache.
	exe := filepath.Join(t.TempDir(), "caprock")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.Command("go", "build", "-o", exe, "./cmd/caprock")
	build.Dir, _ = filepath.Abs("../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	d, a := moveAdapter(t)
	d.mgr.SetupExe = exe
	d.mgr.ProjectSetup = func(string) string { return "git init -q setup-ran" }
	repo, dir, m := movedIn(t)
	got, err := a.MoveReceive(context.Background(), m, repo, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(got.Cwd, "setup-ran", ".git", "HEAD")); err != nil {
		t.Errorf("answered before the setup was over: %v", err)
	}
}

// Claude Code that does not start leaves nothing: no worktree, branch,
// conversation or row.
func TestAMoveThatDoesNotStartLeavesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the failing claude is a shell script")
	}
	d, _ := moveAdapter(t)
	moveSettle = time.Minute // it exits long before
	bad := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bad, []byte("#!/bin/sh\necho No conversation found\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.mgr = agents.NewManager(d.store, d.opt.DataDir, bad, d.log)
	t.Cleanup(d.mgr.Shutdown)
	repo, dir, m := movedIn(t)
	_, err := (&agentAdapter{m: d.mgr, d: d}).MoveReceive(context.Background(), m, repo, dir)
	if err == nil || !strings.Contains(err.Error(), "No conversation found") {
		t.Fatalf("%v", err)
	}
	var rows int
	if err := d.store.DB().QueryRow(`SELECT count(*) FROM sessions`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d rows left (%v)", rows, err)
	}
	out, _ := exec.Command("git", "-C", repo, "for-each-ref", "--format=%(refname)", "refs/heads").Output()
	if strings.TrimSpace(string(out)) != "refs/heads/main" {
		t.Errorf("branches left: %s", out)
	}
	if left, _ := filepath.Glob(filepath.Join(repo, agents.WorktreeDir, "*")); len(left) != 0 {
		t.Errorf("worktrees left: %v", left)
	}
	if left, _ := filepath.Glob(filepath.Join(d.ownClaudeDir(), "projects", "*", "*.jsonl")); len(left) != 0 {
		t.Errorf("conversations left: %v", left)
	}
}
