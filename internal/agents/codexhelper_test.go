package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/userenv"
)

// TestSetCodexHelper runs the fake claude for real: the helper is added at
// local scope in the session's folder, read back from `claude mcp list` as
// on, and removed again; the list kept for that folder is forgotten each time.
func TestSetCodexHelper(t *testing.T) {
	bin := buildFakeClaudeForMCP(t)
	t.Cleanup(userenv.SetCachedForTest([]string{"PATH=" + os.Getenv("PATH")}))
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "fake-mcp-list.txt"), []byte("notes: node notes.js - ✔ Connected\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(nil, t.TempDir(), bin, nil)
	ctx := context.Background()
	exe := filepath.Join(t.TempDir(), "caprock")

	before, err := m.MCPList(ctx, cwd, "", false)
	if err != nil || before.HasServer(CodexHelperServer) {
		t.Fatalf("before: %+v %v", before, err)
	}
	if err := m.SetCodexHelper(ctx, cwd, "", exe, true); err != nil {
		t.Fatalf("on: %v", err)
	}
	// Not served from the kept answer: the add was seen.
	after, err := m.MCPList(ctx, cwd, "", false)
	if err != nil || after.Cached || !after.HasServer(CodexHelperServer) || len(after.Servers) != 2 {
		t.Fatalf("after on: %+v %v", after, err)
	}
	// It is recognised as Caprock's helper, and left out of the rows.
	if rows, ours := after.WithoutCodexHelper(); !ours || len(rows.Servers) != 1 || len(after.Servers) != 2 {
		t.Fatalf("helper not told apart: %+v %v", rows, ours)
	}
	// On again is not an error: a stale local entry is replaced.
	if err := m.SetCodexHelper(ctx, cwd, "", exe, true); err != nil {
		t.Fatalf("on twice: %v", err)
	}
	if err := m.SetCodexHelper(ctx, cwd, "", exe, false); err != nil {
		t.Fatalf("off: %v", err)
	}
	off, err := m.MCPList(ctx, cwd, "", false)
	if err != nil || off.HasServer(CodexHelperServer) {
		t.Fatalf("after off: %+v %v", off, err)
	}
	// Off with nothing there: Claude Code's own words.
	if err := m.SetCodexHelper(ctx, cwd, "", exe, false); err == nil || !strings.Contains(err.Error(), "No local-scoped MCP server") {
		t.Fatalf("off twice: %v", err)
	}

	b, err := os.ReadFile(filepath.Join(cwd, "fake-mcp-calls.txt"))
	if err != nil {
		t.Fatal(err)
	}
	add := "add -s local codex -- " + exe + " mcp codex"
	want := []string{"remove -s local codex", add, "remove -s local codex", add, "remove -s local codex", "remove -s local codex"}
	if got := strings.Split(strings.TrimSpace(string(b)), "\n"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Every run, the lists and the changes alike, was marked as Caprock's
	// own probe, so the hooks real Claude Code fires for it are dropped.
	assertProbes(t, cwd, 9) // three lists, six changes
}

// assertProbes checks that the fake claude ran want times in dir, each time
// with CAPROCK_PROBE=1 (fake-mcp-probe.txt, testdata/fakeclaude/mcp.go).
func assertProbes(t *testing.T, dir string, want int) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "fake-mcp-probe.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != want {
		t.Fatalf("%d runs, want %d:\n%s", len(lines), want, b)
	}
	for _, l := range lines {
		if !strings.HasSuffix(l, " probe=1") {
			t.Errorf("run %q was not marked as Caprock's probe", l)
		}
	}
}

// TestSetCodexHelperOnASubscription changes the subscription's own config.
func TestSetCodexHelperOnASubscription(t *testing.T) {
	bin := buildFakeClaudeForMCP(t)
	t.Cleanup(userenv.SetCachedForTest([]string{"PATH=" + os.Getenv("PATH")}))
	cwd, profile := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(profile, "fake-mcp-list.txt"), []byte("Checking MCP server health…\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(nil, t.TempDir(), bin, nil)
	if err := m.SetCodexHelper(context.Background(), cwd, profile, "/opt/caprock", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(profile, "fake-mcp-calls.txt")); err != nil {
		t.Fatalf("the subscription's claude was not the one asked: %v", err)
	}
	l, err := m.MCPList(context.Background(), cwd, profile, false)
	if err != nil || !l.HasServer(CodexHelperServer) {
		t.Fatalf("list: %+v %v", l, err)
	}
}

func TestWithoutCodexHelperKeepsTheUsersOwnCodex(t *testing.T) {
	l := MCPList{Servers: ParseMCPList("codex: npx codex-bridge - ✔ Connected\n" +
		"codex2: /opt/caprock mcp codex - ✔ Connected\n" +
		`codex: C:\Program Files\Caprock\caprock.exe mcp codex - ✔ Connected` + "\n")}
	rows, ours := l.WithoutCodexHelper()
	if !ours || len(rows.Servers) != 2 || rows.Servers[0].Name != "codex" || rows.Servers[1].Name != "codex2" {
		t.Fatalf("rows %+v ours %v", rows.Servers, ours)
	}
	if _, ours := (MCPList{Servers: ParseMCPList("codex: npx codex-bridge - ✔ Connected\n")}).WithoutCodexHelper(); ours {
		t.Fatal("the user's own codex read as the helper")
	}
}

func TestSetCodexHelperWithoutClaude(t *testing.T) {
	m := NewManager(nil, t.TempDir(), filepath.Join(t.TempDir(), "no-claude"), nil)
	if err := m.SetCodexHelper(context.Background(), t.TempDir(), "", "/opt/caprock", true); !errors.Is(err, ErrNoClaude) {
		t.Fatalf("err = %v", err)
	}
}
