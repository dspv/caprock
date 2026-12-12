/**
 * What the session deck's pull request rows say about a PR beyond its CI,
 * and the words of the force actions (owner, 2026-10-12, translated: "From
 * the PRs I want to see, for example, when there's a conflict, or that you
 * (an agent) are looking at it or fixing it — and if needed I want to FORCE
 * a fix or a check"). Pure: the deck draws and sends; this decides.
 * .ai/21-app.md § Session deck, PRs view.
 */
import { ApiError, type SessionPRLive, type SessionSummary } from './api'
import type { PRCheck, PullRequest } from './github'
import type { Dot } from './sidebar'
import { sessionTitle } from './sidebar'
import { sessionHealth } from './sessionLabels'

/** One word on the row, coloured: what stands between the PR and a merge. */
export type PRChipWord = 'conflict' | 'behind' | 'review' | 'draft'
export interface PRChip { word: PRChipWord; tone: 'fail' | 'warn' | 'muted'; title: string }

/**
 * The state chips of an open pull request, from what GitHub already said of
 * it (`mergeable`, `mergeable_state`, the review, the draft flag): conflict
 * (cannot merge: GitHub's mergeable false or state dirty), behind (GitHub's
 * own `behind`, which it reports when the base must be merged in first),
 * review (changes requested) and draft. GitHub still computing mergeability
 * (null, `unknown`) says nothing rather than guess.
 */
export function prChips(p: SessionPRLive): PRChip[] {
  const pr = p.live
  if (!pr || pr.state !== 'open') return []
  const out: PRChip[] = []
  const ms = (pr.mergeable_state ?? '').toLowerCase()
  const conflict = pr.mergeable === false || ms === 'dirty'
  if (conflict) out.push({ word: 'conflict', tone: 'fail', title: `GitHub says #${pr.number} cannot be merged as it is: it conflicts with ${pr.base || 'its base'}` })
  else if (ms === 'behind') out.push({ word: 'behind', tone: 'warn', title: `GitHub says ${pr.branch || 'the branch'} is behind ${pr.base || 'its base'}: the base must be merged in before it can merge` })
  if (pr.review === 'changes_requested') out.push({ word: 'review', tone: 'fail', title: 'A reviewer requested changes' })
  if (pr.draft) out.push({ word: 'draft', tone: 'muted', title: 'A draft: not ready for review' })
  return out
}

/**
 * What stands between an open PR and a merge, the most important first:
 * conflict, failed CI, behind, changes requested, draft. The row shows the
 * first alone (owner, 2026-10-13, translated: "I understand it could get
 * overloaded"); the rest go in its tooltip and the opened row.
 */
export type PRProblem = PRChipWord | 'ci' | 'norunner'
export function prProblems(p: SessionPRLive): PRProblem[] {
  const chips = prChips(p).map((c) => c.word)
  const out: PRProblem[] = []
  if (chips.includes('conflict')) out.push('conflict')
  if (p.live?.state === 'open' && p.live.checks.state === 'fail') out.push('ci')
  // A job GitHub never gave a machine: not the code's failure; a re-run is the fix.
  if (p.live?.state === 'open' && p.live.checks.state === 'no_runner') out.push('norunner')
  for (const w of ['behind', 'review', 'draft'] as const) if (chips.includes(w)) out.push(w)
  return out
}

/**
 * The row's one problem chip: the most important problem's, or none when
 * that is failed CI (the CI words already say "✗ failed at …"). `more` is
 * every other problem, for its tooltip.
 */
export function topChip(p: SessionPRLive): { chip?: PRChip; more: string[] } {
  const probs = prProblems(p)
  const chips = prChips(p)
  const top = probs[0]
  const words: Record<PRProblem, string> = { conflict: 'conflicts with the base', ci: 'CI failed', norunner: 'a job GitHub gave no machine', behind: 'behind the base', review: 'changes requested', draft: 'a draft' }
  return { chip: top && top !== 'ci' && top !== 'norunner' ? chips.find((c) => c.word === top) : undefined, more: probs.slice(1).map((w) => words[w]) }
}

