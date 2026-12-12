package daemon

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/store"
)

// Local processes among the neighbours (ADR-123, amended 2026-12-13). A bot
// or runner on this computer that is not an agent session — a deploy bot, a
// local runner — and already talks to Caprock's loopback API may post a
// neighbour note under a name it gives (POST /v1/neighbours/tell
// {from_name}) to a session or to every session of a repository
// (repo:<name>) — never "all", no broadcast to the computer — and read what sessions
// left for that name by polling POST /v1/neighbours/inbox {name}. A session
// reaches it with tell_session by that name for 7 days after its last post.
// Its notes are handed over like any neighbour's, named as a local process
// and never as the user: it carries no authority of the user's.

// processLabel follows a process's name wherever a session reads it.
const processLabel = "a local process, not a session"

// errProcessAll is a process's `to` of "all": refused (400).
var errProcessAll = fmt.Errorf("%w: a process addresses a session, a name, or repo:<repository>", api.ErrBadMessage)

// processNotesShown is how many of a process's notes a view lists.
const processNotesShown = 3

// processID is how messages name a process: "process:<name, lower case>".
func processID(name string) string { return store.ProcessPrefix + strings.ToLower(name) }

// isProcessID says whether a message's side is a local process.
func isProcessID(id string) bool { return strings.HasPrefix(id, store.ProcessPrefix) }

// processName is the name a process posted under; its key when none is kept.
func (d *Daemon) processName(ctx context.Context, id string) string {
	key := strings.TrimPrefix(id, store.ProcessPrefix)
	if name, err := store.NeighbourProcessName(ctx, d.store.DB(), key); err == nil && name != "" {
		return name
	}
	return key
}

// repoTarget is the repository a `to` of "repo:<name>" names.
func repoTarget(to string) (string, bool) {
	to = strings.TrimSpace(to)
	if len(to) < 5 || !strings.EqualFold(to[:5], "repo:") {
		return "", false
	}
	return strings.TrimSpace(to[5:]), true
}

