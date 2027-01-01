// Package api serves the loopback HTTP surface: REST queries under /v1, the
// /v1/live WebSocket, the hook receiver, and the embedded dashboard at /.
// Contract: .ai/03-contracts.md § HTTP API. JSON is snake_case, money is USD
// float, tokens are int64.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/agentcat"
	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/brainbackup"
	"github.com/dspv/caprock/internal/bus"
	capguard "github.com/dspv/caprock/internal/cap"
	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/contexttax"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/devshare"
	"github.com/dspv/caprock/internal/editor"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/gitdiff"
	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/keepawake"
	"github.com/dspv/caprock/internal/license"
	"github.com/dspv/caprock/internal/liveshare"
	"github.com/dspv/caprock/internal/loop"
	"github.com/dspv/caprock/internal/modules"
	"github.com/dspv/caprock/internal/morning"
	"github.com/dspv/caprock/internal/narrate"
	"github.com/dspv/caprock/internal/nativeterm"
	"github.com/dspv/caprock/internal/obsidian"
	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/otherapps"
	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/planshare"
	"github.com/dspv/caprock/internal/pocket"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/internal/templates"
	"github.com/dspv/caprock/internal/update"
)

// Deps is everything the API needs from the daemon.
type Deps struct {
	Store *store.Store
	// Pairing decides which devices on the local network may be served. Nil
	// when LAN access is off, which is the default and the usual case — see
	// lanauth.go.
	Pairing *pairing.Store
	// LANURL is the address a second device types in, empty when LAN access is
	// off. Shown on the pairing screen and encoded in its QR code.
	LANURL string
	Bus    *bus.Bus
	Table  *cost.Table
	Log    *slog.Logger
	Hook   http.Handler // POST /v1/hook (hookd)
	// CursorHook serves POST /v1/hook/cursor: Cursor's hooks, forwarded by
	// `caprock-hook cursor` (ADR-095). Nil leaves the route out.
	CursorHook http.Handler
	// BrainHook serves POST /v1/hook/brain/{agent}: another agent's 2nd
	// Brain hooks — Gemini CLI's SessionStart and BeforeAgent — forwarded
	// by `caprock-hook <agent>` (ADR-115). Nil leaves the route out.
	BrainHook http.Handler
	// CursorHooks reports ("" ), installs ("install") or removes
	// ("uninstall") Caprock's entries in ~/.cursor/hooks.json — only on the
	// user's click. Nil answers 501.
	CursorHooks func(ctx context.Context, action string) (any, error)
	// SessionMCP runs `claude mcp list` for a Claude Code session, in its
	// folder on its sign-in (GET /v1/sessions/{id}/mcp, #1345). Nil answers
	// 501.
	SessionMCP func(ctx context.Context, sess store.Session, refresh bool) (agents.MCPList, error)
	// CodexHelper is whether Codex is installed and signed in here, for the
	// Connectors section's *Codex as a helper* switch (#1351); SetCodexHelper
	// turns it on or off for a session's project (PUT
	// /v1/sessions/{id}/codex-helper). Nil leaves the switch out (GET) and
	// answers 501 (PUT).
	CodexHelper    func(ctx context.Context) agents.CodexHelper
	SetCodexHelper func(ctx context.Context, sess store.Session, on bool) error
	// Reporter sends a weekly report on demand, so somebody can find out
	// whether their bot works without waiting for Monday. Nil disables the
	// endpoint rather than crashing it.
	Reporter ReportSender
	// Telegram is the bridge to the owner's bot (ADR-047): its setup and
	// pairing. Nil answers 501.
	Telegram TelegramController
	// TelegramVia sends this machine's Telegram messages through another
	// computer's bot, and moves that bot here (ADR-047, amended
	// 2026-11-27). Nil answers 501.
	TelegramVia TelegramVia
	// Alerts sends a test phone alert on demand (ADR-036). Nil disables the
	// endpoint.
	Alerts AlertSender
	// Morning sends the Morning summary on demand (ADR-092).
	Morning MorningSender
	// PhoneLink sends the phone's page address to the owner's Telegram chat
	// ("Send the link to my phone", Settings → Use on your phone). Nil
	// answers 501.
	PhoneLink PhoneLinkSender
	UI        fs.FS // embedded dashboard (index.html at root); nil ⇒ placeholder
	Version   string
	// KeepParts keeps the summaries' per-session parts in the database
	// across restarts (store.PartsCache.Keep, migration 0093). The daemon
	// sets it; a test server keeps them in memory only.
	KeepParts bool
	// Status returns daemon/ingest/hooks status for /v1/status.
	Status func(ctx context.Context) any
	// InstallHooks registers the shim in Claude Code's settings, as
	// `caprock hooks install` does, and returns what is registered after.
	// nil ⇒ 501.
	InstallHooks func(ctx context.Context) (any, error)
	// BypassAccepted reports whether the user accepted Claude Code's one-time
	// bypass warning (hooks.BypassKey in user settings); AcceptBypass records
	// that they accepted Caprock's copy of it (ADR-041). nil ⇒ not checked,
	// and the route answers 501.
	BypassAccepted func() (bool, error)
	AcceptBypass   func() error
	// SetComputerName keeps this computer's own name (PUT /v1/computer/name;
	// "" goes back to the host name) and answers the name it is called now.
	// nil ⇒ 501.
	SetComputerName func(name string) (string, error)
	// ReadRetention reads how long Claude Code keeps transcripts
	// (cleanupPeriodDays in user settings: the period applied, and whether
	// the settings name one); KeepTranscripts writes that period. nil ⇒ 501
	// (retention.go).
	ReadRetention   func() (days int, set bool, err error)
	KeepTranscripts func(days int) error
	// KeepTranscriptDays is what KeepTranscripts is asked to write; 0 is
	// 36500 (hooks.KeepRetentionDays).
	KeepTranscriptDays int
	// Storage returns what the data directory holds for /v1/storage. nil ⇒ 501.
	Storage func(ctx context.Context) any
	// StoragePack is GET /v1/storage/pack: the compression job and the
	// pack — offered, running or last done — cheap enough to poll.
	// StartPack starts a pack for POST /v1/storage/pack; on an error it
	// returns the status to answer with. nil ⇒ 501.
	StoragePack func(ctx context.Context) any
	StartPack   func(ctx context.Context) (any, int, error)
	// Resources returns the resource meter's figures for GET /v1/resources;
	// ReapOrphans stops orphaned pty-hosts for POST /v1/resources/reap.
	// nil ⇒ 501.
	Resources   func(ctx context.Context) any
	ReapOrphans func(ctx context.Context) (any, error)
	// ResourceHistory returns the meter's kept samples after a unix-ms
	// time for GET /v1/resources/history. nil ⇒ 501.
	ResourceHistory func(sinceMs int64) any
	// Footprint returns what Caprock costs this machine for GET
	// /v1/footprint; orphans is ?orphans=1, which answers with the orphan
	// list (at most 30 s old), and fresh is &fresh=1, which takes it now.
	// StopOrphans stops processes from that list for POST
	// /v1/footprint/orphans/stop; force (the second click on one that
	// outlived SIGTERM) sends SIGKILL; skipHeld (Free up memory) refuses a
	// listed process the scan holds (its `hold`). nil ⇒ 501.
	Footprint   func(ctx context.Context, orphans, fresh bool) any
	StopOrphans func(ctx context.Context, targets []OrphanTarget, force, skipHeld bool) any
	// SystemMemory returns the machine's memory with the agents' states and
	// the other apps for GET /v1/system/memory; paired leaves the apps'
	// names out; front is ?front=, the session whose tab is in front of the
	// asking dashboard, never offered. EndIdleAgents ends the named idle
	// agents Caprock started for POST /v1/system/memory/end-idle, front
	// likewise. nil => 501.
	SystemMemory  func(ctx context.Context, paired bool, front string) any
	EndIdleAgents func(ctx context.Context, sessionIDs []string, front string) any
	// RestartEnd ends a heavy agent Caprock started and waits for it to exit,
	// so the dashboard can continue it fresh: POST /v1/system/memory/restart.
	RestartEnd func(ctx context.Context, sessionID string) any
	// KeepAwake returns whether the computer is being kept awake, for GET
	// /v1/keepawake (keepawake.Status). Nil ⇒ 501.
	KeepAwake func() any
	// OpenTabs keeps which sessions a dashboard has a tab for, for PUT
	// /v1/tabs: a session with a tab is never ended for idling
	// (daemon/endidle.go). nil ⇒ 501.
	OpenTabs func(viewer string, sessions []string) error
	// LatestTabs is the reported list GET /v1/tabs answers with, in tab-strip
	// order: the window on screen whose tabs changed last; ok is false when
	// no viewer's report counts. nil ⇒ 501.
	LatestTabs func() (sessions []string, at int64, ok bool)
	// PendingTabs keeps the sessions POST /v1/agents was asked to open as a
	// tab (open_tab) until a window claims one (tabs.go). nil ⇒ open_tab is
	// ignored and the pending routes answer 501.
	PendingTabs PendingTabKeeper
	// WindowStop returns the plan-window stop's state for GET
	// /v1/window-stop: the share, whether a licence is active, the figures it
	// acts on and how fresh they are, and the sessions it has paused. nil ⇒ 501.
	WindowStop func(ctx context.Context) any
	// RateLimitsRecorded is called after POST /v1/statusline stores new plan
	// figures, so the plan-window stop checks them the moment they arrive.
	RateLimitsRecorded func(ctx context.Context)
	// Started is when this daemon came up. The burn tile needs it: in the
	// first minutes there is less history than the window it divides by.
	Started time.Time
	// LAN switches network access on and off while the daemon runs. Nil in
	// builds or tests that do not serve; then the switch reports itself as
	// unavailable rather than pretending.
	LAN interface {
		EnableLAN() (string, error)
		DisableLAN() error
		// LANKeepOn and SetLANKeepOn read and store *Keep on after Caprock
		// restarts* (ADR-060).
		LANKeepOn() bool
		SetLANKeepOn(on bool) error
	}
	// Remote is access from anywhere, through a relay (ADR-058): its state for
	// the pairing panel and the switch. Nil in builds or tests without it.
	Remote RemoteControl
	// Machines are the other computers this machine reaches (ADR-067,
	// machines.go); nil in a build or test without them.
	Machines Machines
	// Far reaches sessions here from the user's other computers (ADR-123,
	// amended 2026-12-30). nil ⇒ its routes return 501.
	Far FarController
	// Join is join keys (ADR-108, join.go): making one here, and using one
	// from another computer. Nil answers 501.
	Join JoinControl
	// Codes is join codes (ADR-108 amended 2026-12-15, joincode.go): showing
	// one on a new computer, and typing one on the computer the user works
	// on. Nil answers 501.
	Codes CodeControl
	// Talks is Talks (ADR-110, talks.go): the people linked, their Talks and
	// the inbox their Caprocks deliver to. Nil answers 501.
	Talks TalksControl
	// Servers makes a new server's setup script with a server join key in it
	// (ADR-109, serverscript.go). Nil answers 501.
	Servers ServerScripts
	// Orders is a ready server bought from Caprock (ADR-114,
	// serverorder.go). Nil answers 501, and an empty list.
	Orders ServerOrders
	// Secrets is Send secrets (ADR-107, secretshare.go): what this machine
	// can send, and where what arrives is kept. Nil answers 501.
	Secrets SecretShare
	// Carry brings Git and forge sign-ins to a linked computer (ADR-113,
	// carry.go). Nil answers 501.
	Carry Carrier
	// BrainSync is one 2nd Brain across the user's linked computers
	// (ADR-118, brainsync.go). Nil answers 501, and a status with nothing.
	BrainSync BrainSync
	// DevShare opens a local dev server on a phone on the same Wi-Fi
	// (ADR-087, devshare.go). Nil answers 501.
	DevShare *devshare.Manager
	// LiveShare shows one session live, read-only, to other people by a link
	// (ADR-132, liveshare.go). Nil answers 501.
	LiveShare *liveshare.Manager
	// TLDR is what AI;DR squeezes an answer with (ADR-072): the user's own
	// claude, through Second Brain's runner. Nil in builds or tests without
	// it, and POST /v1/events/{id}/tldr answers 503 for a long answer.
	TLDR brain.Runner
	// BrainAuto is Second Brain's automatic extraction (ADR-063). Nil in
	// builds or tests without it; the graph and manual drops work either way.
	BrainAuto BrainAuto
	// InstructionDrafts drafts projects' instructions with 2nd Brain's
	// reader (ADR-122). Nil answers 501.
	InstructionDrafts InstructionDrafts
	// BrainBackup is 2nd Brain's end-to-end encrypted cloud backup (ADR-119,
	// brainbackup.go). Nil answers 501.
	BrainBackup *brainbackup.Service
	// Obsidian imports local Markdown vaults; nil without the importer.
	Obsidian *obsidian.Service
	// Omi brings the user's Omi memories into 2nd Brain once they connect
	// it (ADR-128); nil answers 503.
	Omi *omi.Service
	// Pocket brings the user's Pocket recordings into 2nd Brain once they
	// paste a Pocket API key in Settings → Pocket (ADR-128 amended 2026-12-19).
	Pocket *pocket.Service
	// BrainCopies writes copies of 2nd Brain into folders the user picked
	// (ADR-117); nil without it.
	BrainCopies *obsidian.Exporter
	// BrainHandoffState says whether a new session in a repository would be
	// served a handoff at all — Memory between sessions on, a passage left
	// recently enough — for GET /v1/brain/handoff. Nil in tests; the
	// memories are listed either way.
	BrainHandoffState func(ctx context.Context, project string) BrainHandoffState
	// ActiveLoops reports whether a session currently has an unexpired loop alert.
	ActiveLoops func(sessionID string) *loop.Alert
	// LoopK and LoopWindow are the loop detector's settings, so the Week
	// card's longest loop is found by the same rule as the live alert. Zero
	// means the detector's defaults.
	LoopK      int
	LoopWindow time.Duration
	// IdleAfter is the silence threshold for the idle badge.
	IdleAfter time.Duration
	// HooksOn reports whether Caprock's hooks are registered in Claude
	// Code's settings, so a session of its that sent none is held at a
	// prompt (narrate.HeldAtStart). Nil reads as off: nothing is inferred.
	HooksOn func() bool
	// ScriptRun reports whether a live session was started by a script, not
	// a person: a `codex exec` run or a `claude -p` run (SessionSummary.
	// ScriptRun). Nil reads as never.
	ScriptRun func(store.Session) bool
	Now       func() time.Time
	// Token gates POST /v1/shutdown (same per-run token the shim uses).
	Token string
	// Shutdown is invoked by POST /v1/shutdown (caprock down).
	Shutdown func()
	// Team is Caprock Teams (ADR-120): its routes answer 404 until this
	// computer joins. Nil in tests that do not need it.
	Team *team.Controller
	// AskGemini answers one prompt on the user's own key and records what it
	// cost. nil ⇒ the endpoint returns 501. See ADR-023.
	AskGemini func(ctx context.Context, model, prompt string) (any, error)
	// Agents is the Phase 1 owned-session manager (nil ⇒ endpoints return 501).
	Agents AgentController
	// Queue holds what the chat field sends while a turn runs (ADR-053).
	// nil ⇒ /v1/agents/{id}/queue returns 501.
	Queue Queuer
	// Neighbours lets sessions in one checkout see and message each other
	// (ADR-123). nil ⇒ /v1/neighbours returns 501.
	Neighbours NeighboursController
	// Handovers holds one session's task for another until the user approves
	// it on a paired phone or this computer's dashboard, or a standing rule
	// matches it (ADR-127). nil ⇒ /v1/handovers returns 501.
	Handovers HandoverController
	// Board assembles the Queue view (GET /v1/queue). nil ⇒ 501.
	Board QueueBoarder
	// Work assembles the Work board (GET /v1/work, ADR-064). nil ⇒ 501.
	Work WorkBoarder
	// Catalog answers the agent pickers and keeps the custom agents
	// (ADR-046). nil ⇒ /v1/agents/catalog and /v1/agents/custom return 501.
	Catalog AgentCatalog
	// Setup gathers the setup checklist's facts (ADR-099). nil ⇒ GET /v1/setup
	// returns 501.
	Setup SetupFacts
	// MCP reads and changes whether `caprock mcp` is registered with Claude
	// Code and Codex (ADR-078). nil ⇒ /v1/mcp/agents returns 501.
	MCP MCPRegistrar
	// Subscriptions keeps the sign-ins of Settings → Subscriptions (ADR-048).
	// nil ⇒ /v1/subscriptions returns 501.
	Subscriptions SubscriptionManager
	// PlanShare computes the rates behind the plan figures — plan dollars
	// and share of a week per API dollar, per sign-in (internal/planshare).
	// nil ⇒ /v1/plan-share returns 501.
	PlanShare func(ctx context.Context) (planshare.Response, error)
	// OtherApps scans for sessions from other agent tools that Caprock
	// already holds (internal/otherapps). nil ⇒ GET /v1/other-apps returns 501.
	OtherApps func(ctx context.Context) (otherapps.Report, error)
	// CodexHistory reads one Codex thread whose transcript is gone from
	// Codex's history store, read-only; ok false when there is none. nil ⇒
	// GET /v1/other-apps/codex-history/{id} returns 501.
	CodexHistory func(ctx context.Context, id string) (items []otherapps.HistoryItem, ok bool, err error)
	// AgentProcs is the live processes of Codex, OpenCode, Cursor and Hermes
	// (otherapps.ReadProcs, cached), which decide whether a session another
	// tool started is still running before Continue; nil, or a nil answer,
	// is a table that cannot be read, and then such a session not ended is
	// refused.
	AgentProcs func(ctx context.Context) *otherapps.Procs
	// Tasks is the Phase 2 hive-backed task board (nil ⇒ endpoints return 501).
	Tasks TaskController
	// Settings reads and persists the user-editable settings (the subscription
	// plan and whether release checks are on). nil ⇒ 501.
	Settings SettingsController
	// Update reports whether a newer release exists. nil ⇒ 501. It is only
	// ever consulted when the user enabled checks.
	Update UpdateController
	// UpdateBusy counts the sessions an app restart would interrupt — an
	// agent mid-turn or waiting on a permission prompt — for GET
	// /v1/update/busy, which the desktop app reads before it installs an
	// update on its own (ADR-042 as amended). nil ⇒ 501.
	UpdateBusy func(ctx context.Context) (int, error)
	// Terminals opens a session in the user's own terminal application. nil ⇒
	// the open-terminal endpoints return 501 and no session offers it.
	Terminals TerminalController
	// Editors opens a folder or a file in the user's own editor (F18). nil ⇒
	// the editor endpoints return 501.
	Editors EditorController
	// Browsers lists the web browsers installed here and opens a link in
	// one (the terminal link chooser). nil ⇒ the browser endpoints return 501.
	Browsers BrowserController
	// Projects is the projects list, its git state and clones (nil ⇒ the
	// /v1/projects endpoints return 501).
	Projects *projects.Service
	// Templates makes projects from the person's templates (ADR-065; nil ⇒
	// /v1/templates and /v1/projects/from-template return 501).
	Templates *templates.Service
	// GitHub is the GitHub integration (nil ⇒ the /v1/github endpoints
	// return 501).
	GitHub *github.Service
	// Shells starts and lists shell tabs (nil ⇒ /v1/shells returns 501).
	Shells ShellController
	// Mail serves /v1/mail/* (Caprock Mail, internal/mail). nil ⇒ 501.
	Mail http.Handler
	// Admin keeps the admin key for private modules, which live under
	// DataDir (ADR-076). nil ⇒ GET /v1/admin answers {admin:false} and the
	// module routes answer 404.
	Admin AdminController
	// AdminVerify checks an admin key; nil ⇒ modules.ParseKey, the key
	// compiled into the build. Tests pass a key pair of their own.
	AdminVerify func(key string) (modules.Grant, error)
	// ModuleNotify shows a module's desktop notification (POST
	// /v1/x/{id}/notify). nil ⇒ the route answers 204 and shows nothing.
	ModuleNotify ModuleNotifier
	// DataDir is where Caprock keeps its own state. Needed so a file pasted
	// into the terminal can be written somewhere Claude Code can read it by
	// path. Empty ⇒ POST /v1/paste returns 501.
	DataDir string
}

// AdminController keeps the admin key that opens private modules (ADR-076).
// The API verifies the key; the controller only stores it.
type AdminController interface {
	AdminKey() string
	SetAdminKey(string) error
}

// UpdateController is the subset of the release checker the API needs.
type UpdateController interface {
	Status(enabled bool, current string) update.Status
	Check(ctx context.Context, force bool) error
	// CheckSoon is the check a page asks for when its window comes to the
	// front: it reaches the network only when the last check is ten minutes
	// old (update.SoonInterval).
	CheckSoon(ctx context.Context) error
}

// SettingsController is the subset of config handling the API needs. Values are
// entered by the user and stored locally; Caprock never fetches them.
type SettingsController interface {
	Get() Settings
	Set(Settings) error
}

