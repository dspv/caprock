import { describe, expect, it } from 'vitest'
import { hereLabel, hereRow, mayHaveMessages, mayHaveNeighbours, neighbourRows, shortSince, withNeighbourRows } from './neighbours'
import type { Health, Neighbour, NeighbourMessage, SessionSummary } from './api'
import type { ChatMessage } from './chat'

const s = (session_id: string, repo_root: string, status: SessionSummary['status'] = 'active', cwd = repo_root) => ({ session_id, repo_root, cwd, status })

describe('mayHaveNeighbours', () => {
  it('asks only when another live session is in the same repository or folder', () => {
    const me = s('a', '/r/shop')
    expect(mayHaveNeighbours(me, [me, s('b', '/r/other')])).toBe(false)
    expect(mayHaveNeighbours(me, [me, s('b', '/r/shop')])).toBe(true)
    expect(mayHaveNeighbours(me, [me, s('b', '/r/shop', 'ended')])).toBe(false)
    expect(mayHaveNeighbours(s('a', 'C:\\r\\shop'), [s('b', 'C:/r/shop/')])).toBe(true)
    expect(mayHaveNeighbours(s('a', '/r/shop', 'ended'), [s('b', '/r/shop')])).toBe(false)
    // Without the app's session list, a live session asks.
    expect(mayHaveNeighbours(me, undefined)).toBe(true)
  })
})

describe('hereLabel and shortSince', () => {
  it('counts the pill and says how long in a few characters', () => {
    expect(hereLabel(2)).toBe('2 here')
    const now = Date.parse('2026-12-08T12:00:00Z')
    expect(shortSince(undefined, now)).toBe('')
    expect(shortSince(now - 30_000, now)).toBe('')
    expect(shortSince(now - 4 * 60_000, now)).toBe('4m')
    expect(shortSince(now - 3 * 3_600_000, now)).toBe('3h')
    expect(shortSince(now - 3 * 86_400_000, now)).toBe('3d')
  })
})

describe('hereRow', () => {
  const now = Date.parse('2026-12-08T12:00:00Z')
  const n: Neighbour = {
    session_id: 'b', name: 'Fix login', agent: 'claude', agent_label: 'Claude Code', subscription_label: 'Zen', status: 'active',
    files: ['api/checkout.go'], started_by_caprock: false, receives: 'hooks', doing: 'Running tests in payments/', branch: 'fix/retry',
  }
  const live = (health: Health | undefined, status: SessionSummary['status'] = 'active') =>
    ({ session_id: 'b', status, last_event_at: now - 4 * 60_000, activity: health ? { health } : undefined }) as SessionSummary

  it('says the state as the app reads it, with how long when it rests', () => {
    expect(hereRow(n, live('working'), [], now)).toMatchObject({ state: 'working', tone: 'ok' })
    expect(hereRow(n, live('waiting-on-you'), [], now)).toMatchObject({ state: 'waiting', tone: 'warn' })
    expect(hereRow(n, live('idle'), [], now)).toMatchObject({ state: 'idle 4m', tone: 'faint' })
    expect(hereRow(n, live('done'), [], now)).toMatchObject({ state: 'done 4m', tone: 'faint' })
    expect(hereRow(n, live(undefined, 'ended'), [], now).state).toBe('done 4m')
    // Not in the app's list: the daemon's status alone, no time.
    expect(hereRow(n, undefined, [], now).state).toBe('idle')
  })

  it('second line: what it does and its branch, just the branch without a doing', () => {
    expect(hereRow(n, undefined, [], now).sub).toBe('Running tests in payments/ · fix/retry')
    expect(hereRow({ ...n, doing: undefined }, undefined, [], now).sub).toBe('fix/retry')
    expect(hereRow({ ...n, doing: undefined, branch: undefined }, undefined, [], now).sub).toBe('')
  })

  it('warns when it edits this session’s files, naming the first and counting the rest', () => {
    expect(hereRow(n, undefined, [], now).warn).toBe('')
    expect(hereRow(n, undefined, ['api/checkout.go'], now).warn).toBe('⚠ also edits api/checkout.go')
    const two = hereRow(n, undefined, ['api/checkout.go', 'api/cart.go', 'ui/x.ts'], now)
    expect(two.warn).toBe('⚠ also edits api/checkout.go +2')
    expect(two.title).toContain('Also edited by this session: api/checkout.go, api/cart.go, ui/x.ts')
    expect(two.title).toContain('Claude Code on Zen · fix/retry')
  })
})

