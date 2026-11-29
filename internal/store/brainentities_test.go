package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

// Cyrillic test words are written as escapes: the repository is English
// only and `make lang-check` rejects Cyrillic in a file.
const (
	cyrCaprock      = "\u041a\u0430\u043f\u0440\u043e\u043a"       // the product's name in Cyrillic, capitalised
	cyrCaprockLower = "\u043a\u0430\u043f\u0440\u043e\u043a"       // the same, folded
	cyrGemini       = "\u0434\u0436\u0435\u043c\u0438\u043d\u0438" // "gemini" as said in Russian
	cyrCodex        = "\u043a\u043e\u0434\u0435\u043a\u0441"       // "codex"
	cyrPrice        = "\u0446\u0435\u043d\u0430"                   // "price", a ts word
	cyrGood         = "\u0445\u043e\u0440\u043e\u0448\u043e"       // "good", an h word
	cyrDecidedTitle = "\u0420\u0435\u0448\u0438\u043b\u0438 \u0434\u0435\u043b\u0430\u0442\u044c " + cyrCaprock
)

func TestBrainTranslit(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{cyrCaprockLower, []string{"kaprok", "caproc"}},
		{cyrGemini, []string{"jemini"}},
		{cyrCodex, []string{"kodeks", "codex"}},
		{cyrPrice, []string{"tsena"}},
		{cyrGood, []string{"horosho"}},
		{"caprock", nil},
		{"αθηνα", nil},
	} {
		if got := brainTranslit(c.in); !slices.Equal(got, c.want) {
			t.Errorf("brainTranslit(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := translitLine(FoldSearch(cyrDecidedTitle + " v2")); got != "reshili delat kaprok" {
		t.Errorf("translitLine = %q", got)
	}
}

// A query typed in Cyrillic finds memories whose keywords name the product
// in Latin letters, and a Latin query finds a memory titled in Cyrillic.
func TestACyrillicQueryFindsLatinKeywords(t *testing.T) {
	s := openTest(t)
	for i := range 6 {
		mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: fmt.Sprintf("Release note %d", i), Keywords: BrainKeywords{"caprock", "release"}})
	}
	mustBrain(t, s, BrainNode{Kind: BrainDecision, Title: cyrDecidedTitle})
	mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Codex reads from stdin", Keywords: BrainKeywords{"codex"}})
	mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Unrelated", Keywords: BrainKeywords{"sqlite"}})

	got, _ := searchTitles(t, s, cyrCaprock)
	if len(got) != 7 {
		t.Fatalf("Cyrillic query found %d: %q", len(got), got)
	}
	if got, _ := searchTitles(t, s, cyrCodex); len(got) != 1 || got[0] != "Codex reads from stdin" {
		t.Errorf("Cyrillic codex: %q", got)
	}
	if got, _ := searchTitles(t, s, "kaprok"); len(got) != 1 || got[0] != cyrDecidedTitle {
		t.Errorf("Latin query on a Cyrillic title: %q", got)
	}
}

