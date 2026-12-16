/**
 * The plan Claude Code's .claude.json names for a sign-in (`suggested_plan`)
 * is offered — "Claude Code reports: Team Premium — use it?" — and never set
 * for the user: Use saves exactly what picking the preset saves, Dismiss
 * hides it for that sign-in, and a sign-in that already has that plan, or a
 * name the picker has no preset (no sourced price) for, shows nothing.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Settings, Subscription } from '@/lib/api'

const m = vi.hoisted(() => ({ update: vi.fn(async () => ({})) }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, updateSubscription: m.update } }
})

import { CODEX_PLAN_PRESETS, flatPriceText, PLAN_PRESETS, PLAN_SUGGEST_KEY, PlanSuggestion, planPresets, suggestionFor } from './PlanPicker'
import { AccountPlans, planFor } from './AccountPlan'

function sub(over: Partial<Subscription>): Subscription {
  return {
    id: 'default', agent: 'claude', label: 'Own sign-in', default: true, dir: '/h/.claude', signed_in: true, login_command: 'claude auth login',
    windows: [], sessions_7d: 0, cost_7d_usd: 0, running: 0, ...over,
  }
}
const unset: Settings = { update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 }
const ASK = 'Claude Code reports: Team Premium — use it?'

beforeEach(() => { localStorage.clear(); m.update.mockClear() })
afterEach(() => { localStorage.clear() })

describe('suggestionFor', () => {
  it('is the preset the name matches, with its sourced price', () => {
    expect(suggestionFor('Team Premium', undefined)).toEqual({ plan_kind: 'flat', plan_label: 'Team Premium', plan_usd_per_month: 125 })
    expect(suggestionFor('Team Standard', unset)).toEqual({ plan_kind: 'flat', plan_label: 'Team Standard', plan_usd_per_month: 25 })
    expect(suggestionFor('Ultra', { plan_kind: 'flat', plan_label: 'Max', plan_usd_per_month: 100 })).toEqual({ plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 })
  })

  it('is nothing when absent, unknown, or already the plan', () => {
    expect(suggestionFor(undefined, undefined)).toBeNull()
    expect(suggestionFor('', undefined)).toBeNull()
    expect(suggestionFor('Max Plus', undefined)).toBeNull()
    expect(suggestionFor('Team Premium', { plan_kind: 'flat', plan_label: 'Team Premium', plan_usd_per_month: 100 })).toBeNull()
  })
})

describe('PlanSuggestion', () => {
  it('asks, and saves the preset only on Use', () => {
    const onUse = vi.fn()
    render(<PlanSuggestion sub={sub({ suggested_plan: 'Team Premium' })} current={unset} onUse={onUse} />)
    expect(screen.getByRole('note')).toHaveTextContent(ASK)
    expect(onUse).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Use' }))
    expect(onUse).toHaveBeenCalledWith({ plan_kind: 'flat', plan_label: 'Team Premium', plan_usd_per_month: 125 })
  })

  it('offers a different plan than the one stated', () => {
    render(<PlanSuggestion sub={sub({ suggested_plan: 'Team Premium' })} current={{ plan_kind: 'flat', plan_label: 'Team Standard', plan_usd_per_month: 25 }} onUse={vi.fn()} />)
    expect(screen.getByRole('note')).toHaveTextContent(ASK)
  })

  it('Dismiss hides it for that sign-in, and a different suggestion still shows', () => {
    const onUse = vi.fn()
    const { rerender } = render(<PlanSuggestion sub={sub({ suggested_plan: 'Team Premium' })} current={unset} onUse={onUse} />)
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByRole('note')).toBeNull()
    expect(onUse).not.toHaveBeenCalled()
    expect(JSON.parse(localStorage.getItem(PLAN_SUGGEST_KEY) ?? '{}')).toEqual({ default: 'Team Premium' })
    rerender(<PlanSuggestion sub={sub({ suggested_plan: 'Team Standard' })} current={unset} onUse={onUse} />)
    expect(screen.getByRole('note')).toHaveTextContent('Claude Code reports: Team Standard — use it?')
  })

  it('shows nothing without a suggestion, or when the plan is already that', () => {
    render(<>
      <PlanSuggestion sub={sub({})} current={unset} onUse={vi.fn()} />
      <PlanSuggestion sub={sub({ id: 'a1', suggested_plan: 'Ultra' })} current={{ plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 }} onUse={vi.fn()} />
    </>)
    expect(screen.queryByRole('note')).toBeNull()
  })
})

describe('Settings → Agents → Plan per account', () => {
  it('Use on an added sign-in saves its own plan; the own sign-in’s sets the main one', async () => {
    const saveMain = vi.fn()
    render(<AccountPlans
      list={[sub({ suggested_plan: 'Ultra' }), sub({ id: 'a1', label: 'Work', default: false, suggested_plan: 'Team Premium' })]}
      main={unset}
      saveMain={saveMain}
    />)
    const notes = screen.getAllByRole('note')
    expect(notes.map((n) => n.textContent)).toEqual([
      expect.stringContaining('Claude Code reports: Ultra — use it?'),
      expect.stringContaining(ASK),
    ])
    expect(m.update).not.toHaveBeenCalled()
    expect(saveMain).not.toHaveBeenCalled()
    fireEvent.click(screen.getAllByRole('button', { name: 'Use' })[1]!)
    await waitFor(() => expect(m.update).toHaveBeenCalledWith('a1', { plan: { kind: 'flat', label: 'Team Premium', usd_per_month: 125 } }))
    fireEvent.click(screen.getAllByRole('button', { name: 'Use' })[0]!)
    expect(saveMain).toHaveBeenCalledWith({ plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 })
  })
})

// Codex's own sign-in names its ChatGPT plan in its id token (subs
// SuggestCodexPlan): offered as Codex's preset, saved on that sign-in with
// its agent named — never onto the Claude main plan.
describe('a Codex sign-in', () => {
  const codex = (over: Partial<Subscription>) => sub({ agent: 'codex', dir: '/h/.codex', login_command: 'codex login', ...over })

  it('suggestionFor reads the agent’s presets', () => {
    expect(suggestionFor('ChatGPT Plus', undefined, 'codex')).toEqual({ plan_kind: 'flat', plan_label: 'ChatGPT Plus', plan_usd_per_month: 20 })
    expect(suggestionFor('ChatGPT Business', undefined, 'codex')).toEqual({ plan_kind: 'flat', plan_label: 'ChatGPT Business', plan_usd_per_month: 25 })
    expect(suggestionFor('ChatGPT Plus', undefined)).toBeNull()
    expect(suggestionFor('Ultra', undefined, 'codex')).toBeNull()
  })

  it('says Codex reports, and Dismiss is kept apart from the own Claude sign-in', () => {
    render(<PlanSuggestion sub={codex({ suggested_plan: 'ChatGPT Plus' })} current={undefined} onUse={vi.fn()} />)
    expect(screen.getByRole('note')).toHaveTextContent('Codex reports: ChatGPT Plus — use it?')
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(JSON.parse(localStorage.getItem(PLAN_SUGGEST_KEY) ?? '{}')).toEqual({ 'codex:default': 'ChatGPT Plus' })
  })

  it('Use on the own Codex sign-in saves its own plan, with agent codex, and leaves the main plan alone', async () => {
    const saveMain = vi.fn()
    render(<AccountPlans list={[codex({ suggested_plan: 'ChatGPT Plus' })]} main={{ ...unset, plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 }} saveMain={saveMain} />)
    // The Claude plan never stands for it.
    expect(screen.getByRole('button', { name: 'Plan for Own sign-in' })).toHaveTextContent('not set')
    expect(screen.getByText(/No plan stated/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Use' }))
    await waitFor(() => expect(m.update).toHaveBeenCalledWith('default', { agent: 'codex', plan: { kind: 'flat', label: 'ChatGPT Plus', usd_per_month: 20 } }))
    expect(saveMain).not.toHaveBeenCalled()
  })

  it('its picker lists ChatGPT’s plans and the OpenAI API, and a stated Enterprise reads price not set', () => {
    render(<AccountPlans list={[codex({ plan: { kind: 'flat', label: 'ChatGPT Enterprise' } })]} main={unset} saveMain={vi.fn()} />)
    const chip = screen.getByRole('button', { name: 'Plan for Own sign-in' })
    expect(chip).toHaveTextContent('ChatGPT Enterprise · price not set')
    fireEvent.click(chip)
    for (const name of ['No plan stated', 'ChatGPT Plus', 'ChatGPT Pro $200', 'ChatGPT Business', 'OpenAI API']) expect(screen.getByRole('button', { name: new RegExp(name.replace('$', '\\$')) })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Ultra/ })).toBeNull()
  })
})

// The Codex presets, sourced from learn.chatgpt.com/docs/pricing (read
// 2026-12-16): Plus $20, Pro $100/$200/$500, Business $25 a seat monthly,
// Enterprise on contract (no price written), and the API metered.
describe('the Codex plan presets', () => {
  it('are what OpenAI publishes, and Claude keeps its own', () => {
    expect(CODEX_PLAN_PRESETS.map((p) => [p.label, p.kind, p.usd])).toEqual([
      ['ChatGPT Plus', 'flat', 20], ['ChatGPT Pro $100', 'flat', 100], ['ChatGPT Pro $200', 'flat', 200], ['ChatGPT Pro $500', 'flat', 500],
      ['ChatGPT Business', 'flat', 25], ['ChatGPT Enterprise', 'flat', 0], ['OpenAI API', 'metered', 0],
    ])
    expect(planPresets('codex')).toBe(CODEX_PLAN_PRESETS)
    expect(planPresets('claude')).toBe(PLAN_PRESETS)
    expect(planPresets(undefined)).toBe(PLAN_PRESETS)
  })

  it('a named flat plan with no price reads price not set; a custom $0 keeps its figure', () => {
    const fmt = (n: number) => `$${n.toFixed(2)}`
    expect(flatPriceText('ChatGPT Enterprise', 0, fmt)).toBe('ChatGPT Enterprise · price not set')
    expect(flatPriceText('Ultra', 200, fmt)).toBe('Ultra · $200.00/mo')
    expect(flatPriceText('plan', 0, fmt)).toBe('plan · $0.00/mo')
  })

  it('planFor: a Codex sign-in has its own plan or none, never the Claude main plan', () => {
    const main: Settings = { ...unset, plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 }
    const own = sub({ agent: 'codex' })
    expect(planFor(own, main)?.plan_kind).toBe('')
    expect(planFor({ ...own, plan: { kind: 'flat', label: 'ChatGPT Plus', usd_per_month: 20 } }, main)).toMatchObject({ plan_kind: 'flat', plan_label: 'ChatGPT Plus', plan_usd_per_month: 20 })
    expect(planFor({ ...own, id: 'x1', default: false }, main)?.plan_kind).toBe('')
    // Claude is unchanged: the own sign-in and an added one with none read the main plan.
    expect(planFor(sub({}), main)).toBe(main)
    expect(planFor(sub({ id: 'a1', default: false }), main)).toBe(main)
  })
})
