/**
 * Empty sessions (lib/emptySession.ts), in the exact shape read off the
 * owner's machine on 2026-12-16: status ended, no title, 0 turns, 0 tokens,
 * 0 tool calls, started and last heard in the same second, waiting at the
 * prompt, in the folder of a project he works in — one every 1–3 minutes.
 */
import { describe, expect, it } from 'vitest'
import type { SessionSummary } from './api'
import { isEmptySession } from './emptySession'
import { buildSidebar } from './sidebar'
import type { Project } from './projects'
import { closedEntries, endedSince, runningAgents } from './recentlyClosed'
import type { Tab } from './tabs'

const T = Date.now()
const zero = { session_id: 'x', turns: 0, tool_calls: 0, files_touched: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 0 }

/** The shape from the owner's machine. */
function probe(id: string, p: Partial<SessionSummary> = {}): SessionSummary {
  const at = T - 90_000
  return {
    session_id: id, cwd: '/Users/me/dev/caprock', repo_root: '/Users/me/dev/caprock', project: 'caprock', model: '', git_branch: 'master',
    status: 'ended', owned: false, started_at: at, last_event_at: at, has_hooks: true, has_transcript: false, transcript_path: '', version: '',
    stats: { ...zero, session_id: id },
    activity: { phrase: 'waiting at the prompt', at: '', health: 'idle' },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
    ...p,
  } as SessionSummary
}
const work = (id: string, p: Partial<SessionSummary> = {}) => probe(id, { status: 'active', title: 'Fix the login', stats: { ...zero, session_id: id, turns: 3, tokens_in: 1200, tokens_out: 300, tool_calls: 4 }, activity: { phrase: '', at: '', health: 'working' }, ...p })

describe('an empty session', () => {
  it('is the owner-machine shape: ended, untitled, no turn, no token, no tool call', () => {
    expect(isEmptySession(probe('p1'))).toBe(true)
    // Started by Caprock and ended unused: still nothing to read.
    expect(isEmptySession(probe('p2', { owned: true }))).toBe(true)
    // While it runs, only when Caprock did not start it.
    expect(isEmptySession(probe('p3', { status: 'active' }))).toBe(true)
    expect(isEmptySession(probe('p4', { status: 'active', owned: true }))).toBe(false)
  })

  it('is not anything with a word, a token, a call or a subagent in it, a shell, or a summary with no counters', () => {
    expect(isEmptySession(probe('a', { title: 'Ops timer' }))).toBe(false)
    expect(isEmptySession(probe('b', { name: 'mine' }))).toBe(false)
    expect(isEmptySession(probe('c', { description: 'look at the logs' }))).toBe(false)
    expect(isEmptySession(probe('d', { stats: { ...zero, turns: 1 } }))).toBe(false)
    expect(isEmptySession(probe('e', { stats: { ...zero, tokens_in: 10 } }))).toBe(false)
    expect(isEmptySession(probe('f', { stats: { ...zero, tool_calls: 1 } }))).toBe(false)
    expect(isEmptySession(probe('g', { live_subagents: 1, status: 'active' }))).toBe(false)
    expect(isEmptySession(probe('h', { kind: 'shell' }))).toBe(false)
    expect(isEmptySession(probe('i', { stats: undefined as unknown as SessionSummary['stats'] }))).toBe(false)
  })
})

describe('left out of every list a person reads', () => {
  const proj: Project = { id: 'caprock', root: '/Users/me/dev/caprock', name: 'caprock', kind: 'folder', last_activity: T, pinned: true }
  const model = (sessions: SessionSummary[], open: string[] = [], asks: string[] = []) =>
    buildSidebar({ projects: [proj], sessions, permissions: new Set(asks), costs: new Map(), openSessions: new Set(open), now: T })
  const ids = (m: ReturnType<typeof model>) => m.projects.flatMap((n) => n.worktrees.flatMap((w) => w.sessions.map((x) => x.session.session_id)))

  it('the sidebar: not a row and not a count, unless it has a tab or asks for something', () => {
    const live = [work('w1'), probe('e1', { status: 'active' }), probe('e2', { status: 'active' })]
    const m = model(live)
    expect(ids(m)).toEqual(['w1'])
    expect(m.projects[0]!.agents).toBe(1)
    expect(ids(model(live, ['e1']))).toContain('e1')
    expect(ids(model(live, [], ['e2']))).toContain('e2')
  })

  it('Recently closed: never from the poll, never from a closing tab', () => {
    // Even one that had a tab here and that this window asked to end.
    const before = runningAgents(model([work('w1'), probe('e1', { status: 'active' })], ['w1', 'e1']).projects)
    const after = new Map([['w1', work('w1', { status: 'ended' })], ['e1', probe('e1')]])
    expect(endedSince(before, after, new Set(['e1']), T).map((e) => e.sessionId)).toEqual(['w1'])
    const pane = (sessionId: string) => ({ type: 'pane' as const, id: `p-${sessionId}`, target: { kind: 'session' as const, sessionId } })
    const sessions = new Map([['e1', probe('e1', { status: 'active', owned: true })], ['w1', work('w1')]])
    const tab = (id: string): Tab => ({ id: `t-${id}`, projectId: 'caprock', root: pane(id), focusedPaneId: `p-${id}`, title: 'new session' })
    expect(closedEntries(tab('e1'), undefined, sessions, 'new session', () => '', T, 0)).toEqual([])
    expect(closedEntries(tab('w1'), undefined, sessions, 'Fix the login', () => '', T, 0).map((e) => e.sessionId)).toEqual(['w1'])
  })
})
