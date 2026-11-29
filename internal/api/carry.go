package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/carry"
	"github.com/dspv/caprock/internal/pairing"
)

// Bringing sign-ins (ADR-113, internal/carry): the laptop brings its Git
// name and email and its GitHub CLI's and GitLab CLI's sign-ins to a
// computer linked to it, and has an SSH key made there for git — by itself
// when the computer's page opens with them missing, while Settings →
// Computers → *Bring my Git and GitHub/GitLab sign-ins to computers I link*
// is on (the default), or on a click when it is off.
//
// The values travel as Send secrets' do (ADR-107): this daemon reads them,
// posts them in one request through peers.Manager.Do — the end-to-end
// encrypted channel to that computer — and the computer hands them to its
// own CLI on standard input. The page never holds a token; no answer, log,
// event or file on either side carries one.

// Carrier is the daemon's side of it.
type Carrier interface {
	// CarryOffer is what this computer has to bring, read from files.
	CarryOffer() carry.Offer
	// CarryRead reads one item's values here for one send.
	CarryRead(ctx context.Context, what, host string) (carry.Payload, error)
	// CarryApply sets an item that arrived here.
	CarryApply(ctx context.Context, p carry.Payload) (carry.Result, error)
	// CarryRemove signs a forge's CLI out here.
	CarryRemove(ctx context.Context, what, host string) error
	// CarrySent is what was brought to computer id; CarryRecord keeps one.
	CarrySent(id string) []carry.Sent
	CarryRecord(id string, s carry.Sent) error
	// CarryAuto is the Settings switch: bring them by itself.
	CarryAuto() bool
}

// carryWait bounds one item: the channel, and there the CLI's own check of
// the token with its forge.
const carryWait = 90 * time.Second

// CarryState is GET /v1/machines/{id}/carry.
type CarryState struct {
	Auto  bool         `json:"auto"`
	Offer carry.Offer  `json:"offer"`
	Sent  []carry.Sent `json:"sent"`
}

func (s *Server) requireCarry(w http.ResponseWriter) bool {
	if s.d.Carry == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this build cannot bring sign-ins"})
		return false
	}
	return true
}

// handleCarryState is GET /v1/machines/{id}/carry: whether they are brought
// by itself, what this computer has to bring, and what was brought to that
// one. Loopback only. Names and hosts, never a token.
func (s *Server) handleCarryState(w http.ResponseWriter, r *http.Request) {
	if !s.machinesLocal(w, r) || !s.requireCarry(w) {
		return
	}
	id := r.PathValue("id")
	if _, err := s.d.Machines.Get(id); err != nil {
		writeJSON(w, machineErrStatus(err), map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, CarryState{Auto: s.d.Carry.CarryAuto(), Offer: s.d.Carry.CarryOffer(), Sent: s.d.Carry.CarrySent(id)})
}

// carryOnce is POST /v1/machines/{id}/carry's answer.
type carryOnce struct {
	Sent carry.Sent `json:"sent"`
	// Skipped: an automatic try that did nothing, because it was brought,
	// removed or tried and failed before (a click tries again).
	Skipped bool `json:"skipped,omitempty"`
}

// handleCarry is POST /v1/machines/{id}/carry {what, host?, auto?}: one item
// brought to that computer now. auto is the page's own try, refused while
// the switch is off and skipped for an item tried before; without it, the
// user's click, it always runs.
func (s *Server) handleCarry(w http.ResponseWriter, r *http.Request) {
	if !s.machinesLocal(w, r) || !s.requireCarry(w) {
		return
	}
	var body struct {
		What string `json:"what"`
		Host string `json:"host,omitempty"`
		Auto bool   `json:"auto,omitempty"`
	}
	if !decodeLimited(w, r, 1<<10, &body, `{"what": "git|github|gitlab|ssh_key", "host"?: "<gitlab host>", "auto"?: true}`) {
		return
	}
	id := r.PathValue("id")
	if _, err := s.d.Machines.Get(id); err != nil {
		writeJSON(w, machineErrStatus(err), map[string]string{"error": err.Error()})
		return
	}
	host := body.Host
	switch body.What {
	case carry.WhatGitHub:
		host = carry.GitHubHost
	case carry.WhatGit, carry.WhatSSHKey:
		host = ""
	}
	if body.Auto {
		if !s.d.Carry.CarryAuto() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "bringing sign-ins by itself is off in Settings → Computers"})
			return
		}
		if prev, ok := carry.Find(s.d.Carry.CarrySent(id), body.What, host); ok {
			writeJSON(w, http.StatusOK, carryOnce{Sent: prev, Skipped: true})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), carryWait)
	defer cancel()
	p, err := s.d.Carry.CarryRead(ctx, body.What, host)
	if errors.Is(err, carry.ErrNothing) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		s.carryFailed(w, id, body.What, host, body.Auto, http.StatusBadGateway, err.Error())
		return
	}
	if p.What == carry.WhatGitLab {
		host = p.Host
	}
	var got carry.Result
	status, msg := s.carryTo(ctx, id, "/v1/setup/carry", p, &got)
	if msg != "" {
		s.carryFailed(w, id, body.What, host, body.Auto, status, msg)
		return
	}
	sent := carry.Sent{What: body.What, Host: host, Detail: got.Detail}
	if err := s.d.Carry.CarryRecord(id, sent); err != nil && s.d.Log != nil {
		s.d.Log.Warn("could not keep what was brought", "component", "carry", "err", err)
	}
	if s.d.Log != nil {
		s.d.Log.Info("brought to another computer", "component", "carry", "machine", id, "what", body.What, "host", host, "auto", body.Auto)
	}
	writeJSON(w, http.StatusOK, carryOnce{Sent: sent})
}

