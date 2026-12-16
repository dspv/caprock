package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/omi"
)

// Omi in 2nd Brain (ADR-128; 03-contracts.md § Omi). Every route is
// machine-only: a paired device is refused by the gate, as for vaults.
// Connecting holds a credential to the user's Omi account, and the sign-in
// has to come back to this computer's loopback.

func (s *Server) omiService(w http.ResponseWriter) *omi.Service {
	if s.d.Omi == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Omi is not available in this build"})
	}
	return s.d.Omi
}

func (s *Server) handleOmiStatus(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	writeJSON(w, http.StatusOK, svc.Status(r.Context()))
}

// omiLoopbackPort is the port of a request that reached the daemon by a
// loopback name, or "" when it came another way: Omi sends the browser back
// to this computer's loopback, which only a browser here can reach.
func omiLoopbackPort(r *http.Request) string {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || port == "" {
		return ""
	}
	h := strings.ToLower(strings.Trim(host, "[]"))
	if h == "localhost" {
		return port
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return port
	}
	return ""
}

func (s *Server) handleOmiStart(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	port := omiLoopbackPort(r)
	if port == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "connect Omi on the computer Caprock runs on: the browser has to come back to it"})
		return
	}
	authURL, flow := svc.StartSignIn(port)
	writeJSON(w, http.StatusOK, map[string]string{"auth_url": authURL, "flow": flow})
}

func (s *Server) handleOmiFlow(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	writeJSON(w, http.StatusOK, svc.SignInStatus(r.URL.Query().Get("id")))
}

// handleOmiCallback is where Omi's consent page sends the browser. It is a
// top-level navigation from Omi's site, admitted past the cross-site guard
// only as a GET on a loopback Host (csrf.go); the random, single-use,
// ten-minute state is its CSRF protection (RFC 6749 §10.12).
func (s *Server) handleOmiCallback(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	if omiLoopbackPort(r) == "" {
		omi.ResultPage(w, http.StatusForbidden, false, "This page only works on the computer Caprock runs on.")
		return
	}
	q := r.URL.Query()
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	err := svc.Finish(ctx, q.Get("state"), q.Get("code"), q.Get("iss"), q.Get("error"), q.Get("error_description"))
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, omi.ErrFlowUnknown) {
			code = http.StatusBadRequest
		}
		omi.ResultPage(w, code, false, err.Error())
		return
	}
	omi.ResultPage(w, http.StatusOK, true, "Caprock is reading your Omi memories into 2nd Brain. You can close this tab and go back to Caprock.")
}

func (s *Server) handleOmiKey(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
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
		if errors.Is(err, omi.ErrBadKey) {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, svc.Status(r.Context()))
}

func (s *Server) handleOmiRead(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	st := svc.Status(r.Context())
	if !st.Connected {
		writeJSON(w, http.StatusConflict, map[string]string{"error": omi.ErrNotConnected.Error()})
		return
	}
	svc.ReadSoon()
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

func (s *Server) handleOmiDisconnect(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	memories := r.URL.Query().Get("memories") == "1"
	n, err := svc.Disconnect(r.Context(), memories)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"disconnected": true, "removed": n})
}
