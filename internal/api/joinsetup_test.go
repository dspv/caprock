package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/carry"
	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/readiness"
)

// newPC is a fresh Windows PC behind the link, as the routes the driver
// uses answer: Git and the GitHub CLI missing with their commands, Node.js
// there, Python with no command (as on Linux); each run ends at the next
// look, after which its tool is installed. It records every request.
type newPC struct {
	mu        sync.Mutex
	installed map[string]bool
	runs      map[string]string // key → state
	asked     []string
	progress  []joinplan.Progress
	carried   []string
	bypass    int
	cloned    []string
	ops       []string
	// mac makes it a brand-new Mac: Git is Apple's Command Line Tools,
	// whose run only opens Apple's window (installed once clicked is set),
	// and the GitHub CLI waits for Homebrew until brew is set.
	mac, clicked, brew bool
}

// macSetup is the new Mac's checklist.
func (pc *newPC) macSetup() readiness.Report {
	git := readiness.Item{Key: readiness.KeyGit, State: readiness.Missing, Command: readiness.GitInstall("darwin")}
	if pc.clicked {
		git = readiness.Item{Key: readiness.KeyGit, State: readiness.OK}
	} else if pc.runs["git"] != "" {
		git.Needs = readiness.NeedsCLT
	}
	gh := readiness.Tool{ID: "gh", State: readiness.Missing, Needs: readiness.NeedsHomebrew, Detail: "Waits for Homebrew, then installs by itself."}
	switch {
	case pc.installed["gh"]:
		gh = readiness.Tool{ID: "gh", State: readiness.OK}
	case pc.brew:
		gh = readiness.Tool{ID: "gh", State: readiness.Missing, Command: "brew install gh"}
	}
	return readiness.Report{OS: "darwin", Items: []readiness.Item{git}, Tools: []readiness.Tool{gh}, CloneDir: "/Users/pc/dev"}
}

