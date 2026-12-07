package mcp

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/modules"
	"github.com/dspv/caprock/internal/store"
)

type fakeAdmin struct{ key string }

func (f *fakeAdmin) AdminKey() string           { return f.key }
func (f *fakeAdmin) SetAdminKey(k string) error { f.key = k; return nil }

// seedModules installs the fixture's modules in a data directory of the
// test's own, signs an admin key with a key pair of its own naming two of
// them, and writes their documents:
//
//   - ops: keyed, publishes geo and geo-run; also holds telegram, unpublished.
//   - quiet: keyed, publishes nothing.
//   - hidden: publishes geo, but the key does not name it (an admin-gated
//     module on a computer whose key does not open it).
func seedModules(t *testing.T, db *sql.DB, ms int64) (string, *fakeAdmin, func(string) (modules.Grant, error)) {
	t.Helper()
	ctx := context.Background()
	dataDir := t.TempDir()
	for id, manifest := range map[string]string{
		"ops":    `{"id":"ops","name":"Ops","agents":{"collections":["geo","geo-run"],"about":"The GEO summary (geo/summary) and each day's run."}}`,
		"quiet":  `{"id":"quiet","name":"Quiet"}`,
		"hidden": `{"id":"hidden","name":"Hidden","agents":{"collections":["geo"]}}`,
	} {
		dir := filepath.Join(modules.Root(dataDir), id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for f, b := range map[string]string{modules.ManifestFile: manifest, modules.Entry: "<!doctype html>"} {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(b), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	big := `{"rows":"` + strings.Repeat(`a\"b\\`, 20<<10) + `","z":1}`
	for _, d := range []struct {
		module, coll, id, data string
		at                     int64
	}{
		{"ops", "geo", "summary", `{"score":71,"top":["caprock.dev"],"token":"` + leakedKey + `"}`, ms},
		{"ops", "geo-run", "2026-12-05", `{"n":5}`, ms - 2000},
		{"ops", "geo-run", "2026-12-06", big, ms - 1000},
		{"ops", "telegram", "1-1", `{"text":"private"}`, ms},
		{"hidden", "geo", "summary", `{"secret":"nope"}`, ms},
	} {
		if _, err := store.SetModuleDoc(ctx, db, d.module, d.coll, d.id, []byte(d.data), d.at); err != nil {
			t.Fatal(err)
		}
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := base64.RawURLEncoding.EncodeToString([]byte(`{"v":1,"sub":"someone","role":"admin","modules":["ops","quiet"],"iat":"2026-12-07"}`))
	key := modules.KeyPrefix + body + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, []byte(body)))
	return dataDir, &fakeAdmin{key: key}, func(k string) (modules.Grant, error) { return modules.ParseKeyWith(k, pub) }
}

func TestModuleDocsListsWhatIsPublished(t *testing.T) {
	f := newFixture(t)
	for _, tool := range []string{"module_docs", "module_doc"} {
		for _, args := range []map[string]any{{}, {"collection": "geo"}} {
			out, errText := f.call(t, tool, args)
			if errText != "" {
				t.Fatalf("%s%v: %s", tool, args, errText)
			}
			mods := out["modules"].([]any)
			if len(mods) != 1 {
				t.Fatalf("%s%v: modules = %v, want ops alone (quiet publishes nothing, hidden is not keyed)", tool, args, mods)
			}
			m := mods[0].(map[string]any)
			if m["id"] != "ops" || m["name"] != "Ops" || !strings.Contains(m["about"].(string), "geo/summary") || len(m["collections"].([]any)) != 2 {
				t.Errorf("%s: module = %v", tool, m)
			}
		}
		// Only module: that module's collections.
		if out, errText := f.call(t, tool, map[string]any{"module": "ops"}); errText != "" || len(out["modules"].([]any)) != 1 {
			t.Errorf("%s {module}: %v %s", tool, out, errText)
		}
	}
}

func TestModuleDocsReadsADeclaredCollection(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "module_docs", map[string]any{"module": "ops", "collection": "geo-run"})
	if errText != "" {
		t.Fatal(errText)
	}
	docs := out["docs"].([]any)
	if out["total"] != float64(2) || len(docs) != 2 || docs[0].(map[string]any)["id"] != "2026-12-06" || docs[0].(map[string]any)["updated_at"] == "" {
		t.Errorf("docs = %v", out)
	}
	if out, _ := f.call(t, "module_docs", map[string]any{"module": "ops", "collection": "geo-run", "limit": 1}); out["docs_not_shown"] != float64(1) {
		t.Errorf("limit 1: %v", out)
	}

	// The happy path, redacted as every answer is.
	out, errText = f.call(t, "module_doc", map[string]any{"module": "ops", "collection": "geo", "id": "summary"})
	if errText != "" {
		t.Fatal(errText)
	}
	data := out["data"].(map[string]any)
	if data["score"] != float64(71) || out["id"] != "summary" || out["updated_at"] == "" || out["cut"] != nil {
		t.Errorf("doc = %v", out)
	}
	if !strings.Contains(data["token"].(string), "[redacted") {
		t.Errorf("the key in the document was not redacted: %v", data["token"])
	}
}

func TestModuleDocRefusesWhatIsNotPublished(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"module_docs", map[string]any{"module": "ops", "collection": "telegram"}, "does not publish collection"},
		{"module_doc", map[string]any{"module": "ops", "collection": "telegram", "id": "1-1"}, "does not publish collection"},
		{"module_doc", map[string]any{"module": "ops", "collection": "geo*", "id": "summary"}, "does not publish collection"},
		{"module_doc", map[string]any{"module": "ops", "collection": "../telegram", "id": "1-1"}, "does not publish collection"},
		// An admin-gated module whose key is absent reads as an unknown one.
		{"module_doc", map[string]any{"module": "hidden", "collection": "geo", "id": "summary"}, `No module "hidden"`},
		{"module_docs", map[string]any{"module": "hidden"}, `No module "hidden"`},
		{"module_docs", map[string]any{"module": "nobody", "collection": "geo"}, `No module "nobody"`},
		{"module_docs", map[string]any{"module": "quiet", "collection": "geo"}, `No module "quiet"`},
		{"module_doc", map[string]any{"module": "../ops", "collection": "geo", "id": "summary"}, "No module"},
		{"module_doc", map[string]any{"module": "ops", "collection": "geo"}, "id is required"},
		{"module_doc", map[string]any{"module": "ops", "collection": "geo", "id": "missing"}, "not found"},
		{"module_doc", map[string]any{"module": "ops", "collection": "geo-run", "id": 20261205}, `no document "20261205"`},
		{"module_doc", map[string]any{"module": "ops", "collection": "geo", "id": []int{1}}, "bad arguments"},
		{"module_doc", map[string]any{"module": "ops", "collection": "geo", "id": "../x"}, "no document"},
	} {
		out, errText := f.call(t, tc.tool, tc.args)
		if !strings.Contains(errText, tc.want) {
			t.Errorf("%s%v = %v %q, want an error saying %q", tc.tool, tc.args, out, errText, tc.want)
		}
		if strings.Contains(errText, "nope") || strings.Contains(errText, "private") {
			t.Errorf("%s%v leaked a document: %s", tc.tool, tc.args, errText)
		}
	}
	// Unknown and admin-gated name the modules that do publish, and nothing of the other.
	_, errText := f.call(t, "module_docs", map[string]any{"module": "hidden", "collection": "geo"})
	if !strings.Contains(errText, "Modules that do: ops.") {
		t.Errorf("hidden: %s", errText)
	}
}

