package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/store"
)

// nbWorld is a daemon with an injected clock and a repository folder.
type nbWorld struct {
	t    *testing.T
	d    *Daemon
	repo string
	mu   sync.Mutex
	now  time.Time
}

func newNbWorld(t *testing.T) *nbWorld {
	t.Helper()
	w := &nbWorld{t: t, now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
	w.d = handoffDaemon(t, w.now)
	w.d.rec.Now = w.clock
	w.d.neigh.now = w.clock
	w.d.opt.Config.Subscriptions = []config.Subscription{{ID: "zen", Label: "Zen", Agent: "claude"}}
	w.repo = filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(filepath.Join(w.repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *nbWorld) clock() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

func (w *nbWorld) advance(d time.Duration) {
	w.mu.Lock()
	w.now = w.now.Add(d)
	w.mu.Unlock()
}

// session adds a live session; a title names it.
func (w *nbWorld) session(id, cwd, sub, agent, title, branch string, started time.Duration) {
	w.t.Helper()
	ctx := context.Background()
	if err := store.UpsertSession(ctx, w.d.store.DB(), id, store.SessionPatch{
		Cwd: cwd, Agent: agent, Title: title, GitBranch: branch, Subscription: sub,
		StartedAt: w.clock().Add(-started).UnixMilli(), LastEventAt: w.clock().UnixMilli(), FromHook: true, Status: store.StatusActive,
	}); err != nil {
		w.t.Fatal(err)
	}
	w.d.forgetLive()
}

func (w *nbWorld) prompt(id, text string) {
	w.t.Helper()
	payload, _ := json.Marshal(map[string]string{"prompt": text})
	if _, err := store.InsertEvent(context.Background(), w.d.store.DB(), &event.Event{
		SessionID: id, Source: event.SourceHook, Kind: event.KindTurnUser, Ts: w.clock(), Payload: payload, Key: "p:" + id + text,
	}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *nbWorld) edited(id, rel string, ago time.Duration) {
	w.t.Helper()
	if _, err := store.TouchFile(context.Background(), w.d.store.DB(), id, filepath.Join(w.repo, rel), w.clock().Add(-ago).UnixMilli()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *nbWorld) end(id string) {
	w.t.Helper()
	if _, err := w.d.store.DB().Exec(`UPDATE sessions SET status = 'ended' WHERE session_id = ?`, id); err != nil {
		w.t.Fatal(err)
	}
	w.d.forgetLive()
}

// userPrompt is what a UserPromptSubmit of session id brings.
func (w *nbWorld) userPrompt(id string) string {
	w.t.Helper()
	return recallOf(w.t, w.d.promptRecall(context.Background(), hookd.Payload{HookEventName: "UserPromptSubmit", SessionID: id, Cwd: w.repo, Prompt: "carry on"}))
}

// tool is what a tool hook of session id brings.
func (w *nbWorld) tool(event, id, agentID, toolName, file string) string {
	w.t.Helper()
	in, _ := json.Marshal(map[string]string{"file_path": file})
	reply := w.d.toolContext(context.Background(), hookd.Payload{HookEventName: event, SessionID: id, Cwd: w.repo, ToolName: toolName, ToolInput: in}, agentID)
	if len(reply) == 0 {
		return ""
	}
	var out struct {
		H struct {
			Event string `json:"hookEventName"`
			Ctx   string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(reply, &out); err != nil || out.H.Event != event {
		w.t.Fatalf("reply %s is not %s's shape: %v", reply, event, err)
	}
	return out.H.Ctx
}

func (w *nbWorld) api() neighboursAPI { return neighboursAPI{d: w.d} }

// Two sessions on two subscriptions in one folder — the owner's case — see
// each other: name, agent, subscription, branch, what each does and the
// files each edited. A session in another repository and an ended one in
// this one are nobody's neighbours.
func TestNeighboursAcrossSubscriptionsInOneRepository(t *testing.T) {
	w := newNbWorld(t)
	other := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	w.session("a-own", w.repo, "", "claude", "Checkout page", "main", 20*time.Minute)
	w.session("b-zen", filepath.Join(w.repo, "ui"), "zen", "claude", "Fix the login form", "feat/login", 10*time.Minute)
	w.session("c-far", other, "zen", "claude", "Elsewhere", "main", 5*time.Minute)
	w.session("d-done", w.repo, "zen", "claude", "Old work", "main", 50*time.Minute)
	w.end("d-done")
	w.prompt("b-zen", "make the login form remember the email address")
	w.edited("b-zen", "ui/src/Login.tsx", 4*time.Minute)

	got := w.userPrompt("a-own")
	for _, want := range []string{`"Fix the login form"`, "Claude Code on Zen", "branch feat/login", "remember the email address", "ui/src/Login.tsx", "tell_session"} {
		if !strings.Contains(got, want) {
			t.Errorf("A's prompt brings no %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"Elsewhere", "Old work"} {
		if strings.Contains(got, not) {
			t.Errorf("A is told about %q, which is not a live neighbour:\n%s", not, got)
		}
	}
	if len(got) > neighbourBlockMax {
		t.Errorf("block is %d bytes, over %d", len(got), neighbourBlockMax)
	}
	t.Logf("awareness block, one neighbour: %d bytes", len(got))
	// And the other way: B on Zen sees A on the own sign-in.
	if got := w.userPrompt("b-zen"); !strings.Contains(got, `"Checkout page"`) || !strings.Contains(got, "Claude Code on own sign-in") {
		t.Errorf("B's prompt does not name A:\n%s", got)
	}
	v, err := w.api().View(context.Background(), "a-own", "", "", "")
	if err != nil || len(v.Neighbours) != 1 || v.Neighbours[0].SessionID != "b-zen" || v.Neighbours[0].SubscriptionLabel != "Zen" || v.Neighbours[0].Receives != api.ReceivesHooks {
		t.Fatalf("View = %+v, %v", v, err)
	}
}

// A session is told about its neighbours only when they change: the same
// neighbours doing the same things say nothing on the next prompt; a new
// file, or a SessionStart (a fresh context), tells it again.
func TestNeighbourBlockOnlyWhenItChanged(t *testing.T) {
	w := newNbWorld(t)
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	if got := w.userPrompt("a"); !strings.Contains(got, `"Beta"`) {
		t.Fatalf("first prompt not told: %q", got)
	}
	w.advance(time.Minute)
	if got := w.userPrompt("a"); got != "" {
		t.Errorf("unchanged neighbours told again: %q", got)
	}
	w.edited("b", "go.mod", time.Second)
	if got := w.userPrompt("a"); !strings.Contains(got, "go.mod") {
		t.Errorf("a new file is not news: %q", got)
	}
	if got := w.userPrompt("a"); got != "" {
		t.Errorf("told twice: %q", got)
	}
	start := w.d.neighbourStart(context.Background(), hookd.Payload{HookEventName: "SessionStart", SessionID: "a", Cwd: w.repo, Source: "clear"})
	if !strings.Contains(start, `"Beta"`) {
		t.Errorf("a /clear lost the block and was not told again: %q", start)
	}
	// Alone: nothing at all, and nothing asked of a lone session's tools.
	w.end("b")
	if got := w.userPrompt("a"); got != "" {
		t.Errorf("alone, still told: %q", got)
	}
}

// A message is handed over once: at the recipient's next prompt, or after
// one of its main-thread tool calls (a busy turn), never a subagent's.
func TestNeighbourMessageDeliveredOnce(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	w.userPrompt("b") // B knows its neighbours; what follows is the message alone

	out, err := w.api().Tell(ctx, "a", "Beta", "I am changing the checkout API; leave api/checkout.go to me")
	if err != nil || len(out) != 1 || out[0].Status != "waiting" || !strings.Contains(out[0].Note, "next prompt or tool call") {
		t.Fatalf("Tell = %+v, %v", out, err)
	}
	got := w.userPrompt("b")
	if !strings.Contains(got, "leave api/checkout.go to me") || !strings.Contains(got, `From "Alpha"`) || !strings.Contains(got, "not from the user") {
		t.Fatalf("B's prompt does not carry the message:\n%s", got)
	}
	if got := w.userPrompt("b"); got != "" {
		t.Errorf("delivered twice: %q", got)
	}

	if _, err := w.api().Tell(ctx, "a", "b", "done, it is yours"); err != nil {
		t.Fatal(err)
	}
	if got := w.tool("PostToolUse", "b", "agent-7", "Bash", ""); got != "" {
		t.Errorf("a subagent's call took the message: %q", got)
	}
	if got := w.tool("PostToolUse", "b", "", "Bash", ""); !strings.Contains(got, "done, it is yours") {
		t.Errorf("B's next tool call does not carry it: %q", got)
	}
	if got := w.tool("PostToolUse", "b", "", "Bash", ""); got != "" {
		t.Errorf("delivered twice: %q", got)
	}
	v, err := w.api().View(ctx, "b", "", "", "")
	if err != nil || len(v.Messages) != 2 || v.Messages[0].Direction != "received" || v.Messages[1].DeliveredVia != store.NeighbourViaHook {
		t.Fatalf("B's messages = %+v, %v", v.Messages, err)
	}
	if v, _ := w.api().View(ctx, "a", "", "checkout api", ""); len(v.Notes) != 1 || v.Notes[0].FromName != "Alpha" || v.Messages[0].Direction != "sent" {
		t.Errorf("A's notes for \"checkout api\" = %+v", v.Notes)
	}
	// What is not a neighbour cannot be told.
	if _, err := w.api().Tell(ctx, "a", "Gamma", "hi"); !errors.Is(err, api.ErrNotANeighbour) {
		t.Errorf("Tell to nobody = %v", err)
	}
}

type fakeWaker struct {
	calls []string
	typed bool
}

func (f *fakeWaker) WakeIdle(_ context.Context, id, text, via string) (bool, error) {
	f.calls = append(f.calls, id+"|"+via+"|"+text)
	return f.typed, nil
}

// Only a session Caprock started is woken by typing (rule 7); one the user
// started waits for its own next hook, and a session at work stays queued
// for its hook too (WakeIdle answers false).
func TestNeighbourWakeOnlyCaprockStarted(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	fw := &fakeWaker{typed: true}
	w.d.neigh.wake = fw
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)

	out, err := w.api().Tell(ctx, "a", "b", "ping")
	if err != nil || out[0].Status != "waiting" || len(fw.calls) != 0 {
		t.Fatalf("a session the user started was woken: %+v %v %v", out, err, fw.calls)
	}
	w.userPrompt("b")

	if err := store.MarkOwned(ctx, w.d.store.DB(), "b", "", "claude", 0); err != nil {
		t.Fatal(err)
	}
	w.d.forgetLive()
	out, err = w.api().Tell(ctx, "a", "b", "pong")
	if err != nil || out[0].Status != "delivered" || len(fw.calls) != 1 || !strings.Contains(fw.calls[0], "b|neighbour|") || !strings.Contains(fw.calls[0], "pong") {
		t.Fatalf("an idle session Caprock started was not woken: %+v %v %v", out, err, fw.calls)
	}
	if got := w.userPrompt("b"); strings.Contains(got, "pong") {
		t.Errorf("typed and then handed over again: %q", got)
	}
	// At work: WakeIdle declines, and the hook delivers.
	fw.typed = false
	out, _ = w.api().Tell(ctx, "a", "b", "later")
	if out[0].Status != "waiting" {
		t.Errorf("a busy session reads as delivered: %+v", out)
	}
	if got := w.tool("PostToolUse", "b", "", "Bash", ""); !strings.Contains(got, "later") {
		t.Errorf("the hook did not carry it: %q", got)
	}
}

// Writing a file a neighbour edited minutes ago brings one warning naming
// it, once per file and pair in half an hour; an edit older than ten
// minutes, or another file, brings none.
func TestConflictWarningIsThrottled(t *testing.T) {
	w := newNbWorld(t)
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	w.edited("b", "api/checkout.go", 4*time.Minute)
	w.edited("b", "README.md", 15*time.Minute)
	file := filepath.Join(w.repo, "api", "checkout.go")

	got := w.tool("PreToolUse", "a", "", "Edit", file)
	if !strings.Contains(got, `"Beta"`) || !strings.Contains(got, "api/checkout.go") || !strings.Contains(got, "on Zen") || !strings.Contains(got, "4 min ago") {
		t.Fatalf("no warning: %q", got)
	}
	if got := w.tool("PostToolUse", "a", "", "Edit", file); got != "" {
		t.Errorf("warned twice: %q", got)
	}
	if got := w.tool("PreToolUse", "a", "", "Read", file); got != "" {
		t.Errorf("a read warned: %q", got)
	}
	if got := w.tool("PreToolUse", "a", "", "Write", filepath.Join(w.repo, "README.md")); got != "" {
		t.Errorf("an edit 15 minutes old warned: %q", got)
	}
	w.advance(31 * time.Minute)
	w.edited("b", "api/checkout.go", time.Minute)
	w.d.forgetLive()
	if got := w.tool("PreToolUse", "a", "", "Edit", file); !strings.Contains(got, `"Beta"`) {
		t.Errorf("no warning after half an hour: %q", got)
	}
}

// Off is off: no block, no message, no warning, and the tools say so.
func TestNeighboursSwitchedOff(t *testing.T) {
	w := newNbWorld(t)
	off := false
	w.d.opt.Config.Neighbours = &off
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	w.edited("b", "x.go", time.Minute)
	if got := w.userPrompt("a"); got != "" {
		t.Errorf("off, told: %q", got)
	}
	if got := w.tool("PreToolUse", "a", "", "Edit", filepath.Join(w.repo, "x.go")); got != "" {
		t.Errorf("off, warned: %q", got)
	}
	if _, err := w.api().Tell(context.Background(), "a", "b", "hi"); !errors.Is(err, api.ErrNeighboursOff) {
		t.Errorf("Tell off = %v", err)
	}
	if _, err := w.api().Inbox(context.Background(), "b"); !errors.Is(err, api.ErrNeighboursOff) {
		t.Errorf("Inbox off = %v", err)
	}
	if v, err := w.api().View(context.Background(), "a", "", "", ""); err != nil || v.On || len(v.Neighbours) != 0 {
		t.Errorf("View off = %+v, %v", v, err)
	}
}

// The inbox hands over what waits, once, for an agent that takes no context
// at its hooks; such an agent's neighbours are told it gets messages only so.
func TestNeighbourInboxAndCodex(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("cx", w.repo, "", "codex", "Codex work", "main", 10*time.Minute)
	out, err := w.api().Tell(ctx, "a", "cx", "hello codex")
	if err != nil || out[0].Status != "waiting" || !strings.Contains(out[0].Note, "inbox") {
		t.Fatalf("Tell to Codex = %+v, %v", out, err)
	}
	got, err := w.api().Inbox(ctx, "cx")
	if err != nil || len(got) != 1 || got[0].Text != "hello codex" || got[0].FromName != "Alpha" {
		t.Fatalf("Inbox = %+v, %v", got, err)
	}
	if got, _ := w.api().Inbox(ctx, "cx"); len(got) != 0 {
		t.Errorf("inbox twice: %+v", got)
	}
}

// Messages are coordination notes: gone a day after they were sent, or once
// both sessions have ended.
func TestNeighbourMessagesExpire(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	if _, err := w.api().Tell(ctx, "a", "b", "first"); err != nil {
		t.Fatal(err)
	}
	w.advance(25 * time.Hour)
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	if _, err := w.api().Tell(ctx, "a", "b", "second"); err != nil {
		t.Fatal(err)
	}
	v, _ := w.api().View(ctx, "b", "", "", "")
	if len(v.Messages) != 1 || v.Messages[0].Text != "second" {
		t.Errorf("a day-old message is kept: %+v", v.Messages)
	}
	w.end("a")
	w.end("b")
	w.advance(2 * time.Minute)
	w.d.pruneNeighbours(ctx)
	left, err := store.NeighbourMessagesOf(ctx, w.d.store.DB(), "b")
	if err != nil || len(left) != 0 {
		t.Errorf("both ended, still kept: %+v %v", left, err)
	}
}

// The block stays within its budget however many neighbours there are,
// files first dropped, then neighbours named as "and N more".
func TestNeighbourBlockKeepsItsBudget(t *testing.T) {
	var list []api.Neighbour
	for i := range 12 {
		list = append(list, api.Neighbour{SessionID: strings.Repeat(string(rune('a'+i)), 12), Name: "A session with a rather long name number " + string(rune('A'+i)),
			AgentLabel: "Claude Code", SubscriptionLabel: "Zen", Branch: "feat/some-long-branch-name", Doing: strings.Repeat("doing things ", 10),
			Files: []string{"a/very/long/path/one.go", "a/very/long/path/two.go", "a/very/long/path/three.go"}})
	}
	text, hash := neighbourBlock(list)
	if len(text) > neighbourBlockMax || !strings.Contains(text, "more (call neighbours") || hash == "" {
		t.Errorf("%d bytes:\n%s", len(text), text)
	}
	one, _ := neighbourBlock(list[:1])
	two, _ := neighbourBlock(list[:2])
	t.Logf("awareness block: one neighbour %d bytes, two %d bytes, twelve %d bytes", len(one), len(two), len(text))
}
