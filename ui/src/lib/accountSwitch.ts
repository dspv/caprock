/**
 * Which subscription a session is on, and where it can go on from the
 * inspector (owner, 2026-12-01, translated: "variant C, because I want to
 * always see which subscription I'm on").
 *
 * - **The header** names the session's subscription right after its title,
 *   muted: "caprock · Dspv ▾". It is shown by `SubscriptionTag`'s rule — a
 *   session on an added sign-in always, one on the own sign-in once the
 *   agent has more than one. With somewhere to go, on the computer itself,
 *   it is a button whose menu lists the places and the current one, ticked;
 *   without, it is the name alone.
 * - **Plan limits** marks the session's own row *now*, and another Claude
 *   Code sign-in's row offers *Continue here →* in place of its percent on
 *   hover or focus. Never a Codex row.
 *
 * Two ways to go on, by what the target can take:
 *
 * - **Move** (ADR-090's continue-on, `POST /v1/sessions/{id}/continue-on`):
 *   a Claude Code session to another Claude Code sign-in. The SAME
 *   conversation, its whole history: the transcript is copied under a new id
 *   into the target's configuration and resumed there, and the original's
 *   process is ended once the new one runs — only ever a process Caprock
 *   started; any other is left running where it runs, never signalled
 *   (ADR-090 amended 2026-12-01). Offered between turns only: mid-turn it waits,
 *   *after this turn*. Asked first, in one line.
 * - **Relay** (ADR-032): where the same conversation cannot go — Codex, or a
 *   Codex session to another Codex sign-in — a NEW session started from a
 *   summary of this one, read and edited in its dialog first. Its entry is
 *   the agent's icon and the sign-in's name; its hover says it is a summary.
 *
 * Starting a process is the computer's alone, so a paired device gets the
 * name and no menu or action. Pure, over `GET /v1/subscriptions` as
 * `useSubscriptionList` flattens it.
 */
import type { ContextFill, Subscription } from './api'
import type { BackgroundCounts } from './cockpit'
import { tokShort } from './compact'
import { fmtUSD } from './format'
import type { PlanRow } from './planRows'
import { DEEPSEEK_ID, KIMI_ID, OPENROUTER_ID, fullest, hasSubscriptions, leftPct } from './subscriptions'

/** The providers on the user's own key, by subscription id. */
const PROVIDER_NAMES: Record<string, string> = { [DEEPSEEK_ID]: 'DeepSeek', [KIMI_ID]: 'Kimi', [OPENROUTER_ID]: 'OpenRouter' }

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
  // A provider is listed only while its key is set; a session that ran on it
  // still did after the key is removed.
  const provider = PROVIDER_NAMES[id]
  if (!s && provider) return { label: provider, title: `Ran on ${provider}, on your ${provider} key` }
  if (!s) return { label: 'removed subscription', title: 'Ran on a subscription that has since been removed' }
  return { label: s.label, title: `Ran on the ${s.label} subscription${s.account ? `, ${s.account}` : ''}` }
}

/** How a target is reached: the same conversation, a new one from a summary, or where it is. */
export type GoKind = 'move' | 'relay' | 'current'

/** One entry of the header's menu. */
export interface Choice {
  sub: Subscription
  kind: GoKind
  /** What the entry says beside the agent's icon: "Zen", "Codex". */
  text: string
}

/** The same conversation can go there: a Claude Code session to a Claude Code sign-in. */
export function goKind(sessionAgent: string | undefined, target: Pick<Subscription, 'agent'>): Exclude<GoKind, 'current'> {
  return (sessionAgent || 'claude') === 'claude' && target.agent === 'claude' ? 'move' : 'relay'
}


/** The header's subscription: its name, and the menu when there is one. */
export interface HeaderAccount extends TagText {
  /** The id the session is on in the list's terms ("default" for the own sign-in). */
  current: string
  /** Grouped by provider, Claude Code first; the current one ticked in its place. */
  choices: Choice[]
  /** A button with ▾ and a menu: somewhere to go, on the computer. */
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
  const own = agentSubs(all, a)
  // Current only within the session's own agent: Codex's own sign-in is also "default".
  const go = (s: Subscription): Choice =>
    (s.agent || 'claude') === a && s.id === current
      ? { sub: s, kind: 'current', text: menuName(s) }
      : { sub: s, kind: goKind(a, s), text: menuName(s) }
  // The session's own agent's sign-ins, the current one ticked in its place.
  const mine = own.map(go)
  // A Claude Code conversation does not carry on in Codex: a summary does
  // (the relay's dialog says so before anything starts).
  const codex = a === 'claude' ? agentSubs(all, 'codex').filter((s) => s.signed_in).map(go) : []
  // Grouped by provider, Claude Code first, without headings: the agent's
  // icon on each entry tells the groups apart (owner, 2026-12-02).
  const choices = a === 'claude' ? [...mine, ...codex] : mine
  const away = choices.filter((c) => c.kind !== 'current').length
  return { ...tag, current, choices, menu: canStart && away > 0 }
}

