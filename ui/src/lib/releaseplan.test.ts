import { describe, expect, it } from 'vitest'
import type { PlanRow } from './releaseplan'
import type { Subagent, WorkRepo } from './api'
import type { SessionBranch, SessionBranches } from './branches'
import { ageText, BLOCKS, carriedBranches, BRANCHES_LISTED, BRANCHES_SHOWN, branchRows, bumpOf, landingOf, mergedEntries, newestFirst, nextVersion, onMaster, osDots, osSquares, parseVersion, pickSession, planEmpty, planForRepo, planSections, releaseLine, releasePlan, rowOf, shownRows, sinceLine, subagentRows } from './releaseplan'
import type { BoardCard } from './prboard'
import { buildWork, type WorkItem } from './work'
import { NOW, session, statsFixture, workFixture } from './work.fixture'

const MIN = 60_000
const pending = (kinds: Record<string, number> | undefined, count: number): WorkRepo['unreleased'] => ({ ref: 'origin/master', items: [], count, kinds })

// Owner, 2026-10-15: "a feature is a minor release, fixes are patches".
describe('the next version, by the pending changes', () => {
  it('reads a tag as x.y.z, with or without a v', () => {
    expect(parseVersion('v0.119.0')?.v).toEqual([0, 119, 0])
    expect(parseVersion('1.2.3')?.v).toEqual([1, 2, 3])
    expect(parseVersion('nightly')).toBeUndefined()
  })

  it('makes any Added entry the next minor', () => {
    const v = nextVersion('v0.119.0', pending({ Added: 1, Fixed: 4 }, 5))
    expect(v?.version).toBe('0.120.0')
    expect(v?.bump).toBe('minor')
    expect(v?.title).toMatch(/^Next version, by the pending changes/)
    expect(v?.title).toContain('since v0.119.0')
  })

  it('makes fixes alone the next patch', () => {
    expect(nextVersion('v0.119.0', pending({ Fixed: 3 }, 3))?.version).toBe('0.119.1')
    expect(nextVersion('v0.119.3', pending({ Fixed: 1, Changed: 1 }, 2))?.version).toBe('0.119.4')
  })

  it('says no heading with nothing pending, and no number when the rule cannot say', () => {
    expect(nextVersion('v0.119.0', undefined)).toBeUndefined()
    expect(nextVersion('v0.119.0', pending({}, 0))).toBeUndefined()
    // Entries of no kind: a feature cannot be ruled out.
    expect(bumpOf(pending({ Fixed: 1 }, 2))).toBeUndefined()
    expect(nextVersion('v0.119.0', pending({ Fixed: 1 }, 2))?.version).toBeUndefined()
    // An older daemon, no kinds at all.
    expect(nextVersion('v0.119.0', pending(undefined, 2))?.title).toMatch(/No number/)
    // No tag to count from, or one that is not a version.
    expect(nextVersion(undefined, pending({ Added: 1 }, 1))?.version).toBeUndefined()
    expect(nextVersion('nightly', pending({ Added: 1 }, 1))?.title).toMatch(/not a x\.y\.z/)
  })
})

