package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/readiness"
	"github.com/dspv/caprock/internal/subs"
	"github.com/dspv/caprock/internal/userenv"
)

// Setting a computer up from another one (issue #1088, ADR-099 amendment of
// 2026-11-26): the laptop's *Set up this computer*, on the linked computer's
// page, runs each step there on a click — an install with winget or
// Homebrew, an agent's install or sign-in, the GitHub CLI's sign-in by device
// flow, Claude in Chrome's "Enabled by default".
//
// The command is never the caller's: the step names one of this computer's
// own checklist rows (GET /v1/setup) and the command is that row's, so a
// linked computer can run here only what this checklist says it would type.
// It runs in a shell tab started for it in the home folder, so its output is
// a terminal the laptop opens with *Show output*, and anything it asks can be
// answered there.

// refreshLoginEnv reads the login shell's environment again in the
// background (userenv.Warm); tests swap it.
var refreshLoginEnv = userenv.Warm

// setupRunStale is how long a finished run is still listed.
const setupRunStale = time.Hour

// setupRunQuiet is how long a run that never showed a program in front of
// its shell's prompt is taken to be running, when the prompt under its output
// cannot be told from the screen (runScreen.back): one that shows the time or
// the last command's exit code differs from the one the command was typed at.
const setupRunQuiet = 20 * time.Second

// setupCols is the width of a run's terminal: a sign-in URL longer than it
// wraps, and signInURL joins it back.
const setupCols = 120

// setupRun is one step started here.
type setupRun struct {
	key, step, agent, shell, command string
	started                          time.Time
	// busy: a program was seen in front of the prompt; idle after that is
	// the end.
	busy     bool
	finished time.Time
	// answered are the GitHub CLI's questions already answered.
	answered map[string]bool
	// device: Codex's sign-in by a one-time code (CodexDeviceLogin).
	device bool
	// stage is an agent row's step when the run started (install, path,
	// signin): a finished install says nothing of the PATH step after it.
	stage string
	// cltAsked: macOS said it opened the Command Line Tools installer
	// (Git's run on a Mac, cltRequested).
	cltAsked bool
}

// cltRequested reports whether a screen shows macOS opening its Command Line
// Tools installer: `xcode-select --install` prints "install requested for
// command line developer tools", and the /usr/bin stubs (git, python3) "No
// developer tools were found, requesting install." (macOS 15, as the owner's
// new Mac printed them on 2026-12-17).
func cltRequested(screen []string) bool {
	for _, l := range screen {
		l = strings.ToLower(l)
		if strings.Contains(l, "install requested for command line developer tools") || strings.Contains(l, "no developer tools were found, requesting install") {
			return true
		}
	}
	return false
}

// SetupRunView is a run as GET /v1/setup/runs lists it.
type SetupRunView struct {
	Key   string `json:"key"`
	Step  string `json:"step"`
	Agent string `json:"agent,omitempty"`
	// Shell is the shell tab it runs in: *Show output* opens it.
	Shell string `json:"shell"`
	// State is running or finished; finished says nothing of success, which
	// the checklist's next read says (the row ticks, or not).
	State string `json:"state"`
	// Line is the last line it printed.
	Line string `json:"line,omitempty"`
	// Code is the GitHub CLI's or Codex's one-time code, while its sign-in
	// waits for it.
	Code string `json:"code,omitempty"`
	// Note says, in a sentence, why Codex's sign-in by code fell back to its
	// browser sign-in (a Codex too old for it, sign-in by code off).
	Note string `json:"note,omitempty"`
	// URL is the sign-in page an agent's sign-in printed (claude auth login,
	// codex login), while it runs: the laptop offers it as *Open sign-in
	// page on this computer*. https only.
	URL       string `json:"url,omitempty"`
	StartedAt int64  `json:"started_at"`
	// Stage is an agent row's step when the run started: install, path or
	// signin. The laptop matches a run to the row only at the same stage.
	Stage string `json:"stage,omitempty"`
	// FinishedAt is when it was seen to end; the checklist's next reads may
	// take a moment to see what it installed (the login shell is read again).
	FinishedAt int64 `json:"finished_at,omitempty"`
}

// The shell operations a run needs beyond ShellController; the daemon's
// shell adapter has them.
type setupShells interface {
	RunAtPrompt(id, text string)
	ShellScreen(id string) ([]string, bool)
	ShellKeys(id, text string) error
}

// ChromeDefaulter turns Claude in Chrome's "Enabled by default" on here
// (hooks.ChromeDefaultKey); the daemon's setupAdapter implements it.
type ChromeDefaulter interface {
	EnableChromeDefault() error
}

