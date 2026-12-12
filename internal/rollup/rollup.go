// Package rollup is the single write path for events: it stores the event,
// upserts the session, prices assistant turns, and maintains session_stats /
// daily_stats / session_files in one transaction, then publishes live frames.
// Every producer (hookd, ingest, harness) goes through Recorder.Record.
package rollup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/modelclass"
	"github.com/dspv/caprock/internal/store"
)

// SessionInfo is what a producer knows about the session an event belongs to.
// Empty fields are "unknown", never overwrite.
type SessionInfo struct {
	Cwd, TranscriptPath, GitBranch, Version, Model string
	// PID is the process the session belongs to, when it is known: the shim
	// reports its parent, which is Claude Code. Zero means unknown, and an
	// unknown pid is why the staleness sweep still exists.
	PID int
	// Agent names the coding agent this session belongs to. Empty means Claude
	// Code, which is what every session was before OpenCode support, and what
	// the column defaults to.
	Agent string
	// ReplacesPID is set when this event starts a session that takes over a
	// process already running one — a `SessionStart` whose source is `clear`.
	// The sibling it replaces cannot be found by the staleness sweep, because
	// they share the live process the sweep uses to judge liveness.
	ReplacesPID bool
	// Title is the agent's own name for the session, when its source carries
	// one (OpenCode). Empty leaves a stored title alone.
	Title string
	// Subscription is the sign-in the session runs on, when the source knows
	// it (a Codex profile's importer); empty asks Recorder.SubscriptionOf.
	Subscription string
	// Effort is the reasoning effort a main-thread hook named, a known level
	// only (hookd.EffortLevel); empty leaves the stored one alone.
	Effort string
}

// Result reports what Record did, for callers that need to fan out further.
type Result struct {
	Stored   bool // false when the event was a duplicate
	Event    event.Event
	Session  store.Session
	Stats    store.Stats
	Priced   bool // cost computed for this event
	NewFiles int  // files touched for the first time by this event
	// Replaced is the session a /clear in the same process replaced, when
	// this event is the SessionStart that did it; "" otherwise.
	Replaced string
}

// Recorder wires store + pricing + bus.
type Recorder struct {
	Store *store.Store
	Table *cost.Table
	Bus   *bus.Bus
	Log   *slog.Logger
	// Now is overridable in tests.
	Now func() time.Time
	// Location decides which calendar day a turn belongs to (daily_stats).
	Location *time.Location
	// OnPriced is called after a turn has been priced and stored, with the
	// daily spend cap as its only caller today.
	//
	// A hook rather than a direct dependency: the recorder is the write path
	// for every event on the machine, and it must not grow a reason to know
	// what a spend cap is. It is also called *after* the transaction commits —
	// a cap that paused sessions from inside the write path would hold the
	// database open while signalling processes.
	OnPriced func(ctx context.Context)
	// SubscriptionOf names the subscription a transcript path belongs to
	// (ADR-048): Claude Code writes a session's transcript under the
	// configuration directory it runs with, so a hook or a transcript line
	// from under <data dir>/profiles/<id>/ is that subscription's. Nil, or
	// "", leaves the session on the Default sign-in.
	SubscriptionOf func(transcriptPath string) string
	// OnWrite is called as Record begins, before it waits for the database.
	// The daemon's idle-time VACUUM holds the write lock for its whole run
	// and stands down the moment something is to be recorded, and its
	// background steps yield the same way (daemon/compact.go,
	// daemon/maintain.go). Set once, before the first Record; must not block.
	OnWrite func()
	// OnClear is told, after the commit, that session next took over the
	// process session prev ran in (a /clear): the terminal Caprock holds
	// for prev now serves next (agents.Manager.Follow). Must not block.
	OnClear func(next, prev string)

	// unpricedWarned holds the models already reported as missing from the
	// pricing table.
	unpricedWarned sync.Map

	// writeMu serializes the recorder's own writers in the process, so a
	// hook waiting behind a Batch is handed the lock when the batch commits
	// rather than racing it in SQLite's busy handler. waiting counts the
	// writers blocked on it.
	writeMu sync.Mutex
	waiting atomic.Int32
	// batchFreeAt is when the next Batch may take the lock (Batch.begin).
	batchFreeAt atomic.Int64
	// windowEnd is when the lock was last free for a WriterWindow, and
	// lastRelease when a batch last let it go; both guarded by writeMu.
	// windows counts the WriterWindows batches have left (tests read it).
	windowEnd   time.Time
	lastRelease time.Time
	windows     atomic.Int64
}

