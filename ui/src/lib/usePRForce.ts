/**
 * The force actions on a pull request (owner, 2026-10-12, translated: "if
 * needed I want to FORCE a fix or a check"), shared by the session deck's PR
 * rows and the Pipeline page's detail: who a fix goes to, why an action is
 * not offered, the sentence each asks to confirm, and doing it. Each asks
 * once, and then the row says what it is doing until GitHub shows it done
 * (lib/prforce progressStands). .ai/21-app.md § Session deck, The actions.
 */
import { useContext, useEffect, useState } from 'react'
import { api, type CIJob, type CIRun, type SessionPRLive, type SessionSummary, type SpawnRequest } from './api'
import { ciTone, investigateMessage, keyStep } from './ci'
import { PROGRESS_MAX_MS, RESULT_MS, branchWorktree, deliveryText, externalAlso, externalFailed, externalFixMessage, fixCIMessage, fixConflictMessage, fixWorktreeName, forceErrText, prAgents, progressStands, rerunText, sentFor, typeable, type DeckWorktree, type PRAgent, type PRProgress } from './prforce'
import { noteQueue } from './queuedMarks'
import { sessionTitle } from './sidebar'
import { sendFromApp } from './appSend'
import { PipelineHostContext } from './pipelineHost'
import { everyWhileVisible } from './visible'

export type ForceKind = 'conflict' | 'ci' | 'rerun' | 'update'
export const FORCE_LABEL: Record<ForceKind, string> = {
  conflict: 'Fix conflict with agent', ci: 'Fix CI with agent', rerun: 'Re-run checks', update: 'Update branch',
}
export const FORCE_TITLE: Record<ForceKind, string> = {
  conflict: 'An agent merges the base in, resolves the conflicts, runs the checks and pushes: the agent on this branch when Caprock started it, else this session as Fix CI does, else a new one in the branch’s checkout',
  ci: 'An agent looks at this pull request’s CI — the failed job with its log, an external check’s reason and log link, or the flaky checks — fixes it and pushes',
  rerun: 'Run the checks again on GitHub: the failed jobs, else every finished run. Needs the token’s Actions (write) permission',
  update: 'Merge the base into this branch on GitHub, as its Update branch button does. Needs the token’s Pull requests (write) permission',
}
/** What a device that may only watch is told beside an action it may not take. */
export const WATCH_ONLY = 'This device can only watch. To act from it, open the Caprock app on your computer: Settings → Devices → Use on your phone, then press Allow control next to this device.'

/**
 * Why nothing can be queued to the session itself ('' when it can): a fix
 * then goes to a new agent. The cockpit, the Pipeline page and the phone's
 * Fix CI row ask the same (components/PhonePRFix).
 */
export function queueWhy(s: SessionSummary | undefined, canControl: boolean): string {
  return !s ? 'The session is not listed.' : !canControl ? WATCH_ONLY
    : !s.owned ? NOT_OURS
      : s.status === 'ended' || s.detached ? NOT_RUNNING
        : s.kind === 'shell' ? 'This is a shell, not an agent, so nothing is typed into it.' : ''
}
const NOT_OURS = 'Caprock did not start this session, so it never types into it.'
const NOT_RUNNING = 'This session is no longer running here, so nothing can be queued to it.'

/**
 * What a fix's confirm says, before Confirm, when the session in front
 * cannot take the message and a new agent would start instead (owner,
 * 2026-12-01: a Fix that silently opened a new session was "a total
 * disgrace"): rule 7 for one Caprock did not start, and one no longer
 * running here. Undefined when there is no session in front to explain.
 */
export function spawnInstead(why: string): string | undefined {
  if (why === NOT_OURS) return 'This session was started outside Caprock, so Caprock can’t type into it — start a new agent instead?'
  if (why === NOT_RUNNING) return 'This session is no longer running here, so Caprock can’t type into it — start a new agent instead?'
  return undefined
}

