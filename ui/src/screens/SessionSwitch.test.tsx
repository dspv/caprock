/**
 * Switching sessions on a phone (.ai/04-ui.md § From a phone, *Switching
 * sessions*). Every request there is a round trip through the relay, so what
 * is asserted is how many of them stand between a tap and the conversation —
 * counted, never timed (rule 13): each request is held until the test lets
 * it answer, which is a round trip of any length.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor } from '@testing-library/react'
import type { Event, SessionDetail, SessionSummary } from '@/lib/api'
import { rememberSessions } from '@/lib/sessionPeek'
import { writeCache } from '@/lib/swr'

interface Held<T> { args: unknown[]; answer: (v: T) => void }
const net = vi.hoisted(() => ({
  detail: [] as Held<unknown>[],
  events: [] as Held<unknown>[],
}))

vi.mock('@xterm/xterm', () => ({ Terminal: class { open() {} dispose() {} loadAddon() {} } }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  const hold = (list: 'detail' | 'events') => (...args: unknown[]) => new Promise((resolve) => net[list].push({ args, answer: resolve }))
  return {
    ...actual,
    api: {
      ...actual.api,
      session: hold('detail'),
      recentEvents: hold('events'),
      notes: async () => [],
    },
  }
})

const { SessionScreen } = await import('./Session')
const { startChatLoad } = await import('@/lib/chatLoad')

const phone = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList

const header = (id: string): SessionDetail => ({
  session_id: id, cwd: '/r', project: 'p', model: 'claude-opus-5-5', status: 'ended',
  started_at: '2026-12-02T10:00:00Z', last_event_at: '2026-12-02T10:05:00Z', git_branch: '',
  has_hooks: true, has_transcript: true, owned: false, agent: 'claude', files: [], events: [],
  stats: { session_id: id, turns: 2, tool_calls: 0, files_touched: 0, cost_usd: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0 },
  savings: { hit_rate: 0 },
  activity: { health: 'idle', phrase: 'idle', at: '2026-12-02T10:05:00Z' },
}) as unknown as SessionDetail

const reply = (id: number, session: string, text: string): Event =>
  ({ id, session_id: session, ts: `2026-12-02T10:0${id}:00Z`, kind: 'turn.assistant', source: 'transcript', key: `m${id}`, payload: { text } }) as unknown as Event

beforeEach(() => {
  net.detail = []
  net.events = []
  vi.stubGlobal('matchMedia', phone)
})
afterEach(() => vi.unstubAllGlobals())

describe('switching sessions on a phone', () => {
  it('cold: the header and the conversation are asked together — one round trip, not two', async () => {
    render(<SessionScreen id="s1" />)
    // Nothing has answered yet, and both are already asked.
    await waitFor(() => expect(net.events).toHaveLength(1))
    expect(net.detail).toHaveLength(1)
    // The header the phone asks for is the light one (no events, no files).
    expect(net.detail[0]!.args).toEqual(['s1', { light: true }])
    expect(screen.getByRole('status', { name: 'Loading the session' })).toBeInTheDocument()
    // One round trip later, both answer: the conversation is on screen, and
    // nothing else was asked for it.
    await act(async () => {
      net.detail[0]!.answer(header('s1'))
      net.events[0]!.answer([reply(1, 's1', 'First answer')])
    })
    expect(await screen.findByText('First answer')).toBeInTheDocument()
    expect(net.events).toHaveLength(1)
  })

  it('reopened: its messages show at once, with no loading, and the fresh page replaces them without a double', async () => {
    const first = render(<SessionScreen id="s1" />)
    await waitFor(() => expect(net.events).toHaveLength(1))
    await act(async () => {
      net.detail[0]!.answer(header('s1'))
      net.events[0]!.answer([reply(1, 's1', 'First answer'), reply(2, 's1', 'Second answer')])
    })
    await screen.findByText('Second answer')
    first.unmount()

    // Back to it: nothing has answered, and the conversation is already there.
    render(<SessionScreen id="s1" />)
    expect(screen.getByText('First answer')).toBeInTheDocument()
    expect(screen.getByText('Second answer')).toBeInTheDocument()
    expect(screen.queryByRole('status', { name: /^Loading the/ })).not.toBeInTheDocument()
    expect(document.querySelector('[data-chat-page]')).toHaveAttribute('data-chat-page', 'kept')

    // The fresh page lands with one more message: each shows once.
    await waitFor(() => expect(net.events).toHaveLength(2))
    await act(async () => {
      net.detail.at(-1)!.answer(header('s1'))
      net.events[1]!.answer([reply(1, 's1', 'First answer'), reply(2, 's1', 'Second answer'), reply(3, 's1', 'Third answer')])
    })
    expect(await screen.findByText('Third answer')).toBeInTheDocument()
    expect(screen.getAllByText('First answer')).toHaveLength(1)
    expect(screen.getAllByText('Second answer')).toHaveLength(1)
    expect(document.querySelector('[data-chat-page]')).toHaveAttribute('data-chat-page', 'fresh')
  })

  it('asked ahead (the phone home): opening it asks the conversation nothing more', async () => {
    startChatLoad('s2')
    expect(net.events).toHaveLength(1)
    await act(async () => { net.events[0]!.answer([reply(1, 's2', 'Ready before the tap')]) })

    render(<SessionScreen id="s2" />)
    await waitFor(() => expect(net.detail).toHaveLength(1))
    await act(async () => { net.detail[0]!.answer(header('s2')) })
    expect(await screen.findByText('Ready before the tap')).toBeInTheDocument()
    expect(net.events).toHaveLength(1)
  })
})

// The owner's variant A, 2026-12-02: no bare "loading…" in a corner — the
// header from what the phone already knows, grey bubbles, the field in place.
describe('opening a session on a phone before it lands', () => {
  const row = (id: string, extra: Partial<SessionSummary> = {}) =>
    ({ session_id: id, project: 'caprock-web', description: 'Fix the pricing page', agent: 'claude', ...extra }) as SessionSummary

  it('draws the header from the row the home showed, bubbles and the field, and no loading word', async () => {
    rememberSessions([row('s3')])
    render(<SessionScreen id="s3" />)
    await waitFor(() => expect(net.detail).toHaveLength(1))
    const status = screen.getByRole('status', { name: 'Loading the session' })
    expect(screen.getByRole('button', { name: 'Fix the pricing page — session details' })).toBeInTheDocument()
    expect(document.querySelector('[data-phone-bar-sub]')).toHaveTextContent('caprock-web')
    expect(document.querySelector('[data-face-placeholder]')).toBeNull()
    expect(status.querySelectorAll('[data-chat-skeleton] > div')).toHaveLength(4)
    expect(status.querySelector('[data-chat-skeleton] > [data-me]')).not.toBeNull()
    expect(status.querySelector('[data-composer-skeleton]')).not.toBeNull()
    expect(screen.queryByText(/loading…/)).not.toBeInTheDocument()

    // The session lands: its messages take the bubbles' place.
    await act(async () => {
      net.detail[0]!.answer(header('s3'))
      net.events[0]!.answer([reply(1, 's3', 'Here it is')])
    })
    expect(await screen.findByText('Here it is')).toBeInTheDocument()
    expect(screen.queryByRole('status', { name: /^Loading the/ })).not.toBeInTheDocument()
    expect(document.querySelector('[data-chat-skeleton]')).toBeNull()
  })

  it('finds the row in a list kept in this browser after a reload', async () => {
    writeCache('tabs:phone', { known: true, at: 0, sessions: ['s4'], items: [row('s4', { description: 'Kept title' })] })
    render(<SessionScreen id="s4" />)
    expect(await screen.findByRole('button', { name: 'Kept title — session details' })).toBeInTheDocument()
  })

  it('knows nothing of it: a neutral face and a grey bar for the title, never a word', async () => {
    render(<SessionScreen id="s5" />)
    await waitFor(() => expect(net.detail).toHaveLength(1))
    expect(screen.getByRole('status', { name: 'Loading the session' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Session details' })).toBeInTheDocument()
    expect(document.querySelector('[data-face-placeholder]')).not.toBeNull()
    expect(document.querySelector('[data-title-placeholder]')).not.toBeNull()
    expect(screen.queryByText(/loading…/)).not.toBeInTheDocument()
  })

  it('the header arrived but the conversation has not: bubbles in the chat, not a word', async () => {
    render(<SessionScreen id="s6" />)
    await waitFor(() => expect(net.events).toHaveLength(1))
    await act(async () => { net.detail[0]!.answer(header('s6')) })
    expect(await screen.findByRole('status', { name: 'Loading the conversation' })).toBeInTheDocument()
    expect(screen.queryByText(/loading…/)).not.toBeInTheDocument()
    await act(async () => { net.events[0]!.answer([reply(1, 's6', 'Now the words')]) })
    expect(await screen.findByText('Now the words')).toBeInTheDocument()
    expect(screen.queryByRole('status', { name: 'Loading the conversation' })).not.toBeInTheDocument()
  })
})