describe('a row’s bar and word', () => {
  const pr = (p: Partial<WorkItem>): WorkItem => ({
    key: 'k', kind: 'pr', title: 't', sessions: [], stage: 'ci', fill: 3, red: false, running: false, word: 'CI running', lane: 'review', group: 'review', needsYou: false, working: false, pr: { number: 7, url: 'u' }, ...p,
  })

  it('fills two blocks per step: agent 2, CI 6, merged 8', () => {
    expect(rowOf(pr({ kind: 'session', stage: 'agent', fill: 1, word: 'agent', pr: undefined })).filled).toBe(2)
    expect(rowOf(pr({})).filled).toBe(6)
    expect(rowOf(pr({ stage: 'merged', fill: 4, word: 'merged' })).filled).toBe(8)
    expect(BLOCKS).toBe(8)
  })

  it('says what a row waits for from what the board read, nothing it did not', () => {
    const card = (c: Partial<BoardCard>): BoardCard => ({ number: 7, stage: 'open', spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] }, ...c })
    const wait = (p: Partial<WorkItem>, labels?: { name: string }[]) => rowOf(pr(p), labels, { now: NOW }).wait
    expect(wait({ card: card({ stage: 'fix', why: 'conflict' }), red: true })).toMatchObject({ text: 'needs a rebase', tone: 'danger' })
    expect(wait({ card: card({ stage: 'fix', why: 'ci', failed: ['go (windows-latest)', 'ui'] }), red: true })).toMatchObject({ text: 'fix: go (windows-latest) +1', tone: 'danger' })
    expect(wait({ card: card({ stage: 'fix', why: 'ci' }), red: true })?.text).toBe('a fix: CI red')
    expect(wait({ card: card({ stage: 'fix', why: 'changes_requested' }), red: true })?.text).toBe('requested changes')
    expect(wait({ card: card({ stage: 'ready', ci: 'pass', review: 'review_required' }) })?.text).toBe('a review')
    expect(wait({ card: card({ stage: 'open', ci: 'running', stage_at: NOW - 3 * MIN }), running: true })?.text).toBe('CI · 3m')
    expect(wait({ stage: 'pr', fill: 2, word: 'draft', card: card({ stage: 'draft' }) })?.text).toBe('marked ready')
    expect(wait({}, [{ name: 'landing: needs a hand merge' }])).toMatchObject({ text: 'your merge', tone: 'warn' })
    expect(wait({}, [{ name: 'landing: queued' }])?.text).toBe('its turn to land')
    // An open pull request whose checks were not read says nothing.
    expect(wait({ stage: 'pr', fill: 2, word: 'PR open' })).toBeUndefined()
    // An agent row: the person's turn, or the agent's own steps.
    expect(wait({ kind: 'session', stage: 'agent', fill: 1, word: 'agent', pr: undefined, sessions: [session('a', { state: 'question' })] })).toMatchObject({ text: 'your answer', tone: 'warn' })
    expect(wait({ kind: 'session', stage: 'agent', fill: 1, word: 'agent', pr: undefined, sessions: [session('a', { todo: { done: 3, total: 7 } })] })?.text).toBe('the agent · 3 of 7 steps')
    expect(wait({ kind: 'session', stage: 'agent', fill: 1, word: 'agent', pr: undefined, sessions: [session('a', { state: 'at_prompt' })] })?.text).toBe('your next prompt')
  })

  it('says the age since opened at one unit, and CI per OS only when a check names one', () => {
    expect([ageText(30_000), ageText(45 * MIN), ageText(19 * 60 * MIN + 5 * MIN), ageText(3 * 24 * 60 * MIN)]).toEqual(['now', '45m', '19h', '3d'])
    expect(rowOf(pr({ startedAt: NOW - 19 * 60 * MIN }), undefined, { now: NOW }).age?.text).toBe('19h')
    expect(rowOf(pr({ startedAt: NOW - MIN }), undefined, {}).age).toBeUndefined()
    expect(osDots(undefined)).toBeUndefined()
    expect(osDots([{ os: 'windows', state: 'fail', checks: 1 }, { os: 'macos', state: 'pass', checks: 2 }])?.map((d) => d.label)).toEqual(['macOS', 'Windows'])
    // A merged row's checks are history: no dots.
    expect(rowOf(pr({ stage: 'merged', fill: 4, word: 'merged', card: { number: 7, stage: 'merged', os: [{ os: 'linux', state: 'pass', checks: 1 }], spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] } } })).ci).toBeUndefined()
  })

  // Owner, 2026-10-19: plain state words in the right panel, not a bar.
  it('says a row’s state in plain words, blocked ranked first, a merged row’s age since the merge', () => {
    const card = (c: Partial<BoardCard>): BoardCard => ({ number: 7, stage: 'open', spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] }, ...c })
    const st = (p: Partial<WorkItem>, labels?: { name: string }[]) => rowOf(pr(p), labels, { now: NOW }).state
    const os = [{ os: 'macos' as const, state: 'pass' as const, checks: 1 }, { os: 'linux' as const, state: 'running' as const, checks: 1 }, { os: 'windows' as const, state: 'running' as const, checks: 1 }]
    expect(st({ running: true, card: card({ ci: 'running', os }) })).toMatchObject({ text: 'CI 1/3', rank: 1 })
    expect(st({ red: true, card: card({ stage: 'fix', why: 'ci' }) })).toMatchObject({ text: 'CI failed', rank: 0, tone: 'danger' })
    expect(st({ red: true, card: card({ stage: 'fix', why: 'conflict' }) })).toMatchObject({ text: 'needs a rebase', rank: 0 })
    expect(st({}, [{ name: 'landing: CI red' }])).toMatchObject({ text: 'CI failed', rank: 0 })
    expect(st({}, [{ name: 'landing: needs a hand merge' }])).toMatchObject({ rank: 0, tone: 'warn' })
    expect(st({ card: card({ stage: 'ready', ci: 'pass' }) })).toMatchObject({ text: 'ready', rank: 2 })
    const merged = st({ stage: 'merged', fill: 4, word: 'merged', pr: { number: 7, url: 'u', merged_at: NOW - 2 * 60 * MIN } })
    expect(merged).toMatchObject({ text: 'merged · not released', age: { text: '2h' } })
    expect(st({ stage: 'released', fill: 5, word: 'released' }).text).toBe('released')
  })

  it('names the pushed branches an open pull request carries, not the landed ones', () => {
    const b = (name: string, p: object) => ({ name, local: false, remote: true, ahead: 1, behind: 0, committed_ms: NOW, cost_usd: 0, sessions: 0, agents: [], activity_at: 0, ...p })
    const m = carriedBranches({ connected: true, branches: [b('a', { in_pr: 9 }), b('b', { in_pr: 9 }), b('c', { in_pr: 9, landed: true }), b('d', {})] } as never)
    expect([...m]).toEqual([[9, ['a', 'b']]])
  })

  it('says the CI time against the usual, and the agent cost only where it was recorded', () => {
    const flow = { ci_median_ms: 10 * MIN, days: 14, release_lag_count: 0 }
    const card = (c: Partial<BoardCard>): BoardCard => ({ number: 7, stage: 'ready', spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] }, ...c })
    expect(rowOf(pr({ card: card({ ci: 'pass', ci_ms: 9 * MIN }) }), undefined, { now: NOW, flow }).ciTime).toMatchObject({ text: '9m -10%' })
    expect(rowOf(pr({ card: card({ ci: 'pass', ci_ms: 9 * MIN }) }), undefined, { now: NOW }).ciTime?.text).toBe('9m')
    expect(rowOf(pr({ card: card({ ci: 'pass' }) }), undefined, { now: NOW, flow }).ciTime).toBeUndefined()
    expect(rowOf(pr({ stage: 'merged', fill: 4, word: 'merged', card: card({ stage: 'merged', ci_ms: MIN }) })).ciTime).toBeUndefined()
    expect(rowOf(pr({})).cost).toMatchObject({ text: '—', known: false })
    expect(rowOf(pr({ costUsd: 3.2, card: card({ spend: { cost_usd: 3.2, sessions: 3, live: 0, agents: [] } }) })).cost).toMatchObject({ text: '$3.20', known: true })
  })

  it('keeps the board’s red step', () => {
    expect(rowOf(pr({ red: true, word: 'conflict' }))).toMatchObject({ red: true, word: 'conflict' })
  })

  it('says a landing-queue label as the stage word, red for CI red, amber for a hand merge', () => {
    expect(landingOf([{ name: 'bug' }])).toBeUndefined()
    expect(rowOf(pr({}), [{ name: 'landing: queued' }])).toMatchObject({ word: 'landing: queued', red: false, warn: false })
    expect(rowOf(pr({}), [{ name: 'landing: updating' }]).word).toBe('landing: updating')
    expect(rowOf(pr({}), [{ name: 'landing: CI red' }])).toMatchObject({ word: 'landing: CI red', red: true, warn: false })
    expect(rowOf(pr({}), [{ name: 'landing: needs a hand merge' }])).toMatchObject({ word: 'landing: needs a hand merge', red: false, warn: true })
    // A session row has no labels to read.
    expect(rowOf(pr({ kind: 'session' }), [{ name: 'landing: queued' }]).word).toBe('CI running')
  })
})

