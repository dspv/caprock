package sessionmove

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// repoAt makes a repository with one commit, and a git runner in it.
func repoAt(t *testing.T, dir string) func(args ...string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := runner(t, dir)
	run("init", "-q", "-b", "main")
	ident(run)
	write(t, dir, "a.txt", "one\ntwo\nthree\n")
	write(t, dir, "sub/b.txt", "b\n")
	write(t, dir, ".gitignore", "*.log\n.env\n")
	run("add", "-A")
	run("commit", "-qm", "first")
	return run
}

func ident(run func(args ...string) string) {
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "T")
	run("config", "commit.gpgsign", "false")
	run("config", "core.autocrlf", "false")
}

func runner(t *testing.T, dir string) func(args ...string) string {
	return func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
		return strings.TrimRight(string(b), "\n")
	}
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// pair is a repository here and a clone of it standing for the other
// computer's copy.
func pair(t *testing.T) (here string, gh func(...string) string, there string, gt func(...string) string) {
	t.Helper()
	root := t.TempDir()
	here, there = filepath.Join(root, "here"), filepath.Join(root, "there")
	gh = repoAt(t, here)
	runner(t, root)("clone", "-q", "-c", "core.autocrlf=false", here, there)
	gt = runner(t, there)
	ident(gt)
	return here, gh, there, gt
}

func move(t *testing.T, from, to string) (Placed, error) {
	t.Helper()
	ctx := context.Background()
	c, err := Inspect(ctx, from)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	pack := filepath.Join(tmp, "pack")
	w, err := Pack(ctx, c, Known(ctx, to, Have(ctx, c.Top)), tmp, pack)
	if err != nil {
		t.Fatal(err)
	}
	return Place(ctx, to, pack, c, w)
}

func TestEverythingUncommittedArrivesAsItWas(t *testing.T) {
	here, gh, there, gt := pair(t)
	gh("switch", "-qc", "feat/x")
	write(t, here, "c.txt", "committed\n")
	gh("add", "c.txt")
	gh("commit", "-qm", "unpushed")
	write(t, here, "a.txt", "one\nSTAGED\nthree\n")
	gh("add", "a.txt")
	write(t, here, "a.txt", "one\nSTAGED\nthree\nunstaged\n")
	write(t, here, "new file.txt", "new\n")
	write(t, here, ".env", "SECRET=1\n")
	if err := os.Remove(filepath.Join(here, "sub", "b.txt")); err != nil {
		t.Fatal(err)
	}
	before, objects := gh("status", "--porcelain=v2", "--branch"), gh("count-objects", "-v")
	mainThere := gt("rev-parse", "main")

	p, err := move(t, here, there)
	if err != nil {
		t.Fatal(err)
	}
	if p.Branch != "feat/x" || p.Renamed != "" {
		t.Fatalf("branch: %+v", p)
	}
	in := runner(t, p.Dir)
	for _, args := range [][]string{{"status", "--porcelain"}, {"diff"}, {"diff", "--cached"}, {"rev-parse", "HEAD"}} {
		if a, b := gh(args...), in(args...); a != b {
			t.Errorf("git %v\nthere: %q\nhere:  %q", args, b, a)
		}
	}
	if got := read(t, p.Dir, "new file.txt"); got != "new\n" {
		t.Errorf("new file: %q", got)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, ".env")); err == nil {
		t.Error("an ignored file travelled")
	}
	// The source is untouched, its object store included.
	if after := gh("status", "--porcelain=v2", "--branch"); after != before {
		t.Errorf("the source checkout changed:\n%s\n%s", before, after)
	}
	if after := gh("count-objects", "-v"); after != objects {
		t.Errorf("the source repository was written to:\n%s\n%s", objects, after)
	}
	// So is the checkout that was there, but for the worktree beside it.
	if s := gt("status", "--porcelain"); s != "" || gt("rev-parse", "main") != mainThere {
		t.Errorf("the other checkout changed: %q", s)
	}
}

