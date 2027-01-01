/**
 * Second Brain (ADR-063; 03-contracts.md § Second Brain): a graph of what the
 * sessions did, decided and found. This file is the client's side of it:
 * the quick capture's event, dropping a note in, and hooks that keep a screen
 * current from the live socket (a `brain` frame on every change).
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, errText, type BrainAutoStatus, type BrainDrop, type BrainFilterQuery, type BrainGraph, type BrainKind, type BrainNode, type BrainStage, type BrainStatus } from './api'
import { fmtAgo, fmtWhen } from './format'
import { live } from './live'
import { everyWhileVisible } from './visible'
import { dateWords } from './dateformat'

/** Said on window to open the quick capture; `detail.text` prefills it. */
export const BRAIN_CAPTURE_EVENT = 'caprock:brain-capture'

/** The one line on what Second Brain is, under its name in the sidebar and
 *  on its screen. It said "your personal Jarvis" until the owner found that
 *  might not be quickly understood (2026-10-15), then "so the next one starts
 *  smarter" until an audit found only Claude Code sessions are handed
 *  memories at start (a SessionStart hook); other agents read them only
 *  through `caprock mcp` (2026-10-22). */
export const BRAIN_TAGLINE = 'Remembers what your agents learn and hands it to your next Claude Code session.'

/** Opens the quick capture (⇧⌘H, ⌘K "Add to Second Brain…"), optionally with text in it. */
export function openBrainCapture(text?: string) {
  window.dispatchEvent(new CustomEvent(BRAIN_CAPTURE_EVENT, { detail: { text } }))
}

/** The four kinds of memory, as the capture offers them, with a word each. */
export const MEMORY_KINDS: { kind: BrainKind; label: string; hint: string }[] = [
  { kind: 'idea', label: 'Idea', hint: 'something to try' },
  { kind: 'decision', label: 'Decision', hint: 'what was chosen, and why' },
  { kind: 'finding', label: 'Finding', hint: 'what turned out to be true' },
  { kind: 'question', label: 'Question', hint: 'what is still open' },
]

/** Each kind's name, for a label. */
export const KIND_LABEL: Record<BrainKind, string> = {
  note: 'Obsidian note', idea: 'Idea', decision: 'Decision', finding: 'Finding', question: 'Question', topic: 'Topic', person: 'Person', project: 'Project',
}

/** Whether a kind is an entity (topic, person, project) rather than a memory. */
export function isEntity(kind: BrainKind): boolean {
  return kind === 'topic' || kind === 'person' || kind === 'project'
}

/** Each kind's colour, as a CSS variable the theme defines (design/tokens.css). */
export const KIND_COLOR: Record<BrainKind, string> = {
  note: 'var(--brain-finding)',
  idea: 'var(--brain-idea)',
  decision: 'var(--brain-decision)',
  finding: 'var(--brain-finding)',
  question: 'var(--brain-question)',
  topic: 'var(--brain-topic)',
  person: 'var(--brain-person)',
  project: 'var(--brain-project)',
}

/** The outcome of a drop, in words for a button or a line. */
export type DropResult = { ok: true; node: BrainNode } | { ok: false; message: string }

/** Drops something into the brain. Second Brain has no cap (owner decision, 2026-10-14). */
export async function dropIntoBrain(d: BrainDrop, retryMs = DROP_RETRY_MS): Promise<DropResult> {
  for (let attempt = 0; ; attempt++) {
    try {
      const r = await api.dropBrain(d)
      return { ok: true, node: r.node }
    } catch (e) {
      // 503: another writer (an import) held the database and nothing was
      // saved. The same drop lands a moment later.
      if (e instanceof ApiError && e.status === 503 && attempt < DROP_RETRIES) {
        await new Promise((ok) => setTimeout(ok, retryMs))
        continue
      }
      return { ok: false, message: errText(e) }
    }
  }
}

/** How many times, and how far apart, a drop is tried again when the database is busy. */
const DROP_RETRIES = 3
const DROP_RETRY_MS = 1000

/**
 * A `brain` frame's data (03-contracts.md § Second Brain, Live). `session`,
 * `project`, `run` and `agent` on `added` when known; a read's `progress`
 * carries `phase` (`start`, `done`), its session, project and agent, and on
 * `done` its `run` and how many memories it kept (`added`); `handoff` says a
 * new session was handed `memories` of them.
 */