func (pc *newPC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	pc.asked = append(pc.asked, r.Method+" "+r.URL.Path)
	answer := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/setup":
		if pc.mac {
			answer(200, pc.macSetup())
			return
		}
		git := readiness.Item{Key: readiness.KeyGit, State: readiness.Missing, Command: "winget install --id Git.Git --scope user"}
		if pc.installed["git"] {
			git = readiness.Item{Key: readiness.KeyGit, State: readiness.OK}
		}
		tools := []readiness.Tool{{ID: "node", State: readiness.OK}, {ID: "python", State: readiness.Missing, Detail: "Install it with the package manager."}}
		gh := readiness.Tool{ID: "gh", State: readiness.Missing, Command: "caprock setup install gh"}
		if pc.installed["gh"] {
			gh.State, gh.Command = readiness.OK, ""
		}
		answer(200, readiness.Report{OS: "windows", Items: []readiness.Item{git}, Tools: append(tools, gh), CloneDir: `C:\Users\pc\dev`})
	case "POST /v1/setup/run":
		var b struct{ Step string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		pc.runs[b.Step] = "running"
		answer(200, SetupRunView{Key: b.Step, Step: b.Step, State: "running"})
	case "GET /v1/setup/runs":
		var out []SetupRunView
		for k, st := range pc.runs {
			line := "done"
			if st == "running" {
				pc.runs[k], pc.installed[k] = "finished", !pc.mac || k != "git"
			}
			if pc.mac && k == "git" {
				line = "xcode-select: note: install requested for command line developer tools"
			}
			out = append(out, SetupRunView{Key: k, State: pc.runs[k], Line: line})
		}
		answer(200, map[string]any{"runs": out})
	case "POST /v1/setup/carry":
		var p carry.Payload
		_ = json.NewDecoder(r.Body).Decode(&p)
		pc.carried = append(pc.carried, p.What)
		answer(200, carry.Result{What: p.What, Detail: "set " + p.What})
	case "POST /v1/claude/bypass-consent":
		pc.bypass++
		answer(200, map[string]bool{"accepted": true})
	case "POST /v1/projects":
		var b struct {
			Clone struct{ URL, Parent string }
			OpID  string `json:"op_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		pc.cloned = append(pc.cloned, b.Clone.URL+" into "+b.Clone.Parent)
		pc.ops = append(pc.ops, b.OpID)
		answer(202, map[string]any{"op": projects.Op{ID: b.OpID, State: projects.OpRunning}})
	case "GET /v1/projects/ops":
		// Every clone is done at the first look.
		var ops []projects.Op
		for _, id := range pc.ops {
			ops = append(ops, projects.Op{ID: id, State: projects.OpDone, Dest: `C:\Users\pc\dev\app`})
		}
		answer(200, map[string]any{"ops": ops})
	case "POST /v1/setup/progress":
		var p joinplan.Progress
		_ = json.NewDecoder(r.Body).Decode(&p)
		pc.progress = append(pc.progress, p)
		answer(200, map[string]bool{"ok": true})
	default:
		answer(404, map[string]string{"error": "no"})
	}
}

func fastJoin(t *testing.T) {
	t.Helper()
	old := []time.Duration{joinPoll, joinReachWait}
	joinPoll, joinReachWait = time.Millisecond, time.Second
	t.Cleanup(func() { joinPoll, joinReachWait = old[0], old[1] })
}

func driveOn(t *testing.T, pc *newPC, here *fakeCarrier, plan joinplan.Plan) (*Server, []joinplan.Step) {
	t.Helper()
	fastJoin(t)
	fm := &fakeMachines{status: "online", far: pc}
	s := New(Deps{Machines: fm, Carry: here})
	plan, steps, err := s.NewJoinPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	s.DriveJoinSetup(context.Background(), "mini", "MacBook", plan, steps)
	return s, steps
}

func stateOf(t *testing.T, p *joinplan.Progress) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, s := range p.Steps {
		m[s.ID] = s.State
	}
	return m
}

// The whole plan, driven by this daemon: each missing tool runs that
// computer's own row and is judged by its checklist; one already there is
// not run; one with no command is skipped and says why; the sign-ins are
// brought; the repository is cloned into its clone folder. The bypass
// warning, not ticked, is never accepted.
func TestDriveJoinSetupRunsThePlanThere(t *testing.T) {
	pc := &newPC{installed: map[string]bool{}, runs: map[string]string{}}
	here := &fakeCarrier{token: fakeGHToken, offer: carry.Offer{
		Git:    &carry.Identity{Name: "Ada", Email: "ada@example.com"},
		GitHub: &readiness.ForgeHost{Host: "github.com", User: "octo"},
		GitLab: []readiness.ForgeHost{},
	}}
	s, _ := driveOn(t, pc, here, joinplan.Plan{Tools: []string{"python", "gh", "node", "git"}, SignIns: true, Repos: []string{"https://github.com/o/app"}})

	p := s.joinView("mini")
	if p == nil || !p.Done || p.Failed != 0 {
		t.Fatalf("progress: %+v", p)
	}
	want := map[string]string{
		"tool:git": "ok", "tool:node": "ok", "tool:gh": "ok", "tool:python": "skipped",
		"sign_in:git": "ok", "sign_in:github": "ok", "sign_in:ssh_key": "ok", "repo:1": "ok",
	}
	got := stateOf(t, p)
	for id, st := range want {
		if got[id] != st {
			t.Errorf("%s: %s, want %s (%+v)", id, got[id], st, p.Steps)
		}
	}
	if _, ok := got["bypass"]; ok {
		t.Fatal("a plan without the tick has a bypass step")
	}
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.bypass != 0 {
		t.Fatal("the bypass warning was accepted without the user's tick")
	}
	var ran []string
	for _, a := range pc.asked {
		if a == "POST /v1/setup/run" {
			ran = append(ran, a)
		}
	}
	if len(ran) != 2 || !pc.installed["git"] || !pc.installed["gh"] || pc.installed["node"] {
		t.Fatalf("runs %v, installed %v", ran, pc.installed)
	}
	if strings.Join(pc.carried, ",") != "git,github,ssh_key" {
		t.Fatalf("carried %v", pc.carried)
	}
	if len(pc.cloned) != 1 || pc.cloned[0] != `https://github.com/o/app into C:\Users\pc\dev` {
		t.Fatalf("cloned %v", pc.cloned)
	}
	// The computer being set up heard every change, ending done, named by
	// the computer driving it; and no push carried a token.
	last := pc.progress[len(pc.progress)-1]
	if !last.Done || last.From != "MacBook" || len(last.Steps) != len(want) {
		t.Fatalf("last push: %+v", last)
	}
	b, _ := json.Marshal(pc.progress)
	if strings.Contains(string(b), "FAKE") {
		t.Fatal("a progress push carried a token")
	}
	// The page reads it here.
	w := serve(s, local("GET", "/v1/machines/mini/join-setup", ""))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"done":true`) {
		t.Fatalf("join-setup: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("GET", "/v1/machines/other/join-setup", "")); w.Code != 200 || !strings.Contains(w.Body.String(), `"steps":[]`) {
		t.Fatalf("another computer: %d %s", w.Code, w.Body)
	}
}

// A brand-new Mac (the owner's M5, 2026-12-17): Git's run only opens Apple's
// window, Homebrew is not there. Nothing fails and nothing runs before what
// it needs: Git's name waits for Git, the GitHub sign-in for the GitHub CLI,
// which waits for Homebrew. The person's two steps are named, in order. Once
// they are done there, the waiting steps run by themselves.
func TestDriveJoinSetupWaitsOnANewMac(t *testing.T) {
	old := []time.Duration{joinUserPoll, joinUserWait}
	joinUserPoll, joinUserWait = 5*time.Millisecond, time.Minute
	t.Cleanup(func() { joinUserPoll, joinUserWait = old[0], old[1] })
	pc := &newPC{installed: map[string]bool{}, runs: map[string]string{}, mac: true}
	here := &fakeCarrier{token: fakeGHToken, offer: carry.Offer{
		Git:    &carry.Identity{Name: "Ada", Email: "ada@example.com"},
		GitHub: &readiness.ForgeHost{Host: "github.com", User: "octo"},
		GitLab: []readiness.ForgeHost{},
	}}
	fastJoin(t)
	s := New(Deps{Machines: &fakeMachines{status: "online", far: pc}, Carry: here})
	plan, steps, err := s.NewJoinPlan(joinplan.Plan{Tools: []string{"git", "gh"}, SignIns: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { s.DriveJoinSetup(context.Background(), "m5", "MacBook", plan, steps); close(done) }()

	// It settles into waiting, saying for what.
	var p *joinplan.Progress
	for i := 0; i < 2000; i++ {
		if p = s.joinView("m5"); p != nil && p.Waiting {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if p == nil || !p.Waiting || p.Done {
		t.Fatalf("not waiting: %+v", p)
	}
	waits := map[string]string{}
	for _, st := range p.Steps {
		if st.State == joinplan.Failed {
			t.Fatalf("%s failed while it only waits: %q", st.ID, st.Detail)
		}
		waits[st.ID] = st.Waits
	}
	want := map[string]string{"tool:git": "command_line_tools", "tool:gh": "homebrew", "sign_in:git": "git", "sign_in:github": "gh"}
	for id, w := range want {
		if waits[id] != w {
			t.Errorf("%s waits %q, want %q (%+v)", id, waits[id], w, p.Steps)
		}
	}
	if strings.Join(p.Needs, ",") != "command_line_tools,homebrew" {
		t.Fatalf("needs %v", p.Needs)
	}
	pc.mu.Lock()
	if len(pc.carried) != 0 {
		t.Fatalf("brought %v before its tool was there", pc.carried)
	}
	// The person clicks Install in Apple's window, and installs Homebrew.
	pc.clicked, pc.brew = true, true
	pc.mu.Unlock()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the setup did not go on by itself")
	}
	p = s.joinView("m5")
	for _, st := range p.Steps {
		if st.ID != "sign_in:ssh_key" && st.State != joinplan.OK {
			t.Errorf("%s: %s %q", st.ID, st.State, st.Detail)
		}
	}
	if p.Waiting || len(p.Needs) != 0 || !p.Done {
		t.Fatalf("end: %+v", p)
	}
}

func TestPlainWords(t *testing.T) {
	cases := map[string]string{
		"git config: xcode-select: note: No developer tools were found, requesting install.": "Needs the Command Line Tools there first.",
		"gh auth login: gh is not installed here: executable file not found in $PATH":        "Needs the GitHub CLI there first.",
		"\x1b[32m✅ Installation complete!\x1b[0m\n":                                          "Installation complete!",
	}
	for in, want := range cases {
		if got := joinplan.Plain(in); got != want {
			t.Errorf("Plain(%q) = %q, want %q", in, got, want)
		}
	}
}

// The tick: accepted there once, and only then.
func TestDriveJoinSetupAcceptsTheBypassWarningOnlyWhenTicked(t *testing.T) {
	pc := &newPC{installed: map[string]bool{}, runs: map[string]string{}}
	s, steps := driveOn(t, pc, &fakeCarrier{}, joinplan.Plan{AcceptBypass: true})
	if len(steps) != 1 || steps[0].Kind != joinplan.KindBypass {
		t.Fatalf("steps %+v", steps)
	}
	if got := stateOf(t, s.joinView("mini")); got["bypass"] != "ok" {
		t.Fatalf("bypass: %v", got)
	}
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.bypass != 1 {
		t.Fatalf("accepted %d times", pc.bypass)
	}
	// Belt and braces: a step that says bypass in a plan that did not tick
	// it is refused by the driver itself.
	st, _ := s.joinStep(context.Background(), "mini", joinplan.Step{ID: "bypass", Kind: joinplan.KindBypass}, joinplan.Plan{}, &readiness.Report{}, &joinAsked{})
	if st != joinplan.Skipped || pc.bypass != 1 {
		t.Fatalf("an unticked bypass step: %s, accepted %d", st, pc.bypass)
	}
}

// Sign-ins this computer does not have are skipped, saying why; nothing is
// sent for them.
func TestDriveJoinSetupSkipsWhatThereIsNothingToBring(t *testing.T) {
	pc := &newPC{installed: map[string]bool{}, runs: map[string]string{}}
	s, _ := driveOn(t, pc, &fakeCarrier{offer: carry.Offer{GitLab: []readiness.ForgeHost{}}}, joinplan.Plan{SignIns: true})
	p := s.joinView("mini")
	for _, st := range p.Steps {
		if st.ID == "sign_in:git" || st.ID == "sign_in:github" {
			if st.State != joinplan.Skipped || st.Detail == "" {
				t.Errorf("%s: %s %q", st.ID, st.State, st.Detail)
			}
		}
	}
	pc.mu.Lock()
	defer pc.mu.Unlock()
	for _, c := range pc.carried {
		if c == "git" || c == "github" {
			t.Fatalf("sent %s with nothing to bring", c)
		}
	}
}

// POST /v1/machines/join-key with a plan: the plan is cleaned and laid out
// as steps; the bypass step only with accept_bypass; a tool it cannot
// install, or an address that is not a repository's, makes no key.
func TestJoinKeyWithAPlan(t *testing.T) {
	fj := &fakeJoin{key: "cj1-x"}
	s, _, _, _ := pairedPhones(t, Deps{Join: fj, Carry: &fakeCarrier{offer: carry.Offer{GitLab: []readiness.ForgeHost{}}}})
	w := serve(s, local("POST", "/v1/machines/join-key", `{"tools":["gh","git"],"sign_ins":true,"repos":["https://github.com/o/a"," "]}`))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"setup":true`) {
		t.Fatalf("make: %d %s", w.Code, w.Body)
	}
	if strings.Join(fj.plan.Tools, ",") != "git,gh" || len(fj.plan.Repos) != 1 || fj.plan.AcceptBypass {
		t.Fatalf("plan %+v", fj.plan)
	}
	for _, st := range fj.steps {
		if st.Kind == joinplan.KindBypass {
			t.Fatal("a bypass step without the tick")
		}
	}
	if w := serve(s, local("POST", "/v1/machines/join-key", `{"accept_bypass":true}`)); w.Code != 200 || !fj.plan.AcceptBypass || len(fj.steps) != 1 {
		t.Fatalf("ticked: %d %+v", w.Code, fj.steps)
	}
	for _, body := range []string{`{"tools":["rust"]}`, `{"repos":["file:///etc"]}`, `{"repos":["-x"]}`, `not json`} {
		if w := serve(s, local("POST", "/v1/machines/join-key", body)); w.Code != 400 {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	// No body is a key without a plan, as before.
	if w := serve(s, local("POST", "/v1/machines/join-key", "")); w.Code != 200 || len(fj.steps) != 0 {
		t.Fatalf("plain: %d %+v", w.Code, fj.steps)
	}
}

// The progress pushed here: only from a computer allowed here, read back
// on loopback only.
func TestSetupProgressFromTheComputerDrivingIt(t *testing.T) {
	s, ps, viewer, controller := pairedPhones(t, Deps{})
	dev := pairedComputer(t, ps, "MacBook", true)
	body := `{"from":"MacBook","steps":[{"id":"tool:git","kind":"tool","label":"Git","state":"ok"}],"done":true}`
	for _, tok := range []string{viewer.Token, controller.Token} {
		if w := serve(s, fromDevice("POST", "/v1/setup/progress", body, tok)); w.Code != 403 {
			t.Errorf("a phone pushed progress: %d", w.Code)
		}
	}
	if w := serve(s, local("POST", "/v1/setup/progress", body)); w.Code != 403 {
		t.Errorf("a local client pushed progress: %d", w.Code)
	}
	if w := serve(s, fromDevice("POST", "/v1/setup/progress", `{"steps":[]}`, dev.Token)); w.Code != 400 {
		t.Errorf("no steps: %d", w.Code)
	}
	if w := serve(s, fromDevice("POST", "/v1/setup/progress", body, dev.Token)); w.Code != 200 {
		t.Fatalf("push: %d %s", w.Code, w.Body)
	}
	w := serve(s, local("GET", "/v1/join/progress", ""))
	var p joinplan.Progress
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || !p.Done || p.From != "MacBook" || len(p.Steps) != 1 {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	if w := serve(s, fromDevice("GET", "/v1/join/progress", "", dev.Token)); w.Code != 403 {
		t.Errorf("a computer read the progress here: %d", w.Code)
	}
}
