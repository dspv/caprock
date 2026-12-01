package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Codex exec runs (ADR-121; 03-contracts.md § Codex exec runs DDL): a
// `codex exec` run a Claude Code session started, directly or through a
// script, linked to that session so it is drawn in the session's subagent
// tree instead of as a session of its own.

// How a run was linked (codex_exec_runs.linked_by).
const (
	// CodexLinkedByProcess: the run's process descends from the parent's
	// recorded pid.
	CodexLinkedByProcess = "process"
	// CodexLinkedByBash: no process to follow; the run started in the
	// parent's directory (or one under it) while the parent had a Bash
	// command running.
	CodexLinkedByBash = "bash"
)

// CodexBashWindow is how far back a Bash command is believed to still run
// when nothing said it ended: BackgroundWorkWindow's twelve hours.
const CodexBashWindow = BackgroundWorkWindow

// CodexRun is one row of codex_exec_runs, with what the run has cost.
type CodexRun struct {
	SessionID   string
	Parent      string
	ParentAgent string
	LinkedBy    string
	Cwd         string
	PromptHash  string
	// Unix ms. EndedAt is 0 while it runs.
	StartedAt int64
	LastAt    int64
	EndedAt   int64
	// Outcome is "", "done" or "failed" (codex.RunDone, codex.RunFailed).
	Outcome  string
	PID      int32
	PIDStart int64
	// Read by CodexRunsOf alone: its tokens (input, output, cache reads and
	// writes) and cost from session_stats, and its model from its session.
	Tokens  int64
	CostUSD float64
	Model   string
}

