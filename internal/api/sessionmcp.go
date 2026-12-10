package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/mcpreg"
	"github.com/dspv/caprock/internal/store"
)

// sessionMCPResponse is GET /v1/sessions/{id}/mcp.
type sessionMCPResponse struct {
	Agent string `json:"agent"`
	// Supported is false for an agent other than Claude Code: the list is
	// Claude Code's.
	Supported bool `json:"supported"`
	agents.MCPList
	// CodexHelper is the Connectors section's *Codex as a helper* switch
	// (#1351): on when Caprock's own helper (`codex: <caprock> mcp codex`)
	// is listed — and then it is left out of Servers — and whether Codex is
	// installed and signed in here. Absent from an older Caprock.
	CodexHelper *agents.CodexHelper `json:"codex_helper,omitempty"`
}

// handleSessionMCP is GET /v1/sessions/{id}/mcp[?refresh=1] → the MCP servers
// and claude.ai connectors the session sees, with their state, from `claude
// mcp list` run here in its folder on its sign-in (#1345). A session on
// another computer is asked through /v1/m/{machine}/v1/sessions/{id}/mcp,
// which that computer's daemon answers.
func (s *Server) handleSessionMCP(w http.ResponseWriter, r *http.Request) {
	sess, err := store.GetSession(r.Context(), s.d.Store.DB(), r.PathValue("id"))
	if err != nil {
		s.notFoundOrFail(w, err)
		return
	}
	agent := sess.Agent
	if agent == "" {
		agent = agents.AgentClaude
	}
	if agent != agents.AgentClaude {
		writeJSON(w, http.StatusOK, sessionMCPResponse{Agent: agent, MCPList: agents.MCPList{Servers: []agents.MCPServer{}}})
		return
	}
	if s.d.SessionMCP == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this daemon cannot read MCP servers"))
		return
	}
	if sess.Cwd == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this session has no working directory on record"})
		return
	}
	if fi, err := os.Stat(sess.Cwd); err != nil || !fi.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this session's folder is gone"})
		return
	}
	list, err := s.d.SessionMCP(r.Context(), sess, r.URL.Query().Get("refresh") == "1")
	switch {
	case errors.Is(err, context.Canceled):
		return // the caller left
	case errors.Is(err, agents.ErrNoClaude):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	case err != nil:
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	resp := sessionMCPResponse{Agent: agent, Supported: true, MCPList: list}
	if s.d.CodexHelper != nil {
		// The helper is the switch, not a row: left out of the servers.
		h := s.d.CodexHelper(r.Context())
		resp.MCPList, h.On = list.WithoutCodexHelper()
		resp.CodexHelper = &h
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleSetCodexHelper is PUT /v1/sessions/{id}/codex-helper {on} → {on}:
// Codex as Claude's helper in the session's project (#1351), turned on or
// off with `claude mcp add|remove -s local codex` run here in its folder on
// its sign-in. It takes effect in a new Claude Code session. A session on
// another computer is changed through /v1/m/{machine}/…, which that
// computer's daemon answers; a phone cannot (computerRoutes).
func (s *Server) handleSetCodexHelper(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On *bool `json:"on"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil || body.On == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "want {\"on\": true|false}"})
		return
	}
	sess, err := store.GetSession(r.Context(), s.d.Store.DB(), r.PathValue("id"))
	if err != nil {
		s.notFoundOrFail(w, err)
		return
	}
	if sess.Agent != "" && sess.Agent != agents.AgentClaude {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Codex as a helper is for Claude Code sessions"})
		return
	}
	if s.d.SetCodexHelper == nil || s.d.CodexHelper == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this daemon cannot set Codex as a helper"))
		return
	}
	if fi, err := os.Stat(sess.Cwd); sess.Cwd == "" || err != nil || !fi.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this session's folder is gone"})
		return
	}
	if *body.On {
		if h := s.d.CodexHelper(r.Context()); h.Codex != agents.CodexReady {
			writeJSON(w, http.StatusConflict, map[string]any{"error": codexNotReady(h.Codex), "codex_helper": h})
			return
		}
	}
	err = s.d.SetCodexHelper(r.Context(), sess, *body.On)
	switch {
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, agents.ErrNoClaude):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, mcpreg.ErrNoStablePath):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"on": *body.On})
}

func codexNotReady(state string) string {
	if state == agents.CodexNotInstalled {
		return "Codex is not installed on this computer"
	}
	return "Codex is not signed in on this computer"
}