// carryFailed answers a failed item; an automatic try's failure is kept, so
// the page does not try it again on every open.
func (s *Server) carryFailed(w http.ResponseWriter, id, what, host string, auto bool, status int, msg string) {
	if auto {
		_ = s.d.Carry.CarryRecord(id, carry.Sent{What: what, Host: host, Error: msg})
	}
	if s.d.Log != nil {
		s.d.Log.Info("could not bring to another computer", "component", "carry", "machine", id, "what", what, "host", host, "err", msg)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

// handleCarryRemove is POST /v1/machines/{id}/carry/remove {what, host?}:
// *Remove from <name>*, the forge's CLI signed out there.
func (s *Server) handleCarryRemove(w http.ResponseWriter, r *http.Request) {
	if !s.machinesLocal(w, r) || !s.requireCarry(w) {
		return
	}
	var body struct {
		What string `json:"what"`
		Host string `json:"host,omitempty"`
	}
	if !decodeLimited(w, r, 1<<10, &body, `{"what": "github|gitlab", "host"?: "<gitlab host>"}`) {
		return
	}
	if body.What == carry.WhatGitHub {
		body.Host = carry.GitHubHost
	}
	if body.What != carry.WhatGitHub && body.What != carry.WhatGitLab {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only a GitHub or GitLab sign-in is removed from there"})
		return
	}
	id := r.PathValue("id")
	if _, err := s.d.Machines.Get(id); err != nil {
		writeJSON(w, machineErrStatus(err), map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), carryWait)
	defer cancel()
	status, msg := s.carryTo(ctx, id, "/v1/setup/carry/remove", body, nil)
	if msg != "" {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	prev, _ := carry.Find(s.d.Carry.CarrySent(id), body.What, body.Host)
	prev.What, prev.Host, prev.Error, prev.Removed = body.What, body.Host, "", time.Now().UnixMilli()
	_ = s.d.Carry.CarryRecord(id, prev)
	if s.d.Log != nil {
		s.d.Log.Info("signed out on another computer", "component", "carry", "machine", id, "what", body.What, "host", body.Host)
	}
	writeJSON(w, http.StatusOK, carryOnce{Sent: prev})
}

// carryTo posts v to path on computer id through its channel and decodes
// the answer into out; a failure is a status and words, never the payload.
func (s *Server) carryTo(ctx context.Context, id, path string, v any, out any) (int, string) {
	payload, err := json.Marshal(v)
	if err != nil {
		return http.StatusInternalServerError, err.Error()
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://machine"+path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	res, err := s.d.Machines.Do(id, req)
	if err != nil {
		return machineErrStatus(err), err.Error()
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return http.StatusNotImplemented, "that computer runs a Caprock from before this: update Caprock there first"
	default:
		var refused struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &refused)
		if refused.Error == "" {
			refused.Error = http.StatusText(res.StatusCode)
		}
		status := res.StatusCode
		if status < 400 {
			status = http.StatusBadGateway
		}
		return status, refused.Error
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return http.StatusBadGateway, "that computer's answer did not say what it did"
		}
	}
	return http.StatusOK, ""
}

// carryCaller refuses anything but a computer allowed here (ADR-107's
// receiving rule): not this machine's own clients, not a phone.
func carryCaller(w http.ResponseWriter, r *http.Request) bool {
	dev := deviceFrom(r)
	if dev == nil || dev.Kind != pairing.KindMachine {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "this arrives only from a computer allowed here, through its link"})
		return false
	}
	return true
}

// handleSetupCarry is POST /v1/setup/carry {what, name?, email?, host?,
// user?, token?}: an item a computer allowed here brought, set here now.
// The answer names what was set; never the token.
func (s *Server) handleSetupCarry(w http.ResponseWriter, r *http.Request) {
	if !carryCaller(w, r) || !s.requireCarry(w) {
		return
	}
	var p carry.Payload
	if !decodeLimited(w, r, 16<<10, &p, `{"what": "git|github|gitlab|ssh_key", ...}`) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), carryWait)
	defer cancel()
	got, err := s.d.Carry.CarryApply(ctx, p)
	what, host := p.What, p.Host
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	if s.d.Log != nil {
		s.d.Log.Info("set what another computer brought", "component", "carry", "what", what, "host", strings.TrimSpace(host))
	}
	writeJSON(w, http.StatusOK, got)
}

// handleSetupCarryRemove is POST /v1/setup/carry/remove {what, host?}: the
// laptop's *Remove from <name>*.
func (s *Server) handleSetupCarryRemove(w http.ResponseWriter, r *http.Request) {
	if !carryCaller(w, r) || !s.requireCarry(w) {
		return
	}
	var body struct {
		What string `json:"what"`
		Host string `json:"host,omitempty"`
	}
	if !decodeLimited(w, r, 1<<10, &body, `{"what": "github|gitlab", "host"?: "<host>"}`) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), carryWait)
	defer cancel()
	if err := s.d.Carry.CarryRemove(ctx, body.What, body.Host); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"removed": true})
}
