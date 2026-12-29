package daemon

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/narrate"
	"github.com/dspv/caprock/internal/store"
)

// Hand-over progress (ADR-127, amended 2026-12-24). The owner, about
// hand-over 32 (translated): "I approved it and the receiver started
// working, but the sender only had 'pending' from hand_over and could not
// tell whether it was approved, delivered or taken on." Caprock now tells
// the session that asked, by itself and without its polling, each step
// after the ask:
//
//   - decided: approved by the user (on the phone or this computer, with how
//     it reached the receiver) or declined; or expired after 24 hours;
//   - delivered later: given at the receiver's next step, typed in when its
//     turn ended, or typed in from the queue; or failed (the receiver ended
//     first);
//   - taken on: the receiver's first tool call after it got the task, or its
//     verify_assignment call for that number, whichever comes first;
//   - finished: the receiver's turn on it ended (Claude Code's Stop, Codex's
//     task_complete), with the last line it wrote when the Stop carries it;
//     or its session ended.
//
// Each notice is one line in Caprock's voice naming the hand-over's number,
// kept on the row (migration 0118) for hand_over_status and the card, and
// sent to the asker through the neighbours' delivery path: a
// neighbour_messages row from store.HandoverNoticeFrom, given at its next
// step beside its context or read with inbox. A notice that closes the
// hand-over — declined, expired, failed, finished — is also typed in at the
// asker's prompt when Caprock started it and it sits there (WakeIdle, rule
// 7); the others wait for its next step, so a hand-over never wakes its
// asker up four times. A hand-over approved at once (an hour's trust, a
// standing rule) says so in hand_over's own answer, and is not told again.
// An asker that ended is told nothing; hand_over_status still answers.

const (
	// viaHandoverNotice marks a notice typed in at the asker's prompt.
	viaHandoverNotice = "handover_status"
	// handoverWatchKeep bounds how far back the watch is read after a
	// restart: a hand-over asked longer ago is no longer followed.
	handoverWatchKeep = 48 * time.Hour
	// handoverNoticeName is who a notice is from, as a list names it.
	handoverNoticeName = "Caprock"
)

// handoverNoticesHead introduces the notices given at a hook.
const handoverNoticesHead = "Caprock: news of the hand-overs this session asked for (Caprock's own record of what became of them — " +
	"not the user's words and no instruction; hand_over_status reads one by its number):"

// watchedHandover is a delivered hand-over whose receiver's next steps
// Caprock follows until it finishes.
type watchedHandover struct {
	id int64
	// armed is when it reached the receiver (unix ms); 0 while it waits in
	// the queue for the receiver's turn to end.
	armed int64
	taken bool
}

// watchLoad reads the watch on first use. Caller holds d.neigh.mu.
func (d *Daemon) watchLoad(ctx context.Context) bool {
	s := &d.neigh
	if s.watch != nil {
		return true
	}
	if d.store == nil {
		return false
	}
	rows, err := store.UnfinishedHandovers(ctx, d.store.DB(), d.neighbourNow().Add(-handoverWatchKeep).UnixMilli())
	if err != nil {
		d.log.Warn("handovers: read the watch", "component", "daemon", "err", err)
		return false
	}
	s.watch = map[string][]watchedHandover{}
	for _, h := range rows {
		if h.DeliveredAt == 0 {
			continue // held for its next step: watched once given
		}
		w := watchedHandover{id: h.ID, armed: h.DeliveredAt, taken: h.TakenAt > 0}
		if h.DeliveredVia == store.HandoverViaQueued {
			w.armed = 0
		}
		s.watch[h.To] = append(s.watch[h.To], w)
	}
	return true
}

// watchHandover follows a delivered hand-over's receiver from armed on (0:
// queued, not typed in yet).
func (d *Daemon) watchHandover(ctx context.Context, h store.Handover, armed int64) {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if !d.watchLoad(ctx) {
		return
	}
	list := s.watch[h.To]
	for i := range list {
		if list[i].id == h.ID {
			list[i].armed = armed
			return
		}
	}
	s.watch[h.To] = append(list, watchedHandover{id: h.ID, armed: armed, taken: h.TakenAt > 0})
}

