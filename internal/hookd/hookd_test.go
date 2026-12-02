package hookd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "hooks", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNormalizeAllHookEvents(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := []struct {
		file string
		kind event.Kind
		tool string
		key  string
		ag   string
	}{
		{"session_start.json", event.KindAgentSpawn, "", "", ""},
		{"user_prompt_submit.json", event.KindTurnUser, "", "prompt:p-1", ""},
		{"pre_tool_use.json", event.KindToolPre, "Bash", "pre:toolu_01", ""},
		{"post_tool_use.json", event.KindToolPost, "Bash", "post:toolu_01", ""},
		{"stop.json", event.KindAgentStop, "", "", ""},
		{"subagent_stop.json", event.KindAgentStop, "", "", "agent-9"},
		{"session_end.json", event.KindSessionEnd, "", "", ""},
		{"pre_compact.json", event.KindContextCompact, "", "", ""},
		{"stop_failure.json", event.KindThrottle, "", "", ""},
		{"permission_request.json", event.KindPermissionPrompt, "Bash", "", ""},
	}
	for _, c := range cases {
		raw := fixture(t, c.file)
		ev, info, err := Normalize(raw, now)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if ev.Kind != c.kind || ev.Tool != c.tool || ev.Key != c.key || ev.AgentID != c.ag || ev.SessionID != "sess-abc" || ev.Source != event.SourceHook {
			t.Errorf("%s: got kind=%s tool=%q key=%q agent=%q", c.file, ev.Kind, ev.Tool, ev.Key, ev.AgentID)
		}
		if !bytes.Equal(ev.Payload, raw) {
			t.Errorf("%s: payload not stored verbatim", c.file)
		}
		if info.Cwd != "/home/u/proj" || info.TranscriptPath == "" {
			t.Errorf("%s: session info %+v", c.file, info)
		}
	}
	if _, _, err := Normalize(fixture(t, "unknown_event.json"), now); !errors.Is(err, ErrUnknownEvent) {
		t.Fatalf("unknown: %v", err)
	}
	if _, _, err := Normalize([]byte(`{"hook_event_name":"Stop"}`), now); !errors.Is(err, ErrNoSession) {
		t.Fatalf("no session: %v", err)
	}
	if _, _, err := Normalize([]byte(`not json`), now); err == nil {
		t.Fatal("bad json accepted")
	}
}

func newHandler(t *testing.T) (*Handler, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tb, _ := cost.Embedded()
	rec := rollup.New(st, tb, bus.New(), nil)
	return &Handler{Token: "secret", Recorder: rec}, st
}

func post(h http.Handler, token string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/hook", bytes.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestHandlerStoresAllEventsAndGates(t *testing.T) {
	h, st := newHandler(t)
	files := []string{"session_start.json", "user_prompt_submit.json", "pre_tool_use.json", "post_tool_use.json", "stop.json", "subagent_stop.json", "pre_compact.json", "stop_failure.json"}
	for _, f := range files {
		if rr := post(h, "secret", fixture(t, f)); rr.Code != http.StatusNoContent {
			t.Fatalf("%s: status %d body %s", f, rr.Code, rr.Body.String())
		}
	}
	evs, err := store.ListEvents(context.Background(), st.DB(), "sess-abc", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 8 {
		t.Fatalf("stored %d events, want 8", len(evs))
	}
	// Replayed keyed events dedupe; keyless (Stop) do not.
	post(h, "secret", fixture(t, "pre_tool_use.json"))
	post(h, "secret", fixture(t, "stop.json"))
	evs, _ = store.ListEvents(context.Background(), st.DB(), "sess-abc", 0, 0)
	if len(evs) != 9 {
		t.Fatalf("after replay %d events, want 9", len(evs))
	}
	s, err := store.GetSession(context.Background(), st.DB(), "sess-abc")
	if err != nil || s.Cwd != "/home/u/proj" || !s.HasHooks || s.Model != "claude-opus-5" || s.TranscriptPath == "" {
		t.Fatalf("session: %+v %v", s, err)
	}
	stats, _ := store.GetStats(context.Background(), st.DB(), "sess-abc")
	if stats.ToolCalls != 1 {
		t.Fatalf("stats: %+v", stats)
	}

	if rr := post(h, "", fixture(t, "stop.json")); rr.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rr.Code)
	}
	if rr := post(h, "wrong", fixture(t, "stop.json")); rr.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", rr.Code)
	}
	if rr := post(h, "secret", fixture(t, "unknown_event.json")); rr.Code != http.StatusNoContent {
		t.Fatalf("unknown event must be ignored with 204, got %d", rr.Code)
	}
	if rr := post(h, "secret", []byte("{")); rr.Code != http.StatusBadRequest {
		t.Fatalf("bad json: %d", rr.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/hook", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", rr.Code)
	}
}

