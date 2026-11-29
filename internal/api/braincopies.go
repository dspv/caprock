package api

import (
	"errors"
	"net/http"

	"github.com/dspv/caprock/internal/obsidian"
	"github.com/dspv/caprock/internal/store"
)

// Copies of 2nd Brain written into the user's folders (ADR-117): machine-
// only, as vault configuration is — local paths, and files written.

func (s *Server) copyService(w http.ResponseWriter) *obsidian.Exporter {
	if s.d.BrainCopies == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "copies of 2nd Brain are not available in this build"})
	}
	return s.d.BrainCopies
}

func (s *Server) copyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrExportExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, store.ErrExportNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, obsidian.ErrNotFolder), errors.Is(err, obsidian.ErrNotAbsolute), errors.Is(err, obsidian.ErrBadSubfolder):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		s.fail(w, err)
	}
}

func (s *Server) handleBrainCopies(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListBrainExports(r.Context(), s.d.Store.DB())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"copies": list})
}

func (s *Server) handleAddBrainCopy(w http.ResponseWriter, r *http.Request) {
	x := s.copyService(w)
	if x == nil {
		return
	}
	var b struct {
		Dir       string `json:"dir"`
		Subfolder string `json:"subfolder"`
		Personal  bool   `json:"personal"`
	}
	if !vaultBody(w, r, &b) {
		return
	}
	e, result, err := x.Add(r.Context(), b.Dir, b.Subfolder, b.Personal)
	if err != nil {
		s.copyError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"copy": e, "result": result})
}

func (s *Server) handlePatchBrainCopy(w http.ResponseWriter, r *http.Request) {
	x := s.copyService(w)
	if x == nil {
		return
	}
	id, ok := brainID(w, r)
	if !ok {
		return
	}
	var b struct {
		On       *bool `json:"on"`
		Personal *bool `json:"personal"`
	}
	if !vaultBody(w, r, &b) {
		return
	}
	if b.On == nil && b.Personal == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "on or personal is required"})
		return
	}
	e, result, err := x.Set(r.Context(), id, b.On, b.Personal)
	if err != nil {
		s.copyError(w, err)
		return
	}
	out := map[string]any{"copy": e}
	if result != nil {
		out["result"] = result
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleWriteBrainCopy(w http.ResponseWriter, r *http.Request) {
	x := s.copyService(w)
	if x == nil {
		return
	}
	id, ok := brainID(w, r)
	if !ok {
		return
	}
	e, result, err := x.Write(r.Context(), id)
	if err != nil {
		s.copyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"copy": e, "result": result})
}

func (s *Server) handleRemoveBrainCopy(w http.ResponseWriter, r *http.Request) {
	x := s.copyService(w)
	if x == nil {
		return
	}
	id, ok := brainID(w, r)
	if !ok {
		return
	}
	result, err := x.Remove(r.Context(), id)
	if err != nil {
		s.copyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
