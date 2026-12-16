/**
 * PlanPicker — the plan chip in the header, and the small popover that sets it.
 *
 * Caprock never guesses how you pay for Claude Code: inferring a plan from
 * usage would be an invented number (rule 6). So the user states it, it lives
 * in the header where it is visible and one click from being changed, and it
 * is stored locally like everything else. Where Claude Code's own .claude.json
 * names the plan of a sign-in (a Team seat, a Max account's "Ultra"),
 * PlanSuggestion offers it to confirm — never sets it.
 *
 * The distinction that matters is not Pro-vs-Max but **flat vs metered**:
 *  - flat (Pro / Max / Ultra / a Team seat): usage priced at API list is an
 *    *equivalent*, and comparing it to the fee says something real.
 *  - metered (API key, Bedrock, Vertex, Enterprise usage at API rates): the
 *    API-list figure IS roughly the bill. Framing it as a saving would be a
 *    lie, so the comparison is suppressed and the total is labelled as spend.
 */
import { useEffect, useRef, useState } from 'react'
import { api, type Settings, type Subscription } from '@/lib/api'
import { fmtUSD } from '@/lib/format'

/** The common flat plans, as published by Anthropic (claude.com/pricing, read
 *  2026-11-03: Max $100, Ultra $200). Max was "Max 5×" and Ultra "Max 20×"
 *  until the end of October 2026; a plan stored under an old name is read
 *  back under the new one (config.CurrentPlanLabel). The user can type any
 *  price. */
/** The Ultra preset's name: a plan with no five-hour limit (help centre,
 *  "What is the Ultra plan?", read 2026-11-03), so Plan limits draws no
 *  5-hour line for it while none is reported (components/PlanLimitPlan). */
export const ULTRA_PLAN = 'Ultra'

export const PLAN_PRESETS: readonly { label: string; kind: 'flat' | 'metered'; usd: number; note: string }[] = [
  { label: 'Pro', kind: 'flat', usd: 20, note: '$20/mo' },
  { label: 'Max', kind: 'flat', usd: 100, note: '$100/mo' },
  { label: ULTRA_PLAN, kind: 'flat', usd: 200, note: '$200/mo' },
  // The Team plan's two seats (claude.com/pricing and support.claude.com
  // 9266767, read 2026-12-01; US prices, before tax): Standard $25 per member
  // a month billed monthly, $20 billed annually; Premium $125 monthly, $100
  // annually. Claude Code is in both. Caprock's picker wrote "Team seat" at
  // $25 until then; that reads back as Team Standard.
  { label: 'Team Standard', kind: 'flat', usd: 25, note: '$25/mo · $20/mo yearly' },
  { label: 'Team Premium', kind: 'flat', usd: 125, note: '$125/mo · $100/mo yearly' },
  { label: 'API / Bedrock', kind: 'metered', usd: 0, note: 'billed per token' },
]

export type PlanPreset = (typeof PLAN_PRESETS)[number]

/** The flat plan with no stated price: a preset whose fee is on a contract
 *  (ChatGPT Enterprise) saves 0, and a custom price can be typed below. */
export const NO_PRICE_NOTE = 'price on contract'

/** The plans a Codex sign-in is paid by, as OpenAI publishes them
 *  (learn.chatgpt.com/docs/pricing — where developers.openai.com/codex/pricing
 *  and openai.com's ChatGPT pricing lead — read 2026-12-16, US dollars):
 *  Plus $20 a month; Pro "Plans at $100, $200, or $500 USD per month", no
 *  annual price for either; Business $25 per user a month billed monthly,
 *  $20 billed annually (2+ users); Enterprise "Contact sales", so no price is
 *  written here (rule 6) and the user types theirs; an API key "Pay for Codex
 *  usage based on API pricing", metered. Codex is included in each. */
export const CODEX_PLAN_PRESETS: readonly PlanPreset[] = [
  { label: 'ChatGPT Plus', kind: 'flat', usd: 20, note: '$20/mo' },
  { label: 'ChatGPT Pro $100', kind: 'flat', usd: 100, note: '$100/mo' },
  { label: 'ChatGPT Pro $200', kind: 'flat', usd: 200, note: '$200/mo' },
  { label: 'ChatGPT Pro $500', kind: 'flat', usd: 500, note: '$500/mo' },
  { label: 'ChatGPT Business', kind: 'flat', usd: 25, note: '$25/mo · $20/mo yearly' },
  { label: 'ChatGPT Enterprise', kind: 'flat', usd: 0, note: NO_PRICE_NOTE },
  { label: 'OpenAI API', kind: 'metered', usd: 0, note: 'billed per token' },
]

