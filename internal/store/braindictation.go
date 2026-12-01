package store

import (
	"context"
	"strings"
)

// The names 2nd Brain knows, for the phone's dictation (GET
// /v1/brain/dictation; 03-contracts.md § 2nd Brain, *Names for dictation*):
// the named entities a read found and the people it linked, the current
// project's first, then the most used. The iPhone app hands them to Apple's
// recogniser as words to expect, so a product name is heard as written.

const (
	// BrainDictationDefault is how many names a read returns unless asked.
	BrainDictationDefault = 40
	// BrainDictationMax is the most a read returns.
	BrainDictationMax = 100
)

// BrainDictationName is one name as dictation is given it.
type BrainDictationName struct {
	Name string `json:"name"`
	// Type is the entity type, or "person" for a person no read typed.
	Type string `json:"type"`
	// Uses is how many memories name it or are part of it.
	Uses int `json:"uses"`
	// Here is true when a memory of the asked project names it, or the
	// entity is that project's own.
	Here bool `json:"here,omitempty"`
}

// BrainDictationNames returns at most limit names: the named entities and
// the people, never a plain topic, never one an import made from a vault
// whose notes may not reach agents, nor one whose own project is in skip
// (*What is never read*). The ones project's memories name come first,
// then by how many memories name each, then the most recently changed.
// project "" prefers none.
func BrainDictationNames(ctx context.Context, q Querier, project string, limit int, skip []string) ([]BrainDictationName, error) {
	if limit <= 0 {
		limit = BrainDictationDefault
	}
	limit = min(limit, BrainDictationMax)
	here := project
	if here == "" {
		// Matches no project, so nothing counts as here.
		here = "\x00"
	}
	args := []any{here, here}
	skipSQL := ""
	if len(skip) > 0 {
		skipSQL = ` AND n.project NOT IN (?` + strings.Repeat(`,?`, len(skip)-1) + `)`
		for _, p := range skip {
			args = append(args, p)
		}
	}
	args = append(args, limit)
	rows, err := q.QueryContext(ctx, `SELECT n.title, n.entity_type, COUNT(m.id) AS uses,
		  COALESCE(SUM(m.project = ?), 0) + (n.project = ?) AS here
		FROM brain_nodes n
		LEFT JOIN brain_edges e ON e.dst = n.id AND e.kind IN ('mentions','part_of')
		LEFT JOIN brain_nodes m ON m.id = e.src AND m.kind IN ('idea','decision','finding','question','note')
		WHERE n.kind IN ('topic','person','project') AND (n.entity_type != '' OR n.kind = 'person') AND NOT `+brainEntityHidden+skipSQL+`
		GROUP BY n.id
		ORDER BY here > 0 DESC, uses DESC, n.updated_at DESC, n.id
		LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrainDictationName{}
	for rows.Next() {
		var (
			n     BrainDictationName
			hereN int
		)
		if err := rows.Scan(&n.Name, &n.Type, &n.Uses, &hereN); err != nil {
			return nil, err
		}
		if n.Type == "" {
			n.Type = EntityPerson
		}
		n.Here = hereN > 0
		out = append(out, n)
	}
	return out, rows.Err()
}
