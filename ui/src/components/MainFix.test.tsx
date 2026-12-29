/**
 * The one action beside *master failed* in the Release section (owner,
 * 2026-11-30, translated: "master checks failed — maybe add a Fix like we
 * have in CI, a button or a link?"): Fix on a real failure, Re-run on jobs
 * GitHub gave no machine, nothing while running, queued or green; each asks
 * once, then says what it is doing, never twice for one failing commit.
 */
import { act, fireEvent, render, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type SessionSummary, type SpawnRequest } from '@/lib/api'
import { forgetAppSends, onAppSend, originOf, type AppSendEvent } from '@/lib/appSend'
import { forgetDeckAnswers, writeDeck } from '@/lib/deckCache'
import { forgetMainProgress, mainAction, mainFixMessage, mainFixPlan, mainProgressStands, mainWorktreeName, MAIN_FIX_MAX_MS } from '@/lib/mainfix'
import { mainChecks } from '@/lib/releasestatus'
import { PipelineHostContext, type PipelineHost } from '@/lib/pipelineHost'
import { FoldCtx } from './Cockpit'
import { CockpitRelease, workRepoKey } from './ReleasePlan'

const now = Date.now()
const SPEND = { cost_usd: 0, sessions: 0, live: 0, agents: [] }
const FLOW = { counts: {}, days: 14, merged: 1, ttm_count: 0, release_lag_count: 0, cost_usd: 0 }
const ROOT = '/w/app'
const HEAD = 'a1f2189d4c0ffee0000000000000000000000000'
const rel = (tag: string, ago: number) => ({ tag, published_at: now - ago, assets: 23, prs: [], cost_usd: 0, sessions: 0 })
const job = (id: number, name: string, status: string, conclusion?: string, more: object = {}) => ({ id, run_id: 1, name, status, conclusion, labels: [], steps: [], ...more })
type Job = ReturnType<typeof job>
const mainCI = (state: string, jobs: Job[], head = HEAD) => ({ repo: 'acme/app', head_sha: head, branch: 'master', state,
  runs: [{ id: 1, name: 'ci', status: state === 'running' ? 'in_progress' : 'completed', conclusion: state === 'running' ? undefined : 'failure', html_url: 'https://github.com/acme/app/actions/runs/1', created_at: now - 590_000, jobs }],
  runner_ms: 0, by_os: [], at: now })
const FAILED = [job(1, 'lint', 'completed', 'success'), job(2, 'race (windows-latest)', 'completed', 'failure', { html_url: 'https://github.com/acme/app/actions/runs/1/job/2' }), job(3, 'e2e', 'completed', 'failure')]
const NORUNNER = [job(1, 'lint', 'completed', 'success'), job(5, 'go (macos-latest)', 'completed', 'failure', { no_runner: true })]

function seed(state: string, jobs: Job[], head = HEAD) {
  writeDeck(`stats:${ROOT}`, { connected: true, repo: 'acme/app', fetched_at: now, read_at: now,
    prs: [{ number: 1031, url: 'https://github.com/acme/app/pull/1031', title: 'fix: a thing', state: 'merged', created_at: now - 7_200_000, merged_at: now - 600_000 }],
    board: { cards: [{ number: 1031, stage: 'merged', spend: SPEND }], releases: [rel('v0.190.0', 86_400_000)], flow: FLOW, ships_by: 'release', default_branch: 'master' } })
  writeDeck(workRepoKey(ROOT), { root: ROOT, name: 'app', remote: 'acme/app', via_session: 's1', live: 1, tags: { last: { name: 'v0.190.0', at: now - 3_600_000 }, gaps: 0 },
    unreleased: { ref: 'origin/master', items: ['a'], count: 1, kinds: { Fixed: 1 } } })
  writeDeck(`main:${ROOT}`, { connected: true, repo: 'acme/app', branch: 'master', ci: mainCI(state, jobs, head) })
}

const asked: { url: string; body?: string }[] = []
beforeEach(() => {
  asked.length = 0
  forgetMainProgress()
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    asked.push({ url, body: typeof init?.body === 'string' ? init.body : undefined })
    const ok = (b: unknown) => Promise.resolve(new Response(JSON.stringify(b), { status: 200, headers: { 'content-type': 'application/json' } }))
    if (url.includes('/ci/main/rerun')) return ok({ ok: true, mode: 'failed', runs: 1, jobs: 1 })
    if (url.includes('/ci/jobs/2/log')) return ok({ lines: ['--- FAIL: TestRace (0.02s)', '    race detected'] })
    // Everything else: never answers; what is drawn is what was kept.
    return new Promise<Response>(() => {})
  }))
})
afterEach(() => { forgetDeckAnswers(); forgetMainProgress(); forgetAppSends(); localStorage.clear(); vi.unstubAllGlobals(); vi.restoreAllMocks() })

