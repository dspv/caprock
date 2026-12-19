package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/dspv/caprock/internal/redact"
)

// Memories from a wearable's export file (migration 0117): internal/wearimport
// reads the file the user picked. They follow the rules Omi's do (brainomi.go):
// a project of their own, never put into a session by themselves, never synced
// or backed up. Pocket's recordings are filed the same way, read from the
// user's Pocket account by internal/pocket rather than from a file.

// The sources read; each is its memories' imported_from.
const (
	ImportedFromLimitless = "limitless"
	ImportedFromBee       = "bee"
	ImportedFromPocket    = "pocket"
)

// ImportProjects names the 2nd Brain project each source is filed under.
var ImportProjects = map[string]string{ImportedFromLimitless: "Limitless", ImportedFromBee: "Bee", ImportedFromPocket: "Pocket"}

// ImportItem is one conversation's summary, or one fact, of an export.
type ImportItem struct {
	ID    string // the export's own, stable from one export to the next
	Title string
	Body  string // the whole summary; "" when the title says it all
	At    int64  // unix ms, 0 when the export gives none
	Noise string // why it is not worth keeping (an OmiSkip* reason), or ""
}

// ImportSaved is what one file did.
type ImportSaved struct {
	Added     int `json:"added"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	// Deleted were deleted in Caprock after an earlier import, and stay so.
	Deleted int `json:"deleted"`
	Skipped int `json:"skipped"`
}

// SaveImportItems files items of one source in q's transaction. An item read
// before is updated when it changed; one kept is not taken out by a later file.
func SaveImportItems(ctx context.Context, q Querier, source string, items []ImportItem, now int64) (ImportSaved, error) {
	var res ImportSaved
	project, ok := ImportProjects[source]
	if !ok {
		return res, errors.New("unknown import source " + source)
	}
	for _, it := range items {
		title, _ := redact.Text(strings.Join(strings.Fields(it.Title), " "))
		body, _ := redact.Text(strings.TrimSpace(it.Body))
		hash, norm := omiHash(title+"\n"+body), OmiNormHash(title+"\n"+body)
		var node sql.NullInt64
		var oldHash, oldSkip string
		err := q.QueryRowContext(ctx, `SELECT node_id, content_hash, skipped FROM brain_imports WHERE source = ? AND item_id = ?`, source, it.ID).Scan(&node, &oldHash, &oldSkip)
		known := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return res, err
		}
		if known && !node.Valid && oldSkip == "" {
			res.Deleted++
			continue
		}
		noise := it.Noise
		if NormTitle(title) == "" {
			noise = OmiSkipShort
		}
		if noise == "" && !node.Valid {
			var one int
			err := q.QueryRowContext(ctx, `SELECT 1 FROM brain_imports WHERE source = ? AND norm_hash = ? AND item_id != ? AND node_id IS NOT NULL LIMIT 1`, source, norm, it.ID).Scan(&one)
			if err == nil {
				noise = OmiSkipDuplicate
			} else if !errors.Is(err, sql.ErrNoRows) {
				return res, err
			}
		}
		switch {
		case node.Valid && (noise != "" || oldHash == hash):
			res.Unchanged++
			continue
		case noise != "":
			res.Skipped++
			body = ""
		case node.Valid:
			if _, err := UpdateBrainNode(ctx, q, node.Int64, BrainPatch{Title: &title, Summary: &body}, now); err != nil {
				return res, err
			}
			res.Updated++
		default:
			at := it.At
			if at <= 0 || at > now {
				at = now
			}
			n, _, err := InsertBrainNode(ctx, q, BrainNode{Kind: BrainFinding, Title: title, Summary: body,
				Source: BrainSource{Ts: it.At, Project: project}, ImportedFrom: source}, at)
			if err != nil {
				return res, err
			}
			node = sql.NullInt64{Int64: n.ID, Valid: true}
			res.Added++
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO brain_imports (source, item_id, node_id, body, content_hash, norm_hash, skipped, imported_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (source, item_id) DO UPDATE SET node_id = excluded.node_id, body = excluded.body, content_hash = excluded.content_hash,
				norm_hash = excluded.norm_hash, skipped = excluded.skipped`, source, it.ID, node, body, hash, norm, noise, now); err != nil {
			return res, err
		}
	}
	return res, nil
}

// ImportBody is the whole summary behind an imported memory, "" for any other.
func ImportBody(ctx context.Context, q Querier, node int64) (string, error) {
	var body string
	err := q.QueryRowContext(ctx, `SELECT body FROM brain_imports WHERE node_id = ?`, node).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return body, err
}

// CountImports counts the memories held of each source that has any.
func CountImports(ctx context.Context, q Querier) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT source, COUNT(node_id) FROM brain_imports GROUP BY source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var source string
		var n int
		if err := rows.Scan(&source, &n); err != nil {
			return nil, err
		}
		out[source] = n
	}
	return out, rows.Err()
}

// DeleteImports deletes every memory of one source and forgets what was read.
func DeleteImports(ctx context.Context, q Querier, source string) (int, error) {
	if _, ok := ImportProjects[source]; !ok {
		return 0, nil
	}
	n, err := deleteImported(ctx, q, source)
	if err != nil {
		return n, err
	}
	_, err = q.ExecContext(ctx, `DELETE FROM brain_imports WHERE source = ?`, source)
	return n, err
}

// ImportCounts is what one source holds: memories kept, items ever read, and
// how many of those were skipped as noise, by reason.
type ImportCounts struct {
	Memories  int
	Read      int
	Skipped   int
	SkippedBy map[string]int
}

// CountImportSource counts what one source holds and skipped.
func CountImportSource(ctx context.Context, q Querier, source string) (ImportCounts, error) {
	c := ImportCounts{SkippedBy: map[string]int{}}
	rows, err := q.QueryContext(ctx, `SELECT skipped, COUNT(*), COUNT(node_id) FROM brain_imports WHERE source = ? GROUP BY skipped`, source)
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
		c.Memories += kept
		if why != "" {
			c.Skipped += n
			c.SkippedBy[why] += n
		}
	}
	return c, rows.Err()
}
