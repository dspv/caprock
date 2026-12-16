/**
 * *Setting up <name>* on a computer's page: the setup a join key's plan runs
 * there (ADR-108 amended 2026-12-10, issue #1095 variant A, "one command does
 * everything"). This computer's daemon drives it — tools for that user only,
 * the Git and GitHub sign-ins, the bypass warning when ticked, the clones —
 * and this list shows each step as it stands (`GET /v1/machines/<id>/join-setup`),
 * read every 2 s until every step is over, the same steps `caprock join`
 * prints on the new computer. Nothing here runs anything: closing the page
 * stops nothing. A computer that joined without a plan shows nothing.
 *
 * A brand-new Mac is the usual start (the owner's M5, 2026-12-17): a step
 * whose need is not there yet — Git's name before Git, the GitHub sign-in
 * before its CLI, the CLIs before Homebrew — waits, grey, and runs by itself
 * once it is there. The person's own steps (Apple's Command Line Tools
 * window, Homebrew) are numbered at the top; on a computer's page the
 * checklist below says them (`needsHere` off), so they are said once.
 */
import { useEffect, useState } from 'react'
import { joinApi, type JoinProgress, type JoinStep } from '@/lib/machines'
import { useApi } from '@/lib/useApi'
import { needThere, plainLine, waitsText } from '@/lib/setupstatus'
import { AlertIcon, CheckIcon, RunningIcon, TodoIcon, WaitIcon } from './AppIcons'
import { NeedThereRow } from './RemoteSetup'

/** How often the list is read while the setup runs. */
export const JOIN_SETUP_POLL_MS = 2000
/** And while there is none. */
export const JOIN_SETUP_IDLE_MS = 30_000

/** The steps that count: skipped ones (not ticked, nothing to bring) are not progress. */
export function joinCounted(steps: readonly JoinStep[]): { done: number; total: number } {
  const counted = steps.filter((s) => s.state !== 'skipped')
  return { done: counted.filter((s) => s.state === 'ok').length, total: counted.length }
}

/** What still needs the person: their own steps there, and each step that failed for its own reason. */
export function joinAsks(p: Pick<JoinProgress, 'steps' | 'needs'>): number {
  return (p.needs?.length ?? 0) + p.steps.filter((s) => s.state === 'failed').length
}

/**
 * The setup's title and line. Never "is set up" while a step waits or
 * failed: "<name> is almost ready · 2 things need you".
 */
export function joinSetupLine(p: Pick<JoinProgress, 'steps' | 'done' | 'needs'>, name: string): { title: string; line: string } {
  const { done, total } = joinCounted(p.steps)
  const asks = joinAsks(p)
  const left = total - done
  const things = `${asks} thing${asks === 1 ? '' : 's'} need${asks === 1 ? 's' : ''} you`
  if (p.done && left === 0) return { title: `${name} is set up`, line: `${done} of ${total} done` }
  if (p.done) return { title: `${name} is almost ready`, line: asks ? things : `${done} of ${total} done` }
  const now = p.steps.find((s) => s.state === 'running')
  return { title: `Setting up ${name}`, line: `${done} of ${total}${now ? ` · ${now.label}…` : asks ? ` · ${things}` : ''}` }
}

/** The plan's keys on the page's own checklist, for steps not over yet: the page leaves them to the setup. */
export function heldKeys(steps: readonly JoinStep[]): string[] {
  const out: string[] = []
  for (const s of steps) {
    if (s.state === 'ok' || s.state === 'failed' || s.state === 'skipped') continue
    if (s.kind === 'tool') out.push(s.id.slice('tool:'.length))
    else if (s.id === 'sign_in:git') out.push('git_identity')
    else if (s.id === 'sign_in:github') out.push('gh_auth')
    else if (s.id.startsWith('sign_in:gitlab')) out.push('glab_auth')
    else if (s.id === 'sign_in:ssh_key') out.push('ssh_key')
    else if (s.kind === 'bypass') out.push('bypass')
  }
  return out
}

/**
 * The setup's progress, or nothing; `onRunning` says whether it still runs
 * (not when it only waits for the person there), so the page's own checklist
 * does not start the same steps beside it; `onHeld` names the plan's steps
 * not over yet, which the checklist leaves to it.
 */
