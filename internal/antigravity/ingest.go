package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
)

const (
	// idle is how often a computer with no conversations is looked at again.
	idle = time.Minute
	// placeWait is how long a new conversation may stay unstored while no
	// file says which folder it runs in: Antigravity can write its index a
	// moment after the transcript.
	placeWait = 2 * time.Minute
)

// Ingester copies Antigravity's conversations into Caprock's store. It polls:
// every event's key comes from its step, so reading a file again stores
// nothing twice, and only a file whose time or size moved is read.
type Ingester struct {
	homes func() []string
	rec   *rollup.Recorder
	log   *slog.Logger
	every time.Duration

	// OrcaFolders, when set, is the folder of each of Orca's chats by
	// conversation id, asked for only when a home's own files name none.
	OrcaFolders func() map[string]string
	// FirstRead, when set, is called once the first pass of Run has ended.
	FirstRead func()

	now   func() time.Time
	metas map[string]*meta

	mu    sync.Mutex
	seen  map[string]fileState
	stats Stats
}

type fileState struct {
	home string
	mod  time.Time
	size int64
}

// Stats is what the daemon reports about Antigravity ingest.
type Stats struct {
	Sessions int   `json:"sessions"`
	Events   int   `json:"events"`
	LastPoll int64 `json:"last_poll_ms,omitempty"`
}

// NewIngester builds an ingester. homes is asked on every pass: a home
// appears with Antigravity's first conversation, and Orca makes one per chat.
func NewIngester(homes func() []string, rec *rollup.Recorder, log *slog.Logger, every time.Duration) *Ingester {
	if every <= 0 {
		every = 5 * time.Second
	}
	return &Ingester{homes: homes, rec: rec, log: log, every: every, now: time.Now, metas: map[string]*meta{}, seen: map[string]fileState{}}
}

// Stats returns a snapshot of what has been imported.
func (in *Ingester) Stats() Stats {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.stats
}

// Run polls until the context is cancelled.
func (in *Ingester) Run(ctx context.Context) error {
	first := true
	for {
		found, err := in.once(ctx)
		if err != nil && ctx.Err() == nil {
			in.log.Warn("antigravity import failed", "component", "antigravity", "err", err)
		}
		if first && in.FirstRead != nil {
			in.FirstRead()
		}
		first = false
		wait := in.every
		if found == 0 {
			wait = max(wait, idle)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// once imports every conversation that changed since the last pass, and
// returns how many there are.
func (in *Ingester) once(ctx context.Context) (int, error) {
	files := List(in.homes())
	var orca map[string]string
	for _, f := range files {
		if ctx.Err() != nil {
			return len(files), ctx.Err()
		}
		state := fileState{home: f.Home, mod: f.Modified, size: f.Size}
		in.mu.Lock()
		same := in.seen[f.ID] == state
		in.mu.Unlock()
		if same {
			continue
		}
		s, err := Parse(f)
		if err != nil {
			continue // in use or gone: the next pass
		}
		if !s.Subagent {
			m := in.meta(f.Home)
			cwd := m.folder[f.ID]
			if cwd == "" {
				cwd = serverFolder(f.Home, f.ID)
			}
			if cwd == "" && in.OrcaFolders != nil {
				if orca == nil {
					orca = in.OrcaFolders()
				}
				cwd = orca[f.ID]
			}
			if cwd == "" && in.now().Sub(s.began()) < placeWait {
				continue
			}
			if err := in.session(ctx, s, rollup.SessionInfo{Cwd: cwd, Model: s.Model, Agent: Agent, Title: m.title[f.ID]}); err != nil {
				return len(files), err
			}
		}
		in.mu.Lock()
		in.seen[f.ID] = state
		in.mu.Unlock()
	}
	in.mu.Lock()
	in.stats.Sessions = len(files)
	in.stats.LastPoll = in.now().UnixMilli()
	in.mu.Unlock()
	return len(files), nil
}

// meta is a home's index files, read again only when one of them changed.
func (in *Ingester) meta(home string) *meta {
	stamp := metaStamp(home)
	if m := in.metas[home]; m != nil && m.stamp == stamp {
		return m
	}
	m := readMeta(home, stamp)
	in.metas[home] = m
	return m
}

// began is the time of the first record kept; zero when there is none.
func (s *Session) began() time.Time {
	var t time.Time
	if len(s.Users) > 0 {
		t = s.Users[0].At
	}
	if len(s.Turns) > 0 && (t.IsZero() || s.Turns[0].At.Before(t)) {
		t = s.Turns[0].At
	}
	return t
}

// session records a conversation's prompts, replies and tool calls in order.
func (in *Ingester) session(ctx context.Context, s *Session, info rollup.SessionInfo) error {
	type item struct {
		at     time.Time
		events []*event.Event
	}
	items := make([]item, 0, len(s.Turns)+len(s.Users))
	for _, u := range s.Users {
		items = append(items, item{u.At, []*event.Event{in.event(s, u.At, u.Key, event.KindTurnUser, map[string]any{"text": u.Text})}})
	}
	for _, t := range s.Turns {
		model := t.Model
		if model == "" {
			model = s.Model
		}
		ev := in.event(s, t.At, t.Key, event.KindTurnAssistant, map[string]any{"model": model, "cwd": info.Cwd, "text": t.Text})
		ev.Model = model
		ev.MsgID = s.ID + "/" + t.Key
		if t.Counted {
			ev.Tokens = &event.TokenDelta{In: t.In, Out: t.Out, CacheRead: t.CacheRead}
		}
		evs := []*event.Event{ev}
		for _, c := range t.Tools {
			te := in.event(s, t.At, c.Key, event.KindToolPre, map[string]any{"tool_name": c.Name, "tool_input": c.Input})
			te.Tool, te.MsgID = c.Name, ev.MsgID
			evs = append(evs, te)
		}
		items = append(items, item{t.At, evs})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.Before(items[j].at) })
	for _, it := range items {
		for _, ev := range it.events {
			res, err := in.rec.Record(ctx, ev, info)
			if err != nil {
				return fmt.Errorf("record antigravity %s: %w", ev.Kind, err)
			}
			if res.Stored {
				in.mu.Lock()
				in.stats.Events++
				in.mu.Unlock()
			}
		}
	}
	return nil
}

func (in *Ingester) event(s *Session, at time.Time, key string, kind event.Kind, payload map[string]any) *event.Event {
	b, _ := json.Marshal(payload)
	return &event.Event{Ts: at, SessionID: s.ID, Source: event.SourceAntigravity, Kind: kind, Payload: b, Key: key}
}
