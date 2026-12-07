// Package hookd receives Claude Code hook payloads from the caprock-hook shim on
// POST /v1/hook, normalizes them into events, and hands them to the recorder.
// Unknown events and fields are logged and ignored, never fatal.
package hookd

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
)

// MaxBody bounds a hook payload. tool_response can be large; 4 MiB is generous.
const MaxBody = 4 << 20

// Payload is the subset of hook JSON that hookd reads. The body is stored as
// the event payload with only its tool_input and tool_response bounded
// (capBody), so nothing here limits what the UI can show.
type Payload struct {
	SessionID      string          `json:"session_id"`
	PromptID       string          `json:"prompt_id"`
	TranscriptPath string          `json:"transcript_path"`
	Cwd            string          `json:"cwd"`
	HookEventName  string          `json:"hook_event_name"`
	PermissionMode string          `json:"permission_mode"`
	Effort         json.RawMessage `json:"effort"` // {level}; read by effortOf
	AgentID        string          `json:"agent_id"`
	AgentType      string          `json:"agent_type"`
	ToolName       string          `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
	ToolUseID      string          `json:"tool_use_id"`
	Prompt         string          `json:"prompt"`
	StopReason     string          `json:"stop_reason"`
	Source         string          `json:"source"`  // SessionStart
	Model          string          `json:"model"`   // SessionStart (optional)
	Trigger        string          `json:"trigger"` // PreCompact
	Reason         string          `json:"reason"`  // SessionEnd
	Error          string          `json:"error"`   // StopFailure / PostToolUseFailure
	// PermissionSuggestions is what PermissionRequest's "don't ask again"
	// option would add, verbatim.
	PermissionSuggestions json.RawMessage `json:"permission_suggestions"`
}

// effortOf is the level a hook payload's `effort` object, `{level}`, names.
// It is decoded apart from the rest of the payload so an effort of another
// shape is only an unknown effort, never a hook event lost.
func effortOf(raw json.RawMessage) string {
	var e struct {
		Level string `json:"level"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &e) != nil {
		return ""
	}
	return e.Level
}

// permissionRequest is the hook Claude Code fires when it draws a permission
// dialog. Observe is told so an owned session's buttons can be drawn
// (ADR-035), and it is stored as permission.prompt for every session, so Now
// says "waiting for approval" and the phone can be told (ADR-036).
const permissionRequest = "PermissionRequest"

// endsTheSession reports whether a SessionEnd reason means the session is over.
//
// SessionEnd does not only mean "the user left". Observed on a real machine:
// `clear` (the user ran /clear — same session, fresh context) and
// `prompt_input_exit` (Escape at the prompt), alongside `exit` and `other`.
// Treating all of them as the end retired sessions people were still working
// in: one here had been running for six days when a /clear closed it.
//
// The reasons known to continue are named, plus `other` — which is not a
// statement that the session ended, and is too thin to retire someone's work
// on. Everything else ends it. The idle sweep is the backstop in both
// directions, and the two errors are not symmetric: a session wrongly left
// open closes itself within the hour, while one wrongly closed vanishes from
// the dashboard with its owner still typing into it. A real exit is also
// caught by the process exiting, which records the code and ends the session
// through a path that does not depend on this reason at all.
func endsTheSession(reason string) bool {
	switch reason {
	case "clear", "prompt_input_exit", "other":
		return false
	default:
		return true
	}
}

// subagentOf is the agent id a hook fired inside a subagent names through its
// transcript path, `<session-id>/subagents/agent-<id>.jsonl` (deeper under
// `subagents/` for a workflow's agents), or "" for the main thread's.
//
// The parent's hooks fire for its subagents' tool calls too, under the
// parent's session id; a payload without agent_id would otherwise read as
// the parent's own call, and three subagents fixing one import raised a loop
// alert on a parent that made one edit (loop.Detector counts per thread).
func subagentOf(transcript string) string {
	t := strings.ReplaceAll(transcript, "\\", "/")
	if !strings.Contains(t, "/subagents/") {
		return ""
	}
	base := t[strings.LastIndex(t, "/")+1:]
	if !strings.HasPrefix(base, "agent-") || !strings.HasSuffix(base, ".jsonl") {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(base, "agent-"), ".jsonl")
}

// EffortLevel is level when it is one of the reasoning efforts Claude Code
// names in a hook payload's `effort.level` — "low", "medium", "high",
// "xhigh", "max" (its /effort levels; "medium" and "high" are the ones
// observed on a real machine) — and "" for anything else. Only a known word
// is stored and shown: the field is Claude Code's, and a value it starts
// sending tomorrow is not ours to print until it is named here.
func EffortLevel(level string) string {
	switch level {
	case "low", "medium", "high", "xhigh", "max":
		return level
	}
	return ""
}

