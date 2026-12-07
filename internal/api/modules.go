package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/dspv/caprock/internal/modules"
	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/store"
)

// --- Private modules (ADR-076) ---
//
// A module is a folder of static files installed on this machine under a
// signed admin key that names it. The slot gives it four things: a key check
// (GET/PUT/DELETE /v1/admin), its pages at /x/<id>/, a small JSON document
// store at /v1/x/<id>/docs/..., and the app's theme, passed by the screen
// that hosts it. Without a valid key nothing here answers anything but
// {admin:false}, 404 or 403, and the dashboard draws nothing for it.
//
// Every module route is the machine's, and a controller's (ADR-076, amended
// 2026-10-21): a paired device the owner allowed to control may read the
// admin state, open a keyed module's pages and use its store, so the owner can
// work in a module from the phone. A viewer gets nothing of it, and setting or
// clearing the key stays on the machine whatever the role. The gate decides
// first (lanauth.go: controllerRoutes, and deviceMay for /x/); each handler
// checks again here (moduleCaller) rather than leaning on the gate alone.

// moduleDocMaxBytes caps one document: a module keeps records, not files.
const moduleDocMaxBytes = 1 << 20

var moduleNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func (s *Server) routeModules(m *http.ServeMux) {
	m.HandleFunc("GET /v1/admin", s.handleAdmin)
	m.HandleFunc("PUT /v1/admin", s.handleSetAdmin)
	m.HandleFunc("DELETE /v1/admin", s.handleClearAdmin)
	m.HandleFunc("GET /v1/x/{id}/docs/{collection}", s.handleModuleDocList)
	m.HandleFunc("GET /v1/x/{id}/docs/{collection}/{doc}", s.handleModuleDocGet)
	m.HandleFunc("PUT /v1/x/{id}/docs/{collection}/{doc}", s.handleModuleDocSet)
	m.HandleFunc("PATCH /v1/x/{id}/docs/{collection}/{doc}", s.handleModuleDocUpdate)
	m.HandleFunc("DELETE /v1/x/{id}/docs/{collection}/{doc}", s.handleModuleDocDelete)
	m.HandleFunc("GET /x/{id}", s.handleModulePage)
	m.HandleFunc("GET /x/{id}/{path...}", s.handleModulePage)
	// What a module publishes to the user's coding agents, read by `caprock
	// mcp` (agentdocs.go): the machine's alone, read-only.
	m.HandleFunc("GET /v1/agent-docs", s.handleAgentDocModules)
	m.HandleFunc("GET /v1/agent-docs/{id}/{collection}", s.handleAgentDocList)
	m.HandleFunc("GET /v1/agent-docs/{id}/{collection}/{doc}", s.handleAgentDocGet)
}

// moduleCaller reports whether r may use what the admin key opens: a request
// from this machine, or one the gate let through from a paired controller.
// A viewer, a device waiting to be allowed, a request relayed onto loopback
// without a token, and anything with network access off is not.
func moduleCaller(r *http.Request) bool {
	if isLocal(r) {
		return true
	}
	d := deviceFrom(r)
	return d != nil && !d.Pending && d.Role == pairing.RoleController
}

// adminGrant is what the stored admin key allows, for a request from this
// machine or a controller (moduleCaller). Anything else — no key, a key that
// does not verify, a viewer — is no grant at all.
func (s *Server) adminGrant(r *http.Request) (modules.Grant, bool) {
	if s.d.Admin == nil || !moduleCaller(r) {
		return modules.Grant{}, false
	}
	g, err := s.verifyAdmin(s.d.Admin.AdminKey())
	return g, err == nil
}

func (s *Server) verifyAdmin(key string) (modules.Grant, error) {
	if s.d.AdminVerify != nil {
		return s.d.AdminVerify(key)
	}
	return modules.ParseKey(key)
}

// ModuleInfo is one installed module the key names: what a sidebar row needs.
type ModuleInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	URL     string `json:"url"`
	// Attention is what the module last said waits on the owner, while it
	// is under a day old and its count is above 0 (moduleattention.go).
	Attention *ModuleAttention `json:"attention,omitempty"`
}

// AdminState is GET /v1/admin.
type AdminState struct {
	Admin bool `json:"admin"`
	// KeyError says why a stored key does not verify. Present only when one
	// was stored, so it says nothing to anyone who never pasted one.
	KeyError  string       `json:"key_error,omitempty"`
	Subject   string       `json:"subject,omitempty"`
	Modules   []string     `json:"modules,omitempty"`
	Installed []ModuleInfo `json:"installed,omitempty"`
}