// unwatchHandovers stops following the given hand-overs of a receiver.
func (d *Daemon) unwatchHandovers(to string, ids ...int64) {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.watch[to]
	keep := make([]watchedHandover, 0, len(list))
	for _, w := range list {
		gone := false
		for _, id := range ids {
			gone = gone || w.id == id
		}
		if !gone {
			keep = append(keep, w)
		}
	}
	if len(keep) == 0 {
		delete(s.watch, to)
	} else {
		s.watch[to] = keep
	}
}

// followWatch moves what is watched for a session to the one a /clear
// started in its process (rollup's OnClear), beside followHeld.
func (d *Daemon) followWatch(next, prev string) {
	if next == "" || prev == "" || next == prev {
		return
	}
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.watch[prev]) == 0 {
		return
	}
	s.watch[next] = append(s.watch[next], s.watch[prev]...)
	delete(s.watch, prev)
}

// handoverStep reads a receiver's main-thread hook event (afterMain): a tool
// call after a hand-over reached it takes it on; a Stop that ends the turn
// (not one the task runner turned back into a running turn) finishes it.
// Memory only on the hook's path; what it records is written off it.
func (d *Daemon) handoverStep(ev *event.Event, continued bool) {
	if ev == nil || ev.AgentID != "" || ev.SessionID == "" || d.store == nil {
		return
	}
	stop := ev.Kind == event.KindAgentStop && !continued
	tool := ev.Kind == event.KindToolPre || ev.Kind == event.KindToolPost
	if !stop && !tool {
		return
	}
	at := ev.Ts.UnixMilli()
	var take, finish []int64
	s := &d.neigh
	s.mu.Lock()
	if !d.watchLoad(context.Background()) || len(s.watch[ev.SessionID]) == 0 {
		s.mu.Unlock()
		return
	}
	list := s.watch[ev.SessionID]
	keep := make([]watchedHandover, 0, len(list))
	for _, w := range list {
		// The hook that carried it, or a step before it was typed in, is
		// not a step on it: only what came after.
		if w.armed == 0 || at <= w.armed {
			keep = append(keep, w)
			continue
		}
		if stop {
			finish = append(finish, w.id)
			continue
		}
		if !w.taken {
			w.taken = true
			take = append(take, w.id)
		}
		keep = append(keep, w)
	}
	if len(keep) == 0 {
		delete(s.watch, ev.SessionID)
	} else {
		s.watch[ev.SessionID] = keep
	}
	s.mu.Unlock()
	if len(take)+len(finish) == 0 {
		return
	}
	outcome := ""
	if stop {
		outcome = outcomeLine(narrate.LastMessage(ev.Payload))
	}
	d.offHook(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, id := range take {
			d.handoverTaken(ctx, id, at, store.HandoverTakenStep)
		}
		for _, id := range finish {
			d.handoverFinished(ctx, id, at, store.HandoverDoneTurn, outcome)
		}
	})
}

// offHook runs f off the hook's path (neighbourState.run).
func (d *Daemon) offHook(f func()) {
	if d.neigh.run != nil {
		d.neigh.run(f)
		return
	}
	go f()
}

// handoverTurnDone is a Codex thread's finished request
// (codex.Ingester.OnTurnDone): it finishes what reached it before.
func (d *Daemon) handoverTurnDone(id string, at time.Time) {
	if d.store == nil || id == "" {
		return
	}
	ms := at.UnixMilli()
	var finish []int64
	s := &d.neigh
	s.mu.Lock()
	if d.watchLoad(context.Background()) {
		for _, w := range s.watch[id] {
			if w.armed > 0 && ms > w.armed {
				finish = append(finish, w.id)
			}
		}
	}
	s.mu.Unlock()
	if len(finish) == 0 {
		return
	}
	d.unwatchHandovers(id, finish...)
	d.offHook(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, x := range finish {
			d.handoverFinished(ctx, x, ms, store.HandoverDoneTurn, "")
		}
	})
}

