/**
 * How many messages wait in each session's queue (ADR-053), for the queued
 * mark on its sidebar row and its tab (components/QueuedMark; owner,
 * 2026-12-02: a Fix CI queued for a busy session showed nowhere but the CI
 * row). Kept from the live socket's `queue` frames, which the daemon sends
 * after every change, and from the answers of the app's own sends and reads
 * (lib/appSend, lib/usePRForce, lib/mainfix) — a stubbed or slow socket
 * still shows the message the app just queued. Nothing is asked for it.
 */
import { useSyncExternalStore } from 'react'
import type { QueueView } from './api'
import { live } from './live'

const counts = new Map<string, number>()
const listeners = new Set<() => void>()
let unsubscribe: (() => void) | undefined

/** Takes a queue as an answer or a frame carried it. */
export function noteQueue(v: QueueView | undefined | null): void {
  if (!v?.session_id) return
  const n = (v.messages ?? []).length
  if ((counts.get(v.session_id) ?? 0) === n) return
  if (n > 0) counts.set(v.session_id, n)
  else counts.delete(v.session_id)
  for (const fn of listeners) fn()
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn)
  unsubscribe ??= live.onFrame((f) => { if (f.type === 'queue') noteQueue(f.data) })
  return () => { listeners.delete(fn) }
}

/** How many messages wait in the session's queue: 0 when none, or unknown. */
export function useQueuedCount(sessionId: string | undefined): number {
  return useSyncExternalStore(subscribe, () => (sessionId ? counts.get(sessionId) ?? 0 : 0))
}

/** The mark's words on hover and to a screen reader. */
export function queuedTitle(n: number): string {
  return n === 1
    ? '1 message waits in this session’s queue: it goes in when the current turn ends'
    : `${n} messages wait in this session’s queue: they go in when the current turn ends`
}

/** Forgets every count (tests). */
export function forgetQueuedMarks(): void {
  counts.clear()
  for (const fn of listeners) fn()
}
