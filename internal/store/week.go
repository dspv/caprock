package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/loop"
)

// The Week: what this machine's agents did over seven days, for a card someone
// can share. Every figure is read from events already stored; nothing here
// calls GitHub or anything else off the machine (rule 4). The pull requests
// counted here are the merges the agents ran; the API puts GitHub's own record
// beside them where the daemon already holds it (github_prs, read by the
// Pipeline), per repository (api.buildWeek).
//
// Hand-run work only (owner, 2026-10-25): a session whose cwd is a filesystem
// root or the home directory itself (RootOrHome) is a scheduled script --
// launchd and cron open `claude -p` in "/" -- and on the owner's machine 480
// of a week's 1,036 sessions were such runs. They are left out of every
// figure here and counted in ScheduledSessions instead.
//
// Privacy is part of the shape, not of the screen: nothing returned names a
// repository, a path, a prompt or a session title, so no caller can leak one by
// rendering a field it should not have.

// WeekOptions say which seven days, and how the product detects a loop.
type WeekOptions struct {
	// From and To bound the window, [From, To). The caller computes them from
	// local midnights, the same days the Cost screen uses.
	From, To time.Time
	// Loc decides which day an event falls on.
	Loc *time.Location
	// LoopK and LoopWindow are the loop detector's own settings (K calls of
	// one signature within the window), so the card's loop is the alert's loop.
	LoopK      int
	LoopWindow time.Duration
	// Home is the user's home directory: notes an agent writes under
	// ~/.claude are memory, not code, and are not counted as files edited.
	Home string
	// TempDirs are scratch locations whose files are not counted either.
	TempDirs []string
	// Windows compares the home directory without case (RootOrHome).
	Windows bool
	// PRsOnly measures what the year card shows and leaves the rest of the
	// Week zero: of the tools, the pull requests alone (weekgh.go), and no
	// loop, models, biggest session, commits, files, lines or tool time.
	// Those read every tool payload in the window, 9 s of a cold count on a
	// Windows PC (2026-12-27).
	PRsOnly bool
	// Progress, when set, is told how far the count has got.
	Progress *WeekProgress
}

// Week is the measured week. Estimates are named as such in their comments and
// in the API's `estimates` list; everything else is a count or a sum.
type Week struct {
	FromMs int64 `json:"from_ms"`
	ToMs   int64 `json:"to_ms"`
	// Days are the seven days in order, each with what it opened and cost.
	Days []WeekDay `json:"days"`
	// Sessions is every hand-run session with a non-internal event in the
	// window; ScheduledSessions those left out because they ran at a root or
	// in the home directory itself (RootOrHome).
	Sessions          int64 `json:"sessions"`
	ScheduledSessions int64 `json:"scheduled_sessions"`
	ActiveDays        int   `json:"active_days"`
	Turns             int64 `json:"turns"`
	// CostUSD is the stored list-price cost of the window's turns: priced once
	// per message id and never twice across forks (TurnPaidElsewhere).
	CostUSD float64 `json:"cost_usd"`
	// UnpricedTurns carry tokens and no price, so CostUSD leaves them out.
	UnpricedTurns int64 `json:"unpriced_turns,omitempty"`
	// Tokens is every token of the window's events: input, output, cache
	// reads and writes.
	Tokens int64 `json:"tokens"`
	// Models is each model's cost and re-read volume, for the context tax.
	Models []WeekModel `json:"models"`

	PRsOpened int `json:"prs_opened"`
	// PRsMerged is distinct pull requests a successful `gh pr merge` named,
	// by URL, by number, or -- for the current-branch form -- by the one URL
	// the command printed. MergesUnresolved ran but named nothing readable and
	// are not in PRsMerged.
	PRsMerged        int   `json:"prs_merged"`
	MergesUnresolved int   `json:"merges_unresolved"`
	Commits          int   `json:"commits"`
	FilesEdited      int   `json:"files_edited"`
	LinesAdded       int64 `json:"lines_added"`   // estimate: a Write counts its whole file
	LinesRemoved     int64 `json:"lines_removed"` // estimate: as above
	// CIWaitMs is tool time spent in commands that wait on CI; ToolMs is all
	// measured tool time. Only Claude Code's hook plane carries a duration, and
	// parallel calls overlap, so neither is wall-clock time.
	CIWaitMs int64 `json:"ci_wait_ms"`
	ToolMs   int64 `json:"tool_ms"`

	Agents  []WeekAgent  `json:"agents"`
	Loop    *WeekLoop    `json:"loop,omitempty"`
	Biggest *WeekSession `json:"biggest,omitempty"`

	// Repos and AgentPRs are for the API to put GitHub's record beside the
	// agents' own; neither is sent, since both name repositories.
	Repos    []WeekRepo    `json:"-"`
	AgentPRs []WeekAgentPR `json:"-"`
	// SkipSQL is the hand-run filter, a clause on sid, for the
	// API's own reads of the same window (SubagentTokensByModelSkip).
	SkipSQL string `json:"-"`
}

// WeekRepo is one repository root the window's hand-run sessions worked in
// (sessions.repo_root, else the cwd), and what its turns cost in the window.
type WeekRepo struct {
	Root    string
	CostUSD float64
}

