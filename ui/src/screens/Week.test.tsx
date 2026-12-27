import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'

vi.mock('@/components/WeekCard', async (orig) => ({ ...(await orig<object>()), WeekCard: () => <div>card</div> }))
vi.mock('@/components/CompactionsPanel', () => ({ CompactionsPanel: () => null }))

import { WeekScreen } from './Week'

const week = {
  start: '2026-12-14', end: '2026-12-20', from_ms: 0, to_ms: 1, partial: false, period: '7d',
  sessions: 3, active_days: 2, turns: 10, cost_usd: 5, days: [], agents: [], prs_merged: 4, prs_opened: 4,
}

afterEach(() => vi.unstubAllGlobals())

describe('WeekScreen', () => {
  it('keeps share, save and copy in a bar that sticks, and Share holds the destinations', async () => {
    vi.stubGlobal('fetch', vi.fn(async (u: string) => new Response(JSON.stringify(String(u).includes('/v1/week') ? week : {}), { headers: { 'content-type': 'application/json' } })))
    render(<WeekScreen start="2026-12-14" />)
    await screen.findByText('card')
    const bar = document.querySelector<HTMLElement>('[data-week-bar]')!
    expect(bar.className).toContain('sticky')
    for (const name of ['Share', 'Save image', 'Copy image']) {
      expect(bar.contains(screen.getByRole('button', { name }))).toBe(true)
    }
    expect(screen.queryByRole('button', { name: 'Post to X' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Share' }))
    expect(screen.getByRole('button', { name: 'Post to X' })).toBeTruthy()
    fireEvent.keyDown(window, { key: 'Escape' })
    expect(screen.queryByRole('button', { name: 'Post to X' })).toBeNull()
  })
})
