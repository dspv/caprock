import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const rules = [
  {
    id: 3, from_repository: 'shop', from_repository_path: '/w/shop', from_name: 'Checkout page', to_repository: 'shop', to_repository_path: '/w/shop',
    to_name: 'Migrations', created_at: 1_765_000_000_000, created_via: 'computer', uses: 2, last_used_at: 1_765_000_100_000,
  },
  { id: 4, from_repository: 'shop', from_repository_path: '/w/shop', to_repository: 'api', to_repository_path: '/w/api', created_at: 1_765_000_000_000, created_via: 'phone', uses: 0 },
]
const m = vi.hoisted(() => ({
  settings: vi.fn(async () => ({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 } as Record<string, unknown>)),
  save: vi.fn(async () => ({})),
  handovers: vi.fn(async (): Promise<Record<string, unknown>> => ({ handovers: [], approvers: [{ device_id: 'd1', name: 'iPhone', enrolled_at: 1 }], here: { can_approve: true, via: 'computer', enrolled: false } })),
  forget: vi.fn(async () => undefined),
  removeRule: vi.fn(async () => undefined),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, settings: m.settings, saveSettings: m.save, handovers: m.handovers, forgetHandoverApprover: m.forget, removeHandoverRule: m.removeRule } }
})

import { NeighboursSetting } from './NeighboursSetting'
import { clearShared } from '@/lib/refresh'

beforeEach(() => {
  clearShared()
  m.save.mockClear()
  m.removeRule.mockClear()
})

describe('Settings → Agents → Sessions in one repository', () => {
  it('is on when the daemon does not say, and saves only its own field', async () => {
    render(<NeighboursSetting />)
    const box = await screen.findByRole('checkbox', { name: 'Let sessions in the same repository see and message each other' })
    expect(box).toBeChecked()
    fireEvent.click(box)
    await waitFor(() => expect(m.save).toHaveBeenCalledWith({ neighbours: false }))
  })

  it('shows it off when the daemon says so', async () => {
    m.settings.mockResolvedValueOnce({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0, neighbours: false })
    render(<NeighboursSetting />)
    expect(await screen.findByRole('checkbox', { name: /see and message each other/ })).not.toBeChecked()
  })

  it('names the phone that approves hand-overs, and forgets its key on the computer (ADR-127)', async () => {
    render(<NeighboursSetting />)
    expect(await screen.findByText(/Phones that approve: iPhone\./)).toBeTruthy()
    expect(screen.getByText(/you approve it here or on your paired phone/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Forget its key' }))
    await waitFor(() => expect(m.forget).toHaveBeenCalledWith('d1'))
  })

  it('says no rule is set, and how one is', async () => {
    render(<NeighboursSetting />)
    expect(await screen.findByText(/on a hand-over’s card delivers that kind at once/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Remove' })).toBeNull()
  })

  it('lists the standing rules with where they were set and their use, and removes one', async () => {
    m.handovers.mockResolvedValueOnce({ handovers: [], approvers: [], rules, here: { can_approve: true, via: 'computer', enrolled: false } })
    render(<NeighboursSetting />)
    const pair = await screen.findByText('Checkout page (shop) → Migrations (shop)')
    expect(screen.getByText('anything in shop → anything in api')).toBeTruthy()
    const row3 = pair.closest('[data-handover-rule]') as HTMLElement
    expect(row3.textContent).toMatch(/Rule 3, set .* on this computer · used 2 times/)
    const row4 = document.querySelector('[data-handover-rule="4"]') as HTMLElement
    expect(row4.textContent).toMatch(/on your phone · not used yet/)
    fireEvent.click(within(row3).getByRole('button', { name: 'Remove' }))
    await waitFor(() => expect(m.removeRule).toHaveBeenCalledWith(3))
  })
})
