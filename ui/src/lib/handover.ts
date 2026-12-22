/**
 * Hand-overs on the phone (ADR-127): the key that approves them there and the
 * text it signs.
 *
 * The key is an Ed25519 pair made here, on the phone, the first time the
 * owner presses Approve, and kept in this phone's own storage. Its public
 * half is sent with that first approval and pinned by the daemon; the
 * private half never leaves the phone — not to the computer, not to the
 * relay. So nothing on the computer (its files, its loopback API, an agent
 * running there as the same user) can make this phone's approval: only this
 * phone, signing exactly the hand-over it shows. (The computer's own
 * dashboard approves with one click since 2026-12-08, an accepted risk named
 * in ADR-127's amendment; it signs nothing.) The text is built from the
 * fields on the card, the task hashed here, and must match
 * internal/handover.Message byte for byte (the known-answer vector in
 * handover.test.ts and handover_test.go holds both to it).
 */
import { ed25519 } from '@noble/curves/ed25519.js'
import { sha256 } from '@noble/hashes/sha2.js'
import type { Handover, HandoverAlways, HandoverApproveBody } from './api'
import { keys, type KeyLike } from './appkeys'
import { isMacPlatform } from './appmode'

/**
 * The hand-over card's keys (components/HandOverAsks), written the macOS
 * way (owner, 2026-12-10, translated: "concrete buttons and key
 * shortcuts"): ⌘↩ approves, ⇧⌘↩ approves and always allows the pair, ⌘.
 * declines, as ⌘. cancels in a Mac dialog. The card never takes focus, so
 * these are read on window while it shows. Off macOS each takes Alt too
 * (`handoverKeyLabel`): Ctrl+Enter alone is a new line in the terminal and
 * in Claude Code's prompt, and Ctrl+Shift+Enter a sheet's or a commit box's
 * own key, so they are Ctrl+Alt+Enter, Ctrl+Alt+Shift+Enter and Ctrl+Alt+.
 * — bound by no shell, readline, PSReadLine, Windows Terminal or GNOME
 * default, and no app chord (matchAppShortcut answers null to all six).
 */
export const HANDOVER_APPROVE_KEY = '⌘↩'
export const HANDOVER_ALWAYS_KEY = '⇧⌘↩'
export const HANDOVER_DECLINE_KEY = '⌘.'

/** A hand-over key as this OS spells it: the Mac's as written, Alt added elsewhere, through `keys()`. */
export function handoverKeyLabel(mac: string, isMac = isMacPlatform()): string {
  return keys(isMac ? mac : `⌥${mac}`, isMac)
}

/** Which of the card's buttons a key press is, or null when it is none of them. */
export function handoverKey(e: KeyLike, isMac: boolean): 'approve' | 'always' | 'decline' | null {
  const held = isMac ? e.metaKey && !e.ctrlKey && !e.altKey : e.ctrlKey && e.altKey && !e.metaKey
  if (!held) return null
  if (e.key === 'Enter') return e.shiftKey ? 'always' : 'approve'
  if ((e.code === 'Period' || e.key === '.') && !e.shiftKey) return 'decline'
  return null
}

/**
 * The first line the daemon types before an approved hand-over's task
 * (internal/daemon/handovers.go `assignmentText`): "Assignment from me (the
 * user), <how>: hand-over N, passed on by session "<name>" (<id>). Caprock's
 * verify_assignment tool confirms it by that number." then a blank line and
 * the task. It is for the receiving agent; a queued bubble shows a small
 * label instead (`Hand-over N · from <name>`) and the task as its body.
 * Display only: what is typed in stays the whole text.
 */
const ASSIGNMENT = /^Assignment from me \(the user\), [^\n]*?: hand-over (\d+), passed on by session "((?:[^"\\\n]|\\.)*)" \([^)\n]*\)\. Caprock's verify_assignment tool confirms it by that number\.\n\n/

export interface Assignment {
  id: number
  /** The asking session's name, as the daemon wrote it. */
  from: string
  /** The task, without the first line. */
  body: string
  /** The first line itself, for a tooltip. */
  preamble: string
}

/** The hand-over a queued message carries, or null when it is not one. */
export function assignmentOf(text: string): Assignment | null {
  const m = ASSIGNMENT.exec(text)
  if (!m) return null
  let from = m[2]!
  // Go's %q: the usual escapes read as JSON does; anything else stays as written.
  try { from = JSON.parse(`"${from}"`) as string } catch { /* keep it raw */ }
  return { id: Number(m[1]), from, body: text.slice(m[0].length), preamble: m[0].trimEnd() }
}

