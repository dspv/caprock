package readiness

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// Tools are the steps past "can run agents" that the owner walked to his
// Windows PC for on 2026-11-26 (issue #1088): Node.js and the GitHub CLI
// installed, the GitHub CLI signed in, Claude Code's one-time bypass warning
// accepted, and Claude in Chrome on by default. None of them keeps a computer
// from being ready, so they are not items: a reader from before them (an older
// laptop, this computer's own checklist, `caprock setup`) sees exactly what it
// saw. The laptop's *Set up this computer* (the computer's page) lists them,
// and runs each one there on a click (POST /v1/setup/run).

// The tools, in the order the laptop lists them.
const (
	ToolNode = "node"
	ToolGH   = "gh"
	// ToolPython is Python 3 (issue #1095, variant A of 2026-12-10): a key
	// may install it; the laptop's page lists it behind More.
	ToolPython = "python"
	// ToolGHAuth is the GitHub CLI's sign-in, by device flow: the code is
	// shown on the laptop (GET /v1/setup/runs).
	ToolGHAuth = "gh_auth"
	// ToolGitIdentity is the global Git name and email: brought from the
	// laptop (POST /v1/setup/carry), never typed.
	ToolGitIdentity = "git_identity"
	// ToolGLab and ToolGLabAuth are the GitLab CLI and its sign-in.
	ToolGLab     = "glab"
	ToolGLabAuth = "glab_auth"
	// ToolSSHKey is an Ed25519 key for git, made there and added to the
	// forges signed in there (POST /v1/setup/carry, ssh_key).
	ToolSSHKey = "ssh_key"
	// ToolBypass is Claude Code's one-time bypass warning, accepted with
	// POST /v1/claude/bypass-consent (ADR-041).
	ToolBypass = "bypass"
	// ToolChrome is Claude in Chrome's "Enabled by default" (`/chrome` in
	// Claude Code): claudeInChromeDefaultEnabled in its global config.
	ToolChrome = "chrome_default"
)

// Tool is one of them, as GET /v1/setup sends it under `tools`.
type Tool struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	// Command is what POST /v1/setup/run types and runs in a shell tab
	// there; "" when there is no one command (no Homebrew, Linux), or the
	// step is not a command (the bypass warning, Chrome's setting).
	Command string `json:"command,omitempty"`
	// Needs is what the row waits for while it is missing (NeedsHomebrew,
	// NeedsGit, or another tool's id: gh, glab): a calm wait, not a failure.
	Needs string `json:"needs,omitempty"`
}

// ToolFacts are what the daemon found for the tools.
type ToolFacts struct {
	// Git: Git is installed (Build copies Inputs.Git.Found): the Git name
	// and email are set with it, so that row waits for it.
	Git  bool
	Node bool
	GH   bool
	// GHSignedIn: the GitHub CLI holds a sign-in for github.com (GHHosts).
	GHSignedIn bool
	// Brew: Homebrew is installed (macOS), so `brew install` is the command.
	Brew bool
	// Claude: Claude Code is installed here; the bypass and Chrome rows are
	// about it, and absent without it.
	Claude bool
	// Bypass: its bypass warning is accepted (hooks.BypassAccepted).
	Bypass bool
	// Chrome: claudeInChromeDefaultEnabled is true (hooks.ChromeDefault).
	Chrome bool
	// GitName and GitEmail are the global Git identity (GitIdentity).
	GitName, GitEmail string
	// GLab: the GitLab CLI is installed; GLabHosts the hosts it is signed
	// in to (GLabHosts).
	GLab      bool
	GLabHosts []ForgeHost
	// SSHKey: ~/.ssh/id_ed25519.pub exists (SSHKeyPath).
	SSHKey bool
	// Python: Python 3 is installed (not the Microsoft Store's stub).
	Python bool
	// Caprock is this computer's own caprock binary, in full: on Windows
	// Node.js and the GitHub CLI install through `caprock setup install`,
	// for the user only (internal/userinstall). "" names it bare.
	Caprock string
}

