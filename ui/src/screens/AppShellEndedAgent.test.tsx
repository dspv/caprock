/**
 * An agent session that ended unexpectedly (lib/endedAgent.ts; owner,
 * 2026-11-20: "ops" died when he quit Chrome, its tab silently became a
 * shell, and the session was nowhere, not even in Recently closed). Its tab
 * closes with a toast that says so, Recently closed lists the session, and
 * reopening it there resumes the conversation (POST /v1/agents with
 * resume). The shells such tabs became before (owner, 2026-12-22: they
 * stayed under Open for days) close when nobody used them since. A clean
 * exit leaves a shell and says nothing.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AgentExit, SessionSummary, SpawnRequest } from '@/lib/api'
import { AppShell } from './AppShell'
import { loadRecentlyClosed } from '@/lib/recentlyClosed'
import { WORKSPACE_KEY } from '@/lib/tabs'
import '@/App'

// The pane is a button that "exits" its session, as the terminal's exit
// frame does: its code, and `unexpected` as the daemon marks the frame.
vi.mock('@/components/TerminalPane', () => ({
  TerminalPane: ({ sessionId, onExit }: { sessionId: string; onExit?: (code: number, unexpected?: boolean) => void }) => (
    <button type="button" data-testid={`pane-${sessionId}`} onClick={() => onExit?.(h.exit?.code ?? 0, !!h.exit?.unexpected)}>exit {sessionId}</button>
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
  exit: null as AgentExit | null,
  spawned: [] as SpawnRequest[],
  shells: [] as { cwd?: string; replaces?: string }[],
  signals: [] as [string, string][],
  asked: 0,
  live: [] as { id: string; cwd: string; started_at: number; kind: 'shell'; program?: string }[],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: async () => ({ version: 'v0.0.0', claude_available: true }),
      sessions: async () => [sess({ session_id: 'agent-1', title: 'Ops scripts' })],
      summary: async () => ({ cost_usd: 0, savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 }, projects: [] }),
      permission: async () => ({ permission: null }),
      diff: async () => ({ root: '/w/app', branch: 'main', files: [], stat: '' }),
      editors: async () => ({ editors: [], preferred: '' }),
      recentEvents: async () => [],
      subagents: async () => ({ working: [], finished: 0 }),
      recentMainEvents: async () => [],
      agentExit: async () => { h.asked++; if (!h.exit) throw new Error('404'); return h.exit },
      agentExitQuiet: async () => { h.asked++; return h.exit ?? null },
      session: async (id: string) => ({ ...sess({ session_id: id, title: 'Ops scripts', status: 'ended' }), resume: { ok: true, permission_mode: 'auto' } }),
      spawn: async (req: SpawnRequest) => { h.spawned.push(req); return { session_id: req.resume ?? 'new' } },
      signal: async (id: string, action: string) => { h.signals.push([id, action]) },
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
      shells: async () => h.live,
    },
  }
})

beforeEach(() => {
  localStorage.clear()
  localStorage.setItem('caprock.app.sidebar-grouped', 'on')
  localStorage.setItem('caprock.app.project-open', JSON.stringify(['dir:/w/app', 'other-folders']))
  localStorage.setItem('caprock.app.recently-closed-open', 'open')
  sessionStorage.clear()
  h.exit = null
  h.spawned = []
  h.shells = []
  h.signals = []
  h.live = []
  vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 404 })))
  location.hash = '#/app'
  vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

async function openAndExit(shell = true) {
  render(<AppShell />)
  await waitFor(() => expect(document.querySelector('[data-project-row]')).toBeTruthy())
  act(() => { fireEvent.keyDown(window, { key: 'k', code: 'KeyK', metaKey: true }) })
  fireEvent.change(screen.getByRole('combobox', { name: 'Search' }), { target: { value: 'Ops scripts' } })
  fireEvent.click(screen.getAllByRole('option').find((o) => o.textContent?.startsWith('Ops scripts'))!)
  fireEvent.click(await screen.findByTestId('pane-agent-1'))
  if (shell) await screen.findByTestId('pane-shell-1')
  else await waitFor(() => expect(screen.queryByTestId('pane-agent-1')).toBeNull())
}

/** A workspace stored with one tab per shell an end left behind before such a tab closed instead. */
function storeLeftShells(shells: { id: string; title: string; dismissed?: boolean }[]) {
  localStorage.setItem(WORKSPACE_KEY, JSON.stringify({
    version: 1, activeByProject: {}, activeProject: '',
    tabs: shells.map((sh, i) => ({
      id: `t${i}`, projectId: 'dir:/w/app', focusedPaneId: `p${i}`, title: sh.title,
      root: { type: 'pane', id: `p${i}`, target: { kind: 'shell', sessionId: sh.id, ended: { sessionId: `agent-${sh.id}`, title: sh.title, code: 143, at: 1, ...(sh.dismissed ? { dismissed: true } : {}) } } },
    })),
  }))
}

