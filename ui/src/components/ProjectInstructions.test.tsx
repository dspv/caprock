import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ProjectInstructions } from './ProjectInstructions'
import type { InstructionsDraft, Project } from '@/lib/projects'

const m = vi.hoisted(() => ({ patch: vi.fn(), read: vi.fn(), draft: vi.fn(), pending: vi.fn(), dismiss: vi.fn() }))
vi.mock('@/lib/projects', async (orig) => {
  const actual = await orig<typeof import('@/lib/projects')>()
  return {
    ...actual,
    projectsApi: { ...actual.projectsApi, patch: m.patch, draftInstructions: m.draft, pendingInstructions: m.pending, dismissInstructions: m.dismiss },
  }
})
vi.mock('@/lib/files', async (orig) => {
  const actual = await orig<typeof import('@/lib/files')>()
  return { ...actual, filesApi: { ...actual.filesApi, read: m.read } }
})

const project: Project = { id: '7', root: '/r', name: 'api', kind: 'repo', defaults: { model: 'claude-opus-5-5' } }

beforeEach(() => {
  m.read.mockReset().mockImplementation(async (_ref: unknown, path: string) => ({ path, size: 1, text: `text of ${path}`, lang: 'markdown' }))
  m.patch.mockReset().mockImplementation(async (id: string, p: Partial<Project>) => ({ ...project, id, ...p }))
  m.draft.mockReset()
  m.pending.mockReset().mockResolvedValue({ draft: null, running: false })
  m.dismiss.mockReset().mockResolvedValue(undefined)
})

const drafted = (over: Partial<InstructionsDraft> = {}): InstructionsDraft => ({
  text: '- Answer in English.\n- Use make test, never go test alone.',
  reasons: ['Added make test — decision #12'],
  drafted: true,
  base: '- Answer in English.',
  reader: 'claude',
  usage: true,
  tokens_in: 5000,
  tokens_out: 210,
  cost_reported: true,
  cost_usd: 0.0041,
  ...over,
})

