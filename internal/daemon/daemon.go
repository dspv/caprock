// Package daemon wires every component into the running `caprock up` process:
// store, pricing, recorder, hookd, ingest, loop detector, API/WS server, the
// idle sweeper, and the runtime.json lifecycle.
package daemon

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dspv/caprock/internal/agentcat"
	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/alerts"
	"github.com/dspv/caprock/internal/antigravity"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/board"
	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/brainbackup"
	"github.com/dspv/caprock/internal/browser"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/cap"
	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/codexexec"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/contexttax"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/cursor"
	"github.com/dspv/caprock/internal/deepseek"
	"github.com/dspv/caprock/internal/desktop"
	"github.com/dspv/caprock/internal/devshare"
	"github.com/dspv/caprock/internal/editor"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/fgproc"
	"github.com/dspv/caprock/internal/gemini"
	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/hermes"
	"github.com/dspv/caprock/internal/hive"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/ingest"
	"github.com/dspv/caprock/internal/keepawake"
	"github.com/dspv/caprock/internal/lan"
	"github.com/dspv/caprock/internal/liveshare"
	"github.com/dspv/caprock/internal/logcap"
	"github.com/dspv/caprock/internal/loop"
	"github.com/dspv/caprock/internal/mail"
	"github.com/dspv/caprock/internal/mcpreg"
	"github.com/dspv/caprock/internal/morning"
	"github.com/dspv/caprock/internal/nativeterm"
	"github.com/dspv/caprock/internal/obsidian"
	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/opencode"
	"github.com/dspv/caprock/internal/orchestrator"
	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/pocket"
	"github.com/dspv/caprock/internal/projcheck"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/ptyman"
	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/sessionlink"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/internal/telegram"
	"github.com/dspv/caprock/internal/templates"
	"github.com/dspv/caprock/internal/termbuf"
	"github.com/dspv/caprock/internal/update"
	"github.com/dspv/caprock/internal/userenv"
	"github.com/dspv/caprock/internal/version"
)

// Options configure a daemon run.
type Options struct {
	DataDir        string
	Config         config.Config
	Version        string
	Log            *slog.Logger
	TranscriptRoot string // "" ⇒ ~/.claude/projects
	// Listener overrides the port (tests pass a pre-bound 127.0.0.1:0 listener).
	Listener net.Listener
	// LAN also serves the machine's private network address, so a tablet or
	// phone on the same network can reach the dashboard after pairing.
	//
	// A run flag rather than a stored setting, deliberately. Loopback-only is
	// what the product promises, and a promise that quietly survives a restart
	// is one nobody re-consents to: a laptop opened in a coworking space would
	// carry a decision made at home on a trusted network. Turning it on is an
	// act, every time — unless the owner ticked *Keep on after Caprock
	// restarts* (Config.LANKeepOn, ADR-060).
	LAN bool
	// DisableIngest turns transcript tailing off (tests, or hooks-only mode).
	DisableIngest bool
	// OpenCodeURL overrides where OpenCode's headless server is expected.
	// Empty means the documented default; tests point it at a stub.
	OpenCodeURL string
	// OpenCodeDB overrides where OpenCode's database is looked for. Empty means
	// discover it; "off" disables the reader entirely. Tests must set one or
	// the other, or a developer's own OpenCode sessions leak into a temporary
	// store and make assertions about session counts fail on their machine and
	// pass in CI.
	OpenCodeDB string
	// CodexDir overrides where Codex's rollout transcripts are looked for.
	// Empty means the default (sessions/ and archived_sessions/ under
	// $CODEX_HOME, else ~/.codex); "off" disables the import.
	CodexDir string
	// DeepseekDir overrides where DeepSeek Harness session transcripts are
	// looked for. Empty means the default (~/.dsh/sessions); "off" disables it.
	DeepseekDir string
	// AntigravityDir overrides ~/.gemini, where Antigravity's homes are read
	// from; "off" reads none, Orca's included.
	AntigravityDir string
	// HermesDB overrides where Hermes Agent's state database is looked for.
	// Empty means Hermes's own (state.db under $HERMES_HOME, else ~/.hermes);
	// "off" disables the import (ADR-069).
	HermesDB string
	// CursorDB overrides where the Cursor editor's chat database is looked
	// for. Empty means Cursor's own (globalStorage/state.vscdb in its user
	// directory); "off" disables the import (ADR-095).
	CursorDB string
	// IdleAfter is the silence threshold before a session is marked idle.
	IdleAfter time.Duration
	// EndAfter is the silence threshold before a session is marked ended
	// (default 1h). It is a backstop, not the main path: SessionEnd ends a
	// session the moment the user leaves it. What this catches is the session
	// whose hook never fired — kill -9, a closed terminal, a crashed host.
	EndAfter time.Duration
	// HiveDir enables Phase 2 orchestration (tasks board + Stop-loop) at this path.
	// Empty ⇒ orchestration off (task endpoints return 501).
	HiveDir string
	// RepoCwd is the repo the orchestrator + workers operate on (default: cwd).
	RepoCwd string
	// HolderExe is the Caprock binary that runs `pty-host`, the process that
	// keeps an owned session's terminal alive across daemon restarts
	// (ADR-033). Empty runs sessions inside the daemon, as before: tests that
	// run the daemon in-process have no such binary to offer.
	HolderExe string
	// OnReady is called once the server is listening (with the bound URL).
	OnReady func(url string)
	// KeepAwake holds the computer awake while agents work (ADR-049).
	// cmd/caprock passes keepawake.NewOS(); nil — tests, the smoke run —
	// reports the feature unavailable and never touches the OS.
	KeepAwake keepawake.Holder
	// Secrets is where the DeepSeek key and the Telegram bot token are kept.
	// nil is internal/secret's choice for this OS; tests pass a fake, so no
	// test ever touches a keychain.
	Secrets func(secret.Item) secret.Store
}

// Daemon is a running instance.
type Daemon struct {
	opt Options
	// hookSt caches whether Caprock's hooks are registered (hookson.go).
	hookSt hookState
	// bg counts the background goroutines run starts (goBg). run cancels
	// their context and waits for them before the database closes: one still
	// reading after Close logged "sql: database is closed", and on Windows
	// its open handle kept caprock.db from being deleted.
	bg      sync.WaitGroup
	secrets secretStores
	// reminders are the prompts the app notified about, to say once more.
	reminders alerts.Reminders
	// statusDB is /v1/status's snapshot of what it reads from the database
	// (statusdb.go).
	statusDB statusCache
	// eventCount keeps the stored-event count by session, so a status asked
	// again counts only the sessions whose events moved (store.EventCounter).
	eventCount store.EventCounter
	// handoffMemo keeps each handed session's first edit, so the status
	// refresh reads only the sessions that could have one now (store.HandoffEffect).
	handoffMemo store.HandoffMemo
	// movedNotes is what a session moved here from another computer is told
	// at its start, by session id (movesession.go).
	movedNotes sync.Map
	// subSpend keeps the Subscriptions answer's week of spend (subspend.go).
	subSpend subSpendCache
	// planShareC keeps GET /v1/plan-share's rates (planshare.go).
	planShareC planShareCache
	// entrypoints remembers how each session was started (interrupted.go), by
	// session id; a transcript's entrypoint never changes.
	entrypoints sync.Map
	// execRuns remembers the `codex exec` runs the Codex importers have read,
	// by session id (scriptruns.go): filled again on every start, since the
	// first pass tells the live ones again even when their files were read
	// before (codex.Ingester.endFinishedExecs).
	execRuns sync.Map
	log      *slog.Logger
	store    *store.Store
	// recall is prompt recall's vocabulary and sessions (recall.go).
	recall recallState
	// neigh is what the neighbours feature keeps between hooks
	// (neighbours.go, ADR-123).
	neigh neighbourState
	// mcpReg reads and changes the agents' MCP registrations (ADR-078),
	// for Settings and for each launch (ADR-115); made once.
	mcpOnce sync.Once
	mcpReg  *mcpreg.Registrar
	// subMCP gives a just-added Claude Code subscription the caprock MCP
	// entry when the user's own has it (ADR-048, ADR-078); nil in tests
	// that build a Daemon by hand, so none of them runs an agent's CLI.
	subMCP func(mcpreg.Profile)
	// roll replaces the handoff holdout's random draw in tests.
	roll  func() int
	bus   *bus.Bus
	table *cost.Table
	team  *team.Controller // Caprock Teams (ADR-120); idle unless enrolled
	rec   *rollup.Recorder
	// report holds the weekly report's last outcome, so a message that never
	// arrived can be explained on the settings screen instead of being an
	// absence nobody notices.
	report reportState
	// phone holds the phone alerts' last outcome, for the settings screen.
	phone phoneAlertState
	// morningState holds the Morning summary's last outcome (ADR-092).
	morningState morningOutcome
	// tg is the Telegram bridge (ADR-047); nil in tests that build a daemon
	// by hand, which then send alerts the old way.
	tg *telegram.Bridge
	// via is this machine's link to the computer whose bot it sends through
	// (telegramvia.go); made with tg.
	via *viaState
	// mail is Caprock Mail; idle until the user adds an account (internal/mail).
	mail *mail.Service
	// talk keeps a conversation's messages from being sent twice.
	talk conversation
	det  *loop.Detector
	tail *ingest.Tailer
	// ingMu guards ocIn and cxIn, which can start after startup: a machine
	// with Codex or OpenCode installed but never yet run has nothing to read
	// until a session Caprock starts writes the first file.
	ingMu sync.Mutex
	ocIn  *opencode.Ingester
	cxIn  *codex.Ingester
	// link joins a Codex or OpenCode session Caprock started to the id the
	// agent gives it (internal/sessionlink).
	link *sessionlink.Linker
	// execLink links a `codex exec` run to the Claude Code session that
	// started it (ADR-121, internal/codexexec).
	execLink *codexexec.Linker
	// dsIn reads DeepSeek Harness session transcripts. Like Codex it is a
	// read-only file import — DSH writes a zstd JSONL transcript per session and
	// Caprock reads it, so there is nothing to install and no config to rewrite.
	dsIn *deepseek.Ingester
	// agyIn reads Google Antigravity's session transcripts (.ai/31-antigravity.md).
	agyIn *antigravity.Ingester
	// hmIn reads Hermes Agent's state database (ADR-069), read-only. Guarded
	// by ingMu: it starts whenever the database first appears.
	hmIn *hermes.Ingester
	// cuIn reads the Cursor editor's chat database (ADR-095), read-only.
	// Guarded by ingMu: it starts whenever the database first appears.
	cuIn *cursor.Ingester
	// gemIn reads the telemetry files spawned Gemini sessions write. Gemini has
	// no hooks and no transcript, so without this Caprock starts a session and
	// then observes nothing about it — which is what 0.44.x shipped.
	gemIn *gemini.Ingester
	// subIn reads the transcripts of each subscription's configuration
	// directory (ADR-048, subscriptions.go).
	subIn subIngest
	// followedTx is the transcript path each session's hooks last named,
	// by session id: followTranscript runs once per path, not per hook.
	followedTx sync.Map
	// limits is the usage-limit watcher's state (limitwatch.go, ADR-090).
	limits limitWatch
	mgr    *agents.Manager
	// queue holds what the chat field sends while a turn runs (ADR-053).
	queue *msgQueue
	// endDone ends the sessions started with end_when_done once their turn
	// finishes (enddone.go).
	endDone *endWhenDone
	// tabs is which sessions each dashboard has a tab for (opentabs.go);
	// endIdle ends the untabbed sessions Caprock started once they sit idle
	// for the chosen window (endidle.go).
	tabs    *openTabs
	endIdle *endIdle
	// queueDoneC carries a queued message's finished turn to the alert
	// loop (queueboard.go).
	queueDoneC chan queuedDoneMsg
	// projs is the projects list and its git watcher (WP-05).
	projs *projects.Service
	// gh is the GitHub integration (WP-19); idle until the user connects.
	gh *github.Service
	// ghLive is gh once started, for the copies' cleanup timers, which may
	// run before it is.
	ghLive atomic.Pointer[github.Service]
	board  *board.Board
	orch   *orchestrator.Orchestrator
	api    *api.Server
	rt     config.Runtime
	start  time.Time

	// storage is the cached measurement of what the data directory holds;
	// see storage.go.
	storage storageState
	// activity is when the last event was recorded (unix ms, wall clock):
	// the idle housekeeping waits for a quiet spell (cleanup.go).
	activity atomic.Int64
	// writes is when something last asked to write, and interrupts the
	// idle-time VACUUM and the background steps when it does (compact.go,
	// maintain.go).
	writes writeGate
	// dbMu keeps the database's own housekeeping to one job at a time: a
	// background step (maintain.go), the idle-time VACUUM (compact.go) or
	// the user's pack (pack.go).
	dbMu sync.Mutex
	// pack is the user-started pack and its estimate (pack.go).
	pack packState
	// res is the resource meter (resources.go).
	res *resourceMeter
	// sig is what a stop from the doctor's orphan list sends; nil is the
	// OS (orphans.go). Tests set it.
	sig signaller
	// io is the last hour of the daemon's own disk I/O (footprint_io.go).
	io *ioRing
	// actions is what the daemon did about its own footprint on its own
	// (actions.go).
	actions *actionLog
	// pushed is the last footprint sent on /v1/live (livepush.go).
	pushed livePushed
	// unlock releases <data_dir>/caprock.lock, the one-daemon-per-data-
	// directory lock (lock.go).
	unlock func()

	// cap is the daily spend guard. Nil until run() builds it, because it needs
	// the owned-session manager.
	cap *cap.Guard
	// winStop is the plan-window stop, built beside the cap.
	winStop *cap.WindowGuard
	// awake keeps the computer from idle-sleeping while agents work
	// (keepawake.go); never nil once run() has started.
	awake *keepawake.Keeper
	// cfgMu guards opt.Config, which the settings endpoint mutates at runtime.
	cfgMu sync.RWMutex
	// brainAPIMu keeps 2nd Brain's own API address and its key together
	// (brainAPI, setAPI).
	brainAPIMu sync.Mutex
	// brain is Second Brain's automatic extraction.
	brain *brain.Engine
	// instr drafts projects' instructions with the brain's reader (ADR-122).
	instr *brain.Instructions
	// brainBackup is 2nd Brain's encrypted cloud backup (ADR-119).
	brainBackup *brainbackup.Service
	// hiveMu guards board, orch and opt.HiveDir/opt.RepoCwd. The task runner can
	// be turned on after startup (POST /v1/hive), so these are written from a
	// request goroutine while the API, the hook receiver and /v1/status read them.
	hiveMu sync.RWMutex
	// upd checks for newer releases; only ever used when the user opted in.
	upd *update.Checker
	// baseCtx is the daemon-lifetime context (not a request's).
	baseCtx context.Context

	mu     sync.Mutex
	alerts map[string]*loop.Alert // session → last alert (expires after window)
	url    string
	// lanURL is the address a paired device uses, empty when LAN access is off.
	lanURL string
	// lanIP is the address the second listener binds; nil when off.
	lanIP net.IP
	// srv, port and lanLn are held so EnableLAN can open a second listener on
	// the already-running server. Guarded by mu, like the fields above.
	srv   *http.Server
	port  int
	lanLn net.Listener
	// lanIP2 and lanLn2 are the second network address, of the other kind
	// than lanIP: Tailscale's beside a LAN one, or the reverse (WP-15). Nil
	// when the machine has only one kind.
	lanIP2 net.IP
	lanLn2 net.Listener
	// pairing decides which devices get in; nil when LAN access is off.
	pairing *pairing.Store
	// remote is access from anywhere through a relay (ADR-058): its settings,
	// the connection while it is on, and how to stop it.
	remoteSet  *remote.Settings
	remoteHost *remote.Host
	// machines are the other computers this one reaches (ADR-067).
	machines *machinesAdapter
	// brainShare is one 2nd Brain across computers (ADR-118).
	brainShare *brainShare
	// join is join keys, both sides (ADR-108).
	join *joinAdapter
	// orders is a ready server bought from Caprock (ADR-114, serverorder.go).
	orders *orderAdapter
	// load is this computer's load over the last week, for the ready
	// server's advice (loadlog.go).
	load *loadLog
	// talks is Talks (ADR-110): the people linked and their Talks.
	talks      *talksAdapter
	remoteStop context.CancelFunc
	// devShare opens a local dev server on a phone on the same Wi-Fi
	// (ADR-087); every share ends when the daemon does.
	devShare *devshare.Manager
	// liveShare shows one session live to other people by a link (ADR-132,
	// liveshare.go).
	liveShare *liveshare.Manager
	// ingestErr is the terminal error from the tailer goroutine, if it died.
	// Ingest is the whole product on Phase 0, so its death is not a log line:
	// it is reported by /v1/status, `caprock status` and the dashboard.
	ingestErr error
	// whole is closed once every event is in events: until migration 0073's
	// move is done, what waits for it is started by afterMove (move.go).
	whole chan struct{}
	// reads are the importers' first passes still running (firstread.go).
	reads firstReads
}

// setIngestErr records the terminal ingest error for /v1/status.
func (d *Daemon) setIngestErr(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ingestErr = err
}

// ingestError returns the terminal ingest error, or nil while ingest is alive.
func (d *Daemon) ingestError() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ingestErr
}

// Run starts the daemon and blocks until ctx is cancelled or a fatal error occurs.
func Run(ctx context.Context, opt Options) error {
	d, err := newDaemon(ctx, opt)
	if err != nil {
		return err
	}
	return d.run(ctx)
}

func newDaemon(ctx context.Context, opt Options) (*Daemon, error) {
	log := opt.Log
	if log == nil {
		log = slog.Default()
	}
	if opt.IdleAfter <= 0 {
		opt.IdleAfter = 5 * time.Minute
	}
	if opt.EndAfter <= 0 {
		// This is no longer how a session ends. A session ends when its process
		// does, which the sweep now checks directly — the shim reports the pid
		// of the Claude Code that ran it, and Caprock knows the pid of every
		// session it spawns. A session with a pid may sit quiet for a week and
		// stay open, because being quiet is not being over.
		//
		// What is left for this threshold is sessions with no pid to ask: rows
		// written by an older shim, and transcripts read with no live process
		// behind them. Twenty-four hours, because there is nothing to verify
		// and the only cost of being slow is a stale row.
		//
		// Two numbers were tried here as the main rule and both were wrong.
		// Twelve hours left the day's work marked live at midnight. One hour
		// closed a session while its owner was at lunch — an hour is lunch.
		// Any number would have been wrong for somebody, which is why the rule
		// is now a fact about a process rather than a guess about a day.
		opt.EndAfter = 24 * time.Hour
	}
	if opt.DataDir == "" {
		dir, err := config.EnsureDataDir()
		if err != nil {
			return nil, err
		}
		opt.DataDir = dir
	}
	if err := os.MkdirAll(opt.DataDir, 0o700); err != nil {
		return nil, err
	}
	// One daemon per data directory, held before the database is opened: two
	// daemons on one database double-record every transcript line.
	unlock, err := acquireDataDirLock(opt.DataDir, log)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			unlock()
		}
	}()
	// Nothing touches the database before this: a database a newer Caprock
	// migrated is refused inside Open before any write (ADR-082), and its
	// error is the whole message, unwrapped, because it is what `caprock up`
	// and the desktop app show.
	st, err := store.Open(ctx, config.DBPath(opt.DataDir), log,
		store.OnUpgrade(func() func() { return config.MarkUpgrading(opt.DataDir) }))
	if err != nil {
		var newer *store.SchemaTooNewError
		if errors.As(err, &newer) {
			return nil, err
		}
		return nil, fmt.Errorf("open store: %w", err)
	}
	table, err := cost.Load(config.PricingPath(opt.DataDir))
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	// Record the pricing version in force; never rewrite old rows on a bump.
	// (A table's `corrections` are the exception, applied below by
	// rollup.ApplyCorrections: turns the previous table priced wrongly.)
	if prev, _ := st.GetMeta(ctx, store.MetaPricingVersion); prev != table.Version {
		if prev != "" {
			log.Info("pricing table version changed; historical costs are kept as computed", "component", "daemon", "from", prev, "to", table.Version)
		}
		_ = st.SetMeta(ctx, store.MetaPricingVersion, table.Version)
	}
	if !st.Moving() {
		repairTranscripts(ctx, st, log)
	}
	b := bus.New()
	rec := rollup.New(st, table, b, log)
	// A transcript under a subscription's directory is that subscription's (ADR-048).
	dataDir := opt.DataDir
	rec.SubscriptionOf = func(p string) string { return subs.Of(dataDir, p) }
	det := loop.New(opt.Config.LoopK, time.Duration(opt.Config.LoopTMinutes)*time.Minute)
	d := &Daemon{opt: opt, log: log, store: st, bus: b, table: table, rec: rec, det: det, alerts: map[string]*loop.Alert{}, start: time.Now(), upd: update.New(), res: newResourceMeter(), whole: make(chan struct{})}
	d.io, d.unlock, d.actions = newIORing(d.start), unlock, newActionLog()
	loadComputerName(opt.DataDir)
	d.subMCP = d.connectSubMCP
	rec.OnWrite = d.writes.want
	ok = true
	return d, nil
}

