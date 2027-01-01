// Typed client for the daemon API (.ai/03-contracts.md § HTTP API). snake_case
// on the wire, kept as-is in the types so the contract is visible in the code.
import { noteStatus } from './teamsSeen'
import type { Gaps } from './gaps'
import { onMemoryReset } from './memoryResets'
import { pathsAsNames } from './filepaths'
import type { ReapResult, ResourceReport } from './resources'
import type { EndIdleResult, MemoryReport, RestartEnd } from './memory'
import type { ResourceHistory } from './resourceHistory'
import type { Footprint, OrphanStopResult, OrphanTarget } from './footprint'
import type { AutoRerun, PullRequest } from './github'
import type { Usual } from './usual'
import type { ActionsUsage, CICost, RunnerCost } from './runnercost'
import type { BranchPR, SessionBranches } from './branches'
import type { Costliest, ExpensivePeriod, PRBoard } from './prboard'
import type { ReposCI } from './reposci'
import type { CompressionJob, PackReport } from './dbWork'
import type { CreateRequest, GHStatus, Inspection, Template, TemplateInput, TemplateOp } from './templates'
import type { WorkReport } from './workReport'

/** `done`: the turn ended and its last message asks nothing (a guess; § Needs you and Done). */
export type Health = 'working' | 'idle' | 'waiting-on-you' | 'done' | 'looping' | 'error' | 'ended'

/**
 * Why a session waits (internal/narrate need.go): beside health
 * `waiting-on-you` one of permission, question, plan, error (certain) or asks
 * (a guess read from the last message); beside `done`, done (always a guess).
 */
export interface Need {
  /** `prompt`: started by Caprock and held before its first hook, at a screen in its terminal (#1118). */
  reason: 'permission' | 'question' | 'plan' | 'error' | 'asks' | 'done' | 'prompt'
  /** error: why it stopped ("rate limit"); asks: "choice" or "question". */
  detail?: string
  /** The line of the last message the reading rests on, clipped. */
  text?: string
  guess?: boolean
  /** Moved by hand ("needs me?" / "not needed") until the next turn. */
  moved?: boolean
}

export interface Session {
  session_id: string
  cwd: string
  project: string
  model: string
  started_at: number
  last_event_at: number
  status: 'active' | 'idle' | 'ended'
  transcript_path: string
  has_hooks: boolean
  has_transcript: boolean
  git_branch: string
  version: string
  owned: boolean
  /** The agent's own name for the session (Claude Code's ai-title, OpenCode's title). */
  title?: string
  /** The user's own name for the session, renamed from its tab or sidebar
   *  row (`PUT /v1/sessions/{id}/name`); outranks `title`. Empty: not renamed. */
  name?: string
  /** Which coding agent produced this session. Absent means Claude Code,
   *  which is what every session was before OpenCode support. `claude.ai`
   *  and `chatgpt` are conversations imported from an export (ADR-074). */
  agent?: 'claude' | 'opencode' | 'gemini' | 'codex' | 'deepseek' | 'antigravity' | 'hermes' | 'cursor' | 'claude.ai' | 'chatgpt'
  /** The agent's own id for a Codex or OpenCode session Caprock started under
   *  an id of its own — the thread or session its importer files under this
   *  one. Absent until the first message is sent, and for every other session. */
  native_id?: string
  /** The session this one was started to carry on, with a brief rather than
   *  its conversation (a relay). */
  relay_from?: string
  /** The sign-in it ran on (ADR-048): a subscription id from Settings →
   *  Subscriptions; absent for the Default sign-in. */
  subscription?: string
  /** The model its subagents were started to run on: `haiku`, `sonnet` or
   *  `opus`; absent when they follow the session. */
  subagent_model?: string
  /** The reasoning effort it last ran at, from its newest Claude Code hook
   *  that named one: `low`, `medium`, `high`, `xhigh` or `max`; absent when
   *  no hook has said. */
  effort?: string
  /** The repository the session's folder belongs to (a linked worktree resolves to its main repository). */
  repo_root?: string
  /** The worktree's name when the session runs in a linked worktree. */
  worktree?: string
  /** `shell` for a shell tab's session (.ai/21-app.md § Shell tabs); absent for an agent. */
  kind?: 'agent' | 'shell'
  /** A shell's foreground program (`GET /v1/shells`): "claude", "npm"; absent while it is idle. */
  program?: string
  /** A shell's: the session Caprock observes running in front of its prompt
   *  (`GET /v1/shells` agent_session_id), "claude --resume <id>" typed into it;
   *  the tab is named and renamed as that session while it runs. */
  agent_session_id?: string
  /** One prompt, N attempts (ADR-052): the group, which attempt this is and of how many. */
  attempt_group?: string
  attempt?: number
  attempts?: number
  /** A chat (ADR-071): started in Caprock's chats workspace to ask something,
   *  not to work on a repository. Listed on the Chats screen, left out of the work lists. */
  chat?: boolean
  /** When the chat was archived out of the Chats list (unix ms); absent when it is not. */
  archived_at?: number
  /** When Caprock ended it for sitting idle with no tab (unix ms), and the idle
   *  window that did it (ms); absent otherwise, and again once it is continued. */
  idle_ended_at?: number
  idle_ended_after_ms?: number
  /** Set while the session's last call was refused at its plan's usage
   *  limit, null once a reply came after it (migration 0078, ADR-090). */
  limit_hit?: LimitHit | null
  /** Where an ended session went on (ADR-137): the computer ('' when this one cannot open it), its name, the session there. */
  moved_to?: { machine: string; name: string; session_id: string; at: number }
  /** The API error that ended its last turn after Claude Code's own retries,
   *  and what Caprock did about it (migration 0095, ADR-105); null when
   *  there is neither. */
  api_error?: ApiErrorState | null
}

/** An API error that ended a turn, and the automatic resume after it (`Session.api_error`). */
export interface ApiErrorState {
  /** When the error was written (unix ms); absent once a reply came after it. */
  at?: number
  /** The error in a few words: "529 Overloaded". */
  reason?: string
  /** A "continue" may get past it: overloaded, a 5xx, a network failure, a timeout. */
  retryable?: boolean
  /** How many times Caprock typed "continue" in this incident. */
  tries?: number
  /** What Caprock did: a try went in, a reply came after one, the tries ran out, the user took over. */
  resume?: 'resumed' | 'recovered' | 'gave_up' | 'stopped'
  /** When Caprock last typed "continue" (unix ms). */
  resumed_at?: number
}

/** A session stopped at its plan's usage limit (`Session.limit_hit`). */
export interface LimitHit {
  /** When the call was refused (unix ms). */
  at: number
  /** When the plan says the window reopens (unix ms); absent when not stated. */
  resets_at?: number
  /** The window that refused it, as Claude Code names it: 'five_hour', 'seven_day', … */
  window?: string
}

/** Where a session can be continued (`POST /v1/sessions/{id}/continue-on`):
 *  a subscription id, 'default', 'deepseek', 'kimi', 'openrouter' or 'codex'. */
export type ContinueTarget = string

/** What continue-on answers, and what the `continued` live frame carries. */
export interface ContinueOnResult {
  /** The session now carrying the work: show it in place of continued_from's tab. */
  session_id: string
  cwd: string
  continued_from: string
  target: ContinueTarget
  /** What continued_from ran on: Undo continues session_id back on this. */
  from: ContinueTarget
  /** 'resume' and 'copy' carry the same conversation; 'summary' is a new Codex session with a brief. */
  how: 'resume' | 'copy' | 'summary'
  same_conversation: boolean
  stopped_original: boolean
  /** The original was not Caprock's: copied and resumed elsewhere, left running, never signalled (since 2026-12-01). */
  left_running?: boolean
  /** Caprock moved it by itself (limit_action 'auto'). */
  auto?: boolean
  /** When an automatic move goes back to `from` (unix ms). */
  return_at?: number
  note: string
}

/** An automatic move Caprock holds back because the session runs background
 *  work the move would stop (`SessionSummary.pending_move`, ADR-090 amended
 *  2026-12-02). The daemon makes it once that work has ended. */
export interface PendingMove {
  /** 'limit': `from` hit its limit; 'return': `target`, the sign-in it left, has reset. */
  reason: 'limit' | 'return'
  from: ContinueTarget
  from_label: string
  target: ContinueTarget
  target_label: string
  /** The background work the move would stop, as of the daemon's last look. */
  agents: number
  shells: number
  monitors: number
  /** When it was first held (unix ms). */
  since: number
  /** The user chose Wait. */
  waiting?: boolean
}

/** What `POST /v1/sessions/{id}/pending-move` answers: the move made, or the move still held. */
export interface PendingMoveResult {
  moved?: ContinueOnResult
  pending?: PendingMove
}

/** Settings → Agents → When a limit is reached (`limit_action`). */
export type LimitAction = 'ask' | 'auto' | 'wait'

/** Settings' idle window for an untabbed session Caprock started (`end_idle_after`). */
export type EndIdleAfter = '2h' | '12h' | '24h' | 'never'

/** `GET /v1/chats`: a page of chats, newest first, with how many match and how many there are. */
export interface ChatList {
  items: SessionSummary[]
  total: number
  chats: number
  archived: number
}

/** What `POST /v1/chats/import` did with an export (ADR-074), counted per conversation. */
export interface ChatImport {
  conversations: number
  added: number
  updated: number
  unchanged: number
  /** Deleted in Caprock after an earlier import: they stay deleted. */
  deleted: number
  empty: number
  messages: number
  sources: Record<string, number>
  /** Where the read stopped, when a conversation could not be read; what came before it is kept. */
  error?: string
}

/** One file a chat wrote in its folder (`GET /v1/chats/{id}/files`). */
export interface ChatFile {
  path: string
  size: number
  modified: number
  kind: 'markdown' | 'html' | 'pdf' | 'image' | 'text' | 'other'
}

export interface Stats {
  session_id: string
  turns: number
  tool_calls: number
  files_touched: number
  tokens_in: number
  tokens_out: number
  cache_read: number
  cache_write: number
  cost_usd: number
  /** Assistant turns whose model has no row in the pricing table: their cost
   *  is unknown and not in cost_usd. Absent when zero, and on daemons before it. */
  unpriced_turns?: number
  /** Requests Cursor counted for this session (its usageData); absent for
   *  every other agent. `turns` leaves out the usage records carrying them. */
  requests?: number
}

export interface Plan { done: number; total: number; next?: string }

export interface Activity {
  phrase: string
  tool?: string
  at: string
  health: Health
  plan?: Plan
  repeats?: number
  /** Subagents still working after the main thread ended its turn: health is
   *  working, nothing is wanted from the user, and Claude Code resumes the
   *  parent when they finish. Absent otherwise. */
  background?: number
  /** The same way, background commands and Monitor watches the main thread
   *  started that still run (`background_work`). Absent otherwise. */
  background_tasks?: number
  /** Why it waits: with health waiting-on-you or done, absent otherwise. */
  need?: Need
}

/** One piece of a session's background work (store.BackgroundTask). */
export interface BackgroundTask {
  kind: 'agent' | 'shell' | 'monitor'
  /** Claude Code's own id: the agent's, or the task id of a command or watch. */
  id: string
  /** What the call said it was for; absent when it said nothing. */
  description?: string
  /** A command's or a watch's first line; absent for an agent. */
  command?: string
  /** Its launch, or the message that resumed it (unix ms). */
  started_at: number
}

export interface Savings { billed_with: number; billed_without: number; saved: number; hit_rate: number; cut_pct: number }

export interface LoopAlert {
  kind: 'loop'
  session_id: string
  tool: string
  count: number
  window_min: number
  sample: string
  first_ts: string
  last_ts: string
  ts: string
  /**
   * What the repeated calls paid to re-read the conversation. NOT what the
   * loop cost -- see the note on AttentionItem.costUSD for why that number
   * cannot be computed honestly. Absent when the calls carried no usage.
   */
  tax_usd?: number
  /** What those calls would have paid for context in a subagent. Informational. */
  isolated_usd?: number
  /** How many of the `count` calls the tax covers. Below count when some
   *  arrived on the hook plane, which carries no message id to price them by. */
  tax_priced_calls?: number
}

export interface ContextFill {
  tokens: number
  window: number
  pct: number
  /** What the next tool call costs at this context, before it does any work. */
  next_call_usd: number
  /** What one call at this context costs with nothing cached — the first
   *  reply after a move to another sign-in — at the pricing table's
   *  cache-write rate. Absent when unpriced, and from an older daemon. */
  cold_call_usd?: number
  /** When what it measured happened, unix ms: the main-thread turn, or the compaction boundary it reads. */
  at?: number
}

export interface SessionSummary extends Session {
  stats: Stats
  /** The pricing table's name for the session's latest main-thread model ("Opus 5.5"). */
  model_display?: string
  /** Subagents working in the session now (heard from in the last 30 minutes, not stopped). */
  live_subagents?: number
  /** What the main thread started in the background and has not heard the
   *  end of — subagents, commands, Monitor watches — oldest launch first.
   *  Absent when none. */
  background_work?: BackgroundTask[]
  /** The automatic move held back by background work: the limit strip's
   *  warning with Move now and Wait. Absent when none. */
  pending_move?: PendingMove
  /** A live Claude Code session with hooks whose main thread is in a turn
   *  and waits on the model: a prompt with no Stop after it, and no call
   *  running (a long build is work, not a stall). With
   *  `last_event_at` older than STALL_MS its row says *no reply 2d*
   *  (lib/stalled.ts). Absent otherwise. */
  turn_open?: boolean
  activity: Activity
  savings: Savings
  loop?: LoopAlert
  context?: ContextFill
  /** Why `context` is absent — a model the pricing table does not carry, or a
   *  session that has not answered yet. The two look identical from here and
   *  mean opposite things, so the server names which it is. */
  context_note?: string
  /** What this session's agent does not record, field → "<Agent> doesn't
   *  record <what>" (lib/gaps.ts). Shown in the slot under the tile. */
  gaps?: Gaps
  /** What tells this session from the others: the name the user gave it, else
   *  the agent's own title, else the first prompt that says something. */
  description?: string
  description_source?: 'name' | 'title' | 'prompt'
  /** Last prompt, reply or tool call — not the exit or restart that followed it (FB-037). */
  worked_at?: number
  /** The session this one continues: the one a /clear replaced, or the one it was forked from (FB-039). */
  parent_session?: string
  /** The process it runs in, when known: a /clear's session shares its parent's, a fork has its own (lib/clearChain.ts). */
  pid?: number
  /** Whether it can be carried on from here. On the list: ended sessions only. */
  resume?: ResumeInfo
  /** Caprock started it and still running, but its terminal is not here (an older release's session, or its pty-host died). */
  detached?: boolean
  /** A live session Caprock started whose terminal is in a pty-host: restarting or upgrading Caprock leaves it running (ADR-033). */
  survives_restart?: boolean
  /** A live session a script or another program started, not a person: a
   *  `codex exec` run, a `claude -p` or SDK run. It answers one request and
   *  exits; the sidebar folds a project's into one row (lib/scriptRuns.ts). */
  script_run?: boolean
  /** How it can be opened in the user's own terminal app; absent when it cannot at all. */
  open_terminal?: OpenTerminalInfo
}

/** How a session can be opened in the user's own terminal application.
 *  `modes` are what is allowed, the first being what the main button does;
 *  `reason` says why there is none, or why one is missing. */
export interface OpenTerminalInfo {
  modes: OpenTerminalMode[]
  reason?: string
}

/** resume: carry an ended session on. move: stop Caprock's process for it,
 *  then resume it there. fork: branch it under a new id; the original runs on. */
export type OpenTerminalMode = 'resume' | 'move' | 'fork'

/** Another live session in the same checkout (`GET /v1/overlap`): named as
 *  its card names it, with the files both edited in the window. */
export interface OverlapPeer {
  session_id: string
  name: string
  name_source?: 'name' | 'title' | 'prompt'
  started_at: number
  files: string[]
}

/** `GET /v1/overlap`: only sessions with a neighbour in their checkout are keyed. */
export interface Overlap {
  window_minutes: number
  sessions: Record<string, { checkout: string; with: OverlapPeer[] }>
}

/** Another live session in the same checkout, on any subscription (`GET /v1/neighbours`, ADR-123). */
export interface Neighbour {
  session_id: string
  name: string
  agent: string
  agent_label: string
  subscription?: string
  subscription_label: string
  branch?: string
  status: string
  /** The newest prompt the person typed into it, cut short. */
  doing?: string
  /** Files it edited in the last 30 minutes, relative to the checkout. */
  files: string[]
  started_by_caprock: boolean
  receives: 'hooks' | 'typed' | 'inbox'
  /** A session of another checkout (`elsewhere`): its repository's folder name and its checkout. */
  repository?: string
  checkout?: string
}

/** A message between two sessions; `direction` is from the asked session's side. */
export interface NeighbourMessage {
  id: number
  ts: number
  from: string
  from_name: string
  to: string
  to_name: string
  text: string
  /** Unix ms; 0 while it waits for the recipient's next step. */
  delivered_at: number
  delivered_via?: 'hook' | 'typed' | 'inbox'
  direction?: 'sent' | 'received'
  /** Each side's repository, on a message between two checkouts only (issue #1267). */
  from_repository?: string
  to_repository?: string
}

/** `GET /v1/neighbours?session=`: a session's neighbours, its messages and the checkout's notes. */
export interface NeighboursView {
  on: boolean
  session_id: string
  checkout: string
  neighbours: Neighbour[]
  messages: NeighbourMessage[]
  notes: NeighbourMessage[]
  /** With `scope=computer` only: the live sessions of other checkouts. */
  elsewhere?: Neighbour[]
}

/** A hand-over (ADR-127): one session asks to give another a task on the user's behalf. */
export interface Handover {
  id: number
  ts: number
  from: string
  from_name: string
  from_repository?: string
  to: string
  to_name: string
  to_repository?: string
  /** The repository both work in, when they share it (then the two above are absent). */
  repository?: string
  task: string
  task_sha256: string
  why?: string
  /** The newest prompt the user typed into the asking session: a hint, not proof. */
  owner_prompt?: string
  status: 'pending' | 'approved' | 'declined' | 'expired' | 'failed'
  expires_at: number
  decided_at?: number
  approved_by_owner: boolean
  /** How the user approved it: signed on the phone, one click on the computer, an hour's trust, a standing rule, or on their other computer `approved_on`, where the asking session runs. */
  approved_via?: 'phone' | 'computer' | 'trust' | 'rule' | 'other_computer'
  approved_on?: string
  trust_until?: number
  trusted_by?: number
  rule_id?: number
  delivered_at?: number
  note?: string
  /**
   * What became of it after the decision (2026-12-24; absent from an older daemon): how it reached the
   * receiver, its first step on it (`taken_via`: its next step, or its verify_assignment call), and the end
   * of its turn on it or of its session, with the last line it wrote then.
   */
  delivered_via?: 'typed' | 'hook' | 'queued'
  taken_at?: number
  taken_via?: 'step' | 'verify'
  finished_at?: number
  finished_via?: 'turn' | 'ended'
  outcome?: string
}

/** The standing rules an Approve may set (amended 2026-12-08). */
export type HandoverAlways = '' | 'pair' | 'repository'

/** `POST /v1/handovers/{id}/approve`: a phone signs; the computer's dashboard sends no key. */
export interface HandoverApproveBody {
  public_key?: string
  signature?: string
  trust_minutes: number
  always?: HandoverAlways
}

/** A standing rule: hand-overs from a session of one repository (named, or any) to one of another are delivered at once. */
export interface HandoverRule {
  id: number
  from_repository: string
  from_repository_path: string
  /** Absent: any session there. */
  from_name?: string
  to_repository: string
  to_repository_path: string
  to_name?: string
  created_at: number
  created_via: 'computer' | 'phone'
  from_handover?: number
  uses: number
  last_used_at?: number
}

/** `GET /v1/handovers`: the hand-overs, the phones that approve, the standing rules, and what this screen may do. */
export interface HandoversView {
  handovers: Handover[]
  approvers: { device_id: string; name: string; enrolled_at: number }[]
  /** Absent from a daemon older than the rules. */
  rules?: HandoverRule[]
  here: { can_approve: boolean; via?: 'computer' | 'phone'; why?: string; enrolled: boolean }
}

/** A session as POST /v1/sessions/remove lists it (ADR-037). */
export interface RemovalCandidate {
  session_id: string
  cwd: string
  project: string
  agent: string
  status: string
  owned: boolean
  last_event_at: number
  turns: number
  cost_usd: number
}

/** What removing sessions did, or with dry_run would do. */
export interface RemoveResult {
  dry_run: boolean
  sessions: RemovalCandidate[]
  skipped: (RemovalCandidate & { reason: string })[]
  cost_usd: number
  unmatched_usd: number
}

/** A terminal application installed on this machine. */
export interface NativeTerminal {
  id: string
  name: string
}

export interface TerminalList {
  terminals: NativeTerminal[]
  /** The one a button opens when none is named. */
  preferred: string
}

/** An editor installed on this machine (F18). */
export interface Editor {
  id: string
  name: string
}

export interface EditorList {
  editors: Editor[]
  /** The one used when none is named: the Settings choice, else the first found. */
  preferred: string
}

/** A web browser installed on the machine the daemon runs on. */
export interface InstalledBrowser {
  id: string
  name: string
  /** The system's default browser. */
  default: boolean
}

/** Whether a session can be carried on from here, and if not, why. */
export interface ResumeInfo {
  ok: boolean
  reason?: string
  /** Resumes it from the user's own terminal; offered even when Caprock cannot. */
  command?: string
  /** The permission mode continuing it here starts in when none is picked:
   *  the one it was last running in, else the spawn preference. Absent when
   *  neither says one (the agent's own default). */
  permission_mode?: string
}

/** One agent tool in GET /v1/other-apps (.ai/03-contracts.md § Sessions from other apps). */
export interface OtherAppsSource {
  id: string
  name: string
  kind: 'agent' | 'app'
  installed: boolean
  switchable: boolean
  off: boolean
  sessions: number
  recent_7d: number
  counted_since?: number
  not_read?: number
  not_read_why?: string
  imported: boolean
  note?: string
  problems?: string[]
}

/** A recent session from another tool, with how it can be continued here. */
export interface OtherAppsSession {
  session_id: string
  title: string
  repo?: string
  cwd?: string
  agent: string
  source: string
  source_name: string
  last_activity: number
  running: boolean
  running_in?: string
  /** The app's own name for it, and its marks there. */
  name?: string
  pinned?: boolean
  archived?: boolean
  /** The Orca workspace it sits in. */
  group?: string
  group_id?: string
  /** An Orca tab shows it. */
  open?: boolean
  resume?: ResumeInfo
}

/** A Codex thread whose transcript is gone: readable, never continued. */
export interface OtherAppsHistoryThread {
  id: string
  title: string
  cwd?: string
  source: string
  source_name: string
  updated_at: number
}

export interface OtherAppsHistoryItem { role: 'user' | 'agent'; text: string; at: number }

/**
 * A project Orca or the Codex app lists that Caprock has no project for,
 * listed or removed. Added only on the person's click, through
 * POST /v1/projects: `{path}`, or `{repos, name}` when it has several folders.
 */
export interface OtherAppsProject {
  source: string
  source_name: string
  name: string
  path: string
  repos?: string[]
  pinned?: boolean
}

export interface OtherAppsView {
  sessions: number
  recent_7d: number
  sources: OtherAppsSource[]
  recent: OtherAppsSession[]
  /** What was open in Orca's tabs, workspace by workspace. */
  open?: OtherAppsSession[]
  history?: OtherAppsHistoryThread[]
  /** Projects to offer; absent on an older daemon. */
  projects?: OtherAppsProject[]
  /** The home folder the scan looked in, to show folders as ~/…. */
  home?: string
  at: number
}

export interface TokenDelta { in: number; out: number; cache_read: number; cache_write: number; cache_write_1h?: number }

export interface Event {
  id: number
  ts: string
  agent_id?: string
  session_id: string
  source: 'hook' | 'transcript' | 'pty' | 'harness'
  kind: string
  tool?: string
  payload: unknown
  tokens?: TokenDelta
  cost_usd?: number
  model?: string
  key?: string
}

/** One priced main-thread model call (`GET /v1/sessions/{id}/calls`), oldest first. */
export interface SessionCall {
  id: number
  /** Unix ms. */
  ts: number
  model?: string
  model_display?: string
  cost_usd: number
  tokens?: TokenDelta
  /** The tool calls it asked for, the first six, joined by message id; absent when none or unknown. */
  tools?: { tool: string; detail?: string }[]
  tool_count?: number
}

export interface SessionDetail extends SessionSummary {
  files: string[]
  events: Event[]
  /** The cumulative cost over every priced turn of the session, ending at
   *  stats.cost_usd — not over `events`, the last 60. An older daemon sends none. */
  cost_series?: CostSeries
  /** Absent when the session's directory is not in a git repository. */
  repo?: RepoLink
  /** Latest first. An older daemon sends none. */
  prs?: SessionPR[]
  /** The session this one carries on (a relay), when Caprock still has it. */
  relayed_from?: RelayLink
  /** The sessions started to carry this one on, oldest first. */
  relayed_to?: RelayLink[]
}

/** A session's cumulative cost: at most 120 points, oldest first, the last the total. */
export interface CostSeries {
  /** `ts` is unix ms; `usd` what the session had cost by then. */
  points: { ts: number; usd: number }[]
  /** Turns with a cost, leaving out Cursor's and Hermes's usage records. */
  priced_turns: number
}

/** One end of a relay, as a session page names it. */
export interface RelayLink {
  session_id: string
  agent: string
  title?: string
  started_at: number
}

/** What the "Continue in…" dialog shows: the proposed first message for a new
 *  session that carries this one on, and what it was built from. Built locally
 *  by the daemon; nothing is sent until the user starts the session. */
export interface RelayBrief {
  session_id: string
  agent: string
  cwd: string
  cwd_exists: boolean
  /** When the relayed passage was written (unix ms); absent when there is none. */
  passage_at?: number
  git?: { branch?: string; base?: string; files: string[]; more?: number; stat?: string; not_repo?: boolean }
  prs: { number: number; url: string }[]
  text: string
}

/** Whether asking Gemini is possible here, and why not when it is not.
 *  Deliberately says nothing about the key beyond its presence: the key lives
 *  in the daemon's environment and is never sent to this page (ADR-023). */
export interface GeminiStatus {
  /** A key is available — from the environment or entered in settings. */
  available: boolean
  /** The key comes from the environment, which wins over the stored one. */
  from_env?: boolean
  /** The variable to set — so the UI can tell the reader what to do. */
  env_var: string
  model: string
  /** The Gemini models in the pricing table, cheapest first, each with what a
   *  short question costs at its rates. */
  models?: GeminiModel[]
}

export interface GeminiModel {
  id: string
  display: string
  input: number
  output: number
  /** Roughly 2k in and 500 out — an example of a dashboard question, not a
   *  promise about the next one. */
  typical_usd: number
}

export interface GeminiUsage {
  prompt_tokens: number
  output_tokens: number
  cached_tokens: number
  thoughts_tokens: number
  total_tokens: number
}

export interface GeminiReply {
  text: string
  model: string
  usage: GeminiUsage
}

export interface FileDiff {
  path: string
  status: string
  additions: number
  deletions: number
  patch?: string
  binary?: boolean
  /** The path a renamed file had. */
  from?: string
  /** The new file's line its first change is at. */
  line?: number
  /** Changes when the file is written: its patch is then read again (lib/filePatches). */
  rev?: string
}
export interface DiffResult { root: string; branch: string; files: FileDiff[]; stat: string; base?: string; base_branch?: string }

