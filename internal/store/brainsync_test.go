package store

import (
	"context"
	"testing"
	"time"
)

func syncID(t *testing.T, s *Store) string {
	t.Helper()
	id, err := BrainSyncID(context.Background(), s.db)
	if err != nil || len(id) != 32 {
		t.Fatalf("brain id %q: %v", id, err)
	}
	return id
}

func head(t *testing.T, s *Store) int64 {
	t.Helper()
	h, err := BrainChangesHead(context.Background(), s.db)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func nodeByUID(t *testing.T, s *Store, uid string) (BrainNode, string) {
	t.Helper()
	var id int64
	var origin string
	if err := s.db.QueryRow(`SELECT id, origin FROM brain_nodes WHERE uid = ?`, uid).Scan(&id, &origin); err != nil {
		t.Fatalf("no node %s: %v", uid, err)
	}
	n, err := GetBrainNode(context.Background(), s.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return n, origin
}

func uidOf(t *testing.T, s *Store, id int64) string {
	t.Helper()
	var uid string
	if err := s.db.QueryRow(`SELECT uid FROM brain_nodes WHERE id = ?`, id).Scan(&uid); err != nil || uid == "" {
		t.Fatalf("node %d has no uid (%v)", id, err)
	}
	return uid
}

// A memory, its topic and a named entity go from one brain to another with
// their links; taking the same page in twice changes nothing, and nothing
// comes back to where it came from.
func TestBrainSyncCarriesMemoriesOnceAndNeverBack(t *testing.T) {
	ctx := context.Background()
	a, b := openTest(t), openTest(t)
	aid, bid := syncID(t, a), syncID(t, b)
	if aid == bid {
		t.Fatal("two brains share an id")
	}
	m := mustBrain(t, a, BrainNode{Kind: BrainDecision, Title: "Ship VoxDei on Fridays", Summary: "Releases go out on Friday.",
		Keywords: BrainKeywords{"VoxDei", "release"}, Source: BrainSource{Project: "voxdei", SessionID: "s-a"}})
	topic := mustBrain(t, a, BrainNode{Kind: BrainTopic, Title: "releases"})
	ix, err := LoadBrainEntityIndex(ctx, a.db)
	if err != nil {
		t.Fatal(err)
	}
	ent, _, err := ix.Keep(ctx, a.db, BrainNamedEntity{Name: "VoxDei", Type: EntityProduct, What: "the voice app", Aliases: []string{"Βοξντέι"}}, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := LinkBrain(ctx, a.db, m.ID, topic.ID, EdgePartOf, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := LinkBrain(ctx, a.db, m.ID, ent, EdgeMentions, 1, 1); err != nil {
		t.Fatal(err)
	}

	batch, err := ExportBrainChanges(ctx, a.db, 0, "", 0, BrainSyncScope{})
	if err != nil {
		t.Fatal(err)
	}
	if batch.Through != head(t, a) || batch.More {
		t.Fatalf("through %d more %v, head %d", batch.Through, batch.More, head(t, a))
	}
	got, err := b.ImportBrainBatch(ctx, aid, batch, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got.Added != 1 || got.Edges != 2 {
		t.Fatalf("imported %+v, want one memory and two links", got)
	}
	uid := uidOf(t, a, m.ID)
	n, origin := nodeByUID(t, b, uid)
	if n.Title != m.Title || n.Kind != BrainDecision || origin != aid || n.Source.Project != "voxdei" || n.Source.SessionID != "s-a" {
		t.Fatalf("copied as %+v from %q", n, origin)
	}
	links, err := BrainNeighbours(ctx, b.db, n.ID, 10)
	if err != nil || len(links) != 2 {
		t.Fatalf("links there: %v %v", links, err)
	}
	var prod BrainNode
	for _, l := range links {
		if l.Kind == EdgeMentions {
			prod = l.Node
		}
	}
	if prod.Title != "VoxDei" || prod.EntityType != EntityProduct || len(prod.Keywords) == 0 {
		t.Fatalf("the named entity there: %+v", prod)
	}
	p, err := GetBrainSyncPeer(ctx, b.db, aid)
	if err != nil || p.Received != batch.Through || p.Memories != 1 {
		t.Fatalf("cursor there: %+v %v", p, err)
	}

	// The same page again: nothing changes, not even the log.
	h := head(t, b)
	again, err := b.ImportBrainBatch(ctx, aid, batch, 20)
	if err != nil {
		t.Fatal(err)
	}
	if again.Added != 0 || again.Updated != 0 || again.Edges != 0 || head(t, b) != h {
		t.Fatalf("a second import changed something: %+v, head %d → %d", again, h, head(t, b))
	}

	// What came from a is not sent back to it, but would go anywhere else.
	back, err := ExportBrainChanges(ctx, b.db, 0, aid, 0, BrainSyncScope{})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range back.Nodes {
		if n.UID == uid {
			t.Fatal("a memory went back to the computer it came from")
		}
	}
	on, err := ExportBrainChanges(ctx, b.db, 0, "third", 0, BrainSyncScope{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range on.Nodes {
		if n.UID == uid && n.Origin == aid {
			found = true
		}
	}
	if !found {
		t.Fatal("a third computer is not sent the memory with its origin")
	}
}

// The newer version wins, whichever side it is on; a deleted memory is
// deleted there and never brought back.
func TestBrainSyncNewerWinsAndDeletesStick(t *testing.T) {
	ctx := context.Background()
	a, b := openTest(t), openTest(t)
	aid := syncID(t, a)
	m := mustBrain(t, a, BrainNode{Kind: BrainFinding, Title: "The relay drops idle sockets", Summary: "After 90 s."})
	first, err := ExportBrainChanges(ctx, a.db, 0, "", 0, BrainSyncScope{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ImportBrainBatch(ctx, aid, first, 1); err != nil {
		t.Fatal(err)
	}
	uid := uidOf(t, a, m.ID)
	// A change made in a's clock's future, so it is newer than the first.
	time.Sleep(5 * time.Millisecond)
	title := "The relay drops idle sockets after 90 s"
	if _, err := UpdateBrainNode(ctx, a.db, m.ID, BrainPatch{Title: &title}, 2); err != nil {
		t.Fatal(err)
	}
	next, err := ExportBrainChanges(ctx, a.db, first.Through, "", 0, BrainSyncScope{})
	if err != nil || len(next.Nodes) != 1 {
		t.Fatalf("the change: %+v %v", next, err)
	}
	got, err := b.ImportBrainBatch(ctx, aid, next, 3)
	if err != nil || got.Updated != 1 {
		t.Fatalf("newer: %+v %v", got, err)
	}
	if n, _ := nodeByUID(t, b, uid); n.Title != title {
		t.Fatalf("title there %q", n.Title)
	}
	// The older page again changes nothing.
	if got, err := b.ImportBrainBatch(ctx, aid, first, 4); err != nil || got.Updated != 0 {
		t.Fatalf("older: %+v %v", got, err)
	}
	if n, _ := nodeByUID(t, b, uid); n.Title != title {
		t.Fatalf("an older version won: %q", n.Title)
	}

	if err := DeleteBrainNode(ctx, a.db, m.ID); err != nil {
		t.Fatal(err)
	}
	gone, err := ExportBrainChanges(ctx, a.db, next.Through, "", 0, BrainSyncScope{})
	if err != nil || len(gone.Deleted) != 1 || gone.Deleted[0] != uid {
		t.Fatalf("the delete: %+v %v", gone, err)
	}
	if got, err := b.ImportBrainBatch(ctx, aid, gone, 5); err != nil || got.Deleted != 1 {
		t.Fatalf("deleted there: %+v %v", got, err)
	}
	var left int
	_ = b.db.QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE uid = ?`, uid).Scan(&left)
	if left != 0 {
		t.Fatal("the memory is still there")
	}
	if got, err := b.ImportBrainBatch(ctx, aid, next, 6); err != nil || got.Added != 0 {
		t.Fatalf("a deleted memory came back: %+v %v", got, err)
	}
}

// Notes from a vault, folders excluded from 2nd Brain and folders labelled
// Personal never leave the computer.
func TestBrainSyncKeepsPersonalAndExcludedHere(t *testing.T) {
	ctx := context.Background()
	a := openTest(t)
	if err := UpsertSession(ctx, a.db, "s-personal", SessionPatch{Cwd: "/home/u/diary/notes", Project: "notes", StartedAt: 1, LastEventAt: 1}); err != nil {
		t.Fatal(err)
	}
	if err := UpsertSession(ctx, a.db, "s-work", SessionPatch{Cwd: "/home/u/dev/app", Project: "app", StartedAt: 1, LastEventAt: 1}); err != nil {
		t.Fatal(err)
	}
	mustBrain(t, a, BrainNode{Kind: BrainIdea, Title: "Personal plan", Source: BrainSource{SessionID: "s-personal", Project: "notes"}})
	mustBrain(t, a, BrainNode{Kind: BrainIdea, Title: "Secret ops thing", Source: BrainSource{Project: "ops"}})
	work := mustBrain(t, a, BrainNode{Kind: BrainIdea, Title: "Cache the index", Source: BrainSource{SessionID: "s-work", Project: "app"}})
	v, err := InsertBrainVault(ctx, a.db, "Vault", "/home/u/vault", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	note := mustBrain(t, a, BrainNode{Kind: BrainTopic, Title: "vault-only topic"})
	if _, err := a.db.Exec(`UPDATE brain_nodes SET vault_id = ? WHERE id = ?`, v.ID, note.ID); err != nil {
		t.Fatal(err)
	}
	b, err := ExportBrainChanges(ctx, a.db, 0, "", 0, BrainSyncScope{ExcludeProjects: []string{"ops"}, PersonalDirs: []string{"/home/u/diary"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Nodes) != 1 || b.Nodes[0].UID != uidOf(t, a, work.ID) {
		t.Fatalf("sent %+v, want only the work memory", b.Nodes)
	}
}

// A cursor past this brain's newest change — a database made anew — reads
// from the beginning; a long log comes in pages.
func TestBrainSyncPagesAndResets(t *testing.T) {
	ctx := context.Background()
	a := openTest(t)
	for i := range 5 {
		mustBrain(t, a, BrainNode{Kind: BrainIdea, Title: "idea " + string(rune('a'+i))})
	}
	p1, err := ExportBrainChanges(ctx, a.db, 0, "", 2, BrainSyncScope{})
	if err != nil || len(p1.Nodes) != 2 || !p1.More {
		t.Fatalf("first page: %+v %v", p1, err)
	}
	p3, err := ExportBrainChanges(ctx, a.db, p1.Through, "", 10, BrainSyncScope{})
	if err != nil || len(p3.Nodes) != 3 || p3.More {
		t.Fatalf("the rest: %+v %v", p3, err)
	}
	reset, err := ExportBrainChanges(ctx, a.db, 9999, "", 10, BrainSyncScope{})
	if err != nil || len(reset.Nodes) != 5 {
		t.Fatalf("after a reset: %+v %v", reset, err)
	}
}
