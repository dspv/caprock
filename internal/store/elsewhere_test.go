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

// Another app's name is carried once, into an empty name only; the user's
// own name, or a name the user later clears, is never overwritten; a rename
// there follows while Caprock still shows the carried name.
func TestCarryOtherAppNames(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	for _, r := range []struct{ id, name string }{{"a", ""}, {"b", "Mine"}, {"c", ""}} {
		if _, err := s.DB().Exec(`INSERT INTO sessions(session_id, agent, owned, status, name) VALUES (?, 'claude', 0, 'ended', ?)`, r.id, r.name); err != nil {
			t.Fatal(err)
		}
	}
	name := func(id string) string {
		var n string
		if err := s.DB().QueryRow(`SELECT name FROM sessions WHERE session_id = ?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	got, err := CarryOtherAppNames(ctx, s.DB(), []OtherAppName{{"a", "orca", "Lamp"}, {"b", "orca", "Theirs"}, {"c", "t3code", "Loom"}, {"missing", "orca", "X"}}, 1)
	if err != nil || got != 2 || name("a") != "Lamp" || name("b") != "Mine" || name("c") != "Loom" {
		t.Fatalf("first carry: %d %v; a=%q b=%q c=%q", got, err, name("a"), name("b"), name("c"))
	}
	// The user clears c; Orca renames a.
	if _, err := SetName(ctx, s.DB(), "c", ""); err != nil {
		t.Fatal(err)
	}
	got, err = CarryOtherAppNames(ctx, s.DB(), []OtherAppName{{"a", "orca", "Lamp two"}, {"b", "orca", "Theirs"}, {"c", "t3code", "Loom"}}, 2)
	if err != nil || got != 1 || name("a") != "Lamp two" || name("b") != "Mine" || name("c") != "" {
		t.Fatalf("second carry: %d %v; a=%q b=%q c=%q", got, err, name("a"), name("b"), name("c"))
	}
}
