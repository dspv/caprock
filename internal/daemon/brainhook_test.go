package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/store"
)

// geminiReply posts a fake Gemini CLI hook payload through the route the
// shim calls and reads the answer in the shape Gemini reads.
func geminiReply(t *testing.T, d *Daemon, payload map[string]any) (int, string, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("POST /v1/hook/brain/{agent}", &brainHook{d: d, token: "tok"})
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/v1/hook/brain/gemini", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer tok")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		return w.Code, "", ""
	}
	var out struct {
		H struct {
			Event string `json:"hookEventName"`
			Ctx   string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("not Gemini's shape: %v (%s)", err, w.Body.Bytes())
	}
	return w.Code, out.H.Event, out.H.Ctx
}

// A Gemini session opening gets the preamble from its SessionStart hook,
// and a prompt naming what 2nd Brain knows gets the memories from
// BeforeAgent — the same matcher, caps and record as Claude Code's
// (ADR-115).
func TestGeminiHooksGetThePreambleAndTheRecall(t *testing.T) {
	d := recallDaemon(t)
	code, ev, text := geminiReply(t, d, map[string]any{"hook_event_name": "SessionStart", "session_id": "g-1", "cwd": "/home/u/caprock", "source": "startup"})
	if code != http.StatusOK || ev != "SessionStart" || text != store.BrainPreamble {
		t.Fatalf("SessionStart: %d %q %q", code, ev, text)
	}
	if code, _, _ := geminiReply(t, d, map[string]any{"hook_event_name": "SessionStart", "session_id": "g-1", "cwd": "/home/u/caprock", "source": "resume"}); code != http.StatusNoContent {
		t.Errorf("a resume was given the preamble again: %d", code)
	}
	code, ev, text = geminiReply(t, d, map[string]any{"hook_event_name": "BeforeAgent", "session_id": "g-1", "cwd": "/home/u/caprock", "prompt": "what do we know about VoxDei?"})
	if code != http.StatusOK || ev != "BeforeAgent" || !strings.HasPrefix(text, store.BrainRecallHeader) || !strings.Contains(text, "VoxDei") {
		t.Fatalf("BeforeAgent: %d %q %q", code, ev, text)
	}
	ins, err := store.BrainInjectionsOf(context.Background(), d.store.DB(), "g-1")
	if err != nil || len(ins) != 1 {
		t.Fatalf("recorded %+v %v", ins, err)
	}
	// Once per session, as for Claude Code.
	if code, _, _ := geminiReply(t, d, map[string]any{"hook_event_name": "BeforeAgent", "session_id": "g-1", "cwd": "/home/u/caprock", "prompt": "and VoxDei again?"}); code != http.StatusNoContent {
		t.Errorf("the same memories twice: %d", code)
	}
	// Another agent's name on the route, or no session: nothing.
	mux := http.NewServeMux()
	mux.Handle("POST /v1/hook/brain/{agent}", &brainHook{d: d, token: "tok"})
	req := httptest.NewRequest(http.MethodPost, "/v1/hook/brain/gemini", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", w.Code)
	}
	if reply := d.brainHookReply(context.Background(), "hermes", brainHookPayload{Event: "SessionStart", SessionID: "x", Cwd: "/home/u/caprock"}); reply != nil {
		t.Errorf("an agent without hooks answered: %s", reply)
	}
}

// Memory between sessions off: no agent's hook says anything, and a launch
// is given nothing.
func TestBrainForOtherAgentsFollowsTheMemorySwitch(t *testing.T) {
	d := recallDaemon(t)
	off := false
	d.opt.Config.Memory = &off
	if code, _, _ := geminiReply(t, d, map[string]any{"hook_event_name": "SessionStart", "session_id": "g-2", "cwd": "/home/u/caprock", "source": "startup"}); code != http.StatusNoContent {
		t.Errorf("preamble with Memory off: %d", code)
	}
	if code, _, _ := geminiReply(t, d, map[string]any{"hook_event_name": "BeforeAgent", "session_id": "g-2", "cwd": "/home/u/caprock", "prompt": "VoxDei?"}); code != http.StatusNoContent {
		t.Errorf("recall with Memory off: %d", code)
	}
	if bl := d.brainLaunch(agents.AgentCodex, ""); bl.Preamble != "" || bl.MCP != "" {
		t.Errorf("launch with Memory off: %+v", bl)
	}
	if got := d.startPreamble(context.Background(), "c-1", "/home/u/caprock"); got != "" {
		t.Errorf("Cursor's sessionStart with Memory off: %q", got)
	}
}

// The settings file a Gemini session is pointed at is the machine's own
// system settings with Caprock's two hooks and its server added: the
// administrator's keys and hooks stay, an existing caprock server is not
// replaced, and a file that is not an object is never stood in for.
func TestGeminiSystemSettingsKeepTheMachinesOwn(t *testing.T) {
	sys := filepath.Join(t.TempDir(), "system.json")
	if err := os.WriteFile(sys, []byte(`{"security":{"auth":{"selectedType":"oauth-personal"}},"hooks":{"BeforeAgent":[{"hooks":[{"type":"command","command":"audit"}]}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEMINI_CLI_SYSTEM_SETTINGS_PATH", sys)
	d := &Daemon{log: quietLog()}
	d.opt.DataDir = t.TempDir()
	p, err := d.geminiSystemSettings("/opt/caprock")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	var got struct {
		Security map[string]any                           `json:"security"`
		Hooks    map[string][]map[string][]map[string]any `json:"hooks"`
		MCP      map[string]map[string]any                `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Security == nil || len(got.Hooks["BeforeAgent"]) != 2 || len(got.Hooks["SessionStart"]) != 1 {
		t.Fatalf("settings %s", b)
	}
	h := got.Hooks["BeforeAgent"][1]["hooks"][0]
	if cmd, _ := h["command"].(string); !strings.HasSuffix(cmd, " gemini") || h["type"] != "command" || h["timeout"] != float64(geminiHookTimeoutMs) {
		t.Errorf("hook %v", h)
	}
	if got.MCP["caprock"]["command"] != "/opt/caprock" {
		t.Errorf("mcp %v", got.MCP)
	}
	// The same content is the same file.
	if p2, _ := d.geminiSystemSettings("/opt/caprock"); p2 != p {
		t.Errorf("a second launch wrote %s, want %s", p2, p)
	}
	// An unreadable system file is not replaced.
	if err := os.WriteFile(sys, []byte(`not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err := d.geminiSystemSettings(""); err == nil || p != "" {
		t.Errorf("stood in for a broken system file: %q %v", p, err)
	}
	// No system file: Caprock's alone.
	t.Setenv("GEMINI_CLI_SYSTEM_SETTINGS_PATH", filepath.Join(t.TempDir(), "none.json"))
	p, err = d.geminiSystemSettings("")
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), "mcpServers") || !strings.Contains(string(b), "BeforeAgent") {
		t.Errorf("fresh settings %s", b)
	}
}

func TestAddGeminiBrainRefusesAnotherShape(t *testing.T) {
	root := hooks.NewObject()
	root.Set("hooks", []any{})
	if err := addGeminiBrain(root, "x gemini", ""); err == nil {
		t.Error("hooks as a list was accepted")
	}
}
