/**
 * Runs a script started (owner, 2026-12-12): seven identical `codex exec`
 * rows a translation script started filled *Running, no tab*, and stayed
 * there after they finished. While they run, a project's are one folded row
 * that a click opens; each leaves as it ends; a person's sessions are as they
 * were (lib/scriptRuns.ts).
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Project } from '@/lib/projects'
import type { SessionSummary } from '@/lib/api'
import { buildSidebar } from '@/lib/sidebar'
import { tabLabels } from '@/lib/tablabels'
import { Sidebar, type SidebarProps } from './Sidebar'
import { PROJECT_OPEN_KEY } from './ProjectRow'

Object.defineProperty(navigator, 'platform', { value: 'MacIntel', configurable: true })

const proj = (id: string): Project => ({ id, root: `/w/${id}`, name: id, kind: 'folder', last_activity: Date.now(), pinned: true })
const working = { phrase: '', at: '', health: 'working' } as const
const done = { phrase: '', at: '', health: 'idle' } as const
const session = (p: Partial<SessionSummary>) => ({
  session_id: 's', cwd: '/w/site', project: 'site', model: '', started_at: 1, last_event_at: Date.now(), status: 'active',
  git_branch: '', owned: false, agent: 'codex', title: 'Shorten website meta strings', activity: done, ...p,
}) as SessionSummary
/** Seven runs one script started in site, the first two still working; one person's session beside them. */
const runs = (ended: ReadonlySet<string> = new Set()) => [
  ...Array.from({ length: 7 }, (_, i) => session({
    session_id: `run${i}`, started_at: 10 + i, script_run: !ended.has(`run${i}`),
    status: ended.has(`run${i}`) ? 'ended' : 'active',
    activity: ended.has(`run${i}`) ? { phrase: '', at: '', health: 'ended' } : i < 2 ? working : done,
  })),
  session({ session_id: 'mine', title: 'Fix the footer', agent: 'claude', started_at: 5, activity: working }),
]

function setup(sessions: SessionSummary[], extra: Partial<SidebarProps> = {}) {
  const model = buildSidebar({ projects: [proj('site')], sessions, permissions: new Set(), costs: new Map(), openSessions: new Set() })
  const props: SidebarProps = {
    model,
    source: 'api',
    activeProjectId: 'site',
    dashboardActive: false,
    tabs: [],
    tabLabels: tabLabels([], new Map(sessions.map((s) => [s.session_id, s])), new Set(), () => undefined),
    onActivateTab: vi.fn(),
    onCloseTab: vi.fn(),
    onOpenLive: vi.fn(),
    onSelectProject: vi.fn(),
    onNewAgent: vi.fn(),
    onNewShell: vi.fn(),
    onAddProject: vi.fn(),
    onDashboard: vi.fn(),
    onPalette: vi.fn(),
    ...extra,
  }
  return render(<Sidebar {...props} />)
}

const liveRows = () => [...document.querySelectorAll('[data-live-row]')].map((r) => r.getAttribute('data-live-row'))
const group = () => document.querySelector<HTMLButtonElement>('[data-script-runs]')

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  localStorage.setItem(PROJECT_OPEN_KEY, JSON.stringify(['site']))
})
afterEach(cleanup)

describe('runs a script started, in the Tabs (flat) list', () => {
  it('are one folded row per project, with a spinner while one works; the person’s session stays a row', () => {
    setup(runs(), { grouped: false })
    const g = group()!
    expect(g.textContent).toContain('7 background runs · site')
    expect(g.getAttribute('aria-expanded')).toBe('false')
    expect(g.querySelector('[data-script-runs-working]')!.getAttribute('aria-label')).toBe('2 working')
    expect(liveRows()).toEqual(['mine'])
    // Under Running, no tab, not split off into Background.
    expect(document.querySelector('[data-background-toggle]')).toBeNull()
    expect(screen.getByText('Running, no tab')).toBeTruthy()
  })

  it('opens to the rows on a click and folds again on a second', () => {
    setup(runs(), { grouped: false })
    fireEvent.click(group()!)
    expect(group()!.getAttribute('aria-expanded')).toBe('true')
    expect(liveRows()).toEqual(['mine', 'run0', 'run1', 'run2', 'run3', 'run4', 'run5', 'run6'])
    fireEvent.click(group()!)
    expect(liveRows()).toEqual(['mine'])
  })

  it('drops each run as it ends, and a lone one left is a row of its own', () => {
    setup(runs(new Set(['run0', 'run1', 'run2', 'run3'])), { grouped: false })
    expect(group()!.textContent).toContain('3 background runs · site')
    expect(group()!.querySelector('[data-script-runs-working]')).toBeNull()
    cleanup()
    setup(runs(new Set(['run0', 'run1', 'run2', 'run3', 'run4', 'run5'])), { grouped: false })
    expect(group()).toBeNull()
    expect(liveRows()).toEqual(['mine', 'run6'])
    cleanup()
    setup(runs(new Set(['run0', 'run1', 'run2', 'run3', 'run4', 'run5', 'run6'])), { grouped: false })
    expect(group()).toBeNull()
    expect(liveRows()).toEqual(['mine'])
  })

  it('never folds a run that waits on you', () => {
    const sessions = runs()
    sessions[3] = { ...sessions[3]!, activity: { phrase: '', at: new Date().toISOString(), health: 'waiting-on-you' } }
    setup(sessions, { grouped: false })
    expect(group()!.textContent).toContain('6 background runs · site')
    expect(liveRows()).toEqual(['mine', 'run3'])
  })
})

describe('runs a script started, under a project (Tree)', () => {
  it('are one folded row under the project, without the project’s name', () => {
    setup(runs())
    const g = group()!
    expect(g.textContent).toContain('7 background runs')
    expect(g.textContent).not.toContain('· site')
    expect(liveRows()).toEqual(['mine'])
    fireEvent.click(g)
    expect(liveRows()).toEqual(['mine', 'run0', 'run1', 'run2', 'run3', 'run4', 'run5', 'run6'])
  })

  it('leave a person’s sessions alone: no script_run, no folding', () => {
    setup(runs().map((s) => ({ ...s, script_run: false })))
    expect(group()).toBeNull()
    expect(liveRows()).toHaveLength(8)
  })
})
