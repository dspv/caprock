/**
 * Watching by a live link (ADR-131): what a link must be, and that a page
 * keeps the conversation through drops and lets go of it when it may not be
 * seen any more.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Channel, ChannelState } from '../transport'
import { isWatchHash, parseWatchLink, passName } from './link'
import { AGAIN_MS, Watcher, mergeMessages } from './watcher'

const h = vi.hoisted(() => ({ fetch: vi.fn<(ch: unknown, url: string, init?: RequestInit) => Promise<Response>>() }))
vi.mock('../transport', () => ({ channelFetch: h.fetch, Channel: class {} }))

const K = 'a'.repeat(43)
const LINK = { relay: 'wss://relay.example', id: K, key: K, secret: K, pass: '' }
const hash = (o: Partial<Record<'r' | 'h' | 'k' | 's', string>> = {}) =>
  `#/watch?${new URLSearchParams({ r: 'wss://relay.example', h: K, k: K, s: K, ...o })}`

describe('the link', () => {
  it('is read whole or not at all', () => {
    expect(parseWatchLink(hash())).toEqual(LINK)
    expect(parseWatchLink(hash({ s: K.slice(1) }))).toBeNull()
    expect(parseWatchLink(hash({ k: '' }))).toBeNull()
    expect(parseWatchLink(hash({ r: 'ws://relay.example' }))).toBeNull()
    expect(parseWatchLink(hash({ r: 'ws://127.0.0.1:9' }))?.relay).toBe('ws://127.0.0.1:9')
    expect(parseWatchLink('#/watch')).toBeNull()
    expect(isWatchHash('#/watch')).toBe(true)
    expect(isWatchHash('#/watching?x=1')).toBe(false)
    expect(isWatchHash('#/pair?c=1')).toBe(false)
  })
})

class FakeChannel {
  state: ChannelState = 'connecting'
  problem = ''
  closed = false
  private fns = new Set<() => void>()
  onState(fn: () => void) { this.fns.add(fn); return () => { this.fns.delete(fn) } }
  connect() { this.go('open'); return Promise.resolve() }
  retryNow() { return Promise.resolve() }
  wake() {}
  wentOffline() {}
  close() { this.closed = true }
  go(s: ChannelState) { this.state = s; for (const fn of this.fns) fn() }
}

/** A stream the test writes frames to. */
function stream() {
  let c!: ReadableStreamDefaultController<Uint8Array>
  const body = new ReadableStream<Uint8Array>({ start(x) { c = x } })
  const enc = new TextEncoder()
  return {
    res: new Response(body, { status: 200 }),
    send: (o: unknown) => c.enqueue(enc.encode(JSON.stringify(o) + '\n')),
    raw: (s: string) => c.enqueue(enc.encode(s)),
    drop: () => c.error(new TypeError('dropped')),
  }
}
const msg = (id: number, text = `m${id}`) => ({ id, kind: 'assistant' as const, text, at: '2026-12-24T10:00:00Z' })
const json = (status: number, o: unknown) => new Response(JSON.stringify(o), { status })

let ch: FakeChannel
let w: Watcher
const make = () => {
  ch = new FakeChannel()
  w = new Watcher(LINK, ch as unknown as Channel)
  w.start()
}
beforeEach(() => { localStorage.clear(); h.fetch.mockReset() })
afterEach(() => { (w as Watcher | undefined)?.close(); vi.useRealTimers() })

async function watching(first = [msg(1), msg(2)]) {
  const s = stream()
  h.fetch.mockResolvedValueOnce(json(200, { token: 'tok', name: 'Ana (2)' })).mockResolvedValueOnce(s.res)
  make()
  await w.join('Ana')
  s.send({ type: 'view', reset: true, more: true, state: { title: 'T', health: 'working' }, messages: first, expires_at: 'x' })
  await vi.waitFor(() => expect(w.view.messages.length).toBe(first.length))
  return s
}

