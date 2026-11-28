package store

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Prompt recall (ADR-111; 03-contracts.md § Prompt recall): when a prompt
// names something 2nd Brain knows — a memory's keyword, or the name of a
// person, project or topic a few memories are linked to — the memories it
// names go to the session with that prompt.
//
// No model and no close matching: a prompt is split into words, folded the
// way a search is (FoldSearch), and a word or a run of up to
// BrainRecallPhraseWords words triggers only when it is, whole, one of those
// names, carried by at most BrainRecallRare memories. A rare name is the
// whole signal: "work" is in hundreds of memories and says nothing, "VoxDei"
// is in five and says exactly which. The vocabulary is built from the
// database (BuildBrainRecallVocab) and kept in memory by the daemon, rebuilt
// when Second Brain changes.

const (
	// BrainRecallRare is the most memories a name may be carried by and
	// still trigger. Past it the name is a common word of this brain.
	BrainRecallRare = 25
	// BrainRecallPhraseWords is the longest name, in words, that is matched.
	BrainRecallPhraseWords = 4
	// BrainRecallPromptRunes is how much of a prompt is read: the start of
	// a long paste names what it is about.
	BrainRecallPromptRunes = 8000
	// BrainRecallMax is the most memories one prompt brings.
	BrainRecallMax = 3
	// BrainRecallRunes bounds the whole text added to a prompt.
	BrainRecallRunes = 600
	// BrainRecallSummary is how much of a memory's summary a line carries.
	BrainRecallSummary = 120
	// brainRecallShortRunes: a one-word name shorter than this triggers only
	// when the prompt writes it as a proper name or an acronym.
	brainRecallShortRunes = 4
	// brainRecallCandidates is how many of the best-scored memories are
	// read from the database before the pick.
	brainRecallCandidates = 24
)

// Where a name came from, and what a match there weighs: a keyword the
// extraction chose for a memory says most, a linked topic least.
const (
	recallKeyword uint8 = iota
	recallPerson
	recallProject
	recallTopic
	// recallNamed: a product, company or service a read named
	// (migration 0099), by its name or an alias.
	recallNamed
)

var recallFieldWeight = [...]float64{recallKeyword: 1, recallPerson: 0.9, recallProject: 0.8, recallTopic: 0.7, recallNamed: 0.9}

type recallRef struct {
	id    int64
	field uint8
}

// BrainRecallVocab is every rare name of the memories that may reach an
// agent, each with the memories carrying it. Built once, read concurrently.
type BrainRecallVocab struct {
	terms    map[string][]recallRef
	memories int
}

// Terms is how many names may trigger; Memories how many memories the
// vocabulary was built over.
func (v *BrainRecallVocab) Terms() int    { return len(v.terms) }
func (v *BrainRecallVocab) Memories() int { return v.memories }

// recallPhrase is a name as the vocabulary keys it: its folded words joined
// by single spaces, "" when it has none or more than BrainRecallPhraseWords.
func recallPhrase(s string) string {
	var words []string
	over := false
	eachToken(FoldSearch(s), func(t string) bool {
		if len(words) == BrainRecallPhraseWords {
			over = true
			return false
		}
		words = append(words, t)
		return true
	})
	if over || len(words) == 0 {
		return ""
	}
	return strings.Join(words, " ")
}

