// Package event defines the single normalized event type that every part of
// Caprock consumes — the UI, stats, the loop detector, the orchestrator, and any
// future avatar skin. See .ai/02-architecture.md § Event model.
package event

import (
	"bytes"
	"encoding/json"
	"time"
)

// MaxAssistantText caps the assistant prose kept per turn, in runes. See
// ingest.MaxAssistantText, which is this value.
const MaxAssistantText = 16000

// Kind is the normalized event kind. Unknown kinds must be tolerated by every
// consumer (logged and ignored, never fatal).
type Kind string

const (
	KindToolPre       Kind = "tool.pre"
	KindToolPost      Kind = "tool.post"
	KindTurnUser      Kind = "turn.user"
	KindTurnAssistant Kind = "turn.assistant"
	KindAgentStop     Kind = "agent.stop"
	KindAgentSpawn    Kind = "agent.spawn"
	// KindSessionEnd is emitted for SessionEnd hooks — the user left the
	// session. It does not by itself end one: the hook also fires on /clear and
	// on Escape, so treating it as the end buried sessions their owner was
	// still working in. What ends a session is its process exiting; see
	// hookd.endsTheSession and ADR-028.
	KindSessionEnd        Kind = "session.end"
	KindMailSent          Kind = "mail.sent"
	KindMailDelivered     Kind = "mail.delivered"
	KindTaskCreated       Kind = "task.created"
	KindTaskDone          Kind = "task.done"
	KindApprovalRequested Kind = "approval.requested"
	KindCostTick          Kind = "cost.tick"
	// KindThrottle is emitted for StopFailure hooks (rate_limit / overloaded /
	// billing) — the honest throttle signal for the limit forecast.
	KindThrottle Kind = "throttle"

	// KindContextCompact is emitted for PreCompact hooks (context is about to be
	// summarized). Not in the spec's original list; consumers may ignore it.
	KindContextCompact Kind = "context.compact"

	// KindContextCompacted is a compaction that finished: the transcript's
	// `system` line with subtype `compact_boundary`. Its payload carries
	// what Claude Code measured — `pre_tokens` (the context before),
	// `trigger` ("auto" or "manual"), `duration_ms` — and the context after
	// is the next main-thread turn's prompt (store.Compactions). Distinct
	// from context.compact, which is the PreCompact hook: that one says a
	// compaction is starting, this one that it is done, and narrating the
	// boundary as "compacting context" would describe something already over.
	KindContextCompacted Kind = "context.compacted"

	// KindContextClear is emitted for a `SessionEnd` whose reason is `clear` —
	// the user ran /clear. It is a context reset like a compact, and like a
	// compact it does not end the session, but it is not the same event and
	// must not borrow the other's name: a compact summarizes the context and
	// keeps its substance, while /clear discards it outright. Folding the two
	// together made the dashboard narrate "compacting context" at a session
	// whose owner had just cleared it — a claim about what Claude was doing
	// that was never true.
	KindContextClear Kind = "context.clear"

	// KindSessionContinue is a `SessionEnd` hook whose reason leaves the
	// session running — `prompt_input_exit` (Escape at the prompt) or `other`.
	// The fact is worth keeping on the timeline, but it may not be stored as
	// session.end, which rollup treats as "retire this session", nor as a
	// context event, since neither reason touches the context.
	KindSessionContinue Kind = "session.continue"

	// KindPermissionPrompt is Claude Code's `PermissionRequest` hook: the
	// session is showing a permission dialog and nothing moves until somebody
	// answers it. Distinct from approval.requested, which is the orchestrator's
	// own approval queue.
	KindPermissionPrompt Kind = "permission.prompt"

	// KindContextOverhead is an estimate of what an agent sent beyond the
	// conversation on a session's first measured request: its system prompt,
	// tool definitions, rules and context it attached itself. Written once per
	// Cursor chat (ADR-095, .ai/25-cursor.md § Overhead); its payload carries
	// request_tokens, visible_tokens, typed_tokens, overhead_tokens, clean and
	// method. No tokens or cost of its own, so no total counts it.
	KindContextOverhead Kind = "context.overhead"
)

// Source says which data plane produced the event.
type Source string