export interface ModelShare {
  model: string
  tokens: number
  cost_usd: number
  /** Assistant turns; a usage record (Cursor, Hermes) is not one. */
  turns: number
  /** Requests the agent counted for this model's cost, where it counts them
   *  (Cursor); absent elsewhere. A price per call is read per request then. */
  requests?: number
  /** The part of cost_usd those requests cost. */
  requests_cost_usd?: number
  /** The model's tokens with no cost — no pricing row, or a Cursor chat
   *  Cursor recorded no cost for (ADR-095) — so not in cost_usd, which is the
   *  priced part alone. Absent when every turn was priced, and from an older
   *  daemon. Never estimated. */
  unpriced_tokens?: number
  /** What the model generated — the part of a token total that is entirely its
   *  own work and entirely at the top rate. The combined figure is ~99% cache
   *  read on a normal workload, which swamps everything it is added to. */
  output?: number
}

/** Volume whose model is not in the pricing table, so it contributes nothing to
 *  cost_usd. Absent when everything in range was priced. The models are named
 *  because "some tokens are unpriced" is not something a user can act on,
 *  whereas an unknown model id is. */
export interface Unpriced {
  turns: number
  tokens: number
  models: string[]
  /** The models whose unpriced volume includes a Cursor chat's: Cursor
   *  recorded no cost for it and Caprock never prices a Cursor chat from the
   *  table (ADR-095), so these are not missing from the table. An older
   *  daemon sends none. */
  cursor?: string[]
}
/** Measured usage from known internal product machinery. It is kept outside
 *  user session/turn/cost totals and carries no dollar guess when the vendor
 *  publishes no price. */
export interface BackgroundUsage { turns: number; tokens: number; models: string[] }
/** One directory inside a repository: the second level of the projects roll-up.
 *  `path` is the first segment under the repo root; "." is the root itself. */
/** One directory inside a repository, charged by what the repository's TURNS
 *  touched — which files Claude read and wrote — rather than by the directory a
 *  session was launched from. `turns` is the count charged to this row; a turn
 *  belongs to exactly one row, so the column partitions the repository.
 *
 *  `unattributed` marks the single row that is NOT a directory: the bucket for
 *  spend that belongs to the repository but to no one directory in it. Render
 *  it as its own thing — never as a directory (its `path` is a sentinel, not a
 *  name).
 *
 *  `tokens_pct` / `cost_pct` are shares of the REPOSITORY total including the
 *  unattributed bucket, so each column sums to 100%. Both are sent because they
 *  genuinely differ — cost per token varies by model. */
export interface PathShare {
  path: string
  tokens: number
  cost_usd: number
  turns: number
  /** The turns that ran before their session touched any file — the only ones
   *  carry-forward cannot place. Rendered as "repository-wide work", never as a
   *  directory. Usually absent: the server omits a bucket row that cost $0. */
  unattributed?: boolean
  /** The turns whose most recent file touch was outside the repository:
   *  Claude's notes on the project, agent scratchpads, test output, another
   *  checkout. Rendered as its own row, never as a directory. */
  outside?: boolean
  tokens_pct: number
  cost_pct: number
}
/** A project's spend over time: one value per fixed-width bucket, cost and
 *  tokens over the SAME buckets, so which one the panel plots is a display
 *  choice rather than a request — see components/Projects.tsx SPARK_BASIS.
 *  Bucket i covers [from_ms + i*width_ms, from_ms + (i+1)*width_ms). Absent on
 *  `range=all`, whose start is the first event ever captured — a fixed bucket
 *  count would make a column mean a different span on every machine. */
export interface Spark {
  from_ms: number; width_ms: number; cost: number[]; tokens: number[]
  /** The input side of `tokens` (fresh input, cache reads and writes) and the assistant turns, per bucket; absent from an older daemon. */
  input?: number[]; turns?: number[]
  /** Active session-hours per bucket (an hour in which one session made five or more priced calls) and what they cost: the chart's burn rate. Absent from an older daemon. */
  active_hours?: number[]; active_cost?: number[]
}
/** One REPOSITORY's spend. `paths` is the per-directory breakdown, absent when
 *  the repository has only one directory (it would restate the row's total).
 *  `spark` is the series behind the row's sparkline. */
export interface ProjectShare {
  project: string; agent?: string; tokens: number; cost_usd: number; sessions: number; paths?: PathShare[]; spark?: Spark
  /** The directory the row is keyed on (repository root, else the session's own
   *  folder). `api.sessionsInDir` lists the row's sessions from it. */
  dir?: string
  /** The repository's web address, from its git remote. Absent without one. */
  repo_url?: string
  /** The latest pull request any session in this row opened or merged. */
  last_pr?: SessionPR
}

/** Where a session's directory lives on the web, read from its git remote. */
export interface RepoLink {
  /** The repository's top level on this machine. */
  root: string
  /** https address; absent when there is no remote a browser can open. */
  url?: string
  branch?: string
  default_branch?: string
  /** The branch's page, when it is not the default and the host is known. */
  branch_url?: string
}

/** A pull request a session opened or merged, from its own `gh pr` output. */
/** One of a session's PRs with what GitHub says of it now (`GET /v1/sessions/{id}/prs`). */
export interface SessionPRLive extends SessionPR {
  /** Absent while GitHub is not connected or could not be read. */
  live?: PullRequest
  error?: { message: string }
}
/** How fresh a deck answer is: when the daemon composed it (unix ms), and
 *  whether it is the one kept while a newer one is composed. */
export interface DeckFresh {
  fetched_at?: number
  refreshing?: boolean
  /** Why the daemon's newest composition failed (at refresh_failed_at, unix
   *  ms): the answer is the one before it. */
  refresh_error?: string
  refresh_failed_at?: number
}
/** `GET /v1/sessions/{id}/prs`. */
export interface SessionPRs extends DeckFresh {
  connected: boolean
  prs: SessionPRLive[]
}
/** One step of a GitHub Actions job (`GET /v1/sessions/{id}/ci`). Times are unix ms. */
export interface CIStep {
  number: number
  name: string
  status: string
  conclusion?: string
  started_at?: number
  completed_at?: number
  duration_ms?: number
}
export interface CIJob {
  id: number
  run_id: number
  name: string
  /** queued | in_progress | completed (and waiting, pending, requested). */
  status: string
  /** success | failure | cancelled | skipped | timed_out | neutral…, once completed. */
  conclusion?: string
  started_at?: number
  completed_at?: number
  /** completed_at - started_at, from GitHub's own timestamps; absent until it finished. */
  duration_ms?: number
  labels: string[]
  /** linux | windows | macos | self-hosted, read from the labels; absent when they name none. */
  os?: string
  runner_name?: string
  html_url?: string
  steps: CIStep[]
  /** GitHub never gave it a machine: it ended failed or cancelled with no
   *  step run and no runner. Its code was not tested; a re-run runs it. */
  no_runner?: boolean
  /** The median duration of the job of this name in the workflow's last
   *  successful runs (up to 5); absent with fewer than 2 of them. */
  baseline?: CIBaseline
  /** What its minutes cost at list rate (lib/runnercost.ts); unpriced with a reason. */
  cost?: RunnerCost
}
/** What a run or a job usually takes: a median, and how many runs it is of. */
export interface CIBaseline { median_ms: number; runs: number }
export interface CIRun {
  id: number
  name: string
  event?: string
  status: string
  conclusion?: string
  attempt?: number
  html_url?: string
  created_at?: number
  updated_at?: number
  /** When this attempt started (GitHub's run_started_at). */
  started_at?: number
  /** The branch, or for a tag push or a release the tag. */
  head_branch?: string
  head_sha?: string
  workflow_id?: number
  jobs: CIJob[]
  /** The median wall-clock span of the workflow's last successful runs (up
   *  to 5); absent with fewer than 2 of them. */
  baseline?: CIBaseline
  /** The sum of its finished jobs' cost. */
  cost?: CICost
  /** Caprock re-ran this run's jobs GitHub never gave a machine, by itself (Settings → Apps & alerts → GitHub). */
  auto_rerun?: AutoRerun
}
/** A commit's GitHub Actions. runner_ms sums the finished jobs; by_os splits it, no billing multiplier. */
export interface CIState {
  repo: string
  head_sha: string
  /** Set on a branch's CI (the Main view). */
  branch?: string
  /** no_runner: no run failed but for jobs GitHub never gave a machine. */
  state: 'running' | 'fail' | 'no_runner' | 'pass' | 'none'
  runs: CIRun[]
  runner_ms: number
  by_os: { os: string; ms: number }[]
  /** The sum over every run's finished jobs: the commit's cost. */
  cost?: CICost
  at: number
  error?: { message: string; kind?: string }
}
/** `GET /v1/sessions/{id}/ci`: the CI of the session's open PR, else its newest. */
export interface SessionCI extends DeckFresh {
  connected: boolean
  pr?: { number: number; url: string; title?: string; state?: string; repo: string; head_sha?: string; live?: PullRequest }
  ci?: CIState
  error?: { message: string; kind?: string }
}
/** A repository's newest release run: a tag push or a release event. */
export interface ReleaseCI {
  repo: string
  tag?: string
  state: 'running' | 'fail' | 'pass' | 'none'
  run?: CIRun
  /** The median span of the last `runs` successful release runs of the same workflow; set while it runs. An estimate. */
  estimate?: { median_ms: number; runs: number }
  /** The GitHub release published for the tag, once the run passed. */
  release?: { url: string; published_at?: number; draft?: boolean }
  at: number
  error?: { message: string; kind?: string }
}
/** `GET /v1/sessions/{id}/ci/release` and `…/ci/main`: the session's repository's release build or default branch. */
/** One workflow's runs over the window (`github.WorkflowStats`). */
export interface WorkflowStats {
  name: string
  runs: number
  red: number
  /** The median of its successful runs (ms); absent with fewer than two. */
  median_ms?: number
  median_runs: number
  /** Per day, oldest first; 0 for a day without two successful runs. */
  daily_median_ms: number[]
}
/** A repository's figures over the last 14 days (`github.RepoStats`). */
export interface RepoStats {
  /** Local calendar days, oldest first, "2006-01-02". */
  days: string[]
  merged: number[]
  ttm_median_ms?: number
  ttm_count: number
  prs_listed: number
  ci: {
    runs: number
    red: number
    reruns: number
    listed: number
    oldest?: number
    per_day: { runs: number; red: number }[]
    workflows: WorkflowStats[]
  }
}
/** One listed repository with a session in it: GET /v1/repos/activity. */
export interface RepoActivity {
  project_id: number
  root: string
  name: string
  /** The branch checked out at the root; absent when detached or not read. */
  branch?: string
  /** Local calendar days, oldest first; the arrays below are per day. */
  days: string[]
  commits: number[]
  added: number[]
  deleted: number[]
  /** Some commits' lines are not counted yet; the next read goes on. */
  lines_partial?: boolean
  last_commit_at?: number
  /** Files the working tree has changed or new. */
  dirty: number
  sessions: number
  checked_ms: number
  error?: string
  /** Only while GitHub is connected and the remote is on GitHub; each part only once the deck or the Pipeline page read it. */
  github?: {
    repo: string
    pulls?: { open: number; merged_7d: number; ttm_median_ms?: number; listed: number }
    ci?: {
      runs: number; red: number; workflow?: string; median_ms?: number
      /** The newest run of the kept list. */
      last?: { name: string; branch?: string; status: string; conclusion?: string; at?: number; url?: string }
    }
    release?: { tag?: string; state: string; at?: number }
  }
}

/** One folder asked of `GET /v1/repos/remotes`. */
export interface RepoRemote {
  dir: string
  /** The repository's top level; absent when the folder is not in a git repository. */
  root?: string
  /** owner/name on GitHub; absent without a GitHub remote. */
  repo?: string
  /** A folder macOS guards (Documents, Downloads…): never read, so not known either way. */
  guarded?: boolean
}

export interface RepoRemotes {
  repos: RepoRemote[]
}

export interface ReposActivity {
  repos: RepoActivity[]
  github_connected: boolean
}

/** `GET /v1/sessions/{id}/ci/stats`: the Pipeline page. */
export interface SessionCIStats extends DeckFresh {
  connected: boolean
  repo?: string
  reason?: string
  prs: BranchPR[]
  stats?: RepoStats
  /** The Board view: the pull requests by stage, the releases, the flow strip. */
  board?: PRBoard
  /** GitHub's refusal of the newest read: with prs, those are the ones read at read_at, not refreshed. */
  error?: { message: string; kind?: string }
  /** When GitHub last answered what the board draws on (unix ms). */
  read_at?: number
}
export interface SessionRepoCI extends DeckFresh {
  connected: boolean
  /** owner/name, from the session's directory's remote. */
  repo?: string
  /** Why there is no repository: no_repo | not_github. */
  reason?: string
  branch?: string
  release?: ReleaseCI
  ci?: CIState
  error?: { message: string; kind?: string }
}
/** The lines around a failed job's last error (`GET /v1/sessions/{id}/ci/jobs/{job}/log`). */
export interface CILog {
  job_id: number
  lines: string[]
  /** Index in lines of the error, -1 when the log marks none. */
  error_line: number
  truncated?: boolean
}
export interface SessionPR {
  session_id: string
  url: string
  number: number
  title?: string
  opened_at?: number
  /** Set only when a merge was recorded. Absent is "not known merged". */
  merged_at?: number
  closed_at?: number
  last_at: number
}
/** The KIND of work one turn did — what the money was spent on, beside the cuts
 *  by model and by project. A turn belongs to exactly one kind, so the rows sum
 *  to the range total exactly.
 *
 *  `kind` is a stable key, never a display string: the label and the sentence
 *  explaining it live in components/WorkMix.tsx. `none` is a turn that called no
 *  tool at all — it is NOT labelled "conversation" or "thinking", because a turn
 *  that called nothing may have been reasoning, planning or answering and the
 *  data does not say which. */
export type WorkKind = 'edit' | 'command' | 'read' | 'web' | 'mcp' | 'other' | 'none'
export interface WorkShare {
  kind: WorkKind
  turns: number
  tokens: number
  cost_usd: number
  tokens_pct: number
  cost_pct: number
}
export interface Burn {
  window_min: number
  usd_per_hour: number
  tokens_per_min: number
  turns: number
  /** The daemon has been up for less than the window, so the rate is an
   *  extrapolation from a short sample rather than a measured ten minutes. */
  filling?: boolean
}

export interface Summary {
  range: string
  from_ms: number
  sessions: number
  active_sessions: number
  turns: number
  tool_calls: number
  tokens_in: number
  tokens_out: number
  cache_read: number
  cache_write: number
  cost_usd: number
  /** cost_usd split by the sign-in each session ran on, for the plan figures
   *  (lib/planShare); absent from an older daemon. Read with asSpendParts. */
  cost_parts?: unknown
  models: ModelShare[]
  projects: ProjectShare[]
  /** What the money was spent ON — see WorkShare. Empty when nothing was
   *  measured in the range. */
  work: WorkShare[]
  /** Tool calls in range that could not be attached to any turn, so their cost
   *  was counted in the "no tool" row instead of the row for the work they did.
   *  Non-zero means the breakdown understates every other row by up to this
   *  much, and the panel says so rather than presenting the figures as
   *  complete. */
  work_unlinked_calls: number
  savings: Savings
  burn: Burn
  pricing_version: string
  throttles: number
  rate_limits?: RateLimits
  /** Codex's plan windows as its newest transcript last recorded them —
   *  measured, with observed_at, never a forecast. Absent without Codex. */
  codex_rate_limits?: RateLimits
  /** Present only when some turns could not be priced — see Unpriced. */
  unpriced?: Unpriced
  /** Known internal model work, measured but excluded from user-work totals. */
  background?: BackgroundUsage
  /** Hermes Agent's share of the total, split by what kind of figure it is
   *  and by background work (ADR-069). Absent without Hermes turns. */
  hermes?: HermesCost
  /** Cursor's share of the total in Cursor's own figures, by model, with
   *  what it recorded no cost for (ADR-095). Absent without Cursor turns. */
  cursor?: CursorCost
  /** The viewer's own usual over the last 30 days (lib/usual.ts); absent with too little history. */
  usual?: Usual
  /** `?machines=all` (ADR-067, Phase 3): every other computer's figures for the same range, in the order added. */
  machines?: MachineCost[]
  /** `?machines=all`: this machine and every computer that answered, summed. */
  all?: AcrossMachines
}

/** One other computer's line in the cost summary across computers. The
 *  figures are absent when it did not answer: unknown, never $0 (rule 6). */
export interface MachineCost {
  id: string
  name: string
  status: string
  error?: string
  cost_usd?: number
  tokens?: number
  sessions?: number
  turns?: number
  /** Its own pricing table: each computer prices its own sessions. */
  pricing_version?: string
  unpriced?: Unpriced
  at?: number
}

/** This machine and every computer that answered. `answered < of` means the sum is not the whole. */
export interface AcrossMachines {
  cost_usd: number
  tokens: number
  sessions: number
  turns: number
  answered: number
  of: number
  unpriced?: boolean
}

/** Cursor's spend in a range (store.CursorCost): the cost Cursor itself
 *  recorded per chat and model, never priced from Caprock's table. */
export interface CursorCost {
  total_usd: number
  requests: number
  chats: number
  priced_chats: number
  unpriced_tokens: number
  models?: { model: string; cost_usd: number; requests: number; tokens: number; priced: boolean }[]
}

/** One model family's first-request figures for one agent
 *  (store.OverheadRow): what the agent sent that the person did not write. */
export interface OverheadRow {
  family: string
  models: string[]
  samples: number
  clean: number
  median_tokens: number
  min_tokens: number
}

/** GET /v1/cursor/overhead. */
export interface OverheadReport {
  range: string
  cursor: OverheadRow[]
  claude: OverheadRow[]
  rates: { family: string; model: string; input: number; cache_read: number }[]
  method: string
}

/** GET /v1/sessions/{id}/overhead: a Cursor chat's own estimate. */
export interface SessionOverhead {
  model: string
  request_tokens: number
  typed_tokens: number
  visible_tokens: number
  overhead_tokens: number
  model_calls: number
  clean: boolean
  family?: string
  cursor_family?: OverheadRow
  claude_family?: OverheadRow
  method: string
}

/** GET/POST /v1/cursor/hooks: Caprock's entries in ~/.cursor/hooks.json. */
export interface CursorHooksStatus {
  path: string
  installed: boolean
  missing?: string[]
  others: number
  exists: boolean
}

/** Hermes Agent's spend in a range (store.HermesCost). Every figure is
 *  Hermes's own: the provider's billing where Hermes recorded it, Hermes's
 *  estimate otherwise; Caprock's table never prices it. */
export interface HermesCost {
  total_usd: number
  actual_usd: number
  estimated_usd: number
  included_turns?: number
  unpriced_turns?: number
  /** Spend nobody watched as it ran: cron jobs, gateway chats, one-shot runs. */
  background_usd: number
  sources?: { source: string; cost_usd: number }[]
}

export interface RateWindow {
  used_percentage: number
  resets_at: number
  forecast?: string
  /** When the same pace reaches 100% (unix ms); set exactly when `forecast` is. */
  limit_at?: number
  /** When the agent wrote the figure (unix ms). Set for Codex, whose windows
   *  come from a transcript that may be hours old. */
  observed_at?: number
}

/** One plan window as the plan-window stop sees it (GET /v1/window-stop). */
export interface WindowStopFigure {
  window: 'five_hour' | 'seven_day'
  used_percentage: number
  /** Unix seconds. */
  resets_at: number
  /** Unix ms: when Claude Code's status line last reported it. */
  observed_at: number
  /** Whether the stop would act on it; `stale` says why not. */
  fresh: boolean
  stale?: string
}

/** A session the plan-window stop paused and will resume. */
export interface WindowStopPaused {
  session_id: string
  project: string
  title?: string
  window: 'five_hour' | 'seven_day'
  /** Unix seconds: the reset after which it resumes (a minute after). */
  resume_at: number
  paused_at: number
}

export interface WindowStopEvent {
  kind: 'paused' | 'resumed'
  at: number
  window?: string
  used_percentage?: number
  threshold_pct?: number
  resume_at?: number
  sessions: string[]
}

/** GET /v1/window-stop: the plan-window stop's state. */
export interface WindowStop {
  /** The share in percent; 0 is off. */
  pct: number
  /** How old a figure may be and still pause anything. */
  fresh_for_s: number
  windows: WindowStopFigure[]
  paused: WindowStopPaused[]
  last?: WindowStopEvent
}

export interface RateLimits {
  five_hour?: RateWindow
  seven_day?: RateWindow
}

/**
 * `GET /v1/tabs`: the tabs the computer's app has open, in strip order
 * (03-contracts.md § Open tabs). `known` is false when no app has reported
 * for a week; `items` are the sessions among `sessions`, in the same order.
 */
export interface TabsAnswer {
  known: boolean
  at: number
  sessions: string[]
  items: SessionSummary[]
}

/**
 * A session `POST /v1/agents` was asked to open as a tab (`open_tab`) that no
 * window has opened yet (03-contracts.md § Open tabs): `GET /v1/tabs/pending`
 * and the `tab_open` frame.
 */
export interface PendingTab {
  session_id: string
  /** When it was asked for, unix ms. */
  at: number
  name?: string
  cwd?: string
}

/** `GET /v1/stats/limits`: the plan windows, as the summary carries them. */
export interface LimitsAnswer {
  rate_limits?: RateLimits
  codex_rate_limits?: RateLimits
}

/** One thing Claude said, in prose — not a tool call. */
export interface AssistantNote {
  event_id: number
  session_id: string
  project: string
  ts: number
  model: string
  text: string
  /** Mid-thought aside rather than a conclusion; qualifies a final note. */
  fragment: boolean
}

/** One arm of the handoff comparison: sessions, how many reached a first edit, and the medians to get there. */
export interface HandoffGroup { sessions: number; reached: number; median_min: number; median_calls: number }

/**
 * A share card this machine uploaded to caprock.dev (POST /v1/share/card,
 * ADR-086). `url` is the page the post links to; its preview is the card.
 * The delete token stays on the daemon.
 */
export interface SharedCard {
  id: string
  url: string
  image?: string
  bytes: number
  /** Unix ms it was uploaded. */
  at: number
}

/** GET /v1/telegram: the bridge to the owner's own bot (ADR-047). */
/** Where a credential is kept (internal/secret): the macOS login keychain,
 *  a 0600 file (with its path), or still config.json when moving it failed. */
export interface SecretWhere {
  kind: 'keychain' | 'file' | 'config'
  path?: string
  /** Why it is not in the keychain, when it could have been. */
  note?: string
}

export interface TelegramStatus {
  bot_set: boolean
  /** Bullets and the token's last four characters; the token never comes back. */
  token_masked?: string
  bot_username?: string
  chat_set: boolean
  /** The paired chat's name; absent for a chat id typed by hand before pairing. */
  chat_name?: string
  manual_chat?: boolean
  pairing?: { code: string; link?: string; expires_ms: number }
  /** Reading updates now (pairing, buttons, two-way chat). */
  polling: boolean
  last_error?: string
  mute_all?: boolean
  muted?: number
  /** The computer this one sends through, when it has no bot of its own (one bot for all computers). */
  via?: TelegramVia
  /** Other computers that send through this computer's bot, newest first. */
  carries?: { name: string; last_ms: number }[]
  /** Where this computer's bot went, when it was moved to another. */
  moved_to?: { name: string; at: number }
}

/** A computer sending its Telegram messages through another computer's bot. */
export interface TelegramVia {
  machine: string
  name: string
  /** Messages waiting for it. */
  queued: number
  /** The last try to reach it failed: they wait until it is back. */
  waiting?: boolean
  last_error?: string
  last_sent_ms?: number
  /** Messages that waited past a day or past 200 and were dropped. */
  dropped?: number
}

/** A computer this one reaches, as Settings → Apps & alerts → Telegram lists them. */
export interface TelegramCandidate {
  id: string
  name: string
  holder: boolean
  bot_username?: string
  chat_name?: string
  error?: string
}

export type KeepAwakeMode = 'off' | 'working' | 'always'

/** GET /v1/keepawake: the mode, and whether the computer is being kept awake now. */
export interface KeepAwakeStatus {
  mode: KeepAwakeMode
  holding: boolean
  /** When the current hold began, Unix ms. */
  since?: number
  /** Sessions counted as working at the last check. */
  working: number
  /** False where the OS offers nothing to ask (Linux without systemd-inhibit); reason says why. */
  available: boolean
  reason?: string
  /** Why the last attempt to hold failed. */
  error?: string
}

/** Settings → Agents → Status line (config.json statusline_mode). */
export type StatuslineMode = 'full' | 'short' | 'hidden' | 'off'

