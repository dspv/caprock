package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// The neighbours (ADR-123): the other live sessions in this checkout, on
// any subscription, agent or config directory — Claude Code's own peer
// messaging reaches only sessions under one config directory, and each of
// Caprock's subscriptions is its own. neighbours reads; tell_session and
// inbox are the server's only writes: a short message left in Caprock for
// another live session, and reading one's own.

// neighbourText bounds a message, in bytes (store.NeighbourMessageMax).
const neighbourText = 2 << 10

// leading is a JSON object whose named keys come first, in the order
// given, and the rest after them sorted: an agent reads a session's name
// before its id (issue #1254), where a plain map would sort "name" behind
// "agent" and "files".
type leading struct {
	m    map[string]any
	keys []string
}

func lead(m map[string]any, keys ...string) leading { return leading{m: m, keys: keys} }

func (l leading) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	first := true
	put := func(k string, v any) error {
		kb, err := json.Marshal(k)
		if err != nil {
			return err
		}
		vb, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if !first {
			b.WriteByte(',')
		}
		first = false
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
		return nil
	}
	done := map[string]bool{}
	for _, k := range l.keys {
		if v, ok := l.m[k]; ok && !done[k] {
			done[k] = true
			if err := put(k, v); err != nil {
				return nil, err
			}
		}
	}
	rest := make([]string, 0, len(l.m))
	for k := range l.m {
		if !done[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		if err := put(k, l.m[k]); err != nil {
			return nil, err
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// namedFirst is each row with its name and session id leading.
func namedFirst(rows []map[string]any, keys ...string) []leading {
	out := make([]leading, len(rows))
	for i, r := range rows {
		out[i] = lead(r, keys...)
	}
	return out
}

func (t *tools) neighbourTools() []Tool {
	return []Tool{
		{
			Name:  "neighbours",
			Title: "Sessions in this repository",
			Description: "The other live coding-agent sessions working in this same repository checkout right now — on any subscription or agent, which Claude Code's own peer list does not show — " +
				"each with its name, agent, subscription, branch, what it is working on and the files it edited in the last 30 minutes, " +
				"plus the messages sessions here left each other in the last day (notes; query keeps those holding every word of it). " +
				"Call it before editing files another session may be changing, or to find whom to tell_session.",
			Schema: obj(map[string]any{
				"query": str("Words a note must hold, to find who said they work on what. Omit for the newest notes."),
			}),
			Call: t.neighbours,
		},
		{
			Name:  "tell_session",
			Title: "Message a session in this repository",
			Description: "Leave a short message (at most 2 KB) for another live session in this repository, on any subscription or agent: " +
				"to is its session id, the start of one, its name from neighbours, or \"all\". A Claude Code session gets it at its next prompt or tool call; " +
				"one Caprock started that sits at its prompt gets it typed in at once. The answer says, for each, delivered or waiting. " +
				"Use it to say what you are taking on, to ask before changing a file another session is editing, or to hand over a finding.",
			Schema: obj(map[string]any{
				"to":      str("The session: its id (or the start of it), its name as neighbours lists it, or \"all\" for every neighbour."),
				"message": str("What to tell it, at most 2 KB. Say who you are and what you need; it is not from the user."),
			}, "to", "message"),
			Writes: true,
			Call:   t.tellSession,
		},
		{
			Name:  "inbox",
			Title: "Messages left for this session",
			Description: "Messages other sessions in this repository left for this one that it has not been given yet, oldest first; reading them marks them delivered. " +
				"A Claude Code session is handed them at its hooks without asking; call this from an agent whose hooks take no context (Codex, Gemini and others), " +
				"or when told a message is waiting.",
			Schema: obj(map[string]any{}),
			Writes: true,
			Call:   t.inbox,
		},
	}
}

// self is this session's id as Caprock knows it, by the agent's process
// (whoami's parent_pid match); "" when no live session runs it.
func (t *tools) self(ctx context.Context) (string, error) {
	for _, pid := range t.parents() {
		var list []liveSession
		if err := t.c.get(ctx, "/v1/sessions", url.Values{"pid": {strconv.Itoa(pid)}, "limit": {"1"}}, &list); err != nil {
			return "", err
		}
		if len(list) > 0 && list[0].PID == pid && list[0].Status != "ended" {
			return list[0].SessionID, nil
		}
	}
	return "", nil
}

var errNoSelf = errors.New("caprock could not tell which session this is (no live session runs the process that started this server), so it cannot address a neighbour; " +
	"the session may have started before Caprock or without its hooks")

func (t *tools) neighbours(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		Query string `json:"query"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	id, err := t.self(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	if id != "" {
		q.Set("session", id)
	} else {
		root, _, err := t.repoOf("")
		if err != nil {
			return nil, err
		}
		q.Set("dir", root)
	}
	if s := strings.TrimSpace(a.Query); s != "" {
		q.Set("q", s)
	}
	var v struct {
		On         bool             `json:"on"`
		SessionID  string           `json:"session_id"`
		Checkout   string           `json:"checkout"`
		Neighbours []map[string]any `json:"neighbours"`
		Notes      []map[string]any `json:"notes"`
	}
	if err := t.c.get(ctx, "/v1/neighbours", q, &v); err != nil {
		return nil, err
	}
	out := map[string]any{"on": v.On, "session_id": id, "checkout": v.Checkout, "neighbours": namedFirst(v.Neighbours, "name", "session_id"), "notes": namedFirst(noteRows(v.Notes), "from", "from_session", "to", "to_session", "at", "text")}
	switch {
	case !v.On:
		out["note"] = "Turned off in Caprock: Settings → Sessions in one repository."
	case id == "":
		out["note"] = "Caprock does not know which session this is, so every live session here is listed; tell_session and inbox need it."
	case len(v.Neighbours) == 0:
		out["note"] = "No other live session works in this repository now."
	}
	return out, nil
}

// noteRows are the notes as the tool shows them: who, to whom, when, what.
func noteRows(in []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, n := range in {
		ts, _ := n["ts"].(float64)
		out = append(out, map[string]any{"from": n["from_name"], "from_session": n["from"], "to": n["to_name"], "to_session": n["to"], "at": when(int64(ts)), "text": n["text"]})
	}
	return out
}

func (t *tools) tellSession(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		To      string `json:"to"`
		Message string `json:"message"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	// Who this is first: a daemon that is down is the answer whatever the
	// arguments say.
	id, err := t.self(ctx)
	if err != nil {
		return nil, err
	}
	a.To, a.Message = strings.TrimSpace(a.To), strings.TrimSpace(a.Message)
	if a.To == "" || a.Message == "" {
		return nil, errors.New("to and message are required")
	}
	if len(a.Message) > neighbourText {
		return nil, errors.New("message is over 2 KB: say less, or point at a file")
	}
	if id == "" {
		return nil, errNoSelf
	}
	var res struct {
		Sent []map[string]any `json:"sent"`
	}
	if err := t.c.post(ctx, "/v1/neighbours/tell", map[string]string{"from": id, "to": a.To, "text": a.Message}, &res); err != nil {
		return nil, err
	}
	return map[string]any{"sent": namedFirst(res.Sent, "name", "to", "status", "note")}, nil
}

func (t *tools) inbox(ctx context.Context, _ json.RawMessage) (any, error) {
	id, err := t.self(ctx)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, errNoSelf
	}
	var res struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := t.c.post(ctx, "/v1/neighbours/inbox", map[string]string{"session": id}, &res); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(res.Messages))
	for _, m := range res.Messages {
		ts, _ := m["ts"].(float64)
		out = append(out, map[string]any{"from": m["from_name"], "from_session": m["from"], "at": when(int64(ts)), "text": m["text"]})
	}
	return map[string]any{"session_id": id, "messages": namedFirst(out, "from", "from_session", "at", "text")}, nil
}
