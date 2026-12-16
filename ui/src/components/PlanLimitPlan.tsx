/**
 * The plan button on the inspector's Plan limits row (owner, 2026-12-02,
 * variant B, translated: "the plan of the subscription cannot be seen or
 * chosen there — only in Settings → Agents → Plan"). A small outlined button after
 * the session's subscription name — *Ultra ▾* — whose menu lists the
 * picker's presets for the session's agent (PlanPicker `planPresets`: Claude's, or ChatGPT's and the OpenAI API for Codex) with the one that applies
 * ticked. A pick saves at once through the same path Settings → Agents → Plan uses
 * (components/AccountPlan `useSessionPlan`): the main plan for the own
 * sign-in, the account's own plan for an added one (PATCH
 * /v1/subscriptions/{id}). An added account with no plan of its own shows
 * the main plan it falls back to, and its menu offers *Main plan* ticked;
 * with no plan at all the button reads *plan?* in the accent. Claude Code's
 * reported plan is offered in the menu, never set (PlanSuggestion). A custom
 * price stays in Settings → Agents → Plan. Claude Code and Codex sessions have one;
 * a Codex sign-in, the own one too, keeps its own plan and never falls back
 * to the main (Claude) one, so its menu starts with *No plan*.
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import { settingsLink } from '@/lib/settingsOpen'
import { createPortal } from 'react-dom'
import { isPairedDevice, type Settings, type Subscription } from '@/lib/api'
import { fmtUSD } from '@/lib/format'
import type { PlanRow } from '@/lib/planRows'
import { planFields, planFor, planText, saveOwnPlan } from './AccountPlan'
import { ChevronIcon } from './AppIcons'
import { planAgentName, planPresets, PlanSuggestion, ULTRA_PLAN, usePlan } from './PlanPicker'

type PlanPatch = Pick<Settings, 'plan_kind' | 'plan_label' | 'plan_usd_per_month'>

/** The button's word: the preset's name, *API* for a metered plan, a custom price as *$150/mo*, *plan?* when none. */
export function planButtonLabel(p: Partial<PlanPatch> | undefined): string {
  if (p?.plan_kind === 'metered') return 'API'
  if (p?.plan_kind === 'flat') return p.plan_label && p.plan_label !== 'plan' ? p.plan_label : `${fmtUSD(p.plan_usd_per_month ?? 0)}/mo`
  return 'plan?'
}

const MENU_W = 236

export interface PlanButtonProps {
  /** The plan that applies: the account's own, else the main one. */
  plan: Partial<PlanPatch> | undefined
  /** An added sign-in with no plan of its own: the main plan stands for it. */
  fallsBack: boolean
  /** The added sign-in's name, for the words; absent for the own sign-in. */
  accountName?: string
  /** The sign-in, for Claude Code's reported plan; absent before the list answers. */
  sub?: Subscription
  /** The sign-in's plan as stored, for the suggestion: the main one for the own sign-in. */
  stored: Partial<PlanPatch> | undefined
  onSave: (patch: PlanPatch) => void
  /** A paired device cannot save settings: the plan is shown, not offered. */
  readOnly?: boolean
  /** Whose sign-in: Codex is offered ChatGPT's plans and the OpenAI API, and
   *  instead of *Main plan* its menu starts with *No plan*. */
  agent?: string
}

