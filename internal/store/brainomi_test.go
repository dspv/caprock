package store

import (
	"context"
	"os"
	"strings"
	"testing"
)

// omiFixture is a brain with a coding project's memory and an Omi memory that
// say the same words, so only where each came from tells them apart.
func omiFixture(t *testing.T) (s *Store, own, omi BrainNode) {
	t.Helper()
	s = openTest(t)
	ctx := context.Background()
	saved, err := SaveOmiMemories(ctx, s.db, []OmiMemory{{ID: "o1", Content: "Kubernetes upgrade plan for the Zephyrine cluster", Category: "system"}}, 2)
	if err != nil || saved.Added != 1 {
		t.Fatalf("%+v %v", saved, err)
	}
	if omi, err = GetBrainNode(ctx, s.db, saved.Nodes[0]); err != nil {
		t.Fatal(err)
	}
	own = mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Kubernetes upgrade plan for the Zephyrine cluster",
		Keywords: BrainKeywords{"Zephyrine"}, Source: BrainSource{Project: "infra", SessionID: "s1"}})
	return s, own, omi
}

func TestOmiMemoryLivesInItsOwnProject(t *testing.T) {
	_, _, omi := omiFixture(t)
	if omi.Source.Project != OmiProject || omi.ImportedFrom != ImportedFromOmi {
		t.Fatalf("Omi memory filed as %+v", omi)
	}
}

// On equal relevance a search ranks the user's own memory above Omi's; both
// are found.
func TestSearchRanksOmiBelowOwnOnATie(t *testing.T) {
	s, own, omi := omiFixture(t)
	ctx := context.Background()
	// Same words, same weight: give the own one no keyword edge.
	if _, err := s.db.Exec(`UPDATE brain_nodes SET keywords = '', search = ? WHERE id = ?`,
		BrainSearchDoc(own.Title, "", "infra"), own.ID); err != nil {
		t.Fatal(err)
	}
	// The Omi memory is newer, which alone would put it first.
	if _, err := s.db.Exec(`UPDATE brain_nodes SET created_at = ? WHERE id = ?`, own.CreatedAt+1000, omi.ID); err != nil {
		t.Fatal(err)
	}
	g, err := ReadBrainGraph(ctx, s.db, BrainFilter{Query: "zephyrine upgrade", Agents: true, Summaries: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) < 2 || g.Nodes[0].ID != own.ID || g.Nodes[1].ID != omi.ID {
		t.Fatalf("order %+v", g.Nodes)
	}
	if g.Nodes[0].Rank != g.Nodes[1].Rank {
		t.Fatalf("not a tie: %d vs %d", g.Nodes[0].Rank, g.Nodes[1].Rank)
	}
	// An agent's newest list puts them after the user's own too; the screen
	// keeps plain time.
	g, err = ReadBrainGraph(ctx, s.db, BrainFilter{Agents: true, Limit: 10})
	if err != nil || len(g.Nodes) < 2 || g.Nodes[0].ID != own.ID || g.Nodes[1].ID != omi.ID {
		t.Fatalf("agents' newest %+v %v", g.Nodes, err)
	}
	g, err = ReadBrainGraph(ctx, s.db, BrainFilter{Limit: 10})
	if err != nil || len(g.Nodes) < 2 || g.Nodes[0].ID != omi.ID {
		t.Fatalf("the screen's newest %+v %v", g.Nodes, err)
	}
	// A Talk's grounding never reads Omi.
	g, err = ReadBrainGraph(ctx, s.db, BrainFilter{Agents: true, Query: "zephyrine", ExcludeImported: true})
	if err != nil || len(g.Nodes) == 0 {
		t.Fatalf("%+v %v", g.Nodes, err)
	}
	for _, n := range g.Nodes {
		if n.ImportedFrom != "" {
			t.Fatalf("an imported memory in a Talk's grounding: %+v", n)
		}
	}
}

// Nothing of Omi is put into a session by itself: not the handoff of a
// repository (even one named Omi), not a prompt's recall.
func TestOmiNeverInjected(t *testing.T) {
	s, own, omi := omiFixture(t)
	ctx := context.Background()
	kind := BrainDecision
	if _, err := UpdateBrainNode(ctx, s.db, omi.ID, BrainPatch{Kind: &kind}, 3); err != nil {
		t.Fatal(err)
	}
	p, err := BrainHandoff(ctx, s.db, OmiProject)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count() != 0 || p.Text != "" {
		t.Fatalf("a repository named Omi was handed %+v", p)
	}
	if p, err = BrainHandoff(ctx, s.db, "infra"); err != nil || len(p.Memories) != 1 || p.Memories[0].ID != own.ID {
		t.Fatalf("infra's handoff %+v %v", p, err)
	}
	pick := recallPick(t, s, BrainRecallAsk{Prompt: "what did Omi hear about Zephyrine?", Project: "other"})
	for _, n := range pick.Memories {
		if n.ImportedFrom != "" {
			t.Fatalf("recall brought an Omi memory: %q", pick.Text)
		}
	}
	if len(pick.Memories) != 1 || pick.Memories[0].ID != own.ID {
		t.Fatalf("recall %q", pick.Text)
	}
}

// Migration 0115 moves the Omi memories read before it into the project Omi,
// and the next start writes their search document again.
func TestMigration0115MovesOmiMemoriesToTheirProject(t *testing.T) {
	s, _, omi := omiFixture(t)
	ctx := context.Background()
	if _, err := s.db.Exec(`UPDATE brain_nodes SET project = '', search = ? WHERE id = ?`, BrainSearchDoc(omi.Title, "", ""), omi.ID); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("migrations/0115_brain_omi_sorting.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Only its UPDATE: the columns are there already.
	_, after, ok := strings.Cut(string(b), "UPDATE brain_nodes")
	if !ok {
		t.Fatal("the migration has no UPDATE")
	}
	src := "UPDATE brain_nodes" + after
	if _, err := s.db.Exec(src); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillBrainSearch(ctx); err != nil {
		t.Fatal(err)
	}
	var project, search string
	if err := s.db.QueryRow(`SELECT project, search FROM brain_nodes WHERE id = ?`, omi.ID).Scan(&project, &search); err != nil {
		t.Fatal(err)
	}
	if project != OmiProject || search != BrainSearchDoc(omi.Title, "", OmiProject) {
		t.Fatalf("project %q search %q", project, search)
	}
}

func TestOmiNormHash(t *testing.T) {
	a := OmiNormHash("Dmitry works in DevOps at two companies")
	for _, same := range []string{"dmitry works in devops, at two companies!", "  Dmitry   works in DevOps at two companies."} {
		if OmiNormHash(same) != a {
			t.Errorf("%q is not the same memory", same)
		}
	}
	if OmiNormHash("Dmitry works in DevOps at three companies") == a {
		t.Error("a different memory matched")
	}
	if OmiNormHash("Café crème") != OmiNormHash("cafe creme") || OmiNormHash("...") != "" {
		t.Error("accents or punctuation")
	}
}
