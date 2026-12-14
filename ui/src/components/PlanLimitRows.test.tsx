/**
 * Plan limits, the session's own subscription first and big (owner,
 * 2026-12-02, mockup B+C, translated: "is 53% left or used?"). Open: the big
 * percent LEFT of the tighter window, its ten segments (no time tick),
 * what is to spare / when it runs out, the other window, tiles for the others. Folded: the name line
 * with *N% left · reset* and one thin bar. Every figure says "left"; "used"
 * is in the tooltip. `now` is injected: no wall clock.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import type { Subscription, SubscriptionWindow } from '@/lib/api'
import { resetClock } from '@/lib/limitclock'
import { planRows, withoutFiveHour } from '@/lib/planRows'
import { subColors } from '@/lib/subcolor'
import { openExternal } from '@/lib/nudges'
import { PlanLimitRows } from './PlanLimitRows'

vi.mock('@/lib/nudges', async (orig) => ({ ...(await orig<typeof import('@/lib/nudges')>()), openExternal: vi.fn() }))

const NOW = 1_800_000_000
const MS = NOW * 1000
const win = (window: SubscriptionWindow['window'], used: number, resetsIn = 3600): SubscriptionWindow =>
  ({ window, used_percentage: used, resets_at: resetsIn ? NOW + resetsIn : 0, observed_at: (NOW - 60) * 1000 })
const sub = (id: string, sessions: number, windows: SubscriptionWindow[], agent: 'claude' | 'codex' = 'claude'): Subscription => ({
  id, agent, label: id === 'default' ? 'Own sign-in' : 'Zen', default: id === 'default', dir: '', signed_in: true,
  login_command: '', windows, sessions_7d: sessions, cost_7d_usd: 0, running: 0, account: id === 'default' && agent === 'claude' ? 'me@example.com' : '',
} as Subscription)

// The own: 5-hour 62% left (an hour of five to go: 20% of the time); the week
// 79% left with 3 of 7 days to go. The tighter is the 5-hour one, ahead.
const SUBS = [
  sub('default', 38, [win('five_hour', 38), win('seven_day', 21, 3 * 86400)]),
  sub('zen', 9, [win('five_hour', 66), win('seven_day', 29, 3 * 86400)]),
  sub('default', 45, [win('five_hour', 4), win('seven_day', 45, 3 * 86400)], 'codex'),
]
const ROWS = planRows(SUBS, { agent: 'claude' }, NOW)
const PLAN = <button type="button" data-plan-button>Ultra</button>

function show(extra: Partial<Parameters<typeof PlanLimitRows>[0]> = {}, rows = ROWS) {
  return render(<PlanLimitRows rows={rows} now={MS} offers={(r) => r.agent === 'claude' && !r.current} onContinue={() => {}} onToggle={() => {}} {...extra} />)
}

afterEach(() => { cleanup(); vi.restoreAllMocks() })

const section = () => screen.getByRole('region', { name: 'Plan limits' })
const own = () => document.querySelector<HTMLElement>('[data-plan-own] [data-plan-row]')!
const others = () => document.querySelector<HTMLElement>('[data-plan-others]')
const fiveReset = resetClock((NOW + 3600) * 1000, MS)

describe('Plan limits open: the tighter window, big and LEFT', () => {
  it('says the percent left, what it is of, and when it resets; "used" only in the tooltip and the pace line', () => {
    show({ plan: PLAN })
    const big = own().querySelector<HTMLElement>('[data-plan-big]')!
    expect(big.getAttribute('data-plan-big')).toBe('five_hour')
    expect(big.querySelector('[data-plan-left]')!.textContent).toBe('62%')
    expect(big.textContent).toBe(`62%of the 5-hour limit leftresets ${fiveReset}`)
    expect(big.querySelector<HTMLElement>('[data-plan-left]')!.title).toBe('38% used, 62% left')
    expect(own().querySelector('[data-plan-line]')!.textContent).toBe('●Claude CodeUltra')
    // The pace line compares what is used with the time gone (owner,
    // 2026-12-03); the big figures stay what is left.
    const pace = own().querySelector('[data-plan-pace]')!.textContent!
    expect(section().textContent!.replace(pace, '')).not.toMatch(/\bused\b/)
  })

  it('draws ten segments of what is left and no time tick', () => {
    show()
    const bat = own().querySelector<HTMLElement>('[data-plan-battery]')!
    expect(bat.querySelectorAll('[data-lit]')).toHaveLength(6)
    // 62% left: six whole segments and two tenths of the seventh.
    expect(bat.querySelector('[data-part]')!.getAttribute('data-part')).toBe('0.2')
    expect(bat.children).toHaveLength(10)
    expect(section().querySelector('[data-plan-tick]')).toBeNull()
    expect(bat.title).toBe('38% used')
  })

  it('places the segments on device pixels, from the bar\'s place on screen and the pixel ratio (issue #1411)', () => {
    // The desktop app at 110% on a 2x screen, the bar starting between two device pixels.
    const ratio = vi.spyOn(window, 'devicePixelRatio', 'get').mockReturnValue(2.2)
    const rect = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      return (this.hasAttribute('data-plan-battery') ? { left: 12.3, width: 300, right: 312.3, top: 0, bottom: 12, height: 12, x: 12.3, y: 0 } : { left: 0, width: 0, right: 0, top: 0, bottom: 0, height: 0, x: 0, y: 0 }) as DOMRect
    })
    try {
      show()
      const segs = [...own().querySelector<HTMLElement>('[data-plan-battery]')!.children] as HTMLElement[]
      const e = segs.map((s) => [(12.3 + parseFloat(s.style.left)) * 2.2, (12.3 + parseFloat(s.style.left) + parseFloat(s.style.width)) * 2.2])
      // Within a hundredth: the style keeps six significant digits.
      expect(e.flat().every((v) => Math.abs(v - Math.round(v)) < 0.01)).toBe(true)
      // 3 CSS px at 2.2 is 7 device pixels, every gap.
      expect(new Set(e.slice(1).map(([l], i) => Math.round(l! - e[i]![1]!)))).toEqual(new Set([7]))
    } finally {
      rect.mockRestore()
      ratio.mockRestore()
    }
  })

  it('fills the last segment to its share, in the window\'s tone', () => {
    // 36% left of the week with 6 of 7 days to run: it runs out, so amber.
    const rows = planRows([sub('default', 3, [win('seven_day', 64, 6 * 86400)])], { agent: 'claude' }, NOW)
    show({}, rows)
    const bat = own().querySelector<HTMLElement>('[data-plan-battery]')!
    expect(bat.getAttribute('data-tone')).toBe('warn')
    expect(bat.children).toHaveLength(10)
    expect(bat.querySelectorAll('[data-lit]')).toHaveLength(3)
    const part = bat.querySelectorAll<HTMLElement>('[data-part]')
    expect(part).toHaveLength(1)
    expect(part[0]!.getAttribute('data-part')).toBe('0.6')
    expect(bat.children[3]).toBe(part[0])
    const fill = part[0]!.firstElementChild as HTMLElement
    expect(fill.style.width).toBe('60%')
    expect(fill.className).toMatch(/bg-warn/)
  })

  it('says what is to spare in muted grey, no colour, when no more of the limit is gone than of the time', () => {
    show()
    const p = own().querySelector<HTMLElement>('[data-plan-pace]')!
    expect(p.getAttribute('data-plan-pace')).toBe('ahead')
    // 38% used in 80% of the 5 hours: about half the limit to spare at the reset.
    expect(p.textContent).toMatch(/^~5\d% to spare$/)
    expect(p.title).toBe('38% used, 80% of the 5 hours gone, at this pace')
    expect(p.className).toMatch(/text-fg-muted/)
    expect(own().querySelector('[data-plan-battery]')!.getAttribute('data-tone')).toBe('calm')
    expect(own().querySelector('[data-plan-big] [data-plan-left]')!.className).toMatch(/text-fg\b/)
  })

  it('says when it runs out in amber, and turns the big figure and the segments amber', () => {
    // 70% left of the week, with 6 of 7 days still to run: 86% of the time.
    const rows = planRows([sub('default', 3, [win('seven_day', 30, 6 * 86400)])], { agent: 'claude' }, NOW)
    show({}, rows)
    const p = own().querySelector<HTMLElement>('[data-plan-pace]')!
    // 30% used in a day: the 70% left lasts about 2.3 more days.
    expect(p.textContent).toMatch(/^Runs out \S+ ~\d/)
    expect(p.title).toBe('30% used, 14% of the week gone, at this pace')
    expect(p.className).toMatch(/text-warn/)
    expect(own().querySelector('[data-plan-big] [data-plan-left]')!.className).toMatch(/text-warn/)
    expect(own().querySelector('[data-plan-battery]')!.getAttribute('data-tone')).toBe('warn')
    expect(own().querySelector('[data-plan-caption]')!.textContent).toBe('of the weekly limit left')
  })

  it('says a used-up window is used up and when it comes back, in red, never "Runs out" (owner, 2026-12-09)', () => {
    // Zen's week: 100% used, a day to its reset; the own block and its tile.
    const rows = planRows([
      sub('default', 3, [win('seven_day', 100, 86400)]),
      sub('zen', 2, [win('seven_day', 100, 86400)]),
    ], { agent: 'claude' }, NOW)
    show({}, rows)
    const back = resetClock((NOW + 86400) * 1000, MS)
    const p = own().querySelector<HTMLElement>('[data-plan-pace]')!
    expect(p.getAttribute('data-plan-pace')).toBe('used-up')
    expect(p.textContent).toBe(`Back ${back}`)
    expect(p.className).toMatch(/text-danger/)
    expect(p.title).toBe(`100% used, resets ${back}`)
    expect(own().querySelector('[data-plan-battery]')!.getAttribute('data-plan-battery')).toBe('0')
    const tile = others()!.querySelector<HTMLElement>('[data-plan-tile-pace]')!
    expect(tile.getAttribute('data-plan-tile-pace')).toBe('used-up')
    expect(tile.textContent).toBe(`Back ${back}`)
    expect(tile.className).toMatch(/text-danger/)
    expect(section().textContent).not.toMatch(/Runs out/)
  })

  it('says only "Used up" when a used-up window\'s reset is unknown', () => {
    const rows = planRows([sub('default', 3, [win('seven_day', 100, 0)])], { agent: 'claude' }, NOW)
    show({}, rows)
    expect(own().querySelector('[data-plan-pace]')!.textContent).toBe('Used up')
  })

  it('draws no pace line when the reset time is unknown', () => {
    const rows = planRows([sub('default', 3, [win('five_hour', 40, 0), win('seven_day', 10, 0)])], { agent: 'claude' }, NOW)
    show({}, rows)
    expect(own().querySelector('[data-plan-left]')!.textContent).toBe('60%')
    expect(own().querySelector('[data-plan-pace]')).toBeNull()
    expect(own().querySelector('[data-plan-reset]')).toBeNull()
  })

  it('draws the other window on one line with its own bar', () => {
    show()
    const week = own().querySelector<HTMLElement>('[data-plan-window="seven_day"]')!
    expect(week.textContent).toBe(`Week79% left· ${resetClock((NOW + 3 * 86400) * 1000, MS)}`)
    expect(week.querySelector('[data-plan-bar]')).not.toBeNull()
  })

  it('says "no reading yet" over a dashed line for a window with no figure, never an empty bar', () => {
    const rows = planRows([sub('default', 3, [win('seven_day', 47, 2 * 86400)])], { agent: 'claude' }, NOW)
    show({}, rows)
    const five = own().querySelector<HTMLElement>('[data-plan-window="five_hour"]')!
    expect(five.textContent).toBe('5-hourno reading yet')
    expect(five.querySelector('[data-plan-dashed]')).not.toBeNull()
    expect(five.querySelector('[data-plan-bar]')).toBeNull()
  })

  it('with no current window, lists both windows without a big figure', () => {
    const rows = planRows([sub('default', 3, [win('five_hour', 100, -600)])], { agent: 'claude' }, NOW)
    show({}, rows)
    expect(own().querySelector('[data-plan-big]')).toBeNull()
    const five = own().querySelector<HTMLElement>('[data-plan-window="five_hour"]')!
    expect(five.textContent).toBe(`5-hourFull· since ${resetClock((NOW - 600) * 1000, MS)}`)
    expect(five.querySelector('[data-plan-dashed]')).toBeNull()
    expect(five.querySelector('[data-plan-bar]')).toHaveAttribute('data-plan-full', 'true')
    expect(own().querySelector('[data-plan-window="seven_day"]')!.textContent).toBe('Weekno reading yet')
  })
})

describe('Plan limits: the others, small tiles', () => {
  it('a tile each with its percent left and a mini bar', () => {
    show()
    const line = others()!
    expect(line.className).not.toMatch(/border-dashed/) // dashed is kept for "no reading yet"
    const items = [...line.querySelectorAll<HTMLElement>('[data-plan-row]')]
    expect(items.map((i) => i.getAttribute('data-plan-row'))).toEqual(['claude:zen', 'codex:default'])
    expect(items.map((i) => i.querySelector('[data-plan-left]')!.textContent)).toEqual(['34%', '55%'])
    expect(items.every((i) => i.querySelector('[data-plan-bar]'))).toBe(true)
    // "34% 5h left" (the window named, owner 2026-12-06), and the same pace
    // line as the big block, in small type.
    expect(items[0]!.textContent).toContain('34% 5h left')
    expect(items.every((i) => i.querySelector('[data-plan-tile-pace]')?.textContent)).toBe(true)
    expect(items[1]!.title).toContain('7 days: 45 sessions')
    expect(items[1]!.title).toContain('45% used')
  })

  // A tile whose windows all reset since their last reading said "—" over a
  // dashed line, read as data gone (owner, 2026-12-11): it is full again.
  it('a subscription whose windows reset since its last reading is Full, since that reset, over a full bar', () => {
    const rows = planRows([SUBS[0]!, sub('zen', 9, [win('five_hour', 80, -600), win('seven_day', 50, -3600)])], { agent: 'claude' }, NOW)
    show({}, rows)
    const tile = document.querySelector<HTMLElement>('[data-plan-row="claude:zen"]')!
    expect(tile.querySelector('[data-plan-left]')!.textContent).toBe('Full')
    expect(tile.querySelector('[data-plan-full-since]')!.textContent).toBe(`since ${resetClock((NOW - 600) * 1000, MS)}`)
    expect(tile.querySelector<HTMLElement>('[data-plan-full]')!.title).toMatch(/refreshes with the next session on it$/)
    expect(tile.querySelector('[data-plan-bar]')).toHaveAttribute('data-plan-full', 'true')
    expect(tile.querySelector('[data-plan-dashed]')).toBeNull()
    expect(tile.textContent).not.toContain('—')
  })

  it('a subscription never read keeps the dash over a dashed line', () => {
    show({}, planRows([SUBS[0]!, sub('zen', 9, [])], { agent: 'claude' }, NOW))
    const tile = document.querySelector<HTMLElement>('[data-plan-row="claude:zen"]')!
    expect(tile.querySelector('[data-plan-left]')!.textContent).toBe('—')
    expect(tile.querySelector('[data-plan-dashed]')).not.toBeNull()
  })

  it('another Claude Code sign-in is a move; Codex is plain', () => {
    const go = vi.fn()
    show({ onContinue: go })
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
    show({ onContinue: go, busy: true })
    const zen = screen.getByRole('button', { name: /^Continue on Zen, after this turn/ })
    expect(zen).toHaveAttribute('aria-disabled', 'true')
    fireEvent.click(zen)
    expect(go).not.toHaveBeenCalled()
  })

  it('draws the move’s question under the block', () => {
    show({ confirmKey: 'claude:zen', confirm: <div data-move-confirm>Move?</div> })
    const q = document.querySelector('[data-move-confirm]')!
    expect(others()!.compareDocumentPosition(q) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(others()!.contains(q)).toBe(false)
  })

  it('with a single subscription in use there are no tiles', () => {
    show({}, planRows([SUBS[0]!], { agent: 'claude' }, NOW))
    expect(own()).not.toBeNull()
    expect(others()).toBeNull()
  })
})

describe('Plan limits folded', () => {
  it('is the name line with N% left and the reset, one thin bar', () => {
    show({ open: false, plan: PLAN })
    expect(section()).toHaveAttribute('data-plan-open', 'false')
    expect(own().querySelector('[data-plan-line]')!.textContent).toBe(`●Claude CodeUltra62%5h left· ${fiveReset}`)
    expect(own().querySelector<HTMLElement>('[data-plan-left]')!.title).toBe('38% used')
    expect(own().querySelector<HTMLElement>(':scope > [data-plan-bar]')).not.toBeNull()
    expect(own().querySelector('[data-plan-big]')).toBeNull()
    expect(own().querySelector('[data-plan-pace]')).toBeNull()
    expect(others()).toBeNull()
    // The plan button stays, folded as open.
    expect(own().querySelector('[data-plan-button]')).not.toBeNull()
  })

  it('with no figure, says no reading yet over a dashed line', () => {
    show({ open: false }, planRows([sub('default', 3, [])], { agent: 'claude' }, NOW))
    expect(own().querySelector('[data-plan-left]')!.textContent).toBe('no reading yet')
    expect(own().querySelector(':scope > [data-plan-dashed]')).not.toBeNull()
  })

  it('with every window reset since its reading, says Full since the reset over a full bar', () => {
    show({ open: false }, planRows([sub('default', 3, [win('five_hour', 90, -600)])], { agent: 'claude' }, NOW))
    expect(own().querySelector('[data-plan-left]')!.textContent).toBe('Full')
    expect(own().querySelector('[data-plan-line]')!.textContent).toBe(`●Claude CodeFull· since ${resetClock((NOW - 600) * 1000, MS)}`)
    expect(own().querySelector(':scope > [data-plan-bar]')).toHaveAttribute('data-plan-full', 'true')
  })
})

// Ultra has no five-hour limit (owner, 2026-12-02, translated: "yes" to hiding
// "5-hour · no reading yet" for Ultra). The plan is decided by the caller
// (PlanLimitPlan weekOnlyPlan); here the own sign-in is on Ultra.
describe('Plan limits: an Ultra sign-in', () => {
  const ultra = (subs: Subscription[]) => withoutFiveHour(planRows(subs, { agent: 'claude' }, NOW), (r) => r.key === 'claude:default')

  it('with no 5-hour figure, open: the week big, no 5-hour line, nothing in its words', () => {
    show({ plan: PLAN }, ultra([sub('default', 3, [win('seven_day', 30, 3 * 86400)])]))
    expect(own().querySelector('[data-plan-caption]')!.textContent).toBe('of the weekly limit left')
    expect(own().querySelector('[data-plan-window="five_hour"]')).toBeNull()
    expect(section().querySelector('[data-plan-no-reading]')).toBeNull()
    expect(section().querySelector('[data-plan-dashed]')).toBeNull()
    expect(own().title).not.toMatch(/5-hour/)
    expect(own().getAttribute('aria-label')).not.toMatch(/5-hour/)
  })

  it('with no current window, open: the week alone', () => {
    show({}, ultra([sub('default', 3, [win('seven_day', 100, -600)])]))
    expect(own().querySelector('[data-plan-window="five_hour"]')).toBeNull()
    expect(own().querySelector('[data-plan-window="seven_day"]')!.textContent).toMatch(/^WeekFull· since /)
  })

  it('with no 5-hour figure, folded: the week, no 5-hour', () => {
    show({ open: false, plan: PLAN }, ultra([sub('default', 3, [win('seven_day', 30, 3 * 86400)])]))
    expect(own().querySelector('[data-plan-left]')!.textContent).toBe('70%')
    expect(section().querySelector('[data-plan-no-reading]')).toBeNull()
    expect(own().title).not.toMatch(/5-hour/)
  })

  it('a 5-hour figure that is reported shows as usual', () => {
    show({ plan: PLAN }, ultra([sub('default', 3, [win('five_hour', 10), win('seven_day', 30, 3 * 86400)])]))
    expect(own().querySelector('[data-plan-window="five_hour"]')!.textContent).toMatch(/^5-hour90% left/)
  })

  it('a tile on Ultra says no 5-hour in its words; another plan keeps "not reported"', () => {
    const rows = withoutFiveHour(planRows([sub('zen', 3, [win('seven_day', 30, 3 * 86400)]), sub('default', 3, [win('seven_day', 30, 3 * 86400)])], { agent: 'claude', subscription: 'zen' }, NOW), (r) => r.key === 'claude:default')
    show({}, rows)
    const tile = document.querySelector<HTMLElement>('[data-plan-row="claude:default"]')!
    expect(tile.title).not.toMatch(/5-hour/)
    expect(own().title).toMatch(/5-hour not reported/)
    expect(own().querySelector('[data-plan-window="five_hour"]')!.textContent).toBe('5-hourno reading yet')
  })
})

describe('Plan limits: the fold arrow', () => {
  it('points right folded and down open, aria-expanded saying which, and toggles', () => {
    const toggle = vi.fn()
    const { rerender } = show({ open: false, onToggle: toggle })
    const btn = screen.getByRole('button', { name: 'Plan limits' })
    expect(btn).toHaveAttribute('aria-expanded', 'false')
    const svg = btn.querySelector('svg')!
    expect(svg.getAttribute('data-chevron')).toBe('right')
    expect(svg.getAttribute('class')).not.toMatch(/rotate-90/)
    expect(svg.getAttribute('width')).toBe('14')
    expect(svg.getAttribute('class')).toMatch(/text-fg(\s|$)/)
    fireEvent.click(btn)
    expect(toggle).toHaveBeenCalledTimes(1)
    rerender(<PlanLimitRows rows={ROWS} now={MS} open onToggle={toggle} />)
    const open = screen.getByRole('button', { name: 'Plan limits' })
    expect(open).toHaveAttribute('aria-expanded', 'true')
    expect(open.querySelector('svg')!.getAttribute('data-chevron')).toBe('down')
    expect(open.querySelector('svg')!.getAttribute('class')).toMatch(/rotate-90/)
  })
})

describe('Plan limits: a Codex session', () => {
  it('has no plan button, the same layout otherwise', () => {
    const rows = planRows(SUBS, { agent: 'codex' }, NOW)
    show({}, rows)
    expect(own().getAttribute('data-plan-row')).toBe('codex:default')
    expect(document.querySelector('[data-plan-button]')).toBeNull()
    expect(own().querySelector('[data-plan-big] [data-plan-left]')!.textContent).toBe('55%')
    expect(own().querySelector('[data-plan-window="five_hour"]')).not.toBeNull()
  })
})

// The owner, 2026-12-02 (translated): hovering a row made the whole block jump.
describe('Plan limits: nothing grows on hover or focus', () => {
  it('keeps the same markup on mouseenter, mouseover and focus of every entry', () => {
    show({ plan: PLAN })
    const before = section().innerHTML
    const count = section().querySelectorAll('*').length
    for (const el of section().querySelectorAll<HTMLElement>('[data-plan-row], [data-plan-row] button')) {
      fireEvent.mouseEnter(el)
      fireEvent.mouseOver(el)
      fireEvent.focus(el)
    }
    expect(section().querySelectorAll('*').length).toBe(count)
    expect(section().innerHTML).toBe(before)
    expect(section().innerHTML).not.toMatch(/group-hover:|group-focus/)
  })
})

describe('Plan limits: the subscription colours', () => {
  it('puts the sidebar stripe colour as a dot before each name', () => {
    const colors = subColors(SUBS)
    render(<PlanLimitRows rows={ROWS} now={MS} colors={colors} />)
    const mine = own().querySelector<HTMLElement>('[data-sub-dot]')!
    const zen = within(others()!).getByText('Zen').parentElement!.querySelector<HTMLElement>('[data-sub-dot]')!
    expect(mine.dataset.subDot).toBe('Claude Code')
    expect(zen.dataset.subDot).toBe('Zen')
    expect(mine.style.background).not.toBe(zen.style.background)
    expect(own().textContent!.startsWith('●')).toBe(false)
  })
})

describe('Check for a free reset: a Claude limit under 5% (owner, 2026-12-12)', () => {
  const link = (el: HTMLElement | null = section()) => el?.querySelector<HTMLButtonElement>('[data-plan-free-reset]') ?? null

  it('shows at 4.9% left of the 5-hour window, one line under the own bar, opening claude.ai usage', () => {
    show({}, planRows([sub('default', 3, [win('five_hour', 95.1), win('seven_day', 40, 3 * 86400)])], { agent: 'claude' }, NOW))
    const a = link(own())!
    expect(a.textContent).toBe('Check for a free reset')
    expect(a.hasAttribute('data-ext')).toBe(true)
    expect(section().querySelectorAll('[data-plan-free-reset]')).toHaveLength(1)
    fireEvent.click(a)
    expect(openExternal).toHaveBeenCalledWith('https://claude.ai/settings/usage')
  })

  it('shows at 4.9% left of the week, folded too', () => {
    show({ open: false }, planRows([sub('default', 3, [win('five_hour', 10), win('seven_day', 95.1, 3 * 86400)])], { agent: 'claude' }, NOW))
    expect(link(own())).not.toBeNull()
  })

  it('is hidden at 5% left or more', () => {
    show({}, planRows([sub('default', 3, [win('five_hour', 95), win('seven_day', 95, 3 * 86400)])], { agent: 'claude' }, NOW))
    expect(link()).toBeNull()
  })

  it('is hidden once the window reset since its reading', () => {
    show({}, planRows([sub('default', 3, [win('five_hour', 99, -600)])], { agent: 'claude' }, NOW))
    expect(link()).toBeNull()
  })

  it('shows under another Claude sign-in\'s tile, never under Codex\'s', () => {
    show({}, planRows([
      sub('default', 3, [win('five_hour', 10)]),
      sub('zen', 3, [win('five_hour', 98)]),
      sub('default', 3, [win('five_hour', 99), win('seven_day', 99, 3 * 86400)], 'codex'),
    ], { agent: 'claude' }, NOW))
    expect(link(own())).toBeNull()
    expect(link(others()!.querySelector<HTMLElement>('[data-plan-row="claude:zen"]'))).not.toBeNull()
    expect(link(others()!.querySelector<HTMLElement>('[data-plan-row="codex:default"]'))).toBeNull()
  })

  it('is hidden for a Codex session in front and for an API-key provider', () => {
    show({}, planRows([sub('default', 3, [win('five_hour', 99)], 'codex')], { agent: 'codex' }, NOW))
    expect(link()).toBeNull()
    cleanup()
    const metered = { ...sub('deepseek', 3, [win('five_hour', 99)]), provider: 'deepseek' } as Subscription
    show({}, planRows([sub('default', 3, [win('five_hour', 10)]), metered], { agent: 'claude' }, NOW))
    expect(link()).toBeNull()
  })
})
