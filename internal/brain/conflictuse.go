package brain

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// Old decisions are checked on use (ADR-063, amended 2026-12-01, third).
// The check after the reads (conflicts.go) compares only the decisions kept
// since it began; sweeping every older pair of a brain is cost nobody asked
// for. Instead an older decision is queued when it is about to matter —
// handed to a new session, brought to a prompt, or returned by
// search_memories, current_decisions or get_memory — and compared, in the
// background, with the newer current decisions of its project that share a
// topic or a named entity with it. Queuing is a map insert under a lock of
// its own: the handoff, the prompt and the MCP answer never wait for it.
// The check runs at the end of a wake that had calls to spare, only from
// what the daily limit leaves (UseShare), one call at most every
// UseCheckEvery, recorded as brain_runs rows of its own
// (store.BrainConflictsUseSession) and counted in the token line. A pair
// classed once is recorded (store.RecordBrainConflictCheck) and not asked
// about again until one of the two changes. What it finds is an ordinary
// conflict, in line from when its decision was used.

const (
	// UseQueueMax is the most decisions waiting for a check on use; a use
	// past it is dropped, and the decision is queued again the next time.
	UseQueueMax = 200
	// UseCheckEvery is the least time between two checks on use.
	UseCheckEvery = 30 * time.Minute
	// UseCheckMemories is the most queued decisions one check compares, and
	// UseCheckPairs the most pairs it sends.
	UseCheckMemories = 8
	UseCheckPairs    = 24
	// UseShare is the share of the daily limit a check on use may start
	// under: what is left above it is the reads'.
	UseShare = 0.8
	// useScan is the most queued decisions one check looks through.
	useScan = 50
)

// MemoriesUsed queues the current decisions among nodes that are about to
// reach an agent for a check on use. It never blocks on the database or a
// wake: a map insert under its own lock, nothing when the extraction is off
// or the queue is full. A decision already queued keeps its place.
func (e *Engine) MemoriesUsed(nodes []store.BrainNode) {
	if len(nodes) == 0 || e.Config == nil || !e.Enabled() {
		return
	}
	now := e.now().UnixMilli()
	e.usedMu.Lock()
	defer e.usedMu.Unlock()
	if e.used == nil {
		e.used = map[int64]int64{}
	}
	for _, n := range nodes {
		if n.Kind != store.BrainDecision || n.SupersededBy != 0 || n.Source.Project == "" || n.ID <= 0 {
			continue
		}
		if _, ok := e.used[n.ID]; ok {
			continue
		}
		if len(e.used) >= UseQueueMax {
			return
		}
		e.used[n.ID] = now
	}
}

// usedItem is one queued decision and when it was first used.
type usedItem struct{ id, at int64 }

// Queued is the decisions waiting for a check on use, the oldest used
// first.
func (e *Engine) Queued() []int64 {
	items := e.usedQueue()
	out := make([]int64, len(items))
	for i, it := range items {
		out[i] = it.id
	}
	return out
}

func (e *Engine) usedQueue() []usedItem {
	e.usedMu.Lock()
	out := make([]usedItem, 0, len(e.used))
	for id, at := range e.used {
		out = append(out, usedItem{id, at})
	}
	e.usedMu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].at != out[j].at {
			return out[i].at < out[j].at
		}
		return out[i].id < out[j].id
	})
	return out
}

// dropUsed takes decisions out of the queue.
func (e *Engine) dropUsed(ids []int64) {
	e.usedMu.Lock()
	for _, id := range ids {
		delete(e.used, id)
	}
	e.usedMu.Unlock()
}

// leftover reports whether the daily limit leaves room for a check on use:
// under UseShare of the token limit, and of the reads limit for an agent
// that reports no tokens.
func (e *Engine) leftover(ctx context.Context) bool {
	if e.capReached(ctx) != "" {
		return false
	}
	if float64(e.spent(ctx)) >= UseShare*float64(e.dailyCap()) {
		return false
	}
	return float64(e.noUsageReads(ctx)) < UseShare*float64(e.dailyReads())
}

