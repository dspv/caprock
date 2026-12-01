package store

import (
	"context"
	"testing"
)

// The phone's dictation is given the named entities and people, the asked
// project's first, then the most used; never a plain topic, never one of a
// project that is never read.
func TestBrainDictationNames(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	entity := func(kind, title, typ, project string) int64 {
		t.Helper()
		id, err := EnsureBrainEntity(ctx, s.db, kind, title, BrainSource{Project: project}, true, 0, 1)
		if err != nil {
			t.Fatal(err)
		}
		if typ != "" {
			if _, err := s.db.ExecContext(ctx, `UPDATE brain_nodes SET entity_type = ?, project = ? WHERE id = ?`, typ, project, id); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	mention := func(project string, to int64, n int) {
		t.Helper()
		for i := range n {
			m := mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: "Memory " + project + string(rune('a'+i)) + string(rune('a'+int(to))), Source: BrainSource{Project: project}})
			if err := LinkBrain(ctx, s.db, m.ID, to, "mentions", 1, 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	contabo := entity(BrainTopic, "Contabo", EntityCompany, "")
	voxdei := entity(BrainTopic, "VoxDei", EntityProduct, "")
	mikita := entity(BrainPerson, "Mikita Ostrova", "", "")
	entity(BrainTopic, "onboarding", "", "") // a plain topic: never a name
	secret := entity(BrainTopic, "Hushed", EntityProduct, "private")
	mention("ops", contabo, 3)
	mention("caprock", voxdei, 1)
	mention("ops", mikita, 2)
	mention("private", secret, 5)

	names, err := BrainDictationNames(ctx, s.db, "caprock", 10, []string{"private"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range names {
		got = append(got, n.Name)
	}
	want := []string{"VoxDei", "Contabo", "Mikita Ostrova"}
	if len(got) != len(want) {
		t.Fatalf("names = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names = %q, want %q", got, want)
		}
	}
	if !names[0].Here || names[1].Here || names[1].Uses != 3 || names[2].Type != EntityPerson {
		t.Errorf("fields = %+v", names)
	}
	if few, _ := BrainDictationNames(ctx, s.db, "", 1, nil); len(few) != 1 || few[0].Name != "Hushed" {
		t.Errorf("limit 1, no project = %+v", few)
	}
}
