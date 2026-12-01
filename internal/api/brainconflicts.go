package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/store"
)

// Conflicting decisions in 2nd Brain (03-contracts.md § 2nd Brain,
// *Conflicts*; ADR-063 amended 2026-12-01): the list, and keeping one
// memory or dismissing the pair. Reading is open to a paired device;
// resolving is the machine's, like every other write to the brain.

// handleBrainConflicts is GET /v1/brain/conflicts?state=&limit=.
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
	list, err := store.ListBrainConflicts(ctx, db, qv.Get("state"), limit)
	if err != nil {
		s.brainErr(w, err)
		return
	}
	open, err := store.CountOpenBrainConflicts(ctx, db)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": list, "open": open})
}

// brainConflictBody is POST /v1/brain/conflicts/{id}: keep one memory, or
// dismiss the pair with an optional note.
type brainConflictBody struct {
	Action string `json:"action"`
	Keep   int64  `json:"keep"`
	Note   string `json:"note"`
}

// handleBrainConflictAction is POST /v1/brain/conflicts/{id}.
func (s *Server) handleBrainConflictAction(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": store.ErrBrainConflictNotFound.Error()})
		return
	}
	var b brainConflictBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&b); err != nil || (b.Action != "keep" && b.Action != "dismiss") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `body is {action: "keep", keep} or {action: "dismiss", note?}`})
		return
	}
	ctx := r.Context()
	now := s.d.Now().UnixMilli()
	var c store.BrainConflict
	err = s.d.Store.WithTx(ctx, func(q store.Querier) error {
		var err error
		if b.Action == "keep" {
			c, err = store.ResolveBrainConflict(ctx, q, id, b.Keep, now)
		} else {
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
	if b.Action == "keep" {
		other := c.A
		if c.Kept == c.A.ID {
			other = c.B
		}
		s.publishBrain(other, "changed")
	}
	if s.d.Bus != nil {
		open, _ := store.CountOpenBrainConflicts(ctx, s.d.Store.DB())
		s.d.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "conflicts", "open": open}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"conflict": c})
}
