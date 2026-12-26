// Package gitdiff produces the live diff for a session's working directory by
// shelling out to git. It never modifies the repository.
package gitdiff

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/hidewin"

	"github.com/dspv/caprock/internal/tcc"
)

// FileDiff is one changed file.
type FileDiff struct {
	Path      string `json:"path"`
	Status    string `json:"status"` // modified | added | deleted | renamed | untracked
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch,omitempty"`
	Binary    bool   `json:"binary,omitempty"`
	// From is the path a renamed file had.
	From string `json:"from,omitempty"`
	// Line is the line of the new file its first change is at, 0 when there
	// is none (deleted, binary).
	Line int `json:"line,omitempty"`
	// Rev changes when the file is written or compared with another commit,
	// so a reader holding its patch knows when to ask for it again.
	Rev string `json:"rev,omitempty"`
}

// Result is the diff of a working tree.
type Result struct {
	Root   string     `json:"root"`
	Branch string     `json:"branch"`
	Files  []FileDiff `json:"files"`
	Stat   string     `json:"stat"`
	// Base names what the changes are measured against, so a reader is never
	// left guessing whether a figure covers the branch or only the working
	// tree. Empty means HEAD (the trunk, or a repo with no other branch).
	Base string `json:"base,omitempty"`
	// BaseBranch is the trunk this branch forked from, when one was found.
	BaseBranch string `json:"base_branch,omitempty"`
}

// ErrNotARepo means cwd is not inside a git work tree (→ HTTP 409).
var ErrNotARepo = errors.New("not a git repository")

// MaxPatchBytes bounds each file's patch in the response.
const MaxPatchBytes = 200 << 10

// DefaultBases are the branches a feature branch is measured against, in
// order of preference. The first that exists here, else on origin, and is not
// the current branch wins; on the trunk itself none of them apply and the base stays HEAD.
var DefaultBases = []string{"master", "main"}

// Diff returns what this session's branch changed: its own commits since it
// left the trunk, plus everything still uncommitted, plus untracked files.
//
// It used to diff the working tree against HEAD alone, which answers "what
// have I not committed yet" — a different question, and the wrong one for a
// panel titled with the branch name. On a branch whose work was committed,
// every file it changed had already moved into HEAD, so the panel reported
// no changes at all while the session had rewritten twenty files. Measuring
// from the merge base makes the branch the unit, which is what the reader is
// looking at.
func Diff(ctx context.Context, cwd string) (*Result, error) { return read(ctx, cwd, true) }

// Summary is Diff without the patches: each file's counts, the line it first
// changes at (Line) and a mark that moves when it is edited (Rev). It is what
// a list of files needs, and on a branch with a few hundred changed files a
// hundredth of Diff's answer (measured 2026-12-26: 4.7 MB with the patches).
func Summary(ctx context.Context, cwd string) (*Result, error) { return read(ctx, cwd, false) }

// File is one file of Diff with its patch: path, and from, the path it was
// renamed from ("" when it was not). ErrNoChange when that file has none — an
// ignored file included, whose content is never read.
func File(ctx context.Context, cwd, path, from string) (*FileDiff, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, base, err := where(ctx, cwd)
	if err != nil {
		return nil, err
	}
	paths := []string{path}
	if from != "" {
		paths = append(paths, from)
	}
	files, _, err := changed(ctx, res.Root, base, true, paths...)
	if err != nil {
		return nil, err
	}
	for i := range files {
		if files[i].Path == path {
			return &files[i], nil
		}
	}
	for _, p := range untracked(ctx, res.Root, path) {
		if p == path {
			fd := newFile(res.Root, p, true)
			return &fd, nil
		}
	}
	return nil, ErrNoChange
}

// ErrNoChange means the file asked for has no change to show (→ HTTP 404).
var ErrNoChange = errors.New("no change in that file")

// maxPatchesBytes bounds all the patches of new files in one answer; past it
// a new file is listed with its counts alone.
const maxPatchesBytes = 32 << 20