const (
	SourceHook       Source = "hook"
	SourceTranscript Source = "transcript"
	// SourceOpenCode marks events imported from OpenCode's own database. They
	// arrive already priced by OpenCode, so the pricing table is not applied to
	// them; the source is what tells the reader which arithmetic produced a
	// figure.
	SourceOpenCode Source = "opencode"
	// SourceGemini marks calls Caprock made to Google's Gemini on the user's
	// own key. Unlike OpenCode these are priced by our own table, because the
	// figures come from the response's usageMetadata and there is no vendor
	// cost to carry — Google reports per project, not per call (ADR-023).
	SourceGemini Source = "gemini"
	// SourceCodex marks events read from OpenAI Codex's rollout transcripts.
	// Like Gemini and unlike OpenCode they are priced by our own table: Codex
	// reports token counts but never a cost of its own, which is why the
	// pricing table had to grow OpenAI rows to support it.
	SourceCodex Source = "codex"
	// SourceDeepseek marks events read from DeepSeek Harness (DSH) session
	// transcripts. Like Codex they are priced by our own table: DSH reports
	// token counts but never a cost of its own.
	SourceDeepseek Source = "deepseek"
	// SourceAntigravity marks events read from Google Antigravity's session
	// transcripts. Priced by our own table when a record names its model and
	// tokens; most name neither, and those turns have no tokens and no cost.
	SourceAntigravity Source = "antigravity"
	// SourceHermes marks events read from Hermes Agent's state database.
	// Like OpenCode they carry the agent's own cost — Hermes prices every
	// call itself and records whether the figure is the provider's or its
	// estimate — so the pricing table is never applied to them (ADR-069).
	SourceHermes Source = "hermes"
	// SourceCursor marks events read from Cursor: the editor's chat database
	// and the hook events of its editor and its `cursor-agent` CLI. Cost is
	// Cursor's own figure where Cursor recorded one, and none otherwise; the
	// pricing table is never applied to them (ADR-095).
	SourceCursor Source = "cursor"
	// SourceImport marks the messages of a conversation the user imported
	// from a Claude.ai or ChatGPT export (ADR-074). They carry no tokens and
	// no cost, and are stored `internal` so no aggregate counts them.
	SourceImport Source = "import"
)

// TokenDelta carries per-turn token usage (turn.assistant only).
type TokenDelta struct {
	In         int64 `json:"in"`
	Out        int64 `json:"out"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
	// CacheWrite1h is the subset of CacheWrite billed at the 1h-TTL rate, when the
	// transcript reports the split. Zero when unknown.
	CacheWrite1h int64 `json:"cache_write_1h,omitempty"`
}

// Total returns all tokens that entered or left the model for this turn.
func (t TokenDelta) Total() int64 { return t.In + t.Out + t.CacheRead + t.CacheWrite }

// Event is the normalized event. ID is assigned by the store (SQLite rowid).
type Event struct {
	ID        int64           `json:"id"`
	Ts        time.Time       `json:"ts"`
	AgentID   string          `json:"agent_id,omitempty"` // harness agent id (Phase 2)
	SessionID string          `json:"session_id"`
	Source    Source          `json:"source"`
	Kind      Kind            `json:"kind"`
	Tool      string          `json:"tool,omitempty"` // for tool.* (Bash, Edit, Read, mcp__…)
	Payload   json.RawMessage `json:"payload"`
	Tokens    *TokenDelta     `json:"tokens,omitempty"`   // for turn.assistant
	CostUSD   *float64        `json:"cost_usd,omitempty"` // for turn.assistant, once priced
	Model     string          `json:"model,omitempty"`    // for turn.assistant
	// Dedupe key: hook payloads carry tool_use_id / prompt_id; transcript lines
	// carry uuid. Same key + same session ⇒ same logical event.
	Key string `json:"key,omitempty"`
	// MsgID is the assistant message this event belongs to. On turn.assistant it
	// is the message whose usage is billed; on tool.pre it is the message whose
	// content block asked for the tool. Equal ids therefore mean "this tool call
	// was paid for by that turn" — the linkage per-directory attribution needs.
	//
	// Empty when unknown, which is the honest answer rather than a guess: the
	// hook plane never sees a message id (the PreToolUse payload does not carry
	// one), so tool calls captured by hooks before the transcript caught up are
	// unlinkable and are reported as such instead of being attributed.
	MsgID string `json:"msg_id,omitempty"`
	// TouchDir is the directory this tool call touched, resolved at ingest from
	// the tool's own input. Empty when the tool named no path.
	TouchDir string `json:"touch_dir,omitempty"`
	// ToolBytes is, on tool.post, the size of the tool_response as the tool
	// handed it back, before CapToolField bounded the stored copy. The store
	// writes it to events.tool_bytes; zero means "measure the stored
	// payload", which is the same number for a response that was not capped.
	ToolBytes int64 `json:"-"`
}

// Subagent reports whether the event belongs to a subagent working inside the
// session rather than to the session's main thread: a Claude Code sidechain, a
// Codex subagent filed under its parent, a hook fired inside a subagent. Two
// marks say so and either is enough: an agent id (hooks, transcripts and Codex
// set one on a subagent's events) or `sidechain: true` in the payload, the key
// every source with subagents writes.
//
// The SQL twin is store.MainThreadWhere; the two must agree.
func (e Event) Subagent() bool {
	if e.AgentID != "" {
		return true
	}
	if !bytes.Contains(e.Payload, []byte(`"sidechain"`)) {
		return false
	}
	var p struct {
		Sidechain bool `json:"sidechain"`
	}
	return json.Unmarshal(e.Payload, &p) == nil && p.Sidechain
}
