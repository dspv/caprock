import { renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { SessionSummary } from './api'
import type { Tab } from './tabs'
import { buildSidebar } from './sidebar'
import type { Project } from './projects'
import { href, parseHash } from './router'
import {
  CLOSED_ROUTE, RECENTLY_CLOSED_EVENT, RECENTLY_CLOSED_KEY, RECENTLY_CLOSED_MAX, closedAgo, closedEntries, closedName, closedProject, endedSince, forgetClosed,
  fromUser, hiddenEntry, loadRecentlyClosed, markEnding, parseRecentlyClosed, recordClosed, recordMissing, reopenPlan,
  runningAgents, shownClosed, useRecentlyEnded, withClosed, withMissing, type ClosedTab,
} from './recentlyClosed'

const NOW = Date.UTC(2026, 9, 20, 12, 0)
const entry = (id: string, at = NOW): ClosedTab => ({ sessionId: id, title: `T ${id}`, projectId: 'p', cwd: '/w/p', closedAt: at, from: 'tab' })
const sess = (p: Partial<SessionSummary>) => ({ session_id: 's', cwd: '/w/p', status: 'ended', owned: true, ...p }) as SessionSummary

beforeEach(() => localStorage.clear())

describe('the list', () => {
  it('keeps the newest first, each session once, capped', () => {
    let list: ClosedTab[] = []
    for (let i = 0; i < RECENTLY_CLOSED_MAX + 5; i++) list = withClosed(list, [entry(`s${i}`, NOW + i)])
    expect(list).toHaveLength(RECENTLY_CLOSED_MAX)
    expect(list[0]!.sessionId).toBe(`s${RECENTLY_CLOSED_MAX + 4}`)
    // Closed again: back to the front, not twice.
    list = withClosed(list, [entry('s10', NOW + 100)])
    expect(list[0]!.sessionId).toBe('s10')
    expect(list.filter((e) => e.sessionId === 's10')).toHaveLength(1)
  })

  // Owner, 2026-11-27: at the top, by the time they were closed.
  it('orders by when each closed, not by when it was recorded', () => {
    let list = withClosed([], [entry('closed-at-10', NOW + 10)])
    list = withClosed(list, [entry('closed-at-30', NOW + 30)])
    // An unexpected end noticed late carries the earlier time it ended.
    list = withClosed(list, [{ ...entry('ended-at-20', NOW + 20), unexpected: true }])
    expect(list.map((e) => e.sessionId)).toEqual(['closed-at-30', 'ended-at-20', 'closed-at-10'])
    // A list stored in the old, insertion order is read sorted.
    const old = JSON.stringify([entry('old', NOW + 1), entry('new', NOW + 5)])
    expect(parseRecentlyClosed(old).map((e) => e.sessionId)).toEqual(['new', 'old'])
  })

  it('remembers where the tab stood, and reads it back', () => {
    const e = { ...entry('a'), at: 3 }
    expect(parseRecentlyClosed(JSON.stringify([e]))[0]!.at).toBe(3)
  })

  it('survives a reload, says so on window, and drops one once reopened', () => {
    const heard = vi.fn()
    window.addEventListener(RECENTLY_CLOSED_EVENT, heard)
    recordClosed([entry('a')])
    recordClosed([entry('b')])
    expect(loadRecentlyClosed().map((e) => e.sessionId)).toEqual(['b', 'a'])
    forgetClosed('b')
    expect(loadRecentlyClosed().map((e) => e.sessionId)).toEqual(['a'])
    expect(heard).toHaveBeenCalledTimes(3)
    window.removeEventListener(RECENTLY_CLOSED_EVENT, heard)
  })

  it('reads a damaged store as empty and skips bad rows', () => {
    expect(parseRecentlyClosed('{oops')).toEqual([])
    expect(parseRecentlyClosed(JSON.stringify([{ sessionId: '' }, 3, entry('ok')]))).toEqual([entry('ok')])
    localStorage.setItem(RECENTLY_CLOSED_KEY, 'null')
    expect(loadRecentlyClosed()).toEqual([])
  })

  it('lists five, leaving out a session that has a tab again', () => {
    const list = ['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((id) => entry(id))
    expect(shownClosed(list, new Set(['b'])).map((e) => e.sessionId)).toEqual(['a', 'c', 'd', 'e', 'f'])
  })
})

describe('what a close puts on it', () => {
  const pane = (id: string, kind: 'session' | 'shell' | 'observe' | 'file' | 'page', sessionId: string) => ({ type: 'pane' as const, id, target: { kind, sessionId } })
  const sessions = new Map([
    ['a1', sess({ session_id: 'a1', title: 'Agent one', cwd: '/w/p/a' })],
    ['sh', sess({ session_id: 'sh', kind: 'shell' })],
    ['o1', sess({ session_id: 'o1', title: 'Watched', owned: false })],
  ])
  const name = (s: SessionSummary) => s.title ?? ''

  it('takes an agent tab under its own title, with its folder', () => {
    const tab: Tab = { id: 't', projectId: 'p', root: pane('x', 'session', 'a1'), focusedPaneId: 'x', title: 'My tab' }
    expect(closedEntries(tab, undefined, sessions, 'My tab', name, NOW)).toEqual([{ sessionId: 'a1', title: 'My tab', projectId: 'p', cwd: '/w/p/a', closedAt: NOW }])
  })

  it('never a shell, a file or a page; a watched session is kept', () => {
    for (const [kind, id] of [['shell', 'sh'], ['file', 'f'], ['page', 'page:1']] as const) {
      const tab: Tab = { id: 't', projectId: 'p', root: pane('x', kind, id), focusedPaneId: 'x', title: 'x' }
      expect(closedEntries(tab, undefined, sessions, 'x', name, NOW), kind).toEqual([])
    }
    // A shell tab's session is a "session" leaf whose summary says shell.
    const shellTab: Tab = { id: 't', projectId: 'p', root: pane('x', 'session', 'sh'), focusedPaneId: 'x', title: 'shell' }
    expect(closedEntries(shellTab, undefined, sessions, 'shell', name, NOW)).toEqual([])
    const watched: Tab = { id: 't', projectId: 'p', root: pane('x', 'observe', 'o1'), focusedPaneId: 'x', title: 'Watched' }
    expect(closedEntries(watched, undefined, sessions, 'Watched', name, NOW).map((e) => e.sessionId)).toEqual(['o1'])
  })

  it('from a split, only the closing pane, named by its session', () => {
    const tab: Tab = {
      id: 't', projectId: 'p', focusedPaneId: 'x', title: 'Agent one',
      root: { type: 'split', id: 'sp', direction: 'row', sizes: [0.5, 0.5], children: [pane('x', 'session', 'a1'), pane('y', 'session', 'sh')] },
    }
    expect(closedEntries(tab, 'y', sessions, 'Agent one', name, NOW)).toEqual([])
    expect(closedEntries(tab, 'x', sessions, 'Agent one', name, NOW).map((e) => e.title)).toEqual(['Agent one'])
  })
})

describe('bringing one back', () => {
  it('a tab already open comes to the front', () => {
    expect(reopenPlan(entry('a'), sess({ status: 'active' }), true)).toEqual({ do: 'tab' })
  })

  it('a live process gets its tab again', () => {
    const s = sess({ status: 'idle' })
    expect(reopenPlan(entry('a'), s, false)).toEqual({ do: 'open', session: s })
  })

  it('an ended one is continued in its folder, in the mode it last ran in', () => {
    expect(reopenPlan(entry('a'), sess({ cwd: '/w/p/x', resume: { ok: true, permission_mode: 'bypassPermissions' } }), false))
      .toEqual({ do: 'resume', cwd: '/w/p/x', permissionMode: 'bypassPermissions', checked: true })
    // No longer on the list: its folder from when it closed.
    expect(reopenPlan(entry('a'), undefined, false)).toEqual({ do: 'resume', cwd: '/w/p', checked: false })
    // Listed as ended before its resume answer came: not checked either, so its page is asked first.
    expect(reopenPlan(entry('a'), sess({ cwd: '/w/p/x' }), false)).toEqual({ do: 'resume', cwd: '/w/p/x', checked: false })
  })

  it('one that cannot be continued here opens read-only; one with nowhere to go, its page', () => {
    const s = sess({ resume: { ok: false, reason: 'transcript gone' } })
    expect(reopenPlan(entry('a'), s, false)).toEqual({ do: 'open', session: s })
    expect(reopenPlan({ ...entry('a'), cwd: undefined }, undefined, false)).toEqual({ do: 'page' })
  })
})

it('says its age quietly', () => {
  expect(closedAgo(NOW - 20_000, NOW)).toBe('now')
  expect(closedAgo(NOW - 2 * 60_000, NOW)).toBe('2 min')
  expect(closedAgo(NOW - 61 * 60_000, NOW)).toBe('1 h')
  expect(closedAgo(NOW - 3 * 24 * 3600_000, NOW)).toBe('3 d')
})

// Owner, 2026-12-08 (translated): "I closed the session somehow wrongly and
// now it is not in Recently closed." And 2026-12-16: "the list is just *new
// session* — now, 1 min, 1 min, 2 min — what are these?" Only what the user
// closed, or ended, or put away here goes on it; never a session that never
// had a tab and that nobody here ended.
describe('a conversation that leaves the sidebar without a tab closing', () => {
  const T = Date.now()
  const proj = (id: string): Project => ({ id, root: `/w/${id}`, name: id, kind: 'folder', last_activity: T, pinned: true })
  const live = (p: Partial<SessionSummary>) => ({
    session_id: 's', cwd: '/w/alpha', project: 'alpha', model: '', started_at: T - 60_000, last_event_at: T, status: 'active',
    git_branch: '', owned: true, title: 'Work', activity: { phrase: '', at: '', health: 'working' }, ...p,
  }) as SessionSummary
  const model = (sessions: SessionSummary[], open: string[] = []) =>
    buildSidebar({ projects: [proj('alpha')], sessions, permissions: new Set(), costs: new Map(), openSessions: new Set(open), now: T })
  const byId = (list: SessionSummary[]) => new Map(list.map((s) => [s.session_id, s]))
  const QUICK_CHAT = '/data/chats/2026-12-08-101500'

  it('lists the running agents only, each with whether it has a tab: no shell, no quick chat, no chat, nothing ended', () => {
    const list = [
      live({ session_id: 'a1', title: 'Fix the login' }),
      live({ session_id: 't1', title: 'In a tab' }),
      live({ session_id: 'sh', kind: 'shell' }),
      live({ session_id: 'qc', cwd: QUICK_CHAT }),
      live({ session_id: 'ch', chat: true }),
      live({ session_id: 'e1', status: 'ended' }),
    ]
    const r = runningAgents(model(list, ['e1', 't1']).projects)
    expect([...r.keys()].sort()).toEqual(['a1', 't1'])
    expect(r.get('a1')).toMatchObject({ title: 'Fix the login', projectId: 'alpha', project: 'alpha', cwd: '/w/alpha', tab: false })
    expect(r.get('t1')!.tab).toBe(true)
  })

  it('puts one that had a tab and ended since on the list (/exit, idle end, another terminal), at the time Caprock ended it for idling, else now', () => {
    const before = runningAgents(model([live({ session_id: 'a1' }), live({ session_id: 'a2', title: 'Idle one' }), live({ session_id: 'a3' })], ['a1', 'a2', 'a3']).projects)
    const after = byId([
      live({ session_id: 'a1', status: 'ended' }),
      live({ session_id: 'a2', status: 'ended', idle_ended_at: T - 5 }),
      live({ session_id: 'a3' }),
    ])
    expect(endedSince(before, after, new Set(), T)).toEqual([
      { sessionId: 'a1', title: 'Work', projectId: 'alpha', cwd: '/w/alpha', closedAt: T, project: 'alpha', from: 'tab' },
      { sessionId: 'a2', title: 'Idle one', projectId: 'alpha', cwd: '/w/alpha', closedAt: T - 5, project: 'alpha', from: 'tab' },
    ])
  })

  it('never lists one that never had a tab here — a timer, a headless run, another tool — unless this window ended it', () => {
    // A minute-long scheduled run: titled or not, just started, so not "background" by the sidebar's rule.
    const timer = live({ session_id: 'ops-timer', title: undefined, description: '', started_at: T - 30_000 })
    const headless = live({ session_id: 'headless', title: 'Nightly report', owned: false })
    const run = live({ session_id: 'run', title: 'Shorten website meta strings', script_run: true })
    const mine = live({ session_id: 'mine', title: 'Stopped with the square' })
    const before = runningAgents(model([timer, headless, run, mine]).projects)
    const after = byId([timer, headless, run, mine].map((s) => ({ ...s, status: 'ended' as const, script_run: false })))
    expect(endedSince(before, after, new Set(), T)).toEqual([])
    // ■, Stop… or End on its row: the user ended it, so it is listed.
    expect(endedSince(before, after, new Set(['mine']), T)).toEqual([
      { sessionId: 'mine', title: 'Stopped with the square', projectId: 'alpha', cwd: '/w/alpha', closedAt: T, project: 'alpha', from: 'row' },
    ])
  })

  it('leaves out one continued elsewhere at its limit, tab or not', () => {
    const before = runningAgents(model([live({ session_id: 'lim' })], ['lim']).projects)
    expect(endedSince(before, byId([live({ session_id: 'lim', status: 'ended', limit_hit: { at: T } })]), new Set(['lim']), T)).toEqual([])
  })

  it('never displaces what a tab close wrote, and adds the rest by when they ended', () => {
    const tab = { ...entry('a1', NOW + 10), title: 'Tab name', at: 2 }
    expect(withMissing([tab], [entry('a1', NOW + 50), entry('a2', NOW + 20)])).toEqual([entry('a2', NOW + 20), tab])
    recordClosed([tab])
    recordMissing([entry('a1', NOW + 50)])
    expect(loadRecentlyClosed()).toEqual([tab])
  })

  it('takes a row hidden by hand with no tab, not one with a tab, a shell or a quick chat', () => {
    const list = [live({ session_id: 'a1', title: 'Fix the login' }), live({ session_id: 't1' }), live({ session_id: 'sh', kind: 'shell' }), live({ session_id: 'qc', cwd: QUICK_CHAT })]
    const m = model(list, ['t1'])
    expect(hiddenEntry(m.projects, 'a1', undefined, T)).toEqual({ sessionId: 'a1', title: 'Fix the login', projectId: 'alpha', cwd: '/w/alpha', closedAt: T, project: 'alpha', from: 'row' })
    expect(hiddenEntry(m.projects, 't1', undefined, T)).toBeUndefined()
    expect(hiddenEntry(m.projects, 'sh', undefined, T)).toBeUndefined()
    expect(hiddenEntry(m.projects, 'qc', undefined, T)).toBeUndefined()
    expect(hiddenEntry(m.projects, 'nope', undefined, T)).toBeUndefined()
  })

  it('records from one poll to the next, never from the first: a tab that ended and one ended from here, never background churn', () => {
    const timer = (id: string) => live({ session_id: id, title: undefined, description: '', started_at: T - 30_000 })
    const first = [live({ session_id: 'tabbed', title: 'My work' }), live({ session_id: 'old', status: 'ended' }), live({ session_id: 'bg', title: 'Helper' }), timer('cron-1')]
    const { rerender } = renderHook(({ list, open, ready }) => useRecentlyEnded(model(list, open).projects, byId(list), ready), { initialProps: { list: first, open: ['tabbed'], ready: false } })
    rerender({ list: first, open: ['tabbed'], ready: true })
    // The first list only takes note: what ended before the window opened is History's.
    expect(loadRecentlyClosed()).toEqual([])
    markEnding('bg')
    // Every minute a timer's run starts and ends: none of them is listed.
    const second = [live({ session_id: 'tabbed', title: 'My work', status: 'ended' }), live({ session_id: 'old', status: 'ended' }), { ...live({ session_id: 'bg', title: 'Helper' }), status: 'ended' as const }, { ...timer('cron-1'), status: 'ended' as const }, timer('cron-2')]
    rerender({ list: second, open: [], ready: true })
    const third = [...second.slice(0, 4), { ...timer('cron-2'), status: 'ended' as const }, timer('cron-3')]
    rerender({ list: third, open: [], ready: true })
    expect(loadRecentlyClosed().map((e) => e.sessionId).sort()).toEqual(['bg', 'tabbed'])
  })
})

describe('only what the user closed, by name', () => {
  it('reads a stored list without the entries the old any-session path wrote', () => {
    const tabClose = { ...entry('tab'), at: 1 }
    const unexpected = { ...entry('crash'), unexpected: true }
    const remote = { ...entry('far'), machine: 'm1', remote: 'r1' }
    const ended = { ...entry('ended'), from: 'tab' as const }
    const hidden = { ...entry('hidden'), from: 'row' as const }
    const stray = { sessionId: 'stray', title: 'new session', projectId: 'p', closedAt: NOW }
    const got = parseRecentlyClosed(JSON.stringify([tabClose, unexpected, remote, ended, hidden, stray])).map((e) => e.sessionId)
    expect(got.sort()).toEqual(['crash', 'ended', 'far', 'hidden', 'tab'])
    expect(fromUser(stray)).toBe(false)
  })

  it('names a row as its tab was, else by its project and the time it closed, never a bare "new session"', () => {
    const at = new Date(2026, 11, 16, 15, 42).getTime()
    const now = at + 60_000
    expect(closedName({ title: 'Fix the login', closedAt: at }, now)).toBe('Fix the login')
    expect(closedName({ title: 'new session', project: 'caprock', closedAt: at }, now)).toBe('caprock · 15:42')
    expect(closedName({ title: 'session', closedAt: at }, now, 'site')).toBe('site · 15:42')
    expect(closedName({ title: '', cwd: '/Users/me/dev/ops/', closedAt: at }, now)).toBe('ops · 15:42')
    expect(closedName({ title: 'New Session', cwd: 'C:\\work\\api', closedAt: at }, now)).toBe('api · 15:42')
    expect(closedName({ title: 'new session', closedAt: at }, now)).toBe('session · 15:42')
    // Another day says which.
    expect(closedName({ title: 'new session', project: 'caprock', closedAt: at }, at + 2 * 86_400_000)).toBe('caprock · 16 Dec 15:42')
    expect(closedProject({ cwd: '/w/alpha' })).toBe('alpha')
  })

  it('opens every kept closed tab at #/closed, not the Lifetime page', () => {
    expect(CLOSED_ROUTE).toBe('#/closed')
    expect(parseHash(CLOSED_ROUTE)).toEqual({ name: 'closed' })
    expect(href({ name: 'closed' })).toBe(CLOSED_ROUTE)
  })
})
