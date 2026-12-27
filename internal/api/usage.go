// The two answers a terminal asks for (`caprock cost`, `caprock search`): what
// was used, counted by one thing, and which session said it. The dashboard's
// own endpoints answer neither whole — a project's row there has no input,
// output and cache figures, and a found reply does not name its agent or how
// to get back into the session.
package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// UsageResponse answers GET /v1/usage.
type UsageResponse struct {
	By string `json:"by"`
	// FromMs is where the range starts (0: everything), RecordsFromMs the
	// earliest turn Caprock holds. The later of the two is where the figures
	// really start.
	FromMs        int64            `json:"from_ms"`
	RecordsFromMs int64            `json:"records_from_ms"`
	Pricing       string           `json:"pricing_version"`
	Rows          []store.UsageRow `json:"rows"`
	Total         store.UsageRow   `json:"total"`
}

// PRUsageResponse answers GET /v1/usage?by=pr.
type PRUsageResponse struct {
	By            string             `json:"by"`
	FromMs        int64              `json:"from_ms"`
	RecordsFromMs int64              `json:"records_from_ms"`
	Pricing       string             `json:"pricing_version"`
	Rows          []store.PRUsageRow `json:"rows"`
	Total         store.UsageRow     `json:"total"`
	// NoPR is the part of Total by sessions that worked on no pull request.
	NoPR store.UsageRow `json:"no_pr"`
	// GitHubConnected and Reading are the work report's.
	GitHubConnected bool `json:"github_connected"`
	Reading         bool `json:"reading,omitempty"`
}

// SearchHit is one reply a search found, as GET /v1/search answers it.
type SearchHit struct {
	EventID   int64  `json:"event_id"`
	SessionID string `json:"session_id"`
	Ts        int64  `json:"ts"`
	Agent     string `json:"agent"`
	Project   string `json:"project"`
	Title     string `json:"title,omitempty"`
	// Line is the line of the reply that holds the words, safe to print.
	Line string `json:"line"`
	// MatchedIn is "reply" when the reply holds the words, "question" when
	// the prompt it answers does; Line is then the reply's first.
	MatchedIn string `json:"matched_in"`
	// Resume is the command that goes back into the session, when its agent
	// has one and still has the conversation; NoResume says why there is none.
	Resume   string `json:"resume,omitempty"`
	NoResume string `json:"no_resume,omitempty"`
}

const (
	searchLimit    = 20
	searchLimitMax = 200
	searchLine     = 160
)

// sinceFrom reads the start of a range a person typed: "today", "all", days
// counted as the dashboard counts them ("30d" is today and the 29 days
// before it), a duration ("12h"), or a day ("2026-12-01", from its midnight).
// Unlike rangeFrom it refuses what it cannot read: figures for another range
// than the one asked for look exactly like the right ones.
func (s *Server) sinceFrom(v string) (int64, error) {
	now := s.d.Now()
	if t, err := time.ParseInLocation("2006-01-02", v, now.Location()); err == nil {
		if t.After(now) {
			return 0, fmt.Errorf("since %s is in the future", v)
		}
		return t.UnixMilli(), nil
	}
	_, days := parseDays(v)
	d, err := time.ParseDuration(v)
	if v != "today" && v != "all" && !days && (err != nil || d <= 0) {
		return 0, fmt.Errorf("since %q: want 7d, 30d, 12h, today, all or a day like 2026-12-01", v)
	}
	from, _ := s.rangeFrom(v)
	return from, nil
}

// usagePRsReadBack is how far back asking by pull request has GitHub's lists
// read, the work report's longest period: a terminal asking for everything is
// no reason to read every list a repository ever had.
const usagePRsReadBack = 90 * 24 * time.Hour

