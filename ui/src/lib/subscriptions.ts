/**
 * Subscriptions (ADR-048): which sign-in a new Claude Code or Codex session
 * runs on, and what the pickers say about each one's plan windows.
 *
 * The note near a limit is information and a one-click choice for the next
 * session, never a switch: a running session stays on its sign-in, and
 * nothing here ever picks another subscription on its own.
 */
import type { Subscription, SubscriptionWindow } from './api'
import { dateWords } from './dateformat'

/** At or above this share of a window, the picker says so. */
export const NEAR_PCT = 90

export function hasSubscriptions(agent: string): agent is 'claude' | 'codex' {
  return agent === 'claude' || agent === 'codex'
}

/** Whether New agent offers a Subscription choice for the agent: the agents
 *  with sign-ins, and OpenCode, whose list holds its own setup and OpenRouter
 *  while an OpenRouter key is set (ADR-125). */
export function canPickSubscription(agent: string): boolean {
  return hasSubscriptions(agent) || agent === 'opencode'
}

/** The id of Claude Code on DeepSeek: a session in the user's own Claude
 *  Code setup whose model calls go to DeepSeek on the user's DeepSeek key. */
export const DEEPSEEK_ID = 'deepseek'

/** The id of Claude Code on Kimi, DeepSeek's twin (ADR-090). */
export const KIMI_ID = 'kimi'

/** The id of Claude Code on OpenRouter (ADR-124): Claude by default, any
 *  model OpenRouter serves when picked inside the session. */
export const OPENROUTER_ID = 'openrouter'

/** The real sign-ins in a list, without a provider entry such as DeepSeek:
 *  what Settings manages, plans are set for, and the free number counts. */
export function signIns(list: readonly Subscription[]): Subscription[] {
  return list.filter((s) => !s.provider)
}

/** "5-hour" or "weekly". */
export function windowLabel(w: SubscriptionWindow['window']): string {
  return w === 'five_hour' ? '5-hour' : 'weekly'
}

/** The windows still current: one whose reset has passed says nothing about now. */
export function currentWindows(sub: Subscription, nowSec = Date.now() / 1000): SubscriptionWindow[] {
  return sub.windows.filter((w) => !w.resets_at || w.resets_at > nowSec)
}

/** The fullest current window, or undefined when none is known. */
export function fullest(sub: Subscription, nowSec = Date.now() / 1000): SubscriptionWindow | undefined {
  return currentWindows(sub, nowSec).reduce<SubscriptionWindow | undefined>((a, w) => (!a || w.used_percentage > a.used_percentage ? w : a), undefined)
}

export function isNear(sub: Subscription, nowSec = Date.now() / 1000): boolean {
  const f = fullest(sub, nowSec)
  return !!f && f.used_percentage >= NEAR_PCT
}

/**
 * The subscriptions of the same agent that have room, best first: signed in,
 * no current window at the line. Known figures before unknown ones, lowest
 * first; the chosen one is never among them.
 */
export function withRoom(list: readonly Subscription[], chosenId: string, nowSec = Date.now() / 1000): Subscription[] {
  // Another provider is never offered as the way past a plan's line: the
  // note is about the user's sign-ins, and DeepSeek is a different model.
  const rest = signIns(list).filter((s) => s.id !== chosenId && s.signed_in && !isNear(s, nowSec))
  const pct = (s: Subscription) => fullest(s, nowSec)?.used_percentage ?? Infinity
  return [...rest].sort((a, b) => pct(a) - pct(b))
}

/** How much of a window is left, 0–100, from its latest reading. */
export function leftPct(w: SubscriptionWindow): number {
  return Math.max(0, Math.min(100, 100 - Math.round(w.used_percentage)))
}

/** A window whose reset has passed since its latest reading: it has reopened,
 *  and how much is used now is not known until a session reports again. */
export function reopened(w: SubscriptionWindow, nowSec = Date.now() / 1000): boolean {
  return !!w.resets_at && w.resets_at <= nowSec
}

