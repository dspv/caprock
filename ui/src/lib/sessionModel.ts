/**
 * A running session's model and effort, changed from its chip (ADR-135).
 *
 * Claude Code reports the model with a reply and the effort with a hook, and
 * Codex writes both to its transcript, so after a switch the daemon's row
 * still names the old ones for a while. What was picked is kept here until
 * the row moves on.
 */
import { useSyncExternalStore } from 'react'
import type { SessionModel, SessionSummary } from './api'
import { modelFamily } from './claudeModels'

/** The levels a running session is switched to, lowest first: Claude Code's
 *  (internal/agents/effort.go), and Codex's without Ultra, which puts several
 *  agents to work besides (internal/agents/codexmodel.go). */
export const SESSION_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max'] as const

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

/** A model of OpenAI's own, which Codex's menu names: not one it reaches
 *  through OpenRouter (`openai/…`) or runs on this computer (`gpt-oss:20b`). */
const codexModel = (model: string | undefined) => /^(gpt|codex)-(?!oss)[\w.-]+$/.test(model ?? '')

/**
 * Whether the model can be changed from here: a live Claude Code or Codex
 * session Caprock started and holds (rule 7), on a model of the agent's own
 * maker. DeepSeek and Kimi run Claude Code on models its menu does not name.
 */
export function modelSwitchable(s: Omit<ModelRow, keyof Row> & Pick<Row, 'model'>, canControl: boolean): boolean {
  const agent = s.agent ?? 'claude'
  const named = agent === 'claude' ? modelFamily(s.model) !== '' : agent === 'codex' && codexModel(s.model)
  return canControl && named && s.status !== 'ended' && !!s.owned && !s.detached
}
