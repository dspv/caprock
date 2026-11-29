package store

import (
	"context"
	"errors"
	"testing"
)

// seedBackupBrain is a small brain: a decision about a topic, a finding
// that supersedes an older one, and a vault note, which a backup leaves out.
func seedBackupBrain(t *testing.T, s *Store) BrainNode {
	t.Helper()
	ctx := context.Background()
	dec := mustBrain(t, s, BrainNode{Kind: BrainDecision, Title: "Keep the brain backup end to end encrypted", Summary: "XChaCha20-Poly1305, key on the machine", Pinned: true, Keywords: BrainKeywords{"backup", "encryption"}})
	topic := mustBrain(t, s, BrainNode{Kind: BrainTopic, Title: "Backups"})
	older := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "R2 has no egress fee"})
	newer := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "R2 egress is free, class A writes are not"})
	person := mustBrain(t, s, BrainNode{Kind: BrainPerson, Title: "Ada", EntityType: "person"})
	for _, e := range []struct {
		a, b int64
		kind string
	}{{dec.ID, topic.ID, EdgePartOf}, {newer.ID, older.ID, EdgeSupersedes}, {dec.ID, person.ID, EdgeMentions}} {
		if err := LinkBrain(ctx, s.db, e.a, e.b, e.kind, 2, 1); err != nil {
			t.Fatal(err)
		}
	}
	v, err := InsertBrainVault(ctx, s.db, "Notes", "/vault", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO brain_nodes (kind, title, norm, created_at, updated_at, vault_id) VALUES ('note', 'Diary', 'diary', 1, 1, ?)`, v.ID); err != nil {
		t.Fatal(err)
	}
	return dec
}

func TestSnapshotBrainLeavesOutVaultNotesAndIsStable(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seedBackupBrain(t, s)
	ex, err := SnapshotBrain(ctx, s.db, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Nodes) != 5 || len(ex.Edges) != 3 || ex.Format != BrainSnapshotFormat {
		t.Fatalf("export: %d nodes, %d edges, format %d; want 5, 3, %d", len(ex.Nodes), len(ex.Edges), ex.Format, BrainSnapshotFormat)
	}
	for _, n := range ex.Nodes {
		if n.Kind == BrainNote {
			t.Fatalf("a vault note was exported: %+v", n)
		}
	}
	fp1, _ := BrainFingerprint(ctx, s.db)
	fp2, _ := BrainFingerprint(ctx, s.db)
	if fp1 != fp2 || fp1 == "" {
		t.Fatalf("fingerprint not stable: %q %q", fp1, fp2)
	}
	mustBrain(t, s, BrainNode{Kind: BrainIdea, Title: "Show the last backup's time"})
	if fp3, _ := BrainFingerprint(ctx, s.db); fp3 == fp1 {
		t.Fatal("adding a memory did not change the fingerprint")
	}
}

func TestRestoreBrainReplaceOnAnEmptyComputerKeepsIDsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := openTest(t)
	dec := seedBackupBrain(t, src)
	ex, err := SnapshotBrain(ctx, src.db, 5)
	if err != nil {
		t.Fatal(err)
	}

	dst := openTest(t)
	r, err := dst.RestoreBrain(ctx, ex, true, 9)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 5 || r.Edges != 3 || r.Skipped != 0 {
		t.Fatalf("restore: %+v", r)
	}
	got, err := GetBrainNode(ctx, dst.db, dec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != dec.Title || !got.Pinned || got.Summary != dec.Summary || len(got.Keywords) != 2 {
		t.Fatalf("restored decision: %+v, want %+v", got, dec)
	}
	// Restored memories are searchable: the search column was rebuilt.
	g, err := ReadBrainGraph(ctx, dst.db, BrainFilter{Query: "encrypted"})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) == 0 {
		t.Fatal("a restored memory is not found by search")
	}
	again, _ := SnapshotBrain(ctx, dst.db, 5)
	if len(again.Nodes) != len(ex.Nodes) || len(again.Edges) != len(ex.Edges) {
		t.Fatalf("round trip: %d/%d nodes, %d/%d edges", len(again.Nodes), len(ex.Nodes), len(again.Edges), len(ex.Edges))
	}
}

func TestRestoreBrainMergeAddsOnlyWhatIsMissing(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seedBackupBrain(t, s)
	ex, _ := SnapshotBrain(ctx, s.db, 5)

	// Merging a backup into the brain it came from adds nothing.
	r, err := s.RestoreBrain(ctx, ex, false, 9)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 0 || r.Kept != 5 {
		t.Fatalf("merge into itself: %+v", r)
	}

	// On another computer with a brain of its own, both stay, the shared
	// topic is one node, and a clashing id is given a new one.
	other := openTest(t)
	mine := mustBrain(t, other, BrainNode{Kind: BrainIdea, Title: "Something only this computer knows"})
	mustBrain(t, other, BrainNode{Kind: BrainTopic, Title: "backups"})
	r, err = other.RestoreBrain(ctx, ex, false, 9)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 4 || r.Kept != 1 || r.Edges != 3 {
		t.Fatalf("merge on another computer: %+v", r)
	}
	if _, err := GetBrainNode(ctx, other.db, mine.ID); err != nil {
		t.Fatalf("merge removed this computer's own memory: %v", err)
	}
	var topics int
	_ = other.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes WHERE kind = 'topic' AND norm = 'backups'`).Scan(&topics)
	if topics != 1 {
		t.Fatalf("%d topics named backups, want one", topics)
	}
}

