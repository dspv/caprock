/**
 * The CI run time beside a merged pull request's and a release's agent cost
 * in the right panel (owner, 2026-12-04): how long its workflow ran — the CI
 * workflow for a pull request, the release workflow for a release — from the
 * newest green run's start to its end, every run with its result and time on
 * hover. The daemon reads it from the runs list the board is already composed
 * from (internal/api/prcitime.go); nothing more is asked of GitHub. Pure.
 */
import { fmtRun } from './ci'

/** The workflow files the daemon times (internal/api/prcitime.go), as the hover names them. */
export const PR_WORKFLOW = 'ci.yml'
export const RELEASE_WORKFLOW = 'release.yml'

/** One run of a RunTime (internal/api/prcitime.go RunSpan). */
export interface RunSpan {
  id: number
  /** The run's latest attempt; above 1 it was re-run. */
  attempt?: number
  event?: string
  status: string
  conclusion?: string
  started_at?: number
  /** Its span once finished with both stamps; absent while it runs. */
  ms?: number
  url?: string
}

/** How long a workflow ran for a pull request or a release (internal/api/prcitime.go RunTime). */
export interface RunTime {
  /** The newest green run's span, its start to its end; absent when none finished green. */
  ms?: number
  /** Every run listed, newest first. */
  runs: RunSpan[]
}

const pos = (v: unknown): number | undefined => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : undefined)

/** The answer's run time as the panel reads it: an odd or absent one is none. */
export function asRunTime(v: unknown): RunTime | undefined {
  if (!v || typeof v !== 'object') return undefined
  const o = v as Partial<RunTime>
  const runs = (Array.isArray(o.runs) ? o.runs : []).filter((r): r is RunSpan => !!r && typeof r === 'object' && typeof (r as RunSpan).id === 'number')
    .map((r) => ({ id: r.id, attempt: pos(r.attempt), event: typeof r.event === 'string' ? r.event : undefined, status: typeof r.status === 'string' ? r.status : '',
      conclusion: typeof r.conclusion === 'string' && r.conclusion ? r.conclusion : undefined, started_at: pos(r.started_at), ms: pos(r.ms), url: typeof r.url === 'string' ? r.url : undefined }))
  return { ms: pos(o.ms), runs }
}

/** A run's result in a word: GitHub's conclusion once finished, else running or queued. */
function resultWord(r: RunSpan): string {
  if (r.status === 'completed') return (r.conclusion ?? 'finished').replace(/_/g, ' ')
  return r.status === 'in_progress' ? 'running' : r.status || 'not started'
}

/**
 * The time beside the cost, *12m 30s*, and its hover: what it is, then every
 * run with its result and time. Nothing without a green run that finished:
 * a run still going, or without an end, has no time, and none is made up.
 */
export function runTimeLabel(rt: RunTime | undefined, workflow: string): { text: string; title: string } | undefined {
  if (!rt?.ms) return undefined
  const lines = rt.runs.map((r) => {
    const time = r.ms ? fmtRun(r.ms) : r.status === 'completed' ? 'no end time' : 'no time yet'
    const again = r.attempt && r.attempt > 1 ? ` · re-run, attempt ${r.attempt}` : ''
    return `${resultWord(r)} · ${time}${again}`
  })
  const rerun = rt.runs.some((r) => (r.attempt ?? 0) > 1)
  return {
    text: fmtRun(rt.ms),
    title: [
      `CI time ${fmtRun(rt.ms)}: the last green ${workflow} run, from its start to its end (GitHub’s own times)`,
      `${rt.runs.length === 1 ? 'Its run' : `All ${rt.runs.length} runs, newest first`}:`,
      ...lines,
      rerun ? 'A re-run shows its latest attempt: GitHub lists the earlier attempts’ times separately, and they are not read.' : '',
    ].filter(Boolean).join('\n'),
  }
}
