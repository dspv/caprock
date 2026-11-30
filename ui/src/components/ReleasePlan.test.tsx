import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { NOW, statsFixture, workFixture } from '@/lib/work.fixture'
import type { Work } from '@/lib/api'

const h = vi.hoisted(() => ({ work: 0, data: undefined as Work | undefined }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api,
    work: async () => { h.work++; return h.data! },
  } }
})

import { CockpitRelease, hintRowsOf, ReleasePlan } from './ReleasePlan'
import { SessionSubagents } from './Cockpit'
import { WorkView } from '@/screens/Work'
import { forgetDeckAnswers, writeDeck } from '@/lib/deckCache'
import { planForRepo, type ReleasePlanData } from '@/lib/releaseplan'
import { releaseStatus } from '@/lib/releasestatus'
import { live } from '@/lib/live'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { resetPanelFolds } from './ui'

afterEach(() => { h.work = 0; h.data = undefined; forgetDeckAnswers(); localStorage.clear(); resetPanelFolds() })

function withKinds(): Work {
  const w = workFixture()
  w.repos[0]!.unreleased = { ref: 'origin/master', items: ['a', 'b'], count: 2, kinds: { Added: 1, Fixed: 1 } }
  return w
}

const plan = (): ReleasePlanData => {
  const stats = statsFixture()
  stats.prs!.find((p) => p.number === 631)!.labels = [{ name: 'landing: CI red' }]
  return planForRepo(withKinds(), '/w/caprock', stats, NOW)
}

describe('a pull request recorded with no title', () => {
  it('names it by its number once, never "#796 #796" (owner, 2026-10-24)', () => {
    const w = withKinds()
    w.sessions = [{ ...w.sessions[0]!, prs: [{ number: 796, url: 'https://github.com/dspv/caprock/pull/796', opened_at: NOW - 60_000 }] }]
    const p = planForRepo(w, '/w/caprock', statsFixture(), NOW)
    const { container } = render(<ReleasePlan plan={p} />)
    const text = container.textContent ?? ''
    expect(text).toContain('#796')
    expect(text.split('#796').length - 1).toBe(1)
  })
})

describe('the release line', () => {
  it('a part scrolls to its section', () => {
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    render(<ReleasePlan plan={plan()} />)
    fireEvent.click(document.querySelector('[data-line-part="merged"]')!)
    expect(scroll).toHaveBeenCalled()
    expect(scroll.mock.instances[0]).toBe(document.querySelector('[data-release-section="merged"]'))
  })
})

