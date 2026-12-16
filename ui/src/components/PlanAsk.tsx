/**
 * PlanAsk — the plan question asked where the cost is misread, and the words
 * a hero cost carries once the plan is known.
 *
 * A user on Pro ($20) read "Cost $29.14 · at API list price" as $29 charged
 * (2026-11-22). Caprock never guesses the plan — the status line does not say
 * it and inferring one would be an invented claim (rule 6) — so the question it
 * needs answered is asked under the figure that raises it, not only in the
 * header chip or Settings, which that user never opened:
 *
 *   How do you pay for Claude?   [Pro $20] [Max $100] [Ultra $200] [Team] [API key]   Not now
 *
 * "Team" saves nothing by itself: the Team plan has two seats at different
 * prices, so it opens the two — [Standard $25] [Premium $125] — and the tap
 * on one of those saves.
 *
 * A chip saves exactly what Settings → Agents → Plan and the header chip save
 * (the same presets, components/PlanPicker), through the same settings PUT.
 * Under the chips, only when Claude Code's status line has reported the 5-hour
 * or weekly window — which exist only for subscription sign-ins — a hint says
 * so. It is a hint: nothing is chosen for the user. "Not now" hides the
 * question in this browser for good (localStorage); the header chip and
 * Settings still set the plan. A paired device reads (ADR-029), so it is
 * never asked there.
 *
 * Once stated, a flat plan's hero says what covered it (CostHeroSub) and a
 * metered one keeps "≈ your bill" (components/CostBasis).
 */
import { useEffect, useState, type ReactNode } from 'react'
import { api, isPairedDevice, type RateLimits, type SessionSummary, type Settings } from '@/lib/api'
import { isFreshInstall, promptAt, usePromptStore, usePromptsHydrated } from '@/lib/prompts'
import { useApi } from '@/lib/useApi'
import { PLAN_PRESETS } from './PlanPicker'

/** `off` once "Not now" was pressed in this browser. */
export const PLAN_ASK_KEY = 'caprock.app.plan-ask'
const PLAN_ASK_EVENT = 'caprock:plan-ask'

function readDismissed(): boolean {
  try { return localStorage.getItem(PLAN_ASK_KEY) === 'off' } catch { return false }
}

/** Whether the viewer said "Not now", shared by every place that asks. */
export function usePlanAskDismissed(): [boolean, () => void] {
  const [off, setOff] = useState(readDismissed)
  useEffect(() => {
    const on = () => setOff(readDismissed())
    window.addEventListener(PLAN_ASK_EVENT, on)
    return () => window.removeEventListener(PLAN_ASK_EVENT, on)
  }, [])
  const dismiss = () => {
    try { localStorage.setItem(PLAN_ASK_KEY, 'off') } catch { /* private window: for this page only */ }
    setOff(true)
    window.dispatchEvent(new Event(PLAN_ASK_EVENT))
  }
  return [off, dismiss]
}

/** When this page opened: a new install's first open counts sessions from here. */
const PAGE_OPENED = Date.now()
/** A session with a cost has been seen since the welcome: no need to look again. */
let costSeen = false

/** For tests: forget that a session with a cost was seen. */
export function resetPlanCostSeen() {
  costSeen = false
}

/**
 * Whether one of `sessions` started at or after `from` (Unix ms) and has a
 * cost: the first session with a cost since the welcome.
 */
export function costSince(sessions: readonly Pick<SessionSummary, 'started_at' | 'stats'>[] | null | undefined, from: number): boolean {
  return (sessions ?? []).some((s) => s.started_at >= from && (s.stats?.cost_usd ?? 0) > 0)
}

/**
 * Whether the plan may be asked yet (owner, 2026-12-16: not on the first
 * open, only after the first session that has a cost). A new install — this
 * page is its first open, or its welcome was answered (`welcome-done`) —
 * waits for a session started since then with a cost; the history Caprock
 * read from before it was installed does not count. An install from before
 * the welcome existed asks as it always did. Nothing is asked until the
 * daemon's answers are read, so a new install's first open never flashes it.
 * `want`: the plan is unstated and the question could show; otherwise the
 * sessions are not even read.
 */
export function usePlanCostSeen(want: boolean): boolean {
  const hydrated = usePromptsHydrated()
  usePromptStore()
  const welcomed = promptAt('welcome-done')
  const from = welcomed ?? (hydrated && isFreshInstall() ? PAGE_OPENED : undefined)
  const wait = want && hydrated && from !== undefined && !costSeen
  const list = useApi(() => (wait ? api.sessions(false) : Promise.resolve(null)), [wait], { live: false, intervalMs: 60_000, share: wait ? 'plan-cost-sessions' : false })
  if (!hydrated) return false
  if (from === undefined || costSeen) return true
  if (costSince(list.data, from)) costSeen = true
  return costSeen
}

/**
 * Whether the hero cost figures are asking right now: the plan has loaded and
 * is unstated, "Not now" was not pressed, this is not a paired device, and a
 * session with a cost has run since the welcome (usePlanCostSeen).
 * While they ask, the other plan prompts on Home and Cost (Plan limits'
 * "Which plan are you on?" card, Plan value's invitation) stay out of sight,
 * so a new user is asked once (owner, 2026-11-22); before that first cost
 * none of them asks.
 */
export function usePlanAskShowing(plan?: Settings): [boolean, () => void, boolean] {
  const [dismissed, dismiss] = usePlanAskDismissed()
  const unstated = !!plan && !plan.plan_kind
  const ready = usePlanCostSeen(unstated)
  return [unstated && !isPairedDevice() && !dismissed && ready, dismiss, ready]
}

