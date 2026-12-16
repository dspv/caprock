package readiness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tool(t *testing.T, ts []Tool, id string) Tool {
	t.Helper()
	for _, x := range ts {
		if x.ID == id {
			return x
		}
	}
	t.Fatalf("no %s tool in %+v", id, ts)
	return Tool{}
}

// A fresh Windows PC (the owner's, 2026-11-26): every tool installs for that
// user only (#1095, 2026-12-10) — Node.js and the GitHub CLI through
// caprock's own per-user install, Python with winget's user scope, the
// GitLab CLI with winget, each answering its agreement prompt; the sign-in
// waits for the CLI; Claude Code's two rows are there because it is
// installed.
func TestToolsOnAFreshWindowsPC(t *testing.T) {
	ts := BuildTools("windows", ToolFacts{Claude: true, Caprock: `C:\Users\Ada O'Neil\AppData\Local\Caprock\caprock.exe`})
	ids := []string{}
	for _, x := range ts {
		ids = append(ids, x.ID)
		if x.State != Missing || x.Detail == "" {
			t.Errorf("%s: %s %q", x.ID, x.State, x.Detail)
		}
	}
	if got := strings.Join(ids, ","); got != "node,gh,python,gh_auth,git_identity,glab,glab_auth,ssh_key,bypass,chrome_default" {
		t.Fatalf("order %s", got)
	}
	for _, id := range []string{ToolPython, ToolGLab} {
		c := tool(t, ts, id).Command
		if !strings.HasPrefix(c, "winget install --id ") || !strings.Contains(c, "--accept-source-agreements") || !strings.Contains(c, "--accept-package-agreements") {
			t.Errorf("%s: %q", id, c)
		}
	}
	if c := tool(t, ts, ToolPython).Command; !strings.Contains(c, "Python.Python.3.14") || !strings.Contains(c, "--scope user") {
		t.Errorf("python is not for the user only: %q", c)
	}
	// PowerShell's call operator, the path quoted with its ' doubled.
	for _, id := range []string{ToolNode, ToolGH} {
		x := tool(t, ts, id)
		if want := `& 'C:\Users\Ada O''Neil\AppData\Local\Caprock\caprock.exe' setup install ` + id; x.Command != want {
			t.Errorf("%s: %q, want %q", id, x.Command, want)
		}
		if !strings.Contains(x.Detail, "no administrator prompt") || strings.Contains(x.Detail, "may ask for an administrator") {
			t.Errorf("%s detail: %q", id, x.Detail)
		}
	}
	if c := UserInstall("", ToolNode); c != "caprock setup install node" {
		t.Errorf("bare: %q", c)
	}
	if c := tool(t, ts, ToolGHAuth).Command; c != "" {
		t.Errorf("sign-in offered before the CLI is there: %q", c)
	}
	for _, id := range []string{ToolBypass, ToolChrome} {
		if c := tool(t, ts, id).Command; c != "" {
			t.Errorf("%s is not a command, got %q", id, c)
		}
	}
}

func TestToolsDone(t *testing.T) {
	ts := BuildTools("darwin", ToolFacts{Node: true, GH: true, Python: true, GHSignedIn: true, Claude: true, Bypass: true, Chrome: true,
		GitName: "Ada", GitEmail: "ada@example.com", GLab: true, GLabHosts: []ForgeHost{{Host: "gitlab.com"}}, SSHKey: true})
	for _, x := range ts {
		if x.State != OK || x.Command != "" {
			t.Errorf("%s: %s %q", x.ID, x.State, x.Command)
		}
	}
}

// The sign-in is the device flow once the CLI is there; without Claude Code
// its two rows are left out.
func TestGHSignInAndNoClaude(t *testing.T) {
	ts := BuildTools("linux", ToolFacts{GH: true, Node: true})
	if len(ts) != 8 {
		t.Fatalf("%d tools: %+v", len(ts), ts)
	}
	if c := tool(t, ts, ToolGHAuth).Command; c != GHLogin || !strings.Contains(c, "--web") {
		t.Errorf("sign-in %q", c)
	}
}

