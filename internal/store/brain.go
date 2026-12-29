package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/redact"
)

// Second Brain (migration 0055, ADR-063): memories and the entities they hang
// off, as a graph. All of its SQL lives here; internal/api and internal/brain
// decide who may write what.

// Node kinds. The first four are memories, then a note imported from an
// Obsidian vault (BrainNote, brainvault.go); the last three are entities,
// which exist once per normalized title.
const (
	BrainIdea     = "idea"
	BrainDecision = "decision"
	BrainFinding  = "finding"
	BrainQuestion = "question"
	BrainTopic    = "topic"
	BrainPerson   = "person"
	BrainProject  = "project"
)

// Edge kinds.
const (
	EdgeRelates     = "relates"
	EdgeFollows     = "follows"
	EdgeContradicts = "contradicts"
	EdgePartOf      = "part_of"
	// EdgeSupersedes goes from a newer decision to the older one it
	// replaces (migration 0069): the older one is no longer current.
	EdgeSupersedes = "supersedes"
	// EdgeMentions goes from a memory to a named entity it names
	// (migration 0099).
	EdgeMentions = "mentions"
)

// Limits on what one node holds: a title is a line, a summary a paragraph.
const (
	BrainTitleRunes   = 80
	BrainSummaryRunes = 400
)

// BrainKinds lists every node kind, memories and notes first.
var BrainKinds = []string{BrainIdea, BrainDecision, BrainFinding, BrainQuestion, BrainNote, BrainTopic, BrainPerson, BrainProject}

// BrainEdgeKinds lists every edge kind.
var BrainEdgeKinds = []string{EdgeRelates, EdgeFollows, EdgeContradicts, EdgePartOf, EdgeSupersedes, EdgeMentions}

// IsBrainKind reports whether k is a node kind.
func IsBrainKind(k string) bool {
	for _, v := range BrainKinds {
		if v == k {
			return true
		}
	}
	return false
}

// IsBrainEdgeKind reports whether k is an edge kind.
func IsBrainEdgeKind(k string) bool {
	for _, v := range BrainEdgeKinds {
		if v == k {
			return true
		}
	}
	return false
}

// IsBrainEntity reports whether a kind is an entity — one per normalized
// title — rather than a memory.
func IsBrainEntity(k string) bool {
	return k == BrainTopic || k == BrainPerson || k == BrainProject
}

// BrainSource is where a memory was taken from: a session, the moment in it,
// and its project. Empty for a line typed into the quick capture.
type BrainSource struct {
	SessionID string `json:"session_id,omitempty"`
	EventID   int64  `json:"event_id,omitempty"`
	Ts        int64  `json:"ts,omitempty"`
	Project   string `json:"project,omitempty"`
}

// AddToFrame puts the session and the project, each only when known, on an
// added memory's `brain` frame, so a screen can show it arriving from that
// session's tab (03-contracts.md § Second Brain, Live).
func (s BrainSource) AddToFrame(data map[string]any) {
	if s.SessionID != "" {
		data["session"] = s.SessionID
	}
	if s.Project != "" {
		data["project"] = s.Project
	}
}

// BrainNode is one node of the graph.
type BrainNode struct {
	ID        int64       `json:"id"`
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	Summary   string      `json:"summary"`
	Source    BrainSource `json:"source"`
	Manual    bool        `json:"manual"`
	Pinned    bool        `json:"pinned"`
	RunID     int64       `json:"run_id,omitempty"`
	CreatedAt int64       `json:"created_at"`
	UpdatedAt int64       `json:"updated_at"`
	// Vault names the Obsidian vault a node was imported from, or gained a
	// source from (the oldest when several), filled in by the graph read and
	// a node's own read (ADR-079). Absent for a node with no note source.
	Vault string `json:"vault,omitempty"`
	// Degree is how many returned edges touch it, filled in by the graph read.
	Degree int `json:"degree,omitempty"`
	// Rank is how well a memory matched a search, higher first (brainsearch.go);
	// Close is true when some word matched only a word a typo or an ending
	// away. Both are absent outside a search.
	Rank  int  `json:"rank,omitempty"`
	Close bool `json:"close,omitempty"`
	// Matched is the words a search matched in it: the query's own word for
	// an exact match (a synonym's match counts as its word), the word in the
	// memory for a close one. Absent outside a search.
	Matched []string `json:"matched,omitempty"`
	// Keywords are the English keywords the extraction gave a memory
	// (migration 0069); none for one made before them, by hand or imported.
	Keywords BrainKeywords `json:"keywords,omitempty"`
	// SupersededBy is the newest memory with a supersedes edge to this one,
	// filled in by the graph read and a node's own read: the memory is no
	// longer current. Absent while it is.
	SupersededBy int64 `json:"superseded_by,omitempty"`
	// EntityType is what a named entity is — person, product, company,
	// project or service (migration 0099) — on an entity a read named;
	// absent on every other node. An entity's Keywords are its aliases.
	EntityType string `json:"entity_type,omitempty"`
	// Conflicts are the open conflicts a memory is in (migration 0104,
	// brainconflicts.go), each with the other memory, filled in by the graph
	// read, the current decisions and a node's own read. Absent when none.
	Conflicts []BrainConflictRef `json:"conflicts,omitempty"`
	// ImportedFrom names the service outside Caprock a memory was imported
	// from (migration 0114): "omi" for an Omi memory (ADR-128). Absent for
	// everything Caprock made itself.
	ImportedFrom string `json:"imported_from,omitempty"`
}