func TestHandlerStopDecision(t *testing.T) {
	h, _ := newHandler(t)
	h.Decide = func(_ context.Context, p Payload) []byte {
		if p.SessionID == "sess-abc" {
			// Canonical Stop-decision shape (the one board.StopDecision emits).
			return []byte(`{"decision":"block","reason":"process your inbox"}`)
		}
		return nil
	}
	rr := post(h, "secret", fixture(t, "stop.json"))
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "application/json" || !bytes.Contains(rr.Body.Bytes(), []byte("block")) {
		t.Fatalf("stop decision: %d %s", rr.Code, rr.Body.String())
	}
	// SubagentStop never gets a decision.
	if rr := post(h, "secret", fixture(t, "subagent_stop.json")); rr.Code != http.StatusNoContent {
		t.Fatalf("subagent stop: %d", rr.Code)
	}
}

// AfterMain hears the main thread's events once recorded, and a Stop the
// Stop-loop sent back to work is marked continued (the queue, ADR-053).
func TestAfterMainSeesTheTurnEnd(t *testing.T) {
	h, _ := newHandler(t)
	block := true
	h.Decide = func(context.Context, Payload) []byte {
		if block {
			return []byte(`{"decision":"block","reason":"process your inbox"}`)
		}
		return nil
	}
	type seen struct {
		kind      event.Kind
		continued bool
	}
	var got []seen
	h.AfterMain = func(ev *event.Event, continued bool) { got = append(got, seen{ev.Kind, continued}) }
	post(h, "secret", fixture(t, "user_prompt_submit.json"))
	post(h, "secret", fixture(t, "subagent_stop.json"))
	post(h, "secret", fixture(t, "stop.json"))
	block = false
	post(h, "secret", fixture(t, "stop.json"))
	want := []seen{{event.KindTurnUser, false}, {event.KindAgentStop, true}, {event.KindAgentStop, false}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("AfterMain saw %v, want %v", got, want)
	}
}

// SessionEnd is not only "the user left". These four reasons were all observed
// on one real machine, and treating every one of them as the end retired
// sessions people were still working in — including one that had been running
// for six days when a /clear closed it in the dashboard.
func TestOnlyARealExitEndsTheSession(t *testing.T) {
	for _, tc := range []struct {
		reason string
		kind   event.Kind
	}{
		// Same session, fresh context — and its own kind. A compact keeps the
		// substance of the context, /clear throws it away, so borrowing
		// context.compact had the dashboard narrating "compacting context" at
		// a session that had just been cleared.
		{"clear", event.KindContextClear},
		// Escape at the prompt. Still sitting there, and the context is
		// untouched — so this claims nothing about the context at all.
		{"prompt_input_exit", event.KindSessionContinue},
		// Unspecified, which is not evidence of an ending.
		{"other", event.KindSessionContinue},
		// The session is over.
		{"exit", event.KindSessionEnd},
		{"logout", event.KindSessionEnd},
	} {
		raw := []byte(`{"session_id":"s1","hook_event_name":"SessionEnd","reason":"` + tc.reason + `"}`)
		ev, _, err := Normalize(raw, time.Unix(0, 0))
		if err != nil {
			t.Fatalf("%s: %v", tc.reason, err)
		}
		if ev.Kind != tc.kind {
			t.Errorf("reason %q produced %q, want %q", tc.reason, ev.Kind, tc.kind)
		}
	}
}