// Settings is the user-editable configuration exposed over the API. Caprock
// cannot detect how a user pays for Claude Code and never guesses — these
// values are stated by the user and stored locally.
type Settings struct {
	// UpdateChecks enables the release check (ADR-130) — one of the calls that can
	// leave the machine, all off unless the user turns them on.
	UpdateChecks bool `json:"update_checks"`
	// Memory decides whether a session opening a folder is told what the last
	// one left there. On unless someone turns it off; see ADR-030.
	Memory bool `json:"memory"`
	// MemoryHoldoutPct holds the handoff back from this share of new sessions
	// (0–50), to measure what it is worth. 0 holds nothing back.
	MemoryHoldoutPct int `json:"memory_holdout_pct"`
	// MemoryRecall lets a prompt that names something 2nd Brain knows bring
	// the memories it names (ADR-111). On unless someone turns it off.
	MemoryRecall bool `json:"memory_recall"`
	// PlanKind: "" (not stated), "flat" (Pro/Max/Ultra/Team), or "metered"
	// (API key, Bedrock, Vertex, Enterprise usage at API rates).
	PlanKind        string  `json:"plan_kind"`
	PlanLabel       string  `json:"plan_label"`
	PlanUSDPerMonth float64 `json:"plan_usd_per_month"`
	// LicenseKey unlocks the paid features, checked locally against the expiry
	// it carries (ADR-022). Empty is the ordinary state.
	LicenseKey string `json:"license_key,omitempty"`
	// CapUSDPerDay is the daily spend ceiling; 0 is off. Reaching it pauses the
	// sessions Caprock started and nothing else (rule 7).
	//
	// No omitempty: zero means "the cap is off", which is a state the UI has to
	// be able to read. Omitted, an off cap is indistinguishable from a daemon
	// too old to have the field, and the panel cannot tell "you turned this
	// off" from "this build cannot do it".
	CapUSDPerDay float64 `json:"cap_usd_per_day"`
	// WindowStopPct is the share of a Claude plan window at which Caprock
	// pauses the Claude Code sessions Caprock started until the window resets;
	// 0 is off. Like the cap it has no omitempty: 0 is a state the control
	// must read. Without a licence it is stored and shown but pauses nothing.
	WindowStopPct int `json:"window_stop_pct"`
	// ReportChatID is where the weekly report goes. Not a credential — a chat
	// id identifies a conversation and grants nothing — so it round-trips like
	// any other setting.
	ReportChatID string `json:"report_chat_id"`
	// ReportBotSet reports whether a bot token is stored, WITHOUT the token.
	//
	// The token is the first write-only field in this API: accepted by PUT,
	// never returned by GET. Every other setting round-trips, and the licence
	// key is echoed back plainly — but that key unlocks features on this
	// machine, while a bot token can send messages as somebody's bot. This
	// response is read on every settings render and by `caprock report`, and a
	// credential should not ride along on either. What a screen needs is
	// whether one is set, which is this.
	ReportBotSet bool `json:"report_bot_set"`
	// ReportBotToken is never serialised — the `-` tag is the mechanism that
	// makes "write-only" true rather than merely intended. It is set by the PUT
	// handler and read by the daemon; GET renders ReportBotSet instead.
	ReportBotToken string `json:"-"`
	// ReportBotWhere and DeepSeekKeyWhere say where each credential is kept —
	// the macOS login keychain, or a 0600 file with its path — so Settings can
	// say so. Absent when none is set.
	ReportBotWhere   *SecretWhere `json:"report_bot_where,omitempty"`
	DeepSeekKeyWhere *SecretWhere `json:"deepseek_key_where,omitempty"`
	// GeminiKeySet reports whether a Gemini key is available — from the
	// environment or entered here — without revealing it. Same write-only rule
	// as the bot token (ADR-025).
	GeminiKeySet bool `json:"gemini_key_set"`
	// GeminiKeyFromEnv says the key comes from GEMINI_API_KEY rather than from
	// the field, so the panel can say why editing it changes nothing.
	GeminiKeyFromEnv bool `json:"gemini_key_from_env"`
	// GeminiAPIKey is never serialised, for the same reason as the bot token.
	GeminiAPIKey string `json:"-"`
	// DeepSeekKeySet reports whether a DeepSeek key is stored, and
	// DeepSeekKeyHint shows its first and last few characters (MaskKey) so the
	// user can tell which key it is; the key itself is write-only, like the
	// two above.
	DeepSeekKeySet  bool   `json:"deepseek_key_set"`
	DeepSeekKeyHint string `json:"deepseek_key_hint,omitempty"`
	DeepSeekAPIKey  string `json:"-"`
	// KimiKeySet, KimiKeyHint and KimiKeyWhere are the same three for the
	// Kimi platform key; the key itself is write-only (kimi_api_key in PUT).
	KimiKeySet   bool         `json:"kimi_key_set"`
	KimiKeyHint  string       `json:"kimi_key_hint,omitempty"`
	KimiAPIKey   string       `json:"-"`
	KimiKeyWhere *SecretWhere `json:"kimi_key_where,omitempty"`
	// OpenRouterKeySet, OpenRouterKeyHint and OpenRouterKeyWhere are the same
	// three for the OpenRouter key (ADR-124); the key itself is write-only
	// (openrouter_api_key in PUT).
	OpenRouterKeySet   bool         `json:"openrouter_key_set"`
	OpenRouterKeyHint  string       `json:"openrouter_key_hint,omitempty"`
	OpenRouterAPIKey   string       `json:"-"`
	OpenRouterKeyWhere *SecretWhere `json:"openrouter_key_where,omitempty"`
	// LimitAction, LimitFallbacks and LimitReturn are Settings → When a
	// limit is reached (ADR-090): "ask", "auto" or "wait"; the targets
	// "auto" tries, in order; and whether a moved session goes back on its
	// own sign-in once that sign-in's window resets.
	LimitAction    string   `json:"limit_action"`
	LimitFallbacks []string `json:"limit_fallbacks"`
	LimitReturn    bool     `json:"limit_return_after_reset"`
	// ResumeAfterAPIError is Settings → After an API error (ADR-105): a
	// session Caprock started whose turn ended on a transient API error gets
	// "continue" typed in, after a pause, at most three times. On unless
	// turned off.
	ResumeAfterAPIError bool `json:"resume_after_api_error"`
	// Neighbours is Settings → Sessions in one repository (ADR-123): live
	// sessions in one checkout are told about each other at their hooks and
	// may message each other through the MCP tools. On unless turned off.
	Neighbours bool `json:"neighbours"`
	// OtherAppsOff is Settings → Sessions from other apps: the tools whose
	// folders Caprock does not read for that card (internal/otherapps ids).
	// Never null: an empty list is "read them all".
	OtherAppsOff []string `json:"other_apps_off"`
	// ReportLastError is why the last send failed, empty when it did not.
	//
	// A weekly message that silently stops arriving is the failure mode this
	// feature has: nobody notices an absence. Telegram's own words are kept
	// ("chat not found", "bot was blocked by the user") because both are things
	// only the user can fix.
	ReportLastError string `json:"report_last_error,omitempty"`
	// ReportLastSentMs is when a report last went out, 0 for never.
	ReportLastSentMs int64 `json:"report_last_sent_ms,omitempty"`
	// AlertApproval and AlertFinished are the phone alerts' two switches, off
	// unless turned on; they send nothing until a bot is configured
	// (ADR-036). Free, unlike the weekly report that shares the bot.
	AlertApproval bool `json:"alert_approval"`
	AlertFinished bool `json:"alert_finished"`
	// AlertReply puts the first line of the final reply in a finished alert;
	// on unless turned off.
	AlertReply bool `json:"alert_reply"`
	// AlertDone sends a turn that asked nothing (Done) as a finished alert;
	// on unless turned off. The desktop app never notifies one.
	AlertDone bool `json:"alert_done"`
	// TelegramChat is the two-way Telegram switch (ADR-047, free);
	// TelegramCode keeps code blocks in the replies sent there. Both off
	// unless turned on.
	TelegramChat bool `json:"telegram_chat"`
	TelegramCode bool `json:"telegram_code"`
	// TelegramVia is the computer this machine sends its Telegram messages
	// through (ADR-047, amended 2026-11-27); empty for none. Read-only here:
	// PUT and DELETE /v1/telegram/via set it.
	TelegramVia string `json:"telegram_via,omitempty"`
	// MorningSummary is the daily Telegram summary (ADR-092), off unless
	// turned on; MorningSummaryAt its local time, "HH:MM" (08:00 until
	// chosen). The last send's time and error are read-only.
	MorningSummary   bool   `json:"morning_summary"`
	MorningSummaryAt string `json:"morning_summary_at"`
	// CompressToolOutput stores older tool payloads compressed, done while
	// idle (ADR-093); off unless turned on.
	CompressToolOutput bool `json:"compress_tool_output"`
	// CarrySignIns brings Git and GitHub/GitLab sign-ins to a computer
	// linked here by themselves (ADR-113); on unless turned off.
	CarrySignIns bool `json:"carry_sign_ins"`
	// BrainShare makes 2nd Brain one memory across the user's linked
	// computers (ADR-118); on unless turned off.
	BrainShare              bool   `json:"brain_share"`
	MorningSummaryLastMs    int64  `json:"morning_summary_last_sent_ms,omitempty"`
	MorningSummaryLastError string `json:"morning_summary_last_error,omitempty"`
	// NotifyApproval and NotifyFinished are the desktop app's OS
	// notifications, apart from Telegram's: approval on unless turned off,
	// finished off unless turned on (WP-09).
	NotifyApproval bool `json:"notify_approval"`
	NotifyFinished bool `json:"notify_finished"`
	// Prompts is when each of the dashboard's own offers (star strip, Teams
	// nudges, share prompt) was last answered: prompt id → Unix ms.
	// On the daemon so the answer holds across the app and a browser tab.
	Prompts map[string]int64 `json:"prompts,omitempty"`
	// AlertLastError is why the last alert failed to send, empty when it did
	// not; AlertLastSentMs is when one last arrived, 0 for never since the
	// daemon started.
	AlertLastError  string `json:"alert_last_error,omitempty"`
	AlertLastSentMs int64  `json:"alert_last_sent_ms,omitempty"`
	// AlertUntested is a bot token or chat saved since the last alert was
	// tried: the outcome before it was the old bot's and is forgotten, and
	// none is known yet. Read-only.
	AlertUntested bool `json:"alert_untested,omitempty"`
	// BrowseRoot is the only directory the folder picker may look inside, and
	// the boundary every path it returns is checked against. Empty means the
	// user's home directory.
	//
	// It is a setting rather than a constant because "where I keep my code" is
	// personal — ~/dev for one person, ~/src or /work for another — and because
	// the narrower it is, the less this endpoint can be asked. See browse.go.
	BrowseRoot string `json:"browse_root,omitempty"`
	// DefaultFolder is where the Add project sheet starts: its folder field,
	// a new project's parent, a clone's destination and the folder browser.
	// Empty means the home folder. A leading ~ is the home folder.
	DefaultFolder string `json:"default_folder,omitempty"`
	// Terminal is the terminal application a session opens in when the user
	// asks for their own terminal: an id from GET /v1/terminals, or empty for
	// the first one installed.
	Terminal string `json:"terminal"`
	// Editor is the editor "Open in editor" uses: an id from GET
	// /v1/editors, or empty for the first one installed.
	Editor string `json:"editor"`
	// SpawnMode is the permission mode new sessions start in: what the
	// new-session dialogs open on, and what POST /v1/agents uses when the
	// request names no mode and has no session to carry one from. One of
	// agents.PermissionModes, or empty for not set.
	SpawnMode string `json:"spawn_permission_mode"`
	// KeepAwake is when the computer is kept from idle-sleeping: one of
	// keepawake.Modes. GET returns the effective mode, "working" when never
	// chosen (ADR-049).
	KeepAwake string `json:"keep_awake"`
	// WorktreeCleanup is what happens to finished copies: one of
	// projects.CleanupModes. GET returns the effective mode, "ask" when
	// never chosen.
	WorktreeCleanup string `json:"worktree_cleanup"`
	// EndIdleAfter is how long an agent session Caprock started, with no
	// tab, may sit idle before its process is ended: one of
	// config.EndIdleModes. GET returns the effective choice, "12h" when
	// never chosen.
	EndIdleAfter string `json:"end_idle_after"`
	// StatuslineMode is what Caprock's Claude Code status line shows: one
	// of config.StatuslineModes. GET returns the effective mode, "full"
	// when never chosen; "hidden" prints nothing but keeps forwarding the
	// plan windows; "off" removes Caprock's own statusLine entry from
	// Claude Code's settings (never the user's own).
	StatuslineMode string `json:"statusline_mode"`
	// StatuslineState is what Claude Code's own settings hold now: "ours",
	// "other" (a status line the user set) or "none". GET only; empty when
	// they could not be read.
	StatuslineState string `json:"statusline_state,omitempty"`
	// StatuslineApply asks PUT to put the entry in line with the mode even
	// when the mode did not change: "full" is the mode in force before
	// anything was ever registered, so choosing it again says nothing.
	StatuslineApply bool `json:"-"`
	// QuickReplies are the one-click replies under a session Caprock
	// started (config.QuickReply). GET returns the list in use, the defaults
	// until changed; PUT replaces the whole list (config.NormalizeQuickReplies).
	QuickReplies []config.QuickReply `json:"quick_replies"`
	// AppUpdate is what the desktop app does when a newer release is found:
	// one of config.AppUpdateModes. GET returns the effective mode, "ask"
	// when never chosen.
	AppUpdate string `json:"app_update"`
}

// ReportSender sends one weekly report immediately.
//
// An interface rather than the daemon itself, for the same reason as every
// other seam here: the API package must stay testable without building a
// daemon, and a handler that can only be exercised with a live Telegram token
// is a handler nobody tests.
type ReportSender interface {
	SendReportNow(ctx context.Context) error
}

// AlertSender sends one test phone alert through the configured bot.
type AlertSender interface {
	SendAlertCheck(ctx context.Context) error
}

// MorningSender sends the Morning summary now, for its test button.
type MorningSender interface {
	SendMorningNow(ctx context.Context) error
}

// PhoneLinkSender sends the address of the phone's page — no code, no key —
// to the Telegram chat the owner set up (ADR-047), so a phone that is
// already paired finds its way back.
type PhoneLinkSender interface {
	// PhoneLinkReady reports whether a bot and a chat are set up.
	PhoneLinkReady() bool
	SendPhoneLink(ctx context.Context, app string) error
}

// TaskController is the subset of the Phase 2 hive the API needs.
type TaskController interface {
	// Enabled reports whether the task runner is on. It is asked per request
	// rather than assumed from the controller being non-nil, because the runner
	// can be turned on while the daemon runs (Enable) — the controller outlives
	// the off state.
	Enabled() bool
	// Enable opens a hive directory and starts the board on a running daemon.
	// An empty hiveDir/repoCwd means the daemon's own suggestion. Turning it on
	// twice is an error, not a silent rebuild.
	Enable(ctx context.Context, hiveDir, repoCwd string) (any, error)
	List(ctx context.Context) (any, error)
	Create(ctx context.Context, req any) (any, error)
	Get(ctx context.Context, id string) (any, error)
	Approve(ctx context.Context, id string, approve bool) error
	Approvals(ctx context.Context) (any, error)
	// StartOrchestrator spawns the orchestrator session (T21). Returns its info.
	StartOrchestrator(ctx context.Context) (any, error)
	// StopOrchestrator kills the orchestrator and every worker it spawned, in
	// one call. Returns how many sessions were stopped.
	StopOrchestrator(ctx context.Context) (any, error)
	// Starter is what the Tasks screen's templates prefill from: the repository
	// the workers branch from (current, or suggested while the runner is off),
	// the check commands that repository declares (internal/projcheck), and the
	// budget Caprock applies when a task names none. It answers with the runner
	// off too, so the off state can show a template against the real repo.
	Starter(ctx context.Context) (any, error)
	// Verify runs a task's done_criteria (T22). Returns the VerifyResult.
	Verify(ctx context.Context, id string) (any, error)
}

// AgentController is the subset of internal/agents the API needs (interface for tests).
type AgentController interface {
	// Available reports whether any agent can be started here.
	Available() bool
	// Has reports whether one agent ("claude", "codex", …) can be started.
	Has(agent string) bool
	Spawn(ctx context.Context, req any) (id string, cwd string, err error)
	Input(sessionID string, data []byte) error
	Signal(sessionID, action string) error
	Resize(sessionID string, cols, rows int) error
	Term(sessionID string) (snapshot []byte, sub <-chan []byte, cancel func(), ok bool)
	// Holds reports whether this daemon has the session's terminal. A session
	// Caprock started under an older release, or whose pty-host died, does
	// not (ADR-033).
	Holds(sessionID string) bool
	Write(sessionID string, data []byte) error
}

// Server is the http.Handler.
type Server struct {
	d   Deps
	mux *http.ServeMux
	ws  *wsHub
	// orcaScratchRoots stands in for Orca's chat-scratch folders in tests
	// (handleSessionVisual); nil reads this computer's.
	orcaScratchRoots []string
	// LAN access can be switched on while the daemon runs, and every request
	// reads it, so it lives behind a lock rather than in Deps.
	lanMu sync.RWMutex
	// replaced maps a session whose program exited to the shell started in
	// its tab, so a second client asking for the same tab gets the same
	// shell (POST /v1/shells with replaces).
	replMu   sync.Mutex
	replaced map[string]string
	// omiIssueMu makes one GitHub issue of an Omi to-do clicked twice.
	omiIssueMu sync.Mutex
	// settingsMu is held from reading the settings to storing the patched
	// ones: of two saves at once, the later otherwise undid the first.
	settingsMu sync.Mutex
	// setupRuns are the setup steps a linked laptop started here, by step
	// (setuprun.go, issue #1088).
	setupMu   sync.Mutex
	setupRuns map[string]*setupRun
	// drops are the files the owner's other computer is sending into a
	// session's folder here, by drop id (drop.go, issue #1346).
	dropMu sync.Mutex
	drops  map[string]*dropJob
	// movesOut and movesIn are the sessions leaving and arriving here, by
	// move id; moving the moves this daemon runs (movesession.go, ADR-137).
	movesOut, movesIn moveJobs
	moving            sync.Map
	// joinSetups are the setups this computer drives on computers that
	// joined with a key made here, by computer id; joinHere is the one
	// another computer drives here, as it last said (joinsetup.go).
	joinMu     sync.Mutex
	joinSetups map[string]*joinplan.Progress
	joinHere   *joinplan.Progress
	// shellsSent is the shell list last sent as a "shells" frame (PublishShells).
	shellsMu   sync.Mutex
	shellsSent []byte
	// attn is each private module's attention as last read or set, nil for
	// one known to have none (moduleattention.go).
	attnMu  sync.Mutex
	attn    map[string]*ModuleAttention
	pairing *pairing.Store
	// compactStats is the machine's compaction figure, read at most once a
	// minute (compact.go).
	compactStats compactStatsCache
	// brainCounts is GET /v1/brain/status's memory counts, kept by 2nd
	// Brain's version (brain.go).
	brainCounts brainCountsCache
	// machSessions is each other computer's running sessions as last read
	// (machinesessions.go).
	machSessions machineSessionsCache
	// machAll is each other computer's answer for a ?machines=all view
	// (machinesall.go).
	machAll machinesAllCache
	// modList keeps module document list pages by their tag (modulelistcache.go).
	modList *moduleListCache
	lanURL  string
	// altURLs are the other addresses network access answers on, beside
	// lanURL: the Tailscale one when lanURL is the LAN one, or the reverse,
	// and the MagicDNS name (WP-15). Empty when off.
	altURLs []string
	// hist collapses the burst of identical /v1/history requests one open
	// screen produces, and summ does the same for the wide ranges of
	// /v1/stats/summary. See answercache.go.
	hist *answerCache
	// histWide is hist for the ranges that reach before today, kept for
	// historyWideTTL rather than historyTTL (answercache.go).
	histWide *answerCache
	// recent keeps each listed session's reads of its own events between
	// requests, by events generation (recentcache.go).
	recent recentCache
	// moves are the owner's "needs me?" / "not needed" over a guessed turn
	// (needmove.go).
	moves needMoves
	// background is each session's background work by its main thread's
	// newest event (background.go).
	background backgroundCache
	// pace keeps each plan window's measured slope by the newest sample it
	// was computed from (pacecache.go).
	pace paceCache
	// localRepos is the last scan for repositories under the default folder
	// (GET /v1/browse/repos, repos.go).
	localRepos localRepoCache
	summ       *answerCache
	// parts keeps each range's summary figures per session, so a summary or
	// history asked again reads only the sessions whose events moved
	// (store.PartsCache).
	parts *store.PartsCache
	// calls keeps each session's priced calls by its events generation
	// (calls.go).
	calls sessionCalls
	// week, weekLong and glance hold the Week and Share answers (short and
	// long periods) and Now's at-a-glance, each with its own freshness
	// (weekTTL, weekLongTTL, glanceTTL).
	week     *answerCache
	weekLong *answerCache
	// today caches today's summary for the moments nothing was written; see
	// rangeSummary.
	today  *answerCache
	glance *answerCache
	// usual holds the cockpit's "against your usual" baseline (usualTTL):
	// thirty days that a few minutes cannot move, so it is served from the
	// cache and refreshed in the background, never counted on a request.
	usual *answerCache
	// trends holds the Today cells' 14-day trends (trendsTTL).
	trends *answerCache
	// pipeAgents holds the Pipeline's agent figures per repository
	// (pipeAgentsTTL).
	pipeAgents *answerCache
	// pipeAgentsPast holds the part of them before today's midnight
	// (pipeAgentsPastTTL), so a request scans only today.
	pipeAgentsPast *answerCache
	// drill holds the tool drill-downs (drillTTL).
	drill *answerCache
	// deck holds the session deck's composed Pull requests & CI answers
	// (deckcache.go).
	deck *answerCache
	// relHist is each checkout's release history, kept while its tags and
	// default branch stay the same (costliest.go).
	relHist relHistCache
	// repos answers "which repository, on which host" per directory.
	repos *repoCache
	// prsFill reads the older pull requests a period's card needs and
	// github_prs lacks, once per repository (weekbackfill.go).
	prsFill prsBackfill
	// weekCounts are the Weeks being counted now (weekprogress.go).
	weekCounts weekCounts
	// sizes decides which attached terminal a session's PTY is sized for
	// (termsize.go).
	sizes *ptySizes
	// socks are the paired devices' open sockets, closed when one is
	// removed or its role changes (devsockets.go).
	socks deviceSockets
	// tldr holds the AI;DR squeezes in flight, one per answer (tldr.go).
	tldr tldrFlights
}

