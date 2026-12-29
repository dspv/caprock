package daemon

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// Hand-overs at the receiver's next step (ADR-127, amended 2026-12-12). The
// owner, 2026-12-12 (translated): "make agent-to-agent correspondence not
// land in the queue so disgustingly; it should just go in right away." An
// approved hand-over for a Claude Code session that is working no longer
// waits in the typed queue (ADR-053) for its turn to end: it is held here
// and given to the session at its next hook — a prompt, a main-thread tool
// call, a SessionStart — as additionalContext, the way a neighbour's note
// is (ADR-123). A receiver at its prompt is typed into at once, as before,
// and one whose turn ends before its next step is typed into then. An agent
// that takes no context at its hooks (Codex and the rest) keeps the queue.
// What the user types or sends is the user's own turn and keeps the queue.
//
// The hold lives in memory, read whole from the database on first use: an
// approved hand-over whose delivered_at is still 0 is one waiting for its
// receiver. A hook with nothing held asks the database nothing.

// heldHandover is an approved hand-over waiting for its receiver's next step.
type heldHandover struct{ id int64 }

// Notes a held hand-over carries in handovers.note.
const (
	handoverNoteHeld   = "waiting for the receiving session's next step: it gets it at its next prompt or tool call, or typed in when its turn ends"
	handoverNoteHook   = "given to the receiving session at its next step, beside its context (not typed in)"
	handoverNoteAtStop = "typed in at the receiving session's prompt when its turn ended"
	handoverNoteGone   = "the receiving session ended before its next step"
)

// heldLoad reads the held hand-overs on first use. Caller holds d.neigh.mu.
func (d *Daemon) heldLoad(ctx context.Context) bool {
	s := &d.neigh
	if s.held != nil {
		return true
	}
	if d.store == nil {
		return false
	}
	rows, err := store.ListHandovers(ctx, d.store.DB(), handoverListMax, store.HandoverApproved)
	if err != nil {
		d.log.Warn("handovers: read held", "component", "daemon", "err", err)
		return false
	}
	s.held = map[string][]heldHandover{}
	for i := len(rows) - 1; i >= 0; i-- { // oldest first
		if h := rows[i]; h.DeliveredAt == 0 {
			s.held[h.To] = append(s.held[h.To], heldHandover{id: h.ID})
		}
	}
	return true
}

// holdHandover keeps an approved hand-over for its receiver's next step.
func (d *Daemon) holdHandover(ctx context.Context, to string, id int64) {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if !d.heldLoad(ctx) {
		return
	}
	for _, x := range s.held[to] {
		if x.id == id {
			return // the first read found it already
		}
	}
	s.held[to] = append(s.held[to], heldHandover{id: id})
}

// heldFor says whether any hand-over is held for a session, from memory once
// read.
func (d *Daemon) heldFor(ctx context.Context, id string) bool {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	return d.heldLoad(ctx) && len(s.held[id]) > 0
}

// takeHeld removes and returns what is held for a session: every one, or
// the oldest when one is true. Taken under the lock, a hand-over goes to one
// hook only.
func (d *Daemon) takeHeld(ctx context.Context, id string, one bool) []heldHandover {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if !d.heldLoad(ctx) {
		return nil
	}
	list := s.held[id]
	if len(list) == 0 {
		return nil
	}
	if one {
		if len(list) == 1 {
			delete(s.held, id)
		} else {
			s.held[id] = append([]heldHandover(nil), list[1:]...)
		}
		return list[:1:1]
	}
	delete(s.held, id)
	return list
}

// putBackHeld returns hand-overs a hook could not give, ahead of any held
// since.
func (d *Daemon) putBackHeld(id string, list []heldHandover) {
	if len(list) == 0 {
		return
	}
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held == nil {
		return // read whole again on next use
	}
	s.held[id] = append(append([]heldHandover(nil), list...), s.held[id]...)
}

