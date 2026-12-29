/**
 * The one action beside *master failed* in the cockpit's Release section
 * (owner, 2026-11-30, translated: "master checks failed — maybe add a Fix
 * like we have in CI, a button or a link?"): **Fix** when a job of the
 * default branch's newest runs really failed, **Re-run** when none did but
 * GitHub gave one no machine, nothing while they run, queued or green. They
 * are the pull request row's Fix CI and Re-run (lib/usePRForce) for a commit
 * with no pull request:
 *
 * - Fix goes to the session whose panel the button is in, when Caprock can
 *   type into it (owner, 2026-12-01, translated: "I pressed the button, I
 *   don't see the message, a NEW session opened … it must be fixed in the
 *   same session"): the chat field's own way (lib/appSend), so its chat
 *   shows the bubble at once, *from CI · Fix master at a1f2189*, and the
 *   line says *Sent to <session>* or *Sent to <session> — it starts after
 *   its current turn*, and a toast says it with Show. Only when there is no such session, or it cannot take
 *   messages — one Caprock did not start (rule 7), one no longer running
 *   here — does a new agent start, in a new worktree from the default branch
 *   fetched afresh (`POST /v1/agents`, `worktree_base`, `worktree_pull`); the
 *   confirm then says why before Confirm. Either way the message is
 *   Investigate's for the first failed job and the end of its log, every
 *   failed job by name, the commit, and the task: find the cause, fix it on
 *   a new branch, open a pull request, never push to the default branch.
 * - Re-run asks GitHub for that commit's failed jobs again
 *   (`POST /v1/sessions/{id}/ci/main/rerun`).
 *
 * Each asks once, naming who gets it (*Ask caprock to fix master’s CI? /
 * New agent to fix master’s CI? / Re-run? Confirm · Cancel*), then the line
 * says where it went / *fixing…* / *re-running…*. A fix stands per repository and failing
 * commit, so it is never started twice for one commit while its agent runs:
 * until GitHub shows new checks (another commit, or the checks running
 * again, and the line goes) or the agent's session ends. Kept per viewer in
 * memory and localStorage, so a tab switch or a reload keeps it.
 *
 * The same two stand beside a release build that stopped (owner, 2026-12-30):
 * `release` names the tag, Re-run asks for that tag's failed jobs (`POST
 * …/ci/release/rerun`), and Fix never moves the tag. Kept per tag and
 * attempt, so a build that stops again can be asked again.
 */
import { useContext, useEffect, useState } from 'react'
import { api, type CIJob, type CIState, type ReleaseCI, type SessionSummary, type SpawnRequest } from './api'
import { sendFromApp } from './appSend'
import { noteQueue } from './queuedMarks'
import { ciTone, investigateMessage, keyStep, NO_RUNNER_TITLE } from './ci'
import { AGENT_GRACE_MS, deliveryText, forceErrText, PROGRESS_MAX_MS, typeable } from './prforce'
import { releaseBuildChecks, type MainChecks } from './releasestatus'
import { PipelineHostContext } from './pipelineHost'
import { everyWhileVisible } from './visible'
import { sessionTitle } from './sidebar'
import { queueWhy, spawnInstead, WATCH_ONLY, type Ask } from './usePRForce'

export type MainAction = 'fix' | 'rerun'

/** What the line beside *master failed* offers: Fix on a real failure, Re-run on jobs GitHub gave no machine, else nothing. */
export function mainAction(m: MainChecks | undefined): MainAction | undefined {
  if (!m || !m.head) return undefined
  if (m.state === 'fail') {
    // A failure the squares draw, or one only a run's conclusion says.
    if (m.jobs.some((j) => j.state === 'fail') || !m.jobs.some((j) => j.state === 'norunner')) return 'fix'
    return 'rerun'
  }
  if (m.state === 'norunner') return 'rerun'
  return undefined
}

