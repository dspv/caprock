/**
 * Plan limits, the session's own subscription first (owner, 2026-12-02,
 * variant B): one full row for it — dot, name, plan button, both bars, the
 * percent and, with room, the reset — and the others on one quiet line under
 * a dashed hairline. Nothing grows on hover or focus: the details are in the
 * tooltips. The section's laid-out width is stubbed, since jsdom lays
 * nothing out.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import type { Subscription, SubscriptionWindow } from '@/lib/api'
import { resetClock } from '@/lib/limitclock'
import { planRows } from '@/lib/planRows'
import { subColors } from '@/lib/subcolor'
import { PlanLimitRows } from './PlanLimitRows'

const NOW = 1_800_000_000
const MS = NOW * 1000
const win = (window: SubscriptionWindow['window'], used: number, resetsIn = 3600): SubscriptionWindow =>
  ({ window, used_percentage: used, resets_at: NOW + resetsIn, observed_at: (NOW - 60) * 1000 })
const sub = (id: string, sessions: number, windows: SubscriptionWindow[], agent: 'claude' | 'codex' = 'claude'): Subscription => ({
  id, agent, label: id === 'default' ? 'Own sign-in' : 'Zen', default: id === 'default', dir: '', signed_in: true,
  login_command: '', windows, sessions_7d: sessions, cost_7d_usd: 0, running: 0, account: id === 'default' && agent === 'claude' ? 'me@example.com' : '',
} as Subscription)

const SUBS = [
  sub('default', 38, [win('five_hour', 38), win('seven_day', 21, 3 * 86400)]),
  sub('zen', 9, [win('five_hour', 66), win('seven_day', 29, 3 * 86400)]),
  sub('default', 45, [win('five_hour', 4), win('seven_day', 45, 3 * 86400)], 'codex'),
]
const ROWS = planRows(SUBS, { agent: 'claude' }, NOW)

/** Renders with the section laid out `px` wide (the inspector less its 16px padding a side). */
function renderAt(inspector: number, extra: Partial<Parameters<typeof PlanLimitRows>[0]> = {}) {
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(inspector - 32)
  return render(<PlanLimitRows rows={ROWS} now={MS} offers={(r) => r.agent === 'claude' && !r.current} onContinue={() => {}} {...extra} />)
}

afterEach(() => { cleanup(); vi.restoreAllMocks() })

const own = () => document.querySelector('[data-plan-own] [data-plan-row]')!
const others = () => document.querySelector('[data-plan-others]')

describe('Plan limits: the own subscription, one full row', () => {
  const fiveReset = resetClock((NOW + 3600) * 1000, MS)

  it('at 400px: name, plan button, 5h and wk bars, the percent and the reset muted after it', () => {
    renderAt(400, { plan: <button type="button" data-plan-button>Ultra ▾</button> })
    const line = own().querySelector('[data-plan-line]')!
    expect(own().getAttribute('data-plan-row')).toBe('claude:default')
    expect(line.textContent).toBe(`●Claude CodeUltra ▾5hwk62%· ${fiveReset}`)
    expect(line.querySelector('[data-plan-bars]')).not.toBeNull()
    expect(line.querySelector('[data-plan-reset]')!.className).toMatch(/text-fg-faint/)
    // No "now": the row is always the session's own.
    expect(document.querySelector('[data-plan-now]')).toBeNull()
  })

  it('at 280px the reset gives way; the percent stays, whole', () => {
    renderAt(280)
    expect(own().querySelector('[data-plan-reset]')).toBeNull()
    expect(own().querySelector('[data-plan-line]')!.textContent).toBe('●Claude Code5hwk62%')
  })

  it('the tooltip and the accessible name say every window in full words', () => {
    renderAt(280)
    const row = own() as HTMLElement
    expect(row.title).toBe(`me@example.com\n5-hour 62% left, resets ${fiveReset}\nweekly 79% left, resets ${resetClock((NOW + 3 * 86400) * 1000, MS)}\n7 days: 38 sessions`)
    expect(row.getAttribute('aria-label')).toContain(`5-hour 62% left, resets ${fiveReset}`)
  })
})