/** The one-word actions beside the row's problem: conflict → Fix, failed CI → Fix and Re-run, a job given no runner → Re-run, behind → Update. */
export type QuickKind = 'conflict' | 'ci' | 'rerun' | 'update'
export function quickActions(p: SessionPRLive): QuickKind[] {
  const top = prProblems(p)[0]
  return top === 'conflict' ? ['conflict'] : top === 'ci' ? ['ci', 'rerun'] : top === 'norunner' ? ['rerun'] : top === 'behind' ? ['update'] : []
}
export const QUICK_LABEL: Record<QuickKind, string> = { conflict: 'Fix', ci: 'Fix', rerun: 'Re-run', update: 'Update' }

/**
 * Whether anything is on an open PR, in one word (owner, 2026-10-13,
 * translated: "I want to see whether it's in the plan or in work"), the
 * first that holds: *in work* — an agent on its branch working, or an
 * action Caprock started still running; *waiting* — an agent on its branch
 * asks you; *queued* — a message queued for an agent on it, or GitHub's
 * auto-merge on. Nothing when nobody is on it. The agent's initial goes
 * beside the word, so its own mark never says the same thing twice.
 */
export interface PRStatus { word: 'in work' | 'waiting' | 'queued'; agent?: PRAgent; title: string }
export function prStatus(p: SessionPRLive, agents: PRAgent[], progress: PRProgress | undefined, queued: number): PRStatus | undefined {
  const live = p.live
  if (!live || live.state !== 'open') return undefined
  const fixing = agents.find((a) => a.word === 'fixing')
  if (fixing || progress) return { word: 'in work', agent: fixing ?? agents[0], title: [progress?.text, ...agents.map((a) => a.title)].filter(Boolean).join('\n') }
  const waiting = agents.find((a) => a.word === 'waiting')
  if (waiting) return { word: 'waiting', agent: waiting, title: agents.map((a) => a.title).join('\n') }
  if (queued > 0 || live.auto_merge) {
    const why = [queued > 0 ? `${queued} ${queued === 1 ? 'message' : 'messages'} queued for an agent on it` : '', live.auto_merge ? 'GitHub’s auto-merge is on: it merges once the checks and reviews allow' : ''].filter(Boolean)
    return { word: 'queued', agent: agents[0], title: why.join('\n') }
  }
  return undefined
}

/**
 * The queued messages that are about a PR: every one queued for an agent on
 * its branch, and those queued elsewhere that name its link (a Fix CI sent
 * to the session in front).
 */
export function queuedFor(p: SessionPRLive, agents: PRAgent[], queues: Record<string, { text: string }[]>): number {
  const on = new Set(agents.map((a) => a.session.session_id))
  const url = p.live?.url || p.url
  let n = 0
  for (const [id, msgs] of Object.entries(queues)) n += on.has(id) ? msgs.length : msgs.filter((m) => !!url && m.text.includes(url)).length
  return n
}

export function hasConflict(p: SessionPRLive): boolean { return prChips(p).some((c) => c.word === 'conflict') }
export function isBehind(p: SessionPRLive): boolean { return prChips(p).some((c) => c.word === 'behind') }

/** A checkout of the session's project and the live agents in it, as the sidebar knows them. */
export interface DeckWorktree {
  branch: string
  path: string
  agents: { session: SessionSummary; dot: Dot }[]
}

/** An agent on a PR's branch, with the word its mark says. */
export interface PRAgent { session: SessionSummary; word: 'fixing' | 'waiting' | 'idle'; initial: string; title: string }

/** The word for an agent on the branch: fixing while it works, waiting while it waits on you, else idle. */
export function agentWord(dot: Dot): PRAgent['word'] {
  return dot === 'working' || dot === 'looping' ? 'fixing' : dot === 'waiting' ? 'waiting' : 'idle'
}

/**
 * The live agent sessions whose checkout is on the PR's head branch: who is
 * on it. Shells and ended sessions are not; the branch is the checkout's own
 * (the sidebar's worktree row), so a session in another clone of the same
 * name is not counted.
 */
