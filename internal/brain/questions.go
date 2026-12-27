package brain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/store"
)

// Open questions are closed once something kept later settles them (ADR-063,
// amended 2026-12-27), two ways. A read is shown the project's open questions
// its passages are about and says which a new decision or finding answers
// (Memory.Answers): no call of its own. And every question is checked once,
// QuestionAge after it was kept, against the decisions and findings kept
// since that share its topic and its keywords — which goes through the ones
// from before, oldest first. That check runs at the end of a wake that had
// calls to spare, only from what the daily limit leaves (UseShare), one call
// at most every UseCheckEvery, recorded as brain_runs rows of its own
// (store.BrainQuestionsSession) and counted in the token line. The answer
// supersedes the question (store.BrainSupersede); Undo on the memory opens it
// again, and the pair, recorded as checked, is not asked about a second time.

const (
	// QuestionAge is how old a question is before it is checked: time for
	// its answer to be kept.
	QuestionAge = 3 * 24 * time.Hour
	// QuestionsPerCheck is the most questions with something to compare one
	// check covers, and QuestionPairs the most memories each is asked about
	// with.
	QuestionsPerCheck = 8
	QuestionPairs     = 4
	// questionScan is the most questions one check looks through for some
	// with anything to compare.
	questionScan = 100
	// KnownQuestions is the most open questions a read is shown.
	KnownQuestions = 15
)

// The classes the check answers.
const (
	QuestionAnswered = "answers"
	QuestionOpen     = "open"
)

// QuestionSystem is the check's instructions.
const QuestionSystem = `You keep a developer's record of open questions. You are given numbered pairs from one project, each an open question and a decision or finding kept later, with their ids, titles and summaries. For every pair, give one class:
- answers: the later one settles the question: whoever asks it needs nothing more, because what it asks was decided, found out, done or dropped;
- open: anything else: it touches the same subject, answers only a part, reports progress, says when it will be decided, or answers a different question.
When in doubt, answer open: a question wrongly closed is lost, one left open only waits.
Answer for every pair, by its number, and for no other. Answer only with the JSON asked for.`

// QuestionSchema is the shape of the check's answer, for --json-schema.
const QuestionSchema = `{"type":"object","properties":{"pairs":{"type":"array","items":{"type":"object","properties":{"pair":{"type":"integer"},"class":{"type":"string","enum":["answers","open"]}},"required":["pair","class"]}}},"required":["pairs"]}`

// QuestionPair is one pair the check asks about.
type QuestionPair struct {
	Question, Later store.BrainNode
}

// QuestionPrompt lists the pairs one check sends, numbered from 1.
func QuestionPrompt(pairs []QuestionPair) string {
	var b strings.Builder
	b.WriteString("The pairs (id, title — summary):\n")
	for i, p := range pairs {
		fmt.Fprintf(&b, "\nPair %d (project %s)\nQuestion: %s\nLater %s: %s\n", i+1, p.Question.Source.Project,
			conflictLine(p.Question), p.Later.Kind, conflictLine(p.Later))
	}
	return b.String()
}