// New builds the router.
func New(d Deps) *Server {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.IdleAfter <= 0 {
		d.IdleAfter = 5 * time.Minute
	}
	lanHost := ""
	if d.LANURL != "" {
		if u, err := url.Parse(d.LANURL); err == nil {
			lanHost = u.Hostname()
		}
	}
	s := &Server{d: d, replaced: map[string]string{}, modList: newModuleListCache(moduleListCacheBytes), mux: http.NewServeMux(), ws: newWSHub(d.Bus, d.Log, lanHost), hist: newAnswerCache(historyTTL, answerMaxStale, time.Now), histWide: newAnswerCache(historyWideTTL, answerMaxStale, time.Now), summ: newAnswerCache(summaryTTL, answerMaxStale, time.Now), usual: newAnswerCache(usualTTL, usualMaxStale, time.Now),
		trends: newAnswerCache(trendsTTL, trendsMaxStale, time.Now), pipeAgents: newAnswerCache(pipeAgentsTTL, trendsMaxStale, time.Now), pipeAgentsPast: newAnswerCache(pipeAgentsPastTTL, trendsMaxStale, time.Now),
		week: newAnswerCache(weekTTL, answerMaxStale, time.Now), weekLong: newAnswerCache(weekLongTTL, answerMaxStale, time.Now), glance: newAnswerCache(glanceTTL, answerMaxStale, time.Now),
		drill: newAnswerCache(drillTTL, answerMaxStale, time.Now), deck: newDeckCache(time.Now), repos: newRepoCache(),
		parts: store.NewPartsCache()}
	if d.KeepParts {
		s.parts.Keep(d.Version)
	}
	s.ws.hold = s.holdSocket
	s.sizes = newPTYSizes(func(id string, cols, rows int) {
		if s.d.Agents != nil {
			_ = s.d.Agents.Resize(id, cols, rows)
		}
	})
	// The whole-history answers are renewed while nothing was written: with
	// the dashboard open and no agent working, five components asked for
	// all-time history once a minute each and every ask past the TTL counted
	// it again (seconds of CPU a minute on a 1.9 GB database). A summary
	// carries the sessions active in the last half hour, which moves with the
	// clock, so those are renewed for a minute at most.
	version := func(ctx context.Context) (int64, error) { return store.EventsVersion(ctx, d.Store.DB()) }
	s.hist.versioned(version, answerRecheck)
	// With agents working the version always moves, so the all-time answer
	// was counted again on every poll past the TTL — 40% of the daemon's CPU
	// under a working load on a 181k-event history, more on a larger one
	// (profile 2026-10-18, resource-usage audit F13). Bounded by its own
	// cost instead: today's answer (milliseconds) keeps the TTL, an all-time
	// one is refreshed at most once per historyCostScale times what it took.
	s.hist.costBound(historyCostScale, historyCostCeiling)
	// The ranges that reach before today are kept for a minute however fast
	// they were to count: a whole-history scan the page cache answers looks
	// cheap to the cost bound and still reads every event (historyWideTTL).
	s.histWide.versioned(version, answerRecheck).costBound(historyCostScale, historyCostCeiling)
	s.week.versioned(version, answerRecheck)
	s.weekLong.versioned(version, answerRecheck)
	s.summ.versioned(version, time.Minute)
	s.today = newAnswerCache(todayTTL, todayTTL, time.Now).versioned(version, time.Minute)
	// Seeded from Deps so `caprock up --lan` behaves exactly as before; the
	// dashboard's switch goes through SetLAN.
	s.pairing, s.lanURL = d.Pairing, d.LANURL
	m := s.mux
	m.HandleFunc("GET /v1/sessions", s.handleSessions)
	m.HandleFunc("GET /v1/sessions/{id}", s.handleSession)
	m.HandleFunc("PUT /v1/sessions/{id}/name", s.handleRenameSession)
	m.HandleFunc("PUT /v1/sessions/{id}/needs", s.handleNeedMove)
	// Chats (ADR-071): the list, archive, delete, and the files each wrote.
	m.HandleFunc("GET /v1/chats", s.handleChats)
	m.HandleFunc("POST /v1/chats/import", s.handleChatImport)
	m.HandleFunc("PUT /v1/chats/{id}/archived", s.handleChatArchive)
	m.HandleFunc("DELETE /v1/chats/{id}", s.handleChatDelete)
	m.HandleFunc("GET /v1/chats/{id}/files", s.handleChatFiles)
	m.HandleFunc("GET /v1/chats/{id}/file", s.handleChatFile)
	m.HandleFunc("GET /v1/sessions/{id}/events", s.handleSessionEvents)
	m.HandleFunc("GET /v1/sessions/{id}/subagents", s.handleSessionSubagents)
	m.HandleFunc("GET /v1/sessions/{id}/subagents/{agent}", s.handleSubagentDetail)
	m.HandleFunc("GET /v1/sessions/{id}/codex-runs", s.handleSessionCodexRuns)
	m.HandleFunc("GET /v1/sessions/{id}/calls", s.handleSessionCalls)
	m.HandleFunc("GET /v1/sessions/{id}/visual", s.handleSessionVisual)
	m.HandleFunc("GET /v1/sessions/{id}/notes", s.handleSessionNotes)
	m.HandleFunc("GET /v1/sessions/{id}/todos", s.handleSessionTodos)
	// Who macOS asks about for a session, and its pane on a click (ADR-106).
	m.HandleFunc("GET /v1/sessions/{id}/privacy", s.handleSessionPrivacy)
	m.HandleFunc("POST /v1/sessions/{id}/privacy/open", s.handleSessionPrivacyOpen)
	m.HandleFunc("GET /v1/sessions/{id}/prs", s.handleSessionPRs)
	m.HandleFunc("POST /v1/sessions/{id}/prs/{number}/rerun", s.handleSessionPRRerun)
	m.HandleFunc("POST /v1/sessions/{id}/prs/{number}/update-branch", s.handleSessionPRUpdateBranch)
	m.HandleFunc("GET /v1/sessions/{id}/ci", s.handleSessionCI)
	m.HandleFunc("GET /v1/sessions/{id}/branches", s.handleSessionBranches)
	m.HandleFunc("GET /v1/sessions/{id}/ci/jobs/{job}/log", s.handleSessionCILog)
	m.HandleFunc("GET /v1/sessions/{id}/ci/release", s.handleSessionCIRepo("release"))
	m.HandleFunc("GET /v1/sessions/{id}/ci/main", s.handleSessionCIRepo("main"))
	m.HandleFunc("POST /v1/sessions/{id}/ci/main/rerun", s.handleSessionCIMainRerun)
	m.HandleFunc("POST /v1/sessions/{id}/ci/release/rerun", s.handleSessionCIReleaseRerun)
	m.HandleFunc("GET /v1/sessions/{id}/ci/stats", s.handleSessionCIStats)
	m.HandleFunc("GET /v1/sessions/{id}/ci/costliest", s.handleSessionCostliest)
	m.HandleFunc("GET /v1/notes", s.handleSearchNotes)
	m.HandleFunc("GET /v1/search", s.handleSearch)
	m.HandleFunc("GET /v1/sessions/{id}/diff", s.handleSessionDiff)
	m.HandleFunc("POST /v1/sessions/{id}/open-terminal", s.handleOpenTerminal)
	m.HandleFunc("POST /v1/sessions/remove", s.handleRemoveSessions)
	m.HandleFunc("GET /v1/overlap", s.handleOverlap)
	m.HandleFunc("GET /v1/neighbours", s.handleNeighbours)
	m.HandleFunc("POST /v1/neighbours/tell", s.handleNeighbourTell)
	m.HandleFunc("GET /v1/other-apps", s.handleOtherApps)
	m.HandleFunc("GET /v1/other-apps/codex-history/{id}", s.handleCodexHistory)
	m.HandleFunc("POST /v1/neighbours/inbox", s.handleNeighbourInbox)
	m.HandleFunc("GET /v1/handovers", s.handleHandovers)
	m.HandleFunc("POST /v1/handovers", s.handleHandoverAsk)
	m.HandleFunc("GET /v1/handovers/{id}", s.handleHandover)
	m.HandleFunc("POST /v1/handovers/{id}/approve", s.handleHandoverApprove)
	m.HandleFunc("POST /v1/handovers/{id}/decline", s.handleHandoverDecline)
	m.HandleFunc("DELETE /v1/handovers/approvers/{device}", s.handleHandoverForget)
	m.HandleFunc("DELETE /v1/handovers/rules/{id}", s.handleHandoverRuleRemove)
	m.HandleFunc("GET /v1/terminals", s.handleTerminals)
	m.HandleFunc("GET /v1/editors", s.handleEditors)
	m.HandleFunc("POST /v1/editors/open", s.handleOpenEditor)
	m.HandleFunc("GET /v1/browsers", s.handleBrowsers)
	m.HandleFunc("POST /v1/browsers/open", s.handleOpenBrowser)
	m.HandleFunc("GET /v1/stats/summary", s.handleSummary)
	m.HandleFunc("GET /v1/usage", s.handleUsage)
	m.HandleFunc("GET /v1/stats/limits", s.handleLimits)
	m.HandleFunc("GET /v1/status-bar", s.handleStatusBar)
	m.HandleFunc("GET /v1/plan-share", s.handlePlanShare)
	m.HandleFunc("GET /v1/stats/trends", s.handleTrends)
	// The offer survey: forwards one answer to caprock.dev on a click (offer.go, ADR-062).
	m.HandleFunc("POST /v1/offer", s.handleOffer)
	// Report a bug: forwards one report to caprock.dev support on a click (support.go, ADR-073).
	m.HandleFunc("POST /v1/support", s.handleSupport)
	// The share card's link: uploads the chosen card to caprock.dev on the
	// press of X, Threads or LinkedIn, and takes it down again (sharecard.go, ADR-086).
	m.HandleFunc("POST /v1/share/card", s.handleShareCard)
	m.HandleFunc("GET /v1/share/cards", s.handleSharedCards)
	m.HandleFunc("DELETE /v1/share/cards/{id}", s.handleDeleteSharedCard)
	m.HandleFunc("GET /v1/update", s.handleUpdate)
	// Pairing. Only the redeem endpoint is reachable from the network; the
	// rest are refused off-loopback inside the handlers, so a paired tablet
	// cannot admit a third device or revoke the laptop that let it in.
	m.HandleFunc("GET /v1/pair/state", s.handlePairState)
	m.HandleFunc("POST /v1/pair/code", s.handlePairNewCode)
	m.HandleFunc("DELETE /v1/pair/code", s.handlePairClearCode)
	m.HandleFunc("POST /v1/pair", s.handlePairRedeem)
	m.HandleFunc("DELETE /v1/pair/devices/{id}", s.handlePairRevoke)
	m.HandleFunc("PUT /v1/pair/devices/{id}/role", s.handlePairSetRole)
	m.HandleFunc("GET /v1/pair/me", s.handlePairMe)
	m.HandleFunc("DELETE /v1/pair/me", s.handlePairForgetMe)
	m.HandleFunc("POST /v1/pair/devices/{id}/allow", s.handlePairAllow)
	m.HandleFunc("POST /v1/pair/lan", s.handleSetLAN)
	m.HandleFunc("POST /v1/pair/remote", s.handleSetRemote)
	m.HandleFunc("POST /v1/pair/send-link", s.handlePairSendLink)
	// A phone code asked by the owner's other computer, through its link
	// (OQ-33, pairphone.go): computer scope only, refused to everyone else.
	m.HandleFunc("GET /v1/pair/phones", s.handlePhonesHere)
	m.HandleFunc("POST /v1/pair/phones/code", s.handlePhoneCodeForComputer)
	m.HandleFunc("DELETE /v1/pair/phones/code", s.handleClearPhoneCodeForComputer)
	// A dev server on a phone (ADR-087, devshare.go): loopback only, on no
	// device's allowlist.
	m.HandleFunc("GET /v1/devshare", s.handleDevShares)
	m.HandleFunc("POST /v1/devshare", s.handleStartDevShare)
	m.HandleFunc("DELETE /v1/devshare/{id}", s.handleStopDevShare)
	// A session shown live by a link (ADR-132, liveshare.go): loopback only,
	// on no device's allowlist. What a link's viewers reach is not here.
	m.HandleFunc("GET /v1/live-shares", s.handleLiveShares)
	m.HandleFunc("POST /v1/sessions/{id}/live-share", s.handleStartLiveShare)
	m.HandleFunc("DELETE /v1/live-shares/{id}", s.handleStopLiveShare)
	m.HandleFunc("PUT /v1/live-shares/{id}/viewers/{viewer}/right", s.handleLiveRight)
	m.HandleFunc("PUT /v1/live-shares/{id}/driver", s.handleLiveDriver)
	m.HandleFunc("POST /v1/live-shares/{id}/suggestions/{suggestion}", s.handleLiveSuggestion)
	m.HandleFunc("GET /v1/sessions/{id}/live-log", s.handleLiveLog)
	m.HandleFunc("DELETE /v1/live-shares/{id}/viewers/{viewer}", s.handleRemoveLiveViewer)
	// Other computers this machine reaches (ADR-067, machines.go). Loopback
	// only, in the handlers, and on no device's allowlist: not transitive.
	m.HandleFunc("GET /v1/machines", s.handleMachines)
	// The user's own computers, all linked with each other (mycomputers.go):
	// what they click is loopback only; the rest is asked by another of them.
	m.HandleFunc("POST /v1/machines/mine", s.handleLinkMine)
	m.HandleFunc("DELETE /v1/machines/mine/{id}", s.handleRemoveMine)
	m.HandleFunc("GET /v1/computers/links", s.handleComputerLinks)
	m.HandleFunc("POST /v1/computers/introduce", s.handleIntroduceComputer)
	m.HandleFunc("POST /v1/computers/meet", s.handleMeetComputer)
	m.HandleFunc("POST /v1/computers/own", s.handleOwnComputer)
	m.HandleFunc("POST /v1/computers/part", s.handlePartComputer)
	m.HandleFunc("GET /v1/computers/sessions", s.handleFarSessions)
	m.HandleFunc("POST /v1/computers/tell", s.handleFarTell)
	m.HandleFunc("POST /v1/computers/handovers", s.handleFarHandover)
	m.HandleFunc("GET /v1/computers/handovers/{id}", s.handleFarHandoverState)
	m.HandleFunc("GET /v1/computers/mine", s.handleComputersMine)
	m.HandleFunc("POST /v1/computers/mine/{id}/phone", s.handleComputerForPhone)
	m.HandleFunc("POST /v1/computers/phone", s.handlePhoneIntroduced)
	m.HandleFunc("POST /v1/computers/phone/remove", s.handlePhoneDropped)
	m.HandleFunc("PUT /v1/pair/devices/{id}/computers", s.handlePhoneComputers)
	m.HandleFunc("GET /v1/machines/sessions", s.handleMachineSessions)
	m.HandleFunc("POST /v1/machines", s.handleAddMachine)
	m.HandleFunc("PATCH /v1/machines/{id}", s.handlePatchMachine)
	m.HandleFunc("PUT /v1/computer/name", s.handleComputerName)
	m.HandleFunc("DELETE /v1/machines/{id}", s.handleForgetMachine)
	m.HandleFunc("/v1/m/{id}/{path...}", s.handleMachineProxy)
	// Files and folders dropped on one of that computer's sessions, sent
	// there in parts (dropsend.go, issue #1346); loopback only, in the handler.
	m.HandleFunc("POST /v1/m/{id}/drop", s.handleMachineDrop)
	// A session continued on another computer (ADR-137): what the user
	// clicks, loopback only, and the two ends a linked computer asks.
	m.HandleFunc("POST /v1/moves/check", s.handleMoveCheck)
	m.HandleFunc("POST /v1/moves", s.handleMove)
	m.HandleFunc("POST /v1/move/state", s.handleMoveState)
	m.HandleFunc("POST /v1/move/pack", s.handleMovePack)
	m.HandleFunc("POST /v1/move/pack/{id}/part", s.handleMovePackPart)
	m.HandleFunc("POST /v1/move/pack/{id}/finished", s.handleMovePackFinished)
	m.HandleFunc("DELETE /v1/move/pack/{id}", s.handleMovePackDrop)
	m.HandleFunc("POST /v1/move/look", s.handleMoveLook)
	m.HandleFunc("POST /v1/move/in", s.handleMoveIn)
	m.HandleFunc("POST /v1/move/in/{id}/part", s.handleMoveInPart)
	m.HandleFunc("POST /v1/move/in/{id}/start", s.handleMoveInStart)
	m.HandleFunc("GET /v1/move/in/{id}", s.handleMoveInState)
	m.HandleFunc("DELETE /v1/move/in/{id}", s.handleMoveInDrop)
	// Join keys (ADR-108, join.go): loopback only, in the handlers, and on
	// no device's allowlist.
	m.HandleFunc("POST /v1/machines/join-key", s.handleNewJoinKey)
	m.HandleFunc("GET /v1/machines/join-key", s.handleJoinKeyState)
	m.HandleFunc("DELETE /v1/machines/join-key", s.handleWithdrawJoinKey)
	m.HandleFunc("POST /v1/join", s.handleJoin)
	// Join codes (ADR-108 amended 2026-12-15, joincode.go): loopback only,
	// in the handlers, and on no device's allowlist.
	m.HandleFunc("POST /v1/machines/join-code", s.handleNewJoinCode)
	m.HandleFunc("GET /v1/machines/join-code", s.handleJoinCodeState)
	m.HandleFunc("PUT /v1/machines/join-code", s.handleJoinCodePlan)
	m.HandleFunc("DELETE /v1/machines/join-code", s.handleWithdrawJoinCode)
	m.HandleFunc("POST /v1/machines/add-by-code", s.handleAddByCode)
	// What a key's plan sets up (joinsetup.go): its progress here for the
	// page, pushed to the computer being set up, and read there by `caprock
	// join`.
	m.HandleFunc("GET /v1/machines/{id}/join-setup", s.handleJoinSetup)
	m.HandleFunc("POST /v1/setup/progress", s.handleSetupProgress)
	m.HandleFunc("GET /v1/join/progress", s.handleJoinProgress)

	// Talks (ADR-110, talks.go). The owner's routes are loopback only, in
	// the handlers, and on no device's allowlist; the inbox two are a
	// person's, personRoutes in lanauth.go, and nothing else is.
	m.HandleFunc("POST /v1/talks/invite", s.handleTalkInvite)
	m.HandleFunc("GET /v1/talks/invite", s.handleTalkInviteState)
	m.HandleFunc("DELETE /v1/talks/invite", s.handleTalkInviteWithdraw)
	m.HandleFunc("POST /v1/talks/accept", s.handleTalkAccept)
	m.HandleFunc("GET /v1/talks/people", s.handleTalkPeople)
	m.HandleFunc("PATCH /v1/talks/people/{id}", s.handleTalkPersonPatch)
	m.HandleFunc("DELETE /v1/talks/people/{id}", s.handleTalkPersonRemove)
	m.HandleFunc("GET /v1/talks/settings", s.handleTalkSettings)
	m.HandleFunc("PUT /v1/talks/settings", s.handleTalkSettingsPut)
	m.HandleFunc("GET /v1/talks", s.handleTalks)
	m.HandleFunc("POST /v1/talks", s.handleTalkStart)
	m.HandleFunc("GET /v1/talks/{id}", s.handleTalk)
	m.HandleFunc("POST /v1/talks/{id}/messages", s.handleTalkAction("say"))
	m.HandleFunc("POST /v1/talks/{id}/held/send", s.handleTalkAction("send"))
	m.HandleFunc("POST /v1/talks/{id}/held/edit", s.handleTalkAction("edit"))
	m.HandleFunc("POST /v1/talks/{id}/held/drop", s.handleTalkAction("drop"))
	m.HandleFunc("POST /v1/talks/{id}/continue", s.handleTalkAction("continue"))
	m.HandleFunc("POST /v1/talks/{id}/accept", s.handleTalkAction("accept"))
	m.HandleFunc("POST /v1/talks/{id}/end", s.handleTalkAction("end"))
	m.HandleFunc("POST /v1/talks/{id}/outcome", s.handleTalkOutcome)
	m.HandleFunc("POST /v1/talks/{id}/outcome/accept", s.handleTalkOutcomeAccept)
	m.HandleFunc("POST /v1/talks/{id}/outcome/keep", s.handleTalkOutcomeKeep)
	m.HandleFunc("POST /v1/talks/inbox", s.handleTalkInbox)
	m.HandleFunc("GET /v1/talks/inbox/{talk}", s.handleTalkDelivery)
	// A new server's setup script (ADR-109, serverscript.go): loopback only,
	// in the handler, and on no device's allowlist.
	m.HandleFunc("POST /v1/machines/server-script", s.handleServerScript)
	m.HandleFunc("POST /v1/machines/server-ssh", s.handleServerSSH)
	// A ready server (ADR-114, serverorder.go): the same, an order holds a join key.
	m.HandleFunc("POST /v1/machines/server-order", s.handleNewServerOrder)
	m.HandleFunc("GET /v1/machines/server-orders", s.handleServerOrders)
	m.HandleFunc("DELETE /v1/machines/server-orders/{id}", s.handleDropServerOrder)
	m.HandleFunc("GET /v1/machines/server-advice", s.handleServerAdvice)
	// Send secrets (ADR-107, secretshare.go): the two sending routes are
	// loopback only, like the rest; the receiving one is for a computer
	// allowed here alone (computerRoutes, and the handler checks the kind).
	m.HandleFunc("GET /v1/machines/secrets", s.handleSecretsHere)
	m.HandleFunc("POST /v1/machines/{id}/secrets", s.handleSendSecrets)
	m.HandleFunc("POST /v1/secrets/receive", s.handleReceiveSecrets)
	m.HandleFunc("GET /v1/secrets/received", s.handleSecretsReceived)
	// Bringing sign-ins (ADR-113, carry.go): the laptop's routes are loopback
	// only; the receiving two are for a computer allowed here alone.
	m.HandleFunc("GET /v1/machines/{id}/carry", s.handleCarryState)
	m.HandleFunc("GET /v1/carry/offer", s.handleCarryOffer)
	m.HandleFunc("POST /v1/machines/{id}/carry", s.handleCarry)
	m.HandleFunc("POST /v1/machines/{id}/carry/remove", s.handleCarryRemove)
	m.HandleFunc("POST /v1/setup/carry", s.handleSetupCarry)
	m.HandleFunc("POST /v1/setup/carry/remove", s.handleSetupCarryRemove)
	m.HandleFunc("POST /v1/update/check", s.handleUpdateCheck)
	m.HandleFunc("GET /v1/update/busy", s.handleUpdateBusy)
	m.HandleFunc("POST /v1/hooks/install", s.handleInstallHooks)
	m.HandleFunc("POST /v1/claude/bypass-consent", s.handleBypassConsent)
	m.HandleFunc("GET /v1/claude/retention", s.handleRetention)
	m.HandleFunc("POST /v1/claude/retention", s.handleKeepTranscripts)
	m.HandleFunc("GET /v1/settings", s.handleGetSettings)
	m.HandleFunc("GET /v1/window-stop", s.handleWindowStop)
	m.HandleFunc("GET /v1/keepawake", s.handleKeepAwake)
	m.HandleFunc("PUT /v1/settings", s.handlePutSettings)
	m.HandleFunc("PUT /v1/tabs", s.handlePutTabs)
	m.HandleFunc("GET /v1/tabs", s.handleGetTabs)
	m.HandleFunc("GET /v1/tabs/pending", s.handlePendingTabs)
	m.HandleFunc("POST /v1/tabs/pending/{id}/claim", s.handleClaimPendingTab)
	m.HandleFunc("POST /v1/report/test", s.handleTestReport)
	m.HandleFunc("POST /v1/alerts/test", s.handleTestAlert)
	m.HandleFunc("POST /v1/morning/test", s.handleTestMorning)
	m.HandleFunc("GET /v1/telegram", s.handleTelegram)
	m.HandleFunc("PUT /v1/telegram/token", s.handleTelegramToken)
	m.HandleFunc("POST /v1/telegram/pair", s.handleTelegramPair)
	m.HandleFunc("DELETE /v1/telegram/pair", s.handleTelegramCancelPair)
	m.HandleFunc("DELETE /v1/telegram", s.handleTelegramDisconnect)
	m.HandleFunc("POST /v1/telegram/photo", s.handleTelegramPhoto)
	m.HandleFunc("POST /v1/telegram/document", s.handleTelegramDocument)
	// One bot for several computers (ADR-047, amended 2026-11-27): the
	// holder's routes, for another computer only, and the sender's own.
	m.HandleFunc("GET /v1/telegram/hub", s.handleTelegramHub)
	m.HandleFunc("POST /v1/telegram/hub/messages", s.handleTelegramHub)
	m.HandleFunc("GET /v1/telegram/hub/presses", s.handleTelegramHub)
	m.HandleFunc("POST /v1/telegram/hub/results", s.handleTelegramHub)
	m.HandleFunc("POST /v1/telegram/hub/handover", s.handleTelegramHub)
	m.HandleFunc("POST /v1/telegram/hub/documents", s.handleTelegramHubDocument)
	m.HandleFunc("GET /v1/telegram/holders", s.handleTelegramHolders)
	m.HandleFunc("PUT /v1/telegram/via", s.handleTelegramSetVia)
	m.HandleFunc("DELETE /v1/telegram/via", s.handleTelegramClearVia)
	m.HandleFunc("POST /v1/telegram/via/take", s.handleTelegramTake)
	m.HandleFunc("GET /v1/stats/daily", s.handleDaily)
	m.HandleFunc("GET /v1/events", s.handleEventsFeed)
	m.HandleFunc("GET /v1/history", s.handleHistory)
	m.HandleFunc("GET /v1/week", s.handleWeek)
	m.HandleFunc("GET /v1/week/progress", s.handleWeekProgress)
	m.HandleFunc("GET /v1/work-report", s.handleWorkReport)
	m.HandleFunc("GET /v1/glance", s.handleGlance)
	m.HandleFunc("GET /v1/activity", s.handleActivity)
	m.HandleFunc("GET /v1/tools/drill", s.handleToolDrill)
	// Picking a folder without typing its path: see browse.go for what stops
	// this being a filesystem-read API.
	m.HandleFunc("GET /v1/browse", s.handleBrowse)
	m.HandleFunc("GET /v1/browse/stat", s.handleBrowseStat)
	m.HandleFunc("POST /v1/browse/mkdir", s.handleBrowseMkdir)
	m.HandleFunc("GET /v1/browse/repos", s.handleLocalRepos)
	m.HandleFunc("GET /v1/recent-dirs", s.handleRecentDirs)
	m.HandleFunc("GET /v1/status", s.handleStatus)
	m.HandleFunc("GET /v1/storage", s.handleStorage)
	m.HandleFunc("GET /v1/storage/pack", s.handleStoragePack)
	m.HandleFunc("POST /v1/storage/pack", s.handleStartPack)
	m.HandleFunc("GET /v1/resources", s.handleResources)
	m.HandleFunc("GET /v1/resources/history", s.handleResourceHistory)
	m.HandleFunc("POST /v1/resources/reap", s.handleReapOrphans)
	m.HandleFunc("GET /v1/footprint", s.handleFootprint)
	m.HandleFunc("POST /v1/footprint/orphans/stop", s.handleStopOrphans)
	m.HandleFunc("GET /v1/system/memory", s.handleSystemMemory)
	m.HandleFunc("POST /v1/system/memory/end-idle", s.handleEndIdleAgents)
	m.HandleFunc("POST /v1/system/memory/restart", s.handleRestartEnd)
	// What the paid plan costs, so the dashboard can say it without guessing
	// and without an outbound call. Static — it is compiled in — but served
	// rather than duplicated in the UI, so one edit in Go changes every place
	// a price appears.
	m.HandleFunc("GET /v1/premium", s.handlePremium)
	s.routeModules(m)
	s.routeModuleOut(m)
	s.routeModuleAttention(m)
	m.HandleFunc("GET /v1/gemini", s.handleGeminiStatus)
	m.HandleFunc("POST /v1/gemini/ask", s.handleGeminiAsk)
	m.HandleFunc("GET /v1/pricing", s.handlePricing)
	m.HandleFunc("GET /v1/live", s.ws.ServeHTTP)
	if d.Hook != nil {
		m.Handle("POST /v1/hook", d.Hook)
	}
	if d.CursorHook != nil {
		m.Handle("POST /v1/hook/cursor", d.CursorHook)
	}
	if d.BrainHook != nil {
		m.Handle("POST /v1/hook/brain/{agent}", d.BrainHook)
	}
	m.HandleFunc("GET /v1/cursor/hooks", s.handleCursorHooks)
	m.HandleFunc("POST /v1/cursor/hooks", s.handleCursorHooks)
	m.HandleFunc("GET /v1/cursor/overhead", s.handleCursorOverhead)
	m.HandleFunc("GET /v1/sessions/{id}/overhead", s.handleSessionOverhead)
	m.HandleFunc("GET /v1/sessions/{id}/mcp", s.handleSessionMCP)
	m.HandleFunc("PUT /v1/sessions/{id}/codex-helper", s.handleSetCodexHelper)
	m.HandleFunc("POST /v1/hive", s.handleEnableHive)
	m.HandleFunc("GET /v1/hive/starter", s.handleTaskStarter)
	m.HandleFunc("GET /v1/tasks", s.handleTasks)
	m.HandleFunc("POST /v1/tasks", s.handleCreateTask)
	m.HandleFunc("GET /v1/tasks/{id}", s.handleGetTask)
	m.HandleFunc("POST /v1/tasks/{id}/approve", s.handleApprove(true))
	m.HandleFunc("POST /v1/tasks/{id}/reject", s.handleApprove(false))
	m.HandleFunc("POST /v1/tasks/{id}/verify", s.handleVerify)
	m.HandleFunc("GET /v1/approvals", s.handleApprovals)
	m.HandleFunc("POST /v1/orchestrator/start", s.handleStartOrchestrator)
	m.HandleFunc("POST /v1/orchestrator/stop", s.handleStopOrchestrator)
	m.HandleFunc("POST /v1/agents", s.handleSpawn)
	m.HandleFunc("GET /v1/sessions/{id}/relay", s.handleRelayBrief)
	m.HandleFunc("POST /v1/sessions/{id}/continue-on", s.handleContinueOn)
	m.HandleFunc("POST /v1/sessions/{id}/pending-move", s.handlePendingMove)
	m.HandleFunc("GET /v1/attempts/{group}", s.handleAttempts)
	m.HandleFunc("GET /v1/agents/models", s.handleAgentModels)
	m.HandleFunc("GET /v1/agents/catalog", s.handleAgentCatalog)
	m.HandleFunc("GET /v1/setup", s.handleSetup)
	m.HandleFunc("PUT /v1/setup/agents/{id}", s.handleSetupAgent)
	m.HandleFunc("POST /v1/setup/run", s.handleSetupRun)
	m.HandleFunc("GET /v1/setup/runs", s.handleSetupRuns)
	m.HandleFunc("GET /v1/agents/custom", s.handleCustomAgents)
	m.HandleFunc("PUT /v1/agents/custom", s.handlePutCustomAgents)
	m.HandleFunc("GET /v1/subscriptions", s.handleSubscriptions)
	m.HandleFunc("POST /v1/subscriptions", s.handleAddSubscription)
	m.HandleFunc("PATCH /v1/subscriptions/{id}", s.handleUpdateSubscription)
	m.HandleFunc("DELETE /v1/subscriptions/{id}", s.handleRemoveSubscription)
	m.HandleFunc("POST /v1/agents/{id}/input", s.handleAgentInput)
	m.HandleFunc("GET /v1/queue", s.handleQueueBoard)
	m.HandleFunc("GET /v1/work", s.handleWork)
	m.HandleFunc("GET /v1/jarvis", s.handleJarvis)
	m.HandleFunc("GET /v1/pipeline/agents", s.handlePipelineAgents)
	m.HandleFunc("GET /v1/agents/{id}/queue", s.handleQueue)
	m.HandleFunc("POST /v1/agents/{id}/queue", s.handleQueueSend)
	m.HandleFunc("PATCH /v1/agents/{id}/queue/{qid}", s.handleQueueEdit)
	m.HandleFunc("DELETE /v1/agents/{id}/queue/{qid}", s.handleQueueCancel)
	m.HandleFunc("POST /v1/agents/{id}/queue/{qid}/send", s.handleQueueSendNow)
	m.HandleFunc("POST /v1/agents/{id}/queue/resend", s.handleQueueResend)
	m.HandleFunc("GET /v1/sessions/{id}/compaction", s.handleCompaction)
	m.HandleFunc("GET /v1/stats/compactions", s.handleCompactionPeriod)
	m.HandleFunc("POST /v1/agents/{id}/compact", s.handleCompact)
	m.HandleFunc("GET /v1/sessions/{id}/commands", s.handleSessionCommands)
	m.HandleFunc("GET /v1/sessions/{id}/files", s.handleSessionFiles)
	m.HandleFunc("POST /v1/agents/{id}/signal", s.handleAgentSignal)
	m.HandleFunc("GET /v1/agents/{id}/permission", s.handlePermission)
	m.HandleFunc("POST /v1/agents/{id}/permission", s.handleAnswerPermission)
	m.HandleFunc("POST /v1/agents/{id}/answer", s.handleAnswerQuestion)
	m.HandleFunc("GET /v1/sessions/{id}/permission-mode", s.handlePermissionMode)
	m.HandleFunc("POST /v1/agents/{id}/permission-mode", s.handleSetPermissionMode)
	m.HandleFunc("POST /v1/agents/{id}/model", s.handleSetSessionModel)
	m.HandleFunc("POST /v1/paste", s.handlePaste)
	// What the owner's other computer drops on a session here, into its
	// folder (drop.go, issue #1346); on the computer allowlist only.
	m.HandleFunc("POST /v1/drop", s.handleDropBegin)
	m.HandleFunc("POST /v1/drop/{id}/chunk", s.handleDropChunk)
	m.HandleFunc("POST /v1/drop/{id}/done", s.handleDropDone)
	m.HandleFunc("DELETE /v1/drop/{id}", s.handleDropCancel)
	m.HandleFunc("GET /v1/agents/{id}/term", s.ws.serveTerm(s))
	m.HandleFunc("GET /v1/agents/{id}/exit", s.handleAgentExit)
	m.HandleFunc("GET /v1/projects", s.handleProjects)
	m.HandleFunc("GET /v1/team-signal", s.handleTeamSignal)
	m.HandleFunc("GET /v1/repos/activity", s.handleReposActivity)
	m.HandleFunc("GET /v1/repos/ci", s.handleReposCI)
	m.HandleFunc("GET /v1/repos/remotes", s.handleReposRemotes)
	m.HandleFunc("POST /v1/projects", s.handleAddProject)
	m.HandleFunc("GET /v1/projects/ops", s.handleProjectOps)
	// New project from a template (ADR-065, templates.go); the machine's only.
	m.HandleFunc("GET /v1/templates", s.handleTemplates)
	m.HandleFunc("POST /v1/templates", s.handleAddTemplate)
	m.HandleFunc("POST /v1/templates/inspect", s.handleInspectTemplate)
	m.HandleFunc("PATCH /v1/templates/{id}", s.handlePatchTemplate)
	m.HandleFunc("DELETE /v1/templates/{id}", s.handleDeleteTemplate)
	m.HandleFunc("POST /v1/projects/from-template", s.handleFromTemplate)
	m.HandleFunc("POST /v1/projects/ops/{op_id}/retry", s.handleRetryOp)
	// Multi-repo projects (ADR-055, multirepo.go).
	m.HandleFunc("GET /v1/projects/scan", s.handleScanProject)
	m.HandleFunc("POST /v1/projects/merge", s.handleMergeProjects)
	m.HandleFunc("GET /v1/projects/{id}/repos", s.handleProjectRepos)
	m.HandleFunc("POST /v1/projects/{id}/split", s.handleSplitProject)
	m.HandleFunc("PATCH /v1/projects/{id}", s.handlePatchProject)
	m.HandleFunc("DELETE /v1/projects/{id}", s.handleUnlistProject)
	m.HandleFunc("POST /v1/projects/{id}/instructions/draft", s.handleInstructionsDraft)
	m.HandleFunc("GET /v1/projects/{id}/instructions/draft", s.handleInstructionsPending)
	m.HandleFunc("DELETE /v1/projects/{id}/instructions/draft", s.handleInstructionsDismiss)
	m.HandleFunc("GET /v1/projects/{id}/team", s.handleProjectTeam)
	m.HandleFunc("PUT /v1/projects/{id}/team", s.handleSetProjectTeam)
	m.HandleFunc("POST /v1/projects/{id}/team/task", s.handleTeamTask)
	m.HandleFunc("POST /v1/team/start", s.handleTeamStart)
	m.HandleFunc("GET /v1/projects/{id}/worktrees", s.handleWorktrees)
	m.HandleFunc("GET /v1/projects/{id}/branches", s.handleBranches)
	m.HandleFunc("POST /v1/projects/{id}/worktrees", s.handleAddWorktree)
	m.HandleFunc("DELETE /v1/projects/{id}/worktrees/{name}", s.handleRemoveWorktree)
	// Every worktree with its state and size, and cleaning them up (copies.go).
	m.HandleFunc("GET /v1/projects/{id}/copies", s.handleCopies)
	m.HandleFunc("POST /v1/projects/{id}/copies/remove", s.handleRemoveCopies)
	// Finished copies: the ones to clean up, the history, Undo (copies.go).
	m.HandleFunc("GET /v1/projects/{id}/cleanup", s.handleCleanup)
	m.HandleFunc("POST /v1/projects/{id}/cleanup", s.handleCleanUp)
	m.HandleFunc("POST /v1/projects/{id}/cleanup/restore", s.handleCleanupRestore)
	// A worktree's changes: review, stage, commit, push (changes.go).
	m.HandleFunc("GET /v1/projects/{id}/changes", s.handleChanges)
	m.HandleFunc("GET /v1/projects/{id}/changes/diff", s.handleChangeDiff)
	m.HandleFunc("POST /v1/projects/{id}/changes/stage", s.handleStage(false))
	m.HandleFunc("POST /v1/projects/{id}/changes/unstage", s.handleStage(true))
	m.HandleFunc("POST /v1/projects/{id}/changes/discard", s.handleDiscard)
	m.HandleFunc("POST /v1/projects/{id}/changes/commit", s.handleCommit)
	m.HandleFunc("POST /v1/projects/{id}/changes/push", s.handleRemote("push"))
	m.HandleFunc("POST /v1/projects/{id}/changes/pull", s.handleRemote("pull"))
	m.HandleFunc("POST /v1/projects/{id}/changes/fetch", s.handleRemote("fetch"))
	// One file, read-only, and the list of them (files.go).
	m.HandleFunc("GET /v1/projects/{id}/file", s.handleProjectFile)
	m.HandleFunc("GET /v1/projects/{id}/files", s.handleProjectFiles)
	m.HandleFunc("GET /v1/projects/{id}/image", s.handleProjectImage)
	// The Files tab: two panels over a checkout and its worktrees (fsfiles.go, ADR-089).
	m.HandleFunc("GET /v1/projects/{id}/fs/list", s.handleFsList)
	m.HandleFunc("GET /v1/projects/{id}/fs/compare", s.handleFsCompare)
	m.HandleFunc("GET /v1/projects/{id}/fs/changed", s.handleFsChanged)
	m.HandleFunc("GET /v1/projects/{id}/fs/diff", s.handleFsDiff)
	m.HandleFunc("POST /v1/projects/{id}/fs/copy", s.handleFsWrite("copy"))
	m.HandleFunc("POST /v1/projects/{id}/fs/move", s.handleFsWrite("move"))
	m.HandleFunc("POST /v1/projects/{id}/fs/mkdir", s.handleFsWrite("mkdir"))
	m.HandleFunc("POST /v1/projects/{id}/fs/trash", s.handleFsWrite("trash"))
	m.HandleFunc("/v1/mail/", s.handleMail)
	m.HandleFunc("GET /v1/github", s.handleGitHubStatus)
	m.HandleFunc("PATCH /v1/github", s.handleGitHubPatch)
	m.HandleFunc("DELETE /v1/github", s.handleGitHubDisconnect)
	m.HandleFunc("POST /v1/github/connect", s.handleGitHubConnect)
	m.HandleFunc("POST /v1/github/device", s.handleGitHubDeviceStart)
	m.HandleFunc("GET /v1/github/device", s.handleGitHubDeviceState)
	m.HandleFunc("DELETE /v1/github/device", s.handleGitHubDeviceCancel)
	m.HandleFunc("GET /v1/github/owners", s.handleGitHubOwners)
	m.HandleFunc("GET /v1/github/repos", s.handleGitHubRepos)
	m.HandleFunc("GET /v1/github/prs", s.handleGitHubPRs)
	m.HandleFunc("GET /v1/github/actions-usage", s.handleGitHubActionsUsage)
	m.HandleFunc("GET /v1/github/statuspage", s.handleGitHubStatusPage)
	m.HandleFunc("GET /v1/projects/{id}/github", s.handleWorktreeGitHub)
	m.HandleFunc("POST /v1/projects/{id}/github/refresh", s.handleWorktreeGitHubRefresh)
	m.HandleFunc("GET /v1/projects/{id}/github/items", s.handleGitHubItems)
	m.HandleFunc("POST /v1/projects/{id}/github/pr", s.handleCreatePR)
	m.HandleFunc("POST /v1/projects/{id}/github/repo", s.handleCreateRepo)
	// Saved prompts and commands (saved.go, ADR-051).
	m.HandleFunc("GET /v1/saved-prompts", s.handleSavedPrompts)
	m.HandleFunc("POST /v1/saved-prompts", s.handleAddSavedPrompt)
	m.HandleFunc("PATCH /v1/saved-prompts/{id}", s.handlePatchSavedPrompt)
	m.HandleFunc("DELETE /v1/saved-prompts/{id}", s.handleDeleteSavedPrompt)
	// Work / Personal on a folder (folderlabels.go, ADR-091).
	m.HandleFunc("GET /v1/folder-labels", s.handleFolderLabels)
	m.HandleFunc("PUT /v1/folder-labels", s.handleSetFolderLabel)
	// The Inbox (03-contracts.md § Inbox): what the phone's Save keeps.
	m.HandleFunc("GET /v1/inbox", s.handleInbox)
	m.HandleFunc("POST /v1/inbox", s.handleAddInbox)
	m.HandleFunc("DELETE /v1/inbox/{id}", s.handleDeleteInbox)
	m.HandleFunc("GET /v1/inbox/{id}/files/{n}", s.handleInboxFile)
	// Second Brain (brain.go, ADR-063).
	m.HandleFunc("GET /v1/brain/vaults", s.handleBrainVaults)
	m.HandleFunc("POST /v1/brain/vaults", s.handleAddBrainVault)
	m.HandleFunc("PATCH /v1/brain/vaults/{id}", s.handlePatchBrainVault)
	m.HandleFunc("POST /v1/brain/vaults/{id}/refresh", s.handleRefreshBrainVault)
	m.HandleFunc("DELETE /v1/brain/vaults/{id}", s.handleRemoveBrainVault)
	m.HandleFunc("GET /v1/omi", s.handleOmiStatus)
	m.HandleFunc("POST /v1/omi/oauth/start", s.handleOmiStart)
	m.HandleFunc("GET /v1/omi/oauth/flow", s.handleOmiFlow)
	m.HandleFunc("GET "+omi.CallbackPath, s.handleOmiCallback)
	m.HandleFunc("PUT /v1/omi/key", s.handleOmiKey)
	m.HandleFunc("POST /v1/omi/read", s.handleOmiRead)
	m.HandleFunc("DELETE /v1/omi", s.handleOmiDisconnect)
	m.HandleFunc("POST /v1/omi/more", s.handleOmiMore)
	m.HandleFunc("GET /v1/omi/conversations/{id}", s.handleOmiConversation)
	m.HandleFunc("GET /v1/omi/tasks", s.handleOmiTasks)
	m.HandleFunc("POST /v1/omi/tasks/{id}/issue", s.handleOmiTaskIssue)
	m.HandleFunc("GET /v1/pocket", s.handlePocketStatus)
	m.HandleFunc("PUT /v1/pocket/key", s.handlePocketKey)
	m.HandleFunc("POST /v1/pocket/read", s.handlePocketRead)
	m.HandleFunc("DELETE /v1/pocket", s.handlePocketDisconnect)
	m.HandleFunc("GET /v1/brain/copies", s.handleBrainCopies)
	m.HandleFunc("POST /v1/brain/copies", s.handleAddBrainCopy)
	m.HandleFunc("PATCH /v1/brain/copies/{id}", s.handlePatchBrainCopy)
	m.HandleFunc("POST /v1/brain/copies/{id}/write", s.handleWriteBrainCopy)
	m.HandleFunc("DELETE /v1/brain/copies/{id}", s.handleRemoveBrainCopy)
	m.HandleFunc("GET /v1/brain", s.handleBrainGraph)
	m.HandleFunc("GET /v1/brain/status", s.handleBrainStatus)
	// One 2nd Brain across the user's computers (ADR-118).
	m.HandleFunc("GET /v1/brain/sync", s.handleBrainSyncStatus)
	m.HandleFunc("POST /v1/brain/sync", s.handleBrainSync)
	m.HandleFunc("PUT /v1/brain/sync/home", s.handleBrainSyncHome)
	m.HandleFunc("POST /v1/brain/sync/now", s.handleBrainSyncNow)
	// Connect Caprock's MCP server to the user's agents (mcpreg.go, ADR-078).
	m.HandleFunc("GET /v1/mcp/agents", s.handleMCPAgents)
	m.HandleFunc("POST /v1/mcp/agents/{agent}/connect", s.handleMCPConnect)
	m.HandleFunc("POST /v1/mcp/agents/{agent}/disconnect", s.handleMCPDisconnect)
	m.HandleFunc("GET /v1/brain/handoff", s.handleBrainHandoff)
	m.HandleFunc("GET /v1/brain/spend", s.handleBrainSpend)
	m.HandleFunc("GET /v1/brain/decisions", s.handleBrainDecisions)
	// The names the iPhone app's dictation expects (brain.go).
	m.HandleFunc("GET /v1/brain/dictation", s.handleBrainDictation)
	// Conflicting decisions (brainconflicts.go): the list, and resolving one.
	m.HandleFunc("GET /v1/brain/conflicts", s.handleBrainConflicts)
	m.HandleFunc("POST /v1/brain/conflicts/{id}", s.handleBrainConflictAction)
	m.HandleFunc("POST /v1/brain/conflicts/{id}/draft", s.handleBrainConflictDraft)
	m.HandleFunc("POST /v1/brain/nodes", s.handleBrainDrop)
	m.HandleFunc("GET /v1/brain/imports", s.handleBrainImports)
	m.HandleFunc("POST /v1/brain/imports", s.handleBrainImport)
	m.HandleFunc("DELETE /v1/brain/imports/{source}", s.handleDeleteBrainImport)
	m.HandleFunc("GET /v1/brain/nodes/{id}", s.handleBrainNode)
	m.HandleFunc("PATCH /v1/brain/nodes/{id}", s.handlePatchBrainNode)
	m.HandleFunc("DELETE /v1/brain/nodes/{id}", s.handleDeleteBrainNode)
	m.HandleFunc("POST /v1/brain/links", s.handleBrainLink)
	m.HandleFunc("DELETE /v1/brain/links", s.handleBrainLink)
	m.HandleFunc("PUT /v1/brain/settings", s.handleBrainSettings)
	m.HandleFunc("POST /v1/brain/api/check", s.handleBrainAPICheck)
	m.HandleFunc("POST /v1/brain/backfill", s.handleBrainBackfill)
	// The cloud backup (ADR-119, brainbackup.go): loopback only, in the
	// handler, and on no device's allowlist.
	m.HandleFunc("GET /v1/brain/backup", s.handleBrainBackup)
	m.HandleFunc("POST /v1/brain/backup/{action}", s.handleBrainBackupAction)
	m.HandleFunc("DELETE /v1/brain/backup/cloud", s.handleBrainBackupDelete)
	// AI;DR (tldr.go, ADR-072): one answer squeezed by the user's own claude.
	m.HandleFunc("POST /v1/events/{id}/tldr", s.handleEventTLDR)
	// A video a prompt names, for the chat's tile (video.go).
	m.HandleFunc("GET /v1/events/{id}/video", s.handleEventVideo)
	m.HandleFunc("POST /v1/events/{id}/video/open", s.handleOpenEventVideo)
	m.HandleFunc("POST /v1/shells", s.handleStartShell)
	m.HandleFunc("GET /v1/shells", s.handleShells)
	m.HandleFunc("POST /v1/shutdown", s.handleShutdown)
	m.HandleFunc("GET /v1/team", s.handleTeam)
	m.HandleFunc("PUT /v1/team", s.handleTeamPatch)
	m.HandleFunc("GET /v1/team/preview", s.handleTeamPreview)
	m.HandleFunc("POST /v1/team/leave", s.handleTeamLeave)
	m.HandleFunc("GET /v1/team/memories", s.handleTeamMemories)
	m.HandleFunc("GET /v1/team/proposal", s.handleTeamDraft)
	m.HandleFunc("POST /v1/team/proposals", s.handleTeamPropose)
	m.HandleFunc("POST /v1/team/proposal/compare", s.handleTeamCompare)
	m.HandleFunc("GET /v1/team/rule-drafts", s.handleTeamRuleDrafts)
	m.HandleFunc("POST /v1/team/rule-drafts", s.handleTeamProposeRules)
	m.HandleFunc("GET /v1/team/given", s.handleTeamGiven)
	m.HandleFunc("POST /v1/team/live-pass", s.handleTeamLivePass)
	m.HandleFunc("POST /v1/team/reload", s.handleTeamReload)
	m.HandleFunc("POST /v1/statusline", s.handleStatusline)
	m.HandleFunc("GET /v1/statusline/{id}", s.handleStatuslineStats)
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": d.Version})
	})
	m.Handle("/", s.uiHandler())
	return s
}