const notice = () => document.querySelector<HTMLElement>('[data-ended-notice="agent-1"]')

describe('an agent session that ended unexpectedly', () => {
  it('closes its tab, says so, and lists it in Recently closed', async () => {
    h.exit = { session_id: 'agent-1', agent: 'claude', code: -1, early: false, unexpected: true, ran_ms: 60000, tail: '', at: new Date(2026, 10, 20, 19, 58).getTime() }
    await openAndExit(false)
    // No shell in its place: the tab is gone.
    expect(h.shells).toEqual([])
    expect(screen.queryByRole('tab', { name: /Ops scripts/ })).toBeNull()
    expect(await screen.findByText(/Ops scripts ended unexpectedly at .*19:58 \(killed by a signal\), so its tab closed\. Resume it from Recently closed\./)).toBeTruthy()
    // Recently closed lists it, with why.
    const row = await waitFor(() => {
      const r = document.querySelector<HTMLElement>('[data-closed-row="agent-1"]')
      expect(r).toBeTruthy()
      return r!
    })
    expect(row.textContent).toContain('ended unexpectedly')
    expect(loadRecentlyClosed()[0]).toMatchObject({ sessionId: 'agent-1', unexpected: true })
  })

  it('closes the shells an earlier end left that nobody used, and keeps the rest', async () => {
    storeLeftShells([
      { id: 'sh-idle', title: 'NF #1574' },
      { id: 'sh-busy', title: 'NF #1564' },
      { id: 'sh-kept', title: 'NF #1590', dismissed: true },
    ])
    h.live = [
      { id: 'sh-idle', cwd: '/w/app', started_at: 1, kind: 'shell' },
      { id: 'sh-busy', cwd: '/w/app', started_at: 1, kind: 'shell', program: 'npm' },
      { id: 'sh-kept', cwd: '/w/app', started_at: 1, kind: 'shell' },
    ]
    render(<AppShell />)
    await waitFor(() => expect(h.signals).toEqual([['sh-idle', 'kill']]))
    await waitFor(() => expect(screen.queryByRole('tab', { name: /NF #1574/ })).toBeNull())
    expect(screen.getByRole('tab', { name: /NF #1564/ })).toBeTruthy()
    expect(screen.getByRole('tab', { name: /NF #1590/ })).toBeTruthy()
    expect(await screen.findByText('Closed a tab whose agent had ended. Resume it from Recently closed.')).toBeTruthy()
  })

  it('asks for no report when the frame says the end was not unexpected', async () => {
    h.exit = null
    h.asked = 0
    await openAndExit()
    expect(notice()).toBeNull()
    expect(h.asked).toBe(0)
  })

  it('says nothing after a clean exit', async () => {
    h.exit = { session_id: 'agent-1', agent: 'claude', code: 0, early: false, ran_ms: 60000, tail: '', at: Date.now() }
    await openAndExit()
    expect(notice()).toBeNull()
    expect(loadRecentlyClosed()).toEqual([])
  })
})
