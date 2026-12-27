import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { dateWords } from './dateformat'

const at = new Date(2026, 10, 3, 9, 5, 7)

describe('dateWords', () => {
  afterEach(() => vi.restoreAllMocks())

  it('says what the toLocale methods say', () => {
    const time = { hour: '2-digit', minute: '2-digit' } as const
    const day = { weekday: 'short', day: 'numeric', month: 'short' } as const
    for (const locale of [[], undefined, 'en-GB', 'en-US'] as const) {
      const l = locale as [] | undefined | string
      expect(dateWords(at, l, time)).toBe(at.toLocaleTimeString(l, time))
      expect(dateWords(at, l, day)).toBe(at.toLocaleDateString(l, day))
      expect(dateWords(at, l, { ...day, ...time })).toBe(at.toLocaleString(l, { ...day, ...time }))
      expect(dateWords(at.getTime(), l, { dateStyle: 'medium', timeStyle: 'short' })).toBe(at.toLocaleString(l, { dateStyle: 'medium', timeStyle: 'short' }))
    }
  })

  it('answers a date that is not one the way they do', () => {
    expect(dateWords(NaN, [], { hour: '2-digit' })).toBe(new Date(NaN).toLocaleTimeString([], { hour: '2-digit' }))
  })

  it('builds one formatter per shape, and new ones when the time zone moves', () => {
    const built = vi.spyOn(Intl, 'DateTimeFormat')
    const shape = { hour: '2-digit', minute: '2-digit', second: '2-digit', year: '2-digit' } as const
    for (let i = 0; i < 50; i++) dateWords(at.getTime() + i, 'en-GB', { ...shape })
    expect(built).toHaveBeenCalledTimes(1)
    const there = new Date().getTimezoneOffset() + 60
    vi.spyOn(Date.prototype, 'getTimezoneOffset').mockReturnValue(there)
    dateWords(at, 'en-GB', { ...shape })
    dateWords(at, 'en-GB', { ...shape })
    expect(built).toHaveBeenCalledTimes(2)
  })
})

// Every one of these built a formatter per call; the screens call them on
// every event of a working agent.
it('no screen builds a date formatter per call', () => {
  const src = join(__dirname, '..')
  const bad: string[] = []
  for (const f of readdirSync(src, { recursive: true, encoding: 'utf8' })) {
    if (!/\.tsx?$/.test(f) || /\.test\.tsx?$/.test(f) || /[\\/]dateformat\.ts$/.test(f)) continue
    const text = readFileSync(join(src, f), 'utf8')
    if (/\.toLocale(Date|Time)String\([^)]|\.toLocaleString\((\[\]|undefined)|\.localeCompare\([^()]*,[^()]*,/.test(text)) bad.push(f)
  }
  expect(bad, 'use dateWords from lib/dateformat (or a kept Intl.Collator)').toEqual([])
})
