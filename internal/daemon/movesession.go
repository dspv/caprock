package daemon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/ingest"
	"github.com/dspv/caprock/internal/sessionmove"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
)

// A session continued on another of the owner's computers (ADR-137): what
// the daemon does at either end. The routes, the parts and the order are
// internal/api's (movesession.go, movesessionrun.go); the checkout and the
// transcript internal/sessionmove's.

// moveSettle is how long a session started for a move must stay up before
// the move counts: a Claude Code that cannot find or read the conversation
// exits within a second or two, and the one it left must not be ended for it.
var moveSettle = 4 * time.Second

// MoveComputer is api.SessionMover: this computer's name.
func (a *agentAdapter) MoveComputer() string { return machineName() }

// moveSession is a Claude Code session here and its transcript.
func (d *Daemon) moveSession(ctx context.Context, id string) (sess store.Session, transcript string, err error) {
	sess, err = store.GetSession(ctx, d.store.DB(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return sess, "", api.ErrMoveNotFound
	}
	if err != nil {
		return sess, "", err
	}
	if a := sess.Agent; a != "" && a != agents.AgentClaude {
		return sess, "", sessionmove.Refusal{Msg: "only a Claude Code session moves to another computer; this one is " + agentName(a)}
	}
	if sess.TranscriptPath == "" {
		return sess, "", sessionmove.Refusal{Msg: "nothing has been said in this session yet, so there is nothing to move"}
	}
	transcript = ingest.MainTranscript(sess.TranscriptPath, sess.SessionID)
	if fi, err := os.Stat(transcript); err != nil || fi.IsDir() {
		return sess, "", sessionmove.Refusal{Msg: "Claude Code's transcript of this session is gone, so there is no conversation to move"}
	}
	return sess, transcript, nil
}

// moveFolder is the folder whose checkout goes with the session: where it
// works now, else where it began.
func moveFolder(sess store.Session, transcript string) string {
	for _, p := range []string{sess.Cwd, ingest.TranscriptCwd(transcript)} {
		if isDir(p) {
			return p
		}
	}
	return ""
}

// MoveState is api.SessionMover. What stands in the way is in the answer.
func (a *agentAdapter) MoveState(ctx context.Context, id string) (api.MoveState, error) {
	d := a.d
	st := api.MoveState{V: api.MoveVersion, Computer: machineName()}
	fail := func(err error) (api.MoveState, error) {
		var no sessionmove.Refusal
		if errors.As(err, &no) {
			st.Refusal = no.Msg
			return st, nil
		}
		return st, err
	}
	sess, transcript, err := d.moveSession(ctx, id)
	if err != nil {
		return fail(err)
	}
	st.Name, st.Mode = sess.Name, d.carriedMode(ctx, id)
	if agents.IsClaudeModel(sess.Model) {
		st.Model = sess.Model
	}
	if agents.ValidEffort(agents.AgentClaude, sess.Effort) {
		st.Effort = sess.Effort
	}
	if fi, err := os.Stat(transcript); err == nil {
		st.ConversationBytes = fi.Size()
	}
	st.Live, st.Owned = sess.Status != store.StatusEnded, sess.Owned
	if st.Live {
		now := time.Now()
		bg, ok := d.backgroundOf(ctx, id, now)
		st.Shells, st.Monitors = bg.shells, bg.monitors
		switch {
		case d.midTurn(ctx, id, now):
			st.Refusal, st.Wait = "It is in the middle of a turn: move it once the turn is over", true
			return st, nil
		case !ok:
			return st, errors.New("this session's background work could not be read")
		case bg.agents > 0:
			st.Refusal, st.Wait = fmt.Sprintf("It has %s at work: move it once they finish", plural(bg.agents, "subagent")), true
			return st, nil
		}
	}
	dir := moveFolder(sess, transcript)
	if dir == "" {
		return fail(sessionmove.Refusal{Msg: "the folder this session worked in no longer exists"})
	}
	if st.Checkout, err = sessionmove.Inspect(ctx, dir); err != nil {
		return fail(err)
	}
	st.Have = sessionmove.Have(ctx, st.Checkout.Top)
	return st, nil
}

// MovePack is api.SessionMover: the state read again, then both files.
func (a *agentAdapter) MovePack(ctx context.Context, id string, known []string, dir string) (api.MoveManifest, error) {
	st, err := a.MoveState(ctx, id)
	if err != nil {
		return api.MoveManifest{}, err
	}
	if st.Refusal != "" {
		return api.MoveManifest{}, sessionmove.Refusal{Msg: st.Refusal}
	}
	_, transcript, err := a.d.moveSession(ctx, id)
	if err != nil {
		return api.MoveManifest{}, err
	}
	m := api.MoveManifest{V: api.MoveVersion, Session: id, Computer: st.Computer, Name: st.Name, Model: st.Model, Effort: st.Effort, Mode: st.Mode, Checkout: st.Checkout}
	if m.ConversationBytes, err = sessionmove.PackTranscript(transcript, filepath.Join(dir, api.MoveTalkFile)); err != nil {
		return m, err
	}
	if m.Work, err = sessionmove.Pack(ctx, st.Checkout, known, dir, filepath.Join(dir, api.MoveGitFile)); err != nil {
		return m, err
	}
	return m, nil
}

// MoveFinished is api.SessionMover: where it went is recorded, and the
// session here ended when it is Caprock's own and nothing was said in it
// since it was packed. Its transcript, files and branch stay.
func (a *agentAdapter) MoveFinished(ctx context.Context, m api.MoveManifest, to store.SessionMove) (api.MoveEnd, error) {
	d, id := a.d, m.Session
	sess, transcript, err := d.moveSession(ctx, id)
	if err != nil {
		return api.MoveEnd{}, err
	}
	var end api.MoveEnd
	live := sess.Status != store.StatusEnded
	// After a /clear the terminal is still filed under this id but runs the
	// session that followed: that one is not the one that moved.
	ag, held := d.mgr.Get(id)
	held = held && ag.Current() == id
	switch {
	case !live && !held:
	case sessionmove.UsedSince(transcript, m.ConversationBytes), live && d.midTurn(ctx, id, time.Now()):
		end.LeftRunning, end.UsedMeanwhile = true, true
	case !sess.Owned || !held:
		end.LeftRunning = true
	}
	if !end.UsedMeanwhile {
		if err := store.SetSessionMove(ctx, d.store.DB(), id, to); err != nil {
			return end, err
		}
	}
	if held && sess.Owned && !end.LeftRunning {
		if err := d.mgr.End(id); err != nil {
			d.log.Warn("moved to another computer, but the session here did not stop", "component", "move", "session", id, "err", err)
			end.LeftRunning = true
		} else {
			end.Stopped = true
		}
	}
	d.publishSessionRow(ctx, id)
	return end, nil
}

// moveLaunch is the sign-in a session that arrives here runs on — this
// computer's default for Claude Code — and that sign-in's directory.
func (d *Daemon) moveLaunch(sr *agents.SpawnRequest) (dir string, err error) {
	if err := d.resolveSubscriptionIn(sr, nil, ""); err != nil {
		return "", err
	}
	if sr.ConfigDir != "" {
		return sr.ConfigDir, nil
	}
	return d.ownClaudeDir(), nil
}

// MoveReady is api.SessionMover.
func (a *agentAdapter) MoveReady(mode string) api.MoveReady {
	d := a.d
	if d.mgr == nil || !d.mgr.AgentAvailable(agents.AgentClaude) {
		return api.MoveReady{}
	}
	r := api.MoveReady{Installed: true}
	sr := agents.SpawnRequest{Agent: agents.AgentClaude}
	dir, err := d.moveLaunch(&sr)
	if err != nil {
		return r // the start will say it
	}
	r.Asks = mode == agents.ModeBypass && d.mgr.BypassConsent != nil && !d.mgr.BypassConsent(sr.ConfigDir)
	if !subs.IsProvider(sr.Subscription) {
		p := subs.ProfilePaths(subs.AgentClaude, dir)
		if sr.ConfigDir == "" {
			p = ownClaudePaths()
		}
		r.SignedOut = !subs.Status(p).SignedIn
	}
	return r
}

// MoveReceive is api.SessionMover. Every step it takes is taken back when a
// later one fails: the session it came from still runs then.
func (a *agentAdapter) MoveReceive(ctx context.Context, m api.MoveManifest, repo, dir string) (got api.MoveArrived, err error) {
	d := a.d
	if d.mgr == nil {
		return got, errors.New("this Caprock starts no sessions")
	}
	placed, err := sessionmove.Place(ctx, repo, filepath.Join(dir, api.MoveGitFile), m.Checkout, m.Work)
	if err != nil {
		return got, err
	}
	conversation, id := "", d.mgr.NewSessionID()
	defer func() {
		if err != nil {
			d.movedNotes.Delete(id)
			if conversation != "" {
				_ = os.Remove(conversation)
				d.forgetFailedMove(ctx, id)
			}
			placed.Undo(ctx)
		}
	}()
	folder := placed.Folder(m.Checkout.Sub)
	top := placed.Dir
	// Claude Code names a conversation's folder by where it finds itself,
	// links resolved.
	if r, err := filepath.EvalSymlinks(folder); err == nil {
		folder = r
	}
	if r, err := filepath.EvalSymlinks(top); err == nil {
		top = r
	}
	sr := agents.SpawnRequest{
		Agent: agents.AgentClaude, Cwd: folder, Name: m.Name,
		SetUp: &agents.FreshWorktree{Dir: placed.Dir, From: repo},
	}
	config, err := d.moveLaunch(&sr)
	if err != nil {
		return got, err
	}
	if agents.IsPermissionMode(m.Mode) {
		sr.PermissionMode = m.Mode
	}
	if sr.PermissionMode == agents.ModeBypass && d.mgr.BypassConsent != nil && !d.mgr.BypassConsent(sr.ConfigDir) {
		sr.PermissionMode, got.Asks = "", true
	}
	if agents.IsClaudeModel(m.Model) && !subs.IsProvider(sr.Subscription) {
		sr.Model = m.Model
		if agents.ValidEffort(agents.AgentClaude, m.Effort) {
			sr.Effort = m.Effort
		}
	}
	out := filepath.Join(config, "projects", ingest.ProjectDirName(folder), id+".jsonl")
	err = sessionmove.UnpackTranscript(filepath.Join(dir, api.MoveTalkFile), out,
		sessionmove.Rewrite{FromID: m.Session, ToID: id, FromTop: m.Checkout.Top, ToTop: top, To: folder},
		func(msgs []string) error {
			// Known before the transcript is read: these replies were
			// counted on the computer they were made on.
			return d.store.WithTx(ctx, func(q store.Querier) error { return store.AddTurnsPaidAway(ctx, q, msgs) })
		})
	if err != nil {
		return got, err
	}
	conversation = out
	sr.Resume = id
	// Told at its SessionStart: Claude Code resumes a conversation with the
	// system prompt it began with, so text on its command line is not read.
	d.movedNotes.Store(id, movedNote(m, top, placed.Branch))
	ag, err := d.mgr.Spawn(ctx, sr)
	if err != nil {
		return got, err
	}
	// The project's setup command runs first in that terminal, for minutes
	// maybe: Claude Code has not started until it is over.
	ag.AwaitSetup()
	select {
	case <-ag.Done():
		why := "Claude Code closed as soon as it started"
		if rep, ok := d.mgr.Exit(ag.SessionID); ok {
			if l := lastWords(rep.Tail); l != "" {
				why += ": " + l
			}
		}
		return got, errors.New(why)
	case <-time.After(moveSettle):
	}
	got.SessionID, got.Cwd, got.Branch, got.Renamed = ag.SessionID, ag.Cwd, placed.Branch, placed.Renamed
	return got, nil
}

// forgetFailedMove takes out the row of a session that did not start here: it
// has no conversation, and the one it came from goes on where it was.
func (d *Daemon) forgetFailedMove(ctx context.Context, id string) {
	ctx = context.WithoutCancel(ctx)
	err := d.store.WithTx(ctx, func(q store.Querier) error {
		rows, err := store.FindRemovalCandidates(ctx, q, []string{id}, "")
		if err != nil {
			return err
		}
		for _, c := range rows {
			if _, err := store.RemoveSession(ctx, q, c, time.Local, time.Now().UnixMilli()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		d.log.Warn("a session that did not arrive is still listed", "component", "move", "session", id, "err", err)
	}
}

// lastWords is the last line of a terminal's text, clipped.
func lastWords(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	l := []rune(strings.TrimSpace(ls[len(ls)-1]))
	if len(l) > 200 {
		l = append(l[:200], '…')
	}
	return string(l)
}

// takeMovedNote is what a session moved here is told at its start, once; ""
// for every other.
func (d *Daemon) takeMovedNote(id string) string {
	if v, ok := d.movedNotes.LoadAndDelete(id); ok {
		return v.(string)
	}
	return ""
}

// movedNote tells the agent what changed around it: its history is full of
// the other computer's paths.
func movedNote(m api.MoveManifest, top, branch string) string {
	from := oneLine(m.Computer)
	if from == "" {
		from = "another computer"
	}
	return fmt.Sprintf("Caprock moved this conversation here from another of the user's computers (%s). Everything before this start happened there. "+
		"The repository checkout that was %s is now %s, a git worktree on branch %s: use the new path wherever the history names the old one. "+
		"Commits and uncommitted changes in that checkout came along. Files git ignores (such as .env, installed dependencies and build output) did not, unless this computer had its own; neither did anything outside the checkout, nor any process that ran there.",
		from, oneLine(m.Checkout.Top), top, branch)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
