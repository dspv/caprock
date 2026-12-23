/**
 * The phone home: Continue and Saved from the daemon, the running chats with
 * the way to the earlier ones, New chat to its own screen (screens/NewChat),
 * and New agent starting an agent session in a project.
 */
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type CatalogEntry, type InboxItem, type LimitsAnswer, type SessionSummary } from '@/lib/api'
import { FOLDS_KEY } from '@/lib/phonehome'
import { projectsApi, type Project } from '@/lib/projects'
import { PhoneHome } from './PhoneHome'
import { ADD_SUBSCRIPTION_HINT } from './SubscriptionPicker'

const NOW = Date.now()

function session(id: string, project: string, health: string, extra: Partial<SessionSummary> = {}): SessionSummary {
  return {
    session_id: id, project, status: 'live', owned: true, description: `work in ${project}`,
    last_event_at: NOW - 60_000, worked_at: NOW - 60_000,
    activity: { health, phrase: '', at: '' }, ...extra,
  } as unknown as SessionSummary
}

const projects: Project[] = [
  { id: '1', name: 'alpha', root: '/home/me/alpha', kind: 'repo', last_activity: NOW },
  { id: '2', name: 'beta', root: '/home/me/beta', kind: 'repo', last_activity: NOW - 1000 },
]

const claude: CatalogEntry = { id: 'claude', label: 'Claude Code', installed: true, ready: true, models: [], observed: true, prompt: true }

function stubs(inbox: InboxItem[] = []) {
  vi.spyOn(api, 'sessionsWithTotal').mockResolvedValue({ items: [session('s1', 'alpha', 'working'), session('s2', 'beta', 'idle')], total: 2 })
  vi.spyOn(projectsApi, 'list').mockResolvedValue(projects)
  vi.spyOn(api, 'inbox').mockResolvedValue({ items: inbox, max: 500 })
  vi.spyOn(api, 'work').mockResolvedValue({ now: NOW, day_start: NOW, sessions: [], hive: 'off', queued: [], repos: [], totals: { live: 0, working: 0, waiting_you: 0, today_usd: 0, machine_today_usd: 0 } })
  vi.spyOn(api, 'agentCatalog').mockResolvedValue({ agents: [claude] } as unknown as Awaited<ReturnType<typeof api.agentCatalog>>)
  vi.spyOn(api, 'subscriptions').mockResolvedValue({ agents: [] } as unknown as Awaited<ReturnType<typeof api.subscriptions>>)
  vi.spyOn(api, 'chats').mockResolvedValue({ items: chats, total: chats.length, chats: chats.length, archived: 0 })
  vi.spyOn(api, 'limits').mockResolvedValue(limits)
  // No app has reported its tabs: Continue lists the live sessions.
  vi.spyOn(api, 'tabs').mockResolvedValue({ known: false, at: 0, sessions: [], items: [] })
}

let limits: LimitsAnswer = {}

let chats: SessionSummary[] = []

beforeEach(() => {
  vi.restoreAllMocks()
  chats = []
  limits = {}
  localStorage.clear()
  location.hash = '#/'
})

const openChats = () => fireEvent.click(screen.getByRole('button', { name: /^Chats/ }))

