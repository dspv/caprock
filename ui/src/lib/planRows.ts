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
 * reading has reopened: it shows as *Full*, *since 04:24*, over a full bar
 * (owner, 2026-12-11: "—" over a dashed line read as data gone); its tooltip
 * says the figure refreshes with the next session on it.
 *
 * The first is drawn with its plan and a big percent of what is left, the
 * rest as small tiles (owner, 2026-12-02, mockup B+C;
 * components/PlanLimitRows.tsx). The rows
 * pick nothing themselves (ADR-048): another Claude Code sign-in's tile
 * is a move of the conversation to it the user confirms
 * (lib/accountSwitch.ts offersContinue). Pure, over `GET /v1/subscriptions` (its `sessions_7d` is the seven-day
 * count) and, before that answers or on a daemon without it, the windows the
 * inspector already reads for the session in front.
 */
import type { RateLimits, Subscription, SubscriptionWindow } from './api'
import { resetClock } from './limitclock'
import { leftPct, reopened, signIns } from './subscriptions'
import { dateWords } from './dateformat'

/** Calm, amber at 40% left or less, red under 15%: Plan limits' thresholds
 * when there is no pace to judge by (windowTone). */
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
  /** Percent left before rounding (lib/planRows freeReset); absent when reopened. */
  exact?: number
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
  /**
   * No 5-hour line: the sign-in's plan has no five-hour limit (Ultra) and
   * none is reported. Set by `withoutFiveHour`; a reported figure always shows.
   */
  fiveHidden?: boolean
}

/**
 * Marks the rows whose plan has no five-hour limit (`weekOnly`: an Ultra
 * sign-in, owner 2026-12-02) and that report no 5-hour window, so the block
 * draws no *5-hour · no reading yet* for a limit that does not exist. A row
 * that does report one keeps it: measured data wins over the plan's name.
 */
export function withoutFiveHour(rows: readonly PlanRow[], weekOnly: (r: PlanRow) => boolean): PlanRow[] {
  return rows.map((r) => (!r.five && weekOnly(r) ? { ...r, fiveHidden: true } : r))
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
  const exact = Math.max(0, Math.min(100, 100 - w.used_percentage))
  return { window: w.window, resetsAt: w.resets_at, reopened: false, left, exact, tone: leftTone(left) }
}

/** Where a Claude account's free usage reset is redeemed, when Anthropic offers one. */
export const FREE_RESET_URL = 'https://claude.ai/settings/usage'

/**
 * Whether a row offers *Check for a free reset* (owner, 2026-12-12): a Claude
 * sign-in (never Codex; an API-key provider has no row) with strictly less
 * than 5% left of its 5-hour or weekly window, before rounding. Anthropic
 * sometimes gives an account a free reset, redeemed only on claude.ai; Caprock
 * cannot know whether one is on offer, so the line only points there.
 */
