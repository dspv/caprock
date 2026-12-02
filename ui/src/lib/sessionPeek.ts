/**
 * What this page already knows about a session before its own read answers:
 * the row a list showed for it. A session's page draws its header from this
 * at once (components/SessionSkeleton) instead of waiting a round trip —
 * through the relay on a phone — to say whose session it is.
 *
 * Two sources, newest first: the rows the lists on this page last drew
 * (`rememberSessions`, in memory), and the lists kept in this browser
 * (lib/swr) — the phone home's Continue and Chats, the Chats screen — so a
 * reload still has them. Nothing is written to storage here.
 */
import { onMemoryReset } from './memoryResets'
import { readCache } from './swr'
import type { SessionSummary } from './api'

export type SessionPeek = Pick<SessionSummary, 'session_id' | 'project' | 'description' | 'agent' | 'subscription'>

/** How many rows are kept in memory, newest first. */
export const PEEK_KEPT = 300

const seen = new Map<string, SessionPeek>()

const slim = (s: SessionSummary): SessionPeek => ({
  session_id: s.session_id, project: s.project, description: s.description, agent: s.agent, subscription: s.subscription,
})

/** Keeps the rows a list just drew. */
export function rememberSessions(list: readonly SessionSummary[] | undefined): void {
  if (!list) return
  for (const s of list) {
    if (!s?.session_id) continue
    seen.delete(s.session_id)
    seen.set(s.session_id, slim(s))
  }
  while (seen.size > PEEK_KEPT) seen.delete(seen.keys().next().value as string)
}

/** The kept lists a row may be in (lib/swr keys). */
const KEPT_LISTS = ['tabs:phone', 'chats:home', 'chats:open']

/** The row last seen for `id`, or undefined when no list here has shown it. */
export function peekSession(id: string): SessionPeek | undefined {
  const hit = seen.get(id)
  if (hit) return hit
  for (const key of KEPT_LISTS) {
    const items = readCache<{ items?: SessionSummary[] }>(key)?.data?.items
    const row = Array.isArray(items) ? items.find((s) => s?.session_id === id) : undefined
    if (row) return slim(row)
  }
  return undefined
}

/** Forgets every row: for tests. */
export function resetSessionPeek(): void {
  seen.clear()
}
onMemoryReset(resetSessionPeek)
