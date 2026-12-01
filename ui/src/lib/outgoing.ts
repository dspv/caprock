/**
 * What you sent, until the session's own record of it lands (.ai/04-ui.md §
 * Chat, *What you send*): the state machine behind the chat's outgoing
 * bubble, kept apart from the view so it can be tested on its own.
 *
 *   sending ─ the daemon took it ─▶ sent ─ the agent is busy ─▶ queued
 *      │                              │                          │
 *      └ refused / unreachable ▶ failed └── a prompt carrying it lands ──┘ ▶ gone
 *
 * - **Queued** is a message the daemon typed in while Claude Code was still
 *   in a turn: Claude Code holds it in its own input until the turn ends,
 *   and only then records it. Since 2026-12-01 the daemon keeps what it
 *   typed and no prompt has carried yet (`typed` on the queue, 03-contracts
 *   § Queued messages), so a page loaded again — a phone's tab woken up —
 *   shows it too. A message the daemon held itself is the queue's bubble
 *   (QueuedList), not this one.
 * - **Never twice.** A bubble goes the moment a main-thread prompt that
 *   holds its words arrives after it (by event id for one sent from this
 *   page, by time for one read back from the daemon). One the daemon's list
 *   stopped carrying stays a few seconds for its prompt event to arrive.
 * - **Mixed versions.** A daemon without the `typed` list (`typed === null`
 *   here) gets the behaviour from before: a sent bubble waits up to two
 *   minutes for its record.
 */
import type { Event, TypedMessage } from './api'

/** Where one bubble stands. */
export type OutPhase = 'sending' | 'sent' | 'failed'

/** What a bubble says, as drawn (`data-outgoing`). */
export type OutState = 'sending' | 'sent' | 'queued' | 'failed'

export interface Outgoing {
  key: number
  text: string
  phase: OutPhase
  /** When it was sent, ms. */
  at: number
  /** The newest event id held when it was sent: its record comes after. */
  after: number
  /** For one read back from the daemon: its record is no older than this, ms. */
  since?: number
  /** The daemon's id for it on the queue's `typed` list. */
  typedId?: number
  /** When the daemon's list stopped carrying it, ms. */
  gone?: number
  /** Where the app sent it from, when not this chat field: "from CI · Fix CI on #1203" (lib/appSend). */
  origin?: string
  /** Why it was not sent, for a failed one. */
  why?: string
}

/** A main-thread prompt as the chat holds it, its words with spacing folded. */
export interface Prompt {
  id: number
  ts: number
  text: string
}

/** How long a sent bubble waits for its record from a daemon with no typed list. */
export const OUTGOING_KEEP_MS = 120_000
/** How long a bubble the daemon's list let go waits for its prompt event. */
export const TYPED_GRACE_MS = 8_000
/** Sent and not recorded this long: the agent took it into its own queue. */
export const QUEUED_AFTER_MS = 6_000
/** Clock difference allowed between the daemon's typed time and the prompt's. */
const SKEW_MS = 2_000

/** Text compared without its spacing: the terminal and the transcript differ there. */
export function sameText(s: string): string {
  return s.replace(/\s+/g, ' ').trim()
}

/** The session's own prompts on the main thread. */
export function promptsOf(events: readonly Event[]): Prompt[] {
  const out: Prompt[] = []
  for (const e of events) {
    if (e.kind !== 'turn.user' || e.agent_id) continue
    const p = (e.payload ?? {}) as { prompt?: unknown; text?: unknown }
    out.push({ id: e.id, ts: Date.parse(e.ts), text: sameText(String(p.prompt ?? p.text ?? '')) })
  }
  return out
}

/** Whether a prompt that carries o's words arrived after it. */
export function landed(o: Pick<Outgoing, 'text' | 'after' | 'since'>, prompts: readonly Prompt[]): boolean {
  const t = sameText(o.text)
  if (!t) return false
  return prompts.some((p) => p.id > o.after && (o.since === undefined || !(p.ts < o.since)) && p.text.includes(t))
}

/** A bubble for a message the daemon says it typed, read back after a reload. */
export function fromTyped(t: TypedMessage): Outgoing {
  const at = Date.parse(t.at)
  const when = Number.isFinite(at) ? at : Date.now()
  return { key: -t.id, text: t.text, phase: 'sent', at: when, after: 0, since: when - SKEW_MS, typedId: t.id }
}

/**
 * The bubbles after what changed: the prompts recorded, the daemon's typed
 * list (null: a daemon that keeps none), and the clock. `settled` is the
 * caller's memory of typed ids whose prompt already landed here: added to,
 * and never read back from the daemon's list again (its frame may lag).
 */