describe('the line under the version', () => {
  const last = { name: 'v0.129.0', at: NOW - 9 * MIN }
  it('says nothing new since the tag, in plain words', () => {
    expect(sinceLine(last, 0, undefined, undefined, NOW)?.text).toBe('Nothing new since v0.129.0, released 9m ago')
  })
  it('says how many changes wait, and the last release', () => {
    expect(sinceLine(last, 3, undefined, undefined, NOW)?.text).toBe('3 changes waiting for the next release · last release v0.129.0, 9m ago')
  })
  it('says nothing without a tag', () => {
    expect(sinceLine(undefined, 2, undefined, undefined, NOW)).toBeUndefined()
  })
})

describe('the session a row opens', () => {
  it('is the newest one that is not idle, else the newest', () => {
    const busy = session('a', { started_at: NOW - 60 * MIN })
    const idleNew = session('b', { state: 'at_prompt', started_at: NOW - 50 * MIN, worked_at: NOW - 45 * MIN })
    expect(pickSession([busy, idleNew], NOW)?.id).toBe('a')
    const idleOld = session('c', { state: 'at_prompt', started_at: NOW - 90 * MIN, worked_at: NOW - 80 * MIN })
    expect(pickSession([idleOld, idleNew], NOW)?.id).toBe('b')
    expect(pickSession([], NOW)).toBeUndefined()
  })
})

