import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'

const given = vi.hoisted(() => vi.fn())
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, teamGiven: given } }
})

import { noteStatus, resetStatusSeen } from '@/lib/teamsSeen'
import { TeamRulesGiven } from './TeamRulesGiven'

describe('the team rules a session started with', () => {
  beforeEach(() => { noteStatus({ teams: {} }) })
  afterEach(() => { cleanup(); vi.clearAllMocks(); resetStatusSeen() })

  it('asks nothing on a computer in no team', () => {
    resetStatusSeen()
    noteStatus({})
    render(<TeamRulesGiven sessionId="s1" />)
    expect(given).not.toHaveBeenCalled()
  })

  it('counts them, opens to their words, and says what changed since', async () => {
    given.mockResolvedValue({ team: 'Platform', at: 1, left: 2, rules: [
      { title: 'Tests', text: 'Run make test.', state: 'same' },
      { title: 'Commits', state: 'changed' },
      { title: 'Old', state: 'gone' },
    ] })
    render(<TeamRulesGiven sessionId="s1" />)
    const row = await screen.findByRole('button', { name: /Started with 3 team rules from Platform/ })
    expect(screen.queryByText('Run make test.')).toBeNull()
    fireEvent.click(row)
    expect(screen.getByText('Run make test.')).toBeInTheDocument()
    expect(screen.getByText(/Edited since/)).toBeInTheDocument()
    expect(screen.getByText('Deleted since.')).toBeInTheDocument()
    expect(screen.getByText(/2 more did not fit/)).toBeInTheDocument()
  })

  it('shows nothing for a session given none', async () => {
    given.mockResolvedValue({ team: 'Platform', at: 0, left: 0, rules: [] })
    const { container } = render(<TeamRulesGiven sessionId="s1" />)
    await vi.waitFor(() => expect(given).toHaveBeenCalled())
    expect(container.innerHTML).toBe('')
  })
})