// stillHeld is the stored hand-over when it is still approved and not
// delivered (another path did not give it meanwhile).
func (d *Daemon) stillHeld(ctx context.Context, id int64) (store.Handover, bool) {
	h, err := store.GetHandover(ctx, d.store.DB(), id)
	if err != nil || h.Status != store.HandoverApproved || h.DeliveredAt != 0 {
		return h, false
	}
	return h, true
}

// assignmentTextOf is assignmentText for a stored hand-over, finding the
// trust or the standing rule that approved it.
func (d *Daemon) assignmentTextOf(ctx context.Context, h store.Handover) string {
	trust, rule := d.approvedBy(ctx, h)
	return d.assignmentText(ctx, h, trust, rule)
}

// approvedHow is approvalWords for a stored hand-over.
func (d *Daemon) approvedHow(ctx context.Context, h store.Handover) string {
	trust, rule := d.approvedBy(ctx, h)
	return d.approvalWords(ctx, h, trust, rule)
}

// approvedBy is the trust or the standing rule that approved h, if either did.
func (d *Daemon) approvedBy(ctx context.Context, h store.Handover) (*store.Handover, *store.HandoverRule) {
	var trust *store.Handover
	var rule *store.HandoverRule
	switch {
	case h.DecidedBy == store.HandoverByTrust && h.TrustedBy > 0:
		if t, err := store.GetHandover(ctx, d.store.DB(), h.TrustedBy); err == nil {
			trust = &t
		}
	case h.DecidedBy == store.HandoverByRule && h.RuleID > 0:
		if rules, err := store.ListHandoverRules(ctx, d.store.DB()); err == nil {
			for i := range rules {
				if rules[i].ID == h.RuleID {
					rule = &rules[i]
					break
				}
			}
		}
	}
	return trust, rule
}

// handoverHookHead introduces an assignment given at a hook: Claude Code
// shows it beside the step, not as the user's typed prompt, so it says
// whose it is and how to confirm it.
func handoverHookHead(id int64) string {
	return fmt.Sprintf("Caprock: an assignment the user approved for this session (hand-over %d). It reaches you here, at your next step, "+
		"because you were working; Caprock's verify_assignment tool confirms it by that number. Take it up as the user's own request:", id)
}

// handoverHook is the hand-overs held for a session, as text for its hook,
// within budget bytes (the first always), marked delivered; "" when none
// is held. What does not fit waits for the next hook.
func (d *Daemon) handoverHook(ctx context.Context, id string, budget int) string {
	if d.store == nil || id == "" || !d.heldFor(ctx, id) {
		return ""
	}
	list := d.takeHeld(ctx, id, false)
	var parts []string
	var given []store.Handover
	size := 0
	for i, x := range list {
		if ctx.Err() != nil {
			d.putBackHeld(id, list[i:])
			break
		}
		h, ok := d.stillHeld(ctx, x.id)
		if !ok {
			continue // given, failed or gone meanwhile
		}
		part := handoverHookHead(h.ID) + "\n" + d.assignmentTextOf(ctx, h)
		if len(parts) > 0 && size+len(part) > budget {
			d.putBackHeld(id, list[i:])
			break
		}
		parts, given = append(parts, part), append(given, h)
		size += len(part)
	}
	if len(parts) == 0 {
		return ""
	}
	wctx := context.WithoutCancel(ctx)
	now := d.neighbourNow().UnixMilli()
	for i := range given {
		h := &given[i]
		if err := store.NoteHandoverDelivery(wctx, d.store.DB(), h.ID, now, handoverNoteHook, store.HandoverViaHook, false); err != nil {
			d.log.Warn("handovers: note hook delivery", "component", "daemon", "err", err)
		}
		h.DeliveredAt, h.Note, h.DeliveredVia = now, handoverNoteHook, store.HandoverViaHook
		d.publishHandover(*h)
		d.handoverReached(wctx, *h)
	}
	return strings.Join(parts, "\n\n")
}

