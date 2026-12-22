// Package ingest discovers Claude Code transcript files (~/.claude/projects/**),
// tails them, and turns their JSONL lines into normalized events. The transcript
// format is not a public contract: the parser is schema-versioned, tolerates
// unknown fields and line types, and skips malformed lines instead of failing.
// See .ai/03-contracts.md § Transcript JSONL (observed shape).
package ingest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/event"
)

// SchemaVersion is bumped whenever the parser's expectations of the transcript
// shape change. Stored with the daemon's meta so a future migration can decide
// whether historical events need re-derivation.
//
// v2 (2026-08-20): assistant text is clipped on runes rather than bytes, at a
// much higher limit. Rows written by v1 may be short and may end in U+FFFD.
//
// v3 (2026-09-29): `ai-title` lines are read into sessions.title. Rows from
// earlier versions are filled once by BackfillTitles.
//
// v4 (2026-10-04): the prose on a response's later lines is folded into its
// turn (store.MergeAssistantText). Turns stored earlier without their text are
// filled once by RepairEmptyAssistantText.
//
// v5 (2026-10-27): `system` / `compact_boundary` lines are read as
// context.compacted events. Boundaries in transcripts read earlier are added
// once by BackfillCompactions.
//
// v6 (2026-12-01): an `attachment` line holding a queued_command prompt — a
// message Claude Code took into the running turn, with no user line — is a
// main-thread turn.user (`queued: true`). Transcripts read earlier are not
// read again for it: the chat's history before the change keeps no such
// prompt.
const SchemaVersion = 6

