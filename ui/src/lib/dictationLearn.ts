/**
 * What dictation learns from the user's corrections, kept on this phone
 * (.ai/04-ui.md § The iOS app, *Words it expects*).
 *
 * When text that was dictated is edited before it is sent, the two are
 * compared word by word. A few words the recogniser wrote that the user
 * replaced with a few words of their own — "cap rock" → "Caprock" — are a
 * correction: the typed words become a **learned term**, handed to the
 * recogniser as a word to expect next time (lib/dictationVocab), and the
 * pair is kept as a **fix**. A fix the user has made twice is applied to
 * what the recogniser writes from then on; once could be a change of mind,
 * twice is the recogniser getting the same word wrong.
 *
 * Kept in this browser's localStorage, capped (newest kept), and every
 * access in try/catch: a blocked storage only means nothing is learned.
 * Nothing of it leaves the phone.
 */
import { replaceNotAfter } from './notAfter'

const KEY = 'caprock.dictation.learned.v1'
const LETTER_OR_DIGIT = /[\p{L}\p{N}]/u
/** The most learned terms kept. */
export const MAX_TERMS = 40
/** The most fixes kept. */
export const MAX_FIXES = 60
/** A fix is applied once the user made it this many times. */
export const FIX_AFTER = 2
/** The longest replacement, in words, that counts as a correction. */
const MAX_HUNK_WORDS = 3

export interface LearnedTerm {
  t: string
  at: number
}

export interface LearnedFix {
  /** What the recogniser wrote, folded (lower case, no punctuation). */
  heard: string
  /** What the user typed instead. */
  typed: string
  /** How many times the user made this correction. */
  n: number
  at: number
}

interface Kept {
  terms: LearnedTerm[]
  fixes: LearnedFix[]
}

let memo: Kept | null = null

function storage(): Storage | undefined {
  try {
    return typeof window === 'undefined' ? undefined : window.localStorage
  } catch {
    return undefined
  }
}

function load(): Kept {
  if (memo) return memo
  let kept: Kept = { terms: [], fixes: [] }
  try {
    const raw = storage()?.getItem(KEY)
    if (raw) {
      const v = JSON.parse(raw) as Partial<Kept>
      kept = {
        terms: Array.isArray(v.terms) ? v.terms.filter((x) => x && typeof x.t === 'string' && x.t.trim()) : [],
        fixes: Array.isArray(v.fixes) ? v.fixes.filter((x) => x && typeof x.heard === 'string' && typeof x.typed === 'string' && x.heard && x.typed.trim()) : [],
      }
    }
  } catch {
    /* unreadable: start empty */
  }
  memo = kept
  return kept
}

function save(k: Kept) {
  memo = k
  try {
    storage()?.setItem(KEY, JSON.stringify(k))
  } catch {
    /* full or blocked: kept for this page only */
  }
}

/** A word as compared: lower case, punctuation at its edges dropped. */
export function fold(word: string): string {
  return word.toLowerCase().replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, '')
}

/** A typed phrase as learned: its words, punctuation at the edges dropped. */
function tidy(words: readonly string[]): string {
  return words.join(' ').replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, '').trim()
}

interface Hunk {
  del: string[]
  ins: string[]
}

/** The replaced runs between two word lists, by their longest common subsequence. */
function hunks(a: readonly string[], b: readonly string[]): { kept: number; hunks: Hunk[] } {
  const fa = a.map(fold)
  const fb = b.map(fold)
  const n = a.length
  const m = b.length
  // lcs[i][j]: the longest common run of fa[i..] and fb[j..].
  const lcs: number[][] = Array.from({ length: n + 1 }, () => new Array<number>(m + 1).fill(0))
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      lcs[i]![j] = fa[i] === fb[j] ? lcs[i + 1]![j + 1]! + 1 : Math.max(lcs[i + 1]![j]!, lcs[i]![j + 1]!)
    }
  }
  const out: Hunk[] = []
  let cur: Hunk = { del: [], ins: [] }
  const close = () => {
    if (cur.del.length || cur.ins.length) out.push(cur)
    cur = { del: [], ins: [] }
  }
  let i = 0
  let j = 0
  while (i < n || j < m) {
    if (i < n && j < m && fa[i] === fb[j]) {
      close()
      i++
      j++
    } else if (j < m && (i === n || lcs[i]![j + 1]! >= lcs[i + 1]![j]!)) {
      cur.ins.push(b[j]!)
      j++
    } else {
      cur.del.push(a[i]!)
      i++
    }
  }
  close()
  return { kept: lcs[0]![0]!, hunks: out }
}

