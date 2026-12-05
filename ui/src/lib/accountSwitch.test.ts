/**
 * The subscription after the session's name, where it can go, and how
 * (owner, 2026-12-01, variant C and variant 2): another Claude Code sign-in
 * is a move of the same conversation, Codex a relay from a summary.
 */
import { describe, expect, it } from 'vitest'
import type { Subscription } from './api'
import { AFTER_TURN, choiceNote, goKind, headerAccount, midTurn, menuName, moveCostLine, moveQuestion, moveStops, offersContinue, tagText } from './accountSwitch'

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
    expect(tagText([OWN], 'openrouter', 'claude')).toEqual({ label: 'OpenRouter', title: 'Ran on OpenRouter, on your OpenRouter key' })
    expect(tagText([OWN], 'gone', 'claude')?.label).toBe('removed subscription')
  })
})

describe('headerAccount', () => {
  it('lists Claude Code sign-ins first with the current one ticked in its place, then Codex by name', () => {
    const a = headerAccount([OWN, ZEN, CODEX], 'claude', '', true)!
    expect(a.label).toBe('Dspv')
    expect(a.current).toBe('default')
    expect(a.menu).toBe(true)
    expect(a.choices.map((c) => [`${c.sub.agent}:${c.sub.id}`, c.kind, c.text])).toEqual([
      ['claude:default', 'current', 'Dspv'],
      ['claude:zen', 'move', 'Zen'],
      ['codex:default', 'relay', 'Codex'],
    ])
  })

  it('leaves out a Codex sign-in that is not signed in', () => {
    const a = headerAccount([OWN, ZEN, sub('codex', 'default', 'Own sign-in', { signed_in: false })], 'claude', '', true)!
    expect(a.choices.map((c) => c.kind)).toEqual(['current', 'move'])
  })

  it('is the name alone on a paired device, or for a session with no folder', () => {
    const a = headerAccount([OWN, ZEN, CODEX], 'claude', 'zen', false)!
    expect(a.label).toBe('Zen')
    expect(a.menu).toBe(false)
  })

  it('is the name alone when there is nowhere to go', () => {
    const alone = headerAccount([ZEN], 'claude', 'zen', true)!
    expect(alone.label).toBe('Zen')
    expect(alone.menu).toBe(false)
    const removed = headerAccount([], 'claude', 'gone', true)!
    expect(removed.label).toBe('removed subscription')
    expect(removed.menu).toBe(false)
  })

  it('relays a Codex session to its other Codex sign-ins: continue-on moves only Claude Code', () => {
    const codex = headerAccount([OWN, ZEN, CODEX, sub('codex', 'work', 'Work')], 'codex', 'work', true)!
    expect(codex.choices.map((c) => [`${c.sub.agent}:${c.sub.id}`, c.kind])).toEqual([['codex:default', 'relay'], ['codex:work', 'current']])
    expect(codex.menu).toBe(true)
  })

  it('is nothing for the own sign-in of an agent with one', () => {
    expect(headerAccount([OWN, CODEX], 'claude', undefined, true)).toBeNull()
  })
})

describe('goKind and menuName', () => {
  it('moves Claude Code to Claude Code; everything else is a summary', () => {
    expect(goKind('claude', ZEN)).toBe('move')
    expect(goKind(undefined, OWN)).toBe('move')
    expect(goKind('claude', CODEX)).toBe('relay')
    expect(goKind('codex', sub('codex', 'work', 'Work'))).toBe('relay')
    expect(menuName(sub('codex', 'work', 'Work'))).toBe('Work')
    expect(menuName(sub('codex', 'default', 'Own sign-in', { default: true }))).toBe('Codex')
  })
})

describe('choiceNote', () => {
  it('says what is left, or why there is no figure', () => {
    expect(choiceNote(ZEN, NOW_S)).toMatch(/^62% (5h|week) left$/)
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

describe('the move', () => {
  it('waits while a turn runs or a tool call waits on a permission', () => {
    expect(midTurn('working', false)).toBe(true)
    expect(midTurn('looping', false)).toBe(true)
    expect(midTurn('waiting', true)).toBe(true)
    expect(midTurn('idle', false)).toBe(false)
    expect(midTurn('waiting', false)).toBe(false)
    expect(midTurn('ended', false)).toBe(false)
    expect(AFTER_TURN).toBe('after this turn')
  })

  it('goes when the turn ended and only background work remains, unless a permission waits', () => {
    expect(midTurn('working', false, true)).toBe(false)
    expect(midTurn('working', true, true)).toBe(true)
  })

  it('says the session ends only when Caprock started it', () => {
    expect(moveQuestion('Zen', true, false)).toBe('Move this conversation to Zen? It continues there with its full history; this session ends.')
    expect(moveQuestion('Zen', false, false)).toBe('Move this conversation to Zen? It continues there with its full history; the original stays open where it runs.')
    expect(moveQuestion('Zen', true, true)).toBe('Move this conversation to Zen? It continues there with its full history.')
  })

  it('warns what background work stops, only when the move ends the process', () => {
    const c = (agents: number, shells: number, monitors: number) => ({ agents, shells, monitors })
    expect(moveStops(c(2, 0, 1), true, false)).toBe('Its background work stops: 2 subagents, 1 monitor.')
    expect(moveStops(c(1, 1, 0), true, false)).toBe('Its background work stops: 1 subagent, 1 shell.')
    expect(moveStops(c(0, 3, 2), true, false)).toBe('Its background work stops: 3 shells, 2 monitors.')
    // No background work: nothing extra.
    expect(moveStops(c(0, 0, 0), true, false)).toBe('')
    // Left running where it runs: its work keeps running there.
    expect(moveStops(c(2, 1, 1), false, false)).toBe('')
    // Already ended: no process to end.
    expect(moveStops(c(2, 1, 1), true, true)).toBe('')
  })

  it('says what the first reply costs uncached, labelled an estimate', () => {
    // The dollars are the daemon's cold_call_usd, from the pricing table; the UI only words it.
    expect(moveCostLine({ tokens: 262_000, cold_call_usd: 1.6375 }))
      .toBe('First reply re-reads 262k tokens of context: about $1.64 at API prices (estimate).')
    expect(moveCostLine({ tokens: 1_000_000, cold_call_usd: 6.25 })).toMatch(/1M tokens.*about \$6\.25.*\(estimate\)\.$/)
  })

  it('says nothing when the context or its price is unknown', () => {
    expect(moveCostLine(undefined)).toBe('')
    expect(moveCostLine({ tokens: 262_000 })).toBe('')
    expect(moveCostLine({ tokens: 262_000, cold_call_usd: 0 })).toBe('')
    expect(moveCostLine({ tokens: 0, cold_call_usd: 1.2 })).toBe('')
  })
})