// A reason that continues the session must still reach the timeline: /clear is
// something the reader wants to see, it just is not an ending.
func TestAClearIsRecordedRatherThanDropped(t *testing.T) {
	raw := []byte(`{"session_id":"s1","hook_event_name":"SessionEnd","reason":"clear"}`)
	ev, _, err := Normalize(raw, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if ev == nil || ev.SessionID != "s1" {
		t.Fatalf("the event was dropped: %+v", ev)
	}
}

// A continuing reason must never be stored as session.end: rollup retires the
// session on that kind, which would resurrect the six-day bug from the other
// direction — the shim reporting "still here" and the daemon reading it as
// "gone".
func TestAContinuingReasonIsNeverSessionEnd(t *testing.T) {
	for _, reason := range []string{"clear", "prompt_input_exit", "other"} {
		raw := []byte(`{"session_id":"s1","hook_event_name":"SessionEnd","reason":"` + reason + `"}`)
		ev, _, err := Normalize(raw, time.Unix(0, 0))
		if err != nil {
			t.Fatalf("%s: %v", reason, err)
		}
		if ev.Kind == event.KindSessionEnd {
			t.Errorf("reason %q was stored as session.end, which retires the session", reason)
		}
	}
}

// /clear starts a new session inside the running process. Only the
// SessionStart names that new session, so it is what the supersede keys off;
// the SessionEnd beside it carries the id being replaced.
func TestSessionStartFlagsAClearAsAReplacement(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   bool
	}{
		{"clear", true},
		{"startup", false},
		{"resume", false},
		{"compact", false},
		{"", false},
	} {
		raw := []byte(`{"session_id":"new","hook_event_name":"SessionStart","source":"` + tc.source + `"}`)
		_, info, err := Normalize(raw, time.Unix(0, 0))
		if err != nil {
			t.Fatalf("%s: %v", tc.source, err)
		}
		if info.ReplacesPID != tc.want {
			t.Errorf("source %q: ReplacesPID = %v, want %v", tc.source, info.ReplacesPID, tc.want)
		}
	}
}

