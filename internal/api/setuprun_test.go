package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/readiness"
)

// runShells is a shell controller whose one shell's program and screen the
// test sets, recording what is run and typed. Nothing is started.
type runShells struct {
	started []string
	ran     []string
	keys    []string
	program string
	screen  []string
	gone    bool
}

func (f *runShells) StartShell(_ context.Context, cwd string, _, _ int) (ShellInfo, error) {
	f.started = append(f.started, cwd)
	return ShellInfo{ID: "sh-1", Cwd: cwd, Kind: "shell"}, nil
}
func (f *runShells) Shells() []ShellInfo {
	if f.gone || len(f.started) == 0 {
		return nil
	}
	return []ShellInfo{{ID: "sh-1", Program: f.program}}
}
func (f *runShells) RunAtPrompt(_, text string)                    { f.ran = append(f.ran, text) }
func (f *runShells) ShellScreen(string) ([]string, bool)           { return f.screen, true }
func (f *runShells) ShellKeys(_, text string) error                { f.keys = append(f.keys, text); return nil }
func (f *runShells) TypeAtPrompt(_, text string)                   {}
func (f *runShells) IsShell(id string) bool                        { return id == "sh-1" }
func (f *fakeSetupChrome) EnableChromeDefault() error              { f.chrome = true; return nil }
func (f *fakeSetupChrome) SetAgentSwitch(id string, on bool) error { return nil }

type fakeSetupChrome struct {
	fakeSetup
	chrome bool
}

func winFacts() readiness.Inputs {
	return readiness.Inputs{GOOS: "windows", Git: readiness.Git{Found: true, Fresh: true},
		Agents: []readiness.Agent{{ID: "claude", Label: "Claude Code", Installed: true, SignIn: readiness.Missing, SignInCommand: "claude auth login"}},
		Tools:  &readiness.ToolFacts{GH: true, Claude: true}}
}

func runView(t *testing.T, body []byte) SetupRunView {
	t.Helper()
	var v SetupRunView
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return v
}