// A document over the cap comes back cut, still as whole JSON under the
// server's own clip, with its size and its fields named.
func TestModuleDocCutsALargeDocument(t *testing.T) {
	f := newFixture(t)
	out, errText := f.call(t, "module_doc", map[string]any{"module": "ops", "collection": "geo-run", "id": "2026-12-06"})
	if errText != "" {
		t.Fatal(errText)
	}
	if out["cut"] != true || out["data"] != nil || out["bytes"].(float64) <= maxModuleDocBytes {
		t.Fatalf("cut = %v, bytes %v", out["cut"], out["bytes"])
	}
	text := out["data_text"].(string)
	if !strings.HasPrefix(text, `{"rows":"a\"b`) || len(mustJSON(t, text)) > maxModuleDocBytes {
		t.Errorf("data_text is %d bytes encoded, starts %q", len(mustJSON(t, text)), text[:min(20, len(text))])
	}
	if fs := out["fields"].([]any); len(fs) != 2 || fs[0] != "rows" || fs[1] != "z" {
		t.Errorf("fields = %v", fs)
	}
}

func TestCutJSONText(t *testing.T) {
	for _, s := range []string{strings.Repeat("a", 100), strings.Repeat(`"`, 100), strings.Repeat("<", 100), strings.Repeat("é", 100)} {
		got := cutJSONText(s, 40)
		if n := len(mustJSON(t, got)); n > 40 || !strings.HasPrefix(s, got) || got == "" {
			t.Errorf("cut %q… = %q (%d bytes encoded)", s[:4], got, n)
		}
	}
}