func (s *Server) adminState(r *http.Request) AdminState {
	if s.d.Admin == nil || !moduleCaller(r) {
		return AdminState{}
	}
	key := s.d.Admin.AdminKey()
	if key == "" {
		return AdminState{}
	}
	g, err := s.verifyAdmin(key)
	if err != nil {
		return AdminState{KeyError: err.Error()}
	}
	st := AdminState{Admin: true, Subject: g.Subject, Modules: g.Modules, Installed: []ModuleInfo{}}
	if s.d.DataDir != "" {
		for _, m := range modules.Installed(modules.Root(s.d.DataDir)) {
			if g.Allows(m.ID) {
				st.Installed = append(st.Installed, ModuleInfo{ID: m.ID, Name: m.Name, Version: m.Version, URL: "/x/" + m.ID + "/", Attention: s.moduleAttention(r, m.ID)})
			}
		}
	}
	return st
}

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.adminState(r))
}

func (s *Server) handleSetAdmin(w http.ResponseWriter, r *http.Request) {
	if s.d.Admin == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("not available"))
		return
	}
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("the admin key is set on the machine Caprock runs on"))
		return
	}
	var req struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("body must be {\"key\": \"...\"}"))
		return
	}
	key := strings.TrimSpace(req.Key)
	if key != "" {
		// Refused rather than stored: a key that does not verify would sit in
		// the config doing nothing, and the person who pasted it would not
		// know why.
		if _, err := s.verifyAdmin(key); err != nil {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("that admin key is not valid: %w", err))
			return
		}
	}
	if err := s.d.Admin.SetAdminKey(key); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.adminState(r))
}

func (s *Server) handleClearAdmin(w http.ResponseWriter, r *http.Request) {
	if s.d.Admin == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("not available"))
		return
	}
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("the admin key is set on the machine Caprock runs on"))
		return
	}
	if err := s.d.Admin.SetAdminKey(""); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, AdminState{})
}

// handleModulePage serves an installed, keyed module's files. Anything else is
// the same plain 404 a path that never existed gets.
func (s *Server) handleModulePage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, ok := s.adminGrant(r)
	if !ok || !g.Allows(id) || s.d.DataDir == "" {
		http.NotFound(w, r)
		return
	}
	_, dir, ok := modules.Find(modules.Root(s.d.DataDir), id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// /x/<id> becomes /x/<id>/, so the page's relative links resolve inside it.
	if !strings.HasPrefix(r.URL.Path, "/x/"+id+"/") {
		http.Redirect(w, r, "/x/"+id+"/", http.StatusMovedPermanently)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.PathValue("path")), "/")
	if name == "" {
		name = "."
	}
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	// os.Root keeps every open inside the module's folder, links included.
	root, err := os.OpenRoot(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	fsys := root.FS()
	if st, err := fs.Stat(fsys, name); err != nil {
		http.NotFound(w, r)
		return
	} else if st.IsDir() {
		// A folder is its index page or nothing: no listings.
		name = path.Join(name, modules.Entry)
		if st, err := fs.Stat(fsys, name); err != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
	}
	f, err := fsys.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, path.Base(name), st.ModTime(), rs)
}

// moduleDocKey checks the key and names in a document request, answering the
// refusal itself.
func (s *Server) moduleDocKey(w http.ResponseWriter, r *http.Request, withDoc bool) (id, coll, doc string, ok bool) {
	id, coll, doc = r.PathValue("id"), r.PathValue("collection"), r.PathValue("doc")
	g, granted := s.adminGrant(r)
	if !granted || !g.Allows(id) {
		s.failCode(w, http.StatusForbidden, errors.New("refused: no admin key names this module"))
		return "", "", "", false
	}
	if !moduleNameRe.MatchString(coll) || (withDoc && !moduleNameRe.MatchString(doc)) {
		s.failCode(w, http.StatusBadRequest, errors.New("a collection or document id is 1 to 128 letters, digits, '.', '_' or '-', starting with a letter or digit"))
		return "", "", "", false
	}
	return id, coll, doc, true
}

