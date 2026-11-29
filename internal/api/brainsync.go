package api

import (
	"context"
	"net/http"

	"github.com/dspv/caprock/internal/brainsync"
	"github.com/dspv/caprock/internal/pairing"
)

// BrainSync is one 2nd Brain across the user's own linked computers
// (ADR-118; 03-contracts.md § 2nd Brain across computers).
type BrainSync interface {
	// Serve answers the home's round, from a computer allowed here.
	Serve(ctx context.Context, caller brainsync.Caller, req brainsync.Request) (brainsync.Response, error)
	// Status is how this computer shares its brain.
	Status(ctx context.Context) (brainsync.Status, error)
	// SetHome picks the computer this one takes as its home; "" is the
	// first allowed.
	SetHome(device string) error
	// SyncNow runs a round with every linked computer now and answers the
	// status after it.
	SyncNow(ctx context.Context) (brainsync.Status, error)
}

// brainSyncBodyMax is the most a round's request may hold: a page of 200
// memories with their links is far below it.
const brainSyncBodyMax = 16 << 20

// handleBrainSync is POST /v1/brain/sync: the home's round. Only a computer
// allowed here, through its link — never a phone, never this machine's own
// clients.
func (s *Server) handleBrainSync(w http.ResponseWriter, r *http.Request) {
	dev := deviceFrom(r)
	if dev == nil || dev.Kind != pairing.KindMachine || dev.Pending {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "this arrives only from a computer allowed here, through its link"})
		return
	}
	if s.d.BrainSync == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this build does not share 2nd Brain"})
		return
	}
	var req brainsync.Request
	if !decodeLimited(w, r, brainSyncBodyMax, &req, `{"from": {"id", "name"}, "after": 0, "batch"?: {...}}`) {
		return
	}
	res, err := s.d.BrainSync.Serve(r.Context(), brainsync.Caller{Device: dev.ID, Name: dev.Name}, req)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleBrainSyncStatus is GET /v1/brain/sync.
func (s *Server) handleBrainSyncStatus(w http.ResponseWriter, r *http.Request) {
	if s.d.BrainSync == nil {
		writeJSON(w, http.StatusOK, brainsync.Status{Homes: []brainsync.HomeChoice{}, Readers: []brainsync.MachineState{}})
		return
	}
	st, err := s.d.BrainSync.Status(r.Context())
	if err != nil {
		s.failCode(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleBrainSyncHome is PUT /v1/brain/sync/home {device}: this machine's
// own choice, never a paired device's.
func (s *Server) handleBrainSyncHome(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "the home is chosen on this computer"})
		return
	}
	if s.d.BrainSync == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this build does not share 2nd Brain"})
		return
	}
	var body struct {
		Device string `json:"device"`
	}
	if !decodeLimited(w, r, 1<<10, &body, `{"device": "<device id>" | ""}`) {
		return
	}
	if err := s.d.BrainSync.SetHome(body.Device); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.handleBrainSyncStatus(w, r)
}

// handleBrainSyncNow is POST /v1/brain/sync/now: a round with every
// computer this one links, now (Settings' *Sync now*). This machine's own.
func (s *Server) handleBrainSyncNow(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "a round is started on this computer"})
		return
	}
	if s.d.BrainSync == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this build does not share 2nd Brain"})
		return
	}
	st, err := s.d.BrainSync.SyncNow(r.Context())
	if err != nil {
		s.failCode(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}
