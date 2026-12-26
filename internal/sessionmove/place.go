package sessionmove

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dspv/caprock/internal/agents"
)

// Placed is a checkout rebuilt here: a new worktree.
type Placed struct {
	// Dir is the worktree's top level, Branch the branch it is on.
	Dir    string
	Branch string
	// Renamed says the branch is not the one it had on the other computer,
	// and why: "in use" (checked out in another folder here), "ahead" (the
	// branch here has commits that one lacked) or "detached" (it was on no
	// branch there).
	Renamed string

	repo string
	// What Undo puts back: the branch made, or moved forward from.
	made  bool
	moved string
	head  string
}

// Place rebuilds a packed checkout as a new worktree of the repository at
// repo: the pack's objects in, a branch, the worktree, and the uncommitted
// state over it. No other checkout is touched, no branch loses a commit, and
// on an error everything it made is gone again.
func Place(ctx context.Context, repo, pack string, c Checkout, w Work) (p Placed, err error) {
	if !ValidID(w.Head) || (w.Index != "" && !ValidID(w.Index)) || (w.Tree != "" && !ValidID(w.Tree)) || (w.Index == "") != (w.Tree == "") {
		return p, errors.New("the move names no commit git would know")
	}
	if fi, err := os.Stat(pack); err == nil && fi.Size() > 0 {
		f, err := os.Open(pack)
		if err != nil {
			return p, err
		}
		_, err = gitCall{dir: repo, stdin: f}.run(ctx, "index-pack", "--stdin", "--fix-thin")
		_ = f.Close()
		if err != nil {
			return p, fmt.Errorf("the changes did not unpack: %w", err)
		}
	}
	tips := []string{w.Head}
	if w.Tree != "" {
		tips = append(tips, w.Tree)
	}
	// Everything those commits need is here, before anything is built on them.
	if _, err := (gitCall{dir: repo}).run(ctx, append(append([]string{"rev-list", "--objects", "--quiet"}, tips...), "--not", "--all")...); err != nil {
		return p, fmt.Errorf("this computer's copy of the repository lacks commits the work builds on: %w", err)
	}
	p = Placed{repo: repo, head: w.Head}
	defer func() {
		if err != nil {
			p.Undo(context.WithoutCancel(ctx))
			p = Placed{}
		}
	}()
	if err = p.takeBranch(ctx, c); err != nil {
		return p, err
	}
	p.Dir, err = agents.AddWorktreeOn(ctx, repo, p.Branch)
	if err != nil && p.Renamed == "" {
		// Git keeps the branch for something no worktree lists: a rebase of
		// it under way here. A branch of its own, then.
		p.Undo(ctx)
		p = Placed{repo: repo, head: w.Head, Renamed: "in use"}
		if err = p.newBranch(ctx, c.Branch); err != nil {
			return p, err
		}
		p.Dir, err = agents.AddWorktreeOn(ctx, repo, p.Branch)
	}
	if err != nil {
		return p, err
	}
	if w.Tree != "" {
		// A sparse copy would leave out what lies outside its cone, and lose
		// the edits there: this worktree has every file.
		if on, _ := git(ctx, p.Dir, "config", "--type=bool", "--get", "core.sparseCheckout"); on == "true" {
			if _, err = git(ctx, p.Dir, "sparse-checkout", "disable"); err != nil {
				return p, err
			}
		}
		// Files and index as they were on disk, then the index alone back to
		// what was staged: the rest reads as unstaged and untracked again.
		if _, err = git(ctx, p.Dir, "read-tree", "--reset", "-u", w.Tree); err != nil {
			return p, err
		}
		if err = allOnDisk(ctx, p.Dir); err != nil {
			return p, err
		}
		if _, err = git(ctx, p.Dir, "read-tree", w.Index); err != nil {
			return p, err
		}
		_, _ = git(ctx, p.Dir, "update-index", "-q", "--refresh")
	}
	return p, nil
}

