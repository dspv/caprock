package brain

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// cyrVoxDei is the product's name in Cyrillic, written as escapes: the
// repository is English only and `make lang-check` rejects Cyrillic.
const cyrVoxDei = "\u0412\u043e\u043a\u0441\u0414\u0435\u0439"

func namesAnswer(Request) (Result, error) {
	return Result{
		Memories: []Memory{
			{Kind: "decision", Title: "VoxDei asks for the voice sample first", Summary: "Users drop off later otherwise.", Topics: []string{"onboarding"},
				Keywords: []string{"voxdei", "onboarding"}},
			{Kind: "finding", Title: "The sample is 30 seconds long", Summary: "Shorter ones fail the model.", Topics: []string{"onboarding"}},
		},
		Entities: []Entity{
			{Name: "VoxDei", Type: "product", Aliases: []string{cyrVoxDei}, What: "A voice app for onboarding.", Memories: []int{1}},
			{Name: "Mikita Ostrova", Type: "person", What: "Designs the onboarding."},
			{Name: "React", Type: "product"},
			{Name: "Something", Type: "library"},
		},
		TokensIn: 4000, TokensOut: 300,
	}, nil
}

func entityByTitle(t *testing.T, st *store.Store, title string) (store.BrainNode, []store.BrainLink) {
	t.Helper()
	g, err := store.ReadBrainGraph(context.Background(), st.DB(), store.BrainFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range g.Nodes {
		if n.Title == title && store.IsBrainEntity(n.Kind) {
			links, err := store.BrainNeighbours(context.Background(), st.DB(), n.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			full, err := store.GetBrainNode(context.Background(), st.DB(), n.ID)
			if err != nil {
				t.Fatal(err)
			}
			return full, links
		}
	}
	return store.BrainNode{}, nil
}

func TestAReadKeepsTheNamesItGives(t *testing.T) {
	e := newEnv(t, namesAnswer)
	e.session(t, "s1", "zen-onboard-1", 20*time.Minute, [2]string{"How does VoxDei onboarding work?", long}, [2]string{"And the sample?", long})
	if _, err := e.eng.Wake(context.Background()); err != nil || e.calls != 1 {
		t.Fatalf("wake: calls %d, %v", e.calls, err)
	}
	if !strings.Contains(e.reqs[0].System, "Entities:") || !strings.Contains(Schema, `"entities"`) {
		t.Error("the read does not ask for entities")
	}
	vox, links := entityByTitle(t, e.st, "VoxDei")
	if vox.ID == 0 || vox.EntityType != store.EntityProduct || vox.Summary != "A voice app for onboarding." || !slices.Contains([]string(vox.Keywords), cyrVoxDei) {
		t.Fatalf("product: %+v", vox)
	}
	// The first memory names it in its title, the second by index.
	mentions := 0
	for _, l := range links {
		if l.Kind == store.EdgeMentions && !l.Out {
			mentions++
		}
	}
	if mentions != 2 {
		t.Errorf("mentions edges = %d, want 2: %+v", mentions, links)
	}
	if p, _ := entityByTitle(t, e.st, "Mikita Ostrova"); p.Kind != store.BrainPerson {
		t.Errorf("person: %+v", p)
	}
	// The stop-list and an unknown type leave names out.
	if n, _ := entityByTitle(t, e.st, "React"); n.ID != 0 {
		t.Errorf("a library was kept: %+v", n)
	}
	if n, _ := entityByTitle(t, e.st, "Something"); n.ID != 0 {
		t.Errorf("an unknown type was kept: %+v", n)
	}
}

// A read that keeps no memory still keeps the names it gave.
func TestAnEntityIsKeptWithoutAMemory(t *testing.T) {
	e := newEnv(t, func(Request) (Result, error) {
		return Result{Entities: []Entity{{Name: "Acme Corp", Type: "company", What: "The client."}}, TokensIn: 10}, nil
	})
	e.session(t, "s1", "acme-api", 20*time.Minute, [2]string{"Who is Acme Corp?", long})
	if _, err := e.eng.Wake(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n, _ := entityByTitle(t, e.st, "Acme Corp"); n.EntityType != store.EntityCompany {
		t.Fatalf("company: %+v", n)
	}
}

// A chunk that names an entity other projects know is shown their
// memories with ids, and an answer may link to those ids.
func TestAReadIsShownOtherProjectsMemoriesOfItsNames(t *testing.T) {
	var asked string
	e := newEnv(t, func(r Request) (Result, error) {
		asked = r.Prompt
		return Result{}, nil
	})
	ctx := context.Background()
	db := e.st.DB()
	ix, err := store.LoadBrainEntityIndex(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	vox, _, err := ix.Keep(ctx, db, store.BrainNamedEntity{Name: "VoxDei", Type: store.EntityProduct, Aliases: []string{cyrVoxDei}, What: "A voice app."}, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: store.BrainFinding, Title: "VoxDei needs a 30 second sample", Source: store.BrainSource{Project: "zen-onboard-1"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkBrain(ctx, db, m.ID, vox, store.EdgeMentions, 1, 1); err != nil {
		t.Fatal(err)
	}
	e.session(t, "s1", "caprock", 20*time.Minute, [2]string{"Does " + cyrVoxDei + " work on the phone?", long})
	if _, err := e.eng.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "Known names this session mentions") || !strings.Contains(asked, "VoxDei (product; "+cyrVoxDei+") — A voice app.") {
		t.Errorf("no known names in the prompt:\n%s", asked)
	}
	if !strings.Contains(asked, "[zen-onboard-1]: VoxDei needs a 30 second sample") {
		t.Errorf("no other project's memory in the prompt:\n%s", asked)
	}

	in := BuildInputKnown("caprock", nil, Known{Cross: store.BrainCross{Memories: []store.BrainNode{m}}}, nil)
	if !in.Shown[m.ID] || in.Decisions[m.ID] {
		t.Error("a cross-project memory must be linkable and never supersedable")
	}
}

// A long pasted prompt is sent whole up to promptChars, not cut at 2,000.
func TestALongPasteIsSent(t *testing.T) {
	paste := strings.Repeat("Section about the pricing model and its tiers. ", 200) // 9,400 chars
	in := BuildInput("p", nil, []store.BrainPassage{{EventID: 1, User: true, Text: paste}})
	if !strings.Contains(in.Prompt, strings.TrimSpace(paste)) {
		t.Errorf("the paste was clipped: prompt has %d chars", len(in.Prompt))
	}
	over := strings.Repeat("x", promptChars+500)
	in = BuildInput("p", nil, []store.BrainPassage{{EventID: 1, User: true, Text: over}})
	if strings.Contains(in.Prompt, over) {
		t.Error("a prompt past promptChars was sent whole")
	}
}

// One malformed entity costs the read neither its memories nor the other
// entities.
func TestAMalformedEntityIsLeftOut(t *testing.T) {
	raw := `{"type":"result","is_error":false,"result":"","structured_output":{"memories":[{"kind":"finding","title":"A","summary":"B","topics":[],"keywords":[]}],"entities":[{"name":"Acme","type":"company"},{"name":3,"type":"x"}]},"usage":{"input_tokens":1,"output_tokens":1}}`
	res, err := ParseResult([]byte(raw))
	if err != nil || len(res.Memories) != 1 || len(res.Entities) != 1 || res.Entities[0].Name != "Acme" {
		t.Fatalf("parse: %+v %v", res, err)
	}
}

func TestAReadKeepsUpToFifteen(t *testing.T) {
	var mems []Memory
	for i := range 20 {
		mems = append(mems, Memory{Kind: "finding", Title: "Distinct finding number " + strings.Repeat("x", i+1), Summary: "s"})
	}
	e := newEnv(t, func(Request) (Result, error) { return Result{Memories: mems}, nil })
	var added []store.BrainNode
	err := e.st.WithTx(context.Background(), func(q store.Querier) error {
		var err error
		added, _, err = keep(context.Background(), q, 0, store.BrainCandidate{SessionID: "s1", Project: "p"}, Input{}, mems, nil, 1)
		return err
	})
	if err != nil || len(added) != MaxMemories {
		t.Fatalf("kept %d, want %d: %v", len(added), MaxMemories, err)
	}
}