function draw(host: PipelineHost = {}, session?: SessionSummary) {
  return render(
    <PipelineHostContext.Provider value={host}>
      <FoldCtx.Provider value={{ full: true, toggle: () => {} }}>
        <CockpitRelease sessionId="s1" repoRoot={ROOT} session={session} />
      </FoldCtx.Provider>
    </PipelineHostContext.Provider>,
  )
}
const words = () => document.querySelector('[data-release-stage-words]')!
const action = () => document.querySelector<HTMLButtonElement>('[data-release-main-action]')
const front = (over: Partial<SessionSummary> = {}) => ({ session_id: 's1', name: 'caprock', owned: true, status: 'active', kind: 'agent', cwd: ROOT, repo_root: ROOT, ...over }) as SessionSummary

describe('the action beside master failed', () => {
  // Owner, 2026-12-01 (translated): "master failed — I pressed the button, I
  // don't see the message, a NEW session opened … it must be fixed in the
  // same session".
  it('Fix goes to the session in front: asks it by name, queues one message the chat field’s way, spawns nothing, says where it went', async () => {
    seed('fail', FAILED)
    const onStartAgent = vi.fn(async () => 'fixer')
    const onToast = vi.fn()
    const events: AppSendEvent[] = []
    onAppSend('s1', (e) => events.push(e))
    const send = vi.spyOn(api, 'queueSend').mockResolvedValue({ sent: false, queued: { id: 88 }, queue: { session_id: 's1', messages: [], waiting: 'turn' } } as never)
    let waiting = true
    vi.spyOn(api, 'queue').mockImplementation(async () => ({ session_id: 's1', waiting: 'turn', messages: waiting ? [{ id: 88 }] : [] }) as never)
    const s = front()
    draw({ onStartAgent, onToast, sessions: [s] }, s)
    const fix = action()!
    expect(fix).toBeEnabled()
    expect(fix.getAttribute('title')).toMatch(/^Ask caprock to find why master’s checks failed on a1f2189 \(race \(windows-latest\), e2e\), fix it on a new branch and open a pull request\. It never pushes to master\.$/)
    fireEvent.click(fix)
    // The question names the session, on its own line; the squares stay.
    const ask = document.querySelector('[data-release-main-line] [data-release-main-confirm="fix"]')!
    expect(ask).toHaveTextContent(/^Ask caprock to fix master’s CI\?CancelConfirm$/)
    expect(ask.querySelector('[data-ask-name]')).toHaveTextContent('caprock')
    expect(words().querySelector('[data-check-squares]')).not.toBeNull()
    await act(async () => { fireEvent.click(document.querySelector('[data-release-main-confirm-yes]')!) })
    await waitFor(() => expect(document.querySelector('[data-release-main-progress="fix"]')).toHaveTextContent(/^Sent to caprock — it starts after its current turn$/))
    expect(onStartAgent).not.toHaveBeenCalled()
    expect(send).toHaveBeenCalledTimes(1)
    expect(send.mock.calls[0]![0]).toBe('s1')
    const text = send.mock.calls[0]![1]
    expect(text).toMatch(/^CI failed on master at a1f2189/)
    expect(text).toContain('race detected')
    expect(text).toMatch(/start a new branch from origin\/master.*push that branch and open a pull request against master\. Do not push to master\.$/s)
    // The chat is told at once, with where it came from.
    expect(events.map((e) => e.phase)).toEqual(['sending', 'done'])
    expect(originOf('s1', text)).toBe('from CI · Fix master at a1f2189')
    expect(onToast).toHaveBeenCalledWith('master: Sent to caprock — it starts after its current turn')
    // The Fix is not offered again for this commit.
    expect(action()).toBeNull()
    // The turn ended and the daemon typed it in.
    waiting = false
    await waitFor(() => expect(document.querySelector('[data-release-main-progress="fix"]')).toHaveTextContent(/^Sent to caprock$/), { timeout: 5_000 })
    expect(send).toHaveBeenCalledTimes(1)
  })

  // Owner, 2026-12-02: "Fix CI → Confirm: nothing happens". In the app the
  // toast says it with Show, which brings that session forward.
  it('in the app: the toast names where it went and the session to show', async () => {
    seed('fail', FAILED)
    vi.spyOn(api, 'queueSend').mockResolvedValue({ sent: true, queue: { session_id: 's1', messages: [], waiting: '' } } as never)
    const onSent = vi.fn()
    const onToast = vi.fn()
    const s = front()
    draw({ onStartAgent: vi.fn(), onToast, onSent, sessions: [s] }, s)
    fireEvent.click(action()!)
    await act(async () => { fireEvent.click(document.querySelector('[data-release-main-confirm-yes]')!) })
    await waitFor(() => expect(document.querySelector('[data-release-main-progress="fix"]')).toHaveTextContent(/^Sent to caprock$/))
    expect(document.querySelector('[data-release-main-progress="fix"]')).toHaveClass('text-ok')
    expect(onSent).toHaveBeenCalledWith('Fix master: Sent to caprock', 's1')
    expect(onToast).not.toHaveBeenCalled()
  })

  it('a session Caprock did not start is never typed into: the confirm says so before Confirm, and a new agent starts', async () => {
    seed('fail', FAILED)
    const send = vi.spyOn(api, 'queueSend')
    const onStartAgent = vi.fn(async (_req: SpawnRequest) => 'fixer')
    const s = front({ owned: false })
    draw({ onStartAgent, sessions: [s, { session_id: 'fixer', status: 'active' } as SessionSummary] }, s)
    fireEvent.click(action()!)
    const ask = document.querySelector('[data-release-main-confirm="fix"]')!
    expect(ask.querySelector('[data-release-main-confirm-text]')).toHaveTextContent(/^This session was started outside Caprock, so Caprock can’t type into it — start a new agent instead\?$/)
    expect(ask.querySelector('[data-release-main-confirm-text]')!.getAttribute('title')).toMatch(/^This session was started outside Caprock, so Caprock can’t type into it\. Start a new agent in a new worktree from origin\/master/)
    await act(async () => { fireEvent.click(document.querySelector('[data-release-main-confirm-yes]')!) })
    await waitFor(() => expect(document.querySelector('[data-release-main-progress="fix"]')).toHaveTextContent(/^fixing…$/))
    expect(send).not.toHaveBeenCalled()
    expect(onStartAgent).toHaveBeenCalledTimes(1)
    expect(onStartAgent.mock.calls[0]![0]).toMatchObject({ cwd: ROOT, worktree: 'fix-master-a1f2189', worktree_base: 'master', worktree_pull: true })
  })

  it('no session in front: Fix asks once, naming a new agent, starts it in a worktree from master, then says fixing…', async () => {
    seed('fail', FAILED)
    const started: SpawnRequest[] = []
    const onStartAgent = vi.fn(async (req: SpawnRequest) => { started.push(req); return 'fixer' })
    const sessions: SessionSummary[] = [{ session_id: 'fixer', status: 'active' } as SessionSummary]
    const host: PipelineHost = { onStartAgent, sessions, onToast: vi.fn() }
    const { unmount } = draw(host)
    expect(words().querySelector('[data-checks-lead]')).toHaveTextContent(/^master failed$/)
    const fix = action()!
    expect(fix).toHaveAttribute('data-release-main-action', 'fix')
    expect(fix).toHaveTextContent(/^Fix$/)
    expect(fix).toBeEnabled()
    expect(fix.getAttribute('title')).toMatch(/^Start a new agent in a worktree from origin\/master to find why master’s checks failed on a1f2189 \(race \(windows-latest\), e2e\), fix it on a new branch and open a pull request\. It never pushes to master\.$/)
    // After the squares and the count, at the right of their line.
    expect(fix.previousElementSibling).toHaveAttribute('data-checks-count')
    fireEvent.click(fix)
    const ask = document.querySelector('[data-release-main-line] [data-release-main-confirm="fix"]')!
    expect(ask).toHaveTextContent(/^New agent to fix master’s CI\?CancelConfirm$/)
    // Asking, the question has its own line: the squares and the count stay.
    expect(words().querySelector('[data-check-squares]')).not.toBeNull()
    expect(words().querySelector('[data-checks-count]')).not.toBeNull()
    // Escape on Cancel cancels; nothing was started.
    fireEvent.keyDown(ask.querySelectorAll('button')[0]!, { key: 'Escape' })
    expect(document.querySelector('[data-release-main-confirm]')).toBeNull()
    expect(onStartAgent).not.toHaveBeenCalled()
    fireEvent.click(action()!)
    const yes = document.querySelector<HTMLButtonElement>('[data-release-main-confirm-yes]')!
    expect(document.activeElement).toBe(yes)
    await act(async () => { fireEvent.click(yes) })
    await waitFor(() => expect(document.querySelector('[data-release-main-progress="fix"]')).toHaveTextContent(/^fixing…$/))
    expect(onStartAgent).toHaveBeenCalledTimes(1)
    const req = started[0]!
    expect(req).toMatchObject({ cwd: ROOT, worktree: 'fix-master-a1f2189', worktree_base: 'master', worktree_pull: true })
    expect(req.worktree_pr).toBeUndefined()
    // Investigate's message: the failed job, its link, the end of its log; then every failed job, the commit and the task.
    expect(req.prompt).toMatch(/^CI failed on master at a1f2189 \(https:\/\/github\.com\/acme\/app\/actions\/runs\/1\)\.\nWorkflow: ci · job: race \(windows-latest\)\nJob: https:\/\/github\.com\/acme\/app\/actions\/runs\/1\/job\/2/)
    expect(req.prompt).toContain('race detected')
    expect(req.prompt).toContain(`Failed on master at ${HEAD} (https://github.com/acme/app/commit/${HEAD}): race (windows-latest), e2e.`)
    expect(req.prompt).toMatch(/fix it on a new branch \(not master\).*open a pull request against master\. Do not push to master\.$/)
    expect(asked.some((a) => a.url.includes('/ci/jobs/2/log?view=main'))).toBe(true)
    // Never twice for one failing commit: a remount still says fixing…, with no Fix.
    unmount()
    const again = draw(host)
    expect(document.querySelector('[data-release-main-progress="fix"]')).not.toBeNull()
    expect(action()).toBeNull()
    // Its agent's session ended: Fix is offered again.
    again.rerender(
      <PipelineHostContext.Provider value={{ ...host, sessions: [{ session_id: 'fixer', status: 'ended' } as SessionSummary] }}>
        <FoldCtx.Provider value={{ full: true, toggle: () => {} }}>
          <CockpitRelease sessionId="s1" repoRoot={ROOT} />
        </FoldCtx.Provider>
      </PipelineHostContext.Provider>,
    )
    expect(document.querySelector('[data-release-main-progress]')).toBeNull()
    expect(action()).toHaveAttribute('data-release-main-action', 'fix')
  })

  it('offers Re-run when no job failed but GitHub gave one no machine, then says re-running…', async () => {
    seed('no_runner', NORUNNER)
    draw({ onStartAgent: vi.fn() })
    expect(words().querySelector('[data-checks-lead]')).toHaveTextContent(/^master not run$/)
    expect(words()).toHaveClass('text-warn')
    const rerun = action()!
    expect(rerun).toHaveAttribute('data-release-main-action', 'rerun')
    expect(rerun).toHaveTextContent(/^Re-run$/)
    expect(rerun).toHaveClass('text-norunner')
    expect(rerun.getAttribute('title')).toMatch(/GitHub did not give this job a machine.*go \(macos-latest\)/s)
    fireEvent.click(rerun)
    expect(document.querySelector('[data-release-main-line] [data-release-main-confirm="rerun"]')).toHaveTextContent(/^Re-run\?CancelConfirm$/)
    await act(async () => { fireEvent.click(document.querySelector('[data-release-main-confirm-yes]')!) })
    await waitFor(() => expect(document.querySelector('[data-release-main-progress="rerun"]')).toHaveTextContent(/^re-running…$/))
    const post = asked.find((a) => a.url.endsWith('/v1/sessions/s1/ci/main/rerun'))!
    expect(JSON.parse(post.body!)).toEqual({ sha: HEAD })
  })

  it('a failure with a job given no machine too is a Fix', () => {
    seed('fail', [...FAILED, job(9, 'go (macos-latest)', 'completed', 'failure', { no_runner: true })])
    draw({ onStartAgent: vi.fn() })
    expect(action()).toHaveAttribute('data-release-main-action', 'fix')
  })

  it('offers nothing while the checks run, and none on green', () => {
    seed('running', [job(1, 'lint', 'completed', 'success'), job(2, 'go', 'in_progress')])
    const { unmount } = draw({ onStartAgent: vi.fn() })
    expect(words().querySelector('[data-checks-lead]')).toHaveTextContent(/^master checks$/)
    expect(action()).toBeNull()
    unmount()
    forgetDeckAnswers()
    seed('pass', [job(1, 'lint', 'completed', 'success')])
    draw({ onStartAgent: vi.fn() })
    expect(document.querySelector('[data-release-stage-words] [data-checks-lead]')).toBeNull()
    expect(action()).toBeNull()
  })

  it('disables Fix with the reason where no agent can be started', () => {
    seed('fail', FAILED)
    draw({})
    expect(action()).toBeDisabled()
    expect(action()).toHaveAttribute('title', 'An agent cannot be started from here.')
  })

  it('a new commit on master is a new fix: the one before does not stand for it', async () => {
    seed('fail', FAILED)
    const host: PipelineHost = { onStartAgent: vi.fn(async () => 'fixer'), sessions: [{ session_id: 'fixer', status: 'active' } as SessionSummary] }
    const { unmount } = draw(host)
    fireEvent.click(action()!)
    await act(async () => { fireEvent.click(document.querySelector('[data-release-main-confirm-yes]')!) })
    await waitFor(() => expect(document.querySelector('[data-release-main-progress]')).not.toBeNull())
    unmount()
    forgetDeckAnswers()
    seed('fail', FAILED, 'b2e3f40' + HEAD.slice(7))
    draw(host)
    expect(action()).toHaveAttribute('data-release-main-action', 'fix')
  })
})