// ServeHTTP applies loopback-only + security headers, then routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// Before anything else: a request from the network gets nothing until it
	// has proved which device it is. Loopback is unaffected.
	r, ok := s.pairingGate(w, r)
	if !ok {
		return
	}
	if strings.HasPrefix(r.URL.Path, "/v1/") {
		// Refuse anything that cannot be shown to come from the dashboard
		// itself or from a real local client. The same-origin policy does NOT
		// protect this API — it stops a page reading the response, not sending
		// the request — and POST /v1/agents runs a command from its body. See
		// csrf.go for the layering and why a missing Origin is not trusted.
		if reason := checkOrigin(r, s.lanHosts()...); reason != "" {
			http.Error(w, reason, http.StatusForbidden)
			return
		}
		// The dashboard is mounted at "/" so client-side routes resolve, which
		// means an unmatched path falls through to index.html. For a page that
		// is right; for the API it is a lie — a caller that mistypes an
		// endpoint, or uses one that was removed, gets 200 and HTML, then fails
		// while parsing it as JSON. Answer honestly instead.
		if _, pattern := s.mux.Handler(r); pattern == "/" {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "no such endpoint: " + r.URL.Path,
			})
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

// Close shuts down live connections.
func (s *Server) Close() {
	s.ws.Close()
	s.parts.WaitSaved() // before the daemon closes the store
}

// isLoopbackOrigin reports whether an Origin header names this machine.
//
// It parses rather than prefix-matches. The prefix form accepted
// "http://localhost.evil.example" and "http://127.0.0.1.evil.example" — both
// have the right prefix and neither is loopback — so an attacker only had to
// register a hostname starting with "localhost." to be treated as the
// dashboard. Host parsing makes the label boundary explicit.
func isLoopbackOrigin(origin string) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Host == "" {
		return false // includes the literal "null" origin (sandboxed iframe, file://)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return false
	}
	return isLoopbackHost(u.Host)
}

// --- DTOs ---

// SessionSummary is one Now-screen card.
type SessionSummary struct {
	store.Session
	Stats    store.Stats      `json:"stats"`
	Activity narrate.Activity `json:"activity"`
	Savings  cost.Savings     `json:"savings"`
	Loop     *loop.Alert      `json:"loop,omitempty"`
	Context  *ContextFill     `json:"context,omitempty"`
	// ContextNote says why Context is absent, which the client cannot work out
	// on its own: a model missing from the pricing table and a session that has
	// not answered yet both arrive as "no context", and they call for opposite
	// reactions. Empty whenever Context is present.
	ContextNote string `json:"context_note,omitempty"`
	// Gaps are the figures this session's agent does not record, field →
	// "<Agent> doesn't save <what> on this computer" (agentcat.Gaps): the one wording every
	// agent's missing figure is said in, in the slot under its tile.
	Gaps map[string]string `json:"gaps,omitempty"`
	// Description tells this session from the others on the screen: the
	// agent's own title, else the first prompt that says something. Source is
	// "title" or "prompt", so the card can style a guess differently from a
	// name.
	Description       string `json:"description,omitempty"`
	DescriptionSource string `json:"description_source,omitempty"`
	// Resume is whether this session can be carried on from here. On the list
	// it is filled for ended sessions only, so a card can offer continue
	// without a trip to the detail screen; the detail fills it for any session
	// that is not Caprock's own live one.
	Resume *ResumeInfo `json:"resume,omitempty"`
	// Detached marks a session Caprock started, not ended, whose terminal this
	// daemon does not hold — it was started before a restart. The terminal tab
	// opened an empty screen for it (FB-040); what it can do is continue.
	Detached bool `json:"detached,omitempty"`
	// ModelDisplay is the pricing table's name for the session's model (its
	// main thread's latest), "Opus 5.5" rather than the id. Empty when the
	// table does not know the model.
	ModelDisplay string `json:"model_display,omitempty"`
	// LiveSubagents is how many subagents are working in the session now:
	// heard from within the last 30 minutes and not yet stopped. Zero for an
	// ended session. The main thread is not counted.
	LiveSubagents int `json:"live_subagents,omitempty"`
	// BackgroundWork is what the session's main thread started in the
	// background and has not heard the end of — subagents, commands, Monitor
	// watches — oldest launch first (store.BackgroundWork). Omitted when
	// none, and for a session that is ended or not Claude Code with hooks.
	BackgroundWork []store.BackgroundTask `json:"background_work,omitempty"`
	// TurnOpen marks a live Claude Code session with hooks whose main thread
	// is in a turn and waits on the model: a prompt or Claude Code's own
	// compaction with no Stop after it, and no call running (every tool.pre
	// since has its tool.post; narrate.TurnOpen). Read from
	// the events the activity is already read from, so it costs no read of
	// its own. A row whose turn is open and whose last_event_at is older than
	// the UI's STALL_MS says *no reply 2d* (.ai/04-ui.md § Sidebar, *Stalled*).
	TurnOpen bool `json:"turn_open,omitempty"`
	// SurvivesRestart marks a live session Caprock started whose terminal is
	// held by a pty-host (ADR-033), so restarting or upgrading Caprock leaves
	// it running. A live owned session without it is in the daemon's own PTY
	// (the fallback) and ends with the daemon; the upgrade notice counts those.
	SurvivesRestart bool `json:"survives_restart,omitempty"`
	// ScriptRun marks a live session a script or another program started
	// rather than a person — a `codex exec` run, a `claude -p` or SDK run —
	// which answers one request and exits. The sidebar folds a project's
	// into one row while they run (.ai/04-ui.md § Sidebar). Never set on an
	// ended session or one Caprock started.
	ScriptRun bool `json:"script_run,omitempty"`
	// PendingMove is the automatic move Caprock holds back because the
	// session runs background work the move would stop (ADR-090 amended
	// 2026-12-02): the limit strip's warning, Move now and Wait. Absent when
	// none.
	PendingMove *PendingMove `json:"pending_move,omitempty"`
	// MovedTo is the computer an ended session went on on (ADR-137).
	MovedTo *store.SessionMove `json:"moved_to,omitempty"`
	// OpenTerminal is how this session can be opened in the user's own
	// terminal application, filled wherever Resume is. Absent for an agent
	// that cannot reopen a session by id, and when the daemon cannot open
	// terminals at all.
	OpenTerminal *OpenTerminalInfo `json:"open_terminal,omitempty"`
}