// LinkCodexRun stores a newly linked run. A run already linked keeps its
// parent: only what its file says since (UpdateCodexRun) changes.
func LinkCodexRun(ctx context.Context, q Querier, r CodexRun, now int64) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO codex_exec_runs(session_id, parent, parent_agent, linked_by, cwd, prompt_hash,
		                            started_at, last_at, ended_at, outcome, pid, pid_start, linked_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id) DO NOTHING`,
		r.SessionID, r.Parent, r.ParentAgent, r.LinkedBy, r.Cwd, r.PromptHash,
		r.StartedAt, r.LastAt, r.EndedAt, r.Outcome, r.PID, r.PIDStart, now)
	return err
}

// UpdateCodexRun records what a linked run's file says now: its newest
// record, how it ended, and its prompt once the file names one. It reports
// whether the run is linked at all.
func UpdateCodexRun(ctx context.Context, q Querier, id string, lastAt, endedAt int64, outcome, promptHash string) (bool, error) {
	res, err := q.ExecContext(ctx, `
		UPDATE codex_exec_runs
		   SET last_at = MAX(last_at, ?), ended_at = ?, outcome = ?,
		       prompt_hash = CASE WHEN ? <> '' THEN ? ELSE prompt_hash END
		 WHERE session_id = ?`, lastAt, endedAt, outcome, promptHash, promptHash, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// CodexRunsOf lists the runs linked to a parent session that started at or
// after since (unix ms), oldest first, with their tokens and cost.
func CodexRunsOf(ctx context.Context, q Querier, parent string, since int64) ([]CodexRun, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT r.session_id, r.parent, r.parent_agent, r.linked_by, r.cwd, r.prompt_hash,
		       r.started_at, r.last_at, r.ended_at, r.outcome, r.pid, r.pid_start,
		       COALESCE(st.tokens_in, 0) + COALESCE(st.tokens_out, 0) + COALESCE(st.cache_read, 0) + COALESCE(st.cache_write, 0),
		       COALESCE(st.cost_usd, 0), COALESCE(s.model, '')
		  FROM codex_exec_runs r
		  LEFT JOIN session_stats st ON st.session_id = r.session_id
		  LEFT JOIN sessions s ON s.session_id = r.session_id
		 WHERE r.parent = ? AND r.started_at >= ?
		 ORDER BY r.started_at, r.session_id`, parent, since)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []CodexRun
	for rows.Next() {
		var r CodexRun
		if err := rows.Scan(&r.SessionID, &r.Parent, &r.ParentAgent, &r.LinkedBy, &r.Cwd, &r.PromptHash,
			&r.StartedAt, &r.LastAt, &r.EndedAt, &r.Outcome, &r.PID, &r.PIDStart,
			&r.Tokens, &r.CostUSD, &r.Model); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CodexRunParent is the session a run is linked to; "" when it is not.
func CodexRunParent(ctx context.Context, q Querier, id string) (string, error) {
	var p string
	err := q.QueryRowContext(ctx, `SELECT parent FROM codex_exec_runs WHERE session_id = ?`, id).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return p, err
}

// ClaudeSessionAtPID is the Claude Code session whose recorded process is
// pid and that had started by at (unix ms), and is not ended: the newest,
// as a /clear leaves the replaced session on the same process until it is
// retired. "" when there is none.
func ClaudeSessionAtPID(ctx context.Context, q Querier, pid int32, at int64) (string, error) {
	if pid <= 1 {
		return "", nil
	}
	var id string
	err := q.QueryRowContext(ctx, `
		SELECT session_id FROM sessions
		 WHERE pid = ? AND agent = 'claude' AND status <> ? AND COALESCE(started_at, 0) <= ?
		 ORDER BY started_at DESC LIMIT 1`, pid, StatusEnded, at).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// ClaudeSessionDir is one Claude Code session a run could belong to, with
// its directory.
type ClaudeSessionDir struct {
	SessionID string
	Cwd       string
}

// ClaudeSessionsAround lists the Claude Code sessions that had started by at
// (unix ms) and had not gone quiet before it: not ended, or heard from at
// or after it. Newest first, at most 50.
func ClaudeSessionsAround(ctx context.Context, q Querier, at int64) ([]ClaudeSessionDir, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT session_id, COALESCE(cwd, '') FROM sessions
		 WHERE agent = 'claude' AND COALESCE(started_at, 0) <= ? AND COALESCE(cwd, '') <> ''
		   AND (status <> ? OR COALESCE(last_event_at, 0) >= ?)
		 ORDER BY started_at DESC LIMIT 50`, at, StatusEnded, at)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ClaudeSessionDir
	for rows.Next() {
		var s ClaudeSessionDir
		if err := rows.Scan(&s.SessionID, &s.Cwd); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// RunningBash is a Bash command a session had running at some moment.
type RunningBash struct {
	// AgentID is the subagent that ran it; "" for the main thread.
	AgentID string
	// At is when it started (unix ms).
	At int64
	// Background: it was started with run_in_background.
	Background bool
}

// codexBashSlack is how far after a run's start its Bash call may be
// recorded: a hook is written a moment after the command starts.
const codexBashSlack = 2 * time.Second

// RunningBashAt is the newest Bash command the session had running at `at`
// (unix ms), from its hooks: a foreground command whose PostToolUse had not
// come by then, or a background one (its PostToolUse names a
// backgroundTaskId) no task notification had ended by then. Commands older
// than CodexBashWindow are not believed. ok is false when there is none.
func RunningBashAt(ctx context.Context, q Querier, sessionID string, at int64) (RunningBash, bool, error) {
	since := at - CodexBashWindow.Milliseconds()
	until := at + codexBashSlack.Milliseconds()
	rows, err := q.QueryContext(ctx, `
		SELECT e.ts, e.kind, COALESCE(e.agent_id, ''),
		       COALESCE(json_extract(`+ZPayloadE+`, '$.tool_use_id'), ''),
		       COALESCE(json_extract(`+ZPayloadE+`, '$.tool_response.backgroundTaskId'), '')
		  FROM events e
		 WHERE e.sid = (SELECT sid FROM sessions WHERE session_id = ?) AND e.ts >= ? AND e.ts <= ?
		   AND e.source = 'hook' AND e.kind IN ('tool.pre', 'tool.post') AND e.tool = 'Bash'
		 ORDER BY e.ts, e.id`, sessionID, since, until)
	if err != nil {
		return RunningBash{}, false, err
	}
	type call struct {
		ts         int64
		agent      string
		ended      bool
		background string
	}
	calls := map[string]*call{}
	var order []string
	for rows.Next() {
		var ts int64
		var kind, agent, useID, bg string
		if err := rows.Scan(&ts, &kind, &agent, &useID, &bg); err != nil {
			_ = rows.Close()
			return RunningBash{}, false, err
		}
		if useID == "" {
			continue
		}
		c := calls[useID]
		switch kind {
		case "tool.pre":
			if c == nil {
				c = &call{ts: ts, agent: agent}
				calls[useID] = c
				order = append(order, useID)
			}
		case "tool.post":
			if c == nil {
				// The call began before the window: not believed.
				continue
			}
			if bg != "" {
				c.background = bg
			} else if ts < at {
				c.ended = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return RunningBash{}, false, err
	}
	if err := rows.Close(); err != nil {
		return RunningBash{}, false, err
	}
	var ended map[string]bool
	for i := len(order) - 1; i >= 0; i-- {
		c := calls[order[i]]
		if c.ended {
			continue
		}
		if c.background != "" {
			if ended == nil {
				if ended, err = endedTasks(ctx, q, sessionID, since, at); err != nil {
					return RunningBash{}, false, err
				}
			}
			if ended[c.background] {
				continue
			}
		}
		return RunningBash{AgentID: c.agent, At: c.ts, Background: c.background != ""}, true, nil
	}
	return RunningBash{}, false, nil
}

// endedTasks are the background tasks a task notification in the session,
// on any thread, said had ended between since and at (unix ms).
func endedTasks(ctx context.Context, q Querier, sessionID string, since, at int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT json_extract(e.payload, '$.prompt')
		  FROM events e
		 WHERE e.sid = (SELECT sid FROM sessions WHERE session_id = ?) AND e.ts >= ? AND e.ts < ?
		   AND e.kind = 'turn.user'
		   AND CASE WHEN json_valid(e.payload) THEN ltrim(json_extract(e.payload, '$.prompt')) END LIKE '<task-notification%'`,
		sessionID, since, at)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var p sql.NullString
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		st := noteStatus.FindStringSubmatch(p.String)
		if st == nil {
			continue
		}
		switch strings.ToLower(st[1]) {
		case "", "running", "pending":
			continue
		}
		for _, m := range noteTaskID.FindAllStringSubmatch(p.String, -1) {
			out[m[1]] = true
		}
	}
	return out, rows.Err()
}