describe('one repository’s plan', () => {
  it('lists merged since the last tag, open pull requests and agents with none; drafts and idle agents later', () => {
    const work = workFixture()
    work.repos[0]!.unreleased = pending({ Added: 2, Fixed: 3 }, 5)
    const stats = statsFixture()
    stats.prs!.push({ number: 640, url: 'u', title: 'a draft', state: 'open', draft: true, head: 'feat/draft', created_at: NOW - 10 * MIN })
    stats.board!.cards.push({ number: 640, stage: 'draft', spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] } })
    stats.prs!.find((p) => p.number === 633)!.labels = [{ name: 'landing: queued' }]
    work.sessions.push(session('s9', { name: 'Release plan', branch: 'feat/release-plan', state: 'at_prompt', worked_at: NOW - 90 * MIN, started_at: NOW - 120 * MIN }))
    const board = buildWork(work, new Map([['/w/caprock', stats]]), NOW)
    const plan = releasePlan({ root: '/w/caprock', repo: work.repos[0], stats, items: board.items, idle: board.idle, now: NOW })
    expect(plan.next?.version).toBe('0.118.0')
    const nums = plan.rows.map((r) => r.number ?? r.word)
    // #630 merged after v0.117.4; #629 merged before it is in that tag; #625 released.
    expect(nums).toContain(630)
    expect(nums).not.toContain(629)
    expect(nums).not.toContain(625)
    // Newest first: the open pull requests, then the merged, then the agent with no PR.
    expect(plan.rows.filter((r) => r.number).map((r) => r.number)).toEqual([631, 633, 630])
    expect(plan.rows.find((r) => r.number === 630)).toMatchObject({ word: 'merged', filled: 8 })
    expect(plan.rows.find((r) => r.number === 633)?.word).toBe('landing: queued')
    expect(plan.rows.at(-1)).toMatchObject({ stage: 'agent', filled: 2, word: 'no PR yet', session: { id: 's2', owned: false } })
    expect(plan.later.map((g) => g.key)).toEqual(['drafts', 'idle'])
    expect(plan.later[0]!.rows[0]).toMatchObject({ number: 640, word: 'draft' })
    expect(plan.later[1]!.label).toBe('Not in a release yet · agents waiting for you, idle 30+ min')
    expect(plan.later[1]!.rows[0]).toMatchObject({ title: 'Release plan', word: 'idle', session: { id: 's9' } })
    expect(plan.since?.text).toBe('1 change waiting for the next release · last release v0.117.4, 2h 05m ago')
    expect(plan.since?.title).toContain('usually come 2h 40m apart: the median gap between the last 10')
    // Another repository's rows are not this one's.
    const site = releasePlan({ root: '/w/site', repo: work.repos[1], items: board.items, idle: board.idle, now: NOW })
    expect(site.rows.every((r) => r.number === undefined)).toBe(true)
  })

  // Owner, 2026-12-02, translated: "first I see the old ones, then the new ones below — it breaks the logic".
  it('orders newest first: open by when opened, merged by when merged, the number breaking a tie', () => {
    const it_ = (n: number, p: Partial<WorkItem>): WorkItem => ({
      key: `pr:${n}`, kind: 'pr', title: 't', sessions: [], stage: 'ci', fill: 3, red: false, running: false, word: 'CI running', lane: 'review', group: 'review', needsYou: false, working: false, pr: { number: n, url: 'u' }, ...p,
    })
    const merged = (n: number, at: number) => it_(n, { stage: 'merged', fill: 4, word: 'merged', pr: { number: n, url: 'u', merged_at: at } })
    const open = (n: number, at: number) => it_(n, { pr: { number: n, url: 'u', created_at: at } })
    const items = [merged(1231, NOW - 90 * MIN), merged(1232, NOW - 60 * MIN), merged(1233, NOW - 30 * MIN), merged(1235, NOW - 30 * MIN), open(1236, NOW - 20 * MIN), open(1234, NOW - 5 * MIN)]
    expect([...items].sort(newestFirst).filter((i) => i.stage === 'merged').map((i) => i.pr?.number)).toEqual([1235, 1233, 1232, 1231])
    expect([...items].sort(newestFirst).filter((i) => i.stage !== 'merged').map((i) => i.pr?.number)).toEqual([1234, 1236])
  })

  it('builds from one Pipeline answer alone, with no version and no agents, when the Work answer is not read', () => {
    const plan = planForRepo(undefined, '/w/caprock', statsFixture(), NOW)
    expect(plan.next).toBeUndefined()
    expect(plan.rows.map((r) => r.number)).toEqual([631, 633, 630, 629])
    expect(plan.rows.every((r) => r.stage !== 'agent')).toBe(true)
  })

  it('is empty with nothing on its way', () => {
    expect(planEmpty(planForRepo(undefined, '/w/none', undefined, NOW))).toBe(true)
  })
})