// BrainKeywordsMax caps a memory's keywords, and BrainKeywordRunes each one.
const (
	BrainKeywordsMax  = 8
	BrainKeywordRunes = 40
)

// BrainKeywords is a memory's keywords, stored in brain_nodes.keywords
// joined with ", " and sent as a JSON array.
type BrainKeywords []string

// Scan reads the stored column.
func (k *BrainKeywords) Scan(v any) error {
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case []byte:
		s = string(t)
	case nil:
	default:
		return errors.New("brain keywords: unexpected column type")
	}
	*k = ParseBrainKeywords(s)
	return nil
}

// String is the stored form.
func (k BrainKeywords) String() string { return strings.Join(k, ", ") }

// ParseBrainKeywords splits the stored form.
func ParseBrainKeywords(s string) BrainKeywords {
	var out BrainKeywords
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// CleanBrainKeywords trims, de-duplicates (folded) and caps keywords. A comma
// would split one in two when stored, so it becomes a space.
func CleanBrainKeywords(in []string) BrainKeywords {
	var out BrainKeywords
	seen := map[string]bool{}
	for _, k := range in {
		k = strings.Join(strings.Fields(strings.ReplaceAll(k, ",", " ")), " ")
		k = strings.Trim(k, ".;:")
		if k == "" || utf8.RuneCountInString(k) > BrainKeywordRunes {
			continue
		}
		f := FoldSearch(k)
		if seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, k)
		if len(out) == BrainKeywordsMax {
			break
		}
	}
	return out
}

// BrainEdge is one edge.
type BrainEdge struct {
	From   int64   `json:"from"`
	To     int64   `json:"to"`
	Kind   string  `json:"kind"`
	Weight float64 `json:"weight"`
}

// ErrBrainNotFound is returned for an id no node has.
var ErrBrainNotFound = errors.New("no such memory")

// ErrBrainDuplicate is returned when a rename would give an entity the title
// of another of its kind.
var ErrBrainDuplicate = errors.New("there is already one with that title")

// ErrBrainInvalid wraps a node that cannot be stored as asked.
var ErrBrainInvalid = errors.New("invalid memory")

func brainInvalid(msg string) error { return errors.Join(ErrBrainInvalid, errors.New(msg)) }

// NormTitle folds a title for comparison: lower case, punctuation at the ends
// dropped, runs of spaces made one. "SQLite " and "sqlite." are one topic.
func NormTitle(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) })
}

// ClipRunes shortens s to at most n runes, ending with an ellipsis when cut,
// after trimming the spaces around it.
func ClipRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

const brainCols = `n.id, n.kind, n.title, n.summary, n.session_id, COALESCE(n.event_id, 0), n.source_ts, n.project, n.manual, n.pinned, COALESCE(n.run_id, 0), n.created_at, n.updated_at, n.keywords, n.entity_type, n.imported_from`

func brainDest(v *BrainNode) []any {
	return []any{&v.ID, &v.Kind, &v.Title, &v.Summary, &v.Source.SessionID, &v.Source.EventID, &v.Source.Ts, &v.Source.Project, &v.Manual, &v.Pinned, &v.RunID, &v.CreatedAt, &v.UpdatedAt, &v.Keywords, &v.EntityType, &v.ImportedFrom}
}

func scanBrain(sc interface{ Scan(...any) error }) (BrainNode, error) {
	var v BrainNode
	err := sc.Scan(brainDest(&v)...)
	return v, err
}