// allOnDisk fails when a file of the index is not in the worktree. Existence
// alone: a file a filter rewrites reads as changed the moment it is there.
func allOnDisk(ctx context.Context, dir string) error {
	flagged, err := gitCall{dir: dir}.run(ctx, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for _, l := range strings.Split(flagged, "\x00") {
		if strings.HasPrefix(l, "S ") || strings.HasPrefix(l, "s ") {
			return fmt.Errorf("%s did not arrive: git left it out of the new worktree", l[2:])
		}
	}
	gone, err := gitCall{dir: dir}.run(ctx, "ls-files", "-d", "-z")
	if err != nil {
		return err
	}
	if first, _, _ := strings.Cut(gone, "\x00"); first != "" {
		return fmt.Errorf("%s did not arrive: it is not in the new worktree", first)
	}
	return nil
}

// branchHere is the branch of that name here. Where file names have no case
// (macOS, Windows) git answers for "topic" with "Topic", another branch: that
// one is other, and the name is not free.
func branchHere(ctx context.Context, repo, name string) (at string, other bool, err error) {
	out, err := git(ctx, repo, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads")
	if err != nil {
		return "", false, err
	}
	for _, l := range strings.Split(out, "\n") {
		id, ref, _ := strings.Cut(strings.TrimSpace(l), " ")
		b := strings.TrimPrefix(ref, "refs/heads/")
		if b == name {
			return id, false, nil
		}
		other = other || strings.EqualFold(b, name)
	}
	return "", other, nil
}

// takeBranch puts a branch at the head: the one it had there when that loses
// nothing here, else a new one named after it.
func (p *Placed) takeBranch(ctx context.Context, c Checkout) error {
	b := c.Branch
	if b != "" {
		if _, err := git(ctx, p.repo, "check-ref-format", "--branch", b); err != nil || strings.HasPrefix(b, "-") {
			return fmt.Errorf("%q is not a branch name", b)
		}
	}
	ref := "refs/heads/" + b
	at, other := "", false
	if b != "" {
		var err error
		if at, other, err = branchHere(ctx, p.repo, b); err != nil {
			return err
		}
	}
	switch {
	case b == "":
		p.Renamed = "detached"
	case other && at == "":
		p.Renamed = "in use"
	case at == "":
		// refs/heads/feat blocks refs/heads/feat/x: then a new name too.
		if _, err := git(ctx, p.repo, "update-ref", ref, p.head, strings.Repeat("0", len(p.head))); err == nil {
			p.Branch, p.made = b, true
			p.setUpstream(ctx, c)
			return nil
		}
		p.Renamed = "in use"
	default:
		used, err := agents.BranchWorktree(ctx, p.repo, b)
		switch {
		case err != nil:
			return err
		case used != "":
			p.Renamed = "in use"
		case at == p.head:
			p.Branch = b
			return nil
		default:
			if _, err := git(ctx, p.repo, "merge-base", "--is-ancestor", at, p.head); err != nil {
				p.Renamed = "ahead"
				break
			}
			if _, err := git(ctx, p.repo, "update-ref", ref, p.head, at); err != nil {
				return err
			}
			p.Branch, p.moved = b, at
			return nil
		}
	}
	return p.newBranch(ctx, b)
}

// newBranch puts a new branch, named after b, at the head.
func (p *Placed) newBranch(ctx context.Context, b string) error {
	base := "caprock/moved"
	if b != "" {
		base += "-" + strings.ReplaceAll(b, "/", "-")
	}
	for i := 1; i < 1000; i++ {
		name := base
		if i > 1 {
			name += "-" + strconv.Itoa(i)
		}
		if _, err := git(ctx, p.repo, "update-ref", "refs/heads/"+name, p.head, strings.Repeat("0", len(p.head))); err == nil {
			p.Branch, p.made = name, true
			return nil
		} else if _, gone := git(ctx, p.repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+name); gone != nil {
			return err // not taken: git refused for another reason
		}
	}
	return errors.New("no free branch name for the moved work")
}

// setUpstream makes a new branch push where it pushed there, when this
// repository has a remote of that name.
func (p *Placed) setUpstream(ctx context.Context, c Checkout) {
	if c.PushRemote == "" || !strings.HasPrefix(c.PushRef, "refs/heads/") || strings.HasPrefix(c.PushRemote, "-") {
		return
	}
	if _, err := git(ctx, p.repo, "config", "--get", "remote."+c.PushRemote+".url"); err != nil {
		return
	}
	_, _ = git(ctx, p.repo, "config", "branch."+p.Branch+".remote", c.PushRemote)
	_, _ = git(ctx, p.repo, "config", "branch."+p.Branch+".merge", c.PushRef)
}

// Undo takes back what Place made: the worktree, and the branch it created
// or moved forward. A branch someone moved since is left.
func (p Placed) Undo(ctx context.Context) {
	if p.Dir != "" {
		_, _ = git(ctx, p.repo, "worktree", "remove", "--force", p.Dir)
	}
	switch {
	case p.made:
		if _, err := git(ctx, p.repo, "update-ref", "-d", "refs/heads/"+p.Branch, p.head); err == nil {
			_, _ = git(ctx, p.repo, "config", "--remove-section", "branch."+p.Branch)
		}
	case p.moved != "":
		_, _ = git(ctx, p.repo, "update-ref", "refs/heads/"+p.Branch, p.moved, p.head)
	}
}

// Folder is the session's folder inside the worktree: sub when the checkout
// has it, else the top.
func (p Placed) Folder(sub string) string {
	if sub == "" {
		return p.Dir
	}
	rel := filepath.FromSlash(sub)
	if !filepath.IsLocal(rel) {
		return p.Dir
	}
	d := filepath.Join(p.Dir, rel)
	if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
		return p.Dir
	}
	return d
}
