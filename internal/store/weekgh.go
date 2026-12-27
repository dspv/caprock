package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

// The pull requests of a window without its other tool calls (WeekOptions.
// PRsOnly, the year card). weekTools reads the result of every Bash, Edit,
// Write and MultiEdit call to find the few that opened or merged a pull
// request, and those results are most of a database: 95 MB of 305 on a copy of
// the owner's, for 646 commands that name `gh pr`. Here the commands are read
// first, from the calls, which are a quarter of that, and a result only for a
// command that is one of them. The counts are weekTools' own (countPRs), and
// a test holds the two equal.

// ghScanWorkers is how many slices of the window weekGhPRs reads at once.
const ghScanWorkers = 4

// ghCallLead is how long before the window a call may start whose result falls
// inside it.
const ghCallLead = 24 * time.Hour

// weekGhPRs fills w's pull requests, and nothing else of the tools.
func weekGhPRs(ctx context.Context, q Querier, from, to int64, w *Week, dayOf func(int64) (int, bool), skipE string, p *WeekProgress) error {
	if err := p.plan(ctx, q, "tool.pre", `= 'Bash'`, from-ghCallLead.Milliseconds(), to); err != nil {
		return err
	}
	spans, err := weekSpans(ctx, q, "tool.pre", from-ghCallLead.Milliseconds(), to, ghScanWorkers)
	if err != nil {
		return err
	}
	// One more reader than slices: the results whose call was never recorded.
	parts := make([][]ghPost, len(spans)+1)
	errs := make([]error, len(spans)+1)
	var wg sync.WaitGroup
	for i, sp := range spans {
		wg.Add(1)
		go func() {
			defer wg.Done()
			parts[i], errs[i] = scanGhCalls(ctx, q, sp[0], sp[1], from, to, skipE, p)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		parts[len(spans)], errs[len(spans)] = scanGhOrphans(ctx, q, from, to, skipE)
	}()
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	var posts []ghPost
	for _, part := range parts {
		posts = append(posts, part...)
	}
	// weekTools' order: a merge is matched to the pull request opened before it.
	sort.Slice(posts, func(i, j int) bool {
		if posts[i].ts != posts[j].ts {
			return posts[i].ts < posts[j].ts
		}
		return posts[i].id < posts[j].id
	})
	calls := make([]bashCall, len(posts))
	for i, p := range posts {
		calls[i] = p.bashCall
	}
	countPRs(calls, w, dayOf)
	return nil
}

// ghPost is one successful `gh pr create` or `gh pr merge`.
type ghPost struct {
	id int64
	bashCall
}

// opensOrMerges is whether countPRs reads a command at all.
func opensOrMerges(cmd, cwd string) ([]shellStatement, bool) {
	if !strings.Contains(cmd, "gh") || !strings.Contains(cmd, "pr") {
		return nil, false
	}
	stmts := splitShell(cmd, cwd)
	for _, st := range stmts {
		if k := ghPR(st); k == "create" || k == "merge" {
			return stmts, true
		}
	}
	return nil, false
}

// scanGhCalls reads the Bash calls started in [callFrom, callTo) and, for those
// that open or merge a pull request, their results in [from, to).
func scanGhCalls(ctx context.Context, q Querier, callFrom, callTo, from, to int64, skipE string, p *WeekProgress) ([]ghPost, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT e.sid, e.key, `+ZPayloadE+`->> '$.tool_input.command'
		FROM events e INDEXED BY idx_events_bash_pre
		WHERE e.kind = 'tool.pre' AND e.tool = 'Bash' AND e.internal = 0
		  AND e.ts >= ? AND e.ts < ? AND e.key IS NOT NULL`+skipE+`
		  AND json_valid(`+ZPayloadE+`)`, callFrom, callTo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type call struct {
		sid int64
		key string
	}
	var calls []call
	for rows.Next() {
		p.step()
		var c call
		var cmd *string
		if err := rows.Scan(&c.sid, &c.key, &cmd); err != nil {
			return nil, err
		}
		if cmd == nil {
			continue
		}
		if _, ok := opensOrMerges(*cmd, ""); ok {
			calls = append(calls, c)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var out []ghPost
	for _, c := range calls {
		id, ok := strings.CutPrefix(c.key, "pre:")
		if !ok {
			continue
		}
		got, err := readGhPosts(ctx, q, `e.sid = ? AND e.key = ? AND e.ts >= ? AND e.ts < ?`, c.sid, "post:"+id, from, to)
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return out, nil
}

// scanGhOrphans reads the results in [from, to) whose call is not recorded:
// a session Caprock joined half way. The two indexes find them, so no other
// result is read.
func scanGhOrphans(ctx context.Context, q Querier, from, to int64, skipE string) ([]ghPost, error) {
	return readGhPosts(ctx, q, `e.id IN (
		SELECT p.id FROM events p INDEXED BY idx_events_tool_post
		WHERE p.kind = 'tool.post' AND p.ts >= ? AND p.ts < ?
		  AND NOT EXISTS (SELECT 1 FROM events c WHERE c.sid = p.sid AND c.key = 'pre:' || substr(p.key, 6)))`+skipE, from, to)
}

// readGhPosts reads the results a clause on e names and keeps the successful
// ones that opened or merged a pull request.
func readGhPosts(ctx context.Context, q Querier, where string, args ...any) ([]ghPost, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT e.id, e.sid, COALESCE(e.key,''), e.ts, `+ZPayloadE+`
		FROM events e
		WHERE `+where+` AND e.kind = 'tool.post' AND e.tool = 'Bash'`+nonInternalEventE, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type post struct {
		id, sid, ts int64
		key         string
		p           toolPost
	}
	var posts []post
	for rows.Next() {
		var r post
		var payload []byte
		if err := rows.Scan(&r.id, &r.sid, &r.key, &r.ts, &payload); err != nil {
			return nil, err
		}
		if json.Unmarshal(payload, &r.p) != nil || !r.p.succeeded() {
			continue
		}
		posts = append(posts, r)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var out []ghPost
	for _, r := range posts {
		in := r.p.ToolInput
		if len(in) == 0 || string(in) == "null" {
			// The transcript plane keeps the input on the call.
			var pre string
			err := q.QueryRowContext(ctx, `SELECT COALESCE(`+ZPayload+`-> '$.tool_input', '') FROM events WHERE sid = ? AND key = ?`,
				r.sid, "pre:"+strings.TrimPrefix(r.key, "post:")).Scan(&pre)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			in = json.RawMessage(pre)
		}
		var ti toolInput
		if json.Unmarshal(in, &ti) != nil {
			continue
		}
		if stmts, ok := opensOrMerges(ti.Command, r.p.Cwd); ok {
			out = append(out, ghPost{r.id, bashCall{ts: r.ts, stmts: stmts, out: r.p.output()}})
		}
	}
	return out, nil
}
