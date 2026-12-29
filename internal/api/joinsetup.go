package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/carry"
	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/readiness"
	"github.com/dspv/caprock/internal/userenv"
)

// A join key that sets the new computer up (ADR-108 amended 2026-12-10;
// issue #1095, the owner's pick of variant A, "one command does
// everything"): the user ticks what the new computer needs when making the
// key — tools, their Git and forge sign-ins, Claude Code's bypass warning
// (only on an explicit "I accept"), repositories to clone — and once the new
// computer has joined, this daemon, not an open page, runs each step there
// through the link, one at a time:
//
//   - a tool: the row of that computer's own checklist, run there by POST
//     /v1/setup/run (the command is its own, never sent from here), watched
//     through GET /v1/setup/runs until it ends, then judged by its checklist
//     read again;
//   - a sign-in: ADR-113's bring (CarryRead here, POST /v1/setup/carry
//     there, store to store, never a token in an answer, log or event);
//   - the terminal or a cloud CLI's profiles (ADR-129): the same way, the
//     files written there, the dotfile lines that look like secrets left
//     out unless the plan includes them;
//   - the bypass warning: POST /v1/claude/bypass-consent there, only for a
//     plan whose AcceptBypass the user ticked;
//   - a repository: POST /v1/projects {clone} there, into its default clone
//     folder, watched through GET /v1/projects/ops.
//
// After every change the whole progress is posted to that computer (POST
// /v1/setup/progress), where `caprock join` prints each step as it ends, and
// kept here for its page (GET /v1/machines/{id}/join-setup).

// How the driver waits; tests shorten them.
var (
	joinPoll      = 2 * time.Second
	joinReachWait = 2 * time.Minute
	joinToolWait  = 20 * time.Minute
	joinCloneWait = 30 * time.Minute
	joinCallWait  = 60 * time.Second
	joinPushWait  = 15 * time.Second
	// joinUserWait bounds how long a setup waits for the person's own steps
	// there (Apple's window, Homebrew), read again every joinUserPoll.
	joinUserWait   = 2 * time.Hour
	joinUserPoll   = 10 * time.Second
	joinCarryLimit = carryWait
)

// NewJoinPlan is the plan a key is made with, from POST
// /v1/machines/join-key's body: cleaned, checked, and laid out as steps
// against what this computer has to bring.
func (s *Server) NewJoinPlan(p joinplan.Plan) (joinplan.Plan, []joinplan.Step, error) {
	p = p.Clean()
	if err := p.Check(projects.CheckCloneURL); err != nil {
		return p, nil, err
	}
	if p.Empty() {
		return p, nil, nil
	}
	var o joinplan.Offer
	if s.d.Carry != nil {
		off := s.d.Carry.CarryOffer()
		o.Git, o.GitHub = off.Git != nil, off.GitHub != nil
		for _, h := range off.GitLab {
			o.GitLab = append(o.GitLab, h.Host)
		}
	}
	return p, joinplan.Steps(p, o), nil
}

