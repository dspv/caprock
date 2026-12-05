/**
 * A conversation's newest page asked for before its chat is on screen
 * (.ai/04-ui.md § From a phone, *Switching sessions*).
 *
 * On a phone every request is a round trip through the relay. The session
 * page used to ask for the session's header first and its conversation only
 * once the header had landed — two round trips, one after the other, before
 * a single message showed. Now the page starts the conversation's request
 * with the header's (startChatLoad), and the phone home asks ahead for the
 * sessions on its Continue list (prefetchChats), so a first open is often
 * already answered.
 *
 * A page asked ahead is only good with what happened after it: from the
 * moment it is asked, a live listener keeps every event of that session that
 * arrives, and the chat that takes the page (takeChatLoad) gets both merged.
 * A dropped or replaced live link (a `reset`, or a `hello` on a link that was
 * up) spoils it —
 * the chat then asks itself — as does LOAD_FRESH_MS passing untaken, which
 * also stops the listener. The page stays kept for showing either way
 * (lib/chatCache).
 *
 * **Followed.** A conversation that leaves the screen (ChatView, on a phone)
 * or lands asked ahead keeps being followed: its events, as the chat held
 * them, with every live event of that session merged in as it arrives
 * (followChat). Opening it again takes that (unfollow) and asks nothing —
 * it is what the chat would show had it stayed open. Only on a link that
 * resumes without a gap (live.resumes); a `reset` stops it, and the chat
 * then opens on the kept page and asks the fresh one. FOLLOWED at most, the
 * oldest let go first, each with CHAT_PAGE_EVENTS events at most.
 */
import { api, type Event } from './api'
import { live } from './live'
import { mergeEvents } from './chat'
import { CHAT_KEPT, keepChat, keptChat } from './chatCache'
import { onMemoryReset } from './memoryResets'

/** Events fetched when a chat opens, and per page back. */
export const CHAT_PAGE_EVENTS = 300
/** How long a page asked ahead waits to be taken. */
export const LOAD_FRESH_MS = 60_000
/** Sessions the phone home asks ahead for: the top of its Continue list. */
export const PREFETCH_TOP = 5
/** A session's conversation is not asked ahead again within this of the last
 *  time it was fetched or kept. */
export const PREFETCH_EVERY_MS = 60_000
/** Live events held beside a page; past this many the page is spoiled. */
const BUFFER_MAX = 1000
/** Conversations followed off screen, the most recently left first kept. */
export const FOLLOWED = CHAT_KEPT
/** Live events a followed conversation holds apart before merging them in. */
const FOLD_AT = 64

interface Follow {
  events: readonly Event[]
  /** Live events not merged in yet: merged on a read, or past FOLD_AT. */
  pending: Event[]
  /** `events` reach back to the session's first event. */
  complete: boolean
  off: () => void
}

const follows = new Map<string, Follow>()

function fold(f: Follow) {
  if (f.pending.length === 0) return
  const merged = mergeEvents(f.events, f.pending)
  f.pending = []
  if (merged.length > CHAT_PAGE_EVENTS) {
    f.events = merged.slice(-CHAT_PAGE_EVENTS)
    f.complete = false
  } else f.events = merged
}

/**
 * Follows a conversation off screen from `events`, what the chat held of it
 * up to now; `complete` when they reach back to its first event. Nothing
 * when the live link cannot resume without a gap (live.resumes): the kept
 * page (lib/chatCache) is all there is then.
 */
export function followChat(sessionId: string, events: readonly Event[], complete: boolean): void {
  unfollow(sessionId)
  if (!live.resumes || events.length === 0) return
  const f: Follow = { events, pending: [], complete, off: () => {} }
  if (events.length > CHAT_PAGE_EVENTS) {
    f.events = events.slice(-CHAT_PAGE_EVENTS)
    f.complete = false
  }
  f.off = live.onFrame((fr) => {
    // The daemon no longer holds what was missed: what is followed has a hole.
    if (fr.type === 'reset') { letGo(sessionId, f); return }
    if ((fr.type !== 'event' && fr.type !== 'event_update') || fr.data.session_id !== sessionId) return
    f.pending.push(fr.data)
    if (f.pending.length >= FOLD_AT) fold(f)
  })
  follows.set(sessionId, f)
  while (follows.size > FOLLOWED) {
    const oldest = follows.keys().next().value
    if (oldest === undefined) break
    unfollow(oldest)
  }
}

/** A followed conversation that can no longer be trusted: kept for showing only. */
function letGo(sessionId: string, f: Follow) {
  if (follows.get(sessionId) !== f) return
  follows.delete(sessionId)
  f.off()
  fold(f)
  keepChat(sessionId, f.events, CHAT_PAGE_EVENTS, false)
}