// Owner, 2026-10-18, translated: "it shows vaguely what's going on on the way
// to the release". Agents push branches, one batch pull request ships them.
describe('what else heads into the release', () => {
  const DAY = 24 * 60 * MIN
  const br = (name: string, p: Partial<SessionBranch>): SessionBranch => ({ name, local: false, remote: true, ahead: 2, behind: 0, committed_ms: NOW - 60 * MIN, cost_usd: 0, sessions: 0, agents: [], activity_at: 0, subject: `work on ${name}`, ...p })
  const answer = (bs: SessionBranch[]): SessionBranches => ({ connected: true, repo: 'dspv/caprock', default: 'master', base: 'origin/master', branches: bs })

  it('lists pushed branches ahead of the default branch with no pull request, newest first, and nothing landed, old, local or merged', () => {
    const stats = statsFixture()
    const rows = branchRows(answer([
      br('master', { default: true, ahead: 0 }),
      br('feat/a', { committed_ms: NOW - 3 * 60 * MIN, ahead: 3 }),
      br('feat/b', { committed_ms: NOW - 20 * MIN, ahead: 1 }),
      br('feat/squashed', { landed: true }),
      br('feat/old', { committed_ms: NOW - 15 * DAY }),
      br('feat/local', { remote: false }),
      br('feat/merged', { ahead: 0 }),
      br('feat/with-pr', { pr: { number: 9, url: 'u', state: 'closed' } }),
      br('feat/in-batch', { in_pr: 760 }),
      br('feat/folder-search', {}), // #631's head in the Pipeline list
    ]), stats.prs!, NOW, 'dspv/caprock')
    expect(rows.map((r) => r.key)).toEqual(['b:feat/b', 'b:feat/a'])
    expect(rows[1]).toMatchObject({ title: 'work on feat/a', branch: 'feat/a', stage: 'branch', section: 'branch', filled: BLOCKS / 4, word: '3 commits · 3h ago', older: false, url: 'https://github.com/dspv/caprock/compare/master...feat/a' })
    expect(rows[1]!.wordTitle).toContain('3 commits ahead of origin/master')
    const many = branchRows(answer(Array.from({ length: 20 }, (_, i) => br(`f/${i}`, { committed_ms: NOW - i * MIN }))), [], NOW)
    expect(many).toHaveLength(BRANCHES_LISTED)
    expect(many[0]!.key).toBe('b:f/0')
    expect(branchRows(undefined, [], NOW)).toEqual([])
    expect(branchRows(answer([br('feat/week', { committed_ms: NOW - 8 * DAY })]), [], NOW)[0]!.older).toBe(true)
  })

  it('holds a branch section to five at rest, the older ones behind their own link, and counts only the fresh', () => {
    const rows = branchRows(answer([...Array.from({ length: 7 }, (_, i) => br(`f/${i}`, { committed_ms: NOW - (i + 1) * MIN })), br('f/old', { committed_ms: NOW - 9 * DAY })]), [], NOW)
    expect(shownRows('branch', rows)).toMatchObject({ total: 7, more: 2, old: 1 })
    expect(shownRows('branch', rows).rows).toHaveLength(BRANCHES_SHOWN)
    expect(shownRows('branch', rows, { all: true }).rows).toHaveLength(7)
    expect(shownRows('branch', rows, { all: true, older: true })).toMatchObject({ total: 8, more: 0, old: 0 })
    expect(planSections(rows)[0]!.label).toBe('Branches pushed, no PR yet · 7')
    expect(planSections(rows.slice(7))[0]!.label).toBe('Branches pushed, no PR yet')
    expect(releaseLine(rows.slice(7), undefined, 0, NOW)).toBeUndefined()
    expect(shownRows('pr', rows).rows).toHaveLength(8)
  })

  it('lists the working subagents, how long each has worked, one asking in amber', () => {
    const sa = (id: string, p: Partial<Subagent>): Subagent => ({ agent_id: id, tool_calls: 4, started_at: NOW - 12 * MIN, last_at: NOW, running: true, asking: false, ...p })
    const rows = subagentRows({ working: [sa('a1', { description: 'Fix the deck', doing: 'Editing Deck.tsx' }), sa('a2', { description: 'Review', started_at: NOW - 2 * MIN, asking: true })], finished: 0 }, NOW)
    expect(rows.map((r) => r.key)).toEqual(['sa:a2', 'sa:a1'])
    expect(rows[1]).toMatchObject({ title: 'Agent: Fix the deck', stage: 'agent', section: 'agent', word: 'working 12m', running: true, wait: { text: 'Editing Deck.tsx' } })
    expect(rows[0]).toMatchObject({ word: 'asking', warn: true, running: false })
  })

  it('stands the rows in sections, each with its count: open pull requests, merged, branches, agents', () => {
    const now = NOW
    const subs = { working: [{ agent_id: 'x', description: 'Batch', tool_calls: 1, started_at: now - MIN, last_at: now, running: true, asking: false }], finished: 0 }
    const p = planForRepo(workFixture(), '/w/caprock', statsFixture(), now, { branches: answer([br('feat/z', {})]), subagents: subs })
    const secs = planSections(p.rows)
    expect(secs.map((s) => s.label)).toEqual(['Pull requests · 2 open', 'In this release · 1 merged', 'Branches pushed, no PR yet · 1', 'Agents working now · 2'])
    expect(p.rows.map((r) => r.section)).toEqual(secs.flatMap((s) => s.rows.map((r) => r.section)))
  })
})

