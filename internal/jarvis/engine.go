// Package jarvis is Jarvis as one conversation (ADR-128): the messages it
// writes first — the morning brief, a needs-you item, a batch of finished
// work — made deterministically from Caprock's own facts, no model and no
// tokens, and the words they are read in.
//
// The daemon hands the engine a Snapshot of what it knows (the Jarvis
// digest's needs and agents, the brief's facts) every few seconds; the
// engine compares it with the thread and writes the difference: a new item
// is one new message, a changed one is edited in place, one that went away
// is marked resolved where it stands. Nothing is posted twice.
package jarvis

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// Message kinds.
const (
	KindBrief = "brief"
	KindNeed  = "need"
	KindDone  = "done"
	KindSaid  = "said"
	KindReply = "reply"
)

// Need kinds (the digest's).
const (
	NeedPermission = "permission"
	NeedQuestion   = "question"
	NeedApproval   = "approval"
	NeedLoop       = "loop"
	NeedCI         = "ci"
)

// Question reasons: what a question need is.
const (
	ReasonDialog  = "dialog"
	ReasonPlan    = "plan"
	ReasonAsks    = "asks"
	ReasonStopped = "stopped"
)

const (
	// SnoozeFor is how long Not now puts an item off.
	SnoozeFor = time.Hour
	// DoneBatch is how long after a done message further finishes join it.
	DoneBatch = time.Minute
	// StaleNeed: an item waiting longer than this when first seen gets no
	// message of its own; the brief counts it.
	StaleNeed = 24 * time.Hour
	// resolveAfter is how many syncs in a row an item must be missing before
	// it is resolved, so a read between two states does not close and
	// reopen it.
	resolveAfter = 2
	// Quiet hours, local: nothing but needs-you is posted from QuietFrom to
	// QuietTo; the brief comes when they end, or from BriefEarliest when the
	// person opens Jarvis.
	QuietFrom     = 23
	QuietTo       = 7
	BriefEarliest = 6
	// doneMax bounds the items one done message lists.
	doneMax = 8
)

// Option is one answer a question dialog offers.
type Option struct {
	Label       string `json:"label"`
	Recommended bool   `json:"recommended,omitempty"`
	// Index is its place in the dialog (0-based), which is what answers it.
	Index int `json:"index"`
}

// Need is one item waiting on the person, as the digest has it.
type Need struct {
	Kind         string   `json:"kind"`
	Reason       string   `json:"reason,omitempty"`
	SessionID    string   `json:"session_id,omitempty"`
	Project      string   `json:"project,omitempty"`
	SessionTitle string   `json:"session_title,omitempty"`
	Title        string   `json:"title,omitempty"`
	Detail       string   `json:"detail,omitempty"`
	Tool         string   `json:"tool,omitempty"`
	Verb         string   `json:"verb,omitempty"`
	Target       string   `json:"target,omitempty"`
	Since        int64    `json:"since"`
	Controllable bool     `json:"controllable"`
	ApprovalID   string   `json:"approval_id,omitempty"`
	Options      []Option `json:"options,omitempty"`
	Other        bool     `json:"other,omitempty"`
	Dir          string   `json:"dir,omitempty"`
	Branch       string   `json:"branch,omitempty"`
	Workflow     string   `json:"workflow,omitempty"`
	Job          string   `json:"job,omitempty"`
	URL          string   `json:"url,omitempty"`
}

// Key is the item's identity: one message per key while it waits.
func (n Need) Key() string {
	id := n.SessionID
	switch n.Kind {
	case NeedApproval:
		id = n.ApprovalID
	case NeedCI:
		id = n.Project
	}
	return "need:" + n.Kind + ":" + id
}

// same says two readings of an item say the same thing to the person.
func (n Need) same(o Need) bool {
	a, _ := json.Marshal(n)
	b, _ := json.Marshal(o)
	return string(a) == string(b)
}

// Agent is one live session, as the digest has it.
type Agent struct {
	SessionID    string
	Project      string
	Title        string
	State        string // working, waiting, idle, stuck
	Controllable bool
	// LastLine is the last line of what it wrote at the end of its turn.
	LastLine string
}

// Ref is a finished session the brief names.
type Ref struct {
	SessionID string `json:"session_id"`
	Project   string `json:"project,omitempty"`
	Title     string `json:"title,omitempty"`
	Live      bool   `json:"live,omitempty"`
}

