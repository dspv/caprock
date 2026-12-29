package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

// A sample keeps the projects' proportions, holds the newest memories, and is
// the same on the next read.
func TestBrainSampleKeepsTheProportions(t *testing.T) {
	var rows []brainSampleRow
	for i := 1000; i > 0; i-- { // newest first
		p := "big"
		switch {
		case i > 995:
			p = "tiny" // the newest, five of a thousand
		case i%10 < 3:
			p = "middle"
		case i%10 == 3:
			p = "small"
		}
		rows = append(rows, brainSampleRow{id: int64(i), project: p})
	}
	ids, projects := brainSample(rows, 60)
	if len(ids) != 60 || len(slices.Compact(slices.Sorted(slices.Values(ids)))) != 60 {
		t.Fatalf("%d memories, want 60 different ones", len(ids))
	}
	of := map[int64]string{}
	for _, r := range rows {
		of[r.id] = r.project
	}
	got := map[string]int{}
	for _, id := range ids {
		got[of[id]]++
	}
	for _, p := range projects {
		want := 60 * p.Count / 1000
		if p.Project == "tiny" {
			want = brainSampleNewest
		}
		if d := got[p.Project] - want; d < -brainSampleNewest || d > 1 {
			t.Errorf("%s: %d of 60, it has %d of 1000", p.Project, got[p.Project], p.Count)
		}
	}
	if !slices.Equal(ids[:3], []int64{1000, 999, 998}) {
		t.Errorf("newest = %v", ids[:3])
	}
	if projects[0].Project != "big" || projects[len(projects)-1].Project != "tiny" {
		t.Errorf("projects = %v", projects)
	}
	again, _ := brainSample(rows, 60)
	if !slices.Equal(ids, again) {
		t.Error("another read chose other memories")
	}
	// One more lands: the picture keeps nearly all of itself.
	grown, _ := brainSample(append([]brainSampleRow{{id: 1001, project: "big"}}, rows...), 60)
	kept := 0
	for _, id := range grown {
		if slices.Contains(ids, id) {
			kept++
		}
	}
	if kept < 55 || grown[0] != 1001 {
		t.Errorf("%d of 60 kept after one landed, newest %d", kept, grown[0])
	}
}

func TestBrainSampleEdges(t *testing.T) {
	if ids, ps := brainSample(nil, 60); len(ids) != 0 || len(ps) != 0 {
		t.Errorf("of nothing: %v %v", ids, ps)
	}
	rows := []brainSampleRow{{id: 3, project: "a"}, {id: 2, project: ""}, {id: 1, project: "b"}}
	if ids, _ := brainSample(rows, 3); !slices.Equal(ids, []int64{3, 2, 1}) {
		t.Errorf("all of a small one: %v", ids)
	}
	if ids, _ := brainSample(rows, 1); !slices.Equal(ids, []int64{3}) {
		t.Errorf("one of three: %v", ids)
	}
	if ids, _ := brainSample(rows, 2); len(ids) != 2 {
		t.Errorf("two of three: %v", ids)
	}
}

// The graph of a sample: an entity several of its memories share is drawn, one
// memory's own is not; a brain smaller than the sample is drawn whole.
func TestBrainGraphOfASample(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	err := s.WithTx(ctx, func(q Querier) error {
		shared, _, err := InsertBrainNode(ctx, q, BrainNode{Kind: BrainTopic, Title: "shared"}, 1)
		if err != nil {
			return err
		}
		for i := range 40 {
			own, _, err := InsertBrainNode(ctx, q, BrainNode{Kind: BrainTopic, Title: fmt.Sprintf("own %d", i)}, 1)
			if err != nil {
				return err
			}
			n, _, err := InsertBrainNode(ctx, q, BrainNode{Kind: BrainDecision, Title: fmt.Sprintf("memory %d", i), Summary: "why",
				Source: BrainSource{Project: []string{"a", "a", "a", "b"}[i%4]}}, int64(i+1))
			if err != nil {
				return err
			}
			for _, t := range []int64{shared.ID, own.ID} {
				if err := LinkBrain(ctx, q, n.ID, t, EdgePartOf, 1, 1); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func(n int) (mems, topics []BrainNode, g BrainGraph) {
		t.Helper()
		g, err := ReadBrainGraph(ctx, s.db, BrainFilter{Sample: n, Limit: 30})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range g.Nodes {
			if x.Kind == BrainTopic {
				topics = append(topics, x)
			} else {
				mems = append(mems, x)
			}
		}
		return mems, topics, g
	}
	mems, topics, g := read(12)
	if len(mems) != 12 || g.Total != 40 || len(g.Edges) != 12 {
		t.Errorf("%d memories of %d, %d edges", len(mems), g.Total, len(g.Edges))
	}
	if len(topics) != 1 || topics[0].Title != "shared" {
		t.Errorf("topics = %v", topics)
	}
	if mems[0].Title != "memory 39" || mems[0].Summary != "" {
		t.Errorf("first = %+v", mems[0])
	}
	if want := []BrainProjectCount{{"a", 30}, {"b", 10}}; !slices.Equal(g.Projects, want) {
		t.Errorf("projects = %v", g.Projects)
	}
	if mems, topics, _ := read(60); len(mems) != 40 || len(topics) != 41 {
		t.Errorf("a small brain: %d memories, %d topics", len(mems), len(topics))
	}
}
