/**
 * A colour per subscription on the left (owner, 2026-12-02, translated: "I
 * don't care where which subscription is; what matters is that it is clearly
 * shown on the left and has its own colour"): each session row carries a
 * stripe in its subscription's colour, once there is more than one to tell
 * apart, named in the row's tooltip and to a screen reader.
 */
import { cleanup, render, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Project } from '@/lib/projects'
import type { SessionSummary, Subscription, SubscriptionsResponse } from '@/lib/api'
import { buildSidebar } from '@/lib/sidebar'
import { tabLabels } from '@/lib/tablabels'
import type { Tab } from '@/lib/tabs'
import { Sidebar, type SidebarProps } from './Sidebar'
import { PROJECT_OPEN_KEY } from './ProjectRow'

const h = vi.hoisted(() => ({ subs: undefined as SubscriptionsResponse | undefined, asked: 0 }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: { ...actual.api, subscriptions: async () => { h.asked++; if (!h.subs) throw new Error('no subscriptions'); return h.subs } },
  }
})

Object.defineProperty(navigator, 'platform', { value: 'MacIntel', configurable: true })

const sub = (agent: 'claude' | 'codex', id: string, label: string, over: Partial<Subscription> = {}): Subscription => ({
  id, agent, label, default: id === 'default', dir: `/h/${id}`, signed_in: true, login_command: '',
  windows: [], sessions_7d: 0, cost_7d_usd: 0, running: 0, ...over,
}) as Subscription

const proj: Project = { id: 'alpha', root: '/w/alpha', name: 'alpha', kind: 'folder', last_activity: Date.now(), pinned: true }
const live = (p: Partial<SessionSummary>) => ({
  session_id: 's', cwd: '/w/alpha', project: 'alpha', model: '', started_at: 1, last_event_at: Date.now(), status: 'active',
  git_branch: '', owned: true, activity: { phrase: '', at: '', health: 'working' }, ...p,
}) as SessionSummary

const SESSIONS = [
  live({ session_id: 'own', title: 'On my own', started_at: 1 }),
  live({ session_id: 'zen', title: 'On Zen', subscription: 'zen', started_at: 2 }),
  live({ session_id: 'cx', title: 'On Codex', agent: 'codex', started_at: 3 }),
  live({ session_id: 'gm', title: 'On Gemini', agent: 'gemini', started_at: 4 }),
]

function setup(tabs: Tab[] = [], activeTabId?: string) {
  const open = new Set(tabs.map((t) => (t.root.type === 'pane' ? t.root.target.sessionId : '')))
  const model = buildSidebar({ projects: [proj], sessions: SESSIONS, permissions: new Set(), costs: new Map(), openSessions: open })
  const props: SidebarProps = {
    model, source: 'api', activeProjectId: 'alpha', dashboardActive: false, tabs, activeTabId,
    tabLabels: tabLabels(tabs, new Map(SESSIONS.map((s) => [s.session_id, s])), new Set(), () => undefined),
    onActivateTab: vi.fn(), onCloseTab: vi.fn(), onOpenLive: vi.fn(), onSelectProject: vi.fn(), onNewAgent: vi.fn(),
    onNewShell: vi.fn(), onAddProject: vi.fn(), onDashboard: vi.fn(), onPalette: vi.fn(),
  }
  return render(<Sidebar {...props} />)
}

const stripe = (id: string) => document.querySelector(`[data-live-row="${id}"]`)!.closest('li')!.querySelector<HTMLElement>('[data-sub-stripe]')

beforeEach(() => {
  localStorage.clear()
  localStorage.setItem(PROJECT_OPEN_KEY, JSON.stringify(['alpha']))
})
afterEach(() => { cleanup(); h.subs = undefined; h.asked = 0 })

