/**
 * Which Plan limits rows the inspector shows (owner, 2026-12-01, translated:
 * "agreed on every point"): a row per subscription used in seven days, the
 * session in front's first, the rest in a fixed order; what is left of the
 * tighter window; a reset that passed since its reading reads "Full".
 */
import { describe, expect, it } from 'vitest'
import type { Subscription, SubscriptionWindow } from './api'
import { resetClock } from './limitclock'
import { SEGMENT_GAP, WINDOW_SECONDS, batterySegments, deviceScale,fullSince, fullTitle, leftCaption, leftTone, leftWords, noReading, pace, paceLine, paceTitle, planRows, rowName, rowTitle, segmentFills, tighter, timeLeftPct, usedUp, usedWords, windowTone, withoutFiveHour, sameSegments, type RowWindow } from './planRows'

const NOW = 1_800_000_000 // unix seconds

const win = (window: SubscriptionWindow['window'], used: number, resetsIn = 3600): SubscriptionWindow =>
  ({ window, used_percentage: used, resets_at: NOW + resetsIn, observed_at: (NOW - 60) * 1000 })

function sub(agent: 'claude' | 'codex', id: string, sessions: number, windows: SubscriptionWindow[] = [], over: Partial<Subscription> = {}): Subscription {
  return {
    id, agent, label: id === 'default' ? 'Own sign-in' : id[0]!.toUpperCase() + id.slice(1), default: id === 'default', dir: '', signed_in: true,
    login_command: '', windows, sessions_7d: sessions, cost_7d_usd: 0, running: 0, ...over,
  }
}

const all = [
  sub('claude', 'default', 38, [win('five_hour', 38), win('seven_day', 21)]),
  sub('claude', 'zen', 9, [win('five_hour', 66), win('seven_day', 29)]),
  sub('claude', 'idle', 0, [win('five_hour', 10)]),
  sub('claude', 'deepseek', 4, [], { provider: 'deepseek', label: 'DeepSeek' }),
  sub('codex', 'default', 45, [win('seven_day', 45)]),
  sub('codex', 'work', 0),
]

describe('which rows show', () => {
  it('lists every sign-in that ran a session in seven days, never one left alone for a week or a provider', () => {
    const rows = planRows(all, { agent: 'claude' }, NOW)
    expect(rows.map((r) => r.key)).toEqual(['claude:default', 'claude:zen', 'codex:default'])
  })

  it('puts the session in front first and marks it; the rest keep their order', () => {
    const rows = planRows(all, { agent: 'codex' }, NOW)
    expect(rows.map((r) => r.key)).toEqual(['codex:default', 'claude:default', 'claude:zen'])
    expect(rows.map((r) => r.current)).toEqual([true, false, false])
    const zen = planRows(all, { agent: 'claude', subscription: 'zen' }, NOW)
    expect(zen.map((r) => r.key)).toEqual(['claude:zen', 'claude:default', 'codex:default'])
  })

  it('never re-sorts by what is left', () => {
    const fuller = all.map((s) => (s.id === 'zen' ? { ...s, windows: [win('five_hour', 99)] } : s))
    expect(planRows(fuller, { agent: 'claude' }, NOW).map((r) => r.key)).toEqual(['claude:default', 'claude:zen', 'codex:default'])
  })

  it('shows the session in front even before a turn of it counts', () => {
    const rows = planRows(all, { agent: 'claude', subscription: 'idle' }, NOW)
    expect(rows[0]).toMatchObject({ key: 'claude:idle', current: true, sessions7d: 0 })
  })

  it('is one row with a single subscription', () => {
    const rows = planRows([sub('claude', 'default', 3, [win('five_hour', 50)])], { agent: 'claude' }, NOW)
    expect(rows).toHaveLength(1)
    expect(rows[0]).toMatchObject({ name: 'Claude Code', current: true })
  })

  it('marks nothing for an agent without plans, and lists nothing without a list or windows', () => {
    expect(planRows(all, { agent: 'gemini' }, NOW).some((r) => r.current)).toBe(false)
    expect(planRows([], { agent: 'claude' }, NOW)).toEqual([])
    expect(planRows([], { agent: 'gemini' }, NOW, { five_hour: { used_percentage: 10, resets_at: NOW + 60 } })).toEqual([])
  })

  it('before the list answers, is the session’s own row from the windows the inspector reads', () => {
    const rows = planRows([], { agent: 'claude' }, NOW, { five_hour: { used_percentage: 41, resets_at: NOW + 3600 } })
    expect(rows).toHaveLength(1)
    expect(rows[0]).toMatchObject({ key: 'claude:default', name: 'Claude Code', current: true, sessions7d: undefined })
    expect(rows[0]!.tight).toMatchObject({ window: 'five_hour', left: 59, tone: 'calm' })
  })
})

