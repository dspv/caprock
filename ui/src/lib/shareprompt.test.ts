/**
 * The share card's moments (lib/shareprompt.ts). An offer that fires too
 * often is worse than none, so most of these are about when it stays quiet.
 * Every time is a fixed local date (rule 13): never the wall clock. The
 * figures are examples.
 */
import { describe, expect, it } from 'vitest'
import {
  baselineOf, findMoment, localDay, mergedStep, monthEndDue, spaced,
  MOMENT_SPACING_MS, RECORD_MIN_DAYS, RECORD_MIN_PRS, type Baseline, type Marks,
} from './shareprompt'

const DAY = 24 * 60 * 60 * 1000
// Local times, so the rules are the reader's evening wherever the test runs.
const wed = new Date(2026, 9, 21, 15, 0).getTime() // Wed 21 Oct 2026, 15:00
const day = localDay(wed)

const base = (over: Partial<Baseline> = {}): Baseline =>
  ({ day, bestBefore: 12, activeBefore: 30, mergedBefore: 40, ...over })

const today = (opened: number, merged = 0) => ({ prs_opened: opened, prs_merged: merged })

describe('baselineOf', () => {
  it('takes the best earlier day, the earlier active days and the merges before today', () => {
    const all = {
      prs_merged: 120,
      days: [
        { day: '2026-10-18', prs_opened: 9, cost_usd: 1, active: true },
        { day: '2026-10-19', prs_opened: 0, cost_usd: 0, active: false },
        { day: '2026-10-20', prs_opened: 14, cost_usd: 1, active: true },
        // Today is left out of the best day: it is the one being compared.
        { day, prs_opened: 31, cost_usd: 1, active: true },
      ],
    }
    // The year card's count: days with sessions in 2026, today included.
    expect(baselineOf(all, { prs_merged: 5 }, day)).toEqual({ day, bestBefore: 14, activeBefore: 2, mergedBefore: 115, yearActive: 3 })
  })
})

describe('the year card', () => {
  const dec14 = new Date(2026, 11, 14, 20, 0).getTime()
  const dec15 = new Date(2026, 11, 15, 9, 0).getTime()
  const jan31 = new Date(2027, 0, 31, 23, 0).getTime()
  const feb1 = new Date(2027, 1, 1, 9, 0).getTime()
  const on = (t: number, yearActive = 40) => ({ base: base({ day: localDay(t), yearActive, mergedBefore: 0 }), today: today(0) })
  it('is offered from 15 December 2026 to the end of January 2027, on the sheet\'s 2026', () => {
    expect(findMoment(dec14, on(dec14), {})).toBeNull()
    const m = findMoment(dec15, on(dec15), {})
    expect(m).toMatchObject({ kind: 'year', mark: 'share-year-2026', period: '2026', figure: 40, label: 'days with sessions in 2026' })
    expect(m?.title).toBe('Your 2026 with agents, on one card')
    expect(findMoment(jan31, on(jan31), {})?.kind).toBe('year')
    expect(findMoment(feb1, on(feb1), {})).toBeNull()
  })
  it('needs a week of days with sessions in the year, and a baseline that knows them', () => {
    expect(findMoment(dec15, on(dec15, RECORD_MIN_DAYS - 1), {})).toBeNull()
    expect(findMoment(dec15, on(dec15, RECORD_MIN_DAYS), {})?.kind).toBe('year')
    // A baseline kept by an older version has no year count: nothing until the next day's read.
    expect(findMoment(dec15, { base: { day: localDay(dec15), bestBefore: 0, activeBefore: 30, mergedBefore: 0 }, today: today(0) }, {})).toBeNull()
  })
  it('is offered once, for good, whichever way it was answered, and spaces the other moments', () => {
    expect(findMoment(jan31, on(jan31), { 'share-year-2026': dec15 })).toBeNull()
    // Answered today: no other moment for seven days.
    const marks: Marks = { 'share-year-2026': dec15 }
    expect(spaced(dec15 + DAY, marks)).toBe(false)
    expect(spaced(dec15 + 7 * DAY, marks)).toBe(true)
  })
  it('a record day comes first; the year before a round count', () => {
    const facts = { base: base({ day: localDay(dec15), yearActive: 40, mergedBefore: 100 }), today: today(31) }
    expect(findMoment(dec15, facts, {})?.kind).toBe('record-day')
    expect(findMoment(dec15, { ...facts, today: today(3) }, {})?.kind).toBe('year')
  })
})