describe('subscription stripes in the sidebar', () => {
  it('gives each session row its subscription colour with two or more subscriptions', async () => {
    h.subs = { agents: [
      { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Dspv'), sub('claude', 'zen', 'Zen', { created_at: 5 })] },
      { agent: 'codex', label: 'Codex', installed: true, subscriptions: [sub('codex', 'default', 'Own sign-in')] },
    ] }
    setup()
    await waitFor(() => expect(stripe('own')).not.toBeNull())
    expect(stripe('own')!.dataset.subStripe).toBe('Dspv')
    expect(stripe('zen')!.dataset.subStripe).toBe('Zen')
    expect(stripe('cx')!.dataset.subStripe).toBe('Codex')
    // An agent with no subscriptions has no stripe.
    expect(stripe('gm')).toBeNull()
    const colours = ['own', 'zen', 'cx'].map((id) => stripe(id)!.style.background)
    expect(new Set(colours).size).toBe(3)
    // The stripe stays; the status dot beside it went (owner, 2026-12-02): the word says it.
    const row = document.querySelector('[data-live-row="zen"]')!
    expect(row.querySelector('[data-row-dot]')).toBeNull()
    expect(row.querySelector('[data-state="working"]')).not.toBeNull()
    // Named where the colour is not seen.
    expect(row.getAttribute('title')).toContain('on Zen')
    expect(row.textContent).toContain(', on Zen')
    expect(row.getAttribute('data-sub')).toBe('Zen')
  })

  it('draws no stripe with a single subscription', async () => {
    h.subs = { agents: [
      { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Own sign-in')] },
      { agent: 'codex', label: 'Codex', installed: false, subscriptions: [sub('codex', 'default', 'Own sign-in', { signed_in: false })] },
    ] }
    setup()
    await waitFor(() => expect(h.asked).toBeGreaterThan(0))
    await new Promise((r) => setTimeout(r, 20))
    expect(document.querySelectorAll('[data-sub-stripe]')).toHaveLength(0)
    expect(document.querySelector('[data-live-row="own"]')!.getAttribute('data-sub')).toBeNull()
  })

  it('stripes the Open rows too, the tab in front included (its edge gives way to the stripe: data-sub)', async () => {
    h.subs = { agents: [
      { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Dspv'), sub('claude', 'zen', 'Zen')] },
    ] }
    const tab: Tab = { id: 't1', projectId: 'alpha', title: 'On Zen', focusedPaneId: 'p1', root: { type: 'pane', id: 'p1', target: { kind: 'session', sessionId: 'zen' } } }
    setup([tab], 't1')
    await waitFor(() => expect(document.querySelector('[data-open-row="t1"][data-sub="Zen"]')).not.toBeNull())
    const front = document.querySelector('[data-open-row="t1"]')!
    expect(front.classList.contains('app-row-selected')).toBe(true)
    expect(front.closest('li')!.querySelector('[data-sub-stripe="Zen"]')).not.toBeNull()
  })

  it('marks the sidebar while stripes show, so a shell in front wears the ring, not an accent edge read as a colour', async () => {
    h.subs = { agents: [
      { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Dspv'), sub('claude', 'zen', 'Zen')] },
    ] }
    const shell: Tab = { id: 'sh', projectId: 'alpha', title: 'Shell 1', focusedPaneId: 'p1', root: { type: 'pane', id: 'p1', target: { kind: 'shell', sessionId: 'shx' } } }
    setup([shell], 'sh')
    await waitFor(() => expect(document.querySelector('aside[data-sub-stripes]')).not.toBeNull())
    const front = document.querySelector('[data-open-row="sh"]')!
    expect(front.getAttribute('data-sub')).toBeNull()
    expect(front.closest('li')!.querySelector('[data-sub-stripe]')).toBeNull()
  })

  it('leaves the sidebar unmarked with a single subscription', async () => {
    h.subs = { agents: [
      { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Own sign-in')] },
    ] }
    setup()
    await waitFor(() => expect(h.asked).toBeGreaterThan(0))
    await new Promise((r) => setTimeout(r, 20))
    expect(document.querySelector('aside[data-sub-stripes]')).toBeNull()
  })
})
