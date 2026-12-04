package store

import (
	"context"
	"testing"
)

// Only sessions Caprock did not start, of the agents read from their own
// files, newest first.
func TestSessionsStartedElsewhere(t *testing.T) {
	s := openTest(t)
	for _, r := range []struct {
		id, agent string
		owned     int
		chat      int
		last      int64
	}{
		{"cl", "claude", 0, 0, 300},
		{"cx", "codex", 0, 0, 400},
		{"mine", "claude", 1, 0, 500},   // Caprock started it
		{"chat", "claude", 0, 1, 600},   // a Caprock chat
		{"imp", "claude-ai", 0, 0, 700}, // an imported conversation
		{"oc", "opencode", 0, 0, 100},
	} {
		if _, err := s.DB().Exec(`INSERT INTO sessions(session_id, agent, owned, chat, status, last_event_at, title) VALUES (?, ?, ?, ?, 'ended', ?, 't')`,
			r.id, r.agent, r.owned, r.chat, r.last); err != nil {
			t.Fatal(err)
		}
	}
	got, err := SessionsStartedElsewhere(context.Background(), s.DB())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.SessionID)
	}
	if len(ids) != 3 || ids[0] != "cx" || ids[1] != "cl" || ids[2] != "oc" {
		t.Fatalf("got %v", ids)
	}
}
