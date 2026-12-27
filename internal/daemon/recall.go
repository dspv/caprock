package daemon

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/store"
)

// Prompt recall (ADR-111): a prompt that names something 2nd Brain knows is
// answered with the memories it names, from Claude Code's UserPromptSubmit
// hook, the way a new session is answered from SessionStart. The session
// asked its hook; this is the reply — nothing is typed into a process
// (rule 7).
//
// The prompt waits for this answer, so it is bounded twice: recallDeadline
// here, and the shim's own budget (shim.promptBudget) around the whole
// request. A miss on either is silence, and the prompt goes as typed.

const (
	// recallDeadline bounds the answer once the event is recorded. The
	// vocabulary is in memory; what is left is one indexed read of at most
	// a couple of dozen memories.
	recallDeadline = 150 * time.Millisecond
	// recallMaxPerSession is the most prompts of one session given
	// memories between two compactions: past it, recall is noise in a long
	// session.
	recallMaxPerSession = 8
	// recallVocabMaxAge rebuilds the vocabulary at least this often, for a
	// change to Second Brain that said nothing on the live socket.
	recallVocabMaxAge = 10 * time.Minute
	// recallVocabMinGap is the least time between two rebuilds, so a read
	// keeping thirty memories rebuilds once, not thirty times.
	recallVocabMinGap = 5 * time.Second
	// recallSessionIdle forgets a session's state when it has had no
	// prompt for this long; brain_injections still holds it.
	recallSessionIdle = 24 * time.Hour
)

// recallState is the vocabulary and each session's record of what it was
// given. The zero value is ready.
type recallState struct {
	vocab atomic.Pointer[store.BrainRecallVocab]

	mu       sync.Mutex
	dirty    bool
	building bool
	builtAt  time.Time
	sessions map[string]*recallSession
	// inline runs the rebuild and the record on the caller's goroutine, so
	// a test sees them done; a daemon runs both in the background.
	inline bool
}

// recallSession is what one session's prompts were already given, and
// whether it may be given anything at all.
type recallSession struct {
	mu      sync.Mutex
	loaded  bool
	blocked bool // automation, or the handoff experiment's held-back group
	n       int
	nodes   map[int64]bool
	terms   map[string]bool
	seen    time.Time
}

// markDirty says Second Brain changed: the next prompt rebuilds.
func (r *recallState) markDirty() {
	r.mu.Lock()
	r.dirty = true
	r.mu.Unlock()
}

// session returns a session's state, adding it, and forgets the ones idle
// past recallSessionIdle.
func (r *recallState) session(id string, now time.Time) *recallSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions == nil {
		r.sessions = map[string]*recallSession{}
	}
	s := r.sessions[id]
	if s == nil {
		if len(r.sessions) >= 256 {
			for k, o := range r.sessions {
				if now.Sub(o.seen) > recallSessionIdle {
					delete(r.sessions, k)
				}
			}
		}
		s = &recallSession{nodes: map[int64]bool{}, terms: map[string]bool{}}
		r.sessions[id] = s
	}
	s.seen = now
	return s
}

// forget drops a session's state, so its next prompt reads it back from
// brain_injections: what a compaction left of it (loadRecallSession).
func (r *recallState) forget(id string) {
	r.mu.Lock()
	delete(r.sessions, id)
	r.mu.Unlock()
}