// New builds a Recorder with sane defaults.
func New(st *store.Store, tb *cost.Table, b *bus.Bus, log *slog.Logger) *Recorder {
	if log == nil {
		log = slog.Default()
	}
	return &Recorder{Store: st, Table: tb, Bus: b, Log: log, Now: time.Now, Location: time.Local}
}

// Record stores one event and updates every rollup. It is safe to call from
// multiple goroutines; the recorder serializes its writers.
//
// The transaction runs on a context that cannot be cancelled, once ctx has been
// checked (F15 in docs/resource-usage-audit-2026-10-18.md). The SQLite driver
// starts a goroutine for every statement whose context can be cancelled, so
// that cancelling can interrupt it; for a write of a few milliseconds that cost
// more CPU than the statement, and an interrupted write was only ever a lost
// one. The wait for the lock is still bounded by busy_timeout.
func (r *Recorder) Record(ctx context.Context, ev *event.Event, info SessionInfo) (Result, error) {
	if r.OnWrite != nil {
		r.OnWrite()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	ctx = context.WithoutCancel(ctx)
	var res Result
	internalModel, priced := r.prepare(ev, info)
	res.Priced = priced

	r.lockWrite()
	err := r.writeTx(ctx, func(q store.Querier) error {
		return r.apply(ctx, q, ev, info, internalModel, &res)
	})
	if errors.Is(err, store.ErrDuplicate) {
		res.Stored = false
		upd, dErr := afterDuplicate(ctx, r.Store.DB(), ev)
		r.writeMu.Unlock()
		r.publishUpdate(upd, internalModel)
		return res, dErr
	}
	r.writeMu.Unlock()
	if errors.Is(err, store.ErrRemovedSession) {
		return Result{}, nil
	}
	if err != nil {
		return res, err
	}
	res.Event = *ev
	if !internalModel {
		r.publish(res)
	}
	// Only when this turn actually cost something: an unpriced event cannot
	// have moved the day's total, and checking on every hook event would ask
	// the database for a sum thousands of times an hour to learn nothing.
	if res.Priced && r.OnPriced != nil {
		r.OnPriced(ctx)
	}
	if res.Replaced != "" && r.OnClear != nil {
		r.OnClear(ev.SessionID, res.Replaced)
	}
	return res, nil
}

// writeTx runs fn in one write transaction on a connection of its own, spelled
// out as BEGIN IMMEDIATE / COMMIT rather than taken from BeginTx: a *sql.Tx
// carries a context database/sql can cancel, and it starts a goroutine to
// watch that context for every query run inside the transaction (F15). ctx
// must not be cancellable either, or the driver starts one per statement.
func (r *Recorder) writeTx(ctx context.Context, fn func(q store.Querier) error) error {
	conn, err := r.Store.DB().Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	if err := fn(conn); err != nil {
		_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		return err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		return err
	}
	return nil
}

// lockWrite takes the recorder's write lock, counted as waiting meanwhile so
// an open Batch knows to commit and step aside (Batch.Due).
func (r *Recorder) lockWrite() {
	r.waiting.Add(1)
	r.writeMu.Lock()
	r.waiting.Add(-1)
}

// Exclusive holds every write the recorder makes until release is called:
// the user-started pack of the database (daemon/pack.go) takes it for its
// VACUUM. It waits for the write in flight, and an open Batch commits at its
// next unit because a writer is waiting. Meanwhile each Record and Batch
// waits here, in memory and on a context nothing cancels, so an event that
// arrives during the pack is written when it ends rather than failing in
// SQLite's busy handler after busy_timeout. release must be called once.
func (r *Recorder) Exclusive() (release func()) {
	r.lockWrite()
	return r.writeMu.Unlock
}

// publish sends the live frames for one committed event.
func (r *Recorder) publish(res Result) {
	if r.Bus == nil {
		return
	}
	r.Bus.Publish(busEvent(res.Event))
	r.Bus.Publish(busSession(res))
}

func busEvent(ev event.Event) bus.Frame { return bus.Frame{Type: bus.FrameEvent, Data: ev} }

func busSession(res Result) bus.Frame {
	return bus.Frame{Type: bus.FrameSession, Data: SessionFrame{Session: res.Session, Stats: res.Stats}}
}

// prepare fills what an event takes from its session and prices it, before
// any transaction, so a pricing failure never rolls back an event.
func (r *Recorder) prepare(ev *event.Event, info SessionInfo) (internalModel, priced bool) {
	if ev.Ts.IsZero() {
		ev.Ts = r.Now()
	}
	if ev.Model == "" && info.Model != "" {
		ev.Model = info.Model
	}
	internalModel = modelclass.IsInternal(ev.Model)
	// OpenCode prices its own turns, so the table is never applied to them.
	// A turn it has not priced stays unpriced rather than acquiring a figure
	// from different arithmetic: one column holding two costing methods would
	// make a session's total depend on which rows happened to be priced by
	// whom, and nothing on screen would say so.
	// Hermes Agent is the same (ADR-069): its figure, or none. So is Cursor
	// (ADR-095): the cost it recorded per chat, or none.
	ourCosting := ev.Source != event.SourceOpenCode && ev.Source != event.SourceHermes && ev.Source != event.SourceCursor
	if ourCosting && !internalModel && ev.Kind == event.KindTurnAssistant && ev.Tokens != nil && ev.CostUSD == nil && r.Table != nil && ev.Model != "" {
		// Priced at the turn's own timestamp, not at today's rates: an
		// introductory price that has since expired was the real price for the
		// turns that ran under it, and repricing them on the morning it lapsed
		// would restate a month of history nobody was charged (rule 6).
		if usd, ok := r.Table.PriceAt(ev.Model, *ev.Tokens, ev.Ts); ok {
			ev.CostUSD = &usd
			priced = true
		} else if _, seen := r.unpricedWarned.LoadOrStore(ev.Model, true); !seen {
			// Once per model per process. Logged per event, and before the
			// duplicate check, it repeated for every re-read of every stored
			// turn: 1.1M identical lines, 4.6GB of caprock.log on the owner's
			// machine. The dashboard already counts unpriced turns; the log
			// only needs to say which model to add.
			r.Log.Warn("model not in pricing table; cost left unknown", "component", "rollup", "model", ev.Model, "session_id", ev.SessionID)
		}
	}

	return internalModel, priced
}

// afterDuplicate is what an event already stored still contributes. It
// returns the stored turn when this line changed its prose, for an
// "event_update" frame once the write commits.
func afterDuplicate(ctx context.Context, q store.Querier, ev *event.Event) (*event.Event, error) {
	var updated *event.Event
	// A later line of a response already stored: its prose belongs to that
	// turn, though its usage does not (store.MergeAssistantText).
	//
	// Not a Codex turn: it carries its whole prose in one record, which the
	// importer sets on the row (codex syncText). Folding a grown text onto
	// the old one doubled it whenever a pass failed between the two.
	if ev.Kind == event.KindTurnAssistant && ev.Key != "" && ev.Source != event.SourceCodex {
		changed, err := store.MergeAssistantText(ctx, q, ev.SessionID, ev.Key, ev.Payload)
		if err != nil {
			return nil, err
		}
		// The reply's words usually come here, not with the stored first
		// line: with thinking on, that line has none. Without the frame a
		// chat showed the turn's cost and never its answer until it was
		// opened again (a user's report, 2026-10-19).
		if changed {
			if upd, err := store.EventByKey(ctx, q, ev.SessionID, ev.Key, event.KindTurnAssistant); err == nil {
				updated = &upd
			}
		}
	}
	// A tool call the hook stored first, now offered again with the message
	// id that ties it to its turn (store.LinkToolCall).
	if ev.Kind == event.KindToolPre && ev.MsgID != "" {
		if _, err := store.LinkToolCall(ctx, q, ev.SessionID, ev.Key, ev.MsgID); err != nil {
			return nil, err
		}
	}
	return updated, nil
}

// publishUpdate sends a stored event rewritten in place.
func (r *Recorder) publishUpdate(upd *event.Event, internalModel bool) {
	if upd != nil && r.Bus != nil && !internalModel {
		r.Bus.Publish(bus.Frame{Type: bus.FrameEventUpdate, Data: *upd})
	}
}

// apply is the body of one event's write: the event, its session, its
// statistics. It returns store.ErrDuplicate or store.ErrRemovedSession having
// written nothing.
func (r *Recorder) apply(ctx context.Context, q store.Querier, ev *event.Event, info SessionInfo, internalModel bool, res *Result) error {
	// The owner removed this session (ADR-037). Its transcript is still on
	// disk, and every re-read of it would record it again.
	if removed, err := store.IsRemoved(ctx, q, ev.SessionID); err != nil || removed {
		if err == nil {
			err = store.ErrRemovedSession
		}
		return err
	}
	if ev.Kind == event.KindTurnAssistant && ev.MsgID != "" && ev.Tokens != nil {
		// A fork's transcript repeats its parent's turns under its own
		// session id. The row stays — it is the fork's history, prose and
		// all — but the response was billed once, to the session that
		// already holds it, so the copy carries no usage and no cost.
		paid, err := store.TurnPaidElsewhere(ctx, q, ev.MsgID, ev.SessionID)
		if err != nil {
			return err
		}
		if paid {
			zero := 0.0
			ev.Tokens = &event.TokenDelta{}
			ev.CostUSD = &zero
		}
	}
	if _, err := store.InsertEvent(ctx, q, ev); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return err
		}
		return err
	}
	res.Stored = true

	// A `gh pr` command this session ran, as Claude Code recorded it: the
	// session page and the Projects row link to it (migration 0035).
	if ev.Kind == event.KindToolPost && ev.Tool == "Bash" {
		if pr, ok := gitremote.FromToolPost(ev.Payload); ok {
			if err := store.RecordPR(ctx, q, store.PRAction{SessionID: ev.SessionID, URL: pr.URL, Number: pr.Number,
				Title: pr.Title, Action: pr.Action, Ts: ev.Ts.UnixMilli()}); err != nil {
				return err
			}
		}
		// A branch it pushed: the deck finds a pull request a script opened
		// by its head branch (migration 0084).
		if branch, ok := gitremote.PushFromToolPost(ev.Payload); ok {
			if err := store.RecordPush(ctx, q, ev.SessionID, branch, ev.Ts.UnixMilli()); err != nil {
				return err
			}
		}
	}

	// The daily "sessions" count used to be driven from here, by asking
	// whether this session had any turn before. It is answered by
	// MarkDailySession below instead — per day rather than per lifetime —
	// which also spares this query on every stored event.
	// Project is derived inside UpsertSession from Cwd, so the repository
	// grouping is resolved in exactly one place.
	patch := store.SessionPatch{
		Cwd:            info.Cwd,
		TranscriptPath: info.TranscriptPath,
		GitBranch:      info.GitBranch,
		Version:        info.Version,
		StartedAt:      ev.Ts.UnixMilli(),
		LastEventAt:    ev.Ts.UnixMilli(),
		FromHook:       ev.Source == event.SourceHook,
		FromTranscript: ev.Source == event.SourceTranscript,

		Agent: info.Agent,
		PID:   info.PID,
		Title: info.Title,

		Subscription: info.Subscription,
		Effort:       info.Effort,
	}
	if patch.Subscription == "" && r.SubscriptionOf != nil && info.TranscriptPath != "" {
		patch.Subscription = r.SubscriptionOf(info.TranscriptPath)
	}
	switch ev.Kind {
	case event.KindTurnUser, event.KindTurnAssistant, event.KindToolPre, event.KindToolPost:
		// Only work dates the session on its card. An end, a /clear or a
		// shutdown moves last_event_at but is not work (FB-037).
		patch.WorkedAt = ev.Ts.UnixMilli()
	}
	// A review turn must not overwrite the model a session's real work named:
	// Codex reuses the reviewed session's id, so its review turns arrive
	// inside a session that is otherwise gpt-5.6-sol. The session's model is
	// what the card shows and what context pricing looks up; the review model
	// is not it. An empty Model is a no-op in UpsertSession.
	//
	// A subagent's turn must not overwrite it either. Its model is its own —
	// an Opus session's Explore subagent runs on Haiku — and the turn is
	// still priced and counted by it below; it only names the session when
	// nothing from the main thread has. Without this an Opus session read as
	// Haiku on its card, and its context fill was measured against the
	// wrong window.
	// A subagent's cwd and branch are its own — a background agent often
	// runs in a git worktree on another branch — and must not move the
	// session it belongs to (store.SessionPatch.FromSubagent).
	patch.FromSubagent = ev.Subagent()
	if !internalModel {
		if ev.Subagent() {
			patch.SubagentModel = ev.Model
		} else {
			patch.Model = ev.Model
		}
	}
	if ev.Kind == event.KindAgentStop && ev.AgentID == "" {
		// A top-level Stop means the turn ended, not the session; the session
		// goes idle via the idle sweeper, and 'ended' only on SessionEnd/kill.
		patch.Status = ""
	}
	if ev.Kind == event.KindSessionEnd {
		// The user left the session, so it is over now rather than whenever
		// the staleness sweep next runs. An explicit status wins in the
		// upsert, and a later event on the same id revives it — which is
		// what should happen if Claude Code reuses the session after all.
		patch.Status = store.StatusEnded
	}
	if info.ReplacesPID && info.PID > 0 {
		// /clear does not end a session — it replaces it. Claude Code keeps
		// the process and starts a fresh session id, so the old row is left
		// active with a live pid, which is precisely what the sweep uses to
		// decide a session is still running. Nothing would ever close it,
		// and the dashboard showed one editor as two working sessions.
		//
		// The trigger is the new session's `SessionStart`, not the old
		// one's `SessionEnd`: only the start names the session that must
		// survive. Keyed off the end event, this retired the wrong one.
		//
		// This runs before the upsert so the new session's own row, written
		// below, cannot be caught by it.
		// The session being replaced is the one this continues; recorded
		// so the two cards read as one conversation (FB-039).
		prev, err := store.PreviousOnPID(ctx, q, info.PID, ev.SessionID)
		if err != nil {
			return err
		}
		patch.ParentSession = prev
		res.Replaced = prev
		n, err := store.EndSupersededSiblings(ctx, q, info.PID, ev.SessionID)
		if err != nil {
			return err
		}
		if n > 0 {
			r.Log.Info("retired sessions superseded by /clear", "component", "rollup", "pid", info.PID, "count", n, "session_id", ev.SessionID)
		}
	}
	if err := store.UpsertSession(ctx, q, ev.SessionID, patch); err != nil {
		return err
	}
	if res.Replaced != "" {
		// The same process, so the same owner: a /clear in a session
		// Caprock started is still Caprock's to type into.
		if err := store.InheritOwned(ctx, q, ev.SessionID, res.Replaced); err != nil {
			return err
		}
	}

	delta := store.Stats{SessionID: ev.SessionID}
	if !internalModel {
		switch ev.Kind {
		case event.KindTurnAssistant:
			delta.Turns = 1
			if ev.Tokens != nil {
				delta.TokensIn, delta.TokensOut, delta.CacheRead, delta.CacheWrite = ev.Tokens.In, ev.Tokens.Out, ev.Tokens.CacheRead, ev.Tokens.CacheWrite
			}
			if ev.CostUSD != nil {
				delta.CostUSD = *ev.CostUSD
			}
		case event.KindToolPre:
			delta.ToolCalls = 1
			if p := touchedPath(ev); p != "" {
				isNew, err := store.TouchFile(ctx, q, ev.SessionID, p, ev.Ts.UnixMilli())
				if err != nil {
					return err
				}
				if isNew {
					delta.FilesTouched = 1
					res.NewFiles = 1
				}
			}
		}
	}
	st, err := store.AddStats(ctx, q, delta)
	if err != nil {
		return err
	}
	res.Stats = st

	if ev.Kind == event.KindThrottle && ev.Source != event.SourceCodex {
		// Capture the throttle for the limit forecast (SPEC §8.4); model later.
		// A Codex request that ended on an error (a model the sign-in cannot
		// use) is stored as a throttle too, and is no limit.
		_ = store.RecordThrottle(ctx, q, ev.Ts.UnixMilli(), ev.SessionID, "stop_failure", ev.Payload)
	}

	if ev.Kind == event.KindTurnAssistant && !internalModel {
		day := ev.Ts.In(r.Location).Format("2006-01-02")
		var tokens int64
		if ev.Tokens != nil {
			tokens = ev.Tokens.Total()
		}
		var usd float64
		if ev.CostUSD != nil {
			usd = *ev.CostUSD
		}
		project := store.ProjectFromCwd(info.Cwd)
		if project == "" {
			if s, err := store.GetSession(ctx, q, ev.SessionID); err == nil {
				project = s.Project
			}
		}
		// "First turn of this session *today*", not "first turn ever" —
		// otherwise a session that began yesterday adds nothing to today,
		// and a day of continuations reads zero sessions beside real spend.
		firstToday, err := store.MarkDailySession(ctx, q, day, project, ev.SessionID)
		if err != nil {
			return err
		}
		if err := store.AddDaily(ctx, q, day, project, ev.Model, tokens, usd, firstToday); err != nil {
			return err
		}
	}
	s, err := store.GetSession(ctx, q, ev.SessionID)
	if err != nil {
		return err
	}
	res.Session = s
	return nil
}

