/**
 * Whether this computer is in a Teams server, as the last `/v1/status` answer
 * the page already read said (api.status notes it). For a surface that must
 * not ask the daemon anything of its own; `undefined` until a status is read.
 */
import { useSyncExternalStore } from 'react'

let enrolled: boolean | undefined
const listeners = new Set<() => void>()

export function noteStatus<T extends { teams?: unknown }>(s: T): T {
  const next = !!s?.teams
  if (next !== enrolled) {
    enrolled = next
    for (const l of listeners) l()
  }
  return s
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => { listeners.delete(l) }
}

export function useEnrolledSeen(): boolean | undefined {
  return useSyncExternalStore(subscribe, () => enrolled)
}

/** For tests: nothing read yet. */
export function resetStatusSeen() {
  enrolled = undefined
}