func scanBrainRows(rows *sql.Rows) ([]BrainNode, error) {
	defer rows.Close()
	out := []BrainNode{}
	for rows.Next() {
		v, err := scanBrain(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetBrainNode returns one node; ErrBrainNotFound when unknown.
func GetBrainNode(ctx context.Context, q Querier, id int64) (BrainNode, error) {
	v, err := scanBrain(q.QueryRowContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n WHERE n.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return BrainNode{}, ErrBrainNotFound
	}
	if err != nil {
		return v, err
	}
	by, err := brainSupersededBy(ctx, q, []int64{id})
	v.SupersededBy = by[id]
	return v, err
}

// InsertBrainNode adds a node and returns it as stored, with created true. Title
// and summary are clipped to their limits. An entity whose normalized title
// already exists is not added again: the existing one is returned with created
// false, so "SQLite" dropped twice is one topic.
func InsertBrainNode(ctx context.Context, q Querier, v BrainNode, now int64) (BrainNode, bool, error) {
	if !IsBrainKind(v.Kind) {
		return BrainNode{}, false, brainInvalid("unknown memory kind")
	}
	if v.EntityType != "" && (!IsBrainEntity(v.Kind) || !IsBrainEntityType(v.EntityType)) {
		return BrainNode{}, false, brainInvalid("an entity type is only for an entity")
	}
	// Redacted before it is clipped, so a clip never leaves half a key.
	v.Title, v.Summary, v.Keywords, _ = redactBrain(v.Title, v.Summary, v.Keywords)
	v.Title = ClipRunes(strings.Join(strings.Fields(v.Title), " "), BrainTitleRunes)
	v.Summary = ClipRunes(v.Summary, BrainSummaryRunes)
	v.Keywords = CleanBrainKeywords(v.Keywords)
	norm := NormTitle(v.Title)
	if norm == "" {
		return BrainNode{}, false, brainInvalid("a memory needs a title")
	}
	if IsBrainEntity(v.Kind) {
		var id int64
		err := q.QueryRowContext(ctx, `SELECT id FROM brain_nodes WHERE kind = ? AND norm = ? AND kind IN ('topic','person','project')`, v.Kind, norm).Scan(&id)
		if err == nil {
			n, err := GetBrainNode(ctx, q, id)
			return n, false, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return BrainNode{}, false, err
		}
	}
	res, err := q.ExecContext(ctx, `INSERT INTO brain_nodes
		(kind, title, norm, summary, search, session_id, event_id, source_ts, project, manual, pinned, run_id, created_at, updated_at, keywords, entity_type, imported_from)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.Kind, v.Title, norm, v.Summary, BrainSearchDoc(v.Title, v.Summary, v.Source.Project, v.Keywords...), v.Source.SessionID,
		nullID(v.Source.EventID), v.Source.Ts, v.Source.Project, v.Manual, v.Pinned, nullID(v.RunID), now, now, v.Keywords.String(), v.EntityType, v.ImportedFrom)
	if err != nil {
		return BrainNode{}, false, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return BrainNode{}, false, err
	}
	n, err := GetBrainNode(ctx, q, id)
	return n, true, err
}

// EnsureBrainEntity returns the id of the entity of that kind and title,
// adding it when there is none.
func EnsureBrainEntity(ctx context.Context, q Querier, kind, title string, src BrainSource, manual bool, runID, now int64) (int64, error) {
	if !IsBrainEntity(kind) {
		return 0, brainInvalid("not an entity kind")
	}
	n, _, err := InsertBrainNode(ctx, q, BrainNode{Kind: kind, Title: title, Source: src, Manual: manual, RunID: runID}, now)
	return n.ID, err
}

// BrainEdgeWeightMax caps an edge's weight, so one busy pair cannot outweigh
// the whole graph.
const BrainEdgeWeightMax = 10

// LinkBrain adds an edge, or strengthens one that exists by adding weight to
// it, up to BrainEdgeWeightMax. A self-link is ignored.
func LinkBrain(ctx context.Context, q Querier, from, to int64, kind string, weight float64, now int64) error {
	if from == to || from <= 0 || to <= 0 {
		return nil
	}
	if !IsBrainEdgeKind(kind) {
		return brainInvalid("unknown link kind")
	}
	if weight <= 0 {
		weight = 1
	}
	_, err := q.ExecContext(ctx, `INSERT INTO brain_edges (src, dst, kind, weight, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (src, dst, kind) DO UPDATE SET weight = MIN(?, weight + excluded.weight)`,
		from, to, kind, min(weight, BrainEdgeWeightMax), now, BrainEdgeWeightMax)
	if err != nil {
		return err
	}
	// A manual or extracted link is independent of any import that also
	// claims it, even when that independent link was made after the import.
	_, err = q.ExecContext(ctx, `UPDATE brain_vault_edges SET pre = 1 WHERE src = ? AND dst = ? AND kind = ?`, from, to, kind)
	return err
}

// UnlinkBrain removes every edge between two nodes, in either direction.
func UnlinkBrain(ctx context.Context, q Querier, a, b int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM brain_edges WHERE (src = ? AND dst = ?) OR (src = ? AND dst = ?)`, a, b, b, a)
	return err
}

// UnlinkBrainKind removes the one edge of a kind from one node to another,
// leaving any other edge between them: undoing a wrong supersedes keeps the
// two memories related.
func UnlinkBrainKind(ctx context.Context, q Querier, from, to int64, kind string) error {
	if !IsBrainEdgeKind(kind) {
		return brainInvalid("unknown link kind")
	}
	_, err := q.ExecContext(ctx, `DELETE FROM brain_edges WHERE src = ? AND dst = ? AND kind = ?`, from, to, kind)
	return err
}

// BrainPatch is a change to a node; nil fields stay.
type BrainPatch struct {
	Kind    *string `json:"kind"`
	Title   *string `json:"title"`
	Summary *string `json:"summary"`
	Pinned  *bool   `json:"pinned"`
}

// UpdateBrainNode applies a patch and returns the node as stored.
func UpdateBrainNode(ctx context.Context, q Querier, id int64, p BrainPatch, now int64) (BrainNode, error) {
	cur, err := GetBrainNode(ctx, q, id)
	if err != nil {
		return BrainNode{}, err
	}
	importedNote := cur.Kind == BrainNote
	if p.Kind != nil {
		if *p.Kind == BrainNote && !importedNote {
			return BrainNode{}, brainInvalid("notes are imported from an Obsidian vault")
		}
		if !IsBrainKind(*p.Kind) {
			return BrainNode{}, brainInvalid("unknown memory kind")
		}
		cur.Kind = *p.Kind
	}
	if p.Title != nil {
		cur.Title = ClipRunes(strings.Join(strings.Fields(redact.String(*p.Title)), " "), BrainTitleRunes)
	}
	if p.Summary != nil {
		cur.Summary = ClipRunes(redact.String(*p.Summary), BrainSummaryRunes)
	}
	if p.Pinned != nil {
		cur.Pinned = *p.Pinned
	}
	norm := NormTitle(cur.Title)
	if norm == "" {
		return BrainNode{}, brainInvalid("a memory needs a title")
	}
	if IsBrainEntity(cur.Kind) {
		var other int64
		err := q.QueryRowContext(ctx, `SELECT id FROM brain_nodes WHERE kind = ? AND norm = ? AND id != ?`, cur.Kind, norm, id).Scan(&other)
		if err == nil {
			return BrainNode{}, ErrBrainDuplicate
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return BrainNode{}, err
		}
	}
	if importedNote && (p.Kind != nil || p.Title != nil || p.Summary != nil) {
		return BrainNode{}, brainInvalid("edit the source note in Obsidian")
	}
	extra, err := brainSearchExtra(ctx, q, cur)
	if err != nil {
		return BrainNode{}, err
	}
	summaryDoc := cur.Summary
	if extra != "" {
		summaryDoc += "\n" + extra
	}
	if !IsBrainEntity(cur.Kind) {
		// A named entity made a memory is no longer an entity of any type.
		cur.EntityType = ""
	}
	if _, err := q.ExecContext(ctx, `UPDATE brain_nodes SET kind = ?, title = ?, norm = ?, summary = ?, search = ?, pinned = ?, updated_at = ?, entity_type = ? WHERE id = ?`,
		cur.Kind, cur.Title, norm, cur.Summary, BrainSearchDoc(cur.Title, summaryDoc, cur.Source.Project, cur.Keywords...), cur.Pinned, now, cur.EntityType, id); err != nil {
		return BrainNode{}, err
	}
	return GetBrainNode(ctx, q, id)
}

// DeleteBrainNode removes a node and its edges. A topic or person the delete
// leaves with no edge, and that was neither dropped by hand nor pinned, goes
// too: it existed only to connect what was just deleted. A named entity
// (entity_type set) stays: it says what the name is.
func DeleteBrainNode(ctx context.Context, q Querier, id int64) error {
	var others []int64
	rows, err := q.QueryContext(ctx, `SELECT dst FROM brain_edges WHERE src = ? UNION SELECT src FROM brain_edges WHERE dst = ?`, id, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var o int64
		if err := rows.Scan(&o); err != nil {
			rows.Close()
			return err
		}
		others = append(others, o)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	res, err := q.ExecContext(ctx, `DELETE FROM brain_nodes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrBrainNotFound
	}
	if len(others) == 0 {
		return nil
	}
	_, err = q.ExecContext(ctx, `DELETE FROM brain_nodes WHERE id IN (SELECT value FROM json_each(?))
		AND kind IN ('topic','person') AND manual = 0 AND pinned = 0 AND entity_type = ''
		AND NOT EXISTS (SELECT 1 FROM brain_edges e WHERE e.src = brain_nodes.id)
		AND NOT EXISTS (SELECT 1 FROM brain_edges e WHERE e.dst = brain_nodes.id)`, idList(others))
	return err
}

// CountBrainMemories is how many memories (not entities, not imported
// notes) there are; manualOnly counts those dropped in by hand.
func CountBrainMemories(ctx context.Context, q Querier, manualOnly bool) (int, error) {
	var n int
	query := `SELECT COUNT(*) FROM brain_nodes WHERE kind NOT IN ('topic','person','project','note')`
	if manualOnly {
		query += ` AND manual = 1`
	}
	err := q.QueryRowContext(ctx, query).Scan(&n)
	return n, err
}

// BrainFilter narrows the graph read.
type BrainFilter struct {
	// Agents excludes vault content the user has not allowed agents to read.
	Agents bool
	// Query is words that must each match a memory's title, summary or
	// project, or the name of an entity it is linked to — in any case, with
	// or without accents, and, when few memories match exactly, one or two
	// edits away (brainsearch.go). Matches come best first.
	Query string
	// Project keeps the memories of one project.
	Project string
	// ExcludeProjects are project labels left out of a read that names no
	// Project: the projects of the folders the user excluded from Second
	// Brain (Settings → Second Brain). Opening one of them by Project still
	// shows it; nothing is deleted.
	ExcludeProjects []string
	// ExcludeImported leaves out memories read from outside Caprock (Omi):
	// a Talk's grounding, which another person's agent reads, never carries
	// the user's personal notes.
	ExcludeImported bool
	// Since and Until bound when a memory was made, unix ms; 0 is open.
	Since, Until int64
	// Limit is how many memories at most; their entities come with them.
	Limit int
	// Sample, above 0 and without a Query, returns that many memories chosen
	// to have the shape of the whole read instead of its newest (Limit is
	// then not used): see brainSample.
	Sample int
	// Summaries carries each node's summary. Off, the graph is lighter to
	// read and send, and a node's detail is read on its own.
	Summaries bool
}

// BrainGraphMax is the most memories one graph read returns.
const BrainGraphMax = 5000

// BrainGraph is the graph a screen draws: the newest memories that pass the
// filter (pinned ones first), the entities linked to them, and every edge
// between what is returned. Total is how many memories pass the filter.
type BrainGraph struct {
	Nodes []BrainNode `json:"nodes"`
	Edges []BrainEdge `json:"edges"`
	Total int         `json:"total"`
	// Projects are the projects a sample was drawn from, most memories
	// first; absent outside a sample.
	Projects []BrainProjectCount `json:"projects,omitempty"`
	// Terms are a search's words, folded, and the close words that matched
	// them, for the screen to highlight; Close is true when a returned
	// memory is a close match. Both are absent outside a search.
	Terms []string `json:"terms,omitempty"`
	Close bool     `json:"close,omitempty"`
	// TermHits says, for each of a search's terms, how many of the matched
	// memories (all of them, not only those returned) have it exactly and
	// how many only as a near spelling, with the commonest near words. A
	// term no memory has exactly, beside close hits, is a word Second Brain
	// does not know: "werk" finding "work". Absent outside a search.
	TermHits []BrainTermHits `json:"term_hits,omitempty"`
}

// BrainTermHits is one search term's matches (BrainGraph.TermHits).
type BrainTermHits struct {
	Term  string   `json:"term"`
	Exact int      `json:"exact"`
	Close int      `json:"close"`
	Near  []string `json:"near,omitempty"`
}

// brainTermNearMax is how many near words a term's count names.
const brainTermNearMax = 5

// brainTermHits counts each term's exact and close matches over hits.
func brainTermHits(terms []brainTerm, hits []brainHit) []BrainTermHits {
	out := make([]BrainTermHits, len(terms))
	for i, t := range terms {
		out[i].Term = t.word
		near := map[string]int{}
		for _, h := range hits {
			if i >= len(h.levels) || h.levels[i] == 0 {
				continue
			}
			if h.closeAt != nil && h.closeAt[i] {
				out[i].Close++
				if h.near[i] != "" {
					near[h.near[i]]++
				}
			} else {
				out[i].Exact++
			}
		}
		ws := make([]string, 0, len(near))
		for w := range near {
			ws = append(ws, w)
		}
		slices.SortFunc(ws, func(a, b string) int {
			if near[a] != near[b] {
				return near[b] - near[a]
			}
			return strings.Compare(a, b)
		})
		out[i].Near = ws[:min(len(ws), brainTermNearMax)]
		if len(out[i].Near) == 0 {
			out[i].Near = nil
		}
	}
	return out
}

// empty is a read of the whole graph: no words, project or span, and no
// limit below the ceiling (the sidebar's thirty newest are a selection).
// Called after the limit is normalised.
func (f BrainFilter) empty() bool {
	return strings.TrimSpace(f.Query) == "" && f.Project == "" && len(f.ExcludeProjects) == 0 && !f.ExcludeImported && f.Sample == 0 &&
		f.Since == 0 && f.Until == 0 && f.Limit >= BrainGraphMax
}

// ReadBrainGraph reads the graph for a filter.
func ReadBrainGraph(ctx context.Context, q Querier, f BrainFilter) (BrainGraph, error) {
	if f.Limit <= 0 || f.Limit > BrainGraphMax {
		f.Limit = BrainGraphMax
	}
	where := []string{`n.kind NOT IN ('topic','person','project')`}
	args := []any{}
	if f.Agents {
		where = append(where, brainMCPMayRead)
	}
	if f.Project != "" {
		where = append(where, `n.project = ?`)
		args = append(args, f.Project)
	} else if len(f.ExcludeProjects) > 0 {
		marks := make([]string, len(f.ExcludeProjects))
		for i, p := range f.ExcludeProjects {
			marks[i] = "?"
			args = append(args, p)
		}
		where = append(where, `n.project NOT IN (`+strings.Join(marks, ",")+`)`)
	}
	if f.ExcludeImported {
		where = append(where, `n.imported_from = ''`)
	}
	if f.Since > 0 {
		where = append(where, `n.created_at >= ?`)
		args = append(args, f.Since)
	}
	if f.Until > 0 {
		where = append(where, `n.created_at < ?`)
		args = append(args, f.Until)
	}
	cond := strings.Join(where, " AND ")
	cols := brainCols
	if !f.Summaries {
		cols = strings.Replace(cols, "n.summary", "''", 1)
	}
	g := BrainGraph{Nodes: []BrainNode{}, Edges: []BrainEdge{}}
	var mems []BrainNode
	var err error
	if t := strings.TrimSpace(f.Query); t != "" {
		hits, terms, err := searchBrain(ctx, q, cond, args, t, f.Agents)
		if err != nil {
			return g, err
		}
		if err := markSuperseded(ctx, q, hits); err != nil {
			return g, err
		}
		sortBrainHits(hits)
		qterms := brainQueryTerms(t)
		g.Total, g.Terms = len(hits), terms
		if len(qterms) > 0 {
			g.TermHits = brainTermHits(qterms, hits)
		}
		if mems, err = brainHitNodes(ctx, q, cols, hits[:min(len(hits), f.Limit)], qterms); err != nil {
			return g, err
		}
		for _, m := range mems {
			g.Close = g.Close || m.Close
		}
	} else {
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes n WHERE `+cond, args...).Scan(&g.Total); err != nil {
			return g, err
		}
		// An agent's newest memories (search_memories with no words) put the
		// imported ones (Omi) after the user's own: hundreds of personal
		// notes would otherwise fill the list. The screen keeps plain time.
		order := `n.pinned DESC, n.created_at DESC, n.id DESC`
		if f.Agents && f.Project == "" {
			order = `n.pinned DESC, n.imported_from != '', n.created_at DESC, n.id DESC`
		}
		if f.Sample > 0 {
			if mems, g.Projects, err = sampleBrain(ctx, q, cond, order, args, min(f.Sample, BrainSampleMax), f.Summaries); err != nil {
				return g, err
			}
		} else {
			rows, err := q.QueryContext(ctx, `SELECT `+cols+` FROM brain_nodes n WHERE `+cond+`
				ORDER BY `+order+` LIMIT ?`, append(args, f.Limit)...)
			if err != nil {
				return g, err
			}
			if mems, err = scanBrainRows(rows); err != nil {
				return g, err
			}
		}
	}
	if err := markBrainSuperseded(ctx, q, mems); err != nil {
		return g, err
	}
	if err := markBrainConflicts(ctx, q, mems); err != nil {
		return g, err
	}
	in := make(map[int64]bool, len(mems))
	for _, m := range mems {
		in[m.ID] = true
	}
	// The edges. A large selection reads every edge and keeps the ones it
	// needs, which is one scan of a small table; a narrow one walks the
	// indexes from its memories. Both measured in brain_test.go.
	bulk := f.empty() || len(mems) >= brainBulkRead
	var edges []BrainEdge
	if bulk {
		rows, err := q.QueryContext(ctx, `SELECT src, dst, kind, weight FROM brain_edges`)
		if err != nil {
			return g, err
		}
		if edges, err = scanEdges(rows); err != nil {
			return g, err
		}
	} else if edges, err = brainEdgesTouching(ctx, q, mems); err != nil {
		return g, err
	}
	// The entities: with no filter every one of them, so a topic dropped in by
	// hand and nothing links to yet is part of the graph too; else the ones an
	// edge from a selected memory reaches.
	var ents []BrainNode
	if f.empty() {
		rows, err := q.QueryContext(ctx, `SELECT `+cols+` FROM brain_nodes n WHERE n.kind IN ('topic','person','project')
			ORDER BY n.updated_at DESC LIMIT ?`, f.Limit)
		if err != nil {
			return g, err
		}
		if ents, err = scanBrainRows(rows); err != nil {
			return g, err
		}
		if !f.Agents {
			ents, edges = foldBrainNames(ents, edges)
		}
	} else {
		seen := map[int64]bool{}
		var need []int64
		for _, e := range edges {
			if !in[e.From] && !in[e.To] {
				continue
			}
			for _, id := range []int64{e.From, e.To} {
				if !in[id] && !seen[id] {
					seen[id] = true
					need = append(need, id)
				}
			}
		}
		if ents, err = brainNodesByID(ctx, q, need); err != nil {
			return g, err
		}
		// Only entities join a selection: a memory a selected one relates to
		// did not pass the filter, and the limit counts memories.
		ents = slices.DeleteFunc(ents, func(n BrainNode) bool { return !IsBrainEntity(n.Kind) })
		if !f.Agents {
			ents, edges = foldBrainNames(ents, edges)
		}
		// A picture of a few of many draws only what several of them share;
		// one of them all draws everything.
		if len(g.Projects) > 0 && g.Total > len(mems) {
			ents = brainShared(ents, edges, in)
			// In an order the user's other computers have too: the layout
			// starts from it.
			slices.SortFunc(ents, func(a, b BrainNode) int {
				return cmp.Or(strings.Compare(NormTitle(a.Title), NormTitle(b.Title)), strings.Compare(a.Kind, b.Kind))
			})
		}
		// A narrow read found only the edges that touch a memory; an edge
		// between two of its entities (a topic part_of a project) is read
		// once the entity set is known.
		if !bulk && len(ents) > 1 {
			extra, err := brainEdgesAmong(ctx, q, ents)
			if err != nil {
				return g, err
			}
			edges = append(edges, extra...)
		}
	}
	if f.Agents {
		allowed, err := BrainAgentNodes(ctx, q, nodeIDs(ents))
		if err != nil {
			return g, err
		}
		ents = slices.DeleteFunc(ents, func(n BrainNode) bool { return !allowed[n.ID] })
	}

	nodes := make([]BrainNode, 0, len(mems)+len(ents))
	nodes = append(nodes, mems...)
	nodes = append(nodes, ents...)
	at := make(map[int64]int, len(nodes))
	for i, n := range nodes {
		at[n.ID] = i
	}
	for _, e := range edges {
		i, okFrom := at[e.From]
		j, okTo := at[e.To]
		if !okFrom || !okTo {
			continue
		}
		nodes[i].Degree++
		nodes[j].Degree++
		g.Edges = append(g.Edges, e)
	}
	if err := markBrainVaults(ctx, q, nodes[:len(mems)]); err != nil {
		return g, err
	}
	g.Nodes = nodes
	return g, nil
}

// markBrainVaults fills Vault on the nodes that have a note source; one read
// for all of them, none while no vault is imported.
func markBrainVaults(ctx context.Context, q Querier, nodes []BrainNode) error {
	if len(nodes) == 0 {
		return nil
	}
	var has int
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM brain_vault_notes)`).Scan(&has); err != nil || has == 0 {
		return err
	}
	names, err := BrainNodeVaults(ctx, q, nodeIDs(nodes))
	if err != nil {
		return err
	}
	for i := range nodes {
		nodes[i].Vault = names[nodes[i].ID]
	}
	return nil
}

// brainHitNodes reads the matched memories, in the hits' order, with their
// rank and the words they matched.
func brainHitNodes(ctx context.Context, q Querier, cols string, hits []brainHit, terms []brainTerm) ([]BrainNode, error) {
	if len(hits) == 0 {
		return []BrainNode{}, nil
	}
	ids := make([]int64, len(hits))
	for i, h := range hits {
		ids[i] = h.id
	}
	rows, err := q.QueryContext(ctx, `SELECT `+cols+` FROM brain_nodes n WHERE n.id IN (SELECT value FROM json_each(?))`, idList(ids))
	if err != nil {
		return nil, err
	}
	got, err := scanBrainRows(rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]BrainNode, len(got))
	for _, n := range got {
		byID[n.ID] = n
	}
	out := make([]BrainNode, 0, len(hits))
	for _, h := range hits {
		if n, ok := byID[h.id]; ok {
			n.Rank, n.Close, n.Matched = h.rank, h.close, h.matched(terms)
			out = append(out, n)
		}
	}
	return out, nil
}

// brainBulkRead is the selection above which the graph read scans every edge
// instead of walking the indexes from each memory.
const brainBulkRead = 400

// idList renders ids as a JSON array for json_each, which keeps one bound
// parameter whatever the count (SQLite caps the number of parameters).
func idList(ids []int64) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(id, 10))
	}
	b.WriteByte(']')
	return b.String()
}

func nodeIDs(nodes []BrainNode) []int64 {
	out := make([]int64, len(nodes))
	for i, n := range nodes {
		out[i] = n.ID
	}
	return out
}

func scanEdges(rows *sql.Rows) ([]BrainEdge, error) {
	defer rows.Close()
	out := []BrainEdge{}
	for rows.Next() {
		var e BrainEdge
		if err := rows.Scan(&e.From, &e.To, &e.Kind, &e.Weight); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// brainEdgesTouching returns every edge with an end among the nodes, once.
func brainEdgesTouching(ctx context.Context, q Querier, nodes []BrainNode) ([]BrainEdge, error) {
	if len(nodes) == 0 {
		return nil, nil
	}
	list := idList(nodeIDs(nodes))
	rows, err := q.QueryContext(ctx, `
		SELECT e.src, e.dst, e.kind, e.weight FROM brain_edges e WHERE e.src IN (SELECT value FROM json_each(?))
		UNION
		SELECT e.src, e.dst, e.kind, e.weight FROM brain_edges e WHERE e.dst IN (SELECT value FROM json_each(?))`, list, list)
	if err != nil {
		return nil, err
	}
	return scanEdges(rows)
}

// brainEdgesAmong returns the edges whose both ends are among the nodes.
func brainEdgesAmong(ctx context.Context, q Querier, nodes []BrainNode) ([]BrainEdge, error) {
	list := idList(nodeIDs(nodes))
	rows, err := q.QueryContext(ctx, `SELECT e.src, e.dst, e.kind, e.weight FROM brain_edges e
		WHERE e.src IN (SELECT value FROM json_each(?)) AND e.dst IN (SELECT value FROM json_each(?))`, list, list)
	if err != nil {
		return nil, err
	}
	return scanEdges(rows)
}

func brainNodesByID(ctx context.Context, q Querier, ids []int64) ([]BrainNode, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n WHERE n.id IN (SELECT value FROM json_each(?))`, idList(ids))
	if err != nil {
		return nil, err
	}
	return scanBrainRows(rows)
}

// BrainLink is a neighbour of a node: the node, and the edge between them.
type BrainLink struct {
	Node BrainNode `json:"node"`
	Kind string    `json:"kind"`
	// Out is true when the edge goes from the node asked about to this one.
	Out    bool    `json:"out"`
	Weight float64 `json:"weight"`
}

// BrainNeighbours returns what a node is linked to, strongest first; for a
// project, what the topic of the same name is linked to as well.
func BrainNeighbours(ctx context.Context, q Querier, id int64, limit int) ([]BrainLink, error) {
	if limit <= 0 {
		limit = 200
	}
	twin, err := brainTwin(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if twin == 0 {
		twin = -1
	}
	rows, err := q.QueryContext(ctx, `
		SELECT `+brainCols+`, l.kind, l.out, l.weight FROM (
			SELECT dst AS other, kind, 1 AS out, weight FROM brain_edges WHERE src IN (?, ?)
			UNION ALL
			SELECT src AS other, kind, 0 AS out, weight FROM brain_edges WHERE dst IN (?, ?)
		) l JOIN brain_nodes n ON n.id = l.other
		ORDER BY l.weight DESC, n.created_at DESC LIMIT ?`, id, twin, id, twin, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrainLink{}
	seen := map[int64]bool{}
	for rows.Next() {
		var l BrainLink
		if err := rows.Scan(append(brainDest(&l.Node), &l.Kind, &l.Out, &l.Weight)...); err != nil {
			return nil, err
		}
		if twin > 0 && (l.Node.ID == id || l.Node.ID == twin || seen[l.Node.ID]) {
			continue
		}
		seen[l.Node.ID] = true
		out = append(out, l)
	}
	return out, rows.Err()
}

// BrainProjectCount is one project with how many memories it has.
type BrainProjectCount struct {
	Project string `json:"project"`
	Count   int    `json:"count"`
}

// BrainProjects lists the projects memories belong to, most memories first,
// for the screen's filter.
func BrainProjects(ctx context.Context, q Querier, agents ...bool) ([]BrainProjectCount, error) {
	cond := ""
	if len(agents) > 0 && agents[0] {
		cond = " AND " + brainMCPMayRead
	}
	rows, err := q.QueryContext(ctx, `SELECT project, COUNT(*) FROM brain_nodes n
 WHERE project != '' AND kind NOT IN ('topic','person','project')`+cond+`
 GROUP BY project ORDER BY COUNT(*) DESC, project LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrainProjectCount{}
	for rows.Next() {
		var p BrainProjectCount
		if err := rows.Scan(&p.Project, &p.Count); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// BrainEntityTitles returns the titles of the entities of a kind that the most
// edges reach, for the extraction to link new memories to what exists. A
// topic an import made from a vault whose notes may not reach agents is left
// out: its name is the user's own tag (ADR-079).
func BrainEntityTitles(ctx context.Context, q Querier, kind string, limit int) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT n.title FROM brain_nodes n
		WHERE n.kind = ? AND NOT `+brainEntityHidden+`
		ORDER BY (SELECT COUNT(*) FROM brain_edges e WHERE e.dst = n.id) DESC, n.updated_at DESC LIMIT ?`, kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// BrainNoteSource returns where an assistant note came from — its session,
// time and project — and its text, for a memory dropped from it. An event
// that is not main-thread prose is ErrBrainNotFound.
func BrainNoteSource(ctx context.Context, q Querier, eventID int64) (BrainSource, string, error) {
	var src BrainSource
	var text string
	err := q.QueryRowContext(ctx, `
		SELECT se.session_id, e.ts, COALESCE(se.project, ''), COALESCE(json_extract(e.payload, '$.text'), '')
		FROM events e LEFT JOIN sessions se ON se.sid = e.sid
		WHERE e.id = ? AND `+assistantTextWhere, eventID).Scan(&src.SessionID, &src.Ts, &src.Project, &text)
	if errors.Is(err, sql.ErrNoRows) {
		return src, "", ErrBrainNotFound
	}
	src.EventID = eventID
	return src, text, err
}

// SessionProject returns a session's project, ” when unknown.
func SessionProject(ctx context.Context, q Querier, sessionID string) (string, error) {
	var p string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(project, '') FROM sessions WHERE session_id = ?`, sessionID).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrBrainNotFound
	}
	return p, err
}

// BrainNodeByEvent returns the memory dropped in by hand from an event, if
// there is one: dropping the same answer twice keeps one memory.
func BrainNodeByEvent(ctx context.Context, q Querier, eventID int64) (BrainNode, error) {
	v, err := scanBrain(q.QueryRowContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.event_id = ? AND n.manual = 1 AND n.kind NOT IN ('topic','person','project') ORDER BY n.id LIMIT 1`, eventID))
	if errors.Is(err, sql.ErrNoRows) {
		return BrainNode{}, ErrBrainNotFound
	}
	return v, err
}
