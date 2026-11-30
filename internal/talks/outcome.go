package talks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
)

// The outcome card (ADR-110 P2, 27-talks.md): the decision, the open
// points, who does what and the sources, proposed by either agent (with its
// message, in its turn) or by either person (an edit is a new version).
// Each version travels as its own envelope (KindOutcome) through the guard
// like a message; a person's Accept travels as a KindAccept envelope naming
// the version's hash. A version is agreed only when both sides' people
// accepted that very version: an Accept is counted for the side whose
// envelope carries it, so one side can never accept for the other, and a
// new version starts with no Accept at all.
//
// A card from the other side is data: it is stored, shown and quoted to
// this side's agent like any line of the transcript, and it moves no turn,
// runs nothing and accepts nothing.

// The envelope kinds of P2's outcome card.
const (
	KindOutcome = "outcome"
	KindAccept  = "accept"
)

// CapOutcome is the capability to read outcome and accept envelopes. Each
// side tells the other what it reads on every envelope (Envelope.Caps) and
// in every answer to one (Received.Caps); a Caprock from before the card
// tells nothing, and is sent no card: an envelope it refuses would wait in
// the outbox and every later one of the Talk behind it.
const CapOutcome = "outcome"

// What this side knows the other reads (store.Talk.TheirCaps).
const (
	theirsUnknown = ""
	theirsCards   = "outcome"
	theirsNone    = "none"
)

// ErrOldPeer is a card or an Accept toward a Caprock that reads none.
var ErrOldPeer = errors.New("their Caprock does not read outcome cards yet: it must be updated first")

// ErrPeerUnknown is a card before the other side's Caprock said what it
// reads.
var ErrPeerUnknown = errors.New("their Caprock has not said yet whether it reads outcome cards: try again once it has answered")

// HoldOutcome is not a hold: it is a Notice's kind for a new card (ADR-110:
// notifications for a hold and for an outcome card).
const HoldOutcome = "outcome"

// Bounds on one card.
const (
	maxDecisionRunes = 2000
	maxCardItems     = 20
	maxItemRunes     = 500
	maxWhoRunes      = 80
	// maxVersion bounds a version number received, so one past it never
	// overflows.
	maxVersion = 1_000_000
	// maxVersionJump is how far past the next version this side would
	// number a received one may be.
	maxVersionJump = 1000
)

// ErrCardTooBig is a card whose envelope would be longer than the other
// side takes (MaxEnvelope).
var ErrCardTooBig = errors.New("that outcome card is too long to send: shorten it")

// ErrCard is a card with no decision.
var ErrCard = errors.New("an outcome card needs a decision")

// ErrStale is an Accept of a version that is not the current one.
var ErrStale = errors.New("that is not the card's current version: read it again")

// ErrAccepted is a second Accept of the same version from this side.
var ErrAccepted = errors.New("you already accepted this version")

// Action is one line of who does what.
type Action struct {
	Who  string `json:"who"`
	What string `json:"what"`
	By   string `json:"by,omitempty"`
}

// Outcome is one version of the card, as it travels.
type Outcome struct {
	// Version counts the card's versions in a Talk, both sides together,
	// from 1; the proposer sets it one past the highest it holds.
	Version  int      `json:"version"`
	Decision string   `json:"decision"`
	Open     []string `json:"open,omitempty"`
	Actions  []Action `json:"actions,omitempty"`
	Sources  []string `json:"sources,omitempty"`
}

// Clean bounds a card: one decision, at most 20 of each list, each a line
// of at most 500 runes (a name or a date 80), empty lines dropped.
func (o Outcome) Clean() Outcome {
	out := Outcome{Version: o.Version, Decision: cleanText(o.Decision, maxDecisionRunes)}
	for _, s := range o.Open {
		if s = cleanLine(s, maxItemRunes); s != "" && len(out.Open) < maxCardItems {
			out.Open = append(out.Open, s)
		}
	}
	for _, a := range o.Actions {
		a = Action{Who: cleanLine(a.Who, maxWhoRunes), What: cleanLine(a.What, maxItemRunes), By: cleanLine(a.By, maxWhoRunes)}
		if a.What != "" && len(out.Actions) < maxCardItems {
			out.Actions = append(out.Actions, a)
		}
	}
	for _, s := range o.Sources {
		if s = cleanLine(s, maxItemRunes); s != "" && len(out.Sources) < maxCardItems {
			out.Sources = append(out.Sources, s)
		}
	}
	return out
}

// cleanText keeps printable text of at most n runes, newlines kept.
func cleanText(s string, n int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "�")))
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n]))
	}
	return s
}