// ensureVocab returns the vocabulary to match with now, and starts a
// rebuild when it is missing, stale or Second Brain changed. A prompt's
// rebuild runs in the background: the prompt uses what there is, and one
// before the first build nothing. wait builds on the caller's goroutine,
// on ctx: the daemon's first build at start.
func (d *Daemon) ensureVocab(ctx context.Context, now time.Time, wait bool) *store.BrainRecallVocab {
	r := &d.recall
	v := r.vocab.Load()
	r.mu.Lock()
	need := !r.building && (v == nil || r.dirty || now.Sub(r.builtAt) > recallVocabMaxAge) &&
		(v == nil || now.Sub(r.builtAt) >= recallVocabMinGap)
	if need {
		r.building, r.dirty = true, false
	}
	inline := r.inline || wait
	r.mu.Unlock()
	if !need {
		return v
	}
	build := func() {
		base := ctx
		if !wait {
			base = context.WithoutCancel(ctx)
		}
		bctx, cancel := context.WithTimeout(base, 30*time.Second)
		defer cancel()
		nv, err := store.BuildBrainRecallVocab(bctx, d.store.DB())
		r.mu.Lock()
		r.building = false
		if err != nil {
			r.dirty = true
		} else {
			r.builtAt = now
		}
		r.mu.Unlock()
		if err != nil {
			d.log.Warn("could not build the prompt recall vocabulary", "component", "daemon", "err", err)
			return
		}
		r.vocab.Store(nv)
	}
	if inline {
		build()
		return r.vocab.Load()
	}
	go build()
	return v
}

// watchBrainForRecall marks the vocabulary stale whenever Second Brain says
// it changed; the frames this feature itself sends do not count.
func (d *Daemon) watchBrainForRecall(ctx context.Context, sub *bus.Subscriber) {
	defer sub.Unsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Lagged():
			d.recall.markDirty()
		case f, ok := <-sub.C:
			if !ok {
				return
			}
			if f.Type != bus.FrameBrain {
				continue
			}
			if m, ok := f.Data.(map[string]any); ok && m["op"] == "handoff" {
				continue
			}
			d.recall.markDirty()
		}
	}
}

// recallOn reports whether prompts may be given memories: Memory between
// sessions on, and its prompt recall switch on.
func (d *Daemon) recallOn() bool {
	d.cfgMu.RLock()
	defer d.cfgMu.RUnlock()
	return d.opt.Config.MemoryOn() && d.opt.Config.MemoryRecallOn()
}

// promptRecall answers a main-thread UserPromptSubmit. An empty reply means
// "say nothing": the prompt goes exactly as typed.
func (d *Daemon) promptRecall(ctx context.Context, p hookd.Payload) []byte {
	// The neighbours' part (ADR-123) runs beside recall, each on its own
	// deadline, so the two together stay inside the shim's budget.
	near := make(chan string, 1)
	go func() { near <- d.neighbourPrompt(ctx, p) }()
	text := joinContext(d.recallText(ctx, p), <-near)
	if text == "" {
		return nil
	}
	return promptRecallReply(text)
}

