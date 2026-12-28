/**
 * Jump letters: every open tab past ⌘1–9 reachable from the keyboard.
 *
 * ⇧⌘Space (Ctrl+Shift+Space off macOS, JUMP_KEY in lib/appkeys) shows a
 * letter on every open tab in the strip and on its sidebar row; the letter
 * brings that tab to the front. Esc, a click or any other key puts the
 * letters away. The owner keeps 10–20 sessions open and ⌘1–9 reach the
 * first eight and the last only (owner, 2026-12-16; seven simulated users
 * picked this over renumbering by state, hiding idle tabs and ⌃Tab history).
 *
 * A tab's letter is its own for as long as it is open: given when the tab
 * opens, home row first, kept through closes and drags around it, and a
 * closed tab's letter goes to the next tab that opens. So the hand learns
 * "the deploy agent is D" and it stays D. Kept in localStorage beside the
 * workspace, which brings the tabs back after a restart.
 *
 * Letters that read like digits (o, i, z) are never shown alone, and x and z
 * start the two-letter hints once the single letters run out: x then a
 * letter, z then a letter. A prefix letter is never a tab's whole hint, so
 * typing x only narrows the badges to those that start with it.
 */
import { useSyncExternalStore } from 'react'
import type { KeyLike } from './appkeys'

/** The single letters, in the order they are given: the home row, then the rows above and below. */
export const JUMP_SINGLES = 'asdfghjklewrutyqpcvnmb'
/** The letters that start a two-letter hint, never a hint alone. */
export const JUMP_PREFIXES = 'xz'

/** Every hint, in the order a new tab takes the first free one. */
export const JUMP_CODES: readonly string[] = [
  ...JUMP_SINGLES,
  ...[...JUMP_PREFIXES].flatMap((p) => [...JUMP_SINGLES].map((s) => p + s)),
]

const VALID = new Set(JUMP_CODES)

/**
 * Each open tab's hint: the ones it had are kept, a closed tab's is freed,
 * and a new tab takes the first free hint in JUMP_CODES order. Returns `prev`
 * itself when nothing changed, so a memo or a save can skip.
 */
export function assignJumpCodes(prev: Readonly<Record<string, string>>, ids: readonly string[]): Record<string, string> {
  const next: Record<string, string> = {}
  const used = new Set<string>()
  for (const id of ids) {
    const c = prev[id]
    if (c && VALID.has(c) && !used.has(c)) {
      next[id] = c
      used.add(c)
    }
  }
  let at = 0
  for (const id of ids) {
    if (next[id]) continue
    while (at < JUMP_CODES.length && used.has(JUMP_CODES[at]!)) at++
    // Past 66 open tabs a tab has no hint; the overflow list still reaches it.
    if (at >= JUMP_CODES.length) break
    next[id] = JUMP_CODES[at]!
    used.add(JUMP_CODES[at]!)
  }
  const a = Object.keys(prev)
  const b = Object.keys(next)
  if (a.length === b.length && b.every((k) => prev[k] === next[k])) return prev as Record<string, string>
  return next
}

export const JUMP_STORE_KEY = 'caprock.app.tabjump.v1'

export function loadJumpCodes(): Record<string, string> {
  try {
    const v = JSON.parse(localStorage.getItem(JUMP_STORE_KEY) ?? 'null') as unknown
    if (!v || typeof v !== 'object' || Array.isArray(v)) return {}
    const out: Record<string, string> = {}
    for (const [k, c] of Object.entries(v as Record<string, unknown>)) if (typeof c === 'string' && VALID.has(c)) out[k] = c
    return out
  } catch {
    return {}
  }
}

export function saveJumpCodes(codes: Readonly<Record<string, string>>): void {
  try { localStorage.setItem(JUMP_STORE_KEY, JSON.stringify(codes)) } catch { /* not kept */ }
}

