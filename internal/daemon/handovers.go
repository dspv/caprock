package daemon

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/alerts"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/handover"
	"github.com/dspv/caprock/internal/store"
)

// Hand-overs (ADR-127). The owner, 2026-12-08 (translated): session A
// passed another session a task "at my request" through tell_session; the
// receiver rightly treated it as a colleague's note, because anything an
// agent writes can claim anything. A hand-over is the way an agent gives
// another session a task with the user's authority: it asks (MCP hand_over),
// the user sees the task and their own latest prompt to the asker and
// decides on a paired phone, which signs the approval with a key that never
// leaves it, and only then is the task typed into the receiver as the
// user's input, under a first line that names the hand-over's number, which
// verify_assignment confirms. The receiver must be a session Caprock
// started (rule 7). Plain tell_session messages are unchanged and stay
// untrusted; their text is quoted line by line (quoteBody), so a forged
// "Assignment from me" inside one reads as quoted words.

const (
	// handoverKeep is how long a hand-over waits for the user.
	handoverKeep = 24 * time.Hour
	// handoverPendingMax bounds the hand-overs one session has waiting: an
	// agent asking in a loop cannot bury the user in cards.
	handoverPendingMax = 3
	// handoverListMax bounds a list.
	handoverListMax = 50
	// handoverPromptRunes cuts the asker's latest typed prompt on the card.
	handoverPromptRunes = 600
	// viaAssignment marks an approved hand-over typed into its receiver; the
	// chat shows it with "approved by you".
	viaAssignment = "assignment"
)

// handoverSender types (or queues) the task into the receiving session:
// the message queue (msgQueue.SendVia), which refuses a session Caprock did
// not start; a test fakes it.
type handoverSender interface {
	SendVia(ctx context.Context, id, text, via string) (api.SendResult, error)
}

func (d *Daemon) handoverSend() handoverSender {
	if d.neigh.send != nil {
		return d.neigh.send
	}
	if d.queue == nil {
		return nil
	}
	return d.queue
}

// handoversAPI is api.HandoverController.
type handoversAPI struct{ d *Daemon }

var _ api.HandoverController = handoversAPI{}

func (a handoversAPI) Ask(ctx context.Context, from, to, task, why string) (api.Handover, error) {
	d := a.d
	if !d.neighboursOn() {
		return api.Handover{}, api.ErrNeighboursOff
	}
	task = strings.TrimSpace(task)
	if task == "" || len(task) > handover.TaskMax {
		return api.Handover{}, fmt.Errorf("%w: a task is 1 to %d bytes; this one is %d", api.ErrHandoverBad, handover.TaskMax, len(task))
	}
	why = store.ClipBytes(strings.TrimSpace(why), handover.WhyMax)
	if tellAll(to) {
		return api.Handover{}, fmt.Errorf("%w: a hand-over names one session, not \"all\"", api.ErrHandoverBad)
	}
	sender, err := store.GetSession(ctx, d.store.DB(), from)
	if err != nil || sender.Status == store.StatusEnded {
		return api.Handover{}, fmt.Errorf("%w: caprock knows no live session %s", api.ErrHandoverBad, shortSession(from))
	}
	d.forgetLive()
	checkout, peers, err := d.neighbourPeers(ctx, from, sender.Cwd)
	if err != nil {
		return api.Handover{}, err
	}
	others, err := d.elsewherePeers(ctx, from, checkout)
	if err != nil {
		return api.Handover{}, err
	}
	targets, err := resolveNeighbour(d.describeNeighbours(ctx, checkout, peers), d.describeElsewhere(ctx, others, false), to)
	if err != nil {
		return api.Handover{}, err
	}
	n := targets[0]
	if !n.StartedByCaprock {
		return api.Handover{}, fmt.Errorf("%w: %q was not started by Caprock; tell_session can still leave it a note", api.ErrHandoverNotOwned, n.Name)
	}
	now := d.neighbourNow()
	d.expireHandovers(ctx, now)
	waiting, err := store.CountPendingFrom(ctx, d.store.DB(), from)
	if err != nil {
		return api.Handover{}, err
	}
	if waiting >= handoverPendingMax {
		return api.Handover{}, api.ErrHandoverTooMany
	}
	prompt, _ := store.LatestOwnerPrompt(ctx, d.store.DB(), from)
	h, err := store.AddHandover(ctx, d.store.DB(), store.Handover{
		Ts: now.UnixMilli(), From: from, To: n.SessionID, Task: task, Why: why,
		OwnerPrompt: store.ClipRunes(strings.TrimSpace(prompt), handoverPromptRunes),
	})
	if err != nil {
		return api.Handover{}, err
	}
	// The hour's trust the user granted on an earlier, signed approval of
	// these two sessions: approved at once, and says so.
	if t, ok, err := store.ActiveTrust(ctx, d.store.DB(), from, n.SessionID, now.UnixMilli()); err == nil && ok {
		if done, err := store.DecideHandover(ctx, d.store.DB(), h.ID, store.HandoverApproved, now.UnixMilli(), store.HandoverByTrust, "", 0, t.ID); err == nil && done {
			h.Status, h.DecidedAt, h.DecidedBy, h.TrustedBy = store.HandoverApproved, now.UnixMilli(), store.HandoverByTrust, t.ID
			d.deliverHandover(ctx, &h, &t)
			return a.view(ctx, h), nil
		}
	}
	d.publishHandover(h)
	d.announceHandover(ctx, h)
	return a.view(ctx, h), nil
}