// DriveJoinSetup runs a joined computer's plan there, step by step, and
// returns when every step is over (each bounded). from is this computer's
// name, as the new one prints it. The daemon calls it once per join, in its
// own goroutine.
func (s *Server) DriveJoinSetup(ctx context.Context, id, from string, plan joinplan.Plan, steps []joinplan.Step) {
	now := time.Now().UnixMilli()
	p := &joinplan.Progress{Machine: id, Steps: append([]joinplan.Step(nil), steps...), StartedAt: now, UpdatedAt: now}
	s.joinMu.Lock()
	if s.joinSetups == nil {
		s.joinSetups = map[string]*joinplan.Progress{}
	}
	s.joinSetups[id] = p
	s.joinMu.Unlock()
	s.logJoin("a joined computer's setup started", "machine", id, "steps", len(steps))

	// It is reachable once its checklist answers: the channel may still be
	// coming up right after the pairing.
	rep, err := s.reachSetup(ctx, id)
	if err != nil {
		for i := range steps {
			s.setJoinStep(id, i, joinplan.Failed, "Could not reach it: "+err.Error())
		}
		s.finishJoin(ctx, id, from)
		return
	}
	s.pushJoin(ctx, id, from)
	// Passes over the steps: each runs once what it needs is there, and a
	// step whose need is not there yet waits, calmly, instead of failing
	// (a brand-new Mac has neither Git nor Homebrew: the owner's M5,
	// 2026-12-17). Between passes that computer is read again, so a wait
	// ends by itself once the person did their part there.
	var asked joinAsked
	deadline := time.Now().Add(joinUserWait)
	for {
		waiting := false
		for i, st := range steps {
			if cur := s.joinStepAt(id, i); cur.Final() {
				continue
			}
			if ctx.Err() != nil {
				s.setJoinStep(id, i, joinplan.Failed, "Caprock stopped here before this step.")
				continue
			}
			// A sign-in this computer has nothing to bring for is skipped at
			// once, saying why: it waits for nothing.
			w := joinWaits(st, rep, &asked)
			if w == "" && st.Kind == joinplan.KindSignIn && st.What == joinplan.SignInSSHKey && s.signInsLeft(id) {
				// The key is added to the forges signed in there: after them.
				w = joinplan.WaitsSignIns
			}
			if w != "" && s.canBring(st) {
				s.setJoinWait(id, i, w)
				waiting = true
				continue
			}
			s.setJoinStep(id, i, joinplan.Running, "")
			s.pushJoin(ctx, id, from)
			state, detail := s.joinStep(ctx, id, st, plan, &rep, &asked)
			if state == joinplan.Pending {
				// It found a wait as it ran (Apple's installer window).
				s.setJoinWait(id, i, detail)
				waiting = true
			} else {
				s.setJoinStep(id, i, state, detail)
			}
			s.pushJoin(ctx, id, from)
		}
		if !waiting || ctx.Err() != nil || time.Now().After(deadline) {
			break
		}
		s.setJoinWaiting(id, true, joinNeeds(s.joinView(id), rep, asked))
		s.pushJoin(ctx, id, from)
		if !sleepCtx(ctx, joinUserPoll) {
			break
		}
		if fresh, err := s.readSetup(ctx, id); err == nil {
			rep = fresh
		}
	}
	s.setJoinWaiting(id, false, joinNeeds(s.joinView(id), rep, asked))
	s.finishJoin(ctx, id, from)
}

// joinAsked is what the driver already asked of that computer that only the
// person there can finish: Apple's Command Line Tools window.
type joinAsked struct{ clt bool }

// joinWaits says what step st waits for there, "" when it can run now:
//
//   - Git on a Mac once Apple's installer window was opened (by this run or
//     the page's): the person's click on Install there;
//   - a tool the checklist there says waits for Homebrew;
//   - a sign-in or clone whose tool (joinplan.Needs) is listed there and not
//     installed. A Caprock there that does not list it is not held back.
func joinWaits(st joinplan.Step, rep readiness.Report, asked *joinAsked) string {
	if st.Kind == joinplan.KindTool {
		state, _, _, ok := toolRow(rep, st.What)
		if !ok || state == readiness.OK {
			return ""
		}
		if st.What == joinplan.ToolGit && (asked.clt || gitNeedsCLT(rep)) {
			asked.clt = true
			return joinplan.WaitsCLT
		}
		if toolNeeds(rep, st.What) == readiness.NeedsHomebrew {
			return joinplan.WaitsHomebrew
		}
		return ""
	}
	need := joinplan.Needs(st)
	if need == "" {
		return ""
	}
	if state, _, _, ok := toolRow(rep, need); ok && state != readiness.OK {
		return need
	}
	return ""
}

// signInsLeft reports whether a GitHub or GitLab sign-in of computer id's
// plan is not over yet.
func (s *Server) signInsLeft(id string) bool {
	p := s.joinView(id)
	if p == nil {
		return false
	}
	for _, st := range p.Steps {
		if st.Kind == joinplan.KindSignIn && (st.What == joinplan.SignInGitHub || st.What == joinplan.SignInGitLab) && !st.Final() {
			return true
		}
	}
	return false
}