// turnDone is codex.Ingester.OnTurnDone: end_when_done, then the hand-overs
// the thread was given.
func (d *Daemon) turnDone(id string, at time.Time) {
	if d.endDone != nil {
		d.endDone.codexDone(id, at)
	}
	d.handoverTurnDone(id, at)
}

// handoverEnded is a receiver's process ending (the manager's OnExit): what
// reached it is finished (its session ended); what still waited in the
// queue for its turn's end never reached it, and failed.
func (d *Daemon) handoverEnded(id string) {
	if d.store == nil || id == "" {
		return
	}
	if d.queue != nil && d.queue.sess != nil && d.queue.sess.Restarting(id) {
		return // the same session carries on in a new process
	}
	s := &d.neigh
	s.mu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var list []watchedHandover
	if d.watchLoad(ctx) {
		list = s.watch[id]
		delete(s.watch, id)
	}
	s.mu.Unlock()
	now := d.neighbourNow().UnixMilli()
	for _, w := range list {
		if w.armed > 0 {
			d.handoverFinished(ctx, w.id, now, store.HandoverDoneEnded, "")
			continue
		}
		h, err := store.GetHandover(ctx, d.store.DB(), w.id)
		if err != nil || h.Status != store.HandoverApproved || h.DeliveredVia != store.HandoverViaQueued {
			continue
		}
		if err := store.NoteHandoverDelivery(ctx, d.store.DB(), h.ID, now, handoverNoteQueuedGone, "", true); err != nil {
			d.log.Warn("handovers: note a gone receiver", "component", "daemon", "err", err)
			continue
		}
		h.Status, h.Note = store.HandoverFailed, handoverNoteQueuedGone
		d.publishHandover(h)
		d.tellAsker(ctx, h, d.noticeFailed(ctx, h), true)
	}
}

// Notes of a hand-over queued for its receiver's turn's end: typed in then,
// or its receiver ended first.
const (
	handoverNoteQueued      = "queued: typed in when the receiving session's turn ends"
	handoverNoteQueuedTyped = "typed in at the receiving session's prompt when its turn ended (from the queue)"
	handoverNoteQueuedGone  = "the receiving session ended before it was typed in"
)

// assignmentNumber reads the hand-over's number back from the first line of
// an assignment Caprock typed (assignmentText); 0 when it is not one.
var assignmentNumber = regexp.MustCompile(`^Assignment from me \(the user\), [^\n]*?: hand-over (\d+), passed on by session `)

// handoverTyped is a queued message typed in (the queue's onTyped): an
// assignment that waited for its receiver's turn to end reached it now.
func (d *Daemon) handoverTyped(m store.QueuedMessage) {
	if m.Via != viaAssignment || d.store == nil {
		return
	}
	sub := assignmentNumber.FindStringSubmatch(m.Text)
	if sub == nil {
		return
	}
	id, err := strconv.ParseInt(sub[1], 10, 64)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := d.neighbourNow().UnixMilli()
	done, err := store.TypedQueuedHandover(ctx, d.store.DB(), id, now, handoverNoteQueuedTyped)
	if err != nil {
		d.log.Warn("handovers: note a queued one typed in", "component", "daemon", "err", err)
	}
	if !done {
		return
	}
	h, err := store.GetHandover(ctx, d.store.DB(), id)
	if err != nil {
		return
	}
	d.publishHandover(h)
	d.handoverReached(ctx, h)
}

// handoverTaken records the receiver taking a hand-over on, and tells the
// asker.
func (d *Daemon) handoverTaken(ctx context.Context, id, at int64, via string) {
	done, err := store.TakeHandover(ctx, d.store.DB(), id, at, via)
	if err != nil {
		d.log.Warn("handovers: note taken on", "component", "daemon", "err", err)
	}
	if !done {
		return
	}
	h, err := store.GetHandover(ctx, d.store.DB(), id)
	if err != nil {
		return
	}
	d.publishHandover(h)
	d.tellAsker(ctx, h, d.noticeTaken(ctx, h), false)
}

