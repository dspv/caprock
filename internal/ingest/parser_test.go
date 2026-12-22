package ingest

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/event"
)

// The old cap counted bytes and sliced mid-rune, which clipped Cyrillic prose
// at about half the intended length and left U+FFFD at the end of a fifth of
// truncated rows — on the closing summaries people came back for.
func TestClipRunes(t *testing.T) {
	t.Run("short text is untouched", func(t *testing.T) {
		if got := clipRunes("γεια σας", 10); got != "γεια σας" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("counts runes, not bytes", func(t *testing.T) {
		// 100 Greek characters = 200 bytes. A byte cap of 100 would have cut
		// this in half; a rune cap must not touch it.
		in := strings.Repeat("ω", 100)
		if got := clipRunes(in, 100); got != in {
			t.Fatalf("clipped at %d runes, want untouched", utf8.RuneCountInString(got))
		}
	})

	t.Run("never splits a rune", func(t *testing.T) {
		in := strings.Repeat("ά", 50)
		got := clipRunes(in, 10)
		if strings.ContainsRune(got, utf8.RuneError) {
			t.Fatalf("truncation corrupted a rune: %q", got)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("result is not valid UTF-8: %q", got)
		}
		if want := strings.Repeat("ά", 10) + "…"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("emoji and combining marks survive", func(t *testing.T) {
		in := strings.Repeat("🔑", 20)
		got := clipRunes(in, 5)
		if strings.ContainsRune(got, utf8.RuneError) || !utf8.ValidString(got) {
			t.Fatalf("corrupted: %q", got)
		}
	})

	t.Run("a closing summary is kept whole", func(t *testing.T) {
		// Real summaries measured on live data ran to ~2.4k characters; the cap
		// must sit well above that so the useful content is never the casualty.
		summary := strings.Repeat("Done, here is what changed. ", 80) // ~2240 runes
		if got := clipRunes(summary, MaxAssistantText); got != summary {
			t.Fatalf("a %d-rune summary was clipped", utf8.RuneCountInString(summary))
		}
	})
}

// A year-9999 timestamp shifts past year 10000 in any positive UTC offset, and
// time.Time refuses to marshal that — which aborts the encoding of the entire
// array it appears in. One such event made every session invisible in the API,
// permanently, because the event persists across restarts.
func TestImplausibleTimestampsAreRejected(t *testing.T) {
	fallback := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	cases := map[string]bool{
		"9999-12-31T23:59:59.000Z": false, // the one that broke /v1/sessions
		"0001-01-01T00:00:00Z":     false, // before Claude Code existed
		"1970-01-01T00:00:00Z":     false,
		"2030-01-01T00:00:00Z":     false, // a clock problem, not a fact
		"2026-08-20T10:00:00Z":     true,
		"2023-06-01T00:00:00Z":     true,
	}
	for stamp, wantParsed := range cases {
		l := &Line{Timestamp: stamp}
		got := l.Ts(fallback)
		usedFallback := got.Equal(fallback)
		if wantParsed && usedFallback {
			t.Errorf("%s: fell back, want it accepted", stamp)
		}
		if !wantParsed && !usedFallback {
			t.Errorf("%s: accepted %v, want the fallback", stamp, got)
		}
	}
}

// TestToolPreCarriesItsMessageID is the linkage per-directory attribution rests
// on. A tool_use block and the usage billed for it are content blocks of the
// SAME assistant message, so the tool.pre event must carry that message's id —
// nothing downstream can recover it, because the store keeps only the first of
// the several transcript lines one response is written as.
func TestToolPreCarriesItsMessageID(t *testing.T) {
	const raw = `{"type":"assistant","sessionId":"s1","uuid":"u1","cwd":"/repo",
	 "message":{"role":"assistant","id":"msg_abc","model":"claude-opus-5",
	  "usage":{"input_tokens":10,"output_tokens":2},
	  "content":[{"type":"tool_use","id":"toolu_1","name":"Edit",
	              "input":{"file_path":"/repo/api/main.go"}}]}}`
	line, err := ParseLine([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	evs := line.Events(time.Now())
	var turn, tool *event.Event
	for i := range evs {
		switch evs[i].Kind {
		case event.KindTurnAssistant:
			turn = &evs[i]
		case event.KindToolPre:
			tool = &evs[i]
		}
	}
	if turn == nil || tool == nil {
		t.Fatalf("want a turn and a tool.pre, got %d events", len(evs))
	}
	if turn.MsgID != "msg_abc" {
		t.Errorf("turn.MsgID = %q, want %q", turn.MsgID, "msg_abc")
	}
	if tool.MsgID != "msg_abc" {
		t.Errorf("tool.MsgID = %q, want %q — the tool cannot be billed to the turn that paid for it", tool.MsgID, "msg_abc")
	}
	if turn.MsgID != tool.MsgID {
		t.Error("the tool and its turn disagree on the message id, so attribution would charge the wrong turn")
	}
	// The id is also in the payload, which is what the historical backfill and
	// any future consumer read.
	if !strings.Contains(string(tool.Payload), `"message_id":"msg_abc"`) {
		t.Errorf("tool payload does not carry message_id: %s", tool.Payload)
	}
}

// Claude Code copies the first messages it preserves across a compaction with
// every usage scalar zeroed and the cache_creation breakdown left in place. The
// 1h write is part of the total, so a total of zero bounds it to zero — read
// raw, the copy was priced at 301 tokens of 1h cache write that never happened.
func TestCacheWrite1hIsBoundedByTotalWrite(t *testing.T) {
	for _, tc := range []struct {
		name  string
		usage string
		want  int64
	}{
		{"zeroed copy", `{"input_tokens":0,"output_tokens":0,"cache_read_input_tokens":0,"cache_creation_input_tokens":0,
		  "cache_creation":{"ephemeral_1h_input_tokens":301,"ephemeral_5m_input_tokens":0}}`, 0},
		{"real write", `{"input_tokens":2,"output_tokens":371,"cache_read_input_tokens":995190,"cache_creation_input_tokens":301,
		  "cache_creation":{"ephemeral_1h_input_tokens":301,"ephemeral_5m_input_tokens":0}}`, 301},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"type":"assistant","sessionId":"s1","uuid":"u1","message":{"role":"assistant","id":"msg_a","model":"claude-opus-5","usage":` +
				tc.usage + `,"content":[]}}`
			line, err := ParseLine([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			evs := line.Events(time.Now())
			if len(evs) != 1 || evs[0].Tokens == nil {
				t.Fatalf("want one turn with tokens, got %+v", evs)
			}
			if got := evs[0].Tokens.CacheWrite1h; got != tc.want {
				t.Fatalf("CacheWrite1h = %d, want %d", got, tc.want)
			}
		})
	}
}

// A response that ended the turn says so in its payload, so a session whose
// Stop hook never fired (started before the hooks were installed) is not read
// as waiting on the model for ever.
func TestAssistantPayloadCarriesStopReason(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"type":"assistant","sessionId":"s1","uuid":"u1","message":{"role":"assistant","id":"m1","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"Done."}]}}`, `"stop_reason":"end_turn"`},
		{`{"type":"assistant","sessionId":"s1","uuid":"u2","message":{"role":"assistant","id":"m2","model":"claude-opus-5-6","stop_reason":null,"content":[{"type":"text","text":"…"}]}}`, ""},
	} {
		line, err := ParseLine([]byte(tc.raw))
		if err != nil {
			t.Fatal(err)
		}
		evs := line.Events(time.Now())
		if len(evs) != 1 {
			t.Fatalf("want one turn, got %d events", len(evs))
		}
		got := string(evs[0].Payload)
		if tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("payload %s lacks %s", got, tc.want)
		}
		if tc.want == "" && strings.Contains(got, "stop_reason") {
			t.Errorf("payload %s names a stop reason the line did not have", got)
		}
	}
}