// recallText is what a prompt brings from 2nd Brain, or "" for nothing:
// the same matcher, caps and record for every agent whose prompt hook can
// add context (ADR-111, ADR-115). Only p's SessionID, Cwd and Prompt are
// read. A non-empty answer is recorded as given.
func (d *Daemon) recallText(ctx context.Context, p hookd.Payload) string {
	if d.store == nil || p.SessionID == "" || !d.recallOn() {
		return ""
	}
	// A slash command is an instruction to Claude Code, not to the model.
	if strings.HasPrefix(strings.TrimSpace(p.Prompt), "/") {
		return ""
	}
	// Only what the user wrote: Claude Code also fires this event for the
	// blocks it injects itself (a reminder, another session's message, a
	// task's notice), and a name in those is not the user asking.
	prompt := store.BrainRecallTyped(p.Prompt)
	if prompt == "" {
		return ""
	}
	if store.NotAProject(p.Cwd) || d.brainExcludedFolder(p.Cwd) {
		return ""
	}
	project := store.ProjectFromCwd(p.Cwd)
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, recallDeadline)
	defer cancel()
	now := start
	if d.rec != nil {
		now = d.rec.Now()
	}
	vocab := d.ensureVocab(ctx, now, false)
	if vocab == nil {
		return ""
	}
	s := d.recall.session(p.SessionID, now)
	// One prompt of a session at a time: two typed at once must not both
	// bring the same memory.
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		if err := d.loadRecallSession(ctx, s, p.SessionID); err != nil {
			d.log.Warn("prompt recall session lookup failed", "component", "daemon", "err", err)
			return ""
		}
		s.loaded = true
	}
	if s.blocked || s.n >= recallMaxPerSession {
		return ""
	}
	m := vocab.Match(store.BrainRecallAsk{Prompt: prompt, Project: project, UsedTerms: s.terms, UsedNodes: s.nodes})
	if len(m.Terms) == 0 {
		return ""
	}
	pick, err := store.BrainRecall(ctx, d.store.DB(), m, project)
	if err != nil {
		if ctx.Err() == nil {
			d.log.Warn("prompt recall failed", "component", "daemon", "err", err)
		}
		return ""
	}
	// Past the deadline the shim may be gone, and an answer it did not wait
	// for must not count as given.
	if pick.Text == "" || ctx.Err() != nil {
		return ""
	}
	s.n++
	ids := make([]int64, len(pick.Memories))
	for i, n := range pick.Memories {
		s.nodes[n.ID] = true
		ids[i] = n.ID
	}
	for _, t := range pick.Terms {
		s.terms[t] = true
	}
	in := store.BrainInjection{
		SessionID: p.SessionID, Ts: now.UnixMilli(), Kind: store.BrainInjectionPrompt,
		NodeIDs: ids, Terms: pick.Terms, Runes: utf8.RuneCountInString(pick.Text), Ms: time.Since(start).Milliseconds(),
	}
	// The old decisions brought are checked against newer ones in the
	// background (brain.Engine.MemoriesUsed); queuing never waits.
	if d.brain != nil {
		d.brain.MemoriesUsed(pick.Memories)
	}
	// Recorded after the answer, off the prompt's path: the write may wait
	// for the database's lock, and the prompt must not.
	write := func() {
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := store.InsertBrainInjection(wctx, d.store.DB(), in); err != nil {
			d.log.Warn("could not record a prompt recall", "component", "daemon", "err", err)
		}
	}
	if d.recall.inline {
		write()
	} else {
		go write()
	}
	return pick.Text
}

// loadRecallSession reads, once per session, whether it may be given
// memories — not a scheduled job's session, not the handoff experiment's
// held-back group — and what earlier prompts were given, which a daemon
// restarted mid-session no longer holds.
func (d *Daemon) loadRecallSession(ctx context.Context, s *recallSession, id string) error {
	db := d.store.DB()
	auto, err := store.BrainAutomation(ctx, db, id)
	if err != nil {
		return err
	}
	// Recall follows the holdout: a session held back from the handoff is
	// held back from this too, so the two groups still differ by 2nd
	// Brain's memories and the comparison stays clean.
	state, err := store.SessionHandoffState(ctx, db, id)
	if err != nil {
		return err
	}
	s.blocked = auto || state == store.HandoffWithheld
	past, err := store.BrainInjectionsOf(ctx, db, id)
	if err != nil {
		return err
	}
	for _, in := range past {
		// A compaction took what came before it out of the context: only
		// the names whose memories it gave back are still there. Its
		// decisions went by title alone, so a prompt may still bring one.
		if in.Kind == store.BrainInjectionCompact {
			s.n = 0
			clear(s.nodes)
			clear(s.terms)
			for _, t := range in.Terms {
				s.terms[t] = true
			}
			continue
		}
		s.n++
		for _, n := range in.NodeIDs {
			s.nodes[n] = true
		}
		for _, t := range in.Terms {
			s.terms[t] = true
		}
	}
	return nil
}

// promptRecallReply is the UserPromptSubmit answer in the shape Claude Code
// reads: additionalContext goes to the model with the prompt.
func promptRecallReply(body string) []byte {
	reply, err := json.Marshal(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "UserPromptSubmit",
			"additionalContext": body,
		},
	})
	if err != nil {
		return nil
	}
	return reply
}