/** The presets for an agent's sign-in: Codex's are ChatGPT's and the OpenAI
 *  API; every other agent's are Claude's. */
export function planPresets(agent?: string): readonly PlanPreset[] {
  return agent === 'codex' ? CODEX_PLAN_PRESETS : PLAN_PRESETS
}

/** "Ultra · $200.00/mo"; a named flat plan saved with no price (ChatGPT
 *  Enterprise) reads "ChatGPT Enterprise · price not set" rather than a fee
 *  of $0 nobody pays. */
export function flatPriceText(label: string | undefined, usd: number | undefined, fmt: (n: number) => string): string {
  const name = label || 'plan'
  if (!usd && name !== 'plan') return `${name} · price not set`
  return `${name} · ${fmt(usd ?? 0)}/mo`
}

/** The agent's name in "… reports" and "How do you pay for …?". */
export function planAgentName(agent?: string): string {
  return agent === 'codex' ? 'Codex' : 'Claude Code'
}

// The plan is read by the header chip and by any screen that prices usage, so
// it lives in one tiny store rather than being fetched per component — a stale
// chip beside a fresh number would be worse than either alone.
let cached: Settings | undefined
let inflight: Promise<void> | null = null
const subs = new Set<() => void>()

function emit() {
  for (const s of subs) s()
}

export function usePlan(): [Settings | undefined, (patch: Partial<Settings>) => void] {
  const [, force] = useState(0)
  useEffect(() => {
    const fn = () => force((v) => v + 1)
    subs.add(fn)
    if (!cached && !inflight) {
      inflight = api
        .settings()
        .then((s) => { cached = s })
        .catch(() => { cached = { update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 } })
        .finally(() => { inflight = null; emit() })
    }
    return () => { subs.delete(fn) }
  }, [])

  // Send only what changed.
  //
  // This used to PUT the whole Settings object, built from this module's
  // cached copy — so any control could overwrite a field it knew nothing
  // about with a value it read minutes ago. Two tabs were enough: change the
  // plan in one, click "check for updates" in the other, and the second wrote
  // the plan back to what its cache still held. The setting had saved; a stale
  // copy undid it, which reads as "it does not stick".
  //
  // The server has always been a patch — absent fields are left alone — so the
  // fix is to stop pretending otherwise on this side.
  const save = (patch: Partial<Settings>) => {
    cached = { ...(cached ?? ({} as Settings)), ...patch } // optimistic: the chip must never lag the click
    emit()
    void api.saveSettings(patch as Settings).catch(() => { /* stays local until the next load */ })
  }
  return [cached, save]
}

export function PlanChip({ plan, onSave, account }: {
  plan?: Settings
  onSave: (patch: Partial<Settings>) => void
  /** The sign-in this plan is for, when it is one of the user's subscriptions:
   *  the chip then sets that account's own plan (components/AccountPlan). */
  account?: Subscription
}) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onDoc = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDoc)
    return () => document.removeEventListener('mousedown', onDoc)
  }, [open])

  const label = !plan?.plan_kind
    ? 'set plan'
    : plan.plan_kind === 'metered'
      ? plan.plan_label || 'API'
      : flatPriceText(plan.plan_label, plan.plan_usd_per_month, fmtUSD)
  const sub = account && !account.default ? account : undefined

  return (
    <div className="relative" ref={box}>
      {/* A set plan has to look set.
        *
        * It went grey and borderless once chosen — the reasoning being that a
        * settled setting should stop asking for attention. What it actually
        * did was make the answer indistinguishable from "feedback" and "status"
        * beside it, so the reader could not tell their plan was stored and
        * kept setting it again. A tick and a border say it is an answer; the
        * unset state keeps the accent, because that one is a question. */}
      <button
        onClick={() => setOpen((v) => !v)}
        className={`mono text-[11px] px-1.5 py-0.5 rounded-sm border inline-flex items-center gap-1 ${
          plan?.plan_kind
            ? 'border-border-strong bg-panel-2 text-fg hover:border-fg-faint'
            : 'border-accent/50 text-accent'
        }`}
        title={
          sub
            ? sub.plan
              ? `${sub.label}'s plan: ${label}. Click to change it.`
              : `${sub.label} has no plan of its own, so the main plan stands for it${plan?.plan_kind ? `: ${label}` : ''}. Click to set one.`
            : plan?.plan_kind
              ? `Your plan: ${label}. Click to change it.`
              : 'How you pay for Claude Code — Caprock cannot detect this, so you tell it'
        }
      >
        {plan?.plan_kind && <span className="text-ok" aria-hidden>✓</span>}
        {label}
      </button>
      {open && <PlanMenu plan={plan} account={sub} onSave={(s) => { onSave(s); setOpen(false) }} />}
    </div>
  )
}

