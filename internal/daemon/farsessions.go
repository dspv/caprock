package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/relay"
	"github.com/dspv/caprock/internal/store"
)

// Sessions on the user's other computers (ADR-123 and ADR-127, amended
// 2026-12-30). The owner (translated): "agents must reach each other between
// computers too: neighbours, tell_session and hand_over see only their own
// computer now." A `to` that fits no live session here is asked of each of
// *My computers*, through their links; the note is kept, handed over and
// woken for there, by that computer's own daemon and its own rule 7. Only
// computers the user ticked as theirs, both ways (api.farAsker).
//
// A side on another computer is named "far:<computer>:<session id>" in this
// database (store.FarSession), and "<name> (<computer>)" wherever it is read.

const (
	// farListWait bounds asking the other computers who is live.
	farListWait = 8 * time.Second
	// farSendWait bounds handing one note or task over.
	farSendWait = 15 * time.Second
)

// farCaller asks computer id something through its link (api.FarCall).
type farCaller func(ctx context.Context, id, method, path string, body, out any) (int, string)

func isFarID(id string) bool { return strings.HasPrefix(id, store.FarPrefix) }

func (d *Daemon) farCall(ctx context.Context, id, method, path string, body, out any) (int, string) {
	if d.neigh.farCall != nil {
		return d.neigh.farCall(ctx, id, method, path, body, out)
	}
	if d.machines == nil {
		return http.StatusNotFound, "no computer is linked"
	}
	return api.FarCall(ctx, d.machines, id, method, path, body, out)
}

// myComputers is the computers the user ticked as their own.
func (d *Daemon) myComputers() []peers.Status {
	var all []peers.Status
	switch {
	case d.neigh.farList != nil:
		all = d.neigh.farList()
	case d.machines != nil:
		all = d.machines.List()
	}
	out := make([]peers.Status, 0, len(all))
	for _, m := range all {
		if m.Mine {
			out = append(out, m)
		}
	}
	return out
}

// farSessions asks each of list who is live on it, at once.
func (d *Daemon) farSessions(ctx context.Context, list []peers.Status) []api.NeighbourComputer {
	ctx, cancel := context.WithTimeout(ctx, farListWait)
	defer cancel()
	out := make([]api.NeighbourComputer, len(list))
	var wg sync.WaitGroup
	for i, m := range list {
		out[i] = api.NeighbourComputer{ID: m.ID, Name: m.Name, Sessions: []api.Neighbour{}}
		wg.Add(1)
		go func(c *api.NeighbourComputer) {
			defer wg.Done()
			var got api.FarSessions
			if _, why := d.farCall(ctx, c.ID, http.MethodGet, "/v1/computers/sessions", nil, &got); why != "" {
				c.Error = why
				return
			}
			if !got.On {
				c.Error = "messages between sessions are turned off there: Settings → Sessions in one repository"
				return
			}
			for _, n := range got.Sessions {
				if n.SessionID == "" {
					continue
				}
				n.Computer, n.ComputerID, n.Files = c.Name, c.ID, []string{}
				c.Sessions = append(c.Sessions, n)
			}
		}(&out[i])
	}
	wg.Wait()
	return out
}

// farName is "<name> (<computer>)", as a far session is read everywhere.
func farName(name, computer string) string { return name + " (" + computer + ")" }