func TestNamedEntitiesMergeByNameAndAlias(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	q := s.db
	// A plain topic of that name already exists: the entity is that node.
	topic, err := EnsureBrainEntity(ctx, q, BrainTopic, "Stripe", BrainSource{}, false, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := LoadBrainEntityIndex(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	id, created, err := ix.Keep(ctx, q, BrainNamedEntity{Name: "Stripe", Type: EntityCompany, What: "Payments provider."}, 0, 2)
	if err != nil || created || id != topic {
		t.Fatalf("keep onto the topic: id %d (topic %d), created %v, %v", id, topic, created, err)
	}
	n, _ := GetBrainNode(ctx, q, topic)
	if n.EntityType != EntityCompany || n.Summary != "Payments provider." {
		t.Errorf("topic after keep: %+v", n)
	}
	// A new product with a Cyrillic alias; a later read naming it only by
	// the alias finds the same node.
	capID, created, err := ix.Keep(ctx, q, BrainNamedEntity{Name: "Caprock", Type: EntityProduct, Aliases: []string{cyrCaprock, "caprock"}, What: "Mission control for coding agents."}, 0, 3)
	if err != nil || !created {
		t.Fatalf("new product: %v %v", created, err)
	}
	ix2, _ := LoadBrainEntityIndex(ctx, q)
	again, created, err := ix2.Keep(ctx, q, BrainNamedEntity{Name: cyrCaprock, Type: EntityProduct, Aliases: []string{"Caprock app"}}, 0, 4)
	if err != nil || created || again != capID {
		t.Fatalf("by alias: %d want %d, created %v, %v", again, capID, created, err)
	}
	got, _ := GetBrainNode(ctx, q, capID)
	if got.Kind != BrainTopic || got.EntityType != EntityProduct || !slices.Contains([]string(got.Keywords), cyrCaprock) || !slices.Contains([]string(got.Keywords), "Caprock app") {
		t.Errorf("product: %+v", got)
	}
	if slices.Contains([]string(got.Keywords), "caprock") {
		t.Errorf("its own name kept as an alias: %q", got.Keywords)
	}
	// A person is a person node.
	p, _, err := ix2.Keep(ctx, q, BrainNamedEntity{Name: "Mikita Ostrova", Type: EntityPerson}, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	if pn, _ := GetBrainNode(ctx, q, p); pn.Kind != BrainPerson || pn.EntityType != EntityPerson {
		t.Errorf("person: %+v", pn)
	}
	// Unknown types and empty names are refused.
	if _, _, err := ix2.Keep(ctx, q, BrainNamedEntity{Name: "X", Type: "library"}, 0, 6); err == nil {
		t.Error("unknown type kept")
	}
	if _, _, err := ix2.Keep(ctx, q, BrainNamedEntity{Name: " . ", Type: EntityProduct}, 0, 6); err == nil {
		t.Error("empty name kept")
	}
	// The search finds the entity by its Cyrillic alias, and a memory that
	// mentions it through the link.
	m := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "The dashboard is embedded"})
	if err := LinkBrain(ctx, q, m.ID, capID, EdgeMentions, 1, 7); err != nil {
		t.Fatalf("mentions edge: %v", err)
	}
	if got, _ := searchTitles(t, s, cyrCaprock); !slices.Contains(got, "The dashboard is embedded") {
		t.Errorf("linked memory not found by the alias: %q", got)
	}
	// Deleting the memory keeps the named entity.
	if err := DeleteBrainNode(ctx, q, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := GetBrainNode(ctx, q, capID); err != nil {
		t.Errorf("named entity went with its memory: %v", err)
	}
}

func TestBrainCrossForShowsOtherProjects(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	q := s.db
	ix, _ := LoadBrainEntityIndex(ctx, q)
	vox, _, err := ix.Keep(ctx, q, BrainNamedEntity{Name: "VoxDei", Type: EntityProduct, Aliases: []string{"Vox Dei"}, What: "A voice app."}, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	var theirs []int64
	for i := range 5 {
		m := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: fmt.Sprintf("VoxDei finding %d", i), Source: BrainSource{Project: "zen-onboard-1"}})
		if err := LinkBrain(ctx, q, m.ID, vox, EdgeMentions, 1, 2); err != nil {
			t.Fatal(err)
		}
		theirs = append(theirs, m.ID)
	}
	own := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "VoxDei in caprock", Source: BrainSource{Project: "caprock"}})
	if err := LinkBrain(ctx, q, own.ID, vox, EdgeMentions, 1, 2); err != nil {
		t.Fatal(err)
	}
	// A plain topic never counts, however it is named.
	if _, err := EnsureBrainEntity(ctx, q, BrainTopic, "onboarding", BrainSource{}, false, 0, 1); err != nil {
		t.Fatal(err)
	}

	c, err := BrainCrossFor(ctx, q, "We talked about vox dei and onboarding today.", "caprock")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Entities) != 1 || c.Entities[0].ID != vox {
		t.Fatalf("entities %+v", c.Entities)
	}
	if len(c.Memories) != BrainCrossPerEntity {
		t.Fatalf("memories %d, want %d", len(c.Memories), BrainCrossPerEntity)
	}
	for _, m := range c.Memories {
		if m.Source.Project == "caprock" || !slices.Contains(theirs, m.ID) {
			t.Errorf("shown %+v", m)
		}
	}
	if c, _ := BrainCrossFor(ctx, q, "Nothing named here.", "caprock"); len(c.Entities) != 0 {
		t.Errorf("found %+v in a text that names nothing", c.Entities)
	}
}

// A named entity's aliases trigger prompt recall for the memories that
// mention it.
func TestAnEntityAliasTriggersRecall(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	ix, _ := LoadBrainEntityIndex(ctx, s.db)
	id, _, err := ix.Keep(ctx, s.db, BrainNamedEntity{Name: "Caprock", Type: EntityProduct, Aliases: []string{cyrCaprock}}, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "The dashboard is embedded in the binary", Source: BrainSource{SessionID: "a", Project: "web"}})
	if err := LinkBrain(ctx, s.db, m.ID, id, EdgeMentions, 1, 1); err != nil {
		t.Fatal(err)
	}
	p := recallPick(t, s, BrainRecallAsk{Prompt: "what is " + cyrCaprock + "?", Project: "other"})
	if len(p.Memories) != 1 || p.Memories[0].ID != m.ID {
		t.Fatalf("recall by alias: %+v", p.Memories)
	}
}
