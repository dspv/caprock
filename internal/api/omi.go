package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/store"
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

// omiMoreBody says whether to read conversations and to-dos too.
type omiMoreBody struct {
	More bool `json:"more"`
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
	var b omiMoreBody
	if !vaultBody(w, r, &b) {
		return
	}
	authURL, flow := svc.StartSignIn(port, b.More)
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
	omi.ResultPage(w, http.StatusOK, true, "Caprock is reading your Omi into 2nd Brain. You can close this tab and go back to Caprock.")
}

func (s *Server) handleOmiKey(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	var b struct {
		Key string `json:"key"`
		omiMoreBody
	}
	if !vaultBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := svc.SetKey(ctx, b.Key, b.More); err != nil {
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

// handleOmiMore switches conversations and to-dos on or off; off with remove
// also deletes those already here.
func (s *Server) handleOmiMore(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	var b struct {
		On     bool `json:"on"`
		Remove bool `json:"remove"`
	}
	if !vaultBody(w, r, &b) {
		return
	}
	if _, err := svc.SetMore(r.Context(), b.On, b.Remove); err != nil {
		if errors.Is(err, omi.ErrNotConnected) || errors.Is(err, omi.ErrNeedsSignIn) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, svc.Status(r.Context()))
}

// handleOmiConversation opens the Omi conversation behind a memory: its whole
// summary and, with ?transcript=1, a page of what was said, read from Omi now
// and kept nowhere.
func (s *Server) handleOmiConversation(w http.ResponseWriter, r *http.Request) {
	svc := s.omiService(w)
	if svc == nil {
		return
	}
	id, ok := brainID(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	q := r.URL.Query()
	c, err := svc.Conversation(ctx, id, q.Get("transcript") == "1", q.Get("cursor"))
	if err != nil {
		s.brainErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleOmiTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := store.ListOmiTasks(r.Context(), s.d.Store.DB())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

// handleOmiTaskIssue makes a GitHub issue from one Omi to-do, on the user's
// click, with the title and text the screen showed. One to-do makes one
// issue: asked again, it answers with the first.
func (s *Server) handleOmiTaskIssue(w http.ResponseWriter, r *http.Request) {
	if !s.requireGitHub(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad id"})
		return
	}
	var b struct {
		ProjectID int64  `json:"project_id"`
		Title     string `json:"title"`
		Body      string `json:"body"`
	}
	if !changeBody(w, r, &b) {
		return
	}
	s.omiIssueMu.Lock()
	defer s.omiIssueMu.Unlock()
	// Once GitHub has been asked, a closed tab must not lose the answer.
	ctx := context.WithoutCancel(r.Context())
	t, err := store.GetOmiTask(ctx, s.d.Store.DB(), id)
	if errors.Is(err, store.ErrOmiTaskNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if t.Issue == nil {
		var made github.NewIssue
		made, err = s.d.GitHub.CreateIssue(ctx, b.ProjectID, b.Title, b.Body)
		if err != nil {
			githubFail(w, err)
			return
		}
		t.Issue = &store.OmiTaskIssue{Repo: made.Repo, Number: made.Number, URL: made.URL}
		if err := store.SetOmiTaskIssue(ctx, s.d.Store.DB(), id, *t.Issue); err != nil {
			s.fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, t)
}
