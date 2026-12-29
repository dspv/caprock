package daemon

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/handover"
	"github.com/dspv/caprock/internal/store"
)

// A hand-over to a session on another of the user's computers (ADR-127,
// amended 2026-12-30). It is asked, shown and decided here, where the asking
// session runs and by the same means as any other: the user's press on this
// computer, their phone's signature, an hour's trust or a standing rule made
// for that very pair or repositories. Only what is approved is sent. The other
// computer keeps a hand-over of its own with a number of its own, so
// verify_assignment there confirms it, gives it to the session as it gives
// any, and follows it; this one asks it how it went, and tells the asker.
//
// Sent once: the other computer knows the number it has here, so a repeat
// after a lost answer finds the first. One that is off when the user approves
// gets it when it is back, for farGiveUp.

const (
	// farGiveUp is how long an approved hand-over waits for its computer.
	farGiveUp = 24 * time.Hour
	// farTick is how often the open ones are looked at; one with no news for
	// farQuiet is asked about every farSlow.
	farTick  = 15 * time.Second
	farQuiet = 10 * time.Minute
	farSlow  = 2 * time.Minute
)

// handoverParty is a hand-over's side as a standing rule names it.
type handoverParty struct{ repo, name string }

// handoverPartyOf is the side id; false when it is gone. A far session's
// repository is named with its computer, so a rule for a repository here
// never covers its copy there.
func (d *Daemon) handoverPartyOf(ctx context.Context, id string) (handoverParty, bool) {
	if isFarID(id) {
		f, ok, err := store.GetFarSession(ctx, d.store.DB(), id)
		if err != nil || !ok {
			return handoverParty{}, false
		}
		p := handoverParty{name: strings.TrimSpace(f.Name)}
		if f.Checkout != "" {
			p.repo = store.FarPrefix + f.Computer + ":" + f.Checkout
		}
		return p, true
	}
	s, err := store.GetSession(ctx, d.store.DB(), id)
	if err != nil {
		return handoverParty{}, false
	}
	return handoverParty{repo: handoverRepoOf(s), name: strings.TrimSpace(d.sessionName(ctx, s))}, true
}

// ruleRepoName is a rule's repository as a list names it, with its computer
// when it is another one.
func (d *Daemon) ruleRepoName(repo string) string {
	computer, checkout, ok := store.SplitFarID(repo)
	if !ok {
		return repoName(repo)
	}
	for _, m := range d.myComputers() {
		if m.ID == computer {
			return farName(repoName(checkout), m.Name)
		}
	}
	return farName(repoName(checkout), "another computer")
}

// giveFarHandover hands an approved hand-over to the computer its receiver
// is on, and notes what became of it. h is brought up to date.
func (d *Daemon) giveFarHandover(ctx context.Context, h *store.Handover, how string) {
	d.neigh.farMu.Lock()
	defer d.neigh.farMu.Unlock()
	d.neigh.farOpen.Store(true)
	if now, err := store.GetHandover(ctx, d.store.DB(), h.ID); err == nil {
		*h = now
	}
	if h.FarID != 0 || h.Status != store.HandoverApproved {
		return
	}
	f := d.farSession(ctx, h.To)
	in := api.FarHandover{ID: h.ID, From: api.FarSender{SessionID: h.From, Name: d.nameOf(ctx, h.From)}, To: f.SessionID, Task: h.Task, Why: h.Why,
		OwnerPrompt: h.OwnerPrompt, DecidedAt: h.DecidedAt, How: how}
	if s, err := store.GetSession(ctx, d.store.DB(), h.From); err == nil {
		in.From = d.farSenderOf(ctx, s)
	}
	cctx, cancel := context.WithTimeout(ctx, farSendWait)
	defer cancel()
	var got api.Handover
	code, why := d.farCall(cctx, f.Computer, http.MethodPost, "/v1/computers/handovers", in, &got)
	if why == "" && got.ID > 0 {
		if err := store.SetHandoverFarID(ctx, d.store.DB(), h.ID, got.ID); err != nil {
			d.log.Warn("handovers: keep the other computer's number", "component", "daemon", "err", err)
		}
		h.FarID = got.ID
		d.applyFar(ctx, h, got)
		return
	}
	note, failed := fmt.Sprintf("waiting for %s to answer: %s", f.ComputerName, why), false
	switch {
	case code >= 400 && code < 500:
		note, failed = f.ComputerName+" did not take it: "+why, true
	case d.neighbourNow().Sub(time.UnixMilli(h.DecidedAt)) > farGiveUp:
		note, failed = f.ComputerName+" did not answer for a day after the user approved it", true
	}
	if err := store.NoteHandoverDelivery(ctx, d.store.DB(), h.ID, 0, note, "", failed); err != nil {
		d.log.Warn("handovers: note delivery", "component", "daemon", "err", err)
	}
	h.Note = note
	if failed {
		h.Status = store.HandoverFailed
	}
	d.publishHandover(*h)
}

