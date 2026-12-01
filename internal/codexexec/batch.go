package codexexec

import (
	"sort"
	"time"

	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/store"
)

// Run states (Run.State). Queued is not knowable: a run Caprock has not
// seen start has no file yet.
const (
	StateRunning = "running"
	StateDone    = "done"
	// StateRetried is a run that failed and was run again with the same
	// prompt later in its batch.
	StateRetried = "retried"
	StateFailed  = "failed"
)

// BatchGap is how long a parent may go without a run before the next one
// starts a new batch.
const BatchGap = 10 * time.Minute

// QuietFailed is how long a run with no process to check may go without a
// record, while its file says nothing of an end, before it reads as failed:
// the subagents' SubagentQuietMax.
const QuietFailed = 15 * time.Minute

// goneGrace is how long after its newest record a run whose process is gone
// still reads as running: the importer reads the file's ending a few
// seconds after the process writes it.
const goneGrace = 30 * time.Second

// Run is one run in a batch (GET /v1/sessions/{id}/codex-runs).
type Run struct {
	SessionID string `json:"session_id"`
	// StartedAt and EndedAt are unix ms; EndedAt is absent while it runs.
	StartedAt int64  `json:"started_at"`
	EndedAt   int64  `json:"ended_at,omitempty"`
	State     string `json:"state"`
	Tokens    int64  `json:"tokens"`
	// CostUSD is at list price from the pricing table; absent when its
	// model is unknown and it used tokens: never a zero standing in.
	CostUSD *float64 `json:"cost_usd,omitempty"`
	// Lane is the worker track it ran on, from 0: runs packed onto the
	// fewest tracks that never overlap.
	Lane     int    `json:"lane"`
	LinkedBy string `json:"linked_by"`
}

// Batch is a parent's consecutive runs from one directory, under one agent.
type Batch struct {
	// ID is its first run's session id.
	ID string `json:"id"`
	// AgentID is the subagent that started it; absent for the main thread.
	AgentID   string `json:"agent_id,omitempty"`
	Cwd       string `json:"cwd"`
	StartedAt int64  `json:"started_at"`
	// EndedAt is its last run's end; absent while any runs.
	EndedAt int64 `json:"ended_at,omitempty"`
	Runs    []Run `json:"runs"`
	Count   int   `json:"count"`
	Done    int   `json:"done"`
	Running int   `json:"running"`
	Failed  int   `json:"failed"`
	Retried int   `json:"retried"`
	// Parallel is the most runs at work at once: "4 in parallel".
	Parallel int   `json:"parallel"`
	Tokens   int64 `json:"tokens"`
	// CostUSD is every run's together; absent when any is unknown.
	CostUSD *float64 `json:"cost_usd,omitempty"`
}

// Alive reports whether the process pid that started at start (unix ms) is
// still that process.
type Alive func(pid int32, start int64) bool

// state is a stored run's state now, and when it ended (0 while it runs).
func state(r store.CodexRun, now int64, alive Alive) (string, int64) {
	end := r.EndedAt
	if end == 0 {
		end = max(r.LastAt, r.StartedAt)
	}
	switch r.Outcome {
	case codex.RunDone:
		return StateDone, end
	case codex.RunFailed:
		return StateFailed, end
	}
	last := max(r.LastAt, r.StartedAt)
	if r.PID > 0 && alive != nil {
		if !alive(r.PID, r.PIDStart) && now-last > goneGrace.Milliseconds() {
			return StateFailed, last
		}
		return StateRunning, 0
	}
	if now-last > QuietFailed.Milliseconds() {
		return StateFailed, last
	}
	return StateRunning, 0
}

// Batches groups a parent's runs (oldest first, as store.CodexRunsOf lists
// them): consecutive runs under one agent from one directory, a new batch
// whenever BatchGap passes with none at work. Oldest batch first.
func Batches(runs []store.CodexRun, now int64, alive Alive) []Batch {
	type key struct{ agent, cwd string }
	type open struct {
		b      *Batch
		prompt []string
		till   int64 // the newest end, now while one runs
	}
	sorted := append([]store.CodexRun(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].StartedAt < sorted[j].StartedAt })
	var all []*open
	cur := map[key]*open{}
	for _, r := range sorted {
		st, end := state(r, now, alive)
		run := Run{SessionID: r.SessionID, StartedAt: r.StartedAt, EndedAt: end, State: st, Tokens: r.Tokens, LinkedBy: r.LinkedBy}
		if r.Model != "" || r.Tokens == 0 {
			c := r.CostUSD
			run.CostUSD = &c
		}
		till := end
		if st == StateRunning {
			till = now
		}
		k := key{r.ParentAgent, r.Cwd}
		o := cur[k]
		if o == nil || r.StartedAt > o.till+BatchGap.Milliseconds() {
			o = &open{b: &Batch{ID: r.SessionID, AgentID: r.ParentAgent, Cwd: r.Cwd, StartedAt: r.StartedAt}}
			cur[k] = o
			all = append(all, o)
		}
		o.b.Runs = append(o.b.Runs, run)
		o.prompt = append(o.prompt, r.PromptHash)
		o.till = max(o.till, till)
	}
	out := make([]Batch, 0, len(all))
	for _, o := range all {
		finish(o.b, o.prompt, now)
		out = append(out, *o.b)
	}
	return out
}

// finish marks retries, packs the runs onto lanes and sums the batch.
func finish(b *Batch, prompts []string, now int64) {
	// A failed run whose prompt a later run of the batch ran again.
	for i := range b.Runs {
		if b.Runs[i].State != StateFailed || prompts[i] == "" {
			continue
		}
		for j := i + 1; j < len(b.Runs); j++ {
			if prompts[j] == prompts[i] && b.Runs[j].StartedAt >= b.Runs[i].StartedAt {
				b.Runs[i].State = StateRetried
				break
			}
		}
	}
	// Runs are in start order: each takes the first lane free by its start,
	// which uses as many lanes as the most runs at work at once.
	var lanes []int64
	known := true
	var cost float64
	ended := int64(0)
	for i := range b.Runs {
		r := &b.Runs[i]
		end := r.EndedAt
		if r.State == StateRunning {
			end = max(now, r.StartedAt)
		}
		lane := -1
		for l, free := range lanes {
			if free <= r.StartedAt {
				lane = l
				break
			}
		}
		if lane < 0 {
			lane = len(lanes)
			lanes = append(lanes, 0)
		}
		lanes[lane] = end
		r.Lane = lane
		b.Count++
		switch r.State {
		case StateRunning:
			b.Running++
		case StateDone:
			b.Done++
		case StateFailed:
			b.Failed++
		case StateRetried:
			b.Retried++
		}
		b.Tokens += r.Tokens
		if r.CostUSD == nil {
			known = false
		} else {
			cost += *r.CostUSD
		}
		ended = max(ended, r.EndedAt)
	}
	b.Parallel = len(lanes)
	if known {
		b.CostUSD = &cost
	}
	if b.Running == 0 {
		b.EndedAt = ended
	}
}