describe('Plan limits: the others, one quiet line', () => {
  it('lists each other subscription with its percent left, no bars', () => {
    renderAt(324)
    const line = others()!
    expect(line.className).toMatch(/border-dashed/)
    const items = [...line.querySelectorAll('[data-plan-row]')]
    expect(items.map((i) => i.getAttribute('data-plan-row'))).toEqual(['claude:zen', 'codex:default'])
    expect(items.map((i) => i.querySelector('[data-plan-left]')!.textContent)).toEqual(['34%', '55%'])
    expect(line.querySelector('[data-plan-bars]')).toBeNull()
    // The details are in the hover title, not on the line.
    expect((items[1] as HTMLElement).title).toContain('7 days: 45 sessions')
  })

  it('another Claude Code sign-in is a move; Codex is plain text', () => {
    const go = vi.fn()
    renderAt(324, { onContinue: go })
    const zen = screen.getByRole('button', { name: /^Continue on Zen\./ })
    expect(zen.closest('[data-plan-others]')).not.toBeNull()
    expect(zen.title).toContain('Click to move this conversation here')
    fireEvent.click(zen)
    expect(go).toHaveBeenCalledWith(expect.objectContaining({ key: 'claude:zen' }))
    expect(document.querySelector('[data-plan-row="codex:default"] button')).toBeNull()
    expect(own().querySelector('[data-plan-continue]')).toBeNull()
  })

  it('while the session is in a turn, the move waits and sends nothing', () => {
    const go = vi.fn()
    renderAt(324, { onContinue: go, busy: true })
    const zen = screen.getByRole('button', { name: /^Continue on Zen, after this turn/ })
    expect(zen).toHaveAttribute('aria-disabled', 'true')
    fireEvent.click(zen)
    expect(go).not.toHaveBeenCalled()
  })

  it('draws the move’s question under the block', () => {
    renderAt(324, { confirmKey: 'claude:zen', confirm: <div data-move-confirm>Move?</div> })
    const q = document.querySelector('[data-move-confirm]')!
    expect(others()!.compareDocumentPosition(q) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(others()!.contains(q)).toBe(false)
  })

  it('with a single subscription in use there is no others line', () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(292)
    render(<PlanLimitRows rows={planRows([SUBS[0]!], { agent: 'claude' }, NOW)} now={MS} />)
    expect(own()).not.toBeNull()
    expect(others()).toBeNull()
  })
})

// The owner, 2026-12-02 (translated): hovering a row made the whole block jump.
describe('Plan limits: nothing grows on hover or focus', () => {
  it('keeps the same markup on mouseenter, mouseover and focus of every entry', () => {
    renderAt(324, { plan: <button type="button" data-plan-button>Ultra ▾</button> })
    const section = screen.getByRole('region', { name: 'Plan limits' })
    const before = section.innerHTML
    const count = section.querySelectorAll('*').length
    for (const el of section.querySelectorAll<HTMLElement>('[data-plan-row], [data-plan-row] button')) {
      fireEvent.mouseEnter(el)
      fireEvent.mouseOver(el)
      fireEvent.focus(el)
    }
    expect(section.querySelectorAll('*').length).toBe(count)
    expect(section.innerHTML).toBe(before)
    expect(section.querySelector('[data-plan-hint]')).toBeNull()
    // No class that shows something only on hover or focus.
    expect(section.innerHTML).not.toMatch(/group-hover:|group-focus/)
  })
})

describe('Plan limits: the subscription colours', () => {
  it('puts the sidebar stripe colour as a dot before each name', () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(292)
    const colors = subColors(SUBS)
    render(<PlanLimitRows rows={ROWS} now={MS} colors={colors} />)
    const mine = own().querySelector<HTMLElement>('[data-sub-dot]')!
    const zen = within(others() as HTMLElement).getByText('Zen').parentElement!.querySelector<HTMLElement>('[data-sub-dot]')!
    expect(mine.dataset.subDot).toBe('Claude Code')
    expect(zen.dataset.subDot).toBe('Zen')
    expect(mine.style.background).not.toBe(zen.style.background)
    expect(own().textContent!.startsWith('●')).toBe(false)
  })
})
