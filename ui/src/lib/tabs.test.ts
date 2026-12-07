import { describe, expect, it } from 'vitest'
import {
  activeTab,
  EMPTY_WORKSPACE,
  findTabBySession,
  focusedLeaf,
  isPageTab,
  leaves,
  numberedTabs,
  MAX_PANES,
  OUTSIDE_PROJECTS,
  namingLeaf,
  parseWorkspace,
  pipelineInStore,
  RECENT_TABS,
  stepStrip,
  stripStops,
  tabsOf,
  workspaceReducer,
  type StripStop,
  type Workspace,
  type WorkspaceAction,
} from './tabs'
import { OTHER_FOLDERS_ID } from './sidebar'

const open = (sessionId: string, projectId = 'p1'): WorkspaceAction => ({ type: 'open', target: { kind: 'session', sessionId }, projectId, title: sessionId })
const run = (...actions: WorkspaceAction[]): Workspace => actions.reduce(workspaceReducer, EMPTY_WORKSPACE)

describe('workspace tabs', () => {
  // Owner, 2026-10-14: ⌘N is the Nth tab in the order opened; a new tab goes
  // last, a close moves the later ones up, a drag moves one; a restart keeps it.
  it('keeps the strip in the order opened, whatever the project; close and drag alone change it', () => {
    let ws = run(open('a', 'p1'), open('b', 'p1'), open('c', 'p2'), open('d', 'p1'))
    expect(ws.tabs.map((t) => t.title)).toEqual(['a', 'b', 'c', 'd'])
    ws = workspaceReducer(ws, { type: 'activate', tabId: ws.tabs[0]!.id })
    ws = workspaceReducer(ws, open('e', 'p2'))
    expect(ws.tabs.map((t) => t.title)).toEqual(['a', 'b', 'c', 'd', 'e'])
    ws = workspaceReducer(ws, { type: 'close', tabId: ws.tabs[1]!.id })
    expect(ws.tabs.map((t) => t.title)).toEqual(['a', 'c', 'd', 'e'])
    ws = workspaceReducer(ws, { type: 'move', tabId: ws.tabs[3]!.id, toIndex: 0 })
    expect(ws.tabs.map((t) => t.title)).toEqual(['e', 'a', 'c', 'd'])
    expect(parseWorkspace(JSON.stringify(ws)).tabs.map((t) => t.title)).toEqual(['e', 'a', 'c', 'd'])
  })

  // Owner, 2026-11-20: the setup checklist's first shell, on a computer with
  // no project, was stored under no project and could never come to the front.
  it('restores a tab stored under no project under Outside projects', () => {
    expect(OUTSIDE_PROJECTS).toBe(OTHER_FOLDERS_ID)
    const ws = run(open('sh-1', ''))
    const back = parseWorkspace(JSON.stringify(ws))
    expect(back.tabs.map((t) => t.projectId)).toEqual([OTHER_FOLDERS_ID])
    expect(back.activeByProject[OTHER_FOLDERS_ID]).toBe(back.tabs[0]!.id)
    expect(activeTab({ ...back, activeProject: OTHER_FOLDERS_ID })?.title).toBe('sh-1')
  })

  it('shows a project\'s page on a click on its row, keeping its tabs', () => {
    let ws = run(open('a', 'p1'), open('b', 'p2'))
    ws = workspaceReducer(ws, { type: 'project', projectId: 'p1', view: true })
    expect(ws.activeProject).toBe('p1')
    expect(activeTab(ws)).toBeUndefined()
    expect(ws.tabs).toHaveLength(2)
  })

  it('opens a session once: a second open focuses the tab it already has', () => {
    const ws = run(open('a'), open('b'), open('a'))
    expect(ws.tabs).toHaveLength(2)
    expect(activeTab(ws) && leaves(activeTab(ws)!.root)[0]!.target.sessionId).toBe('a')
  })

  it('keeps tabs per project and switches project with the tab', () => {
    const ws = run(open('a', 'p1'), open('b', 'p2'))
    expect(ws.activeProject).toBe('p2')
    expect(tabsOf(ws, 'p1').map((t) => t.title)).toEqual(['a'])
    const back = workspaceReducer(ws, { type: 'activate', tabId: tabsOf(ws, 'p1')[0]!.id })
    expect(back.activeProject).toBe('p1')
  })

  it('keeps every project’s tabs in one strip: picking a project hides nothing', () => {
    // The tester's day: a shell and an agent in one project, then another project.
    let ws = run(
      { type: 'open', target: { kind: 'shell', sessionId: 'sh' }, projectId: 'p1', title: 'shell' },
      open('claude-1', 'p1'),
      { type: 'project', projectId: 'p2' },
    )
    expect(ws.activeProject).toBe('p2')
    expect(activeTab(ws)).toBeUndefined() // p2's empty state…
    expect(ws.tabs.map((t) => t.title)).toEqual(['shell', 'claude-1']) // …with the strip intact
    ws = workspaceReducer(ws, open('claude-2', 'p2'))
    expect(ws.tabs.map((t) => [t.title, t.projectId])).toEqual([['shell', 'p1'], ['claude-1', 'p1'], ['claude-2', 'p2']])
    // Back to p1: its tab last in front, and p2's tab is still in the strip.
    ws = workspaceReducer(ws, { type: 'project', projectId: 'p1' })
    expect(activeTab(ws)!.title).toBe('claude-1')
    expect(ws.tabs).toHaveLength(3)
    // A tab of another project, picked in the strip, brings its project along.
    ws = workspaceReducer(ws, { type: 'activate', tabId: ws.tabs[0]!.id })
    expect(ws.activeProject).toBe('p1')
    expect(activeTab(ws)!.title).toBe('shell')
  })

  it('⌘1–9, cycling and moving work across the whole strip', () => {
    let ws = run(open('a', 'p1'), open('b', 'p2'), open('c', 'p1'))
    ws = workspaceReducer(ws, { type: 'activate-index', index: 1 })
    expect([activeTab(ws)!.title, ws.activeProject]).toEqual(['b', 'p2'])
    ws = workspaceReducer(ws, { type: 'cycle', delta: 1 })
    expect([activeTab(ws)!.title, ws.activeProject]).toEqual(['c', 'p1'])
    ws = workspaceReducer(ws, { type: 'cycle', delta: 1 })
    expect(activeTab(ws)!.title).toBe('a')
    ws = workspaceReducer(ws, { type: 'move', tabId: ws.tabs[2]!.id, toIndex: 0 })
    expect(ws.tabs.map((t) => t.title)).toEqual(['c', 'a', 'b'])
  })

  it('closing the tab in front hands the front to its neighbour in the strip, of whatever project', () => {
    let ws = run(open('a', 'p1'), open('b', 'p2'))
    ws = workspaceReducer(ws, { type: 'close', tabId: activeTab(ws)!.id })
    expect([activeTab(ws)!.title, ws.activeProject]).toEqual(['a', 'p1'])
    expect(ws.activeByProject.p2).toBeUndefined()
    // A remembered tab of a project not in front: the project remembers a sibling.
    ws = run(open('x', 'p2'), open('y', 'p2'), open('a', 'p1'))
    const y = ws.tabs[1]!
    ws = workspaceReducer(ws, { type: 'close', tabId: y.id })
    expect(ws.activeProject).toBe('p1')
    expect(ws.activeByProject.p2).toBe(ws.tabs[0]!.id)
  })

  it('holds a pinned Dashboard tab that survives storage and closes', () => {
    let ws = run(open('a'), { type: 'dashboard', open: true })
    expect(ws.dashboard).toBe(true)
    expect(workspaceReducer(ws, { type: 'dashboard', open: true })).toBe(ws)
    expect(parseWorkspace(JSON.stringify(ws))).toEqual(ws)
    ws = workspaceReducer(ws, { type: 'dashboard', open: false })
    expect(ws.dashboard).toBeUndefined()
    expect(ws.tabs).toHaveLength(1) // the terminals are untouched
  })

  it('holds a pinned Mail tab beside the Dashboard tab, kept and closed on its own', () => {
    let ws = run(open('a'), { type: 'dashboard', open: true }, { type: 'mail', open: true })
    expect(ws.mail).toBe(true)
    expect(workspaceReducer(ws, { type: 'mail', open: true })).toBe(ws)
    expect(parseWorkspace(JSON.stringify(ws))).toEqual(ws)
    ws = workspaceReducer(ws, { type: 'mail', open: false })
    expect(ws.mail).toBeUndefined()
    expect(ws.dashboard).toBe(true)
    expect(ws.tabs).toHaveLength(1)
  })

  it('holds a pinned Pipeline tab beside the Dashboard tab, kept and closed on its own', () => {
    let ws = run(open('a'), { type: 'dashboard', open: true }, { type: 'pipeline', open: true }, { type: 'mail', open: true })
    expect(ws.pipeline).toBe(true)
    expect(workspaceReducer(ws, { type: 'pipeline', open: true })).toBe(ws)
    expect(parseWorkspace(JSON.stringify(ws))).toEqual(ws)
    ws = workspaceReducer(ws, { type: 'pipeline', open: false })
    expect(ws.pipeline).toBeUndefined()
    expect(ws.dashboard).toBe(true)
    expect(ws.mail).toBe(true)
    expect(ws.tabs).toHaveLength(1)
  })

  it('loads a workspace stored by the per-project strips as it was', () => {
    const pane = (id: string, sessionId: string) => ({ type: 'pane', id, target: { kind: 'session', sessionId } })
    const stored = {
      version: 1,
      tabs: [
        { id: 't1', projectId: 'p1', root: pane('q1', 's1'), focusedPaneId: 'q1', title: 'one' },
        { id: 't2', projectId: 'p1', root: pane('q2', 's2'), focusedPaneId: 'q2', title: 'two' },
        { id: 't3', projectId: 'p2', root: pane('q3', 's3'), focusedPaneId: 'q3', title: 'three' },
      ],
      activeByProject: { p1: 't2', p2: 't3' },
      activeProject: 'p2',
    }
    const ws = parseWorkspace(JSON.stringify(stored))
    expect(ws.tabs.map((t) => t.id)).toEqual(['t1', 't2', 't3'])
    expect(activeTab(ws)!.id).toBe('t3')
    expect(ws.dashboard).toBeUndefined()
    expect(activeTab(workspaceReducer(ws, { type: 'project', projectId: 'p1' }))!.id).toBe('t2')
  })

  it("closes every tab of one project, splits included, and leaves the others' alone", () => {
    let ws = run(open('a', 'p1'), open('b', 'p1'), open('c', 'p2'))
    ws = workspaceReducer(ws, { type: 'activate', tabId: tabsOf(ws, 'p1')[0]!.id })
    ws = workspaceReducer(ws, { type: 'split', target: { kind: 'shell', sessionId: 'sh' }, projectId: 'p1', title: 'shell', direction: 'row' })
    const after = workspaceReducer(ws, { type: 'close-project', projectId: 'p1' })
    expect(tabsOf(after, 'p1')).toEqual([])
    expect(after.activeByProject.p1).toBeUndefined()
    expect(tabsOf(after, 'p2').map((t) => t.title)).toEqual(['c'])
    expect(findTabBySession(after, 'sh')).toBeUndefined()
    // Nothing of the project open: the same workspace back, not a copy.
    expect(workspaceReducer(after, { type: 'close-project', projectId: 'p1' })).toBe(after)
  })

  // Owner, 2026-12-07: closing the tab in front goes back to the tab you were on.
  it('closing the tab in front goes back to the tab in front before it, not to its neighbour', () => {
    let ws = run(open('a'), open('b'), open('c'), open('d'))
    const [a, b, c, d] = tabsOf(ws, 'p1')
    ws = workspaceReducer(ws, { type: 'activate', tabId: a!.id })
    ws = workspaceReducer(ws, { type: 'activate', tabId: c!.id })
    ws = workspaceReducer(ws, { type: 'close', tabId: c!.id })
    expect(activeTab(ws)!.id).toBe(a!.id)
    // Then the one before that, skipping tabs already closed.
    ws = workspaceReducer(ws, { type: 'close', tabId: a!.id })
    expect(activeTab(ws)!.id).toBe(d!.id)
    ws = workspaceReducer(ws, { type: 'close', tabId: d!.id })
    expect(activeTab(ws)!.id).toBe(b!.id)
    ws = workspaceReducer(ws, { type: 'close', tabId: b!.id })
    expect(activeTab(ws)).toBeUndefined()
    expect(ws.recent ?? []).toEqual([])
  })

  it('goes back across projects, and the project in front follows', () => {
    let ws = run(open('a', 'p1'), open('b', 'p2'), open('c', 'p1'))
    ws = workspaceReducer(ws, { type: 'activate', tabId: ws.tabs[1]!.id })
    ws = workspaceReducer(ws, { type: 'activate', tabId: ws.tabs[0]!.id })
    ws = workspaceReducer(ws, { type: 'close', tabId: ws.tabs[0]!.id })
    expect([activeTab(ws)!.title, ws.activeProject]).toEqual(['b', 'p2'])
  })

  it('with no tab remembered, closing the tab in front hands the front to its right neighbour, else its left', () => {
    // A workspace stored before the history existed.
    const stored = run(open('a'), open('b'), open('c'))
    const [a, b] = stored.tabs
    let ws: Workspace = { ...stored, activeByProject: { p1: b!.id } }
    delete ws.recent
    ws = workspaceReducer(ws, { type: 'close', tabId: b!.id })
    expect(activeTab(ws)!.title).toBe('c')
    ws = { ...ws }
    delete ws.recent
    ws = workspaceReducer(ws, { type: 'close', tabId: activeTab(ws)!.id })
    expect(activeTab(ws)!.id).toBe(a!.id)
  })

  it('keeps the history short and free of closed tabs', () => {
    let ws = EMPTY_WORKSPACE
    for (let i = 0; i < 30; i++) ws = workspaceReducer(ws, open(`s${i}`))
    expect(ws.recent).toHaveLength(RECENT_TABS)
    expect(ws.recent![0]).toBe(activeTab(ws)!.id)
    ws = workspaceReducer(ws, { type: 'close-project', projectId: 'p1' })
    expect(ws.recent ?? []).toEqual([])
    // An action that changes nothing keeps the same object.
    const one = run(open('a'))
    expect(workspaceReducer(one, { type: 'retitle', sessionId: 'a', title: 'a' })).toBe(one)
  })

  // Owner, 2026-12-07: ⌘T and New agent open beside the tab in front.
  it('opens the user\'s new tab right after the tab in front, never among the pages', () => {
    const titles = (w: Workspace) => w.tabs.map((t) => t.title)
    let ws = run(open('a'), open('b'), open('c'))
    ws = workspaceReducer(ws, { type: 'activate', tabId: ws.tabs[0]!.id })
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'shell', sessionId: 'sh' }, projectId: 'p1', title: 'sh', next: true })
    expect(titles(ws)).toEqual(['a', 'sh', 'b', 'c'])
    expect(activeTab(ws)!.title).toBe('sh')
    // Again: after the new one, now in front.
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'session', sessionId: 'ag' }, projectId: 'p2', title: 'ag', next: true })
    expect(titles(ws)).toEqual(['a', 'sh', 'ag', 'b', 'c'])
    // A tab opened for the user, not by him, still goes last.
    ws = workspaceReducer(ws, open('run'))
    expect(titles(ws)).toEqual(['a', 'sh', 'ag', 'b', 'c', 'run'])
    // A page in front: last before the pages, as without `next`.
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'page', sessionId: 'page:1', url: 'https://example.com' }, projectId: 'p1', title: 'page' })
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'shell', sessionId: 'sh2' }, projectId: 'p1', title: 'sh2', next: true })
    expect(titles(ws)).toEqual(['a', 'sh', 'ag', 'b', 'c', 'run', 'sh2', 'page'])
    // Nothing in front (a project's page): last, too.
    ws = workspaceReducer(ws, { type: 'project', projectId: 'p1', view: true })
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'shell', sessionId: 'sh3' }, projectId: 'p1', title: 'sh3', next: true })
    expect(titles(ws)).toEqual(['a', 'sh', 'ag', 'b', 'c', 'run', 'sh2', 'sh3', 'page'])
  })

  it('restores the history, and loads a stored workspace without one', () => {
    let ws = run(open('a'), open('b'))
    ws = workspaceReducer(ws, { type: 'activate', tabId: ws.tabs[0]!.id })
    const back = parseWorkspace(JSON.stringify(ws))
    expect(back.recent).toEqual(ws.recent)
    const raw = JSON.parse(JSON.stringify(ws)) as Workspace
    delete raw.recent
    const old = parseWorkspace(JSON.stringify(raw))
    expect(old.tabs).toHaveLength(2)
    expect(old.recent).toBeUndefined()
    const bad = parseWorkspace(JSON.stringify({ ...raw, recent: ['gone', 7, ws.tabs[1]!.id, ws.tabs[1]!.id] }))
    expect(bad.recent).toEqual([ws.tabs[1]!.id])
  })

  it('⌘1–8 pick by position and ⌘9 is always the last tab', () => {
    let ws = run(open('a'), open('b'), open('c'))
    ws = workspaceReducer(ws, { type: 'activate-index', index: 0 })
    expect(activeTab(ws)!.title).toBe('a')
    ws = workspaceReducer(ws, { type: 'activate-index', index: 8 })
    expect(activeTab(ws)!.title).toBe('c')
    ws = workspaceReducer(ws, { type: 'activate-index', index: 5 })
    expect(activeTab(ws)!.title).toBe('c') // no 6th tab: nothing changes
  })

  it('cycles and wraps, and reorders within a project', () => {
    let ws = run(open('a'), open('b'), open('c'))
    ws = workspaceReducer(ws, { type: 'cycle', delta: 1 })
    expect(activeTab(ws)!.title).toBe('a')
    ws = workspaceReducer(ws, { type: 'cycle', delta: -1 })
    expect(activeTab(ws)!.title).toBe('c')
    ws = workspaceReducer(ws, { type: 'move', tabId: activeTab(ws)!.id, toIndex: 0 })
    expect(tabsOf(ws, 'p1').map((t) => t.title)).toEqual(['c', 'a', 'b'])
  })

  it('survives a round trip through storage, and drops what does not parse', () => {
    const ws = run(open('a'), open('b', 'p2'))
    expect(parseWorkspace(JSON.stringify(ws))).toEqual(ws)
    expect(parseWorkspace('{not json')).toEqual(EMPTY_WORKSPACE)
    expect(parseWorkspace(JSON.stringify({ version: 2, tabs: [] }))).toEqual(EMPTY_WORKSPACE)
    const broken = { ...ws, tabs: [...ws.tabs, { id: 'x', projectId: 'p1', root: { type: 'pane', id: 'q' }, focusedPaneId: 'q', title: '' }] }
    expect(parseWorkspace(JSON.stringify(broken)).tabs).toHaveLength(2)
  })

  it('holds a split tree, so split panes need no new storage', () => {
    const ws = run(open('a'))
    const tab = ws.tabs[0]!
    const split: Workspace = {
      ...ws,
      tabs: [{ ...tab, root: { type: 'split', id: 's', direction: 'row', sizes: [0.5, 0.5], children: [tab.root, { type: 'pane', id: 'p2', target: { kind: 'shell', sessionId: 'sh' } }] } }],
    }
    const back = parseWorkspace(JSON.stringify(split))
    expect(leaves(back.tabs[0]!.root).map((l) => l.target.sessionId)).toEqual(['a', 'sh'])
    expect(findTabBySession(back, 'sh')?.id).toBe(tab.id)
  })
})

