/**
 * The subscription after the session's name, and which Plan limits rows
 * offer Continue here (owner, 2026-12-01, variant C and variant 2).
 */
import { describe, expect, it } from 'vitest'
import type { Subscription } from './api'
import { choiceNote, headerAccount, offersContinue, tagText } from './accountSwitch'

const NOW_S = 1_800_000_000
const sub = (agent: 'claude' | 'codex', id: string, label: string, extra: Partial<Subscription> = {}): Subscription => ({
  id, agent, label, default: id === 'default', dir: '', signed_in: true, login_command: '', windows: [], sessions_7d: 1, cost_7d_usd: 0, running: 0, ...extra,
} as Subscription)

const OWN = sub('claude', 'default', 'Dspv', { account: 'me@example.com' })
const ZEN = sub('claude', 'zen', 'Zen', { windows: [{ window: 'five_hour', used_percentage: 38, resets_at: NOW_S + 3600, observed_at: 0 }] })
const CODEX = sub('codex', 'default', 'Own sign-in')

describe('tagText', () => {
  it('names the own sign-in only once the agent has another', () => {
    expect(tagText([OWN, CODEX], '', 'claude')).toBeNull()
    expect(tagText([OWN, ZEN, CODEX], '', 'claude')).toEqual({ label: 'Dspv', title: 'Ran on your own sign-in, me@example.com' })
  })

  it('names an added sign-in, DeepSeek after its key is gone, and a removed one', () => {
    expect(tagText([OWN, ZEN], 'zen', 'claude')?.label).toBe('Zen')
    expect(tagText([OWN], 'deepseek', 'claude')?.label).toBe('DeepSeek')
    expect(tagText([OWN], 'gone', 'claude')?.label).toBe('removed subscription')
  })
})

describe('headerAccount', () => {
  it('is a menu of the agent’s sign-ins, the current one among them, on the computer', () => {
    const a = headerAccount([OWN, ZEN, CODEX], 'claude', '', true)!
    expect(a.label).toBe('Dspv')
    expect(a.current).toBe('default')
    expect(a.menu).toBe(true)
    // Codex's sign-in is another agent's: never in a Claude Code session's menu.
    // Where it can go first, the current one last.
    expect(a.choices.map((c) => c.id)).toEqual(['zen', 'default'])
  })

  it('is the name alone on a paired device, or for a session with no folder', () => {
    const a = headerAccount([OWN, ZEN], 'claude', 'zen', false)!
    expect(a.label).toBe('Zen')
    expect(a.menu).toBe(false)
  })

  it('is the name alone when the agent has no other account to go to', () => {
    // Every sign-in but the one it ran on was removed.
    const alone = headerAccount([ZEN], 'claude', 'zen', true)!
    expect(alone.label).toBe('Zen')
    expect(alone.menu).toBe(false)
    const removed = headerAccount([], 'claude', 'gone', true)!
    expect(removed.label).toBe('removed subscription')
    expect(removed.menu).toBe(false)
    // A Codex session's menu is Codex's sign-ins.
    const codex = headerAccount([OWN, ZEN, CODEX, sub('codex', 'work', 'Work')], 'codex', 'work', true)!
    expect(codex.choices.map((c) => `${c.agent}:${c.id}`)).toEqual(['codex:default', 'codex:work'])
    expect(codex.menu).toBe(true)
  })

  it('is nothing for the own sign-in of an agent with one', () => {
    expect(headerAccount([OWN, CODEX], 'claude', undefined, true)).toBeNull()
  })
})

describe('choiceNote', () => {
  it('says what is left, or why there is no figure', () => {
    expect(choiceNote(ZEN, NOW_S)).toBe('62% left')
    expect(choiceNote(OWN, NOW_S)).toBe('')
    expect(choiceNote(sub('claude', 'x', 'X', { signed_in: false }), NOW_S)).toBe('not signed in')
    expect(choiceNote(sub('claude', 'deepseek', 'DeepSeek', { provider: 'deepseek' } as Partial<Subscription>), NOW_S)).toBe('API key')
  })
})

describe('offersContinue', () => {
  const row = (agent: 'claude' | 'codex', current = false) => ({ agent, current })
  it('offers another Claude Code sign-in to a Claude Code session on the computer', () => {
    expect(offersContinue(row('claude'), 'claude', true)).toBe(true)
    expect(offersContinue(row('claude'), undefined, true)).toBe(true)
  })

  it('never on the session’s own row, a Codex row, a Codex session, or a paired device', () => {
    expect(offersContinue(row('claude', true), 'claude', true)).toBe(false)
    expect(offersContinue(row('codex'), 'claude', true)).toBe(false)
    expect(offersContinue(row('claude'), 'codex', true)).toBe(false)
    expect(offersContinue(row('claude'), 'claude', false)).toBe(false)
  })
})