export interface Settings {
  /** Whether Claude is told what the last session left in the same folder. */
  memory?: boolean
  /** Share of new sessions (0–50) the handoff is held back from, to measure it. */
  memory_holdout_pct?: number
  /** Whether a prompt naming something 2nd Brain knows brings the memories it names (ADR-111). */
  memory_recall?: boolean
  /** Where the folder picker may look. Empty means the home directory. */
  browse_root?: string
  /** Where the Add project sheet starts (its field, a new project, a clone, Browse). Empty: home. */
  default_folder?: string
  /** The terminal app sessions open in ("ghostty", "iterm2", ...). Empty: the first installed. */
  terminal?: string
  /** The editor "Open in editor" uses ("vscode", "zed", ...). Empty: the first installed. */
  editor?: string
  /** The permission mode new sessions start in, in Claude Code's words. Empty: not set. */
  spawn_permission_mode?: string
  /** When the computer is kept from idle-sleeping (ADR-049). The daemon returns "working" when never chosen. */
  keep_awake?: KeepAwakeMode
  /** What happens to finished copies (lib/copies CleanupMode). The daemon returns "ask" when never chosen. */
  worktree_cleanup?: 'off' | 'ask' | 'auto'
  /** How long an agent session Caprock started, with no tab, may sit idle before its process is ended. The daemon returns "12h" when never chosen. */
  end_idle_after?: EndIdleAfter
  /** What the desktop app does when a newer release is found (ADR-042): show the card, or install it once nothing is busy. The daemon returns "ask" when never chosen. */
  app_update?: AppUpdateMode
  /** What Caprock's Claude Code status line shows. The daemon returns "full" when never chosen; "hidden" prints nothing but keeps relaying plan limits; "off" removes Caprock's own statusLine entry. */
  statusline_mode?: StatuslineMode
  /** What Claude Code's own settings hold now: Caprock's line, one the user set, or none. Read only. */
  statusline_state?: 'ours' | 'other' | 'none'
  /** Sent only: register or remove Caprock's entry to match the mode, though the mode did not change. */
  statusline_apply?: boolean
  /** The daily spend ceiling in USD; 0 is off. See internal/cap. */
  cap_usd_per_day?: number
  /** The share of a Claude plan window (50–99) at which Caprock pauses the
   *  Claude Code sessions Caprock started until the window resets; 0 is off.
   *  90 until someone chooses. See internal/cap/window.go. */
  window_stop_pct?: number
  /** Where the weekly report goes. Not a credential, so it round-trips. */
  report_chat_id?: string
  /** Whether a bot token is stored. The token itself is never returned — it is
   *  the one write-only field in this API (ADR-024). */
  report_bot_set?: boolean
  /** Where the bot token is kept; absent when none is set. */
  report_bot_where?: SecretWhere
  /** Why the last send failed, absent when it did not. A weekly message that
   *  stops arriving is invisible otherwise. */
  report_last_error?: string
  report_last_sent_ms?: number
  /** Write-only: accepted by PUT, never present in a GET response. */
  report_bot_token?: string
  /** Phone alerts through the same bot (ADR-036): off unless turned on, free. */
  alert_approval?: boolean
  alert_finished?: boolean
  /** The first line of the final reply in a finished alert; on unless turned off. */
  alert_reply?: boolean
  /** A turn that asked nothing (Done) still goes as "Finished"; on unless turned off. */
  alert_done?: boolean
  /** Two-way Telegram chat (ADR-047, free): replies, /sessions, /new, /stop,
   *  Approve and Deny. Off unless turned on. */
  telegram_chat?: boolean
  /** Replies sent to Telegram keep their code blocks; off unless turned on. */
  telegram_code?: boolean
  /** The computer this one sends its Telegram messages through (read-only here; /v1/telegram/via sets it). */
  telegram_via?: string
  /** The Morning summary (ADR-092): one Telegram message a day, off unless
   *  turned on; its local time, "HH:MM", 08:00 until chosen. The last send's
   *  time and error are read-only. */
  morning_summary?: boolean
  morning_summary_at?: string
  morning_summary_last_sent_ms?: number
  morning_summary_last_error?: string
  /** Store older tool calls and results compressed, done while idle
   *  (ADR-093); off unless turned on. */
  compress_tool_output?: boolean
  /** Bring Git and GitHub/GitLab sign-ins to computers linked here, by themselves (ADR-113); on unless turned off. */
  carry_sign_ins?: boolean
  /** One 2nd Brain across my computers (ADR-118); on unless turned off. */
  brain_share?: boolean
  /** The desktop app's OS notifications, apart from Telegram's (WP-09):
   *  approval (every "Needs you") on unless turned off. finished is no longer
   *  read: a Done turn raises no OS notification. */
  notify_approval?: boolean
  notify_finished?: boolean
  /** Why the last alert failed, absent when it did not; when one last arrived. */
  alert_last_error?: string
  alert_last_sent_ms?: number
  /** A bot token or chat saved since the last alert was tried: the old
   *  outcome is forgotten and none is known yet. Read-only. */
  alert_untested?: boolean
  /** Whether a Gemini key is available, from the environment or this field. */
  gemini_key_set?: boolean
  /** True when GEMINI_API_KEY is set, which takes precedence over the field. */
  gemini_key_from_env?: boolean
  /** Write-only, like the bot token. */
  gemini_api_key?: string
  /** Whether a DeepSeek key is stored, and its first and last characters. */
  deepseek_key_set?: boolean
  deepseek_key_hint?: string
  /** Where the DeepSeek key is kept; absent when none is set. */
  deepseek_key_where?: SecretWhere
  /** Write-only: an empty string removes it. */
  deepseek_api_key?: string
  /** The same three for the Kimi platform key, and the write-only key. */
  kimi_key_set?: boolean
  kimi_key_hint?: string
  kimi_key_where?: SecretWhere
  kimi_api_key?: string
  /** The same three for the OpenRouter key (ADR-124), and the write-only key. */
  openrouter_key_set?: boolean
  openrouter_key_hint?: string
  openrouter_key_where?: SecretWhere
  openrouter_api_key?: string
  /** What happens when a session Caprock started hits its limit (ADR-090). */
  limit_action?: LimitAction
  /** The targets 'auto' tries, in order; unavailable ones are skipped. */
  limit_fallbacks?: ContinueTarget[]
  /** Take an automatically moved session back once its own window resets. */
  limit_return_after_reset?: boolean
  /** Settings → Agents → After an API error (ADR-105): type "continue" into a session
   *  Caprock started whose turn ended on a transient API error. On unless
   *  turned off. */
  resume_after_api_error?: boolean
  /** Settings → Agents → Sessions in one repository (ADR-123): sessions in one
   *  checkout see and message each other. On unless turned off. */
  neighbours?: boolean
  /** Settings → Agents → Sessions from other apps: the tools whose folders are not
   *  read for that card (GET /v1/other-apps). Absent on an older daemon. */
  other_apps_off?: string[]
  update_checks: boolean
  plan_kind: '' | 'flat' | 'metered'
  plan_label: string
  plan_usd_per_month: number
  /** The paid key, checked locally against the expiry it carries. */
  license_key?: string
  /** When each dashboard offer (star strip, Teams nudges, share
   *  prompt) was last answered: prompt id → Unix ms. PUT merges; 0 clears one. */
  prompts?: Record<string, number>
}

/** GET /v1/team-signal: distinct commit authors across the listed repositories. */
export interface TeamSignal { authors: number; repos: number; window_days: number; checked_ms: number }

export type AppUpdateMode = 'ask' | 'auto'

/** GET /v1/update/busy: sessions an app restart would interrupt (mid-turn, or waiting on a permission prompt). */
export interface UpdateBusy { working: number }

export interface UpdateStatus {
  enabled: boolean
  current: string
  latest?: string
  update_available: boolean
  command?: string
  /** The desktop app's upgrade command, when Homebrew's cask installed it. */
  app_command?: string
  url?: string
  checked_at?: number
  error?: string
  /** The published release's own description of what changed. */
  notes?: string
  /** The version `notes` describes — never assume it is `latest`. */
  notes_for?: string
}

export interface DailyStat { day: string; project: string; model: string; tokens_total: number; cost_usd: number; sessions: number }

export interface ToolCount {
  tool: string
  count: number
  /** Bytes this tool handed back, summed. Not tokens: a tool spends none — the
   *  turn that reads its output does — so a per-tool token figure could only
   *  be a turn's tokens divided up, which looks measured and is not. */
  bytes: number
}
export interface HistoryTotals { sessions: number; owned_sessions: number; turns: number; tool_calls: number; files_touched: number; cost_usd: number; avg_session_sec: number; days: number; unpriced?: Unpriced; background?: BackgroundUsage }
export interface Task { id: string; title: string; status: string; assignee: string; budget_usd: number; verify_rounds: number; cost_usd: number; created_at: number; updated_at: number }
// The live WS "task" frame carries the on-disk hive.Task (no cost_usd — that's
// computed for the REST TaskRow). Enough to drive the orchestration graph's
// node/edge state and animation; cost comes from the /v1/tasks snapshot.
export interface TaskFrame { id: string; title: string; status: string; assignee: string; budget_usd: number; verify_rounds_used: number; body: string }
/** One session that worked a task. The diff endpoint is keyed on a session id,
 *  so this is the bridge from a task card to what the worker actually changed. */
export interface TaskSession { session_id: string; cwd: string; from_ts: number; to_ts?: number }
/** One recorded `done_criteria` run — the evidence behind a green task. */
export interface TaskVerification { round: number; command: string; exit_code: number; output_path?: string; ts: number }
/** Where a task's work lives. Derived by the daemon, never stored: the branch and
 *  worktree are the same strings `git worktree add` was given. */
export interface TaskWork {
  branch?: string
  worktree?: string
  repo?: string
  sessions?: TaskSession[]
  verifications?: TaskVerification[]
}
export interface TaskDetail { task: Task; body: string; done_criteria?: string[]; work?: TaskWork }
export interface CreateTaskRequest { title: string; budget_usd?: number; done_criteria?: string[]; body?: string }
/** What a detected check proves; the templates ask for kinds, not commands. */
export type CheckKind = 'all' | 'test' | 'lint' | 'typecheck' | 'build'
/** One check command the repository declares (internal/projcheck). */
export interface DetectedCheck { command: string; kind: CheckKind; source: string }
/** GET /v1/hive/starter — what the Tasks templates prefill from. Answers with
 *  the runner off too. `checks` is found from the repo's files, never run. */
export interface TaskStarter { repo: string; checks: DetectedCheck[]; default_budget_usd: number }

/** What a range paid to re-send its own context: every turn re-reads the whole
 *  conversation before it does anything. Absent when nothing could be priced. */
export interface ContextTax { tax_usd: number; cost_usd: number; share: number; unpriced_tokens?: number }
/** GET /v1/glance — the all-time agent split and the bill by token type, for
 *  the Now screen's At a glance block. */
export interface Glance {
  agents: WeekAgent[]
  bill?: GlanceBill
  display: Record<string, string>
  /** The last `days` days against the `days` before them (all time only). */
  trend?: GlanceTrend
}
export interface GlanceBill { input_usd: number; output_usd: number; cache_write_usd: number; cache_read_usd: number; unpriced_tokens?: number }
/** One trend window: stored cost by model id, the bill, tool calls by tool, the agent split. */
export interface GlanceWindow { models: Record<string, number>; bill?: GlanceBill; tools: Record<string, number>; agents: WeekAgent[] }
export interface GlanceTrend { days: number; prior_from_ms: number; cut_ms: number; to_ms: number; prior: GlanceWindow; recent: GlanceWindow }

/** GET /v1/week/progress: tool calls read of all to read (`total` 0 until known). */
export interface WeekProgress { counting: boolean; done: number; total: number; elapsed_ms: number }

/** GET /v1/week — seven local days of what this machine's agents did, for the
 *  Week card. Nothing in it names a repository, a path, a prompt or a session
 *  title. `estimates` lists the fields a renderer must mark with "≈". */
export interface WeekDay { day: string; prs_opened: number; cost_usd: number; active: boolean }
/** One agent's main threads or subagents. `requests` is what the agent
 *  counted where it counts them (Cursor); `turns` leaves out usage records. */
export interface WeekAgent { agent: string; subagent: boolean; turns: number; requests?: number; cost_usd: number; sessions: number; threads?: number }
export interface WeekLoop {
  agent: string
  tool: string
  /** What the repeated call did: poll, input, command, edit, fetch, subagent, other. */
  kind: string
  calls: number
  first_ms: number
  last_ms: number
  /** What the loop paid to re-read context — an estimate; absent when unpriceable. */
  tax_usd?: number
  tax_priced_calls?: number
}
export interface Week {
  /** The named window asked for (`today`, `7d`, `30d`, `all`, or a year such as `2026`); absent for a week picked by its first day. */
  period?: string
  start: string
  end: string
  partial: boolean
  from_ms: number
  to_ms: number
  days: WeekDay[]
  /** Hand-run sessions: scheduled runs (started at a root or in the home directory itself) are left out of every figure. */
  sessions: number
  /** The scheduled runs left out. */
  scheduled_sessions?: number
  active_days: number
  turns: number
  cost_usd: number
  unpriced_turns?: number
  /** Every token: input, output, cache reads and writes. */
  tokens?: number
  models: { model: string; cache_read: number; cost_usd: number }[]
  prs_opened: number
  prs_merged: number
  /** Where the pull request counts came from: GitHub's record (as the Pipeline last read it), the agents' own commands, or both. */
  prs_source?: 'github' | 'agents' | 'both'
  merges_unresolved: number
  commits: number
  files_edited: number
  lines_added: number
  lines_removed: number
  ci_wait_ms: number
  tool_ms: number
  agents: WeekAgent[]
  loop?: WeekLoop
  biggest?: { agent: string; cost_usd: number; turns: number; active_days: number }
  tax?: ContextTax
  /** What the window's subagents on a pricier model than Haiku cost, against
   *  the same tokens on Haiku, at list prices: an estimate, present only when
   *  the difference is a dollar or more. */
  subagent_saving?: { models: string[]; cost_usd: number; haiku_usd: number; haiku: string }
  cost_per_merged_pr?: number
  estimates: string[]
  pricing_version?: string
}

/** One group of a tool's calls. Results, failures, bytes and trend are free:
 *  the daemon leaves them out without a licence. */
export interface DrillRow { key: string; calls: number; results?: number; failures?: number; bytes?: number; trend?: number[] }
export interface DrillHint { kind: 'failures' | 'output' | 'repeats'; key: string; text: string }
/** GET /v1/tools/drill: one tool's calls grouped by what they were about. */
export interface ToolDrill {
  tool: string
  kind: 'shell' | 'files' | 'web' | 'mcp' | 'other'
  group_by: string
  calls: number
  results?: number
  failures?: number
  bytes?: number
  rows: DrillRow[]
  other: number
  trend_from_ms?: number
  trend_width_ms?: number
  hints?: DrillHint[]
  range: string
}

/** Which Caprock hook events are registered in Claude Code's settings file. */
export interface HooksStatus { settings_path: string; shim_path: string; installed: string[] | null; missing: string[] | null; shim_exists: boolean }

/** One local day of /v1/stats/trends, up to the same time of day as now. */
export interface TrendDay {
  day: string
  cost_usd: number
  sessions: number
  turns: number
  tool_calls: number
  /** 0..1; absent with no input at all. */
  hit_rate?: number
  /** Median of the day's active 10-minute windows, $/h (whole day). */
  burn_usd_per_hour?: number
  /** Any priced turn that day, at any hour. */
  active: boolean
}

/** The Today cells' trends: the previous `days` days and today, cut at `cut_min`. */
export interface Trends {
  days: number
  /** Minutes after local midnight at which every day is cut. */
  cut_min: number
  /** Oldest first; the last entry is today so far. */
  series: TrendDay[]
  /** The median active 10-minute window of the previous days, as $/h. */
  burn?: { median_usd_per_hour: number; windows: number; days: number }
}

/** A stretch of hours of one repository's agent work (/v1/pipeline/agents). */
export interface RateSpan {
  cost_usd: number
  /** Active agent-hours: a session's clock hour with five or more priced calls (the burn's rule). */
  active_hours: number
  active_cost_usd: number
  /** Input, output, cache reads and writes; `active_tokens` the active hours' share. */
  tokens: number
  active_tokens: number
  /** Clock hours with any priced turn, however many agents ran in them. */
  wall_hours: number
  /** Local days with an active hour (the usual only). */
  days?: number
}

/** One local day of an agent team: distinct main sessions and subagents, by agent kind. */
export interface TeamDay {
  day: string
  sessions: number
  subagents: number
  by_kind?: Record<string, { sessions: number; subagents: number }>
  /** The most agents with a turn in one five-minute bucket. */
  peak: number
}

/** The Pipeline's agent figures for one repository (GET /v1/pipeline/agents). */
export interface RepoAgents {
  /** The window the usuals are set against, today excluded. */
  days: number
  rate: {
    /** The last 24 clock hours, the current one included. */
    last24: RateSpan
    /** The `days`×24 hours before them; absent with no active hour. */
    usual?: RateSpan
    /** The previous `days` local days, oldest first, then today so far. */
    series: (RateSpan & { day: string })[]
  }
  team: {
    /** Agents with a turn in the last ten minutes. */
    now: { sessions: number; subagents: number }
    peak_today: number
    /** The previous 30 local days, oldest first, then today so far. */
    series: TeamDay[]
  }
}

export interface History { range: string; totals: HistoryTotals; tools: ToolCount[]; daily: DailyStat[]; savings: Savings; summary: Summary; tax?: ContextTax }

/** Caprock Teams enrolment as the dashboard sees it (internal/team.View). No secret. */
export interface TeamView {
  team: string
  server: string
  /** The random person code this user's computers share (contract 1.3); absent on a pre-1.3 join. */
  person?: string
  joined_at: number
  report: boolean
  receive: boolean
  hide_email: boolean
  hide_branch: boolean
  hide_dir: boolean
  exclude: string[]
  last_sent?: number
  last_error?: string
  running: boolean
  /** Team rules on this computer now, and when they were last taken (unix ms). */
  rules: number
  rules_at?: number
  /** Current team memories on this computer; absent from an older daemon. */
  memories?: number
}

/** One approved team memory (contract 1.6). */
export interface TeamMemory {
  id: string
  kind: TeamMemoryKind
  title: string
  text: string
  /** Repository web addresses; absent: every repository. */
  repos?: string[]
  revision: number
  updated_at: number
}

export type TeamMemoryKind = 'decision' | 'convention' | 'finding'

/** One memory this user proposed, and what became of it. */
export interface TeamProposed {
  id: string
  /** The 2nd Brain memory it was made from. */
  memory: number
  title: string
  sent_at: number
  state: 'pending' | 'approved' | 'rejected'
  reason?: string
}

/** GET /v1/team/memories: the team's layer on this computer. */
export interface TeamShared {
  team: string
  receive: boolean
  memories: TeamMemory[]
  proposals: TeamProposed[]
}

/** What proposing a memory would send, before anything is. */
export interface TeamDraft {
  team: string
  server: string
  kind: TeamMemoryKind
  title: string
  text: string
  repo?: string
  /** Team memories it might replace. */
  current: TeamMemory[]
}

/** The form as sent. */
export interface TeamProposing {
  memory: number
  kind: TeamMemoryKind
  title: string
  text: string
  everywhere: boolean
  supersedes?: string
  base?: number
  /** What the form said it contradicts, sent as shown. */
  conflicts?: { memory: string; reason: string }[]
}

/** A team memory the form's words repeat, update or contradict (issue #1194). */
export interface TeamRival {
  memory: string
  title: string
  text: string
  class: 'same' | 'updates' | 'contradicts'
  reason?: string
}

/** `why`: nothing was compared (2nd Brain off, its daily limit, no agent, failed). */
export interface TeamRivals { found: TeamRival[]; why?: string }

/** The team rules a session was given at its start. */
export interface TeamGiven {
  team: string
  at: number
  /** Rules that did not fit. */
  left: number
  /** `text` only while the rule still says what the session was told. */
  rules: { title: string; text?: string; state: 'same' | 'changed' | 'gone' }[]
}

export type TeamPatch = Partial<Pick<TeamView, 'report' | 'receive' | 'hide_email' | 'hide_branch' | 'hide_dir' | 'exclude'>>

/** The next report to the Teams server (internal/team.Preview). */
export interface TeamPreview {
  summary: {
    buckets: number
    sessions: number
    repos: string[]
    cost_usd: number
    first_hour?: number
    last_hour?: number
    commits: number
    loops: number
    skipped: { personal: number; excluded: number }
  }
  pages: unknown[]
}

export interface Status {
  /** Present when the daemon is reading OpenCode; absent when it is not
   *  installed. This is what tells the UI whether an agent filter has
   *  anything to switch between — a session list or a day's summary cannot
   *  answer it, because either may legitimately be empty. */
  opencode?: { sessions: number; events: number; last_poll_ms?: number }
  /** Codex reports `unpriced` too: turns whose transcript never named a model,
   *  which therefore carry tokens but no cost. */
  codex?: { sessions: number; events: number; unpriced?: number; last_poll_ms?: number }
  /** DeepSeek Harness reports the same terms; absent when DSH has no sessions. */
  deepseek?: { sessions: number; events: number; unpriced?: number; last_poll_ms?: number }
  /** Google Antigravity's reader; absent while this computer has none of its conversations. */
  antigravity?: { sessions: number; events: number; last_poll_ms?: number }
  /** Hermes Agent's reader (ADR-069): sessions read, events stored, turns
   *  Hermes could not price, and how many sessions ran in the background
   *  (cron, a gateway chat). Absent when there is no Hermes database. */
  hermes?: { sessions: number; events: number; unpriced?: number; background?: number; last_poll_ms?: number }
  /** The Cursor editor reader (ADR-095): chats read, events stored, chats
   *  Cursor recorded a cost for. Absent without a Cursor database. */
  cursor?: { chats: number; events: number; priced_chats?: number; unpriced?: number; last_poll_ms?: number }
  /** Caprock Teams (ADR-120): present only on a computer that joined a
   *  Teams server with `caprock team join`. Absent, nothing of Teams shows. */
  teams?: TeamView
  version: string
  /** GOOS/GOARCH — what a bug report needs and nobody remembers to include. */
  platform?: string
  pid: number
  started_at: number
  uptime_s: number
  url: string
  data_dir: string
  /** The caprock binary the daemon runs from, as it survives an upgrade
   *  (a Homebrew keg path is given as its `bin` link): Settings → Use Caprock
   *  from your agents puts it in the MCP command (ADR-078). */
  executable?: string
  pricing: { version: string; source: string; fetched_at: string; user_override: boolean; models: number }
  ingest?: { files_known: number; lines_parsed: number; lines_malformed: number; lines_skipped: number; events_stored: number; events_deduped: number; backfill_done: boolean }
  /** True while any agent's first read of this computer has not ended;
   *  `ingest.backfill_done` speaks of Claude Code's alone. */
  reading_history?: boolean
  hooks?: HooksStatus
  /** The terminal error that stopped transcript ingest, when one happened.
   *  While this is set nothing new is being captured, however healthy the rest
   *  of the status looks. */
  ingest_error?: string
  /** How many of the events stored before the 0073 upgrade are in place, of
   *  how many; absent once all are. Until then older history is partial. */
  events_move?: { moved: number; total: number }
  /** The upgrade before migration `before` went on without the safety copy
   *  of the database: the disk had `free_bytes` of the `need_bytes` wanted, or
   *  `error` says what failed. No older Caprock opens the database again.
   *  Absent when the copy was made, or 30 days after the upgrade. */
  upgrade_copy_skipped?: { before: number; at: number; free_bytes?: number; need_bytes?: number; error?: string }
  /** Sessions the last stop of Caprock (or of the machine) cut off and nobody
   *  has continued yet; absent when there are none. */
  interrupted?: { stopped_at: number; ids: string[] }
  ui_built: boolean
  claude_available: boolean
  /** The user accepted Claude Code's one-time bypass warning, so a bypass
   *  session starts without it (ADR-041). Absent on older daemons. */
  claude_bypass_accepted?: boolean
  /** The Gemini CLI is on PATH, so the new-session dialog can offer it as an
   *  agent. Absent on daemons older than this feature. */
  gemini_available?: boolean
  /** Codex and OpenCode, found on the login shell's PATH or where their
   *  installers put them. Absent on daemons older than this feature. */
  codex_available?: boolean
  opencode_available?: boolean
  /** xAI's Grok Build CLI (ADR-046). Absent on older daemons. */
  grok_available?: boolean
  /** Nous Research's Hermes Agent CLI (ADR-069). Absent on older daemons. */
  hermes_available?: boolean
  /** Cursor's CLI, cursor-agent (ADR-095). Absent on older daemons. */
  cursor_available?: boolean
  /** The version of the OpenCode a new session would start ("2.0.26"),
   *  absent while the daemon has not asked it. OpenCode 1 and 2 take
   *  different flags, so a mode can become something different in each. */
  opencode_version?: string
  owned_active: number
  loop_k: number
  loop_t_minutes: number
  active_loops: number
  orchestration: boolean
  /** What the session handoff can speak for: repositories, and since when. */
  memory?: {
    repos: number; since?: string; held?: string
    /** The handoff experiment: the holdout in force, and how each group has done. */
    holdout_pct?: number
    served?: HandoffGroup
    withheld?: HandoffGroup
  }
  /** The queue directory in force, and the checkout its workers operate on.
   *  Absent when orchestration is off. */
  hive?: string
  repo?: string
  /** What `POST /v1/hive` would use if called with no body — the defaults the
   *  Tasks screen names in its confirmation. Present only while it is off. */
  suggested_hive?: string
  suggested_repo?: string
  events: number
  retention_days: number
  /** The Claude desktop app's own plan usage, when this machine has any. */
  desktop?: {
    five_hour_pct: number
    seven_day_pct: number
    at: number
    /** The app only writes while running, so an old reading describes the past. */
    stale: boolean
  }
  /** The sidebar's hint to turn Compress tool output on (ADR-093): the
   *  database's measured size and the saving estimated from `sample_rows` of
   *  the user's own tool calls, copied from the daily storage measurement.
   *  Absent while the switch is on, once anything is compressed, before the
   *  first measurement, and from older daemons. */
  compress_offer?: { db_bytes: number; est_saving_bytes: number; sample_rows: number; measured_at: number }
}

/** What Caprock keeps on disk: GET /v1/storage. The database composition is
 *  measured in the background and cached: a request that finds it a day old
 *  (or missing) starts a measurement and says `measuring`, and `database` is
 *  absent until the first one finishes. */
export interface StorageReport {
  data_dir: string
  total_bytes: number
  files: { name: string; bytes: number; dir?: boolean }[]
  database?: {
    page_size: number
    page_count: number
    free_pages: number
    tables?: { name: string; data_bytes: number; index_bytes: number }[]
    events: number
    payload_bytes: number
    oldest_ts: number
    agents: StorageSlice[]
    kinds: StorageSlice[]
    recent: StorageWindow[]
    older: StorageWindow[]
    /** Tool payloads by how they are stored (ADR-093). est_saving_bytes is an
     *  estimate from compressing sample_rows of the plain ones in memory. */
    compression?: StorageCompression
  }
  /** Compress tool output: the switch, and how far the background job is
   *  (cursor against target, payload bytes saved; lib/dbWork). */
  compression?: CompressionJob
  measured_at?: number
  measure_ms?: number
  /** A measurement is running; the figures are the previous one's. */
  measuring?: boolean
  error?: string
  reclaimable_bytes: number
  /** Free pages go back to the disk on their own while Caprock is idle
   *  (auto_vacuum INCREMENTAL); false until an older database's one VACUUM. */
  returns_free_space?: boolean
  /** An estimate, and named as one: see 03-contracts.md § Storage. */
  growth_bytes_per_day_est: number
  retention_days: number
}
export interface StorageCompression {
  rows: number
  stored_bytes: number
  plain_bytes: number
  eligible_rows: number
  eligible_bytes: number
  sample_rows: number
  sample_plain_bytes: number
  sample_stored_bytes: number
  est_saving_bytes: number
}
export interface StorageSlice { name: string; events: number; payload_bytes: number }
export interface StorageWindow { days: number; events: number; payload_bytes: number }

/** One directory the folder picker may offer. */
export interface BrowseEntry { name: string; path: string; repo: boolean }
export interface BrowseResponse { dir: string; parent: string; root: string; entries: BrowseEntry[] }
/** What a typed path is (GET /v1/browse/stat), held to the browse root: a 404 outside it. */
export interface BrowseStat { path: string; exists: boolean; is_dir: boolean; empty: boolean; parent_exists: boolean; guarded?: boolean; project_id?: number; project_name?: string }
/** A directory Caprock has already seen sessions run in. */
export interface RecentDir { dir: string; name: string; sessions: number; last_event_at: number }
/** Work or Personal on a folder (`GET /v1/folder-labels`, ADR-091); it covers the folders under it. */
export type FolderLabelKind = 'work' | 'personal'
export interface FolderLabel { dir: string; label: FolderLabelKind; updated_at: number }

/** `GET /v1/browse/repos`: what the daemon found under the default folder. */
export interface LocalRepos { root: string; home?: string; scanned_at: number; truncated?: boolean; repos: { name: string; path: string }[] }

/** One agent in the pickers (`GET /v1/agents/catalog`, ADR-046). */
export interface CatalogEntry {
  /** "claude", "grok", "custom:aider". */
  id: string
  label: string
  installed: boolean
  /** Installed, and nothing Caprock can see is missing. */
  ready: boolean
  /** The model its own config names. */
  default?: string
  /** The models its own files list; empty for Claude Code and Gemini CLI, whose lists the page keeps. */
  /** `refused`: Codex refused it on this sign-in in a session Caprock
   *  started; listed last, its label already says so. */
  models: { id: string; label: string; refused?: boolean }[]
  /** The reasoning efforts it takes at launch, lowest first (Claude Code's
   *  --effort, Codex's model_reasoning_effort); absent for an agent that
   *  takes none, or a computer on an older Caprock. */
  efforts?: string[]
  /** The effort every session of it starts at with none passed, from its own
   *  settings on that computer; absent when it depends on the model. */
  effort_default?: string
  /** That default per model id, where it depends on the model. */
  model_efforts?: Record<string, string>
  /** A model may be typed (OpenCode's provider/model). */
  typed_model?: boolean
  /** Caprock reads its sessions' turns and cost. */
  observed: boolean
  custom?: boolean
  /** A first message reaches it (a custom agent's args may have no {prompt}). */
  prompt: boolean
  setup?: { reason: 'not_installed' | 'no_provider' | 'signin'; text: string; command?: string; docs?: string }
}

