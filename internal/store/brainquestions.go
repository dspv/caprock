package store

import (
	"context"
	"math"
	"slices"
	"unicode/utf8"
)

// Open questions that were settled (ADR-063, amended 2026-12-27). A question
// is a memory of something undecided; the decision or finding that settles it
// comes later, often in another session, and nothing said so: every question
// stayed open for good. The memory that answers one supersedes it, the edge a
// decision gets when a newer one replaces it, so everything that leaves out
// or ranks last what no longer holds does so for an answered question too.

// BrainQuestionsSession is the brain_runs.session_id of a check of old
// questions. No session has it.
const BrainQuestionsSession = "caprock:questions"

// brainBatchSessions are the brain_runs.session_id values of the calls over
// kept memories, none of them a session's read: the re-tag, the names
// backfill, the conflict checks, the new rules' and the project instructions'
// drafts, and the questions check.
const brainBatchSessions = `'` + BrainRetagSession + `', '` + BrainNamesSession + `', '` + BrainConflictsSession + `', '` +
	BrainConflictsUseSession + `', '` + BrainRuleSession + `', '` + BrainInstructionsSession + `', '` + BrainQuestionsSession + `'`

const (
	// brainAnswerShare is the least part of a question's keywords, weighed
	// by how rare each is in the project, a memory must share to be asked
	// about as its answer; and brainAnswerWords how many of them.
	brainAnswerShare = 0.25
	brainAnswerWords = 2
	// brainAnswerScan is the most memories on a question's topics looked
	// through, the first kept after it first: an answer mostly comes soon.
	brainAnswerScan = 400
	// brainOpenScan is the most open questions of a project a read's text
	// is matched against, newest first.
	brainOpenScan = 2000
)

// brainSaidAt is when a memory was said: its passage's time, else when it was
// kept. A backfill keeps today what was said a month ago.
const brainSaidAt = `CASE WHEN n.source_ts > 0 THEN n.source_ts ELSE n.created_at END`

// brainKeywordWords are a memory's keywords, folded: each whole, and each
// word of it that says something.
func brainKeywordWords(n BrainNode) map[string]bool {
	out := map[string]bool{}
	for _, k := range n.Keywords {
		if p := recallPhrase(k); p != "" {
			out[p] = true
		}
		eachToken(FoldSearch(k), func(t string) bool {
			if utf8.RuneCountInString(t) >= 3 && !brainRecallStopwords[t] {
				out[t] = true
			}
			return true
		})
	}
	return out
}

// BrainWordWeights is how rare each keyword is among a project's memories.
type BrainWordWeights struct {
	n  int
	df map[string]int
}

func (w BrainWordWeights) of(word string) float64 {
	return math.Log(1 + float64(w.n)/float64(max(w.df[word], 1)))
}

// ReadBrainWordWeights counts the keywords of a project's memories.
func ReadBrainWordWeights(ctx context.Context, q Querier, project string) (BrainWordWeights, error) {
	w := BrainWordWeights{df: map[string]int{}}
	rows, err := q.QueryContext(ctx, `SELECT keywords FROM brain_nodes
		WHERE project = ? AND kind IN ('decision', 'finding', 'question')`, project)
	if err != nil {
		return w, err
	}
	defer rows.Close()
	for rows.Next() {
		var n BrainNode
		if err := rows.Scan(&n.Keywords); err != nil {
			return w, err
		}
		w.n++
		for t := range brainKeywordWords(n) {
			w.df[t]++
		}
	}
	return w, rows.Err()
}

// BrainQuestionCursor is the highest question id a check went through without
// failing: the next goes on above it.
func BrainQuestionCursor(ctx context.Context, q Querier) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(through_event_id), 0) FROM brain_runs
		WHERE session_id = ? AND status != 'failed'`, BrainQuestionsSession).Scan(&n)
	return n, err
}

// BrainQuestionQueue returns the open questions with a project above a memory
// id, lowest id first, at most limit; none from an import, whose questions
// are the user's notes to themselves. One kept on another of the user's computers
// is among them: that one may read no more.
func BrainQuestionQueue(ctx context.Context, q Querier, after int64, limit int) ([]BrainNode, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.id > ? AND n.kind = 'question' AND n.project != '' AND n.imported_from = '' AND `+brainNotSuperseded+`
		ORDER BY n.id LIMIT ?`, after, limit)
	if err != nil {
		return nil, err
	}
	return scanBrainRows(rows)
}

