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
	"regexp"
	"strings"
	"unicode"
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
	// Terminal brings this computer's terminal there (ADR-129): Oh My Zsh
	// and its custom plugins and themes, the shell dotfiles without the
	// lines that look like secrets, Nerd Fonts, iTerm2 and its settings.
	Terminal bool `json:"terminal,omitempty"`
	// IncludeLines are the dotfile lines that look like secrets the user
	// chose to bring anyway, by carry.SecretLine ID; every other is left
	// out.
	IncludeLines []string `json:"include_lines,omitempty"`
	// Cloud names the cloud CLIs whose profile files go there: aws, hcloud,
	// wrangler.
	Cloud []string `json:"cloud,omitempty"`
}

// The cloud CLIs a plan may bring the profiles of, in the order they run
// (internal/carry's names).
const (
	CloudAWS      = "aws"
	CloudHcloud   = "hcloud"
	CloudWrangler = "wrangler"
)

// Clouds are the cloud CLIs a plan may name, in order.
var Clouds = []string{CloudAWS, CloudHcloud, CloudWrangler}

// CloudLabel is a cloud CLI's profiles as a step names them.
func CloudLabel(id string) string {
	switch id {
	case CloudAWS:
		return "AWS profiles"
	case CloudHcloud:
		return "Hetzner Cloud CLI profiles"
	case CloudWrangler:
		return "Cloudflare Wrangler sign-in"
	}
	return id
}

// Empty reports whether the plan sets nothing up: a key made the old way.
func (p Plan) Empty() bool {
	return len(p.Tools) == 0 && !p.SignIns && !p.AcceptBypass && len(p.Repos) == 0 && !p.Terminal && len(p.Cloud) == 0
}

// Clean is the plan with tools in their running order and no repeats, and
// repositories trimmed, blank lines dropped and repeats removed. It does not
// judge them: Check does.
func (p Plan) Clean() Plan {
	out := Plan{SignIns: p.SignIns, AcceptBypass: p.AcceptBypass, Terminal: p.Terminal}
	if p.Terminal {
		inc := map[string]bool{}
		for _, id := range p.IncludeLines {
			if id = strings.TrimSpace(id); id != "" && !inc[id] {
				inc[id] = true
				out.IncludeLines = append(out.IncludeLines, id)
			}
		}
	}
	cl := map[string]bool{}
	for _, c := range p.Cloud {
		cl[strings.TrimSpace(c)] = true
	}
	for _, c := range Clouds {
		if cl[c] {
			out.Cloud = append(out.Cloud, c)
			delete(cl, c)
		}
	}
	for _, c := range p.Cloud {
		if c = strings.TrimSpace(c); cl[c] {
			out.Cloud = append(out.Cloud, c)
			delete(cl, c)
		}
	}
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
	cl := map[string]bool{}
	for _, c := range Clouds {
		cl[c] = true
	}
	for _, c := range p.Cloud {
		if !cl[c] {
			return fmt.Errorf("%q is not a cloud CLI a key brings: say %s", c, strings.Join(Clouds, ", "))
		}
	}
	if len(p.IncludeLines) > 200 {
		return errors.New("too many lines to include")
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
	// KindCopy copies files there (ADR-129): What is "terminal" or a cloud
	// CLI's id.
	KindCopy = "copy"
)

// CopyTerminal is the terminal's copy step's What.
const CopyTerminal = "terminal"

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
	// Waits names what a pending step waits for (WaitsGit, WaitsGH,
	// WaitsGLab, WaitsHomebrew, WaitsCLT): it runs by itself once that is
	// there. A calm wait, never a failure.
	Waits string `json:"waits,omitempty"`
}

// What a step waits for (Step.Waits). WaitsCLT and WaitsHomebrew are the
// person's own steps on the computer being set up (Progress.Needs); the rest
// are other tools there.
const (
	WaitsGit      = "git"
	WaitsGH       = "gh"
	WaitsGLab     = "glab"
	WaitsHomebrew = "homebrew"
	WaitsCLT      = "command_line_tools"
	// WaitsSignIns: the SSH key, added to the forges signed in there, waits
	// for the GitHub and GitLab sign-ins of the plan.
	WaitsSignIns = "sign_ins"
)

