import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Event } from './api'
import { live, type Frame } from './live'

const asked = vi.hoisted(() => ({ ids: [] as string[], answer: new Map<string, (evs: Event[]) => void>() }))

vi.mock('./api', async (orig) => {
  const actual = await orig<typeof import('./api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      recentEvents: (id: string) => {
        asked.ids.push(id)
        return new Promise<Event[]>((resolve) => asked.answer.set(id, resolve))
      },
    },
  }
})

const { CHAT_PAGE_EVENTS, FOLLOWED, PREFETCH_EVERY_MS, PREFETCH_TOP, followChat, followedChat, prefetchChats, startChatLoad, takeChatLoad, unfollow } = await import('./chatLoad')
const { keptChat } = await import('./chatCache')

const ev = (id: number, session = 's1'): Event =>
  ({ id, session_id: session, ts: `2026-12-02T10:00:${String(id).padStart(2, '0')}Z`, kind: 'turn.assistant', source: 'hook', key: `k${id}`, payload: { text: `reply ${id}` } }) as unknown as Event
const frame = (f: unknown) => live.handle(f as Frame)

beforeEach(() => {
  asked.ids = []
  asked.answer.clear()
})

describe('a conversation asked ahead (lib/chatLoad)', () => {
  it('is asked once, and taken with every live event since merged in, none twice', async () => {
    startChatLoad('s1')
    startChatLoad('s1')
    expect(asked.ids).toEqual(['s1'])
    // Events written while the page was on its way: one in the page too, one after it.
    frame({ type: 'event', data: ev(2) })
    frame({ type: 'event', data: ev(3) })
    frame({ type: 'event', data: ev(9, 'other') })
    asked.answer.get('s1')!([ev(1), ev(2)])
    const got = await takeChatLoad('s1')!
    expect(got.map((e) => e.id)).toEqual([1, 2, 3])
    // Taken once: the chat's own listener follows from here.
    expect(takeChatLoad('s1')).toBeUndefined()
    // And kept for showing (lib/chatCache).
    expect(keptChat('s1')!.events.map((e) => e.id)).toEqual([1, 2])
  })

  it('is spoiled by a reset of the live link: the chat asks itself', () => {
    startChatLoad('s1')
    frame({ type: 'reset', data: { seq: 4 } })
    expect(takeChatLoad('s1')).toBeUndefined()
  })

  it(`asks ahead for the top ${PREFETCH_TOP} only, each at most once per interval`, async () => {
    const ids = Array.from({ length: PREFETCH_TOP + 2 }, (_, i) => `p${i}`)
    prefetchChats(ids, 1_000_000)
    expect(asked.ids).toEqual(ids.slice(0, PREFETCH_TOP))
    for (const id of asked.ids) asked.answer.get(id)!([ev(1, id)])
    await new Promise((r) => setTimeout(r, 0))
    asked.ids = []
    // Waiting to be taken: nothing asked again.
    prefetchChats(ids, Date.now())
    expect(asked.ids).toEqual([])
    // Taken, then the list shown again within the interval: still nothing.
    for (const id of ids.slice(0, PREFETCH_TOP)) await takeChatLoad(id)
    prefetchChats(ids, Date.now() + PREFETCH_EVERY_MS / 2)
    expect(asked.ids).toEqual([])
    // Past the interval: once more.
    prefetchChats(ids, Date.now() + PREFETCH_EVERY_MS + 1)
    expect(asked.ids).toEqual(ids.slice(0, PREFETCH_TOP))
  })
})

