package daemon

import (
	"testing"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// Which frames wake a session's live viewers.
func TestFrameSession(t *testing.T) {
	for _, c := range []struct {
		f    bus.Frame
		want string
	}{
		{bus.Frame{Type: bus.FrameEvent, Data: event.Event{SessionID: "a"}}, "a"},
		{bus.Frame{Type: bus.FrameEventUpdate, Data: event.Event{SessionID: "b"}}, "b"},
		{bus.Frame{Type: bus.FrameSession, Data: rollup.SessionFrame{Session: store.Session{SessionID: "c"}}}, "c"},
		{bus.Frame{Type: bus.FrameStatus, Data: map[string]any{"session_id": "d"}}, "d"},
		{bus.Frame{Type: bus.FramePermission, Data: map[string]any{"session_id": "e", "permission": nil}}, "e"},
		{bus.Frame{Type: bus.FrameLiveShares, Data: struct{}{}}, ""},
		{bus.Frame{Type: bus.FrameQueue, Data: map[string]any{"session_id": "f"}}, ""},
	} {
		if got := frameSession(c.f); got != c.want {
			t.Errorf("%s: %q, want %q", c.f.Type, got, c.want)
		}
	}
}