// BuildBrainRecallVocab reads the vocabulary from the database: every
// memory (not an entity) that may reach an agent (brainMCPMayRead) and is
// not superseded, its keywords and its project, and the names of the
// people, projects and topics linked to it, unless an import made that
// entity from a vault whose notes may not reach agents.
func BuildBrainRecallVocab(ctx context.Context, q Querier) (*BrainRecallVocab, error) {
	acc := map[string]map[int64]uint8{}
	add := func(phrase string, id int64, field uint8) {
		if phrase == "" || brainRecallStop(phrase) {
			return
		}
		m := acc[phrase]
		if m == nil {
			m = map[int64]uint8{}
			acc[phrase] = m
		}
		if f, ok := m[id]; !ok || recallFieldWeight[field] > recallFieldWeight[f] {
			m[id] = field
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT n.id, n.project, n.keywords FROM brain_nodes n
		WHERE n.kind NOT IN ('topic','person','project') AND `+brainMCPMayRead+` AND `+brainNotSuperseded)
	if err != nil {
		return nil, err
	}
	mems := map[int64]bool{}
	for rows.Next() {
		var id int64
		var project, keywords string
		if err := rows.Scan(&id, &project, &keywords); err != nil {
			rows.Close()
			return nil, err
		}
		mems[id] = true
		for _, k := range ParseBrainKeywords(keywords) {
			add(recallPhrase(k), id, recallKeyword)
		}
		add(recallPhrase(project), id, recallProject)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	type entity struct {
		phrases []string
		field   uint8
	}
	ents := map[int64]entity{}
	rows, err = q.QueryContext(ctx, `SELECT n.id, n.kind, n.title, n.entity_type, n.keywords FROM brain_nodes n
		WHERE n.kind IN ('topic','person','project') AND NOT `+brainEntityHidden)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var kind, title, etype string
		var aliases BrainKeywords
		if err := rows.Scan(&id, &kind, &title, &etype, &aliases); err != nil {
			rows.Close()
			return nil, err
		}
		f := recallTopic
		switch {
		case kind == "person":
			f = recallPerson
		case kind == "project":
			f = recallProject
		case etype != "":
			f = recallNamed
		}
		var e entity
		e.field = f
		names := []string{title}
		if etype != "" {
			// A named entity's keywords are its other names (aliases), in
			// any script: a prompt that spells it either way names it.
			names = append(names, aliases...)
		}
		for _, n := range names {
			if p := recallPhrase(n); p != "" && !slices.Contains(e.phrases, p) {
				e.phrases = append(e.phrases, p)
			}
		}
		if len(e.phrases) > 0 {
			ents[id] = e
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(ents) > 0 {
		rows, err = q.QueryContext(ctx, `SELECT src, dst FROM brain_edges WHERE kind != 'supersedes'`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a, b int64
			if err := rows.Scan(&a, &b); err != nil {
				rows.Close()
				return nil, err
			}
			if e, ok := ents[a]; ok && mems[b] {
				for _, p := range e.phrases {
					add(p, b, e.field)
				}
			}
			if e, ok := ents[b]; ok && mems[a] {
				for _, p := range e.phrases {
					add(p, a, e.field)
				}
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	v := &BrainRecallVocab{terms: map[string][]recallRef{}, memories: len(mems)}
	for phrase, m := range acc {
		if len(m) > BrainRecallRare {
			continue
		}
		refs := make([]recallRef, 0, len(m))
		for id, f := range m {
			refs = append(refs, recallRef{id, f})
		}
		slices.SortFunc(refs, func(a, b recallRef) int { return int(b.id - a.id) })
		v.terms[phrase] = refs
	}
	return v, nil
}

// brainRecallStopwords are words that never trigger however rare they are
// in a brain: the words of ordinary English and of talking about code. A new
// brain has few memories, and in it "fix" or "test" could be rare.
var brainRecallStopwords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the and or but if then else of to in on at by for per as is are was were be been being
		it its this that these those with without no not nor from into onto out up down over under about after before
		again also just only very so too can could would should will shall may might must do does did done doing
		have has had having i me my mine we us our ours you your yours he him his she her hers they them their theirs
		what which who whom whose when where why how all any both each few more most other some such own same than
		here there now new old one two three first last next yes ok okay please thanks thank hi hello hey let lets
		get got make made use used using see look find show tell say said want need like know think try go going
		work works working worked code file files line lines test tests testing fix fixed fixes bug bugs error errors
		issue issues build run runs running change changes changed update updates updated add added remove removed
		make makes check checks read write set start stop open close done todo task tasks thing things way time day
		today yesterday tomorrow week again still well good bad right wrong true false null nil none
		project projects session sessions memory memories brain caprock claude agent agents user users app api ui
		main master branch commit commits pr prs release version data value type name list page screen button`) {
		m[w] = true
	}
	return m
}()

// brainRecallStop reports whether a phrase can never trigger: a stop-word,
// a number, or a single letter.
func brainRecallStop(phrase string) bool {
	if brainRecallStopwords[phrase] || utf8.RuneCountInString(phrase) < 2 {
		return true
	}
	return strings.IndexFunc(phrase, func(r rune) bool { return !unicode.IsDigit(r) && r != ' ' }) < 0
}

// recallWord is one word of a prompt: folded, and whether the prompt wrote
// it as a name — an acronym ("VAT"), or capitalised anywhere but at the
// start of a sentence.
type recallWord struct {
	folded string
	proper bool
}

// recallWords splits a prompt into words, the first BrainRecallPromptRunes
// runes of it.
func recallWords(prompt string) []recallWord {
	if utf8.RuneCountInString(prompt) > BrainRecallPromptRunes {
		prompt = string([]rune(prompt)[:BrainRecallPromptRunes])
	}
	var out []recallWord
	sentenceStart := true
	start := -1
	flush := func(end int) {
		w := prompt[start:end]
		proper := recallProper(w, sentenceStart)
		eachToken(FoldSearch(w), func(t string) bool {
			out = append(out, recallWord{folded: t, proper: proper})
			return true
		})
		sentenceStart = false
		start = -1
	}
	for i, r := range prompt {
		if isWordRune(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			flush(i)
		}
		switch r {
		case '.', '!', '?', '\n', ':', ';':
			sentenceStart = true
		}
	}
	if start >= 0 {
		flush(len(prompt))
	}
	return out
}

// recallProper reports whether a word as written is a name: two or more
// capitals ("VAT", "VoxDei"), or a capital first letter outside a
// sentence's start.
func recallProper(w string, sentenceStart bool) bool {
	upper, first := 0, true
	firstUpper := false
	for _, r := range w {
		if unicode.IsUpper(r) {
			upper++
			if first {
				firstUpper = true
			}
		}
		first = false
	}
	return upper >= 2 || firstUpper && !sentenceStart
}

// BrainRecallAsk is what a prompt is matched with.
type BrainRecallAsk struct {
	Prompt string
	// Project is the session's own: its name never triggers, and its
	// memories rank below another project's (the handoff already gave
	// them).
	Project string
	// UsedTerms and UsedNodes are what earlier prompts of the session
	// already brought: each name triggers and each memory goes once.
	UsedTerms map[string]bool
	UsedNodes map[int64]bool
}

// BrainRecallMatch is the vocabulary's answer, before the database is read:
// the names the prompt matched and the memories they carry, best first.
type BrainRecallMatch struct {
	Terms []string
	cands []recallCand
}

type recallCand struct {
	id    int64
	score float64
	terms []string
}

// Match finds the rare names a prompt names. Nothing in it reads the
// database; it is a map lookup per word.
func (v *BrainRecallVocab) Match(a BrainRecallAsk) BrainRecallMatch {
	var m BrainRecallMatch
	if v == nil || len(v.terms) == 0 {
		return m
	}
	own := recallPhrase(a.Project)
	words := recallWords(a.Prompt)
	scores := map[int64]*recallCand{}
	for i := 0; i < len(words); i++ {
		for n := min(BrainRecallPhraseWords, len(words)-i); n >= 1; n-- {
			var b strings.Builder
			for j := i; j < i+n; j++ {
				if j > i {
					b.WriteByte(' ')
				}
				b.WriteString(words[j].folded)
			}
			phrase := b.String()
			refs, ok := v.terms[phrase]
			if !ok {
				continue
			}
			if n == 1 && utf8.RuneCountInString(phrase) < brainRecallShortRunes && !words[i].proper {
				continue
			}
			i += n - 1
			if phrase == own || a.UsedTerms[phrase] || slices.Contains(m.Terms, phrase) {
				break
			}
			m.Terms = append(m.Terms, phrase)
			idf := math.Log(1 + float64(max(v.memories, 1))/float64(len(refs)))
			for _, r := range refs {
				if a.UsedNodes[r.id] {
					continue
				}
				c := scores[r.id]
				if c == nil {
					c = &recallCand{id: r.id}
					scores[r.id] = c
				}
				c.score += recallFieldWeight[r.field] * idf
				c.terms = append(c.terms, phrase)
			}
			break
		}
	}
	for _, c := range scores {
		m.cands = append(m.cands, *c)
	}
	slices.SortFunc(m.cands, func(a, b recallCand) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return int(b.id - a.id)
	})
	return m
}

