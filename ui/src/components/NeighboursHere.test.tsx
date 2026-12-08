import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { NeighboursView, Overlap, SessionSummary } from '@/lib/api'

const m = vi.hoisted(() => ({
  neighbours: vi.fn(async (): Promise<NeighboursView> => ({ on: true, session_id: 'a', checkout: '/r/shop', neighbours: [], messages: [], notes: [] })),
  overlap: vi.fn(async (): Promise<Overlap> => ({ window_minutes: 30, sessions: {} })),
  subscriptions: vi.fn(async () => ({ agents: [] })),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, neighbours: m.neighbours, overlap: m.overlap, subscriptions: m.subscriptions } }
})

import { NeighboursHere } from './NeighboursHere'
import { NeighbourLine } from './ChatView'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { clearShared } from '@/lib/refresh'

const me = { session_id: 'a', cwd: '/r/shop', repo_root: '/r/shop', status: 'active', owned: false, agent: 'claude' } as SessionSummary
const other = { ...me, session_id: 'b', activity: { health: 'working' } } as SessionSummary
const nb = (id: string, name: string, sub: string, over: Record<string, unknown> = {}) => ({
  session_id: id, name, agent: 'claude', agent_label: 'Claude Code', subscription_label: sub, status: 'active',
  files: ['api/checkout.go'], started_by_caprock: id === 'b', receives: 'hooks' as const, doing: 'make checkout faster', branch: 'fix/retry', ...over,
})
const view = (neighbours: ReturnType<typeof nb>[], on = true): NeighboursView => ({ on, session_id: 'a', checkout: '/r/shop', neighbours, messages: [], notes: [] })

beforeEach(() => {
  clearShared()
  m.neighbours.mockReset()
  m.neighbours.mockImplementation(async () => view([]))
  m.overlap.mockReset()
  m.overlap.mockImplementation(async () => ({ window_minutes: 30, sessions: {} }))
})

