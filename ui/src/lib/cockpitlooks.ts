/**
 * How the cockpit draws its Context and Plan limits sections, per viewer:
 * *compact*, one line each high in the cockpit, or *full*, the meter and
 * the window bars with their lines. Compact until a viewer opens one
 * (owner, 2026-10-14, translated: "make it compact or like now; plan and
 * limits too, two versions"). Since 2026-12-01 Plan limits has one look,
 * a thin row per subscription (components/PlanLimitRows.tsx); its `limits`
 * key is still read and kept, so a stored choice parses, and switches nothing.
 * Since 2026-12-02 Plan limits folds on its own `plan` key, open by default
 * (a new key, so the `limits: compact` every viewer has stored does not fold
 * it).
 *
 * Every other section folds the same way, on the same chevron: *compact*
 * is its heading alone with the one line of figures it carries at its
 * right, *full* the whole section. Full until a viewer folds one (owner,
 * 2026-10-14, translated: "Subagents and Recent tools should be collapsible
 * like Context, Plan, Spend", then "every section, the CI and Processes
 * too").
 */
import { useSyncExternalStore } from 'react'

export type Look = 'compact' | 'full'

export interface CockpitLooks {
  context: Look
  limits: Look
  /** Plan limits folded (compact) or open (full); open until a viewer folds it (owner, 2026-12-02). */
  plan: Look
  tools: Look
  now: Look
  tasks: Look
  changes: Look
  ci: Look
  release: Look
  processes: Look
}

export const DEFAULT_LOOKS: CockpitLooks = {
  context: 'compact', limits: 'compact', plan: 'full', tools: 'full',
  now: 'full', tasks: 'full', changes: 'full', ci: 'full', release: 'full', processes: 'full',
}

export const LOOKS_KEY = 'caprock.app.cockpit-looks'

/** Whatever was stored, made valid field by field. */
export function normalizeLooks(raw: unknown): CockpitLooks {
  const v = (raw && typeof raw === 'object' && !Array.isArray(raw) ? raw : {}) as Record<string, unknown>
  const look = (x: unknown, d: Look): Look => (x === 'compact' || x === 'full' ? x : d)
  const out = { ...DEFAULT_LOOKS }
  for (const k of Object.keys(DEFAULT_LOOKS) as (keyof CockpitLooks)[]) out[k] = look(v[k], DEFAULT_LOOKS[k])
  return out
}

let current: CockpitLooks | undefined
const listeners = new Set<() => void>()

export function getLooks(): CockpitLooks {
  if (current) return current
  try {
    const s = localStorage.getItem(LOOKS_KEY)
    current = normalizeLooks(s ? JSON.parse(s) : undefined)
  } catch {
    current = DEFAULT_LOOKS
  }
  return current
}

export function setLook(section: keyof CockpitLooks, look: Look): void {
  setLooks({ ...getLooks(), [section]: look })
}

/** Stores every look at once (a session's own layout made the default: lib/inspectorlayout). */
export function setLooks(looks: CockpitLooks): void {
  current = normalizeLooks(looks)
  try {
    localStorage.setItem(LOOKS_KEY, JSON.stringify(current))
  } catch {
    // Private storage: the choice holds until the window closes.
  }
  for (const fn of listeners) fn()
}

/** For tests: forget what was read, so the next read is from storage. */
export function resetLooksForTest(): void {
  current = undefined
}

export function subscribeLooks(fn: () => void): () => void {
  listeners.add(fn)
  return () => { listeners.delete(fn) }
}

export function useLooks(): CockpitLooks {
  return useSyncExternalStore(
    subscribeLooks,
    getLooks,
    getLooks,
  )
}
