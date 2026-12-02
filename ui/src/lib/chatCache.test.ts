import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Event } from './api'
import { CHAT_KEPT, CLIP, MAX_ENTRY, clearChats, clipEvent, forgetChatMemory, keepChat, keptChat } from './chatCache'

const ev = (id: number, kind = 'turn.assistant', payload: unknown = { text: `reply ${id}` }): Event =>
  ({ id, session_id: 's', ts: `2026-12-02T10:00:${String(id % 60).padStart(2, '0')}Z`, kind, source: 'hook', key: `k${id}`, payload }) as unknown as Event

afterEach(() => vi.unstubAllGlobals())

describe('the kept conversations (lib/chatCache)', () => {
  it('keeps the newest page of a session, in memory and in storage', () => {
    const evs = Array.from({ length: 12 }, (_, i) => ev(i + 1))
    keepChat('a', evs, 10)
    expect(keptChat('a')!.events.map((e) => e.id)).toEqual([3, 4, 5, 6, 7, 8, 9, 10, 11, 12])
    forgetChatMemory()
    expect(keptChat('a')!.events.map((e) => e.id)).toEqual([3, 4, 5, 6, 7, 8, 9, 10, 11, 12])
  })

  it(`keeps ${CHAT_KEPT} sessions, the one opened longest ago going first`, () => {
    for (let i = 0; i <= CHAT_KEPT; i++) keepChat(`s${i}`, [ev(i + 1)], 300, true, 1000 + i)
    expect(keptChat('s0')).toBeUndefined()
    expect(keptChat(`s${CHAT_KEPT}`)).toBeDefined()
    forgetChatMemory()
    expect(keptChat('s0')).toBeUndefined()
    expect(keptChat('s1')).toBeDefined()
    const stored = Object.keys(localStorage).filter((k) => k.startsWith('caprock-chat-'))
    expect(stored).toHaveLength(CHAT_KEPT)
  })

  it('stores long tool output and inputs cut; prompts and replies whole', () => {
    const long = 'x'.repeat(CLIP * 3)
    const post = clipEvent(ev(1, 'tool.post', { tool_response: long, tool_input: { content: long, path: 'a.go' } }))
    const p = post.payload as { tool_response: string; tool_input: { content: string; path: string } }
    expect(p.tool_response.length).toBeLessThanOrEqual(CLIP + 1)
    expect(p.tool_input.content.length).toBeLessThanOrEqual(CLIP + 1)
    expect(p.tool_input.path).toBe('a.go')
    const reply = ev(2, 'turn.assistant', { text: long })
    expect(clipEvent(reply)).toBe(reply)
  })

  it('drops the oldest events of a page too big to store, never failing', () => {
    const big = Array.from({ length: 300 }, (_, i) => ev(i + 1, 'turn.assistant', { text: 'y'.repeat(2000) }))
    keepChat('big', big, 300)
    forgetChatMemory()
    const back = keptChat('big')!
    expect(back.events.length).toBeGreaterThan(0)
    expect(back.events.length).toBeLessThan(300)
    expect(back.events[back.events.length - 1]!.id).toBe(300)
    expect(JSON.stringify(back).length).toBeLessThanOrEqual(MAX_ENTRY)
  })

  it('works in memory with storage unavailable', () => {
    vi.stubGlobal('localStorage', { get length() { throw new Error('denied') }, getItem() { throw new Error('denied') }, setItem() { throw new Error('denied') }, removeItem() { throw new Error('denied') }, key() { throw new Error('denied') } })
    expect(() => keepChat('m', [ev(1)], 300)).not.toThrow()
    expect(keptChat('m')!.events).toHaveLength(1)
    expect(() => clearChats()).not.toThrow()
    expect(keptChat('m')).toBeUndefined()
  })

  it('clearChats forgets every kept conversation', () => {
    keepChat('a', [ev(1)], 300)
    keepChat('b', [ev(2)], 300)
    localStorage.setItem('caprock.phone.choice', '{}')
    clearChats()
    forgetChatMemory()
    expect(keptChat('a')).toBeUndefined()
    expect(keptChat('b')).toBeUndefined()
    expect(localStorage.getItem('caprock.phone.choice')).toBe('{}')
  })
})
