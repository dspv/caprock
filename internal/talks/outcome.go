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
)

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
	if raw, _ := json.Marshal(o); len(raw) > MaxBody {
		return Card{}, ErrCard
	}
	version := 0
	_, err := e.update(ctx, id, func(q store.Querier, t *store.Talk) error {
		if t.State == StateEnded {
			return ErrEnded
		}
		if t.State == StateInvited {
			return ErrState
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