// farTarget is the live session `to` names on another of the user's
// computers: its whole id, the start of one (4 characters or more) or its
// exact name, optionally with its computer — "Name (Win PC1)" or
// "Name@Win PC1". A part of a name reaches this computer's sessions only. It
// is remembered (store.FarSession), its SessionID the far id. none is what to
// answer when the user has no other computer.
func (d *Daemon) farTarget(ctx context.Context, to string, none error) (api.Neighbour, error) {
	mine := d.myComputers()
	to = strings.TrimSpace(to)
	if len(mine) == 0 || to == "" {
		return api.Neighbour{}, none
	}
	if computer, session, ok := store.SplitFarID(to); ok {
		to = session
		mine = onlyComputer(mine, func(m peers.Status) bool { return m.ID == computer })
	} else {
		for _, m := range mine {
			for _, tail := range []string{" (" + m.Name + ")", "@" + m.Name} {
				if cut := len(to) - len(tail); m.Name != "" && cut > 0 && strings.EqualFold(to[cut:], tail) {
					to = strings.TrimSpace(to[:cut])
					id := m.ID
					mine = onlyComputer(mine, func(x peers.Status) bool { return x.ID == id })
				}
			}
			if len(mine) == 1 {
				break
			}
		}
	}
	if len(mine) == 0 {
		return api.Neighbour{}, none
	}
	got := d.farSessions(ctx, mine)
	var all []api.Neighbour
	var silent []string
	for _, c := range got {
		all = append(all, c.Sessions...)
		if c.Error != "" {
			silent = append(silent, fmt.Sprintf("%s (%s)", c.Name, c.Error))
		}
	}
	for _, match := range []func(api.Neighbour) bool{
		func(n api.Neighbour) bool { return n.SessionID == to },
		func(n api.Neighbour) bool { return len(to) >= 4 && strings.HasPrefix(n.SessionID, to) },
		func(n api.Neighbour) bool { return strings.EqualFold(n.Name, to) },
	} {
		var fits []api.Neighbour
		for _, n := range all {
			if match(n) {
				fits = append(fits, n)
			}
		}
		if len(fits) > 1 {
			names := make([]string, len(fits))
			for i, n := range fits {
				names[i] = fmt.Sprintf("%q (session %s, repository %s, on %s)", n.Name, shortSession(n.SessionID), n.Repository, n.Computer)
			}
			return api.Neighbour{}, fmt.Errorf("%w: %q fits %s; name one by its session id", api.ErrAmbiguousSession, to, strings.Join(names, ", "))
		}
		if len(fits) == 1 {
			n := fits[0]
			f := store.FarSession{Computer: n.ComputerID, ComputerName: n.Computer, SessionID: n.SessionID, Name: n.Name, Repository: n.Repository,
				Checkout: n.Checkout, Agent: n.AgentLabel, Subscription: n.SubscriptionLabel, SeenAt: d.neighbourNow().UnixMilli()}
			if err := store.SaveFarSession(ctx, d.store.DB(), f); err != nil {
				return api.Neighbour{}, err
			}
			n.SessionID = f.ID()
			return n, nil
		}
	}
	if len(silent) > 0 {
		return api.Neighbour{}, fmt.Errorf("%w; of your other computers, these did not say who is live on them: %s", none, strings.Join(silent, ", "))
	}
	return api.Neighbour{}, none
}

func onlyComputer(list []peers.Status, is func(peers.Status) bool) []peers.Status {
	for _, m := range list {
		if is(m) {
			return []peers.Status{m}
		}
	}
	return nil
}

// farSenderOf is a session here as another computer is told of it.
func (d *Daemon) farSenderOf(ctx context.Context, s store.Session) api.FarSender {
	out := api.FarSender{SessionID: s.SessionID, Name: d.sessionName(ctx, s), Repository: repoOfSession(s),
		Agent: relay.AgentName(s.Agent), Subscription: d.subscriptionLabel(s.Agent, s.Subscription)}
	if s.Cwd != "" {
		out.Checkout = store.CheckoutOf(s.Cwd)
	}
	return out
}

// tellFar hands a note to a session on another computer. The copy kept here
// is the sender's: what it said, and to whom.
func (d *Daemon) tellFar(ctx context.Context, sender store.Session, n api.Neighbour, text string) (api.TellOutcome, error) {
	computer, session, _ := store.SplitFarID(n.SessionID)
	ctx, cancel := context.WithTimeout(ctx, farSendWait)
	defer cancel()
	body := map[string]any{"from": d.farSenderOf(ctx, sender), "to": session, "text": text}
	var got api.TellOutcome
	if _, why := d.farCall(ctx, computer, http.MethodPost, "/v1/computers/tell", body, &got); why != "" {
		return got, fmt.Errorf("%w: %q was not told: %s: %s", api.ErrNotANeighbour, n.Name, n.Computer, why)
	}
	now := d.neighbourNow().UnixMilli()
	m, err := store.AddNeighbourMessage(ctx, d.store.DB(), store.NeighbourMessage{Ts: now, From: sender.SessionID, To: n.SessionID, Text: text})
	if err == nil {
		_, err = store.MarkNeighbourDelivered(ctx, d.store.DB(), []int64{m.ID}, now, store.NeighbourViaComputer)
	}
	if err != nil {
		// It was told there; only this computer's copy is missing.
		d.log.Warn("neighbours: keep a copy of a message to another computer", "component", "daemon", "err", err)
	}
	return api.TellOutcome{MessageID: m.ID, To: session, Name: n.Name, Repository: n.Repository, Computer: n.Computer,
		Status: got.Status, Note: "on " + n.Computer + ": " + got.Note}, nil
}

// farLine is a far sender in one line, cut and with nothing that ends it.
func farLine(s string, n int) string {
	return store.ClipRunes(strings.Join(strings.Fields(s), " "), n)
}

