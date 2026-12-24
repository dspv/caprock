package liveshare

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/teamapi"
)

// Correcting a session and handing it between people (ADR-131, phases 2 and
// 3). Three rules hold everywhere below:
//
//   - only a person the team's server confirmed can have a right; a typed name
//     never can;
//   - a right is checked when an input is applied, under the lock that takes
//     rights away, and what is still queued goes with the right;
//   - an input is written to the log, under its person's name, before it is
//     applied.

// Rights beyond watching.
const (
	RightSuggest = "suggest" // a message the owner sends or drops
	RightControl = "control" // send a message, answer Yes or No, drive
)

const (
	// maxText is the longest message somebody may write, in bytes.
	maxText = 8 << 10
	// maxWaiting bounds one person's suggestions, and their messages queued.
	maxWaiting = 5
	// applyTimeout bounds handing one input to the session.
	applyTimeout = 15 * time.Second
)

// What the log says was done.
const (
	ActShared    = "shared"
	ActJoined    = "joined"
	ActRemoved   = "removed"
	ActRight     = "right"  // Text: "suggest", "control" or "watch"
	ActDriver    = "driver" // Target: who drives now, "" the owner
	ActSuggested = "suggested"
	ActAccepted  = "accepted" // the owner sent Target's suggestion
	ActDropped   = "dropped"
	ActSaid      = "said"
	ActAllowed   = "allowed"
	ActDenied    = "denied"
	ActFailed    = "failed" // the input logged just before did not reach the session
)

// Errors of the owner's side.
var (
	ErrNoTeam    = errors.New("rights are given to people of your team: join its Caprock Teams server first")
	ErrNotMember = errors.New("a typed name is not proof of who this is: ask them to open the link from their own Caprock, as a member of your team")
	ErrCantType  = errors.New("caprock did not start this session, so nobody can type into it from here")
	ErrRight     = errors.New("a right is \"suggest\", \"control\" or \"\"")
	ErrNoControl = errors.New("only somebody who can control the session can drive it")
)

// Member is a person the team's server confirmed. Pass is the pass's id.
type Member struct{ ID, Name, Pass, Team string }

// Team is this computer's team, when it has one.
type Team interface {
	// Joined names this computer's membership now, "" for none; joining
	// again, even the same team, is another one.
	Joined() string
	CheckPass(ctx context.Context, pass, link string) (teamapi.PassClaims, error)
}

// Hands is what a Source can also do to a session it may type into.
type Hands interface {
	// LiveCanType is false for a session Caprock did not start (rule 7).
	LiveCanType(session string) bool
	// LiveSay hands over one whole message under a person's name; queued is
	// its id while it waits for the turn to end, 0 when it went in.
	LiveSay(ctx context.Context, session, name, text string) (queued int64, err error)
	LiveWithdraw(ctx context.Context, session string, queued int64) error
	// LiveAnswer says Yes or No to the permission question prompt names, and
	// fails when the session no longer shows it.
	LiveAnswer(ctx context.Context, session, prompt string, allow bool) error
}

// Entry is one line of the log. Name "" is the owner.
type Entry struct {
	At                   time.Time
	Share, Session       string
	Name, Member         string
	Action, Target, Text string
}

// Suggestion is a message that waits for the owner.
type Suggestion struct {
	ID     string `json:"id"`
	Viewer string `json:"viewer"`
	Name   string `json:"name"`
	Text   string `json:"text"`
	At     int64  `json:"at"` // unix ms
}

// You is what one viewer may do now.
type You struct {
	Member bool   `json:"member,omitempty"`
	Right  string `json:"right,omitempty"`
	// MayType says a message or an answer from this person is taken now:
	// they control, and nobody else drives.
	MayType bool `json:"may_type,omitempty"`
	Driving bool `json:"driving,omitempty"`
	// Driver names who drives, "" the owner; only for somebody with control.
	Driver string `json:"driver,omitempty"`
	// Pass is who the driver may hand the place to.
	Pass []Person `json:"pass,omitempty"`
	// Waiting are this person's suggestions the owner has not decided on.
	Waiting []string `json:"waiting,omitempty"`
}

