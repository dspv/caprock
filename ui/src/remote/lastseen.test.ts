import { afterEach, describe, expect, it, vi } from 'vitest'
import { SEEN_WRITE_MS, forgetSeen, lastSeen, noteSeen, resetSeenMemory, seenText } from './lastseen'

afterEach(() => {
  localStorage.clear()
  resetSeenMemory()
  vi.restoreAllMocks()
})

// What *Last seen 20:10* rests on: the phone's own record of the computer's
// last answer, kept across pages, per computer (owner, 2026-12-02).
describe('when this phone last heard from a computer', () => {
  it('is kept in storage, so a page opened later still knows', () => {
    noteSeen('mac', 1_000_000)
    resetSeenMemory()
    expect(lastSeen('mac')).toBe(1_000_000)
    expect(lastSeen('other')).toBeNull()
  })
  it('writes at most once per SEEN_WRITE_MS, and never goes back in time', () => {
    const set = vi.spyOn(Storage.prototype, 'setItem')
    noteSeen('mac', 1_000_000)
    noteSeen('mac', 1_000_000 + 100)
    noteSeen('mac', 1_000_000 + 200)
    expect(set).toHaveBeenCalledTimes(1)
    expect(lastSeen('mac')).toBe(1_000_200)
    noteSeen('mac', 1_000_000 + SEEN_WRITE_MS)
    expect(set).toHaveBeenCalledTimes(2)
    noteSeen('mac', 5)
    expect(lastSeen('mac')).toBe(1_000_000 + SEEN_WRITE_MS)
  })
  it('goes with the computer', () => {
    noteSeen('mac', 1_000_000)
    noteSeen('mini', 2_000_000)
    forgetSeen('mac')
    expect(lastSeen('mac')).toBeNull()
    expect(lastSeen('mini')).toBe(2_000_000)
  })
  it('never throws when storage is refused or holds junk', () => {
    localStorage.setItem('caprock.remote.lastSeen', 'not json')
    expect(lastSeen('mac')).toBeNull()
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('quota') })
    expect(() => noteSeen('mac', 7_000_000)).not.toThrow()
    expect(lastSeen('mac')).toBe(7_000_000)
  })
})

describe('the time it reads as', () => {
  const clock = (t: number) => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  it('a clock time today, "yesterday" before midnight, a date before that', () => {
    const now = new Date(2026, 11, 2, 22, 0).getTime()
    const today = new Date(2026, 11, 2, 20, 10).getTime()
    const yesterday = new Date(2026, 11, 1, 23, 5).getTime()
    const older = new Date(2026, 10, 30, 9, 0).getTime()
    expect(seenText(today, now)).toBe(clock(today))
    expect(seenText(yesterday, now)).toBe(`yesterday ${clock(yesterday)}`)
    expect(seenText(older, now)).toMatch(new RegExp(`30.*${clock(older)}$`))
  })
})