// Owner, 2026-12-01 (translated): "why does Cmd+Option+Arrow switching work
// crookedly? Open terminals don't take part, it only moves between sessions."
// ⌥⌘← ⌥⌘→ walk the strip as it is drawn: every kind of tab, every project.
describe('the strip, step by step', () => {
  const none = { dashboard: false, pipeline: false, mail: false }
  const strip = () => run(
    open('agent-a', 'p1'),
    { type: 'open', target: { kind: 'shell', sessionId: 'shell-1' }, projectId: 'p1', title: 'Shell' },
    open('agent-b', 'p2'),
    { type: 'open', target: { kind: 'shell', sessionId: 'shell-2' }, projectId: 'p2', title: 'Shell' },
    { type: 'open', target: { kind: 'page', sessionId: 'page-1', url: 'http://localhost:5173/' }, projectId: 'p1', title: 'Page' },
  )
  /** Walks `steps` times from `from`, naming each place reached. */
  const walk = (stops: StripStop[], from: StripStop | undefined, delta: 1 | -1, steps: number, name: (s: StripStop) => string) => {
    const seen: string[] = []
    let at = from
    for (let i = 0; i < steps; i++) {
      at = stepStrip(stops, at, delta)
      seen.push(at ? name(at) : '-')
    }
    return seen
  }

  it('visits every tab — agents, shells, pages, both projects — in strip order, round the end', () => {
    const ws = strip()
    const byId = new Map(ws.tabs.map((t) => [t.id, focusedLeaf(t).target.sessionId]))
    const name = (s: StripStop) => ('tab' in s ? byId.get(s.tab)! : s.pinned)
    const stops = stripStops(ws.tabs, none)
    expect(stops.map(name)).toEqual(['agent-a', 'shell-1', 'agent-b', 'shell-2', 'page-1'])
    const first = stops[0]!
    expect(walk(stops, first, 1, 5, name)).toEqual(['shell-1', 'agent-b', 'shell-2', 'page-1', 'agent-a'])
    expect(walk(stops, first, -1, 5, name)).toEqual(['page-1', 'shell-2', 'agent-b', 'shell-1', 'agent-a'])
    // A dragged tab walks from its new place.
    const moved = workspaceReducer(ws, { type: 'move', tabId: ws.tabs[3]!.id, toIndex: 0 })
    expect(stripStops(moved.tabs, none).map(name)).toEqual(['shell-2', 'agent-a', 'shell-1', 'agent-b', 'page-1'])
  })

  it('counts the pinned Dashboard, Pipeline and Mail tabs that are open, at the start, as drawn', () => {
    const ws = strip()
    const byId = new Map(ws.tabs.map((t) => [t.id, focusedLeaf(t).target.sessionId]))
    const name = (s: StripStop) => ('tab' in s ? byId.get(s.tab)! : s.pinned)
    const stops = stripStops(ws.tabs, { dashboard: true, pipeline: false, mail: true })
    expect(stops.map(name)).toEqual(['dashboard', 'mail', 'agent-a', 'shell-1', 'agent-b', 'shell-2', 'page-1'])
    expect(walk(stops, { pinned: 'dashboard' }, 1, 3, name)).toEqual(['mail', 'agent-a', 'shell-1'])
    expect(walk(stops, { pinned: 'dashboard' }, -1, 2, name)).toEqual(['page-1', 'shell-2'])
  })

  it('starts at the first going forward, the last going back, when nothing of the strip is in front', () => {
    const ws = strip()
    const stops = stripStops(ws.tabs, none)
    expect(stepStrip(stops, undefined, 1)).toEqual(stops[0])
    expect(stepStrip(stops, undefined, -1)).toEqual(stops[stops.length - 1])
    // A pinned tab that is no longer open counts as nothing in front.
    expect(stepStrip(stops, { pinned: 'pipeline' }, 1)).toEqual(stops[0])
    expect(stepStrip([], undefined, 1)).toBeUndefined()
  })
})

