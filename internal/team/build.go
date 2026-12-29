package team

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/contexttax"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

// Git reads a repository's remote URL and user.email. The daemon and the CLI
// use gitRunner; tests replace it.
type Git interface {
	Remote(ctx context.Context, root string) string // web URL, credentials stripped; "" when none
	Email(ctx context.Context, root string) string  // git config user.email; "" when none
	// Commits lists the commits authored by email in [from, to), by commit
	// time: the hash and when it was made. Hashes only — never a message.
	Commits(ctx context.Context, root, email string, from, to time.Time) []Commit
}

// Commit is one commit a session made: its hash and its commit time.
type Commit struct {
	SHA string
	At  time.Time
}

// Params are what Build reads besides the database and the enrolment.
type Params struct {
	Table      *cost.Table // pricing, for re-reads and loops; nil leaves them unpriced
	Git        Git
	LoopK      int           // the loop detector's settings (config loop_k)
	LoopWindow time.Duration // and loop_t_minutes
	Now        time.Time
}

// Batch is what one round would send: the buckets, and the events.id the
// cursor moves to once the server has accepted all of them.
type Batch struct {
	Buckets []teamapi.Bucket
	// Merges and Tags of the repositories these buckets name (contract 1.2):
	// read again each round over the backfill window, sent on its first page.
	Merges  []teamapi.Merge
	Tags    []teamapi.Tag
	Ceiling int64 // the highest events.id these buckets account for
	Skipped Skipped
}

// Skipped counts what was left out on purpose, for `caprock team preview`.
type Skipped struct {
	Personal int `json:"personal"` // sessions in a folder labelled Personal (ADR-091)
	Excluded int `json:"excluded"` // sessions in an excluded repository or folder
}

