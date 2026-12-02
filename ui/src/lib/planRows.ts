/**
 * The inspector's Plan limits rows (owner, 2026-12-01, translated: "agreed on
 * every point"): one thin row per subscription — the own Claude Code sign-in
 * and each added one, Codex's likewise — that ran at least one session in the
 * last seven days; one left alone for a week is not listed.
 *
 * The first row is the subscription of the session in front, marked; the
 * rest keep a fixed order — Claude Code's before Codex's, each agent's own
 * sign-in first, then the added ones as Settings lists them — and never move
 * by their percentages. Each row says what is LEFT of its tighter window, the
 * one that runs out first. A window whose reset has passed since its last
 * reading has reopened: it says so, never 0% or 100%, because what is used
 * now is not known until a session on it reports again.
 *
 * The first is drawn as a full row with its plan, the rest on one quiet line
 * (owner, 2026-12-02, variant B; components/PlanLimitRows.tsx). The rows
 * pick nothing themselves (ADR-048): another Claude Code sign-in on that
 * line is a move of the conversation to it the user confirms
 * (lib/accountSwitch.ts offersContinue). Pure, over `GET /v1/subscriptions` (its `sessions_7d` is the seven-day
 * count) and, before that answers or on a daemon without it, the windows the
 * inspector already reads for the session in front.
 */
import type { RateLimits, Subscription, SubscriptionWindow } from './api'
import { resetClock } from './limitclock'
import { leftPct, reopened, signIns } from './subscriptions'

/** Calm, amber at 40% left or less, red under 15%: Plan limits' own thresholds. */
export type LeftTone = 'calm' | 'warn' | 'danger'

export function leftTone(left: number): LeftTone {
  return left < 15 ? 'danger' : left <= 40 ? 'warn' : 'calm'
}

export interface RowWindow {
  window: SubscriptionWindow['window']
  /** Unix seconds; 0 when not known. */
  resetsAt: number
  /** Its reset passed since the last reading: no figure for now. */
  reopened: boolean
  /** Percent left, 0–100; absent when reopened. */
  left?: number
  tone?: LeftTone
}

export interface PlanRow {
  /** "claude:default", "codex:work". */
  key: string
  agent: 'claude' | 'codex'
  id: string
  name: string
  /** The sign-in's e-mail or account, for its tooltip. */
  account?: string
  /** The subscription the session in front runs on. */
  current: boolean
  five?: RowWindow
  week?: RowWindow
  /** The current window with the least left (the weekly one on a tie); absent when none is current. */
  tight?: RowWindow
  /** With no current window, the reopened one to name (the latest reset). */
  reopenedWin?: RowWindow
  /** Sessions in the last seven days; absent when not known (the fallback row). */
  sessions7d?: number
}

const AGENTS = ['claude', 'codex'] as const

/** What a row is called: the own sign-in by its agent unless renamed; Codex's say Codex. */
export function rowName(s: Pick<Subscription, 'agent' | 'label' | 'default'>): string {
  const own = s.default && (!s.label || s.label === 'Own sign-in')
  if (s.agent === 'codex') return own ? 'Codex' : `Codex · ${s.label}`
  return own ? 'Claude Code' : s.label
}

function rowWindow(w: SubscriptionWindow | undefined, nowSec: number): RowWindow | undefined {
  if (!w) return undefined
  if (reopened(w, nowSec)) return { window: w.window, resetsAt: w.resets_at, reopened: true }
  const left = leftPct(w)
  return { window: w.window, resetsAt: w.resets_at, reopened: false, left, tone: leftTone(left) }
}

/** The tighter of the current windows: least left, the weekly one on a tie. */
export function tighter(five: RowWindow | undefined, week: RowWindow | undefined): RowWindow | undefined {
  const cur = [five, week].filter((w): w is RowWindow => !!w && !w.reopened && w.left !== undefined)
  return cur.reduce<RowWindow | undefined>((a, w) => (!a || w.left! < a.left! || (w.left === a.left && w.window === 'seven_day') ? w : a), undefined)
}

function toRow(s: Subscription, current: boolean, nowSec: number, sessions7d: number | undefined): PlanRow {
  const five = rowWindow(s.windows.find((w) => w.window === 'five_hour'), nowSec)
  const week = rowWindow(s.windows.find((w) => w.window === 'seven_day'), nowSec)
  const tight = tighter(five, week)
  const reopenedWin = tight ? undefined : [five, week].filter((w): w is RowWindow => !!w?.reopened).sort((a, b) => b.resetsAt - a.resetsAt)[0]
  return {
    key: `${s.agent}:${s.id}`, agent: s.agent as 'claude' | 'codex', id: s.id, name: rowName(s), account: s.account || undefined,
    current, five, week, tight, reopenedWin, sessions7d,
  }
}