/** What a started action is doing, per repository and commit. */
export interface MainProgress {
  kind: MainAction
  /** When it began (unix ms). */
  at: number
  /** The fix's agent session, when the start said it. */
  to?: string
  /** The jobs a re-run asked for. */
  jobs?: number
  /** Which fix of this commit it is: a second one's worktree is `…-2`. */
  attempt?: number
  /** A fix typed into the session in front: what the line says (*Sent to caprock*). */
  text?: string
  /** …and that session's name. */
  name?: string
  /** …and its queued message's id while it waits for the session's turn to end. */
  pending?: number
}

/** The longest a fix says *fixing…* when nothing says its agent ended: an agent's fix and its pull request take a while. */
export const MAIN_FIX_MAX_MS = 3 * 3_600_000

const STORE_KEY = 'caprock.master-fix'
const progress = new Map<string, MainProgress>()
let loaded = false

function load() {
  if (loaded) return
  loaded = true
  try {
    const raw = JSON.parse(localStorage.getItem(STORE_KEY) || '{}') as Record<string, MainProgress>
    const now = Date.now()
    for (const [k, g] of Object.entries(raw)) if (g && typeof g.at === 'number' && now - g.at < MAIN_FIX_MAX_MS) progress.set(k, g)
  } catch { /* storage blocked: this window only */ }
}

function save() {
  try {
    const now = Date.now()
    const out: Record<string, MainProgress> = {}
    for (const [k, g] of progress) if (now - g.at < MAIN_FIX_MAX_MS) out[k] = g
    localStorage.setItem(STORE_KEY, JSON.stringify(out))
  } catch { /* storage blocked: this window only */ }
}

/** The key a commit's action is kept under: the repository and the whole commit. */
export function mainKey(root: string, head: string): string { return `${root}@${head}` }

/** Forgets every kept action: for tests. */
export function forgetMainProgress() {
  progress.clear()
  loaded = true
  try { localStorage.removeItem(STORE_KEY) } catch { /* nothing kept */ }
}

/**
 * Whether a started action still stands. A re-run: while the line still
 * says that commit failed, for PROGRESS_MAX_MS at most (the poll then shows
 * its checks running, and the line goes). A fix: until its agent's session
 * ended or is closed (a session not listed yet gets AGENT_GRACE_MS), or
 * MAIN_FIX_MAX_MS when nothing lists the sessions. A new commit on the
 * default branch is another key, so it never stands for it.
 */
export function mainProgressStands(g: MainProgress, now: number, to?: SessionSummary | null): boolean {
  if (g.kind === 'rerun') return now - g.at < PROGRESS_MAX_MS
  if (now - g.at > MAIN_FIX_MAX_MS) return false
  if (!g.to || to === undefined) return true
  if (to === null) return now - g.at < AGENT_GRACE_MS
  return to.status !== 'ended' && !to.detached
}

/** The worktree a fix starts in: `fix-master-a1f2189`, `-2` on a second fix of the same commit. */
export function mainWorktreeName(branch: string, head: string, attempt = 1): string {
  const b = branch.replace(/[^A-Za-z0-9._-]+/g, '-').replace(/^-+|-+$/g, '') || 'main'
  return `fix-${b}-${head.slice(0, 7)}${attempt > 1 ? `-${attempt}` : ''}`
}

/**
 * Fix's first message: Investigate's for the first failed job (its workflow,
 * step, link and the end of its log), then every failed job by name, the
 * commit, and the task — a new branch and a pull request, never a push to
 * the default branch. `here`: typed into the session in front, which works
 * wherever it is, so it is told to branch from origin afresh (in a worktree
 * of its own when its checkout holds other work); else a new agent, already
 * in a new worktree made from origin.
 */
