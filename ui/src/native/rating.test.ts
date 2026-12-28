import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@capacitor/core', () => ({ registerPlugin: () => ({ ask: vi.fn() }) }))

import { ANSWERED_EVENT } from '@/lib/api'
import { AGAIN_AFTER_DAYS, askForRating, countAnswer, MIN_ANSWERS, PAUSE_MS, shouldAsk, type RatingState } from './rating'

const DAY = 86_400_000
const T0 = 20_000 * DAY + 12 * 3_600_000

describe('when the iPhone app asks for a rating', () => {
  beforeEach(() => { vi.useFakeTimers(); localStorage.clear() })
  afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); localStorage.clear() })

  it('waits for ten answers, three different days and three days since the first', () => {
    let s: RatingState | null = null
    for (let i = 0; i < 40; i++) s = countAnswer(s, T0 + i * 1000)
    expect(shouldAsk(s!, T0 + 10 * DAY)).toBe(false) // one busy day
    s = countAnswer(countAnswer(s, T0 + DAY), T0 + 2 * DAY)
    expect(s.days).toBe(3)
    expect(shouldAsk(s, T0 + 2 * DAY)).toBe(false)
    expect(shouldAsk(s, T0 + 3 * DAY)).toBe(true)
    expect(shouldAsk({ ...s, answers: MIN_ANSWERS - 1 }, T0 + 3 * DAY)).toBe(false)
  })

  it('asks once, a moment after an answer, and not again for months', () => {
    let now = T0
    const ask = vi.fn(() => Promise.resolve())
    const stop = askForRating(ask, () => now)
    const answer = () => { window.dispatchEvent(new Event(ANSWERED_EVENT)); vi.advanceTimersByTime(PAUSE_MS) }
    for (let d = 0; d < 3; d++) {
      now = T0 + d * DAY
      for (let i = 0; i < 5; i++) answer()
    }
    expect(ask).not.toHaveBeenCalled()
    now = T0 + 3 * DAY
    window.dispatchEvent(new Event(ANSWERED_EVENT))
    expect(ask).not.toHaveBeenCalled()
    vi.advanceTimersByTime(PAUSE_MS)
    expect(ask).toHaveBeenCalledTimes(1)
    for (let i = 0; i < 20; i++) answer()
    now += (AGAIN_AFTER_DAYS - 1) * DAY
    answer()
    expect(ask).toHaveBeenCalledTimes(1)
    now += DAY
    answer()
    expect(ask).toHaveBeenCalledTimes(2)
    stop()
    now += 2 * AGAIN_AFTER_DAYS * DAY
    answer()
    expect(ask).toHaveBeenCalledTimes(2)
  })

  it('does not ask over a page put away, or when it could not remember having asked', () => {
    localStorage.setItem('caprock.rating', JSON.stringify({ first: T0 - 9 * DAY, answers: 50, days: 9, lastDay: 1, asked: 0 }))
    const ask = vi.fn(() => Promise.resolve())
    const stop = askForRating(ask, () => T0)
    const seen = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    window.dispatchEvent(new Event(ANSWERED_EVENT))
    vi.advanceTimersByTime(PAUSE_MS)
    seen.mockRestore()
    const full = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('full') })
    window.dispatchEvent(new Event(ANSWERED_EVENT))
    vi.advanceTimersByTime(PAUSE_MS)
    full.mockRestore()
    expect(ask).not.toHaveBeenCalled()
    stop()
  })
})
