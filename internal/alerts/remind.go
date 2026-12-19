package alerts

import (
	"sync"
	"time"
)

// RemindAfter is how long a permission prompt stands unanswered before the app
// says so once more (owner, 2026-12-19: the first notification is easy to miss).
const RemindAfter = 2 * time.Minute

// Reminders holds the prompts the app has notified about and not yet reminded
// of. A prompt is reminded of once, by its id, and only while that same prompt
// still waits: an approved command can run for minutes without writing an
// event, so the event stream cannot tell a waiting prompt from an answered
// one. A notification with no prompt id (a session Caprock did not start, a
// question) is therefore never repeated.
type Reminders struct {
	mu   sync.Mutex
	wait map[string]reminder // by prompt id
}

type reminder struct {
	n  Notification
	at time.Time
}

// Add notes a notification just shown.
func (r *Reminders) Add(n Notification, now time.Time) {
	if n.PromptID == "" || n.Reminder {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.wait == nil {
		r.wait = map[string]reminder{}
	}
	r.wait[n.PromptID] = reminder{n: n, at: now}
}

// Due returns the reminders to show now and forgets every prompt whose time
// has come. waits reports whether a session still waits on that prompt.
func (r *Reminders) Due(now time.Time, waits func(sessionID, promptID string) bool) []Notification {
	r.mu.Lock()
	var due []Notification
	for id, m := range r.wait {
		if now.Sub(m.at) >= RemindAfter {
			delete(r.wait, id)
			due = append(due, m.n)
		}
	}
	r.mu.Unlock()
	out := due[:0]
	for _, n := range due {
		if !waits(n.SessionID, n.PromptID) {
			continue
		}
		n.ID += "-reminder"
		n.Reminder = true
		n.Title = "⚠️ Still needs approval · " + n.Project
		out = append(out, n)
	}
	return out
}