// canBring reports whether this computer has what a sign-in step brings
// (carry's offer, presence only); every other step can run.
func (s *Server) canBring(st joinplan.Step) bool {
	if st.Kind != joinplan.KindSignIn || s.d.Carry == nil {
		return st.Kind != joinplan.KindSignIn
	}
	off := s.d.Carry.CarryOffer()
	switch st.What {
	case carry.WhatGit:
		return off.Git != nil
	case carry.WhatGitHub:
		return off.GitHub != nil
	case carry.WhatGitLab:
		for _, h := range off.GitLab {
			if h.Host == st.Host {
				return true
			}
		}
		return false
	}
	return true
}

// gitNeedsCLT: that computer's checklist says Apple's window waits there.
func gitNeedsCLT(rep readiness.Report) bool {
	for _, it := range rep.Items {
		if it.Key == readiness.KeyGit {
			return it.State != readiness.OK && it.Needs == readiness.NeedsCLT
		}
	}
	return false
}

// toolNeeds is what a tool's row there waits for. A Caprock there from
// before the field says Homebrew only in its sentence.
func toolNeeds(rep readiness.Report, tool string) string {
	for _, t := range rep.Tools {
		if t.ID != tool || t.State == readiness.OK {
			continue
		}
		if t.Needs != "" {
			return t.Needs
		}
		if strings.Contains(t.Detail, "Install Homebrew there first") {
			return readiness.NeedsHomebrew
		}
	}
	return ""
}

// joinNeeds are the person's own steps there, in the order they are done:
// Apple's window first (Homebrew's installer needs the tools too), then
// Homebrew — each only while a step still waits for it.
func joinNeeds(p *joinplan.Progress, rep readiness.Report, asked joinAsked) []string {
	if p == nil {
		return nil
	}
	clt, brew := false, false
	for _, st := range p.Steps {
		if st.Final() {
			continue
		}
		switch st.Waits {
		case joinplan.WaitsCLT:
			clt = true
		case joinplan.WaitsHomebrew:
			brew = true
		case joinplan.WaitsGit:
			clt = clt || asked.clt
		case joinplan.WaitsGH, joinplan.WaitsGLab:
			brew = brew || toolNeeds(rep, st.Waits) == readiness.NeedsHomebrew
		}
	}
	var out []string
	if clt {
		out = append(out, joinplan.WaitsCLT)
	}
	if brew {
		out = append(out, joinplan.WaitsHomebrew)
	}
	return out
}

func (s *Server) joinStepAt(id string, i int) joinplan.Step {
	s.joinMu.Lock()
	defer s.joinMu.Unlock()
	p := s.joinSetups[id]
	if p == nil || i >= len(p.Steps) {
		return joinplan.Step{}
	}
	return p.Steps[i]
}

// setJoinWait marks a step pending, waiting for w, in words the new
// computer's `caprock join` prints as they are.
func (s *Server) setJoinWait(id string, i int, w string) {
	detail := "Waits for " + joinplan.WaitsLabel(w) + ", then runs by itself."
	if w == joinplan.WaitsCLT {
		detail = "Waits for the Command Line Tools: click Install in Apple's window on this Mac."
	}
	s.joinMu.Lock()
	defer s.joinMu.Unlock()
	p := s.joinSetups[id]
	if p == nil || i >= len(p.Steps) {
		return
	}
	p.Steps[i].State, p.Steps[i].Detail, p.Steps[i].Waits = joinplan.Pending, detail, w
	p.UpdatedAt = time.Now().UnixMilli()
}

func (s *Server) setJoinWaiting(id string, waiting bool, needs []string) {
	s.joinMu.Lock()
	defer s.joinMu.Unlock()
	if p := s.joinSetups[id]; p != nil {
		p.Waiting, p.Needs, p.UpdatedAt = waiting, needs, time.Now().UnixMilli()
	}
}

func (s *Server) finishJoin(ctx context.Context, id, from string) {
	s.joinMu.Lock()
	p := s.joinSetups[id]
	failed := 0
	for _, st := range p.Steps {
		if st.State == joinplan.Failed {
			failed++
		}
	}
	p.Done, p.Failed, p.UpdatedAt = true, failed, time.Now().UnixMilli()
	s.joinMu.Unlock()
	s.pushJoin(ctx, id, from)
	s.logJoin("a joined computer's setup ended", "machine", id, "failed", failed)
}

