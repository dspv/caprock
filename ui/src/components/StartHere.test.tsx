import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { FirstAgentHome, StartHereChecklist, useStartHere, useStartHereMark } from './StartHere'
import { hydratePrompts, isFreshInstall, notePrompt, promptAt, resetPrompts, resetPromptsHydrated } from '@/lib/prompts'
import { resetNudgeSlots, useNudgeSlot } from '@/lib/nudges'
import { projectsApi, type Project } from '@/lib/projects'
import type { SessionSummary } from '@/lib/api'

const h = vi.hoisted(() => ({
  sessions: [] as Partial<SessionSummary>[],
  devices: [] as unknown[],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      sessionsWithTotal: async () => ({ items: h.sessions, total: h.sessions.length }),
      pairState: async () => ({ devices: h.devices }),
    },
  }
})

function Mark() { useStartHereMark(); return null }
function State() {
  const s = useStartHere()
  return <span data-testid="state">{s.home ? 'home' : s.checklist ? 'checklist' : 'none'}</span>
}
function Holder({ id }: { id: 'first-question' | 'setup' }) {
  const mine = useNudgeSlot(id, true)
  return mine ? <span>{id} strip</span> : null
}

/** Lets the answers already given land: promise turns, not a clock (rule 13). */
async function settle() {
  for (let i = 0; i < 5; i++) await act(async () => { await Promise.resolve() })
}

const owned = (id: string, turns: number, status: SessionSummary['status'] = 'active') =>
  ({ session_id: id, owned: true, status, stats: { turns } } as unknown as SessionSummary)

beforeEach(() => {
  resetPrompts()
  resetPromptsHydrated()
  resetNudgeSlots()
  h.sessions = []
  h.devices = []
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  resetPrompts()
  resetPromptsHydrated()
  resetNudgeSlots()
})

describe('deciding the newcomer, once, on the first open', () => {
  it('a new install with no project and no session Caprock started is one', async () => {
    vi.spyOn(projectsApi, 'list').mockResolvedValue([])
    h.sessions = [{ session_id: 'mine-in-a-terminal', owned: false, status: 'active' }]
    act(() => hydratePrompts({}))
    render(<Mark />)
    await waitFor(() => expect(promptAt('start-here-new')).toBeGreaterThan(0))
  })

  it('an upgraded install never is: the daemon kept answers', async () => {
    const list = vi.spyOn(projectsApi, 'list').mockResolvedValue([])
    act(() => hydratePrompts({ 'star-done': 1 }))
    render(<Mark />)
    await settle()
    expect(list).not.toHaveBeenCalled()
    expect(promptAt('start-here-new')).toBeUndefined()
  })

  it('a new-looking install with a project, or a session Caprock started, is not one', async () => {
    const withProject = vi.spyOn(projectsApi, 'list').mockResolvedValue([{ id: '1', name: 'app', root: '/p/app' } as Project])
    act(() => hydratePrompts({}))
    render(<Mark />)
    await waitFor(() => expect(withProject).toHaveBeenCalled())
    await settle()
    expect(promptAt('start-here-new')).toBeUndefined()

    cleanup(); resetPrompts(); resetPromptsHydrated()
    const empty = vi.spyOn(projectsApi, 'list').mockResolvedValue([])
    h.sessions = [owned('spawned', 3, 'ended')]
    act(() => hydratePrompts({}))
    render(<Mark />)
    await waitFor(() => expect(empty).toHaveBeenCalled())
    await settle()
    expect(promptAt('start-here-new')).toBeUndefined()
  })

  it('notes nothing when the projects cannot be read (an older daemon)', async () => {
    const failing = vi.spyOn(projectsApi, 'list').mockRejectedValue(new Error('404'))
    act(() => hydratePrompts({}))
    render(<Mark />)
    await waitFor(() => expect(failing).toHaveBeenCalled())
    await settle()
    expect(promptAt('start-here-new')).toBeUndefined()
  })

  it('its own marks do not make an install look used, so the welcome asks as before', () => {
    act(() => hydratePrompts({ 'start-here-new': 1, 'start-here-agent': 2 }))
    expect(isFreshInstall()).toBe(true)
    resetPromptsHydrated()
    act(() => hydratePrompts({ 'start-here-new': 1, 'welcome-done': 2 }))
    expect(isFreshInstall()).toBe(false)
  })
})

