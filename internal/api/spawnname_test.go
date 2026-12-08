package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestSpawnTakesAName: POST /v1/agents carries the session's name to the
// spawn, made one line as a rename makes it, and echoes it so a caller knows
// this daemon set it (`caprock new --name`).
func TestSpawnTakesAName(t *testing.T) {
	e := newEnv(t)
	fa := &fakeAgents{avail: true}
	h := New(Deps{Store: e.st, Version: "t", Token: "tok", Now: func() time.Time { return e.now }, Agents: fa})
	do := func(body string) (int, map[string]string) {
		req := httptest.NewRequest("POST", "/v1/agents", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		var out map[string]string
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return rr.Code, out
	}
	code, out := do(`{"cwd":"/tmp/x","name":"  Fix\n  checkout  "}`)
	if code != http.StatusOK || out["name"] != "Fix checkout" {
		t.Fatalf("spawn with a name: %d %v", code, out)
	}
	if got := fa.spawns[len(fa.spawns)-1]["name"]; got != "Fix checkout" {
		t.Errorf("spawn got name %v, want the one-line name", got)
	}
	// Blank is no name: none reaches the spawn and none is echoed.
	code, out = do(`{"cwd":"/tmp/x","name":"   "}`)
	if _, has := fa.spawns[len(fa.spawns)-1]["name"]; code != http.StatusOK || has || out["name"] != "" {
		t.Errorf("blank name: %d %v, spawn %v", code, out, fa.spawns[len(fa.spawns)-1])
	}
	if code, _ := do(`{"cwd":"/tmp/x","name":7}`); code != http.StatusBadRequest {
		t.Errorf("a name that is not a string: %d, want 400", code)
	}
}
