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
