/**
 * Sessions from other apps: the first open's card says what was found in
 * the scan's own figures, warns before continuing a session still running
 * elsewhere, goes away for good once dismissed, and Settings shows the same
 * list with a switch per tool. All data here is made up.
 */
import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { OtherAppsSetting, OtherAppsStrip, caveats, headline, listWords, offerWords } from './OtherApps'
import { api, type OtherAppsView, type OtherAppsSource } from '@/lib/api'
import { projectsApi, type Project } from '@/lib/projects'
import { hydratePrompts, promptAt, resetPrompts, resetPromptsHydrated } from '@/lib/prompts'
import { resetNudgeSlots } from '@/lib/nudges'

const settle = () => act(() => new Promise((r) => setTimeout(r, 30)))

function src(id: string, name: string, over: Partial<OtherAppsSource> = {}): OtherAppsSource {
  return { id, name, kind: 'agent', installed: true, switchable: false, off: false, sessions: 0, recent_7d: 0, imported: true, ...over }
}

const T3 = src('t3code', 'T3 Code', { kind: 'app', switchable: true, imported: false, note: 'T3 Code keeps its own list of chats, which Caprock does not read yet.' })

const VIEW: OtherAppsView = {
  sessions: 1234,
  recent_7d: 56,
  at: 0,
  sources: [
    src('orca', 'Orca', { kind: 'app', switchable: true, sessions: 40, recent_7d: 9, not_read: 3, not_read_why: 'listed in Orca’s tabs; their transcripts were deleted' }),
    src('claude-code', 'Claude Code', { sessions: 1000, recent_7d: 40 }),
    src('codex', 'Codex', { switchable: true, sessions: 234, recent_7d: 16 }),
    src('opencode', 'OpenCode', { installed: false }),
    T3,
  ],
  recent: [
    { session_id: 'a1', title: 'Tidy the lantern module', repo: '/w/lantern', cwd: '/w/lantern', agent: 'claude', source: 'orca', source_name: 'Orca', last_activity: Date.now() - 60_000, running: true, running_in: 'Orca', resume: { ok: true } },
    { session_id: 'b2', title: 'Otter parser tests', repo: '/w/otter', cwd: '/w/otter', agent: 'codex', source: 'codex', source_name: 'Codex', last_activity: Date.now() - 3_600_000, running: false, resume: { ok: true } },
  ],
}

beforeEach(() => {
  resetPrompts(); resetPromptsHydrated(); resetNudgeSlots(); vi.restoreAllMocks()
})

describe('words', () => {
  it('names what was found, with the scan’s figures', () => {
    expect(listWords(['Orca', 'Claude Code', 'Codex'])).toBe('Orca, Claude Code and Codex')
    // T3 Code was found, but its chats are not in the count: it is not named.
    expect(headline(VIEW)).toBe('Found Orca, Claude Code and Codex: 1,234 sessions are already here, 56 from the last 7 days')
  })

  it('names a detect-only tool only as not imported', () => {
    const only: OtherAppsView = { ...VIEW, sessions: 0, recent_7d: 0, recent: [], sources: [T3, src('conductor', 'Conductor', { kind: 'app', imported: false })] }
    expect(headline(only)).toBe('Found T3 Code and Conductor: their chats are not imported yet')
  })

  it('admits what was not read', () => {
    const c = caveats(VIEW)
    expect(c[0]).toBe('Orca: 3 sessions not read (listed in Orca’s tabs; their transcripts were deleted).')
    expect(c[1]).toContain('T3 Code keeps its own list')
  })
})

describe('the first open’s card, only for a newcomer', () => {
  // 0.219.0 showed it to every install that updated (owner, 2026-12-06).
  it('is not shown to an install that already answered anything, unless it has no session at all', async () => {
    const otherApps = vi.spyOn(api, 'otherApps').mockResolvedValue(VIEW)
    hydratePrompts({ 'invite-used': 1 })
    const working = render(<OtherAppsStrip sessions={42} />)
    await settle()
    expect(working.container.querySelector('[data-banner="other-apps"]')).toBeNull()
    expect(otherApps).not.toHaveBeenCalled()
    working.unmount()

    const empty = render(<OtherAppsStrip sessions={0} />)
    await settle()
    expect(empty.container.querySelector('[data-banner="other-apps"]')).not.toBeNull()
  })
})

