package api

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/store"
)

func TestSessionMCP(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	dir := t.TempDir()
	for id, p := range map[string]store.SessionPatch{
		"s1":    {Cwd: dir, Subscription: "work"},
		"codex": {Cwd: dir, Agent: "codex"},
		"gone":  {Cwd: filepath.Join(dir, "missing")},
	} {
		if err := store.UpsertSession(ctx, e.st.DB(), id, p); err != nil {
			t.Fatal(err)
		}
	}
	if code := e.get(t, "/v1/sessions/s1/mcp", nil); code != http.StatusNotImplemented {
		t.Fatalf("without a reader: %d", code)
	}

	var asked struct {
		sess    store.Session
		refresh bool
	}
	var fail error
	e.api.d.SessionMCP = func(_ context.Context, sess store.Session, refresh bool) (agents.MCPList, error) {
		asked.sess, asked.refresh = sess, refresh
		if fail != nil {
			return agents.MCPList{}, fail
		}
		return agents.MCPList{CheckedAt: 7, Servers: []agents.MCPServer{
			{Name: "claude.ai Google Drive", Kind: agents.MCPKindConnector, State: agents.MCPNeedsAuth, Detail: "Needs authentication"},
		}}, nil
	}
	var got struct {
		Agent     string
		Supported bool
		CheckedAt int64 `json:"checked_at"`
		Cached    bool
		Servers   []agents.MCPServer
	}
	if code := e.get(t, "/v1/sessions/s1/mcp?refresh=1", &got); code != 200 {
		t.Fatalf("mcp: %d", code)
	}
	if !got.Supported || got.Agent != "claude" || got.CheckedAt != 7 || len(got.Servers) != 1 ||
		got.Servers[0].Kind != "connector" || got.Servers[0].State != "needs-auth" {
		t.Fatalf("answer %+v", got)
	}
	if !asked.refresh || asked.sess.Cwd != dir || asked.sess.Subscription != "work" {
		t.Fatalf("asked %+v", asked)
	}

	got.Supported = true
	if code := e.get(t, "/v1/sessions/codex/mcp", &got); code != 200 || got.Supported || got.Agent != "codex" || got.Servers == nil {
		t.Fatalf("codex: %d %+v", code, got)
	}
	for path, want := range map[string]int{
		"/v1/sessions/nope/mcp": http.StatusNotFound,
		"/v1/sessions/gone/mcp": http.StatusNotFound,
	} {
		if code := e.get(t, path, nil); code != want {
			t.Errorf("%s: %d, want %d", path, code, want)
		}
	}
	fail = agents.ErrNoClaude
	if code := e.get(t, "/v1/sessions/s1/mcp", nil); code != http.StatusServiceUnavailable {
		t.Fatalf("no claude: %d", code)
	}
	fail = errors.New("claude mcp list did not finish in 20s")
	if code := e.get(t, "/v1/sessions/s1/mcp", nil); code != http.StatusBadGateway {
		t.Fatalf("failed run: %d", code)
	}
}
