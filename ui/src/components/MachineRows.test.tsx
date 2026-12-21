import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MACHINE_FOLDS_KEY, MachineRows } from './MachineRows'
import { api, type SessionSummary } from '@/lib/api'
import { machinesApi, type Machine } from '@/lib/machines'
import { clearShared } from '@/lib/refresh'
import { onAddComputer, takeAddComputer } from '@/lib/addcomputer'

const ID = 'f7kc4QaG4HRPYEjg19Pr-au-FeTljmKHkikFrAmRTzM'
const mini: Machine = { id: ID, name: 'Mac mini', relay: 'wss://relay.example', added_at: 1, status: 'online', kind: 'machine', role: 'controller', streams: 0 }
const session = (id: string, title: string): SessionSummary => ({ session_id: id, title, cwd: '/Users/me/proj', project: 'proj', status: 'active', last_event_at: 1 } as SessionSummary)

describe('MachineRows — the sidebar’s other computers (ADR-067)', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    clearShared()
    localStorage.clear()
  })

  it('with none linked, is one quiet "Connect a computer" row that opens Settings → Devices → Computers at Connect a computer', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([])
    const onSettingsSection = vi.fn()
    render(<MachineRows onOpen={vi.fn()} onSettingsSection={onSettingsSection} dashboardActive={false} />)
    const row = await screen.findByRole('button', { name: /Connect a computer/ })
    // Quiet: no badge, no count beside it.
    expect(row.textContent).toBe('Connect a computer')
    fireEvent.click(row)
    expect(onSettingsSection).toHaveBeenCalledWith('computers')
    expect(takeAddComputer()).toBe(true)
  })

  it('with some linked, has + beside the Computers heading: the same Connect a computer (ADR-108, 2026-12-16)', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    const onOpen = vi.fn()
    render(<MachineRows onOpen={onOpen} dashboardActive={false} />)
    const plus = await screen.findByRole('button', { name: 'Connect a computer' })
    const heading = screen.getByRole('heading', { name: 'Computers' })
    expect(heading.compareDocumentPosition(plus) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    const asked = vi.fn()
    const off = onAddComputer(asked)
    fireEvent.click(plus)
    off()
    expect(onOpen).toHaveBeenCalledWith('#/settings/computers')
    expect(asked).toHaveBeenCalledTimes(1)
    expect(takeAddComputer()).toBe(true)
    expect(takeAddComputer()).toBe(false)
  })

  it('lists each computer and the sessions running there, with no computer chip under their own computer', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    const all = vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [session('s1', 'Fix the build'), { ...session('s2', 'Old'), status: 'ended' }] }])
    const onOpen = vi.fn()
    render(<MachineRows onOpen={onOpen} dashboardActive={false} />)
    const row = await screen.findByRole('button', { name: /Fix the build/ })
    expect(all).toHaveBeenCalled()
    // The group says where it runs (owner, 2026-11-29): no "Mac mini" chip on each row.
    expect(row.querySelector('[data-machine-tag]')).toBeNull()
    expect(row.textContent).toBe('Fix the build')
    expect(row.getAttribute('title')).toContain('on Mac mini')
    expect(screen.queryByText('Old')).toBeNull()
    fireEvent.click(row)
    expect(onOpen).toHaveBeenCalledWith(`#/m/${ID}/session/s1`)
    fireEvent.click(screen.getByRole('button', { name: /^Mac mini/ }))
    expect(onOpen).toHaveBeenCalledWith(`#/m/${ID}`)
  })

  // Win PC1, 2026-11-26: the daemon said online and its list was empty; the
  // row said offline with a red dot while the page said online.
  it('an online computer with nothing running is online: green dot, never offline', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([{ ...mini, name: 'Win PC1', version: '0.196.0', last_seen: Date.now() }])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Win PC1', status: 'online', sessions: [], at: 1, last_ok: 1 }])
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => new Response('{}', { status: 404 }))
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    const line = await screen.findByText('idle')
    expect(line.hasAttribute('data-machine-row-state')).toBe(false)
    const dot = document.querySelector(`[data-machine-row="${ID}"] [aria-hidden]`)!
    expect(dot.className).toContain('bg-ok')
    expect(screen.queryByText(/offline/)).toBeNull()
  })

  it('a read that failed or ran out of time does not make an online computer offline', async () => {
    for (const status of ['offline', 'timeout']) {
      vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
      vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status, error: 'did not answer in 8s', last_ok: 5 }])
      render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
      await vi.waitFor(() => expect(document.querySelector(`[data-machine-row="${ID}"] [aria-hidden]`)!.className).toContain('bg-ok'))
      expect(screen.queryByText(/^offline/)).toBeNull()
      cleanup()
      clearShared()
    }
  })

  it('says offline when the channel does, and never asks a computer that removed this one', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([{ ...mini, status: 'offline' }, { ...mini, id: `${ID.slice(0, -1)}B`, name: 'Linux box', status: 'revoked' }])
    const all = vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([
      { id: ID, name: 'Mac mini', status: 'offline', error: 'the computer is offline', last_ok: 5 },
      { id: `${ID.slice(0, -1)}B`, name: 'Linux box', status: 'revoked' },
    ])
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    await vi.waitFor(() => expect(screen.getAllByText(/^offline · /).length).toBe(1))
    expect(screen.getByText('removed there')).toBeTruthy()
    // One request for every computer: the daemon reads each one.
    expect(all).toHaveBeenCalledTimes(1)
  })

  it('puts a session there that needs you first, with the warn dot and the reason', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    const waiting = { ...session('s2', 'Waits'), last_event_at: 2, activity: { health: 'waiting-on-you', need: { reason: 'permission' } } } as unknown as SessionSummary
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [{ ...session('s1', 'Works'), activity: { health: 'working' } } as unknown as SessionSummary, waiting] }])
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    const row = await screen.findByRole('button', { name: /Waits/ })
    const rows = [...document.querySelectorAll('[data-machine-session-row]')].map((r) => r.getAttribute('data-machine-session-row'))
    expect(rows).toEqual(['s2', 's1'])
    expect(row.hasAttribute('data-needs-you')).toBe(true)
    expect(row.getAttribute('title')).toContain('needs you: permission')
    expect(screen.getByText('1 needs you')).toBeTruthy()
  })

  // The owner could not rename a computer from the sidebar (2026-11-20).
  it('renames a computer from its row menu: right-click, Rename, type, Enter', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [] }])
    const rename = vi.spyOn(machinesApi, 'rename').mockResolvedValue({ ...mini, name: 'Home PC' })
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    const row = await screen.findByRole('button', { name: /^Mac mini/ })
    fireEvent.contextMenu(row)
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
    const input = screen.getByRole('textbox', { name: 'Computer name' })
    fireEvent.change(input, { target: { value: 'Home PC' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    await vi.waitFor(() => expect(rename).toHaveBeenCalledWith(ID, 'Home PC'))
  })

  // Owner, 2026-12-21 (translated): "can't I rename from M1 a session I
  // opened on M5?" — a session row had no menu; now it is renamed there.
  it('renames a session there from its row: right-click, Rename…, Enter — on that computer, through the link', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [session('s1', 'Fix the build')] }])
    const put = vi.spyOn(api, 'renameSession').mockResolvedValue({ session_id: 's1', name: 'Release notes' })
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    const row = await screen.findByRole('button', { name: /Fix the build/ })
    fireEvent.keyDown(row, { key: 'F10', shiftKey: true })
    expect(screen.getByRole('menuitem', { name: 'Open' })).toBeTruthy()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename…' }))
    const input = screen.getByRole('textbox', { name: 'Session name' })
    expect((input as HTMLInputElement).value).toBe('Fix the build')
    fireEvent.change(input, { target: { value: 'Release notes' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    await vi.waitFor(() => expect(put).toHaveBeenCalledWith('s1', 'Release notes', { machine: ID }))
    // A double-click renames too, as one of this machine's rows does.
    fireEvent.doubleClick(await screen.findByRole('button', { name: /Fix the build/ }))
    expect(screen.getByRole('textbox', { name: 'Session name' })).toBeTruthy()
  })

  it('opens the same menu from the keyboard, Shift+F10 as on Windows and Linux', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [] }])
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    fireEvent.keyDown(await screen.findByRole('button', { name: /^Mac mini/ }), { key: 'F10', shiftKey: true })
    expect(screen.getByRole('menuitem', { name: 'Rename' })).toBeTruthy()
    expect(screen.getByRole('menuitem', { name: 'Open' })).toBeTruthy()
  })

  // The owner's pick of 2026-11-25 (list A): two lines a computer, a count badge, and All N.
  it('draws each computer on two lines — OS · memory · running — with a count badge and All N', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [session('s1', 'One'), session('s2', 'Two')] }])
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (u) => String(u).endsWith('/v1/setup')
      ? new Response(JSON.stringify({ os: 'darwin', items: [] }), { status: 200 })
      : new Response(JSON.stringify({ machine: { cpus: 12, mem_total: 36 * 2 ** 30, mem_available: 8 * 2 ** 30 } }), { status: 200 }))
    const onOpen = vi.fn()
    render(<MachineRows onOpen={onOpen} dashboardActive={false} />)
    await vi.waitFor(() => expect(document.querySelector('[data-machine-row-line]')?.textContent).toBe('macOS · 36 GB · 2 running'))
    expect(document.querySelector('[data-machine-row-count]')?.textContent).toBe('2')
    fireEvent.click(screen.getByRole('button', { name: 'All 1' }))
    expect(onOpen).toHaveBeenCalledWith('#/m')
  })

  // Owner, 2026-11-29 (translated): "I want convenient folding in Computers".
  it('folds a computer’s sessions under its row with the chevron, keeps the count, and remembers it', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [session('s1', 'One'), session('s2', 'Two')] }])
    const onOpen = vi.fn()
    render(<MachineRows onOpen={onOpen} dashboardActive={false} />)
    await screen.findByRole('button', { name: /^One/ })
    // Unfolded by default, as before.
    const fold = screen.getByRole('button', { name: 'Fold Mac mini' })
    expect(fold.getAttribute('aria-expanded')).toBe('true')
    fireEvent.click(fold)
    expect(screen.queryByRole('button', { name: /^One/ })).toBeNull()
    expect(screen.queryByRole('list', { name: 'Sessions on Mac mini' })).toBeNull()
    expect(document.querySelector('[data-machine-row-count]')?.textContent).toBe('2')
    const unfold = screen.getByRole('button', { name: 'Unfold Mac mini' })
    expect(unfold.getAttribute('aria-expanded')).toBe('false')
    // The chevron folds; it never opens the computer's page.
    expect(onOpen).not.toHaveBeenCalled()
    expect(JSON.parse(localStorage.getItem(MACHINE_FOLDS_KEY)!)).toEqual([ID])

    // A reload reads it back folded.
    cleanup()
    clearShared()
    render(<MachineRows onOpen={onOpen} dashboardActive={false} />)
    await screen.findByRole('button', { name: 'Unfold Mac mini' })
    expect(screen.queryByRole('button', { name: /^One/ })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Unfold Mac mini' }))
    expect(screen.getByRole('button', { name: /^One/ })).toBeTruthy()
    expect(JSON.parse(localStorage.getItem(MACHINE_FOLDS_KEY)!)).toEqual([])
    // The row itself still opens the computer's page.
    fireEvent.click(screen.getByRole('button', { name: /^Mac mini/ }))
    expect(onOpen).toHaveBeenCalledWith(`#/m/${ID}`)
  })

  it('has no chevron while nothing runs there', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'online', at: 1, sessions: [] }])
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    await screen.findByRole('button', { name: /^Mac mini/ })
    expect(document.querySelector('[data-machine-fold]')).toBeNull()
  })

  it('greys an offline computer and says when it was last seen, with no badge', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([{ ...mini, status: 'offline', last_seen: Date.now() - 3 * 86_400_000 }])
    vi.spyOn(machinesApi, 'allSessions').mockResolvedValue([{ id: ID, name: 'Mac mini', status: 'offline', error: 'the computer is offline' }])
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => new Response('{}', { status: 503 }))
    render(<MachineRows onOpen={vi.fn()} dashboardActive={false} />)
    await vi.waitFor(() => expect(document.querySelector('[data-machine-row-line]')?.textContent).toBe('offline · seen 3d ago'))
    expect(document.querySelector('[data-machine-row-line]')!.className).toContain('text-fg-faint')
    expect(document.querySelector('[data-machine-row-count]')).toBeNull()
  })
})
