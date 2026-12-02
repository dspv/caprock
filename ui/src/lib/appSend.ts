/**
 * A message the app sends into a session on the person's click from
 * elsewhere than that session's own chat field — Fix CI and Resolve
 * conflict in the right panel's CI block (owner, 2026-12-01, translated: "I
 * don't see this message in the chat, but I do see Fix CI's; it should show
 * up so a person understands where it was sent from"). It goes the chat
 * field's own way (`POST /v1/agents/{id}/queue`), and the session's chat,
 * when drawn, shows it at once as its outgoing bubble — *Sending…*, *Sent*,
 * *Queued* — then as the real message, each with where it came from
 * (*from CI · Resolve conflict on #1201*).
 *
 * The origin is kept here, in this window, by session and words: the daemon
 * records no origin for a typed message (03-contracts § Queued messages is
 * unchanged), so a page loaded again shows the message without it.
 */
import { api, type QueueSendResult } from './api'
import { sameText } from './outgoing'
import { noteQueue } from './queuedMarks'

export type AppSendEvent =
  | { id: number; phase: 'sending'; text: string; origin: string }
  | { id: number; phase: 'done'; result: QueueSendResult }
  | { id: number; phase: 'failed'; error: unknown }

type Listener = (e: AppSendEvent) => void

const listeners = new Map<string, Set<Listener>>()
const origins = new Map<string, string>()
const ORIGINS_MAX = 200
let seq = 0

const originKey = (sessionId: string, text: string) => `${sessionId}\0${sameText(text)}`

/** Where a message to a session came from, when the app sent it in this window: "from CI · Fix CI on #1203". */
export function originOf(sessionId: string, text: string): string | undefined {
  if (origins.size === 0) return undefined
  return origins.get(originKey(sessionId, text))
}

/** Tells sends to sessionId to fn; returns the unsubscribe. */
export function onAppSend(sessionId: string, fn: Listener): () => void {
  let set = listeners.get(sessionId)
  if (!set) { set = new Set(); listeners.set(sessionId, set) }
  set.add(fn)
  return () => { set!.delete(fn); if (set!.size === 0) listeners.delete(sessionId) }
}

function tell(sessionId: string, e: AppSendEvent) {
  for (const fn of listeners.get(sessionId) ?? []) fn(e)
}

/**
 * Sends text to a session as its chat field would, labelled with its
 * origin; the session's chat, when drawn, shows the bubble at once. The
 * queue's answer is returned; a refusal is thrown, after the chat was told.
 */
export async function sendFromApp(sessionId: string, text: string, origin: string): Promise<QueueSendResult> {
  const id = ++seq
  if (origins.size >= ORIGINS_MAX) origins.delete(origins.keys().next().value!)
  origins.set(originKey(sessionId, text), origin)
  tell(sessionId, { id, phase: 'sending', text, origin })
  try {
    const result = await api.queueSend(sessionId, text)
    // The session's queued mark (sidebar row, tab) at once, frame or not.
    noteQueue(result.queue)
    tell(sessionId, { id, phase: 'done', result })
    return result
  } catch (error) {
    tell(sessionId, { id, phase: 'failed', error })
    throw error
  }
}

/** Forgets every origin (tests). */
export function forgetAppSends(): void { origins.clear(); listeners.clear(); seq = 0 }
