/**
 * New agent on the phone home (owner, 2026-12-16, translated: "On my phone I
 * can't start an agent session, only a chat"): who may press it, what its
 * sheet opens on, the few things it asks, and that Start is a real agent
 * session opened on the phone (.ai/04-ui.md § The phone home, *New agent*).
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type CatalogEntry, type SessionSummary, type Settings } from '@/lib/api'
import { projectsApi, type Project } from '@/lib/projects'
import { provideMachineSwitch } from '@/lib/machineswitch'
import { VIEW_ONLY_WHY } from '@/lib/phoneAgent'
import { NewAgentSheet, PhoneHome } from './PhoneHome'

const control = vi.hoisted(() => ({ can: true }))
vi.mock('@/lib/useCanControl', () => ({ useCanControl: () => control.can }))

const NOW = Date.now()

const projects: Project[] = Array.from({ length: 8 }, (_, i) => ({
  id: String(i + 1), name: ['alpha', 'beta', 'gamma', 'delta', 'caprock', 'caprock-web', 'notes', 'zeta'][i]!,
  root: `/home/me/dev/${['alpha', 'beta', 'gamma', 'delta', 'caprock', 'caprock-web', 'notes', 'zeta'][i]}`,
  kind: 'repo', last_activity: NOW - i * 1000,
}))

const entry = (id: string, label: string): CatalogEntry => ({ id, label, installed: true, ready: true, models: [], observed: true, prompt: true } as CatalogEntry)

function stubs(agents: CatalogEntry[] = [entry('claude', 'Claude Code'), entry('codex', 'Codex CLI')], mode = '') {
  vi.spyOn(api, 'sessionsWithTotal').mockResolvedValue({ items: [{ session_id: 's1', project: 'alpha', status: 'live', owned: true, description: 'work in alpha', last_event_at: NOW, activity: { health: 'idle', phrase: '', at: '' } } as unknown as SessionSummary], total: 1 })
  vi.spyOn(projectsApi, 'list').mockResolvedValue(projects)
  vi.spyOn(api, 'inbox').mockResolvedValue({ items: [], max: 500 })
  vi.spyOn(api, 'work').mockResolvedValue({ now: NOW, day_start: NOW, sessions: [], hive: 'off', queued: [], repos: [], totals: { live: 0, working: 0, waiting_you: 0, today_usd: 0, machine_today_usd: 0 } })
  vi.spyOn(api, 'agentCatalog').mockResolvedValue({ agents } as unknown as Awaited<ReturnType<typeof api.agentCatalog>>)
  vi.spyOn(api, 'subscriptions').mockResolvedValue({ agents: [] } as unknown as Awaited<ReturnType<typeof api.subscriptions>>)
  vi.spyOn(api, 'chats').mockResolvedValue({ items: [], total: 0, chats: 0, archived: 0 })
  vi.spyOn(api, 'limits').mockResolvedValue({})
  vi.spyOn(api, 'tabs').mockResolvedValue({ known: false, at: 0, sessions: [], items: [] })
  vi.spyOn(api, 'settings').mockResolvedValue({ spawn_permission_mode: mode } as unknown as Settings)
}

beforeEach(() => {
  vi.restoreAllMocks()
  control.can = true
  localStorage.clear()
  location.hash = '#/'
})
afterEach(() => { provideMachineSwitch(null) })

const openSheet = async () => {
  render(<PhoneHome />)
  await screen.findByText('work in alpha')
  fireEvent.click(screen.getByRole('button', { name: 'New agent' }))
  return screen.findByRole('dialog', { name: 'New agent' })
}

describe('New agent on the phone home', () => {
  it('is off on a phone that may only watch, with the one line that says why', async () => {
    control.can = false
    stubs()
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    const button = screen.getByRole('button', { name: 'New agent' })
    expect(button.hasAttribute('disabled')).toBe(true)
    expect(screen.getByText(VIEW_ONLY_WHY)).toBeTruthy()
    fireEvent.click(button)
    expect(screen.queryByRole('dialog', { name: 'New agent' })).toBeNull()
  })

  it('says nothing more on a phone that may control', async () => {
    stubs()
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    expect(screen.getByRole('button', { name: 'New agent' }).hasAttribute('disabled')).toBe(false)
    expect(screen.queryByText(VIEW_ONLY_WHY)).toBeNull()
  })

  it('opens from the shortcut #/?open=agent and puts the address back', async () => {
    stubs()
    window.history.replaceState(null, '', '/#/?open=agent')
    render(<PhoneHome />)
    expect(await screen.findByRole('dialog', { name: 'New agent' })).toBeTruthy()
    expect(window.location.hash).toBe('#/')
  })

  it('opens on the last agent started here, offers Claude Code and Codex first and the rest under More', async () => {
    localStorage.setItem('caprock.phone.choice', JSON.stringify({ root: '/home/me/dev/beta', agent: 'codex', subscription: '' }))
    stubs([entry('claude', 'Claude Code'), entry('codex', 'Codex CLI'), entry('gemini', 'Gemini CLI')])
    const sheet = await openSheet()
    const group = within(sheet).getByRole('group', { name: 'Agent' })
    await waitFor(() => expect(within(group).getAllByRole('button').map((b) => b.textContent)).toEqual(['Claude Code', 'Codex']))
    expect(within(group).getByRole('button', { name: 'Codex' }).getAttribute('aria-pressed')).toBe('true')
    // The project remembered last is picked.
    expect(within(sheet).getByRole('button', { name: /^beta/ }).getAttribute('aria-pressed')).toBe('true')
    expect(within(sheet).queryByRole('group', { name: 'Other agents' })).toBeNull()
    fireEvent.click(within(sheet).getByRole('button', { name: /^More/ }))
    expect(within(within(sheet).getByRole('group', { name: 'Other agents' })).getByRole('button', { name: /Gemini/ })).toBeTruthy()
    expect(within(sheet).getByRole('button', { name: 'Start Codex in beta' })).toBeTruthy()
  })

  it('offers only the agents installed: Codex alone when Claude Code is not', async () => {
    stubs([entry('codex', 'Codex CLI'), { ...entry('claude', 'Claude Code'), installed: false }])
    const sheet = await openSheet()
    const group = within(sheet).getByRole('group', { name: 'Agent' })
    await waitFor(() => expect(within(group).getAllByRole('button').map((b) => b.textContent)).toEqual(['Codex']))
    expect(within(group).getByRole('button', { name: 'Codex' }).getAttribute('aria-pressed')).toBe('true')
  })

  it('starts the agent picked with the computer\'s defaults and opens the session on the phone', async () => {
    stubs()
    const spawn = vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'agent1', cwd: '/home/me/dev/alpha' })
    const sheet = await openSheet()
    fireEvent.click(await within(sheet).findByRole('button', { name: 'Codex' }))
    fireEvent.click(within(sheet).getByRole('button', { name: 'Start Codex in alpha' }))
    await waitFor(() => expect(spawn).toHaveBeenCalled())
    const req = spawn.mock.calls[0]![0]
    expect(req).toEqual({ cwd: '/home/me/dev/alpha', agent: 'codex' })
    await waitFor(() => expect(location.hash).toBe('#/session/agent1?tab=chat'))
    // Kept for the next start.
    expect(JSON.parse(localStorage.getItem('caprock.phone.choice') ?? '{}')).toMatchObject({ root: '/home/me/dev/alpha', agent: 'codex' })
  })

  it('finds a project by what is typed, and starts there', async () => {
    stubs()
    const spawn = vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'agent2', cwd: '/home/me/dev/caprock-web' })
    const sheet = await openSheet()
    // Six shown, then All 8 projects.
    expect(within(sheet).queryByRole('button', { name: /^zeta/ })).toBeNull()
    expect(within(sheet).getByRole('button', { name: 'All 8 projects' })).toBeTruthy()
    fireEvent.change(within(sheet).getByLabelText('Search projects'), { target: { value: 'WEB' } })
    expect(within(sheet).queryByRole('button', { name: /^alpha/ })).toBeNull()
    fireEvent.click(within(sheet).getByRole('button', { name: /^caprock-web/ }))
    fireEvent.change(within(sheet).getByLabelText('Search projects'), { target: { value: 'zeta' } })
    expect(within(sheet).getByRole('button', { name: /^zeta/ })).toBeTruthy()
    fireEvent.change(within(sheet).getByLabelText('Search projects'), { target: { value: 'nothing-like-it' } })
    expect(within(sheet).getByText(/No project matches/)).toBeTruthy()
    fireEvent.click(await within(sheet).findByRole('button', { name: 'Start Claude Code in caprock-web' }))
    await waitFor(() => expect(spawn).toHaveBeenCalled())
    expect(spawn.mock.calls[0]![0]).toEqual({ cwd: '/home/me/dev/caprock-web' })
  })

  it('names the computer\'s defaults it starts with', async () => {
    stubs(undefined, 'bypassPermissions')
    const sheet = await openSheet()
    await waitFor(() => expect(sheet.querySelector('[data-new-agent-defaults]')?.textContent).toContain('bypass permissions'))
  })

  it('draws no Computer row with one computer, and with two switches to the one picked and reopens there', async () => {
    stubs()
    const select = vi.fn()
    provideMachineSwitch({ list: () => [{ id: 'mac', name: 'Studio Mac', current: true, paired: true }], select })
    let sheet = await openSheet()
    expect(within(sheet).queryByRole('group', { name: 'Computer' })).toBeNull()
    fireEvent.click(within(sheet).getByRole('button', { name: 'Close' }))

    provideMachineSwitch({ list: () => [
      { id: 'mac', name: 'Studio Mac', current: true, paired: true },
      { id: 'pc', name: 'Win PC1', current: false, paired: true },
    ], select })
    fireEvent.click(screen.getByRole('button', { name: 'New agent' }))
    sheet = await screen.findByRole('dialog', { name: 'New agent' })
    const row = within(sheet).getByRole('group', { name: 'Computer' })
    expect(within(row).getByRole('button', { name: 'Studio Mac' }).getAttribute('aria-pressed')).toBe('true')
    fireEvent.click(within(row).getByRole('button', { name: 'Studio Mac' }))
    expect(select).not.toHaveBeenCalled()
    fireEvent.click(within(row).getByRole('button', { name: 'Win PC1' }))
    expect(select).toHaveBeenCalledWith('pc', '#/?open=agent')
  })

  it('keeps a computer that is off in the row, grey, with why, and says how many more there are', async () => {
    stubs()
    const select = vi.fn()
    provideMachineSwitch({ list: () => [
      { id: 'mac', name: 'Studio Mac', current: true, paired: true },
      { id: 'pc', name: 'Win PC1', current: false, paired: false, why: 'offline' },
    ], select, more: () => 2 })
    const sheet = await openSheet()
    const pc = within(within(sheet).getByRole('group', { name: 'Computer' })).getByRole('button', { name: /Win PC1/ })
    expect(pc.textContent).toContain('offline')
    expect(pc.hasAttribute('disabled')).toBe(true)
    fireEvent.click(pc)
    expect(select).not.toHaveBeenCalled()
    expect(sheet.querySelector('[data-more-computers]')?.textContent).toContain('2 more computers of yours are linked')
  })
})

describe('NewAgentSheet on a phone that may only watch', () => {
  it('keeps Start off and says why', async () => {
    stubs()
    const spawn = vi.spyOn(api, 'spawn')
    render(<NewAgentSheet projects={projects} canControl={false} onClose={() => {}} />)
    const sheet = await screen.findByRole('dialog', { name: 'New agent' })
    expect(within(sheet).getByText(VIEW_ONLY_WHY)).toBeTruthy()
    const start = await within(sheet).findByRole('button', { name: 'Start Claude Code in alpha' })
    expect(start.hasAttribute('disabled')).toBe(true)
    fireEvent.click(start)
    expect(spawn).not.toHaveBeenCalled()
  })
})