// RecordTimeout bounds one hook event's write. Far longer than the shim waits
// on purpose: the shim's second is about not delaying Claude Code, and has
// nothing to do with how long the event may take to reach the database.
const RecordTimeout = 30 * time.Second

// ErrUnknownEvent marks hook_event_name values hookd does not consume.
var ErrUnknownEvent = errors.New("unknown hook event")

// ErrNoSession marks payloads without a session_id — nothing to attach them to.
var ErrNoSession = errors.New("hook payload without session_id")

// Normalize converts a raw hook payload into an Event plus what it reveals about
// the session. The event's Payload is the body with its tool fields bounded
// by event.CapToolField — the rule the transcript parser applies — and every
// other field as it came.
func Normalize(raw []byte, now time.Time) (*event.Event, rollup.SessionInfo, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, rollup.SessionInfo{}, err
	}
	if p.SessionID == "" {
		return nil, rollup.SessionInfo{}, ErrNoSession
	}
	info := rollup.SessionInfo{Cwd: p.Cwd, TranscriptPath: p.TranscriptPath, Model: p.Model}
	ev := &event.Event{
		Ts:        now,
		SessionID: p.SessionID,
		Source:    event.SourceHook,
		AgentID:   p.AgentID,
	}
	if ev.AgentID == "" {
		ev.AgentID = subagentOf(p.TranscriptPath)
	}
	if ev.AgentID == "" {
		// The main thread's effort is the session's; a subagent's hook says
		// nothing about what the session itself runs at.
		info.Effort = EffortLevel(effortOf(p.Effort))
	}
	ev.Payload, ev.ToolBytes = capBody(raw)
	switch p.HookEventName {
	case "PreToolUse":
		ev.Kind, ev.Tool = event.KindToolPre, p.ToolName
		ev.Key = keyOr("pre:"+p.ToolUseID, p.ToolUseID)
	case "PostToolUse":
		ev.Kind, ev.Tool = event.KindToolPost, p.ToolName
		ev.Key = keyOr("post:"+p.ToolUseID, p.ToolUseID)
	case "UserPromptSubmit":
		ev.Kind = event.KindTurnUser
		ev.Key = keyOr("prompt:"+p.PromptID, p.PromptID)
	case "Stop":
		ev.Kind = event.KindAgentStop
	case "SubagentStop":
		ev.Kind = event.KindAgentStop
		if ev.AgentID == "" {
			ev.AgentID = "subagent"
		}
	case "SessionStart":
		ev.Kind = event.KindAgentSpawn
		// `clear` means this session is taking over a process that was already
		// running one. The session it replaces shares that pid, so the sweep —
		// which judges a session by whether its process is alive — can never
		// retire it. Say so here, where the source is known.
		info.ReplacesPID = p.Source == "clear"
	case "SessionEnd":
		// Claude Code fires this for several things, and most of them leave the
		// session running: `clear` wipes the context, `prompt_input_exit` is
		// Escape at the prompt. Treating every one as "the session is over"
		// retired sessions their owner was still working in — one here had run
		// for six days before a /clear closed it in the dashboard.
		//
		// Only an exit ends it. Anything else is recorded as an ordinary event
		// so the timeline still shows it, and the idle sweep decides the rest.
		if !endsTheSession(p.Reason) {
			// Still worth recording, and worth recording as itself. `/clear` is
			// a context reset, but it is not a compact: a compact summarizes
			// the context, `/clear` throws it away. Reusing context.compact for
			// it made the dashboard say "compacting context" at a session that
			// had just been cleared — a sentence about what Claude was doing
			// that was never true, and the one an owner reads to decide whether
			// to wait. The other continuing reasons (`prompt_input_exit`,
			// `other`) say nothing about the context at all, so they stay
			// ordinary continuation events on the timeline without claiming a
			// context event happened. They must NOT be recorded as
			// session.end: rollup retires the session on that kind, which is
			// exactly the bug this branch exists to prevent.
			if p.Reason == "clear" {
				ev.Kind = event.KindContextClear
				break
			}
			ev.Kind = event.KindSessionContinue
			break
		}
		ev.Kind = event.KindSessionEnd
	case "PreCompact":
		ev.Kind = event.KindContextCompact
	case "StopFailure":
		// A turn failed to complete — rate_limit / overloaded / billing etc. This
		// is the honest throttle signal (SPEC §8.4 / throttle_observations).
		ev.Kind = event.KindThrottle
	case permissionRequest:
		// The session is showing a permission dialog and nothing moves until
		// somebody answers it. Stored without a key: each dialog is its own.
		ev.Kind, ev.Tool = event.KindPermissionPrompt, p.ToolName
	default:
		return nil, info, ErrUnknownEvent
	}
	return ev, info, nil
}