// survivor is the optional half of AgentController that knows which sessions
// outlive the daemon. Optional so test doubles need not grow a method.
type survivor interface{ Survives(sessionID string) bool }

// nudger is the optional half of AgentController that knows the newest input
// typed into a session it holds (narrate.Nudge), which the status reads
// until the session writes an event after it.
type nudger interface {
	Nudge(sessionID string) (narrate.Nudge, bool)
}

// ContextFill is the "context fill %" badge input: last turn's prompt size vs the model window.
type ContextFill struct {
	Tokens int64   `json:"tokens"`
	Window int64   `json:"window"`
	Pct    float64 `json:"pct"`
	// NextCallUSD is what the next tool call costs at this context before it
	// does any work, because every call re-reads the whole conversation as a
	// cache read. It is the marginal figure, and the marginal figure is the
	// one that makes a full context legible: a percentage says the window is
	// nearly full, this says what that is charging per call.
	NextCallUSD float64 `json:"next_call_usd"`
	// ColdCallUSD is what the next call would cost with nothing cached — the
	// first reply after the conversation moves to another sign-in, whose
	// prompt cache it does not reach — at the pricing table's cache-write
	// rate for the model (contexttax.ColdCall). An estimate at API prices;
	// omitted when the model has no row, as next_call_usd is 0 then.
	ColdCallUSD float64 `json:"cold_call_usd,omitempty"`
	// At is when what it measured happened, unix ms: the main-thread turn,
	// or the compaction boundary whose post_tokens it reads. A compaction
	// in GET /v1/sessions/{id}/compaction at or after it replaced it.
	At int64 `json:"at,omitempty"`
}

// SessionDetail is /v1/sessions/{id}.
type SessionDetail struct {
	SessionSummary
	Files  []string      `json:"files"`
	Events []event.Event `json:"events"`
	// CostSeries is the session's cumulative cost over all its priced turns,
	// ending at stats.cost_usd: what the "Cost, cumulative" line plots.
	CostSeries *store.CostSeries `json:"cost_series,omitempty"`
	// Repo is where the session's directory lives on the web, from its git
	// remote; absent when the directory is not in a repository.
	Repo *gitremote.Repo `json:"repo,omitempty"`
	// PRs are the pull requests this session opened or merged, latest first.
	PRs []store.SessionPR `json:"prs"`
	// RelayedFrom is the session this one was started to carry on; RelayedTo
	// the sessions started to carry this one on (ADR-032).
	RelayedFrom *store.RelayLink  `json:"relayed_from,omitempty"`
	RelayedTo   []store.RelayLink `json:"relayed_to"`
}

func (s *Server) summarize(ctx context.Context, sess store.Session) (SessionSummary, []event.Event, error) {
	q := s.d.Store.DB()
	// The reads of the session's events go through the per-session cache,
	// keyed by the generation read before them (recentcache.go).
	gen, err := store.ReadEventsGen(ctx, q, sess.SessionID)
	if err != nil {
		return SessionSummary{}, nil, err
	}
	return s.summarizeAt(ctx, sess, s.recent.entry(sess.SessionID, gen))
}

// summarizeAt is summarize over the session's cache entry, for a caller that
// reads more from the same entry (the Jarvis digest's task list).
func (s *Server) summarizeAt(ctx context.Context, sess store.Session, rec *recentEntry) (SessionSummary, []event.Event, error) {
	q := s.d.Store.DB()
	st, err := store.GetStats(ctx, q, sess.SessionID)
	if err != nil {
		return SessionSummary{}, nil, err
	}
	last, err := readOnce(&rec.mu, &rec.last, func() ([]event.Event, error) {
		return store.LastEvents(ctx, q, sess.SessionID, 60)
	})
	if err != nil {
		return SessionSummary{}, nil, err
	}
	var la *loop.Alert
	if s.d.ActiveLoops != nil {
		la = s.d.ActiveLoops(sess.SessionID)
	}
	opt := narrate.Options{Now: s.d.Now(), IdleAfter: s.d.IdleAfter, Looping: la != nil, SessionEnded: sess.Status == store.StatusEnded}
	var background []store.BackgroundTask
	if sess.Status != store.StatusEnded {
		// The main thread's newest event decides whether the parent's turn
		// has ended, and keys its background work (backgroundFor). When
		// subagents filled the window it is read on its own.
		mainLast := newestMain(last)
		if mainLast == nil {
			main, err := readOnce(&rec.mu, &rec.mainLast, func() ([]event.Event, error) {
				return store.LastEventsFiltered(ctx, q, sess.SessionID, 1, store.EventFilter{MainOnly: true})
			})
			if err != nil {
				return SessionSummary{}, nil, err
			}
			if len(main) > 0 {
				m := main[0]
				mainLast = &m
				opt.MainLast = &m
			}
		}
		// Counted before narrating: a turn that ended with subagents, commands
		// or watches it started still at work is "waiting on background
		// work", not waiting on anyone.
		if background, err = s.backgroundFor(ctx, sess, mainLast); err != nil {
			return SessionSummary{}, nil, err
		}
		live, err := store.LiveSubagentIDs(ctx, q, sess.SessionID, s.d.Now().Add(-liveSubagentWindow).UnixMilli(), store.BackgroundAgentIDs(background))
		if err != nil {
			return SessionSummary{}, nil, err
		}
		opt.LiveSubagents, opt.BackgroundShells, opt.BackgroundMonitors = backgroundCounts(live, background)
	}
	if sess.Owned && sess.Status != store.StatusEnded {
		if nd, ok := s.d.Agents.(nudger); ok {
			if n, ok := nd.Nudge(sess.SessionID); ok {
				opt.Nudge = &n
			}
		}
	}
	if m, ok := s.moves.get(sess.SessionID); ok {
		opt.Move = &m
	}
	act := narrate.Summarize(last, opt)
	// Started by Caprock, hooks installed, and not one hook yet: held at a
	// screen before its first, which nobody may be watching (#1118).
	if sess.StartedAt > 0 && narrate.HeldAtStart(sess.Agent, sess.Owned, sess.Status == store.StatusEnded, sess.HasHooks, s.d.HooksOn != nil && s.d.HooksOn(), len(last), time.UnixMilli(sess.StartedAt), s.d.Now()) {
		act = narrate.StartPromptActivity(time.UnixMilli(sess.StartedAt))
	}
	if act.Health == narrate.HealthWorking && act.Background == 0 && act.BackgroundTasks == 0 && !act.FromInput && sess.Status == store.StatusIdle {
		act.Health = narrate.HealthIdle
		act.Phrase = narrate.IdlePhrase(act.Phrase)
	}
	// Turns the pricing table could not price are counted beside the cost, so
	// a session on a model with no published price reads "unknown", not $0.00.
	// Kept per generation: a turn priced late is an update, which moves it.
	if st.UnpricedTurns, err = readOnce(&rec.mu, &rec.unpriced, func() (int64, error) {
		return store.SessionUnpricedTurns(ctx, q, sess.SessionID)
	}); err != nil {
		return SessionSummary{}, nil, err
	}
	if sess.Agent == "cursor" || sess.Agent == "hermes" {
		u, err := readOnce(&rec.mu, &rec.usage, func() ([2]int64, error) {
			r, n, err := store.SessionUsageCount(ctx, q, sess.SessionID)
			return [2]int64{r, n}, err
		})
		if err != nil {
			return SessionSummary{}, nil, err
		}
		// A usage record is Cursor's or Hermes's running total, nobody's
		// turn; the requests it carries are the count shown beside the turns.
		st.Turns, st.Requests = max(0, st.Turns-u[0]), u[1]
	}
	// The session's cache is weighed at its model's own rates (Opus 5.5 and
	// Sonnet 5.5 read at 0.05x of input, most rows at 0.10x). Its model, not a
	// per-model read: the session pages show the hit rate, which no weight
	// moves, and a query per listed session for a figure no row shows is not
	// worth its cost.
	var uses []cost.CacheUse
	if sess.Model != "" {
		uses = []cost.CacheUse{{Model: sess.Model, CacheRead: st.CacheRead, CacheWrite: st.CacheWrite}}
	}
	sum := SessionSummary{Session: sess, Stats: st, Activity: act, Savings: s.d.Table.SavingsFor(st.TokensIn, st.CacheRead, st.CacheWrite, uses), Loop: la}
	sum.TurnOpen = sess.Status != store.StatusEnded && sess.HasHooks && (sess.Agent == "" || sess.Agent == "claude") && narrate.TurnOpen(last)
	sum.Description, sum.DescriptionSource = describeWith(sess, func() (string, error) {
		return rec.promptLine(sess.Prompt, func() ([]string, error) {
			return store.FirstPrompts(ctx, q, sess.SessionID, promptsScanned)
		})
	})
	if sess.Owned && sess.Status != store.StatusEnded && s.d.Agents != nil && !s.d.Agents.Holds(sess.SessionID) {
		sum.Detached = true
	}
	if sess.Owned && sess.Status != store.StatusEnded && !sum.Detached {
		if sv, ok := s.d.Agents.(survivor); ok && sv.Survives(sess.SessionID) {
			sum.SurvivesRestart = true
		}
		if pm, ok := s.d.Agents.(PendingMover); ok {
			if p, held := pm.PendingMove(sess.SessionID); held {
				sum.PendingMove = &p
			}
		}
	}
	if s.d.ScriptRun != nil && !sess.Owned && sess.Status != store.StatusEnded {
		sum.ScriptRun = s.d.ScriptRun(sess)
	}
	if sess.Status == store.StatusEnded || sum.Detached {
		sum.Resume = s.resumeInfo(ctx, sess)
		sum.OpenTerminal = s.openTerminalInfo(sess)
	}
	if sess.Status == store.StatusEnded {
		if mv, ok, err := store.GetSessionMove(ctx, q, sess.SessionID); err != nil {
			return SessionSummary{}, nil, err
		} else if ok {
			sum.MovedTo = &mv
		}
	}
	sum.ModelDisplay = s.modelDisplay(sess.Model)
	sum.LiveSubagents = opt.LiveSubagents
	sum.BackgroundWork = background
	// Context fill: last assistant turn's input+cache tokens vs the model's window.
	// When it cannot be computed, say which of the two reasons applies. The
	// dashboard used to caption every empty Context "unknown model", including
	// on a session whose model it was naming in the neighbouring column — the
	// model is known there, it just has not answered yet.
	//
	// Measured on the main thread's last turn, not a subagent's: a subagent
	// starts from a fresh, small prompt, so a session whose context was nearly
	// full read nearly empty for as long as its subagent ran. Only a session
	// with no main-thread turn at all (an OpenCode child session) is measured
	// by its subagent turns, which are then its own.
	sum.Gaps = agentcat.Gaps(sess.Agent, agentcat.SessionFacts{
		Tokens:        st.TokensIn + st.TokensOut + st.CacheRead + st.CacheWrite,
		CostUSD:       st.CostUSD,
		UnpricedTurns: st.UnpricedTurns,
	})
	sum.ContextNote = "no turn yet"
	if readsOwnContext(sess.Agent) {
		// The agent measured its window itself (Cursor's
		// contextWindowStatusAtCreation): that reading is the meter. Its
		// turns' tokens are reconciled totals, not one request's size, and
		// its model ids are not the table's, so the fill below would be
		// wrong twice over.
		r, found := lastReading(last)
		if !found {
			got, err := readOnce(&rec.mu, &rec.reading, func() (foundReading, error) {
				r, found, err := store.LastContextReading(ctx, q, sess.SessionID)
				return foundReading{r: r, found: found}, err
			})
			if err != nil {
				return SessionSummary{}, nil, err
			}
			r, found = got.r, got.found
		}
		if found {
			sum.Context, sum.ContextNote = s.readingFill(r, sess.Model), ""
			if sum.Context != nil && sum.Context.Window == 0 {
				// A share alone: the tile shows it, and its sub-line says
				// what is missing where the tokens would be.
				sum.ContextNote = agentcat.ShareOnly(sess.Agent)
			}
		} else {
			sum.ContextNote = "no context reading yet"
		}
		return sum, last, nil
	}
	turn, ok := lastContextTurn(last)
	if !ok || turn.Subagent() {
		main, err := readOnce(&rec.mu, &rec.mainTurn, func() (foundEvent, error) {
			ev, found, err := store.LastMainTurn(ctx, q, sess.SessionID)
			return foundEvent{ev: ev, found: found}, err
		})
		if err != nil {
			return SessionSummary{}, nil, err
		}
		if main.found {
			turn, ok = main.ev, true
		}
	}
	if ok {
		sum.Context, sum.ContextNote = s.contextFill(turn, sess.Model)
		// A compaction after that turn replaced the context it measured: the
		// meter read the size before /compact until the model answered again.
		// The boundary carries the size after, when Claude Code wrote it.
		if post, at, ok := compactedSince(last); ok && sum.Context != nil {
			sum.Context = s.fill(sum.Context.Window, post, firstNonEmpty(turn.Model, sess.Model))
			sum.Context.At = at
		}
	}
	// An agent with no figure that is one request's size has no context
	// fill to show: its turns' tokens are sums over requests, and measured
	// against a window they read as a fill they never were. A turn that
	// carries the agent's own reading of the context is measured by it.
	if g := sum.Gaps[agentcat.GapContext]; g != "" && ok {
		if f := ownContext(turn); f != nil {
			sum.Context, sum.ContextNote = s.fill(f.Window, f.Tokens, firstNonEmpty(turn.Model, sess.Model)), ""
			sum.Context.At = turn.Ts.UnixMilli()
		} else {
			sum.Context, sum.ContextNote = nil, g
		}
	} else if g != "" {
		sum.ContextNote = g
	}
	return sum, last, nil
}

// ownContext is the context size an agent recorded on a turn itself
// (`context_tokens` of `context_window`), for an agent whose token counts
// are not one request's; nil when the turn carries none.
func ownContext(e event.Event) *ContextFill {
	var p struct {
		Tokens int64 `json:"context_tokens"`
		Window int64 `json:"context_window"`
	}
	if len(e.Payload) == 0 || json.Unmarshal(e.Payload, &p) != nil || p.Tokens <= 0 || p.Window <= 0 {
		return nil
	}
	return &ContextFill{Tokens: p.Tokens, Window: p.Window}
}

// contextFill measures one turn's prompt against its model's window, or says
// why it cannot.
func (s *Server) contextFill(e event.Event, sessionModel string) (*ContextFill, string) {
	model := firstNonEmpty(e.Model, sessionModel)
	if model == "" {
		return nil, "unknown model"
	}
	if s.d.Table == nil {
		return nil, "no pricing table"
	}
	row, ok := s.d.Table.Lookup(model)
	if !ok || row.ContextWindow == 0 {
		// Naming it matters: an id the table does not carry is the one
		// thing a user can report and we can fix.
		return nil, model + " not in pricing table"
	}
	f := s.fill(row.ContextWindow, e.Tokens.In+e.Tokens.CacheRead+e.Tokens.CacheWrite, model)
	f.At = e.Ts.UnixMilli()
	return f, ""
}

// readsOwnContext names the agents whose turns carry their own context
// reading (`context_tokens`, `context_window`) instead of one request's
// tokens.
func readsOwnContext(agent string) bool { return agent == "cursor" }

// lastReading is the newest main-thread turn in a window of events that
// carries an agent's own context reading.
func lastReading(evs []event.Event) (store.ContextReading, bool) {
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		if e.Subagent() || e.Kind != event.KindTurnUser && e.Kind != event.KindTurnAssistant {
			continue
		}
		var p struct {
			Tokens int64    `json:"context_tokens"`
			Window int64    `json:"context_window"`
			Pct    *float64 `json:"context_pct"`
			Model  string   `json:"model"`
		}
		if json.Unmarshal(e.Payload, &p) != nil || p.Tokens <= 0 && p.Pct == nil {
			continue
		}
		r := store.ContextReading{Tokens: max(0, p.Tokens), Window: p.Window, Model: firstNonEmpty(e.Model, p.Model), At: e.Ts.UnixMilli()}
		if p.Pct != nil {
			r.Pct, r.HasPct = *p.Pct, true
		}
		return r, true
	}
	return store.ContextReading{}, false
}

// readingFill is an agent's own reading as the meter shows it. With tokens,
// the window is the agent's, else the table's for the model. A reading that
// is a share alone (Cursor's November 2025 builds) is shown as that share,
// with no tokens and no window (both 0): the window Cursor measured against
// is not recorded, and the table's may not be it (Cursor gives Claude 176k
// or 200k where the table says 1M), so no token count is made up from it.
// No next-call price: the agent bills its own way (ADR-095), not by
// Caprock's table.
func (s *Server) readingFill(r store.ContextReading, sessionModel string) *ContextFill {
	window := r.Window
	if r.Tokens > 0 && window <= 0 && s.d.Table != nil {
		if row, ok := s.d.Table.Lookup(firstNonEmpty(r.Model, sessionModel)); ok {
			window = row.ContextWindow
		}
	}
	if r.Tokens > 0 && window > 0 {
		return &ContextFill{Tokens: r.Tokens, Window: window, Pct: 100 * float64(r.Tokens) / float64(window), At: r.At}
	}
	if r.HasPct {
		return &ContextFill{Pct: min(100, max(0, r.Pct)), At: r.At}
	}
	return nil
}

// fill is toks of a window, priced at model's cache-read rate.
func (s *Server) fill(window, toks int64, model string) *ContextFill {
	f := &ContextFill{Tokens: toks, Window: window, Pct: 100 * float64(toks) / float64(window)}
	if row, ok := s.d.Table.Lookup(model); ok {
		f.NextCallUSD = contexttax.NextCall(toks, contexttax.PricesOf(row))
		f.ColdCallUSD = contexttax.ColdCall(toks, row)
	}
	return f
}

// compactedSince is the context left by a main-thread compaction newer than
// every main-thread turn in the window: the boundary's post_tokens and its
// time, unix ms. False when a turn followed it (the turn measures the
// context then) or the boundary did not say.
func compactedSince(evs []event.Event) (int64, int64, bool) {
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		if e.Subagent() {
			continue
		}
		switch {
		case e.Kind == event.KindTurnAssistant && e.Tokens != nil && e.Tokens.In+e.Tokens.CacheRead+e.Tokens.CacheWrite > 0:
			return 0, 0, false
		case e.Kind == event.KindContextCompacted:
			var p struct {
				Post int64 `json:"post_tokens"`
			}
			if json.Unmarshal(e.Payload, &p) != nil || p.Post <= 0 {
				return 0, 0, false
			}
			return p.Post, e.Ts.UnixMilli(), true
		}
	}
	return 0, 0, false
}

// lastContextTurn is the newest assistant turn with usage in a window of
// events, preferring the main thread's: a subagent's turn is returned only
// when the window holds no main-thread turn, and the caller looks further back
// for one before settling for it.
func lastContextTurn(evs []event.Event) (event.Event, bool) {
	var sub *event.Event
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		if e.Kind != event.KindTurnAssistant || e.Tokens == nil {
			continue
		}
		if !e.Subagent() {
			return e, true
		}
		if sub == nil {
			sub = &evs[i]
		}
	}
	if sub != nil {
		return *sub, true
	}
	return event.Event{}, false
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// --- handlers ---

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	active := r.URL.Query().Get("active") == "true"
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	search := r.URL.Query().Get("q")
	across, ok := s.machinesAll(w, r)
	if !ok {
		return
	}
	if across && r.URL.Query().Get("dir") != "" {
		s.failCode(w, http.StatusBadRequest, errors.New("dir is a folder on this machine; machines=all does not take it"))
		return
	}
	// ?pid= lists the live sessions whose agent process is that pid (the
	// shim's parent, which is also an MCP server's parent): how `caprock mcp`
	// tells which session it serves. Usually one; a /clear leaves the
	// replaced session on the same process until it is retired, so newest
	// first.
	if v := r.URL.Query().Get("pid"); v != "" {
		if across {
			s.failCode(w, http.StatusBadRequest, errors.New("pid is a process on this machine; machines=all does not take it"))
			return
		}
		pid, err := strconv.Atoi(v)
		if err != nil || pid <= 1 {
			s.failCode(w, http.StatusBadRequest, errors.New("pid is a process id above 1"))
			return
		}
		sessions, err := store.ListSessionsQuery(ctx, s.d.Store.DB(), store.SessionQuery{Active: true}, 500)
		if err != nil {
			s.fail(w, err)
			return
		}
		out := []SessionSummary{}
		for _, sess := range sessions {
			if sess.PID != pid || sess.Status == store.StatusEnded {
				continue
			}
			sum, _, err := s.summarize(ctx, sess)
			if err != nil {
				s.fail(w, err)
				return
			}
			out = append(out, sum)
			if limit > 0 && len(out) == limit {
				break
			}
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	// ?dir= lists one Projects row's sessions — an exact match on the
	// directory the row is keyed on, not a search (see ListSessionsInDir).
	if dir := r.URL.Query().Get("dir"); dir != "" {
		sessions, err := store.ListSessionsInDir(ctx, s.d.Store.DB(), dir, limit)
		if err != nil {
			s.fail(w, err)
			return
		}
		out := make([]SessionSummary, 0, len(sessions))
		for _, sess := range sessions {
			sum, _, err := s.summarize(ctx, sess)
			if err != nil {
				s.fail(w, err)
				return
			}
			// Every row carries whether it can be picked up: the caller is
			// about to offer exactly that, for live sessions as well as ended.
			sum.Resume = s.resumeInfo(ctx, sess)
			sum.OpenTerminal = s.openTerminalInfo(sess)
			out = append(out, sum)
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	// ?chats=exclude leaves the chats out (the work lists), ?chats=only lists
	// them alone (ADR-071); absent, every session, as before.
	f := store.SessionQuery{Active: active, Search: search}
	switch r.URL.Query().Get("chats") {
	case "exclude":
		f.Chats = store.ChatsExcluded
	case "only":
		f.Chats = store.ChatsOnly
	}
	sessions, err := store.ListSessionsQuery(ctx, s.d.Store.DB(), f, limit)
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]SessionSummary, 0, len(sessions))
	for _, sess := range sessions {
		sum, _, err := s.summarize(ctx, sess)
		if err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, sum)
	}
	// How many exist, beside how many are in this page. The list is capped at
	// 200, and a screen that labels a truncated array "Ended · 200" states a
	// count of what it fetched as though it were a count of what there is —
	// while the lifetime strip on the same screen says otherwise.
	if across {
		// One list across computers (ADR-067, Phase 3): an object, not the
		// plain array, so the computers that did not answer are named.
		rows, listed := s.sessionsAcross(ctx, r.URL.Query(), limit, out)
		writeJSON(w, http.StatusOK, map[string]any{"sessions": rows, "machines": listed})
		return
	}
	if total, err := store.CountSessionsQuery(ctx, s.d.Store.DB(), f); err == nil {
		w.Header().Set("X-Total-Count", strconv.Itoa(total))
	}
	writeJSONTagged(w, r, out)
}