/** The followed conversation, current to the last live event; it stays followed. */
export function followedChat(sessionId: string): { events: readonly Event[]; complete: boolean } | undefined {
  const f = follows.get(sessionId)
  if (!f) return undefined
  fold(f)
  return { events: f.events, complete: f.complete }
}

/** Stops following a conversation, handing back what was followed: the chat that opens it follows it from here. */
export function unfollow(sessionId: string): { events: readonly Event[]; complete: boolean } | undefined {
  const f = follows.get(sessionId)
  if (!f) return undefined
  follows.delete(sessionId)
  f.off()
  fold(f)
  return { events: f.events, complete: f.complete }
}

onMemoryReset(() => { for (const id of [...follows.keys()]) unfollow(id) })

interface Load {
  promise: Promise<readonly Event[]>
  buffer: Event[]
  spoiled: boolean
  off: () => void
  timer: ReturnType<typeof setTimeout> | null
}

const loads = new Map<string, Load>()

function stop(l: Load) {
  l.off()
  if (l.timer !== null) clearTimeout(l.timer)
  l.timer = null
}

function drop(sessionId: string) {
  const l = loads.get(sessionId)
  if (!l) return
  loads.delete(sessionId)
  stop(l)
}

onMemoryReset(() => { for (const id of [...loads.keys()]) drop(id) })

/** Starts asking for a session's newest page, unless a good one is already on its way. */
export function startChatLoad(sessionId: string): void {
  // Followed off screen: already current, nothing to ask.
  if (follows.has(sessionId)) return
  const cur = loads.get(sessionId)
  if (cur && !cur.spoiled) return
  drop(sessionId)
  const l: Load = { promise: Promise.resolve([]), buffer: [], spoiled: false, off: () => {}, timer: null }
  // Listening first: an event written after the page was read reaches the
  // buffer, one written before is in the page, and one in both is merged by id.
  // A hello on a link that was up is a new link, with a gap the chat must
  // close itself; the first hello of a link still connecting is not (the
  // chat's own listener starts the same way).
  let wasLive = live.getState().link.phase === 'live'
  l.off = live.onFrame((f) => {
    if (f.type === 'hello' && !wasLive) { wasLive = true; return }
    if (f.type === 'reset' || f.type === 'hello') { l.spoiled = true; return }
    if ((f.type !== 'event' && f.type !== 'event_update') || f.data.session_id !== sessionId) return
    if (l.buffer.length >= BUFFER_MAX) l.spoiled = true
    else l.buffer.push(f.data)
  })
  l.promise = api.recentEvents(sessionId, CHAT_PAGE_EVENTS).then((page) => {
    keepChat(sessionId, page, CHAT_PAGE_EVENTS)
    // Not taken yet, on a link that resumes: followed from here, so it
    // stays current past LOAD_FRESH_MS and opening it asks nothing.
    if (loads.get(sessionId) === l && !l.spoiled && live.resumes) {
      const buffer = l.buffer
      drop(sessionId)
      followChat(sessionId, mergeEvents(page, buffer), page.length < CHAT_PAGE_EVENTS)
      return page
    }
    if (loads.get(sessionId) === l) l.timer = setTimeout(() => { if (loads.get(sessionId) === l) drop(sessionId) }, LOAD_FRESH_MS)
    return page
  })
  l.promise.catch(() => { if (loads.get(sessionId) === l) drop(sessionId) })
  loads.set(sessionId, l)
}

/**
 * The page asked ahead for this session, with every live event since merged
 * in — or undefined when none is good, and the chat asks itself. Taken once:
 * from here the chat's own live listener follows the session.
 */
export function takeChatLoad(sessionId: string): Promise<readonly Event[]> | undefined {
  const l = loads.get(sessionId)
  if (!l) return undefined
  loads.delete(sessionId)
  stop(l)
  if (l.spoiled) return undefined
  const buffer = l.buffer
  return l.promise.then((page) => mergeEvents(page, buffer))
}

/** True while a page for this session is on its way, waits to be taken, or is followed. */
export function chatLoadPending(sessionId: string): boolean {
  if (follows.has(sessionId)) return true
  const l = loads.get(sessionId)
  return !!l && !l.spoiled
}

/**
 * Asks ahead for the conversations of the first PREFETCH_TOP sessions: each
 * at most once per PREFETCH_EVERY_MS, counting a fetch the chat made itself.
 */
export function prefetchChats(sessionIds: readonly string[], now = Date.now()): void {
  for (const id of sessionIds.slice(0, PREFETCH_TOP)) {
    if (!id || chatLoadPending(id)) continue
    const kept = keptChat(id)
    if (kept && now - kept.at < PREFETCH_EVERY_MS) continue
    startChatLoad(id)
  }
}
