/**
 * What became of an approved hand-over (ADR-127, amended 2026-12-24): one
 * line per hand-over, each step with its time, re-read on every `handover`
 * frame; shown where the asking card was, gone when dismissed or long done.
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Frame } from '@/lib/live'
import type { Handover } from '@/lib/api'
import { HandOverStatus, STATUS_AFTER_DONE_MS, STATUS_SHOWN_MS, STATUS_VISIBLE_MS, handoverProgress, shownHandovers } from './HandOverStatus'

const h = vi.hoisted(() => ({ recent: vi.fn(), subs: new Set<(f: Frame) => void>() }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, recentHandovers: h.recent } }
})
vi.mock('@/lib/live', () => ({
  live: { onFrame: (fn: (f: Frame) => void) => { h.subs.add(fn); return () => { h.subs.delete(fn) } } },
}))

const at = (ms: number) => `t${ms}`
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

describe('handoverProgress', () => {
  it('names each step with its time', () => {
    expect(handoverProgress({ ...base, delivered_at: 200, delivered_via: 'typed', taken_at: 300, finished_at: 400, finished_via: 'turn' }, at))
      .toBe('Approved t100 · delivered t200 · taken on t300 · finished t400')
    expect(handoverProgress(base, at)).toBe('Approved t100 · waits for its next step')
    expect(handoverProgress({ ...base, delivered_at: 200, delivered_via: 'queued' }, at)).toBe('Approved t100 · queued t200')
    expect(handoverProgress({ ...base, delivered_at: 200, finished_at: 500, finished_via: 'ended' }, at)).toBe('Approved t100 · delivered t200 · session ended t500')
    expect(handoverProgress({ ...base, status: 'failed', note: 'the receiving session ended before its next step' }, at))
      .toBe('Approved t100 · not delivered: the receiving session ended before its next step')
    expect(handoverProgress({ ...base, status: 'declined' }, at)).toBe('')
    expect(handoverProgress({ ...base, status: 'pending' }, at)).toBe('')
  })
})

describe('shownHandovers', () => {
  it('lists the approved ones of the last two hours, newest first, until dismissed or done a while', () => {
    const now = 10_000_000
    const list: Handover[] = [
      { ...base, id: 1, decided_at: now - STATUS_SHOWN_MS - 1 },
      { ...base, id: 2, decided_at: now - 1000 },
      { ...base, id: 3, decided_at: now - 1000, status: 'declined' },
      { ...base, id: 4, decided_at: now - 1000, finished_at: now - STATUS_AFTER_DONE_MS - 1 },
      { ...base, id: 5, decided_at: now - 1000, finished_at: now - 1000 },
      { ...base, id: 6, decided_at: now - 1000 },
      { ...base, id: 7, decided_at: undefined, status: 'pending' },
    ]
    expect(shownHandovers(list, now, []).map((x) => x.id)).toEqual([6, 5, 2])
    expect(shownHandovers(list, now, [6]).map((x) => x.id)).toEqual([5, 2])
  })
})

describe('the status card', () => {
  it('shows the line, re-reads it on a handover frame, and hides a row for good on ×', async () => {
    const now = Date.now()
    h.recent.mockResolvedValue({ handovers: [{ ...base, decided_at: now - 60_000 }], approvers: [], here: { can_approve: true, enrolled: false } })
    render(<HandOverStatus />)
    const row = await screen.findByText(/^Approved .* · waits for its next step$/)
    expect(row.closest('[data-handover-status]')?.textContent).toContain('#32 caprock-ops → Multiplayer sessions')

    h.recent.mockResolvedValue({
      handovers: [{ ...base, decided_at: now - 60_000, delivered_at: now - 50_000, delivered_via: 'hook', taken_at: now - 40_000, outcome: 'All green.' }],
      approvers: [], here: { can_approve: true, enrolled: false },
    })
    act(() => { for (const fn of h.subs) fn({ type: 'handover', seq: 1, data: { id: 32, status: 'approved' } } as Frame) })
    const line = await screen.findByText(/ · delivered .* · taken on /)
    expect(line.getAttribute('title')).toBe('All green.')

    fireEvent.click(screen.getByRole('button', { name: 'Hide hand-over 32' }))
    expect(screen.queryByTestId('handover-status')).toBeNull()
    cleanup()
    render(<HandOverStatus />)
    await waitFor(() => expect(h.recent).toHaveBeenCalledTimes(3))
    expect(screen.queryByTestId('handover-status')).toBeNull()
  })

  // Owner, 2026-12-24 (translated): "I want this to hide on a timer, with an indicator".
  it('hides by itself after its time, the ring round its × emptying, held under the pointer, back full on the next step', async () => {
    const now = Date.now()
    const ok = { approvers: [], here: { can_approve: true, enrolled: false } }
    h.recent.mockResolvedValue({ handovers: [{ ...base, decided_at: now - 60_000 }], ...ok })
    vi.useFakeTimers()
    try {
      render(<HandOverStatus />)
      await act(async () => { await vi.advanceTimersByTimeAsync(0) })
      const card = screen.getByTestId('handover-status')
      const gone = () => {
        const ring = card.querySelectorAll('[data-note-ring] circle')[1]!
        return Number(ring.getAttribute('stroke-dashoffset')) / Number(ring.getAttribute('stroke-dasharray'))
      }
      act(() => { vi.advanceTimersByTime(STATUS_VISIBLE_MS / 2) })
      expect(gone()).toBeCloseTo(0.5, 1)
      // Under the pointer it stays, however long, and goes on from there.
      fireEvent.mouseEnter(card)
      act(() => { vi.advanceTimersByTime(STATUS_VISIBLE_MS * 2) })
      expect(gone()).toBeCloseTo(0.5, 1)
      fireEvent.mouseLeave(card)
      act(() => { vi.advanceTimersByTime(STATUS_VISIBLE_MS / 2 - 500) })
      expect(screen.queryByTestId('handover-status')).not.toBeNull()
      act(() => { vi.advanceTimersByTime(1000) })
      expect(screen.queryByTestId('handover-status')).toBeNull()
    } finally {
      vi.useRealTimers()
    }
    // The next step brings it back.
    h.recent.mockResolvedValue({ handovers: [{ ...base, decided_at: now - 60_000, delivered_at: now - 1000, delivered_via: 'hook' }], ...ok })
    act(() => { for (const fn of h.subs) fn({ type: 'handover', seq: 2, data: { id: 32, status: 'approved' } } as Frame) })
    expect(await screen.findByText(/ · delivered /)).toBeTruthy()
    const ring = screen.getByTestId('handover-status').querySelectorAll('[data-note-ring] circle')[1]!
    expect(Number(ring.getAttribute('stroke-dashoffset'))).toBeLessThan(Number(ring.getAttribute('stroke-dasharray')) / 4)
  })

  // Owner, 2026-12-25 (translated): "an indicator on each, and let each close, but in one card".
  it('gives each hand-over its own time, and brings back only the one with a new step', async () => {
    const ok = { approvers: [], here: { can_approve: true, enrolled: false } }
    const frame = async () => { await act(async () => { for (const fn of h.subs) fn({ type: 'handover', seq: 1, data: {} } as Frame); await vi.advanceTimersByTimeAsync(0) }) }
    const ids = () => [...document.querySelectorAll('[data-handover-status]')].map((el) => el.getAttribute('data-handover-status'))
    vi.useFakeTimers()
    try {
      const now = Date.now()
      const a = { ...base, id: 42, decided_at: now - 60_000 }
      const b = { ...base, id: 43, decided_at: now }
      h.recent.mockResolvedValue({ handovers: [a], ...ok })
      const { unmount } = render(<HandOverStatus />)
      await act(async () => { await vi.advanceTimersByTimeAsync(0) })
      act(() => { vi.advanceTimersByTime(STATUS_VISIBLE_MS / 2) })
      h.recent.mockResolvedValue({ handovers: [b, a], ...ok })
      await frame()
      expect(ids()).toEqual(['43', '42'])
      expect(screen.getAllByTestId('handover-status')).toHaveLength(1)
      act(() => { vi.advanceTimersByTime(STATUS_VISIBLE_MS / 2 + 200) })
      expect(ids()).toEqual(['43'])
      act(() => { vi.advanceTimersByTime(STATUS_VISIBLE_MS / 2) })
      expect(ids()).toEqual([])

      // Taken down for an asking card and put back: nothing new, nothing shown.
      unmount()
      render(<HandOverStatus />)
      await act(async () => { await vi.advanceTimersByTimeAsync(0) })
      expect(ids()).toEqual([])
      h.recent.mockResolvedValue({ handovers: [b, { ...a, taken_at: now }], ...ok })
      await frame()
      expect(ids()).toEqual(['42'])
    } finally {
      vi.useRealTimers()
    }
  })
})