export function mainFixMessage(o: { branch: string; head: string; repo?: string; runs: CIState['runs']; lines?: string[]; here?: boolean; tag?: string }): string {
  const failed: CIJob[] = o.runs.flatMap((r) => r.jobs).filter((j) => ciTone(j) === 'fail')
  const first = failed[0]
  const run = first ? o.runs.find((r) => r.id === first.run_id) : o.runs.find((r) => r.conclusion === 'failure' || r.conclusion === 'timed_out')
  const sha = o.head.slice(0, 7)
  const commit = o.repo ? `https://github.com/${o.repo}/commit/${o.head}` : undefined
  const where = { text: o.tag ? `the release build of ${o.tag}` : `${o.branch} at ${sha}`, url: run?.html_url ?? commit }
  const head = first
    ? investigateMessage({ where, workflow: run?.name, job: first, step: keyStep(first)?.name, lines: o.lines })
    : investigateMessage({ where, workflow: run?.name, job: { name: run?.name ?? 'its checks', html_url: run?.html_url } })
  const names = failed.length ? failed.map((j) => j.name) : (run ? [run.name] : [])
  return [
    head,
    '',
    `Failed on ${o.tag ? `tag ${o.tag}` : o.branch} at ${o.head}${commit ? ` (${commit})` : ''}: ${names.join(', ') || 'see the runs'}.`,
    o.here
      ? `Fetch origin and start a new branch from origin/${o.branch} (in a new git worktree if this checkout has uncommitted work or another branch in progress). Find the cause and fix it on that new branch (not ${o.branch}), run the checks locally, push that branch and open a pull request against ${o.branch}. Do not push to ${o.branch}.`
      : `You are in a new worktree made from origin/${o.branch}. Find the cause and fix it on a new branch (not ${o.branch}), run the checks locally, push that branch and open a pull request against ${o.branch}. Do not push to ${o.branch}.`,
    ...(o.tag ? [`Do not move or delete the tag ${o.tag}, and do not publish or delete a release: say what is needed to finish it.`] : []),
  ].join('\n')
}

/** Where a fix goes: typed into the session in front, or a new agent (with why, when there is a session in front). */
export type MainFixPlan = { mode: 'queue'; to: SessionSummary } | { mode: 'spawn'; instead?: string }

/**
 * Who Fix asks: the session whose panel the button is in, when Caprock can
 * type into it — one it started, still running here, an agent and not a
 * shell; else a new agent, saying why when there is a session in front
 * (rule 7: *This session was started outside Caprock, so Caprock can’t type
 * into it — start a new agent instead?*).
 */
export function mainFixPlan(s: SessionSummary | undefined, canControl: boolean): MainFixPlan {
  if (s && canControl && typeable(s)) return { mode: 'queue', to: s }
  return { mode: 'spawn', instead: spawnInstead(queueWhy(s, canControl)) }
}

export interface MainFixOptions {
  sessionId: string
  /** The session whose panel the button is in: Fix asks it when Caprock can type into it. */
  session?: SessionSummary
  /** The repository's folder: where a new agent's worktree is made. */
  root?: string
  /** owner/name, for the commit's link. */
  repo?: string
  main?: MainChecks
  /** The default branch's runs as last read (…/ci/main): the failed job and its log. */
  ci?: CIState
  /** The release build it is about instead of the default branch (`main` and `ci` are then not read; `branch` is where its fix goes). */
  release?: { ci: ReleaseCI; branch: string }
  /** Whether GitHub is connected, as the last answer said. */
  connected?: boolean
  /** May act: a paired device that may only watch may not. */
  canControl: boolean
  /** After an action went through: ask again sooner. */
  onDone?: () => void
}

