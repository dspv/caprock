/**
 * Jarvis as one conversation (.ai/04-ui.md § Jarvis, ADR-128): the pure parts
 * of the screen — the day separators, what a button needs, the text Hand to
 * agent sends, and what the reply box does with what was typed. The daemon
 * writes the messages and their words; the screen only draws them and runs
 * each button through the path the app already answers it by.
 */
import type { JarvisAction, JarvisDigest, JarvisItem, JarvisMessage, JarvisSay } from './api'
import { parseCommand, routeCommand, type JarvisRoute } from './jarvis'

/** A message, or the day line before the first message of a day. */
export type ThreadRow = { kind: 'day'; key: string; label: string } | { kind: 'message'; key: string; message: JarvisMessage }

function dayKey(ms: number): string {
  const d = new Date(ms)
  return `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`
}

/** The thread with a day line before each day's first message: Today, Yesterday, else the date. */
export function withDays(messages: readonly JarvisMessage[], now: number, words: { today?: string; yesterday?: string }, locale?: string): ThreadRow[] {
  const out: ThreadRow[] = []
  const today = dayKey(now)
  const yesterday = dayKey(now - 86_400_000)
  let last = ''
  for (const m of messages) {
    const k = dayKey(m.at)
    if (k !== last) {
      last = k
      const label = k === today ? (words.today ?? 'Today') : k === yesterday ? (words.yesterday ?? 'Yesterday')
        : new Date(m.at).toLocaleDateString(locale, { day: 'numeric', month: 'long' })
      out.push({ kind: 'day', key: `day:${k}`, label })
    }
    out.push({ kind: 'message', key: `m:${m.id}`, message: m })
  }
  return out
}

/** A clock time, 24-hour, as the messages carry it. */
export function clock(ms: number): string {
  const d = new Date(ms)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

/** Buttons that act on a session or a task: a device that only watches gets none of them. */
const ACTING: ReadonlySet<JarvisAction['id']> = new Set(['allow', 'deny', 'option', 'reply', 'continue', 'approve', 'reject', 'stop', 'hand_off', 'not_now'])
export function acts(a: JarvisAction): boolean {
  return ACTING.has(a.id)
}

/** What Hand to agent sends for a red default branch. */
export function ciTask(n: JarvisItem): string {
  const what = [n.workflow || 'CI', n.job].filter(Boolean).join(' / ')
  return `Fix the red CI on ${n.branch || 'the default branch'}: ${what}.${n.url ? ` ${n.url}` : ''}`
}

/** What the reply box does with a line: route it to a project, or say it as plain text. */
export type Plan =
  | { kind: 'plain'; say: JarvisSay }
  | { kind: 'hint'; say: JarvisSay }
  | { kind: 'route'; project: string; text: string; route: JarvisRoute }

export function planLine(line: string, names: readonly string[], digest: JarvisDigest | null): Plan {
  const t = line.trim()
  if (!t.startsWith('@')) return { kind: 'plain', say: { text: t } }
  const cmd = parseCommand(t, names)
  if (cmd.kind === 'hint' || !cmd.text.trim()) return { kind: 'hint', say: { text: t, outcome: 'hint' } }
  return { kind: 'route', project: cmd.project, text: cmd.text, route: digest ? routeCommand(digest, cmd.project) : { kind: 'spawn', skipped: 0 } }
}

/** The newest message first that still waits on the person: the count the header shows. */
export function waitingCount(messages: readonly JarvisMessage[]): number {
  return messages.filter((m) => m.kind === 'need' && m.status === 'open').length
}
