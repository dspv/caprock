package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

// Neighbours (ADR-123): live agent sessions in one checkout, whatever
// agent, subscription or config directory each runs on, told about each
// other and able to leave each other short messages through Caprock (and,
// since issue #1267, a session in another checkout on the computer). The
// grouping is the same-checkout overlap's (CheckoutOf); this file holds the
// messages (migration 0108) and the reads the hooks need.

// NeighbourMessageMax is the most a message may say, in bytes.
const NeighbourMessageMax = 2 << 10

// NeighbourKeepMs is how long a message is kept after it was sent: a
// coordination note, not history.
const NeighbourKeepMs = 24 * 60 * 60 * 1000

// Ways a neighbour message reached its recipient.
const (
	NeighbourViaHook  = "hook"  // additionalContext at one of its hooks
	NeighbourViaTyped = "typed" // typed into a session Caprock started, at its prompt
	NeighbourViaInbox = "inbox" // read with the MCP tool inbox
	// NeighbourViaComputer is the sender's copy of a message handed to
	// another of the user's computers, which delivers it there.
	NeighbourViaComputer = "computer"
)

// NeighbourMessage is one row of neighbour_messages.
type NeighbourMessage struct {
	ID int64 `json:"id"`
	Ts int64 `json:"ts"`
	// Checkout is the sender's checkout, or "" for a message to a session
	// in another checkout (issue #1267): no checkout's note.
	Checkout     string `json:"checkout"`
	From         string `json:"from"`
	To           string `json:"to"`
	Text         string `json:"text"`
	DeliveredAt  int64  `json:"delivered_at"`
	DeliveredVia string `json:"delivered_via,omitempty"`
}

const neighbourCols = `id, ts, checkout, from_session, to_session, text, delivered_at, delivered_via`