describe('split panes', () => {
  const split = (sessionId: string, direction: 'row' | 'column' = 'row'): WorkspaceAction => ({ type: 'split', target: { kind: 'shell', sessionId }, direction, projectId: 'p1', title: sessionId })
  const ids = (ws: Workspace) => leaves(activeTab(ws)!.root).map((l) => l.target.sessionId)

  it('puts the new pane beside the focused one and focuses it', () => {
    const ws = run(open('a'), split('b'))
    expect(ws.tabs).toHaveLength(1)
    expect(ids(ws)).toEqual(['a', 'b'])
    expect(focusedLeaf(activeTab(ws)!).target.sessionId).toBe('b')
  })

  it('a same-direction split gains a sibling with equal shares; the other direction nests', () => {
    const row = run(open('a'), split('b'), split('c'))
    const root = activeTab(row)!.root
    expect(root.type === 'split' && root.children.length).toBe(3)
    expect(root.type === 'split' && root.sizes.map((v) => v.toFixed(3))).toEqual(['0.333', '0.333', '0.333'])
    const nested = run(open('a'), split('b'), split('c', 'column'))
    const r = activeTab(nested)!.root
    expect(r.type === 'split' && r.children[1]!.type).toBe('split')
    expect(ids(nested)).toEqual(['a', 'b', 'c'])
  })

  it('stops at MAX_PANES, and a session already open is shown where it is, not twice', () => {
    let ws = run(open('a'))
    for (let i = 1; i < MAX_PANES + 2; i++) ws = workspaceReducer(ws, split(`s${i}`))
    expect(ids(ws)).toHaveLength(MAX_PANES)
    const twice = run(open('a'), open('x'), split('a'))
    expect(leaves(activeTab(twice)!.root).map((l) => l.target.sessionId)).toEqual(['a'])
  })

  it('cycles the focus, and closing a pane collapses the split and focuses the neighbour', () => {
    let ws = run(open('a'), split('b'), split('c'))
    ws = workspaceReducer(ws, { type: 'cycle-pane', delta: 1 })
    expect(focusedLeaf(activeTab(ws)!).target.sessionId).toBe('a')
    const tab = activeTab(ws)!
    const a = leaves(tab.root)[0]!
    ws = workspaceReducer(ws, { type: 'close-pane', tabId: tab.id, paneId: a.id })
    expect(ids(ws)).toEqual(['b', 'c'])
    expect(focusedLeaf(activeTab(ws)!).target.sessionId).toBe('b')
    ws = workspaceReducer(ws, { type: 'drop-session', sessionId: 'c' })
    expect(activeTab(ws)!.root.type).toBe('pane')
    ws = workspaceReducer(ws, { type: 'drop-session', sessionId: 'b' })
    expect(ws.tabs).toHaveLength(0)
  })

  it('resizes only to sane shares', () => {
    const ws = run(open('a'), split('b'))
    const tab = activeTab(ws)!
    const id = tab.root.id
    const ok = workspaceReducer(ws, { type: 'resize', tabId: tab.id, splitId: id, sizes: [0.7, 0.3] })
    expect(activeTab(ok)!.root.type === 'split' && (activeTab(ok)!.root as { sizes: number[] }).sizes).toEqual([0.7, 0.3])
    expect(workspaceReducer(ws, { type: 'resize', tabId: tab.id, splitId: id, sizes: [0.95, 0.05] })).toBe(ws)
    expect(workspaceReducer(ws, { type: 'resize', tabId: tab.id, splitId: id, sizes: [1] })).toBe(ws)
  })

  // What a session's `/exit` leaves behind: the tab stays where it is, with a
  // shell in the dead agent's place, in the split position it held.
  it('replaces a dead session in place, keeping the tab and the split', () => {
    let ws = run(open('a'))
    ws = workspaceReducer(ws, { type: 'replace-session', sessionId: 'a', target: { kind: 'shell', sessionId: 'sh' }, title: 'shell' })
    expect(ids(ws)).toEqual(['sh'])
    expect(activeTab(ws)!.title).toBe('shell')
    expect(ws.tabs).toHaveLength(1)

    ws = run(open('a'), split('b'))
    const before = activeTab(ws)!.id
    ws = workspaceReducer(ws, { type: 'replace-session', sessionId: 'a', target: { kind: 'shell', sessionId: 'sh' }, title: 'shell' })
    expect(ids(ws)).toEqual(['sh', 'b'])
    expect(activeTab(ws)!.id).toBe(before)
  })

  it('a replace for a session nobody shows changes nothing', () => {
    const ws = run(open('a'))
    expect(workspaceReducer(ws, { type: 'replace-session', sessionId: 'gone', target: { kind: 'shell', sessionId: 'sh' }, title: 'shell' })).toBe(ws)
  })

  it('a split tab survives storage', () => {
    const ws = run(open('a'), split('b'))
    expect(parseWorkspace(JSON.stringify(ws))).toEqual(ws)
  })
})

