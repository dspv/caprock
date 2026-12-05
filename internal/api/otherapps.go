package api

import (
	"context"
	"errors"
	"net/http"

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
		}
		out = append(out, o)
	}
	return out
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