// SessionFrame is the payload of a "session" live frame.
type SessionFrame struct {
	Session store.Session `json:"session"`
	Stats   store.Stats   `json:"stats"`
}

// touchedPath extracts the file path a tool call edits, for Edit/Write/MultiEdit/NotebookEdit.
func touchedPath(ev *event.Event) string {
	switch ev.Tool {
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
	default:
		return ""
	}
	var p struct {
		ToolInput struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
		} `json:"tool_input"`
	}
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return ""
	}
	path := p.ToolInput.FilePath
	if path == "" {
		path = p.ToolInput.NotebookPath
	}
	return strings.TrimSpace(path)
}

// EndSession ends one session now, unless it is ended already, and sends its
// new state; it reports whether it changed anything. It is for a session whose
// end the transcript itself says, with no process of ours to watch: a `codex
// exec` run that wrote its task_complete has exited (codex.Ingester.endExec).
// A later event on the session revives it, as after a SessionEnd.
func (r *Recorder) EndSession(ctx context.Context, id string) (bool, error) {
	s, err := store.GetSession(ctx, r.Store.DB(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if s.Status == store.StatusEnded {
		return false, nil
	}
	if err := store.SetSessionStatus(ctx, r.Store.DB(), id, store.StatusEnded); err != nil {
		return false, err
	}
	s.Status = store.StatusEnded
	if r.Bus != nil {
		st, _ := store.GetStats(ctx, r.Store.DB(), id)
		r.Bus.Publish(bus.Frame{Type: bus.FrameSession, Data: SessionFrame{Session: s, Stats: st}})
	}
	return true, nil
}

// MarkIdle flips sessions silent for longer than idleAfter to idle, and sessions
// silent for longer than endAfter (when > 0) to ended, publishing their new
// state. Called periodically by the daemon.
//
// The candidates are read first, outside any transaction: on a quiet machine
// there is nothing to flip on almost every pass, and a write transaction
// (BEGIN IMMEDIATE) taken every 30 s for nothing holds the write lock against
// ingest. Only when a session is due is the work done again inside one, so a
// session heard from in between is judged on its new state.
func (r *Recorder) MarkIdle(ctx context.Context, idleAfter, endAfter time.Duration) error {
	before := r.Now().Add(-idleAfter).UnixMilli()
	due, err := store.IdleCandidates(ctx, r.Store.DB(), before)
	if err != nil {
		return err
	}
	if len(due) == 0 && endAfter > 0 {
		if due, err = store.EndCandidates(ctx, r.Store.DB(), r.Now().Add(-endAfter).UnixMilli()); err != nil {
			return err
		}
	}
	if len(due) == 0 {
		return nil
	}
	var ids []string
	err = r.Store.WithTx(ctx, func(q store.Querier) error {
		var err error
		ids, err = store.MarkIdleSessions(ctx, q, before)
		if err != nil {
			return err
		}
		if endAfter > 0 {
			ended, err := store.MarkEndedSessions(ctx, q, r.Now().Add(-endAfter).UnixMilli())
			if err != nil {
				return err
			}
			ids = append(ids, ended...)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		s, err := store.GetSession(ctx, r.Store.DB(), id)
		if err != nil {
			continue
		}
		st, _ := store.GetStats(ctx, r.Store.DB(), id)
		if r.Bus != nil {
			r.Bus.Publish(bus.Frame{Type: bus.FrameSession, Data: SessionFrame{Session: s, Stats: st}})
		}
	}
	return nil
}