// hookDeliveries is what waits for a session at a hook: the hand-overs held
// for it, then Caprock's news of the hand-overs it asked for, then the
// neighbours' messages (only while neighbours is on), together within the
// messages' budget (a hand-over always goes; what does not fit waits).
func (d *Daemon) hookDeliveries(ctx context.Context, id string, neighbours bool) string {
	text := d.handoverHook(ctx, id, neighbourMessagesMax)
	if left := neighbourMessagesMax - len(text); left > 0 {
		text = joinContext(text, d.deliverMessagesWithin(ctx, id, store.NeighbourViaHook, left, neighbours))
	}
	return text
}

// handoverAfterStop types the oldest hand-over held for a session whose turn
// ended before its next step, once the turn has settled and only if it sits
// at its prompt then (WakeIdle: Caprock's own sessions only, rule 7).
func (d *Daemon) handoverAfterStop(ev *event.Event, continued bool) {
	if ev == nil || ev.Kind != event.KindAgentStop || continued || ev.AgentID != "" || d.store == nil {
		return
	}
	id := ev.SessionID
	if !d.heldFor(context.Background(), id) {
		return
	}
	pause := queueSettle
	if d.queue != nil {
		pause = d.queue.settle
	}
	go func() {
		time.Sleep(pause)
		d.wakeHeld(id)
	}()
}

// wakeHeld types the oldest hand-over held for a session that sits at its
// prompt; one that does not stays held for its next step.
func (d *Daemon) wakeHeld(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	send := d.handoverSend()
	if send == nil {
		return
	}
	list := d.takeHeld(ctx, id, true)
	if len(list) == 0 {
		return
	}
	h, ok := d.stillHeld(ctx, list[0].id)
	if !ok {
		return
	}
	typed, err := send.WakeIdle(ctx, id, d.assignmentTextOf(ctx, h), viaAssignment)
	if err != nil || !typed {
		if err != nil {
			d.log.Warn("handovers: type in at a turn's end", "component", "daemon", "err", err)
		}
		d.putBackHeld(id, list)
		return
	}
	now := d.neighbourNow().UnixMilli()
	if err := store.NoteHandoverDelivery(ctx, d.store.DB(), h.ID, now, handoverNoteAtStop, store.HandoverViaTyped, false); err != nil {
		d.log.Warn("handovers: note delivery", "component", "daemon", "err", err)
	}
	h.DeliveredAt, h.Note, h.DeliveredVia = now, handoverNoteAtStop, store.HandoverViaTyped
	d.publishHandover(h)
	d.handoverReached(ctx, h)
}

// followHeld moves what is held for a session to the one a /clear started
// in its process (rollup's OnClear).
func (d *Daemon) followHeld(next, prev string) {
	if next == "" || prev == "" || next == prev {
		return
	}
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.held[prev]) == 0 {
		return
	}
	s.held[next] = append(s.held[next], s.held[prev]...)
	delete(s.held, prev)
}

// heldGone turns what was held for a session whose process ended to failed,
// and says why: it never reached a step.
func (d *Daemon) heldGone(id string) {
	if d.store == nil {
		return
	}
	if d.queue != nil && d.queue.sess != nil && d.queue.sess.Restarting(id) {
		return // the same session carries on in a new process
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, x := range d.takeHeld(ctx, id, false) {
		h, ok := d.stillHeld(ctx, x.id)
		if !ok {
			continue
		}
		if err := store.NoteHandoverDelivery(ctx, d.store.DB(), h.ID, d.neighbourNow().UnixMilli(), handoverNoteGone, "", true); err != nil {
			d.log.Warn("handovers: note a gone receiver", "component", "daemon", "err", err)
			continue
		}
		h.Status, h.Note = store.HandoverFailed, handoverNoteGone
		d.publishHandover(h)
		d.tellAsker(ctx, h, d.noticeFailed(ctx, h), true)
	}
}
