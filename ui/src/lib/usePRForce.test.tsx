/**
 * A confirmed Fix CI or Resolve conflict is never silent (owner, 2026-12-01:
 * Resolve conflict "really doesn't send anything" — it had gone into the
 * busy session's queue and went in seconds later, and nothing said so). It
 * goes to the agent Caprock started on the branch, else the session in
 * front, else a new agent; the row and the toast say where, naming the
 * session, in the queue's own words, until it went in — or why it did not.
 */
import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type SessionPRLive, type SessionSummary, type SpawnRequest } from './api'
import { forgetAppSends, onAppSend, originOf, type AppSendEvent } from './appSend'
import type { PullRequest } from './github'
import { forgetPRProgress, queueWhy, spawnInstead, usePRForce, type PRForceOptions } from './usePRForce'

const now = Date.now()
const live = (over: Partial<PullRequest> = {}): PullRequest => ({
  project_id: 1, worktree: '', branch: 'feat/x', repo: 'acme/app', number: 1201, url: 'https://github.com/acme/app/pull/1201', title: 'Teams',
  state: 'open', draft: false, base: 'master', head_sha: 'h1', mergeable: false, mergeable_state: 'dirty', review: '', reviews: [],
  checks: { state: 'pass', passed: 1, failed: 0, pending: 0, items: [{ name: 'go', state: 'pass' } as PullRequest['checks']['items'][number]] },
  at: now, ...over,
})
const pr = (over: Partial<PullRequest> = {}): SessionPRLive => ({ session_id: 'front', number: 1201, url: 'https://github.com/acme/app/pull/1201', last_at: now, live: live(over) })
const sess = (id: string, over: Partial<SessionSummary> = {}) => ({ session_id: id, name: id, owned: true, status: 'active', cwd: '/w', repo_root: '/w', ...over }) as SessionSummary

function kitWith(o: Partial<PRForceOptions> = {}) {
  const onToast = vi.fn()
  const opts: PRForceOptions = { sessionId: 'front', s: sess('front'), canControl: true, connected: true, why: '', runsOf: () => undefined, onDone: () => {}, onToast, ...o }
  const h = renderHook(() => usePRForce(opts))
  return { ...h, onToast }
}

beforeEach(() => { forgetPRProgress(); forgetAppSends() })
afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers() })

