// Package sessionmove takes a session's checkout from one computer and
// rebuilds it on another (ADR-137): the commits the other computer lacks,
// and what is not committed yet, with the staged part still staged.
//
// Taking it writes nothing into the checkout or its repository: the
// uncommitted state is made into tree objects through a copy of the index
// and an object folder of our own, and leaves as one git pack. Rebuilding it
// touches no checkout that is already there: it is always a new worktree.
//
// The conversation is the other half: transcript.go.
package sessionmove

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/hidewin"
)

const (
	// PackLimit caps the git half of a move. More than this is almost always
	// a large file nobody meant to send, or a branch better pushed.
	PackLimit = 100 << 20
	// maxHave bounds the commits offered to the other computer to say which
	// it already has.
	maxHave = 2000
	// newestHave are the newest of them, every one.
	newestHave = 1200
)

// Refusal is why a checkout cannot be moved as it stands, in words for the
// user.
type Refusal struct{ Msg string }

func (e Refusal) Error() string { return e.Msg }

func refuse(format string, a ...any) error { return Refusal{Msg: fmt.Sprintf(format, a...)} }

// Checkout is what a session's folder is, read without changing anything.
type Checkout struct {
	// Top is the checkout's top level; Sub the session's folder inside it,
	// slash-separated, "" for the top itself.
	Top string `json:"top"`
	Sub string `json:"sub,omitempty"`
	// Head is the commit it is on, Branch its branch ("" when detached).
	Head   string `json:"head"`
	Branch string `json:"branch,omitempty"`
	// PushRemote and PushRef are the branch's upstream (branch.<b>.remote
	// and .merge), so the branch there pushes where it pushes here.
	PushRemote string `json:"push_remote,omitempty"`
	PushRef    string `json:"push_ref,omitempty"`
	// Remotes are the repository's remotes as web addresses, lower case:
	// what the other computer finds its own copy by. Roots are its first
	// commits, for a repository with no such remote.
	Remotes []string `json:"remotes,omitempty"`
	Roots   []string `json:"roots,omitempty"`
	// CloneURL is an address the other computer could clone it from, without
	// any credentials; "" when there is none.
	CloneURL string `json:"clone_url,omitempty"`
	// Unpushed counts the commits on no remote branch; Changed the tracked
	// files with uncommitted changes, New the untracked ones.
	Unpushed int `json:"unpushed"`
	Changed  int `json:"changed"`
	New      int `json:"new"`
	// Nested are repositories inside the checkout that it does not track:
	// they stay where they are.
	Nested []string `json:"nested,omitempty"`
	// Hidden are changed files git was told to take as unchanged: they stay.
	Hidden []string `json:"hidden,omitempty"`
}

// Dirty reports whether there is anything uncommitted to bring.
func (c Checkout) Dirty() bool { return c.Changed+c.New > 0 }

// Work names the commits a pack carries. Index and Tree are empty when
// everything was committed.
type Work struct {
	Head  string `json:"head"`
	Index string `json:"index,omitempty"`
	Tree  string `json:"tree,omitempty"`
}

var hexID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// ValidID reports whether s is a full git object id.
func ValidID(s string) bool { return hexID.MatchString(s) }

type gitCall struct {
	dir   string
	env   []string
	stdin io.Reader
	out   io.Writer
}