/**
 * The narrowest Plan limits section, in px, whose rows keep the tighter
 * window's reset clock beside the percent. One line a row (owner,
 * 2026-12-01, translated: "shorten this a little in height without losing
 * information"): the name, the 5h and week bars, the percent and, with room,
 * the reset muted after it. Narrower — a 280 px inspector leaves the section
 * 248 px — the reset goes first and stays in the tooltip; the percent never
 * does. The widest reset ("tomorrow 01:40 PM") still fits at this width.
 */
export const RESET_ROOM = 350

/** What a row's end says: the figure, and the reset clock when there is room. */
export interface RowEnd {
  /** "62%", "reopened 11:40" or "—". */
  figure: string
  /** The tighter window's reset, muted after the figure; absent when it gave way. */
  reset?: string
}

/**
 * The end of a row at a section `width` (px; 0 or absent: not measured, so
 * all of it). The reset is the tighter window's — the one whose percent is
 * shown — and gives way first.
 */
export function rowEnd(r: PlanRow, now: number, width?: number): RowEnd {
  if (r.tight) {
    const reset = r.tight.resetsAt ? resetClock(r.tight.resetsAt * 1000, now) : ''
    const room = !width || width >= RESET_ROOM
    return { figure: `${r.tight.left}%`, ...(reset && room ? { reset } : {}) }
  }
  if (r.reopenedWin) return { figure: `reopened ${resetClock(r.reopenedWin.resetsAt * 1000, now)}` }
  return { figure: '—' }
}

/** The session's own row as read left to right, plan button aside: "Claude Code 5h wk 62% · 13:40". */
export function rowText(r: PlanRow, now: number, width?: number): string {
  const end = rowEnd(r, now, width)
  return [r.name, '5h', 'wk', end.figure, end.reset ? `· ${end.reset}` : ''].filter(Boolean).join(' ')
}

/** "5-hour 62% left, resets 13:40", "weekly reopened 11:40", "5-hour not reported". */
export function windowWords(name: string, w: RowWindow | undefined, now: number): string {
  if (!w) return `${name} not reported`
  const at = w.resetsAt ? resetClock(w.resetsAt * 1000, now) : ''
  if (w.reopened) return `${name} reopened${at ? ` ${at}` : ''}`
  return `${name} ${w.left}% left${at ? `, resets ${at}` : ''}`
}

/**
 * The row's tooltip, in full words, a line each: the sign-in's account,
 * each window's percent left and its reset, the week's sessions — so the
 * reset a narrow row leaves out is never lost.
 */
export function rowTitle(r: PlanRow, now: number): string {
  return [
    r.account ?? '',
    windowWords('5-hour', r.five, now),
    windowWords('weekly', r.week, now),
    r.sessions7d !== undefined ? `7 days: ${r.sessions7d} ${r.sessions7d === 1 ? 'session' : 'sessions'}` : '',
  ].filter(Boolean).join('\n')
}

/** The session in front: its agent and the subscription it runs on ("" or absent: the own sign-in). */
export interface FrontSession {
  agent?: string
  subscription?: string
}

/**
 * The rows, in order. `all` is the daemon's list (every agent's); `front`
 * the session in front; `fallback` the windows the inspector reads for it,
 * used only while the list is empty — before it answers, or from a daemon
 * that predates it — as that one session's row.
 */
export function planRows(all: readonly Subscription[], front: FrontSession | undefined, nowSec: number, fallback?: RateLimits): PlanRow[] {
  const agent = front ? (front.agent || 'claude') : ''
  const frontAgent = agent === 'claude' || agent === 'codex' ? agent : undefined
  const frontId = front?.subscription || 'default'
  const isFront = (s: Subscription) => !!frontAgent && s.agent === frontAgent && s.id === frontId
  const listed = AGENTS.flatMap((a) => signIns(all.filter((s) => s.agent === a)))
  if (listed.length === 0) {
    if (!frontAgent || !fallback || (!fallback.five_hour && !fallback.seven_day)) return []
    const windows: SubscriptionWindow[] = []
    for (const k of ['five_hour', 'seven_day'] as const) {
      const w = fallback[k]
      if (w) windows.push({ window: k, used_percentage: w.used_percentage, resets_at: w.resets_at, observed_at: w.observed_at ?? 0 })
    }
    const own = { id: frontId, agent: frontAgent, label: '', default: frontId === 'default', windows } as unknown as Subscription
    return [toRow(own, true, nowSec, undefined)]
  }
  const kept = listed.filter((s) => isFront(s) || s.sessions_7d > 0)
  const first = kept.filter(isFront)
  const rest = kept.filter((s) => !isFront(s))
  return [...first.map((s) => toRow(s, true, nowSec, s.sessions_7d)), ...rest.map((s) => toRow(s, false, nowSec, s.sessions_7d))]
}