func scanNeighbourMessages(rows *sql.Rows) ([]NeighbourMessage, error) {
	defer func() { _ = rows.Close() }()
	out := []NeighbourMessage{}
	for rows.Next() {
		var m NeighbourMessage
		if err := rows.Scan(&m.ID, &m.Ts, &m.Checkout, &m.From, &m.To, &m.Text, &m.DeliveredAt, &m.DeliveredVia); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddNeighbourMessage stores a message from one session to another and
// returns it with its id. The text is cut to NeighbourMessageMax.
func AddNeighbourMessage(ctx context.Context, q Querier, m NeighbourMessage) (NeighbourMessage, error) {
	m.Text = ClipBytes(strings.TrimSpace(m.Text), NeighbourMessageMax)
	res, err := q.ExecContext(ctx, `INSERT INTO neighbour_messages (ts, checkout, from_session, to_session, text) VALUES (?, ?, ?, ?, ?)`,
		m.Ts, m.Checkout, m.From, m.To, m.Text)
	if err != nil {
		return m, err
	}
	m.ID, err = res.LastInsertId()
	m.DeliveredAt, m.DeliveredVia = 0, ""
	return m, err
}

// PendingNeighbourMessages is what waits for a session, oldest first.
func PendingNeighbourMessages(ctx context.Context, q Querier, to string) ([]NeighbourMessage, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+neighbourCols+` FROM neighbour_messages
		WHERE to_session = ? AND delivered_at = 0 ORDER BY id`, to)
	if err != nil {
		return nil, err
	}
	return scanNeighbourMessages(rows)
}

// PendingNeighbourCounts is how many messages wait for each session: the
// daemon's fast path keeps it in memory, so a tool call with nothing waiting
// asks the database nothing.
func PendingNeighbourCounts(ctx context.Context, q Querier) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT to_session, COUNT(*) FROM neighbour_messages WHERE delivered_at = 0 GROUP BY to_session`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// MarkNeighbourDelivered records messages as delivered at ts by via. Only
// ones still waiting change, and the count of those is returned, so two
// hooks racing deliver each message once.
func MarkNeighbourDelivered(ctx context.Context, q Querier, ids []int64, ts int64, via string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	args := []any{ts, via}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := q.ExecContext(ctx, `UPDATE neighbour_messages SET delivered_at = ?, delivered_via = ?
		WHERE delivered_at = 0 AND id IN (?`+strings.Repeat(",?", len(ids)-1)+`)`, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// NeighbourMessagesOf is every kept message a session sent or received,
// oldest first: its chat's system rows.
func NeighbourMessagesOf(ctx context.Context, q Querier, session string) ([]NeighbourMessage, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+neighbourCols+` FROM neighbour_messages WHERE to_session = ?
		UNION SELECT `+neighbourCols+` FROM neighbour_messages WHERE from_session = ? ORDER BY id`, session, session)
	if err != nil {
		return nil, err
	}
	return scanNeighbourMessages(rows)
}

// NeighbourNotes is a checkout's kept messages since sinceMs, newest first,
// at most limit; with query, only those whose text holds every word of it
// (case folded). These are the coordination notes the MCP tool neighbours
// returns: who said they work on what.
func NeighbourNotes(ctx context.Context, q Querier, checkout string, sinceMs int64, query string, limit int) ([]NeighbourMessage, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := q.QueryContext(ctx, `SELECT `+neighbourCols+` FROM neighbour_messages
		WHERE checkout = ? AND ts >= ? ORDER BY ts DESC, id DESC LIMIT 200`, checkout, sinceMs)
	if err != nil {
		return nil, err
	}
	all, err := scanNeighbourMessages(rows)
	if err != nil {
		return nil, err
	}
	out := []NeighbourMessage{}
	for _, m := range all {
		if NoteHolds(m.Text, query) {
			out = append(out, m)
		}
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// NoteHolds says whether a note's text holds every word of query, case
// folded; any text holds an empty query.
func NoteHolds(text, query string) bool {
	text = strings.ToLower(text)
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// PruneNeighbourMessages deletes the messages sent before beforeMs, and
// those whose two sessions have both ended (or are gone). A message to or
// from a local process (ProcessPrefix) goes by age alone: a process is no
// session, and one that polls its inbox now and then must still find what
// a session left before it ended.
func PruneNeighbourMessages(ctx context.Context, q Querier, beforeMs int64) (int64, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM neighbour_messages WHERE ts < ?
		OR (substr(from_session, 1, 8) != 'process:' AND substr(to_session, 1, 8) != 'process:'
		AND NOT EXISTS (SELECT 1 FROM sessions s WHERE s.session_id = from_session AND s.status != 'ended')
		AND NOT EXISTS (SELECT 1 FROM sessions s WHERE s.session_id = to_session AND s.status != 'ended'))`, beforeMs)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ProcessPrefix starts the from_session or to_session of a message from or
// to a local process that is not an agent session (ADR-123, amended
// 2026-12-13): "process:" and its name in lower case. No agent's session id
// starts so.
const ProcessPrefix = "process:"

// ProcessKeepMs is how long a process stays one a session can address after
// its last post.
const ProcessKeepMs = 7 * 24 * 60 * 60 * 1000

// NeighbourProcess is one row of neighbour_processes: a name a local
// process posted under, and when last.
type NeighbourProcess struct {
	Key        string // the name, lower case
	Name       string // as it last posted it
	LastPosted int64
}

// TouchNeighbourProcess records that the process named name posted at ts.
func TouchNeighbourProcess(ctx context.Context, q Querier, name string, ts int64) error {
	_, err := q.ExecContext(ctx, `INSERT INTO neighbour_processes (name_key, name, last_posted) VALUES (?, ?, ?)
		ON CONFLICT(name_key) DO UPDATE SET name = excluded.name, last_posted = MAX(last_posted, excluded.last_posted)`,
		strings.ToLower(name), name, ts)
	return err
}