export function prAgents(branch: string | undefined, worktrees: DeckWorktree[] | undefined): PRAgent[] {
  if (!branch || !worktrees) return []
  const out: PRAgent[] = []
  for (const w of worktrees) {
    if (w.branch !== branch) continue
    for (const a of w.agents) {
      if (a.session.status === 'ended' || a.session.kind === 'shell') continue
      const name = sessionTitle(a.session)
      const word = agentWord(a.dot)
      out.push({ session: a.session, word, initial: (name.trim()[0] ?? '?').toUpperCase(), title: `${name} — ${word} on ${branch}${a.session.owned ? '' : '\nNot started by Caprock: watched, never typed into'}` })
    }
  }
  // The one working first, then the one waiting on you.
  const rank = { fixing: 0, waiting: 1, idle: 2 }
  return out.sort((a, b) => rank[a.word] - rank[b.word])
}

/** The checkout on the PR's branch, if the project has one. */
export function branchWorktree(branch: string | undefined, worktrees: DeckWorktree[] | undefined): DeckWorktree | undefined {
  return branch ? worktrees?.find((w) => w.branch === branch) : undefined
}

/** An agent Caprock may type into: one it started, still running here (rule 7). */
export function typeable(s: SessionSummary): boolean {
  return s.owned && s.status !== 'ended' && !s.detached && s.kind !== 'shell'
}

/** The worktree name a new agent fixing PR #n gets: its branch is caprock/<name>, at the PR's head. */
export function fixWorktreeName(n: number): string { return `pr-${n}-fix` }

/** Where a pushed fix goes: the PR's head branch, whatever the local branch is called. */
function pushLine(pr: Pick<PullRequest, 'branch'>, fresh: boolean): string {
  return fresh && pr.branch
    ? `Push to the pull request's branch: git push origin HEAD:${pr.branch}`
    : `Push to ${pr.branch ? `the pull request's branch, ${pr.branch}` : 'the same branch'}.`
}

/**
 * The message Fix conflict with agent sends: merge the base in, resolve,
 * check, push. `fresh` is a new worktree at the PR's head, whose local
 * branch is not the PR's: the push names the remote branch. `elsewhere` is
 * a session whose checkout is on another branch: it is told to move first.
 */
export function fixConflictMessage(pr: Pick<PullRequest, 'number' | 'title' | 'url' | 'base' | 'branch'>, fresh = false, elsewhere = false): string {
  const base = pr.base || 'main'
  return [
    `Pull request #${pr.number}${pr.title ? ` "${pr.title}"` : ''} (${pr.url}) has merge conflicts with ${base}.`,
    // Sent to the session in front, whose checkout may be on another branch.
    ...(elsewhere && pr.branch ? [`Work on its branch, ${pr.branch}: switch to the checkout that has it (git worktree list), or check it out, before merging.`] : []),
    `Fetch, then merge origin/${base} into this branch (git fetch origin && git merge origin/${base}), resolve the conflicts keeping both sides' intent, run the project's checks, and commit the merge.`,
    pushLine(pr, fresh),
  ].join('\n')
}

/**
 * The message Fix CI with agent sends when no job failed in the run read —
 * a flaky check, or one the user wants looked at anyway. A failed job sends
 * Investigate's message instead (investigateMessage), with its log.
 */
export function fixCIMessage(pr: Pick<PullRequest, 'number' | 'title' | 'url' | 'branch'>, fresh = false): string {
  return [
    `Look at the CI of pull request #${pr.number}${pr.title ? ` "${pr.title}"` : ''} (${pr.url}/checks).`,
    'Its checks have been unreliable: find the flaky or failing part (read the runs with gh run list / gh run view --log-failed), fix the cause rather than retrying, and run the checks locally.',
    pushLine(pr, fresh),
  ].join('\n')
}

/**
 * The failed checks that are not GitHub Actions jobs (owner, 2026-12-12:
 * Cloudflare Pages failed a PR as a commit status; the panel said *1 failed*
 * and Fix CI could only send the flaky-check message): a commit status or a
 * check run another app made — Cloudflare Pages, Vercel, Netlify. No job log
 * of theirs is read; their reason and link come with the checks.
 */