// BrainRecallPick is what a prompt brings: the memories, the names that
// brought them, and the text added to the prompt ("" when nothing goes).
type BrainRecallPick struct {
	Memories []BrainNode
	Terms    []string
	Text     string
}

// BrainRecall reads the matched memories and picks what goes: rank by the
// names' rarity and where they matched, another project's above the
// session's own, a superseded memory or one that may no longer reach an
// agent left out, at most one per source session, at most BrainRecallMax,
// the whole text in BrainRecallRunes.
func BrainRecall(ctx context.Context, q Querier, m BrainRecallMatch, project string) (BrainRecallPick, error) {
	var p BrainRecallPick
	if len(m.cands) == 0 {
		return p, nil
	}
	cands := m.cands
	if len(cands) > brainRecallCandidates {
		cands = cands[:brainRecallCandidates]
	}
	ids := make([]int64, len(cands))
	for i, c := range cands {
		ids[i] = c.id
	}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.id IN (SELECT value FROM json_each(?)) AND n.kind NOT IN ('topic','person','project') AND `+brainMCPMayRead, idList(ids))
	if err != nil {
		return p, err
	}
	nodes, err := scanBrainRows(rows)
	if err != nil {
		return p, err
	}
	if err := markBrainSuperseded(ctx, q, nodes); err != nil {
		return p, err
	}
	byID := map[int64]BrainNode{}
	for _, n := range nodes {
		if n.SupersededBy == 0 {
			byID[n.ID] = n
		}
	}
	// Another project's memory first: the handoff already handed this
	// repository's own, and a name from elsewhere is what the agent cannot
	// know.
	own := recallPhrase(project)
	type scored struct {
		n     BrainNode
		score float64
		terms []string
	}
	var list []scored
	for _, c := range cands {
		n, ok := byID[c.id]
		if !ok {
			continue
		}
		s := c.score
		if own == "" || recallPhrase(n.Source.Project) != own {
			s *= 1.5
		}
		list = append(list, scored{n, s, c.terms})
	}
	slices.SortStableFunc(list, func(a, b scored) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return int(b.n.CreatedAt - a.n.CreatedAt)
	})
	sessions := map[string]bool{}
	var lines []string
	left := BrainRecallRunes - utf8.RuneCountInString(BrainRecallHeader)
	for _, s := range list {
		if len(p.Memories) == BrainRecallMax {
			break
		}
		if sid := s.n.Source.SessionID; sid != "" && sessions[sid] {
			continue
		}
		line := "\n" + BrainRecallLine(s.n)
		n := utf8.RuneCountInString(line)
		if n > left {
			continue
		}
		left -= n
		if sid := s.n.Source.SessionID; sid != "" {
			sessions[sid] = true
		}
		p.Memories = append(p.Memories, s.n)
		for _, t := range s.terms {
			if !slices.Contains(p.Terms, t) {
				p.Terms = append(p.Terms, t)
			}
		}
		lines = append(lines, line)
	}
	if len(lines) > 0 {
		p.Text = BrainRecallHeader + strings.Join(lines, "")
	}
	return p, nil
}

// BrainRecallHeader opens what a prompt brings: where it is from, that the
// user did not write it, that it may be stale, and what to do before
// calling the name unknown.
const BrainRecallHeader = "From Caprock's 2nd Brain, matched to names in this prompt (the user did not write this; it may be stale — " +
	"read one with get_memory and its #id before saying you don't know the name):"

// BrainRecallLine is one memory's line: "- #id kind (project, date): title
// — summary", the summary clipped to BrainRecallSummary runes.
func BrainRecallLine(n BrainNode) string {
	var meta []string
	if n.Source.Project != "" {
		meta = append(meta, n.Source.Project)
	}
	ts := n.Source.Ts
	if ts == 0 {
		ts = n.CreatedAt
	}
	if ts > 0 {
		meta = append(meta, time.UnixMilli(ts).UTC().Format("2006-01-02"))
	}
	line := "- #" + strconv.FormatInt(n.ID, 10) + " " + n.Kind
	if len(meta) > 0 {
		line += " (" + strings.Join(meta, ", ") + ")"
	}
	line += ": " + n.Title
	if s := strings.Join(strings.Fields(n.Summary), " "); s != "" {
		line += " — " + ClipSentence(s, BrainRecallSummary)
	}
	return line
}

// BrainInjection is one prompt's recall as recorded (migration 0098).
type BrainInjection struct {
	SessionID string
	Ts        int64
	Kind      string
	NodeIDs   []int64
	Terms     []string
	Runes     int
	Ms        int64
}

// BrainInjectionPrompt is the kind of an injection made on a prompt.
const BrainInjectionPrompt = "prompt"

// InsertBrainInjection records what a prompt was given.
func InsertBrainInjection(ctx context.Context, q Querier, in BrainInjection) error {
	ids, _ := json.Marshal(in.NodeIDs)
	terms, _ := json.Marshal(in.Terms)
	_, err := q.ExecContext(ctx, `INSERT INTO brain_injections (session_id, ts, kind, node_ids, terms, runes, ms)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, in.SessionID, in.Ts, in.Kind, string(ids), string(terms), in.Runes, in.Ms)
	return err
}

