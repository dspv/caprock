/**
 * Which sign-in a new Claude Code or Codex session runs on (ADR-048), beside
 * the Agent picker in New agent and Quick chat.
 *
 * Shown only when the agent has more than one subscription: one sign-in is no
 * choice. The pick is remembered per project (lib/subscriptions.ts). When the
 * chosen one is at or past 90% of a plan window, the note under it says so
 * and names one with room, which a click picks for this session only — the
 * remembered choice stays, a running session never moves, and nothing is
 * ever picked without the click.
 */
import { lazy, useEffect, useId, useMemo } from 'react'
import { api, type Subscription } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { tagText } from '@/lib/accountSwitch'
import { subColorOf, subColors } from '@/lib/subcolor'
import { canPickSubscription, fullest, hasSubscriptions, isNear, leftPct, leftShort, leftText, resetText, windowLabel, withRoom } from '@/lib/subscriptions'

// Every list on screen refreshes after a change made from any of them: a
// plan set in Settings is the plan the cockpit's chip shows.
const listeners = new Set<() => void>()

/** Ask every open subscription list to read the daemon's again. */
export function subscriptionsChanged(): void {
  for (const fn of listeners) fn()
}

/** Refresh `refresh` whenever subscriptionsChanged() is called. */
export function useSubscriptionsChanged(refresh: () => void): void {
  useEffect(() => {
    listeners.add(refresh)
    return () => { listeners.delete(refresh) }
  }, [refresh])
}

/** The daemon's list, fetched once (or every `intervalMs` while shown);
 *  empty on a daemon that predates it, or while `wanted` is false. */
export function useSubscriptionList(wanted = true, intervalMs = 0): { all: Subscription[]; loaded: boolean; refresh: () => void } {
  const res = useApi(() => (wanted ? api.subscriptions() : Promise.resolve(undefined)), [wanted], { live: false, intervalMs })
  const all = useMemo(() => res.data?.agents.flatMap((a) => a.subscriptions) ?? [], [res.data])
  const refresh = res.refresh
  useSubscriptionsChanged(useMemo(() => () => refresh?.(), [refresh]))
  return { all, loaded: !!res.data || !!res.error, refresh: () => res.refresh?.() }
}

/** One agent's subscriptions, the Default one first. */
export function subscriptionsFor(all: readonly Subscription[], agent: string): Subscription[] {
  return canPickSubscription(agent) ? all.filter((s) => s.agent === agent) : []
}

/**
 * What an option says: its name and how much is left of its tightest
 * current window — "Work (default) · 62% of 5-hour left", "· not signed in",
 * "· no figures yet". The figures inform the user's choice; the select still
 * opens on the remembered or default one, never on the one with most left.
 */
export function optionText(s: Subscription, nowSec = Date.now() / 1000): string {
  if (s.provider) return `${s.label} · your API key`
  return `${s.preferred ? `${s.label} (default)` : s.label} · ${leftText(s, nowSec)}`
}

/**
 * Settings → Agents → Subscriptions' add form, for New agent and Quick chat
 * (SubscriptionsSetting's AddSubscriptionInline). Loaded on the click: the
 * dialogs do not carry the Settings section's code until it is wanted.
 */
export const AddSubscriptionFlow = lazy(() => import('./SubscriptionsSetting').then((m) => ({ default: m.AddSubscriptionInline })))

/** What the phone says where the computer offers "Add subscription". */
export const ADD_SUBSCRIPTION_HINT = 'Add subscription — on your Mac: Settings → Agents → Subscriptions'

/**
 * The phone's stand-in for New agent's *Add subscription* (owner,
 * 2026-11-18): a muted line, not a button. A paired device is refused every
 * subscription write (`subscriptionsWritable`, ADR-067), and adding one types
 * a sign-in into a terminal and signs in through a browser on the computer,
 * so the phone only says where it is done.
 */
export function AddSubscriptionHint({ className = '' }: { className?: string }) {
  return <p data-add-subscription-hint className={`text-[13px] leading-[1.4] text-fg-muted [overflow-wrap:anywhere] ${className}`}>{ADD_SUBSCRIPTION_HINT}</p>
}

/** The select's last option, which opens the add flow instead of picking. */
export const ADD_SUBSCRIPTION = '__add__'

