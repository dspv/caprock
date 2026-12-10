package codex

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/narrate"
)

const refusedFixture = "../../testdata/codex/rollout-refused-model.jsonl"

// A request Codex ended on an error carries it inside its task_complete
// (2026-12-10: a remembered model the ChatGPT sign-in no longer had). It is a
// failure with the API's own words and the refused model, not a done turn.
func TestATaskCompleteWithAnErrorIsAFailure(t *testing.T) {
	t.Parallel()
	s, err := ParseFile(refusedFixture)
	if err != nil {
		t.Fatal(err)
	}
	if s.End.Outcome != RunFailed || s.TurnDoneAt.IsZero() {
		t.Fatalf("end %+v, turn done %v: want failed and over", s.End, s.TurnDoneAt)
	}
	if len(s.Failures) != 1 {
		t.Fatalf("failures %+v, want one", s.Failures)
	}
	f := s.Failures[0]
	if f.Model != "gpt-6.2-astra" || f.Key != "codex:failed:9" ||
		f.Message != "The 'gpt-6.2-astra' model is not supported when using Codex with a ChatGPT account." {
		t.Fatalf("failure %+v", f)
	}
	// One with an answer, or with no error, is no failure.
	for name, tail := range map[string]string{
		"answered": `{"timestamp":"2026-12-10T20:32:20.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","last_agent_message":"Here it is.","error":{"message":"late"}}}`,
		"no error": `{"timestamp":"2026-12-10T20:32:20.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","last_agent_message":null}}`,
	} {
		s, err := Parse(strings.NewReader(`{"timestamp":"2026-12-10T20:32:17.000Z","type":"session_meta","payload":{"id":"s","cwd":"/p","source":"cli"}}`+"\n"+tail+"\n"), "")
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Failures) != 0 {
			t.Errorf("%s: failures %+v", name, s.Failures)
		}
	}
	if got := failureText(`plain words`); got != "plain words" {
		t.Errorf("plain text read as %q", got)
	}
}

// Stored, the failure ends the turn: the session reads "stopped: …" and needs
// its person at once, never "reading your prompt" until it goes quiet. The
// refused model is remembered for this sign-in, so the pickers list it last
// and never default to it.
func TestAFailedRequestEndsTheTurnAndMarksTheModelRefused(t *testing.T) {
	chatgptHome(t, "plus")
	useStateDir(t)
	refusedNow = func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }
	h := newHarness(t)
	h.putFile(refusedFixture, "rollout-refused.jsonl")
	h.poll()

	rows, err := h.out.Query(`SELECT kind, ts, payload FROM events WHERE source='codex' ORDER BY ts, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var evs []event.Event
	for rows.Next() {
		var kind, payload string
		var ts int64
		if err := rows.Scan(&kind, &ts, &payload); err != nil {
			t.Fatal(err)
		}
		evs = append(evs, event.Event{Kind: event.Kind(kind), Ts: time.UnixMilli(ts), Payload: json.RawMessage(payload)})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || evs[0].Kind != event.KindTurnUser || evs[1].Kind != event.KindThrottle {
		t.Fatalf("events %+v, want the prompt then the failure", evs)
	}
	var p struct{ Error, Message, Model string }
	_ = json.Unmarshal(evs[1].Payload, &p)
	if p.Model != "gpt-6.2-astra" || p.Error != "model gpt-6.2-astra not available" || !strings.Contains(p.Message, "not supported when using Codex") {
		t.Fatalf("payload %+v", p)
	}
	act := narrate.Summarize(evs, narrate.Options{Now: evs[1].Ts.Add(time.Second)})
	if act.Health != narrate.HealthWaiting || act.Need == nil || act.Need.Reason != narrate.NeedError || act.Phrase != "stopped: model gpt-6.2-astra not available" {
		t.Fatalf("activity %+v, want stopped and needing its person", act)
	}
	if !refusedModels(readSignIn(Home()))["gpt-6.2-astra"] {
		t.Fatal("the refused model was not remembered")
	}
}
