/**
 * A colour per subscription (owner, 2026-12-02, translated: "I don't care
 * where which subscription is; what matters is that it is clearly shown on
 * the left and has its own colour"). Each sign-in — the agent's own and each
 * added one, Claude Code's and Codex's, and a provider entry such as DeepSeek
 * — takes one of `SUB_PALETTE`'s tokens (`--sub-1`…, design/tokens.css), a
 * set kept clear of the status colours: working green, done blue, the amber
 * of waiting and the red of failure. Nothing is chosen by hand.
 *
 * The order is fixed so a colour stays put: the agents' own sign-ins first
 * (Claude Code, then Codex), then the added ones in the order they were
 * added, then the provider entries. Adding a subscription never moves
 * another's colour; past the palette's end the colours repeat.
 *
 * Colours are shown only when there is something to tell apart: more than
 * one subscription in use — signed in, added, or a provider key — in total.
 * A session with no subscription runs on its agent's own sign-in.
 */
import type { Subscription } from './api'
import { rowName } from './planRows'
import { hasSubscriptions } from './subscriptions'

/** The tokens, in the order they are handed out. */
export const SUB_PALETTE = ['--sub-1', '--sub-2', '--sub-3', '--sub-4', '--sub-5'] as const

/** One subscription's colour and what it is called beside it. */
export interface SubColor {
  /** A CSS colour: `var(--sub-N)`. */
  color: string
  /** 0-based place in the fixed order. */
  index: number
  /** Its name, as Plan limits says it: "Zen", "Claude Code", "Codex". */
  name: string
}

/** The colours by `agent:id`; empty when there is nothing to tell apart. */
export type SubColors = ReadonlyMap<string, SubColor>

const AGENT_ORDER: Record<string, number> = { claude: 0, codex: 1 }

/** In use: worth a colour of its own and counted toward "more than one". */
export function inUse(s: Pick<Subscription, 'default' | 'signed_in' | 'provider'>): boolean {
  return !!s.provider || !s.default || s.signed_in
}

function rank(s: Subscription): number {
  return s.default ? 0 : s.provider ? 2 : 1
}

/** `var(--sub-N)` for a place in the fixed order, repeating past the palette's end. */
export function paletteColor(index: number): string {
  return `var(${SUB_PALETTE[((index % SUB_PALETTE.length) + SUB_PALETTE.length) % SUB_PALETTE.length]})`
}

export function subKey(agent: string, id: string): string {
  return `${agent}:${id}`
}

/**
 * Every subscription's colour, over `GET /v1/subscriptions` as
 * `useSubscriptionList` flattens it. Empty with one subscription in use or
 * none. An own sign-in not signed in (Codex not set up) keeps its place, so
 * a later sign-in moves no one's colour.
 */
export function subColors(all: readonly Subscription[]): SubColors {
  const out = new Map<string, SubColor>()
  const listed = all.filter((s) => hasSubscriptions(s.agent))
  if (listed.filter(inUse).length < 2) return out
  const order = listed
    .map((s, i) => ({ s, i }))
    .sort((a, b) =>
      rank(a.s) - rank(b.s)
      || (a.s.default ? (AGENT_ORDER[a.s.agent] ?? 9) - (AGENT_ORDER[b.s.agent] ?? 9) : 0)
      || (a.s.created_at ?? 0) - (b.s.created_at ?? 0)
      || a.i - b.i)
  order.forEach(({ s }, index) => {
    const key = subKey(s.agent, s.id)
    if (!out.has(key)) out.set(key, { color: paletteColor(index), index, name: rowName(s) })
  })
  return out
}

/**
 * The colour of the subscription a session runs on: its `subscription`, or
 * the agent's own sign-in when it has none. Undefined for an agent without
 * subscriptions, a removed one, or when colours are off.
 */
export function subColorOf(colors: SubColors, agent: string | undefined, subscription: string | undefined): SubColor | undefined {
  if (colors.size === 0) return undefined
  const a = agent || 'claude'
  if (!hasSubscriptions(a)) return undefined
  return colors.get(subKey(a, subscription || 'default'))
}