func (s *Server) setJoinStep(id string, i int, state, detail string) {
	s.joinMu.Lock()
	defer s.joinMu.Unlock()
	p := s.joinSetups[id]
	if p == nil || i >= len(p.Steps) {
		return
	}
	p.Steps[i].State, p.Steps[i].Detail, p.Steps[i].Waits = state, detail, ""
	p.UpdatedAt = time.Now().UnixMilli()
}

// joinView is a copy of computer id's setup, or nil.
func (s *Server) joinView(id string) *joinplan.Progress {
	s.joinMu.Lock()
	defer s.joinMu.Unlock()
	p := s.joinSetups[id]
	if p == nil {
		return nil
	}
	cp := *p
	cp.Steps = append([]joinplan.Step(nil), p.Steps...)
	return &cp
}

// pushJoin posts the progress to that computer, best effort: a Caprock there
// from before this answers 404, and the setup goes on.
func (s *Server) pushJoin(ctx context.Context, id, from string) {
	v := s.joinView(id)
	if v == nil {
		return
	}
	v.From, v.Machine = from, ""
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), joinPushWait)
	defer cancel()
	_, _ = s.farCall(pctx, id, http.MethodPost, "/v1/setup/progress", v, nil)
}

func (s *Server) logJoin(msg string, kv ...any) {
	if s.d.Log != nil {
		s.d.Log.Info(msg, append([]any{"component", "join"}, kv...)...)
	}
}