func TestNothingToSendIsAnEmptyPack(t *testing.T) {
	here, _, there, _ := pair(t)
	ctx := context.Background()
	c, err := Inspect(ctx, filepath.Join(here, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Sub != "sub" {
		t.Errorf("sub: %q", c.Sub)
	}
	tmp := t.TempDir()
	pack := filepath.Join(tmp, "pack")
	w, err := Pack(ctx, c, Known(ctx, there, Have(ctx, c.Top)), tmp, pack)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(pack); err != nil || fi.Size() != 0 {
		t.Fatalf("pack: %v %v", fi, err)
	}
	p, err := Place(ctx, there, pack, c, w)
	if err != nil {
		t.Fatal(err)
	}
	// main is checked out there already, so the work gets a branch of its own.
	if p.Renamed != "in use" || p.Branch != "caprock/moved-main" {
		t.Fatalf("%+v", p)
	}
	if got := p.Folder(c.Sub); got != filepath.Join(p.Dir, "sub") {
		t.Errorf("folder: %s", got)
	}
	if got := p.Folder("../../x"); got != p.Dir {
		t.Errorf("a folder outside the checkout: %s", got)
	}
	// A second move of the same branch takes the next name and folder.
	p2, err := Place(ctx, there, pack, c, w)
	if err != nil || p2.Branch != "caprock/moved-main-2" || p2.Dir == p.Dir {
		t.Fatalf("%+v %v", p2, err)
	}
}

func TestABranchThereNeverLosesACommit(t *testing.T) {
	here, gh, there, gt := pair(t)
	gh("switch", "-qc", "topic")
	write(t, here, "h.txt", "h\n")
	gh("add", "-A")
	gh("commit", "-qm", "here")
	// Behind: moved forward.
	gt("branch", "topic", "main")
	p, err := move(t, here, there)
	if err != nil || p.Branch != "topic" || p.Renamed != "" {
		t.Fatalf("behind: %+v %v", p, err)
	}
	if gt("rev-parse", "topic") != gh("rev-parse", "HEAD") {
		t.Fatal("the branch did not move forward")
	}
	p.Undo(context.Background())
	if gt("rev-parse", "topic") != gt("rev-parse", "main") {
		t.Fatal("undo did not put the branch back")
	}
	// Ahead: left alone.
	gt("switch", "-q", "topic")
	write(t, there, "t.txt", "t\n")
	gt("add", "-A")
	gt("commit", "-qm", "there")
	tip := gt("rev-parse", "topic")
	gt("switch", "-q", "main")
	p, err = move(t, here, there)
	if err != nil || p.Renamed != "ahead" || p.Branch != "caprock/moved-topic" {
		t.Fatalf("ahead: %+v %v", p, err)
	}
	if gt("rev-parse", "topic") != tip {
		t.Fatal("the branch there lost a commit")
	}
	p.Undo(context.Background())
	if out := gt("branch", "--list", "caprock/*"); out != "" {
		t.Errorf("undo left %q", out)
	}
	if _, err := os.Stat(p.Dir); err == nil {
		t.Error("undo left the worktree")
	}
}

func TestADetachedCheckoutGetsABranch(t *testing.T) {
	here, gh, there, _ := pair(t)
	gh("switch", "-q", "--detach")
	p, err := move(t, here, there)
	if err != nil || p.Renamed != "detached" || p.Branch != "caprock/moved" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestWhatCannotTravelIsRefused(t *testing.T) {
	refused := func(t *testing.T, dir, want string) {
		t.Helper()
		_, err := Inspect(context.Background(), dir)
		var r Refusal
		if !errors.As(err, &r) || !strings.Contains(r.Msg, want) {
			t.Fatalf("got %v, want a refusal with %q", err, want)
		}
	}
	t.Run("no repository", func(t *testing.T) { refused(t, t.TempDir(), "not in a git repository") })
	t.Run("no commit", func(t *testing.T) {
		d := t.TempDir()
		runner(t, d)("init", "-q")
		refused(t, d, "no commit yet")
	})
	t.Run("merge under way", func(t *testing.T) {
		d := t.TempDir()
		run := repoAt(t, d)
		run("switch", "-qc", "other")
		write(t, d, "a.txt", "other\n")
		run("commit", "-qam", "o")
		run("switch", "-q", "main")
		write(t, d, "a.txt", "main\n")
		run("commit", "-qam", "m")
		_ = exec.Command("git", "-C", d, "merge", "other").Run()
		refused(t, d, "a merge is under way")
	})
	t.Run("unpushed LFS", func(t *testing.T) {
		d := t.TempDir()
		repoAt(t, d)
		write(t, d, ".gitattributes", "*.bin filter=lfs diff=lfs merge=lfs -text\n")
		write(t, d, "big.bin", "x")
		refused(t, d, "Git LFS")
	})
}

func TestAPackOverTheLimitIsRefused(t *testing.T) {
	d := t.TempDir()
	run := repoAt(t, d)
	write(t, d, "x.txt", strings.Repeat("abcdefgh ", 50))
	run("add", "-A")
	run("commit", "-qm", "x")
	c, err := Inspect(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	_, err = packUpTo(context.Background(), c, nil, tmp, filepath.Join(tmp, "pack"), 64)
	var r Refusal
	if !errors.As(err, &r) || !strings.Contains(r.Msg, "run git fetch in its copy") {
		t.Fatalf("got %v", err)
	}
}

func TestANestedRepositoryStays(t *testing.T) {
	here, _, there, _ := pair(t)
	repoAt(t, filepath.Join(here, "inner"))
	write(t, here, "beside.txt", "x\n")
	c, err := Inspect(context.Background(), here)
	if err != nil || len(c.Nested) != 1 || c.Nested[0] != "inner" || c.New != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	p, err := move(t, here, there)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "inner")); err == nil {
		t.Error("a repository inside the checkout travelled")
	}
	if read(t, p.Dir, "beside.txt") != "x\n" {
		t.Error("the file beside it did not")
	}
}

func TestAFailedPlaceLeavesNothing(t *testing.T) {
	here, gh, there, gt := pair(t)
	gh("switch", "-qc", "topic")
	write(t, here, "h.txt", "h\n")
	gh("add", "-A")
	gh("commit", "-qm", "here")
	ctx := context.Background()
	c, err := Inspect(ctx, here)
	if err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "pack")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	before := gt("for-each-ref")
	if _, err := Place(ctx, there, empty, c, Work{Head: c.Head}); err == nil || !strings.Contains(err.Error(), "lacks commits") {
		t.Fatalf("a head that is not there: %v", err)
	}
	if after := gt("for-each-ref"); after != before {
		t.Errorf("refs changed:\n%s\n%s", before, after)
	}
}

func TestATranscriptChangesOnlyItsOwnFields(t *testing.T) {
	const from, to = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	lines := []string{
		`{"type":"user","cwd":"/old/repo","sessionId":"` + from + `","message":{"content":"look in \"cwd\":\"/old/repo\" & <b>"}}`,
		`{"type":"assistant","cwd":"/old/repo/sub","sessionId":"` + from + `","message":{"id":"msg_1","content":[{"type":"tool_use","input":{"cwd":"/old/repo","sessionId":"` + from + `"}}]}}`,
		`{"type":"assistant","cwd":"/old/repo-two","session_id":"` + from + `","message":{"id":"msg_1"}}`,
		`{"type":"assistant","cwd":"/elsewhere","message":{"id":"msg_2"}}`,
		`{"type":"worktree-state","worktreeSession":{"worktreePath":"/old/repo/w"},"sessionId":"` + from + `"}`,
		`not json`,
	}
	dir := t.TempDir()
	src, zip, out := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "a.gz"), filepath.Join(dir, "p", "b.jsonl")
	// A last line half written when the conversation was read stays behind.
	if err := os.WriteFile(src, []byte(strings.Join(lines, "\n")+"\n"+`{"type":"us`), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := PackTranscript(src, zip); err != nil || n != int64(len(strings.Join(lines, "\n"))+1) {
		t.Fatalf("%d %v", n, err)
	}
	top := filepath.Join(dir, "new")
	var msgs []string
	err := UnpackTranscript(zip, out, Rewrite{FromID: from, ToID: to, FromTop: "/old/repo", ToTop: top, To: filepath.Join(top, "start")}, func(m []string) error {
		msgs = m
		if _, err := os.Stat(out); err == nil {
			t.Error("the conversation was in place before its replies were known")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(msgs, ",") != "msg_1,msg_2" {
		t.Errorf("messages: %v", msgs)
	}
	j := func(p ...string) string { return string(jsonString(filepath.Join(append([]string{top}, p...)...))) }
	want := []string{
		`{"type":"user","cwd":` + j() + `,"sessionId":"` + to + `","message":{"content":"look in \"cwd\":\"/old/repo\" & <b>"}}`,
		`{"type":"assistant","cwd":` + j("sub") + `,"sessionId":"` + to + `","message":{"id":"msg_1","content":[{"type":"tool_use","input":{"cwd":"/old/repo","sessionId":"` + from + `"}}]}}`,
		`{"type":"assistant","cwd":` + j("start") + `,"session_id":"` + to + `","message":{"id":"msg_1"}}`,
		`{"type":"assistant","cwd":` + j("start") + `,"message":{"id":"msg_2"}}`,
		`not json`,
	}
	got := strings.Split(strings.TrimSuffix(read(t, dir, "p/b.jsonl"), "\n"), "\n")
	if len(got) != len(want) {
		t.Fatalf("%d lines, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d\ngot  %s\nwant %s", i, got[i], want[i])
		}
	}
	if err := UnpackTranscript(zip, out, Rewrite{}, nil); err == nil {
		t.Error("wrote over a conversation")
	}
}

func TestUnderReadsBothKindsOfPath(t *testing.T) {
	for _, c := range []struct{ p, top, rest string }{
		{`C:\w\repo\a\b`, `C:\w\repo`, "a/b"}, {`C:\w\repo\a`, "C:/w/repo", "a"}, {"/w/repo", "/w/repo/", ""},
	} {
		if r, ok := under(c.p, c.top); !ok || r != c.rest {
			t.Errorf("under(%q, %q) = %q %v", c.p, c.top, r, ok)
		}
	}
	if _, ok := under("/w/repo2", "/w/repo"); ok {
		t.Error("a sibling is not inside")
	}
}

func TestRemotesAndTheCloneAddress(t *testing.T) {
	d := t.TempDir()
	run := repoAt(t, d)
	run("remote", "add", "fork", "git@github.com:Me/App.git")
	run("remote", "add", "origin", "https://user:token@github.com/Acme/App.git")
	c, err := Inspect(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Remotes, " ") != "https://github.com/acme/app https://github.com/me/app" {
		t.Errorf("remotes: %v", c.Remotes)
	}
	if c.CloneURL != "https://github.com/Acme/App" {
		t.Errorf("clone: %q", c.CloneURL)
	}
	if runtime.GOOS != "windows" && len(c.Roots) != 0 {
		t.Errorf("roots are for a repository with no remote: %v", c.Roots)
	}
}

func TestUsedSince(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	first := `{"type":"user","message":{}}` + "\n"
	idle := first + `{"type":"system","subtype":"away_summary","content":"\"type\":\"user\""}` + "\n"
	for _, c := range []struct {
		text string
		want bool
	}{{first, false}, {idle, false}, {idle + `{"parentUuid":null,"type":"user"}` + "\n", true}} {
		if err := os.WriteFile(p, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := UsedSince(p, int64(len(first))); got != c.want {
			t.Errorf("%q: %v", c.text, got)
		}
	}
}

// A sparse copy there still gets every file of the work.
func TestASparseCopyThereGetsEverything(t *testing.T) {
	here, gh, there, gt := pair(t)
	write(t, here, "other/o.txt", "o\n")
	gh("add", "-A")
	gh("commit", "-qm", "other")
	gt("pull", "-q")
	gt("sparse-checkout", "set", "sub")
	write(t, here, "other/o.txt", "edited\n")
	write(t, here, "other/new.txt", "new\n")
	p, err := move(t, here, there)
	if err != nil {
		t.Fatal(err)
	}
	if read(t, p.Dir, "other/o.txt") != "edited\n" || read(t, p.Dir, "other/new.txt") != "new\n" {
		t.Error("work outside the cone did not arrive")
	}
	if got := runner(t, p.Dir)("status", "--porcelain"); got != " M other/o.txt\n?? other/new.txt" {
		t.Errorf("status there: %q", got)
	}
	if _, err := os.Stat(filepath.Join(there, "other", "o.txt")); err == nil {
		t.Error("the copy that was there is no longer sparse")
	}
}

// Where file names have no case, "topic" would move the "Topic" checked out.
func TestABranchThatDiffersInCaseIsAnotherBranch(t *testing.T) {
	here, gh, there, gt := pair(t)
	gt("switch", "-qc", "Topic")
	was := gt("rev-parse", "HEAD")
	gh("switch", "-qc", "topic")
	write(t, here, "c.txt", "c\n")
	gh("add", "-A")
	gh("commit", "-qm", "c")
	p, err := move(t, here, there)
	if err != nil {
		t.Fatal(err)
	}
	if p.Branch != "caprock/moved-topic" || p.Renamed != "in use" {
		t.Errorf("%+v", p)
	}
	if gt("rev-parse", "HEAD") != was || gt("status", "--porcelain", "--untracked-files=no") != "" {
		t.Error("the checkout that was there changed")
	}
}

func TestABranchBeingRebasedThereIsInUse(t *testing.T) {
	here, gh, there, gt := pair(t)
	gh("switch", "-qc", "feat")
	gt("switch", "-qc", "feat")
	write(t, there, "a.txt", "theirs\n")
	gt("commit", "-qam", "theirs")
	gt("switch", "-qc", "base", "main")
	write(t, there, "a.txt", "base\n")
	gt("commit", "-qam", "base")
	at := gt("rev-parse", "feat")
	gh("fetch", "-q", there, "feat")
	gh("reset", "-q", "--hard", "FETCH_HEAD")
	write(t, here, "c.txt", "c\n")
	gh("add", "-A")
	gh("commit", "-qm", "c")
	cmd := exec.Command("git", "-C", there, "rebase", "base", "feat")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("no conflict to stop at: %s", out)
	}
	p, err := move(t, here, there)
	if err != nil {
		t.Fatal(err)
	}
	if p.Branch != "caprock/moved-feat" || p.Renamed != "in use" || gt("rev-parse", "feat") != at {
		t.Errorf("%+v, feat at %s", p, gt("rev-parse", "feat"))
	}
}

// A copy thousands of commits behind is still found to share its history.
func TestACopyFarBehindIsSentOnlyWhatItLacks(t *testing.T) {
	here, gh, there, gt := pair(t)
	var in strings.Builder
	for i := range 3000 {
		from := ""
		if i == 0 {
			from = "from refs/heads/main^0\n"
		}
		in.WriteString("commit refs/heads/main\ncommitter T <t@example.com> " + strconv.Itoa(1700000000+i) + " +0000\ndata 1\nx\n" + from + "\n")
	}
	cmd := exec.Command("git", "-C", here, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	gh("branch", "old", "main~2500")
	gt("fetch", "-q", "origin", "old")
	ctx := context.Background()
	have := Have(ctx, here)
	if len(have) > maxHave {
		t.Errorf("%d offered", len(have))
	}
	known := Known(ctx, there, have)
	if len(known) < 2 {
		t.Fatalf("known there: %d", len(known))
	}
	if n, err := strconv.Atoi(gh(append([]string{"rev-list", "--count", "main", "--not"}, known...)...)); err != nil || n > 2600 {
		t.Errorf("%d commits to send, 2500 are missing (%v)", n, err)
	}
}

func TestChangesGitWasToldToIgnoreAreNamed(t *testing.T) {
	here, gh, _, _ := pair(t)
	gh("update-index", "--assume-unchanged", "a.txt")
	gh("update-index", "--skip-worktree", "sub/b.txt")
	c, err := Inspect(context.Background(), here)
	if err != nil || len(c.Hidden) != 0 {
		t.Fatalf("unchanged: %v %v", c.Hidden, err)
	}
	write(t, here, "a.txt", "mine\n")
	write(t, here, "sub/b.txt", "mine\n")
	if c, err = Inspect(context.Background(), here); err != nil || strings.Join(c.Hidden, " ") != "a.txt sub/b.txt" {
		t.Errorf("%v %v", c.Hidden, err)
	}
}

func TestASplitIndexWritesNothingHere(t *testing.T) {
	here, gh, there, _ := pair(t)
	gh("config", "core.splitIndex", "true")
	write(t, here, "a.txt", "edited\n")
	before, _ := filepath.Glob(filepath.Join(here, ".git", "sharedindex.*"))
	if _, err := move(t, here, there); err != nil {
		t.Fatal(err)
	}
	if after, _ := filepath.Glob(filepath.Join(here, ".git", "sharedindex.*")); len(after) != len(before) {
		t.Errorf("written in the repository: %v", after)
	}
}