describe('the release line', () => {
  const last = { name: 'v0.134.0', at: NOW - 18 * 60 * MIN }
  const row = (section: PlanRow['section'], o: Partial<PlanRow> = {}): PlanRow => ({ key: `${section}${o.number ?? Math.random()}`, title: 't', stage: 'ci', section, filled: 3, red: false, warn: false, word: 'w', running: false, cost: { text: '—', title: '', known: false }, ...o }) as PlanRow
  const dots = (...s: ('pass' | 'fail' | 'running')[]) => s.map((state, i) => ({ os: (['macos', 'linux', 'windows'] as const)[i]!, label: 'x', state, title: 'x' }))
  const text = (p: ReturnType<typeof releaseLine>) => p?.map((x) => x.text).join(' · ')
  it('says a PR in CI with its passed count, an agent, and the last release', () => {
    const l = releaseLine([row('merged'), row('pr', { number: 755, ci: dots('pass', 'pass', 'running') }), row('agent')], last, 7, NOW)
    expect(text(l)).toBe('Next release · 7 merged · PR #755 in CI (2/3 ✓) · 1 agent working · last v0.134.0 18h ago')
    expect(l?.find((p) => p.key === 'pr')?.target).toBe('pr')
  })
  it('turns red when CI failed and counts the other PRs', () => {
    const l = releaseLine([row('pr', { number: 1, ci: dots('pass') }), row('pr', { number: 2, ci: dots('fail', 'running') })], last, 1, NOW)
    expect(l?.find((p) => p.key === 'pr')).toMatchObject({ text: 'PR #2 CI failed +1 more', tone: 'danger' })
  })
  it('names ready branches only when there are some', () => {
    expect(text(releaseLine([row('branch')], last, 2, NOW))).toContain('1 branch ready')
    expect(text(releaseLine([row('agent'), row('agent')], last, 2, NOW))).not.toContain('branch')
  })
  it('says a quiet state, and nothing when nothing is merged or under way', () => {
    expect(text(releaseLine([row('merged')], last, 7, NOW))).toBe('Next release · 7 merged, nothing in progress · last v0.134.0 18h ago')
    expect(releaseLine([], last, 0, NOW)).toBeUndefined()
  })
})

