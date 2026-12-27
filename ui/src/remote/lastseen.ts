/**
 * When this phone last heard from each of its computers, kept in its own
 * storage so a page opened later still knows (owner, 2026-12-02, translated:
 * "on my phone nothing connects to the sessions, not even on Wi-Fi" — the
 * Mac's own internet was down from about 20:10, and the phone could not say
 * so). The relay keeps no such time and is not asked for one: what the phone
 * says is what it saw itself — a finished handshake, or a frame the computer
 * encrypted, never the relay's pong.
 *
 * Writes are throttled to one per SEEN_WRITE_MS per computer: a frame arrives
 * many times a second while a session streams. Every storage access is in
 * try/catch; a private window keeps the time for this page only.
 */

import { dateWords } from '../lib/dateformat'

const KEY = 'caprock.remote.lastSeen'
/** At most one storage write per computer this often. */
export const SEEN_WRITE_MS = 5_000

const memory = new Map<string, number>()
const written = new Map<string, number>()

function readAll(): Record<string, number> {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '{}') as unknown
    return v && typeof v === 'object' ? (v as Record<string, number>) : {}
  } catch {
    return {}
  }
}

function writeAll(all: Record<string, number>) {
  try {
    localStorage.setItem(KEY, JSON.stringify(all))
  } catch { /* kept in memory for this page */ }
}

/** The computer answered this phone at t. */
export function noteSeen(id: string, t = Date.now()) {
  if (!id) return
  memory.set(id, Math.max(memory.get(id) ?? 0, t))
  if (t - (written.get(id) ?? 0) < SEEN_WRITE_MS) return
  written.set(id, t)
  const all = readAll()
  if ((all[id] ?? 0) >= t) return
  all[id] = t
  writeAll(all)
}

/** When this phone last heard from the computer, or null if it never has. */
export function lastSeen(id: string): number | null {
  const stored = readAll()[id]
  const t = Math.max(memory.get(id) ?? 0, typeof stored === 'number' && Number.isFinite(stored) ? stored : 0)
  return t > 0 ? t : null
}

/** Forgets a computer's time, with the computer (boot.forgetMachine). */
export function forgetSeen(id: string) {
  memory.delete(id)
  written.delete(id)
  const all = readAll()
  if (!(id in all)) return
  delete all[id]
  writeAll(all)
}

/** For the tests: what this page holds in memory goes. */
export function resetSeenMemory() {
  memory.clear()
  written.clear()
}

function clock(t: number): string {
  return dateWords(new Date(t), [], { hour: '2-digit', minute: '2-digit' })
}

/**
 * "20:10" today, "yesterday 20:10", "30 Nov 20:10" before that: a time a
 * person reads at a glance, in the phone's own locale and clock.
 */
export function seenText(t: number, now = Date.now()): string {
  const d = new Date(t)
  const today = new Date(now)
  if (d.toDateString() === today.toDateString()) return clock(t)
  const y = new Date(now)
  y.setDate(y.getDate() - 1)
  if (d.toDateString() === y.toDateString()) return `yesterday ${clock(t)}`
  return `${dateWords(d, [], { day: 'numeric', month: 'short' })} ${clock(t)}`
}
