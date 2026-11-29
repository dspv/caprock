import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({
  drop: vi.fn(),
  status: vi.fn(),
  brain: vi.fn(),
  node: vi.fn(),
  settings: vi.fn(),
  backfill: vi.fn(),
  handoff: vi.fn(async (project: string) => ({ project, memories: [], max: 5, budget: 700 })),
  glance: vi.fn((): Promise<unknown> => Promise.resolve({ agents: [], display: {} })),
  backup: vi.fn((): Promise<unknown> => Promise.resolve({ on: false, pending: false, has_key: false, key_where: {}, server: 'caprock.dev', min_gap_hours: 6 })),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: { ...actual.api, dropBrain: m.drop, brainStatus: m.status, brain: m.brain, brainNode: m.node, brainSettings: m.settings, brainBackfill: m.backfill, brainHandoff: m.handoff, glance: m.glance, brainBackup: m.backup },
  }
})

import { ApiError, type BrainAutoStatus, type BrainNode, type BrainStatus } from '@/lib/api'
import { BrainCaptureHost } from './BrainCapture'
import { BrainDropButton } from './BrainDrop'
import { brainBackupLine, brainMode, brainRowMark, builtWhen, openBrainCapture } from '@/lib/brain'
import { BrainScreen } from '@/screens/brain/BrainScreen'
import { BrainAutoSetting } from './BrainAutoSetting'
import { BrainSidebar } from './BrainSidebar'

const node = (over: Partial<BrainNode>): BrainNode => ({
  id: 1, kind: 'decision', title: 'Keep SQLite', summary: '', source: {}, manual: true, pinned: false, created_at: Date.now(), updated_at: Date.now(), ...over,
})
const auto = (over: Partial<BrainAutoStatus> = {}): BrainAutoStatus => ({
  chosen: true, on: true, enabled: true, claude_found: true, model: 'haiku', daily_tokens: 300_000, spent: 12_000, running: false, pending: 2, recent: [], ...over,
})
const status = (over = {}) => ({ memories: 1, manual: 1, projects: [], ...over })

