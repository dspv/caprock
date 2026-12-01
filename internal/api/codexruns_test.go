package api

import (
	"context"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/store"
)

// A Claude Code session's `codex exec` runs, batched under its subagent
// (ADR-120), and gone from the session list.
func TestSessionCodexRuns(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	db := e.st.DB()
	for _, id := range []string{"lead", "r1", "r2", "r3"} {
		agent := "codex"
		if id == "lead" {
			agent = "claude"
		}
		if err := store.UpsertSession(ctx, db, id, store.SessionPatch{Agent: agent, Cwd: "/w", Model: "gpt-5-codex",
			StartedAt: e.now.Add(-time.Hour).UnixMilli(), LastEventAt: e.now.Add(-time.Minute).UnixMilli()}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.AddStats(ctx, db, store.Stats{SessionID: "r1", TokensIn: 1000, TokensOut: 100, CostUSD: 0.2}); err != nil {
		t.Fatal(err)
	}
	link := func(id string, start, end time.Duration, outcome, prompt string) {
		r := store.CodexRun{SessionID: id, Parent: "lead", ParentAgent: "sub1", LinkedBy: store.CodexLinkedByBash, Cwd: "/w",
			PromptHash: prompt, StartedAt: e.now.Add(-start).UnixMilli(), LastAt: e.now.Add(-end).UnixMilli(), Outcome: outcome}
		if outcome != "" {
			r.EndedAt = r.LastAt
		}
		if err := store.LinkCodexRun(ctx, db, r, e.now.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	link("r1", 30*time.Minute, 25*time.Minute, codex.RunDone, "a")
	link("r2", 29*time.Minute, 26*time.Minute, codex.RunFailed, "b")
	link("r3", 20*time.Minute, time.Minute, "", "b")

	var got CodexRunsResponse
	if code := e.get(t, "/v1/sessions/lead/codex-runs", &got); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(got.Batches) != 1 {
		t.Fatalf("batches = %+v", got.Batches)
	}
	b := got.Batches[0]
	if b.ID != "r1" || b.AgentID != "sub1" || b.Count != 3 || b.Done != 1 || b.Retried != 1 || b.Running != 1 || b.Parallel != 2 || b.EndedAt != 0 {
		t.Fatalf("batch = %+v", b)
	}
	if b.Runs[0].Tokens != 1100 || b.Runs[0].CostUSD == nil || *b.Runs[0].CostUSD != 0.2 || b.Runs[1].State != "retried" || b.Runs[2].State != "running" {
		t.Fatalf("runs = %+v", b.Runs)
	}

	var none CodexRunsResponse
	if code := e.get(t, "/v1/sessions/nobody/codex-runs", &none); code != 200 || none.Batches == nil || len(none.Batches) != 0 {
		t.Fatalf("unknown session: %d %+v", code, none)
	}

	var list []SessionSummary
	e.get(t, "/v1/sessions", &list)
	for _, s := range list {
		if s.SessionID != "lead" {
			t.Errorf("listed %q: a linked run lives under its parent", s.SessionID)
		}
	}
}