// Person is one of the others, by the name the team confirmed.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// team is this computer's membership now, "" for none.
func (m *Manager) team() string {
	if m.opt.Team == nil {
		return ""
	}
	return m.opt.Team.Joined()
}

// confirmedLocked says the team this computer is in now vouched for v. One
// that vouched before this computer left it does not count.
func (l *link) confirmedLocked(v *viewer) bool {
	return v != nil && v.Member != "" && v.Team != "" && v.Team == l.m.team()
}

func (m *Manager) hands() Hands {
	h, _ := m.src.(Hands)
	return h
}

func (m *Manager) canType(session string) bool {
	h := m.hands()
	return h != nil && h.LiveCanType(session)
}

func (l *link) fingerprint() string {
	return teamapi.LinkFingerprint(l.keys.HostID(), l.keys.StaticPublic())
}

func (m *Manager) checkPass(ctx context.Context, pass, link string) (Member, error) {
	team := m.team()
	if team == "" {
		return Member{}, ErrNoTeam
	}
	ctx, cancel := context.WithTimeout(ctx, applyTimeout)
	defer cancel()
	c, err := m.opt.Team.CheckPass(ctx, pass, link)
	if err == nil && cleanName(c.Name) == "" {
		err = teamapi.ErrPass
	}
	return Member{ID: c.Member, Name: c.Name, Pass: c.ID, Team: team}, err
}

// note logs what is not an input; an input's own record is record.
func (m *Manager) note(r record, who *viewer, action, target, text string) {
	if err := m.record(r, who, action, target, text); err != nil {
		m.log.Warn("could not write the live links' log", "component", "liveshare", "action", action, "err", err)
	}
}

func (m *Manager) record(r record, who *viewer, action, target, text string) error {
	if m.opt.Record == nil {
		return nil
	}
	e := Entry{At: m.opt.Now(), Share: r.ID, Session: r.Session, Action: action, Target: target, Text: text}
	if who != nil {
		e.Name, e.Member = who.Name, who.Member
	}
	return m.opt.Record(e)
}

func (l *link) viewerLocked(id string) *viewer {
	for i := range l.rec.Viewers {
		if l.rec.Viewers[i].ID == id {
			return &l.rec.Viewers[i]
		}
	}
	return nil
}

func (l *link) wakeLocked() {
	for st := range l.streams {
		st.wake()
	}
}

// rightLocked is what v may do now. Nothing once this computer has left the
// team that vouched for them.
func (l *link) rightLocked(v *viewer) string {
	if !l.confirmedLocked(v) {
		return ""
	}
	return v.Right
}

func (l *link) mayTypeLocked(v *viewer) bool {
	return l.rightLocked(v) == RightControl && (l.rec.Driver == "" || l.rec.Driver == v.ID)
}

// setRightLocked changes a right and answers the queued messages that go with
// it. Losing control gives the driver's place back to the owner, and losing
// every right drops what waits for them.
func (l *link) setRightLocked(v *viewer, right string) []int64 {
	v.Right = right
	if right == "" {
		l.rec.Suggestions = slices.DeleteFunc(l.rec.Suggestions, func(s Suggestion) bool { return s.Viewer == v.ID })
	}
	if right == RightControl {
		return nil
	}
	if l.rec.Driver == v.ID {
		l.rec.Driver = ""
	}
	q := v.Queued
	v.Queued = nil
	return q
}

func (l *link) dropRightsLocked() []int64 {
	var q []int64
	for i := range l.rec.Viewers {
		q = append(q, l.setRightLocked(&l.rec.Viewers[i], "")...)
	}
	return q
}

