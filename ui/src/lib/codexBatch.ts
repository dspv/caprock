/**
 * A Claude Code session driving `codex exec` workers, drawn in Now's
 * subagent tree (ADR-121; .ai/04-ui.md § Inspector; owner, 2026-12-01,
 * translated: "I want to see a Claude session driving many Codex workers, in
 * the same place as the subagents"). The daemon links each run to its parent
 * and batches them (`/codex-runs`); this file places the batches in the tree,
 * estimates when a batch finishes, and lays its runs out as squares or as
 * worker lanes. Pure, so it is tested without a DOM; the view (*Squares ·
 * Lanes*) is kept per viewer.
 */
import { useSyncExternalStore } from 'react'
import type { CodexBatch, CodexRun, CodexRunState } from './api'
import { fmtTokensShort, fmtUSD } from './format'
import { dateWords } from './dateformat'

/** Each state's fill, in the theme's own colours: done green, running amber, retried purple, failed red. */
export const RUN_FILL: Record<CodexRunState, string> = {
  done: 'bg-ok',
  running: 'bg-warn',
  retried: 'bg-merged',
  failed: 'bg-danger',
}

/** What a state is called in a run's detail and in a square's name. */
export const RUN_WORD: Record<CodexRunState, string> = {
  done: 'done',
  running: 'running',
  retried: 'failed, run again',
  failed: 'failed',
}

/**
 * The batches by the subagent that started them, for those the tree lists;
 * the rest — the main thread's, and those of a subagent the tree no longer
 * shows — hang at the tree's root.
 */
export function placeBatches(batches: readonly CodexBatch[], listed: ReadonlySet<string>): { byAgent: Map<string, CodexBatch[]>; root: CodexBatch[] } {
  const byAgent = new Map<string, CodexBatch[]>()
  const root: CodexBatch[] = []
  for (const b of batches) {
    if (b.agent_id && listed.has(b.agent_id)) {
      const list = byAgent.get(b.agent_id) ?? []
      list.push(b)
      byAgent.set(b.agent_id, list)
    } else {
      root.push(b)
    }
  }
  return { byAgent, root }
}

/** A run's duration so far (ms): to its end, or to now while it runs. */
export function runMs(r: CodexRun, now: number): number {
  return Math.max(0, (r.ended_at ?? now) - r.started_at)
}

/**
 * When the runs at work should be done (unix ms), an estimate: each running
 * run's start plus the batch's average finished run, the latest of them, never
 * before now. Only from three finished runs on, and only while some run;
 * runs not yet started are not knowable, so they are not in it.
 */
export function batchEta(b: CodexBatch, now: number): number | undefined {
  const done = b.runs.filter((r) => r.state === 'done' && r.ended_at !== undefined)
  const running = b.runs.filter((r) => r.state === 'running')
  if (done.length < 3 || running.length === 0) return undefined
  const avg = done.reduce((s, r) => s + runMs(r, now), 0) / done.length
  return Math.max(now, ...running.map((r) => r.started_at + avg))
}

/** A moment as the clock shows it: 10:37. */
export function clock(ms: number): string {
  return dateWords(new Date(ms), 'en-GB', { hour: '2-digit', minute: '2-digit' })
}

/** The batch's row title: *× 43 · 4 in parallel*. */
export function batchTitle(b: CodexBatch): string {
  return `× ${b.count}${b.parallel > 1 ? ` · ${b.parallel} in parallel` : ''}`
}

/** The batch's progress on its row: *12/43*, *43/43 ✓* when every run is done. */
export function batchProgress(b: CodexBatch): string {
  const finished = b.done + b.retried
  return b.running === 0 && b.failed === 0 && finished === b.count ? `${b.count}/${b.count} ✓` : `${b.done}/${b.count}`
}

/** The line under the runs: tokens, cost, how many run now, retries and failures. */
export function batchTotals(b: CodexBatch): string {
  return [
    `${fmtTokensShort(b.tokens)} tokens`,
    b.cost_usd !== undefined ? fmtUSD(b.cost_usd) : '',
    b.running > 0 ? `${b.running} running` : '',
    `${b.retried} ${b.retried === 1 ? 'retry' : 'retries'}`,
    b.failed > 0 ? `${b.failed} failed` : '',
  ].filter(Boolean).join(' · ')
}

/** One run's block on its lane, in percent of the batch's span. */
export interface LaneBlock {
  run: CodexRun
  left: number
  width: number
}

/**
 * The runs as worker lanes over the batch's span — its start to its end, or
 * to now while it runs — in percent, so the lanes fit whatever width the
 * inspector has. A block is at least 1% wide, so a short run can still be
 * clicked.
 */
export function laneBlocks(b: CodexBatch, now: number): { lanes: LaneBlock[][]; from: number; to: number } {
  const from = b.started_at
  const to = Math.max(b.ended_at ?? now, from + 1)
  const span = to - from
  const count = Math.max(b.parallel, ...b.runs.map((r) => r.lane + 1), 0)
  const lanes: LaneBlock[][] = Array.from({ length: count }, () => [])
  for (const r of b.runs) {
    const left = ((r.started_at - from) / span) * 100
    const width = Math.max(1, (((r.ended_at ?? now) - r.started_at) / span) * 100)
    lanes[r.lane]?.push({ run: r, left: Math.max(0, Math.min(99, left)), width: Math.min(width, 100 - Math.max(0, Math.min(99, left))) })
  }
  return { lanes, from, to }
}

/** How a batch's runs are drawn: a square each, or one lane per worker over time. */
export type CodexView = 'squares' | 'lanes'

export const CODEX_VIEW_KEY = 'caprock.app.codex-view'

let current: CodexView | undefined
const listeners = new Set<() => void>()

export function getCodexView(): CodexView {
  if (current) return current
  try {
    const s = localStorage.getItem(CODEX_VIEW_KEY)
    current = s === 'lanes' || s === 'squares' ? s : 'squares'
  } catch {
    current = 'squares'
  }
  return current
}

export function setCodexView(v: CodexView): void {
  current = v
  try {
    localStorage.setItem(CODEX_VIEW_KEY, v)
  } catch {
    // Private storage: the choice holds until the window closes.
  }
  for (const fn of listeners) fn()
}

/** For tests: forget what was read, so the next read is from storage. */
export function resetCodexViewForTest(): void {
  current = undefined
}

export function useCodexView(): CodexView {
  return useSyncExternalStore(
    (fn) => { listeners.add(fn); return () => { listeners.delete(fn) } },
    getCodexView,
    getCodexView,
  )
}