// The shim waits a second and then hangs up, which cancels the request's
// context. An event still queued for the write lock at that moment was
// abandoned: 41 of them in the owner's log, every one "context canceled".
// A hang-up must not cost the event.
func TestAnEventOutlivesTheShimHangingUp(t *testing.T) {
	h, st := newHandler(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the shim is already gone by the time the write starts
	req := httptest.NewRequest(http.MethodPost, "/v1/hook", bytes.NewReader(fixture(t, "pre_tool_use.json"))).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer secret")
	h.ServeHTTP(httptest.NewRecorder(), req)

	evs, err := store.ListEvents(context.Background(), st.DB(), "sess-abc", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 {
		t.Fatalf("stored %d events after a hang-up, want 1", len(evs))
	}
}

// PermissionRequest (Claude Code 2.1.289, captured from a real prompt) is
// observed with its suggestions, for an owned session's buttons, and stored as
// permission.prompt, so every session can say it is waiting for approval.
func TestAPermissionRequestIsObservedAndStored(t *testing.T) {
	h, st := newHandler(t)
	var seen []Payload
	h.Observe = func(p Payload) { seen = append(seen, p) }
	if rr := post(h, "secret", fixture(t, "permission_request.json")); rr.Code != http.StatusNoContent {
		t.Fatalf("status %d", rr.Code)
	}
	if len(seen) != 1 || seen[0].HookEventName != "PermissionRequest" || seen[0].ToolName != "Bash" ||
		!bytes.Contains(seen[0].PermissionSuggestions, []byte("addRules")) {
		t.Fatalf("observed %+v", seen)
	}
	evs, _ := store.ListEvents(context.Background(), st.DB(), "sess-abc", 0, 0)
	if len(evs) != 1 || evs[0].Kind != event.KindPermissionPrompt || evs[0].Tool != "Bash" {
		t.Fatalf("stored %+v", evs)
	}
	// Every other event is observed too, and still stored.
	post(h, "secret", fixture(t, "post_tool_use.json"))
	if len(seen) != 2 || seen[1].HookEventName != "PostToolUse" {
		t.Fatalf("observed %+v", seen)
	}
	if evs, _ = store.ListEvents(context.Background(), st.DB(), "sess-abc", 0, 0); len(evs) != 2 {
		t.Fatalf("stored %d events", len(evs))
	}
}

// The hook copy of a tool call is held to the transcript parser's cap: the
// screenshot and the whole file are not stored, everything the screens read
// is, and tool_bytes still counts what the tool really handed back.
func TestNormalizeCapsTheToolFieldsLikeTheTranscript(t *testing.T) {
	shot := strings.Repeat("iVBO", 300<<10)
	whole := strings.Repeat("line of a large file\n", 20000)
	body, _ := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse", "session_id": "s1", "cwd": "/repo", "tool_name": "Read",
		"tool_use_id": "toolu_9", "transcript_path": "/t.jsonl",
		"tool_input": map[string]any{"file_path": "/repo/shot.png"},
		"tool_response": map[string]any{
			"type": "image",
			"file": map[string]any{"base64": shot, "type": "image/png", "originalSize": 123},
			"text": whole,
		},
	})
	var orig struct {
		R json.RawMessage `json:"tool_response"`
	}
	_ = json.Unmarshal(body, &orig)
	ev, _, err := Normalize(body, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if ev.ToolBytes != int64(len(orig.R)) {
		t.Fatalf("ToolBytes = %d, want the original %d", ev.ToolBytes, len(orig.R))
	}
	if len(ev.Payload) > 2*event.MaxToolField {
		t.Fatalf("payload is %d bytes", len(ev.Payload))
	}
	var p struct {
		Cwd       string `json:"cwd"`
		ToolName  string `json:"tool_name"`
		ToolUseID string `json:"tool_use_id"`
		ToolInput struct {
			FilePath string `json:"file_path"`
		} `json:"tool_input"`
		ToolResponse struct {
			File struct {
				Base64       string `json:"base64"`
				OriginalSize int    `json:"originalSize"`
			} `json:"file"`
			Text string `json:"text"`
		} `json:"tool_response"`
	}
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		t.Fatalf("payload not JSON: %v", err)
	}
	if p.Cwd != "/repo" || p.ToolName != "Read" || p.ToolUseID != "toolu_9" || p.ToolInput.FilePath != "/repo/shot.png" {
		t.Fatalf("fields the screens read were lost: %+v", p)
	}
	if p.ToolResponse.File.Base64 != "[image image/png 900 KB not stored]" || p.ToolResponse.File.OriginalSize != 123 {
		t.Fatalf("image not replaced by its marker: %+v", p.ToolResponse.File)
	}
	if !strings.Contains(p.ToolResponse.Text, "…[truncated ") || !strings.HasPrefix(whole, p.ToolResponse.Text[:100]) {
		t.Fatal("long text not clipped with a marker")
	}
	if ev.Tool != "Read" || ev.Key != "post:toolu_9" {
		t.Fatalf("event: tool %q key %q", ev.Tool, ev.Key)
	}

	// A small body is stored as it came.
	small := []byte(`{"hook_event_name":"PostToolUse","session_id":"s1","tool_name":"Bash","tool_use_id":"u","tool_response":{"stdout":"a <b> & c"}}`)
	ev, _, err = Normalize(small, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if string(ev.Payload) != string(small) || ev.ToolBytes != 0 {
		t.Fatalf("small body changed: %s (tool bytes %d)", ev.Payload, ev.ToolBytes)
	}
}

// The parent's hooks fire for its subagents' tool calls too, under the
// parent's session id. A payload that names no agent_id but whose transcript
// is a subagent's file is that subagent's call, not the parent's.
func TestNormalizeReadsTheSubagentFromItsTranscriptPath(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := []struct{ path, want string }{
		{"/home/u/.claude/projects/-home-u-proj/sess-abc.jsonl", ""},
		{"/home/u/.claude/projects/-home-u-proj/sess-abc/subagents/agent-a1b2c3.jsonl", "a1b2c3"},
		{"/home/u/.claude/projects/-home-u-proj/sess-abc/subagents/workflows/wf_1/agent-d4e5.jsonl", "d4e5"},
		{`C:\Users\u\.claude\projects\C--proj\sess-abc\subagents\agent-f6.jsonl`, "f6"},
		{"/home/u/.claude/projects/-home-u-proj/sess-abc/subagents/notes.txt", ""},
		{"", ""},
	}
	for _, c := range cases {
		raw, _ := json.Marshal(map[string]any{
			"session_id": "sess-abc", "hook_event_name": "PreToolUse", "tool_name": "Edit",
			"tool_use_id": "toolu_9", "transcript_path": c.path, "cwd": "/home/u/proj",
			"tool_input": map[string]string{"file_path": "/home/u/proj/a.go"},
		})
		ev, _, err := Normalize(raw, now)
		if err != nil {
			t.Fatalf("%s: %v", c.path, err)
		}
		if ev.AgentID != c.want || ev.Subagent() != (c.want != "") {
			t.Errorf("%q: agent %q subagent %v, want %q", c.path, ev.AgentID, ev.Subagent(), c.want)
		}
	}
	// An agent_id in the payload wins over the path.
	raw, _ := json.Marshal(map[string]any{
		"session_id": "sess-abc", "hook_event_name": "PreToolUse", "tool_name": "Edit", "agent_id": "named",
		"transcript_path": "/p/sess-abc/subagents/agent-other.jsonl",
	})
	if ev, _, err := Normalize(raw, now); err != nil || ev.AgentID != "named" {
		t.Fatalf("agent_id lost: %+v %v", ev, err)
	}
}

// The effort a main-thread hook names becomes the session's when it is a
// level Claude Code is known to send; anything else, or a subagent's hook,
// says nothing.
func TestNormalizeTakesAKnownEffortFromTheMainThread(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := []struct{ level, agent, want string }{
		{"high", "", "high"},
		{"xhigh", "", "xhigh"},
		{"max", "", "max"},
		{"medium", "a1", ""},
		{"ultra", "", ""},
		{"HIGH", "", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		m := map[string]any{"session_id": "s", "hook_event_name": "UserPromptSubmit", "prompt_id": "p", "effort": map[string]string{"level": c.level}}
		if c.agent != "" {
			m["agent_id"] = c.agent
		}
		raw, _ := json.Marshal(m)
		_, info, err := Normalize(raw, now)
		if err != nil || info.Effort != c.want {
			t.Errorf("level %q agent %q: effort %q, %v; want %q", c.level, c.agent, info.Effort, err, c.want)
		}
	}
	// An effort of another shape is an unknown effort, not a lost event.
	ev, info, err := Normalize([]byte(`{"session_id":"s","hook_event_name":"Stop","effort":"high"}`), now)
	if err != nil || ev == nil || info.Effort != "" {
		t.Fatalf("non-object effort: %+v %q %v", ev, info.Effort, err)
	}
}

// A main-thread prompt is answered with what Recall returns (ADR-111), and
// recorded and seen by AfterMain exactly as without it; a prompt Recall has
// nothing for is the usual 204, and a subagent's is never asked.
func TestPromptRecallReply(t *testing.T) {
	h, st := newHandler(t)
	reply := []byte(`{"hookSpecificOutput":{"hookEventName":"UserPromptSubmit","additionalContext":"x"}}`)
	var asked []string
	h.Recall = func(_ context.Context, p Payload) []byte {
		asked = append(asked, p.Prompt)
		if strings.Contains(p.Prompt, "VoxDei") {
			return reply
		}
		return nil
	}
	var after int
	h.AfterMain = func(ev *event.Event, _ bool) {
		if ev.Kind == event.KindTurnUser {
			after++
		}
	}
	body := []byte(`{"session_id":"s-r","prompt_id":"p1","hook_event_name":"UserPromptSubmit","prompt":"what is VoxDei","cwd":"/home/u/caprock"}`)
	rr := post(h, "secret", body)
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "application/json" || !bytes.Equal(rr.Body.Bytes(), reply) {
		t.Fatalf("recall reply: %d %s", rr.Code, rr.Body.String())
	}
	if rr := post(h, "secret", []byte(`{"session_id":"s-r","prompt_id":"p2","hook_event_name":"UserPromptSubmit","prompt":"hello"}`)); rr.Code != http.StatusNoContent {
		t.Fatalf("no recall: %d", rr.Code)
	}
	if rr := post(h, "secret", []byte(`{"session_id":"s-r","prompt_id":"p3","agent_id":"a1","hook_event_name":"UserPromptSubmit","prompt":"VoxDei"}`)); rr.Code != http.StatusNoContent {
		t.Fatalf("a subagent's prompt was answered: %d", rr.Code)
	}
	if len(asked) != 2 || after != 2 {
		t.Errorf("asked %q, AfterMain saw %d prompts", asked, after)
	}
	evs, err := store.ListEvents(context.Background(), st.DB(), "s-r", 0, 0)
	if err != nil || len(evs) != 3 {
		t.Fatalf("stored %d events, %v", len(evs), err)
	}
}

// A tool call is answered with what Tool returns (ADR-123) — main thread or
// subagent, Tool is told which — and stored as without it; nothing to say
// is the usual 204.
func TestToolReply(t *testing.T) {
	h, st := newHandler(t)
	reply := []byte(`{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"from a neighbour"}}`)
	var seen []string
	h.Tool = func(_ context.Context, p Payload, agentID string) []byte {
		seen = append(seen, p.HookEventName+"/"+agentID)
		if p.HookEventName == "PostToolUse" && agentID == "" {
			return reply
		}
		return nil
	}
	rr := post(h, "secret", []byte(`{"session_id":"s-t","hook_event_name":"PostToolUse","tool_name":"Bash","tool_use_id":"u1","tool_input":{}}`))
	if rr.Code != http.StatusOK || !bytes.Equal(rr.Body.Bytes(), reply) {
		t.Fatalf("tool reply: %d %s", rr.Code, rr.Body.String())
	}
	if rr := post(h, "secret", []byte(`{"session_id":"s-t","hook_event_name":"PreToolUse","tool_name":"Bash","tool_use_id":"u2","tool_input":{}}`)); rr.Code != http.StatusNoContent {
		t.Fatalf("nothing to say: %d", rr.Code)
	}
	if rr := post(h, "secret", []byte(`{"session_id":"s-t","agent_id":"a1","hook_event_name":"PostToolUse","tool_name":"Bash","tool_use_id":"u3","tool_input":{}}`)); rr.Code != http.StatusNoContent {
		t.Fatalf("subagent: %d", rr.Code)
	}
	if strings.Join(seen, ",") != "PostToolUse/,PreToolUse/,PostToolUse/a1" {
		t.Errorf("Tool saw %v", seen)
	}
	evs, err := store.ListEvents(context.Background(), st.DB(), "s-t", 0, 0)
	if err != nil || len(evs) != 3 {
		t.Fatalf("stored %d events, %v", len(evs), err)
	}
}