describe('a tab\'s name', () => {
  it('comes from its agent, not from a shell split beside it', () => {
    const ws = run(open('agent'), { type: 'split', target: { kind: 'shell', sessionId: 'sh' }, direction: 'row', projectId: 'p1', title: 'sh' })
    const t = activeTab(ws)!
    expect(focusedLeaf(t).target.sessionId).toBe('sh')
    expect(namingLeaf(t).target.sessionId).toBe('agent')
  })
})

describe('file tabs', () => {
  const file = (path: string, worktree = ''): WorkspaceAction => ({
    type: 'open', target: { kind: 'file', sessionId: `file:p1:${worktree}:${path}`, path, worktree }, projectId: 'p1', title: path.split('/').pop()!,
  })

  it('opens a file once, named by the file', () => {
    const ws = run(file('docs/app.md'), open('a'), file('docs/app.md'))
    expect(ws.tabs).toHaveLength(2)
    const t = activeTab(ws)!
    expect(t.title).toBe('app.md')
    expect(focusedLeaf(t).target).toMatchObject({ kind: 'file', path: 'docs/app.md' })
  })

  it('never splits a file tab: a shell asked beside it gets a tab of its own', () => {
    const ws = run(file('README.md'), { type: 'split', target: { kind: 'shell', sessionId: 'sh' }, direction: 'row', projectId: 'p1', title: 'shell' })
    expect(ws.tabs).toHaveLength(2)
    expect(ws.tabs.every((t) => t.root.type === 'pane')).toBe(true)
  })

  it('is kept across a relaunch, and a file tab without a path is dropped', () => {
    const ws = run(file('README.md', 'feat'))
    expect(parseWorkspace(JSON.stringify(ws)).tabs[0]!.root).toMatchObject({ target: { kind: 'file', path: 'README.md', worktree: 'feat' } })
    const broken = JSON.parse(JSON.stringify(ws)) as Workspace
    delete (broken.tabs[0]!.root as { target: { path?: string } }).target.path
    expect(parseWorkspace(JSON.stringify(broken)).tabs).toHaveLength(0)
  })
})

