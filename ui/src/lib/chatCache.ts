/**
 * The newest page of the last few conversations opened on this device, so a
 * phone that goes back to one shows it at once and fetches the fresh page
 * behind it (.ai/04-ui.md § From a phone, *Switching sessions*).
 *
 * On a phone every request is a round trip through the relay to the Mac, and
 * switching between two sessions sat on "loading…" for each of them, every
 * time (owner, 2026-12-02). What was on screen a minute ago is worth showing
 * while the page is asked again — it is replaced, never merged, once the fresh
 * page lands (components/ChatView), so a kept copy can never leave a message
 * twice or keep one the session no longer has.
 *
 * - **Bounded.** CHAT_KEPT sessions, the newest page of each; the oldest one
 *   opened goes first. In memory as fetched; in localStorage clipped (long
 *   tool output and inputs cut to CLIP chars) and under MAX_ENTRY and
 *   MAX_TOTAL characters, dropping its oldest events to fit.
 * - **Never an error.** Every storage access is in try/catch: a private
 *   window, a full quota or blocked site data leaves the memory copy only.
 * - **Forgotten with the computer.** Unpairing or forgetting a computer on
 *   this device (remote/boot forgetMachine) clears it, as does switching to
 *   another computer.
 *
 * Light on imports: remote/boot clears it before the dashboard loads.
 */
import type { Event } from './api'
import { onMemoryReset } from './memoryResets'

/** Conversations kept. */
export const CHAT_KEPT = 10
/** Characters per kept conversation in storage, and in all. */
export const MAX_ENTRY = 250_000
export const MAX_TOTAL = 1_200_000
/** A string in a stored event's payload longer than this is cut: what a tool
 *  printed or was handed. The fresh page replaces it within a round trip. */
export const CLIP = 2_000
/** A prompt and a reply are the conversation, and are kept whole. */
const WHOLE = new Set(['turn.user', 'turn.assistant'])

const PREFIX = 'caprock-chat-v1:'

export interface KeptChat {
  events: readonly Event[]
  /** When it was kept, unix ms. */
  at: number
}

const mem = new Map<string, KeptChat>()
onMemoryReset(() => mem.clear())

function storage(): Storage | undefined {
  try {
    return typeof window === 'undefined' ? undefined : window.localStorage
  } catch {
    return undefined
  }
}

/** The kept page of a session's conversation, or undefined. */
export function keptChat(sessionId: string): KeptChat | undefined {
  const m = mem.get(sessionId)
  if (m) return m
  const s = storage()
  if (!s) return undefined
  try {
    const raw = s.getItem(PREFIX + sessionId)
    if (!raw) return undefined
    const v = JSON.parse(raw) as Partial<KeptChat>
    if (!v || !Array.isArray(v.events) || typeof v.at !== 'number') return undefined
    const k = { events: v.events as Event[], at: v.at }
    remember(sessionId, k)
    return k
  } catch {
    return undefined
  }
}

function remember(sessionId: string, k: KeptChat) {
  mem.delete(sessionId) // re-inserted: the Map's order is the order of use
  mem.set(sessionId, k)
  while (mem.size > CHAT_KEPT) {
    const oldest = mem.keys().next().value
    if (oldest === undefined) break
    mem.delete(oldest)
  }
}

/**
 * Keeps `events` (the newest `limit` of them) as the session's conversation,
 * in memory at once and in storage unless `persist` is false.
 */
export function keepChat(sessionId: string, events: readonly Event[], limit: number, persist = true, at = Date.now()) {
  if (events.length === 0) return
  const page = events.length > limit ? events.slice(-limit) : events
  remember(sessionId, { events: page, at })
  if (persist) store(sessionId, page, at)
}

/** One event with every long string in its payload cut to CLIP. */
export function clipEvent(e: Event): Event {
  if (WHOLE.has(e.kind) || e.payload == null) return e
  let changed = false
  const clip = (v: unknown, depth: number): unknown => {
    if (typeof v === 'string') {
      if (v.length <= CLIP) return v
      changed = true
      return `${v.slice(0, CLIP)}…`
    }
    if (depth > 6 || v === null || typeof v !== 'object') return v
    if (Array.isArray(v)) return v.map((x) => clip(x, depth + 1))
    const out: Record<string, unknown> = {}
    for (const [k, x] of Object.entries(v as Record<string, unknown>)) out[k] = clip(x, depth + 1)
    return out
  }
  const payload = clip(e.payload, 0)
  return changed ? { ...e, payload } : e
}

function store(sessionId: string, page: readonly Event[], at: number) {
  const s = storage()
  if (!s) return
  try {
    let evs = page.map(clipEvent)
    let raw = JSON.stringify({ events: evs, at })
    // Too big still: its oldest events go, a quarter at a time.
    while (raw.length > MAX_ENTRY && evs.length > 1) {
      evs = evs.slice(Math.ceil(evs.length / 4))
      raw = JSON.stringify({ events: evs, at })
    }
    if (raw.length > MAX_ENTRY) {
      s.removeItem(PREFIX + sessionId)
      return
    }
    s.setItem(PREFIX + sessionId, raw)
    trim(s)
  } catch {
    /* quota or storage refused: the memory copy is enough */
  }
}

/** The oldest kept conversations out, past CHAT_KEPT or MAX_TOTAL. */
function trim(s: Storage) {
  const entries: { k: string; size: number; at: number }[] = []
  for (let i = 0; i < s.length; i++) {
    const k = s.key(i)
    if (!k || !k.startsWith(PREFIX)) continue
    const raw = s.getItem(k) ?? ''
    // `at` is written last: read off the tail rather than parsing each page.
    const m = /"at":(\d+)\}$/.exec(raw.slice(-32))
    entries.push({ k, size: raw.length, at: m ? Number(m[1]) : 0 })
  }
  entries.sort((a, b) => b.at - a.at) // newest first
  let total = 0
  entries.forEach((e, i) => {
    total += e.size
    if (i >= CHAT_KEPT || total > MAX_TOTAL) s.removeItem(e.k)
  })
}

/** Forgets every kept conversation, in memory and in storage. */
export function clearChats() {
  mem.clear()
  const s = storage()
  if (!s) return
  try {
    const keys: string[] = []
    for (let i = 0; i < s.length; i++) {
      const k = s.key(i)
      if (k && k.startsWith(PREFIX)) keys.push(k)
    }
    keys.forEach((k) => s.removeItem(k))
  } catch {
    /* storage unavailable: nothing kept there */
  }
}

/** Memory only, for a test that reads what storage alone gives back. */
export function forgetChatMemory() {
  mem.clear()
}