const msg = (over: Partial<NeighbourMessage>): NeighbourMessage => ({
  id: 1, ts: Date.parse('2026-12-03T12:00:00Z'), from: 'b', from_name: 'Fix login', to: 'a', to_name: 'Checkout',
  text: 'I take api/checkout.go', delivered_at: Date.parse('2026-12-03T12:01:00Z'), delivered_via: 'hook', direction: 'received', ...over,
})

describe('neighbourRows', () => {
  it('names the other side, marks a sent one still waiting, and leaves out what this session has not been given or got typed in', () => {
    const rows = neighbourRows([
      msg({ id: 1 }),
      msg({ id: 2, direction: 'sent', from: 'a', to: 'b', text: 'ok, I stay off it\nsecond line', delivered_at: 0, delivered_via: undefined }),
      msg({ id: 3, delivered_via: 'typed' }),
      msg({ id: 4, delivered_at: 0, delivered_via: undefined }),
    ])
    expect(rows.map((r) => [r.id, r.neighbour?.dir, r.neighbour?.name, r.neighbour?.waiting, r.text])).toEqual([
      [-1, 'received', 'Fix login', false, 'I take api/checkout.go'],
      [-2, 'sent', 'Checkout', true, 'ok, I stay off it'],
    ])
    expect(rows[1]!.raw).toBe('ok, I stay off it\nsecond line')
    expect(rows.every((r) => r.kind === 'notice')).toBe(true)
    expect(rows.every((r) => r.neighbour?.repo === undefined)).toBe(true)
  })

  it('names the other side’s repository on a message between two checkouts (issue #1267)', () => {
    const rows = neighbourRows([
      msg({ id: 5, from: 'far', from_name: 'Pricing copy', from_repository: 'site', to_repository: 'shop' }),
      msg({ id: 6, direction: 'sent', from: 'a', to: 'far', to_name: 'Pricing copy', from_repository: 'shop', to_repository: 'site' }),
    ])
    expect(rows.map((r) => [r.neighbour?.dir, r.neighbour?.name, r.neighbour?.repo])).toEqual([
      ['received', 'Pricing copy', 'site'],
      ['sent', 'Pricing copy', 'site'],
    ])
  })
})

describe('mayHaveMessages', () => {
  it('asks when another live session runs anywhere, as a message may come from another repository', () => {
    const me = s('a', '/r/shop')
    expect(mayHaveMessages(me, [me, s('b', '/r/site')])).toBe(true)
    expect(mayHaveMessages(me, [me, s('b', '/r/site', 'ended')])).toBe(false)
    expect(mayHaveMessages(me, [me])).toBe(false)
    expect(mayHaveMessages(s('a', '/r/shop', 'ended'), [s('b', '/r/shop')])).toBe(false)
    expect(mayHaveMessages(me, undefined)).toBe(true)
  })
})

describe('withNeighbourRows', () => {
  const m = (id: number, at: string): ChatMessage => ({ id, kind: 'user', ts: `2026-12-03T${at}:00Z`, text: String(id) })
  const r = (id: number, at: string): ChatMessage => ({ id, kind: 'notice', ts: `2026-12-03T${at}:00Z`, text: 'n', neighbour: { dir: 'received', name: 'x', waiting: false } })

  it('puts each row where it happened, and none before the first message shown unless the start is shown', () => {
    const shown = [m(10, '12:00'), m(11, '12:10'), m(12, '12:20')]
    const rows = [r(-1, '11:00'), r(-2, '12:05'), r(-3, '12:30')]
    expect(withNeighbourRows(shown, rows, false).map((x) => x.id)).toEqual([10, -2, 11, 12, -3])
    expect(withNeighbourRows(shown, rows, true).map((x) => x.id)).toEqual([-1, 10, -2, 11, 12, -3])
  })

  it('returns the shown messages themselves when there is nothing to add', () => {
    const shown = [m(10, '12:00')]
    expect(withNeighbourRows(shown, [], false)).toBe(shown)
    expect(withNeighbourRows(shown, [r(-1, '11:00')], false)).toBe(shown)
  })
})
