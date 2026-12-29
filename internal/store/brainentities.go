package store

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"
)

// Named entities (migration 0099, ADR-112; 03-contracts.md § 2nd Brain,
// *Entities*): the people, products, companies, projects and services a
// read names. Each is an entity node — a person, else a topic, or the
// project node of that name when one exists — with entity_type set, its
// one-line description as its summary and its other names, in any script,
// as its keywords. A memory that names one has a mentions edge to it.

// Entity types a read may name.
const (
	EntityPerson  = "person"
	EntityProduct = "product"
	EntityCompany = "company"
	EntityProject = "project"
	EntityService = "service"
)

// BrainEntityTypes lists every entity type.
var BrainEntityTypes = []string{EntityPerson, EntityProduct, EntityCompany, EntityProject, EntityService}

// IsBrainEntityType reports whether t is an entity type.
func IsBrainEntityType(t string) bool { return slices.Contains(BrainEntityTypes, t) }

// BrainNamedEntity is one entity as a read names it.
type BrainNamedEntity struct {
	Name    string
	Type    string
	Aliases []string
	What    string
}

// brainEntityRow is an entity node as the index holds it.
type brainEntityRow struct {
	id         int64
	kind       string
	title      string
	summary    string
	entityType string
	keywords   BrainKeywords
	project    string
}

// BrainEntityIndex finds entity nodes by any of their names, folded
// (NormTitle): the title, and the keywords of a named entity (its aliases).
// Loaded once per read; Keep adds to it as it stores.
type BrainEntityIndex struct {
	rows   map[int64]*brainEntityRow
	byName map[string][]int64
}