// withdraw takes messages still waiting out of the session's queue, off the
// caller's lock: one that went in already is not there any more.
func (m *Manager) withdraw(session string, ids []int64) {
	h := m.hands()
	if len(ids) == 0 || h == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), applyTimeout)
		defer cancel()
		for _, id := range ids {
			_ = h.LiveWithdraw(ctx, session, id)
		}
	}()
}

func (l *link) youLocked(id string) You {
	v := l.viewerLocked(id)
	if v == nil {
		return You{}
	}
	y := You{Member: l.confirmedLocked(v), Right: l.rightLocked(v), MayType: l.mayTypeLocked(v)}
	for _, s := range l.rec.Suggestions {
		if s.Viewer == id {
			y.Waiting = append(y.Waiting, s.Text)
		}
	}
	if y.Right != RightControl {
		return y
	}
	y.Driving = l.rec.Driver == id
	if d := l.viewerLocked(l.rec.Driver); d != nil {
		y.Driver = d.Name
	}
	if y.Driving {
		for i := range l.rec.Viewers {
			if o := &l.rec.Viewers[i]; o.ID != id && l.rightLocked(o) == RightControl {
				y.Pass = append(y.Pass, Person{ID: o.ID, Name: o.Name})
			}
		}
	}
	return y
}

// changedLocked saves, and tells the owner's list and everybody watching.
func (l *link) changedLocked() error {
	err := l.m.saveLocked()
	l.wakeLocked()
	l.m.opt.Changed()
	return err
}

