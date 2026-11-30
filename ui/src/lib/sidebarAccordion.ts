/**
 * The sidebar 2nd Brain card's fold, kept in this browser as the sidebar
 * keeps its other folds; read from storage on every look, so a change in
 * another window or a test's setup is seen as it is.
 *
 * It was an accordion with a private module's row below it (ADR-076,
 * amended 2026-10-22) until 2026-11-30, when the modules left the list for
 * square buttons beside Settings (components/ModuleButtons.tsx) and had
 * nothing left to unfold.
 */
import { useSyncExternalStore } from 'react'

/** Second Brain's fold: 'open', 'closed', or unset (folded by default). */
export const BRAIN_FOLD_KEY = 'caprock.app.brain-fold'

const listeners = new Set<() => void>()

function read(key: string): string | null {
  try { return localStorage.getItem(key) } catch { return null }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  } catch { /* a private window: not kept */ }
}

function subscribe(l: () => void): () => void {
  listeners.add(l)
  window.addEventListener('storage', l)
  return () => {
    listeners.delete(l)
    window.removeEventListener('storage', l)
  }
}

function changed(): void {
  for (const l of listeners) l()
}

function brainFold(): 'open' | 'closed' | null {
  const v = read(BRAIN_FOLD_KEY)
  return v === 'open' || v === 'closed' ? v : null
}

/** Second Brain's fold as this browser keeps it. */
export function useBrainFold(): 'open' | 'closed' | null {
  return useSyncExternalStore(subscribe, brainFold, brainFold)
}

/** Unfolds or folds Second Brain. */
export function setBrainFold(open: boolean): void {
  write(BRAIN_FOLD_KEY, open ? 'open' : 'closed')
  changed()
}
