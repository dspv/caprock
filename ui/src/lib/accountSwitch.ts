/**
 * Which subscription a session is on, and where it can be carried on from the
 * inspector (owner, 2026-12-01, translated: "variant C, because I want to
 * always see which subscription I'm on").
 *
 * - **The header** names the session's subscription right after its title,
 *   muted: "caprock · Dspv ▾". It is shown by `SubscriptionTag`'s rule — a
 *   session on an added sign-in always, one on the own sign-in once the
 *   agent has more than one. With another sign-in of the same agent to go
 *   to, on the computer itself, it is a button whose menu lists those and
 *   the current one, ticked; without, it is the name alone.
 * - **Plan limits** marks the session's own row *now*, and another Claude
 *   Code sign-in's row offers *Continue here →* in place of its percent on
 *   hover or focus. Never a Codex row: a Claude Code conversation does not
 *   carry on in Codex this way.
 *
 * Both start the relay (ADR-032, components/RelayDialog.tsx): a NEW session
 * on the picked account with a summary of this one, shown and editable
 * before anything is sent. A running session never changes account
 * (ADR-048). Starting a process is the computer's alone, so a paired device
 * gets the name and no menu or action.
 *
 * Pure, over `GET /v1/subscriptions` as `useSubscriptionList` flattens it.
 */
import type { Subscription } from './api'
import type { PlanRow } from './planRows'
import { DEEPSEEK_ID, fullest, hasSubscriptions, leftPct } from './subscriptions'

/** What a subscription is called beside a session, and its tooltip. */
export interface TagText {
  label: string
  title: string
}

function agentSubs(all: readonly Subscription[], agent: string): Subscription[] {
  return hasSubscriptions(agent) ? all.filter((s) => s.agent === agent) : []
}

/**
 * `SubscriptionTag`'s rule as text: the subscription a session ran on
 * (`id`, "" for the own sign-in), or null when there is nothing worth
 * naming — the own sign-in of an agent with only one.
 */
export function tagText(all: readonly Subscription[], id: string, agent: string): TagText | null {
  if (!id) {
    const list = agentSubs(all, agent)
    const own = list.find((s) => s.default)
    if (list.length < 2 || !own) return null
    return { label: own.label, title: `Ran on your own sign-in${own.account ? `, ${own.account}` : ''}` }
  }
  const s = all.find((x) => x.id === id && (!x.agent || x.agent === agent)) ?? all.find((x) => x.id === id)
  // DeepSeek is listed only while a key is set; a session that ran on it
  // still did after the key is removed.
  if (!s && id === DEEPSEEK_ID) return { label: 'DeepSeek', title: 'Ran on DeepSeek, on your DeepSeek key' }
  if (!s) return { label: 'removed subscription', title: 'Ran on a subscription that has since been removed' }
  return { label: s.label, title: `Ran on the ${s.label} subscription${s.account ? `, ${s.account}` : ''}` }
}

/** The header's subscription: its name, and the menu when there is one. */
export interface HeaderAccount extends TagText {
  /** The id the session is on in the list's terms ("default" for the own sign-in). */
  current: string
  /** The agent's sign-ins in Settings' order, the current one moved last. */
  choices: Subscription[]
  /** A button with ▾ and a menu: another sign-in to go to, on the computer. */
  menu: boolean
}

/**
 * What the header shows after the session's title. `canStart`: this view
 * may start a session there — on the computer itself (not a paired device)
 * and for a session with a folder to start in.
 */
export function headerAccount(all: readonly Subscription[], agent: string | undefined, subscription: string | undefined, canStart: boolean): HeaderAccount | null {
  const a = agent || 'claude'
  const tag = tagText(all, subscription ?? '', a)
  if (!tag) return null
  const current = subscription || 'default'
  const list = agentSubs(all, a)
  const others = list.filter((s) => s.id !== current)
  // Where it can go first, then where it is, ticked (the mockup's order).
  const choices = [...others, ...list.filter((s) => s.id === current)]
  return { ...tag, current, choices, menu: canStart && others.length > 0 }
}

/** A menu entry's muted right side: "62% left", "not signed in", "API key", or nothing known. */
export function choiceNote(s: Subscription, nowSec = Date.now() / 1000): string {
  if (s.provider) return 'API key'
  if (!s.signed_in) return 'not signed in'
  const f = fullest(s, nowSec)
  return f ? `${leftPct(f)}% left` : ''
}

/**
 * Whether a Plan limits row offers *Continue here →*: another Claude Code
 * sign-in than the session's, for a Claude Code session, where this view may
 * start one. Never a Codex row, never the session's own.
 */
export function offersContinue(row: Pick<PlanRow, 'agent' | 'current'>, sessionAgent: string | undefined, canStart: boolean): boolean {
  return canStart && !row.current && row.agent === 'claude' && (sessionAgent || 'claude') === 'claude'
}
