package api

import (
	"bytes"
	"encoding/json"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/event"
)

// slimResultHead is how much of an erroring result's text a slim tool.post
// keeps: the head its exit code is read from (cockpit resultOutcome reads
// the first 200 characters).
const slimResultHead = 200

// slimToolPost is a tool.post as `?slim=1` sends it, and as the inspector
// held it anyway (ui/src/lib/cockpit.ts slimToolResult): the result's
// outcome and nothing of its body. tool_response and tool_input go;
// `interrupted: true` is kept when the response said so, and an erroring
// result keeps the head of its text as tool_response. Every other field
// stays, and every other kind is returned as it is.
//
// Why on the server: the inspector's read was 531–703 KB per session on the
// owner's live sessions, 30–38% of it tool.post bodies the window threw away
// on arrival (2026-11-24 audit).
func slimToolPost(e event.Event) event.Event {
	if e.Kind != event.KindToolPost || len(e.Payload) == 0 {
		return e
	}
	var p map[string]json.RawMessage
	if json.Unmarshal(e.Payload, &p) != nil || p == nil {
		return e
	}
	r, hadResponse := p["tool_response"]
	if !hadResponse && p["tool_input"] == nil {
		return e
	}
	delete(p, "tool_response")
	delete(p, "tool_input")
	var obj map[string]json.RawMessage
	if json.Unmarshal(r, &obj) == nil && obj != nil {
		var stopped bool
		if json.Unmarshal(obj["interrupted"], &stopped) == nil && stopped {
			p["interrupted"] = json.RawMessage(`true`)
		}
	}
	var isErr bool
	if json.Unmarshal(p["is_error"], &isErr) == nil && isErr {
		if b, err := json.Marshal(clipRunes(resultText(r), slimResultHead)); err == nil {
			p["tool_response"] = b
		}
	}
	b, err := json.Marshal(p)
	if err != nil {
		return e
	}
	e.Payload = b
	return e
}

// slimmers are the values of `?slim=`.
var slimmers = map[string]func(event.Event) event.Event{
	"1":     slimToolPost,
	"pulse": slimForPulse,
	"feed":  slimForFeed,
}

// pulseBody is how much of an edit's or a write's text a slim tool.pre
// keeps: the pulse compares the first 200 characters (ui/src/lib/pulse.ts
// BODY_PREFIX), counted in UTF-16 units, of which a rune is at least one.
const pulseBody = 200

// slimForPulse is an event as the Live pulse holds it (ui/src/lib/pulse.ts
// slimPulseEvent, which still runs on the answer): when, what kind, which
// tool, the cost, and a call's input with bodies cut. The panel read up to
// 2,000 whole events for each of six sessions to draw one bar a minute:
// 9.8 MB for one busy session, of which it kept a tenth (2026-12-27).
func slimForPulse(e event.Event) event.Event {
	out := event.Event{ID: e.ID, Ts: e.Ts, SessionID: e.SessionID, Source: e.Source, Kind: e.Kind, Tool: e.Tool, CostUSD: e.CostUSD}
	if e.Kind != event.KindToolPre {
		return out
	}
	var p struct {
		Input map[string]json.RawMessage `json:"tool_input"`
	}
	if json.Unmarshal(e.Payload, &p) != nil || p.Input == nil {
		return out
	}
	for _, k := range []string{"content", "new_string", "old_string"} {
		var s string
		if json.Unmarshal(p.Input[k], &s) != nil {
			continue
		}
		if b, err := json.Marshal(clipRunes(s, pulseBody)); err == nil {
			p.Input[k] = b
		}
	}
	if b, err := json.Marshal(p); err == nil {
		out.Payload = b
	}
	return out
}

// What a slim event of the feed keeps of a string: of a tool's response,
// and anywhere else. One more than the feed shows (ui/src/lib/moments.ts
// slimEvent cuts at 200 and 4,000), so its own cut still marks the end.
const (
	feedResultHead = 201
	feedTextHead   = 4001
)

// slimForFeed is an event as the activity feed holds it (slimEvent in
// ui/src/lib/moments.ts, which still runs on the answer), its long texts cut.
func slimForFeed(e event.Event) event.Event {
	if len(e.Payload) <= feedResultHead {
		return e
	}
	var p map[string]any
	d := json.NewDecoder(bytes.NewReader(e.Payload))
	d.UseNumber()
	if d.Decode(&p) != nil || p == nil {
		return e
	}
	for k, v := range p {
		n := feedTextHead
		if k == "tool_response" {
			n = feedResultHead
		}
		p[k] = clipStrings(v, n)
	}
	if b, err := json.Marshal(p); err == nil {
		e.Payload = b
	}
	return e
}

// clipStrings cuts every string in v, however deep, to n runes.
func clipStrings(v any, n int) any {
	switch t := v.(type) {
	case string:
		return clipRunes(t, n)
	case []any:
		for i := range t {
			t[i] = clipStrings(t[i], n)
		}
	case map[string]any:
		for k := range t {
			t[k] = clipStrings(t[k], n)
		}
	}
	return v
}

// resultText is the text of a tool's response as the inspector reads it: a
// string, the first text block of a list, or an object's content, error or
// stderr.
func resultText(r json.RawMessage) string {
	var s string
	if json.Unmarshal(r, &s) == nil {
		return s
	}
	var blocks []struct {
		Text *string `json:"text"`
	}
	if json.Unmarshal(r, &blocks) == nil {
		for _, b := range blocks {
			if b.Text != nil {
				return *b.Text
			}
		}
		return ""
	}
	var o map[string]json.RawMessage
	if json.Unmarshal(r, &o) == nil {
		for _, k := range []string{"content", "error", "stderr"} {
			if json.Unmarshal(o[k], &s) == nil && s != "" {
				return s
			}
		}
	}
	return ""
}

func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	i := 0
	for k := range s {
		if i == n {
			return s[:k]
		}
		i++
	}
	return s
}