// WeekAgentPR is one pull request the agents opened or merged in the window,
// as the transcripts say: Repo is "owner/name", or "dir:<root>" for a merge
// by number in a directory no `gh pr create` printed a URL from.
type WeekAgentPR struct {
	Repo   string
	Number int
	Opened bool
	Merged bool
	// Day is the index into Days the opening fell on, -1 when not opened.
	Day int
}

// WeekDay is one local day of the window.
type WeekDay struct {
	Day       string  `json:"day"`
	PRsOpened int     `json:"prs_opened"`
	CostUSD   float64 `json:"cost_usd"`
	Active    bool    `json:"active"`
}

// WeekModel is one model's share of the week, the input to the context tax.
type WeekModel struct {
	Model     string  `json:"model"`
	CacheRead int64   `json:"cache_read"`
	CostUSD   float64 `json:"cost_usd"`
}

// WeekAgent is one agent's main threads, or its subagents.
type WeekAgent struct {
	Agent    string `json:"agent"`
	Subagent bool   `json:"subagent"`
	// Turns leaves out usage records (requests.go); Requests is the
	// requests the agent counted, where it counts them (Cursor), else 0.
	Turns    int64   `json:"turns"`
	Requests int64   `json:"requests,omitempty"`
	CostUSD  float64 `json:"cost_usd"`
	Sessions int64   `json:"sessions"`
	// Threads is how many distinct subagents ran; 0 for main threads.
	Threads int64 `json:"threads,omitempty"`
}

// WeekLoop is the longest episode the loop detector would have alerted on.
type WeekLoop struct {
	SessionID string `json:"-"` // for pricing; never shown
	Agent     string `json:"agent"`
	Tool      string `json:"tool"`
	// Kind is what the repeated call did, in words a card can use without
	// quoting the command: poll, command, edit, fetch, subagent, other.
	Kind    string `json:"kind"`
	Calls   int    `json:"calls"`
	FirstMs int64  `json:"first_ms"`
	LastMs  int64  `json:"last_ms"`
	// TaxUSD is what the loop paid to re-read the conversation, priced the way
	// the live alert prices it (contexttax.PriceSeries) -- an estimate, and
	// absent when none of its calls could be priced (Codex calls carry no
	// message id). TaxPricedCalls says how many calls it covers.
	TaxUSD         float64 `json:"tax_usd,omitempty"`
	TaxPricedCalls int     `json:"tax_priced_calls,omitempty"`
}

// WeekSession is the week's most expensive session, without its name.
type WeekSession struct {
	SessionID  string  `json:"-"`
	Agent      string  `json:"agent"`
	CostUSD    float64 `json:"cost_usd"`
	Turns      int64   `json:"turns"`
	ActiveDays int     `json:"active_days"`
}

// WeekStats measures one window. See Week for what each figure means.
func WeekStats(ctx context.Context, q Querier, o WeekOptions) (Week, error) {
	if o.Loc == nil {
		o.Loc = time.Local
	}
	from, to := o.From.UnixMilli(), o.To.UnixMilli()
	w := Week{FromMs: from, ToMs: to, Models: []WeekModel{}, Agents: []WeekAgent{}}
	days := map[string]int{}
	for d := o.From.In(o.Loc); d.Before(o.To); d = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, o.Loc) {
		days[d.Format("2006-01-02")] = len(w.Days)
		w.Days = append(w.Days, WeekDay{Day: d.Format("2006-01-02")})
	}
	dayOf := func(ms int64) (int, bool) {
		i, ok := days[time.UnixMilli(ms).In(o.Loc).Format("2006-01-02")]
		return i, ok
	}

	skip, skipE, err := scheduledSkip(ctx, q, o)
	if err != nil {
		return w, err
	}
	w.SkipSQL = skip

	// The two payload readers are most of the time on a long window — all of
	// history took 7 s and 9 s on a copy of the owner's 1 GB database
	// (2026-10-04), almost all of it waiting on the disk — and they touch
	// separate fields, so they run beside the rest rather than after it. Each
	// writes into a Week of its own, merged below, so no two goroutines touch
	// one struct. The pool has several connections; with one they would
	// simply take turns.
	var (
		wg               sync.WaitGroup
		toolErr, loopErr error
		tw               = Week{Days: make([]WeekDay, len(w.Days))}
		lw               Week
	)
	if o.PRsOnly {
		o.Progress.expect(1)
		wg.Add(1)
		go func() { defer wg.Done(); toolErr = weekGhPRs(ctx, q, from, to, &tw, dayOf, skipE, o.Progress) }()
	} else {
		o.Progress.expect(2)
		wg.Add(2)
		go func() { defer wg.Done(); toolErr = weekTools(ctx, q, from, to, &tw, o, dayOf, skipE) }()
		go func() { defer wg.Done(); loopErr = weekLoop(ctx, q, from, to, &lw, o, skipE) }()
	}
	err = weekActivity(ctx, q, from, to, &w, dayOf, skip)
	if err == nil {
		err = weekAgents(ctx, q, from, to, &w, skip, skipE)
	}
	if err == nil {
		// weekActivity counted every assistant row; a usage record is not a
		// turn (requests.go).
		var u map[usageKey]usageCount
		u, err = usageRows(ctx, q, from, to, skipE, "")
		for _, c := range u {
			w.Turns = max(0, w.Turns-c.Records)
		}
	}
	if err == nil && !o.PRsOnly {
		err = weekModels(ctx, q, from, to, &w, skip)
	}
	if err == nil && !o.PRsOnly {
		err = weekBiggest(ctx, q, from, to, &w, o.Loc, skipE)
	}
	if err == nil {
		err = weekRepos(ctx, q, from, to, &w, skipE)
	}
	wg.Wait()
	for _, e := range []error{err, toolErr, loopErr} {
		if e != nil {
			return w, e
		}
	}
	w.PRsOpened, w.PRsMerged, w.MergesUnresolved, w.Commits = tw.PRsOpened, tw.PRsMerged, tw.MergesUnresolved, tw.Commits
	w.FilesEdited, w.LinesAdded, w.LinesRemoved = tw.FilesEdited, tw.LinesAdded, tw.LinesRemoved
	w.ToolMs, w.CIWaitMs = tw.ToolMs, tw.CIWaitMs
	w.AgentPRs = tw.AgentPRs
	for i := range w.Days {
		w.Days[i].PRsOpened = tw.Days[i].PRsOpened
	}
	w.Loop = lw.Loop
	return w, nil
}

