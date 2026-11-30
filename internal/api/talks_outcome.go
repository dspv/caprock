package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/talks"
)

// The outcome card of a Talk (ADR-110 P2, 03-contracts.md § Talks): the
// owner proposes or edits a version, accepts the current one for this side,
// and keeps one in this machine's 2nd Brain. The owner's routes, reached on
// this machine and from the owner's phone with control (controllerRoutes);
// a person never reaches them.

// handleTalkOutcome is this side's person proposing a version of the
// outcome card — a first one, or an edit of the current one. It goes
// through the guard: caught is 422 and nothing leaves.
func (s *Server) handleTalkOutcome(w http.ResponseWriter, r *http.Request) {
	if !s.talksOn(w, r) {
		return
	}
	var o talks.Outcome
	if err := readBody(w, r, 256<<10, &o); err != nil { // the engine measures the card as it travels
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"decision": "…", "open": ["…"], "actions": [{"who", "what", "by"}], "sources": ["…"]}`))
		return
	}
	c, err := s.d.Talks.Engine().ProposeOutcome(r.Context(), r.PathValue("id"), o)
	if err != nil {
		s.talkFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// cardHash reads {"hash": "…"}, the version a button acts on.
func (s *Server) cardHash(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		Hash string `json:"hash"`
	}
	if err := readBody(w, r, 4<<10, &req); err != nil || strings.TrimSpace(req.Hash) == "" {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"hash": "<the version's hash>"}`))
		return "", false
	}
	return strings.TrimSpace(req.Hash), true
}

// handleTalkOutcomeAccept is this side's person accepting the current
// version, named by its hash: for this side only.
func (s *Server) handleTalkOutcomeAccept(w http.ResponseWriter, r *http.Request) {
	if !s.talksOn(w, r) {
		return
	}
	hash, ok := s.cardHash(w, r)
	if !ok {
		return
	}
	c, err := s.d.Talks.Engine().AcceptOutcome(r.Context(), r.PathValue("id"), hash)
	if err != nil {
		s.talkFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// handleTalkOutcomeKeep is Keep in 2nd Brain: one version of the card
// filed as a decision in this machine's 2nd Brain, the Talk named as its
// source. It is written here only and never sent to the other side.
func (s *Server) handleTalkOutcomeKeep(w http.ResponseWriter, r *http.Request) {
	if !s.talksOn(w, r) {
		return
	}
	hash, ok := s.cardHash(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	c, t, err := s.d.Talks.Engine().OutcomeCard(ctx, r.PathValue("id"), hash)
	if err != nil {
		s.talkFail(w, err)
		return
	}
	n := talkCardMemory(c, t)
	now := s.d.Now().UnixMilli()
	var out store.BrainNode
	var created bool
	err = s.d.Store.WithTx(ctx, func(q store.Querier) error {
		var err error
		out, created, err = store.InsertBrainNode(ctx, q, n, now)
		if err != nil {
			return err
		}
		tid, err := store.EnsureBrainEntity(ctx, q, store.BrainTopic, "Talks", store.BrainSource{}, true, 0, now)
		if err != nil {
			return err
		}
		if err := store.LinkBrain(ctx, q, out.ID, tid, store.EdgePartOf, 1, now); err != nil {
			return err
		}
		if c.Side == store.TalkSideMe || t.PersonName == "" {
			return nil
		}
		// A card the partner proposed names them, its author.
		pid, err := store.EnsureBrainEntity(ctx, q, store.BrainPerson, t.PersonName, store.BrainSource{}, false, 0, now)
		if err != nil {
			return err
		}
		return store.LinkBrain(ctx, q, out.ID, pid, store.EdgeMentions, 1, now)
	})
	if err != nil {
		s.brainErr(w, err)
		return
	}
	if created {
		s.publishBrain(out, "added")
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": out, "created": created})
}

// talkCardMemory is a card version as a 2nd Brain memory: the decision as
// its title, and in its summary who proposed it, the Talk it came from (the
// person, the goal, its address in Caprock), the version and whether both
// agreed, then who does what and the open points. A card this side
// proposed is the owner's own (manual); one the partner proposed is not —
// it is filed as their proposal, an idea until both agreed it, never as a
// decision the owner wrote.
func talkCardMemory(c talks.Card, t store.Talk) store.BrainNode {
	who := t.PersonName
	if who == "" {
		who = "a partner"
	}
	state := "not yet agreed"
	if c.Agreed {
		state = "agreed by both"
	}
	mine := c.Side == store.TalkSideMe
	author := "you"
	switch {
	case mine && c.Author.Kind == "agent":
		author = "your agent"
	case !mine && c.Author.Kind == "agent":
		author = who + "'s agent"
	case !mine:
		author = who
	}
	kind := store.BrainDecision
	if !mine && !c.Agreed {
		kind = store.BrainIdea
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Proposed by %s in the Talk with %s about %q (#/talks/%s), outcome card version %d, %s.", author, who, t.Goal, t.ID, c.Version, state)
	for _, a := range c.Outcome.Actions {
		b.WriteString(" ")
		if a.Who != "" {
			b.WriteString(a.Who + ": ")
		}
		b.WriteString(a.What)
		if a.By != "" {
			b.WriteString(" (by " + a.By + ")")
		}
		b.WriteString(".")
	}
	if len(c.Outcome.Open) > 0 {
		b.WriteString(" Open: " + strings.Join(c.Outcome.Open, "; ") + ".")
	}
	return store.BrainNode{Kind: kind, Title: c.Outcome.Decision, Summary: b.String(), Manual: mine}
}