describe('PhoneHome', () => {
  // Owner, 2026-10-19 (translated): the phone Home as it was in 0.134.0, no
  // projects list; owner, 2026-12-10: no chat field on it at all, New chat
  // opens a screen of its own.
  it('keeps projects and any chat field off the phone home', async () => {
    stubs()
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    expect(screen.queryByRole('region', { name: 'Projects' })).toBeNull()
    const toggle = screen.getByRole('button', { name: /^Chats/ })
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    openChats()
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
    expect(document.querySelector('textarea')).toBeNull()
    expect(screen.getByRole('link', { name: 'New chat' }).getAttribute('href')).toBe('#/chats/new')
  })

  it('New agent opens the New agent sheet', async () => {
    stubs()
    const spawn = vi.spyOn(api, 'spawn')
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    fireEvent.click(screen.getByRole('button', { name: 'New agent' }))
    expect(await screen.findByRole('dialog', { name: 'New agent' })).toBeTruthy()
    expect(spawn).not.toHaveBeenCalled()
  })

  it('preserves a session route when the kept home mounts after a tablet becomes narrow', async () => {
    stubs()
    window.history.replaceState(null, '', '/#/session/s1?tab=chat')
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    expect(window.location.hash).toBe('#/session/s1?tab=chat')
  })

  it('lists the sessions to continue and what was saved', async () => {
    stubs([{ id: 7, text: 'an idea for later', files: [], created_at: NOW - 1000 }])
    render(<PhoneHome />)
    expect(await screen.findByText('work in alpha')).toBeTruthy()
    expect(screen.getByText('work in beta')).toBeTruthy()
    // Saved is folded by default: one line, then the rows once unfolded.
    fireEvent.click(await screen.findByRole('button', { name: 'Saved' }))
    expect(await screen.findByText('an idea for later')).toBeTruthy()
    expect(screen.getByText('Full dashboard').closest('a')?.getAttribute('href')).toBe('#/home')
  })

  it('starts an agent session in the project picked under New agent, with the typed words as its first message', async () => {
    stubs()
    const spawn = vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'new1', cwd: '/home/me/beta' })
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    fireEvent.click(screen.getByRole('button', { name: 'New agent' }))
    const sheet = await screen.findByRole('dialog', { name: 'New agent' })
    fireEvent.click(await within(sheet).findByRole('button', { name: /beta/ }))
    fireEvent.change(within(sheet).getByLabelText('First message'), { target: { value: 'fix the flaky test' } })
    fireEvent.click(await within(sheet).findByRole('button', { name: 'Start Claude Code in beta' }))
    await waitFor(() => expect(spawn).toHaveBeenCalled())
    expect(spawn.mock.calls[0]![0]).toMatchObject({ cwd: '/home/me/beta', prompt: 'fix the flaky test' })
    expect(spawn.mock.calls[0]![0]).not.toHaveProperty('chat')
    await waitFor(() => expect(location.hash).toBe('#/session/new1?tab=chat'))
  })

  // Owner, 2026-12-11: a session on the computer from the phone in a new
  // folder, or any folder, not only a listed project.
  it('starts in a New folder made by the spawn under the folder picker root', async () => {
    stubs()
    const browse = vi.spyOn(api, 'browse').mockResolvedValue({ dir: '/home/me', parent: '', root: '/home/me', entries: [] })
    const mkdir = vi.spyOn(api, 'browseMkdir')
    const spawn = vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'new2', cwd: '/home/me/fresh' })
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    fireEvent.click(screen.getByRole('button', { name: 'New agent' }))
    const sheet = await screen.findByRole('dialog', { name: 'New agent' })
    fireEvent.click(within(sheet).getByRole('button', { name: /^More/ }))
    fireEvent.click(within(sheet).getByRole('button', { name: /^New folder/ }))
    await within(sheet).findByText('In /home/me')
    const name = within(sheet).getByLabelText('New folder name')
    fireEvent.change(name, { target: { value: 'a/b' } })
    expect(within(sheet).getByText('A folder name, not a path.')).toBeTruthy()
    fireEvent.change(name, { target: { value: 'fresh' } })
    fireEvent.click(within(sheet).getByRole('button', { name: 'Start Claude Code in fresh' }))
    await waitFor(() => expect(spawn).toHaveBeenCalled())
    expect(spawn.mock.calls[0]![0]).toMatchObject({ cwd: '/home/me/fresh', create: true })
    // The spawn makes the folder: a paired phone may not call mkdir itself.
    expect(mkdir).not.toHaveBeenCalled()
    expect(browse).toHaveBeenCalledWith()
    await waitFor(() => expect(location.hash).toBe('#/session/new2?tab=chat'))
  })

  it('starts in Other folder: walks in, up, and uses the folder shown', async () => {
    stubs()
    const listings: Record<string, Awaited<ReturnType<typeof api.browse>>> = {
      '': { dir: '/home/me', parent: '', root: '/home/me', entries: [{ name: 'dev', path: '/home/me/dev', repo: false }] },
      '/home/me/dev': { dir: '/home/me/dev', parent: '/home/me', root: '/home/me', entries: [{ name: 'scratch', path: '/home/me/dev/scratch', repo: false }] },
      '/home/me/dev/scratch': { dir: '/home/me/dev/scratch', parent: '/home/me/dev', root: '/home/me', entries: [] },
    }
    vi.spyOn(api, 'browse').mockImplementation(async (dir = '') => listings[dir]!)
    const spawn = vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'new3', cwd: '/home/me/dev/scratch' })
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    fireEvent.click(screen.getByRole('button', { name: 'New agent' }))
    const sheet = await screen.findByRole('dialog', { name: 'New agent' })
    fireEvent.click(within(sheet).getByRole('button', { name: /^More/ }))
    fireEvent.click(within(sheet).getByRole('button', { name: /^Other folder/ }))
    expect(within(sheet).getByRole('button', { name: /^Start Claude Code/ }).hasAttribute('disabled')).toBe(true)
    fireEvent.click(await within(sheet).findByRole('button', { name: 'dev' }))
    fireEvent.click(await within(sheet).findByRole('button', { name: 'scratch' }))
    await within(sheet).findByText('No folders in here.')
    fireEvent.click(within(sheet).getByRole('button', { name: 'Up to dev' }))
    fireEvent.click(await within(sheet).findByRole('button', { name: 'scratch' }))
    await within(sheet).findByText('No folders in here.')
    fireEvent.click(within(sheet).getByRole('button', { name: 'Use this folder' }))
    expect(within(sheet).queryByRole('button', { name: 'Use this folder' })).toBeNull()
    fireEvent.click(within(sheet).getByRole('button', { name: 'Start Claude Code in scratch' }))
    await waitFor(() => expect(spawn).toHaveBeenCalled())
    expect(spawn.mock.calls[0]![0]).toMatchObject({ cwd: '/home/me/dev/scratch' })
    expect(spawn.mock.calls[0]![0]).not.toHaveProperty('create')
    // The project remembered last stays the sheet's next pick.
    expect(JSON.parse(localStorage.getItem('caprock.phone.choice') ?? '{}').root ?? '').not.toBe('/home/me/dev/scratch')
  })

  // Owner, 2026-11-18: where New agent offers Add subscription, the phone
  // says where it is done; a line, not a button (a paired device adds none).
  it('says under New agent\'s More where a subscription is added, under Runs on or alone', async () => {
    const sub = (id: string, label: string) => ({ id, agent: 'claude', label, default: id === 'default', dir: '', signed_in: true, login_command: '', windows: [], sessions_7d: 0, cost_7d_usd: 0, running: 0 })
    for (const list of [[], [sub('default', 'Own')], [sub('default', 'Own'), sub('work', 'Work')]]) {
      stubs()
      vi.mocked(api.subscriptions).mockResolvedValue({ agents: [{ agent: 'claude', label: 'Claude Code', installed: true, subscriptions: list }] } as unknown as Awaited<ReturnType<typeof api.subscriptions>>)
      const view = render(<PhoneHome />)
      await screen.findByText('work in alpha')
      fireEvent.click(screen.getByRole('button', { name: 'New agent' }))
      const sheet = await screen.findByRole('dialog', { name: 'New agent' })
      fireEvent.click(within(sheet).getByRole('button', { name: /^More/ }))
      const hint = await within(sheet).findByText(ADD_SUBSCRIPTION_HINT)
      expect(hint.tagName).toBe('P')
      if (list.length > 1) {
        const work = within(sheet).getByRole('button', { name: /^Work/ })
        expect(work.compareDocumentPosition(hint) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      }
      view.unmount()
      vi.restoreAllMocks()
    }
  })

  it('lists the running chats apart from the work, with the way to all of them', async () => {
    chats = [session('c1', 'chat · Oct 16, 10:10', 'idle', { chat: true, name: 'Monads, explained' })]
    stubs()
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [session('s1', 'alpha', 'working'), { ...chats[0]!, description: 'chat words' }], total: 2 })
    render(<PhoneHome />)
    const section = await screen.findByRole('region', { name: 'Chats' })
    await screen.findByText('Chats · 1')
    openChats()
    expect(section.textContent).toContain('Monads, explained')
    expect(screen.getByText('Monads, explained').closest('a')?.getAttribute('href')).toBe('#/chats/c1')
    expect(section.querySelector('[data-earlier-chats]')?.getAttribute('href')).toBe('#/chats')
    // Continue is the work: the chat is not in it.
    expect(screen.getByText('work in alpha')).toBeTruthy()
    expect(screen.queryByText('chat words')).toBeNull()
  })

  // Owner, 2026-12-10 (translated): "from the home screen I want to see only
  // the active chats; the ended ones open by some tap".
  it('lists only the running chats, newest first, and counts the ended ones under Earlier', async () => {
    chats = [
      session('c1', 'chat', 'idle', { chat: true, name: 'Running one' }),
      session('c2', 'chat', 'idle', { chat: true, name: 'Ended one', status: 'ended' }),
      session('c3', 'chat', 'working', { chat: true, name: 'Running two' }),
      session('c4', 'chat', 'idle', { chat: true, name: 'Ended two', status: 'ended' }),
    ]
    stubs()
    render(<PhoneHome />)
    await screen.findByText('Chats · 4')
    openChats()
    const section = screen.getByRole('region', { name: 'Chats' })
    expect([...section.querySelectorAll('li')].map((li) => li.textContent?.includes('Running one') ? 'c1' : li.textContent?.includes('Running two') ? 'c3' : '?')).toEqual(['c1', 'c3'])
    expect(section.textContent).not.toContain('Ended one')
    const earlier = section.querySelector('[data-earlier-chats]')!
    expect(earlier.textContent).toBe('Earlier · 2')
    expect(earlier.getAttribute('href')).toBe('#/chats')
  })

  it('says No active chats when every chat has ended, with Earlier below', async () => {
    chats = [session('c2', 'chat', 'idle', { chat: true, name: 'Ended one', status: 'ended' })]
    stubs()
    render(<PhoneHome />)
    await screen.findByText('Chats · 1')
    openChats()
    const section = screen.getByRole('region', { name: 'Chats' })
    expect(section.querySelector('[data-no-active-chats]')?.textContent).toBe('No active chats')
    expect(section.querySelector('[data-earlier-chats]')?.textContent).toBe('Earlier · 1')
  })

  it('leaves the count off Earlier when not every chat was read', async () => {
    chats = [session('c1', 'chat', 'idle', { chat: true, name: 'Running one' })]
    stubs()
    vi.mocked(api.chats).mockResolvedValue({ items: chats, total: 40, chats: 40, archived: 0 })
    render(<PhoneHome />)
    await screen.findByText('Chats · 40')
    openChats()
    expect(document.querySelector('[data-earlier-chats]')?.textContent).toBe('Earlier')
  })

  // Owner, 2026-10-23: the way to the full dashboard was a faint line.
  it('ends with a Full dashboard row: a title, what is there, a chevron, to #/home', async () => {
    stubs()
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    const row = screen.getByText('Full dashboard').closest('a')!
    expect(row.getAttribute('href')).toBe('#/home')
    expect(row.hasAttribute('data-full-dashboard')).toBe(true)
    expect(row.textContent).toContain('New session, all projects and sessions, settings')
    expect(row.className).toContain('rounded-[12px]')
    expect(row.querySelector('svg')).not.toBeNull()
  })

  // Owner, 2026-10-27 (translated: "do both"): the Week card to the phone's
  // share menu, one quiet row just above Full dashboard.
  it('offers Share your week as the row before Full dashboard', async () => {
    stubs()
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    const share = document.querySelector('[data-phone-share-week]')!
    expect(share.textContent).toContain('Share your week')
    expect(share.nextElementSibling?.hasAttribute('data-full-dashboard')).toBe(true)
  })

  it('opens Save filled in from another app\'s share', async () => {
    stubs()
    window.history.replaceState(null, '', '/?title=Issue&text=https%3A%2F%2Fexample.com%2F1#/')
    render(<PhoneHome />)
    await screen.findByRole('dialog', { name: 'Save' })
    expect((screen.getByLabelText('What to save') as HTMLTextAreaElement).value).toBe('Issue\nhttps://example.com/1')
    expect(window.location.search).toBe('')
  })
})

