/**
 * *Set up this computer* on a linked computer's page (issue #1088; the
 * owner's pick of 2026-11-26, variant A of the mockup; made to run by itself
 * on 2026-11-29, ADR-113): every step it still needs (lib/remotesetup.ts).
 *
 * - A line *N of M done* and a thin bar. Caprock runs every step it can there
 *   by itself, one at a time, as soon as the page shows it: Git, Node.js,
 *   the GitHub and GitLab CLIs, an agent's install, Claude in Chrome's
 *   setting, and — while Settings → Devices → Computers → *Bring my Git and
 *   GitHub/GitLab sign-ins* is on — this computer's Git name and email and
 *   its GitHub and GitLab sign-ins, then an SSH key there for git. A step
 *   that failed says so with **Run again**; nothing is tried twice by itself.
 * - One line per item brought there (*Git: Ada <ada@…>, from this
 *   computer*), a GitHub or GitLab sign-in with **Remove from <name>**.
 * - **Needs you**: what only the person can do — an agent's sign-in (one
 *   click opens its terminal there and, once the agent prints it, the
 *   sign-in page on this computer), Claude Code's bypass warning, GitHub's
 *   device code when this computer has no sign-in to bring. The next one is
 *   highlighted.
 * - **Later, on <name>'s own screen**: the Chrome extension and site
 *   sign-ins, each with **Done there**, kept on this computer.
 *
 * Since 2026-12-17 (the owner's brand-new MacBook: "there must be some
 * order", translated) it reads as one path, top to bottom: *Needs you*,
 * numbered, holds only what the person must do — first their own steps on
 * that computer (Apple's Command Line Tools window, Homebrew with its command
 * and Copy), one line each however many steps wait for it — then *Runs by
 * itself* with its bar, in dependency order, a step that waits grey with no
 * button (*Waits for Homebrew*), then the own-screen steps and More. A
 * status is never a run's raw output (lib/setupstatus).
 * - **More**: GitLab when this computer has none, Python while missing (a
 *   join key installs it when ticked), and the SSH key with
 *   nothing to add it to.
 *
 * Done steps fold into one *N done* line, the whole list folds by **Hide**,
 * and once all is done it is one quiet line, *Set up · all done*. A computer
 * running a Caprock from before the checklist shows nothing.
 *
 * Where the user chose to install Caprock and change nothing else (`by_hand`,
 * ADR-133) nothing runs by itself: every step waits for its button.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { machineBase, machinesApi, type JoinProgress, type Machine } from '@/lib/machines'
import { fetchSetup, notThere, type SetupReport } from '@/lib/setup'
import { useAppActions } from '@/lib/setup'
import { useApi } from '@/lib/useApi'
import { navigate } from '@/lib/router'
import { openExternal } from '@/lib/nudges'
import { extProps } from '@/lib/externalLinks'
import {
  acceptBypassThere,
  byHand,
  carriedNote,
  carryTo,
  chromeDefaultOn,
  fetchCarry,
  fetchRuns,
  mergePlan,
  saySetupWord,
  setupWord,
  nextAuto,
  ownNeeds,
  remoteSteps,
  removeCarried,
  runError,
  runStep,
  setupGroups,
  stepCounts,
  stepStatus,
  type CarryOffer,
  type CarrySent,
  type RemoteStep,
  type SetupRun,
} from '@/lib/remotesetup'
import { cloudGoes, isCopy, terminalGoes } from '@/lib/carrycopy'
import { WhatGoes } from './CarryCopy'
import { needThere, type NeedThere } from '@/lib/setupstatus'
import { AlertIcon, CheckIcon, CopyIcon, RunningIcon, TodoIcon, WaitIcon } from './AppIcons'
import { BypassConsentNote } from './BypassConsent'
import { DeviceCode } from './DeviceCode'

/** How often the list reads again while a step runs there, and otherwise. */
export const RUNNING_POLL_MS = 2500
export const IDLE_POLL_MS = 15_000

const BUTTON = 'shrink-0 rounded-[6px] bg-accent px-3 py-1 text-[12.5px] font-semibold text-panel hover:brightness-110 disabled:opacity-50'
const QUIET = 'shrink-0 rounded-[6px] border border-border-strong px-2.5 py-1 text-[12.5px] text-fg hover:bg-panel-2 disabled:opacity-50'

