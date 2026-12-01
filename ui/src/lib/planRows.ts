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
 * The rows pick nothing themselves (ADR-048): another Claude Code sign-in's
 * row offers *Continue here →*, a move of the conversation to it the user
 * confirms (lib/accountSwitch.ts offersContinue). Pure, over `GET /v1/subscriptions` (its `sessions_7d` is the seven-day
 * count) and, before that answers or on a daemon without it, the windows the
 * inspector already reads for the session in front.
 */
import type { RateLimits, Subscription, SubscriptionWindow } from './api'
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
