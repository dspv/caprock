/**
 * What switching between sessions costs on a phone, in requests and bytes
 * (.ai/04-ui.md § From a phone, *Switching sessions*). Through the relay each
 * request is a round trip to the computer, so these two numbers are what a
 * switch costs; they are counted, never timed (rule 13).
 *
 * Every request the screens make goes through a stubbed `fetch` that answers
 * from fixtures — a light header, the newest page of 300 events of about a
 * kilobyte each, an empty answer for the rest — and is tallied. The page sizes
 * are a fixture's, not a measurement of a real session.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ReactElement } from 'react'
import { act, render, screen, waitFor } from '@testing-library/react'
import type { Event, SessionDetail } from '@/lib/api'
import { live, type Frame } from '@/lib/live'

vi.mock('@xterm/xterm', () => ({ Terminal: class { open() {} dispose() {} loadAddon() {} } }))

const { SessionScreen } = await import('./Session')
const { ChatScreen } = await import('./Chat')

const phone = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList

const PAGE = 300
const filler = 'x'.repeat(900)
const event = (id: number, session: string): Event =>
  ({ id, session_id: session, ts: `2026-12-06T10:${String(Math.floor(id / 60) % 60).padStart(2, '0')}:${String(id % 60).padStart(2, '0')}Z`, kind: 'turn.assistant', source: 'transcript', key: `${session}-${id}`, payload: { text: `${session} message ${id} ${filler}` } }) as unknown as Event
const page = (session: string, base: number) => Array.from({ length: PAGE }, (_, i) => event(base + i + 1, session))
const pages: Record<string, Event[]> = { a: page('a', 0), b: page('b', 10_000) }

const header = (id: string, light: boolean): SessionDetail => ({
  session_id: id, cwd: '/r', project: 'p', model: 'claude-opus-5-5', status: 'ended',
  started_at: '2026-12-06T10:00:00Z', last_event_at: '2026-12-06T10:05:00Z', git_branch: '',
  has_hooks: true, has_transcript: true, owned: false, agent: 'claude', files: [],
  events: light ? [] : pages[id] ?? [],
  stats: { session_id: id, turns: 2, tool_calls: 0, files_touched: 0, cost_usd: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0 },
  savings: { hit_rate: 0 },
  activity: { health: 'idle', phrase: 'idle', at: '2026-12-06T10:05:00Z' },
}) as unknown as SessionDetail

interface Tally { requests: string[]; bytes: number }
let tally: Tally = { requests: [], bytes: 0 }

/** The fixture's answer, or undefined for what it has none for (a 404). */
function answer(url: string): unknown {
  const u = new URL(url, 'http://phone.test')
  const m = /^\/v1\/sessions\/([^/]+)(\/events)?$/.exec(u.pathname)
  if (m && m[2]) return u.searchParams.get('newest') ? pages[m[1]!] ?? [] : []
  if (m) return header(m[1]!, u.searchParams.get('light') === '1')
  return undefined
}

/** While set, a conversation's pages are held: a round trip still on its way. */
let holdPages = false
const fakeFetch = async (input: RequestInfo | URL) => {
  const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
  if (holdPages && url.includes('/events')) {
    tally.requests.push(url)
    return new Promise<Response>(() => {})
  }
  const a = answer(url)
  const body = JSON.stringify(a ?? { error: 'not in the fixture' })
  tally.requests.push(url)
  tally.bytes += body.length
  return new Response(body, { status: a === undefined ? 404 : 200, headers: { 'Content-Type': 'application/json' } })
}

/** The requests and bytes from here until `take`. */
function measure() {
  tally = { requests: [], bytes: 0 }
  return () => {
    const t = tally
    tally = { requests: [], bytes: 0 }
    return { count: t.requests.length, events: t.requests.filter((r) => r.includes('/events')).length, kb: Math.round(t.bytes / 1024), requests: t.requests }
  }
}

// jsdom lays nothing out: every box is 0px tall, so the chat would take a
// conversation that fills a phone's screen for one too short to scroll and
// page back for more. Laid out as on a phone instead.
const sizes = ['scrollHeight', 'clientHeight'] as const
const realSizes = sizes.map((k) => Object.getOwnPropertyDescriptor(HTMLElement.prototype, k))
beforeEach(() => {
  Object.defineProperty(HTMLElement.prototype, 'scrollHeight', { configurable: true, get: () => 20_000 })
  Object.defineProperty(HTMLElement.prototype, 'clientHeight', { configurable: true, get: () => 700 })
})
afterEach(() => sizes.forEach((k, i) => { if (realSizes[i]) Object.defineProperty(HTMLElement.prototype, k, realSizes[i]!) }))