export function SubscriptionPicker({
  list,
  value,
  onChange,
  onAdd,
  className = 'input',
  all,
  face = false,
}: {
  /** This agent's subscriptions (subscriptionsFor). */
  list: readonly Subscription[]
  /** Every agent's, as useSubscriptionList gives them: the chosen one's
   *  colour (lib/subcolor.ts) as a dot after the label. None without. */
  all?: readonly Subscription[]
  value: string
  /** The viewer picked one: remember it. */
  onChange: (id: string) => void
  /**
   * Opens Settings' add flow where the agent is started: the select's last
   * option, or with a single sign-in (no select) a quiet link in its place,
   * so a second subscription is found where it is used.
   */
  onAdd?: () => void
  className?: string
  /** New agent: the closed select shows the dot, the name (cut first) and the room left ("41% week", never cut), under a 13px label. */
  face?: boolean
}) {
  const colors = useMemo(() => subColors(all ?? []), [all])
  const faceId = useId()
  if (list.length < 2) {
    if (!onAdd || list.length === 0) return null
    return (
      // Enter presses the link, not Quick chat's Start.
      <button type="button" onClick={onAdd} onKeyDown={(e) => { if (e.key === 'Enter') e.stopPropagation() }} className="self-end justify-self-start text-[12px] text-fg-muted underline-offset-2 hover:text-fg hover:underline" title="Sign in to this agent with another account and pick it here">
        Add subscription
      </button>
    )
  }
  const chosen = list.find((s) => s.id === value) ?? list.find((s) => s.id === 'default')
  const color = chosen ? subColorOf(colors, chosen.agent, chosen.id) : undefined
  const title = (() => { const s = list.find((x) => x.id === value); return s?.account ? `${s.label}: ${s.account}` : undefined })()
  const onSelect = (v: string) => { if (v === ADD_SUBSCRIPTION) onAdd?.(); else onChange(v) }
  if (face) {
    // New agent: the closed select is drawn over, so the room left is never
    // the part cut off. The face covers the select's own text, not its arrow.
    return (
      <div className="grid min-w-0 gap-1.5" data-subscription-face>
        {/* Named by its label alone: the face over it is aria-hidden. */}
        <span id={faceId} className="flex items-baseline gap-2 text-[13px] font-medium text-fg-muted">Subscription</span>
        <span className="relative grid min-w-0">
          <select
            aria-labelledby={faceId}
            // Its own text pushed out of sight, its arrow kept; the face covers the rest.
            className={`${className} [text-indent:110%]`}
            title={[chosen && optionText(chosen), title].filter(Boolean).join('\n') || undefined}
            value={list.some((s) => s.id === value) ? value : 'default'}
            onChange={(e) => onSelect(e.target.value)}
            onKeyDown={(e) => { if (e.key.startsWith('Arrow')) e.stopPropagation() }}
          >
            {list.map((s) => (
              <option key={s.id} value={s.id} className="[text-indent:0]">{optionText(s)}</option>
            ))}
            {onAdd && <option value={ADD_SUBSCRIPTION} className="[text-indent:0]">Add subscription…</option>}
          </select>
          {chosen && (
            <span aria-hidden className="pointer-events-none absolute inset-y-px left-px right-[20px] flex min-w-0 items-center gap-[7px] rounded-l-[2px] bg-panel-2 pl-[8px] pr-1 font-[family-name:var(--font-mono)] text-[12px] text-fg max-sm:text-[16px] pointer-coarse:text-[16px]">
              {color && <span data-sub-dot={color.name} className="h-[7px] w-[7px] shrink-0 rounded-full" style={{ background: color.color }} />}
              <span data-sub-name className="min-w-0 truncate">{chosen.preferred ? `${chosen.label} (default)` : chosen.label}</span>
              <span data-sub-left className="shrink-0 whitespace-nowrap text-fg-faint">{leftShort(chosen)}</span>
            </span>
          )}
        </span>
      </div>
    )
  }
  return (
    <label className="grid min-w-0 gap-1">
      <span className="text-[11px] text-fg-muted">
        Subscription
        {color && <span aria-hidden data-sub-dot={color.name} className="ml-[5px] inline-block h-[7px] w-[7px] rounded-full align-middle" style={{ background: color.color }} />}
      </span>
      <select
        className={className}
        title={title}
        value={list.some((s) => s.id === value) ? value : 'default'}
        onChange={(e) => onSelect(e.target.value)}
        // Quick chat's arrows move its own lists; a select keeps its own.
        onKeyDown={(e) => { if (e.key.startsWith('Arrow')) e.stopPropagation() }}
      >
        {list.map((s) => (
          <option key={s.id} value={s.id}>{optionText(s)}</option>
        ))}
        {onAdd && <option value={ADD_SUBSCRIPTION}>Add subscription…</option>}
      </select>
    </label>
  )
}

