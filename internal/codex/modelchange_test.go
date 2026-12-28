package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// /model mid-session (Codex 0.178.0): each turn keeps the model it ran on,
// and the session names what it is set to now.
func TestAModelChangedMidSessionPricesEachTurnAtItsOwn(t *testing.T) {
	lines := []string{
		`{"timestamp":"2026-12-28T10:00:00Z","type":"session_meta","payload":{"id":"s-1","cwd":"/p","timestamp":"2026-12-28T10:00:00Z"}}`,
		`{"timestamp":"2026-12-28T10:00:01Z","type":"turn_context","payload":{"cwd":"/p","model":"gpt-6-astra"}}`,
		`{"timestamp":"2026-12-28T10:00:02Z","type":"event_msg","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6.1-sol","reasoning_effort":"high"}}}`,
		// Reported after the pick, spent before it.
		`{"timestamp":"2026-12-28T10:00:03Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"output_tokens":10,"total_tokens":110}}}}`,
	}
	parse := func(l []string) *Session {
		t.Helper()
		s, err := Parse(strings.NewReader(strings.Join(l, "\n")+"\n"), "/x/rollout-s-1.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := parse(lines)
	if s.Model != "gpt-6.1-sol" || s.Effort != "high" || len(s.Turns) != 1 || s.Turns[0].Model != "gpt-6-astra" {
		t.Fatalf("after the pick: %q %q %+v", s.Model, s.Effort, s.Turns)
	}
	s = parse(append(lines,
		`{"timestamp":"2026-12-28T10:01:00Z","type":"turn_context","payload":{"cwd":"/p","model":"gpt-6.1-sol","effort":"high"}}`,
		`{"timestamp":"2026-12-28T10:01:01Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":300,"output_tokens":30,"total_tokens":330}}}}`,
	))
	if s.Effort != "high" || len(s.Turns) != 2 || turnModel(s, s.Turns[0]) != "gpt-6-astra" || turnModel(s, s.Turns[1]) != "gpt-6.1-sol" {
		t.Fatalf("the next turn: %q %+v", s.Effort, s.Turns)
	}
	// An effort of another shape, or no level of Codex's, costs nothing else.
	for _, effort := range []string{`{"level":"high"}`, `"warp"`, `null`} {
		s = parse([]string{lines[0], `{"timestamp":"2026-12-28T10:00:01Z","type":"turn_context","payload":{"cwd":"/p","model":"gpt-6-astra","effort":` + effort + `}}`})
		if s.Model != "gpt-6-astra" || s.Effort != "" {
			t.Fatalf("%s: %q %q", effort, s.Model, s.Effort)
		}
	}
}

// A turn at the model's default names no level: Codex's list of models does,
// for a session still used. An old one's default may have been another.
func TestTheDefaultLevelIsTheOneCodexLists(t *testing.T) {
	home := t.TempDir()
	t.Setenv(EnvHome, home)
	cache := `{"models":[{"slug":"gpt-6-astra","visibility":"list","default_reasoning_level":"low"}]}`
	if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, model, effort string
		ago                 time.Duration
		want                string
	}{
		{"named", "gpt-6-astra", "high", time.Minute, "high"},
		{"the default", "gpt-6-astra", "", time.Minute, "low"},
		{"an old session", "gpt-6-astra", "", 48 * time.Hour, ""},
		{"a model not listed", "gpt-7", "", time.Minute, ""},
	} {
		s := &Session{Model: tc.model, Effort: tc.effort, Turns: []Turn{{At: now.Add(-tc.ago)}}}
		if got := runningEffort(s, now); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
