/**
 * The share card's moment strip (components/Nudges.tsx): what it reads, when
 * it shows, what its two buttons do, and that it sends nothing anywhere. The
 * clock is injected (rule 13); the figures are examples.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const env = vi.hoisted(() => ({
  narrow: false,
  asked: [] as string[],
  today: { prs_opened: 31, prs_merged: 0 },
  all: { prs_merged: 40, best: 12, activeDays: 10 },
  month: { prs_merged: 48 },
}))

/** A Week for a period, shaped as GET /v1/week answers. */
const weekOf = vi.hoisted(() => (period: string, todayKey: string) => {
  const days = period === 'all'
    ? Array.from({ length: env.all.activeDays }, (_, i) => ({ day: `2026-09-${String(i + 1).padStart(2, '0')}`, prs_opened: i === 0 ? env.all.best : 1, cost_usd: 1, active: true }))
      .concat([{ day: todayKey, prs_opened: env.today.prs_opened, cost_usd: 1, active: true }])
    : [{ day: todayKey, prs_opened: env.today.prs_opened, cost_usd: 1, active: true }]
  const merged = period === 'all' ? env.all.prs_merged + env.today.prs_merged : period === '30d' ? env.month.prs_merged : env.today.prs_merged
  return {
    period, start: todayKey, end: todayKey, partial: true, from_ms: 0, to_ms: 0, days,
    sessions: 20, scheduled_sessions: 0, active_days: 1, turns: 100, cost_usd: 50, models: [],
    prs_opened: env.today.prs_opened, prs_merged: merged, prs_source: 'github', merges_unresolved: 0,
    commits: 1, files_edited: 1, lines_added: 1, lines_removed: 1, ci_wait_ms: 0, tool_ms: 0,
    agents: [{ agent: 'claude', subagent: false, turns: 100, cost_usd: 50, sessions: 20 }],
    estimates: ['lines_added', 'lines_removed'],
  }
})

const clock = vi.hoisted(() => ({ day: '' }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      weekFor: async (period: string) => { env.asked.push(period); return weekOf(period, clock.day) },
      settings: async () => ({}),
      telegram: async () => ({ bot_set: false, chat_set: false, polling: false }),
    },
  }
})
vi.mock('@/lib/phone', async (orig) => {
  const actual = await orig<typeof import('@/lib/phone')>()
  return { ...actual, useNarrowScreen: () => env.narrow }
})
vi.mock('@/lib/cardimage', () => ({ renderCardPNG: vi.fn(async () => new Blob(['png'], { type: 'image/png' })) }))

import { ShareMoment } from './Nudges'
import { hydratePrompts, promptAt, resetPrompts, markAnswered } from '@/lib/prompts'
import { resetNudgeSlots, setNudgeClock } from '@/lib/nudges'
import { resetShareCache } from '@/lib/sharecache'
import { localDay } from '@/lib/shareprompt'

const DAY = 24 * 60 * 60 * 1000
const wed = new Date(2026, 9, 21, 15, 0).getTime() // Wed 21 Oct 2026, 15:00 local
const novEnd = new Date(2026, 10, 30, 19, 0).getTime() // Mon 30 Nov 2026, 19:00 local
const outbound = vi.fn(async () => { throw new Error('no network in this test') })

function at(now: number) {
  clock.day = localDay(now)
  return render(<ShareMoment now={now} firstReadMs={0} />)
}

beforeEach(() => {
  env.narrow = false
  env.asked = []
  env.today = { prs_opened: 31, prs_merged: 0 }
  env.all = { prs_merged: 40, best: 12, activeDays: 10 }
  env.month = { prs_merged: 48 }
  localStorage.clear()
  resetPrompts()
  resetNudgeSlots()
  resetShareCache()
  outbound.mockClear()
  // Anything that is not the mocked daemon API would go through fetch.
  vi.stubGlobal('fetch', outbound)
})
afterEach(() => { vi.unstubAllGlobals() })

const strip = () => document.querySelector('[data-banner="share-moment"]')

