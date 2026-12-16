package agents

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/userenv"
)

func TestParseMCPList(t *testing.T) {
	cases := map[string]struct {
		out  string
		want []MCPServer
	}{
		"documented signs and kinds": {
			out: "Checking MCP server health…\n\n" +
				"notes: node notes-server.mjs - ✔ Connected\n" +
				"sentry: https://mcp.sentry.dev/mcp (HTTP) - ! Needs authentication\n" +
				"events: https://mcp.example.com/sse (SSE) - ✓ Connected\n" +
				"claude.ai Gmail: https://gmail.mcp.claude.com/mcp - ! Needs authentication\n",
			want: []MCPServer{
				{Name: "notes", Kind: MCPKindStdio, State: MCPConnected, Detail: "Connected"},
				{Name: "sentry", Kind: MCPKindHTTP, State: MCPNeedsAuth, Detail: "Needs authentication"},
				{Name: "events", Kind: MCPKindSSE, State: MCPConnected, Detail: "Connected"},
				{Name: "claude.ai Gmail", Kind: MCPKindConnector, State: MCPNeedsAuth, Detail: "Needs authentication"},
			},
		},
		"failures with their detail": {
			out: "broken: npx -y broken-mcp - ✘ Failed to connect: spawn npx ENOENT\n" +
				"old: python3 server.py - ✗ Failed to connect\n" +
				"claude.ai Slack: https://slack.example/mcp - ✘ session token rejected\n",
			want: []MCPServer{
				{Name: "broken", Kind: MCPKindStdio, State: MCPFailed, Detail: "Failed to connect: spawn npx ENOENT"},
				{Name: "old", Kind: MCPKindStdio, State: MCPFailed, Detail: "Failed to connect"},
				{Name: "claude.ai Slack", Kind: MCPKindConnector, State: MCPNeedsAuth, Detail: "session token rejected"},
			},
		},
		"configuration decisions": {
			out: "team-docs: https://docs.example.com/mcp (HTTP) - ⏸ Pending approval (run `claude` to approve)\n" +
				"off: node off.js - ⊘ Disabled for this project (re-enable via /mcp)\n" +
				"no: node no.js - ✘ Rejected (see disabledMcpjsonServers in settings)\n" +
				"policy: node p.js - ✘ Blocked by enterprise managed policy\n",
			want: []MCPServer{
				{Name: "team-docs", Kind: MCPKindHTTP, State: MCPPending, Detail: "Pending approval (run `claude` to approve)"},
				{Name: "off", Kind: MCPKindStdio, State: MCPDisabled, Detail: "Disabled for this project (re-enable via /mcp)"},
				{Name: "no", Kind: MCPKindStdio, State: MCPDisabled, Detail: "Rejected (see disabledMcpjsonServers in settings)"},
				{Name: "policy", Kind: MCPKindStdio, State: MCPDisabled, Detail: "Blocked by enterprise managed policy"},
			},
		},
		"plugin names, dashes in the command, colour and CRLF": {
			out: "\x1b[1mChecking MCP server health...\x1b[0m\r\n\r\n" +
				"plugin:productivity:slack: npx -y slack-mcp --mode - fast - \x1b[32m✔ Connected\x1b[0m\r\n",
			want: []MCPServer{
				{Name: "plugin:productivity:slack", Kind: MCPKindStdio, State: MCPConnected, Detail: "Connected"},
			},
		},
		"lines it does not understand": {
			out: "Warning: something new\nodd: node x.js - Sleeping\n",
			want: []MCPServer{
				{Name: "Warning", Kind: MCPKindUnknown, State: MCPUnknown, Detail: "something new"},
				{Name: "odd", Kind: MCPKindUnknown, State: MCPUnknown, Detail: "node x.js - Sleeping"},
			},
		},
		"no colon at all": {
			out:  "garbage without a separator\n",
			want: []MCPServer{{Name: "garbage without a separator", Kind: MCPKindUnknown, State: MCPUnknown}},
		},
		"nothing configured": {
			out:  "No MCP servers configured. Use `claude mcp add` to add a server.\n",
			want: []MCPServer{},
		},
		"non-English names": {
			out:  "ノート: node é.js - ✔ Connected\n",
			want: []MCPServer{{Name: "ノート", Kind: MCPKindStdio, State: MCPConnected, Detail: "Connected"}},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := ParseMCPList(c.out)
			if len(got) != len(c.want) {
				t.Fatalf("got %d servers %+v, want %d %+v", len(got), got, len(c.want), c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("server %d = %+v, want %+v", i, got[i], c.want[i])
				}
			}
		})
	}
}