// BrainAnswerCandidates returns what may have settled an open question: the
// decisions and findings of its project said after it that still hold, share
// a topic or a named entity with it and enough of its keywords, the closest
// first, at most limit — never one it was already asked about with while
// neither has changed since.
func BrainAnswerCandidates(ctx context.Context, q Querier, n BrainNode, w BrainWordWeights, limit int) ([]BrainNode, error) {
	want := brainKeywordWords(n)
	total := 0.0
	for t := range want {
		total += w.of(t)
	}
	if n.Source.Project == "" || total == 0 {
		return []BrainNode{}, nil
	}
	said := n.Source.Ts
	if said == 0 {
		said = n.CreatedAt
	}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.project = ? AND n.kind IN ('decision', 'finding') AND `+brainNotSuperseded+`
		  AND `+brainSaidAt+` > ?
		  AND n.id IN (
		    SELECT e2.src FROM brain_edges e1
		    JOIN brain_nodes t ON t.id = e1.dst
		    JOIN brain_edges e2 ON e2.dst = e1.dst AND e2.src != e1.src AND e2.kind IN ('part_of','mentions')
		    WHERE e1.src = ? AND ((e1.kind = 'part_of' AND t.kind = 'topic') OR e1.kind = 'mentions'))
		  AND NOT EXISTS (SELECT 1 FROM brain_conflict_checks k WHERE k.a = MIN(n.id, ?) AND k.b = MAX(n.id, ?)
		    AND k.a_updated = CASE WHEN k.a = n.id THEN n.updated_at ELSE ? END
		    AND k.b_updated = CASE WHEN k.b = n.id THEN n.updated_at ELSE ? END)
		ORDER BY `+brainSaidAt+`, n.id LIMIT ?`,
		n.Source.Project, said, n.ID, n.ID, n.ID, n.UpdatedAt, n.UpdatedAt, brainAnswerScan)
	if err != nil {
		return nil, err
	}
	nodes, err := scanBrainRows(rows)
	if err != nil {
		return nil, err
	}
	type scored struct {
		n     BrainNode
		share float64
	}
	var list []scored
	for _, c := range nodes {
		sum, shared := 0.0, 0
		for t := range brainKeywordWords(c) {
			if want[t] {
				sum += w.of(t)
				shared++
			}
		}
		if share := sum / total; shared >= brainAnswerWords && share >= brainAnswerShare {
			list = append(list, scored{c, share})
		}
	}
	slices.SortStableFunc(list, func(a, b scored) int {
		switch {
		case a.share > b.share:
			return -1
		case a.share < b.share:
			return 1
		}
		return 0
	})
	out := make([]BrainNode, 0, limit)
	for _, s := range list[:min(len(list), limit)] {
		out = append(out, s.n)
	}
	return out, nil
}

// BrainOpenQuestionsIn returns a project's open questions a text is about: at
// least brainAnswerWords of the words of its title and keywords are in it,
// not the common ones; those with the most, weighed by how few of the
// project's questions hold each, first, at most limit. One asked after until
// (unix ms) is left out.
func BrainOpenQuestionsIn(ctx context.Context, q Querier, project, text string, until int64, limit int) ([]BrainNode, error) {
	if project == "" {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.project = ? AND n.kind = 'question' AND n.imported_from = '' AND `+brainSaidAt+` <= ? AND `+brainNotSuperseded+`
		ORDER BY n.created_at DESC, n.id DESC LIMIT ?`, project, until, brainOpenScan)
	if err != nil {
		return nil, err
	}
	nodes, err := scanBrainRows(rows)
	if err != nil || len(nodes) == 0 {
		return nil, err
	}
	in := map[string]bool{}
	eachToken(FoldSearch(text), func(t string) bool {
		in[t] = true
		return true
	})
	words := make([]map[string]bool, len(nodes))
	w := BrainWordWeights{n: len(nodes), df: map[string]int{}}
	for i, n := range nodes {
		words[i] = map[string]bool{}
		for _, s := range append([]string{n.Title}, n.Keywords...) {
			eachToken(FoldSearch(s), func(t string) bool {
				if utf8.RuneCountInString(t) >= 3 && !brainRecallStopwords[t] && !brainRecallCommon[t] {
					words[i][t] = true
				}
				return true
			})
		}
		for t := range words[i] {
			w.df[t]++
		}
	}
	type scored struct {
		n     BrainNode
		score float64
	}
	var list []scored
	for i, n := range nodes {
		sum, shared := 0.0, 0
		for t := range words[i] {
			if in[t] {
				sum += w.of(t)
				shared++
			}
		}
		if shared >= brainAnswerWords {
			list = append(list, scored{n, sum})
		}
	}
	slices.SortStableFunc(list, func(a, b scored) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	out := make([]BrainNode, 0, limit)
	for _, s := range list[:min(len(list), limit)] {
		out = append(out, s.n)
	}
	return out, nil
}