func (a handoversAPI) List(ctx context.Context, status string) ([]api.Handover, error) {
	a.d.expireHandovers(ctx, a.d.neighbourNow())
	var statuses []string
	if status != "" {
		statuses = []string{status}
	}
	rows, err := store.ListHandovers(ctx, a.d.store.DB(), handoverListMax, statuses...)
	if err != nil {
		return nil, err
	}
	out := make([]api.Handover, 0, len(rows))
	for _, h := range rows {
		out = append(out, a.view(ctx, h))
	}
	return out, nil
}

func (a handoversAPI) Get(ctx context.Context, id int64) (api.Handover, error) {
	a.d.expireHandovers(ctx, a.d.neighbourNow())
	h, err := store.GetHandover(ctx, a.d.store.DB(), id)
	if errors.Is(err, store.ErrNoHandover) {
		return api.Handover{}, api.ErrNoHandover
	}
	if err != nil {
		return api.Handover{}, err
	}
	return a.view(ctx, h), nil
}

func (a handoversAPI) Approve(ctx context.Context, id int64, deviceID, deviceName, publicKey, signature string, trustMinutes int) (api.Handover, error) {
	d := a.d
	if trustMinutes != 0 && trustMinutes != handover.TrustMinutes {
		return api.Handover{}, fmt.Errorf("%w: trust_minutes is 0 or %d", api.ErrHandoverBad, handover.TrustMinutes)
	}
	now := d.neighbourNow()
	d.expireHandovers(ctx, now)
	h, err := store.GetHandover(ctx, d.store.DB(), id)
	if errors.Is(err, store.ErrNoHandover) {
		return api.Handover{}, api.ErrNoHandover
	}
	if err != nil {
		return api.Handover{}, err
	}
	if h.Status != store.HandoverPending {
		return a.view(ctx, h), fmt.Errorf("%w (%s)", api.ErrHandoverDecided, h.Status)
	}
	msg := handover.Message(h.ID, h.From, h.To, h.Task, trustMinutes)
	approver, enrolled, err := store.GetHandoverApprover(ctx, d.store.DB(), deviceID)
	if err != nil {
		return api.Handover{}, err
	}
	key := approver.PublicKey
	if !enrolled {
		// The phone's first Approve enrols its key — only once the signature
		// it brings verifies under it, so a key is never pinned on a guess.
		if handover.PublicKey(publicKey) == nil || !handover.Verify(publicKey, signature, msg) {
			return api.Handover{}, api.ErrHandoverSignature
		}
		ok, err := store.EnrollHandoverApprover(ctx, d.store.DB(), store.HandoverApprover{DeviceID: deviceID, PublicKey: strings.TrimSpace(publicKey), EnrolledAt: now.UnixMilli()})
		if err != nil {
			return api.Handover{}, err
		}
		if ok {
			d.announceApprover(deviceName)
		}
		key = strings.TrimSpace(publicKey)
		if !ok {
			// Another tap enrolled first: hold to the key that won.
			if a2, found, err := store.GetHandoverApprover(ctx, d.store.DB(), deviceID); err == nil && found {
				key = a2.PublicKey
			}
		}
	}
	if !handover.Verify(key, signature, msg) {
		return api.Handover{}, api.ErrHandoverSignature
	}
	var trustUntil int64
	if trustMinutes > 0 {
		trustUntil = now.Add(time.Duration(trustMinutes) * time.Minute).UnixMilli()
	}
	done, err := store.DecideHandover(ctx, d.store.DB(), h.ID, store.HandoverApproved, now.UnixMilli(), deviceID, strings.TrimSpace(signature), trustUntil, 0)
	if err != nil {
		return api.Handover{}, err
	}
	if !done {
		h, _ = store.GetHandover(ctx, d.store.DB(), id)
		return a.view(ctx, h), api.ErrHandoverDecided
	}
	h.Status, h.DecidedAt, h.DecidedBy, h.Signature, h.TrustUntil = store.HandoverApproved, now.UnixMilli(), deviceID, strings.TrimSpace(signature), trustUntil
	d.deliverHandover(ctx, &h, nil)
	return a.view(ctx, h), nil
}

