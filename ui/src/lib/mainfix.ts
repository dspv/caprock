/**
 * The one action beside *master failed* in the cockpit's Release section
 * (owner, 2026-11-30, translated: "master checks failed — maybe add a Fix
 * like we have in CI, a button or a link?"): **Fix** when a job of the
 * default branch's newest runs really failed, **Re-run** when none did but
 * GitHub gave one no machine, nothing while they run, queued or green. They
 * are the pull request row's Fix CI and Re-run (lib/usePRForce) for a commit
 * with no pull request:
 *
 * - Fix starts a new agent — never typed into a session (rule 7) — in a new
 *   worktree from the default branch fetched afresh (`POST /v1/agents`,
 *   `worktree_base`, `worktree_pull`), with Investigate's message for the
 *   first failed job and the end of its log, every failed job by name, the
 *   commit, and the task: find the cause, fix it on a new branch, open a
 *   pull request, never push to the default branch.
 * - Re-run asks GitHub for that commit's failed jobs again
 *   (`POST /v1/sessions/{id}/ci/main/rerun`).
 *
 * Each asks once (*Fix master? / Re-run? Confirm · Cancel*), then the
 * line says *fixing…* / *re-running…*. A fix stands per repository and failing
 * commit, so it is never started twice for one commit while its agent runs:
 * until GitHub shows new checks (another commit, or the checks running
 * again, and the line goes) or the agent's session ends. Kept per viewer in
 * memory and localStorage, so a tab switch or a reload keeps it.
 */
import { useContext, useState } from 'react'
import { api, type CIJob, type CIState, type SessionSummary, type SpawnRequest } from './api'
import { ciTone, investigateMessage, keyStep, NO_RUNNER_TITLE } from './ci'
import { AGENT_GRACE_MS, forceErrText, PROGRESS_MAX_MS } from './prforce'
import type { MainChecks } from './releasestatus'
import { PipelineHostContext } from './pipelineHost'
import { WATCH_ONLY } from './usePRForce'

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
 * the default branch.
 */
export function mainFixMessage(o: { branch: string; head: string; repo?: string; runs: CIState['runs']; lines?: string[] }): string {
  const failed: CIJob[] = o.runs.flatMap((r) => r.jobs).filter((j) => ciTone(j) === 'fail')
  const first = failed[0]
  const run = first ? o.runs.find((r) => r.id === first.run_id) : o.runs.find((r) => r.conclusion === 'failure' || r.conclusion === 'timed_out')
  const sha = o.head.slice(0, 7)
  const commit = o.repo ? `https://github.com/${o.repo}/commit/${o.head}` : undefined
  const where = { text: `${o.branch} at ${sha}`, url: run?.html_url ?? commit }
  const head = first
    ? investigateMessage({ where, workflow: run?.name, job: first, step: keyStep(first)?.name, lines: o.lines })
    : investigateMessage({ where, workflow: run?.name, job: { name: run?.name ?? 'its checks', html_url: run?.html_url } })
  const names = failed.length ? failed.map((j) => j.name) : (run ? [run.name] : [])
  return [
    head,
    '',
    `Failed on ${o.branch} at ${o.head}${commit ? ` (${commit})` : ''}: ${names.join(', ') || 'see the runs'}.`,
    `You are in a new worktree made from origin/${o.branch}. Find the cause and fix it on a new branch (not ${o.branch}), run the checks locally, push that branch and open a pull request against ${o.branch}. Do not push to ${o.branch}.`,
  ].join('\n')
}