// SetRight gives a confirmed person a right, or takes it away ("").
func (m *Manager) SetRight(id, viewerID, right string) (Share, error) {
	if right != "" && right != RightSuggest && right != RightControl {
		return Share{}, ErrRight
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.links[id]
	if l == nil {
		return Share{}, ErrNotFound
	}
	v := l.viewerLocked(viewerID)
	switch {
	case v == nil:
		return Share{}, ErrNotFound
	case right == "":
	case m.team() == "":
		return Share{}, ErrNoTeam
	case !l.confirmedLocked(v):
		return Share{}, ErrNotMember
	case !m.canType(l.rec.Session):
		return Share{}, ErrCantType
	}
	m.withdraw(l.rec.Session, l.setRightLocked(v, right))
	word := right
	if word == "" {
		word = "watch"
	}
	m.note(l.rec, nil, ActRight, v.Name, word)
	err := l.changedLocked()
	return l.viewLocked(), err
}

// SetDriver passes the driver's place to a viewer who can control, or takes
// it back (""). What the others still have queued is withdrawn: one driver.
func (m *Manager) SetDriver(id, viewerID string) (Share, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.links[id]
	if l == nil {
		return Share{}, ErrNotFound
	}
	if err := l.driveLocked(nil, viewerID); err != nil {
		return Share{}, err
	}
	err := l.changedLocked()
	return l.viewLocked(), err
}

// driveLocked moves the place; by is who does it, nil the owner.
func (l *link) driveLocked(by *viewer, to string) error {
	name := ""
	if to != "" {
		v := l.viewerLocked(to)
		if l.rightLocked(v) != RightControl {
			return ErrNoControl
		}
		name = v.Name
	}
	was := l.rec.Driver
	if was == to {
		return nil
	}
	l.rec.Driver = to
	var q []int64
	for i := range l.rec.Viewers {
		// Handing over to somebody quiets the rest; the owner taking the
		// place back quiets the one who had it.
		if v := &l.rec.Viewers[i]; v.ID != to && (to != "" || v.ID == was) {
			q = append(q, v.Queued...)
			v.Queued = nil
		}
	}
	l.m.withdraw(l.rec.Session, q)
	l.m.note(l.rec, by, ActDriver, name, "")
	return nil
}

// Decide sends a suggestion to the session under its author's name, or drops
// it.
func (m *Manager) Decide(ctx context.Context, id, suggestion string, send bool) (Share, error) {
	m.mu.Lock()
	l := m.links[id]
	at := -1
	if l != nil {
		at = slices.IndexFunc(l.rec.Suggestions, func(s Suggestion) bool { return s.ID == suggestion })
	}
	if at < 0 {
		m.mu.Unlock()
		return Share{}, ErrNotFound
	}
	s := l.rec.Suggestions[at]
	// Taken off first: two clicks cannot send it twice.
	l.rec.Suggestions = slices.Delete(slices.Clone(l.rec.Suggestions), at, at+1)
	action := ActDropped
	if send {
		action = ActAccepted
	}
	rec := l.rec
	err := m.record(rec, nil, action, s.Name, s.Text)
	h := m.hands()
	m.mu.Unlock()
	if send && err == nil {
		if h == nil {
			err = ErrCantType
		} else {
			// The owner sent it: from here it is theirs, and stays queued
			// whatever happens to its author's right.
			_, err = h.LiveSay(ctx, rec.Session, s.Name, s.Text)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.links[id] != l {
		return Share{}, ErrNotFound
	}
	if err != nil {
		if send {
			m.note(l.rec, nil, ActFailed, s.Name, "")
		}
		if l.rightLocked(l.viewerLocked(s.Viewer)) != "" {
			l.rec.Suggestions = append([]Suggestion{s}, l.rec.Suggestions...)
		}
		_ = l.changedLocked()
		return Share{}, err
	}
	err = l.changedLocked()
	return l.viewLocked(), err
}

// refuseRight answers an input from somebody who may not make it: "right", or
// "driving" when somebody else has the place.
func (l *link) refuseRightLocked(w http.ResponseWriter, v *viewer) {
	if l.rightLocked(v) == RightControl {
		refuse(w, http.StatusConflict, "driving")
		return
	}
	refuse(w, http.StatusForbidden, "right")
}

func readInput(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*maxText)).Decode(v); err != nil {
		refuse(w, http.StatusBadRequest, "input")
		return false
	}
	return true
}

// handleSay is POST /v1/watch/say {text}: a suggestion from somebody who may
// suggest, a message from somebody who may type now.
func (l *link) handleSay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if !readInput(w, r, &req) {
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" || len(text) > maxText || !utf8.ValidString(text) || strings.ContainsFunc(text, isControl) {
		refuse(w, http.StatusBadRequest, "input")
		return
	}
	m := l.m
	m.mu.Lock()
	v, why := l.admitLocked(r)
	if v == nil {
		m.mu.Unlock()
		refuse(w, statusOf(why), why)
		return
	}
	if l.rightLocked(v) == RightSuggest {
		defer m.mu.Unlock()
		mine := 0
		for _, s := range l.rec.Suggestions {
			if s.Viewer == v.ID {
				mine++
			}
		}
		if mine >= maxWaiting {
			refuse(w, http.StatusTooManyRequests, "waiting")
			return
		}
		if err := m.record(l.rec, v, ActSuggested, "", text); err != nil {
			refuse(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		l.rec.Suggestions = append(l.rec.Suggestions, Suggestion{ID: randomID(9), Viewer: v.ID, Name: v.Name, Text: text, At: m.opt.Now().UnixMilli()})
		_ = l.changedLocked()
		answer(w, http.StatusOK, map[string]string{"state": "suggested"})
		return
	}
	h := m.hands()
	if !l.mayTypeLocked(v) || h == nil {
		defer m.mu.Unlock()
		l.refuseRightLocked(w, v)
		return
	}
	if len(v.Queued) >= 4*maxWaiting {
		// Ids of messages that went in are never told: the oldest go.
		v.Queued = v.Queued[len(v.Queued)-maxWaiting:]
	}
	who, rec := *v, l.rec
	err := m.record(rec, &who, ActSaid, "", text)
	m.mu.Unlock()
	if err != nil {
		refuse(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), applyTimeout)
	defer cancel()
	queued, err := h.LiveSay(ctx, rec.Session, who.Name, text)
	if err != nil {
		m.note(rec, &who, ActFailed, "", "")
		m.log.Info("a viewer's message did not reach the session", "component", "liveshare", "err", err)
		refuse(w, http.StatusConflict, "session")
		return
	}
	state := "sent"
	if queued != 0 {
		state = "queued"
		m.mu.Lock()
		// The right may have gone while the message was handed over.
		if v := l.viewerLocked(who.ID); l.ended == "" && l.mayTypeLocked(v) {
			v.Queued = append(v.Queued, queued)
			_ = m.saveLocked()
		} else {
			m.withdraw(rec.Session, []int64{queued})
		}
		m.mu.Unlock()
	}
	answer(w, http.StatusOK, map[string]string{"state": state})
}

// isControl is a character no message needs: a terminal could act on it.
func isControl(r rune) bool { return (r < 0x20 && r != '\n' && r != '\t') || (r >= 0x7f && r < 0xa0) }

// handleAnswer is POST /v1/watch/answer {prompt, allow}: Yes or No to the
// permission question the person sees. Yes only when they see all of it.
func (l *link) handleAnswer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Prompt string `json:"prompt"`
		Allow  bool   `json:"allow"`
	}
	if !readInput(w, r, &req) {
		return
	}
	m := l.m
	m.mu.Lock()
	v, why := l.admitLocked(r)
	h := m.hands()
	switch {
	case v == nil:
		m.mu.Unlock()
		refuse(w, statusOf(why), why)
		return
	case !l.mayTypeLocked(v) || h == nil:
		defer m.mu.Unlock()
		l.refuseRightLocked(w, v)
		return
	}
	id, rec, src := v.ID, l.rec, m.src
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), applyTimeout)
	defer cancel()
	st, err := src.LiveState(ctx, rec.Session, rec.History)
	if err != nil || st.Waiting == nil || st.Waiting.Prompt == "" || st.Waiting.Prompt != req.Prompt {
		refuse(w, http.StatusConflict, "gone")
		return
	}
	if req.Allow && !st.Waiting.Whole {
		refuse(w, http.StatusForbidden, "partly")
		return
	}
	action := ActDenied
	if req.Allow {
		action = ActAllowed
	}
	// Reading the question took time: the right is checked again, last.
	m.mu.Lock()
	v = l.viewerLocked(id)
	if why := l.liveLocked(); why != "" {
		m.mu.Unlock()
		refuse(w, statusOf(why), why)
		return
	}
	if !l.mayTypeLocked(v) {
		defer m.mu.Unlock()
		l.refuseRightLocked(w, v)
		return
	}
	who := *v
	err = m.record(rec, &who, action, "", strings.TrimSpace(st.Waiting.Tool+" "+st.Waiting.Detail))
	m.mu.Unlock()
	if err != nil {
		refuse(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	if err := h.LiveAnswer(ctx, rec.Session, req.Prompt, req.Allow); err != nil {
		m.note(rec, &who, ActFailed, "", "")
		refuse(w, http.StatusConflict, "gone")
		return
	}
	answer(w, http.StatusOK, map[string]string{"state": "answered"})
}

// handleDriver is POST /v1/watch/driver {to}: whoever drives hands the place
// to another person with control, or back to the owner ("").
func (l *link) handleDriver(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To string `json:"to"`
	}
	if !readInput(w, r, &req) {
		return
	}
	m := l.m
	m.mu.Lock()
	defer m.mu.Unlock()
	v, why := l.admitLocked(r)
	if v == nil {
		refuse(w, statusOf(why), why)
		return
	}
	if l.rec.Driver != v.ID || l.rightLocked(v) != RightControl {
		refuse(w, http.StatusForbidden, "right")
		return
	}
	if err := l.driveLocked(v, req.To); err != nil {
		refuse(w, http.StatusConflict, "right")
		return
	}
	_ = l.changedLocked()
	answer(w, http.StatusOK, map[string]string{"state": "passed"})
}

// Page is the address of the page this computer's links open.
func (m *Manager) Page() string {
	_, app := m.opt.Relay()
	return strings.TrimRight(app, "/")
}