describe('record day', () => {
  it('fires when today beats every earlier day, past the floor', () => {
    const m = findMoment(wed, { base: base(), today: today(31) }, {})
    expect(m).toMatchObject({ kind: 'record-day', mark: 'share-record', period: 'today', figure: 31, label: 'PRs in a day' })
    expect(m?.title).toBe('Your best day yet: 31 pull requests opened')
  })
  it('a tie is not a record', () => {
    expect(findMoment(wed, { base: base(), today: today(12) }, {})).toBeNull()
    expect(findMoment(wed, { base: base(), today: today(13) }, {})?.kind).toBe('record-day')
  })
  it('needs RECORD_MIN_PRS opened today', () => {
    const fresh = base({ bestBefore: 1 })
    expect(findMoment(wed, { base: fresh, today: today(RECORD_MIN_PRS - 1) }, {})).toBeNull()
    expect(findMoment(wed, { base: fresh, today: today(RECORD_MIN_PRS) }, {})?.kind).toBe('record-day')
  })
  it('needs RECORD_MIN_DAYS earlier days with sessions: the second day of use is no record', () => {
    expect(findMoment(wed, { base: base({ bestBefore: 0, activeBefore: 1 }), today: today(40) }, {})).toBeNull()
    expect(findMoment(wed, { base: base({ activeBefore: RECORD_MIN_DAYS - 1 }), today: today(40) }, {})).toBeNull()
    expect(findMoment(wed, { base: base({ activeBefore: RECORD_MIN_DAYS }), today: today(40) }, {})?.kind).toBe('record-day')
  })
  it('ignores a baseline taken on another day', () => {
    expect(findMoment(wed + DAY, { base: base(), today: today(31) }, {})).toBeNull()
  })
  it('is offered once that day, either answer; a later record day is a new moment', () => {
    const answered: Marks = { 'share-record': wed - 60_000 }
    expect(findMoment(wed, { base: base(), today: today(31) }, answered)).toBeNull()
    const later = wed + 9 * DAY
    expect(findMoment(later, { base: base({ day: localDay(later), bestBefore: 31 }), today: today(35) }, answered)?.kind).toBe('record-day')
  })
})

describe('round count merged', () => {
  it('the 100th, then the 500th, then the 1,000th, while each is fresh', () => {
    expect(mergedStep(99)).toBeUndefined()
    expect(mergedStep(100)).toBe(100)
    expect(mergedStep(124)).toBe(100)
    expect(mergedStep(125)).toBeUndefined() // an install that already had 340 hears nothing of its 100th
    expect(mergedStep(499)).toBeUndefined()
    expect(mergedStep(500)).toBe(500)
    expect(mergedStep(1000)).toBe(1000)
    expect(mergedStep(1249)).toBe(1000)
    expect(mergedStep(1250)).toBeUndefined()
  })
  it('counts the merges before today plus today\'s', () => {
    expect(findMoment(wed, { base: base({ mergedBefore: 97 }), today: today(0, 2) }, {})).toBeNull()
    const m = findMoment(wed, { base: base({ mergedBefore: 97 }), today: today(0, 3) }, {})
    expect(m).toMatchObject({ kind: 'merged', mark: 'share-merged-100', period: 'all', figure: 100 })
    expect(m?.title).toBe('Your 100th pull request is merged')
    expect(findMoment(wed, { base: base({ mergedBefore: 999 }), today: today(0, 1) }, {})?.title).toBe('Your 1,000th pull request is merged')
  })
  it('each count is answered for good, and the next one has its own mark', () => {
    const marks: Marks = { 'share-merged-100': wed - 30 * DAY }
    expect(findMoment(wed, { base: base({ mergedBefore: 110 }), today: today(0) }, marks)).toBeNull()
    expect(findMoment(wed, { base: base({ mergedBefore: 510 }), today: today(0) }, marks)?.mark).toBe('share-merged-500')
  })
})