describe('the moment strip', () => {
  it('offers a record day with the card in miniature, read from today and all time once', async () => {
    at(wed)
    await waitFor(() => expect(strip()).not.toBeNull())
    expect(screen.getByText('Your best day yet: 31 pull requests opened')).toBeTruthy()
    expect(screen.getByText("Make a card of it. It's drawn on this computer; nothing leaves until you post it.")).toBeTruthy()
    const mini = document.querySelector('[data-share-mini]')!
    expect(mini.textContent).toBe('31PRs in a day')
    // Today and all of history, once each; the month only on its last evening.
    expect([...env.asked].sort()).toEqual(['all', 'today'])
    expect(outbound).not.toHaveBeenCalled()
  })

  it('See the card opens the sheet on today and answers this moment for good', async () => {
    at(wed)
    await waitFor(() => expect(strip()).not.toBeNull())
    fireEvent.click(screen.getByText('See the card'))
    const dialog = await screen.findByRole('dialog', { name: 'Share your figures' })
    expect(dialog.querySelector('[aria-pressed="true"]')?.textContent).toBe('today')
    expect(promptAt('share-record')).toBe(wed)
    expect(promptAt('share-week')).toBeUndefined() // a mark per moment, not the old shared one
    expect(outbound).not.toHaveBeenCalled()
  })

  it('Not now puts it away, and nothing else is offered or read for seven days', async () => {
    const view = at(wed)
    await waitFor(() => expect(strip()).not.toBeNull())
    fireEvent.click(screen.getByText('Not now'))
    expect(strip()).toBeNull()
    expect(promptAt('share-record')).toBe(wed)
    view.unmount()
    resetNudgeSlots()
    env.asked = []
    // Six days on, a round count would be news: still quiet, and nothing is read.
    env.all.prs_merged = 99; env.today = { prs_opened: 0, prs_merged: 1 }
    at(wed + 6 * DAY)
    await act(async () => { await new Promise((r) => setTimeout(r, 20)) })
    expect(strip()).toBeNull()
    expect(env.asked).toEqual([])
  })

  it('offers the 100th merged pull request on the sheet\'s all time', async () => {
    env.today = { prs_opened: 2, prs_merged: 3 }
    env.all.prs_merged = 97
    at(wed)
    await waitFor(() => expect(screen.queryByText('Your 100th pull request is merged')).not.toBeNull())
    fireEvent.click(screen.getByText('See the card'))
    const dialog = await screen.findByRole('dialog', { name: 'Share your figures' })
    expect(dialog.querySelector('[aria-pressed="true"]')?.textContent).toBe('all time')
    expect(promptAt('share-merged-100')).toBe(wed)
  })

  it('offers the month on its last evening, read from the sheet\'s this month', async () => {
    env.today = { prs_opened: 0, prs_merged: 0 }
    at(novEnd)
    await waitFor(() => expect(screen.queryByText('November is done: 48 pull requests merged')).not.toBeNull())
    expect(env.asked).toContain('30d')
    fireEvent.click(screen.getByText('See the card'))
    const dialog = await screen.findByRole('dialog', { name: 'Share your figures' })
    expect(dialog.querySelector('[aria-pressed="true"]')?.textContent).toBe('this month')
    expect(promptAt('share-month-end')).toBe(novEnd)
  })

  it('offers the year card once from 15 December, on the sheet\'s 2026, whose figures are read before the click', async () => {
    env.today = { prs_opened: 0, prs_merged: 0 }
    const dec15 = new Date(2026, 11, 15, 10, 0).getTime()
    const view = at(dec15)
    await waitFor(() => expect(screen.queryByText('Your 2026 with agents, on one card')).not.toBeNull())
    // Ten September days and today: days with sessions in 2026, from the all-time read.
    expect(document.querySelector('[data-share-mini]')!.textContent).toBe('11days with sessions in 2026')
    await waitFor(() => expect([...env.asked].sort()).toEqual(['2026', 'all', 'today']))
    fireEvent.click(screen.getByText('See the card'))
    const dialog = await screen.findByRole('dialog', { name: 'Share your figures' })
    expect(dialog.querySelector('[aria-pressed="true"]')?.textContent).toBe('2026')
    expect(await screen.findByRole('img', { name: /My year with agents/ })).toBeTruthy()
    expect(promptAt('share-year-2026')).toBe(dec15)
    expect(outbound).not.toHaveBeenCalled()
    view.unmount()
    resetNudgeSlots()
    // Answered: never offered again, even past the seven days.
    at(dec15 + 10 * DAY)
    await act(async () => { await new Promise((r) => setTimeout(r, 20)) })
    expect(screen.queryByText('Your 2026 with agents, on one card')).toBeNull()
  })

  it('a month answered already is not read again', async () => {
    env.today = { prs_opened: 0, prs_merged: 0 }
    markAnswered('share-month-end', novEnd - 8 * DAY) // answered in November, more than seven days back
    at(novEnd)
    await act(async () => { await new Promise((r) => setTimeout(r, 20)) })
    expect(strip()).toBeNull()
    expect(env.asked).not.toContain('30d')
  })

  it('never on the phone layout, and reads nothing there', async () => {
    env.narrow = true
    at(wed)
    await act(async () => { await new Promise((r) => setTimeout(r, 20)) })
    expect(strip()).toBeNull()
    expect(env.asked).toEqual([])
  })

  it('reads nothing on the first paint', () => {
    clock.day = localDay(wed)
    render(<ShareMoment now={wed} />)
    expect(env.asked).toEqual([])
    expect(strip()).toBeNull()
  })

  it('held by the one-a-day pause, a moment is not marked offered, and is offered the next day', async () => {
    // Another strip's turn ended earlier today (lib/nudges.ts, `nudge-ended`).
    hydratePrompts({ 'nudge-ended': wed - 60 * 60 * 1000 })
    setNudgeClock(() => wed)
    const view = at(wed)
    await waitFor(() => expect(env.asked).toContain('today'))
    await act(async () => { await new Promise((r) => setTimeout(r, 20)) })
    expect(strip()).toBeNull()
    expect(promptAt('share-record')).toBeUndefined()
    view.unmount()
    resetNudgeSlots()
    resetShareCache()
    // The next morning the record still stands: it is offered, and its answer
    // marks the moment and starts the pause, the seven-day spacing apart.
    const thu = new Date(2026, 9, 22, 9, 0).getTime()
    setNudgeClock(() => thu)
    at(thu)
    await waitFor(() => expect(strip()).not.toBeNull())
    fireEvent.click(screen.getByText('Not now'))
    expect(promptAt('share-record')).toBe(thu)
    expect(promptAt('nudge-ended')).toBe(thu)
  })

  it('no longer offers the week on a Sunday evening', async () => {
    // A Sunday evening with merges and nothing else to say: the old toast's moment.
    const sunday = new Date(2026, 9, 25, 19, 0).getTime()
    env.today = { prs_opened: 1, prs_merged: 4 }
    env.all.prs_merged = 300
    at(sunday)
    await waitFor(() => expect(env.asked).toContain('today'))
    await act(async () => { await new Promise((r) => setTimeout(r, 20)) })
    expect(strip()).toBeNull()
    expect(screen.queryByText(/Your week is done/)).toBeNull()
  })
})
