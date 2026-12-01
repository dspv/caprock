package ingest

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
)

// A message Claude Code took into the running turn is written as a
// queued_command attachment and no user line (2.1.x): it is the person's
// prompt, a main-thread turn.user marked `queued`, keyed on its source uuid;
// what rides the same attachment for others — a task notification, a
// plugin's note, a peer's message, a forwarded intent — and every other
// attachment is skipped as before.
func TestQueuedCommandAttachmentIsAPrompt(t *testing.T) {
	const base = `{"type":"attachment","sessionId":"s1","uuid":"at-1","cwd":"/repo","timestamp":"2026-12-01T09:00:09.100Z","attachment":`
	line, err := ParseLine([]byte(base + `{"type":"queued_command","prompt":"also run the tests","source_uuid":"q-1","commandMode":"prompt","origin":{"kind":"human"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	evs := line.Events(time.Now())
	if len(evs) != 1 || evs[0].Kind != event.KindTurnUser || evs[0].Key != "queued:q-1" || evs[0].AgentID != "" {
		t.Fatalf("events %+v", evs)
	}
	var p map[string]any
	_ = json.Unmarshal(evs[0].Payload, &p)
	if p["prompt"] != "also run the tests" || p["queued"] != true {
		t.Fatalf("payload %s", evs[0].Payload)
	}
	if want := time.Date(2026, 12, 1, 9, 0, 9, 100e6, time.UTC); !evs[0].Ts.Equal(want) {
		t.Fatalf("ts %v", evs[0].Ts)
	}

	// Text with an image is a list of blocks; no origin is the person too.
	line, err = ParseLine([]byte(base + `{"type":"queued_command","prompt":[{"type":"text","text":"look at this"},{"type":"image","source":{}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if evs := line.Events(time.Now()); len(evs) != 1 || evs[0].Key != "queued:at-1" {
		t.Fatalf("blocks: %+v", evs)
	}

	for name, att := range map[string]string{
		"task notification": `{"type":"queued_command","prompt":"<task-notification>x</task-notification>","commandMode":"task-notification"}`,
		"plugin note":       `{"type":"queued_command","prompt":"note","commandMode":"prompt","isMeta":true,"origin":{"kind":"plugin","name":"p"}}`,
		"peer":              `{"type":"queued_command","prompt":"hi","origin":{"kind":"peer"}}`,
		"empty":             `{"type":"queued_command","prompt":"  "}`,
		"other attachment":  `{"type":"todo_reminder","content":[]}`,
	} {
		if _, err := ParseLine([]byte(base + att + `}`)); !errors.Is(err, ErrSkip) {
			t.Errorf("%s: %v, want skipped", name, err)
		}
	}
	if _, err := ParseLine([]byte(`{"type":"queue-operation","operation":"enqueue","sessionId":"s1","content":"x"}`)); !errors.Is(err, ErrSkip) {
		t.Errorf("queue-operation: %v, want skipped", err)
	}
}
