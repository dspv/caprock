package mcp

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

var updateDoc = flag.Bool("update-doc", false, "rewrite the generated tool reference in docs/building-on-caprock.md")

const (
	docPath  = "../../docs/building-on-caprock.md"
	docBegin = "<!-- mcp-tools:begin — generated from internal/mcp/testdata/contract.json; `go test ./internal/mcp -run TestIntegrationDocTools -update-doc` rewrites it -->"
	docEnd   = "<!-- mcp-tools:end -->"
)

// contractFile is testdata/contract.json as a whole.
type contractFile struct {
	ContractVersion int                     `json:"contract_version"`
	Tools           map[string]contractTool `json:"tools"`
}

func readContract(t *testing.T) contractFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c contractFile
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// The contract version a consumer reads in initialize is the one the golden
// file is at (ADR-116).
func TestContractVersion(t *testing.T) {
	if c := readContract(t); c.ContractVersion != ContractVersion {
		t.Fatalf("testdata/contract.json is at contract_version %d, server.go's ContractVersion is %d: move them together", c.ContractVersion, ContractVersion)
	}
}

// The integration guide's tool reference is the golden contract, written
// out: a tool, argument or answer key cannot be in one and not the other.
func TestIntegrationDocTools(t *testing.T) {
	want := toolReference(readContract(t))
	doc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	i, j := bytes.Index(doc, []byte(docBegin)), bytes.Index(doc, []byte(docEnd))
	if i < 0 || j < i {
		t.Fatalf("%s has no %q … %q block", docPath, docBegin, docEnd)
	}
	got := string(doc[i+len(docBegin) : j])
	if got == want {
		return
	}
	if *updateDoc {
		out := append([]byte{}, doc[:i+len(docBegin)]...)
		out = append(out, want...)
		out = append(out, doc[j:]...)
		if err := os.WriteFile(docPath, out, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("the tool reference in %s differs from testdata/contract.json; rerun with -update-doc", docPath)
}

// toolReference renders the contract as Markdown, one section per tool in
// name order. Titles come from the tools themselves.
func toolReference(c contractFile) string {
	titles := map[string]string{}
	for _, tl := range (&tools{now: time.Now}).list() {
		titles[tl.Name] = tl.Title
	}
	names := make([]string, 0, len(c.Tools))
	for n := range c.Tools {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nContract version **%d**, %d tools.\n", c.ContractVersion, len(names))
	for _, n := range names {
		tl := c.Tools[n]
		fmt.Fprintf(&b, "\n### `%s`\n\n", n)
		if t := titles[n]; t != "" {
			fmt.Fprintf(&b, "%s.\n\n", strings.TrimSuffix(t, "."))
		}
		args := make([]string, 0, len(tl.Input))
		for a := range tl.Input {
			args = append(args, a)
		}
		sort.Strings(args)
		in := make([]string, 0, len(args))
		for _, a := range args {
			req := ""
			for _, r := range tl.Required {
				if r == a {
					req = ", required"
				}
			}
			in = append(in, fmt.Sprintf("`%s` (%s%s)", a, tl.Input[a], req))
		}
		if len(in) == 0 {
			b.WriteString("- **Input:** none.\n")
		} else {
			fmt.Fprintf(&b, "- **Input:** %s.\n", strings.Join(in, ", "))
		}
		if len(tl.Output) == 0 {
			b.WriteString("- **Output:** free-form; no key is part of the contract yet.\n")
			continue
		}
		out := make([]string, len(tl.Output))
		for i, k := range tl.Output {
			out[i] = "`" + k + "`"
		}
		fmt.Fprintf(&b, "- **Output:** %s.\n", strings.Join(out, ", "))
	}
	b.WriteString("\n")
	return b.String()
}
