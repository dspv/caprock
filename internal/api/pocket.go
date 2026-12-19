package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/dspv/caprock/internal/pocket"
)

// Pocket in 2nd Brain (ADR-128 amended 2026-12-19; 03-contracts.md § Pocket).
// Every route is machine-only: a paired device is refused by the gate, as for
// Omi. Connecting holds a key to the user's Pocket account.

func (s *Server) pocketService(w http.ResponseWriter) *pocket.Service {
	if s.d.Pocket == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Pocket is not available in this build"})
	}
	return s.d.Pocket
}

func (s *Server) handlePocketStatus(w http.ResponseWriter, r *http.Request) {
	svc := s.pocketService(w)
	if svc == nil {
		return
	}
	writeJSON(w, http.StatusOK, svc.Status(r.Context()))
}

func (s *Server) handlePocketKey(w http.ResponseWriter, r *http.Request) {
	svc := s.pocketService(w)
	if svc == nil {
		return
	}
	var b struct {
		Key string `json:"key"`
	}
	if !vaultBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := svc.SetKey(ctx, b.Key); err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, pocket.ErrBadKey) {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, svc.Status(r.Context()))
}

func (s *Server) handlePocketRead(w http.ResponseWriter, r *http.Request) {
	svc := s.pocketService(w)
	if svc == nil {
		return
	}
	if !svc.Status(r.Context()).Connected {
		writeJSON(w, http.StatusConflict, map[string]string{"error": pocket.ErrNotConnected.Error()})
		return
	}
	svc.ReadSoon()
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

func (s *Server) handlePocketDisconnect(w http.ResponseWriter, r *http.Request) {
	svc := s.pocketService(w)
	if svc == nil {
		return
	}
	n, err := svc.Disconnect(r.Context(), r.URL.Query().Get("memories") == "1")
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"disconnected": true, "removed": n})
}
