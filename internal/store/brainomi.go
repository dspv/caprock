package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf8"
)

// Omi memories in 2nd Brain (migrations 0114 and 0115, ADR-128): internal/omi
// reads them from the user's Omi account; this files each one as a memory
// marked imported_from = 'omi' in the project "Omi", once per Omi id, and
// keeps out the noise internal/omi names and the same memory said twice.

// ImportedFromOmi is brain_nodes.imported_from for an Omi memory.
const ImportedFromOmi = "omi"

// OmiProject is the project every Omi memory is filed under (migration 0115):
// its own space, so a personal note never reads as a code project's memory.
const OmiProject = "Omi"

// Why an Omi memory was read but not kept (brain_omi.skipped). internal/omi
// decides all but OmiSkipDuplicate from the memory alone (omi.Noise).
const (
	// OmiSkipLocked: Omi showed only its first 70 characters.
	OmiSkipLocked = "locked"
	// OmiSkipRemoved: deleted, dismissed or rejected in Omi.
	OmiSkipRemoved = "removed"
	// OmiSkipOutdated: Omi marks it no longer true (invalidated or
	// superseded by a newer memory).
	OmiSkipOutdated = "outdated"
	// OmiSkipActivity: a screen-activity log ("Focused on …"), not a memory.
	OmiSkipActivity = "activity"
	// OmiSkipShort: too short to say anything (omi.Noise has the rule).
	OmiSkipShort = "short"
	// OmiSkipDuplicate: the same text as another Omi memory already kept,
	// once case, accents, punctuation and spacing are ignored.
	OmiSkipDuplicate = "duplicate"
)

// OmiMemory is one memory as Omi gave it, reduced to what is kept.
type OmiMemory struct {
	ID       string // Omi's own id
	Content  string
	Category string
	At       int64 // unix ms: Omi's time for it, 0 when it gave none
	// Noise is why it is not worth keeping (an OmiSkip* reason), "" when it
	// is. A duplicate is found here, not by the caller.
	Noise string
}

// OmiSaved is what filing a page of Omi memories did.
type OmiSaved struct {
	Added     int
	Updated   int
	Unchanged int
	// Deleted counts memories the user deleted in Caprock after an earlier
	// read: they stay deleted.
	Deleted int
	// Skipped counts the memories of the page not kept as noise, Removed
	// those of them that were in 2nd Brain until now (an edit or a mark in
	// Omi made them noise, or the filter is newer than their import) and
	// were taken out.
	Skipped int
	Removed int
	// changed counts rows written for the first time or decided anew, kept
	// or not: a page with none is one seen before.
	changed int
	// Nodes are the ids of the memories added, changed or removed, for the
	// frame that tells open screens.
	Nodes []int64
}

// Seen reports whether the page held nothing new or changed.
func (s OmiSaved) Seen() bool { return s.changed == 0 }

func omiHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// OmiNormHash is the hash two Omi memories share when they say the same
// words: folded as a search folds (case, accents), only the words kept.
// "" for a text with no word.
func OmiNormHash(content string) string {
	var words []string
	eachToken(FoldSearch(content), func(t string) bool {
		words = append(words, t)
		return true
	})
	if len(words) == 0 {
		return ""
	}
	return omiHash(strings.Join(words, " "))
}

// omiTitleSummary is the memory's title — the text's first line, as much as
// a title holds — and its summary, the whole text, kept only when the title
// does not already say all of it.
func omiTitleSummary(content string) (string, string) {
	text := strings.TrimSpace(content)
	first, _, _ := strings.Cut(text, "\n")
	first = strings.Join(strings.Fields(first), " ")
	whole := strings.Join(strings.Fields(text), " ")
	if first == whole && utf8.RuneCountInString(first) <= BrainTitleRunes {
		return first, ""
	}
	return first, text
}

