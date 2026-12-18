import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({ tasks: vi.fn(), issue: vi.fn(), conversation: vi.fn(), projects: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, omiTasks: m.tasks, omiTaskIssue: m.issue, omiConversation: m.conversation } }
})
vi.mock('@/lib/projects', async (orig) => {
  const actual = await orig<typeof import('@/lib/projects')>()
  return { ...actual, projectsApi: { ...actual.projectsApi, list: m.projects } }
})
import { OmiConversationBody } from './OmiConversation'
import { OmiTasks } from './OmiTasks'

const roof = { id: 7, description: 'Call the roofer back', completed: false, created_at: 1 }

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('to-dos from Omi', () => {
  it('draws nothing while there are none', async () => {
    m.tasks.mockResolvedValue({ tasks: [] })
    const { container } = render(<OmiTasks now={2} />)
    await waitFor(() => expect(m.tasks).toHaveBeenCalled())
    expect(container).toBeEmptyDOMElement()
  })

  it('makes an issue only on Create, in the repository chosen, with what the form shows', async () => {
    m.tasks.mockResolvedValue({ tasks: [roof, { id: 8, description: 'Buy milk', completed: true }] })
    m.projects.mockResolvedValue([
      { id: '3', name: 'acme', root: '/a', kind: 'repo', remote_url: 'git@github.com:ada/acme.git' },
      { id: '4', name: 'lab', root: '/l', kind: 'repo', remote_url: 'https://gitlab.com/ada/lab.git' },
    ])
    m.issue.mockResolvedValue({ ...roof, issue: { repo: 'ada/acme', number: 12, url: 'https://github.com/ada/acme/issues/12' } })
    render(<OmiTasks now={2} />)
    fireEvent.click(await screen.findByText('To-dos from Omi'))
    expect(screen.queryByText('Buy milk')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Make a GitHub issue' }))
    const create = screen.getByRole('button', { name: 'Create the issue' })
    expect(await screen.findByRole('option', { name: 'ada/acme' })).toBeTruthy()
    expect(screen.queryByRole('option', { name: 'ada/lab' })).toBeNull()
    expect(create).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Repository'), { target: { value: '3' } })
    fireEvent.change(screen.getByLabelText('Issue title'), { target: { value: 'Call the roofer' } })
    expect(m.issue).not.toHaveBeenCalled()
    fireEvent.click(create)
    await waitFor(() => expect(m.issue).toHaveBeenCalledWith(7, { project_id: 3, title: 'Call the roofer', body: '' }))
    expect(await screen.findByRole('link', { name: 'ada/acme #12' })).toHaveAttribute('href', 'https://github.com/ada/acme/issues/12')
    expect(screen.queryByRole('button', { name: 'Make a GitHub issue' })).toBeNull()
  })
})

describe('an Omi conversation', () => {
  it('reads what was said only when asked, page by page', async () => {
    m.conversation.mockImplementation((_: number, transcript: boolean, cursor?: string) => Promise.resolve({
      title: 'Trip', overview: 'The whole summary of the trip', transcript: !transcript ? '' : cursor ? 'second page' : 'first page', next_cursor: transcript && !cursor ? 'p2' : undefined,
    }))
    render(<OmiConversationBody memory={5} shown="The whole" />)
    expect(await screen.findByText('The whole summary of the trip')).toBeTruthy()
    expect(m.conversation).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: 'Show what was said' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Read on' }))
    await waitFor(() => expect(document.querySelector('[data-omi-transcript]')?.textContent).toBe('first page\nsecond page'))
    expect(m.conversation).toHaveBeenLastCalledWith(5, true, 'p2')
    expect(screen.queryByRole('button', { name: 'Read on' })).toBeNull()
  })
})