// Brief is the facts of the day's first message.
type Brief struct {
	// Day is the local day it is for (2006-01-02); Hour the local hour it
	// was written.
	Day  string `json:"day"`
	Hour int    `json:"hour"`
	// Overnight: the finished work reaches back past midnight.
	Overnight     bool    `json:"overnight,omitempty"`
	Finished      []Ref   `json:"finished"`
	FinishedCount int     `json:"finished_count"`
	Broken        []Need  `json:"broken"`
	SpendToday    float64 `json:"spend_today_usd"`
	SpendYest     float64 `json:"spend_yesterday_usd"`
	// Waiting counts the items with their own message below it; Older the
	// ones waiting over StaleNeed, which have none.
	Waiting int `json:"waiting"`
	Older   int `json:"older"`
}

// Snapshot is what the daemon knows, read once per sync.
type Snapshot struct {
	Needs  []Need
	Agents []Agent
	// Brief is filled by the daemon; Day, Hour, Waiting and Older are the
	// engine's.
	Brief Brief
}

// Finish is one finished turn a done message lists.
type Finish struct {
	SessionID string `json:"session_id"`
	Project   string `json:"project,omitempty"`
	Title     string `json:"title,omitempty"`
	LastLine  string `json:"last_line,omitempty"`
	At        int64  `json:"at"`
}

// NeedData is a needs-you message's data.
type NeedData struct {
	Need Need `json:"need"`
	// Acted is what the person pressed in Jarvis ("allow", "option", …) and
	// ActedLabel the option's label; Ended how the item went away: "acted",
	// "gone".
	Acted      string `json:"acted,omitempty"`
	ActedLabel string `json:"acted_label,omitempty"`
	Ended      string `json:"ended,omitempty"`
}

// DoneData is a done message's data.
type DoneData struct {
	Items []Finish `json:"items"`
}

// Thread is where the messages live (the store, or a test's map).
type Thread interface {
	Waiting(ctx context.Context) ([]store.JarvisMessage, error)
	ByKey(ctx context.Context, key string) (store.JarvisMessage, bool, error)
	LastOfKind(ctx context.Context, kind string) (store.JarvisMessage, bool, error)
	Put(ctx context.Context, m *store.JarvisMessage) error
}

// Engine keeps what one sync needs of the last: each agent's state (a
// finish is working turning idle) and how many syncs an item has been
// missing. It is safe for concurrent use; syncs run one at a time.
type Engine struct {
	mu      sync.Mutex
	seeded  bool
	states  map[string]string
	missing map[string]int
}

// NewEngine is an engine that has seen nothing yet: its first sync records
// the agents' states and posts no finish.
func NewEngine() *Engine {
	return &Engine{states: map[string]string{}, missing: map[string]int{}}
}

// Quiet says now is inside quiet hours.
func Quiet(now time.Time) bool {
	h := now.Hour()
	return h >= QuietFrom || h < QuietTo
}