// countingRunner answers out after release is closed, counting runs.
type countingRunner struct {
	runs    atomic.Int32
	release chan struct{}
	out     string
	err     error
}

func (r *countingRunner) run(ctx context.Context, _, _ string, _ []string) ([]byte, error) {
	r.runs.Add(1)
	if r.release != nil {
		select {
		case <-r.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []byte(r.out), r.err
}

func TestMCPListCacheKeepsAndRefreshes(t *testing.T) {
	r := &countingRunner{out: "a: node a.js - ✔ Connected\n"}
	now := time.Unix(1000, 0)
	c := &mcpListCache{run: r.run, now: func() time.Time { return now }}
	ctx := context.Background()

	first, err := c.get(ctx, "claude", "/w", "", nil, false)
	if err != nil || first.Cached || len(first.Servers) != 1 || first.CheckedAt != now.UnixMilli() {
		t.Fatalf("first = %+v, %v", first, err)
	}
	again, _ := c.get(ctx, "claude", "/w", "", nil, false)
	if !again.Cached || r.runs.Load() != 1 {
		t.Fatalf("within the TTL: cached=%v runs=%d", again.Cached, r.runs.Load())
	}
	// Another folder or sign-in is another answer.
	if _, err := c.get(ctx, "claude", "/w", "/profiles/x", nil, false); err != nil || r.runs.Load() != 2 {
		t.Fatalf("another sign-in: runs=%d err=%v", r.runs.Load(), err)
	}
	if l, _ := c.get(ctx, "claude", "/w", "", nil, true); l.Cached || r.runs.Load() != 3 {
		t.Fatalf("refresh: cached=%v runs=%d", l.Cached, r.runs.Load())
	}
	now = now.Add(MCPListTTL + time.Second)
	if l, _ := c.get(ctx, "claude", "/w", "", nil, false); l.Cached || r.runs.Load() != 4 {
		t.Fatalf("after the TTL: cached=%v runs=%d", l.Cached, r.runs.Load())
	}
}

func TestMCPListCacheCoalescesConcurrentAsks(t *testing.T) {
	r := &countingRunner{out: "a: node a.js - ✔ Connected\n", release: make(chan struct{})}
	c := &mcpListCache{run: r.run}
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(refresh bool) {
			defer wg.Done()
			l, err := c.get(context.Background(), "claude", "/w", "", nil, refresh)
			if err == nil && len(l.Servers) != 1 {
				err = errors.New("no servers")
			}
			errs <- err
		}(i%2 == 0)
	}
	// Every asker is waiting on the one run before it is let go.
	for deadline := time.Now().Add(10 * time.Second); ; {
		c.mu.Lock()
		e := c.m["/w\x00"]
		joined := e != nil && e.done != nil && e.asked == 5
		c.mu.Unlock()
		if joined {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the askers never all joined one run")
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(r.release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := r.runs.Load(); n != 1 {
		t.Fatalf("runs = %d, want 1", n)
	}
}

func TestMCPListCacheTimesOutAndDoesNotKeepErrors(t *testing.T) {
	old := MCPListTimeout
	MCPListTimeout = 50 * time.Millisecond
	t.Cleanup(func() { MCPListTimeout = old })
	r := &countingRunner{release: make(chan struct{})} // never released
	c := &mcpListCache{run: r.run}
	_, err := c.get(context.Background(), "claude", "/w", "", nil, false)
	if err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Fatalf("err = %v, want a timeout", err)
	}
	close(r.release)
	r.out = "a: node a.js - ✔ Connected\n"
	l, err := c.get(context.Background(), "claude", "/w", "", nil, false)
	if err != nil || l.Cached || r.runs.Load() != 2 {
		t.Fatalf("after a failure it runs again: %+v %v runs=%d", l, err, r.runs.Load())
	}
}

func TestMCPListCacheFailureWithoutAList(t *testing.T) {
	r := &countingRunner{err: errors.New("exit status 1")}
	c := &mcpListCache{run: r.run}
	if _, err := c.get(context.Background(), "claude", "/w", "", nil, false); err == nil {
		t.Fatal("a failed run with nothing printed is an error")
	}
	// A failing exit that still printed servers is the list.
	r.out = "a: node a.js - ✘ Failed to connect\n"
	l, err := c.get(context.Background(), "claude", "/w", "", nil, false)
	if err != nil || len(l.Servers) != 1 || l.Servers[0].State != MCPFailed {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestMCPListCallerLeaving(t *testing.T) {
	r := &countingRunner{out: "a: node a.js - ✔ Connected\n", release: make(chan struct{})}
	c := &mcpListCache{run: r.run}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.get(ctx, "claude", "/w", "", nil, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	// The run goes on for the next asker.
	close(r.release)
	l, err := c.get(context.Background(), "claude", "/w", "", nil, false)
	if err != nil || len(l.Servers) != 1 || r.runs.Load() != 1 {
		t.Fatalf("%+v %v runs=%d", l, err, r.runs.Load())
	}
}

// TestMCPListRunsTheSessionsClaude runs the fake claude for real: in the
// session's folder, on its subscription's directory.
func TestMCPListRunsTheSessionsClaude(t *testing.T) {
	bin := buildFakeClaudeForMCP(t)
	t.Cleanup(userenv.SetCachedForTest([]string{"PATH=" + os.Getenv("PATH")}))
	cwd, profile := t.TempDir(), t.TempDir()
	write := func(dir, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "fake-mcp-list.txt"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(cwd, "here: node here.js - ✔ Connected\n")
	write(profile, "Checking MCP server health…\n\nclaude.ai Google Drive: https://drive.example/mcp - ! Needs authentication\n")
	m := NewManager(nil, t.TempDir(), bin, nil)

	own, err := m.MCPList(context.Background(), cwd, "", false)
	if err != nil || len(own.Servers) != 1 || own.Servers[0].Name != "here" {
		t.Fatalf("own sign-in: %+v %v", own, err)
	}
	// Run marked as Caprock's own probe: real Claude Code fires SessionStart
	// and SessionEnd for `claude mcp list`, and without the mark the shim
	// recorded each run as an empty session in this folder.
	assertProbes(t, cwd, 1)
	sub, err := m.MCPList(context.Background(), cwd, profile, false)
	if err != nil || len(sub.Servers) != 1 || sub.Servers[0] != (MCPServer{Name: "claude.ai Google Drive", Kind: MCPKindConnector, State: MCPNeedsAuth, Detail: "Needs authentication"}) {
		t.Fatalf("on a subscription: %+v %v", sub, err)
	}
	// The default canned list, with a failing exit beside it.
	other := t.TempDir()
	if def, err := m.MCPList(context.Background(), other, "", false); err != nil || len(def.Servers) != 4 {
		t.Fatalf("default list: %+v %v", def, err)
	}
	write(other, "")
	if err := os.WriteFile(filepath.Join(other, "fake-mcp-list.fail"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.MCPList(context.Background(), other, "", true); err == nil {
		t.Fatal("a failing claude that printed nothing is an error")
	}
}

func TestMCPListWithoutClaude(t *testing.T) {
	m := NewManager(nil, t.TempDir(), filepath.Join(t.TempDir(), "no-claude"), nil)
	if _, err := m.MCPList(context.Background(), t.TempDir(), "", false); !errors.Is(err, ErrNoClaude) {
		t.Fatalf("err = %v", err)
	}
}

var fakeClaudeMCP struct {
	sync.Once
	bin string
	err error
}

func buildFakeClaudeForMCP(t *testing.T) string {
	t.Helper()
	f := &fakeClaudeMCP
	f.Do(func() {
		dir, err := os.MkdirTemp("", "caprock-fakeclaude-mcp-")
		if err != nil {
			f.err = err
			return
		}
		f.bin = filepath.Join(dir, "claude")
		if runtime.GOOS == "windows" {
			f.bin += ".exe"
		}
		root, _ := filepath.Abs("../..")
		cmd := exec.Command("go", "build", "-o", f.bin, "./testdata/fakeclaude")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			f.err = errors.New(err.Error() + "\n" + string(out))
		}
	})
	if f.err != nil {
		t.Fatalf("build fake claude: %v", f.err)
	}
	return f.bin
}
