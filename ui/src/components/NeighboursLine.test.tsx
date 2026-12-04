import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { NeighboursView, SessionSummary } from '@/lib/api'

const m = vi.hoisted(() => ({
  neighbours: vi.fn(async (): Promise<NeighboursView> => ({ on: true, session_id: 'a', checkout: '/r/shop', neighbours: [], messages: [], notes: [] })),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, neighbours: m.neighbours } }
})

import { NeighboursLine } from './NeighboursLine'
import { NeighbourLine } from './ChatView'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { clearShared } from '@/lib/refresh'

const me = { session_id: 'a', cwd: '/r/shop', repo_root: '/r/shop', status: 'active', owned: false, agent: 'claude' } as SessionSummary
const other = { ...me, session_id: 'b' } as SessionSummary
const nb = (id: string, name: string, sub: string) => ({
  session_id: id, name, agent: 'claude', agent_label: 'Claude Code', subscription_label: sub, status: 'active',
  files: ['api/checkout.go'], started_by_caprock: id === 'b', receives: 'hooks' as const, doing: 'make checkout faster',
})

beforeEach(() => {
  clearShared()
  m.neighbours.mockClear()
})

describe('NeighboursLine', () => {
  beforeEach(() => localStorage.clear())

  it('names each other session, its sign-in only in the tooltip, and a click opens its tab', async () => {
    m.neighbours.mockResolvedValueOnce({ on: true, session_id: 'a', checkout: '/r/shop', neighbours: [nb('b', 'Fix login', 'Zen'), nb('c', 'Router', 'own sign-in')], messages: [], notes: [] })
    const open = vi.fn()
    const { container } = render(<PipelineHostContext.Provider value={{ sessions: [me, other], onOpenSession: open }}><NeighboursLine s={me} /></PipelineHostContext.Provider>)
    await screen.findByText('Sessions here:')
    const line = container.querySelector('[data-neighbours]')!
    expect(line).toHaveAttribute('data-neighbours', '2')
    expect(line.querySelector('p')).toHaveTextContent('Sessions here: Fix login, Router')
    expect(screen.getByRole('button', { name: 'Fix login' })).toHaveAttribute('title', expect.stringContaining('Claude Code on Zen'))
    fireEvent.click(screen.getByRole('button', { name: 'Fix login' }))
    expect(open).toHaveBeenCalledWith('b')
    expect(screen.getByRole('button', { name: 'Fix login' })).toHaveAttribute('title', expect.stringContaining('Working on: make checkout faster'))
  })

  it('asks nothing when no other live session shares the folder, and draws nothing when the daemon names none', async () => {
    const { container, rerender } = render(<PipelineHostContext.Provider value={{ sessions: [me] }}><NeighboursLine s={me} /></PipelineHostContext.Provider>)
    expect(m.neighbours).not.toHaveBeenCalled()
    expect(container).toBeEmptyDOMElement()
    rerender(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursLine s={me} /></PipelineHostContext.Provider>)
    await waitFor(() => expect(m.neighbours).toHaveBeenCalledWith('a'))
    expect(container).toBeEmptyDOMElement()
  })

  it('closes with its ×, and comes back when another session joins', async () => {
    m.neighbours.mockResolvedValue({ on: true, session_id: 'a', checkout: '/r/shop', neighbours: [nb('b', 'Fix login', 'Zen')], messages: [], notes: [] })
    const { container, unmount } = render(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursLine s={me} /></PipelineHostContext.Provider>)
    fireEvent.click(await screen.findByRole('button', { name: /Hide sessions here/ }))
    expect(container).toBeEmptyDOMElement()
    unmount()
    clearShared()
    // Still closed on the next mount with the same neighbours.
    const again = render(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursLine s={me} /></PipelineHostContext.Provider>)
    await waitFor(() => expect(m.neighbours).toHaveBeenCalledTimes(2))
    expect(again.container).toBeEmptyDOMElement()
    again.unmount()
    clearShared()
    // A new neighbour brings it back.
    m.neighbours.mockResolvedValue({ on: true, session_id: 'a', checkout: '/r/shop', neighbours: [nb('b', 'Fix login', 'Zen'), nb('c', 'Router', 'Zen')], messages: [], notes: [] })
    render(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursLine s={me} /></PipelineHostContext.Provider>)
    expect(await screen.findByText('Sessions here:')).toBeInTheDocument()
    m.neighbours.mockReset()
    m.neighbours.mockImplementation(async () => ({ on: true, session_id: 'a', checkout: '/r/shop', neighbours: [], messages: [], notes: [] }))
  })

  it('draws nothing while the switch is off', async () => {
    m.neighbours.mockResolvedValueOnce({ on: false, session_id: 'a', checkout: '', neighbours: [nb('b', 'Fix login', 'Zen')], messages: [], notes: [] })
    const { container } = render(<PipelineHostContext.Provider value={{ sessions: [me, other] }}><NeighboursLine s={me} /></PipelineHostContext.Provider>)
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