func (g gitCall) run(ctx context.Context, args ...string) (string, error) {
	cmd := hidewin.CommandContext(ctx, "git", append([]string{"-C", g.dir, "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Env = append(cmd.Env, g.env...)
	cmd.Stdin = g.stdin
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	if g.out != nil {
		cmd.Stdout = g.out
	}
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		msg := strings.TrimSpace(errb.String())
		var ee *exec.ExitError
		if msg == "" || !errors.As(err, &ee) {
			return out.String(), fmt.Errorf("git %s: %w", args[0], err)
		}
		return out.String(), fmt.Errorf("git %s: %s", args[0], lastLine(msg))
	}
	return out.String(), nil
}

// lastLine is the line of git's complaint that says what went wrong: the
// last "fatal:" or "error:" one, else the last.
func lastLine(s string) string {
	ls := strings.Split(s, "\n")
	for i := len(ls) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(ls[i]); strings.HasPrefix(l, "fatal:") || strings.HasPrefix(l, "error:") {
			return l
		}
	}
	return strings.TrimSpace(ls[len(ls)-1])
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := gitCall{dir: dir}.run(ctx, args...)
	return strings.TrimSpace(out), err
}

func fields(s string) []string { return strings.Fields(s) }

// Inspect reads the checkout dir is in. A Refusal says why it cannot move.
func Inspect(ctx context.Context, dir string) (Checkout, error) {
	var c Checkout
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil || top == "" {
		return c, refuse("this session's folder is not in a git repository, so there is no safe way to rebuild it on another computer")
	}
	c.Top = filepath.FromSlash(top)
	if c.Sub, err = git(ctx, dir, "rev-parse", "--show-prefix"); err != nil {
		return c, err
	}
	c.Sub = strings.Trim(c.Sub, "/")
	if c.Head, err = git(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil || c.Head == "" {
		return c, refuse("this repository has no commit yet: make the first one, then move")
	}
	if what := underWay(ctx, dir); what != "" {
		return c, refuse("a %s is under way in this checkout: finish or abort it, then move", what)
	}
	if b, err := git(ctx, dir, "symbolic-ref", "--quiet", "HEAD"); err == nil {
		c.Branch = strings.TrimPrefix(b, "refs/heads/")
		c.PushRemote, _ = git(ctx, dir, "config", "--get", "branch."+c.Branch+".remote")
		c.PushRef, _ = git(ctx, dir, "config", "--get", "branch."+c.Branch+".merge")
	}
	c.Remotes, c.CloneURL = remotes(ctx, dir)
	if len(c.Remotes) == 0 {
		c.Roots = Roots(ctx, dir)
	}
	if n, err := git(ctx, dir, "rev-list", "--count", "HEAD", "--not", "--remotes"); err == nil {
		c.Unpushed, _ = strconv.Atoi(n)
	}
	st, err := readStatus(ctx, c.Top)
	if err != nil {
		return c, err
	}
	c.Changed, c.New, c.Nested = len(st.changed), len(st.untracked), st.nested
	if err := checkSize(c.Top, st); err != nil {
		return c, err
	}
	c.Hidden = hiddenEdits(ctx, c.Top)
	return c, checkLFS(ctx, c, st)
}

// hiddenEdits are the files changed on disk that git was told to take as
// unchanged (update-index --assume-unchanged, --skip-worktree). Their user hid
// them on purpose, so they stay, and that is said.
func hiddenEdits(ctx context.Context, top string) []string {
	flags, err := gitCall{dir: top}.run(ctx, "ls-files", "-v", "-z")
	if err != nil {
		return nil
	}
	hidden := map[string]bool{}
	for _, l := range strings.Split(flags, "\x00") {
		if len(l) < 3 || (l[0] != 'S' && (l[0] < 'a' || l[0] > 'z')) || strings.ContainsRune(l, '\n') {
			continue
		}
		if fi, err := os.Lstat(filepath.Join(top, filepath.FromSlash(l[2:]))); err == nil && fi.Mode().IsRegular() {
			hidden[l[2:]] = true
		}
	}
	if len(hidden) == 0 {
		return nil
	}
	staged, err := gitCall{dir: top}.run(ctx, "ls-files", "-s", "-z")
	if err != nil {
		return nil
	}
	var paths, ids []string
	for _, l := range strings.Split(staged, "\x00") {
		meta, p, ok := strings.Cut(l, "\t")
		if f := strings.Fields(meta); ok && hidden[p] && len(f) == 3 {
			paths, ids = append(paths, p), append(ids, f[1])
		}
	}
	out, err := gitCall{dir: top, stdin: strings.NewReader(strings.Join(paths, "\n") + "\n")}.run(ctx, "hash-object", "--stdin-paths")
	now := fields(out)
	if err != nil || len(now) != len(ids) {
		return nil
	}
	var edited []string
	for i, id := range now {
		if id != ids[i] {
			edited = append(edited, paths[i])
		}
	}
	return edited
}

// underWay names an operation git has stopped in the middle of. Its state
// lives in the git folder, which does not travel.
func underWay(ctx context.Context, dir string) string {
	for _, x := range []struct{ path, what string }{
		{"MERGE_HEAD", "merge"}, {"rebase-merge", "rebase"}, {"rebase-apply", "rebase"},
		{"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"},
	} {
		p, err := git(ctx, dir, "rev-parse", "--git-path", x.path)
		if err != nil {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		if _, err := os.Stat(p); err == nil {
			return x.what
		}
	}
	return ""
}

// remotes are the repository's remotes as web addresses, and an address to
// clone it from: origin's when it has one.
func remotes(ctx context.Context, dir string) ([]string, string) {
	out, _ := git(ctx, dir, "config", "--get-regexp", `^remote\..*\.url$`)
	seen := map[string]bool{}
	var webs []string
	clone := ""
	for _, l := range strings.Split(out, "\n") {
		key, raw, ok := strings.Cut(strings.TrimSpace(l), " ")
		if !ok {
			continue
		}
		web, ok := gitremote.WebURL(strings.TrimSpace(raw))
		if !ok {
			continue
		}
		if clone == "" || strings.EqualFold(key, "remote.origin.url") {
			clone = cloneAddress(strings.TrimSpace(raw), web)
		}
		if k := strings.ToLower(web); !seen[k] {
			seen[k] = true
			webs = append(webs, k)
		}
	}
	sort.Strings(webs)
	return webs, clone
}

var scpLike = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[A-Za-z0-9._~/-]+$`)

// cloneAddress is raw when it is git@host:path, else the web address, which
// carries no user name, password or token.
func cloneAddress(raw, web string) string {
	if scpLike.MatchString(raw) {
		return raw
	}
	if strings.HasPrefix(web, "https://") {
		return web
	}
	return ""
}

// Remotes are the web addresses of dir's repository, lower case.
func Remotes(ctx context.Context, dir string) []string {
	r, _ := remotes(ctx, dir)
	return r
}

// Roots are the repository's first commits, sorted: what two copies with no
// remote have in common.
func Roots(ctx context.Context, dir string) []string {
	out, err := git(ctx, dir, "rev-list", "--max-parents=0", "HEAD")
	if err != nil {
		return nil
	}
	r := fields(out)
	sort.Strings(r)
	return r
}

type status struct {
	changed, untracked, nested []string
}

// readStatus lists what is not committed, and refuses what cannot travel: a
// conflict, and a submodule with changes of its own.
func readStatus(ctx context.Context, top string) (status, error) {
	var s status
	out, err := gitCall{dir: top}.run(ctx, "--no-optional-locks", "status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return s, err
	}
	recs := strings.Split(out, "\x00")
	for i := 0; i < len(recs); i++ {
		r := recs[i]
		if r == "" {
			continue
		}
		switch r[0] {
		case '1', '2':
			n := 9
			if r[0] == '2' {
				n = 10
				i++ // the path it was renamed from is a record of its own
			}
			f := strings.SplitN(r, " ", n)
			if len(f) < n {
				return s, fmt.Errorf("git status: a line this Caprock does not read")
			}
			path := f[n-1]
			if strings.HasPrefix(f[2], "S") {
				return s, refuse("the submodule %s has changes: commit and push them, then move", path)
			}
			s.changed = append(s.changed, path)
		case 'u':
			return s, refuse("this checkout has files in conflict: resolve them, then move")
		case '?':
			p := strings.TrimPrefix(r, "? ")
			if strings.HasSuffix(p, "/") {
				// git lists a folder, not its files, only when it is a
				// repository of its own.
				s.nested = append(s.nested, strings.TrimSuffix(p, "/"))
				continue
			}
			s.untracked = append(s.untracked, p)
		}
	}
	return s, nil
}

// checkSize refuses uncommitted files that are over the limit on their own,
// before anything is packed.
func checkSize(top string, s status) error {
	var total, largest int64
	name := ""
	for _, list := range [][]string{s.changed, s.untracked} {
		for _, p := range list {
			fi, err := os.Lstat(filepath.Join(top, filepath.FromSlash(p)))
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			total += fi.Size()
			if fi.Size() > largest {
				largest, name = fi.Size(), p
			}
		}
	}
	// Packs compress: only what could not fit however well it did.
	if total > 4*PackLimit {
		return refuse("the uncommitted files are %d MB (the largest is %s): a move takes %d MB of git changes. Ignore or push what need not travel", total>>20, name, PackLimit>>20)
	}
	return nil
}

// checkLFS refuses unpushed files kept in Git LFS: git holds only a pointer
// to them, so the other computer would get the pointer and not the file.
func checkLFS(ctx context.Context, c Checkout, s status) error {
	paths := append(append([]string{}, s.changed...), s.untracked...)
	if c.Unpushed > 0 {
		out, err := gitCall{dir: c.Top}.run(ctx, "log", "--format=", "--name-only", "-z", "HEAD", "--not", "--remotes")
		if err == nil {
			for _, p := range strings.Split(out, "\x00") {
				if p = strings.Trim(p, "\n"); p != "" {
					paths = append(paths, p)
				}
			}
		}
	}
	if len(paths) == 0 {
		return nil
	}
	in := strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	out, err := gitCall{dir: c.Top, stdin: in}.run(ctx, "check-attr", "--stdin", "-z", "filter")
	if err != nil {
		return nil //nolint:nilerr // no attributes to read is no LFS
	}
	f := strings.Split(out, "\x00")
	for i := 0; i+2 < len(f); i += 3 {
		if f[i+2] == "lfs" {
			return refuse("%s is kept in Git LFS and not pushed yet, so the other computer could not get it: push it, then move", f[i])
		}
	}
	return nil
}

// Have lists commits of the checkout's history for the other computer to say
// which it already has: the newest ones, then older ones of the main line at
// growing distances, so a copy far behind is still found to share most of it.
func Have(ctx context.Context, top string) []string {
	out, err := git(ctx, top, "rev-list", "--max-count="+strconv.Itoa(newestHave), "HEAD")
	if err != nil {
		return nil
	}
	have := fields(out)
	if len(have) < newestHave {
		return have
	}
	out, err = git(ctx, top, "rev-list", "--first-parent", "HEAD")
	if err != nil {
		return have
	}
	seen := make(map[string]bool, len(have))
	for _, id := range have {
		seen[id] = true
	}
	line := fields(out)
	for i := 0; i < len(line) && len(have) < maxHave; i += 1 + i/64 {
		if !seen[line[i]] {
			have = append(have, line[i])
		}
	}
	return have
}

// Known are the commits of ids the repository at dir has.
func Known(ctx context.Context, dir string, ids []string) []string {
	var in strings.Builder
	n := 0
	for _, id := range ids {
		if ValidID(id) && n < maxHave {
			in.WriteString(id + "\n")
			n++
		}
	}
	if n == 0 {
		return nil
	}
	out, err := gitCall{dir: dir, stdin: strings.NewReader(in.String())}.run(ctx, "cat-file", "--batch-check=%(objectname) %(objecttype)")
	if err != nil {
		return nil
	}
	var known []string
	for _, l := range strings.Split(out, "\n") {
		if id, typ, ok := strings.Cut(strings.TrimSpace(l), " "); ok && typ == "commit" {
			known = append(known, id)
		}
	}
	return known
}

// errOverLimit stops a pack that grew past PackLimit.
var errOverLimit = errors.New("over the limit")

// limitWriter stops at its limit and remembers it did: the git whose output
// is cut then fails with a broken pipe, which says nothing.
type limitWriter struct {
	w    io.Writer
	left int64
	over bool
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > l.left {
		l.over = true
		return 0, errOverLimit
	}
	n, err := l.w.Write(p)
	l.left -= int64(n)
	return n, err
}

// Pack writes to out what a computer holding the known commits needs to
// rebuild the checkout, and names the commits in it. Nothing in the checkout,
// its index or its repository is written: tmp holds everything made on the
// way.
func Pack(ctx context.Context, c Checkout, known []string, tmp, out string) (Work, error) {
	return packUpTo(ctx, c, known, tmp, out, PackLimit)
}

func packUpTo(ctx context.Context, c Checkout, known []string, tmp, out string, limit int64) (Work, error) {
	w := Work{Head: c.Head}
	env, err := scratchObjects(ctx, c.Top, tmp)
	if err != nil {
		return w, err
	}
	if c.Dirty() {
		if w.Index, w.Tree, err = snapshot(ctx, c, tmp, env); err != nil {
			return w, err
		}
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return w, err
	}
	defer func() { _ = f.Close() }()
	have := map[string]bool{}
	var in strings.Builder
	for _, id := range known {
		if ValidID(id) {
			have[id] = true
			in.WriteString("^" + id + "\n")
		}
	}
	if have[w.Head] && w.Tree == "" {
		return w, nil // it has everything already: an empty file
	}
	for _, id := range []string{w.Head, w.Index, w.Tree} {
		if id != "" {
			in.WriteString(id + "\n")
		}
	}
	lw := &limitWriter{w: f, left: limit}
	_, err = gitCall{dir: c.Top, env: env, stdin: strings.NewReader(in.String()), out: lw}.
		run(ctx, "pack-objects", "--no-use-bitmap-index", "--revs", "--stdout", "--thin", "--delta-base-offset", "-q")
	if err != nil {
		if lw.over {
			return w, refuse("the other computer lacks over %d MB of commits and changes: run git fetch in its copy of the repository, and push here what is not pushed, then move", limit>>20)
		}
		return w, err
	}
	return w, f.Sync()
}

// scratchObjects is the environment in which git writes new objects under
// tmp and reads the repository's own as they are.
func scratchObjects(ctx context.Context, top, tmp string) ([]string, error) {
	objs, err := git(ctx, top, "rev-parse", "--git-path", "objects")
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(objs) {
		objs = filepath.Join(top, objs)
	}
	own := filepath.Join(tmp, "objects")
	if err := os.MkdirAll(own, 0o700); err != nil {
		return nil, err
	}
	alt := objs
	if strings.ContainsRune(alt, os.PathListSeparator) {
		alt = strconv.Quote(alt)
	}
	return []string{
		"GIT_OBJECT_DIRECTORY=" + own, "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + alt,
		"GIT_AUTHOR_NAME=Caprock", "GIT_AUTHOR_EMAIL=caprock@localhost",
		"GIT_COMMITTER_NAME=Caprock", "GIT_COMMITTER_EMAIL=caprock@localhost",
	}, nil
}

// snapshot makes two commits of what is not committed: the index as it is
// staged, on HEAD, and every file as it is on disk, on that.
func snapshot(ctx context.Context, c Checkout, tmp string, env []string) (index, tree string, err error) {
	src, err := git(ctx, c.Top, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", "", err
	}
	if !filepath.IsAbs(src) {
		src = filepath.Join(c.Top, src)
	}
	idx := filepath.Join(tmp, "index")
	if err := copyFile(src, idx); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	env = append(append([]string{}, env...), "GIT_INDEX_FILE="+idx)
	// A split index would write its shared half into the repository.
	env = append(env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.splitIndex", "GIT_CONFIG_VALUE_0=false")
	g := gitCall{dir: c.Top, env: env}
	commit := func(parent, msg string) (string, error) {
		t, err := g.run(ctx, "write-tree")
		if err != nil {
			return "", err
		}
		id, err := g.run(ctx, "commit-tree", strings.TrimSpace(t), "-p", parent, "-m", msg)
		return strings.TrimSpace(id), err
	}
	if index, err = commit(c.Head, "caprock move: staged"); err != nil {
		return "", "", err
	}
	args := []string{"add", "-A", "--", "."}
	for _, n := range c.Nested {
		args = append(args, ":(top,exclude,literal)"+n)
	}
	if _, err = g.run(ctx, args...); err != nil {
		return "", "", err
	}
	tree, err = commit(index, "caprock move: files")
	return index, tree, err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(out)
	if _, err = io.Copy(w, in); err == nil {
		err = w.Flush()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
