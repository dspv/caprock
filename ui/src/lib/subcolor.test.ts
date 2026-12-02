import { describe, expect, it } from 'vitest'
import type { Subscription } from './api'
import { inUse, paletteColor, SUB_PALETTE, subColorOf, subColors } from './subcolor'

function sub(agent: 'claude' | 'codex', id: string, label: string, over: Partial<Subscription> = {}): Subscription {
  return {
    id, agent, label, default: id === 'default', dir: `/h/${id}`, signed_in: true, login_command: '',
    windows: [], sessions_7d: 0, cost_7d_usd: 0, running: 0, ...over,
  } as Subscription
}

const DSPV = sub('claude', 'default', 'Dspv')
const ZEN = sub('claude', 'zen', 'Zen', { created_at: 200 })
const WORK = sub('claude', 'work', 'Work', { created_at: 100 })
const CODEX = sub('codex', 'default', 'Own sign-in')
const CODEX_OUT = sub('codex', 'default', 'Own sign-in', { signed_in: false })
const DEEPSEEK = sub('claude', 'deepseek', 'DeepSeek', { provider: 'deepseek', default: false })

describe('subColors', () => {
  it('is off with one subscription in use', () => {
    expect(subColors([]).size).toBe(0)
    expect(subColors([DSPV]).size).toBe(0)
    // Codex listed but not signed in is not a second subscription.
    expect(subColors([DSPV, CODEX_OUT]).size).toBe(0)
  })

  it('colours every subscription once there are two', () => {
    const c = subColors([DSPV, ZEN, CODEX])
    expect(c.size).toBe(3)
    expect(new Set([...c.values()].map((x) => x.color)).size).toBe(3)
    expect(c.get('claude:zen')?.name).toBe('Zen')
    expect(c.get('codex:default')?.name).toBe('Codex')
  })

  it('hands out the own sign-ins first, then the added ones as added, then providers', () => {
    const c = subColors([DEEPSEEK, ZEN, WORK, CODEX, DSPV])
    const at = (k: string) => c.get(k)?.index
    expect([at('claude:default'), at('codex:default'), at('claude:work'), at('claude:zen'), at('claude:deepseek')]).toEqual([0, 1, 2, 3, 4])
    expect(c.get('claude:default')?.color).toBe('var(--sub-1)')
  })

  it('keeps colours put when a subscription is added or Codex signs in', () => {
    const before = subColors([DSPV, ZEN, CODEX_OUT])
    const after = subColors([DSPV, ZEN, CODEX, sub('claude', 'new', 'New', { created_at: 300 })])
    expect(after.get('claude:default')?.color).toBe(before.get('claude:default')?.color)
    expect(after.get('claude:zen')?.color).toBe(before.get('claude:zen')?.color)
    expect(after.get('codex:default')?.color).toBe(before.get('codex:default')?.color)
  })

  it('is the same whatever order the list comes in', () => {
    const a = subColors([DSPV, ZEN, WORK, CODEX])
    const b = subColors([CODEX, WORK, ZEN, DSPV])
    expect([...b.entries()].sort()).toEqual([...a.entries()].sort())
  })

  it('repeats the palette past its end', () => {
    expect(paletteColor(SUB_PALETTE.length)).toBe(paletteColor(0))
    expect(paletteColor(1)).not.toBe(paletteColor(0))
  })
})

describe('subColorOf', () => {
  const c = subColors([DSPV, ZEN, CODEX])

  it('reads a session with no subscription as its agent own sign-in', () => {
    expect(subColorOf(c, 'claude', undefined)).toBe(c.get('claude:default'))
    expect(subColorOf(c, undefined, '')).toBe(c.get('claude:default'))
    expect(subColorOf(c, 'codex', undefined)).toBe(c.get('codex:default'))
    expect(subColorOf(c, 'claude', 'zen')?.name).toBe('Zen')
  })

  it('has none for an agent without subscriptions, a removed one, or colours off', () => {
    expect(subColorOf(c, 'gemini', undefined)).toBeUndefined()
    expect(subColorOf(c, 'claude', 'gone')).toBeUndefined()
    expect(subColorOf(subColors([DSPV]), 'claude', undefined)).toBeUndefined()
  })
})

describe('inUse', () => {
  it('counts signed-in, added and provider entries', () => {
    expect(inUse(DSPV)).toBe(true)
    expect(inUse(CODEX_OUT)).toBe(false)
    expect(inUse(sub('claude', 'x', 'X', { signed_in: false }))).toBe(true)
    expect(inUse(DEEPSEEK)).toBe(true)
  })
})
