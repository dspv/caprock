package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/dspv/caprock/internal/brain"
)

// A project's instructions drafted by 2nd Brain's reader (ADR-122; contract
// in 03-contracts.md § Projects and shells): one draft at a time per
// project, kept for review until Save (a PATCH of defaults.system_prompt) or
// Dismiss. Nothing here ever changes the instructions themselves. The
// machine's own: a paired device reaches none of these routes.

// InstructionDrafts is brain.Instructions, wired by the daemon. Nil in
// builds and tests without it.
type InstructionDrafts interface {
	// Draft writes a draft now and keeps it pending when one was written.
	Draft(ctx context.Context, id int64) (brain.InstructionsDraft, error)
	// Pending is the draft waiting for review, and whether one is being
	// written now.
	Pending(ctx context.Context, id int64) (*brain.InstructionsDraft, bool, error)
	// Dismiss clears the pending draft and stops one being written.
	Dismiss(ctx context.Context, id int64) error
	// Saved is told the instructions were saved.
	Saved(ctx context.Context, id int64)
}

func (s *Server) requireDrafts(w http.ResponseWriter) bool {
	if s.d.InstructionDrafts == nil || s.d.Projects == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "drafting instructions is unavailable"})
		return false
	}
	return true
}

// handleInstructionsDraft is POST /v1/projects/{id}/instructions/draft: one
// draft, written now by the reader 2nd Brain reads with. It answers when
// the reader has; a client that goes away (Cancel) stops it.
func (s *Server) handleInstructionsDraft(w http.ResponseWriter, r *http.Request) {
	if !s.requireDrafts(w) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such project"})
		return
	}
	d, err := s.d.InstructionDrafts.Draft(r.Context(), id)
	switch {
	case errors.Is(err, brain.ErrNoProject):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, brain.ErrDraftRunning):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, context.Canceled):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the draft was cancelled"})
	case err != nil:
		s.fail(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"draft": d})
	}
}

// handleInstructionsPending is GET /v1/projects/{id}/instructions/draft:
// the draft waiting for review (null when none) and whether one is being
// written.
func (s *Server) handleInstructionsPending(w http.ResponseWriter, r *http.Request) {
	if !s.requireDrafts(w) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such project"})
		return
	}
	d, running, err := s.d.InstructionDrafts.Pending(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": d, "running": running})
}

// handleInstructionsDismiss is DELETE /v1/projects/{id}/instructions/draft:
// the pending draft is dropped, and one being written is stopped.
func (s *Server) handleInstructionsDismiss(w http.ResponseWriter, r *http.Request) {
	if !s.requireDrafts(w) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such project"})
		return
	}
	if err := s.d.InstructionDrafts.Dismiss(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
