package daemon

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/alerts"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/store"
)

// A held automatic move (ADR-090 amended 2026-12-02): the move at the limit,
// or the return after the reset, of a session that runs background work the
// move would stop. Held in memory only: after a restart the watcher reads
// the limit or the stored return again and holds it again.

// Why a move is held.
const (
	moveForLimit  = "limit"  // the session's sign-in hit its limit
	moveForReturn = "return" // the sign-in it left has reset
)

// bgCounts is a session's background work by kind, as the app counts it
// (api backgroundCounts, ui lib/cockpit.ts backgroundCounts).
type bgCounts struct{ agents, shells, monitors int }

func (c bgCounts) total() int { return c.agents + c.shells + c.monitors }

// String is "1 monitor, 2 shells": the kinds that are not zero.
func (c bgCounts) String() string {
	var parts []string
	add := func(n int, one string) {
		if n > 0 {
			parts = append(parts, plural(n, one))
		}
	}
	add(c.agents, "agent")
	add(c.shells, "shell")
	add(c.monitors, "monitor")
	return strings.Join(parts, ", ")
}

// pendingMove is one held move.
type pendingMove struct {
	reason  string // moveForLimit or moveForReturn
	from    string // the sign-in the session runs on, in continue-on's terms
	target  string // where it would go: the first fallback, or the return's
	limitAt int64  // the limit (LimitHit.At) a moveForLimit is for
	bg      bgCounts
	since   int64 // when it was first held (unix ms)
	waiting bool  // the user chose Wait
}

// backgroundOf counts the background work a session runs now: the subagents
// working in it and the commands and watches its main thread started that
// have not ended (store.BackgroundWork) — what the app shows. ok is false
// when it could not be read.
func (d *Daemon) backgroundOf(ctx context.Context, id string, now time.Time) (bgCounts, bool) {
	db := d.store.DB()
	tasks, err := store.BackgroundWork(ctx, db, id, now.UnixMilli())
	if err != nil {
		d.log.Warn("could not read a session's background work", "component", "continue-on", "session", id, "err", err)
		return bgCounts{}, false
	}
	live, err := store.LiveSubagentIDs(ctx, db, id, now.Add(-store.LiveSubagentWindow).UnixMilli(), store.BackgroundAgentIDs(tasks))
	if err != nil {
		d.log.Warn("could not read a session's subagents", "component", "continue-on", "session", id, "err", err)
		return bgCounts{}, false
	}
	seen := make(map[string]bool, len(live))
	for _, a := range live {
		seen[a] = true
	}
	c := bgCounts{agents: len(live)}
	for _, t := range tasks {
		switch t.Kind {
		case store.BackgroundAgent:
			if !seen[t.ID] {
				c.agents++
			}
		case store.BackgroundShell:
			c.shells++
		case store.BackgroundMonitor:
			c.monitors++
		}
	}
	return c, true
}

// holdMove records a held move, or updates the counts of one already held;
// a new one is announced (a notify frame) and its row sent again so the app
// shows the warning.
func (d *Daemon) holdMove(ctx context.Context, id string, p pendingMove) {
	w := &d.limits
	w.mu.Lock()
	w.init()
	old, had := w.pending[id]
	if had && old.reason == p.reason && old.target == p.target {
		p.since, p.waiting = old.since, old.waiting
	} else {
		had = false
	}
	w.pending[id] = p
	w.mu.Unlock()
	if had && old.bg == p.bg {
		return
	}
	if !had {
		d.log.Info("a move is held: the session runs background work", "component", "continue-on", "session", id, "reason", p.reason, "target", p.target, "work", p.bg.String())
		d.announceHeldMove(ctx, id, p)
	}
	d.publishSessionRow(ctx, id)
}

// dropPending forgets a held move for id, if there is one.
func (d *Daemon) dropPending(ctx context.Context, id string) {
	w := &d.limits
	w.mu.Lock()
	_, had := w.pending[id]
	delete(w.pending, id)
	w.mu.Unlock()
	if had {
		d.publishSessionRow(ctx, id)
	}
}