export function reconcile(list: readonly Outgoing[], typed: readonly TypedMessage[] | null, prompts: readonly Prompt[], now: number, settled: Set<number> = new Set()): Outgoing[] {
  const out: Outgoing[] = []
  const ids = typed ? new Set(typed.map((t) => t.id)) : null
  for (const o of list) {
    if (o.phase !== 'sent') { out.push(o); continue }
    if (landed(o, prompts)) {
      if (o.typedId !== undefined) settled.add(o.typedId)
      continue
    }
    if (ids && o.typedId !== undefined) {
      if (ids.has(o.typedId)) { out.push(o.gone === undefined ? o : { ...o, gone: undefined }); continue }
      const gone = o.gone ?? now
      if (now - gone <= TYPED_GRACE_MS) out.push(o.gone === gone ? o : { ...o, gone })
      continue
    }
    // A daemon with a typed list that does not carry this one (a slash
    // command records no prompt) — or one that keeps no list at all.
    const keep = ids ? TYPED_GRACE_MS : OUTGOING_KEEP_MS
    if (now - o.at <= keep) out.push(o)
  }
  if (typed) {
    const held = new Set(list.map((o) => o.typedId).filter((id): id is number => id !== undefined))
    // A send from this page still waiting for its answer: the daemon's list
    // may carry it first (its frame overtook the answer).
    const onTheWay = new Set(list.filter((o) => o.phase === 'sending').map((o) => sameText(o.text)))
    for (const t of typed) {
      if (held.has(t.id) || settled.has(t.id) || onTheWay.has(sameText(t.text))) continue
      const o = fromTyped(t)
      if (landed(o, prompts)) settled.add(t.id)
      else out.push(o)
    }
  }
  // One bubble per typed message: the one sent from this page wins over the
  // copy read back from the daemon before its answer came.
  const mine = new Set(out.filter((o) => o.key > 0 && o.typedId !== undefined).map((o) => o.typedId))
  const deduped = out.filter((o) => !(o.key < 0 && mine.has(o.typedId)))
  deduped.sort((a, b) => a.at - b.at || a.key - b.key)
  return same(list, deduped) ? (list as Outgoing[]) : deduped
}

function same(a: readonly Outgoing[], b: readonly Outgoing[]): boolean {
  return a.length === b.length && a.every((o, i) => o === b[i])
}

/** What a bubble says now: `turnOpen` is the chat's own sight of a running turn. */
export function outState(o: Outgoing, turnOpen: boolean, now: number): OutState {
  if (o.phase !== 'sent') return o.phase
  // The daemon let it go (its prompt is on the way): no longer waiting.
  if (o.gone !== undefined) return 'sent'
  return turnOpen || now - o.at > QUEUED_AFTER_MS ? 'queued' : 'sent'
}

/** The line under a bubble. */
export function outLabel(s: OutState): string {
  switch (s) {
    case 'sending': return 'Sending…'
    case 'queued': return QUEUED_LABEL
    case 'sent': return 'Sent ✓'
    default: return 'Not sent'
  }
}

/** Said under a message that waits for the agent's turn to end. */
export const QUEUED_LABEL = 'Queued — goes in after the current turn'

/** When the bubbles next change by the clock alone, ms from now; null for never. */
export function nextChange(list: readonly Outgoing[], typedKnown: boolean, now: number): number | null {
  let soonest = Infinity
  for (const o of list) {
    if (o.phase !== 'sent') continue
    const at = [o.at + QUEUED_AFTER_MS + 1]
    if (o.gone !== undefined) at.push(o.gone + TYPED_GRACE_MS + 1)
    else if (o.typedId === undefined) at.push(o.at + (typedKnown ? TYPED_GRACE_MS : OUTGOING_KEEP_MS) + 1)
    for (const t of at) if (t > now) soonest = Math.min(soonest, t)
  }
  return Number.isFinite(soonest) ? soonest - now : null
}

/** A failed message kept across a reload of the page: its words, never lost. */
const FAILED_KEY = (sessionId: string) => `caprock.chat.failed.${sessionId}`

export function loadFailed(sessionId: string): string[] {
  try {
    const raw = sessionStorage.getItem(FAILED_KEY(sessionId))
    const list: unknown = raw ? JSON.parse(raw) : []
    return Array.isArray(list) ? list.filter((t): t is string => typeof t === 'string' && t.trim() !== '') : []
  } catch {
    return []
  }
}

export function saveFailed(sessionId: string, texts: readonly string[]): void {
  try {
    if (texts.length === 0) sessionStorage.removeItem(FAILED_KEY(sessionId))
    else sessionStorage.setItem(FAILED_KEY(sessionId), JSON.stringify(texts))
  } catch { /* storage refused: the bubble still shows until the page goes */ }
}
