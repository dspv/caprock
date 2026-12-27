package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// UsageBy is what a usage table has a row for.
type UsageBy string

const (
	UsageByProject UsageBy = "project"
	UsageBySession UsageBy = "session"
	UsageByAgent   UsageBy = "agent"
	UsageByModel   UsageBy = "model"
	UsageByDay     UsageBy = "day"
	// UsageByPR is UsageByPRs' grouping, not Usage's.
	UsageByPR UsageBy = "pr"
)

// UsageBys are the groupings Usage knows, in the order help names them.
var UsageBys = []UsageBy{UsageByProject, UsageBySession, UsageByAgent, UsageByModel, UsageByDay}

// UsageGroupings are all a usage table can be asked by, pull requests too.
var UsageGroupings = append(append([]UsageBy{}, UsageBys...), UsageByPR)

// ownFigureAgents report a cost of their own, which Caprock passes through
// rather than pricing their tokens (docs/agents.md, docs/cursor.md).
var ownFigureAgents = map[string]bool{"opencode": true, "hermes": true, "cursor": true}

// UsageRow is one row of a usage table. Which of the naming fields are set
// depends on the grouping: a project's row names the project and its folder,
// a session's names all but the model and the day.
type UsageRow struct {
	Project   string `json:"project,omitempty"`
	Dir       string `json:"dir,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Title     string `json:"title,omitempty"`
	// Agent is the agent's id; on a project's row only when one agent did
	// all of it.
	Agent string `json:"agent,omitempty"`
	Model string `json:"model,omitempty"`
	Day   string `json:"day,omitempty"` // local, YYYY-MM-DD

	TokensIn   int64   `json:"tokens_in"`
	TokensOut  int64   `json:"tokens_out"`
	CacheWrite int64   `json:"cache_write"`
	CacheRead  int64   `json:"cache_read"`
	CostUSD    float64 `json:"cost_usd"`
	Sessions   int     `json:"sessions"`
	// UnpricedTokens had no price, so CostUSD does not count them.
	UnpricedTokens int64 `json:"unpriced_tokens,omitempty"`
	// OwnFigure marks a cost that includes the agent's own figure.
	OwnFigure bool `json:"own_figure,omitempty"`

	lastAt int64
	sids   map[int64]bool
	mixed  bool // more than one agent
}

func (r *UsageRow) add(x usageCell, sid int64, agent string) {
	r.TokensIn += x.in
	r.TokensOut += x.out
	r.CacheWrite += x.cacheWrite
	r.CacheRead += x.cacheRead
	r.CostUSD += x.cost
	r.UnpricedTokens += x.unpriced
	r.lastAt = max(r.lastAt, x.last)
	if x.priced && ownFigureAgents[agent] {
		r.OwnFigure = true
	}
	if len(r.sids) == 0 {
		r.sids = map[int64]bool{}
		r.Agent = agent
	} else if r.Agent != agent {
		r.mixed = true
	}
	r.sids[sid] = true
}

// UsageFilter narrows a usage table. Project is a project's name as the table
// prints it, or its folder; empty is every project.
type UsageFilter struct {
	From    int64
	Project string
	Loc     *time.Location // whose days a day is; nil is the machine's
}

// UsageTable is what was used since From, by one grouping. Rows are the
// dearest first, days in order; Total is over all of them.
type UsageTable struct {
	Rows  []UsageRow
	Total UsageRow
	// RecordsFrom is the earliest turn Caprock holds at all (unix ms), 0 with
	// none: a range that starts before it covers less than it asks for.
	RecordsFrom int64
	// roots are the repositories sessions ran in, for UsageByPRs.
	roots map[string]usageRoot
}

// usageRoot is a repository root: whether the filter keeps it, and whether a
// turn in range ran there.
type usageRoot struct{ kept, used bool }

// usageCell is one session's use of one model, in one quarter of an hour when
// the table is by day.
type usageCell struct {
	in, out, cacheWrite, cacheRead int64
	cost                           float64
	priced                         bool
	unpriced                       int64
	last                           int64
}

// Usage counts tokens and cost since f.From by one grouping, from the same
// turns and under the same names as the Cost screen's totals (Summarize).
//
// One covering range scan of idx_events_turn_agent whatever the grouping: the
// summary's own parts carry no input and cache-write figure per project, and
// no agent per day.
func Usage(ctx context.Context, q Querier, by UsageBy, f UsageFilter) (UsageTable, error) {
	var out UsageTable
	loc := f.Loc
	if loc == nil {
		loc = time.Local
	}
	infos, order, err := readSessionInfos(ctx, q)
	if err != nil {
		return out, err
	}
	keyOf, label, dir := usageProjects(infos, order)

	// A quarter of an hour divides every time zone's day. Any other grouping
	// needs no time at all, and the largest divisor puts every turn in one.
	width := int64(math.MaxInt64)
	if by == UsageByDay {
		width = int64(15 * time.Minute / time.Millisecond)
	}
	rows, err := q.QueryContext(ctx, `
		SELECT sid, COALESCE(model,''), ts / ?,
		       COALESCE(SUM(tokens_in),0), COALESCE(SUM(tokens_out),0),
		       COALESCE(SUM(cache_write),0), COALESCE(SUM(cache_read),0),
		       COALESCE(SUM(cost_usd),0), COUNT(cost_usd),
		       COALESCE(SUM(CASE WHEN cost_usd IS NULL THEN COALESCE(tokens_in,0)+COALESCE(tokens_out,0)
		                         +COALESCE(cache_write,0)+COALESCE(cache_read,0) END),0),
		       MAX(ts)
		FROM events INDEXED BY idx_events_turn_agent
		WHERE kind = 'turn.assistant' AND ts >= ?`+nonInternalEvent+`
		GROUP BY 1, 2, 3`, width, f.From)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	type cell struct {
		sid    int64
		model  string
		bucket int64
		usageCell
	}
	var cells []cell
	seen := map[string]string{} // the project keys in range, and their labels
	for rows.Next() {
		var c cell
		var priced int64
		if err := rows.Scan(&c.sid, &c.model, &c.bucket, &c.in, &c.out, &c.cacheWrite, &c.cacheRead,
			&c.cost, &priced, &c.unpriced, &c.last); err != nil {
			return out, err
		}
		c.priced = priced > 0
		key := keyOf[c.sid]
		seen[key] = label[key]
		cells = append(cells, c)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	labels := DisambiguateLabels(seen)
	kept := func(key string) bool {
		return f.Project == "" || strings.EqualFold(labels[key], f.Project) || strings.EqualFold(label[key], f.Project) || dir[key] == f.Project
	}
	out.roots = map[string]usageRoot{}
	for _, in := range infos {
		if in.root != "" {
			_, used := seen[in.root]
			out.roots[in.root] = usageRoot{kept: kept(in.root), used: used}
		}
	}

	byKey := map[string]*UsageRow{}
	var keys []string
	for _, c := range cells {
		in, known := infos[c.sid]
		agent := "claude" // whose spend a session with no row left is (buildSummary)
		if known {
			agent = in.agentOr
		}
		pkey := keyOf[c.sid]
		project := labels[pkey]
		if !kept(pkey) {
			continue
		}
		if c.in+c.out+c.cacheWrite+c.cacheRead == 0 && c.cost == 0 {
			continue // a turn that recorded nothing is not a row
		}
		key, r := "", UsageRow{}
		switch by {
		case UsageByProject:
			key, r = pkey, UsageRow{Project: project, Dir: dir[pkey]}
		case UsageBySession:
			key, r = fmt.Sprint(c.sid), UsageRow{Project: project, Dir: in.cwd, SessionID: in.id}
		case UsageByAgent:
			key = agent
		case UsageByModel:
			key, r = c.model, UsageRow{Model: c.model}
		case UsageByDay:
			key = time.UnixMilli(c.bucket * width).In(loc).Format("2006-01-02")
			r = UsageRow{Day: key}
		default:
			return out, fmt.Errorf("unknown grouping %q", by)
		}
		row := byKey[key]
		if row == nil {
			row = &r
			byKey[key] = row
			keys = append(keys, key)
		}
		row.add(c.usageCell, c.sid, agent)
		out.Total.add(c.usageCell, c.sid, agent)
	}

	out.Rows = make([]UsageRow, 0, len(keys))
	sort.Strings(keys)
	for _, k := range keys {
		r := byKey[k]
		r.finish(by)
		out.Rows = append(out.Rows, *r)
	}
	out.Total.finish("")
	if by != UsageByDay {
		sort.SliceStable(out.Rows, func(i, j int) bool {
			a, b := out.Rows[i], out.Rows[j]
			if a.CostUSD != b.CostUSD {
				return a.CostUSD > b.CostUSD
			}
			return a.tokens() > b.tokens()
		})
	}
	if by == UsageBySession {
		if err := usageTitles(ctx, q, out.Rows); err != nil {
			return out, err
		}
	}
	var first sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MIN(ts) FROM events INDEXED BY idx_events_turn_agent
		WHERE kind = 'turn.assistant' AND ts > 0`).Scan(&first); err != nil {
		return out, err
	}
	out.RecordsFrom = first.Int64
	return out, nil
}

