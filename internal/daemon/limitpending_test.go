package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/alerts"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
)

// putHook records one hook event of the session's main thread at ts.
func putHook(t *testing.T, d *Daemon, id string, kind event.Kind, tool string, ts time.Time, payload string) {
	t.Helper()
	ev := event.Event{SessionID: id, Source: event.SourceHook, Kind: kind, Tool: tool, Ts: ts, Payload: json.RawMessage(payload)}
	if _, err := store.InsertEvent(context.Background(), d.store.DB(), &ev); err != nil {
		t.Fatal(err)
	}
}

// A moved session runs in exactly the mode the original ran in (ADR-090
// amended 2026-12-02): "default" stays default — no flag, never the spawn
// preference — and the preference applies only when no mode was reported.
func TestCarriedModeKeepsTheSessionsOwnMode(t *testing.T) {
	d := subsDaemon(t)
	d.opt.Config.SpawnPermissionMode = "bypassPermissions"
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct{ reported, want string }{
		{"default", ""},
		{"bypassPermissions", "bypassPermissions"},
		{"plan", "plan"},
		{"acceptEdits", "acceptEdits"},
		{"", "bypassPermissions"}, // never reported: the spawn preference
	} {
		id := "mode-" + c.reported
		if err := store.UpsertSession(context.Background(), d.store.DB(), id, store.SessionPatch{Cwd: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if c.reported != "" {
			putHook(t, d, id, event.KindTurnUser, "", at, `{"permission_mode":"`+c.reported+`"}`)
		}
		if got := d.carriedMode(context.Background(), id); got != c.want {
			t.Errorf("reported %q: carried %q, want %q", c.reported, got, c.want)
		}
	}
}

// End to end: a session in the default mode moved to another sign-in starts
// without a mode flag even when the spawn preference is bypass.
func TestContinueOnKeepsTheDefaultMode(t *testing.T) {
	d := continueDaemon(t)
	ctx := context.Background()
	d.opt.Config.SpawnPermissionMode = "bypassPermissions"
	work, err := (&subsAdapter{d: d}).Add(ctx, "claude", "Work")
	if err != nil {
		t.Fatal(err)
	}
	id := startOwned(t, d, t.TempDir())
	putHook(t, d, id, event.KindTurnUser, "", time.Now(), `{"permission_mode":"default"}`)
	res, err := (&agentAdapter{m: d.mgr, d: d}).ContinueOn(ctx, id, work.ID)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := store.GetSession(ctx, d.store.DB(), res.SessionID)
	if strings.Contains(s.SpawnCommand, " --dangerously-skip-permissions") || strings.Contains(s.SpawnCommand, "--permission-mode") {
		t.Fatalf("a default-mode session came back in another mode: %s", s.SpawnCommand)
	}
}

// heldFixture is a session Caprock started, at its limit, with the
// automatic move on and DeepSeek the fallback that takes it.
func heldFixture(t *testing.T) (*Daemon, string, time.Time) {
	t.Helper()
	d := continueDaemon(t)
	ctx := context.Background()
	id := startOwned(t, d, t.TempDir())
	d.opt.Config.DeepSeekAPIKey = "sk-ds-" + "test-only-0000"
	d.opt.Config.LimitAction = config.LimitAuto
	d.opt.Config.LimitFallbacks = []string{subs.DefaultID, subs.KimiID, subs.DeepSeekID}
	now := time.Now().Truncate(time.Second)
	if err := store.SetLimitHit(ctx, d.store.DB(), id, store.LimitHit{At: now.Add(-time.Minute).UnixMilli(), Window: "five_hour"}); err != nil {
		t.Fatal(err)
	}
	return d, id, now
}

// startWork records a background shell and a monitor the main thread
// launched, and a Stop whose list says both still run.
func startWork(t *testing.T, d *Daemon, id string, now time.Time) {
	t.Helper()
	putHook(t, d, id, event.KindToolPost, "Bash", now.Add(-50*time.Second),
		`{"tool_input":{"description":"Release","command":"./rel.sh","run_in_background":true},"tool_response":{"backgroundTaskId":"b1"}}`)
	putHook(t, d, id, event.KindToolPost, "Monitor", now.Add(-45*time.Second),
		`{"tool_input":{"description":"CI","command":"gh run watch"},"tool_response":{"taskId":"m1"}}`)
	putHook(t, d, id, event.KindAgentStop, "", now.Add(-40*time.Second), `{"background_tasks":[{"id":"b1"},{"id":"m1"}]}`)
}

// endWork records a Stop whose list is empty: both ended.
func endWork(t *testing.T, d *Daemon, id string, at time.Time) {
	t.Helper()
	putHook(t, d, id, event.KindAgentStop, "", at, `{"background_tasks":[]}`)
}

// drain takes every frame already published: the watcher publishes inside
// limitTick, so nothing is still on its way when it returns.
func drain(sub *bus.Subscriber) []bus.Frame {
	var out []bus.Frame
	for {
		select {
		case f := <-sub.C:
			out = append(out, f)
		default:
			return out
		}
	}
}

// of keeps the frames of one type.
func of(fs []bus.Frame, typ bus.FrameType) []bus.Frame {
	var out []bus.Frame
	for _, f := range fs {
		if f.Type == typ {
			out = append(out, f)
		}
	}
	return out
}

// At its limit with a shell and a monitor running, the session is not moved:
// the move is held, announced once, and made by the watcher once the work
// has ended.
func TestAutoMoveWaitsForBackgroundWork(t *testing.T) {
	d, id, now := heldFixture(t)
	ctx := context.Background()
	a := &agentAdapter{m: d.mgr, d: d}
	startWork(t, d, id, now)
	frames := d.bus.Subscribe(256)
	defer frames.Unsubscribe()

	d.limitTick(ctx, now)
	first := drain(frames)
	if got := of(first, bus.FrameContinued); len(got) != 0 {
		t.Fatalf("moved with background work running: %+v", got[0].Data)
	}
	p, ok := a.PendingMove(id)
	if !ok || p.Reason != "limit" || p.Target != subs.DeepSeekID || p.From != subs.DefaultID || p.Shells != 1 || p.Monitors != 1 || p.Agents != 0 || p.Waiting {
		t.Fatalf("pending: %+v %v", p, ok)
	}
	if p.TargetLabel != "DeepSeek" {
		t.Fatalf("target label %q", p.TargetLabel)
	}
	// Announced, and only once.
	d.limitTick(ctx, now.Add(limitPoll))
	second := drain(frames)
	notes := of(append(first, second...), bus.FrameNotify)
	if len(notes) != 1 {
		t.Fatalf("%d notify frames, want 1", len(notes))
	}
	n := notes[0].Data.(alerts.Notification)
	if n.SessionID != id || !strings.Contains(n.Body, "Moving to DeepSeek would stop: 1 shell, 1 monitor.") {
		t.Fatalf("notification: %+v", n)
	}
	if got := of(second, bus.FrameContinued); len(got) != 0 {
		t.Fatal("moved on the second tick with work still running")
	}

	endWork(t, d, id, now.Add(limitPoll))
	d.limitTick(ctx, now.Add(2*limitPoll))
	moved := of(drain(frames), bus.FrameContinued)
	if len(moved) != 1 {
		t.Fatalf("%d moves after the work ended, want 1", len(moved))
	}
	if r := moved[0].Data.(api.ContinueOnResult); !r.Auto || r.Target != subs.DeepSeekID || r.ContinuedFrom != id {
		t.Fatalf("moved: %+v", r)
	}
	if _, ok := a.PendingMove(id); ok {
		t.Fatal("the held move outlived the move")
	}
}

// Move now moves at once, work and all; Wait keeps the move held and says so.
func TestHeldMoveNowAndWait(t *testing.T) {
	d, id, now := heldFixture(t)
	ctx := context.Background()
	a := &agentAdapter{m: d.mgr, d: d}
	startWork(t, d, id, now)
	d.limitTick(ctx, now)

	if _, err := a.ResolvePendingMove(ctx, "nobody", api.PendingNow); !errors.Is(err, api.ErrNoPendingMove) {
		t.Fatalf("unknown session: %v", err)
	}
	res, err := a.ResolvePendingMove(ctx, id, api.PendingWait)
	if err != nil || res.Pending == nil || !res.Pending.Waiting || res.Moved != nil {
		t.Fatalf("wait: %+v %v", res, err)
	}
	d.limitTick(ctx, now.Add(limitPoll))
	if p, ok := a.PendingMove(id); !ok || !p.Waiting {
		t.Fatalf("after waiting a tick: %+v %v", p, ok)
	}

	res, err = a.ResolvePendingMove(ctx, id, api.PendingNow)
	if err != nil || res.Moved == nil || res.Moved.Target != subs.DeepSeekID || !res.Moved.Auto {
		t.Fatalf("now: %+v %v", res, err)
	}
	if _, ok := a.PendingMove(id); ok {
		t.Fatal("still held after Move now")
	}
}

// A session with no background work moves at its limit as before.
func TestAutoMoveWithoutBackgroundWorkIsImmediate(t *testing.T) {
	d, id, now := heldFixture(t)
	ctx := context.Background()
	frames := d.bus.Subscribe(256)
	defer frames.Unsubscribe()
	d.limitTick(ctx, now)
	if got := of(drain(frames), bus.FrameContinued); len(got) != 1 {
		t.Fatalf("%d moves, want 1", len(got))
	}
	if _, ok := (&agentAdapter{m: d.mgr, d: d}).PendingMove(id); ok {
		t.Fatal("held with no work")
	}
}

// The return after the reset waits for background work the same way.
func TestReturnWaitsForBackgroundWork(t *testing.T) {
	d, id, now := heldFixture(t)
	ctx := context.Background()
	a := &agentAdapter{m: d.mgr, d: d}
	d.opt.Config.LimitAction = config.LimitAsk // only the return acts
	d.limits.init()
	d.limits.restored = true
	d.limits.returns[id] = limitReturn{to: subs.DeepSeekID, at: now.Add(-time.Second).UnixMilli()}
	startWork(t, d, id, now)
	frames := d.bus.Subscribe(256)
	defer frames.Unsubscribe()

	d.limitTick(ctx, now)
	first := drain(frames)
	if got := of(first, bus.FrameContinued); len(got) != 0 {
		t.Fatal("went back with background work running")
	}
	p, ok := a.PendingMove(id)
	if !ok || p.Reason != "return" || p.Target != subs.DeepSeekID || p.Shells != 1 || p.Monitors != 1 {
		t.Fatalf("pending: %+v %v", p, ok)
	}
	if n := of(first, bus.FrameNotify); len(n) != 1 || !strings.Contains(n[0].Data.(alerts.Notification).Body, "DeepSeek's limit reset. Moving back would stop: 1 shell, 1 monitor.") {
		t.Fatalf("notification: %+v", n)
	}

	endWork(t, d, id, now.Add(limitPoll))
	d.limitTick(ctx, now.Add(2*limitPoll))
	back := of(drain(frames), bus.FrameContinued)
	if len(back) != 1 {
		t.Fatalf("%d returns after the work ended, want 1", len(back))
	}
	if r := back[0].Data.(api.ContinueOnResult); r.Target != subs.DeepSeekID || !strings.HasPrefix(r.Note, "The window reset") {
		t.Fatalf("back: %+v", r)
	}
	if _, ok := a.PendingMove(id); ok {
		t.Fatal("still held after going back")
	}
}

// Move now on a held return goes back at once.
func TestHeldReturnMoveNow(t *testing.T) {
	d, id, now := heldFixture(t)
	ctx := context.Background()
	a := &agentAdapter{m: d.mgr, d: d}
	d.opt.Config.LimitAction = config.LimitAsk
	d.limits.init()
	d.limits.restored = true
	d.limits.returns[id] = limitReturn{to: subs.DeepSeekID, at: now.Add(-time.Second).UnixMilli()}
	startWork(t, d, id, now)
	d.limitTick(ctx, now)
	res, err := a.ResolvePendingMove(ctx, id, api.PendingNow)
	if err != nil || res.Moved == nil || res.Moved.Target != subs.DeepSeekID {
		t.Fatalf("now: %+v %v", res, err)
	}
	d.limits.mu.Lock()
	_, left := d.limits.returns[id]
	d.limits.mu.Unlock()
	if left {
		t.Fatal("the return is still planned after it was made")
	}
}
