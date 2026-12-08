import { describe, expect, it } from 'vitest'
import { acts, ciTask, clock, planLine, waitingCount, withDays } from './jarvisChat'
import type { JarvisDigest, JarvisMessage } from './api'

const NOW = new Date(2026, 11, 8, 10, 0).getTime()
const m = (id: number, at: number, p: Partial<JarvisMessage> = {}): JarvisMessage => ({ id, at, updated_at: at, role: 'jarvis', kind: 'brief', text: '', ...p })

describe('jarvisChat', () => {
  it('puts a day line before each day: Yesterday, Today, else the date', () => {
    const rows = withDays([m(1, NOW - 2 * 86_400_000), m(2, NOW - 86_400_000), m(3, NOW - 86_400_000 + 60_000), m(4, NOW)], NOW, { today: 'Today', yesterday: 'Yesterday' }, 'en')
    expect(rows.map((r) => (r.kind === 'day' ? r.label : r.message.id))).toEqual(['December 6', 1, 'Yesterday', 2, 3, 'Today', 4])
  })

  it('writes a clock time with two digits', () => {
    expect(clock(new Date(2026, 11, 8, 7, 5).getTime())).toBe('07:05')
  })

  it('knows which buttons act (a watching device gets none of them)', () => {
    expect(acts({ id: 'allow', label: 'Allow' })).toBe(true)
    expect(acts({ id: 'not_now', label: 'Not now' })).toBe(true)
    expect(acts({ id: 'open', label: 'Open' })).toBe(false)
    expect(acts({ id: 'open_url', label: 'Open' })).toBe(false)
  })

  it('words the red CI task with its job and run', () => {
    expect(ciTask({ kind: 'ci', branch: 'main', workflow: 'CI', job: 'test (windows)', url: 'https://x/1', controllable: true })).toBe('Fix the red CI on main: CI / test (windows). https://x/1')
    expect(ciTask({ kind: 'ci', controllable: true })).toBe('Fix the red CI on the default branch: CI.')
  })

  it('plans a line: plain text, a hint, or a route to the project', () => {
    const d = { agents: [{ session_id: 's1', project: 'web', controllable: true, last_activity_at: 5, dir: '/w' }] } as unknown as JarvisDigest
    expect(planLine('hello there', ['web'], d)).toEqual({ kind: 'plain', say: { text: 'hello there' } })
    expect(planLine('@web', ['web'], d)).toMatchObject({ kind: 'hint', say: { outcome: 'hint' } })
    const p = planLine('@web fix it', ['web'], d)
    expect(p).toMatchObject({ kind: 'route', project: 'web', text: 'fix it', route: { kind: 'queue', of: 1 } })
  })

  it('counts the open needs', () => {
    expect(waitingCount([m(1, NOW, { kind: 'need', status: 'open' }), m(2, NOW, { kind: 'need', status: 'snoozed' }), m(3, NOW, { kind: 'need', status: 'resolved' })])).toBe(1)
  })
})
