package api

import (
	"context"
	"net/http"
	"time"

	"github.com/dspv/caprock/internal/codexexec"
	"github.com/dspv/caprock/internal/procstat"
	"github.com/dspv/caprock/internal/store"
)

// codexRunsWindow is how far back a session's Codex exec runs are listed:
// background work's twelve hours.
const codexRunsWindow = store.BackgroundWorkWindow

// CodexRunsResponse is GET /v1/sessions/{id}/codex-runs.
type CodexRunsResponse struct {
	// Batches are the session's `codex exec` runs in batches, oldest first
	// (codexexec.Batches); [] when it started none in the window.
	Batches []codexexec.Batch `json:"batches"`
}

// handleSessionCodexRuns lists the `codex exec` runs a Claude Code session
// started, directly or through a script, in batches (ADR-120): what Now's
// subagent tree draws as *Codex × N*. One indexed read of codex_exec_runs
// and the runs' own session rows; a run whose file has not said how it
// ended and whose process is known is checked for being alive, read-only.
func (s *Server) handleSessionCodexRuns(w http.ResponseWriter, r *http.Request) {
	now := s.d.Now()
	runs, err := store.CodexRunsOf(r.Context(), s.d.Store.DB(), r.PathValue("id"), now.Add(-codexRunsWindow).UnixMilli())
	if err != nil {
		s.fail(w, err)
		return
	}
	resp := CodexRunsResponse{Batches: codexexec.Batches(runs, now.UnixMilli(), processAlive(r.Context()))}
	if resp.Batches == nil {
		resp.Batches = []codexexec.Batch{}
	}
	writeJSON(w, http.StatusOK, resp)
}

// processAlive reads whether a process is still the one that started at
// start: its pid is there with that start (within a second, the table's
// resolution on some systems). Reading only — never a signal (rule 7).
func processAlive(ctx context.Context) codexexec.Alive {
	return func(pid int32, start int64) bool {
		ms, ok := procstat.StartMs(ctx, pid)
		if !ok {
			return false
		}
		d := ms - start
		return d < time.Second.Milliseconds() && d > -time.Second.Milliseconds()
	}
}
