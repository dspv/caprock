/**
 * The plan-limits panel used to render only when there was window state to
 * show, so the one screen that could explain why a user has no limits showed
 * nothing at all — the same shape as the spawn button that hid the dialog
 * explaining itself.
 */
import { render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { Settings, Summary } from '@/lib/api'
import { PANEL_FOLDS_KEY, resetPanelFolds } from '@/components/ui'

const state = vi.hoisted(() => ({ summary: undefined as Partial<Summary> | undefined }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      summary: async () => state.summary as Summary,
      daily: async () => [],
      settings: async () => ({ update_checks: false, plan_kind: 'flat', plan_label: 'Max 20×', plan_usd_per_month: 200 }) as Settings,
    },
  }
})

import { CostScreen } from './Cost'

const summary = (over: Partial<Summary> = {}): Partial<Summary> => ({
  range: '30d', from_ms: 0, sessions: 1, active_sessions: 0, turns: 10, tool_calls: 0,
  tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 100,
  models: [], projects: [], pricing_version: '2026-08-01', throttles: 0,
  savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
  burn: { window_min: 5, usd_per_hour: 0, tokens_per_min: 0, turns: 0 },
  ...over,
})

describe('plan limits panel', () => {
  it('says where limits come from when there are none', async () => {
    state.summary = summary({ rate_limits: undefined })
    render(<CostScreen />)
    await waitFor(() => expect(screen.getByText('Plan limits')).toBeInTheDocument())
    // Vanishing taught the user nothing. The empty state has to name the thing
    // that produces the data, or "I could not find plan limits" is the only
    // possible outcome.
    expect(document.body.textContent).toMatch(/status line/i)
    expect(document.body.textContent).toMatch(/caprock statusline/)
  })

  it('opens a folded panel when a link lands on the limits', async () => {
    // The sidebar's plan bar links to #/cost?section=limits; a fold the user
    // set once left them on a closed row under the Teams offer (2026-11-29).
    localStorage.setItem(PANEL_FOLDS_KEY, JSON.stringify(['plan-limits']))
    resetPanelFolds()
    state.summary = summary({
      rate_limits: { seven_day: { used_percentage: 77, resets_at: 0 } },
    })
    render(<CostScreen section="limits" />)
    await waitFor(() => expect(screen.getByText(/Your plan's limits/)).toBeInTheDocument())
    expect(JSON.parse(localStorage.getItem(PANEL_FOLDS_KEY) ?? '[]')).not.toContain('plan-limits')
    localStorage.removeItem(PANEL_FOLDS_KEY)
    resetPanelFolds()
  })

  it('shows the windows when there is state', async () => {
    state.summary = summary({
      rate_limits: { five_hour: { used_percentage: 24, resets_at: 0 }, seven_day: { used_percentage: 27, resets_at: 0 } },
    })
    render(<CostScreen />)
    await waitFor(() => expect(screen.getByText('24%')).toBeInTheDocument())
    expect(screen.getByText('27%')).toBeTruthy()
    // Without Codex the panel carries no agent headings.
    expect(screen.queryByText('Codex')).toBeNull()
  })

  it("shows Codex's windows under its own name, with when Codex wrote them", async () => {
    const now = Date.now()
    state.summary = summary({
      rate_limits: { five_hour: { used_percentage: 24, resets_at: 0 } },
      // A prolite plan: weekly window only.
      codex_rate_limits: { seven_day: { used_percentage: 5, resets_at: Math.floor(now / 1000) + 2 * 86400, observed_at: now - 60_000 } },
    })
    render(<CostScreen />)
    await waitFor(() => expect(screen.getByText('Codex')).toBeInTheDocument())
    // The Claude heading names the plan the user picked, or says Claude Code.
    expect(screen.getByText(/^Claude (Code|Pro|Max)(?! work)/)).toBeTruthy()
    expect(screen.getByText('5%')).toBeTruthy()
    expect(screen.getByText('24%')).toBeTruthy()
    expect(document.body.textContent).toMatch(/as of /)
    // Both cards keep both windows; the one Codex did not report says so.
    expect(screen.getAllByText('5 hours')).toHaveLength(2)
    expect(screen.getByText('not reported by Codex')).toBeTruthy()
    // The Codex caveat lives behind "more", and on hover.
    expect(screen.getByTitle(/never forecast/)).toBeTruthy()
  })
})