describe('the release plan', () => {
  it('heads with the next version, its rule on hover, then rows with a named segment per step and the stage word', () => {
    render(<ReleasePlan plan={plan()} />)
    const v = screen.getByRole('heading', { name: '0.118.0' })
    expect(v.title).toMatch(/^Next version, by the pending changes: a feature \(an Added entry\) makes a minor release/)
    // Plain words; the usual gap on hover only (owner, 2026-10-17).
    const since = document.querySelector('[data-release-since]')!
    expect(since.textContent).toMatch(/^1 merged·.*·last v0\.117\.4 2h ago$/)
    expect(since.textContent).not.toContain('median')
    expect(since).toHaveAttribute('title', expect.stringContaining('usually come 2h 40m apart'))
    const rows = [...document.querySelectorAll<HTMLElement>('[data-release-row]')]
    expect(rows.map((r) => r.getAttribute('data-release-row'))).toEqual(['630', '631', '633', expect.stringMatching(/^s:/)])
    for (const r of rows) {
      expect([...r.querySelectorAll('[data-step]')].map((e) => e.getAttribute('data-step'))).toEqual(['agent', 'PR', 'CI', 'merged'])
    }
    const merged = rows[0]!
    // Owner, 2026-10-20, translated: the final status should be merged — a
    // merge fills the bar, and its hover says it is not released yet.
    expect(merged.querySelectorAll('[data-step-state="done"]')).toHaveLength(4)
    expect([...merged.querySelectorAll('[data-step]')].every((e) => e.classList.contains('bg-merged'))).toBe(true)
    expect(merged.querySelector('[data-step="merged"]')).toHaveAttribute('title', 'Merged: done — not released yet, it ships with the next release (v0.118.0)\nAgent → PR → CI → Merged')
    expect(within(merged).getByText('merged')).toBeInTheDocument()
    // The landing label is the word, and its step is red.
    const red = rows[1]!
    expect(red.querySelector('[data-release-word]')).toHaveTextContent('landing: CI red')
    expect(red.querySelector('[data-step="CI"]')).toHaveAttribute('data-step-state', 'red')
    expect(red.querySelector('[data-step="CI"]')).toHaveAttribute('title', 'CI: failed — landing: CI red\nAgent → PR → CI → Merged')
    expect(rows[3]!.querySelector('[data-release-word]')).toHaveTextContent('no PR yet')
    expect(rows[3]!.querySelector('[data-step="PR"]')).toHaveAttribute('title', 'Pull request: none yet — the agent has not opened one\nAgent → PR → CI → Merged')
    expect([...rows[3]!.querySelectorAll('[data-step]')].map((e) => e.getAttribute('data-step-state'))).toEqual(['done', 'off', 'off', 'off'])
    // A pull request row goes to its detail on the Pipeline.
    expect(within(merged).getByRole('link')).toHaveAttribute('href', expect.stringContaining('pipeline'))
  })

  it('says beside the word what each row waits for, its age and its CI per OS', () => {
    const stats = statsFixture()
    stats.board!.cards.find((c) => c.number === 631)!.os = [
      { os: 'linux', state: 'pass', checks: 3 },
      { os: 'windows', state: 'running', since: NOW - 4 * 60_000, checks: 2 },
      { os: 'macos', state: 'running', since: NOW - 6 * 60_000, checks: 2 },
    ]
    stats.board!.cards.find((c) => c.number === 633)!.ci_ms = 14 * 60_000
    render(<ReleasePlan plan={planForRepo(withKinds(), '/w/caprock', stats, NOW)} />)
    const row = (n: number) => document.querySelector<HTMLElement>(`[data-release-row="${n}"]`)!
    // Running: which OS it waits for and since when; the CI step breathes.
    expect(row(631).querySelector('[data-release-wait]')).toHaveTextContent('CI on macOS, Windows · 6m')
    expect(row(631).querySelector('[data-release-wait]')!.getAttribute('title')).toMatch(/usually 11m/)
    const ci = row(631).querySelector('[data-step="CI"]')!
    expect(ci).toHaveAttribute('data-step-state', 'now')
    expect(ci).toHaveClass('release-step-pulse')
    expect(ci).toHaveAttribute('title', 'CI: under way — CI running\nAgent → PR → CI → Merged')
    // A dot per OS, macOS · Linux · Windows, each named.
    const dots = [...row(631).querySelectorAll('[data-os]')]
    expect(dots.map((d) => [d.getAttribute('data-os'), d.getAttribute('data-os-state')])).toEqual([['macos', 'running'], ['linux', 'pass'], ['windows', 'running']])
    expect(dots[0]).toHaveAttribute('title', 'macOS: running 6m (2 checks)')
    expect(dots[1]).toHaveAttribute('title', 'Linux: passed (3 checks)')
    // CI time: running, so far over the usual; the agent cost recorded on it, "—" where none was.
    expect(row(631).querySelector('[data-release-citime]')).toHaveTextContent('6m / ~11m')
    expect(row(631).querySelector('[data-release-cost]')).toHaveTextContent('$5.10')
    expect(row(631).querySelector('[data-release-cost]')!.getAttribute('title')).toMatch(/over 2 sessions, at API list price, not a bill/)
    expect(row(633).querySelector('[data-release-citime]')).toHaveTextContent('14m +27%')
    expect(row(633).querySelector('[data-release-citime]')).toHaveClass('text-warn')
    expect(document.querySelector('[data-release-row^="s:"] [data-release-cost]')).toHaveTextContent('$2.50')
    // Age since opened.
    expect(row(631).querySelector('[data-release-age]')).toHaveTextContent('30m')
    expect(row(633).querySelector('[data-release-age]')).toHaveTextContent('1h')
    // Ready waits for a merge; merged for a release, the usual lag on hover; no dots without OS-named checks.
    expect(row(633).querySelector('[data-release-wait]')).toHaveTextContent('a merge')
    expect(row(633).querySelector('[data-release-ci]')).toBeNull()
    expect(row(630).querySelector('[data-release-wait]')).toHaveTextContent('the next release')
    expect(row(630).querySelector('[data-release-wait]')!.getAttribute('title')).toMatch(/usually released in ~2h/)
    // The agent asking for a permission waits on the person.
    const agent = document.querySelector<HTMLElement>('[data-release-row^="s:"]')!
    expect(agent.querySelector('[data-release-wait]')).toHaveTextContent('your permission')
    expect(agent.querySelector('[data-release-wait]')).toHaveClass('text-warn')
  })

  it('drops the extra columns first as the container narrows, the bar growing with the row', () => {
    const { unmount } = render(<ReleasePlan plan={plan()} />)
    const rows = document.querySelector<HTMLElement>('[data-release-rows]')!
    // A container query on the plan, not the window: the right panel and the Pipeline differ.
    expect(rows.parentElement).toHaveClass('@container/plan')
    // Below 520px: title, bar, word; the bar's track a share of the row, never fixed.
    expect(rows.className).toContain('grid-cols-[minmax(0,1.4fr)_minmax(88px,1fr)_auto]')
    expect(rows.className).toContain('@[840px]/plan:grid-cols-[minmax(0,1.4fr)_minmax(88px,1fr)_repeat(6,auto)]')
    const r = document.querySelector<HTMLElement>('[data-release-row="631"]')!
    const col = (k: string) => r.querySelector<HTMLElement>(`[data-release-col="${k}"]`)!
    // Hidden until their width: the age drops first, then CI time, CI per OS, cost; what it waits for last.
    expect(col('age')).toHaveClass('hidden', '@[840px]/plan:block')
    expect(col('citime')).toHaveClass('hidden', '@[760px]/plan:block')
    expect(col('ci')).toHaveClass('hidden', '@[680px]/plan:block')
    expect(col('cost')).toHaveClass('hidden', '@[600px]/plan:block')
    expect(col('wait')).toHaveClass('hidden', '@[520px]/plan:block')
    expect(r.querySelector('[data-release-bar]')).toHaveClass('w-full')
    unmount()
  })

  // Owner, 2026-10-19, translated: the titles were unreadable in the right
  // panel; only a pull request's title, a branch and when it was pushed matter.
  it('in the right panel: no bars, the title over the full width, then state · age; blocked pull requests first', () => {
    render(<ReleasePlan plan={plan()} compact now={NOW} />)
    expect(document.querySelector('[data-release-bar]')).toBeNull()
    expect(document.querySelector('[data-release-col]')).toBeNull()
    // The heading: the version, next, and the last release; the long line is gone.
    expect(screen.getByRole('heading', { name: '0.118.0' })).toBeInTheDocument()
    expect(document.querySelector('[data-line-part]')).toBeNull()
    expect(document.querySelector('[data-release-since]')!.textContent).toMatch(/^·last v0\.117\.4 2h ago$/)
    const heads = [...document.querySelectorAll('[data-release-section]')].map((e) => e.textContent)
    expect(heads).toEqual(['Shipping (1 merged, not released)', 'Open PRs (2)', 'Agents working (1)'])
    const row = (n: number | string) => document.querySelector<HTMLElement>(`[data-release-row="${n}"]`)!
    // The merged one: plain words, its age since the merge.
    expect(row(630).querySelector('[data-release-meta]')).toHaveTextContent(/^merged · not released·50m$/)
    // 631's landing label says CI red: blocked, marked, first; 633 is ready.
    const prs = [...document.querySelectorAll<HTMLElement>('[data-release-rank]')].filter((e) => e.dataset.stage !== 'merged' && !e.dataset.releaseRow!.startsWith('s:'))
    expect(prs.map((e) => e.dataset.releaseRow)).toEqual(['631', '633'])
    expect(row(631).querySelector('[data-release-state]')).toHaveTextContent('CI failed')
    expect(row(631).querySelector('[data-release-blocked]')).toHaveTextContent('!')
    expect(row(633).querySelector('[data-release-state]')).toHaveTextContent('ready')
    expect(row(633).querySelector('[data-release-blocked]')).toBeNull()
    // The title wraps to two lines at most, never cut to a few letters.
    expect(within(row(633)).getByRole('link', { name: /input highlight/ })).toHaveClass('line-clamp-2')
  })

  it('opens a row in place when the page asks to', () => {
    const onOpen = vi.fn()
    render(<ReleasePlan plan={plan()} onOpen={onOpen} />)
    fireEvent.click(screen.getByRole('button', { name: /#630/ }))
    expect(onOpen).toHaveBeenCalledWith(630)
  })

  it('says Next release without a number when the entries say no kind', () => {
    render(<ReleasePlan plan={planForRepo(workFixture(), '/w/caprock', statsFixture(), NOW)} />)
    expect(screen.getByRole('heading', { name: 'Next release' }).title).toMatch(/No number/)
  })

  it('says Next release once when no version is predicted: the line does not repeat it', () => {
    const p = planForRepo(workFixture(), '/w/caprock', statsFixture(), NOW)
    expect(p.line?.[0]?.key).toBe('head')
    const { container } = render(<ReleasePlan plan={p} />)
    const header = container.querySelector('header')!
    expect(header.textContent!.match(/Next release/g)).toHaveLength(1)
    expect(container.querySelector('[data-line-part="head"]')).toBeNull()
  })

  // Owner, 2026-10-18, translated, of caprock-web: eighteen merged pull
  // requests under Next release, each waiting for a release that never comes.
  it('has no next release where the repository ships on merge: one line, open work, and a short Merged recently', () => {
    const stats = statsFixture()
    stats.board!.ships_by = 'merge'
    for (const n of [640, 641, 642, 643]) {
      stats.prs!.push({ number: n, url: `u/${n}`, title: `site page ${n}`, state: 'merged', head: `p/${n}`, created_at: NOW - 900 * 60_000, merged_at: NOW - (700 - n) * 60_000 })
      stats.board!.cards.push({ number: n, stage: 'merged', stage_at: NOW - (700 - n) * 60_000, spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] } })
    }
    const p = planForRepo(withKinds(), '/w/caprock', stats, NOW)
    expect(p.next).toBeUndefined()
    render(<ReleasePlan plan={p} />)
    expect(screen.queryByRole('heading')).toBeNull()
    expect(document.querySelector('[data-release-since]')).toHaveTextContent('No releases here: work ships when it merges')
    expect(document.querySelector('[data-release-plan]')).toHaveAttribute('data-release-ships', 'merge')
    // The open ones are in flight, their bars ending at merged as everywhere.
    const open = document.querySelector('[data-release-row="631"]')!
    expect([...open.querySelectorAll('[data-step]')].map((e) => e.getAttribute('data-step'))).toEqual(['agent', 'PR', 'CI', 'merged'])
    // The merges are done: the three newest of six (#630 50m ago, then #643…), under Merged recently, the bar full.
    expect(document.querySelector('[data-release-later="merged"]')).toHaveTextContent('Merged recently')
    const merges = [...document.querySelectorAll('[data-release-row][data-stage="merged"]')].map((e) => e.getAttribute('data-release-row'))
    expect(merges).toEqual(['630', '643', '642'])
    const full = document.querySelector('[data-release-row="643"]')!
    expect([...full.querySelectorAll('[data-step]')].map((e) => e.getAttribute('data-step-state'))).toEqual(['done', 'done', 'done', 'done'])
    expect(full.querySelector('[data-release-wait]')).toBeNull()
  })

  it('fills a merge’s bar and claims no release wait when nothing read says whether releases are cut', () => {
    const stats = statsFixture()
    delete stats.board!.ships_by
    render(<ReleasePlan plan={planForRepo(withKinds(), '/w/caprock', stats, NOW)} />)
    const row = document.querySelector('[data-release-row="630"]')!
    expect(row.querySelector('[data-step="released"]')).toBeNull()
    expect([...row.querySelectorAll('[data-step]')].map((e) => e.getAttribute('data-step-state'))).toEqual(['done', 'done', 'done', 'done'])
    expect(row.querySelector('[data-step="merged"]')).toHaveAttribute('title', 'Merged: done\nAgent → PR → CI → Merged')
  })
})

// Owner, 2026-10-17, translated, of an idle agent's row: "from here I want
// to go into the session". It goes as a Waiting for you row does.
describe('a row opens its session', () => {
  afterEach(() => { location.hash = '' })

  it('an agent row is a button: in the app it opens the session\'s tab, by click or keyboard', () => {
    const onOpenSession = vi.fn()
    render(
      <PipelineHostContext.Provider value={{ onOpenSession }}>
        <ReleasePlan plan={plan()} />
      </PipelineHostContext.Provider>,
    )
    const agent = document.querySelector<HTMLElement>('[data-release-row^="s:"]')!
    const btn = within(agent).getByRole('button', { name: /^Open the session: / })
    expect(btn).toHaveAttribute('title', expect.stringMatching(/^Open the session: /))
    fireEvent.click(btn)
    expect(onOpenSession).toHaveBeenCalledWith('s2')
    // A native button: Enter and Space press it, and it takes focus.
    btn.focus()
    expect(document.activeElement).toBe(btn)
  })

  it('in a browser, an agent row goes to the session\'s page: its timeline when another terminal holds it', () => {
    render(<ReleasePlan plan={plan()} />)
    const agent = document.querySelector<HTMLElement>('[data-release-row^="s:"]')!
    fireEvent.click(within(agent).getByRole('button', { name: /^Open the session: / }))
    expect(location.hash).toMatch(/^#\/session\/s2\?tab=timeline/)
  })

  it('a pull request row keeps its link and adds an Open session button when an agent is on it', () => {
    const onOpenSession = vi.fn()
    const onOpen = vi.fn()
    render(
      <PipelineHostContext.Provider value={{ onOpenSession }}>
        <ReleasePlan plan={plan()} onOpen={onOpen} />
      </PipelineHostContext.Provider>,
    )
    const row = (n: number) => document.querySelector<HTMLElement>(`[data-release-row="${n}"]`)!
    fireEvent.click(within(row(631)).getByRole('button', { name: /^Open session: / }))
    expect(onOpenSession).toHaveBeenCalledWith('s1')
    expect(onOpen).not.toHaveBeenCalled()
    fireEvent.click(within(row(631)).getByRole('button', { name: /folder search/ }))
    expect(onOpen).toHaveBeenCalledWith(631)
    // No agent recorded on a merged one: no button.
    expect(within(row(630)).queryByRole('button', { name: /^Open session/ })).toBeNull()
  })

  it('in a browser, a pull request row\'s button opens the terminal of a session Caprock holds', () => {
    render(<ReleasePlan plan={plan()} />)
    fireEvent.click(within(document.querySelector<HTMLElement>('[data-release-row="631"]')!).getByRole('button', { name: /^Open session: / }))
    expect(location.hash).toBe('#/session/s1?tab=terminal')
  })

  it('on the phone, an agent row is a tap target into the session\'s chat', () => {
    render(<ReleasePlan plan={plan()} phone />)
    const agent = document.querySelector<HTMLElement>('[data-release-row^="s:"]')!
    const a = within(agent).getByRole('link')
    expect(a).toHaveAttribute('href', '#/session/s2?tab=chat')
    expect(a).toHaveAttribute('title', expect.stringMatching(/^Open the session: /))
  })
})

describe('where it is drawn', () => {
  it('is the Work page’s third view, Release, beside List and Kanban, remembered', () => {
    render(<WorkView work={withKinds()} stats={new Map([['/w/caprock', statsFixture()]])} now={NOW} passed={0} />)
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual(['List', 'Kanban', 'Release'])
    fireEvent.click(screen.getByRole('tab', { name: 'Release' }))
    expect(localStorage.getItem('caprock.work.view')).toBe('release')
    const plans = [...document.querySelectorAll('[data-release-plan]')].map((e) => e.getAttribute('data-release-plan'))
    expect(plans).toEqual(['caprock', 'site'])
    expect(screen.getByRole('heading', { name: '0.118.0' })).toBeInTheDocument()
    // The strip the other views carry is the plan's heading here.
    expect(document.querySelector('[data-work-next-release]')).toBeNull()
  })

  // The release notes of 2026-11-19 are the right panel's alone.
  it('keeps the Work page’s and the phone’s rows: pull requests, merges and agents in their sections', () => {
    const { unmount } = render(<WorkView work={withKinds()} stats={new Map([['/w/caprock', statsFixture()]])} now={NOW} passed={0} />)
    fireEvent.click(screen.getByRole('tab', { name: 'Release' }))
    const sections = () => [...document.querySelectorAll('[data-release-plan="caprock"] [data-release-section]')].map((e) => e.firstChild?.textContent)
    expect(sections()).toEqual(['In this release · 1 merged', 'Pull requests · 2 open', 'Agents working now · 1'])
    expect(document.querySelector('[data-release-entries]')).toBeNull()
    unmount()
    render(<ReleasePlan plan={plan()} phone />)
    expect(document.querySelector('[data-release-phone]')).not.toBeNull()
    expect(sections()).toEqual(['In this release · 1 merged', 'Pull requests · 2 open', 'Agents working now · 1'])
    expect(document.querySelector('[data-release-via]')).toBeNull()
    // The stage dots are the right panel's alone.
    expect(document.querySelector('[data-release-strip]')).toBeNull()
  })

  // Coordinator, 2026-11-19: the Work page counts the default branch's entries only.
  it('leaves the batch PR’s entries out of the Work page: its strip and the plan’s version', () => {
    const w = withKinds()
    w.repos[0]!.unreleased = { ref: 'origin/master', items: ['**a:** on master', '**b:** on the batch'], count: 2, kinds: { Fixed: 1, Added: 1 }, via: { number: 631, head: 'feat/folder-search', sha: 'abc' },
      entries: [{ text: 'on master', kind: 'Fixed', source: 'master' }, { text: 'on the batch', kind: 'Added', source: 'pr' }] }
    render(<WorkView work={w} stats={new Map([['/w/caprock', statsFixture()]])} now={NOW} passed={0} />)
    const notes = document.querySelector('[data-work-unreleased]')!
    expect([...notes.querySelectorAll('li')].map((e) => e.textContent)).toEqual(['**a:** on master'])
    fireEvent.click(screen.getByRole('tab', { name: 'Release' }))
    // A patch from the merged entry, not the batch's Added.
    expect(screen.getByRole('heading', { name: '0.117.5' })).toBeInTheDocument()
  })

  it('is the right panel’s Release section: the kept Pipeline answer and one Work read, again on GitHub news only', async () => {
    h.data = withKinds()
    writeDeck('stats:/w/caprock', statsFixture())
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    expect(await within(region).findByRole('heading', { name: 'Next release 0.118.0' })).toBeInTheDocument()
    // The entries behind one folded row (owner, 2026-11-30): opened, they are there.
    fireEvent.click(region.querySelector('[data-release-notes-toggle]')!)
    expect(region.querySelectorAll('[data-release-entry]').length).toBeGreaterThan(0)
    expect(h.work).toBe(1)
    vi.useFakeTimers()
    try {
      // A turn of the agent beside it reads nothing again; GitHub news does.
      act(() => { live.handle({ type: 'session', data: {} } as never) })
      await act(async () => { await vi.advanceTimersByTimeAsync(1500) })
      expect(h.work).toBe(1)
      act(() => { live.handle({ type: 'github', data: {} } as never) })
      await act(async () => { await vi.advanceTimersByTimeAsync(1500) })
      expect(h.work).toBe(2)
    } finally {
      vi.useRealTimers()
    }
  })

  // Owner, 2026-11-19, translated: "the Release section is unclear, it looks
  // more like a list of PRs". Variant A: the strip, the version and why, the
  // entries by kind, the batch PR as one line, what is not in it folded.
  it('reads as release notes: the strip, the version and why, the entries by kind, the batch as one via line', async () => {
    const w = withKinds()
    w.repos[0]!.unreleased = {
      ref: 'origin/master', items: ['x', 'y', 'z'], count: 3, kinds: { Changed: 1, Fixed: 2 }, via: { number: 631, head: 'feat/folder-search', sha: 'abc' },
      entries: [
        { text: 'merged already, on the default branch.', scope: 'db', kind: 'Fixed', source: 'master' },
        { text: 'Folded CI second line under the word CI', scope: 'ui', kind: 'Changed', source: 'pr' },
        { text: 'PR from another repo no longer shows as this one’s', scope: 'ui', kind: 'Fixed', source: 'pr' },
      ],
    }
    h.data = w
    writeDeck('stats:/w/caprock', statsFixture())
    const subs = { working: [{ agent_id: 'a1', description: 'Port the ring', tool_calls: 3, started_at: Date.now() - 12 * 60_000, last_at: Date.now(), running: true, asking: false }], finished: 0 }
    render(<SessionSubagents.Provider value={subs}><CockpitRelease sessionId="s1" repoRoot="/w/caprock" /></SessionSubagents.Provider>)
    const region = await screen.findByRole('region', { name: 'Release' })
    // A patch: no Added entry, predicted from the batch PR's fragments too.
    await within(region).findByRole('heading', { name: 'Next release 0.117.5' })
    // The version first, the stage dots under it.
    const plan = region.querySelector('[data-release-plan]')!
    expect(plan.firstElementChild).toHaveAttribute('data-release-group', 'head')
    expect(plan.firstElementChild!.lastElementChild).toHaveAttribute('data-release-strip')
    expect(region.querySelector('[data-release-head]')).toHaveTextContent(/^Next release 0\.117\.5·patch · fixes only·last release (\d+[mhd] ago|just now)$/)
    // Grouped by kind in Keep a Changelog order, each in its own words,
    // behind one folded row with the counts (owner, 2026-11-30).
    expect(region.querySelector('[data-release-notes-counts]')).toHaveTextContent(/^1 changed · 2 fixed$/)
    fireEvent.click(region.querySelector('[data-release-notes-toggle]')!)
    const kinds = [...region.querySelectorAll('[data-release-kind]')]
    expect(kinds.map((k) => k.querySelector('h5')!.textContent)).toEqual(['Changed', 'Fixed'])
    expect([...kinds[1]!.querySelectorAll('li')].map((e) => e.textContent)).toEqual(['•merged already, on the default branch.', '•PR from another repo no longer shows as this one’s'])
    expect(kinds[1]!.querySelector('[data-release-kind-count]')).toHaveTextContent('2')
    // Two lines at most (owner, 2026-11-20: one line cut every entry mid-word at 330px).
    expect(kinds[0]!.querySelector('li > span:last-child')).toHaveClass('line-clamp-2')
    // One grid for every heading (owner, 2026-11-24): the cockpit's chevron
    // first, then the word, then the count in a column of its own.
    expect(region.querySelector('[data-release-entries]')).toHaveClass('grid-cols-[12px_auto_auto_minmax(0,1fr)]')
    const head = kinds[1]!.querySelector('button')!
    expect(head).toHaveClass('grid-cols-subgrid', 'col-span-full')
    expect([...head.children].map((c) => c.tagName.toLowerCase())).toEqual(['svg', 'h5', 'span'])
    expect(head.firstElementChild).toHaveClass('rotate-90')
    expect(head.textContent).not.toContain('▸')
    // A kind folds on its heading, and opens again.
    expect(head).toHaveAttribute('aria-expanded', 'true')
    fireEvent.click(head)
    expect(kinds[1]!.querySelector('ul')).toBeNull()
    expect(head).toHaveAttribute('aria-expanded', 'false')
    expect(head.firstElementChild).not.toHaveClass('rotate-90')
    fireEvent.click(head)
    expect(kinds[1]!.querySelectorAll('li')).toHaveLength(2)
    expect(kinds[0]!.querySelector('li')).toHaveAttribute('data-release-entry', 'pr')
    // The batch: one line with its checks and what it waits for; it opens as a row did.
    const via = region.querySelector<HTMLAnchorElement>('[data-release-via]')!
    expect(via).toHaveTextContent('via#631●CI running·checks running')
    expect(via.getAttribute('href')).toContain('pr=631')
    // No pull request rows, no merged rows, no agent rows: the CI and
    // Subagents sections say those.
    expect(region.querySelector('[data-release-row="630"]')).toBeNull()
    expect(region.querySelector('[data-release-row="sa:a1"]')).toBeNull()
    expect(region.textContent).not.toMatch(/Open PRs|Shipping \(|Agents working/)
    // The other open pull request is not in it yet, folded.
    const later = region.querySelector('[data-release-section="branch"]')!
    expect(later).toHaveTextContent('Not in it yet: 1 other PR▸')
    expect(region.querySelector('[data-release-row="633"]')).toBeNull()
    fireEvent.click(later)
    expect(region.querySelector('[data-release-row="633"] [data-release-state]')).toHaveTextContent('ready')
  })

  // Owner, 2026-11-23, variants 1A and 2A: the version a waiting feature
  // would make, and each other PR on one line with its checks per OS.
  it('says the version the open PRs would make, and lists each on one line with M W L squares', async () => {
    const w = workFixture()
    w.repos[0]!.unreleased = { ref: 'origin/master', items: ['a'], count: 1, kinds: { Fixed: 1 } }
    h.data = w
    const stats = statsFixture()
    stats.prs!.find((p) => p.number === 633)!.title = 'feat(ui): input highlight'
    Object.assign(stats.board!.cards.find((x) => x.number === 633)!, {
      stage: 'open', ci: 'running',
      os: [{ os: 'linux', state: 'pass', checks: 3 }, { os: 'macos', state: 'fail', checks: 3, names: ['go (macos-14)'] }, { os: 'windows', state: 'running', since: Date.now() - 60_000, checks: 3, names: ['e2e (windows-latest)'] }],
    })
    writeDeck('stats:/w/caprock', stats)
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    // One number (owner, 2026-11-25): the version with the queued feature,
    // its bump, and what it waits for; no second *0.118.0 once #633 lands*.
    await within(region).findByRole('heading', { name: 'Next release 0.118.0' })
    expect(region.querySelector('[data-release-why]')).toHaveTextContent(/^minor · waits for #633$/)
    expect(region.querySelector('[data-release-version]')!.getAttribute('title')).toMatch(/^0\.117\.5 is what the default branch holds now \(patch\)\..*\n1 feature waiting\.\n/s)
    expect(region.textContent).not.toMatch(/0\.117\.5|once #633 lands/)
    const hint = region.querySelector('[data-release-hint]')!
    expect(hint).toHaveAttribute('data-release-hint', '0.118.0')
    expect(hint.querySelector('[data-release-hint-text]')).toBeNull()
    expect(hint.querySelector('[data-release-hint-sub]')).toBeNull()
    expect(hint.querySelectorAll('[data-release-hint-rows] > li')).toHaveLength(1)
    expect(hint.querySelector('[data-release-row="633"] [data-release-kind]')).toHaveTextContent(/^feat$/)
    expect(hint.querySelector('[data-release-row="633"] a')!.getAttribute('href')).toContain('pr=633')
    expect(hint.querySelector('[data-release-hint-more]')).toBeNull()
    fireEvent.click(region.querySelector('[data-release-section="branch"]')!)
    const row = region.querySelector('[data-release-later] [data-release-row="633"]')!
    expect(row.closest('ul')).toHaveClass('font-sans')
    expect(row.querySelector('[data-release-kind]')).toHaveTextContent(/^feat$/)
    expect(row.querySelector('[data-release-title]')).toHaveTextContent(/^Input highlight$/)
    expect(row.querySelector('[data-release-title]')).toHaveClass('truncate')
    expect(row.querySelector('[data-release-number]')).toHaveTextContent('#633')
    const sq = [...row.querySelectorAll('[data-os]')]
    // Each tile is the OS's glyph, not a letter (owner, 2026-11-23, variant
    // A1): the tile neutral, the glyph in the state's colour.
    expect(sq.map((s) => `${s.querySelector('[data-os-glyph]')!.getAttribute('data-os-glyph')}:${s.getAttribute('data-os-state')}`)).toEqual(['macos:fail', 'windows:running', 'linux:pass'])
    expect(sq.map((s) => s.textContent)).toEqual(['', '', ''])
    expect(sq[0]).toHaveClass('size-[15px]', 'border-[var(--app-hairline)]', 'text-danger')
    expect(sq[0]!.className).not.toMatch(/\bbg-/)
    expect(sq[1]).toHaveClass('text-warn')
    expect(sq[2]).toHaveClass('text-ok')
    expect(sq[0]!.querySelector('svg')).toHaveAttribute('aria-hidden')
    expect(sq[0]).toHaveAttribute('title', 'macOS: failed: go (macos-14)')
    expect(row.querySelector('[data-release-os]')!.getAttribute('aria-label')).toMatch(/^CI: macOS: failed: go \(macos-14\); Windows: running 1m: e2e \(windows-latest\); Linux: passed \(3 checks\)$/)
    // The squares say the CI state: no state word beside them.
    expect(row.querySelector('[data-release-state]')).toBeNull()
    expect(row.querySelector('a')!.getAttribute('href')).toContain('pr=633')
  })

  // Owner, 2026-11-25: one number. Nothing queued that would raise it — no
  // kind said, or a fix over a patch — and the heading is as it was.
  it.each([['nothing queued', 'input highlight'], ['a fix queued on a patch', 'fix(ui): input highlight']])('keeps the default branch’s version with %s', async (_, title) => {
    const w = workFixture()
    w.repos[0]!.unreleased = { ref: 'origin/master', items: ['a'], count: 1, kinds: { Fixed: 1 } }
    h.data = w
    const stats = statsFixture()
    stats.prs!.find((p) => p.number === 633)!.title = title
    writeDeck('stats:/w/caprock', stats)
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    await within(region).findByRole('heading', { name: 'Next release 0.117.5' })
    expect(region.querySelector('[data-release-why]')).toHaveTextContent(/^patch · fixes only$/)
    expect(region.querySelector('[data-release-hint]')).toBeNull()
    expect(region.textContent).not.toMatch(/waits for/)
  })

  // Owner, 2026-11-23: the hint's *#1017 #1030 …* said nothing; the open
  // PRs as rows, five then *+N more*, and the PR the release waits for
  // always on view.
  it('draws the hint’s PRs as rows, five then +N more, and links the waited-for PR when no row names it', async () => {
    const w = workFixture()
    w.repos[0]!.unreleased = {
      ref: 'origin/master', items: ['a'], count: 1, kinds: { Fixed: 1 }, via: { number: 999, head: 'batch/next', sha: 'abc' },
      entries: [{ text: 'a fix on the batch branch', scope: 'ui', kind: 'Fixed', source: 'pr' }],
    }
    h.data = w
    const stats = statsFixture()
    stats.prs!.find((p) => p.number === 633)!.title = 'feat(ui): input highlight'
    // Nothing merged since the tag: the release waits for the batch.
    stats.prs = stats.prs!.filter((p) => p.state !== 'merged')
    stats.board!.cards = stats.board!.cards.filter((c) => c.stage !== 'merged' && c.stage !== 'released')
    for (let i = 0; i < 6; i++) {
      stats.prs!.push({ number: 700 + i, url: `https://github.com/dspv/caprock/pull/${700 + i}`, title: `${i % 2 ? 'fix' : 'feat'}(ui): change ${i} with a long title that will not fit`, state: 'open', head: `feat/c${i}`, created_at: NOW - (i + 1) * 60_000 })
    }
    writeDeck('stats:/w/caprock', stats)
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    await within(region).findByRole('heading', { name: 'Next release 0.118.0' })
    expect(region.querySelector('[data-release-why]')).toHaveTextContent(/^minor · waits for 7 PRs$/)
    const hint = region.querySelector('[data-release-hint]')!
    expect(hint.querySelector('[data-release-hint-text]')).toBeNull()
    const rows = () => [...hint.querySelectorAll('[data-release-hint-rows] > li')]
    expect(rows()).toHaveLength(5)
    expect(rows().every((r) => r.querySelector('[data-release-title]')!.classList.contains('truncate'))).toBe(true)
    const more = hint.querySelector('[data-release-hint-more]')!
    expect(more).toHaveTextContent(/^\+2 more$/)
    fireEvent.click(more)
    expect(rows()).toHaveLength(7)
    expect(hint.querySelector('[data-release-hint-more]')).toBeNull()
    // #999 is in no row: the words under the steps open it on the Pipeline.
    const words = region.querySelector('[data-release-stage-words]')!
    expect(words).toHaveTextContent(/^Waiting for #999 to merge/)
    expect(words.tagName).toBe('A')
    expect(words.getAttribute('href')).toContain('pr=999')
    expect(hint.querySelector('[data-release-waited]')).toBeNull()
  })

  it('puts the waited-for PR first among the hint’s rows, so +N more never hides it', () => {
    const plan = planForRepo(workFixture(), '/w/caprock', statsFixture(), NOW)
    const prs = plan.rows.filter((r) => r.section === 'pr')
    const nums = prs.map((r) => r.number!)
    expect(nums.length).toBeGreaterThan(1)
    const last = hintRowsOf(prs, nums).at(-1)!.number!
    expect(hintRowsOf(prs, nums, last)[0]!.number).toBe(last)
    expect(hintRowsOf(prs, nums, last)).toHaveLength(nums.length)
    // Only the PRs the hint counted.
    expect(hintRowsOf(prs, [nums[0]!]).map((r) => r.number)).toEqual([nums[0]])
  })

  it('says a batch PR’s red CI on its via line, the failing check in plain words', async () => {
    const w = withKinds()
    w.repos[0]!.unreleased!.via = { number: 631, head: 'feat/folder-search', sha: 'abc' }
    h.data = w
    const stats = statsFixture()
    const c = stats.board!.cards.find((x) => x.number === 631)!
    Object.assign(c, { ci: 'fail', why: 'ci', stage: 'fix', failed: ['go (windows-latest)'] })
    writeDeck('stats:/w/caprock', stats)
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    await within(region).findByRole('heading', { name: 'Next release 0.118.0' })
    const via = region.querySelector('[data-release-via]')!
    expect(via.querySelector('[data-via-ci]')).toHaveAttribute('data-via-ci', 'fail')
    expect(via.querySelector('[data-via-state]')).toHaveTextContent(/^go failed$/)
    expect(via.querySelector('[data-via-state]')).toHaveClass('text-danger')
  })

  // Owner, 2026-10-18 (revisited 2026-11-19): the pushed branches stay, as
  // one folded line; the subagents are the Subagents section's.
  it('folds the pushed branches with no pull request into Not in it yet, remembered per viewer', async () => {
    h.data = withKinds()
    writeDeck('stats:/w/caprock', statsFixture())
    writeDeck('branches:/w/caprock', { connected: true, repo: 'dspv/caprock', default: 'master', base: 'origin/master', fetched_at: NOW,
      branches: [{ name: 'feat/batch-1', local: false, remote: true, ahead: 2, behind: 0, committed_ms: Date.now() - 30 * 60_000, cost_usd: 0, sessions: 0, agents: [], activity_at: 0, subject: 'fix(deck): the ring' }] })
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    await within(region).findByRole('heading', { name: 'Next release 0.118.0' })
    const later = region.querySelector('[data-release-section="branch"]')!
    await within(region).findByText(/1 branch, no PR/)
    expect(later).toHaveTextContent('Not in it yet: 1 branch, no PR · 2 other PRs▸')
    // Folded by default; the line opens it, remembered per viewer.
    expect(region.querySelector('[data-release-row="b:feat/batch-1"]')).toBeNull()
    fireEvent.click(later)
    expect(later).toHaveAttribute('aria-expanded', 'true')
    expect(localStorage.getItem('caprock.panel.folds')).toContain('release-branches-shown')
    // One line: the name and the age; the subject on hover; the row opens the comparison.
    const branch = region.querySelector('[data-release-row="b:feat/batch-1"]')!
    expect(branch).toHaveTextContent(/^feat\/batch-130m$/)
    const link = branch.querySelector('a')!
    expect(link).toHaveAttribute('href', 'https://github.com/dspv/caprock/compare/master...feat/batch-1')
    expect(link.title).toContain('fix(deck): the ring')
  })

  it('shows five pushed branches, then Show all N, and the week-old ones behind +N older; carried branches are not listed', async () => {
    h.data = withKinds()
    writeDeck('stats:/w/caprock', statsFixture())
    const br = (i: number, ago: number) => ({ name: `fix/b-${i}`, local: false, remote: true, ahead: 1, behind: 0, committed_ms: Date.now() - ago, cost_usd: 0, sessions: 0, agents: [], activity_at: 0, subject: `fix(b): change ${i}` })
    const HOUR = 3_600_000
    writeDeck('branches:/w/caprock', { connected: true, repo: 'dspv/caprock', default: 'master', base: 'origin/master', fetched_at: NOW,
      branches: [...Array.from({ length: 7 }, (_, i) => br(i, (i + 1) * HOUR)), br(7, 9 * 24 * HOUR), br(8, 10 * 24 * HOUR),
        { ...br(9, HOUR), in_pr: 631 }, { ...br(10, HOUR), in_pr: 631 }] })
    localStorage.setItem('caprock.panel.folds', JSON.stringify(['release-branches-shown']))
    resetPanelFolds()
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    await within(region).findByRole('heading', { name: 'Next release 0.118.0' })
    const rows = () => [...region.querySelectorAll('[data-stage="branch"]')].map((e) => e.getAttribute('data-release-row'))
    await within(region).findByText(/7 branches, no PR/)
    expect(region.querySelector('[data-release-section="branch"]')!.textContent).toBe('Not in it yet: 7 branches, no PR · 2 other PRs▸')
    expect(rows()).toEqual(['b:fix/b-0', 'b:fix/b-1', 'b:fix/b-2', 'b:fix/b-3', 'b:fix/b-4'])
    fireEvent.click(within(region).getByRole('button', { name: 'Show all 7' }))
    expect(rows()).toHaveLength(7)
    fireEvent.click(within(region).getByRole('button', { name: '+2 older' }))
    expect(rows()).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8].map((i) => `b:fix/b-${i}`))
    expect(region.querySelector('[data-release-older]')).toBeNull()
  })

  // Owner, 2026-11-16: the section vanished after every release.
  it('keeps the Release section with one line and no stage dots when nothing is new since the last tag', async () => {
    const w = workFixture()
    h.data = { ...w, sessions: [], repos: w.repos.map((r) => ({ ...r, unreleased: undefined })) }
    render(<CockpitRelease sessionId="s1" repoRoot="/w/caprock" />)
    const region = await screen.findByRole('region', { name: 'Release' })
    await within(region).findByText(/Nothing new since v0\.117\.4/)
    expect(region).toHaveAttribute('data-release-empty')
    expect(region.querySelector('[data-release-head]')).toHaveTextContent(/^Nothing new since v0\.117\.4·(\d+[mhd] ago|just now)$/)
    expect(region.querySelector('[data-release-strip]')).toBeNull()
    expect(region.querySelector('[data-release-entries]')).toBeNull()
  })

  it('draws nothing in the right panel for a session outside a repository', () => {
    const { container } = render(<CockpitRelease sessionId="s1" />)
    expect(container).toBeEmptyDOMElement()
    expect(h.work).toBe(0)
  })
})

// Owner, 2026-10-16, translated: "it's not clear how releases go and where".
describe('the release status on the plan', () => {
  it('draws the bump and why beside the version, the stages as pills, and the last release', () => {
    const status = releaseStatus({ lastTag: { name: 'v0.117.4', at: NOW - 7_500_000 }, unreleased: withKinds().repos[0]!.unreleased, merged: 1,
      prs: [], releases: [{ tag: 'v0.117.4', url: 'https://github.com/o/r/releases/tag/v0.117.4', published_at: NOW - 7_500_000, prs: [], cost_usd: 0, sessions: 0, assets: 14 }] })
    render(<ReleasePlan plan={plan()} status={status} now={NOW} />)
    expect(screen.getByRole('heading', { name: '0.118.0' })).toBeInTheDocument()
    expect(document.querySelector('[data-release-why]')).toHaveTextContent('minora feature since v0.117.4 (1 feature, 1 other)')
    const stages = screen.getByRole('list', { name: 'Release 0.118.0: stages' })
    expect([...stages.querySelectorAll('[data-journey-step]')].map((e) => e.getAttribute('data-journey-step'))).toEqual(['merged', 'pr', 'ci', 'tag', 'builds', 'published', 'site'])
    expect(stages.querySelector('[data-journey-step="pr"]')).toHaveAttribute('data-step-state', 'current')
    expect(stages.querySelector('[data-journey-step="site"]')).toHaveAttribute('data-step-unknown')
    expect(document.querySelector('[data-release-last]')).toHaveTextContent('Last releasev0.117.4·2h ago·14 files·GitHub ↗')
    // The pull request rows stay as they were.
    expect(document.querySelectorAll('[data-release-row]').length).toBe(plan().rows.length)
  })

  it('puts a tag under way above the next release', () => {
    const status = releaseStatus({ lastTag: { name: 'v0.118.0', at: NOW - 600_000 }, unreleased: { ref: 'origin/master', items: [], count: 0 }, merged: 0, prs: [],
      releases: [{ tag: 'v0.117.4', published_at: NOW - 7_500_000, prs: [], cost_usd: 0, sessions: 0, assets: 14 }],
      run: { repo: 'o/r', tag: 'v0.118.0', state: 'running', at: NOW } })
    render(<ReleasePlan plan={plan()} status={status} now={NOW} />)
    const box = document.querySelector<HTMLElement>('[data-release-status="tagged"]')!
    expect(box).toHaveTextContent('0.118.0releasing')
    expect(within(box).getByRole('list')).toBeInTheDocument()
    expect(box.querySelector('[data-journey-step="builds"]')).toHaveAttribute('data-step-state', 'current')
  })
})