export interface BrainFrame {
  id?: number; op: string; vault?: number; title?: string; kind?: string; auto?: boolean; session?: string; project?: string
  run?: number; agent?: string; phase?: 'start' | 'done'; added?: number; memories?: number
  /** On a `conflicts` frame: how many conflicts are open now. */
  open?: number
}

/**
 * Calls `fn` on every brain change the live socket reports, and after a
 * replay gap. A read's `progress` frames only with `{progress: true}`, a
 * handoff's only with `{handoff: true}`: neither changes a memory.
 */
export function useBrainFrames(fn: (f?: BrainFrame) => void, opts?: { progress?: boolean; handoff?: boolean }) {
  const progress = !!opts?.progress
  const handoff = !!opts?.handoff
  const ref = useRef(fn)
  ref.current = fn
  useEffect(() => live.onFrame((f) => {
    if (f.type === 'brain') {
      const op = (f.data as { op?: string } | undefined)?.op
      // A read beginning or ending changes no memory; only the status cares.
      if (op === 'progress' && !progress) return
      if (op === 'handoff' && !handoff) return
      ref.current(f.data as BrainFrame)
    } else if (f.type === 'reset') ref.current()
  }), [progress, handoff])
}

/** How often the status is read again while a build is going, on top of the frames. */
const BUILD_POLL_MS = 4000

/** Whether the extraction is working through sessions: on, and reading or with some waiting. */
export function isBuilding(auto: BrainAutoStatus | undefined): boolean {
  return !!auto?.on && readerFound(auto) && (auto.running || !!auto.reading || auto.pending > 0)
}

/** The agents 2nd Brain reads with, by id, as a person names them (ADR-103). */
export const READER_LABELS: Record<string, string> = { claude: 'Claude Code', codex: 'Codex', cursor: 'Cursor', gemini: 'Gemini CLI', api: 'Your own API' }

/** Whether there is an agent to read with; an older daemon knew only claude. */
export function readerFound(auto: BrainAutoStatus | undefined): boolean {
  if (!auto) return false
  return auto.reader_found ?? auto.claude_found
}

/** The agent the reads go through, named ("Cursor"); Claude Code from an older daemon. */
export function readerName(auto: BrainAutoStatus | undefined): string {
  const id = auto?.reader === undefined ? 'claude' : auto.reader
  return READER_LABELS[id] ?? ''
}

/** What reads need while they cannot work, one sentence; '' while they can. */
export function readerProblem(auto: BrainAutoStatus | undefined): string {
  if (!auto) return ''
  if (auto.reader_problem) return auto.reader_problem
  if (!readerFound(auto)) return 'Claude Code was not found on this computer, so nothing can be read. Install it, then check again.'
  return ''
}

/** Where a reader sends what it reads, for the line under the switch (rule 4). */
const READER_VENDOR: Record<string, string> = {
  claude: 'your own claude, which sends them to Anthropic under your login',
  codex: 'your own codex, which sends them to OpenAI under your login',
  cursor: 'your own cursor-agent, which sends them to Cursor under your login, and Cursor to the model’s provider',
  gemini: 'your own gemini, which sends them to Google under your login',
}

/** Whether today's reads limit — for an agent that reports no tokens — is what stops reading. */
export function readsLimitReached(auto: BrainAutoStatus | undefined): boolean {
  return !!auto && (auto.daily_reads ?? 0) > 0 && (auto.no_usage_reads ?? 0) >= (auto.daily_reads ?? 0) && auto.spent < auto.daily_tokens
}

/** The line that says what turning it on sends, and where, for the agent that reads. */
export function brainDisclosure(reader = 'claude', own?: { host: string; local?: boolean }): string {
  if (reader === 'api') {
    return own?.local
      ? `A finished session’s prompts and answers go to the model server on this computer (${own.host}). Nothing leaves it.`
      : `A finished session’s prompts and answers go to ${own?.host || 'the address you gave'}, with your API key. Nothing is sent to Caprock.`
  }
  const to = READER_VENDOR[reader] ?? READER_VENDOR.claude
  return `A finished session’s prompts and answers go to ${to}. Nothing is sent to Caprock.`
}

/**
 * Second Brain's status, kept current: read again on every brain frame
 * (spaced, so eight memories landing read it once) and, while a build is
 * going, every few seconds too, so its clock and countdown move.
 */