// The winget packages: the ids in the winget-pkgs repository
// (manifests/o/OpenJS/NodeJS/LTS, manifests/g/GitHub/cli, read 2026-11-26;
// manifests/p/Python/Python/3/14, read 2026-12-10). The two --accept flags
// answer winget's first-run agreement prompt, which would otherwise wait for
// a Y nobody at that computer types.
//
// Installed for the user only, with no administrator prompt (issue #1095,
// variant A, 2026-12-10): Python with `--scope user`, which its manifest
// offers (python.org's installer with InstallAllUsers=0, into
// %LOCALAPPDATA%\Programs\Python, its folder added to the user PATH). Node.js
// and the GitHub CLI have only machine-wide MSIs in winget, which ask for an
// administrator on that PC's own screen, so on Windows they install from
// their vendors' own portable archives through `caprock setup install`
// (internal/userinstall). The GitLab CLI keeps winget's package.
const (
	wingetPython = "winget install --id Python.Python.3.14 -e --source winget --scope user --accept-package-agreements --accept-source-agreements"
	// manifests/g/GLab/GLab, read 2026-11-29.
	wingetGLab = "winget install --id GLab.GLab -e --source winget --accept-package-agreements --accept-source-agreements"
)

// UserInstall is the command that installs tool id for the user only through
// caprock (internal/userinstall), in PowerShell, the shell tab's shell on
// Windows: the call operator and caprock's path in single quotes.
func UserInstall(caprock, id string) string {
	if caprock == "" {
		return "caprock setup install " + id
	}
	return "& '" + strings.ReplaceAll(caprock, "'", "''") + "' setup install " + id
}

// GLabLogin is the GitLab CLI's own sign-in, typed into a shell tab there:
// it asks for the host and a token or a browser sign-in in that terminal.
const GLabLogin = "glab auth login"

// GHLogin signs the GitHub CLI in by device flow: --web asks for no token,
// --hostname and --git-protocol skip the two questions they answer. gh then
// asks whether Git should use the sign-in (yes is its default) and waits for
// Enter before opening a browser; the run answers both (api, setup runs).
const GHLogin = "gh auth login --web --hostname github.com --git-protocol https"

// ToolInstall is the command that installs tool id here, "" where there is no
// single one. caprock is this computer's caprock binary (ToolFacts.Caprock).
func ToolInstall(goos, id string, brew bool, caprock string) string {
	switch goos {
	case "windows":
		switch id {
		case ToolNode, ToolGH:
			return UserInstall(caprock, id)
		case ToolPython:
			return wingetPython
		case ToolGLab:
			return wingetGLab
		}
	case "darwin":
		if !brew {
			return ""
		}
		switch id {
		case ToolNode:
			return "brew install node"
		case ToolGH:
			return "brew install gh"
		case ToolGLab:
			return "brew install glab"
		case ToolPython:
			return "brew install python"
		}
	}
	return ""
}