export interface PlanAskChoice {
  chip: string
  patch: Pick<Settings, 'plan_kind' | 'plan_label' | 'plan_usd_per_month'>
}

function choices(labels: readonly string[], chip: (p: (typeof PLAN_PRESETS)[number]) => string): PlanAskChoice[] {
  return labels.flatMap((label) => {
    const p = PLAN_PRESETS.find((x) => x.label === label)
    if (!p) return []
    return [{ chip: chip(p), patch: { plan_kind: p.kind, plan_label: p.label, plan_usd_per_month: p.usd } }]
  })
}

/** The chips that save on a tap, read from the plan picker's presets so a
 *  name or a price is changed in one place (its source and date are there).
 *  The fifth quick choice, "Team", sits between Ultra and the API key and
 *  opens PLAN_ASK_TEAM_SEATS instead of saving. */
export const PLAN_ASK_CHOICES: readonly PlanAskChoice[] = choices(
  ['Pro', 'Max', 'Ultra', 'API / Bedrock'],
  (p) => p.kind === 'metered' ? 'API key' : `${p.label} $${p.usd}`,
)

/** The Team plan's two seats, shown once "Team" is tapped. */
export const PLAN_ASK_TEAM_SEATS: readonly PlanAskChoice[] = choices(
  ['Team Standard', 'Team Premium'],
  (p) => `${p.label.replace(/^Team /, '')} $${p.usd}`,
)

/** True when Claude Code's status line has reported a plan window: those
 *  exist only for a subscription sign-in, never on API billing. */
export function hasPlanWindows(limits?: RateLimits | null): boolean {
  return !!(limits?.five_hour || limits?.seven_day)
}

export function PlanAsk({ onSave, limits, onDismiss }: {
  onSave: (patch: Partial<Settings>) => void
  limits?: RateLimits | null
  onDismiss: () => void
}) {
  const [team, setTeam] = useState(false)
  const chip = (c: PlanAskChoice) => (
    <button
      key={c.chip}
      type="button"
      data-plan-ask-chip={c.patch.plan_label}
      onClick={() => onSave(c.patch)}
      className="mono text-[11px] px-1.5 py-0.5 rounded-sm border border-border text-fg hover:border-border-strong hover:bg-panel-2"
    >
      {c.chip}
    </button>
  )
  const flat = PLAN_ASK_CHOICES.filter((c) => c.patch.plan_kind === 'flat')
  const metered = PLAN_ASK_CHOICES.filter((c) => c.patch.plan_kind !== 'flat')
  return (
    <div data-plan-ask className="mt-1.5 text-[12px] whitespace-normal">
      <div className="text-fg">How do you pay for Claude?</div>
      <div className="mt-1 flex flex-wrap items-center gap-1">
        {flat.map(chip)}
        <button
          type="button"
          data-plan-ask-team
          aria-expanded={team}
          onClick={() => setTeam((v) => !v)}
          title="The Team plan has two seats: pick yours"
          className={`mono text-[11px] px-1.5 py-0.5 rounded-sm border text-fg hover:border-border-strong hover:bg-panel-2 ${team ? 'border-border-strong bg-panel-2' : 'border-border'}`}
        >
          Team
        </button>
        {metered.map(chip)}
        <button
          type="button"
          data-plan-ask-dismiss
          onClick={onDismiss}
          title="Hide this question in this browser. The plan chip in the header still sets it."
          className="text-[11px] px-1 py-0.5 text-fg-faint hover:text-fg"
        >
          Not now
        </button>
      </div>
      {team && (
        <div data-plan-ask-team-seats className="mt-1 flex flex-wrap items-center gap-1">
          <span className="text-[11px] text-fg-muted">Which Team seat?</span>
          {PLAN_ASK_TEAM_SEATS.map(chip)}
        </div>
      )}
      {hasPlanWindows(limits) && (
        <div data-plan-ask-hint className="mt-1 text-[11px] text-fg-faint">
          Claude shows you plan limits, so it looks like a subscription.
        </div>
      )}
    </div>
  )
}

/** "Claude Code work is covered by your Pro plan." and its caveat, for a flat plan's hero. */
export function CostCovered({ plan }: { plan: Settings }) {
  return (
    <span data-cost-covered className="block whitespace-normal">
      <span className="block text-ok">Claude Code work is covered by your {plan.plan_label || 'flat'} plan.</span>
      <span className="block text-[10.5px] text-fg-faint">Nothing extra was charged unless you turned on extra usage.</span>
    </span>
  )
}

/**
 * The line under a hero cost: the basis, the plan question while the plan is
 * unstated, or what covered the work on a flat plan.
 *
 * `basis` is what the tile said before (costBasis, or "nothing measured yet"):
 * kept for unstated and metered plans. Until the plan has loaded, nothing is
 * asked — a question that flashes and vanishes reads as a glitch.
 */
export function CostHeroSub({ plan, onSave, limits, basis, measured }: {
  plan?: Settings
  onSave: (patch: Partial<Settings>) => void
  limits?: RateLimits | null
  basis: ReactNode
  measured: boolean
}) {
  const [ask, dismiss] = usePlanAskShowing(plan)
  if (plan?.plan_kind === 'flat' && measured) return <CostCovered plan={plan} />
  return (
    <>
      {basis}
      {ask && <PlanAsk onSave={onSave} limits={limits} onDismiss={dismiss} />}
    </>
  )
}