// Owner, 2026-10-21: the recommended set — New chat filled, Continue,
// Releases and Saved fold, one Limits line, context and subagents on rows.
describe('PhoneHome folds, limits and rows', () => {
  afterEach(() => { vi.useRealTimers() })
  const header = (name: string) => screen.getByRole('button', { name })

  it('opens with Continue open, Saved folded to one line, and the Waiting card never folds', async () => {
    stubs([{ id: 7, text: 'an idea for later', files: [], created_at: NOW - 2 * 3600_000 }])
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [
      session('s1', 'alpha', 'working'), session('s2', 'beta', 'idle'), session('s3', 'gamma', 'waiting-on-you', { owned: false }),
    ], total: 3 })
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    expect(header('Continue').getAttribute('aria-expanded')).toBe('true')
    const saved = await screen.findByRole('region', { name: 'Saved' })
    expect(header('Saved').getAttribute('aria-expanded')).toBe('false')
    expect(saved.querySelector('[data-fold-summary]')?.textContent).toBe('1 · newest 2h ago: “an idea for later”')
    expect(saved.querySelector('ul')).toBeNull()
    // Folding Continue leaves the counts.
    fireEvent.click(header('Continue'))
    expect(screen.queryByText('work in alpha')).toBeNull()
    expect(screen.getByRole('region', { name: 'Continue' }).querySelector('[data-fold-summary]')?.textContent).toBe('1 need you · 1 working · 1 idle')
    expect(JSON.parse(localStorage.getItem(FOLDS_KEY)!)).toEqual({ continue: true, releases: true, saved: true })
  })

  it('names the Needs you session as its Continue row does: the name it was given, then the project', async () => {
    stubs()
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [
      session('s1', 'zen-onboard', 'waiting-on-you', { name: 'stage-prod-db', description: 'stage-prod-db', activity: { health: 'waiting-on-you', phrase: '', at: '', need: { reason: 'question', text: 'Which one, 1 or 2?' } } } as Partial<SessionSummary>),
    ], total: 1 })
    render(<PhoneHome />)
    const card = await screen.findByRole('region', { name: 'Needs you' })
    expect(card.querySelector('[data-needs-title]')?.textContent).toBe('stage-prod-db')
    expect(card.querySelector('[data-needs-project]')?.textContent).toBe('zen-onboard')
  })

  it('keeps the folds on this device and falls back to the defaults on a broken entry', async () => {
    localStorage.setItem(FOLDS_KEY, JSON.stringify({ continue: true, saved: false }))
    stubs([{ id: 7, text: 'an idea for later', files: [], created_at: NOW - 1000 }])
    const { unmount } = render(<PhoneHome />)
    await screen.findByText('an idea for later')
    expect(screen.queryByText('work in alpha')).toBeNull()
    unmount()
    localStorage.setItem(FOLDS_KEY, '{not json')
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    expect(header('Saved').getAttribute('aria-expanded')).toBe('false')
  })

  // Owner, 2026-12-16 (translated): "On my phone I can't start an agent
  // session, only a chat". New agent is one full-width button above Chats;
  // New chat stays the filled pill in the Chats row, alone there.
  it('New agent is the full-width button above Chats, New chat the filled pill in the Chats row', async () => {
    stubs()
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    const agent = screen.getByRole('button', { name: 'New agent' })
    expect(agent.className).toContain('bg-accent')
    expect(agent.className).toContain('w-full')
    expect(agent.hasAttribute('disabled')).toBe(false)
    const chatsRegion = screen.getByRole('region', { name: 'Chats' })
    expect(agent.compareDocumentPosition(chatsRegion) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    const pill = screen.getByRole('link', { name: 'New chat' })
    expect(pill.className).toContain('bg-accent')
    expect(pill.closest('section')?.getAttribute('aria-label')).toBe('Chats')
    expect(pill.nextElementSibling).toBeNull()
    expect(screen.queryByRole('button', { name: 'New session' })).toBeNull()
  })

  it('draws the Limits line: 5-hour with its reset, the week, amber from 80%, red from 95%, a tap to Cost limits', async () => {
    const at = Math.floor(NOW / 1000)
    limits = { rate_limits: { five_hour: { used_percentage: 82, resets_at: at + 80 * 60 }, seven_day: { used_percentage: 96, resets_at: at + 3 * 86400 } } }
    stubs()
    render(<PhoneHome />)
    const line = await waitFor(() => { const el = document.querySelector<HTMLAnchorElement>('[data-phone-limits]'); expect(el).toBeTruthy(); return el! })
    expect(line.getAttribute('href')).toBe('#/cost?section=limits')
    expect(line.querySelector('[data-limit-main]')?.textContent).toBe('5h 82%')
    expect(line.querySelector('[data-limit-main]')?.className).toContain('text-warn')
    expect(line.textContent).toContain('↻ 1h 20m')
    expect(line.querySelector('[data-limit-week]')?.textContent).toBe('week 96%')
    expect(line.querySelector('[data-limit-week]')?.className).toContain('text-danger')
  })

  it("shows Codex's windows when Claude Code has none", async () => {
    limits = { codex_rate_limits: { five_hour: { used_percentage: 12, resets_at: Math.floor(NOW / 1000) + 3600 } } }
    stubs()
    render(<PhoneHome />)
    const line = await waitFor(() => { const el = document.querySelector('[data-phone-limits]'); expect(el).toBeTruthy(); return el! })
    expect(line.textContent).toContain('Codex')
    expect(line.querySelector('[data-limit-main]')?.className).not.toMatch(/text-(warn|danger)/)
  })

  it('draws no Limits line when no window is known', async () => {
    stubs()
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    await waitFor(() => expect(api.limits).toHaveBeenCalled())
    expect(document.querySelector('[data-phone-limits]')).toBeNull()
  })

  it('reads the limits on opening only, never on a timer', async () => {
    stubs()
    vi.useFakeTimers({ shouldAdvanceTime: true })
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    expect(api.limits).toHaveBeenCalledTimes(1)
    await act(async () => { vi.advanceTimersByTime(10 * 60_000) })
    expect(api.limits).toHaveBeenCalledTimes(1)
  })

  it('says the context and the subagents on a live Continue row, amber from 80%', async () => {
    stubs()
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [
      session('s1', 'alpha', 'working', { context: { tokens: 1, window: 1, pct: 84.2, next_call_usd: 0 }, live_subagents: 3 }),
      session('s2', 'beta', 'idle', { context: { tokens: 1, window: 1, pct: 38, next_call_usd: 0 } }),
      session('s3', 'gamma', 'idle', { status: 'ended', context: { tokens: 1, window: 1, pct: 90, next_call_usd: 0 } }),
    ], total: 3 })
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    const metas = [...document.querySelectorAll('[data-row-meta]')]
    expect(metas.map((m) => m.textContent)).toEqual(['context 84%· 3 subagents', 'context 38%'])
    expect(metas[0]!.querySelector('.text-warn')).toBeTruthy()
    expect(metas[1]!.querySelector('.text-warn')).toBeNull()
  })

  // The owner, 2026-11-22: a stuck agent is seen without opening it (lib/stalled.ts).
  it('says "no reply 2d" in amber on a row whose turn got no reply', async () => {
    stubs()
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [
      session('s1', 'alpha', 'idle', { turn_open: true, last_event_at: NOW - 2 * 86_400_000, worked_at: NOW - 2 * 86_400_000 }),
      session('s2', 'beta', 'idle', { last_event_at: NOW - 2 * 86_400_000 }),
    ], total: 2 })
    render(<PhoneHome />)
    await screen.findByText('work in alpha')
    const stalled = [...document.querySelectorAll('[data-stalled]')]
    expect(stalled.map((s) => s.textContent)).toEqual(['no reply 2d'])
    expect(stalled[0]).toHaveAttribute('title', 'Your last message got no reply. Open it to send again.')
    expect(document.querySelector('[data-continue-row="s1"] [data-stalled-dot]')!.className).toContain('bg-warn')
    expect(document.querySelector('[data-continue-row="s2"] [data-stalled-dot]')).toBeNull()
    // Folded, the summary counts it as its row reads: no reply, not idle.
    fireEvent.click(screen.getByRole('button', { name: 'Continue' }))
    const summary = screen.getByRole('region', { name: 'Continue' }).querySelector('[data-fold-summary]')!
    expect(summary.textContent).toBe('1 no reply · 1 idle')
    expect(summary.querySelector('[data-continue-stalled]')).toHaveAttribute('title', 'Your last message got no reply. Open it to send again.')
  })

  // The owner, 2026-11-27 (translated): "on the phone I see the session status 'done'".
  it('says "Background · 1 agent", working, on a row whose turn ended waiting on a background subagent', async () => {
    stubs()
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [
      session('s1', 'alpha', 'done', { activity: { health: 'done', phrase: 'waiting on background work · 1 agent', at: '', background: 1 } } as Partial<SessionSummary>),
      session('s2', 'beta', 'done'),
    ], total: 2 })
    render(<PhoneHome />)
    await screen.findByText('alpha')
    const row = document.querySelector('[data-continue-row="s1"]')!
    expect(row.textContent).toContain('Background · 1 agent')
    expect(row.textContent).not.toContain('done')
    expect(row.textContent).not.toContain('waiting on background work')
    expect(row.firstElementChild!.className).toContain('bg-ok')
    expect(document.querySelector('[data-continue-row="s2"]')!.textContent).toContain('done')
    fireEvent.click(screen.getByRole('button', { name: 'Continue' }))
    expect(screen.getByRole('region', { name: 'Continue' }).querySelector('[data-fold-summary]')!.textContent).toBe('1 working · 1 done')
  })
})