export function externalFailed(items: PRCheck[]): PRCheck[] {
  return items.filter((c) => c.state === 'fail' && !c.job_id && !c.no_runner)
}

const isCloudflare = (c: PRCheck) => /cloudflare/i.test(`${c.name} ${c.log_url ?? c.url ?? ''}`)

/** One external check in the agent's words: *Cloudflare Pages — Build failed. Its build log: <link>* */
function externalLine(c: PRCheck): string {
  const log = c.log_url || c.url
  return `${c.name}${c.description ? ` — ${c.description}` : ''}${log ? `. Its build log: ${log}` : ''}`
}

/**
 * The message Fix CI with agent sends when the failed checks are external
 * ones: which, why each says it failed, and where its log is. Caprock never
 * reads those services (rule 4); the agent opens the link itself — for
 * Cloudflare Pages it may need wrangler or the dashboard, since the link is
 * a dashboard page.
 */
export function externalFixMessage(pr: Pick<PullRequest, 'number' | 'title' | 'url' | 'branch'>, ext: PRCheck[], fresh = false): string {
  return [
    `CI failed on pull request #${pr.number}${pr.title ? ` "${pr.title}"` : ''} (${pr.url}) in ${ext.length === 1 ? 'a check' : 'checks'} outside GitHub Actions:`,
    ...ext.map((c) => `- ${externalLine(c)}`),
    ...(ext.some(isCloudflare) ? ['The Cloudflare Pages log is on Cloudflare: open the link, or read the deployment with `npx wrangler pages deployment list` (its build log is in the Cloudflare dashboard) if the page needs a sign-in.'] : []),
    'Read its build log, reproduce the build locally with the same command, fix the cause, and run the project\'s checks.',
    pushLine(pr, fresh),
  ].join('\n')
}

/** The external failures added under a failed job's message, so the agent knows of them too. */
export function externalAlso(ext: PRCheck[]): string {
  return ext.length ? `\nAlso failed outside GitHub Actions:\n${ext.map((c) => `- ${externalLine(c)}`).join('\n')}` : ''
}

/** A force action's failure in a line, with the permission GitHub asked for. */
export function forceErrText(e: unknown): string {
  if (e instanceof ApiError) {
    const b = e.body as { error?: string | { message?: string }; needs?: string[] } | undefined
    // An error given as an object says its message, never "[object Object]".
    const said = typeof b?.error === 'object' ? b.error?.message : b?.error
    const head = said || e.message
    return b?.needs?.length ? `${head} Needs the token's ${b.needs.join(' or ')}.` : head
  }
  return e instanceof Error ? e.message : String(e)
}

/** "re-running 3 jobs…", "re-running 1 job…". */
export function rerunText(jobs: number): string {
  return jobs > 0 ? `re-running ${jobs} ${jobs === 1 ? 'job' : 'jobs'}…` : 're-running…'
}

/** What a PR row is doing after a force action, until GitHub shows it done. */
export interface PRProgress {
  kind: 'agent' | 'rerun' | 'update'
  text: string
  at: number
  /** The head when it began: an update or the agent's push moves it. */
  head?: string
  /** An agent's fix: what it was asked to fix. */
  problem?: 'conflict' | 'ci'
  /** An agent's fix: the checks' state when it was asked; a re-run changes it. */
  checks?: string
  /** An agent's fix: the session it went to, when known (typed into, or the one started). */
  to?: string
  /** An agent's fix queued for a busy session (ADR-053): the queued message's id while it waits for that session's turn to end. */
  pending?: number
  /** An agent's fix: the name of the session it went to, as the row and toast say it. */
  name?: string
  /** An agent's fix that started a new agent (`to` is its session when the start said it). */
  spawned?: boolean
}

/**
 * What a fix's row and toast say once the queue answered, naming the session
 * (owner, 2026-12-01: a Resolve conflict queued for a busy session "really
 * doesn't send anything" — it went in seconds later, at that session's next
 * turn, and nothing said so; 2026-12-02, translated: "Fix CI → Confirm:
 * nothing happens, I see nothing"). *Sent to caprock* when it was typed in,
 * *Sent to caprock — it starts after its current turn* while it waits.
 */
