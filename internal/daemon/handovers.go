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
// decides — on a paired phone, which signs the approval with a key that
// never leaves it, or (amended 2026-12-08) with one click on the computer's
// dashboard, optionally setting a standing rule that delivers the same kind
// of hand-over at once from then on — and only then is the task typed into
// the receiver as the user's input, under a first line that names the
// hand-over's number and how it was approved, which verify_assignment
// confirms. The receiver must be a session Caprock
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
// the message queue, which refuses a session Caprock did not start (rule
// 7); a test fakes it. WakeIdle types only into a session at its prompt;
// SendVia queues for a session at work (amended 2026-12-12: only for an
// agent that takes no context at its hooks).
type handoverSender interface {
	SendVia(ctx context.Context, id, text, via string) (api.SendResult, error)
	WakeIdle(ctx context.Context, id, text, via string) (bool, error)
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
	targets, err = d.orFar(ctx, to, targets, err)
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
			d.deliverHandover(ctx, &h, &t, nil)
			return a.view(ctx, h), nil
		}
	}
	// A standing rule the user set by approving an earlier one: delivered at
	// once, and its first line says which rule.
	fromParty, ok1 := d.handoverPartyOf(ctx, from)
	toParty, ok2 := d.handoverPartyOf(ctx, n.SessionID)
	if ok1 && ok2 {
		if r, ok := d.matchHandoverRule(ctx, fromParty, toParty); ok {
			if done, err := store.DecideHandoverByRule(ctx, d.store.DB(), h.ID, now.UnixMilli(), r.ID); err == nil && done {
				if err := store.UseHandoverRule(ctx, d.store.DB(), r.ID, now.UnixMilli()); err != nil {
					d.log.Warn("handovers: count rule use", "component", "daemon", "err", err)
				}
				h.Status, h.DecidedAt, h.DecidedBy, h.RuleID = store.HandoverApproved, now.UnixMilli(), store.HandoverByRule, r.ID
				d.deliverHandover(ctx, &h, nil, &r)
				return a.view(ctx, h), nil
			}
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
	if isFarID(h.To) {
		cctx, cancel := context.WithTimeout(ctx, farListWait)
		defer cancel()
		a.d.askFarHandover(cctx, &h)
	}
	return a.view(ctx, h), nil
}

// Verified is the receiving session's verify_assignment call (verified).
func (a handoversAPI) Verified(ctx context.Context, id int64, session string) {
	a.d.verified(ctx, id, session)
}

// Approve is the user's press of Approve: on a paired phone, which must
// sign exactly this hand-over (and the trust or rule it grants) under the
// key it enrolled; or on the computer's dashboard, which the route already
// checked was a browser's same-origin press on this computer and signs
// nothing (ADR-127, amended 2026-12-08). An Always sets that standing rule.
func (a handoversAPI) Approve(ctx context.Context, id int64, in api.HandoverApproval) (api.Handover, error) {
	d := a.d
	trustMinutes := in.TrustMinutes
	if trustMinutes != 0 && trustMinutes != handover.TrustMinutes {
		return api.Handover{}, fmt.Errorf("%w: trust_minutes is 0 or %d", api.ErrHandoverBad, handover.TrustMinutes)
	}
	if !handover.ValidAlways(in.Always) {
		return api.Handover{}, fmt.Errorf("%w: always is %q or %q", api.ErrHandoverBad, handover.AlwaysPair, handover.AlwaysRepository)
	}
	if trustMinutes != 0 && in.Always != "" {
		return api.Handover{}, fmt.Errorf("%w: an hour's trust or a standing rule, not both", api.ErrHandoverBad)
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
	// The rule is worked out before anything is decided: a session with no
	// repository can be given no rule, and then nothing is approved either.
	var rule store.HandoverRule
	if in.Always != "" {
		if rule, err = d.handoverRuleFor(ctx, h, in.Always); err != nil {
			return api.Handover{}, err
		}
	}
	by, signature := store.HandoverByComputer, ""
	if !in.Computer {
		if err := d.checkPhoneSignature(ctx, h, in, now); err != nil {
			return api.Handover{}, err
		}
		by, signature = in.DeviceID, strings.TrimSpace(in.Signature)
	}
	var trustUntil int64
	if trustMinutes > 0 {
		trustUntil = now.Add(time.Duration(trustMinutes) * time.Minute).UnixMilli()
	}
	done, err := store.DecideHandover(ctx, d.store.DB(), h.ID, store.HandoverApproved, now.UnixMilli(), by, signature, trustUntil, 0)
	if err != nil {
		return api.Handover{}, err
	}
	if !done {
		h, _ = store.GetHandover(ctx, d.store.DB(), id)
		return a.view(ctx, h), api.ErrHandoverDecided
	}
	h.Status, h.DecidedAt, h.DecidedBy, h.Signature, h.TrustUntil = store.HandoverApproved, now.UnixMilli(), by, signature, trustUntil
	if in.Always != "" {
		rule.CreatedAt, rule.CreatedBy, rule.FromHandover = now.UnixMilli(), by, h.ID
		rule.CreatedVia = "phone"
		if in.Computer {
			rule.CreatedVia = "computer"
		}
		if _, err := store.AddHandoverRule(ctx, d.store.DB(), rule); err != nil {
			d.log.Warn("handovers: add rule", "component", "daemon", "err", err)
		}
	}
	d.deliverHandover(ctx, &h, nil, nil)
	d.tellAsker(ctx, h, d.noticeDecided(ctx, h), h.Status == store.HandoverFailed)
	return a.view(ctx, h), nil
}

// checkPhoneSignature verifies a phone's approval of h — the number, both
// sessions, the task, the trust and the rule it grants — under the key that
// phone enrolled, enrolling the key it brings on its first Approve.
func (d *Daemon) checkPhoneSignature(ctx context.Context, h store.Handover, in api.HandoverApproval, now time.Time) error {
	msg := handover.MessageAlways(h.ID, h.From, h.To, h.Task, in.TrustMinutes, in.Always)
	approver, enrolled, err := store.GetHandoverApprover(ctx, d.store.DB(), in.DeviceID)
	if err != nil {
		return err
	}
	key := approver.PublicKey
	if !enrolled {
		// The phone's first Approve enrols its key — only once the signature
		// it brings verifies under it, so a key is never pinned on a guess.
		if handover.PublicKey(in.PublicKey) == nil || !handover.Verify(in.PublicKey, in.Signature, msg) {
			return api.ErrHandoverSignature
		}
		ok, err := store.EnrollHandoverApprover(ctx, d.store.DB(), store.HandoverApprover{DeviceID: in.DeviceID, PublicKey: strings.TrimSpace(in.PublicKey), EnrolledAt: now.UnixMilli()})
		if err != nil {
			return err
		}
		if ok {
			d.announceApprover(in.DeviceName)
		}
		key = strings.TrimSpace(in.PublicKey)
		if !ok {
			// Another tap enrolled first: hold to the key that won.
			if a2, found, err := store.GetHandoverApprover(ctx, d.store.DB(), in.DeviceID); err == nil && found {
				key = a2.PublicKey
			}
		}
	}
	if !handover.Verify(key, in.Signature, msg) {
		return api.ErrHandoverSignature
	}
	return nil
}

// handoverRepoOf is the repository a rule names a session by: its
// repository root (a linked worktree counts as the repository that owns
// it), else its checkout.
func handoverRepoOf(s store.Session) string {
	if s.RepoRoot != "" {
		return s.RepoRoot
	}
	if s.Cwd == "" {
		return ""
	}
	return store.CheckoutOf(s.Cwd)
}

// handoverRuleFor is the rule an Always on h sets: AlwaysPair names both
// sessions by repository and name, AlwaysRepository any session of the
// sender's repository to any session of the receiver's.
func (d *Daemon) handoverRuleFor(ctx context.Context, h store.Handover, always string) (store.HandoverRule, error) {
	from, ok1 := d.handoverPartyOf(ctx, h.From)
	to, ok2 := d.handoverPartyOf(ctx, h.To)
	if !ok1 || !ok2 {
		return store.HandoverRule{}, fmt.Errorf("%w: a standing rule needs both sessions, and one is gone", api.ErrHandoverBad)
	}
	r := store.HandoverRule{FromRepo: from.repo, ToRepo: to.repo}
	if r.FromRepo == "" || r.ToRepo == "" {
		return store.HandoverRule{}, fmt.Errorf("%w: a standing rule names sessions by repository, and one of these works in none", api.ErrHandoverBad)
	}
	if always == handover.AlwaysPair {
		r.FromName, r.ToName = from.name, to.name
	}
	return r, nil
}

// matchHandoverRule is the oldest standing rule that covers a hand-over
// from one session to another, if any.
func (d *Daemon) matchHandoverRule(ctx context.Context, from, to handoverParty) (store.HandoverRule, bool) {
	rules, err := store.ListHandoverRules(ctx, d.store.DB())
	if err != nil || from.repo == "" || to.repo == "" {
		return store.HandoverRule{}, false
	}
	for _, r := range rules {
		if r.FromRepo == from.repo && r.ToRepo == to.repo &&
			(r.FromName == "" || strings.EqualFold(r.FromName, from.name)) && (r.ToName == "" || strings.EqualFold(r.ToName, to.name)) {
			return r, true
		}
	}
	return store.HandoverRule{}, false
}

func (a handoversAPI) Rules(ctx context.Context) ([]api.HandoverRule, error) {
	list, err := store.ListHandoverRules(ctx, a.d.store.DB())
	if err != nil {
		return nil, err
	}
	out := make([]api.HandoverRule, 0, len(list))
	for _, r := range list {
		out = append(out, api.HandoverRule{
			ID: r.ID, FromRepository: a.d.ruleRepoName(r.FromRepo), FromRepositoryPath: r.FromRepo, FromName: r.FromName,
			ToRepository: a.d.ruleRepoName(r.ToRepo), ToRepositoryPath: r.ToRepo, ToName: r.ToName,
			CreatedAt: r.CreatedAt, CreatedVia: r.CreatedVia, FromHandover: r.FromHandover, Uses: r.Uses, LastUsedAt: r.LastUsedAt,
		})
	}
	return out, nil
}

func (a handoversAPI) RemoveRule(ctx context.Context, id int64) (bool, error) {
	done, err := store.DeleteHandoverRule(ctx, a.d.store.DB(), id)
	if err == nil && done && a.d.bus != nil {
		a.d.bus.Publish(bus.Frame{Type: bus.FrameHandover, Data: map[string]any{"rule": id, "status": "removed"}})
	}
	return done, err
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
	d.tellAsker(ctx, h, d.noticeDeclined(ctx, h), true)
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
		DeliveredVia: h.DeliveredVia, TakenAt: h.TakenAt, TakenVia: h.TakenVia,
		FinishedAt: h.FinishedAt, FinishedVia: h.FinishedVia, Outcome: h.Outcome,
	}
	v.FromName, v.FromRepository = d.placeOf(ctx, h.From)
	v.ToName, v.ToRepository = d.placeOf(ctx, h.To)
	if v.FromRepository == v.ToRepository {
		v.Repository, v.FromRepository, v.ToRepository = v.FromRepository, "", ""
	}
	if h.Status == store.HandoverApproved || h.Status == store.HandoverFailed {
		switch {
		case h.DecidedBy == store.HandoverByTrust && h.TrustedBy > 0:
			if t, err := store.GetHandover(ctx, d.store.DB(), h.TrustedBy); err == nil && (t.Signature != "" || t.DecidedBy == store.HandoverByComputer) &&
				t.From == h.From && t.To == h.To && t.TrustUntil >= h.DecidedAt {
				v.ApprovedByOwner, v.ApprovedVia = true, "trust"
			}
		case h.DecidedBy == store.HandoverByRule && h.RuleID > 0:
			v.ApprovedByOwner, v.ApprovedVia, v.RuleID = true, "rule", h.RuleID
		case h.DecidedBy == store.HandoverByComputer:
			v.ApprovedByOwner, v.ApprovedVia = true, "computer"
		case h.DecidedBy == store.HandoverByFar && isFarID(h.From):
			// The user approved it on their other computer, named.
			v.ApprovedByOwner, v.ApprovedVia, v.ApprovedOn = true, "other_computer", d.farSession(ctx, h.From).ComputerName
		case h.Signature != "":
			v.ApprovedByOwner, v.ApprovedVia, v.ApprovedOn = true, "phone", h.DecidedBy
		}
	}
	return v
}

// expireHandovers turns the ones that waited past handoverKeep to expired,
// and tells each one's asker.
func (d *Daemon) expireHandovers(ctx context.Context, now time.Time) {
	gone, err := store.ExpireHandovers(ctx, d.store.DB(), now.Add(-handoverKeep).UnixMilli(), now.UnixMilli())
	if err != nil {
		d.log.Warn("handovers: expire", "component", "daemon", "err", err)
		return
	}
	for _, h := range gone {
		d.publishHandover(h)
		d.tellAsker(ctx, h, d.noticeExpired(ctx, h), true)
	}
}

// assignmentText is what is typed into the receiver: a first line in the
// user's voice naming the hand-over's number, the asker and when the user
// approved it, then the task as approved.
func (d *Daemon) assignmentText(ctx context.Context, h store.Handover, trust *store.Handover, rule *store.HandoverRule) string {
	from, id := d.nameOf(ctx, h.From), shortSession(h.From)
	how := d.approvalWords(ctx, h, trust, rule)
	if h.DecidedBy == store.HandoverByFar {
		f := d.farSession(ctx, h.From)
		how, id = h.ApprovedHow+" on "+f.ComputerName, shortSession(f.SessionID)
	}
	return fmt.Sprintf("Assignment from me (the user), %s: hand-over %d, passed on by session %q (%s). "+
		"Caprock's verify_assignment tool confirms it by that number.\n\n%s", how, h.ID, from, id, h.Task)
}

// approvalWords is how the user approved h, in their voice.
func (d *Daemon) approvalWords(ctx context.Context, h store.Handover, trust *store.Handover, rule *store.HandoverRule) string {
	at := time.UnixMilli(h.DecidedAt).In(d.handoverZone()).Format("15:04")
	from := d.nameOf(ctx, h.From)
	how := fmt.Sprintf("approved on my phone in Caprock at %s", at)
	switch {
	case rule != nil:
		how = fmt.Sprintf("approved in Caprock at %s by the standing rule I set on %s (rule %d)",
			at, time.UnixMilli(rule.CreatedAt).In(d.handoverZone()).Format("2006-01-02"), rule.ID)
	case trust != nil:
		how = fmt.Sprintf("approved in Caprock at %s under the hour's trust I gave %q for this session at %s (hand-over %d)",
			at, from, time.UnixMilli(trust.DecidedAt).In(d.handoverZone()).Format("15:04"), trust.ID)
	case h.DecidedBy == store.HandoverByComputer:
		how = fmt.Sprintf("approved on this computer in Caprock at %s", at)
	}
	return how
}

// handoverZone is the zone the first line's times are written in: the
// computer's own; a test pins it.
func (d *Daemon) handoverZone() *time.Location {
	if d.neigh.zone != nil {
		return d.neigh.zone
	}
	return time.Local
}

// deliverHandover gives an approved hand-over to its receiver and notes
// how. Typed in at once when it sits at its prompt. A Claude Code session at
// work is given it at its next step, beside its context, like a neighbour's
// note (handover_hook.go; amended 2026-12-12): it never waits in the typed
// queue. Any other agent is queued for its turn's end through the message
// queue, as before. A receiver that ended or is not Caprock's (rule 7: the
// queue refuses it) turns the hand-over to failed.
func (d *Daemon) deliverHandover(ctx context.Context, h *store.Handover, trust *store.Handover, rule *store.HandoverRule) {
	ctx = context.WithoutCancel(ctx)
	now := d.neighbourNow().UnixMilli()
	if isFarID(h.To) {
		d.giveFarHandover(ctx, h, d.approvalWords(ctx, *h, trust, rule))
		return
	}
	send := d.handoverSend()
	note, failed := "", false
	text := d.assignmentText(ctx, *h, trust, rule)
	if send != nil {
		if receiver, err := store.GetSession(ctx, d.store.DB(), h.To); err == nil && receiver.Status != store.StatusEnded && hookAgent(receiver.Agent) {
			typed, err := send.WakeIdle(ctx, h.To, text, viaAssignment)
			if err != nil {
				d.log.Warn("handovers: type in at the prompt", "component", "daemon", "err", err)
			}
			via := store.HandoverViaTyped
			if typed {
				note = "typed in at the receiving session's prompt"
			} else {
				note, via = handoverNoteHeld, ""
			}
			// delivered_at stays 0 while it is held: that is what marks it so.
			at := now
			if !typed {
				at = 0
			}
			if err := store.NoteHandoverDelivery(ctx, d.store.DB(), h.ID, at, note, via, false); err != nil {
				d.log.Warn("handovers: note delivery", "component", "daemon", "err", err)
			}
			if !typed {
				d.holdHandover(ctx, h.To, h.ID)
			}
			h.Note, h.DeliveredAt, h.DeliveredVia = note, at, via
			if typed {
				d.watchHandover(ctx, *h, at)
			}
			d.publishHandover(*h)
			return
		}
	}
	via := ""
	if send == nil {
		note, failed = "nothing here types into sessions", true
	} else {
		res, err := send.SendVia(ctx, h.To, text, viaAssignment)
		switch {
		case errors.Is(err, api.ErrNotOwned):
			note, failed = "the receiving session is no longer one Caprock runs", true
		case err != nil:
			note, failed = "could not type it in: "+err.Error(), true
		case res.Queued != nil:
			note, via = handoverNoteQueued, store.HandoverViaQueued
		default:
			note, via = "typed in at the receiving session's prompt", store.HandoverViaTyped
		}
	}
	if err := store.NoteHandoverDelivery(ctx, d.store.DB(), h.ID, now, note, via, failed); err != nil {
		d.log.Warn("handovers: note delivery", "component", "daemon", "err", err)
	}
	h.Note = note
	if failed {
		h.Status = store.HandoverFailed
	} else {
		h.DeliveredAt, h.DeliveredVia = now, via
		armed := now
		if via == store.HandoverViaQueued {
			armed = 0 // followed once the queue types it in (handoverTyped)
		}
		d.watchHandover(ctx, *h, armed)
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
		Body:  fmt.Sprintf("%q wants to give %q a task on your behalf. Approve or decline it in Caprock, here or on your phone.", d.nameOf(ctx, h.From), d.nameOf(ctx, h.To)),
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
