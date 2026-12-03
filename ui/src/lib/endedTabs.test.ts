import { describe, expect, it } from 'vitest'
import type { AgentExit, SessionSummary } from './api'
import { endedElsewhereToast, endedTabAction, endedTabSessions } from './endedTabs'
import type { PaneLeaf, Tab, TabTarget } from './tabs'

const leaf = (id: string, target: TabTarget): PaneLeaf => ({ type: 'pane', id, target })
const tab = (id: string, ...ls: PaneLeaf[]): Tab => ({
  id,
  projectId: 'p',
  title: id,
  focusedPaneId: ls[0]!.id,
  root: ls.length === 1 ? ls[0]! : { type: 'split', id: `${id}-split`, direction: 'row', children: ls, sizes: ls.map(() => 1 / ls.length) },
})
const exit = (over: Partial<AgentExit>): AgentExit => ({ session_id: 's', code: 0, early: false, ran_ms: 60_000, tail: '', at: 1, ...over })

describe('endedTabAction', () => {
  // Owner, 2026-12-03: ended on the phone, the desktop tab hung on as live.
  it('closes a tab whose session somebody ended on purpose', () => {
    expect(endedTabAction(exit({ stopped: true }))).toBe('close')
    expect(endedTabAction(exit({ stopped: true, code: -1 }))).toBe('close')
  })
  it('says an end nobody asked for, as when the tab saw it', () => {
    expect(endedTabAction(exit({ code: -1, unexpected: true }))).toBe('unexpected')
  })
  it('shows the conversation for any other end', () => {
    expect(endedTabAction(exit({}))).toBe('observe')
    expect(endedTabAction(exit({ code: 1, early: true, unexpected: true }))).toBe('observe')
  })
  // Running again under its id (a resume just started): 409 or 404, no report.
  it('leaves a session with no report alone', () => {
    expect(endedTabAction(null)).toBe('wait')
    expect(endedTabAction(undefined)).toBe('wait')
  })
})

describe('endedTabSessions', () => {
  const sessions = new Map<string, Pick<SessionSummary, 'status' | 'limit_hit'>>([
    ['live', { status: 'active' }],
    ['ended', { status: 'ended' }],
    ['moved', { status: 'ended', limit_hit: { at: 1 } }],
    ['sh', { status: 'ended' }],
    ['seen', { status: 'ended' }],
  ])
  it('lists the terminal panes whose session the list says has ended, once each', () => {
    const tabs = [
      tab('a', leaf('a1', { kind: 'session', sessionId: 'live' })),
      tab('b', leaf('b1', { kind: 'session', sessionId: 'ended' }), leaf('b2', { kind: 'shell', sessionId: 'sh' })),
      tab('c', leaf('c1', { kind: 'session', sessionId: 'ended' })),
    ]
    expect(endedTabSessions(tabs, sessions)).toEqual(['ended', 'sh'])
  })
  it('leaves a session continued at its limit to that move, and a read-only view as it is', () => {
    const tabs = [
      tab('a', leaf('a1', { kind: 'session', sessionId: 'moved' })),
      tab('b', leaf('b1', { kind: 'observe', sessionId: 'seen' })),
      tab('c', leaf('c1', { kind: 'session', sessionId: 'unknown' })),
    ]
    expect(endedTabSessions(tabs, sessions)).toEqual([])
  })
})

describe('endedElsewhereToast', () => {
  it('names the session and says its conversation is kept', () => {
    expect(endedElsewhereToast('fix login')).toBe('“fix login” was ended, so its tab closed. The conversation is saved — reopen it from History or the sidebar.')
  })
})