function PlanMenu({ plan, account, onSave }: { plan?: Settings; account?: Subscription; onSave: (patch: Partial<Settings>) => void }) {
  const own = account?.plan
  return (
    <div className="absolute right-0 top-7 z-20 w-[268px] border border-border-strong bg-panel rounded-[var(--radius-panel)] shadow-lg p-2">
      <div className="text-[11px] text-fg-muted px-1 pb-1.5">
        {account
          ? <>How is <span className="text-fg">{account.label}</span>{account.account ? <> ({account.account})</> : null} paid for? Caprock never guesses it.</>
          : <>How do you pay for Claude Code? Caprock never guesses it.</>}
      </div>
      {account && (
        <PlanSuggestion
          sub={account}
          current={own ? { plan_kind: own.kind, plan_label: own.label ?? '', plan_usd_per_month: own.usd_per_month ?? 0 } : undefined}
          onUse={onSave}
        />
      )}
      <PlanOptions plan={account && !account.plan ? undefined : plan} onSave={onSave} useMain={account ? !account.plan : undefined} agent={account?.agent} />
    </div>
  )
}

type PlanPatch = Pick<Settings, 'plan_kind' | 'plan_label' | 'plan_usd_per_month'>

/** Per browser: which suggestion was dismissed for which sign-in, so a
 *  different one later is still offered. */
export const PLAN_SUGGEST_KEY = 'caprock.app.plan-suggest-dismissed'

function readSuggestDismissed(): Record<string, string> {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(PLAN_SUGGEST_KEY) ?? '{}')
    return v && typeof v === 'object' ? (v as Record<string, string>) : {}
  } catch { return {} }
}

/**
 * The preset a sign-in's suggested plan names, as the fields the picker
 * saves — or null when there is none, the name is not one of the picker's
 * presets (its price would be a guess), or the sign-in already has that plan.
 */
export function suggestionFor(suggested: string | undefined, current: Partial<PlanPatch> | undefined, agent?: string): PlanPatch | null {
  if (!suggested) return null
  const p = planPresets(agent).find((x) => x.label === suggested)
  if (!p) return null
  if (current?.plan_kind === p.kind && current.plan_label === p.label) return null
  return { plan_kind: p.kind, plan_label: p.label, plan_usd_per_month: p.usd }
}

/**
 * "Claude Code reports: Team Premium — use it?" with Use and Dismiss, for a
 * sign-in whose .claude.json names a plan (`suggested_plan`, internal/subs
 * SuggestPlan) — or a Codex sign-in whose id token names its ChatGPT plan,
 * "Codex reports: ChatGPT Plus" (SuggestCodexPlan) — that it has not been
 * given. Use saves exactly what picking
 * that preset saves; Dismiss hides this suggestion for this sign-in in this
 * browser. Nothing is saved until the user presses Use.
 */