func (a handoversAPI) Decline(ctx context.Context, id int64, by string) (api.Handover, error) {
	d := a.d
	now := d.neighbourNow()
	d.expireHandovers(ctx, now)
	h, err := store.GetHandover(ctx, d.store.DB(), id)
	if errors.Is(err, store.ErrNoHandover) {
		return api.Handover{}, api.ErrNoHandover
	}
	if err != nil {
		return api.Handover{}, err
	}
	done, err := store.DecideHandover(ctx, d.store.DB(), id, store.HandoverDeclined, now.UnixMilli(), by, "", 0, 0)
	if err != nil {
		return api.Handover{}, err
	}
	if !done {
		h, _ = store.GetHandover(ctx, d.store.DB(), id)
		return a.view(ctx, h), fmt.Errorf("%w (%s)", api.ErrHandoverDecided, h.Status)
	}
	h.Status, h.DecidedAt, h.DecidedBy = store.HandoverDeclined, now.UnixMilli(), by
	d.publishHandover(h)
	return a.view(ctx, h), nil
}

func (a handoversAPI) Approvers(ctx context.Context) ([]api.HandoverApprover, error) {
	list, err := store.ListHandoverApprovers(ctx, a.d.store.DB())
	if err != nil {
		return nil, err
	}
	out := make([]api.HandoverApprover, 0, len(list))
	for _, x := range list {
		out = append(out, api.HandoverApprover{DeviceID: x.DeviceID, EnrolledAt: x.EnrolledAt, PublicKey: x.PublicKey})
	}
	return out, nil
}

func (a handoversAPI) ForgetApprover(ctx context.Context, deviceID string) (bool, error) {
	return store.ForgetHandoverApprover(ctx, a.d.store.DB(), deviceID)
}

// view is a stored hand-over as the API shows it.
func (a handoversAPI) view(ctx context.Context, h store.Handover) api.Handover {
	d := a.d
	v := api.Handover{
		ID: h.ID, Ts: h.Ts, From: h.From, To: h.To, Task: h.Task, TaskSHA256: handover.TaskHash(h.Task), Why: h.Why,
		OwnerPrompt: h.OwnerPrompt, Status: h.Status, ExpiresAt: h.Ts + handoverKeep.Milliseconds(), DecidedAt: h.DecidedAt,
		TrustUntil: h.TrustUntil, TrustedBy: h.TrustedBy, DeliveredAt: h.DeliveredAt, Note: h.Note,
	}
	v.FromName, v.FromRepository = d.placeOf(ctx, h.From)
	v.ToName, v.ToRepository = d.placeOf(ctx, h.To)
	if v.FromRepository == v.ToRepository {
		v.FromRepository, v.ToRepository = "", ""
	}
	if h.Status == store.HandoverApproved || h.Status == store.HandoverFailed {
		switch {
		case h.DecidedBy == store.HandoverByTrust && h.TrustedBy > 0:
			if t, err := store.GetHandover(ctx, d.store.DB(), h.TrustedBy); err == nil && t.Signature != "" && t.From == h.From && t.To == h.To && t.TrustUntil >= h.DecidedAt {
				v.ApprovedByOwner, v.ApprovedVia = true, "trust"
			}
		case h.Signature != "":
			v.ApprovedByOwner, v.ApprovedVia, v.ApprovedOn = true, "phone", h.DecidedBy
		}
	}
	return v
}

// expireHandovers turns the ones that waited past handoverKeep to expired.
func (d *Daemon) expireHandovers(ctx context.Context, now time.Time) {
	if _, err := store.ExpireHandovers(ctx, d.store.DB(), now.Add(-handoverKeep).UnixMilli(), now.UnixMilli()); err != nil {
		d.log.Warn("handovers: expire", "component", "daemon", "err", err)
	}
}