// WaitsLabel is a wait as a person reads it: "Waits for <it>."
func WaitsLabel(w string) string {
	switch w {
	case WaitsGit:
		return "Git"
	case WaitsGH:
		return "the GitHub CLI"
	case WaitsGLab:
		return "the GitLab CLI"
	case WaitsHomebrew:
		return "Homebrew"
	case WaitsCLT:
		return "the Command Line Tools"
	case WaitsSignIns:
		return "the sign-ins"
	}
	return w
}

// Needs is the tool a step needs there before it can run, by its id in that
// computer's checklist ("" for none): Git's name and email and every clone
// need Git, the GitHub sign-in the GitHub CLI, a GitLab sign-in the GitLab
// CLI. Brought before them, a sign-in failed with "gh is not installed here"
// and `git config` opened Apple's installer on a new Mac (2026-12-17).
func Needs(s Step) string {
	switch s.Kind {
	case KindRepo:
		return WaitsGit
	case KindCopy:
		// Oh My Zsh and its plugins are git clones there.
		if s.What == CopyTerminal {
			return WaitsGit
		}
	case KindSignIn:
		switch s.What {
		case SignInGit:
			return WaitsGit
		case SignInGitHub:
			return WaitsGH
		case SignInGitLab:
			return WaitsGLab
		}
	}
	return ""
}

// ansi matches a terminal's escape sequences (colours, cursor moves).
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)

// Plain is a failure's words fit for a step's line: no escape sequences, no
// emoji or pictographs, one line, and a known cause said plainly — a CLI
// that is not there yet, or Apple's installer stub answering for Git —
// rather than the tool's own message (the owner's new Mac, 2026-12-17:
// "git config: xcode-select: note: No developer tools were found…").
func Plain(msg string) string {
	msg = ansi.ReplaceAllString(msg, "")
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "no developer tools were found") || strings.Contains(low, "install requested for command line developer tools"):
		return "Needs the Command Line Tools there first."
	case strings.Contains(low, "gh is not installed") || (strings.Contains(low, "executable file not found") && strings.Contains(low, "gh ")):
		return "Needs the GitHub CLI there first."
	case strings.Contains(low, "glab is not installed"):
		return "Needs the GitLab CLI there first."
	}
	var b strings.Builder
	for _, r := range msg {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteRune(' ')
		case unicode.IsControl(r), r >= 0x1F000, r >= 0x2600 && r <= 0x27BF, r == 0xFE0F, r == 0x200D:
			// Emoji, dingbats and their joiners; a stray control byte.
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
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
// which is added to the forges signed in there), then the terminal and the
// cloud CLIs' profiles (copy:terminal, copy:aws…), then the bypass warning,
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
	// ADR-129: the terminal, then each cloud CLI's profiles.
	if p.Terminal {
		out = append(out, Step{ID: KindCopy + ":" + CopyTerminal, Kind: KindCopy, What: CopyTerminal, Label: "Terminal like this one", State: Pending})
	}
	for _, c := range p.Cloud {
		out = append(out, Step{ID: KindCopy + ":" + c, Kind: KindCopy, What: c, Label: CloudLabel(c), State: Pending})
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
	Done   bool `json:"done"`
	Failed int  `json:"failed,omitempty"`
	// Waiting: every step left waits for something only the person can do
	// there (Needs); the setup reads that computer again now and then and
	// goes on by itself. The page's own checklist may run meanwhile.
	Waiting bool `json:"waiting,omitempty"`
	// Needs are the person's own steps there, in order: WaitsCLT (click
	// Install in Apple's window), WaitsHomebrew (paste brew.sh's command).
	Needs     []string `json:"needs,omitempty"`
	StartedAt int64    `json:"started_at,omitempty"`
	UpdatedAt int64    `json:"updated_at,omitempty"`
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
