/**
 * What you sent, until the session's own record of it lands (.ai/04-ui.md §
 * Chat, *What you send*): the state machine behind the chat's outgoing
 * bubble, kept apart from the view so it can be tested on its own.
 *
 *   sending ─ the daemon took it ─▶ sent ─ the agent is busy ─▶ queued
 *      │                              │                          │
 *      │                              ├── a prompt carrying it lands ──┤ ▶ gone
 *      │                              └── its turn ended, no record ──▶ unrecorded
 *      └ refused / unreachable ▶ failed
 *
 * - **Queued** is a message the daemon typed in while Claude Code was still
 *   in a turn: Claude Code holds it in its own input until the turn ends,
 *   and only then records it — or takes it into the running turn, which the
 *   transcript records as a queued_command attachment, a `turn.user` with
 *   `queued: true` here. The daemon keeps what it typed and no prompt has
 *   carried yet (`typed` on the queue, 03-contracts § Queued messages, in
 *   its database since 2026-12-01), so a page loaded again — a phone's tab
 *   woken up, a daemon restarted — shows it too. A message the daemon held
 *   itself is the queue's bubble (QueuedList), not this one.
 * - **Never twice, never silently gone.** A bubble goes the moment a
 *   main-thread prompt that holds its words arrives after it (by event id
 *   for one sent from this page, by time for one read back from the daemon).
 *   One the daemon's typed list stopped carrying because a record carries it
 *   waits for that record to show here (up to RECORD_WAIT_MS). One whose turn
 *   ended with no record at all is on the daemon's `unrecorded` list: it
 *   stays, *Sent — not shown in the transcript*, until a newer prompt or
 *   Dismiss.
 * - **Mixed versions.** A daemon without the `typed` list (`typed === null`
 *   here) gets the behaviour from before: a sent bubble waits up to two
 *   minutes for its record. One with `typed` but without `unrecorded`
 *   (`unrecorded === null`; 2026-12-01 to its follow-up) lets a bubble go
 *   TYPED_GRACE_MS after its list did.
 */
import type { Event, TypedMessage } from './api'

/** Where one bubble stands. */
export type OutPhase = 'sending' | 'sent' | 'failed'

/** What a bubble says, as drawn (`data-outgoing`). */
export type OutState = 'sending' | 'sent' | 'queued' | 'untaken' | 'unrecorded' | 'failed'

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
  /** The daemon lists it as unrecorded: its turn ended and no record carries it. */
  unrecorded?: boolean
  /** Why it was not sent, for a failed one. */
  why?: string
  /** The message the chat was started with (lib/firstMessage): no queue
   *  carries it, and the session's first prompt, whatever its words, is it. */
  first?: boolean
}

/** A main-thread prompt as the chat holds it, its words with spacing folded. */
export interface Prompt {
  id: number
  ts: number
  text: string
  /** Its wordsOnly, made once. */
  words?: string
}

/** How long a sent bubble waits for its record from a daemon with no typed list. */
export const OUTGOING_KEEP_MS = 120_000
/** How long a bubble the daemon's list let go waits for its prompt event (a daemon with no unrecorded list). */
export const TYPED_GRACE_MS = 8_000
/** How long a bubble the daemon settled by a record waits for that record to show here. */
export const RECORD_WAIT_MS = 60_000
/** Sent and not recorded this long: the agent took it into its own queue. */
export const QUEUED_AFTER_MS = 6_000
/** Sent into a session that has taken no prompt yet, with no turn running,
 *  and not recorded this long: the agent never took it in — Claude Code on a
 *  screen of its own (signing in, trusting the folder), not in a turn. Long
 *  enough for a slow first start on Windows. */
export const UNTAKEN_AFTER_MS = 20_000
/** Clock difference allowed between the daemon's typed time and the prompt's. */
const SKEW_MS = 2_000

/** Text compared without its spacing: the terminal and the transcript differ there. */
export function sameText(s: string): string {
  return s.replace(/\s+/g, ' ').trim()
}

/** What Claude Code adds around or in place of what was typed: a paste's
 *  tags, an attached image's `[Image #N]`, a paste's placeholder, a reminder. */
const PROMPT_MARKS = /<\/?pasted_content[^>]*>|\[Image #\d+\]|\[Pasted (?:text|Content)[^\]]*\]|<system-reminder>[\s\S]*?<\/system-reminder>/g

/**
 * Text reduced to its letters and digits, lowercased, one space between
 * runs, with PROMPT_MARKS taken out first — the daemon's wordsOnly
 * (internal/daemon/queuetyped.go). A record carries a message's words even
 * where it differs in everything else: photos ahead of them, a paste's tags,
 * an emoji a terminal changed (a stand's chat, 2026-12-24: a message sent
 * with four photos stayed *Sent — not shown in the transcript* after its
 * reply). Empty for text with no letter or digit.
 */
export function wordsOnly(s: string): string {
  return s.replace(PROMPT_MARKS, ' ').toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean).join(' ')
}