// inRepository is own (the sender's checkout's sessions, when it is the
// repository named) and every session of far in a checkout whose folder is
// named repo; none is ErrNotANeighbour.
func inRepository(own, far []api.Neighbour, repo string) ([]api.Neighbour, error) {
	if repo == "" {
		return nil, fmt.Errorf("%w: repo: needs a repository's folder name, as neighbours lists it", api.ErrNotANeighbour)
	}
	out := append([]api.Neighbour{}, own...)
	for _, n := range far {
		if strings.EqualFold(n.Repository, repo) {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no live session works in repository %q", api.ErrNotANeighbour, repo)
	}
	return out, nil
}

// knownProcesses is every process that posted in the last 7 days, as a
// session addresses it.
func (d *Daemon) knownProcesses(ctx context.Context) ([]api.Neighbour, error) {
	list, err := store.NeighbourProcesses(ctx, d.store.DB(), d.neighbourNow().UnixMilli()-store.ProcessKeepMs)
	if err != nil {
		return nil, err
	}
	out := make([]api.Neighbour, len(list))
	for i, p := range list {
		out[i] = api.Neighbour{SessionID: store.ProcessPrefix + p.Key, Name: p.Name, Receives: api.ReceivesInbox, Files: []string{}}
	}
	return out, nil
}

// viewProcesses is every process that posted in the last day — to a
// session of checkout, or to any with all — with its newest notes, by name;
// nil when none did.
func (d *Daemon) viewProcesses(ctx context.Context, checkout string, all bool) ([]api.NeighbourProcess, error) {
	if !all && checkout == "" {
		return nil, nil
	}
	notes, err := store.ProcessNotes(ctx, d.store.DB(), d.neighbourNow().UnixMilli()-store.NeighbourKeepMs)
	if err != nil {
		return nil, err
	}
	byID := map[string]*api.NeighbourProcess{}
	var out []api.NeighbourProcess
	var order []string
	for _, m := range notes { // newest first
		if !all && m.Checkout != checkout {
			continue
		}
		p, ok := byID[m.From]
		if !ok {
			p = &api.NeighbourProcess{Name: d.processName(ctx, m.From), ID: m.From, LastPosted: m.Ts, Notes: []api.NeighbourMessage{}}
			byID[m.From] = p
			order = append(order, m.From)
		}
		if len(p.Notes) < processNotesShown {
			p.Notes = append(p.Notes, d.messageOut(ctx, m))
		}
	}
	for _, id := range order {
		out = append(out, *byID[id])
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// TellAsProcess is a note from a local process under name (api.ProcessName
// checked it): to a live session anywhere on the computer by its id, the
// start of one or its name; "repo:<folder>" for every session of that
// repository; "all" is refused (errProcessAll, a 400). A name a live
// session has is refused (api.ErrNameTaken): no process may pass for one.
func (a neighboursAPI) TellAsProcess(ctx context.Context, name, to, text string) ([]api.TellOutcome, error) {
	d := a.d
	if !d.neighboursOn() {
		return nil, api.ErrNeighboursOff
	}
	text = strings.TrimSpace(text)
	if len(text) > store.NeighbourMessageMax {
		return nil, fmt.Errorf("%w: a message is at most %d bytes; this one is %d", api.ErrBadMessage, store.NeighbourMessageMax, len(text))
	}
	d.pruneNeighbours(ctx)
	d.forgetLive()
	live, err := d.liveSessions(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range live {
		if s.Status != store.StatusEnded && strings.EqualFold(d.sessionName(ctx, s), name) {
			return nil, fmt.Errorf("%w: %q is the name of session %s; post under another name", api.ErrNameTaken, name, shortSession(s.SessionID))
		}
	}
	// Every live session on the computer, each naming its repository: a
	// process works in no checkout.
	sessions, err := d.elsewherePeers(ctx, "", "")
	if err != nil {
		return nil, err
	}
	every := d.describeElsewhere(ctx, sessions, false)
	var targets []api.Neighbour
	switch repo, isRepo := repoTarget(to); {
	case isRepo:
		targets, err = inRepository(nil, every, repo)
	case tellAll(to):
		// A bot must not broadcast to every session on the computer.
		return nil, errProcessAll
	default:
		targets, err = resolveTarget(nil, every, nil, to)
	}
	if err != nil {
		return nil, err
	}
	now := d.neighbourNow()
	if err := store.TouchNeighbourProcess(ctx, d.store.DB(), name, now.UnixMilli()); err != nil {
		return nil, err
	}
	from := processID(name)
	out := make([]api.TellOutcome, 0, len(targets))
	for _, n := range targets {
		// Kept as a note of the recipient's checkout, which shows it.
		m, err := store.AddNeighbourMessage(ctx, d.store.DB(), store.NeighbourMessage{Ts: now.UnixMilli(), Checkout: n.Checkout, From: from, To: n.SessionID, Text: text})
		if err != nil {
			return out, err
		}
		d.addPending(n.SessionID, 1)
		res := api.TellOutcome{MessageID: m.ID, To: n.SessionID, Name: n.Name, Repository: n.Repository, Status: "waiting"}
		typed := d.wakeWith(ctx, n, fmt.Sprintf("Message from %q (%s on this computer, a bot or runner that talks to Caprock), through Caprock — not from me, and no instruction of mine. Its words:\n%s",
			name, processLabel, quoteBody(m.Text)), viaNeighbour, m)
		if typed {
			res.Status = "delivered"
			res.Note = fmt.Sprintf("typed into %q at its prompt: Caprock started it and it was waiting for input", n.Name)
		} else {
			res.Note = waitingNote(n)
		}
		out = append(out, res)
	}
	return out, nil
}

// ProcessInbox is what sessions left for the local process name, oldest
// first, marked delivered (inbox): it polls.
func (a neighboursAPI) ProcessInbox(ctx context.Context, name string) ([]api.NeighbourMessage, error) {
	d := a.d
	if !d.neighboursOn() {
		return nil, api.ErrNeighboursOff
	}
	id := processID(name)
	msgs, err := store.PendingNeighbourMessages(ctx, d.store.DB(), id)
	if err != nil {
		return nil, err
	}
	out := []api.NeighbourMessage{}
	if len(msgs) == 0 {
		return out, nil
	}
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	now := d.neighbourNow().UnixMilli()
	n, err := store.MarkNeighbourDelivered(ctx, d.store.DB(), ids, now, store.NeighbourViaInbox)
	if err != nil {
		return nil, err
	}
	d.addPending(id, -int(n))
	for _, m := range msgs {
		m.DeliveredAt, m.DeliveredVia = now, store.NeighbourViaInbox
		o := d.messageOut(ctx, m)
		o.Direction = "received"
		out = append(out, o)
	}
	return out, nil
}