// Build collects the buckets touched since s.Cursor: every (session, hour)
// that gained an assistant turn after the cursor is aggregated again in full,
// so a turn that arrives late for an hour already reported replaces that
// hour's bucket rather than adding a second one. The first round (cursor 0)
// reaches back Backfill. It reads only; it never writes and never calls out.
func Build(ctx context.Context, q store.Querier, p Params, s State) (Batch, error) {
	table, g, now := p.Table, p.Git, p.Now
	if g == nil {
		g = RealGit()
	}
	var b Batch
	var ceiling sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MAX(id) FROM events`).Scan(&ceiling); err != nil {
		return b, err
	}
	b.Ceiling = ceiling.Int64
	if b.Ceiling <= s.Cursor {
		b.Ceiling = s.Cursor
		return b, nil
	}
	floorMs := now.Add(-Backfill).UnixMilli()

	// The (session, hour) pairs that changed.
	type pair struct{ sid, hour int64 }
	touched := map[pair]bool{}
	rows, err := q.QueryContext(ctx, `
		SELECT DISTINCT sid, ts / 3600000 FROM events
		 WHERE id > ? AND id <= ? AND kind = 'turn.assistant' AND internal = 0 AND ts >= ?`,
		s.Cursor, b.Ceiling, floorMs)
	if err != nil {
		return b, err
	}
	minH, maxH := int64(-1), int64(-1)
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.sid, &p.hour); err != nil {
			rows.Close()
			return b, err
		}
		touched[p] = true
		if minH < 0 || p.hour < minH {
			minH = p.hour
		}
		if p.hour > maxH {
			maxH = p.hour
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return b, err
	}
	if len(touched) == 0 {
		return b, nil
	}

	// Aggregate those hours in full, per session and model, off the covering
	// index idx_events_turn_agent (kind, ts, sid, …, model, cost, tokens).
	type key struct {
		sid, hour int64
		model     string
	}
	type agg struct {
		turns, in, out, cr, cw, unpriced int64
		cost                             float64
	}
	sums := map[key]*agg{}
	rows, err = q.QueryContext(ctx, `
		SELECT sid, ts / 3600000 AS h, COALESCE(model, ''),
		       COUNT(*), COALESCE(SUM(tokens_in), 0), COALESCE(SUM(tokens_out), 0),
		       COALESCE(SUM(cache_read), 0), COALESCE(SUM(cache_write), 0),
		       COALESCE(SUM(cost_usd), 0),
		       SUM(CASE WHEN cost_usd IS NULL AND COALESCE(tokens_in, 0) + COALESCE(tokens_out, 0)
		                    + COALESCE(cache_read, 0) + COALESCE(cache_write, 0) > 0 THEN 1 ELSE 0 END)
		  FROM events
		 WHERE kind = 'turn.assistant' AND internal = 0 AND ts >= ? AND ts < ?
		 GROUP BY sid, h, model`,
		minH*3600000, (maxH+1)*3600000)
	if err != nil {
		return b, err
	}
	for rows.Next() {
		var k key
		var a agg
		if err := rows.Scan(&k.sid, &k.hour, &k.model, &a.turns, &a.in, &a.out, &a.cr, &a.cw, &a.cost, &a.unpriced); err != nil {
			rows.Close()
			return b, err
		}
		if !touched[pair{k.sid, k.hour}] {
			continue
		}
		sums[k] = &a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return b, err
	}

	labels, err := folderLabels(ctx, q)
	if err != nil {
		return b, err
	}
	sessions := map[int64]*sessionInfo{}
	remotes := map[string]string{}
	emails := map[string]string{}
	skippedSessions := map[int64]bool{}
	firstOf := map[pair]int{}       // (session, hour) → index of its first bucket
	reported := map[string]string{} // repository root → its URL, for merges and tags

	keys := make([]key, 0, len(sums))
	for k := range sums {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].hour != keys[j].hour {
			return keys[i].hour < keys[j].hour
		}
		if keys[i].sid != keys[j].sid {
			return keys[i].sid < keys[j].sid
		}
		return keys[i].model < keys[j].model
	})

	for _, k := range keys {
		si, ok := sessions[k.sid]
		if !ok {
			si, err = loadSession(ctx, q, k.sid)
			if err != nil {
				return b, err
			}
			if si != nil && si.root != "" {
				if _, seen := remotes[si.root]; !seen {
					remotes[si.root] = g.Remote(ctx, si.root)
					if remotes[si.root] == "" {
						remotes[si.root] = si.remote
					}
					emails[si.root] = g.Email(ctx, si.root)
				}
			}
			sessions[k.sid] = si
		}
		if si == nil {
			continue
		}
		repo := remotes[si.root]
		if labelOf(labels, si.cwd) == "personal" {
			if !skippedSessions[k.sid] {
				skippedSessions[k.sid] = true
				b.Skipped.Personal++
			}
			continue
		}
		if s.excluded(repo, si.cwd) || (si.root != "" && s.excluded("", si.root)) {
			if !skippedSessions[k.sid] {
				skippedSessions[k.sid] = true
				b.Skipped.Excluded++
			}
			continue
		}
		a := sums[k]
		bk := teamapi.Bucket{
			SessionID: si.id, Agent: si.agent, Model: k.model, Hour: k.hour * 3600,
			Turns: a.turns, TokensIn: a.in, TokensOut: a.out, CacheRead: a.cr, CacheWrite: a.cw,
			CostUSD: round6(a.cost), UnpricedTurns: a.unpriced,
			SessionStart: si.start, SessionLastEvent: si.last,
			Repo: repo,
		}
		if table != nil && a.cr > 0 {
			lt := contexttax.Sum([]contexttax.ModelTax{{Model: k.model, CacheRead: a.cr, CostUSD: a.cost}}, table)
			bk.RereadUSD, bk.RereadUnpriced = round6(lt.TaxUSD), lt.UnpricedTokens
		} else if a.cr > 0 {
			bk.RereadUnpriced = a.cr
		}
		if si.branch != "" {
			bk.Branch = s.maybeHash(si.branch, s.HideBranch)
		}
		if dir := dirName(si); dir != "" {
			bk.Dir = s.maybeHash(dir, s.HideDir)
		}
		if !s.HideEmail && si.root != "" {
			bk.Email = emails[si.root]
		}
		b.Buckets = append(b.Buckets, bk)
		if si.root != "" && repo != "" {
			reported[si.root] = repo
		}
		if _, ok := firstOf[pair{k.sid, k.hour}]; !ok {
			firstOf[pair{k.sid, k.hour}] = len(b.Buckets) - 1
		}
	}

	// Commits and loops, per session, attached to the bucket of the hour they
	// happened in (its first model's bucket). One that falls in an hour with no
	// bucket in this batch is not sent: that hour was reported before.
	hoursOf := map[int64][]int64{}
	for pr := range firstOf {
		hoursOf[pr.sid] = append(hoursOf[pr.sid], pr.hour)
	}
	for sid, hours := range hoursOf {
		si := sessions[sid]
		if si == nil {
			continue
		}
		lo, hi := hours[0], hours[0]
		for _, h := range hours {
			lo, hi = min(lo, h), max(hi, h)
		}
		from, to := time.UnixMilli(lo*3600000), time.UnixMilli((hi+1)*3600000)
		if email := emails[si.root]; si.root != "" && email != "" {
			for _, c := range g.Commits(ctx, si.root, email, from, to) {
				if i, ok := firstOf[pair{sid, c.At.Unix() / 3600}]; ok {
					b.Buckets[i].Commits = append(b.Buckets[i].Commits, c.SHA)
				}
			}
		}
		eps, err := store.SessionLoops(ctx, q, sid, from.UnixMilli(), to.UnixMilli(), p.LoopK, p.LoopWindow)
		if err != nil {
			return b, err
		}
		for _, ep := range eps {
			i, ok := firstOf[pair{sid, ep.FirstMs / 3600000}]
			if !ok {
				continue
			}
			b.Buckets[i].Loops = append(b.Buckets[i].Loops, teamapi.Loop{Tool: ep.Tool, Calls: int64(ep.Calls), CostUSD: loopTax(ctx, q, table, si.id, ep)})
		}
	}
	if h, ok := g.(History); ok && len(reported) > 0 {
		hours, err := s.reportedHours(ctx, q, labels, sessions, reported, floorMs)
		if err != nil {
			return b, err
		}
		s.history(ctx, h, reported, emails, hours, now.Add(-Backfill), &b)
		if err := markCloud(ctx, q, b.Merges); err != nil {
			return b, err
		}
	}
	return b, nil
}

// reportedHours are, per repository root, the hours since floorMs in which a
// session there that may be reported had a turn: a commit made in one of them
// is one a report carried (or will), by the rule that fills Bucket.Commits.
func (s State) reportedHours(ctx context.Context, q store.Querier, labels []folderLabel, sessions map[int64]*sessionInfo, roots map[string]string, floorMs int64) (map[string]map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT DISTINCT sid, ts / 3600000 FROM events
		 WHERE kind = 'turn.assistant' AND internal = 0 AND ts >= ?`, floorMs)
	if err != nil {
		return nil, err
	}
	type sh struct{ sid, hour int64 }
	var all []sh
	for rows.Next() {
		var x sh
		if err := rows.Scan(&x.sid, &x.hour); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[string]map[int64]bool{}
	for _, x := range all {
		si, ok := sessions[x.sid]
		if !ok {
			if si, err = loadSession(ctx, q, x.sid); err != nil {
				return nil, err
			}
			sessions[x.sid] = si
		}
		if si == nil || si.root == "" {
			continue
		}
		repo, ok := roots[si.root]
		if !ok || labelOf(labels, si.cwd) == "personal" || s.excluded(repo, si.cwd) || s.excluded("", si.root) {
			continue
		}
		if out[si.root] == nil {
			out[si.root] = map[int64]bool{}
		}
		out[si.root][x.hour] = true
	}
	return out, nil
}

