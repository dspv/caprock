package brain

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
)

// Defaults and pacing. None of these is a claim about cost: what a read
// costs is what claude reports, recorded per read and summed for the cap.
const (
	// DefaultModel is passed to claude --model unless the user picks another.
	DefaultModel = "haiku"
	// DefaultDailyTokens caps what the extraction spends in a rolling day.
	DefaultDailyTokens = 300_000
	// Interval is how often the extraction wakes; each wake makes at most
	// Batch calls to claude. A session with more unread prose than one read
	// sends (MaxInputChars) is read in chunks, oldest first and back to
	// back, each chunk one of the wake's Batch calls; what is left of it
	// waits for the next wake, which picks it up first. A wake that made a
	// full Batch is followed by the next after Continue, not Interval: while
	// a build has sessions waiting it reads one after another, within the
	// daily cap, so the screen shows it working instead of a pause of five
	// minutes between every four.
	Interval = 5 * time.Minute
	Batch    = 4
	Continue = 3 * time.Second
	// IdleAfter is how long a session must have been quiet before it is read,
	// so a read sees a finished stretch of work, not the middle of a turn.
	IdleAfter = 10 * time.Minute
	// RecentWindow is how far back the reads go by themselves: a session is
	// read only when its last event is within it (ADR-063, amended
	// 2026-12-01). Older unread sessions are left, counted on their own and
	// read only when the user turns on Read them too (config ReadOlder),
	// newest first within the same daily limit. Two weeks because it is the
	// span the catch-up already measures a read's mean cost over
	// (catchUpWindow), what a new session is handed is about the work in
	// hand rather than last month's, and at the default limit a read's
	// measured overhead alone (OverheadTokens) caps a day at about 69 reads,
	// so a much longer window is a queue the limit never reaches the end
	// of — the owner's ~6,462 waiting sessions on 2026-12-01.
	RecentWindow = 14 * 24 * time.Hour
	// MaxFailures failed reads of one session in a row, and it is skipped.
	MaxFailures = 4
	// retryAfter is the wait after a first failure; it doubles with each.
	retryAfter = 15 * time.Minute
	// OverheadTokens is what one read costs before any transcript: the
	// instructions and claude's own framing. Measured with Claude Code
	// 2.1.299 and Haiku on 2026-10-14: 4,318 input tokens for a one-line
	// transcript. Used only for the backfill's estimate.
	OverheadTokens = 4300
	// topicsSent is how many existing topics a read is shown to reuse.
	topicsSent = 60
)

// Engine runs the extraction in the background. Every field but the
// unexported ones is set before Start.
type Engine struct {
	Store *store.Store
	Bus   *bus.Bus
	Log   *slog.Logger
	Now   func() time.Time
	// Config is the extraction's settings, read on every wake.
	Config func() config.BrainConfig
	// ClaudeFound reports whether a claude binary is installed; with
	// Readers nil, Runner is claude's and the only reader.
	ClaudeFound func() bool
	// Readers is a runner per agent the reads can go through (ADR-103),
	// keyed by ReaderClaude, ReaderCodex, ReaderCursor, ReaderGemini and
	// ReaderAPI, the user's own API (ADR-138); nil
	// leaves Runner as the one reader, claude's. Installed reports whether
	// an agent's CLI is on this computer (nil: every runner given is).
	Readers   map[string]Runner
	Installed func(agent string) bool
	// HandoffOn reports whether new sessions are handed what the last one
	// left (Settings → Memory between sessions), which is how memories reach
	// agents. Nil reads as off.
	HandoffOn func() bool
	// RecallOn reports whether prompts bring matching memories (ADR-111).
	RecallOn func() bool
	// DecisionKept is told, after a read kept at least one decision, the
	// folder of the session it read, so the project's instructions can be
	// suggested an update (ADR-122). It must not block. Nil: nobody listens.
	DecisionKept func(cwd string)
	Runner       Runner

	mu      sync.Mutex
	running bool
	// reading is the session a read is asking claude about right now.
	reading   *Reading
	lastWake  time.Time
	lastError string
	kick      chan struct{}
	// nextWake is when the loop wakes next: a minute after Start, Interval
	// after each wake, at once after a Kick. Zero until Start.
	nextWake time.Time
	// stopped is closed when Start's loop has returned (Wait).
	stopped chan struct{}
	// cur is the reader the running wake reads with; picked as it starts.
	cur *Pick
	// mcp is the last count of sessions that called Caprock's tools, made
	// at mcpAt (use.go).
	mcp   []store.BrainMCPAgent
	mcpAt time.Time

	// countMu is held while the status's figures are counted, and counts
	// is the last count (counted).
	countMu sync.Mutex
	counts  *statusCounts

	// used is the old decisions waiting for a check on use (conflictuse.go),
	// each with when it was first used, unix ms; its own lock, so a use
	// never waits for a wake.
	usedMu sync.Mutex
	used   map[int64]int64
}

// Wait blocks until the loop Start began has returned, after its context
// ended; at once when Start never ran. The daemon waits here before closing
// the database a wake reads.
func (e *Engine) Wait() {
	e.mu.Lock()
	ch := e.stopped
	e.mu.Unlock()
	if ch != nil {
		<-ch
	}
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) log() *slog.Logger {
	if e.Log != nil {
		return e.Log
	}
	return slog.Default()
}

// Enabled reports whether the extraction may run now: a yes from the user.
// No licence is needed (owner decision, 2026-10-14).
func (e *Engine) Enabled() bool {
	c := e.Config()
	return c.Auto != nil && *c.Auto
}

// Start runs the extraction until ctx ends: a first wake a minute after
// start, then every Interval, and at once after Kick.
func (e *Engine) Start(ctx context.Context) {
	e.mu.Lock()
	if e.kick == nil {
		e.kick = make(chan struct{}, 1)
	}
	kick := e.kick
	e.nextWake = e.now().Add(time.Minute)
	stopped := make(chan struct{})
	e.stopped = stopped
	e.mu.Unlock()
	go func() {
		defer close(stopped)
		// Before any wake, so nothing reads a memory the filter would change.
		e.ScrubOnce(ctx)
		t := time.NewTimer(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-kick:
			}
			e.JudgeUse(ctx)
			n, err := e.Wake(ctx)
			if err != nil && ctx.Err() == nil {
				e.log().Warn("second brain: a wake failed", "component", "brain", "err", err)
			}
			wait := Interval
			if n >= Batch {
				// More may be waiting: go on after a breath.
				wait = Continue
			}
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
			t.Reset(wait)
			e.mu.Lock()
			e.nextWake = e.now().Add(wait)
			if len(kick) > 0 {
				// A Kick arrived during the wake: the next one is now.
				e.nextWake = e.now()
			}
			e.mu.Unlock()
		}
	}()
}

// Kick asks for a wake now (a setting turned on, a backfill asked for). It
// never blocks and never runs the wake itself: the wake runs on Start's
// goroutine, under the daemon's context rather than a request's. Kicks that
// arrive together make one wake, and a wake already running is not doubled
// (Wake runs one at a time).
func (e *Engine) Kick() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.kick == nil {
		return
	}
	select {
	case e.kick <- struct{}{}:
	default:
	}
	e.nextWake = e.now()
}

