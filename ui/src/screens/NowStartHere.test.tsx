/**
 * Home for a newcomer, and Home for everyone else (components/StartHere.tsx,
 * .ai/04-ui.md § Start here). The owner's condition: someone already using
 * Caprock sees exactly the screen they had.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { NowScreen } from './Now'
import { AppActionsContext } from '@/lib/setup'
import { notePrompt, resetPrompts, resetPromptsHydrated } from '@/lib/prompts'
import { resetNudgeSlots } from '@/lib/nudges'
import type { SessionSummary, Status, Summary } from '@/lib/api'

const state = vi.hoisted(() => ({
  sessions: [] as SessionSummary[],
  spawned: [] as unknown[],
  agents: null as null | unknown[],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: async () => ({ claude_available: true } as Status),
      summary: async () => ({
        range: 'today', from_ms: 0, sessions: 0, active_sessions: 0, turns: 0, tool_calls: 0,
        tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 0,
        models: [], projects: [], pricing_version: '2026-08-01', throttles: 0,
        savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
        burn: { window_min: 5, usd_per_hour: 0, tokens_per_min: 0, turns: 0 },
      } as unknown as Summary),
      trends: async () => { throw new Error('no trends') },
      sessions: async () => state.sessions,
      sessionsWithTotal: async () => ({ items: state.sessions, total: state.sessions.length }),
      pairState: async () => ({ devices: [] }),
      agentCatalog: async () => { if (!state.agents) throw new Error('an older daemon'); return { agents: state.agents } },
      spawn: async (req: unknown) => { state.spawned.push(req); return { session_id: 'chat-1', cwd: '/data/chats/x' } },
    },
  }
})

beforeEach(() => {
  resetPrompts()
  resetPromptsHydrated()
  resetNudgeSlots()
  state.sessions = []
  state.spawned = []
  state.agents = null
  localStorage.clear()
  location.hash = ''
})
afterEach(() => {
  resetPrompts()
  resetPromptsHydrated()
  resetNudgeSlots()
  vi.restoreAllMocks()
})

describe('an install in use: Home as it was', () => {
  it('keeps the figures and the start buttons, and draws no Start here', async () => {
    render(<NowScreen />)
    await screen.findByText('Cost today')
    expect(screen.getByRole('button', { name: /Quick chat/ })).toBeTruthy()
    expect(screen.getByRole('button', { name: /New session/ })).toBeTruthy()
    expect(screen.getByText('No sessions yet')).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'What should we work on?' })).toBeNull()
    expect(document.querySelector('[data-start-here]')).toBeNull()
  })

  it('even with a newcomer’s checklist ticks from another computer’s prompts, without the newcomer mark', async () => {
    notePrompt('start-here-agent', 1)
    render(<NowScreen />)
    await screen.findByText('Cost today')
    expect(document.querySelector('[data-start-here]')).toBeNull()
  })
})

describe('a newcomer before the first agent', () => {
  beforeEach(() => { notePrompt('start-here-new', 1) })

  it('leads with the one box; the figures wait for the first session', async () => {
    render(<NowScreen />)
    expect(await screen.findByRole('heading', { name: 'What should we work on?' })).toBeTruthy()
    expect(screen.queryByText('Cost today')).toBeNull()
    expect(screen.queryByRole('button', { name: /Quick chat/ })).toBeNull()
    expect(screen.queryByText('No sessions yet')).toBeNull()
  })

  it('Enter starts a chat with no folder and the task as its first message, and opens it', async () => {
    render(<NowScreen />)
    const box = await screen.findByRole('textbox', { name: 'What should we work on?' })
    fireEvent.change(box, { target: { value: 'Build me a tip calculator' } })
    fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(state.spawned).toHaveLength(1))
    const req = state.spawned[0] as { chat?: boolean; cwd?: string; prompt?: string }
    expect(req.chat).toBe(true)
    expect(req.cwd).toBeUndefined()
    expect(req.prompt).toBe('Build me a tip calculator')
    await waitFor(() => expect(location.hash).toBe('#/chats/chat-1'))
    // The first agent exists: Home is the usual one again, with the checklist.
    await screen.findByText('Cost today')
    expect(screen.queryByRole('heading', { name: 'What should we work on?' })).toBeNull()
    expect(await screen.findByRole('region', { name: 'Start here' })).toBeTruthy()
  })

  const agent = (id: string, installed: boolean) => ({
    id, label: { claude: 'Claude Code', codex: 'Codex' }[id], installed, ready: installed, models: [], observed: true, prompt: true,
    ...(installed ? {} : { setup: { reason: 'not_installed', text: `${id} is not installed on this machine.`, command: `install-${id}` } }),
  })

  it('starts on the agent this computer has, not on Claude Code when it is missing', async () => {
    state.agents = [agent('claude', false), agent('codex', true)]
    render(<NowScreen />)
    const box = await screen.findByRole('textbox', { name: 'What should we work on?' })
    fireEvent.change(box, { target: { value: 'Build me a tip calculator' } })
    fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(state.spawned).toHaveLength(1))
    expect((state.spawned[0] as { agent?: string }).agent).toBe('codex')
  })

  it('with no agent installed offers the install, starts nothing and keeps the task', async () => {
    state.agents = [agent('claude', false), agent('codex', false)]
    render(<NowScreen />)
    const box = await screen.findByRole('textbox', { name: 'What should we work on?' })
    expect(await screen.findByRole('note', { name: 'Claude Code setup' })).toBeTruthy()
    expect(screen.getByText('$ install-claude')).toBeTruthy()
    fireEvent.change(box, { target: { value: 'Build me a tip calculator' } })
    fireEvent.keyDown(box, { key: 'Enter' })
    expect((screen.getByRole('button', { name: 'Start' }) as HTMLButtonElement).disabled).toBe(true)
    expect(state.spawned).toHaveLength(0)
    expect((box as HTMLTextAreaElement).value).toBe('Build me a tip calculator')
    fireEvent.click(screen.getByRole('radio', { name: 'Codex' }))
    expect(screen.getByText('$ install-codex')).toBeTruthy()
    // Installed meanwhile: the same page starts on it.
    state.agents = [agent('claude', false), agent('codex', true)]
    window.dispatchEvent(new Event('caprock:agents-changed'))
    await waitFor(() => expect((screen.getByRole('button', { name: 'Start' }) as HTMLButtonElement).disabled).toBe(false))
    fireEvent.click(screen.getByRole('button', { name: 'Start' }))
    await waitFor(() => expect(state.spawned).toHaveLength(1))
    expect((state.spawned[0] as { agent?: string }).agent).toBe('codex')
  })

  it('keeps the sessions it found from Claude Code on screen', async () => {
    state.sessions = [{
      session_id: 'found', project: 'blog', cwd: '/home/u/blog', model: 'claude-opus-5',
      started_at: 0, last_event_at: Date.now(), status: 'active', agent: 'claude', owned: false,
      activity: { phrase: 'working', tool: '', at: '', health: 'working', repeats: 1 },
      stats: { session_id: 'found', turns: 1, tool_calls: 1, files_touched: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 1 },
      savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
    } as unknown as SessionSummary]
    render(<NowScreen />)
    await screen.findByRole('heading', { name: 'What should we work on?' })
    expect(await screen.findByText(/Active · 1/)).toBeTruthy()
  })

  it('in the app, starts through the app (its tab, its computer) and opens New agent for a folder', async () => {
    const startChatWith = vi.fn(async () => true)
    const newAgent = vi.fn()
    render(<AppActionsContext.Provider value={{ startChatWith, newAgent }}><NowScreen inApp /></AppActionsContext.Provider>)
    fireEvent.click(await screen.findByRole('button', { name: 'Work in a folder…' }))
    expect(newAgent).toHaveBeenCalledTimes(1)
    const box = screen.getByRole('textbox', { name: 'What should we work on?' })
    fireEvent.change(box, { target: { value: 'Fix my resume page' } })
    fireEvent.click(screen.getByRole('button', { name: 'Start' }))
    await waitFor(() => expect(startChatWith).toHaveBeenCalledWith('Fix my resume page'))
    expect(state.spawned).toHaveLength(0)
  })
})
