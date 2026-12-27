package api

import "net/http"

// StatusBarAnswer is GET /v1/status-bar: the few facts the VS Code extension's
// status bar shows (editor/vscode), read in one small request so an editor
// that asks every few seconds never pays for the session list or the
// summary. Read-only, and for this computer's owner alone: it is not among
// the routes a paired device may read. Contract: .ai/03-contracts.md § The
// status bar's answer.
type StatusBarAnswer struct {
	// Waiting is the sessions Home shows under Needs you, newest first.
	Waiting []StatusBarSession `json:"waiting"`
	// Claude and Codex are the plan windows, as GET /v1/stats/limits has them.
	Claude *RateLimits `json:"claude,omitempty"`
	Codex  *RateLimits `json:"codex,omitempty"`
	// TodayUSD is today's estimated cost at API list prices, every agent.
	TodayUSD float64 `json:"today_usd"`
	Version  string  `json:"version"`
}

// StatusBarSession is one waiting session, named but not quoted: the status bar
// shows no prompt and no reply.
type StatusBarSession struct {
	SessionID string `json:"session_id"`
	Project   string `json:"project"`
	// Title is the session's name or the agent's title; empty when it has
	// neither, never the first prompt that stands in for one elsewhere.
	Title string `json:"title,omitempty"`
	// Reason is narrate's Need.Reason: permission, question, plan, error, asks.
	Reason string `json:"reason,omitempty"`
}

func (s *Server) handleStatusBar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	waiting, err := s.WaitingSessions(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	from, label := s.rangeFrom("today")
	sum, err := s.rangeSummary(ctx, from, label, "")
	if err != nil {
		s.fail(w, err)
		return
	}
	out := StatusBarAnswer{Waiting: make([]StatusBarSession, 0, len(waiting)), Claude: s.rateLimits(ctx), Codex: s.codexRateLimits(ctx),
		TodayUSD: sum.CostUSD, Version: s.d.Version}
	for _, x := range waiting {
		if x.TitleSource == DescriptionPrompt {
			x.Title = "" // the project names it: no prompt goes to the editor
		}
		out.Waiting = append(out.Waiting, StatusBarSession{SessionID: x.ID, Project: x.Project, Title: x.Title, Reason: x.Reason})
	}
	writeJSON(w, http.StatusOK, out)
}