// repairTranscripts re-derives from the transcripts what an older parser
// stored wrongly, once per transcript schema. It waits for migration
// 0073's move (moveEvents): a repair over the newest rows alone would
// record the schema as repaired.
func repairTranscripts(ctx context.Context, st *store.Store, log *slog.Logger) {
	// Parser v1 clipped assistant prose on byte boundaries, which cut multi-byte
	// text at roughly half the intended length and corrupted the tail. Re-derive
	// the affected rows from the transcripts once, then record the new version.
	// Best-effort: a failed repair must never stop the daemon from starting.
	prevSchema, _ := st.GetMeta(ctx, store.MetaTranscriptSchema)
	if ingest.NeedsTextRepair(prevSchema) {
		if n, err := ingest.RepairAssistantText(ctx, st.DB(), log); err != nil {
			log.Warn("could not repair truncated assistant text", "component", "ingest", "err", err)
		} else if n > 0 {
			log.Info("repaired truncated assistant text", "component", "ingest", "events", n, "from_schema", prevSchema)
		}
	}
	if ingest.NeedsEmptyTextRepair(prevSchema) {
		// Run after the port opens (repairEmptyText): it reads every affected
		// session's transcript, ~5 s on the owner's machine, and a start must
		// not wait on history.
		_ = st.SetMeta(ctx, store.MetaEmptyTextRepairPending, "1")
	}
	if ingest.NeedsCompactionBackfill(prevSchema) {
		// After the port opens (backfillCompactions), for the same reason.
		_ = st.SetMeta(ctx, store.MetaCompactBackfillPending, "1")
	}
	if ingest.NeedsTitleBackfill(prevSchema) {
		if _, err := ingest.BackfillTitles(ctx, st.DB(), log); err != nil {
			log.Warn("could not name sessions from their transcripts", "component", "ingest", "err", err)
		}
	}
	_ = st.SetMeta(ctx, store.MetaTranscriptSchema, strconv.Itoa(ingest.SchemaVersion))
}