describe('a teammate', () => {
  const pass = `${Buffer.from(JSON.stringify({ name: 'Ana Pérez', member: 'm1' })).toString('base64url')}.sig`
  const makeWith = () => {
    ch = new FakeChannel()
    w = new Watcher({ ...LINK, pass }, ch as unknown as Channel)
    w.start()
  }
  it('is named by the pass, or by nothing', () => {
    expect(passName(pass)).toBe('Ana Pérez')
    expect(passName('')).toBe('')
    expect(passName('nonsense')).toBe('')
  })

  it('joins with the pass once, and takes it out of the address', async () => {
    history.replaceState(null, '', `/#/watch?r=x&p=${pass}&s=y`)
    const s = stream()
    h.fetch.mockResolvedValueOnce(json(200, { token: 'tok', name: 'Ana Pérez' })).mockResolvedValueOnce(s.res)
    makeWith()
    await w.join('Ana Pérez')
    expect(JSON.parse(String(h.fetch.mock.calls[0]![2]!.body))).toMatchObject({ pass })
    expect(location.hash).toBe('#/watch?r=x&s=y')
    expect(w.view.you).toEqual({})
    s.send({ type: 'view', you: { member: true, right: 'control', may_type: true } })
    await vi.waitFor(() => expect(w.view.you.may_type).toBe(true))
    h.fetch.mockResolvedValueOnce(json(409, { error: 'driving' }))
    expect(await w.say('hello')).toBe(false)
    expect(w.view).toMatchObject({ inputError: 'driving', sending: false, phase: 'watching' })
    h.fetch.mockResolvedValueOnce(json(200, { state: 'sent' }))
    expect(await w.say('hello')).toBe(true)
    expect(w.view.inputError).toBeUndefined()
  })

  it('whose pass is refused can still watch under a name', async () => {
    h.fetch.mockResolvedValueOnce(json(403, { error: 'pass' }))
    makeWith()
    await w.join('Ana Pérez')
    expect(w.view).toMatchObject({ phase: 'name', joinError: 'pass' })
    h.fetch.mockResolvedValueOnce(json(200, { token: 'tok', name: 'Ana' })).mockResolvedValueOnce(stream().res)
    await w.join('Ana')
    expect(JSON.parse(String(h.fetch.mock.calls[1]![2]!.body))).not.toHaveProperty('pass')
    expect(w.view.phase).toBe('watching')
  })
})

describe('watching', () => {
  it('asks nothing before a name is given', () => {
    make()
    expect(w.view.phase).toBe('name')
    expect(h.fetch).not.toHaveBeenCalled()
  })

  it('joins, follows, and takes a rewritten message in place', async () => {
    const s = await watching()
    expect(w.view).toMatchObject({ phase: 'watching', name: 'Ana (2)', more: true, state: { title: 'T' } })
    const [, , init] = h.fetch.mock.calls[1]!
    expect(new Headers(init?.headers).get('X-Caprock-Device')).toBe('tok')
    // A frame cut in two by the channel is read once whole.
    const line = JSON.stringify({ type: 'view', messages: [msg(2, 'rewritten'), msg(3, 'Καλημέρα')] }) + '\n'
    s.raw(line.slice(0, 40))
    s.raw(line.slice(40))
    await vi.waitFor(() => expect(w.view.messages.map((m) => m.text)).toEqual(['m1', 'rewritten', 'Καλημέρα']))
  })

  it('opens the stream again after a drop, and keeps the earlier pages it still joins', async () => {
    const s = await watching([msg(5), msg(6)])
    h.fetch.mockResolvedValueOnce(json(200, { messages: [msg(3), msg(4)], more: false }))
    await w.earlier()
    expect(w.view.messages.map((m) => m.id)).toEqual([3, 4, 5, 6])
    const again = stream()
    h.fetch.mockResolvedValueOnce(again.res)
    vi.useFakeTimers()
    s.drop()
    await vi.advanceTimersByTimeAsync(AGAIN_MS)
    vi.useRealTimers()
    again.send({ type: 'view', reset: true, more: true, messages: [msg(6), msg(7)] })
    await vi.waitFor(() => expect(w.view.messages.map((m) => m.id)).toEqual([3, 4, 5, 6, 7]))
    expect(w.view.more).toBe(false)
  })

  it('drops the old pages when messages in between were missed', async () => {
    const s = await watching()
    s.send({ type: 'view', reset: true, more: true, messages: [msg(50), msg(51)] })
    await vi.waitFor(() => expect(w.view.messages.map((m) => m.id)).toEqual([50, 51]))
  })

  it.each(['stopped', 'expired', 'removed'] as const)('%s: the conversation leaves the page and the token the browser', async (why) => {
    const s = await watching()
    expect(localStorage.getItem(`caprock.watch.${K}`)).toBe('tok')
    s.send({ type: 'end', why })
    await vi.waitFor(() => expect(w.view.phase).toBe('ended'))
    expect(w.view).toMatchObject({ why, messages: [], state: undefined })
    expect(localStorage.getItem(`caprock.watch.${K}`)).toBeNull()
    expect(ch.closed).toBe(true)
  })

  it('a reload goes on with the token, and says so when it was removed meanwhile', async () => {
    localStorage.setItem(`caprock.watch.${K}`, 'tok')
    h.fetch.mockResolvedValueOnce(json(403, { error: 'removed' }))
    make()
    expect(w.view.phase).toBe('watching')
    await vi.waitFor(() => expect(w.view).toMatchObject({ phase: 'ended', why: 'removed' }))
  })

  it('says why a name was not let in, and keeps the form', async () => {
    h.fetch.mockResolvedValueOnce(json(403, { error: 'closed' })).mockRejectedValueOnce(new TypeError('gone'))
    make()
    await w.join('Ana')
    expect(w.view).toMatchObject({ phase: 'name', joinError: 'closed', joining: false })
    await w.join('Ana')
    expect(w.view.joinError).toBe('unreachable')
  })
})

it('messages merge by id, in order', () => {
  expect(mergeMessages([msg(2), msg(4)], [msg(3), msg(2, 'new')]).map((m) => m.text)).toEqual(['new', 'm3', 'm4'])
})