// handleUsagePRs is handleUsage by pull request.
func (s *Server) handleUsagePRs(w http.ResponseWriter, r *http.Request, f store.UsageFilter) {
	t, err := store.UsageByPRs(r.Context(), s.d.Store.DB(), f, s.slugsOf)
	if err != nil {
		s.fail(w, err)
		return
	}
	// As the work report does, on every ask: what github_prs lacks of the
	// range is read in the background, for the next ask to hold.
	s.fillWeekPRs(r.Context(), t.Repos, max(f.From, s.d.Now().Add(-usagePRsReadBack).UnixMilli()))
	resp := PRUsageResponse{By: string(store.UsageByPR), FromMs: f.From, RecordsFromMs: t.RecordsFrom, Rows: t.Rows, Total: t.Total, NoPR: t.NoPR,
		GitHubConnected: s.githubConnected(), Reading: s.readingPRs(t.Repos)}
	if s.d.Table != nil {
		resp.Pricing = s.d.Table.Version
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleUsage counts tokens and cost since a day, by project, session, agent,
// model, day or pull request.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	by := store.UsageBy(q.Get("by"))
	if by == "" {
		by = store.UsageByProject
	}
	known := make([]string, 0, len(store.UsageGroupings))
	ok := false
	for _, b := range store.UsageGroupings {
		known = append(known, string(b))
		ok = ok || b == by
	}
	if !ok {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("by %q: want %s", by, strings.Join(known, ", ")))
		return
	}
	since := q.Get("since")
	if since == "" {
		since = "30d"
	}
	from, err := s.sinceFrom(since)
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	f := store.UsageFilter{From: from, Project: strings.TrimSpace(q.Get("project")), Loc: s.d.Now().Location()}
	if by == store.UsageByPR {
		s.handleUsagePRs(w, r, f)
		return
	}
	t, err := store.Usage(r.Context(), s.d.Store.DB(), by, f)
	if err != nil {
		s.fail(w, err)
		return
	}
	resp := UsageResponse{By: string(by), FromMs: from, RecordsFromMs: t.RecordsFrom, Rows: t.Rows, Total: t.Total}
	if s.d.Table != nil {
		resp.Pricing = s.d.Table.Version
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleSearch is the prose search with what a terminal needs beside each
// reply: its agent, the matching line and the command that goes back into the
// session.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	words := strings.TrimSpace(q.Get("q"))
	if words == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("q is the words to look for"))
		return
	}
	limit := searchLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > searchLimitMax {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("limit %q: want 1 to %d", v, searchLimitMax))
			return
		}
		limit = n
	}
	scope := store.NotesScope{Project: strings.TrimSpace(q.Get("project"))}
	var err error
	if scope.Agent, err = agentFilter(q.Get("agent")); err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	if v := q.Get("since"); v != "" {
		if scope.SinceMs, err = s.sinceFrom(v); err != nil {
			s.failCode(w, http.StatusBadRequest, err)
			return
		}
	}
	ctx := r.Context()
	notes, err := store.SearchNotesIn(ctx, s.d.Store.DB(), words, limit, 0, scope)
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]SearchHit, 0, len(notes))
	about := map[string]SearchHit{} // what every hit of one session shares
	for _, n := range notes {
		h, ok := about[n.SessionID]
		if !ok {
			sess, err := store.GetSession(ctx, s.d.Store.DB(), n.SessionID)
			if err != nil {
				s.fail(w, err)
				return
			}
			h = SearchHit{SessionID: n.SessionID, Agent: sess.Agent, Project: n.Project, Title: sess.Name}
			if h.Title == "" {
				h.Title = sess.Title
			}
			h.Resume, h.NoResume = s.resumeLine(sess)
			about[n.SessionID] = h
		}
		h.EventID, h.Ts = n.EventID, n.Ts
		line, found := store.NoteLine(n.Text, words, searchLine)
		h.Line, h.MatchedIn = line, "question"
		if found {
			h.MatchedIn = "reply"
		}
		out = append(out, h)
	}
	writeJSON(w, http.StatusOK, out)
}

// resumeLine is the command that goes back into a session from a terminal, or
// why there is none.
func (s *Server) resumeLine(sess store.Session) (command, why string) {
	info := s.resumeState(sess)
	switch {
	case info == nil:
		return "", "It is running in Caprock now."
	case info.live != nil || strings.HasPrefix(info.Reason, stillRunning):
		// The command would put a second writer on a session that is, or may
		// be, running somewhere; the reason says what to close first.
		return "", info.Reason
	case info.Command != "":
		return info.Command, ""
	}
	return "", info.Reason
}
