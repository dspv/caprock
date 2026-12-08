import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, type PendingTab } from './api'
import { live } from './live'
import { pendingTabReader, usePendingTabOpens } from './pendingTabs'
import { activeTab, EMPTY_WORKSPACE, workspaceReducer, type Workspace, type WorkspaceAction } from './tabs'

afterEach(() => { vi.restoreAllMocks() })

const open = (sessionId: string, projectId = 'p1') => ({ type: 'open' as const, target: { kind: 'session' as const, sessionId }, projectId, title: sessionId })
const run = (...actions: WorkspaceAction[]): Workspace => actions.reduce(workspaceReducer, EMPTY_WORKSPACE)
const pending = (session_id: string): PendingTab => ({ session_id, at: 1 })

describe('a tab opened in the background', () => {
  it('goes last, before the pages, and nothing in front changes', () => {
    let ws = run(open('a', 'p1'), open('b', 'p2'))
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'page', sessionId: 'page:1', url: 'https://example.com' }, projectId: 'p2', title: 'page' })
    ws = workspaceReducer(ws, { type: 'activate', tabId: ws.tabs[1]!.id })
    const before = { front: activeTab(ws)?.id, project: ws.activeProject, active: ws.activeByProject, recent: ws.recent }
    ws = workspaceReducer(ws, { ...open('new', 'p3'), background: true })
    expect(ws.tabs.map((t) => t.title)).toEqual(['a', 'b', 'new', 'page'])
    expect(activeTab(ws)?.id).toBe(before.front)
    expect(ws.activeProject).toBe(before.project)
    expect(ws.activeByProject).toEqual(before.active)
    expect(ws.recent).toEqual(before.recent)
  })

  it('leaves a session that already has a tab alone: no duplicate, no switch', () => {
    const ws = run(open('a', 'p1'), open('b', 'p1'))
    const after = workspaceReducer(ws, { ...open('a', 'p1'), background: true })
    expect(after).toBe(ws)
  })
})

describe('pendingTabReader', () => {
  it('claims each pending open and opens only what it won', async () => {
    const claimed = new Set<string>(['taken-elsewhere'])
    const src = {
      list: vi.fn(async () => ({ pending: [pending('a'), pending('taken-elsewhere'), pending('has-tab')] })),
      claim: vi.fn(async (id: string) => { const won = !claimed.has(id); claimed.add(id); return { claimed: won } }),
    }
    const opened: string[] = []
    const r = pendingTabReader(src, (p) => opened.push(p.session_id), (id) => id === 'has-tab')
    await r.read()
    expect(opened).toEqual(['a'])
    // The one with a tab here was claimed all the same, so no other window opens it.
    expect(src.claim.mock.calls.map((c) => c[0])).toEqual(['a', 'taken-elsewhere', 'has-tab'])
    // A second read finds them claimed: nothing opens twice.
    await r.read()
    expect(opened).toEqual(['a'])
  })

  it('lets an older daemon or a refusal go quietly', async () => {
    const opened: string[] = []
    const r = pendingTabReader({ list: async () => { throw new Error('404') }, claim: async () => ({ claimed: true }) }, (p) => opened.push(p.session_id), () => false)
    await expect(r.read()).resolves.toBeUndefined()
    expect(opened).toEqual([])
  })

  it('reads once more when asked during a read', async () => {
    let release!: () => void
    const gate = new Promise<void>((res) => { release = res })
    const lists = [[pending('a')], [pending('b')]]
    const src = {
      list: vi.fn(async () => { await gate; return { pending: lists.shift() ?? [] } }),
      claim: async () => ({ claimed: true }),
    }
    const opened: string[] = []
    const r = pendingTabReader(src, (p) => opened.push(p.session_id), () => false)
    const first = r.read()
    void r.read()
    release()
    await first
    expect(src.list).toHaveBeenCalledTimes(2)
    expect(opened).toEqual(['a', 'b'])
  })
})

describe('usePendingTabOpens', () => {
  it('reads at start and on a tab_open frame, and acknowledges what it opens', async () => {
    let queue = [pending('s1')]
    vi.spyOn(api, 'pendingTabs').mockImplementation(async () => ({ pending: queue }))
    const claim = vi.spyOn(api, 'claimPendingTab').mockImplementation(async (id: string) => {
      const won = queue.some((p) => p.session_id === id)
      queue = queue.filter((p) => p.session_id !== id)
      return { claimed: won }
    })
    const opened: string[] = []
    renderHook(() => usePendingTabOpens((p) => opened.push(p.session_id), () => false))
    await waitFor(() => expect(opened).toEqual(['s1']))
    expect(claim).toHaveBeenCalledWith('s1')
    queue = [pending('s2')]
    act(() => { live.handle({ type: 'tab_open', seq: Number.MAX_SAFE_INTEGER - 10, data: pending('s2') }) })
    await waitFor(() => expect(opened).toEqual(['s1', 's2']))
  })

  it('asks nothing when switched off (a paired device)', () => {
    const list = vi.spyOn(api, 'pendingTabs').mockResolvedValue({ pending: [] })
    renderHook(() => usePendingTabOpens(() => {}, () => false, false))
    expect(list).not.toHaveBeenCalled()
  })
})
