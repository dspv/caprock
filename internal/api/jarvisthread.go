package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/jarvis"
	"github.com/dspv/caprock/internal/store"
)

// Jarvis as one conversation (ADR-128, .ai/03-contracts.md § Jarvis thread):
// the daemon syncs the thread with the digest every few seconds
// (JarvisSync, from the daemon's loop and on every read of the thread), so
// Jarvis writes first — the morning brief, a needs-you item, finished work —
// and the computer and the phone read the same stored thread, live through a
// `jarvis` frame. The person writes back through POST /v1/jarvis/say.

const (
	// jarvisOpenSync: a read of the thread syncs first, unless one ran this
	// recently (a screen and a phone reading at once).
	jarvisOpenSync = 2 * time.Second
	// jarvisInferEvery is how long an inference of the person's voice is
	// kept; jarvisInferPrompts how many of their prompts it reads.
	jarvisInferEvery   = 6 * time.Hour
	jarvisInferPrompts = 400
	// jarvisSayRunes bounds what the person writes.
	jarvisSayRunes = 4000
	// metaJarvisVoice is the voice the person chose, as JSON; "" lets the
	// inference decide.
	metaJarvisVoice = "jarvis_voice"
)

// JarvisBrain answers plain text written to Jarvis — the person's own agent,
// opt-in, the step after this one (ADR-128). nil: Jarvis says it cannot
// read plain text yet and how to address a project.
type JarvisBrain interface {
	// Reply is Jarvis's answer to text, as the facts of a reply message;
	// ok false leaves the deterministic reply.
	Reply(ctx context.Context, text string) (said jarvis.Said, ok bool)
}

type jarvisThreadState struct {
	once     sync.Once
	eng      *jarvis.Engine
	mu       sync.Mutex // one sync or write at a time
	lastSync time.Time

	voiceMu    sync.Mutex
	inferred   *jarvis.Inferred
	inferredAt time.Time

	brain JarvisBrain
}

func (s *Server) jarvisEngine() *jarvis.Engine {
	s.jthread.once.Do(func() { s.jthread.eng = jarvis.NewEngine() })
	return s.jthread.eng
}

// storeThread is the engine's Thread over the database.
type storeThread struct{ q store.Querier }

func (t storeThread) Waiting(ctx context.Context) ([]store.JarvisMessage, error) {
	return store.JarvisWaiting(ctx, t.q)
}
func (t storeThread) ByKey(ctx context.Context, key string) (store.JarvisMessage, bool, error) {
	return store.JarvisByKey(ctx, t.q, key)
}
func (t storeThread) LastOfKind(ctx context.Context, kind string) (store.JarvisMessage, bool, error) {
	return store.JarvisLastOfKind(ctx, t.q, kind)
}
func (t storeThread) Put(ctx context.Context, m *store.JarvisMessage) error {
	return store.PutJarvisMessage(ctx, t.q, m)
}

// JarvisSync brings the thread up to date with the digest: what needs the
// person, what finished, the day's brief. opened is true when the person is
// looking at Jarvis.
func (s *Server) JarvisSync(ctx context.Context, opened bool) error {
	s.jthread.mu.Lock()
	defer s.jthread.mu.Unlock()
	now := s.d.Now()
	if opened && now.Sub(s.jthread.lastSync) < jarvisOpenSync && !now.Before(s.jthread.lastSync) {
		return nil
	}
	d, err := s.Jarvis(ctx)
	if err != nil {
		return err
	}
	ids, err := s.jarvisEngine().Sync(ctx, storeThread{s.d.Store.DB()}, now, jarvisSnapshot(d, now), opened)
	s.jthread.lastSync = now
	if err != nil {
		return err
	}
	s.publishJarvis(ids...)
	return nil
}

func (s *Server) publishJarvis(ids ...int64) {
	if len(ids) == 0 || s.d.Bus == nil {
		return
	}
	s.d.Bus.Publish(bus.Frame{Type: bus.FrameJarvis, Data: map[string]any{"ids": ids}})
}