describe('watched session tabs', () => {
  const watch = (sessionId: string): WorkspaceAction => ({ type: 'open', target: { kind: 'observe', sessionId }, projectId: 'p1', title: sessionId })

  it('opens once, never split, and kept across a relaunch', () => {
    let ws = run(watch('theirs'), open('a'), watch('theirs'))
    expect(ws.tabs).toHaveLength(2)
    expect(focusedLeaf(activeTab(ws)!).target).toEqual({ kind: 'observe', sessionId: 'theirs' })
    ws = workspaceReducer(ws, { type: 'split', target: { kind: 'shell', sessionId: 'sh' }, direction: 'row', projectId: 'p1', title: 'shell' })
    expect(ws.tabs).toHaveLength(3)
    expect(ws.tabs.every((t) => t.root.type === 'pane')).toBe(true)
    expect(parseWorkspace(JSON.stringify(ws))).toEqual(ws)
  })

  it('becomes a session tab in the same place when it is continued under its own id', () => {
    const ws = run(watch('old'), open('a'), { type: 'replace-session', sessionId: 'old', target: { kind: 'session', sessionId: 'old' }, title: 'old' })
    expect(ws.tabs.map((t) => focusedLeaf(t).target)).toEqual([{ kind: 'session', sessionId: 'old' }, { kind: 'session', sessionId: 'a' }])
  })
})

