/**
 * When the app offers the share card: at a moment of pride, not on a weekday.
 *
 * The share button itself is always there — someone who wants to post their
 * figures should never have to wait for permission. This is the extra offer,
 * for the moments a person might not notice they have something worth showing.
 * A weekly offer (Sunday evening, "Your week is done") ran from October 2026
 * and was replaced by these three (issue #1178): in 60 days it led to three
 * cards opened and no visit back.
 *
 * - **A record day**: today the most pull requests opened on any day so far.
 * - **A round count merged**: the 100th, then the 500th, then the 1,000th.
 * - **A month's end**: its last day, from 18:00 local, if it merged one.
 * - **The year card** (lib/yearcard.ts): once, from 15 December 2026 to the
 *   end of January 2027, to an install with at least a week of days with
 *   sessions in 2026.
 *
 * Each moment is offered once (a mark per moment in lib/prompts.ts), and at
 * most one moment is offered in any seven days. Every figure is the share
 * card's own (GET /v1/week): hand-run sessions, GitHub's pull requests.
 * Nothing here sends anything anywhere (rule 4).
 */
import type { Week } from '@/lib/api'
import type { SharePeriod } from '@/components/ShareCard'
import type { PromptKind } from '@/lib/prompts'
import { YEAR, YEAR_PERIOD, yearCardOpen } from '@/lib/yearcard'
import { dateWords } from './dateformat'

const DAY_MS = 24 * 60 * 60 * 1000

/** "2026-10-09" in local time: the daemon's day key. */
export function localDay(ms: number): string {
  const d = new Date(ms)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** At most one moment offered in any seven days, whichever it was. */
export const MOMENT_SPACING_MS = 7 * DAY_MS

/**
 * A record day needs this many pull requests opened today. Without a floor,
 * the second day anyone uses Caprock with one pull request is "a record".
 */
export const RECORD_MIN_PRS = 5

/** …and this many earlier days with sessions, so there is a record to beat. */
export const RECORD_MIN_DAYS = 7

/** The round counts of merged pull requests worth a card. */
export const MERGED_STEPS = [100, 500, 1000] as const

/**
 * A round count is news while the total is within a quarter of it: past
 * that (125 for the 100th), the moment has gone, and an install that already
 * holds 340 merged pull requests is not told about its 100th.
 */
export const MERGED_FRESH = 0.25

/** The hour, local time, on the month's last day from which its card is offered. */
export const MONTH_END_HOUR = 18

/** The marks, one per moment (lib/prompts.ts keeps them on the daemon). */
export const RECORD_MARK = 'share-record' satisfies PromptKind
export const MONTH_END_MARK = 'share-month-end' satisfies PromptKind
export const YEAR_MARK = 'share-year-2026' satisfies PromptKind
export type MergedMark = `share-merged-${(typeof MERGED_STEPS)[number]}`
export const mergedMark = (step: (typeof MERGED_STEPS)[number]): MergedMark => `share-merged-${step}`

/**
 * Every mark that counts toward the seven-day spacing: the moments' and
 * the retired weekly offer's (`share-week`), so an answer given to the old
 * toast also holds for a week.
 */
export const SPACING_MARKS: PromptKind[] = [RECORD_MARK, MONTH_END_MARK, YEAR_MARK, ...MERGED_STEPS.map(mergedMark), 'share-week']

export type Marks = Partial<Record<PromptKind, number>>

export interface Moment {
  kind: 'record-day' | 'merged' | 'month-end' | 'year'
  /** The mark answering it sets. */
  mark: PromptKind
  /** The strip's title. */
  title: string
  /** The miniature card's big number and its short label. */
  figure: number
  label: string
  /** The period the share sheet opens on. */
  period: SharePeriod
}

/**
 * What the record day and the round counts need from history, read once a
 * local day from the all-time Week (the share card's `all`): the best day
 * before today, how many earlier days had sessions, and how many pull
 * requests were merged before today.
 */
export interface Baseline {
  /** The local day it was taken on; a baseline from another day is not used. */
  day: string
  bestBefore: number
  activeBefore: number
  mergedBefore: number
  /** Days with sessions in the year card's year, today included (absent in a baseline kept by an older version). */
  yearActive?: number
}

/**
 * The baseline from the all-time Week and today's, read together on `day`.
 * Today's merges are taken out of the all-time count so that adding today's
 * current count back later gives the running total without reading all of
 * history again.
 */
export function baselineOf(all: Pick<Week, 'days' | 'prs_merged'>, today: Pick<Week, 'prs_merged'>, day: string): Baseline {
  let bestBefore = 0
  let activeBefore = 0
  let yearActive = 0
  const year = `${YEAR}-`
  for (const d of all.days ?? []) {
    if (d.active && d.day.startsWith(year)) yearActive++
    if (d.day >= day) continue
    if (d.prs_opened > bestBefore) bestBefore = d.prs_opened
    if (d.active) activeBefore++
  }
  return { day, bestBefore, activeBefore, mergedBefore: Math.max(0, (all.prs_merged ?? 0) - (today.prs_merged ?? 0)), yearActive }
}

const fmt = (n: number) => n.toLocaleString('en-US')
const prs = (n: number) => (n === 1 ? 'pull request' : 'pull requests')

/** 100 → "100th", 1000 → "1,000th". */
function ordinal(n: number): string {
  const tens = n % 100
  const suffix = tens >= 11 && tens <= 13 ? 'th' : ['th', 'st', 'nd', 'rd'][n % 10] ?? 'th'
  return `${fmt(n)}${suffix}`
}

/** Today beats every earlier day, by the floor's rules. */
export function recordDay(now: number, base: Baseline | undefined, openedToday: number | undefined): Moment | null {
  if (!base || base.day !== localDay(now) || openedToday === undefined) return null
  if (base.activeBefore < RECORD_MIN_DAYS || openedToday < RECORD_MIN_PRS || openedToday <= base.bestBefore) return null
  return {
    kind: 'record-day',
    mark: RECORD_MARK,
    title: `Your best day yet: ${fmt(openedToday)} pull requests opened`,
    figure: openedToday,
    label: 'PRs in a day',
    period: 'today',
  }
}

/** The round count the total has just reached, if it is still fresh. */
export function mergedStep(total: number): (typeof MERGED_STEPS)[number] | undefined {
  const step = [...MERGED_STEPS].reverse().find((s) => total >= s)
  if (step === undefined || total >= step * (1 + MERGED_FRESH)) return undefined
  return step
}

export function mergedMoment(total: number | undefined): Moment | null {
  const step = total === undefined ? undefined : mergedStep(total)
  if (step === undefined) return null
  return {
    kind: 'merged',
    mark: mergedMark(step),
    title: `Your ${ordinal(step)} pull request is merged`,
    figure: step,
    label: 'PRs merged',
    period: 'all',
  }
}

/** The last day of `now`'s month, from MONTH_END_HOUR local. */
export function monthEndDue(now: number): boolean {
  const d = new Date(now)
  const tomorrow = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1)
  return tomorrow.getDate() === 1 && d.getHours() >= MONTH_END_HOUR
}