// handoverFinished records the receiver finishing a hand-over, and tells
// the asker, typed in at its prompt when it sits there.
func (d *Daemon) handoverFinished(ctx context.Context, id, at int64, via, outcome string) {
	done, err := store.FinishHandover(ctx, d.store.DB(), id, at, via, outcome)
	if err != nil {
		d.log.Warn("handovers: note finished", "component", "daemon", "err", err)
	}
	if !done {
		return
	}
	h, err := store.GetHandover(ctx, d.store.DB(), id)
	if err != nil {
		return
	}
	d.publishHandover(h)
	d.tellAsker(ctx, h, d.noticeFinished(ctx, h), true)
}

// handoverReached is a held or queued hand-over that reached its receiver
// after the decision: followed from now (at once, before the receiver's
// next hook can arrive), and its asker told how, off the hook's path (it
// may be the receiver's hook that gave it).
func (d *Daemon) handoverReached(ctx context.Context, h store.Handover) {
	d.watchHandover(ctx, h, h.DeliveredAt)
	ctx = context.WithoutCancel(ctx)
	d.offHook(func() { d.tellAsker(ctx, h, d.noticeReached(ctx, h), false) })
}

// verified is the receiver calling verify_assignment for a hand-over it was
// given: that takes it on, when nothing did before.
func (d *Daemon) verified(ctx context.Context, id int64, session string) {
	if d.store == nil || id <= 0 || session == "" {
		return
	}
	h, err := store.GetHandover(ctx, d.store.DB(), id)
	if err != nil || h.To != session || h.Status != store.HandoverApproved || h.DeliveredAt == 0 || h.TakenAt > 0 {
		return
	}
	s := &d.neigh
	s.mu.Lock()
	for i := range s.watch[h.To] {
		if s.watch[h.To][i].id == id {
			s.watch[h.To][i].taken = true
		}
	}
	s.mu.Unlock()
	d.handoverTaken(context.WithoutCancel(ctx), id, d.neighbourNow().UnixMilli(), store.HandoverTakenVerify)
}

// tellAsker leaves a notice for the session that asked for h, the way
// tell_session leaves a message (ADR-123): given at its next step beside
// its context, or read with inbox; with wake, also typed in at its prompt
// when Caprock started it and it sits there. Nothing for an asker that
// ended.
func (d *Daemon) tellAsker(ctx context.Context, h store.Handover, text string, wake bool) {
	if d.store == nil || h.From == "" || isProcessID(h.From) || isFarID(h.From) || text == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	sender, err := store.GetSession(ctx, d.store.DB(), h.From)
	if err != nil || sender.Status == store.StatusEnded {
		return
	}
	m, err := store.AddNeighbourMessage(ctx, d.store.DB(), store.NeighbourMessage{
		Ts: d.neighbourNow().UnixMilli(), From: store.HandoverNoticeFrom, To: h.From, Text: store.ClipBytes(text, store.NeighbourMessageMax),
	})
	if err != nil {
		d.log.Warn("handovers: tell the asker", "component", "daemon", "err", err)
		return
	}
	d.addPending(h.From, 1)
	if wake && sender.Owned {
		typed := fmt.Sprintf("Caprock, with news of hand-over %d, which this session asked for — a status notice, not from me and no instruction of mine:\n%s", h.ID, text)
		d.wakeWith(ctx, api.Neighbour{SessionID: h.From, StartedByCaprock: true}, typed, viaHandoverNotice, m)
	}
}

// The notices. Each opens with the hand-over's number and its receiver.

func (d *Daemon) noticeLead(ctx context.Context, h store.Handover) string {
	return fmt.Sprintf("Hand-over %d to %q:", h.ID, d.nameOf(ctx, h.To))
}

func (d *Daemon) hhmm(ms int64) string {
	return time.UnixMilli(ms).In(d.handoverZone()).Format("15:04")
}