export function useBrainStatus(): { status: BrainStatus | null; reload: () => void } {
  const [status, setStatus] = useState<BrainStatus | null>(null)
  const reload = useCallback(() => {
    api.brainStatus().then(setStatus, () => {})
  }, [])
  useEffect(reload, [reload])
  const timer = useRef<number | undefined>(undefined)
  useBrainFrames(() => {
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(reload, 150)
  }, { progress: true, handoff: true })
  useEffect(() => () => window.clearTimeout(timer.current), [])
  const building = isBuilding(status?.auto)
  useEffect(() => {
    if (!building) return
    return everyWhileVisible(reload, BUILD_POLL_MS)
  }, [building, reload])
  return { status, reload }
}

/**
 * What *Start building* reads first: the recent window, the daemon's
 * brain.RecentWindow (ADR-063, amended 2026-12-01). It was the past month
 * until the owner chose, on 2026-12-01, to read only fresh sessions and
 * leave the old ones rather than raise the daily limit.
 */
export const BACKFILL_DAYS = 14

/**
 * One click: the yes (PUT /v1/brain/settings {auto: true}), then the recent
 * window (POST /v1/brain/backfill {days: 14}). Turning on alone reads only
 * sessions that end after it; the line beside the button promises the last
 * 14 days, so the backfill follows at once. Nothing runs before this call.
 */
export async function startBuilding(): Promise<void> {
  await api.brainSettings({ auto: true })
  await api.brainBackfill(BACKFILL_DAYS, true)
}

/**
 * The graph for a filter, re-read when it changes on the daemon. Re-reads are
 * spaced (`gapMs`), so an extraction adding eight memories reads once.
 * `enabled` false reads nothing (a second read the screen needs only while
 * filtered).
 */
export function useBrainGraph(filter: BrainFilterQuery, gapMs = 400, enabled = true): { graph: BrainGraph | null; error: string; reload: () => void } {
  const [graph, setGraph] = useState<BrainGraph | null>(null)
  const [error, setError] = useState('')
  const key = enabled ? JSON.stringify(filter) : ''
  const seq = useRef(0)
  const reload = useCallback(() => {
    if (!key) return
    const n = ++seq.current
    api.brain(JSON.parse(key) as BrainFilterQuery).then(
      (g) => { if (n === seq.current) { setGraph(g); setError('') } },
      (e: unknown) => { if (n === seq.current) setError(errText(e)) },
    )
  }, [key])
  useEffect(reload, [reload])
  const timer = useRef<number | undefined>(undefined)
  useBrainFrames(() => {
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(reload, gapMs)
  })
  useEffect(() => () => window.clearTimeout(timer.current), [])
  return { graph, error, reload }
}

/** 100k, 300k, 1M: a token count as people say a limit. */
export function tokensShort(v: number): string {
  if (v >= 1_000_000 && v % 1_000_000 === 0) return `${v / 1_000_000}M`
  if (v >= 1000) return `${Math.round(v / 1000)}k`
  return String(v)
}

/**
 * The one line beside *Start building* that says what it does (rule 4; the
 * rest is under Details): whose model, what, where, how much, and that
 * nothing goes to Caprock. The cap is the daemon's, as the status says it.
 */
export function startLine(dailyTokens: number, auto?: BrainAutoStatus): string {
  const reader = auto?.reader || 'claude'
  const who = reader === 'claude' ? 'Your own Claude' : reader === 'api' ? `${auto?.api?.model ?? 'The model'} at ${auto?.api?.host ?? 'your address'}` : `Your own ${READER_LABELS[reader] ?? reader}`
  return `${who} reads your last ${BACKFILL_DAYS} days of sessions on this computer · up to ${tokensShort(dailyTokens)} tokens a day · nothing goes to Caprock`
}

/** A build in figures: read of all, the days it reaches back (0 when it reads only from the yes), and the share done. */
export function buildFigures(auto: BrainAutoStatus | undefined, now = Date.now()) {
  const b = auto?.build
  if (!b) return null
  // It reaches back by days when a backfill set its start, or when the
  // recent window did (a start later than the yes).
  const reach = (auto?.backfill_since && auto.backfill_since <= b.from + 1000) || (auto?.since && b.from > auto.since + 1000)
  const days = reach ? Math.max(1, Math.round((now - b.from) / 86_400_000)) : 0
  const share = b.sessions > 0 ? Math.min(1, b.read / b.sessions) : 1
  return { ...b, days, share }
}