func (d *Daemon) run(ctx context.Context) error {
	// Deferred first, so it runs last: the lock outlives the database.
	defer d.unlock()
	defer d.store.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Runs before the database closes, on every return: everything started
	// in the background is stopped and waited for (goBg).
	defer func() {
		cancel()
		d.waitBackground(bgStopWithin)
	}()
	d.baseCtx = ctx
	applyMemoryLimit(d.log)
	applyGCPercent()
	startPprof(ctx, d.log)
	// Before anything reads a credential: a key an older release left in
	// config.json moves to the secret store here, once.
	d.loadSecrets(ctx)

	// Listener.
	ln := d.opt.Listener
	if ln == nil {
		var err error
		ln, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(d.opt.Config.Port)))
		if err != nil {
			return fmt.Errorf("listen on 127.0.0.1:%d: %w (is another caprock running? try `caprock status`)", d.opt.Config.Port, err)
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	rt, err := config.NewRuntime(port, d.opt.Version)
	if err != nil {
		return err
	}
	rt.APILevel = version.APILevel
	d.rt = rt
	if err := config.WriteRuntime(d.opt.DataDir, rt); err != nil {
		return fmt.Errorf("write runtime.json: %w", err)
	}
	defer func() { _ = config.RemoveRuntime(d.opt.DataDir) }()
	d.url = "http://127.0.0.1:" + strconv.Itoa(port)

	// Turns stored before their model had a row in the pricing table are
	// priced now that it may have one. Background, best-effort, idempotent:
	// what is still missing stays unpriced and is counted as such.
	d.afterMove(ctx, func() {
		// Once: daily_stats' Codex rows carried the pre-0022/0023 imports as
		// well as the re-imports. Days retention may have pruned are left as
		// they are — rebuilding them from missing events would erase history.
		var keepFrom time.Time
		if days := d.opt.Config.RetentionDays; days > 0 {
			// The first whole local day after the prune cutoff: the day the
			// cutoff falls in has lost part of its events.
			c := time.Now().AddDate(0, 0, -days)
			keepFrom = time.Date(c.Year(), c.Month(), c.Day()+1, 0, 0, 0, 0, time.Local)
		}
		if _, err := d.rec.RebuildCodexDaily(ctx, keepFrom); err != nil && ctx.Err() == nil {
			d.log.Warn("could not rebuild Codex daily totals", "component", "rollup", "err", err)
		}
		// Once: a subagent's turn used to overwrite its session's model.
		if _, err := d.rec.RepairSessionModels(ctx); err != nil && ctx.Err() == nil {
			d.log.Warn("could not restore session models", "component", "rollup", "err", err)
		}
		// Once: a fork's copies of its parent's turns were priced twice.
		if _, err := d.rec.RepairForkedTurns(ctx); err != nil && ctx.Err() == nil {
			d.log.Warn("could not take copied fork turns out of the totals", "component", "rollup", "err", err)
		}
		// Once: a Gemini prompt's cached part was counted twice. Before the
		// pricing passes, which read the tokens it corrects.
		if _, err := gemini.RepairTokens(ctx, d.rec); err != nil && ctx.Err() == nil {
			d.log.Warn("could not recount stored Gemini turns", "component", "gemini", "err", err)
		}
		// Once, and before them for the same reason: a Codex prompt's cache
		// writes were counted twice.
		if _, err := codex.RepairCacheWrites(ctx, d.rec); err != nil && ctx.Err() == nil {
			d.log.Warn("could not recount stored Codex turns", "component", "codex", "err", err)
		}
		if _, err := d.rec.ApplyCorrections(ctx); err != nil && ctx.Err() == nil {
			d.log.Warn("could not correct turns the previous pricing table priced wrongly", "component", "rollup", "err", err)
		}
		if _, err := d.rec.PriceUnpriced(ctx); err != nil && ctx.Err() == nil {
			d.log.Warn("could not price previously unpriced turns", "component", "rollup", "err", err)
		}
	})

	// Live-plane subscriber: loop detector over stored events.
	sub := d.bus.Subscribe(4096)
	d.goBg(func() { d.observeLoops(ctx, sub) })
	// Prompt recall's vocabulary is rebuilt when Second Brain changes
	// (ADR-111), and built once now so the first prompts can use it.
	brainSub := d.bus.Subscribe(256)
	d.goBg(func() { d.watchBrainForRecall(ctx, brainSub) })
	d.goBg(func() { d.ensureVocab(ctx, time.Now(), true) })
	// Phone alerts (ADR-036), subscribed before any producer starts so the
	// first Stop is not missed.
	d.tg = d.newTelegram()
	d.queueDoneC = make(chan queuedDoneMsg, 16)
	alerts := d.bus.Subscribe(1024)
	d.goBg(func() { d.alertLoop(ctx, alerts) })
	// When a limit is reached (ADR-090): the automatic move and the return.
	d.goBg(func() { d.limitLoop(ctx) })

	// Owned-session manager (Phase 1).
	d.mgr = agents.NewManager(d.store, d.opt.DataDir, "", d.log)
	// Codex models a session was refused on are remembered here.
	codex.SetStateDir(d.opt.DataDir)
	d.link = sessionlink.New(d.store, d.log)
	d.execLink = codexexec.New(d.store.DB(), d.log)
	// Resolve the login-shell environment sessions are started with now, so
	// the first one the user starts does not wait on their shell profile.
	userenv.EnsureProcessLocale()
	userenv.Warm(d.log)
	// The log file, whichever of the two the daemon was started with, is
	// kept to a bounded size.
	logcap.Watch(config.LogPath(d.opt.DataDir), config.ServiceLogPath(d.opt.DataDir))
	d.goBg(func() { logcap.Run(ctx, d.log) })
	d.queue = newMsgQueue(d)
	d.queue.onDone = d.queuedDone
	d.queue.onTyped = d.queuedTyped
	d.endDone = newEndWhenDone(d, d.queue)
	d.tabs = newOpenTabs(d.opt.DataDir)
	d.endIdle = newEndIdle(d, d.queue, d.tabs)
	d.mgr.OnExit = func(id string, code int) {
		d.link.Ended(id)
		go d.queue.ended(id)
		go d.heldGone(id)
		go d.handoverEnded(id)
		if s, err := store.GetSession(ctx, d.store.DB(), id); err == nil {
			st, _ := store.GetStats(ctx, d.store.DB(), id)
			d.bus.Publish(bus.Frame{Type: bus.FrameSession, Data: rollup.SessionFrame{Session: s, Stats: st}})
		}
	}
	// A permission prompt appearing or going away in an owned session reaches
	// every open dashboard at once, so a phone's buttons come and go with it.
	// A Claude Code session may be started able to reach bypass by
	// Shift+Tab only where the bypass warning was already accepted
	// (ADR-054, ADR-041).
	d.mgr.BypassConsent = claudeBypassConsented
	d.mgr.OnPermission = func(id string, p *agents.Permission) {
		d.bus.Publish(bus.Frame{Type: bus.FramePermission, Data: map[string]any{"session_id": id, "permission": p}})
	}
	// Input an owned session has not answered with an event yet moves its
	// status at once (narrate.Nudge): every screen is told to ask again.
	d.mgr.OnNudge = d.nudged
	// Sessions this daemon starts live in pty-hosts, and the ones the last
	// daemon started are picked back up here: after OnExit, which each
	// session captures, and before the first liveness sweep and the API.
	d.mgr.UseHosts(d.opt.HolderExe, d.opt.Version)
	reattached := d.mgr.Reattach(ctx)
	if len(reattached) > 0 {
		d.log.Info("reattached sessions that outlived the last run", "component", "daemon", "count", len(reattached))
	}
	d.queue.startup(ctx)
	// Messages a session never got are kept 7 days, then deleted.
	d.goBg(func() { d.queue.pruneLoop(ctx) })
	// Resume after an API error (ADR-105): types through the queue, so it
	// starts once the queue and the reattached sessions are there.
	d.goBg(func() { d.apiResumeLoop(ctx) })

	// The projects list: seeded once from the repositories sessions ran in,
	// then each repository's .git watched for changes (never polled).
	d.projs = projects.New(d.store, d.bus, d.log)
	d.projs.Env = func() []string { return userenv.Environ(d.log) }
	// A project's instructions reach every Claude Code session started in it.
	d.mgr.ProjectPrompt = d.projs.SystemPrompt
	// 2nd Brain for every agent a session is started for (ADR-115).
	d.mgr.Brain = d.brainLaunch
	d.mgr.TeamRules = func(cwd string) string { return d.teamRules(context.Background(), "", cwd) }
	// A project's Team (ADR-131): its roster in every session started in
	// it, and the MCP server a lead starts teammates with.
	d.mgr.ProjectTeam = d.projectTeamRoster
	d.mgr.TeamMCP = d.teamMCP
	// A session in a multi-repo project reaches its other repositories
	// (--add-dir, ADR-055).
	d.mgr.ProjectRepos = d.projs.OtherRepos
	// A fresh worktree's setup command runs through this binary's
	// `worktree-setup` (ADR-050), the same binary that runs pty-hosts.
	d.mgr.ProjectSetup = d.projs.SetupCommand
	d.mgr.SetupExe = d.opt.HolderExe
	// Finished copies clean themselves up, asking first by default
	// (projects/cleanup.go): the mode from config.json, what runs where, and
	// the pull requests the deck's Branches view already read.
	if d.opt.DataDir != "" {
		d.projs.CleanupFile = filepath.Join(d.opt.DataDir, projects.CleanupStateFile)
	}
	d.projs.CleanupMode = func() string { return d.config().WorktreeCleanup }
	d.projs.Busy = func(ctx context.Context) projects.BusyFunc {
		return api.BusyIn(ctx, d.store, &shellAdapter{m: d.mgr})
	}
	d.projs.PRState = d.cachedBranchPR
	// A project's instructions drafted by 2nd Brain's reader (ADR-122): its
	// view says whether a draft is being written or waits for review. The
	// engine is set once the brain is built, below.
	d.instr = d.newInstructions()
	d.projs.DraftState = d.instr.State
	if err := d.projs.Start(ctx); err != nil {
		d.log.Warn("projects list unavailable", "component", "daemon", "err", err)
		d.projs = nil
	} else {
		// Before the database closes (defers run last first): its refreshes
		// and clones are waited for.
		defer d.projs.Close()
	}
	d.startGitHub(ctx)

	// The daily spend cap. Built here because it needs the manager: it may only
	// ever pause sessions Caprock started, and the manager is what knows which
	// those are (rule 7 lives in PauseOwned, not in a filter here).
	d.cap = &cap.Guard{
		Settings: func() cap.Settings { return cap.Settings{LimitUSD: d.config().CapUSDPerDay} },
		Spend: func(ctx context.Context) (float64, error) {
			// The local calendar day, which is what "a daily cap" means to the
			// person setting one. Midnight UTC would fire mid-afternoon for
			// half the world.
			now := time.Now()
			y, m, day := now.Date()
			start := time.Date(y, m, day, 0, 0, 0, 0, now.Location())
			return store.SpendSince(ctx, d.store.DB(), start.UnixMilli())
		},
		Sig: d.mgr,
		Now: time.Now,
		Log: d.log,
	}
	// The plan-window stop: the same pause path, triggered by the plan
	// figures the status line reports rather than by dollars.
	d.startWindowStop(ctx)

	// Checked after a turn is priced rather than on a timer: the spend only
	// moves when a turn is priced, and a poll would either lag the crossing or
	// ask the database for a sum it already knows is unchanged.
	d.rec.OnPriced = func(ctx context.Context) {
		// Detached from the request that triggered it: pausing processes must
		// not be cancelled because a hook's HTTP call finished first.
		d.cap.Check(context.WithoutCancel(ctx))
	}
	// A /clear in a session Caprock started: its terminal now serves the
	// session the /clear started (agents/follow.go), so the tab that follows
	// it attaches and types through the new id. Its message queue follows
	// too, and carries on delivering there (ADR-053, 2026-10-27).
	d.rec.OnClear = func(next, prev string) {
		d.mgr.Follow(next, prev)
		go d.queue.follow(next, prev)
		d.followHeld(next, prev)
		d.followWatch(next, prev)
	}

	// Phase 2 board (opt-in via HiveDir, or turned on later over the API).
	if d.opt.HiveDir != "" {
		if err := d.enableHive(ctx, d.opt.HiveDir, d.opt.RepoCwd); err != nil {
			return err
		}
	}

	// Hook receiver. Decide is wired unconditionally: it is a method that
	// answers nil while no board exists, so the Stop-loop starts working the
	// moment the task runner is turned on rather than only on the next restart.
	hh := &hookd.Handler{Token: rt.Token, Recorder: d.rec, Log: d.log, Decide: d.stopDecision, Handoff: d.handoff, Recall: d.promptRecall, Tool: d.toolContext, Observe: d.observeHook, AfterMain: d.afterMain, Annotate: d.queue.annotate, AgentPID: hookd.AgentPID}
	// Cursor's hooks, when the user has installed them: its CLI's chats, and
	// an editor chat only when no editor database is being read (ADR-095).
	ch := &cursor.HookHandler{Token: rt.Token, Recorder: d.rec, Log: d.log, Link: d.link, Editor: d.cursorKnows, Preamble: d.startContext}

	// API.
	// LAN access, decided before the API is built so the pairing screen has an
	// address to show from the first request. The listener itself is opened
	// further down, once the server exists.
	//
	// A failure is reported and survived: the dashboard on loopback is the
	// product, a tablet is an extra, and refusing to start because the wifi is
	// off would be the wrong trade.
	// Or the owner ticked *Keep on after Caprock restarts* (ADR-060): the
	// stored choice does what the flag does.
	if d.opt.LAN || d.opt.Config.LANKeepOn {
		if ip, err := lan.Address(); err != nil {
			d.log.Warn("LAN access requested but this machine has no private network address",
				"component", "daemon", "err", err)
		} else {
			d.lanIP, d.lanIP2 = ip, lan.Other(ip)
			d.lanURL = "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(port))
			d.pairing = pairing.New()
			if snap, err := config.ReadDevices(d.opt.DataDir); err == nil {
				// Devices survive a restart; the *decision* to listen does not.
				// Someone who paired a tablet last week should not have to walk
				// to it again, but they do have to turn the listener back on.
				d.pairing.Load(snap)
			}
		}
	}

	d.mail = mail.New(d.opt.DataDir, d.log)
	defer d.mail.Close()
	// Mail's assistant can ask the user's own claude, codex or gemini: the
	// same binaries the spawn dialog finds, in the login shell's environment.
	d.mail.SetAI(mail.AIDeps{
		Binary: func(command string) string {
			if command == agents.AgentClaude {
				return d.mgr.ClaudeBinary()
			}
			return agents.FindBinary(command)
		},
		Env: func() []string { return userenv.Environ(d.log) },
		Dir: filepath.Join(d.opt.DataDir, "mail-ai"),
	})
	// Second Brain's automatic extraction (ADR-063): started here, idle
	// until the user turns it on.
	d.brain = d.newBrain()
	d.instr.Engine = d.brain
	d.brain.DecisionKept = d.suggestInstructions(ctx)
	d.brain.Start(ctx)
	// The cloud backup (ADR-119): its loop runs, and does nothing until the
	// user turns it on and confirms the recovery key saved.
	d.brainBackup = &brainbackup.Service{
		Store: d.store, Secret: d.secretStore(brainbackup.Item), SubSecret: d.secretStore(brainbackup.CloudItem),
		DataDir: d.opt.DataDir, Client: &brainbackup.Client{}, Log: d.log,
		// 2nd Brain Cloud sync: ADR-118's scope and switch.
		Scope: d.brainSyncScope, ShareOn: d.brainShareOn, Name: machineName,
		Changed: func() { d.bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "sync"}}) },
	}
	d.goBg(func() { d.brainBackup.Run(ctx) })
	// Caprock Teams (ADR-120): the reporter runs only on a computer enrolled
	// with `caprock team join`; join and leave reach it through
	// POST /v1/team/reload. Without team.json nothing of Teams runs.
	d.team = &team.Controller{DataDir: d.opt.DataDir, Store: d.store, Table: d.table, Secret: d.secretStore(team.SecretItem),
		Version: d.opt.Version, Log: d.log, LoopK: d.opt.Config.LoopK, LoopWindow: time.Duration(d.opt.Config.LoopTMinutes) * time.Minute,
		Go: d.goBg, Compare: d.compareWithTeam}
	d.team.Start(ctx)
	vaults := &obsidian.Service{Store: d.store, Log: d.log, Changed: func(id int64, removed bool) {
		op := "vault"
		if removed {
			op = "vault_removed"
		}
		d.bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": op, "vault": id}})
	}}
	d.goBg(func() { vaults.Run(ctx) })
	// Omi memories in 2nd Brain (ADR-128): idle until the user connects Omi
	// in Settings → Omi.
	omiSvc := &omi.Service{Store: d.store, Secret: d.secretStore(omi.SecretItem), DataDir: d.opt.DataDir, Client: &omi.Client{}, Log: d.log,
		Changed: func(nodes []int64) {
			d.bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "omi", "nodes": len(nodes)}})
		}}
	d.goBg(func() { omiSvc.Run(ctx) })
	// Pocket recordings in 2nd Brain (ADR-128 amended 2026-12-19): idle until
	// the user pastes a Pocket API key in Settings → Pocket.
	pocketSvc := &pocket.Service{Store: d.store, Secret: d.secretStore(pocket.SecretItem), DataDir: d.opt.DataDir, Client: &pocket.Client{}, Log: d.log,
		Changed: func() {
			d.bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "pocket"}})
		}}
	d.goBg(func() { pocketSvc.Run(ctx) })
	// Copies of 2nd Brain in the user's vaults (ADR-117): idle until one is
	// switched on.
	copies := d.newBrainCopies()
	d.goBg(func() { copies.Run(ctx) })
	d.goBg(func() { d.watchBrainForCopies(ctx, copies, d.bus.Subscribe(64)) })
	// New project from a template (ADR-065): the person's own list, and their
	// own gh, run only on a click.
	var tpls *templates.Service
	if d.projs != nil {
		file := ""
		if d.opt.DataDir != "" {
			file = filepath.Join(d.opt.DataDir, templates.StateFile)
		}
		tpls = templates.New(&templates.Store{File: file, Log: d.log}, d.projs, d.log)
		tpls.Env = func() []string { return userenv.Environ(d.log) }
		tpls.Ctx = ctx
	}
	d.machines = &machinesAdapter{d: d}
	defer d.machines.close()
	d.join = &joinAdapter{d: d}
	d.join.clearServerScripts()
	defer d.join.close()
	d.orders = newOrderAdapter(d)
	// One 2nd Brain across the user's computers (ADR-118): a round with
	// each computer this one links, every few minutes.
	d.brainShare = d.newBrainShare()
	d.goBg(func() { d.brainShare.home.Run(ctx) })
	d.goBg(func() { d.followFar(ctx) })
	d.orders.resume()
	defer d.orders.close()
	d.load = openLoadLog(d.opt.DataDir)
	d.goBg(func() { d.loadLoop(ctx) })
	d.talks = newTalksAdapter(d)
	defer d.talks.close()
	// The daemon's own port is never shared: a share of the dashboard would
	// put it on the network behind a link instead of a pairing code.
	d.devShare = devshare.New(devshare.Options{Log: d.log, Forbid: func(p int) bool { return p == d.port }})
	defer d.devShare.Close()
	d.liveShare = d.newLiveShare()
	defer d.liveShare.Close()
	// What a move cut short by the last stop left (ADR-137).
	api.ClearMoves(d.opt.DataDir)
	d.api = api.New(api.Deps{
		Store: d.store, Bus: d.bus, Table: d.table, Log: d.log, Hook: hh, CursorHook: ch, BrainHook: &brainHook{d: d, token: rt.Token}, CursorHooks: d.cursorHooks, Version: d.opt.Version, KeepParts: true, Reporter: d, Alerts: d, Morning: d, PhoneLink: d, Telegram: d.tg,
		Status: d.status, InstallHooks: d.installHooks, BypassAccepted: bypassAccepted, AcceptBypass: acceptBypass, ReadRetention: readRetention, KeepTranscripts: keepTranscripts, Storage: d.storageReport, StoragePack: func(ctx context.Context) any { return d.packReport(ctx) }, StartPack: d.startPackAPI, WindowStop: d.windowStopStatus,
		SetComputerName: d.setComputerName,
		SessionMCP:      d.sessionMCP,
		CodexHelper:     d.codexHelper,
		SetCodexHelper:  d.setCodexHelper,
		Resources:       func(ctx context.Context) any { return d.resources(ctx) },
		ResourceHistory: func(since int64) any { return d.resourceHistory(since) },
		Footprint:       func(ctx context.Context, orphans, fresh bool) any { return d.footprint(ctx, orphans, fresh) },
		StopOrphans: func(ctx context.Context, t []api.OrphanTarget, force, skipHeld bool) any {
			return d.stopOrphans(ctx, t, force, skipHeld)
		},
		SystemMemory: func(ctx context.Context, paired bool, front string) any {
			return d.systemMemory(ctx, paired, front)
		},
		EndIdleAgents: func(ctx context.Context, ids []string, front string) any {
			return d.endIdle.endIdleNow(ctx, ids, front)
		},
		RestartEnd:  func(ctx context.Context, id string) any { return d.endIdle.restartEnd(ctx, id) },
		KeepAwake:   d.keepAwakeStatus,
		OpenTabs:    d.tabs.report,
		LatestTabs:  d.tabs.latest,
		PendingTabs: d.tabs,
		UpdateBusy:  d.workingSessions,
		ReapOrphans: func(ctx context.Context) (any, error) { return d.reapOrphans(ctx, true) },
		RateLimitsRecorded: func(ctx context.Context) {
			if d.winStop != nil {
				d.winStop.Check(ctx)
			}
		},
		ActiveLoops: d.activeLoop, IdleAfter: d.opt.IdleAfter, HooksOn: d.hooksOn, ScriptRun: d.scriptRun,
		LoopK: d.det.K, LoopWindow: d.det.Window,
		Token: rt.Token, Shutdown: cancel, Team: d.team, Agents: &agentAdapter{m: d.mgr, d: d}, Queue: d.queue, Neighbours: neighboursAPI{d: d}, Handovers: handoversAPI{d: d}, Board: d.queue, Work: newWorkBoard(d, d.queue), Catalog: &catalogAdapter{d: d}, Setup: &setupAdapter{d: d}, Subscriptions: &subsAdapter{d: d}, PlanShare: d.planShare, OtherApps: d.sessionsFromOtherApps, CodexHistory: d.codexHistory, AgentProcs: d.agentProcsNow,
		Tasks: &boardAdapter{d: d}, Settings: &settingsAdapter{d: d}, Admin: &adminAdapter{d: d}, Update: d.upd,
		ModuleNotify: moduleNotifier{d: d},
		AskGemini:    d.askGemini,
		// Connect on the Second Brain screen and in Settings (ADR-078): the
		// agents' own CLIs, found and run the way a spawned agent is.
		MCP:     d.mcpRegistrar(),
		DataDir: d.opt.DataDir,
		Terminals: &nativeterm.Opener{
			DataDir:   d.opt.DataDir,
			Env:       func() []string { return userenv.Environ(d.log) },
			Preferred: func() string { return d.config().Terminal },
		},
		Editors: &editor.Opener{
			Env:       func() []string { return userenv.Environ(d.log) },
			Preferred: func() string { return d.config().Editor },
		},
		Browsers: &browser.Opener{
			Env: func() []string { return userenv.Environ(d.log) },
		},
		Pairing: d.pairing, LANURL: d.lanURL, Started: d.start, LAN: d, Remote: d, Machines: d.machines, Far: farAPI{d}, Join: d.join, Codes: d.join, Talks: d.talks, Servers: d.join, Orders: d.orders, TelegramVia: d, DevShare: d.devShare, LiveShare: d.liveShare, Secrets: &secretShare{d: d}, Carry: newCarrier(d), BrainSync: d.brainShare,
		Projects: d.projs, Templates: tpls, Shells: &shellAdapter{m: d.mgr, live: d.livePIDs}, GitHub: d.gh,
		Obsidian: vaults, Omi: omiSvc, Pocket: pocketSvc, BrainCopies: copies, Mail: d.mail.Handler(), BrainAuto: &brainAdapter{d: d, eng: d.brain}, BrainBackup: d.brainBackup, InstructionDrafts: d.instr,
		TLDR:              d.newTLDRRunner(),
		BrainHandoffState: d.brainHandoffState,
	})
	srv := &http.Server{Handler: d.markWrites(d.api), ReadHeaderTimeout: 10 * time.Second}
	// Held so LAN access can be switched on later without a restart. The
	// dashboard is the only place a user is when they want it, and telling
	// someone to go and find a terminal is telling them not to bother.
	d.mu.Lock()
	d.srv, d.port = srv, port
	d.mu.Unlock()
	// The Telegram bridge calls the agent manager and the API, so it starts
	// once both exist (ADR-047).
	d.goBg(func() { d.tg.Run(ctx) })
	// Talks resume once the API serves the inbox (ADR-110).
	d.talks.start()
	// What waits for the computer whose bot this one sends through, and the
	// presses that come back (ADR-047, amended 2026-11-27).
	d.goBg(func() { d.runTelegramVia(ctx) })

	// Ingest.
	if !d.opt.DisableIngest {
		root := d.opt.TranscriptRoot
		if root == "" {
			r, err := ingest.DefaultRoot()
			if err != nil {
				return err
			}
			root = r
		}
		d.tail = ingest.New(root, d.rec, d.store, d.log)
		done := d.beginFirstRead(ctx)
		d.tail.FirstRead = done
		d.goBg(func() {
			defer done()
			if err := d.tail.Run(ctx); err != nil {
				d.log.Error("ingest stopped", "component", "ingest", "err", err)
				// Logging alone made a fatal ingest failure invisible: with a
				// read-only ~/.claude the daemon reported healthy, `caprock
				// status` said "backfill done", and the dashboard showed "No
				// sessions yet — start claude in any terminal" forever. Store it
				// so /v1/status, the CLI and the Now screen can all say so.
				if ctx.Err() == nil {
					d.setIngestErr(err)
				}
			}
		})
	}

	// OpenCode, when this machine has it. A second coding agent keeps its own
	// SQLite database with cost and tokens already computed, so the daemon
	// reads it directly rather than installing anything. Its absence is the
	// normal case and is silent: most machines run Claude Code only. OpenCode
	// installed or first run after the daemon started creates the database
	// later, so its absence is looked at again until it appears.
	d.afterMoveRead(ctx, func(begun func()) {
		started := d.startOpenCode(ctx)
		begun()
		if !started && !d.opt.DisableIngest {
			d.awaitOpenCode(ctx, openCodeAwaitEvery)
		}
	})

	// Codex, when this machine has it. Easier to observe than either of the
	// others: it writes one append-only JSONL transcript per session carrying
	// the model, tokens, tool calls and plan limits, so there is nothing to
	// install and no config of someone else's to rewrite. Absence is the
	// normal case and is silent. With the CLI installed it starts even with no
	// transcripts yet: the first rollout may be one a session Caprock starts.
	d.afterMoveRead(ctx, func(begun func()) {
		defer begun()
		d.startCodex(ctx, d.mgr.AgentAvailable(agents.AgentCodex))
	})
	// The data-dir shim and our settings.json commands pointed at this
	// install, off the start path (selfrepair.go).
	d.goBg(d.repairHookPaths)
	// Each subscription's directory (ADR-048): its hooks brought up to date
	// and its transcripts read.
	d.startSubscriptions()

	// DeepSeek Harness, when this machine has it. The same shape as Codex: one
	// zstd JSONL transcript per session under ~/.dsh/sessions, read-only, no
	// shim and no config injection. Absence is the normal case and is silent.
	if !d.opt.DisableIngest {
		dir := d.opt.DeepseekDir
		if dir == "" {
			dir = deepseek.Dir()
		}
		if dir == "off" {
			dir = ""
		}
		if dir != "" {
			if ts, err := deepseek.List(dir); err != nil {
				d.log.Warn("deepseek transcripts found but not readable", "component", "deepseek", "dir", dir, "err", err)
			} else if len(ts) > 0 {
				d.dsIn = deepseek.NewIngester(dir, d.rec, d.log, 5*time.Second)
				d.afterMoveRead(ctx, func(done func()) {
					defer done()
					d.dsIn.FirstRead = done
					if err := d.dsIn.Run(ctx); err != nil && ctx.Err() == nil {
						d.log.Error("deepseek ingest stopped", "component", "deepseek", "err", err)
					}
				})
				d.log.Info("deepseek sessions are being read", "component", "deepseek", "dir", dir, "transcripts", len(ts))
			}
		}
	}

	d.startAntigravity(ctx)

	// Hermes Agent, when this machine has it: one SQLite database with its
	// own per-session cost, read-only, as OpenCode's is (ADR-069). Hermes
	// creates it on its first conversation, so its absence is looked at again
	// until it appears.
	d.afterMoveRead(ctx, func(begun func()) {
		started := d.startHermes(ctx)
		begun()
		if !started && !d.opt.DisableIngest {
			d.awaitHermes(ctx, openCodeAwaitEvery)
		}
	})

	// Cursor, when this machine has its editor: one SQLite database holding
	// every editor chat with Cursor's own cost, read-only (ADR-095). Its CLI
	// is seen through the hooks the user can turn on (/v1/hook/cursor).
	d.afterMoveRead(ctx, func(begun func()) {
		started := d.startCursor(ctx)
		begun()
		if !started && !d.opt.DisableIngest {
			d.awaitCursor(ctx, openCodeAwaitEvery)
		}
	})

	// When the last run stopped, and what was running then — read before the
	// first heartbeat overwrites the one and the first sweep ends the other.
	stoppedAt := d.lastAlive(ctx)
	var running []string
	if stoppedAt > 0 {
		var err error
		if running, err = store.RunningAt(ctx, d.store.DB(), stoppedAt, maxInterrupted); err != nil {
			d.log.Warn("could not read what was running at the last stop", "component", "daemon", "err", err)
		}
	}
	d.goBg(func() { d.heartbeat(ctx) })

	// Idle sweeper (also runs once at start so backfilled history settles immediately).
	_ = d.rec.MarkIdle(ctx, d.opt.IdleAfter, d.opt.EndAfter)
	d.recordInterrupted(ctx, stoppedAt, running)
	// One release check at startup when the user enabled it — so the badge is
	// right on the first page load rather than a day later. Detached and
	// best-effort: a network failure must never delay or break startup.
	checks := d.config().UpdateChecks
	if checks {
		d.goBg(func() {
			cctx, ccancel := context.WithTimeout(ctx, 10*time.Second)
			defer ccancel()
			if err := d.upd.Check(cctx, false); err != nil {
				d.log.Debug("release check failed", "component", "update", "err", err)
			}
		})
	}
	d.goBg(func() { d.updateLoop(ctx) })
	// Telemetry from spawned Gemini sessions. Started unconditionally: the
	// directory appears when the first Gemini session is spawned, and a sweep
	// over a directory that does not exist is a no-op rather than an error.
	d.gemIn = gemini.NewIngester(filepath.Join(d.opt.DataDir, "gemini"), d.rec, d.log)
	d.afterMove(ctx, func() { d.gemIn.Run(ctx) })
	// Sessions reattached above are watched again the way a spawn starts
	// watching them; here, once the Gemini ingester exists.
	d.relink(ctx, reattached)
	d.endDone.reattached(reattached)
	d.goBg(func() { d.endIdle.run(ctx) })

	d.goBg(func() { d.sweep(ctx) })
	d.startKeepAwake(ctx)
	d.loadReportState(ctx)
	d.goBg(func() { d.weeklyLoop(ctx) })
	d.goBg(func() { d.morningLoop(ctx) })
	d.afterMove(ctx, func() { d.backfillToolLinks(ctx) })
	d.afterMove(ctx, func() { d.repairEmptyText(ctx) })
	d.afterMove(ctx, func() {
		d.backfillCompactions(ctx)
		d.compactionStatsLoop(ctx)
	})
	d.afterMove(ctx, func() { d.backfillPRs(ctx) })
	d.afterMove(ctx, func() { d.backfillBranches(ctx) })
	d.afterMove(ctx, func() { d.fillToolFields(ctx) })
	// Idle-time housekeeping: the data-directory sweep and the daily storage
	// measurement (cleanup.go). Nothing on a fixed timer reads the whole file.
	d.activity.Store(time.Now().UnixMilli())
	d.goBg(func() { d.idleLoop(ctx) })
	// The database's short housekeeping steps, whenever writes pause
	// (maintain.go).
	d.goBg(func() { d.maintainLoop(ctx) })
	d.goBg(func() { d.resourceLoop(ctx) })
	d.goBg(func() { d.machineWatchLoop(ctx) })
	d.goBg(func() { d.ioLoop(ctx) })
	d.goBg(func() { d.otherAppsNamesLoop(ctx) })
	if d.config().RetentionDays > 0 {
		d.afterMove(ctx, func() { d.pruneLoop(ctx) })
	}

	d.goBg(func() { d.moveEvents(ctx) })
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	// The all-time aggregates take a second or more on a large database; work
	// them out now so the first screen opened finds them cached.
	d.goBg(func() {
		d.dbStatus()
		d.api.Warm(ctx)
	})

	// The second listener, when the user asked for one.
	//
	// A named private address, never 0.0.0.0: that would accept on every
	// interface this machine has now or gains later — a VPN coming up, a
	// container bridge, a tethered phone — and none of those is what anyone
	// agreed to. Binding one address makes the promise checkable, and it is
	// the address the pairing screen shows.
	//
	// A failure here is reported and survived rather than fatal. The dashboard
	// on loopback is the product; a tablet is an extra, and refusing to start
	// because the wifi is off would be the wrong trade.
	if d.lanIP != nil {
		lanLn, err := net.Listen("tcp", net.JoinHostPort(d.lanIP.String(), strconv.Itoa(port)))
		if err != nil {
			d.log.Warn("LAN access requested but the address could not be bound",
				"component", "daemon", "addr", d.lanIP.String(), "err", err)
			// No listener means no way in, so take the invitation off the
			// screen too rather than showing an address nothing answers on.
			d.lanURL, d.pairing = "", nil
		} else {
			go func() {
				if err := srv.Serve(lanLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
					d.log.Warn("LAN listener stopped", "component", "daemon", "err", err)
				}
			}()
			d.log.Info("also listening on the local network — devices must pair before they get in",
				"component", "daemon", "url", d.lanURL)
			d.mu.Lock()
			// Held like EnableLAN holds it, so Turn off closes this listener
			// too: without it, access turned on at startup could not be
			// turned off, and turning it on again failed on a bound port.
			d.lanLn = lanLn
			d.listenAlternateLocked(ctx)
			d.mu.Unlock()
		}
	}

	// Access from anywhere, if it was left on: unlike the LAN listener this is
	// remembered, because the machine it is for is the one nobody sits at
	// (ADR-058). A failure is logged and survived.
	d.startRemoteFromSettings(ctx)
	d.startLiveShare(ctx)

	d.log.Info("caprock daemon listening", "component", "daemon", "url", d.url, "data_dir", d.opt.DataDir, "version", d.opt.Version)
	// enableHive logs which hive is in force (whether it came from --hive or from
	// the dashboard), so a detached daemon has a record of what it orchestrates.
	if d.opt.OnReady != nil {
		d.opt.OnReady(d.url)
	}

	select {
	case <-ctx.Done():
	case err := <-errc:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	d.mgr.Shutdown()
	d.api.Close()
	shutdownCtx, c2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer c2()
	_ = srv.Shutdown(shutdownCtx)
	sub.Unsubscribe()
	return nil
}

