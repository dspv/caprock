package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// This computer's own name (2026-12-17): set here or by a computer linked
// with it, never by a phone; GET /v1/pair/me says it to a linked computer.
func TestPutComputerName(t *testing.T) {
	var mu sync.Mutex
	got := ""
	set := func(n string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		got = strings.TrimSpace(n)
		return got, nil
	}
	s, ps, _, controller := pairedPhones(t, Deps{SetComputerName: set})
	if w := serve(s, local("PUT", "/v1/computer/name", `{"name":" MBP-M5 "}`)); w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"MBP-M5"`) || got != "MBP-M5" {
		t.Fatalf("here: %d %s (%q)", w.Code, w.Body, got)
	}
	if w := serve(s, local("PUT", "/v1/computer/name", `{}`)); w.Code != 400 {
		t.Fatalf("no name: %d", w.Code)
	}
	laptop := pairedComputer(t, ps, "MacBook", true)
	if w := serve(s, fromDevice("PUT", "/v1/computer/name", `{"name":"Studio"}`, laptop.Token)); w.Code != 200 || got != "Studio" {
		t.Fatalf("from a linked computer: %d %s (%q)", w.Code, w.Body, got)
	}
	if w := serve(s, fromDevice("PUT", "/v1/computer/name", `{"name":"Phone"}`, controller.Token)); w.Code != http.StatusForbidden || got != "Studio" {
		t.Fatalf("a phone: %d (%q)", w.Code, got)
	}
}

// A rename of a linked computer here writes through the link, so that
// computer, and the phones paired with it, take the same name; a computer
// that cannot take it keeps its own, and the rename here stands.
func TestRenamingAComputerWritesThroughTheLink(t *testing.T) {
	var mu sync.Mutex
	var named []string
	far := http.NewServeMux()
	far.HandleFunc("PUT /v1/computer/name", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		named = append(named, req.Name)
		mu.Unlock()
		writeJSON(w, 200, map[string]string{"name": req.Name})
	})
	fm := &fakeMachines{status: "online", far: far}
	s := machinesServer(t, fm)
	if w := serve(s, local("PATCH", "/v1/machines/mini", `{"name":"MBP-M5"}`)); w.Code != 200 || fm.renamed != "MBP-M5" {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(named, ",") != "MBP-M5" {
		t.Fatalf("handed over %v", named)
	}

	old := &fakeMachines{status: "online"} // a Caprock from before: 404
	if w := serve(machinesServer(t, old), local("PATCH", "/v1/machines/mini", `{"name":"Den"}`)); w.Code != 200 || old.renamed != "Den" {
		t.Fatalf("an older computer: %d %s", w.Code, w.Body)
	}
}
