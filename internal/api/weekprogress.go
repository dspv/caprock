package api

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// weekCounts are the Weeks being counted now, by cache key, so the sheet that
// waits for one can say how far it is (owner, 2026-12-27: a long wait needs a
// bar that says what is done and about how long is left).
type weekCounts struct {
	mu sync.Mutex
	m  map[string]*weekCount
}

type weekCount struct {
	at time.Time
	p  store.WeekProgress
}

func (c *weekCounts) start(key string) *weekCount {
	w := &weekCount{at: time.Now()}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]*weekCount{}
	}
	c.m[key] = w
	return w
}

// end forgets a count, unless a newer one for the key took its place.
func (c *weekCounts) end(key string, w *weekCount) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m[key] == w {
		delete(c.m, key)
	}
}

func (c *weekCounts) get(key string) *weekCount {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[key]
}

// WeekProgressResponse is GET /v1/week/progress. Contract: .ai/03-contracts.md.
type WeekProgressResponse struct {
	// Counting is true while that period's Week is being counted.
	Counting bool `json:"counting"`
	// Done and Total are tool calls read and to read; Total is 0 until known.
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
	// ElapsedMs is how long the count has run.
	ElapsedMs int64 `json:"elapsed_ms"`
}

// handleWeekProgress says how far the count of a period's Week is. It starts
// nothing.
func (s *Server) handleWeekProgress(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("ask for a period"))
		return
	}
	from, to, err := s.weekPeriod(r.Context(), period)
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	var out WeekProgressResponse
	if c := s.weekCounts.get(weekKey(period, from, to)); c != nil {
		out.Counting = true
		out.Done, out.Total = c.p.Read()
		out.ElapsedMs = time.Since(c.at).Milliseconds()
	}
	writeJSON(w, http.StatusOK, out)
}