// bgStopWithin bounds how long shutdown waits for the background goroutines.
// They all stop on their context; the bound only keeps a stuck one from
// holding the process open, and it is logged when it is reached.
const bgStopWithin = 15 * time.Second

// goBg runs f on a goroutine run waits for before closing the database.
func (d *Daemon) goBg(f func()) {
	d.bg.Add(1)
	go func() {
		defer d.bg.Done()
		f()
	}()
}

// waitBackground waits for goBg's goroutines and Second Brain's loop.
func (d *Daemon) waitBackground(within time.Duration) {
	done := make(chan struct{})
	go func() {
		d.bg.Wait()
		if d.brain != nil {
			d.brain.Wait()
		}
		if d.instr != nil {
			d.instr.Wait()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(within):
		d.log.Warn("background work still running at shutdown; closing the database anyway",
			"component", "daemon", "waited", within.String())
	}
}

func (d *Daemon) repoCwd() string {
	if d.opt.RepoCwd != "" {
		return d.opt.RepoCwd
	}
	wd, _ := os.Getwd()
	return wd
}

// hiveState returns the board and orchestrator under the lock that guards them.
// Both are nil until the task runner is enabled, and both are written from the
// request goroutine that enables it — so every read outside enableHive goes
// through here rather than touching the fields.
func (d *Daemon) hiveState() (*board.Board, *orchestrator.Orchestrator) {
	d.hiveMu.RLock()
	defer d.hiveMu.RUnlock()
	return d.board, d.orch
}

// enableHive builds the board and the orchestrator over a hive directory and
// installs them on the daemon. It is called once at startup when `--hive` was
// given, and again from POST /v1/hive when the user turns the task runner on
// from the dashboard — nothing here needs the process to restart: the store,
// bus, session manager and logger it wires together are all already running,
// and the API resolves the board per request through boardAdapter.
//
// Turning it on twice is refused rather than silently rebuilt: a second board
// over a different directory would leave the first one's router running against
// task files nobody is looking at.
func (d *Daemon) enableHive(ctx context.Context, hiveDir, repoCwd string) error {
	if hiveDir == "" {
		return errors.New("hive directory is required")
	}
	abs, err := filepath.Abs(hiveDir)
	if err != nil {
		return fmt.Errorf("resolve hive directory: %w", err)
	}
	hiveDir = abs
	if repoCwd != "" {
		if abs, err := filepath.Abs(repoCwd); err == nil {
			repoCwd = abs
		}
	}
	d.hiveMu.Lock()
	if d.board != nil {
		cur := d.opt.HiveDir
		d.hiveMu.Unlock()
		return fmt.Errorf("the task runner is already on (hive: %s)", cur)
	}
	d.hiveMu.Unlock()

	h, err := hive.Open(hiveDir)
	if err != nil {
		return fmt.Errorf("open hive: %w", err)
	}
	// A fresh hive was three empty directories. Seeding it with a README makes
	// the directory explain itself; it is a no-op on a hive that already has
	// one, so it never touches a user's work.
	if err := h.Seed(); err != nil {
		d.log.Warn("seed hive", "component", "board", "err", err)
	}
	b := board.New(h, d.store, d.bus, d.log)
	if err := b.Rescan(ctx); err != nil {
		d.log.Warn("hive rescan", "component", "board", "err", err)
	}
	b.RepoCwd = repoCwd
	d.hiveMu.Lock()
	d.opt.HiveDir, d.opt.RepoCwd = hiveDir, repoCwd
	d.hiveMu.Unlock()
	o := orchestrator.New(h, d.store, d.mgr, d.repoCwd(), d.log)
	// The router/kick goroutines must run under the daemon-lifetime context,
	// not the per-request context that started them (which is cancelled the
	// moment the handler returns).
	o.BaseCtx = d.baseCtx
	// Wire the router's verification step to the board without an import cycle:
	// the daemon owns both, so a closure over board.VerifyTask is the seam.
	o.Verify = func(ctx context.Context, taskID string) error {
		_, err := b.VerifyTask(ctx, taskID)
		return err
	}
	o.OverBudget = b.OverBudget
	// The router must be able to actually stop a session it spawned: parking
	// an over-budget task in a file does not halt the process that is
	// spending. Only sessions Caprock owns are reachable here (rule 7) —
	// agents.Manager refuses anything else.
	mgr := d.mgr
	o.Signal = func(sessionID, action string) error {
		return mgr.Signal(sessionID, ptyman.Signal(action))
	}

	d.hiveMu.Lock()
	d.board, d.orch = b, o
	d.hiveMu.Unlock()
	d.log.Info("task runner enabled", "component", "board", "hive", hiveDir, "repo", d.repoCwd())
	return nil
}

// URL returns the bound base URL (after start).
func (d *Daemon) URL() string { return d.url }

func (d *Daemon) observeLoops(ctx context.Context, sub *bus.Subscriber) {
	for {
		select {
		case <-ctx.Done():
			return
		case f, ok := <-sub.C:
			if !ok {
				return
			}
			if f.Type != bus.FrameEvent {
				continue
			}
			ev, ok := f.Data.(event.Event)
			if !ok {
				continue
			}
			d.activity.Store(time.Now().UnixMilli())
			// Backfilled history must not raise alerts about loops long over.
			if time.Since(ev.Ts) > d.det.Window {
				continue
			}
			if a := d.det.Observe(ev); a != nil {
				d.priceLoop(ctx, a)
				d.mu.Lock()
				d.alerts[a.SessionID] = a
				d.mu.Unlock()
				d.log.Warn("loop detected", "component", "loop", "session_id", a.SessionID, "tool", a.Tool, "count", a.Count, "sample", a.Sample)
				d.bus.Publish(bus.Frame{Type: bus.FrameAlert, Data: a})
				d.maybeAutoPause(a.SessionID)
			}
		}
	}
}

// priceLoop fills in what a loop's repeated calls paid to re-read the
// conversation, and what they would have paid inside a subagent.
//
// The tax is the sum of each call's context at cache-read rates and nothing
// else. It is not "what the loop cost": that figure has been tried twice and
// was wrong both times, because a loop's window is mostly the useful work
// happening beside it (rule 6). This term is attributable to these calls
// exactly.
//
// It fails quiet. An alert that cannot be priced -- no pricing table, no usage
// on the turns, an unknown model -- keeps its zero fields and the UI omits the
// figure rather than printing a $0.00 that reads as "this was free".
func (d *Daemon) priceLoop(ctx context.Context, a *loop.Alert) {
	if d.store == nil || d.table == nil {
		return
	}
	calls, _, err := store.LoopTaxCalls(ctx, d.store.DB(), a.SessionID, a.FirstTs, a.LastTs)
	if err != nil || len(calls) == 0 {
		return
	}
	priced, prices := contexttax.PriceSeries(store.TimedCalls(calls), d.table)
	if len(priced) == 0 {
		return
	}
	a.TaxUSD = contexttax.TaxOf(priced, prices)
	a.IsolatedUSD = contexttax.Isolate(priced, prices, 0).Isolated
	a.TaxPricedCalls = len(priced)
}

// stopDecision answers a worker's Stop hook: it resolves the payload's session
// to its hive agent and current task, then asks the board whether to force the
// worker to continue (non-empty inbox) or let it stop. Returns the decision JSON
// (nil ⇒ allow stop). This is the composed Decide closure, made a method so the
// resolve → StopDecision chain is testable end to end.
func (d *Daemon) stopDecision(ctx context.Context, p hookd.Payload) []byte {
	b, orch := d.hiveState()
	if b == nil {
		return nil
	}
	agentID := p.AgentID
	if agentID == "" && orch != nil {
		agentID = orch.AgentIDForSession(p.SessionID)
	}
	// The task id arms the per-(session,task) forced-continue guard (N=10, then
	// escalate). Without it the guard is inert.
	taskID := ""
	if orch != nil {
		taskID = orch.TaskForAgent(agentID)
	}
	return b.StopDecision(ctx, p.SessionID, agentID, taskID)
}

// maybeAutoPause pauses a looping session only when auto-pause is enabled AND
// the session is one Caprock spawned — we never signal a process we did not start
// (.ai/05-orchestration.md). Returns whether it paused (for tests).
func (d *Daemon) maybeAutoPause(sessionID string) bool {
	d.mu.Lock()
	autoPause := d.config().AutoPause
	d.mu.Unlock()
	if !autoPause {
		return false
	}
	if _, owned := d.mgr.Get(sessionID); !owned {
		return false
	}
	if err := d.mgr.Signal(sessionID, ptyman.SignalPause); err != nil {
		return false
	}
	d.log.Warn("auto-paused looping owned session", "component", "loop", "session_id", sessionID)
	d.bus.Publish(bus.Frame{Type: bus.FrameAlert, Data: map[string]any{"kind": "auto_paused", "session_id": sessionID}})
	return true
}

// activeLoop returns the session's alert if it is still within the detector window.
func (d *Daemon) activeLoop(sessionID string) *loop.Alert {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.alerts[sessionID]
	if a == nil {
		return nil
	}
	if time.Since(a.LastTs) > d.det.Window {
		delete(d.alerts, sessionID)
		return nil
	}
	return a
}

func (d *Daemon) pruneLoop(ctx context.Context) {
	prune := func() {
		// The goroutine is gated on RetentionDays > 0 at startup, but this closure
		// re-reads the config live. If retention ever reached 0 at runtime,
		// AddDate(0,0,0) is *now* and PruneEventsBefore would delete the entire
		// event history. No runtime writer exists today, so this is unreachable —
		// and it stays one refactor away from catastrophic without this line.
		days := d.config().RetentionDays
		if days <= 0 {
			return
		}
		before := d.rec.Now().AddDate(0, 0, -days).UnixMilli()
		var n int64
		if err := d.store.WithTx(ctx, func(q store.Querier) error {
			var e error
			n, e = store.PruneEventsBefore(ctx, q, before)
			return e
		}); err != nil {
			d.log.Warn("event prune", "component", "daemon", "err", err)
			return
		}
		if n > 0 {
			d.log.Info("pruned old events", "component", "daemon", "removed", n, "retention_days", days)
		}
	}
	prune() // once at start
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			prune()
		}
	}
}

// toolLinkBatch is how many unlinked rows one backfill pass claims.
//
// The cost of a batch is dominated by the transcripts it opens, not by the row
// count: each pass re-walks the project tree for the sessions it touches, so
// SMALLER batches are slower overall, not faster. Measured on the owner's
// database (53967 unlinked rows, 1560 transcripts, 1 GB, 2026-08-23): 2000 →
// 48s, 10000 → 30s. The batch is therefore sized to amortise the walk, and it
// is bounded only so a kill costs one batch of work rather than the whole scan.
const toolLinkBatch = 10000

// backfillToolLinks recovers the historical tool→turn linkage in the
// background, after the daemon is already serving.
//
// WHY IT IS NOT PART OF STARTUP. It was, while it only looked at tool calls
// that named a file — a few hundred rows and about 3 seconds on the owner's
// database. Widening it to pathless calls (OQ-10) turned that into 53967 rows
// across a 1 GB transcript tree, measured at 34 seconds end to end. Thirty-four
// seconds before the port opens reads as a hang on the first `caprock up` after
// an upgrade, and the thing it is repairing is a historical report, not
// anything the daemon needs in order to serve. So it runs detached: the
// dashboard is up immediately, the breakdown fills in behind it, and a machine
// that is killed halfway resumes instead of starting over.
//
// The cursor is committed after every batch, so the worst case a kill can cost
// is one batch of work — never the whole scan, and never a wrong link, because
// a tool_use id resolves to exactly one message id (see BackfillToolMessageIDs).
// repairEmptyText fills the prose of assistant turns stored before parser v4
// kept a response's later lines, once, in the background
// (ingest.RepairEmptyAssistantText). Best-effort: on failure the flag stays
// set and the next start tries again.
func (d *Daemon) repairEmptyText(ctx context.Context) {
	if v, _ := d.store.GetMeta(ctx, store.MetaEmptyTextRepairPending); v != "1" {
		return
	}
	start := time.Now()
	n, err := ingest.RepairEmptyAssistantText(ctx, d.store.DB(), d.log)
	if err != nil {
		d.log.Warn("could not fill assistant text from transcripts", "component", "ingest", "err", err)
		return
	}
	_ = d.store.SetMeta(ctx, store.MetaEmptyTextRepairPending, "0")
	d.log.Info("filled assistant text dropped with a response's later lines", "component", "ingest",
		"events", n, "took", time.Since(start).Round(time.Millisecond).String())
}

// backfillCompactions adds the compaction boundaries of transcripts read
// before parser v5, once, in the background.
func (d *Daemon) backfillCompactions(ctx context.Context) {
	if v, _ := d.store.GetMeta(ctx, store.MetaCompactBackfillPending); v != "1" {
		return
	}
	start := time.Now()
	n, err := ingest.BackfillCompactions(ctx, d.store.DB(), d.log)
	if err != nil {
		d.log.Warn("could not read compactions from transcripts", "component", "ingest", "err", err)
		return
	}
	_ = d.store.SetMeta(ctx, store.MetaCompactBackfillPending, "0")
	d.log.Info("read compactions from transcripts", "component", "ingest",
		"events", n, "took", time.Since(start).Round(time.Millisecond).String())
}

// compactionStatsInterval is how often compaction_stats takes the calls
// made since its last pass (rollup.RefreshCompactionStats).
const compactionStatsInterval = time.Minute

// compactionStatsLoop keeps what each compaction cost and saved current: the
// first start after migration 0077 fills a row for every stored boundary,
// reads the summaries' lengths back from the transcripts and prices them
// (meta compaction_stats_backfilled), then each minute counts the calls
// made since. After backfillCompactions, so its boundaries are in.
func (d *Daemon) compactionStatsLoop(ctx context.Context) {
	if v, _ := d.store.GetMeta(ctx, store.MetaCompactionStatsBackfilled); v != "1" {
		start := time.Now()
		n, err := BackfillCompactionStats(ctx, d.rec, d.store.DB())
		switch {
		case err != nil && ctx.Err() == nil:
			d.log.Warn("could not fill compaction stats", "component", "rollup", "err", err)
		case err == nil:
			_ = d.store.SetMeta(ctx, store.MetaCompactionStatsBackfilled, "1")
			d.log.Info("filled compaction stats", "component", "rollup", "summaries", n,
				"took", time.Since(start).Round(time.Millisecond).String())
		}
	}
	t := time.NewTicker(compactionStatsInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := d.rec.RefreshCompactionStats(ctx); err != nil && ctx.Err() == nil {
				d.log.Warn("compaction stats", "component", "rollup", "err", err)
			}
		}
	}
}

// BackfillCompactionStats is the one-time fill of compaction_stats: a row
// for every stored boundary, the summaries' lengths read back from the
// transcripts, then every row priced. It returns how many summaries it read.
// Idempotent: a second run finds every row made and every summary read.
func BackfillCompactionStats(ctx context.Context, rec *rollup.Recorder, db *sql.DB) (int, error) {
	if _, err := rec.RefreshCompactionStats(ctx); err != nil {
		return 0, err
	}
	n, err := ingest.BackfillCompactionSummaries(ctx, db)
	if err != nil {
		return n, err
	}
	_, err = rec.RefreshCompactionStats(ctx)
	return n, err
}

// backfillPRs fills session_prs from the `gh pr` commands stored before
// migration 0035, once, in the background. On a copy of the owner's database
// the scan reads ~1,000 rows by a LIKE over Bash results, ~3 s cold.
func (d *Daemon) backfillPRs(ctx context.Context) {
	if v, _ := d.store.GetMeta(ctx, store.MetaPRsBackfilled); v == "1" {
		return
	}
	n := 0
	err := store.PRToolPosts(ctx, d.store.DB(), func(sid string, ts int64, payload []byte) error {
		pr, ok := gitremote.FromToolPost(payload)
		if !ok {
			return nil
		}
		n++
		return store.RecordPR(ctx, d.store.DB(), store.PRAction{SessionID: sid, URL: pr.URL, Number: pr.Number,
			Title: pr.Title, Action: pr.Action, Ts: ts})
	})
	if err != nil {
		d.log.Warn("could not read pull requests from history", "component", "daemon", "err", err)
		return
	}
	_ = d.store.SetMeta(ctx, store.MetaPRsBackfilled, "1")
	if n > 0 {
		d.log.Info("read pull requests from history", "component", "daemon", "commands", n)
	}
}

// backfillBranches fills session_branches from the `git push` results stored
// before migration 0084, once, in the background: the same LIKE scan over
// Bash results as backfillPRs.
func (d *Daemon) backfillBranches(ctx context.Context) {
	if v, _ := d.store.GetMeta(ctx, store.MetaBranchesBackfilled); v == "1" {
		return
	}
	n := 0
	err := store.PushToolPosts(ctx, d.store.DB(), func(sid string, ts int64, payload []byte) error {
		branch, ok := gitremote.PushFromToolPost(payload)
		if !ok {
			return nil
		}
		n++
		return store.RecordPush(ctx, d.store.DB(), sid, branch, ts)
	})
	if err != nil {
		d.log.Warn("could not read pushed branches from history", "component", "daemon", "err", err)
		return
	}
	_ = d.store.SetMeta(ctx, store.MetaBranchesBackfilled, "1")
	if n > 0 {
		d.log.Info("read pushed branches from history", "component", "daemon", "pushes", n)
	}
}

func (d *Daemon) backfillToolLinks(ctx context.Context) {
	cur, _ := d.store.GetMeta(ctx, store.MetaToolLinkCursor)
	if cur == store.ToolLinkDone {
		return
	}
	after, _ := strconv.ParseInt(cur, 10, 64)
	var total int
	start := time.Now()
	for {
		if ctx.Err() != nil {
			return
		}
		n, last, err := ingest.BackfillToolMessageIDs(ctx, d.store.DB(), d.log, after, toolLinkBatch)
		if err != nil {
			// Degraded, not fatal: the affected rows report as unattributed and
			// the breakdown says so. The cursor is left where it was so the
			// next start retries this batch.
			d.log.Warn("could not link historical tool calls to their turns; some spend reports as unattributed",
				"component", "ingest", "err", err)
			return
		}
		total += n
		if last <= after {
			// No row past the cursor: the backfill is complete. Recorded as a
			// sentinel so later starts skip the scan entirely.
			_ = d.store.SetMeta(ctx, store.MetaToolLinkCursor, store.ToolLinkDone)
			if total > 0 {
				d.log.Info("linked historical tool calls to their turns",
					"component", "ingest", "events", total, "took", time.Since(start).Round(time.Millisecond))
			}
			return
		}
		after = last
		if err := d.store.SetMeta(ctx, store.MetaToolLinkCursor, strconv.FormatInt(after, 10)); err != nil {
			d.log.Warn("could not record tool-link backfill progress", "component", "ingest", "err", err)
			return
		}
	}
}