// macOS installs with Homebrew when it is there, and says to get it first
// when not; Linux names the package managers and offers no button.
func TestInstallCommandsByOS(t *testing.T) {
	if c := tool(t, BuildTools("darwin", ToolFacts{Brew: true}), ToolNode).Command; c != "brew install node" {
		t.Errorf("mac node %q", c)
	}
	if c := tool(t, BuildTools("darwin", ToolFacts{Brew: true}), ToolGH).Command; c != "brew install gh" {
		t.Errorf("mac gh %q", c)
	}
	noBrew := tool(t, BuildTools("darwin", ToolFacts{}), ToolNode)
	// A new Mac without Homebrew: a calm wait, never "install it first".
	if noBrew.Command != "" || noBrew.Needs != NeedsHomebrew || !strings.HasPrefix(noBrew.Detail, "Waits for Homebrew") {
		t.Errorf("mac without brew %+v", noBrew)
	}
	fresh := BuildTools("darwin", ToolFacts{})
	if a := tool(t, fresh, ToolGHAuth); a.Needs != ToolGH || a.Command != "" {
		t.Errorf("gh sign-in without the CLI %+v", a)
	}
	if a := tool(t, fresh, ToolGLabAuth); a.Needs != ToolGLab {
		t.Errorf("glab sign-in without the CLI %+v", a)
	}
	if id := tool(t, fresh, ToolGitIdentity); id.Needs != NeedsGit {
		t.Errorf("git identity without Git %+v", id)
	}
	if id := tool(t, BuildTools("darwin", ToolFacts{Git: true}), ToolGitIdentity); id.Needs != "" {
		t.Errorf("git identity with Git %+v", id)
	}
	if c := tool(t, BuildTools("darwin", ToolFacts{Brew: true}), ToolPython).Command; c != "brew install python" {
		t.Errorf("mac python %q", c)
	}
	if py := tool(t, BuildTools("linux", ToolFacts{}), ToolPython); py.Command != "" || !strings.Contains(py.Detail, "apt install python3") {
		t.Errorf("linux python %+v", py)
	}
	lin := tool(t, BuildTools("linux", ToolFacts{}), ToolGH)
	if lin.Command != "" || !strings.Contains(lin.Detail, "apt install gh") {
		t.Errorf("linux %+v", lin)
	}
}

// Tools never hold a computer back from ready, and a report without them
// (Inputs.Tools nil) has none.
func TestToolsAreNotItems(t *testing.T) {
	in := Inputs{GOOS: "windows", Git: Git{Found: true, Fresh: true},
		Agents: []Agent{{ID: "claude", Label: "Claude Code", On: true, Installed: true, SignIn: OK}},
		Link:   Link{Supported: true, On: true, Allowed: []string{"MacBook"}}}
	if r := Build(in); r.Tools != nil || !r.Ready() {
		t.Fatalf("without facts: %+v", r)
	}
	in.Tools = &ToolFacts{Claude: true}
	r := Build(in)
	if !r.Ready() || len(r.Tools) != 10 {
		t.Fatalf("with facts: ready %v, %d tools", r.Ready(), len(r.Tools))
	}
	for _, it := range r.Items {
		if strings.HasPrefix(it.Key, "node") || it.Key == ToolGH {
			t.Errorf("a tool became an item: %s", it.Key)
		}
	}
}

func TestToolFinder(t *testing.T) {
	files := map[string]bool{}
	is := func(p string) bool { return files[filepath.ToSlash(p)] }
	env := func(k string) string {
		switch k {
		case "ProgramFiles":
			return "C:/Program Files"
		case "LOCALAPPDATA":
			return "C:/Users/me/AppData/Local"
		}
		return ""
	}
	win := ToolFinder{GOOS: "windows", Env: env, IsFile: is}
	if win.Found(ToolNode) || win.Found(ToolGH) {
		t.Fatal("found on an empty disk")
	}
	// Off the PATH, in the installers' own folders.
	files["C:/Program Files/nodejs/node.exe"] = true
	files["C:/Program Files/GitHub CLI/gh.exe"] = true
	if !win.Found(ToolNode) || !win.Found(ToolGH) {
		t.Fatal("installer folders not looked in")
	}
	// The per-user installs (#1095): the GitHub CLI's portable archive keeps
	// gh.exe in bin; Python from winget's user scope in Programs\Python.
	delete(files, "C:/Program Files/GitHub CLI/gh.exe")
	files["C:/Users/me/AppData/Local/Programs/GitHub CLI/bin/gh.exe"] = true
	if !win.Found(ToolGH) {
		t.Fatal("the portable GitHub CLI was not found")
	}
	// The Microsoft Store's python.exe, on every user's PATH, opens the Store:
	// it is not Python.
	store := ToolFinder{GOOS: "windows", Env: env, IsFile: is, Dirs: []string{`C:\Users\me\AppData\Local\Microsoft\WindowsApps`},
		Glob: func(p string) ([]string, error) {
			if filepath.ToSlash(p) == "C:/Users/me/AppData/Local/Programs/Python/Python3*" {
				return []string{"C:/Users/me/AppData/Local/Programs/Python/Python314"}, nil
			}
			return nil, nil
		}}
	files["C:/Users/me/AppData/Local/Microsoft/WindowsApps/python.exe"] = true
	if store.Found(ToolPython) {
		t.Fatal("the Store's python.exe counted as Python")
	}
	files["C:/Users/me/AppData/Local/Programs/Python/Python314/python.exe"] = true
	if !store.Found(ToolPython) {
		t.Fatal("Python for this user was not found")
	}
	mac := ToolFinder{GOOS: "darwin", IsFile: is}
	files["/usr/bin/python3"] = true
	if mac.Found(ToolPython) {
		t.Fatal("Apple's python3 stub counted as Python")
	}
	files["/opt/homebrew/bin/python3"] = true
	if !mac.Found(ToolPython) {
		t.Fatal("Homebrew's python3 was not found")
	}
	files["/opt/homebrew/bin/brew"] = true
	if !mac.Found("brew") || mac.Found(ToolGH) {
		t.Fatal("mac")
	}
	lin := ToolFinder{GOOS: "linux", Dirs: []string{"/home/me/bin"}, IsFile: is}
	files["/home/me/bin/gh"] = true
	if !lin.Found(ToolGH) {
		t.Fatal("PATH dir not looked in")
	}
}

