package api

import (
	"context"
	"errors"
	"net/http"
	"os"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/store"
)

// sessionMCPResponse is GET /v1/sessions/{id}/mcp.
type sessionMCPResponse struct {
	Agent string `json:"agent"`
	// Supported is false for an agent other than Claude Code: the list is
	// Claude Code's.
	Supported bool `json:"supported"`
	agents.MCPList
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
	writeJSON(w, http.StatusOK, sessionMCPResponse{Agent: agent, Supported: true, MCPList: list})
}
