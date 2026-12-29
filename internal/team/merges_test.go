package team

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

// A real repository: a GitHub merge commit, a squash merge listing its
// commits, a direct commit and an annotated tag. History links only this
// author's commits, by range and by subject, and reads the tag's commit.
func TestRealGitHistoryLinksMergesAndTags(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	now := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	step := 0
	run := func(who string, args ...string) string {
		t.Helper()
		step++
		d := now.Add(time.Duration(step) * time.Minute).Format(time.RFC3339)
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL="+who, "GIT_COMMITTER_NAME=x",
			"GIT_COMMITTER_EMAIL="+who, "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	sha := func() string { return run("me@ex.com", "rev-parse", "HEAD") }
	run("me@ex.com", "init", "-q", "-b", "main")
	run("me@ex.com", "commit", "-q", "--allow-empty", "-m", "start")

	// PR #7, merged with a merge commit: two of mine, one of someone else's.
	run("me@ex.com", "switch", "-q", "-c", "feat")
	run("me@ex.com", "commit", "-q", "--allow-empty", "-m", "feat: one")
	a := sha()
	run("other@ex.com", "commit", "-q", "--allow-empty", "-m", "feat: theirs")
	run("me@ex.com", "commit", "-q", "--allow-empty", "-m", "feat: two")
	b := sha()
	run("me@ex.com", "switch", "-q", "main")
	run("me@ex.com", "merge", "-q", "--no-ff", "feat", "-m", "Merge pull request #7 from me/feat")

	// PR #8, squashed: the branch's commits are listed in the squash body.
	run("me@ex.com", "switch", "-q", "-c", "fix")
	run("me@ex.com", "commit", "-q", "--allow-empty", "-m", "fix: the bug")
	c := sha()
	run("me@ex.com", "commit", "-q", "--allow-empty", "-m", "fix: a test")
	d := sha()
	run("me@ex.com", "switch", "-q", "main")
	run("me@ex.com", "commit", "-q", "--allow-empty", "-m", "Fix the bug (#8)", "-m", "* fix: the bug\n\n* fix: a test")

	// A direct commit is no pull request; a tag marks the release.
	run("me@ex.com", "commit", "-q", "--allow-empty", "-m", "docs: straight to main")
	run("me@ex.com", "tag", "-a", "v1.0.0", "-m", "release")
	tagged := sha()

	// Every hour of the test counts as reported.
	hours := map[int64]bool{}
	for h := now.Add(-time.Hour).Unix() / 3600; h <= now.Add(2*time.Hour).Unix()/3600; h++ {
		hours[h] = true
	}
	all := RealGit().(History)
	ms, ts := all.History(context.Background(), dir, "me@ex.com", now.Add(-time.Hour), hours)
	got := map[int][]string{}
	for _, m := range ms {
		got[m.Number] = m.Commits
	}
	if len(ms) != 2 || strings.Join(got[7], ",") != strings.Join(sorted(a, b), ",") || strings.Join(got[8], ",") != strings.Join(sorted(c, d), ",") {
		t.Fatalf("merges = %+v", ms)
	}
	if len(ts) != 1 || ts[0].Name != "v1.0.0" || ts[0].SHA != tagged {
		t.Fatalf("tags = %+v (want the commit %s)", ts, tagged)
	}

	// Without the email nothing can be linked; tags still come.
	if ms, ts := all.History(context.Background(), dir, "", now.Add(-time.Hour), hours); len(ms) != 0 || len(ts) != 1 {
		t.Fatalf("no email: %d merges, %d tags", len(ms), len(ts))
	}

	// A commit made in an hour no report covers is not sent, and a pull
	// request holding only such commits is not sent at all.
	none := map[int64]bool{}
	if ms, ts := all.History(context.Background(), dir, "me@ex.com", now.Add(-time.Hour), none); len(ms) != 0 || len(ts) != 1 {
		t.Fatalf("no reported hours: %d merges, %d tags", len(ms), len(ts))
	}
	// The same question again is answered from the cache, unchanged.
	if ms, _ := all.History(context.Background(), dir, "me@ex.com", now.Add(-time.Hour), hours); len(ms) != 2 {
		t.Fatalf("cached: %d merges", len(ms))
	}
}

func sorted(xs ...string) []string {
	out := append([]string(nil), xs...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

type fakeHistory struct{}

func (fakeHistory) History(_ context.Context, root, _ string, _ time.Time, _ map[int64]bool) ([]MergeInfo, []TagInfo) {
	at := time.Unix(1_765_000_000, 0)
	return []MergeInfo{{Number: 3, SHA: root + "m", At: at, Commits: []string{root + "c"}}},
		[]TagInfo{{Name: "v2.0.0", SHA: root + "t", At: at}}
}

// Two checkouts of one repository merge into one pull request; a tag's name
// is hashed when branch names are hidden; merges and tags ride page one only.
func TestHistoryMergesCheckoutsHidesTagsAndPages(t *testing.T) {
	var b Batch
	s := State{MachineID: "m1", HideBranch: true}
	s.history(context.Background(), fakeHistory{}, map[string]string{"/a": "https://x/r", "/b": "https://x/r"}, map[string]string{}, nil, time.Time{}, &b)
	if len(b.Merges) != 1 || strings.Join(b.Merges[0].Commits, ",") != "/ac,/bc" {
		t.Fatalf("merges = %+v", b.Merges)
	}
	if len(b.Tags) != 1 || !strings.HasPrefix(b.Tags[0].Name, "h:") {
		t.Fatalf("tags = %+v", b.Tags)
	}
	b.Buckets = make([]teamapi.Bucket, teamapi.MaxBuckets+1)
	pages := Pages(s, b, "test")
	if len(pages) != 2 || len(pages[0].Merges) != 1 || len(pages[0].Tags) != 1 || pages[1].Merges != nil || pages[1].Tags != nil {
		t.Fatalf("pages carry merges %d/%d", len(pages[0].Merges), len(pages[1].Merges))
	}
}

// A server built on contract 1.1 decodes a 1.2 report: the new fields are
// ignored and every bucket arrives.
func TestOldServerDecodesReportWithMerges(t *testing.T) {
	rep := teamapi.UsageReport{Major: 1, Minor: teamapi.Minor, Buckets: []teamapi.Bucket{{SessionID: "s", Commits: []string{"c"}}},
		Merges: []teamapi.Merge{{Repo: "r", Number: 1, SHA: "m", Commits: []string{"c"}}}, Tags: []teamapi.Tag{{Repo: "r", Name: "v1", SHA: "t"}}}
	raw, _ := json.Marshal(rep)
	var old struct {
		Major   int              `json:"major"`
		Minor   int              `json:"minor"`
		Status  teamapi.Status   `json:"status"`
		Buckets []teamapi.Bucket `json:"buckets"`
	}
	if err := json.Unmarshal(raw, &old); err != nil || len(old.Buckets) != 1 || old.Buckets[0].SessionID != "s" {
		t.Fatalf("old decode: %v %+v", err, old)
	}
}

// A pull request GitHub's list says a cloud agent opened is marked; the same
// number elsewhere, one opened by a person and another host's are not.
func TestMergesNameTheCloudAgent(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	if err := s.UpsertGitHubPRs(ctx, "Acme/API", []store.GitHubPR{
		{Number: 7, URL: "https://github.com/Acme/API/pull/7", State: "merged", CloudAgent: "claude"},
		{Number: 8, URL: "https://github.com/Acme/API/pull/8", State: "merged"},
	}, 1); err != nil {
		t.Fatal(err)
	}
	ms := []teamapi.Merge{
		{Repo: "https://github.com/acme/api", Number: 7}, {Repo: "https://github.com/acme/api", Number: 8},
		{Repo: "https://github.com/acme/web", Number: 7}, {Repo: "https://gitlab.com/acme/api", Number: 7},
	}
	if err := markCloud(ctx, s.DB(), ms); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, m := range ms {
		got = append(got, m.CloudAgent)
	}
	if strings.Join(got, "|") != "claude|||" {
		t.Fatalf("cloud agents = %q", got)
	}
	raw, _ := json.Marshal(ms[1])
	if strings.Contains(string(raw), "cloud_agent") {
		t.Fatalf("an empty mark is sent: %s", raw)
	}
}
