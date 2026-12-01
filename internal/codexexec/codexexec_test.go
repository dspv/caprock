package codexexec

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/procstat"
	"github.com/dspv/caprock/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// fixture is a parent Claude Code session (pid 500, in /w) whose subagent
// sub1 launched worker.sh in the background at t0, and the table of the
// processes under it: claude 500 → zsh 600 → bash 700 (worker.sh) → node
// 800 → codex 900, started with the run.
type fixture struct {
	t     *testing.T
	st    *store.Store
	l     *Linker
	t0    time.Time
	procs *procstat.Table
	n     int
}

var wDir = filepath.FromSlash("/w")

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, st: openStore(t), t0: time.Date(2026, 12, 1, 10, 37, 41, 0, time.UTC)}
	ctx := context.Background()
	for _, s := range []struct {
		id, agent, cwd string
		pid            int
	}{
		{"parent", "claude", wDir, 500},
		{"elsewhere", "claude", filepath.FromSlash("/other"), 501},
	} {
		if err := store.UpsertSession(ctx, f.st.DB(), s.id, store.SessionPatch{Agent: s.agent, Cwd: s.cwd, PID: s.pid,
			StartedAt: f.t0.Add(-time.Hour).UnixMilli(), LastEventAt: f.t0.UnixMilli()}); err != nil {
			t.Fatal(err)
		}
	}
	f.bash("parent", "sub1", f.t0, "bg1", "b1")
	start := f.t0.Add(300 * time.Millisecond).UnixMilli()
	f.procs = &procstat.Table{Procs: map[int32]procstat.Proc{
		1:   {PID: 1, PPID: 0, Name: "launchd"},
		500: {PID: 500, PPID: 1, Name: "claude", StartMs: f.t0.Add(-time.Hour).UnixMilli()},
		501: {PID: 501, PPID: 1, Name: "claude", StartMs: f.t0.Add(-time.Hour).UnixMilli()},
		600: {PID: 600, PPID: 500, Name: "zsh", StartMs: f.t0.UnixMilli()},
		700: {PID: 700, PPID: 600, Name: "bash", StartMs: f.t0.UnixMilli()},
		800: {PID: 800, PPID: 700, Name: "node", StartMs: start},
		900: {PID: 900, PPID: 800, Name: "codex", StartMs: start},
		// Another session's codex, started in the same second.
		950: {PID: 950, PPID: 501, Name: "codex", StartMs: start},
	}}
	f.l = New(f.st.DB(), nil)
	f.l.Procs = func(context.Context) (*procstat.Table, error) { return f.procs, nil }
	f.l.Now = func() time.Time { return f.t0.Add(time.Minute) }
	return f
}

// bash records a Bash call in a session: background when bg names a task.
func (f *fixture) bash(session, agent string, at time.Time, useID, bg string) {
	f.t.Helper()
	put := func(kind event.Kind, ts time.Time, payload string) {
		f.n++
		ev := event.Event{SessionID: session, AgentID: agent, Source: event.SourceHook, Kind: kind, Tool: "Bash", Ts: ts,
			Key: "k" + string(rune('a'+f.n)), Payload: json.RawMessage(payload)}
		if _, err := store.InsertEvent(context.Background(), f.st.DB(), &ev); err != nil {
			f.t.Fatal(err)
		}
	}
	put(event.KindToolPre, at, `{"tool_use_id":"`+useID+`","tool_input":{"command":"worker.sh 0"}}`)
	if bg != "" {
		put(event.KindToolPost, at.Add(40*time.Millisecond), `{"tool_use_id":"`+useID+`","tool_response":{"backgroundTaskId":"`+bg+`"}}`)
	}
}

// run is an exec run as the importer hands it over.
func (f *fixture) run(id string, dir string, after time.Duration) codex.ExecRun {
	at := f.t0.Add(after)
	return codex.ExecRun{SessionID: id, Cwd: dir, StartedAt: at, LastAt: at.Add(time.Second), Prompt: "translate " + id}
}