// applyFar brings h up to what the other computer says of it.
func (d *Daemon) applyFar(ctx context.Context, h *store.Handover, got api.Handover) {
	db := d.store.DB()
	var err error
	switch {
	case got.Status == store.HandoverFailed:
		err = store.NoteHandoverDelivery(ctx, db, h.ID, 0, got.Note, "", true)
	case got.DeliveredAt != h.DeliveredAt || got.Note != h.Note || got.DeliveredVia != h.DeliveredVia:
		err = store.NoteHandoverDelivery(ctx, db, h.ID, got.DeliveredAt, got.Note, got.DeliveredVia, false)
	}
	if err == nil && got.TakenAt > 0 {
		_, err = store.TakeHandover(ctx, db, h.ID, got.TakenAt, got.TakenVia)
	}
	if err == nil && got.FinishedAt > 0 {
		_, err = store.FinishHandover(ctx, db, h.ID, got.FinishedAt, got.FinishedVia, got.Outcome)
	}
	if err != nil {
		d.log.Warn("handovers: note the other computer's news", "component", "daemon", "err", err)
		return
	}
	if now, err := store.GetHandover(ctx, db, h.ID); err == nil {
		*h = now
	}
	d.publishHandover(*h)
}

// askFarHandover asks how a hand-over given to another computer went, and
// tells its asker the furthest step that is new.
func (d *Daemon) askFarHandover(ctx context.Context, h *store.Handover) {
	computer, _, ok := store.SplitFarID(h.To)
	if !ok || h.FarID == 0 || h.FinishedAt > 0 || h.Status != store.HandoverApproved {
		return
	}
	var got api.Handover
	if _, why := d.farCall(ctx, computer, http.MethodGet, fmt.Sprintf("/v1/computers/handovers/%d", h.FarID), nil, &got); why != "" || got.ID != h.FarID {
		return // asked again at the next round
	}
	d.neigh.farMu.Lock()
	defer d.neigh.farMu.Unlock()
	was, err := store.GetHandover(ctx, d.store.DB(), h.ID)
	if err != nil {
		return
	}
	*h = was
	if got.Status == was.Status && got.Note == was.Note && got.DeliveredAt == was.DeliveredAt && got.TakenAt == was.TakenAt && got.FinishedAt == was.FinishedAt {
		return
	}
	d.applyFar(ctx, h, got)
	d.farNews(h.ID)
	switch {
	case h.Status == store.HandoverFailed && was.Status != store.HandoverFailed:
		d.tellAsker(ctx, *h, d.noticeFailed(ctx, *h), true)
	case h.FinishedAt > 0 && was.FinishedAt == 0:
		d.tellAsker(ctx, *h, d.noticeFinished(ctx, *h), true)
	case h.TakenAt > 0 && was.TakenAt == 0:
		d.tellAsker(ctx, *h, d.noticeTaken(ctx, *h), false)
	case h.DeliveredAt > 0 && was.DeliveredAt == 0:
		d.tellAsker(ctx, *h, d.noticeReached(ctx, *h), false)
	}
}

// farAsk is when an open hand-over was last asked about, and last had news.
type farAsk struct{ asked, news time.Time }

func (d *Daemon) farNews(id int64) {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.farAsks[id]; ok {
		a.news = d.neighbourNow()
		s.farAsks[id] = a
	}
}

// farDue says whether to ask about id now, and counts it as asked.
func (d *Daemon) farDue(id int64, now time.Time) bool {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.farAsks == nil {
		s.farAsks = map[int64]farAsk{}
	}
	a, ok := s.farAsks[id]
	if !ok {
		a.news = now
	} else if now.Sub(a.news) > farQuiet && now.Sub(a.asked) < farSlow {
		return false
	}
	a.asked = now
	s.farAsks[id] = a
	return true
}

