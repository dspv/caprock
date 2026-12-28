/**
 * The line for a Claude Team seat at the foot of Plan limits: only for such a
 * seat, only where Now asks for it, never on a Teams computer or a paired
 * device, a counted link, and *Hide* is 90 days that answer no strip.
 */
import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { onCodexSeat, onTeamSeat, TeamSeatLine } from './TeamSeatLine'
import { PlanLimitsPanel } from './PlanLimits'
import { api, type Settings, type Subscription, type SubscriptionsResponse } from '@/lib/api'
import { onAnswer, promptAt, resetPrompts } from '@/lib/prompts'
import { TEAMS_CODEX_SEAT_URL, TEAMS_SEAT_URL } from '@/lib/nudges'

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

const codex = (over: Partial<Subscription> = {}): Subscription => sub({ id: 'cx', agent: 'codex', label: 'Codex', ...over })

describe('onCodexSeat', () => {
  it.each(['ChatGPT Business', 'ChatGPT Enterprise'])('%s, by the report or by the sign-in’s own plan', (label) => {
    expect(onCodexSeat([codex({ suggested_plan: label })])).toBe(true)
    expect(onCodexSeat([codex({ plan: { kind: 'flat', label } })])).toBe(true)
  })

  it('is not one for ChatGPT Plus, a Claude sign-in, a signed-out one or the main plan', () => {
    expect(onCodexSeat([codex({ suggested_plan: 'ChatGPT Plus' })])).toBe(false)
    expect(onCodexSeat([sub({ suggested_plan: 'ChatGPT Business' })])).toBe(false)
    expect(onCodexSeat([codex({ suggested_plan: 'ChatGPT Business', signed_in: false })])).toBe(false)
    expect(onCodexSeat([codex()])).toBe(false)
  })
})

describe('TeamSeatLine for Codex', () => {
  const open = () => vi.spyOn(window, 'open').mockReturnValue(null)
  const draw = (all: Subscription[], plan?: Settings) =>
    render(<TeamSeatLine all={all} plan={plan} enrolled={false} now={NOW} />)

  it.each(['ChatGPT Business', 'ChatGPT Enterprise'])('shows for a %s seat, with its own ref', (label) => {
    const o = open()
    const { container } = draw([codex({ suggested_plan: label })])
    expect(container.textContent).toContain("These limits are yours alone. Caprock for Teams adds up the whole team's agent cost.")
    fireEvent.click(screen.getByRole('button', { name: 'Free for up to 5 developers' }))
    expect(TEAMS_CODEX_SEAT_URL).toBe('https://caprock.dev/teams/?ref=codex-seat#pricing')
    expect(o).toHaveBeenCalledWith(TEAMS_CODEX_SEAT_URL, '_blank', 'noopener')
  })

  it('says nothing for a Codex Plus sign-in', () => {
    expect(draw([codex({ suggested_plan: 'ChatGPT Plus' })]).container.textContent).toBe('')
  })

  it('keeps the Claude link when both are seats', () => {
    const o = open()
    draw([sub({ suggested_plan: 'Team Premium' }), codex({ suggested_plan: 'ChatGPT Business' })])
    fireEvent.click(screen.getByRole('button', { name: 'Free for up to 5 developers' }))
    expect(o).toHaveBeenCalledWith(TEAMS_SEAT_URL, '_blank', 'noopener')
  })

  it('hides with the same silence as the Claude seat line', () => {
    draw([codex({ suggested_plan: 'ChatGPT Business' })])
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(promptAt('teams-seat-hidden')).toBe(NOW)
  })
})

describe('TeamSeatLine', () => {
  const show = (over: { enrolled?: boolean; now?: number } = {}) =>
    render(<TeamSeatLine all={seat} plan={undefined} enrolled={false} now={NOW} {...over} />)

  it('says so, names no account, and opens the plans with its own ref', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const { container } = show()
    expect(container.textContent).toContain("These limits are yours alone. Caprock for Teams adds up the whole team's agent cost.")
    expect(container.textContent).not.toContain('ada')
    fireEvent.click(screen.getByRole('button', { name: 'Free for up to 5 developers' }))
    expect(TEAMS_SEAT_URL).toBe('https://caprock.dev/teams/?ref=team-seat#pricing')
    expect(open).toHaveBeenCalledWith(TEAMS_SEAT_URL, '_blank', 'noopener')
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
