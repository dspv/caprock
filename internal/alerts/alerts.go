// Package alerts decides when the owner's phone hears about a session: at once
// when it shows a permission dialog, and a minute after it finishes a turn
// with nothing following. Pure rules over the event stream, with no clock or
// network of its own; the daemon feeds it and sends what it returns (ADR-036).
package alerts

import (
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/narrate"
)

// Kind is what an alert says about a session.
type Kind string

const (
	// KindApproval: the session is showing a permission dialog.
	KindApproval Kind = "approval"
	// KindFinished: the session ended a turn and nothing followed for a minute.
	KindFinished Kind = "finished"
)

// Defaults, chosen so that someone at the keyboard is never paged and someone
// away from it hears once.
const (
	// FinishedAfter is how long a Stop must stand before it is "finished": an
	// agent pausing between turns, or an owner replying at once, pages nobody.
	FinishedAfter = time.Minute
	// Cooldown is the quietest a session may be between two alerts of one kind.
	// A run of permission dialogs a few seconds apart is one interruption, and
	// whoever answered the first is already looking.
	Cooldown = 3 * time.Minute
	// HourlyCap bounds every alert together, whatever the sessions do.
	HourlyCap = 20
	// freshFor is how old an event may be and still page anyone. A transcript
	// read from the start after a restart replays every Stop it holds.
	freshFor = 2 * time.Minute
	// subagentWindow is how long a silent subagent is believed to be working,
	// as store.LiveSubagentWindow: one whose stop never arrived must not hold
	// a finished alert back forever.
	subagentWindow = 30 * time.Minute
)

// Alert is one message to send.
type Alert struct {
	Kind      Kind
	SessionID string
	// Question says the dialog is AskUserQuestion's: waiting for an answer
	// rather than an approval.
	Question bool
	// LastThisHour says this alert used the hour's final slot, so the message
	// can say the rest are held back rather than leaving a silence to explain.
	LastThisHour bool
	// Queued is the queued message whose turn this finished alert is about
	// (the Queue view); "" for an ordinary finished turn.
	Queued string
	// Trigger is the event the alert is about: the permission.prompt, or the
	// Stop (or StopFailure, recorded as throttle) that ended the turn. The
	// message reads what it asks about or how the turn ended from it.
	Trigger event.Event
}

// Need is what a finished turn asks of its owner, read from its trigger the
// way the dashboard reads it (narrate, § Needs you and Done):
// narrate.NeedError for a StopFailure, narrate.NeedAsks when the Stop's last
// message asks something, narrate.NeedDone otherwise. "" for an approval.
func (a Alert) Need() string {
	if a.Kind != KindFinished {
		return ""
	}
	return TurnNeed(a.Trigger)
}

// TurnNeed reads the event that ended a turn: see Alert.Need.
func TurnNeed(ev event.Event) string {
	if ev.Kind == event.KindThrottle {
		return narrate.NeedError
	}
	if ok, _, _ := narrate.AsksSomething(narrate.LastMessage(ev.Payload)); ok {
		return narrate.NeedAsks
	}
	return narrate.NeedDone
}

type session struct {
	waitingSince time.Time   // a permission dialog is open since then; zero if none
	stoppedAt    time.Time   // a Stop is pending as "finished"; zero if none
	stop         event.Event // the event that set stoppedAt
	lastSent     map[Kind]time.Time
	// subagents is each subagent heard from in this session: when it was
	// last heard and when it last stopped. One whose newest event is newer
	// than its stop is still working.
	subagents map[string]subagent
}

type subagent struct{ last, stopped time.Time }

// working counts the session's subagents still at work at now.
func (s *session) working(now time.Time) int {
	n := 0
	for id, a := range s.subagents {
		switch {
		case now.Sub(a.last) > subagentWindow:
			delete(s.subagents, id)
		case a.last.After(a.stopped):
			n++
		}
	}
	return n
}

// heard records one subagent event. When it is the stop of the last subagent
// working, a pending "finished" restarts its minute from here: a turn that
// ended with work still running in the background is only now done.
func (s *session) heard(ev event.Event, now time.Time) {
	if s.subagents == nil {
		s.subagents = map[string]subagent{}
	}
	id := ev.AgentID
	if id == "" {
		id = "subagent"
	}
	a := s.subagents[id]
	if ev.Kind == event.KindAgentStop {
		if ev.Ts.After(a.stopped) {
			a.stopped = ev.Ts
		}
		if a.last.IsZero() {
			a.last = ev.Ts
		}
		s.subagents[id] = a
		if !s.stoppedAt.IsZero() && s.working(now) == 0 && ev.Ts.After(s.stoppedAt) {
			s.stoppedAt = ev.Ts
		}
		return
	}
	if ev.Ts.After(a.last) {
		a.last = ev.Ts
	}
	s.subagents[id] = a
}

// Rules holds what the alerts depend on: which sessions are waiting or
// stopped, and what was sent when. Not safe for concurrent use.
type Rules struct {
	// Enabled says whether a kind is switched on right now. A switched-off
	// kind is still tracked, so turning it on later starts from the truth.
	Enabled func(Kind) bool
	// EnabledFor, when set, decides instead of Enabled, with what a finished
	// turn asks (Alert.Need): a Done turn may be wanted by one sender and
	// not another.
	EnabledFor func(k Kind, need string) bool
	// Hold, when set, is asked about each finished turn whose minute is up
	// before it is sent: true drops it without counting it against the
	// cooldown or the hour — Caprock is answering it itself (a turn ended
	// on an API error it resumes, ADR-105).
	Hold func(sessionID string, trigger event.Event) bool
	// Unattended, when set, is asked about a session that shows a permission
	// dialog: true means no person can answer it (a `claude -p` run, which
	// Claude Code refuses by itself at once), so there is nothing to say and
	// nothing is counted against the cooldown or the hour.
	Unattended func(sessionID string) bool

	sessions map[string]*session
	sent     []time.Time
}