describe('month\'s end', () => {
  const lastDay1759 = new Date(2026, 10, 30, 17, 59).getTime() // Mon 30 Nov 2026
  const lastDay1800 = new Date(2026, 10, 30, 18, 0).getTime()
  const lastDay2359 = new Date(2026, 10, 30, 23, 59).getTime()
  const firstOfNext = new Date(2026, 11, 1, 18, 30).getTime()
  const dayBefore = new Date(2026, 10, 29, 20, 0).getTime()
  it('is due on the month\'s last day from 18:00 local, and only then', () => {
    expect(monthEndDue(lastDay1759)).toBe(false)
    expect(monthEndDue(lastDay1800)).toBe(true)
    expect(monthEndDue(lastDay2359)).toBe(true)
    expect(monthEndDue(dayBefore)).toBe(false)
    expect(monthEndDue(firstOfNext)).toBe(false)
    // Months of every length: February, a leap February, a 31-day month.
    expect(monthEndDue(new Date(2027, 1, 28, 19, 0).getTime())).toBe(true)
    expect(monthEndDue(new Date(2028, 1, 28, 19, 0).getTime())).toBe(false)
    expect(monthEndDue(new Date(2028, 1, 29, 19, 0).getTime())).toBe(true)
    expect(monthEndDue(new Date(2026, 11, 30, 19, 0).getTime())).toBe(false)
    expect(monthEndDue(new Date(2026, 11, 31, 19, 0).getTime())).toBe(true)
  })
  it('names the month and its merged count, and needs one merged', () => {
    const m = findMoment(lastDay1800, { month: { prs_merged: 48 } }, {})
    expect(m).toMatchObject({ kind: 'month-end', mark: 'share-month-end', period: '30d', figure: 48, label: 'PRs in Nov' })
    expect(m?.title).toBe('November is done: 48 pull requests merged')
    expect(findMoment(lastDay1800, { month: { prs_merged: 1 } }, {})?.title).toBe('November is done: 1 pull request merged')
    expect(findMoment(lastDay1800, { month: { prs_merged: 0 } }, {})).toBeNull()
    expect(findMoment(lastDay1759, { month: { prs_merged: 48 } }, {})).toBeNull()
  })
  it('once a month; next month\'s end is a new moment', () => {
    expect(findMoment(lastDay2359, { month: { prs_merged: 48 } }, { 'share-month-end': lastDay1800 })).toBeNull()
    const decEnd = new Date(2026, 11, 31, 19, 0).getTime()
    expect(findMoment(decEnd, { month: { prs_merged: 9 } }, { 'share-month-end': lastDay1800 })?.title).toBe('December is done: 9 pull requests merged')
  })
})

describe('spacing', () => {
  it('at most one moment in any seven days, whichever was answered', () => {
    const facts = { base: base(), today: today(31) }
    for (const k of ['share-merged-100', 'share-month-end', 'share-record', 'share-week'] as const) {
      const marks: Marks = { [k]: wed - MOMENT_SPACING_MS + 60_000 }
      expect(spaced(wed, marks)).toBe(false)
      expect(findMoment(wed, facts, marks)).toBeNull()
      expect(findMoment(wed, facts, { [k]: wed - MOMENT_SPACING_MS })?.kind).toBe('record-day')
    }
  })
  it('a record day and a month\'s end come before a round count', () => {
    const eve = new Date(2026, 10, 30, 19, 0).getTime()
    const both = { base: base({ day: localDay(eve), mergedBefore: 100 }), today: today(31), month: { prs_merged: 48 } }
    expect(findMoment(eve, both, {})?.kind).toBe('record-day')
    expect(findMoment(eve, { ...both, today: today(3) }, {})?.kind).toBe('month-end')
    expect(findMoment(eve, { ...both, today: today(3), month: undefined }, {})?.kind).toBe('merged')
  })
})