// A conversation off screen, followed on the live link so that opening it
// again is instant and asks nothing (.ai/04-ui.md § From a phone, *Switching
// sessions*). The link resumes without a gap here (live.resumes).
describe('a conversation followed off screen (lib/chatLoad followChat)', () => {
  // Seconds and minutes, so that more than a minute of events sorts by time.
  const at = (id: number, session = 's1'): Event =>
    ({ ...ev(1, session), id, key: `k${id}`, ts: `2026-12-02T1${Math.floor(id / 600)}:${String(Math.floor(id / 60) % 10).padStart(2, '0')}:${String(id % 60).padStart(2, '0')}Z` }) as Event
  const ids = (x: { events: readonly Event[] } | undefined) => x?.events.map((e) => e.id)

  beforeEach(() => { vi.spyOn(live, 'resumes', 'get').mockReturnValue(true) })
  afterEach(() => { vi.restoreAllMocks() })

  it('is handed back with every live event since merged in, and is then no longer followed', () => {
    followChat('s1', [ev(1), ev(2)], true)
    frame({ type: 'event', data: ev(3) })
    frame({ type: 'event', data: ev(2) }) // already held: once
    frame({ type: 'event', data: ev(9, 'other') })
    expect(ids(followedChat('s1'))).toEqual([1, 2, 3])
    // A reply's words merged in place replace the row held.
    frame({ type: 'event_update', data: { ...ev(3), payload: { text: 'reply 3, whole' } } })
    const back = unfollow('s1')!
    expect(back.complete).toBe(true)
    expect(back.events.map((e) => (e.payload as { text: string }).text)).toEqual(['reply 1', 'reply 2', 'reply 3, whole'])
    // Handed over: the chat's own listener follows it from here.
    expect(followedChat('s1')).toBeUndefined()
    frame({ type: 'event', data: ev(4) })
    expect(unfollow('s1')).toBeUndefined()
  })

  it('a reset lets it go, kept for showing only: the chat shows that and asks the fresh page', () => {
    followChat('s1', [ev(1), ev(2)], true)
    frame({ type: 'event', data: ev(3) })
    frame({ type: 'reset', data: { seq: 9 } })
    expect(followedChat('s1')).toBeUndefined()
    expect(keptChat('s1')!.events.map((e) => e.id)).toEqual([1, 2, 3])
  })

  it('is never started on a link that cannot resume without a gap', () => {
    vi.spyOn(live, 'resumes', 'get').mockReturnValue(false)
    followChat('s1', [ev(1)], true)
    expect(followedChat('s1')).toBeUndefined()
  })

  it(`follows ${FOLLOWED} at most: the one left longest ago goes first`, () => {
    for (let i = 0; i <= FOLLOWED; i++) followChat(`f${i}`, [ev(1, `f${i}`)], true)
    expect(followedChat('f0')).toBeUndefined()
    expect(followedChat('f1')).toBeDefined()
    expect(followedChat(`f${FOLLOWED}`)).toBeDefined()
    // Left again, a conversation is the newest followed.
    followChat('f1', [ev(1, 'f1')], true)
    followChat('g', [ev(1, 'g')], true)
    expect(followedChat('f1')).toBeDefined()
    expect(followedChat('f2')).toBeUndefined()
  })

  it(`holds the newest ${CHAT_PAGE_EVENTS} events, and is then no longer the whole session`, () => {
    followChat('s1', Array.from({ length: CHAT_PAGE_EVENTS }, (_, i) => at(i + 1)), true)
    for (let i = 1; i <= 100; i++) frame({ type: 'event', data: at(CHAT_PAGE_EVENTS + i) })
    const held = followedChat('s1')!
    expect(held.events).toHaveLength(CHAT_PAGE_EVENTS)
    expect(held.events[0]!.id).toBe(101)
    expect(held.events.at(-1)!.id).toBe(CHAT_PAGE_EVENTS + 100)
    expect(held.complete).toBe(false)
  })

  it('a page asked ahead is followed once it lands: opening it later asks nothing', async () => {
    startChatLoad('s1')
    frame({ type: 'event', data: ev(3) })
    asked.answer.get('s1')!([ev(1), ev(2)])
    await new Promise((r) => setTimeout(r, 0))
    frame({ type: 'event', data: ev(4) })
    expect(ids(followedChat('s1'))).toEqual([1, 2, 3, 4])
    // Followed: neither the session page nor the home asks again.
    startChatLoad('s1')
    prefetchChats(['s1'], Date.now() + PREFETCH_EVERY_MS * 10)
    expect(asked.ids).toEqual(['s1'])
  })
})
