package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// --- What a module publishes to agents (ADR-076, amended 2026-12-07) ---
//
// A Caprock module may name, in its module.json's "agents", store
// collections the user's agents may read. module_docs lists a collection's
// ids, module_doc reads one; either, with no module or no collection, lists
// what is published. Only modules installed and named by the admin key right
// now are seen: the daemon answers GET /v1/agent-docs for those alone, and
// checks the collection again on every read.

const (
	// maxModuleDocs is the most ids module_docs returns.
	maxModuleDocs = 100
	// maxModuleDocBytes is the most of one document module_doc returns, so
	// the answer stays whole JSON under the 48 KiB clip (DefaultMaxText).
	maxModuleDocBytes = 32 << 10
	// maxModuleFields is how many top-level field names a cut document lists.
	maxModuleFields = 100
)

var (
	moduleIDRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	moduleNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// agentModule is one module that publishes to agents, as the daemon lists it.
type agentModule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	About       string   `json:"about,omitempty"`
	Collections []string `json:"collections"`
}

const moduleArgDesc = "A Caprock module's id (from module_docs with no arguments). Omit to list the modules that publish documents to agents."

func (t *tools) moduleTools() []Tool {
	return []Tool{
		{
			Name:  "module_docs",
			Title: "A module's published documents",
			Description: "Caprock modules (the user's own screens inside Caprock) may publish some of their data to agents. " +
				"With no arguments, lists the modules that do, each with what it publishes (collections) and a line about it; with module and collection, " +
				"the ids of that collection's documents, most recently updated first, with when each was updated. Read one with module_doc. " +
				fmt.Sprintf("At most %d ids; total says how many there are.", maxModuleDocs),
			Schema: obj(map[string]any{
				"module":     str(moduleArgDesc),
				"collection": str("One of the collections the module publishes. Omit to see them."),
				"limit":      intArg(fmt.Sprintf("How many ids (default and at most %d).", maxModuleDocs), maxModuleDocs),
			}),
			Call: t.moduleDocs,
		},
		{
			Name:  "module_doc",
			Title: "Read a module's document",
			Description: "One document a Caprock module publishes to agents, as JSON (data), with when it was made and last updated. " +
				"Find the module, collection and id with module_docs; with no arguments this lists the modules that publish, as module_docs does. " +
				fmt.Sprintf("A document over %d KB comes back cut: data_text holds its start, cut is true and fields names its top-level keys.", maxModuleDocBytes>>10),
			Schema: obj(map[string]any{
				"module":     str(moduleArgDesc),
				"collection": str("One of the collections the module publishes."),
				"id":         str("The document's id, from module_docs."),
			}),
			Call: t.moduleDoc,
		},
	}
}

// publishing is every module that publishes to agents, or the one named.
func (t *tools) publishing(ctx context.Context, module string) ([]agentModule, error) {
	var v struct {
		Modules []agentModule `json:"modules"`
	}
	if err := t.c.get(ctx, "/v1/agent-docs", nil, &v); err != nil {
		return nil, err
	}
	if module == "" {
		return v.Modules, nil
	}
	for _, m := range v.Modules {
		if m.ID == module {
			return []agentModule{m}, nil
		}
	}
	return nil, noModule(module, v.Modules)
}

// noModule is the answer for a module that is unknown, not installed, not
// named by the admin key, or publishing nothing: all the same to an agent.
func noModule(module string, have []agentModule) error {
	msg := fmt.Sprintf("No module %q publishes documents to agents on this computer.", clipRunes(module, 40))
	if len(have) == 0 {
		return errors.New(msg + " None does.")
	}
	ids := make([]string, len(have))
	for i, m := range have {
		ids[i] = m.ID
	}
	return errors.New(msg + " Modules that do: " + strings.Join(ids, ", ") + ".")
}

// moduleListing is the answer to a call with no module, or no collection.
func moduleListing(mods []agentModule) map[string]any {
	if mods == nil {
		mods = []agentModule{}
	}
	note := "Each module publishes the collections listed; read their ids with module_docs {module, collection}, a document with module_doc {module, collection, id}."
	if len(mods) == 0 {
		note = "No installed module publishes documents to agents on this computer."
	}
	return map[string]any{"modules": mods, "note": note}
}

// moduleTarget checks module and collection and finds what the module
// publishes. A nil module means the caller is answered with the listing.
func (t *tools) moduleTarget(ctx context.Context, module, collection string) (*agentModule, map[string]any, error) {
	module, collection = strings.TrimSpace(module), strings.TrimSpace(collection)
	if module != "" && !moduleIDRe.MatchString(module) {
		mods, err := t.publishing(ctx, "")
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, noModule(module, mods)
	}
	mods, err := t.publishing(ctx, module)
	if err != nil {
		return nil, nil, err
	}
	if module == "" || collection == "" {
		return nil, moduleListing(mods), nil
	}
	m := mods[0]
	if !moduleNameRe.MatchString(collection) || !slices.Contains(m.Collections, collection) {
		return nil, nil, fmt.Errorf("module %q does not publish collection %q to agents; it publishes %s", m.ID, clipRunes(collection, 128), strings.Join(m.Collections, ", "))
	}
	return &m, nil, nil
}

