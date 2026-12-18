// Package omi brings the user's Omi memories (omi.me) into 2nd Brain
// (ADR-128). Off until the user connects their Omi account in Settings →
// Omi; read-only toward Omi: it calls the MCP tool get_memories, once the
// user also switched on conversations and to-dos the four read tools in
// more.go, and the OAuth sign-in and token refresh that let it.
//
// What Omi offers, from its public source (github.com/BasedHardware/omi,
// read 2026-12-16) and live metadata:
//
//   - MCP over Streamable HTTP at https://api.omi.me/v1/mcp, stateless.
//     The tool get_memories takes limit (1–100), cursor and sort
//     (updated_desc is the only order that is global) and answers
//     {memories[], next_cursor, has_more}.
//   - OAuth 2.1 with PKCE S256 for a public client named by a Client ID
//     Metadata Document (an https URL), loopback redirects on any port
//     (RFC 8252); access tokens last an hour, refresh tokens rotate.
//     An OAuth access token works on /v1/mcp only, not on the REST routes
//     (/v1/mcp/memories wants an omi_mcp_ key), which is why this speaks
//     JSON-RPC for both kinds of credential.
//   - An Omi MCP key (omi_mcp_ and 32 hex characters) from the Omi app,
//     sent the same way, for when the sign-in does not work.
package omi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/dspv/caprock/internal/store"
)

// Omi's endpoints, from https://api.omi.me/.well-known/oauth-protected-resource/v1/mcp
// and https://api.omi.me/.well-known/oauth-authorization-server (2026-12-16).
const (
	DefaultBase  = "https://api.omi.me"
	MCPPath      = "/v1/mcp"
	AuthorizePth = "/authorize"
	TokenPath    = "/token"
)

// ProtocolVersion is the MCP protocol version Caprock speaks.
const ProtocolVersion = "2025-06-18"

// PageSize is how many memories one call asks for; the tool's maximum.
const PageSize = 100

// Memory is one Omi memory as get_memories returns it: the whole MemoryDB
// document (backend/models/memories.py). Only these fields are read.
type Memory struct {
	ID       string          `json:"id"`
	Content  string          `json:"content"`
	Category string          `json:"category"`
	SourceAt json.RawMessage `json:"source_at"`
	Created  json.RawMessage `json:"created_at"`
	Updated  json.RawMessage `json:"updated_at"`
	// Locked is a memory Omi shows only the first 70 characters of
	// (handlers/memories.py): it is not imported, since its text is cut.
	Locked bool `json:"is_locked"`
	// Deleted, Dismissed and a UserReview of false are the user taking it
	// back in the Omi app: deleted, dismissed, or rejected on review.
	Deleted    bool  `json:"deleted"`
	Dismissed  bool  `json:"is_dismissed"`
	UserReview *bool `json:"user_review"`
	// InvalidAt and SupersededBy are Omi's own word that it is no longer
	// true (MemoryDB's temporal lifecycle).
	InvalidAt    json.RawMessage `json:"invalid_at"`
	SupersededBy string          `json:"superseded_by"`
	// Manual is a memory the user wrote in Omi rather than one Omi heard.
	Manual bool `json:"manually_added"`
	// Tags and Source mark a screen-activity log (utils/mcp_memories.py,
	// is_activity_memory).
	Tags       []string `json:"tags"`
	Source     string   `json:"source"`
	SourceType string   `json:"source_type"`
}

// Noise is why a memory is not worth keeping in 2nd Brain, a store.OmiSkip*
// reason, or "" when it is. The rule, in order:
//
//   - locked: Omi showed only its first 70 characters;
//   - removed: deleted, dismissed or rejected (user_review false) in Omi;
//   - outdated: Omi invalidated it or a newer memory superseded it;
//   - activity: a screen-activity log, as Omi itself tells one (an activity
//     tag or source, or text starting "Focused on", "Distracted on",
//     "Viewing");
//   - short: fewer than MinLetters letters and digits, or fewer than
//     MinWords words unless those run to ShortLetters letters (a language
//     written without spaces) — except a memory the user wrote in Omi.
//
// Every category is kept: Omi's "system" is facts about the user, the bulk
// of what is worth knowing; "interesting" is advice heard from others;
// "manual" the user's own; "workflow" how they work. The same memory said
// twice is the store's to find (store.OmiSkipDuplicate).
func (m Memory) Noise() string {
	content := strings.TrimSpace(m.Content)
	switch {
	case m.Locked:
		return store.OmiSkipLocked
	case m.Deleted || m.Dismissed || (m.UserReview != nil && !*m.UserReview):
		return store.OmiSkipRemoved
	case parseTime(m.InvalidAt) > 0 || strings.TrimSpace(m.SupersededBy) != "":
		return store.OmiSkipOutdated
	case m.activity(content):
		return store.OmiSkipActivity
	}
	if m.Manual || strings.EqualFold(m.Category, "manual") {
		if content == "" {
			return store.OmiSkipShort
		}
		return ""
	}
	if tooShort(content) {
		return store.OmiSkipShort
	}
	return ""
}