// BuildTools words the tools.
func BuildTools(goos string, f ToolFacts) []Tool {
	out := []Tool{
		installTool(goos, ToolNode, "Node.js", f.Node, f,
			"npm and the agents installed with it use it.",
			"sudo apt install nodejs npm (Debian, Ubuntu), sudo dnf install nodejs (Fedora), sudo pacman -S nodejs npm (Arch)"),
		installTool(goos, ToolGH, "GitHub CLI", f.GH, f,
			"Agents open pull requests and read CI with it.",
			"sudo apt install gh (Debian, Ubuntu), sudo dnf install gh (Fedora), sudo pacman -S github-cli (Arch)"),
		installTool(goos, ToolPython, "Python", f.Python, f,
			"Agents run Python scripts and tools with it.",
			"sudo apt install python3 (Debian, Ubuntu), sudo dnf install python3 (Fedora), sudo pacman -S python (Arch)"),
	}
	auth := Tool{ID: ToolGHAuth, Label: "Sign in to GitHub"}
	switch {
	case f.GHSignedIn:
		auth.State, auth.Detail = OK, "Signed in."
	case !f.GH:
		auth.State, auth.Detail, auth.Needs = Missing, "Waits for the GitHub CLI.", ToolGH
	default:
		auth.State, auth.Command = Missing, GHLogin
		auth.Detail = "By a one-time code you enter on GitHub from this computer; Git there uses the same sign-in."
	}
	out = append(out, auth)
	id := Tool{ID: ToolGitIdentity, Label: "Git name and email"}
	if f.GitName != "" && f.GitEmail != "" {
		id.State, id.Detail = OK, f.GitName+" <"+f.GitEmail+">"
	} else {
		id.State, id.Detail = Missing, "Commits there need a name and an email: brought from this computer's Git."
		if !f.Git {
			id.Needs = NeedsGit
		}
	}
	out = append(out, id)
	out = append(out, installTool(goos, ToolGLab, "GitLab CLI", f.GLab, f,
		"Agents open merge requests with it.",
		"its release archive, gitlab.com/gitlab-org/cli/-/releases (a server set up with Caprock's script has it)"))
	gl := Tool{ID: ToolGLabAuth, Label: "Sign in to GitLab"}
	switch {
	case len(f.GLabHosts) > 0:
		hosts := make([]string, 0, len(f.GLabHosts))
		for _, h := range f.GLabHosts {
			hosts = append(hosts, h.Host)
		}
		gl.State, gl.Detail = OK, "Signed in to "+strings.Join(hosts, ", ")+"."
	case !f.GLab:
		gl.State, gl.Detail, gl.Needs = Missing, "Waits for the GitLab CLI.", ToolGLab
	default:
		gl.State, gl.Command = Missing, GLabLogin
		gl.Detail = "In a terminal there: the host, then a token or a browser sign-in."
	}
	out = append(out, gl)
	key := Tool{ID: ToolSSHKey, Label: "SSH key for git"}
	if f.SSHKey {
		key.State, key.Detail = OK, "~/.ssh/id_ed25519 is there."
	} else {
		key.State, key.Detail = Missing, "An Ed25519 key made there and added to GitHub or GitLab, for git over SSH."
	}
	out = append(out, key)
	if !f.Claude {
		return out
	}
	by := Tool{ID: ToolBypass, Label: "Bypass warning"}
	if f.Bypass {
		by.State, by.Detail = OK, "Accepted."
	} else {
		by.State, by.Detail = Missing, "Claude Code asks once before its first session in Bypass; accept it here so a start from this computer is not stopped there."
	}
	ch := Tool{ID: ToolChrome, Label: "Claude in Chrome on by default"}
	if f.Chrome {
		ch.State, ch.Detail = OK, "On: sessions there connect to Chrome when they start."
	} else {
		ch.State, ch.Detail = Missing, "Claude Code's /chrome setting \"Enabled by default\": sessions there connect to Chrome when they start."
	}
	return append(out, by, ch)
}

func installTool(goos, id, label string, found bool, f ToolFacts, why, linux string) Tool {
	t := Tool{ID: id, Label: label}
	if found {
		t.State, t.Detail = OK, "Installed."
		return t
	}
	t.State, t.Command = Missing, ToolInstall(goos, id, f.Brew, f.Caprock)
	switch {
	case goos == "windows" && id == ToolGLab:
		t.Detail = why + " Install runs winget there; Windows may ask for an administrator on that PC's own screen."
	case goos == "windows" && id == ToolPython:
		t.Detail = why + " Install runs winget there, for that user only: no administrator prompt."
	case goos == "windows":
		t.Detail = why + " Install downloads it from its maker for that user only, checks it, and adds it to that user's PATH: no administrator prompt."
	case goos == "darwin" && f.Brew:
		t.Detail = why + " Install runs Homebrew there."
	case goos == "darwin":
		// A brand-new Mac has no Homebrew: the usual start, not a failure.
		// The page asks for it once, as the person's own step, and this row
		// installs by itself once it is there.
		t.Detail, t.Needs = "Waits for Homebrew, then installs by itself.", NeedsHomebrew
	case id == ToolGLab:
		t.Detail = why + " Install it there from " + linux + "."
	default:
		t.Detail = why + " Install it there with the package manager: " + linux + "."
	}
	return t
}

// ToolFinder looks for a program without running it, on the user's PATH as
// it is now and in its installers' own folders (GitFinder's way).
type ToolFinder struct {
	GOOS string
	Dirs []string
	Env  func(string) string
	// IsFile reports whether a path is a regular file, and Glob lists the
	// folders a pattern names. Swapped by tests.
	IsFile func(string) bool
	Glob   func(string) ([]string, error)
}

