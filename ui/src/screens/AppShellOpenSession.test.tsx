/**
 * A click on a notification, or on a session in the tray, opens that
 * session's tab — whether or not it waits (owner, 2026-12-30, translated: "it
 * threw me again who knows where, just into the dashboard, where I see
 * nothing"): a finished turn's session was not in the inbox and its click
 * went to the Dashboard's page of it.
 */
import { act, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { SessionSummary } from '@/lib/api'
import { OPEN_SESSION_EVENT } from '@/lib/shell'
import { AppShell } from './AppShell'

vi.mock('@/components/TerminalPane', () => ({
  TerminalPane: ({ sessionId }: { sessionId: string }) => <div data-testid={`pane-${sessionId}`} />,
}))
vi.mock('@/screens/Session', () => ({ SessionScreen: ({ id }: { id: string }) => <div data-testid={`page-${id}`} /> }))
vi.mock('@/screens/Now', () => ({ NowScreen: () => <div data-testid="home" /> }))

function sess(id: string): SessionSummary {
  return {
    session_id: id, title: id, cwd: '/w/app', repo_root: '/w/app', project: 'app', model: 'claude-opus-5', started_at: 0, last_event_at: 1, status: 'active',
    transcript_path: '', has_hooks: true, has_transcript: true, git_branch: 'main', version: '', owned: true,
    stats: { session_id: id, turns: 3, tool_calls: 5, files_touched: 1, tokens_in: 10, tokens_out: 20, cache_read: 0, cache_write: 0, cost_usd: 0.42 },
    // At work: not in the inbox.
    activity: { phrase: '', at: '', health: 'working' },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
  } as unknown as SessionSummary
}

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: async () => ({ version: 'v0.0.0', claude_available: true }),
      sessions: async () => [sess('listed')],
      session: async (id: string) => {
        if (id !== 'unlisted') throw new Error('404')
        return { ...sess(id), files: [], events: [] }
      },
      summary: async () => ({ cost_usd: 0, savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 }, projects: [] }),
      permission: async () => ({ permission: null }),
      diff: async () => ({ root: '/w/app', branch: 'main', files: [], stat: '' }),
      editors: async () => ({ editors: [], preferred: '' }),
      recentEvents: async () => [],
    },
  }
})

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  vi.stubGlobal('fetch', vi.fn(async () => new Response('', { status: 404 })))
  location.hash = '#/'
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

const click = (id: string) => act(async () => { window.dispatchEvent(new CustomEvent(OPEN_SESSION_EVENT, { detail: id })) })

async function shown() {
  render(<AppShell />)
  await waitFor(() => expect(document.querySelector('[data-project-row]')).toBeTruthy(), { timeout: 8000 })
}

describe('a session opened from a notification or the tray', () => {
  it('opens its tab over the dashboard when it is not waiting', async () => {
    await shown()
    await click('listed')
    expect(await screen.findByTestId('pane-listed', {}, { timeout: 8000 })).toBeInTheDocument()
    expect(location.hash).toBe('#/app')
  }, 20_000)

  it('opens the tab of a session the window does not list yet', async () => {
    await shown()
    await click('unlisted')
    expect(await screen.findByTestId('pane-unlisted', {}, { timeout: 8000 })).toBeInTheDocument()
    expect(location.hash).toBe('#/app')
  }, 20_000)

  it('shows the page of a session the daemon does not know', async () => {
    await shown()
    await click('gone')
    await waitFor(() => expect(location.hash).toBe('#/session/gone'))
  }, 20_000)
})
