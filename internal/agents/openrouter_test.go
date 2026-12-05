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
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd, Agent: AgentGemini, Subscription: subs.OpenRouterID, OpenRouterKey: testOpenRouterKey}); err == nil {
		t.Error("a Gemini session started on OpenRouter")
	}
	for _, kv := range f.lastSpec.Env {
		if strings.HasPrefix(kv, OpenRouterKeyEnv+"=") {
			t.Errorf("Claude Code was given %s", OpenRouterKeyEnv)
		}
	}
}

// keyOnlyInEnv fails when the key is anywhere but the child's
// OPENROUTER_API_KEY: an argument, the command, or another variable.
func keyOnlyInEnv(t *testing.T, ag *Agent, f *fakePTY) {
	t.Helper()
	if strings.Contains(ag.Command, testOpenRouterKey) || slices.ContainsFunc(f.lastSpec.Args, func(a string) bool { return strings.Contains(a, testOpenRouterKey) }) {
		t.Fatal("the key is on the command line")
	}
	n := 0
	for _, kv := range f.lastSpec.Env {
		if !strings.Contains(kv, testOpenRouterKey) {
			continue
		}
		if kv != OpenRouterKeyEnv+"="+testOpenRouterKey {
			t.Errorf("the key is in %s", strings.SplitN(kv, "=", 2)[0])
		}
		n++
	}
	if n != 1 {
		t.Errorf("the key is in the environment %d times", n)
	}
	for _, kv := range f.lastSpec.Env {
		if strings.HasPrefix(kv, "ANTHROPIC_BASE_URL=") && strings.Contains(kv, "openrouter") {
			t.Error("a non-Claude agent was given Claude Code's OpenRouter set")
		}
	}
}

// Codex on OpenRouter (ADR-125): a model provider defined for this run with
// -c, the key in OPENROUTER_API_KEY only, and Claude as the model — the
// launcher's Claude pick in OpenRouter's spelling, else the default; a Codex
// model is not sent to OpenRouter.
func TestSpawnCodexOnOpenRouter(t *testing.T) {
	m, f := codexMgr(t)
	cwd := t.TempDir()
	for model, want := range map[string]string{
		"":                 OpenRouterDefaultModel,
		"gpt-6-astra":      OpenRouterDefaultModel,
		"claude-haiku-5-5": "anthropic/claude-haiku-5.5",
	} {
		ag, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd, Agent: AgentCodex, Model: model, Subscription: subs.OpenRouterID, OpenRouterKey: testOpenRouterKey})
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(f.lastSpec.Args, " ")
		for _, w := range []string{
			`-c model_provider="openrouter"`,
			`-c model_providers.openrouter={name="OpenRouter",base_url="https://openrouter.ai/api/v1",env_key="OPENROUTER_API_KEY",wire_api="responses"}`,
			"-m " + want,
		} {
			if !strings.Contains(joined, w) {
				t.Errorf("model %q: missing %q in %v", model, w, f.lastSpec.Args)
			}
		}
		if strings.Contains(joined, "gpt-6-astra") {
			t.Errorf("a Codex model went to OpenRouter: %v", f.lastSpec.Args)
		}
		keyOnlyInEnv(t, ag, f)
	}
	// Continued: the provider again, and no model forced over the one it ran on.
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd, Agent: AgentCodex, Resume: "019a0000-0000-7000-8000-000000000001", Subscription: subs.OpenRouterID, OpenRouterKey: testOpenRouterKey}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.lastSpec.Args, " ")
	if !strings.Contains(joined, `model_provider="openrouter"`) || strings.Contains(joined, "-m ") {
		t.Errorf("resume on OpenRouter: %v", f.lastSpec.Args)
	}
	// Off OpenRouter, none of it.
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd, Agent: AgentCodex, OpenRouterKey: testOpenRouterKey}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(f.lastSpec.Args, " "), "openrouter") || slices.ContainsFunc(f.lastSpec.Env, func(kv string) bool { return strings.Contains(kv, testOpenRouterKey) }) {
		t.Errorf("a Codex session off OpenRouter carries it: %v", f.lastSpec.Args)
	}
}

// OpenCode on OpenRouter (ADR-125), 1 and 2: the model under OpenCode's
// openrouter provider, and the key referenced from the config for this
// process, never written into it.
func TestSpawnOpenCodeOnOpenRouter(t *testing.T) {
	for _, ver := range []string{"1.15.10", "2.0.26"} {
		m, f := codexMgr(t)
		m.vers = map[string]string{AgentOpenCode: ver}
		ag, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir(), Agent: AgentOpenCode, Model: "claude-sonnet-5-5", Subscription: subs.OpenRouterID, OpenRouterKey: testOpenRouterKey})
		if err != nil {
			t.Fatal(err)
		}
		keyOnlyInEnv(t, ag, f)
		cfg := ""
		for _, kv := range f.lastSpec.Env {
			if v, ok := strings.CutPrefix(kv, "OPENCODE_CONFIG_CONTENT="); ok {
				cfg = v
			}
		}
		if !strings.Contains(cfg, `"provider":{"openrouter":{"options":{"apiKey":"{env:OPENROUTER_API_KEY}"}}}`) {
			t.Errorf("%s: config %s", ver, cfg)
		}
		want := "openrouter/anthropic/claude-sonnet-5.5"
		if ver == "1.15.10" && !strings.Contains(strings.Join(f.lastSpec.Args, " "), "-m "+want) {
			t.Errorf("%s: args %v", ver, f.lastSpec.Args)
		}
		if ver == "2.0.26" && !strings.Contains(cfg, `"model":"`+want+`"`) {
			t.Errorf("%s: config %s", ver, cfg)
		}
	}
}

func TestOpenRouterModel(t *testing.T) {
	for in, want := range map[string]string{
		"claude-haiku-5-5":             "anthropic/claude-haiku-5.5",
		"anthropic/claude-haiku-5.5":   "anthropic/claude-haiku-5.5",
		"claude-opus-5-5[1m]":          "anthropic/claude-opus-5.5",
		"claude-sonnet-4-5-20250929":   "anthropic/claude-sonnet-4.5",
		"claude-fable-5":               "anthropic/claude-fable-5",
		"Claude-Opus-4-8":              "anthropic/claude-opus-4.8",
		"gpt-6-astra":                  "",
		"deepseek/deepseek-v4.1-flash": "",
		"":                             "",
	} {
		if got := OpenRouterModel(in); got != want {
			t.Errorf("OpenRouterModel(%q) = %q, want %q", in, got, want)
		}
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
