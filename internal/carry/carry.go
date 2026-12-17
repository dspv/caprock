// Package carry brings what the computer the user works on already has for
// git — its Git name and email, its GitHub CLI's and GitLab CLI's sign-ins —
// to a computer linked to it, and makes an SSH key there for git (ADR-113,
// .ai/26-server.md § Bringing sign-ins).
//
// Two halves, one per side of the link:
//
//   - On the laptop, Offer says what there is to bring, read from files, no
//     token's content (readiness.GitIdentity, GHSignedIn, GLabHosts); Read
//     reads one item's values for one send, running `gh auth token` or
//     `glab config get token` only then.
//   - On the linked computer, Apply sets an item that arrived — `git
//     config --global`, `gh auth login --with-token` and `gh auth setup-git`,
//     `glab auth login --stdin` — the token on the program's standard input,
//     never in its arguments, a file or a terminal; Remove signs one out
//     there again.
//
// A token is held in memory for the one request it travels in, inside the
// end-to-end encrypted channel to the user's own computer (ADR-058, ADR-067).
// It is in no answer, log line, event, file or terminal on either side:
// errors are redacted before they leave this package.
//
// ADR-129 adds items that copy files the same way, each on the user's tick:
// the terminal (terminal.go: Oh My Zsh and its plugins and themes, the shell
// dotfiles without the lines that look like secrets, Nerd Fonts, iTerm2 and
// its settings) and each cloud CLI's profiles (cloud.go: AWS, Hetzner
// Cloud, Cloudflare Wrangler). What they write there is listed, paths only,
// in carried-here.json, so Remove puts each file back as it was.
package carry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dspv/caprock/internal/readiness"
	"github.com/dspv/caprock/internal/redact"
)

// What names one item.
const (
	WhatGit    = "git"
	WhatGitHub = "github"
	WhatGitLab = "gitlab"
	// WhatSSHKey makes an Ed25519 key there and adds it to the forges
	// signed in there; nothing of the laptop's travels with it.
	WhatSSHKey = "ssh_key"
)

// GitHubHost is the only GitHub host carried: the checklist's GitHub row is
// github.com's.
const GitHubHost = "github.com"

// Runner runs a program with stdin as its standard input and answers its
// standard output; a failure carries what it printed on standard error.
// The daemon's runs the login shell's PATH; tests swap it, so no test runs a
// real gh, glab, git or ssh-keygen.
type Runner func(ctx context.Context, stdin, name string, args ...string) (string, error)

// Env is one side's view: where its files are, and how it runs programs.
type Env struct {
	GOOS   string
	Home   string
	Getenv func(string) string
	Run    Runner
	// Hostname names this computer in an SSH key's comment and title.
	Hostname string
	// Manifest is carried-here.json: the files a copy wrote here (ADR-129).
	Manifest string
	// HTTP downloads iTerm2 and fonts; nil is a client with a 15-minute
	// bound. Sources are the makers' addresses; empty fields are
	// DefaultSources'.
	HTTP    *http.Client
	Sources Sources
	// AppsDirs are where iTerm2 is looked for and installed; nil is
	// /Applications, then ~/Applications.
	AppsDirs []string
}

func (e Env) getenv(k string) string {
	if e.Getenv == nil {
		return ""
	}
	return e.Getenv(k)
}

// Identity is a Git name and email. Not a secret: the screen shows it before
// and after it is set.
type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Offer is what this computer can bring to another one. Never a token.
type Offer struct {
	Git    *Identity             `json:"git,omitempty"`
	GitHub *readiness.ForgeHost  `json:"github,omitempty"`
	GitLab []readiness.ForgeHost `json:"gitlab"`
	// Terminal, Cloud and SignInThere are ADR-129's: names and masked
	// lines, never a file's contents.
	Terminal    *TerminalOffer `json:"terminal,omitempty"`
	Cloud       []CloudOffer   `json:"cloud"`
	SignInThere []SignInThere  `json:"sign_in_there"`
}

