package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/dspv/caprock/internal/redact"
)

// Omi conversations and to-dos (migration 0116, ADR-128 amended 2026-12-18):
// internal/omi reads them once the user switches them on. A conversation is
// filed as a memory of the project "Omi" under the same rules as an Omi
// memory; a to-do is a row of its own, never a memory.

// ImportedFromOmiConversation is brain_nodes.imported_from for an Omi
// conversation. Like every imported memory it is never put into a session by
// itself, never synced and never backed up.
const ImportedFromOmiConversation = "omi_conversation"

// OmiSkipBackground: Omi heard it but it is not the user's own conversation
// (its kind is media or background: a TV, other people nearby).
const OmiSkipBackground = "background"

// OmiConversation is one conversation as Omi gave it, reduced to what is kept.
type OmiConversation struct {
	ID         string
	Title      string
	Overview   string // Omi's summary of it, not what was said
	Category   string
	StartedAt  int64 // unix ms, 0 when Omi gave none
	FinishedAt int64
	// Noise is why it is not worth keeping (an OmiSkip* reason), "" when it
	// is. A duplicate is found here, not by the caller.
	Noise string
}

// omiConvRow is what is kept of a conversation read before.
type omiConvRow struct {
	known  bool
	node   sql.NullInt64
	hash   string
	skip   string
	pinned bool
}

func readOmiConv(ctx context.Context, q Querier, id string) (omiConvRow, error) {
	var r omiConvRow
	err := q.QueryRowContext(ctx, `SELECT c.node_id, c.content_hash, c.skipped, COALESCE(n.pinned, 0)
		FROM brain_omi_conversations c LEFT JOIN brain_nodes n ON n.id = c.node_id WHERE c.conv_id = ?`, id).
		Scan(&r.node, &r.hash, &r.skip, &r.pinned)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	r.known = err == nil
	return r, err
}