/**
 * Under the picker: the chosen subscription is near a window's line, or not
 * signed in. `onUse` picks another for this session only.
 */
/** Where a provider's session sends its work, said before it goes (rule 4). */
const PROVIDER_NOTES: Record<NonNullable<Subscription['provider']>, string> = {
  deepseek: 'Claude Code runs on DeepSeek Flash, whatever Model says: this session sends its prompts, files and tool output to api.deepseek.com, billed to your DeepSeek key. Caprock sends nothing.',
  kimi: 'Claude Code runs on Kimi, whatever Model says: this session sends its prompts, files and tool output to api.moonshot.ai, billed to your Kimi key. Caprock sends nothing.',
  openrouter: 'Claude Code starts on Claude through OpenRouter; /model picks another model there: this session sends its prompts, files and tool output to openrouter.ai, billed to your OpenRouter key. Caprock sends nothing.',
}

/** OpenRouter's note for Codex and OpenCode (ADR-125): the same destination,
 *  and where each picks another model. */
const OPENROUTER_AGENT_NOTES: Partial<Record<Subscription['agent'], string>> = {
  codex: 'Codex runs on Claude Opus 5.6 through OpenRouter, whatever Model says: this session sends its prompts, files and tool output to openrouter.ai, billed to your OpenRouter key. Caprock sends nothing.',
  opencode: 'OpenCode starts on Claude through OpenRouter; its model list picks another OpenRouter model there: this session sends its prompts, files and tool output to openrouter.ai, billed to your OpenRouter key. Caprock sends nothing.',
}

/** What the note under the picker says for a provider entry. */
export function providerNote(s: Pick<Subscription, 'agent' | 'provider'>): string {
  if (!s.provider) return ''
  return (s.provider === 'openrouter' && OPENROUTER_AGENT_NOTES[s.agent]) || PROVIDER_NOTES[s.provider]
}

export function SubscriptionNote({
  list,
  value,
  onUse,
}: {
  list: readonly Subscription[]
  value: string
  onUse: (id: string) => void
}) {
  if (list.length < 2) return null
  const chosen = list.find((s) => s.id === value) ?? list[0]
  if (!chosen) return null
  if (chosen.provider) {
    // Rule 4: say where the work goes before it goes there.
    return (
      <p role="note" className="text-[12px] leading-snug text-fg-muted">
        {providerNote(chosen)}
      </p>
    )
  }
  if (!chosen.signed_in) {
    return (
      <p role="note" className="text-[12px] leading-snug text-fg-muted">
        {chosen.label} is not signed in yet: sign in from Settings → Agents → Subscriptions, or the session will ask.
      </p>
    )
  }
  if (!isNear(chosen)) return null
  const f = fullest(chosen)!
  const other = withRoom(list, chosen.id)[0]
  return (
    <div role="note" className="grid gap-1.5 rounded-[8px] border border-border px-3 py-2 text-[12px] leading-snug">
      <p className="text-fg">
        {chosen.label}: {leftPct(f)}% of its {windowLabel(f.window)} window left
        {f.resets_at ? <>, resets {resetText(f.resets_at)}</> : null}.
      </p>
      {other && (
        <p className="text-fg-muted">
          You choose which subscription this session uses:{' '}
          <button type="button" onClick={() => onUse(other.id)} className="text-accent underline-offset-2 hover:underline">
            {other.label}
          </button>{' '}
          <span className="text-fg-faint">({leftText(other)})</span>. Running sessions stay where they are.
        </p>
      )}
    </div>
  )
}

/**
 * The sign-in a session ran on, by name, for the session's card, the
 * inspector, the cockpit and its page. With `agent`, the user's own sign-in
 * is named too once that agent has more than one; without, a session on it
 * says nothing — the list is only asked for when there is something to name.
 */
export function SubscriptionTag({ id, agent, prefix = ' · ', className }: { id?: string; agent?: string; prefix?: string; className?: string }) {
  if (!id && !(agent !== undefined && hasSubscriptions(agent || 'claude'))) return null
  return <SubscriptionTagFor id={id ?? ''} agent={agent || 'claude'} prefix={prefix} className={className} />
}

function SubscriptionTagFor({ id, agent, prefix, className }: { id: string; agent: string; prefix: string; className?: string }) {
  const { all, loaded } = useSubscriptionList()
  if (!loaded) return null
  const tag = tagText(all, id, agent)
  if (!tag) return null
  return <span className={className} title={tag.title}>{prefix}{tag.label}</span>
}