/**
 * The quiet line about the sessions older than the recent window, or null
 * when there are none (ADR-063, amended 2026-12-01). Never a warning: they
 * are left on purpose, so the line says so and offers them as an opt-in.
 * Off: *2,310 older sessions not read*, with *Read them too*; on: *Also
 * reading 2,310 older sessions, newest first*, with *Only recent ones*.
 */
export function olderLine(auto: BrainAutoStatus | undefined): { text: string; title: string; action: string; next: boolean } | null {
  const n = auto?.older ?? 0
  if (!auto?.on || n <= 0) return null
  const count = `${n.toLocaleString('en-US')}${auto.older_truncated ? '+' : ''} older session${n === 1 && !auto.older_truncated ? '' : 's'}`
  const days = auto.window_days ?? BACKFILL_DAYS
  if (auto.read_older) return {
    text: `Also reading ${count}, newest first`,
    title: `After the sessions of the last ${days} days, within the same daily limit`,
    action: 'Only recent ones',
    next: false,
  }
  return {
    text: `${count} not read`,
    title: `Only sessions that ended in the last ${days} days are read. Older ones are left unless you ask for them; they would be read newest first, within the same daily limit.`,
    action: 'Read them too',
    next: true,
  }
}

/** How many memories have been added since the caller mounted, from the live socket: the orb sends a spark for each. */
export function useBrainLanded(): number {
  const [n, setN] = useState(0)
  useBrainFrames((f) => { if (f?.op === 'added') setN((v) => v + 1) })
  return n
}

/** How busy the extraction is, for the orb's sparks: 0 idle, 1 with sessions waiting, 2 while one is read. */
export function brainActivity(auto: BrainAutoStatus | undefined): number {
  if (!isBuilding(auto)) return 0
  return auto?.reading ? 2 : 1
}

/**
 * What Second Brain is doing, in words, and a figure or two: the sidebar
 * card's line. What it does now comes first (owner, 2026-10-15: "what it is
 * doing right now matters more than the numbers"), so while it works the
 * figure shrinks to the count and the mode keeps the room.
 */
export function brainMode(status: BrainStatus | null): { mode: string; metric: string; active: boolean } {
  const n = status?.memories ?? 0
  const count = `${n} ${n === 1 ? 'memory' : 'memories'}`
  const metric = n > 0 ? count : ''
  const auto = status?.auto
  const notes = status?.notes ?? 0
  if (notes > 0 && !auto?.on) return {
    mode: 'Obsidian', metric: [n > 0 ? count : '', `${notes} ${notes === 1 ? 'note' : 'notes'}`].filter(Boolean).join(' · '), active: false,
  }
  if (!auto) return { mode: n > 0 ? 'Kept by hand' : 'Not started', metric, active: false }
  if (!auto.on) return { mode: auto.chosen ? 'Paused' : 'Not started', metric, active: false }
  if (!readerFound(auto)) return { mode: auto.reader_found === undefined ? 'Needs Claude Code' : 'Needs an agent', metric, active: false }
  if (auto.stage === 'failing') return { mode: `${readerName(auto)} failing`, metric, active: false }
  if (auto.reading) {
    const verb = auto.reading.phase === 'linking' ? 'Linking' : 'Reading'
    return { mode: auto.reading.project ? `${verb} ${auto.reading.project}` : `${verb} a session`, metric: n > 0 ? String(n) : '', active: true }
  }
  // Short: on a 14-inch screen the sidebar card cut "Today’s limit reached ·
  // 1546 · +8 today" mid-word (owner, 2026-10-24); the count alone follows.
  if (auto.daily_tokens > 0 && auto.spent >= auto.daily_tokens) return { mode: 'Limit reached', metric: n > 0 ? String(n) : '', active: false }
  if (auto.pending > 0) return { mode: `${auto.pending} session${auto.pending === 1 ? '' : 's'} to read`, metric: n > 0 ? String(n) : '', active: true }
  return { mode: 'Up to date', metric, active: false }
}