export function freeReset(r: PlanRow): boolean {
  if (r.agent !== 'claude') return false
  return [r.five, r.week].some((w) => !!w && !w.reopened && w.exact !== undefined && w.exact < 5)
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

/** Each window's length, in seconds: what its time tick is a share of. */
export const WINDOW_SECONDS: Record<RowWindow['window'], number> = { five_hour: 5 * 3600, seven_day: 7 * 86400 }

/**
 * The share of the window's TIME still to run, 0–100: (reset − now) / the
 * window's length, from the reset time the reading carries. Drawn as a tick
 * over the bar of what is left (owner, 2026-12-02, mockup B+C). A measured
 * fact, not a forecast: nothing says when the limit runs out. Absent when the
 * reset is not known or has passed (a reopened window has no reading).
 */
export function timeLeftPct(w: RowWindow | undefined, nowSec: number): number | undefined {
  if (!w || w.reopened || !w.resetsAt) return undefined
  const len = WINDOW_SECONDS[w.window]
  if (!len) return undefined
  return Math.max(0, Math.min(100, ((w.resetsAt - nowSec) / len) * 100))
}

/**
 * Ahead: no more of the limit is gone than of the window's time. Behind:
 * more of the time is left than of the limit, so at the pace so far it runs
 * out before the reset. Compared on the whole percents shown. Absent without
 * a figure or a reset time: then there is no line.
 */
export type Pace = 'ahead' | 'behind'

export function pace(w: RowWindow | undefined, nowSec: number): Pace | undefined {
  const t = timeLeftPct(w, nowSec)
  if (t === undefined || w?.left === undefined) return undefined
  return Math.round(t) > w.left ? 'behind' : 'ahead'
}

/**
 * Nothing left of a current window: 100% used, or 0% left once rounded
 * (leftPct). It has run out already, so it gets no forecast (paceLine).
 */
export function usedUp(w: RowWindow | undefined): boolean {
  return !!w && !w.reopened && w.left !== undefined && w.left <= 0
}

/** What the window is called in the pace line: "the week", "the 5 hours". */
const SPAN: Record<RowWindow['window'], string> = { five_hour: 'the 5 hours', seven_day: 'the week' }
/** The big figure's caption: "of the weekly limit left". */
const LIMIT: Record<RowWindow['window'], string> = { five_hour: '5-hour limit', seven_day: 'weekly limit' }
/** A window's short name on its line: "5-hour", "Week". */
export const WINDOW_NAME: Record<RowWindow['window'], string> = { five_hour: '5-hour', seven_day: 'Week' }

/**
 * "5h left" / "week left": the words after a bare percent. A tile shows the
 * tighter window, so when the 5-hour one reopens the figure moves to the
 * weekly one; unnamed, 2% left turned into 11% left with no visible reason
 * (owner, 2026-12-06).
 */
export function leftWords(w: Pick<RowWindow, 'window'>): string {
  return `${w.window === 'five_hour' ? '5h' : 'week'} left`
}

/** "of the weekly limit left": what the big percent is. */
export function leftCaption(w: RowWindow): string {
  return `of the ${LIMIT[w.window]} left`
}

/**
 * The pace line, as short as it can be (owner, 2026-12-03, translated: "I want
 * to know how much is in reserve, so I can do a bit more; make it super
 * short"). Ahead: "~20% to spare", the share of the limit still unused at the
 * reset if it goes on as fast as so far. Behind: "Runs out Sat ~13:00", when
 * it is used up at that pace. A labelled estimate: the measured figures stay
 * in paceTitle. "" without a pace.
 *
 * A window already used up has no forecast: "Runs out ~01:00" beside *0% week
 * left* said it would run out when it already had (owner, 2026-12-09,
 * translated: "for this case there should be something else, like 'ran
 * out'"). It says "Back Fri 02:00", its reset, or "Used up" when the reset
 * is not known: "Used up · back tomorrow 02:00" was cut off in a small tile
 * (owner, 2026-12-10, translated: "shorten this phrase, really short"); the
 * 0% beside it and the red already say it is used up. A forecast that lands in the past says nothing.
 */
export function paceLine(w: RowWindow | undefined, nowSec: number): string {
  if (usedUp(w)) {
    const at = resetText(w, nowSec * 1000)
    return at ? `Back ${at}` : 'Used up'
  }
  const p = pace(w, nowSec)
  if (!p || !w) return ''
  const len = WINDOW_SECONDS[w.window]
  const elapsed = len - (timeLeftPct(w, nowSec)! / 100) * len
  const used = 100 - w.left!
  if (p === 'ahead') {
    const spare = elapsed > 0 ? Math.round(100 - (used * len) / elapsed) : w.left!
    return spare < 3 ? 'Just enough until the reset' : `~${Math.min(spare, w.left!)}% to spare`
  }
  if (elapsed <= 0 || used <= 0) return 'Runs out before the reset'
  // At the pace so far the rest lasts left/used of the time gone. Rounded to
  // the hour for a week, to five minutes for the 5 hours: it is an estimate.
  const step = w.window === 'seven_day' ? 3600 : 300
  const out = Math.round((nowSec + (w.left! * elapsed) / used) / step) * step
  if (out <= nowSec) return ''
  const time = dateWords(new Date(out * 1000), [], { hour: '2-digit', minute: '2-digit' })
  return `Runs out ${resetClock(out * 1000, nowSec * 1000).replace(time, `~${time}`)}`
}

/** "58% used, 42% of the week gone, at this pace": the measured figures
 * behind the pace line, for its tooltip; "" without a pace. Used up: "100%
 * used, resets 01:00", no pace. */
export function paceTitle(w: RowWindow | undefined, nowSec: number): string {
  if (usedUp(w)) {
    const at = resetText(w, nowSec * 1000)
    return `${usedWords(w!)}${at ? `, resets ${at}` : ''}`
  }
  if (!pace(w, nowSec) || !w) return ''
  return `${100 - w.left!}% used, ${100 - Math.round(timeLeftPct(w, nowSec)!)}% of ${SPAN[w.window]} gone, at this pace`
}

/**
 * The tone of a window's figure, bar and segments. Colour means only that the
 * limit runs out before its reset at the pace so far (owner, 2026-12-03,
 * translated: "colour yellow and red only if the limits are not enough; if
 * they are enough we don't colour"): amber then, red when under 15% is left
 * too. Enough until the reset is calm, however little is left. Without a
 * pace (no reset time known) the thresholds of what is left decide. A window
 * used up is red, whatever the pace.
 */
export function windowTone(w: RowWindow, nowSec: number): LeftTone {
  if (usedUp(w)) return 'danger'
  const p = pace(w, nowSec)
  if (!p) return w.tone ?? 'calm'
  if (p === 'ahead') return 'calm'
  return (w.left ?? 0) < 15 ? 'danger' : 'warn'
}

/** "47% used", for the tooltip of a figure or bar that says what is left. */
export function usedWords(w: RowWindow): string {
  return w.left === undefined ? '' : `${100 - w.left}% used`
}

/**
 * How full each of the ten segments is, 0 to 1: one whole segment per 10%
 * left and the next filled to its exact share, so 36% left is three whole and
 * 0.6 of the fourth rather than four whole (#1262). While anything is left the
 * first segment shows at least a tenth, never an empty row.
 */
export function segmentFills(left: number): number[] {
  const l = Math.max(0, Math.min(100, left))
  return Array.from({ length: 10 }, (_, i) => {
    const f = Math.max(0, Math.min(1, (l - i * 10) / 10))
    return i === 0 && l > 0 ? Math.max(0.1, f) : f
  })
}

/**
 * What a window with no figure says: "Full" once its reset passed since the
 * last reading, else "no reading yet". A reset window is full again; drawn
 * as "—" over a dashed line it read as data gone (owner, 2026-12-11).
 */
export function noReading(w: RowWindow | undefined): string {
  return w?.reopened ? 'Full' : 'no reading yet'
}

/** "since 04:24": the reset a full window came from; "" when not full or not known. */
export function fullSince(w: RowWindow | undefined, now: number): string {
  return w?.reopened && w.resetsAt ? `since ${resetClock(w.resetsAt * 1000, now)}` : ''
}

/** A full window's tooltip: why it is full, and that the figure comes back with a session. */
export function fullTitle(w: RowWindow | undefined, now: number): string {
  const at = resetText(w, now)
  return `Reset${at ? ` ${at}` : ''} since its last reading, so it is full. The figure refreshes with the next session on it`
}

/** The reset clock of a window, "" when not known. */
export function resetText(w: RowWindow | undefined, now: number): string {
  return w?.resetsAt ? resetClock(w.resetsAt * 1000, now) : ''
}

/** "5-hour 62% left, 38% used, resets 13:40", "weekly full since 11:40", "5-hour not reported". */
export function windowWords(name: string, w: RowWindow | undefined, now: number): string {
  if (!w) return `${name} not reported`
  const at = resetText(w, now)
  if (w.reopened) return `${name} full${at ? ` since ${at}` : ''}, refreshes with the next session on it`
  return `${name} ${w.left}% left, ${usedWords(w)}${at ? `, resets ${at}` : ''}`
}

/**
 * The row's tooltip, in full words, a line each: the sign-in's account,
 * each window's percent left, used and its reset, the week's sessions.
 */
export function rowTitle(r: PlanRow, now: number): string {
  return [
    r.account ?? '',
    r.fiveHidden ? '' : windowWords('5-hour', r.five, now),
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

/** The gap between the battery's segments, in CSS px (drawn as the nearest whole number of device pixels). */
export const SEGMENT_GAP = 3

/** One battery segment: its left edge and width in CSS px, from the bar's own left edge. */
export interface SegmentBox {
  left: number
  width: number
}

/**
 * The battery's `n` segments laid out in device pixels, for a bar whose left
 * edge is `x` CSS px from the viewport's and which is `width` CSS px wide, at
 * `dpr` device pixels per CSS pixel (`deviceScale`: on a 2x screen at the
 * desktop app's 110%, 2.2). Every edge lands on a whole device
 * pixel, every gap is the same whole number of device pixels (`gap` CSS px,
 * rounded, at least one) and every segment the same width; the few device
 * pixels left over sit after the last segment. Whole CSS pixels were not
 * enough (owner, 2026-12-15, issue #1411): at 2.2 device pixels per CSS pixel,
 * or with the bar starting between two device pixels, each edge rounded its
 * own way and the gaps came out 6 and 7 device pixels side by side. Empty when
 * the bar is not measured yet or too narrow for a pixel per segment.
 */
export function batterySegments(x: number, width: number, dpr: number, n: number, gap = SEGMENT_GAP): SegmentBox[] {
  if (!(width > 0) || !Number.isFinite(x) || !(n > 0)) return []
  const r = Number.isFinite(dpr) && dpr > 0 ? dpr : 1
  // A hair of tolerance: a bar measured at 12.000001 starts on pixel 12, not 13.
  const start = Math.ceil(x * r - 0.01)
  const end = Math.floor((x + width) * r + 0.01)
  const g = Math.max(1, Math.round(gap * r))
  const seg = Math.floor((end - start - g * (n - 1)) / n)
  if (seg < 1) return []
  return Array.from({ length: n }, (_, i) => ({ left: (start + i * (seg + g)) / r - x, width: seg / r }))
}

/**
 * Device pixels per CSS pixel: `dpr` (devicePixelRatio), times `zoom` — the
 * desktop app's interface size (lib/uiscale), passed only in a WebKit webview
 * (the Mac and Linux apps) — when `dpr` is a whole number. WebKit's page zoom
 * draws a CSS pixel 2.2 device pixels wide on a 2x screen at 110% while the
 * ratio may still read 2; a ratio that already counts the zoom is not whole
 * (2.2, 1.1), and Chromium's (Windows' WebView2, a browser) always counts it.
 */
export function deviceScale(dpr: number, zoom = 1): number {
  const r = Number.isFinite(dpr) && dpr > 0 ? dpr : 1
  const z = Number.isFinite(zoom) && zoom > 0 ? zoom : 1
  return Math.abs(r - Math.round(r)) < 1e-3 ? r * z : r
}

/** Whether two battery layouts draw the same, so a re-measure that changed nothing renders nothing. */
export function sameSegments(a: readonly SegmentBox[], b: readonly SegmentBox[]): boolean {
  return a.length === b.length && a.every((s, i) => Math.abs(s.left - b[i]!.left) < 1e-4 && Math.abs(s.width - b[i]!.width) < 1e-4)
}