// session records the run's own session, as the importer did before it
// tells the linker.
func (f *fixture) session(id string) {
	f.t.Helper()
	if err := store.UpsertSession(context.Background(), f.st.DB(), id, store.SessionPatch{Agent: "codex", Cwd: wDir, StartedAt: f.t0.UnixMilli(), LastEventAt: f.t0.UnixMilli()}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) runs() []store.CodexRun {
	f.t.Helper()
	runs, err := store.CodexRunsOf(context.Background(), f.st.DB(), "parent", 0)
	if err != nil {
		f.t.Fatal(err)
	}
	return runs
}

// By process: the run's codex process descends from the parent's pid; its
// subagent is the one whose background Bash command was running.
func TestLinkByProcess(t *testing.T) {
	f := newFixture(t)
	f.session("r1")
	f.l.Observe(context.Background(), f.run("r1", filepath.Join(wDir, "sub"), 0))
	runs := f.runs()
	if len(runs) != 1 {
		t.Fatalf("runs = %+v", runs)
	}
	r := runs[0]
	if r.Parent != "parent" || r.ParentAgent != "sub1" || r.LinkedBy != store.CodexLinkedByProcess || r.PID != 900 || r.PromptHash != PromptHash("translate r1") {
		t.Fatalf("run = %+v", r)
	}
	// Later reads update it and never re-link.
	done := f.run("r1", filepath.Join(wDir, "sub"), 0)
	done.End = codex.RunEnd{Outcome: codex.RunDone, At: f.t0.Add(5 * time.Minute)}
	f.procs = &procstat.Table{Procs: map[int32]procstat.Proc{}}
	f.l.Observe(context.Background(), done)
	if r := f.runs()[0]; r.Outcome != codex.RunDone || r.EndedAt != f.t0.Add(5*time.Minute).UnixMilli() || r.LinkedBy != store.CodexLinkedByProcess {
		t.Fatalf("after its end: %+v", r)
	}
}

// With no process to follow — the table unreadable (as it may be on any
// OS), or the run over before it was read — the parent's running Bash
// command in the run's directory links it.
func TestLinkByBash(t *testing.T) {
	f := newFixture(t)
	f.l.Procs = func(context.Context) (*procstat.Table, error) { return nil, errors.New("no table here") }
	f.session("r2")
	f.l.Observe(context.Background(), f.run("r2", filepath.Join(wDir, "w1"), 2*time.Second))
	runs := f.runs()
	if len(runs) != 1 || runs[0].LinkedBy != store.CodexLinkedByBash || runs[0].ParentAgent != "sub1" || runs[0].PID != 0 {
		t.Fatalf("runs = %+v", runs)
	}
}

// Nothing links a run outside every session's directory, or one started
// while nothing ran; a failed try waits before the next.
func TestNoLink(t *testing.T) {
	f := newFixture(t)
	f.l.Procs = func(context.Context) (*procstat.Table, error) { return nil, errors.New("no table") }
	f.session("r3")
	f.l.Observe(context.Background(), f.run("r3", filepath.FromSlash("/unrelated"), 0))
	f.l.Observe(context.Background(), f.run("r3", filepath.FromSlash("/unrelated"), time.Hour*14))
	if runs := f.runs(); len(runs) != 0 {
		t.Fatalf("runs = %+v", runs)
	}
	// The same run in /w, tried again within retryEvery: still waiting.
	f.l.Observe(context.Background(), f.run("r3", wDir, 0))
	if runs := f.runs(); len(runs) != 0 {
		t.Fatalf("retried too soon: %+v", runs)
	}
	f.l.Now = func() time.Time { return f.t0.Add(2 * time.Minute) }
	f.l.Observe(context.Background(), f.run("r3", wDir, 0))
	if runs := f.runs(); len(runs) != 1 {
		t.Fatalf("after the wait: %+v", runs)
	}
}

func TestCovers(t *testing.T) {
	p := filepath.FromSlash
	for _, c := range []struct {
		parent, dir string
		want        bool
	}{
		{"/w", "/w", true},
		{"/w", "/w/a/b", true},
		{"/w/", "/w/a", true},
		{"/w", "/wx", false},
		{"/w/a", "/w", false},
		{"", "/w", false},
	} {
		if got := Covers(p(c.parent), p(c.dir)); got != c.want {
			t.Errorf("Covers(%q, %q) = %v", c.parent, c.dir, got)
		}
	}
}

// Batches: consecutive runs under one agent in one directory; a gap, or
// another agent, starts another. Retries, failures, lanes and totals.
func TestBatches(t *testing.T) {
	mins := func(m float64) int64 { return int64(m * 60_000) }
	now := mins(100)
	r := func(id string, start, end float64, outcome, prompt string) store.CodexRun {
		x := store.CodexRun{SessionID: id, Parent: "p", ParentAgent: "sub1", Cwd: "/w", PromptHash: prompt, StartedAt: mins(start),
			LastAt: mins(start), Outcome: outcome, Tokens: 1000, CostUSD: 0.25, Model: "gpt-5-codex"}
		if end > 0 {
			x.EndedAt, x.LastAt = mins(end), mins(end)
		}
		return x
	}
	runs := []store.CodexRun{
		r("a", 0, 5, codex.RunDone, "pa"),
		r("b", 6, 11, codex.RunDone, "pb"),
		r("c", 6, 8, codex.RunFailed, "pc"),
		r("d", 6, 12, codex.RunDone, "pd"),
		r("e", 6.5, 10, codex.RunDone, "pe"),
		r("c2", 8, 13, codex.RunDone, "pc"), // c again: c reads retried
		r("f", 11, 15, codex.RunFailed, "pf"),
		// Still going, its file written to a minute ago.
		{SessionID: "g", ParentAgent: "sub1", Cwd: "/w", StartedAt: mins(97), LastAt: mins(99), Tokens: 10, Model: "gpt-5-codex"},
	}
	// Another subagent's run beside them: a batch of its own.
	other := r("x", 7, 9, codex.RunDone, "px")
	other.ParentAgent = ""
	runs = append(runs, other)
	// Silent for 20 minutes with no process to check: failed.
	quiet := r("q", 60, 0, "", "pq")
	quiet.LastAt = mins(70)
	runs = append(runs, quiet)

	got := Batches(runs, now, nil)
	if len(got) != 4 {
		t.Fatalf("%d batches: %+v", len(got), got)
	}
	first := got[0]
	if first.ID != "a" || first.AgentID != "sub1" || first.Count != 7 || first.Done != 5 || first.Failed != 1 || first.Retried != 1 || first.Running != 0 {
		t.Fatalf("first batch: %+v", first)
	}
	if first.Parallel != 4 {
		t.Fatalf("parallel = %d", first.Parallel)
	}
	lanes := map[string]int{}
	for _, x := range first.Runs {
		lanes[x.SessionID] = x.Lane
	}
	// a 0–5 on lane 0; b, c, d from 6 on lanes 0–2; e at 6.5 on lane 3; c2
	// at 8 takes c's lane; f at 11 takes b's.
	want := map[string]int{"a": 0, "b": 0, "c": 1, "d": 2, "e": 3, "c2": 1, "f": 0}
	for id, l := range want {
		if lanes[id] != l {
			t.Errorf("lane of %s = %d, want %d", id, lanes[id], l)
		}
	}
	if first.Runs[2].State != StateRetried || first.Runs[6].State != StateFailed {
		t.Fatalf("states: %+v", first.Runs)
	}
	if first.Tokens != 7000 || first.CostUSD == nil || *first.CostUSD != 1.75 || first.EndedAt != mins(15) {
		t.Fatalf("totals: %+v", first)
	}
	if got[1].ID != "x" || got[1].AgentID != "" || got[1].Count != 1 {
		t.Fatalf("other agent's batch: %+v", got[1])
	}
	if got[2].ID != "q" || got[2].Runs[0].State != StateFailed || got[2].Runs[0].EndedAt != mins(70) {
		t.Fatalf("quiet run: %+v", got[2])
	}
	last := got[3]
	if last.ID != "g" || last.Running != 1 || last.EndedAt != 0 || last.Runs[0].EndedAt != 0 || last.Runs[0].State != StateRunning {
		t.Fatalf("running batch: %+v", last)
	}

	// A run with a process: running while it lives, failed once it is gone
	// with no ending read.
	live := store.CodexRun{SessionID: "p1", Cwd: "/w", StartedAt: mins(90), LastAt: mins(99), PID: 9, PIDStart: 5}
	if b := Batches([]store.CodexRun{live}, now, func(int32, int64) bool { return true }); b[0].Runs[0].State != StateRunning {
		t.Fatalf("alive: %+v", b[0].Runs[0])
	}
	if b := Batches([]store.CodexRun{live}, now, func(int32, int64) bool { return false }); b[0].Runs[0].State != StateFailed {
		t.Fatalf("gone: %+v", b[0].Runs[0])
	}
	// Gone a moment ago: the importer may not have read its ending yet.
	live.LastAt = now - 5000
	if b := Batches([]store.CodexRun{live}, now, func(int32, int64) bool { return false }); b[0].Runs[0].State != StateRunning {
		t.Fatalf("just gone: %+v", b[0].Runs[0])
	}
	// A run with tokens and no model has no cost: the batch's is unknown.
	unpriced := store.CodexRun{SessionID: "u", Cwd: "/w", StartedAt: mins(1), EndedAt: mins(2), Outcome: codex.RunDone, Tokens: 50}
	if b := Batches([]store.CodexRun{unpriced}, now, nil); b[0].CostUSD != nil || b[0].Runs[0].CostUSD != nil {
		t.Fatalf("unpriced: %+v", b[0])
	}
}