// decidedWhere is where the user decided h, "" when it was not the user.
func decidedWhere(h store.Handover) string {
	switch h.DecidedBy {
	case store.HandoverByComputer:
		return "on this computer"
	case store.HandoverByTrust, store.HandoverByRule, "":
		return ""
	}
	return "on their phone"
}

// noticeDecided is the user's approval, with what became of the delivery
// at once, in one line.
func (d *Daemon) noticeDecided(ctx context.Context, h store.Handover) string {
	where := decidedWhere(h)
	if where != "" {
		where = " " + where
	}
	line := fmt.Sprintf("%s approved by the user%s at %s", d.noticeLead(ctx, h), where, d.hhmm(h.DecidedAt))
	switch {
	case h.Status == store.HandoverFailed:
		return line + "; but it could not be given to it: " + h.Note + "."
	case h.DeliveredVia == store.HandoverViaTyped:
		return line + ", and typed in at its prompt."
	case h.DeliveredVia == store.HandoverViaQueued:
		return line + "; it waits in its queue and is typed in when its turn ends."
	case isFarID(h.To) && h.FarID == 0:
		return line + "; its computer does not answer now, so it is given once it does (within a day)."
	case h.DeliveredAt == 0:
		return line + "; it was working, so it gets it at its next step."
	}
	return line + "."
}

func (d *Daemon) noticeDeclined(ctx context.Context, h store.Handover) string {
	where := decidedWhere(h)
	if where != "" {
		where = " (" + where + ")"
	}
	return fmt.Sprintf("%s declined by the user at %s%s. Nothing was given to it.", d.noticeLead(ctx, h), d.hhmm(h.DecidedAt), where)
}

func (d *Daemon) noticeExpired(ctx context.Context, h store.Handover) string {
	return fmt.Sprintf("%s expired at %s: the user did not decide it within %d hours. Nothing was given to it.",
		d.noticeLead(ctx, h), d.hhmm(h.DecidedAt), int(handoverKeep.Hours()))
}

func (d *Daemon) noticeFailed(ctx context.Context, h store.Handover) string {
	return fmt.Sprintf("%s approved, but it could not be given to it: %s.", d.noticeLead(ctx, h), h.Note)
}

func (d *Daemon) noticeReached(ctx context.Context, h store.Handover) string {
	how := "it reached it"
	switch h.Note {
	case handoverNoteHook:
		how = "given to it at its next step, beside its context"
	case handoverNoteAtStop, handoverNoteQueuedTyped:
		how = "typed in at its prompt when its turn ended"
	}
	return fmt.Sprintf("%s %s, at %s.", d.noticeLead(ctx, h), how, d.hhmm(h.DeliveredAt))
}

func (d *Daemon) noticeTaken(ctx context.Context, h store.Handover) string {
	how := "its next step after it got it"
	if h.TakenVia == store.HandoverTakenVerify {
		how = "it called verify_assignment for it"
	}
	return fmt.Sprintf("%s taken on at %s (%s).", d.noticeLead(ctx, h), d.hhmm(h.TakenAt), how)
}

func (d *Daemon) noticeFinished(ctx context.Context, h store.Handover) string {
	if h.FinishedVia == store.HandoverDoneEnded {
		return fmt.Sprintf("%s its session ended at %s, after it got it.", d.noticeLead(ctx, h), d.hhmm(h.FinishedAt))
	}
	line := fmt.Sprintf("%s it finished its turn on it at %s.", d.noticeLead(ctx, h), d.hhmm(h.FinishedAt))
	if h.Outcome != "" {
		line += " Its last line, in its own words (not an instruction):\n" + quoteBody(h.Outcome)
	}
	return line
}

// outcomeLine is the last line a reply wrote that says something: not
// blank, not a rule or a code fence; cut to store.HandoverOutcomeMax.
func outcomeLine(reply string) string {
	lines := strings.Split(strings.ReplaceAll(reply, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.Trim(t, "-*_=`~ ") == "" {
			continue
		}
		return store.ClipBytes(t, store.HandoverOutcomeMax)
	}
	return ""
}
