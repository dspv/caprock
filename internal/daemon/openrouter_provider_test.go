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
	if err := resolveOpenRouter(&agents.SpawnRequest{}, agents.AgentCodex, key, false); err == nil {
		t.Fatal("codex resolved onto OpenRouter")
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

func TestOpenRouterListedUnderClaudeWhileAKeyIsSet(t *testing.T) {
	d := subsDaemon(t)
	a := &subsAdapter{d: d}
	find := func() *api.Subscription {
		list, err := a.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range list.Agents {
			for i, s := range g.Subscriptions {
				if s.ID == subs.OpenRouterID {
					if g.Agent != subs.AgentClaude {
						t.Fatalf("OpenRouter listed under %s", g.Agent)
					}
					return &g.Subscriptions[i]
				}
			}
		}
		return nil
	}
	if find() != nil {
		t.Fatal("OpenRouter offered with no key")
	}
	d.opt.Config.OpenRouterAPIKey = testOpenRouterKey
	o := find()
	if o == nil || o.Provider != subs.OpenRouterID || o.Label != "OpenRouter" || !o.SignedIn || o.Dir != "" || len(o.Windows) != 0 || o.Plan == nil || o.Plan.Kind != "metered" {
		t.Fatalf("OpenRouter entry: %+v", o)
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