// scheduledSkip is the SQL that leaves out the sessions started at a root or
// in the home directory itself (RootOrHome), against o.Home: the clause on a
// bare sid and on e.sid. Empty when there are none. The cwds
// are read once from sessions (a few hundred distinct values) and written
// into the clause as literals, so every query keeps its own arguments.
func scheduledSkip(ctx context.Context, q Querier, o WeekOptions) (string, string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT cwd FROM sessions WHERE cwd IS NOT NULL AND cwd <> ''`)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	var lits []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return "", "", err
		}
		if rootOrHome(c, o.Home, o.Windows) {
			lits = append(lits, "'"+strings.ReplaceAll(c, "'", "''")+"'")
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	if len(lits) == 0 {
		return "", "", nil
	}
	in := ` NOT IN (SELECT sid FROM sessions WHERE cwd IN (` + strings.Join(lits, ",") + `))`
	return ` AND sid` + in, ` AND e.sid` + in, nil
}

// weekRepos is the repository roots the window's hand-run turns ran in, with
// what each cost: one grouped read through the turn index, then the
// sessions' roots.
func weekRepos(ctx context.Context, q Querier, from, to int64, w *Week, skipE string) error {
	rows, err := q.QueryContext(ctx, `
		SELECT COALESCE(NULLIF(s.repo_root,''), s.cwd, ''), COALESCE(SUM(e.cost_usd),0)
		FROM events e INDEXED BY idx_events_turn_agent JOIN sessions s ON s.sid = e.sid
		WHERE e.kind = 'turn.assistant' AND e.ts >= ? AND e.ts < ?`+nonInternalEventE+skipE+`
		GROUP BY 1 ORDER BY 2 DESC`, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r WeekRepo
		if err := rows.Scan(&r.Root, &r.CostUSD); err != nil {
			return err
		}
		if r.Root != "" {
			w.Repos = append(w.Repos, r)
		}
	}
	return rows.Err()
}

// weekActivity fills the per-day cost, the active days, the session count and
// the total. It reads the same covering index Summarize reads.
func weekActivity(ctx context.Context, q Querier, from, to int64, w *Week, dayOf func(int64) (int, bool), skip string) error {
	rows, err := q.QueryContext(ctx, `
		SELECT ts, kind, cost_usd,
		       COALESCE(tokens_in,0)+COALESCE(tokens_out,0)+COALESCE(cache_read,0)+COALESCE(cache_write,0)
		FROM events INDEXED BY idx_events_ts_cover
		WHERE ts >= ? AND ts < ?`+nonInternalEvent+skip, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ts, tokens int64
		var kind string
		var cost sql.NullFloat64
		if err := rows.Scan(&ts, &kind, &cost, &tokens); err != nil {
			return err
		}
		i, ok := dayOf(ts)
		if !ok {
			continue
		}
		w.Days[i].Active = true
		w.Tokens += tokens
		if cost.Valid {
			w.Days[i].CostUSD += cost.Float64
			w.CostUSD += cost.Float64
		}
		if kind == "turn.assistant" {
			w.Turns++
			if !cost.Valid && tokens > 0 {
				w.UnpricedTurns++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range w.Days {
		if d.Active {
			w.ActiveDays++
		}
	}
	var all int64
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT sid) FROM events INDEXED BY idx_events_ts_cover WHERE ts >= ? AND ts < ?`+nonInternalEvent,
		from, to).Scan(&all); err != nil {
		return err
	}
	w.Sessions = all
	if skip != "" {
		if err := q.QueryRowContext(ctx,
			`SELECT COUNT(DISTINCT sid) FROM events INDEXED BY idx_events_ts_cover WHERE ts >= ? AND ts < ?`+nonInternalEvent+skip,
			from, to).Scan(&w.Sessions); err != nil {
			return err
		}
	}
	w.ScheduledSessions = all - w.Sessions
	return nil
}

