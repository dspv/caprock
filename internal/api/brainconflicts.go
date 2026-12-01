package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/store"
)

// Conflicting decisions in 2nd Brain (03-contracts.md § 2nd Brain,
// *Conflicts*; ADR-063 amended 2026-12-01): the list, and keeping one
// memory, writing a new rule that replaces both, or dismissing the pair.
// Reading is open to a paired device; resolving — and a rule's draft, which
// spends the daily limit — is the machine's, like every other write to the
// brain.

// handleBrainConflicts is GET /v1/brain/conflicts?state=&limit=&turn=1.
// turn=1 is the open conflicts next in line, at most
// store.BrainConflictsShown: what the screen shows.
func (s *Server) handleBrainConflicts(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	limit := 100
	if v := qv.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			s.failCode(w, http.StatusBadRequest, errors.New("limit is a positive number"))
			return
		}
		limit = min(n, store.BrainConflictsMax)
	}
	ctx := r.Context()
	db := s.d.Store.DB()
	var list []store.BrainConflict
	var err error
	if qv.Get("turn") == "1" {
		list, err = store.BrainConflictsTurn(ctx, db, min(limit, store.BrainConflictsShown))
	} else {
		list, err = store.ListBrainConflicts(ctx, db, qv.Get("state"), limit)
	}
	if err != nil {
		s.brainErr(w, err)
		return
	}
	open, err := store.CountOpenBrainConflicts(ctx, db)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": list, "open": open, "shown": store.BrainConflictsShown})
}

// brainConflictBody is POST /v1/brain/conflicts/{id}: keep one memory,
// write a new rule that replaces both, or dismiss the pair with an
// optional note.
type brainConflictBody struct {
	Action  string `json:"action"`
	Keep    int64  `json:"keep"`
	Note    string `json:"note"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// brainRuleTextBytes bounds a new rule's title and text as sent, before
// they are clipped to a memory's.
const brainRuleTextBytes = 16 << 10

// handleBrainConflictAction is POST /v1/brain/conflicts/{id}.
func (s *Server) handleBrainConflictAction(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": store.ErrBrainConflictNotFound.Error()})
		return
	}
	var b brainConflictBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 2*brainRuleTextBytes+(4<<10))).Decode(&b); err != nil || (b.Action != "keep" && b.Action != "dismiss" && b.Action != "rule") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `body is {action: "keep", keep}, {action: "rule", title, summary?} or {action: "dismiss", note?}`})
		return
	}
	if b.Action == "rule" {
		for _, v := range []string{b.Title, b.Summary} {
			if len(v) > brainRuleTextBytes || strings.ContainsRune(v, 0) || !utf8.ValidString(v) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the rule holds text that cannot be stored"})
				return
			}
		}
		if strings.TrimSpace(b.Title) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the new rule needs a title"})
			return
		}
	}
	ctx := r.Context()
	now := s.d.Now().UnixMilli()
	var c store.BrainConflict
	var rule store.BrainNode
	err = s.d.Store.WithTx(ctx, func(q store.Querier) error {
		var err error
		switch b.Action {
		case "keep":
			c, err = store.ResolveBrainConflict(ctx, q, id, b.Keep, now)
		case "rule":
			c, rule, err = store.RuleBrainConflict(ctx, q, id, b.Title, b.Summary, now)
		default:
			c, err = store.DismissBrainConflict(ctx, q, id, b.Note, now)
		}
		return err
	})
	switch {
	case errors.Is(err, store.ErrBrainConflictNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, store.ErrBrainConflictClosed):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		s.brainErr(w, err)
		return
	}
	switch b.Action {
	case "keep":
		other := c.A
		if c.Kept == c.A.ID {
			other = c.B
		}
		s.publishBrain(other, "changed")
	case "rule":
		s.publishBrain(rule, "added")
		s.publishBrain(c.A, "changed")
		s.publishBrain(c.B, "changed")
	}
	if s.d.Bus != nil {
		open, _ := store.CountOpenBrainConflicts(ctx, s.d.Store.DB())
		s.d.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "conflicts", "open": open}})
	}
	out := map[string]any{"conflict": c}
	if b.Action == "rule" {
		out["node"] = rule
	}
	writeJSON(w, http.StatusOK, out)
}

// handleBrainConflictDraft is POST /v1/brain/conflicts/{id}/draft: a new
// rule replacing both decisions, written by the reader in use within the
// daily limit — or none, with why, and the editor opens empty. Only an open
// conflict has one.
func (s *Server) handleBrainConflictDraft(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": store.ErrBrainConflictNotFound.Error()})
		return
	}
	c, err := store.GetBrainConflict(r.Context(), s.d.Store.DB(), id)
	switch {
	case errors.Is(err, store.ErrBrainConflictNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case err != nil:
		s.fail(w, err)
		return
	case c.State != store.BrainConflictOpen:
		writeJSON(w, http.StatusConflict, map[string]string{"error": store.ErrBrainConflictClosed.Error()})
		return
	}
	d := BrainRuleDraft{Why: "off"}
	if s.d.BrainAuto != nil {
		d = s.d.BrainAuto.DraftRule(r.Context(), c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": d})
}