describe('lib/mainfix', () => {
  const m = (state: string, jobs: Job[]) => mainChecks(mainCI(state, jobs) as never)
  it('picks the action from the checks', () => {
    expect(mainAction(m('fail', FAILED))).toBe('fix')
    expect(mainAction(m('no_runner', NORUNNER))).toBe('rerun')
    expect(mainAction(m('running', [job(2, 'go', 'in_progress')]))).toBeUndefined()
    expect(mainAction(m('pass', [job(1, 'lint', 'completed', 'success')]))).toBeUndefined()
    expect(mainAction(undefined)).toBeUndefined()
    // A failed run with no job listed: still a failure.
    expect(mainAction(m('fail', []))).toBe('fix')
  })

  it('names a second fix of one commit apart, and keeps a branch name safe', () => {
    expect(mainWorktreeName('master', HEAD)).toBe('fix-master-a1f2189')
    expect(mainWorktreeName('master', HEAD, 2)).toBe('fix-master-a1f2189-2')
    expect(mainWorktreeName('release/2026 q4', HEAD)).toBe('fix-release-2026-q4-a1f2189')
  })

  it('says a fix until its session ends, or for a while when nothing lists the sessions', () => {
    const g = { kind: 'fix' as const, at: now, to: 'x' }
    expect(mainProgressStands(g, now + 60_000, { session_id: 'x', status: 'active' } as SessionSummary)).toBe(true)
    expect(mainProgressStands(g, now + 60_000, { session_id: 'x', status: 'ended' } as SessionSummary)).toBe(false)
    expect(mainProgressStands(g, now + 10_000, null)).toBe(true)
    expect(mainProgressStands(g, now + 60_000, null)).toBe(false)
    expect(mainProgressStands(g, now + 60_000, undefined)).toBe(true)
    expect(mainProgressStands(g, now + MAIN_FIX_MAX_MS + 1, undefined)).toBe(false)
    expect(mainProgressStands({ kind: 'rerun', at: now }, now + 60_000)).toBe(true)
    expect(mainProgressStands({ kind: 'rerun', at: now }, now + 5 * 60_000)).toBe(false)
  })

  it('writes the fix message with no job listed: the run, the commit and the task', () => {
    const text = mainFixMessage({ branch: 'main', head: HEAD, runs: mainCI('fail', []).runs as never })
    expect(text).toMatch(/^CI failed on main at a1f2189/)
    expect(text).toContain(`Failed on main at ${HEAD}: ci.`)
    expect(text).toContain('You are in a new worktree made from origin/main.')
    expect(text).toMatch(/Do not push to main\.$/)
    // Typed into the session in front: it branches from origin itself.
    const here = mainFixMessage({ branch: 'main', head: HEAD, runs: mainCI('fail', []).runs as never, here: true })
    expect(here).not.toContain('You are in a new worktree')
    expect(here).toContain('start a new branch from origin/main (in a new git worktree if this checkout has uncommitted work')
    expect(here).toMatch(/Do not push to main\.$/)
  })

  it('picks Fix’s target: the session in front when Caprock can type into it, else a new agent, with why when one is in front', () => {
    expect(mainFixPlan(front(), true)).toEqual({ mode: 'queue', to: front() })
    expect(mainFixPlan(front({ owned: false }), true)).toEqual({ mode: 'spawn', instead: 'This session was started outside Caprock, so Caprock can’t type into it — start a new agent instead?' })
    expect(mainFixPlan(front({ status: 'ended' }), true)).toEqual({ mode: 'spawn', instead: 'This session is no longer running here, so Caprock can’t type into it — start a new agent instead?' })
    expect(mainFixPlan(front({ detached: true }), true)).toMatchObject({ mode: 'spawn', instead: expect.stringMatching(/no longer running here/) })
    expect(mainFixPlan(front({ kind: 'shell' }), true)).toEqual({ mode: 'spawn', instead: undefined })
    expect(mainFixPlan(undefined, true)).toEqual({ mode: 'spawn', instead: undefined })
    // A device that may only watch asks no one (Fix is disabled there).
    expect(mainFixPlan(front(), false).mode).toBe('spawn')
  })
})