describe('usePRForce: where a fix goes', () => {
  it('the agent Caprock started on the branch, else the session in front, else a new agent', () => {
    const onBranch = sess('worker', { git_branch: 'feat/x' })
    const wt = [{ branch: 'feat/x', path: '/w/.claude/worktrees/x', agents: [{ session: onBranch, dot: 'idle' as never }] }]
    expect(kitWith({ worktrees: wt }).result.current.fixPlan(pr())).toEqual({ mode: 'queue', to: onBranch })
    expect(kitWith().result.current.fixPlan(pr())).toMatchObject({ mode: 'queue', to: { session_id: 'front' } })
    // Not started by Caprock: never typed into (rule 7), a new agent instead.
    const notOurs = { ...wt[0]!, agents: [{ session: sess('theirs', { owned: false }), dot: 'idle' as never }] }
    expect(kitWith({ worktrees: [notOurs], why: 'Caprock did not start this session, so it never types into it.' }).result.current.fixPlan(pr()))
      .toEqual({ mode: 'spawn', wt: undefined, foreign: true })
  })

  it('no one to send to: the confirmed click says why, in the row and a toast, and sends nothing', async () => {
    const send = vi.spyOn(api, 'queueSend')
    const { result, onToast } = kitWith({ why: 'Caprock did not start this session, so it never types into it.' })
    await act(async () => { await result.current.force(pr(), 'conflict') })
    expect(send).not.toHaveBeenCalled()
    expect(result.current.failedOf(1201)).toBe('Fix conflict with agent: An agent cannot be started from here.')
    expect(onToast).toHaveBeenCalledWith('Fix conflict with agent: An agent cannot be started from here.')
  })

  it('no session to ask: starts one agent and says so, "Started an agent on #N"', async () => {
    const send = vi.spyOn(api, 'queueSend')
    const onStartAgent = vi.fn(async (_req: SpawnRequest, _title: string) => 'new-1')
    const { result, onToast } = kitWith({ why: 'Caprock did not start this session, so it never types into it.', onStartAgent })
    await act(async () => { await result.current.force(pr(), 'conflict') })
    expect(send).not.toHaveBeenCalled()
    expect(onStartAgent).toHaveBeenCalledTimes(1)
    expect(onStartAgent.mock.calls[0]![0]).toMatchObject({ worktree: 'pr-1201-fix', worktree_pr: 1201 })
    expect(onToast).toHaveBeenCalledWith('Started an agent on #1201')
    expect(result.current.standing(pr(), [], Date.now())?.text).toBe('agent fixing…')
  })

  it('a refused send says why in the row', async () => {
    vi.spyOn(api, 'queueSend').mockRejectedValue(new Error('daemon unreachable'))
    const { result, onToast } = kitWith()
    await act(async () => { await result.current.force(pr(), 'conflict') })
    expect(result.current.failedOf(1201)).toBe('Fix conflict with agent: daemon unreachable')
    expect(onToast).toHaveBeenCalledWith('Fix conflict with agent: daemon unreachable')
  })

  it('queued for a busy session: says so, naming it, until it went in; one message, the chat told with its origin', async () => {
    const events: AppSendEvent[] = []
    onAppSend('front', (e) => events.push(e))
    const send = vi.spyOn(api, 'queueSend').mockResolvedValue({ sent: false, queued: { id: 77 }, queue: { session_id: 'front', messages: [], waiting: 'turn' } } as never)
    let waiting = true
    vi.spyOn(api, 'queue').mockImplementation(async () => ({ session_id: 'front', waiting: 'turn', messages: waiting ? [{ id: 77 }] : [] }) as never)
    const { result, onToast } = kitWith({ s: sess('front', { name: 'caprock' }) })
    await act(async () => { await result.current.force(pr(), 'conflict') })
    expect(send).toHaveBeenCalledTimes(1)
    expect(send.mock.calls[0]![0]).toBe('front')
    expect(send.mock.calls[0]![1]).toContain('has merge conflicts with master')
    expect(onToast).toHaveBeenCalledWith('#1201: Sent to caprock — it starts after its current turn')
    const g = result.current.standing(pr(), [], Date.now() + 10 * 60_000)
    // Still standing ten minutes on: a long turn does not hide it.
    expect(g).toMatchObject({ text: 'Sent to caprock — it starts after its current turn', pending: 77 })
    expect(events.map((e) => e.phase)).toEqual(['sending', 'done'])
    expect(originOf('front', send.mock.calls[0]![1])).toBe('from CI · Resolve conflict on #1201')
    // The turn ended and the daemon typed it in.
    waiting = false
    await waitFor(() => expect(result.current.standing(pr(), [], Date.now())?.text).toBe('Sent to caprock'), { timeout: 5_000 })
    expect(onToast).toHaveBeenCalledWith('#1201: Sent to caprock')
  })

  // Owner, 2026-12-01 (translated): "I pressed the button, I don't see the
  // message, a NEW session opened". The confirm names who gets it, before
  // Confirm; a new agent only says so, with why when a session is in front.
  it('the confirm names its target: the session in front, a new agent, or why the session in front cannot take it', () => {
    const failing = pr({ checks: { state: 'fail', passed: 0, failed: 1, pending: 0, items: [{ name: 'go', state: 'fail' } as PullRequest['checks']['items'][number]] }, mergeable: true, mergeable_state: 'unstable' })
    const front = kitWith({ s: sess('front', { name: 'caprock' }), onStartAgent: vi.fn() }).result.current
    expect(front.confirmAsk(failing, 'ci')).toEqual({ lead: 'Ask ', name: 'caprock', rest: ' to fix #1201 CI?' })
    expect(front.confirmAsk(pr(), 'conflict')).toEqual({ lead: 'Ask ', name: 'caprock', rest: ' to resolve #1201?' })
    expect(front.confirmText(failing, 'ci')).toBe('Ask caprock to fix #1201’s CI and push?')
    // Not started by Caprock (rule 7): the reason, whole, before Confirm.
    const theirs = sess('front', { owned: false })
    const notOurs = kitWith({ s: theirs, why: queueWhy(theirs, true), onStartAgent: vi.fn() }).result.current
    expect(notOurs.fixPlan(failing)).toMatchObject({ mode: 'spawn' })
    expect(notOurs.confirmAsk(failing, 'ci')).toEqual({ lead: 'This session was started outside Caprock, so Caprock can’t type into it — start a new agent instead?', wrap: true })
    expect(notOurs.confirmText(failing, 'ci')).toMatch(/^This session was started outside Caprock, so Caprock can’t type into it\. Start an agent in a new worktree at #1201’s head to fix #1201’s CI and push\?$/)
    // Ended here: said too.
    const gone = sess('front', { status: 'ended' })
    expect(kitWith({ s: gone, why: queueWhy(gone, true), onStartAgent: vi.fn() }).result.current.confirmShort(failing, 'ci')).toBe('This session is no longer running here, so Caprock can’t type into it — start a new agent instead?')
    // No session in front to explain (a release row with no agent on it): a new agent, plainly.
    const none = kitWith({ why: 'No agent Caprock started is on this pull request.', onStartAgent: vi.fn() }).result.current
    expect(none.confirmAsk(failing, 'ci')).toEqual({ lead: 'New agent to fix #1201 CI?' })
    // A shell is never typed into.
    expect(queueWhy(sess('sh', { kind: 'shell' }), true)).not.toBe('')
    expect(spawnInstead(queueWhy(undefined, true))).toBeUndefined()
  })

  it('Fix CI keeps the same contract: sent at once says so, naming the session', async () => {
    vi.spyOn(api, 'queueSend').mockResolvedValue({ sent: true, queue: { session_id: 'front', messages: [], waiting: '' } } as never)
    const { result, onToast } = kitWith({ s: sess('front', { name: 'caprock' }) })
    const failing = pr({ checks: { state: 'fail', passed: 0, failed: 1, pending: 0, items: [{ name: 'go', state: 'fail' } as PullRequest['checks']['items'][number]] }, mergeable: true, mergeable_state: 'unstable' })
    await act(async () => { await result.current.force(failing, 'ci') })
    expect(onToast).toHaveBeenCalledWith('#1201: Sent to caprock')
    expect(result.current.standing(failing, [], Date.now())?.text).toBe('Sent to caprock')
  })
})

// Owner, 2026-12-02 (translated): "Fix CI → Confirm: nothing happens, I see
// nothing". Each outcome is said in the row and in the app's toast with Show
// (onSent, the session it went to), and the same failure is never sent twice.
describe('usePRForce: every outcome said, never sent twice', () => {
  const failing = () => pr({ checks: { state: 'fail', passed: 0, failed: 1, pending: 0, items: [{ name: 'go', state: 'fail' } as PullRequest['checks']['items'][number]] }, mergeable: true, mergeable_state: 'unstable' })

  it('typed in at once: "Sent to <session>", the toast naming it with the session to show; then Sent until the CI changes', async () => {
    vi.spyOn(api, 'queueSend').mockResolvedValue({ sent: true, queue: { session_id: 'front', messages: [], waiting: '' } } as never)
    const onSent = vi.fn()
    const { result, onToast } = kitWith({ s: sess('front', { name: 'caprock' }), onSent })
    expect(result.current.sent(failing())).toBe(false)
    await act(async () => { await result.current.force(failing(), 'ci') })
    expect(onSent).toHaveBeenCalledWith('Fix CI on #1201: Sent to caprock', 'front')
    expect(onToast).not.toHaveBeenCalled()
    expect(result.current.standing(failing(), [], Date.now())?.text).toBe('Sent to caprock')
    expect(result.current.sent(failing())).toBe(true)
    // The checks run again after a push: offered again.
    expect(result.current.sent(pr({ checks: { state: 'pending', passed: 0, failed: 0, pending: 1, items: [] }, mergeable: true, mergeable_state: 'unstable' }))).toBe(false)
  })

  it('queued for a busy session: "Sent to <session> — it starts after its current turn"', async () => {
    vi.spyOn(api, 'queueSend').mockResolvedValue({ sent: false, queued: { id: 9 }, queue: { session_id: 'front', messages: [{ id: 9 }], waiting: 'turn' } } as never)
    vi.spyOn(api, 'queue').mockResolvedValue({ session_id: 'front', waiting: 'turn', messages: [{ id: 9 }] } as never)
    const onSent = vi.fn()
    const { result } = kitWith({ s: sess('front', { name: 'caprock' }), onSent })
    await act(async () => { await result.current.force(failing(), 'ci') })
    expect(onSent).toHaveBeenCalledWith('Fix CI on #1201: Sent to caprock — it starts after its current turn', 'front')
    expect(result.current.standing(failing(), [], Date.now())).toMatchObject({ text: 'Sent to caprock — it starts after its current turn', pending: 9 })
    expect(result.current.sent(failing())).toBe(true)
  })

  it('a new agent: "Started a new agent: #N CI", the toast showing its session', async () => {
    const onStartAgent = vi.fn(async (_req: SpawnRequest, _title: string) => 'new-1')
    const onSent = vi.fn()
    const { result } = kitWith({ why: 'Caprock did not start this session, so it never types into it.', onStartAgent, onSent })
    await act(async () => { await result.current.force(failing(), 'ci') })
    expect(onStartAgent.mock.calls[0]![1]).toBe('#1201 CI')
    expect(onSent).toHaveBeenCalledWith('Started a new agent: #1201 CI', 'new-1')
    expect(result.current.standing(failing(), [], Date.now())).toMatchObject({ spawned: true, name: '#1201 CI', to: 'new-1' })
    expect(result.current.sent(failing())).toBe(true)
  })

  it('refused: why, kept two minutes with the action for Retry; nothing counts as sent', async () => {
    vi.spyOn(api, 'queueSend').mockRejectedValueOnce(new Error('daemon unreachable'))
    const { result, onToast } = kitWith({ s: sess('front', { name: 'caprock' }), onSent: vi.fn() })
    await act(async () => { await result.current.force(failing(), 'ci') })
    const now = Date.now()
    expect(result.current.failureOf(1201, now)).toMatchObject({ text: 'Fix CI with agent: daemon unreachable', kind: 'ci' })
    expect(result.current.failureOf(1201, now + 3 * 60_000)).toBeUndefined()
    expect(onToast).toHaveBeenCalledWith('Fix CI with agent: daemon unreachable')
    expect(result.current.sent(failing())).toBe(false)
  })
})