// capBody bounds the two fields of a hook body that can be any size — the
// tool's input and what it handed back — and returns the size tool_response
// had before, for events.tool_bytes. A body that holds nothing to bound comes
// back as it is, with a zero size: the store then measures the stored copy,
// which is the same number.
//
// Before this the body was stored verbatim up to MaxBody, and the hook copy
// is the one that wins the dedup with the transcript copy: 1.1 GB of the
// owner's 2.2 GB database was hook tool results — screenshots as base64,
// whole files — that no screen reads past their first lines (2026-10-13).
func capBody(raw []byte) (json.RawMessage, int64) {
	if len(raw) <= event.MaxToolField && !bytes.Contains(raw, []byte("base64")) && !bytes.Contains(raw, []byte(`"image"`)) {
		return json.RawMessage(raw), 0
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return json.RawMessage(raw), 0
	}
	var orig int64
	changed := false
	for _, k := range []string{"tool_input", "tool_response"} {
		v, ok := m[k]
		if !ok {
			continue
		}
		c := event.CapToolField(v)
		if k == "tool_response" {
			orig = int64(len(v))
		}
		if !bytes.Equal(c, v) {
			m[k] = c
			changed = true
		}
	}
	if !changed {
		return json.RawMessage(raw), 0
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep < > & as they came, not as \u003c escapes
	if err := enc.Encode(m); err != nil {
		return json.RawMessage(raw), 0
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), orig
}

func keyOr(key, id string) string {
	if id == "" {
		return ""
	}
	return key
}

// Recorder is what hookd needs from rollup (interface for tests).
type Recorder interface {
	Record(ctx context.Context, ev *event.Event, info rollup.SessionInfo) (rollup.Result, error)
}

// Handler serves POST /v1/hook.
type Handler struct {
	Token    string
	Recorder Recorder
	Log      *slog.Logger
	Now      func() time.Time
	// OnAccepted is called after a successful record (loop detector hook-in).
	OnAccepted func(res rollup.Result)
	// Decide answers Stop events (Phase 2). nil ⇒ empty 204 reply.
	Decide func(ctx context.Context, p Payload) []byte
	// Handoff answers SessionStart: what the last session in this repository
	// left behind, returned to the one now opening. nil or empty ⇒ 204, and
	// the session starts exactly as it does today.
	Handoff func(ctx context.Context, p Payload) []byte
	// Recall answers a main-thread UserPromptSubmit: the 2nd Brain memories
	// the prompt names (ADR-111). nil or empty ⇒ 204, and the prompt goes
	// as typed. The shim waits for it on a short budget, so it must answer
	// fast or not at all.
	Recall func(ctx context.Context, p Payload) []byte
	// Tool answers PreToolUse and PostToolUse, of the main thread and of
	// subagents (agentID names one): what other sessions in the same
	// checkout need this one to know now (ADR-123). nil or empty ⇒ 204. The
	// shim waits for it on the fire-and-forget budget it always waited, so
	// it must answer fast or not at all.
	Tool func(ctx context.Context, p Payload, agentID string) []byte
	// Observe sees every payload that names a session, PermissionRequest
	// included, before it is recorded. It may write to the database — a new
	// permission prompt is stored before the hook is answered, so a crash
	// cannot lose it (ADR-035) — and must not otherwise block.
	Observe func(p Payload)
	// AfterMain sees every main-thread event once it is recorded, with
	// continued set on a Stop that the Decide reply turned back into a
	// running turn. The message queue (ADR-053) reads a turn's end from it.
	// It must not block: the shim is waiting for this answer.
	AfterMain func(ev *event.Event, continued bool)
	// Annotate may add to a main-thread event before it is recorded: the
	// message queue marks a prompt that came from Telegram (ADR-081). It
	// must not block.
	Annotate func(ev *event.Event)
	// AgentPID turns the pid the shim reported into the agent's own, past
	// the shells that ran the hook (agentpid.go). nil records it as reported.
	AgentPID func(pid int) int
}

func (h *Handler) afterMain(ev *event.Event, continued bool) {
	if h.AfterMain != nil && ev.AgentID == "" {
		h.AfterMain(ev, continued)
	}
}

// ServeHTTP implements the contract: bearer-token gated, 204 on success,
// 401 on bad token, 400 on unparsable body, 200 with a JSON body only for
// Stop decisions (Phase 2), a SessionStart handoff, a UserPromptSubmit
// recall and a tool call's neighbours' note (ADR-123). Unknown events
// return 204 (ignored, logged).
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	log := h.Log
	if log == nil {
		log = slog.Default()
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	if len(body) > MaxBody {
		http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	if h.Observe != nil {
		var p Payload
		if json.Unmarshal(body, &p) == nil && p.SessionID != "" {
			h.Observe(p)
		}
	}
	ev, info, err := Normalize(body, now)
	switch {
	case errors.Is(err, ErrUnknownEvent):
		var p Payload
		_ = json.Unmarshal(body, &p)
		log.Info("ignoring unknown hook event", "component", "hookd", "event", p.HookEventName, "session_id", p.SessionID)
		w.WriteHeader(http.StatusNoContent)
		return
	case errors.Is(err, ErrNoSession):
		log.Warn("hook payload without session_id", "component", "hookd")
		w.WriteHeader(http.StatusNoContent)
		return
	case err != nil:
		log.Warn("bad hook payload", "component", "hookd", "err", err)
		http.Error(w, "bad payload", http.StatusBadRequest)
		return
	}
	// The shim reports the pid of the process that ran it — Claude Code itself
	// on macOS and Linux, a short-lived Git Bash on Windows, which AgentPID
	// climbs past while the shim, and so that bash, still waits for this
	// answer (#1299). It is the only way the daemon can tell a quiet session
	// from a gone one without guessing from a clock, and how the MCP server
	// finds its own session, since no hook payload carries a pid. Absent or
	// unparseable is normal: an older shim does not send it, and a session
	// without one simply falls back to the staleness sweep.
	if v := r.Header.Get("X-Caprock-Ppid"); v != "" {
		if pid, err := strconv.Atoi(v); err == nil && pid > 1 {
			if h.AgentPID != nil {
				pid = h.AgentPID(pid)
			}
			info.PID = pid
		}
	}

	// Written on a context the request cannot cancel. The shim gives up after
	// a second (rule 3), and with it went r.Context(): an event still waiting
	// for the write lock was abandoned mid-insert. All 41 hook failures in the
	// owner's log were exactly that — "insert event: context canceled" —
	// events lost from the one record whose point is to have them all, with
	// nothing but a log line saying so. The write now finishes whether or not
	// anyone is still waiting for the answer, bounded so a wedged database
	// cannot pile handlers up forever.
	if h.Annotate != nil && ev.AgentID == "" {
		h.Annotate(ev)
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), RecordTimeout)
	defer cancel()
	res, err := h.Recorder.Record(wctx, ev, info)
	if err != nil {
		log.Error("record hook event", "component", "hookd", "err", err, "session_id", ev.SessionID, "kind", ev.Kind)
		http.Error(w, "store", http.StatusInternalServerError)
		return
	}
	if res.Stored && h.OnAccepted != nil {
		h.OnAccepted(res)
	}
	// A session opening in a repository someone has worked in before is handed
	// what was left there. Same channel as the Stop decision above — the shim
	// writes our reply to stdout and Claude Code reads it — so this adds a
	// payload, not a mechanism. Rule 7 is untouched: we answer a question the
	// session asked, we do not type into it.
	if ev.Kind == event.KindAgentSpawn && ev.AgentID == "" && h.Handoff != nil {
		var p Payload
		_ = json.Unmarshal(body, &p)
		if reply := h.Handoff(r.Context(), p); len(reply) > 0 {
			h.afterMain(ev, false)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(reply)
			return
		}
	}
	if ev.Kind == event.KindTurnUser && ev.AgentID == "" && h.Recall != nil {
		var p Payload
		_ = json.Unmarshal(body, &p)
		if reply := h.Recall(r.Context(), p); len(reply) > 0 {
			h.afterMain(ev, false)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(reply)
			return
		}
	}
	if (ev.Kind == event.KindToolPre || ev.Kind == event.KindToolPost) && h.Tool != nil {
		var p Payload
		_ = json.Unmarshal(body, &p)
		if reply := h.Tool(r.Context(), p, ev.AgentID); len(reply) > 0 {
			h.afterMain(ev, false)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(reply)
			return
		}
	}
	if ev.Kind == event.KindAgentStop && ev.AgentID == "" && h.Decide != nil {
		var p Payload
		_ = json.Unmarshal(body, &p)
		if reply := h.Decide(r.Context(), p); len(reply) > 0 {
			// The turn goes on: the task runner told the session to continue.
			h.afterMain(ev, true)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(reply)
			return
		}
	}
	h.afterMain(ev, false)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authorized(r *http.Request) bool {
	if h.Token == "" {
		return false
	}
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return false
	}
	got := strings.TrimSpace(auth[len(prefix):])
	return subtle.ConstantTimeCompare([]byte(got), []byte(h.Token)) == 1
}
