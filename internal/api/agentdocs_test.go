package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/modules"
	"github.com/dspv/caprock/internal/store"
)

// installManifest installs module id with the given module.json.
func (e *moduleEnv) installManifest(t *testing.T, id, manifest string) {
	t.Helper()
	dir := filepath.Join(modules.Root(e.data), id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for f, b := range map[string]string{modules.ManifestFile: manifest, modules.Entry: "<!doctype html>"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

type agentDocList struct {
	Module     string               `json:"module"`
	Collection string               `json:"collection"`
	Docs       []store.ModuleDocRef `json:"docs"`
	Total      int                  `json:"total"`
}

// Agents read what a keyed module names in "agents", and nothing else: no
// other collection, no module the key does not name, nothing without a key.
func TestAgentDocs(t *testing.T) {
	e := newModuleEnv(t)
	e.installManifest(t, "ops", `{"id":"ops","name":"Ops","agents":{"collections":["geo","geo-run"],"about":"GEO summary and runs."}}`)
	e.installManifest(t, "quiet", `{"id":"quiet","name":"Quiet"}`)                                  // keyed, publishes nothing
	e.installManifest(t, "other", `{"id":"other","name":"Other","agents":{"collections":["geo"]}}`) // publishes, but the key does not name it
	db := e.st.DB()
	ctx := context.Background()
	for _, d := range []struct{ coll, id, data string }{
		{"geo", "summary", `{"score":7}`}, {"geo-run", "2026-12-06", `{"n":1}`}, {"telegram", "1-1", `{"text":"private"}`},
	} {
		if _, err := store.SetModuleDoc(ctx, db, "ops", d.coll, d.id, []byte(d.data), 10); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.SetModuleDoc(ctx, db, "other", "geo", "summary", []byte(`{}`), 10); err != nil {
		t.Fatal(err)
	}

	// No key: no module, and every module is the same 404.
	var mods struct {
		Modules []AgentModule `json:"modules"`
	}
	if code := e.get(t, "/v1/agent-docs", &mods); code != 200 || len(mods.Modules) != 0 {
		t.Fatalf("without a key: %d %+v", code, mods)
	}
	if code := e.get(t, "/v1/agent-docs/ops/geo/summary", nil); code != 404 {
		t.Errorf("a document without a key: %d, want 404", code)
	}

	e.admin.key = e.key(`"ops","quiet"`)
	if code := e.get(t, "/v1/agent-docs", &mods); code != 200 || len(mods.Modules) != 1 {
		t.Fatalf("with a key: %d %+v", code, mods)
	}
	if m := mods.Modules[0]; m.ID != "ops" || m.Name != "Ops" || m.About != "GEO summary and runs." || strings.Join(m.Collections, ",") != "geo,geo-run" {
		t.Errorf("module = %+v", m)
	}

	var list agentDocList
	if code := e.get(t, "/v1/agent-docs/ops/geo", &list); code != 200 || list.Total != 1 || len(list.Docs) != 1 || list.Docs[0].ID != "summary" || list.Docs[0].UpdatedAt != 10 {
		t.Errorf("list: %d %+v", code, list)
	}
	var one struct {
		Doc store.ModuleDoc `json:"doc"`
	}
	if code := e.get(t, "/v1/agent-docs/ops/geo/summary", &one); code != 200 || string(one.Doc.Data) != `{"score":7}` {
		t.Errorf("get: %d %s", code, one.Doc.Data)
	}

	for path, want := range map[string]int{
		"/v1/agent-docs/ops/telegram":             403, // not declared, though it holds documents
		"/v1/agent-docs/ops/telegram/1-1":         403,
		"/v1/agent-docs/ops/geo/missing":          404,
		"/v1/agent-docs/quiet/geo":                404, // keyed, publishes nothing: as unknown
		"/v1/agent-docs/other/geo/summary":        404, // publishes, the key does not name it
		"/v1/agent-docs/nobody/geo":               404,
		"/v1/agent-docs/ops/.hidden":              400,
		"/v1/agent-docs/ops/geo?limit=0":          400,
		"/v1/agent-docs/ops/geo?limit=101":        400,
		"/v1/agent-docs/ops/geo/summary?x=1":      200,
		"/v1/agent-docs/ops/geo-run/2026-12-06":   200,
		"/v1/agent-docs/ops/geo-run?limit=1":      200,
		"/v1/agent-docs/ops/geo-run/2026-12-07":   404,
		"/v1/agent-docs/ops/geo%2Frun/2026-12-06": 400,
	} {
		if code := e.get(t, path, nil); code != want {
			t.Errorf("%s: %d, want %d", path, code, want)
		}
	}

	// Only GET is routed: nothing here writes.
	if code := e.send(t, http.MethodPut, "/v1/agent-docs/ops/geo/summary", `{"score":0}`, nil); code < 400 {
		t.Errorf("PUT: %d, want a refusal", code)
	}
	if d, _ := store.GetModuleDoc(ctx, db, "ops", "geo", "summary"); string(d.Data) != `{"score":7}` {
		t.Errorf("the document changed: %s", d.Data)
	}
}

// A paired device never reads them, controller or not: they are the
// machine's agents' alone.
func TestAgentDocsAreTheMachines(t *testing.T) {
	s, _, viewer, controller := pairedPhones(t, Deps{})
	for _, p := range []string{"GET /v1/agent-docs", "GET /v1/agent-docs/{id}/{collection}", "GET /v1/agent-docs/{id}/{collection}/{doc}"} {
		for _, tok := range []string{viewer.Token, controller.Token} {
			if got, why := s.gate(phoneRequest(p, tok)); got != http.StatusForbidden {
				t.Errorf("%s from a device: %d (%s), want 403", p, got, why)
			}
		}
	}
}