func TestGHHostsAndSignIn(t *testing.T) {
	none := func(string) string { return "" }
	if p := GHHosts("windows", `C:\Users\me`, func(k string) string {
		if k == "AppData" {
			return `C:\Users\me\AppData\Roaming`
		}
		return ""
	}); p != filepath.Join(`C:\Users\me\AppData\Roaming`, "GitHub CLI", "hosts.yml") {
		t.Errorf("windows %q", p)
	}
	if p := GHHosts("linux", "/home/me", none); p != filepath.Join("/home/me", ".config", "gh", "hosts.yml") {
		t.Errorf("linux %q", p)
	}
	if p := GHHosts("darwin", "/Users/me", func(k string) string {
		if k == "GH_CONFIG_DIR" {
			return "/x"
		}
		return ""
	}); p != filepath.Join("/x", "hosts.yml") {
		t.Errorf("GH_CONFIG_DIR %q", p)
	}

	dir := t.TempDir()
	hosts := filepath.Join(dir, "hosts.yml")
	if GHSignedIn(hosts, none) {
		t.Fatal("signed in without a file")
	}
	if !GHSignedIn(hosts, func(k string) string {
		if k == "GH_TOKEN" {
			return "x"
		}
		return ""
	}) {
		t.Fatal("GH_TOKEN not counted")
	}
	if err := os.WriteFile(hosts, []byte("ghe.example.com:\n    user: me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if GHSignedIn(hosts, none) {
		t.Fatal("another host counted as github.com")
	}
	if err := os.WriteFile(hosts, []byte("github.com:\r\n    git_protocol: https\r\n    user: me\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !GHSignedIn(hosts, none) {
		t.Fatal("github.com host not read")
	}
}

// The git rows: the identity names who commits, GitLab's sign-in is glab's
// own once it is installed, and the SSH key row is done once the key is.
func TestGitAndGitLabRows(t *testing.T) {
	ts := BuildTools("linux", ToolFacts{GLab: true, GitName: "Ada"})
	if x := tool(t, ts, ToolGitIdentity); x.State != Missing || x.Command != "" {
		t.Errorf("identity with no email %+v", x)
	}
	if x := tool(t, ts, ToolGLabAuth); x.Command != GLabLogin {
		t.Errorf("glab sign-in %+v", x)
	}
	if c := tool(t, BuildTools("darwin", ToolFacts{Brew: true}), ToolGLab).Command; c != "brew install glab" {
		t.Errorf("mac glab %q", c)
	}
	ts = BuildTools("linux", ToolFacts{GLab: true, GitName: "Ada", GitEmail: "a@x.io", SSHKey: true,
		GLabHosts: []ForgeHost{{Host: "gitlab.com"}, {Host: "git.example.org"}}})
	if x := tool(t, ts, ToolGitIdentity); x.State != OK || x.Detail != "Ada <a@x.io>" {
		t.Errorf("identity %+v", x)
	}
	if x := tool(t, ts, ToolGLabAuth); x.State != OK || !strings.Contains(x.Detail, "git.example.org") {
		t.Errorf("glab signed in %+v", x)
	}
	if x := tool(t, ts, ToolSSHKey); x.State != OK {
		t.Errorf("ssh key %+v", x)
	}
}