describe('the one box', () => {
  it('Enter starts a chat with the task as its first message, and the home steps aside', async () => {
    notePrompt('start-here-new', 1)
    const onStart = vi.fn(async () => true)
    render(<><State /><FirstAgentHome onStart={onStart} onFolder={() => {}} /></>)
    expect(screen.getByTestId('state').textContent).toBe('home')
    expect(screen.getByRole('heading', { name: 'What should we work on?' })).toBeTruthy()
    const box = screen.getByRole('textbox', { name: 'What should we work on?' })
    fireEvent.change(box, { target: { value: 'Make me a landing page' } })
    fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(onStart).toHaveBeenCalledWith('Make me a landing page'))
    await waitFor(() => expect(screen.getByTestId('state').textContent).toBe('checklist'))
    expect(promptAt('start-here-agent')).toBeGreaterThan(0)
    expect(promptAt('start-here-message')).toBeGreaterThan(0)
  })

  it('Shift+Enter is a new line; an empty box starts nothing; a start that failed ticks nothing', async () => {
    const onStart = vi.fn(async () => false)
    render(<FirstAgentHome onStart={onStart} onFolder={() => {}} />)
    const box = screen.getByRole('textbox', { name: 'What should we work on?' })
    fireEvent.keyDown(box, { key: 'Enter' })
    expect(onStart).not.toHaveBeenCalled()
    fireEvent.change(box, { target: { value: 'Hi' } })
    fireEvent.keyDown(box, { key: 'Enter', shiftKey: true })
    expect(onStart).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Start' }))
    await waitFor(() => expect(onStart).toHaveBeenCalledTimes(1))
    expect(promptAt('start-here-agent')).toBeUndefined()
  })

  it('an example fills the box; Work in a folder… opens the folder flow', () => {
    const onFolder = vi.fn()
    render(<FirstAgentHome onStart={async () => true} onFolder={onFolder} />)
    fireEvent.click(screen.getByRole('button', { name: /to-do list web page/ }))
    expect((screen.getByRole('textbox') as HTMLTextAreaElement).value).toMatch(/to-do list web page/)
    fireEvent.click(screen.getByRole('button', { name: 'Work in a folder…' }))
    expect(onFolder).toHaveBeenCalledTimes(1)
  })

  it('shows why a start failed', async () => {
    render(<FirstAgentHome onStart={async () => { throw new Error('no coding agent was found') }} onFolder={() => {}} />)
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Go' } })
    fireEvent.click(screen.getByRole('button', { name: 'Start' }))
    expect((await screen.findByRole('alert')).textContent).toMatch(/no coding agent/)
  })
})

describe('the checklist', () => {
  it('ticks itself from the sessions and keeps each tick', async () => {
    notePrompt('start-here-new', 1)
    notePrompt('start-here-agent', 2)
    h.sessions = [owned('a', 1), owned('b', 0)]
    render(<StartHereChecklist variant="sidebar" />)
    const list = await screen.findByRole('region', { name: 'Start here' })
    await waitFor(() => expect(list.querySelector('[data-step="two"][data-done]')).toBeTruthy())
    expect(list.querySelector('[data-step="message"][data-done]')).toBeTruthy()
    expect(list.querySelector('[data-step="phone"][data-done]')).toBeNull()
    expect(screen.getByText('3 of 4')).toBeTruthy()
    expect(promptAt('start-here-two')).toBeGreaterThan(0)
    expect(promptAt('start-here-message')).toBeGreaterThan(0)
    // The next step offers its way: the phone.
    expect(screen.getByRole('button', { name: 'Connect' })).toBeTruthy()
  })

  it('Hide puts it away for good', async () => {
    notePrompt('start-here-new', 1)
    notePrompt('start-here-agent', 2)
    render(<StartHereChecklist variant="home" />)
    fireEvent.click(await screen.findByRole('button', { name: 'Hide' }))
    expect(screen.queryByRole('region', { name: 'Start here' })).toBeNull()
    expect(promptAt('start-here-hidden')).toBeGreaterThan(0)
  })

  it('leaves once every step is done, a paired phone included', async () => {
    notePrompt('start-here-new', 1)
    for (const k of ['agent', 'message', 'two'] as const) notePrompt(`start-here-${k}`, 2)
    h.devices = [{ id: 'p', name: 'iPhone' }]
    render(<><State /><StartHereChecklist variant="home" /></>)
    await waitFor(() => expect(promptAt('start-here-phone')).toBeGreaterThan(0))
    await waitFor(() => expect(screen.getByTestId('state').textContent).toBe('none'))
    expect(screen.queryByRole('region', { name: 'Start here' })).toBeNull()
  })

  it('never stacks with another card: the first-run question goes first, the setup strip waits', async () => {
    notePrompt('start-here-new', 1)
    notePrompt('start-here-agent', 2)
    const { rerender } = render(<><Holder id="first-question" /><StartHereChecklist variant="home" /></>)
    expect(screen.getByText('first-question strip')).toBeTruthy()
    expect(screen.queryByRole('region', { name: 'Start here' })).toBeNull()
    rerender(<><Holder id="setup" /><StartHereChecklist variant="home" /></>)
    expect(await screen.findByRole('region', { name: 'Start here' })).toBeTruthy()
    expect(screen.queryByText('setup strip')).toBeNull()
  })

  it('shows nothing to an install that was never marked a newcomer’s', async () => {
    h.sessions = [owned('a', 3)]
    render(<><State /><StartHereChecklist variant="sidebar" /></>)
    await settle()
    expect(screen.getByTestId('state').textContent).toBe('none')
    expect(screen.queryByRole('region', { name: 'Start here' })).toBeNull()
    expect(promptAt('start-here-agent')).toBeUndefined()
  })
})