/** The label a queued hand-over shows in place of its first line. */
export function assignmentLabel(a: Pick<Assignment, 'id' | 'from'>): string {
  return a.from ? `Hand-over ${a.id} · from ${a.from}` : `Hand-over ${a.id}`
}

export const HANDOVER_CONTEXT = 'caprock-handover-approve-v1'
/** The one trust an approval may grant: the same two sessions, for an hour. */
export const TRUST_MINUTES = 60

const KEY_STORE = 'caprock.handover.key'

function hex(b: Uint8Array): string {
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
}

export function b64url(b: Uint8Array): string {
  let s = ''
  for (const x of b) s += String.fromCharCode(x)
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

function fromB64url(s: string): Uint8Array {
  const t = s.replace(/-/g, '+').replace(/_/g, '/')
  const bin = atob(t + '='.repeat((4 - (t.length % 4)) % 4))
  return Uint8Array.from(bin, (c) => c.charCodeAt(0))
}

/** The hex SHA-256 of a task's UTF-8 bytes. */
export function taskHash(task: string): string {
  return hex(sha256(new TextEncoder().encode(task)))
}

/**
 * What an approval signs: internal/handover.MessageAlways. A standing rule
 * adds a last line `always=<pair|repository>`; no rule adds none, so the
 * text is what it was before rules existed.
 */
export function approvalMessage(h: Pick<Handover, 'id' | 'from' | 'to' | 'task'>, trustMinutes: number, always: HandoverAlways = ''): string {
  const oneLine = (s: string) => s.replace(/[\r\n]/g, ' ')
  const lines = [
    HANDOVER_CONTEXT,
    `id=${h.id}`,
    `from=${oneLine(h.from)}`,
    `to=${oneLine(h.to)}`,
    `task_sha256=${taskHash(h.task)}`,
    `trust_minutes=${trustMinutes}`,
  ]
  if (always) lines.push(`always=${always}`)
  return lines.join('\n')
}

/** This phone's secret key, made and kept on first use; null where storage is refused. */
export function phoneKey(): Uint8Array | null {
  try {
    const kept = localStorage.getItem(KEY_STORE)
    if (kept) {
      const k = fromB64url(kept)
      if (k.length === 32) return k
    }
    const k = ed25519.utils.randomSecretKey()
    localStorage.setItem(KEY_STORE, b64url(k))
    // Read back: a private window may accept the write and keep nothing.
    return localStorage.getItem(KEY_STORE) === b64url(k) ? k : null
  } catch {
    return null
  }
}

/** The approval body for a hand-over as shown, signed with key, with the rule it sets if any. */
export function signApproval(
  h: Pick<Handover, 'id' | 'from' | 'to' | 'task'>,
  key: Uint8Array,
  trustMinutes = 0,
  always: HandoverAlways = '',
): HandoverApproveBody & { public_key: string; signature: string } {
  const msg = new TextEncoder().encode(approvalMessage(h, trustMinutes, always))
  const body: HandoverApproveBody & { public_key: string; signature: string } = {
    public_key: b64url(ed25519.getPublicKey(key)), signature: b64url(ed25519.sign(msg, key)), trust_minutes: trustMinutes,
  }
  if (always) body.always = always
  return body
}

/** The headline's limit: two lines of the card's 16px text. */
export const HEADLINE_MAX = 140

/**
 * What the card leads with: the task's first sentence (its first line when
 * that comes sooner), cut at a word with an ellipsis past HEADLINE_MAX. An
 * agent writes a task of one to two thousand characters, ids and paths in
 * it (the owner's, 2026-12-22, translated: "it should read EASILY, clearly
 * and briefly"), and hand_over asks it to open with one plain sentence of
 * what to do — so that sentence is the card, the rest is under *Full text*.
 * `more` says whether anything is left after it.
 */
export function taskHeadline(task: string): { head: string; more: boolean } {
  const t = task.trim()
  const line = (t.split(/\n/, 1)[0] ?? '').trim()
  const m = /^.+?[.!?…](?=\s|$)/u.exec(line)
  let head = (m ? m[0] : line).trim()
  if (head.length > HEADLINE_MAX) {
    const cut = head.slice(0, HEADLINE_MAX)
    const sp = cut.lastIndexOf(' ')
    head = `${(sp > HEADLINE_MAX / 2 ? cut.slice(0, sp) : cut).replace(/[\s,;:—-]+$/u, '')}…`
  }
  return { head, more: head.replace(/…$/, '').length < t.length }
}
