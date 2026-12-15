/**
 * *Setting up <name>* on a computer's page: the setup a join key's plan runs
 * there (ADR-108 amended 2026-12-10, issue #1095 variant A, "one command does
 * everything"). This computer's daemon drives it — tools for that user only,
 * the Git and GitHub sign-ins, the bypass warning when ticked, the clones —
 * and this list shows each step as it stands (`GET /v1/machines/<id>/join-setup`),
 * read every 2 s until every step is over, the same steps `caprock join`
 * prints on the new computer. Nothing here runs anything: closing the page
 * stops nothing. A computer that joined without a plan shows nothing.
 */
import { useEffect, useState } from 'react'
import { joinApi, type JoinStep } from '@/lib/machines'
import { useApi } from '@/lib/useApi'

/** How often the list is read while the setup runs. */
export const JOIN_SETUP_POLL_MS = 2000
/** And while there is none. */
export const JOIN_SETUP_IDLE_MS = 30_000

const MARK: Record<JoinStep['state'], { sign: string; tone: string; word: string }> = {
  pending: { sign: '○', tone: 'text-fg-faint', word: 'waiting' },
  running: { sign: '◐', tone: 'text-accent', word: 'running' },
  ok: { sign: '✓', tone: 'text-ok', word: 'done' },
  failed: { sign: '✗', tone: 'text-danger', word: 'failed' },
  skipped: { sign: '–', tone: 'text-fg-muted', word: 'skipped' },
}

/** The setup's line: how many are over, of how many, and how many failed. */
export function joinSetupLine(steps: readonly JoinStep[], done: boolean): string {
  const over = steps.filter((s) => s.state === 'ok' || s.state === 'failed' || s.state === 'skipped').length
  const failed = steps.filter((s) => s.state === 'failed').length
  if (done) return failed ? `Set up from the key: ${failed} of ${steps.length} need you.` : `Set up from the key: all ${steps.length} done.`
  const now = steps.find((s) => s.state === 'running')
  return `${over} of ${steps.length} done${now ? ` · ${now.label}…` : ''}`
}

/**
 * The setup's progress, or nothing; `onRunning` says whether it still runs,
 * so the page's own checklist does not start the same steps beside it.
 */
export function JoinSetup({ id, name, onRunning }: { id: string; name: string; onRunning?: (running: boolean) => void }) {
  const [done, setDone] = useState(false)
  const [none, setNone] = useState(false)
  // None there (joined without a plan, or long ago): looked at again now and
  // then, in case a key's setup starts while the page is open.
  const read = useApi(() => joinApi.setup(id), [id], { live: false, intervalMs: done ? 0 : none ? JOIN_SETUP_IDLE_MS : JOIN_SETUP_POLL_MS })
  const p = read.data
  useEffect(() => { setNone(read.loadedAt > 0 && p === null) }, [read.loadedAt, p])
  const running = !!p && Array.isArray(p.steps) && !p.done
  useEffect(() => { if (p?.done) setDone(true) }, [p?.done])
  // Said once the first read answered (or failed): before it, the page that
  // just joined keeps its checklist paused, so the checklist's own read
  // answering first cannot start a step the daemon is about to drive.
  const answered = read.loadedAt > 0 || !!read.error
  useEffect(() => { if (answered) onRunning?.(running) }, [answered, running, onRunning])
  if (!p || !Array.isArray(p.steps) || p.steps.length === 0) return null
  return (
    <section aria-label={`Setting up ${name}`} data-join-setup={p.done ? 'done' : 'running'} className="grid min-w-0 gap-2 rounded-[10px] border border-border bg-panel px-5 py-3.5 text-[13.5px]">
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
        <b className="font-semibold text-fg">{p.done ? `${name} is set up` : `Setting up ${name}`}</b>
        <span className="text-[12.5px] text-fg-muted" data-join-setup-line>{joinSetupLine(p.steps, p.done)}</span>
      </div>
      {!p.done && (
        <span className="text-[12.5px] text-fg-muted">As you ticked when making the key. This computer runs it there; closing this page stops nothing.</span>
      )}
      <JoinStepList steps={p.steps} />
    </section>
  )
}

/** A plan's steps, each with its mark and word: here, and on the computer being set up. */
export function JoinStepList({ steps }: { steps: readonly JoinStep[] }) {
  return (
    <ol className="grid min-w-0 gap-1">
      {steps.map((s) => {
        const m = MARK[s.state] ?? MARK.pending
        return (
          <li key={s.id} className="flex min-w-0 items-baseline gap-2" data-join-step={s.id} data-state={s.state}>
            <span aria-hidden className={`w-4 shrink-0 text-center ${m.tone}`}>{m.sign}</span>
            <span className="shrink-0 text-fg">{s.label}</span>
            <span className="sr-only">{m.word}</span>
            {s.detail && <span className={`min-w-0 truncate text-[12.5px] ${s.state === 'failed' ? 'text-danger' : 'text-fg-muted'}`} title={s.detail}>{s.detail}</span>}
          </li>
        )
      })}
    </ol>
  )
}