// Offer reads what there is to bring, from files only.
func (e Env) Offer() Offer {
	o := Offer{GitLab: []readiness.ForgeHost{}, Terminal: e.terminalOffer(), Cloud: e.cloudOffers(), SignInThere: e.signInThere()}
	if n, m := readiness.GitIdentity(e.Home, e.getenv); n != "" && m != "" {
		o.Git = &Identity{Name: n, Email: m}
	}
	hosts := readiness.GHHosts(e.GOOS, e.Home, e.getenv)
	if readiness.GHSignedIn(hosts, e.getenv) {
		o.GitHub = &readiness.ForgeHost{Host: GitHubHost, User: readiness.GHUser(hosts)}
	}
	if gl := readiness.GLabHosts(readiness.GLabConfigs(e.GOOS, e.Home, e.getenv), e.getenv); gl != nil {
		o.GitLab = gl
	}
	return o
}

// Payload is one item in flight: what, and its values. Only ever inside the
// channel; Token is never logged, answered or written.
type Payload struct {
	What  string `json:"what"`
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	Host  string `json:"host,omitempty"`
	User  string `json:"user,omitempty"`
	Token string `json:"token,omitempty"`
	// Terminal and Cloud are ADR-129's files.
	Terminal *Terminal `json:"terminal,omitempty"`
	Cloud    *Cloud    `json:"cloud,omitempty"`
}

// Copies reports an item that copies files there (ADR-129), as opposed to
// a sign-in handed to a CLI.
func Copies(what string) bool { return what == WhatTerminal || IsCloud(what) }

