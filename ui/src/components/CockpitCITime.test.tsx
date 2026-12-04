import { render, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CockpitCI, forgetForcedPRs } from './CockpitCI'
import { CockpitRelease } from './ReleasePlan'
import { FoldCtx } from './Cockpit'
import { forgetDeckAnswers, workRepoKey, writeDeck } from '@/lib/deckCache'
import { forgetPRProgress } from '@/lib/usePRForce'

// Owner, 2026-12-04: beside a merged pull request's cost in the right panel,
// after a separator, how long its CI ran; a release's the same way.

const now = Date.now()
const FLOW = { counts: {}, days: 14, merged: 2, ttm_count: 0, release_lag_count: 0, cost_usd: 0 }
const SPENT = { cost_usd: 1.25, sessions: 1, live: 0, agents: ['claude'] }
const GREEN = { ms: 750_000, runs: [{ id: 2, attempt: 2, status: 'completed', conclusion: 'success', started_at: now - 900_000, ms: 750_000 }, { id: 1, status: 'completed', conclusion: 'failure', started_at: now - 2_000_000, ms: 64_000 }] }

beforeEach(() => { vi.useFakeTimers({ toFake: ['Date'], now }) })
afterEach(() => { forgetDeckAnswers(); forgetPRProgress(); forgetForcedPRs(); localStorage.clear(); vi.unstubAllGlobals(); vi.useRealTimers() })

const pr = (n: number) => ({ number: n, url: `https://github.com/a/b/pull/${n}`, title: `Merge ${n}`, state: 'merged', base: 'master', created_at: now - 7_200_000, merged_at: now - 3_600_000 + n })

describe('the CI run time in the right panel', () => {
  it('stands after a merged pull request’s cost, as the cost is drawn, every run on hover; nothing without one', async () => {
    const stats = {
      connected: true, repo: 'a/b', fetched_at: now, read_at: now,
      prs: [pr(9), pr(8), pr(7)],
      board: {
        cards: [
          { number: 9, stage: 'merged', stage_at: now - 3_600_000, spend: SPENT, ci_run: GREEN },
          // No run in the list: nothing, never 0s.
          { number: 8, stage: 'merged', stage_at: now - 3_600_000, spend: SPENT },
          // Its only run still going: no time.
          { number: 7, stage: 'merged', stage_at: now - 3_600_000, spend: SPENT, ci_run: { runs: [{ id: 5, status: 'in_progress', started_at: now - 60_000 }] } },
        ],
        releases: [{ tag: 'v1.0.0', published_at: now - 86_400_000, prs: [], cost_usd: 0, sessions: 0 }],
        flow: FLOW, ships_by: 'release',
      },
    }
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(stats), { status: 200, headers: { 'Content-Type': 'application/json' } })))
    render(<CockpitCI sessionId="s1" repoScope="/w" onOpen={() => {}} />)
    await waitFor(() => expect(document.querySelector('[data-cockpit-ci-pr="9"] [data-cockpit-ci-cost]')).not.toBeNull())
    const time = document.querySelector('[data-cockpit-ci-pr="9"] [data-cockpit-ci-time]')!
    expect(time).toHaveTextContent(/^12m 30s$/)
    expect(time).toHaveClass('num')
    expect(time.parentElement).toHaveTextContent(/^\$1\.25 · 12m 30s · claude$/)
    expect(time.getAttribute('title')!.split('\n').slice(0, 4)).toEqual([
      'CI time 12m 30s: the last green ci.yml run, from its start to its end (GitHub’s own times)',
      'All 2 runs, newest first:',
      'success · 12m 30s · re-run, attempt 2',
      'failure · 1m 04s',
    ])
    expect(document.querySelector('[data-cockpit-ci-pr="8"] [data-cockpit-ci-time]')).toBeNull()
    expect(document.querySelector('[data-cockpit-ci-pr="8"] [data-cockpit-ci-cost]')!.parentElement).toHaveTextContent(/^\$1\.25 · claude$/)
    expect(document.querySelector('[data-cockpit-ci-pr="7"] [data-cockpit-ci-time]')).toBeNull()
    expect(document.querySelector('[data-cockpit-ci-pr="7"]')).not.toHaveTextContent(/0s/)
  })

  it('stands after a release’s cost, its release.yml run; nothing while it has none', () => {
    const ROOT = '/w/app'
    // Nothing answers: what is drawn is what was kept.
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})))
    const out = { tag: 'v0.183.0', published_at: now - 4 * 60_000, assets: 23, prs: [942], cost_usd: 3.81, sessions: 1,
      ci_run: { ms: 421_000, runs: [{ id: 9, status: 'completed', conclusion: 'success', ms: 421_000 }] } }
    const keep = (release: object) => {
      writeDeck(`stats:${ROOT}`, { connected: true, repo: 'acme/app', fetched_at: now, read_at: now, prs: [],
        board: { cards: [], releases: [release, { tag: 'v0.182.4', published_at: now - 86_400_000, assets: 23, prs: [], cost_usd: 0, sessions: 0 }], flow: FLOW, ships_by: 'release' } })
      writeDeck(workRepoKey(ROOT), { root: ROOT, name: 'app', remote: 'acme/app', via_session: 's1', live: 1,
        tags: { last: { name: 'v0.183.0', at: now - 3_600_000 }, gaps: 0 }, unreleased: { ref: 'origin/master', items: [], count: 0, kinds: {} } })
    }
    const draw = (folded: boolean) => render(<FoldCtx.Provider value={{ full: !folded, toggle: () => {} }}><CockpitRelease sessionId="s1" repoRoot={ROOT} /></FoldCtx.Provider>)
    keep(out)
    const unfolded = draw(false)
    const line = document.querySelector('[data-release-seal-line]')!
    expect(line).toHaveTextContent(/^4 min ago\s?·\s?\$3\.81\s?on 1 pull request\s?·\s?7m 01s$/)
    const t = line.querySelector('[data-release-ci-time]')!
    expect(t.querySelector('.font-semibold.text-fg')).toHaveTextContent(/^7m 01s$/)
    expect(t.getAttribute('title')).toMatch(/^CI time 7m 01s: the last green release\.yml run/)
    expect(document.querySelector('[data-release-head] h3')).toHaveAttribute('aria-label', '0.183.0 is out · 4 min ago · $3.81 on 1 pull request · CI 7m 01s')
    unfolded.unmount()
    draw(true)
    const fold = document.querySelector('[data-release-fold]')!
    expect(fold.querySelector('[data-release-ci-time]')).toHaveTextContent(/^·\s?7m 01s$/)
    forgetDeckAnswers()
    document.body.innerHTML = ''
    keep({ ...out, ci_run: { runs: [{ id: 9, status: 'in_progress' }] } })
    draw(false)
    expect(document.querySelector('[data-release-ci-time]')).toBeNull()
    expect(document.querySelector('[data-release-seal-line]')).toHaveTextContent(/^4 min ago\s?·\s?\$3\.81\s?on 1 pull request$/)
  })
})