/**
 * What a picker says about a sign-in's room, always as what is LEFT of its
 * tightest current window: "62% of 5-hour left", "not signed in", "no
 * figures yet", or "5-hour reopened 11:40" when every reading predates its
 * reset. Information for the user's own choice; nothing picks by it.
 */
export function leftText(sub: Subscription, nowSec = Date.now() / 1000): string {
  if (sub.provider) return 'your API key'
  if (!sub.signed_in) return 'not signed in'
  const f = fullest(sub, nowSec)
  if (f) return `${leftPct(f)}% of ${windowLabel(f.window)} left`
  const past = sub.windows.find((w) => reopened(w, nowSec))
  if (past) return `${windowLabel(past.window)} reopened ${resetText(past.resets_at, new Date(nowSec * 1000))}`
  return 'no figures yet'
}

/**
 * leftText in the few characters New agent's closed Subscription select keeps
 * beside the name: "41% week", "62% 5h", "not signed in", "no figures",
 * "reopened", "API key". It never shrinks there: the name is cut first
 * (owner, 2026-12-03: "Dspv (default) · 41% of weekly lef" hid the number).
 */
export function leftShort(sub: Subscription, nowSec = Date.now() / 1000): string {
  if (sub.provider) return 'API key'
  if (!sub.signed_in) return 'not signed in'
  const f = fullest(sub, nowSec)
  if (f) return `${leftPct(f)}% ${f.window === 'five_hour' ? '5h' : 'week'}`
  return sub.windows.some((w) => reopened(w, nowSec)) ? 'reopened' : 'no figures'
}

/** HH:MM, or a weekday and HH:MM when the reset is not today. */
export function resetText(resetsAt: number, now = new Date()): string {
  const d = new Date(resetsAt * 1000)
  const hm = dateWords(d, [], { hour: '2-digit', minute: '2-digit' })
  return d.toDateString() === now.toDateString() ? hm : `${dateWords(d, [], { weekday: 'short' })} ${hm}`
}

// Remembered per viewer, per agent and per project: someone who works on a
// client's repository on the client's account picks it once there.
const PREFIX = 'caprock.subscription.'

function key(agent: string, project: string): string {
  return `${PREFIX}${agent}.${project || '-'}`
}

/** The pick remembered for this agent and project, or '' when there is none
 *  and the one made the default applies. "default" is the user's own sign-in,
 *  picked. */
export function rememberedSubscription(agent: string, project: string): string {
  try {
    return localStorage.getItem(key(agent, project)) ?? ''
  } catch {
    return ''
  }
}

export function rememberSubscription(agent: string, project: string, id: string): void {
  try {
    if (!id) localStorage.removeItem(key(agent, project))
    else localStorage.setItem(key(agent, project), id)
  } catch {
    // Not remembering is fine.
  }
}

/** Forget every pick this browser remembered for an agent: Make default is
 *  "new sessions start here", everywhere, until a project picks another. */
export function forgetAgentPicks(agent: string): void {
  try {
    const drop: string[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i)
      if (k && k.startsWith(`${PREFIX}${agent}.`)) drop.push(k)
    }
    drop.forEach((k) => localStorage.removeItem(k))
  } catch {
    // Nothing remembered, nothing to forget.
  }
}

/** The one new sessions of this agent start on when none is picked. */
export function preferredId(list: readonly Subscription[]): string {
  return list.find((s) => s.preferred)?.id ?? 'default'
}

/** What a picker shows: the wanted one while it exists, else the default. */
export function chosenId(list: readonly Subscription[], wanted: string): string {
  return wanted && list.some((s) => s.id === wanted) ? wanted : preferredId(list)
}

/** Forget a removed subscription wherever this browser remembered it. */
export function forgetSubscription(id: string): void {
  try {
    const drop: string[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i)
      if (k && k.startsWith(PREFIX) && localStorage.getItem(k) === id) drop.push(k)
    }
    drop.forEach((k) => localStorage.removeItem(k))
  } catch {
    // Nothing remembered, nothing to forget.
  }
}
