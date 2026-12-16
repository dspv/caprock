/**
 * The plan a session is set against: its account's own, when the user stated
 * one in Settings → Agents → Plan, else the main plan.
 *
 * A tester, 2026-10-12 (translated): "Plan then also needs redoing
 * per account — I have different plans on the accounts and it's unclear what
 * to choose here." So each subscription (ADR-048) may carry its own plan, and
 * the main plan — the one the header chip sets — stays the plan of the user's
 * own sign-in and of every session no other plan is known for. Caprock still
 * never guesses a plan (rule 6): an account without one says it uses the main.
 */
import { useState } from 'react'
import type { RateLimits, Settings, Subscription, SubscriptionAgentId, SubscriptionPlan } from '@/lib/api'
import { api, errText } from '@/lib/api'
import { fmtUSD } from '@/lib/format'
import { hasSubscriptions } from '@/lib/subscriptions'
import { flatPriceText, PlanOptions, PlanSuggestion, usePlan } from './PlanPicker'
import { subscriptionsChanged, subscriptionsFor, useSubscriptionList } from './SubscriptionPicker'

type PlanFields = Pick<Settings, 'plan_kind' | 'plan_label' | 'plan_usd_per_month'>

/** A sign-in's plan in the shape the cost helpers read (Settings' three fields). */
export function planFields(p: SubscriptionPlan): PlanFields {
  return { plan_kind: p.kind, plan_label: p.label ?? '', plan_usd_per_month: p.usd_per_month ?? 0 }
}

/** The reverse: what PlanOptions picked, as a sign-in's plan; null for "not stated". */
export function asSubscriptionPlan(patch: Partial<Settings>): SubscriptionPlan | null {
  if (patch.plan_kind !== 'flat' && patch.plan_kind !== 'metered') return null
  return { kind: patch.plan_kind, label: patch.plan_label ?? '', usd_per_month: patch.plan_usd_per_month ?? 0 }
}

const NO_PLAN: Settings = { update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 }

/** The plan that applies to a sign-in: its own, else the main one. A Codex
 *  sign-in — the own one too — has only its own: the main plan is how the
 *  user pays for Claude Code, and a Claude plan's price says nothing about
 *  what Codex costs (rule 6), so with none stated it has none. */
export function planFor(sub: Subscription | undefined, main: Settings | undefined): Settings | undefined {
  if (sub?.agent === 'codex') {
    return { ...(main ?? NO_PLAN), ...(sub.plan ? planFields(sub.plan) : { plan_kind: '', plan_label: '', plan_usd_per_month: 0 }) }
  }
  if (!sub || sub.default || !sub.plan) return main
  return { ...(main ?? NO_PLAN), ...planFields(sub.plan) }
}

/** "Ultra · $200.00/mo", "Team Premium · $125.00/mo", "API · billed per token",
 *  or "" when not stated. */
export function planText(p: Partial<PlanFields> | undefined, fmt: (n: number) => string): string {
  if (p?.plan_kind === 'metered') return `${p.plan_label || 'API'} · billed per token`
  if (p?.plan_kind === 'flat') return flatPriceText(p.plan_label, p.plan_usd_per_month, fmt)
  return ''
}

/** Save a sign-in's own plan; null clears it, and the main one stands for it
 *  (for Codex: none does). The own Codex sign-in is "default" like the own
 *  Claude one, so its agent is named. */
export async function saveSubscriptionPlan(id: string, plan: SubscriptionPlan | null, agent?: SubscriptionAgentId): Promise<void> {
  await api.updateSubscription(id, agent ? { agent, plan } : { plan })
  subscriptionsChanged()
}

/** Where a sign-in's own plan is saved: the main plan for the own Claude
 *  Code sign-in (null), else that sign-in by id — the own Codex one with its
 *  agent named. */
function savesOwnPlan(sub: Subscription): boolean {
  return sub.agent === 'codex' || !sub.default
}

/** Save the plan picked for a sign-in that keeps its own (savesOwnPlan). */
export function saveOwnPlan(sub: Subscription, patch: Partial<Settings>): Promise<void> {
  return saveSubscriptionPlan(sub.id, asSubscriptionPlan(patch), sub.default && sub.agent === 'codex' ? 'codex' : undefined)
}

/** A subscription's last windows in the shape the cockpit's bars read. */
export function windowsOf(sub: Subscription | undefined): RateLimits | undefined {
  if (!sub) return undefined
  const out: RateLimits = {}
  for (const w of sub.windows) out[w.window] = { used_percentage: w.used_percentage, resets_at: w.resets_at, observed_at: w.observed_at }
  return out.five_hour || out.seven_day ? out : undefined
}