export interface MainFixOptions {
  sessionId: string
  /** The repository's folder: where the fix's worktree is made. */
  root?: string
  /** owner/name, for the commit's link. */
  repo?: string
  main?: MainChecks
  /** The default branch's runs as last read (…/ci/main): the failed job and its log. */
  ci?: CIState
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
  const { sessionId, root, repo, main, ci, connected, canControl, onDone } = o
  const host = useContext(PipelineHostContext)
  const [confirm, setConfirm] = useState<MainAction>()
  const [busy, setBusy] = useState(false)
  const [, bump] = useState(0)
  const action = mainAction(main)
  const key = root && main?.head ? mainKey(root, main.head) : ''
  const sessionOf = (id: string): SessionSummary | null | undefined => (host.sessions ? host.sessions.find((x) => x.session_id === id) ?? null : undefined)
  const kept = key ? progress.get(key) : undefined
  const standing = (now: number): MainProgress | undefined => (kept && mainProgressStands(kept, now, kept.to ? sessionOf(kept.to) : undefined) ? kept : undefined)
  const why = (kind: MainAction): string => {
    if (!canControl) return WATCH_ONLY
    if (!main?.head) return 'The commit is not known yet.'
    if (kind === 'rerun') return connected === false ? 'Connect GitHub first.' : ''
    if (!host.onStartAgent) return 'An agent cannot be started from here.'
    if (!root) return 'This session has no folder to start an agent in.'
    return ''
  }
  const branch = main?.branch ?? 'the default branch'
  const sha = main?.sha ?? main?.head?.slice(0, 7) ?? ''
  const title = (kind: MainAction): string => kind === 'fix'
    ? `Start a new agent in a worktree from origin/${branch} to find why ${branch}’s checks failed on ${sha}${main?.failed.length ? ` (${main.failed.join(', ')})` : ''}, fix it on a new branch and open a pull request. It never pushes to ${branch}.`
    : `${NO_RUNNER_TITLE} Run ${branch}’s ${main?.failed.length === 1 ? 'job' : 'jobs'} GitHub gave no machine on ${sha} again${main?.failed.length ? ` (${main.failed.join(', ')})` : ''}: its failed jobs only. Needs the token’s Actions (write) permission.`
  const confirmText = (kind: MainAction): string => kind === 'fix'
    ? `Start a new agent in a new worktree from origin/${branch} to fix ${branch}’s checks on ${sha} and open a pull request? It never pushes to ${branch}.`
    : `Re-run ${branch}’s ${main?.failed.length === 1 ? 'job' : 'jobs'} GitHub gave no machine on ${sha}?`
  const run = async (kind: MainAction) => {
    setConfirm(undefined)
    if (!main?.head || !key || why(kind) || busy) return
    if (progress.get(key) && standing(Date.now())) return
    setBusy(true)
    try {
      if (kind === 'rerun') {
        const r = await api.sessionCIMainRerun(sessionId, main.head)
        progress.set(key, { kind, at: Date.now(), jobs: r.jobs })
      } else {
        const runs = ci?.runs ?? []
        const failed = runs.flatMap((r) => r.jobs).find((j) => ciTone(j) === 'fail')
        let lines: string[] | undefined
        if (failed) {
          try { lines = (await api.sessionCILog(sessionId, failed.id, 'main')).lines } catch { /* the job's link has it */ }
        }
        const text = mainFixMessage({ branch, head: main.head, repo, runs, lines })
        const attempt = (kept?.kind === 'fix' ? kept.attempt ?? 1 : 0) + 1
        const req: SpawnRequest = { cwd: root, worktree: mainWorktreeName(branch, main.head, attempt), worktree_base: branch, worktree_pull: true, prompt: text }
        const to = (await host.onStartAgent!(req, `${branch} CI`, sessionId)) || undefined
        progress.set(key, { kind, at: Date.now(), to, attempt })
        host.onToast?.(`Started an agent on ${branch} at ${sha}`)
      }
      save()
      bump((x) => x + 1)
      onDone?.()
    } catch (e) {
      host.onToast?.(`${kind === 'fix' ? `Fix ${branch}` : `Re-run ${branch}`}: ${forceErrText(e)}`)
    } finally {
      setBusy(false)
    }
  }
  return { action, confirm, setConfirm, busy, standing, why, title, confirmText, run, branch, active: (now: number) => !!standing(now) }
}
