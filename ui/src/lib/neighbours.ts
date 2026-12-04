/**
 * Neighbours (ADR-123): the other live sessions in a session's checkout, on
 * any subscription or agent (owner, 2026-12-03, translated: "when they work
 * on different subscriptions, even in the same folder, they don't see each
 * other"). The daemon tells each session at its hooks and carries the short
 * messages they leave each other (MCP `tell_session`); the dashboard shows
 * two things of it:
 *
 * - **The inspector's Neighbours line** — *Sessions here:* and each by name,
 *   a click away from its tab, with a × that closes it until another session
 *   joins (components/NeighboursLine).
 * - **The chat's system rows** — each message a session sent or received, a
 *   quiet line where it happened: "From Fix login: …", "To Fix login: …"; one
 *   to or from a session in another repository on this computer names it:
 *   "From Fix login (site): …" (issue #1267). A message typed into a session
 *   Caprock started is its prompt already, so it gets no row of its own on
 *   the receiving side.
 *
 * Asked at the slow pace (`GET /v1/neighbours?session=`): for the line only
 * when another live session could share the folder at all, for the chat's
 * rows when another live session runs anywhere.
 */
import { api, type NeighbourMessage, type NeighboursView, type SessionSummary } from './api'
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
 * the Neighbours line by mayHaveNeighbours, as it lists this checkout only.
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

/** The Neighbours line's lead: "Sessions here" (owner, 2026-12-03, translated:
 * "make it shorter, like: sessions here and a list, without the subscription"). */
export function neighboursLabel(): string {
  return 'Sessions here'
}

const DISMISS_KEY = 'caprock.neighbours.dismissed.'

/** The neighbours a session's line was closed over, from this browser; [] when none or storage is refused. */
export function readDismissed(sessionId: string): string[] {
  try {
    const v = localStorage.getItem(DISMISS_KEY + sessionId)
    return v ? v.split('\n').filter(Boolean) : []
  } catch {
    return []
  }
}

/** Remembers that the line was closed over these neighbours; storage refused only means it shows again on reload. */
export function writeDismissed(sessionId: string, ids: readonly string[]): void {
  try {
    localStorage.setItem(DISMISS_KEY + sessionId, ids.join('\n'))
  } catch {
    // Private window or blocked storage: the close holds until reload.
  }
}

/** Whether a closed line stays closed: every neighbour now was there when it was closed. A new one brings it back. */
export function stillDismissed(ids: readonly string[], dismissed: readonly string[]): boolean {
  if (dismissed.length === 0) return false
  const seen = new Set(dismissed)
  return ids.every((id) => seen.has(id))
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