// writeJSONTagged is writeJSON for a 200 that a client asks for again and
// again: the answer carries an ETag, a hash of its body and its
// X-Total-Count, and a request naming that tag in If-None-Match gets a 304
// with no body. The answer is still built; what an unchanged one no longer
// costs is the bytes and the client's parse of them. The session list is
// asked for once a minute per window and was 424 KB on the owner's Mac
// (2026-11-24 audit), the same list most minutes.
func writeJSONTagged(w http.ResponseWriter, r *http.Request, v any) {
	b, err := encodeJSON(v)
	if err != nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	h := fnv.New64a()
	_, _ = h.Write(b)
	_, _ = io.WriteString(h, "\x00"+w.Header().Get("X-Total-Count"))
	tag := `"` + strconv.FormatUint(h.Sum64(), 36) + `"`
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "no-cache")
	if etagMatches(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	sess, err := store.GetSession(ctx, s.d.Store.DB(), id)
	if err != nil {
		s.notFoundOrFail(w, err)
		return
	}
	gen, err := store.ReadEventsGen(ctx, s.d.Store.DB(), sess.SessionID)
	if err != nil {
		s.fail(w, err)
		return
	}
	rec := s.recent.entry(sess.SessionID, gen)
	sum, last, err := s.summarizeAt(ctx, sess, rec)
	if err != nil {
		s.fail(w, err)
		return
	}
	// The cost line is read from every priced turn, not from the 60 events
	// below: Cursor and Hermes keep a chat's cost on one reconciled row, and
	// a line over the window read $0.00 beside a Cost tile that did not.
	series, err := readOnce(&rec.mu, &rec.costSeries, func() (store.CostSeries, error) {
		return store.SessionCostSeries(ctx, s.d.Store.DB(), sess.SessionID)
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	// `light=1` sends `events` and `files` empty: the phone's chat tab asks
	// for the header only, through the relay, and reads its conversation
	// from /events in parallel. The events were most of a detail's bytes. A
	// daemon from before the flag ignores it and sends them, which a caller
	// copes with — the shape is the same.
	light := r.URL.Query().Get("light") == "1"
	files := []string{}
	if !light {
		files, err = store.SessionFiles(ctx, s.d.Store.DB(), id, 100)
		if err != nil {
			s.fail(w, err)
			return
		}
		if files == nil {
			files = []string{}
		}
	}
	if last == nil || light {
		last = []event.Event{}
	}
	sum.Resume = s.resumeInfo(ctx, sess)
	sum.OpenTerminal = s.openTerminalInfo(sess)
	from, to, err := store.RelayLinks(ctx, s.d.Store.DB(), sess)
	if err != nil {
		s.fail(w, err)
		return
	}
	detail := SessionDetail{SessionSummary: sum, Files: files, Events: last, CostSeries: &series, PRs: []store.SessionPR{}, RelayedFrom: from, RelayedTo: to}
	if r, ok := s.repos.get(ctx, sess.Cwd); ok {
		detail.Repo = &r
	}
	if prs, err := store.SessionPRs(ctx, s.d.Store.DB(), id); err == nil && prs != nil {
		detail.PRs = prs
	}
	writeJSON(w, http.StatusOK, detail)
}

// handleSessionNotes returns what Claude said in a session, in prose, newest
// first. Subagent sidechains are excluded — they are about half of all
// assistant turns, and presenting a subagent's words as the main thread's is
// worse than showing nothing.
func (s *Server) handleSessionNotes(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	notes, err := store.SessionNotes(r.Context(), s.d.Store.DB(), r.PathValue("id"), limit)
	if err != nil {
		s.fail(w, err)
		return
	}
	if notes == nil {
		notes = []store.AssistantNote{}
	}
	writeJSON(w, http.StatusOK, notes)
}

// handleSearchNotes searches Claude's prose across every session, because the
// question people actually have is "which session was it where Claude explained
// the SSO thing?" rather than "show me session 17". Everything stays local.
func (s *Server) handleSearchNotes(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	notes, err := store.SearchNotes(r.Context(), s.d.Store.DB(), r.URL.Query().Get("q"), limit, before)
	if err != nil {
		s.fail(w, err)
		return
	}
	if notes == nil {
		notes = []store.AssistantNote{}
	}
	writeJSON(w, http.StatusOK, notes)
}

func (s *Server) handleSessionEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	// `newest=1` returns the tail rather than the head. Paging from the start is
	// right for a timeline being read forwards, and wrong for anything showing
	// recent activity: on a session with thousands of events, `after=0` hands
	// back the first few hundred — hours old — and a caller that asked for "what
	// just happened" renders an empty window without knowing why.
	var evs []event.Event
	var err error
	if before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64); before > 0 {
		// Paging backwards from a known point — what the timeline does when the
		// reader asks for more history.
		evs, err = store.EventsBefore(r.Context(), s.d.Store.DB(), id, before, limit)
	} else if r.URL.Query().Get("newest") == "1" {
		// `main=1` and `kind=a,b` filter before the limit, so a parent whose
		// subagents log hundreds of events an hour still gets its own newest
		// calls rather than a page of theirs.
		f := store.EventFilter{MainOnly: r.URL.Query().Get("main") == "1"}
		for _, k := range strings.Split(r.URL.Query().Get("kind"), ",") {
			if k = strings.TrimSpace(k); k != "" {
				f.Kinds = append(f.Kinds, k)
			}
		}
		f.SinceMS, _ = strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		evs, err = store.LastEventsFiltered(r.Context(), s.d.Store.DB(), id, limit, f)
	} else {
		evs, err = store.ListEvents(r.Context(), s.d.Store.DB(), id, after, limit)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if evs == nil {
		evs = []event.Event{}
	}
	// `slim` sends what its reader keeps of each event (slimevents.go), cut
	// before the wire rather than after: 1 is the inspector's, pulse the Live
	// pulse's, feed the activity feed's.
	if slim := slimmers[r.URL.Query().Get("slim")]; slim != nil {
		for i := range evs {
			evs[i] = slim(evs[i])
		}
	}
	writeJSON(w, http.StatusOK, evs)
}

func (s *Server) handleEventsFeed(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	evs, err := store.EventsAfter(r.Context(), s.d.Store.DB(), after, limit)
	if err != nil {
		s.fail(w, err)
		return
	}
	if evs == nil {
		evs = []event.Event{}
	}
	writeJSON(w, http.StatusOK, evs)
}

func (s *Server) handleSessionDiff(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	sess, err := store.GetSession(ctx, s.d.Store.DB(), id)
	if err != nil && strings.Contains(err.Error(), "no rows") && s.d.Shells != nil && s.d.Shells.IsShell(id) {
		// A shell tab has no sessions row (agents.KindShell), but the
		// inspector shows its folder's changes like any tab's. Shells stay
		// the machine's: a paired device is refused as on their terminal.
		if s.refuseShellToDevice(w, r, id) {
			return
		}
		for _, sh := range s.d.Shells.Shells() {
			if sh.ID == id {
				sess, err = store.Session{SessionID: id, Cwd: sh.Cwd}, nil
				break
			}
		}
	}
	if err != nil {
		s.notFoundOrFail(w, err)
		return
	}
	if sess.Cwd == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "session has no known working directory"})
		return
	}
	q := r.URL.Query()
	var res any
	switch {
	case q.Get("path") != "":
		res, err = gitdiff.File(ctx, sess.Cwd, q.Get("path"), q.Get("from"))
	case q.Get("patch") == "0":
		res, err = gitdiff.Summary(ctx, sess.Cwd)
	default:
		res, err = gitdiff.Diff(ctx, sess.Cwd)
	}
	if errors.Is(err, gitdiff.ErrNoChange) {
		s.failCode(w, http.StatusNotFound, err)
		return
	}
	if errors.Is(err, gitdiff.ErrNotARepo) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "not a git repository", "cwd": sess.Cwd})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// rangeFrom maps ?range= to a start time. Ranges are calendar-aware in the
// daemon's local time zone (the user's "today").
// parseDays reads a plain "<n>d" range. Bounded at ten years so a typo cannot
// ask for an unbounded scan.
func parseDays(rng string) (int, bool) {
	if len(rng) < 2 || (rng[len(rng)-1] != 'd' && rng[len(rng)-1] != 'D') {
		return 0, false
	}
	n, err := strconv.Atoi(rng[:len(rng)-1])
	if err != nil || n <= 0 || n > 3650 {
		return 0, false
	}
	return n, true
}

func (s *Server) rangeFrom(rng string) (int64, string) {
	now := s.d.Now()
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch rng {
	case "", "today":
		return midnight.UnixMilli(), "today"
	case "7d":
		return midnight.AddDate(0, 0, -6).UnixMilli(), "7d"
	case "30d":
		return midnight.AddDate(0, 0, -29).UnixMilli(), "30d"
	case "all":
		return 0, "all"
	}
	if d, err := time.ParseDuration(rng); err == nil && d > 0 {
		return now.Add(-d).UnixMilli(), rng
	}
	// A day-suffixed range Go's ParseDuration cannot read ("90d" — durations
	// stop at hours) used to fall through to today, so `range=90d` quietly
	// reported FEWER sessions than `30d`. Handle the form people actually type.
	if n, ok := parseDays(rng); ok {
		return midnight.AddDate(0, 0, -(n - 1)).UnixMilli(), rng
	}
	return midnight.UnixMilli(), "today"
}

// SummaryResponse extends the store summary with burn rate and savings.
type SummaryResponse struct {
	store.Summary
	Savings    cost.Savings `json:"savings"`
	Burn       Burn         `json:"burn"`
	Pricing    string       `json:"pricing_version"`
	Throttles  int64        `json:"throttles"`             // rate-limit/overloaded events in range (honest signal, not a forecast)
	RateLimits *RateLimits  `json:"rate_limits,omitempty"` // live window state from Claude Code's statusline (Pro/Max only); nil when unknown
	// CodexRateLimits is Codex's plan windows as its newest transcript last
	// recorded them: measured, with observed_at, and never a forecast. nil
	// when no Codex transcript has carried one.
	CodexRateLimits *RateLimits `json:"codex_rate_limits,omitempty"`
	// Usual is this machine's own 30-day baseline the cockpit sets a
	// session's headline against (store.Usual); absent with too little
	// history, so a new user sees nothing rather than a guess.
	Usual *store.Usual `json:"usual,omitempty"`
	// Machines and All answer ?machines=all (ADR-067, Phase 3): every other
	// computer's figures for the same range and agent, and the sum of this
	// machine and those that answered. Absent without it.
	Machines []MachineCost   `json:"machines,omitempty"`
	All      *AcrossMachines `json:"all,omitempty"`
}

// RateLimits is the current plan-limit window state (from the statusline feed).
type RateLimits struct {
	FiveHour *RateWindow `json:"five_hour,omitempty"`
	SevenDay *RateWindow `json:"seven_day,omitempty"`
}

// RateWindow is one window's measured state plus an optional honest forecast.
type RateWindow struct {
	UsedPercentage float64 `json:"used_percentage"` // 0..100, measured
	ResetsAt       int64   `json:"resets_at"`       // unix seconds, from Claude Code
	// Forecast is a conditional "~Nh to limit at current pace" — present only when
	// the measured slope is rising and exhaustion is projected before the reset.
	// nil ⇒ show only the measured fact (no guess).
	Forecast string `json:"forecast,omitempty"`
	// LimitAt is when the same pace reaches 100% (unix ms), set exactly when
	// Forecast is, so the dashboard can say "around 19:10" without parsing
	// the sentence.
	LimitAt int64 `json:"limit_at,omitempty"`
	// ObservedAt is when the agent wrote this figure (unix ms). Set for
	// Codex, whose windows are read out of a transcript that may be hours or
	// days old; Claude Code's arrive live and leave it unset.
	ObservedAt int64 `json:"observed_at,omitempty"`
}

// Burn is the recent spend rate ("$/hr equivalent, tokens/min") over a short window.
type Burn struct {
	WindowMin  int     `json:"window_min"`
	USDPerHour float64 `json:"usd_per_hour"`
	TokPerMin  float64 `json:"tokens_per_min"`
	Turns      int64   `json:"turns"`
	// Filling is true while the daemon has been up for less than the window,
	// so the screen can say "still measuring" rather than print a rate
	// extrapolated from a handful of seconds. Honest arithmetic on twenty
	// seconds of history still reads as an alarming number.
	Filling bool `json:"filling,omitempty"`
}

// handleUpdate reports the cached release status. It performs no network I/O:
// a page load must never trigger an outbound call, even with checks enabled.
func (s *Server) handleUpdate(w http.ResponseWriter, _ *http.Request) {
	if s.d.Update == nil || s.d.Settings == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("update checks are not available"))
		return
	}
	writeJSON(w, http.StatusOK, s.d.Update.Status(s.d.Settings.Get().UpdateChecks, s.d.Version))
}

// handleUpdateCheck performs the check on demand. Refused outright when the
// user has not enabled checks — the opt-in is enforced here, not just in the
// UI, so no page and no script can make Caprock reach the network uninvited.
// With ?soon=1 (the window was focused or shown) it is not forced: it runs
// only when the last check is ten minutes old, and otherwise answers with
// the cached status.
func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if s.d.Update == nil || s.d.Settings == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("update checks are not available"))
		return
	}
	if !s.d.Settings.Get().UpdateChecks {
		s.failCode(w, http.StatusForbidden, errors.New("release checks are off; enable them in settings"))
		return
	}
	// A failed check is reported in the payload, not as an error status: not
	// knowing about a release must not read as a broken dashboard.
	if r.URL.Query().Get("soon") == "1" {
		_ = s.d.Update.CheckSoon(r.Context())
	} else {
		_ = s.d.Update.Check(r.Context(), true)
	}
	writeJSON(w, http.StatusOK, s.d.Update.Status(true, s.d.Version))
}

// handleUpdateBusy is GET /v1/update/busy: how many sessions are working now
// (mid-turn, subagents still running, or waiting on a permission prompt), the
// same count the keep-awake hold uses. The desktop app set to update
// automatically installs only while this is 0. A read of the local database:
// no network I/O, and nothing about the sessions but the count.
func (s *Server) handleUpdateBusy(w http.ResponseWriter, r *http.Request) {
	if s.d.UpdateBusy == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("not available"))
		return
	}
	n, err := s.d.UpdateBusy(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"working": n})
}

// handleGetSettings returns the user-stated settings. Absent settings are not
// an error — they mean "not stated", and the UI simply omits the comparison.
func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	if s.d.Settings == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("settings are not available"))
		return
	}
	st := s.d.Settings.Get()
	if s.fromPairedDevice(r) {
		// A paired device reads figures; it does not get the stored key
		// (kept for the team licence, ADR-022 amended 2026-11-27).
		st.LicenseKey = ""
	}
	writeJSON(w, http.StatusOK, st)
}

// handlePutSettings stores the user's stated billing. It validates rather than
// coercing: a plan kind we do not understand, or a negative price, is rejected
// so a typo cannot silently produce a wrong headline number.
func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	if s.d.Settings == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("settings are not available"))
		return
	}
	// Decoded into pointers so an absent field can be told from one the caller
	// deliberately cleared. Without that, `PUT {}` decoded to the zero Settings
	// and wiped everything: a stated plan silently reverted to "not stated" and
	// the release-check opt-in switched itself off, both answering 200. A
	// client sending a partial body — or a retry that lost fields — should
	// change what it named and nothing else.
	var patch struct {
		UpdateChecks    *bool    `json:"update_checks"`
		Memory          *bool    `json:"memory"`
		MemoryHoldout   *int     `json:"memory_holdout_pct"`
		MemoryRecall    *bool    `json:"memory_recall"`
		PlanKind        *string  `json:"plan_kind"`
		PlanLabel       *string  `json:"plan_label"`
		PlanUSDPerMonth *float64 `json:"plan_usd_per_month"`
		LicenseKey      *string  `json:"license_key"`
		CapUSDPerDay    *float64 `json:"cap_usd_per_day"`
		WindowStopPct   *int     `json:"window_stop_pct"`
		BrowseRoot      *string  `json:"browse_root"`
		DefaultFolder   *string  `json:"default_folder"`
		Terminal        *string  `json:"terminal"`
		Editor          *string  `json:"editor"`
		SpawnMode       *string  `json:"spawn_permission_mode"`
		KeepAwake       *string  `json:"keep_awake"`
		WorktreeCleanup *string  `json:"worktree_cleanup"`
		EndIdleAfter    *string  `json:"end_idle_after"`
		StatuslineMode  *string  `json:"statusline_mode"`
		StatuslineApply bool     `json:"statusline_apply"`
		// The whole list, replaced; absent or null leaves it as it is.
		QuickReplies *[]config.QuickReply `json:"quick_replies"`
		AppUpdate    *string              `json:"app_update"`
		// The bot token goes in and never comes back out. An empty string is a
		// deliberate clear, which is why it is a pointer like everything else.
		ReportBotToken *string   `json:"report_bot_token"`
		ReportChatID   *string   `json:"report_chat_id"`
		GeminiAPIKey   *string   `json:"gemini_api_key"`
		DeepSeekAPIKey *string   `json:"deepseek_api_key"`
		KimiAPIKey     *string   `json:"kimi_api_key"`
		OpenRouterKey  *string   `json:"openrouter_api_key"`
		LimitAction    *string   `json:"limit_action"`
		LimitFallbacks *[]string `json:"limit_fallbacks"`
		LimitReturn    *bool     `json:"limit_return_after_reset"`
		ResumeAPIError *bool     `json:"resume_after_api_error"`
		Neighbours     *bool     `json:"neighbours"`
		OtherAppsOff   *[]string `json:"other_apps_off"`
		AlertApproval  *bool     `json:"alert_approval"`
		AlertFinished  *bool     `json:"alert_finished"`
		AlertReply     *bool     `json:"alert_reply"`
		AlertDone      *bool     `json:"alert_done"`
		TelegramChat   *bool     `json:"telegram_chat"`
		TelegramCode   *bool     `json:"telegram_code"`
		MorningSummary *bool     `json:"morning_summary"`
		MorningAt      *string   `json:"morning_summary_at"`
		CompressTools  *bool     `json:"compress_tool_output"`
		CarrySignIns   *bool     `json:"carry_sign_ins"`
		BrainShare     *bool     `json:"brain_share"`
		NotifyApproval *bool     `json:"notify_approval"`
		NotifyFinished *bool     `json:"notify_finished"`
		// Merged, not replaced: each named prompt keeps the later time, 0 clears one, and
		// prompts not named keep their answer.
		Prompts map[string]int64 `json:"prompts"`
	}
	// 16 KiB: the quick replies are the largest field, ten of 300 bytes.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&patch); err != nil {
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("parse body: %w", err))
		return
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	in := s.d.Settings.Get()
	if patch.QuickReplies != nil {
		q, err := config.NormalizeQuickReplies(*patch.QuickReplies)
		if err != nil {
			s.failCode(w, http.StatusBadRequest, err)
			return
		}
		in.QuickReplies = q
	}
	if patch.UpdateChecks != nil {
		in.UpdateChecks = *patch.UpdateChecks
	}
	if patch.Memory != nil {
		in.Memory = *patch.Memory
	}
	if patch.MemoryRecall != nil {
		in.MemoryRecall = *patch.MemoryRecall
	}
	if patch.MemoryHoldout != nil {
		// At most half: past that the handoff is mostly off, and the few
		// sessions still getting it would take weeks to say anything.
		if v := *patch.MemoryHoldout; v < 0 || v > 50 {
			s.failCode(w, http.StatusBadRequest, errors.New("memory_holdout_pct must be between 0 and 50"))
			return
		}
		in.MemoryHoldoutPct = *patch.MemoryHoldout
	}
	if patch.PlanKind != nil {
		in.PlanKind = *patch.PlanKind
	}
	if patch.CapUSDPerDay != nil {
		v := *patch.CapUSDPerDay
		// Validated rather than coerced, like every other field here: this
		// number stops work, so a negative or non-finite one is a 400 and not
		// a silently clamped zero that quietly disables the cap.
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			s.failCode(w, http.StatusBadRequest, errors.New("cap_usd_per_day must be zero (off) or a positive number of dollars"))
			return
		}
		in.CapUSDPerDay = v
	}
	if patch.WindowStopPct != nil {
		// Off, or a share between half and just under full: below half the
		// stop fires on an ordinary morning, and at 100% Claude Code has
		// already stopped by itself.
		v := *patch.WindowStopPct
		if v != 0 && (v < capguard.MinWindowPct || v > capguard.MaxWindowPct) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("window_stop_pct must be 0 (off) or between %d and %d", capguard.MinWindowPct, capguard.MaxWindowPct))
			return
		}
		in.WindowStopPct = v
	}
	if patch.BrowseRoot != nil {
		in.BrowseRoot = *patch.BrowseRoot
	}
	if patch.DefaultFolder != nil {
		// A path, never a command: absolute or ~-led, one line, no NUL.
		v := strings.TrimSpace(*patch.DefaultFolder)
		if v != "" && !validDefaultFolder(v) {
			s.failCode(w, http.StatusBadRequest, errors.New("default_folder must be empty, an absolute path or one starting with ~"))
			return
		}
		in.DefaultFolder = v
	}
	if patch.Terminal != nil {
		v := strings.TrimSpace(*patch.Terminal)
		if v != "" && !contains(nativeterm.IDs(runtime.GOOS), v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("terminal must be empty or one of %s", strings.Join(nativeterm.IDs(runtime.GOOS), ", ")))
			return
		}
		in.Terminal = v
	}
	if patch.Editor != nil {
		v := strings.TrimSpace(*patch.Editor)
		if v != "" && !contains(editor.IDs(), v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("editor must be empty or one of %s", strings.Join(editor.IDs(), ", ")))
			return
		}
		in.Editor = v
	}
	if patch.SpawnMode != nil {
		// Validated, not passed through: a word Claude Code does not accept
		// would stop every new session from starting.
		v := strings.TrimSpace(*patch.SpawnMode)
		if v != "" && !agents.IsPermissionMode(v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("spawn_permission_mode must be empty or one of %s", strings.Join(agents.PermissionModes, ", ")))
			return
		}
		in.SpawnMode = v
	}
	if patch.KeepAwake != nil {
		v := strings.TrimSpace(*patch.KeepAwake)
		if !keepawake.ValidMode(v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("keep_awake must be one of %s", strings.Join(keepawake.Modes, ", ")))
			return
		}
		in.KeepAwake = v
	}
	if patch.WorktreeCleanup != nil {
		v := strings.TrimSpace(*patch.WorktreeCleanup)
		if !projects.ValidCleanupMode(v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("worktree_cleanup must be one of %s", strings.Join(projects.CleanupModes, ", ")))
			return
		}
		in.WorktreeCleanup = v
	}
	if patch.EndIdleAfter != nil {
		v := strings.TrimSpace(*patch.EndIdleAfter)
		if !config.ValidEndIdle(v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("end_idle_after must be one of %s", strings.Join(config.EndIdleModes, ", ")))
			return
		}
		in.EndIdleAfter = v
	}
	if patch.StatuslineMode != nil {
		v := strings.TrimSpace(*patch.StatuslineMode)
		if !config.ValidStatuslineMode(v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("statusline_mode must be one of %s", strings.Join(config.StatuslineModes, ", ")))
			return
		}
		in.StatuslineMode = v
	}
	in.StatuslineApply = patch.StatuslineApply
	if patch.AppUpdate != nil {
		v := strings.TrimSpace(*patch.AppUpdate)
		if !config.ValidAppUpdate(v) {
			s.failCode(w, http.StatusBadRequest, fmt.Errorf("app_update must be one of %s", strings.Join(config.AppUpdateModes, ", ")))
			return
		}
		in.AppUpdate = v
	}
	// Only touched when the caller named it. GET never returns the token, so a
	// UI that reads settings and writes them back always omits it — treating
	// absence as "clear it" would delete the token on the next unrelated save.
	if patch.ReportBotToken != nil {
		in.ReportBotToken = strings.TrimSpace(*patch.ReportBotToken)
	}
	if patch.ReportChatID != nil {
		in.ReportChatID = strings.TrimSpace(*patch.ReportChatID)
	}
	if patch.GeminiAPIKey != nil {
		in.GeminiAPIKey = strings.TrimSpace(*patch.GeminiAPIKey)
	}
	if patch.DeepSeekAPIKey != nil {
		k := strings.TrimSpace(*patch.DeepSeekAPIKey)
		// It becomes one environment variable of a child process: a value
		// with a line break or a NUL in it is not a key and cannot be one.
		if strings.ContainsAny(k, "\r\n\x00") || len(k) > 512 {
			s.failCode(w, http.StatusBadRequest, errors.New("that does not look like a DeepSeek API key"))
			return
		}
		in.DeepSeekAPIKey = k
	}
	if patch.KimiAPIKey != nil {
		k := strings.TrimSpace(*patch.KimiAPIKey)
		if strings.ContainsAny(k, "\r\n\x00") || len(k) > 512 {
			s.failCode(w, http.StatusBadRequest, errors.New("that does not look like a Kimi API key"))
			return
		}
		in.KimiAPIKey = k
	}
	if patch.OpenRouterKey != nil {
		k := strings.TrimSpace(*patch.OpenRouterKey)
		if strings.ContainsAny(k, "\r\n\x00") || len(k) > 512 {
			s.failCode(w, http.StatusBadRequest, errors.New("that does not look like an OpenRouter API key"))
			return
		}
		in.OpenRouterAPIKey = k
	}
	if patch.LimitAction != nil {
		v := *patch.LimitAction
		if v != config.LimitAsk && v != config.LimitAuto && v != config.LimitWait {
			s.failCode(w, http.StatusBadRequest, errors.New(`limit_action is "ask", "auto" or "wait"`))
			return
		}
		in.LimitAction = v
	}
	if patch.LimitFallbacks != nil {
		list, err := cleanLimitFallbacks(*patch.LimitFallbacks)
		if err != nil {
			s.failCode(w, http.StatusBadRequest, err)
			return
		}
		in.LimitFallbacks = list
	}
	if patch.LimitReturn != nil {
		in.LimitReturn = *patch.LimitReturn
	}
	if patch.ResumeAPIError != nil {
		in.ResumeAfterAPIError = *patch.ResumeAPIError
	}
	if patch.Neighbours != nil {
		in.Neighbours = *patch.Neighbours
	}
	if patch.OtherAppsOff != nil {
		// The whole list, replaced; only the ids that have a switch.
		off := []string{}
		for _, id := range *patch.OtherAppsOff {
			if !otherapps.Switchable(id) {
				s.failCode(w, http.StatusBadRequest, fmt.Errorf("other_apps_off: %q has no switch", id))
				return
			}
			if !slices.Contains(off, id) {
				off = append(off, id)
			}
		}
		in.OtherAppsOff = off
	}
	if patch.AlertApproval != nil {
		in.AlertApproval = *patch.AlertApproval
	}
	if patch.AlertFinished != nil {
		in.AlertFinished = *patch.AlertFinished
	}
	if patch.AlertReply != nil {
		in.AlertReply = *patch.AlertReply
	}
	if patch.AlertDone != nil {
		in.AlertDone = *patch.AlertDone
	}
	if patch.TelegramChat != nil {
		in.TelegramChat = *patch.TelegramChat
	}
	if patch.TelegramCode != nil {
		in.TelegramCode = *patch.TelegramCode
	}
	if patch.MorningSummary != nil {
		in.MorningSummary = *patch.MorningSummary
	}
	if patch.CompressTools != nil {
		in.CompressToolOutput = *patch.CompressTools
	}
	if patch.CarrySignIns != nil {
		in.CarrySignIns = *patch.CarrySignIns
	}
	if patch.BrainShare != nil {
		in.BrainShare = *patch.BrainShare
	}
	if patch.MorningAt != nil {
		at := strings.TrimSpace(*patch.MorningAt)
		if _, _, ok := morning.ParseAt(at); !ok {
			s.failCode(w, http.StatusBadRequest, errors.New("morning_summary_at is a time, HH:MM"))
			return
		}
		in.MorningSummaryAt = at
	}
	if patch.NotifyApproval != nil {
		in.NotifyApproval = *patch.NotifyApproval
	}
	if patch.NotifyFinished != nil {
		in.NotifyFinished = *patch.NotifyFinished
	}
	if patch.Prompts != nil {
		merged, err := mergePrompts(in.Prompts, patch.Prompts)
		if err != nil {
			s.failCode(w, http.StatusBadRequest, err)
			return
		}
		in.Prompts = merged
	}
	if patch.LicenseKey != nil {
		in.LicenseKey = *patch.LicenseKey
	}
	if patch.PlanLabel != nil {
		in.PlanLabel = *patch.PlanLabel
	}
	if patch.PlanUSDPerMonth != nil {
		in.PlanUSDPerMonth = *patch.PlanUSDPerMonth
	}
	switch in.PlanKind {
	case "", "flat", "metered":
	default:
		s.failCode(w, http.StatusBadRequest, fmt.Errorf("unknown plan_kind %q (want \"flat\", \"metered\", or empty)", in.PlanKind))
		return
	}
	if in.PlanUSDPerMonth < 0 || math.IsNaN(in.PlanUSDPerMonth) || math.IsInf(in.PlanUSDPerMonth, 0) {
		s.failCode(w, http.StatusBadRequest, errors.New("plan_usd_per_month must be a non-negative number"))
		return
	}
	if len(in.PlanLabel) > 64 {
		in.PlanLabel = in.PlanLabel[:64]
	}
	if err := s.d.Settings.Set(in); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.d.Settings.Get())
}