// New returns rules with nothing pending.
func New(enabled func(Kind) bool) *Rules {
	return &Rules{Enabled: enabled, sessions: map[string]*session{}}
}

func (r *Rules) state(id string) *session {
	s := r.sessions[id]
	if s == nil {
		s = &session{lastSent: map[Kind]time.Time{}}
		r.sessions[id] = s
	}
	return s
}

// Observe takes one stored event and returns the alerts it causes now: an
// approval alert for a permission dialog, at most one per dialog.
func (r *Rules) Observe(ev event.Event, now time.Time) []Alert {
	if ev.SessionID == "" || now.Sub(ev.Ts) > freshFor {
		return nil
	}
	if ev.Kind == event.KindPermissionPrompt {
		// A subagent's dialog stops the session as surely as its own.
		s := r.state(ev.SessionID)
		s.stoppedAt = time.Time{}
		if !s.waitingSince.IsZero() {
			return nil // one message per wait
		}
		s.waitingSince = ev.Ts
		if r.Unattended != nil && r.Unattended(ev.SessionID) {
			return nil
		}
		out := r.emit(KindApproval, "", ev.SessionID, now)
		for i := range out {
			out[i].Question = ev.Tool == "AskUserQuestion"
			out[i].Trigger = ev
		}
		return out
	}
	if ev.Subagent() {
		// A subagent's work says nothing about whether the parent's turn
		// ended, but while one runs in the background the session is not
		// finished: Claude Code resumes the parent when it is done.
		r.state(ev.SessionID).heard(ev, now)
		return nil
	}
	s, ok := r.sessions[ev.SessionID]
	// A turn that failed (StopFailure: rate limit, overload, billing) has
	// ended as surely as one that stopped, and is the one the owner most
	// needs to hear about.
	if ev.Kind == event.KindAgentStop || ev.Kind == event.KindThrottle {
		s = r.state(ev.SessionID)
		s.waitingSince = time.Time{}
		failed := !s.stoppedAt.IsZero() && s.stop.Kind == event.KindThrottle
		s.stoppedAt = ev.Ts
		if !failed {
			s.stop = ev // a Stop right after a failure does not hide it
		}
		return nil
	}
	if !ok {
		return nil
	}
	// Anything the session does after a dialog answers it, and anything after
	// a Stop means somebody is there. Events stamped earlier are the
	// transcript catching up on what came before, and change nothing.
	if !s.waitingSince.IsZero() && ev.Ts.After(s.waitingSince) {
		s.waitingSince = time.Time{}
	}
	if !s.stoppedAt.IsZero() && ev.Ts.After(s.stoppedAt) {
		s.stoppedAt = time.Time{}
	}
	return nil
}

// QueuedDone is the end of a turn a queued message started: a finished alert
// at once rather than after a quiet minute, since the next message goes in
// straight after it and the minute never comes. Under the same switch,
// per-session cooldown and hourly cap as every alert, so a queue of short
// turns is one message every few minutes and the minute alert for the last
// one is not sent twice.
func (r *Rules) QueuedDone(ev event.Event, text string, now time.Time) []Alert {
	if ev.SessionID == "" || now.Sub(ev.Ts) > freshFor {
		return nil
	}
	if r.Hold != nil && ev.Kind == event.KindThrottle && r.Hold(ev.SessionID, ev) {
		return nil
	}
	out := r.emit(KindFinished, TurnNeed(ev), ev.SessionID, now)
	for i := range out {
		out[i].Trigger = ev
		out[i].Queued = text
	}
	return out
}

// Due returns the finished alerts whose minute has passed, and forgets
// sessions with nothing left to decide.
func (r *Rules) Due(now time.Time) []Alert {
	var out []Alert
	for id, s := range r.sessions {
		if !s.stoppedAt.IsZero() && now.Sub(s.stoppedAt) >= FinishedAfter && s.working(now) == 0 {
			s.stoppedAt = time.Time{}
			if r.Hold != nil && r.Hold(id, s.stop) {
				continue
			}
			for _, a := range r.emit(KindFinished, TurnNeed(s.stop), id, now) {
				a.Trigger = s.stop
				out = append(out, a)
			}
		}
		if s.waitingSince.IsZero() && s.stoppedAt.IsZero() && s.working(now) == 0 && r.quiet(s, now) {
			delete(r.sessions, id)
		}
	}
	return out
}

func (r *Rules) quiet(s *session, now time.Time) bool {
	for _, at := range s.lastSent {
		if now.Sub(at) < Cooldown {
			return false
		}
	}
	return true
}

// emit applies the switch, the per-session cooldown and the hourly cap.
func (r *Rules) emit(k Kind, need, id string, now time.Time) []Alert {
	if r.EnabledFor != nil {
		if !r.EnabledFor(k, need) {
			return nil
		}
	} else if r.Enabled != nil && !r.Enabled(k) {
		return nil
	}
	s := r.state(id)
	if at, ok := s.lastSent[k]; ok && now.Sub(at) < Cooldown {
		return nil
	}
	kept := r.sent[:0]
	for _, at := range r.sent {
		if now.Sub(at) < time.Hour {
			kept = append(kept, at)
		}
	}
	r.sent = kept
	if len(r.sent) >= HourlyCap {
		return nil
	}
	r.sent = append(r.sent, now)
	s.lastSent[k] = now
	return []Alert{{Kind: k, SessionID: id, LastThisHour: len(r.sent) == HourlyCap}}
}
