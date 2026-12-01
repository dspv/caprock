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

import { PLAN_SUGGEST_KEY, PlanSuggestion, suggestionFor } from './PlanPicker'
import { AccountPlans } from './AccountPlan'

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

describe('Settings → Plan per account', () => {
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