func (r *UsageRow) tokens() int64 { return r.TokensIn + r.TokensOut + r.CacheWrite + r.CacheRead }

// finish settles what is only known once every turn is in.
func (r *UsageRow) finish(by UsageBy) {
	r.Sessions = len(r.sids)
	if r.mixed || (by != UsageByAgent && by != UsageBySession && by != UsageByProject) {
		r.Agent = ""
	}
}

// usageProjects says which project each session counts under — its
// repository, else its folder — with that project's name and folder, by the
// rule the Cost screen's projects are made by (projectKey).
func usageProjects(infos map[int64]sessionInfo, order []int64) (keyOf map[int64]string, label, dir map[string]string) {
	roots := map[string]bool{}
	for _, in := range infos {
		if in.root != "" {
			roots[in.root] = true
		}
	}
	keyOf, label, dir = map[int64]string{}, map[string]string{}, map[string]string{}
	for _, sid := range order {
		in := infos[sid]
		key := projectKey(in, roots)
		keyOf[sid] = key
		if _, ok := label[key]; ok {
			continue
		}
		label[key], dir[key] = in.label, in.root
		if in.root == "" {
			dir[key] = in.cwd
		}
	}
	return keyOf, label, dir
}

// projectKey is the project a session's spend counts under: its repository,
// else the folder it ran in (the repository's own when that is one), else
// the name it was recorded with.
func projectKey(in sessionInfo, roots map[string]bool) string {
	switch {
	case in.root != "":
		return in.root
	case in.cwd != "" && roots[in.cwd]:
		return in.cwd
	case in.cwd != "":
		return "cwd:" + in.cwd
	}
	return "label:" + in.label
}

