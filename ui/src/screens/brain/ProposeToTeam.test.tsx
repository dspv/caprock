import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({ shared: vi.fn(), draft: vi.fn(), propose: vi.fn(), compare: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, teamShared: m.shared, teamDraft: m.draft, proposeToTeam: m.propose, teamCompare: m.compare } }
})

import type { TeamDraft, TeamShared } from '@/lib/api'
import { noteStatus, resetStatusSeen } from '@/lib/teamsSeen'
import { ProposeToTeam } from './ProposeToTeam'

const shared = (proposals: TeamShared['proposals'] = []): TeamShared => ({ team: 'Platform', receive: true, memories: [], proposals })
const draft: TeamDraft = {
  team: 'Platform', server: 'https://teams.example.com', kind: 'decision', title: 'Errors are 422', text: 'Validation errors return 422.',
  repo: 'https://github.com/ex/service', current: [{ id: 'old', kind: 'decision', title: 'Errors are 400', text: '', revision: 3, updated_at: 1 }],
}

describe('proposing a memory to the team', () => {
  beforeEach(() => {
    noteStatus({ teams: {} })
    m.shared.mockResolvedValue(shared())
    m.draft.mockResolvedValue(draft)
    m.propose.mockResolvedValue({})
    m.compare.mockResolvedValue({ found: [] })
  })
  afterEach(() => { cleanup(); vi.clearAllMocks(); resetStatusSeen() })

  it('is not there on a computer in no team, and asks nothing', () => {
    resetStatusSeen()
    noteStatus({})
    const { container } = render(<ProposeToTeam memory={4} />)
    expect(container.innerHTML).toBe('')
    expect(m.shared).not.toHaveBeenCalled()
  })

  it('shows every word first, sends nothing before Propose, then exactly what the form holds', async () => {
    render(<ProposeToTeam memory={4} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Propose to Platform…' }))
    const text = await screen.findByLabelText('Text for the team')
    expect((text as HTMLTextAreaElement).value).toBe('Validation errors return 422.')
    expect(screen.getByText(/https:\/\/teams\.example\.com/)).toBeTruthy()
    expect(m.propose).not.toHaveBeenCalled()
    fireEvent.change(text, { target: { value: 'They return 422.' } })
    fireEvent.change(screen.getByLabelText('Kind for the team'), { target: { value: 'convention' } })
    fireEvent.change(screen.getByLabelText('Where it applies'), { target: { value: 'all' } })
    fireEvent.change(screen.getByLabelText('The team memory it replaces'), { target: { value: 'old' } })
    fireEvent.click(screen.getByRole('button', { name: 'Propose' }))
    await waitFor(() => expect(m.propose).toHaveBeenCalledWith({
      memory: 4, kind: 'convention', title: 'Errors are 422', text: 'They return 422.', everywhere: true, supersedes: 'old', base: 3,
    }))
  })

  it('proposed again, it stands to replace the one of its name', async () => {
    m.draft.mockResolvedValue({ ...draft, title: 'Errors are 400' })
    render(<ProposeToTeam memory={4} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Propose to Platform…' }))
    expect((await screen.findByLabelText('The team memory it replaces') as HTMLSelectElement).value).toBe('old')
  })

  it('names the team memory it contradicts and sends that along, unless it replaces it', async () => {
    m.compare.mockResolvedValue({ found: [{ memory: 'old', title: 'Errors are 400', text: 'Every error is 400.', class: 'contradicts', reason: '422 against 400' }] })
    render(<ProposeToTeam memory={4} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Propose to Platform…' }))
    expect(await screen.findByText('422 against 400')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Propose' }))
    await waitFor(() => expect(m.propose).toHaveBeenCalledWith(expect.objectContaining({ conflicts: [{ memory: 'old', reason: '422 against 400' }] })))
    fireEvent.click(await screen.findByRole('button', { name: 'Propose to Platform…' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Replace it' }))
    expect(screen.queryByText('422 against 400')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Propose' }))
    await waitFor(() => expect(m.propose).toHaveBeenCalledTimes(2))
    expect(m.propose.mock.lastCall![0]).toMatchObject({ supersedes: 'old', base: 3 })
    expect(m.propose.mock.lastCall![0]).not.toHaveProperty('conflicts')
  })

  it('an update of a team memory is offered as its replacement; a failed comparison stops nothing', async () => {
    m.compare.mockResolvedValueOnce({ found: [{ memory: 'old', title: 'Errors are 400', text: '', class: 'updates' }] }).mockRejectedValueOnce(new Error('no'))
    render(<ProposeToTeam memory={4} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Propose to Platform…' }))
    await waitFor(() => expect(screen.getByLabelText<HTMLSelectElement>('The team memory it replaces').value).toBe('old'))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.click(screen.getByRole('button', { name: 'Propose to Platform…' }))
    await waitFor(() => expect(screen.queryByRole('status')).toBeNull())
    fireEvent.click(await screen.findByRole('button', { name: 'Propose' }))
    await waitFor(() => expect(m.propose).toHaveBeenCalledTimes(1))
  })

  it('says why a memory cannot go, and offers no form', async () => {
    m.draft.mockRejectedValue(new Error('It comes from a folder labelled Personal, and nothing from there goes to a team.'))
    render(<ProposeToTeam memory={4} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Propose to Platform…' }))
    expect((await screen.findByRole('alert')).textContent).toContain('labelled Personal')
    expect(screen.queryByLabelText('Text for the team')).toBeNull()
  })

  it('says it waits, and why one was not taken', async () => {
    m.shared.mockResolvedValue(shared([{ id: 'p', memory: 4, title: 'x', sent_at: Date.now(), state: 'pending' }]))
    render(<ProposeToTeam memory={4} />)
    expect(await screen.findByText(/waits for an answer/)).toBeTruthy()
    expect(screen.queryByRole('button')).toBeNull()
    cleanup()
    m.shared.mockResolvedValue(shared([{ id: 'p', memory: 4, title: 'x', sent_at: Date.now(), state: 'rejected', reason: 'only for tests' }]))
    render(<ProposeToTeam memory={4} />)
    expect(await screen.findByText(/not taken: only for tests/)).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Propose again…' })).toBeTruthy()
  })
})
