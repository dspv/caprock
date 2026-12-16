// Package joinplan is what a join key sets up on the new computer (ADR-108
// amended 2026-12-10, issue #1095 variant A): the options the user ticked
// under Settings → Computers → Connect a computer when making the key — tools
// installed for the user only, the main computer's Git and forge sign-ins
// brought over the link, Claude Code's bypass warning accepted (only on an
// explicit "I accept" tick), and repositories cloned — and the steps that
// carry it out, with their progress.
//
// The plan is made with the key and bound to it on the computer that made
// it: the issuer keeps it beside the key's hash and its daemon, not a page,
// drives the steps once the new computer has joined. The key string itself
// stays what it was — a rendezvous and a secret — so no repository name or
// option sits in a shell's history; the new computer learns the steps over
// the key's pinned rendezvous channel, to print them as they finish.
//
// Pure: no I/O, so every rule is tested on every OS.
package joinplan

import (
	"errors"
	"fmt"
	"strings"
)

// The tools a plan may install, in the order they run: Git first (the GitHub
// CLI's setup-git and every clone need it), then Node.js, the GitHub CLI and
// Python.
const (
	ToolGit    = "git"
	ToolNode   = "node"
	ToolGH     = "gh"
	ToolPython = "python"
)

// Tools are the tools a plan may name, in the order they run.
var Tools = []string{ToolGit, ToolNode, ToolGH, ToolPython}

// ToolLabel is a tool's name as a person reads it.
func ToolLabel(id string) string {
	switch id {
	case ToolGit:
		return "Git"
	case ToolNode:
		return "Node.js"
	case ToolGH:
		return "GitHub CLI"
	case ToolPython:
		return "Python"
	}
	return id
}

// MaxRepos bounds the repositories one key clones.
const MaxRepos = 20

// Plan is what the user ticked when making the key.
type Plan struct {
	// Tools to install there, each for the user only (no administrator
	// prompt on Windows): ToolGit, ToolNode, ToolGH, ToolPython.
	Tools []string `json:"tools,omitempty"`
	// SignIns brings this computer's Git name and email, its GitHub CLI's
	// and GitLab CLI's sign-ins, and makes an SSH key there for git
	// (ADR-113's items), over the end-to-end encrypted link.
	SignIns bool `json:"sign_ins,omitempty"`
	// AcceptBypass accepts Claude Code's one-time bypass warning there. Set
	// only from the user's own "I accept" tick on the computer that makes
	// the key (ADR-041 amended 2026-12-10); never a default.
	AcceptBypass bool `json:"accept_bypass,omitempty"`
	// Repos are cloned there, into its default clone folder.
	Repos []string `json:"repos,omitempty"`
}

// Empty reports whether the plan sets nothing up: a key made the old way.
func (p Plan) Empty() bool {
	return len(p.Tools) == 0 && !p.SignIns && !p.AcceptBypass && len(p.Repos) == 0
}

// Clean is the plan with tools in their running order and no repeats, and
// repositories trimmed, blank lines dropped and repeats removed. It does not
// judge them: Check does.
func (p Plan) Clean() Plan {
	out := Plan{SignIns: p.SignIns, AcceptBypass: p.AcceptBypass}
	want := map[string]bool{}
	for _, t := range p.Tools {
		want[strings.TrimSpace(t)] = true
	}
	for _, t := range Tools {
		if want[t] {
			out.Tools = append(out.Tools, t)
			delete(want, t)
		}
	}
	// One it does not know stays, last, for Check to refuse by name.
	for _, t := range p.Tools {
		if t = strings.TrimSpace(t); want[t] {
			out.Tools = append(out.Tools, t)
			delete(want, t)
		}
	}
	seen := map[string]bool{}
	for _, r := range p.Repos {
		r = strings.TrimSpace(r)
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		out.Repos = append(out.Repos, r)
	}
	return out
}

// Check refuses a tool the plan cannot install, too many repositories, or a
// repository address checkURL refuses (projects.CheckCloneURL in the API).
// Call it on a Clean plan.
func (p Plan) Check(checkURL func(string) error) error {
	known := map[string]bool{}
	for _, t := range Tools {
		known[t] = true
	}
	for _, t := range p.Tools {
		if !known[t] {
			return fmt.Errorf("%q is not a tool a key installs: say %s", t, strings.Join(Tools, ", "))
		}
	}
	if len(p.Repos) > MaxRepos {
		return fmt.Errorf("a key clones at most %d repositories", MaxRepos)
	}
	if checkURL != nil {
		for _, r := range p.Repos {
			if err := checkURL(r); err != nil {
				return err
			}
		}
	}
	return nil
}

// The kinds of step.
const (
	KindTool   = "tool"
	KindSignIn = "sign_in"
	KindBypass = "bypass"
	KindRepo   = "repo"
)