// fillToolFields fills tool_fields for the tool calls stored before it
// (migration 0070), newest first, in small steps with a rest between them, so
// an upgrade never waits on it: until a call is filled, the Tools screen and
// the subagent rows read it from its payload as before. On a 2 GB database
// it is the reading that took 15 s when it ran inside the migration.
func (d *Daemon) fillToolFields(ctx context.Context) {
	start := time.Now()
	n, err := d.store.FillToolFields(ctx, toolFieldsWindow, compactPause)
	if err != nil {
		if ctx.Err() == nil {
			// Degraded, not wrong: the pending calls keep being read from
			// their payloads, and the next start resumes.
			d.log.Warn("could not fill tool_fields for older tool calls; resumed at the next start",
				"component", "store", "err", err)
		}
		return
	}
	if n > 0 {
		d.log.Info("filled tool_fields for older tool calls", "component", "store",
			"events", n, "took", time.Since(start).Round(time.Millisecond))
	}
}

// toolFieldsWindow is how many event ids one fillToolFields step reads.
const toolFieldsWindow = 1000

func (d *Daemon) sweep(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := d.rec.MarkIdle(ctx, d.opt.IdleAfter, d.opt.EndAfter); err != nil {
				d.log.Warn("idle sweep", "component", "daemon", "err", err)
			}
		}
	}
}

// Status is /v1/status.
type Status struct {
	Version string `json:"version"`
	// APILevel is version.APILevel: what a client compares against the
	// minimum it needs, instead of parsing Version.
	APILevel int `json:"api_level"`
	// Platform is GOOS/GOARCH — the first thing a bug report needs and the
	// last thing anyone remembers to include.
	Platform  string `json:"platform"`
	PID       int    `json:"pid"`
	StartedAt int64  `json:"started_at"`
	UptimeS   int64  `json:"uptime_s"`
	URL       string `json:"url"`
	DataDir   string `json:"data_dir"`
	// Executable is the caprock binary this daemon runs from, in the form
	// that survives an upgrade (stableExecutable): what Settings → Use
	// Caprock from your agents puts in the MCP command when `caprock` is not
	// on the PATH (ADR-078).
	Executable string `json:"executable,omitempty"`
	// Teams is present only on a computer that joined a Caprock Teams
	// server (ADR-120); the dashboard shows its Teams section from it.
	Teams   *team.View    `json:"teams,omitempty"`
	Pricing PricingStatus `json:"pricing"`
	Ingest  *ingest.Stats `json:"ingest,omitempty"`
	// ReadingHistory is true while any agent's first read of what this
	// computer holds has not ended, where Ingest.BackfillDone speaks of
	// Claude Code's alone. Until then a total leaves sessions out.
	ReadingHistory bool `json:"reading_history,omitempty"`
	// IngestError is the terminal error that stopped transcript ingest, when
	// one happened (a read-only ~/.claude, a vanished transcript root). Empty
	// while ingest is running. Without it the daemon looked healthy while
	// capturing nothing, and the dashboard told the user to start `claude` and
	// wait for sessions that could never arrive.
	IngestError string `json:"ingest_error,omitempty"`
	// EventsMove is how far the move of migration 0073 has come; absent once
	// every event is in place.
	EventsMove *MoveStatus `json:"events_move,omitempty"`
	// UpgradeCopySkipped says an upgrade went on without the copy of the
	// database Open keeps before it (store.CopySkipped): no older Caprock
	// opens this database again. Reported for as long as the copy would
	// have been kept (upgradeCopyKeep).
	UpgradeCopySkipped *store.CopySkip `json:"upgrade_copy_skipped,omitempty"`
	Hooks              *hooks.Status   `json:"hooks,omitempty"`
	// ClaudeBypassAccepted says the user accepted Claude Code's one-time
	// bypass warning, so a bypass session starts without it (ADR-041).
	ClaudeBypassAccepted bool `json:"claude_bypass_accepted"`
	UIBuilt              bool `json:"ui_built"`
	ClaudeAvailable      bool `json:"claude_available"`
	// ShellEnv says whether sessions Caprock starts get the user's login-shell
	// environment or, because it could not be read, the daemon's own — the
	// difference between a spawned session finding gcloud and not (FB-033).
	ShellEnv userenv.State `json:"shell_env"`
	// GeminiAvailable says the Gemini CLI is on PATH, so the new-session
	// dialog offers an agent the machine actually has rather than a choice
	// that fails on click.
	GeminiAvailable bool `json:"gemini_available"`
	// CodexAvailable and OpenCodeAvailable say the same of those CLIs, found on
	// the login shell's PATH or where their installers put them.
	CodexAvailable    bool `json:"codex_available"`
	OpenCodeAvailable bool `json:"opencode_available"`
	// GrokAvailable says the same of xAI's Grok Build CLI (ADR-046).
	GrokAvailable bool `json:"grok_available"`
	// OpenCodeVersion is the version of the OpenCode a new session would
	// start ("2.0.26"), absent while unknown. OpenCode 1 and 2 take different
	// flags, and the New session dialog words a mode by what it becomes.
	OpenCodeVersion string `json:"opencode_version,omitempty"`
	// OpenCode reports what the second agent's reader is doing, or is absent
	// when OpenCode is not installed. Without it there was no way to tell
	// whether a machine that runs OpenCode was having those sessions read:
	// the dashboard shows them mixed in with Claude Code's, so their absence
	// looks the same as having none.
	OpenCode *opencode.Stats `json:"opencode,omitempty"`
	// Codex reports the third agent's reader on the same terms, and is absent
	// when the machine has no Codex transcripts.
	Codex *codex.Stats `json:"codex,omitempty"`
	// Deepseek reports the DeepSeek Harness reader on the same terms, and is
	// absent when the machine has no DSH transcripts.
	Deepseek *deepseek.Stats `json:"deepseek,omitempty"`
	// Antigravity reports the Antigravity reader, and is absent while this
	// computer has none of its conversations.
	Antigravity *antigravity.Stats `json:"antigravity,omitempty"`
	// Hermes reports the Hermes Agent reader on the same terms, and is absent
	// when the machine has no Hermes database (ADR-069).
	Hermes *hermes.Stats `json:"hermes,omitempty"`
	// HermesAvailable says the hermes CLI is installed, so New agent offers it.
	HermesAvailable bool `json:"hermes_available"`
	// Cursor reports the Cursor editor reader, absent when the machine has no
	// Cursor database (ADR-095).
	Cursor *cursor.Stats `json:"cursor,omitempty"`
	// CursorAvailable says Cursor's CLI, cursor-agent, is installed.
	CursorAvailable bool `json:"cursor_available"`
	OwnedActive     int  `json:"owned_active"`
	Orchestration   bool `json:"orchestration"`
	// Memory reports how many repositories have enough history to hand a new
	// session what was left there. A feature that acts before you type is one
	// nobody can see working, so the status screen says whether it can.
	Memory MemoryStatus `json:"memory"`
	// Hive is the orchestration directory in force, and Repo the checkout its
	// workers operate on. Both empty when orchestration is off. Without them
	// there was no way — CLI, API or log — to ask which hive a running daemon
	// had been started with.
	Hive string `json:"hive,omitempty"`
	Repo string `json:"repo,omitempty"`
	// SuggestedHive and SuggestedRepo are what POST /v1/hive would use if it were
	// called with no body — the defaults the dashboard shows for confirmation
	// before turning the runner on. Present only while orchestration is off.
	SuggestedHive string `json:"suggested_hive,omitempty"`
	SuggestedRepo string `json:"suggested_repo,omitempty"`
	LoopK         int    `json:"loop_k"`
	LoopTMin      int    `json:"loop_t_minutes"`
	ActiveLoops   int    `json:"active_loops"`
	Events        int64  `json:"events"`
	RetentionDays int    `json:"retention_days"`
	// Interrupted is the sessions the last stop of Caprock (or of the
	// machine) cut off and nobody has continued yet. Absent when there are
	// none (FB-038).
	Interrupted *Interrupted `json:"interrupted,omitempty"`
	// Desktop is the Claude desktop app's own plan usage, when it has any on
	// this machine. Omitted entirely otherwise — most people do not use it.
	Desktop *desktop.Reading `json:"desktop,omitempty"`
	// CompressOffer is the sidebar's hint to turn Compress tool output on,
	// copied from the cached storage measurement; absent while the switch is
	// on, once anything is compressed, or before the first measurement.
	CompressOffer *CompressOffer `json:"compress_offer,omitempty"`
}

// PricingStatus summarizes the table in force.
type PricingStatus struct {
	Version      string `json:"version"`
	Source       string `json:"source"`
	FetchedAt    string `json:"fetched_at"`
	UserOverride bool   `json:"user_override"`
	Models       int    `json:"models"`
}

// MemoryStatus is what the handoff can do on this machine: how many
// repositories it could speak for, and since when.
type MemoryStatus struct {
	// Repos and Since describe the handoff: how many folders it can speak for,
	// and the oldest passage recent enough to be handed over.
	Repos int    `json:"repos"`
	Since string `json:"since,omitempty"`
	// Held is when the oldest passage Caprock still has was written — the whole
	// corpus, not the fortnight the handoff reaches. The search screen spans
	// all of it, and using the handoff's date there would understate what is
	// searchable by a month.
	Held string `json:"held,omitempty"`
	// HoldoutPct is the share of handoffs held back to measure them, and
	// Served / Withheld how each group has done so far: how many sessions,
	// how many reached a first edit, and the median minutes and tool calls to
	// get there. Absent until a session has been counted in either group.
	HoldoutPct int                 `json:"holdout_pct,omitempty"`
	Served     *store.HandoffGroup `json:"served,omitempty"`
	Withheld   *store.HandoffGroup `json:"withheld,omitempty"`
}

func (d *Daemon) status(ctx context.Context) any {
	b, _ := d.hiveState()
	st := Status{
		Version: d.opt.Version, APILevel: version.APILevel, Platform: runtime.GOOS + "/" + runtime.GOARCH, PID: os.Getpid(), StartedAt: d.start.UnixMilli(), UptimeS: int64(time.Since(d.start).Seconds()),
		URL: d.url, DataDir: d.opt.DataDir, Executable: stableExecutable(), UIBuilt: api.UIBuilt(),
		Pricing: PricingStatus{Version: d.table.Version, Source: d.table.Source, FetchedAt: d.table.FetchedAt, UserOverride: d.table.UserOverride, Models: len(d.table.Models)},
		LoopK:   d.det.K, LoopTMin: int(d.det.Window / time.Minute),
		OpenCode:        d.openCodeStats(),
		Codex:           d.codexStats(),
		Deepseek:        d.deepseekStats(),
		Antigravity:     d.antigravityStats(),
		Hermes:          d.hermesStats(),
		HermesAvailable: d.mgr.AgentAvailable(agents.AgentHermes),
		Cursor:          d.cursorStats(),
		CursorAvailable: d.mgr.AgentAvailable(agents.AgentCursor),
		ClaudeAvailable: d.mgr.ClaudeAvailable(), GeminiAvailable: d.mgr.GeminiAvailable(), OwnedActive: len(d.mgr.OwnedRunning()),
		CodexAvailable: d.mgr.AgentAvailable(agents.AgentCodex), OpenCodeAvailable: d.mgr.AgentAvailable(agents.AgentOpenCode),
		OpenCodeVersion: d.mgr.OpenCodeVersion(),
		GrokAvailable:   d.mgr.AgentAvailable(agents.AgentGrok),
		ShellEnv:        userenv.Current(),
		Orchestration:   b != nil,
	}
	if b != nil {
		d.hiveMu.RLock()
		st.Hive = d.opt.HiveDir
		d.hiveMu.RUnlock()
		st.Repo = d.repoCwd()
	} else {
		// With the runner off, the dashboard has to propose a hive and name the
		// repo it would work on before asking anyone to confirm. Both were only
		// knowable from the command line, so the screen could offer a command to
		// copy and nothing else. These are suggestions, not state: nothing is
		// created until POST /v1/hive.
		st.SuggestedHive, st.SuggestedRepo = suggestedHive(), d.repoCwd()
	}
	if d.tail != nil {
		s := d.tail.Stats()
		st.Ingest = &s
	}
	st.ReadingHistory = d.reads.going()
	if err := d.ingestError(); err != nil {
		st.IngestError = err.Error()
	}
	// What the database says comes from a snapshot renewed in the
	// background (statusdb.go): this answer never waits on a query.
	db := d.dbStatus()
	st.Memory = db.mem
	st.Memory.HoldoutPct = d.config().MemoryHoldoutPct
	st.EventsMove = db.move
	if c := db.copySkipped; c != nil && time.Since(time.UnixMilli(c.At)) < upgradeCopyKeep {
		st.UpgradeCopySkipped = c
	}
	st.Interrupted = db.interrupted
	if db.eventsOK {
		st.Events = db.events
	}
	// Read on request from a file the machine already has: no storage, no
	// polling, and absence is a normal answer rather than an error.
	if r, err := desktop.Latest(); err == nil {
		st.Desktop = &r
	}
	if p, err := hooks.DefaultSettingsPath(); err == nil {
		if hs, err := hooks.StatusFor(d.opt.DataDir, p); err == nil {
			st.Hooks = &hs
		}
		st.ClaudeBypassAccepted, _ = hooks.BypassAccepted(p)
	}
	d.mu.Lock()
	st.ActiveLoops = len(d.alerts)
	d.mu.Unlock()
	st.RetentionDays = d.config().RetentionDays
	st.CompressOffer = d.compressOffer()
	if d.team != nil {
		if v, err := d.team.View(ctx); err == nil {
			st.Teams = &v
		}
	}
	return st
}

// agentAdapter bridges *agents.Manager to api.AgentController.
// config returns a copy of the live configuration under the mutex that guards
// it. The settings endpoint mutates opt.Config at runtime, and opt.Config is a
// struct value — so an unguarded read races the four field writes in Set, and
// PlanLabel being a string makes a torn read a crash risk rather than merely
// a stale number.
func (d *Daemon) config() config.Config {
	d.cfgMu.RLock()
	defer d.cfgMu.RUnlock()
	return d.opt.Config
}

// updateTick is how often a long-running daemon asks whether a release check
// is due. The checker's own MinInterval (update.Interval, 15 minutes, measured on
// the wall clock) decides whether one is; the short tick is what makes a
// check that fell due while the machine slept run within minutes of waking.
// A tick that finds nothing due costs a mutex, no request.
const updateTick = 5 * time.Minute

