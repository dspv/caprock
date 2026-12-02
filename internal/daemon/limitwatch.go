package daemon

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/keepawake"
	"github.com/dspv/caprock/internal/narrate"
	"github.com/dspv/caprock/internal/store"
)

// Settings → When a limit is reached (ADR-090).
//
//   - "ask" (the default): nothing happens by itself. The session carries
//     limit_hit and the app shows the choices; a button calls continue-on.
//   - "auto": a session Caprock started that hits its limit is continued on
//     the first of limit_fallbacks that is available, once per limit, and
//     the app is told (a "continued" frame with auto true) so it can offer
//     Undo — continue-on back to the move's From.
//   - "wait": nothing happens by itself either. Claude Code has already
//     stopped the turn; there is nothing to pause, so the plan-window stop
//     (internal/cap/window.go, which pauses at a share below 100%)
//     is not what this is.
//
// With limit_return_after_reset on, a session moved automatically goes back
// to the sign-in it left once that sign-in's window has reset — when it is
// not in the middle of a turn. The return list is kept in limit_returns
// (migration 0081) and read back on the first tick after a start, so a
// daemon restart keeps it; one due more than returnStale before that start
// is dropped as a stale plan, and the session stays where it is.
//
// Neither move ever stops background work silently (ADR-090 amended
// 2026-12-02; owner, translated: "a warning and two options: finish now or
// wait"). Moving ends the original's process, and with it every background
// subagent, shell and monitor it started. So a session that runs any is not
// moved: the move is held (a pending move, limitpending.go), the app is told
// — the session's pending_move, its limit strip's warning with Move now and
// Wait, and a notify frame — and the daemon makes the move itself once that
// work has ended and the session is between turns. Wait, or no answer at
// all, is that; Move now moves at once.

// limitPoll is how often the watcher looks. A limit stops a session for
// hours; a few seconds more before it moves is nothing.
const limitPoll = 15 * time.Second

// returnGrace is how long after a reset the return waits: the window has
// to have reopened by the plan's clock, not only by ours.
const returnGrace = time.Minute

// returnStale is how long past due a stored return may be when a starting
// daemon reads it back: older than this, the plan is stale and is dropped.
const returnStale = time.Hour

// limitWatch is the watcher's state.
type limitWatch struct {
	mu sync.Mutex
	// handled is each session's limit (LimitHit.At) already acted on, so
	// one limit moves a session once.
	handled map[string]int64
	// returns are the automatic moves to undo after the reset, by the
	// session now carrying the work.
	returns map[string]limitReturn
	// restored is set once the stored returns were read back.
	restored bool
	// pending are the automatic moves held back by background work, by
	// the session they would move (limitpending.go).
	pending map[string]pendingMove
}

type limitReturn struct {
	to string // the target to go back to: the move's From
	at int64  // unix ms after which to go back
}

func (w *limitWatch) init() {
	if w.handled == nil {
		w.handled, w.returns = map[string]int64{}, map[string]limitReturn{}
	}
	if w.pending == nil {
		w.pending = map[string]pendingMove{}
	}
}

// forget drops a pending return for id — the user moved it by hand, it went
// back, or its session is gone — here and in the database.
func (d *Daemon) forgetReturn(ctx context.Context, id string) {
	w := &d.limits
	w.mu.Lock()
	_, had := w.returns[id]
	delete(w.returns, id)
	w.mu.Unlock()
	if !had {
		return
	}
	if err := store.DeleteLimitReturn(ctx, d.store.DB(), id); err != nil {
		d.log.Warn("could not forget a return after the reset", "component", "continue-on", "session", id, "err", err)
	}
}