func (s *Server) handleModuleDocList(w http.ResponseWriter, r *http.Request) {
	id, coll, _, ok := s.moduleDocKey(w, r, false)
	if !ok {
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			s.failCode(w, http.StatusBadRequest, errors.New("limit must be 1 to 1000"))
			return
		}
		limit = n
	}
	after := r.URL.Query().Get("after")
	w.Header().Set("Cache-Control", "no-cache")
	key := id + "\x00" + coll + "\x00" + after + "\x00" + strconv.Itoa(limit)
	answer := "read"
	defer func() {
		// Who asks, at debug level and once per client and collection per
		// moduleAskerEvery: the log is how the caller that still pages
		// without a tag gets found.
		if asker := moduleAsker(r); s.modList.logAsker(asker+"\x00"+id+"/"+coll, s.d.Now()) {
			s.d.Log.Debug("module list asked", "component", "api", "module", id, "collection", coll,
				"client", asker, "answer", answer)
		}
	}()
	// A kept page no write has touched since it was read: its own tag, and
	// its bytes, with nothing read.
	if p, ok := s.modList.get(key); ok {
		tag := p.tag()
		w.Header().Set("ETag", tag)
		if etagMatches(r.Header.Get("If-None-Match"), tag) {
			answer = "not modified"
			w.WriteHeader(http.StatusNotModified)
			return
		}
		answer = "from memory"
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(p.body)
		return
	}
	// The collection's mark is read before its rows, so a write during the
	// read leaves a tag behind what was read, never ahead of it.
	mark := store.ModuleDocsMarkNow(id, coll)
	tag := moduleListTag(id, coll, after, limit, mark)
	w.Header().Set("ETag", tag)
	if etagMatches(r.Header.Get("If-None-Match"), tag) {
		// Nothing written to the collection since the client's copy.
		answer = "not modified"
		w.WriteHeader(http.StatusNotModified)
		return
	}
	docs, err := listModuleDocs(r.Context(), s.d.Store.DB(), id, coll, after, limit)
	if err != nil {
		w.Header().Del("ETag")
		s.fail(w, err)
		return
	}
	out := map[string]any{"docs": docs}
	page := &moduleListPage{key: key, module: id, coll: coll, after: after, limit: limit, mark: mark, full: len(docs) == limit}
	if len(docs) > 0 {
		page.last = docs[len(docs)-1].ID
	}
	if page.full {
		out["next"] = page.last
	}
	body, err := encodeJSON(out)
	if err != nil {
		w.Header().Del("ETag")
		writeJSON(w, http.StatusOK, out)
		return
	}
	page.body = body
	s.modList.put(page)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// listModuleDocs is store.ListModuleDocs, swapped in tests to count reads.
var listModuleDocs = store.ListModuleDocs

// moduleListTag is the ETag of one page of a collection's list: the
// collection's mark in this process when the page was read
// (store.ModuleDocsMarkNow, which moves on every write and starts from a
// random value at every start) and the page asked for. The tag holds while
// no write touches a document the page covers (moduleListCache), so a module
// paging through a collection it already holds gets a 304 for every page a
// write did not change, and nothing is read.
func moduleListTag(module, coll, after string, limit int, mark store.ModuleDocsMark) string {
	h := fnv.New64a()
	_, _ = io.WriteString(h, module+"\x00"+coll+"\x00"+after+"\x00"+strconv.Itoa(limit))
	return `"` + mark.String() + "." + strconv.FormatUint(h.Sum64(), 36) + `"`
}

// etagMatches reports whether an If-None-Match header names tag: a list of
// tags, weak ones compared weakly (RFC 9110 § 13.1.2), or "*".
func etagMatches(header, tag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == tag || t == "*" {
			return true
		}
	}
	return false
}

func (s *Server) handleModuleDocGet(w http.ResponseWriter, r *http.Request) {
	id, coll, doc, ok := s.moduleDocKey(w, r, true)
	if !ok {
		return
	}
	d, err := store.GetModuleDoc(r.Context(), s.d.Store.DB(), id, coll, doc)
	if errors.Is(err, store.ErrModuleDocNotFound) {
		s.failCode(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// readModuleDoc reads a request body that must be one JSON object.
func (s *Server) readModuleDoc(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, moduleDocMaxBytes))
	if err != nil {
		s.failCode(w, http.StatusRequestEntityTooLarge, fmt.Errorf("a document is at most %d KB", moduleDocMaxBytes>>10))
		return nil, false
	}
	if err := json.Unmarshal(b, &fields); err != nil || fields == nil {
		s.failCode(w, http.StatusBadRequest, errors.New("the body must be a JSON object"))
		return nil, false
	}
	return fields, true
}

func (s *Server) handleModuleDocSet(w http.ResponseWriter, r *http.Request) {
	id, coll, doc, ok := s.moduleDocKey(w, r, true)
	if !ok {
		return
	}
	fields, ok := s.readModuleDoc(w, r)
	if !ok {
		return
	}
	b, err := json.Marshal(fields)
	if err != nil {
		s.fail(w, err)
		return
	}
	d, err := store.SetModuleDoc(r.Context(), s.d.Store.DB(), id, coll, doc, b, s.d.Now().UnixMilli())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleModuleDocUpdate(w http.ResponseWriter, r *http.Request) {
	id, coll, doc, ok := s.moduleDocKey(w, r, true)
	if !ok {
		return
	}
	patch, ok := s.readModuleDoc(w, r)
	if !ok {
		return
	}
	var d store.ModuleDoc
	err := s.d.Store.WithTx(r.Context(), func(q store.Querier) error {
		var err error
		d, err = store.UpdateModuleDoc(r.Context(), q, id, coll, doc, patch, s.d.Now().UnixMilli())
		return err
	})
	// The write moved the collection's version before the commit; moved
	// again after it, a list read in between is not kept as the current one.
	store.TouchModuleDoc(id, coll, doc)
	if errors.Is(err, store.ErrModuleDocNotFound) {
		s.failCode(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleModuleDocDelete(w http.ResponseWriter, r *http.Request) {
	id, coll, doc, ok := s.moduleDocKey(w, r, true)
	if !ok {
		return
	}
	found, err := store.DeleteModuleDoc(r.Context(), s.d.Store.DB(), id, coll, doc)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": found})
}
