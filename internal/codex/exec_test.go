package codex

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	execDoneFixture   = "../../testdata/codex/rollout-exec-done.jsonl"
	execFailedFixture = "../../testdata/codex/rollout-exec-failed.jsonl"
)

// A `codex exec` run's file says how it ended (ADR-121): done with a final
// answer; failed after an error with no answer.
func TestExecRunEnd(t *testing.T) {
	t.Parallel()
	done, err := ParseFile(execDoneFixture)
	if err != nil {
		t.Fatal(err)
	}
	if !IsExec(done.Originator) || IsTUI(done.Originator) {
		t.Fatalf("originator %q", done.Originator)
	}
	if done.End.Outcome != RunDone || !done.End.At.Equal(time.Date(2026, 12, 1, 10, 43, 4, 0, time.UTC)) {
		t.Fatalf("done: %+v", done.End)
	}
	if done.FirstPrompt != "Translate in/chunk-01.md into Portuguese and write out/chunk-01.md" {
		t.Fatalf("prompt %q", done.FirstPrompt)
	}
	if !done.LastAt.Equal(done.End.At) {
		t.Fatalf("last %v", done.LastAt)
	}
	failed, err := ParseFile(execFailedFixture)
	if err != nil {
		t.Fatal(err)
	}
	if failed.End.Outcome != RunFailed {
		t.Fatalf("failed: %+v", failed.End)
	}

	// Cut before its task_complete, a run is still running.
	b, err := os.ReadFile(execDoneFixture)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(b, []byte("\n"))
	p := filepath.Join(t.TempDir(), "rollout-running.jsonl")
	if err := os.WriteFile(p, bytes.Join(lines[:7], nil), 0o600); err != nil {
		t.Fatal(err)
	}
	running, err := ParseFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if running.End.Outcome != "" {
		t.Fatalf("running: %+v", running.End)
	}

	// An aborted request, or one completed with no answer, failed.
	for name, tail := range map[string]string{
		"aborted":   `{"timestamp":"2026-12-01T10:44:00Z","type":"event_msg","payload":{"type":"turn_aborted","turn_id":"t1"}}`,
		"no answer": `{"timestamp":"2026-12-01T10:44:00Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t1"}}`,
	} {
		q := filepath.Join(t.TempDir(), "rollout-"+name+".jsonl")
		body := append(bytes.Join(lines[:4], nil), []byte(tail+"\n")...)
		if err := os.WriteFile(q, body, 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := ParseFile(q)
		if err != nil {
			t.Fatal(err)
		}
		if s.End.Outcome != RunFailed {
			t.Fatalf("%s: %+v", name, s.End)
		}
	}
}

// The importer tells OnExec about every read of an exec run's file, read
// incrementally too, and about nothing else.
func TestIngestTellsExecRuns(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	var got []ExecRun
	h.in.OnExec = func(_ context.Context, r ExecRun) { got = append(got, r) }

	b, err := os.ReadFile(execDoneFixture)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(b, []byte("\n"))
	sub := filepath.Join(h.dir, "2026", "12", "01")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(sub, "rollout-exec.jsonl")
	if err := os.WriteFile(p, bytes.Join(lines[:7], nil), 0o600); err != nil {
		t.Fatal(err)
	}
	h.putFile(chatFixture, "rollout-chat.jsonl") // a TUI session: not told
	h.poll()
	if len(got) != 1 || got[0].SessionID != "01a230c0-0000-7000-8000-000000000001" || got[0].End.Outcome != "" ||
		got[0].Cwd != "/Users/dev/site/.work/w1" || got[0].Prompt == "" {
		t.Fatalf("first read: %+v", got)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	// A different size is enough for the importer to read it again.
	h.poll()
	if len(got) != 2 || got[1].End.Outcome != RunDone || got[1].Prompt != got[0].Prompt || !got[1].StartedAt.Equal(got[0].StartedAt) {
		t.Fatalf("second read: %+v", got)
	}
}

// A `codex exec` run that wrote its task_complete has exited: it is ended on
// that read, not a day later by the clock, so a finished run a script started
// leaves the sidebar and the fleet's live count (owner, 2026-12-12). One still
// running stays live, and a Codex TUI session is never ended this way.
func TestAFinishedExecRunEnds(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	const id = "01a230c0-0000-7000-8000-000000000001"
	status := func(sid string) string {
		t.Helper()
		var s string
		if err := h.out.QueryRow(`SELECT status FROM sessions WHERE session_id = ?`, sid).Scan(&s); err != nil {
			t.Fatalf("status of %s: %v", sid, err)
		}
		return s
	}
	b, err := os.ReadFile(execDoneFixture)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(b, []byte("\n"))
	sub := filepath.Join(h.dir, "2026", "12", "01")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(sub, "rollout-exec.jsonl")
	if err := os.WriteFile(p, bytes.Join(lines[:7], nil), 0o600); err != nil {
		t.Fatal(err)
	}
	h.putFile(chatFixture, "rollout-chat.jsonl")
	h.poll()
	if got := status(id); got == "ended" {
		t.Fatalf("a running exec run ended: %s", got)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	h.poll()
	if got := status(id); got != "ended" {
		t.Fatalf("a finished exec run is %q, want ended", got)
	}
	if got := status("01a1176f-0000-7fb2-b96e-000000000c4a"); got == "ended" {
		t.Fatalf("a TUI session was ended")
	}
}

// A `codex exec` run that finished before the update that ends runs on their
// task_complete stayed live: its file was read to the end already, and the
// next start skips a file it has read (owner, 2026-12-12: ten finished runs
// still live after the update). The first pass after a start looks at the
// live runs again: a finished one is ended, a running one stays live and is
// told to OnExec again, and a Codex TUI session is left alone.
func TestARunFinishedBeforeAStartEndsAtTheStart(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	const (
		done    = "01a230c0-0000-7000-8000-000000000001"
		running = "01a230c0-0000-7000-8000-000000000002"
		tui     = "01a1176f-0000-7fb2-b96e-000000000c4a"
	)
	status := func(sid string) string {
		t.Helper()
		var s string
		if err := h.out.QueryRow(`SELECT status FROM sessions WHERE session_id = ?`, sid).Scan(&s); err != nil {
			t.Fatalf("status of %s: %v", sid, err)
		}
		return s
	}
	h.putFile(execDoneFixture, "rollout-exec-done.jsonl")
	h.putFile(chatFixture, "rollout-chat.jsonl")
	b, err := os.ReadFile(execFailedFixture)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(b, []byte("\n"))
	p := filepath.Join(h.dir, "2026", "09", "15", "rollout-exec-running.jsonl")
	if err := os.WriteFile(p, bytes.Join(lines[:5], nil), 0o600); err != nil {
		t.Fatal(err)
	}
	h.poll()

	// As an older Caprock left it: the finished run read to its end and live.
	if _, err := h.out.Exec(`UPDATE sessions SET status = 'active' WHERE session_id = ?`, done); err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{done, running, tui} {
		if got := status(sid); got == "ended" {
			t.Fatalf("%s is ended before the start", sid)
		}
	}

	// The daemon starts again: a new importer over the same store, which
	// remembers every file as read.
	again := NewIngester(h.in.dirs, h.in.rec, h.in.log, time.Second)
	told := map[string]bool{}
	again.OnExec = func(_ context.Context, run ExecRun) { told[run.SessionID] = true }
	if err := again.once(context.Background()); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if w := again.Work(); w.BytesRead != 0 {
		t.Fatalf("the pass after the start read %d bytes: the files were not remembered as read", w.BytesRead)
	}
	if got := status(done); got != "ended" {
		t.Fatalf("a run finished before the start is %q, want ended", got)
	}
	if got := status(running); got == "ended" {
		t.Fatalf("a running exec run was ended")
	}
	if got := status(tui); got == "ended" {
		t.Fatalf("a TUI session was ended")
	}
	if !told[running] {
		t.Fatalf("the running run was not told to OnExec after the start: %v", told)
	}
}
