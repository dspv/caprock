package codex

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/ingest"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/sessionlink"
	"github.com/dspv/caprock/internal/store"
)

// Agent is the value written to sessions.agent for Codex sessions.
const Agent = "codex"

// Ingester copies Codex's rollout transcripts into Caprock's store.
//
// It polls rather than watches. The transcripts are append-only files, so a
// poll that re-reads one it has already seen costs a read and produces nothing:
// every event carries a key derived from the record's ordinal, and
// `(session_id, key)` is unique in the store.
//
// Only files whose modification time moved are re-read, which on a machine with
// a hundred transcripts is one stat per file per tick and no parsing at all.
// A file that grew is read from where the last pass stopped (see tail), and
// only what the new lines added is offered to the store.
type Ingester struct {
	// dirs are the transcript roots: sessions/ and archived_sessions/ (Dirs).
	dirs  []string
	rec   *rollup.Recorder
	log   *slog.Logger
	every time.Duration

	// seen remembers each transcript's last modification time and size, so a
	// tick only re-reads what changed. Both are compared because a file
	// rewritten within the same second still changes length.
	mu    sync.Mutex
	seen  map[string]fileState
	stats Stats

	// namesAt is the state database's modification time when names were last
	// synced; the index is re-read only when it moves.
	// loaded is set once the files read by a previous run have been restored
	// from the store (see restoreSeen).
	loaded bool
	// limitsChecked is set once the first pass has made sure the store holds
	// Codex's plan limits (see backfillLimits).
	limitsChecked bool
	// textChecked is set once the first pass has given the turns stored
	// before prose was read their text (see backfillText).
	textChecked bool
	// splitChecked is set once the first pass has repaired imported threads
	// and subagent turns stored by earlier versions (see repairSplit).
	splitChecked bool
	// chatChecked is set once the first pass has given the transcripts read
	// before prompts and tool results were stored both (see backfillChat).
	chatChecked bool
	// execChecked is set once the first full pass has looked again at the
	// live `codex exec` runs whose files it did not read (see
	// endFinishedExecs).
	execChecked bool

	// Link files a thread under the Caprock session that started it, when
	// Caprock did (see internal/sessionlink). Nil leaves every thread under
	// its own id, which is what every session not started from the dashboard
	// is anyway.
	Link *sessionlink.Linker

	// Subscription is set on an importer reading a subscription's CODEX_HOME
	// rather than the user's own (ADR-048): its sessions are recorded on it,
	// its plan windows are stored under LimitPrefix, and the files it has read
	// are remembered under a key of their own. Empty is the Default sign-in.
	Subscription string
	// LimitPrefix replaces store.CodexRateLimitPrefix when set.
	LimitPrefix string

	// OnTurnDone is told, once per finished request, that a thread a
	// person started (not a subagent's, not an imported one) finished its
	// request and nothing runs after it (Session.TurnDoneAt), with the
	// session it is stored under. Called on Run's goroutine; nil tells no
	// one. The daemon's end_when_done reads it (daemon/enddone.go).
	OnTurnDone func(sessionID string, at time.Time)
	// doneTold is the TurnDoneAt last told to OnTurnDone, by path. Only
	// Run's goroutine touches it.
	doneTold map[string]time.Time

	// OnExec is told about a `codex exec` run each time its file is read
	// (ADR-121): the daemon links it to the Claude Code session that
	// started it and keeps its outcome. Called on Run's goroutine after the
	// run's records are stored; nil tells no one.
	OnExec func(ctx context.Context, run ExecRun)

	// kick asks Run for a pass now rather than at the next tick (Kick).
	kick chan struct{}
	// walkedAt is when Run's last full walk of the roots was (tick). Only
	// Run's goroutine touches it.
	walkedAt time.Time

	// tails keeps the parser of each plain rollout that changed recently
	// between passes, by path. Only Run's goroutine touches it.
	tails map[string]*tail
	// replay turns tails off: every changed file is parsed whole and every
	// record offered again, as before tails existed. Tests compare the two.
	replay bool
	// work counts what the passes did (see Work); pass is the pass running.
	work Work
	pass *Work
	// batch is the transaction importSession writes a session's records in
	// (rollup.Batch); nil outside it. Only Run's goroutine touches it.
	batch *rollup.Batch
	// beforeText, when set, runs just before a session's prose is synced and
	// may fail it. Tests use it to fail a pass between the records and the
	// prose.
	beforeText func() error
	// textFailed is set by importSession when the prose sync failed after the
	// records were stored; the file is then read again on the next pass.
	textFailed bool
	// pend is what the open batch stored, counted once it commits.
	pend struct{ events, unpriced, stored int }

	namesAt time.Time
	// namesFor is how many transcripts had been imported at that sync. A
	// thread can be indexed before its transcript is imported, and then its
	// name found no session to land on; a newly imported transcript forces
	// the next sync.
	namesFor int

	// FirstRead, when set, is called once the first pass of Run has ended.
	FirstRead func()
}

// Work is what the importer's passes have read and offered to the store, in
// total and in the last pass. Offered minus Stored is what the store turned
// away as already held: the waste a full re-read of a growing file paid.
type Work struct {
	BytesRead int64 `json:"bytes_read"`
	Records   int64 `json:"records_decoded"`
	Offered   int64 `json:"offered"`
	Stored    int64 `json:"stored"`
	// Last is the most recent pass alone.
	Last *Work `json:"last,omitempty"`
}

func (w *Work) add(o Work) {
	w.BytesRead += o.BytesRead
	w.Records += o.Records
	w.Offered += o.Offered
	w.Stored += o.Stored
}

// tailIdle is how long a transcript can go unwritten before its parser is
// let go. A session picked up again after that is read in full once, as
// every file was before tails, and incrementally after.
const tailIdle = time.Hour

type fileState struct {
	mod  time.Time
	size int64
	// session is the transcript's session id, kept so a restart can check the
	// store still holds that session before trusting the file as read.
	session string
	// imported marks a thread Codex imported from another agent. It stores
	// no events by design, so it is trusted as read without them.
	imported bool
}

// Stats is what the daemon reports about Codex ingest.
type Stats struct {
	Sessions int `json:"sessions"`
	Events   int `json:"events"`
	Unpriced int `json:"unpriced,omitempty"`
	// Repriced counts turns that were stored before the model could be read
	// and have since been given one from their transcript.
	Repriced int   `json:"repriced,omitempty"`
	LastPoll int64 `json:"last_poll_ms,omitempty"`
}

// NewIngester builds an ingester over Codex's transcript roots (see Dirs). The
// first root is the one whose parent holds Codex's state index (§ Names).
func NewIngester(dirs []string, rec *rollup.Recorder, log *slog.Logger, every time.Duration) *Ingester {
	if every <= 0 {
		every = 5 * time.Second
	}
	return &Ingester{dirs: dirs, rec: rec, log: log, every: every, seen: map[string]fileState{}, kick: make(chan struct{}, 1), tails: map[string]*tail{}}
}

// Kick asks for a pass now instead of at the next tick: input was just typed
// into a Codex session Caprock holds, and its transcript is about to say so.
// A pass already asked for and not yet run is enough; this never blocks.
func (in *Ingester) Kick() {
	select {
	case in.kick <- struct{}{}:
	default:
	}
}

// limitPrefix is where this importer's plan windows are stored.
func (in *Ingester) limitPrefix() string {
	if in.LimitPrefix != "" {
		return in.LimitPrefix
	}
	return store.CodexRateLimitPrefix
}

// seenKey is the meta key remembering the files this importer has read. A
// subscription's importer has its own, so two importers never overwrite each
// other's list.
func (in *Ingester) seenKey() string {
	if in.Subscription != "" {
		return store.MetaCodexSeen + ":" + in.Subscription
	}
	return store.MetaCodexSeen
}