describe('the action beside a stopped release build', () => {
  const build = (jobs: Job[], attempt = 1) => {
    seed('pass', [])
    writeDeck(workRepoKey(ROOT), { root: ROOT, name: 'app', remote: 'acme/app', via_session: 's1', live: 1, tags: { last: { name: 'v0.191.0', at: now - 60_000 }, gaps: 0 } })
    writeDeck(`release:${ROOT}`, { connected: true, repo: 'acme/app', release: { repo: 'acme/app', tag: 'v0.191.0', state: 'fail', at: now,
      run: { id: 7, name: 'release', status: 'completed', conclusion: 'failure', attempt, head_branch: 'v0.191.0', head_sha: HEAD, jobs } } })
  }
  const confirm = () => document.querySelector<HTMLButtonElement>('[data-release-main-confirm-yes]')!

  it('Re-run when GitHub gave a job no machine: says so, asks for that tag once', async () => {
    build(NORUNNER)
    vi.mocked(fetch).mockImplementation(((url: string, init?: RequestInit) => {
      asked.push({ url, body: typeof init?.body === 'string' ? init.body : undefined })
      if (url.includes('/ci/release/rerun')) return Promise.resolve(new Response(JSON.stringify({ ok: true, mode: 'failed', runs: 1, jobs: 1 }), { status: 200, headers: { 'content-type': 'application/json' } }))
      return new Promise<Response>(() => {})
    }) as typeof fetch)
    draw({}, front())
    expect(words()).toHaveTextContent('no machine from GitHub')
    expect(words()).not.toHaveTextContent('Release stopped')
    expect(action()).toHaveTextContent('Re-run')
    fireEvent.click(action()!)
    await act(async () => { fireEvent.click(confirm()) })
    await waitFor(() => expect(document.querySelector('[data-release-main-progress="rerun"]')).toHaveTextContent('re-running…'))
    expect(asked.filter((a) => a.url.includes('/rerun'))).toEqual([expect.objectContaining({ url: expect.stringContaining('/ci/release/rerun'), body: JSON.stringify({ tag: 'v0.191.0' }) })])
  })

  it('Fix when a job failed: asks the session in front about that build', () => {
    build(FAILED)
    draw({}, front())
    expect(words()).toHaveTextContent('build failed')
    expect(action()).toHaveTextContent('Fix')
    fireEvent.click(action()!)
    expect(document.querySelector('[data-release-main-confirm-text]')).toHaveTextContent('Ask caprock to fix v0.191.0’s build?')
  })

  it('its message names the tag and leaves the tag and the release alone', () => {
    const text = mainFixMessage({ branch: 'master', head: HEAD, repo: 'acme/app', runs: mainCI('fail', FAILED).runs as never, here: true, tag: 'v0.191.0' })
    expect(text).toContain('Failed on tag v0.191.0')
    expect(text).toContain('Do not move or delete the tag v0.191.0')
  })
})
