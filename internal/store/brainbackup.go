package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// 2nd Brain's cloud backup (ADR-119) reads the brain out as a BrainSnapshot and
// writes one back in. What it holds is what the user's brain is: every
// memory and entity, and the edges between them. What it leaves out:
//
//   - Notes imported from an Obsidian vault (vault_id set) and the vault
//     tables. The vault is a folder of the user's own files, which is the
//     copy of record; a backup of it would be a second, stale one, and its
//     paths name this computer's disk. Re-adding the vault on the other
//     computer reads it again.
//   - brain_runs, brain_gaps and brain_injections: what the reads cost and
//     what was injected where, this computer's bookkeeping about its own
//     sessions, not memories.
//   - Sessions, prose and events: never. A memory keeps the session id and
//     timestamp it came from, which on another computer point at nothing
//     and are shown as a date.

// BrainSnapshotFormat is the version of the BrainSnapshot shape. A reader
// refuses a newer one rather than guess at it.
const BrainSnapshotFormat = 1

// BrainSnapshot is the brain as a backup carries it.
type BrainSnapshot struct {
	Format    int   `json:"format"`
	CreatedAt int64 `json:"created_at"` // unix ms
	// Brain is the 2nd Brain id of the computer the snapshot was taken on
	// (meta brain_sync_id, ADR-118), empty before it had one. A restore on
	// another computer files that computer's own memories under it.
	Brain string              `json:"brain,omitempty"`
	Nodes []BrainSnapshotNode `json:"nodes"`
	Edges []BrainEdge         `json:"edges"`
}

