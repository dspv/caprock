/**
 * A session ended somewhere else (owner, 2026-12-03, translated: "When I end
 * a session on the phone, on the computer it still hangs in the open tabs,
 * and when you open it there is a connection error, which is misleading").
 * Its tab here closes, as ending it from this window does, with a toast and
 * a Recently closed row — whether the terminal heard the exit (`stopped`
 * on its frame) or, out of sight, only the session list says it ended
 * (lib/endedTabs.ts).
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AgentExit, SessionSummary } from '@/lib/api'
import { AppShell } from './AppShell'
import { loadRecentlyClosed } from '@/lib/recentlyClosed'
import { WORKSPACE_KEY } from '@/lib/tabs'
import '@/App'

// The pane is a button that "exits" its session as the terminal's exit
// frame does, `stopped` as the daemon marks it.
vi.mock('@/components/TerminalPane', () => ({
  TerminalPane: ({ sessionId, onExit }: { sessionId: string; onExit?: (code: number, unexpected?: boolean, stopped?: boolean) => void }) => (
    <button type="button" data-testid={`pane-${sessionId}`} onClick={() => onExit?.(0, false, true)}>exit {sessionId}</button>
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

const h = vi.hoisted(() => ({
  status: 'active' as 'active' | 'ended',
  exit: null as AgentExit | null,
  shells: [] as { cwd?: string; replaces?: string }[],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: async () => ({ version: 'v0.0.0', claude_available: true }),
      sessions: async () => [sess({ session_id: 'agent-1', title: 'Ops scripts', status: h.status })],
      summary: async () => ({ cost_usd: 0, savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 }, projects: [] }),
      permission: async () => ({ permission: null }),
      diff: async () => ({ root: '/w/app', branch: 'main', files: [], stat: '' }),
      editors: async () => ({ editors: [], preferred: '' }),
      recentEvents: async () => [],
      subagents: async () => ({ working: [], finished: 0 }),
      recentMainEvents: async () => [],
      agentExit: async () => { if (!h.exit) throw new Error('404'); return h.exit },
      agentExitQuiet: async () => h.exit ?? null,
    },
  }
})
vi.mock('@/lib/projects', async (orig) => {
  const actual = await orig<typeof import('@/lib/projects')>()
  return {
    ...actual,
    projectsApi: {
      ...actual.projectsApi,
      startShell: async (req: { cwd?: string; replaces?: string }) => { h.shells.push(req); return { id: 'shell-1', cwd: req.cwd ?? '', started_at: 1, kind: 'shell' as const } },
    },
  }
})

const stopped: AgentExit = { session_id: 'agent-1', agent: 'claude', code: 0, early: false, stopped: true, ran_ms: 60000, tail: '', at: 1 }
const TOAST = /“Ops scripts” was ended, so its tab closed/

beforeEach(() => {
  localStorage.clear()
  localStorage.setItem('caprock.app.sidebar-grouped', 'on')
  localStorage.setItem('caprock.app.project-open', JSON.stringify(['dir:/w/app', 'other-folders']))
  sessionStorage.clear()
  h.status = 'active'
  h.exit = null
  h.shells = []
  vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 404 })))
  location.hash = '#/app'
  vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

/** The app restored with a tab on agent-1, as after a reload or with the tab out of sight. */
function withTab() {
  localStorage.setItem(WORKSPACE_KEY, JSON.stringify({
    version: 1,
    tabs: [{ id: 't1', projectId: 'dir:/w/app', title: 'Ops scripts', focusedPaneId: 'p1', root: { type: 'pane', id: 'p1', target: { kind: 'session', sessionId: 'agent-1' } } }],
    activeByProject: { 'dir:/w/app': 't1' },
    activeProject: 'dir:/w/app',
  }))
}

const tabOpen = () => screen.queryAllByRole('tab').some((t) => /Ops scripts/.test(t.textContent ?? ''))

describe('a session ended somewhere else', () => {
  it('closes its tab when the terminal hears the exit was stopped, with no shell in its place', async () => {
    withTab()
    h.exit = stopped
    render(<AppShell />)
    const pane = await screen.findByTestId('pane-agent-1')
    act(() => { fireEvent.click(pane) })
    await waitFor(() => expect(screen.queryByTestId('pane-agent-1')).toBeNull())
    expect(tabOpen()).toBe(false)
    expect(await screen.findByText(TOAST)).toBeTruthy()
    expect(h.shells).toEqual([])
    expect(loadRecentlyClosed()[0]).toMatchObject({ sessionId: 'agent-1' })
  })

  it('closes its tab when only the session list says it ended (the tab was out of sight)', async () => {
    withTab()
    h.status = 'ended'
    h.exit = stopped
    render(<AppShell />)
    expect(await screen.findByText(TOAST)).toBeTruthy()
    await waitFor(() => expect(screen.queryByTestId('pane-agent-1')).toBeNull())
    expect(tabOpen()).toBe(false)
    expect(h.shells).toEqual([])
    expect(loadRecentlyClosed()[0]).toMatchObject({ sessionId: 'agent-1' })
  })

  it('shows the conversation, not a terminal, for an end that was not asked for here', async () => {
    withTab()
    h.status = 'ended'
    h.exit = { ...stopped, stopped: false }
    render(<AppShell />)
    await waitFor(() => expect(screen.queryByTestId('pane-agent-1')).toBeNull())
    expect(tabOpen()).toBe(true)
    expect(screen.queryByText(TOAST)).toBeNull()
    expect(h.shells).toEqual([])
  })

  it('leaves a tab alone while there is no report (it runs again under its id)', async () => {
    withTab()
    h.status = 'ended'
    h.exit = null
    render(<AppShell />)
    expect(await screen.findByTestId('pane-agent-1')).toBeTruthy()
    await act(async () => { await Promise.resolve() })
    expect(screen.getByTestId('pane-agent-1')).toBeTruthy()
    expect(screen.queryByText(TOAST)).toBeNull()
  })
})