describe('what a row says', () => {
  it('names the own sign-in by its agent unless renamed, and Codex’s say Codex', () => {
    expect(rowName({ agent: 'claude', label: 'Own sign-in', default: true })).toBe('Claude Code')
    expect(rowName({ agent: 'claude', label: 'Personal', default: true })).toBe('Personal')
    expect(rowName({ agent: 'claude', label: 'Zen', default: false })).toBe('Zen')
    expect(rowName({ agent: 'codex', label: 'Own sign-in', default: true })).toBe('Codex')
    expect(rowName({ agent: 'codex', label: 'Work', default: false })).toBe('Codex · Work')
  })

  it('reads what is left of the tighter window, the weekly one on a tie', () => {
    const [own, zen, codex] = planRows(all, { agent: 'claude' }, NOW)
    expect(own!.tight).toMatchObject({ window: 'five_hour', left: 62 })
    expect(zen!.tight).toMatchObject({ window: 'five_hour', left: 34, tone: 'warn' })
    expect(codex!.tight).toMatchObject({ window: 'seven_day', left: 55 })
    const tie = planRows([sub('claude', 'default', 1, [win('five_hour', 50), win('seven_day', 50)])], { agent: 'claude' }, NOW)[0]!
    expect(tie.tight!.window).toBe('seven_day')
    expect(tighter(undefined, undefined)).toBeUndefined()
  })

  it('names the window after the percent, so a switch to the weekly one is visible', () => {
    // 98% of the 5-hour used, 89% of the week: "2% 5h left"; the 5-hour
    // window reopens and the same tile reads "11% week left", not a bare 11%
    // that looks like the limit came back (owner, 2026-12-06).
    const five = { window: 'five_hour', left: 2 } as const
    const week = { window: 'seven_day', left: 11 } as const
    expect(leftWords(tighter({ ...five, resetsAt: 0, reopened: false }, { ...week, resetsAt: 0, reopened: false })!)).toBe('5h left')
    expect(leftWords(tighter({ ...five, resetsAt: 0, reopened: true }, { ...week, resetsAt: 0, reopened: false })!)).toBe('week left')
  })

  it('is calm above 40% left, amber at 40% or less, red under 15%', () => {
    expect(leftTone(41)).toBe('calm')
    expect(leftTone(40)).toBe('warn')
    expect(leftTone(15)).toBe('warn')
    expect(leftTone(14)).toBe('danger')
  })

  it('marks a window whose reset passed as reopened, with no figure of its own', () => {
    const past = sub('claude', 'default', 2, [win('five_hour', 100, -600), win('seven_day', 80)])
    const [r] = planRows([past], { agent: 'claude' }, NOW)
    expect(r!.five).toMatchObject({ reopened: true })
    expect(r!.five!.left).toBeUndefined()
    // The week is still current: it is the tighter one.
    expect(r!.tight).toMatchObject({ window: 'seven_day', left: 20, tone: 'warn' })
    const both = sub('claude', 'default', 2, [win('five_hour', 100, -600), win('seven_day', 100, -60)])
    const [b] = planRows([both], { agent: 'claude' }, NOW)
    expect(b!.tight).toBeUndefined()
    expect(b!.reopenedWin).toMatchObject({ window: 'seven_day', reopened: true })
  })

  // Always "left"; what is used is in the tooltip (owner, 2026-12-02,
  // translated: "is 53% left or used?").
  it('in the tooltip, every window as left and used, its reset, and the week’s sessions', () => {
    const [own] = planRows(all, { agent: 'claude' }, NOW)
    const ms = NOW * 1000
    const at = resetClock((NOW + 3600) * 1000, ms)
    expect(rowTitle({ ...own!, account: 'me@example.com' }, ms)).toBe([
      'me@example.com',
      `5-hour 62% left, 38% used, resets ${at}`,
      `weekly 79% left, 21% used, resets ${at}`,
      '7 days: 38 sessions',
    ].join('\n'))
    const one = planRows([sub('claude', 'default', 1, [win('five_hour', 100, -600)])], { agent: 'claude' }, NOW)[0]!
    expect(rowTitle(one, ms)).toBe(`5-hour full since ${resetClock((NOW - 600) * 1000, ms)}, refreshes with the next session on it\nweekly not reported\n7 days: 1 session`)
    expect(usedWords(own!.tight!)).toBe('38% used')
  })

  it('names what the big figure is: the limit, never the time', () => {
    const w = (window: RowWindow['window']): RowWindow => ({ window, resetsAt: NOW + 60, reopened: false, left: 50, tone: 'calm' })
    expect(leftCaption(w('seven_day'))).toBe('of the weekly limit left')
    expect(leftCaption(w('five_hour'))).toBe('of the 5-hour limit left')
  })
})