// Found reports whether tool id (ToolNode, ToolGH, ToolGLab, ToolPython,
// "brew") is installed.
func (f ToolFinder) Found(id string) bool {
	isFile := f.IsFile
	if isFile == nil {
		isFile = regularFile
	}
	env := f.Env
	if env == nil {
		env = os.Getenv
	}
	bin := id
	if id == ToolPython {
		bin = "python3"
	}

	names := []string{bin}
	dirs := append([]string(nil), f.Dirs...)
	switch f.GOOS {
	case "windows":
		if id == ToolPython {
			bin = "python"
		}
		names = []string{bin + ".exe", bin + ".cmd"}
		var sub []string
		switch id {
		case ToolNode:
			sub = []string{"nodejs"}
		case ToolGH:
			// The MSI's folder, and the portable archive's (userinstall).
			sub = []string{"GitHub CLI", filepath.Join("GitHub CLI", "bin")}
		case ToolGLab:
			sub = []string{"glab"}
		}
		for _, base := range []string{env("ProgramFiles"), env("ProgramW6432"), env("ProgramFiles(x86)")} {
			for _, s := range sub {
				if base != "" {
					dirs = append(dirs, filepath.Join(base, s))
				}
			}
		}
		if la := env("LOCALAPPDATA"); la != "" {
			for _, s := range sub {
				dirs = append(dirs, filepath.Join(la, "Programs", s))
			}
			if id == ToolPython {
				// python.org's installer for one user: Python313, Python314, ...
				glob := f.Glob
				if glob == nil {
					glob = filepath.Glob
				}
				if m, _ := glob(filepath.Join(la, "Programs", "Python", "Python3*")); len(m) > 0 {
					dirs = append(dirs, m...)
				}
			}
		}
	case "darwin":
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
	default:
		dirs = append(dirs, "/usr/bin", "/usr/local/bin", "/bin")
	}
	for _, d := range dirs {
		if d == "" || (id == ToolPython && pythonStub(f.GOOS, d)) {
			continue
		}
		for _, n := range names {
			if isFile(filepath.Join(d, n)) {
				return true
			}
		}
	}
	if id == ToolPython && f.GOOS == "darwin" {
		// /usr/bin/python3 is Apple's stub until the Command Line Tools are
		// there, as Git's is (macShim); theirs is the real one.
		for _, p := range []string{"/Library/Developer/CommandLineTools/usr/bin/python3", "/Applications/Xcode.app/Contents/Developer/usr/bin/python3"} {
			if isFile(p) {
				return true
			}
		}
	}
	return false
}

// pythonStub reports whether dir holds only a stand-in for Python: on
// Windows the Microsoft Store's app execution alias in
// %LOCALAPPDATA%\Microsoft\WindowsApps, which opens the Store when run; on a
// Mac /usr/bin, whose python3 offers the Command Line Tools until they are
// there.
func pythonStub(goos, dir string) bool {
	d := strings.ToLower(strings.TrimRight(strings.ReplaceAll(dir, "\\", "/"), "/"))
	switch goos {
	case "windows":
		return strings.HasSuffix(d, "/microsoft/windowsapps")
	case "darwin":
		return d == "/usr/bin"
	}
	return false
}

// GHHosts is the GitHub CLI's hosts.yml, where it records a signed-in host:
// $GH_CONFIG_DIR, else $XDG_CONFIG_HOME/gh, else %AppData%\GitHub CLI on
// Windows, else ~/.config/gh (`gh help environment`, GH_CONFIG_DIR).
func GHHosts(goos, home string, getenv func(string) string) string {
	if d := getenv("GH_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "hosts.yml")
	}
	if d := getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "gh", "hosts.yml")
	}
	if goos == "windows" {
		if d := getenv("AppData"); d != "" {
			return filepath.Join(d, "GitHub CLI", "hosts.yml")
		}
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "gh", "hosts.yml")
}

// GHSignedIn reports whether the GitHub CLI holds a sign-in for github.com:
// a token in the environment it reads (GH_TOKEN, GITHUB_TOKEN), or a
// `github.com:` host in hosts.yml. Presence only, as ADR-099 reads every
// sign-in: the line naming the host is all that is looked at, never a token
// (gh keeps one in the system keyring, or in that file under the host).
func GHSignedIn(hostsPath string, getenv func(string) string) bool {
	if getenv("GH_TOKEN") != "" || getenv("GITHUB_TOKEN") != "" {
		return true
	}
	if hostsPath == "" {
		return false
	}
	f, err := os.Open(hostsPath)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.TrimRight(sc.Text(), " \t\r") == "github.com:" {
			return true
		}
	}
	return false
}