describe('2nd Brain', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
    localStorage.clear()
  })

  it('opens the quick capture from anywhere and drops the line in', async () => {
    m.status.mockResolvedValue(status())
    m.drop.mockResolvedValue({ node: node({}), created: true })
    render(<BrainCaptureHost />)
    expect(screen.queryByRole('dialog')).toBeNull()
    act(() => openBrainCapture('Try a Bloom filter'))
    const field = await screen.findByRole('textbox', { name: /What to keep/ })
    expect((field as HTMLTextAreaElement).value).toBe('Try a Bloom filter')
    fireEvent.click(screen.getByRole('radio', { name: 'Finding' }))
    fireEvent.change(screen.getByPlaceholderText('sqlite, pricing'), { target: { value: 'dedupe, , bloom ' } })
    fireEvent.keyDown(field, { key: 'Enter', metaKey: true })
    await waitFor(() => expect(m.drop).toHaveBeenCalledWith({ text: 'Try a Bloom filter', kind: 'finding', topics: ['dedupe', 'bloom'] }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('has no allowance and no upsell: the capture is the same at any count', async () => {
    m.status.mockResolvedValue(status({ memories: 250, manual: 250 }))
    m.drop.mockResolvedValue({ node: node({}), created: true })
    render(<BrainCaptureHost />)
    act(() => openBrainCapture('the 251st'))
    await screen.findByRole('textbox', { name: /What to keep/ })
    expect(screen.getByText('Kept on this machine.')).toBeTruthy()
    expect(screen.queryByText(/free memories|Premium/)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /Drop it in/ }))
    await waitFor(() => expect(m.drop).toHaveBeenCalled())
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('says a failed drop plainly, with nothing to buy', async () => {
    m.drop.mockRejectedValue(new ApiError(500, '500', { error: 'disk full' }))
    render(<BrainDropButton eventId={7} />)
    fireEvent.click(screen.getByRole('button', { name: 'Drop into 2nd Brain' }))
    await screen.findByText('Could not drop')
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('drops an answer by its event id and says it is kept', async () => {
    m.drop.mockResolvedValue({ node: node({}), created: true })
    render(<BrainDropButton eventId={42} />)
    fireEvent.click(screen.getByRole('button', { name: 'Drop into 2nd Brain' }))
    await screen.findByRole('button', { name: 'In 2nd Brain' })
    expect(m.drop).toHaveBeenCalledWith({ event_id: 42 })
  })

  it('lists memories with their topics and opens one', async () => {
    m.status.mockResolvedValue(status({ projects: [{ project: 'caprock', count: 1 }] }))
    m.brain.mockResolvedValue({
      nodes: [node({ id: 1, source: { project: 'caprock' } }), node({ id: 2, kind: 'topic', title: 'storage' }), node({ id: 3, kind: 'project', title: 'caprock' })],
      edges: [{ from: 1, to: 2, kind: 'part_of', weight: 1 }, { from: 1, to: 3, kind: 'part_of', weight: 1 }],
      total: 1,
    })
    m.node.mockResolvedValue({ node: node({ id: 1, summary: 'WAL is enough for one machine.', source: { session_id: 's1', ts: 5, project: 'caprock' } }), links: [] })
    render(<BrainScreen />)
    // Its name in full, with its mark and the one line on what it is.
    const title = screen.getByRole('heading', { level: 1, name: '2nd Brain' })
    expect(title.querySelector('svg')).not.toBeNull()
    expect(screen.getByText('Remembers what your agents learn and hands it to your next Claude Code session.')).toBeTruthy()
    // The graph is a card; opened, it has a fit button and a legend drawn as the graph is.
    fireEvent.click(await screen.findByRole('button', { name: /Open the graph/ }))
    expect(screen.getByRole('img', { name: /2nd Brain graph: 3 nodes/ })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Fit the graph' })).toBeTruthy()
    expect(document.querySelector('[data-brain-legend]')!.textContent).toMatch(/a memory.*a topic.*a project/)
    // Beside it, what the graph holds, in counts of what was read.
    expect(document.querySelector('[data-brain-figures-graph]')!.textContent).toBe('1memory1topic1project2links')
    fireEvent.click(screen.getByRole('button', { name: 'Close the graph' }))
    const row = await screen.findByRole('button', { name: /Keep SQLite/ })
    expect(row.textContent).toContain('storage')
    // A project is the row's own column, not a topic.
    expect(row.textContent?.match(/caprock/g)?.length).toBe(1)
    fireEvent.click(row)
    await screen.findByText('WAL is enough for one machine.')
    expect(screen.getByRole('link', { name: /the session/ }).getAttribute('href')).toBe('#/session/s1?at=5')
  })

  it('searches as one types, marks the matched words in the list and says when close matches are in', async () => {
    m.status.mockResolvedValue(status())
    m.brain.mockImplementation(async (f: { q?: string }) => f.q
      ? {
          nodes: [
            node({ id: 1, title: 'Move the office to Αθήνα', rank: 40 }),
            node({ id: 2, title: 'Athens trip, the relase notes', rank: 15, close: true }),
          ],
          edges: [],
          total: 2,
          terms: ['αθηνα', 'release', 'relase'],
          close: true,
        }
      : { nodes: [node({ id: 1, title: 'Move the office to Αθήνα' })], edges: [], total: 1 })
    render(<BrainScreen />)
    // The search shows once the status says there is something to search.
    const box = await screen.findByRole('textbox', { name: 'Search memories' })
    expect(box.getAttribute('placeholder')).toBe('Search titles and summaries — typos are fine')
    fireEvent.change(box, { target: { value: 'ΑΘΗΝΑ release' } })
    await waitFor(() => expect(m.brain).toHaveBeenCalledWith(expect.objectContaining({ q: 'ΑΘΗΝΑ release' })))
    await screen.findByText(/including close matches/)
    expect(screen.getByText(/2 memories match/)).toBeTruthy()
    const marks = [...document.querySelectorAll('[data-brain-row] mark[data-match]')].map((e) => e.textContent)
    expect(marks).toEqual(['Αθήνα', 'relase'])
    // Best first, as the daemon ranked them.
    const rows = [...document.querySelectorAll('[data-brain-row]')].map((e) => e.getAttribute('data-brain-row'))
    expect(rows).toEqual(['1', '2'])
  })

  it('shows its figures and estimates a backfill before starting it', async () => {
    m.status.mockResolvedValue(status({ auto: auto() }))
    m.backfill.mockResolvedValueOnce({ sessions: 12, tokens_estimate: 90_000, days_estimate: 1, daily_tokens: 300_000 })
    m.backfill.mockResolvedValueOnce({ sessions: 12, tokens_estimate: 90_000, days_estimate: 1, daily_tokens: 300_000 })
    render(<BrainAutoSetting />)
    await screen.findByText(/2 sessions waiting to be read/)
    fireEvent.click(screen.getByRole('button', { name: 'Build from my last 30 days' }))
    await screen.findByText(/12 sessions to read/)
    expect(m.backfill).toHaveBeenLastCalledWith(30)
    expect(screen.getByText(/An estimate/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Start' }))
    await waitFor(() => expect(m.backfill).toHaveBeenLastCalledWith(30, true))
    await screen.findByText(/Started/)
  })

  it('Settings reads with the agent you use: Auto names it, only installed ones are offered, a model per agent, reads counted for Cursor', async () => {
    const readers = [
  { id: 'claude', label: 'Claude Code', installed: false, sessions_30d: 0, model: 'haiku', reports_tokens: true, reports_cost: true },
  { id: 'codex', label: 'Codex', installed: true, sessions_30d: 2, model: '', reports_tokens: true, reports_cost: false },
  { id: 'cursor', label: 'Cursor', installed: true, sessions_30d: 40, model: '', reports_tokens: false, reports_cost: false },
  { id: 'gemini', label: 'Gemini CLI', installed: false, sessions_30d: 0, model: '', reports_tokens: true, reports_cost: false },
] as BrainAutoStatus['readers']
    m.status.mockResolvedValue(status({ auto: auto({ claude_found: false, reader: 'cursor', reader_setting: 'auto', reader_found: true, readers, model: '', daily_reads: 40, no_usage_reads: 3, usage_reported: false }) }))
    m.settings.mockResolvedValue(auto())
    render(<BrainAutoSetting />)
    const group = await screen.findByRole('radiogroup', { name: 'Read with' })
    expect(group.textContent).toBe('Read withAuto (Cursor)CodexCursor')
    expect(screen.getByText(/Not installed here: Claude Code, Gemini CLI\./)).toBeTruthy()
    expect(screen.getByText(/Cursor reports no token usage, so its reads are counted instead: up to 40 a day\./)).toBeTruthy()
    expect(document.querySelector('[data-brain-disclosure]')!.textContent).toMatch(/your own cursor-agent, which sends them to Cursor under your login/)
    expect(document.querySelector('[data-brain-reads]')!.textContent).toMatch(/3 of 40/)
    expect(document.querySelector('[data-brain-disclosure]')!.textContent).not.toMatch(/Anthropic/)
    fireEvent.click(screen.getByRole('radio', { name: 'Codex' }))
    await waitFor(() => expect(m.settings).toHaveBeenLastCalledWith({ reader: 'codex' }))
    const model = screen.getByRole('textbox', { name: 'Model for Cursor' })
    fireEvent.change(model, { target: { value: ' sonnet-4 ' } })
    fireEvent.keyDown(model, { key: 'Enter' })
    await waitFor(() => expect(m.settings).toHaveBeenLastCalledWith({ models: { cursor: 'sonnet-4' } }))
  })

  it('says in one sentence what reads need when no agent can read, instead of an old date', async () => {
    const problem = 'No coding agent was found on this computer to read with, so nothing is read: install Claude Code, Codex, Cursor or Gemini CLI and sign in to it.'
    m.status.mockResolvedValue(status({ auto: auto({ claude_found: false, reader: '', reader_found: false, reader_problem: problem, stage: 'no_reader', last_read: Date.now() - 10 * 86_400_000 }) }))
    render(<BrainAutoSetting />)
    await screen.findByText(problem)
    cleanup()
    m.status.mockResolvedValue(status({ memories: 4, auto: auto({ reader: 'codex', reader_found: true, reader_problem: 'Reading with Codex has stopped working (Codex is not signed in): sign in to Codex, or choose another agent under Read with.', stage: 'failing', last_error: 'codex: Not logged in', last_read: Date.now() - 10 * 86_400_000 }) }))
    render(<BrainScreen />)
    await screen.findAllByText(/Reading with Codex has stopped working \(Codex is not signed in\)/)
    expect(screen.queryByText(/last built/)).toBeNull()
  })

  it('Settings lists the folders never read, adds one, removes one, and counts the automation sessions skipped', async () => {
    m.status.mockResolvedValue(status({ auto: auto({ exclude: ['/Users/u/dev/jobs'], automation_24h: 3 }) }))
    m.settings.mockResolvedValue(auto())
    render(<BrainAutoSetting />)
    await screen.findByText('/Users/u/dev/jobs')
    expect(screen.getByText(/3 automation sessions skipped unread/)).toBeTruthy()
    expect(document.querySelector('[data-brain-exclude]')!.textContent).toMatch(/started at the disk root or in your home folder itself, where scheduled jobs run, are never read\./)
    const field = screen.getByRole('textbox', { name: 'Folder to exclude' })
    fireEvent.change(field, { target: { value: ' /Users/u/dev/scout ' } })
    fireEvent.keyDown(field, { key: 'Enter' })
    await waitFor(() => expect(m.settings).toHaveBeenLastCalledWith({ exclude: ['/Users/u/dev/jobs', '/Users/u/dev/scout'] }))
    expect((field as HTMLInputElement).value).toBe('')
    fireEvent.click(screen.getByRole('button', { name: 'Stop excluding /Users/u/dev/jobs' }))
    await waitFor(() => expect(m.settings).toHaveBeenLastCalledWith({ exclude: [] }))
  })

  it('is a banner while empty and off: the agents and the brain, Free, the line, Start building, How it works, no bare zero, nothing sent', async () => {
    m.status.mockResolvedValue(status({ memories: 0, manual: 0, auto: auto({ chosen: false, on: false, enabled: false, pending: 0 }) }))
    m.brain.mockResolvedValue({ nodes: [], edges: [], total: 0 })
    localStorage.setItem('caprock.app.brain-fold', 'open') // unfolded by this viewer
    render(<BrainSidebar onOpen={vi.fn()} />)
    await screen.findByRole('button', { name: 'Start building' })
    expect(document.querySelector('[data-brain-banner="off"]')).not.toBeNull()
    expect(document.querySelector('[data-brain-banner] [data-brain-hero] [data-brain-mark]')).not.toBeNull()
    expect(document.querySelector('[data-brain-banner] [data-brain-free]')!.textContent).toBe('Free')
    expect(screen.getByText('One memory for all your agents')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'How it works' })).toBeTruthy()
    expect(screen.queryByText(/Jarvis/)).toBeNull()
    expect(document.querySelector('[data-brain-count]')).toBeNull()
    expect(m.settings).not.toHaveBeenCalled()
  })

  it('Start building in the sidebar sends nothing and takes you to the screen, where the one-click start is', async () => {
    m.status.mockResolvedValue(status({ memories: 0, manual: 0, auto: auto({ chosen: false, on: false, enabled: false, pending: 0 }) }))
    m.brain.mockResolvedValue({ nodes: [], edges: [], total: 0 })
    const onOpen = vi.fn()
    localStorage.setItem('caprock.app.brain-fold', 'open') // unfolded by this viewer
    render(<BrainSidebar onOpen={onOpen} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Start building' }))
    expect(onOpen).toHaveBeenCalledTimes(1)
    expect(onOpen).toHaveBeenCalledWith('#/brain')
    // No wall of consent in the narrow column, and nothing sent from it.
    expect(document.querySelector('[data-brain-sidebar-consent]')).toBeNull()
    expect(m.settings).not.toHaveBeenCalled()
    expect(m.backfill).not.toHaveBeenCalled()
  })

  // Owner, 2026-10-15: with a long list of sessions the line under the orb
  // was cut off by the footer. The card is capped and the orb gives way.
  it('keeps its status line whole: the card is capped, the graph shrinks, the line does not', async () => {
    m.status.mockResolvedValue(status({ memories: 4, manual: 0, auto: auto({ pending: 0, spent: 1000 }) }))
    m.brain.mockResolvedValue({ nodes: [1, 2, 3, 4].map((id) => node({ id, title: `Memory ${id}` })), edges: [], total: 4 })
    localStorage.setItem('caprock.app.brain-fold', 'open') // unfolded by this viewer
    render(<BrainSidebar onOpen={vi.fn()} working={3} />)
    await waitFor(() => expect(document.querySelector('[data-brain-graph="mini"]')).not.toBeNull())
    const section = document.querySelector('[data-brain-sidebar]')!
    // It gives way before the list, down to a floor that holds the line.
    expect(section).toHaveClass('flex', 'flex-col', 'shrink-[20]', 'min-h-[136px]')
    expect(document.querySelector('[data-brain-block]')).toHaveClass('flex', 'flex-col', 'min-h-0')
    expect(document.querySelector('[data-brain-card]')).toHaveClass('flex', 'flex-col', 'min-h-0')
    expect(document.querySelector('[data-brain-graph="mini"]')).toHaveClass('h-[120px]', 'min-h-[64px]', 'shrink')
    expect(document.querySelector('[data-brain-status]')).toHaveClass('shrink-0')
  })

  // Owner, 2026-10-15, translated: "compact but interactive, not grabbing
  // attention". Folded by default; a saved fold is kept.
  it('starts folded: one quiet row, a still glyph and the mode in words; the chevron unfolds the graph, remembered', async () => {
    const t = Date.now()
    m.status.mockResolvedValue(status({ memories: 4, manual: 0, auto: auto({ pending: 0, spent: 1000 }) }))
    m.brain.mockResolvedValue({
      nodes: [1, 2, 3, 4].map((id) => node({ id, title: `Memory ${id}`, created_at: t - id * 1000 })).concat(node({ id: 9, kind: 'topic', title: 'storage' })),
      edges: [],
      total: 4,
    })
    const { unmount } = render(<BrainSidebar onOpen={vi.fn()} />)
    const row = await waitFor(() => { const r = document.querySelector('[data-brain-row]'); expect(r).not.toBeNull(); return r! })
    expect(localStorage.getItem('caprock.app.brain-fold')).toBeNull()
    expect(document.querySelector('[data-brain-graph="mini"]')).toBeNull()
    // *2nd Brain* and a check, never the mode cut short; the words are its tooltip.
    expect(row.querySelector('[data-brain-mode]')!.textContent).toBe('2nd Brain')
    expect(row.querySelector('[data-brain-row-mark]')).toHaveAttribute('data-brain-row-mark', 'ok')
    expect(row.querySelector('[data-brain-mode]')).toHaveAttribute('title', '2nd Brain · Up to date · 4 memories')
    expect(row.querySelector('.truncate')).toBeNull()
    expect(row.querySelector('[data-brain-mode]')).toHaveClass('text-fg-muted')
    expect(row.querySelector('[data-brain-glyph]')).toHaveAttribute('data-brain-glyph', 'still')
    expect(row.querySelector('.brain-glyph-reading, .brain-live-dot')).toBeNull()
    // It lights up in place: no lift, which read as the block jumping.
    expect(document.querySelector('[data-brain-block]')!.className).not.toMatch(/translate-y/)
    // It opens upward, so the folded chevron points up, the open one down.
    const chev = screen.getByRole('button', { name: 'Unfold 2nd Brain' })
    expect(chev.querySelector('span')).toHaveClass('-rotate-90')
    fireEvent.click(chev)
    expect(screen.getByRole('button', { name: 'Fold 2nd Brain' }).querySelector('span')).toHaveClass('rotate-90')
    expect(localStorage.getItem('caprock.app.brain-fold')).toBe('open')
    await waitFor(() => expect(document.querySelector('[data-brain-graph="mini"]')).not.toBeNull())
    expect(m.brain).toHaveBeenCalledWith({ limit: 30 })
    expect(screen.getByRole('heading', { name: '2nd Brain' })).toBeTruthy()
    const line = document.querySelector('[data-brain-card] [data-brain-mode]')!
    expect(line.textContent).toBe('Up to date')
    expect(line.closest('[data-brain-status-line]')!.textContent).toMatch(/· updated/)
    fireEvent.click(screen.getByRole('button', { name: 'Fold 2nd Brain' }))
    expect(localStorage.getItem('caprock.app.brain-fold')).toBe('closed')
    expect(document.querySelector('[data-brain-graph="mini"]')).toBeNull()
    unmount()
    // A viewer who unfolded it keeps it unfolded.
    localStorage.setItem('caprock.app.brain-fold', 'open')
    render(<BrainSidebar onOpen={vi.fn()} />)
    await waitFor(() => expect(document.querySelector('[data-brain-graph="mini"]')).not.toBeNull())
  })

  // Owner, 2026-11-23: the card's picture is the screen's graph, small, and
  // its mark a brain of dots in the four kinds' colours.
  it('draws the screen’s graph from what it already fetches, and the living brain only before anything is kept', async () => {
    m.status.mockResolvedValue(status({ memories: 2, manual: 0, auto: auto({ pending: 0 }) }))
    m.brain.mockResolvedValue({ nodes: [node({ id: 1 }), node({ id: 2 }), node({ id: 9, kind: 'topic', title: 'storage' })], edges: [{ from: 1, to: 9, kind: 'part_of', weight: 1 }], total: 2 })
    localStorage.setItem('caprock.app.brain-fold', 'open')
    const { unmount } = render(<BrainSidebar onOpen={vi.fn()} />)
    const mini = await waitFor(() => { const g = document.querySelector('[data-brain-graph="mini"]'); expect(g).not.toBeNull(); return g! })
    expect(mini.querySelector('canvas')).toHaveAttribute('aria-label', '2nd Brain graph: the newest 2 memories — Up to date')
    expect(document.querySelector('[data-brain-orb]')).toBeNull()
    // One read, the card's own: no endpoint or poll of its own for the picture.
    expect(m.brain).toHaveBeenCalledTimes(1)
    expect(m.brain).toHaveBeenCalledWith({ limit: 30 })
    // The mark: twelve dots in the four memory kinds' colours, and their links.
    const mark = document.querySelector('[data-brain-glyph] [data-brain-glyph-mark]')!
    expect(mark.querySelectorAll('circle')).toHaveLength(12)
    expect(new Set([...mark.querySelectorAll('circle')].map((c) => c.getAttribute('fill')))).toEqual(new Set(['var(--brain-idea)', 'var(--brain-decision)', 'var(--brain-finding)', 'var(--brain-question)']))
    expect(mark.querySelectorAll('line').length).toBeGreaterThan(0)
    unmount()
    // Nothing kept yet, building: the living brain, as on the screen's card.
    m.status.mockResolvedValue(status({ memories: 0, manual: 0, auto: auto({ pending: 4 }) }))
    m.brain.mockResolvedValue({ nodes: [], edges: [], total: 0 })
    render(<BrainSidebar onOpen={vi.fn()} />)
    await waitFor(() => expect(document.querySelector('[data-brain-orb]')).not.toBeNull())
    expect(document.querySelector('[data-brain-graph="mini"]')).toBeNull()
  })

  it('is one interactive card: a click anywhere or Enter opens the screen; the chevron only folds', async () => {
    m.status.mockResolvedValue(status({ memories: 4, auto: auto({ pending: 0 }) }))
    m.brain.mockResolvedValue({ nodes: [node({ id: 7, title: 'Memory 7' })], edges: [], total: 1 })
    const onOpen = vi.fn()
    localStorage.setItem('caprock.app.brain-fold', 'open') // unfolded by this viewer
    render(<BrainSidebar onOpen={onOpen} />)
    const block = await screen.findByRole('link', { name: /^Open 2nd Brain — Up to date/ })
    expect(block.tabIndex).toBe(0)
    fireEvent.click(screen.getByRole('heading', { name: '2nd Brain' }))
    expect(onOpen).toHaveBeenLastCalledWith('#/brain')
    fireEvent.click(document.querySelector('[data-brain-graph="mini"]')!)
    expect(onOpen).toHaveBeenCalledTimes(2)
    onOpen.mockClear()
    fireEvent.keyDown(block, { key: 'Enter' })
    expect(onOpen).toHaveBeenCalledWith('#/brain')
    onOpen.mockClear()
    fireEvent.click(screen.getByRole('button', { name: 'Fold 2nd Brain' }))
    fireEvent.click(screen.getByRole('button', { name: 'Unfold 2nd Brain' }))
    expect(onOpen).not.toHaveBeenCalled()
  })

  it('shows on the folded row only the agents read in the last 24 hours, each with its count, the one read now lit', async () => {
    m.status.mockResolvedValue(status({
      memories: 8, manual: 0,
      auto: auto({
        running: true,
        agents_24h: [{ agent: 'claude', sessions: 6, last_at: 1 }, { agent: 'codex', sessions: 2, last_at: 1 }],
        reading: { session_id: 's', agent: 'claude', title: 'Mail sign-in recovery', started_at: 1, passages: 3 } as BrainAutoStatus['reading'],
      }),
    }))
    m.brain.mockResolvedValue({ nodes: [], edges: [], total: 0 })
    render(<BrainSidebar onOpen={vi.fn()} />)
    const faces = await waitFor(() => { const f = document.querySelectorAll('[data-brain-face-item]'); expect(f).toHaveLength(2); return [...f] })
    expect(faces.map((f) => f.querySelector('[data-brain-face-count]')?.textContent)).toEqual(['6', '2'])
    expect(faces[0]).toHaveAttribute('title', 'Claude Code: 6 sessions read into 2nd Brain in the last 24 hours · reading “Mail sign-in recovery” now')
    expect(document.querySelector('[data-brain-face="claude"]')).toHaveAttribute('data-lit')
    expect(document.querySelector('[data-brain-face="codex"]')).not.toHaveAttribute('data-lit')
    expect(document.querySelector('[data-brain-face="gemini"]')).toBeNull()
  })

  it('says what it does now while it builds — the session’s project, how far — over a thin bar; folded, the mode keeps the room', async () => {
    m.status.mockResolvedValue(status({
      memories: 8, manual: 0,
      auto: auto({
        pending: 29, reading: { session_id: 's9', title: 'Fix the flaky cache test', project: 'acme-api', started_at: Date.now() },
        backfill_since: Date.now() - 30 * 86_400_000,
        build: { from: Date.now() - 30 * 86_400_000, sessions: 41, read: 11, memories: 8, sources: [] },
      }),
    }))
    m.brain.mockResolvedValue({ nodes: [node({ id: 1 })], edges: [], total: 1 })
    localStorage.setItem('caprock.app.brain-fold', 'open') // unfolded by this viewer
    render(<BrainSidebar onOpen={vi.fn()} />)
    await screen.findByText('Reading acme-api…')
    expect(document.querySelector('[data-brain-status-after]')!.textContent).toBe('12\u00a0of\u00a041')
    expect(document.querySelector('[data-brain-sidebar-live] [role="progressbar"]')!.getAttribute('aria-valuenow')).toBe('27')
    fireEvent.click(screen.getByRole('button', { name: 'Fold 2nd Brain' }))
    // Folded while it reads: what it does, and the glyph is the one thing that moves.
    const row = document.querySelector('[data-brain-row]')!
    expect(row.querySelector('[data-brain-mode]')!.textContent).toBe('2nd Brain12/41')
    expect(row.querySelector('[data-brain-row-mark]')!.textContent).toBe('12/41')
    expect(row.querySelector('[data-brain-mode]')!.getAttribute('title')).toBe('Building · reading session 12 of 41 — Fix the flaky cache test')
    expect(row.querySelector('[data-brain-row-bar]')!.getAttribute('aria-valuenow')).toBe('27')
    expect(row.querySelector('[data-brain-glyph]')).toHaveClass('brain-glyph-reading')
  })

  // Owner, 2026-11-30: "Up to d… · last built 29 Nov …" and "2nd Brain ·
  // Up to d…" — both cut, nothing understandable.
  it('keeps the open card’s line whole: Up to date · built 29 Nov, 23:10, wrapping instead of cut', async () => {
    const now = new Date(2026, 10, 30, 9, 0).getTime()
    const lastRead = new Date(2026, 10, 29, 23, 10).getTime()
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(now)
    try {
      m.status.mockResolvedValue(status({ memories: 4, manual: 0, auto: auto({ pending: 0, last_read: lastRead }) }))
      m.brain.mockResolvedValue({ nodes: [node({ id: 1 })], edges: [], total: 1 })
      localStorage.setItem('caprock.app.brain-fold', 'open')
      render(<BrainSidebar onOpen={vi.fn()} />)
      const line = await waitFor(() => { const l = document.querySelector('[data-brain-status-line]'); expect(l).not.toBeNull(); return l! })
      expect(line.textContent!.replace(/\u00a0/g, ' ')).toBe('Up to date · built 29 Nov, 23:10')
      // It breaks only after "Up to date ·": the when is held together.
      expect(document.querySelector('[data-brain-status-after]')!.textContent).toBe('built\u00a029\u00a0Nov,\u00a023:10')
      expect(document.querySelector('[data-brain-status] .truncate')).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it('says when it built in whole words: today the time, another day the day and the time', () => {
    const now = new Date(2026, 10, 30, 9, 0).getTime()
    expect(builtWhen(new Date(2026, 10, 30, 8, 5).getTime(), now)).toBe('built 08:05')
    expect(builtWhen(new Date(2026, 10, 29, 23, 10).getTime(), now)).toBe('built 29 Nov, 23:10')
    expect(builtWhen(new Date(2025, 11, 31, 7, 0).getTime(), now)).toBe('built 31 Dec 2025, 07:00')
  })

  it('marks the folded row instead of naming the mode: how far, a check, a quiet dot, a warning dot', () => {
    expect(brainRowMark('Reading acme-api', true, 12, 41)).toEqual({ kind: 'progress', text: '12/41' })
    expect(brainRowMark('3 sessions to read', true, 0, 0)).toEqual({ kind: 'busy' })
    expect(brainRowMark('Up to date', false, 0, 0)).toEqual({ kind: 'ok' })
    for (const mode of ['Paused', 'Not started', 'Kept by hand', 'Obsidian']) expect(brainRowMark(mode, false, 0, 0)).toEqual({ kind: 'off' })
    for (const mode of ['Limit reached', 'Codex failing', 'Needs an agent']) expect(brainRowMark(mode, false, 0, 0)).toEqual({ kind: 'warn' })
  })

  it('words the backup line for each state, with no price', () => {
    const now = Date.now()
    const base = { on: false, pending: false }
    expect(brainBackupLine(base, now)).toEqual({ text: 'Back up…', tone: 'quiet' })
    expect(brainBackupLine({ ...base, pending: true }, now).text).toBe('Finish the backup…')
    expect(brainBackupLine({ ...base, on: true }, now)).toEqual({ text: 'Backup on · first copy soon', tone: 'ok' })
    expect(brainBackupLine({ ...base, on: true, last_at: now - 2 * 3_600_000 }, now)).toEqual({ text: 'Backed up 2 h ago', tone: 'ok' })
    expect(brainBackupLine({ ...base, on: true, last_at: now - 1000 }, now).text).toBe('Backed up just now')
    expect(brainBackupLine({ ...base, on: true, last_at: now - 3_600_000, error: 'timeout', error_at: now - 60_000 }, now)).toEqual({ text: 'Backup failed — see Settings', tone: 'warn' })
    expect(brainBackupLine({ ...base, on: true, last_at: now - 60_000, error: 'timeout', error_at: now - 3_600_000 }, now).text).toBe('Backed up 1 m ago')
    // 2nd Brain Cloud: not subscribed, the line is the offer, whatever the switch says.
    const unpaid = { active: false }
    expect(brainBackupLine({ ...base, cloud: unpaid }, now)).toEqual({ text: '2nd Brain Cloud…', tone: 'quiet' })
    expect(brainBackupLine({ ...base, on: true, last_at: now - 60_000, cloud: unpaid }, now).text).toBe('2nd Brain Cloud…')
    expect(brainBackupLine({ ...base, cloud: { active: false, waiting: true } }, now).text).toBe('Waiting for the payment…')
    expect(brainBackupLine({ ...base, on: true, last_at: now - 2 * 3_600_000, cloud: { active: true } }, now).text).toBe('Backed up 2 h ago')
    expect(brainBackupLine({ ...base, cloud: { active: true } }, now).text).toBe('Back up…')
  })

  it('shows the backup on the open card: Back up… while off, Backed up 2 h ago while on, each opening Settings at the backup', async () => {
    m.status.mockResolvedValue(status({ memories: 4, manual: 0, auto: auto({ pending: 0 }) }))
    m.brain.mockResolvedValue({ nodes: [node({ id: 1 })], edges: [], total: 1 })
    localStorage.setItem('caprock.app.brain-fold', 'open')
    const onOpen = vi.fn()
    const { unmount } = render(<BrainSidebar onOpen={onOpen} />)
    const off = await screen.findByRole('button', { name: 'Back up…' })
    expect(document.querySelector('[data-brain-backup-line]')).toHaveAttribute('data-brain-backup-line', 'off')
    expect(document.querySelector('[data-brain-sidebar]')!.textContent).not.toMatch(/\$|price|Premium|subscri/i)
    fireEvent.click(off)
    expect(onOpen).toHaveBeenCalledTimes(1)
    expect(onOpen).toHaveBeenCalledWith('#/settings/brain')
    unmount()
    m.backup.mockResolvedValueOnce({ on: true, pending: false, has_key: true, key_where: {}, server: 'caprock.dev', min_gap_hours: 6, last_at: Date.now() - 2 * 3_600_000 })
    render(<BrainSidebar onOpen={onOpen} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Backed up 2 h ago' }))
    expect(onOpen).toHaveBeenLastCalledWith('#/settings/brain')
    // Folded, there is no backup line, and nothing is read for it.
    cleanup()
    m.backup.mockClear()
    localStorage.setItem('caprock.app.brain-fold', 'closed')
    render(<BrainSidebar onOpen={onOpen} />)
    await waitFor(() => expect(document.querySelector('[data-brain-row]')).not.toBeNull())
    expect(document.querySelector('[data-brain-backup-line]')).toBeNull()
    expect(m.backup).not.toHaveBeenCalled()
  })

  it('names each mode in words: paused, needs Claude Code, sessions to read, linking, limit reached', () => {
    const st = (a: Partial<BrainAutoStatus>, memories = 3) => status({ memories, auto: auto(a) }) as BrainStatus
    expect(brainMode(st({ on: false, chosen: true })).mode).toBe('Paused')
    expect(brainMode({ ...st({ on: false, chosen: false }, 0), notes: 2 })).toEqual({ mode: 'Obsidian', metric: '2 notes', active: false })
    expect(brainMode(st({ on: false, chosen: false }), 0).mode).toBe('Not started')
    expect(brainMode(st({ claude_found: false })).mode).toBe('Needs Claude Code')
    expect(brainMode(st({ claude_found: false, reader_found: false, reader: '' })).mode).toBe('Needs an agent')
    expect(brainMode(st({ reader: 'codex', reader_found: true, stage: 'failing' })).mode).toBe('Codex failing')
    expect(brainMode(st({ pending: 3 })).mode).toBe('3 sessions to read')
    expect(brainMode(st({ pending: 3, spent: 300_000 })).mode).toBe('Limit reached')
    expect(brainMode(st({ reading: { session_id: 's', project: 'web', started_at: 1, phase: 'linking' } })).mode).toBe('Linking web')
    expect(brainMode(st({ pending: 0, spent: 300_000 })).mode).toBe('Limit reached')
    expect(brainMode(st({ pending: 0 }), 2).metric).toBe('3 · +2 today')
  })
})
