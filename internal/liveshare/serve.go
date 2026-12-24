package liveshare

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/remote"
)

const (
	// tokenHeader carries a viewer's token. The channel passes this header
	// and few others (remote.requestHeaders); it is never a device's token,
	// and this handler never asks the pairing store about it.
	tokenHeader = "X-Caprock-Device"

	// page is how many messages a viewer is sent at first and per page back.
	page = 80
	// settle groups a burst of events into one frame.
	settle = 400 * time.Millisecond
	// beat is how often an open stream looks again without an event: a state
	// that moves with the clock, the link's end, and a line that says the
	// computer is still there.
	beat = 5 * time.Second
	// readTimeout bounds one read of the session for a frame.
	readTimeout = 20 * time.Second
)

// link is one share running: its record, its relay connection and who watches.
type link struct {
	m    *Manager
	keys *remote.Keys
	host *remote.Host
	stop context.CancelFunc

	// Guarded by m.mu.
	rec     record
	ended   string // why it ended, "" while live
	streams map[*stream]struct{}
	gen     uint64 // moves when the session changed (Manager.Touch)

	// One read of the session serves every viewer of it.
	readMu  sync.Mutex
	kept    *snapshot
	keptGen uint64
	keptAt  time.Time
}

type snapshot struct {
	state State
	msgs  []Message
	more  bool
}

// stream is one open page.
type stream struct {
	viewer string
	kick   chan struct{}
	over   chan struct{} // closed by end
	why    string        // set before over closes
	once   sync.Once
	done   chan struct{} // closed when the handler returned
}

func (s *stream) wake() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

func (s *stream) end(why string) {
	s.once.Do(func() {
		s.why = why
		close(s.over)
	})
}

// handler is everything a link's viewers can ask: reads, a name, and what a
// right allows (people.go), checked in each handler.
func (l *link) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("POST /v1/watch/join", l.handleJoin)
	mux.HandleFunc("GET /v1/watch/stream", l.handleStream)
	mux.HandleFunc("GET /v1/watch/messages", l.handleMessages)
	mux.HandleFunc("POST /v1/watch/say", l.handleSay)
	mux.HandleFunc("POST /v1/watch/answer", l.handleAnswer)
	mux.HandleFunc("POST /v1/watch/driver", l.handleDriver)
	return mux
}