/**
 * The corrections in an edit: each run of one to three dictated words the
 * user replaced with one to three words of their own, as {heard, typed}.
 * Nothing when the text was rewritten rather than corrected (no dictated
 * word kept, or more replaced than kept beyond three), for words only added
 * or only deleted, and for a change of case or punctuation alone.
 */
export function correctionsIn(dictated: string, sent: string): { heard: string; typed: string }[] {
  const a = dictated.split(/\s+/).filter(Boolean)
  const b = sent.split(/\s+/).filter(Boolean)
  if (a.length === 0 || b.length === 0) return []
  const d = hunks(a, b)
  // A rewrite, not a correction: no word kept, or more replaced than kept
  // (past the few words one correction may take).
  const replaced = d.hunks.reduce((n, h) => n + h.del.length, 0)
  if (d.kept === 0 || replaced > Math.max(MAX_HUNK_WORDS, d.kept)) return []
  const out: { heard: string; typed: string }[] = []
  for (const h of d.hunks) {
    if (h.del.length === 0 || h.ins.length === 0) continue
    if (h.del.length > MAX_HUNK_WORDS || h.ins.length > MAX_HUNK_WORDS) continue
    const heard = h.del.map(fold).filter(Boolean).join(' ')
    const typed = tidy(h.ins)
    if (!heard || !typed || !/\p{L}/u.test(typed)) continue
    if (h.ins.map(fold).filter(Boolean).join(' ') === heard) continue
    out.push({ heard, typed })
  }
  return out
}

/**
 * Learns from a dictated text and what was sent after the user edited it:
 * the typed words become learned terms, and each pair a fix (counted, so a
 * second identical correction makes it apply). Returns what was learned.
 */
export function learnFromEdit(dictated: string, sent: string, now = Date.now()): { heard: string; typed: string }[] {
  const found = correctionsIn(dictated, sent)
  if (found.length === 0) return found
  const k = load()
  let terms = [...k.terms]
  let fixes = [...k.fixes]
  for (const c of found) {
    terms = [{ t: c.typed, at: now }, ...terms.filter((x) => x.t.toLowerCase() !== c.typed.toLowerCase())]
    const had = fixes.find((f) => f.heard === c.heard)
    const n = had && had.typed === c.typed ? had.n + 1 : 1
    fixes = [{ heard: c.heard, typed: c.typed, n, at: now }, ...fixes.filter((f) => f.heard !== c.heard)]
  }
  save({ terms: terms.slice(0, MAX_TERMS), fixes: fixes.slice(0, MAX_FIXES) })
  return found
}

/** The learned terms, the most recently learned first. */
export function learnedTerms(): string[] {
  return load().terms.map((x) => x.t)
}

/** How many terms are learned, for the line in the voice settings. */
export function learnedCount(): number {
  return load().terms.length
}

/** Forgets every learned term and fix. */
export function clearLearned() {
  memo = { terms: [], fixes: [] }
  try {
    storage()?.removeItem(KEY)
  } catch {
    /* nothing kept to remove */
  }
}

function escape(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/**
 * What the recogniser wrote, with every fix the user made at least
 * FIX_AFTER times applied: the wrong words, as whole words in any case,
 * replaced by what the user typed for them.
 */
export function applyLearnedFixes(text: string): string {
  if (!text) return text
  let out = text
  for (const f of load().fixes) {
    if (f.n < FIX_AFTER) continue
    const words = f.heard.split(' ').map(escape).join('[^\\p{L}\\p{N}]+')
    // Not after a letter or digit: by hand, iOS before 16.4 has no lookbehind (lib/notAfter).
    const re = new RegExp(`${words}(?![\\p{L}\\p{N}])`, 'giu')
    out = replaceNotAfter(out, re, LETTER_OR_DIGIT, () => f.typed)
  }
  return out
}

/** For tests: forget the copy read from storage. */
export function resetLearnedMemo() {
  memo = null
}
