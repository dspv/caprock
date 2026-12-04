package agents

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/subs"
)

const testOpenRouterKey = "sk-or-" + "test-value-7a8b"

// A Claude Code session on OpenRouter has OpenRouter's set in its
// environment, the key there and nowhere else, ANTHROPIC_API_KEY set and
// empty, the gateway's model list switched on, no model of Caprock's choosing,
// and nothing of DeepSeek's or Kimi's.
func TestSpawnOnOpenRouter(t *testing.T) {
	trustTestHome(t)
	m, _, f := newMgr(t)
	t.Cleanup(m.Shutdown)
	cwd := t.TempDir()
	ag, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd, Subscription: subs.OpenRouterID, OpenRouterKey: testOpenRouterKey, Model: "claude-haiku-5-5"})
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range []string{
		"ANTHROPIC_BASE_URL=https://openrouter.ai/api",
		"ANTHROPIC_AUTH_TOKEN=" + testOpenRouterKey,
		"ANTHROPIC_API_KEY=",
		"CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY=1",
	} {
		if !slices.Contains(f.lastSpec.Env, kv) {
			t.Errorf("missing %s", strings.SplitN(kv, "=", 2)[0])
		}
	}
	apiKeys := 0
	for _, kv := range f.lastSpec.Env {
		if strings.HasPrefix(kv, "ANTHROPIC_API_KEY=") {
			apiKeys++
		}
		if strings.HasPrefix(kv, "CLAUDE_CODE_EFFORT_LEVEL=") || strings.Contains(kv, DeepSeekBaseURL) || strings.Contains(kv, KimiBaseURL) ||
			strings.Contains(kv, KimiModel) || strings.Contains(kv, DeepSeekModel) {
			t.Errorf("unexpected %s", kv)
		}
	}
	if apiKeys != 1 {
		t.Errorf("ANTHROPIC_API_KEY appears %d times", apiKeys)
	}
	if !slices.Contains(f.lastSpec.Args, "claude-haiku-5-5") {
		t.Errorf("the Claude model picked in the launcher was dropped: %q", f.lastSpec.Args)
	}
	if strings.Contains(ag.Command, testOpenRouterKey) || slices.ContainsFunc(f.lastSpec.Args, func(a string) bool { return strings.Contains(a, testOpenRouterKey) }) {
		t.Fatal("the key is on the command line")
	}
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd, Subscription: subs.OpenRouterID}); err == nil {
		t.Error("an OpenRouter session started with no key")
	}
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd, Agent: AgentCodex, Subscription: subs.OpenRouterID, OpenRouterKey: testOpenRouterKey}); err == nil {
		t.Error("a Codex session started on OpenRouter")
	}
}

func TestIsClaudeModel(t *testing.T) {
	for m, want := range map[string]bool{
		"claude-opus-5-5":              true,
		"anthropic/claude-haiku-5.5":   true,
		"Claude-Sonnet-5-5[1m]":        true,
		"deepseek-flash[1m]":           false,
		"deepseek/deepseek-v4.1-flash": false,
		"kimi-k3[1m]":                  false,
		"":                             false,
	} {
		if got := IsClaudeModel(m); got != want {
			t.Errorf("IsClaudeModel(%q) = %v", m, got)
		}
	}
}
