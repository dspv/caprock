import { describe, expect, it } from 'vitest'
import { ApiError, type SessionPRLive, type SessionSummary } from './api'
import { RESULT_MS, agentWord, deliveryText, externalAlso, externalFailed, externalFixMessage, fixCIMessage, fixConflictMessage, forceErrText, prAgents, prChips, prProblems, prStatus, progressStands, queuedFor, quickActions, rerunText, resultText, sentFor, topChip, typeable, type PRAgent } from './prforce'

const pr = (live: object = {}): SessionPRLive => ({ session_id: 's', url: 'https://github.com/a/b/pull/9', number: 9, last_at: 0,
  live: { project_id: 0, worktree: '', branch: 'feat/x', repo: 'a/b', number: 9, url: 'https://github.com/a/b/pull/9', title: 'Add x', state: 'open', draft: false,
    base: 'main', head_sha: 'h1', mergeable: null, review: '', reviews: [], checks: { state: 'pass', passed: 1, failed: 0, pending: 0, items: [] }, at: 0, ...live } } as SessionPRLive)
const sess = (p: Partial<SessionSummary>) => ({ session_id: 'a', status: 'active', owned: true, title: 'ada', ...p }) as SessionSummary

describe('prChips', () => {
  it('says what GitHub said and nothing while it computes', () => {
    expect(prChips(pr({ mergeable: false })).map((c) => c.word)).toEqual(['conflict'])
    expect(prChips(pr({ mergeable: null, mergeable_state: 'dirty' })).map((c) => c.word)).toEqual(['conflict'])
    // A conflict is not also "behind".
    expect(prChips(pr({ mergeable: false, mergeable_state: 'behind' })).map((c) => c.word)).toEqual(['conflict'])
    expect(prChips(pr({ mergeable: true, mergeable_state: 'behind' })).map((c) => c.word)).toEqual(['behind'])
    expect(prChips(pr({ mergeable: null, mergeable_state: 'unknown' }))).toEqual([])
    expect(prChips(pr({ mergeable: true, mergeable_state: 'clean', review: 'changes_requested', draft: true })).map((c) => c.word)).toEqual(['review', 'draft'])
    expect(prChips(pr({ mergeable: false, state: 'merged' }))).toEqual([])
    expect(prChips({ ...pr(), live: undefined })).toEqual([])
  })
})

describe('who is on the branch', () => {
  it('words a sidebar dot', () => {
    expect(agentWord('working')).toBe('fixing')
    expect(agentWord('looping')).toBe('fixing')
    expect(agentWord('waiting')).toBe('waiting')
    expect(agentWord('idle')).toBe('idle')
  })
  it('counts live agents in a checkout on the branch, working first', () => {
    const wts = [
      { branch: 'feat/x', path: '/a', agents: [{ session: sess({ session_id: '1', title: 'zed' }), dot: 'idle' as const }, { session: sess({ session_id: '2', title: 'amy' }), dot: 'working' as const },
        { session: sess({ session_id: '3', status: 'ended' }), dot: 'idle' as const }, { session: sess({ session_id: '4', kind: 'shell' }), dot: 'working' as const }] },
      { branch: 'feat/y', path: '/b', agents: [{ session: sess({ session_id: '5' }), dot: 'working' as const }] },
    ]
    const got = prAgents('feat/x', wts)
    expect(got.map((a) => [a.session.session_id, a.word, a.initial])).toEqual([['2', 'fixing', 'A'], ['1', 'idle', 'Z']])
    expect(prAgents(undefined, wts)).toEqual([])
  })
  it('types only into a session Caprock started and still runs here', () => {
    expect(typeable(sess({}))).toBe(true)
    expect(typeable(sess({ owned: false }))).toBe(false)
    expect(typeable(sess({ status: 'ended' }))).toBe(false)
    expect(typeable(sess({ detached: true }))).toBe(false)
  })
})