// NeighbourProcesses is every process that posted at or after sinceMs, by
// name.
func NeighbourProcesses(ctx context.Context, q Querier, sinceMs int64) ([]NeighbourProcess, error) {
	rows, err := q.QueryContext(ctx, `SELECT name_key, name, last_posted FROM neighbour_processes WHERE last_posted >= ? ORDER BY name_key`, sinceMs)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []NeighbourProcess{}
	for rows.Next() {
		var p NeighbourProcess
		if err := rows.Scan(&p.Key, &p.Name, &p.LastPosted); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// NeighbourProcessName is the name a process with this key last posted
// under; "" when none is kept.
func NeighbourProcessName(ctx context.Context, q Querier, key string) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, `SELECT name FROM neighbour_processes WHERE name_key = ?`, key).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// PruneNeighbourProcesses forgets the processes that last posted before
// beforeMs.
func PruneNeighbourProcesses(ctx context.Context, q Querier, beforeMs int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM neighbour_processes WHERE last_posted < ?`, beforeMs)
	return err
}

// ProcessNotes is the kept messages local processes sent at or after
// sinceMs, newest first, at most 200: who is behind the processes a view
// lists.
func ProcessNotes(ctx context.Context, q Querier, sinceMs int64) ([]NeighbourMessage, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+neighbourCols+` FROM neighbour_messages
		WHERE from_session >= 'process:' AND from_session < 'process;' AND ts >= ? ORDER BY ts DESC, id DESC LIMIT 200`, sinceMs)
	if err != nil {
		return nil, err
	}
	return scanNeighbourMessages(rows)
}

// NeighbourEdit is a file a session edited, and when last.
type NeighbourEdit struct {
	SessionID string
	Path      string
	At        int64
}

// RecentEdits is what each of ids edited at or after sinceMs (session_files:
// Edit, Write, MultiEdit and NotebookEdit paths), newest first per session,
// paths normalized the way CheckoutOf normalizes a folder.
func RecentEdits(ctx context.Context, q Querier, ids []string, sinceMs int64) (map[string][]NeighbourEdit, error) {
	out := map[string][]NeighbourEdit{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(ids)+1)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, sinceMs)
	rows, err := q.QueryContext(ctx, `SELECT session_id, path, last_ts FROM session_files
		WHERE session_id IN (?`+strings.Repeat(",?", len(ids)-1)+`) AND last_ts >= ?`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var e NeighbourEdit
		if err := rows.Scan(&e.SessionID, &e.Path, &e.At); err != nil {
			return nil, err
		}
		if e.Path = normalizeCwd(e.Path); e.Path == "" {
			continue
		}
		out[e.SessionID] = append(out[e.SessionID], e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, es := range out {
		sort.Slice(es, func(i, j int) bool {
			if es[i].At != es[j].At {
				return es[i].At > es[j].At
			}
			return es[i].Path < es[j].Path
		})
	}
	return out, nil
}

// ClipBytes cuts s to at most n bytes on a rune boundary.
func ClipBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// NormalizePath is a file path as RecentEdits and CheckoutOf write it.
func NormalizePath(p string) string { return normalizeCwd(p) }

// LatestTypedPrompt is the newest prompt a person typed into a session's
// main thread, "" when none: a notice Claude Code wrote into the turn, or a
// block it injected, is skipped (BrainRecallTyped). Reads the session's
// newest few user turns through idx_events_user_turn.
func LatestTypedPrompt(ctx context.Context, q Querier, id string) (string, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT COALESCE(json_extract(`+ZPayload+`,'$.prompt'), json_extract(`+ZPayload+`,'$.text'), '')
		FROM events INDEXED BY idx_events_user_turn WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND kind = 'turn.user'
		  AND COALESCE(agent_id, '') = ''
		ORDER BY ts DESC, id DESC LIMIT 6`, id)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return "", err
		}
		if t := strings.TrimSpace(BrainRecallTyped(p)); t != "" && !strings.HasPrefix(t, "/") {
			return t, nil
		}
	}
	return "", rows.Err()
}