func read(ctx context.Context, cwd string, patches bool) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, base, err := where(ctx, cwd)
	if err != nil {
		return nil, err
	}
	res.Files, res.Stat, _ = changed(ctx, res.Root, base, patches)
	total := 0
	for _, p := range untracked(ctx, res.Root) {
		if ctx.Err() != nil {
			break
		}
		fd := newFile(res.Root, p, patches && total < maxPatchesBytes)
		total += len(fd.Patch)
		res.Files = append(res.Files, fd)
	}
	if res.Files == nil {
		res.Files = []FileDiff{}
	}
	return res, nil
}

// where finds the repository holding cwd, its branch, and the revision its
// changes are measured from ("" on an unborn branch: the empty index).
func where(ctx context.Context, cwd string) (*Result, string, error) {
	if err := tcc.Check(cwd); err != nil {
		return nil, "", ErrNotARepo
	}
	// One git for both. On an unborn branch it prints the folder and "HEAD",
	// then fails.
	cmd := hidewin.CommandContext(ctx, "git", "-C", cwd, "rev-parse", "--show-toplevel", "--abbrev-ref", "HEAD")
	var out bytes.Buffer
	cmd.Stdout = &out
	_ = cmd.Run() // how it ended is read below
	root, branch, _ := strings.Cut(strings.TrimRight(out.String(), "\r\n"), "\n")
	root = strings.TrimSpace(root)
	if root == "" || root == "HEAD" {
		return nil, "", ErrNotARepo
	}
	res := &Result{Root: root}
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		return res, "", nil
	}
	res.Branch = strings.TrimSpace(branch)
	base := "HEAD"
	if mb, trunk := mergeBase(ctx, root, res.Branch); mb != "" {
		// The fork point, not the trunk's tip: diffing against a moving
		// master would attribute everyone else's commits to this session the
		// moment the trunk advanced.
		base = mb
		res.BaseBranch = trunk
		res.Base = "since " + trunk
	}
	return res, base, nil
}