// farRound looks after the open hand-overs on other computers once: gives
// those that waited, asks about the rest. With none, the next rounds read
// nothing until one is approved.
func (d *Daemon) farRound(ctx context.Context) {
	if !d.neigh.farOpen.Swap(false) {
		return
	}
	now := d.neighbourNow()
	rows, err := store.UnfinishedHandovers(ctx, d.store.DB(), now.Add(-handoverWatchKeep).UnixMilli())
	if err != nil {
		d.neigh.farOpen.Store(true)
		d.log.Warn("handovers: read those on other computers", "component", "daemon", "err", err)
		return
	}
	open := map[int64]bool{}
	for _, h := range rows {
		if !isFarID(h.To) {
			continue
		}
		open[h.ID] = true
		d.neigh.farOpen.Store(true)
		if !d.farDue(h.ID, now) {
			continue
		}
		if h.FarID == 0 {
			d.giveFarHandover(ctx, &h, d.approvedHow(ctx, h))
			switch {
			case h.Status == store.HandoverFailed:
				d.tellAsker(ctx, h, d.noticeFailed(ctx, h), true)
			case h.FarID != 0:
				d.tellAsker(ctx, h, d.noticeDecided(ctx, h), false)
			}
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, farSendWait)
		d.askFarHandover(cctx, &h)
		cancel()
	}
	s := &d.neigh
	s.mu.Lock()
	for id := range s.farAsks {
		if !open[id] {
			delete(s.farAsks, id)
		}
	}
	s.mu.Unlock()
}

// followFar runs farRound until ctx ends.
func (d *Daemon) followFar(ctx context.Context) {
	d.neigh.farOpen.Store(true)
	t := time.NewTicker(farTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.farRound(ctx)
		}
	}
}

// HandoverFromFar is a task the user approved on their computer c for a
// session here: kept as this computer's own hand-over and given at once.
func (a farAPI) HandoverFromFar(ctx context.Context, c api.FarComputer, in api.FarHandover) (api.Handover, error) {
	d := a.d
	if !d.neighboursOn() {
		return api.Handover{}, api.ErrNeighboursOff
	}
	task := strings.TrimSpace(in.Task)
	if task == "" || len(task) > handover.TaskMax {
		return api.Handover{}, fmt.Errorf("%w: a task is 1 to %d bytes; this one is %d", api.ErrHandoverBad, handover.TaskMax, len(task))
	}
	f, err := d.saveFarSender(ctx, c, in.From)
	if err != nil {
		return api.Handover{}, err
	}
	d.neigh.farInMu.Lock()
	defer d.neigh.farInMu.Unlock()
	h := store.Handover{Ts: d.neighbourNow().UnixMilli(), From: f.ID(), To: in.To, Task: task, Why: store.ClipBytes(strings.TrimSpace(in.Why), handover.WhyMax),
		OwnerPrompt: store.ClipRunes(strings.TrimSpace(in.OwnerPrompt), handoverPromptRunes), DecidedAt: in.DecidedAt, FarID: in.ID, ApprovedHow: farLine(in.How, 300)}
	n, live, err := d.liveHere(ctx, in.To)
	if err != nil {
		return api.Handover{}, err
	}
	if live && !n.StartedByCaprock {
		return api.Handover{}, api.ErrHandoverNotOwned
	}
	if !live {
		// One given before its session ended is still answered for.
		if had, ok, err := store.FarHandoverOf(ctx, d.store.DB(), h); err != nil || ok {
			return handoversAPI{d}.view(ctx, had), err
		}
		return api.Handover{}, api.ErrFarSession
	}
	h, fresh, err := store.AddFarHandover(ctx, d.store.DB(), h)
	if err != nil {
		return api.Handover{}, err
	}
	if fresh {
		d.deliverHandover(ctx, &h, nil, nil)
		if now, err := store.GetHandover(ctx, d.store.DB(), h.ID); err == nil {
			h = now
		}
	}
	return handoversAPI{d}.view(ctx, h), nil
}

func (a farAPI) HandoverForFar(ctx context.Context, c api.FarComputer, id int64) (api.Handover, error) {
	h, err := store.GetHandover(ctx, a.d.store.DB(), id)
	if err != nil {
		return api.Handover{}, api.ErrNoHandover
	}
	if from, _, ok := store.SplitFarID(h.From); !ok || from != c.ID {
		return api.Handover{}, api.ErrNoHandover
	}
	return handoversAPI(a).view(ctx, h), nil
}