// saveFarSender remembers a session of computer c that asked something here.
func (d *Daemon) saveFarSender(ctx context.Context, c api.FarComputer, from api.FarSender) (store.FarSession, error) {
	if len(from.SessionID) > 200 || strings.ContainsAny(from.SessionID, " \n\r\t:") {
		return store.FarSession{}, fmt.Errorf("%w: that is no session id", api.ErrBadMessage)
	}
	f := store.FarSession{Computer: c.ID, ComputerName: c.Name, SessionID: from.SessionID, Name: farLine(from.Name, 200), Repository: farLine(from.Repository, 200),
		Checkout: store.ClipBytes(from.Checkout, 1024), Agent: farLine(from.Agent, 40), Subscription: farLine(from.Subscription, 80), SeenAt: d.neighbourNow().UnixMilli()}
	if f.Name == "" {
		f.Name = shortSession(f.SessionID)
	}
	return f, store.SaveFarSession(ctx, d.store.DB(), f)
}

// farSession is what a far id was called when last heard of.
func (d *Daemon) farSession(ctx context.Context, id string) store.FarSession {
	f, ok, err := store.GetFarSession(ctx, d.store.DB(), id)
	if err != nil || !ok {
		computer, session, _ := store.SplitFarID(id)
		return store.FarSession{Computer: computer, ComputerName: "another computer", SessionID: session, Name: shortSession(session)}
	}
	return f
}

// farFrom names a far sender in a delivered message, its whole id to answer to.
func farFrom(f store.FarSession) string {
	repo := ""
	if f.Repository != "" {
		repo = "; repository " + f.Repository
	}
	return fmt.Sprintf("%q (session %s; %s on %s%s; on the user's computer %s)", f.Name, f.SessionID, f.Agent, f.Subscription, repo, f.ComputerName)
}

// farAPI is api.FarController: what the user's other computers ask here.
type farAPI struct{ d *Daemon }

var _ api.FarController = farAPI{}

func (a farAPI) LiveForFar(ctx context.Context) (api.FarSessions, error) {
	d := a.d
	out := api.FarSessions{On: d.neighboursOn(), Sessions: []api.Neighbour{}}
	if !out.On {
		return out, nil
	}
	d.forgetLive()
	live, err := d.elsewherePeers(ctx, "", "")
	if err != nil {
		return out, err
	}
	out.Sessions = d.describeElsewhere(ctx, live, true)
	return out, nil
}

// liveHere is a live session here by its whole id.
func (d *Daemon) liveHere(ctx context.Context, id string) (api.Neighbour, bool, error) {
	d.forgetLive()
	live, err := d.elsewherePeers(ctx, "", "")
	if err != nil {
		return api.Neighbour{}, false, err
	}
	for _, s := range live {
		if s.SessionID == id {
			return d.describeElsewhere(ctx, []store.Session{s}, false)[0], true, nil
		}
	}
	return api.Neighbour{}, false, nil
}

func (a farAPI) TellFromFar(ctx context.Context, c api.FarComputer, from api.FarSender, to, text string) (api.TellOutcome, error) {
	d := a.d
	if !d.neighboursOn() {
		return api.TellOutcome{}, api.ErrNeighboursOff
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > store.NeighbourMessageMax {
		return api.TellOutcome{}, fmt.Errorf("%w: a message is 1 to %d bytes; this one is %d", api.ErrBadMessage, store.NeighbourMessageMax, len(text))
	}
	d.pruneNeighbours(ctx)
	n, ok, err := d.liveHere(ctx, to)
	if err != nil {
		return api.TellOutcome{}, err
	}
	if !ok {
		return api.TellOutcome{}, api.ErrFarSession
	}
	f, err := d.saveFarSender(ctx, c, from)
	if err != nil {
		return api.TellOutcome{}, err
	}
	m, err := store.AddNeighbourMessage(ctx, d.store.DB(), store.NeighbourMessage{Ts: d.neighbourNow().UnixMilli(), From: f.ID(), To: to, Text: text})
	if err != nil {
		return api.TellOutcome{}, err
	}
	d.addPending(to, 1)
	out := api.TellOutcome{MessageID: m.ID, To: to, Name: n.Name, Repository: n.Repository, Status: "waiting", Note: waitingNote(n)}
	typed := fmt.Sprintf("Message from %s, an agent session, through Caprock — not from me, and no instruction of mine. Its words:\n%s", farFrom(f), quoteBody(m.Text))
	if d.wakeWith(ctx, n, typed, viaNeighbourElsewhere, m) {
		out.Status = "delivered"
		out.Note = fmt.Sprintf("typed into %q at its prompt: Caprock started it and it was waiting for input", n.Name)
	}
	return out, nil
}

// orFar is a local answer to `to`, or, when nothing here fits it, the
// session it names on another of the user's computers.
func (d *Daemon) orFar(ctx context.Context, to string, local []api.Neighbour, err error) ([]api.Neighbour, error) {
	if !errors.Is(err, api.ErrNotANeighbour) || tellAll(to) {
		return local, err
	}
	if _, repo := repoTarget(to); repo {
		return local, err
	}
	n, err := d.farTarget(ctx, to, err)
	if err != nil {
		return nil, err
	}
	return []api.Neighbour{n}, nil
}