// ParseQuestions reads a check's answer: a class per pair number sent, the
// first for a number wins; anything else is left out.
func ParseQuestions(raw json.RawMessage, sent int) (map[int]string, error) {
	var a struct {
		Pairs []struct {
			Pair  int    `json:"pair"`
			Class string `json:"class"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("the reader did not answer in the expected shape: %s", clip(string(raw), 200))
	}
	out := map[int]string{}
	for _, v := range a.Pairs {
		class := strings.ToLower(strings.TrimSpace(v.Class))
		if v.Pair < 1 || v.Pair > sent || (class != QuestionAnswered && class != QuestionOpen) {
			continue
		}
		if _, ok := out[v.Pair]; !ok {
			out[v.Pair] = class
		}
	}
	return out, nil
}

// questionBatch is what the next check asks: the pairs, and the first and
// last question looked through, whether or not they had anything to compare;
// through is 0 when no question is old enough.
func (e *Engine) questionBatch(ctx context.Context) (pairs []QuestionPair, from, through int64, err error) {
	db := e.Store.DB()
	cur, err := store.BrainQuestionCursor(ctx, db)
	if err != nil {
		return nil, 0, 0, err
	}
	queue, err := store.BrainQuestionQueue(ctx, db, cur, questionScan)
	if err != nil {
		return nil, 0, 0, err
	}
	excluded := ExcludedProjects(e.Config().Exclude)
	weights := map[string]store.BrainWordWeights{}
	old := e.now().Add(-QuestionAge).UnixMilli()
	with := 0
	for _, n := range queue {
		// The cursor never goes past a question too young to check.
		if n.CreatedAt > old || with >= QuestionsPerCheck {
			break
		}
		if from == 0 {
			from = n.ID
		}
		through = n.ID
		if slices.Contains(excluded, n.Source.Project) {
			continue
		}
		w, ok := weights[n.Source.Project]
		if !ok {
			if w, err = store.ReadBrainWordWeights(ctx, db, n.Source.Project); err != nil {
				return nil, 0, 0, err
			}
			weights[n.Source.Project] = w
		}
		cands, err := store.BrainAnswerCandidates(ctx, db, n, w, QuestionPairs)
		if err != nil {
			return nil, 0, 0, err
		}
		for _, c := range cands {
			pairs = append(pairs, QuestionPair{Question: n, Later: c})
		}
		if len(cands) > 0 {
			with++
		}
	}
	return pairs, from, through, nil
}

// checkQuestions makes at most one check of open questions; did is true when
// the reader was called. A failure is recorded and tried again at the next
// check; after MaxFailures in a row the batch is recorded skipped and the
// check goes on past it, as the re-tag's does.
func (e *Engine) checkQuestions(ctx context.Context) (did bool, err error) {
	if !e.Enabled() || !e.leftover(ctx) {
		return false, nil
	}
	db := e.Store.DB()
	now := e.now().UnixMilli()
	last, err := store.BrainLastRunAt(ctx, db, store.BrainQuestionsSession)
	if err != nil {
		return false, err
	}
	if last > 0 && now < last+UseCheckEvery.Milliseconds() {
		return false, nil
	}
	pairs, from, through, err := e.questionBatch(ctx)
	if err != nil || through == 0 {
		return false, err
	}
	run := e.newRun(ctx, store.BrainRun{SessionID: store.BrainQuestionsSession, FromEventID: from, ThroughEventID: through, StartedAt: now})
	skip := func(why string) error {
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, why, now
		_, err := store.InsertBrainRun(ctx, db, run)
		return err
	}
	if len(pairs) == 0 {
		return false, skip("nothing to compare")
	}
	failures, _, err := store.BrainFailures(ctx, db, store.BrainQuestionsSession)
	if err != nil {
		return false, err
	}
	if failures >= MaxFailures {
		return false, skip("gave up after repeated failures")
	}
	res, callErr := e.call(ctx, Request{System: QuestionSystem, Prompt: QuestionPrompt(pairs), Schema: QuestionSchema}, &run)
	run.FinishedAt = e.now().UnixMilli()
	var classes map[int]string
	if callErr == nil {
		classes, callErr = ParseQuestions(res.JSON, len(pairs))
	}
	if callErr != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		run.Status, run.Error = store.BrainRunFailed, clip(callErr.Error(), 500)
		if _, err := store.InsertBrainRun(ctx, db, run); err != nil {
			return true, err
		}
		e.log().Warn("second brain: a check of open questions failed", "component", "brain", "err", callErr)
		return true, nil
	}
	run.Status = store.BrainRunOK
	return true, e.keepAnswers(ctx, run, pairs, classes)
}

// keepAnswers records a check that answered — its run, every pair classed as
// checked, and each answer superseding its question — in one transaction,
// then says so on the live socket.
func (e *Engine) keepAnswers(ctx context.Context, run store.BrainRun, pairs []QuestionPair, classes map[int]string) error {
	var closed []int64
	err := e.Store.WithTx(ctx, func(q store.Querier) error {
		id, err := store.InsertBrainRun(ctx, q, run)
		if err != nil {
			return err
		}
		for i, p := range pairs {
			class, ok := classes[i+1]
			if !ok {
				continue
			}
			if err := store.RecordBrainConflictCheck(ctx, q, p.Question, p.Later, run.FinishedAt); err != nil {
				return err
			}
			if class != QuestionAnswered {
				continue
			}
			// Invalid or gone: edited or deleted while the reader read.
			err := store.BrainSupersede(ctx, q, p.Later.ID, p.Question.ID, run.FinishedAt)
			if errors.Is(err, store.ErrBrainInvalid) || errors.Is(err, store.ErrBrainNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if !slices.Contains(closed, p.Question.ID) {
				closed = append(closed, p.Question.ID)
			}
		}
		return store.SetBrainRunNodes(ctx, q, id, len(closed))
	})
	if err != nil {
		return err
	}
	if e.Bus != nil {
		for _, id := range closed {
			e.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"id": id, "op": "changed"}})
		}
	}
	return nil
}