// loopTax is what a loop's calls paid to re-read the conversation — the
// figure the live alert shows, and deliberately not "what the loop cost"
// (rule 6). Zero when it cannot be priced.
func loopTax(ctx context.Context, q store.Querier, table *cost.Table, sessionID string, ep store.LoopEpisode) float64 {
	if table == nil {
		return 0
	}
	calls, _, err := store.LoopTaxCalls(ctx, q, sessionID, time.UnixMilli(ep.FirstMs), time.UnixMilli(ep.LastMs))
	if err != nil || len(calls) == 0 {
		return 0
	}
	priced, prices := contexttax.PriceSeries(store.TimedCalls(calls), table)
	if len(priced) == 0 {
		return 0
	}
	return round6(contexttax.TaxOf(priced, prices))
}

type sessionInfo struct {
	id, agent, cwd, root, branch, remote string
	start, last                          int64
}

func loadSession(ctx context.Context, q store.Querier, sid int64) (*sessionInfo, error) {
	var si sessionInfo
	var cwd, root, branch, remote sql.NullString
	var start, last sql.NullInt64
	err := q.QueryRowContext(ctx, `
		SELECT s.session_id, s.agent, s.cwd, s.repo_root, s.git_branch, s.started_at, s.last_event_at,
		       (SELECT p.remote_url FROM projects p WHERE p.root = s.repo_root AND s.repo_root <> '' LIMIT 1)
		  FROM sessions s WHERE s.sid = ?`, sid).
		Scan(&si.id, &si.agent, &cwd, &root, &branch, &start, &last, &remote)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	si.cwd, si.root, si.branch, si.remote = cwd.String, root.String, branch.String, remote.String
	si.start, si.last = start.Int64, last.Int64
	return &si, nil
}

// dirName is the folder's base name — never its full path, which carries the
// user's home and account name.
func dirName(si *sessionInfo) string {
	d := si.root
	if d == "" {
		d = si.cwd
	}
	if d == "" {
		return ""
	}
	base := filepath.Base(filepath.Clean(d))
	if base == "." || base == string(filepath.Separator) {
		return ""
	}
	return base
}

// maybeHash returns v, or "h:" and a salted SHA-256 prefix when hide is on.
// The salt is the machine id, so a hashed name cannot be matched across
// machines or looked up in a table of common names made elsewhere.
func (s State) maybeHash(v string, hide bool) string {
	if !hide {
		return v
	}
	sum := sha256.Sum256([]byte(s.MachineID + "\x00" + v))
	return "h:" + hex.EncodeToString(sum[:6])
}

type folderLabel struct{ dir, label string }

func folderLabels(ctx context.Context, q store.Querier) ([]folderLabel, error) {
	rows, err := q.QueryContext(ctx, `SELECT dir, label FROM folder_labels`)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	var out []folderLabel
	for rows.Next() {
		var l folderLabel
		if err := rows.Scan(&l.dir, &l.label); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// labelOf is the label of the longest labelled folder that holds dir, as the
// UI matches it (ADR-091).
func labelOf(labels []folderLabel, dir string) string {
	if dir == "" {
		return ""
	}
	best, label := -1, ""
	for _, l := range labels {
		if underDir(dir, l.dir) && len(l.dir) > best {
			best, label = len(l.dir), l.label
		}
	}
	return label
}

func round6(f float64) float64 {
	if f == 0 {
		return 0
	}
	const m = 1e6
	if f > 0 {
		return float64(int64(f*m+0.5)) / m
	}
	return float64(int64(f*m-0.5)) / m
}