// omiDuplicate reports whether another Omi memory with the same words is
// kept in 2nd Brain.
func omiDuplicate(ctx context.Context, q Querier, id, norm string) (bool, error) {
	if norm == "" {
		return false, nil
	}
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM brain_omi WHERE norm_hash = ? AND omi_id != ? AND node_id IS NOT NULL LIMIT 1`, norm, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// SaveOmiMemories files mems in q's transaction. A new id is kept unless it
// is noise or a duplicate; then only its row is written, with the reason. An
// id read before is updated when its text changed and left alone
// otherwise; one the user deleted in Caprock is not brought back; one kept
// before that is noise now is taken out of 2nd Brain, unless the user pinned
// it; one skipped before whose text no longer is noise is kept.
func SaveOmiMemories(ctx context.Context, q Querier, mems []OmiMemory, now int64) (OmiSaved, error) {
	var res OmiSaved
	for _, m := range mems {
		id := strings.TrimSpace(m.ID)
		content := strings.TrimSpace(m.Content)
		if id == "" {
			continue
		}
		noise := m.Noise
		if content == "" && noise == "" {
			noise = OmiSkipShort
		}
		hash, norm := omiHash(content), OmiNormHash(content)
		var (
			node    sql.NullInt64
			oldHash string
			oldSkip string
			oldNorm string
		)
		err := q.QueryRowContext(ctx, `SELECT node_id, content_hash, skipped, norm_hash FROM brain_omi WHERE omi_id = ?`, id).Scan(&node, &oldHash, &oldSkip, &oldNorm)
		known := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return res, err
		}
		if known && !node.Valid && oldSkip == "" {
			// Deleted by the user in Caprock: a tombstone.
			res.Deleted++
			continue
		}
		pinned := false
		if node.Valid {
			if err := q.QueryRowContext(ctx, `SELECT pinned FROM brain_nodes WHERE id = ?`, node.Int64).Scan(&pinned); errors.Is(err, sql.ErrNoRows) {
				node.Valid = false
			} else if err != nil {
				return res, err
			}
		}
		keepPinned := node.Valid && pinned
		if noise == "" && !keepPinned {
			dup, err := omiDuplicate(ctx, q, id, norm)
			if err != nil {
				return res, err
			}
			if dup {
				noise = OmiSkipDuplicate
			}
		}
		if keepPinned {
			noise = "" // pinned in Caprock: the user chose to keep it
		}

		switch {
		case noise != "":
			if node.Valid {
				if _, err := deleteOmiNode(ctx, q, node.Int64); err != nil {
					return res, err
				}
				res.Removed++
				res.Nodes = append(res.Nodes, node.Int64)
			}
			res.Skipped++
			if !known {
				if _, err := q.ExecContext(ctx, `INSERT INTO brain_omi (omi_id, node_id, category, source_at, content_hash, imported_at, skipped, norm_hash)
					VALUES (?, NULL, ?, ?, ?, ?, ?, ?)`, id, m.Category, m.At, hash, now, noise, norm); err != nil {
					return res, err
				}
				res.changed++
			} else if node.Valid || oldSkip != noise || oldHash != hash || oldNorm != norm {
				if _, err := q.ExecContext(ctx, `UPDATE brain_omi SET node_id = NULL, skipped = ?, content_hash = ?, norm_hash = ?, category = ?, source_at = ? WHERE omi_id = ?`,
					noise, hash, norm, m.Category, m.At, id); err != nil {
					return res, err
				}
				res.changed++
			}
		case !node.Valid:
			// New, or skipped before and worth keeping now.
			title, summary := omiTitleSummary(content)
			n, _, err := InsertBrainNode(ctx, q, BrainNode{
				Kind: BrainFinding, Title: title, Summary: summary,
				Source: BrainSource{Ts: m.At, Project: OmiProject}, ImportedFrom: ImportedFromOmi,
			}, now)
			if err != nil {
				return res, err
			}
			if known {
				_, err = q.ExecContext(ctx, `UPDATE brain_omi SET node_id = ?, skipped = '', content_hash = ?, norm_hash = ?, category = ?, source_at = ? WHERE omi_id = ?`,
					n.ID, hash, norm, m.Category, m.At, id)
			} else {
				_, err = q.ExecContext(ctx, `INSERT INTO brain_omi (omi_id, node_id, category, source_at, content_hash, imported_at, skipped, norm_hash)
					VALUES (?, ?, ?, ?, ?, ?, '', ?)`, id, n.ID, m.Category, m.At, hash, now, norm)
			}
			if err != nil {
				return res, err
			}
			res.Added++
			res.changed++
			res.Nodes = append(res.Nodes, n.ID)
		case oldHash == hash:
			res.Unchanged++
			if oldNorm != norm {
				// Read before migration 0115 kept the folded hash.
				if _, err := q.ExecContext(ctx, `UPDATE brain_omi SET norm_hash = ? WHERE omi_id = ?`, norm, id); err != nil {
					return res, err
				}
			}
		default:
			title, summary := omiTitleSummary(content)
			if _, err := UpdateBrainNode(ctx, q, node.Int64, BrainPatch{Title: &title, Summary: &summary}, now); err != nil {
				return res, err
			}
			if _, err := q.ExecContext(ctx, `UPDATE brain_omi SET content_hash = ?, norm_hash = ?, category = ?, source_at = ? WHERE omi_id = ?`,
				hash, norm, m.Category, m.At, id); err != nil {
				return res, err
			}
			res.Updated++
			res.changed++
			res.Nodes = append(res.Nodes, node.Int64)
		}
	}
	return res, nil
}

// OmiCounts is what Settings → Omi says about the memories read.
type OmiCounts struct {
	// Memories is how many Omi memories 2nd Brain holds.
	Memories int `json:"memories"`
	// Read is how many Omi memories were ever read; Skipped how many of them
	// were not kept as noise, and SkippedBy that count by reason.
	Read      int            `json:"read"`
	Skipped   int            `json:"skipped"`
	SkippedBy map[string]int `json:"skipped_by,omitempty"`
}

// CountOmi counts the Omi memories kept, read and skipped.
func CountOmi(ctx context.Context, q Querier) (OmiCounts, error) {
	var c OmiCounts
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes WHERE imported_from = ?`, ImportedFromOmi).Scan(&c.Memories); err != nil {
		return c, err
	}
	rows, err := q.QueryContext(ctx, `SELECT skipped, COUNT(*) FROM brain_omi GROUP BY skipped`)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var why string
		var n int
		if err := rows.Scan(&why, &n); err != nil {
			return c, err
		}
		c.Read += n
		if why == "" {
			continue
		}
		c.Skipped += n
		if c.SkippedBy == nil {
			c.SkippedBy = map[string]int{}
		}
		c.SkippedBy[why] = n
	}
	return c, rows.Err()
}