// Wake reads up to Batch sessions, if the extraction may run, and returns
// how many calls it made. With no session waiting it re-tags memories that
// have no keywords instead (retag.go), then, at night on an idle machine,
// reads older memories for names (names.go). One wake at a time.
func (e *Engine) Wake(ctx context.Context) (int, error) {
	// A read while migration 0073's move runs would move a session's cursor
	// past its older turns before they are back.
	if !e.Enabled() || (e.Store != nil && e.Store.Moving()) {
		return 0, nil
	}
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return 0, nil
	}
	e.running = true
	e.lastWake = e.now()
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.running = false
		e.mu.Unlock()
	}()
	p := e.pick(ctx)
	if p.Runner == nil {
		// Nothing to read with: nothing is tried, so no session's read is
		// recorded as failed and given up for want of an agent. The status
		// says what is needed (Pick.Problem).
		e.setError(p.Problem)
		return 0, nil
	}
	e.mu.Lock()
	e.cur = &p
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.cur = nil
		e.mu.Unlock()
	}()
	if err := e.FindGaps(ctx); err != nil && ctx.Err() == nil {
		e.log().Warn("second brain: finding the skipped spans failed", "component", "brain", "err", err)
	}
	n, err := e.wakeReads(ctx)
	// The decisions this wake kept, and any kept by hand or on another
	// computer since, against the project's current ones (conflicts.go): one
	// call at most, after the reads, never counted among them.
	if err == nil && ctx.Err() == nil {
		if _, cerr := e.checkConflicts(ctx); cerr != nil && ctx.Err() == nil {
			e.log().Warn("second brain: the conflict check failed", "component", "brain", "err", cerr)
		}
		// The old decisions used since (conflictuse.go): only when the wake
		// had calls to spare, so nothing waits to be read, and only from
		// what the daily limit leaves.
		if ctx.Err() == nil && n < e.batch() {
			if _, cerr := e.checkOnUse(ctx); cerr != nil && ctx.Err() == nil {
				e.log().Warn("second brain: the conflict check on use failed", "component", "brain", "err", cerr)
			}
			// Old questions something kept later may have settled
			// (questions.go), under the same terms.
			if ctx.Err() == nil {
				if _, cerr := e.checkQuestions(ctx); cerr != nil && ctx.Err() == nil {
					e.log().Warn("second brain: the check of open questions failed", "component", "brain", "err", cerr)
				}
			}
		}
	}
	return n, err
}

// wakeReads is a wake's reads: the sessions waiting, else the catch-up, the
// re-tag and the names backfill, within the wake's Batch calls.
func (e *Engine) wakeReads(ctx context.Context) (int, error) {
	cands, err := e.candidates(ctx, 25)
	if err != nil {
		return 0, err
	}
	if len(cands) == 0 {
		// No session waits: the wake's calls go to the catch-up of skipped
		// text (catchup.go), then what is left of them to the re-tag
		// (retag.go); a session that comes to wait overtakes both at the
		// next wake.
		read, err := e.readGaps(ctx, 0)
		if err != nil || read >= e.batch() {
			return read, err
		}
		tagged, err := e.retag(ctx, e.batch()-read)
		if err != nil || read+tagged >= e.batch() {
			return read + tagged, err
		}
		named, err := e.names(ctx, e.batch()-read-tagged)
		return read + tagged + named, err
	}
	read := 0
	for _, c := range cands {
		// A long session's chunks, oldest first, until it is read through
		// or the wake's Batch calls are spent. Each chunk moves the cursor,
		// so the loop always ends.
		for {
			if read >= e.batch() || ctx.Err() != nil || !e.Enabled() {
				return read, nil //nolint:nilerr // a cancelled wake ends quietly, as it always has
			}
			if msg := e.capReached(ctx); msg != "" {
				e.setError(msg)
				return read, nil
			}
			did, through, err := e.readSession(ctx, c)
			if did {
				read++
			}
			if err != nil {
				// A failure is recorded and retried later; the next session goes on.
				e.setError(err.Error())
				e.log().Warn("second brain: a read failed", "component", "brain", "session", c.SessionID, "err", err)
				break
			}
			if through <= c.Cursor || through >= c.MaxEventID {
				break
			}
			c.Cursor = through
		}
	}
	// The catch-up only when no session waits: new sessions come first.
	if rest, err := e.candidates(ctx, 25); err != nil || len(rest) > 0 {
		return read, err
	}
	return e.readGaps(ctx, read)
}

func (e *Engine) setError(s string) {
	e.mu.Lock()
	e.lastError = s
	e.mu.Unlock()
}

// readFrom is how far back the extraction reads: when it was turned on, or
// the backfill's start when that is earlier.
func (e *Engine) readFrom() int64 {
	c := e.Config()
	from := c.Since
	if c.BackfillSince > 0 && (from == 0 || c.BackfillSince < from) {
		from = c.BackfillSince
	}
	return from
}

// windowStart is where the recent window begins now: RecentWindow ago.
func (e *Engine) windowStart() int64 {
	return e.now().Add(-RecentWindow).UnixMilli()
}

// queueFrom is how far back the reads go: the recent window's start, or the
// reach (readFrom) when that is later; the whole reach once the user turned
// on reading older sessions too.
func (e *Engine) queueFrom() int64 {
	from := e.readFrom()
	if e.Config().ReadOlderOn() {
		return from
	}
	return max(from, e.windowStart())
}

