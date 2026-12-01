package api

import (
	"context"
	"fmt"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// GET /v1/brain/conflicts lists the open conflicts with both memories; a
// memory's own read and the graph name the other one. Keep supersedes the
// other memory and closes the conflict; dismiss closes it for good; a
// closed one cannot be resolved again (409), an unknown one is 404, and a
// keep that names neither memory is 400.
func TestBrainConflictsListKeepAndDismiss(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	db := e.st.DB()
	add := func(title string) store.BrainNode {
		t.Helper()
		n, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: "decision", Title: title, Source: store.BrainSource{Project: "caprock"}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	a, b, c := add("All API errors return 400"), add("Validation errors return 422"), add("Auth errors return 401")
	for _, p := range [][2]int64{{b.ID, a.ID}, {c.ID, a.ID}} {
		if _, err := store.AddBrainConflict(ctx, db, p[0], p[1], "status codes clash", 0, 2); err != nil {
			t.Fatal(err)
		}
	}
	var list struct {
		Conflicts []store.BrainConflict `json:"conflicts"`
		Open      int                   `json:"open"`
	}
	if code := e.get(t, "/v1/brain/conflicts", &list); code != 200 || list.Open != 2 || len(list.Conflicts) != 2 {
		t.Fatalf("list: %d %+v", code, list)
	}
	var node struct {
		Node store.BrainNode `json:"node"`
	}
	if code := e.get(t, fmt.Sprintf("/v1/brain/nodes/%d", b.ID), &node); code != 200 || len(node.Node.Conflicts) != 1 ||
		node.Node.Conflicts[0].With.ID != a.ID || node.Node.Conflicts[0].Reason != "status codes clash" {
		t.Errorf("the node names the other memory: %+v", node.Node.Conflicts)
	}
	var g struct {
		Nodes []store.BrainNode `json:"nodes"`
	}
	if code := e.get(t, "/v1/brain?project=caprock", &g); code != 200 {
		t.Fatal(code)
	}
	for _, n := range g.Nodes {
		if n.ID == a.ID && len(n.Conflicts) != 2 {
			t.Errorf("the graph read names both conflicts of %q: %+v", n.Title, n.Conflicts)
		}
	}

	var first, second int64
	for _, x := range list.Conflicts {
		if x.B.ID == b.ID {
			first = x.ID
		} else {
			second = x.ID
		}
	}
	if code, out := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d", first), map[string]any{"action": "keep", "keep": c.ID}); code != 400 {
		t.Errorf("keep neither: %d %v", code, out)
	}
	if code, out := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d", first), map[string]any{"action": "keep", "keep": b.ID}); code != 200 {
		t.Fatalf("keep: %d %v", code, out)
	}
	if got, _ := store.GetBrainNode(ctx, db, a.ID); got.SupersededBy != b.ID {
		t.Errorf("keep B supersedes A: %d", got.SupersededBy)
	}
	// A is superseded, so its other conflict is over too.
	if code := e.get(t, "/v1/brain/conflicts", &list); code != 200 || list.Open != 0 || len(list.Conflicts) != 0 {
		t.Errorf("after keep: %+v", list)
	}
	if code, _ := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d", second), map[string]any{"action": "dismiss"}); code != 409 {
		t.Errorf("dismissing a closed conflict: %d", code)
	}
	if code, _ := brainDo(t, e, "POST", "/v1/brain/conflicts/999", map[string]any{"action": "dismiss"}); code != 404 {
		t.Errorf("unknown: %d", code)
	}
	if code, _ := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d", second), map[string]any{"action": "merge"}); code != 400 {
		t.Errorf("unknown action: %d", code)
	}

	// Dismiss: closed for good, listed as dismissed.
	d := add("Errors return problem+json")
	if _, err := store.AddBrainConflict(ctx, db, d.ID, c.ID, "body format", 0, 3); err != nil {
		t.Fatal(err)
	}
	if code := e.get(t, "/v1/brain/conflicts", &list); code != 200 || len(list.Conflicts) != 1 {
		t.Fatalf("open: %+v", list)
	}
	if code, out := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d", list.Conflicts[0].ID), map[string]any{"action": "dismiss", "note": "both hold"}); code != 200 {
		t.Fatalf("dismiss: %d %v", code, out)
	}
	if code := e.get(t, "/v1/brain/conflicts?state=dismissed", &list); code != 200 || len(list.Conflicts) != 1 || list.Conflicts[0].Note != "both hold" || list.Open != 0 {
		t.Errorf("dismissed: %+v", list)
	}
	if code, _ := brainDo(t, e, "GET", "/v1/brain/conflicts?state=maybe", nil); code != 400 {
		t.Errorf("unknown state: %d", code)
	}
}
