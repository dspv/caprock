package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// contractTool is one tool's entry in testdata/contract.json.
type contractTool struct {
	Input    map[string]string `json:"input"`
	Required []string          `json:"required"`
	// Args are what the tool is called with against the fixture; null for
	// a tool the fixture cannot answer (ci_status needs a GitHub remote).
	// "$memory_id" stands for a memory's id.
	Args   map[string]any `json:"args"`
	Output []string       `json:"output"`
}

// The MCP tools change additively only (ADR-078, amended 2026-11-28):
// agents, their prompts and the user's own scripts call these names with
// these arguments and read these keys, and nothing tells them a key went
// away. A rename is a new tool name. This fails on a removed or renamed
// tool, argument or answer key, a retyped argument, or an argument made
// required; a new tool, argument or key passes and is logged until it is
// added to the contract.
func TestMCPContract(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Tools map[string]contractTool `json:"tools"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	for name := range f.tools {
		if _, ok := c.Tools[name]; !ok {
			t.Logf("tool %s is not in testdata/contract.json yet", name)
		}
	}
	names := make([]string, 0, len(c.Tools))
	for n := range c.Tools {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		want := c.Tools[name]
		tl, ok := f.tools[name]
		if !ok {
			t.Errorf("tool %s was removed or renamed: keep it, and give a new tool a new name", name)
			continue
		}
		props, _ := tl.Schema["properties"].(map[string]any)
		for arg, typ := range want.Input {
			p, ok := props[arg].(map[string]any)
			if !ok {
				t.Errorf("%s: argument %s was removed or renamed", name, arg)
				continue
			}
			if p["type"] != typ {
				t.Errorf("%s: argument %s is %v, was %s", name, arg, p["type"], typ)
			}
		}
		for arg := range props {
			if _, ok := want.Input[arg]; !ok {
				t.Logf("%s: argument %s is not in the contract yet", name, arg)
			}
		}
		req, _ := tl.Schema["required"].([]string)
		for _, r := range req {
			if !slices.Contains(want.Required, r) {
				t.Errorf("%s: argument %s became required, which breaks every caller that omits it", name, r)
			}
		}
		if want.Args == nil {
			continue
		}
		args := map[string]any{}
		for k, v := range want.Args {
			if v == "$memory_id" {
				s, _ := f.call(t, "search_memories", map[string]any{"query": "sso"})
				v = s["memories"].([]any)[0].(map[string]any)["id"]
			}
			args[k] = v
		}
		out, errText := f.call(t, name, args)
		if errText != "" {
			t.Errorf("%s%v: %s", name, args, errText)
			continue
		}
		for _, key := range want.Output {
			if !hasKey(out, key) {
				t.Errorf("%s: answer key %s was removed or renamed", name, key)
			}
		}
	}
}

// hasKey reports whether a dotted path is in v; "a[]" steps into each
// element of the list a, and an empty list has every key.
func hasKey(v any, path string) bool {
	head, rest, _ := strings.Cut(path, ".")
	list := strings.HasSuffix(head, "[]")
	head = strings.TrimSuffix(head, "[]")
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	x, ok := m[head]
	if !ok {
		return false
	}
	switch {
	case list:
		xs, ok := x.([]any)
		if !ok {
			return false
		}
		for _, e := range xs {
			if rest == "" {
				continue
			}
			if !hasKey(e, rest) {
				return false
			}
		}
		return true
	case rest == "":
		return true
	default:
		return hasKey(x, rest)
	}
}