/**
 * The month's card: on its last evening, with at least one pull request
 * merged. The count is the sheet's *this month* (the `30d` Week), the
 * figure the card it opens will show.
 */
export function monthEnd(now: number, mergedThisMonth: number | undefined): Moment | null {
  if (!monthEndDue(now) || !(mergedThisMonth !== undefined && mergedThisMonth > 0)) return null
  const month = dateWords(new Date(now), 'en-US', { month: 'long' })
  return {
    kind: 'month-end',
    mark: MONTH_END_MARK,
    title: `${month} is done: ${fmt(mergedThisMonth)} ${prs(mergedThisMonth)} merged`,
    figure: mergedThisMonth,
    label: `PRs in ${dateWords(new Date(now), 'en-US', { month: 'short' })}`,
    period: '30d',
  }
}

/**
 * The year card, once: inside its window (lib/yearcard.ts) and to an install
 * with at least RECORD_MIN_DAYS days with sessions in the year, so a card of
 * a year nobody used is never offered. The figure is that count of days.
 */
export function yearMoment(now: number, base: Baseline | undefined): Moment | null {
  if (!yearCardOpen(now) || !base || base.day !== localDay(now)) return null
  const days = base.yearActive
  if (days === undefined || days < RECORD_MIN_DAYS) return null
  return {
    kind: 'year',
    mark: YEAR_MARK,
    title: `Your ${YEAR} with agents, on one card`,
    figure: days,
    label: `days with sessions in ${YEAR}`,
    period: YEAR_PERIOD,
  }
}

/** Whether this moment was already offered and answered, either way. */
export function answered(m: Moment, now: number, marks: Marks): boolean {
  const at = marks[m.mark]
  if (!at) return false
  // A record day and a month's end come round again: each day and each month
  // is its own moment. A round count and the year card are answered for good.
  if (m.kind === 'record-day') return localDay(at) === localDay(now)
  if (m.kind === 'month-end') {
    const a = new Date(at)
    const n = new Date(now)
    return a.getFullYear() === n.getFullYear() && a.getMonth() === n.getMonth()
  }
  return true
}

/** Whether seven days passed since any moment (or the old weekly offer) was answered. */
export function spaced(now: number, marks: Marks): boolean {
  const last = Math.max(0, ...SPACING_MARKS.map((k) => marks[k] ?? 0))
  return !last || now - last >= MOMENT_SPACING_MS
}

/** What the strip knows, each part read separately (components/Nudges.tsx). */
export interface MomentFacts {
  base?: Baseline
  /** GET /v1/week?period=today. */
  today?: Pick<Week, 'prs_opened' | 'prs_merged'>
  /** GET /v1/week?period=30d, read only on a month's last evening. */
  month?: Pick<Week, 'prs_merged'>
}

/**
 * The moment to offer now, if any. A record day and a month's end come first,
 * since each lasts only this evening; then the year card, whose window ends
 * on 31 January; a round count stays news for a while.
 */
export function findMoment(now: number, facts: MomentFacts, marks: Marks): Moment | null {
  if (!spaced(now, marks)) return null
  const total = facts.base && facts.base.day === localDay(now) && facts.today
    ? facts.base.mergedBefore + facts.today.prs_merged
    : undefined
  const candidates = [
    recordDay(now, facts.base, facts.today?.prs_opened),
    monthEnd(now, facts.month?.prs_merged),
    yearMoment(now, facts.base),
    mergedMoment(total),
  ]
  return candidates.find((m): m is Moment => !!m && !answered(m, now, marks)) ?? null
}