// tooShort is the short rule: too few letters, or too few words.
func tooShort(content string) bool {
	letters := 0
	for _, r := range content {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
		}
	}
	return letters < MinLetters || (len(strings.Fields(content)) < MinWords && letters < ShortLetters)
}

// The short rule's bounds (Memory.Noise).
const (
	MinLetters   = 12
	MinWords     = 3
	ShortLetters = 20
)

// activityTags and activityPrefixes are Omi's own marks of a screen-activity
// memory (backend/utils/mcp_memories.py, ACTIVITY_TAGS, ACTIVITY_PREFIXES).
var (
	activityTags     = map[string]bool{"activity": true, "focus": true, "screen": true, "screen_activity": true, "rewind": true, "distraction": true, "distracted": true}
	activityPrefixes = []string{"focused on ", "distracted on ", "viewing "}
)

func (m Memory) activity(content string) bool {
	for _, t := range m.Tags {
		if activityTags[strings.ToLower(strings.TrimSpace(t))] {
			return true
		}
	}
	src := m.Source
	if src == "" {
		src = m.SourceType
	}
	if activityTags[strings.ToLower(strings.TrimSpace(src))] {
		return true
	}
	low := strings.ToLower(content)
	for _, p := range activityPrefixes {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return false
}

// At is the memory's own time in unix ms: when what it says was heard
// (source_at), else when it was made, else 0.
func (m Memory) At() int64 {
	for _, raw := range []json.RawMessage{m.SourceAt, m.Created, m.Updated} {
		if t := parseTime(raw); t > 0 {
			return t
		}
	}
	return 0
}

// parseTime reads an ISO 8601 string or a number of seconds or
// milliseconds; 0 for anything else.
func parseTime(raw json.RawMessage) int64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999", "2006-01-02T15:04:05", "2006-01-02 15:04:05.999999-07:00"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.UnixMilli()
			}
		}
		return 0
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil && f > 0 {
		if f < 1e12 {
			return int64(f * 1000)
		}
		return int64(f)
	}
	return 0
}

// Page is one answer of get_memories.
type Page struct {
	Memories   []Memory `json:"memories"`
	NextCursor string   `json:"next_cursor"`
	HasMore    bool     `json:"has_more"`
}

// More reports whether another page follows.
func (p Page) More() bool { return p.NextCursor != "" && (p.HasMore || len(p.Memories) > 0) }

// ErrUnauthorized is Omi refusing the credential (401): an expired or
// revoked token, or a wrong key.
var ErrUnauthorized = errors.New("the sign-in or key was refused by Omi")

// ErrForbidden is Omi refusing the read (403): the account has not given
// this client its memories.
var ErrForbidden = errors.New("reading memories was not allowed by Omi")

// RateLimited is Omi asking to wait (429 or 503).
type RateLimited struct{ After time.Duration }

func (e *RateLimited) Error() string {
	return fmt.Sprintf("Omi asked to wait %s before the next read", e.After.Round(time.Second))
}

// EnvURL replaces DefaultBase: the e2e stand points it at its fake Omi, so
// a test never reaches the real one.
const EnvURL = "CAPROCK_OMI_URL"

// Client calls Omi's MCP endpoint.
type Client struct {
	Base string       // EnvURL, else DefaultBase, when ""
	HTTP *http.Client // a 30-second client when nil
	ids  atomic.Int64
}

func (c *Client) base() string {
	b := c.Base
	if b == "" {
		b = os.Getenv(EnvURL)
	}
	if b == "" {
		return DefaultBase
	}
	return strings.TrimRight(b, "/")
}

func (c *Client) http() *http.Client {
	if c.HTTP == nil {
		return &http.Client{Timeout: 30 * time.Second}
	}
	return c.HTTP
}