/**
 * `paused`: a join key's plan is being set up there by this computer's
 * daemon (components/JoinSetup); nothing runs by itself here meanwhile, so a
 * step is not started twice.
 */
export function RemoteSetup({ m, paused = false, held = [], plan }: { m: Pick<Machine, 'id' | 'name' | 'setup_done' | 'by_hand'>; paused?: boolean; held?: readonly string[]; plan?: JoinProgress | null }) {
  const actions = useAppActions()
  const [pending, setPending] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [reading, setReading] = useState(false)
  const [open, setOpen] = useState(false)
  // Hidden while steps are left too (owner, 2026-11-29: "let it fold, and fold
  // itself as it fills"), and the done rows sit behind one line.
  const [hidden, setHidden] = useState(false)
  const [showDone, setShowDone] = useState(false)
  const [more, setMore] = useState(false)
  // The dotfile lines that look like secrets the user brings anyway (ADR-129).
  const [include, setInclude] = useState<string[]>([])
  // A setting's answer, shown at once until a read newer than it.
  const [fresh, setFresh] = useState<{ rep: SetupReport; at: number } | undefined>(undefined)
  // Read often while a step runs there, else now and then.
  const [every, setEvery] = useState(IDLE_POLL_MS)
  const setup = useApi(() => fetchSetup(machineBase(m.id)), [m.id], { live: false, intervalMs: every })
  const runs = useApi(() => fetchRuns(m.id), [m.id], { live: false, intervalMs: every })
  const carry = useApi(() => fetchCarry(m.id).catch(() => undefined), [m.id], { live: false, intervalMs: every })
  // The steps this page ran by itself, each once; and the agent sign-ins
  // clicked here, whose page opens here once the agent prints it.
  const tried = useRef(new Set<string>())
  const signIns = useRef(new Map<string, boolean>())
  const want = pending || (runs.data ?? []).some((r) => r.state === 'running') ? RUNNING_POLL_MS : IDLE_POLL_MS
  useEffect(() => { setEvery(want) }, [want])
  const rep = fresh && (!setup.data || setup.loadedAt < fresh.at) ? fresh.rep : setup.data
  const carryState = carry.data
  // The page waits for what it can bring before it runs anything by itself,
  // so a sign-in to bring is not taken for one the person must do.
  const settled = carry.loadedAt > 0 || !!carry.error
  // The key's setup, when there is one, feeds the same rows (mergePlan): one list.
  const listed = mergePlan(remoteSteps(rep, m.setup_done ?? [], runs.data ?? [], carryState), plan?.steps)
  const steps = m.by_hand ? byHand(listed) : listed
  // And after each step, for the reads that show where it now stands: a run
  // just started is not yet listed as running, and the next would start
  // beside it.
  const [acted, setActed] = useState(0)
  // At or after: a read can land in the same millisecond as the step that
  // asked for it, and "after" alone then waited for the next poll, seconds
  // away (the flaky carry test, CI 2026-11-29). A step runs once (tried), so
  // an older read landing in that millisecond cannot start one twice.
  const read = (at: number) => at > 0 && at >= acted
  const caughtUp = read(setup.loadedAt) && read(runs.loadedAt) && (read(carry.loadedAt) || !!carry.error)
  const auto = !paused && settled && !pending && caughtUp ? nextAuto(steps, new Set([...tried.current, ...held])) : undefined

  const refresh = () => { setup.refresh(); runs.refresh(); carry.refresh() }
  const act = async (s: RemoteStep, fn: () => Promise<unknown>) => {
    setPending(s.key)
    setError('')
    try { await fn() } catch (e) { setError(runError(e, m.name)) } finally { setActed(Date.now()); setPending(null); refresh() }
  }
  const showOutput = (run: SetupRun, label: string) => {
    if (actions.openRemote) actions.openRemote(m.id, run.shell, `${label} on ${m.name}`)
    else navigate({ name: 'machine', id: m.id, session: run.shell })
  }
  const onAction = (s: RemoteStep, byItself = false) => {
    const a = s.action
    if (!a) return
    switch (a.kind) {
      case 'run':
        void act(s, async () => {
          const run = await runStep(m.id, a.step, a.agent)
          // An agent's sign-in asks in its terminal: open it at once, and
          // its sign-in page here once it prints one.
          if (a.signin && !byItself) {
            signIns.current.set(run.key, false)
            showOutput(run, s.label)
          }
        })
        return
      case 'bypass':
        setReading(true)
        return
      case 'chrome':
        void act(s, async () => { const r = await chromeDefaultOn(m.id); setFresh({ rep: r, at: Date.now() }) })
        return
      case 'mark':
        void act(s, () => machinesApi.setSetupDone(m.id, [...(m.setup_done ?? []), a.step]))
        return
      case 'carry':
        void act(s, () => carryTo(m.id, a.what, a.host, byItself))
        return
      case 'copy':
        // Only on this click (ADR-129), one item after another.
        if (byItself) return
        void act(s, async () => {
          for (const w of a.whats) await carryTo(m.id, w, undefined, false, w === 'terminal' ? include : undefined)
        })
        return
    }
  }

  // The next step the page runs by itself, one at a time.
  const autoKey = auto?.key
  useEffect(() => {
    if (!auto || !autoKey) return
    tried.current.add(autoKey)
    onAction(auto, true)
    // onAction reads the latest render; the key alone decides a new run.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoKey])

  // An agent's sign-in page, opened here once, after its click.
  const runList = runs.data ?? []
  useEffect(() => {
    for (const r of runList) {
      if (r.url && signIns.current.get(r.key) === false) {
        signIns.current.set(r.key, true)
        openExternal(r.url)
      }
    }
  }, [runList])

  // The sidebar's word for this computer, from these very rows.
  const word = rep && steps.length ? setupWord(steps) : undefined
  useEffect(() => { saySetupWord(m.id, word) }, [m.id, word])
  useEffect(() => () => saySetupWord(m.id, undefined), [m.id])

  // A Caprock there from before the checklist, or nothing to set up there.
  if (setup.error && notThere(setup.error)) return null
  if (!rep || steps.length === 0) return null
  const { done, total, left } = stepCounts(steps)
  // An older Caprock there lists no tools: nothing new to say once it is ready.
  if (left === 0 && !rep.tools && !plan?.steps.length) return null

  const unmark = (s: RemoteStep) => {
    if (s.action?.kind !== 'mark') return
    const step = s.action.step
    void act(s, () => machinesApi.setSetupDone(m.id, (m.setup_done ?? []).filter((k) => k !== step)))
  }
  const remove = (x: CarrySent) => {
    if (x.what !== 'github' && x.what !== 'gitlab' && !isCopy(x.what)) return
    setPending(`remove:${x.what}`)
    setError('')
    removeCarried(m.id, x.what, x.host).catch((e) => setError(runError(e, m.name))).finally(() => { setPending(null); refresh() })
  }

  const notes = (carryState?.sent ?? []).map((x) => ({ x, line: carriedNote(x) })).filter((n) => n.line)
  if (left === 0 && !open) {
    return (
      <button type="button" onClick={() => setOpen(true)} data-remote-setup="done" className="flex items-center gap-2 justify-self-start text-[13px] text-fg-muted hover:text-fg">
        <CheckIcon size={14} className="text-ok" />{plan?.steps.length ? `${m.name} is set up · ${done} of ${total} done` : 'Set up · all done'}
      </button>
    )
  }
  if (left > 0 && hidden) {
    return (
      <button type="button" onClick={() => setHidden(false)} data-remote-setup="folded" className="flex items-center gap-2 justify-self-start text-[13px] text-fg-muted hover:text-fg">
        <TodoIcon size={14} className="text-fg-faint" />Set up · <span className="tabular-nums">{done} of {total} done</span> · show
      </button>
    )
  }
  const groups = setupGroups(steps)
  const there = ownNeeds(steps).map((id) => needThere(id, m.name))
  const needs = groups.needs
  const doneOwn = groups.auto.filter((s) => s.mark === 'done')
  const own = groups.auto.filter((s) => showDone || s.mark !== 'done')
  const optional = groups.optional
  const screen = groups.screen
  const pct = total ? Math.round((done / total) * 100) : 0
  const working = steps.some((s) => s.mark === 'running') || (!!pending && !pending.startsWith('remove:'))
  const asks = there.length + needs.length
  const status = asks > 0
    ? `${asks} need${asks === 1 ? 's' : ''} you`
    : working ? `setting up on ${m.name}…` : left === 0 ? 'all done' : m.by_hand ? 'nothing runs there without your click' : 'the rest is set up by itself'
  // With a key's setup, one list titled for that computer; never "is set up" while a step is open.
  const title = plan?.steps.length ? (left === 0 ? `${m.name} is set up` : `Setting up ${m.name}`) : 'Set up this computer'
  const row = (s: RemoteStep, extra?: { next?: boolean; onUndo?: () => void; num?: number }) => (
    <StepRow key={s.key} s={s} name={m.name} pending={pending === s.key} next={extra?.next} num={extra?.num} onUndo={extra?.onUndo}
      onAction={() => onAction(s)} onOutput={s.run ? () => showOutput(s.run!, s.label) : undefined}
      goes={s.action?.kind === 'copy' && s.mark !== 'done' ? copyGoes(s, carryState?.offer, include, setInclude) : undefined}>
      {s.key === 'bypass' && reading && s.mark !== 'done' ? (
        <div className="grid gap-2">
          <BypassConsentNote button="Accept" on={m.name} />
          <div className="flex gap-2">
            <button type="button" className={BUTTON} disabled={pending === s.key} onClick={() => void act(s, async () => { await acceptBypassThere(m.id); setReading(false) })}>Accept</button>
            <button type="button" className={QUIET} onClick={() => setReading(false)}>Not now</button>
          </div>
        </div>
      ) : null}
    </StepRow>
  )
  return (
    <section aria-label={title} data-remote-setup={left === 0 ? 'done' : 'left'} data-plan={plan?.steps.length ? (plan.done ? 'over' : 'running') : undefined} className="grid min-w-0 gap-3 rounded-[10px] border border-border bg-panel px-5 py-4">
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
        <h2 className="text-[15px] font-semibold text-fg">{title}</h2>
        <span className="tabular-nums text-[12.5px] text-fg-muted" data-remote-setup-count>{done} of {total} done · {status}</span>
        <button type="button" onClick={() => (left === 0 ? setOpen(false) : setHidden(true))} className="ml-auto text-[12.5px] text-fg-muted hover:text-fg">Hide</button>
      </div>
      {plan?.steps.length && !plan.done ? (
        <span className="-mt-2 text-[12.5px] text-fg-muted" data-plan-runs>It runs on {m.name} by itself — you can switch tabs or close this.</span>
      ) : null}
      {asks > 0 && (
        <div className="grid min-w-0 gap-0.5" data-remote-setup-needs>
          <div className="text-[11.5px] font-semibold uppercase tracking-[0.04em] text-warn">Needs you</div>
          <ol className="grid min-w-0 gap-0.5">
            {there.map((n, i) => <NeedThereRow key={n.id} n={n} num={i + 1} next={i === 0} />)}
            {needs.map((s, i) => row(s, { next: there.length === 0 && i === 0, num: there.length + i + 1 }))}
          </ol>
        </div>
      )}
      <div className="grid min-w-0 gap-1.5">
        <div className="flex min-w-0 items-baseline gap-2">
          <div className="text-[11.5px] font-semibold uppercase tracking-[0.04em] text-fg-muted">{m.by_hand ? 'On your click' : 'Runs by itself'}</div>
          <span className="tabular-nums text-[12px] text-fg-faint" data-remote-setup-progress>{done} of {total}</span>
        </div>
        <div role="progressbar" aria-label="Set up" aria-valuemin={0} aria-valuemax={total} aria-valuenow={done} className="h-[3px] w-full overflow-hidden rounded-full bg-panel-2">
          <div className="h-full rounded-full bg-ok transition-[width]" style={{ width: `${pct}%` }} />
        </div>
      </div>
      {notes.length > 0 && (
        <ul className="grid min-w-0 gap-0.5" data-remote-setup-brought>
          {notes.map(({ x, line }) => (
            <li key={`${x.what}:${x.host ?? ''}`} data-brought={x.what} className="flex min-w-0 flex-wrap items-center gap-x-2 text-[12.5px] text-fg-muted">
              <CheckIcon size={13} className="text-ok" />
              <span className="min-w-0 truncate" title={line}>{line}</span>
              {!x.removed && (x.what === 'github' || x.what === 'gitlab' || isCopy(x.what)) && (
                <button type="button" className="text-[12px] text-fg-faint hover:text-fg disabled:opacity-50" disabled={pending === `remove:${x.what}`} onClick={() => remove(x)}>Remove from {m.name}</button>
              )}
            </li>
          ))}
        </ul>
      )}
      {own.length > 0 && (
        <ol className="grid min-w-0 gap-0.5" data-remote-setup-auto>
          {own.map((s) => row(s))}
        </ol>
      )}
      {doneOwn.length > 0 && (
        <button type="button" onClick={() => setShowDone((v) => !v)} aria-expanded={showDone} data-remote-setup-done-toggle className="flex items-center gap-1.5 justify-self-start text-[12.5px] text-fg-muted hover:text-fg">
          <CheckIcon size={13} className="text-ok" /> {doneOwn.length} done · {showDone ? 'hide' : 'show'}
        </button>
      )}
      {screen.length > 0 && (
        <div className="grid min-w-0 gap-0.5 border-t border-border pt-3">
          <div className="text-[11.5px] font-semibold uppercase tracking-[0.04em] text-fg-muted" data-remote-setup-screen>Later, on {m.name}&apos;s own screen</div>
          <ol className="grid min-w-0 gap-0.5">
            {screen.map((s) => row(s, { onUndo: () => unmark(s) }))}
          </ol>
        </div>
      )}
      {optional.length > 0 && (
        <div className="grid min-w-0 gap-0.5">
          <button type="button" onClick={() => setMore((v) => !v)} aria-expanded={moreShown(more, optional)} data-remote-setup-more className="justify-self-start text-[12.5px] text-fg-muted hover:text-fg">
            More · {optional.map((s) => s.label).join(', ')}
          </button>
          {moreShown(more, optional) && <ol className="grid min-w-0 gap-0.5">{optional.map((s) => row(s))}</ol>}
        </div>
      )}
      {error && <p role="alert" className="text-[12.5px] text-danger">{error}</p>}
    </section>
  )
}

/** *What goes* under a copy row (ADR-129): names and masked lines only. */
function copyGoes(s: RemoteStep, offer: CarryOffer | undefined, include: string[], setInclude: (v: string[]) => void): ReactNode {
  if (s.key === 'copy:terminal') return <WhatGoes lines={terminalGoes(offer?.terminal)} secrets={offer?.terminal?.secrets} include={include} setInclude={setInclude} />
  return <WhatGoes lines={cloudGoes(offer?.cloud ?? [], offer?.sign_in_there)} />
}

function StepRow({ s, name, pending, next, num, onAction, onOutput, onUndo, children, goes }: {
  s: RemoteStep
  name: string
  pending: boolean
  next?: boolean
  /** Its number in *Needs you*. */
  num?: number
  onAction: () => void
  onOutput?: () => void
  onUndo?: () => void
  children?: ReactNode
  /** A copy row's *What goes*, below it; the button stays. */
  goes?: ReactNode
}) {
  const run = s.run
  const a = s.action
  const word = a?.kind === 'run' || a?.kind === 'carry' || a?.kind === 'copy' ? a.word : a?.kind === 'bypass' ? 'Read and accept' : a?.kind === 'chrome' ? 'Turn on' : 'Done there'
  const quiet = a?.kind === 'mark'
  const st = stepStatus(s, name, pending, Date.now())
  const { running, failed, waiting } = st
  // A step the page runs by itself shows its button only to run it again,
  // or to bring again what was removed there; a waiting one shows none.
  const button = s.mark === 'todo' && a && !children && !pending && !waiting && !st.checking && (s.who !== 'auto' || failed || !!s.sent?.removed)
  const icon = s.mark === 'done' ? <CheckIcon size={15} className="text-ok" />
    : running ? <RunningIcon size={15} className="animate-spin text-accent" />
      : waiting ? <WaitIcon size={15} className="text-fg-faint" />
        : failed ? <AlertIcon size={15} className="text-warn" />
          : <TodoIcon size={15} className="text-fg-faint" />
  return (
    <li data-remote-step={s.key} data-mark={s.mark} data-waits={s.waits || undefined} data-next={next || undefined} className={`grid min-w-0 grid-cols-[18px_minmax(0,1fr)] gap-x-2.5 py-1.5 ${next ? '-mx-2 rounded-[8px] bg-warn/10 px-2' : ''}`}>
      <span aria-label={s.mark === 'done' ? 'done' : running ? 'running' : waiting ? 'waiting' : failed ? 'failed' : 'to do'} className="grid h-[20px] place-items-center">
        {num ? <span className="tabular-nums text-[12.5px] font-semibold text-warn">{num}.</span> : icon}
      </span>
      <div className="grid min-w-0 gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
          <span className="min-w-0 flex-1 basis-56">
            <span className={`text-[13.5px] ${s.mark === 'done' || waiting ? 'text-fg-muted' : 'font-medium text-fg'}`}>{s.label}</span>
            <span className={`block truncate text-[12.5px] ${failed ? 'text-warn' : running ? 'text-fg-muted' : 'text-fg-faint'}`} title={st.text} data-remote-step-detail>{st.text}</span>
          </span>
          {onOutput && (s.mark === 'running' || st.ran) && <button type="button" className="shrink-0 text-[12.5px] text-accent hover:underline" onClick={onOutput}>Show output</button>}
          {button && <button type="button" className={quiet ? QUIET : BUTTON} onClick={onAction}>{failed ? 'Run again' : word}</button>}
          {s.mark === 'done' && onUndo && <button type="button" className="shrink-0 text-[12px] text-fg-faint hover:text-fg" onClick={onUndo} title="Not done there after all: show it as to do again">Undo</button>}
        </div>
        {s.key === 'gh_auth' && run?.code && s.mark === 'running' && <DeviceCode code={run.code} />}
        {/* Codex's sign-in by code, run from here: its code, shown as GitHub's is. */}
        {s.key !== 'gh_auth' && run?.code && run.url && s.mark === 'running' && <DeviceCode code={run.code} url={run.url} />}
        {run?.url && !run.code && s.mark === 'running' && <SignInPage url={run.url} />}
        {run?.note && s.mark === 'running' && <p data-sign-in-note className="text-[12px] text-warn">{run.note}</p>}
        {children}
        {goes}
      </div>
    </li>
  )
}

/**
 * One of the person's own steps on that computer (Apple's Command Line Tools
 * window, Homebrew): numbered, naming the computer, with the command to paste
 * there and Copy where there is one. Caprock runs neither (ADR-108 names what
 * it may fetch): it says what to do, and what waits goes on by itself.
 */
export function NeedThereRow({ n, num, next }: { n: NeedThere; num: number; next?: boolean }) {
  const [copied, setCopied] = useState(false)
  return (
    <li data-need-there={n.id} data-next={next || undefined} className={`grid min-w-0 grid-cols-[18px_minmax(0,1fr)] gap-x-2.5 py-1.5 ${next ? '-mx-2 rounded-[8px] bg-warn/10 px-2' : ''}`}>
      <span className="grid h-[20px] place-items-center tabular-nums text-[12.5px] font-semibold text-warn">{num}.</span>
      <div className="grid min-w-0 gap-1.5">
        <span className="min-w-0">
          <span className="text-[13.5px] font-medium text-fg">{n.title}</span>
          <span className="block text-[12.5px] text-fg-faint">{n.detail}</span>
        </span>
        {n.command && (
          <div className="flex min-w-0 items-center gap-2">
            <code className="mono min-w-0 flex-1 truncate rounded-[6px] border border-border bg-panel-2 px-2 py-1 text-[12px] text-fg" title={n.command} data-need-command>{n.command}</code>
            <button type="button" className={`${QUIET} inline-flex items-center gap-1.5`} onClick={() => {
              void navigator.clipboard?.writeText(n.command!).then(() => { setCopied(true); window.setTimeout(() => setCopied(false), 1500) })
            }}>
              {copied ? <CheckIcon size={13} className="text-ok" /> : <CopyIcon size={13} />}{copied ? 'Copied' : 'Copy'}
            </button>
          </div>
        )}
      </div>
    </li>
  )
}

/**
 * Whether More's rows show: when opened, and always while one of them runs.
 * A Codex sign-in started from More and left for its terminal tab came back
 * folded, its device code hidden under More while the header said what
 * still needed you (stand walk-through, 2026-12-10).
 */
export function moreShown(open: boolean, optional: readonly { mark?: string }[]): boolean {
  return open || optional.some((s) => s.mark === 'running')
}

/** The sign-in page an agent printed there, opened on this computer. */
function SignInPage({ url }: { url: string }) {
  let host = ''
  try { host = new URL(url).host } catch { return null }
  return (
    <div data-sign-in-page className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
      <button type="button" className={BUTTON} {...extProps(host)} onClick={() => openExternal(url)}>Open sign-in page on this computer</button>
      <span className="text-[12px] text-fg-faint">{host}. Paste the code it gives you into the terminal there.</span>
    </div>
  )
}