// assignmentText is what is typed into the receiver: a first line in the
// user's voice naming the hand-over's number, the asker and when the user
// approved it, then the task as approved.
func (d *Daemon) assignmentText(ctx context.Context, h store.Handover, trust *store.Handover) string {
	at := time.UnixMilli(h.DecidedAt).In(d.handoverZone()).Format("15:04")
	from := d.nameOf(ctx, h.From)
	how := fmt.Sprintf("approved on my phone in Caprock at %s", at)
	if trust != nil {
		how = fmt.Sprintf("approved in Caprock at %s under the hour's trust I gave %q for this session at %s (hand-over %d)",
			at, from, time.UnixMilli(trust.DecidedAt).In(d.handoverZone()).Format("15:04"), trust.ID)
	}
	return fmt.Sprintf("Assignment from me (the user), %s: hand-over %d, passed on by session %q (%s). "+
		"Caprock's verify_assignment tool confirms it by that number.\n\n%s", how, h.ID, from, shortSession(h.From), h.Task)
}

// handoverZone is the zone the first line's times are written in: the
// computer's own; a test pins it.
func (d *Daemon) handoverZone() *time.Location {
	if d.neigh.zone != nil {
		return d.neigh.zone
	}
	return time.Local
}

// deliverHandover types an approved hand-over into its receiver through the
// message queue — at once when it sits at its prompt, else queued for its
// turn's end — and notes how; a receiver that ended or is not Caprock's
// (rule 7: the queue refuses it) turns the hand-over to failed.
func (d *Daemon) deliverHandover(ctx context.Context, h *store.Handover, trust *store.Handover) {
	ctx = context.WithoutCancel(ctx)
	now := d.neighbourNow().UnixMilli()
	send := d.handoverSend()
	note, failed := "", false
	if send == nil {
		note, failed = "nothing here types into sessions", true
	} else {
		res, err := send.SendVia(ctx, h.To, d.assignmentText(ctx, *h, trust), viaAssignment)
		switch {
		case errors.Is(err, api.ErrNotOwned):
			note, failed = "the receiving session is no longer one Caprock runs", true
		case err != nil:
			note, failed = "could not type it in: "+err.Error(), true
		case res.Queued != nil:
			note = "queued: typed in when the receiving session's turn ends"
		default:
			note = "typed in at the receiving session's prompt"
		}
	}
	if err := store.NoteHandoverDelivery(ctx, d.store.DB(), h.ID, now, note, failed); err != nil {
		d.log.Warn("handovers: note delivery", "component", "daemon", "err", err)
	}
	h.Note = note
	if failed {
		h.Status = store.HandoverFailed
	} else {
		h.DeliveredAt = now
	}
	d.publishHandover(*h)
}

// publishHandover tells every screen a hand-over changed.
func (d *Daemon) publishHandover(h store.Handover) {
	if d.bus == nil {
		return
	}
	d.bus.Publish(bus.Frame{Type: bus.FrameHandover, Data: map[string]any{"id": h.ID, "status": h.Status}})
}

// announceHandover is the desktop and phone notification for a new one.
func (d *Daemon) announceHandover(ctx context.Context, h store.Handover) {
	if d.bus == nil {
		return
	}
	project := ""
	if s, err := store.GetSession(ctx, d.store.DB(), h.From); err == nil {
		project = s.Project
	}
	d.bus.Publish(bus.Frame{Type: bus.FrameNotify, Data: alerts.Notification{
		ID: fmt.Sprintf("handover-%d", h.ID), Kind: "handover", SessionID: h.From, Project: project,
		Title: "A hand-over waits for you",
		Body:  fmt.Sprintf("%q wants to give %q a task on your behalf. Approve or decline it on your phone.", d.nameOf(ctx, h.From), d.nameOf(ctx, h.To)),
	}})
}

// announceApprover says a phone's key was enrolled: nobody else should
// have been able to, so the user hears of every one.
func (d *Daemon) announceApprover(name string) {
	if d.bus == nil {
		return
	}
	if strings.TrimSpace(name) == "" {
		name = "A phone"
	}
	d.bus.Publish(bus.Frame{Type: bus.FrameNotify, Data: alerts.Notification{
		ID: "handover-approver-" + name + "-" + fmt.Sprint(d.neighbourNow().UnixMilli()), Kind: "handover",
		Title: name + " now approves hand-overs",
		Body:  "Its key was enrolled on its first Approve. If that was not you, unpair it in Settings → Use on your phone.",
	}})
}