export function PlanSuggestion({ sub, current, onUse, compact = false }: {
  sub: Subscription
  /** The plan the sign-in has now: the main one for the own sign-in, its
   *  own for an added one (undefined when it has none). */
  current: Partial<PlanPatch> | undefined
  onUse: (patch: PlanPatch) => void
  /** One line, for the Plan limits menu: the full sentence is its hover
   *  (owner, 2026-12-02: two lines there "not pretty, shorten it"). */
  compact?: boolean
}) {
  const [, rerender] = useState(0)
  const s = suggestionFor(sub.suggested_plan, current, sub.agent)
  // Dismissals are keyed by id, and both agents' own sign-ins are "default".
  const key = sub.agent === 'codex' ? `codex:${sub.id}` : sub.id
  const who = planAgentName(sub.agent)
  if (!s || readSuggestDismissed()[key] === s.plan_label) return null
  const dismiss = () => {
    try { localStorage.setItem(PLAN_SUGGEST_KEY, JSON.stringify({ ...readSuggestDismissed(), [key]: s.plan_label })) } catch { /* private window: hidden until reload */ }
    rerender((v) => v + 1)
  }
  if (compact) {
    return (
      <div data-plan-suggestion={key} role="note" title={`${who} reports: ${s.plan_label}`}
        className="mb-1 flex min-w-0 flex-nowrap items-center gap-1.5 rounded-sm border border-accent/40 bg-panel-2 py-1 pl-2 pr-1 text-[12px]">
        <span className="min-w-0 flex-1 truncate text-fg-muted">Reported: <span className="font-medium text-fg">{s.plan_label}</span></span>
        <button type="button" onClick={() => onUse(s)}
          className="shrink-0 rounded-sm border border-accent/60 px-1.5 text-[11.5px] leading-[18px] text-accent hover:bg-panel">
          Use
        </button>
        <button type="button" onClick={dismiss} aria-label="Dismiss" title="Hide this suggestion for this sign-in in this browser"
          className="shrink-0 px-1 text-[13px] leading-[18px] text-fg-faint hover:text-fg">
          ×
        </button>
      </div>
    )
  }
  return (
    <div data-plan-suggestion={key} role="note" className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-sm border border-accent/40 bg-panel-2 px-2 py-1.5 mb-1.5 text-[12px]">
      <span className="text-fg">
        {who} reports: <span className="font-medium">{s.plan_label}</span> — use it?
      </span>
      <span className="ml-auto flex items-center gap-1">
        <button
          type="button"
          onClick={() => onUse(s)}
          className="text-[11.5px] rounded-sm border border-accent/60 px-1.5 py-0.5 text-accent hover:bg-panel"
        >
          Use
        </button>
        <button
          type="button"
          onClick={dismiss}
          title="Hide this suggestion for this sign-in in this browser"
          className="text-[11.5px] px-1 py-0.5 text-fg-faint hover:text-fg"
        >
          Dismiss
        </button>
      </span>
    </div>
  )
}

/**
 * The plan choices themselves: the header's popover and the Settings screen
 * show the same list, so a plan set in one is the plan the other shows.
 */
export function PlanOptions({ plan, onSave, useMain, agent }: {
  plan?: Partial<Settings>
  onSave: (patch: Partial<Settings>) => void
  /** For one of the user's subscriptions: offer "The main plan" first,
   *  marked when it is what applies (true) — it saves plan_kind "". */
  useMain?: boolean
  /** Whose sign-in: Codex is offered ChatGPT's plans and the OpenAI API, and
   *  its first row clears the plan — "No plan stated" — since a Claude plan
   *  never stands for a Codex sign-in. */
  agent?: string
}) {
  const [custom, setCustom] = useState(String(plan?.plan_usd_per_month || ''))
  // Only the plan fields are sent: changing the plan must not silently reset
  // an unrelated preference such as release checks.
  return (
    <div>
      {useMain !== undefined && (
        <button
          onClick={() => onSave({ plan_kind: '', plan_label: '', plan_usd_per_month: 0 })}
          className={`w-full flex items-baseline gap-2 px-1.5 py-1 rounded-sm text-left text-[12px] hover:bg-panel-2 ${useMain ? 'text-accent' : 'text-fg'}`}
        >
          <span>{agent === 'codex' ? 'No plan stated' : 'The main plan'}</span>
          {agent !== 'codex' && <span className="mono text-[11px] text-fg-faint ml-auto">own sign-in&apos;s</span>}
        </button>
      )}
      {planPresets(agent).map((p) => {
        const active = !!plan?.plan_kind && plan?.plan_label === p.label
        return (
          <button
            key={p.label}
            onClick={() => onSave({ plan_kind: p.kind, plan_label: p.label, plan_usd_per_month: p.usd })}
            className={`w-full flex items-baseline gap-2 px-1.5 py-1 rounded-sm text-left text-[12px] hover:bg-panel-2 ${
              active ? 'text-accent' : 'text-fg'
            }`}
          >
            <span>{p.label}</span>
            <span className="mono text-[11px] text-fg-faint ml-auto">{p.note}</span>
          </button>
        )
      })}
      <div className="border-t border-border mt-1.5 pt-1.5 px-1.5">
        <label className="text-[11px] text-fg-faint">Or a different monthly price</label>
        <div className="flex items-center gap-1.5 mt-1">
          <span className="mono text-[12px] text-fg-faint">$</span>
          <input
            className="input"
            inputMode="decimal"
            value={custom}
            onChange={(e) => setCustom(e.target.value)}
            placeholder="e.g. 150"
          />
          <button
            className="text-[11px] border border-border px-1.5 py-1 rounded-sm hover:border-border-strong"
            onClick={() => {
              const usd = Number(custom)
              if (!Number.isFinite(usd) || usd < 0) return
              onSave({ plan_kind: 'flat', plan_label: 'plan', plan_usd_per_month: usd })
            }}
          >
            set
          </button>
        </div>
      </div>
    </div>
  )
}