export function JoinSetup({ id, name, onRunning, onHeld, needsHere = true }: { id: string; name: string; onRunning?: (running: boolean) => void; onHeld?: (keys: string[]) => void; needsHere?: boolean }) {
  const [done, setDone] = useState(false)
  const [none, setNone] = useState(false)
  // None there (joined without a plan, or long ago): looked at again now and
  // then, in case a key's setup starts while the page is open.
  const read = useApi(() => joinApi.setup(id), [id], { live: false, intervalMs: done ? 0 : none ? JOIN_SETUP_IDLE_MS : JOIN_SETUP_POLL_MS })
  const p = read.data
  useEffect(() => { setNone(read.loadedAt > 0 && p === null) }, [read.loadedAt, p])
  const running = !!p && Array.isArray(p.steps) && !p.done && !p.waiting
  useEffect(() => { if (p?.done) setDone(true) }, [p?.done])
  // Said once the first read answered (or failed): before it, the page that
  // just joined keeps its checklist paused, so the checklist's own read
  // answering first cannot start a step the daemon is about to drive.
  const answered = read.loadedAt > 0 || !!read.error
  useEffect(() => { if (answered) onRunning?.(running) }, [answered, running, onRunning])
  const held = p && Array.isArray(p.steps) && !p.done ? heldKeys(p.steps).join(',') : ''
  useEffect(() => { onHeld?.(held ? held.split(',') : []) }, [held, onHeld])
  if (!p || !Array.isArray(p.steps) || p.steps.length === 0) return null
  const { done: n, total } = joinCounted(p.steps)
  const pct = total ? Math.round((n / total) * 100) : 0
  const head = joinSetupLine(p, name)
  const needs = needsHere ? (p.needs ?? []).filter((x): x is 'command_line_tools' | 'homebrew' => x === 'command_line_tools' || x === 'homebrew') : []
  // Over, with steps left: never a frozen list with nothing to do (the
  // owner's M5 showed Git failed long after its Command Line Tools were in,
  // 2026-12-17). On a computer's page the live checklist below re-reads that
  // computer, waits for each step's need and runs it by itself: point there.
  // Its own snapshot of the steps is not repeated beside the live list:
  // two lists that disagree (the owner, 2026-12-17) are worse than one.
  if (p.done && n < total && !needsHere) {
    return (
      <section aria-label={`Setting up ${name}`} data-join-setup="handed" className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1 rounded-[10px] border border-border bg-panel px-5 py-3 text-[13.5px]">
        <b className="font-semibold text-fg">The key&apos;s setup is over</b>
        <span className="text-[12.5px] text-fg-muted" data-join-setup-line>What is left is in Set up this computer below, with its retries; it goes on by itself as each step&apos;s need is there.</span>
        <button type="button" className="ml-auto text-[12.5px] text-accent hover:underline" onClick={() => document.querySelector('[aria-label="Set up this computer"]')?.scrollIntoView({ behavior: 'smooth', block: 'start' })}>Go to the checklist</button>
      </section>
    )
  }
  return (
    <section aria-label={`Setting up ${name}`} data-join-setup={p.done ? 'done' : p.waiting ? 'waiting' : 'running'} className="grid min-w-0 gap-2 rounded-[10px] border border-border bg-panel px-5 py-3.5 text-[13.5px]">
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
        <b className="font-semibold text-fg">{head.title}</b>
        <span className="tabular-nums text-[12.5px] text-fg-muted" data-join-setup-line>{head.line}</span>
      </div>
      <div role="progressbar" aria-label={`Setting up ${name}`} aria-valuemin={0} aria-valuemax={total} aria-valuenow={n} className="h-[3px] w-full overflow-hidden rounded-full bg-panel-2">
        <div className="h-full rounded-full bg-ok transition-[width]" style={{ width: `${pct}%` }} />
      </div>
      {!p.done && (
        <span className="text-[12.5px] text-fg-muted">It runs on {name} by itself — you can switch tabs or close this.</span>
      )}
      {needs.length > 0 && (
        <div className="grid min-w-0 gap-0.5" data-join-setup-needs>
          <div className="text-[11.5px] font-semibold uppercase tracking-[0.04em] text-warn">Needs you</div>
          <ol className="grid min-w-0 gap-0.5">
            {needs.map((x, i) => <NeedThereRow key={x} n={needThere(x, name)} num={i + 1} next={i === 0} />)}
          </ol>
        </div>
      )}
      <JoinStepList steps={p.steps} />
    </section>
  )
}

/** A step's line: a wait in plain words, else its own, quoted plain (never raw output). */
export function joinStepText(s: JoinStep): string {
  if (s.state === 'pending' && s.waits) return waitsText(s.waits)
  return plainLine(s.detail)
}

/** A plan's steps, each with its mark and word: here, and on the computer being set up. */
export function JoinStepList({ steps }: { steps: readonly JoinStep[] }) {
  return (
    <ol className="grid min-w-0 gap-1">
      {steps.map((s) => {
        const waiting = s.state === 'pending' && !!s.waits
        const icon = s.state === 'ok' ? <CheckIcon size={15} className="text-ok" />
          : s.state === 'running' ? <RunningIcon size={15} className="animate-spin text-accent" />
            : s.state === 'failed' ? <AlertIcon size={15} className="text-warn" />
              : waiting ? <WaitIcon size={15} className="text-fg-faint" />
                : <TodoIcon size={15} className={s.state === 'skipped' ? 'text-fg-faint opacity-50' : 'text-fg-faint'} />
        const word = s.state === 'ok' ? 'done' : s.state === 'running' ? 'running' : s.state === 'failed' ? 'failed' : s.state === 'skipped' ? 'skipped' : waiting ? 'waiting' : 'to do'
        const text = joinStepText(s)
        return (
          <li key={s.id} className="flex min-w-0 items-center gap-2" data-join-step={s.id} data-state={s.state} data-waits={s.waits || undefined}>
            <span aria-hidden className="grid w-4 shrink-0 place-items-center">{icon}</span>
            <span className={`shrink-0 ${waiting || s.state === 'skipped' ? 'text-fg-muted' : 'text-fg'}`}>{s.label}</span>
            <span className="sr-only">{word}</span>
            {text && <span className={`min-w-0 truncate text-[12.5px] ${s.state === 'failed' ? 'text-warn' : 'text-fg-faint'}`} title={text}>{text}</span>}
          </li>
        )
      })}
    </ol>
  )
}
