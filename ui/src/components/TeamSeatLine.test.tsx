/**
 * The line for a Claude Team seat at the foot of Plan limits: only for such a
 * seat, only where Now asks for it, never on a Teams computer or a paired
 * device, a counted link, and *Hide* is 90 days that answer no strip.
 */
import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { onTeamSeat, TeamSeatLine } from './TeamSeatLine'
import { PlanLimitsPanel } from './PlanLimits'
import { api, type Settings, type Subscription, type SubscriptionsResponse } from '@/lib/api'
import { onAnswer, promptAt, resetPrompts } from '@/lib/prompts'
import { TEAMS_SEAT_URL } from '@/lib/nudges'

const NOW = Date.parse('2026-12-13T12:00:00Z')
const DAY = 24 * 60 * 60 * 1000

const sub = (over: Partial<Subscription> = {}): Subscription => ({
  id: 'default', agent: 'claude', label: 'Default', default: true, signed_in: true, account: 'ada@example.com',
  dir: '/x', login_command: '', windows: [], sessions_7d: 0, cost_7d_usd: 0, running: 0, ...over,
})
const chosen = (label: string): Settings => ({ plan_kind: 'flat', plan_label: label, plan_usd_per_month: 25 } as Settings)
const seat = [sub({ suggested_plan: 'Team Premium' })]

beforeEach(() => { resetPrompts(); localStorage.clear(); vi.restoreAllMocks() })

describe('onTeamSeat', () => {
  it.each(['Team Standard', 'Team Premium'])('%s, by the report or by the person’s choice', (label) => {
    expect(onTeamSeat([sub({ suggested_plan: label })], undefined)).toBe(true)
    expect(onTeamSeat([sub()], chosen(label))).toBe(true)
    expect(onTeamSeat([sub(), sub({ id: 'b', default: false, plan: { kind: 'flat', label } })], undefined)).toBe(true)
  })

  it('is not one for other plans, an unknown one, or Codex', () => {
    for (const label of ['Pro', 'Max', 'Ultra', 'plan']) {
      expect(onTeamSeat([sub({ suggested_plan: label })], chosen(label))).toBe(false)
    }
    expect(onTeamSeat([sub()], { plan_kind: 'metered', plan_label: 'API / Bedrock' } as Settings)).toBe(false)
    expect(onTeamSeat([sub()], undefined)).toBe(false)
    expect(onTeamSeat([sub({ agent: 'codex', suggested_plan: 'Team Premium' })], chosen('Team Premium'))).toBe(false)
    expect(onTeamSeat([sub({ signed_in: false })], chosen('Team Premium'))).toBe(false)
    // The main plan is the own sign-in's, not an added one's.
    expect(onTeamSeat([sub({ id: 'b', default: false })], chosen('Team Premium'))).toBe(false)
  })
})

describe('TeamSeatLine', () => {
  const show = (over: { enrolled?: boolean; several?: boolean; now?: number } = {}) =>
    render(<TeamSeatLine all={seat} plan={undefined} several={false} enrolled={false} now={NOW} {...over} />)

  it('says so, names no account, and opens the plans with its own ref', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const { container } = show()
    expect(container.textContent).toContain("You are on a Claude Team seat. These limits are your sign-in's alone. Caprock for Teams adds up what every developer's agents cost, on a server your team runs.")
    expect(container.textContent).not.toContain('ada')
    fireEvent.click(screen.getByRole('button', { name: 'Free for up to 5 developers' }))
    expect(TEAMS_SEAT_URL).toBe('https://caprock.dev/teams/?ref=team-seat#pricing')
    expect(open).toHaveBeenCalledWith(TEAMS_SEAT_URL, '_blank', 'noopener')
  })

  it('speaks of sign-ins when the panel shows more than one', () => {
    expect(show({ several: true }).container.textContent).toContain("These limits are your own sign-ins' alone.")
  })

  it('says nothing on a computer in a Teams server, or before that is known', () => {
    expect(show({ enrolled: true }).container.textContent).toBe('')
  })

  it('says nothing on a paired device', () => {
    localStorage.setItem('caprock.device.token', 't')
    expect(show().container.textContent).toBe('')
  })

  it('hides for 90 days, as a note that answers no strip', () => {
    const answers: string[] = []
    const off = onAnswer((kind) => { answers.push(kind) })
    const first = show()
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(promptAt('teams-seat-hidden')).toBe(NOW)
    expect(answers).toEqual([])
    off()
    first.unmount()
    const later = show({ now: NOW + 89 * DAY })
    expect(later.container.textContent).toBe('')
    later.unmount()
    expect(show({ now: NOW + 90 * DAY }).container.textContent).not.toBe('')
  })
})

describe('in Plan limits', () => {
  const limits = { seven_day: { used_percentage: 20, resets_at: NOW / 1000 + 3600 } }
  const answer = () => vi.spyOn(api, 'subscriptions').mockResolvedValue(
    { agents: [{ agent: 'claude', label: 'Claude Code', installed: true, subscriptions: seat }] } as SubscriptionsResponse)

  it('stands at the foot where asked for, and nowhere else', async () => {
    answer()
    const now = render(<PlanLimitsPanel limits={limits} codex={undefined} now={NOW} seatLine={{ enrolled: false }} />)
    expect(await screen.findByRole('button', { name: 'Free for up to 5 developers' })).toBeTruthy()
    now.unmount()
    // As Cost draws it.
    render(<PlanLimitsPanel limits={limits} codex={undefined} now={NOW} />)
    await Promise.resolve()
    expect(screen.queryByRole('button', { name: 'Free for up to 5 developers' })).toBeNull()
  })

  it('needs Claude’s own figures on the panel', async () => {
    answer()
    render(<PlanLimitsPanel limits={undefined} codex={limits} now={NOW} seatLine={{ enrolled: false }} />)
    await new Promise((r) => setTimeout(r, 0))
    expect(screen.queryByRole('button', { name: 'Free for up to 5 developers' })).toBeNull()
  })
})