// updateLoop keeps the release status fresh in a daemon that runs for weeks:
// without it the only checks were at startup and when the switch was turned
// on. It reads the setting on every tick, so turning checks off stops the
// next call — nothing reaches the network while they are off (rule 4).
func (d *Daemon) updateLoop(ctx context.Context) {
	t := time.NewTicker(updateTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !d.config().UpdateChecks {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := d.upd.Check(cctx, false); err != nil {
			d.log.Debug("release check failed", "component", "update", "err", err)
		}
		cancel()
	}
}

// settingsAdapter persists the user-stated settings to the config file, so a
// value survives a restart. The daemon keeps an in-memory copy because the API
// reads it on every summary render.
type settingsAdapter struct{ d *Daemon }

func (a *settingsAdapter) Get() api.Settings {
	a.d.cfgMu.RLock()
	defer a.d.cfgMu.RUnlock()
	c := a.d.opt.Config
	alertErr, alertSent := a.d.phone.get()
	out := api.Settings{
		UpdateChecks:     c.UpdateChecks,
		Memory:           c.MemoryOn(),
		MemoryHoldoutPct: c.MemoryHoldoutPct,
		MemoryRecall:     c.MemoryRecallOn(),
		PlanKind:         c.PlanKind,
		PlanLabel:        c.PlanLabel,
		PlanUSDPerMonth:  c.PlanUSDPerMonth,
		LicenseKey:       c.LicenseKey,
		CapUSDPerDay:     c.CapUSDPerDay,
		WindowStopPct:    c.WindowStop(),
		BrowseRoot:       c.BrowseRoot,
		DefaultFolder:    c.DefaultFolder,
		Terminal:         c.Terminal,
		Editor:           c.Editor,
		SpawnMode:        c.SpawnPermissionMode,
		ReportChatID:     c.ReportChatID,
		// The token itself never crosses this boundary — only whether one
		// exists, which is what a screen needs to render a state.
		ReportBotSet:        c.ReportBotToken != "",
		ReportBotToken:      c.ReportBotToken,
		ReportBotWhere:      a.d.secretWhere(telegramSecret, c.ReportBotToken != "", c.ReportBotStored),
		GeminiAPIKey:        c.GeminiAPIKey,
		GeminiKeySet:        gemini.Available(c.GeminiAPIKey),
		GeminiKeyFromEnv:    gemini.EnvKeyValue() != "",
		DeepSeekKeySet:      c.DeepSeekAPIKey != "",
		DeepSeekKeyHint:     api.MaskKey(c.DeepSeekAPIKey),
		DeepSeekAPIKey:      c.DeepSeekAPIKey,
		DeepSeekKeyWhere:    a.d.secretWhere(deepSeekSecret, c.DeepSeekAPIKey != "", c.DeepSeekKeyStored),
		KimiKeySet:          c.KimiAPIKey != "",
		KimiKeyHint:         api.MaskKey(c.KimiAPIKey),
		KimiAPIKey:          c.KimiAPIKey,
		KimiKeyWhere:        a.d.secretWhere(kimiSecret, c.KimiAPIKey != "", c.KimiKeyStored),
		OpenRouterKeySet:    c.OpenRouterAPIKey != "",
		OpenRouterKeyHint:   api.MaskKey(c.OpenRouterAPIKey),
		OpenRouterAPIKey:    c.OpenRouterAPIKey,
		OpenRouterKeyWhere:  a.d.secretWhere(openRouterSecret, c.OpenRouterAPIKey != "", c.OpenRouterKeyStored),
		LimitAction:         config.NormalizeLimitAction(c.LimitAction),
		LimitFallbacks:      append([]string{}, c.LimitFallbacks...),
		LimitReturn:         c.LimitReturnAfterReset,
		ResumeAfterAPIError: c.ResumeAfterAPIErrorOn(),
		Neighbours:          c.NeighboursOn(),
		OtherAppsOff:        append([]string{}, c.OtherAppsOff...),
		ReportLastError:     a.d.reportLastError(),
		ReportLastSentMs:    a.d.reportLastSent(),
		AlertApproval:       c.AlertApprovalOn(),
		AlertFinished:       c.AlertFinishedOn(),
		AlertReply:          c.AlertReplyOn(),
		AlertDone:           c.AlertDoneOn(),
		TelegramChat:        c.TelegramChatOn(),
		TelegramCode:        c.TelegramCodeOn(),
		TelegramVia:         c.TelegramVia,
		NotifyApproval:      c.NotifyApprovalOn(),
		NotifyFinished:      c.NotifyFinishedOn(),
		Prompts:             maps.Clone(c.Prompts),
		AlertLastError:      alertErr,
		AlertLastSentMs:     alertSent,
		AlertUntested:       alertErr == "" && a.d.phone.isUntested(),
		KeepAwake:           keepawake.Normalize(c.KeepAwake),
		WorktreeCleanup:     projects.NormalizeCleanup(c.WorktreeCleanup),
		EndIdleAfter:        config.NormalizeEndIdle(c.EndIdleAfter),
		StatuslineMode:      config.NormalizeStatusline(c.StatuslineMode),
		StatuslineState:     statuslineState(),
		QuickReplies:        config.EffectiveQuickReplies(c.QuickReplies),
		AppUpdate:           config.NormalizeAppUpdate(c.AppUpdate),
	}
	out.MorningSummary, out.MorningSummaryAt = c.MorningSummaryOn(), morning.NormalizeAt(c.MorningSummaryAt)
	out.MorningSummaryLastError, out.MorningSummaryLastMs = a.d.morningState.get()
	out.CompressToolOutput = c.CompressToolOutputOn()
	out.CarrySignIns = c.CarrySignInsOn()
	out.BrainShare = c.BrainShareOn()
	return out
}

func (a *settingsAdapter) Set(in api.Settings) error {
	// The two credentials go to the secret store first, outside the lock (a
	// keychain write runs a process); a refusal changes nothing else.
	cur := a.d.config()
	botToken, dsKey := strings.TrimSpace(in.ReportBotToken), strings.TrimSpace(in.DeepSeekAPIKey)
	botChanged, dsChanged := botToken != cur.ReportBotToken, dsKey != cur.DeepSeekAPIKey
	kimiKey := strings.TrimSpace(in.KimiAPIKey)
	kimiChanged := kimiKey != cur.KimiAPIKey
	orKey := strings.TrimSpace(in.OpenRouterAPIKey)
	orChanged := orKey != cur.OpenRouterAPIKey
	ctx := context.Background()
	if botChanged {
		if err := a.d.putSecret(ctx, telegramSecret, botToken); err != nil {
			return fmt.Errorf("could not keep the bot token in the %s: %w", a.d.secretStore(telegramSecret).Kind(), err)
		}
	}
	if dsChanged {
		if err := a.d.putSecret(ctx, deepSeekSecret, dsKey); err != nil {
			return fmt.Errorf("could not keep the DeepSeek key in the %s: %w", a.d.secretStore(deepSeekSecret).Kind(), err)
		}
	}
	if kimiChanged {
		if err := a.d.putSecret(ctx, kimiSecret, kimiKey); err != nil {
			return fmt.Errorf("could not keep the Kimi key in the %s: %w", a.d.secretStore(kimiSecret).Kind(), err)
		}
	}
	if orChanged {
		if err := a.d.putSecret(ctx, openRouterSecret, orKey); err != nil {
			return fmt.Errorf("could not keep the OpenRouter key in the %s: %w", a.d.secretStore(openRouterSecret).Kind(), err)
		}
	}
	a.d.cfgMu.Lock()
	if botChanged {
		applySecret(&a.d.opt.Config, telegramSecret, botToken)
	}
	if dsChanged {
		applySecret(&a.d.opt.Config, deepSeekSecret, dsKey)
	}
	if kimiChanged {
		applySecret(&a.d.opt.Config, kimiSecret, kimiKey)
	}
	if orChanged {
		applySecret(&a.d.opt.Config, openRouterSecret, orKey)
	}
	a.d.opt.Config.LimitAction = config.NormalizeLimitAction(in.LimitAction)
	if a.d.opt.Config.LimitAction == config.LimitAsk {
		a.d.opt.Config.LimitAction = ""
	}
	a.d.opt.Config.LimitFallbacks = slices.Clone(in.LimitFallbacks)
	a.d.opt.Config.LimitReturnAfterReset = in.LimitReturn
	// A pointer, so a config written before the setting existed gets it on.
	resume := in.ResumeAfterAPIError
	a.d.opt.Config.ResumeAfterAPIError = &resume
	neighbours := in.Neighbours
	a.d.opt.Config.Neighbours = &neighbours
	a.d.opt.Config.OtherAppsOff = slices.Clone(in.OtherAppsOff)
	if len(a.d.opt.Config.OtherAppsOff) == 0 {
		a.d.opt.Config.OtherAppsOff = nil
	}
	justEnabled := in.UpdateChecks && !a.d.opt.Config.UpdateChecks
	a.d.opt.Config.UpdateChecks = in.UpdateChecks
	// Stored as a pointer so "never set" stays distinguishable from "turned
	// off" — a config written before this existed must get the feature.
	memory := in.Memory
	a.d.opt.Config.Memory = &memory
	a.d.opt.Config.MemoryHoldoutPct = in.MemoryHoldoutPct
	recall := in.MemoryRecall
	a.d.opt.Config.MemoryRecall = &recall
	a.d.opt.Config.PlanKind = in.PlanKind
	a.d.opt.Config.PlanLabel = in.PlanLabel
	a.d.opt.Config.PlanUSDPerMonth = in.PlanUSDPerMonth
	// Trimmed on the way in: a key pasted with a stray newline is the most
	// likely way the one interaction that turns a payment into a working
	// feature goes wrong, and storing it dirty makes every later read wrong.
	a.d.opt.Config.LicenseKey = strings.TrimSpace(in.LicenseKey)
	// A raised limit must release a cap that has already fired, or work stays
	// stopped until midnight for a ceiling that no longer applies.
	capChanged := in.CapUSDPerDay != a.d.opt.Config.CapUSDPerDay
	a.d.opt.Config.CapUSDPerDay = in.CapUSDPerDay
	// A changed share is a new instruction: the stop may fire again in the
	// current window. Stored as a pointer once chosen, so 0 stays "off".
	windowChanged := in.WindowStopPct != a.d.opt.Config.WindowStop()
	if windowChanged {
		pct := in.WindowStopPct
		a.d.opt.Config.WindowStopPct = &pct
	}
	a.d.opt.Config.BrowseRoot = strings.TrimSpace(in.BrowseRoot)
	a.d.opt.Config.DefaultFolder = strings.TrimSpace(in.DefaultFolder)
	a.d.opt.Config.Terminal = in.Terminal
	a.d.opt.Config.Editor = in.Editor
	a.d.opt.Config.SpawnPermissionMode = in.SpawnMode
	a.d.opt.Config.ReportChatID = strings.TrimSpace(in.ReportChatID)
	a.d.opt.Config.GeminiAPIKey = strings.TrimSpace(in.GeminiAPIKey)
	approval, finished, reply, done := in.AlertApproval, in.AlertFinished, in.AlertReply, in.AlertDone
	a.d.opt.Config.AlertApproval = &approval
	a.d.opt.Config.AlertFinished = &finished
	a.d.opt.Config.AlertReply = &reply
	a.d.opt.Config.AlertDone = &done
	tgChat, tgCode := in.TelegramChat, in.TelegramCode
	a.d.opt.Config.TelegramChat = &tgChat
	a.d.opt.Config.TelegramCode = &tgCode
	// The Morning summary: stored once switched, like the alerts; its time
	// only when it differs from the one in use, so 08:00 stays the default
	// until chosen.
	morningOn := in.MorningSummary
	a.d.opt.Config.MorningSummary = &morningOn
	if at := morning.NormalizeAt(in.MorningSummaryAt); in.MorningSummaryAt != "" && at != morning.NormalizeAt(a.d.opt.Config.MorningSummaryAt) {
		a.d.opt.Config.MorningSummaryAt = at
	}
	// Compress tool output: written only once someone switches it, so an
	// install that never did follows the default when it changes (ADR-093).
	if compress := in.CompressToolOutput; a.d.opt.Config.CompressToolOutput != nil || compress != a.d.opt.Config.CompressToolOutputOn() {
		a.d.opt.Config.CompressToolOutput = &compress
	}
	// Bring sign-ins: written only once someone switches it (ADR-113).
	if bring := in.CarrySignIns; a.d.opt.Config.CarrySignIns != nil || bring != a.d.opt.Config.CarrySignInsOn() {
		a.d.opt.Config.CarrySignIns = &bring
	}
	// One 2nd Brain across my computers: the same (ADR-118).
	if share := in.BrainShare; a.d.opt.Config.BrainShare != nil || share != a.d.opt.Config.BrainShareOn() {
		a.d.opt.Config.BrainShare = &share
	}
	notifyApproval, notifyFinished := in.NotifyApproval, in.NotifyFinished
	a.d.opt.Config.NotifyApproval = &notifyApproval
	a.d.opt.Config.NotifyFinished = &notifyFinished
	a.d.opt.Config.Prompts = maps.Clone(in.Prompts)
	// The quick replies: stored only when they differ from the list in use,
	// so an install that never changed them keeps the defaults as they
	// change, rather than having them written down by an unrelated save.
	if in.QuickReplies != nil && !slices.Equal(in.QuickReplies, config.EffectiveQuickReplies(a.d.opt.Config.QuickReplies)) {
		q := slices.Clone(in.QuickReplies)
		a.d.opt.Config.QuickReplies = &q
	}
	// Stored only when it changes, so an install that never chose keeps
	// following the default rather than having it written down by the next
	// unrelated save (GET returns the effective mode, and a screen writes
	// back what it read).
	keepAwakeChanged := in.KeepAwake != "" && in.KeepAwake != keepawake.Normalize(a.d.opt.Config.KeepAwake)
	if keepAwakeChanged {
		a.d.opt.Config.KeepAwake = in.KeepAwake
	}
	// The same for the copies' cleanup: "ask" stays the default until chosen.
	cleanupChanged := in.WorktreeCleanup != "" && in.WorktreeCleanup != projects.NormalizeCleanup(a.d.opt.Config.WorktreeCleanup)
	if cleanupChanged {
		a.d.opt.Config.WorktreeCleanup = in.WorktreeCleanup
	}
	// The idle end: 12 h until chosen, like the two above.
	if in.EndIdleAfter != "" && in.EndIdleAfter != config.NormalizeEndIdle(a.d.opt.Config.EndIdleAfter) {
		a.d.opt.Config.EndIdleAfter = in.EndIdleAfter
	}
	// The status line: Full until chosen, like the two above. Switching it
	// in or out of Off registers or removes Caprock's own statusLine entry;
	// Full and Short share that entry, which reads the mode as it renders.
	statuslineChanged := in.StatuslineMode != "" && in.StatuslineMode != config.NormalizeStatusline(a.d.opt.Config.StatuslineMode)
	if statuslineChanged {
		a.d.opt.Config.StatuslineMode = in.StatuslineMode
	}
	// The app's update mode: "ask" until chosen, like the three above.
	if in.AppUpdate != "" && in.AppUpdate != config.NormalizeAppUpdate(a.d.opt.Config.AppUpdate) {
		a.d.opt.Config.AppUpdate = in.AppUpdate
	}
	chatChanged := strings.TrimSpace(cur.ReportChatID) != a.d.opt.Config.ReportChatID
	cfg := a.d.opt.Config
	a.d.cfgMu.Unlock()
	if botChanged || chatChanged {
		// The last alert's and report's outcomes were the old bot's or chat's.
		a.d.botChanged()
	}
	if statuslineChanged || in.StatuslineApply {
		a.d.applyStatuslineMode(cfg)
	}
	if capChanged && a.d.cap != nil {
		a.d.cap.Reset()
	}
	if a.d.tg != nil {
		// A switch turned or a bot cleared: start or stop reading updates.
		defer a.d.tg.Wake()
	}
	if cleanupChanged && a.d.projs != nil {
		// Checked again under the new mode, after the save below.
		defer a.d.projs.CleanupModeChanged()
	}
	if keepAwakeChanged && a.d.awake != nil {
		// Take or let go of the hold now, not at the next tick.
		a.d.awake.Wake()
	}
	if windowChanged && a.d.winStop != nil {
		// The next tick or status-line sample checks against the new share.
		a.d.winStop.ResetLatch(context.Background())
	}
	// Turning checks on should show an answer immediately rather than after
	// the next restart. Runs detached so the PUT stays fast, and under the
	// daemon's lifetime context so it is not cancelled with the request.
	if justEnabled {
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(a.d.baseCtx), 10*time.Second)
			defer cancel()
			_ = a.d.upd.Check(ctx, true)
		}()
	}
	return config.Save(a.d.opt.DataDir, cfg)
}

type agentAdapter struct {
	m *agents.Manager
	d *Daemon
}

// customLaunch turns a request for a custom agent (ADR-046) into the command
// and arguments to start: refused when the agent is not in the config or its command is not on this machine. The
// browser names the agent only; the command comes from the config the owner
// wrote at this machine, never from the request.
func (a *agentAdapter) customLaunch(sr *agents.SpawnRequest) error {
	cfg := a.d.config()
	ca, ok := agentcat.FindCustom(cfg.CustomAgents, sr.Agent)
	if !ok {
		return fmt.Errorf("no custom agent called %q; add it in Settings → Agents → Custom agents", strings.TrimPrefix(sr.Agent, agentcat.CustomPrefix))
	}
	bin := agents.FindBinary(ca.Command)
	if bin == "" {
		return fmt.Errorf("%s: %q was not found on this machine", ca.Name, ca.Command)
	}
	prompt := sr.Prompt
	if prompt != "" && agents.IsBatch(bin) {
		prompt = agents.FlattenForBatch(prompt)
	}
	sr.Command = bin
	sr.Args = agentcat.Argv(ca.Args, prompt, sr.Model)
	// Caprock does not know this CLI's flags, so nothing else is guessed at.
	sr.Model, sr.PermissionMode, sr.Effort, sr.Prompt, sr.Fork = "", "", "", "", false
	return nil
}

// catalogAdapter answers the agent pickers and keeps the custom agents.
type catalogAdapter struct{ d *Daemon }

func (c *catalogAdapter) Catalog() api.CatalogResponse {
	cfg := c.d.config()
	env := agentcat.DefaultEnv(userenv.Cached())
	out := agentcat.Builtins(env, c.d.mgr.AgentAvailable)
	out = append(out, agentcat.CustomEntries(cfg.CustomAgents, agents.FindBinary)...)
	return api.CatalogResponse{Agents: out, Home: env.Home}
}

func (c *catalogAdapter) Custom() []config.CustomAgent {
	return slices.Clone(c.d.config().CustomAgents)
}

func (c *catalogAdapter) SetCustom(list []config.CustomAgent) error {
	c.d.cfgMu.Lock()
	c.d.opt.Config.CustomAgents = slices.Clone(list)
	cfg := c.d.opt.Config
	c.d.cfgMu.Unlock()
	return config.Save(c.d.opt.DataDir, cfg)
}

// Available reports whether any agent can be started here. Claude Code is no
// longer the only one, so a machine with Codex and no Claude Code can still
// start sessions.
func (a *agentAdapter) Available() bool {
	for _, ag := range agents.Spawnable {
		if a.m.AgentAvailable(ag) {
			return true
		}
	}
	return false
}

// Has reports whether one agent can be started here.
func (a *agentAdapter) Has(agent string) bool { return a.m.AgentAvailable(agent) }

func (a *agentAdapter) Spawn(ctx context.Context, req any) (string, string, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return "", "", err
	}
	var sr agents.SpawnRequest
	if err := json.Unmarshal(b, &sr); err != nil {
		return "", "", err
	}
	// The key is deliberately not a JSON field on SpawnRequest — a request body
	// must not be able to carry one — so it is set here, from the daemon's own
	// settings, for a Gemini launch only.
	if sr.Agent == agents.AgentGemini {
		sr.GeminiKey = a.d.config().GeminiAPIKey
	}
	if strings.HasPrefix(sr.Agent, agentcat.CustomPrefix) && sr.Resume == "" {
		if err := a.customLaunch(&sr); err != nil {
			return "", "", err
		}
	} else if !agents.IsSpawnable(sr.Agent) {
		return "", "", fmt.Errorf("caprock cannot start %q sessions", sr.Agent)
	}
	// Continuing a session is continuing it in the agent that ran it, whatever
	// the request said — the pick-up button sends only the id — and with the
	// agent's own id for it when Caprock started it under one of its own.
	var prev *store.Session
	if sr.Resume != "" {
		if p, err := store.GetSession(ctx, a.d.store.DB(), sr.Resume); err == nil {
			if p.Agent != "" {
				sr.Agent = p.Agent
			}
			sr.NativeResume = p.NativeID
			prev = &p
		}
	}
	// The sign-in it runs on (ADR-048). The directory is the daemon's to
	// name, never the request's; a continued session keeps its own.
	if err := a.d.resolveSubscription(&sr, prev); err != nil {
		return "", "", err
	}
	// A relay starts in the folder the source session worked in, unless the
	// request names one.
	if sr.RelayFrom != "" && sr.Cwd == "" {
		if src, err := store.GetSession(ctx, a.d.store.DB(), sr.RelayFrom); err == nil {
			sr.Cwd = src.Cwd
		}
	}
	if sr.Agent == agents.AgentCodex {
		// The first rollout on a machine may be this session's.
		a.d.startCodex(a.d.baseCtx, true)
	}
	ag, err := a.m.Spawn(ctx, sr)
	if err != nil {
		return "", "", err
	}
	if sr.RelayFrom != "" {
		if err := store.SetRelayFrom(ctx, a.d.store.DB(), ag.SessionID, sr.RelayFrom); err != nil {
			a.d.log.Warn("could not record the relay", "component", "daemon", "err", err)
		}
	}
	switch {
	case sr.Agent == agents.AgentCodex && sr.Resume == "":
		// Codex names its own thread; the importer matches the rollout to
		// this spawn when it appears (sessionlink, heuristic).
		a.d.link.Expect(agents.AgentCodex, ag.SessionID, ag.Cwd, ag.StartedAt, true)
	case sr.Agent == agents.AgentHermes && sr.Resume == "":
		// Hermes names its session itself, stamped with the moment the CLI
		// started, and writes the row on the first message; the importer
		// matches it to this spawn by folder and that stamp (ADR-069).
		a.d.link.Expect(agents.AgentHermes, ag.SessionID, ag.Cwd, ag.StartedAt, true)
	case sr.Agent == agents.AgentCursor && sr.Resume == "":
		// cursor-agent names its chat itself. Its hooks carry the session
		// from the environment and link it exactly; this expectation is for
		// a hook that arrives without it (ADR-095).
		a.d.link.Expect(agents.AgentCursor, ag.SessionID, ag.Cwd, ag.StartedAt, true)
	case sr.Agent == agents.AgentOpenCode && ag.Port > 0:
		go a.d.linkOpenCode(ag)
	case sr.Agent == agents.AgentOpenCode && ag.NativeID != "":
		// OpenCode 2 was told the id (--session), so the link is made now,
		// exactly, before the session has written anything.
		a.d.link.Claim(ctx, agents.AgentOpenCode, ag.SessionID, ag.NativeID)
		go a.d.readOpenCodeOnce(ag)
	}
	if sr.Agent == agents.AgentGemini {
		// Telemetry carries Gemini's own conversation id and its own idea of a
		// working directory. Caprock knows the one the user actually picked, so
		// it tells the ingester rather than trusting the file — otherwise the
		// session's cost lands on the wrong project, or on none.
		a.d.gemIn.Track(ag.SessionID, ag.Cwd)
	}
	return ag.SessionID, ag.Cwd, nil
}

func (a *agentAdapter) Input(id string, data []byte) error     { return a.m.Input(id, data) }
func (a *agentAdapter) Write(id string, data []byte) error     { return a.m.Key(id, data) }
func (a *agentAdapter) Resize(id string, cols, rows int) error { return a.m.Resize(id, cols, rows) }

// PasteMode reports whether the session turned bracketed paste on (api/pathinput.go).
func (a *agentAdapter) PasteMode(id string) bool { return a.m.PasteMode(id) }

func (a *agentAdapter) Signal(id, action string) error {
	var err error
	if action == "end" {
		err = a.m.End(id)
	} else {
		err = a.m.Signal(id, ptyman.Signal(action))
	}
	if err != nil {
		return err
	}
	// Signalled by hand: the plan-window stop no longer resumes it later.
	a.d.releaseFromWindowStop(id)
	return nil
}

// Permission is the permission prompt an owned session is waiting on.
func (a *agentAdapter) Permission(id string) (any, bool) {
	p, ok := a.m.PendingPermission(id)
	if !ok {
		return nil, false
	}
	return p, true
}

