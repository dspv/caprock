/**
 * What the desktop app's menu bar or tray and badge show (WP-10, F08, F10):
 * the plan windows, today's spend and the sessions waiting on your approval.
 *
 * Built here rather than in the shell so every figure is formatted by the
 * code the dashboard uses, and so it moves with the same live frame: the
 * summary is asked again on each live tick, exactly as Now asks it.
 */
import { useEffect, useState } from 'react'
import { api, type RateLimits, type RateWindow, type Summary } from './api'
import { isTauri } from './appmode'
import { fmtUSD } from './format'
import { useLiveConn, type ConnState } from './live'
import { resetClock } from './limitclock'
import { shell, type TrayView } from './shell'
import type { InboxItem } from './sidebar'
import { useApi } from './useApi'
import { needWord } from './needs'
import { readWindow } from '@/components/PlanLimits'

export interface TrayInput {
  summary?: Summary
  inbox: InboxItem[]
  /** Turns that ended asking nothing: a submenu, never the badge. */
  done?: InboxItem[]
  conn: ConnState
  now: number
  /** Settings: the menu bar panel shows itself when an agent needs you (peek). */
  peek?: boolean
  /** The session the window's front tab shows: never peeked while the window is in front. */
  shown?: string
}

/** "Claude 5h  42% · resets 15:20", the dashboard's figure and clock. */
function windowLine(agent: string, label: string, w: RateWindow, now: number): string {
  const { pct, resetsAt } = readWindow(w, now)
  const clock = resetsAt ? resetClock(w.resets_at * 1000, now) : null
  return `${agent} ${label}  ${pct}%${clock ? ` · resets ${clock}` : ''}`
}

function limitLines(agent: string, limits: RateLimits | undefined, now: number): string[] {
  const out: string[] = []
  if (limits?.five_hour) out.push(windowLine(agent, '5h', limits.five_hour, now))
  if (limits?.seven_day) out.push(windowLine(agent, '7d', limits.seven_day, now))
  return out
}

/** A plan window this full is named in the menu bar; below it the bar stays quiet. */
export const LIMIT_WARN_PCT = 80

/**
 * The sessions the badge and the menu bar count: everything in the sidebar's
 * inbox — a permission prompt pending, or the agent finished and it is your
 * turn — the same "Needs you" the popover lists. Only prompts used to count,
 * so a session done and waiting left the dock bare (owner, 2026-10-07).
 */
export function waitingOnYou(inbox: InboxItem[]): InboxItem[] {
  // A turn that ended more than half a day ago is not news (InboxItem.stale).
  return inbox.filter((i) => !i.stale)
}

/** A row's label: "project · title", and why it waits ("permission", "question?"). */
function rowLabel(i: InboxItem): string {
  const label = i.projectName ? `${i.projectName} · ${i.title}` : i.title
  const why = i.reason === 'permission' ? (i.need?.reason === 'plan' ? 'plan' : i.need?.reason === 'question' ? 'question' : 'permission') : needWord(i.need)
  return why && why !== 'done' ? `${label} · ${why}` : label
}

/**
 * Whether a waiting session may show the menu bar panel by itself (the peek,
 * macOS, app/src-tauri/src/peek.rs): one Caprock started (rule 7), blocked on
 * a dialog — a permission, a question, a plan to approve. A turn that ended
 * on what reads like a question, or an error, is listed but never peeks.
 */
export function mayPeek(i: InboxItem): boolean {
  if (i.stale || !i.session.owned) return false
  if (i.reason === 'permission') return true
  const r = i.need?.reason
  return r === 'permission' || r === 'question' || r === 'plan'
}

/** Settings → Devices → Desktop notifications: the peek switch, this app only, off unless turned on. */
export const PEEK_KEY = 'caprock.trayPeek'
const PEEK_EVENT = 'caprock:tray-peek-pref'

export function loadPeek(): boolean {
  try {
    return localStorage.getItem(PEEK_KEY) === 'on'
  } catch {
    return false
  }
}

