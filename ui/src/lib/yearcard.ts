/**
 * The year card, "My year with agents" (issue #1178): the Week card's look,
 * for one calendar year, read from GET /v1/week?period=2026.
 *
 * The same counting rules as the Week card, because it is the same answer:
 * hand-run sessions only (scheduled runs left out), GitHub's pull requests
 * where the daemon holds them. What the card adds is read from the answer's
 * own days: the twelve months, the busiest day and the days with sessions.
 * Per-day figures exist for pull requests *opened*, not merged, so the months
 * and the busiest day count opened ones and say so.
 *
 * Never on this card: money, repositories, paths, session names. The endpoint
 * sends no names, and nothing here prints a cost.
 *
 * When: the share sheet offers the year from 15 December 2026 to the end of
 * January 2027, and the app offers it once, as a share moment
 * (lib/shareprompt.ts). Nothing leaves the computer unless the user posts it.
 */
import type { Week } from '@/lib/api'
import { agentName } from '@/components/Characters'
import { crew, parseDay, type CrewMember } from '@/lib/week'

/** The year the card is about, and the period GET /v1/week is asked for. */
export const YEAR = 2026
export const YEAR_PERIOD = '2026' as const

/** From this moment, local time, the year card is in the share sheet and may be offered… */
export const YEAR_FROM = new Date(YEAR, 11, 15).getTime()
/** …until this one: the end of January, when a year in review is still news. */
export const YEAR_UNTIL = new Date(YEAR + 1, 1, 1).getTime()

/** Whether the share sheet shows the year, and the moment may offer it. */
export function yearCardOpen(now: number): boolean {
  return now >= YEAR_FROM && now < YEAR_UNTIL
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const whole = new Intl.NumberFormat('en-US')
const n = (v: number) => whole.format(v)

/** "1 Jan", "31 Dec". */
function dayMonth(day: string): string {
  const d = parseDay(day)
  return `${d.getDate()} ${MONTHS[d.getMonth()]}`
}

/** "1 Jan to 15 Dec 2026": the days the answer covers, as read. */
export function yearRange(w: Pick<Week, 'start' | 'end'>): string {
  return `${dayMonth(w.start)} to ${dayMonth(w.end)} ${parseDay(w.end).getFullYear()}`
}

/** "One machine · hand-run sessions · 1 Jan to 15 Dec 2026". */
export function yearEyebrow(w: Pick<Week, 'start' | 'end'>): string {
  return `One machine · hand-run sessions · ${yearRange(w)}`
}

/** The twelve bars: pull requests opened per month, or days with sessions when none was opened. */
export interface MonthBars {
  label: string
  values: number[]
  ticks: string[]
}

export function monthBars(w: Pick<Week, 'days' | 'prs_opened'>): MonthBars {
  const prs = w.prs_opened > 0
  const values = MONTHS.map(() => 0)
  for (const d of w.days) {
    const m = Number(d.day.slice(5, 7)) - 1
    if (m < 0 || m > 11) continue
    values[m]! += prs ? d.prs_opened : d.active ? 1 : 0
  }
  return { label: prs ? 'PRs opened per month' : 'Days with sessions per month', values, ticks: MONTHS.map((m) => m.charAt(0)) }
}

/** The day with the most pull requests opened, and how many; none when no day opened one. */
export function busiestDay(w: Pick<Week, 'days'>): { day: string; label: string; count: number } | undefined {
  let best: Week['days'][number] | undefined
  for (const d of w.days) if (d.prs_opened > 0 && (!best || d.prs_opened > best.prs_opened)) best = d
  if (!best) return undefined
  const d = parseDay(best.day)
  return { day: best.day, label: `${MONTHS[d.getMonth()]} ${d.getDate()}`, count: best.prs_opened }
}

/** The agents used, as the Week card draws them: a character and a name, nothing else. */
export function yearCrew(w: Week): Pick<CrewMember, 'who' | 'name'>[] {
  return crew(w).map((m) => ({ who: m.who, name: m.name }))
}

/** The two big figures: pull requests merged and sessions, zeros included — a year has both. */
export function yearHeroes(w: Pick<Week, 'prs_merged' | 'sessions'>): { figure: string; label: string }[] {
  return [
    { figure: n(w.prs_merged), label: w.prs_merged === 1 ? 'PR merged' : 'PRs merged' },
    { figure: n(w.sessions), label: w.sessions === 1 ? 'session' : 'sessions' },
  ]
}

/** The honesty line: where the figures come from. No price caveat: the card shows no money. */
export function yearFootNote(w: Pick<Week, 'prs_merged' | 'prs_opened' | 'prs_source'>): string {
  const parts = ['measured locally']
  if (w.prs_merged > 0 || w.prs_opened > 0) {
    parts.push(w.prs_source === 'github' ? 'PRs from GitHub'
      : w.prs_source === 'both' ? 'PRs: GitHub + agents'
      : 'PRs = merges the agents ran')
  }
  parts.push('hand-run sessions')
  return parts.join(' · ')
}

/** The words that go with the card: counts only, as the Week card's post. */
export function yearPostText(w: Week): string {
  const [merged, sessions] = yearHeroes(w)
  const names = [...new Set(w.agents.filter((a) => !a.subagent).map((a) => agentName(a.agent)))]
  const who = names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : names[0]
  const lines = [
    `My year with agents: ${merged!.figure} ${merged!.label} and ${sessions!.figure} ${sessions!.label} in ${YEAR}${w.active_days > 1 ? `, over ${n(w.active_days)} days` : ''}.`,
  ]
  return `${lines.join('\n')}\n\n${who ? `${who}, tracked` : 'Tracked'} on my own machine with Caprock — free and open source.`
}