// Work returns what the passes have read and offered so far.
func (in *Ingester) Work() Work {
	in.mu.Lock()
	defer in.mu.Unlock()
	w := in.work
	if w.Last != nil {
		last := *w.Last
		w.Last = &last
	}
	return w
}

// count adds one pass's work to the totals.
func (in *Ingester) count(w Work) {
	in.mu.Lock()
	in.work.add(w)
	last := w
	in.work.Last = &last
	in.mu.Unlock()
}

// Stats returns a snapshot of what has been imported.
func (in *Ingester) Stats() Stats {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.stats
}

// Run polls until the context is cancelled. It imports once immediately so a
// fresh daemon shows history straight away rather than after the first tick.
func (in *Ingester) Run(ctx context.Context) error {
	t := time.NewTicker(in.every)
	defer t.Stop()
	if err := in.tick(ctx, time.Now(), false); err != nil && ctx.Err() == nil {
		in.log.Warn("codex import failed", "component", "codex", "err", err)
	}
	if in.FirstRead != nil {
		in.FirstRead()
	}
	for {
		kicked := false
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-in.kick:
			// Rare (a message sent from Caprock), and the thread it went to
			// may be one no pass has seen yet: a full walk.
			kicked = true
		case <-t.C:
		}
		if err := in.tick(ctx, time.Now(), kicked); err != nil && ctx.Err() == nil {
			in.log.Warn("codex import failed", "component", "codex", "err", err)
		}
	}
}

// fullWalkEvery is how often a pass walks every transcript root. The roots
// hold every rollout Codex ever wrote, a file a day or more for months, and
// walking them all every 5 s to find the one or two being written was most of
// what the reader cost on a machine where Codex was idle. In between, a pass
// looks only at the files written lately and today's folders (quickList).
const fullWalkEvery = 45 * time.Second

// liveFor is how recently a transcript must have been written for a pass
// between full walks to stat it again: a day, so a thread picked up again
// after lunch or overnight shows at the next tick, not the next walk.
const liveFor = 24 * time.Hour

// tick is one pass of Run at now: every root walked when walk is set or
// fullWalkEvery has passed since the last walk (or the clock went back),
// otherwise only the live files and today's folders.
func (in *Ingester) tick(ctx context.Context, now time.Time, walk bool) error {
	full := walk || in.walkedAt.IsZero() || now.Before(in.walkedAt) || now.Sub(in.walkedAt) >= fullWalkEvery
	if !full {
		return in.scan(ctx, in.quickList(now), false)
	}
	files, err := ListAll(in.dirs)
	if err != nil {
		return err
	}
	in.walkedAt = now
	return in.scan(ctx, files, true)
}

