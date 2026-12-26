/** A chat whose agent is signed out: the typed task stays, and the way to sign in is there. */
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Event, SubscriptionsResponse } from '@/lib/api'
import { live } from '@/lib/live'
import { firstMessage, rememberFirstMessage } from '@/lib/firstMessage'
import { UNTAKEN_AFTER_MS, UNTAKEN_LABEL } from '@/lib/outgoing'
import { ChatView } from './ChatView'
import { missingSignIn, WAIT_MS } from './ChatSignIn'

const h = vi.hoisted(() => ({ events: [] as Event[], signedIn: false }))

const subs = (over: object = {}, agent: object = {}) => ({
  agents: [{ agent: 'codex', label: 'Codex', installed: true, subscriptions: [{ id: 'default', agent: 'codex', label: 'Mine', default: true, signed_in: false, login_command: 'codex login', windows: [], ...over }], ...agent }],
}) as unknown as SubscriptionsResponse

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      recentEvents: async () => h.events,
      eventsBefore: async () => [],
      permission: async () => ({ permission: null }),
      queue: async () => ({ session_id: 's', messages: [], waiting: '', typed: [], unrecorded: [] }),
      subscriptions: async () => subs({ signed_in: h.signedIn }),
    },
  }
})
vi.spyOn(live, 'start').mockImplementation(() => {})

/** Moves the page's clock and lets the answers it asked for land. */
const pass = async (ms: number) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms) }) }

beforeEach(() => {
  h.events = []
  h.signedIn = false
  localStorage.clear()
  sessionStorage.clear()
  vi.useFakeTimers()
})
afterEach(() => { vi.useRealTimers() })

describe('a chat on an agent with no sign-in', () => {
  it('keeps the typed task, says the agent is not signed in and opens its terminal', async () => {
    rememberFirstMessage('s', 'Make me a landing page')
    const onOpenTerminal = vi.fn()
    render(<ChatView sessionId="s" agent="codex" canType chat onOpenTerminal={onOpenTerminal} />)
    await pass(0)
    expect(screen.getByText('Make me a landing page')).toBeTruthy()
    expect(screen.queryByText('No messages yet')).toBeNull()
    // Nothing is said before a first turn had its time.
    expect(screen.queryByRole('note', { name: 'Codex sign-in' })).toBeNull()
    await pass(WAIT_MS + 1)
    await pass(0)
    expect(screen.getByRole('note', { name: 'Codex sign-in' })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(onOpenTerminal).toHaveBeenCalledTimes(1)
    await pass(UNTAKEN_AFTER_MS)
    expect(screen.getByText(UNTAKEN_LABEL)).toBeTruthy()
    expect(screen.getByText('Make me a landing page')).toBeTruthy()
  })

  it('says nothing for one that is signed in', async () => {
    h.signedIn = true
    render(<ChatView sessionId="s" agent="codex" canType chat />)
    await pass(WAIT_MS + 1)
    await pass(0)
    expect(screen.queryByRole('note', { name: 'Codex sign-in' })).toBeNull()
  })

  it('gives way to the conversation: the first turn takes the task’s place, once', async () => {
    rememberFirstMessage('s', 'Make me a landing page')
    h.events = [{ id: 1, ts: new Date().toISOString(), session_id: 's', source: 'codex', kind: 'turn.user', payload: { prompt: 'Make me a landing page' } } as unknown as Event]
    render(<ChatView sessionId="s" agent="codex" canType chat />)
    await pass(WAIT_MS + 1)
    expect(screen.getAllByText('Make me a landing page')).toHaveLength(1)
    expect(document.querySelector('[data-outgoing]')).toBeNull()
    expect(screen.queryByRole('note', { name: 'Codex sign-in' })).toBeNull()
    expect(firstMessage('s')).toBeUndefined()
  })
})

describe('missingSignIn', () => {
  it('is the session’s own sign-in, and never a guess', () => {
    expect(missingSignIn(subs(), 'codex')?.id).toBe('default')
    expect(missingSignIn(subs(), 'codex', 'gone')).toBeUndefined()
    expect(missingSignIn(subs(), 'claude')).toBeUndefined()
    expect(missingSignIn(undefined, 'codex')).toBeUndefined()
    // A key in the shell stands in for the user's own sign-in.
    expect(missingSignIn(subs({}, { ignored_env: ['OPENAI_API_KEY'] }), 'codex')).toBeUndefined()
    expect(missingSignIn(subs({ provider: 'openrouter' }), 'codex')).toBeUndefined()
  })
})