// jarvisSnapshot is the digest as the engine reads it.
func jarvisSnapshot(d JarvisDigest, now time.Time) jarvis.Snapshot {
	var snap jarvis.Snapshot
	for _, n := range d.NeedsYou {
		snap.Needs = append(snap.Needs, jarvisNeedOf(n))
	}
	for _, a := range d.Agents {
		snap.Agents = append(snap.Agents, jarvis.Agent{SessionID: a.SessionID, Project: a.Project, Title: a.Title, State: a.State,
			Controllable: a.Controllable, LastLine: a.LastLine})
	}
	b := d.Brief
	y, m, day := now.Date()
	midnight := time.Date(y, m, day, 0, 0, 0, 0, now.Location())
	snap.Brief = jarvis.Brief{Overnight: b.Since > 0 && b.Since < midnight.UnixMilli(), FinishedCount: b.FinishedCount,
		SpendToday: b.SpendTodayUSD, SpendYest: b.SpendYesterdayUSD, Finished: []jarvis.Ref{}, Broken: []jarvis.Need{}}
	for _, f := range b.Finished {
		snap.Brief.Finished = append(snap.Brief.Finished, jarvis.Ref{SessionID: f.SessionID, Project: f.Project, Title: f.Title, Live: f.Live})
	}
	for _, n := range d.NeedsYou {
		if n.Kind == NeedsCI {
			snap.Brief.Broken = append(snap.Brief.Broken, jarvisNeedOf(n))
		}
	}
	return snap
}

func jarvisNeedOf(n JarvisNeed) jarvis.Need {
	out := jarvis.Need{Kind: n.Kind, Reason: n.Reason, SessionID: n.SessionID, Project: n.Project, SessionTitle: n.SessionTitle,
		Title: n.Title, Detail: n.Detail, Tool: n.Tool, Verb: n.Verb, Target: n.Target, Since: n.Since, Controllable: n.Controllable,
		ApprovalID: n.ApprovalID, Other: n.Other, Dir: n.Dir, Branch: n.Branch, Workflow: n.Workflow, Job: n.Job, URL: n.URL}
	for _, o := range n.Options {
		out.Options = append(out.Options, jarvis.Option{Label: o.Label, Recommended: o.Recommended, Index: o.Index})
	}
	return out
}

// JarvisThreadView is GET /v1/jarvis/thread.
type JarvisThreadView struct {
	Messages []jarvis.Message  `json:"messages"`
	Voice    jarvis.Voice      `json:"voice"`
	Strings  map[string]string `json:"strings"`
}

