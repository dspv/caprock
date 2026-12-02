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
 */
import { api, type Event } from './api'
import { live } from './live'
import { mergeEvents } from './chat'
import { keepChat, keptChat } from './chatCache'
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

/** True while a page for this session is on its way or waits to be taken. */
export function chatLoadPending(sessionId: string): boolean {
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
