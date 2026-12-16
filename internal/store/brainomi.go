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

// Omi memories in 2nd Brain (migration 0114, ADR-128): internal/omi reads
// them from the user's Omi account; this files each one as a memory marked
// imported_from = 'omi', once per Omi id.

// ImportedFromOmi is brain_nodes.imported_from for an Omi memory.
const ImportedFromOmi = "omi"

// OmiMemory is one memory as Omi gave it, reduced to what is kept.
type OmiMemory struct {
	ID       string // Omi's own id
	Content  string
	Category string
	At       int64 // unix ms: Omi's time for it, 0 when it gave none
}

// OmiSaved is what filing a page of Omi memories did.
type OmiSaved struct {
	Added     int
	Updated   int
	Unchanged int
	// Deleted counts memories the user deleted in Caprock after an earlier
	// read: they stay deleted.
	Deleted int
	// Nodes are the ids of the memories added or changed, for the frame
	// that tells open screens.
	Nodes []int64
}

// Seen reports whether the page held nothing new or changed.
func (s OmiSaved) Seen() bool { return s.Added == 0 && s.Updated == 0 }

func omiHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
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

// SaveOmiMemories files mems in q's transaction. An id read before is
// updated when its text changed and left alone otherwise; one the user
// deleted in Caprock is not brought back.
func SaveOmiMemories(ctx context.Context, q Querier, mems []OmiMemory, now int64) (OmiSaved, error) {
	var res OmiSaved
	for _, m := range mems {
		id := strings.TrimSpace(m.ID)
		content := strings.TrimSpace(m.Content)
		if id == "" || content == "" {
			continue
		}
		hash := omiHash(content)
		var (
			node    sql.NullInt64
			oldHash string
		)
		err := q.QueryRowContext(ctx, `SELECT node_id, content_hash FROM brain_omi WHERE omi_id = ?`, id).Scan(&node, &oldHash)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			title, summary := omiTitleSummary(content)
			n, _, err := InsertBrainNode(ctx, q, BrainNode{
				Kind: BrainFinding, Title: title, Summary: summary,
				Source: BrainSource{Ts: m.At}, ImportedFrom: ImportedFromOmi,
			}, now)
			if err != nil {
				return res, err
			}
			if _, err := q.ExecContext(ctx, `INSERT INTO brain_omi (omi_id, node_id, category, source_at, content_hash, imported_at)
				VALUES (?, ?, ?, ?, ?, ?)`, id, n.ID, m.Category, m.At, hash, now); err != nil {
				return res, err
			}
			res.Added++
			res.Nodes = append(res.Nodes, n.ID)
		case err != nil:
			return res, err
		case !node.Valid:
			res.Deleted++
		case oldHash == hash:
			res.Unchanged++
		default:
			title, summary := omiTitleSummary(content)
			if _, err := UpdateBrainNode(ctx, q, node.Int64, BrainPatch{Title: &title, Summary: &summary}, now); err != nil {
				if errors.Is(err, ErrBrainNotFound) {
					res.Deleted++
					continue
				}
				return res, err
			}
			if _, err := q.ExecContext(ctx, `UPDATE brain_omi SET content_hash = ?, category = ?, source_at = ? WHERE omi_id = ?`,
				hash, m.Category, m.At, id); err != nil {
				return res, err
			}
			res.Updated++
			res.Nodes = append(res.Nodes, node.Int64)
		}
	}
	return res, nil
}

// CountOmiMemories is how many Omi memories 2nd Brain holds.
func CountOmiMemories(ctx context.Context, q Querier) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes WHERE imported_from = ?`, ImportedFromOmi).Scan(&n)
	return n, err
}

// DeleteOmiMemories deletes every Omi memory and forgets which Omi ids were
// read, so connecting again reads them anew. Their deletions are not passed
// to the user's other computers: those never had them (ADR-128).
func DeleteOmiMemories(ctx context.Context, q Querier) (int, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, uid FROM brain_nodes WHERE imported_from = ?`, ImportedFromOmi)
	if err != nil {
		return 0, err
	}
	var ids []int64
	var uids []string
	for rows.Next() {
		var id int64
		var uid string
		if err := rows.Scan(&id, &uid); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
		if uid != "" {
			uids = append(uids, uid)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	n := 0
	for _, id := range ids {
		err := DeleteBrainNode(ctx, q, id)
		if errors.Is(err, ErrBrainNotFound) {
			continue
		}
		if err != nil {
			return n, err
		}
		n++
	}
	for _, uid := range uids {
		if _, err := q.ExecContext(ctx, `DELETE FROM brain_changes WHERE deleted = 1 AND uid = ?`, uid); err != nil {
			return n, err
		}
	}
	_, err = q.ExecContext(ctx, `DELETE FROM brain_omi`)
	return n, err
}
