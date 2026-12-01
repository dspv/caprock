package api

import (
	"context"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// GET /v1/brain/dictation answers the named entities the phone's dictation
// expects, the asked project's first; a bad limit is 400.
func TestBrainDictationNames(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	db := e.st.DB()
	entity := func(title, typ string) int64 {
		t.Helper()
		id, err := store.EnsureBrainEntity(ctx, db, store.BrainTopic, title, store.BrainSource{}, true, 0, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `UPDATE brain_nodes SET entity_type = ? WHERE id = ?`, typ, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mention := func(project, title string, to int64) {
		t.Helper()
		n, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: "finding", Title: title, Source: store.BrainSource{Project: project}}, 2)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.LinkBrain(ctx, db, n.ID, to, "mentions", 1, 2); err != nil {
			t.Fatal(err)
		}
	}
	hetzner := entity("Hetzner", store.EntityCompany)
	voxdei := entity("VoxDei", store.EntityProduct)
	mention("ops", "Servers move to Hetzner", hetzner)
	mention("ops", "Hetzner bills monthly", hetzner)
	mention("caprock", "VoxDei asks for a voice sample", voxdei)

	var v struct {
		Names []store.BrainDictationName `json:"names"`
	}
	if code := e.get(t, "/v1/brain/dictation?project=caprock", &v); code != 200 || len(v.Names) != 2 || v.Names[0].Name != "VoxDei" || !v.Names[0].Here {
		t.Fatalf("caprock first: %d %+v", code, v.Names)
	}
	if code := e.get(t, "/v1/brain/dictation?limit=1", &v); code != 200 || len(v.Names) != 1 || v.Names[0].Name != "Hetzner" || v.Names[0].Uses != 2 {
		t.Fatalf("most used, limit 1: %d %+v", code, v.Names)
	}
	if code, _ := brainDo(t, e, "GET", "/v1/brain/dictation?limit=x", nil); code != 400 {
		t.Errorf("bad limit: %d", code)
	}
}