describe('NeighboursHere', () => {
  it('is a pill that counts them; its list names each with its state and doing, and a row opens its tab', async () => {
    m.neighbours.mockImplementation(async () => view([nb('b', 'Fix login', 'Zen'), nb('c', 'Router', 'own sign-in', { doing: undefined, branch: 'main' })]))
    const open = vi.fn()
    render(<PipelineHostContext.Provider value={{ sessions: [me, other], onOpenSession: open }}><NeighboursHere s={me} /></PipelineHostContext.Provider>)
    const pill = await screen.findByRole('button', { name: '2 other sessions in this folder' })
    expect(pill).toHaveTextContent('2 here')
    expect(pill).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(pill)
    const menu = await screen.findByRole('menu', { name: 'Sessions in this folder' })
    const rows = menu.querySelectorAll('[data-neighbour]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.querySelector('[data-neighbour-state]')).toHaveTextContent('working')
    expect(rows[0]!.querySelector('[data-neighbour-sub]')).toHaveTextContent('make checkout faster · fix/retry')
    expect(rows[0]).toHaveAttribute('title', expect.stringContaining('Claude Code on Zen'))
    // Not in the app's list: the daemon's status, no time.
    expect(rows[1]!.querySelector('[data-neighbour-state]')).toHaveTextContent('idle')
    expect(rows[1]!.querySelector('[data-neighbour-sub]')).toHaveTextContent(/^main$/)
    fireEvent.click(rows[0]!)
    expect(open).toHaveBeenCalledWith('b')
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('warns on the row of a neighbour that edits this session’s files, instead of its doing', async () => {
    m.neighbours.mockImplementation(async () => view([nb('b', 'Fix login', 'Zen')]))
    m.overlap.mockImplementation(async () => ({ window_minutes: 30, sessions: { a: { checkout: '/r/shop', with: [{ session_id: 'b', name: 'Fix login', started_at: 1, files: ['/r/shop/api/checkout.go', '/r/shop/api/cart.go'] }] } } }))
    render(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursHere s={me} /></PipelineHostContext.Provider>)
    await waitFor(() => expect(document.querySelector('[data-neighbours-warn]')).not.toBeNull())
    fireEvent.click(screen.getByRole('button', { name: /1 other session in this folder/ }))
    const sub = (await screen.findByRole('menu')).querySelector('[data-neighbour-sub]')!
    expect(sub).toHaveAttribute('data-neighbour-sub', 'warn')
    expect(sub).toHaveTextContent('⚠ also edits api/checkout.go +1')
  })

  it('closes on Escape and gives the focus back to the pill', async () => {
    m.neighbours.mockImplementation(async () => view([nb('b', 'Fix login', 'Zen')]))
    render(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursHere s={me} /></PipelineHostContext.Provider>)
    const pill = await screen.findByRole('button', { name: /in this folder/ })
    fireEvent.click(pill)
    const menu = await screen.findByRole('menu')
    fireEvent.keyDown(menu, { key: 'Escape' })
    expect(screen.queryByRole('menu')).toBeNull()
    expect(pill).toHaveFocus()
  })

  it('asks nothing when no other live session shares the folder, and draws nothing when the daemon names none', async () => {
    const { container, rerender } = render(<PipelineHostContext.Provider value={{ sessions: [me] }}><NeighboursHere s={me} /></PipelineHostContext.Provider>)
    expect(m.neighbours).not.toHaveBeenCalled()
    expect(container).toBeEmptyDOMElement()
    rerender(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursHere s={me} /></PipelineHostContext.Provider>)
    await waitFor(() => expect(m.neighbours).toHaveBeenCalledWith('a'))
    expect(container).toBeEmptyDOMElement()
  })

  it('draws nothing while the switch is off', async () => {
    m.neighbours.mockImplementation(async () => view([nb('b', 'Fix login', 'Zen')], false))
    const { container } = render(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursHere s={me} /></PipelineHostContext.Provider>)
    await waitFor(() => expect(m.neighbours).toHaveBeenCalled())
    expect(container).toBeEmptyDOMElement()
  })
})

describe('the chat’s neighbour row', () => {
  it('says from whom, opens to the whole message, and marks a sent one still waiting', () => {
    render(<NeighbourLine m={{ id: -1, kind: 'notice', ts: '2026-12-03T12:00:00Z', text: 'I take api/checkout.go', raw: 'I take api/checkout.go\nand its tests', neighbour: { dir: 'received', name: 'Fix login', waiting: false } }} />)
    const row = screen.getByRole('button', { name: /From Fix login:/ })
    expect(row.closest('[data-neighbour-msg]')).toHaveAttribute('data-neighbour-msg', 'received')
    fireEvent.click(row)
    expect(screen.getByText(/and its tests/)).toBeInTheDocument()
  })

  it('a sent message names the other side and says it waits', () => {
    render(<NeighbourLine m={{ id: -2, kind: 'notice', ts: '2026-12-03T12:00:00Z', text: 'ok', raw: 'ok', neighbour: { dir: 'sent', name: 'Fix login', waiting: true } }} />)
    expect(screen.getByRole('button', { name: /To Fix login: ok/ })).toHaveTextContent('waiting for its next step')
  })

  it('a message with a session in another repository names that repository (issue #1267)', () => {
    render(<NeighbourLine m={{ id: -3, kind: 'notice', ts: '2026-12-03T12:00:00Z', text: 'prices are final', raw: 'prices are final', neighbour: { dir: 'received', name: 'Pricing copy', waiting: false, repo: 'site' } }} />)
    const row = screen.getByRole('button', { name: /From Pricing copy \(site\): prices are final/ })
    expect(row).toHaveAttribute('title', expect.stringContaining('in repository site'))
    expect(row.closest('[data-neighbour-msg]')).toHaveAttribute('data-neighbour-repo', 'site')
  })
})
