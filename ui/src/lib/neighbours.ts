/**
 * Neighbours (ADR-123): the other live sessions in a session's checkout, on
 * any subscription or agent (owner, 2026-12-03, translated: "when they work
 * on different subscriptions, even in the same folder, they don't see each
 * other"). The daemon tells each session at its hooks and carries the short
 * messages they leave each other (MCP `tell_session`); the dashboard shows
 * two things of it:
 *
 * - **The hero's *N here ▾* pill** — on the inspector's name row, after the
 *   folder and branch; it opens a short list of them, each with its state,
 *   what it does and a warning when it edits the files this session does,
 *   a click away from its tab (components/NeighboursHere; owner, 2026-12-08,
 *   translated: the old "Sessions here" line "spoils the whole look").
 * - **The chat's system rows** — each message a session sent or received, a
 *   quiet line where it happened: "From Fix login: …", "To Fix login: …"; one
 *   to or from a session in another repository on this computer names it:
 *   "From Fix login (site): …" (issue #1267). A message typed into a session
 *   Caprock started is its prompt already, so it gets no row of its own on
 *   the receiving side.
 *
 * Asked at the slow pace (`GET /v1/neighbours?session=`): for the pill only
 * when another live session could share the folder at all, for the chat's
 * rows when another live session runs anywhere.
 */
import { api, type Neighbour, type NeighbourMessage, type NeighboursView, type SessionSummary } from './api'
import type { ChatMessage } from './chat'
import { useApi } from './useApi'
import { SLOW_LIVE_MS } from './refresh'

type Place = Pick<SessionSummary, 'session_id' | 'status' | 'repo_root' | 'cwd'>

const keyOf = (s: Pick<SessionSummary, 'repo_root' | 'cwd'>) => (s.repo_root || s.cwd || '').replace(/\\/g, '/').replace(/\/+$/, '')

/**
 * Whether another live session could share this one's checkout: the same
 * repository (or, outside one, the same folder). The daemon decides the
 * checkout; this only spares it the question.
 */
export function mayHaveNeighbours(s: Place | undefined, sessions: readonly Place[] | undefined): boolean {
  if (!s || s.status === 'ended') return false
  const k = keyOf(s)
  if (!k) return false
  if (!sessions) return true
  return sessions.some((o) => o.session_id !== s.session_id && o.status !== 'ended' && keyOf(o) === k)
}

/**
 * Whether a session could have messages from or to another session at all:
 * it runs, and another live session runs anywhere on this computer — a
 * message may cross checkouts (issue #1267). The chat's rows ask by this;
 * the *N here* pill by mayHaveNeighbours, as it lists this checkout only.
 */
export function mayHaveMessages(s: Place | undefined, sessions: readonly Place[] | undefined): boolean {
  if (!s || s.status === 'ended') return false
  if (!sessions) return true
  return sessions.some((o) => o.session_id !== s.session_id && o.status !== 'ended')
}

/** `GET /v1/neighbours` for a session: polled while `live`, asked once otherwise; nothing asked while `enabled` is false. */
export function useNeighbours(sessionId: string | undefined, enabled: boolean, live: boolean): NeighboursView | undefined {
  const on = enabled && !!sessionId
  const got = useApi(() => (on ? api.neighbours(sessionId!) : Promise.resolve(undefined)), [sessionId, on], {
    live: on && live,
    liveMs: SLOW_LIVE_MS,
    share: on ? `neighbours:${sessionId}` : false,
    keepUnchanged: true,
  })
  return on ? got.data : undefined
}

/** The pill on the hero's name row: "2 here" (owner, 2026-12-08, variant A+). */
export function hereLabel(count: number): string {
  return `${count} here`
}

/** "4m", "3h", "2d": how long since, short enough for a row's right edge; '' under a minute. */
export function shortSince(ms: number | undefined, now: number): string {
  if (!ms) return ''
  const m = Math.floor(Math.max(0, now - ms) / 60_000)
  if (m < 1) return ''
  if (m < 60) return `${m}m`
  const h = Math.floor(m / 60)
  return h < 48 ? `${h}h` : `${Math.floor(h / 24)}d`
}

/** How a neighbour's row colours its state: working green, waiting and looping amber, the rest faint. */
export type HereTone = 'ok' | 'warn' | 'faint'

export interface HereRow {
  session_id: string
  name: string
  /** "working", "waiting", "idle 4m", "done 3h". */
  state: string
  tone: HereTone
  /** The second line: what it does and its branch, "Running tests · fix/retry"; '' when it says neither. */
  sub: string
  /** Files this session and the neighbour both edited lately, relative to the checkout; [] when none. */
  shared: string[]
  /** The second line instead of `sub` when `shared` has any: "⚠ also edits api/x.go", "api/x.go +2". */
  warn: string
  /** The row's tooltip: the agent and its sign-in, branch, what it is working on, the files it edited lately. */
  title: string
}