// maxPrompts bounds the prompts map: a config file that any page can grow
// without limit is a bug. It was 64 until 2026-12-16, below the dashboard's
// own ids (the offer survey alone has 43, lib/prompts.ts) plus those of cards
// since removed, which are never pruned. A map that reached it refused every
// later answer, so *Later* on a strip held only in that window's storage and
// the strip came back on the next start.
const maxPrompts = 256

// mergePrompts applies a prompts patch: each named id takes the later of its
// stored time and the new one, 0 removes it. Ids are short lower-case words with dashes; anything else is
// refused rather than stored.
func mergePrompts(cur, patch map[string]int64) (map[string]int64, error) {
	out := make(map[string]int64, len(cur)+len(patch))
	for k, v := range cur {
		out[k] = v
	}
	for k, v := range patch {
		if !promptID(k) {
			return nil, fmt.Errorf("prompts: %q is not a prompt id (a-z, 0-9 and dashes, at most 40)", k)
		}
		if v < 0 {
			return nil, fmt.Errorf("prompts: %q must be a time in Unix ms, or 0 to clear", k)
		}
		if v == 0 {
			delete(out, k)
			continue
		}
		// The later answer wins: a screen that read settings a while ago and
		// writes them back must not undo a dismissal made since.
		if v > out[k] {
			out[k] = v
		}
	}
	if len(out) > maxPrompts {
		return nil, fmt.Errorf("prompts: at most %d", maxPrompts)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func promptID(k string) bool {
	if k == "" || len(k) > 40 {
		return false
	}
	for _, r := range k {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// sparkSpec maps a range label to the bucket grid the Projects sparkline draws.
//
// The grid is derived from the SAME calendar-aligned start rangeFrom returns, so
// a column is a real local day (or hour) rather than a rolling 24h window offset
// from whenever the page happened to load. "today" is hourly because 24 columns
// of a day is the only division that shows *when* in the day the work happened;
// the multi-day ranges are daily for the same reason.
//
// "all" gets no sparkline: its start is the first event ever captured, so a
// fixed bucket count would make one column mean a different span on every
// machine — and a picture whose x-axis nobody can state is decoration, not data.
func (s *Server) sparkSpec(label string, from int64) store.SparkSpec {
	const hourMs = int64(time.Hour / time.Millisecond)
	dayMs := 24 * hourMs
	switch label {
	case "today":
		return store.SparkSpec{Buckets: 24, WidthMs: hourMs, FromMs: from}
	case "7d":
		return store.SparkSpec{Buckets: 7, WidthMs: dayMs, FromMs: from}
	case "30d":
		return store.SparkSpec{Buckets: 30, WidthMs: dayMs, FromMs: from}
	}
	// A "<n>d" range the user typed gets daily columns too, capped so the
	// payload stays bounded on a polled endpoint.
	if n, ok := parseDays(label); ok && n <= 90 {
		return store.SparkSpec{Buckets: n, WidthMs: dayMs, FromMs: from}
	}
	return store.SparkSpec{}
}

// summarySavings is a range's cache savings, each model's cache weighed at
// its own rates (cost.SavingsFor) from the summary's model mix.
func summarySavings(t *cost.Table, sum store.Summary) cost.Savings {
	uses := make([]cost.CacheUse, 0, len(sum.Models))
	for _, m := range sum.Models {
		uses = append(uses, cost.CacheUse{Model: m.Model, CacheRead: m.CacheRead, CacheWrite: m.CacheWrite})
	}
	return t.SavingsFor(sum.TokensIn, sum.CacheRead, sum.CacheWrite, uses)
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	from, label := s.rangeFrom(r.URL.Query().Get("range"))
	// An unknown agent is rejected rather than silently ignored: returning
	// everything under a heading that says "opencode" is worse than an error.
	agent, err := agentFilter(r.URL.Query().Get("agent"))
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	across, ok := s.machinesAll(w, r)
	if !ok {
		return
	}
	sum, err := s.rangeSummary(ctx, from, label, agent)
	if err != nil {
		s.fail(w, err)
		return
	}
	sum.Range = label
	if sum.Models == nil {
		sum.Models = []store.ModelShare{}
	}
	// The rows are shared with the summary cache (rangeSummary), so links go
	// on a copy: writing them in place would race other readers of the entry.
	sum.Projects = append([]store.ProjectShare{}, sum.Projects...)
	s.linkProjects(ctx, sum.Projects)
	resp := SummaryResponse{Summary: sum, Savings: summarySavings(s.d.Table, sum)}
	if s.d.Table != nil {
		resp.Pricing = s.d.Table.Version
	}
	// Burn over the last 10 minutes — through the same agent filter as the
	// figures beside it. It sits in one grid row with "cost today", so an
	// unfiltered burn under a heading that says "opencode" is the mistake the
	// comment above rejects, made one tile to the right.
	const win = 10 * time.Minute
	// Four figures, so one covering range scan (store.RecentSpend), not a
	// whole summary: this runs on every request, uncached.
	recent, err := store.RecentSpend(ctx, s.d.Store.DB(), s.d.Now().Add(-win).UnixMilli(), agent)
	if err == nil {
		// Divide by the time actually covered, not by the window's width.
		//
		// A daemon three minutes old has three minutes of history and was
		// dividing it by ten, so a rate read a third of the truth with nothing
		// saying the window was still filling. The spark on the same screen
		// already refuses to extrapolate its last bucket for exactly this
		// reason; this is the same rule, applied to the tile beside it.
		covered, filling := win, false
		if up := s.d.Now().Sub(s.d.Started); !s.d.Started.IsZero() && up < win {
			covered, filling = up, true
		}
		if covered < time.Second {
			covered = time.Second // a daemon that just started divides by nothing
		}
		resp.Burn = Burn{WindowMin: int(win / time.Minute), Turns: recent.Turns, Filling: filling,
			USDPerHour: recent.CostUSD / covered.Hours(),
			TokPerMin:  float64(recent.TokensIn+recent.TokensOut+recent.CacheRead+recent.CacheWrite) / covered.Minutes()}
	}
	if n, err := store.CountThrottles(ctx, s.d.Store.DB(), from, agent); err == nil {
		resp.Throttles = n
	}
	// Live rate-limit windows (not range-scoped — this is current state).
	resp.RateLimits = s.rateLimits(ctx)
	resp.CodexRateLimits = s.codexRateLimits(ctx)
	resp.Usual = s.usualFor(ctx, agent)
	if across {
		rng := r.URL.Query().Get("range")
		if rng == "" {
			rng = label
		}
		resp.Machines, resp.All = s.costAcross(ctx, rng, r.URL.Query().Get("agent"), &resp)
	}
	writeJSON(w, http.StatusOK, resp)
}

// LimitsResponse is GET /v1/stats/limits: the plan windows alone, as the
// summary carries them, for a reader that wants nothing else: the phone
// home's Limits line, which would otherwise pay for the whole summary
// (projects, sparks, models, the usual) to show two percentages.
type LimitsResponse struct {
	RateLimits      *RateLimits `json:"rate_limits,omitempty"`
	CodexRateLimits *RateLimits `json:"codex_rate_limits,omitempty"`
}

// handlePlanShare serves the rates behind the plan figures: every sign-in's
// plan factor and weekly share per API dollar, computed in one place
// (internal/planshare) so every screen prices a cost the same way.
func (s *Server) handlePlanShare(w http.ResponseWriter, r *http.Request) {
	if s.d.PlanShare == nil {
		http.Error(w, "plan figures unavailable", http.StatusNotImplemented)
		return
	}
	resp, err := s.d.PlanShare(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleLimits serves the plan windows: the same reads as the summary's
// rate_limits and codex_rate_limits (the latest rows and the kept pace),
// nothing range- or agent-scoped.
func (s *Server) handleLimits(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	writeJSON(w, http.StatusOK, LimitsResponse{RateLimits: s.rateLimits(ctx), CodexRateLimits: s.codexRateLimits(ctx)})
}

// Warm computes the whole-history answers the dashboard asks for first — the
// lifetime strip's /v1/history?range=all, the 7d, 30d and all-time
// summaries the Cost screen and the share dialog open with, and the Now
// screen's all-time glance — so the first screen after a start finds them
// cached instead of paying for the scans.
//
// It does not warm the share dialog's 30-day and all-time Weeks any more.
// Those read the payload of every Bash, Edit and Write result in the window
// — on the owner's 2.2 GB database the slow-query log named them as the
// startup's biggest reads, seconds of a gigabyte-scale scan (2026-10-13) —
// on every start, for a dialog most starts never open. The dialog pays for
// it once, when it is opened.
// Run in the background; it returns when they are done or ctx ends. Errors are
// dropped: a key that failed to warm is simply computed on first request, as
// it would have been without this.
func (s *Server) Warm(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	// The Now screen's At a glance asks for all time on every open, and
	// counting it reads every assistant turn's index entry and each session's
	// first turn: 2.2–3.0 s on a cold copy of the owner's 2.4 GB database
	// (2026-11-24). It reads none of the parts the history below builds, so
	// it runs beside them rather than after, and the first ask finds it done
	// or joins it.
	glanceDone := make(chan struct{})
	go func() {
		defer close(glanceDone)
		_, _ = s.glanceAnswer(ctx, 0, "all")
	}()
	defer func() { <-glanceDone }()
	from, label := s.rangeFrom("all")
	_, _ = s.histFor(from).get(ctx, label+"|"+strconv.FormatInt(from, 10), func() (any, error) {
		return s.historyAnswer(ctx, from, label)
	})
	for _, rng := range []string{"7d", "30d", "all"} {
		if ctx.Err() != nil {
			return
		}
		from, label := s.rangeFrom(rng)
		_, _ = s.rangeSummary(ctx, from, label, "")
	}
	_ = s.usualFor(ctx, "")
	_, _ = s.trendsFor(ctx, "")
}

// usualFor is the 30-day baseline through the agent filter, from its own
// cache: one grouped scan of the priced turns (store.UsualSince), at most
// every usualTTL and then in the background. An error leaves it out; the
// cockpit then shows no comparison, which is what it shows a new user.
func (s *Server) usualFor(ctx context.Context, agent store.AgentFilter) *store.Usual {
	v, err := s.usual.get(ctx, "usual|"+string(agent), func() (any, error) {
		from := s.d.Now().Add(-store.UsualDays * 24 * time.Hour).UnixMilli()
		return store.UsualSince(context.WithoutCancel(ctx), s.d.Store.DB(), from, agent)
	})
	if err != nil {
		return nil
	}
	u, _ := v.(*store.Usual)
	return u
}

// handleTrends answers the Now screen's Today trends: each of the previous
// 14 days cut at this time of day, today so far, and the typical burn
// (store.TrendsAt), through ?agent=. Cached per agent and local day for
// trendsTTL (0.28s a count on the owner's 1.6 GB copy): the past days cannot
// move, a cut five minutes behind shifts them by one bucket of the scan's grain,
// and the client draws today's point from the live summary.
func (s *Server) handleTrends(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	agent, err := agentFilter(r.URL.Query().Get("agent"))
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	v, err := s.trendsFor(ctx, agent)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// trendsFor is the Today trends through the agent filter, from their cache;
// Warm counts the unfiltered one at start, so the first screen does not.
func (s *Server) trendsFor(ctx context.Context, agent store.AgentFilter) (any, error) {
	from, _ := s.rangeFrom("today")
	return s.trends.get(ctx, "trends|"+strconv.FormatInt(from, 10)+"|"+string(agent), func() (any, error) {
		return store.TrendsAt(context.WithoutCancel(ctx), s.d.Store.DB(), s.d.Now(), agent)
	})
}

// rangeSummary is the aggregate behind /v1/stats/summary for one range.
//
// Today's is the figure people watch move, so it is never served stale: it is
// counted again once it is two seconds old and something was written since
// (~40ms, but fifteen asks a minute with the dashboard open) — from kept parts
// that may themselves be up to 15 s behind (store.partsThrottle), an answer
// then marked behind and counted again past its TTL. Every wider range goes through the answer cache, because
// a 7d, 30d or all-time summary scans that much more of the events table —
// ~1s for all time on the owner's 1 GB database — for figures that a few
// seconds cannot visibly change. The returned Summary is a copy; its slices
// are shared with the cache and must not be written to.
func (s *Server) rangeSummary(ctx context.Context, from int64, label string, agent store.AgentFilter) (store.Summary, error) {
	spark := s.sparkSpec(label, from)
	compute := func(c context.Context) (store.Summary, error) {
		// The figures and their split by sign-in (the plan figures'), both
		// from the range's kept per-session parts: only the sessions whose
		// events moved since the last answer are read.
		sum, parts, err := s.parts.Summary(c, s.d.Store.DB(), from, spark, agent)
		if err != nil {
			return sum, err
		}
		sum.CostParts = parts
		return sum, nil
	}
	cache := s.summ
	if label == "today" {
		cache = s.today
	}
	key := "summary|" + label + "|" + strconv.FormatInt(from, 10) + "|" + string(agent)
	v, err := cache.get(ctx, key, func() (any, error) {
		c, lag := store.NoteLag(context.WithoutCancel(ctx))
		sum, err := compute(c)
		return lagged(sum, lag), err
	})
	if err != nil {
		return store.Summary{}, err
	}
	return v.(store.Summary), nil
}

// linkProjects gives each Projects row its repository's web address and the
// latest pull request any session in it opened. Both are local reads: the
// remote from git (cached per directory), the PR from session_prs.
func (s *Server) linkProjects(ctx context.Context, rows []store.ProjectShare) {
	latest, _ := store.LatestPRByDir(ctx, s.d.Store.DB())
	// Directories are looked up side by side: a first, uncached answer is a
	// few git processes per row, and a panel of rows in sequence was most of
	// the summary's first response.
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range rows {
		if rows[i].Dir == "" {
			continue
		}
		if pr, ok := latest[rows[i].Dir]; ok {
			rows[i].LastPR = &pr
		}
		// No git in a folder macOS guards: opening the dashboard must not ask
		// for Documents or Downloads. The row keeps its cost, without a link.
		if protectedDir(rows[i].Dir) {
			continue
		}
		wg.Add(1)
		go func(row *store.ProjectShare) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if r, ok := s.repos.get(ctx, row.Dir); ok {
				row.RepoURL = r.URL
			}
		}(&rows[i])
	}
	wg.Wait()
}

// codexRateLimits is Codex's latest observed windows, or nil. No forecast:
// the figure comes from a transcript, not a live feed, so there is no slope
// measured over the current window to project from.
func (s *Server) codexRateLimits(ctx context.Context) *RateLimits {
	snaps, err := store.RateLimitsWithPrefix(ctx, s.d.Store.DB(), store.CodexRateLimitPrefix)
	if err != nil || len(snaps) == 0 {
		return nil
	}
	var out RateLimits
	for _, snap := range snaps {
		rw := &RateWindow{UsedPercentage: snap.UsedPercentage, ResetsAt: snap.ResetsAt, ObservedAt: snap.Ts}
		switch snap.Window {
		case "five_hour":
			out.FiveHour = rw
		case "seven_day":
			out.SevenDay = rw
		}
	}
	if out.FiveHour == nil && out.SevenDay == nil {
		return nil
	}
	return &out
}

// rateLimits builds the current plan-limit window state from the latest snapshots,
// attaching an honest "at current pace" forecast only when the measured slope
// supports it. Returns nil when no windows are known (non-Pro/Max, or no data yet).
func (s *Server) rateLimits(ctx context.Context) *RateLimits {
	q := s.d.Store.DB()
	var out RateLimits
	any := false
	week, weekOK, _ := store.LatestRateLimit(ctx, q, "seven_day")
	for _, window := range []string{"five_hour", "seven_day"} {
		snap, ok, err := store.LatestRateLimit(ctx, q, window)
		if err != nil || !ok {
			continue
		}
		if window == "five_hour" && weekOK && FiveHourEnded(snap, week, s.d.Now().UnixMilli()) {
			continue
		}
		rw := &RateWindow{UsedPercentage: snap.UsedPercentage, ResetsAt: snap.ResetsAt}
		rw.Forecast, rw.LimitAt = s.paceForecast(ctx, window, snap)
		if window == "five_hour" {
			out.FiveHour = rw
		} else {
			out.SevenDay = rw
		}
		any = true
	}
	if !any {
		return nil
	}
	return &out
}

// FiveHourEnded reports that a stored five-hour window no longer exists: its
// reset has passed and Claude Code has reported the weekly window since
// without one. That is a verified Ultra account, which has no five-hour limit
// (the help centre's "What is the Ultra plan?", read 2026-11-03) — an account
// moved up from Max 20× would otherwise show its last five-hour reading as
// stale forever. Both windows of one status line share a timestamp, so a
// weekly reading newer than the five-hour one came without it.
func FiveHourEnded(five, week store.RateLimitSnapshot, nowMs int64) bool {
	return week.Ts > five.Ts && five.ResetsAt*1000 <= nowMs
}

// paceForecast returns "~Nh to limit at current pace", and when that is (unix
// ms), only when the observed usage slope is rising and exhaustion is projected
// before the window resets; otherwise "" and 0 (show only the measured fact).
// No invented numbers: every input is measured and the projection is
// explicitly pace-conditional.
func (s *Server) paceForecast(ctx context.Context, window string, snap store.RateLimitSnapshot) (string, int64) {
	if snap.UsedPercentage >= 100 {
		return "", 0
	}
	pctPerHour, ok, err := s.pace.get(ctx, s.d.Store.DB(), window, snap.ResetsAt)
	if err != nil || !ok || pctPerHour <= 0 {
		return "", 0
	}
	hoursToLimit := (100 - snap.UsedPercentage) / pctPerHour
	// Only forecast if the limit would be hit before the window resets. Use the
	// daemon's injectable clock (like the rest of the API) so the forecast is
	// consistent and deterministic in tests, not tied to raw wall-clock.
	resetIn := time.Unix(snap.ResetsAt, 0).Sub(s.d.Now())
	if resetIn <= 0 || hoursToLimit >= resetIn.Hours() {
		return "", 0 // resets before the limit at current pace — no warning
	}
	at := s.d.Now().Add(time.Duration(hoursToLimit * float64(time.Hour))).UnixMilli()
	if hoursToLimit < 1 {
		return fmt.Sprintf("~%dm to limit at current pace", int(hoursToLimit*60)), at
	}
	return fmt.Sprintf("~%.1fh to limit at current pace", hoursToLimit), at
}

// maxDailyDays bounds the daily query: ten years is far past any real history
// and keeps one request from scanning an unbounded range.
const maxDailyDays = 3650

func (s *Server) handleDaily(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	switch {
	case days <= 0:
		days = 30 // unset or nonsense: the dashboard's own window
	case days > maxDailyDays:
		// Clamp to the ceiling rather than falling back to the default. Asking
		// for 5000 days and silently receiving 30 returns a total that is
		// simply wrong — a caller summing the result gets a fraction of the
		// real spend with nothing to say it was truncated.
		days = maxDailyDays
	}
	from := s.d.Now().AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	rows, err := store.Daily(r.Context(), s.d.Store.DB(), from)
	if err != nil {
		s.fail(w, err)
		return
	}
	if rows == nil {
		rows = []store.DailyStat{}
	}
	writeJSON(w, http.StatusOK, rows)
}

// HistoryResponse is /v1/history.
type HistoryResponse struct {
	Range   string              `json:"range"`
	Totals  store.HistoryTotals `json:"totals"`
	Tools   []store.ToolCount   `json:"tools"`
	Daily   []store.DailyStat   `json:"daily"`
	Savings cost.Savings        `json:"savings"`
	Summary store.Summary       `json:"summary"`
	// Tax is what this range paid to re-send its own context: every turn
	// re-reads the whole conversation before it does anything. Absent when
	// there is no pricing table to charge it at, rather than zero -- a zero
	// tax reads as "this workload had none", which no workload does.
	Tax *contexttax.Lifetime `json:"tax,omitempty"`
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	from, label := s.rangeFrom(r.URL.Query().Get("range"))
	// Keyed by the resolved range rather than the raw query string, so
	// "?range=" and "?range=today" — the same question spelled two ways —
	// share one answer; and by its start, so "today" is a new key at midnight.
	key := label + "|" + strconv.FormatInt(from, 10)
	v, err := s.histFor(from).get(r.Context(), key, func() (any, error) {
		return s.historyAnswer(context.WithoutCancel(r.Context()), from, label)
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// histFor is the cache a history starting at from is kept in: today's in
// hist, anything reaching further back in histWide.
func (s *Server) histFor(from int64) *answerCache {
	if today, _ := s.rangeFrom("today"); from < today {
		return s.histWide
	}
	return s.hist
}

// historyAnswer is buildHistory for the history caches: marked behind when
// the range's kept parts were (store.NoteLag), so it is not renewed as
// current on an unchanged version.
func (s *Server) historyAnswer(ctx context.Context, from int64, label string) (any, error) {
	c, lag := store.NoteLag(ctx)
	h, err := s.buildHistory(c, from, label)
	return lagged(h, lag), err
}

// buildHistory computes one history response. Split out of the handler so the
// cache above has something to call, and so the queries are testable without
// an HTTP round trip.
func (s *Server) buildHistory(ctx context.Context, from int64, label string) (HistoryResponse, error) {
	q := s.d.Store.DB()
	// The summary and the tool counts come from the range's kept parts, as
	// the summary endpoint's do (store.PartsCache): an all-time history asked
	// again reads only the sessions that moved, not every event ever.
	sum, _, err := s.parts.Summary(ctx, q, from, store.SparkSpec{}, "")
	if err != nil {
		return HistoryResponse{}, err
	}
	// The totals reuse the summary's per-kind, unpriced and background scans
	// rather than making them again (store.HistoryFrom).
	tot, err := store.HistoryFrom(ctx, q, from, sum)
	if err != nil {
		return HistoryResponse{}, err
	}
	tools, err := s.parts.Tools(ctx, q, from, 40)
	if err != nil {
		return HistoryResponse{}, err
	}
	if sum.Models == nil {
		sum.Models = []store.ModelShare{}
	}
	if sum.Projects == nil {
		sum.Projects = []store.ProjectShare{}
	}
	fromDay := time.UnixMilli(from).In(s.d.Now().Location()).Format("2006-01-02")
	if from == 0 {
		fromDay = "0000-00-00"
	}
	daily, err := store.Daily(ctx, q, fromDay)
	if err != nil {
		return HistoryResponse{}, err
	}
	if tools == nil {
		tools = []store.ToolCount{}
	}
	if daily == nil {
		daily = []store.DailyStat{}
	}
	resp := HistoryResponse{Range: label, Totals: tot, Tools: tools, Daily: daily, Summary: sum, Savings: summarySavings(s.d.Table, sum)}
	if s.d.Table != nil {
		models := make([]contexttax.ModelTax, 0, len(sum.Models))
		for _, m := range sum.Models {
			models = append(models, contexttax.ModelTax{Model: m.Model, CacheRead: m.CacheRead, CostUSD: m.CostUSD})
		}
		lt := contexttax.Sum(models, s.d.Table)
		resp.Tax = &lt
	}
	return resp, nil
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	var st any = map[string]any{"version": s.d.Version}
	if s.d.Status != nil {
		st = s.d.Status(r.Context())
	}
	writeJSON(w, http.StatusOK, st)
}

// handleStorage reports what Caprock keeps on disk. The answer is assembled
// from a cache the daemon refreshes in the background, so polling it is cheap.
func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	if s.d.Storage == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("storage report not available"))
		return
	}
	writeJSON(w, http.StatusOK, s.d.Storage(r.Context()))
}

// handleStoragePack reports the compression job and the pack, for the
// sidebar's indicator to poll (03-contracts.md § Storage).
func (s *Server) handleStoragePack(w http.ResponseWriter, r *http.Request) {
	if s.d.StoragePack == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("pack not available"))
		return
	}
	writeJSON(w, http.StatusOK, s.d.StoragePack(r.Context()))
}

// handleStartPack starts the pack the user asked for and answers at once
// with the report; the pack runs on in the daemon.
func (s *Server) handleStartPack(w http.ResponseWriter, r *http.Request) {
	if s.d.StartPack == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("pack not available"))
		return
	}
	rep, code, err := s.d.StartPack(r.Context())
	if err != nil {
		s.failCode(w, code, err)
		return
	}
	writeJSON(w, http.StatusAccepted, rep)
}

func (s *Server) handlePremium(w http.ResponseWriter, _ *http.Request) {
	// The licence state alone. Caprock sells nothing to one person since
	// 2026-11-27 (ADR-022, amended), so the old personal prices are gone; the
	// licence code stays for the team tier.
	type resp struct {
		License license.State `json:"license"`
	}
	key := ""
	if s.d.Settings != nil {
		key = s.d.Settings.Get().LicenseKey
	}
	writeJSON(w, http.StatusOK, resp{License: license.Parse(key, s.d.Now())})
}

func (s *Server) handlePricing(w http.ResponseWriter, _ *http.Request) {
	if s.d.Table == nil {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	writeJSON(w, http.StatusOK, s.d.Table)
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if s.d.Token == "" || r.Header.Get("Authorization") != "Bearer "+s.d.Token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "shutting down"})
	if s.d.Shutdown != nil {
		go s.d.Shutdown()
	}
}

// handleStatusline records the rate-limit windows the `caprock statusline` command
// forwards from Claude Code's status JSON. Bearer-gated, 204 on success. The body
// carries only rate-limit numbers + session id (no prompts, no cwd/repo).
func (s *Server) handleStatusline(w http.ResponseWriter, r *http.Request) {
	if s.d.Token == "" || r.Header.Get("Authorization") != "Bearer "+s.d.Token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body struct {
		SessionID string        `json:"session_id"`
		FiveHour  *rateWindowIn `json:"five_hour"`
		SevenDay  *rateWindowIn `json:"seven_day"`
		ConfigDir string        `json:"config_dir"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	now := s.d.Now().UnixMilli()
	ctx := r.Context()
	// Whose windows these are (ADR-048): a status line run under one of
	// Caprock's subscription directories reports that sign-in's plan, which
	// must not overwrite the Default one's. The directory says so directly;
	// a session Caprock started on a subscription says so too.
	sub := subs.OfDir(s.d.DataDir, body.ConfigDir)
	if sub == "" && body.ConfigDir == "" && body.SessionID != "" {
		if sess, err := store.GetSession(ctx, s.d.Store.DB(), body.SessionID); err == nil {
			sub = sess.Subscription
		}
	}
	prefix := ""
	if sub != "" {
		prefix = subs.LimitPrefix(sub)
	}
	// Validate before storing. These values are relayed from Claude Code and
	// were taken on trust, which is how a five-hour window came to claim it
	// resets in 2030 — a figure the dashboard then presented as a fact.
	record := func(window string, w *rateWindowIn) {
		if w == nil || !plausibleRateWindow(*w, now) {
			return
		}
		if err := store.RecordRateLimit(ctx, s.d.Store.DB(), store.RateLimitSnapshot{
			Window: prefix + window, Ts: now, UsedPercentage: w.UsedPercentage, ResetsAt: w.ResetsAt}, body.SessionID); err != nil {
			s.d.Log.Debug("record rate limit", "component", "api", "window", window, "err", err)
		}
	}
	record("five_hour", body.FiveHour)
	record("seven_day", body.SevenDay)
	// The plan-window stop watches the Default sign-in's windows only.
	if s.d.RateLimitsRecorded != nil && prefix == "" && (body.FiveHour != nil || body.SevenDay != nil) {
		// Detached: pausing sessions must not be cancelled because the status
		// line's 300 ms budget ran out first.
		go s.d.RateLimitsRecorded(context.WithoutCancel(ctx))
	}
	w.WriteHeader(http.StatusNoContent)
}

// StatuslineStats is GET /v1/statusline/{id} — the figures the status line puts
// on screen, and nothing else.
//
// The session detail endpoint already carries these, but it also loads sixty
// events, a hundred file paths, narration and a pricing lookup to do it. This
// runs on every assistant message, ahead of a line the user is waiting for, so
// it is deliberately one indexed row and no derived work.
type StatuslineStats struct {
	Turns     int64 `json:"turns"`
	ToolCalls int64 `json:"tool_calls"`
	TokensIn  int64 `json:"tokens_in"`
	TokensOut int64 `json:"tokens_out"`
	// CacheRead and CacheWrite are returned raw rather than as a hit rate:
	// what counts as the denominator is a presentation choice, and the caller
	// that renders it should make it.
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

func (s *Server) handleStatuslineStats(w http.ResponseWriter, r *http.Request) {
	if s.d.Token == "" || r.Header.Get("Authorization") != "Bearer "+s.d.Token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	st, err := store.GetStats(r.Context(), s.d.Store.DB(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	// An unknown session is zeros, not a 404: the first call of a session races
	// the first turn being recorded, and the caller renders "no numbers yet"
	// identically either way.
	writeJSON(w, http.StatusOK, StatuslineStats{
		Turns: st.Turns, ToolCalls: st.ToolCalls,
		TokensIn: st.TokensIn, TokensOut: st.TokensOut,
		CacheRead: st.CacheRead, CacheWrite: st.CacheWrite,
	})
}

// rateWindowIn is one plan-limit window as relayed by `caprock statusline`.
type rateWindowIn struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
}

// plausibleRateWindow rejects a sample that cannot describe a real window: a
// percentage outside 0-100, or a reset more than eight days out (the longest
// window Anthropic publishes is seven days). A reset already in the past is
// kept — it is a legitimately stale sample, and the UI labels it as such.
func plausibleRateWindow(w rateWindowIn, now int64) bool {
	if w.UsedPercentage < 0 || w.UsedPercentage > 100 {
		return false
	}
	if w.ResetsAt != 0 {
		const maxAhead = 8 * 24 * 3600 // seconds
		if w.ResetsAt*1000 > now+maxAhead*1000 {
			return false
		}
	}
	return true
}

// --- Phase 2: tasks ---

func (s *Server) requireTasks(w http.ResponseWriter) bool {
	if s.d.Tasks == nil || !s.d.Tasks.Enabled() {
		// "Phase 2" is our internal build order and means nothing to a user;
		// the detail says what to do instead. It no longer sends anyone to a
		// terminal first: POST /v1/hive turns the runner on where they are.
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "the task runner is off", "detail": "turn it on from the Tasks screen, or start the daemon with `caprock up --hive <dir>`"})
		return false
	}
	return true
}

// handleEnableHive turns the task runner on over a running daemon: it opens (and
// creates) the queue directory, seeds it, starts the board, and wires the
// orchestrator — no restart. Before this the only way in was a command-line
// flag, so the dashboard could offer a line to copy into a terminal and nothing
// more, which is not a control.
//
// It is deliberately a POST with an explicit body rather than a toggle: enabling
// this is what makes Caprock able to spawn Claude sessions with permission
// prompts skipped, so the caller states the directory and the repository it
// means. Nothing is spawned here — the orchestrator is still a separate,
// explicit start.
func (s *Server) handleEnableHive(w http.ResponseWriter, r *http.Request) {
	if s.d.Tasks == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "the task runner is not available in this build"})
		return
	}
	var req struct {
		Hive string `json:"hive"`
		Repo string `json:"repo"`
	}
	// An empty body is legitimate: it means "use the suggestion /v1/status gave".
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)
	}
	// Opening a hive touches the filesystem and rescans; a client that hangs up
	// must not leave the board half-built.
	out, err := s.d.Tasks.Enable(context.WithoutCancel(r.Context()), strings.TrimSpace(req.Hive), strings.TrimSpace(req.Repo))
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleTaskStarter serves the Tasks templates' prefill. It reads the
// repository's manifests and runs nothing, so it does not need the runner on.
func (s *Server) handleTaskStarter(w http.ResponseWriter, r *http.Request) {
	if s.d.Tasks == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "the task runner is not available in this build"})
		return
	}
	out, err := s.d.Tasks.Starter(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	if !s.requireTasks(w) {
		return
	}
	out, err := s.d.Tasks.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	if !s.requireTasks(w) {
		return
	}
	var req map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	out, err := s.d.Tasks.Create(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	if !s.requireTasks(w) {
		return
	}
	out, err := s.d.Tasks.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.notFoundOrFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	if !s.requireTasks(w) {
		return
	}
	// done_criteria commands run up to five minutes. On the request context a
	// disconnect killed them mid-run and then failed the bookkeeping that
	// follows, stranding the task in `verifying` with an open cost window.
	out, err := s.d.Tasks.Verify(context.WithoutCancel(r.Context()), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleApprove(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.requireTasks(w) {
			return
		}
		if err := s.d.Tasks.Approve(r.Context(), r.PathValue("id"), approve); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) handleStartOrchestrator(w http.ResponseWriter, r *http.Request) {
	if !s.requireTasks(w) {
		return
	}
	// Spawning outlives the request: the PTY is already detached, but the
	// ownership write and the worktree creation were not, so a client
	// disconnect could leave a real claude process running with no owned row
	// recording it — precisely the state rule 7 exists to prevent.
	out, err := s.d.Tasks.StartOrchestrator(context.WithoutCancel(r.Context()))
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleStopOrchestrator is the emergency stop: it kills the orchestrator and
// every worker it spawned in one call. Before it existed the only way to halt an
// unattended fleet was POST /v1/agents/{id}/signal per session, which required
// knowing every session id — no single control stopped the thing.
func (s *Server) handleStopOrchestrator(w http.ResponseWriter, r *http.Request) {
	if !s.requireTasks(w) {
		return
	}
	// Killing must not be abandoned halfway because the client hung up.
	out, err := s.d.Tasks.StopOrchestrator(context.WithoutCancel(r.Context()))
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if !s.requireTasks(w) {
		return
	}
	out, err := s.d.Tasks.Approvals(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- Phase 1: owned sessions ---

func (s *Server) requireAgents(w http.ResponseWriter) bool {
	if s.d.Agents == nil || !s.d.Agents.Available() {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "can't start sessions", "detail": "No coding agent Caprock can start is on your PATH — install Claude Code, Codex, OpenCode or Gemini CLI, or add it. Caprock still watches sessions you start yourself."})
		return false
	}
	return true
}

func (s *Server) handleSpawn(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgents(w) {
		return
	}
	var req map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// The model subagents run on is one of three aliases or absent; it
	// becomes an environment variable of the child, so nothing else passes.
	if v, ok := req["subagent_model"]; ok {
		if m, isStr := v.(string); !isStr || !agents.ValidSubagentModel(m) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "subagent_model is one of " + strings.Join(agents.SubagentModels, ", ") + ", or absent for the session's own model"})
			return
		}
	}
	if msg := effortRefusal(req); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	if msg := endWhenDoneRefusal(req); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	// The session's name, set with the session rather than by a rename after
	// it (`caprock new --name`): a string, made one line as a rename makes it.
	if v, ok := req["name"]; ok {
		n, isStr := v.(string)
		if !isStr {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is a string, or absent"})
			return
		}
		if n = sessionName(n); n == "" {
			delete(req, "name")
		} else {
			req["name"] = n
		}
	}
	// A scheduled job's session: a boolean or absent (§ Second Brain).
	if v, ok := req["automation"]; ok {
		if _, isBool := v.(bool); !isBool {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "automation is true or false"})
			return
		}
	}
	// Open the session as a tab in the computer's app, in the background
	// (§ Open tabs): a boolean or absent, and never handed to the agent.
	openTab := false
	if v, ok := req["open_tab"]; ok {
		b, isBool := v.(bool)
		if !isBool {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "open_tab is true or false"})
			return
		}
		openTab = b
		delete(req, "open_tab")
	}
	// A resume the detail screen would refuse is refused here too, with the
	// same reason: otherwise a stale button opens a terminal that prints "No
	// conversation found" and dies. An id the store has never seen is let
	// through — the store not knowing a session is not evidence it is gone.
	if resume, _ := req["resume"].(string); resume != "" {
		if sess, err := store.GetSession(r.Context(), s.d.Store.DB(), resume); err == nil {
			if info := s.resumeState(sess); info != nil && !info.OK {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": info.Reason})
				return
			}
			// Claude Code finds a conversation only from the folder it began
			// in; a session that moved is continued from there, rather than
			// from a folder where `claude --resume` prints "No conversation
			// found" and exits at once (claudeStartDir).
			if a := sess.Agent; (a == "" || a == "claude") && req["command"] == nil {
				cwd, _ := req["cwd"].(string)
				if dir := claudeStartDir(sess, cwd); dir != cwd {
					s.d.Log.Info("continuing from the folder the conversation began in", "component", "api", "session", resume, "asked", cwd, "dir", dir)
					req["cwd"] = dir
				}
			}
		}
	}
	if msg := s.checkRelay(r.Context(), req); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	dev := deviceFrom(r)
	// A phone starts a known agent under home (ADR-034); a computer the owner
	// allowed starts what the machine's own dashboard may (ADR-067).
	if phoneLimited(r) {
		if msg := s.controllerSpawnRefusal(req); msg != "" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": msg})
			return
		}
	}
	// A continue picks up in the mode the session was last in; a new session
	// starts in the stated preference.
	s.defaultSpawnMode(r.Context(), req)
	if s.needsBypassConsent(req) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": bypassConsentMsg, "code": "bypass_consent"})
		return
	}
	// One prompt, N attempts (attempts.go, ADR-052).
	n, msg := attemptsOf(req)
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	if n > 1 {
		s.spawnAttempts(w, r, req, n, openTab)
		return
	}
	delete(req, "attempts")
	// Spawn with a background context: the process must outlive this HTTP request.
	id, cwd, err := s.d.Agents.Spawn(context.WithoutCancel(r.Context()), req)
	if err != nil {
		spawnFail(w, err)
		return
	}
	if dev != nil {
		// Said in the log, because a session the owner did not start at the
		// machine should be traceable to the device that did.
		s.d.Log.Info("session started from a paired device", "component", "api", "session", id, "device", dev.ID, "device_name", dev.Name)
	}
	out := map[string]any{"session_id": id, "cwd": cwd}
	name, _ := req["name"].(string)
	if name != "" {
		// Echoed, so a caller can tell this daemon set it: an older one
		// ignores the field, and the caller renames instead.
		out["name"] = name
	}
	if openTab && s.openTabLater(id, name, cwd) {
		out["open_tab"] = true
	}
	writeJSON(w, http.StatusOK, out)
}

// handleAgentModels lists the models an agent's own CLI offers, for the
// new-session dialog. Codex keeps its catalog on disk; for the other agents
// the dialog has its own checked list (Claude Code, Gemini CLI) or takes the
// user's provider/model as typed (OpenCode), and this answers an empty list.
// No network I/O: it reads files the CLI already wrote.
func (s *Server) handleAgentModels(w http.ResponseWriter, r *http.Request) {
	type resp struct {
		Agent   string        `json:"agent"`
		Default string        `json:"default,omitempty"`
		Models  []codex.Model `json:"models"`
	}
	agent := r.URL.Query().Get("agent")
	out := resp{Agent: agent, Models: []codex.Model{}}
	switch agent {
	case "codex":
		if m := codex.ListedModels(); len(m) > 0 {
			out.Models = m
		}
		out.Default = codex.DefaultModel()
	case "claude", "gemini", "opencode", "grok", "hermes", "cursor":
	default:
		http.Error(w, `agent must be one of claude, codex, opencode, gemini, grok, hermes, cursor`, http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAgentInput(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgents(w) {
		return
	}
	var body struct {
		Data string `json:"data"`
		// Paths are saved files (POST /v1/paste), typed in before data the
		// way the desktop terminal types a dropped file: each image its own
		// bracketed paste, so Claude Code shows `[Image #N]` (pathinput.go).
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if s.refuseShellToDevice(w, r, r.PathValue("id")) {
		return
	}
	if len(body.Paths) > 0 {
		if err := s.inputPaths(r.PathValue("id"), body.Paths); err != nil {
			s.agentErr(w, err)
			return
		}
		if body.Data == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if err := s.d.Agents.Input(r.PathValue("id"), []byte(body.Data)); err != nil {
		s.agentErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAgentSignal(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgents(w) {
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// "end" asks the process to stop and kills it only after a grace period,
	// so Claude Code writes its transcript out and the conversation can be
	// continued; "kill" is immediate.
	switch body.Action {
	case "pause", "resume", "kill", "end":
	default:
		// Name the field, not just the values: the old message ("action must be
		// pause|resume|kill") left a caller who sent the wrong key guessing.
		http.Error(w, `body must be {"action": "pause"|"resume"|"kill"|"end"}`, http.StatusBadRequest)
		return
	}
	if s.refuseShellToDevice(w, r, r.PathValue("id")) {
		return
	}
	if err := s.d.Agents.Signal(r.PathValue("id"), body.Action); err != nil {
		s.agentErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) agentErr(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
}

// --- helpers ---

// handleTestReport sends this week's report now.
//
// The failure mode of the weekly report is silence, so the only way to tell a
// working setup from a typo used to be waiting a week and then finding nothing
// — which looks exactly like a week where nothing moved.
func (s *Server) handleTestReport(w http.ResponseWriter, r *http.Request) {
	if s.d.Reporter == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("reporting is unavailable"))
		return
	}
	if err := s.d.Reporter.SendReportNow(r.Context()); err != nil {
		// Telegram's own words reach the screen: "chat not found" and "bot was
		// blocked by the user" are both things only the user can fix.
		s.failCode(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sent": "ok"})
}

// handleTestAlert sends one phone alert now, so a bot can be checked without
// waiting for a session to need someone.
func (s *Server) handleTestAlert(w http.ResponseWriter, r *http.Request) {
	if s.d.Alerts == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("alerts are unavailable"))
		return
	}
	if err := s.d.Alerts.SendAlertCheck(r.Context()); err != nil {
		s.failCode(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sent": "ok"})
}

// handleTestMorning sends the Morning summary now (ADR-092), whether or not
// it is switched on, so the owner sees what it says without waiting for
// tomorrow. It does not count as today's: the scheduled one still goes.
func (s *Server) handleTestMorning(w http.ResponseWriter, r *http.Request) {
	if s.d.Morning == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("the morning summary is unavailable"))
		return
	}
	if err := s.d.Morning.SendMorningNow(r.Context()); err != nil {
		s.failCode(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sent": "ok"})
}

// writeJSON serializes into a buffer BEFORE writing the status line. It used
// to encode straight to the ResponseWriter after writing 200 and discard the
// error — so a single unserializable value (one event whose timestamp rolled
// past year 9999 is enough, because json aborts the whole array) produced
// HTTP 200 with an empty body. The dashboard then threw parsing it, and the
// failure was invisible in the logs. A failure here is now an honest 500.

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, err := encodeJSON(v)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"response could not be serialized"}` + "\n"))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

// encodeJSON is the body writeJSON sends for v.
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	// Another writer held the database past busy_timeout: nothing was
	// written and the same request would succeed in a moment, so say so
	// rather than answer a bare 500 (the dashboard retries a 503).
	if store.IsBusy(err) {
		s.d.Log.Warn("api write found the database busy", "component", "api", "err", err)
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error":  "the database is busy",
			"detail": "nothing was saved; try again in a moment",
		})
		return
	}
	s.d.Log.Error("api error", "component", "api", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

// failCode returns a specific status with the reason visible to the caller.
// Unlike fail (which hides internal errors), these are the caller's own fault
// or a capability that is off, so saying why is useful rather than leaky.
func (s *Server) failCode(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *Server) notFoundOrFail(w http.ResponseWriter, err error) {
	if strings.Contains(err.Error(), "no rows") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	s.fail(w, err)
}

// agentFilter validates the ?agent= parameter. Empty means every agent.
func agentFilter(v string) (store.AgentFilter, error) {
	switch v {
	case "", "all":
		return "", nil
	case "claude", "opencode", "gemini", "codex", "deepseek", "antigravity", "grok", "hermes", "cursor":
		return store.AgentFilter(v), nil
	default:
		return "", fmt.Errorf("unknown agent %q: use claude, opencode, gemini, codex, deepseek, antigravity, grok, hermes, cursor, or omit for all", v)
	}
}

// lanHosts are the bare names of every network address this daemon answers
// on, empty when there is none. Used by the origin check, which must admit
// those addresses and no other.
func (s *Server) lanHosts() []string {
	s.lanMu.RLock()
	defer s.lanMu.RUnlock()
	return s.lanHostsLocked()
}

func (s *Server) lanHostsLocked() []string {
	var out []string
	for _, u := range append([]string{s.lanURL}, s.altURLs...) {
		if h := hostOf(u); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// SetLAN switches network access on or off while the daemon is running. A nil
// store means off: from then on nothing off-loopback is served, and the other
// addresses (SetLANAlternates) are forgotten too.
func (s *Server) SetLAN(p *pairing.Store, url string) {
	s.lanMu.Lock()
	s.pairing, s.lanURL = p, url
	if p == nil || url == "" {
		s.altURLs = nil
	}
	hosts := s.lanHostsLocked()
	s.lanMu.Unlock()
	s.ws.setLANHosts(hosts)
}

// SetLANAlternates names the addresses network access answers on besides
// the one SetLAN gave: the second listener's, and the MagicDNS name of the
// Tailscale one. Ignored while network access is off.
func (s *Server) SetLANAlternates(urls []string) {
	s.lanMu.Lock()
	if s.lanURL == "" {
		urls = nil
	}
	s.altURLs = append([]string(nil), urls...)
	hosts := s.lanHostsLocked()
	s.lanMu.Unlock()
	s.ws.setLANHosts(hosts)
}

// lanAlternates reads what SetLANAlternates wrote.
func (s *Server) lanAlternates() []string {
	s.lanMu.RLock()
	defer s.lanMu.RUnlock()
	return append([]string(nil), s.altURLs...)
}

// lanState reads what SetLAN wrote. Every request calls it, so it takes the
// read side of the lock and copies out.
func (s *Server) lanState() (*pairing.Store, string) {
	s.lanMu.RLock()
	defer s.lanMu.RUnlock()
	return s.pairing, s.lanURL
}

// hostOf is the bare hostname of a URL, or "" when there is none.
func hostOf(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// handleWindowStop is GET /v1/window-stop: what the plan-window stop would act
// on and what it has done (internal/cap/window.go, .ai/03-contracts.md).
func (s *Server) handleWindowStop(w http.ResponseWriter, r *http.Request) {
	if s.d.WindowStop == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("the plan-window stop is not available"))
		return
	}
	writeJSON(w, http.StatusOK, s.d.WindowStop(r.Context()))
}

// handleKeepAwake is GET /v1/keepawake: the mode, and whether the computer is
// being kept awake right now (03-contracts.md § Keep awake).
func (s *Server) handleKeepAwake(w http.ResponseWriter, r *http.Request) {
	if s.d.KeepAwake == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("keeping the computer awake is not available"))
		return
	}
	writeJSON(w, http.StatusOK, s.d.KeepAwake())
}

// handleMail hands /v1/mail/* to Caprock Mail, after the pairing gate and the
// CSRF guard in ServeHTTP have run like for every other /v1 route.
func (s *Server) handleMail(w http.ResponseWriter, r *http.Request) {
	if s.d.Mail == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "mail is not available"})
		return
	}
	s.d.Mail.ServeHTTP(w, r)
}
