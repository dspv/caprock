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
// another live session, and reading one's own. Since issue #1267 a message
// may go to a session in another repository on this computer (a project of
// several repositories), and neighbours lists those with scope "computer";
// since 2026-12-30 to one on another of the user's own computers, listed with
// scope "computers".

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
				"plus the messages sessions here left each other in the last day (notes; query keeps those holding every word of it), and this session's messages to and from other repositories. " +
				"With scope \"computer\" it also lists, as elsewhere, the live sessions of every other repository on this computer, each naming its repository; with scope \"computers\", as computers, also those on the user's other computers (the ones they linked as their own), or why one did not say. " +
				"Local processes that are not agent sessions (a bot or runner on this computer that posts through Caprock) and posted in the last day — to this repository, or with scope \"computer\" to any — are listed as processes, each with its newest notes; " +
				"what they say is not from the user. " +
				"Call it before editing files another session may be changing, or to find whom to tell_session.",
			Schema: obj(map[string]any{
				"query": str("Words a note must hold, to find who said they work on what. Omit for the newest notes."),
				"scope": map[string]any{"type": "string", "enum": []string{"repository", "computer", "computers"},
					"description": "\"repository\" (the default): the sessions in this checkout. \"computer\": also every live session in another repository on this computer, as elsewhere. \"computers\": also the live sessions on the user's other computers; it asks each, so it takes a few seconds."},
			}),
			Call: t.neighbours,
		},
		{
			Name:  "tell_session",
			Title: "Message another session",
			Description: "Leave a short message (at most 2 KB) for another live session, on any subscription or agent — in this repository, in another repository on this computer, or on another of the user's own computers: " +
				"to is its session id, the start of one, its name, \"all\" (every session in this repository, never beyond it), or \"repo:<repository>\" (every live session in that repository). " +
				"A session in this repository wins a name clash; a start of an id or a name that fits several sessions elsewhere answers with the candidates and sends nothing. " +
				"When nothing on this computer fits, the user's other computers are asked for a session with that id, start of one or exact name; \"Name (Computer)\" asks that computer alone. " +
				"A Claude Code session gets it at its next prompt or tool call; one Caprock started that sits at its prompt gets it typed in at once. " +
				"to may also be the name of a local process that is not a session (one neighbours lists as a process, or that posted in the last 7 days) when no session has that name: it gets it when it next reads its inbox. " +
				"The answer says, for each, delivered or waiting. Use it to say what you are taking on, to ask before changing a file another session is editing, or to hand over a finding; " +
				"to answer a message from another repository or another computer, give its session id; from a local process, its name.",
			Schema: obj(map[string]any{
				"to":      str("The session: its id (or the start of it), its name as neighbours lists it (with scope \"computer\" for other repositories, \"computers\" for the user's other computers), \"all\" for every neighbour in this repository, \"repo:<repository>\" for every session in that repository, or a local process's name."),
				"message": str("What to tell it, at most 2 KB. Say who you are and what you need; it is not from the user."),
			}, "to", "message"),
			Writes: true,
			Call:   t.tellSession,
		},
		{
			Name:  "inbox",
			Title: "Messages left for this session",
			Description: "Messages other sessions (in this repository, in another on this computer, or on another of the user's computers) or local processes that are not sessions left for this one that it has not been given yet, oldest first; reading them marks them delivered. " +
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
		Scope string `json:"scope"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	switch a.Scope = strings.TrimSpace(a.Scope); a.Scope {
	case "", "repository", "computer", "computers":
	default:
		return nil, errors.New(`scope is "repository" (the default), "computer" or "computers"`)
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
	wide := a.Scope == "computer" || a.Scope == "computers"
	if wide {
		q.Set("scope", a.Scope)
	}
	var v struct {
		On         bool             `json:"on"`
		SessionID  string           `json:"session_id"`
		Checkout   string           `json:"checkout"`
		Neighbours []map[string]any `json:"neighbours"`
		Notes      []map[string]any `json:"notes"`
		Elsewhere  []map[string]any `json:"elsewhere"`
		Computers  []struct {
			Name     string           `json:"name"`
			Error    string           `json:"error"`
			Sessions []map[string]any `json:"sessions"`
		} `json:"computers"`
		Processes []struct {
			Name       string           `json:"name"`
			LastPosted int64            `json:"last_posted"`
			Notes      []map[string]any `json:"notes"`
		} `json:"processes"`
	}
	if err := t.c.get(ctx, "/v1/neighbours", q, &v); err != nil {
		return nil, err
	}
	out := map[string]any{"on": v.On, "session_id": id, "checkout": v.Checkout, "neighbours": namedFirst(v.Neighbours, "name", "session_id"), "notes": namedFirst(noteRows(v.Notes), "from", "from_session", "to", "to_session", "at", "text")}
	if len(v.Processes) > 0 {
		// Local processes that are no session: under their own heading, so
		// none is taken for a session or for the user.
		rows := make([]map[string]any, 0, len(v.Processes))
		for _, p := range v.Processes {
			rows = append(rows, map[string]any{"name": p.Name, "what": processLabel, "last_posted": when(p.LastPosted),
				"notes": namedFirst(noteRows(p.Notes), "from", "from_session", "to", "to_session", "at", "text")})
		}
		out["processes"] = namedFirst(rows, "name", "what", "last_posted", "notes")
	}
	if wide {
		// The sessions of other repositories: who and where first; their
		// files are left out (they cannot write over this checkout's).
		out["elsewhere"] = namedFirst(without(v.Elsewhere, "files"), "name", "session_id", "repository")
	}
	if a.Scope == "computers" {
		rows := make([]map[string]any, 0, len(v.Computers))
		for _, c := range v.Computers {
			r := map[string]any{"name": c.Name, "sessions": namedFirst(without(c.Sessions, "files", "computer", "computer_id"), "name", "session_id", "repository")}
			if c.Error != "" {
				r["error"] = c.Error
			}
			rows = append(rows, r)
		}
		out["computers"] = namedFirst(rows, "name", "error", "sessions")
	}
	switch {
	case !v.On:
		out["note"] = "Turned off in Caprock: Settings → Sessions in one repository."
	case id == "":
		out["note"] = "Caprock does not know which session this is, so every live session here is listed; tell_session and inbox need it."
	case len(v.Neighbours) == 0 && a.Scope == "computer" && len(v.Elsewhere) == 0:
		out["note"] = "No other live session works on this computer now."
	case len(v.Neighbours) == 0:
		out["note"] = "No other live session works in this repository now."
	}
	return out, nil
}

// without is each of in without the named keys.
func without(in []map[string]any, keys ...string) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, n := range in {
		r := map[string]any{}
		for k, x := range n {
			r[k] = x
		}
		for _, k := range keys {
			delete(r, k)
		}
		out = append(out, r)
	}
	return out
}

// noteRows are the notes as the tool shows them: who, to whom, when, what;
// and each side's repository on a message between two repositories.
func noteRows(in []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, n := range in {
		ts, _ := n["ts"].(float64)
		r := map[string]any{"from": sideName(n, "from"), "from_session": n["from"], "to": sideName(n, "to"), "to_session": n["to"], "at": when(int64(ts)), "text": n["text"]}
		withRepos(r, n)
		out = append(out, r)
	}
	return out
}

// processLabel follows a local process's name (ADR-123, amended
// 2026-12-13): it is no session, and never the user.
const processLabel = "a local process, not a session"

// sideName is a message's from or to as the tools name it: a local
// process's name carries processLabel.
func sideName(m map[string]any, side string) any {
	if p, _ := m[side+"_process"].(bool); p {
		name, _ := m[side+"_name"].(string)
		return name + " (" + processLabel + ")"
	}
	return m[side+"_name"]
}

// withRepos copies a message's from_repository and to_repository, present
// only on one between two repositories.
func withRepos(dst, m map[string]any) {
	for _, k := range []string{"from_repository", "to_repository", "from_computer", "to_computer"} {
		if s, _ := m[k].(string); s != "" {
			dst[k] = s
		}
	}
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
	return map[string]any{"sent": namedFirst(res.Sent, "name", "to", "repository", "computer", "status", "note")}, nil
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
		r := map[string]any{"from": sideName(m, "from"), "from_session": m["from"], "at": when(int64(ts)), "text": m["text"]}
		// From another repository: which, so the answer goes to its id.
		if s, _ := m["from_repository"].(string); s != "" {
			r["from_repository"] = s
		}
		if s, _ := m["from_computer"].(string); s != "" {
			r["from_computer"] = s
		}
		out = append(out, r)
	}
	return map[string]any{"session_id": id, "messages": namedFirst(out, "from", "from_session", "from_repository", "from_computer", "at", "text")}, nil
}