// LoadBrainEntityIndex reads every entity node.
func LoadBrainEntityIndex(ctx context.Context, q Querier) (*BrainEntityIndex, error) {
	rows, err := q.QueryContext(ctx, `SELECT n.id, n.kind, n.title, n.summary, n.entity_type, n.keywords, n.project
		FROM brain_nodes n WHERE n.kind IN ('topic','person','project')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ix := &BrainEntityIndex{rows: map[int64]*brainEntityRow{}, byName: map[string][]int64{}}
	for rows.Next() {
		r := &brainEntityRow{}
		if err := rows.Scan(&r.id, &r.kind, &r.title, &r.summary, &r.entityType, &r.keywords, &r.project); err != nil {
			return nil, err
		}
		ix.put(r)
	}
	return ix, rows.Err()
}

func (ix *BrainEntityIndex) put(r *brainEntityRow) {
	ix.rows[r.id] = r
	for _, n := range r.names() {
		if !slices.Contains(ix.byName[n], r.id) {
			ix.byName[n] = append(ix.byName[n], r.id)
		}
	}
}

// names are the row's folded names: its title, and its aliases when it is
// a named entity (a plain topic's keywords are none).
func (r *brainEntityRow) names() []string {
	out := []string{NormTitle(r.title)}
	if r.entityType != "" {
		for _, k := range r.keywords {
			if n := NormTitle(k); n != "" && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// entityKindFor is the node kind a new entity of type t is made as.
func entityKindFor(t string) string {
	if t == EntityPerson {
		return BrainPerson
	}
	return BrainTopic
}

// find picks the node an entity is: one of its kind whose title is its
// name, else a project node of that name, else any entity whose title is
// its name, else one with any of its names among its own.
func (ix *BrainEntityIndex) find(e BrainNamedEntity) *brainEntityRow {
	name := NormTitle(e.Name)
	want := entityKindFor(e.Type)
	var byTitle []*brainEntityRow
	for _, id := range ix.byName[name] {
		if r := ix.rows[id]; NormTitle(r.title) == name {
			byTitle = append(byTitle, r)
		}
	}
	order := []string{want, BrainProject, BrainPerson, BrainTopic}
	if e.Type == EntityProject {
		order = []string{BrainProject, BrainTopic, BrainPerson}
	}
	for _, k := range order {
		for _, r := range byTitle {
			if r.kind == k {
				return r
			}
		}
	}
	for _, n := range append([]string{name}, e.Aliases...) {
		for _, id := range ix.byName[NormTitle(n)] {
			if r := ix.rows[id]; r.entityType != "" || r.kind == BrainPerson {
				return r
			}
		}
	}
	return nil
}

// Keep stores a named entity and returns its node id, created when it is
// new. An existing one gains the type when it had none, the description
// when it had none, and the aliases it lacked (at most BrainKeywordsMax).
// ErrBrainInvalid for an unknown type or a name that folds to nothing.
func (ix *BrainEntityIndex) Keep(ctx context.Context, q Querier, e BrainNamedEntity, runID, now int64) (int64, bool, error) {
	e.Name = strings.Join(strings.Fields(e.Name), " ")
	if !IsBrainEntityType(e.Type) {
		return 0, false, brainInvalid("unknown entity type")
	}
	if NormTitle(e.Name) == "" {
		return 0, false, brainInvalid("an entity needs a name")
	}
	e.What = strings.Join(strings.Fields(e.What), " ")
	if r := ix.find(e); r != nil {
		return r.id, false, ix.merge(ctx, q, r, e, now)
	}
	n, created, err := InsertBrainNode(ctx, q, BrainNode{
		Kind: entityKindFor(e.Type), Title: e.Name, Summary: e.What, RunID: runID,
		Keywords: entityAliases(e.Name, nil, e.Aliases), EntityType: e.Type,
	}, now)
	if err != nil {
		return 0, false, err
	}
	ix.put(&brainEntityRow{id: n.ID, kind: n.Kind, title: n.Title, summary: n.Summary, entityType: n.EntityType, keywords: n.Keywords})
	return n.ID, created, nil
}

// Mirror stores an entity as the home of this brain has it, for one of its
// readers: found by its own name alone, never by an alias, so a memory is
// linked here to what it is linked to there. A topic here that is a project
// there becomes one; a project here answers for a topic of its name.
func (ix *BrainEntityIndex) Mirror(ctx context.Context, q Querier, n BrainSyncNode, now int64) (int64, bool, error) {
	name := NormTitle(n.Title)
	order := []string{n.Kind}
	switch n.Kind {
	case BrainTopic:
		order = append(order, BrainProject)
	case BrainProject:
		order = append(order, BrainTopic)
	}
	for _, k := range order {
		for _, id := range ix.byName[name] {
			r := ix.rows[id]
			if r.kind != k || NormTitle(r.title) != name {
				continue
			}
			if n.Kind == BrainProject && r.kind == BrainTopic {
				if _, err := q.ExecContext(ctx, `UPDATE brain_nodes SET kind = 'project' WHERE id = ?`, r.id); err != nil {
					return 0, false, err
				}
				r.kind = BrainProject
			}
			if !IsBrainEntityType(n.EntityType) {
				return r.id, false, nil
			}
			return r.id, false, ix.merge(ctx, q, r, BrainNamedEntity{Name: n.Title, Type: n.EntityType, Aliases: n.Keywords, What: n.Summary}, now)
		}
	}
	v := BrainNode{Kind: n.Kind, Title: n.Title, Summary: n.Summary, Source: BrainSource{Project: n.Project}, Manual: n.Manual}
	if IsBrainEntityType(n.EntityType) {
		v.EntityType, v.Keywords = n.EntityType, entityAliases(n.Title, nil, n.Keywords)
	}
	nn, created, err := InsertBrainNode(ctx, q, v, now)
	if err != nil {
		return 0, false, err
	}
	ix.put(&brainEntityRow{id: nn.ID, kind: nn.Kind, title: nn.Title, summary: nn.Summary, entityType: nn.EntityType, keywords: nn.Keywords, project: nn.Source.Project})
	return nn.ID, created, nil
}

// entityAliases is the aliases an entity keeps: what it had, then the new
// ones, never its own title, cleaned as keywords are.
func entityAliases(title string, had BrainKeywords, more []string) BrainKeywords {
	self := FoldSearch(NormTitle(title))
	var all []string
	for _, a := range append(slices.Clone([]string(had)), more...) {
		if FoldSearch(NormTitle(a)) != self {
			all = append(all, a)
		}
	}
	return CleanBrainKeywords(all)
}

// merge brings what a read said of an entity into its node.
func (ix *BrainEntityIndex) merge(ctx context.Context, q Querier, r *brainEntityRow, e BrainNamedEntity, now int64) error {
	typ, summary, kw := r.entityType, r.summary, r.keywords
	if typ == "" {
		typ = e.Type
	}
	if strings.TrimSpace(summary) == "" && e.What != "" {
		summary = e.What
	}
	aliases := []string{e.Name}
	aliases = append(aliases, e.Aliases...)
	if r.entityType == "" {
		// A plain topic's keywords were never aliases; there are none.
		kw = nil
	}
	kw2 := entityAliases(r.title, kw, aliases)
	if typ == r.entityType && summary == r.summary && slices.Equal(kw2, r.keywords) {
		return nil
	}
	summary, kw2 = redactEntity(summary, kw2)
	summary = ClipRunes(summary, BrainSummaryRunes)
	cur := BrainNode{ID: r.id, Kind: r.kind, Title: r.title, Summary: summary, Keywords: kw2, Source: BrainSource{Project: r.project}}
	extra, err := brainSearchExtra(ctx, q, cur)
	if err != nil {
		return err
	}
	doc := summary
	if extra != "" {
		doc += "\n" + extra
	}
	if _, err := q.ExecContext(ctx, `UPDATE brain_nodes SET entity_type = ?, summary = ?, keywords = ?, search = ?, updated_at = ? WHERE id = ?`,
		typ, summary, kw2.String(), BrainSearchDoc(r.title, doc, r.project, kw2...), now, r.id); err != nil {
		return err
	}
	r.entityType, r.summary, r.keywords = typ, summary, kw2
	ix.put(r)
	return nil
}

// redactEntity runs the privacy filter over what a read adds to an entity.
func redactEntity(summary string, kw BrainKeywords) (string, BrainKeywords) {
	_, s, k, _ := redactBrain("", summary, kw)
	return s, CleanBrainKeywords(k)
}

// Names are an entity's names as written: its title, then its aliases.
func (ix *BrainEntityIndex) Names(id int64) []string {
	r := ix.rows[id]
	if r == nil {
		return nil
	}
	out := []string{r.title}
	if r.entityType != "" {
		out = append(out, r.keywords...)
	}
	return out
}

// BrainNamesText reports whether folded text names name: the name, folded,
// is a whole word or run of words of it.
func BrainNamesText(foldedText, name string) bool {
	n := foldLine(name)
	return n != "" && wordIn(foldedText, n) == matchWhole
}

// Cross-project context in a read (ADR-112): the named entities a chunk
// names, and what other projects keep about them.
const (
	// BrainCrossEntities is the most entities a read is shown.
	BrainCrossEntities = 8
	// BrainCrossPerEntity is the most memories shown per entity.
	BrainCrossPerEntity = 3
	// BrainCrossMemories is the most memories shown in all.
	BrainCrossMemories = 12
	// brainCrossPhraseWords is the longest name, in words, looked for.
	brainCrossPhraseWords = 4
	// brainCrossNameRunes is the shortest name looked for.
	brainCrossNameRunes = 3
)

// BrainCross is what a read is shown of other projects.
type BrainCross struct {
	Entities []BrainNode
	Memories []BrainNode
}

// BrainCrossFor finds the entities text names — named entities, people and
// projects, never a plain topic, never project itself, never one an import
// made from a vault whose notes may not reach agents — most memories first,
// and the newest current memories of other projects linked to each.
func BrainCrossFor(ctx context.Context, q Querier, text, project string) (BrainCross, error) {
	var out BrainCross
	phrases := map[string]bool{}
	var words []string
	eachToken(FoldSearch(text), func(t string) bool {
		words = append(words, t)
		return true
	})
	for i := range words {
		for n := 1; n <= brainCrossPhraseWords && i+n <= len(words); n++ {
			phrases[strings.Join(words[i:i+n], " ")] = true
		}
	}
	if len(phrases) == 0 {
		return out, nil
	}
	self := recallPhrase(project)
	rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_nodes n
		WHERE n.kind IN ('topic','person','project') AND (n.entity_type != '' OR n.kind != 'topic') AND NOT `+brainEntityHidden)
	if err != nil {
		return out, err
	}
	all, err := scanBrainRows(rows)
	if err != nil {
		return out, err
	}
	var hit []BrainNode
	for _, n := range all {
		names := []string{n.Title}
		if n.EntityType != "" {
			names = append(names, n.Keywords...)
		}
		for _, name := range names {
			p := recallPhrase(name)
			if p == "" || p == self || utf8.RuneCountInString(p) < brainCrossNameRunes || brainRecallStop(p) || !phrases[p] {
				continue
			}
			hit = append(hit, n)
			break
		}
	}
	if len(hit) == 0 {
		return out, nil
	}
	degree := map[int64]int{}
	for _, n := range hit {
		var d int
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_edges WHERE dst = ? AND kind IN ('part_of','mentions')`, n.ID).Scan(&d); err != nil {
			return out, err
		}
		degree[n.ID] = d
	}
	slices.SortStableFunc(hit, func(a, b BrainNode) int { return degree[b.ID] - degree[a.ID] })
	if len(hit) > BrainCrossEntities {
		hit = hit[:BrainCrossEntities]
	}
	out.Entities = hit
	seen := map[int64]bool{}
	for _, e := range hit {
		if len(out.Memories) >= BrainCrossMemories {
			break
		}
		rows, err := q.QueryContext(ctx, `SELECT `+brainCols+` FROM brain_edges e JOIN brain_nodes n ON n.id = e.src
			WHERE e.dst = ? AND e.kind IN ('part_of','mentions') AND n.project != ?
			  AND n.kind NOT IN ('topic','person','project') AND `+brainAgentsMayRead+` AND `+brainNotSuperseded+`
			ORDER BY n.created_at DESC LIMIT ?`, e.ID, project, BrainCrossPerEntity+BrainCrossMemories)
		if err != nil {
			return out, err
		}
		mems, err := scanBrainRows(rows)
		if err != nil {
			return out, err
		}
		took := 0
		for _, m := range mems {
			if took == BrainCrossPerEntity || len(out.Memories) >= BrainCrossMemories {
				break
			}
			if seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			out.Memories = append(out.Memories, m)
			took++
		}
	}
	return out, nil
}
