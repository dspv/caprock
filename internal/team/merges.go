package team

import (
	"bytes"
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/teamapi"
)

// History reads what a repository's default branch shows since a time: the
// pull requests merged into it that hold any of email's commits, and its
// tags (contract 1.2). A Git that does not implement it sends neither.
type History interface {
	History(ctx context.Context, root, email string, since time.Time) ([]MergeInfo, []TagInfo)
}

// MergeInfo is one merged pull request: its number, the commit on the
// default branch, its time, and the hashes of email's commits in it.
type MergeInfo struct {
	Number  int
	SHA     string
	At      time.Time
	Commits []string
}

// TagInfo is one tag on the default branch and the commit it points at.
type TagInfo struct {
	Name string
	SHA  string
	At   time.Time
}

var (
	// GitHub's merge commit, Bitbucket's, and GitLab's (number in the body).
	mergeGitHub    = regexp.MustCompile(`^Merge pull request #(\d+) from `)
	mergeBitbucket = regexp.MustCompile(`^Merged in .*\(pull request #(\d+)\)`)
	mergeGitLab    = regexp.MustCompile(`(?m)^See merge request \S*!(\d+)\s*$`)
	// A squash merge's title ends "(#N)" on GitHub.
	squashTitle = regexp.MustCompile(`\s*\(#(\d+)\)\s*$`)
)

func git(ctx context.Context, root string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := hidewin.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return "", false
	}
	return out.String(), true
}

// defaultRef is the remote's default branch as this clone knows it, else a
// main or master branch, remote first; "" when there is none.
func defaultRef(ctx context.Context, root string) string {
	if out, ok := git(ctx, root, "symbolic-ref", "-q", "refs/remotes/origin/HEAD"); ok && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out)
	}
	for _, r := range []string{"refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"} {
		if _, ok := git(ctx, root, "rev-parse", "-q", "--verify", r); ok {
			return r
		}
	}
	return ""
}

// History reads it with the git on PATH. Subjects are read to match a
// squash merge to the commits it took; none of them leaves this function.
func (gitRunner) History(ctx context.Context, root, email string, since time.Time) ([]MergeInfo, []TagInfo) {
	ref := defaultRef(ctx, root)
	if ref == "" {
		return nil, nil
	}
	sinceArg := "--since=" + since.UTC().Format(time.RFC3339)

	var merges []MergeInfo
	if email != "" {
		mine := map[string]bool{}
		bySubject := map[string][]string{}
		if out, ok := git(ctx, root, "log", "--all", "--no-merges", "--author="+email, sinceArg, "--format=%H%x00%s"); ok {
			for _, line := range strings.Split(out, "\n") {
				sha, subj, ok := strings.Cut(line, "\x00")
				if !ok || len(sha) < 40 {
					continue
				}
				mine[sha] = true
				bySubject[strings.TrimSpace(subj)] = append(bySubject[strings.TrimSpace(subj)], sha)
			}
		}
		if len(mine) > 0 {
			out, _ := git(ctx, root, "log", "--first-parent", sinceArg, "--format=%H%x00%P%x00%ct%x00%s%x00%b%x1e", ref)
			for _, rec := range strings.Split(out, "\x1e") {
				f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x00", 5)
				if len(f) < 5 || len(f[0]) < 40 {
					continue
				}
				sha, parents, subj, body := f[0], strings.Fields(f[1]), f[3], f[4]
				sec, _ := strconv.ParseInt(f[2], 10, 64)
				m := MergeInfo{SHA: sha, At: time.Unix(sec, 0)}
				seen := map[string]bool{}
				add := func(c string) {
					if mine[c] && !seen[c] && c != sha {
						seen[c] = true
						m.Commits = append(m.Commits, c)
					}
				}
				if len(parents) == 2 {
					n := firstNumber(subj, body, mergeGitHub, mergeBitbucket, mergeGitLab)
					if n == 0 {
						continue
					}
					m.Number = n
					if rl, ok := git(ctx, root, "rev-list", parents[0]+".."+parents[1]); ok {
						for _, c := range strings.Fields(rl) {
							add(c)
						}
					}
				} else if len(parents) == 1 {
					sm := squashTitle.FindStringSubmatchIndex(subj)
					if sm == nil {
						continue
					}
					m.Number, _ = strconv.Atoi(subj[sm[2]:sm[3]])
					for _, c := range bySubject[strings.TrimSpace(subj[:sm[0]])] {
						add(c)
					}
					for _, line := range strings.Split(body, "\n") {
						if s, ok := strings.CutPrefix(strings.TrimSpace(line), "* "); ok {
							for _, c := range bySubject[strings.TrimSpace(s)] {
								add(c)
							}
						}
					}
				}
				if m.Number > 0 && len(m.Commits) > 0 {
					sort.Strings(m.Commits)
					merges = append(merges, m)
				}
			}
		}
	}

	var tags []TagInfo
	if out, ok := git(ctx, root, "for-each-ref", "--merged="+ref,
		"--format=%(refname:short)%00%(objectname)%00%(*objectname)%00%(creatordate:unix)", "refs/tags"); ok {
		for _, line := range strings.Split(out, "\n") {
			f := strings.Split(line, "\x00")
			if len(f) != 4 || f[0] == "" {
				continue
			}
			sha := f[1]
			if f[2] != "" {
				sha = f[2] // an annotated tag: the commit, not the tag object
			}
			sec, _ := strconv.ParseInt(f[3], 10, 64)
			at := time.Unix(sec, 0)
			if at.Before(since) {
				continue
			}
			tags = append(tags, TagInfo{Name: f[0], SHA: sha, At: at})
		}
	}
	return merges, tags
}