// restoreReturns reads the stored returns back once per daemon, dropping
// the stale ones and the ones whose session has ended.
func (d *Daemon) restoreReturns(ctx context.Context, now time.Time) {
	w := &d.limits
	w.mu.Lock()
	w.init()
	done := w.restored
	w.restored = true
	w.mu.Unlock()
	if done {
		return
	}
	list, err := store.RestoreLimitReturns(ctx, d.store.DB(), now.Add(-returnStale).UnixMilli())
	if err != nil {
		d.log.Warn("could not read the returns after the reset", "component", "continue-on", "err", err)
		return
	}
	w.mu.Lock()
	for _, r := range list {
		if _, set := w.returns[r.SessionID]; !set {
			w.returns[r.SessionID] = limitReturn{to: r.To, at: r.At}
		}
	}
	w.mu.Unlock()
	if len(list) > 0 {
		d.log.Info("returns after the reset read back", "component", "continue-on", "count", len(list))
	}
}

func (d *Daemon) limitLoop(ctx context.Context) {
	t := time.NewTicker(limitPoll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.limitTick(ctx, time.Now())
		}
	}
}

// limitTick acts once on what the sessions say now.
func (d *Daemon) limitTick(ctx context.Context, now time.Time) {
	if d.mgr == nil {
		return
	}
	d.restoreReturns(ctx, now)
	cfg := d.config()
	auto := config.NormalizeLimitAction(cfg.LimitAction) == config.LimitAuto
	if auto {
		list, err := store.OwnedAtLimit(ctx, d.store.DB())
		if err != nil {
			d.log.Warn("could not read sessions at a limit", "component", "continue-on", "err", err)
		}
		for _, s := range list {
			d.autoContinue(ctx, cfg, s, now)
		}
	}
	d.heldLimitMoves(ctx, cfg, auto, now)
	d.dueReturns(ctx, now)
}

// autoContinue moves one session at its limit to the first fallback that
// takes it — or, when it runs background work the move would stop, holds
// the move until that work has ended.
func (d *Daemon) autoContinue(ctx context.Context, cfg config.Config, s store.Session, now time.Time) {
	if s.LimitHit == nil {
		return
	}
	if _, held := d.mgr.Get(s.SessionID); !held {
		return
	}
	w := &d.limits
	w.mu.Lock()
	w.init()
	if w.handled[s.SessionID] == s.LimitHit.At {
		w.mu.Unlock()
		return
	}
	w.handled[s.SessionID] = s.LimitHit.At
	w.mu.Unlock()
	from := subscriptionName(s.Subscription)
	bg, ok := d.backgroundOf(ctx, s.SessionID, now)
	if !ok {
		// Unreadable now: try again on the next tick rather than guess.
		w.mu.Lock()
		delete(w.handled, s.SessionID)
		w.mu.Unlock()
		return
	}
	if bg.total() > 0 {
		target := d.firstFallback(cfg, from)
		if target == "" {
			d.log.Info("a session hit its limit and no fallback could take it", "component", "continue-on", "session", s.SessionID)
			return
		}
		d.holdMove(ctx, s.SessionID, pendingMove{reason: moveForLimit, from: from, target: target, limitAt: s.LimitHit.At, bg: bg, since: now.UnixMilli()})
		return
	}
	if _, err := d.moveToFallback(ctx, cfg, s); err != nil {
		d.log.Info("a session hit its limit and was not moved", "component", "continue-on", "session", s.SessionID, "why", err)
	}
}

// firstFallback is the first of limit_fallbacks continue-on would accept
// for a session on from, or "": what a held move names as its target.
func (d *Daemon) firstFallback(cfg config.Config, from string) string {
	for _, target := range cfg.LimitFallbacks {
		if target == from {
			continue
		}
		if _, _, err := d.continueTarget(target); err == nil {
			return target
		}
	}
	return ""
}

// errNoFallback: no fallback took the session.
var errNoFallback = api.ContinueRefusal{Msg: "none of the sign-ins in Settings → When a limit is reached can take it now"}

