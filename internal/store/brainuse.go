package store

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Whether agents used what 2nd Brain brought them (ADR-111, amended
// 2026-11-29; migration 0100). Each brain_injections row — a prompt's
// recall, or a new session's handoff — is judged once the turn it went into
// has ended: used when, in that turn, the agent called Caprock's
// get_memory with one of its memory ids, called search_memories for one of
// its names, or its answer quoted one of its memories. Conservative on
// purpose: a name the user typed, or a word every answer uses, is never
// proof.

// BrainInjectionHandoff is the kind of an injection made on SessionStart:
// the memories a new session was handed with its handoff.
const BrainInjectionHandoff = "handoff"

// How an injection was seen used, as used_signal records it.
const (
	BrainUsedGet    = "get_memory"
	BrainUsedSearch = "search_memories"
	BrainUsedQuoted = "quoted"
)

const (
	// brainUseSettle is how long after a turn ends it is judged, so the
	// transcript's prose of it is in.
	brainUseSettle = 2 * 60 * 1000
	// brainUseMaxWait is how long a turn that never ended (a session
	// closed mid-turn, a daemon that missed the Stop) is waited for before
	// what there is of it is judged.
	brainUseMaxWait = 6 * 60 * 60 * 1000
	// brainUseLookBack is how far before an injection the user's prompt is
	// looked for: its event is recorded just before the answer.
	brainUseLookBack = 60 * 1000
	// brainUseTitleRun is how many of a title's words in a row an answer
	// must repeat to quote it.
	brainUseTitleRun = 4
	// brainUseWords is how many of a memory's distinctive words an answer
	// must use, none of them typed by the user, to quote it.
	brainUseWords = 2
	// brainUseRows is the most events of one turn read.
	brainUseRows = 2000
)

// brainCaprockMemoryTool reports which of Caprock's memory tools a tool
// call is, "" for any other. Claude Code spells one mcp__caprock__get_memory;
// other agents spell the server and the tool their own way, so any name
// that holds "caprock" and ends with the tool's counts.
func brainCaprockMemoryTool(tool string) string {
	t := strings.ToLower(tool)
	if !strings.Contains(t, "caprock") {
		return ""
	}
	switch {
	case strings.HasSuffix(t, "get_memory"):
		return BrainUsedGet
	case strings.HasSuffix(t, "search_memories"):
		return BrainUsedSearch
	}
	return ""
}

// BrainUseCall is one call to a Caprock tool in a judged turn.
type BrainUseCall struct {
	Tool  string
	Input string
}

// BrainUseTurn is what a judged turn holds: what the user typed in it, the
// agent's prose, and its calls to Caprock's tools.
type BrainUseTurn struct {
	User   string
	Answer string
	Calls  []BrainUseCall
}

var (
	brainUseIDField    = regexp.MustCompile(`"id"\s*:\s*"?(\d+)`)
	brainUseQueryField = regexp.MustCompile(`"query"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	brainUseHashID     = regexp.MustCompile(`#(\d+)\b`)
)

// brainUseUnwrap is a call's input as an object's JSON: an agent that
// stores its arguments as a JSON string has them unwrapped.
func brainUseUnwrap(in string) string {
	var s string
	if json.Unmarshal([]byte(in), &s) == nil {
		return s
	}
	return in
}

// brainUseInputID is the id a get_memory call asked for, 0 when none.
func brainUseInputID(in string) int64 {
	in = brainUseUnwrap(in)
	var v struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal([]byte(in), &v) == nil && len(v.ID) > 0 {
		s := strings.Trim(string(v.ID), `"`)
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
	}
	if m := brainUseIDField.FindStringSubmatch(in); m != nil {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		return n
	}
	return 0
}

// brainUseInputQuery is the query a search_memories call sent.
func brainUseInputQuery(in string) string {
	in = brainUseUnwrap(in)
	var v struct {
		Query string `json:"query"`
	}
	if json.Unmarshal([]byte(in), &v) == nil && v.Query != "" {
		return v.Query
	}
	if m := brainUseQueryField.FindStringSubmatch(in); m != nil {
		if s, err := strconv.Unquote(`"` + m[1] + `"`); err == nil {
			return s
		}
		return m[1]
	}
	return ""
}

// brainUsePhrases is text folded into its words, padded for phrase lookup.
func brainUsePhrases(s string) string {
	var words []string
	eachToken(FoldSearch(s), func(t string) bool {
		words = append(words, t)
		return true
	})
	return " " + strings.Join(words, " ") + " "
}

// brainUseHas reports whether padded folded text holds a folded phrase.
func brainUseHas(padded, phrase string) bool {
	return phrase != "" && strings.Contains(padded, " "+phrase+" ")
}

// brainUseDistinct reports whether a folded word or phrase can show a
// memory was used: not a stop-word or a common word in every part, at
// least four runes.
func brainUseDistinct(phrase string) bool {
	if utf8.RuneCountInString(phrase) < 4 || brainRecallStop(phrase) {
		return false
	}
	for _, w := range strings.Fields(phrase) {
		if !brainRecallCommon[w] && !brainRecallStopwords[w] && utf8.RuneCountInString(w) >= 3 {
			return true
		}
	}
	return false
}

// brainUseDoc is a memory's words for matching a name a search sent.
func brainUseDoc(n BrainNode) string {
	return brainUsePhrases(n.Title + "\n" + n.Summary + "\n" + strings.Join(n.Keywords, ", ") + "\n" + n.Source.Project)
}

// JudgeBrainUse decides whether a turn used an injection's memories: the
// signal, one of the BrainUsed* values ("" when unused), and the memories
// used. Checked in order — a get_memory call for one of the ids, a
// search_memories call for one of the names that brought them (or a
// distinctive keyword of one), the answer citing one as #id, repeating
// brainUseTitleRun words of its title in a row, or using brainUseWords of
// its distinctive keywords and title words — and nothing the user typed
// counts.
func JudgeBrainUse(ids []int64, terms []string, nodes map[int64]BrainNode, t BrainUseTurn) (string, []int64) {
	user := brainUsePhrases(t.User)
	sent := map[int64]bool{}
	for _, id := range ids {
		sent[id] = true
	}
	var got []int64
	for _, c := range t.Calls {
		if brainCaprockMemoryTool(c.Tool) != BrainUsedGet {
			continue
		}
		if id := brainUseInputID(c.Input); sent[id] && !slices.Contains(got, id) {
			got = append(got, id)
		}
	}
	if len(got) > 0 {
		return BrainUsedGet, got
	}
	searched := false
	for _, c := range t.Calls {
		if brainCaprockMemoryTool(c.Tool) != BrainUsedSearch {
			continue
		}
		q := brainUsePhrases(brainUseInputQuery(c.Input))
		for _, term := range terms {
			if !brainUseHas(q, recallPhrase(term)) {
				continue
			}
			searched = true
			for _, id := range ids {
				if n, ok := nodes[id]; ok && brainUseHas(brainUseDoc(n), recallPhrase(term)) && !slices.Contains(got, id) {
					got = append(got, id)
				}
			}
		}
		for _, id := range ids {
			n, ok := nodes[id]
			if !ok || slices.Contains(got, id) {
				continue
			}
			for _, k := range n.Keywords {
				if p := recallPhrase(k); brainUseDistinct(p) && brainUseHas(q, p) {
					got = append(got, id)
					searched = true
					break
				}
			}
		}
	}
	if searched {
		return BrainUsedSearch, got
	}
	answer := brainUsePhrases(t.Answer)
	for _, m := range brainUseHashID.FindAllStringSubmatch(t.Answer, -1) {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && sent[id] && !slices.Contains(got, id) && !strings.Contains(t.User, m[0]) {
			got = append(got, id)
		}
	}
	isTerm := map[string]bool{}
	for _, term := range terms {
		isTerm[recallPhrase(term)] = true
	}
	for _, id := range ids {
		n, ok := nodes[id]
		if !ok || slices.Contains(got, id) {
			continue
		}
		if brainUseTitleQuoted(n.Title, answer, user) {
			got = append(got, id)
			continue
		}
		var words []string
		add := func(p string) {
			if brainUseDistinct(p) && !isTerm[p] && !brainUseHas(user, p) && !slices.Contains(words, p) {
				words = append(words, p)
			}
		}
		for _, k := range n.Keywords {
			add(recallPhrase(k))
		}
		eachToken(FoldSearch(n.Title), func(w string) bool {
			add(w)
			return true
		})
		hits := 0
		for _, w := range words {
			if brainUseHas(answer, w) {
				hits++
			}
		}
		if hits >= brainUseWords {
			got = append(got, id)
		}
	}
	if len(got) > 0 {
		return BrainUsedQuoted, got
	}
	return "", nil
}

// brainUseTitleQuoted reports whether a padded folded answer repeats
// brainUseTitleRun of a title's words in a row, two of them distinctive,
// that the user did not type.
func brainUseTitleQuoted(title, answer, user string) bool {
	var words []string
	eachToken(FoldSearch(title), func(t string) bool {
		words = append(words, t)
		return true
	})
	for i := 0; i+brainUseTitleRun <= len(words); i++ {
		run := words[i : i+brainUseTitleRun]
		distinct := 0
		for _, w := range run {
			if brainUseDistinct(w) {
				distinct++
			}
		}
		p := strings.Join(run, " ")
		if distinct >= 2 && brainUseHas(answer, p) && !brainUseHas(user, p) {
			return true
		}
	}
	return false
}

// brainInjectionToJudge is an unjudged brain_injections row.
type brainInjectionToJudge struct {
	id        int64
	sessionID string
	ts        int64
	kind      string
	ids       []int64
	terms     []string
}

// JudgeBrainInjections judges up to limit injections whose turn ended at
// least brainUseSettle before now (or began brainUseMaxWait before it),
// oldest first, and returns how many it judged. A prompt's turn ends at the
// session's next prompt or Stop; a handoff's, and what a compaction gave
// back, at the first Stop, so it spans the next prompt and its answer.
func JudgeBrainInjections(ctx context.Context, q Querier, now int64, limit int) (int, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, session_id, ts, kind, node_ids, terms FROM brain_injections
		WHERE used IS NULL AND ts <= ? ORDER BY ts LIMIT ?`, now-brainUseSettle, limit)
	if err != nil {
		return 0, err
	}
	var todo []brainInjectionToJudge
	for rows.Next() {
		var in brainInjectionToJudge
		var ids, terms string
		if err := rows.Scan(&in.id, &in.sessionID, &in.ts, &in.kind, &ids, &terms); err != nil {
			rows.Close()
			return 0, err
		}
		_ = json.Unmarshal([]byte(ids), &in.ids)
		_ = json.Unmarshal([]byte(terms), &in.terms)
		todo = append(todo, in)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	judged := 0
	for _, in := range todo {
		done, err := judgeBrainInjection(ctx, q, in, now)
		if err != nil {
			return judged, err
		}
		if done {
			judged++
		}
	}
	return judged, nil
}

// judgeBrainInjection judges one injection when its turn is over, and
// reports whether it did.
func judgeBrainInjection(ctx context.Context, q Querier, in brainInjectionToJudge, now int64) (bool, error) {
	end, err := brainUseTurnEnd(ctx, q, in)
	if err != nil {
		return false, err
	}
	switch {
	case end == 0 && now-in.ts < brainUseMaxWait:
		return false, nil
	case end == 0:
		end = now
	case end > now-brainUseSettle:
		return false, nil
	}
	turn, err := brainUseTurnOf(ctx, q, in, end)
	if err != nil {
		return false, err
	}
	nodes := map[int64]BrainNode{}
	for _, id := range in.ids {
		n, err := GetBrainNode(ctx, q, id)
		if errors.Is(err, ErrBrainNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		nodes[id] = n
	}
	signal, used := JudgeBrainUse(in.ids, in.terms, nodes, turn)
	if used == nil {
		used = []int64{}
	}
	b, _ := json.Marshal(used)
	flag := 0
	if signal != "" {
		flag = 1
	}
	_, err = q.ExecContext(ctx, `UPDATE brain_injections SET used = ?, used_signal = ?, used_ids = ? WHERE id = ?`,
		flag, signal, string(b), in.id)
	return err == nil, err
}

// brainUseTurnEnd is when an injection's turn ended, unix ms; 0 while it
// has not. Read from the turn bounds (idx_events_turn_bounds).
func brainUseTurnEnd(ctx context.Context, q Querier, in brainInjectionToJudge) (int64, error) {
	// The index's own condition in full, which SQLite needs to use it; a
	// handoff's turn, and a compaction's, does not end at the next prompt.
	notFirst := ""
	if in.kind != BrainInjectionPrompt {
		notFirst = ` AND e.kind != 'turn.user'`
	}
	var end int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(MIN(e.ts), 0) FROM events e INDEXED BY idx_events_turn_bounds
		WHERE e.source = 'hook' AND e.kind IN ('turn.user', 'agent.stop', 'throttle')`+notFirst+` AND COALESCE(e.agent_id, '') = ''
		  AND e.sid = (SELECT sid FROM sessions WHERE session_id = ?) AND e.ts > ?`, in.sessionID, in.ts).Scan(&end)
	return end, err
}

// brainUseTurnOf reads what a turn held, from just before the injection to
// its end: the user's prompts and the agent's prose on the main thread, and
// every call to a Caprock tool, a subagent's included.
func brainUseTurnOf(ctx context.Context, q Querier, in brainInjectionToJudge, end int64) (BrainUseTurn, error) {
	var t BrainUseTurn
	rows, err := q.QueryContext(ctx, `SELECT e.kind, e.ts, COALESCE(e.tool, ''),
		       CASE WHEN e.kind = 'tool.pre' THEN COALESCE(json_extract(`+ZPayloadE+`, '$.tool_input'), '')
		            WHEN e.kind = 'turn.user' THEN COALESCE(json_extract(e.payload, '$.prompt'), json_extract(e.payload, '$.text'), '')
		            ELSE COALESCE(json_extract(e.payload, '$.text'), '') END
		FROM events e
		WHERE e.sid = (SELECT sid FROM sessions WHERE session_id = ?) AND e.ts >= ? AND e.ts <= ?
		  AND e.kind IN ('turn.user', 'turn.assistant', 'tool.pre') AND e.internal = 0
		  AND ((e.kind = 'tool.pre' AND e.tool LIKE '%caprock%') OR (e.kind != 'tool.pre' AND `+MainThreadWhere+`))
		ORDER BY e.ts, e.id LIMIT ?`, in.sessionID, in.ts-brainUseLookBack, end, brainUseRows)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	var user, answer strings.Builder
	for rows.Next() {
		var kind, tool, text string
		var ts int64
		if err := rows.Scan(&kind, &ts, &tool, &text); err != nil {
			return t, err
		}
		switch kind {
		case "turn.user":
			user.WriteString(text)
			user.WriteByte('\n')
		case "turn.assistant":
			if ts > in.ts {
				answer.WriteString(text)
				answer.WriteByte('\n')
			}
		default:
			if ts > in.ts {
				t.Calls = append(t.Calls, BrainUseCall{Tool: tool, Input: text})
			}
		}
	}
	t.User, t.Answer = user.String(), answer.String()
	return t, rows.Err()
}

// BrainUseKind is one kind of injection's reach since a moment: how many
// injections and memories went, how many were judged, and how many of each
// agents used.
type BrainUseKind struct {
	Injections   int `json:"injections"`
	Judged       int `json:"judged"`
	Used         int `json:"used"`
	Memories     int `json:"memories"`
	MemoriesUsed int `json:"memories_used"`
}

// BrainUseSince counts the injections since a moment, by kind.
func BrainUseSince(ctx context.Context, q Querier, since int64) (prompt, handoff, compact BrainUseKind, err error) {
	rows, err := q.QueryContext(ctx, `SELECT kind, COUNT(*), COUNT(used), COALESCE(SUM(used), 0),
		       COALESCE(SUM(json_array_length(node_ids)), 0), COALESCE(SUM(json_array_length(used_ids)), 0)
		FROM brain_injections WHERE ts >= ? GROUP BY kind`, since)
	if err != nil {
		return prompt, handoff, compact, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var k BrainUseKind
		if err := rows.Scan(&kind, &k.Injections, &k.Judged, &k.Used, &k.Memories, &k.MemoriesUsed); err != nil {
			return prompt, handoff, compact, err
		}
		switch kind {
		case BrainInjectionPrompt:
			prompt = k
		case BrainInjectionHandoff:
			handoff = k
		case BrainInjectionCompact:
			compact = k
		}
	}
	return prompt, handoff, compact, rows.Err()
}

// BrainMCPAgent is one agent kind's sessions that called a Caprock tool.
type BrainMCPAgent struct {
	Agent    string `json:"agent"`
	Sessions int    `json:"sessions"`
}

// BrainMCPSessionsSince counts, per agent kind, the sessions that called any
// of Caprock's MCP tools since a moment (a tool whose name holds
// "caprock"), most sessions first. No agent recorded counts as claude.
//
// The tool calls are picked on idx_events_tool_dist, which holds the kind,
// time, tool and internal flag, and only the few that match are read from
// the table for their session. On idx_events_kind_ts every tool call of the
// week was read from the table, payload pages and all, to test its name:
// 1.8 GB an hour of the owner's disk reads (2026-12-12).
func BrainMCPSessionsSince(ctx context.Context, q Querier, since int64) ([]BrainMCPAgent, error) {
	rows, err := q.QueryContext(ctx, `SELECT COALESCE(NULLIF(s.agent, ''), 'claude') AS a, COUNT(DISTINCT e.sid)
		FROM events e JOIN sessions s ON s.sid = e.sid
		WHERE e.id IN (SELECT t.id FROM events t INDEXED BY idx_events_tool_dist
		               WHERE t.kind = 'tool.pre' AND t.ts >= ? AND t.tool LIKE '%caprock%' AND t.internal = 0)
		GROUP BY a ORDER BY 2 DESC, a`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrainMCPAgent{}
	for rows.Next() {
		var a BrainMCPAgent
		if err := rows.Scan(&a.Agent, &a.Sessions); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
