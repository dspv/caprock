package alerts

import (
	"reflect"
	"testing"
	"time"
)

func TestAnUnansweredPromptIsRemindedOfOnce(t *testing.T) {
	var r Reminders
	n := Notification{ID: "approval-s-1", Kind: "approval", SessionID: "s", Project: "caprock", Title: "⚠️ Needs approval · caprock", Body: "b", PromptID: "p1", Actions: []string{"allow", "deny"}}
	waits := func(s, p string) bool { return s == "s" && p == "p1" }
	r.Add(n, t0)
	if got := r.Due(t0.Add(RemindAfter-time.Second), waits); len(got) != 0 {
		t.Fatalf("reminded early: %+v", got)
	}
	want := n
	want.ID, want.Title, want.Reminder = "approval-s-1-reminder", "⚠️ Still needs approval · caprock", true
	got := r.Due(t0.Add(RemindAfter), waits)
	if !reflect.DeepEqual(got, []Notification{want}) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	r.Add(got[0], t0.Add(RemindAfter))
	if got := r.Due(t0.Add(time.Hour), waits); len(got) != 0 {
		t.Fatalf("reminded twice: %+v", got)
	}
}

// Answered, or another prompt on the screen by then: nothing to repeat.
func TestAnAnsweredPromptIsNotRemindedOf(t *testing.T) {
	var r Reminders
	r.Add(Notification{SessionID: "s", PromptID: "p1"}, t0)
	if got := r.Due(t0.Add(RemindAfter), func(_, p string) bool { return p == "p2" }); len(got) != 0 {
		t.Fatalf("reminded of an answered prompt: %+v", got)
	}
}

// With no prompt to check, whether it still waits is unknown.
func TestNoReminderWithoutAPrompt(t *testing.T) {
	var r Reminders
	r.Add(Notification{SessionID: "s"}, t0)
	if got := r.Due(t0.Add(time.Hour), func(string, string) bool { return true }); len(got) != 0 {
		t.Fatalf("reminded with no prompt: %+v", got)
	}
}