// reachSetup reads that computer's checklist, trying again until it answers
// or joinReachWait passes.
func (s *Server) reachSetup(ctx context.Context, id string) (readiness.Report, error) {
	deadline := time.Now().Add(joinReachWait)
	for {
		var rep readiness.Report
		code, msg := s.farCall(ctx, id, http.MethodGet, "/v1/setup", nil, &rep)
		if code == http.StatusOK {
			return rep, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return rep, errors.New(msg)
		}
		if !sleepCtx(ctx, joinPoll) {
			return rep, ctx.Err()
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// joinStep runs one step and says how it ended. rep is that computer's
// checklist as last read, kept fresh across steps.
func (s *Server) joinStep(ctx context.Context, id string, st joinplan.Step, plan joinplan.Plan, rep *readiness.Report, asked *joinAsked) (string, string) {
	switch st.Kind {
	case joinplan.KindTool:
		return s.joinTool(ctx, id, st.What, rep, asked)
	case joinplan.KindSignIn:
		return s.joinSignIn(ctx, id, st)
	case joinplan.KindBypass:
		// Only what the user ticked: ADR-041 — never accepted by itself.
		if !plan.AcceptBypass {
			return joinplan.Skipped, "Not ticked when the key was made."
		}
		cctx, cancel := context.WithTimeout(ctx, joinCallWait)
		defer cancel()
		if code, msg := s.farCall(cctx, id, http.MethodPost, "/v1/claude/bypass-consent", map[string]any{}, nil); code != http.StatusOK {
			return joinplan.Failed, joinplan.Plain(msg)
		}
		return joinplan.OK, "Accepted, as you ticked when making the key."
	case joinplan.KindRepo:
		return s.joinClone(ctx, id, st.What, rep)
	case joinplan.KindCopy:
		return s.joinCopy(ctx, id, st, plan.IncludeLines)
	}
	return joinplan.Skipped, "Not a step this Caprock knows."
}

// joinCopy brings the terminal or a cloud CLI's profiles there (ADR-129),
// as POST /v1/machines/{id}/carry does on a click: read here, the dotfile
// lines that look like secrets left out unless the plan includes them,
// posted through the link, written there.
func (s *Server) joinCopy(ctx context.Context, id string, st joinplan.Step, include []string) (string, string) {
	if s.d.Carry == nil {
		return joinplan.Skipped, "This Caprock cannot bring files."
	}
	cctx, cancel := context.WithTimeout(ctx, carryCopyWait)
	defer cancel()
	p, err := s.d.Carry.CarryRead(cctx, st.What, "", include)
	if errors.Is(err, carry.ErrNothing) {
		if st.What == joinplan.CopyTerminal {
			return joinplan.Skipped, "This computer has no Oh My Zsh, shell dotfiles, Nerd Fonts or iTerm2 to bring."
		}
		return joinplan.Skipped, "This computer has no " + joinplan.CloudLabel(st.What) + " to bring."
	}
	if err != nil {
		_ = s.d.Carry.CarryRecord(id, carry.Sent{What: st.What, Error: err.Error()})
		return joinplan.Failed, joinplan.Plain(err.Error())
	}
	var got carry.Result
	if code, msg := s.carryTo(cctx, id, "/v1/setup/carry", p, &got); code != http.StatusOK {
		_ = s.d.Carry.CarryRecord(id, carry.Sent{What: st.What, Error: msg})
		return joinplan.Failed, joinplan.Plain(msg)
	}
	_ = s.d.Carry.CarryRecord(id, carry.Sent{What: st.What, Detail: got.Detail})
	s.logJoin("copied to a joined computer", "machine", id, "what", st.What)
	return joinplan.OK, got.Detail
}

// toolRow is a tool's state and command in a checklist: Git is an item, the
// rest are tools.
func toolRow(rep readiness.Report, tool string) (state, command, detail string, ok bool) {
	if tool == joinplan.ToolGit {
		for _, it := range rep.Items {
			if it.Key == readiness.KeyGit {
				return it.State, it.Command, it.Detail, true
			}
		}
		return "", "", "", false
	}
	for _, t := range rep.Tools {
		if t.ID == tool {
			return t.State, t.Command, t.Detail, true
		}
	}
	return "", "", "", false
}

func (s *Server) joinTool(ctx context.Context, id, tool string, rep *readiness.Report, asked *joinAsked) (string, string) {
	state, command, detail, ok := toolRow(*rep, tool)
	switch {
	case !ok:
		return joinplan.Skipped, "Caprock there does not list it: update Caprock there."
	case state == readiness.OK:
		return joinplan.OK, "Already installed."
	case command == "" && toolNeeds(*rep, tool) == readiness.NeedsHomebrew:
		return joinplan.Pending, joinplan.WaitsHomebrew
	case command == "":
		return joinplan.Skipped, detail
	}
	var run SetupRunView
	cctx, cancel := context.WithTimeout(ctx, joinCallWait)
	code, msg := s.farCall(cctx, id, http.MethodPost, "/v1/setup/run", map[string]string{"step": tool}, &run)
	cancel()
	if code != http.StatusOK {
		return joinplan.Failed, joinplan.Plain(msg)
	}
	// Until its run ends there.
	last := ""
	deadline := time.Now().Add(joinToolWait)
	for {
		if !sleepCtx(ctx, joinPoll) {
			return joinplan.Failed, "Caprock stopped here while it ran."
		}
		var runs struct {
			Runs []SetupRunView `json:"runs"`
		}
		rctx, cancel := context.WithTimeout(ctx, joinCallWait)
		code, _ := s.farCall(rctx, id, http.MethodGet, "/v1/setup/runs", nil, &runs)
		cancel()
		done := false
		if code == http.StatusOK {
			for _, r := range runs.Runs {
				if r.Key == run.Key {
					last = r.Line
					done = r.State == "finished"
				}
			}
		}
		if done {
			break
		}
		if time.Now().After(deadline) {
			return joinplan.Failed, "Still running after " + joinToolWait.String() + ": see it on its page, Show output."
		}
	}
	// Read twice: what it installed may be on a PATH that computer's login
	// shell is still being read again for (its run's end asks for that).
	for try := 0; try < 2; try++ {
		if try > 0 && !sleepCtx(ctx, joinPoll) {
			break
		}
		if fresh, err := s.readSetup(ctx, id); err == nil {
			*rep = fresh
		}
		if state, _, _, _ := toolRow(*rep, tool); state == readiness.OK {
			return joinplan.OK, "Installed."
		}
	}
	// Git on a Mac is Apple's Command Line Tools: the command opens Apple's
	// window there, and the rest is the person's click on Install.
	if tool == joinplan.ToolGit && (gitNeedsCLT(*rep) || cltLine(last) || command == readiness.GitInstall("darwin")) {
		asked.clt = true
		return joinplan.Pending, joinplan.WaitsCLT
	}
	// Never the run's own last line: a prompt, an emoji, a stub's note. Its
	// output is one click away on that computer's page.
	return joinplan.Failed, "Did not install. Show output on its page has what it printed."
}

// cltLine: a line macOS prints as it opens the Command Line Tools installer.
func cltLine(l string) bool { return cltRequested([]string{l}) }

func (s *Server) readSetup(ctx context.Context, id string) (readiness.Report, error) {
	var rep readiness.Report
	cctx, cancel := context.WithTimeout(ctx, joinCallWait)
	defer cancel()
	if code, msg := s.farCall(cctx, id, http.MethodGet, "/v1/setup", nil, &rep); code != http.StatusOK {
		return rep, errors.New(msg)
	}
	return rep, nil
}

// joinSignIn brings one sign-in there, as POST /v1/machines/{id}/carry does
// on a click: read here, posted through the link, set there by its CLI.
func (s *Server) joinSignIn(ctx context.Context, id string, st joinplan.Step) (string, string) {
	if s.d.Carry == nil {
		return joinplan.Skipped, "This Caprock cannot bring sign-ins."
	}
	host := st.Host
	switch st.What {
	case carry.WhatGitHub:
		host = carry.GitHubHost
	case carry.WhatGit, carry.WhatSSHKey:
		host = ""
	}
	cctx, cancel := context.WithTimeout(ctx, joinCarryLimit)
	defer cancel()
	p, err := s.d.Carry.CarryRead(cctx, st.What, host, nil)
	if errors.Is(err, carry.ErrNothing) {
		switch st.What {
		case carry.WhatGit:
			return joinplan.Skipped, "This computer's Git has no name and email to bring."
		case carry.WhatGitHub:
			return joinplan.Skipped, "This computer's GitHub CLI is not signed in: nothing to bring."
		case carry.WhatSSHKey:
			return joinplan.Skipped, "No GitHub or GitLab sign-in there to add a key to."
		}
		return joinplan.Skipped, err.Error()
	}
	if err != nil {
		_ = s.d.Carry.CarryRecord(id, carry.Sent{What: st.What, Host: host, Error: err.Error()})
		return joinplan.Failed, joinplan.Plain(err.Error())
	}
	var got carry.Result
	if code, msg := s.carryTo(cctx, id, "/v1/setup/carry", p, &got); code != http.StatusOK {
		_ = s.d.Carry.CarryRecord(id, carry.Sent{What: st.What, Host: host, Error: msg})
		return joinplan.Failed, joinplan.Plain(msg)
	}
	_ = s.d.Carry.CarryRecord(id, carry.Sent{What: st.What, Host: host, Detail: got.Detail})
	s.logJoin("brought to a joined computer", "machine", id, "what", st.What, "host", host)
	return joinplan.OK, got.Detail
}

// joinClone clones a repository there into its default clone folder.
func (s *Server) joinClone(ctx context.Context, id, addr string, rep *readiness.Report) (string, string) {
	if fresh, err := s.readSetup(ctx, id); err == nil {
		*rep = fresh
	}
	if rep.CloneDir == "" {
		return joinplan.Failed, "Caprock there names no folder to clone into: update Caprock there."
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	opID := "join-" + hex.EncodeToString(b)
	var started struct {
		Op projects.Op `json:"op"`
	}
	cctx, cancel := context.WithTimeout(ctx, joinCallWait)
	code, msg := s.farCall(cctx, id, http.MethodPost, "/v1/projects", map[string]any{"clone": map[string]string{"url": addr, "parent": rep.CloneDir}, "op_id": opID}, &started)
	cancel()
	if code != http.StatusAccepted && code != http.StatusOK {
		if strings.Contains(msg, "already exists") {
			return joinplan.Skipped, joinplan.Plain(msg)
		}
		return joinplan.Failed, joinplan.Plain(msg)
	}
	deadline := time.Now().Add(joinCloneWait)
	for {
		if !sleepCtx(ctx, joinPoll) {
			return joinplan.Failed, "Caprock stopped here while it cloned."
		}
		var ops struct {
			Ops []projects.Op `json:"ops"`
		}
		rctx, cancel := context.WithTimeout(ctx, joinCallWait)
		code, _ := s.farCall(rctx, id, http.MethodGet, "/v1/projects/ops", nil, &ops)
		cancel()
		if code == http.StatusOK {
			for _, op := range ops.Ops {
				if op.ID != opID {
					continue
				}
				switch op.State {
				case projects.OpDone:
					return joinplan.OK, "Cloned into " + op.Dest + "."
				case projects.OpFailed:
					return joinplan.Failed, joinplan.Plain(op.Error)
				}
			}
		}
		if time.Now().After(deadline) {
			return joinplan.Failed, "Still cloning after " + joinCloneWait.String() + "."
		}
	}
}

// farCall asks computer id through its channel and decodes a 2xx answer
// into out. The answer is its status and, for a failure, its words.
func (s *Server) farCall(ctx context.Context, id, method, path string, body, out any) (int, string) {
	return FarCall(ctx, s.d.Machines, id, method, path, body, out)
}

// FarCall is farCall for a caller outside this package.
func FarCall(ctx context.Context, machines Machines, id, method, path string, body, out any) (int, string) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return http.StatusInternalServerError, err.Error()
		}
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, "http://machine"+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := machines.Do(id, req)
	if err != nil {
		return machineErrStatus(err), err.Error()
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	_ = res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var refused struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &refused)
		switch {
		case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusMethodNotAllowed:
			refused.Error = "that computer runs a Caprock from before this: update Caprock there"
		case refused.Error == "":
			refused.Error = http.StatusText(res.StatusCode)
		}
		return res.StatusCode, refused.Error
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return http.StatusBadGateway, "that computer's answer is not one this Caprock reads"
		}
	}
	return res.StatusCode, ""
}