// Sync writes the difference between snap and the thread, and returns the
// ids of the messages it wrote. opened is true when the person is looking at
// Jarvis (the brief may then come from BriefEarliest).
func (e *Engine) Sync(ctx context.Context, t Thread, now time.Time, snap Snapshot, opened bool) ([]int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var changed []int64
	put := func(m *store.JarvisMessage) error {
		m.UpdatedAt = now.UnixMilli()
		if err := t.Put(ctx, m); err != nil {
			return err
		}
		changed = append(changed, m.ID)
		return nil
	}

	// Needs: one message per key while it waits.
	waiting, err := t.Waiting(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*store.JarvisMessage{}
	for i := range waiting {
		byKey[waiting[i].Key] = &waiting[i]
	}
	seen := map[string]bool{}
	stale := 0
	for _, n := range snap.Needs {
		k := n.Key()
		if seen[k] {
			continue
		}
		seen[k] = true
		delete(e.missing, k)
		m := byKey[k]
		if m == nil {
			if n.Since > 0 && now.Sub(time.UnixMilli(n.Since)) > StaleNeed {
				stale++
				continue
			}
			data, _ := json.Marshal(NeedData{Need: n})
			nm := &store.JarvisMessage{At: now.UnixMilli(), Role: store.JarvisRoleJarvis, Kind: KindNeed, Key: k, Status: store.JarvisOpen,
				Data: string(data), Project: n.Project, SessionID: n.SessionID}
			if err := put(nm); err != nil {
				return nil, err
			}
			continue
		}
		var d NeedData
		_ = json.Unmarshal([]byte(m.Data), &d)
		dirty := false
		if !d.Need.same(n) {
			d.Need, dirty = n, true
		}
		if m.Status == store.JarvisSnoozed && !now.Before(time.UnixMilli(m.SnoozeUntil)) {
			// Back after Not now, still waiting: it comes down to the bottom.
			m.Status, m.SnoozeUntil, m.At, dirty = store.JarvisOpen, 0, now.UnixMilli(), true
		}
		if dirty {
			raw, _ := json.Marshal(d)
			m.Data = string(raw)
			if err := put(m); err != nil {
				return nil, err
			}
		}
	}
	for k, m := range byKey {
		if seen[k] {
			continue
		}
		e.missing[k]++
		if e.missing[k] < resolveAfter {
			continue
		}
		delete(e.missing, k)
		var d NeedData
		_ = json.Unmarshal([]byte(m.Data), &d)
		d.Ended = "gone"
		if d.Acted != "" {
			d.Ended = "acted"
		}
		raw, _ := json.Marshal(d)
		m.Data, m.Status, m.SnoozeUntil = string(raw), store.JarvisResolved, 0
		if err := put(m); err != nil {
			return nil, err
		}
	}

	// The brief: once a day, when quiet hours end, or earlier on a look.
	day := now.Format("2006-01-02")
	if h := now.Hour(); !Quiet(now) || (opened && h >= BriefEarliest && h < QuietFrom) {
		if _, found, err := t.ByKey(ctx, "brief:"+day); err != nil {
			return nil, err
		} else if !found {
			b := snap.Brief
			b.Day, b.Hour, b.Older = day, now.Hour(), stale
			b.Waiting = 0
			for _, n := range snap.Needs {
				if n.Since == 0 || now.Sub(time.UnixMilli(n.Since)) <= StaleNeed {
					b.Waiting++
				}
			}
			if b.Finished == nil {
				b.Finished = []Ref{}
			}
			if b.Broken == nil {
				b.Broken = []Need{}
			}
			raw, _ := json.Marshal(b)
			m := &store.JarvisMessage{At: now.UnixMilli(), Role: store.JarvisRoleJarvis, Kind: KindBrief, Key: "brief:" + day, Data: string(raw)}
			if err := put(m); err != nil {
				return nil, err
			}
		}
	}

	// Done: a turn of an agent Caprock started that went from working to
	// idle. Never in quiet hours (the brief covers the night).
	var finished []Finish
	next := map[string]string{}
	for _, a := range snap.Agents {
		next[a.SessionID] = a.State
		if !e.seeded || !a.Controllable || a.State != "idle" || e.states[a.SessionID] != "working" {
			continue
		}
		finished = append(finished, Finish{SessionID: a.SessionID, Project: a.Project, Title: a.Title, LastLine: a.LastLine, At: now.UnixMilli()})
	}
	e.states, e.seeded = next, true
	if len(finished) > 0 && !Quiet(now) {
		last, found, err := t.LastOfKind(ctx, KindDone)
		if err != nil {
			return nil, err
		}
		var d DoneData
		m := &store.JarvisMessage{At: now.UnixMilli(), Role: store.JarvisRoleJarvis, Kind: KindDone, Key: "done:" + itoa(now.UnixMilli())}
		if found && now.Sub(time.UnixMilli(last.At)) < DoneBatch {
			_ = json.Unmarshal([]byte(last.Data), &d)
			m = &last
		}
		for _, f := range finished {
			if len(d.Items) < doneMax && !hasFinish(d.Items, f.SessionID) {
				d.Items = append(d.Items, f)
			}
		}
		raw, _ := json.Marshal(d)
		m.Data = string(raw)
		if len(d.Items) == 1 {
			m.Project, m.SessionID = d.Items[0].Project, d.Items[0].SessionID
		} else {
			m.Project, m.SessionID = "", ""
		}
		if err := put(m); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

func hasFinish(list []Finish, id string) bool {
	for _, f := range list {
		if f.SessionID == id {
			return true
		}
	}
	return false
}

// Snooze puts a waiting item off for SnoozeFor; false when it no longer
// waits.
func Snooze(m *store.JarvisMessage, now time.Time) bool {
	if m.Kind != KindNeed || (m.Status != store.JarvisOpen && m.Status != store.JarvisSnoozed) {
		return false
	}
	m.Status, m.SnoozeUntil, m.UpdatedAt = store.JarvisSnoozed, now.Add(SnoozeFor).UnixMilli(), now.UnixMilli()
	return true
}

// Acted records what the person pressed on a waiting item in Jarvis, so it
// says so when the item goes away; label is an option's.
func Acted(m *store.JarvisMessage, action, label string, now time.Time) bool {
	if m.Kind != KindNeed {
		return false
	}
	var d NeedData
	_ = json.Unmarshal([]byte(m.Data), &d)
	d.Acted, d.ActedLabel = action, label
	raw, _ := json.Marshal(d)
	m.Data, m.UpdatedAt = string(raw), now.UnixMilli()
	return true
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
