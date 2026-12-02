import { beforeEach, describe, expect, it, vi } from 'vitest'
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

const { PREFETCH_EVERY_MS, PREFETCH_TOP, prefetchChats, startChatLoad, takeChatLoad } = await import('./chatLoad')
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
