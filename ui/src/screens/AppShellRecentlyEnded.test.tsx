/**
 * Every way an agent conversation leaves the sidebar puts it on Recently
 * closed (owner, 2026-12-08, translated: "I closed the session somehow
 * wrongly and now it is not in Recently closed. I want Recently closed to
 * have the closed sessions there"): one with no tab that ends — /exit, ■,
 * End on a Home row, Caprock's idle end, another terminal — and a watched
 * session's tab put away with *Hide from the list* (lib/recentlyClosed.ts).
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { SessionSummary } from '@/lib/api'
import { AppShell } from './AppShell'
import { live } from '@/lib/live'
import { loadRecentlyClosed } from '@/lib/recentlyClosed'
import { WORKSPACE_KEY } from '@/lib/tabs'
import '@/App'

vi.mock('@/components/TerminalPane', () => ({
  TerminalPane: ({ sessionId }: { sessionId: string }) => <div data-testid={`pane-${sessionId}`} />,
}))
vi.mock('@/components/ChatView', () => ({ ChatView: () => null }))
vi.mock('@/components/PermissionPrompt', async (orig) => ({
  ...(await orig<typeof import('@/components/PermissionPrompt')>()),
  PermissionPrompt: () => null,
}))

function sess(p: Partial<SessionSummary>): SessionSummary {
  return {
    session_id: 's', cwd: '/w/app', repo_root: '/w/app', project: 'app', model: 'claude-opus-5', started_at: Date.now() - 60_000, last_event_at: Date.now(), status: 'active',
    transcript_path: '', has_hooks: true, has_transcript: true, git_branch: 'main', version: '', owned: true,
    stats: { session_id: 's', turns: 3, tool_calls: 5, files_touched: 1, tokens_in: 10, tokens_out: 20, cache_read: 0, cache_write: 0, cost_usd: 0.42 },
    activity: { phrase: '', at: '', health: 'working' },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
    ...p,
  } as SessionSummary
}

const h = vi.hoisted(() => ({ owned: true }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: async () => ({ version: 'v0.0.0', claude_available: true }),
      sessions: async () => [sess({ session_id: 'agent-1', title: 'Write the release notes', owned: h.owned })],
      session: async () => { throw new Error('404') },
      summary: async () => ({ cost_usd: 0, savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 }, projects: [] }),
      permission: async () => ({ permission: null }),
      diff: async () => ({ root: '/w/app', branch: 'main', files: [], stat: '' }),
      editors: async () => ({ editors: [], preferred: '' }),
      recentEvents: async () => [],
      subagents: async () => ({ working: [], finished: 0 }),
      recentMainEvents: async () => [],
      agentExit: async () => { throw new Error('404') },
      agentExitQuiet: async () => null,
    },
  }
})

beforeEach(() => {
  localStorage.clear()
  localStorage.setItem('caprock.app.sidebar-grouped', 'on')
  localStorage.setItem('caprock.app.project-open', JSON.stringify(['dir:/w/app', 'other-folders']))
  sessionStorage.clear()
  h.owned = true
  vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 404 })))
  location.hash = '#/app'
  vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

describe('Recently closed, for what leaves without a tab closing', () => {
  // Owner, 2026-12-16: timers and headless runs ending every minute filled
  // the list with "new session" rows. One that never had a tab is not his.
  it('leaves out a session with no tab that ends by itself', async () => {
    render(<AppShell />)
    await waitFor(() => expect(document.querySelector('[data-live-row="agent-1"]')).not.toBeNull())
    act(() => { live.handle({ type: 'session', data: { session: { session_id: 'agent-1', status: 'ended' } } } as Parameters<typeof live.handle>[0]) })
    await waitFor(() => expect(document.querySelector('[data-live-row="agent-1"]')).toBeNull(), { timeout: 10_000 })
    expect(loadRecentlyClosed()).toEqual([])
    expect(document.querySelector('[data-recently-closed]')).toBeNull()
  })

  it('takes a session that had a tab here and ended while it did', async () => {
    localStorage.setItem(WORKSPACE_KEY, JSON.stringify({
      version: 1,
      tabs: [{ id: 't1', projectId: 'dir:/w/app', title: 'Write the release notes', focusedPaneId: 'p1', root: { type: 'pane', id: 'p1', target: { kind: 'session', sessionId: 'agent-1' } } }],
      activeByProject: { 'dir:/w/app': 't1' },
      activeProject: 'dir:/w/app',
    }))
    render(<AppShell />)
    await waitFor(() => expect(screen.getByTestId('pane-agent-1')).toBeTruthy())
    // It ends: /exit, idle end or another terminal all say so the same way.
    act(() => { live.handle({ type: 'session', data: { session: { session_id: 'agent-1', status: 'ended' } } } as Parameters<typeof live.handle>[0]) })
    await waitFor(() => expect(loadRecentlyClosed()[0]).toMatchObject({ sessionId: 'agent-1', title: 'Write the release notes', from: 'tab' }), { timeout: 10_000 })
    expect(loadRecentlyClosed()[0]!.unexpected).toBeUndefined()
  })

  it("takes a watched session's tab put away with Hide from the list", async () => {
    h.owned = false
    localStorage.setItem(WORKSPACE_KEY, JSON.stringify({
      version: 1,
      tabs: [{ id: 't1', projectId: 'dir:/w/app', title: 'Write the release notes', focusedPaneId: 'p1', root: { type: 'pane', id: 'p1', target: { kind: 'observe', sessionId: 'agent-1' } } }],
      activeByProject: { 'dir:/w/app': 't1' },
      activeProject: 'dir:/w/app',
    }))
    render(<AppShell />)
    fireEvent.click(await screen.findByRole('button', { name: 'More for Write the release notes' }))
    fireEvent.click(screen.getByRole('menuitem', { name: 'Hide from the list' }))
    await waitFor(() => expect(document.querySelector('[data-observe-pane]')).toBeNull())
    expect(loadRecentlyClosed()[0]).toMatchObject({ sessionId: 'agent-1', projectId: 'dir:/w/app' })
  })
})
