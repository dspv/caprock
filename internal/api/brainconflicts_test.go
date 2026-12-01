package api

import (
	"context"
	"encoding/json"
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

// brainPost POSTs body and reads the answer into out.
func brainPost(t *testing.T, e *env, path string, body, out any) int {
	t.Helper()
	code, m := brainDo(t, e, "POST", path, body)
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
	return code
}

// Write a new rule: the draft comes from the engine (or none, with why,
// without it); saving keeps the rule, supersedes both and closes the
// conflict; a rule without a title is 400, a second one 409. turn=1 lists
// at most two open conflicts, the oldest used first.
func TestBrainConflictNewRuleAndTurn(t *testing.T) {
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
	a, b, c, d := add("All API errors return 400"), add("Validation errors return 422"), add("Auth errors return 401"), add("Missing ones return 404")
	for i, o := range []store.BrainNode{b, c, d} {
		if _, err := store.AddBrainConflictUsed(ctx, db, a.ID, o.ID, "status codes clash", 0, 5, int64(30-10*i)); err != nil {
			t.Fatal(err)
		}
	}
	var list struct {
		Conflicts []store.BrainConflict `json:"conflicts"`
		Open      int                   `json:"open"`
		Shown     int                   `json:"shown"`
	}
	if code := e.get(t, "/v1/brain/conflicts?turn=1", &list); code != 200 || list.Open != 3 || list.Shown != 2 || len(list.Conflicts) != 2 ||
		list.Conflicts[0].B.ID != d.ID || list.Conflicts[1].B.ID != c.ID {
		t.Fatalf("turn: %d %+v", code, list)
	}
	first := list.Conflicts[0].ID

	// No engine: no draft, the editor opens empty.
	var dr struct {
		Draft BrainRuleDraft `json:"draft"`
	}
	if code, out := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d/draft", first), nil); code != 200 || out["draft"].(map[string]any)["drafted"] != false {
		t.Errorf("draft without the engine: %d %v", code, out)
	}
	f := &fakeBrainAuto{draft: BrainRuleDraft{Title: "Missing resources return 404; the rest 400", Drafted: true}}
	e.api.d.BrainAuto = f
	if code := brainPost(t, e, fmt.Sprintf("/v1/brain/conflicts/%d/draft", first), nil, &dr); code != 200 || !dr.Draft.Drafted || dr.Draft.Title != f.draft.Title || len(f.drafts) != 1 || f.drafts[0] != first {
		t.Fatalf("draft: %d %+v %v", code, dr, f.drafts)
	}
	if code, _ := brainDo(t, e, "POST", "/v1/brain/conflicts/999/draft", nil); code != 404 {
		t.Errorf("draft of an unknown conflict: %d", code)
	}

	if code, _ := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d", first), map[string]any{"action": "rule", "title": " "}); code != 400 {
		t.Errorf("a rule without a title: %d", code)
	}
	var saved struct {
		Conflict store.BrainConflict `json:"conflict"`
		Node     store.BrainNode     `json:"node"`
	}
	if code := brainPost(t, e, fmt.Sprintf("/v1/brain/conflicts/%d", first), map[string]any{"action": "rule", "title": dr.Draft.Title, "summary": "404 says it is gone."}, &saved); code != 200 {
		t.Fatalf("rule: %d", code)
	}
	if saved.Node.ID == 0 || saved.Node.Title != dr.Draft.Title || saved.Conflict.State != store.BrainConflictResolved || saved.Conflict.Kept != saved.Node.ID {
		t.Errorf("saved %+v", saved)
	}
	for _, id := range []int64{a.ID, d.ID} {
		if n, _ := store.GetBrainNode(ctx, db, id); n.SupersededBy != saved.Node.ID {
			t.Errorf("#%d superseded by %d", id, n.SupersededBy)
		}
	}
	// A was in every conflict: replaced, it closes them all.
	if code := e.get(t, "/v1/brain/conflicts?turn=1", &list); code != 200 || list.Open != 0 || len(list.Conflicts) != 0 {
		t.Errorf("after the rule: %+v", list)
	}
	if code, _ := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d/draft", first), nil); code != 409 {
		t.Errorf("draft of a closed conflict: %d", code)
	}
	if code, _ := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/conflicts/%d", first), map[string]any{"action": "rule", "title": "Again"}); code != 409 {
		t.Errorf("a second rule: %d", code)
	}
}

// What an agent reads through the MCP tools (agents=1) — search_memories,
// current_decisions, get_memory — is handed to the check on use; what the
// screen reads is not.
func TestBrainReadsByAgentsQueueTheCheckOnUse(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	db := e.st.DB()
	n, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: "decision", Title: "All API errors return 400", Source: store.BrainSource{Project: "caprock"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeBrainAuto{}
	e.api.d.BrainAuto = f
	var v map[string]any
	for _, p := range []string{"/v1/brain?project=caprock", "/v1/brain/decisions?project=caprock", fmt.Sprintf("/v1/brain/nodes/%d", n.ID)} {
		if code := e.get(t, p, &v); code != 200 {
			t.Fatalf("%s: %d", p, code)
		}
	}
	if len(f.used) != 0 {
		t.Errorf("the screen's reads queued %d", len(f.used))
	}
	for _, p := range []string{"/v1/brain?project=caprock&agents=1", "/v1/brain/decisions?project=caprock&agents=1", fmt.Sprintf("/v1/brain/nodes/%d?agents=1", n.ID)} {
		before := len(f.used)
		if code := e.get(t, p, &v); code != 200 {
			t.Fatalf("%s: %d", p, code)
		}
		if len(f.used) <= before || f.used[len(f.used)-1].ID != n.ID {
			t.Errorf("%s did not queue the decision: %+v", p, f.used)
		}
	}
}
