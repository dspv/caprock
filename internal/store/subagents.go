package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// maxSubagentsShown bounds the working subagents read in detail: each costs
// a few indexed lookups, and the cockpit draws at most two rows of twelve.
const maxSubagentsShown = 24

// SubagentActivity is one subagent working in a session now: who it is and
// what it is doing, read from the hooks fired inside it (they carry its
// agent_id) — Claude Code sends no event when a subagent starts.
type SubagentActivity struct {
	AgentID string
	// AgentType is the hook's agent_type ("general-purpose", "Explore"); empty
	// when no hook named one.
	AgentType string
	// Description is what the parent asked it to do, from the Agent call
	// that launched it, when its result names the agent (a background launch
	// does at once; a foreground one only when it finishes).
	Description string
	// ToolCalls is how many tool calls it has made in all.
	ToolCalls int
	// StartedAt and LastAt are its first and newest events in the window, unix ms.
	StartedAt, LastAt int64
	// Tool, Input and ToolAt are its newest call; empty when it made none.
	Tool   string
	Input  json.RawMessage
	ToolAt int64
	// Running is true while that call has no result.
	Running bool
	// StoppedAt is its SubagentStop (unix ms), for one that finished.
	StoppedAt int64
	// Asking is true when its newest event is a permission prompt: a
	// subagent waiting on a dialog records nothing else.
	Asking bool
	// Lost, for one listed as stopped that never sent its SubagentStop, is
	// why it is read as stopped (SubagentBounds.Lost): "restart", "ended" or
	// "quiet"; StoppedAt is then the restart, else its newest event.
	Lost string
}

// subagentGroups is a session's subagents heard from since `since`, one row
// each: first and newest event, newest SubagentStop, calls, and whether
// the newest event is a call with no result yet.
const subagentGroups = `
		SELECT agent_id, MIN(ts), MAX(ts),
		       MAX(CASE WHEN kind = 'agent.stop' THEN ts ELSE 0 END),
		       SUM(kind = 'tool.pre'),
		       MAX(CASE WHEN kind = 'tool.pre' THEN ts ELSE 0 END) >= MAX(ts)
		  FROM events
		 WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND ts >= ? AND agent_id IS NOT NULL AND agent_id <> ''
		 GROUP BY agent_id`

// subagentGroup is one row of subagentGroups.
type subagentGroup struct {
	id                   string
	first, last, stopped int64
	calls                int
	pending              bool
}