/** The session's own prompts on the main thread. */
export function promptsOf(events: readonly Event[]): Prompt[] {
  const out: Prompt[] = []
  for (const e of events) {
    if (e.kind !== 'turn.user' || e.agent_id) continue
    const p = (e.payload ?? {}) as { prompt?: unknown; text?: unknown }
    const raw = String(p.prompt ?? p.text ?? '')
    out.push({ id: e.id, ts: Date.parse(e.ts), text: sameText(raw), words: wordsOnly(raw) })
  }
  return out
}

/** Whether a prompt that carries o's words arrived after it. */
export function landed(o: Pick<Outgoing, 'text' | 'after' | 'since'>, prompts: readonly Prompt[]): boolean {
  const t = sameText(o.text)
  if (!t) return false
  const w = wordsOnly(o.text)
  return prompts.some((p) => p.id > o.after && (o.since === undefined || !(p.ts < o.since)) &&
    (w ? (p.words ?? wordsOnly(p.text)).includes(w) : p.text.includes(t)))
}

/** A bubble for a message the daemon says it typed, read back after a reload. */
export function fromTyped(t: TypedMessage, unrecorded = false): Outgoing {
  const at = Date.parse(t.at)
  const when = Number.isFinite(at) ? at : Date.now()
  return { key: -t.id, text: t.text, phase: 'sent', at: when, after: 0, since: when - SKEW_MS, typedId: t.id, ...(unrecorded ? { unrecorded: true } : {}) }
}

/** What the daemon's queue says of the messages it typed (lib/queue). */
export interface TypedLists {
  /** Waiting for a record; null from a daemon that keeps no list. */
  typed: readonly TypedMessage[] | null
  /** Their turn ended with no record; null from a daemon that does not say. */
  unrecorded?: readonly TypedMessage[] | null
}

/**
 * The bubbles after what changed: the prompts recorded, the daemon's typed
 * lists (or the typed list alone, as before), and the clock. `settled` is
 * the caller's memory of typed ids whose prompt already landed here, or that
 * the reader dismissed: added to, and never read back from the daemon's
 * lists again (its frame may lag).
 */