describe('the messages', () => {
  it('asks for a merge of the base, the checks and a push; a new worktree pushes to the PR branch by name', () => {
    const m = fixConflictMessage({ number: 9, title: 'Add x', url: 'https://github.com/a/b/pull/9', base: 'master', branch: 'feat/x' })
    expect(m).toMatch(/^Pull request #9 "Add x" \(https:\/\/github.com\/a\/b\/pull\/9\) has merge conflicts with master\./)
    expect(m).toMatch(/git merge origin\/master/)
    expect(m).toMatch(/Push to the pull request's branch, feat\/x\./)
    expect(fixConflictMessage({ number: 9, title: '', url: 'u', base: 'main', branch: 'feat/x' }, true)).toMatch(/git push origin HEAD:feat\/x$/)
    expect(m).not.toMatch(/Work on its branch/)
    // Sent to the session in front on another branch: told to move first.
    expect(fixConflictMessage({ number: 9, title: '', url: 'u', base: 'main', branch: 'feat/x' }, false, true)).toMatch(/\nWork on its branch, feat\/x: .*\nFetch, then merge/)
    expect(fixCIMessage({ number: 9, title: 'Add x', url: 'u', branch: 'feat/x' })).toMatch(/^Look at the CI of pull request #9 "Add x" \(u\/checks\)\./)
  })
  it('names the permission GitHub asked for', () => {
    const e = new ApiError(502, '502', { error: 'Re-running the checks: no (403).', needs: ['"Actions" repository permission (write), for a fine-grained token', '"repo" scope, for a classic token'] })
    expect(forceErrText(e)).toBe('Re-running the checks: no (403). Needs the token\'s "Actions" repository permission (write), for a fine-grained token or "repo" scope, for a classic token.')
    expect(forceErrText(new Error('boom'))).toBe('boom')
    // An error given as an object says its message, never "[object Object]".
    expect(forceErrText(new ApiError(409, '409 Conflict', { error: { message: 'the session is not accepting messages' } }))).toBe('the session is not accepting messages')
    expect(rerunText(1)).toBe('re-running 1 job…')
    expect(rerunText(3)).toBe('re-running 3 jobs…')
  })
})

describe('progressStands', () => {
  const t = 1_000_000
  it('a re-run until the checks run again; an update until the head moves; any at most four minutes', () => {
    const rerun = { kind: 'rerun' as const, text: '', at: t, head: 'h1' }
    expect(progressStands(rerun, pr(), [], t + 10_000)).toBe(true)
    expect(progressStands(rerun, pr({ checks: { state: 'pending', passed: 0, failed: 0, pending: 1, items: [] } }), [], t + 10_000)).toBe(false)
    const update = { kind: 'update' as const, text: '', at: t, head: 'h1' }
    expect(progressStands(update, pr(), [], t + 60_000)).toBe(true)
    expect(progressStands(update, pr({ head_sha: 'h2' }), [], t + 60_000)).toBe(false)
    expect(progressStands(update, pr(), [], t + 5 * 60_000)).toBe(false)
  })
  it('an agent while it works on the branch, until its push', () => {
    const g = { kind: 'agent' as const, text: '', at: t, head: 'h1' }
    const working = [{ session: sess({}), word: 'fixing' as const, initial: 'A', title: '' }]
    expect(progressStands(g, pr(), [], t + 10_000)).toBe(true)
    expect(progressStands(g, pr(), working, t + 150_000)).toBe(true)
    // The result line is kept RESULT_MS at least, then only while an agent works.
    expect(progressStands(g, pr(), [], t + 90_000)).toBe(true)
    expect(progressStands(g, pr(), [], t + RESULT_MS + 1)).toBe(false)
    expect(progressStands(g, pr({ head_sha: 'h2' }), working, t + 90_000)).toBe(false)
  })
})

// Owner, 2026-12-02 (translated): "Fix CI → Confirm: nothing happens, I see nothing".
describe('a fix says where it went, and is not sent twice', () => {
  const t = 1_000_000
  const FAIL = { checks: { state: 'fail', passed: 0, failed: 1, pending: 0, items: [] } }
  it('words each outcome', () => {
    expect(deliveryText(true, 'caprock')).toBe('Sent to caprock')
    expect(deliveryText(false, 'caprock')).toBe('Sent to caprock — it starts after its current turn')
    expect(resultText({ text: deliveryText(false, 'caprock') })).toBe('Sent to caprock — it starts after its current turn')
    expect(resultText({ text: 'agent fixing…', spawned: true, name: '#1042 CI' })).toBe('Started a new agent: #1042 CI')
  })
  it('the result line stands two minutes for an idle session it was typed into, while the CI is unchanged', () => {
    const g = { kind: 'agent' as const, text: 'Sent to ada', at: t, head: 'h1', problem: 'ci' as const, checks: 'fail', to: 'a' }
    const idle = sess({ activity: { health: 'done' } } as never)
    expect(progressStands(g, pr(FAIL), [], t + 60_000, idle)).toBe(true)
    expect(progressStands(g, pr(FAIL), [], t + RESULT_MS + 1, idle)).toBe(false)
    // The CI moved on (a push, a re-run): the line goes at once.
    expect(progressStands(g, pr({ checks: { state: 'pending', passed: 0, failed: 0, pending: 1, items: [] } }), [], t + 5_000, idle)).toBe(false)
  })
  it('Sent, disabled, until the CI state changes; never for a message its ended session did not take', () => {
    const g = { kind: 'agent' as const, text: 'Sent to ada', at: t, head: 'h1', problem: 'ci' as const, checks: 'fail', to: 'a' }
    expect(sentFor(g, pr(FAIL))).toBe(true)
    // Long after the line went: still the same failure, still sent.
    expect(sentFor({ ...g, at: t - 60 * 60_000 }, pr(FAIL))).toBe(true)
    expect(sentFor(g, pr({ ...FAIL, head_sha: 'h2' }))).toBe(false)
    expect(sentFor(g, pr({ checks: { state: 'pending', passed: 0, failed: 0, pending: 1, items: [] } }))).toBe(false)
    expect(sentFor(g, pr({ ...FAIL, state: 'merged' }))).toBe(false)
    expect(sentFor({ ...g, pending: 5 }, pr(FAIL), sess({ status: 'ended' }))).toBe(false)
    expect(sentFor({ ...g, pending: 5 }, pr(FAIL), sess({}))).toBe(true)
    expect(sentFor({ kind: 'rerun', text: '', at: t }, pr(FAIL))).toBe(false)
    expect(sentFor(undefined, pr(FAIL))).toBe(false)
  })
})

describe('progressStands, an agent fix tied to its session and its problem', () => {
  const t = 1_000_000
  const CONFLICT = { mergeable: false, mergeable_state: 'dirty' }
  const g = { kind: 'agent' as const, text: '', at: t, head: 'h1', problem: 'conflict' as const, checks: 'pass', to: 'a' }
  it('stands while the session it went to works, and goes when that session ended or is closed', () => {
    const p = pr(CONFLICT)
    expect(progressStands(g, p, [], t + 90_000, sess({ activity: { health: 'working' } } as never))).toBe(true)
    expect(progressStands(g, p, [], t + 5_000, sess({ status: 'ended' }))).toBe(false)
    expect(progressStands(g, p, [], t + 5_000, sess({ detached: true } as never))).toBe(false)
    // Not listed any more: gone once the start has had its grace.
    expect(progressStands(g, p, [], t + 5_000, null)).toBe(true)
    expect(progressStands(g, p, [], t + 60_000, null)).toBe(false)
    // Alive but no longer at work: the turn ended without a push; the line is kept RESULT_MS.
    expect(progressStands(g, p, [], t + 60_000, sess({ activity: { health: 'done' } } as never))).toBe(true)
    expect(progressStands(g, p, [], t + RESULT_MS + 1, sess({ activity: { health: 'done' } } as never))).toBe(false)
  })
  it('goes when the conflict is gone or the checks were re-run', () => {
    const working = sess({ activity: { health: 'working' } } as never)
    expect(progressStands(g, pr({ mergeable: true, mergeable_state: 'clean' }), [], t + 10_000, working)).toBe(false)
    const ci = { ...g, problem: 'ci' as const, checks: 'fail' }
    expect(progressStands(ci, pr({ checks: { state: 'fail', passed: 0, failed: 1, pending: 0, items: [] } }), [], t + 10_000, working)).toBe(true)
    expect(progressStands(ci, pr({ checks: { state: 'pending', passed: 0, failed: 0, pending: 1, items: [] } }), [], t + 10_000, working)).toBe(false)
  })
})

describe('one problem, one action, one status word', () => {
  const FAIL = { state: 'fail', passed: 0, failed: 1, pending: 0, items: [] }
  it('ranks conflict, failed CI, behind, review, draft', () => {
    expect(prProblems(pr({ mergeable: false, checks: FAIL, review: 'changes_requested', draft: true }))).toEqual(['conflict', 'ci', 'review', 'draft'])
    expect(prProblems(pr({ mergeable: true, mergeable_state: 'behind', checks: FAIL }))).toEqual(['ci', 'behind'])
    expect(prProblems(pr({ state: 'merged', checks: FAIL }))).toEqual([])
  })
  it('shows the first as the one chip, none for failed CI, the rest in its tooltip', () => {
    const c = topChip(pr({ mergeable: false, checks: FAIL, draft: true }))
    expect(c.chip?.word).toBe('conflict')
    expect(c.more).toEqual(['CI failed', 'a draft'])
    expect(topChip(pr({ checks: FAIL, mergeable_state: 'behind' }))).toEqual({ chip: undefined, more: ['behind the base'] })
  })
  it('offers Fix, Fix and Re-run, or Update for the first problem only', () => {
    expect(quickActions(pr({ mergeable: false, checks: FAIL }))).toEqual(['conflict'])
    expect(quickActions(pr({ checks: FAIL, mergeable_state: 'behind' }))).toEqual(['ci', 'rerun'])
    expect(quickActions(pr({ mergeable: true, mergeable_state: 'behind' }))).toEqual(['update'])
    expect(quickActions(pr({ review: 'changes_requested' }))).toEqual([])
  })
  it('says in work, then waiting, then queued, else nothing', () => {
    const a = (word: PRAgent['word'], id = word): PRAgent => ({ session: sess({ session_id: id }), word, initial: 'A', title: `${id} — ${word}` })
    const g = { kind: 'rerun' as const, text: 're-running…', at: 0 }
    expect(prStatus(pr(), [a('waiting'), a('fixing')], undefined, 3)?.word).toBe('in work')
    expect(prStatus(pr(), [], g, 0)).toMatchObject({ word: 'in work', title: 're-running…' })
    expect(prStatus(pr(), [a('idle'), a('waiting')], undefined, 1)?.word).toBe('waiting')
    expect(prStatus(pr(), [a('idle')], undefined, 1)).toMatchObject({ word: 'queued', title: '1 message queued for an agent on it' })
    expect(prStatus(pr({ auto_merge: true }), [], undefined, 0)?.title).toMatch(/auto-merge is on/)
    expect(prStatus(pr(), [a('idle')], undefined, 0)).toBeUndefined()
    expect(prStatus(pr({ state: 'merged', auto_merge: true }), [a('fixing')], g, 2)).toBeUndefined()
  })
  it('counts what is queued for the branch’s agents, and elsewhere what names the PR', () => {
    const on = [{ session: sess({ session_id: 'a1' }), word: 'idle' as const, initial: 'A', title: '' }]
    const qs = { a1: [{ text: 'x' }, { text: 'y' }], s: [{ text: 'Look at https://github.com/a/b/pull/9/checks' }, { text: 'other' }] }
    expect(queuedFor(pr(), on, qs)).toBe(3)
    expect(queuedFor(pr(), [], qs)).toBe(1)
  })
})

describe('externalFixMessage', () => {
  const cf = { name: 'Cloudflare Pages', state: 'fail' as const, url: 'https://dash.cloudflare.example/p/1', log_url: 'https://dash.cloudflare.example/p/1', description: 'Build failed' }
  const job = { name: 'go', state: 'fail' as const, job_id: 7 }
  const idle = { name: 'go (macos)', state: 'fail' as const, no_runner: true }
  it('keeps only failed checks that are not Actions jobs', () => {
    expect(externalFailed([cf, job, idle, { name: 'Vercel', state: 'pass' }])).toEqual([cf])
  })
  it('names the check, its reason and its log link, wrangler for Cloudflare, and where to push', () => {
    const m = externalFixMessage(pr().live!, [cf], true)
    expect(m).toContain('#9 "Add x"')
    expect(m).toContain('- Cloudflare Pages — Build failed. Its build log: https://dash.cloudflare.example/p/1')
    expect(m).toContain('npx wrangler pages deployment list')
    expect(m).toContain('git push origin HEAD:feat/x')
    const v = externalFixMessage(pr().live!, [{ name: 'Vercel', state: 'fail', url: 'https://vercel.example/x' }])
    expect(v).toContain('- Vercel. Its build log: https://vercel.example/x')
    expect(v).not.toContain('wrangler')
    expect(externalAlso([cf])).toContain('Also failed outside GitHub Actions')
    expect(externalAlso([])).toBe('')
  })
})