/** A current window with `left` percent left whose reset is `resetsIn` seconds away. */
const cur = (window: RowWindow['window'], left: number, resetsIn: number): RowWindow =>
  ({ window, resetsAt: resetsIn ? NOW + resetsIn : 0, reopened: false, left, tone: leftTone(left) })

describe('the time tick: the share of the window’s time left', () => {
  it('is (reset − now) / the window’s length', () => {
    expect(WINDOW_SECONDS).toEqual({ five_hour: 18_000, seven_day: 604_800 })
    expect(timeLeftPct(cur('five_hour', 50, 3600), NOW)).toBeCloseTo(20)
    expect(timeLeftPct(cur('seven_day', 50, 0.2 * 604_800), NOW)).toBeCloseTo(20)
    expect(timeLeftPct(cur('seven_day', 50, 604_800), NOW)).toBe(100)
  })

  it('stays within 0–100 for a reset further than a window away', () => {
    expect(timeLeftPct(cur('five_hour', 50, 9 * 3600), NOW)).toBe(100)
  })

  it('is absent when the reset is unknown, passed, or there is no window', () => {
    expect(timeLeftPct(cur('five_hour', 50, 0), NOW)).toBeUndefined()
    expect(timeLeftPct({ window: 'five_hour', resetsAt: NOW - 60, reopened: true }, NOW)).toBeUndefined()
    expect(timeLeftPct(undefined, NOW)).toBeUndefined()
  })
})