// handleJoinSetup is GET /v1/machines/{id}/join-setup: how the setup this
// computer drives there stands, for its page. Loopback only. None is
// `{"steps": []}`: every computer's page asks, and most have none.
func (s *Server) handleJoinSetup(w http.ResponseWriter, r *http.Request) {
	if !s.machinesLocal(w, r) {
		return
	}
	v := s.joinView(r.PathValue("id"))
	if v == nil {
		writeJSON(w, http.StatusOK, joinplan.Progress{Steps: []joinplan.Step{}})
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleSetupProgress is POST /v1/setup/progress: the computer that made
// the key this one joined with says how its setup here stands. Only from a
// computer allowed here (carryCaller). This computer's own PATH is read
// again from the registry each time, so what a step just installed is
// found by the next (a clone needs Git).
func (s *Server) handleSetupProgress(w http.ResponseWriter, r *http.Request) {
	if !carryCaller(w, r) {
		return
	}
	var p joinplan.Progress
	if !decodeLimited(w, r, 64<<10, &p, `{"from", "steps": [{id, kind, label, state, detail?}], "done"}`) {
		return
	}
	if err := joinplan.CheckProgress(p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	p.Machine = ""
	userenv.RefreshOwnPath()
	s.joinMu.Lock()
	s.joinHere = &p
	s.joinMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleJoinProgress is GET /v1/join/progress: the setup another computer
// drives here, as it last said — what `caprock join` prints. Loopback only.
func (s *Server) handleJoinProgress(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a setup's progress is read on the computer being set up"))
		return
	}
	s.joinMu.Lock()
	p := s.joinHere
	var cp joinplan.Progress
	if p != nil {
		cp = *p
		cp.Steps = append([]joinplan.Step(nil), p.Steps...)
	}
	s.joinMu.Unlock()
	if cp.Steps == nil {
		cp.Steps = []joinplan.Step{}
	}
	writeJSON(w, http.StatusOK, cp)
}
