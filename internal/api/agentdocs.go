package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/dspv/caprock/internal/modules"
	"github.com/dspv/caprock/internal/store"
)

// --- What a module publishes to agents (ADR-076, amended 2026-12-07) ---
//
// A module may name, in its module.json's "agents", store collections the
// user's coding agents may read through `caprock mcp`. These three routes are
// that read and nothing more: GET only, the machine's alone (no paired device
// has them, and the handler checks isLocal again), and only for a module that
// is installed and named by the admin key right now. A module that is not —
// unknown, removed, or its key absent — is the same 404 as one that publishes
// nothing, so an agent learns nothing of a module it may not read.

// agentDocsMax is the most ids one list returns.
const agentDocsMax = 100

// AgentModule is one module that publishes to agents.
type AgentModule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	About       string   `json:"about,omitempty"`
	Collections []string `json:"collections"`
}

// agentModules is every installed module the key names whose manifest
// publishes a collection to agents, by id.
func (s *Server) agentModules(r *http.Request) []AgentModule {
	out := []AgentModule{}
	g, ok := s.adminGrant(r)
	if !ok || s.d.DataDir == "" {
		return out
	}
	for _, m := range modules.Installed(modules.Root(s.d.DataDir)) {
		if !g.Allows(m.ID) || m.Agents == nil {
			continue
		}
		out = append(out, AgentModule{ID: m.ID, Name: m.Name, About: m.Agents.About, Collections: m.Agents.Collections})
	}
	return out
}

// agentModule finds a module that publishes to agents, answering the refusal
// itself: 403 to anything but the machine, 404 for a module it may not read.
func (s *Server) agentModule(w http.ResponseWriter, r *http.Request) (AgentModule, bool) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a module's documents are read by agents on the machine Caprock runs on"))
		return AgentModule{}, false
	}
	id := r.PathValue("id")
	for _, m := range s.agentModules(r) {
		if m.ID == id {
			return m, true
		}
	}
	s.failCode(w, http.StatusNotFound, fmt.Errorf("no module %q publishes documents to agents here", clipName(id, 40)))
	return AgentModule{}, false
}

// agentCollection checks the collection (and document id) of a request for
// a module m, answering the refusal itself: a collection m does not name in
// "agents" is refused whether or not it holds anything.
func (s *Server) agentCollection(w http.ResponseWriter, r *http.Request, m AgentModule, withDoc bool) (coll, doc string, ok bool) {
	coll, doc = r.PathValue("collection"), r.PathValue("doc")
	if !modules.ValidCollection(coll) || (withDoc && !modules.ValidCollection(doc)) {
		s.failCode(w, http.StatusBadRequest, errors.New("a collection or document id is 1 to 128 letters, digits, '.', '_' or '-', starting with a letter or digit"))
		return "", "", false
	}
	for _, c := range m.Collections {
		if c == coll {
			return coll, doc, true
		}
	}
	s.failCode(w, http.StatusForbidden, fmt.Errorf("module %q does not publish collection %q to agents; it publishes %s", m.ID, coll, strings.Join(m.Collections, ", ")))
	return "", "", false
}

func clipName(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// handleAgentDocModules is GET /v1/agent-docs: the modules agents may read.
func (s *Server) handleAgentDocModules(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a module's documents are read by agents on the machine Caprock runs on"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"modules": s.agentModules(r)})
}

// handleAgentDocList is GET /v1/agent-docs/{id}/{collection}[?limit=]: the
// collection's ids, newest first.
func (s *Server) handleAgentDocList(w http.ResponseWriter, r *http.Request) {
	m, ok := s.agentModule(w, r)
	if !ok {
		return
	}
	coll, _, ok := s.agentCollection(w, r, m, false)
	if !ok {
		return
	}
	limit := agentDocsMax
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > agentDocsMax {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("limit must be 1 to %d", agentDocsMax))
			return
		}
		limit = n
	}
	refs, total, err := store.ListModuleDocRefs(r.Context(), s.d.Store.DB(), m.ID, coll, limit)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": m.ID, "collection": coll, "docs": refs, "total": total})
}

// handleAgentDocGet is GET /v1/agent-docs/{id}/{collection}/{doc}: one
// document, whole.
func (s *Server) handleAgentDocGet(w http.ResponseWriter, r *http.Request) {
	m, ok := s.agentModule(w, r)
	if !ok {
		return
	}
	coll, doc, ok := s.agentCollection(w, r, m, true)
	if !ok {
		return
	}
	d, err := store.GetModuleDoc(r.Context(), s.d.Store.DB(), m.ID, coll, doc)
	if errors.Is(err, store.ErrModuleDocNotFound) {
		s.failCode(w, http.StatusNotFound, fmt.Errorf("no document %q in %s/%s", doc, m.ID, coll))
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": m.ID, "collection": coll, "doc": d})
}
