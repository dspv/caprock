package rollup

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// One response is several transcript lines with one message id; the turn row
// keeps the first. A stop reason on a later line still reaches that row, so
// the turn reads as ended without a Stop hook (narrate.TurnOpen).
func TestALaterLinesStopReasonReachesTheTurn(t *testing.T) {
	ctx := context.Background()
	r, _ := newRecorder(t)
	at := time.Date(2026, 12, 22, 14, 0, 0, 0, time.UTC)
	info := SessionInfo{Cwd: "/home/u/proj"}
	for i, p := range []string{
		`{"text":"","tools":[],"sidechain":false}`,
		`{"text":"Which style do we take?","tools":[],"sidechain":false,"stop_reason":"end_turn"}`,
	} {
		ev := &event.Event{SessionID: "s1", Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Key: "msg:m1", MsgID: "m1",
			Ts: at.Add(time.Duration(i) * time.Second), Model: "claude-opus-5-6", Payload: json.RawMessage(p)}
		if _, err := r.Record(ctx, ev, info); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.EventByKey(ctx, r.Store.DB(), "s1", "msg:m1", event.KindTurnAssistant)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Text       string `json:"text"`
		StopReason string `json:"stop_reason"`
	}
	if err := json.Unmarshal(got.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.StopReason != "end_turn" || p.Text != "Which style do we take?" {
		t.Fatalf("turn payload = %s, want the later line's text and stop_reason end_turn", got.Payload)
	}
}
