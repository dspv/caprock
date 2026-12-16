/**
 * The plan button on Plan limits' own row (owner, 2026-12-02, variant B):
 * the plan that applies, its menu of the picker's presets with the current
 * one ticked, and a pick saved where Settings → Agents → Plan saves it — the main plan
 * for the own sign-in, the account's own plan for an added one.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import type { Settings, Subscription } from '@/lib/api'

const h = vi.hoisted(() => ({
  settings: { update_checks: false, plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 } as Settings,
  saved: [] as unknown[],
  patched: [] as [string, unknown][],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      settings: async () => h.settings,
      saveSettings: async (s: Settings) => { h.saved.push(s); return s },
      updateSubscription: async (id: string, patch: unknown) => { h.patched.push([id, patch]) },
      subscriptions: async () => ({ home: '/h', agents: [] }),
    },
  }
})

import type { PlanRow } from '@/lib/planRows'
import { PlanButton, SessionPlanButton, planButtonLabel, weekOnlyPlan } from './PlanLimitPlan'

const sub = (id: string, over: Partial<Subscription> = {}): Subscription => ({
  id, agent: 'claude', label: id === 'default' ? 'Dspv' : 'Zen', default: id === 'default', dir: '', signed_in: true,
  login_command: '', windows: [], sessions_7d: 1, cost_7d_usd: 0, running: 0, ...over,
} as Subscription)

beforeEach(() => { h.saved = []; h.patched = [] })
afterEach(() => { cleanup(); localStorage.clear() })

const items = () => within(screen.getByRole('menu', { name: 'Plan' })).getAllByRole('menuitemradio')

describe('the plan button’s word', () => {
  it('names the preset, API for metered, a custom price, plan? for none', () => {
    expect(planButtonLabel({ plan_kind: 'flat', plan_label: 'Team Premium', plan_usd_per_month: 125 })).toBe('Team Premium')
    expect(planButtonLabel({ plan_kind: 'metered', plan_label: 'API / Bedrock', plan_usd_per_month: 0 })).toBe('API')
    expect(planButtonLabel({ plan_kind: 'flat', plan_label: 'plan', plan_usd_per_month: 150 })).toBe('$150.00/mo')
    expect(planButtonLabel(undefined)).toBe('plan?')
  })
})

describe('the plan menu’s place', () => {
  // Low in the panel it ran past the window's bottom (owner, 2026-12-07).
  it('opens above the button when only that fits, inside the window', () => {
    const rect = (top: number, bottom: number) => ({ top, bottom, left: 100, right: 220, width: 120, height: bottom - top, x: 100, y: top, toJSON: () => ({}) }) as DOMRect
    const rects = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      return this.tagName === 'BUTTON' ? rect(560, 580) : rect(0, 600)
    })
    const height = vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function (this: HTMLElement) {
      return this.hasAttribute('data-plan-menu') ? 300 : 0
    })
    Object.defineProperty(window, 'innerHeight', { value: 600, configurable: true })
    render(<PlanButton plan={{ plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 }} fallsBack={false} stored={undefined} onSave={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: /^Plan: Ultra/ }))
    const menu = screen.getByRole('menu', { name: 'Plan' })
    expect(menu.style.top).toBe(`${560 - 4 - 300}px`)
    rects.mockRestore(); height.mockRestore()
  })
})

describe('PlanButton', () => {
  it('marks the current plan in the accent with no tick, and a pick saves only on Confirm change', () => {
    const save = vi.fn()
    render(<PlanButton plan={{ plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 }} fallsBack={false} stored={undefined} onSave={save} />)
    const button = screen.getByRole('button', { name: /^Plan: Ultra/ })
    expect(button).toHaveTextContent(/^Ultra$/)
    expect(button.querySelector('[data-plan-chevron] svg')).not.toBeNull()
    fireEvent.click(button)
    expect(items().map((i) => i.getAttribute('data-plan-pick'))).toEqual(['Pro', 'Max', 'Ultra', 'Team Standard', 'Team Premium', 'API / Bedrock'])
    const current = items().filter((i) => i.getAttribute('aria-checked') === 'true')
    expect(current.map((i) => i.getAttribute('data-plan-pick'))).toEqual(['Ultra'])
    expect(current[0]!.className).toContain('text-accent')
    expect(current[0]).toHaveTextContent(/^Ultra\$200\/mo$/)
    // The first click asks on its own row; nothing is saved yet.
    fireEvent.click(items()[3]!)
    expect(save).not.toHaveBeenCalled()
    expect(items()[3]).toHaveTextContent('Team StandardConfirm change')
    // Escape takes the question back and keeps the menu.
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
    expect(items()[3]).toHaveTextContent('Team Standard$25/mo')
    // Asked again, then confirmed.
    fireEvent.click(items()[3]!)
    fireEvent.click(items()[3]!)
    expect(save).toHaveBeenCalledWith({ plan_kind: 'flat', plan_label: 'Team Standard', plan_usd_per_month: 25 })
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('the current plan closes the menu without saving', () => {
    const save = vi.fn()
    render(<PlanButton plan={{ plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 }} fallsBack={false} stored={undefined} onSave={save} />)
    fireEvent.click(screen.getByRole('button', { name: /^Plan: Ultra/ }))
    fireEvent.click(items()[2]!)
    expect(save).not.toHaveBeenCalled()
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('with no plan at all reads plan? in the accent', () => {
    render(<PlanButton plan={undefined} fallsBack={false} stored={undefined} onSave={() => {}} />)
    const button = screen.getByRole('button', { name: /No plan set/ })
    expect(button).toHaveTextContent('plan?')
    expect(button.className).toContain('text-accent')
  })

  it('offers Claude Code’s reported plan in the menu, never applies it', () => {
    const save = vi.fn()
    render(<PlanButton plan={undefined} fallsBack={false} stored={undefined} sub={sub('default', { suggested_plan: 'Team Premium' })} onSave={save} />)
    expect(save).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: /No plan set/ }))
    const note = document.querySelector('[data-plan-suggestion="default"]')!
    // One line in the menu: the full sentence is its hover.
    expect(note).toHaveTextContent('Reported: Team PremiumUse×')
    expect(note).toHaveAttribute('title', 'Claude Code reports: Team Premium')
    expect(note.className).toContain('flex-nowrap')
    expect(save).not.toHaveBeenCalled()
    fireEvent.click(within(note as HTMLElement).getByRole('button', { name: 'Use' }))
    expect(save).toHaveBeenCalledWith({ plan_kind: 'flat', plan_label: 'Team Premium', plan_usd_per_month: 125 })
  })

  it('Escape closes the menu back to the button', () => {
    render(<PlanButton plan={undefined} fallsBack={false} stored={undefined} onSave={() => {}} />)
    const button = screen.getByRole('button', { name: /No plan set/ })
    fireEvent.click(button)
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
    expect(screen.queryByRole('menu')).toBeNull()
    expect(button).toHaveFocus()
  })
})

describe('SessionPlanButton saves where Settings → Agents → Plan does', () => {
  it('the own sign-in: the main plan, through the settings', async () => {
    render(<SessionPlanButton subscription="" all={[sub('default')]} />)
    const button = await screen.findByRole('button', { name: /^Plan: Ultra/ })
    fireEvent.click(button)
    fireEvent.click(items().find((i) => i.getAttribute('data-plan-pick') === 'Max')!)
    fireEvent.click(items().find((i) => i.getAttribute('data-plan-pick') === 'Max')!)
    await waitFor(() => expect(h.saved).toEqual([{ plan_kind: 'flat', plan_label: 'Max', plan_usd_per_month: 100 }]))
    expect(h.patched).toEqual([])
    expect(await screen.findByRole('button', { name: /^Plan: Max/ })).toBeInTheDocument()
  })

  it('an added sign-in with no plan shows the main one it falls back to, and a pick is its own plan', async () => {
    render(<SessionPlanButton subscription="zen" all={[sub('default'), sub('zen')]} />)
    // The main plan is whatever another test left it at: Ultra or Max.
    const button = await screen.findByRole('button', { name: /^Plan: (Ultra|Max)\./ })
    expect(button.title).toMatch(/^Zen has no plan of its own, so the main plan stands for it/)
    fireEvent.click(button)
    expect(items()[0]).toHaveTextContent('Main plan')
    expect(items()[0]).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(items().find((i) => i.getAttribute('data-plan-pick') === 'Pro')!)
    fireEvent.click(items().find((i) => i.getAttribute('data-plan-pick') === 'Pro')!)
    await waitFor(() => expect(h.patched).toEqual([['zen', { plan: { kind: 'flat', label: 'Pro', usd_per_month: 20 } }]]))
    expect(h.saved).toEqual([])
    expect(screen.getByRole('button', { name: /^Plan: Pro/ })).toBeInTheDocument()
  })

  it('an added sign-in the list does not name yet offers nothing', () => {
    render(<SessionPlanButton subscription="zen" all={[]} />)
    expect(document.querySelector('[data-plan-button]')).toBeNull()
  })
})

// A Codex sign-in is paid by a ChatGPT plan or the OpenAI API, never by the
// Claude main plan (2026-12-16: it had no way to choose one).
describe('SessionPlanButton on a Codex session', () => {
  const cdx = (id: string, over: Partial<Subscription> = {}) => sub(id, { agent: 'codex', label: id === 'default' ? 'Own sign-in' : 'Side', ...over })

  it('the own Codex sign-in: no fallback to the Claude plan, ChatGPT presets, saved on its own with agent named', async () => {
    render(<SessionPlanButton subscription="" all={[sub('default'), cdx('default')]} agent="codex" />)
    const button = await screen.findByRole('button', { name: 'No plan set. Set the plan' })
    expect(button.title).toMatch(/how you pay for Codex/)
    fireEvent.click(button)
    expect(screen.getByText('How do you pay for Codex?')).toBeInTheDocument()
    const picks = items().map((i) => i.getAttribute('data-plan-pick'))
    expect(picks).toEqual(['none', 'ChatGPT Plus', 'ChatGPT Pro $100', 'ChatGPT Pro $200', 'ChatGPT Pro $500', 'ChatGPT Business', 'ChatGPT Enterprise', 'OpenAI API'])
    expect(items()[0]).toHaveAttribute('aria-checked', 'true')
    const plus = () => items().find((i) => i.getAttribute('data-plan-pick') === 'ChatGPT Plus')!
    fireEvent.click(plus())
    fireEvent.click(plus())
    await waitFor(() => expect(h.patched).toEqual([['default', { agent: 'codex', plan: { kind: 'flat', label: 'ChatGPT Plus', usd_per_month: 20 } }]]))
    expect(h.saved).toEqual([])
    expect(screen.getByRole('button', { name: /^Plan: ChatGPT Plus/ })).toBeInTheDocument()
  })

  it('an added Codex sign-in shows its own plan, and Enterprise has no price written', async () => {
    render(<SessionPlanButton subscription="side" all={[cdx('default'), cdx('side', { plan: { kind: 'metered', label: 'OpenAI API' } })]} agent="codex" />)
    const button = await screen.findByRole('button', { name: /^Plan: API/ })
    fireEvent.click(button)
    expect(items().find((i) => i.getAttribute('data-plan-pick') === 'ChatGPT Enterprise')).toHaveTextContent('price on contract')
    const ent = () => items().find((i) => i.getAttribute('data-plan-pick') === 'ChatGPT Enterprise')!
    fireEvent.click(ent())
    fireEvent.click(ent())
    await waitFor(() => expect(h.patched).toEqual([['side', { plan: { kind: 'flat', label: 'ChatGPT Enterprise', usd_per_month: 0 } }]]))
  })

  it('waits for the list: never offers a plan it could save in the wrong place', () => {
    render(<SessionPlanButton subscription="" all={[sub('default')]} agent="codex" />)
    expect(document.querySelector('[data-plan-button]')).toBeNull()
  })
})

// Ultra has no five-hour limit (owner, 2026-12-02): the plan as the button shows it decides.
describe('weekOnlyPlan: the sign-ins on Ultra', () => {
  const ULTRA = { update_checks: false, plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 } as Settings
  const MAX = { update_checks: false, plan_kind: 'flat', plan_label: 'Max', plan_usd_per_month: 100 } as Settings
  const row = (id: string, agent: 'claude' | 'codex' = 'claude') => ({ key: `${agent}:${id}`, agent, id, name: id, current: false }) as PlanRow

  it('the own sign-in on a main plan of Ultra; not on Max, nor with no plan', () => {
    const all = [sub('default')]
    expect(weekOnlyPlan(all, ULTRA)(row('default'))).toBe(true)
    expect(weekOnlyPlan(all, MAX)(row('default'))).toBe(false)
    expect(weekOnlyPlan(all, undefined)(row('default'))).toBe(false)
    // Before the list answers, the own sign-in's fallback row still reads the main plan.
    expect(weekOnlyPlan([], ULTRA)(row('default'))).toBe(true)
  })

  it('an added sign-in with no plan falls back to a main plan of Ultra; its own plan wins', () => {
    const all = [sub('default'), sub('zen'), sub('work', { plan: { kind: 'flat', label: 'Pro', usd_per_month: 20 } }), sub('big', { plan: { kind: 'flat', label: 'Ultra', usd_per_month: 200 } })]
    const on = weekOnlyPlan(all, ULTRA)
    expect(on(row('zen'))).toBe(true)
    expect(on(row('work'))).toBe(false)
    expect(weekOnlyPlan(all, MAX)(row('big'))).toBe(true)
    // Not listed yet: not judged. Codex has no plan.
    expect(on(row('gone'))).toBe(false)
    expect(on(row('default', 'codex'))).toBe(false)
  })
})
