package api

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/codex"
)

// The Codex fixtures: a parent that spawned a subagent ("Euclid", task
// "audit"), and the subagent's own rollout, which carries the parent's
// session id and its own thread id.
const (
	codexParentFixture = "../../testdata/codex/rollout-subagent-parent.jsonl"
	codexChildFixture  = "../../testdata/codex/rollout-subagent-child.jsonl"
	codexParentID      = "01a0b5ac-0000-7931-a042-000000000001"
	codexChildID       = "01a0bff5-0000-7542-b666-000000000002"
	codexWorkerID      = "01a0bff5-0000-7542-b666-000000000003"
)

// A Codex session's subagents are listed like Claude Code's: the one whose
// request completed is finished, with its task and nickname from its own
// rollout, and one still in its request works, its current call shown.
func TestSessionSubagentsListsCodexSubagents(t *testing.T) {
	e := newEnv(t)
	sessions := filepath.Join(t.TempDir(), "sessions")
	dir := filepath.Join(sessions, "2026", "08", "18")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The fixtures' records, moved to ten minutes before the test's now.
	put := func(src, name string, edit func(string) string) {
		t.Helper()
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ReplaceAll(string(b), "2026-09-20T17:50:", "2026-08-18T11:50:")
		if edit != nil {
			s = edit(s)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(codexParentFixture, "rollout-parent.jsonl", nil)
	put(codexChildFixture, "rollout-child.jsonl", nil)
	// A second subagent, still in its request: the same file without its
	// task_complete, under a thread id of its own and another task.
	put(codexChildFixture, "rollout-worker.jsonl", func(s string) string {
		lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
		s = strings.Join(lines[:len(lines)-1], "\n") + "\n"
		s = strings.Replace(s, `"id":"`+codexChildID+`"`, `"id":"`+codexWorkerID+`"`, 1)
		s = strings.ReplaceAll(s, `/root/audit`, `/root/fix_tests`)
		return strings.ReplaceAll(s, `"Euclid"`, `"Noether"`)
	})

	in := codex.NewIngester([]string{sessions}, e.rec, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Hour)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = in.Run(ctx); close(done) }()
	// One whole pass read every file (Work.Last is set when a pass ends).
	for deadline := time.Now().Add(30 * time.Second); in.Work().Last == nil; {
		if time.Now().After(deadline) {
			t.Fatal("the Codex import did not finish a pass")
		}
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	<-done

	var got SubagentsResponse
	e.get(t, "/v1/sessions/"+codexParentID+"/subagents", &got)
	if len(got.Working) != 1 {
		t.Fatalf("working = %+v, want the subagent still in its request", got.Working)
	}
	w := got.Working[0]
	if w.AgentID != codexWorkerID || w.Description != "fix_tests" || w.AgentType != "Noether" ||
		w.Tool != "exec" || w.Detail != "rg TODO" || !w.Running || w.ToolCalls != 1 {
		t.Errorf("working = %+v", w)
	}
	if got.Finished != 1 || len(got.Recent) != 1 {
		t.Fatalf("finished = %d, recent = %+v; want the one whose request completed", got.Finished, got.Recent)
	}
	r := got.Recent[0]
	stopped := time.Date(2026, 8, 18, 11, 50, 21, 0, time.UTC).UnixMilli()
	if r.AgentID != codexChildID || r.Description != "audit" || r.AgentType != "Euclid" || r.StoppedAt != stopped || r.EndedBy != "" || r.ToolCalls != 1 {
		t.Errorf("recent = %+v", r)
	}

	// Opened, it says what it was asked and what it answered.
	var d SubagentDetail
	e.get(t, "/v1/sessions/"+codexParentID+"/subagents/"+codexChildID, &d)
	if d.State != "finished" || d.Description != "audit" || d.AgentType != "Euclid" || d.Result != "Audit finished." || d.StoppedAt != stopped {
		t.Errorf("detail = %+v", d)
	}
}