// setupStepCommand is the command a step runs, from this computer's own
// checklist; "" when there is none to run (done, or no single command).
func setupStepCommand(rep readiness.Report, step, agent string) string {
	switch step {
	case readiness.KeyGit:
		for _, it := range rep.Items {
			if it.Key == readiness.KeyGit && it.State != readiness.OK {
				return it.Command
			}
		}
	case readiness.KeyAgent:
		for _, a := range rep.Agents {
			if a.ID == agent && a.On && a.State != readiness.OK {
				return a.Command
			}
		}
	case readiness.ToolNode, readiness.ToolGH, readiness.ToolGHAuth, readiness.ToolGLab, readiness.ToolGLabAuth, readiness.ToolPython:
		for _, t := range rep.Tools {
			if t.ID == step && t.State != readiness.OK {
				return t.Command
			}
		}
	}
	return ""
}

// codexSignedIn is whether the checklist reads Codex as on and signed in:
// the one state `again` signs in over.
func codexSignedIn(rep readiness.Report) bool {
	for _, a := range rep.Agents {
		if a.ID == agents.AgentCodex && a.On && a.State == readiness.OK {
			return true
		}
	}
	return false
}

// handleSetupRun is POST /v1/setup/run {"step", "agent"?}: one step of this
// computer's checklist, run here. A step with a command starts a shell tab in
// the home folder and runs it there (200, the run); the same step still
// running answers that run, never a second. chrome_default writes Claude
// Code's setting and answers the checklist. Contract: .ai/03-contracts.md §
// Setup checklist.
func (s *Server) handleSetupRun(w http.ResponseWriter, r *http.Request) {
	if s.d.Setup == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "the setup checklist is unavailable"})
		return
	}
	var body struct {
		Step  string `json:"step"`
		Agent string `json:"agent,omitempty"`
		// Again signs Codex in once more although its auth.json is there: a
		// sign-in whose token OpenAI no longer takes ("Please log out and sign
		// in again") still reads as signed in.
		Again bool `json:"again,omitempty"`
	}
	if !decodeLimited(w, r, 1<<10, &body, `{"step": "git|agent|node|gh|python|gh_auth|glab|glab_auth|chrome_default", "agent"?: "<id>", "again"?: true}`) {
		return
	}
	if body.Step == readiness.ToolChrome {
		cd, ok := s.d.Setup.(ChromeDefaulter)
		if !ok {
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this daemon cannot change Claude in Chrome's setting"})
			return
		}
		if err := cd.EnableChromeDefault(); err != nil {
			s.fail(w, err)
			return
		}
		s.handleSetup(w, r)
		return
	}
	shells, ok := s.d.Shells.(setupShells)
	if s.d.Shells == nil || !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "shells are unavailable"})
		return
	}
	in, err := s.d.Setup.SetupFacts(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	in.Link = s.setupLink()
	rep := readiness.Build(in)
	command := setupStepCommand(rep, body.Step, body.Agent)
	if command == "" && body.Again && body.Step == readiness.KeyAgent && body.Agent == agents.AgentCodex && codexSignedIn(rep) {
		command = subs.LoginCommand(agents.AgentCodex, "", in.GOOS)
	}
	stage := ""
	if body.Step == readiness.KeyAgent {
		for _, a := range rep.Agents {
			if a.ID == body.Agent {
				stage = a.Step
			}
		}
	}
	if command == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "nothing to run for " + body.Step + ": it is done, or has no command here"})
		return
	}
	// A run is asked for by the linked laptop, whose browser cannot reach
	// Codex's localhost:1455 here: Codex signs in by a one-time code,
	// shown there (subs.CodexDeviceLogin). This computer's own checklist
	// types `codex login`, its browser being here.
	device := body.Step == readiness.KeyAgent && body.Agent == agents.AgentCodex && command == subs.LoginCommand(agents.AgentCodex, "", in.GOOS)
	if device {
		command = subs.CodexDeviceLogin(in.GOOS)
	}
	key := body.Step
	if body.Step == readiness.KeyAgent {
		key += ":" + body.Agent
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	if run := s.setupRuns[key]; run != nil {
		if v := s.viewRun(run, shells); v.State == "running" {
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	home := homeRoot()
	if home == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "no home folder to run it in"})
		return
	}
	sh, err := s.d.Shells.StartShell(context.WithoutCancel(r.Context()), home, setupCols, 32)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	shells.RunAtPrompt(sh.ID, command)
	run := &setupRun{key: key, step: body.Step, agent: body.Agent, shell: sh.ID, command: command, started: time.Now(), answered: map[string]bool{}, device: device, stage: stage}
	if s.setupRuns == nil {
		s.setupRuns = map[string]*setupRun{}
	}
	s.setupRuns[key] = run
	s.d.Log.Info("setup step started", "component", "api", "step", key, "shell_id", sh.ID)
	writeJSON(w, http.StatusOK, s.viewRun(run, shells))
	s.PublishShells()
}

