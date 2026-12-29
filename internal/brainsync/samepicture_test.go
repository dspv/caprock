package brainsync

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// picture is a graph as somebody sees it: what each name is linked to, and
// the order the nodes come in.
func picture(t *testing.T, s *store.Store, f store.BrainFilter) (links, nodes []string) {
	t.Helper()
	g, err := store.ReadBrainGraph(context.Background(), s.DB(), f)
	if err != nil {
		t.Fatal(err)
	}
	name := map[int64]string{}
	for _, n := range g.Nodes {
		name[n.ID] = n.Kind + " " + n.Title
		nodes = append(nodes, name[n.ID])
	}
	for _, e := range g.Edges {
		links = append(links, name[e.From]+" - "+name[e.To])
	}
	slices.Sort(links)
	return links, nodes
}

func entity(t *testing.T, s *store.Store, kind, title, typ string, aliases ...string) int64 {
	t.Helper()
	n, _, err := store.InsertBrainNode(context.Background(), s.DB(), store.BrainNode{Kind: kind, Title: title, EntityType: typ, Keywords: aliases}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return n.ID
}

func link(t *testing.T, s *store.Store, mem, ent int64, kind string) {
	t.Helper()
	if err := store.LinkBrain(context.Background(), s.DB(), mem, ent, kind, 1, 1); err != nil {
		t.Fatal(err)
	}
}

// The home has a name as a project, and as a topic beside it, and another
// name that is an alias here: the reader draws what the home draws, whole
// and as a small sample, also for memories taken in before it kept names as
// the home has them.
func TestHomeAndReaderDrawOnePicture(t *testing.T) {
	p := newPair(t)
	ctx := context.Background()
	// The reader met "shop" as a topic, and calls "shop.dev" an alias of it.
	entity(t, p.rs, store.BrainTopic, "shop", store.EntityProject, "shop.dev")
	entity(t, p.rs, store.BrainTopic, "spare", "")

	project := entity(t, p.hs, store.BrainProject, "shop", store.EntityProject)
	topic := entity(t, p.hs, store.BrainTopic, "Shop", store.EntityProduct)
	site := entity(t, p.hs, store.BrainTopic, "shop.dev", store.EntityService)
	for i := range 90 {
		m := memory(t, p.hs, store.BrainDecision, fmt.Sprintf("decision %02d", i), "shop")
		link(t, p.hs, m.ID, []int64{project, topic}[i%2], store.EdgePartOf)
		if i%3 == 0 {
			link(t, p.hs, m.ID, site, store.EdgeMentions)
		}
	}
	// As an earlier version took it in.
	b, err := store.ExportBrainChanges(ctx, p.hs.DB(), 0, "", store.BrainSyncPage, store.BrainSyncScope{})
	if err != nil {
		t.Fatal(err)
	}
	self, err := store.BrainSyncID(ctx, p.hs.DB())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.rs.ImportBrainBatch(ctx, self, b, 5); err != nil {
		t.Fatal(err)
	}
	whole := store.BrainFilter{Sample: 500}
	if a, _ := picture(t, p.hs, whole); len(a) != 120 {
		t.Fatalf("the home draws %d links, want one a memory and 30 to the site", len(a))
	}

	memory(t, p.hs, store.BrainIdea, "one more", "shop") // so the home has something to send
	for range 3 {
		p.home.RoundAll(ctx)
	}
	for _, f := range []store.BrainFilter{whole, {Sample: 20}} {
		wantLinks, wantNodes := picture(t, p.hs, f)
		links, nodes := picture(t, p.rs, f)
		if f.Sample == 20 && !slices.Equal(nodes, wantNodes) {
			t.Errorf("sample %d: the reader's nodes\n%v\nwant\n%v", f.Sample, nodes, wantNodes)
		}
		for _, l := range wantLinks {
			if !slices.Contains(links, l) {
				t.Errorf("sample %d: the reader lacks %q", f.Sample, l)
			}
		}
		if f.Sample == 20 && len(links) == 0 {
			t.Error("the sample has no links")
		}
	}
	// Once: later rounds ask for nothing old, and nothing was added twice.
	if v, err := p.rs.GetMeta(ctx, store.MetaBrainMirrored); err != nil || v != self {
		t.Errorf("mirrored home = %q, %v", v, err)
	}
	peer, err := store.GetBrainSyncPeer(ctx, p.rs.DB(), self)
	if err != nil || peer.Received == 0 {
		t.Errorf("the cursor stayed at the start: %+v %v", peer, err)
	}
	if g, _ := store.ReadBrainGraph(ctx, p.rs.DB(), whole); g.Total != 91 {
		t.Errorf("%d memories on the reader, want 91", g.Total)
	}
}