func readSubagentGroups(ctx context.Context, q Querier, sessionID string, since int64, order string) ([]subagentGroup, error) {
	rows, err := q.QueryContext(ctx, subagentGroups+order, sessionID, since)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []subagentGroup
	for rows.Next() {
		var g subagentGroup
		if err := rows.Scan(&g.id, &g.first, &g.last, &g.stopped, &g.calls, &g.pending); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// boundsIfOpen reads the session's SubagentBounds only when some group has
// no SubagentStop after its newest event: the common case asks nothing more.
func boundsIfOpen(ctx context.Context, q Querier, sessionID string, groups []subagentGroup, since, now int64) (SubagentBounds, error) {
	for _, g := range groups {
		if g.stopped < g.last {
			return SubagentBoundsOf(ctx, q, sessionID, since, now)
		}
	}
	return SubagentBounds{}, nil
}

// working is whether the group's agent works: no SubagentStop after its
// newest event and not read as stopped without one, or held open as
// background work.
func (g subagentGroup) working(b SubagentBounds, open map[string]bool) bool {
	return open[g.id] || (g.stopped < g.last && b.Lost(g.last, g.pending) == "")
}

// liveNow is the moment a caller's `since` was counted back from: every
// caller passes now - LiveSubagentWindow.
func liveNow(since int64) int64 { return since + LiveSubagentWindow.Milliseconds() }

// SubagentsNow returns the subagents working in a session — each agent id
// heard from since `since` (now - LiveSubagentWindow) whose newest event is
// not its SubagentStop and that SubagentBounds does not read as stopped, the
// rule LiveSubagents counts by — newest activity first, and how many stopped
// within the window after making at least one tool call, the lost ones
// among them. Claude Code also fires SubagentStop for small internal agents
// that run no tools; they are not counted. An agent in open (the background
// agents BackgroundWork holds open) works whatever its own events say: its
// SubagentStop fires when it stops to wait on background work of its own.
func SubagentsNow(ctx context.Context, q Querier, sessionID string, since int64, open map[string]bool) ([]SubagentActivity, int, error) {
	groups, err := readSubagentGroups(ctx, q, sessionID, since, ` ORDER BY MAX(ts) DESC`)
	if err != nil {
		return nil, 0, err
	}
	b, err := boundsIfOpen(ctx, q, sessionID, groups, since, liveNow(since))
	if err != nil {
		return nil, 0, err
	}
	var working []SubagentActivity
	finished := 0
	for _, g := range groups {
		switch {
		case g.working(b, open):
			working = append(working, SubagentActivity{AgentID: g.id, StartedAt: g.first, LastAt: g.last})
		case g.calls > 0:
			finished++
		}
	}
	if len(working) > maxSubagentsShown {
		working = working[:maxSubagentsShown]
	}
	if len(working) == 0 {
		return nil, finished, nil
	}
	for i := range working {
		if err := fillSubagent(ctx, q, sessionID, &working[i]); err != nil {
			return nil, 0, err
		}
	}
	if err := countSubagentCalls(ctx, q, sessionID, working); err != nil {
		return nil, 0, err
	}
	if err := describeSubagents(ctx, q, sessionID, working); err != nil {
		return nil, 0, err
	}
	return working, finished, nil
}

// Every query here names `+kind`, so SQLite walks the session's own rows
// (idx_events_session_ts) instead of every tool.pre in the database
// (idx_events_kind_*): on the owner's database that was 1.1 s against 13 ms
// for a 16,000-event session.
//
// The per-agent groupings spell `agent_id IS NOT NULL AND agent_id <> ''`
// rather than COALESCE(agent_id, '') <> '': only the spelled-out form lets
// SQLite see that the partial idx_events_agent_ts (migration 0054: session,
// ts, agent, kind) holds every row they need, and read it alone instead of
// the session's rows from the table.

// countSubagentCalls fills ToolCalls for all of them in one pass. A call
// heard on both planes is one row (they share its key); one only the
// transcript saw is a row of its own, so the count is of distinct calls.
func countSubagentCalls(ctx context.Context, q Querier, sessionID string, working []SubagentActivity) error {
	args := []any{sessionID}
	for _, a := range working {
		args = append(args, a.AgentID)
	}
	rows, err := q.QueryContext(ctx, `
		SELECT agent_id, COUNT(DISTINCT COALESCE(json_extract(`+ZPayload+`, '$.tool_use_id'), 'event:' || id))
		  FROM events WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND +kind = 'tool.pre'
		   AND agent_id IN (?`+strings.Repeat(`, ?`, len(working)-1)+`)
		 GROUP BY agent_id`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	n := map[string]int{}
	for rows.Next() {
		var id string
		var calls int
		if err := rows.Scan(&id, &calls); err != nil {
			return err
		}
		n[id] = calls
	}
	for i := range working {
		working[i].ToolCalls = n[working[i].AgentID]
	}
	return rows.Err()
}

// agentTaskID and agentTaskDesc are the agent id and the description an
// Agent/Task result names, read from a payload not yet in tool_fields —
// spelled exactly as idx_events_agent_task (migration 0054) indexes them.
const (
	agentTaskID   = `(CASE WHEN json_valid(payload) THEN json_extract(payload, '$.tool_response.agentId') END)`
	agentTaskDesc = `(CASE WHEN json_valid(payload) THEN json_extract(payload, '$.tool_response.description') END)`
)

// describeSubagents fills Description from the parent's Agent calls whose
// result names the agent. Only the listed agents are looked up, each by its
// id in idx_tool_fields_agent, so no result payload is read: they hold the
// subagent's whole answer, and reading all of a busy session's on every
// refresh was 0.6 s (§ Subagent reads DDL, § Tool fields DDL).
func describeSubagents(ctx context.Context, q Querier, sessionID string, working []SubagentActivity) error {
	if len(working) == 0 {
		return nil
	}
	args := []any{}
	for _, a := range working {
		args = append(args, a.AgentID)
	}
	args = append(args, sessionID)
	rows, err := q.QueryContext(ctx, `
		SELECT f.agent_id, COALESCE(f.agent_desc, '')
		  FROM tool_fields f INDEXED BY idx_tool_fields_agent
		  JOIN events e ON e.id = f.event_id
		 WHERE f.agent_id IN (?`+strings.Repeat(`, ?`, len(working)-1)+`)
		   AND e.sid = (SELECT sid FROM sessions WHERE session_id = ?) AND e.kind = 'tool.post' AND e.tool IN ('Agent', 'Task')`, args...)
	if err != nil {
		return err
	}
	desc := map[string]string{}
	if err := scanDescriptions(rows, desc); err != nil {
		return err
	}
	// Results stored before tool_fields and not yet filled are read from
	// their payloads, as all of them once were (§ Tool fields DDL). The
	// newest are filled first, so this is brief for a live session.
	var missing []any
	for _, a := range working {
		if desc[a.AgentID] == "" {
			missing = append(missing, a.AgentID)
		}
	}
	var pending int64
	if len(missing) > 0 {
		if err := q.QueryRowContext(ctx, `SELECT `+toolFieldsPending).Scan(&pending); err != nil {
			return err
		}
	}
	if pending > 0 {
		// idx_events_agent_task, there until the fill is done, holds these
		// expressions; SQLite matches an indexed expression by its text.
		rows, err := q.QueryContext(ctx, `
			SELECT `+agentTaskID+`, `+agentTaskDesc+` FROM events
			 WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND kind = 'tool.post' AND tool IN ('Agent', 'Task')
			   AND `+agentTaskID+` IN (?`+strings.Repeat(`, ?`, len(missing)-1)+`)`,
			append([]any{sessionID}, missing...)...)
		if err != nil {
			return err
		}
		if err := scanDescriptions(rows, desc); err != nil {
			return err
		}
	}
	unnamed := false
	for i := range working {
		working[i].Description = desc[working[i].AgentID]
		unnamed = unnamed || working[i].Description == ""
	}
	if !unnamed {
		return nil
	}
	var agent sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT agent FROM sessions WHERE session_id = ?`, sessionID).Scan(&agent); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if agent.String != "codex" {
		return nil
	}
	// A Codex subagent has no Agent call naming it: its own events carry its
	// task (codex.Session.SubagentTask). Its newest event is read, one row
	// each through idx_events_agent.
	for i := range working {
		if working[i].Description != "" {
			continue
		}
		var d sql.NullString
		err := q.QueryRowContext(ctx, `
			SELECT json_extract(`+ZPayload+`, '$.agent_description') FROM events
			 WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND agent_id = ?
			 ORDER BY ts DESC, id DESC LIMIT 1`, sessionID, working[i].AgentID).Scan(&d)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		working[i].Description = d.String
	}
	return nil
}

func scanDescriptions(rows *sql.Rows, desc map[string]string) error {
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, d sql.NullString
		if err := rows.Scan(&id, &d); err != nil {
			return err
		}
		if id.String != "" && d.String != "" {
			desc[id.String] = d.String
		}
	}
	return rows.Err()
}

func fillSubagent(ctx context.Context, q Querier, sessionID string, a *SubagentActivity) error {
	var kind string
	err := q.QueryRowContext(ctx, `
		SELECT kind FROM events WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND agent_id = ?
		 ORDER BY ts DESC, id DESC LIMIT 1`, sessionID, a.AgentID).Scan(&kind)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	a.Asking = kind == "permission.prompt"

	var payload []byte
	var use sql.NullString
	err = q.QueryRowContext(ctx, `
		SELECT COALESCE(tool, ''), ts, `+ZPayload+`, json_extract(`+ZPayload+`, '$.tool_use_id')
		  FROM events WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND agent_id = ? AND +kind = 'tool.pre'
		 ORDER BY ts DESC, id DESC LIMIT 1`, sessionID, a.AgentID).Scan(&a.Tool, &a.ToolAt, &payload, &use)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	default:
		var p struct {
			AgentType string          `json:"agent_type"`
			ToolInput json.RawMessage `json:"tool_input"`
		}
		_ = json.Unmarshal(payload, &p)
		a.AgentType, a.Input = p.AgentType, p.ToolInput
		a.Running = true
		if use.String != "" {
			var one int
			err := q.QueryRowContext(ctx, `
				SELECT 1 FROM events WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND agent_id = ? AND +kind = 'tool.post' AND ts >= ?
				   AND json_extract(`+ZPayload+`, '$.tool_use_id') = ? LIMIT 1`, sessionID, a.AgentID, a.ToolAt, use.String).Scan(&one)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			a.Running = err != nil
		}
	}
	if a.AgentType == "" {
		// A subagent that made no call yet: its type is on whatever it sent.
		_ = q.QueryRowContext(ctx, `
			SELECT COALESCE(json_extract(`+ZPayload+`, '$.agent_type'), '') FROM events
			 WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND agent_id = ? AND ts >= ? AND json_extract(`+ZPayload+`, '$.agent_type') <> ''
			 ORDER BY ts DESC LIMIT 1`, sessionID, a.AgentID, a.StartedAt).Scan(&a.AgentType)
	}
	return nil
}

// SubagentsDone returns up to limit subagents of a session that stopped
// since `since` (now - LiveSubagentWindow) after making at least one tool
// call, newest stop first: the ones SubagentsNow counts as finished.
// StoppedAt is their SubagentStop; for one SubagentBounds reads as stopped
// without one, Lost says why and StoppedAt is the restart, else its newest
// event. One in open (SubagentsNow) is working, not done.
func SubagentsDone(ctx context.Context, q Querier, sessionID string, since int64, limit int, open map[string]bool) ([]SubagentActivity, error) {
	groups, err := readSubagentGroups(ctx, q, sessionID, since, ``)
	if err != nil {
		return nil, err
	}
	b, err := boundsIfOpen(ctx, q, sessionID, groups, since, liveNow(since))
	if err != nil {
		return nil, err
	}
	var done []SubagentActivity
	for _, g := range groups {
		if g.calls == 0 || open[g.id] {
			continue
		}
		a := SubagentActivity{AgentID: g.id, StartedAt: g.first, LastAt: g.last, StoppedAt: g.stopped}
		if g.stopped < g.last {
			if a.Lost = b.Lost(g.last, g.pending); a.Lost == "" {
				continue
			}
			a.StoppedAt = b.StoppedAt(a.Lost, g.last)
		}
		done = append(done, a)
	}
	sort.SliceStable(done, func(i, j int) bool { return done[i].StoppedAt > done[j].StoppedAt })
	if len(done) > limit {
		done = done[:max(limit, 0)]
	}
	if len(done) == 0 {
		return nil, nil
	}
	if err := typeSubagents(ctx, q, sessionID, since, done); err != nil {
		return nil, err
	}
	if err := countSubagentCalls(ctx, q, sessionID, done); err != nil {
		return nil, err
	}
	if err := describeSubagents(ctx, q, sessionID, done); err != nil {
		return nil, err
	}
	return done, nil
}

// typeSubagents fills AgentType for each of them: the newest type any of its
// events in the window named (a SubagentStop often names none). One lookup
// per agent, newest first through idx_events_agent, that stops at the first
// event naming a type — nearly always the newest. Reading the type off every
// event of every listed agent in the window, as one pass did, opened all
// their payloads: 0.28 s for thirty finished agents of a busy session
// (2026-10-14), on every refresh of an opened "+N finished".
func typeSubagents(ctx context.Context, q Querier, sessionID string, since int64, list []SubagentActivity) error {
	for i := range list {
		var t string
		err := q.QueryRowContext(ctx, `
			SELECT json_extract(`+ZPayload+`, '$.agent_type') FROM events
			 WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND agent_id = ? AND ts >= ?
			   AND json_extract(`+ZPayload+`, '$.agent_type') <> ''
			 ORDER BY ts DESC, id DESC LIMIT 1`, sessionID, list[i].AgentID, since).Scan(&t)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		list[i].AgentType = t
	}
	return nil
}

// SubagentSpend is what a subagent's own model calls cost, from its
// transcript's turns (each carries its model and usage, and is priced like
// any other turn).
type SubagentSpend struct {
	// Model is its newest turn's model; empty when it has none yet.
	Model string
	// CostUSD sums its turns' costs. Known is false when it has no turn, or
	// a turn the pricing table could not price: a partial sum would
	// understate it, and no figure is better than a wrong one (rule 6).
	CostUSD float64
	Known   bool
}

// SubagentsSpend returns each subagent's spend in a session, keyed by agent
// id, and the total over all of them, Known only when every one is.
// Internal model calls are left out, as every total leaves them out.
func SubagentsSpend(ctx context.Context, q Querier, sessionID string) (map[string]SubagentSpend, SubagentSpend, error) {
	// One MAX() in the select: SQLite takes the bare `model` from its row,
	// the agent's newest turn. Pinned to its covering index (migration 0054):
	// the session's own index walked the parent's rows too and read each
	// from the table, 75 ms warm on a 96,000-event session.
	rows, err := q.QueryContext(ctx, `
		SELECT agent_id, MAX(ts), COALESCE(model, ''), COUNT(*),
		       SUM(cost_usd IS NULL AND tokens_in IS NOT NULL), COALESCE(SUM(cost_usd), 0)
		  FROM events INDEXED BY idx_events_subagent_turn
		 WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND kind = 'turn.assistant' AND agent_id IS NOT NULL AND agent_id <> '' AND internal = 0
		 GROUP BY agent_id`, sessionID)
	if err != nil {
		return nil, SubagentSpend{}, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]SubagentSpend{}
	total := SubagentSpend{Known: true}
	for rows.Next() {
		var id, model string
		var last int64
		var turns, unpriced int
		var usd float64
		if err := rows.Scan(&id, &last, &model, &turns, &unpriced, &usd); err != nil {
			return nil, SubagentSpend{}, err
		}
		sp := SubagentSpend{Model: model, CostUSD: usd, Known: turns > 0 && unpriced == 0}
		out[id] = sp
		total.CostUSD += usd
		total.Known = total.Known && sp.Known
	}
	if len(out) == 0 {
		total.Known = false
	}
	return out, total, rows.Err()
}

// SubagentSpan is when one subagent of a session was working, unix ms: from
// its first event read to its SubagentStop, or to now while it still counts
// as working, or to its newest event when it went quiet past the live window
// without a stop.
type SubagentSpan struct {
	AgentID  string
	From, To int64
}

// SubagentSpans returns the spans of a session's subagents heard from since
// `since`, under the rules SubagentsNow counts by: one whose newest event is
// not its SubagentStop and that was heard from since liveSince is working
// (its span runs to now); one that stopped counts only when it made a tool
// call, which leaves out the small internal agents Claude Code fires a
// SubagentStop for. The same grouping as SubagentsNow, so it reads the same
// covering index. Claude Code sends no event when a subagent starts: its
// first event read is its start.
func SubagentSpans(ctx context.Context, q Querier, sessionID string, since, liveSince, now int64) ([]SubagentSpan, error) {
	groups, err := readSubagentGroups(ctx, q, sessionID, since, ``)
	if err != nil {
		return nil, err
	}
	b, err := boundsIfOpen(ctx, q, sessionID, groups, liveSince, now)
	if err != nil {
		return nil, err
	}
	var spans []SubagentSpan
	for _, g := range groups {
		sp := SubagentSpan{AgentID: g.id, From: g.first}
		switch {
		case g.stopped >= g.last && g.calls == 0:
			continue
		case g.stopped >= g.last:
			sp.To = g.stopped
		case g.last >= liveSince && b.Lost(g.last, g.pending) == "":
			sp.To = max(now, g.last)
		default:
			// Gone quiet past the window, or read as stopped without its
			// SubagentStop: its span ends at its newest event.
			sp.To = g.last
		}
		spans = append(spans, sp)
	}
	return spans, nil
}

// SubagentCounts is how many of the spans were working in each of n steps of
// `step` ms from start: a span counts in every step it overlaps, so a
// subagent that ran for ten seconds still shows in its minute.
func SubagentCounts(spans []SubagentSpan, start, step int64, n int) []int {
	counts := make([]int, n)
	end := start + step*int64(n)
	for _, sp := range spans {
		if sp.To < start || sp.From >= end {
			continue
		}
		first := max(0, (sp.From-start)/step)
		last := min(int64(n-1), (sp.To-start)/step)
		for i := first; i <= last; i++ {
			counts[i]++
		}
	}
	return counts
}
