package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestBrainImportRoutes(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("- They compared another hotel near the river\n### Hotel by the river, again\n", 30)
	lifelog := "# Planning the Lisbon trip\n\n## Hotels\n" + long + "> [1](#startMs=1736933400000&endMs=1736933405000): words\n"
	var res struct {
		Sources map[string]struct{ Added int }
	}
	if code := e.send(t, http.MethodPost, "/v1/brain/imports?name=note.md", lifelog, &res); code != 200 || res.Sources["limitless"].Added != 1 {
		t.Fatalf("import %d %+v", code, res)
	}
	if code := e.send(t, http.MethodPost, "/v1/brain/imports?name=x.md", "# Notes", nil); code != 400 {
		t.Fatalf("not an export: %d", code)
	}
	var id int64
	if err := e.st.DB().QueryRow(`SELECT node_id FROM brain_imports`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	code, out := brainDo(t, e, "GET", "/v1/brain/nodes/"+strconv.FormatInt(id, 10), nil)
	if body, _ := out["body"].(string); code != 200 || !strings.HasPrefix(body, "Hotels\n- Hotel by the river") || len(body) < 500 {
		t.Fatalf("node %d %v", code, out)
	}
	if code, _ := brainDo(t, e, "DELETE", "/v1/brain/imports/omi", nil); code != 404 {
		t.Fatalf("another source: %d", code)
	}
	if code, out := brainDo(t, e, "DELETE", "/v1/brain/imports/limitless", nil); code != 200 || out["removed"] != float64(1) {
		t.Fatalf("remove %d %v", code, out)
	}
}

func TestBrainImportIsMachineOnly(t *testing.T) {
	e := newPairEnv(t)
	code, _ := e.codeAs(t, `{"role":"controller"}`)
	dev := e.redeem(t, code)
	for _, req := range [][2]string{{"GET", "/v1/brain/imports"}, {"POST", "/v1/brain/imports"}, {"DELETE", "/v1/brain/imports/bee"}} {
		if w := e.asDevice(req[0], req[1], dev.Token); w.Code != 403 {
			t.Fatalf("%s %s: %d", req[0], req[1], w.Code)
		}
	}
}