// useBatch is what the next check on use compares: the queued decisions in
// order, each against its newer candidates, until UseCheckMemories have
// some or UseCheckPairs pairs are reached. taken is the queued ids it is
// done with — compared, or with nothing to compare, or no longer a current
// decision — and at when each compared one was first used.
func (e *Engine) useBatch(ctx context.Context, queued []usedItem) (pairs []ConflictPair, at map[int64]int64, taken []int64, err error) {
	db := e.Store.DB()
	if len(queued) > useScan {
		queued = queued[:useScan]
	}
	ids := make([]int64, len(queued))
	for i, it := range queued {
		ids[i] = it.id
	}
	nodes, err := store.BrainUsedDecisions(ctx, db, ids)
	if err != nil {
		return nil, nil, nil, err
	}
	byID := make(map[int64]store.BrainNode, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	excluded := ExcludedProjects(e.Config().Exclude)
	at = map[int64]int64{}
	with := 0
	for _, it := range queued {
		n, ok := byID[it.id]
		if !ok || slices.Contains(excluded, n.Source.Project) {
			taken = append(taken, it.id)
			continue
		}
		if with >= UseCheckMemories || len(pairs) >= UseCheckPairs {
			break
		}
		cands, err := store.BrainNewerConflictCandidates(ctx, db, n, ConflictPairsPerMemory)
		if err != nil {
			return nil, nil, nil, err
		}
		if len(cands) > UseCheckPairs-len(pairs) {
			if len(pairs) > 0 {
				break // the next check takes it
			}
			cands = cands[:UseCheckPairs]
		}
		taken = append(taken, it.id)
		if len(cands) == 0 {
			continue
		}
		for _, c := range cands {
			pairs = append(pairs, ConflictPair{Newer: c, Older: n})
		}
		at[n.ID] = it.at
		with++
	}
	return pairs, at, taken, nil
}

// checkOnUse makes at most one check on use: the queued decisions, oldest
// used first, each against the newer current decisions on its topics. did
// is true when the reader was called. It waits while the last one is under
// UseCheckEvery old and while the daily limit leaves less than UseShare
// free; a failure keeps the queue for the next, and after MaxFailures in a
// row the batch is recorded skipped and dropped.
func (e *Engine) checkOnUse(ctx context.Context) (did bool, err error) {
	if !e.Enabled() {
		return false, nil
	}
	queued := e.usedQueue()
	if len(queued) == 0 || !e.leftover(ctx) {
		return false, nil
	}
	db := e.Store.DB()
	now := e.now().UnixMilli()
	last, err := store.BrainLastRunAt(ctx, db, store.BrainConflictsUseSession)
	if err != nil {
		return false, err
	}
	if last > 0 && now < last+UseCheckEvery.Milliseconds() {
		return false, nil
	}
	pairs, at, taken, err := e.useBatch(ctx, queued)
	if err != nil {
		return false, err
	}
	if len(pairs) == 0 {
		// Nothing newer on their topics, or every pair checked already.
		e.dropUsed(taken)
		return false, nil
	}
	lo, hi := pairs[0].Older.ID, pairs[0].Older.ID
	for _, p := range pairs {
		lo, hi = min(lo, p.Older.ID), max(hi, p.Older.ID)
	}
	run := e.newRun(ctx, store.BrainRun{SessionID: store.BrainConflictsUseSession, FromEventID: lo, ThroughEventID: hi, StartedAt: now})
	failures, _, err := store.BrainFailures(ctx, db, store.BrainConflictsUseSession)
	if err != nil {
		return false, err
	}
	if failures >= MaxFailures {
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, "gave up after repeated failures", now
		_, err := store.InsertBrainRun(ctx, db, run)
		e.dropUsed(taken)
		return false, err
	}
	res, callErr := e.call(ctx, Request{System: ConflictSystem, Prompt: ConflictPrompt(pairs), Schema: ConflictSchema}, &run)
	run.FinishedAt = e.now().UnixMilli()
	var verdicts map[int]conflictVerdict
	if callErr == nil {
		verdicts, callErr = ParseConflicts(res.JSON, len(pairs))
	}
	if callErr != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		run.Status, run.Error = store.BrainRunFailed, clip(callErr.Error(), 500)
		if _, err := store.InsertBrainRun(ctx, db, run); err != nil {
			return true, err
		}
		e.log().Warn("second brain: a conflict check on use failed", "component", "brain", "err", callErr)
		return true, nil
	}
	run.Status = store.BrainRunOK
	if err := e.keepVerdicts(ctx, run, pairs, verdicts, func(p ConflictPair) int64 { return at[p.Older.ID] }); err != nil {
		return true, err
	}
	e.dropUsed(taken)
	return true, nil
}
