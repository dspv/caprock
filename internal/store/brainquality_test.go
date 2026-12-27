package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The quality of 2nd Brain's search, on questions whose answers are known.
//
// testdata/brain-search holds a small memory (memories.json), what a person
// or an agent would ask it (questions.json) and prompts a session sends
// (prompts.json). A question passes when every memory it wants is among the
// first brainQualityTop. One marked "misses" is a known gap, kept in the set
// so it is measured rather than forgotten: when a change closes it, the test
// says to drop the mark. The file is ours, written by hand: it says whether
// a change to the search made it better or worse, not how good it is on
// somebody's own memories.

const (
	brainQualityTop = 5
	// brainQualityFirst is how many questions have their answer first of
	// all: fewer is a worse order, more is a figure to raise here.
	brainQualityFirst = 44
)

type qualityMemory struct {
	Key, Kind, Title, Summary, Project, Replaces string
	Keywords, Topics, People                     []string
}

type qualityQuestion struct {
	Q      string
	Want   []string
	Why    string
	Misses bool
}

type qualityPrompt struct {
	Prompt, Project, Why string
	Want                 []string
}

func readQuality(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "brain-search", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// qualityBrain is a store holding memories.json, and each memory's key by id.
func qualityBrain(t *testing.T) (*Store, map[int64]string) {
	t.Helper()
	var ms []qualityMemory
	readQuality(t, "memories.json", &ms)
	s := openTest(t)
	ctx := context.Background()
	keys, ids := map[int64]string{}, map[string]int64{}
	link := func(from int64, kind, title, edge string) {
		n := mustBrain(t, s, BrainNode{Kind: kind, Title: title})
		if err := LinkBrain(ctx, s.db, from, n.ID, edge, 1, 1); err != nil {
			t.Fatal(err)
		}
	}
	for i, m := range ms {
		if ids[m.Key] != 0 {
			t.Fatalf("two memories called %q", m.Key)
		}
		n := mustBrain(t, s, BrainNode{Kind: m.Kind, Title: m.Title, Summary: m.Summary, Keywords: m.Keywords,
			Source: BrainSource{SessionID: "quality-" + m.Key, Project: m.Project, Ts: int64(i+1) * 1000}})
		ids[m.Key], keys[n.ID] = n.ID, m.Key
		for _, topic := range m.Topics {
			link(n.ID, "topic", topic, EdgePartOf)
		}
		for _, p := range m.People {
			link(n.ID, "person", p, EdgeMentions)
		}
		if m.Replaces != "" {
			if err := BrainSupersede(ctx, s.db, n.ID, ids[m.Replaces], 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s, keys
}

func TestBrainSearchAnswersTheKnownQuestions(t *testing.T) {
	s, keys := qualityBrain(t)
	var qs []qualityQuestion
	readQuality(t, "questions.json", &qs)
	first, found, mrr := 0, 0, 0.0
	for _, q := range qs {
		g, err := ReadBrainGraph(context.Background(), s.db, BrainFilter{Query: q.Q})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, n := range g.Nodes {
			if k, ok := keys[n.ID]; ok {
				got = append(got, k)
			}
		}
		worst := 0
		for _, w := range q.Want {
			i := slices.Index(got, w)
			if i < 0 {
				i = len(keys)
			}
			worst = max(worst, i)
		}
		if i := slices.Index(got, q.Want[0]); i >= 0 {
			mrr += 1 / float64(i+1)
			if i == 0 {
				first++
			}
		}
		ok := worst < brainQualityTop
		if ok {
			found++
		}
		top := strings.Join(got[:min(len(got), brainQualityTop)], ", ")
		switch {
		case ok && q.Misses:
			t.Errorf("%q now finds %v: drop its \"misses\" in questions.json", q.Q, q.Want)
		case !ok && !q.Misses:
			t.Errorf("%q (%s) wants %v in the first %d, got: %s", q.Q, q.Why, q.Want, brainQualityTop, top)
		}
	}
	if first != brainQualityFirst {
		t.Errorf("%d questions have their answer first, %d before this change", first, brainQualityFirst)
	}
	t.Logf("%d questions: %d found in the first %d, %d first, mean reciprocal rank %.3f",
		len(qs), found, brainQualityTop, first, mrr/float64(len(qs)))
}

func TestPromptRecallBringsTheKnownMemories(t *testing.T) {
	s, keys := qualityBrain(t)
	ctx := context.Background()
	var ps []qualityPrompt
	readQuality(t, "prompts.json", &ps)
	v, err := BuildBrainRecallVocab(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		pick, err := BrainRecall(ctx, s.db, v.Match(BrainRecallAsk{Prompt: p.Prompt, Project: p.Project}), p.Project)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, n := range pick.Memories {
			got = append(got, keys[n.ID])
		}
		want := slices.Clone(p.Want)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q (%s) brought %v, want %v", p.Prompt, p.Why, got, want)
		}
	}
}
