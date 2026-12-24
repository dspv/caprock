import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { CatalogEntry } from '@/lib/api'
import type { Project } from '@/lib/projects'

const catalog = vi.hoisted(() => ({ agents: [] as CatalogEntry[] }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, agentCatalog: async () => ({ agents: catalog.agents, home: '/h' }) } }
})

import { WorkHere } from './WorkHere'

const entry = (id: string, label: string, more: Partial<CatalogEntry> = {}): CatalogEntry =>
  ({ id, label, installed: true, ready: true, models: [], observed: true, prompt: true, ...more })

const project = { id: 'p1', name: 'zencreator', root: '/w/zencreator', kind: 'folder' } as unknown as Project

describe('Start an agent here', () => {
  beforeEach(() => {
    localStorage.clear()
    catalog.agents = [
      entry('claude', 'Claude Code'),
      entry('codex', 'Codex', { installed: false, ready: false, setup: { reason: 'not_installed', text: 'Codex is not installed on this machine.', command: 'npm install -g @openai/codex' } }),
    ]
  })
  afterEach(() => { vi.restoreAllMocks() })

  it('starts the default agent in the project with one click, and says what happens', async () => {
    const onStart = vi.fn(async () => {})
    render(<WorkHere project={project} onStart={onStart} onMore={() => {}} />)
    const start = screen.getByRole('button', { name: 'Start an agent here' })
    expect(start.getAttribute('title')).toBe('Start Claude Code in zencreator: a new session that reads and changes the files in /w/zencreator')
    expect(await screen.findByText(/Claude Code opens in a tab, working in this folder/)).toBeInTheDocument()
    fireEvent.click(start)
    expect(onStart).toHaveBeenCalledWith('claude')
    await waitFor(() => expect(start).toBeEnabled())
  })

  it('an agent that is not installed: why, Install, and no start that would fail', async () => {
    render(<WorkHere project={project} onStart={vi.fn(async () => {})} onMore={() => {}} />)
    const picker = await screen.findByLabelText<HTMLSelectElement>('Agent')
    await waitFor(() => expect(Array.from(picker.options).map((o) => o.textContent)).toEqual(['Claude Code', 'Codex · not installed']))
    fireEvent.change(picker, { target: { value: 'codex' } })
    expect(screen.getByText('Codex is not installed on this machine.')).toBeInTheDocument()
    expect(screen.getByText('Caprock runs the agents you install on this computer; it doesn’t include them.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Install' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Start an agent here' })).toBeDisabled()
  })

  it('Install runs the checklist’s install here and says it is running', async () => {
    const posts: unknown[] = []
    const real = globalThis.fetch
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      if (String(input) === '/v1/setup/run') {
        posts.push(JSON.parse(String(init?.body)))
        return new Response(JSON.stringify({ key: 'agent:codex', shell: 's', state: 'running', line: 'added 1 package', started_at: 1 }), { status: 200, headers: { 'Content-Type': 'application/json' } })
      }
      return real(input, init)
    })
    render(<WorkHere project={project} onStart={vi.fn(async () => {})} onMore={() => {}} />)
    const picker = await screen.findByLabelText<HTMLSelectElement>('Agent')
    await waitFor(() => expect(picker.options).toHaveLength(2))
    fireEvent.change(picker, { target: { value: 'codex' } })
    fireEvent.click(screen.getByRole('button', { name: 'Install' }))
    expect(await screen.findByRole('button', { name: 'Installing…' })).toBeDisabled()
    expect(posts).toEqual([{ step: 'agent', agent: 'codex' }])
    expect(screen.getByRole('status')).toHaveTextContent('Installing Codex in a terminal tab… added 1 package')
  })

  it('More options… opens the full sheet', () => {
    const onMore = vi.fn()
    render(<WorkHere project={project} onStart={vi.fn(async () => {})} onMore={onMore} />)
    fireEvent.click(screen.getByRole('button', { name: 'More options…' }))
    expect(onMore).toHaveBeenCalled()
  })
})