// SaveOmiConversations files convs in q's transaction, as SaveOmiMemories
// does memories: each once per Omi id; a skipped one is a row with its
// reason; one whose title or summary changed is updated; one deleted in
// Caprock stays deleted; one kept that is noise now is taken out unless
// pinned. The memory carries the conversation's own time, so a first read
// does not put years of them above what the user made today.
func SaveOmiConversations(ctx context.Context, q Querier, convs []OmiConversation, now int64) (OmiSaved, error) {
	var res OmiSaved
	for _, c := range convs {
		id := strings.TrimSpace(c.ID)
		if id == "" {
			continue
		}
		title, _ := redact.Text(strings.Join(strings.Fields(c.Title), " "))
		overview, _ := redact.Text(strings.TrimSpace(c.Overview))
		if title == "" {
			title, _ = omiTitleSummary(overview)
		}
		hash, norm := omiHash(title+"\n"+overview), OmiNormHash(title+"\n"+overview)
		was, err := readOmiConv(ctx, q, id)
		if err != nil {
			return res, err
		}
		if was.known && !was.node.Valid && was.skip == "" {
			res.Deleted++
			continue
		}
		noise := c.Noise
		if NormTitle(title) == "" && noise == "" {
			noise = OmiSkipShort
		}
		if was.node.Valid && was.pinned {
			noise = ""
			if NormTitle(title) == "" {
				res.Unchanged++
				continue
			}
		} else if noise == "" {
			var one int
			err := q.QueryRowContext(ctx, `SELECT 1 FROM brain_omi_conversations WHERE norm_hash = ? AND conv_id != ? AND node_id IS NOT NULL LIMIT 1`, norm, id).Scan(&one)
			if err == nil {
				noise = OmiSkipDuplicate
			} else if !errors.Is(err, sql.ErrNoRows) {
				return res, err
			}
		}
		if was.known && was.hash == hash && was.skip == noise {
			if noise != "" {
				res.Skipped++
			} else {
				res.Unchanged++
			}
			continue
		}
		node := was.node
		switch {
		case noise != "":
			if node.Valid {
				if _, err := deleteOmiNode(ctx, q, node.Int64); err != nil {
					return res, err
				}
				res.Removed++
				res.Nodes = append(res.Nodes, node.Int64)
				node = sql.NullInt64{}
			}
			res.Skipped++
			title, overview = "", "" // what is not kept is not stored either
		case !node.Valid:
			at := c.StartedAt
			if at <= 0 || at > now {
				at = now
			}
			n, _, err := InsertBrainNode(ctx, q, BrainNode{Kind: BrainFinding, Title: title, Summary: overview,
				Source: BrainSource{Ts: c.StartedAt, Project: OmiProject}, ImportedFrom: ImportedFromOmiConversation}, at)
			if err != nil {
				return res, err
			}
			node = sql.NullInt64{Int64: n.ID, Valid: true}
			res.Added++
			res.Nodes = append(res.Nodes, n.ID)
		default:
			if _, err := UpdateBrainNode(ctx, q, node.Int64, BrainPatch{Title: &title, Summary: &overview}, now); err != nil {
				return res, err
			}
			res.Updated++
			res.Nodes = append(res.Nodes, node.Int64)
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO brain_omi_conversations
			(conv_id, node_id, title, overview, category, started_at, finished_at, content_hash, norm_hash, skipped, imported_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (conv_id) DO UPDATE SET node_id = excluded.node_id, title = excluded.title, overview = excluded.overview,
				category = excluded.category, started_at = excluded.started_at, finished_at = excluded.finished_at,
				content_hash = excluded.content_hash, norm_hash = excluded.norm_hash, skipped = excluded.skipped`,
			id, node, title, overview, c.Category, c.StartedAt, c.FinishedAt, hash, norm, noise, now); err != nil {
			return res, err
		}
		res.changed++
	}
	return res, nil
}

// DropOmiConversations takes out the conversations the user deleted in Omi,
// unless pinned in Caprock. It returns the memories that went.
func DropOmiConversations(ctx context.Context, q Querier, ids []string) ([]int64, error) {
	var gone []int64
	for _, id := range ids {
		was, err := readOmiConv(ctx, q, id)
		if err != nil {
			return gone, err
		}
		if !was.known || !was.node.Valid || was.pinned {
			continue
		}
		if _, err := deleteOmiNode(ctx, q, was.node.Int64); err != nil {
			return gone, err
		}
		if _, err := q.ExecContext(ctx, `UPDATE brain_omi_conversations SET node_id = NULL, title = '', overview = '', skipped = ? WHERE conv_id = ?`, OmiSkipRemoved, id); err != nil {
			return gone, err
		}
		gone = append(gone, was.node.Int64)
	}
	return gone, nil
}

// OmiConversationInfo is one kept conversation, with its whole summary.
type OmiConversationInfo struct {
	ConvID     string
	Title      string
	Overview   string
	Category   string
	StartedAt  int64
	FinishedAt int64
}

// OmiConversationOf is the conversation a memory came from;
// ErrBrainNotFound when the memory is not one.
func OmiConversationOf(ctx context.Context, q Querier, node int64) (OmiConversationInfo, error) {
	var c OmiConversationInfo
	err := q.QueryRowContext(ctx, `SELECT conv_id, title, overview, category, started_at, finished_at FROM brain_omi_conversations WHERE node_id = ?`, node).
		Scan(&c.ConvID, &c.Title, &c.Overview, &c.Category, &c.StartedAt, &c.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrBrainNotFound
	}
	return c, err
}

// OmiTask is one Omi to-do.
type OmiTask struct {
	ID          int64  `json:"id"`
	OmiID       string `json:"-"`
	Description string `json:"description"`
	Completed   bool   `json:"completed"`
	CreatedAt   int64  `json:"created_at,omitempty"`
	DueAt       int64  `json:"due_at,omitempty"`
	CompletedAt int64  `json:"completed_at,omitempty"`
	// Deleted is Omi's tombstone for it, on the way in only.
	Deleted bool `json:"-"`
	// Issue is the GitHub issue the user made from it.
	Issue *OmiTaskIssue `json:"issue,omitempty"`
}

// OmiTaskIssue is a GitHub issue made from a to-do.
type OmiTaskIssue struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	URL    string `json:"url"`
}

// SaveOmiTasks files to-dos as Omi has them now, and deletes those Omi says
// were deleted. full, when not 0, marks them as listed by that full read.
// It returns how many were new or changed.
func SaveOmiTasks(ctx context.Context, q Querier, tasks []OmiTask, full int64) (int, error) {
	changed := 0
	count := func(res sql.Result, err error) error {
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		changed += int(n)
		return err
	}
	for _, t := range tasks {
		id := strings.TrimSpace(t.OmiID)
		text, _ := redact.Text(strings.TrimSpace(t.Description))
		norm := OmiNormHash(text)
		if id == "" {
			continue
		}
		if t.Deleted || norm == "" {
			if err := count(q.ExecContext(ctx, `DELETE FROM omi_tasks WHERE omi_id = ?`, id)); err != nil {
				return changed, err
			}
			continue
		}
		if err := count(q.ExecContext(ctx, `INSERT INTO omi_tasks (omi_id, description, completed, created_at, due_at, completed_at, norm_hash)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (omi_id) DO UPDATE SET description = excluded.description, completed = excluded.completed, created_at = excluded.created_at,
				due_at = excluded.due_at, completed_at = excluded.completed_at, norm_hash = excluded.norm_hash
			WHERE description != excluded.description OR completed != excluded.completed OR due_at != excluded.due_at OR completed_at != excluded.completed_at`,
			id, text, t.Completed, t.CreatedAt, t.DueAt, t.CompletedAt, norm)); err != nil {
			return changed, err
		}
		if full != 0 {
			if _, err := q.ExecContext(ctx, `UPDATE omi_tasks SET seen_at = ? WHERE omi_id = ?`, full, id); err != nil {
				return changed, err
			}
		}
	}
	return changed, nil
}

// DropUnseenOmiTasks deletes the to-dos the full read `full` did not list:
// Omi leaves no trace of one deleted for good.
func DropUnseenOmiTasks(ctx context.Context, q Querier, full int64) (int, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM omi_tasks WHERE seen_at != ?`, full)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

const omiTaskCols = `id, omi_id, description, completed, created_at, due_at, completed_at, norm_hash, issue_repo, issue_number, issue_url`

func scanOmiTask(sc interface{ Scan(...any) error }) (OmiTask, string, error) {
	var t OmiTask
	var norm string
	var is OmiTaskIssue
	err := sc.Scan(&t.ID, &t.OmiID, &t.Description, &t.Completed, &t.CreatedAt, &t.DueAt, &t.CompletedAt, &norm, &is.Repo, &is.Number, &is.URL)
	if is.URL != "" {
		t.Issue = &is
	}
	return t, norm, err
}

// ListOmiTasks returns the to-dos, open ones first, newest first. Omi often
// hears the same one twice: of open ones with the same words, the oldest is
// listed.
func ListOmiTasks(ctx context.Context, q Querier) ([]OmiTask, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+omiTaskCols+` FROM omi_tasks ORDER BY completed, created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var open, done []OmiTask
	said := map[string]bool{}
	for rows.Next() {
		t, norm, err := scanOmiTask(rows)
		if err != nil {
			return nil, err
		}
		switch {
		case t.Completed:
			done = append(done, t)
		case said[norm] && t.Issue == nil:
		default:
			said[norm] = true
			open = append(open, t)
		}
	}
	out := make([]OmiTask, 0, len(open)+len(done))
	for i := len(open) - 1; i >= 0; i-- {
		out = append(out, open[i])
	}
	for i := len(done) - 1; i >= 0; i-- {
		out = append(out, done[i])
	}
	return out, rows.Err()
}

// ErrOmiTaskNotFound is an id no to-do has.
var ErrOmiTaskNotFound = errors.New("no such to-do")

// GetOmiTask returns one to-do; ErrOmiTaskNotFound when unknown.
func GetOmiTask(ctx context.Context, q Querier, id int64) (OmiTask, error) {
	t, _, err := scanOmiTask(q.QueryRowContext(ctx, `SELECT `+omiTaskCols+` FROM omi_tasks WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return OmiTask{}, ErrOmiTaskNotFound
	}
	return t, err
}

// SetOmiTaskIssue remembers the GitHub issue made from a to-do.
func SetOmiTaskIssue(ctx context.Context, q Querier, id int64, is OmiTaskIssue) error {
	_, err := q.ExecContext(ctx, `UPDATE omi_tasks SET issue_repo = ?, issue_number = ?, issue_url = ? WHERE id = ?`, is.Repo, is.Number, is.URL, id)
	return err
}

// OmiMoreCounts is what Settings → Omi says of conversations and to-dos.
type OmiMoreCounts struct {
	Conversations int            `json:"conversations"`
	Read          int            `json:"read"`
	Skipped       int            `json:"skipped"`
	SkippedBy     map[string]int `json:"skipped_by,omitempty"`
	TasksOpen     int            `json:"tasks_open"`
	TasksDone     int            `json:"tasks_done"`
}

// CountOmiMore counts them.
func CountOmiMore(ctx context.Context, q Querier) (OmiMoreCounts, error) {
	var c OmiMoreCounts
	rows, err := q.QueryContext(ctx, `SELECT skipped, COUNT(*), COUNT(node_id) FROM brain_omi_conversations GROUP BY skipped`)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var why string
		var n, kept int
		if err := rows.Scan(&why, &n, &kept); err != nil {
			return c, err
		}
		c.Read += n
		c.Conversations += kept
		if why != "" {
			c.Skipped += n
			if c.SkippedBy == nil {
				c.SkippedBy = map[string]int{}
			}
			c.SkippedBy[why] = n
		}
	}
	if err := rows.Err(); err != nil {
		return c, err
	}
	tasks, err := ListOmiTasks(ctx, q)
	for _, t := range tasks {
		if t.Completed {
			c.TasksDone++
		} else {
			c.TasksOpen++
		}
	}
	return c, err
}

// DeleteOmiMore deletes every Omi conversation and to-do and forgets which
// were read.
func DeleteOmiMore(ctx context.Context, q Querier) (int, error) {
	n, err := deleteImported(ctx, q, ImportedFromOmiConversation)
	if err != nil {
		return n, err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM brain_omi_conversations`); err != nil {
		return n, err
	}
	_, err = q.ExecContext(ctx, `DELETE FROM omi_tasks`)
	return n, err
}