/**
 * A fix's confirm in parts, naming its target: *Ask caprock to fix #977
 * CI?* (the name may be cut at a narrow width, never the rest), *New agent
 * to fix #977 CI?*, or the whole reason a new agent would start (`wrap`: it
 * wraps, never cut). components/AskText draws it.
 */
export interface Ask { lead: string; name?: string; rest?: string; wrap?: boolean }
export const askText = (a: Ask): string => `${a.lead}${a.name ?? ''}${a.rest ?? ''}`

/** Why a confirmed action did not go: its words, which action (Retry asks it again), and when. */
export interface Failure { text: string; kind?: ForceKind; at: number }

/** Where a fix goes: typed into an agent Caprock started, or a new agent. */
export type FixPlan = { mode: 'queue'; to: SessionSummary } | { mode: 'spawn'; wt?: DeckWorktree; foreign: boolean }

/** What each PR is doing after a force action, per session, while the app runs: hiding the deck or closing the tab keeps it. */
const prProgress = new Map<string, PRProgress>()
function progressOf(sessionId: string): Record<number, PRProgress> {
  const out: Record<number, PRProgress> = {}
  for (const [k, g] of prProgress) {
    const i = k.lastIndexOf(':')
    if (k.slice(0, i) === sessionId) out[Number(k.slice(i + 1))] = g
  }
  return out
}
/** Forgets every progress line: for tests. */
export function forgetPRProgress() { prProgress.clear() }

export interface PRForceOptions {
  sessionId: string
  s: SessionSummary
  worktrees?: DeckWorktree[]
  /** Starts an agent; the started session's id, when known, ties the progress line to it. */
  onStartAgent?: (req: SpawnRequest, title: string) => Promise<string | void>
  onToast?: (text: string) => void
  /** Where a fix went, said in the app's toast with *Show* bringing that
   *  session forward (owner, 2026-12-02): given, it says a fix's result in
   *  place of onToast (the phone keeps its own words). */
  onSent?: (text: string, sessionId?: string) => void
  /** This device may act (a paired device that may only watch may not). */
  canControl: boolean
  /** Whether GitHub is connected, as the last answer said; undefined before one. */
  connected: boolean | undefined
  /** Why nothing can be queued to the session itself ('' when it can): Investigate's reason. */
  why: string
  /** The runs read for a PR's head, when read: Fix CI sends the first failed job with its log. */
  runsOf: (p: SessionPRLive) => CIRun[] | undefined
  /** After an action went through: ask again sooner. */
  onDone: () => void
}