describe('a stored Pipeline tab', () => {
  // The Pipeline is a pinned system tab since 2026-10-15; a workspace stored
  // with one as a pane tab restores it as that tab, not a dead pane.
  it('is not restored as a pane: the pinned Pipeline tab opens at it instead', () => {
    const ws = run(open('a'), open('b'))
    const stored = JSON.parse(JSON.stringify(ws)) as { tabs: unknown[] }
    stored.tabs.splice(1, 0, { id: 'tab-p', projectId: 'p1', root: { type: 'pane', id: 'pane-p', target: { kind: 'prs', sessionId: 'prs:a', of: 'a' } }, focusedPaneId: 'pane-p', title: 'Pipeline · a' })
    const raw = JSON.stringify(stored)
    const back = parseWorkspace(raw)
    expect(back.tabs.map((t) => focusedLeaf(t).target.sessionId)).toEqual(['a', 'b'])
    expect(back.pipeline).toBe(true)
    expect(back.dashboard).toBeUndefined()
    expect(pipelineInStore(raw)).toBe('#/pipeline?of=a')
    expect(pipelineInStore(JSON.stringify(ws))).toBeUndefined()
    expect(pipelineInStore(null)).toBeUndefined()
    expect(pipelineInStore('{')).toBeUndefined()
  })
})