// candidates lists sessions with unread events, quiet for IdleAfter, that
// are not waiting out a failure, newest first: those in the queue's reach
// (queueFrom), so an older session is not read, nor counted as waiting,
// unless the user asked for the older ones too.
//
// A session started at a filesystem root or in the home directory itself
// (store.RootOrHome) is marked never read (store.MarkBrainRootOrHome) as
// it is met and left out, so it is neither read nor counted as waiting; the
// list is asked again while marks thinned a full one.
func (e *Engine) candidates(ctx context.Context, limit int) ([]store.BrainCandidate, error) {
	now := e.now()
	var all []store.BrainCandidate
	for pass := 0; ; pass++ {
		got, err := store.BrainCandidates(ctx, e.Store.DB(), e.queueFrom(), now.Add(-IdleAfter).UnixMilli(), limit)
		if err != nil {
			return nil, err
		}
		all = got[:0]
		marked := 0
		for _, c := range got {
			if store.RootOrHome(c.Cwd) {
				if err := store.MarkBrainRootOrHome(ctx, e.Store.DB(), c, now.UnixMilli()); err != nil {
					return nil, err
				}
				marked++
				continue
			}
			all = append(all, c)
		}
		if marked == 0 || len(got) < limit || pass >= 20 {
			break
		}
	}
	out := all[:0]
	for _, c := range all {
		n, last, err := store.BrainFailures(ctx, e.Store.DB(), c.SessionID)
		if err != nil {
			return nil, err
		}
		if n > 0 && now.UnixMilli() < last+(retryAfter<<(n-1)).Milliseconds() {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

func (e *Engine) dailyCap() int64 {
	if n := e.Config().DailyTokens; n > 0 {
		return int64(n)
	}
	return DefaultDailyTokens
}

// batch is the most calls this wake makes: Batch, or one while the reader
// is failing, so a signed-out agent is tried once a wake rather than
// failing four sessions at a time.
func (e *Engine) batch() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != nil && e.cur.Failing {
		return 1
	}
	return Batch
}

// using is the reader the reads go through now, and its runner: the
// running wake's, else picked now.
func (e *Engine) using(ctx context.Context) (string, Runner) {
	e.mu.Lock()
	cur := e.cur
	e.mu.Unlock()
	if cur == nil {
		p := e.pick(ctx)
		cur = &p
	}
	return cur.Reader, cur.Runner
}

// newRun is a run record of the reader in use, with the model it is asked for.
func (e *Engine) newRun(ctx context.Context, r store.BrainRun) store.BrainRun {
	reader, _ := e.using(ctx)
	r.Reader, r.Model = reader, e.modelFor(reader)
	return r
}

// call asks the reader in use and fills the run with what it reported:
// the model, the tokens and the cost, or — from an agent that reports no
// tokens — none, marked NoUsage, never an estimate (ADR-103).
func (e *Engine) call(ctx context.Context, req Request, run *store.BrainRun) (Result, error) {
	reader, r := e.using(ctx)
	if r == nil {
		return Result{}, ErrNoReader
	}
	req.Model = e.modelFor(reader)
	res, err := r.Run(ctx, req)
	run.Reader = reader
	run.TokensIn, run.TokensOut, run.CostUSD = res.TokensIn, res.TokensOut, res.CostUSD
	if res.Model != "" {
		run.Model = res.Model
	}
	if err == nil {
		run.NoUsage = !res.UsageReported && res.TokensIn+res.TokensOut == 0
	} else {
		run.NoUsage = !ReportsTokens(reader)
	}
	return res, err
}

// dailyReads is the most calls in a rolling day whose agent reports no tokens.
func (e *Engine) dailyReads() int {
	if n := e.Config().DailyReads; n > 0 {
		return n
	}
	return DefaultDailyReads
}

func (e *Engine) noUsageReads(ctx context.Context) int {
	n, err := store.BrainNoUsageReadsSince(ctx, e.Store.DB(), e.now().Add(-24*time.Hour).UnixMilli())
	if err != nil {
		return 0
	}
	return n
}

// capReached says why no more calls may be made today, "" when they may:
// the reads' reported tokens reached the daily limit, or the reads that
// reported none reached the daily reads limit (ADR-103).
func (e *Engine) capReached(ctx context.Context) string {
	if e.spent(ctx) >= e.dailyCap() {
		return "today's token limit is reached; reading resumes as the day rolls over"
	}
	if e.noUsageReads(ctx) >= e.dailyReads() {
		return "today's reads limit is reached (the agent reports no tokens, so reads are counted); reading resumes as the day rolls over"
	}
	return ""
}

func (e *Engine) spent(ctx context.Context) int64 {
	n, err := store.BrainTokensSince(ctx, e.Store.DB(), e.now().Add(-24*time.Hour).UnixMilli())
	if err != nil {
		return 0
	}
	return n
}

// passagesPerRead is the most passages one read fetches. A read sends what
// fits in MaxInputChars of them; a full page that all fits still leaves the
// rest for the next read.
const passagesPerRead = 400

// chunk is the next read of a session after its cursor: the oldest unread
// passages that fit, and how far the cursor may move once they are read —
// past the last passage sent when some did not fit, else to the session's
// newest event.
func chunk(ctx context.Context, q store.Querier, c store.BrainCandidate, topics []string, known Known) (Input, int64, error) {
	passages, err := store.BrainPassagesBetween(ctx, q, c.SessionID, c.Cursor, c.MaxEventID, passagesPerRead)
	if err != nil {
		return Input{}, 0, err
	}
	in := BuildInputKnown(c.Project, topics, known, passages)
	text := passageText(in.Passages)
	if known.AskQuestions {
		// The open questions this chunk is about; not counted against
		// MaxInputChars either. One asked after it is not its to settle: a
		// backfill reads sessions older than what is kept.
		var asked int64
		for _, p := range in.Passages {
			asked = max(asked, p.Ts)
		}
		if known.Questions, err = store.BrainOpenQuestionsIn(ctx, q, c.Project, text, asked, KnownQuestions); err != nil {
			return Input{}, 0, err
		}
		in = BuildInputKnown(c.Project, topics, known, passages)
	}
	// What other projects keep about the names this chunk holds, so a read
	// can link across projects (ADR-112). The chunk is the same either
	// way: the listing is not counted against MaxInputChars.
	cross, err := store.BrainCrossFor(ctx, q, text, c.Project)
	if err != nil {
		return Input{}, 0, err
	}
	if len(cross.Entities) > 0 {
		known.Cross = cross
		in = BuildInputKnown(c.Project, topics, known, passages)
	}
	through := c.MaxEventID
	if (in.Cut || len(passages) >= passagesPerRead) && in.Through > c.Cursor && in.Through < c.MaxEventID {
		through = in.Through
	}
	return in, through, nil
}

// passageText is what a chunk's passages say, joined, for finding the
// names it holds.
func passageText(ps []store.BrainPassage) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// readSession reads the next chunk of one session: skips it when there is
// too little to say, gives up after MaxFailures, else asks claude and keeps
// what comes back. did is true when claude was called; through is how far
// the session's cursor now is when the read was recorded (below
// c.MaxEventID while unread prose remains), 0 when nothing was recorded.
//
// Too little to say at the end of a session that has not ended is held,
// not skipped: the cursor stays, so that prose is read with what the
// session says next, and the session is not looked at again until it has
// newer events or ends. Once it has ended, a short tail is marked read.
func (e *Engine) readSession(ctx context.Context, c store.BrainCandidate) (did bool, through int64, err error) {
	db := e.Store.DB()
	started := e.now().UnixMilli()
	run := e.newRun(ctx, store.BrainRun{SessionID: c.SessionID, FromEventID: c.Cursor, ThroughEventID: c.MaxEventID, StartedAt: started})
	n, _, err := store.BrainFailures(ctx, db, c.SessionID)
	if err != nil {
		return false, 0, err
	}
	if n >= MaxFailures {
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, "gave up after repeated failures", started
		_, err := store.InsertBrainRun(ctx, db, run)
		return false, 0, err
	}
	// A session in an excluded folder is recorded as skipped, with the
	// folder, and its cursor moved: nothing of it is read or sent, and it is
	// not looked at again until it has newer events. Decided here, at read
	// time, because the list can change after the session ran.
	if dir, ok := ExcludedFolder(e.Config().Exclude, c.Cwd, c.RepoRoot); ok {
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, store.BrainSkipExcluded+": "+dir, started
		if _, err := store.InsertBrainRun(ctx, db, run); err != nil {
			return false, 0, err
		}
		return false, c.MaxEventID, nil
	}
	c.Project = memoryProject(ctx, c)
	topics, err := store.BrainEntityTitles(ctx, db, store.BrainTopic, topicsSent)
	if err != nil {
		return false, 0, err
	}
	known, err := knownFor(ctx, db, c.Project)
	if err != nil {
		return false, 0, err
	}
	in, upTo, err := chunk(ctx, db, c, topics, known)
	if err != nil {
		return false, 0, err
	}
	run.ThroughEventID = upTo
	if !in.WorthReading() {
		run.Status, run.FinishedAt = store.BrainRunSkipped, started
		if upTo >= c.MaxEventID && !c.Ended {
			run.Held, run.Error = true, "held: too little to read yet"
			_, err := store.InsertBrainRun(ctx, db, run)
			return false, 0, err
		}
		if _, err := store.InsertBrainRun(ctx, db, run); err != nil {
			return false, 0, err
		}
		return false, upTo, nil
	}
	if err := e.ask(ctx, c, in, run, nil); err != nil {
		return true, 0, err
	}
	return true, upTo, nil
}

// ask sends one read to claude and keeps what comes back, recording the
// run; `also`, when set, runs inside the transaction that stores it. A
// failed call is recorded as a failed run, and its error returned.
func (e *Engine) ask(ctx context.Context, c store.BrainCandidate, in Input, run store.BrainRun, also func(q store.Querier) error) error {
	db := e.Store.DB()
	e.startReading(ctx, c, in.Passages, run.StartedAt)
	res, callErr := e.call(ctx, Request{System: System, Prompt: in.Prompt}, &run)
	if callErr == nil {
		e.setPhase(PhaseLinking)
	}
	run.FinishedAt = e.now().UnixMilli()
	if callErr != nil {
		// The read ends once it is recorded, so the frame that says so
		// finds it in the status.
		var runID int64
		defer func() { e.publishDone(e.stopReading(), runID, 0) }()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		run.Status, run.Error = store.BrainRunFailed, clip(callErr.Error(), 500)
		id, err := store.InsertBrainRun(ctx, db, run)
		if err != nil {
			return err
		}
		runID = id
		return callErr
	}
	run.Status = store.BrainRunOK
	var added []store.BrainNode
	var runID int64
	skipped := 0
	err := e.Store.WithTx(ctx, func(q store.Querier) error {
		id, err := store.InsertBrainRun(ctx, q, run)
		if err != nil {
			return err
		}
		runID = id
		added, skipped, err = keep(ctx, q, id, c, in, res.Memories, res.Entities, run.FinishedAt)
		if err != nil {
			return err
		}
		if err := store.SetBrainRunNodes(ctx, q, id, len(added)); err != nil {
			return err
		}
		if also != nil {
			return also(q)
		}
		return nil
	})
	r := e.stopReading()
	if err != nil {
		// Claude answered and its tokens are spent, but what it said could
		// not be stored: the transaction took the run's row with it. It is
		// recorded as a failed read outside it, so the tokens count toward
		// the daily limit and the session waits out the retry like any other
		// failure. Unrecorded, the same chunk was asked again at once, every
		// few seconds, for hours (2026-10-22).
		if ctx.Err() == nil {
			run.Status, run.Error = store.BrainRunFailed, clip("storing the answer: "+err.Error(), 500)
			if id, ierr := store.InsertBrainRun(ctx, db, run); ierr == nil {
				runID = id
			}
		}
		e.publishDone(r, runID, 0)
		return err
	}
	if skipped > 0 {
		e.log().Info("second brain: memories left out of a read", "component", "brain", "session", c.SessionID, "run", runID, "skipped", skipped)
	}
	e.setError("")
	agent := ""
	if r != nil {
		agent = r.Agent
	}
	for _, n := range added {
		e.publish(n, agent)
	}
	// After the memories, so a screen that waits for the read's end has
	// every one of them by then.
	e.publishDone(r, runID, len(added))
	if e.DecisionKept != nil && c.Cwd != "" {
		for _, n := range added {
			if n.Kind == store.BrainDecision {
				e.DecisionKept(c.Cwd)
				break
			}
		}
	}
	return nil
}

// knownFor is what a read of a session in project is shown of the brain.
// A session with no project is shown nothing: its memories hang off topics
// only, and another project-less session's decisions are not its own.
func knownFor(ctx context.Context, q store.Querier, project string) (Known, error) {
	if project == "" {
		return Known{}, nil
	}
	decs, err := store.BrainCurrentDecisions(ctx, q, project, KnownDecisions, false)
	if err != nil {
		return Known{}, err
	}
	recent, err := store.BrainRecentMemories(ctx, q, project, KnownRecent)
	return Known{Decisions: decs, Recent: recent, AskQuestions: true}, err
}

// dupScan is how many of a project's newest memories a new one's title is
// compared with before it is kept.
const dupScan = 300

// keep stores the memories a read returned, each linked to its project, its
// topics, the memories it names in the answer and the shown memories it
// cites, and returns the new nodes. A memory whose title is near one the
// project already keeps (store.BrainTitlesNear), or one kept earlier in the
// same answer, is left out.
//
// One memory that cannot be stored never costs the read the others: a
// memory with no title takes one from its summary (titleFromSummary), and
// one still invalid after that is left out and counted in skipped, as is a
// topic the store refuses; a project the store refuses leaves the memories
// in no project. Only a database failure fails the read.
func keep(ctx context.Context, q store.Querier, runID int64, c store.BrainCandidate, in Input, mems []Memory, ents []Entity, now int64) (added []store.BrainNode, skipped int, err error) {
	passages := in.Passages
	if len(mems) > MaxMemories {
		mems = mems[:MaxMemories]
	}
	existing, err := store.BrainRecentMemories(ctx, q, c.Project, dupScan)
	if err != nil {
		return nil, 0, err
	}
	var titles []string
	for _, m := range existing {
		titles = append(titles, m.Title)
	}
	isDup := func(title string) bool {
		for _, t := range titles {
			if store.BrainTitlesNear(title, t) {
				return true
			}
		}
		return false
	}
	// The passage a memory cites, else the last answer read.
	var lastAnswer store.BrainPassage
	for _, p := range passages {
		if !p.User {
			lastAnswer = p
		}
	}
	var projectID int64
	if c.Project != "" {
		id, err := store.EnsureBrainEntity(ctx, q, store.BrainProject, c.Project, store.BrainSource{}, false, runID, now)
		switch {
		case errors.Is(err, store.ErrBrainInvalid):
			// memoryProject keeps such a label out; should one get through,
			// the memories hang off their topics instead of failing the read.
		case err != nil:
			return nil, 0, err
		default:
			projectID = id
		}
	}
	ids := make([]int64, len(mems))
	for i, m := range mems {
		kind := strings.ToLower(strings.TrimSpace(m.Kind))
		if !store.IsBrainKind(kind) || store.IsBrainEntity(kind) || kind == store.BrainNote {
			kind = store.BrainIdea
		}
		// A model asked for plain text still sends Markdown now and then; a
		// title is one line, so its heading marks and stray newlines go.
		m.Title = strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(m.Title), "#> ")), " ")
		if store.NormTitle(m.Title) == "" {
			m.Title = titleFromSummary(m.Summary)
		}
		if store.NormTitle(m.Title) == "" {
			skipped++
			continue
		}
		if isDup(m.Title) {
			continue
		}
		src := lastAnswer
		if m.Passage >= 1 && m.Passage <= len(passages) {
			src = passages[m.Passage-1]
		}
		n, _, err := store.InsertBrainNode(ctx, q, store.BrainNode{
			Kind: kind, Title: m.Title, Summary: m.Summary, RunID: runID, Keywords: m.Keywords,
			Source: store.BrainSource{SessionID: c.SessionID, EventID: src.EventID, Ts: src.Ts, Project: c.Project},
		}, now)
		if err != nil {
			if errors.Is(err, store.ErrBrainInvalid) {
				skipped++
				continue
			}
			return nil, 0, err
		}
		ids[i] = n.ID
		added = append(added, n)
		titles = append(titles, n.Title)
		if projectID > 0 {
			if err := store.LinkBrain(ctx, q, n.ID, projectID, store.EdgePartOf, 1, now); err != nil {
				return nil, 0, err
			}
		}
		for j, t := range m.Topics {
			if j >= 3 || store.NormTitle(t) == "" {
				continue
			}
			tid, err := store.EnsureBrainEntity(ctx, q, store.BrainTopic, t, store.BrainSource{}, false, runID, now)
			if errors.Is(err, store.ErrBrainInvalid) {
				continue
			}
			if err != nil {
				return nil, 0, err
			}
			if err := store.LinkBrain(ctx, q, n.ID, tid, store.EdgePartOf, 1, now); err != nil {
				return nil, 0, err
			}
		}
	}
	for i, m := range mems {
		if ids[i] == 0 {
			continue
		}
		// What it says of the memories the read was shown: only ids that
		// were listed count, so a stray number never touches another
		// project's memory.
		if strings.EqualFold(strings.TrimSpace(m.Kind), store.BrainDecision) {
			for _, old := range m.Supersedes {
				if !in.Decisions[old] {
					continue
				}
				if err := store.BrainSupersede(ctx, q, ids[i], old, now); err != nil && !errors.Is(err, store.ErrBrainInvalid) {
					return nil, 0, err
				}
			}
		}
		// BrainSupersede refuses an answer that is not a decision or a
		// finding.
		for _, id := range m.Answers {
			if !in.Questions[id] {
				continue
			}
			if err := store.BrainSupersede(ctx, q, ids[i], id, now); err != nil && !errors.Is(err, store.ErrBrainInvalid) {
				return nil, 0, err
			}
		}
		for _, link := range []struct {
			to   []int64
			kind string
		}{{m.RelatedIDs, store.EdgeRelates}, {m.ContradictsIDs, store.EdgeContradicts}} {
			for _, id := range link.to {
				if in.Shown[id] && id != ids[i] {
					if err := store.LinkBrain(ctx, q, ids[i], id, link.kind, 1, now); err != nil {
						return nil, 0, err
					}
				}
			}
		}
		for _, link := range []struct {
			to   []int
			kind string
		}{{m.Related, store.EdgeRelates}, {m.Contradicts, store.EdgeContradicts}} {
			for _, j := range link.to {
				if j >= 0 && j < len(ids) && j != i && ids[j] != 0 {
					if err := store.LinkBrain(ctx, q, ids[i], ids[j], link.kind, 1, now); err != nil {
						return nil, 0, err
					}
				}
			}
		}
	}
	if err := keepEntities(ctx, q, runID, ents, mems, ids, now); err != nil {
		return nil, 0, err
	}
	return added, skipped, nil
}

