/**
 * An approved hand-over is told only when it did not arrive (ADR-127, amended
 * 2026-12-25).
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Frame } from '@/lib/live'
import type { Handover } from '@/lib/api'
import { FAILED_SHOWN_MS, HandOverStatus, failedHandovers } from './HandOverStatus'

const h = vi.hoisted(() => ({ recent: vi.fn(), subs: new Set<(f: Frame) => void>() }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, recentHandovers: h.recent } }
})
vi.mock('@/lib/live', () => ({
  live: { onFrame: (fn: (f: Frame) => void) => { h.subs.add(fn); return () => { h.subs.delete(fn) } } },
}))

const base: Handover = {
  id: 32, ts: 1, from: 'a', from_name: 'caprock-ops', to: 'b', to_name: 'Multiplayer sessions', task: 'x', task_sha256: 'x',
  status: 'approved', expires_at: 2, approved_by_owner: true, decided_at: 100,
}

beforeEach(() => {
  h.recent.mockReset()
  h.subs.clear()
  try { localStorage.clear() } catch { /* */ }
})
afterEach(cleanup)

describe('failedHandovers', () => {
  it('lists only the ones that did not arrive within the day, newest first, until dismissed', () => {
    const now = 1_000_000_000
    const failed: Handover = { ...base, status: 'failed', decided_at: now - 1000 }
    const list: Handover[] = [
      { ...failed, id: 1, decided_at: now - FAILED_SHOWN_MS - 1 },
      { ...failed, id: 2 },
      { ...base, id: 3, decided_at: now - 1000 },
      { ...base, id: 4, decided_at: now - 1000, delivered_at: now, taken_at: now, finished_at: now },
      { ...base, id: 5, decided_at: now - 1000, status: 'declined' },
      { ...failed, id: 6 },
    ]
    expect(failedHandovers(list, now, []).map((x) => x.id)).toEqual([6, 2])
    expect(failedHandovers(list, now, [6]).map((x) => x.id)).toEqual([2])
  })
})

describe('the card', () => {
  // Owner, 2026-12-25 (translated): "this bar is getting on my nerves", of one shown at every step.
  it('says nothing while a hand-over arrives, tells one that did not, and hides it for good on ×', async () => {
    const now = Date.now()
    const ok = { approvers: [], here: { can_approve: true, enrolled: false } }
    const frame = async (handovers: Handover[]) => {
      h.recent.mockResolvedValue({ handovers, ...ok })
      await act(async () => { for (const fn of h.subs) fn({ type: 'handover', seq: 1, data: {} } as Frame) })
    }
    const sent = { ...base, decided_at: now - 60_000 }
    h.recent.mockResolvedValue({ handovers: [sent], ...ok })
    render(<HandOverStatus />)
    await waitFor(() => expect(h.recent).toHaveBeenCalledTimes(1))
    await frame([{ ...sent, delivered_at: now, delivered_via: 'hook', taken_at: now }])
    await frame([{ ...sent, delivered_at: now, delivered_via: 'hook', taken_at: now, finished_at: now, finished_via: 'turn' }])
    expect(screen.queryByTestId('handover-status')).toBeNull()

    const failed: Handover = { ...sent, status: 'failed', note: 'the receiving session ended before its next step' }
    await frame([failed])
    const row = await screen.findByText('Not delivered: the receiving session ended before its next step')
    expect(row.closest('[data-handover-status]')?.textContent).toContain('#32 caprock-ops → Multiplayer sessions')

    fireEvent.click(screen.getByRole('button', { name: 'Hide hand-over 32' }))
    expect(screen.queryByTestId('handover-status')).toBeNull()
    cleanup()
    render(<HandOverStatus />)
    await act(async () => { await Promise.resolve() })
    expect(screen.queryByTestId('handover-status')).toBeNull()
  })
})