/** The Release section's Fix and Re-run on the default branch: state, reasons, and doing them. */
export function useMainFix(o: MainFixOptions) {
  load()
  const { sessionId, session, root, repo, connected, canControl, onDone, release } = o
  const main = release ? releaseBuildChecks(release.ci, release.branch) : o.main
  const tag = release?.ci.tag
  const allRuns = release ? (release.ci.run ? [release.ci.run] : []) : o.ci?.runs ?? []
  const host = useContext(PipelineHostContext)
  const [confirm, setConfirm] = useState<MainAction>()
  const [busy, setBusy] = useState(false)
  // Why the last one did not go, said on the line: never silent.
  const [failed, setFailed] = useState<string>()
  const [, bump] = useState(0)
  const action = mainAction(main)
  const key = root && main?.head ? mainKey(root, tag ? `${tag}#${release?.ci.run?.id}.${release?.ci.run?.attempt ?? 1}` : main.head) : ''
  const sessionOf = (id: string): SessionSummary | null | undefined => {
    const own = session && id === session.session_id && session.status ? session : undefined
    return host.sessions ? host.sessions.find((x) => x.session_id === id) ?? own ?? null : own
  }
  const kept = key ? progress.get(key) : undefined
  const standing = (now: number): MainProgress | undefined => (kept && mainProgressStands(kept, now, kept.to ? sessionOf(kept.to) : undefined) ? kept : undefined)
  const plan = mainFixPlan(session, canControl)
  const why = (kind: MainAction): string => {
    if (!canControl) return WATCH_ONLY
    if (!main?.head) return 'The commit is not known yet.'
    if (kind === 'rerun') return connected === false ? 'Connect GitHub first.' : ''
    if (plan.mode === 'queue') return ''
    if (!host.onStartAgent) return 'An agent cannot be started from here.'
    if (!root) return 'This session has no folder to start an agent in.'
    return ''
  }
  const branch = main?.branch ?? 'the default branch'
  const sha = main?.sha ?? main?.head?.slice(0, 7) ?? ''
  // What failed, as every line names it: *master’s checks* on a commit, or
  // *v0.252.0’s build*.
  const name = tag ?? branch
  const what = tag ? `${tag}’s build` : `${branch}’s checks`
  const short = tag ? what : `${branch}’s CI`
  const on = tag ? '' : ` on ${sha}`
  const failedJobs = main?.failed.length ? ` (${main.failed.join(', ')})` : ''
  const target = plan.mode === 'queue' ? sessionTitle(plan.to) : ''
  const title = (kind: MainAction): string => kind === 'fix'
    ? plan.mode === 'queue'
      ? `Ask ${target} to find why ${what} failed${on}${failedJobs}, fix it on a new branch and open a pull request. It never pushes to ${branch}.`
      : `Start a new agent in a worktree from origin/${branch} to find why ${what} failed${on}${failedJobs}, fix it on a new branch and open a pull request. It never pushes to ${branch}.`
    : `${NO_RUNNER_TITLE} Run ${name}’s ${main?.failed.length === 1 ? 'job' : 'jobs'} GitHub gave no machine${on} again${failedJobs}: its failed jobs only. Needs the token’s Actions (write) permission.`
  const confirmText = (kind: MainAction): string => {
    if (kind === 'rerun') return `Re-run ${name}’s ${main?.failed.length === 1 ? 'job' : 'jobs'} GitHub gave no machine${on}?`
    if (plan.mode === 'queue') return `Ask ${target} to fix ${what}${on} on a new branch and open a pull request? It never pushes to ${branch}.`
    const lead = plan.instead ? `${plan.instead.replace(/ — start a new agent instead\?$/, '.')} ` : ''
    return `${lead}Start a new agent in a new worktree from origin/${branch} to fix ${what}${on} and open a pull request? It never pushes to ${branch}.`
  }
  // The question before Confirm, naming who gets it (owner, 2026-12-01).
  const ask = (kind: MainAction): Ask => {
    if (kind === 'rerun') return { lead: 'Re-run?' }
    if (plan.mode === 'queue') return { lead: 'Ask ', name: target, rest: ` to fix ${short}?` }
    return plan.instead ? { lead: plan.instead, wrap: true } : { lead: `New agent to fix ${short}?` }
  }
  // Where a fix went: the app's toast with Show (components/SentToast), else the plain one.
  const tell = (said: string, plain: string, to?: string) => {
    if (host.onSent) host.onSent(said, to)
    else host.onToast?.(plain)
  }
  // A fix queued for a busy session: its queue is asked every few seconds
  // until the message went in, then the line says it was sent.
  const pending = kept?.pending !== undefined && kept.to ? `${key}\0${kept.to}\0${kept.pending}` : ''
  useEffect(() => {
    if (!pending) return
    const [k, to, qid] = pending.split('\0') as [string, string, string]
    const id = Number(qid)
    let stop = false
    const check = async () => {
      let q
      try { q = await api.queue(to) } catch { return }
      if (stop) return
      noteQueue(q)
      const g = progress.get(k)
      if (!g || g.pending !== id) return
      if ((q.messages ?? []).some((m) => m.id === id)) return
      const name = g.name ?? 'the session'
      if ((q.undelivered ?? []).some((m) => m.id === id)) {
        progress.delete(k)
        setFailed(`Not delivered: ${name} ended before its turn did`)
      } else {
        progress.set(k, { ...g, pending: undefined, text: deliveryText(true, name) })
        tell(`Fix ${tag ?? branch}: ${deliveryText(true, name)}`, `${tag ?? branch}: ${deliveryText(true, name)}`, g.to)
      }
      save()
      bump((x) => x + 1)
    }
    const off = everyWhileVisible(() => { void check() }, 3_000)
    return () => { stop = true; off() }
  }, [pending]) // eslint-disable-line react-hooks/exhaustive-deps
  const run = async (kind: MainAction) => {
    setConfirm(undefined)
    setFailed(undefined)
    if (!main?.head || !key || busy) return
    const no = why(kind)
    if (no) { setFailed(`${kind === 'fix' ? `Fix ${name}` : `Re-run ${name}`}: ${no}`); return }
    if (progress.get(key) && standing(Date.now())) return
    setBusy(true)
    try {
      if (kind === 'rerun') {
        const r = tag ? await api.sessionCIReleaseRerun(sessionId, tag) : await api.sessionCIMainRerun(sessionId, main.head)
        progress.set(key, { kind, at: Date.now(), jobs: r.jobs })
      } else {
        const runs = allRuns
        const first = runs.flatMap((r) => r.jobs).find((j) => ciTone(j) === 'fail')
        let lines: string[] | undefined
        if (first) {
          try { lines = (await api.sessionCILog(sessionId, first.id, tag ? 'release' : 'main')).lines } catch { /* the job's link has it */ }
        }
        const attempt = (kept?.kind === 'fix' ? kept.attempt ?? 1 : 0) + 1
        if (plan.mode === 'queue') {
          // The chat field's own way: the session's chat shows the bubble at
          // once, with where it came from.
          const text = mainFixMessage({ branch, head: main.head, repo, runs, lines, here: true, tag })
          const res = await sendFromApp(plan.to.session_id, text, tag ? `from CI · Fix ${tag}` : `from CI · Fix ${branch} at ${sha}`)
          const said = deliveryText(res.sent, target)
          progress.set(key, { kind, at: Date.now(), to: plan.to.session_id, name: target, text: said, pending: res.sent ? undefined : res.queued?.id, attempt })
          tell(`Fix ${name}: ${said}`, `${name}: ${said}`, plan.to.session_id)
        } else {
          const text = mainFixMessage({ branch, head: main.head, repo, runs, lines, tag })
          const req: SpawnRequest = { cwd: root, worktree: mainWorktreeName(branch, main.head, attempt), worktree_base: branch, worktree_pull: true, prompt: text }
          const to = (await host.onStartAgent!(req, `${name} CI`, sessionId)) || undefined
          progress.set(key, { kind, at: Date.now(), to, attempt })
          tell(`Started a new agent: ${name} CI`, `Started an agent on ${tag ?? `${branch} at ${sha}`}`, to)
        }
      }
      save()
      bump((x) => x + 1)
      onDone?.()
    } catch (e) {
      const text = `${kind === 'fix' ? `Fix ${name}` : `Re-run ${name}`}: ${forceErrText(e)}`
      setFailed(text)
      host.onToast?.(text)
    } finally {
      setBusy(false)
    }
  }
  // On its own line under the words, not beside them: the question naming
  // its target, where the fix went, or why it did not go.
  const below = (now: number): boolean => {
    if (!action) return false
    const g = standing(now)
    if (g) return !!g.text
    return confirm === action || !!failed
  }
  return { action, confirm, setConfirm, busy, standing, why, title, confirmText, ask, run, name, what, plan, failed, below, active: (now: number) => !!standing(now) }
}