describe('the first open’s card', () => {
  it('shows the sessions, says which is still running, and is put away for good', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue(VIEW)
    vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'new' } as Awaited<ReturnType<typeof api.spawn>>)
    hydratePrompts({})
    const { container } = render(<OtherAppsStrip />)
    await settle()
    const card = container.querySelector('[data-banner="other-apps"]')
    expect(card).not.toBe(null)
    expect(card!.textContent).toContain('1,234 sessions are already here')
    expect(card!.querySelector('.bn-title')!.textContent).not.toContain('T3 Code')
    // T3 Code appears only where it says its chats are not imported.
    expect(container.textContent).toContain('T3 Code keeps its own list')
    const running = container.querySelector('[data-other-session="a1"]')!
    expect(running.textContent).toContain('Still running in Orca')
    // A running session is branched (a copy), never a second writer on the same id.
    fireEvent.click(running.querySelector('button')!)
    await settle()
    expect(api.spawn).toHaveBeenCalledWith({ cwd: '/w/lantern', resume: 'a1', fork: true })
    // Continuing from the card answers it.
    expect(promptAt('other-apps-done')).toBeGreaterThan(0)
  })

  it('says why a session cannot be continued, in words, and offers no copy it cannot make', async () => {
    const why = 'Not ended in the Codex app yet. Caprock does not open a live Codex session as a copy (it would count its whole cost twice), so continue it here once it has ended there.'
    vi.spyOn(api, 'otherApps').mockResolvedValue({
      ...VIEW,
      recent: [
        { session_id: 'c1', title: 'Kiln speed-up', cwd: '/w/kiln', agent: 'codex', source: 'codex-app', source_name: 'Codex app', last_activity: Date.now() - 60_000, running: true, resume: { ok: false, reason: why } },
        { session_id: 'c2', title: 'Old kiln', cwd: '/w/kiln', agent: 'codex', source: 'codex-app', source_name: 'Codex app', last_activity: Date.now() - 3_600_000, running: false, resume: { ok: false } },
      ],
    })
    hydratePrompts({})
    const { container } = render(<OtherAppsStrip />)
    await settle()
    const live = container.querySelector('[data-other-session="c1"]')!
    expect(live.querySelector('[data-other-why]')!.textContent).toBe(why)
    expect(live.textContent).not.toContain('opens a copy')
    expect(live.querySelector('button')).toBe(null)
    // Even with no reason from the server, the row says what to do.
    expect(container.querySelector('[data-other-session="c2"] [data-other-why]')!.textContent).toContain('continue it in the Codex app')
    expect(container.textContent).not.toMatch(/can.t continue/)
  })

  it('Got it puts it away', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue(VIEW)
    hydratePrompts({})
    render(<OtherAppsStrip />)
    await settle()
    fireEvent.click(screen.getByText('Got it'))
    expect(promptAt('other-apps-done')).toBeGreaterThan(0)
  })

  it('stays away when nothing was found, or once answered', async () => {
    const spy = vi.spyOn(api, 'otherApps').mockResolvedValue({ ...VIEW, sessions: 0, recent: [], sources: VIEW.sources.slice(0, 4).map((s) => ({ ...s, sessions: 0 })) })
    hydratePrompts({})
    const first = render(<OtherAppsStrip />)
    await settle()
    expect(first.container.querySelector('[data-banner="other-apps"]')).toBe(null)
    first.unmount()
    spy.mockResolvedValue(VIEW)
    resetNudgeSlots()
    hydratePrompts({ 'other-apps-done': Date.now() })
    const again = render(<OtherAppsStrip />)
    await settle()
    expect(again.container.querySelector('[data-banner="other-apps"]')).toBe(null)
  })

  it('with only detect-only tools, says their chats are not imported and promises nothing', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue({ ...VIEW, sessions: 0, recent_7d: 0, recent: [], sources: [T3] })
    hydratePrompts({})
    const { container } = render(<OtherAppsStrip />)
    await settle()
    const card = container.querySelector('[data-banner="other-apps"]')!
    expect(card.querySelector('.bn-title')!.textContent).toBe('Found T3 Code: its chats are not imported yet')
    expect(card.textContent).not.toContain('already here')
    expect(container.querySelector('[data-other-session]')).toBe(null)
  })

  it('waits while a session waits on a permission prompt', async () => {
    const spy = vi.spyOn(api, 'otherApps').mockResolvedValue(VIEW)
    hydratePrompts({})
    const { container } = render(<OtherAppsStrip busy />)
    await settle()
    expect(container.querySelector('[data-banner="other-apps"]')).toBe(null)
    expect(spy).not.toHaveBeenCalled()
  })
})

