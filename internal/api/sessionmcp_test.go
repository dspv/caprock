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

// TestCodexHelper is the Connectors section's *Codex as a helper* switch
// (#1351): its state rides on the MCP read, and PUT turns it on or off.
func TestCodexHelper(t *testing.T) {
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
	listed := []agents.MCPServer{{Name: "notes", Kind: agents.MCPKindStdio, State: agents.MCPConnected}}
	e.api.d.SessionMCP = func(context.Context, store.Session, bool) (agents.MCPList, error) {
		return agents.MCPList{Servers: listed}, nil
	}
	type answer struct {
		CodexHelper *agents.CodexHelper `json:"codex_helper"`
	}
	var got answer
	if code := e.get(t, "/v1/sessions/s1/mcp", &got); code != 200 || got.CodexHelper != nil {
		t.Fatalf("without the reader the switch is left out: %d %+v", code, got.CodexHelper)
	}
	if code := e.send(t, "PUT", "/v1/sessions/s1/codex-helper", `{"on":true}`, nil); code != http.StatusNotImplemented {
		t.Fatalf("PUT without a setter: %d", code)
	}

	ready := agents.CodexHelper{Codex: agents.CodexReady}
	e.api.d.CodexHelper = func(context.Context) agents.CodexHelper { return ready }
	var set []bool
	var setErr error
	e.api.d.SetCodexHelper = func(_ context.Context, sess store.Session, on bool) error {
		if sess.Cwd != dir || sess.Subscription != "work" {
			t.Errorf("set for %+v", sess)
		}
		set = append(set, on)
		return setErr
	}
	got = answer{}
	if code := e.get(t, "/v1/sessions/s1/mcp", &got); code != 200 || got.CodexHelper == nil || got.CodexHelper.On || got.CodexHelper.Codex != "ready" {
		t.Fatalf("off: %d %+v", code, got.CodexHelper)
	}
	// The user's own codex server is a row, and not the switch.
	listed = append(listed, agents.ParseMCPList("codex: npx some-codex-bridge - ✔ Connected\n")...)
	var full struct {
		Servers     []agents.MCPServer
		CodexHelper *agents.CodexHelper `json:"codex_helper"`
	}
	if code := e.get(t, "/v1/sessions/s1/mcp", &full); code != 200 || full.CodexHelper.On || len(full.Servers) != 2 {
		t.Fatalf("own codex: %d %+v %+v", code, full.CodexHelper, full.Servers)
	}
	// Caprock's helper is the switch, and not a row.
	listed = append(listed[:1], agents.ParseMCPList("codex: /Applications/My Tools/caprock mcp codex - ✔ Connected\n")...)
	full.Servers = nil
	if code := e.get(t, "/v1/sessions/s1/mcp", &full); code != 200 || !full.CodexHelper.On || len(full.Servers) != 1 || full.Servers[0].Name != "notes" {
		t.Fatalf("on: %d %+v %+v", code, full.CodexHelper, full.Servers)
	}
	if len(listed) != 2 {
		t.Fatal("the kept list was changed")
	}

	var put struct{ On bool }
	if code := e.send(t, "PUT", "/v1/sessions/s1/codex-helper", `{"on":true}`, &put); code != 200 || !put.On {
		t.Fatalf("PUT on: %d %+v", code, put)
	}
	if code := e.send(t, "PUT", "/v1/sessions/s1/codex-helper", `{"on":false}`, &put); code != 200 || put.On {
		t.Fatalf("PUT off: %d %+v", code, put)
	}
	if len(set) != 2 || !set[0] || set[1] {
		t.Fatalf("set %v", set)
	}

	// Codex not ready here: on is refused with the state, off still works.
	ready = agents.CodexHelper{Codex: agents.CodexSignedOut, SignIn: "codex login"}
	if code := e.send(t, "PUT", "/v1/sessions/s1/codex-helper", `{"on":true}`, nil); code != http.StatusConflict {
		t.Fatalf("signed out: %d", code)
	}
	if code := e.send(t, "PUT", "/v1/sessions/s1/codex-helper", `{"on":false}`, nil); code != 200 {
		t.Fatalf("off while signed out: %d", code)
	}
	if len(set) != 3 {
		t.Fatalf("set %v", set)
	}
	setErr = errors.New("claude mcp add: boom")
	if code := e.send(t, "PUT", "/v1/sessions/s1/codex-helper", `{"on":false}`, nil); code != http.StatusBadGateway {
		t.Fatalf("failed run: %d", code)
	}
	for _, c := range []struct {
		path, body string
		want       int
	}{
		{"/v1/sessions/s1/codex-helper", `{}`, http.StatusBadRequest},
		{"/v1/sessions/s1/codex-helper", `nope`, http.StatusBadRequest},
		{"/v1/sessions/nope/codex-helper", `{"on":false}`, http.StatusNotFound},
		{"/v1/sessions/gone/codex-helper", `{"on":false}`, http.StatusNotFound},
		{"/v1/sessions/codex/codex-helper", `{"on":false}`, http.StatusConflict},
	} {
		if code := e.send(t, "PUT", c.path, c.body, nil); code != c.want {
			t.Errorf("%s %s: %d, want %d", c.path, c.body, code, c.want)
		}
	}
}
