package brain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/store"
)

// The conflict check (ADR-063, amended 2026-12-01): a read supersedes only
// what it was told the session changed, and links a contradiction only
// between memories of one answer or to an id it was shown. Two decisions
// that clash and that nobody marked — "all API errors return 400" in one
// session, "validation errors return 422" in another — both stay current,
// and an agent handed both picks one at random. So each decision kept is
// compared, after its read, with the current decisions of its project that
// share a topic or a named entity with it, at most ConflictPairsPerMemory
// of them, by the reader in use with its model: the same, an update, a
// contradiction or unrelated. The same and an update supersede the older
// (as a read's supersedes do); a contradiction with a reason is an open
// conflict (store.AddBrainConflict) the user resolves. One call a wake at
// most, after its reads, within the same daily limit; its tokens are a
// brain_runs row of their own (store.BrainConflictsSession), counted in
// the token line like a read's. Nothing goes anywhere a read does not.

const (
	// ConflictPairsPerMemory is the most current decisions one new decision
	// is compared with.
	ConflictPairsPerMemory = 10
	// ConflictMemories is the most new decisions with something to compare
	// one call covers.
	ConflictMemories = 8
	// conflictScan is the most new decisions one check looks through for
	// something to compare.
	conflictScan = 50
	// conflictSummaryRunes clips a decision's summary in the prompt.
	conflictSummaryRunes = 300
)

// The classes the check answers.
const (
	ConflictSame        = "same"
	ConflictUpdates     = "updates"
	ConflictContradicts = "contradicts"
	ConflictUnrelated   = "unrelated"
)

// ConflictSystem is the check's instructions.
const ConflictSystem = `You keep a developer's record of decisions consistent. You are given numbered pairs of decisions from one project, each a newer one and an older one, with their ids, titles and summaries. For every pair, give one class:
- same: both say the same thing;
- updates: the newer one deliberately changes, replaces or reverses the older one on the same matter, so the older no longer holds;
- contradicts: both cannot be followed at once, and nothing says the newer replaces the older — an agent given both would not know which to follow;
- unrelated: they are about different things, or both can hold together.
When in doubt between updates and contradicts, answer contradicts. For contradicts, give a reason: one line of at most 160 characters saying what clashes, in the language the decisions are written in. Never repeat a credential, a card number or a bank detail.
Answer for every pair, by its number, and for no other. Answer only with the JSON asked for.`

// ConflictSchema is the shape of the check's answer, for --json-schema.
const ConflictSchema = `{"type":"object","properties":{"pairs":{"type":"array","items":{"type":"object","properties":{"pair":{"type":"integer"},"class":{"type":"string","enum":["same","updates","contradicts","unrelated"]},"reason":{"type":"string"}},"required":["pair","class"]}}},"required":["pairs"]}`

// ConflictPair is one pair the check asks about: the newer decision and the
// older one.
type ConflictPair struct {
	Newer, Older store.BrainNode
}

// conflictVerdict is the check's answer for one pair.
type conflictVerdict struct {
	Pair   int    `json:"pair"`
	Class  string `json:"class"`
	Reason string `json:"reason"`
}

// newerOf orders two decisions: the newer kept first.
func newerOf(a, b store.BrainNode) ConflictPair {
	if b.CreatedAt > a.CreatedAt || (b.CreatedAt == a.CreatedAt && b.ID > a.ID) {
		return ConflictPair{Newer: b, Older: a}
	}
	return ConflictPair{Newer: a, Older: b}
}

func conflictLine(n store.BrainNode) string {
	line := fmt.Sprintf("#%d %s", n.ID, strings.Join(strings.Fields(n.Title), " "))
	if s := strings.Join(strings.Fields(n.Summary), " "); s != "" {
		line += " — " + clip(s, conflictSummaryRunes)
	}
	return line
}

// ConflictPrompt lists the pairs one check sends, numbered from 1.
func ConflictPrompt(pairs []ConflictPair) string {
	var b strings.Builder
	if len(pairs) > 0 && pairs[0].Newer.Source.Project != "" {
		fmt.Fprintf(&b, "Project: %s\n", pairs[0].Newer.Source.Project)
	}
	b.WriteString("The pairs (id, title — summary):\n")
	for i, p := range pairs {
		fmt.Fprintf(&b, "\nPair %d\nNewer: %s\nOlder: %s\n", i+1, conflictLine(p.Newer), conflictLine(p.Older))
	}
	return b.String()
}

