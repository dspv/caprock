package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/dspv/caprock/internal/otherapps"
	"github.com/dspv/caprock/internal/store"
)

// OtherAppsView is GET /v1/other-apps: the sessions from other agent tools
// Caprock already holds (internal/otherapps), each recent or open one with
// whether and how it can be continued here.
type OtherAppsView struct {
	otherapps.Report
	Recent []OtherAppsSession `json:"recent"`
	Open   []OtherAppsSession `json:"open"`
}

// OtherAppsSession is one session with its resume answer, the same one the
// session's own page gives.
type OtherAppsSession struct {
	otherapps.Session
	Resume *ResumeInfo `json:"resume,omitempty"`
}

// CodexHistoryView is GET /v1/other-apps/codex-history/{id}.
type CodexHistoryView struct {
	ID    string                  `json:"id"`
	Items []otherapps.HistoryItem `json:"items"`
}

func (s *Server) handleOtherApps(w http.ResponseWriter, r *http.Request) {
	if s.d.OtherApps == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("sessions from other apps are not available"))
		return
	}
	ctx := r.Context()
	rep, err := s.d.OtherApps(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	v := OtherAppsView{Report: rep, Recent: s.withResume(ctx, rep.Recent), Open: s.withResume(ctx, rep.Open)}
	if v.Sources == nil {
		v.Sources = []otherapps.Source{}
	}
	if v.History == nil {
		v.History = []otherapps.HistoryThread{}
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) withResume(ctx context.Context, in []otherapps.Session) []OtherAppsSession {
	out := make([]OtherAppsSession, 0, len(in))
	for _, rs := range in {
		o := OtherAppsSession{Session: rs}
		if sess, err := store.GetSession(ctx, s.d.Store.DB(), rs.SessionID); err == nil {
			o.Resume = s.resumeInfo(ctx, sess)
			notEndedInApp(o.Resume, rs.SourceName)
		}
		out = append(out, o)
	}
	return out
}

// notEndedInApp says resumeOther's "still running" in the other app's words.
// Caprock does not open a live Codex (or OpenCode, Cursor, Hermes) session as
// a copy, as it does a live Claude Code one: those agents' forks copy the
// whole history with its cost, which Caprock would count twice, and two
// processes on one thread would interleave their turns (resume.go). So the
// row says why and what to do instead of a bare refusal.
func notEndedInApp(info *ResumeInfo, app string) {
	if info == nil || info.OK {
		return
	}
	if strings.HasSuffix(app, " app") {
		app = "the " + app // "the Codex app", as the Orca line says "Orca"
	}
	if info.live != nil {
		// The process table refused it (resumeOther): the same words, with
		// the app named.
		info.Reason = liveWords(info.name, app, *info.live)
		return
	}
	for _, name := range []string{"Codex", "OpenCode", "Cursor", "Hermes"} {
		if info.Reason == stillRunningReason(name) {
			info.Reason = "Not ended in " + app + " yet. Caprock does not open a live " + name +
				" session as a copy (it would count its whole cost twice), so continue it here once it has ended there."
			return
		}
	}
}

func (s *Server) handleCodexHistory(w http.ResponseWriter, r *http.Request) {
	if s.d.CodexHistory == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("the history of other apps is not available"))
		return
	}
	id := r.PathValue("id")
	items, ok, err := s.d.CodexHistory(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		s.failCode(w, http.StatusNotFound, errors.New("no history of that Codex thread"))
		return
	}
	if items == nil {
		items = []otherapps.HistoryItem{}
	}
	writeJSON(w, http.StatusOK, CodexHistoryView{ID: id, Items: items})
}