func agentDocsPath(module, collection string) string {
	return "/v1/agent-docs/" + url.PathEscape(module) + "/" + url.PathEscape(collection)
}

func (t *tools) moduleDocs(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		Module     string `json:"module"`
		Collection string `json:"collection"`
		Limit      int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	m, listing, err := t.moduleTarget(ctx, a.Module, a.Collection)
	if err != nil || listing != nil {
		return listing, err
	}
	coll := strings.TrimSpace(a.Collection)
	var v struct {
		Docs []struct {
			ID        string `json:"id"`
			UpdatedAt int64  `json:"updated_at"`
		} `json:"docs"`
		Total int `json:"total"`
	}
	q := url.Values{"limit": {strconv.Itoa(clampLimit(a.Limit, maxModuleDocs, maxModuleDocs))}}
	if err := t.c.get(ctx, agentDocsPath(m.ID, coll), q, &v); err != nil {
		return nil, err
	}
	type doc struct {
		ID        string `json:"id"`
		UpdatedAt string `json:"updated_at,omitempty"`
	}
	docs := make([]doc, 0, len(v.Docs))
	for _, d := range v.Docs {
		docs = append(docs, doc{ID: d.ID, UpdatedAt: when(d.UpdatedAt)})
	}
	out := map[string]any{"module": m.ID, "collection": coll, "docs": docs, "total": v.Total}
	if more := v.Total - len(docs); more > 0 {
		out["docs_not_shown"] = more
	}
	if len(docs) == 0 {
		out["note"] = "The collection holds no document yet."
	}
	return out, nil
}

func (t *tools) moduleDoc(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		Module     string `json:"module"`
		Collection string `json:"collection"`
		// ID is a string; a number is taken as its digits, since an id such
		// as 20261206 is easily sent as one.
		ID json.RawMessage `json:"id"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	id, err := docID(a.ID)
	if err != nil {
		return nil, err
	}
	m, listing, err := t.moduleTarget(ctx, a.Module, a.Collection)
	if err != nil || listing != nil {
		return listing, err
	}
	coll := strings.TrimSpace(a.Collection)
	if id == "" {
		return nil, errors.New("id is required: list the collection's ids with module_docs")
	}
	if !moduleNameRe.MatchString(id) {
		return nil, fmt.Errorf("no document %q in %s/%s", clipRunes(id, 128), m.ID, coll)
	}
	var v struct {
		Doc struct {
			ID        string          `json:"id"`
			Data      json.RawMessage `json:"data"`
			CreatedAt int64           `json:"created_at"`
			UpdatedAt int64           `json:"updated_at"`
		} `json:"doc"`
	}
	if err := t.c.get(ctx, agentDocsPath(m.ID, coll)+"/"+url.PathEscape(id), nil, &v); err != nil {
		return nil, err
	}
	out := map[string]any{"module": m.ID, "collection": coll, "id": v.Doc.ID,
		"created_at": when(v.Doc.CreatedAt), "updated_at": when(v.Doc.UpdatedAt)}
	var compact bytes.Buffer
	if err := json.Compact(&compact, v.Doc.Data); err != nil {
		return nil, fmt.Errorf("the document is not readable JSON: %w", err)
	}
	if compact.Len() <= maxModuleDocBytes {
		out["data"] = json.RawMessage(compact.Bytes())
		return out, nil
	}
	out["cut"] = true
	out["bytes"] = compact.Len()
	out["data_text"] = cutJSONText(compact.String(), maxModuleDocBytes)
	var fields map[string]json.RawMessage
	if json.Unmarshal(compact.Bytes(), &fields) == nil {
		names := make([]string, 0, len(fields))
		for k := range fields {
			names = append(names, k)
		}
		slices.Sort(names)
		if len(names) > maxModuleFields {
			names = names[:maxModuleFields]
		}
		out["fields"] = names
	}
	out["note"] = fmt.Sprintf("The document is %d KB; data_text is its first part, cut so the answer stays under %d KB. "+
		"Ask the user for the part you need, or read a smaller document.", compact.Len()>>10, maxModuleDocBytes>>10)
	return out, nil
}

// docID reads module_doc's id: a string, or a number as its digits.
func docID(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s), nil
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String(), nil
	}
	return "", errors.New("bad arguments: id is a document's id, a string from module_docs")
}

// cutJSONText is the longest start of s whose JSON string encoding, quotes
// included, fits in n bytes: a quote or backslash takes two bytes once
// encoded, '<', '>' and '&' six (encoding/json escapes them).
func cutJSONText(s string, n int) string {
	size := 2
	for i, r := range s {
		w := utf8.RuneLen(r)
		switch {
		case r == '"' || r == '\\' || r == '\n' || r == '\r' || r == '\t':
			w = 2
		case r < 0x20 || r == '<' || r == '>' || r == '&' || r == ' ' || r == ' ' || r == utf8.RuneError:
			w = 6
		}
		if size+w > n {
			return s[:i]
		}
		size += w
	}
	return s
}
