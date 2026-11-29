package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// 2nd Brain copies (migration 0101, ADR-117): the folders the user asked
// Caprock to keep a copy of 2nd Brain in, as Markdown, and what it needs
// to write one. internal/obsidian writes the files; this is its SQL.

// BrainExportSubfolder is the folder a copy is written in by default.
const BrainExportSubfolder = "Caprock 2nd Brain"

// BrainExportKeptMax is how many left-alone files a copy's row lists.
const BrainExportKeptMax = 50

// BrainExport is one folder a copy of 2nd Brain is kept in.
type BrainExport struct {
	ID  int64  `json:"id"`
	Dir string `json:"dir"`
	// Subfolder is the one folder inside Dir that Caprock writes in.
	Subfolder string `json:"subfolder"`
	// On is whether the copy is kept up to date.
	On bool `json:"on"`
	// Personal is whether memories from folders labelled Personal go too.
	Personal  bool  `json:"personal"`
	WrittenAt int64 `json:"written_at,omitempty"`
	// Memories is how many memory files the copy held after the last write.
	Memories int `json:"memories"`
	// Kept is the files the last write left alone: changed by the user
	// since Caprock wrote them, or never Caprock's.
	Kept      []BrainExportKept `json:"kept"`
	Error     string            `json:"error,omitempty"`
	CreatedAt int64             `json:"created_at"`
}

// BrainExportKept is one file a write left alone, and why: "edited" (it
// carries Caprock's marker but was changed since) or "not_caprock" (no
// marker: the user's own file).
type BrainExportKept struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// ErrExportExists is a second copy asked for in the same folder.
var ErrExportExists = errors.New("2nd Brain is already copied into that folder")

// ErrExportNotFound is an id no copy has.
var ErrExportNotFound = errors.New("no such copy")

const exportCols = `id, dir, subfolder, enabled, personal, written_at, memories, kept, error, created_at`

func scanExport(sc interface{ Scan(...any) error }) (BrainExport, error) {
	var v BrainExport
	var kept string
	err := sc.Scan(&v.ID, &v.Dir, &v.Subfolder, &v.On, &v.Personal, &v.WrittenAt, &v.Memories, &kept, &v.Error, &v.CreatedAt)
	if err == nil {
		v.Kept = []BrainExportKept{}
		_ = json.Unmarshal([]byte(kept), &v.Kept)
	}
	return v, err
}

// ListBrainExports returns every copy, oldest first.
func ListBrainExports(ctx context.Context, q Querier) ([]BrainExport, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+exportCols+` FROM brain_exports ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrainExport{}
	for rows.Next() {
		v, err := scanExport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetBrainExport returns one copy; ErrExportNotFound when unknown.
func GetBrainExport(ctx context.Context, q Querier, id int64) (BrainExport, error) {
	v, err := scanExport(q.QueryRowContext(ctx, `SELECT `+exportCols+` FROM brain_exports WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return BrainExport{}, ErrExportNotFound
	}
	return v, err
}

// InsertBrainExport adds a copy, switched on; ErrExportExists when dir has one.
func InsertBrainExport(ctx context.Context, q Querier, dir, subfolder string, personal bool, now int64) (BrainExport, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM brain_exports WHERE dir = ?`, dir).Scan(&id)
	if err == nil {
		return BrainExport{}, ErrExportExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return BrainExport{}, err
	}
	res, err := q.ExecContext(ctx, `INSERT INTO brain_exports (dir, subfolder, personal, created_at) VALUES (?, ?, ?, ?)`, dir, subfolder, personal, now)
	if err != nil {
		return BrainExport{}, err
	}
	if id, err = res.LastInsertId(); err != nil {
		return BrainExport{}, err
	}
	return GetBrainExport(ctx, q, id)
}

// SetBrainExport changes whether a copy is kept up to date and whether
// Personal memories go; a nil leaves that one as it is.
func SetBrainExport(ctx context.Context, q Querier, id int64, on, personal *bool) error {
	res, err := q.ExecContext(ctx, `UPDATE brain_exports SET enabled = COALESCE(?, enabled), personal = COALESCE(?, personal) WHERE id = ?`, on, personal, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrExportNotFound
	}
	return nil
}

// RecordBrainExport keeps how a write went. A failed one (errText not "")
// keeps the previous count and list.
func RecordBrainExport(ctx context.Context, q Querier, id int64, memories int, kept []BrainExportKept, errText string, now int64) error {
	if errText != "" {
		_, err := q.ExecContext(ctx, `UPDATE brain_exports SET error = ?, written_at = ? WHERE id = ?`, errText, now, id)
		return err
	}
	if kept == nil {
		kept = []BrainExportKept{}
	}
	if len(kept) > BrainExportKeptMax {
		kept = kept[:BrainExportKeptMax]
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `UPDATE brain_exports SET memories = ?, kept = ?, error = '', written_at = ? WHERE id = ?`, memories, string(b), now, id)
	return err
}

// DeleteBrainExport forgets a copy; its files are the caller's business.
func DeleteBrainExport(ctx context.Context, q Querier, id int64) error {
	res, err := q.ExecContext(ctx, `DELETE FROM brain_exports WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrExportNotFound
	}
	return nil
}

// BrainExportMemory is one memory as a copy writes it: the node, and the
// folder its session ran in ("" for one typed in by hand), so a memory
// from a folder labelled Personal can be left out.
type BrainExportMemory struct {
	BrainNode
	Cwd string
}

// BrainExportData is everything a copy is written from: every memory (not
// imported notes: those are already the user's files), every entity, and
// every edge.
type BrainExportData struct {
	Memories []BrainExportMemory
	Entities map[int64]BrainNode
	Edges    []BrainEdge
}

// ReadBrainExport reads what a copy is written from, in three statements.
// SupersededBy is set from the supersedes edges: the newest one wins.
func ReadBrainExport(ctx context.Context, q Querier) (BrainExportData, error) {
	d := BrainExportData{Entities: map[int64]BrainNode{}}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+`, COALESCE(s.cwd, '') FROM brain_nodes n
		LEFT JOIN sessions s ON s.session_id = n.session_id
		WHERE n.kind IN ('idea','decision','finding','question') ORDER BY n.id`)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var m BrainExportMemory
		if err := rows.Scan(append(brainDest(&m.BrainNode), &m.Cwd)...); err != nil {
			rows.Close()
			return d, err
		}
		d.Memories = append(d.Memories, m)
	}
	if err := rows.Close(); err != nil {
		return d, err
	}
	if err := rows.Err(); err != nil {
		return d, err
	}
	ents, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n WHERE n.kind IN ('topic','person','project')`)
	if err != nil {
		return d, err
	}
	list, err := scanBrainRows(ents)
	if err != nil {
		return d, err
	}
	for _, e := range list {
		d.Entities[e.ID] = e
	}
	er, err := q.QueryContext(ctx, `SELECT src, dst, kind, weight FROM brain_edges`)
	if err != nil {
		return d, err
	}
	if d.Edges, err = scanEdges(er); err != nil {
		return d, err
	}
	by := map[int64]int64{}
	for _, e := range d.Edges {
		if e.Kind == EdgeSupersedes && e.From > by[e.To] {
			by[e.To] = e.From
		}
	}
	for i := range d.Memories {
		d.Memories[i].SupersededBy = by[d.Memories[i].ID]
	}
	return d, nil
}