export interface AgentCatalog { agents: CatalogEntry[]; home?: string }

/** A coding agent the user added by command (Settings → Agents). */
export interface CustomAgent { id?: string; name: string; command: string; args?: string[]; models?: string[] }

/** A saved prompt or command (ADR-051); see lib/saved.ts. */
export interface SavedPrompt {
  id: number
  kind: 'prompt' | 'command'
  name: string
  text: string
  /** Absent for every project. */
  project_id?: number
  project_root?: string
  project_name?: string
  sort: number
  created_at: number
  updated_at: number
}

/** What a saved prompt is made or changed from; project_id 0 is every project. */
export interface SavedDraft { kind: 'prompt' | 'command'; name: string; text: string; project_id: number }

/** Second Brain's node kinds (03-contracts.md § Second Brain): four memories, then three entities. */
export type BrainKind = 'note' | 'idea' | 'decision' | 'finding' | 'question' | 'topic' | 'person' | 'project'
/** `supersedes` goes from a newer decision to the older one it replaces; `mentions` from a memory to a named entity it names. */
export type BrainEdgeKind = 'relates' | 'follows' | 'contradicts' | 'part_of' | 'supersedes' | 'mentions'

/** Pocket in 2nd Brain (GET /v1/pocket, ADR-128 amended 2026-12-19). */
export interface PocketStatus {
  connected: boolean
  /** The pasted key's first and last characters. */
  hint?: string
  where?: SecretWhere
  connected_at?: number
  last_read_at?: number
  last_ok_at?: number
  last_error?: string
  /** Pocket no longer takes the key: reads wait for a new one. */
  key_refused?: boolean
  reading?: boolean
  last_added?: number
  /** Pocket recordings 2nd Brain holds now. */
  memories: number
  /** Recordings ever read; of them, how many were left out as noise, and why. */
  read: number
  skipped: number
  skipped_by?: Partial<Record<OmiSkipReason, number>>
  /** The 2nd Brain project Pocket recordings are filed under: "Pocket". */
  project: string
  /** The only host Caprock calls for Pocket: public.heypocketai.com. */
  host: string
}

/** Omi in 2nd Brain (GET /v1/omi, ADR-128). */
export interface OmiStatus {
  connected: boolean
  /** How it is connected: Omi's sign-in, or a pasted Omi MCP key. */
  auth?: 'oauth' | 'key'
  /** A pasted key's first and last characters. */
  hint?: string
  where?: SecretWhere
  connected_at?: number
  last_read_at?: number
  last_ok_at?: number
  last_error?: string
  /** Omi no longer takes the sign-in or key: reads wait for a new connect. */
  sign_in_again?: boolean
  reading?: boolean
  last_added?: number
  /** Omi memories 2nd Brain holds now. */
  memories: number
  /** Omi memories ever read; of them, how many were left out as noise, and why. */
  read: number
  skipped: number
  skipped_by?: Partial<Record<OmiSkipReason, number>>
  /** The 2nd Brain project Omi memories are filed under: "Omi". */
  project: string
  /** The only host Caprock calls for Omi: api.omi.me. */
  host: string
  client_id: string
  /** Omi conversations and to-dos, read only while switched on. */
  more: OmiMore
}

export interface OmiMore {
  on: boolean
  /** Switching them on takes Omi's consent page again. */
  needs_sign_in?: boolean
  error?: string
  /** Conversations 2nd Brain holds now; how many were read, and left out as noise. */
  conversations: number
  read: number
  skipped: number
  skipped_by?: Partial<Record<OmiSkipReason, number>>
  tasks_open: number
  tasks_done: number
}

/** The Omi conversation behind a memory (GET /v1/omi/conversations/{memory}). */
export interface OmiConversation {
  title: string
  /** Omi's whole summary; the memory holds its start. */
  overview: string
  category?: string
  started_at?: number
  finished_at?: number
  /** One page of what was said, read from Omi when asked and kept nowhere. */
  transcript: string
  next_cursor?: string
  transcript_error?: string
}

/** A wearable whose export 2nd Brain reads (POST /v1/brain/imports). */
export type ImportSource = 'limitless' | 'bee'

/** What one export file did, by source. */
export interface BrainImportResult {
  sources: Partial<Record<ImportSource, { added: number; updated: number; unchanged: number; deleted: number; skipped: number }>>
}

/** One Omi to-do (GET /v1/omi/tasks). */
export interface OmiTask {
  id: number
  description: string
  completed: boolean
  created_at?: number
  due_at?: number
  completed_at?: number
  /** The GitHub issue the user made from it. */
  issue?: { repo: string; number: number; url: string }
}

/** Why something of Omi's was read but not kept (store.OmiSkip*). */
export type OmiSkipReason = 'background' | 'locked' | 'removed' | 'outdated' | 'activity' | 'short' | 'duplicate'

/** How a started Omi sign-in is going. */
export interface OmiFlow {
  status: 'pending' | 'ok' | 'error' | 'expired'
  error?: string
}

/** One node of Second Brain: a memory, or a topic, person or project it hangs off. */
export interface BrainNode {
  /** The oldest imported source's vault, when present. */
  vault?: string
  /** The service outside Caprock it was imported from (ADR-128): an Omi memory, an Omi conversation's summary, a wearable's export, or a Pocket recording's summary. */
  imported_from?: 'omi' | 'omi_conversation' | 'limitless' | 'bee' | 'pocket'
  id: number
  kind: BrainKind
  title: string
  /** Empty in a graph read unless asked for; the node's own read carries it. */
  summary: string
  /** Where it was taken from; empty for a line typed into the quick capture. */
  source: { session_id?: string; event_id?: number; ts?: number; project?: string }
  manual: boolean
  pinned: boolean
  run_id?: number
  created_at: number
  updated_at: number
  /** Edges in the graph read that touch it. */
  degree?: number
  /** In a search: how well it matched, higher first (title above summary above a close match). */
  rank?: number
  /** In a search: some word matched only a word a typo or an ending away. */
  close?: boolean
  /** English search keywords the extraction gave it; none on older memories. */
  keywords?: string[]
  /** The newest memory that supersedes it: it is no longer current. */
  superseded_by?: number
  /** On an entity a read named: what it is. Its keywords are then its other names. */
  entity_type?: 'person' | 'product' | 'company' | 'project' | 'service'
  /** The open conflicts it is in, each with the other memory: another current decision says otherwise. */
  conflicts?: BrainConflictRef[]
}

/** An open conflict a memory is in: what clashes, and the other memory. */
export interface BrainConflictRef {
  id: number
  reason: string
  with: { id: number; kind: BrainKind; title: string; summary: string; project?: string; created_at: number }
}

/** Two decisions that cannot both hold (GET /v1/brain/conflicts); `a` is the older id. */
export interface BrainConflict {
  id: number
  a: BrainNode
  b: BrainNode
  reason: string
  state: 'open' | 'resolved' | 'dismissed'
  /** The memory kept, once resolved. */
  kept?: number
  /** Why it was dismissed, when said. */
  note?: string
  run_id?: number
  found_at: number
  closed_at?: number
  /** Its place in line: when the use that queued its old decision happened, else when found. */
  used_at?: number
}

/** POST /v1/brain/conflicts/{id}/draft: a rule the reader wrote, or none and why. */
export interface BrainRuleDraft {
  title: string
  summary: string
  drafted: boolean
  why?: 'off' | 'no_reader' | 'limit' | 'failed'
}

export interface BrainEdge { from: number; to: number; kind: BrainEdgeKind; weight: number }

export interface BrainGraph {
  nodes: BrainNode[]
  edges: BrainEdge[]
  total: number
  /** In a sample: the projects it was drawn from, most memories first. */
  projects?: { project: string; count: number }[]
  /** In a search: its words, folded, and the close words that matched them, to highlight (lib/brainsearch.ts). */
  terms?: string[]
  /** In a search: some returned memory is a close match. */
  close?: boolean
}

/** A node's neighbour and the edge between them; `out` when the edge leaves the node asked about. */
export interface BrainLink { node: BrainNode; kind: BrainEdgeKind; out: boolean; weight: number }

/** What GET /v1/brain/handoff says a new session in a project is handed (03-contracts.md § Second Brain). */
export interface BrainHandoffView {
  project: string
  /** The current decisions, newest first, handed before the memories. */
  decisions?: BrainNode[]
  /** The memories, with summaries, in the order the handoff carries them. */
  memories: BrainNode[]
  /** How many memories it may carry, and the runes they share. */
  max: number
  budget: number
  /** How many decisions it may carry, and the runes they share. */
  decisions_max?: number
  decisions_budget?: number
  /** Whether a session opening there now would be served a handoff at all. */
  served?: {
    /** Settings → 2nd Brain → Memory between sessions. */
    on: boolean
    /** When the passage it would be handed was written, unix ms; absent when none is recent enough. */
    left_off_at?: number
    /** The share of new sessions held back at random to measure the handoff. */
    holdout_pct: number
  }
}

export interface BrainVault {
 id: number; name: string; path: string; agents: boolean; notes: number
 scanned_at?: number; scan_ms: number; error?: string; created_at: number
}

/** A file a copy of 2nd Brain left alone: edited by the user since Caprock wrote it, or never Caprock's (ADR-117). */
export interface BrainCopyKept { path: string; why: 'edited' | 'not_caprock' }

/** A copy of 2nd Brain kept as Markdown in a folder the user picked (ADR-117). */
export interface BrainCopy {
  id: number; dir: string; subfolder: string; on: boolean; personal: boolean
  written_at?: number; memories: number; kept: BrainCopyKept[]; error?: string; created_at: number
}

/** What one write of a copy did. */
export interface BrainCopyResult {
  memories: number; index: number; written: number; unchanged: number; removed: number
  kept: BrainCopyKept[]; ms: number
}
export interface BrainNoteSource {
 vault_id: number; vault: string; path: string; title: string; aliases?: string[]; excerpt: string; mtime: number
}
/** One agent's registration of `caprock mcp` (GET /v1/mcp/agents, ADR-078). */
export interface McpAgent {
  agent: 'claude' | 'codex' | 'gemini' | 'grok' | 'cursor' | 'openclaw'
  name: string
  state: 'not_installed' | 'not_connected' | 'connected' | 'different'
  /** What the agent's config starts, when caprock is registered. */
  command?: string
  config?: string
  /** Claude Code only: each added subscription's own registration (ADR-048). Connect and Disconnect follow them. */
  subscriptions?: { id: string; label: string; state: 'not_connected' | 'connected' | 'different' }[]
}
export interface McpAgents {
  /** The caprock path Connect registers. */
  executable?: string
  /** Why Connect would refuse that path (a temporary location). */
  unstable?: string
  agents: McpAgent[]
}
/** One 2nd Brain across the user's computers (ADR-118; GET /v1/brain/sync). */
export interface BrainSyncStatus {
  on: boolean
  self: { id: string; name: string }
  /** This computer's home, when another computer reaches it. */
  home?: { device: string; name: string; last_heard?: number; stale: boolean; memories: number; picked: boolean }
  /** The computers that reach this one; any may be the home. */
  homes: { device: string; name: string }[]
  /** The computers this one links: the home's side. */
  readers: {
    machine: string
    name: string
    peer?: string
    /** not_shared: linked, and not chosen to hold the brain; paused: it shared before there was a choice. */
    state: 'sharing' | 'off' | 'other_home' | 'old' | 'offline' | 'error' | 'not_shared' | 'paused'
    /** Memories from here are on it, shared with now or not. */
    has_copy?: boolean
    home_name?: string
    error?: string
    last_ok?: number
    sent: number
    taken: number
  }[]
}

export interface BrainStatus {
  notes?: number
  memories: number
  manual: number
  projects: { project: string; count: number }[]
  auto?: BrainAutoStatus
  /** The database file, resolved by the daemon from its data directory; absent without one. */
  db_path?: string
}

/** The automatic extraction's state; absent from a daemon without it (03-contracts.md § Second Brain). */
/** GET /v1/brain/backup: 2nd Brain's end-to-end encrypted cloud backup (ADR-119). */
export interface BrainBackupStatus {
  on: boolean
  /** A recovery key was made and shown; the backup waits for "I saved it". */
  pending: boolean
  has_key: boolean
  key_where: { kind?: string; path?: string; note?: string }
  last_at?: number
  last_id?: string
  last_size?: number
  checked_at?: number
  error?: string
  error_at?: number
  /** The host the ciphertext goes to (caprock.dev). */
  server: string
  min_gap_hours: number
  /** 2nd Brain Cloud, which uploads and cloud sync need; absent from an older daemon. */
  cloud?: BrainCloudStatus
}

/** 2nd Brain Cloud, the paid subscription, as the daemon last heard it from caprock.dev (ADR-119, amended 2026-11-30). */
export interface BrainCloudStatus {
  active: boolean
  /** Stripe's word: active, past_due, canceled… */
  status?: string
  period?: 'month' | 'year' | ''
  /** The end of the paid period, unix seconds: the renewal, or the last day when cancel_at_period_end. */
  renews_at?: number
  cancel_at_period_end?: boolean
  ended_at?: number
  /** The server's real date, unix seconds: ended_at + 90 days, then the copies are deleted from the cloud only. Never shown: users are promised restore_promised_until. */
  restore_until?: number
  /** The date the app shows, unix seconds: ended_at + 30 days, the minimum promised (ADR-119, amended 2026-11-30). */
  restore_promised_until?: number
  /** Stripe's customer portal, when the site has one. */
  manage_url?: string
  on_sale: boolean
  has_token: boolean
  checked_at?: number
  /** Subscribe was clicked within the hour and the payment has not arrived. */
  waiting?: boolean
  error?: string
  sync_at?: number
  sync_error?: string
  /** The other computers of this brain seen in the cloud. */
  sync_computers?: number
}

export interface BrainBackupRemote { id: string; size: number; uploaded?: string }

export interface BrainBackupListing { backups: BrainBackupRemote[]; used_bytes?: number; max_bytes?: number }

export interface BrainBackupRestore {
  removed: number
  added: number
  kept: number
  edges: number
  skipped: number
  /** The local copy of the brain taken before the restore. */
  before: string
  kept_key: boolean
}

export interface BrainAutoStatus {
  /** The user has answered the question; until then it never runs. */
  chosen: boolean
  /** Turned on. */
  on: boolean
  /** On, so it reads; no licence is needed (Second Brain is free). */
  enabled: boolean
  /** Claude Code is installed (one reader of several, ADR-103). */
  claude_found: boolean
  /** The agent the reads go through: claude, codex, cursor or gemini; `''`
   *  when none can. Absent from a daemon before ADR-103 (claude). */
  reader?: BrainReaderId | ''
  /** Read with: `auto` or the chosen agent. */
  reader_setting?: 'auto' | BrainReaderId
  /** There is an agent to read with. */
  reader_found?: boolean
  /** One sentence naming what reads need while they cannot work; absent while they do. */
  reader_problem?: string
  /** Every agent Read with offers, installed or not. */
  readers?: BrainReaderOption[]
  /** The user's own API (ADR-138), set up or not; absent from an older daemon. Never its key. */
  api?: { url: string; host: string; local?: boolean; model: string; key_set: boolean; key_where?: SecretWhere }
  /** The model the reader is asked for; `''` is its CLI's own default. */
  model: string
  daily_tokens: number
  /** The most calls a rolling day whose agent reports no tokens (Cursor), and those made in the last 24 hours. */
  daily_reads?: number
  no_usage_reads?: number
  /** Whether the reader in use reports its tokens. */
  usage_reported?: boolean
  /** Tokens the reads used in the last 24 hours. */
  spent: number
  running: boolean
  /** Sessions waiting to be read: those that ended in the recent window,
   *  or every one in reach once `read_older` is on. */
  pending: number
  /** The recent window in days: only sessions that ended in it are read by
   *  themselves (ADR-063, amended 2026-12-01). Absent from an older daemon. */
  window_days?: number
  /** Whether the unread sessions older than the window are read too. */
  read_older?: boolean
  /** Unread sessions in reach that ended before the window (counted to
   *  10,000, `older_truncated` past that); not a backlog. */
  older?: number
  older_truncated?: boolean
  since?: number
  backfill_since?: number
  last_wake?: number
  /** When the next wake is due, unix ms; absent while off. At or before now
   * just after turning on (the first wake starts at once) or while one runs. */
  next_wake?: number
  last_error?: string
  recent: BrainRun[]
  /** The session being read right now, while a read runs. */
  reading?: BrainReading
  /** The progress through every session in reach, while on. */
  build?: BrainBuild
  /** What claude reported the reads in the last 24 hours cost, in US dollars at API list price. */
  spent_usd?: number
  /** Where the build is. */
  stage?: BrainStage
  /** When the newest read that kept something finished, unix ms. */
  last_read?: number
  /** Memories added since the daemon's local midnight, by hand or read. */
  new_today?: number
  /** The graph's topics, and the links between its nodes. */
  topics?: number
  links?: number
  /** How the memories reach agents: new sessions handed some with the handoff. */
  handoff?: BrainHandoff
  /** The agents whose sessions a read went through in the last 24 hours, most sessions first: the card's faces. */
  agents_24h?: BrainAgentRead[]
  /** A catch-up's progress while one has reads left (`skipped` first, then
   *  `backfill`); null (or absent, from an older daemon) otherwise. */
  catch_up?: BrainCatchUp | null
  /** The re-tag of memories without keywords, while some wait and it is on:
   * `done` given keywords, `total` that plus those waiting. */
  retag?: { done: number; total: number }
  /** The names backfill (ADR-112, amended 2026-11-29) while memories wait
   *  for it and the extraction is on: `done` of `total` memories read for
   *  names, `found` the entities named, `waiting` why it is not running now
   *  (`off`, `night`, `busy`, `limit`; absent when it may). It runs between
   *  `quiet_from` and `quiet_to`, local hours. */
  names?: BrainNames
  /** Settings → Find names in older memories; on unless turned off. Absent from an older daemon. */
  names_on?: boolean
  /** The last week's use of what 2nd Brain brought sessions. Absent from an older daemon. */
  use?: BrainUse
  /** Folders whose sessions are never read (Settings → Second Brain); their
   *  projects are left out of the graph, search and the handoff unless opened
   *  by name. `[]` when none; absent from an older daemon. */
  exclude?: string[]
  /** Sessions started with `automation: true` in the last 24 hours, which
   *  were skipped unread. Absent from an older daemon. */
  automation_24h?: number
}

/** The names backfill's progress (03-contracts.md § 2nd Brain, *Names backfill*). */
export interface BrainNames {
  done: number
  total: number
  found: number
  waiting?: 'off' | 'night' | 'busy' | 'limit' | string
  quiet_from: number
  quiet_to: number
}

/** One kind of injection over the window: how many went, were judged, were used, and their memories. */
export interface BrainUseKind { injections: number; judged: number; used: number; memories: number; memories_used: number }

/** What prompt recall and the handoff brought in the last 7 days and how
 *  much agents used, and per agent the sessions that called Caprock's tools. */
export interface BrainUse {
  since: number
  prompt: BrainUseKind
  handoff: BrainUseKind
  /** What came back after a compaction; absent from an older daemon. */
  compact?: BrainUseKind
  brought: number
  used: number
  mcp_sessions: { agent: string; sessions: number }[]
}

/** What a catch-up is reading: `backfill` the sessions from before the yes
 *  a backfill reached back to; `skipped` the text earlier reads skipped. */
export type BrainCatchUpKind = 'backfill' | 'skipped'

/** A catch-up's progress (03-contracts.md § Second Brain): reads done of
 *  all, and an estimate of the days left at the daily limit (absent before
 *  any read was measured). */
export interface BrainCatchUp {
  kind: BrainCatchUpKind | string
  done: number
  total: number
  truncated?: boolean
  days_left?: number
}

/** One local day of the reads (GET /v1/brain/spend). */
export interface BrainDaySpend {
  day: string; start: number; tokens: number; cost_usd: number; reads: number
  /** The day's tokens by project, keyed as `BrainProjectSpend` is, most
   *  first; they add up to `tokens`. Absent from an older daemon. */
  projects?: BrainDayProject[]
}

/** One project's tokens on one day; `retag` the re-tag batches. */
export interface BrainDayProject { project: string; retag?: boolean; tokens: number }

/** One project's share of the reads over the window; `retag` marks the one
 *  row that is no project: the batches that gave older memories keywords. */
export interface BrainProjectSpend { project: string; retag?: boolean; reads: number; tokens: number; cost_usd: number; memories: number }

/** GET /v1/brain/spend: what the reads spent per day and per project, the
 *  daily limit, and the last 24 hours of the reads and of Claude Code's
 *  recorded sessions (the reads not among them). */
export interface BrainSpend {
  days: BrainDaySpend[]
  projects: BrainProjectSpend[]
  daily_tokens: number
  spent_24h: number
  claude_tokens_24h: number
}

/** One agent whose sessions Second Brain read: distinct sessions, and when the newest read finished (unix ms). */
export interface BrainAgentRead { agent: string; sessions: number; last_at: number }

/** Where a build is (03-contracts.md § Second Brain). `no_reader`: no agent
 *  to read with; `failing`: the reader's last calls all failed;
 *  `no_claude` is an older daemon's `no_reader`. */
export type BrainStage = 'off' | 'no_reader' | 'no_claude' | 'failing' | 'limit' | 'extracting' | 'linking' | 'waiting' | 'up_to_date'

/** What 2nd Brain can read with: an agent (ADR-103), or `api`, the user's own OpenAI-compatible API (ADR-138). */
export type BrainReaderId = 'claude' | 'codex' | 'cursor' | 'gemini' | 'api'

/** One agent as Read with lists it. */
export interface BrainReaderOption {
  id: BrainReaderId
  label: string
  installed: boolean
  /** Its sessions in the last 30 days, which Auto ranks by. */
  sessions_30d: number
  /** The model the reads ask it for; `''` is its CLI's default. */
  model: string
  reports_tokens: boolean
  reports_cost: boolean
  /** Its last calls all failed. */
  failing?: boolean
}

/** New sessions handed Second Brain memories with their handoff, last 24 hours and in all. */
export interface BrainHandoff {
  /** Settings → 2nd Brain → Memory between sessions is on: new sessions are handed anything at all. */
  on: boolean
  sessions_24h: number
  memories_24h: number
  sessions: number
  memories: number
  /** Settings → Bring matching memories into my prompts is on (ADR-111). Absent from an older daemon. */
  recall_on?: boolean
  /** Prompts that brought memories, and how many memories, last 24 hours and in all. */
  prompts_24h?: number
  prompt_memories_24h?: number
  prompts?: number
  prompt_memories?: number
}

/** The session the extraction is asking claude about (03-contracts.md § Second Brain). */
export interface BrainReading {
  session_id: string
  /** Its own name, else its first prompt, clipped. */
  title?: string
  agent?: string
  project?: string
  /** When the session last did something, and when this read began; unix ms. */
  last_event_at?: number
  started_at: number
  /** claude is asked for memories (extracting), then they are stored and linked (linking). */
  phase?: 'extracting' | 'linking'
  /** Passages of the session's prose sent. */
  passages?: number
}

/** How far the extraction has got through the sessions in reach. */
export interface BrainBuild {
  /** The start of what is in reach, unix ms. */
  from: number
  /** Read plus waiting. */
  sessions: number
  read: number
  /** What the reads of those sessions kept. */
  memories: number
  truncated?: boolean
  /** Per project, most sessions first, at most 12. */
  sources: { project: string; read: number; pending: number; memories: number }[]
}

/** One read of one session. */
export interface BrainRun {
  id: number
  session_id: string
  status: 'ok' | 'failed' | 'skipped'
  model?: string
  tokens_in: number
  tokens_out: number
  cost_usd: number
  nodes: number
  error?: string
  finished_at: number
  project?: string
  /** The session's own name (or first stored prompt) and agent. */
  title?: string
  agent?: string
  /** The agent the read went through; absent on a read from before ADR-103 (claude). */
  reader?: string
  /** The agent reported no tokens for it: 0, not an estimate. */
  no_usage?: boolean
}

/** What a backfill would read: an estimate, from the transcript's length. */
export interface BrainEstimate {
  sessions: number
  tokens_estimate: number
  days_estimate: number
  daily_tokens: number
  truncated?: boolean
}

export interface BrainSettings {
  auto?: boolean
  daily_tokens?: number
  model?: string
  /** Replaces the folders never read; `[]` clears the list. */
  exclude?: string[]
  /** Read with: `auto` or an agent (ADR-103). */
  reader?: 'auto' | BrainReaderId
  /** The user's own API: `url: ''` removes it and its key; an address on another host drops the key. */
  api?: { url?: string; key?: string }
  /** A model per agent other than Claude Code; `''` goes back to its CLI's default. */
  models?: Partial<Record<Exclude<BrainReaderId, 'claude'>, string>>
  /** The daily limit of reads whose agent reports no tokens. */
  daily_reads?: number
  /** The names backfill on or off. */
  names?: boolean
  /** Read the sessions older than the recent window too, newest first, within the same daily limit. */
  read_older?: boolean
}

/** One name GET /v1/brain/dictation answers: a named entity or a person. */
export interface BrainDictationName {
  name: string
  type: string
  /** How many memories name it. */
  uses: number
  /** A memory of the asked project names it. */
  here?: boolean
}

/** What POST /v1/brain/nodes takes: text (or a title), or an assistant note by its event id. */
export interface BrainDrop {
  text?: string
  title?: string
  summary?: string
  kind?: BrainKind
  event_id?: number
  session_id?: string
  project?: string
  topics?: string[]
  pinned?: boolean
}

export interface BrainFilterQuery { q?: string; project?: string; since?: number; until?: number; limit?: number; sample?: number; summaries?: boolean }

/** One thing saved for later from the phone or the machine (03-contracts.md § Inbox). */
export interface InboxItem {
  id: number
  text: string
  /** Absolute paths under the daemon's inbox directory. */
  files: string[]
  /** Absent for the Inbox itself, no project. */
  project_id?: number
  project_root?: string
  project_name?: string
  /** The paired device's name; absent when saved on the machine. */
  from_device?: string
  created_at: number
}

/** What POST /v1/inbox takes: text and/or files (base64), to a project or the Inbox (0). */
export interface InboxDraft {
  text: string
  project_id?: number
  files?: { name: string; type: string; data: string }[]
}

/** The agents that have subscriptions (ADR-048). */
export type SubscriptionAgentId = 'claude' | 'codex'

/** The agents GET /v1/subscriptions lists: those with sign-ins, and OpenCode
 *  while an OpenRouter key is set — its own setup and OpenRouter, nothing to
 *  add or sign in to (ADR-125). */
export type SubscriptionListAgentId = SubscriptionAgentId | 'opencode'

/** One plan window as last reported for a subscription. */
export interface SubscriptionWindow {
  window: 'five_hour' | 'seven_day'
  used_percentage: number
  /** Unix seconds. */
  resets_at: number
  /** Unix ms. */
  observed_at: number
}

/** How one sign-in is paid for, as the user stated it. */
export interface SubscriptionPlan { kind: 'flat' | 'metered'; label?: string; usd_per_month?: number }

