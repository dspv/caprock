import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const m = vi.hoisted(() => ({
  settings: vi.fn(async () => ({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 } as Record<string, unknown>)),
  save: vi.fn(async () => ({})),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, settings: m.settings, saveSettings: m.save } }
})

import { NeighboursSetting } from './NeighboursSetting'
import { clearShared } from '@/lib/refresh'

beforeEach(() => {
  clearShared()
  m.save.mockClear()
})

describe('Settings → Sessions in one repository', () => {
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
})