// weekAgents splits the week's turns by agent, and Claude Code's by main
// thread and subagent.
func weekAgents(ctx context.Context, q Querier, from, to int64, w *Week, skip, skipE string) error {
	a, err := agentSplit(ctx, q, from, to, skip, skipE)
	if err != nil {
		return err
	}
	w.Agents = a
	return nil
}

func weekModels(ctx context.Context, q Querier, from, to int64, w *Week, skip string) error {
	rows, err := q.QueryContext(ctx, `
		SELECT COALESCE(model,''), COALESCE(SUM(cache_read),0), COALESCE(SUM(cost_usd),0)
		FROM events WHERE kind = 'turn.assistant' AND ts >= ? AND ts < ?`+nonInternalEvent+skip+`
		GROUP BY 1 ORDER BY 3 DESC`, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m WeekModel
		if err := rows.Scan(&m.Model, &m.CacheRead, &m.CostUSD); err != nil {
			return err
		}
		w.Models = append(w.Models, m)
	}
	return rows.Err()
}

func weekBiggest(ctx context.Context, q Querier, from, to int64, w *Week, loc *time.Location, skipE string) error {
	var b WeekSession
	err := q.QueryRowContext(ctx, `
		SELECT s.session_id, COALESCE(s.agent,'claude'), COALESCE(SUM(e.cost_usd),0), COUNT(*)
		FROM events e LEFT JOIN sessions s ON s.sid = e.sid
		WHERE e.kind = 'turn.assistant' AND e.ts >= ? AND e.ts < ?`+nonInternalEventE+skipE+`
		GROUP BY e.sid ORDER BY 3 DESC, 4 DESC LIMIT 1`, from, to).Scan(&b.SessionID, &b.Agent, &b.CostUSD, &b.Turns)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if b.CostUSD <= 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT ts FROM events WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND kind = 'turn.assistant' AND ts >= ? AND ts < ?`+nonInternalEvent, b.SessionID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return err
		}
		seen[time.UnixMilli(ts).In(loc).Format("2006-01-02")] = true
	}
	b.ActiveDays = len(seen)
	w.Biggest = &b
	return rows.Err()
}

// toolPost is the part of a tool.post payload the week reads. Claude Code's
// hook plane sends tool_input beside a structured tool_response; the
// transcript plane sends the response as text and an is_error flag, and its
// input is on the matching tool.pre.
type toolPost struct {
	HookEvent    string          `json:"hook_event_name"`
	IsError      bool            `json:"is_error"`
	ToolUseID    string          `json:"tool_use_id"`
	Cwd          string          `json:"cwd"`
	DurationMs   int64           `json:"duration_ms"`
	ToolInput    json.RawMessage `json:"tool_input"`
	ToolResponse json.RawMessage `json:"tool_response"`
}

type toolInput struct {
	Command   string `json:"command"`
	FilePath  string `json:"file_path"`
	OldString string `json:"old_string"`
	NewString string `json:"new_string"`
	Content   string `json:"content"`
	Edits     []struct {
		OldString string `json:"old_string"`
		NewString string `json:"new_string"`
	} `json:"edits"`
}

// succeeded reports whether a call finished without failing. A hook-plane
// PostToolUse is sent only for a call that did not fail (failures arrive as
// PostToolUseFailure); an interrupted call is not a success either.
func (p toolPost) succeeded() bool {
	if p.IsError {
		return false
	}
	if p.HookEvent != "" && p.HookEvent != "PostToolUse" {
		return false
	}
	var r struct {
		Interrupted bool `json:"interrupted"`
	}
	if len(p.ToolResponse) > 0 && p.ToolResponse[0] == '{' && json.Unmarshal(p.ToolResponse, &r) == nil && r.Interrupted {
		return false
	}
	return true
}

// output is what the call printed: stdout and stderr, or the transcript's text.
func (p toolPost) output() string {
	if len(p.ToolResponse) == 0 {
		return ""
	}
	switch p.ToolResponse[0] {
	case '"':
		var s string
		_ = json.Unmarshal(p.ToolResponse, &s)
		return s
	case '{':
		var r struct {
			Stdout string `json:"stdout"`
			Stderr string `json:"stderr"`
		}
		_ = json.Unmarshal(p.ToolResponse, &r)
		return r.Stdout + "\n" + r.Stderr
	}
	return ""
}

type bashCall struct {
	ts    int64
	stmts []shellStatement
	out   string
}

// weekTools reads the successful Bash, Edit, Write and MultiEdit calls: pull
// requests, commits, files and lines, and the time spent waiting on CI.
func weekTools(ctx context.Context, q Querier, from, to int64, w *Week, o WeekOptions, dayOf func(int64) (int, bool), skipE string) error {
	// Read in slices side by side, then joined in time order: pull requests
	// are matched to their merges in the order the calls ran.
	if err := o.Progress.plan(ctx, q, "tool.post", `IN ('Bash','Edit','Write','MultiEdit')`, from, to); err != nil {
		return err
	}
	spans, err := weekSpans(ctx, q, "tool.post", from, to, toolScanWorkers)
	if err != nil {
		return err
	}
	parts := make([][]toolRow, len(spans))
	errs := make([]error, len(spans))
	var wg sync.WaitGroup
	for i, sp := range spans {
		wg.Add(1)
		go func() {
			defer wg.Done()
			parts[i], errs[i] = scanToolPosts(ctx, q, sp[0], sp[1], skipE, o.Progress)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	var posts []toolRow
	for _, part := range parts {
		posts = append(posts, part...)
	}

	var bash []bashCall
	files := map[string]bool{}
	for _, r := range posts {
		in := r.p.ToolInput
		if len(in) == 0 || string(in) == "null" {
			// The transcript plane keeps the input on the call's tool.pre.
			in, err = preInput(ctx, q, r.session, r.key)
			if err != nil {
				return err
			}
		}
		var ti toolInput
		if json.Unmarshal(in, &ti) != nil {
			continue
		}
		switch r.tool {
		case "Bash":
			if ti.Command == "" {
				continue
			}
			c := bashCall{ts: r.ts, stmts: splitShell(ti.Command, r.p.Cwd), out: r.p.output()}
			bash = append(bash, c)
			if r.p.DurationMs > 0 {
				w.ToolMs += r.p.DurationMs
				if waitsOnCI(c.stmts) {
					w.CIWaitMs += r.p.DurationMs
				}
			}
		default:
			if r.p.DurationMs > 0 {
				w.ToolMs += r.p.DurationMs
			}
			if ti.FilePath == "" || !countableFile(ti.FilePath, o) {
				continue
			}
			files[filepath.Clean(ti.FilePath)] = true
			switch r.tool {
			case "Edit":
				w.LinesAdded += lineCount(ti.NewString)
				w.LinesRemoved += lineCount(ti.OldString)
			case "Write":
				w.LinesAdded += lineCount(ti.Content)
			case "MultiEdit":
				for _, e := range ti.Edits {
					w.LinesAdded += lineCount(e.NewString)
					w.LinesRemoved += lineCount(e.OldString)
				}
			}
		}
	}
	w.FilesEdited = len(files)
	countPRs(bash, w, dayOf)
	return nil
}

// toolScanWorkers is how many slices of the window weekTools reads at once.
const toolScanWorkers = 2

// toolRow is one successful tool call weekTools counts.
type toolRow struct {
	session, key, tool string
	ts                 int64
	p                  toolPost
}

// scanToolPosts reads the successful Bash, Edit, Write and MultiEdit calls in
// [from, to), in time order.
//
// SQLite picks out the fields weekTools reads instead of handing back each
// payload whole. A tool.post payload carries the tool's response, and an
// Edit's response holds the whole file it edited: on the owner's database the
// four tools' payloads came to about a gigabyte, all of it decoded and held
// at once to count lines and find pull requests. Only a Bash call's response
// is kept, for its output.
func scanToolPosts(ctx context.Context, q Querier, from, to int64, skipE string, p *WeekProgress) ([]toolRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT (SELECT session_id FROM sessions WHERE sessions.sid = e.sid), COALESCE(e.key,''), COALESCE(e.tool,''), e.ts,
		       COALESCE(`+ZPayloadE+`->> '$.hook_event_name', ''),
		       COALESCE(CAST(`+ZPayloadE+`->> '$.is_error' AS INTEGER), 0),
		       COALESCE(`+ZPayloadE+`->> '$.cwd', ''),
		       COALESCE(CAST(`+ZPayloadE+`->> '$.duration_ms' AS INTEGER), 0),
		       COALESCE(`+ZPayloadE+`-> '$.tool_input', ''),
		       CASE WHEN e.tool = 'Bash' THEN COALESCE(`+ZPayloadE+`-> '$.tool_response', '') ELSE '' END,
		       COALESCE(CASE WHEN json_type(`+ZPayloadE+`,'$.tool_response') = 'object'
		                     THEN CAST(`+ZPayloadE+`->> '$.tool_response.interrupted' AS INTEGER) END, 0)
		FROM events e
		WHERE e.kind = 'tool.post' AND e.ts >= ? AND e.ts < ?`+nonInternalEventE+skipE+`
		  AND e.tool IN ('Bash','Edit','Write','MultiEdit') AND json_valid(`+ZPayloadE+`)
		ORDER BY e.ts, e.id`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var posts []toolRow
	for rows.Next() {
		p.step()
		var r toolRow
		var input, response string
		var isErr, interrupted int64
		if err := rows.Scan(&r.session, &r.key, &r.tool, &r.ts,
			&r.p.HookEvent, &isErr, &r.p.Cwd, &r.p.DurationMs, &input, &response, &interrupted); err != nil {
			return nil, err
		}
		r.p.IsError = isErr != 0
		if input != "" {
			r.p.ToolInput = json.RawMessage(input)
		}
		if response != "" && outputMatters(input) {
			r.p.ToolResponse = json.RawMessage(response)
		}
		if interrupted != 0 || !r.p.succeeded() {
			continue
		}
		posts = append(posts, r)
	}
	return posts, rows.Err()
}