export function usePRForce(o: PRForceOptions) {
  const { sessionId, s, worktrees, onStartAgent, onToast, onSent, canControl, connected, why, runsOf, onDone } = o
  const [confirm, setConfirm] = useState<{ pr: number; kind: ForceKind }>()
  const [forcing, setForcing] = useState<number>()
  const [progress, setProgressState] = useState<Record<number, PRProgress>>(() => progressOf(sessionId))
  // The sessions the app holds, so a fix's line goes with its agent's session.
  const listed = useContext(PipelineHostContext).sessions
  // null: the list has it no more (closed); undefined: nothing to tell.
  const sessionOf = (id: string): SessionSummary | null | undefined => {
    const own = id === s.session_id && s.status ? s : undefined
    return listed ? listed.find((x) => x.session_id === id) ?? own ?? null : own
  }
  const setProgress = (n: number, g: PRProgress | undefined) => {
    const k = `${sessionId}:${n}`
    if (g) prProgress.set(k, g)
    else prProgress.delete(k)
    setProgressState(progressOf(sessionId))
  }
  // A progress line goes once GitHub shows it done, its agent's session
  // ended or is closed, or after a while.
  const standing = (p: SessionPRLive, agents: PRAgent[], now: number): PRProgress | undefined => {
    const g = progress[p.number]
    return g && progressStands(g, p, agents, now, g.to ? sessionOf(g.to) : undefined) ? g : undefined
  }
  // While one stands, the PRs are asked sooner and the clock ticks, so it
  // goes as soon as it is done.
  const active = (now: number) => Object.values(progress).some((g) => now - g.at < PROGRESS_MAX_MS)

  const root = s.repo_root || s.cwd
  const agentsOf = (p: SessionPRLive) => prAgents(p.live?.branch, worktrees)
  // Who a fix goes to: a Caprock-started agent on the branch; else the
  // session in front as Investigate does — a conflict alike (owner,
  // 2026-11-29, translated: "'fix PR' sends to the current session —
  // conflicts should work the same way"); else a new agent in the
  // branch's checkout, or in a new worktree at the PR's head when there is
  // none or someone Caprock did not start works in it (rule 7).
  const fixPlan = (p: SessionPRLive): FixPlan => {
    const on = agentsOf(p)
    const mine = on.find((a) => typeable(a.session))
    if (mine) return { mode: 'queue', to: mine.session }
    if (!why) return { mode: 'queue', to: s }
    const wt = branchWorktree(p.live?.branch, worktrees)
    const foreign = on.some((a) => !typeable(a.session))
    return { mode: 'spawn', wt: wt && !foreign ? wt : undefined, foreign }
  }
  const forceWhy = (p: SessionPRLive, kind: ForceKind): string => {
    if (!canControl) return WATCH_ONLY
    const live = p.live
    if (!live || live.state !== 'open') return 'Only an open pull request.'
    if (kind === 'rerun' || kind === 'update') {
      if (connected === false) return 'Connect GitHub first.'
      if (kind === 'rerun' && live.checks.items.length === 0) return 'No checks to re-run.'
      if (kind === 'rerun' && live.checks.state === 'pending') return 'The checks are still running; GitHub re-runs a run once it has finished.'
      return ''
    }
    const plan = fixPlan(p)
    if (plan.mode === 'spawn' && !onStartAgent) return 'An agent cannot be started from here.'
    if (plan.mode === 'spawn' && !root) return 'This session has no folder to start an agent in.'
    return ''
  }
  const confirmText = (p: SessionPRLive, kind: ForceKind): string => {
    const live = p.live!
    if (kind === 'rerun') {
      const idle = live.checks.no_runner ?? 0
      if (live.checks.failed === 0 && idle > 0) return `Re-run #${p.number}’s ${idle === 1 ? 'job' : `${idle} jobs`} GitHub gave no machine?`
      return live.checks.failed + idle > 0 ? `Re-run #${p.number}’s failed jobs on GitHub?` : `Re-run every check of #${p.number} on GitHub?`
    }
    if (kind === 'update') return `Merge ${live.base} into ${live.branch} on GitHub (Update branch)?`
    const plan = fixPlan(p)
    const what = kind === 'conflict' ? `merge origin/${live.base}, resolve the conflicts, run the checks and push` : 'fix #' + p.number + '’s CI and push'
    if (plan.mode === 'queue') return `Ask ${sessionTitle(plan.to)} to ${what}?`
    const where = plan.wt ? `in ${plan.wt.path.split(/[\\/]/).pop()}` : `in a new worktree at #${p.number}’s head`
    const instead = spawnInstead(why)
    return `${instead ? `${instead.replace(/ — start a new agent instead\?$/, '.')} ` : ''}Start an agent ${where} to ${what}?${plan.foreign ? ' The agent on the branch was not started by Caprock, so nothing is typed into it.' : ''}`
  }
  // The same question in a few words, for the cockpit's narrow row (owner,
  // 2026-11-20, translated: "Ask caprock to fix #977's CI and push?" wrapped
  // onto two lines beside Confirm and Cancel — "something like *Ask to fix
  // #977 CI?*"), always naming who gets it (owner, 2026-12-01: a Fix that
  // opened a new session unannounced): *Ask caprock to fix #977 CI?*, the
  // name cut first at a narrow width; *New agent to fix #977 CI?*; or, when
  // the session in front cannot take it, that reason whole. The full
  // sentence (who does it, and that it pushes) is its hover, confirmText.
  const confirmAsk = (p: SessionPRLive, kind: ForceKind): Ask => {
    const n = `#${p.number}`
    if (kind === 'rerun') return { lead: `Re-run ${n} on GitHub?` }
    if (kind === 'update') return { lead: `Update ${n}’s branch?` }
    const what = kind === 'conflict' ? `resolve ${n}` : `fix ${n} CI`
    const plan = fixPlan(p)
    if (plan.mode === 'queue') return { lead: 'Ask ', name: sessionTitle(plan.to), rest: ` to ${what}?` }
    const instead = spawnInstead(why)
    return instead ? { lead: instead, wrap: true } : { lead: `New agent to ${what}?` }
  }
  const confirmShort = (p: SessionPRLive, kind: ForceKind): string => askText(confirmAsk(p, kind))
  // Fix CI's message: Investigate's for the first failed job, with its log
  // (and any external check that failed too); else, when the failed checks
  // are external ones (Cloudflare Pages, Vercel), their reasons and log
  // links; else the flaky-check one.
  const ciMessage = async (p: SessionPRLive, fresh: boolean): Promise<string> => {
    const live = p.live!
    const runs = runsOf(p) ?? []
    const ext = externalFailed(live.checks.items)
    const failed: CIJob | undefined = runs.flatMap((r) => r.jobs).find((j) => ciTone(j) === 'fail')
    if (!failed) return ext.length ? externalFixMessage(live, ext, fresh) : fixCIMessage(live, fresh)
    let lines: string[] = []
    try { lines = (await api.sessionCILog(sessionId, failed.id, 'pr', p.number)).lines } catch { /* the job's link has it */ }
    const run = runs.find((r) => r.id === failed.run_id)
    const text = investigateMessage({ pr: { number: p.number, title: live.title, url: live.url }, workflow: run?.name, job: failed, step: keyStep(failed)?.name, lines }) + externalAlso(ext)
    return fresh && live.branch ? `${text}\nPush to the pull request's branch: git push origin HEAD:${live.branch}` : text
  }
  // Never silent (owner, 2026-12-01): a confirmed action either says where
  // it went — the row and a toast — or why it did not, in the row too.
  const [failed, setFailed] = useState<Record<number, Failure>>({})
  const failedOf = (n: number): string | undefined => failed[n]?.text
  /** Why the last action on PR n did not go, and which it was (for Retry), for RESULT_MS. */
  const failureOf = (n: number, now = Date.now()): Failure | undefined => {
    const f = failed[n]
    return f && now - f.at < RESULT_MS ? f : undefined
  }
  const fail = (n: number, text: string, kind?: ForceKind) => {
    setFailed((f) => ({ ...f, [n]: { text, kind, at: Date.now() } }))
    onToast?.(text)
  }
  // Where a fix went: the app's toast with Show, else the plain one.
  const tell = (said: string, plain: string, to?: string) => {
    if (onSent) onSent(said, to)
    else onToast?.(plain)
  }
  /** A fix already went for the failure this PR shows: its button says *Sent*, disabled, until the CI state changes. */
  const sent = (p: SessionPRLive): boolean => {
    const g = progress[p.number]
    return sentFor(g, p, g?.to ? sessionOf(g.to) : undefined)
  }
  // A fix queued for a busy session: its queue is asked every few seconds
  // until the message went in, then the row says it was sent.
  const pendingKey = Object.entries(progress).filter(([, g]) => g.pending !== undefined && g.to).map(([n, g]) => `${n}:${g.to}:${g.pending}`).join(',')
  useEffect(() => {
    if (!pendingKey) return
    let stop = false
    const check = async () => {
      for (const item of pendingKey.split(',')) {
        const [n, to, qid] = item.split(':')
        const num = Number(n), id = Number(qid)
        let q
        try { q = await api.queue(to!) } catch { continue }
        if (stop) return
        noteQueue(q)
        const g = prProgress.get(`${sessionId}:${num}`)
        if (!g || g.pending !== id) continue
        if ((q.messages ?? []).some((m) => m.id === id)) continue
        const name = g.name ?? 'the session'
        if ((q.undelivered ?? []).some((m) => m.id === id)) {
          setProgress(num, undefined)
          fail(num, `Not delivered: ${name} ended before its turn did`)
          continue
        }
        setProgress(num, { ...g, pending: undefined, text: deliveryText(true, name), at: Date.now() })
        tell(`${g.problem === 'conflict' ? 'Resolve conflict' : 'Fix CI'} on #${num}: ${deliveryText(true, name)}`, `#${num}: ${deliveryText(true, name)}`, g.to)
      }
    }
    const off = everyWhileVisible(() => { void check() }, 3_000)
    return () => { stop = true; off() }
  }, [pendingKey, sessionId])
  const force = async (p: SessionPRLive, kind: ForceKind) => {
    setConfirm(undefined)
    setFailed((f) => { if (!(p.number in f)) return f; const { [p.number]: _, ...rest } = f; return rest })
    const live = p.live
    const label = FORCE_LABEL[kind]
    const no = !live ? 'Only an open pull request.' : forceWhy(p, kind)
    if (!live || no) {
      fail(p.number, `${label}: ${no}`, kind)
      return
    }
    setForcing(p.number)
    try {
      if (kind === 'rerun') {
        const r = await api.sessionPRRerun(sessionId, p.number)
        setProgress(p.number, { kind: 'rerun', text: rerunText(r.jobs), at: Date.now(), head: live.head_sha })
      } else if (kind === 'update') {
        await api.sessionPRUpdateBranch(sessionId, p.number)
        setProgress(p.number, { kind: 'update', text: 'updating branch…', at: Date.now(), head: live.head_sha })
      } else {
        const plan = fixPlan(p)
        const fresh = plan.mode === 'spawn' && !plan.wt
        const elsewhere = plan.mode === 'queue' && !!plan.to.git_branch && plan.to.git_branch !== live.branch
        const text = kind === 'conflict' ? fixConflictMessage(live, fresh, elsewhere) : await ciMessage(p, fresh)
        const base = { kind: 'agent' as const, at: Date.now(), head: live.head_sha, problem: kind, checks: live.checks.state }
        if (plan.mode === 'queue') {
          const res = await sendFromApp(plan.to.session_id, text, `from CI · ${kind === 'conflict' ? 'Resolve conflict' : 'Fix CI'} on #${p.number}`)
          const name = sessionTitle(plan.to)
          // Typed in now, or waiting for the session's turn to end: the row
          // says which, naming the session, until it went in.
          const said = deliveryText(res.sent, name)
          setProgress(p.number, { ...base, text: said, to: plan.to.session_id, name, pending: res.sent ? undefined : res.queued?.id })
          tell(`${kind === 'conflict' ? 'Resolve conflict' : 'Fix CI'} on #${p.number}: ${said}`, `#${p.number}: ${said}`, plan.to.session_id)
        } else {
          const req: SpawnRequest = plan.wt ? { cwd: plan.wt.path, prompt: text } : { cwd: root, worktree: fixWorktreeName(p.number), worktree_pr: p.number, prompt: text }
          const title = `#${p.number} ${kind === 'conflict' ? 'conflict' : 'CI'}`
          const to = (await onStartAgent!(req, title)) || undefined
          setProgress(p.number, { ...base, text: 'agent fixing…', to, name: title, spawned: true })
          tell(`Started a new agent: ${title}`, `Started an agent on #${p.number}`, to)
        }
      }
      onDone()
    } catch (e) {
      fail(p.number, `${label}: ${forceErrText(e)}`, kind)
    } finally {
      setForcing(undefined)
    }
  }
  return { confirm, setConfirm, forcing, progress, standing, active, fixPlan, forceWhy, confirmText, confirmShort, confirmAsk, force, agentsOf, failedOf, failureOf, sent }
}
