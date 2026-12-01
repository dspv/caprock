/**
 * Which Plan limits rows the inspector shows (owner, 2026-12-01, translated:
 * "agreed on every point"): a row per subscription used in seven days, the
 * session in front's first, the rest in a fixed order; what is left of the
 * tighter window; a reset that passed reads "reopened", never 0% or 100%.
 */
import { describe, expect, it } from 'vitest'
import type { Subscription, SubscriptionWindow } from './api'
import { leftTone, planRows, rowName, tighter } from './planRows'
import { rowHint } from '@/components/PlanLimitRows'

const NOW = 1_800_000_000 // unix seconds

const win = (window: SubscriptionWindow['window'], used: number, resetsIn = 3600): SubscriptionWindow =>
  ({ window, used_percentage: used, resets_at: NOW + resetsIn, observed_at: (NOW - 60) * 1000 })

function sub(agent: 'claude' | 'codex', id: string, sessions: number, windows: SubscriptionWindow[] = [], over: Partial<Subscription> = {}): Subscription {
  return {
    id, agent, label: id === 'default' ? 'Own sign-in' : id[0]!.toUpperCase() + id.slice(1), default: id === 'default', dir: '', signed_in: true,
    login_command: '', windows, sessions_7d: sessions, cost_7d_usd: 0, running: 0, ...over,
  }
}

const all = [
  sub('claude', 'default', 38, [win('five_hour', 38), win('seven_day', 21)]),
  sub('claude', 'zen', 9, [win('five_hour', 66), win('seven_day', 29)]),
  sub('claude', 'idle', 0, [win('five_hour', 10)]),
  sub('claude', 'deepseek', 4, [], { provider: 'deepseek', label: 'DeepSeek' }),
  sub('codex', 'default', 45, [win('seven_day', 45)]),
  sub('codex', 'work', 0),
]

describe('which rows show', () => {
  it('lists every sign-in that ran a session in seven days, never one left alone for a week or a provider', () => {
    const rows = planRows(all, { agent: 'claude' }, NOW)
    expect(rows.map((r) => r.key)).toEqual(['claude:default', 'claude:zen', 'codex:default'])
  })

  it('puts the session in front first and marks it; the rest keep their order', () => {
    const rows = planRows(all, { agent: 'codex' }, NOW)
    expect(rows.map((r) => r.key)).toEqual(['codex:default', 'claude:default', 'claude:zen'])
    expect(rows.map((r) => r.current)).toEqual([true, false, false])
    const zen = planRows(all, { agent: 'claude', subscription: 'zen' }, NOW)
    expect(zen.map((r) => r.key)).toEqual(['claude:zen', 'claude:default', 'codex:default'])
  })

  it('never re-sorts by what is left', () => {
    const fuller = all.map((s) => (s.id === 'zen' ? { ...s, windows: [win('five_hour', 99)] } : s))
    expect(planRows(fuller, { agent: 'claude' }, NOW).map((r) => r.key)).toEqual(['claude:default', 'claude:zen', 'codex:default'])
  })

  it('shows the session in front even before a turn of it counts', () => {
    const rows = planRows(all, { agent: 'claude', subscription: 'idle' }, NOW)
    expect(rows[0]).toMatchObject({ key: 'claude:idle', current: true, sessions7d: 0 })
  })

  it('is one row with a single subscription', () => {
    const rows = planRows([sub('claude', 'default', 3, [win('five_hour', 50)])], { agent: 'claude' }, NOW)
    expect(rows).toHaveLength(1)
    expect(rows[0]).toMatchObject({ name: 'Claude Code', current: true })
  })

  it('marks nothing for an agent without plans, and lists nothing without a list or windows', () => {
    expect(planRows(all, { agent: 'gemini' }, NOW).some((r) => r.current)).toBe(false)
    expect(planRows([], { agent: 'claude' }, NOW)).toEqual([])
    expect(planRows([], { agent: 'gemini' }, NOW, { five_hour: { used_percentage: 10, resets_at: NOW + 60 } })).toEqual([])
  })

  it('before the list answers, is the session’s own row from the windows the inspector reads', () => {
    const rows = planRows([], { agent: 'claude' }, NOW, { five_hour: { used_percentage: 41, resets_at: NOW + 3600 } })
    expect(rows).toHaveLength(1)
    expect(rows[0]).toMatchObject({ key: 'claude:default', name: 'Claude Code', current: true, sessions7d: undefined })
    expect(rows[0]!.tight).toMatchObject({ window: 'five_hour', left: 59, tone: 'calm' })
  })
})

describe('what a row says', () => {
  it('names the own sign-in by its agent unless renamed, and Codex’s say Codex', () => {
    expect(rowName({ agent: 'claude', label: 'Own sign-in', default: true })).toBe('Claude Code')
    expect(rowName({ agent: 'claude', label: 'Personal', default: true })).toBe('Personal')
    expect(rowName({ agent: 'claude', label: 'Zen', default: false })).toBe('Zen')
    expect(rowName({ agent: 'codex', label: 'Own sign-in', default: true })).toBe('Codex')
    expect(rowName({ agent: 'codex', label: 'Work', default: false })).toBe('Codex · Work')
  })

  it('reads what is left of the tighter window, the weekly one on a tie', () => {
    const [own, zen, codex] = planRows(all, { agent: 'claude' }, NOW)
    expect(own!.tight).toMatchObject({ window: 'five_hour', left: 62 })
    expect(zen!.tight).toMatchObject({ window: 'five_hour', left: 34, tone: 'warn' })
    expect(codex!.tight).toMatchObject({ window: 'seven_day', left: 55 })
    const tie = planRows([sub('claude', 'default', 1, [win('five_hour', 50), win('seven_day', 50)])], { agent: 'claude' }, NOW)[0]!
    expect(tie.tight!.window).toBe('seven_day')
    expect(tighter(undefined, undefined)).toBeUndefined()
  })

  it('is calm above 40% left, amber at 40% or less, red under 15%', () => {
    expect(leftTone(41)).toBe('calm')
    expect(leftTone(40)).toBe('warn')
    expect(leftTone(15)).toBe('warn')
    expect(leftTone(14)).toBe('danger')
  })

  it('says a window whose reset passed has reopened, never 0% or 100%', () => {
    const past = sub('claude', 'default', 2, [win('five_hour', 100, -600), win('seven_day', 80)])
    const [r] = planRows([past], { agent: 'claude' }, NOW)
    expect(r!.five).toMatchObject({ reopened: true })
    expect(r!.five!.left).toBeUndefined()
    // The week is still current: it is the tighter one.
    expect(r!.tight).toMatchObject({ window: 'seven_day', left: 20, tone: 'warn' })
    const both = sub('claude', 'default', 2, [win('five_hour', 100, -600), win('seven_day', 100, -60)])
    const [b] = planRows([both], { agent: 'claude' }, NOW)
    expect(b!.tight).toBeUndefined()
    expect(b!.reopenedWin).toMatchObject({ window: 'seven_day', reopened: true })
  })

  it('on hover, the resets and the week’s sessions', () => {
    const [own] = planRows(all, { agent: 'claude' }, NOW)
    const hint = rowHint(own!, NOW * 1000)
    expect(hint).toMatch(/^5-hour resets \S.* · weekly resets \S.* · 7 days: 38 sessions$/)
    const one = planRows([sub('claude', 'default', 1, [win('five_hour', 100, -600)])], { agent: 'claude' }, NOW)[0]!
    expect(rowHint(one, NOW * 1000)).toMatch(/^5-hour reopened \S.* · 7 days: 1 session$/)
  })
})