// changed is the tracked files that differ from base, read from one git: the
// statuses (--raw), the counts (--numstat), the totals (--stat) and the
// patches. Each used to be a git of its own over the same comparison, and
// starting a process is the dear part on Windows. Paths are from the root.
func changed(ctx context.Context, root, base string, patches bool, paths ...string) ([]FileDiff, string, error) {
	if err := tcc.Check(root); err != nil {
		return nil, "", err
	}
	args := []string{"-C", root, "--literal-pathspecs", "-c", "core.quotePath=false", "diff", "-M", "--no-color", "--no-ext-diff", "--raw", "--numstat", "--stat", "--patch",
		"--src-prefix=a/", "--dst-prefix=b/", "--submodule=short"}
	if !patches {
		args = append(args, "-U0") // only where each file first changes is kept
	}
	if base != "" {
		args = append(args, base)
	}
	if len(paths) > 0 {
		args = append(append(args, "--"), paths...)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := hidewin.CommandContext(ctx, "git", args...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err := cmd.Start(); err != nil {
		return nil, "", err
	}
	p := diffParser{patches: patches}
	r := bufio.NewReaderSize(out, 64<<10)
	for start := true; ; {
		// A line longer than the buffer comes in pieces; only its first is
		// looked at, all of them are patch text.
		piece, more, err := r.ReadLine()
		if err != nil {
			break
		}
		p.line(piece, start, !more)
		start = !more
	}
	if err := cmd.Wait(); err != nil {
		return nil, "", errors.New(strings.TrimSpace(errb.String()))
	}
	files := p.done()
	// The base is part of it: when the trunk is merged in, the same file is
	// compared with another commit.
	from := base
	if len(from) > 8 {
		from = from[:8]
	}
	for i := range files {
		if rev := revOf(root, files[i].Path); rev != "" {
			files[i].Rev = rev + "-" + from
		}
	}
	return files, strings.TrimSpace(p.stat.String()), nil
}

// diffParser reads changed's one output: a ":" line a file, a counts line a
// file in the same order, the --stat block, then the patches.
type diffParser struct {
	patches bool
	files   []FileDiff
	counts  [][3]string
	stat    strings.Builder
	at      map[string]int
	cur     int // the file whose patch is being read, -1 before and between
	inPatch bool
	patch   strings.Builder
	over    bool
}

func (p *diffParser) line(b []byte, start, end bool) {
	if start && bytes.HasPrefix(b, []byte("diff --git ")) {
		p.settle()
		p.inPatch = true
		p.cur = p.fileOf(string(b))
	}
	if p.inPatch {
		if p.cur < 0 {
			return
		}
		if start && p.files[p.cur].Line == 0 && bytes.HasPrefix(b, []byte("@@ ")) {
			p.files[p.cur].Line = hunkLine(string(b))
		}
		if p.patches && !p.over {
			if p.patch.Len()+len(b) > MaxPatchBytes {
				b = b[:max(0, MaxPatchBytes-p.patch.Len())]
				p.over = true
			}
			p.patch.Write(b)
			if end || p.over {
				p.patch.WriteByte('\n')
			}
		}
		return
	}
	if !start || !end {
		return // no path is that long
	}
	l := string(b)
	switch {
	case strings.HasPrefix(l, ":"):
		meta, rest, ok := strings.Cut(l, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 5 {
			return
		}
		fd := FileDiff{Status: "modified"}
		names := strings.Split(rest, "\t")
		fd.Path = unquote(names[len(names)-1])
		switch f[4][0] {
		case 'A':
			fd.Status = "added"
		case 'D':
			fd.Status = "deleted"
		case 'R':
			fd.Status = "renamed"
		}
		if len(names) == 2 {
			fd.From = unquote(names[0])
		}
		p.files = append(p.files, fd)
	case strings.HasPrefix(l, " "):
		p.stat.WriteString(l)
		p.stat.WriteByte('\n')
	default:
		if c := strings.SplitN(l, "\t", 3); len(c) == 3 {
			p.counts = append(p.counts, [3]string{c[0], c[1], c[2]})
		}
	}
}

// fileOf is the file a "diff --git a/x b/x" line is about.
func (p *diffParser) fileOf(head string) int {
	if p.at == nil {
		p.at = make(map[string]int, len(p.files))
		for i, f := range p.files {
			from := f.From
			if from == "" {
				from = f.Path
			}
			p.at[from+"\x00"+f.Path] = i
		}
	}
	head = strings.TrimPrefix(head, "diff --git ")
	if strings.HasPrefix(head, "\"") || strings.HasSuffix(head, "\"") {
		return p.quotedFile(head)
	}
	// Neither name is marked off, and either may hold " b/": every split is
	// tried against the names the ":" lines gave.
	for i := 0; ; {
		j := strings.Index(head[i:], " b/")
		if j < 0 {
			return -1
		}
		i += j
		if n, ok := p.at[strings.TrimPrefix(head[:i], "a/")+"\x00"+head[i+3:]]; ok {
			return n
		}
		i++
	}
}

// quotedFile is fileOf for names git writes in quotes (a tab, a quote or a
// line break in one).
func (p *diffParser) quotedFile(head string) int {
	for i, f := range p.files {
		from := f.From
		if from == "" {
			from = f.Path
		}
		for _, a := range []string{"a/" + from, strconv.Quote("a/" + from)} {
			rest, ok := strings.CutPrefix(head, a+" ")
			if ok && (rest == "b/"+f.Path || unquote(rest) == "b/"+f.Path) {
				return i
			}
		}
	}
	return -1
}

// settle files the patch read so far under its file.
func (p *diffParser) settle() {
	if p.cur >= 0 && p.inPatch && p.patches {
		t := p.patch.String()
		if p.over {
			t += "… [patch truncated]\n"
		}
		p.files[p.cur].Patch = t
	}
	p.patch.Reset()
	p.over = false
}

func (p *diffParser) done() []FileDiff {
	p.settle()
	byPath := map[string]int{}
	for i, f := range p.files {
		byPath[f.Path] = i
	}
	for i, c := range p.counts {
		// The same order as the ":" lines; by name if ever not as many.
		if len(p.counts) != len(p.files) {
			var ok bool
			if i, ok = byPath[unquote(c[2])]; !ok {
				continue
			}
		}
		if c[0] == "-" {
			p.files[i].Binary = true
			continue
		}
		p.files[i].Additions, _ = strconv.Atoi(c[0])
		p.files[i].Deletions, _ = strconv.Atoi(c[1])
	}
	return p.files
}

// unquote undoes git's quoting of a name with a control character, a quote or
// a backslash in it; with core.quotePath off the rest are printed as they are.
func unquote(s string) string {
	if len(s) < 2 || s[0] != '"' {
		return s
	}
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}

// hunkLine is the new file's line a "@@ -a,b +c,d @@" line starts at.
func hunkLine(h string) int {
	_, h, ok := strings.Cut(h, " +")
	if !ok {
		return 0
	}
	if i := strings.IndexAny(h, ", "); i >= 0 {
		h = h[:i]
	}
	n, _ := strconv.Atoi(h)
	return n
}

// revOf changes whenever the file on disk is written.
func revOf(root, path string) string {
	fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return ""
	}
	return strconv.FormatInt(fi.ModTime().UnixNano(), 36) + "-" + strconv.FormatInt(fi.Size(), 36)
}

// untracked lists the files git does not track and does not ignore.
func untracked(ctx context.Context, root string, paths ...string) []string {
	args := []string{"--literal-pathspecs", "ls-files", "--others", "--exclude-standard", "-z"}
	if len(paths) > 0 {
		args = append(append(args, "--"), paths...)
	}
	out, err := git(ctx, root, args...)
	if err != nil {
		return nil
	}
	var list []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			list = append(list, p)
		}
	}
	return list
}

