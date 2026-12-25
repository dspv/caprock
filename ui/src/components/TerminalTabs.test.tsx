/**
 * The tab strip reorders by pointer events: in the desktop app the shell's
 * native drop handler takes every drag over the window, so an HTML5
 * dragover or drop never reaches the page (.ai/21-app.md § Dropping a file).
 */
import { act, fireEvent, render, screen } from '@testing-library/react'
import { narrowJump, startJump, stopJump } from '@/lib/tabjump'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TabProject, TabStrip, TerminalStack } from './TerminalTabs'
import type { Tab } from '@/lib/tabs'
import type { SessionSummary } from '@/lib/api'
import { setComposerEnabled } from '@/lib/composer'
import { TAB_COLORS } from '@/lib/tabcolors'

// These read the labels in their macOS spelling; lib/appkeys.test.ts covers
// Windows and Linux.
Object.defineProperty(navigator, 'platform', { value: 'MacIntel', configurable: true })

// A pane that counts its renders: xterm is beside the point here.
const panes = vi.hoisted(() => ({ renders: new Map<string, number>(), composer: new Map<string, unknown>(), hint: new Map<string, boolean>() }))
vi.mock('./TerminalPane', () => ({
  TerminalPane: ({ sessionId, composer, shellHint }: { sessionId: string; composer?: unknown; shellHint?: boolean }) => {
    panes.renders.set(sessionId, (panes.renders.get(sessionId) ?? 0) + 1)
    panes.composer.set(sessionId, composer)
    panes.hint.set(sessionId, !!shellHint)
    return null
  },
}))

const tab = (id: string): Tab => ({
  id,
  projectId: 'p',
  root: { type: 'pane', id: `${id}-pane`, target: { kind: 'shell', sessionId: id } },
  focusedPaneId: `${id}-pane`,
  title: id,
})

// An agent's tab with no session listed yet: named by its title. A shell's
// tab is its icon (owner, 2026-12-09), so tests of the full tab use this.
const sessTab = (id: string): Tab => ({ ...tab(id), root: { type: 'pane', id: `${id}-pane`, target: { kind: 'session', sessionId: id } } })

function strip() {
  const onMove = vi.fn()
  const onActivate = vi.fn()
  render(
    <TabStrip
      tabs={[tab('one'), tab('two'), tab('three')]}
      activeTabId="one"
      sessions={new Map()}
      permissions={new Set()}
      inspectorOpen={false}
      sidebarOpen
      onActivate={onActivate}
      onDetach={() => {}}
      onMove={onMove}
      onNewAgent={() => {}}
      onNewShell={() => {}}
      onToggleInspector={() => {}}
    />,
  )
  const tabs = screen.getAllByRole('tab')
  return { onMove, onActivate, tabs }
}

