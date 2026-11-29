package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// On a computer whose 2nd Brain's home is another (ADR-118) every brain
// tool's answer names the home, and says when it is offline that the answer
// is this computer's copy; on the home itself nothing is added.
func TestBrainToolsNameTheHome(t *testing.T) {
	var status atomic.Value
	status.Store(`{"on": true, "home": {"name": "MacBook", "last_heard": 1, "stale": true}}`)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/brain/sync", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(status.Load().(string))) })
	mux.HandleFunc("GET /v1/brain", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"nodes": [{"id": 1, "kind": "decision", "title": "Ship on Fridays"}], "edges": [], "total": 1}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	var search Tool
	for _, x := range Tools(&Client{Base: func() (string, error) { return srv.URL, nil }}, t.TempDir()) {
		if x.Name == "search_memories" {
			search = x
		}
	}
	call := func() map[string]any {
		t.Helper()
		out, err := search.Call(context.Background(), json.RawMessage(`{"query": "Fridays"}`))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(out)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	m := call()
	h, ok := m["brain_home"].(map[string]any)
	if !ok || h["name"] != "MacBook" || h["offline"] != true || !strings.Contains(h["note"].(string), "offline") {
		t.Fatalf("offline home: %v", m["brain_home"])
	}

	// The home itself: no home of its own.
	status.Store(`{"on": true}`)
	tl2 := Tools(&Client{Base: func() (string, error) { return srv.URL, nil }}, t.TempDir())
	for _, x := range tl2 {
		if x.Name == "search_memories" {
			search = x
		}
	}
	if m := call(); m["brain_home"] != nil {
		t.Fatalf("the home named a home: %v", m["brain_home"])
	}
}