// Owner, 2026-10-22 (translated): the phone shows the sessions open as tabs
// on the computer, in a stable position — a row never moves because of what
// it is doing.
describe("PhoneHome Continue mirrors the computer's tabs", () => {
  afterEach(() => { vi.useRealTimers() })
  const rows = () => [...document.querySelectorAll<HTMLElement>('[data-continue-row]')]
  const order = () => rows().map((r) => r.dataset.continueRow)
  const tabbed = (items: SessionSummary[]) => ({ known: true, at: NOW, sessions: items.map((s) => s.session_id), items })

  it('lists the tabs in strip order, leaves out a session Caprock did not start, and keeps each row in place as its state changes', async () => {
    stubs()
    const web = session('web', 'caprock-web', 'idle', { name: 'site copy' })
    const cap = session('cap', 'caprock', 'working', { name: 'phone tabs' })
    const ops = session('ops', 'caprock-ops', 'idle', { name: 'deploy' })
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [session('bg', 'caprock-web', 'working', { name: 'background', owned: false }), cap, web, ops], total: 4 })
    vi.mocked(api.tabs).mockResolvedValue(tabbed([cap, web, ops]))
    vi.useFakeTimers({ shouldAdvanceTime: true })
    render(<PhoneHome />)
    await screen.findByText('site copy')
    expect(order()).toEqual(['cap', 'web', 'ops'])
    expect(screen.queryByText('background')).toBeNull()
    expect(screen.getByRole('region', { name: 'Continue' }).dataset.continueSource).toBe('tabs')
    const opsRow = rows()[2]
    // ops starts working and cap waits on you: nobody moves, no row is drawn anew.
    vi.mocked(api.tabs).mockResolvedValue(tabbed([
      { ...cap, activity: { health: 'waiting-on-you', phrase: '', at: '' } } as unknown as SessionSummary,
      web,
      { ...ops, activity: { health: 'working', phrase: 'running tests', at: '' } } as unknown as SessionSummary,
    ]))
    await act(async () => { vi.advanceTimersByTime(6000) })
    await waitFor(() => expect(screen.getByText('caprock-ops · running tests')).toBeTruthy())
    expect(order()).toEqual(['cap', 'web', 'ops'])
    expect(rows()[2]).toBe(opsRow)
    // A drag on the computer is followed.
    vi.mocked(api.tabs).mockResolvedValue(tabbed([ops, cap, web]))
    await act(async () => { vi.advanceTimersByTime(6000) })
    await waitFor(() => expect(order()).toEqual(['ops', 'cap', 'web']))
  })

  // Owner, 2026-12-23: the phone listed sessions the Mac showed nowhere in
  // sight. The Mac's sidebar heads them *Running, no tab*; so does Continue.
  it('puts the sessions running with no tab under Running, no tab, as the Mac does', async () => {
    stubs()
    const cap = session('cap', 'caprock', 'working', { name: 'phone tabs' })
    const timer = session('timer', 'caprock-ops', 'working', { name: 'ops-timer', started_at: 5 } as Partial<SessionSummary>)
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [cap, timer], total: 2 })
    vi.mocked(api.tabs).mockResolvedValue(tabbed([cap]))
    render(<PhoneHome />)
    await screen.findByText('ops-timer')
    expect(order()).toEqual(['cap', 'timer'])
    const heading = document.querySelector('[data-untabbed-heading]')
    expect(heading?.textContent).toBe('Running, no tab')
    expect(heading?.previousElementSibling?.querySelector('[data-continue-row]')?.getAttribute('data-continue-row')).toBe('cap')
    expect(heading?.nextElementSibling?.querySelector('[data-continue-row]')?.getAttribute('data-continue-row')).toBe('timer')
  })

  it('draws no Running, no tab heading when every row is a tab', async () => {
    stubs()
    const cap = session('cap', 'caprock', 'working', { name: 'phone tabs' })
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: [cap], total: 1 })
    vi.mocked(api.tabs).mockResolvedValue(tabbed([cap]))
    render(<PhoneHome />)
    await screen.findByText('phone tabs')
    expect(document.querySelector('[data-untabbed-heading]')).toBeNull()
  })

  it('without tabs from the computer lists the live sessions oldest first, and activity moves nobody', async () => {
    stubs()
    const list = (busy: string) => ['a', 'b', 'c'].map((id, i) => session(id, `p${id}`, id === busy ? 'working' : 'idle', { started_at: NOW - (3 - i) * 60_000, worked_at: id === busy ? NOW : NOW - 600_000 }))
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: list('a'), total: 3 })
    vi.useFakeTimers({ shouldAdvanceTime: true })
    render(<PhoneHome />)
    await screen.findByText('work in pa')
    expect(order()).toEqual(['a', 'b', 'c'])
    vi.mocked(api.sessionsWithTotal).mockResolvedValue({ items: list('c'), total: 3 })
    await act(async () => { vi.advanceTimersByTime(6000) })
    await waitFor(() => expect(api.sessionsWithTotal).toHaveBeenCalledTimes(2))
    expect(order()).toEqual(['a', 'b', 'c'])
  })
})