// The sign-ins brought, as internal/carry names them.
const (
	SignInGit    = "git"
	SignInGitHub = "github"
	SignInGitLab = "gitlab"
	SignInSSHKey = "ssh_key"
)

// The states of a step.
const (
	Pending = "pending"
	Running = "running"
	OK      = "ok"
	Failed  = "failed"
	// Skipped: nothing to do (this computer has no such sign-in to bring,
	// or there is no command for it on that system); Detail says why.
	Skipped = "skipped"
)

// Step is one thing the plan does there.
type Step struct {
	// ID is unique in a plan: tool:node, sign_in:github,
	// sign_in:gitlab:gitlab.example.com, bypass, repo:1.
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// What is the tool's id, the sign-in's name (git, github, gitlab,
	// ssh_key) or the repository's address.
	What string `json:"what,omitempty"`
	// Host is a GitLab sign-in's host.
	Host   string `json:"host,omitempty"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// Final reports whether a step is over.
func (s Step) Final() bool {
	return s.State == OK || s.State == Failed || s.State == Skipped
}

// Offer is what the computer making the key has to bring (carry.Offer's
// presence, no names): a Git identity, a GitHub sign-in, GitLab hosts.
type Offer struct {
	Git    bool
	GitHub bool
	GitLab []string
}

// Steps lays a clean plan out as steps, every one pending: tools, then
// sign-ins (Git name and email, GitHub, each GitLab host, then an SSH key,
// which is added to the forges signed in there), then the bypass warning,
// then each repository — so a clone has Git and the sign-in it may need.
func Steps(p Plan, o Offer) []Step {
	var out []Step
	for _, t := range p.Tools {
		out = append(out, Step{ID: KindTool + ":" + t, Kind: KindTool, What: t, Label: ToolLabel(t), State: Pending})
	}
	if p.SignIns {
		out = append(out,
			Step{ID: KindSignIn + ":" + SignInGit, Kind: KindSignIn, What: SignInGit, Label: "Git name and email", State: Pending},
			Step{ID: KindSignIn + ":" + SignInGitHub, Kind: KindSignIn, What: SignInGitHub, Label: "GitHub sign-in", State: Pending})
		for _, h := range o.GitLab {
			out = append(out, Step{ID: KindSignIn + ":" + SignInGitLab + ":" + h, Kind: KindSignIn, What: SignInGitLab, Host: h, Label: "GitLab sign-in (" + h + ")", State: Pending})
		}
		out = append(out, Step{ID: KindSignIn + ":" + SignInSSHKey, Kind: KindSignIn, What: SignInSSHKey, Label: "SSH key for git", State: Pending})
	}
	if p.AcceptBypass {
		out = append(out, Step{ID: KindBypass, Kind: KindBypass, Label: "Claude Code's bypass warning", State: Pending})
	}
	for i, r := range p.Repos {
		out = append(out, Step{ID: fmt.Sprintf("%s:%d", KindRepo, i+1), Kind: KindRepo, What: r, Label: "Clone " + RepoName(r), State: Pending})
	}
	return out
}

// RepoName is the folder a clone of addr makes: its last path segment
// without .git.
func RepoName(addr string) string {
	p := strings.TrimRight(addr, "/")
	if i := strings.LastIndexAny(p, "/:"); i >= 0 {
		p = p[i+1:]
	}
	p = strings.TrimSuffix(p, ".git")
	if p == "" {
		return addr
	}
	return p
}

// Progress is how a plan stands: on the computer that made the key (GET
// /v1/machines/{id}/join-setup) and, pushed to it after every change, on the
// new computer (GET /v1/join/progress), where `caprock join` prints it.
type Progress struct {
	// From is the computer driving the setup, by name (on the new one).
	From string `json:"from,omitempty"`
	// Machine is the computer being set up (on the one driving it).
	Machine string `json:"machine,omitempty"`
	Steps   []Step `json:"steps"`
	// Done: every step is over; Failed counts those that failed.
	Done      bool  `json:"done"`
	Failed    int   `json:"failed,omitempty"`
	StartedAt int64 `json:"started_at,omitempty"`
	UpdatedAt int64 `json:"updated_at,omitempty"`
}

// ErrNoSteps is a progress report that lists no step.
var ErrNoSteps = errors.New("a setup's progress lists its steps")

// CheckProgress refuses a pushed report that is not one: no steps, a step
// without an id or with a state no step has, or too many of them.
func CheckProgress(p Progress) error {
	if len(p.Steps) == 0 {
		return ErrNoSteps
	}
	if len(p.Steps) > 64 {
		return errors.New("too many steps")
	}
	for _, s := range p.Steps {
		switch s.State {
		case Pending, Running, OK, Failed, Skipped:
		default:
			return fmt.Errorf("step %q has no state a step has", s.ID)
		}
		if s.ID == "" || len(s.Label) > 300 || len(s.Detail) > 2000 {
			return errors.New("a step needs an id and short words")
		}
	}
	return nil
}
