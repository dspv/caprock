package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/dspv/caprock/internal/brainbackup"
	"github.com/dspv/caprock/internal/store"
)

// 2nd Brain's cloud backup (ADR-119; 03-contracts.md § 2nd Brain cloud
// backup). Off until the user turns it on in Settings → 2nd Brain; what
// leaves the machine is ciphertext under a key made here, which never
// leaves it. Every route is loopback only: the recovery key is shown and
// typed here, and a paired phone has none of these on its allowlist.

func (s *Server) brainBackupLocal(w http.ResponseWriter, r *http.Request) bool {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("the 2nd Brain backup is set up on the computer Caprock runs on"))
		return false
	}
	if s.d.BrainBackup == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this build has no 2nd Brain backup"))
		return false
	}
	return true
}

// handleBrainBackup is GET /v1/brain/backup: the switch and the last backup.
func (s *Server) handleBrainBackup(w http.ResponseWriter, r *http.Request) {
	if !s.brainBackupLocal(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, s.d.BrainBackup.Status(r.Context()))
}

// brainBackupBody is what the actions take; each reads the fields it needs.
type brainBackupBody struct {
	// Key is a recovery key typed for list and restore; "" uses this
	// computer's own.
	Key string `json:"key"`
	ID  string `json:"id"`
	// Mode is merge (the default) or replace.
	Mode string `json:"mode"`
	// Keep adopts the typed key for this computer's own backups.
	Keep bool `json:"keep"`
	// Period is subscribe's month or year.
	Period string `json:"period"`
}

// backupFailCode is the status a backup error answers with.
func backupFailCode(err error) int {
	switch {
	case errors.Is(err, brainbackup.ErrBadKey), errors.Is(err, brainbackup.ErrOpen), errors.Is(err, brainbackup.ErrFormat),
		errors.Is(err, store.ErrBrainSnapshotFormat):
		return http.StatusUnprocessableEntity
	case errors.Is(err, brainbackup.ErrNoBackup):
		return http.StatusNotFound
	case errors.Is(err, brainbackup.ErrNotOpen), errors.Is(err, brainbackup.ErrNotOnSale):
		return http.StatusServiceUnavailable
	case errors.Is(err, brainbackup.ErrNotSubscribed):
		return http.StatusPaymentRequired
	}
	return http.StatusBadGateway
}

// handleBrainBackupAction is POST /v1/brain/backup/{action}:
//
//	on       {key?} — key is the new recovery key, shown once; absent when an
//	         existing key carries on
//	confirm  the user saved the key: the backup is on
//	off      stop; the key and the cloud copies stay
//	now      back up at once
//	key      {key}: reveal the key kept here
//	list     {key?} → the backups that key opens
//	restore  {key?, id, mode: merge|replace, keep} → what it did
//	subscribe {period: month|year} → {url, status}: the payment link to
//	         open, carrying this computer's subscription hash (2nd Brain Cloud)
//	refresh  ask caprock.dev about the subscription now → status
//	sync     one cloud sync round now → {result, status}
func (s *Server) handleBrainBackupAction(w http.ResponseWriter, r *http.Request) {
	if !s.brainBackupLocal(w, r) {
		return
	}
	var b brainBackupBody
	if r.ContentLength != 0 {
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&b); err != nil && !errors.Is(err, io.EOF) {
			s.failCode(w, http.StatusBadRequest, errors.New("bad JSON"))
			return
		}
	}
	bb, ctx := s.d.BrainBackup, r.Context()
	switch r.PathValue("action") {
	case "on":
		key, err := bb.TurnOn(ctx)
		if err != nil {
			s.failCode(w, http.StatusInternalServerError, err)
			return
		}
		out := map[string]any{"status": bb.Status(ctx)}
		if key != "" {
			out["key"] = key
		}
		writeJSON(w, http.StatusOK, out)
	case "confirm":
		if err := bb.Confirm(ctx); err != nil {
			s.failCode(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, bb.Status(ctx))
	case "off":
		if err := bb.TurnOff(); err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, bb.Status(ctx))
	case "now":
		st, err := bb.BackupNow(ctx)
		if err != nil {
			s.failCode(w, backupFailCode(err), err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	case "key":
		key, err := bb.RevealKey(ctx)
		if err != nil {
			s.failCode(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"key": key})
	case "list":
		l, err := bb.List(ctx, b.Key)
		if err != nil {
			s.failCode(w, backupFailCode(err), err)
			return
		}
		writeJSON(w, http.StatusOK, l)
	case "restore":
		if b.Mode != "" && b.Mode != "merge" && b.Mode != "replace" {
			s.failCode(w, http.StatusBadRequest, errors.New("mode is merge or replace"))
			return
		}
		if !brainbackup.ID.MatchString(b.ID) {
			s.failCode(w, http.StatusBadRequest, errors.New("id names a backup from the list"))
			return
		}
		res, err := bb.Restore(ctx, b.Key, b.ID, b.Mode == "replace", b.Keep)
		if err != nil {
			s.failCode(w, backupFailCode(err), err)
			return
		}
		// The graph changed under every open screen.
		s.publishBrain(store.BrainNode{}, "changed")
		writeJSON(w, http.StatusOK, res)
	case "subscribe":
		u, err := bb.Subscribe(ctx, b.Period)
		if err != nil {
			code := backupFailCode(err)
			if b.Period != "month" && b.Period != "year" {
				code = http.StatusBadRequest
			}
			s.failCode(w, code, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"url": u, "status": bb.Status(ctx)})
	case "refresh":
		if _, err := bb.Refresh(ctx); err != nil {
			s.failCode(w, backupFailCode(err), err)
			return
		}
		writeJSON(w, http.StatusOK, bb.Status(ctx))
	case "sync":
		res, err := bb.SyncNow(ctx)
		if err != nil {
			s.failCode(w, backupFailCode(err), err)
			return
		}
		if res.Added+res.Updated+res.Deleted > 0 {
			s.publishBrain(store.BrainNode{}, "changed")
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": res, "status": bb.Status(ctx)})
	default:
		s.failCode(w, http.StatusNotFound, errors.New("unknown backup action"))
	}
}

// handleBrainBackupDelete is DELETE /v1/brain/backup/cloud: every backup of
// this computer's key leaves the server, and the key leaves this computer.
func (s *Server) handleBrainBackupDelete(w http.ResponseWriter, r *http.Request) {
	if !s.brainBackupLocal(w, r) {
		return
	}
	if err := s.d.BrainBackup.DeleteCloud(r.Context()); err != nil {
		s.failCode(w, backupFailCode(err), err)
		return
	}
	writeJSON(w, http.StatusOK, s.d.BrainBackup.Status(r.Context()))
}