// ParseConflicts reads a check's answer: a verdict per pair number sent
// (the first for a number wins), its class one of the four; anything else
// is left out.
func ParseConflicts(raw json.RawMessage, sent int) (map[int]conflictVerdict, error) {
	var a struct {
		Pairs []conflictVerdict `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("the reader did not answer in the expected shape: %s", clip(string(raw), 200))
	}
	out := map[int]conflictVerdict{}
	for _, v := range a.Pairs {
		v.Class = strings.ToLower(strings.TrimSpace(v.Class))
		if v.Pair < 1 || v.Pair > sent || !slices.Contains([]string{ConflictSame, ConflictUpdates, ConflictContradicts, ConflictUnrelated}, v.Class) {
			continue
		}
		if _, ok := out[v.Pair]; !ok {
			out[v.Pair] = v
		}
	}
	return out, nil
}

// conflictBatch is what the next check compares: the pairs, and the new
// decisions looked through (first and last id), whether or not they had
// anything to compare.
func (e *Engine) conflictBatch(ctx context.Context) (pairs []ConflictPair, from, through int64, err error) {
	db := e.Store.DB()
	cur, err := store.BrainConflictCursor(ctx, db)
	if err != nil {
		return nil, 0, 0, err
	}
	queue, err := store.BrainConflictQueue(ctx, db, cur, conflictScan)
	if err != nil || len(queue) == 0 {
		return nil, 0, 0, err
	}
	excluded := ExcludedProjects(e.Config().Exclude)
	seen := map[[2]int64]bool{}
	from, with := queue[0].ID, 0
	for _, n := range queue {
		if with >= ConflictMemories {
			break
		}
		through = n.ID
		if slices.Contains(excluded, n.Source.Project) {
			continue
		}
		cands, err := store.BrainConflictCandidates(ctx, db, n, ConflictPairsPerMemory)
		if err != nil {
			return nil, 0, 0, err
		}
		paired := false
		for _, o := range cands {
			k := [2]int64{min(n.ID, o.ID), max(n.ID, o.ID)}
			if seen[k] {
				continue
			}
			seen[k] = true
			pairs = append(pairs, newerOf(n, o))
			paired = true
		}
		if paired {
			with++
		}
	}
	return pairs, from, through, nil
}

// checkConflicts makes at most one conflict check: the decisions kept since
// the last one, each against its project's current decisions that share a
// topic or a named entity with it. did is true when the reader was called.
// A failure is recorded and retried after retryAfter, doubling; after
// MaxFailures the batch is recorded skipped and the check goes on past it,
// as the re-tag's does.
func (e *Engine) checkConflicts(ctx context.Context) (did bool, err error) {
	if !e.Enabled() {
		return false, nil
	}
	if msg := e.capReached(ctx); msg != "" {
		return false, nil
	}
	db := e.Store.DB()
	pairs, from, through, err := e.conflictBatch(ctx)
	if err != nil || through == 0 {
		return false, err
	}
	started := e.now().UnixMilli()
	run := e.newRun(ctx, store.BrainRun{SessionID: store.BrainConflictsSession, FromEventID: from, ThroughEventID: through, StartedAt: started})
	if len(pairs) == 0 {
		// Nothing shares a topic or a name: the cursor moves past them.
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, "nothing to compare", started
		_, err := store.InsertBrainRun(ctx, db, run)
		return false, err
	}
	n, last, err := store.BrainFailures(ctx, db, store.BrainConflictsSession)
	if err != nil {
		return false, err
	}
	if n >= MaxFailures {
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, "gave up after repeated failures", started
		_, err := store.InsertBrainRun(ctx, db, run)
		return false, err
	}
	if n > 0 && started < last+(retryAfter<<(n-1)).Milliseconds() {
		return false, nil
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
		e.log().Warn("second brain: a conflict check failed", "component", "brain", "err", callErr)
		return true, nil
	}
	run.Status = store.BrainRunOK
	if err := e.keepVerdicts(ctx, run, pairs, verdicts, nil); err != nil {
		return true, err
	}
	return true, nil
}

// keepVerdicts records a check that answered — its run, and each pair's
// verdict: same and updates supersede the older, contradicts with a reason
// opens a conflict, in line at usedAt(pair) (nil: when found) — and every
// pair answered as checked (store.RecordBrainConflictCheck), in one
// transaction; then says so on the live socket.
func (e *Engine) keepVerdicts(ctx context.Context, run store.BrainRun, pairs []ConflictPair, verdicts map[int]conflictVerdict, usedAt func(ConflictPair) int64) error {
	found, superseded := 0, []int64{}
	err := e.Store.WithTx(ctx, func(q store.Querier) error {
		id, err := store.InsertBrainRun(ctx, q, run)
		if err != nil {
			return err
		}
		now := run.FinishedAt
		for i, p := range pairs {
			v, ok := verdicts[i+1]
			if !ok {
				continue
			}
			if err := store.RecordBrainConflictCheck(ctx, q, p.Newer, p.Older, now); err != nil {
				return err
			}
			switch v.Class {
			case ConflictSame, ConflictUpdates:
				// One may have been superseded by an earlier pair of this
				// answer; BrainSupersede still links them, which is harmless.
				err := store.BrainSupersede(ctx, q, p.Newer.ID, p.Older.ID, now)
				if err != nil && !errors.Is(err, store.ErrBrainInvalid) {
					return err
				}
				if err == nil {
					superseded = append(superseded, p.Older.ID)
				}
			case ConflictContradicts:
				if strings.TrimSpace(v.Reason) == "" {
					continue
				}
				at := now
				if usedAt != nil {
					at = usedAt(p)
				}
				added, err := store.AddBrainConflictUsed(ctx, q, p.Newer.ID, p.Older.ID, v.Reason, id, now, at)
				if err != nil && !errors.Is(err, store.ErrBrainInvalid) {
					return err
				}
				if added {
					found++
				}
			}
		}
		return store.SetBrainRunNodes(ctx, q, id, found)
	})
	if err != nil {
		return err
	}
	if e.Bus != nil {
		for _, id := range superseded {
			e.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"id": id, "op": "changed"}})
		}
		if found > 0 {
			open, _ := store.CountOpenBrainConflicts(ctx, e.Store.DB())
			e.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "conflicts", "open": open}})
		}
	}
	return nil
}