describe('project instructions', () => {
  it('says there are none, and saves new ones keeping the other defaults', async () => {
    render(<ProjectInstructions project={project} />)
    expect(screen.getByLabelText('Project instructions state')).toHaveTextContent('None')
    expect(screen.getByText(/set them once, and every new session here starts with them/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Add project instructions' }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Project instructions' }), { target: { value: '  Use the Makefile.  ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(m.patch).toHaveBeenCalledWith('7', { defaults: { model: 'claude-opus-5-5', system_prompt: 'Use the Makefile.' } }))
  })

  it('shows what is set, and clearing it removes only the instructions', async () => {
    render(<ProjectInstructions project={{ ...project, defaults: { model: 'x', system_prompt: 'Answer in English.' } }} />)
    expect(screen.getByText('Answer in English.')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Edit project instructions' }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Project instructions' }), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(m.patch).toHaveBeenCalledWith('7', { defaults: { model: 'x' } }))
  })

  it('says at a glance whether instructions are set, and shows them whole on a click', () => {
    render(<ProjectInstructions project={{ ...project, defaults: { system_prompt: 'One.\nTwo.\nThree.' } }} />)
    expect(screen.getByLabelText('Project instructions state')).toHaveTextContent('Set · 3 lines')
    fireEvent.click(screen.getByRole('button', { name: 'Show project instructions' }))
    expect(screen.getByLabelText('Project instructions text')).toHaveTextContent('One. Two. Three.')
  })

  it('names the repository’s own files and reads one on a click, a member’s included', async () => {
    render(<ProjectInstructions project={{ ...project, instruction_files: ['CLAUDE.md', 'web/AGENTS.md'] }} />)
    expect(screen.getByLabelText('Project instructions state')).toHaveTextContent('None')
    expect(screen.getByLabelText('Repository instruction files')).toHaveTextContent('CLAUDE.md · AGENTS.md in web')
    fireEvent.click(screen.getByRole('button', { name: 'Show the repository’s files' }))
    expect(await screen.findByLabelText('CLAUDE.md text')).toHaveTextContent('text of CLAUDE.md')
    expect(m.read).toHaveBeenCalledWith({ projectId: '7', worktree: '' }, 'CLAUDE.md')
    fireEvent.click(screen.getByRole('tab', { name: 'web/AGENTS.md' }))
    expect(await screen.findByLabelText('web/AGENTS.md text')).toHaveTextContent('text of web/AGENTS.md')
  })

  it('says when the repository has none, and when the agent takes none of Caprock’s', () => {
    render(<ProjectInstructions project={project} agent="gemini" />)
    expect(screen.getByLabelText('Repository instruction files')).toHaveTextContent('no CLAUDE.md or AGENTS.md')
    expect(screen.getByText(/Not given to this agent/)).toBeTruthy()
  })

  it('compact (New agent) is two one-line rows under What the agent reads first, the explanations as hover text', () => {
    render(<ProjectInstructions project={{ ...project, instruction_files: ['CLAUDE.md', 'AGENTS.md'] }} compact />)
    expect(screen.getByText('What the agent reads first')).toBeTruthy()
    expect(screen.getByText('from Caprock, for this project only')).toBeTruthy()
    expect(screen.getByLabelText('Project instructions state')).toHaveTextContent('none yet')
    const write = screen.getByRole('button', { name: 'Write project instructions' })
    expect(write).toHaveTextContent('Write')
    expect(write.title).toMatch(/set them once/)
    expect(screen.getByRole('button', { name: 'Draft project instructions with 2nd Brain' })).toHaveTextContent('Draft for me')
    expect(screen.getByText('Repository files')).toBeTruthy()
    expect(screen.getByLabelText('Repository instruction files')).toHaveTextContent('CLAUDE.md · AGENTS.md')
    expect(screen.getByRole('button', { name: 'Show the repository’s files' }).title).toMatch(/Read by the agents themselves/)
    expect(screen.queryByText(/set them once/)).toBeNull()
    expect(screen.queryByText('Read by the agents themselves, whoever starts them')).toBeNull()
  })

  it('compact keeps Suggest updates inside Write and the draft review, not as a line of its own', async () => {
    m.draft.mockResolvedValue(drafted())
    render(<ProjectInstructions project={project} compact />)
    expect(screen.queryByRole('checkbox', { name: 'Suggest updates after new decisions' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Write project instructions' }))
    const box = screen.getByRole('checkbox', { name: 'Suggest updates after new decisions' })
    fireEvent.click(box)
    await waitFor(() => expect(m.patch).toHaveBeenCalledWith('7', { defaults: { model: 'claude-opus-5-5', suggest_instruction_updates: true } }))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('checkbox', { name: 'Suggest updates after new decisions' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Draft project instructions with 2nd Brain' }))
    await screen.findByRole('textbox', { name: 'Drafted project instructions' })
    expect(screen.getByRole('checkbox', { name: 'Suggest updates after new decisions' })).toBeTruthy()
  })

  it('compact still says when the agent takes none of Caprock’s', () => {
    render(<ProjectInstructions project={project} agent="gemini" compact />)
    expect(screen.getByText(/Not given to this agent/)).toBeTruthy()
  })
})

describe('drafted by 2nd Brain’s reader (ADR-122)', () => {
  const set = { ...project, defaults: { model: 'x', system_prompt: '- Answer in English.' } }

  it('offers Draft when there are none and Update when they are set', () => {
    const { unmount } = render(<ProjectInstructions project={project} />)
    expect(screen.getByRole('button', { name: 'Draft project instructions with 2nd Brain' })).toHaveTextContent('Draft')
    unmount()
    render(<ProjectInstructions project={set} />)
    expect(screen.getByRole('button', { name: 'Update project instructions with 2nd Brain' })).toHaveTextContent('Update')
  })

  it('says Drafting… with Cancel, and Cancel stops it on the daemon too', async () => {
    m.draft.mockImplementation((_id: string, signal: AbortSignal) => new Promise((_, reject) => signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))))
    render(<ProjectInstructions project={set} />)
    fireEvent.click(screen.getByRole('button', { name: 'Update project instructions with 2nd Brain' }))
    expect(await screen.findByText('Drafting…')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Update project instructions with 2nd Brain' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(m.dismiss).toHaveBeenCalledWith('7'))
    expect(screen.queryByText('Drafting…')).toBeNull()
    expect(screen.getByRole('button', { name: 'Update project instructions with 2nd Brain' })).toBeTruthy()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('opens the review — the draft, what changes, why, the reported cost — and saves only on Save', async () => {
    m.draft.mockResolvedValue(drafted())
    render(<ProjectInstructions project={set} />)
    fireEvent.click(screen.getByRole('button', { name: 'Update project instructions with 2nd Brain' }))
    const box = await screen.findByRole('textbox', { name: 'Drafted project instructions' })
    expect((box as HTMLTextAreaElement).value).toBe('- Answer in English.\n- Use make test, never go test alone.')
    expect(screen.getByText('1 added')).toBeTruthy()
    expect(screen.getByRole('list', { name: 'Changes against the instructions now' })).toHaveTextContent('Use make test, never go test alone.')
    expect(screen.getByRole('list', { name: 'Why' })).toHaveTextContent('Added make test — decision #12')
    expect(document.querySelector('[data-instructions-usage]')!.textContent).toBe('Claude Code · 5,210 tokens · $0.0041')
    expect(m.patch).not.toHaveBeenCalled()
    fireEvent.change(box, { target: { value: '- Answer in English.\n- Use make test.' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(m.patch).toHaveBeenCalledWith('7', { defaults: { model: 'x', system_prompt: '- Answer in English.\n- Use make test.' } }))
    await waitFor(() => expect(screen.queryByRole('textbox', { name: 'Drafted project instructions' })).toBeNull())
  })

  it('Discard drops the draft and saves nothing; a reader that reports no tokens shows none', async () => {
    m.draft.mockResolvedValue(drafted({ reader: 'cursor', usage: false, tokens_in: 0, tokens_out: 0, cost_reported: false, cost_usd: 0 }))
    render(<ProjectInstructions project={set} />)
    fireEvent.click(screen.getByRole('button', { name: 'Update project instructions with 2nd Brain' }))
    await screen.findByRole('textbox', { name: 'Drafted project instructions' })
    expect(document.querySelector('[data-instructions-usage]')!.textContent).toBe('Cursor')
    fireEvent.click(screen.getByRole('button', { name: 'Discard' }))
    await waitFor(() => expect(m.dismiss).toHaveBeenCalledWith('7'))
    expect(m.patch).not.toHaveBeenCalled()
    expect(screen.queryByRole('textbox', { name: 'Drafted project instructions' })).toBeNull()
  })

  it('without a reader says so and links to the setting; nothing is picked for the user', async () => {
    m.draft.mockResolvedValue({ text: '', reasons: [], drafted: false, why: 'no_reader', base: '' })
    render(<ProjectInstructions project={project} />)
    fireEvent.click(screen.getByRole('button', { name: 'Draft project instructions with 2nd Brain' }))
    expect(await screen.findByText(/No coding agent is set up/)).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Choose one' })).toHaveAttribute('href', '#/settings/brain')
    expect(m.patch).not.toHaveBeenCalled()
  })

  it('a suggestion waiting shows as Update suggested · Review and opens the same review', async () => {
    m.pending.mockResolvedValue({ draft: drafted({ auto: true }), running: false })
    render(<ProjectInstructions project={{ ...set, instructions_draft: 'ready' }} compact />)
    expect(await screen.findByText('Update suggested')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Review' }))
    expect(await screen.findByText('Suggested update')).toBeTruthy()
    expect(screen.getByRole('textbox', { name: 'Drafted project instructions' })).toBeTruthy()
    expect(m.patch).not.toHaveBeenCalled()
  })

  it('a draft the daemon is writing shows Drafting…', () => {
    render(<ProjectInstructions project={{ ...set, instructions_draft: 'drafting' }} />)
    expect(screen.getByText('Drafting…')).toBeTruthy()
  })

  it('the Suggest updates switch is off by default and saves with the other defaults', async () => {
    render(<ProjectInstructions project={set} />)
    const box = screen.getByRole('checkbox', { name: 'Suggest updates after new decisions' })
    expect(box).not.toBeChecked()
    fireEvent.click(box)
    await waitFor(() => expect(m.patch).toHaveBeenCalledWith('7', { defaults: { model: 'x', system_prompt: '- Answer in English.', suggest_instruction_updates: true } }))
  })
})
