import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ProjectTeam } from './ProjectTeam'
import { cleanTeam, taskHint, teamProblem, type TeamView } from '@/lib/projectTeam'
import type { Project } from '@/lib/projects'

const m = vi.hoisted(() => ({ get: vi.fn(), set: vi.fn(), task: vi.fn() }))
vi.mock('@/lib/projectTeam', async (orig) => {
  const actual = await orig<typeof import('@/lib/projectTeam')>()
  return { ...actual, projectTeamApi: { get: m.get, set: m.set, task: m.task } }
})
vi.mock('@/components/AgentPicker', async (orig) => {
  const actual = await orig<typeof import('@/components/AgentPicker')>()
  const entries = [
    { id: 'claude', label: 'Claude Code', installed: true, ready: true, models: [], observed: true, prompt: true },
    { id: 'codex', label: 'Codex', installed: true, ready: true, models: [], observed: true, prompt: true },
    { id: 'gemini', label: 'Gemini CLI', installed: false, ready: false, models: [], observed: true, prompt: true },
  ]
  return { ...actual, useAgentCatalog: () => ({ entries, loaded: true, refresh: () => {} }) }
})

const project: Project = { id: '7', root: '/w/site', name: 'site', kind: 'folder' }
const label = (a: string) => ({ claude: 'Claude Code', codex: 'Codex' } as Record<string, string>)[a] ?? a
const filled: TeamView = {
  team: [{ agent: 'codex', role: 'data scraping, content', lead: false }, { agent: 'claude', role: 'landing pages and deploy', lead: true }],
  live: [],
}

beforeEach(() => {
  m.get.mockReset().mockResolvedValue({ team: [], live: [] })
  m.set.mockReset().mockImplementation(async (_id: string, team: TeamView['team']) => ({ team, live: [] }))
  m.task.mockReset().mockResolvedValue({ session_id: 's-lead', agent: 'claude', name: 'Claude Code (lead) · landing pages and deploy', kind: 'lead' })
})

describe('project team', () => {
  it('is one sentence and Set up a team when empty, and saves the rows typed', async () => {
    render(<ProjectTeam project={project} />)
    await screen.findByText(/every session in this project knows its part/)
    expect(screen.queryByText('Give the team a task')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Set up a team' }))
    // A first team is the installed agents, Claude Code first and the lead.
    expect((screen.getByLabelText('Agent 1') as HTMLSelectElement).value).toBe('claude')
    expect((screen.getByLabelText('Agent 2') as HTMLSelectElement).value).toBe('codex')
    fireEvent.change(screen.getByLabelText('What Claude Code is responsible for'), { target: { value: ' landing pages   and deploy ' } })
    fireEvent.change(screen.getByLabelText('What Codex is responsible for'), { target: { value: 'data scraping, content' } })
    fireEvent.click(screen.getByLabelText('Codex is the lead'))
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(m.set).toHaveBeenCalledWith('7', [
      { agent: 'claude', role: 'landing pages and deploy', lead: false },
      { agent: 'codex', role: 'data scraping, content', lead: true },
    ]))
    expect(await screen.findByText('Give the team a task')).toBeTruthy()
  })

  it('lists who does what, and a task starts the lead and opens it', async () => {
    m.get.mockResolvedValue(filled)
    const onOpen = vi.fn()
    render(<ProjectTeam project={project} onOpen={onOpen} />)
    const list = await screen.findByRole('list', { name: 'Who is responsible for what' })
    expect(list).toHaveTextContent('Codexdata scraping, content')
    expect(list).toHaveTextContent('Claude Codeleadlanding pages and deploy')
    expect(screen.getByText('Starts Claude Code, the lead; it starts Codex for its part.')).toBeTruthy()
    fireEvent.change(screen.getByLabelText('Give the team a task'), { target: { value: '  Ship the spring page.  ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Start' }))
    await waitFor(() => expect(m.task).toHaveBeenCalledWith('7', 'Ship the spring page.'))
    await waitFor(() => expect(onOpen).toHaveBeenCalledWith('s-lead', 'Claude Code (lead) · landing pages and deploy'))
    expect(screen.getByRole('status')).toHaveTextContent('Started Claude Code (lead) · landing pages and deploy.')
  })

  it('removes a row, refuses an agent twice, and shows what runs for the team', async () => {
    m.get.mockResolvedValue({ ...filled, live: [{ session_id: 's-2', agent: 'codex', role: 'content', kind: 'teammate', started_at: 1 }] })
    const onOpen = vi.fn()
    render(<ProjectTeam project={project} onOpen={onOpen} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Codex · content' }))
    expect(onOpen).toHaveBeenCalledWith('s-2', 'Codex · content')
    fireEvent.click(screen.getByRole('button', { name: 'Edit the team' }))
    fireEvent.click(screen.getByRole('button', { name: 'Remove Codex from the team' }))
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(m.set).toHaveBeenCalledWith('7', [{ agent: 'claude', role: 'landing pages and deploy', lead: true }]))
  })

  it('asks nothing for a project that is not listed', () => {
    const { container } = render(<ProjectTeam project={{ ...project, id: 'dir:/w/site' }} />)
    expect(m.get).not.toHaveBeenCalled()
    expect(container.querySelector('[data-project-team]')).toBeNull()
  })

  it('stays away on a daemon without teams', async () => {
    m.get.mockRejectedValue(new Error('not supported'))
    const { container } = render(<ProjectTeam project={project} />)
    await waitFor(() => expect(m.get).toHaveBeenCalled())
    expect(container.querySelector('[data-project-team]')).toBeNull()
  })
})

describe('team rules', () => {
  it('keeps one lead, the first when none is marked, and drops empty rows', () => {
    expect(cleanTeam([{ agent: 'codex', role: ' a  b ', lead: false }, { agent: '', role: 'x', lead: true }, { agent: 'claude', role: '', lead: false }]))
      .toEqual([{ agent: 'codex', role: 'a b', lead: true }, { agent: 'claude', role: '', lead: false }])
  })
  it('names an agent on the team twice', () => {
    expect(teamProblem([{ agent: 'codex', role: '', lead: true }, { agent: 'codex', role: '', lead: false }], label)).toMatch(/Codex is on the team twice/)
    expect(teamProblem(filled.team, label)).toBe('')
  })
  it('says who starts', () => {
    expect(taskHint([{ agent: 'claude', role: '', lead: true }], label)).toBe('Starts Claude Code with the task.')
    expect(taskHint([], label)).toBe('')
  })
})