func TestRestoreBrainReplaceKeepsTheVault(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seedBackupBrain(t, s)
	ex := BrainSnapshot{Format: 1, Nodes: []BrainSnapshotNode{{ID: 1, Kind: BrainIdea, Title: "Only this", CreatedAt: 3, UpdatedAt: 3}}}
	r, err := s.RestoreBrain(ctx, ex, true, 9)
	if err != nil {
		t.Fatal(err)
	}
	if r.Removed != 5 || r.Added != 1 {
		t.Fatalf("replace: %+v", r)
	}
	var notes, all int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes WHERE kind = 'note'`).Scan(&notes)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes`).Scan(&all)
	if notes != 1 || all != 2 {
		t.Fatalf("after replace: %d notes of %d nodes, want the vault's note and the backup's one", notes, all)
	}
}

func TestRestoreBrainSkipsWhatCannotBeStored(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ex := BrainSnapshot{Format: 1,
		Nodes: []BrainSnapshotNode{
			{ID: 1, Kind: "spell", Title: "x"},
			{ID: 2, Kind: BrainIdea, Title: "   "},
			{ID: 3, Kind: BrainNote, Title: "a note"},
			{ID: 4, Kind: BrainIdea, Title: "fine", EntityType: "company"},
		},
		Edges: []BrainEdge{{From: 4, To: 99, Kind: EdgeRelates}, {From: 4, To: 4, Kind: EdgeRelates}},
	}
	r, err := s.RestoreBrain(ctx, ex, false, 9)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 1 || r.Skipped != 5 {
		t.Fatalf("restore: %+v", r)
	}
	n, _ := GetBrainNode(ctx, s.db, 4)
	if n.EntityType != "" {
		t.Fatal("a memory kept an entity type")
	}
	if _, err := s.RestoreBrain(ctx, BrainSnapshot{Format: BrainSnapshotFormat + 1}, false, 9); !errors.Is(err, ErrBrainSnapshotFormat) {
		t.Fatalf("a newer format: %v", err)
	}
}

// A restore keeps a memory's uid, so it is the same memory to every linked
// computer (ADR-118), and on another computer files the snapshot's own
// memories under the computer it was taken on.
func TestRestoreBrainKeepsUIDAndOrigin(t *testing.T) {
	ctx := context.Background()
	src := openTest(t)
	dec := seedBackupBrain(t, src)
	srcID, err := BrainSyncID(ctx, src.db)
	if err != nil {
		t.Fatal(err)
	}
	var uid string
	if err := src.db.QueryRowContext(ctx, `SELECT uid FROM brain_nodes WHERE id = ?`, dec.ID).Scan(&uid); err != nil || len(uid) != 32 {
		t.Fatalf("uid %q, %v", uid, err)
	}
	ex, err := SnapshotBrain(ctx, src.db, 5)
	if err != nil {
		t.Fatal(err)
	}
	if ex.Brain != srcID {
		t.Fatalf("snapshot brain %q, want %q", ex.Brain, srcID)
	}
	dst := openTest(t)
	if _, err := BrainSyncID(ctx, dst.db); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.RestoreBrain(ctx, ex, false, 9); err != nil {
		t.Fatal(err)
	}
	var origin string
	if err := dst.db.QueryRowContext(ctx, `SELECT origin FROM brain_nodes WHERE uid = ?`, uid).Scan(&origin); err != nil {
		t.Fatalf("restored memory lost its uid: %v", err)
	}
	if origin != srcID {
		t.Fatalf("origin %q, want the snapshot's computer %q", origin, srcID)
	}
	// Restoring again finds it by uid and adds nothing.
	res, err := dst.RestoreBrain(ctx, ex, false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 0 {
		t.Fatalf("second merge added %d", res.Added)
	}
	// Back on the computer it was taken on, its own memories stay its own.
	ex2, _ := SnapshotBrain(ctx, dst.db, 11)
	if _, err := src.RestoreBrain(ctx, ex2, true, 12); err != nil {
		t.Fatal(err)
	}
	if err := src.db.QueryRowContext(ctx, `SELECT origin FROM brain_nodes WHERE uid = ?`, uid).Scan(&origin); err != nil || origin != "" {
		t.Fatalf("origin back home %q, %v; want ''", origin, err)
	}
}