export interface SessionPlan {
  /** The plan this session is set against. */
  plan: Settings | undefined
  /** Changes that plan where it lives: the account's own, or the main one. */
  save: (patch: Partial<Settings>) => void
  /** The account, when the session ran on one of the user's subscriptions. */
  account?: Subscription
  /** Whether the plan shown is the account's own rather than the main one. */
  own: boolean
}

/**
 * The plan for a session of `agent` on `subscription` ("" or absent: the
 * user's own sign-in, whose plan is the main one).
 */
export function useSessionPlan(agent: string | undefined, subscription: string | undefined): SessionPlan {
  const [main, saveMain] = usePlan()
  const a = agent || 'claude'
  // A Codex session is set against its sign-in's own plan, the own one's too.
  const codex = a === 'codex'
  const onSub = (codex || !!subscription) && hasSubscriptions(a)
  const { all } = useSubscriptionList(onSub)
  const id = subscription || 'default'
  const account = onSub ? subscriptionsFor(all, a).find((s) => s.id === id) : undefined
  if (codex) {
    return {
      // Until the list answers, no plan: never the Claude plan for a Codex session.
      plan: planFor(account ?? { agent: 'codex' } as Subscription, main),
      save: (patch) => { if (account) void saveOwnPlan(account, patch).catch(() => { /* the chip shows the stored plan */ }) },
      account,
      own: !!account?.plan,
    }
  }
  if (!account || account.default) return { plan: main, save: saveMain, account, own: false }
  return {
    plan: planFor(account, main),
    save: (patch) => { void saveOwnPlan(account, patch).catch(() => { /* the chip shows the stored plan */ }) },
    account,
    own: !!account.plan,
  }
}

/**
 * Settings → Agents → Plan with more than one Claude Code sign-in, and for Codex's
 * sign-ins (each keeps its own plan, the own one too): a row per
 * account — its name and e-mail, the plan that applies, a way to change it.
 * The own sign-in's row is the main plan.
 */
export function AccountPlans({ list, main, saveMain }: { list: readonly Subscription[]; main: Settings; saveMain: (patch: Partial<Settings>) => void }) {
  return (
    <ul className="grid gap-1.5" aria-label="Plan per account">
      {list.map((s) => <AccountPlanRow key={s.id} sub={s} main={main} saveMain={saveMain} />)}
    </ul>
  )
}

function AccountPlanRow({ sub, main, saveMain }: { sub: Subscription; main: Settings; saveMain: (patch: Partial<Settings>) => void }) {
  const [open, setOpen] = useState(false)
  const [error, setError] = useState('')
  const codex = sub.agent === 'codex'
  // The own Claude Code sign-in's plan is the main one; every Codex sign-in
  // keeps its own, with no fallback.
  const own = sub.default && !codex
  const stored = sub.plan ? planFields(sub.plan) : undefined
  const applies: Partial<PlanFields> = own ? main : stored ?? (codex ? {} : main)
  const text = planText(applies, fmtUSD) || 'not set'
  const save = (patch: Partial<Settings>) => {
    setOpen(false)
    setError('')
    if (!savesOwnPlan(sub)) { saveMain(patch); return }
    saveOwnPlan(sub, patch).catch((e) => setError(errText(e)))
  }
  return (
    <li className="grid gap-1.5 rounded-[8px] border border-border px-3 py-2" data-account={codex ? `codex:${sub.id}` : sub.id}>
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <span className="text-[13px] font-medium text-fg">{sub.label}</span>
        <span className="min-w-0 truncate text-[12px] text-fg-muted">{sub.account || (sub.signed_in ? 'signed in' : 'not signed in')}</span>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          aria-label={`Plan for ${sub.label}`}
          className={`mono ml-auto rounded-sm border px-1.5 py-0.5 text-[11.5px] ${applies.plan_kind ? 'border-border-strong bg-panel-2 text-fg' : 'border-accent/50 text-accent'}`}
        >
          {text}
        </button>
      </div>
      <p data-keep className="text-[11.5px] text-fg-faint">
        {own
          ? 'The main plan: also used for sessions with no plan of their own account.'
          : sub.plan
            ? 'Its own plan.'
            : codex
              ? 'No plan stated: its Codex usage is not set against one.'
              : 'No plan of its own: the main plan stands for it.'}
      </p>
      <PlanSuggestion sub={sub} current={own ? main : stored} onUse={save} />
      {open && (
        <div className="max-w-sm rounded-md border border-border p-1.5">
          <PlanOptions plan={own || sub.plan ? applies : undefined} onSave={save} useMain={own ? undefined : !sub.plan} agent={sub.agent} />
        </div>
      )}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
    </li>
  )
}