// A step runs this computer's own command for it, in a shell in the home
// folder; a second click while it runs answers the same run; a step with
// nothing to run, or one the caller names a command for, runs nothing.
func TestSetupRunRunsTheChecklistsOwnCommand(t *testing.T) {
	sh := &runShells{}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: winFacts()}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})

	w := serve(s, local("POST", "/v1/setup/run", `{"step":"node","command":"rm -rf /"}`))
	if w.Code != 200 {
		t.Fatalf("node: %d %s", w.Code, w.Body.String())
	}
	// For the user only, through caprock itself (#1095): no administrator prompt.
	if len(sh.ran) != 1 || sh.ran[0] != "caprock setup install node" {
		t.Fatalf("ran %q", sh.ran)
	}
	if v := runView(t, w.Body.Bytes()); v.State != "running" || v.Shell != "sh-1" || v.Key != "node" {
		t.Fatalf("view %+v", v)
	}
	sh.program = "winget"
	if w = serve(s, local("POST", "/v1/setup/run", `{"step":"node"}`)); w.Code != 200 || len(sh.ran) != 1 {
		t.Fatalf("second click started another: %d %q", w.Code, sh.ran)
	}
	// The agent's own sign-in, by its row.
	if w = serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"claude"}`)); w.Code != 200 || sh.ran[len(sh.ran)-1] != "claude auth login" {
		t.Fatalf("agent: %d %q", w.Code, sh.ran)
	}
	for _, body := range []string{`{"step":"git"}`, `{"step":"agent","agent":"codex"}`, `{"step":"rm"}`, `{"step":"gh"}`} {
		if w = serve(s, local("POST", "/v1/setup/run", body)); w.Code != http.StatusConflict {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	if len(sh.ran) != 2 {
		t.Fatalf("ran %q", sh.ran)
	}
}

// A brand-new Mac (the owner's M5, 2026-12-17): Git's run is `xcode-select
// --install`, which only opens Apple's window and ends. Once its screen says
// so, the checklist's Git item says the window waits for the person
// (needs: command_line_tools) — and not before, never from a guess. An
// agent's run carries the stage it started at, and its end asks for the
// login shell to be read again (Claude Code's ~/.local/bin).
func TestSetupRunOnANewMac(t *testing.T) {
	refreshed := 0
	old := refreshLoginEnv
	refreshLoginEnv = func(*slog.Logger) { refreshed++ }
	t.Cleanup(func() { refreshLoginEnv = old })
	sh := &runShells{}
	in := readiness.Inputs{GOOS: "darwin", Git: readiness.Git{Fresh: true},
		Agents: []readiness.Agent{{ID: "claude", Label: "Claude Code", On: true, Install: "curl -fsSL https://claude.ai/install.sh | bash"}},
		Tools:  &readiness.ToolFacts{}}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: in}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	setup := func() readiness.Report {
		var r readiness.Report
		_ = json.Unmarshal(serve(s, local("GET", "/v1/setup", "")).Body.Bytes(), &r)
		return r
	}
	gitNeeds := func(r readiness.Report) string {
		for _, it := range r.Items {
			if it.Key == readiness.KeyGit {
				return it.Needs
			}
		}
		return "?"
	}
	if n := gitNeeds(setup()); n != "" {
		t.Fatalf("needs %q before anything ran", n)
	}
	// Homebrew is missing: the tools wait for it, calmly, with no command.
	for _, tl := range setup().Tools {
		if tl.ID == readiness.ToolNode && (tl.Needs != readiness.NeedsHomebrew || tl.Command != "") {
			t.Fatalf("node %+v", tl)
		}
	}
	if w := serve(s, local("POST", "/v1/setup/run", `{"step":"git"}`)); w.Code != 200 || sh.ran[0] != "xcode-select --install" {
		t.Fatalf("git: %d %q", w.Code, sh.ran)
	}
	sh.screen = []string{"me@new ~ % xcode-select --install", "xcode-select: note: install requested for command line developer tools", "me@new ~ %"}
	if n := gitNeeds(setup()); n != readiness.NeedsCLT {
		t.Fatalf("needs %q after Apple's window opened", n)
	}
	w := serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"claude"}`))
	if v := runView(t, w.Body.Bytes()); v.Stage != readiness.StepInstall {
		t.Fatalf("stage %+v", v)
	}
	sh.gone = true
	var b struct{ Runs []SetupRunView }
	_ = json.Unmarshal(serve(s, local("GET", "/v1/setup/runs", "")).Body.Bytes(), &b)
	for _, r := range b.Runs {
		if r.State != "finished" || r.FinishedAt == 0 {
			t.Fatalf("run %+v", r)
		}
	}
	if refreshed == 0 {
		t.Fatal("a run's end did not ask for the login shell again")
	}
}

// A run is running while a program is in front of its shell's prompt, and
// finished once the shell is idle again; its last line is the one above the
// prompt.
func TestSetupRunsFollowTheShell(t *testing.T) {
	sh := &runShells{}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: winFacts()}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	runs := func() []SetupRunView {
		var b struct{ Runs []SetupRunView }
		if err := json.Unmarshal(serve(s, local("GET", "/v1/setup/runs", "")).Body.Bytes(), &b); err != nil {
			t.Fatal(err)
		}
		return b.Runs
	}
	if len(runs()) != 0 {
		t.Fatal("runs before any")
	}
	serve(s, local("POST", "/v1/setup/run", `{"step":"node"}`))
	sh.program, sh.screen = "winget", []string{"PS C:\\Users\\me> winget install …", "  ██████  45%", ""}
	if r := runs(); len(r) != 1 || r[0].State != "running" || r[0].Line != "██████  45%" {
		t.Fatalf("running: %+v", r)
	}
	sh.program, sh.screen = "", append(sh.screen[:2], "Successfully installed", "PS C:\\Users\\me>")
	if r := runs(); r[0].State != "finished" || r[0].Line != "Successfully installed" {
		t.Fatalf("finished: %+v", r)
	}
	// Finished stays finished, and a new click starts a new run.
	sh.program = "winget"
	if r := runs(); r[0].State != "finished" {
		t.Fatalf("came back: %+v", r)
	}
	serve(s, local("POST", "/v1/setup/run", `{"step":"node"}`))
	if len(sh.ran) != 2 {
		t.Fatalf("no new run after the first finished: %q", sh.ran)
	}
}

// The GitHub CLI's sign-in: its two questions are answered once each, the
// one-time code is read off the screen, and it is gone once signed in.
func TestSetupRunGitHubDeviceFlow(t *testing.T) {
	sh := &runShells{}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: winFacts()}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	if w := serve(s, local("POST", "/v1/setup/run", `{"step":"gh_auth"}`)); w.Code != 200 || sh.ran[0] != readiness.GHLogin {
		t.Fatalf("%d %q", w.Code, sh.ran)
	}
	get := func() SetupRunView {
		var b struct{ Runs []SetupRunView }
		_ = json.Unmarshal(serve(s, local("GET", "/v1/setup/runs", "")).Body.Bytes(), &b)
		return b.Runs[0]
	}
	sh.program = "gh"
	sh.screen = []string{"? Authenticate Git with your GitHub credentials? (Y/n)"}
	get()
	get()
	if len(sh.keys) != 1 {
		t.Fatalf("question answered %d times", len(sh.keys))
	}
	sh.screen = []string{"? Authenticate Git with your GitHub credentials? Yes", "! First copy your one-time code: AB12-CD34", "Press Enter to open github.com in your browser..."}
	if v := get(); v.Code != "AB12-CD34" {
		t.Fatalf("code %+v", v)
	}
	get()
	if len(sh.keys) != 2 {
		t.Fatalf("keys %q", sh.keys)
	}
	sh.screen = append(sh.screen, "✓ Authentication complete.", "✓ Logged in as me")
	if v := get(); v.Code != "" {
		t.Fatalf("code kept after the sign-in: %+v", v)
	}
}

// Codex's sign-in, run from the laptop, is its sign-in by code: the page and
// the code are read off the screen as `codex login --device-auth` prints them
// (a transcript in device_code_auth.rs's format, ANSI colours rendered away),
// and gone once it is signed in. A Codex too old for the flag, or an account
// with it off, falls back to the browser sign-in with a note saying why.
func TestSetupRunCodexDeviceAuth(t *testing.T) {
	sh := &runShells{}
	in := readiness.Inputs{GOOS: "linux", Git: readiness.Git{Found: true, Fresh: true},
		Agents: []readiness.Agent{{ID: "codex", Label: "Codex", On: true, Installed: true, SignIn: readiness.Unknown, SignInCommand: "codex login"}}}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: in}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	if w := serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"codex"}`)); w.Code != 200 || sh.ran[0] != "codex login --device-auth || codex login" {
		t.Fatalf("%d %q", w.Code, sh.ran)
	}
	get := func() SetupRunView {
		var b struct{ Runs []SetupRunView }
		_ = json.Unmarshal(serve(s, local("GET", "/v1/setup/runs", "")).Body.Bytes(), &b)
		return b.Runs[0]
	}
	sh.program = "codex"
	sh.screen = []string{
		"me@box:~$ codex login --device-auth || codex login",
		"",
		"Welcome to Codex [v0.175.0]",
		"OpenAI's command-line coding agent",
		"",
		"Follow these steps to sign in with ChatGPT using device code authorization:",
		"",
		"1. Open this link in your browser and sign in to your account",
		"   https://auth.openai.com/codex/device",
		"",
		"2. Enter this one-time code (expires in 15 minutes)",
		"   ABCD-EFGH",
		"",
		"Continue only if you started this login in Codex. If a website or another person gave you this code, cancel.",
	}
	if v := get(); v.Code != "ABCD-EFGH" || v.URL != "https://auth.openai.com/codex/device" || v.Note != "" {
		t.Fatalf("waiting: %+v", v)
	}
	sh.screen = append(sh.screen, "Successfully logged in")
	if v := get(); v.Code != "" {
		t.Fatalf("code kept after the sign-in: %+v", v)
	}
	// An old Codex: clap refuses the flag, and `codex login` starts.
	sh.screen = []string{
		"me@box:~$ codex login --device-auth || codex login",
		"error: unexpected argument '--device-auth' found",
		"Starting local login server on http://localhost:1455.",
		"https://auth.openai.com/oauth/authorize?client_id=x&redirect_uri=http%3A%2F%2Flocalhost%3A1455%2Fauth%2Fcallback",
	}
	if v := get(); v.Code != "" || !strings.Contains(v.Note, "too old") || !strings.HasPrefix(v.URL, "https://auth.openai.com/oauth/authorize") {
		t.Fatalf("old codex: %+v", v)
	}
	sh.screen = []string{"Error logging in with device code: device code login is not enabled for this Codex server. Use the browser login or verify the server URL."}
	if v := get(); !strings.Contains(v.Note, "device code login in ChatGPT's security settings") {
		t.Fatalf("off: %+v", v)
	}
	// The same computer's own checklist is not this endpoint: `codex login`
	// stays its command (readiness), and a Claude Code sign-in is untouched.
	if c, _ := codexDevice([]string{"2. Enter this one-time code", "", "not a code!"}); c != "" {
		t.Fatalf("read %q as a code", c)
	}
}