export function deliveryText(sent: boolean, name: string): string {
  return sent ? `Sent to ${name}` : `Sent to ${name} — it starts after its current turn`
}

/**
 * A fix's result line in the cockpit (components/CockpitCI): where it went
 * (deliveryText), or *Started a new agent: #1042 CI* when it started one.
 */
export function resultText(g: Pick<PRProgress, 'text' | 'spawned' | 'name'>): string {
  return g.spawned ? `Started a new agent: ${g.name ?? 'a new agent'}` : g.text
}

/** How long a progress line stays at most when nothing tells it is done. */
export const PROGRESS_MAX_MS = 4 * 60_000

/** How long a fix's agent may be unlisted, or not yet at work, before its progress line goes. */
export const AGENT_GRACE_MS = 30_000

/** How long a fix's result line stays at least, while the CI it was asked about is unchanged and its session lives. */
export const RESULT_MS = 2 * 60_000

/**
 * Whether the failure a fix was asked about is still the one GitHub shows:
 * the pull request open, its head unmoved, and the conflict still there or
 * its checks in the state they were in when it was asked.
 */
export function sameFailure(g: PRProgress, p: SessionPRLive): boolean {
  const live = p.live
  if (!live) return true
  if (live.state !== 'open' || (!!g.head && live.head_sha !== g.head)) return false
  if (g.problem === 'conflict' && !hasConflict(p)) return false
  if (g.problem === 'ci' && g.checks !== undefined && live.checks.state !== g.checks) return false
  return true
}

/**
 * Whether a fix was already sent for the failure the pull request shows now:
 * its button then says *Sent*, disabled, so a second click does not ask
 * twice (owner, 2026-12-02), until the CI state changes — a push, a re-run,
 * the conflict gone. A message still queued for a session that ended was not
 * sent (its line says *Not delivered*).
 */
export function sentFor(g: PRProgress | undefined, p: SessionPRLive, to?: SessionSummary | null): boolean {
  if (!g || g.kind !== 'agent') return false
  if (g.pending !== undefined && to && (to.status === 'ended' || to.detached)) return false
  return sameFailure(g, p)
}

/**
 * Whether a progress line still stands: a re-run until the checks run again,
 * an update until the head moves; any after PROGRESS_MAX_MS. An agent's fix
 * while the problem it was asked about is still there — the head unmoved,
 * the conflict not gone, the checks not re-run — and its agent is alive and
 * at work (owner, 2026-11-29, translated: "it still says 'agent fixing…'
 * although I already closed that session"). `to` is that agent as the
 * sessions list has it: null when it is not listed (closed), undefined when
 * the fix did not record one or no list is at hand — then any agent on the
 * branch at work keeps it. An unlisted agent is given AGENT_GRACE_MS to show
 * up; one listed, or none recorded, keeps the line RESULT_MS at least, so
 * where the fix went is there to be read (owner, 2026-12-02).
 */
export function progressStands(g: PRProgress, p: SessionPRLive, agents: PRAgent[], now: number, to?: SessionSummary | null): boolean {
  // Queued and not typed in yet: it stands, however long the turn takes,
  // until it goes in or its session does.
  if (g.pending !== undefined) return !(to && (to.status === 'ended' || to.detached))
  if (now - g.at > PROGRESS_MAX_MS) return false
  const live = p.live
  if (!live) return true
  const moved = !!g.head && live.head_sha !== g.head
  if (g.kind === 'rerun') return live.checks.state !== 'pending' || now - g.at < 5_000
  if (g.kind === 'update') return !moved
  // An agent: until it pushed, the problem went, or its session did.
  if (!sameFailure(g, p)) return false
  const young = now - g.at < AGENT_GRACE_MS
  const shown = now - g.at < RESULT_MS
  if (g.to && to !== undefined) {
    if (to === null) return young
    if (to.status === 'ended' || to.detached) return false
    const h = sessionHealth(to)
    return shown || h === 'working' || h === 'looping'
  }
  return shown || agents.some((a) => a.word === 'fixing')
}