export function savePeek(on: boolean): void {
  try {
    if (on) localStorage.setItem(PEEK_KEY, 'on')
    else localStorage.removeItem(PEEK_KEY)
  } catch { /* private window: for this page only */ }
  window.dispatchEvent(new Event(PEEK_EVENT))
}

export function usePeek(): [boolean, (on: boolean) => void] {
  const [on, setOn] = useState(loadPeek)
  useEffect(() => {
    const read = () => setOn(loadPeek())
    const onStorage = (e: StorageEvent) => { if (e.key === PEEK_KEY) read() }
    window.addEventListener(PEEK_EVENT, read)
    window.addEventListener('storage', onStorage)
    return () => {
      window.removeEventListener(PEEK_EVENT, read)
      window.removeEventListener('storage', onStorage)
    }
  }, [])
  return [on, savePeek]
}

export function buildTrayView({ summary, inbox, done = [], conn, now, peek = false, shown }: TrayInput): TrayView {
  const waiting = waitingOnYou(inbox)
  const lines = [
    ...limitLines('Claude', summary?.rate_limits, now),
    ...limitLines('Codex', summary?.codex_rate_limits, now),
  ]
  if (summary) lines.push(`Today  ${fmtUSD(summary.cost_usd)}`)
  else lines.push('Loading…')
  if (conn !== 'open') lines.push('Daemon unreachable — reconnecting')

  // Beside the icon: how many need you, in words, and a plan window only
  // when it is close to full, named — a bare "10%" read as nothing and a bare
  // "2" no better (owner, 2026-10-07). The Dock badge stays a bare number:
  // that is what a badge is.
  const near = [
    ['5h', summary?.rate_limits?.five_hour],
    ['7d', summary?.rate_limits?.seven_day],
  ] as const
  const warn = near
    .map(([label, w]) => (w ? { label, pct: readWindow(w, now).pct } : null))
    .filter((x): x is { label: '5h' | '7d'; pct: number } => !!x && x.pct >= LIMIT_WARN_PCT)
    .sort((a, b) => b.pct - a.pct)[0]
  const title = [
    waiting.length ? `${waiting.length} waiting` : '',
    warn ? `${warn.label} ${warn.pct}%` : '',
  ].filter(Boolean).join(' · ')
  const tooltip = ['Caprock', waiting.length ? `${waiting.length} need you` : '', summary ? `today ${fmtUSD(summary.cost_usd)}` : '']
    .filter(Boolean)
    .join(' · ')
  const view: TrayView = {
    title,
    tooltip,
    lines,
    waiting: waiting.map((i) => (peek && mayPeek(i)
      ? { id: i.session.session_id, label: rowLabel(i), peek: true }
      : { id: i.session.session_id, label: rowLabel(i) })),
    done: done.map((i) => ({ id: i.session.session_id, label: rowLabel(i) })),
  }
  if (peek && shown) view.shown = shown
  return view
}

/** Keeps the shell's tray and badge in step with the workspace. Does nothing outside the app. */
export function useShellTray(inbox: InboxItem[], done: InboxItem[] = [], shown?: string): void {
  const inApp = isTauri()
  const conn = useLiveConn()
  const [peek] = usePeek()
  // The same question Now asks, on the same live tick: spend and limits move
  // with events, which the tick follows. The interval is only a backstop, so
  // a slow one (WP-16: every poll re-renders the workspace), and slower still
  // with the window hidden, where the menu bar must stay current.
  const summary = useApi(() => (inApp ? api.summary('today') : Promise.resolve(undefined)), [inApp], { intervalMs: 30_000, hiddenIntervalMs: 60_000, keepUnchanged: true })
  const view = buildTrayView({ summary: summary.data, inbox, done, conn, now: Date.now(), peek, shown })
  const key = JSON.stringify(view)
  const count = view.waiting.length
  useEffect(() => {
    if (!inApp) return
    shell.setTray(JSON.parse(key) as TrayView).catch(() => { /* an older shell: no tray */ })
  }, [inApp, key])
  useEffect(() => {
    if (!inApp) return
    shell.setBadge(count).catch(() => { /* an older shell: no badge */ })
  }, [inApp, count])
}