/** A sign-in to Claude Code or Codex (ADR-048). `id` is "default" for the
 *  user's own, and `default` is true for it alone (the name predates Make
 *  default). `preferred` is the one new sessions start on when none is picked. */
export interface Subscription {
  id: string
  agent: SubscriptionListAgentId
  label: string
  default: boolean
  preferred?: boolean
  /** Its own plan; absent means the main plan (Settings) stands for it. */
  plan?: SubscriptionPlan
  dir: string
  env_var?: string
  signed_in: boolean
  account?: string
  /** The plan Claude Code's .claude.json names for this sign-in ("Team
   *  Premium", "Ultra"): offered to the user to confirm, never applied.
   *  Absent from a daemon older than it, or when it names none. */
  suggested_plan?: string
  /** The agent's own sign-in for this directory, typed into a shell tab, never run by Caprock. */
  login_command: string
  /** The agent's own sign-out for an added one's directory, typed the same
   *  way: how its credential leaves the Keychain or keyring before removal. */
  logout_command?: string
  /** macOS: the Keychain item an added Claude Code one's sign-in is kept in.
   *  Named so the user can find it; Caprock never opens it. */
  keychain_item?: string
  windows: SubscriptionWindow[]
  sessions_7d: number
  cost_7d_usd: number
  /** That week's turns with no price (a model the pricing table has no row
   *  for, such as one picked on OpenRouter): cost_7d_usd leaves them out.
   *  Absent when there are none, or from a daemon older than it. */
  unpriced_turns_7d?: number
  /** Sessions Caprock started that are running on it. */
  running: number
  created_at?: number
  /** Set on an entry that is not a sign-in but a model provider Claude Code
   *  runs on with the user's own key ("deepseek", id "deepseek"): offered in
   *  the pickers, never renamed, removed, made the default or counted;
   *  "kimi" (id "kimi") is the same for Kimi (ADR-090), "openrouter" (id
   *  "openrouter") for OpenRouter (ADR-124), listed under Codex and OpenCode
   *  too (ADR-125). */
  provider?: 'deepseek' | 'kimi' | 'openrouter'
}

export interface SubscriptionsResponse {
  agents: {
    agent: SubscriptionListAgentId; label: string; installed: boolean; subscriptions: Subscription[]
    /** Credential variables the login shell sets that a session on an added
     *  subscription runs without, so it runs on its own sign-in. Names only. */
    ignored_env?: string[]
  }[]
  home?: string
}

/**
 * How an owned session's program ended (GET /v1/agents/{id}/exit,
 * internal/agents ExitReport).
 */
/**
 * Who macOS asks about for a session (GET /v1/sessions/{id}/privacy,
 * ADR-106): the entry System Settings lists, such as "Caprock Terminal" or a
 * Claude Code version like "2.1.332". `live` is false when it is the helper
 * beside the daemon rather than read from the running process.
 */
export interface SessionPrivacy {
  name: string
  program?: string
  reveal?: string
  live: boolean
}

export interface AgentExit {
  session_id: string
  /** Which coding agent it was; absent when only the store remembers it. */
  agent?: string
  code: number
  /** Ended within 15 s of its start with nothing typed into it: it never really started. */
  early: boolean
  /** Nobody asked it to end: a signal or a non-zero code, not stopped by Caprock, not early (lib/endedAgent.ts). */
  unexpected?: boolean
  /** Somebody ended it on purpose (End on a phone, in another window, a stop signal): its tabs close (lib/endedTabs.ts). Kept in memory only. */
  stopped?: boolean
  ran_ms: number
  /** The last lines its screen showed, plain text. */
  tail: string
  at: number
  /** The request that started it, for Try again; absent when this daemon did not start it. */
  retry?: SpawnRequest
  /** The program that ran, as the background service resolved it. */
  binary?: string
}

/** How long Claude Code keeps a transcript before deleting it (GET /v1/claude/retention). */
export interface Retention {
  /** The period applied: the setting, or Claude Code's default (30). */
  days: number
  /** Whether ~/.claude/settings.json names a period. */
  set: boolean
  /** Unset, or 90 days or fewer: the Lifetime screen offers to keep them. */
  offer: boolean
  /** What keepTranscripts writes. */
  keep_days: number
  /** Why the settings file could not be read (not valid JSON, say). */
  error?: string
}

export interface SpawnRequest {
  /** Which coding agent to launch: "claude" (default), "codex", "opencode",
   *  "gemini", "grok" or a custom one ("custom:<id>"). They take different
   *  flags, so the daemon builds the argv per agent. A resume is continued in
   *  the agent that ran the session, whatever this says. */
  agent?: string
  cwd?: string; chat?: boolean; create?: boolean; worktree?: string
  /** The branch a new worktree starts from (HEAD when absent); with
   *  worktree_pull it is fetched from its remote first. */
  worktree_base?: string; worktree_pull?: boolean
  /** Start the new worktree at GitHub pull request N's head (refs/pull/N/head, fetched from the remote) instead of a branch. */
  worktree_pr?: number
  model?: string; permission_mode?: string; args?: string[]
  /** The reasoning effort to start at, one of the catalog entry's `efforts`;
   *  absent for the agent's own default. Claude Code and Codex only. */
  effort?: string
  /** The model Claude Code's subagents run on (CLAUDE_CODE_SUBAGENT_MODEL):
   *  `haiku`, `sonnet` or `opus`; absent to follow the session. Claude Code only. */
  subagent_model?: string
  /** The sign-in to run on (ADR-048): a subscription id, "default" for the
   *  user's own, or absent for the one made the default in Settings →
   *  Subscriptions. Claude Code and Codex only; a resume keeps its own. */
  subscription?: string
  /** Continue an existing conversation instead of starting a new one. Caprock
   *  cannot type into a process it did not start, so picking a session up
   *  means starting a second one on the same history. */
  resume?: string
  /** Branch rather than continue: a new session id for the copy, leaving the
   *  original alone. Needed when the session being picked up is still
   *  running, or both would write one transcript between them. */
  fork?: boolean
  /** The first message, sent as the session starts — a relay's brief, which
   *  the user has read and may have edited. Ignored on a resume. */
  prompt?: string
  /** The session this new one carries on (a relay). The folder defaults to
   *  that session's when `cwd` is left out. */
  relay_from?: string
  /** One prompt, N attempts (ADR-052): 2 to 4 sessions, one new copy each
   *  (`<worktree>-1` …), the same first message; needs `worktree`. */
  attempts?: number
  /** Also open the session as a tab in the computer's app, in the background (§ Open tabs). */
  open_tab?: boolean
}

/** What POST /v1/agents answers; the attempt fields only for `attempts` > 1. */
export interface SpawnResult {
  session_id: string
  cwd: string
  session_ids?: string[]
  attempt_group?: string
  /** Why an attempt after the first did not start; the ones before it run. */
  error?: string
}

/** What one attempt's copy changed since the commit the group started from. */
export interface AttemptChanges { files: number; additions: number; deletions: number; binary?: number }

/** One attempt as GET /v1/attempts/{group} returns it. */
export interface AttemptView {
  session_id: string
  group_id: string
  n: number
  total: number
  base?: string
  base_commit?: string
  created_at: number
  session: Session & { exit_code?: number; worked_at?: number }
  stats: Stats
  changes?: AttemptChanges
  changes_error?: string
}

export interface AttemptsResponse { group: string; base?: string; attempts: AttemptView[] }

/**
 * The device token, for a dashboard being read from a tablet.
 *
 * On the machine itself this is always empty and nothing changes: loopback
 * needs no token, and the daemon does not ask for one. A device on the local
 * network gets one by pairing, keeps it, and sends it on every request from
 * then on.
 *
 * localStorage rather than a cookie, deliberately. A cookie rides along on
 * requests the user did not make, which is what makes CSRF possible, and this
 * API starts sessions and runs commands. A header is sent only by code that
 * meant to send it.
 */
const DEVICE_TOKEN_KEY = 'caprock.device.token'

export function deviceToken(): string {
  try {
    return localStorage.getItem(DEVICE_TOKEN_KEY) ?? ''
  } catch {
    return '' // private mode: pairing will simply be asked for again
  }
}

/**
 * Whether this dashboard is being read from a paired device rather than on
 * the machine Caprock runs on.
 *
 * The token is kept per origin, and a paired device reaches the dashboard at
 * the LAN address while the machine itself uses loopback, so holding one is
 * exactly "this is the tablet". A paired device may read and nothing else
 * (ADR-029) — the daemon refuses the rest with 403 — so controls it cannot use
 * are not drawn there. The exception is a device the owner made a controller
 * (ADR-034): ask `useCanControl` for the controls that role unlocks.
 */
/** A checklist step run on this computer (`GET /v1/setup/runs`; the fields lib/installhere.ts reads). */
export interface LocalSetupRun {
  /** `agent:<id>` for an agent's row. */
  key: string
  /** The shell tab it runs in. */
  shell: string
  state: 'running' | 'finished'
  /** The last line it printed. */
  line?: string
  started_at: number
}

export function isPairedDevice(): boolean {
  return deviceToken() !== ''
}

export function setDeviceToken(token: string) {
  try {
    localStorage.setItem(DEVICE_TOKEN_KEY, token)
  } catch { /* nothing to do; the next request will 401 and ask again */ }
}

export function clearDeviceToken() {
  try {
    localStorage.removeItem(DEVICE_TOKEN_KEY)
  } catch { /* ignore */ }
}

/** Headers for a request, carrying the device token when there is one. */
function withDevice(h: Record<string, string> = {}): Record<string, string> {
  const t = deviceToken()
  return t ? { ...h, 'X-Caprock-Device': t } : h
}

/** Raised on the window once an answer reached a session: a message, a permission or a question answered here. The iPhone app counts them (native/rating). */
export const ANSWERED_EVENT = 'caprock:answered'
function answered<T>(r: T): T {
  if (typeof window !== 'undefined') window.dispatchEvent(new Event(ANSWERED_EVENT))
  return r
}

async function post<T>(path: string, body: unknown, method = 'POST'): Promise<T> {
  const res = await fetch(path, { method, headers: withDevice({ 'Content-Type': 'application/json' }), body: JSON.stringify(body) })
  if (!res.ok) {
    let b: unknown
    try { b = await res.json() } catch { /* */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, b)
  }
  return (res.status === 204 ? (undefined as T) : ((await res.json()) as T))
}

/** An installed module the admin key names (GET /v1/admin, ADR-076). */
export interface ModuleInfo {
  id: string
  name: string
  version?: string
  /** Where the daemon serves its pages: /x/<id>/. */
  url: string
  /** What the module last said waits on the owner (PUT /v1/x/<id>/attention); absent at 0 or after a day without a report. */
  attention?: ModuleAttention
}

/** One thing waiting in a module: a short line, and the route inside its page that shows it. */
export interface ModuleAttentionItem {
  label: string
  href: string
}

/** A module's attention: how many things wait, up to eight of them named, and when it said so. */
export interface ModuleAttention {
  count: number
  items: ModuleAttentionItem[]
  updated_at: number
}

/** GET /v1/admin: whether a valid admin key is stored, and what it opens. */
export interface AdminState {
  admin: boolean
  /** Why a stored key does not verify; only when one was stored. */
  key_error?: string
  subject?: string
  modules?: string[]
  installed?: ModuleInfo[]
}

export class ApiError extends Error {
  constructor(public status: number, message: string, public body?: unknown) {
    super(message)
  }
}

/**
 * The human-readable message behind a failed request. The API answers errors
 * with `{error, detail}`, where `detail` is the part that tells the user what
 * to do — `String(e)` threw both away and rendered "Error: 501 Not
 * Implemented" over a payload that said "the task runner is off ... turn it on
 * with POST /v1/hive, or start the daemon with caprock up --hive <dir>".
 */
export function errText(e: unknown): string {
  if (e instanceof ApiError) {
    const b = e.body as { error?: string; detail?: string } | undefined
    const head = b?.error ?? e.message
    return b?.detail ? `${head} — ${b.detail}` : head
  }
  return e instanceof Error ? e.message : String(e)
}

/**
 * A run's jobs as a list even when a daemon sent `null`: 0.115.1 did for a
 * release run GitHub listed no jobs for, and the app's deck read `.some` on
 * it and went black on every launch.
 */
export function listedJobs<T extends { ci?: CIState; release?: ReleaseCI }>(d: T): T {
  for (const r of [...(d.ci?.runs ?? []), ...(d.release?.run ? [d.release.run] : [])]) r.jobs ??= []
  return d
}

async function get<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, { headers: withDevice({ Accept: 'application/json' }), signal })
  if (!res.ok) {
    let body: unknown
    try { body = await res.json() } catch { /* ignore */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
  }
  return (await res.json()) as T
}

/**
 * The last answer and its ETag per path, for the lists asked again and again
 * (the session lists: the workspace's full one once a minute, the live one
 * on every tick). The daemon answers a request naming the tag with a 304 and
 * no body when the list is the same, and a copy of the kept answer is
 * returned (readers change the rows they are handed).
 * Measured 2026-11-24: the full list was 424 KB on the owner's Mac, the same
 * most minutes. Small on purpose: the newest TAGGED_KEPT paths.
 */
/**
 * A session's description as every row, card and title shows it: when it
 * is the first prompt, each file path in it cut to the file's name
 * (lib/filepaths `pathsAsNames`, .ai/04-ui.md § File chips), so a session
 * opened with a dropped PDF reads `CV.pdf how is my CV?`, not eighty
 * characters of `Application Support/caprock/paste/drop-…`. A name or a
 * title the agent gave is left as it is.
 */
export function tidyDescription<T extends { description?: string; description_source?: string } | null>(s: T): T {
  if (!s || s.description_source !== 'prompt' || !s.description) return s
  const d = pathsAsNames(s.description)
  return d === s.description ? s : { ...s, description: d }
}

function tidySessions<T extends { description?: string; description_source?: string }>(list: T[]): T[] {
  return Array.isArray(list) ? list.map(tidyDescription) : list
}

const tagged = new Map<string, { etag: string; value: unknown }>()
const TAGGED_KEPT = 8
onMemoryReset(() => tagged.clear())