// outputMatters reports whether a Bash call's output can change what
// countPRs counts: only `git commit`, `gh pr create` and `gh pr merge` read
// it. A command that names neither word cannot be one of them, so its output
// is not kept; an input that is not here (the transcript plane keeps it on
// the tool.pre) keeps the output, as before.
func outputMatters(input string) bool {
	if input == "" {
		return true
	}
	var ti struct {
		Command *string `json:"command"`
	}
	if json.Unmarshal([]byte(input), &ti) != nil || ti.Command == nil {
		return true
	}
	return strings.Contains(*ti.Command, "commit") || strings.Contains(*ti.Command, "gh")
}

func preInput(ctx context.Context, q Querier, session, postKey string) (json.RawMessage, error) {
	id, ok := strings.CutPrefix(postKey, "post:")
	if !ok {
		return nil, nil
	}
	var payload []byte
	err := q.QueryRowContext(ctx, `SELECT `+ZPayload+` FROM events WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND key = ?`, session, "pre:"+id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p struct {
		ToolInput json.RawMessage `json:"tool_input"`
	}
	_ = json.Unmarshal(payload, &p)
	return p.ToolInput, nil
}

// countableFile keeps files in the user's work: not scratch files in a temp
// directory, and not the notes an agent keeps under ~/.claude.
func countableFile(path string, o WeekOptions) bool {
	p := filepath.Clean(path)
	skip := append([]string{}, o.TempDirs...)
	if o.Home != "" {
		skip = append(skip, filepath.Join(o.Home, ".claude"))
	}
	for _, d := range skip {
		if d == "" {
			continue
		}
		d = filepath.Clean(d)
		if p == d || strings.HasPrefix(p, d+string(filepath.Separator)) || strings.HasPrefix(p, d+"/") {
			return false
		}
	}
	return true
}

// DefaultTempDirs are the scratch locations on this platform.
func DefaultTempDirs() []string {
	dirs := []string{os.TempDir(), "/tmp", "/private/tmp", "/var/folders", "/private/var/folders"}
	if t, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		dirs = append(dirs, t)
	}
	return dirs
}