const OPEN: OtherAppsView = {
  ...VIEW,
  open: [
    { session_id: 'o1', title: 'auto', name: 'Lamp tab', group: 'otter', group_id: 'r::/w/otter', open: true, pinned: true, cwd: '/w/otter', agent: 'claude', source: 'orca', source_name: 'Orca', last_activity: Date.now() - 60_000, running: true, running_in: 'Orca', resume: { ok: true } },
    { session_id: 'o2', title: 'Kiln', group: 'otter', group_id: 'r::/w/otter', open: true, cwd: '/w/otter', agent: 'codex', source: 'orca', source_name: 'Orca', last_activity: Date.now() - 120_000, running: false, resume: { ok: true } },
    { session_id: 'o3', title: 'Shelf', group: 'lantern', group_id: 'r::/w/lantern', open: true, archived: true, cwd: '/w/lantern', agent: 'claude', source: 'orca', source_name: 'Orca', last_activity: Date.now() - 3_600_000, running: false, resume: { ok: false, reason: 'gone' } },
  ],
  history: [{ id: 'h1', title: 'Old heron work', source: 'codex', source_name: 'Codex', updated_at: Date.now() - 86_400_000 * 30 }],
}

describe('what was open in Orca', () => {
  it('opens each tab the ordinary way, a running one as a copy, and types nothing', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue(OPEN)
    const spawn = vi.spyOn(api, 'spawn').mockImplementation(async (req) => ({ session_id: `new-${req.resume}` }) as Awaited<ReturnType<typeof api.spawn>>)
    hydratePrompts({})
    render(<OtherAppsStrip />)
    await settle()
    fireEvent.click(screen.getByText('Open what was open in Orca (2)'))
    await settle()
    expect(spawn).toHaveBeenCalledTimes(2)
    expect(spawn).toHaveBeenNthCalledWith(1, { cwd: '/w/otter', resume: 'o1', fork: true })
    expect(spawn).toHaveBeenNthCalledWith(2, { cwd: '/w/otter', resume: 'o2', fork: false })
    for (const [req] of spawn.mock.calls) expect(req).not.toHaveProperty('prompt')
    expect(promptAt('other-apps-done')).toBeGreaterThan(0)
  })

  it('Settings shows them by workspace with their names and marks, and reads a gone Codex thread', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue(OPEN)
    const hist = vi.spyOn(api, 'codexHistory').mockResolvedValue({ id: 'h1', items: [{ role: 'user', text: 'Tidy the heron module', at: 1 }, { role: 'agent', text: 'Done.', at: 2 }] })
    const { container } = render(<OtherAppsSetting />)
    await settle()
    // The recent list has its own heading, so it does not read as more of Orca's tabs.
    const heads = [...container.querySelectorAll('h4')].map((h) => h.textContent)
    expect(heads).toEqual(['Open in Orca', 'Recent sessions', 'Codex history, read only'])
    const groups = [...container.querySelectorAll('[data-other-group]')].map((g) => g.getAttribute('data-other-group'))
    expect(groups).toEqual(['r::/w/otter', 'r::/w/lantern'])
    const tab = container.querySelector('[data-other-open] [data-other-session="o1"]')!
    expect(tab.textContent).toContain('Lamp tab')
    expect(tab.querySelector('[aria-label="Pinned in Orca"]')).not.toBe(null)
    expect(container.querySelector('[data-other-open] [data-other-session="o3"]')!.textContent).toContain('archived in Orca')
    fireEvent.click(screen.getByText('Read'))
    await settle()
    expect(hist).toHaveBeenCalledWith('h1')
    expect(container.querySelector('[data-other-history]')!.textContent).toContain('Tidy the heron module')
    // Settings hides muted paragraphs when explanations are off; the
    // messages and the cannot-continue line are content and must stay.
    const kept = [...container.querySelectorAll('[data-other-history] p')]
    expect(kept.length).toBe(3)
    expect(kept.every((p) => p.hasAttribute('data-keep'))).toBe(true)
  })
})

