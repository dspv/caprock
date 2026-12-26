/**
 * The line under the Pipeline's pull request list: only where a teammate's
 * rows have no cost, never on a Teams computer or a paired device, a counted
 * link, and *Hide* is 90 days that answer no strip.
 */
import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { TeamPRsLine, teammateWithoutCost } from './TeamPRsLine'
import { api } from '@/lib/api'
import { onAnswer, promptAt, resetPrompts } from '@/lib/prompts'
import { TEAMS_PRS_URL } from '@/lib/nudges'
import type { PRSpend } from '@/lib/prboard'
import { noteStatus, resetStatusSeen } from '@/lib/teamsSeen'

const NOW = Date.parse('2026-12-13T12:00:00Z')
const DAY = 24 * 60 * 60 * 1000

const spend = (sessions: number): PRSpend => ({ cost_usd: sessions * 2, sessions, live: 0, agents: [] } as unknown as PRSpend)
const paid = (author: string) => ({ author, spend: spend(1) })
const bare = (author: string) => ({ author, spend: spend(0) })
const TEAM = [paid('ada'), bare('grace')]

beforeEach(() => { resetPrompts(); resetStatusSeen(); localStorage.clear(); vi.restoreAllMocks(); vi.unstubAllGlobals() })

describe('teammateWithoutCost', () => {
  it('needs two people, one of them with no cost, and some cost', () => {
    expect(teammateWithoutCost(TEAM)).toBe(true)
    // A cloud agent's pull request has no cost for a reason of its own.
    expect(teammateWithoutCost([paid('ada'), { ...bare('grace'), cloud_agent: 'cursor' }])).toBe(false)
    expect(teammateWithoutCost([paid('ada'), bare('ada')])).toBe(false)
    expect(teammateWithoutCost([paid('ada'), bare('dependabot[bot]'), bare('Copilot')])).toBe(false)
    expect(teammateWithoutCost([paid('ada'), paid('grace'), bare('grace')])).toBe(false)
    expect(teammateWithoutCost([bare('ada'), bare('grace')])).toBe(false)
  })

  it('takes no dash on a row that was never priced for a missing session', () => {
    expect(teammateWithoutCost([paid('ada'), { author: 'grace' }])).toBe(false)
  })
})

describe('TeamPRsLine', () => {
  const text = () => document.body.textContent ?? ''

  it('says why, claims nothing about the teammate, and opens the plans with its own ref', () => {
    noteStatus({})
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    render(<TeamPRsLine rows={TEAM} now={NOW} />)
    expect(text()).toContain('A dash: no agent cost on this computer. Caprock for Teams adds up the whole team\'s.')
    expect(text()).not.toMatch(/grace|ada|\$\d/)
    fireEvent.click(screen.getByRole('button', { name: 'Free for up to 5 developers' }))
    expect(TEAMS_PRS_URL).toBe('https://caprock.dev/teams/?ref=team-prs#pricing')
    expect(open).toHaveBeenCalledWith(TEAMS_PRS_URL, '_blank', 'noopener')
  })

  it('says nothing until a status is read, or on a computer in a Teams server', () => {
    const unread = render(<TeamPRsLine rows={TEAM} now={NOW} />)
    expect(unread.container.textContent).toBe('')
    unread.unmount()
    noteStatus({ teams: { url: 'x' } })
    expect(render(<TeamPRsLine rows={TEAM} now={NOW} />).container.textContent).toBe('')
  })

  it('learns the status from the answer the page reads anyway', async () => {
    const fetched = vi.fn(async () => new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetched)
    await api.status()
    render(<TeamPRsLine rows={TEAM} now={NOW} />)
    expect(screen.getByRole('button', { name: 'Hide' })).toBeTruthy()
    expect(fetched).toHaveBeenCalledTimes(1)
  })

  it('says nothing on a paired device', () => {
    noteStatus({})
    localStorage.setItem('caprock.device.token', 't')
    const { container } = render(<TeamPRsLine rows={TEAM} now={NOW} />)
    expect(container.textContent).toBe('')
  })

  it('hides for 90 days, as a note that answers no strip', () => {
    noteStatus({})
    const answers: string[] = []
    const off = onAnswer((kind) => { answers.push(kind) })
    const { unmount } = render(<TeamPRsLine rows={TEAM} now={NOW} />)
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(promptAt('teams-prs-hidden')).toBe(NOW)
    expect(answers).toEqual([])
    off()
    unmount()
    const later = render(<TeamPRsLine rows={TEAM} now={NOW + 89 * DAY} />)
    expect(later.container.textContent).toBe('')
    later.unmount()
    render(<TeamPRsLine rows={TEAM} now={NOW + 90 * DAY} />)
    expect(screen.getByRole('button', { name: 'Hide' })).toBeTruthy()
  })
})
