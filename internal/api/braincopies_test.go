package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/obsidian"
	"github.com/dspv/caprock/internal/store"
)

func TestBrainCopyLifecycle(t *testing.T) {
	e := newEnv(t)
	e.api.d.BrainCopies = &obsidian.Exporter{Store: e.st}
	if _, _, err := store.InsertBrainNode(context.Background(), e.st.DB(), store.BrainNode{Kind: store.BrainDecision, Title: "Keep SQLite", Summary: "One machine."}, 1); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if code, _ := brainDo(t, e, "POST", "/v1/brain/copies", map[string]any{"dir": "relative"}); code != 400 {
		t.Fatalf("relative dir: %d", code)
	}
	if code, _ := brainDo(t, e, "POST", "/v1/brain/copies", map[string]any{"dir": dir, "subfolder": "../out"}); code != 400 {
		t.Fatalf("subfolder escaping: %d", code)
	}
	code, out := brainDo(t, e, "POST", "/v1/brain/copies", map[string]any{"dir": dir})
	if code != 201 {
		t.Fatalf("add: %d %v", code, out)
	}
	c := out["copy"].(map[string]any)
	id := int64(c["id"].(float64))
	if c["on"] != true || c["memories"].(float64) != 1 || c["subfolder"] != store.BrainExportSubfolder {
		t.Fatalf("copy: %v", c)
	}
	if code, _ := brainDo(t, e, "POST", "/v1/brain/copies", map[string]any{"dir": dir}); code != 409 {
		t.Fatalf("second copy: %d", code)
	}
	if code, _ := brainDo(t, e, "PATCH", fmt.Sprintf("/v1/brain/copies/%d", id), map[string]any{}); code != 400 {
		t.Fatalf("empty patch: %d", code)
	}
	if code, out := brainDo(t, e, "PATCH", fmt.Sprintf("/v1/brain/copies/%d", id), map[string]any{"on": false}); code != 200 || out["copy"].(map[string]any)["on"] != false {
		t.Fatalf("off: %d %v", code, out)
	}
	if code, out := brainDo(t, e, "POST", fmt.Sprintf("/v1/brain/copies/%d/write", id), map[string]any{}); code != 200 || out["result"].(map[string]any)["unchanged"].(float64) != 1 {
		t.Fatalf("write now: %d %v", code, out)
	}
	code, out = brainDo(t, e, "DELETE", fmt.Sprintf("/v1/brain/copies/%d", id), nil)
	if code != 200 || out["removed"].(float64) != 1 {
		t.Fatalf("remove: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, store.BrainExportSubfolder)); !os.IsNotExist(err) {
		t.Fatalf("subfolder left: %v", err)
	}
	if code, _ := brainDo(t, e, "DELETE", fmt.Sprintf("/v1/brain/copies/%d", id), nil); code != 404 {
		t.Fatalf("remove again: %d", code)
	}
}

func TestBrainCopiesAreMachineOnly(t *testing.T) {
	e := newPairEnv(t)
	code, _ := e.codeAs(t, `{"role":"controller"}`)
	dev := e.redeem(t, code)
	for _, req := range [][2]string{{"GET", "/v1/brain/copies"}, {"POST", "/v1/brain/copies"}, {"PATCH", "/v1/brain/copies/1"}, {"POST", "/v1/brain/copies/1/write"}, {"DELETE", "/v1/brain/copies/1"}} {
		if w := e.asDevice(req[0], req[1], dev.Token); w.Code != 403 {
			t.Fatalf("%s %s: %d", req[0], req[1], w.Code)
		}
	}
}