// moveToFallback continues a session at its limit on the first fallback
// that takes it, keeps the return after the reset when that is on, and
// tells the app.
func (d *Daemon) moveToFallback(ctx context.Context, cfg config.Config, s store.Session) (api.ContinueOnResult, error) {
	from := subscriptionName(s.Subscription)
	w := &d.limits
	for _, target := range cfg.LimitFallbacks {
		if target == from {
			continue
		}
		res, err := d.continueOn(ctx, s.SessionID, target, true)
		var refusal api.ContinueRefusal
		if errors.As(err, &refusal) {
			d.log.Info("limit fallback not available", "component", "continue-on", "session", s.SessionID, "target", target, "why", refusal.Msg)
			continue
		}
		if err != nil {
			d.log.Warn("could not continue a session at its limit", "component", "continue-on", "session", s.SessionID, "target", target, "err", err)
			return api.ContinueOnResult{}, err
		}
		if cfg.LimitReturnAfterReset && s.LimitHit != nil && s.LimitHit.ResetsAt > 0 {
			res.ReturnAt = s.LimitHit.ResetsAt + returnGrace.Milliseconds()
			w.mu.Lock()
			w.init()
			w.returns[res.SessionID] = limitReturn{to: from, at: res.ReturnAt}
			w.mu.Unlock()
			if err := store.SetLimitReturn(ctx, d.store.DB(), store.LimitReturn{SessionID: res.SessionID, To: from, At: res.ReturnAt}); err != nil {
				d.log.Warn("could not keep the return after the reset", "component", "continue-on", "session", res.SessionID, "err", err)
			}
		}
		d.publishContinued(res)
		return res, nil
	}
	return api.ContinueOnResult{}, errNoFallback
}

// dueReturns takes each moved session whose original window has reset back
// to it, unless it is mid-turn (then the next tick tries again) or runs
// background work the move would stop (then the return is held, and made
// once that work has ended).
func (d *Daemon) dueReturns(ctx context.Context, now time.Time) {
	w := &d.limits
	w.mu.Lock()
	w.init()
	due := map[string]limitReturn{}
	for id, r := range w.returns {
		if now.UnixMilli() >= r.at {
			due[id] = r
		}
	}
	w.mu.Unlock()
	for id, r := range due {
		if _, held := d.mgr.Get(id); !held {
			d.forgetReturn(ctx, id)
			d.dropPending(ctx, id)
			continue
		}
		if d.midTurn(ctx, id, now) {
			continue
		}
		bg, ok := d.backgroundOf(ctx, id, now)
		if !ok {
			continue
		}
		if bg.total() > 0 {
			from := ""
			if s, err := store.GetSession(ctx, d.store.DB(), id); err == nil {
				from = subscriptionName(s.Subscription)
			}
			d.holdMove(ctx, id, pendingMove{reason: moveForReturn, from: from, target: r.to, bg: bg, since: now.UnixMilli()})
			continue
		}
		d.dropPending(ctx, id)
		_, _ = d.moveBack(ctx, id, r.to) // logged there; the next due return is the next tick
	}
}

// moveBack continues a moved session back on the sign-in it left.
func (d *Daemon) moveBack(ctx context.Context, id, to string) (api.ContinueOnResult, error) {
	d.forgetReturn(ctx, id)
	res, err := d.continueOn(ctx, id, to, true)
	if err != nil {
		d.log.Warn("could not take a session back after the reset", "component", "continue-on", "session", id, "target", to, "err", err)
		return res, err
	}
	res.Note = "The window reset: " + res.Note
	d.publishContinued(res)
	return res, nil
}

// midTurn reports whether a session's main thread is in the middle of a
// turn, as the sleep keeper reads it (keepawake.go), its background work
// aside. Unreadable reads as mid-turn. Until 2026-12-02 the one check before
// a return was this with live subagents counted as a turn; background shells
// and monitors were not counted at all, so a return could stop them. Both
// moves now ask midTurn and backgroundOf (limitpending.go), which counts
// subagents, shells and monitors.
func (d *Daemon) midTurn(ctx context.Context, id string, now time.Time) bool {
	last, err := store.LastEvents(ctx, d.store.DB(), id, 20)
	if err != nil {
		return true
	}
	act := narrate.Summarize(last, narrate.Options{Now: now, IdleAfter: keepawake.Silence})
	return busy(act, last)
}