func (s *Server) handleJarvisThread(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := s.JarvisSync(ctx, true); err != nil {
		s.fail(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := store.JarvisThread(ctx, s.d.Store.DB(), limit)
	if err != nil {
		s.fail(w, err)
		return
	}
	v := s.jarvisVoice(ctx)
	loc := s.d.Now().Location()
	out := JarvisThreadView{Messages: make([]jarvis.Message, 0, len(rows)), Voice: v, Strings: jarvis.Strings(v)}
	for _, m := range rows {
		out.Messages = append(out.Messages, jarvis.Render(m, v, loc))
	}
	writeJSON(w, http.StatusOK, out)
}

// jarvisMessage reads the {id} of a thread route; it writes the error.
func (s *Server) jarvisMessage(w http.ResponseWriter, r *http.Request) (store.JarvisMessage, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		s.failCode(w, http.StatusBadRequest, errors.New("id must be a message id"))
		return store.JarvisMessage{}, false
	}
	m, found, err := store.JarvisMessageByID(r.Context(), s.d.Store.DB(), id)
	if err != nil {
		s.fail(w, err)
		return m, false
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return m, false
	}
	return m, true
}

// POST /v1/jarvis/thread/{id}/notnow: put a waiting item off for an hour.
func (s *Server) handleJarvisNotNow(w http.ResponseWriter, r *http.Request) {
	s.jthread.mu.Lock()
	defer s.jthread.mu.Unlock()
	m, ok := s.jarvisMessage(w, r)
	if !ok {
		return
	}
	if !jarvis.Snooze(&m, s.d.Now()) {
		s.failCode(w, http.StatusConflict, errors.New("it no longer waits"))
		return
	}
	if err := store.PutJarvisMessage(r.Context(), s.d.Store.DB(), &m); err != nil {
		s.fail(w, err)
		return
	}
	s.publishJarvis(m.ID)
	writeJSON(w, http.StatusOK, map[string]any{"id": m.ID, "snooze_until": m.SnoozeUntil})
}

// POST /v1/jarvis/thread/{id}/acted {action, label?}: what the person
// pressed on a waiting item, so the message says so when it goes away. The
// action itself went through its own route (the permission answer, the
// queue, the task approvals, the stop signal).
func (s *Server) handleJarvisActed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
		Label  string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("body must be {action, label?}"))
		return
	}
	switch in.Action {
	case "allow", "deny", "option", "reply", "continue", "approve", "reject", "stop", "hand_off":
	default:
		s.failCode(w, http.StatusBadRequest, errors.New("unknown action"))
		return
	}
	s.jthread.mu.Lock()
	defer s.jthread.mu.Unlock()
	m, ok := s.jarvisMessage(w, r)
	if !ok {
		return
	}
	if !jarvis.Acted(&m, in.Action, oneLine(in.Label, jarvisTitleRunes), s.d.Now()) {
		s.failCode(w, http.StatusConflict, errors.New("not a waiting item"))
		return
	}
	if err := store.PutJarvisMessage(r.Context(), s.d.Store.DB(), &m); err != nil {
		s.fail(w, err)
		return
	}
	s.publishJarvis(m.ID)
	writeJSON(w, http.StatusOK, map[string]any{"id": m.ID})
}

// POST /v1/jarvis/say {text, outcome?, project?, session_id?, title?, of?,
// note?}: what the person wrote, and Jarvis's reply. The screen routes an
// `@project text` itself, as the command line always has (the project's live
// agent Caprock started through its queue, else a new session in its folder,
// with the start form's agent, mode and consent) and sends the outcome; text
// without one is plain text, which the brain answers when there is one.
func (s *Server) handleJarvisSay(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
		jarvis.Said
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("body must be {text, outcome?}"))
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > jarvisSayRunes {
		s.failCode(w, http.StatusBadRequest, errors.New("text must be 1 to 4000 characters"))
		return
	}
	switch in.Outcome {
	case "", "queued", "started", "error", "hint":
	default:
		s.failCode(w, http.StatusBadRequest, errors.New("unknown outcome"))
		return
	}
	said := in.Said
	said.Note = oneLine(said.Note, jarvisDetailRunes)
	ctx := r.Context()
	if said.Outcome == "" && s.jthread.brain != nil {
		if b, ok := s.jthread.brain.Reply(ctx, text); ok {
			said = b
		}
	}
	s.jthread.mu.Lock()
	defer s.jthread.mu.Unlock()
	now := s.d.Now().UnixMilli()
	raw, _ := json.Marshal(said)
	user := store.JarvisMessage{At: now, UpdatedAt: now, Role: store.JarvisRoleUser, Kind: jarvis.KindSaid, Text: text, Data: string(raw), Project: said.Project}
	reply := store.JarvisMessage{At: now, UpdatedAt: now, Role: store.JarvisRoleJarvis, Kind: jarvis.KindReply, Data: string(raw), Project: said.Project, SessionID: said.SessionID}
	db := s.d.Store.DB()
	if err := store.PutJarvisMessage(ctx, db, &user); err != nil {
		s.fail(w, err)
		return
	}
	if err := store.PutJarvisMessage(ctx, db, &reply); err != nil {
		s.fail(w, err)
		return
	}
	s.publishJarvis(user.ID, reply.ID)
	v := s.jarvisVoice(ctx)
	loc := s.d.Now().Location()
	writeJSON(w, http.StatusOK, map[string]any{"messages": []jarvis.Message{jarvis.Render(user, v, loc), jarvis.Render(reply, v, loc)}})
}