describe('Settings → Agents → Sessions from other apps', () => {
  it('lists the tools and turns one off by saving the whole list', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue(VIEW)
    const save = vi.spyOn(api, 'saveSettings').mockResolvedValue({} as Awaited<ReturnType<typeof api.saveSettings>>)
    const { container } = render(<OtherAppsSetting />)
    await settle()
    expect(container.querySelector('[data-other-source="opencode"]')).toBe(null)
    expect(container.querySelector('[data-other-source="t3code"]')!.textContent).toContain('chats not imported yet')
    fireEvent.click(screen.getByLabelText('Read Orca’s folder'))
    await settle()
    expect(save).toHaveBeenCalledWith({ other_apps_off: ['orca'] })
  })
})

describe('the projects offer', () => {
  const PROJECTS: OtherAppsView['projects'] = [
    { source: 'orca', source_name: 'Orca', name: 'Lantern site', path: '/w/lantern', pinned: true },
    { source: 'orca', source_name: 'Orca', name: 'kiln', path: '/w/kiln' },
    { source: 'codex-app', source_name: 'Codex app', name: 'Mill', path: '/w/mill-api', repos: ['/w/mill-api', '/w/mill-web'] },
  ]
  const project = (id: string, root: string, name: string) =>
    ({ project: { id, root, name, pinned: false } as unknown as Project, created: true })

  it('says what it adds, in words', () => {
    expect(offerWords(PROJECTS!.slice(0, 2))).toBe('Add 2 projects from Orca')
    expect(offerWords(PROJECTS!)).toBe('Add 3 projects from Orca and the Codex app')
  })

  it('adds nothing until the click, then adds the picked ones through Add a project', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue({ ...VIEW, sessions: 0, recent_7d: 0, recent: [], projects: PROJECTS })
    const add = vi.spyOn(projectsApi, 'add').mockImplementation(async (req) =>
      'repos' in req && !('path' in req) ? project('3', '/w/mill-api', 'mill-api') : project('1', (req as { path: string }).path, 'lantern'))
    const patch = vi.spyOn(projectsApi, 'patch').mockResolvedValue({} as Project)
    hydratePrompts({})
    const { container } = render(<OtherAppsStrip />)
    await settle()
    // The card shows for projects alone, with no session found.
    expect(container.querySelector('.bn-title')!.textContent).toBe('Add 3 projects from Orca and the Codex app?')
    expect(add).not.toHaveBeenCalled()
    // Leave kiln out.
    fireEvent.click(screen.getByLabelText('Add kiln'))
    fireEvent.click(screen.getByText('Add 2 projects from Orca and the Codex app'))
    await settle()
    expect(add.mock.calls.map((c) => c[0])).toEqual([{ path: '/w/lantern' }, { repos: ['/w/mill-api', '/w/mill-web'], name: 'Mill' }])
    // Orca's name where it differs from the folder's, and Orca's pin; nothing else.
    expect(patch).toHaveBeenCalledWith('1', { name: 'Lantern site', pinned: true })
    expect(patch).toHaveBeenCalledTimes(1)
    expect(container.querySelector('[data-other-projects] [role="status"]')!.textContent).toContain('2 projects added.')
    expect(container.querySelector('[data-other-project="Lantern site"]')).toBe(null)
    expect(container.querySelector('[data-other-project="kiln"]')).not.toBe(null)
  })

  it('shows in Settings above the sessions, and says what fails', async () => {
    vi.spyOn(api, 'otherApps').mockResolvedValue({ ...VIEW, projects: PROJECTS!.slice(1, 2) })
    vi.spyOn(projectsApi, 'add').mockRejectedValue(new Error('/w/kiln is not a folder'))
    const { container } = render(<OtherAppsSetting />)
    await settle()
    const heads = [...container.querySelectorAll('h4')].map((h) => h.textContent)
    expect(heads[0]).toBe('Projects in other apps')
    fireEvent.click(screen.getByText('Add 1 project from Orca'))
    await settle()
    expect(container.querySelector('[data-other-projects] [role="status"]')!.textContent).toContain('Not added: kiln: /w/kiln is not a folder.')
  })
})