// keepEntities stores the names a read gave (ADR-112), each found by its
// name or an alias or made, and links every memory of the answer that
// mentions it — named by index, or whose title, summary or keywords hold
// one of its names as a whole word — with a mentions edge. An entity is
// kept even when the read kept no memory. One the store refuses, one on
// the stop-list and one of an unknown type are left out.
func keepEntities(ctx context.Context, q store.Querier, runID int64, ents []Entity, mems []Memory, ids []int64, now int64) error {
	if len(ents) == 0 {
		return nil
	}
	if len(ents) > MaxEntities {
		ents = ents[:MaxEntities]
	}
	ix, err := store.LoadBrainEntityIndex(ctx, q)
	if err != nil {
		return err
	}
	docs := make([]string, len(mems))
	for i, m := range mems {
		if ids[i] != 0 {
			docs[i] = store.FoldSearch(m.Title + "\n" + m.Summary + "\n" + strings.Join(m.Keywords, ", "))
		}
	}
	for _, en := range ents {
		en.Type = strings.ToLower(strings.TrimSpace(en.Type))
		if entityStopped(en.Name) {
			continue
		}
		id, _, err := ix.Keep(ctx, q, store.BrainNamedEntity{Name: en.Name, Type: en.Type, Aliases: en.Aliases, What: en.What}, runID, now)
		if errors.Is(err, store.ErrBrainInvalid) {
			continue
		}
		if err != nil {
			return err
		}
		names := ix.Names(id)
		for i := range mems {
			if ids[i] == 0 {
				continue
			}
			named := slices.Contains(en.Memories, i)
			for _, n := range names {
				if named {
					break
				}
				named = store.BrainNamesText(docs[i], n)
			}
			if named {
				if err := store.LinkBrain(ctx, q, ids[i], id, store.EdgeMentions, 1, now); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// entityStop are names a read never keeps as an entity: languages,
// libraries and the common tools of writing code, which every session
// names, and the roles of the people in one. Folded (store.NormTitle).
var entityStop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Split(`go|golang|python|javascript|typescript|java|kotlin|swift|rust|ruby|php|c|c++|c#|sql|html|css|json|yaml|markdown|bash|zsh|shell|`+
		`react|vue|svelte|angular|next.js|nextjs|vite|tailwind|tailwind css|node|node.js|nodejs|npm|pnpm|yarn|bun|deno|git|github|gitlab|`+
		`sqlite|postgres|postgresql|mysql|redis|docker|kubernetes|linux|macos|windows|ios|android|vs code|vscode|xcode|homebrew|brew|`+
		`claude|claude code|codex|chatgpt|user|the user|owner|the owner|agent|the agent|assistant|me|i|we`, "|") {
		if w = store.NormTitle(w); w != "" {
			m[w] = true
		}
	}
	return m
}()

// entityStopped reports whether a name is on the stop-list.
func entityStopped(name string) bool { return entityStop[store.NormTitle(name)] }

// titleWords is how many of a summary's first words a memory with no title
// is given as one.
const titleWords = 10

// titleFromSummary is the title of a memory claude sent with none: the
// first words of its summary's first sentence, after the privacy filter, so
// that cutting the summary short can never leave half a secret the filter
// would no longer see. "" when the summary says nothing either.
func titleFromSummary(summary string) string {
	s := redact.String(strings.TrimSpace(summary))
	if i := strings.IndexAny(s, "\n"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i]
	}
	words := strings.Fields(strings.TrimLeft(s, "#>-* "))
	cut := len(words) > titleWords
	if cut {
		words = words[:titleWords]
	}
	t := strings.TrimRight(strings.Join(words, " "), ".,;:")
	if cut && t != "" {
		t += "…"
	}
	return store.ClipRunes(t, store.BrainTitleRunes)
}

// A read's phases, in order: claude is asked for the memories, then what it
// returned is stored and linked into the graph. Reading the session's prose
// from the database comes before both and takes milliseconds; it is not a
// phase of its own.
const (
	PhaseExtracting = "extracting"
	PhaseLinking    = "linking"
)

// Reading is the session a read is asking claude about, for the status's
// "reading now" line.
type Reading struct {
	SessionID string `json:"session_id"`
	// Title is the session's own name, else its first prompt, clipped.
	Title   string `json:"title,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Project string `json:"project,omitempty"`
	// LastEventAt is when the session last did something; StartedAt when
	// this read began. Unix ms.
	LastEventAt int64 `json:"last_event_at,omitempty"`
	StartedAt   int64 `json:"started_at"`
	// Phase is PhaseExtracting while claude is asked, PhaseLinking while
	// its memories are stored and linked.
	Phase string `json:"phase"`
	// Passages is how many passages of the session's prose were sent.
	Passages int `json:"passages"`
}

// startReading records the session being read and says so on the bus.
func (e *Engine) startReading(ctx context.Context, c store.BrainCandidate, passages []store.BrainPassage, at int64) {
	r := &Reading{SessionID: c.SessionID, Project: c.Project, LastEventAt: c.LastEventAt, StartedAt: at, Phase: PhaseExtracting, Passages: len(passages)}
	if title, agent, last, err := store.BrainSessionInfo(ctx, e.Store.DB(), c.SessionID); err == nil {
		r.Title, r.Agent = title, agent
		if last > 0 {
			r.LastEventAt = last
		}
	}
	if r.Title == "" {
		for _, p := range passages {
			if p.User {
				r.Title = p.Text
				break
			}
		}
	}
	r.Title = clip(strings.Join(strings.Fields(r.Title), " "), 80)
	e.mu.Lock()
	e.reading = r
	e.mu.Unlock()
	if e.Bus != nil {
		e.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{
			"op": "progress", "phase": "start", "session": r.SessionID, "project": r.Project, "agent": r.Agent,
		}})
	}
}

// setPhase moves the read on to its next phase. No frame: linking takes
// milliseconds, and the read's end follows at once with one.
func (e *Engine) setPhase(p string) {
	e.mu.Lock()
	if e.reading != nil {
		e.reading.Phase = p
	}
	e.mu.Unlock()
}

// stopReading clears the session being read and returns it (nil when none
// was), for the frame that says the read ended.
func (e *Engine) stopReading() *Reading {
	e.mu.Lock()
	r := e.reading
	e.reading = nil
	e.mu.Unlock()
	return r
}

// publishDone says a read ended: a `brain` frame with op "progress", phase
// "done", the read's run (0 when none was recorded), the session, project
// and agent it read, and how many memories it kept, so a screen showing the
// build reads the status again and the sidebar can show one arrival for the
// whole read. Screens showing memories ignore it.
func (e *Engine) publishDone(r *Reading, runID int64, added int) {
	if e.Bus == nil {
		return
	}
	data := map[string]any{"op": "progress", "phase": "done", "added": added}
	if runID > 0 {
		data["run"] = runID
	}
	if r != nil {
		data["session"], data["project"], data["agent"] = r.SessionID, r.Project, r.Agent
	}
	e.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: data})
}

// publish says a memory was kept by a read: its run and the agent of the
// session read ride along, so a screen can tell one read's memories apart.
func (e *Engine) publish(n store.BrainNode, agent string) {
	if e.Bus == nil {
		return
	}
	data := map[string]any{"id": n.ID, "op": "added", "kind": n.Kind, "title": n.Title, "auto": true}
	if n.RunID > 0 {
		data["run"] = n.RunID
	}
	if agent != "" {
		data["agent"] = agent
	}
	n.Source.AddToFrame(data)
	e.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: data})
}

// Status is the extraction's state for GET /v1/brain/status.
type Status struct {
	// Chosen is whether the user has answered the offer to turn it on;
	// Enabled whether it is on (a yes).
	Chosen      bool `json:"chosen"`
	On          bool `json:"on"`
	Enabled     bool `json:"enabled"`
	ClaudeFound bool `json:"claude_found"`
	// Reader is the agent the reads go through (ADR-103), "" when none can;
	// ReaderSetting the user's choice, "auto" or an agent; ReaderFound
	// whether there is one to read with. Readers lists every agent the
	// settings offer. ReaderProblem says in one sentence what reads need
	// while they cannot work — none installed, the chosen one missing, or
	// its last reads all failing — "" otherwise.
	Reader        string         `json:"reader"`
	ReaderSetting string         `json:"reader_setting"`
	ReaderFound   bool           `json:"reader_found"`
	ReaderProblem string         `json:"reader_problem,omitempty"`
	Readers       []ReaderOption `json:"readers"`
	// Model is what the reader is asked for; "" is its CLI's default.
	Model       string `json:"model"`
	DailyTokens int64  `json:"daily_tokens"`
	// DailyReads is the most calls a rolling day whose agent reports no
	// tokens; NoUsageReads those made in the last 24 hours. UsageReported
	// is whether the reader in use reports its tokens.
	DailyReads    int  `json:"daily_reads"`
	NoUsageReads  int  `json:"no_usage_reads"`
	UsageReported bool `json:"usage_reported"`
	// Spent is what the reads used in the last 24 hours; SpentUSD what
	// claude reported they cost (at API list price), summed.
	Spent    int64   `json:"spent"`
	SpentUSD float64 `json:"spent_usd"`
	// Stage is where the build is, one of the Stage* values.
	Stage string `json:"stage"`
	// LastRead is when the newest read that kept something finished, unix ms.
	LastRead int64 `json:"last_read,omitempty"`
	// NewToday is the memories added since local midnight, by hand or read.
	NewToday int `json:"new_today"`
	// Topics and Links are the graph's topics and the links between nodes.
	Topics int `json:"topics"`
	Links  int `json:"links"`
	// Handoff is how the memories reach agents: a new session in a
	// repository is handed up to five of its memories with the handoff.
	Handoff Handoff `json:"handoff"`
	Running bool    `json:"running"`
	// Pending is how many sessions wait to be read (counted up to 200):
	// those that ended in the recent window, or all in reach with ReadOlder.
	Pending int `json:"pending"`
	// WindowDays is the recent window in days (RecentWindow).
	WindowDays int `json:"window_days"`
	// ReadOlder is whether the older sessions are read too (Settings →
	// Second Brain, or Read them too on its screen); off by default.
	ReadOlder bool `json:"read_older"`
	// Older is the unread sessions in reach that ended before the recent
	// window (counted up to 10,000, OlderTruncated past that): not read
	// unless ReadOlder, and never a backlog — with ReadOlder they are also
	// among Pending.
	Older          int  `json:"older"`
	OlderTruncated bool `json:"older_truncated,omitempty"`
	// Reading is the session being read right now, while a read runs.
	Reading *Reading `json:"reading,omitempty"`
	// Build is the progress through the sessions the reads go through —
	// those since `since` or `backfill_since` that ended in the recent
	// window, or all of them with ReadOlder — while it is on.
	Build *Build `json:"build,omitempty"`
	// CatchUp is a catch-up's progress while one has reads left — the
	// skipped text (kind `skipped`) first, else the backfill (`backfill`) —
	// while it is on; null otherwise. Generic, so each kind reports the
	// same way.
	CatchUp *CatchUp `json:"catch_up"`
	// Retag is the re-tag's progress while memories without keywords wait
	// for it and it is on.
	Retag *Retag `json:"retag,omitempty"`
	// Names is the names backfill's progress while memories wait for it and
	// the extraction is on (names.go); NamesOn its own switch.
	Names   *Names `json:"names,omitempty"`
	NamesOn bool   `json:"names_on"`
	// Use is the last week's use of what 2nd Brain brought sessions (use.go).
	Use Use `json:"use"`
	// Exclude is the folders whose sessions are never read (Settings →
	// Second Brain), in the store's path form; [] when none.
	Exclude []string `json:"exclude"`
	// Automation24h is how many sessions started with `automation: true` in
	// the last 24 hours, which the extraction skipped unread.
	Automation24h int   `json:"automation_24h"`
	Since         int64 `json:"since,omitempty"`
	BackfillSince int64 `json:"backfill_since,omitempty"`
	LastWake      int64 `json:"last_wake,omitempty"`
	// NextWake is when the next wake is due, unix ms; absent while it is off.
	// At or before now when one was just asked for or is running.
	NextWake  int64  `json:"next_wake,omitempty"`
	LastError string `json:"last_error,omitempty"`
	// Recent is the newest reads that did something.
	Recent []store.BrainRun `json:"recent"`
	// Agents24h is the agents whose sessions a read went through in the
	// last 24 hours, most sessions first: the faces on the sidebar's card.
	Agents24h []store.BrainAgentRead `json:"agents_24h"`
}

// The build's stages, as Status.Stage names them.
const (
	StageOff        = "off"        // not turned on, or paused
	StageNoReader   = "no_reader"  // on, but no agent to read with (none installed, or the chosen one missing)
	StageFailing    = "failing"    // on, but the reader's last calls all failed
	StageLimit      = "limit"      // sessions wait, today's tokens are used
	StageExtracting = "extracting" // claude is reading a session
	StageLinking    = "linking"    // a read's memories are being stored
	StageWaiting    = "waiting"    // sessions wait; the next read is due
	StageUpToDate   = "up_to_date" // nothing waits
)

// Handoff is how often memories reached agents: sessions started that were
// handed some, and how many memories in all, in the last 24 hours and since
// it was first counted (migration 0058).
type Handoff struct {
	// On is whether new sessions are handed anything at all.
	On          bool `json:"on"`
	Sessions24h int  `json:"sessions_24h"`
	Memories24h int  `json:"memories_24h"`
	Sessions    int  `json:"sessions"`
	Memories    int  `json:"memories"`
	// RecallOn is whether a prompt naming something 2nd Brain knows brings
	// the memories it names (ADR-111); Prompts24h and PromptMemories24h,
	// Prompts and PromptMemories how many prompts did, and how many
	// memories they brought, in the last 24 hours and in all
	// (brain_injections, migration 0098).
	RecallOn          bool `json:"recall_on"`
	Prompts24h        int  `json:"prompts_24h"`
	PromptMemories24h int  `json:"prompt_memories_24h"`
	Prompts           int  `json:"prompts"`
	PromptMemories    int  `json:"prompt_memories"`
}

// The kinds of catch-up, as CatchUp.Kind names them.
const (
	// CatchUpBackfill is the backfill: sessions from before the extraction
	// was turned on, read because a backfill reached back to them.
	CatchUpBackfill = "backfill"
	// CatchUpSkipped is the text reads before 2026-10-22 skipped
	// (catchup.go).
	CatchUpSkipped = "skipped"
)

// CatchUp is the progress of reading something the extraction has not
// reached on its own: how many reads are done of how many, and about how
// many days are left at the daily limit. A screen shows a line while one is
// present and hides it otherwise.
type CatchUp struct {
	// Kind is what is being caught up on, one of the CatchUp* values.
	Kind string `json:"kind"`
	Done int    `json:"done"`
	// Total is Done plus the reads left; Truncated when those were counted
	// only to 200.
	Total     int  `json:"total"`
	Truncated bool `json:"truncated,omitempty"`
	// DaysLeft is an estimate: the reads left, times the mean tokens of the
	// reads in the last 14 days, over the daily limit, rounded up. 0 (and
	// absent) before any read has been measured.
	DaysLeft int `json:"days_left,omitempty"`
}

// Build is how far the extraction has got through the sessions in reach.
type Build struct {
	// From is the start of what the reads go through, unix ms: the earlier
	// of `since` and `backfill_since`, or the recent window's start when
	// that is later and ReadOlder is off.
	From int64 `json:"from"`
	// Sessions is Read plus Pending: the sessions in reach that are read, or
	// quiet and waiting to be. A live session joins once it goes quiet.
	Sessions int `json:"sessions"`
	Read     int `json:"read"`
	// Memories is what the reads of those sessions kept.
	Memories int `json:"memories"`
	// Truncated is set when the waiting sessions were counted only to 200.
	Truncated bool `json:"truncated,omitempty"`
	// Sources is the same per project, most sessions first, at most 12.
	Sources []BuildSource `json:"sources"`
}

// BuildSource is one project's share of a build.
type BuildSource struct {
	Project  string `json:"project"`
	Read     int    `json:"read"`
	Pending  int    `json:"pending"`
	Memories int    `json:"memories"`
}

// statusPending is how far the status counts the waiting sessions.
const statusPending = 200

// olderCountMax is how far the status counts the older unread sessions.
const olderCountMax = 10_000

// olderCount is how many unread sessions in reach ended before the recent
// window, and whether the count stopped at olderCountMax. A session at a
// filesystem root or in the home directory is left out, as it is never
// read; one waiting out a failure is counted, as it will be read.
func (e *Engine) olderCount(ctx context.Context) (int, bool) {
	from, before := e.readFrom(), e.windowStart()
	if from >= before {
		return 0, false
	}
	got, err := store.BrainCandidatesBefore(ctx, e.Store.DB(), from, before, e.now().Add(-IdleAfter).UnixMilli(), olderCountMax)
	if err != nil {
		return 0, false
	}
	n := 0
	for _, c := range got {
		if !store.RootOrHome(c.Cwd) {
			n++
		}
	}
	return n, len(got) >= olderCountMax
}

// build counts the progress through what is in reach; cands are the
// sessions waiting (from candidates). A session read before and waiting
// again counts once, as waiting, with the memories it already gave.
func (e *Engine) build(from int64, cands []store.BrainCandidate, read []store.BrainReadSession) *Build {
	b := &Build{From: from, Truncated: len(cands) >= statusPending, Sources: []BuildSource{}}
	by := map[string]*BuildSource{}
	src := func(p string) *BuildSource {
		if s := by[p]; s != nil {
			return s
		}
		s := &BuildSource{Project: p}
		by[p] = s
		return s
	}
	waiting := make(map[string]bool, len(cands))
	for _, c := range cands {
		waiting[c.SessionID] = true
		src(c.Project).Pending++
	}
	for _, r := range read {
		s := src(r.Project)
		s.Memories += r.Memories
		b.Memories += r.Memories
		if !waiting[r.SessionID] {
			s.Read++
			b.Read++
		}
	}
	b.Sessions = b.Read + len(cands)
	for _, s := range by {
		b.Sources = append(b.Sources, *s)
	}
	sort.Slice(b.Sources, func(i, j int) bool {
		x, y := b.Sources[i], b.Sources[j]
		if x.Read+x.Pending != y.Read+y.Pending {
			return x.Read+x.Pending > y.Read+y.Pending
		}
		return x.Project < y.Project
	})
	if len(b.Sources) > 12 {
		b.Sources = b.Sources[:12]
	}
	return b
}

// catchUpWindow is how far back the reads a catch-up's days left are
// counted from reach.
const catchUpWindow = 14 * 24 * time.Hour

// catchUpBackfill is the backfill's progress while it has reads left: the sessions
// in reach that went quiet before the extraction was turned on (`since`),
// which only the backfill brought into reach. Nil when there is no backfill
// before `since`, or nothing of it waits. cands and read are the status's.
func (e *Engine) catchUpBackfill(ctx context.Context, cands []store.BrainCandidate, read []store.BrainReadSession) *CatchUp {
	c := e.Config()
	if c.BackfillSince <= 0 || c.Since <= 0 || c.BackfillSince >= c.Since {
		return nil
	}
	cu := &CatchUp{Kind: CatchUpBackfill, Truncated: len(cands) >= statusPending}
	left := 0
	waiting := make(map[string]bool, len(cands))
	for _, s := range cands {
		waiting[s.SessionID] = true
		if s.LastEventAt < c.Since {
			left++
		}
	}
	if left == 0 {
		return nil
	}
	for _, r := range read {
		if r.LastEventAt < c.Since && !waiting[r.SessionID] {
			cu.Done++
		}
	}
	cu.Total = cu.Done + left
	if per, _, err := store.BrainTokensPerRead(ctx, e.Store.DB(), e.now().Add(-catchUpWindow).UnixMilli()); err == nil && per > 0 {
		capTokens := e.dailyCap()
		cu.DaysLeft = int((int64(left)*per + capTokens - 1) / capTokens)
	}
	return cu
}

// DailyTokens is the daily limit the reads keep to.
func (e *Engine) DailyTokens() int64 { return e.dailyCap() }

// Status reports the extraction's state.
func (e *Engine) Status(ctx context.Context) Status {
	c := e.Config()
	st := Status{
		Chosen: c.Auto != nil, On: c.Auto != nil && *c.Auto, Enabled: e.Enabled(),
		DailyTokens: e.dailyCap(), DailyReads: e.dailyReads(),
		Since: c.Since, BackfillSince: c.BackfillSince, Exclude: []string{},
	}
	if len(c.Exclude) > 0 {
		st.Exclude = append(st.Exclude, c.Exclude...)
	}
	st.ClaudeFound = e.installed(ReaderClaude)
	p := e.pick(ctx)
	st.Reader, st.ReaderSetting, st.ReaderFound, st.ReaderProblem, st.Readers = p.Reader, p.Setting, p.Runner != nil, p.Problem, p.Options
	st.Model = e.modelFor(p.Reader)
	st.UsageReported = p.Reader != "" && ReportsTokens(p.Reader)
	readerFailing := p.Failing
	e.mu.Lock()
	st.Running, st.LastError = e.running, e.lastError
	if e.reading != nil {
		r := *e.reading
		st.Reading = &r
	}
	if !e.lastWake.IsZero() {
		st.LastWake = e.lastWake.UnixMilli()
	}
	if st.Enabled && !e.nextWake.IsZero() {
		st.NextWake = e.nextWake.UnixMilli()
	}
	e.mu.Unlock()
	st.WindowDays, st.ReadOlder = int(RecentWindow/(24*time.Hour)), c.ReadOlderOn()
	e.counted(ctx, c, st.On).into(&st)
	st.NamesOn = c.NamesOn()
	if e.HandoffOn != nil {
		st.Handoff.On = e.HandoffOn()
	}
	if e.RecallOn != nil {
		st.Handoff.RecallOn = e.RecallOn()
	}
	st.Stage = stage(st, e.Config().Auto != nil && *e.Config().Auto, readerFailing)
	return st
}

// statusCountsMaxAge is how long the status's counted figures are kept
// while 2nd Brain's own tables stand still (counted).
const statusCountsMaxAge = 30 * time.Second

// statusCounts is the part of Status counted from the database, kept by
// the key it was counted at (counted).
type statusCounts struct {
	key statusCountsKey
	at  time.Time
	st  Status
}

// statusCountsKey is what the counted figures depend on beyond the events:
// 2nd Brain's tables, the settings and the local day.
type statusCountsKey struct {
	ver store.BrainVersion
	cfg string
	on  bool
	day string
}

// counted is the status's figures counted from the database: spend, what
// waits and what was read, the re-tag and names progress, the week's use,
// the newest reads and the graph's size.
//
// They are kept, and counted again only when 2nd Brain's own tables moved
// (store.BrainVersion: a read or mark recorded, a memory or link changed, a
// prompt brought memories, a session started), the settings or the day
// changed, or statusCountsMaxAge passed. Counting walks every session in
// reach and seeks the newest event of each (store.BrainCandidatesBefore),
// and the sidebar, the 2nd Brain screen and Settings each ask every few
// seconds while a build is going and again on every brain frame: on the
// owner's machine the count was most of the daemon's disk reads with the
// window open (2026-12-12). New events alone do not count again before the
// age: a session waits IdleAfter before it is read, so a waiting count half a
// minute late is one nobody can tell from a fresh one. One count runs at a
// time; callers that arrive meanwhile take its answer.
func (e *Engine) counted(ctx context.Context, c config.BrainConfig, on bool) Status {
	e.countMu.Lock()
	defer e.countMu.Unlock()
	now := e.now()
	key := statusCountsKey{on: on, day: now.Format(time.DateOnly)}
	if b, err := json.Marshal(c); err == nil {
		key.cfg = string(b)
	}
	ver, err := store.ReadBrainVersion(ctx, e.Store.DB())
	if err == nil {
		key.ver = ver
		if k := e.counts; k != nil && k.key == key && !now.Before(k.at) && now.Sub(k.at) < statusCountsMaxAge {
			return k.st
		}
	}
	st := e.count(ctx, on)
	// A count cut short (the asker went away) holds zeros where its reads
	// failed: it is handed back, never kept.
	if err == nil && ctx.Err() == nil {
		e.counts = &statusCounts{key: key, at: now, st: st}
	}
	return st
}

// count counts the status's figures (counted).
func (e *Engine) count(ctx context.Context, on bool) Status {
	st := Status{Spent: e.spent(ctx), NoUsageReads: e.noUsageReads(ctx), Recent: []store.BrainRun{}}
	if on {
		st.Older, st.OlderTruncated = e.olderCount(ctx)
		if cands, err := e.candidates(ctx, statusPending); err == nil {
			st.Pending = len(cands)
			if from := e.queueFrom(); from > 0 {
				if read, err := store.BrainReadSessions(ctx, e.Store.DB(), from); err == nil {
					st.Build = e.build(from, cands, read)
					st.CatchUp = e.catchUpBackfill(ctx, cands, read)
				}
			}
		}
		if cu := e.catchUpSkipped(ctx); cu != nil {
			st.CatchUp = cu
		}
		st.Retag = e.retagStatus(ctx)
		st.Names = e.namesStatus(ctx)
	}
	st.Use = e.useStatus(ctx)
	if runs, err := store.LastBrainRuns(ctx, e.Store.DB(), 5); err == nil {
		st.Recent = runs
	}
	e.measure(ctx, &st)
	return st
}

// into copies the counted figures into st.
func (n Status) into(st *Status) {
	st.Spent, st.NoUsageReads = n.Spent, n.NoUsageReads
	st.Older, st.OlderTruncated, st.Pending = n.Older, n.OlderTruncated, n.Pending
	st.Build, st.CatchUp, st.Retag, st.Names = n.Build, n.CatchUp, n.Retag, n.Names
	st.Use, st.Recent = n.Use, n.Recent
	st.SpentUSD, st.LastRead, st.NewToday, st.Topics, st.Links = n.SpentUSD, n.LastRead, n.NewToday, n.Topics, n.Links
	st.Handoff, st.Automation24h, st.Agents24h = n.Handoff, n.Automation24h, n.Agents24h
}

// measure fills in the counted figures: cost, the last read, today's new
// memories, the graph's size and the handoff's reach. A failed count stays 0.
func (e *Engine) measure(ctx context.Context, st *Status) {
	db := e.Store.DB()
	now := e.now()
	day := now.Add(-24 * time.Hour).UnixMilli()
	st.SpentUSD, _ = store.BrainCostSince(ctx, db, day)
	st.LastRead, _ = store.BrainLastRead(ctx, db)
	y, m, d := now.Date()
	st.NewToday, _ = store.CountBrainMemoriesSince(ctx, db, time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli())
	st.Topics, st.Links, _ = store.BrainGraphCounts(ctx, db)
	st.Handoff.Sessions24h, st.Handoff.Memories24h, _ = store.BrainHandedSince(ctx, db, day)
	st.Handoff.Sessions, st.Handoff.Memories, _ = store.BrainHandedSince(ctx, db, 0)
	st.Handoff.Prompts24h, st.Handoff.PromptMemories24h, _ = store.BrainRecalledSince(ctx, db, day)
	st.Handoff.Prompts, st.Handoff.PromptMemories, _ = store.BrainRecalledSince(ctx, db, 0)
	st.Automation24h, _ = store.BrainAutomationSince(ctx, db, day)
	st.Agents24h = []store.BrainAgentRead{}
	if a, err := store.BrainAgentsSince(ctx, db, day); err == nil {
		st.Agents24h = a
	}
}

// stage names where the build is, from the status it is part of.
func stage(st Status, on, failing bool) string {
	switch {
	case !on:
		return StageOff
	case st.Reading != nil && st.Reading.Phase == PhaseLinking:
		return StageLinking
	case st.Reading != nil:
		return StageExtracting
	case !st.ReaderFound:
		return StageNoReader
	case failing:
		return StageFailing
	case st.Pending > 0 && (st.Spent >= st.DailyTokens || st.NoUsageReads >= st.DailyReads):
		return StageLimit
	case st.Pending > 0:
		return StageWaiting
	}
	return StageUpToDate
}

// Estimate is what reading back to a moment would take: sessions with
// enough prose to be read, and the tokens that is likely to cost — an
// estimate from the transcript's length (about four characters a token) and
// the measured overhead of one read, not a measurement.
type Estimate struct {
	Sessions  int   `json:"sessions"`
	Tokens    int64 `json:"tokens_estimate"`
	Days      int   `json:"days_estimate"`
	DailyCap  int64 `json:"daily_tokens"`
	Truncated bool  `json:"truncated,omitempty"`
}

// EstimateFrom counts what a backfill to `since` would read.
func (e *Engine) EstimateFrom(ctx context.Context, since int64) (Estimate, error) {
	const most = 2000
	cands, err := store.BrainCandidates(ctx, e.Store.DB(), since, e.now().Add(-IdleAfter).UnixMilli(), most)
	if err != nil {
		return Estimate{}, err
	}
	est := Estimate{DailyCap: e.dailyCap(), Truncated: len(cands) == most}
	exclude := e.Config().Exclude
	for _, c := range cands {
		if _, ok := ExcludedFolder(exclude, c.Cwd, c.RepoRoot); ok || store.RootOrHome(c.Cwd) {
			continue
		}
		// Every chunk a long session takes, as the reads will send them.
		counted := false
		for {
			in, through, err := chunk(ctx, e.Store.DB(), c, nil, Known{})
			if err != nil {
				return Estimate{}, err
			}
			if in.WorthReading() {
				if !counted {
					est.Sessions++
					counted = true
				}
				est.Tokens += int64(len(in.Prompt)/4) + OverheadTokens + 400
			}
			if through <= c.Cursor || through >= c.MaxEventID {
				break
			}
			c.Cursor = through
		}
	}
	if est.Tokens > 0 {
		est.Days = int((est.Tokens + est.DailyCap - 1) / est.DailyCap)
	}
	return est, nil
}