export function PlanButton({ plan, fallsBack, accountName, sub, stored, onSave, readOnly, agent }: PlanButtonProps) {
  const codex = agent === 'codex'
  const who = planAgentName(agent)
  const [open, setOpen] = useState(false)
  const [place, setPlace] = useState<CSSProperties | null>(null)
  // A pick asks once more on its own row, *Confirm change*, so a stray
  // click never changes the plan (owner, 2026-12-02).
  const [pending, setPending] = useState<string | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const menu = useRef<HTMLDivElement>(null)
  const close = useCallback((refocus: boolean) => {
    setOpen(false)
    setPending(null)
    if (refocus) button.current?.focus()
  }, [])
  const set = !!plan?.plan_kind
  const label = planButtonLabel(plan)
  const full = planText(plan, fmtUSD)
  const title = !set
    ? `No plan set: how you pay for ${who}. Caprock cannot detect it, so you tell it`
    : fallsBack
      ? `${accountName ?? 'This account'} has no plan of its own, so the main plan stands for it: ${full}. Click to change it`
      : `${accountName ? `${accountName}'s plan` : 'Plan'}: ${full}. Click to change it`

  // Drawn on the page's top layer, kept inside the inspector, as the name
  // row's account menu is (components/AccountSwitch HeroAccount).
  useLayoutEffect(() => {
    if (!open) return
    const b = button.current?.getBoundingClientRect()
    if (!b) return
    const aside = button.current?.closest('aside')?.getBoundingClientRect()
    const box = { left: aside?.left ?? 0, right: aside?.right ?? window.innerWidth, top: aside?.top ?? 0, bottom: Math.min(aside?.bottom ?? window.innerHeight, window.innerHeight) }
    const width = Math.min(MENU_W, Math.max(0, box.right - box.left - 16))
    const left = Math.max(box.left + 8, Math.min(b.left, box.right - 8 - width))
    // Below the button when it fits, above it when only that fits, else as
    // much as the panel holds, scrolling inside: low in the panel it ran
    // past the window's bottom (owner's screenshot, 2026-12-07).
    const h = menu.current?.offsetHeight ?? 0
    const below = box.bottom - 8 - (b.bottom + 4)
    const above = b.top - 4 - (box.top + 8)
    if (h <= below) setPlace({ position: 'fixed', top: b.bottom + 4, left, width })
    else if (h <= above) setPlace({ position: 'fixed', top: b.top - 4 - h, left, width })
    else if (above > below) setPlace({ position: 'fixed', top: box.top + 8, left, width, maxHeight: above, overflowY: 'auto' })
    else setPlace({ position: 'fixed', top: b.bottom + 4, left, width, maxHeight: Math.max(120, below), overflowY: 'auto' })
  }, [open])
  useEffect(() => {
    if (open && place) (menu.current?.querySelector<HTMLElement>('[aria-checked="true"]') ?? menu.current?.querySelector<HTMLElement>('[role="menuitemradio"]'))?.focus()
  }, [open, place])
  useEffect(() => {
    if (!open) { setPlace(null); return }
    const away = (e: MouseEvent) => {
      const t = e.target as Node
      if (!menu.current?.contains(t) && !button.current?.contains(t)) close(false)
    }
    const gone = () => close(false)
    document.addEventListener('mousedown', away)
    window.addEventListener('resize', gone)
    document.addEventListener('scroll', gone, true)
    return () => {
      document.removeEventListener('mousedown', away)
      window.removeEventListener('resize', gone)
      document.removeEventListener('scroll', gone, true)
    }
  }, [open, close])

  const look = `inline-flex shrink-0 items-center gap-0.5 whitespace-nowrap rounded-[5px] border px-1 text-[10.5px] leading-[15px] ${set ? 'border-[var(--app-hairline)] text-fg-muted' : 'border-accent/60 text-accent'}`
  if (readOnly) return <span data-plan-button className={look} title={full || 'No plan set'}>{label}</span>

  const pick = (p: PlanPatch) => { close(true); onSave(p) }
  const onKey = (e: ReactKeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape') {
      e.preventDefault(); e.stopPropagation()
      // The first Escape takes back a pick waiting for its confirm.
      if (pending) setPending(null)
      else close(true)
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const items = [...(menu.current?.querySelectorAll<HTMLElement>('[role="menuitemradio"]') ?? [])]
    const at = items.indexOf(document.activeElement as HTMLElement)
    items[(at + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus()
  }
  // The current plan reads in the accent, bold, with no tick column, so the
  // prices line up on the right edge (owner chose this, 2026-12-02). Another
  // plan asks first: its price becomes *Confirm change*, and a second click
  // (or Enter) on that row saves it.
  const item = (key: string, text: string, note: string, checked: boolean, patch: PlanPatch) => {
    const asking = pending === key
    return (
      <button key={key} type="button" role="menuitemradio" aria-checked={checked} data-plan-pick={key} data-plan-asking={asking || undefined}
        aria-label={asking ? `${text}: confirm change` : undefined}
        onClick={() => { if (checked) close(true); else if (asking) pick(patch); else setPending(key) }}
        className={`flex min-w-0 items-baseline gap-2 rounded-[5px] px-2 py-1 text-left outline-none hover:bg-[var(--app-row-hover)] focus-visible:bg-[var(--app-row-hover)] focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] ${checked ? 'font-semibold text-accent' : asking ? 'bg-[var(--app-row-hover)] text-fg' : 'text-fg-muted'}`}>
        <span className="min-w-0 flex-1 truncate">{text}</span>
        {asking
          ? <span data-plan-confirm className="shrink-0 whitespace-nowrap rounded-[4px] border border-accent/60 bg-accent/10 px-1.5 text-[11px] font-medium leading-[16px] text-accent">Confirm change</span>
          : <span className={`shrink-0 whitespace-nowrap text-[11px] ${checked ? 'text-accent/80' : 'text-fg-faint'}`}>{note}</span>}
      </button>
    )
  }
  return (
    <>
      <button
        ref={button}
        type="button"
        data-plan-button
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={set ? `Plan: ${label}. Change the plan` : 'No plan set. Set the plan'}
        title={title}
        onClick={() => setOpen((o) => !o)}
        onKeyDown={(e) => { if (e.key === 'Escape' && open) { e.preventDefault(); e.stopPropagation(); close(true) } }}
        className={`${look} outline-none hover:border-fg-faint hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] aria-expanded:text-fg`}
      >
        {/* The chevron the name row's account button uses: a 9px ▾ read as a "·" (owner, 2026-12-02). */}
        <span>{label}</span><span aria-hidden data-plan-chevron className="inline-flex rotate-90 self-center"><ChevronIcon size={10} /></span>
      </button>
      {open && createPortal(
        <div ref={menu} role="menu" aria-label="Plan" data-plan-menu onKeyDown={onKey} style={place ?? { position: 'fixed', visibility: 'hidden' }}
          className="z-30 grid rounded-[8px] border border-border-strong bg-panel p-1 text-[12.5px] shadow-lg">
          <p className="px-2 pb-0.5 pt-1 text-[11px] text-fg-faint">{accountName ? `How is ${accountName} paid for?` : `How do you pay for ${who}?`}</p>
          {sub && <div className="px-1 pt-1"><PlanSuggestion sub={sub} current={stored} onUse={pick} compact /></div>}
          {codex
            ? item('none', 'No plan', 'not stated', !plan?.plan_kind, { plan_kind: '', plan_label: '', plan_usd_per_month: 0 })
            : accountName !== undefined && item('main', 'Main plan', 'own sign-in’s', fallsBack, { plan_kind: '', plan_label: '', plan_usd_per_month: 0 })}
          {planPresets(agent).map((p) => item(p.label, p.label, p.kind === 'metered' ? 'per token' : p.usd ? `$${p.usd}/mo` : p.note,
            !fallsBack && plan?.plan_kind === p.kind && plan?.plan_label === p.label,
            { plan_kind: p.kind, plan_label: p.label, plan_usd_per_month: p.usd }))}
          <a {...settingsLink('settings-plan', () => close(false))}
            className="mt-0.5 rounded-[5px] border-t border-[var(--app-hairline)] px-2 pb-1 pt-1.5 text-[11px] text-fg-faint outline-none hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
            Another price in Settings → Agents → Plan
          </a>
        </div>,
        document.body,
      )}
    </>
  )
}

/**
 * Whether a Plan limits row's sign-in is on a plan with no five-hour limit:
 * Ultra, as its plan button shows it — the account's own plan, else the main
 * plan it falls back to (`planFor`). Claude Code sign-ins only; an added one
 * the list does not name yet is not judged. Owner, 2026-12-02 (translated):
 * "yes" to hiding *5-hour · no reading yet* for Ultra. lib/planRows
 * `withoutFiveHour` still shows a 5-hour figure that is reported.
 */
export function weekOnlyPlan(all: readonly Subscription[], main: Settings | undefined): (r: PlanRow) => boolean {
  return (r) => {
    if (r.agent !== 'claude') return false
    const sub = all.find((s) => s.agent === 'claude' && s.id === r.id)
    if (!sub && r.id !== 'default') return false
    const p = planFor(sub, main)
    return p?.plan_kind === 'flat' && p.plan_label === ULTRA_PLAN
  }
}

/**
 * The session's plan button: the plan that applies to `subscription` ("" or
 * absent: the own sign-in) of a Claude Code or Codex session, saved where
 * Settings → Agents → Plan saves it. `all` is the subscription list the inspector
 * already reads.
 */
export function SessionPlanButton({ subscription, all, agent = 'claude' }: { subscription?: string; all: readonly Subscription[]; agent?: string }) {
  const [main, saveMain] = usePlan()
  const id = subscription || 'default'
  const codex = agent === 'codex'
  const sub = all.find((s) => s.agent === (codex ? 'codex' : 'claude') && s.id === id)
  // An added sign-in's pick shows at once, until the list read again has it.
  const [picked, setPicked] = useState<PlanPatch | null>(null)
  const storedKey = JSON.stringify(sub?.plan ?? null)
  useEffect(() => { setPicked(null) }, [storedKey])
  // An added sign-in's plan is its own: until the list names it, nothing is
  // offered, so a pick can never land on the main plan by mistake. A Codex
  // sign-in's is always its own, so it waits for the list too.
  if ((codex || id !== 'default') && !sub) return null
  const added = !!sub && !sub.default
  if (!added && !codex) {
    return <PlanButton plan={main} fallsBack={false} sub={sub} stored={main} onSave={saveMain} readOnly={isPairedDevice()} />
  }
  if (!sub) return null
  const stored = sub.plan ? planFields(sub.plan) : undefined
  const save = (patch: PlanPatch) => {
    setPicked(patch)
    void saveOwnPlan(sub, patch).catch(() => setPicked(null))
  }
  const own = picked ? (picked.plan_kind ? picked : undefined) : stored
  if (codex) {
    // No fallback: a Codex sign-in with no plan stated reads *plan?*.
    return (
      <PlanButton plan={own} fallsBack={false} accountName={added ? sub.label : undefined} sub={sub} stored={stored}
        onSave={save} readOnly={isPairedDevice()} agent="codex" />
    )
  }
  return (
    <PlanButton plan={own ?? main} fallsBack={!own} accountName={sub.label} sub={sub} stored={stored}
      onSave={save} readOnly={isPairedDevice()} />
  )
}