// JarvisVoiceView is GET /v1/jarvis/voice.
type JarvisVoiceView struct {
	// Voice is what Jarvis speaks in: the person's choice, else the inferred.
	Voice jarvis.Voice `json:"voice"`
	// Set: the person chose it (Settings); false, it is inferred.
	Set      bool            `json:"set"`
	Inferred jarvis.Inferred `json:"inferred"`
}

// jarvisVoice is the voice Jarvis speaks in now.
func (s *Server) jarvisVoice(ctx context.Context) jarvis.Voice {
	v, _ := s.jarvisVoiceView(ctx)
	return v.Voice
}

func (s *Server) jarvisVoiceView(ctx context.Context) (JarvisVoiceView, error) {
	inf := s.jarvisInferred(ctx)
	out := JarvisVoiceView{Inferred: inf, Voice: jarvis.Voice{Lang: inf.Lang, Gender: inf.Gender}.Normal()}
	raw, err := s.d.Store.GetMeta(ctx, metaJarvisVoice)
	if err != nil {
		return out, err
	}
	if raw != "" {
		var v jarvis.Voice
		if json.Unmarshal([]byte(raw), &v) == nil {
			out.Voice, out.Set = v.Normal(), true
		}
	}
	return out, nil
}

// jarvisInferred reads the person's own prompts on this machine at most
// every jarvisInferEvery; nothing leaves it.
func (s *Server) jarvisInferred(ctx context.Context) jarvis.Inferred {
	s.jthread.voiceMu.Lock()
	defer s.jthread.voiceMu.Unlock()
	now := s.d.Now()
	if s.jthread.inferred != nil && now.Sub(s.jthread.inferredAt) < jarvisInferEvery && !now.Before(s.jthread.inferredAt) {
		return *s.jthread.inferred
	}
	prompts, err := store.UserPrompts(ctx, s.d.Store.DB(), jarvisInferPrompts)
	if err != nil {
		return jarvis.Infer(nil)
	}
	inf := jarvis.Infer(prompts)
	s.jthread.inferred, s.jthread.inferredAt = &inf, now
	return inf
}

func (s *Server) handleJarvisVoice(w http.ResponseWriter, r *http.Request) {
	v, err := s.jarvisVoiceView(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// PUT /v1/jarvis/voice {lang, formal, gender} sets how Jarvis speaks;
// {"inferred": true} goes back to the inference.
func (s *Server) handlePutJarvisVoice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		jarvis.Voice
		Inferred bool `json:"inferred"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("body must be {lang, formal, gender} or {inferred: true}"))
		return
	}
	value := ""
	if !in.Inferred {
		if in.Lang != jarvis.LangEN && in.Lang != jarvis.LangRU {
			s.failCode(w, http.StatusBadRequest, errors.New("lang must be en or ru"))
			return
		}
		if in.Gender != jarvis.GenderMasculine && in.Gender != jarvis.GenderFeminine && in.Gender != jarvis.GenderNeutral {
			s.failCode(w, http.StatusBadRequest, errors.New("gender must be m, f or n"))
			return
		}
		raw, _ := json.Marshal(in.Voice)
		value = string(raw)
	}
	if err := s.d.Store.SetMeta(r.Context(), metaJarvisVoice, value); err != nil {
		s.fail(w, err)
		return
	}
	// The whole thread is reworded: every screen reads it again.
	if s.d.Bus != nil {
		s.d.Bus.Publish(bus.Frame{Type: bus.FrameJarvis, Data: map[string]any{"ids": []int64{}, "voice": true}})
	}
	s.handleJarvisVoice(w, r)
}
