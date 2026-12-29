package teamapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// upAllowlist is every JSON field that may leave a laptop, per type. Adding a
// field to an upward type fails this test until it is named here AND in
// SECURITY.md § What leaves the machine (Caprock Teams) and .ai/03-contracts.md
// § Teams channel — the three are kept as one list on purpose (ADR-120).
var upAllowlist = map[string][]string{
	"EnrolRequest": {"token", "machine_id", "status", "person"},
	"Status":       {"caprock_version", "major", "minor", "os", "hidden", "excluded", "person"},
	"UsageReport":  {"major", "minor", "status", "buckets", "merges", "tags"},
	"Bucket": {
		"session_id", "agent", "model", "hour",
		"turns", "tokens_in", "tokens_out", "cache_read", "cache_write",
		"cost_usd", "unpriced_turns", "reread_usd", "reread_unpriced",
		"session_start", "session_last_event",
		"repo", "branch", "dir", "email", "commits", "loops",
	},
	"Loop":         {"tool", "calls", "cost_usd"},
	"Conflict":     {"memory", "reason"},
	"Merge":        {"repo", "number", "sha", "at", "commits", "cloud_agent"},
	"Tag":          {"repo", "name", "sha", "at"},
	"LeaveRequest": {"reason"},
	"PassRequest":  {"link"},
}

var upTypes = map[string]any{
	"EnrolRequest": EnrolRequest{},
	"Status":       Status{},
	"UsageReport":  UsageReport{},
	"Bucket":       Bucket{},
	"Loop":         Loop{},
	"Conflict":     Conflict{},
	"Merge":        Merge{},
	"Tag":          Tag{},
	"LeaveRequest": LeaveRequest{},
	"PassRequest":  PassRequest{},
}

func jsonFields(t reflect.Type) []string {
	var out []string
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		if name == "" || name == "-" {
			panic("teamapi: every upward field needs an explicit json name: " + t.Name() + "." + t.Field(i).Name)
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func TestUpwardFieldsAreExactlyTheAllowlist(t *testing.T) {
	for name, v := range upTypes {
		got := jsonFields(reflect.TypeOf(v))
		want := append([]string(nil), upAllowlist[name]...)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s fields = %v, allowlist = %v\nA field that leaves a laptop must be named in upAllowlist, SECURITY.md and .ai/03-contracts.md § Teams channel.", name, got, want)
		}
	}
}

// No upward field may be named like content. A belt to the allowlist's braces:
// it catches a rename that keeps the count.
func TestNoUpwardFieldNamesContent(t *testing.T) {
	banned := []string{"prompt", "reply", "message", "text", "input", "output", "command", "cmd", "content", "file", "path", "body", "diff", "title", "summary"}
	for name, v := range upTypes {
		for _, f := range jsonFields(reflect.TypeOf(v)) {
			for _, b := range banned {
				if strings.Contains(f, b) {
					t.Errorf("%s.%s looks like content (%q)", name, f, b)
				}
			}
		}
	}
}

// The golden payloads under testdata are the contract's examples; the server
// decodes the same files. They must decode strictly into today's types.
func TestGoldenPayloadsDecodeStrictly(t *testing.T) {
	cases := map[string]any{
		"hello.json":  &Hello{},
		"enrol.json":  &EnrolRequest{},
		"report.json": &UsageReport{},
	}
	for file, v := range cases {
		b, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(strings.NewReader(string(b)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(v); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
}

// A proposal is the one upward type that carries words (contract 1.6), so it
// has a list of its own: exactly what the user saw on the screen, and nothing
// that says where it came from.
func TestAProposalCarriesOnlyWhatTheScreenShowed(t *testing.T) {
	got := jsonFields(reflect.TypeOf(Proposal{}))
	want := []string{"base", "conflicts", "id", "kind", "repo", "supersedes", "text", "title"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Proposal fields = %v, want %v\nA new one must be on the screen before it is sent, and in SECURITY.md and .ai/03-contracts.md § Teams channel.", got, want)
	}
}