// quickList is what a pass between full walks looks at: every file written
// within liveFor of now or still holding a tail — a session being written —
// stat'ed again, and the rollouts in today's YYYY/MM/DD folder of each root,
// local and UTC, where Codex starts a new thread's file. Anything else that
// changed (an old thread resumed after a day, a file archived) waits for the
// next full walk, at most fullWalkEvery.
func (in *Ingester) quickList(now time.Time) []Transcript {
	paths := map[string]bool{}
	in.mu.Lock()
	for p, st := range in.seen {
		// size -1 is a file whose prose failed to sync: due again now.
		if now.Sub(st.mod) < liveFor || st.size < 0 {
			paths[p] = true
		}
	}
	in.mu.Unlock()
	for p := range in.tails {
		paths[p] = true
	}
	var out []Transcript
	for p := range paths {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			out = append(out, Transcript{Path: p, Modified: fi.ModTime(), Size: fi.Size()})
		}
	}
	days := map[string]bool{}
	for _, t := range []time.Time{now, now.UTC()} {
		days[t.Format(filepath.Join("2006", "01", "02"))] = true
	}
	for _, root := range in.dirs {
		for day := range days {
			ts, err := List(filepath.Join(root, day))
			if err != nil {
				continue
			}
			for _, f := range ts {
				if !paths[f.Path] {
					paths[f.Path] = true
					out = append(out, f)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

// once walks every root and imports every transcript that changed since the
// last pass.
func (in *Ingester) once(ctx context.Context) error {
	files, err := ListAll(in.dirs)
	if err != nil {
		return err
	}
	return in.scan(ctx, files, true)
}

// scan imports the transcripts among files that changed since the last
// pass. full says files is every transcript under the roots: only then is a
// file missing from it taken as moved or deleted (forgetMoved).
func (in *Ingester) scan(ctx context.Context, files []Transcript, full bool) error {
	if !in.loaded {
		in.loaded = true
		in.restoreSeen(ctx)
	}
	changed := false
	if full {
		changed = in.forgetMoved(files)
	}
	var work Work
	in.pass = &work
	defer func() {
		in.pass = nil
		in.count(work)
		if work.Offered > 0 || work.Records > 0 {
			in.log.Debug("codex pass", "component", "codex", "bytes_read", work.BytesRead,
				"records_decoded", work.Records, "offered", work.Offered, "duplicates", work.Offered-work.Stored)
		}
		if changed {
			in.saveSeen(ctx)
		}
	}()
	if !in.limitsChecked {
		in.limitsChecked = true
		in.backfillLimits(ctx, files)
	}
	readNow := map[string]bool{}
	order := files
	if in.Link != nil && in.Link.Waiting(Agent) {
		// A rollout is named for the moment its thread started, so in name
		// order a parent is read before the subagents it spawned — and is
		// linked to the session Caprock started before their events need to
		// know where to go. Only while a link is pending: otherwise the
		// order changes nothing.
		order = append([]Transcript(nil), files...)
		sort.SliceStable(order, func(i, j int) bool { return filepath.Base(order[i].Path) < filepath.Base(order[j].Path) })
	}
	for _, f := range order {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		in.mu.Lock()
		prev, ok := in.seen[f.Path]
		in.mu.Unlock()
		if ok && prev.mod.Equal(f.Modified) && prev.size == f.Size {
			continue // unchanged since the last pass
		}
		s, t, err := in.read(ctx, f.Path, &work)
		if err != nil {
			// A file that is not a transcript, or is unreadable, is skipped
			// and remembered so it is not retried every tick. A transcript
			// being written right now parses fine — Parse tolerates a partial
			// final line — so this is a genuinely broken file, not a live one.
			in.mu.Lock()
			in.seen[f.Path] = fileState{mod: f.Modified, size: f.Size}
			in.mu.Unlock()
			continue
		}
		in.textFailed = false
		clean, err := in.importSession(ctx, s, t != nil && !t.fresh)
		if err != nil {
			// Nothing is committed: the next pass offers again everything
			// this one did not finish, as a full re-read would.
			return err
		}
		if t != nil && clean {
			t.commit(s)
		}
		in.recordLimits(ctx, s)
		in.tellTurnDone(f.Path, s)
		in.tellExec(ctx, s)
		in.endExec(ctx, s)
		readNow[f.Path] = true
		changed = true
		in.mu.Lock()
		st := fileState{mod: f.Modified, size: f.Size, session: s.ID, imported: s.Imported}
		if in.textFailed {
			// The prose did not reach the rows the records made. Left
			// looking changed, the file is offered again next tick, and
			// the sync then sets the whole text.
			st.mod, st.size = time.Time{}, -1
		}
		in.seen[f.Path] = st
		// Updated inside the loop, not after it. The first pass over a real
		// machine's hundred transcripts takes seconds, and `caprock status`
		// read during it reported "0 transcripts read" beside a rising event
		// count — a progress figure that only appears once there is no longer
		// any progress to report.
		in.stats.Sessions = len(in.seen)
		in.mu.Unlock()
	}
	for _, f := range files {
		if in.tails[f.Path] != nil && time.Since(f.Modified) > tailIdle {
			delete(in.tails, f.Path)
		}
	}
	if full && !in.execChecked {
		in.execChecked = true
		in.endFinishedExecs(ctx, files, readNow)
	}
	in.syncNames(ctx)
	if !in.textChecked {
		in.textChecked = true
		in.backfillText(ctx, files, readNow)
	}
	if !in.splitChecked {
		in.splitChecked = true
		in.repairSplit(ctx, files)
	}
	if !in.chatChecked {
		in.chatChecked = true
		in.backfillChat(ctx, files, readNow)
	}
	in.mu.Lock()
	in.stats.LastPoll = time.Now().UnixMilli()
	in.mu.Unlock()
	return nil
}

// read parses what changed in one transcript and returns the session to
// import, linked: every record for a file read in full, and for a file read
// incrementally (t non-nil) what the last import did not store. A compressed
// rollout is never appended to and is always read in full.
func (in *Ingester) read(ctx context.Context, path string, work *Work) (*Session, *tail, error) {
	if in.replay || strings.HasSuffix(path, compressedSuffix) {
		s, rc, err := parseFile(path)
		work.BytesRead += rc.bytes
		work.Records += rc.records
		if err != nil {
			return nil, nil, err
		}
		in.link(ctx, s)
		return s, nil, nil
	}
	t := in.tails[path]
	if t == nil {
		t = newTail(path)
		in.tails[path] = t
	}
	for {
		rc, err := t.advance()
		work.BytesRead += rc.bytes
		work.Records += rc.records
		if err != nil {
			delete(in.tails, path)
			return nil, nil, err
		}
		s := t.p.header()
		if s.ID == "" {
			// No session_meta yet. The tail is kept: what follows is read
			// on from here.
			return nil, nil, ErrNotASession
		}
		in.link(ctx, s)
		if !t.fresh && identityOf(s) != t.stored {
			// The session's id, keys or model are not what the stored rows
			// were written with: a link made since, a subagent or imported
			// thread recognised late, a model named at last. A full read
			// stores and reprices accordingly, so the file is read again
			// from the start and imported in full.
			t.reset()
			continue
		}
		t.pending(s)
		return s, t, nil
	}
}

// syncNames copies Codex's own thread names onto the sessions already
// imported (FB-035). Separate from the transcript pass because a session's
// events are written once and deduplicated after that, while its name arrives
// later and can change. Best-effort: a failure costs a description, never an
// import.
func (in *Ingester) syncNames(ctx context.Context) {
	if len(in.dirs) == 0 {
		return
	}
	path := StateDB(in.dirs[0])
	if path == "" || in.rec == nil || in.rec.Store == nil {
		return
	}
	stamp := stateStamp(path)
	in.mu.Lock()
	known := len(in.seen)
	in.mu.Unlock()
	if !stamp.After(in.namesAt) && known == in.namesFor {
		return
	}
	names, err := ReadThreadNames(ctx, path)
	if err != nil {
		in.log.Debug("codex thread names unavailable", "component", "codex", "err", err)
		in.namesAt, in.namesFor = stamp, known // do not retry an unreadable index every tick
		return
	}
	db := in.rec.Store.DB()
	for id, n := range names {
		id = in.storeID(ctx, id)
		if err := store.SetTitle(ctx, db, id, n.Name); err != nil {
			in.log.Warn("record codex thread name", "component", "codex", "err", err)
			return
		}
		if err := store.SetPrompt(ctx, db, id, n.FirstMessage); err != nil {
			in.log.Warn("record codex first message", "component", "codex", "err", err)
			return
		}
	}
	in.namesAt, in.namesFor = stamp, known
}

// link points a parsed transcript at the session it is stored under: the
// Caprock session that started it when there is one, its own id otherwise. A
// subagent's file carries its parent's id and follows the parent's link; only
// a thread a person started in the Codex TUI can be matched to a spawn.
func (in *Ingester) link(ctx context.Context, s *Session) {
	if in.Link == nil || s == nil || s.Imported {
		return
	}
	s.ID = in.Link.Resolve(ctx, Agent, sessionlink.Candidate{
		NativeID: s.ID,
		Cwd:      s.Cwd,
		Started:  s.StartedAt,
		Eligible: !s.Subagent && IsTUI(s.Originator),
	})
}

// storeID is the session a Codex thread id is stored under, without making a
// new link.
func (in *Ingester) storeID(ctx context.Context, threadID string) string {
	if in.Link == nil {
		return threadID
	}
	return in.Link.Resolve(ctx, Agent, sessionlink.Candidate{NativeID: threadID})
}

// tellTurnDone tells OnTurnDone about a request the file finished since it
// was last told. A subagent's file says when the subagent finished, not the
// session; an imported thread replays another agent's work.
func (in *Ingester) tellTurnDone(path string, s *Session) {
	if in.OnTurnDone == nil || s.Subagent || s.Imported || s.TurnDoneAt.IsZero() {
		return
	}
	if in.doneTold == nil {
		in.doneTold = map[string]time.Time{}
	}
	if in.doneTold[path].Equal(s.TurnDoneAt) {
		return
	}
	in.doneTold[path] = s.TurnDoneAt
	in.OnTurnDone(s.ID, s.TurnDoneAt)
}

// ExecRun is one `codex exec` run as its file says so far (ADR-121).
type ExecRun struct {
	// SessionID is the session its events are stored under: its own thread
	// id, as an exec run is never one Caprock spawned.
	SessionID string
	Cwd       string
	StartedAt time.Time
	// LastAt is its newest record.
	LastAt time.Time
	// Prompt is the first message it was given; "" when the file has none.
	Prompt string
	// End is how its request ended; zero while it runs.
	End RunEnd
}

// tellExec tells OnExec about a `codex exec` run's file.
func (in *Ingester) tellExec(ctx context.Context, s *Session) {
	if in.OnExec == nil || s.Subagent || s.Imported || !IsExec(s.Originator) {
		return
	}
	in.OnExec(ctx, ExecRun{SessionID: s.ID, Cwd: s.Cwd, StartedAt: s.StartedAt, LastAt: s.LastAt, Prompt: s.FirstPrompt, End: s.End})
}

// endExec ends a `codex exec` run whose file says its request ended. `codex
// exec` answers one request and exits, so its task_complete (or the abort or
// error that failed it) is the process's exit, written down. Nothing of
// Caprock's started it, so there is no pid to watch, and the clock alone
// (store.MarkEndedSessions) kept a finished run live for a day: seven done
// translation runs sat under *Running, no tab* and in the fleet's live count
// (owner, 2026-12-12). A run resumed later (`codex exec resume`) writes new
// records, which revive it.
func (in *Ingester) endExec(ctx context.Context, s *Session) {
	if s.Subagent || s.Imported || !IsExec(s.Originator) || s.End.Outcome == "" {
		return
	}
	if in.rec == nil || in.rec.Store == nil {
		return
	}
	if _, err := in.rec.EndSession(ctx, s.ID); err != nil {
		in.log.Debug("codex exec run end", "component", "codex", "session_id", s.ID, "err", err)
	}
}

// endFinishedExecs looks once, on the first full pass, at the live sessions
// whose files that pass did not read: a `codex exec` run among them whose file
// already says its request ended is ended (endExec), and one still running is
// told to OnExec again, so it is marked a run a script started after a
// restart too. The ordinary pass skips a file it read before (restoreSeen),
// so a run read to its end before endExec existed was never ended: ten
// finished translation runs stayed live after the update that brought
// endExec, until a day of silence (owner, 2026-12-12). Only live, unowned Codex sessions are parsed again — the file
// is only read — and a TUI session or a subagent's file is never ended here.
func (in *Ingester) endFinishedExecs(ctx context.Context, files []Transcript, readNow map[string]bool) {
	if in.rec == nil || in.rec.Store == nil {
		return
	}
	live, err := store.ListSessions(ctx, in.rec.Store.DB(), true, store.MaxSessionsPage)
	if err != nil {
		in.log.Debug("codex exec runs at start", "component", "codex", "err", err)
		return
	}
	open := map[string]bool{}
	for _, s := range live {
		if s.Agent == Agent && !s.Owned {
			open[s.SessionID] = true
		}
	}
	if len(open) == 0 {
		return
	}
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		if readNow[f.Path] {
			continue // the pass just read it, and endExec ran then
		}
		in.mu.Lock()
		st, ok := in.seen[f.Path]
		in.mu.Unlock()
		if !ok || st.imported || !open[st.session] {
			continue
		}
		s, err := ParseFile(f.Path)
		if err != nil || s.Subagent || s.Imported || !IsExec(s.Originator) {
			continue
		}
		in.link(ctx, s)
		in.tellExec(ctx, s)
		in.endExec(ctx, s)
	}
}

// IsTUI reports whether a rollout was written by the Codex terminal UI — the
// program Caprock starts — rather than the desktop app or the IDE extension.
// "codex-tui" is what 0.154–0.160 write; "codex_cli_rs" is the older name.
func IsTUI(originator string) bool {
	return originator == "codex-tui" || originator == "codex_cli_rs"
}

// session records one parsed transcript: its turns and its tool calls, in the
// order they happened.
func (in *Ingester) session(ctx context.Context, s *Session) error {
	_, err := in.importSession(ctx, s, false)
	return err
}

// importSession is session, also saying whether the best-effort repairs after
// the records all succeeded (clean). A tail commits only a clean import: one
// that is not is offered again on the file's next change, as a full re-read
// would have offered it.
//
// With delta set, s holds only what a tail read since the last import (see
// tail.pending): the repairs that compare the whole transcript with its stored
// rows ran when the file was first read in full this run, and rows this run
// stored need none, so only the prose of the turns in s is synced.
func (in *Ingester) importSession(ctx context.Context, s *Session, delta bool) (clean bool, err error) {
	if s.Imported {
		// A thread Codex imported from another agent replays that agent's
		// session, token reports included: work Claude Code did and Caprock
		// already counts from Claude Code's own transcript. Recorded, it was
		// counted twice and priced as Codex. Nothing of it is stored, and
		// what an earlier version stored is taken back out.
		if _, err := in.purgeImported(ctx, s); err != nil {
			in.log.Debug("codex imported thread purge failed", "component", "codex", "session_id", s.ID, "err", err)
			return false, nil
		}
		return true, nil
	}
	info := rollup.SessionInfo{Cwd: s.Cwd, Model: s.Model, Effort: runningEffort(s, time.Now()), Version: s.CLIVersion, Agent: Agent, Subscription: in.Subscription}
	if s.Subagent {
		// A subagent's events belong to its parent's session, as a Claude
		// Code subagent's do, so the session is described by the parent's
		// own file and the subagent's version is not passed. Its turns still
		// carry its own model, which prices them. Its cwd is kept: read
		// before the parent's file, it is the only directory the session
		// has, and without it the turns are filed under no project.
		info = rollup.SessionInfo{Cwd: s.Cwd, Agent: Agent, Subscription: in.Subscription}
	}

	// Prompts, turns, tools and their results are interleaved by time so the
	// session's event stream reads the way it happened, rather than as all
	// turns followed by all tools. The dashboard's narration walks this order.
	type item struct {
		at     time.Time
		prompt *Prompt
		turn   *Turn
		tool   *ToolCall
		result *ToolResult
		failed *Failure
		stop   *SubagentStop
	}
	items := make([]item, 0, len(s.Prompts)+len(s.Turns)+len(s.Tools)+len(s.Results)+len(s.Failures)+len(s.Stops))
	for i := range s.Prompts {
		items = append(items, item{at: s.Prompts[i].At, prompt: &s.Prompts[i]})
	}
	for i := range s.Turns {
		items = append(items, item{at: s.Turns[i].At, turn: &s.Turns[i]})
	}
	for i := range s.Tools {
		items = append(items, item{at: s.Tools[i].At, tool: &s.Tools[i]})
	}
	for i := range s.Results {
		items = append(items, item{at: s.Results[i].At, result: &s.Results[i]})
	}
	for i := range s.Failures {
		items = append(items, item{at: s.Failures[i].At, failed: &s.Failures[i]})
	}
	for i := range s.Stops {
		items = append(items, item{at: s.Stops[i].At, stop: &s.Stops[i]})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.Before(items[j].at) })

	// The records go in batches of a transaction each rather than one per
	// record (F7 in docs/resource-usage-audit-2026-10-18.md). A batch that
	// fails is rolled back whole and the error returned, so the session is
	// not marked read and the next pass offers it again; keyed dedupe absorbs
	// the part earlier batches committed.
	b := in.rec.Batch(ctx)
	in.batch = b
	defer func() {
		b.Abort()
		in.batch = nil
		in.pend.events, in.pend.unpriced, in.pend.stored = 0, 0, 0
	}()
	for _, it := range items {
		var err error
		switch {
		case it.prompt != nil:
			err = in.prompt(ctx, s, *it.prompt, info)
		case it.turn != nil:
			err = in.turn(ctx, s, *it.turn, info)
		case it.tool != nil:
			err = in.tool(ctx, s, *it.tool, info)
		case it.result != nil:
			err = in.result(ctx, s, *it.result, info)
		case it.failed != nil:
			err = in.failure(ctx, s, *it.failed, info)
		case it.stop != nil:
			err = in.subagentStop(ctx, s, *it.stop, info)
		}
		if err != nil {
			return false, err
		}
		if b.Due() {
			if err := in.flush(); err != nil {
				return false, err
			}
		}
	}
	if err := in.flush(); err != nil {
		return false, err
	}
	in.batch = nil
	clean = true
	if !delta {
		// Calls stored before their call id and normalised input were: given
		// both, so their results pair with them (see syncTools).
		if _, err := in.syncTools(ctx, s); err != nil {
			in.log.Debug("codex tool sync failed", "component", "codex", "session_id", s.ID, "err", err)
			clean = false
		}
		// Rows written before this importer could find the model are corrected
		// here, from the transcript they came from. Best-effort: a failure to
		// repair history must not stop the import of what is current.
		if err := in.repriceSession(ctx, s); err != nil {
			in.log.Debug("codex reprice failed", "component", "codex", "session_id", s.ID, "err", err)
			clean = false
		}
	}
	// A turn's text can arrive after its row: a message written after the
	// request's last token_count joins that turn when the request ends. And
	// rows imported before prose was read have none. Both are filled here.
	var terr error
	if in.beforeText != nil {
		terr = in.beforeText()
	}
	if terr == nil {
		_, terr = in.syncText(ctx, s, delta)
	}
	if err := terr; err != nil {
		in.log.Debug("codex text sync failed", "component", "codex", "session_id", s.ID, "err", err)
		clean = false
		in.textFailed = true
	}
	return clean, nil
}

// syncText writes each parsed turn's prose onto its stored row where the row's
// text differs, and returns how many rows changed. byKey looks up only the rows
// of s's turns, by key, rather than every turn the session holds: for the few
// turns an incremental read hands over.
//
// Event keys are idempotent, so a re-read never rewrites a row; this is the one
// place a Codex turn's payload is updated after it is stored, and it touches
// only `payload.text`. A row is matched on its key AND its timestamp: a
// subagent's file carries its parent's session id, and before subagentKey its
// rows were stored under the parent's line-number keys, so a key alone could
// name a row that came from a different file.
func (in *Ingester) syncText(ctx context.Context, s *Session, byKey bool) (int, error) {
	want := map[string]Turn{}
	for _, t := range s.Turns {
		if t.Text != "" && !t.At.IsZero() {
			want[t.Key] = t
		}
	}
	if len(want) == 0 || in.rec == nil || in.rec.Store == nil {
		return 0, nil
	}
	var todo []textFix
	if byKey {
		for key, t := range want {
			var id, ts int64
			var text string
			err := in.rec.Store.DB().QueryRowContext(ctx,
				`SELECT id, ts, COALESCE(json_extract(payload,'$.text'),'')
				   FROM events
				  WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND key = ? AND source = ? AND kind = ?`,
				s.ID, key, string(event.SourceCodex), string(event.KindTurnAssistant)).Scan(&id, &ts, &text)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return 0, err
			}
			if t.At.UnixMilli() != ts || t.Text == text {
				continue
			}
			todo = append(todo, textFix{id: id, text: t.Text})
		}
		return in.applyText(ctx, todo)
	}
	rows, err := in.rec.Store.DB().QueryContext(ctx,
		`SELECT id, COALESCE(key,''), ts, COALESCE(json_extract(payload,'$.text'),'')
		   FROM events
		  WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND source = ? AND kind = ?`,
		s.ID, string(event.SourceCodex), string(event.KindTurnAssistant))
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var id, ts int64
		var key, text string
		if err := rows.Scan(&id, &key, &ts, &text); err != nil {
			_ = rows.Close()
			return 0, err
		}
		t, ok := want[key]
		if !ok || t.At.UnixMilli() != ts || t.Text == text {
			continue
		}
		todo = append(todo, textFix{id: id, text: t.Text})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	return in.applyText(ctx, todo)
}

// textFix is one stored turn whose prose syncText rewrites.
type textFix struct {
	id   int64
	text string
}

// applyText writes syncText's fixes in one transaction.
func (in *Ingester) applyText(ctx context.Context, todo []textFix) (int, error) {
	if len(todo) == 0 {
		return 0, nil
	}
	err := in.rec.Store.WithTx(ctx, func(q store.Querier) error {
		for _, f := range todo {
			if _, err := q.ExecContext(ctx,
				`UPDATE events SET payload = json_set(payload, '$.text', ?) WHERE id = ? AND json_valid(payload)`,
				f.text, f.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(todo), nil
}

// backfillText gives the turns imported before this importer read prose their
// text, once.
//
// The ordinary pass cannot: it skips every file it has already read (see
// restoreSeen), and re-recording a file would change nothing anyway, because a
// stored key is never rewritten. So each transcript the pass did not just
// read is parsed once more and only syncText runs on it — no event is
// recorded. It runs in the importer's own goroutine after the first pass, so
// it never delays the daemon starting or the first import; it is cancelled
// with the daemon and, unfinished, simply runs again on the next start, which
// is safe because syncText only changes rows whose text differs.
func (in *Ingester) backfillText(ctx context.Context, files []Transcript, readNow map[string]bool) {
	if in.rec == nil || in.rec.Store == nil {
		return
	}
	if done, _ := in.rec.Store.GetMeta(ctx, store.MetaCodexTextBackfilled); done == "1" {
		return
	}
	start := time.Now()
	var parsed, filled int
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		if readNow[f.Path] {
			continue // the pass just read it, and syncText ran then
		}
		s, err := ParseFile(f.Path)
		if err != nil {
			continue
		}
		parsed++
		n, err := in.syncText(ctx, s, false)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			in.log.Debug("codex text backfill", "component", "codex", "session_id", s.ID, "err", err)
			continue
		}
		filled += n
	}
	if err := in.rec.Store.SetMeta(ctx, store.MetaCodexTextBackfilled, "1"); err != nil {
		return
	}
	in.log.Info("codex replies given their text from the transcripts",
		"component", "codex", "transcripts", parsed, "turns", filled,
		"took_ms", time.Since(start).Milliseconds())
}

// turn stores one assistant turn.
//
// Unlike OpenCode, Codex reports no cost of its own — only token counts — so
// the cost is left for the recorder to compute from the pricing table. When the
// transcript never named a model there is nothing to price against, and the
// turn is stored with its real tokens and no cost rather than with a guessed
// one: rule 6 prefers a missing number to an invented one. This is common, not
// exceptional — most Codex Desktop transcripts carry no `turn_context` at all.
func (in *Ingester) turn(ctx context.Context, s *Session, t Turn, info rollup.SessionInfo) error {
	model := turnModel(s, t)
	fields := map[string]any{
		"model":      model,
		"cwd":        s.Cwd,
		"originator": s.Originator,
		"reasoning":  t.Reasoning,
	}
	if t.Text != "" {
		// The same key Claude Code's turns carry, so the Memory screen and
		// its search read Codex's prose with no source-specific code.
		fields["text"] = t.Text
	}
	if t.TotalOnly {
		// Recorded so the figure can be traced later: this turn's transcript
		// gave a total with no breakdown, so its whole usage is counted as
		// input and its cost is an upper bound.
		fields["tokens_total_only"] = true
	}
	if t.CacheWrite > 0 {
		// Codex's own input total. It says the written part was taken out of
		// tokens_in: a turn stored before it was has none (RepairCacheWrites).
		fields["input_tokens"] = t.In
	}
	// The two fields a Claude Code subagent's turn carries (sidechain here,
	// agent_id on the event), so every screen that leaves sidechains out
	// leaves this one out too.
	subagentFields(s, fields)
	payload, _ := json.Marshal(fields)
	ev := &event.Event{
		Ts:        t.At,
		SessionID: s.ID,
		Source:    event.SourceCodex,
		Kind:      event.KindTurnAssistant,
		Model:     model,
		Payload:   payload,
		Key:       t.Key,
		MsgID:     turnMsgID(s, t.Key),
		AgentID:   subagentID(s),
		// Codex's `input_tokens` is the TOTAL prompt, with `cached_input_tokens`
		// a subset of it — verified on all 239 token samples in 100 real
		// transcripts, where input+output always equals the reported total —
		// and `cache_write_input_tokens` another, beside it (openai/codex
		// codex-api/src/sse/responses.rs, read 2026-12-27: 100 in, 40 of them
		// read, 60 written, 10 out, 110 in all). Caprock's TokenDelta.In means
		// *fresh* input, billed separately from both, so both have to come out:
		// passing Codex's figure straight through bills those tokens twice.
		Tokens: &event.TokenDelta{
			In: fresh(t.In, t.CacheRead+t.CacheWrite), Out: t.Out,
			CacheRead: t.CacheRead, CacheWrite: t.CacheWrite,
		},
	}
	res, err := in.offer(ctx, ev, info)
	if err != nil {
		return fmt.Errorf("record codex turn: %w", err)
	}
	if res.Stored {
		in.counted(model == "")
	}
	return nil
}

// turnModel is the model t is priced at: its own, else the session's.
func turnModel(s *Session, t Turn) string {
	if t.Model != "" {
		return t.Model
	}
	return s.Model
}

// fresh is the part of a prompt neither read from the cache nor written to it:
// Codex counts both inside its input total, Caprock counts them beside it.
// Clamped at zero because a cached count larger than the input it belongs to
// has never been observed and would otherwise produce a negative charge.
func fresh(in, cached int64) int64 {
	if n := in - cached; n > 0 {
		return n
	}
	return 0
}

// tool stores one tool call.
//
// Shaped like a Claude Code hook payload rather than like Codex's own record,
// for the same reason OpenCode's is: per-directory attribution derives
// touch_dir from the payload itself, and the work-kind and narration code reads
// that one shape. A second shape here would mean a second implementation of
// everything downstream.
func (in *Ingester) tool(ctx context.Context, s *Session, c ToolCall, info rollup.SessionInfo) error {
	fields := map[string]any{
		"session_id": s.ID,
		"cwd":        s.Cwd,
		"tool_name":  c.Name,
		"tool_input": toolInput(c),
	}
	if c.CallID != "" {
		// The key a Claude Code call and its result share, so the chat pairs
		// a Codex call with its output the same way (see result).
		fields["tool_use_id"] = c.CallID
	}
	subagentFields(s, fields)
	payload, _ := json.Marshal(fields)
	ev := &event.Event{
		Ts:        c.At,
		SessionID: s.ID,
		Source:    event.SourceCodex,
		Kind:      event.KindToolPre,
		Tool:      c.Name,
		Payload:   payload,
		Key:       c.Key,
		MsgID:     turnMsgID(s, c.TurnKey),
		AgentID:   subagentID(s),
	}
	res, err := in.offer(ctx, ev, info)
	if err != nil {
		return fmt.Errorf("record codex tool: %w", err)
	}
	if res.Stored {
		in.counted(false)
	}
	return nil
}

// prompt stores what the person typed as `turn.user`, in a Claude Code
// prompt's shape — `prompt`, `cwd` — because every reader of a prompt already
// reads that: the chat, the notes search, a session's description. No msg_id:
// a prompt bills nothing.
func (in *Ingester) prompt(ctx context.Context, s *Session, p Prompt, info rollup.SessionInfo) error {
	payload, _ := json.Marshal(map[string]any{"prompt": p.Text, "cwd": s.Cwd})
	return in.record(ctx, &event.Event{
		Ts:        p.At,
		SessionID: s.ID,
		Source:    event.SourceCodex,
		Kind:      event.KindTurnUser,
		Payload:   payload,
		Key:       p.Key,
	}, info, "prompt")
}

// failure stores a request Codex ended on an error as `throttle`, the kind
// Claude Code's StopFailure is stored as: the turn ended and nothing resumes
// it, so the session reads "stopped: …" and needs its person, not
// "reading your prompt" until it goes quiet. `error` is that short reason;
// `message` the error's own words and `model` the model this sign-in cannot
// use, which the chat shows with a way to pick another. A model refused this
// way is remembered as one from the terminal is (NoteRefused), at the
// record's own time.
func (in *Ingester) failure(ctx context.Context, s *Session, f Failure, info rollup.SessionInfo) error {
	why := f.Message
	if f.Model != "" {
		why = "model " + f.Model + " not available"
		noteRefusedAt(f.Model, f.At)
	}
	payload, _ := json.Marshal(map[string]any{"error": why, "message": f.Message, "model": f.Model, "cwd": s.Cwd})
	return in.record(ctx, &event.Event{
		Ts:        f.At,
		SessionID: s.ID,
		Source:    event.SourceCodex,
		Kind:      event.KindThrottle,
		Payload:   payload,
		Key:       f.Key,
	}, info, "failure")
}

// result stores what a tool call handed back as `tool.post`, in the shape
// Claude Code's transcript gives one — `tool_use_id`, `tool_response` as
// text, `is_error` — so the chat shows the call as finished, with its output,
// and the tool sizes count it (tool_bytes). `exit_code` is added where Codex
// recorded one, and `interrupted` for a call whose request ended without one.
func (in *Ingester) result(ctx context.Context, s *Session, r ToolResult, info rollup.SessionInfo) error {
	fields := map[string]any{
		"session_id":    s.ID,
		"cwd":           s.Cwd,
		"tool_name":     r.Name,
		"tool_use_id":   r.CallID,
		"tool_response": r.Output,
		"is_error":      r.Failed,
	}
	if r.ExitCode != nil {
		fields["exit_code"] = *r.ExitCode
	}
	if r.Interrupted {
		// No output was ever written: the request ended first (closeCalls).
		fields["interrupted"] = true
	}
	subagentFields(s, fields)
	payload, _ := json.Marshal(fields)
	return in.record(ctx, &event.Event{
		Ts:        r.At,
		SessionID: s.ID,
		Source:    event.SourceCodex,
		Kind:      event.KindToolPost,
		Tool:      r.Name,
		Payload:   payload,
		Key:       r.Key,
		AgentID:   subagentID(s),
	}, info, "tool result")
}

// offer hands one event to the recorder, counting it in the running pass.
func (in *Ingester) offer(ctx context.Context, ev *event.Event, info rollup.SessionInfo) (rollup.Result, error) {
	var res rollup.Result
	var err error
	if in.batch != nil {
		res, err = in.batch.Record(ctx, ev, info)
	} else {
		res, err = in.rec.Record(ctx, ev, info)
	}
	if w := in.pass; w != nil {
		w.Offered++
		if err == nil && res.Stored {
			if in.batch != nil {
				in.pend.stored++
			} else {
				w.Stored++
			}
		}
	}
	return res, err
}

// counted counts one stored event: at once, or when the open batch commits.
func (in *Ingester) counted(unpriced bool) {
	if in.batch != nil {
		in.pend.events++
		if unpriced {
			in.pend.unpriced++
		}
		return
	}
	in.mu.Lock()
	in.stats.Events++
	if unpriced {
		in.stats.Unpriced++
	}
	in.mu.Unlock()
}

// flush commits the open batch and counts what it stored. A failed commit
// stored nothing, so nothing is counted.
func (in *Ingester) flush() error {
	_, _, err := in.batch.Flush()
	p := in.pend
	in.pend.events, in.pend.unpriced, in.pend.stored = 0, 0, 0
	if err != nil {
		return fmt.Errorf("commit codex records: %w", err)
	}
	in.mu.Lock()
	in.stats.Events += p.events
	in.stats.Unpriced += p.unpriced
	in.mu.Unlock()
	if w := in.pass; w != nil {
		w.Stored += int64(p.stored)
	}
	return nil
}

// record stores one event and counts it.
func (in *Ingester) record(ctx context.Context, ev *event.Event, info rollup.SessionInfo, what string) error {
	res, err := in.offer(ctx, ev, info)
	if err != nil {
		return fmt.Errorf("record codex %s: %w", what, err)
	}
	if res.Stored {
		in.counted(false)
	}
	return nil
}

// turnMsgID is the msg_id that ties a Codex turn and its tool calls together,
// the link Claude Code's message id provides (see ToolCall.TurnKey). Codex
// records no response id, so the turn's key stands in for one, prefixed with
// the session: msg_id is matched across sessions to catch a fork's copied
// turns (store.TurnPaidElsewhere), and a bare key repeats in every file.
// Migration 0037 writes the same value for rows stored before. "" for no turn.
func turnMsgID(s *Session, turnKey string) string {
	if turnKey == "" {
		return ""
	}
	return s.ID + "/" + turnKey
}

// subagentStop stores the end of a subagent's request as `agent.stop` under
// its agent id, the event Claude Code's SubagentStop hook is stored as, with
// its final answer as `last_assistant_message`: the cockpit lists it among
// the finished, and opened, shows that answer. A request it starts after
// (its parent sent it more work) makes it work again, as a newer event than
// its stop.
func (in *Ingester) subagentStop(ctx context.Context, s *Session, st SubagentStop, info rollup.SessionInfo) error {
	fields := map[string]any{"session_id": s.ID, "cwd": s.Cwd}
	if st.Message != "" {
		fields["last_assistant_message"] = ingest.ClipAssistantText(st.Message)
	}
	subagentFields(s, fields)
	payload, _ := json.Marshal(fields)
	return in.record(ctx, &event.Event{
		Ts:        st.At,
		SessionID: s.ID,
		Source:    event.SourceCodex,
		Kind:      event.KindAgentStop,
		Payload:   payload,
		Key:       st.Key,
		AgentID:   subagentID(s),
	}, info, "subagent stop")
}

// subagentFields marks a subagent's event as its sidechain, and names it as
// Claude Code's hooks name theirs — `agent_type` — with the task its parent
// gave it as `agent_description` (Session.SubagentType, SubagentTask): Codex
// writes the task's brief encrypted, so the parent's call cannot say it.
// Nothing for any other file.
func subagentFields(s *Session, fields map[string]any) {
	if !s.Subagent {
		return
	}
	fields["sidechain"] = true
	if s.SubagentType != "" {
		fields["agent_type"] = s.SubagentType
	}
	if s.SubagentTask != "" {
		fields["agent_description"] = s.SubagentTask
	}
}

// subagentID is the agent_id a subagent's events carry — its own thread id, as
// a Claude Code subagent's carry its agentId — and "" for everything else.
func subagentID(s *Session) string {
	if s.Subagent {
		return s.ThreadID
	}
	return ""
}

// toolInput normalises a call's arguments to an object.
//
// Codex spells them three ways: a `custom_tool_call` carries a JSON string of
// JavaScript (`exec`) or of a patch (`apply_patch`); a `function_call` carries
// its arguments as a JSON string holding an object (every one on the owner's
// machine, 2,955 of them); a few older records carry the object itself.
// Downstream code reads `tool_input` as an object, so the object is used
// wherever there is one, and any other string is wrapped under `command`.
// Before the string-holding-an-object case was unwrapped, every `shell`,
// `js` and `wait` call was stored as `{"command": "{\"command\":[…]}"}` and
// shown as that JSON.
//
// `shell`'s `command` is an argv array; it becomes the command line under
// `command`, as Claude Code's Bash carries it, with the array kept as `argv`.
func toolInput(c ToolCall) map[string]any {
	raw := c.Input
	if raw == "" {
		return map[string]any{}
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err == nil {
		return shellLine(obj)
	}
	var str string
	if err := json.Unmarshal([]byte(raw), &str); err == nil {
		if strings.HasPrefix(strings.TrimSpace(str), "{") && json.Unmarshal([]byte(str), &obj) == nil {
			return shellLine(obj)
		}
		return map[string]any{"command": str}
	}
	return map[string]any{"command": raw}
}

// shellLine turns an argv `command` into the line it runs: the script of a
// `<shell> -lc <script>` (how Codex runs nearly everything), else the words
// joined with spaces.
func shellLine(obj map[string]any) map[string]any {
	argv, ok := obj["command"].([]any)
	if !ok {
		return obj
	}
	words := make([]string, 0, len(argv))
	for _, w := range argv {
		s, ok := w.(string)
		if !ok {
			return obj
		}
		words = append(words, s)
	}
	line := strings.Join(words, " ")
	if len(words) == 3 && (words[1] == "-lc" || words[1] == "-c") {
		line = words[2]
	}
	obj["argv"] = argv
	obj["command"] = line
	return obj
}

// syncTools gives each stored call of this transcript the call id and the
// normalised input it would be stored with today, where its row lacks them,
// and returns how many rows changed.
//
// Calls stored before results were read carry no `tool_use_id`, so nothing
// could ever pair them with their output, and the chat showed every one as
// running forever; a `function_call`'s input was stored as the JSON string it
// arrives as (toolInput). Keys are idempotent, so a re-read never rewrites a
// row: this is the one place a Codex call's payload changes after it is
// stored, and it rewrites only `tool_use_id` and `tool_input`, only on the row
// whose key and timestamp match the record (the reason syncText gives).
func (in *Ingester) syncTools(ctx context.Context, s *Session) (int, error) {
	if len(s.Tools) == 0 || in.rec == nil || in.rec.Store == nil {
		return 0, nil
	}
	want := make(map[string]ToolCall, len(s.Tools))
	for _, c := range s.Tools {
		if !c.At.IsZero() {
			want[c.Key] = c
		}
	}
	rows, err := in.rec.Store.DB().QueryContext(ctx,
		`SELECT id, COALESCE(key,''), ts,
		        COALESCE(json_extract(`+store.ZPayload+`,'$.tool_use_id'),''),
		        COALESCE(json_extract(`+store.ZPayload+`,'$.tool_input'),'{}')
		   FROM events
		  WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND source = ? AND kind = ? AND json_valid(`+store.ZPayload+`)`,
		s.ID, string(event.SourceCodex), string(event.KindToolPre))
	if err != nil {
		return 0, err
	}
	type fix struct {
		id    int64
		useID string
		input []byte
	}
	var todo []fix
	for rows.Next() {
		var id, ts int64
		var key, useID, stored string
		if err := rows.Scan(&id, &key, &ts, &useID, &stored); err != nil {
			_ = rows.Close()
			return 0, err
		}
		c, ok := want[key]
		if !ok || c.At.UnixMilli() != ts {
			continue
		}
		input, _ := json.Marshal(toolInput(c))
		if useID == c.CallID && sameJSON(stored, input) {
			continue
		}
		todo = append(todo, fix{id: id, useID: c.CallID, input: input})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if len(todo) == 0 {
		return 0, nil
	}
	err = in.rec.Store.WithTx(ctx, func(q store.Querier) error {
		for _, f := range todo {
			if f.useID == "" {
				if _, err := q.ExecContext(ctx,
					`UPDATE events SET payload = json_set(`+store.ZPayload+`, '$.tool_input', json(?)) WHERE id = ?`,
					string(f.input), f.id); err != nil {
					return err
				}
			} else if _, err := q.ExecContext(ctx,
				`UPDATE events SET payload = json_set(`+store.ZPayload+`, '$.tool_use_id', ?, '$.tool_input', json(?)) WHERE id = ?`,
				f.useID, string(f.input), f.id); err != nil {
				return err
			}
			// The Tools screen groups the call by its input, stored beside it.
			if err := store.RefreshToolFields(ctx, q, f.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(todo), nil
}

// sameJSON reports whether two JSON texts hold the same value, whatever their
// key order or escaping.
func sameJSON(a string, b []byte) bool {
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// backfillChat stores, once, the prompts and tool results of the transcripts
// read before either was, and pairs their stored calls (syncTools).
//
// The ordinary pass skips every file it has already read (see restoreSeen),
// so each transcript the pass did not just read is parsed once more. Prompts
// and results are recorded under their own keys — a file read twice inserts
// nothing the second time — and the turns and calls already stored are not
// recorded again. Like backfillText it runs in the importer's goroutine after
// the first pass, and an interrupted run starts over on the next start, which
// is safe for the same reason.
func (in *Ingester) backfillChat(ctx context.Context, files []Transcript, readNow map[string]bool) {
	if in.rec == nil || in.rec.Store == nil {
		return
	}
	if done, _ := in.rec.Store.GetMeta(ctx, store.MetaCodexChatBackfilled); done == "1" {
		return
	}
	start := time.Now()
	var parsed, stored, paired int
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		if readNow[f.Path] {
			continue // the pass just read it: everything is already stored
		}
		s, err := ParseFile(f.Path)
		if err != nil || s.Imported {
			continue
		}
		parsed++
		in.link(ctx, s)
		info := rollup.SessionInfo{Cwd: s.Cwd, Agent: Agent, Subscription: in.Subscription}
		before := in.Stats().Events
		for _, p := range s.Prompts {
			if err := in.prompt(ctx, s, p, info); err != nil {
				in.log.Debug("codex chat backfill", "component", "codex", "session_id", s.ID, "err", err)
			}
		}
		for _, r := range s.Results {
			if err := in.result(ctx, s, r, info); err != nil {
				in.log.Debug("codex chat backfill", "component", "codex", "session_id", s.ID, "err", err)
			}
		}
		stored += in.Stats().Events - before
		n, err := in.syncTools(ctx, s)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			in.log.Debug("codex chat backfill", "component", "codex", "session_id", s.ID, "err", err)
		}
		paired += n
	}
	if err := in.rec.Store.SetMeta(ctx, store.MetaCodexChatBackfilled, "1"); err != nil {
		return
	}
	in.log.Info("codex prompts and tool results read from the transcripts",
		"component", "codex", "transcripts", parsed, "events", stored, "calls", paired,
		"took_ms", time.Since(start).Milliseconds())
}

// repriceSession fills in the model on turns already stored without one, and
// prices them.
//
// It exists because the first release of this importer read the model from
// `turn_context` alone, which 96 of 100 real transcripts do not carry — so
// those turns were stored with real tokens and no model, and no cost. Reading
// the second source fixes every *future* import and reaches none of the rows
// already written: event keys are idempotent by design, so a re-read is a
// no-op rather than a correction.
//
// A migration could not do this. `events.payload` is stored verbatim and the
// answer can normally be read back out of it — that is how the /clear
// reclassification worked — but here the payload records `"model": ""`,
// because the model was never captured. The transcripts on disk are the only
// place the answer exists.
//
// It invents nothing: it reads the same file the row came from, and touches
// only rows of ours that have no model at all. A turn that already names one
// is left alone, whatever it says.
func (in *Ingester) repriceSession(ctx context.Context, s *Session) error {
	if s.Model == "" || in.rec == nil || in.rec.Table == nil {
		return nil
	}
	// Only rows this file wrote. A subagent shares its parent's session id,
	// and one file's model must not be stamped onto the other's turns.
	mine := make(map[string]string, len(s.Turns))
	for _, t := range s.Turns {
		mine[t.Key] = turnModel(s, t)
	}
	db := in.rec.Store.DB()
	rows, err := db.QueryContext(ctx,
		`SELECT id, COALESCE(key,''), ts, tokens_in, tokens_out, cache_read, cache_write
		   FROM events
		  WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND source = ? AND kind = ?
		    AND COALESCE(model, '') = ''`,
		s.ID, string(event.SourceCodex), string(event.KindTurnAssistant))
	if err != nil {
		return err
	}
	type row struct {
		id     int64
		ts     int64
		model  string
		tokens event.TokenDelta
	}
	var todo []row
	for rows.Next() {
		var r row
		var key string
		var in64, out64, cr, cw sql.NullInt64
		if err := rows.Scan(&r.id, &key, &r.ts, &in64, &out64, &cr, &cw); err != nil {
			_ = rows.Close()
			return err
		}
		if r.model = mine[key]; r.model == "" {
			continue
		}
		r.tokens = event.TokenDelta{In: in64.Int64, Out: out64.Int64, CacheRead: cr.Int64, CacheWrite: cw.Int64}
		todo = append(todo, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(todo) == 0 {
		return nil
	}
	loc := in.rec.Location
	if loc == nil {
		loc = time.Local
	}
	for _, r := range todo {
		// Priced at the turn's own timestamp, like every other turn: a price
		// that has since changed was the real one for the work that ran under
		// it.
		at := time.UnixMilli(r.ts)
		usd, ok := in.rec.Table.PriceAt(r.model, r.tokens, at)
		if !ok {
			continue
		}
		// The totals move with the event, in one transaction. Updating the
		// event alone left the session total without the cost and the day's
		// tokens filed under a model with no name — every screen reading the
		// rollups disagreeing with the events they were built from.
		err := in.rec.Store.WithTx(ctx, func(q store.Querier) error {
			res, err := q.ExecContext(ctx,
				`UPDATE events SET model = ?, cost_usd = ? WHERE id = ? AND COALESCE(model,'') = ''`,
				r.model, usd, r.id)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil
			}
			if _, err := store.AddStats(ctx, q, store.Stats{SessionID: s.ID, CostUSD: usd}); err != nil {
				return err
			}
			day := at.In(loc).Format("2006-01-02")
			project := store.ProjectFromCwd(s.Cwd)
			tokens := r.tokens.Total()
			if err := store.AddDaily(ctx, q, day, project, "", -tokens, 0, false); err != nil {
				return err
			}
			return store.AddDaily(ctx, q, day, project, r.model, tokens, usd, false)
		})
		if err != nil {
			return err
		}
	}
	in.mu.Lock()
	in.stats.Repriced += len(todo)
	in.mu.Unlock()
	in.log.Info("codex turns repriced from the transcript",
		"component", "codex", "session_id", s.ID, "model", s.Model, "turns", len(todo))
	return nil
}

// Every start used to re-read every transcript: on the owner's machine 161
// files, 1.1GB, 30k events each written again only to be found a duplicate —
// minutes of parsing and a write transaction per event, at the moment the
// daemon is busiest. While it ran, the dashboard's reads queued and hook
// writes waited on the lock. The files already read are now remembered in
// the store, and a restart reads only what changed.

type savedFile struct {
	Mod     int64  `json:"m"`
	Size    int64  `json:"s"`
	Session string `json:"id"`
	// Imported: a thread imported from another agent, which stores no
	// events, so there are none to check for on restore.
	Imported bool `json:"x,omitempty"`
}

// restoreSeen trusts a remembered file only while the store still has its
// session's Codex events. A migration that deletes them to re-import (0022
// and 0023 did) must find the file unread, or the re-import never happens.
func (in *Ingester) restoreSeen(ctx context.Context) {
	if in.rec == nil || in.rec.Store == nil {
		return
	}
	raw, err := in.rec.Store.GetMeta(ctx, in.seenKey())
	if err != nil || raw == "" {
		return
	}
	var saved map[string]savedFile
	if json.Unmarshal([]byte(raw), &saved) != nil {
		return
	}
	db := in.rec.Store.DB()
	in.mu.Lock()
	defer in.mu.Unlock()
	for path, f := range saved {
		if f.Session == "" {
			continue
		}
		if f.Imported {
			in.seen[path] = fileState{mod: time.Unix(0, f.Mod), size: f.Size, session: f.Session, imported: true}
			continue
		}
		var one int
		err := db.QueryRowContext(ctx,
			`SELECT 1 FROM events WHERE sid = (SELECT sid FROM sessions WHERE session_id = ?) AND source = ? LIMIT 1`,
			f.Session, string(event.SourceCodex)).Scan(&one)
		if err != nil {
			continue
		}
		in.seen[path] = fileState{mod: time.Unix(0, f.Mod), size: f.Size, session: f.Session}
	}
	in.stats.Sessions = len(in.seen)
}

// forgetMoved drops files that are no longer on disk from the read set, and
// reports whether it changed anything.
//
// Archiving a Codex thread renames its rollout from sessions/YYYY/MM/DD/ into
// archived_sessions/. Nothing is double-counted when the file turns up at its
// new path: every event's key is `codex:{turn,tool}:<line>` scoped to the
// session id the file carries, and neither changes in a rename, so a re-read
// finds every event a duplicate. But a re-read is still a full parse of a file
// that can be tens of megabytes, and the old path would linger in the read set
// and in `caprock status`'s transcript count. So a file that vanished is
// forgotten, and one that reappears elsewhere with the same name, modification
// time and size — which a rename preserves — keeps its "already read" state.
func (in *Ingester) forgetMoved(files []Transcript) bool {
	present := make(map[string]bool, len(files))
	for _, f := range files {
		present[f.Path] = true
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	changed := false
	gone := map[string]fileState{}
	for p, st := range in.seen {
		if present[p] {
			continue
		}
		delete(in.seen, p)
		delete(in.tails, p)
		changed = true
		if st.session != "" {
			gone[filepath.Base(p)] = st
		}
	}
	if len(gone) > 0 {
		for _, f := range files {
			if _, ok := in.seen[f.Path]; ok {
				continue
			}
			if st, ok := gone[filepath.Base(f.Path)]; ok && st.mod.Equal(f.Modified) && st.size == f.Size {
				in.seen[f.Path] = st
			}
		}
	}
	if changed {
		in.stats.Sessions = len(in.seen)
	}
	return changed
}

func (in *Ingester) saveSeen(ctx context.Context) {
	if in.rec == nil || in.rec.Store == nil {
		return
	}
	in.mu.Lock()
	saved := make(map[string]savedFile, len(in.seen))
	for path, f := range in.seen {
		if f.session != "" {
			saved[path] = savedFile{Mod: f.mod.UnixNano(), Size: f.size, Session: f.session, Imported: f.imported}
		}
	}
	in.mu.Unlock()
	b, err := json.Marshal(saved)
	if err != nil {
		return
	}
	if err := in.rec.Store.SetMeta(ctx, in.seenKey(), string(b)); err != nil {
		in.log.Debug("remember codex files read", "component", "codex", "err", err)
	}
}