// Line is the subset of a transcript line the parser understands.
type Line struct {
	Type        string `json:"type"`
	UUID        string `json:"uuid"`
	ParentUUID  string `json:"parentUuid"`
	SessionID   string `json:"sessionId"`
	PromptID    string `json:"promptId"`
	Cwd         string `json:"cwd"`
	Timestamp   string `json:"timestamp"`
	Version     string `json:"version"`
	GitBranch   string `json:"gitBranch"`
	IsSidechain bool   `json:"isSidechain"`
	AITitle     string `json:"aiTitle"` // type "ai-title": Claude Code's own name for the session
	AgentID     string `json:"agentId"`
	Subtype     string `json:"subtype"`
	// IsCompactSummary marks the user message Claude Code puts in the context
	// after a compact_boundary: the summary, whose parentUuid is the
	// boundary's uuid. Its length is the compaction's output estimate
	// (store.SetCompactionSummary).
	IsCompactSummary bool  `json:"isCompactSummary"`
	DurationMs       int64 `json:"durationMs"`
	// CompactMetadata is on a `system` / `compact_boundary` line: what the
	// context held before the compaction, and what started it.
	CompactMetadata *struct {
		Trigger   string `json:"trigger"`
		PreTokens int64  `json:"preTokens"`
		// PostTokens is the context after, when Claude Code says
		// (2.1.x since late October 2026); older versions leave it out.
		PostTokens int64 `json:"postTokens"`
		DurationMs int64 `json:"durationMs"`
	} `json:"compactMetadata"`
	// Attachment is on a line of type "attachment". The one read is a
	// message the person typed while a turn ran that Claude Code took into
	// that turn ({type: "queued_command", commandMode: "prompt"}): it writes
	// no user line for it, so this is its only record (queuedPrompt).
	Attachment *struct {
		Type        string          `json:"type"`
		Prompt      json.RawMessage `json:"prompt"`
		CommandMode string          `json:"commandMode"`
		IsMeta      bool            `json:"isMeta"`
		SourceUUID  string          `json:"source_uuid"`
		Origin      *struct {
			Kind string `json:"kind"`
		} `json:"origin"`
	} `json:"attachment"`
	Message *struct {
		Role    string          `json:"role"`
		Model   string          `json:"model"`
		ID      string          `json:"id"`
		Content json.RawMessage `json:"content"`
		// StopReason is the API's: end_turn on a response that ended the
		// turn, tool_use on one that called a tool (empty on older lines).
		StopReason string `json:"stop_reason"`
		Usage      *struct {
			InputTokens              int64 `json:"input_tokens"`
			OutputTokens             int64 `json:"output_tokens"`
			CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
			CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
			CacheCreation            *struct {
				Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
				Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
}

// TypeAITitle is the line Claude Code writes to name a session — the name its
// own /resume picker shows. It repeats through the transcript and carries no
// event; the tailer stores it as the session's title.
const TypeAITitle = "ai-title"

// ErrSkip marks lines that carry nothing we consume (meta lines, blank lines).
var ErrSkip = errors.New("skip line")

// ErrMalformed marks lines that are not valid JSON objects.
var ErrMalformed = errors.New("malformed line")

// ParseLine decodes one JSONL line. Unknown fields are ignored by encoding/json.
func ParseLine(raw []byte) (*Line, error) {
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if len(raw) == 0 {
		return nil, ErrSkip
	}
	if raw[0] != '{' {
		return nil, ErrMalformed
	}
	var l Line
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, ErrMalformed
	}
	switch l.Type {
	case "user", "assistant", "system", TypeAITitle:
		if l.SessionID == "" {
			return nil, ErrSkip
		}
		return &l, nil
	case TypeAttachment:
		if l.SessionID == "" {
			return nil, ErrSkip
		}
		if _, ok := l.queuedPrompt(); !ok {
			return nil, ErrSkip
		}
		return &l, nil
	default:
		return nil, ErrSkip
	}
}

// TypeAttachment is the line Claude Code writes for what it adds to a turn
// besides the person's prompt; only a queued prompt is read (queuedPrompt).
const TypeAttachment = "attachment"

// queuedPrompt is the text of a message the person typed while a turn ran
// that Claude Code took into that turn: an attachment {type:
// "queued_command", commandMode: "prompt"} (2.1.x), not meta, from the person
// (no origin, or "human") — not a task notification, a plugin's note, a
// forwarded intent or a peer's message, which ride the same attachment.
// Claude Code writes no user line for it and may run no UserPromptSubmit
// hook, so without it the chat never showed the message (2026-12-01).
func (l *Line) queuedPrompt() (string, bool) {
	a := l.Attachment
	if l.Type != TypeAttachment || a == nil || a.Type != "queued_command" || a.IsMeta {
		return "", false
	}
	if a.CommandMode != "" && a.CommandMode != "prompt" {
		return "", false
	}
	if a.Origin != nil && a.Origin.Kind != "" && a.Origin.Kind != "human" {
		return "", false
	}
	var text string
	if err := json.Unmarshal(a.Prompt, &text); err != nil {
		// Text with images is a list of content blocks.
		var blocks []contentBlock
		if json.Unmarshal(a.Prompt, &blocks) != nil {
			return "", false
		}
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" && b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		text = strings.Join(parts, "\n")
	}
	if strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

// Ts parses the RFC 3339 timestamp; falls back to `fallback` when absent/invalid.
func (l *Line) Ts(fallback time.Time) time.Time {
	if l.Timestamp == "" {
		return fallback
	}
	t, err := time.Parse(time.RFC3339Nano, l.Timestamp)
	if err != nil || !plausibleTs(t) {
		return fallback
	}
	return t
}

// nonNegative clamps a token count that cannot be real.
func nonNegative(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

// plausibleTs rejects a timestamp that cannot describe a real session. This is
// not pedantry: a year-9999 stamp shifts past year 10000 in any positive UTC
// offset, and time.Time refuses to marshal that — which aborts the encoding of
// the WHOLE array it appears in, so one such event made every session
// invisible. The event persists, so the damage outlived restarts.
func plausibleTs(t time.Time) bool {
	// Claude Code did not exist before 2023, and a stamp more than a day ahead
	// is a clock problem rather than a fact.
	const minYear = 2023
	if t.Year() < minYear {
		return false
	}
	return t.Before(time.Now().AddDate(0, 0, 1))
}

// contentBlock is one element of message.content when it is an array.
type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`          // tool_use
	Name      string          `json:"name"`        // tool_use
	Input     json.RawMessage `json:"input"`       // tool_use
	ToolUseID string          `json:"tool_use_id"` // tool_result
	Content   json.RawMessage `json:"content"`     // tool_result
	IsError   bool            `json:"is_error"`
}

func (l *Line) blocks() []contentBlock {
	if l.Message == nil || len(l.Message.Content) == 0 {
		return nil
	}
	var arr []contentBlock
	if err := json.Unmarshal(l.Message.Content, &arr); err != nil {
		return nil
	}
	return arr
}

// promptText returns the user's typed prompt when the message content is a plain
// string (as opposed to tool_result blocks).
func (l *Line) promptText() (string, bool) {
	if l.Message == nil || len(l.Message.Content) == 0 {
		return "", false
	}
	var s string
	if err := json.Unmarshal(l.Message.Content, &s); err == nil {
		return s, true
	}
	// Some clients send [{type:"text",text:"…"}] for prompts.
	var text []string
	for _, b := range l.blocks() {
		if b.Type == "text" && b.Text != "" {
			text = append(text, b.Text)
		} else if b.Type == "tool_result" {
			return "", false
		}
	}
	if len(text) > 0 {
		return strings.Join(text, "\n"), true
	}
	return "", false
}

// Events converts a parsed line into zero or more normalized events. Keys are
// chosen to collide with the hook shim's keys for the same logical event
// ("pre:<tool_use_id>", "post:<tool_use_id>", "prompt:<prompt_id>"), so whichever
// plane arrives first wins and the other dedupes in the store.
func (l *Line) Events(fallbackTs time.Time) []event.Event {
	ts := l.Ts(fallbackTs)
	var out []event.Event
	base := func(kind event.Kind) event.Event {
		return event.Event{Ts: ts, SessionID: l.SessionID, Source: event.SourceTranscript, Kind: kind, AgentID: l.AgentID}
	}
	switch l.Type {
	case "assistant":
		if l.Message == nil {
			return nil
		}
		if l.Message.Model == "<synthetic>" {
			// Claude Code writes synthetic assistant lines (e.g. error notices) with
			// no real usage; they are not turns and must not skew the model mix.
			return nil
		}
		ev := base(event.KindTurnAssistant)
		ev.Model = l.Message.Model
		// One API response is written as several assistant lines (thinking / text /
		// tool_use blocks), each repeating the same usage object. Keying on the
		// message id makes the store count usage exactly once per response.
		ev.Key = "msg:" + l.Message.ID
		if l.Message.ID == "" {
			ev.Key = "turn:" + l.UUID
		}
		// The turn side of the tool→turn linkage. Stored as a column because
		// the join that charges a directory runs on a polled endpoint.
		ev.MsgID = l.Message.ID
		if u := l.Message.Usage; u != nil {
			// A negative count cannot describe usage, and a corrupted transcript
			// would otherwise surface it verbatim in the dashboard's totals —
			// rule 6 forbids publishing a number we know to be impossible.
			td := &event.TokenDelta{In: nonNegative(u.InputTokens), Out: nonNegative(u.OutputTokens),
				CacheRead: nonNegative(u.CacheReadInputTokens), CacheWrite: nonNegative(u.CacheCreationInputTokens)}
			if u.CacheCreation != nil {
				// The 1h write is part of cache_creation_input_tokens, never
				// extra. Claude Code zeroes the scalars of a message it copies
				// past a compaction and leaves this breakdown in place, so the
				// copy read as 301 tokens written with none written in total —
				// and the 1h figure was priced on its own. Bounded by the total.
				td.CacheWrite1h = min(nonNegative(u.CacheCreation.Ephemeral1h), td.CacheWrite)
			}
			ev.Tokens = td
		}
		ev.Payload = assistantPayload(l)
		out = append(out, ev)
		for _, b := range l.blocks() {
			if b.Type != "tool_use" || b.ID == "" {
				continue
			}
			tp := base(event.KindToolPre)
			tp.Tool = b.Name
			tp.Key = "pre:" + b.ID
			// message_id links this tool call to the turn whose cost paid for
			// it. It is EXACT, not a heuristic: the tool_use block and the
			// usage that is billed for it are content blocks of the same
			// assistant message, so they carry the same id by construction.
			//
			// It has to be written here because nothing downstream can
			// reconstruct it. One API response is written as SEVERAL assistant
			// lines (thinking / text / tool_use), each repeating the same
			// usage; the store keys turns on `msg:<id>` and so keeps only the
			// FIRST. The tool_use blocks arrive on a later line whose turn row
			// was deduped away, which puts the tool rows AFTER the next
			// distinct turn's row. Ordering by id therefore attributes a tool
			// to the following turn: measured against transcript ground truth
			// on the owner's database, nearest-preceding-turn recovers the true
			// message id for only 1981 of 5115 tool calls (38.7%). That is a
			// systematic one-turn shift, not noise, so read-time reconstruction
			// is not an option.
			tp.MsgID = l.Message.ID
			tp.Payload = mustJSON(map[string]any{
				"hook_event_name": "PreToolUse", "session_id": l.SessionID, "cwd": l.Cwd,
				"tool_name": b.Name, "tool_input": capRawObj(b.Input), "tool_use_id": b.ID,
				"message_id": l.Message.ID, "_from": "transcript",
			})
			out = append(out, tp)
		}
	case "user":
		if text, ok := l.promptText(); ok {
			ev := base(event.KindTurnUser)
			if l.PromptID != "" {
				ev.Key = "prompt:" + l.PromptID
			} else if l.UUID != "" {
				ev.Key = "user:" + l.UUID
			}
			ev.Payload = mustJSON(map[string]any{
				"hook_event_name": "UserPromptSubmit", "session_id": l.SessionID, "cwd": l.Cwd,
				"prompt": text, "prompt_id": l.PromptID, "_from": "transcript",
			})
			out = append(out, ev)
		}
		for _, b := range l.blocks() {
			if b.Type != "tool_result" || b.ToolUseID == "" {
				continue
			}
			tp := base(event.KindToolPost)
			tp.Key = "post:" + b.ToolUseID
			tp.Payload = mustJSON(map[string]any{
				"hook_event_name": "PostToolUse", "session_id": l.SessionID, "cwd": l.Cwd,
				"tool_use_id": b.ToolUseID, "tool_response": capRaw(b.Content), "is_error": b.IsError,
				"_from": "transcript",
			})
			// The size the tool handed back, not the size stored.
			tp.ToolBytes = int64(len(b.Content))
			out = append(out, tp)
		}
	case TypeAttachment:
		// A message taken into the running turn: the person's prompt, as
		// the chat shows it, marked `queued` (03-contracts.md § Events).
		text, ok := l.queuedPrompt()
		if !ok {
			return nil
		}
		ev := base(event.KindTurnUser)
		ev.Key = "queued:" + cmp.Or(l.Attachment.SourceUUID, l.UUID)
		if ev.Key == "queued:" {
			ev.Key = ""
		}
		ev.Payload = mustJSON(map[string]any{
			"hook_event_name": "UserPromptSubmit", "session_id": l.SessionID, "cwd": l.Cwd,
			"prompt": text, "queued": true, "_from": "transcript",
		})
		out = append(out, ev)
	case "system":
		// turn_duration etc. are informational; only a compaction boundary
		// is normalized.
		if ev, ok := l.compactedEvent(base); ok {
			out = append(out, ev)
		}
	}
	return out
}

// SubtypeCompactBoundary is the `system` line Claude Code writes where a
// compaction replaced the conversation with its summary.
const SubtypeCompactBoundary = "compact_boundary"

// compactedEvent is a compact_boundary line as a context.compacted event:
// keyed on the line's uuid so a re-read or the backfill stores it once.
func (l *Line) compactedEvent(base func(event.Kind) event.Event) (event.Event, bool) {
	if l.Type != "system" || l.Subtype != SubtypeCompactBoundary || l.CompactMetadata == nil || l.UUID == "" {
		return event.Event{}, false
	}
	m := l.CompactMetadata
	ev := base(event.KindContextCompacted)
	ev.Key = "compact:" + l.UUID
	p := map[string]any{
		"trigger": m.Trigger, "pre_tokens": nonNegative(m.PreTokens), "duration_ms": nonNegative(m.DurationMs),
		"session_id": l.SessionID, "sidechain": l.IsSidechain, "_from": "transcript",
	}
	if m.PostTokens > 0 {
		p["post_tokens"] = m.PostTokens
	}
	ev.Payload = mustJSON(p)
	return ev, true
}

// MaxAssistantText caps the assistant prose kept per turn. It exists to stop a
// pathological turn from bloating the database, not to summarise: the value is
// well above a normal closing summary so the thing people actually come back
// for — "what changed, and what I still need from you" — is stored whole.
//
// It lives in package event so the store can apply the same cap when it folds
// a later line of one response into the stored turn (store.MergeAssistantText).
const MaxAssistantText = event.MaxAssistantText

// clipRunes truncates to at most n RUNES. The previous cap counted bytes, which
// cut multi-byte prose at roughly half the intended length (Cyrillic is 2 bytes
// per character) and, worse, sliced through the middle of a rune — leaving a
// U+FFFD at the end of 22% of clipped rows. Truncating on a rune boundary is
// the only correct way to shorten UTF-8 text.
func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	count := 0
	for i := range s { // ranging a string yields rune-start byte offsets
		if count == n {
			return s[:i] + "…"
		}
		count++
	}
	return s
}

// ClipAssistantText applies the assistant-prose cap to text from another
// agent's transcript, so every source's `payload.text` is cut the same way.
func ClipAssistantText(s string) string { return clipRunes(s, MaxAssistantText) }

func assistantPayload(l *Line) json.RawMessage {
	var text []string
	var tools []string
	for _, b := range l.blocks() {
		switch b.Type {
		case "text":
			if t := strings.TrimSpace(b.Text); t != "" {
				text = append(text, t)
			}
		case "tool_use":
			tools = append(tools, b.Name)
		}
	}
	joined := clipRunes(strings.Join(text, "\n"), MaxAssistantText)
	p := map[string]any{
		"model": l.Message.Model, "message_id": l.Message.ID, "text": joined, "tools": tools,
		"sidechain": l.IsSidechain, "_from": "transcript",
	}
	// How the response ended: a turn whose Stop hook never fired (a session
	// started before the hooks were installed) still ends on end_turn.
	if l.Message.StopReason != "" {
		p["stop_reason"] = l.Message.StopReason
	}
	return mustJSON(p)
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

// capRaw bounds a tool_result's content by the rule every plane shares
// (event.CapToolField), so the transcript copy and the hook copy of one call
// are held to the same limit. An absent one is stored as "".
func capRaw(r json.RawMessage) json.RawMessage {
	if len(r) == 0 {
		return json.RawMessage(`""`)
	}
	return event.CapToolField(r)
}

// capRawObj bounds a tool_use's input the same way. An absent one is {}.
func capRawObj(r json.RawMessage) json.RawMessage {
	if len(r) == 0 {
		return json.RawMessage(`{}`)
	}
	return event.CapToolField(r)
}