// ADR-075: a browser tab is a tab of its own, after every other tab, never an agent.
describe('page tabs', () => {
  const page = (key: string, url = `https://${key}.example.com/`, of?: string): WorkspaceAction =>
    ({ type: 'open', target: { kind: 'page', sessionId: `page:${key}`, url, ...(of ? { of } : {}) }, projectId: 'p1', title: key })
  const titles = (ws: Workspace) => ws.tabs.map((t) => t.title)

  it('keeps every page after every other tab, however they were opened', () => {
    let ws = run(open('a'), page('x'), open('b'), page('y'), open('c'))
    expect(titles(ws)).toEqual(['a', 'b', 'c', 'x', 'y'])
    expect(activeTab(ws)?.title).toBe('c')
    // A drag keeps each in its own group.
    ws = workspaceReducer(ws, { type: 'move', tabId: ws.tabs[4]!.id, toIndex: 0 })
    expect(titles(ws)).toEqual(['a', 'b', 'c', 'y', 'x'])
    ws = workspaceReducer(ws, { type: 'move', tabId: ws.tabs[0]!.id, toIndex: 9 })
    expect(titles(ws)).toEqual(['b', 'c', 'a', 'y', 'x'])
    // The flat sidebar's order names agents only; the pages stay last.
    ws = workspaceReducer(ws, { type: 'order', ids: [ws.tabs[3]!.id, ws.tabs[2]!.id] })
    expect(titles(ws)).toEqual(['a', 'b', 'c', 'y', 'x'])
  })

  it('takes no digit: ⌘1–⌘9 count the agents, shells and files', () => {
    let ws = run(open('a'), open('b'), page('x'))
    expect(numberedTabs(ws.tabs).map((t) => t.title)).toEqual(['a', 'b'])
    ws = workspaceReducer(ws, { type: 'activate-index', index: 8 })
    expect(activeTab(ws)?.title).toBe('b')
    expect(isPageTab(ws.tabs[2]!)).toBe(true)
  })

  it('opens once per tab, is never split, and follows its page', () => {
    let ws = run(open('a'), page('x', 'http://localhost:5173/', 'a'))
    // A split from a page opens a tab of its own instead.
    ws = workspaceReducer(ws, { type: 'split', target: { kind: 'shell', sessionId: 'sh' }, direction: 'row', projectId: 'p1', title: 'sh' })
    expect(ws.tabs.every((t) => t.root.type === 'pane')).toBe(true)
    const key = 'page:x'
    ws = workspaceReducer(ws, { type: 'page-nav', sessionId: key, url: 'http://localhost:5173/about', title: 'About' })
    const t = findTabBySession(ws, key)!
    expect(t.title).toBe('About')
    expect(focusedLeaf(t).target).toEqual({ kind: 'page', sessionId: key, url: 'http://localhost:5173/about', of: 'a' })
    // Not a web address: kept where it was.
    const same = workspaceReducer(ws, { type: 'page-nav', sessionId: key, url: 'file:///etc/hosts' })
    expect(focusedLeaf(findTabBySession(same, key)!).target.url).toBe('http://localhost:5173/about')
  })

  it('keeps a new tab that has gone nowhere yet, and moves it on to an address', () => {
    let ws = run(open('a'), page('n', ''))
    expect(parseWorkspace(JSON.stringify(ws)).tabs.map((t) => t.title)).toEqual(['a', 'n'])
    ws = workspaceReducer(ws, { type: 'page-nav', sessionId: 'page:n', url: 'https://duckduckgo.com/?q=x' })
    expect(focusedLeaf(findTabBySession(ws, 'page:n')!).target.url).toBe('https://duckduckgo.com/?q=x')
  })

  it('comes back after a restart at the address it was on, and a bad one is dropped', () => {
    const ws = run(open('a'), page('x', 'http://localhost:5173/'))
    const back = parseWorkspace(JSON.stringify(ws))
    expect(back.tabs.map((t) => t.title)).toEqual(['a', 'x'])
    expect(focusedLeaf(back.tabs[1]!).target.url).toBe('http://localhost:5173/')
    const raw = JSON.parse(JSON.stringify(ws)) as Workspace
    ;(raw.tabs[1]!.root as { target: { url: string } }).target.url = 'javascript:alert(1)'
    expect(parseWorkspace(JSON.stringify(raw)).tabs.map((t) => t.title)).toEqual(['a'])
    // A hand-edited store with a page before an agent reads back in order.
    const swapped = { ...ws, tabs: [ws.tabs[1], ws.tabs[0]] }
    expect(parseWorkspace(JSON.stringify(swapped)).tabs.map((t) => t.title)).toEqual(['a', 'x'])
  })

  // Owner, 2026-10-22: a phone preview opens beside the terminal that printed the address.
  describe('a phone preview', () => {
    const preview = (key: string, url = 'http://localhost:5173/'): WorkspaceAction =>
      ({ type: 'split', target: { kind: 'page', sessionId: `page:${key}`, url, preview: true }, direction: 'row', projectId: 'p1', title: key })
    const shell = (id: string): WorkspaceAction => ({ type: 'open', target: { kind: 'shell', sessionId: id }, projectId: 'p1', title: 'Shell 1' })

    it('splits beside the terminal, keeps the tab named after it, and follows its page', () => {
      let ws = run(shell('sh'), preview('v'))
      expect(ws.tabs).toHaveLength(1)
      const t = ws.tabs[0]!
      expect(isPageTab(t)).toBe(false)
      expect(leaves(t.root).map((l) => l.target.kind)).toEqual(['shell', 'page'])
      expect(focusedLeaf(t).target.sessionId).toBe('page:v')
      expect(namingLeaf(t).target.sessionId).toBe('sh')
      ws = workspaceReducer(ws, { type: 'page-nav', sessionId: 'page:v', url: 'http://localhost:5173/about', title: 'About' })
      expect(leaves(ws.tabs[0]!.root)[1]!.target.url).toBe('http://localhost:5173/about')
      expect(ws.tabs[0]!.title).toBe('Shell 1')
      // An agent beside it still names the tab.
      const agent = run(open('a'), preview('w'))
      expect(namingLeaf(agent.tabs[0]!).target.sessionId).toBe('a')
    })

    it('is a tab of its own beside a page, or once the tab holds all the panes it can', () => {
      const besidePage = run(open('a'), { type: 'open', target: { kind: 'page', sessionId: 'page:x', url: 'https://x.example.com/' }, projectId: 'p1', title: 'x' }, preview('v'))
      expect(besidePage.tabs).toHaveLength(3)
      let full = run(open('a'))
      for (let i = 1; i < MAX_PANES; i++) full = workspaceReducer(full, { type: 'split', target: { kind: 'shell', sessionId: `s${i}` }, direction: 'row', projectId: 'p1', title: 's' })
      full = workspaceReducer(full, preview('v'))
      expect(full.tabs).toHaveLength(2)
      expect(isPageTab(full.tabs[1]!)).toBe(true)
    })

    it('only a preview splits: any other page still opens a tab of its own', () => {
      const ws = run(open('a'), { type: 'split', target: { kind: 'page', sessionId: 'page:x', url: 'https://x.example.com/' }, direction: 'row', projectId: 'p1', title: 'x' })
      expect(ws.tabs).toHaveLength(2)
    })

    it('comes back beside its terminal after a restart; a plain page in a split does not', () => {
      const ws = run(shell('sh'), preview('v'))
      const back = parseWorkspace(JSON.stringify(ws))
      expect(back.tabs).toHaveLength(1)
      expect(leaves(back.tabs[0]!.root)[1]!.target).toEqual({ kind: 'page', sessionId: 'page:v', url: 'http://localhost:5173/', preview: true })
      const raw = JSON.parse(JSON.stringify(ws)) as Workspace
      delete (leaves(raw.tabs[0]!.root)[1]!.target as { preview?: boolean }).preview
      expect(parseWorkspace(JSON.stringify(raw)).tabs).toHaveLength(0)
    })
  })
})

// Owner, 2026-11-27: a closed session reopens in one click, in the same place.
describe('a tab reopened where it was', () => {
  const ids = (ws: Workspace) => ws.tabs.map((t) => t.title)
  it('goes back to its index, clamped, and never after the pages', () => {
    let ws = run(open('a'), open('b'), open('c'))
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'session', sessionId: 'x' }, projectId: 'p1', title: 'x', at: 1 })
    expect(ids(ws)).toEqual(['a', 'x', 'b', 'c'])
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'session', sessionId: 'y' }, projectId: 'p1', title: 'y', at: 99 })
    expect(ids(ws)).toEqual(['a', 'x', 'b', 'c', 'y'])
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'page', sessionId: 'page:1', url: 'https://example.com' }, projectId: 'p1', title: 'page' })
    ws = workspaceReducer(ws, { type: 'open', target: { kind: 'session', sessionId: 'z' }, projectId: 'p1', title: 'z', at: 99 })
    expect(ids(ws)).toEqual(['a', 'x', 'b', 'c', 'y', 'z', 'page'])
    expect(activeTab(ws)?.title).toBe('z')
  })
})