// ErrNothing is an item this computer does not have to bring.
var ErrNothing = errors.New("this computer has nothing to bring for that")

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?(:[0-9]{1,5})?$`)

// Read reads one item's values on this computer, for one send: the Git
// identity from its files, a GitHub or GitLab token from that CLI. host
// picks a GitLab host, and must be one Offer lists. include names the
// dotfile lines that look like secrets the user chose to bring anyway (the
// terminal only); every other one is left out.
func (e Env) Read(ctx context.Context, what, host string, include ...string) (Payload, error) {
	if Copies(what) {
		return e.readBundle(ctx, what, include)
	}
	o := e.Offer()
	switch what {
	case WhatGit:
		if o.Git == nil {
			return Payload{}, ErrNothing
		}
		return Payload{What: WhatGit, Name: o.Git.Name, Email: o.Git.Email}, nil
	case WhatGitHub:
		if o.GitHub == nil {
			return Payload{}, ErrNothing
		}
		tok := strings.TrimSpace(e.getenv("GH_TOKEN"))
		if tok == "" {
			out, err := e.Run(ctx, "", "gh", "auth", "token", "--hostname", GitHubHost)
			if err != nil {
				return Payload{}, clean("gh auth token", err)
			}
			tok = strings.TrimSpace(out)
		}
		if !tokenShape(tok) {
			return Payload{}, errors.New("the GitHub CLI here gave no token")
		}
		return Payload{What: WhatGitHub, Host: GitHubHost, User: o.GitHub.User, Token: tok}, nil
	case WhatGitLab:
		var h *readiness.ForgeHost
		for i := range o.GitLab {
			if o.GitLab[i].Host == host || (host == "" && i == 0) {
				h = &o.GitLab[i]
				break
			}
		}
		if h == nil {
			return Payload{}, ErrNothing
		}
		tok := ""
		if t := strings.TrimSpace(e.getenv("GITLAB_TOKEN")); t != "" && glabEnvHost(e.getenv) == h.Host {
			tok = t
		} else {
			out, err := e.Run(ctx, "", "glab", "config", "get", "token", "--host", h.Host)
			if err != nil {
				return Payload{}, clean("glab config get token", err)
			}
			tok = strings.TrimSpace(out)
		}
		if !tokenShape(tok) {
			return Payload{}, fmt.Errorf("the GitLab CLI here gave no token for %s (a token kept in the system keyring is not read)", h.Host)
		}
		return Payload{What: WhatGitLab, Host: h.Host, User: h.User, Token: tok}, nil
	case WhatSSHKey:
		return Payload{What: WhatSSHKey}, nil
	}
	return Payload{}, fmt.Errorf("nothing called %q is brought", what)
}

func glabEnvHost(getenv func(string) string) string {
	h := strings.TrimSpace(getenv("GITLAB_HOST"))
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	h, _, _ = strings.Cut(h, "/")
	if h == "" {
		return "gitlab.com"
	}
	return h
}

// tokenShape: one line of printable characters, of a length a token has.
func tokenShape(t string) bool {
	if len(t) < 8 || len(t) > 1024 {
		return false
	}
	for _, r := range t {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

// Result is what Apply did there, in words the laptop shows. Never a token.
type Result struct {
	What string `json:"what"`
	// Detail is one line: "Ada <ada@example.com>", "signed in as octo".
	Detail string `json:"detail"`
	// Added and Refused are the forges an SSH key was added to, and those
	// that refused it (a token without the scope), each with why.
	Added   []string `json:"added,omitempty"`
	Refused []string `json:"refused,omitempty"`
}

// Apply sets one item that arrived, on this computer.
func (e Env) Apply(ctx context.Context, p Payload) (Result, error) {
	switch p.What {
	case WhatGit:
		name, email := strings.TrimSpace(p.Name), strings.TrimSpace(p.Email)
		if !oneLine(name, 200) || !oneLine(email, 254) || !strings.Contains(email, "@") {
			return Result{}, errors.New("not a Git name and email")
		}
		if _, err := e.Run(ctx, "", "git", "config", "--global", "user.name", name); err != nil {
			return Result{}, clean("git config", err)
		}
		if _, err := e.Run(ctx, "", "git", "config", "--global", "user.email", email); err != nil {
			return Result{}, clean("git config", err)
		}
		return Result{What: WhatGit, Detail: name + " <" + email + ">"}, nil
	case WhatGitHub:
		if !tokenShape(p.Token) {
			return Result{}, errors.New("no GitHub token arrived")
		}
		if _, err := e.Run(ctx, p.Token+"\n", "gh", "auth", "login", "--hostname", GitHubHost, "--git-protocol", "https", "--with-token"); err != nil {
			return Result{}, clean("gh auth login", err)
		}
		if _, err := e.Run(ctx, "", "gh", "auth", "setup-git", "--hostname", GitHubHost); err != nil {
			return Result{}, clean("gh auth setup-git", err)
		}
		return Result{What: WhatGitHub, Detail: signedAs(GitHubHost, p.User)}, nil
	case WhatGitLab:
		if !hostRe.MatchString(p.Host) {
			return Result{}, errors.New("not a GitLab host")
		}
		if !tokenShape(p.Token) {
			return Result{}, errors.New("no GitLab token arrived")
		}
		if _, err := e.Run(ctx, p.Token+"\n", "glab", "auth", "login", "--hostname", p.Host, "--stdin"); err != nil {
			return Result{}, clean("glab auth login", err)
		}
		return Result{What: WhatGitLab, Detail: signedAs(p.Host, p.User)}, nil
	case WhatSSHKey:
		return e.sshKey(ctx)
	case WhatTerminal:
		return e.applyTerminal(ctx, p.Terminal)
	case WhatAWS, WhatHcloud, WhatWrangler:
		return e.applyCloud(p.What, p.Cloud)
	}
	return Result{}, fmt.Errorf("nothing called %q is set here", p.What)
}

func signedAs(host, user string) string {
	if user == "" {
		return "signed in to " + host
	}
	return "signed in to " + host + " as " + user
}

func oneLine(s string, max int) bool {
	return s != "" && len(s) <= max && !strings.ContainsAny(s, "\r\n\x00")
}

// Remove signs one forge's CLI out here again: the laptop's *Remove from
// <name>*. host picks a GitLab host.
func (e Env) Remove(ctx context.Context, what, host string) error {
	switch what {
	case WhatGitHub:
		if _, err := e.Run(ctx, "", "gh", "auth", "logout", "--hostname", GitHubHost); err != nil {
			return clean("gh auth logout", err)
		}
		return nil
	case WhatGitLab:
		if !hostRe.MatchString(host) {
			return errors.New("not a GitLab host")
		}
		if _, err := e.Run(ctx, "", "glab", "auth", "logout", "--hostname", host); err != nil {
			return clean("glab auth logout", err)
		}
		return nil
	case WhatTerminal, WhatAWS, WhatHcloud, WhatWrangler:
		// The files a copy wrote, put back as they were before it.
		return e.removeCopied(what)
	}
	return fmt.Errorf("%q is not signed out from here", what)
}

// sshKey makes ~/.ssh/id_ed25519 when there is none, with no passphrase (an
// agent runs git unattended there), and adds its public half to each forge
// signed in here. A forge that refuses (a token without the key scope) is
// named, not an error: the key is still made.
func (e Env) sshKey(ctx context.Context) (Result, error) {
	key := readiness.SSHKeyPath(e.Home)
	if key == "" {
		return Result{}, errors.New("no home folder for an SSH key")
	}
	if _, err := os.Stat(key + ".pub"); err != nil {
		if _, err := os.Stat(key); err == nil {
			return Result{}, errors.New("~/.ssh/id_ed25519 is there without its .pub: left as it is")
		}
		if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
			return Result{}, err
		}
		if _, err := e.Run(ctx, "", "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "caprock@"+e.host(), "-f", key); err != nil {
			return Result{}, clean("ssh-keygen", err)
		}
	}
	r := Result{What: WhatSSHKey, Detail: "~/.ssh/id_ed25519"}
	title := "Caprock " + e.host()
	if readiness.GHSignedIn(readiness.GHHosts(e.GOOS, e.Home, e.getenv), e.getenv) {
		if _, err := e.Run(ctx, "", "gh", "ssh-key", "add", key+".pub", "--title", title); err != nil {
			r.Refused = append(r.Refused, "GitHub: "+clean("gh ssh-key add", err).Error())
		} else {
			r.Added = append(r.Added, "GitHub")
		}
	}
	gl := readiness.GLabHosts(readiness.GLabConfigs(e.GOOS, e.Home, e.getenv), e.getenv)
	pub := ""
	if len(gl) > 0 {
		b, err := os.ReadFile(key + ".pub")
		if err != nil {
			return Result{}, err
		}
		pub = strings.TrimSpace(string(b))
	}
	for _, h := range gl {
		// glab api, not glab ssh-key add: it takes the host as a flag
		// (POST /user/keys, GitLab's REST API).
		if _, err := e.Run(ctx, "", "glab", "api", "--hostname", h.Host, "--method", "POST", "user/keys", "-f", "title="+title, "-f", "key="+pub); err != nil {
			r.Refused = append(r.Refused, h.Host+": "+clean("glab ssh-key add", err).Error())
		} else {
			r.Added = append(r.Added, h.Host)
		}
	}
	switch {
	case len(r.Added) > 0:
		r.Detail = "~/.ssh/id_ed25519, added to " + strings.Join(r.Added, " and ")
	case len(r.Refused) > 0:
		r.Detail = "~/.ssh/id_ed25519, made; not added: " + strings.Join(r.Refused, "; ")
	}
	return r, nil
}

func (e Env) host() string {
	h := strings.TrimSpace(e.Hostname)
	if h == "" {
		return "server"
	}
	var b strings.Builder
	for _, r := range h {
		if r == '-' || r == '.' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "server"
	}
	return b.String()
}

// clean is a program's failure as one redacted line: what it printed, with
// anything token-shaped replaced, at most 300 characters.
func clean(what string, err error) error {
	msg := strings.TrimSpace(redact.String(err.Error()))
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = strings.TrimSpace(msg[:i])
	}
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	return fmt.Errorf("%s: %s", what, msg)
}
