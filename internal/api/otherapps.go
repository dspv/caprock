package api

import (
	"errors"
	"net/http"

	"github.com/dspv/caprock/internal/otherapps"
	"github.com/dspv/caprock/internal/store"
)

// OtherAppsView is GET /v1/other-apps: the sessions from other agent tools
// Caprock already holds (internal/otherapps), each recent one with whether
// and how it can be continued here.
type OtherAppsView struct {
	otherapps.Report
	Recent []OtherAppsSession `json:"recent"`
}

// OtherAppsSession is one recent session with its resume answer, the same
// one the session's own page gives.
type OtherAppsSession struct {
	otherapps.Session
	Resume *ResumeInfo `json:"resume,omitempty"`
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
	v := OtherAppsView{Report: rep, Recent: make([]OtherAppsSession, 0, len(rep.Recent))}
	if v.Sources == nil {
		v.Sources = []otherapps.Source{}
	}
	for _, rs := range rep.Recent {
		out := OtherAppsSession{Session: rs}
		if sess, err := store.GetSession(ctx, s.d.Store.DB(), rs.SessionID); err == nil {
			out.Resume = s.resumeInfo(ctx, sess)
		}
		v.Recent = append(v.Recent, out)
	}
	writeJSON(w, http.StatusOK, v)
}