// heldLimitMoves makes each held move at a limit whose background work has
// ended and whose session is between turns, and drops the ones with nothing
// left to do: the session gone, its limit cleared or a new one, or the
// automatic move switched off. Held returns are dueReturns'.
func (d *Daemon) heldLimitMoves(ctx context.Context, cfg config.Config, auto bool, now time.Time) {
	w := &d.limits
	w.mu.Lock()
	w.init()
	held := map[string]pendingMove{}
	for id, p := range w.pending {
		if p.reason == moveForLimit {
			held[id] = p
		}
	}
	w.mu.Unlock()
	for id, p := range held {
		s, err := store.GetSession(ctx, d.store.DB(), id)
		_, running := d.mgr.Get(id)
		if err != nil || !running || !auto || s.LimitHit == nil || s.LimitHit.At != p.limitAt {
			d.dropPending(ctx, id)
			continue
		}
		bg, ok := d.backgroundOf(ctx, id, now)
		if !ok {
			continue
		}
		if bg.total() > 0 {
			p.bg = bg
			d.holdMove(ctx, id, p)
			continue
		}
		if d.midTurn(ctx, id, now) {
			continue
		}
		d.dropPending(ctx, id)
		if _, err := d.moveToFallback(ctx, cfg, s); err != nil {
			d.log.Info("a held move found no fallback", "component", "continue-on", "session", id, "why", err)
		}
	}
}

// pendingView is a held move as the API shows it.
func (d *Daemon) pendingView(p pendingMove) api.PendingMove {
	return api.PendingMove{
		Reason: p.reason, From: p.from, FromLabel: d.targetLabel(p.from), Target: p.target, TargetLabel: d.targetLabel(p.target),
		Agents: p.bg.agents, Shells: p.bg.shells, Monitors: p.bg.monitors, Since: p.since, Waiting: p.waiting,
	}
}

// PendingMove is api.PendingMover: the held move of a session, if any.
func (a *agentAdapter) PendingMove(id string) (api.PendingMove, bool) {
	w := &a.d.limits
	w.mu.Lock()
	p, ok := w.pending[id]
	w.mu.Unlock()
	if !ok {
		return api.PendingMove{}, false
	}
	return a.d.pendingView(p), true
}

// ResolvePendingMove is api.PendingMover: "now" makes the held move at once
// (its background work stops with the original's process); "wait" leaves it
// to the daemon, which makes it once that work has ended.
func (a *agentAdapter) ResolvePendingMove(ctx context.Context, id, action string) (api.PendingMoveResult, error) {
	d := a.d
	w := &d.limits
	w.mu.Lock()
	p, ok := w.pending[id]
	if ok && action == api.PendingWait {
		p.waiting = true
		w.pending[id] = p
	}
	w.mu.Unlock()
	if !ok {
		return api.PendingMoveResult{}, api.ErrNoPendingMove
	}
	switch action {
	case api.PendingWait:
		d.publishSessionRow(ctx, id)
		v := d.pendingView(p)
		return api.PendingMoveResult{Pending: &v}, nil
	case api.PendingNow:
	default:
		return api.PendingMoveResult{}, api.ContinueRefusal{Msg: `say what: {"action": "now" | "wait"}`}
	}
	var res api.ContinueOnResult
	var err error
	if p.reason == moveForReturn {
		res, err = d.moveBack(ctx, id, p.target)
	} else {
		s, gerr := store.GetSession(ctx, d.store.DB(), id)
		if gerr != nil {
			return api.PendingMoveResult{}, gerr
		}
		res, err = d.moveToFallback(ctx, d.config(), s)
	}
	if err != nil {
		return api.PendingMoveResult{}, err
	}
	d.dropPending(ctx, id)
	return api.PendingMoveResult{Moved: &res}, nil
}

// heldMoveLine is the warning a held move reads as, the limit strip's own
// words: "Dspv hit its limit. Moving to Zen would stop: 1 monitor, 2 shells."
func heldMoveLine(reason, fromLabel, targetLabel string, bg bgCounts) string {
	if reason == moveForReturn {
		return fmt.Sprintf("%s's limit reset. Moving back would stop: %s.", targetLabel, bg)
	}
	return fmt.Sprintf("%s hit its limit. Moving to %s would stop: %s.", fromLabel, targetLabel, bg)
}

// announceHeldMove puts a held move on /v1/live as a notify frame, which the
// desktop app shows as an OS notification; the session's limit strip has
// the buttons.
func (d *Daemon) announceHeldMove(ctx context.Context, id string, p pendingMove) {
	if d.bus == nil {
		return
	}
	project := ""
	if s, err := store.GetSession(ctx, d.store.DB(), id); err == nil {
		project = s.Project
	}
	title := "Not moved yet: background work is running"
	if project != "" {
		title += " · " + project
	}
	n := alerts.Notification{
		ID: fmt.Sprintf("move-held-%s-%d", id, p.since), Kind: "move", SessionID: id, Project: project, Title: title,
		Body: heldMoveLine(p.reason, d.targetLabel(p.from), d.targetLabel(p.target), p.bg) +
			"\nIt moves once that work ends; Move now is in the session.",
	}
	d.bus.Publish(bus.Frame{Type: bus.FrameNotify, Data: n})
}