async function getTagged<T>(path: string, read: (res: Response) => Promise<T>): Promise<T> {
  const kept = tagged.get(path)
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (kept) headers['If-None-Match'] = kept.etag
  // no-store: the tag is this function's to send, and a 304 must reach it
  // rather than be turned into the browser's own cached 200.
  const res = await fetch(path, { headers: withDevice(headers), cache: 'no-store' })
  if (res.status === 304 && kept) {
    tagged.delete(path)
    tagged.set(path, kept)
    // A copy: a reader that changes what it was handed (the workspace's
    // rows) must not change the kept answer the next 304 hands back.
    return structuredClone(kept.value) as T
  }
  if (!res.ok) {
    let body: unknown
    try { body = await res.json() } catch { /* ignore */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
  }
  const value = await read(res)
  const etag = res.headers?.get('ETag')
  tagged.delete(path)
  if (etag) {
    tagged.set(path, { etag, value })
    while (tagged.size > TAGGED_KEPT) tagged.delete(tagged.keys().next().value as string)
  }
  return value
}

/**
 * The sessions list, with how many exist behind it.
 *
 * The list is capped server-side at 200. Without the total, a screen labels
 * the array it received — "Ended · 200" — which reads as a count of every
 * ended session and is a count of the page. `get` drops response headers, so
 * this one call does its own fetch rather than teaching every call to carry a
 * total it does not have.
 */
async function sessionsWithTotal(activeOnly: boolean, search = '', limit = 0, chats?: 'exclude' | 'only'): Promise<{ items: SessionSummary[]; total: number }> {
  const qs = new URLSearchParams()
  if (activeOnly) qs.set('active', 'true')
  if (search.trim()) qs.set('q', search.trim())
  if (limit > 0) qs.set('limit', String(limit))
  // The work lists leave the chats out (ADR-071); a daemon from before
  // ignores the parameter, and the caller filters by `chat` too.
  if (chats) qs.set('chats', chats)
  const query = qs.toString()
  // A plain fetch, which the browser's own cache revalidates by the list's
  // ETag (Cache-Control: no-cache); only the workspace's two lists keep
  // their own (getTagged).
  const res = await fetch(`/v1/sessions${query ? `?${query}` : ''}`, {
    headers: withDevice({ Accept: 'application/json' }),
  })
  if (!res.ok) {
    let body: unknown
    try { body = await res.json() } catch { /* ignore */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
  }
  const items = tidySessions((await res.json()) as SessionSummary[])
  const n = Number(res.headers.get('X-Total-Count'))
  // An older daemon sends no header; then the page is all we know of.
  return { items, total: Number.isFinite(n) && n > 0 ? n : items.length }
}

/** A device that has been let in from the local network. */
export interface PairedDevice {
  id: string
  name: string
  paired_at: number
  last_seen: number
  /** A viewer reads; a controller may also start, type into and stop
   *  sessions (ADR-034). Decided on the machine: by the tick beside Show a
   *  code, which the code carries, or by Allow control afterwards. */
  role: 'viewer' | 'controller'
  /** How it last reached the machine: `relay` (anywhere, ADR-058),
   *  `tailscale` (the network listener over Tailscale), `lan` (the network
   *  listener on the home Wi-Fi: that link works nowhere else). Absent when
   *  it has not been seen since this was recorded. */
  via?: PairedVia
  /** The phone last said it runs as the installed app. A label only. */
  app?: boolean
  /** `machine` for another computer's Caprock (ADR-067); absent for a phone. */
  kind?: 'machine'
  /** A computer that took a code and waits for the owner's Allow here. */
  pending?: boolean
  /** A phone let into the user's other computers through this one. */
  computers?: boolean
  /** A phone another of the user's computers let in here. */
  brought?: boolean
}

export type PairedVia = 'lan' | 'tailscale' | 'relay'

/**
 * A phone, a tablet or a browser paired with this computer — however it
 * reaches it (the Wi-Fi, Tailscale, the relay: the iOS app pairs through the
 * relay) and whether or not it is online now. Not another computer
 * (`machine`, ADR-067, pending or allowed) and not a person linked for
 * Talks (`person`, ADR-110, already dropped by `api.pairState`).
 */
export function isPhoneDevice(d: Pick<PairedDevice, 'kind' | 'pending'>): boolean {
  return !d.kind && !d.pending
}

/** What `GET /v1/pair/me` says about the device a dashboard runs on. */
export interface PairMe {
  role: 'owner' | PairedDevice['role']
  id?: string
  name?: string
  /** How this request reached the machine; absent on the machine itself. */
  via?: PairedVia
  /** Access from anywhere is on, so a Wi-Fi link has a better one to move to. */
  anywhere?: boolean
  /** The phone's page for access from anywhere, sent with anywhere. */
  app?: string
  /** The machine has this device down as running the installed app. */
  installed?: boolean
  /** `machine` for another computer's Caprock (ADR-067). */
  kind?: 'machine'
  /** Waiting for the owner's Allow on the machine. */
  pending?: boolean
}

/** A local dev server opened on a phone on the same Wi-Fi (ADR-087, GET/POST /v1/devshare). */
export interface DevShare {
  id: string
  /** The origin forwarded to, e.g. http://localhost:5173. */
  target: string
  /** Where the link lands. */
  path: string
  /** The link for the phone, token included: the QR. */
  url: string
  /** host:port the phone reaches, without the token. */
  address: string
  /** The address is Tailscale's, not the Wi-Fi's. */
  tunnelled?: boolean
  started_at: string
  last_used_at: string
  /** When it ends by itself if the phone does nothing. */
  expires_at: string
}

/** A person watching by a live link (ADR-132). The name is what they typed. */
export interface LiveShareViewer {
  id: string
  name: string
  joined_at: string
  last_seen: string
  watching: boolean
  /** The team's server confirmed who this is; otherwise the name is only typed. */
  member?: boolean
  right?: LiveRight
}

/** What a confirmed person may do beyond watching. */
export type LiveRight = 'suggest' | 'control'

/** A message somebody watching wrote, waiting for the owner. */
export interface LiveSuggestion { id: string; viewer: string; name: string; text: string; at: number }

/** A line of the live links' log; actor '' is the owner (GET /v1/sessions/{id}/live-log). */
export interface LiveLogEntry { id: number; ts: number; share_id: string; actor: string; member?: string; action: string; target?: string; text?: string }

/** A session shown live, read-only, to people with a link (GET /v1/live-shares). */
export interface LiveShare {
  id: string
  session_id: string
  /** What the owner calls the session, for the list of links; '' when it has no name yet. */
  title: string
  link: string
  created_at: string
  expires_at: string
  cost: boolean
  history: boolean
  status: 'connecting' | 'online' | 'offline'
  error?: string
  viewers: LiveShareViewer[]
  /** This computer is in a team, so rights can be given. Absent from an older daemon. */
  team?: boolean
  /** Caprock started the session, so people can be let type into it. */
  can_type?: boolean
  /** The viewer who drives; absent: the owner. */
  driver?: string
  suggestions?: LiveSuggestion[]
}

export interface DevShareList {
  shares: DevShare[]
  idle_sec: number
  max_sec: number
  max: number
}

/** What the owner sees on the pairing panel. */
export interface PairState {
  /** Whether this daemon is listening on the network at all. */
  enabled: boolean
  /** What to type into the other device. Empty when disabled. */
  url?: string
  /** The outstanding code, shown only on the machine itself. */
  code?: string
  /** The role a phone pairing with `code` gets. */
  code_role?: PairedDevice['role']
  /** `machine` when the live code pairs a computer (ADR-067). */
  code_kind?: 'machine'
  expires_in_sec?: number
  /** The address reaches other networks (a tunnel), not just this one. */
  tunnelled?: boolean
  /** Every address a phone can open, `url` first: the LAN one, the Tailscale
   *  one and its MagicDNS name (WP-15). A code works on any of them. */
  addresses?: PairAddress[]
  /** This machine has a Tailscale address now, listened on or not — reported
   *  while access is off too, so the panel can say where it will work. */
  tailscale?: boolean
  /** *Keep on after Caprock restarts* (ADR-060). */
  keep_on?: boolean
  /** Access from anywhere through a relay (ADR-058); absent from a daemon
   *  without it. The same code pairs over it. */
  remote?: RemoteState
  /** A Telegram bot and chat are set up: "Send the link to my phone" can go there. */
  telegram?: boolean
  devices: PairedDevice[]
}

/** Access from anywhere: this machine waits at a relay (ADR-058). */
export interface RemoteState {
  enabled: boolean
  status: 'off' | 'connecting' | 'online' | 'offline'
  error?: string
  phones: number
  relay: string
  app: string
  host_id?: string
  /** What a pairing link calls this machine: its host name. */
  name?: string
  /** What the QR opens: the phone's page, with the code while one is live. */
  link?: string
}

/** One address network access answers on. */
export interface PairAddress {
  url: string
  /** `lan`: the same Wi-Fi only; `tailscale`: a 100.x address, anywhere the
   *  phone has Tailscale; `magicdns`: the same, by its MagicDNS name. */
  kind: 'lan' | 'tailscale' | 'magicdns' | 'anywhere'
}

export const api = {
  /** The sessions list; the same array as last time when the daemon says it is unchanged (getTagged). */
  sessions: (activeOnly = false) =>
    getTagged(`/v1/sessions${activeOnly ? '?active=true' : ''}`, async (res) => tidySessions((await res.json()) as SessionSummary[])),
  sessionsWithTotal,
  /** One Projects row's sessions, newest first, each with whether it can be picked up. */
  sessionsInDir: (dir: string) => get<SessionSummary[]>(`/v1/sessions?dir=${encodeURIComponent(dir)}`).then(tidySessions),
  /** `light`: `events` and `files` come back empty (the phone's chat tab, which
   *  reads its conversation from /events). A daemon from before the flag sends
   *  them anyway; the shape is the same either way. */
  session: (id: string, opts: { light?: boolean } = {}) =>
    get<SessionDetail>(`/v1/sessions/${encodeURIComponent(id)}${opts.light ? '?light=1' : ''}`).then(tidyDescription),
  /** A Cursor chat's first-request overhead estimate, null when it has none (ADR-095). */
  sessionOverhead: (id: string) => get<SessionOverhead | null>(`/v1/sessions/${encodeURIComponent(id)}/overhead`),
  /** Cursor's and Claude Code's first-request overhead, by model family. */
  cursorOverhead: (range: string) => get<OverheadReport>(`/v1/cursor/overhead?range=${encodeURIComponent(range)}`),
  /** Caprock's entries in ~/.cursor/hooks.json. */
  cursorHooks: () => get<CursorHooksStatus>('/v1/cursor/hooks'),
  /** Install or remove them — only on the user's click. */
  setCursorHooks: (action: 'install' | 'uninstall') => post<CursorHooksStatus>('/v1/cursor/hooks', { action }),
  /** The user's own name for a session; '' clears it. */
  /** Send one offer-survey answer to caprock.dev, through the daemon (ADR-062). Only on the user's click. */
  sendOffer: (a: { offer: string; answers: Record<string, string>; email?: string }) => post<{ status: string }>('/v1/offer', a),
  /** Send one bug report to Caprock support at caprock.dev, through the daemon (ADR-073). Only on the user's click; lib/support.ts builds the body. */
  sendSupport: (r: { text: string; email?: string; screenshots?: { name: string; type: string; data: string }[] }) => post<{ ok: boolean }>('/v1/support', r),
  /** Upload one share card (base64 PNG) to caprock.dev, through the daemon (ADR-086). Only on the press of X, Threads or LinkedIn. */
  shareCard: (png: string) => post<SharedCard>('/v1/share/card', { png }),
  /** The cards this machine uploaded, newest first. */
  sharedCards: () => get<{ items: SharedCard[] }>('/v1/share/cards'),
  /** Take an uploaded card down on caprock.dev, then forget it here. */
  removeSharedCard: (id: string) => post<{ removed: boolean; already_gone?: boolean }>(`/v1/share/cards/${encodeURIComponent(id)}`, {}, 'DELETE'),
  /** A session on another computer: pass `machine`, renamed there through /v1/m/{machine}/…. */
  renameSession: (id: string, name: string, opts?: { machine?: string }) =>
    post<{ session_id: string; name: string }>(`${opts?.machine ? `/v1/m/${encodeURIComponent(opts.machine)}` : ''}/v1/sessions/${encodeURIComponent(id)}/name`, { name }, 'PUT'),
  /** "needs me?" (true) or "not needed" (false) on the turn that ended last; 409 mid-turn. */
  setNeeds: (id: string, needs: boolean) => post<{ session_id: string; needs: boolean }>(`/v1/sessions/${encodeURIComponent(id)}/needs`, { needs }, 'PUT'),
  /** Chats (ADR-071, 03-contracts.md § Chats): newest first; `q` searches every prompt. */
  chats: (o: { q?: string; archived?: boolean; limit?: number } = {}) => {
    const qs = new URLSearchParams()
    if (o.q?.trim()) qs.set('q', o.q.trim())
    if (o.archived) qs.set('archived', '1')
    if (o.limit) qs.set('limit', String(o.limit))
    const s = qs.toString()
    return get<ChatList>(`/v1/chats${s ? `?${s}` : ''}`)
  },
  /** Imports a Claude.ai or ChatGPT export the user downloaded (ADR-074): read on this machine, nothing is sent. */
  importChats: async (file: Blob): Promise<ChatImport> => {
    const res = await fetch('/v1/chats/import', { method: 'POST', headers: withDevice({ 'Content-Type': file.type || 'application/octet-stream' }), body: file })
    if (!res.ok) {
      let b: unknown
      try { b = await res.json() } catch { /* not JSON */ }
      throw new ApiError(res.status, `${res.status} ${res.statusText}`, b)
    }
    return (await res.json()) as ChatImport
  },
  archiveChat: (id: string, archived: boolean) => post<{ session_id: string; archived_at: number }>(`/v1/chats/${encodeURIComponent(id)}/archived`, { archived }, 'PUT'),
  /** Deletes a chat for good: its session (with a tombstone) and the files in its folder. */
  deleteChat: (id: string) => post<{ session_id: string; folder_removed: boolean }>(`/v1/chats/${encodeURIComponent(id)}`, {}, 'DELETE'),
  chatFiles: (id: string) => get<{ files: ChatFile[]; truncated?: boolean }>(`/v1/chats/${encodeURIComponent(id)}/files`),
  /** One file of a chat, as a blob: an iframe or <img> cannot carry a paired device's token. */
  chatFile: async (id: string, path: string): Promise<Blob> => {
    const res = await fetch(`/v1/chats/${encodeURIComponent(id)}/file?path=${encodeURIComponent(path)}`, { headers: withDevice() })
    if (!res.ok) {
      let body: unknown
      try { body = await res.json() } catch { /* not JSON */ }
      throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
    }
    return res.blob()
  },
  /** Live sessions sharing a checkout with another, and the files both edited lately (lib/overlap.ts). */
  overlap: () => get<Overlap>('/v1/overlap'),
  /** A session's neighbours in its checkout, on any subscription, and the messages it sent and received (lib/neighbours.ts). */
  neighbours: (sessionId: string) => get<NeighboursView>(`/v1/neighbours?session=${encodeURIComponent(sessionId)}`),
  /** Hand-overs (ADR-127): one session's task for another, waiting for the user's approval. */
  handovers: (status = 'pending') => get<HandoversView>(`/v1/handovers?status=${encodeURIComponent(status)}`),
  /** Every recent hand-over, whatever its status (the last 50): what became of the approved ones (components/HandOverStatus). */
  recentHandovers: () => get<HandoversView>('/v1/handovers'),
  /**
   * Approve: on a paired phone, its signature over lib/handover's message (its public key enrolled on the first);
   * on the computer's dashboard, one click with no signature. `always` also sets that standing rule.
   */
  approveHandover: (id: number, body: HandoverApproveBody) => post<Handover>(`/v1/handovers/${id}/approve`, body),
  declineHandover: (id: number) => post<Handover>(`/v1/handovers/${id}/decline`, {}),
  /** On the computer: forget a phone's approval key; it enrols a new one at its next Approve. */
  forgetHandoverApprover: (deviceId: string) => post<void>(`/v1/handovers/approvers/${encodeURIComponent(deviceId)}`, undefined, 'DELETE'),
  /** On the computer: remove a standing rule; its hand-overs wait for the user again. */
  removeHandoverRule: (id: number) => post<void>(`/v1/handovers/rules/${id}`, undefined, 'DELETE'),
  events: (id: string, after = 0, limit = 500) => get<Event[]>(`/v1/sessions/${encodeURIComponent(id)}/events?after=${after}&limit=${limit}`),
  /** The events immediately preceding `before`, oldest-first — paging back
   *  through a long session without refetching from its start. */
  eventsBefore: (id: string, before: number, limit = 200) =>
    get<Event[]>(`/v1/sessions/${encodeURIComponent(id)}/events?before=${before}&limit=${limit}`),
  /** The newest events for a session, for anything showing recent activity. */
  recentEvents: (id: string, limit = 2000) => get<Event[]>(`/v1/sessions/${encodeURIComponent(id)}/events?newest=1&limit=${limit}`),
  /** The newest events since a time, as the Live pulse holds them (lib/pulse slimPulseEvent). */
  pulseEvents: (id: string, sinceMs: number, limit: number) => get<Event[]>(`/v1/sessions/${encodeURIComponent(id)}/events?newest=1&limit=${limit}&since=${sinceMs}&slim=pulse`),
  /** The newest events with their long texts cut, as the activity feed holds them (lib/moments slimEvent). */
  feedEvents: (id: string, limit: number) => get<Event[]>(`/v1/sessions/${encodeURIComponent(id)}/events?newest=1&limit=${limit}&slim=feed`),
  /** The main thread's newest events of these kinds, filtered before the
   *  limit: a parent's own calls, however busy its subagents are. `slim=1`:
   *  each tool.post without its body, as cockpit slimToolResult keeps it. */
  recentMainEvents: (id: string, kinds: readonly string[], limit = 400) =>
    get<Event[]>(`/v1/sessions/${encodeURIComponent(id)}/events?newest=1&main=1&kind=${encodeURIComponent(kinds.join(','))}&limit=${limit}&slim=1`),
  /** Every priced model call of the session's main thread, oldest first (the spend scrubber). */
  sessionCalls: (id: string) => get<SessionCall[]>(`/v1/sessions/${encodeURIComponent(id)}/calls`),
  /** A page an Orca agent showed in its reply, its pictures put in (`::orca-visual`, lib/orcaVisual.ts). */
  sessionVisual: (id: string, file: string) => get<{ file: string; html: string; missing: string[] }>(`/v1/sessions/${encodeURIComponent(id)}/visual?file=${encodeURIComponent(file)}`),
  /** The subagents working in a session now, and how many finished lately. */
  /** With `hour`, also how many worked in each minute of the last hour (the cockpit's chart). */
  subagents: (id: string, recent = 0, hour = false) => {
    const q = new URLSearchParams()
    if (recent > 0) q.set('recent', String(recent))
    if (hour) q.set('hour', '1')
    const qs = q.toString()
    return get<SubagentsNow>(`/v1/sessions/${encodeURIComponent(id)}/subagents${qs ? `?${qs}` : ''}`)
  },
  /** The `codex exec` runs the session started, in batches (ADR-121): Now's *Codex × N* rows. */
  codexRuns: (id: string) => get<CodexRunsNow>(`/v1/sessions/${encodeURIComponent(id)}/codex-runs`),
  /** One subagent opened up: its task, its newest `limit` calls (before a call id), its result and numbers. */
  subagent: (id: string, agent: string, opts: { before?: number; limit?: number } = {}) => {
    const q = new URLSearchParams()
    if (opts.before) q.set('before', String(opts.before))
    if (opts.limit) q.set('limit', String(opts.limit))
    const qs = q.toString()
    return get<SubagentDetail>(`/v1/sessions/${encodeURIComponent(id)}/subagents/${encodeURIComponent(agent)}${qs ? `?${qs}` : ''}`)
  },
  /** The task list the session's agent keeps for itself (TodoWrite, TaskCreate/TaskUpdate, update_plan). */
  todos: (id: string) => get<SessionTodos>(`/v1/sessions/${encodeURIComponent(id)}/todos`),
  /** What the session changed, a line a file: no patches, which are read as files are opened (lib/filePatches). */
  diff: (id: string) => get<DiffResult>(`/v1/sessions/${encodeURIComponent(id)}/diff?patch=0`),
  /** The same with every patch in it: megabytes on a long branch, so only when all of them are opened at once. */
  diffFull: (id: string) => get<DiffResult>(`/v1/sessions/${encodeURIComponent(id)}/diff`),
  /** One file of it, with its patch. */
  diffFile: (id: string, path: string, from?: string) => {
    const q = new URLSearchParams({ path })
    if (from) q.set('from', from)
    return get<FileDiff>(`/v1/sessions/${encodeURIComponent(id)}/diff?${q.toString()}`)
  },
  /** The session's latest PRs, with CI and review when GitHub is connected (the session deck). */
  sessionPRs: (id: string) => get<SessionPRs>(`/v1/sessions/${encodeURIComponent(id)}/prs`),
  /** Re-run a session PR's checks on GitHub: its failed jobs, else every finished run (the deck's Re-run checks). */
  sessionPRRerun: (id: string, n: number) => post<{ ok: boolean; mode: 'failed' | 'all'; runs: number; jobs: number }>(`/v1/sessions/${encodeURIComponent(id)}/prs/${n}/rerun`, {}),
  /** Merge the base into a session PR's branch on GitHub (the deck's Update branch). */
  sessionPRUpdateBranch: (id: string, n: number) => post<{ ok: boolean }>(`/v1/sessions/${encodeURIComponent(id)}/prs/${n}/update-branch`, {}),
  /** The GitHub Actions runs, jobs and steps of the session's PR (the session deck's CI cell). */
  sessionCI: (id: string, pr?: number) => get<SessionCI>(`/v1/sessions/${encodeURIComponent(id)}/ci${pr ? `?pr=${pr}` : ''}`).then(listedJobs),
  /** The lines around a failed job's error, on demand. */
  sessionCILog: (id: string, job: number, view: 'pr' | 'release' | 'main' = 'pr', pr?: number) =>
    get<CILog>(`/v1/sessions/${encodeURIComponent(id)}/ci/jobs/${job}/log${view !== 'pr' ? `?view=${view}` : pr ? `?pr=${pr}` : ''}`),
  /** The newest release run of the session's repository (the CI cell's Release view, and the deck's release chip). */
  sessionCIRelease: (id: string) => get<SessionRepoCI>(`/v1/sessions/${encodeURIComponent(id)}/ci/release`).then(listedJobs),
  /** The newest run of each workflow on the session's repository's default branch (the CI cell's Main view). */
  sessionCIMain: (id: string) => get<SessionRepoCI>(`/v1/sessions/${encodeURIComponent(id)}/ci/main`).then(listedJobs),
  /** Re-run the default branch's failed jobs on commit sha (the Release section's Re-run beside *master failed*). */
  sessionCIMainRerun: (id: string, sha: string) => post<{ ok: boolean; mode: 'failed'; runs: number; jobs: number }>(`/v1/sessions/${encodeURIComponent(id)}/ci/main/rerun`, { sha }),
  /** Re-run the failed jobs of tag's release build (the Release section's Re-run beside *build failed*). */
  sessionCIReleaseRerun: (id: string, tag: string) => post<{ ok: boolean; mode: 'failed'; runs: number; jobs: number }>(`/v1/sessions/${encodeURIComponent(id)}/ci/release/rerun`, { tag }),
  /** The Pipeline page: the repository's pull requests and its figures over 14 days. Asked only while the tab is shown.
   *  `fresh` composes it now, the pull request list read again unless it is a few seconds old: the cockpit asks it once
   *  for a pull request the session just opened that the list does not have yet. */
  sessionCIStats: (id: string, fresh = false) => get<SessionCIStats>(`/v1/sessions/${encodeURIComponent(id)}/ci/stats${fresh ? '?fresh=1' : ''}`),
  /** The Pipeline's Most expensive: the dearest pull requests and releases over a period, from this machine alone (no GitHub request). */
  sessionCostliest: (id: string, days: ExpensivePeriod) => get<Costliest>(`/v1/sessions/${encodeURIComponent(id)}/ci/costliest?days=${days}`),
  /** The branches of the session's repository, with their PRs and what Caprock's sessions on each cost. */
  /** The Now screen's Repos section (.ai/04-ui.md § Repos on Now). */
  reposActivity: () => get<ReposActivity>('/v1/repos/activity'),
  /** Which folders are git repositories with a GitHub remote (the Pipeline's picker). */
  repoRemotes: (dirs: readonly string[]) => get<RepoRemotes>(`/v1/repos/remotes?${dirs.map((d) => `dir=${encodeURIComponent(d)}`).join('&')}`),
  /** The Now screen's CI/CD section (.ai/04-ui.md § CI/CD on Now). */
  reposCI: (q: { older?: boolean; hide?: readonly string[] } = {}) => {
    const p = new URLSearchParams()
    if (q.older) p.set('older', '1')
    if (q.hide && q.hide.length > 0) p.set('hide', q.hide.join(','))
    const qs = p.toString()
    return get<ReposCI>(`/v1/repos/ci${qs ? `?${qs}` : ''}`)
  },
  sessionBranches: (id: string) => get<SessionBranches>(`/v1/sessions/${encodeURIComponent(id)}/branches`),
  /** What GitHub billed for Actions this month (its billing report); ?owner= an organization. */
  actionsUsage: (owner?: string) => get<ActionsUsage>(`/v1/github/actions-usage${owner ? `?owner=${encodeURIComponent(owner)}` : ''}`),
  notes: (id: string, limit = 200) => get<AssistantNote[]>(`/v1/sessions/${encodeURIComponent(id)}/notes?limit=${limit}`),
  /** `before` pages backwards: pass the lowest event_id already shown. */
  searchNotes: (q: string, limit = 100, before = 0) =>
    get<AssistantNote[]>(`/v1/notes?q=${encodeURIComponent(q)}&limit=${limit}${before ? `&before=${before}` : ''}`),
  /** Sends this week's report now, so a bot can be tested without waiting
   *  for Monday. The failure mode of this feature is silence, which is
   *  indistinguishable from a quiet week. */
  testReport: () => post<{ sent: string }>('/v1/report/test', {}),
  testAlert: () => post<{ sent: string }>('/v1/alerts/test', {}),
  /** Sends the Morning summary as it would read now; not counted as today's. */
  testMorning: () => post<{ sent: string }>('/v1/morning/test', {}),
  /** The Telegram bridge (ADR-047): bot, paired chat, a pairing in progress. Never the token. */
  telegram: () => get<TelegramStatus>('/v1/telegram'),
  /** Checks a token with Telegram (getMe) and stores it only when Telegram knows it. */
  telegramToken: (token: string) => post<TelegramStatus>('/v1/telegram/token', { token }, 'PUT'),
  /** Caprock Teams (ADR-120). Every route is a 404 until this computer joins. */
  team: () => get<TeamView>('/v1/team'),
  saveTeam: (patch: TeamPatch) => post<TeamView>('/v1/team', patch, 'PUT'),
  teamPreview: () => get<TeamPreview>('/v1/team/preview'),
  teamShared: () => get<TeamShared>('/v1/team/memories'),
  /** What proposing memory id would send; nothing is sent by asking. */
  teamDraft: (memory: number) => get<TeamDraft>(`/v1/team/proposal?memory=${memory}`),
  teamCompare: (p: Pick<TeamProposing, 'memory' | 'title' | 'text' | 'everywhere'>) => post<TeamRivals>('/v1/team/proposal/compare', p),
  teamGiven: (session: string) => get<TeamGiven>(`/v1/team/given?session=${encodeURIComponent(session)}`),
  proposeToTeam: (p: TeamProposing) => post<TeamProposed>('/v1/team/proposals', p),
  leaveTeam: (keepServerData = false) =>
    post<{ left: boolean; server_deleted: boolean; server_error?: string }>('/v1/team/leave', { keep_server_data: keepServerData }),
  /** A new one-time code; the first private chat that sends it becomes the bot's only chat. */
  telegramPair: () => post<TelegramStatus>('/v1/telegram/pair', {}),
  telegramCancelPair: () => post<TelegramStatus>('/v1/telegram/pair', {}, 'DELETE'),
  /** Forget the bot, the chat and what was learned about them. */
  telegramDisconnect: () => post<TelegramStatus>('/v1/telegram', {}, 'DELETE'),
  /** A share card to the owner's own paired chat, on their click: `png` is base64, `caption` plain text. */
  telegramPhoto: (png: string, caption: string) => post<{ sent: boolean }>('/v1/telegram/photo', { png, caption }),
  /** The computers this one reaches, each asked whether it holds a bot to send through. */
  telegramHolders: () => get<{ computers: TelegramCandidate[] }>('/v1/telegram/holders'),
  /** Send this computer's Telegram messages through another computer's bot. */
  telegramSetVia: (machine: string) => post<TelegramStatus>('/v1/telegram/via', { machine }, 'PUT'),
  /** Stop sending through the other computer; what waited is dropped. */
  telegramClearVia: () => post<TelegramStatus>('/v1/telegram/via', {}, 'DELETE'),
  /** Move the bot here from that computer (the one sent through when omitted): same bot, same chat. */
  telegramTake: (machine?: string) => post<TelegramStatus>('/v1/telegram/via/take', machine ? { machine } : {}),
  /** Runs `caprock hooks install` in the daemon; answers with what is registered after. */
  installHooks: () => post<{ hooks: HooksStatus; backup?: string }>('/v1/hooks/install', {}),
  /** The user accepted Caprock's copy of Claude Code's bypass warning (ADR-041). */
  acceptBypass: () => post<{ accepted: boolean }>('/v1/claude/bypass-consent', {}),
  /** How long Claude Code keeps transcripts (cleanupPeriodDays in ~/.claude/settings.json). */
  retention: () => get<Retention>('/v1/claude/retention'),
  /** Writes cleanupPeriodDays (keep_days) into ~/.claude/settings.json, the one key; refused (409) when the file is not valid JSON. */
  keepTranscripts: () => post<Retention>('/v1/claude/retention', {}),
  // A person linked for Talks (ADR-110) is not a device of the owner's: the
  // phone list leaves them out; Talks → People lists them.
  pairState: () => get<PairState>('/v1/pair/state').then((st) => ({ ...st, devices: (st.devices ?? []).filter((d) => (d.kind as string | undefined) !== 'person') })),
  /** Exchange a code for a token. The one call a device makes before it is trusted. */
  pairRedeem: (code: string, name: string) =>
    post<{ token: string; id: string; name: string }>('/v1/pair', { code, name }),
  /** A code that pairs a phone as `role` — the owner's tick, on the machine. */
  pairCode: (role: PairedDevice['role'] = 'viewer') =>
    post<{ code: string; role?: PairedDevice['role']; expires_in_sec: number; url: string }>('/v1/pair/code', { role }),
  /** A code for another computer's Caprock (ADR-067): it turns access from
   *  anywhere on if it is off — pressing it is that decision — and the link to
   *  paste on the other computer is `remote.link`. */
  pairComputerCode: () =>
    post<{ code: string; kind: 'machine'; expires_in_sec: number; url: string; remote?: RemoteState }>('/v1/pair/code', { kind: 'machine' }),
  /** Withdraw the outstanding code, so it stops working before it expires. */
  pairCancelCode: () => post<{ cleared: boolean }>('/v1/pair/code', {}, 'DELETE'),
  /** Turn network access on or off without restarting the daemon. */
  /** Phone access on or off; `keep` also stores whether it comes back on
   *  after a restart. Turning it off always clears that (ADR-060). */
  setLAN: (on: boolean, keep?: boolean) =>
    post<{ enabled: boolean; url?: string; keep_on?: boolean }>('/v1/pair/lan', keep === undefined ? { on } : { on, keep }),
  setRemote: (on: boolean) => post<RemoteState>('/v1/pair/remote', { on }),
  /** Sends the phone's page address (no code, no key) to the owner's Telegram chat. */
  pairSendLink: () => post<{ sent: string; link: string }>('/v1/pair/send-link', {}),
  /** The dev servers shared with a phone now (ADR-095). Machine only. */
  devShares: () => get<DevShareList>('/v1/devshare'),
  /** Shares a local dev server on the Wi-Fi behind a link; the same origin again gives the same link. */
  startDevShare: (url: string) => post<DevShare>('/v1/devshare', { url }),
  stopDevShare: (id: string) => post<{ stopped: boolean }>(`/v1/devshare/${encodeURIComponent(id)}`, {}, 'DELETE'),
  /** The live links out now (ADR-132). Machine only, like every call on them. */
  liveShares: () => get<{ shares: LiveShare[] }>('/v1/live-shares'),
  startLiveShare: (sessionId: string, o: { hours: number; history: boolean; cost: boolean }) =>
    post<LiveShare>(`/v1/sessions/${encodeURIComponent(sessionId)}/live-share`, o),
  stopLiveShare: (id: string) => post<void>(`/v1/live-shares/${encodeURIComponent(id)}`, {}, 'DELETE'),
  /** Puts one viewer out; the answer's link is new, the old one lets nobody in. */
  removeLiveViewer: (id: string, viewer: string) =>
    post<LiveShare>(`/v1/live-shares/${encodeURIComponent(id)}/viewers/${encodeURIComponent(viewer)}`, {}, 'DELETE'),
  setLiveRight: (id: string, viewer: string, right: LiveRight | '') =>
    post<LiveShare>(`/v1/live-shares/${encodeURIComponent(id)}/viewers/${encodeURIComponent(viewer)}/right`, { right }, 'PUT'),
  /** '' takes the driver's place back. */
  setLiveDriver: (id: string, viewer: string) =>
    post<LiveShare>(`/v1/live-shares/${encodeURIComponent(id)}/driver`, { viewer }, 'PUT'),
  decideSuggestion: (id: string, suggestion: string, send: boolean) =>
    post<LiveShare>(`/v1/live-shares/${encodeURIComponent(id)}/suggestions/${encodeURIComponent(suggestion)}`, { send }),
  liveLog: (sessionId: string) => get<{ entries: LiveLogEntry[] }>(`/v1/sessions/${encodeURIComponent(sessionId)}/live-log`),
  /** A teammate's live link, to open as oneself: asks the team's server for a pass. */
  teamLivePass: (link: string) => post<{ url: string }>('/v1/team/live-pass', { link }),
  /** `missed`: the user's computers that did not answer, where the phone stays until removed there. */
  pairRevoke: (id: string) => post<{ revoked: number; missed?: string[] }>(`/v1/pair/devices/${encodeURIComponent(id)}`, {}, 'DELETE'),
  /** Let a computer that waits control this one (ADR-067). Machine only; deny is pairRevoke. */
  pairAllow: (id: string) => post<{ id: string; role: string }>(`/v1/pair/devices/${encodeURIComponent(id)}/allow`, {}),
  /** Give a paired device control of sessions, or take it away. Machine only. */
  pairSetRole: (id: string, role: PairedDevice['role']) =>
    post<{ id: string; role: string; missed?: string[] }>(`/v1/pair/devices/${encodeURIComponent(id)}/role`, { role }, 'PUT'),
  /** The user's own computers besides this one (My computers). */
  computersMine: () => get<{ allowed: boolean; computers: { id: string; name: string; status: string }[] }>('/v1/computers/mine'),
  /** Let a phone reach the user's other computers, or take that back. Machine only. */
  pairSetComputers: (id: string, on: boolean) =>
    post<{ id: string; on: boolean; missed: string[] }>(`/v1/pair/devices/${encodeURIComponent(id)}/computers`, { on }, 'PUT'),
  /** Which role this dashboard's device holds: "owner" on the machine itself. */
  /** `app` reports whether this phone runs as the installed app, for the
   *  owner's checklist on the machine; omitted, nothing is reported. */
  pairMe: (app?: boolean) => get<PairMe>(app === undefined ? '/v1/pair/me' : `/v1/pair/me?app=${app ? 1 : 0}`),
  /** This device withdraws itself (DELETE /v1/pair/me): the iOS app's Unpair. */
  pairForgetMe: () => post<unknown>('/v1/pair/me', {}, 'DELETE'),
  settings: () => get<Settings>('/v1/settings'),
  update: () => get<UpdateStatus>('/v1/update'),
  checkUpdate: () => post<UpdateStatus>('/v1/update/check', {}),
  /** The check a focused or shown window asks for: the daemon reaches GitHub only when its last check is 10+ minutes old. */
  checkUpdateSoon: () => post<UpdateStatus>('/v1/update/check?soon=1', {}),
  updateBusy: () => get<UpdateBusy>('/v1/update/busy'),
  saveSettings: (s: Settings) => post<Settings>('/v1/settings', s, 'PUT'),
  /** The sessions this viewer has a tab for, the whole list in tab-strip order (PUT /v1/tabs): none of them is ever ended for idling, and the phone home mirrors them. */
  putTabs: (viewer: string, sessions: string[]) => post<void>('/v1/tabs', { viewer, sessions }, 'PUT'),
  /** The computer's open tabs in strip order (GET /v1/tabs), for the phone home's Continue. */
  tabs: () => get<TabsAnswer>('/v1/tabs'),
  /** The sessions waiting to be opened as a tab here (GET /v1/tabs/pending), oldest first; ended ones left out. */
  pendingTabs: () => get<{ pending: PendingTab[] }>('/v1/tabs/pending'),
  /** Takes a pending open before opening its tab: `claimed` is true for exactly one window. */
  claimPendingTab: (sessionId: string) => post<{ claimed: boolean }>(`/v1/tabs/pending/${encodeURIComponent(sessionId)}/claim`, {}),
  summary: (range: 'today' | '7d' | '30d' | 'all' | `${number}d` = 'today', agent?: string, machines?: 'all') =>
    get<Summary>(`/v1/stats/summary?range=${range}${agent && agent !== 'all' ? `&agent=${agent}` : ''}${machines ? `&machines=${machines}` : ''}`),
  /** The plan windows alone (`GET /v1/stats/limits`): the summary's rate_limits and codex_rate_limits without the rest. */
  limits: () => get<LimitsAnswer>('/v1/stats/limits'),
  daily: (days = 30) => get<DailyStat[]>(`/v1/stats/daily?days=${days}`),
  /** A repository's cost per agent-hour and agent team, for its folders (clones of one repository are several). */
  pipelineAgents: (roots: string[]) => get<RepoAgents>(`/v1/pipeline/agents?${roots.map((r) => `repo=${encodeURIComponent(r)}`).join('&')}`),
  trends: (agent?: string) => get<Trends>(`/v1/stats/trends${agent && agent !== 'all' ? `?agent=${agent}` : ''}`),
  // Private modules (ADR-076): the admin key and what it opens.
  admin: () => get<AdminState>('/v1/admin'),
  setAdminKey: (key: string) => post<AdminState>('/v1/admin', { key }, 'PUT'),
  clearAdminKey: () => post<AdminState>('/v1/admin', {}, 'DELETE'),
  /** How many people committed to the listed repositories in 30 days (counts only). */
  teamSignal: () => get<TeamSignal>('/v1/team-signal'),
  otherApps: () => get<OtherAppsView>('/v1/other-apps'),
  codexHistory: (id: string) => get<{ id: string; items: OtherAppsHistoryItem[] }>(`/v1/other-apps/codex-history/${encodeURIComponent(id)}`),
  windowStop: () => get<WindowStop>('/v1/window-stop'),
  keepAwake: () => get<KeepAwakeStatus>('/v1/keepawake'),
  gemini: () => get<GeminiStatus>('/v1/gemini'),
  askGemini: (prompt: string, model?: string) => post<GeminiReply>('/v1/gemini/ask', { prompt, model }),
  browse: (dir = '') => get<BrowseResponse>(`/v1/browse${dir ? `?dir=${encodeURIComponent(dir)}` : ''}`),
  /** Whether a path exists, is a folder, is empty, is already a project. */
  browseStat: (path: string) => get<BrowseStat>(`/v1/browse/stat?path=${encodeURIComponent(path)}`),
  /** Makes one new folder whose parent exists inside the browse root: no parents, no git, no project. */
  browseMkdir: (path: string) => post<{ path: string }>('/v1/browse/mkdir', { path }),
  recentDirs: () => get<RecentDir[]>('/v1/recent-dirs'),
  /** Every labelled folder (ADR-091). */
  folderLabels: () => get<{ labels: FolderLabel[] }>('/v1/folder-labels'),
  /** Labels a folder, or with '' removes its label; the whole list back. */
  setFolderLabel: (dir: string, label: FolderLabelKind | '') => post<{ labels: FolderLabel[] }>('/v1/folder-labels', { dir, label }, 'PUT'),
  /** GET /v1/browse/repos: the git repositories under the default folder, two levels deep (the project search). */
  localRepos: () => get<LocalRepos>('/v1/browse/repos'),
  history: (range: 'today' | '7d' | '30d' | 'all' = 'all') => get<History>(`/v1/history?range=${range}`),
  /** `start` is the first local day (YYYY-MM-DD); omitted, the seven days ending today. */
  /** All time; with a range, that range's agents and bill (the share card's agent mix). */
  activity: () => get<{ from: number; bucket_ms: number; buckets: number; sessions: Record<string, number[]> }>('/v1/activity'),
  glance: (range?: 'today' | '7d' | '30d' | 'all') => get<Glance>(range && range !== 'all' ? `/v1/glance?range=${range}` : '/v1/glance'),
  toolDrill: (tool: string, range: 'today' | '7d' | '30d' | 'all' = 'all', agent?: string) =>
    get<ToolDrill>(`/v1/tools/drill?tool=${encodeURIComponent(tool)}&range=${range}${agent && agent !== 'all' ? `&agent=${agent}` : ''}`),
  week: (start?: string) => get<Week>(`/v1/week${start ? `?start=${start}` : ''}`),
  /** The same card for a named window: today, the last 7 or 30 days, all time, or a calendar year (the year card). */
  weekFor: (period: 'today' | '7d' | '30d' | 'all' | '2026') => get<Week>(`/v1/week?period=${period}`),
  /** How far the count of a period's Week is; it starts nothing. */
  weekProgress: (period: string) => get<WeekProgress>(`/v1/week/progress?period=${period}`),
  /** The work report's figures (components/WorkReport): the computer only, not a paired device. */
  workReport: (days: number) => get<WorkReport>(`/v1/work-report?days=${days}`),
  /** Turns the task runner on over the running daemon — no restart. Empty
   *  fields mean the daemon's own suggestion (see status.suggested_hive). */
  enableHive: (hive?: string, repo?: string) => post<{ hive: string; repo: string }>('/v1/hive', { hive: hive ?? '', repo: repo ?? '' }),
  /** The templates' prefill: the repo, the checks it declares, the default budget. */
  taskStarter: () => get<TaskStarter>('/v1/hive/starter'),
  tasks: () => get<Task[]>('/v1/tasks'),
  task: (id: string) => get<TaskDetail>(`/v1/tasks/${encodeURIComponent(id)}`),
  createTask: (req: CreateTaskRequest) => post<TaskDetail>('/v1/tasks', req),
  approve: (id: string, approve: boolean) => post<void>(`/v1/tasks/${encodeURIComponent(id)}/${approve ? 'approve' : 'reject'}`, {}),
  startOrchestrator: () => post<{ session_id: string }>('/v1/orchestrator/start', {}),
  // Emergency stop: kills the orchestrator and every worker it spawned.
  stopOrchestrator: () => post<{ stopped: number }>('/v1/orchestrator/stop', {}),
  status: () => get<Status>('/v1/status').then(noteStatus),
  storage: () => get<StorageReport>('/v1/storage'),
  /** The compression job and the pack — offered, running, last done (lib/dbWork). */
  storagePack: () => get<PackReport>('/v1/storage/pack'),
  /** Pack the database now; answers at once, the pack runs on. */
  startPack: () => post<PackReport>('/v1/storage/pack', {}),
  /** What each live session's process tree and Caprock itself cost (lib/resources.ts). */
  resources: () => get<ResourceReport>('/v1/resources'),
  /** The meter's kept samples after `since` (unix ms), as series: the status bar's popover (lib/resourceHistory.ts). */
  resourceHistory: (since = 0) => get<ResourceHistory>(`/v1/resources/history${since > 0 ? `?since=${since}` : ''}`),
  /** Stop the orphaned pty-hosts nothing runs in. Machine only. */
  reapOrphans: () => post<ReapResult>('/v1/resources/reap', {}),
  /** The machine's memory with each agent's state and the other apps (lib/memory.ts). */
  /** `front` is the session whose tab is in front here: never offered to Free up memory. */
  systemMemory: (front?: string) => get<MemoryReport>(`/v1/system/memory${front ? `?front=${encodeURIComponent(front)}` : ''}`),
  /** Ends the named idle agents Caprock started; the daemon checks each again, `front` included. */
  endIdleAgents: (sessionIds: string[], front?: string) => post<EndIdleResult>('/v1/system/memory/end-idle', front ? { session_ids: sessionIds, front } : { session_ids: sessionIds }),
  /** Ends a heavy agent Caprock started and answers once it has exited (lib/memory.ts restartFresh). */
  restartEnd: (sessionId: string) => post<RestartEnd>('/v1/system/memory/restart', { session_id: sessionId }),
  /**
   * What Caprock itself costs this machine: memory, disk, its disk I/O, duplicates (lib/footprint.ts).
   * `orphans` answers with the orphan list (at most 30 s old), for the open doctor; `fresh` takes it now
   * (Check now). Without `orphans` the counts are the last scan's.
   */
  footprint: (orphans = false, fresh = false, signal?: AbortSignal) => get<Footprint>(orphans ? `/v1/footprint?orphans=1${fresh ? '&fresh=1' : ''}` : '/v1/footprint', signal),
  /**
   * Stop processes the user picked from the doctor's orphan list, each by pid and start time (ADR-059).
   * SIGTERM; `force` sends SIGKILL — only the second click, on one a stop reported still running. Machine only.
   * `skipHeld` (Free up memory) has the daemon refuse one it now holds, such as a test copy whose agent runs.
   */
  stopOrphans: (targets: OrphanTarget[], force = false, skipHeld = false) => post<OrphanStopResult>('/v1/footprint/orphans/stop', {
    targets, ...(force ? { force } : {}), ...(skipHeld ? { skip_held: true } : {}),
  }),
  /** Terminal applications installed here, most preferred first. */
  terminals: () => get<TerminalList>('/v1/terminals'),
  /** Open a session in the user's own terminal app. */
  openTerminal: (id: string, req: { terminal?: string; mode?: OpenTerminalMode }) =>
    post<{ terminal: NativeTerminal; mode: OpenTerminalMode; command: string }>(`/v1/sessions/${encodeURIComponent(id)}/open-terminal`, req),
  /** Editors installed here (F18). Refused off this machine. */
  editors: () => get<EditorList>('/v1/editors'),
  /** Open a folder, or a file at a line, in an editor. Refused off this machine. */
  openInEditor: (req: { path: string; line?: number; editor?: string }) => post<{ editor: Editor }>('/v1/editors/open', req),
  /** Web browsers installed here, the default first (the terminal link chooser). Refused off this machine. */
  browsers: () => get<{ browsers: InstalledBrowser[] }>('/v1/browsers'),
  /** Open an http(s) link in one of them. Refused off this machine. */
  openInBrowser: (req: { browser: string; url: string }) => post<{ browser: InstalledBrowser }>('/v1/browsers/open', req),
  /** Remove sessions from Caprock for good — the machine only (ADR-037). */
  removeSessions: (req: { ids?: string[]; cwd_prefix?: string; dry_run?: boolean }) => post<RemoveResult>('/v1/sessions/remove', req),
  spawn: (req: SpawnRequest) => post<SpawnResult>('/v1/agents', req),
  /** How an owned session's program ended (GET /v1/agents/{id}/exit): the tab of one that exited at once shows it. */
  agentExit: (id: string) => get<AgentExit>(`/v1/agents/${encodeURIComponent(id)}/exit`),
  /** The same, asked quietly: null while it runs or when none is recorded (204), never a refused request in the console. */
  agentExitQuiet: async (id: string): Promise<AgentExit | null> => {
    const res = await fetch(`/v1/agents/${encodeURIComponent(id)}/exit?quiet=1`, { headers: withDevice({ Accept: 'application/json' }) })
    if (res.status === 204) return null
    if (!res.ok) throw new ApiError(res.status, `${res.status} ${res.statusText}`)
    return (await res.json()) as AgentExit
  },
  /** Who macOS asks about for this session, as System Settings lists it (macOS daemons only; ADR-106). */
  sessionPrivacy: (id: string) => get<SessionPrivacy>(`/v1/sessions/${encodeURIComponent(id)}/privacy`),
  /** Opens System Settings' privacy pane on this Mac and shows the program in Finder, on the user's click (ADR-106). */
  openSessionPrivacy: (id: string, pane: 'full_disk' | 'files' = 'full_disk') => post<SessionPrivacy>(`/v1/sessions/${encodeURIComponent(id)}/privacy/open`, { pane }),
  /** GET /v1/attempts/{group}: the attempts started together, with their spend and changes (ADR-052). */
  attempts: (group: string) => get<AttemptsResponse>(`/v1/attempts/${encodeURIComponent(group)}`),
  /** The models an agent's own CLI lists — Codex's on-disk catalog and its
   *  configured default. Empty for the other agents. */
  /** The proposed brief for carrying a session on in a new one (a relay). */
  relayBrief: (id: string) => get<RelayBrief>(`/v1/sessions/${encodeURIComponent(id)}/relay`),
  /** Continue an owned Claude Code session on another provider or sign-in
   *  (ADR-090). The machine only: 403 from a paired device, 409 for a session
   *  Caprock did not start, 400 with the reason when the target cannot take it. */
  continueOn: (id: string, target: ContinueTarget) =>
    post<ContinueOnResult>(`/v1/sessions/${encodeURIComponent(id)}/continue-on`, { target }),
  /** Answer a held automatic move: 'now' moves at once (its background work
   *  stops), 'wait' leaves it to the daemon, which moves once that work ends.
   *  The machine only: 403 from a paired device, 404 when nothing is held. */
  pendingMove: (id: string, action: 'now' | 'wait') =>
    post<PendingMoveResult>(`/v1/sessions/${encodeURIComponent(id)}/pending-move`, { action }),
  /** GET /v1/agents/catalog: every agent here, installed or not, with its models and what it is missing. */
  agentCatalog: () => get<AgentCatalog>('/v1/agents/catalog'),
  /** POST /v1/setup/run: one step of this computer's own checklist, its own
   *  command typed and run in a shell tab here (an agent's Install,
   *  lib/installhere.ts). 409 when the row is done, off or has no command. */
  setupRun: (step: string, agent?: string) => post<LocalSetupRun>('/v1/setup/run', agent ? { step, agent } : { step }),
  /** GET /v1/setup/runs: this computer's checklist runs of the last hour. */
  setupRuns: () => get<{ runs?: LocalSetupRun[] }>('/v1/setup/runs'),
  customAgents: () => get<{ agents: CustomAgent[] }>('/v1/agents/custom'),
  /** PUT /v1/agents/custom: replaces the list; 402 without an active licence. */
  saveCustomAgents: (agents: CustomAgent[]) => post<{ agents: CustomAgent[] }>('/v1/agents/custom', { agents }, 'PUT'),
  /** Saved prompts and commands (ADR-051): all of them, or a session's — every project's and its own project's. */
  savedPrompts: (sessionId?: string) =>
    get<{ items: SavedPrompt[]; max: number }>(`/v1/saved-prompts${sessionId ? `?session=${encodeURIComponent(sessionId)}` : ''}`),
  /** The machine only; a paired device gets 403. */
  addSavedPrompt: (d: SavedDraft) => post<{ item: SavedPrompt }>('/v1/saved-prompts', d),
  updateSavedPrompt: (id: number, d: Partial<SavedDraft>) => post<{ item: SavedPrompt }>(`/v1/saved-prompts/${id}`, d, 'PATCH'),
  removeSavedPrompt: (id: number) => post<void>(`/v1/saved-prompts/${id}`, {}, 'DELETE'),
  /** Project templates (ADR-065; 03-contracts.md § Project templates). The machine only: a paired device gets 403. */
  templates: () => get<{ templates: Template[]; gh: GHStatus }>('/v1/templates'),
  addTemplate: (t: TemplateInput) => post<{ template: Template }>('/v1/templates', t),
  updateTemplate: (id: string, t: TemplateInput) => post<{ template: Template }>(`/v1/templates/${encodeURIComponent(id)}`, t, 'PATCH'),
  removeTemplate: (id: string) => post<void>(`/v1/templates/${encodeURIComponent(id)}`, {}, 'DELETE'),
  /** Reads a template on this click: a GitHub one through the person's own gh. */
  inspectTemplate: (src: { github: string } | { folder: string }) => post<Inspection>('/v1/templates/inspect', src),
  /** Starts making the project; answers at once with the operation (202). */
  fromTemplate: (req: CreateRequest) => post<{ op: TemplateOp; existing: boolean }>('/v1/projects/from-template', req),
  /** A failed, retryable template operation, again from the step it failed at. */
  retryOp: (opId: string) => post<{ op: TemplateOp }>(`/v1/projects/ops/${encodeURIComponent(opId)}/retry`, {}),
  /** Second Brain (03-contracts.md § Second Brain). Writing it is the machine's. */
  brain: (f: BrainFilterQuery = {}) => {
    const qs = new URLSearchParams()
    if (f.q) qs.set('q', f.q)
    if (f.project) qs.set('project', f.project)
    if (f.since) qs.set('since', String(f.since))
    if (f.until) qs.set('until', String(f.until))
    if (f.limit) qs.set('limit', String(f.limit))
    if (f.sample) qs.set('sample', String(f.sample))
    if (f.summaries) qs.set('summaries', '1')
    const tail = qs.toString()
    return get<BrainGraph>(`/v1/brain${tail ? `?${tail}` : ''}`)
  },
  brainVaults: () => get<{ vaults: BrainVault[] }>('/v1/brain/vaults'),
  addBrainVault: (path: string, agents = false) => post<{ vault: BrainVault }>('/v1/brain/vaults', { path, agents }),
  patchBrainVault: (id: number, agents: boolean) => post<{ vault: BrainVault }>(`/v1/brain/vaults/${id}`, { agents }, 'PATCH'),
  refreshBrainVault: (id: number) => post<{ vault: BrainVault }>(`/v1/brain/vaults/${id}/refresh`, {}),
  removeBrainVault: (id: number) => post<void>(`/v1/brain/vaults/${id}`, {}, 'DELETE'),
  omi: () => get<OmiStatus>('/v1/omi'),
  omiStart: (more: boolean) => post<{ auth_url: string; flow: string }>('/v1/omi/oauth/start', { more }),
  omiFlow: (id: string) => get<OmiFlow>('/v1/omi/oauth/flow?id=' + encodeURIComponent(id)),
  omiKey: (key: string, more: boolean) => post<OmiStatus>('/v1/omi/key', { key, more }, 'PUT'),
  /** Conversations and to-dos, on or off; off with `remove` deletes those here. */
  omiMore: (on: boolean, remove = false) => post<OmiStatus>('/v1/omi/more', { on, remove }),
  omiConversation: (memory: number, transcript: boolean, cursor = '') =>
    get<OmiConversation>(`/v1/omi/conversations/${memory}${transcript ? `?transcript=1&cursor=${encodeURIComponent(cursor)}` : ''}`),
  /** Memories held from each wearable's export. */
  brainImports: () => get<{ memories: Partial<Record<ImportSource, number>> }>('/v1/brain/imports'),
  importWearable: async (file: File): Promise<BrainImportResult> => {
    const res = await fetch(`/v1/brain/imports?name=${encodeURIComponent(file.name)}`, { method: 'POST', headers: withDevice({ 'Content-Type': 'application/octet-stream' }), body: file })
    if (!res.ok) {
      let b: unknown
      try { b = await res.json() } catch { /* not JSON */ }
      throw new ApiError(res.status, `${res.status} ${res.statusText}`, b)
    }
    return (await res.json()) as BrainImportResult
  },
  removeBrainImport: (source: ImportSource) => post<{ removed: number }>(`/v1/brain/imports/${source}`, {}, 'DELETE'),
  omiTasks: () => get<{ tasks: OmiTask[] }>('/v1/omi/tasks'),
  /** Creates a GitHub issue from a to-do, with this title and text: only on the user's click. */
  omiTaskIssue: (id: number, issue: { project_id: number; title: string; body: string }) => post<OmiTask>(`/v1/omi/tasks/${id}/issue`, issue),
  omiRead: () => post<{ started: boolean }>('/v1/omi/read', {}),
  omiDisconnect: (memories: boolean) => post<{ disconnected: boolean; removed: number }>(`/v1/omi${memories ? '?memories=1' : ''}`, {}, 'DELETE'),
  pocket: () => get<PocketStatus>('/v1/pocket'),
  /** Checked by Pocket with one small read before it is kept. */
  pocketKey: (key: string) => post<PocketStatus>('/v1/pocket/key', { key }, 'PUT'),
  pocketRead: () => post<{ started: boolean }>('/v1/pocket/read', {}),
  pocketDisconnect: (memories: boolean) => post<{ disconnected: boolean; removed: number }>(`/v1/pocket${memories ? '?memories=1' : ''}`, {}, 'DELETE'),
  brainCopies: () => get<{ copies: BrainCopy[] }>('/v1/brain/copies'),
  addBrainCopy: (dir: string, subfolder = '', personal = false) =>
    post<{ copy: BrainCopy; result: BrainCopyResult }>('/v1/brain/copies', { dir, subfolder, personal }),
  patchBrainCopy: (id: number, patch: { on?: boolean; personal?: boolean }) =>
    post<{ copy: BrainCopy; result?: BrainCopyResult }>(`/v1/brain/copies/${id}`, patch, 'PATCH'),
  writeBrainCopy: (id: number) => post<{ copy: BrainCopy; result: BrainCopyResult }>(`/v1/brain/copies/${id}/write`, {}),
  removeBrainCopy: (id: number) => post<{ removed: number; kept: BrainCopyKept[] }>(`/v1/brain/copies/${id}`, {}, 'DELETE'),
  brainStatus: () => get<BrainStatus>('/v1/brain/status'),
  /** One 2nd Brain across the user's computers (ADR-118): this computer's home and the computers it shares with. */
  brainSync: () => get<BrainSyncStatus>('/v1/brain/sync'),
  /** Pick the computer this one takes as its brain's home; '' is the first allowed. */
  setBrainHome: (device: string) => post<BrainSyncStatus>('/v1/brain/sync/home', { device }, 'PUT'),
  /** A round with every computer this one links, now. */
  brainSyncNow: () => post<BrainSyncStatus>('/v1/brain/sync/now', {}),
  /** What the reads spent over the last `days` local days (1–90). */
  brainSpend: (days = 14) => get<BrainSpend>(`/v1/brain/spend?days=${days}`),
  mcpAgents: () => get<McpAgents>('/v1/mcp/agents'),
  mcpConnect: (agent: string) => post<McpAgent>(`/v1/mcp/agents/${agent}/connect`, {}),
  mcpDisconnect: (agent: string) => post<McpAgent>(`/v1/mcp/agents/${agent}/disconnect`, {}),
  brainHandoff: (project: string) => get<BrainHandoffView>(`/v1/brain/handoff?project=${encodeURIComponent(project)}`),
  brainNode: (id: number) => get<{ node: BrainNode; links: BrainLink[]; sources?: BrainNoteSource[] }>(`/v1/brain/nodes/${id}`),
  /** The names the iPhone app's dictation expects (lib/dictationVocab): `project`'s first, then the most used. */
  brainDictation: (project = '', limit = 30) =>
    get<{ names: BrainDictationName[] }>(`/v1/brain/dictation?${new URLSearchParams({ ...(project ? { project } : {}), limit: String(limit) })}`),
  /** Conflicting decisions: the open ones by default, and how many are open. */
  brainConflicts: (state: 'open' | 'resolved' | 'dismissed' | 'all' = 'open') =>
    get<{ conflicts: BrainConflict[]; open: number }>(`/v1/brain/conflicts?state=${state}`),
  /** The open conflicts next in line, the oldest used first: at most `shown` (2) of the `open`. */
  brainConflictsTurn: () =>
    get<{ conflicts: BrainConflict[]; open: number; shown: number }>('/v1/brain/conflicts?turn=1'),
  /** A rule replacing both decisions, written by the reader within the daily limit — or none, with why (machine only). */
  draftBrainRule: (id: number) => post<{ draft: BrainRuleDraft }>(`/v1/brain/conflicts/${id}/draft`, {}),
  /** Save a new rule: it supersedes both decisions and closes the conflict (machine only). */
  ruleBrainConflict: (id: number, title: string, summary: string) =>
    post<{ conflict: BrainConflict; node: BrainNode }>(`/v1/brain/conflicts/${id}`, { action: 'rule', title, summary }),
  /** Keep one memory of a conflict: it supersedes the other (machine only). */
  keepBrainConflict: (id: number, keep: number) => post<{ conflict: BrainConflict }>(`/v1/brain/conflicts/${id}`, { action: 'keep', keep }),
  /** Not a conflict: closed for good, never raised again (machine only). */
  dismissBrainConflict: (id: number, note = '') => post<{ conflict: BrainConflict }>(`/v1/brain/conflicts/${id}`, { action: 'dismiss', note }),
  dropBrain: (d: BrainDrop) => post<{ node: BrainNode; created: boolean }>('/v1/brain/nodes', d),
  patchBrain: (id: number, p: Partial<Pick<BrainNode, 'kind' | 'title' | 'summary' | 'pinned'>>) =>
    post<{ node: BrainNode }>(`/v1/brain/nodes/${id}`, p, 'PATCH'),
  removeBrain: (id: number) => post<void>(`/v1/brain/nodes/${id}`, {}, 'DELETE'),
  linkBrain: (from: number, to: number, kind: BrainEdgeKind = 'relates') => post<void>('/v1/brain/links', { from, to, kind }),
  /** Every edge between two nodes; with `kind`, only that one edge from → to (undoing a supersedes). */
  unlinkBrain: (from: number, to: number, kind?: BrainEdgeKind) => post<void>('/v1/brain/links', kind ? { from, to, kind } : { from, to }, 'DELETE'),
  /** The automatic extraction: on or off and its limits (machine only). Turning it on wakes the reader at once. */
  brainSettings: (b: BrainSettings) => post<BrainAutoStatus>('/v1/brain/settings', b, 'PUT'),
  /** Asks the user's own API for one word; nothing of a session is in it. */
  brainAPICheck: () => post<{ ok: boolean; error?: string }>('/v1/brain/api/check', {}),
  /** The cloud backup (ADR-119): loopback only. `on` answers the new recovery key once, or none when an existing key carries on. */
  brainBackup: () => get<BrainBackupStatus>('/v1/brain/backup'),
  brainBackupOn: () => post<{ key?: string; status: BrainBackupStatus }>('/v1/brain/backup/on', {}),
  brainBackupConfirm: () => post<BrainBackupStatus>('/v1/brain/backup/confirm', {}),
  brainBackupOff: () => post<BrainBackupStatus>('/v1/brain/backup/off', {}),
  brainBackupNow: () => post<BrainBackupStatus>('/v1/brain/backup/now', {}),
  brainBackupKey: () => post<{ key: string }>('/v1/brain/backup/key', {}),
  /** The backups a typed recovery key opens; "" is this computer's own key. */
  brainBackupList: (key: string) => post<BrainBackupListing>('/v1/brain/backup/list', { key }),
  brainBackupRestore: (b: { key: string; id: string; mode: 'merge' | 'replace'; keep: boolean }) =>
    post<BrainBackupRestore>('/v1/brain/backup/restore', b),
  brainBackupDelete: () => post<BrainBackupStatus>('/v1/brain/backup/cloud', {}, 'DELETE'),
  /** 2nd Brain Cloud: the payment link to open, carrying this computer's subscription hash. */
  brainCloudSubscribe: (period: 'month' | 'year') => post<{ url: string; status: BrainBackupStatus }>('/v1/brain/backup/subscribe', { period }),
  /** Asks caprock.dev about the subscription now. */
  brainCloudRefresh: () => post<BrainBackupStatus>('/v1/brain/backup/refresh', {}),
  brainCloudSync: () => post<{ status: BrainBackupStatus }>('/v1/brain/backup/sync', {}),
  /** What reading the last `days` would take; with run, starts it (needs building on). */
  brainBackfill: (days: number, run = false) => post<BrainEstimate>('/v1/brain/backfill', { days, dry_run: !run }),
  /** The Inbox (03-contracts.md § Inbox). Saving and deleting: the machine and a controller. */
  inbox: () => get<{ items: InboxItem[]; max: number }>('/v1/inbox'),
  addInbox: (d: InboxDraft) => post<{ item: InboxItem }>('/v1/inbox', d),
  removeInbox: (id: number) => post<void>(`/v1/inbox/${id}`, {}, 'DELETE'),
  /** An item's image, for a thumbnail: a blob, since an <img> cannot carry a paired device's token. */
  inboxFile: async (id: number, n: number): Promise<Blob> => {
    const res = await fetch(`/v1/inbox/${id}/files/${n}`, { headers: withDevice() })
    if (!res.ok) throw new ApiError(res.status, `${res.status} ${res.statusText}`)
    return res.blob()
  },
  /** Settings → Agents → Subscriptions (ADR-048). */
  subscriptions: () => get<SubscriptionsResponse>('/v1/subscriptions'),
  /** The rates behind the plan figures beside a cost (lib/planShare.ts); read as unknown and checked there. */
  planShare: () => get<unknown>('/v1/plan-share'),
  /** 402 at the free number without a licence. */
  addSubscription: (agent: SubscriptionAgentId, label: string) => post<Subscription>('/v1/subscriptions', { agent, label }),
  /** Rename, Make default, or set a plan (null clears it). `agent` names whose own sign-in "default" is. */
  updateSubscription: (id: string, patch: { agent?: SubscriptionAgentId; label?: string; make_default?: boolean; plan?: SubscriptionPlan | null }) =>
    post<Subscription>(`/v1/subscriptions/${encodeURIComponent(id)}`, patch, 'PATCH'),
  /** 409 while a session Caprock started runs on it. */
  removeSubscription: (id: string) => post<void>(`/v1/subscriptions/${encodeURIComponent(id)}`, {}, 'DELETE'),
  agentModels: (agent: string) =>
    get<{ agent: string; default?: string; models: { id: string; label: string }[] }>(`/v1/agents/models?agent=${encodeURIComponent(agent)}`),
  signal: (id: string, action: 'pause' | 'resume' | 'kill' | 'end') => post<void>(`/v1/agents/${encodeURIComponent(id)}/signal`, { action }),
  /**
   * Write a pasted or dropped file and get back the path Claude Code can read.
   * `name` is the file's own name: the daemon keeps a sanitised copy of it and
   * decides what is accepted by its extension, because a browser leaves
   * `type` empty for Markdown, CSV, JSON and source files.
   *
   * Base64 inside JSON rather than a raw upload, because the daemon's forgery
   * guard turns away a state-changing request that is not `application/json` —
   * and `image/png` is a simple content type, so a raw upload would have been
   * an endpoint any page in the browser could use to write files into the
   * user's data directory.
   */
  paste: (file: { name: string; type: string; data: string }) => post<{ path: string }>('/v1/paste', file),
  /** Opens a video a prompt names in the system's own player (the chat's video tile). */
  openVideo: (eventId: number, path: string) => post<void>(`/v1/events/${eventId}/video/open`, { path }),
  agentInput: (id: string, data: string) => post<void>(`/v1/agents/${encodeURIComponent(id)}/input`, { data }),
  /** Saved files (paste) typed in as the desktop terminal types a dropped one:
   *  each image its own bracketed paste when the session asked for paste. */
  agentPaths: (id: string, paths: readonly string[]) => post<void>(`/v1/agents/${encodeURIComponent(id)}/input`, { paths }),
  /** The messages waiting for an owned session's turn to end, and why (ADR-053). */
  queue: (id: string) => get<QueueView>(`/v1/agents/${encodeURIComponent(id)}/queue`),
  /** The Queue view: every owned session, what waits in its queue, rough estimates, recent turns. */
  queueBoard: () => get<QueueBoard>('/v1/queue'),
  /** The Work board: live sessions with their pull requests, tasks, queued messages, each repository's release cadence. */
  work: () => get<Work>('/v1/work').then((w) => (w && Array.isArray(w.sessions) ? { ...w, sessions: tidySessions(w.sessions) } : w)),
  /** The Jarvis digest: what needs you, every live agent, the day so far (ADR-094); deterministic, no model. */
  jarvis: () => get<JarvisDigest>('/v1/jarvis'),
  /** The chat field's send: typed in now at the prompt, otherwise queued. */
  queueSend: (id: string, text: string) => post<QueueSendResult>(`/v1/agents/${encodeURIComponent(id)}/queue`, { text }).then(answered),
  queueEdit: (id: string, qid: number, text: string) => post<QueueView>(`/v1/agents/${encodeURIComponent(id)}/queue/${qid}`, { text }, 'PATCH'),
  queueCancel: (id: string, qid: number) => post<QueueView>(`/v1/agents/${encodeURIComponent(id)}/queue/${qid}`, {}, 'DELETE'),
  /** Type one in now, whatever the turn is doing; 409 while a prompt is on the screen. */
  queueSendNow: (id: string, qid: number) => post<QueueView>(`/v1/agents/${encodeURIComponent(id)}/queue/${qid}/send`, {}),
  /** Send messages an ended session never got to a new session of the same agent in the same folder (resumed when it can be); no ids is all of them. */
  queueResend: (id: string, ids?: readonly number[]) => post<QueueResendResult>(`/v1/agents/${encodeURIComponent(id)}/queue/resend`, ids?.length ? { ids } : {}),
  /** A session's last compaction, whether one runs or waits, and what this machine's keep (ADR-085). */
  compaction: (id: string) => get<CompactionView>(`/v1/sessions/${encodeURIComponent(id)}/compaction`),
  /** A period's compactions: count, estimated cost, saved and net — a range as /v1/stats/summary reads it, or a window in unix ms. */
  compactionPeriod: (w: { range: string } | { from: number; to: number }) =>
    get<CompactionPeriod>('range' in w ? `/v1/stats/compactions?range=${encodeURIComponent(w.range)}` : `/v1/stats/compactions?from=${w.from}&to=${w.to}`),
  /** Compact context: /compact typed into a session Caprock started, now or when its turn ends. */
  compact: (id: string) => post<QueueSendResult>(`/v1/agents/${encodeURIComponent(id)}/compact`, {}),
  /** The `/` picker: the session's slash commands. */
  sessionCommands: (id: string) => get<{ agent: string; commands: SlashCommand[] }>(`/v1/sessions/${encodeURIComponent(id)}/commands`),
  /** The session's MCP servers and claude.ai connectors with their state, from
   *  `claude mcp list` on the computer it runs on (#1345). Kept there a minute;
   *  `refresh` runs it again. A session on another computer: pass `machine`
   *  (a read through /v1/m/{machine}/…); see mcpReadError for an old Caprock there. */
  sessionMCP: (id: string, opts?: { refresh?: boolean; machine?: string }) =>
    get<SessionMCP>(`${opts?.machine ? `/v1/m/${encodeURIComponent(opts.machine)}` : ''}/v1/sessions/${encodeURIComponent(id)}/mcp${opts?.refresh ? '?refresh=1' : ''}`),
  /** Codex as Claude's helper in the session's project (#1351), on or off,
   *  on the computer the session runs on; takes effect in a new session. */
  setCodexHelper: (id: string, on: boolean, opts?: { machine?: string }) =>
    post<{ on: boolean }>(`${opts?.machine ? `/v1/m/${encodeURIComponent(opts.machine)}` : ''}/v1/sessions/${encodeURIComponent(id)}/codex-helper`, { on }, 'PUT'),
  /** The `@` picker: the files in the session's working directory. */
  sessionFiles: (id: string) => get<{ files: string[]; truncated?: boolean }>(`/v1/sessions/${encodeURIComponent(id)}/files`),
  /** The permission prompt an owned session is waiting on, or null (ADR-035). */
  permission: (id: string) => get<{ permission: Permission | null }>(`/v1/agents/${encodeURIComponent(id)}/permission`),
  /** Answer it: the daemon presses the key, while `promptId` is still the one waiting (409 otherwise). */
  answerPermission: (id: string, promptId: string, choice: PermissionChoice) =>
    post<void>(`/v1/agents/${encodeURIComponent(id)}/permission`, { id: promptId, choice }).then(answered),
  /** Answer the question dialog (AskUserQuestion) the session waits on: an
   *  option (0-based) or text on its Other row (ADR-096). 409 when that
   *  dialog is not on the screen, 422 for one only the terminal answers. */
  answerQuestion: (id: string, answer: { option: number } | { text: string }) =>
    post<void>(`/v1/agents/${encodeURIComponent(id)}/answer`, answer).then(answered),
  /** A session's permission mode and, for one Caprock started, what can change it (ADR-054). */
  permissionMode: (id: string) => get<PermissionModeView>(`/v1/sessions/${encodeURIComponent(id)}/permission-mode`),
  /** Switch an owned session's mode by Shift+Tab, or with `restart`, resume it in a new process in that mode. */
  setPermissionMode: (id: string, mode: string, restart = false) =>
    post<PermissionModeView>(`/v1/agents/${encodeURIComponent(id)}/permission-mode`, { mode, restart }),
  /** Put an owned Claude Code or Codex session on another model, effort or both, for that session only (ADR-135). */
  setSessionModel: (id: string, pick: { model?: string; effort?: string }) =>
    post<SessionModel>(`/v1/agents/${encodeURIComponent(id)}/model`, pick),
}

/** POST /v1/agents/{id}/model: what the agent says the session runs on now. */
export interface SessionModel { session_id: string; model: string; effort?: string }

/** GET /v1/sessions/{id}/permission-mode (ADR-054). */
export interface PermissionModeView {
  session_id: string
  /** Claude Code's word: default, acceptEdits, plan, bypassPermissions, auto, dontAsk; '' unknown. */
  mode: string
  /** Where it was learned: the footer now, a hook, a switch Caprock saw take, the command line. */
  source?: 'screen' | 'hook' | 'switch' | 'launch'
  /** A Claude Code session Caprock started and holds: the mode can be changed here. */
  switchable: boolean
  /** Modes Shift+Tab reaches in this process ("auto" only if the account has it). */
  in_session?: string[]
  /** Modes only a restart in a new process reaches. */
  restart?: string[]
  /** What keeps a switch from happening now. */
  waiting?: QueueWaiting
}

/** One subagent working in a session (GET /v1/sessions/{id}/subagents). */
export interface Subagent {
  agent_id: string
  /** "general-purpose", "Explore"…; absent when no hook named one. */
  agent_type?: string
  /** What the parent asked it to do, when its launch says. */
  description?: string
  tool_calls: number
  /** Unix ms. */
  started_at: number
  last_at: number
  /** Its newest call: the tool, its short line, when it started (unix ms). */
  tool?: string
  detail?: string
  tool_at?: number
  /**
   * Roughly what it is doing now, at most 60 characters, and where that came
   * from: its newest call's own description ("call"), its tool and target
   * ("tool", "Editing Cockpit.tsx") or the task it was spawned with ("task").
   * Absent when none says anything, and from a daemon that predates it.
   */
  doing?: string
  doing_from?: 'call' | 'tool' | 'task'
  /** That call has no result yet. */
  running: boolean
  /** Its newest event is a permission prompt. */
  asking: boolean
  /** The model of its newest turn, and the table's short name ("Haiku 4.5"); absent before its first turn. */
  model?: string
  model_display?: string
  /** What its own calls cost so far; absent when unknown (no turn yet, or one the table could not price). */
  cost_usd?: number
}

/** A subagent that finished lately (GET /v1/sessions/{id}/subagents `recent`). */
export interface SubagentDone {
  agent_id: string
  agent_type?: string
  description?: string
  tool_calls: number
  /** Unix ms: its first event in the window, and its SubagentStop. */
  started_at: number
  stopped_at: number
  /** Set when it never sent its SubagentStop and is read as stopped: restart — its parent's process started again; ended — the session ended; quiet — silent 15 min behind an idle parent. stopped_at is then the restart, else its newest event. */
  ended_by?: 'restart' | 'ended' | 'quiet'
  model?: string
  model_display?: string
  cost_usd?: number
}

export interface SubagentsNow {
  working: Subagent[]
  /** How many stopped in the same window after making a tool call. */
  finished: number
  /** The newest of those, three unless `recent` asked for more (at most 30). Absent from a daemon that predates it. */
  recent?: SubagentDone[]
  /** What every subagent of the session has cost; absent when any is unknown. */
  cost_usd?: number
  /** Only when asked with `hour`, and absent from a daemon that predates it. */
  hour?: SubagentHour
}

/** A `codex exec` run's state: queued is not knowable, a run not yet started has no file (ADR-121). */
export type CodexRunState = 'running' | 'done' | 'retried' | 'failed'

/** One `codex exec` run of a batch (GET /v1/sessions/{id}/codex-runs). */
export interface CodexRun {
  /** The run's own Codex session. */
  session_id: string
  /** Unix ms; `ended_at` absent while it runs. */
  started_at: number
  ended_at?: number
  state: CodexRunState
  tokens: number
  /** At list price; absent when its model is unknown. */
  cost_usd?: number
  /** The worker track it ran on, from 0. */
  lane: number
  linked_by: 'process' | 'bash'
}

/** A session's consecutive `codex exec` runs from one directory, under one agent. */
export interface CodexBatch {
  /** Its first run's session id. */
  id: string
  /** The subagent that started it; absent for the main thread. */
  agent_id?: string
  cwd: string
  started_at: number
  /** Absent while any runs. */
  ended_at?: number
  runs: CodexRun[]
  count: number
  done: number
  running: number
  failed: number
  retried: number
  /** The most runs at work at once. */
  parallel: number
  tokens: number
  /** Absent when any run's cost is unknown. */
  cost_usd?: number
}

export interface CodexRunsNow {
  batches: CodexBatch[]
}

/** How many subagents worked in each minute of the last hour, oldest first. */
export interface SubagentHour {
  /** The first minute's start, unix ms; the last minute is the one now is in. */
  start: number
  step_ms: number
  counts: number[]
  peak: number
}

/** One call in a subagent's activity feed (GET /v1/sessions/{id}/subagents/{agent}). */
export interface SubagentCall {
  /** Its tool.pre event id: the cursor `before` pages by. */
  id: number
  tool_use_id?: string
  tool: string
  /** Its short line, as the tool list writes it. */
  detail?: string
  /** The command it ran, when `detail` is not that command (its description, or the command with its noise stripped): for the hover. */
  command?: string
  /** Unix ms; `ended_at` absent while it has no result. */
  started_at: number
  ended_at?: number
  error?: boolean
}

/** One subagent opened up (GET /v1/sessions/{id}/subagents/{agent}). */
export interface SubagentDetail {
  agent_id: string
  agent_type?: string
  /** The parent's Agent/Task call input; absent when no call is linked. */
  description?: string
  prompt?: string
  subagent_type?: string
  parent_tool_use_id?: string
  background?: boolean
  state: 'working' | 'finished' | 'quiet'
  /** With state quiet: read as stopped though heard from lately, and why (as SubagentDone's `ended_by`). */
  ended_by?: 'restart' | 'ended' | 'quiet'
  asking: boolean
  started_at: number
  last_at: number
  stopped_at?: number
  /** What it returned to its parent; absent while it works or when none was recorded. */
  result?: string
  /** The newest calls, oldest first; `earlier` is how many came before them. */
  calls: SubagentCall[]
  earlier: number
  stats: {
    tool_calls: number
    turns: number
    tokens: TokenDelta
    duration_ms: number
    /** The costliest tool kinds, at most four; `tool` empty for turns that only wrote. */
    by_tool: { tool: string; calls: number; cost_usd?: number }[]
    model?: string
    model_display?: string
    /** Absent when unknown: no turn, or one the table could not price. */
    cost_usd?: number
  }
}

/** One entry of the agent's own task list (GET /v1/sessions/{id}/todos). */
export interface TodoItem {
  id: string
  text: string
  status: 'pending' | 'in_progress' | 'completed' | 'cancelled'
  /** What the agent says while doing it ("Running the tests"); absent when it gave none. */
  active_form?: string
}

export interface SessionTodos {
  items: TodoItem[]
  /** Unix ms of the call that last changed the list; 0 when it never kept one. */
  updated_at: number
}

/** One message waiting for a session's turn to end (ADR-053). */
export interface QueuedMessage {
  id: number
  session_id: string
  text: string
  created_at: number
  updated_at: number
  /** Where it came from: 'telegram' for a forward to the paired bot (ADR-081); absent for Caprock's own field. */
  via?: string
  /** Unix ms the session's process was found gone with this message still waiting (ADR-053, 2026-10-27); absent while it waits. */
  undelivered_at?: number
}

/** What holds a queued message: the turn, a permission prompt, a question, a session still starting (start); '' nothing. */
export type QueueWaiting = '' | 'turn' | 'permission' | 'question' | 'start'

export interface QueueView {
  session_id: string
  messages: QueuedMessage[] | null
  waiting: QueueWaiting
  /** What the session's process ended before typing in, oldest first, kept 7 days. */
  undelivered?: QueuedMessage[] | null
  /** What Caprock typed in that the session has not recorded as a prompt
   *  yet (2026-12-01): held by Claude Code until its turn ends. Absent from
   *  an older daemon, which keeps no such list. */
  typed?: TypedMessage[] | null
  /** What Caprock typed in whose turn ended with no recorded prompt carrying
   *  it: sent, not shown in the transcript. Absent from a daemon older than
   *  this list. */
  unrecorded?: TypedMessage[] | null
}

/** A message typed into a session's prompt, not yet recorded by it. */
export interface TypedMessage {
  id: number
  text: string
  /** RFC 3339, when it was typed. */
  at: string
}

/** POST /v1/agents/{id}/queue/resend: the session the messages now wait in. */
export interface QueueResendResult {
  session_id: string
  /** It continues the ended conversation (--resume) rather than starting fresh. */
  resumed: boolean
  /** A new process was started for them (false: the session runs again and took them back). */
  started: boolean
  queue: QueueView
}

/** An estimate in ms from the board's `now`: median and the p25–p75 range. */
export interface ETA {
  lo_ms: number
  mid_ms: number
  hi_ms: number
}

/** What the estimates are made from: the project's newest finished Claude Code turns. */
export interface TurnEstimate {
  turns: number
  p25_ms: number
  median_ms: number
  p75_ms: number
}

export interface BoardItem extends QueuedMessage {
  /** 1 = typed in when the current turn ends. */
  position: number
  start?: ETA
  finish?: ETA
}

/** One session Caprock started, as the Queue view shows it (GET /v1/queue). */
export interface BoardSession {
  session_id: string
  agent: string
  title?: string
  project?: string
  dir?: string
  branch?: string
  waiting: QueueWaiting
  /** Unix ms the running turn's prompt went in; absent when not known. */
  turn_started_at?: number
  todo?: BoardTodo
  queue: BoardItem[]
  turn_left?: ETA
  /** When a message added now would start; absent when it cannot be estimated. */
  free_in?: ETA
  estimate?: TurnEstimate
  estimate_note?: string
}

export interface BoardDone {
  session_id: string
  agent: string
  title?: string
  project?: string
  prompt: string
  started_at: number
  ended_at: number
  queued?: boolean
  failed?: boolean
}

export interface QueueBoard {
  now: number
  sessions: BoardSession[]
  done: BoardDone[]
  done_since: number
}

/** The agent's own task list in short: the step it is on, how many are done of how many. */
export interface BoardTodo {
  active?: string
  done: number
  total: number
}

/** What an agent session is doing, as the Work board says it. */
export type WorkState = 'working' | 'permission' | 'question' | 'at_prompt' | 'background'

/** A pull request a session opened or was recorded on. */
export interface WorkPR {
  number: number
  url: string
  title?: string
  opened_at?: number
  merged_at?: number
  /** Its own command closed it (a merge aside); GitHub may say closed without it. */
  closed_at?: number
}

/** One thing waiting on the person (GET /v1/jarvis `needs_you`). */
export interface JarvisNeed {
  kind: 'permission' | 'question' | 'approval' | 'loop'
  /** '' for an orchestrator approval with no session. */
  session_id: string
  project: string
  /** Short, one line, plain words: "Wants to run: git push origin feat/x". */
  title: string
  /** The question asked, the call's input, the loop's repeated call. */
  detail?: string
  /** Unix ms when it started waiting. */
  since: number
  /** Only for kind approval: the task to approve. */
  approval_id?: string
  /** Caprock started the session and holds its terminal, so it may type into it (rule 7). */
  controllable: boolean
}

/** The agent's own task list, folded (GET /v1/jarvis). */
export interface JarvisPlan {
  done: number
  total: number
  /** The item in progress, else the first pending one; '' when all are done. */
  current: string
}

/** One live session (GET /v1/jarvis `agents`). */
export interface JarvisAgent {
  session_id: string
  project: string
  dir: string
  /** "claude", "codex", "gemini", "opencode", … */
  agent: string
  /** The session's display title, '' when it has none yet. */
  title: string
  state: 'working' | 'waiting' | 'idle' | 'stuck'
  /** What it is doing now, "Editing Cockpit.tsx"; '' when unknown. */
  now: string
  /** null when the agent keeps no task list. */
  plan: JarvisPlan | null
  cost_today_usd: number
  /** Unix ms. */
  started_at: number
  last_activity_at: number
  controllable: boolean
}

/** GET /v1/jarvis: one deterministic digest of every live agent (ADR-094). */
export interface JarvisDigest {
  /** Unix ms. */
  generated_at: number
  headline: {
    /** Counts over live sessions. */
    working: number
    waiting_you: number
    stuck: number
    live: number
    /** Every session with activity today (local day), and what today cost. */
    sessions_today: number
    cost_today_usd: number
  }
  /** Most urgent first: permission, question, approval, loop. */
  needs_you: JarvisNeed[]
  /** Waiting first, then stuck, working, idle; newest activity first within a state. */
  agents: JarvisAgent[]
  /** Projects with live sessions, most live first. */
  projects: { name: string; live: number; waiting: number }[]
}

/** One live agent session on the Work board (GET /v1/work). */
export interface WorkSession {
  session_id: string
  agent: string
  /** Caprock started it (true), or it runs in the person's own terminal (false). */
  owned: boolean
  model?: string
  model_display?: string
  subscription?: string
  name?: string
  description?: string
  description_source?: string
  project: string
  repo_root?: string
  worktree?: string
  branch?: string
  /** It works on the repository's default branch. */
  on_default?: boolean
  started_at: number
  /** When it last did work (unix ms). */
  worked_at?: number
  state: WorkState
  turn_started_at?: number
  turn_left?: ETA
  estimate?: TurnEstimate
  estimate_note?: string
  todo?: BoardTodo
  /** At API list price, not a bill. */
  cost_usd: number
  today_usd: number
  prs: WorkPR[]
  /** How its pull requests were found: its branch's, the ones recorded on it, none. */
  link: 'branch' | 'recorded' | 'none'
  link_note?: string
}

/** A hive task (Tasks), when the hive is on. */
export interface WorkTask {
  id: string
  title: string
  status: string
  session_id?: string
  branch?: string
  budget_usd: number
  spent_usd: number
}

/** A message waiting for an owned session's turn to end (ADR-053). */
export interface WorkQueued {
  session_id: string
  position: number
  text: string
  start?: ETA
  finish?: ETA
}

/** One changelog entry as release notes say it (`api.WorkEntry`). */
export interface WorkEntry {
  /** The entry whole, its scope taken off, markdown dropped; at most 280 characters. */
  text: string
  scope?: string
  /** Added, Changed, Deprecated, Removed, Fixed or Security; absent when none is said. */
  kind?: string
  /** master: on the default branch; pr: on the batch pull request's branch alone. */
  source?: 'master' | 'pr'
}

/** A repository on the Work board: its release cadence and what waits for the next release. */
export interface WorkRepo {
  root: string
  name: string
  /** owner/name on GitHub; absent when the remote is not GitHub's. */
  remote?: string
  /** The session the repository's Pipeline answer is read through. */
  via_session: string
  live: number
  /** CHANGELOG's [Unreleased] section on `ref`, as of the last fetch; `kinds`
   *  counts its entries by Keep a Changelog kind (Added, Fixed, …), absent from
   *  an older daemon or when no entry has a kind. */
  unreleased?: {
    ref: string; items: string[]; count: number; more?: boolean; kinds?: Partial<Record<string, number>>
    /** The same entries whole, in plain words (since 2026-11-19): the right panel's release notes. */
    entries?: WorkEntry[]
    /** The open batch pull request whose branch's fragments were added (read locally, never fetched). */
    via?: { number: number; head: string; sha: string }
  }
  /** The CHANGELOG's newest released section on `ref`: the notes of the release just cut. */
  released?: { version: string; entries: WorkEntry[]; count: number }
  tags?: { last?: { name: string; at: number }; gap_median_ms?: number; gaps: number }
  /** Commits on the default branch since the last tag. */
  ahead_of_tag?: number
}

/** GET /v1/work: the work on its way to a release, across the machine. */
export interface Work {
  now: number
  day_start: number
  sessions: WorkSession[]
  tasks?: WorkTask[]
  hive: 'on' | 'off'
  queued: WorkQueued[]
  repos: WorkRepo[]
  totals: { live: number; working: number; waiting_you: number; today_usd: number; machine_today_usd: number }
}

export interface QueueSendResult {
  sent: boolean
  queued?: QueuedMessage
  /** The message as typed in, when sent (a daemon from 2026-12-01 on). */
  typed?: TypedMessage
  queue: QueueView
}

/** One finished compaction, from the transcript's compact_boundary and the turn after it. */
export interface Compaction {
  /** unix ms */
  at: number
  trigger: 'auto' | 'manual' | string
  pre_tokens: number
  /** The context after: the boundary's own postTokens when Claude Code wrote one,
   *  else the next main-thread turn's prompt; absent until either is known. */
  post_tokens?: number
  duration_ms?: number
}

/** What this machine's own measured compactions kept of the context. */
export interface CompactionStats {
  count: number
  /** Shares of the context before, 0–1. */
  median_kept: number
  p90_kept: number
  median_pre: number
  median_post: number
  /** unix ms */
  from: number
  to: number
  /** Median time a compaction took, over the ones Claude Code timed; absent with fewer than five timed. */
  median_duration_ms?: number
}

/** GET /v1/sessions/{id}/compaction. */
export interface CompactionView {
  session_id: string
  last?: Compaction
  running: boolean
  /** The PreCompact hook's time while running, unix ms. */
  running_since?: number
  queued: boolean
  /** Absent with fewer than five measured on this machine. */
  typical?: CompactionStats
  /** What `last` cost and has saved since — estimates; absent until the daemon's minute pass has made its row. */
  estimate?: CompactionEstimate
}

/** One point of a savings series: the cumulative estimated saving at a moment (unix ms). */
export interface SavingPoint { at: number; saved_usd: number }

/** A compaction's estimated cost and saving (.ai/03-contracts.md § Compaction stats DDL). */
export interface CompactionEstimate {
  at: number
  model?: string
  /** The context was taken as read from the cache (the previous call within the cache TTL). */
  warm: boolean
  /** The summary's length / 4; absent when it was not read, and the cost then leaves the output out. */
  summary_tokens_est?: number
  /** Absent when the model is not priced or not known yet. */
  est_cost_usd?: number
  est_saved_usd: number
  turns_after: number
  /** Cumulative saving, oldest first, at most 24 points: the boundary at 0, the newest call last. */
  series: SavingPoint[]
  pricing_version: string
}

/** GET /v1/stats/compactions: a period's compactions, every figure an estimate. */
export interface CompactionPeriod {
  range?: string
  from: number
  to: number
  count: number
  /** How many have a cost; the sums and medians are over these. */
  priced: number
  est_cost_usd: number
  est_saved_usd: number
  net_usd: number
  turns_after: number
  median_cost_usd: number
  median_saved_usd: number
  pricing_version?: string
}

/** One entry of the chat field's `/` picker. */
/** One line of `claude mcp list` (GET /v1/sessions/{id}/mcp). Never the
 *  command or URL: either can carry a token. */
export interface MCPServer {
  /** As Claude Code names it; a claude.ai connector is "claude.ai <Name>". */
  name: string
  kind: 'connector' | 'http' | 'sse' | 'ws' | 'stdio' | 'unknown'
  state: 'connected' | 'failed' | 'needs-auth' | 'pending' | 'disabled' | 'unknown'
  /** Claude Code's own status words, a failure's detail included. */
  detail?: string
}

export interface SessionMCP {
  agent: string
  /** False for an agent other than Claude Code: servers is then empty. */
  supported: boolean
  servers: MCPServer[]
  /** Unix ms of the run this came from. */
  checked_at: number
  /** Kept from an earlier run (at most a minute old), not run for this ask. */
  cached: boolean
  /** The *Codex as a helper* switch (#1351); absent from an older Caprock. */
  codex_helper?: CodexHelper
}

/** Codex as Claude's helper in a session's project (#1351). */
export interface CodexHelper {
  /** A server named codex is in the session's list. */
  on: boolean
  /** Whether Codex can help on that computer. */
  codex: 'ready' | 'not_installed' | 'signed_out'
  /** That computer's setup checklist commands for what Codex lacks. */
  install?: string
  sign_in?: string
}

/** What a failed sessionMCP means, for a person; `computer` names the other
 *  computer when the session runs there. */
export function mcpReadError(e: unknown, computer?: string): string {
  if (e instanceof ApiError) {
    const b = (e.body ?? {}) as { error?: string; status?: string }
    const oldThere = e.status === 405 || (e.status === 403 && !b.status) ||
      (e.status === 404 && (b.error ?? '').startsWith('no such endpoint'))
    if (computer && oldThere) return `Update Caprock on ${computer} to see this session's connectors.`
    if (b.status === 'offline') return `${computer ?? 'That computer'} is offline.`
    if (e.status === 504) return `${computer ?? 'That computer'} did not answer in time.`
    if (b.error) return b.error
  }
  return errText(e)
}

export interface SlashCommand {
  name: string
  description?: string
  hint?: string
  source: 'builtin' | 'project' | 'user' | 'project skill' | 'user skill'
}

/** A permission prompt an owned Claude Code session is showing (ADR-035). */
export interface Permission {
  id: string
  /** The tool being asked about: Bash, Write, an MCP tool… */
  tool: string
  /** What it would do: the command, the file, the URL. */
  detail: string
  /** The "don't ask again" option's label, when the hook suggests one. The
   * daemon still checks the menu on the screen has it before typing (422). */
  always?: string
  since: string
  /** How many more prompts are outstanding besides this one. */
  queued?: number
  /** Set when a subagent asked: Claude Code draws its dialog in the parent's terminal. */
  agent_id?: string
  /** The subagent's type ("general-purpose"), with agent_id. */
  agent_type?: string
  /** Every outstanding prompt, oldest first, when there is more than one.
   * Which the terminal shows is unknown then, so no key answers any of them. */
  waiting?: Permission[]
  /** Read off the session's terminal: a dialog no hook reported, such as the
   * safety check Claude Code shows even in bypass. Who asks is not known. */
  from_screen?: boolean
}

/** `dismiss` types nothing: it takes away the card of a prompt settled where no hook saw it. */
export type PermissionChoice = 'allow' | 'always' | 'deny' | 'dismiss'

/** The request helpers, for a feature's own module (lib/talks.ts). */
export { get as getJSON, post as postJSON }
