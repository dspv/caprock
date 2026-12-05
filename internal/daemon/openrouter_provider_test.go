package daemon

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/subs"
)

const testOpenRouterKey = "sk-or-" + "test-value-5d6e"

// OpenRouter is kept and resolved as Kimi is (ADR-124): the key in the
// store, never in config.json or GET; the daemon supplies it. Unlike Kimi, a
// Claude model the launcher picked is kept, since OpenRouter serves Claude;
// any other is dropped.
func TestOpenRouterProvider(t *testing.T) {
	dir := t.TempDir()
	fs := &fakeSecrets{}
	d := secretsDaemon(t, dir, fs)
	a := &settingsAdapter{d: d}
	in := a.Get()
	in.OpenRouterAPIKey = testOpenRouterKey
	in.LimitAction, in.LimitFallbacks = config.LimitAuto, []string{subs.OpenRouterID}
	if err := a.Set(in); err != nil {
		t.Fatal(err)
	}
	if fs.get(openRouterSecret.Service).v != testOpenRouterKey {
		t.Fatal("Set did not reach the store")
	}
	if keys := configKeys(t, dir); !keys["openrouter_key_stored"] {
		t.Fatalf("config.json keys %v", keys)
	}
	got := a.Get()
	if !got.OpenRouterKeySet || got.OpenRouterKeyHint == "" || got.OpenRouterKeyWhere == nil {
		t.Fatalf("GET: %+v", got)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), testOpenRouterKey) {
		t.Fatal("GET carries the key")
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OpenRouterAPIKey != "" || !cfg.OpenRouterKeyStored {
		t.Fatal("config.json holds the key")
	}

	_ = fs.get(openRouterSecret.Service).Set(context.Background(), "sk-or-rotated-9999")
	key, err := d.openRouterKey(context.Background())
	if err != nil || key != "sk-or-rotated-9999" {
		t.Fatalf("spawn key from store: %v", err)
	}
	for model, want := range map[string]string{
		"claude-opus-5-5":            "claude-opus-5-5",
		"anthropic/claude-haiku-5.5": "anthropic/claude-haiku-5.5",
		"deepseek-flash[1m]":         "",
		"kimi-k3[1m]":                "",
		"":                           "",
	} {
		sr := agents.SpawnRequest{Subscription: subs.OpenRouterID, Model: model}
		if err := resolveOpenRouter(&sr, agents.AgentClaude, key, false); err != nil || sr.OpenRouterKey != key || sr.Model != want {
			t.Fatalf("resolve %q: model %q key set %v, %v", model, sr.Model, sr.OpenRouterKey != "", err)
		}
	}
	// Codex and OpenCode run on it too (ADR-125); a Claude pick is kept for
	// the agents package to spell OpenRouter's way, anything else dropped.
	for _, ag := range []string{agents.AgentCodex, agents.AgentOpenCode} {
		for model, want := range map[string]string{"claude-haiku-5-5": "claude-haiku-5-5", "gpt-6-astra": "", "": ""} {
			sr := agents.SpawnRequest{Agent: ag, Subscription: subs.OpenRouterID, Model: model}
			if err := resolveOpenRouter(&sr, ag, key, false); err != nil || sr.OpenRouterKey != key || sr.Model != want {
				t.Fatalf("%s %q: model %q key set %v, %v", ag, model, sr.Model, sr.OpenRouterKey != "", err)
			}
		}
	}
	if err := resolveOpenRouter(&agents.SpawnRequest{}, agents.AgentGemini, key, false); err == nil {
		t.Fatal("gemini resolved onto OpenRouter")
	}
	if err := resolveOpenRouter(&agents.SpawnRequest{}, agents.AgentClaude, "", true); err == nil || !strings.Contains(err.Error(), "OpenRouter") {
		t.Fatalf("resume with no key: %v", err)
	}

	in = a.Get()
	in.OpenRouterAPIKey = ""
	if err := a.Set(in); err != nil {
		t.Fatal(err)
	}
	if fs.get(openRouterSecret.Service).v != "" || a.Get().OpenRouterKeySet {
		t.Fatal("a removed key is still kept")
	}
}

// Listed under Claude Code, Codex and OpenCode while a key is set (ADR-124,
// ADR-125); OpenCode's group exists only then, its own setup beside it.
func TestOpenRouterListedUnderEachAgentWhileAKeyIsSet(t *testing.T) {
	d := subsDaemon(t)
	a := &subsAdapter{d: d}
	find := func() (map[string]*api.Subscription, map[string]int) {
		list, err := a.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		found, sizes := map[string]*api.Subscription{}, map[string]int{}
		for gi, g := range list.Agents {
			sizes[g.Agent] = len(g.Subscriptions)
			for i, s := range g.Subscriptions {
				if s.Agent != g.Agent {
					t.Fatalf("%s entry %q listed under %s", s.Agent, s.ID, g.Agent)
				}
				if s.ID == subs.OpenRouterID {
					found[g.Agent] = &list.Agents[gi].Subscriptions[i]
				}
			}
		}
		return found, sizes
	}
	if f, sizes := find(); len(f) != 0 || sizes[agents.AgentOpenCode] != 0 {
		t.Fatalf("OpenRouter offered with no key: %v %v", f, sizes)
	}
	d.opt.Config.OpenRouterAPIKey = testOpenRouterKey
	f, sizes := find()
	for _, ag := range []string{subs.AgentClaude, subs.AgentCodex, agents.AgentOpenCode} {
		o := f[ag]
		if o == nil || o.Provider != subs.OpenRouterID || o.Label != "OpenRouter" || !o.SignedIn || o.Dir != "" || len(o.Windows) != 0 || o.Plan == nil || o.Plan.Kind != "metered" {
			t.Fatalf("OpenRouter entry under %s: %+v", ag, o)
		}
	}
	if sizes[agents.AgentOpenCode] != 2 {
		t.Fatalf("OpenCode's group: %d entries", sizes[agents.AgentOpenCode])
	}
	sr := agents.SpawnRequest{Subscription: subs.OpenRouterID, Model: "claude-sonnet-5-5"}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.OpenRouterKey != testOpenRouterKey || sr.ConfigDir != "" || sr.Model != "claude-sonnet-5-5" {
		t.Fatalf("resolve: dir %q model %q key set %v, %v", sr.ConfigDir, sr.Model, sr.OpenRouterKey != "", err)
	}
	if _, _, err := d.continueTarget(subs.OpenRouterID); err != nil {
		t.Fatalf("continue-on target: %v", err)
	}
	d.opt.Config.OpenRouterAPIKey = ""
	if _, _, err := d.continueTarget(subs.OpenRouterID); err == nil || !strings.Contains(err.Error(), "OpenRouter") {
		t.Fatalf("continue-on with no key: %v", err)
	}
}