// newFile is an untracked file as a diff. git will not diff one, and its
// content is its change: every line added. Read here rather than by a `git
// diff --no-index` each, which on a folder nobody ignored was thousands of
// processes.
func newFile(root, path string, patch bool) FileDiff {
	fd := FileDiff{Path: path, Status: "untracked", Rev: revOf(root, path), Line: 1}
	full := filepath.Join(root, filepath.FromSlash(path))
	fi, err := os.Lstat(full)
	if err != nil || tcc.OffLimits(full) {
		return fd
	}
	var body []byte
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		to, _ := os.Readlink(full)
		body, fd.Additions = []byte(filepath.ToSlash(to)), 1
	case fi.Mode().IsRegular():
		c := countsOf(full, fi)
		fd.Additions, fd.Binary = c.lines, c.binary
		if patch && !c.binary {
			body = head(full, MaxPatchBytes+1)
		}
	default:
		return fd // a repository of its own, a pipe
	}
	if patch {
		fd.Patch = addedPatch(path, body, fd.Additions, fd.Binary)
	}
	return fd
}

func head(path string, n int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, n))
	return b
}

// addedPatch writes the patch of a file that is all new, as git would.
func addedPatch(path string, body []byte, lines int, binary bool) string {
	var b strings.Builder
	b.WriteString("diff --git a/" + path + " b/" + path + "\nnew file\n")
	if binary {
		b.WriteString("Binary files /dev/null and b/" + path + " differ\n")
		return b.String()
	}
	if len(body) == 0 {
		return b.String()
	}
	b.WriteString("--- /dev/null\n+++ b/" + path + "\n@@ -0,0 +1," + strconv.Itoa(lines) + " @@\n")
	cut := len(body) > MaxPatchBytes
	if cut {
		body = body[:MaxPatchBytes]
	}
	ended := bytes.HasSuffix(body, []byte("\n"))
	for _, l := range bytes.Split(bytes.TrimSuffix(body, []byte("\n")), []byte("\n")) {
		b.WriteByte('+')
		b.Write(l)
		b.WriteByte('\n')
	}
	switch {
	case cut:
		b.WriteString("… [patch truncated]\n")
	case !ended:
		b.WriteString("\\ No newline at end of file\n")
	}
	return b.String()
}