// Memories asks for one page of memories, newest change first. Only the
// bearer credential, the page size, the order and the cursor are sent.
func (c *Client) Memories(ctx context.Context, bearer, cursor string, limit int) (Page, error) {
	if limit <= 0 || limit > PageSize {
		limit = PageSize
	}
	args := map[string]any{"limit": limit, "sort": "updated_desc"}
	if cursor != "" {
		args["cursor"] = cursor
	}
	raw, err := c.callTool(ctx, bearer, "get_memories", args)
	if err != nil {
		return Page{}, err
	}
	var p Page
	if err := json.Unmarshal(raw, &p); err != nil {
		// Some servers answer a bare list.
		var list []Memory
		if json.Unmarshal(raw, &list) != nil {
			return Page{}, fmt.Errorf("the answer from Omi was not a list of memories: %w", err)
		}
		p.Memories = list
	}
	return p, nil
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type rpcResponse struct {
	ID     json.RawMessage `json:"id"`
	Result *struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
		IsError    bool            `json:"isError"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// callTool runs tools/call and returns the tool's structured result (or its
// text when it gave none).
func (c *Client) callTool(ctx context.Context, bearer, name string, args map[string]any) (json.RawMessage, error) {
	body, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: c.ids.Add(1), Method: "tools/call",
		Params: map[string]any{"name": name, "arguments": args}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+MCPPath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("MCP-Protocol-Version", ProtocolVersion)
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach Omi: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusForbidden:
		return nil, ErrForbidden
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return nil, &RateLimited{After: retryAfter(resp.Header.Get("Retry-After"))}
	default:
		return nil, fmt.Errorf("the answer from Omi was %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	msg, err := rpcMessage(resp.Header.Get("Content-Type"), data)
	if err != nil {
		return nil, err
	}
	if msg.Error != nil {
		if msg.Error.Code == -32003 { // insufficient_scope
			return nil, ErrForbidden
		}
		return nil, fmt.Errorf("from Omi: %s", msg.Error.Message)
	}
	if msg.Result == nil {
		return nil, errors.New("the answer from Omi carried no result")
	}
	text := ""
	for _, ct := range msg.Result.Content {
		if ct.Type == "text" {
			text += ct.Text
		}
	}
	if msg.Result.IsError {
		// A tool's failure is a result: {"error": {"code", "message"}}
		// (utils/mcp_server/payloads.py, tool_error_payload).
		var te struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(msg.Result.Structured, &te)
		code := strings.ToLower(te.Error.Code)
		if strings.Contains(code, "rate") || strings.Contains(code, "cap") {
			return nil, &RateLimited{After: time.Hour}
		}
		if strings.Contains(code, "grant") || strings.Contains(code, "forbidden") || strings.Contains(code, "authorization") {
			return nil, ErrForbidden
		}
		if te.Error.Message != "" {
			text = te.Error.Message
		}
		if text == "" {
			text = "the read failed"
		}
		return nil, fmt.Errorf("from Omi: %s", clip(text, 200))
	}
	if len(msg.Result.Structured) > 0 && string(msg.Result.Structured) != "null" {
		return msg.Result.Structured, nil
	}
	if text == "" {
		return nil, errors.New("the answer from Omi was empty")
	}
	return json.RawMessage(text), nil
}

// rpcMessage reads the JSON-RPC response from a JSON body or from the first
// data event of an SSE stream that holds one.
func rpcMessage(contentType string, data []byte) (rpcResponse, error) {
	var msg rpcResponse
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "text/event-stream") {
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		var ev strings.Builder
		flush := func() bool {
			if ev.Len() == 0 {
				return false
			}
			var m rpcResponse
			ok := json.Unmarshal([]byte(ev.String()), &m) == nil && (m.Result != nil || m.Error != nil)
			if ok {
				msg = m
			}
			ev.Reset()
			return ok
		}
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				if flush() {
					return msg, nil
				}
				continue
			}
			if d, ok := strings.CutPrefix(line, "data:"); ok {
				if ev.Len() > 0 {
					ev.WriteByte('\n')
				}
				ev.WriteString(strings.TrimPrefix(d, " "))
			}
		}
		if flush() {
			return msg, nil
		}
		return msg, errors.New("the event stream from Omi carried no answer")
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return msg, fmt.Errorf("the answer from Omi was not JSON-RPC: %w", err)
	}
	return msg, nil
}

func retryAfter(h string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return time.Minute
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