/** An entry's name beside the agent's icon: the sign-in's label, "Codex" for Codex's own. */
export function menuName(s: Pick<Subscription, 'agent' | 'label' | 'default'>): string {
  const own = s.default && (!s.label || s.label === 'Own sign-in')
  if (own) return s.agent === 'codex' ? 'Codex' : 'Claude Code'
  return s.label
}

/** A menu entry's muted right side: "62% 5h left", "not signed in", "API key", or nothing known. */
export function choiceNote(s: Subscription, nowSec = Date.now() / 1000): string {
  if (s.provider) return 'API key'
  if (!s.signed_in) return 'not signed in'
  const f = fullest(s, nowSec)
  return f ? `${leftPct(f)}% ${f.window === 'five_hour' ? '5h' : 'week'} left` : ''
}

/**
 * Whether a Plan limits row offers *Continue here →*: another Claude Code
 * sign-in than the session's, for a Claude Code session, where this view may
 * start one. Never a Codex row, never the session's own.
 */
export function offersContinue(row: Pick<PlanRow, 'agent' | 'current'>, sessionAgent: string | undefined, canStart: boolean): boolean {
  return canStart && !row.current && row.agent === 'claude' && (sessionAgent || 'claude') === 'claude'
}

/** Why a move waits, shown where it is offered. */
export const AFTER_TURN = 'after this turn'

/**
 * A move waits while the session is in a turn: working, looping, or a tool
 * call held at a permission prompt. Between turns, idle or waiting for your
 * next message, it may go. So may one whose turn ended and that only waits
 * on its background work (`background`, lib/cockpit backgroundWait): the
 * daemon calls that working, but no turn is open, and the move's question
 * names what stops (moveStops).
 */
export function midTurn(state: string, asking: boolean, background = false): boolean {
  return asking || (!background && (state === 'working' || state === 'looping'))
}

/**
 * The move's one-line question. "This session ends" only for one Caprock
 * started, still running — that is the one process continue-on ends;
 * otherwise the original stays open.
 */
export function moveQuestion(target: string, owned: boolean, ended: boolean): string {
  const head = `Move this conversation to ${target}? It continues there with its full history`
  if (ended) return `${head}.`
  return owned ? `${head}; this session ends.` : `${head}; the original stays open where it runs.`
}

/**
 * The warning under the move's question when the move ends a process that
 * still runs background work: "Its background work stops: 2 subagents,
 * 1 monitor." Only for a session Caprock started and still running — the one
 * process continue-on ends, and what it runs in the background dies with it.
 * A session left running keeps its work there, and an ended one has none:
 * nothing to say (owner, 2026-12-02).
 */
export function moveStops(c: BackgroundCounts, owned: boolean, ended: boolean): string {
  if (!owned || ended) return ''
  const part = (n: number, one: string) => (n === 1 ? `1 ${one}` : n > 1 ? `${n} ${one}s` : '')
  const parts = [part(c.agents, 'subagent'), part(c.shells, 'shell'), part(c.monitors, 'monitor')].filter(Boolean)
  return parts.length ? `Its background work stops: ${parts.join(', ')}.` : ''
}

/**
 * The move's cost, under its question (owner, 2026-12-02, translated: "show
 * what it costs"): the prompt cache does not cross accounts, so the first
 * reply on the new sign-in sends the whole context uncached. *First reply
 * re-reads 262k tokens of context: about $1.64 at API prices (estimate).*
 *
 * The tokens are the inspector's Context figure (`context.tokens`); the
 * dollars are the daemon's `cold_call_usd`, those tokens at the session
 * model's cache-write rate from the pricing table — never a rate of the
 * UI's own (rule 6). "" when either is unknown: no line rather than a guess.
 * No share of the plan's limit: Anthropic does not publish how many tokens
 * a 5-hour or weekly limit holds (.ai/12-risks.md), so none is computed.
 */
export function moveCostLine(ctx: Pick<ContextFill, 'tokens' | 'cold_call_usd'> | undefined): string {
  const tokens = ctx?.tokens ?? 0
  const usd = ctx?.cold_call_usd ?? 0
  if (!(tokens > 0) || !(usd > 0)) return ''
  return `First reply re-reads ${tokShort(tokens)} tokens of context: about ${fmtUSD(usd)} at API prices (estimate).`
}