// handleSetupRuns is GET /v1/setup/runs: the steps started here this last
// hour, each running or finished, with its last line and, for the GitHub
// CLI's sign-in, its one-time code.
func (s *Server) handleSetupRuns(w http.ResponseWriter, r *http.Request) {
	shells, ok := s.d.Shells.(setupShells)
	if s.d.Shells == nil || !ok {
		writeJSON(w, http.StatusOK, map[string]any{"runs": []SetupRunView{}})
		return
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	out := []SetupRunView{}
	for k, run := range s.setupRuns {
		v := s.viewRun(run, shells)
		if v.State == "finished" && time.Since(run.finished) > setupRunStale {
			delete(s.setupRuns, k)
			continue
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

// viewRun reads a run's state from its shell. The caller holds setupMu.
func (s *Server) viewRun(run *setupRun, shells setupShells) SetupRunView {
	v := SetupRunView{Key: run.key, Step: run.step, Agent: run.agent, Shell: run.shell, StartedAt: run.started.UnixMilli(), State: "running", Stage: run.stage}
	program, alive := "", false
	for _, sh := range s.d.Shells.Shells() {
		if sh.ID == run.shell {
			program, alive = sh.Program, true
			break
		}
	}
	screen, _ := shells.ShellScreen(run.shell)
	if run.step == readiness.KeyGit && !run.cltAsked {
		run.cltAsked = cltRequested(screen)
	}
	seen := readRun(screen, run.command)
	if run.finished.IsZero() {
		switch {
		case !alive:
			run.finished = time.Now()
		case program != "":
			run.busy = true
		case run.busy || seen.back || time.Since(run.started) > setupRunQuiet:
			run.finished = time.Now()
		}
		if !run.finished.IsZero() {
			// What it installed may be on a PATH only the login shell's
			// profile names (Claude Code's ~/.local/bin, a PATH line just
			// added): read that shell again now, not a minute later.
			refreshLoginEnv(s.d.Log)
		}
	}
	if !run.finished.IsZero() {
		v.State = "finished"
		v.FinishedAt = run.finished.UnixMilli()
	}
	switch {
	case seen.typed:
		v.Line = seen.line
	case v.State == "finished" || run.busy:
		v.Line = lastLine(screen, v.State == "finished")
	}
	if run.step == readiness.ToolGHAuth && v.State == "running" {
		v.Code = s.answerGH(run, screen, shells)
	}
	if run.step == readiness.KeyAgent && v.State == "running" {
		v.URL = signInURL(screen, setupCols)
		if run.device {
			v.Code, v.Note = codexDevice(screen)
		}
	}
	return v
}

// codexCode is the one-time code Codex prints on the row under "2. Enter
// this one-time code (expires in 15 minutes)" (device_code_auth.rs, read
// 2026-12-10). Its shape is the server's; letters, digits and dashes.
var codexCode = regexp.MustCompile(`^[A-Z0-9]{3,16}(-[A-Z0-9]{3,16}){0,3}$`)

// codexDevice reads Codex's sign-in by code from the screen: the code while
// it waits for it, and why it fell back to the browser sign-in, if it did.
//
//   - `codex login --device-auth` prints the page (…/codex/device, which
//     signInURL finds) and, on the row below "Enter this one-time code", the
//     code; "Successfully logged in" once it is done;
//   - a Codex from before the flag says clap's "unexpected argument
//     '--device-auth'" (older clap: "Found argument … which wasn't
//     expected");
//   - an account or workspace with sign-in by code off answers "device code
//     login is not enabled".
func codexDevice(screen []string) (code, note string) {
	done := false
	for i, l := range screen {
		switch {
		case strings.Contains(l, "Enter this one-time code"):
			for _, n := range screen[i+1:] {
				if t := strings.TrimSpace(n); t != "" {
					if codexCode.MatchString(t) {
						code = t
					}
					break
				}
			}
		case strings.Contains(l, "Successfully logged in"):
			done = true
		case strings.Contains(l, "--device-auth") && (strings.Contains(l, "unexpected argument") || strings.Contains(l, "wasn't expected")):
			note = "This Codex is too old to sign in by code, so its browser sign-in started instead, which finishes only in a browser on that computer. Update Codex there to sign in from here."
		case strings.Contains(l, "device code login is not enabled"):
			note = "Sign-in by code is off for this ChatGPT account: turn on device code login in ChatGPT's security settings (a workspace's admin does it for a workspace), then Sign in again. Its browser sign-in started instead."
		}
	}
	if done || note != "" {
		return "", note
	}
	return code, ""
}

// signInURL is the last https URL on the screen, its rows joined back where
// the terminal wrapped it: a row filled to the width goes on in the next.
// Only a URL to another host than this computer: a localhost callback is the
// agent's own, not a page to open elsewhere.
func signInURL(screen []string, cols int) string {
	found := ""
	for i := 0; i < len(screen); i++ {
		l := strings.TrimRight(screen[i], " ")
		at := strings.LastIndex(l, "https://")
		if at < 0 {
			continue
		}
		u := l[at:]
		row := l
		for utf8.RuneCountInString(row) >= cols && i+1 < len(screen) {
			next := strings.TrimRight(screen[i+1], " ")
			if next == "" || strings.HasPrefix(next, " ") {
				break
			}
			u += next
			row = next
			i++
		}
		if end := strings.IndexAny(u, " \t\"'<>`"); end >= 0 {
			u = u[:end]
		}
		u = strings.TrimRight(u, ".,);]")
		host := strings.TrimPrefix(u, "https://")
		host, _, _ = strings.Cut(host, "/")
		host, _, _ = strings.Cut(host, "?")
		if host == "" || strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.") || strings.HasPrefix(host, "[::1]") {
			continue
		}
		found = u
	}
	return found
}

// ghCode is the GitHub CLI's one-time code line: "! First copy your one-time
// code: ABCD-1234" (gh 2.103.3, read from its binary 2026-11-26).
var ghCode = regexp.MustCompile(`one-time code: ([A-Z0-9]{4}-[A-Z0-9]{4})`)

// answerGH answers the two questions `gh auth login --web` asks in a
// terminal, each once, with its default — whether Git uses the sign-in (yes),
// and Enter to open the browser, after which it waits for the code — and
// returns the code while it is on the screen and the sign-in not done. The
// user's click on Sign in is the consent to both: the row says Git there
// uses the same sign-in.
func (s *Server) answerGH(run *setupRun, screen []string, shells setupShells) string {
	code, done := "", false
	for _, l := range screen {
		switch {
		case strings.Contains(l, "Authenticate Git with your GitHub credentials?") && !run.answered["git"]:
			run.answered["git"] = shells.ShellKeys(run.shell, "\r") == nil
		case strings.Contains(l, "in your browser...") && !run.answered["browser"]:
			run.answered["browser"] = shells.ShellKeys(run.shell, "\r") == nil
		case strings.Contains(l, "Logged in as"):
			done = true
		}
		if m := ghCode.FindStringSubmatch(l); m != nil {
			code = m[1]
		}
	}
	if done {
		return ""
	}
	return code
}

// runScreen is what a run's screen says once its command can be found on it.
type runScreen struct {
	// typed: the row the command was typed on is on the screen.
	typed bool
	// back: the same prompt is under it again, so the command has ended. It
	// is how one that failed at once (no network, no npm) is seen to end:
	// no program was ever caught in front of the prompt.
	back bool
	// line is the last line printed since, "" while there is none.
	line string
}

// readRun finds the row a run's command was typed on, and reads what is under
// it. The prompt is whatever stands before the command on that row.
func readRun(screen []string, command string) runScreen {
	rows := rowsOf(screen)
	head := command
	if r := []rune(head); len(r) > 24 { // the row may end in the middle of a long one
		head = string(r[:24])
	}
	at, prompt := -1, ""
	for i, l := range rows {
		if n := strings.Index(l, head); n > 0 && head != "" {
			at, prompt = i, strings.TrimSpace(l[:n])
			break
		}
	}
	if at < 0 || prompt == "" {
		return runScreen{}
	}
	first := at + 1
	for i := at; first < len(rows) && utf8.RuneCountInString(rows[i]) >= setupCols; i++ {
		first++ // the command's own row, wrapped
	}
	v, out := runScreen{typed: true}, rows[first:]
	if n := len(out); n > 0 && out[n-1] == prompt {
		v.back, out = true, out[:n-1]
		// A prompt of two rows: the upper one is no output either.
		if n = len(out); n > 0 && at > 0 && out[n-1] == rows[at-1] {
			out = out[:n-1]
		}
	}
	if n := len(out); n > 0 {
		v.line = clipRunLine(out[n-1])
	}
	return v
}

// rowsOf is a screen's rows that hold something, trimmed.
func rowsOf(screen []string) []string {
	var rows []string
	for _, l := range screen {
		if t := strings.TrimSpace(l); t != "" {
			rows = append(rows, t)
		}
	}
	return rows
}

func clipRunLine(l string) string {
	if utf8.RuneCountInString(l) > 200 {
		return string([]rune(l)[:200]) + "…"
	}
	return l
}

// lastLine is the last line a run printed, for a screen its command has left:
// the last non-blank row, or once it has finished the one above it, since the
// shell's prompt is back under it.
func lastLine(screen []string, finished bool) string {
	rows := rowsOf(screen)
	if finished && len(rows) > 1 {
		rows = rows[:len(rows)-1]
	}
	if len(rows) == 0 {
		return ""
	}
	return clipRunLine(rows[len(rows)-1])
}