func answer(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// refuse answers why nothing is shown: "stopped", "expired", "removed",
// "closed" (the link takes no new viewers), "full" or "name". Never 401,
// which the page's channel reads as a phone's lost pairing.
func refuse(w http.ResponseWriter, code int, why string) {
	answer(w, code, map[string]string{"error": why})
}

// liveLocked is why the link serves nothing any more, or "".
func (l *link) liveLocked() string {
	if l.ended != "" {
		return l.ended
	}
	if l.rec.Expires <= l.m.opt.Now().UnixMilli() {
		return EndExpired
	}
	return ""
}

// admitLocked is the viewer a request's token names, or the refusal.
func (l *link) admitLocked(r *http.Request) (*viewer, string) {
	if why := l.liveLocked(); why != "" {
		return nil, why
	}
	if tok := r.Header.Get(tokenHeader); tok != "" {
		h := hashToken(tok)
		for i := range l.rec.Viewers {
			if same(l.rec.Viewers[i].Token, h) {
				return &l.rec.Viewers[i], ""
			}
		}
	}
	return nil, EndRemoved
}

func (l *link) handleJoin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Secret string `json:"secret"`
		Name   string `json:"name"`
		Pass   string `json:"pass"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		refuse(w, http.StatusBadRequest, "name")
		return
	}
	secret, _ := base64.RawURLEncoding.DecodeString(req.Secret)
	name := cleanName(req.Name)
	m := l.m
	var who Member
	if req.Pass != "" {
		// The secret first: whoever has no link cannot make this computer
		// ask the team's server anything.
		m.mu.Lock()
		ok := l.liveLocked() == "" && same(secret, l.rec.Secret)
		m.mu.Unlock()
		if ok {
			var err error
			if who, err = m.checkPass(r.Context(), req.Pass, l.fingerprint()); err != nil {
				m.log.Info("a team pass was refused", "component", "liveshare", "err", err)
				refuse(w, http.StatusForbidden, "pass")
				return
			}
			name = cleanName(who.Name)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if why := l.liveLocked(); why != "" {
		refuse(w, http.StatusGone, why)
		return
	}
	if !same(secret, l.rec.Secret) {
		refuse(w, http.StatusForbidden, "closed")
		return
	}
	if name == "" {
		refuse(w, http.StatusBadRequest, "name")
		return
	}
	if who.ID != "" {
		for _, v := range l.rec.Viewers {
			if v.Pass == who.Pass {
				refuse(w, http.StatusForbidden, "pass")
				return
			}
		}
		// Somebody already watching under a typed name says who they are:
		// the same person, not one more.
		if v, _ := l.admitLocked(r); v != nil && (!l.confirmedLocked(v) || v.Member == who.ID) {
			was := *v
			if !l.confirmedLocked(v) {
				// A right another membership vouched for does not come back.
				m.withdraw(l.rec.Session, l.setRightLocked(v, ""))
			}
			v.Name, v.Member, v.Pass, v.Team = l.freeNameLocked(name, v.ID), who.ID, who.Pass, who.Team
			if err := m.saveLocked(); err != nil {
				*v = was
				refuse(w, http.StatusInternalServerError, "unavailable")
				return
			}
			m.note(l.rec, v, ActJoined, "", "")
			l.wakeLocked()
			m.opt.Changed()
			answer(w, http.StatusOK, map[string]string{"token": r.Header.Get(tokenHeader), "name": v.Name})
			return
		}
	}
	if len(l.rec.Viewers) >= maxViewers {
		refuse(w, http.StatusTooManyRequests, "full")
		return
	}
	name = l.freeNameLocked(name, "")
	tok := randomID(32)
	now := m.opt.Now().UnixMilli()
	l.rec.Viewers = append(l.rec.Viewers, viewer{ID: randomID(9), Name: name, Token: hashToken(tok), Joined: now, LastSeen: now, Member: who.ID, Pass: who.Pass, Team: who.Team})
	if err := m.saveLocked(); err != nil {
		l.rec.Viewers = l.rec.Viewers[:len(l.rec.Viewers)-1]
		refuse(w, http.StatusInternalServerError, "unavailable")
		return
	}
	m.note(l.rec, &l.rec.Viewers[len(l.rec.Viewers)-1], ActJoined, "", "")
	m.opt.Changed()
	answer(w, http.StatusOK, map[string]string{"token": tok, "name": name})
}

// freeNameLocked tells two people with one name apart; a typed name is never
// proof of who. self is the viewer being renamed, "" for a new one.
func (l *link) freeNameLocked(name, self string) string {
	taken := map[string]bool{}
	for _, v := range l.rec.Viewers {
		if v.ID != self {
			taken[v.Name] = true
		}
	}
	base := name
	for n := 2; taken[name]; n++ {
		name = base + " (" + strconv.Itoa(n) + ")"
	}
	return name
}

// frame is one line of a stream: "view" with the state and the messages that
// are new or changed (reset: these replace what the page holds), or "end".
type frame struct {
	Type      string     `json:"type"`
	Reset     bool       `json:"reset,omitempty"`
	More      bool       `json:"more,omitempty"` // with reset: older messages exist
	State     *State     `json:"state,omitempty"`
	Messages  []Message  `json:"messages,omitempty"`
	You       *You       `json:"you,omitempty"`        // when it changed
	ExpiresAt *time.Time `json:"expires_at,omitempty"` // with reset
	Why       string     `json:"why,omitempty"`
}

func (l *link) handleStream(w http.ResponseWriter, r *http.Request) {
	m := l.m
	m.mu.Lock()
	v, why := l.admitLocked(r)
	if v == nil {
		m.mu.Unlock()
		refuse(w, statusOf(why), why)
		return
	}
	st := &stream{viewer: v.ID, kick: make(chan struct{}, 1), over: make(chan struct{}), done: make(chan struct{})}
	l.streams[st] = struct{}{}
	expires := time.UnixMilli(l.rec.Expires)
	m.mu.Unlock()
	m.opt.Changed()
	defer func() {
		m.mu.Lock()
		delete(l.streams, st)
		for i := range l.rec.Viewers {
			if l.rec.Viewers[i].ID == st.viewer {
				l.rec.Viewers[i].LastSeen = m.opt.Now().UnixMilli()
			}
		}
		m.mu.Unlock()
		close(st.done)
		m.opt.Changed()
	}()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	send := func(f frame) bool {
		b, err := json.Marshal(f)
		if err != nil {
			return false
		}
		_, err = w.Write(append(b, '\n'))
		return err == nil
	}

	sent := map[int64]string{}
	var lastState, lastYou string
	first := true
	tick := time.NewTicker(beat)
	defer tick.Stop()
	for {
		snap, err := l.read(r.Context())
		// The link may have ended, or this viewer been removed, while the
		// session was read: nothing read is sent after that.
		m.mu.Lock()
		why := l.liveLocked()
		you := l.youLocked(st.viewer)
		m.mu.Unlock()
		select {
		case <-st.over:
			why = st.why
		default:
		}
		switch {
		case r.Context().Err() != nil:
			return
		case why != "":
			send(frame{Type: "end", Why: why})
			return
		case errors.Is(err, ErrNoSession):
			// The session was removed from Caprock: so is its link.
			send(frame{Type: "end", Why: EndStopped})
			go m.end(l.rec.ID, EndStopped)
			return
		case err != nil:
			m.log.Warn("could not read a shared session", "component", "liveshare", "err", err)
			if !send(frame{Type: "beat"}) {
				return
			}
		default:
			f := frame{Type: "view", Reset: first}
			now := map[int64]string{}
			for _, msg := range snap.msgs {
				now[msg.ID] = msg.Text
				if old, ok := sent[msg.ID]; !ok || old != msg.Text {
					f.Messages = append(f.Messages, msg)
				}
			}
			sent = now
			b, _ := json.Marshal(snap.state)
			if string(b) != lastState {
				lastState = string(b)
				f.State = &snap.state
			}
			if b, _ := json.Marshal(you); string(b) != lastYou {
				lastYou = string(b)
				f.You = &you
			}
			if first {
				f.More, f.ExpiresAt = snap.more, &expires
			}
			if !first && f.State == nil && f.You == nil && len(f.Messages) == 0 {
				f = frame{Type: "beat"}
			}
			first = false
			if !send(f) {
				return
			}
		}

		select {
		case <-r.Context().Done():
			return
		case <-st.over:
			send(frame{Type: "end", Why: st.why})
			return
		case <-tick.C:
		case <-st.kick:
			t := time.NewTimer(settle)
			select {
			case <-t.C:
			case <-st.over:
			case <-r.Context().Done():
			}
			t.Stop()
		}
	}
}

func statusOf(why string) int {
	if why == EndRemoved {
		return http.StatusForbidden
	}
	return http.StatusGone
}

// read is the session as of its last change, read once for every viewer.
func (l *link) read(ctx context.Context) (*snapshot, error) {
	l.readMu.Lock()
	defer l.readMu.Unlock()
	l.m.mu.Lock()
	gen, rec, src := l.gen, l.rec, l.m.src
	l.m.mu.Unlock()
	if l.kept != nil && l.keptGen == gen && time.Since(l.keptAt) < beat-settle {
		return l.kept, nil
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	state, err := src.LiveState(ctx, rec.Session, rec.History)
	if err != nil {
		return nil, err
	}
	if !rec.Cost {
		state.CostUSD = nil
	}
	msgs, more, err := src.LiveMessages(ctx, rec.Session, 0, page)
	if err != nil {
		return nil, err
	}
	msgs, more = visible(rec, msgs, more)
	l.kept, l.keptGen, l.keptAt = &snapshot{state: state, msgs: msgs, more: more}, gen, time.Now()
	return l.kept, nil
}

// visible drops what was said before the link was made, when the owner left
// the earlier conversation out.
func visible(rec record, msgs []Message, more bool) ([]Message, bool) {
	if rec.History {
		return msgs, more
	}
	out := make([]Message, 0, len(msgs))
	for _, msg := range msgs {
		if msg.At.UnixMilli() < rec.Created {
			more = false
			continue
		}
		out = append(out, msg)
	}
	return out, more
}

// handleMessages is GET /v1/watch/messages?before=<id>: one page further back.
func (l *link) handleMessages(w http.ResponseWriter, r *http.Request) {
	m := l.m
	m.mu.Lock()
	v, why := l.admitLocked(r)
	rec, src := l.rec, m.src
	m.mu.Unlock()
	if v == nil {
		refuse(w, statusOf(why), why)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	if before <= 0 {
		refuse(w, http.StatusBadRequest, "before")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readTimeout)
	defer cancel()
	msgs, more, err := src.LiveMessages(ctx, rec.Session, before, page)
	if err != nil {
		refuse(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	msgs, more = visible(rec, msgs, more)
	m.mu.Lock()
	_, why = l.admitLocked(r)
	m.mu.Unlock()
	if why != "" {
		refuse(w, statusOf(why), why)
		return
	}
	answer(w, http.StatusOK, map[string]any{"messages": msgs, "more": more})
}
