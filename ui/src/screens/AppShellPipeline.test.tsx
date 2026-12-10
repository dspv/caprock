/**
 * The Pipeline in the app (.ai/21-app.md § What the user sees): a page of
 * the Dashboard tab, its tab only when pinned, ⌘P there and back, and the
 * session deck that used to sit under an
 * agent's terminal, gone since 2026-10-20 — ⌘B does nothing now.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { SessionSummary } from '@/lib/api'
import { AppShell } from './AppShell'
// The screens AppShell loads lazily, loaded with this file instead. The first
// ⌘D here transformed the whole dashboard inside its test's 5 s budget, and
// on a busy machine that alone timed the test out (6.1 s under load).
import '@/App'
import '@/screens/Pipeline'

vi.mock('@/components/TerminalPane', () => ({
  TerminalPane: ({ sessionId, active }: { sessionId: string; active: boolean }) => (
    <div data-testid={`pane-${sessionId}`} data-active={String(active)} />
  ),
}))
vi.mock('@/components/PermissionPrompt', async (orig) => ({
  ...(await orig<typeof import('@/components/PermissionPrompt')>()),
  PermissionPrompt: () => null,
}))

function sess(p: Partial<SessionSummary>): SessionSummary {
  return {
    session_id: 's', cwd: '/w/app', repo_root: '/w/app', project: 'app', model: 'claude-opus-5', started_at: 0, last_event_at: 1, status: 'active',
    transcript_path: '', has_hooks: true, has_transcript: true, git_branch: 'main', version: '', owned: true,
    stats: { session_id: 's', turns: 3, tool_calls: 5, files_touched: 1, tokens_in: 10, tokens_out: 20, cache_read: 0, cache_write: 0, cost_usd: 0.42 },
    activity: { phrase: '', at: '', health: 'working' },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
    ...p,
  } as SessionSummary
}

const sessions = [sess({ session_id: 'agent-1', title: 'Fix the login bug' })]
const h = vi.hoisted(() => ({ asked: 0 }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: async () => ({ version: 'v0.0.0', claude_available: true }),
      sessions: async () => sessions,
      summary: async () => ({ cost_usd: 0, savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 }, projects: [] }),
      permission: async () => ({ permission: null }),
      diff: async () => ({ root: '/w/app', branch: 'main', files: [], stat: '' }),
      editors: async () => ({ editors: [], preferred: '' }),
      recentEvents: async () => [],
      subagents: async () => ({ working: [], finished: 0 }),
      recentMainEvents: async () => { h.asked++; return [] },
    },
  }
})

beforeEach(() => {
  localStorage.clear()
  // Most of these were written for the Tree sidebar; Flat, a new viewer's default, has its own tests.
  localStorage.setItem('caprock.app.sidebar-grouped', 'on')
  // Unfolded, as these were written; folded is the default since 2026-11-05 (sidebar V1).
  localStorage.setItem('caprock.app.project-open', JSON.stringify(['dir:/w/app', 'dir:/w/other', '1', 'other-folders']))
  sessionStorage.clear()
  h.asked = 0
  vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 404 })))
  location.hash = '#/app'
  vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

async function openAgent() {
  render(<AppShell />)
  await waitFor(() => expect(document.querySelector('[data-project-row]')).toBeTruthy())
  act(() => { fireEvent.keyDown(window, { key: 'k', code: 'KeyK', metaKey: true }) })
  const input = screen.getByRole('combobox', { name: 'Search' })
  fireEvent.change(input, { target: { value: 'Fix the login bug' } })
  fireEvent.click(screen.getAllByRole('option').find((o) => o.textContent?.startsWith('Fix the login bug'))!)
  await screen.findByRole('tab', { name: /Fix the login bug/ })
}

const deck = () => screen.queryByRole('region', { name: 'Session deck' })
const pipelineButton = () => document.querySelector<HTMLButtonElement>('[data-pipeline-button]')!
const cmdB = () => act(() => { fireEvent.keyDown(window, { key: 'b', code: 'KeyB', metaKey: true }) })

describe('the Pipeline in the app, and no session deck', () => {
  it('draws no session deck and no Deck button, and ⌘B does nothing', async () => {
    await openAgent()
    expect(deck()).toBeNull()
    expect(document.querySelector('[data-deck-toggle]')).toBeNull()
    const before = location.hash
    cmdB()
    expect(deck()).toBeNull()
    expect(document.querySelector('[data-deck]')).toBeNull()
    expect(location.hash).toBe(before)
    expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true')
  })

  // Owner, 2026-10-14, translated: "it feels like quick access to the CI/CD
  // page is missing": ⌘P (⇧⌘B alias) brings the Pipeline to the front and,
  // from there, goes back. Since 2026-12-10 (owner, after a first-time
  // user's review) it is a page of the Dashboard tab, as Cost and Week are,
  // and a tab of its own only after *Pin as tab*.
  const pipelineTab = () => screen.getByRole('tab', { name: 'Pipeline' })
  const dashboardTab = () => screen.getByRole('tab', { name: /^Dashboard/ })
  const dashboardPipeline = () => waitFor(() => {
    const v = document.querySelector('[data-dashboard-view]:not([hidden]) [data-kept-screen="pipeline"]:not([hidden]) [data-prs-tab]')
    if (!v) throw new Error('no Pipeline page in the Dashboard tab')
    return v
  }, { timeout: 5000 })
  const pinnedPipeline = () => waitFor(() => {
    const v = document.querySelector('[data-pipeline-view]:not([hidden]) [data-prs-tab]')
    if (!v) throw new Error('no pinned Pipeline tab')
    return v
  }, { timeout: 5000 })
  const cmdP = () => act(() => { fireEvent.keyDown(window, { key: 'p', code: 'KeyP', metaKey: true }) })
  const pin = async () => fireEvent.click(await waitFor(() => {
    const b = document.querySelector<HTMLElement>('[data-dashboard-view]:not([hidden]) [data-pipeline-pin]')
    if (!b) throw new Error('no Pin as tab')
    return b
  }, { timeout: 5000 }))

  it('opens the Pipeline in the Dashboard tab on ⌘P and goes back to the tab before on ⌘P or Back', async () => {
    await openAgent()
    cmdP()
    expect(location.hash).toBe('#/pipeline?of=agent-1')
    await dashboardPipeline()
    expect(dashboardTab()).toHaveAttribute('aria-selected', 'true')
    // No tab of its own: a Dashboard page never opens one.
    expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull()
    expect(document.querySelector('[data-pipeline-view]')).toBeNull()
    expect(pipelineButton()).toHaveAttribute('aria-current', 'true')
    cmdP()
    await waitFor(() => expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true'))
    // Again, then Back returns.
    cmdP()
    await dashboardPipeline()
    fireEvent.click(document.querySelector('[data-dashboard-view]:not([hidden]) [data-kept-screen="pipeline"] [data-prs-back]')!)
    await waitFor(() => expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true'))
    expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull()
  })

  it('opens from the dashboard’s nav inside the Dashboard tab, drawn once', async () => {
    await openAgent()
    act(() => { fireEvent.keyDown(window, { key: 'd', code: 'KeyD', metaKey: true }) })
    const nav = await screen.findByRole('link', { name: 'Pipeline' }, { timeout: 5000 })
    // The nav's link, followed as the browser would.
    act(() => { location.hash = nav.getAttribute('href')! })
    await dashboardPipeline()
    expect(dashboardTab()).toHaveAttribute('aria-selected', 'true')
    expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull()
    expect(document.querySelectorAll('[data-prs-tab]')).toHaveLength(1)
    expect(screen.getByRole('link', { name: 'Pipeline' })).toHaveAttribute('aria-current', 'page')
  })

  // *Pin as tab* keeps the tab it had from 2026-10-15 for whoever wants it:
  // right after the Dashboard tab, kept across a restart, closed by its × or
  // ⌘W, with a bar that leads back to the Dashboard tab (owner, 2026-10-16,
  // translated: "there must be a button to return to the dashboard").
  it('pins as a tab right after the Dashboard tab, kept across a restart, back to the Dashboard from its bar', async () => {
    await openAgent()
    cmdP()
    await dashboardPipeline()
    await pin()
    await pinnedPipeline()
    expect(pipelineTab()).toHaveAttribute('aria-selected', 'true')
    expect(dashboardTab()).toHaveAttribute('aria-selected', 'false')
    const order = screen.getAllByRole('tab').map((t) => t.getAttribute('aria-label') ?? '')
    expect(order.slice(0, 2)).toEqual(['Dashboard', 'Pipeline'])
    expect(JSON.parse(localStorage.getItem('caprock.app.workspace.v1') ?? '{}')).toMatchObject({ pipelinePinned: true })
    // Pinned, the page offers no second pin.
    expect(document.querySelector('[data-pipeline-view] [data-pipeline-pin]')).toBeNull()
    const bar = document.querySelector('[data-pipeline-view]:not([hidden]) [data-tab-page-bar]')!
    expect(bar.querySelector('[data-page-title]')).toHaveTextContent('Pipeline')
    fireEvent.click(bar.querySelector('[data-back-dashboard]')!)
    await waitFor(() => expect(dashboardTab()).toHaveAttribute('aria-selected', 'true'))
    // The Dashboard tab went back to Home behind the pinned page, not to a second Pipeline.
    expect(location.hash).toBe('#/')
    expect(pipelineTab()).toHaveAttribute('aria-selected', 'false')
  })

  it('opens the Pipeline from the sidebar footer’s button, and goes back on it', async () => {
    await openAgent()
    expect(pipelineButton()).toHaveAccessibleName('Pipeline: every pull request on its way — open, CI, merged, released (⌘P)')
    fireEvent.click(pipelineButton())
    await dashboardPipeline()
    fireEvent.click(pipelineButton())
    await waitFor(() => expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true'))
  })

  // Home's Pipeline card links #/pipeline?repo=… (CICDPanel.test): followed
  // from Home, it is the Dashboard tab's Pipeline page at that repository.
  it('takes Home’s Open Pipeline link to the Dashboard tab’s Pipeline page', async () => {
    location.hash = '#/'
    render(<AppShell />)
    await waitFor(() => expect(dashboardTab()).toHaveAttribute('aria-selected', 'true'))
    act(() => { location.hash = '#/pipeline?repo=%2Fw%2Fapp' })
    await dashboardPipeline()
    expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull()
    cmdP()
    await waitFor(() => expect(location.hash).toBe('#/'))
    expect(dashboardTab()).toHaveAttribute('aria-selected', 'true')
  })

  // Owner, 2026-10-28, translated: "Pipeline should be removable from there".
  it('closes the pinned tab on ⌘W in front and on its × from behind; then ⌘P opens the page again', async () => {
    await openAgent()
    cmdP()
    await dashboardPipeline()
    await pin()
    await pinnedPipeline()
    act(() => { fireEvent.keyDown(window, { key: 'w', code: 'KeyW', metaKey: true }) })
    await waitFor(() => expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull())
    expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true')
    expect(JSON.parse(localStorage.getItem('caprock.app.workspace.v1') ?? '{}').pipelinePinned).toBeUndefined()
    // Pinned again, then closed from behind: the × is in the tab while it is not in front.
    cmdP()
    await dashboardPipeline()
    await pin()
    await pinnedPipeline()
    cmdP()
    await waitFor(() => expect(pipelineTab()).toHaveAttribute('aria-selected', 'false'))
    fireEvent.click(screen.getByRole('button', { name: 'Close tab Pipeline' }))
    expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull()
    expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true')
    // Unpinned, ⌘P is the Dashboard tab's page again.
    cmdP()
    await dashboardPipeline()
    expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull()
  })

  it('drops a stored Pipeline tab, the old automatic one and a pane from before 2026-10-15 alike', async () => {
    localStorage.setItem('caprock.app.workspace.v1', JSON.stringify({ version: 1, activeProject: '', activeByProject: {}, pipeline: true, tabs: [
      { id: 'tab-p', projectId: 'p', root: { type: 'pane', id: 'pane-p', target: { kind: 'prs', sessionId: 'prs:agent-1', of: 'agent-1' } }, focusedPaneId: 'pane-p', title: 'Pipeline · app' },
    ] }))
    render(<AppShell />)
    await waitFor(() => expect(document.querySelector('[data-project-row]')).toBeTruthy())
    expect(screen.queryByRole('tab', { name: /Pipeline/ })).toBeNull()
  })

  it('opens at #/pipeline in the Dashboard tab', async () => {
    location.hash = '#/pipeline'
    render(<AppShell />)
    await dashboardPipeline()
    expect(dashboardTab()).toHaveAttribute('aria-selected', 'true')
    expect(screen.queryByRole('tab', { name: 'Pipeline' })).toBeNull()
  })

  it('is listed in the palette as Open Pipeline, and the bar no longer is', async () => {
    await openAgent()
    act(() => { fireEvent.keyDown(window, { key: 'k', code: 'KeyK', metaKey: true }) })
    fireEvent.change(screen.getByRole('combobox', { name: 'Search' }), { target: { value: 'pipeline' } })
    const options = screen.getAllByRole('option').map((o) => o.textContent ?? '')
    expect(options.some((t) => t.startsWith('Open Pipeline') && t.includes('⌘P'))).toBe(true)
    expect(options.some((t) => t.startsWith('Pipeline bar'))).toBe(false)
  })

  // ⇧⌘B, the Pipeline's key until 2026-10-15, still works, unlisted.
  it('keeps ⇧⌘B as a silent alias of ⌘P', async () => {
    await openAgent()
    const shiftCmdB = () => act(() => { fireEvent.keyDown(window, { key: 'B', code: 'KeyB', metaKey: true, shiftKey: true }) })
    shiftCmdB()
    expect(location.hash).toBe('#/pipeline?of=agent-1')
    await dashboardPipeline()
    shiftCmdB()
    await waitFor(() => expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true'))
  })
})

// Owner, 2026-10-15, translated: "bind shortcuts to the names: ⌘D Dashboard
// (keep ⌘0 too) … ⌘T theme". ⌘T stays New shell, so the theme was ⇧⌘T, and
// Work, the dashboard's page of work on its way, is ⇧⌘W. Since 2026-10-20
// ⇧⌘T reopens the last closed tab and the theme is ⌥⌘P.
describe('keys named after what they open', () => {
  const press = (key: string, mods: { shiftKey?: boolean } = {}) =>
    act(() => { fireEvent.keyDown(window, { key: mods.shiftKey ? key.toUpperCase() : key, code: `Key${key.toUpperCase()}`, metaKey: true, ...mods }) })
  const dashboardTab = () => screen.getByRole('tab', { name: /^Dashboard/ })
  const agentInFront = () => waitFor(() => expect(screen.getByRole('tab', { name: /Fix the login bug/ })).toHaveAttribute('aria-selected', 'true'))

  it('opens the dashboard on ⌘D as ⌘0 does, and from Home at its top goes back to the terminals', async () => {
    await openAgent()
    press('d')
    await waitFor(() => expect(dashboardTab()).toHaveAttribute('aria-selected', 'true'))
    expect(location.hash).toBe('#/')
    press('d')
    await agentInFront()
    act(() => { fireEvent.keyDown(window, { key: '0', code: 'Digit0', metaKey: true }) })
    await waitFor(() => expect(dashboardTab()).toHaveAttribute('aria-selected', 'true'))
  })

  it('opens Work in the Dashboard tab on ⇧⌘W, in the nav second, and goes back to the tab before on ⇧⌘W', async () => {
    await openAgent()
    press('w', { shiftKey: true })
    expect(location.hash).toBe('#/work')
    await waitFor(() => expect(dashboardTab()).toHaveAttribute('aria-selected', 'true'))
    // The tab is selected a render before the dashboard behind it has drawn.
    const work = await screen.findByRole('link', { name: 'Work' })
    expect(work).toHaveAttribute('aria-current', 'page')
    expect([...work.parentElement!.querySelectorAll('a')].map((a) => a.textContent)).toEqual(expect.arrayContaining(['Home', 'Work']))
    expect(work.parentElement!.querySelectorAll('a')[1]).toBe(work)
    press('w', { shiftKey: true })
    await agentInFront()
    // ⌘W stays Close.
    expect(location.hash).not.toBe('#/work')
  })

  it('opens the theme picker on ⌥⌘P, focused on the palette in use, and closes it again', async () => {
    await openAgent()
    expect(document.querySelector('[data-theme-menu]')).toBeNull()
    // Option makes P a π on a Mac; the code is what is read.
    const optCmdP = () => act(() => { fireEvent.keyDown(window, { key: 'π', code: 'KeyP', metaKey: true, altKey: true }) })
    optCmdP()
    await waitFor(() => expect(document.querySelector('[data-theme-menu]')).toBeTruthy())
    expect(document.activeElement).toHaveAttribute('aria-checked', 'true')
    optCmdP()
    await waitFor(() => expect(document.querySelector('[data-theme-menu]')).toBeNull())
    // ⌘T is still New shell, never the theme.
    expect(document.querySelector('[data-theme-menu]')).toBeNull()
  })

  it('lists Open Work and Choose a theme in the palette with their keys', async () => {
    await openAgent()
    act(() => { fireEvent.keyDown(window, { key: 'k', code: 'KeyK', metaKey: true }) })
    fireEvent.change(screen.getByRole('combobox', { name: 'Search' }), { target: { value: 'work' } })
    expect(screen.getAllByRole('option').some((o) => o.textContent?.startsWith('Open Work') && o.textContent.includes('⇧⌘W'))).toBe(true)
    fireEvent.change(screen.getByRole('combobox', { name: 'Search' }), { target: { value: 'theme' } })
    expect(screen.getAllByRole('option').some((o) => o.textContent?.startsWith('Choose a theme') && o.textContent.includes('⌥⌘P'))).toBe(true)
  })
})

// Owner, 2026-10-20: a closed tab comes back from the sidebar's Recently
// closed, or with ⇧⌘T, as in a browser. The agent still runs here, so its
// own tab comes back; nothing is started.
describe('reopening a closed tab', () => {
  const tab = () => screen.queryByRole('tab', { name: /Fix the login bug/ })
  const closeFront = () => act(() => { fireEvent.keyDown(window, { key: 'w', code: 'KeyW', metaKey: true }) })

  it('lists the closed tab under Recently closed and brings it back on ⇧⌘T, then on a click', async () => {
    localStorage.setItem('caprock.app.agent-close', 'keep')
    // Recently closed unfolded (folded to one line by default since 2026-11-05).
    localStorage.setItem('caprock.app.recently-closed-open', 'open')
    await openAgent()
    closeFront()
    await waitFor(() => expect(tab()).toBeNull())
    const row = await waitFor(() => {
      const r = document.querySelector<HTMLElement>('[data-closed-row="agent-1"]')
      expect(r).toBeTruthy()
      return r!
    })
    expect(row.textContent).toContain('Fix the login bug')
    act(() => { fireEvent.keyDown(window, { key: 'T', code: 'KeyT', metaKey: true, shiftKey: true }) })
    await waitFor(() => expect(tab()).toBeTruthy())
    // Reopened: off the list, and no theme picker opened.
    await waitFor(() => expect(document.querySelector('[data-closed-row="agent-1"]')).toBeNull())
    expect(document.querySelector('[data-theme-menu]')).toBeNull()
    closeFront()
    await waitFor(() => expect(tab()).toBeNull())
    fireEvent.click(await waitFor(() => document.querySelector<HTMLElement>('[data-closed-row="agent-1"]')!))
    await waitFor(() => expect(tab()).toBeTruthy())
  })

  // Owner, 2026-11-27: every way a tab closes puts its agent on the list.
  it('lists the tabs a project\'s Close tabs closed', async () => {
    localStorage.setItem('caprock.app.recently-closed-open', 'open')
    await openAgent()
    fireEvent.click(screen.getAllByRole('button', { name: /^More for .*close its tabs/ })[0]!)
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Close its/ }))
    await waitFor(() => expect(tab()).toBeNull())
    await waitFor(() => expect(document.querySelector('[data-closed-row="agent-1"]')).toBeTruthy())
  })

  it('says so on ⇧⌘T with nothing closed', async () => {
    await openAgent()
    act(() => { fireEvent.keyDown(window, { key: 'T', code: 'KeyT', metaKey: true, shiftKey: true }) })
    expect(await screen.findByText('No closed tab to reopen.')).toBeInTheDocument()
  })
})
