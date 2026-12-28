/**
 * A running session's model and effort, changed from its chip (ADR-135).
 *
 * Claude Code reports the model with a reply and the effort with a hook, so
 * after a switch the daemon's row still names the old ones until the next
 * turn. What was picked is kept here until the row moves on.
 */
import { useSyncExternalStore } from 'react'
import type { SessionModel, SessionSummary } from './api'
import { modelFamily } from './claudeModels'

/** Claude Code's levels, lowest first (internal/agents/effort.go). */
export const CLAUDE_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max'] as const

type Row = Pick<SessionSummary, 'session_id' | 'model' | 'model_display' | 'effort'>

/** What the chip needs of a session: a terminal's pane passes these alone, so it is not drawn again with every row. */
export type ModelRow = Row & Pick<SessionSummary, 'status' | 'owned' | 'detached'> & { agent?: string }

interface Picked { model: string; effort?: string; before: string }

let picks: ReadonlyMap<string, Picked> = new Map()
const subs = new Set<() => void>()

/** The row's own words: a change in them is a newer report than the pick. */
const reported = (s: Row) => `${s.model ?? ''}|${s.effort ?? ''}`

export function notePick(s: Row, now: SessionModel) {
  const next = new Map(picks)
  next.set(s.session_id, { model: now.model, effort: now.effort, before: reported(s) })
  picks = next
  subs.forEach((f) => f())
}

/** What the chip names: the pick while the row is as it was, else the row. */
export function useShownModel(s: Row): { model: string; effort?: string } {
  const all = useSyncExternalStore((f) => { subs.add(f); return () => { subs.delete(f) } }, () => picks, () => picks)
  const p = all.get(s.session_id)
  if (p && p.before === reported(s)) return { model: p.model, effort: p.effort }
  return { model: s.model_display || s.model || '', effort: s.effort }
}

/**
 * Whether the model can be changed from here: a live Claude Code session
 * Caprock started and holds (rule 7), on a Claude model — DeepSeek and Kimi
 * run Claude Code on models its menu does not name.
 */
export function modelSwitchable(s: Omit<ModelRow, keyof Row> & Pick<Row, 'model'>, canControl: boolean): boolean {
  return canControl && (s.agent ?? 'claude') === 'claude' && s.status !== 'ended' && !!s.owned && !s.detached && modelFamily(s.model) !== ''
}
