/**
 * The quiet Teams line at the foot of Cost: after seven days with spend, never
 * on a computer already in a Teams server, no price, a counted link to the
 * page's trial, and *Hide* is 90 days that answer no strip.
 */
import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { TeamsTrialLine } from './TeamsTrialLine'
import { onAnswer, promptAt, resetPrompts } from '@/lib/prompts'
import { teamsLineEligible, TEAMS_TRIAL_URL } from '@/lib/nudges'

const NOW = Date.parse('2026-12-10T12:00:00Z')
const DAY = 24 * 60 * 60 * 1000

beforeEach(() => { resetPrompts(); vi.restoreAllMocks() })

describe('teamsLineEligible', () => {
  it('needs seven days with spend and no Teams server', () => {
    expect(teamsLineEligible(6, false)).toBe(false)
    expect(teamsLineEligible(7, false)).toBe(true)
    expect(teamsLineEligible(30, true)).toBe(false)
  })
})

describe('TeamsTrialLine', () => {
  it('asks, quotes no price, and opens the trial with its own ref', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    render(<TeamsTrialLine daysWithSpend={8} enrolled={false} now={NOW} />)
    const text = document.body.textContent ?? ''
    expect(text).toMatch(/^Working in a team\?/)
    expect(text).toMatch(/Claude Code, Codex and OpenCode cost by repository and branch/)
    expect(text).not.toMatch(/\$\d|per seat|per pull request|per PR|founder|pilot|coming soon|beta/i)
    fireEvent.click(screen.getByRole('button', { name: /Free for up to 5 developers/ }))
    expect(TEAMS_TRIAL_URL).toBe('https://caprock.dev/teams/?ref=app-cost#pricing')
    expect(open).toHaveBeenCalledWith(TEAMS_TRIAL_URL, '_blank', 'noopener')
  })

  it('says nothing before real use, or on a computer in a Teams server', () => {
    const early = render(<TeamsTrialLine daysWithSpend={6} enrolled={false} now={NOW} />)
    expect(early.container.textContent).toBe('')
    early.unmount()
    const joined = render(<TeamsTrialLine daysWithSpend={20} enrolled now={NOW} />)
    expect(joined.container.textContent).toBe('')
  })

  it('hides for 90 days, as a note that answers no strip', () => {
    const answers: string[] = []
    const off = onAnswer((kind) => { answers.push(kind) })
    const { unmount } = render(<TeamsTrialLine daysWithSpend={8} enrolled={false} now={NOW} />)
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(promptAt('teams-line-hidden')).toBe(NOW)
    expect(answers).toEqual([])
    off()
    unmount()
    const later = render(<TeamsTrialLine daysWithSpend={8} enrolled={false} now={NOW + 89 * DAY} />)
    expect(later.container.textContent).toBe('')
    later.unmount()
    render(<TeamsTrialLine daysWithSpend={8} enrolled={false} now={NOW + 90 * DAY} />)
    expect(screen.getByText('Working in a team?')).toBeTruthy()
  })
})
