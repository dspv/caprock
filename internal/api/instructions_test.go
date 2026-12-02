package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strconv"
	"testing"

	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/store"
)

// fakeDrafts is InstructionDrafts: one draft per project, recorded calls.
type fakeDrafts struct {
	pending   map[int64]*brain.InstructionsDraft
	err       error
	dismissed []int64
	saved     []int64
}

func (f *fakeDrafts) Draft(_ context.Context, id int64) (brain.InstructionsDraft, error) {
	if f.err != nil {
		return brain.InstructionsDraft{}, f.err
	}
	d := brain.InstructionsDraft{Text: "- Use make.", Reasons: []string{"Added make — decision #3"}, Drafted: true}
	f.pending[id] = &d
	return d, nil
}

func (f *fakeDrafts) Pending(_ context.Context, id int64) (*brain.InstructionsDraft, bool, error) {
	return f.pending[id], false, nil
}

func (f *fakeDrafts) Dismiss(_ context.Context, id int64) error {
	f.dismissed = append(f.dismissed, id)
	delete(f.pending, id)
	return nil
}

func (f *fakeDrafts) Saved(_ context.Context, id int64) { f.saved = append(f.saved, id) }

// A draft is the machine's: written on POST, read on GET, dropped on
// DELETE; a second draft while one runs is 409; a paired device reaches
// none of it. Saving instructions that changed tells the drafts; a PATCH
// that leaves them alone does not.
func TestInstructionsDraftRoutes(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := projects.New(st, bus.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	cctx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	if err := svc.Start(cctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	dir := t.TempDir()
	v, _, err := svc.Add(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeDrafts{pending: map[int64]*brain.InstructionsDraft{}}
	s, _, viewer, controller := pairedPhones(t, Deps{Store: st, Projects: svc, InstructionDrafts: f})
	path := "/v1/projects/" + strconv.FormatInt(v.ID, 10) + "/instructions/draft"

	w := call(t, s, machine, "", "POST", path, "")
	var got struct {
		Draft   *brain.InstructionsDraft `json:"draft"`
		Running bool                     `json:"running"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Draft == nil || got.Draft.Text != "- Use make." {
		t.Fatalf("POST: %d %s", w.Code, w.Body.String())
	}
	got.Draft = nil
	w = call(t, s, machine, "", "GET", path, "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Draft == nil || len(got.Draft.Reasons) != 1 {
		t.Fatalf("GET: %d %s", w.Code, w.Body.String())
	}
	for _, tok := range []string{viewer.Token, controller.Token} {
		for _, m := range []string{"GET", "POST", "DELETE"} {
			if w := call(t, s, testPhone, tok, m, path, ""); w.Code != 403 {
				t.Errorf("a device %s: %d", m, w.Code)
			}
		}
	}
	if w := call(t, s, machine, "", "DELETE", path, ""); w.Code != 204 || len(f.dismissed) != 1 {
		t.Errorf("DELETE: %d %v", w.Code, f.dismissed)
	}
	w = call(t, s, machine, "", "GET", path, "")
	if w.Code != 200 || w.Body.String() != "{\"draft\":null,\"running\":false}\n" {
		t.Errorf("after dismiss: %s", w.Body.String())
	}
	f.err = brain.ErrDraftRunning
	if w := call(t, s, machine, "", "POST", path, ""); w.Code != 409 {
		t.Errorf("running: %d", w.Code)
	}
	f.err = brain.ErrNoProject
	if w := call(t, s, machine, "", "POST", "/v1/projects/999/instructions/draft", ""); w.Code != 404 {
		t.Errorf("no project: %d", w.Code)
	}

	pp := "/v1/projects/" + strconv.FormatInt(v.ID, 10)
	if w := call(t, s, machine, "", "PATCH", pp, `{"defaults":{"system_prompt":"- Use make.","suggest_instruction_updates":true}}`); w.Code != 200 || len(f.saved) != 1 {
		t.Fatalf("saving the text: %d %s %v", w.Code, w.Body.String(), f.saved)
	}
	if w := call(t, s, machine, "", "PATCH", pp, `{"defaults":{"system_prompt":"- Use make.","suggest_instruction_updates":false}}`); w.Code != 200 || len(f.saved) != 1 {
		t.Errorf("the switch alone counts as a save: %v", f.saved)
	}
	if w := call(t, s, machine, "", "PATCH", pp, `{"defaults":{"suggest_instruction_updates":"yes"}}`); w.Code != 400 {
		t.Errorf("a string switch: %d", w.Code)
	}
	p, _ := svc.Project(v.ID)
	if text, suggest := projects.InstructionsOf(p.Defaults); text != "- Use make." || suggest {
		t.Errorf("defaults %q", p.Defaults)
	}
}