// The Work page, the phone and the Pipeline page speak of merged work only.
describe('the default branch’s entries', () => {
  const u = { ref: 'origin/master', items: ['**a:** m', '**b:** p1', '**c:** p2'], count: 3, kinds: { Added: 1, Fixed: 2 }, via: { number: 949, head: 'feat/batch', sha: 'abc' },
    entries: [{ text: 'm', kind: 'Fixed', source: 'master' as const }, { text: 'p1', kind: 'Added', source: 'pr' as const }, { text: 'p2', kind: 'Fixed', source: 'pr' as const }] }
  it('takes the batch PR’s entries out of the items, the count and the kinds', () => {
    expect(onMaster(u)).toEqual({ ref: 'origin/master', items: ['**a:** m'], count: 1, more: undefined, kinds: { Fixed: 1 }, entries: [u.entries[0]] })
    expect(mergedEntries(u)).toBe(1)
    // A patch from the merged entry alone, not the batch's minor.
    expect(nextVersion('v0.183.0', onMaster(u))?.version).toBe('0.183.1')
    expect(nextVersion('v0.183.0', u)?.version).toBe('0.184.0')
  })
  it('leaves an answer with no batch entries as it is', () => {
    const plain = { ref: 'origin/master', items: ['x'], count: 4, kinds: { Fixed: 4 } }
    expect(onMaster(plain)).toBe(plain)
    expect(mergedEntries(plain)).toBe(4)
    expect(onMaster(undefined)).toBeUndefined()
  })
})

// Owner, 2026-11-23, variant 2A: M W L squares in place of *CI 2/3*.
describe('a pull request’s checks as squares per OS', () => {
  it('draws macOS, Windows, Linux in that order, each state named with the checks that hold it', () => {
    const sq = osSquares([
      { os: 'linux', state: 'fail', checks: 4, names: ['go (ubuntu-latest)', 'lint'] },
      { os: 'macos', state: 'pass', checks: 5 },
      { os: 'windows', state: 'running', since: NOW - 6 * 60_000, checks: 4, names: ['go (windows-latest)'] },
    ], NOW)!
    expect(sq.map((s) => `${s.letter}:${s.tone}`)).toEqual(['M:pass', 'W:running', 'L:fail'])
    expect(sq[0]!.title).toBe('macOS: passed (5 checks)')
    expect(sq[1]!.title).toBe('Windows: running 6m: go (windows-latest)')
    expect(sq[2]!.title).toBe('Linux: failed: go (ubuntu-latest), lint')
  })

  it('is grey, not started, for an OS with no check yet or one queued for a machine', () => {
    const sq = osSquares([{ os: 'windows', state: 'running', checks: 2, names: ['app (windows-latest)'] }, { os: 'linux', state: 'no_runner', checks: 1 }], NOW)!
    expect(sq.map((s) => s.tone)).toEqual(['wait', 'wait', 'no_runner'])
    expect(sq[0]!.title).toBe('macOS: not started, no check of it listed yet')
    expect(sq[1]!.title).toBe('Windows: not started, waiting for a machine: app (windows-latest)')
    expect(sq[2]!.title).toBe('Linux: a job GitHub gave no machine, not tested (1 check)')
  })

  it('draws none when no check names an OS', () => {
    expect(osSquares(undefined)).toBeUndefined()
    expect(osSquares([])).toBeUndefined()
  })
})