// fileCounts is an untracked file's line count, kept while the file is not
// written: the list is asked for every few seconds.
type fileCounts struct {
	size, mtime int64
	lines       int
	binary      bool
}

var (
	countsMu   sync.Mutex
	countsKept = map[string]fileCounts{}
)

// maxCountsKept bounds countsKept; past it the map starts again.
const maxCountsKept = 8192

func countsOf(path string, fi os.FileInfo) fileCounts {
	size, mtime := fi.Size(), fi.ModTime().UnixNano()
	countsMu.Lock()
	c, ok := countsKept[path]
	countsMu.Unlock()
	if ok && c.size == size && c.mtime == mtime {
		return c
	}
	c = fileCounts{size: size, mtime: mtime}
	f, err := os.Open(path)
	if err != nil {
		return c
	}
	defer f.Close()
	buf := make([]byte, 64<<10)
	last := byte('\n')
	for first := true; ; first = false {
		n, err := f.Read(buf)
		// git's own test: a NUL near the start.
		if first && bytes.IndexByte(buf[:min(n, 8000)], 0) >= 0 {
			c.binary, last = true, '\n'
			break
		}
		if n > 0 {
			c.lines += bytes.Count(buf[:n], []byte{'\n'})
			last = buf[n-1]
		}
		if err != nil {
			break
		}
	}
	if last != '\n' {
		c.lines++
	}
	countsMu.Lock()
	if len(countsKept) >= maxCountsKept {
		countsKept = map[string]fileCounts{}
	}
	countsKept[path] = c
	countsMu.Unlock()
	return c
}

func git(ctx context.Context, cwd string, args ...string) (string, error) {
	if err := tcc.Check(cwd); err != nil {
		return "", err
	}
	cmd := hidewin.CommandContext(ctx, "git", append([]string{"-C", cwd}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", errors.New(strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// mergeBase finds where `branch` left the trunk, so a session's diff covers
// its own commits and not the trunk's. Returns "" when there is no other
// branch to measure against — a repo with only master, or master itself —
// and the caller keeps HEAD.
func mergeBase(ctx context.Context, cwd, branch string) (rev, trunk string) {
	if branch == "" || branch == "HEAD" { // detached: nothing to fork from
		return "", ""
	}
	args := []string{"for-each-ref", "--format=%(refname)"}
	for _, t := range DefaultBases {
		args = append(args, "refs/heads/"+t, "refs/remotes/origin/"+t)
	}
	out, err := git(ctx, cwd, args...)
	if err != nil {
		return "", ""
	}
	have := map[string]bool{}
	for _, r := range strings.Fields(out) {
		have[r] = true
	}
	for _, where := range []string{"refs/heads/", "refs/remotes/origin/"} {
		for _, t := range DefaultBases {
			if t == branch {
				return "", "" // on the trunk: its own commits are not "changes"
			}
			if have[where+t] {
				trunk = t
				break
			}
		}
		if trunk != "" {
			break
		}
	}
	if trunk == "" {
		return "", ""
	}
	// Against both the local trunk and the last fetched one, whichever the
	// branch left later: a local master is seldom pulled, and a branch cut
	// from origin/master was given everyone's commits since (2026-12-26: 296
	// files listed for a branch that changed 26).
	args = []string{"merge-base", "HEAD"}
	for _, r := range []string{"refs/heads/" + trunk, "refs/remotes/origin/" + trunk} {
		if have[r] {
			args = append(args, r)
		}
	}
	mb, err := git(ctx, cwd, args...)
	if err != nil {
		return "", ""
	}
	return strings.TrimSpace(mb), trunk
}
