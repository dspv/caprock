package store

import (
	"cmp"
	"context"
	"slices"
)

// BrainSampleMax is the most memories a sample may ask for.
const BrainSampleMax = 500

const (
	// brainSampleNewest is how many of the newest memories a sample always
	// holds, so one that lands is seen to land.
	brainSampleNewest = 3
	// brainSampleShared is how many of a sample's memories an entity must
	// hold to be drawn: one memory's own topics are clutter at that size,
	// and a hub with one memory drifts off and shrinks the rest.
	brainSampleShared = 3
)

// brainSampleRow is what choosing a sample needs of a memory.
type brainSampleRow struct {
	id      int64
	project string
}

// brainSample picks n of rows (newest first): each project in proportion to
// its memories, by largest remainder. The newest few are always among them;
// the rest are chosen by a hash of their id, so the same memories are chosen
// again on the next read and one that lands moves little.
func brainSample(rows []brainSampleRow, n int) (ids []int64, projects []BrainProjectCount) {
	by := map[string][]int64{}
	for _, r := range rows {
		by[r.project] = append(by[r.project], r.id)
	}
	for p, l := range by {
		projects = append(projects, BrainProjectCount{Project: p, Count: len(l)})
	}
	slices.SortFunc(projects, func(a, b BrainProjectCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Project, b.Project))
	})
	if len(rows) <= n {
		for _, r := range rows {
			ids = append(ids, r.id)
		}
		return ids, projects
	}
	quota := make(map[string]int, len(projects))
	left := n
	for _, p := range projects {
		quota[p.Project] = n * p.Count / len(rows)
		left -= quota[p.Project]
	}
	rest := slices.Clone(projects) // biggest first, so a tie goes to the bigger
	slices.SortStableFunc(rest, func(a, b BrainProjectCount) int {
		return cmp.Compare(n*b.Count%len(rows), n*a.Count%len(rows))
	})
	for _, p := range rest[:left] {
		quota[p.Project]++
	}
	newest := map[int64]bool{}
	for _, r := range rows[:min(brainSampleNewest, n)] {
		newest[r.id] = true
		ids = append(ids, r.id)
		if quota[r.project] > 0 {
			quota[r.project]--
			continue
		}
		// A project too small for a place of its own: the biggest gives one.
		for _, p := range projects {
			if quota[p.Project] > 0 {
				quota[p.Project]--
				break
			}
		}
	}
	mix := func(id int64) uint64 { return uint64(id) * 0x9E3779B97F4A7C15 }
	for _, p := range projects {
		l := slices.DeleteFunc(by[p.Project], func(id int64) bool { return newest[id] })
		slices.SortFunc(l, func(a, b int64) int { return cmp.Compare(mix(a), mix(b)) })
		ids = append(ids, l[:min(quota[p.Project], len(l))]...)
	}
	return ids, projects
}

// sampleBrain reads the memories of a sample of n, chosen from those one
// read of the whole graph returns (BrainGraphMax), so that a small picture
// has the shape and the proportions of the large one.
func sampleBrain(ctx context.Context, q Querier, cond, order string, args []any, n int, summaries bool) ([]BrainNode, []BrainProjectCount, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, project FROM (
		SELECT n.id, n.project, n.created_at FROM brain_nodes n WHERE `+cond+` ORDER BY `+order+` LIMIT ?)
		ORDER BY created_at DESC, id DESC`, append(slices.Clone(args), BrainGraphMax)...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var all []brainSampleRow
	for rows.Next() {
		var r brainSampleRow
		if err := rows.Scan(&r.id, &r.project); err != nil {
			return nil, nil, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	ids, projects := brainSample(all, n)
	mems, err := brainNodesByID(ctx, q, ids)
	if err != nil {
		return nil, nil, err
	}
	slices.SortFunc(mems, func(a, b BrainNode) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	if !summaries {
		for i := range mems {
			mems[i].Summary = ""
		}
	}
	return mems, projects, nil
}

// brainShared keeps the entities that hold at least brainSampleShared of the
// memories in.
func brainShared(ents []BrainNode, edges []BrainEdge, in map[int64]bool) []BrainNode {
	holds := map[int64]map[int64]bool{}
	add := func(mem, ent int64) {
		if !in[mem] || in[ent] {
			return
		}
		if holds[ent] == nil {
			holds[ent] = map[int64]bool{}
		}
		holds[ent][mem] = true
	}
	for _, e := range edges {
		add(e.From, e.To)
		add(e.To, e.From)
	}
	return slices.DeleteFunc(ents, func(n BrainNode) bool { return len(holds[n.ID]) < brainSampleShared })
}
