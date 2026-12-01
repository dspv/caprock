package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
)

// The Bash command a session had running when a Codex exec run started
// (ADR-120): a foreground call with no PostToolUse yet, or a background one
// no notification has ended; a subagent's own call names the subagent.
func TestRunningBashAt(t *testing.T) {
	ctx := context.Background()
	f := &weekFixture{t: t, s: openTest(t), loc: time.UTC}
	f.session("p", "claude", "/w")
	t0 := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	bash := func(agent string, kind event.Kind, at time.Time, payload string) {
		f.put(event.Event{SessionID: "p", AgentID: agent, Source: event.SourceHook, Kind: kind, Tool: "Bash", Ts: at, Payload: json.RawMessage(payload)})
	}
	at := func(ts time.Time) (RunningBash, bool) {
		t.Helper()
		rb, ok, err := RunningBashAt(ctx, f.s.DB(), "p", ts.UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
		return rb, ok
	}
	if _, ok := at(t0); ok {
		t.Fatal("a session with no Bash call has none running")
	}

	// The main thread's foreground command, 10:30 to 10:36.
	bash("", event.KindToolPre, t0, `{"tool_use_id":"fg","tool_input":{"command":"codex exec hi"}}`)
	bash("", event.KindToolPost, t0.Add(6*time.Minute), `{"tool_use_id":"fg","tool_response":{"stdout":"ok"}}`)
	if rb, ok := at(t0.Add(time.Second)); !ok || rb.AgentID != "" || rb.Background {
		t.Fatalf("during the foreground command: %+v %v", rb, ok)
	}
	if _, ok := at(t0.Add(7 * time.Minute)); ok {
		t.Fatal("after it returned: none")
	}

	// A subagent launches the workers in the background at 10:37:41.
	launch := t0.Add(7*time.Minute + 41*time.Second)
	bash("sub1", event.KindToolPre, launch, `{"tool_use_id":"bg","tool_input":{"command":"worker.sh 0","run_in_background":true}}`)
	bash("sub1", event.KindToolPost, launch.Add(50*time.Millisecond), `{"tool_use_id":"bg","tool_response":{"backgroundTaskId":"b7"}}`)
	if rb, ok := at(launch.Add(time.Hour)); !ok || rb.AgentID != "sub1" || !rb.Background || rb.At != launch.UnixMilli() {
		t.Fatalf("while the background command runs: %+v %v", rb, ok)
	}
	// A hook written a moment after the run started still counts.
	if rb, ok := at(launch.Add(-time.Second)); !ok || rb.AgentID != "sub1" {
		t.Fatalf("a second before its hook: %+v %v", rb, ok)
	}
	// Its notification ends it.
	f.put(event.Event{SessionID: "p", AgentID: "sub1", Source: event.SourceTranscript, Kind: event.KindTurnUser, Ts: launch.Add(2 * time.Hour),
		Payload: json.RawMessage(`{"prompt":"<task-notification>\n<task-id>b7</task-id>\n<status>completed</status>\n</task-notification>"}`)})
	if _, ok := at(launch.Add(3 * time.Hour)); ok {
		t.Fatal("after its notification: none")
	}
	if _, ok := at(launch.Add(13 * time.Hour)); ok {
		t.Fatal("past the window: none")
	}
}

// A linked run keeps its parent; what its file says later updates it; it
// leaves the session list, and removing either side removes the link.
func TestCodexRunsStore(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	db := s.DB()
	for _, id := range []string{"p", "run1", "run2"} {
		agent := "codex"
		if id == "p" {
			agent = "claude"
		}
		if err := UpsertSession(ctx, db, id, SessionPatch{Agent: agent, Cwd: "/w", StartedAt: 1000, LastEventAt: 1000, PID: map[string]int{"p": 4242}[id]}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AddStats(ctx, db, Stats{SessionID: "run1", TokensIn: 100, TokensOut: 20, CacheRead: 1000, CostUSD: 0.5}); err != nil {
		t.Fatal(err)
	}
	if id, err := ClaudeSessionAtPID(ctx, db, 4242, 2000); err != nil || id != "p" {
		t.Fatalf("session at pid: %q %v", id, err)
	}
	if id, _ := ClaudeSessionAtPID(ctx, db, 4242, 500); id != "" {
		t.Fatalf("a session not yet started is no parent: %q", id)
	}
	if found, err := UpdateCodexRun(ctx, db, "run1", 1, 0, "", ""); err != nil || found {
		t.Fatalf("update of an unlinked run: %v %v", found, err)
	}
	if err := LinkCodexRun(ctx, db, CodexRun{SessionID: "run1", Parent: "p", ParentAgent: "sub1", LinkedBy: CodexLinkedByProcess, Cwd: "/w", StartedAt: 1000, LastAt: 1500, PID: 77, PIDStart: 999}, 1600); err != nil {
		t.Fatal(err)
	}
	if err := LinkCodexRun(ctx, db, CodexRun{SessionID: "run1", Parent: "other", LinkedBy: CodexLinkedByBash, StartedAt: 1000}, 1700); err != nil {
		t.Fatal(err)
	}
	if found, err := UpdateCodexRun(ctx, db, "run1", 1800, 1800, "done", "abc"); err != nil || !found {
		t.Fatalf("update: %v %v", found, err)
	}
	// An older read never moves last_at back; an empty prompt keeps the hash.
	if _, err := UpdateCodexRun(ctx, db, "run1", 1200, 1800, "done", ""); err != nil {
		t.Fatal(err)
	}
	runs, err := CodexRunsOf(ctx, db, "p", 0)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs: %+v %v", runs, err)
	}
	r := runs[0]
	if r.Parent != "p" || r.ParentAgent != "sub1" || r.LinkedBy != CodexLinkedByProcess || r.LastAt != 1800 || r.EndedAt != 1800 ||
		r.Outcome != "done" || r.PromptHash != "abc" || r.Tokens != 1120 || r.CostUSD != 0.5 || r.PID != 77 {
		t.Fatalf("run = %+v", r)
	}
	if p, _ := CodexRunParent(ctx, db, "run1"); p != "p" {
		t.Fatalf("parent = %q", p)
	}

	list, err := ListSessions(ctx, db, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, s := range list {
		ids[s.SessionID] = true
	}
	if ids["run1"] || !ids["run2"] || !ids["p"] {
		t.Fatalf("list = %v: a linked run lives under its parent", ids)
	}
	if n, _ := CountSessions(ctx, db, false); n != 2 {
		t.Fatalf("count = %d", n)
	}

	err = s.WithTx(ctx, func(q Querier) error {
		_, err := RemoveSession(ctx, q, RemovalCandidate{SessionID: "p", Cwd: "/w"}, time.UTC, 5000)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := CodexRunParent(ctx, db, "run1"); p != "" {
		t.Fatalf("after removing the parent the run is its own again: %q", p)
	}
}