export function reconcile(list: readonly Outgoing[], daemon: TypedLists | readonly TypedMessage[] | null, prompts: readonly Prompt[], now: number, settled: Set<number> = new Set()): Outgoing[] {
  const { typed, unrecorded = null } = daemon === null || Array.isArray(daemon) ? { typed: daemon as readonly TypedMessage[] | null } : daemon as TypedLists
  const out: Outgoing[] = []
  const ids = typed ? new Set(typed.map((t) => t.id)) : null
  const lost = unrecorded ? new Set(unrecorded.map((t) => t.id)) : null
  for (const o of list) {
    if (o.phase !== 'sent') { out.push(o); continue }
    if (o.first) { if (prompts.length === 0) out.push(o); continue }
    if (landed(o, prompts)) {
      if (o.typedId !== undefined) settled.add(o.typedId)
      continue
    }
    if (o.typedId !== undefined && settled.has(o.typedId)) continue
    if (ids && o.typedId !== undefined) {
      if (ids.has(o.typedId)) { out.push(o.gone === undefined && !o.unrecorded ? o : { ...o, gone: undefined, unrecorded: undefined }); continue }
      if (lost?.has(o.typedId)) { out.push(o.unrecorded && o.gone === undefined ? o : { ...o, gone: undefined, unrecorded: true }); continue }
      // Off both lists: a record carries it (it shows here soon), or with an
      // older daemon, it may simply have gone.
      const gone = o.gone ?? now
      if (now - gone <= (lost ? RECORD_WAIT_MS : TYPED_GRACE_MS)) out.push(o.gone === gone && !o.unrecorded ? o : { ...o, gone, unrecorded: undefined })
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
    const readBack = (t: TypedMessage, isLost: boolean) => {
      if (held.has(t.id) || settled.has(t.id) || onTheWay.has(sameText(t.text))) return
      const o = fromTyped(t, isLost)
      if (landed(o, prompts)) settled.add(t.id)
      else out.push(o)
    }
    for (const t of typed) readBack(t, false)
    for (const t of unrecorded ?? []) readBack(t, true)
  }
  // One bubble per typed message: the one sent from this page wins over the
  // copy read back from the daemon before its answer came.
  const mine = new Set(out.filter((o) => o.key > 0 && o.typedId !== undefined).map((o) => o.typedId))
  const deduped = out.filter((o) => !(o.key < 0 && mine.has(o.typedId)))
  deduped.sort((a, b) => a.at - b.at || a.key - b.key)
  return same(list, deduped) ? (list as Outgoing[]) : deduped
}

/**
 * The bubbles to draw with these prompts: a sent one whose record is among
 * them is left out at once. reconcile drops it too, but in an effect, after
 * the render that first draws the record — one frame that showed the message
 * twice. Same list back when nothing is left out.
 */
export function drawnOutgoing(list: readonly Outgoing[], prompts: readonly Prompt[]): readonly Outgoing[] {
  const out = list.filter((o) => o.phase !== 'sent' || !(o.first ? prompts.length > 0 : landed(o, prompts)))
  return out.length === list.length ? list : out
}

function same(a: readonly Outgoing[], b: readonly Outgoing[]): boolean {
  return a.length === b.length && a.every((o, i) => o === b[i])
}

/** What a bubble says now: `turnOpen` is the chat's own sight of a running
 *  turn; `fresh`, that the session has taken no prompt yet. */
export function outState(o: Outgoing, turnOpen: boolean, now: number, fresh = false): OutState {
  if (o.phase !== 'sent') return o.phase
  if (o.unrecorded) return 'unrecorded'
  // The daemon let it go (its prompt is on the way): no longer waiting.
  if (o.gone !== undefined) return 'sent'
  // The first message is what a running turn is on, never behind it.
  if (turnOpen) return o.first ? 'sent' : 'queued'
  // Nothing to queue behind in a session that never took a prompt: no record
  // means the agent did not take it in. "Queued" there sent a user waiting
  // for a turn that was not running (2026-12-23: Claude Code on a Windows PC
  // stood on a first screen of its own).
  if (fresh) return now - o.at > UNTAKEN_AFTER_MS ? 'untaken' : 'sent'
  return now - o.at > QUEUED_AFTER_MS ? 'queued' : 'sent'
}

/** The line under a bubble. */
export function outLabel(s: OutState): string {
  switch (s) {
    case 'sending': return 'Sending…'
    case 'queued': return QUEUED_LABEL
    case 'untaken': return UNTAKEN_LABEL
    case 'unrecorded': return UNRECORDED_LABEL
    case 'sent': return 'Sent ✓'
    default: return 'Not sent'
  }
}

/** Said under a message that waits for the agent's turn to end. */
export const QUEUED_LABEL = 'Queued — goes in after the current turn'

/** Said under a message the agent never took in (`untaken`). */
export const UNTAKEN_LABEL = 'Not taken in — the agent may be waiting on a screen of its own'

/** Said under a message whose turn ended with no record of it. */
export const UNRECORDED_LABEL = 'Sent — not shown in the transcript'

/** When the bubbles next change by the clock alone, ms from now; null for never. */
export function nextChange(list: readonly Outgoing[], typedKnown: boolean, now: number, unrecordedKnown = false, fresh = false): number | null {
  let soonest = Infinity
  for (const o of list) {
    if (o.phase !== 'sent' || o.unrecorded) continue
    const at = [o.at + (fresh ? UNTAKEN_AFTER_MS : QUEUED_AFTER_MS) + 1]
    if (o.gone !== undefined) at.push(o.gone + (unrecordedKnown ? RECORD_WAIT_MS : TYPED_GRACE_MS) + 1)
    else if (o.typedId === undefined && !o.first) at.push(o.at + (typedKnown ? TYPED_GRACE_MS : OUTGOING_KEEP_MS) + 1)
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

/** Typed ids the reader dismissed as unrecorded, kept across a reload of the page. */
const DISMISSED_KEY = (sessionId: string) => `caprock.chat.dismissedTyped.${sessionId}`

export function loadDismissed(sessionId: string): number[] {
  try {
    const raw = sessionStorage.getItem(DISMISSED_KEY(sessionId))
    const list: unknown = raw ? JSON.parse(raw) : []
    return Array.isArray(list) ? list.filter((n): n is number => typeof n === 'number' && Number.isFinite(n)) : []
  } catch {
    return []
  }
}

export function saveDismissed(sessionId: string, ids: readonly number[]): void {
  try {
    // The newest few: the daemon keeps 20 a session, for 2 hours.
    if (ids.length === 0) sessionStorage.removeItem(DISMISSED_KEY(sessionId))
    else sessionStorage.setItem(DISMISSED_KEY(sessionId), JSON.stringify(ids.slice(-50)))
  } catch { /* storage refused: it comes back on a reload until a newer prompt */ }
}