/** What one key press does while the letters are shown. */
export type JumpStep =
  | { kind: 'focus'; tabId: string }
  /** The first letter of a two-letter hint: only the hints that start with it stay. */
  | { kind: 'narrow'; typed: string }
  /** The letters go away; `pass` lets the key go on to do what it does (an app chord). */
  | { kind: 'cancel'; pass: boolean }
  /** A modifier pressed alone: nothing yet. */
  | { kind: 'ignore' }

const MODIFIER_KEYS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'CapsLock', 'AltGraph', 'Fn', 'OS'])

/**
 * One key press while the letters are shown. Read by the key's code
 * (KeyA…), so the letters are the same on any layout, a Greek or Japanese one
 * included. A letter is never typed into the terminal: the caller swallows
 * every step but a cancel that passes. A letter held with ⌘, Ctrl or Alt is
 * a chord, not a letter: the letters go and the chord does what it does,
 * unless `isJumpChord` says it is this mode's own chord, which only closes it.
 */
export function jumpStep(e: KeyLike, typed: string, codes: ReadonlyMap<string, string>, isJumpChord = false): JumpStep {
  if (MODIFIER_KEYS.has(e.key)) return { kind: 'ignore' }
  if (isJumpChord) return { kind: 'cancel', pass: false }
  if (e.key === 'Escape') return { kind: 'cancel', pass: false }
  const chord = e.metaKey || e.ctrlKey || e.altKey
  const m = /^Key([A-Z])$/.exec(e.code ?? '')
  if (!m || chord) return { kind: 'cancel', pass: chord }
  const next = typed + m[1]!.toLowerCase()
  let prefix = false
  for (const [tabId, code] of codes) {
    if (code === next) return { kind: 'focus', tabId }
    if (code.startsWith(next)) prefix = true
  }
  return prefix ? { kind: 'narrow', typed: next } : { kind: 'cancel', pass: false }
}

/** The letters on screen: off, or on with what was typed so far and each tab's hint. */
export type JumpMode = { on: false } | { on: true; typed: string; codes: ReadonlyMap<string, string> }

let mode: JumpMode = { on: false }
const listeners = new Set<() => void>()

function emit(next: JumpMode): void {
  mode = next
  for (const l of listeners) l()
}

export function jumpMode(): JumpMode {
  return mode
}

/** Shows the letters: `codes` is tab id → hint. */
export function startJump(codes: ReadonlyMap<string, string>): void {
  emit({ on: true, typed: '', codes })
}

export function narrowJump(typed: string): void {
  if (mode.on) emit({ ...mode, typed })
}

export function stopJump(): void {
  if (mode.on) emit({ on: false })
}

function subscribe(l: () => void): () => void {
  listeners.add(l)
  return () => listeners.delete(l)
}

let known: ReadonlyMap<string, string> = new Map()

/** Each open tab's hint, letters shown or not: a row ⌘1–9 do not reach names its own. */
export function publishJumpCodes(codes: ReadonlyMap<string, string>): void {
  known = codes
  for (const l of listeners) l()
}

/** A tab's hint at any time; '' when it has none. */
export function useJumpCode(tabId: string): string {
  return useSyncExternalStore(subscribe, () => known.get(tabId) ?? '', () => '')
}

/** Whether the letters are shown. */
export function useJumpOn(): boolean {
  return useSyncExternalStore(subscribe, () => mode.on, () => false)
}

/**
 * A tab's badge while the letters are shown: its hint and what was typed of
 * it. Undefined while they are not, or when what was typed rules it out.
 */
export function useJumpHint(tabId: string): { code: string; typed: string } | undefined {
  const code = useSyncExternalStore(subscribe, () => {
    if (!mode.on) return ''
    const c = mode.codes.get(tabId) ?? ''
    return c.startsWith(mode.typed) ? `${c}\n${mode.typed}` : ''
  }, () => '')
  if (!code) return undefined
  const [c, typed] = code.split('\n') as [string, string]
  return { code: c, typed }
}
