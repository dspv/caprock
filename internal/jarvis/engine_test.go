package jarvis

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// memThread is a Thread in memory.
type memThread struct{ rows []store.JarvisMessage }

func (m *memThread) Waiting(context.Context) ([]store.JarvisMessage, error) {
	var out []store.JarvisMessage
	for _, r := range m.rows {
		if r.Status == store.JarvisOpen || r.Status == store.JarvisSnoozed {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memThread) ByKey(_ context.Context, key string) (store.JarvisMessage, bool, error) {
	for i := len(m.rows) - 1; i >= 0; i-- {
		if m.rows[i].Key == key {
			return m.rows[i], true, nil
		}
	}
	return store.JarvisMessage{}, false, nil
}

func (m *memThread) LastOfKind(_ context.Context, kind string) (store.JarvisMessage, bool, error) {
	for i := len(m.rows) - 1; i >= 0; i-- {
		if m.rows[i].Kind == kind {
			return m.rows[i], true, nil
		}
	}
	return store.JarvisMessage{}, false, nil
}

func (m *memThread) Put(_ context.Context, r *store.JarvisMessage) error {
	if r.ID == 0 {
		r.ID = int64(len(m.rows) + 1)
		m.rows = append(m.rows, *r)
		return nil
	}
	m.rows[r.ID-1] = *r
	return nil
}

func (m *memThread) kind(k string) []store.JarvisMessage {
	var out []store.JarvisMessage
	for _, r := range m.rows {
		if r.Kind == k {
			out = append(out, r)
		}
	}
	return out
}

// at is a local time on 2026-12-08.
func at(h, min int) time.Time { return time.Date(2026, 12, 8, h, min, 0, 0, time.Local) }

func perm(since time.Time) Need {
	return Need{Kind: NeedPermission, SessionID: "s1", Project: "web", Verb: "run", Target: "git push", Since: since.UnixMilli(), Controllable: true}
}

func step(t *testing.T, e *Engine, th *memThread, now time.Time, snap Snapshot, opened bool) []int64 {
	t.Helper()
	ids, err := e.Sync(context.Background(), th, now, snap, opened)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// The brief comes once a day: not in quiet hours, at their end, never twice.
func TestBriefOnceADay(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	step(t, e, th, at(5, 0), Snapshot{}, false)
	step(t, e, th, at(6, 30), Snapshot{}, false)
	if n := len(th.kind(KindBrief)); n != 0 {
		t.Fatalf("brief in quiet hours: %d", n)
	}
	step(t, e, th, at(7, 1), Snapshot{Brief: Brief{FinishedCount: 2, Finished: []Ref{{SessionID: "a", Title: "Fix"}}}}, false)
	step(t, e, th, at(9, 0), Snapshot{}, true)
	step(t, e, th, at(18, 0), Snapshot{}, false)
	briefs := th.kind(KindBrief)
	if len(briefs) != 1 || briefs[0].Key != "brief:2026-12-08" {
		t.Fatalf("briefs = %+v", briefs)
	}
	var b Brief
	_ = json.Unmarshal([]byte(briefs[0].Data), &b)
	if b.FinishedCount != 2 || b.Hour != 7 || b.Day != "2026-12-08" {
		t.Fatalf("brief data = %+v", b)
	}
	// The next day's comes the next morning.
	step(t, e, th, at(7, 0).AddDate(0, 0, 1), Snapshot{}, false)
	if n := len(th.kind(KindBrief)); n != 2 {
		t.Fatalf("second day: %d briefs", n)
	}
}

// Opening Jarvis from 06:00 brings the brief before quiet hours end.
func TestBriefOnOpen(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	step(t, e, th, at(5, 59), Snapshot{}, true)
	if n := len(th.kind(KindBrief)); n != 0 {
		t.Fatalf("brief before 06:00: %d", n)
	}
	step(t, e, th, at(6, 10), Snapshot{}, true)
	if n := len(th.kind(KindBrief)); n != 1 {
		t.Fatalf("brief on open at 06:10: %d", n)
	}
}

// A needs-you item is one message: edited in place when it changes, left
// alone when it does not, resolved where it stands when it goes away.
func TestNeedEditedInPlaceAndResolved(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	now := at(10, 0)
	n := perm(now.Add(-time.Minute))
	ids := step(t, e, th, now, Snapshot{Needs: []Need{n}}, false)
	needs := th.kind(KindNeed)
	if len(needs) != 1 || needs[0].Status != store.JarvisOpen || needs[0].Key != "need:permission:s1" {
		t.Fatalf("needs = %+v", needs)
	}
	// The brief came too (10:00): two messages written.
	if len(ids) != 2 {
		t.Fatalf("ids = %v", ids)
	}
	if ids := step(t, e, th, now.Add(5*time.Second), Snapshot{Needs: []Need{n}}, false); len(ids) != 0 {
		t.Fatalf("unchanged item rewritten: %v", ids)
	}
	n.Target = "git push --tags"
	step(t, e, th, now.Add(10*time.Second), Snapshot{Needs: []Need{n}}, false)
	needs = th.kind(KindNeed)
	if len(needs) != 1 {
		t.Fatalf("an edit made a second message: %d", len(needs))
	}
	var d NeedData
	_ = json.Unmarshal([]byte(needs[0].Data), &d)
	if d.Need.Target != "git push --tags" {
		t.Fatalf("not edited: %+v", d.Need)
	}
	// Gone for one read: still open. Gone for two: resolved, in place.
	step(t, e, th, now.Add(15*time.Second), Snapshot{}, false)
	if th.kind(KindNeed)[0].Status != store.JarvisOpen {
		t.Fatal("resolved after one missing read")
	}
	step(t, e, th, now.Add(20*time.Second), Snapshot{}, false)
	needs = th.kind(KindNeed)
	if len(needs) != 1 || needs[0].Status != store.JarvisResolved {
		t.Fatalf("not resolved: %+v", needs)
	}
	_ = json.Unmarshal([]byte(needs[0].Data), &d)
	if d.Ended != "gone" {
		t.Fatalf("ended = %q", d.Ended)
	}
	r := Render(needs[0], Voice{Lang: LangEN}, time.Local)
	if r.Note != "Answered in the terminal." || len(r.Actions) != 0 {
		t.Fatalf("resolved render = %+v", r)
	}
	// Asked again later: a new message.
	step(t, e, th, now.Add(time.Minute), Snapshot{Needs: []Need{perm(now.Add(time.Minute))}}, false)
	if n := len(th.kind(KindNeed)); n != 2 {
		t.Fatalf("asked again: %d messages", n)
	}
}

// What was pressed in Jarvis is what the resolved message says.
func TestNeedActedNote(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	now := at(10, 0)
	step(t, e, th, now, Snapshot{Needs: []Need{perm(now)}}, false)
	m := th.kind(KindNeed)[0]
	if !Acted(&m, "allow", "", now) {
		t.Fatal("not acted")
	}
	_ = th.Put(context.Background(), &m)
	step(t, e, th, now.Add(5*time.Second), Snapshot{}, false)
	step(t, e, th, now.Add(10*time.Second), Snapshot{}, false)
	r := Render(th.kind(KindNeed)[0], Voice{Lang: LangEN}, time.Local)
	if r.Note != "Allowed." {
		t.Fatalf("note = %q", r.Note)
	}
}

// Not now hides an item for an hour; it comes back, moved down, if it still
// waits, and resolves quietly if it went away meanwhile.
func TestSnooze(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	now := at(10, 0)
	n := perm(now)
	step(t, e, th, now, Snapshot{Needs: []Need{n}}, false)
	m := th.kind(KindNeed)[0]
	if !Snooze(&m, now.Add(time.Minute)) {
		t.Fatal("not snoozed")
	}
	_ = th.Put(context.Background(), &m)
	r := Render(m, Voice{Lang: LangEN}, time.Local)
	if r.Note == "" || len(r.Actions) != 0 {
		t.Fatalf("snoozed render = %+v", r)
	}
	step(t, e, th, now.Add(30*time.Minute), Snapshot{Needs: []Need{n}}, false)
	if s := th.kind(KindNeed)[0].Status; s != store.JarvisSnoozed {
		t.Fatalf("back too early: %s", s)
	}
	back := now.Add(61 * time.Minute)
	step(t, e, th, back, Snapshot{Needs: []Need{n}}, false)
	got := th.kind(KindNeed)
	if len(got) != 1 || got[0].Status != store.JarvisOpen || got[0].At != back.UnixMilli() {
		t.Fatalf("not back at the bottom: %+v", got)
	}
	// Snoozed and gone: resolved, no new message.
	m = got[0]
	Snooze(&m, back)
	_ = th.Put(context.Background(), &m)
	step(t, e, th, back.Add(time.Second), Snapshot{}, false)
	step(t, e, th, back.Add(2*time.Second), Snapshot{}, false)
	got = th.kind(KindNeed)
	if len(got) != 1 || got[0].Status != store.JarvisResolved {
		t.Fatalf("snoozed and gone: %+v", got)
	}
}

// An item waiting over a day when first seen gets no message; the brief
// counts it.
func TestStaleNeedCountedNotPosted(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	now := at(9, 0)
	old := perm(now.Add(-30 * time.Hour))
	step(t, e, th, now, Snapshot{Needs: []Need{old}}, false)
	if n := len(th.kind(KindNeed)); n != 0 {
		t.Fatalf("stale item posted: %d", n)
	}
	var b Brief
	_ = json.Unmarshal([]byte(th.kind(KindBrief)[0].Data), &b)
	if b.Older != 1 || b.Waiting != 0 {
		t.Fatalf("brief = %+v", b)
	}
}

func agent(id, state string) Agent {
	return Agent{SessionID: id, Project: "web", Title: "Task " + id, State: state, Controllable: true, LastLine: "All tests pass."}
}

// Finished turns within a minute are one done message; the first sync only
// records states; quiet hours post none; a session Caprock did not start
// posts none.
func TestDoneBatching(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	now := at(14, 0)
	// First sync: already idle agents are not "just finished".
	step(t, e, th, now, Snapshot{Agents: []Agent{agent("a", "working"), agent("b", "working"), agent("c", "idle")}}, false)
	if n := len(th.kind(KindDone)); n != 0 {
		t.Fatalf("done on the first sync: %d", n)
	}
	step(t, e, th, now.Add(5*time.Second), Snapshot{Agents: []Agent{agent("a", "idle"), agent("b", "working"), agent("c", "idle")}}, false)
	step(t, e, th, now.Add(30*time.Second), Snapshot{Agents: []Agent{agent("a", "idle"), agent("b", "idle"), agent("c", "idle")}}, false)
	done := th.kind(KindDone)
	if len(done) != 1 {
		t.Fatalf("two finishes within a minute: %d messages", len(done))
	}
	var d DoneData
	_ = json.Unmarshal([]byte(done[0].Data), &d)
	if len(d.Items) != 2 || d.Items[0].SessionID != "a" || d.Items[1].SessionID != "b" {
		t.Fatalf("items = %+v", d.Items)
	}
	r := Render(done[0], Voice{Lang: LangEN}, time.Local)
	if r.Text != "2 finished:" || len(r.Lines) != 2 || r.Lines[0].Text != "Task a (web) — All tests pass." {
		t.Fatalf("render = %+v", r)
	}
	// Later than a minute: a new message.
	step(t, e, th, now.Add(2*time.Minute), Snapshot{Agents: []Agent{agent("a", "working"), agent("b", "idle")}}, false)
	step(t, e, th, now.Add(3*time.Minute), Snapshot{Agents: []Agent{agent("a", "idle"), agent("b", "idle")}}, false)
	if n := len(th.kind(KindDone)); n != 2 {
		t.Fatalf("a later finish: %d messages", n)
	}
	one := Render(th.kind(KindDone)[1], Voice{Lang: LangEN}, time.Local)
	if one.Text != "Done: Task a (web)" || one.Detail != "All tests pass." || one.Actions[0].ID != "open" {
		t.Fatalf("one done = %+v", one)
	}
	// Not ours: nothing.
	theirs := agent("x", "working")
	theirs.Controllable = false
	step(t, e, th, now.Add(10*time.Minute), Snapshot{Agents: []Agent{theirs}}, false)
	theirs.State = "idle"
	step(t, e, th, now.Add(11*time.Minute), Snapshot{Agents: []Agent{theirs}}, false)
	if n := len(th.kind(KindDone)); n != 2 {
		t.Fatalf("a session Caprock did not start posted done: %d", n)
	}
}

// Quiet hours: needs-you still posts; done does not.
func TestQuietHours(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	night := at(23, 30)
	step(t, e, th, night, Snapshot{Agents: []Agent{agent("a", "working")}}, false)
	step(t, e, th, night.Add(5*time.Second), Snapshot{Agents: []Agent{agent("a", "idle")}, Needs: []Need{perm(night)}}, false)
	if n := len(th.kind(KindDone)); n != 0 {
		t.Fatalf("done in quiet hours: %d", n)
	}
	if n := len(th.kind(KindNeed)); n != 1 {
		t.Fatalf("needs-you in quiet hours: %d", n)
	}
	if n := len(th.kind(KindBrief)); n != 0 {
		t.Fatalf("brief in quiet hours: %d", n)
	}
	if !Quiet(at(2, 0)) || !Quiet(at(23, 0)) || Quiet(at(7, 0)) || Quiet(at(22, 59)) {
		t.Fatal("Quiet bounds")
	}
}

// A question with options: the recommended one first and starred, the
// original index kept; the Other row offers a reply box.
func TestQuestionOptions(t *testing.T) {
	e, th := NewEngine(), &memThread{}
	now := at(10, 0)
	q := Need{Kind: NeedQuestion, Reason: ReasonDialog, SessionID: "s2", Project: "api", Title: "Which database?", Since: now.UnixMilli(), Controllable: true, Other: true,
		Options: []Option{{Label: "SQLite", Index: 0}, {Label: "Postgres", Recommended: true, Index: 1}}}
	step(t, e, th, now, Snapshot{Needs: []Need{q}}, false)
	r := Render(th.kind(KindNeed)[0], Voice{Lang: LangEN}, time.Local)
	if len(r.Actions) != 3 || r.Actions[0].Label != "Postgres" || !r.Actions[0].Star || !r.Actions[0].Primary || *r.Actions[0].Option != 1 ||
		r.Actions[1].Label != "SQLite" || *r.Actions[1].Option != 0 || r.Actions[2].ID != "not_now" || !r.Reply {
		t.Fatalf("question render = %+v", r)
	}
	// A session Caprock did not start: Open only, and the note says why.
	q.Controllable = false
	q.SessionID = "s3"
	step(t, e, th, now.Add(5*time.Second), Snapshot{Needs: []Need{q}}, false)
	r = Render(th.kind(KindNeed)[1], Voice{Lang: LangEN}, time.Local)
	if r.Actions[0].ID != "open" || r.Note == "" || r.Reply {
		t.Fatalf("not ours = %+v", r)
	}
}