// usageTitles names the sessions of a table: the user's own name for one,
// else the agent's title.
func usageTitles(ctx context.Context, q Querier, rows []UsageRow) error {
	res, err := q.QueryContext(ctx, `SELECT session_id, COALESCE(NULLIF(name,''), title) FROM sessions`)
	if err != nil {
		return err
	}
	defer res.Close()
	names := map[string]string{}
	for res.Next() {
		var id, name string
		if err := res.Scan(&id, &name); err != nil {
			return err
		}
		names[id] = name
	}
	for i := range rows {
		rows[i].Title = names[rows[i].SessionID]
	}
	return res.Err()
}

// NoteLine is the one line of a reply to show for a search: the line that
// holds the words, cut to about width runes around them. found is false when
// the reply does not hold them — it was found by the question it answers —
// and the line is then the reply's first.
func NoteLine(text, search string, width int) (line string, found bool) {
	at := -1
	if search = strings.TrimSpace(search); search != "" {
		// ASCII case only, as SQLite's LIKE: the search's own rule.
		at = strings.Index(asciiFold(text), asciiFold(search))
	}
	if at < 0 {
		for _, l := range strings.Split(text, "\n") {
			if l = plainLine(l); l != "" {
				return clipRunes(l, width), false
			}
		}
		return "", false
	}
	start := strings.LastIndexByte(text[:at], '\n') + 1
	end := len(text)
	if i := strings.IndexByte(text[at+len(search):], '\n'); i >= 0 {
		end = at + len(search) + i
	}
	before, hit, after := plainKeep(text[start:at]), plainKeep(text[at:at+len(search)]), plainKeep(text[at+len(search):end])
	before, after = strings.TrimLeft(before, " "), strings.TrimRight(after, " ")
	room := max(0, width-utf8.RuneCountInString(hit))
	b, a := []rune(before), []rune(after)
	// A third of the room goes in front, and what one side leaves the other
	// takes.
	left := min(len(b), max(room/3, room-len(a)))
	right := min(len(a), room-left)
	if left < len(b) {
		before = "…" + strings.TrimLeft(string(b[len(b)-left:]), " ")
	}
	if right < len(a) {
		after = strings.TrimRight(string(a[:right]), " ") + "…"
	}
	return before + hit + after, true
}

// plainKeep makes a piece of a reply safe to print on one line: control
// characters, a terminal's escape among them, become spaces, and runs of
// spaces one.
func plainKeep(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

func plainLine(s string) string { return strings.TrimSpace(plainKeep(s)) }