func firstNumber(subj, body string, res ...*regexp.Regexp) int {
	for _, re := range res {
		for _, s := range []string{subj, body} {
			if m := re.FindStringSubmatch(s); m != nil {
				n, _ := strconv.Atoi(m[1])
				return n
			}
		}
	}
	return 0
}

// history adds the merges and tags of the repositories in this batch to it,
// newest first within the contract's caps. Two checkouts of one repository
// (worktrees) are read once each and merged by number and by tag name.
func (s State) history(ctx context.Context, h History, roots map[string]string, emails map[string]string, since time.Time, b *Batch) {
	type mk struct {
		repo string
		n    int
	}
	merges := map[mk]*teamapi.Merge{}
	tags := map[[2]string]teamapi.Tag{}
	rs := make([]string, 0, len(roots))
	for root := range roots {
		rs = append(rs, root)
	}
	sort.Strings(rs)
	for _, root := range rs {
		repo := roots[root]
		ms, ts := h.History(ctx, root, emails[root], since)
		for _, m := range ms {
			k := mk{repo, m.Number}
			if have, ok := merges[k]; ok {
				have.Commits = union(have.Commits, m.Commits)
				continue
			}
			merges[k] = &teamapi.Merge{Repo: repo, Number: m.Number, SHA: m.SHA, At: m.At.Unix(), Commits: m.Commits}
		}
		for _, t := range ts {
			name := s.maybeHash(t.Name, s.HideBranch)
			tags[[2]string{repo, name}] = teamapi.Tag{Repo: repo, Name: name, SHA: t.SHA, At: t.At.Unix()}
		}
	}
	for _, m := range merges {
		b.Merges = append(b.Merges, *m)
	}
	sort.Slice(b.Merges, func(i, j int) bool {
		if b.Merges[i].At != b.Merges[j].At {
			return b.Merges[i].At > b.Merges[j].At
		}
		return b.Merges[i].Repo+strconv.Itoa(b.Merges[i].Number) < b.Merges[j].Repo+strconv.Itoa(b.Merges[j].Number)
	})
	if len(b.Merges) > teamapi.MaxMerges {
		b.Merges = b.Merges[:teamapi.MaxMerges]
	}
	for _, t := range tags {
		b.Tags = append(b.Tags, t)
	}
	sort.Slice(b.Tags, func(i, j int) bool {
		if b.Tags[i].At != b.Tags[j].At {
			return b.Tags[i].At > b.Tags[j].At
		}
		return b.Tags[i].Repo+b.Tags[i].Name < b.Tags[j].Repo+b.Tags[j].Name
	})
	if len(b.Tags) > teamapi.MaxTags {
		b.Tags = b.Tags[:teamapi.MaxTags]
	}
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range append(append([]string(nil), a...), b...) {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}
