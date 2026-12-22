package api

import (
	"errors"
	"net/http"
	"os"
	"runtime"

	"github.com/dspv/caprock/internal/orcavisual"
	"github.com/dspv/caprock/internal/otherapps"
	"github.com/dspv/caprock/internal/store"
)

// handleSessionVisual answers an `::orca-visual{file=…}` line in a session's
// reply: the page Orca's agent saved in its chat's scratch folder, with the
// pictures it names put in (internal/orcavisual). GET
// /v1/sessions/{id}/visual?file=<name> → {file, html, missing}. The pictures
// are read from the page's own folder and the session's folder only.
func (s *Server) handleSessionVisual(w http.ResponseWriter, r *http.Request) {
	sess, err := store.GetSession(r.Context(), s.d.Store.DB(), r.PathValue("id"))
	if err != nil {
		s.notFoundOrFail(w, err)
		return
	}
	name := r.URL.Query().Get("file")
	if !orcavisual.ValidName(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not a visual's file name"})
		return
	}
	roots := s.orcaScratchRoots
	if roots == nil {
		roots = orcavisual.ScratchRoots(otherapps.OrcaUserData(localOtherAppsEnv()))
	}
	path, err := orcavisual.Find(roots, name)
	if errors.Is(err, orcavisual.ErrNotFound) {
		s.failCode(w, http.StatusNotFound, errors.New("the page is not on this computer any more"))
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	var extra []string
	for _, d := range []string{sess.RepoRoot, sess.Cwd} {
		if d != "" {
			extra = append(extra, d)
		}
	}
	page, err := orcavisual.Build(path, extra...)
	if errors.Is(err, orcavisual.ErrNotFound) {
		s.failCode(w, http.StatusNotFound, errors.New("the page is not on this computer any more"))
		return
	}
	if err != nil {
		s.failCode(w, http.StatusRequestEntityTooLarge, err)
		return
	}
	if page.Missing == nil {
		page.Missing = []string{}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"file": name, "html": page.HTML, "missing": page.Missing})
}

// localOtherAppsEnv is this computer, as the other-apps scan sees it.
func localOtherAppsEnv() otherapps.Env {
	env := otherapps.Env{
		GOOS:         runtime.GOOS,
		AppData:      os.Getenv("APPDATA"),
		LocalAppData: os.Getenv("LOCALAPPDATA"),
		ConfigHome:   os.Getenv("XDG_CONFIG_HOME"),
	}
	env.Home, _ = os.UserHomeDir()
	return env
}