beforeEach(() => {
  pages.a = page('a', 0)
  vi.stubGlobal('matchMedia', phone)
  vi.stubGlobal('fetch', fakeFetch)
  // The link has been live: a reconnect from here resumes without a gap.
  live.handle({ type: 'hello', seq: 1, data: { server_time: '2026-12-06T10:00:00Z', reset: false } } as unknown as Frame)
})
afterEach(() => vi.unstubAllGlobals())

type Screen = (p: { id: string }) => ReactElement
async function open(View: Screen, id: string, last: string, instant = false) {
  const r = render(<View id={id} />)
  const newest = new RegExp(`^${id} message ${last} `)
  if (instant) {
    // Nothing has answered: the conversation is on screen, current, already.
    expect(screen.getByText(newest)).toBeInTheDocument()
    expect(document.querySelector('[data-chat-page]')).toHaveAttribute('data-chat-page', 'fresh')
  }
  expect(await screen.findByText(newest)).toBeInTheDocument()
  // Whatever the page asks behind what it shows lands too.
  await act(async () => { await new Promise((res) => setTimeout(res, 0)) })
  return r
}

async function switching(View: Screen, name: string) {
  const steps: { step: string; count: number; events: number; kb: number; requests: string[] }[] = []
  const take = measure()
  let r = await open(View, 'a', '300')
  steps.push({ step: 'open a (cold)', ...take() })
  r.unmount()
  r = await open(View, 'b', '10300')
  steps.push({ step: 'open b (cold)', ...take() })
  r.unmount()
  // A reply lands in a while it is not on screen: the computer has it, and
  // the live link says so.
  const reply = event(301, 'a')
  pages.a = [...pages.a!.slice(1), reply]
  live.handle({ type: 'event', seq: 2, data: reply } as unknown as Frame)
  r = await open(View, 'a', '301', true)
  steps.push({ step: 'back to a', ...take() })
  r.unmount()
  r = await open(View, 'b', '10300', true)
  steps.push({ step: 'back to b', ...take() })
  r.unmount()
  // eslint-disable-next-line no-console
  console.info(`[switch cost] ${name}\n${steps.map((s) => `  ${s.step}: ${s.count} requests (${s.events} for events), ${s.kb} KB — ${s.requests.join(' ')}`).join('\n')}`)
  return steps
}

describe('what a switch between sessions costs on a phone', () => {
  it('the session page: going back to a session asks its conversation nothing', async () => {
    const steps = await switching(SessionScreen as Screen, 'session page')
    expect(steps[2]!.events).toBe(0)
    expect(steps[3]!.events).toBe(0)
    expect(screen.queryByText(/loading/i)).not.toBeInTheDocument()
  })

  it('a chat: the light header, and going back asks its conversation nothing', async () => {
    const steps = await switching(ChatScreen as Screen, 'chat')
    expect(steps[0]!.kb).toBeLessThan(PAGE * 2)
    expect(steps[2]!.events).toBe(0)
    expect(steps[3]!.events).toBe(0)
  })

  it('a reset of the live link: going back shows the kept page and asks the fresh one', async () => {
    const take = measure()
    let r = await open(SessionScreen as Screen, 'a', '300')
    r.unmount()
    live.handle({ type: 'reset', seq: 3, data: { seq: 3 } } as unknown as Frame)
    take()
    r = render(<SessionScreen id="a" />)
    expect(screen.getByText(/^a message 300 /)).toBeInTheDocument()
    await waitFor(() => expect(tally.requests.filter((u) => u.includes('/events'))).toHaveLength(1))
    r.unmount()
  })

  it('closed while the page a reset asked for is on its way: not followed, so going back asks again', async () => {
    measure()
    let r = await open(SessionScreen as Screen, 'a', '300')
    holdPages = true
    try {
      live.handle({ type: 'reset', seq: 3, data: { seq: 3 } } as unknown as Frame)
      await waitFor(() => expect(tally.requests.filter((u) => u.includes('/events?newest'))).toHaveLength(2))
      r.unmount()
      const take = measure()
      r = render(<SessionScreen id="a" />)
      expect(document.querySelector('[data-chat-page]')).toHaveAttribute('data-chat-page', 'kept')
      await waitFor(() => expect(take().events).toBe(1))
      r.unmount()
    } finally {
      holdPages = false
    }
  })
})