describe('the pace line: what is to spare, or when it runs out', () => {
  it('is ahead when no more of the limit is gone than of the time', () => {
    const w = cur('seven_day', 53, 0.2 * 604_800)
    expect(pace(w, NOW)).toBe('ahead')
    // 47% used in 80% of the week: 58.75% by the reset, 41% to spare.
    expect(paceLine(w, NOW)).toBe('~41% to spare')
    expect(paceTitle(w, NOW)).toBe('47% used, 80% of the week gone, at this pace')
    expect(pace(cur('five_hour', 20, 3600), NOW)).toBe('ahead') // equal: not behind
  })

  it('is behind when more of the time is left than of the limit', () => {
    const w = cur('five_hour', 30, 0.8 * 18_000)
    expect(pace(w, NOW)).toBe('behind')
    // 70% used in an hour: the 30% left lasts 30/70 of an hour, ~26 minutes,
    // rounded to five minutes.
    const out = Math.round((NOW + (30 * 3600) / 70) / 300) * 300
    const time = new Date(out * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    expect(paceLine(w, NOW)).toBe(`Runs out ${resetClock(out * 1000, NOW * 1000).replace(time, `~${time}`)}`)
    expect(paceLine(w, NOW)).toContain('~')
    expect(paceTitle(w, NOW)).toBe('70% used, 20% of the 5 hours gone, at this pace')
  })

  it('says just enough when next to nothing would be left', () => {
    expect(paceLine(cur('five_hour', 20, 3600), NOW)).toBe('Just enough until the reset') // 80% used in 80% of the time
  })

  it('says nothing without a reset time or a figure', () => {
    expect(pace(cur('five_hour', 30, 0), NOW)).toBeUndefined()
    expect(paceLine(cur('five_hour', 30, 0), NOW)).toBe('')
    expect(paceTitle(cur('five_hour', 30, 0), NOW)).toBe('')
    expect(paceLine({ window: 'five_hour', resetsAt: NOW - 1, reopened: true }, NOW)).toBe('')
  })

  it('says a used-up window is used up and when it comes back, never when it runs out (owner, 2026-12-09)', () => {
    // 0% of the week left with a day to run: it has already run out.
    const w = cur('seven_day', 0, 86_400)
    const back = resetClock((NOW + 86_400) * 1000, NOW * 1000)
    expect(usedUp(w)).toBe(true)
    expect(paceLine(w, NOW)).toBe(`Back ${back}`)
    expect(paceLine(w, NOW)).not.toMatch(/Runs out/)
    expect(paceTitle(w, NOW)).toBe(`100% used, resets ${back}`)
    expect(windowTone(w, NOW)).toBe('danger')
    // The same within the hour, on a 5-hour window.
    expect(paceLine(cur('five_hour', 0, 600), NOW)).toBe(`Back ${resetClock((NOW + 600) * 1000, NOW * 1000)}`)
  })

  it('says only "Used up" when the reset is not known', () => {
    const w = cur('five_hour', 0, 0)
    expect(paceLine(w, NOW)).toBe('Used up')
    expect(paceTitle(w, NOW)).toBe('100% used')
    expect(windowTone(w, NOW)).toBe('danger')
  })

  it('is not used up with anything left, nor once the window reopened', () => {
    expect(usedUp(cur('five_hour', 1, 600))).toBe(false)
    expect(usedUp({ window: 'five_hour', resetsAt: NOW - 1, reopened: true })).toBe(false)
    expect(usedUp(undefined)).toBe(false)
  })

  it('draws no runs-out time that is already past', () => {
    // 99% of the week used in its first hour: the 1% left lasts under a
    // minute, which the hour's rounding puts before now (20 past).
    const now = Math.floor(NOW / 3600) * 3600 + 20 * 60
    const w: RowWindow = { window: 'seven_day', resetsAt: now + 604_800 - 3600, reopened: false, left: 1, tone: leftTone(1) }
    expect(pace(w, now)).toBe('behind')
    expect(paceLine(w, now)).toBe('')
  })

  it('colours only a window that runs out before its reset: amber, red under 15% left', () => {
    expect(windowTone(cur('seven_day', 60, 0.9 * 604_800), NOW)).toBe('warn')
    expect(windowTone(cur('seven_day', 60, 0.1 * 604_800), NOW)).toBe('calm')
    expect(windowTone(cur('seven_day', 10, 0.9 * 604_800), NOW)).toBe('danger')
    // Enough until the reset is calm, however little is left (owner, 2026-12-03).
    expect(windowTone(cur('seven_day', 35, 0.1 * 604_800), NOW)).toBe('calm')
    expect(windowTone(cur('seven_day', 10, 0.05 * 604_800), NOW)).toBe('calm')
    // No reset time, no pace: the thresholds of what is left decide.
    expect(windowTone(cur('seven_day', 35, 0), NOW)).toBe('warn')
    expect(windowTone(cur('seven_day', 10, 0), NOW)).toBe('danger')
  })
})

describe('the segments and a window with no figure', () => {
  it('fills one segment per 10% left and the next to its exact share', () => {
    const z = (n: number) => Array<number>(n).fill(0)
    const one = (n: number) => Array<number>(n).fill(1)
    expect(segmentFills(0)).toEqual(z(10))
    expect(segmentFills(100)).toEqual(one(10))
    expect(segmentFills(36)).toEqual([...one(3), 0.6, ...z(6)])
    expect(segmentFills(53)).toEqual([...one(5), 0.3, ...z(4)])
    // On a boundary every lit segment is whole, none partial.
    expect(segmentFills(40)).toEqual([...one(4), ...z(6)])
    expect(segmentFills(10)).toEqual([1, ...z(9)])
    expect(segmentFills(90)).toEqual([...one(9), 0])
    expect(segmentFills(99)).toEqual([...one(9), 0.9])
  })

  it('always draws ten segments whose fill adds up to what is left', () => {
    for (let left = 0; left <= 100; left++) {
      const f = segmentFills(left)
      expect(f).toHaveLength(10)
      expect(f.every((x) => x >= 0 && x <= 1)).toBe(true)
      // Full segments first, then at most one partial, then empty ones.
      expect(f.filter((x) => x > 0 && x < 1).length).toBeLessThanOrEqual(1)
      expect([...f].sort((a, b) => b - a)).toEqual(f)
      if (left >= 1) expect(f.reduce((a, b) => a + b, 0) * 10).toBeCloseTo(left, 9)
    }
  })

  it('shows a sliver while anything is left, and nothing out of range', () => {
    expect(segmentFills(0.4)[0]).toBe(0.1)
    expect(segmentFills(1)[0]).toBe(0.1)
    expect(segmentFills(-5)).toEqual(segmentFills(0))
    expect(segmentFills(120)).toEqual(segmentFills(100))
  })

  it('says no reading yet for a window never read, Full since its reset for one that reset since', () => {
    expect(noReading(undefined)).toBe('no reading yet')
    expect(fullSince(undefined, NOW * 1000)).toBe('')
    const gone: RowWindow = { window: 'five_hour', resetsAt: NOW - 60, reopened: true }
    const at = resetClock((NOW - 60) * 1000, NOW * 1000)
    expect(noReading(gone)).toBe('Full')
    expect(fullSince(gone, NOW * 1000)).toBe(`since ${at}`)
    expect(fullTitle(gone, NOW * 1000)).toBe(`Reset ${at} since its last reading, so it is full. The figure refreshes with the next session on it`)
    // A current window is not full, whatever is left.
    expect(fullSince({ window: 'five_hour', resetsAt: NOW + 60, reopened: false, left: 100 }, NOW * 1000)).toBe('')
  })
})

// Ultra has no five-hour limit (owner, 2026-12-02, translated: "yes" to hiding
// its "5-hour · no reading yet" line); a reported figure still shows.
describe('a plan with no five-hour limit', () => {
  const ultra = (r: { id: string }) => r.id === 'default'
  it('hides the 5-hour window of a week-only plan that reports none, and leaves it out of the words', () => {
    const [own] = withoutFiveHour(planRows([sub('claude', 'default', 3, [win('seven_day', 30)])], { agent: 'claude' }, NOW), ultra)
    expect(own!.fiveHidden).toBe(true)
    expect(rowTitle(own!, NOW * 1000)).not.toMatch(/5-hour/)
    expect(rowTitle(own!, NOW * 1000)).toMatch(/^weekly 70% left/)
  })

  it('keeps a 5-hour figure that is reported, even on that plan', () => {
    const [own] = withoutFiveHour(planRows([sub('claude', 'default', 3, [win('five_hour', 20), win('seven_day', 30)])], { agent: 'claude' }, NOW), ultra)
    expect(own!.fiveHidden).toBeUndefined()
    expect(rowTitle(own!, NOW * 1000)).toMatch(/5-hour 80% left/)
  })

  it('leaves another plan’s missing 5-hour window as not reported', () => {
    const rows = planRows([sub('claude', 'default', 3, [win('seven_day', 30)]), sub('claude', 'zen', 3, [win('seven_day', 30)])], { agent: 'claude' }, NOW)
    const [own, zen] = withoutFiveHour(rows, ultra)
    expect(own!.fiveHidden).toBe(true)
    expect(zen!.fiveHidden).toBeUndefined()
    expect(rowTitle(zen!, NOW * 1000)).toMatch(/5-hour not reported/)
  })
})

describe('batterySegments', () => {
  /** The device-pixel edges of a layout: [left, right] of each segment. */
  const edges = (x: number, dpr: number, boxes: ReturnType<typeof batterySegments>) =>
    boxes.map((b) => [(x + b.left) * dpr, (x + b.left + b.width) * dpr] as const)
  const whole = (v: number) => Math.abs(v - Math.round(v)) < 1e-6

  // 1x, 1.5x, 2x; the desktop app's 90% and 110% on a 2x screen (1.8, 2.2) and
  // on a 1x one (0.9, 1.1); a bar starting on and between device pixels; the
  // 280px inspector, the 324px block, a fractional width.
  const ratios = [1, 1.5, 2, 1.8, 2.2, 0.9, 1.1, 1.25, 2.75]
  const offsets = [0, 0.3, 0.5, 12.45, 100.7, 1033.3333]
  const widths = [140, 250.4, 280, 318, 324, 327.33, 401.9]
  for (const dpr of ratios) {
    it(`draws every gap the same whole number of device pixels at ${dpr}x`, () => {
      for (const x of offsets) {
        for (const w of widths) {
          const boxes = batterySegments(x, w, dpr, 10)
          expect(boxes).toHaveLength(10)
          const e = edges(x, dpr, boxes)
          // Every edge on a device pixel.
          for (const [l, r] of e) {
            expect(whole(l) && whole(r), `x=${x} w=${w}: ${l}..${r}`).toBe(true)
          }
          // Every gap one number of device pixels, the CSS gap rounded.
          const gaps = e.slice(1).map(([l], i) => Math.round(l - e[i]![1]))
          expect(new Set(gaps).size, `x=${x} w=${w}: gaps ${gaps}`).toBe(1)
          expect(gaps[0]).toBe(Math.max(1, Math.round(SEGMENT_GAP * dpr)))
          // Every segment one width.
          expect(new Set(e.map(([l, r]) => Math.round(r - l))).size).toBe(1)
          // Inside the bar, the spare (fewer device pixels than segments) after the last.
          expect(e[0]![0]).toBeGreaterThanOrEqual(x * dpr - 0.01)
          expect(e[0]![0] - x * dpr).toBeLessThan(1)
          const spare = (x + w) * dpr - e[9]![1]
          expect(spare).toBeGreaterThanOrEqual(-0.01)
          expect(spare).toBeLessThan(11)
        }
      }
    })
  }
  it('is empty while the bar is not measured, or too narrow for a pixel a segment', () => {
    expect(batterySegments(0, 0, 2, 10)).toEqual([])
    expect(batterySegments(0, Number.NaN, 2, 10)).toEqual([])
    expect(batterySegments(Number.NaN, 300, 2, 10)).toEqual([])
    expect(batterySegments(0, 30, 1, 10)).toEqual([])
    expect(batterySegments(0, 300, 1, 0)).toEqual([])
  })
  it('treats a missing ratio as 1x', () => {
    expect(batterySegments(0, 318, 0, 10)).toEqual(batterySegments(0, 318, 1, 10))
    expect(batterySegments(0, 318, 1, 10)[0]).toEqual({ left: 0, width: 29 })
  })
  it('counts the app\'s zoom once: in a whole ratio WebKit left it out of, never in one that has it', () => {
    expect(deviceScale(2, 1.1)).toBeCloseTo(2.2, 9)
    expect(deviceScale(1, 1.25)).toBe(1.25)
    expect(deviceScale(2.200000047683716, 1.1)).toBe(2.200000047683716)
    expect(deviceScale(1.5, 1.1)).toBe(1.5)
    expect(deviceScale(2)).toBe(2)
    expect(deviceScale(Number.NaN, 1.1)).toBeCloseTo(1.1, 9)
    expect(deviceScale(2, 0)).toBe(2)
  })
  it('tells a changed layout from a re-measure that changed nothing', () => {
    expect(sameSegments(batterySegments(4, 318, 2.2, 10), batterySegments(4, 318, 2.2, 10))).toBe(true)
    expect(sameSegments(batterySegments(4, 318, 2.2, 10), batterySegments(4.2, 318, 2.2, 10))).toBe(false)
    expect(sameSegments([], batterySegments(4, 318, 2.2, 10))).toBe(false)
  })
})