// A Codex whose auth.json is there reads as signed in, though OpenAI may have
// stopped taking its token ("Please log out and sign in again"): `again`
// signs it in once more, by code; without it the step is done, as before.
func TestSetupRunCodexSignInAgain(t *testing.T) {
	sh := &runShells{}
	in := readiness.Inputs{GOOS: "linux", Git: readiness.Git{Found: true, Fresh: true},
		Agents: []readiness.Agent{{ID: "codex", Label: "Codex", On: true, Installed: true, SignIn: readiness.OK, SignInCommand: "codex login"}}}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: in}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	if w := serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"codex"}`)); w.Code != http.StatusConflict || len(sh.ran) != 0 {
		t.Fatalf("signed in, no again: %d %q", w.Code, sh.ran)
	}
	if w := serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"claude","again":true}`)); w.Code != http.StatusConflict || len(sh.ran) != 0 {
		t.Fatalf("again is Codex's only: %d %q", w.Code, sh.ran)
	}
	if w := serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"codex","again":true}`)); w.Code != 200 || len(sh.ran) != 1 || sh.ran[0] != "codex login --device-auth || codex login" {
		t.Fatalf("again: %d %q", w.Code, sh.ran)
	}
}

// Chrome's setting is written by the daemon, not a command, and answers the
// checklist.
func TestSetupRunChromeDefault(t *testing.T) {
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: winFacts()}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: &runShells{}})
	w := serve(s, local("POST", "/v1/setup/run", `{"step":"chrome_default"}`))
	if w.Code != 200 || !fs.chrome || !strings.Contains(w.Body.String(), `"tools"`) {
		t.Fatalf("%d %v %s", w.Code, fs.chrome, w.Body.String())
	}
}

// A linked laptop may run steps here and read the runs; a phone may not.
func TestSetupRunFromDevices(t *testing.T) {
	sh := &runShells{}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: winFacts()}}
	s, ps, viewer, controller := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	laptop := pairedComputer(t, ps, "MacBook", true)
	if w := serve(s, fromDevice("POST", "/v1/setup/run", `{"step":"node"}`, laptop.Token)); w.Code != 200 {
		t.Fatalf("laptop: %d %s", w.Code, w.Body.String())
	}
	if w := serve(s, fromDevice("GET", "/v1/setup/runs", "", laptop.Token)); w.Code != 200 {
		t.Fatalf("laptop runs: %d", w.Code)
	}
	for _, tok := range []string{viewer.Token, controller.Token} {
		if w := serve(s, fromDevice("POST", "/v1/setup/run", `{"step":"gh_auth"}`, tok)); w.Code != 403 {
			t.Errorf("phone: %d", w.Code)
		}
	}

}

// An install that fails at once (no network, no npm) never shows a program in
// front of its prompt: it has ended when that prompt is back under its output,
// not 20 seconds later, and until it prints something there is no line to
// show, neither the bare prompt nor the command itself.
func TestSetupRunThatFailsAtOnce(t *testing.T) {
	sh := &runShells{}
	fs := &fakeSetupChrome{fakeSetup: fakeSetup{in: readiness.Inputs{GOOS: "linux", Git: readiness.Git{Found: true, Fresh: true},
		Agents: []readiness.Agent{{ID: "claude", Label: "Claude Code", On: true, Install: "curl -fsSL https://claude.ai/install.sh | bash"}},
		Tools:  &readiness.ToolFacts{}}}}
	s, _, _, _ := pairedPhones(t, Deps{Remote: &fakeRemote{}, Setup: fs, Shells: sh})
	get := func() SetupRunView {
		t.Helper()
		var b struct{ Runs []SetupRunView }
		if err := json.Unmarshal(serve(s, local("GET", "/v1/setup/runs", "")).Body.Bytes(), &b); err != nil || len(b.Runs) != 1 {
			t.Fatalf("%v %+v", err, b)
		}
		return b.Runs[0]
	}
	sh.screen = []string{"me@box:~$", ""}
	if w := serve(s, local("POST", "/v1/setup/run", `{"step":"agent","agent":"claude"}`)); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	const typed = "me@box:~$ curl -fsSL https://claude.ai/install.sh | bash"
	for _, screen := range [][]string{{"me@box:~$"}, {typed}} {
		sh.screen = screen
		if v := get(); v.State != "running" || v.Line != "" {
			t.Fatalf("%q: %+v", screen, v)
		}
	}
	sh.screen = []string{typed, "curl: (6) Could not resolve host: claude.ai", "me@box:~$", ""}
	if v := get(); v.State != "finished" || v.Line != "curl: (6) Could not resolve host: claude.ai" {
		t.Fatalf("%+v", v)
	}
}

func TestReadRun(t *testing.T) {
	const cmd = "npm install -g @openai/codex"
	long := cmd + strings.Repeat("x", 100) // typed at "~ % ", it takes two rows
	row := setupCols - len("~ % ")
	for name, c := range map[string]struct {
		cmd    string
		screen []string
		want   runScreen
	}{
		"nothing typed yet":       {cmd, []string{"~ %"}, runScreen{}},
		"printing":                {cmd, []string{"~ % " + cmd, "added 1"}, runScreen{typed: true, line: "added 1"}},
		"ended":                   {cmd, []string{"~ % " + cmd, "zsh: command not found: npm", "~ %"}, runScreen{true, true, "zsh: command not found: npm"}},
		"ended with no output":    {cmd, []string{"~ % " + cmd, "~ %"}, runScreen{typed: true, back: true}},
		"a prompt of two rows":    {cmd, []string{"~/app main", "❯ " + cmd, "not found", "~/app main", "❯"}, runScreen{true, true, "not found"}},
		"a prompt that changed":   {cmd, []string{"0 ~ % " + cmd, "not found", "127 ~ %"}, runScreen{typed: true, line: "127 ~ %"}},
		"typed before the prompt": {cmd, []string{cmd, "~ % " + cmd, "~ %"}, runScreen{typed: true, back: true}},
		"a command of two rows":   {long, []string{"~ % " + long[:row], long[row:], "not found", "~ %"}, runScreen{true, true, "not found"}},
	} {
		if got := readRun(c.screen, c.cmd); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