// AnswerPermission answers it with "allow", "always" or "deny".
func (a *agentAdapter) AnswerPermission(id, promptID, choice string) error {
	return a.m.AnswerPermission(id, promptID, agents.PermissionChoice(choice))
}

// AnswerQuestion presses an option in an owned session's question dialog, or
// types on its Other row (agents.AnswerQuestion, ADR-096). It went with the
// Jarvis V2 revert (#917), and every answer from the phone or the dashboard
// was refused as "caprock did not start this session" until 2026-12-23.
func (a *agentAdapter) AnswerQuestion(id string, input json.RawMessage, option int, text string) error {
	return a.m.AnswerQuestion(id, input, option, text)
}

// SessionPID is a held session's pid, for Privacy's "who macOS asks about"
// (api.sessionResponsible); 0 when it is not held here.
func (a *agentAdapter) SessionPID(id string) int { return a.m.SessionPID(id) }

// The optional halves of api.AgentController the API finds by a type
// assertion: a method lost here is a feature that answers "not started" or
// guesses, silently, as AnswerQuestion did. Each is checked when this builds.
var (
	_ interface {
		AnswerQuestion(string, json.RawMessage, int, string) error
	} = (*agentAdapter)(nil)
	_ interface{ SessionPID(string) int } = (*agentAdapter)(nil)
	_ interface {
		Exit(string) (agents.ExitReport, bool)
	} = (*agentAdapter)(nil)
	_ interface {
		Permission(string) (any, bool)
		AnswerPermission(string, string, string) error
	} = (*agentAdapter)(nil)
	_ interface{ PasteMode(string) bool }  = (*agentAdapter)(nil)
	_ interface{ Restarting(string) bool } = (*agentAdapter)(nil)
	_ interface{ Survives(string) bool }   = (*agentAdapter)(nil)
)

// observeHook hands the manager what a hook says about a permission prompt.
func (d *Daemon) observeHook(p hookd.Payload) {
	if p.AgentID == "" {
		d.followTranscript(p.SessionID, p.TranscriptPath)
	}
	d.mgr.ObserveHook(agents.HookSignal{
		SessionID: p.SessionID, Event: p.HookEventName, AgentID: p.AgentID, AgentType: p.AgentType,
		Tool: p.ToolName, Input: p.ToolInput, ToolUseID: p.ToolUseID, Suggestions: p.PermissionSuggestions,
		PermissionMode: p.PermissionMode,
	})
}

// followTranscript hands the transcript a main-thread hook names to the
// reader whose directory holds it — a subscription's, else the Default
// sign-in's, which also takes one outside every directory (ingest.Follow).
// The walk of ~/.claude/projects was the only way a transcript was found,
// and a session whose Claude Code wrote anywhere else — a CLAUDE_CONFIG_DIR,
// a profile the daemon's home does not name, a path in another case on
// Windows — had hooks and no transcript: no turns, tokens or cost while it
// worked (issue #1085, a Windows PC's own spawned session). Once per session
// and path; the reader is asked off the hook's goroutine, since its lock
// can be held by a walk and the shim is waiting for this answer.
func (d *Daemon) followTranscript(sessionID, path string) {
	if d.tail == nil || !ingest.FollowablePath(path, sessionID) {
		return
	}
	if prev, ok := d.followedTx.Load(sessionID); ok && prev == path {
		return
	}
	d.followedTx.Store(sessionID, path)
	def := d.tail
	go func() {
		for _, t := range d.claudeTailers() {
			if t.Covers(path) {
				t.Follow(path, sessionID)
				return
			}
		}
		def.Follow(path, sessionID)
	}()
}

// Survives reports whether the session's terminal is in a pty-host, so a
// restart of the daemon leaves it running (ADR-033).
func (a *agentAdapter) Survives(id string) bool { return a.m.Survives(id) }

// shellAdapter bridges the manager's shell tabs to api.ShellController.
// live lists the sessions not ended with their process, newest first
// (store.LivePIDs); nil names no shell after an agent.
type shellAdapter struct {
	m    *agents.Manager
	live func() []store.LivePID
}

// livePIDs is store.LivePIDs for the shell list, nothing on an error: a
// shell then reads as a shell, never as the wrong session.
func (d *Daemon) livePIDs() []store.LivePID {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	live, err := store.LivePIDs(ctx, d.store.DB())
	if err != nil {
		return nil
	}
	return live
}

func (a *shellAdapter) StartShell(ctx context.Context, cwd string, cols, rows int) (api.ShellInfo, error) {
	sh, err := a.m.SpawnShell(ctx, agents.ShellRequest{Cwd: cwd, Cols: cols, Rows: rows})
	if err != nil {
		return api.ShellInfo{}, err
	}
	return a.info(sh), nil
}

// TypeAtPrompt types a command into a shell's prompt without running it.
func (a *shellAdapter) TypeAtPrompt(id, text string) { a.m.TypeAtPrompt(id, text) }
func (a *shellAdapter) RunAtPrompt(id, text string)  { a.m.RunAtPrompt(id, text) }

// ShellScreen is what a shell's terminal shows now (setup runs, #1088).
func (a *shellAdapter) ShellScreen(id string) ([]string, bool) { return a.m.ShellScreen(id) }

// ShellKeys types into a shell Caprock started: a setup run answering the
// GitHub CLI's two questions (#1088). Rule 7: only a shell of ours.
func (a *shellAdapter) ShellKeys(id, text string) error {
	if !a.m.IsShell(id) {
		return errors.New("no such shell")
	}
	return a.m.Input(id, []byte(text))
}

func (a *shellAdapter) Shells() []api.ShellInfo {
	var out []api.ShellInfo
	var live []store.LivePID
	read := false
	for _, sh := range a.m.Shells() {
		info := a.info(sh)
		// Only a busy shell is matched, and the sessions are read once for
		// all of them: an idle machine's poll costs no query.
		if _, job := a.m.ShellJob(sh.SessionID); job > 0 && a.live != nil {
			if !read {
				live, read = a.live(), true
			}
			info.AgentSession = agentInJob(live, job, fgproc.InJob)
		}
		out = append(out, info)
	}
	return out
}

// agentInJob is the session, of live (newest first), whose process belongs
// to the shell's foreground job: the agent the user started in a shell tab
// ("claude --resume <id>" after a Caprock session died, owner, 2026-11-20).
// It reads the process table only; rule 7 holds.
func agentInJob(live []store.LivePID, job int, in func(pid, job int) bool) string {
	for _, l := range live {
		if in(l.PID, job) {
			return l.SessionID
		}
	}
	return ""
}

func (a *shellAdapter) IsShell(id string) bool { return a.m.IsShell(id) }

func (a *shellAdapter) info(sh *agents.Agent) api.ShellInfo {
	return api.ShellInfo{ID: sh.SessionID, Cwd: sh.Cwd, Command: sh.Command, StartedAt: sh.StartedAt.UnixMilli(), SurvivesRestart: a.m.Survives(sh.SessionID), Program: a.m.ShellProgram(sh.SessionID)}
}

func (a *agentAdapter) Holds(id string) bool {
	_, ok := a.m.Get(id)
	return ok
}

func (a *agentAdapter) Term(id string) ([]byte, <-chan []byte, func(), bool) {
	ag, ok := a.m.Get(id)
	if !ok {
		return nil, nil, nil, false
	}
	sub, cancel := ag.Subscribe()
	return ag.Snapshot(), sub, cancel, true
}

// Exit is how an owned session's program ended (agents.ExitReport).
func (a *agentAdapter) Exit(id string) (agents.ExitReport, bool) { return a.m.Exit(id) }

// TermV2 is the session's terminal for protocol v2: its ring with offsets and
// sequenced input.
func (a *agentAdapter) TermV2(id string) (api.TermStream, bool) {
	ag, ok := a.m.Get(id)
	if !ok {
		return nil, false
	}
	return termStream{m: a.m, a: ag}, true
}

type termStream struct {
	m *agents.Manager
	a *agents.Agent
}

func (t termStream) Ring() *termbuf.Ring   { return t.a.Ring() }
func (t termStream) Done() <-chan struct{} { return t.a.Done() }
func (t termStream) Exited() (int, bool)   { return t.a.Exited() }
func (t termStream) InputSeq(client string, seq uint64, data []byte) (uint64, error) {
	return t.m.InputSeq(t.a.SessionID, client, seq, data)
}

// boardAdapter bridges the board to api.TaskController. It holds the daemon
// rather than the board itself, because the task runner can be turned on after
// the API was built (POST /v1/hive) — a captured *board.Board would have been
// nil forever in that case, and the endpoints would keep answering 501 to a user
// who had just switched the feature on.
type boardAdapter struct{ d *Daemon }

// suggestedHive is the queue directory the dashboard offers when the runner is
// off: `~/caprock-tasks`, the same path the README and the CLI help use. It
// falls back to a relative name only if the home directory cannot be resolved.
func suggestedHive() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "caprock-tasks"
	}
	return filepath.Join(home, "caprock-tasks")
}

var errOrchDisabled = errors.New("the task runner is off — turn it on from the dashboard's Tasks screen, or start caprock with --hive")

// board resolves the live board, or reports that the runner is off.
func (a *boardAdapter) board() (*board.Board, *orchestrator.Orchestrator, error) {
	b, o := a.d.hiveState()
	if b == nil {
		return nil, nil, errOrchDisabled
	}
	return b, o, nil
}

// Enabled reports whether the task runner is on, so the API can answer 501 on
// the task endpoints without holding a nil controller.
func (a *boardAdapter) Enabled() bool {
	b, _ := a.d.hiveState()
	return b != nil
}

// Enable turns the task runner on over an existing daemon. It is the whole
// reason the board is resolved per call rather than captured.
func (a *boardAdapter) Enable(ctx context.Context, hiveDir, repoCwd string) (any, error) {
	if hiveDir == "" {
		hiveDir = suggestedHive()
	}
	if repoCwd == "" {
		repoCwd = a.d.repoCwd()
	}
	if err := a.d.enableHive(ctx, hiveDir, repoCwd); err != nil {
		return nil, err
	}
	a.d.hiveMu.RLock()
	defer a.d.hiveMu.RUnlock()
	return map[string]string{"hive": a.d.opt.HiveDir, "repo": a.d.opt.RepoCwd}, nil
}

func (a *boardAdapter) List(ctx context.Context) (any, error) {
	b, _, err := a.board()
	if err != nil {
		return nil, err
	}
	return b.List(ctx)
}

func (a *boardAdapter) Create(ctx context.Context, req any) (any, error) {
	b, _, err := a.board()
	if err != nil {
		return nil, err
	}
	return b.Create(ctx, req)
}

// Get returns the board's task detail plus *where the work is*. The board knows
// the task; only this layer knows the repo, the worker's branch and worktree,
// and the sessions that spent money on it — and without those the card was a
// title, an id and a dollar figure, with the diff sitting behind an endpoint
// nothing linked to. Everything added here is derived, never stored: the branch
// and worktree are the same strings `agents.createWorktree` builds.
func (a *boardAdapter) Get(ctx context.Context, id string) (any, error) {
	bd, _, err := a.board()
	if err != nil {
		return nil, err
	}
	out, err := bd.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	m, ok := out.(map[string]any)
	if !ok {
		return out, nil
	}
	work := map[string]any{}
	// The mirror row drops done_criteria, so the card could never show what
	// "done" is going to mean for this task. Read it back off the hive file.
	if t, err := bd.Hive.GetTask(id); err == nil {
		m["done_criteria"] = t.DoneCriteria
	}
	if row, ok := m["task"].(store.TaskRow); ok && row.Assignee != "" {
		// One worktree per agent: `git worktree add -B caprock/<worker>
		// <repo>/.caprock-worktrees/<worker>` (internal/agents/worktree.go).
		work["branch"] = "caprock/" + row.Assignee
		work["worktree"] = board.WorktreePath(bd.RepoCwd, row.Assignee)
	}
	if bd.RepoCwd != "" {
		work["repo"] = bd.RepoCwd
	}
	if sess, err := store.TaskSessions(ctx, bd.Store.DB(), id); err == nil && len(sess) > 0 {
		work["sessions"] = sess
	}
	if vs, err := store.Verifications(ctx, bd.Store.DB(), id); err == nil && len(vs) > 0 {
		work["verifications"] = vs
	}
	if len(work) > 0 {
		m["work"] = work
	}
	return m, nil
}

func (a *boardAdapter) Approve(ctx context.Context, id string, ok bool) error {
	b, _, err := a.board()
	if err != nil {
		return err
	}
	return b.Approve(ctx, id, ok)
}

func (a *boardAdapter) Approvals(ctx context.Context) (any, error) {
	b, _, err := a.board()
	if err != nil {
		return nil, err
	}
	return b.Approvals(ctx)
}

func (a *boardAdapter) Verify(ctx context.Context, id string) (any, error) {
	b, _, err := a.board()
	if err != nil {
		return nil, err
	}
	return b.VerifyTask(ctx, id)
}

func (a *boardAdapter) StartOrchestrator(ctx context.Context) (any, error) {
	_, orch, err := a.board()
	if err != nil {
		return nil, err
	}
	if orch == nil {
		return nil, errOrchDisabled
	}
	sid, err := orch.Start(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]string{"session_id": sid}, nil
}

// StopOrchestrator is the emergency stop: kill the orchestrator and every worker
// it spawned, and latch the router so it does not respawn them next tick.
func (a *boardAdapter) StopOrchestrator(_ context.Context) (any, error) {
	_, orch, err := a.board()
	if err != nil {
		return nil, err
	}
	if orch == nil {
		return nil, errOrchDisabled
	}
	return map[string]int{"stopped": orch.StopAll()}, nil
}

// Starter is the Tasks templates' prefill: the repository the workers branch
// from, the checks it declares, and the budget applied when a task names none.
// It reads files only — nothing runs — and answers with the runner off, so the
// off state can show what a template would fill in for this repository.
func (a *boardAdapter) Starter(_ context.Context) (any, error) {
	repo := a.d.repoCwd()
	return map[string]any{
		"repo":               repo,
		"checks":             projcheck.Detect(repo),
		"default_budget_usd": board.DefaultBudgetUSD,
	}, nil
}

// openCodeStats reports the OpenCode reader, or nil when it is not running.
func (d *Daemon) openCodeStats() *opencode.Stats {
	in := d.openCodeIngester()
	if in == nil {
		return nil
	}
	st := in.Stats()
	return &st
}

// codexStats reports the Codex reader, or nil when it is not running.
func (d *Daemon) codexStats() *codex.Stats {
	in := d.codexIngester()
	if in == nil {
		return nil
	}
	st := in.Stats()
	return &st
}

func (d *Daemon) openCodeIngester() *opencode.Ingester {
	d.ingMu.Lock()
	defer d.ingMu.Unlock()
	return d.ocIn
}

func (d *Daemon) codexIngester() *codex.Ingester {
	d.ingMu.Lock()
	defer d.ingMu.Unlock()
	return d.cxIn
}

// startOpenCode starts reading OpenCode's database when this machine has one
// and the reader is not already running, and reports whether it is running.
//
// A second coding agent keeps its own SQLite database with cost and tokens
// already computed, so the daemon reads it directly rather than installing
// anything. Its absence is the normal case and is silent: most machines run
// Claude Code only. It is called again after Caprock starts an OpenCode
// session, because on a machine where OpenCode has never run the database is
// created by that session.
func (d *Daemon) startOpenCode(ctx context.Context) bool {
	if d.opt.DisableIngest {
		return false
	}
	d.ingMu.Lock()
	defer d.ingMu.Unlock()
	if d.ocIn != nil {
		return true
	}
	if d.moving() {
		return false
	}
	p := d.openCodeDBPath()
	if p == "off" || p == "" {
		return false
	}
	ocdb, err := opencode.Open(p)
	if err != nil {
		// Read-only import of another program's database is a
		// convenience, never a reason to fail startup.
		d.log.Warn("opencode found but not readable", "component", "opencode", "path", p, "err", err)
		return false
	}
	// Announce only after a read succeeds. Opening a file that is not a
	// database succeeds — SQLite is lazy — so logging on open promised a user
	// with a corrupt or foreign file that their sessions were being read
	// while nothing was.
	if _, err := opencode.Sessions(ctx, ocdb); err != nil {
		d.log.Warn("opencode database found but not readable; skipping",
			"component", "opencode", "path", p, "err", err)
		_ = ocdb.Close()
		return false
	}
	in := opencode.NewIngester(ocdb, d.rec, d.log, 5*time.Second)
	in.Gate.Path = p
	in.Link = d.link
	d.ocIn = in
	done := d.beginFirstRead(ctx)
	in.FirstRead = done
	go func() {
		defer done()
		defer ocdb.Close()
		if err := in.Run(ctx); err != nil {
			d.log.Error("opencode ingest stopped", "component", "opencode", "err", err)
		}
	}()
	d.log.Info("opencode sessions are being read", "component", "opencode", "db", p)

	// The poller is the floor; the stream removes the latency on top of it.
	// `opencode serve` runs while a TUI is open and is gone otherwise, so
	// failing to connect is the normal case rather than an error — the
	// streamer retries with backoff and the poller covers the gap either way.
	st := opencode.NewStreamer(d.opt.OpenCodeURL, d.log)
	go st.Run(ctx, func(sessionID string) {
		in.Touch(ctx, sessionID)
	})
	// OpenCode 2's TUI talks to a shared background service instead, which
	// says where it listens in a file of its own; the same signal, the same
	// re-read. Absent on a machine without OpenCode 2, and retried quietly.
	go opencode.NewServiceStreamer(d.log).Run(ctx, func(sessionID string) {
		in.Touch(ctx, sessionID)
	})
	return true
}

// openCodeDBPath is the database the OpenCode reader would open: the
// configured path, "off", or the one OpenCode itself would use, "" when there
// is none yet.
func (d *Daemon) openCodeDBPath() string {
	if p := d.opt.OpenCodeDB; p != "" {
		return p
	}
	return opencode.DBPath()
}

// openCodeAwaitEvery is how often a daemon that found no OpenCode database
// looks again. A stat or two per tick; a session run in the user's own
// terminal is on Now within this long of OpenCode first creating the file.
const openCodeAwaitEvery = 10 * time.Second

// awaitOpenCode starts the OpenCode reader once OpenCode's database appears.
//
// The reader used to be tried once at startup and again only when Caprock
// itself started an OpenCode session. On a machine where OpenCode first ran
// after the daemon started — installed later, or run once in a terminal —
// its sessions were not read until the daemon restarted, and the service
// stream was never followed either (found on Linux, 2026-10-09: an `opencode
// run` session missing from /v1/sessions until a New agent start). A missing
// file is the normal case and stays silent; a file that is there but cannot
// be read is warned about by startOpenCode and asked about less often.
func (d *Daemon) awaitOpenCode(ctx context.Context, every time.Duration) {
	wait := every
	t := time.NewTimer(wait)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		p := d.openCodeDBPath()
		if p == "off" {
			return
		}
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				if d.startOpenCode(ctx) {
					return
				}
				if wait < 5*time.Minute {
					wait *= 2
				}
			}
		}
		t.Reset(wait)
	}
}