// BrainSnapshotNode is one node: its own columns, without the derived search
// document, the run that made it or a vault.
type BrainSnapshotNode struct {
	ID int64 `json:"id"`
	// UID and Origin are the node's id on every computer and the 2nd Brain
	// id of the computer it came from ('' for the one the snapshot was
	// taken on), as ADR-118 keeps them; a restore keeps both, so a restored
	// memory is the same memory to every linked computer.
	UID        string   `json:"uid,omitempty"`
	Origin     string   `json:"origin,omitempty"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Summary    string   `json:"summary,omitempty"`
	SessionID  string   `json:"session_id,omitempty"`
	EventID    int64    `json:"event_id,omitempty"`
	SourceTs   int64    `json:"source_ts,omitempty"`
	Project    string   `json:"project,omitempty"`
	Manual     bool     `json:"manual,omitempty"`
	Pinned     bool     `json:"pinned,omitempty"`
	CreatedAt  int64    `json:"created_at"`
	UpdatedAt  int64    `json:"updated_at"`
	Keywords   []string `json:"keywords,omitempty"`
	EntityType string   `json:"entity_type,omitempty"`
}

// brainBackupNodes is the nodes a backup holds: everything not imported from
// a vault or from a service outside Caprock (Omi, ADR-128).
const brainBackupNodes = `vault_id IS NULL AND kind != 'note' AND imported_from = ''`

// SnapshotBrain reads the brain for a backup, nodes and edges in id order, so
// the same brain exports to the same bytes.
func SnapshotBrain(ctx context.Context, q Querier, now int64) (BrainSnapshot, error) {
	out := BrainSnapshot{Format: BrainSnapshotFormat, CreatedAt: now, Nodes: []BrainSnapshotNode{}, Edges: []BrainEdge{}}
	var brain string
	if err := q.QueryRowContext(ctx, `SELECT v FROM meta WHERE k = ?`, MetaBrainSyncID).Scan(&brain); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	out.Brain = brain
	rows, err := q.QueryContext(ctx, `SELECT id, uid, origin, kind, title, summary, session_id, COALESCE(event_id, 0), source_ts, project,
		manual, pinned, created_at, updated_at, keywords, entity_type
		FROM brain_nodes WHERE `+brainBackupNodes+` ORDER BY id`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var n BrainSnapshotNode
		var kw BrainKeywords
		if err := rows.Scan(&n.ID, &n.UID, &n.Origin, &n.Kind, &n.Title, &n.Summary, &n.SessionID, &n.EventID, &n.SourceTs, &n.Project,
			&n.Manual, &n.Pinned, &n.CreatedAt, &n.UpdatedAt, &kw, &n.EntityType); err != nil {
			rows.Close()
			return out, err
		}
		n.Keywords = kw
		out.Nodes = append(out.Nodes, n)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	erows, err := q.QueryContext(ctx, `SELECT e.src, e.dst, e.kind, e.weight FROM brain_edges e
		JOIN brain_nodes a ON a.id = e.src JOIN brain_nodes b ON b.id = e.dst
		WHERE a.vault_id IS NULL AND a.kind != 'note' AND a.imported_from = '' AND b.vault_id IS NULL AND b.kind != 'note' AND b.imported_from = ''
		ORDER BY e.src, e.dst, e.kind`)
	if err != nil {
		return out, err
	}
	edges, err := scanEdges(erows)
	if err != nil {
		return out, err
	}
	out.Edges = edges
	return out, nil
}

// BrainFingerprint is a short digest that changes whenever what a backup
// would hold changes: a node added, edited or deleted, an edge added,
// removed or strengthened. The backup compares it with the last one it
// uploaded before it reads the whole brain.
func BrainFingerprint(ctx context.Context, q Querier) (string, error) {
	var n, maxUpd, sumID, e, maxEdge int64
	var weight float64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(updated_at), 0), COALESCE(SUM(id), 0)
		FROM brain_nodes WHERE `+brainBackupNodes).Scan(&n, &maxUpd, &sumID); err != nil {
		return "", err
	}
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(created_at), 0), COALESCE(SUM(weight), 0) FROM brain_edges`).Scan(&e, &maxEdge, &weight); err != nil {
		return "", err
	}
	h := sha256.Sum256(fmt.Appendf(nil, "%d/%d/%d/%d/%d/%.6f", n, maxUpd, sumID, e, maxEdge, weight))
	return hex.EncodeToString(h[:12]), nil
}

// BrainRestore is what writing a backup back did.
type BrainRestore struct {
	// Removed is how many nodes a replace deleted first.
	Removed int `json:"removed"`
	// Added is the nodes written; Kept the backup's nodes that were already
	// here (the same entity, or the same memory made at the same moment) and
	// were left as they are.
	Added int `json:"added"`
	Kept  int `json:"kept"`
	Edges int `json:"edges"`
	// Skipped is the backup's nodes and edges that could not be written: an
	// unknown kind, an empty title, an edge to a node it does not hold.
	Skipped int `json:"skipped"`
}

// ErrBrainSnapshotFormat is a backup made by a newer Caprock.
var ErrBrainSnapshotFormat = errors.New("this backup was made by a newer Caprock; update Caprock to restore it")

// RestoreBrain writes a backup into the brain, in one transaction.
//
// Merge (replace false) adds what is not here and leaves everything here as
// it is. Replace first deletes every node a backup would hold — the vault's
// notes, and any memory a vault note is a source of, stay, because the vault
// is read again on its own — and then writes the backup.
//
// A node keeps its id when no node here has it, so a backup restored on the
// computer it came from keeps the ids other records use; otherwise it gets
// a new one and its edges follow it. The run that made a node is not
// carried; the moment it came from is kept only when this database has that
// event of that session.
func (s *Store) RestoreBrain(ctx context.Context, ex BrainSnapshot, replace bool, now int64) (BrainRestore, error) {
	var res BrainRestore
	if ex.Format > BrainSnapshotFormat {
		return res, ErrBrainSnapshotFormat
	}
	err := s.WithTx(ctx, func(q Querier) error {
		res = BrainRestore{}
		if replace {
			r, err := q.ExecContext(ctx, `DELETE FROM brain_nodes WHERE `+brainBackupNodes+`
				AND NOT EXISTS (SELECT 1 FROM brain_vault_notes v WHERE v.node_id = brain_nodes.id)`)
			if err != nil {
				return err
			}
			n, _ := r.RowsAffected()
			res.Removed = int(n)
		}
		// A memory the snapshot's computer made itself is, on another
		// computer, one that came from there.
		var self string
		if err := q.QueryRowContext(ctx, `SELECT v FROM meta WHERE k = ?`, MetaBrainSyncID).Scan(&self); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		from := ""
		if ex.Brain != "" && ex.Brain != self {
			from = ex.Brain
		}
		ids := make(map[int64]int64, len(ex.Nodes))
		for _, n := range ex.Nodes {
			switch n.Origin {
			case "":
				n.Origin = from
			case self:
				n.Origin = ""
			}
			id, added, err := restoreBrainNode(ctx, q, n, now)
			if err != nil {
				return err
			}
			switch {
			case id == 0:
				res.Skipped++
			case added:
				res.Added++
			default:
				res.Kept++
			}
			if id != 0 {
				ids[n.ID] = id
			}
		}
		for _, e := range ex.Edges {
			src, dst := ids[e.From], ids[e.To]
			if src == 0 || dst == 0 || src == dst || !IsBrainEdgeKind(e.Kind) {
				res.Skipped++
				continue
			}
			w := e.Weight
			if w <= 0 {
				w = 1
			}
			r, err := q.ExecContext(ctx, `INSERT INTO brain_edges (src, dst, kind, weight, created_at) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (src, dst, kind) DO UPDATE SET weight = MAX(weight, excluded.weight)`,
				src, dst, e.Kind, min(w, BrainEdgeWeightMax), now)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n > 0 {
				res.Edges++
			}
		}
		return nil
	})
	return res, err
}

// restoreBrainNode writes one node and returns its id here, with added
// false when an equal node was already here; id 0 is a node that cannot be
// stored.
func restoreBrainNode(ctx context.Context, q Querier, n BrainSnapshotNode, now int64) (int64, bool, error) {
	if !IsBrainKind(n.Kind) || n.Kind == BrainNote {
		return 0, false, nil
	}
	title, summary, keywords, _ := redactBrain(n.Title, n.Summary, n.Keywords)
	title = ClipRunes(strings.Join(strings.Fields(title), " "), BrainTitleRunes)
	summary = ClipRunes(summary, BrainSummaryRunes)
	keywords = CleanBrainKeywords(keywords)
	norm := NormTitle(title)
	if norm == "" {
		return 0, false, nil
	}
	entityType := n.EntityType
	if !IsBrainEntity(n.Kind) || !IsBrainEntityType(entityType) {
		entityType = ""
	}
	// The same entity, or the same memory taken at the same moment, is
	// already here: it stays as it is.
	var have int64
	var err error
	uid := n.UID
	if !isBrainUID(uid) {
		uid = ""
	}
	origin := n.Origin
	if !isBrainUID(origin) {
		origin = ""
	}
	if uid != "" && !IsBrainEntity(n.Kind) {
		err = q.QueryRowContext(ctx, `SELECT id FROM brain_nodes WHERE uid = ? AND uid != ''`, uid).Scan(&have)
		if err == nil {
			return have, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
	}
	if IsBrainEntity(n.Kind) {
		err = q.QueryRowContext(ctx, `SELECT id FROM brain_nodes WHERE kind = ? AND norm = ?`, n.Kind, norm).Scan(&have)
	} else {
		err = q.QueryRowContext(ctx, `SELECT id FROM brain_nodes WHERE kind = ? AND norm = ? AND created_at = ? LIMIT 1`, n.Kind, norm, n.CreatedAt).Scan(&have)
	}
	if err == nil {
		if entityType != "" {
			if _, err := q.ExecContext(ctx, `UPDATE brain_nodes SET entity_type = ? WHERE id = ? AND entity_type = ''`, entityType, have); err != nil {
				return 0, false, err
			}
		}
		return have, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	created, updated := n.CreatedAt, n.UpdatedAt
	if created <= 0 {
		created = now
	}
	if updated < created {
		updated = created
	}
	var eventID any
	if n.EventID > 0 && n.SessionID != "" {
		var one int
		err := q.QueryRowContext(ctx, `SELECT 1 FROM events e JOIN sessions s ON s.sid = e.sid WHERE e.id = ? AND s.session_id = ?`, n.EventID, n.SessionID).Scan(&one)
		if err == nil {
			eventID = n.EventID
		} else if !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
	}
	// The backup's id when it is free here, a new one when it is not.
	var want any
	if n.ID > 0 {
		var taken int
		err := q.QueryRowContext(ctx, `SELECT 1 FROM brain_nodes WHERE id = ?`, n.ID).Scan(&taken)
		if errors.Is(err, sql.ErrNoRows) {
			want = n.ID
		} else if err != nil {
			return 0, false, err
		}
	}
	// An entity's uid may already name another node here (entities are
	// matched by name, ADR-118); a new one is made then.
	if uid != "" {
		var taken int
		err := q.QueryRowContext(ctx, `SELECT 1 FROM brain_nodes WHERE uid = ? AND uid != ''`, uid).Scan(&taken)
		if err == nil {
			uid = ""
		} else if !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
	}
	r, err := q.ExecContext(ctx, `INSERT INTO brain_nodes
		(id, uid, origin, kind, title, norm, summary, search, session_id, event_id, source_ts, project, manual, pinned, run_id, created_at, updated_at, keywords, entity_type)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?)`,
		want, uid, origin, n.Kind, title, norm, summary, BrainSearchDoc(title, summary, n.Project, keywords...), n.SessionID,
		eventID, n.SourceTs, n.Project, n.Manual, n.Pinned, created, updated, keywords.String(), entityType)
	if err != nil {
		return 0, false, err
	}
	id, err := r.LastInsertId()
	return id, true, err
}

// isBrainUID is a uid as migration 0102 makes one: 32 lowercase hex.
func isBrainUID(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