/** Where a build is: the daemon's `stage`, or the same worked out from an older daemon's status. */
export function brainStage(auto: BrainAutoStatus | undefined): BrainStage {
  if (!auto || !auto.on) return 'off'
  if (auto.stage) return auto.stage
  if (auto.reading) return auto.reading.phase === 'linking' ? 'linking' : 'extracting'
  if (!readerFound(auto)) return 'no_reader'
  if (auto.pending > 0 && auto.spent >= auto.daily_tokens) return 'limit'
  return auto.pending > 0 ? 'waiting' : 'up_to_date'
}

/** A clock time today ("14:02"), else the day and time ("12 Oct 14:02"). */
export function clockOrDay(ms: number, now = Date.now()): string {
  const d = new Date(ms)
  if (d.toDateString() === new Date(now).toDateString()) return dateWords(d, 'en-GB', { hour: '2-digit', minute: '2-digit' })
  return fmtWhen(ms, now)
}

/**
 * When it last built, for the sidebar card's line: "built 23:10" today, else
 * "built 29 Nov, 23:10". The day and the time are both whole words, so the
 * line can wrap between them instead of being cut (owner, 2026-11-30:
 * "Up to d… · last built 29 Nov …" said nothing).
 */
export function builtWhen(ms: number, now = Date.now()): string {
  const d = new Date(ms)
  const time = dateWords(d, 'en-GB', { hour: '2-digit', minute: '2-digit' })
  if (d.toDateString() === new Date(now).toDateString()) return `built ${time}`
  const sameYear = d.getFullYear() === new Date(now).getFullYear()
  const day = dateWords(d, 'en-GB', sameYear ? { day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short', year: 'numeric' })
  return `built ${day}, ${time}`
}

/**
 * The folded sidebar row's mark after *2nd Brain*, in place of the mode in
 * words, which did not fit beside the faces (owner, 2026-11-30: "2nd Brain ·
 * Up to d…"): how far while it builds ("12/41"), a check when it is up to
 * date, a quiet dot when it is off or kept by hand, a warning dot when it
 * needs something. The words are the row's tooltip.
 */
export type BrainRowMark = { kind: 'progress'; text: string } | { kind: 'busy' } | { kind: 'ok' } | { kind: 'off' } | { kind: 'warn' }

export function brainRowMark(mode: string, active: boolean, n: number, m: number): BrainRowMark {
  if (active) return m > 0 ? { kind: 'progress', text: `${n}/${m}` } : { kind: 'busy' }
  if (mode === 'Up to date') return { kind: 'ok' }
  if (mode === 'Paused' || mode === 'Not started' || mode === 'Kept by hand' || mode === 'Obsidian') return { kind: 'off' }
  return { kind: 'warn' }
}

/**
 * What the open sidebar card says under its count, when anything: only a
 * mode that waits on the user — no agent to read with, or the agent failing
 * — never one that sorts itself out (owner, 2026-11-30, translated: "that
 * limit shows nothing useful"). *Limit reached* resumes on its own the next
 * day, so it is the screen's to say, not the card's.
 */
export function brainNeed(mode: string): string | null {
  if (mode === 'Needs Claude Code' || mode === 'Needs an agent' || / failing$/.test(mode)) return mode
  return null
}

/** The open sidebar card's one figure: *6,462 memories*, or the notes when only notes are kept. */
export function brainCountLine(memories: number, notes = 0): string {
  const n = (v: number) => v.toLocaleString('en-US')
  if (memories > 0 || notes === 0) return `${n(memories)} ${memories === 1 ? 'memory' : 'memories'}`
  return `${n(notes)} ${notes === 1 ? 'note' : 'notes'}`
}

/**
 * The backup line (ADR-119) on the 2nd Brain screen's header, from GET /v1/brain/backup. Without
 * 2nd Brain Cloud (ADR-119 amended 2026-11-30) nothing uploads, so the line
 * is the offer, *2nd Brain Cloud…*, or *Waiting for the payment…* after
 * Subscribe. Subscribed: off, a quiet *Back up…*; on, when the last copy was
 * made; a failed try newer than the last copy says so. Every state is a link
 * to Settings → 2nd Brain. A daemon that reports no `cloud` gets the lines
 * it had.
 */
export function brainBackupLine(st: { on: boolean; pending: boolean; last_at?: number; error?: string; error_at?: number; cloud?: { active: boolean; waiting?: boolean } }, now = Date.now()): { text: string; tone: 'quiet' | 'ok' | 'warn' } {
  if (st.cloud && !st.cloud.active) {
    return { text: st.cloud.waiting ? 'Waiting for the payment…' : '2nd Brain Cloud…', tone: 'quiet' }
  }
  if (st.on) {
    if (st.error && st.error_at && (!st.last_at || st.error_at > st.last_at)) return { text: 'Backup failed — see Settings', tone: 'warn' }
    if (!st.last_at) return { text: 'Backup on · first copy soon', tone: 'ok' }
    const ago = fmtAgo(st.last_at, now)
    return { text: ago === 'now' ? 'Backed up just now' : `Backed up ${ago.replace(/^(\d+)([smhd]) ago$/, '$1 $2 ago')}`, tone: 'ok' }
  }
  if (st.pending) return { text: 'Finish the backup…', tone: 'quiet' }
  return { text: 'Back up…', tone: 'quiet' }
}

/**
 * Why a read did not finish, in plain words, from the engine's raw error
 * (`last_error`, a run's `error`). The raw text is for a tooltip only: the
 * owner, 2026-10-23 (translated), of *The last read failed: invalid memory:
 * a memory needs a title*: "that's not human at all".
 */
export function brainFailureReason(raw: string): string {
  const e = raw.toLowerCase()
  // The agent that failed, from the runner's prefix (ADR-103); Claude's
  // own words otherwise, as before there were others.
  const other = /^codex\b/.test(e) ? 'Codex' : /^gemini\b/.test(e) ? 'Gemini CLI' : /^cursor-agent\b/.test(e) ? 'Cursor' : ''
  const tool = other || 'Claude Code'
  const model = other || 'Claude'
  if (e.includes('token limit is reached')) return 'today’s token limit is used'
  if (e.includes('reads limit is reached')) return 'today’s reads limit is used'
  if (/invalid memory|needs a title|storing the answer/.test(e)) return `${model}’s answer could not be saved`
  if (/not logged in|please run \/login|invalid api key|oauth token|authentication_error|unauthorized|authentication required|auth method/.test(e)) return `${tool} is not signed in`
  if (/usage limit|rate.?limit|limit reached|overloaded|quota/.test(e)) return `${model} is at its usage limit`
  if (/executable file not found|not found in \$path|not found on this computer/.test(e)) return `${tool} was not found`
  if (/deadline exceeded|timed out|timeout|did not answer within/.test(e)) return `${model} took too long to answer`
  if (/econnrefused|econnreset|enotfound|etimedout|network|dial tcp|no such host|connection (refused|reset)|unable to connect/.test(e)) return `${model} could not be reached`
  if (e.includes('context canceled')) return 'it was stopped before it finished'
  if (/exit status|^claude:|^codex:|^gemini|^cursor-agent/.test(e)) return `${tool} stopped with an error`
  return 'something went wrong'
}

/**
 * The strip's sentence for a read that did not finish. A session whose read
 * failed is tried again 15 minutes later, then 30, then 60, and given up
 * after the fourth (03-contracts.md § Second Brain) — so "in 15–60 min",
 * while the other sessions go on being read.
 */
export function brainFailureText(raw: string): string {
  return `The last read didn’t finish (${brainFailureReason(raw)}). Caprock tries that session again by itself in 15–60 min and goes on with the others.`
}

/** A run of the "Just read" list, in words: what it kept, or why it did not. */
export function brainRunOutcome(run: { status: 'ok' | 'failed' | 'skipped'; nodes: number; error?: string }): string {
  if (run.status === 'ok') return `${run.nodes} ${run.nodes === 1 ? 'memory' : 'memories'}`
  if (run.status === 'failed') return 'didn’t finish, tried again later'
  if (run.error?.startsWith('gave up')) return 'given up after 4 tries'
  if (run.error?.startsWith('held')) return 'waiting for more'
  if (run.error === 'automation') return 'an automation, not read'
  if (run.error?.startsWith('excluded')) return 'in an excluded folder, not read'
  return 'too short'
}

/**
 * The build's state as one line (the screen's strip and the sidebar card):
 * a word, what it means now, and how far it is — every figure from the
 * status, none made up. `share` is the sessions read of all in reach while
 * it builds, else null (no bar). `n of m` is the session being read, or the
 * sessions read when between reads.
 */
export function brainState(auto: BrainAutoStatus | undefined, now = Date.now()): {
  stage: BrainStage; word: string; detail: string; tone: 'active' | 'calm' | 'off' | 'warn'; share: number | null; n: number; m: number
} {
  const stage = brainStage(auto)
  const b = auto?.build
  const m = b?.sessions ?? 0
  const read = b?.read ?? 0
  const n = auto?.reading ? Math.min(read + 1, Math.max(m, 1)) : read
  const share = m > 0 ? Math.min(1, read / m) : null
  const of = m > 0 ? `${n} of ${m}${b?.truncated ? '+' : ''}` : ''
  switch (stage) {
    case 'off':
      return auto?.chosen
        ? { stage, word: 'Paused', detail: 'you paused it — nothing new is read until you resume', tone: 'off', share: null, n, m }
        : { stage, word: 'Off', detail: 'not started — nothing is read until you start it', tone: 'off', share: null, n, m }
    case 'no_claude':
    case 'no_reader':
    case 'failing':
      return { stage, word: 'Stopped', detail: (readerProblem(auto) || 'No coding agent was found on this computer, so nothing can be read.').replace(/\.$/, ''), tone: 'warn', share: null, n, m }
    case 'limit':
      return { stage, word: 'Waiting', detail: `${readsLimitReached(auto) ? `today’s ${auto?.daily_reads} reads are made` : `today’s ${tokensShort(auto?.daily_tokens ?? 0)} tokens are used`}; it goes on as the day rolls over${of ? ` · ${read} of ${m} read` : ''}`, tone: 'warn', share, n, m }
    case 'extracting':
      return { stage, word: 'Building', detail: of ? `reading session ${of}` : 'reading a session', tone: 'active', share, n, m }
    case 'linking':
      return { stage, word: 'Building', detail: of ? `linking what session ${n} of ${m} gave` : 'linking what a session gave', tone: 'active', share, n, m }
    case 'waiting': {
      const next = auto?.next_wake && auto.next_wake > now ? Math.ceil((auto.next_wake - now) / 1000) : 0
      const when = next > 0 && next < 600 ? (next > 90 ? `next in ${Math.round(next / 60)} min` : `next in ${next}s`) : 'opening the next session'
      return { stage, word: 'Building', detail: `${of ? `${read} of ${m} read · ` : ''}${when}`, tone: 'active', share, n, m }
    }
    default:
      return { stage, word: 'Up to date', detail: auto?.last_read ? `last built ${clockOrDay(auto.last_read, now)}` : 'nothing read yet — a session is read 10 minutes after it goes quiet', tone: 'calm', share: null, n, m }
  }
}

/** The steps one read goes through, in order, as the strip shows them. */
export const BRAIN_STEPS: { stage: 'find' | 'extracting' | 'linking'; label: string }[] = [
  { stage: 'find', label: 'Find finished sessions' },
  { stage: 'extracting', label: 'Claude extracts memories' },
  { stage: 'linking', label: 'Link into the graph' },
]

/**
 * Settings → Second Brain, *Show memories moving* (it was *Animate thoughts
 * arriving*; the key is kept, so a choice made then still holds): kept per
 * browser, on unless turned off. One switch for both directions — memories
 * going in from a read, and handed out to a new session.
 */
const ARRIVALS_KEY = 'caprock.brain-arrivals'

/** Whether a memory arriving moves (the graph's spark): the setting, and never under prefers-reduced-motion. */
export function brainArrivalsOn(): boolean {
  try { if (window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return false } catch { /* no media queries */ }
  return brainArrivalsSetting()
}

/** The setting alone, whatever the motion preference. */
export function brainArrivalsSetting(): boolean {
  try { return localStorage.getItem(ARRIVALS_KEY) !== 'off' } catch { return true }
}

export function setBrainArrivals(on: boolean) {
  try { if (on) localStorage.removeItem(ARRIVALS_KEY); else localStorage.setItem(ARRIVALS_KEY, 'off') } catch { /* private window: this page only */ }
}

/** What a memory from outside Caprock is labelled, by its imported_from. */
export const IMPORT_LABEL: Record<NonNullable<BrainNode['imported_from']>, string> = {
  omi: 'Omi', omi_conversation: 'Omi', limitless: 'Limitless', bee: 'Bee', pocket: 'Pocket',
}
