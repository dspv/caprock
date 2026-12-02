/**
 * Plan limits rows are one line each (owner, 2026-12-01, translated:
 * "shorten this a little in height without losing information"): the name,
 * both bars, the percent and, with room, the reset muted after it; at a 280px
 * inspector the reset gives way and stays in the tooltip, the percent never
 * does. The section's laid-out width is stubbed, since jsdom lays nothing out.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import type { Subscription, SubscriptionWindow } from '@/lib/api'
import { resetClock } from '@/lib/limitclock'
import { planRows } from '@/lib/planRows'
import { subColors } from '@/lib/subcolor'
import { PlanLimitRows } from './PlanLimitRows'

const NOW = 1_800_000_000
const MS = NOW * 1000
const win = (window: SubscriptionWindow['window'], used: number, resetsIn = 3600): SubscriptionWindow =>
  ({ window, used_percentage: used, resets_at: NOW + resetsIn, observed_at: (NOW - 60) * 1000 })
const sub = (id: string, sessions: number, windows: SubscriptionWindow[]): Subscription => ({
  id, agent: 'claude', label: id === 'default' ? 'Own sign-in' : 'Zen', default: id === 'default', dir: '', signed_in: true,
  login_command: '', windows, sessions_7d: sessions, cost_7d_usd: 0, running: 0, account: id === 'default' ? 'me@example.com' : '',
} as Subscription)

const ROWS = planRows([
  sub('default', 38, [win('five_hour', 38), win('seven_day', 21, 3 * 86400)]),
  sub('zen', 9, [win('five_hour', 66), win('seven_day', 29, 3 * 86400)]),
], { agent: 'claude' }, NOW)

/** Renders with the section laid out `px` wide (the inspector less its 16px padding a side). */
function renderAt(inspector: number) {
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(inspector - 32)
  return render(<PlanLimitRows rows={ROWS} now={MS} offers={(r) => !r.current} onContinue={() => {}} />)
}

afterEach(() => { cleanup(); vi.restoreAllMocks() })

const lineOf = (key: string) => document.querySelector(`[data-plan-row="${key}"] [data-plan-line]`)!

describe('Plan limits rows: one line each', () => {
  const fiveReset = resetClock((NOW + 3600) * 1000, MS)

  it('at 400px a row is one line: name, now, 5h and week bars, the percent and the reset muted after it', () => {
    renderAt(400)
    const own = lineOf('claude:default')
    expect(own.textContent).toBe(`●Claude Codenow5hweek62%· ${fiveReset}`)
    expect(own.querySelector('[data-plan-now]')!.textContent).toBe('now')
    expect(own.querySelector('[data-plan-left]')!.textContent).toBe('62%')
    expect(own.querySelector('[data-plan-reset]')!.className).toMatch(/text-fg-faint/)
    // The bars sit on the same line as the name, not under it.
    expect(own.querySelector('[data-plan-bars]')).not.toBeNull()
    expect(lineOf('claude:zen').querySelector('[data-plan-left]')!.className).toMatch(/text-warn/)
  })

  it('at 280px the reset gives way; the percent stays, whole', () => {
    renderAt(280)
    const own = lineOf('claude:default')
    expect(own.querySelector('[data-plan-reset]')).toBeNull()
    expect(own.textContent).toBe('●Claude Codenow5hweek62%')
    expect(lineOf('claude:zen').querySelector('[data-plan-left]')!.textContent).toBe('34%')
  })

  it('the tooltip and the accessible name say every window in full words', () => {
    renderAt(280)
    const row = document.querySelector<HTMLElement>('[data-plan-row="claude:default"]')!
    expect(row.title).toBe(`me@example.com\n5-hour 62% left, resets ${fiveReset}\nweekly 79% left, resets ${resetClock((NOW + 3 * 86400) * 1000, MS)}\n7 days: 38 sessions`)
    expect(row.getAttribute('aria-label')).toContain(`5-hour 62% left, resets ${fiveReset}`)
  })

  it('keeps Continue here on another sign-in’s row, beside the percent it replaces on hover', () => {
    renderAt(280)
    expect(screen.getByRole('button', { name: 'Continue on Zen' })).toBeTruthy()
    expect(lineOf('claude:zen').querySelector('[data-plan-continue]')).not.toBeNull()
    expect(lineOf('claude:default').querySelector('[data-plan-continue]')).toBeNull()
  })
})

describe('Plan limits rows: the subscription colours', () => {
  it('puts the sidebar stripe colour as a dot before each name, in place of the accent dot', () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(368)
    const colors = subColors([sub('default', 38, []), sub('zen', 9, [])])
    render(<PlanLimitRows rows={ROWS} now={MS} colors={colors} />)
    const own = lineOf('claude:default').querySelector<HTMLElement>('[data-sub-dot]')!
    const zen = lineOf('claude:zen').querySelector<HTMLElement>('[data-sub-dot]')!
    expect(own.dataset.subDot).toBe('Claude Code')
    expect(zen.dataset.subDot).toBe('Zen')
    expect(own.style.background).not.toBe(zen.style.background)
    expect(lineOf('claude:default').textContent!.startsWith('●')).toBe(false)
  })
})
