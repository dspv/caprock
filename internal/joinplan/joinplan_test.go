package joinplan

import (
	"errors"
	"strings"
	"testing"
)

func TestCleanOrdersToolsAndDropsRepeats(t *testing.T) {
	p := Plan{Tools: []string{"python", "git", " node ", "git"}, Repos: []string{" https://github.com/a/b ", "", "https://github.com/a/b", "git@github.com:a/c.git"}}.Clean()
	if strings.Join(p.Tools, ",") != "git,node,python" {
		t.Fatalf("tools: %v", p.Tools)
	}
	if len(p.Repos) != 2 || p.Repos[0] != "https://github.com/a/b" || p.Repos[1] != "git@github.com:a/c.git" {
		t.Fatalf("repos: %q", p.Repos)
	}
}

func TestCheckRefusesWhatAKeyCannotDo(t *testing.T) {
	if err := (Plan{Tools: []string{"rust"}}).Check(nil); err == nil || !strings.Contains(err.Error(), "rust") {
		t.Fatalf("an unknown tool: %v", err)
	}
	many := Plan{}
	for i := 0; i <= MaxRepos; i++ {
		many.Repos = append(many.Repos, "https://github.com/a/b"+strings.Repeat("x", i))
	}
	if err := many.Check(nil); err == nil {
		t.Fatal("too many repositories passed")
	}
	bad := errors.New("not an address")
	if err := (Plan{Repos: []string{"ftp://x"}}).Check(func(string) error { return bad }); !errors.Is(err, bad) {
		t.Fatalf("the address check was not asked: %v", err)
	}
	if err := (Plan{Tools: Tools, Repos: []string{"https://github.com/a/b"}}).Check(func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestStepsFollowThePlan(t *testing.T) {
	p := Plan{Tools: []string{ToolGit, ToolGH}, SignIns: true, AcceptBypass: true, Repos: []string{"https://github.com/o/app.git"}}
	got := Steps(p, Offer{Git: true, GitHub: true, GitLab: []string{"gitlab.example.com"}})
	var ids []string
	for _, s := range got {
		if s.State != Pending {
			t.Fatalf("%s starts %s", s.ID, s.State)
		}
		ids = append(ids, s.ID)
	}
	want := "tool:git,tool:gh,sign_in:git,sign_in:github,sign_in:gitlab:gitlab.example.com,sign_in:ssh_key,bypass,repo:1"
	if strings.Join(ids, ",") != want {
		t.Fatalf("steps:\n got %s\nwant %s", strings.Join(ids, ","), want)
	}
	if got[len(got)-1].Label != "Clone app" {
		t.Fatalf("repo label: %q", got[len(got)-1].Label)
	}
}

// The bypass warning is accepted only when the user ticked it: a plan
// without the tick has no such step, whatever else it holds.
func TestNoBypassStepWithoutTheTick(t *testing.T) {
	p := Plan{Tools: Tools, SignIns: true, Repos: []string{"https://github.com/o/a"}}
	for _, s := range Steps(p, Offer{Git: true, GitHub: true}) {
		if s.Kind == KindBypass {
			t.Fatalf("a plan without accept_bypass has a bypass step: %+v", s)
		}
	}
	if (Plan{}).Empty() != true || (Plan{AcceptBypass: true}).Empty() {
		t.Fatal("Empty")
	}
}

func TestRepoName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/app.git":   "app",
		"https://github.com/o/app/":      "app",
		"git@github.com:o/tool.git":      "tool",
		"git@gitlab.example.com:grp/sub": "sub",
	} {
		if got := RepoName(in); got != want {
			t.Errorf("RepoName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckProgress(t *testing.T) {
	if !errors.Is(CheckProgress(Progress{}), ErrNoSteps) {
		t.Fatal("no steps passed")
	}
	if CheckProgress(Progress{Steps: []Step{{ID: "x", State: "weird"}}}) == nil {
		t.Fatal("an unknown state passed")
	}
	if err := CheckProgress(Progress{Steps: []Step{{ID: "tool:git", Label: "Git", State: OK}}}); err != nil {
		t.Fatal(err)
	}
}

// ADR-129: the terminal and the cloud CLIs are copy steps after the
// sign-ins, the terminal waits for Git there, and lines to include travel
// only with the terminal.
func TestPlanCopiesTerminalAndCloud(t *testing.T) {
	p := Plan{Cloud: []string{"wrangler", " aws ", "aws"}, IncludeLines: []string{".zshrc:abc"}}.Clean()
	if strings.Join(p.Cloud, ",") != "aws,wrangler" || p.IncludeLines != nil || p.Empty() {
		t.Fatalf("%+v", p)
	}
	p = Plan{Terminal: true, IncludeLines: []string{".zshrc:abc", ".zshrc:abc", " "}, SignIns: true}.Clean()
	if strings.Join(p.IncludeLines, ",") != ".zshrc:abc" {
		t.Fatalf("include %v", p.IncludeLines)
	}
	if err := (Plan{Cloud: []string{"gcloud"}}).Check(nil); err == nil || !strings.Contains(err.Error(), "gcloud") {
		t.Fatalf("gcloud: %v", err)
	}
	steps := Steps(Plan{Terminal: true, Cloud: []string{"aws"}, SignIns: true, Repos: []string{"https://github.com/a/b"}}, Offer{})
	var ids []string
	for _, s := range steps {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "sign_in:git,sign_in:github,sign_in:ssh_key,copy:terminal,copy:aws,repo:1" {
		t.Fatalf("steps %v", ids)
	}
	if Needs(steps[3]) != WaitsGit || Needs(steps[4]) != "" {
		t.Fatalf("needs %q %q", Needs(steps[3]), Needs(steps[4]))
	}
}