// countPRs counts pull requests opened and merged, and commits, from the Bash
// calls in time order.
//
// A merge by number needs a repository to make it distinct, and the command
// rarely says which. The directory it ran in does: each directory that printed
// a pull-request URL from `gh pr create` is mapped to that URL's owner/repo,
// so "merge 12" there and "merge https://.../pull/12" are the same pull request.
func countPRs(calls []bashCall, w *Week, dayOf func(int64) (int, bool)) {
	slugOfRoot := map[string]string{}
	rootOf := map[string]string{}
	root := func(dir string) string {
		if dir == "" {
			return ""
		}
		if r, ok := rootOf[dir]; ok {
			return r
		}
		r := RepoFromCwd(dir).Root
		if r == "" {
			r = dir
		}
		rootOf[dir] = r
		return r
	}
	opened := map[prRef]bool{}
	// Every pull request seen, in the order first seen, for the API to put
	// GitHub's record beside (Week.AgentPRs).
	rowOf := map[prRef]int{}
	row := func(r prRef) *WeekAgentPR {
		i, ok := rowOf[r]
		if !ok {
			i = len(w.AgentPRs)
			rowOf[r] = i
			w.AgentPRs = append(w.AgentPRs, WeekAgentPR{Repo: r.slug, Number: r.number, Day: -1})
		}
		return &w.AgentPRs[i]
	}
	for _, c := range calls {
		w.Commits += countCommits(c.stmts, c.out)
		for _, st := range c.stmts {
			if ghPR(st) != "create" {
				continue
			}
			refs := openedPRs(c.out)
			for _, r := range refs {
				if !opened[r] {
					opened[r] = true
					p := row(r)
					p.Opened = true
					if i, ok := dayOf(c.ts); ok {
						w.Days[i].PRsOpened++
						p.Day = i
					}
				}
			}
			if len(refs) == 1 {
				slugOfRoot[root(st.dir)] = refs[0].slug
			}
			break
		}
	}
	w.PRsOpened = len(opened)

	merged := map[string]bool{}
	for _, c := range calls {
		for _, st := range c.stmts {
			if ghPR(st) != "merge" {
				continue
			}
			t := parseMerge(st)
			if t.number == 0 {
				// The current-branch form. Resolvable only when the command
				// printed exactly one pull request -- the one it just opened,
				// in practice -- and otherwise not counted at all.
				refs := distinctPRs(c.out)
				if len(refs) != 1 {
					w.MergesUnresolved++
					continue
				}
				t.slug, t.number = refs[0].slug, refs[0].number
			}
			repo := t.slug
			if repo == "" {
				r := root(t.dir)
				if s, ok := slugOfRoot[r]; ok {
					repo = s
				} else {
					repo = "dir:" + r
				}
			}
			merged[repo+"#"+itoa(t.number)] = true
			row(prRef{slug: repo, number: t.number}).Merged = true
		}
	}
	w.PRsMerged = len(merged)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// weekLoop replays the window's tool calls through the loop detector's own
// rule: the same signature (loop.Signature) at least K times within the
// window, read-only tools skipped. An episode runs while repeats keep arriving
// within the window of each other, as the detector's cooldown does, and the
// longest episode is the week's loop.
//
// Calls issued by a single assistant message are one decision, not a
// repetition: launching eleven subagents in one turn is a panel, not a loop.
// Where the call carries its message id, repeats from the same message count
// once.
func weekLoop(ctx context.Context, q Querier, from, to int64, w *Week, o WeekOptions, skipE string) error {
	k, win := o.LoopK, o.LoopWindow
	if k <= 0 {
		k = 5
	}
	if win <= 0 {
		win = 3 * time.Minute
	}
	// The scan reads and fingerprints every tool call's payload — most of the
	// Week's all-time wait — so it runs over slices of the window side by side
	// and the slices are put back in order: the same series, hits and first
	// payloads as one pass would build.
	if err := o.Progress.plan(ctx, q, "tool.pre", `NOT IN (`+readOnlyList+`)`, from, to); err != nil {
		return err
	}
	spans, err := weekSpans(ctx, q, "tool.pre", from, to, loopScanWorkers)
	if err != nil {
		return err
	}
	parts := make([]loopScan, len(spans))
	errs := make([]error, len(spans))
	var wg sync.WaitGroup
	for i, sp := range spans {
		wg.Add(1)
		go func() {
			defer wg.Done()
			parts[i], errs[i] = scanLoopSeries(ctx, q, sp[0], sp[1], skipE, o.Progress)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	all := map[string]*loopSeries{}
	for _, part := range parts {
		for _, key := range part.order {
			s := part.series[key]
			if have := all[key]; have != nil {
				have.hits = append(have.hits, s.hits...)
				continue
			}
			all[key] = s
		}
	}
	winMs := win.Milliseconds()
	var best *WeekLoop
	keys := make([]string, 0, len(all))
	for key := range all {
		keys = append(keys, key)
	}
	sort.Strings(keys) // deterministic ties
	for _, key := range keys {
		s := all[key]
		// Sorted here rather than by the query: an ORDER BY made SQLite sort
		// every payload in the window before handing back the first row.
		sort.SliceStable(s.hits, func(i, j int) bool { return s.hits[i].ts < s.hits[j].ts })
		// One hit per message: a turn that issued the same call five times in
		// parallel decided once.
		var hits []loopHit
		seenMsg := map[string]bool{}
		for _, h := range s.hits {
			if h.msg != "" {
				if seenMsg[h.msg] {
					continue
				}
				seenMsg[h.msg] = true
			}
			hits = append(hits, h)
		}
		for start := 0; start < len(hits); {
			end := start + 1
			for end < len(hits) && hits[end].ts-hits[end-1].ts <= winMs {
				end++
			}
			ep := hits[start:end]
			if len(ep) >= k && maxInWindow(ep, winMs, func(h loopHit) int64 { return h.ts }) >= k {
				first, last := ep[0].ts, ep[len(ep)-1].ts
				if best == nil || len(ep) > best.Calls || (len(ep) == best.Calls && last-first > best.LastMs-best.FirstMs) {
					best = &WeekLoop{SessionID: s.session, Agent: s.agent, Tool: s.tool, Kind: s.kind, Calls: len(ep), FirstMs: first, LastMs: last}
				}
			}
			start = end
		}
	}
	w.Loop = best
	return nil
}

// loopScanWorkers is how many slices of the window weekLoop reads at once.
// With weekTools' two beside them and the main queries, seven of the pool's
// eight connections: one stays free for ingest and the next request.
const loopScanWorkers = 4

// loopHit is one call of a repeated signature.
type loopHit struct {
	ts  int64
	msg string
}

// loopSeries is every call of one signature in one thread of one session.
type loopSeries struct {
	session, agent, tool string
	kind                 string // loopKind of the first call
	hits                 []loopHit
}

// loopScan is one slice's series, with the order each key first appeared.
type loopScan struct {
	series map[string]*loopSeries
	order  []string
}

// scanLoopSeries groups the non-read-only tool calls in [from, to) by thread
// and signature: a session's main thread, and each of its subagents apart, as
// the live detector counts them (loop.Detector) — a subagent's edits are not
// the parent repeating itself. The sidechain test reads the compact
// `"sidechain":true` the transcript parser writes before parsing anything,
// so the scan's cost stays where it was.
func scanLoopSeries(ctx context.Context, q Querier, from, to int64, skipE string, p *WeekProgress) (loopScan, error) {
	out := loopScan{series: map[string]*loopSeries{}}
	rows, err := q.QueryContext(ctx, `
		SELECT s.session_id, COALESCE(s.agent,'claude'), COALESCE(e.tool,''), e.ts, COALESCE(e.msg_id,''),
		       CASE WHEN COALESCE(e.agent_id,'') != '' THEN e.agent_id
		            WHEN instr(`+ZPayloadE+`,'"sidechain":true') > 0 THEN 'sidechain' ELSE '' END,
		       COALESCE(CASE WHEN json_valid(`+ZPayloadE+`) THEN `+ZPayloadE+`-> '$.tool_input' END, '')
		FROM events e LEFT JOIN sessions s ON s.sid = e.sid
		WHERE e.kind = 'tool.pre' AND e.ts >= ? AND e.ts < ?`+nonInternalEventE+skipE+`
		  AND COALESCE(e.tool,'') NOT IN (`+readOnlyList+`)`, from, to)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		p.step()
		var sess, agent, tool, msg, sub string
		var ts int64
		var input sql.RawBytes
		if err := rows.Scan(&sess, &agent, &tool, &ts, &msg, &sub, &input); err != nil {
			return out, err
		}
		if tool == "" || loop.Ignored(tool, json.RawMessage(input)) {
			continue
		}
		sig := loop.InputSignature(tool, json.RawMessage(input))
		if sig == "" {
			continue
		}
		key := sess + "\x00" + sub + "\x00" + sig
		s := out.series[key]
		if s == nil {
			// The kind is read now, while the input is at hand: keeping the
			// first payload of every series until the end held one per
			// distinct call in the window.
			wrapped := append(append([]byte(`{"tool_input":`), orNull(input)...), '}')
			s = &loopSeries{session: sess, agent: agent, tool: tool, kind: loopKind(tool, wrapped)}
			out.series[key] = s
			out.order = append(out.order, key)
		}
		s.hits = append(s.hits, loopHit{ts, msg})
	}
	return out, rows.Err()
}

// orNull is a JSON value to wrap: an absent tool_input is null.
func orNull(b []byte) []byte {
	if len(b) == 0 {
		return []byte("null")
	}
	return b
}

// weekSpans cuts [from, to) into at most n contiguous slices holding about
// as many `kind` events each, read off idx_events_kind_ts without touching a
// row. Slices are [start, end) and cover the window exactly once.
func weekSpans(ctx context.Context, q Querier, kind string, from, to int64, n int) ([][2]int64, error) {
	var count int64
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM events INDEXED BY idx_events_kind_ts WHERE kind = ? AND ts >= ? AND ts < ?`,
		kind, from, to).Scan(&count); err != nil {
		return nil, err
	}
	bounds := []int64{from}
	for i := 1; i < n && count > int64(n); i++ {
		var ts int64
		err := q.QueryRowContext(ctx,
			`SELECT ts FROM events INDEXED BY idx_events_kind_ts WHERE kind = ? AND ts >= ? AND ts < ? ORDER BY ts LIMIT 1 OFFSET ?`,
			kind, from, to, count*int64(i)/int64(n)).Scan(&ts)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		if ts > bounds[len(bounds)-1] {
			bounds = append(bounds, ts)
		}
	}
	bounds = append(bounds, to)
	spans := make([][2]int64, 0, len(bounds)-1)
	for i := 0; i+1 < len(bounds); i++ {
		spans = append(spans, [2]int64{bounds[i], bounds[i+1]})
	}
	return spans, nil
}

// readOnlyList is the detector's read-only tools as an SQL list, so their
// payloads are never read only to be skipped.
var readOnlyList = func() string {
	names := loop.ReadOnlyTools()
	for i, n := range names {
		names[i] = "'" + strings.ReplaceAll(n, "'", "''") + "'"
	}
	return strings.Join(names, ",")
}()

func maxInWindow[T any](xs []T, win int64, ts func(T) int64) int {
	best, j := 0, 0
	for i := range xs {
		for ts(xs[i])-ts(xs[j]) > win {
			j++
		}
		if n := i - j + 1; n > best {
			best = n
		}
	}
	return best
}

// loopKind names what a repeated call did, without quoting it.
func loopKind(tool string, payload []byte) string {
	t := strings.ToLower(tool)
	// Codex wraps its tools in a script: `exec` with a command that calls
	// tools.write_stdin({..., chars:""}). An empty write to a running process
	// is a poll: "done yet?".
	if t == "exec" {
		var p struct {
			ToolInput struct {
				Command string `json:"command"`
			} `json:"tool_input"`
		}
		_ = json.Unmarshal(payload, &p)
		c := strings.ReplaceAll(p.ToolInput.Command, " ", "")
		if strings.Contains(c, "write_stdin(") {
			if strings.Contains(c, `chars:""`) || strings.Contains(c, `"chars":""`) {
				return "poll"
			}
			return "input"
		}
		return "command"
	}
	switch {
	case strings.Contains(t, "write_stdin") || strings.Contains(t, "poll"):
		var p struct {
			ToolInput map[string]any `json:"tool_input"`
		}
		_ = json.Unmarshal(payload, &p)
		chars, hasChars := p.ToolInput["chars"].(string)
		if cmd, ok := p.ToolInput["command"].(string); ok && !hasChars {
			var inner map[string]any
			if json.Unmarshal([]byte(cmd), &inner) == nil {
				chars, hasChars = inner["chars"].(string)
			}
		}
		if hasChars && chars == "" {
			return "poll"
		}
		return "input"
	case t == "bash" || t == "shell" || t == "exec_command" || t == "js":
		return "command"
	case t == "edit" || t == "write" || t == "multiedit" || t == "apply_patch":
		return "edit"
	case t == "webfetch" || t == "websearch":
		return "fetch"
	case t == "agent" || t == "task":
		return "subagent"
	}
	return "other"
}