type Live = Pick<SessionSummary, 'session_id' | 'status' | 'activity' | 'last_event_at' | 'worked_at'>

/** The file name a row names, its folder dropped when that keeps it short. */
function shortFile(f: string): string {
  return f.length > 28 ? f.split('/').pop() || f : f
}

/**
 * A neighbour as a row of the *N here* popup. Its state comes from the app's
 * own session list when it has the neighbour (the same reading as the
 * cockpit's), else from the daemon's status; `shared` are the files both
 * edited in the last half hour (`GET /v1/overlap`, its peer's `files`).
 */
export function hereRow(n: Neighbour, live: Live | undefined, shared: readonly string[], now: number): HereRow {
  let state: string
  let tone: HereTone = 'faint'
  const since = shortSince(live ? live.worked_at || live.last_event_at : undefined, now)
  const h = (live?.status ?? n.status) === 'ended' ? 'ended' : live?.activity?.health
  if (h === 'working') {
    state = 'working'
    tone = 'ok'
  } else if (h === 'waiting-on-you') {
    state = 'waiting'
    tone = 'warn'
  } else if (h === 'looping' || h === 'error') {
    state = 'looping?'
    tone = 'warn'
  } else {
    state = [h === 'done' || h === 'ended' ? 'done' : 'idle', since].filter(Boolean).join(' ')
  }
  const files = [...shared]
  const warn = files.length === 0 ? '' : files.length === 1 ? `⚠ also edits ${shortFile(files[0]!)}` : `⚠ also edits ${shortFile(files[0]!)} +${files.length - 1}`
  const title = `${n.name} · ${n.agent_label} on ${n.subscription_label}${n.branch ? ` · ${n.branch}` : ''}${n.doing ? `\nWorking on: ${n.doing}` : ''}${n.files.length ? `\nEdited lately: ${n.files.slice(0, 5).join(', ')}` : ''}${files.length ? `\nAlso edited by this session: ${files.join(', ')}` : ''}`
  return { session_id: n.session_id, name: n.name, state, tone, sub: [n.doing?.trim(), n.branch].filter(Boolean).join(' · '), shared: files, warn, title }
}

/** A message's first line, for its row. */
function firstLine(text: string, max = 140): string {
  const line = text.trim().split('\n')[0]!.trim()
  return line.length > max ? `${line.slice(0, max - 1)}…` : line
}

/**
 * A session's neighbour messages as chat rows, oldest first. Ids are
 * negative so they never meet an event's. A message typed into this session
 * (delivered_via "typed") is its prompt already and gets no row.
 */
export function neighbourRows(messages: readonly NeighbourMessage[] | undefined): ChatMessage[] {
  if (!messages) return []
  const out: ChatMessage[] = []
  for (const m of messages) {
    const received = m.direction !== 'sent'
    if (received && m.delivered_via === 'typed') continue
    if (received && !m.delivered_at) continue // not given to it yet
    const name = received ? m.from_name : m.to_name
    const repo = received ? m.from_repository : m.to_repository
    out.push({
      id: -m.id,
      kind: 'notice',
      ts: new Date(m.ts).toISOString(),
      text: firstLine(m.text),
      raw: m.text,
      neighbour: { dir: received ? 'received' : 'sent', name, waiting: !received && !m.delivered_at, ...(repo ? { repo } : {}) },
    })
  }
  return out
}

const msOf = (ts: string) => Date.parse(ts) || 0

/**
 * `shown` with the neighbour rows that fall among it, in time order: a row
 * older than the first message shown is left out unless the chat shows its
 * start (`fromStart`). Returns `shown` itself when nothing is added.
 */
export function withNeighbourRows(shown: readonly ChatMessage[], rows: readonly ChatMessage[], fromStart: boolean): readonly ChatMessage[] {
  if (rows.length === 0) return shown
  const first = shown[0]
  const from = fromStart || !first ? -Infinity : msOf(first.ts)
  const add = rows.filter((r) => msOf(r.ts) >= from)
  if (add.length === 0) return shown
  const out: ChatMessage[] = []
  let j = 0
  for (const m of shown) {
    while (j < add.length && msOf(add[j]!.ts) < msOf(m.ts)) out.push(add[j++]!)
    out.push(m)
  }
  while (j < add.length) out.push(add[j++]!)
  return out
}
