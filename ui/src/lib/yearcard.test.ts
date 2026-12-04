/**
 * The year card's rules (lib/yearcard.ts): when it is offered, what the
 * months and the busiest day count, and that it never says money.
 */
import { describe, expect, it } from 'vitest'
import type { Week } from '@/lib/api'
import { busiestDay, monthBars, yearCardOpen, yearFootNote, yearPostText, yearRange } from './yearcard'

const day = (d: string, prs: number, active = true) => ({ day: d, prs_opened: prs, cost_usd: 5, active })

describe('the year card', () => {
  it('is open from 15 December 2026, local, to the end of January 2027', () => {
    expect(yearCardOpen(new Date(2026, 11, 14, 23, 59).getTime())).toBe(false)
    expect(yearCardOpen(new Date(2026, 11, 15, 0, 0).getTime())).toBe(true)
    expect(yearCardOpen(new Date(2027, 0, 31, 23, 59).getTime())).toBe(true)
    expect(yearCardOpen(new Date(2027, 1, 1, 0, 0).getTime())).toBe(false)
  })

  it('says the range it read', () => {
    expect(yearRange({ start: '2026-01-01', end: '2026-12-31' })).toBe('1 Jan to 31 Dec 2026')
    expect(yearRange({ start: '2026-03-08', end: '2026-12-15' })).toBe('8 Mar to 15 Dec 2026')
  })

  it('counts twelve months of PRs opened, or days with sessions when none was opened', () => {
    const days = [day('2026-01-03', 2), day('2026-01-09', 1), day('2026-07-01', 4), day('2026-12-15', 0, false)]
    const prs = monthBars({ days, prs_opened: 7 })
    expect(prs.label).toBe('PRs opened per month')
    expect(prs.values).toEqual([3, 0, 0, 0, 0, 0, 4, 0, 0, 0, 0, 0])
    expect(prs.ticks).toHaveLength(12)
    const quiet = monthBars({ days: days.map((d) => ({ ...d, prs_opened: 0 })), prs_opened: 0 })
    expect(quiet.label).toBe('Days with sessions per month')
    expect(quiet.values).toEqual([2, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0])
  })

  it('names the busiest day by PRs opened, the first of a tie, and none without one', () => {
    expect(busiestDay({ days: [day('2026-02-02', 3), day('2026-05-05', 9), day('2026-06-06', 9)] }))
      .toEqual({ day: '2026-05-05', label: 'May 5', count: 9 })
    expect(busiestDay({ days: [day('2026-02-02', 0)] })).toBeUndefined()
  })

  it('says where the figures came from, never a price', () => {
    expect(yearFootNote({ prs_merged: 3, prs_opened: 4, prs_source: 'github' })).toBe('measured locally · PRs from GitHub · hand-run sessions')
    expect(yearFootNote({ prs_merged: 0, prs_opened: 0 })).toBe('measured locally · hand-run sessions')
    const w = {
      start: '2026-01-01', end: '2026-12-15', days: [], sessions: 1, active_days: 1, prs_merged: 1, prs_opened: 1, cost_usd: 900,
      agents: [{ agent: 'claude', subagent: false, turns: 1, cost_usd: 900, sessions: 1 }],
    } as unknown as Week
    expect(yearPostText(w)).toMatch(/^My year with agents: 1 PR merged and 1 session in 2026\./)
    expect(yearPostText(w)).not.toMatch(/\$|https?:/)
  })
})