// GuardOutcome runs the guard on every text of a card: the card as it would
// leave and everything caught, counted together.
func GuardOutcome(o Outcome, terms []string) (Outcome, redact.Counts) {
	caught := redact.Counts{}
	g := func(s string) string {
		out, c := Guard(s, terms)
		caught.Add(c)
		return out
	}
	r := Outcome{Version: o.Version, Decision: g(o.Decision)}
	for _, s := range o.Open {
		r.Open = append(r.Open, g(s))
	}
	for _, a := range o.Actions {
		r.Actions = append(r.Actions, Action{Who: g(a.Who), What: g(a.What), By: g(a.By)})
	}
	for _, s := range o.Sources {
		r.Sources = append(r.Sources, g(s))
	}
	return r, caught
}

// Text is a card as plain text that survives a paste into Slack or a
// message: no markup, one bullet per line.
func (o Outcome) Text(title string) string {
	var b strings.Builder
	if title != "" {
		b.WriteString(title)
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "Decision: %s\n", o.Decision)
	if len(o.Open) > 0 {
		b.WriteString("\nOpen points:\n")
		for _, s := range o.Open {
			fmt.Fprintf(&b, "• %s\n", s)
		}
	}
	if len(o.Actions) > 0 {
		b.WriteString("\nWho does what:\n")
		for _, a := range o.Actions {
			b.WriteString("• ")
			if a.Who != "" {
				b.WriteString(a.Who + ": ")
			}
			b.WriteString(a.What)
			if a.By != "" {
				b.WriteString(" (by " + a.By + ")")
			}
			b.WriteByte('\n')
		}
	}
	if len(o.Sources) > 0 {
		b.WriteString("\nSources:\n")
		for _, s := range o.Sources {
			fmt.Fprintf(&b, "• %s\n", s)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// Card is one version of a Talk's outcome card as GET /v1/talks/{id}
// answers it.
type Card struct {
	// Side is whose envelope proposed it, Seq and Hash that envelope's.
	Side    string  `json:"side"`
	Seq     int64   `json:"seq"`
	Hash    string  `json:"hash"`
	Version int     `json:"version"`
	Author  Author  `json:"author"`
	Outcome Outcome `json:"outcome"`
	At      int64   `json:"at"`
	// Current is the version people accept now: the highest, ties broken
	// by hash so both sides pick the same.
	Current bool `json:"current"`
	// AcceptedByMe and AcceptedByThem are each side's person accepting
	// this very version; Agreed is both.
	AcceptedByMe   bool `json:"accepted_by_me"`
	AcceptedByThem bool `json:"accepted_by_them"`
	Agreed         bool `json:"agreed"`
	// Text is the card as Copy for Slack copies it.
	Text string `json:"text"`
}

// cardsOf reads every version of the card out of a Talk's envelopes, oldest
// first, with each side's Accepts and the current version marked.
func cardsOf(envs []store.TalkEnvelope, goal string) []Card {
	cards := []Card{}
	accepts := map[string]map[string]bool{} // hash → side → accepted
	for _, env := range envs {
		var en Envelope
		if json.Unmarshal([]byte(env.Raw), &en) != nil {
			continue
		}
		switch {
		case en.Kind == KindOutcome && en.Outcome != nil:
			o := en.Outcome.Clean()
			cards = append(cards, Card{Side: env.Side, Seq: env.Seq, Hash: env.Hash, Version: o.Version, Author: en.Author, Outcome: o, At: env.At})
		case en.Kind == KindAccept && en.Accepts != "":
			if accepts[en.Accepts] == nil {
				accepts[en.Accepts] = map[string]bool{}
			}
			accepts[en.Accepts][env.Side] = true
		}
	}
	cur := -1
	for i, c := range cards {
		if cur < 0 || c.Version > cards[cur].Version || (c.Version == cards[cur].Version && c.Hash > cards[cur].Hash) {
			cur = i
		}
	}
	for i := range cards {
		c := &cards[i]
		c.Current = i == cur
		c.AcceptedByMe = accepts[c.Hash][store.TalkSideMe]
		c.AcceptedByThem = accepts[c.Hash][store.TalkSideThem]
		c.Agreed = c.AcceptedByMe && c.AcceptedByThem
		c.Text = c.Outcome.Text(cardTitle(goal, c.Version, c.Agreed))
	}
	sort.SliceStable(cards, func(i, j int) bool { return cards[i].Version < cards[j].Version })
	return cards
}

func cardTitle(goal string, version int, agreed bool) string {
	state := "proposed, not yet agreed"
	if agreed {
		state = "agreed by both"
	}
	return fmt.Sprintf("Outcome: %s (version %d, %s)", goal, version, state)
}

// currentCard is the current version, ok false when there is none.
func currentCard(envs []store.TalkEnvelope) (Card, bool) {
	for _, c := range cardsOf(envs, "") {
		if c.Current {
			return c, true
		}
	}
	return Card{}, false
}

// sameCard is two cards with the same words, whatever their versions.
func sameCard(a, b Outcome) bool {
	a.Version, b.Version = 0, 0
	x, _ := json.Marshal(a.Clean())
	y, _ := json.Marshal(b.Clean())
	return string(x) == string(y)
}

// nextVersion is one past the highest version held.
func nextVersion(envs []store.TalkEnvelope) int {
	n := 0
	for _, c := range cardsOf(envs, "") {
		n = max(n, c.Version)
	}
	return n + 1
}

// sendOutcomeTx queues one card version from this side, numbered one past
// the highest held; it moves no turn. It returns the version.
func (e *Engine) sendOutcomeTx(ctx context.Context, q store.Querier, t *store.Talk, o Outcome, a Author, how, caught string) (int, error) {
	envs, err := store.TalkEnvelopes(ctx, q, t.ID)
	if err != nil {
		return 0, err
	}
	o = o.Clean()
	if o.Decision == "" {
		return 0, ErrCard
	}
	if cur, ok := currentCard(envs); ok && a.Kind == "agent" && sameCard(cur.Outcome, o) {
		// An agent repeating the current card proposes nothing: a new
		// version would only clear the Accepts it has.
		return 0, nil
	}
	o.Version = nextVersion(envs)
	if o.Version > maxVersion {
		return 0, ErrCard
	}
	if _, err := e.sendTx(ctx, q, t, Envelope{Kind: KindOutcome, Outcome: &o, Author: a}, how, caught, 0); err != nil {
		return 0, err
	}
	return o.Version, nil
}

// cardNotice tells this side's owner a new card version is there: who
// proposed it and its number, never its text.
func (e *Engine) cardNotice(id string, version int, by string) {
	if e.opt.Notify == nil {
		return
	}
	t, err := store.GetTalk(context.Background(), e.opt.DB, id)
	if err != nil {
		return
	}
	who := nameOr(t.PersonName, "your partner")
	n := Notice{Talk: id, Person: t.Person, Hold: HoldOutcome, Title: "Talk with " + who + ": an outcome card"}
	if by == ByMe {
		n.Body = fmt.Sprintf("Your agent proposed version %d of the outcome card. Accept it or edit it.", version)
	} else {
		n.Body = fmt.Sprintf("%s's side proposed version %d of the outcome card. Accept it or edit it.", who, version)
	}
	e.log.Info("a talk has a new outcome card", "component", "talks", "talk", id, "version", version, "by", by)
	e.opt.Notify(n)
}

// ProposeOutcome sends this side's person's version of the card — a new
// card or an edit of the current one — through the guard: a card the guard
// catches is refused and nothing is sent. Every Accept so far was of an
// older version, so the new one needs both again.
func (e *Engine) ProposeOutcome(ctx context.Context, id string, o Outcome) (Card, error) {
	o = o.Clean()
	if o.Decision == "" {
		return Card{}, ErrCard
	}
	set := e.opt.Settings()
	if _, caught := GuardOutcome(o, set.NeverShare); caught.Total() > 0 {
		return Card{}, fmt.Errorf("%w: %s", ErrCaught, caught.String())
	}
	version := 0
	_, err := e.update(ctx, id, func(q store.Querier, t *store.Talk) error {
		if t.State == StateEnded {
			return ErrEnded
		}
		if t.State == StateInvited {
			return ErrState
		}
		if err := e.cardsGo(*t); err != nil {
			return err
		}
		var err error
		version, err = e.sendOutcomeTx(ctx, q, t, o, e.person(set), HowTyped, "")
		return err
	})
	if err != nil {
		return Card{}, err
	}
	e.wakeOutbox()
	e.changed(id, "outcome")
	return e.card(ctx, id, func(c Card) bool { return c.Version == version && c.Side == store.TalkSideMe })
}

// AcceptOutcome is this side's person accepting the current version, named
// by its hash: an Accept envelope for this side only. An older version, or
// one this side already accepted, is refused.
func (e *Engine) AcceptOutcome(ctx context.Context, id, hash string) (Card, error) {
	_, err := e.update(ctx, id, func(q store.Querier, t *store.Talk) error {
		if t.State == StateEnded {
			return ErrEnded
		}
		if err := e.cardsGo(*t); err != nil {
			return err
		}
		envs, err := store.TalkEnvelopes(ctx, q, t.ID)
		if err != nil {
			return err
		}
		cur, ok := currentCard(envs)
		if !ok || cur.Hash != hash {
			return ErrStale
		}
		if cur.AcceptedByMe {
			return ErrAccepted
		}
		_, err = e.sendTx(ctx, q, t, Envelope{Kind: KindAccept, Accepts: hash, Author: e.person(e.opt.Settings())}, HowTyped, "", 0)
		return err
	})
	if err != nil {
		return Card{}, err
	}
	e.wakeOutbox()
	e.changed(id, "outcome")
	return e.card(ctx, id, func(c Card) bool { return c.Hash == hash })
}

// OutcomeCard is one version of a Talk's card by its hash, and the Talk.
func (e *Engine) OutcomeCard(ctx context.Context, id, hash string) (Card, store.Talk, error) {
	t, err := store.GetTalk(ctx, e.opt.DB, id)
	if err != nil {
		return Card{}, t, err
	}
	c, err := e.card(ctx, id, func(c Card) bool { return c.Hash == hash })
	return c, t, err
}

func (e *Engine) card(ctx context.Context, id string, match func(Card) bool) (Card, error) {
	v, err := e.Get(ctx, id)
	if err != nil {
		return Card{}, err
	}
	for _, c := range v.Cards {
		if match(c) {
			return c, nil
		}
	}
	return Card{}, ErrStale
}

// readsCards says this side reads outcome cards (Options.Caps).
func (e *Engine) readsCards() bool {
	for _, x := range e.opt.Caps {
		if x == CapOutcome {
			return true
		}
	}
	return false
}

// capsTold is what this side tells the other it reads; nil for none.
func (e *Engine) capsTold() []string {
	if len(e.opt.Caps) == 0 {
		return nil
	}
	return e.opt.Caps
}

// cardsGo refuses a person's card or Accept toward a Caprock that reads
// none, or one that has not said yet.
func (e *Engine) cardsGo(t store.Talk) error {
	switch {
	case !e.readsCards() || t.TheirCaps == theirsNone:
		return ErrOldPeer
	case t.TheirCaps != theirsCards:
		return ErrPeerUnknown
	}
	return nil
}

// pendingCard is an agent's card kept while the other side's Caprock has
// not said yet whether it reads cards (store.Talk.PendingOutcome).
type pendingCard struct {
	Outcome Outcome `json:"outcome"`
	Author  Author  `json:"author"`
	How     string  `json:"how"`
	Caught  string  `json:"caught,omitempty"`
}

// offerCardTx sends an agent's card when the other side reads cards, keeps
// it while that is not known yet, and drops it toward a Caprock that reads
// none — so no envelope it would refuse ever waits in the outbox. It
// returns the version sent, 0 for none.
func (e *Engine) offerCardTx(ctx context.Context, q store.Querier, t *store.Talk, o Outcome, a Author, how, caught string) (int, error) {
	if !e.readsCards() {
		return 0, nil
	}
	switch t.TheirCaps {
	case theirsCards:
		v, err := e.sendOutcomeTx(ctx, q, t, o, a, how, caught)
		if errors.Is(err, ErrCardTooBig) {
			e.cardTooBig(t)
			return 0, nil
		}
		return v, err
	case theirsNone:
		e.log.Info("a talk card was not sent: the other side's Caprock does not read outcome cards", "component", "talks", "talk", t.ID)
		return 0, nil
	}
	b, err := json.Marshal(pendingCard{Outcome: o.Clean(), Author: a, How: how, Caught: caught})
	if err != nil {
		return 0, err
	}
	t.PendingOutcome = string(b)
	return 0, nil
}

// learnCapsTx records what the other side said it reads, and sends or
// drops the card kept while that was not known. It returns the version
// sent, 0 for none; the caller saves t and wakes the outbox.
func (e *Engine) learnCapsTx(ctx context.Context, q store.Querier, t *store.Talk, caps []string) (int, error) {
	theirs := theirsNone
	for _, c := range caps {
		if c == CapOutcome {
			theirs = theirsCards
		}
	}
	if t.TheirCaps == theirs {
		return 0, nil
	}
	t.TheirCaps = theirs
	pending := t.PendingOutcome
	t.PendingOutcome = ""
	if pending == "" || theirs != theirsCards || t.State == StateEnded {
		return 0, nil
	}
	var p pendingCard
	_ = json.Unmarshal([]byte(pending), &p) // an unreadable kept card has no decision, and is dropped
	if p.Outcome.Clean().Decision == "" {
		return 0, nil
	}
	// The guard again, with the never-share list as it is now: a hit holds
	// the card on its own, as it would leave, for the owner to send or drop.
	if red, caught := GuardOutcome(p.Outcome.Clean(), e.opt.Settings().NeverShare); caught.Total() > 0 {
		b, _ := json.Marshal(red)
		t.DraftOutcome, t.DraftCaught = string(b), caught.String()
		e.mu.Lock()
		e.heldCard = append(e.heldCard, t.ID)
		e.mu.Unlock()
		return 0, nil
	}
	v, err := e.sendOutcomeTx(ctx, q, t, p.Outcome, p.Author, p.How, p.Caught)
	if errors.Is(err, ErrCardTooBig) {
		e.cardTooBig(t)
		return 0, nil
	}
	return v, err
}

// cardHeld is a card held on its own: one kept while the other side's
// reads were not known, which the guard caught when it was finally sent.
// The Talk goes on; held/send sends the card as it would leave, held/drop
// drops it.
func cardHeld(t store.Talk) bool {
	return t.State != StateHeld && t.DraftOutcome != ""
}

// sendHeldCardTx sends a card held on its own, as it would leave.
func (e *Engine) sendHeldCardTx(ctx context.Context, q store.Querier, t *store.Talk) (int, error) {
	var o Outcome
	card, caught := t.DraftOutcome, t.DraftCaught
	t.DraftOutcome, t.DraftCaught = "", ""
	_ = json.Unmarshal([]byte(card), &o) // an unreadable held card has no decision, and is dropped
	if o.Clean().Decision == "" {
		return 0, nil
	}
	if err := e.cardsGo(*t); err != nil {
		return 0, err
	}
	set := e.opt.Settings()
	return e.sendOutcomeTx(ctx, q, t, o, Author{Kind: "agent", Name: set.Name, Agent: t.Agent, Model: t.Model}, HowFromHold, caught)
}

// cardTooBig drops a card too long to travel and tells the agent on its
// next turn; its message still goes.
func (e *Engine) cardTooBig(t *store.Talk) {
	e.log.Info("a talk card was too long to send and was dropped", "component", "talks", "talk", t.ID)
	t.Steer = "your last outcome card was too long to send and was not sent; your message went. If you propose one again, keep it short."
}

// answered reads what the other side said it reads from its answer to a
// delivery.
func (e *Engine) answered(ctx context.Context, id string, answer []byte) {
	var got Received
	if json.Unmarshal(answer, &got) != nil {
		return
	}
	if t, err := store.GetTalk(ctx, e.opt.DB, id); err != nil || t.TheirCaps == theirsOf(got.Caps) {
		return
	}
	proposed := 0
	_, err := e.update(ctx, id, func(q store.Querier, t *store.Talk) error {
		var err error
		proposed, err = e.learnCapsTx(ctx, q, t, got.Caps)
		return err
	})
	if err != nil {
		e.log.Warn("could not record what the other side reads", "component", "talks", "talk", id, "err", err)
		return
	}
	e.changed(id, "caps")
	if proposed > 0 {
		e.wakeOutbox()
		e.cardNotice(id, proposed, ByMe)
	}
	e.noticeHeldCards()
}

// noticeHeldCards tells the owner of each card the guard held on its own
// since the last call: the person and what was caught, never the card.
func (e *Engine) noticeHeldCards() {
	e.mu.Lock()
	ids := e.heldCard
	e.heldCard = nil
	e.mu.Unlock()
	for _, id := range ids {
		t, err := store.GetTalk(context.Background(), e.opt.DB, id)
		if err != nil || !cardHeld(t) {
			continue
		}
		e.log.Info("a talk card is held for its owner", "component", "talks", "talk", id, "caught", t.DraftCaught)
		e.changed(id, "held")
		if e.opt.Notify != nil {
			who := nameOr(t.PersonName, "your partner")
			e.opt.Notify(Notice{Talk: id, Person: t.Person, Hold: HoldRedaction, Title: "Talk with " + who + " is waiting for you",
				Body: "An outcome card your agent proposed was held: it holds " + strings.ReplaceAll(strings.ReplaceAll(t.DraftCaught, "_", " "), "=", ": ") + ". Send it redacted or drop it."})
		}
	}
}

func theirsOf(caps []string) string {
	for _, c := range caps {
		if c == CapOutcome {
			return theirsCards
		}
	}
	return theirsNone
}