// CountOmiMemories is how many Omi memories 2nd Brain holds.
func CountOmiMemories(ctx context.Context, q Querier) (int, error) {
	c, err := CountOmi(ctx, q)
	return c.Memories, err
}

// deleteOmiNode deletes one Omi memory and the tombstone that would pass its
// deletion to the user's other computers, which never had it (ADR-128).
// gone is false when there was no such memory.
func deleteOmiNode(ctx context.Context, q Querier, id int64) (gone bool, err error) {
	var uid string
	if err := q.QueryRowContext(ctx, `SELECT uid FROM brain_nodes WHERE id = ?`, id).Scan(&uid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if err := DeleteBrainNode(ctx, q, id); err != nil {
		if errors.Is(err, ErrBrainNotFound) {
			return false, nil
		}
		return false, err
	}
	if uid != "" {
		if _, err := q.ExecContext(ctx, `DELETE FROM brain_changes WHERE deleted = 1 AND uid = ?`, uid); err != nil {
			return true, err
		}
	}
	return true, nil
}

// deleteImported deletes every memory imported from one source, without
// passing the deletions to the user's other computers: those never had them.
func deleteImported(ctx context.Context, q Querier, from string) (int, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM brain_nodes WHERE imported_from = ?`, from)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	n := 0
	for _, id := range ids {
		gone, err := deleteOmiNode(ctx, q, id)
		if err != nil {
			return n, err
		}
		if gone {
			n++
		}
	}
	return n, nil
}

// DeleteOmiMemories deletes every Omi memory and forgets which Omi ids were
// read, so connecting again reads them anew (ADR-128). DeleteOmiMore does
// the same for conversations and to-dos.
func DeleteOmiMemories(ctx context.Context, q Querier) (int, error) {
	n, err := deleteImported(ctx, q, ImportedFromOmi)
	if err != nil {
		return n, err
	}
	_, err = q.ExecContext(ctx, `DELETE FROM brain_omi`)
	return n, err
}