// readOpenCodeOnce makes sure the OpenCode reader runs for a session Caprock
// started with OpenCode 2. On a machine where OpenCode has never run, the
// database does not exist until that session creates it, so the reader is
// tried until it starts or the process ends; then the session is read at
// once rather than on the next poll. Its private server (--standalone) has no
// port Caprock knows, so the poller is what follows it from there.
func (d *Daemon) readOpenCodeOnce(ag *agents.Agent) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		if d.startOpenCode(d.baseCtx) {
			if in := d.openCodeIngester(); in != nil {
				in.Touch(d.baseCtx, ag.NativeID)
			}
			return
		}
		select {
		case <-ag.Done():
			return
		case <-d.baseCtx.Done():
			return
		case <-t.C:
		}
	}
}

// startCodex starts reading Codex's rollout transcripts unless the reader is
// already running: when there are transcripts, or — force — when Codex is
// installed and a session Caprock starts is about to write the first.
//
// Codex is easier to observe than either of the others: it writes one
// append-only JSONL transcript per session carrying the model, tokens, tool
// calls and plan limits, so there is nothing to install and no config of
// someone else's to rewrite. Absence is the normal case and is silent.
func (d *Daemon) startCodex(ctx context.Context, force bool) {
	if d.opt.DisableIngest {
		return
	}
	d.ingMu.Lock()
	defer d.ingMu.Unlock()
	if d.cxIn != nil || d.moving() {
		return
	}
	var dirs []string
	switch d.opt.CodexDir {
	case "":
		dirs = codex.Dirs()
	case "off":
	default:
		dirs = []string{d.opt.CodexDir}
	}
	if len(dirs) == 0 {
		return
	}
	dir := strings.Join(dirs, string(os.PathListSeparator))
	// Announce only after a listing succeeds, for the same reason the OpenCode
	// reader waits for a read: a directory that exists but holds nothing we
	// understand should not promise the user their sessions are being read.
	ts, err := codex.ListAll(dirs)
	if err != nil {
		d.log.Warn("codex transcripts found but not readable", "component", "codex", "dir", dir, "err", err)
		return
	}
	if len(ts) == 0 && !force {
		return
	}
	in := codex.NewIngester(dirs, d.rec, d.log, 5*time.Second)
	in.Link = d.link
	in.OnTurnDone = d.turnDone
	in.OnExec = d.observeExec
	d.cxIn = in
	done := d.beginFirstRead(ctx)
	in.FirstRead = done
	go func() {
		defer done()
		if err := in.Run(ctx); err != nil && ctx.Err() == nil {
			d.log.Error("codex ingest stopped", "component", "codex", "err", err)
		}
	}()
	d.log.Info("codex sessions are being read", "component", "codex", "dir", dir, "transcripts", len(ts))
}

// relink resumes watching sessions a previous daemon started and this one
// reattached (ADR-033): what Spawn's caller sets up for a new session would
// otherwise stop at the restart. An OpenCode TUI's stream is followed again
// (and its id learned, if the last run had not yet); a Codex session not yet
// linked to its thread is expected again; a Gemini session's telemetry is
// tracked again. Claude Code needs nothing: its hooks and transcript do not
// go through the daemon's memory.
func (d *Daemon) relink(ctx context.Context, back []*agents.Agent) {
	for _, ag := range back {
		native := ""
		if s, err := store.GetSession(ctx, d.store.DB(), ag.SessionID); err == nil {
			native = s.NativeID
		}
		switch {
		case ag.Kind == agents.AgentOpenCode && ag.Port > 0:
			if native == "" {
				go d.linkOpenCode(ag)
			} else {
				go d.followOpenCode(ag, native)
			}
		case ag.Kind == agents.AgentCodex && native == "":
			d.link.Expect(agents.AgentCodex, ag.SessionID, ag.Cwd, ag.StartedAt, true)
		case ag.Kind == agents.AgentHermes && native == "":
			d.link.Expect(agents.AgentHermes, ag.SessionID, ag.Cwd, ag.StartedAt, true)
		case ag.Kind == agents.AgentCursor && native == "":
			d.link.Expect(agents.AgentCursor, ag.SessionID, ag.Cwd, ag.StartedAt, true)
		case ag.Kind == agents.AgentGemini && d.gemIn != nil:
			d.gemIn.Track(ag.SessionID, ag.Cwd)
		}
	}
}

// linkOpenCode learns the id OpenCode gives a session Caprock started, from
// the TUI's own server on the port Caprock chose, and links the two. It then
// follows that server's stream for as long as the process lives, so the
// session's cost appears as it is spent rather than on the next poll.
func (d *Daemon) linkOpenCode(ag *agents.Agent) {
	ctx, cancel := context.WithCancel(d.baseCtx)
	defer cancel()
	go func() {
		select {
		case <-ag.Done():
		case <-ctx.Done():
		}
		cancel()
	}()
	url := "http://127.0.0.1:" + strconv.Itoa(ag.Port)
	nativeID, err := opencode.WaitCreated(ctx, url)
	if err != nil || nativeID == "" {
		// The process ended before anything was sent: nothing to link.
		return
	}
	d.link.Claim(ctx, agents.AgentOpenCode, ag.SessionID, nativeID)
	d.streamOpenCode(ctx, url, nativeID)
}

// followOpenCode follows the stream of an OpenCode session already linked to
// its id — one a previous daemon started and this one reattached.
func (d *Daemon) followOpenCode(ag *agents.Agent, nativeID string) {
	ctx, cancel := context.WithCancel(d.baseCtx)
	defer cancel()
	go func() {
		select {
		case <-ag.Done():
		case <-ctx.Done():
		}
		cancel()
	}()
	d.streamOpenCode(ctx, "http://127.0.0.1:"+strconv.Itoa(ag.Port), nativeID)
}

func (d *Daemon) streamOpenCode(ctx context.Context, url, nativeID string) {
	// On a machine where OpenCode had never run, this session created the
	// database.
	if !d.startOpenCode(d.baseCtx) {
		return
	}
	in := d.openCodeIngester()
	in.Touch(ctx, nativeID)
	opencode.NewStreamer(url, d.log).Run(ctx, func(id string) { in.Touch(ctx, id) })
}

// cursorStats reports the Cursor editor reader, or nil when it is not running.
func (d *Daemon) cursorStats() *cursor.Stats {
	d.ingMu.Lock()
	in := d.cuIn
	d.ingMu.Unlock()
	if in == nil {
		return nil
	}
	st := in.Stats()
	return &st
}

// cursorKnows reports whether the editor reader holds a chat, so a hook for
// it is left to that reader. False while no editor database is read.
func (d *Daemon) cursorKnows(id string) bool {
	d.ingMu.Lock()
	in := d.cuIn
	d.ingMu.Unlock()
	return in != nil && in.Known(id)
}

// cursorDBPath is the editor database the Cursor reader would open: the
// configured path, "off", or Cursor's own, "" while there is none.
func (d *Daemon) cursorDBPath() string {
	if p := d.opt.CursorDB; p != "" {
		return p
	}
	return cursor.DBPath()
}

// startCursor starts reading the Cursor editor's database when this machine
// has one and the reader is not running yet, and reports whether it is
// running. A database that cannot be read is warned about and skipped.
func (d *Daemon) startCursor(ctx context.Context) bool {
	if d.opt.DisableIngest {
		return false
	}
	d.ingMu.Lock()
	defer d.ingMu.Unlock()
	if d.cuIn != nil {
		return true
	}
	if d.moving() {
		return false
	}
	p := d.cursorDBPath()
	if p == "off" || p == "" {
		return false
	}
	db, err := cursor.Open(p)
	if err != nil {
		d.log.Warn("cursor found but not readable", "component", "cursor", "path", p, "err", err)
		return false
	}
	if _, err := cursor.Composers(ctx, db); err != nil {
		d.log.Warn("cursor database found but not readable; skipping", "component", "cursor", "path", p, "err", err)
		_ = db.Close()
		return false
	}
	userDir := cursor.UserDir()
	if d.opt.CursorDB != "" {
		userDir = filepath.Dir(filepath.Dir(p))
	}
	in := cursor.NewIngester(db, p, userDir, d.rec, d.log, 10*time.Second)
	d.cuIn = in
	done := d.beginFirstRead(ctx)
	in.FirstRead = done
	go func() {
		defer done()
		defer db.Close()
		if err := in.Run(ctx); err != nil {
			d.log.Error("cursor ingest stopped", "component", "cursor", "err", err)
		}
	}()
	d.log.Info("cursor chats are being read", "component", "cursor", "db", p)
	return true
}

// awaitCursor starts the Cursor reader once the editor's database appears.
func (d *Daemon) awaitCursor(ctx context.Context, every time.Duration) {
	wait := every
	t := time.NewTimer(wait)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		p := d.cursorDBPath()
		if p == "off" {
			return
		}
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				if d.startCursor(ctx) {
					return
				}
				if wait < 5*time.Minute {
					wait *= 2
				}
			}
		}
		t.Reset(wait)
	}
}

// cursorHooks reports, installs or removes Caprock's Cursor hooks — the
// user's click on the Cost screen (ADR-095).
func (d *Daemon) cursorHooks(_ context.Context, action string) (any, error) {
	p := cursor.HooksPath()
	if p == "" {
		return nil, errors.New("no home directory to find ~/.cursor in")
	}
	switch action {
	case "install":
		if err := hooks.EnsureShim(d.opt.DataDir); err != nil {
			return nil, err
		}
		return cursor.InstallHooks(p, hooks.ShimCommand(d.opt.DataDir))
	case "uninstall":
		return cursor.UninstallHooks(p)
	}
	return cursor.InspectHooks(p)
}

// hermesStats reports the Hermes Agent reader, or nil when it is not running.
func (d *Daemon) hermesStats() *hermes.Stats {
	d.ingMu.Lock()
	in := d.hmIn
	d.ingMu.Unlock()
	if in == nil {
		return nil
	}
	st := in.Stats()
	return &st
}

// hermesDBPath is the database the Hermes reader would open: the configured
// path, "off", or Hermes's own, "" while there is none.
func (d *Daemon) hermesDBPath() string {
	if p := d.opt.HermesDB; p != "" {
		return p
	}
	return hermes.DBPath()
}

// startHermes starts reading Hermes Agent's database when this machine has
// one and the reader is not running yet, and reports whether it is running.
// Like OpenCode's, the read is a convenience: a database that cannot be read
// is warned about and skipped, never a reason to fail startup.
func (d *Daemon) startHermes(ctx context.Context) bool {
	if d.opt.DisableIngest {
		return false
	}
	d.ingMu.Lock()
	defer d.ingMu.Unlock()
	if d.hmIn != nil {
		return true
	}
	if d.moving() {
		return false
	}
	p := d.hermesDBPath()
	if p == "off" || p == "" {
		return false
	}
	db, err := hermes.Open(p)
	if err != nil {
		d.log.Warn("hermes found but not readable", "component", "hermes", "path", p, "err", err)
		return false
	}
	// Announced only after a read succeeds: SQLite opens lazily, and a file
	// that is not a database opens without complaint.
	if _, err := hermes.Sessions(ctx, db); err != nil {
		d.log.Warn("hermes database found but not readable; skipping", "component", "hermes", "path", p, "err", err)
		_ = db.Close()
		return false
	}
	in := hermes.NewIngester(db, d.rec, d.log, 5*time.Second)
	in.Gate.Path = p
	in.Link = d.link
	d.hmIn = in
	done := d.beginFirstRead(ctx)
	in.FirstRead = done
	go func() {
		defer done()
		defer db.Close()
		if err := in.Run(ctx); err != nil {
			d.log.Error("hermes ingest stopped", "component", "hermes", "err", err)
		}
	}()
	d.log.Info("hermes sessions are being read", "component", "hermes", "db", p)
	return true
}

// awaitHermes starts the Hermes reader once Hermes's database appears, as
// awaitOpenCode does for OpenCode's: on a machine where Hermes was installed
// but never run, the first conversation creates it.
func (d *Daemon) awaitHermes(ctx context.Context, every time.Duration) {
	wait := every
	t := time.NewTimer(wait)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		p := d.hermesDBPath()
		if p == "off" {
			return
		}
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				if d.startHermes(ctx) {
					return
				}
				if wait < 5*time.Minute {
					wait *= 2
				}
			}
		}
		t.Reset(wait)
	}
}

// deepseekStats reports the DeepSeek Harness reader, or nil when it is not
// running.
func (d *Daemon) deepseekStats() *deepseek.Stats {
	if d.dsIn == nil {
		return nil
	}
	st := d.dsIn.Stats()
	return &st
}

// EnableLAN opens the second listener on this machine's private address, so a
// device on the same network can reach the dashboard after pairing.
//
// Callable while the daemon runs, because the dashboard is where a person is
// when they decide they want this — and the alternative was "restart it from a
// terminal", which on a machine you are reading from a tablet is advice to
// give up. `caprock up --lan` still works and does the same thing at startup.
//
// Not remembered across a restart unless the owner ticks *Keep on after
// Caprock restarts* (LANKeepOn, ADR-060): a laptop opened somewhere you do
// not trust should not carry a decision made at home without being asked.
func (d *Daemon) EnableLAN() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.lanLn != nil {
		// Already listening; asking twice is not an error. But Tailscale may
		// have come up since (installed while access was on): listen on its
		// address too, so the panel's next look offers it without the old
		// "turn phone access off and on". The first listener is untouched,
		// so a phone on the Wi-Fi does not notice.
		d.adoptTailscaleLocked()
		return d.lanURL, nil
	}
	if d.srv == nil {
		return "", errors.New("the daemon is not serving yet")
	}
	ip, err := lan.Address()
	if err != nil {
		return "", fmt.Errorf("this machine has no private network address — is it on a network? (%w)", err)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(d.port)))
	if err != nil {
		return "", fmt.Errorf("could not listen on %s: %w", ip, err)
	}
	d.lanLn, d.lanIP, d.lanIP2 = ln, ip, lan.Other(ip)
	d.lanURL = "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(d.port))
	if d.pairing == nil {
		d.pairing = pairing.New()
		if snap, err := config.ReadDevices(d.opt.DataDir); err == nil {
			d.pairing.Load(snap)
		}
	}
	// The API holds these by value, so it is told rather than asked.
	d.api.SetLAN(d.pairing, d.lanURL)
	srv := d.srv
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			d.log.Warn("LAN listener stopped", "component", "daemon", "err", err)
		}
	}()
	d.log.Info("now also listening on the local network — devices must pair before they get in",
		"component", "daemon", "url", d.lanURL)
	ctx := d.baseCtx
	if ctx == nil {
		ctx = context.Background()
	}
	d.listenAlternateLocked(ctx)
	return d.lanURL, nil
}

// listenAlternateLocked opens the listener on the other kind of address than
// the first — the Tailscale address beside a LAN one, or the reverse — so the
// pairing panel can offer a QR for each (WP-15). Still a named address, never
// 0.0.0.0, and one more at most. A failure is logged and survived: the first
// address still works. The MagicDNS name of a Tailscale address is looked up
// in the background (`tailscale status --json`, read-only) and added when it
// answers. Callers hold d.mu.
func (d *Daemon) listenAlternateLocked(ctx context.Context) {
	urls := []string{}
	var tsIP net.IP
	if lan.Tunnelled(d.lanIP) {
		tsIP = d.lanIP
	}
	if d.lanIP2 != nil {
		ln, err := net.Listen("tcp", net.JoinHostPort(d.lanIP2.String(), strconv.Itoa(d.port)))
		if err != nil {
			d.log.Warn("could not also listen on the second network address", "component", "daemon", "addr", d.lanIP2.String(), "err", err)
			d.lanIP2 = nil
		} else {
			d.lanLn2 = ln
			srv := d.srv
			go func() {
				if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
					d.log.Warn("second network listener stopped", "component", "daemon", "err", err)
				}
			}()
			urls = append(urls, "http://"+net.JoinHostPort(d.lanIP2.String(), strconv.Itoa(d.port)))
			if lan.Tunnelled(d.lanIP2) {
				tsIP = d.lanIP2
			}
			d.log.Info("also listening on the second network address", "component", "daemon", "url", urls[0])
		}
	}
	d.api.SetLANAlternates(urls)
	if tsIP == nil {
		return
	}
	first, port := d.lanLn, d.port
	go func() {
		name := lan.MagicDNSName(ctx, tsIP)
		if name == "" {
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.lanLn != first { // turned off, or on again, meanwhile
			return
		}
		d.api.SetLANAlternates(append(urls, "http://"+net.JoinHostPort(name, strconv.Itoa(port))))
	}()
}

// adoptTailscaleLocked listens on a Tailscale address that appeared after
// network access was turned on, when nothing listens on one yet. Callers hold
// d.mu.
func (d *Daemon) adoptTailscaleLocked() {
	if d.lanLn2 != nil || d.lanIP == nil || lan.Tunnelled(d.lanIP) {
		return
	}
	ts := lan.Other(d.lanIP)
	if ts == nil || !lan.Tunnelled(ts) {
		return
	}
	d.lanIP2 = ts
	ctx := d.baseCtx
	if ctx == nil {
		ctx = context.Background()
	}
	d.listenAlternateLocked(ctx)
}

// LANKeepOn reports whether phone access is turned back on at start (ADR-060).
func (d *Daemon) LANKeepOn() bool { return d.config().LANKeepOn }

// SetLANKeepOn stores whether phone access is turned back on at start.
func (d *Daemon) SetLANKeepOn(on bool) error {
	d.cfgMu.Lock()
	if d.opt.Config.LANKeepOn == on {
		d.cfgMu.Unlock()
		return nil
	}
	d.opt.Config.LANKeepOn = on
	cfg := d.opt.Config
	d.cfgMu.Unlock()
	return config.Save(d.opt.DataDir, cfg)
}

// DisableLAN closes the second listener. Paired devices are kept — they are the
// guest list, not the open door — so turning it back on does not mean walking
// to the tablet again.
func (d *Daemon) DisableLAN() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.lanLn == nil {
		return nil
	}
	err := d.lanLn.Close()
	if d.lanLn2 != nil {
		_ = d.lanLn2.Close()
	}
	d.lanLn, d.lanIP, d.lanURL = nil, nil, ""
	d.lanLn2, d.lanIP2 = nil, nil
	d.api.SetLAN(d.remoteStoreLocked(), "")
	d.log.Info("stopped listening on the local network", "component", "daemon")
	return err
}

// bypassAccepted and acceptBypass read and write Claude Code's bypass
// consent in the settings file this daemon reports on (ADR-041).
func bypassAccepted() (bool, error) {
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return false, err
	}
	return hooks.BypassAccepted(sp)
}

func acceptBypass() error {
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return err
	}
	_, err = hooks.AcceptBypass(sp)
	return err
}

// readRetention and keepTranscripts read and write how long Claude Code
// keeps transcripts (cleanupPeriodDays) in the same settings file.
func readRetention() (int, bool, error) {
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return hooks.DefaultRetentionDays, false, err
	}
	r, err := hooks.ReadRetention(sp)
	if err != nil {
		return hooks.DefaultRetentionDays, false, err
	}
	return r.Days, r.Set, nil
}

func keepTranscripts(days int) error {
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return err
	}
	_, err = hooks.KeepTranscripts(sp, days)
	return err
}

// installHooks is POST /v1/hooks/install: the same install as the CLI's, into
// the settings file this daemon reports on in /v1/status.
func (d *Daemon) installHooks(context.Context) (any, error) {
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return nil, err
	}
	st, backup, err := hooks.InstallFor(d.opt.DataDir, sp)
	if err != nil {
		return nil, err
	}
	d.ensureStatusline(sp)
	return struct {
		Hooks  hooks.Status `json:"hooks"`
		Backup string       `json:"backup,omitempty"`
	}{st, backup}, nil
}