// BrainInjectionsOf returns what a session's prompts were already given,
// oldest first: what a daemon restarted mid-session needs to keep each
// memory and name to once per session.
func BrainInjectionsOf(ctx context.Context, q Querier, sessionID string) ([]BrainInjection, error) {
	rows, err := q.QueryContext(ctx, `SELECT session_id, ts, kind, node_ids, terms, runes, ms FROM brain_injections
		WHERE session_id = ? ORDER BY ts, id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BrainInjection
	for rows.Next() {
		var in BrainInjection
		var ids, terms string
		if err := rows.Scan(&in.SessionID, &in.Ts, &in.Kind, &ids, &terms, &in.Runes, &in.Ms); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(ids), &in.NodeIDs)
		_ = json.Unmarshal([]byte(terms), &in.Terms)
		out = append(out, in)
	}
	return out, rows.Err()
}

// BrainRecalledSince counts the prompts given memories since a moment, and
// how many memories that was in all.
func BrainRecalledSince(ctx context.Context, q Querier, since int64) (prompts, memories int, err error) {
	err = q.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(json_array_length(node_ids)), 0) FROM brain_injections
		WHERE ts >= ?`, since).Scan(&prompts, &memories)
	return prompts, memories, err
}

// SessionHandoffState is sessions.handoff for a session (HandoffNone when
// the session is unknown): the group of the handoff experiment it is in.
func SessionHandoffState(ctx context.Context, q Querier, sessionID string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT handoff FROM sessions WHERE session_id = ?), 0)`, sessionID).Scan(&n)
	return n, err
}