describe('TabStrip', () => {
  /**
   * jsdom lays nothing out: each tab is 100px wide with the strip's 4px gap
   * (tab i spans i*104 .. i*104+100), and the strip is 600×40 at the origin.
   */
  function layout(tabs: HTMLElement[]) {
    const rect = (left: number, top: number, width: number, height: number) =>
      ({ left, top, width, height, right: left + width, bottom: top + height, x: left, y: top, toJSON: () => ({}) }) as DOMRect
    tabs.forEach((t, i) => { t.getBoundingClientRect = () => rect(i * 104, 4, 100, 32) })
    screen.getByRole('tablist').getBoundingClientRect = () => rect(0, 0, 600, 40)
  }

  it('drags a tab under the pointer, the others making room, and drops it in that slot without activating it', () => {
    const { onMove, onActivate, tabs } = strip()
    layout(tabs)
    expect(tabs[0]!.getAttribute('draggable')).toBeNull()
    fireEvent.pointerDown(tabs[0]!, { button: 0, clientX: 10, clientY: 10 })
    fireEvent.pointerMove(window, { clientX: 60, clientY: 12 })
    expect(tabs[0]!.dataset.dragging).toBe('true')
    expect(tabs[0]!.style.transform).toBe('translateX(50px)')
    expect(tabs[0]!.style.zIndex).toBe('10')
    expect(tabs[1]!.style.transform).toBe('')
    // Past the second tab's middle: it slides left into the dragged tab's place.
    fireEvent.pointerMove(window, { clientX: 130, clientY: 12 })
    expect(tabs[0]!.style.transform).toBe('translateX(120px)')
    expect(tabs[1]!.style.transform).toBe('translateX(-104px)')
    expect(tabs[2]!.style.transform).toBe('')
    // Far right: held at the strip's last tab, both others moved over.
    fireEvent.pointerMove(window, { clientX: 590, clientY: 12 })
    expect(tabs[0]!.style.transform).toBe('translateX(208px)')
    expect(tabs[2]!.style.transform).toBe('translateX(-104px)')
    fireEvent.pointerUp(window, { clientX: 300, clientY: 12 })
    fireEvent.click(tabs[0]!)
    expect(onMove).toHaveBeenCalledWith('one', 2)
    expect(onActivate).not.toHaveBeenCalled()
    expect(tabs[0]!.dataset.dragging).toBeUndefined()
    expect(tabs[1]!.style.transform).toBe('')
  })

  it('moves nothing when the tab is released off the strip', () => {
    const { onMove, onActivate, tabs } = strip()
    layout(tabs)
    fireEvent.pointerDown(tabs[0]!, { button: 0, clientX: 10, clientY: 10 })
    fireEvent.pointerMove(window, { clientX: 230, clientY: 12 })
    expect(tabs[1]!.style.transform).toBe('translateX(-104px)')
    // Dragged down off the strip, the slot closes.
    fireEvent.pointerMove(window, { clientX: 230, clientY: 200 })
    expect(tabs[1]!.style.transform).toBe('')
    expect(tabs[0]!.style.transform).toBe('translateX(208px)')
    fireEvent.pointerUp(window, { clientX: 230, clientY: 200 })
    expect(onMove).not.toHaveBeenCalled()
    expect(tabs[0]!.style.transform).toBe('')
    expect(tabs[0]!.dataset.dragging).toBeUndefined()
    fireEvent.click(tabs[0]!)
    expect(onActivate).not.toHaveBeenCalled()
  })

  it('puts the tab back on Escape, and a later release moves nothing', () => {
    const { onMove, tabs } = strip()
    layout(tabs)
    fireEvent.pointerDown(tabs[2]!, { button: 0, clientX: 250, clientY: 10 })
    fireEvent.pointerMove(window, { clientX: 20, clientY: 12 })
    expect(tabs[2]!.style.transform).toBe('translateX(-208px)')
    expect(tabs[0]!.style.transform).toBe('translateX(104px)')
    fireEvent.keyDown(window, { key: 'Escape' })
    expect(tabs[2]!.style.transform).toBe('')
    expect(tabs[0]!.style.transform).toBe('')
    expect(tabs[2]!.dataset.dragging).toBeUndefined()
    fireEvent.pointerMove(window, { clientX: 10, clientY: 12 })
    fireEvent.pointerUp(window, { clientX: 10, clientY: 12 })
    expect(onMove).not.toHaveBeenCalled()
    expect(tabs[2]!.style.transform).toBe('')
  })

  it('keeps a close button a close button', () => {
    const onDetach = vi.fn()
    const onMove = vi.fn()
    render(
      <TabStrip
        tabs={[sessTab('one'), sessTab('two')]}
        activeTabId="one"
        sessions={new Map()}
        permissions={new Set()}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={onDetach}
        onMove={onMove}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const close = screen.getAllByRole('button', { name: /^Close/ })[1]!
    fireEvent.pointerDown(close, { button: 0, clientX: 190, clientY: 10 })
    fireEvent.pointerMove(window, { clientX: 20, clientY: 10 })
    fireEvent.pointerUp(window, { clientX: 20, clientY: 10 })
    fireEvent.click(close)
    expect(onMove).not.toHaveBeenCalled()
    expect(onDetach).toHaveBeenCalledWith('two')
  })

  // Owner, 2026-10-09: tabs were barely noticeable. The one in front is the
  // framed, amber-edged surface; each other is a filled tab of its own.
  it('marks the tab in front apart from the rest, and offers + as a menu', () => {
    const { tabs } = strip()
    expect(tabs[0]).toHaveClass('app-tab-front')
    expect(tabs[1]).toHaveClass('app-tab-back')
    expect(tabs[1]).not.toHaveClass('app-tab-front')
    expect(screen.queryByRole('button', { name: /New (shell|terminal)/ })).toBeNull()
    expect(screen.getByRole('button', { name: 'New' })).toHaveAttribute('aria-haspopup', 'menu')
  })

  it('sets the pinned Dashboard tab apart from the sessions', () => {
    render(
      <TabStrip
        tabs={[tab('one')]}
        activeTabId="one"
        dashboard={{ active: false, label: 'Dashboard', onActivate: () => {}, onClose: () => {} }}
        sessions={new Map()}
        permissions={new Set()}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const dash = screen.getByRole('tab', { name: /Dashboard/ })
    expect(dash).toHaveClass('app-tab-dash')
    expect(dash).not.toHaveClass('app-tab-back')
  })

  it('takes a press that barely moves for a click', () => {
    const { onMove, onActivate, tabs } = strip()
    fireEvent.pointerDown(tabs[1]!, { button: 0, clientX: 10, clientY: 10 })
    fireEvent.pointerMove(window, { clientX: 12, clientY: 11 })
    fireEvent.pointerUp(window, { clientX: 12, clientY: 11 })
    fireEvent.click(tabs[1]!)
    expect(onMove).not.toHaveBeenCalled()
    expect(onActivate).toHaveBeenCalledWith('two')
  })
})

describe('a file tab', () => {
  const fileTab: Tab = {
    id: 'f',
    projectId: '7',
    root: { type: 'pane', id: 'f-pane', target: { kind: 'file', sessionId: 'file:7::docs/app.md', path: 'docs/app.md', worktree: '' } },
    focusedPaneId: 'f-pane',
    title: 'app.md',
  }

  it('is named by the file, with the whole path as its tooltip', () => {
    render(
      <TabStrip
        tabs={[fileTab]}
        activeTabId="f"
        sessions={new Map()}
        permissions={new Set()}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const t = screen.getByRole('tab')
    expect(t.textContent).toContain('app.md')
    // No key: ⌘1–⌘9 are projects, drawn on a tab only when given (digits).
    expect(t.getAttribute('title')).toBe('docs/app.md')
    expect(screen.getByRole('button', { name: 'Close tab app.md' })).toBeInTheDocument()
  })

  // Owner, 2026-10-13 (translated): "I have only four tabs and already
  // can't see the 4th one's title. I don't care which agent it is … the
  // session name is very important."
  it('names a session tab by its session, the project its coloured short name and the agent only in the tooltip', () => {
    const other: Tab = { ...sessTab('solo'), projectId: 'q' }
    render(
      <TabStrip
        tabs={[sessTab('one'), sessTab('two'), other]}
        activeTabId="one"
        sessions={new Map()}
        permissions={new Set()}
        projectName={(id) => (id === 'p' ? 'caprock' : 'caprock-web')}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const [one, , solo] = screen.getAllByRole('tab') as [HTMLElement, HTMLElement, HTMLElement]
    expect(one.querySelector('[data-row-title]')?.textContent).toBe('one')
    expect(solo.querySelector('[data-row-title]')?.textContent).toBe('solo')
    // No dots (owner, 2026-10-14, translated: "the indicators tell me nothing at all").
    expect(one.querySelector('[data-project-dot], [role="img"]')).toBeNull()
    expect(one.querySelector('[data-tab-project]')!.textContent).toBe('caprock')
    // Two projects, two colours of the palette (lib/tabcolors.ts).
    const hueOf = (el: HTMLElement) => (el.querySelector('[data-tab-project]') as HTMLElement).style.getPropertyValue('--tab-project-h')
    expect(hueOf(one)).not.toBe('')
    expect(one.querySelector('[data-tab-project]')!.getAttribute('data-tab-color')).not.toBe(solo.querySelector('[data-tab-project]')!.getAttribute('data-tab-color'))
    expect(hueOf(one)).not.toBe(hueOf(solo))
    expect(one.getAttribute('aria-label')).toBe('one · caprock')
    expect(solo.getAttribute('aria-label')).toBe('solo · caprock-web')
    // No agent mark on the tab; it is named in the tooltip.
    expect(one.querySelector('[aria-label="Shell"], [aria-label="Claude Code"]')).toBeNull()
    expect(one.getAttribute('title')).toBe('one · Claude Code · caprock')
    expect(one.querySelector('[data-tab-subtitle], [data-project-chip]')).toBeNull()
  })

  // Owner, 2026-10-14 (translated): "The indicators tell me nothing at all,
  // literally zero." A tab shows state only when it asks something of you.
  it('marks a tab with a dot only when its session waits on you (amber) or failed (red); working and idle show nothing', () => {
    const agentTab = (id: string): Tab => ({ ...tab(id), root: { type: 'pane', id: `${id}-pane`, target: { kind: 'session', sessionId: id } } })
    const sess = (id: string, health?: string): SessionSummary =>
      ({ session_id: id, owned: true, status: 'active', kind: 'agent', agent: 'claude', title: id, ...(health ? { activity: { phrase: '', at: '', health } } : {}) }) as SessionSummary
    render(
      <TabStrip
        tabs={['asks', 'waits', 'broke', 'works', 'rests'].map(agentTab)}
        activeTabId="works"
        sessions={new Map([['asks', sess('asks')], ['waits', sess('waits', 'waiting-on-you')], ['broke', sess('broke', 'error')], ['works', sess('works', 'working')], ['rests', sess('rests')]])}
        permissions={new Set(['asks'])}
        projectName={() => 'caprock'}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const alertOf = (i: number) => screen.getAllByRole('tab')[i]!.querySelector('[data-tab-alert]')?.getAttribute('data-tab-alert') ?? null
    expect([0, 1, 2, 3, 4].map(alertOf)).toEqual(['waiting', 'waiting', 'error', null, null])
    expect(screen.getAllByRole('tab')[0]!.querySelector('[data-tab-alert]')!.className).toContain('bg-warn')
    expect(screen.getAllByRole('tab')[2]!.querySelector('[data-tab-alert]')!.className).toContain('bg-danger')
    expect(screen.getAllByRole('tab')[1]!.getAttribute('title')).toContain('— waiting on you')
    expect(screen.getAllByRole('tab')[2]!.getAttribute('aria-description')).toBe('failed')
    expect(document.querySelectorAll('[role="tab"] [role="img"]')).toHaveLength(0)
  })

  // Owner, 2026-10-15 (translated): "I don't understand where I am, it's
  // impossible" — waiting tabs wore the front tab's accent bar.
  it('looks selected on the tab in front alone: a waiting or looping tab is a dot, never the bar', () => {
    const agentTab = (id: string): Tab => ({ ...tab(id), root: { type: 'pane', id: `${id}-pane`, target: { kind: 'session', sessionId: id } } })
    const sess = (id: string, health?: string): SessionSummary =>
      ({ session_id: id, owned: true, status: 'active', kind: 'agent', agent: 'claude', title: id, ...(health ? { activity: { phrase: '', at: '', health } } : {}) }) as SessionSummary
    render(
      <TabStrip
        tabs={['front', 'w1', 'w2', 'w3', 'loops'].map(agentTab)}
        activeTabId="front"
        digits={new Map([['front', 1], ['w1', 2], ['w2', 3], ['w3', 4], ['loops', 5]])}
        sessions={new Map([['front', sess('front', 'working')], ['w1', sess('w1', 'waiting-on-you')], ['w2', sess('w2', 'waiting-on-you')], ['w3', sess('w3', 'waiting-on-you')], ['loops', sess('loops', 'looping')]])}
        permissions={new Set()}
        projectName={() => 'caprock'}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const tabs = screen.getAllByRole('tab')
    expect(tabs.map((t) => t.getAttribute('aria-selected'))).toEqual(['true', 'false', 'false', 'false', 'false'])
    expect(tabs.map((t) => t.classList.contains('app-tab-front'))).toEqual([true, false, false, false, false])
    expect(document.querySelectorAll('.app-tab-front')).toHaveLength(1)
    expect(tabs[0]!.className).toContain('font-semibold')
    expect(tabs[0]!.className).toContain('min-w-[232px]')
    expect(tabs[0]!.querySelector('[data-row-title]')!.className).toContain('min-w-[16ch]')
    for (const t of tabs.slice(1)) {
      expect(t.className).toContain('app-tab-back')
      expect(t.className).not.toContain('font-semibold')
    }
    // Waiting is an amber dot before the title; looping a red one. No bar.
    expect(tabs.slice(1, 4).map((t) => t.querySelector('[data-tab-alert]')!.className)).toEqual(Array(3).fill(expect.stringContaining('bg-warn')))
    expect(tabs[4]!.querySelector('[data-tab-alert="looping"]')!.className).toContain('bg-danger')
    expect(tabs[4]!.getAttribute('aria-description')).toBe('looping')
    for (const t of tabs) {
      const dot = t.querySelector('[data-tab-alert]')
      if (dot) expect(dot.className).not.toMatch(/absolute|top-0|h-\[3px\]|bg-accent/)
      if (dot) expect(dot.compareDocumentPosition(t.querySelector('[data-row-title]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    }
  })

  // Owner, 2026-10-14 (translated): "not every tab shows the key combination".
  it('puts the jump key in the ×\'s slot at the right end on every tab: the × on hover, and beside the key in front', () => {
    render(
      <TabStrip
        tabs={[sessTab('one'), sessTab('two')]}
        activeTabId="one"
        digits={new Map([['one', 1], ['two', 2]])}
        sessions={new Map()}
        permissions={new Set()}
        projectName={() => 'caprock'}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
        dashboard={{ active: false, label: 'Dashboard', onActivate: () => {}, onClose: () => {} }}
      />,
    )
    const [one, two] = screen.getAllByRole('tab').filter((t) => t.hasAttribute('data-tab-index')) as [HTMLElement, HTMLElement]
    for (const t of [one, two]) {
      const end = t.querySelector('[data-tab-end]')!
      // The slot is the tab's last child: nothing after it, the title before it.
      expect(t.lastElementChild).toBe(end)
      expect(end.querySelector('[data-tab-key]')!.className).toContain('app-kbd-sm')
    }
    // In front: the key and the × side by side; behind: the key, the × over it on hover.
    expect(one.querySelector('[data-tab-key]')!.className).not.toContain('invisible')
    expect(one.querySelector('[data-tab-key]')!.textContent).toBe('⌘1')
    expect(one.querySelector('[data-tab-end] button')!.className).not.toContain('invisible')
    expect(one.querySelector('[data-tab-end] button')!.className).not.toContain('absolute')
    expect(two.querySelector('[data-tab-end] button')!.className).toContain('absolute')
    expect(two.querySelector('[data-tab-key]')!.className).toContain('group-hover:invisible')
    expect(two.querySelector('[data-tab-end] button')!.className).toContain('invisible group-hover:visible')
    expect(two.getAttribute('title')).toContain('— ⌘2')
    // The Dashboard tab is its icon and its key, drawn as a tab's (owner,
    // 2026-10-14, translated: "I must always see the key combinations next
    // to the tabs"); no × while it is behind.
    const dash = document.querySelector('[data-dashboard-tab]')!
    expect(dash.querySelector('[data-tab-key]')!.textContent).toBe('⌘0')
    expect(dash.querySelector('[data-tab-key]')!.className).toBe('app-kbd-sm')
    expect(dash.getAttribute('title')).toBe('Dashboard — ⌘0; ⌘0 again: Home, at its top')
    expect(screen.getByRole('button', { name: 'Close tab Dashboard' }).className).toContain('hidden')
    // The inspector's button says its key, as Deck does.
    expect(screen.getByRole('button', { name: 'Inspector (⌘I)' }).querySelector('[data-strip-key]')!.textContent).toBe('⌘I')
  })

  it('draws the pinned tab\'s key in front and behind, ⌘, for Settings, and Ctrl+Shift off macOS', () => {
    const strip = (active: boolean, label: string) => render(
      <TabStrip tabs={[]} activeTabId={undefined} sessions={new Map()} permissions={new Set()} inspectorOpen={false} sidebarOpen
        onActivate={() => {}} onDetach={() => {}} onMove={() => {}} onNewAgent={() => {}} onNewShell={() => {}} onToggleInspector={() => {}}
        dashboard={{ active, label, onActivate: () => {}, onClose: () => {} }} />,
    )
    const keyOf = () => document.querySelector('[data-dashboard-tab] [data-tab-key]')?.textContent
    const a = strip(true, 'Dashboard')
    expect(keyOf()).toBe('⌘0')
    a.unmount()
    const b = strip(false, 'Settings')
    expect(keyOf()).toBe('⌘,')
    b.unmount()
    const platform = vi.spyOn(navigator, 'platform', 'get').mockReturnValue('Win32')
    try {
      const c = strip(false, 'Dashboard')
      expect(keyOf()).toBe('Ctrl+Shift+0')
      c.unmount()
      strip(true, 'Settings')
      expect(keyOf()).toBe('Ctrl+Shift+,')
    } finally {
      platform.mockRestore()
    }
  })

  // Owner, 2026-10-15, translated: "as a separate page with its own tab —
  // among the system tabs, next to the dashboard".
  it('pins the Pipeline tab right after the Dashboard tab, before the terminals, folded to its glyph and ⌘P', () => {
    const onActivate = vi.fn()
    const onClose = vi.fn()
    const draw = (active: boolean) => render(
      <TabStrip tabs={[tab('one')]} activeTabId={undefined} sessions={new Map()} permissions={new Set()} inspectorOpen={false} sidebarOpen
        onActivate={() => {}} onDetach={() => {}} onMove={() => {}} onNewAgent={() => {}} onNewShell={() => {}} onToggleInspector={() => {}}
        dashboard={{ active: false, label: 'Dashboard', onActivate: () => {}, onClose: () => {} }}
        pipeline={{ active, onActivate, onClose }} />,
    )
    const a = draw(true)
    const pinned = screen.getAllByRole('tab').map((t) => t.getAttribute('aria-label') ?? t.getAttribute('data-tab-index'))
    expect(pinned).toEqual(['Dashboard', 'Pipeline', 'Shell 1'])
    const p = document.querySelector('[data-pipeline-tab]')!
    expect(p).toHaveAttribute('aria-selected', 'true')
    expect(p.querySelector('[data-tab-key]')!.textContent).toBe('⌘P')
    expect(p.getAttribute('title')).toBe('Pipeline — ⌘P; ⌘P again: back to where you were')
    expect(p.querySelector('svg')).toBeTruthy()
    // Its name is not drawn, only its glyph and key; the × shows while it is in front.
    expect(p.textContent).toBe('⌘P')
    expect(screen.getByRole('button', { name: 'Close tab Pipeline' }).className).toContain('flex')
    fireEvent.click(p)
    expect(onActivate).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: 'Close tab Pipeline' }))
    expect(onClose).toHaveBeenCalledTimes(1)
    expect(onActivate).toHaveBeenCalledTimes(1)
    a.unmount()
    const platform = vi.spyOn(navigator, 'platform', 'get').mockReturnValue('Linux x86_64')
    try {
      draw(false)
      expect(document.querySelector('[data-pipeline-tab] [data-tab-key]')!.textContent).toBe('Ctrl+Shift+P')
      expect(document.querySelector('[data-pipeline-tab]')).toHaveAttribute('aria-keyshortcuts', 'Control+Shift+P')
      // Behind, the × shares the key's slot and shows on hover, so it can
      // be closed without bringing it forward (owner, 2026-10-28).
      expect(screen.getByRole('button', { name: 'Close tab Pipeline' }).className).toContain('group-hover:visible')
      expect(document.querySelector('[data-pipeline-tab]')).toHaveClass('app-tab-sys')
      expect(document.querySelector('[data-pipeline-tab]')).not.toHaveClass('app-tab-dash')
    } finally {
      platform.mockRestore()
    }
  })

  it('shows what the workspace draws for a file, not a terminal', () => {
    const renderFile = vi.fn((_t: Tab, leaf: { target: { path?: string } }, visible: boolean) => <p>{`${leaf.target.path} ${visible ? 'in front' : 'behind'}`}</p>)
    render(<TerminalStack tabs={[fileTab]} visibleTabId="f" renderFile={renderFile} />)
    expect(screen.getByText('docs/app.md in front')).toBeInTheDocument()
    expect(document.querySelector('[data-tab-panel="f"]')!.className).not.toContain('app-slab')
  })
})

describe('TerminalStack', () => {
  it('does not redraw a terminal when only the session list or the callbacks change', () => {
    panes.renders.clear()
    const tabs = [tab('one'), tab('two'), tab('three')]
    const props = (n: number) => ({
      tabs,
      visibleTabId: 'one',
      // What the workspace hands down each time a session's row moves: a new
      // map and new callbacks.
      sessions: new Map<string, SessionSummary>([[`s${n}`, { session_id: `s${n}` } as SessionSummary]]),
      permissions: new Set<string>(),
      onPaneStatus: () => {},
      onPaneExit: () => {},
    })
    const { rerender } = render(<TerminalStack {...props(0)} />)
    for (let i = 1; i <= 5; i++) rerender(<TerminalStack {...props(i)} />)
    expect([...panes.renders.values()]).toEqual([1, 1, 1])
    // Bringing another tab forward redraws the two whose state changed.
    rerender(<TerminalStack {...props(6)} visibleTabId="two" />)
    expect(panes.renders.get('one')).toBe(2)
    expect(panes.renders.get('two')).toBe(2)
    expect(panes.renders.get('three')).toBe(1)
  })
})

describe('TerminalStack composer', () => {
  afterEach(() => setComposerEnabled(false))
  const agentTab = (id: string): Tab => ({ ...tab(id), root: { type: 'pane', id: `${id}-pane`, target: { kind: 'session', sessionId: id } } })
  const session = (id: string, over: Partial<SessionSummary>): SessionSummary =>
    ({ session_id: id, owned: true, status: 'working', kind: 'agent', agent: 'claude', ...over }) as SessionSummary
  const stack = () => (
    <TerminalStack
      tabs={[agentTab('mine'), agentTab('theirs'), tab('sh'), agentTab('gone')]}
      visibleTabId="mine"
      sessions={new Map([
        ['mine', session('mine', {})],
        ['theirs', session('theirs', { owned: false })],
        ['sh', session('sh', { kind: 'shell' })],
        ['gone', session('gone', { status: 'ended' })],
      ])}
      permissions={new Set(['mine'])}
    />
  )

  it('gives no pane a composer while it is off', () => {
    panes.composer.clear()
    render(stack())
    expect([...panes.composer.values()]).toEqual([undefined, undefined, undefined, undefined])
  })

  it('when on, gives one only to a live agent Caprock started (rule 7), never to a shell', () => {
    setComposerEnabled(true)
    panes.composer.clear()
    render(stack())
    expect(panes.composer.get('mine')).toEqual({ agent: 'claude', asking: true })
    expect(panes.composer.get('theirs')).toBeUndefined()
    expect(panes.composer.get('sh')).toBeUndefined()
    expect(panes.composer.get('gone')).toBeUndefined()
  })

  it('offers the new-shell hint to a shell pane only, never to an agent', () => {
    panes.hint.clear()
    render(stack())
    expect(Object.fromEntries(panes.hint)).toEqual({ mine: false, theirs: false, sh: true, gone: false })
  })
})

// Owner, 2026-10-14 (translated): "The repo name on the right doesn't fit — it
// must fit, at least scroll inside on hover … it shouldn't be shortened; give
// it more space. The session name is fine."
describe("a tab's project name", () => {
  afterEach(() => { vi.restoreAllMocks() })

  it('is never capped short: on a tab behind, the title gives way first, and the tooltip names both in full', () => {
    render(
      <TabStrip
        tabs={[sessTab('one'), sessTab('two')]}
        activeTabId="two"
        sessions={new Map()}
        permissions={new Set()}
        projectName={() => 'uncensored-chat-app'}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const [one, two] = screen.getAllByRole('tab') as [HTMLElement, HTMLElement]
    const project = one.querySelector('[data-tab-project]') as HTMLElement
    expect(project.textContent).toBe('uncensored-chat-app')
    // The tab in front keeps 16 characters of its title; its project is
    // what gives way there (2026-10-15: its title read "ca…").
    expect(two.querySelector('[data-row-title]')!.className).toMatch(/min-w-\[16ch\]/)
    // No cap of its own (it was max-w-[9ch]): it shrinks only once the title
    // is down to its few letters.
    expect(project.className).not.toMatch(/max-w/)
    expect(project.className).toMatch(/\bshrink-\[4\]/)
    const title = one.querySelector('[data-row-title]') as HTMLElement
    expect(title.className).toMatch(/min-w-\[4ch\]/)
    expect(title.className).toMatch(/flex-1/)
    expect(one.getAttribute('title')).toContain('one')
    expect(one.getAttribute('title')).toContain('uncensored-chat-app')
  })

  it('scrolls on hover only when its text is wider than its box, by exactly the hidden part', () => {
    vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(150)
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(60)
    const { unmount } = render(<TabProject name="payments-service-gateway" color={TAB_COLORS[2]!} />)
    const cut = document.querySelector('[data-tab-project]') as HTMLElement
    expect(cut.hasAttribute('data-overflow')).toBe(true)
    expect(cut.style.getPropertyValue('--tab-project-shift')).toBe('90px')
    expect(cut.textContent).toBe('payments-service-gateway')
    unmount()

    vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(40)
    render(<TabProject name="atlas" color={TAB_COLORS[2]!} />)
    const whole = document.querySelector('[data-tab-project]') as HTMLElement
    expect(whole.hasAttribute('data-overflow')).toBe(false)
    expect(whole.style.getPropertyValue('--tab-project-shift')).toBe('0px')
  })
})

// ADR-075: a browser tab sits in the strip apart from the agents: a globe, its
// title, no key, no project; and its panel is the page view, not a terminal.
describe('a page tab', () => {
  const pageTab = (id: string, url: string, title: string): Tab => ({
    id,
    projectId: 'p',
    root: { type: 'pane', id: `${id}-pane`, target: { kind: 'page', sessionId: `page:${id}`, url } },
    focusedPaneId: `${id}-pane`,
    title,
  })

  it('reads as a page, never an agent, after a divider', () => {
    const onDetach = vi.fn()
    render(
      <TabStrip
        tabs={[tab('one'), pageTab('w', 'http://localhost:5173/', 'Vite App')]}
        activeTabId="one"
        projectName={() => 'caprock'}
        digits={new Map([['one', 1]])}
        sessions={new Map()}
        permissions={new Set()}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={onDetach}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const page = screen.getByRole('tab', { name: 'Browser · Vite App' })
    expect(page.hasAttribute('data-page-tab')).toBe(true)
    expect(page.className).toContain('app-tab-page-first')
    expect(page.getAttribute('title')).toContain('http://localhost:5173/')
    expect(page.querySelector('[data-tab-key]')).toBeNull()
    expect(page.querySelector('[data-tab-project]')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Close browser tab Vite App' }))
    expect(onDetach).toHaveBeenCalledWith('w')
  })

  it('drags only along its own group: never among the agents', () => {
    const onMove = vi.fn()
    render(
      <TabStrip
        tabs={[tab('one'), tab('two'), pageTab('w', 'https://a.example/', 'A'), pageTab('x', 'https://b.example/', 'B')]}
        activeTabId="one"
        sessions={new Map()}
        permissions={new Set()}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={onMove}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const tabs = screen.getAllByRole('tab')
    const rect = (left: number, width: number) => ({ left, top: 4, width, height: 32, right: left + width, bottom: 36, x: left, y: 4, toJSON: () => ({}) }) as DOMRect
    tabs.forEach((t, i) => { t.getBoundingClientRect = () => rect(i * 104, 100) })
    screen.getByRole('tablist').getBoundingClientRect = () => ({ ...rect(0, 600), top: 0, bottom: 40 }) as DOMRect
    // The first page pulled over the agents stops at the group's edge.
    fireEvent.pointerDown(tabs[2]!, { button: 0, clientX: 220, clientY: 10 })
    fireEvent.pointerMove(window, { clientX: 10, clientY: 12 })
    expect(tabs[2]!.style.transform).toBe('translateX(0px)')
    expect(tabs[1]!.style.transform).toBe('')
    fireEvent.pointerUp(window, { clientX: 10, clientY: 12 })
    expect(onMove).not.toHaveBeenCalled()
    // Past the other page, it takes that page's place.
    fireEvent.pointerDown(tabs[2]!, { button: 0, clientX: 220, clientY: 10 })
    fireEvent.pointerMove(window, { clientX: 330, clientY: 12 })
    expect(tabs[3]!.style.transform).toBe('translateX(-104px)')
    fireEvent.pointerUp(window, { clientX: 330, clientY: 12 })
    expect(onMove).toHaveBeenCalledWith('w', 3)
  })

  it('shows the page view in its panel, never a terminal', () => {
    const renderPage = vi.fn(() => <div data-testid="page" />)
    render(<TerminalStack tabs={[pageTab('w', 'https://example.com/', 'Example')]} visibleTabId="w" renderPage={renderPage} />)
    expect(screen.getByTestId('page')).toBeTruthy()
    expect(renderPage).toHaveBeenCalledWith(expect.objectContaining({ id: 'w' }), expect.objectContaining({ id: 'w-pane' }), true)
    expect(panes.renders.has('page:w')).toBe(false)
  })
})

// The owner-approved mockup, 2026-10-22: the + says what ⌘T does.
describe("the tab strip's + button", () => {
  const plus = () => {
    const r = render(
      <TabStrip tabs={[tab('one')]} activeTabId="one" sessions={new Map()} permissions={new Set()} inspectorOpen={false} sidebarOpen
        onActivate={() => {}} onDetach={() => {}} onMove={() => {}} onNewAgent={() => {}} onNewShell={() => {}} onToggleInspector={() => {}} />,
    )
    const title = screen.getByRole('button', { name: 'New' }).getAttribute('title')
    r.unmount()
    return title
  }

  it('hovers "New terminal" with the key in this platform\'s spelling', () => {
    expect(plus()).toBe('New terminal ⌘T')
    for (const os of ['Win32', 'Linux x86_64']) {
      const platform = vi.spyOn(navigator, 'platform', 'get').mockReturnValue(os)
      try {
        expect(plus()).toBe('New terminal Ctrl+Shift+T')
      } finally {
        platform.mockRestore()
      }
    }
  })
})

// Owner, 2026-12-07: a shell's tab carries >_ before its name; an agent's tab none.
describe("a shell tab's icon", () => {
  it('shows on a shell tab, faint, and never on an agent tab', () => {
    const agentTab: Tab = { ...tab('agent'), root: { type: 'pane', id: 'agent-pane', target: { kind: 'session', sessionId: 'agent' } } }
    // A session pane whose session is a shell (one the shell took over) is a shell too.
    const shellSession: Tab = { ...tab('took'), root: { type: 'pane', id: 'took-pane', target: { kind: 'session', sessionId: 'took' } } }
    render(
      <TabStrip
        tabs={[tab('sh'), agentTab, shellSession]}
        activeTabId="sh"
        sessions={new Map([
          ['agent', { session_id: 'agent', kind: 'agent', agent: 'claude', status: 'idle' } as SessionSummary],
          ['took', { session_id: 'took', kind: 'shell', status: 'idle' } as SessionSummary],
        ])}
        permissions={new Set()}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const [sh, agent, took] = screen.getAllByRole('tab')
    const icon = sh!.querySelector('[data-tab-shell-icon]')
    expect(icon).not.toBeNull()
    expect(icon!.getAttribute('aria-hidden')).toBe('true')
    expect(icon!.querySelector('svg')!.getAttribute('class')).toContain('text-fg-faint')
    expect(agent!.querySelector('[data-tab-shell-icon]')).toBeNull()
    expect(took!.querySelector('[data-tab-shell-icon]')).not.toBeNull()
  })

  // Owner, 2026-12-09: a shell's tab is its icon — no key, no project, and
  // beside the icon only what it holds: its name, else what runs in it.
  it('folds a shell tab to its icon, with the name given it or what runs in it beside', () => {
    const named: Tab = { ...tab('named'), root: { type: 'pane', id: 'named-pane', target: { kind: 'shell', sessionId: 'named', name: 'tunnel' } } }
    render(
      <TabStrip
        tabs={[tab('idle'), tab('ssh'), named, sessTab('agent')]}
        activeTabId="idle"
        digits={new Map([['idle', 1], ['ssh', 2], ['named', 3], ['agent', 4]])}
        sessions={new Map([
          ['ssh', { session_id: 'ssh', kind: 'shell', status: 'active', program: 'ssh' } as SessionSummary],
          ['named', { session_id: 'named', kind: 'shell', status: 'active', program: 'cloudflared' } as SessionSummary],
        ])}
        permissions={new Set()}
        projectName={() => 'caprock'}
        inspectorOpen={false}
        sidebarOpen
        onActivate={() => {}}
        onDetach={() => {}}
        onMove={() => {}}
        onNewAgent={() => {}}
        onNewShell={() => {}}
        onToggleInspector={() => {}}
      />,
    )
    const [idle, ssh, nm, agent] = screen.getAllByRole('tab').filter((t) => t.hasAttribute('data-tab-index')) as HTMLElement[]
    for (const t of [idle!, ssh!, nm!]) {
      expect(t.hasAttribute('data-tab-slim')).toBe(true)
      expect(t.querySelector('[data-tab-key]')).toBeNull()
      expect(t.querySelector('[data-tab-project]')).toBeNull()
      expect(t.className).not.toContain('flex-1')
    }
    expect(idle!.querySelector('[data-row-title]')).toBeNull()
    expect(ssh!.querySelector('[data-row-title]')!.textContent).toBe('ssh')
    expect(nm!.querySelector('[data-row-title]')!.textContent).toBe('tunnel')
    // The rest is in the tooltip: its full name, the project, the key.
    expect(ssh!.getAttribute('title')).toContain('Shell 2 · ssh')
    expect(ssh!.getAttribute('title')).toContain('caprock')
    expect(ssh!.getAttribute('title')).toContain('⌘2')
    // × in front only: behind, one over the icon took the click that should
    // bring the shell forward.
    expect(idle!.querySelector('button')).not.toBeNull()
    expect(ssh!.querySelector('button')).toBeNull()
    expect(agent!.hasAttribute('data-tab-slim')).toBe(false)
    expect(agent!.querySelector('[data-tab-key]')).not.toBeNull()
  })
})

// Owner, 2026-12-16: 10–20 tabs open, ⌘1–9 reach nine of them.
describe('TabStrip past ⌘1–9', () => {
  const twelve = Array.from({ length: 12 }, (_, i) => sessTab(`s${i + 1}`))
  // As AppShell numbers them: 1–8 by place, 9 the last.
  const digits = new Map<string, number>([...twelve.slice(0, 8).map((t, i) => [t.id, i + 1] as const), ['s12', 9]])
  const codes = new Map(twelve.map((t, i) => [t.id, 'asdfghjklewr'[i]!] as const))
  function render12(extra: Partial<Parameters<typeof TabStrip>[0]> = {}) {
    const onActivate = vi.fn()
    const onNextWaiting = vi.fn()
    render(
      <TabStrip tabs={twelve} activeTabId="s1" sessions={new Map()} permissions={new Set()} inspectorOpen={false} sidebarOpen
        onActivate={onActivate} onDetach={() => {}} onMove={() => {}} onNewAgent={() => {}} onNewShell={() => {}} onToggleInspector={() => {}}
        digits={digits} jumpCodes={codes} onNextWaiting={onNextWaiting} {...extra} />,
    )
    return { onActivate, onNextWaiting }
  }
  afterEach(() => stopJump())

  it('lists the tabs with no digit behind +3, what waits first, each with its letter; a click brings one', () => {
    // s10 began waiting before s11: the longest waiting on top.
    const { onActivate } = render12({ waitingSince: new Map([['s11', 200], ['s10', 100]]) })
    const chip = screen.getByRole('button', { name: /^3 more tabs, 2 waiting on you$/ })
    expect(chip.textContent).toContain('+3')
    fireEvent.click(chip)
    const rows = screen.getAllByRole('menuitem')
    expect(rows.map((r) => r.getAttribute('data-overflow-tab'))).toEqual(['s10', 's11', 's9'])
    expect(rows.map((r) => r.querySelector('kbd')?.textContent)).toEqual(['e', 'w', 'l'])
    fireEvent.click(rows[1]!)
    expect(onActivate).toHaveBeenCalledWith('s11')
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('opens the list from the keyboard and moves through it', () => {
    render12()
    const chip = screen.getByRole('button', { name: /^3 more tabs$/ })
    fireEvent.keyDown(chip, { key: 'ArrowDown' })
    const menu = screen.getByRole('menu', { name: 'More tabs' })
    fireEvent.keyDown(menu, { key: 'ArrowDown' })
    expect(screen.getAllByRole('menuitem')[1]!.tabIndex).toBe(0)
    fireEvent.keyDown(menu, { key: 'Escape' })
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('has no chip with nine tabs or fewer', () => {
    render(
      <TabStrip tabs={twelve.slice(0, 9)} activeTabId="s1" sessions={new Map()} permissions={new Set()} inspectorOpen={false} sidebarOpen
        onActivate={() => {}} onDetach={() => {}} onMove={() => {}} onNewAgent={() => {}} onNewShell={() => {}} onToggleInspector={() => {}}
        digits={new Map(twelve.slice(0, 9).map((t, i) => [t.id, i + 1] as const))} onNextWaiting={() => {}} />,
    )
    expect(document.querySelector('[data-tab-overflow]')).toBeNull()
    expect(document.querySelector('[data-waiting-chip]')).toBeNull()
  })

  it('says how many wait, with ⌘J, and a click is Next waiting; nothing at none', () => {
    const { onNextWaiting } = render12({ waitingCount: 2 })
    const w = screen.getByRole('button', { name: /^2 waiting on you — next one \(⌘J\)$/ })
    expect(w.textContent).toContain('2 waiting')
    expect(w.textContent).toContain('⌘J')
    fireEvent.click(w)
    expect(onNextWaiting).toHaveBeenCalledOnce()
  })

  it('draws every tab’s letter only while the letters are shown, and narrows on a typed first letter', () => {
    render12()
    expect(document.querySelectorAll('[data-jump-letter]')).toHaveLength(0)
    act(() => startJump(new Map([...codes, ['s12', 'xa']])))
    expect(document.querySelectorAll('[data-jump-letter]')).toHaveLength(12)
    expect(screen.getAllByRole('tab')[0]!.querySelector('[data-jump-letter]')!.textContent).toBe('A')
    act(() => narrowJump('x'))
    const left = [...document.querySelectorAll('[data-jump-letter]')]
    expect(left.map((e) => e.getAttribute('data-jump-letter'))).toEqual(['xa'])
    act(() => stopJump())
    expect(document.querySelectorAll('[data-jump-letter]')).toHaveLength(0)
  })
})
