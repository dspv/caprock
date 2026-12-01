import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CodexBatch, CodexRunsNow, SessionSummary, SubagentsNow } from '@/lib/api'

const now = Date.now()
const min = 60_000

const h = vi.hoisted(() => ({
  subagents: { working: [], finished: 0 } as SubagentsNow,
  codex: { batches: [] } as CodexRunsNow,
  opened: [] as string[],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      subagents: async () => h.subagents,
      codexRuns: async () => h.codex,
      subagent: async (_id: string, agent: string) => ({
        agent_id: agent, state: 'working', asking: false, started_at: now - min, last_at: now - 1_000, earlier: 0, calls: [],
        stats: { tool_calls: 0, turns: 0, tokens: { in: 0, out: 0, cache_read: 0, cache_write: 0 }, duration_ms: min, by_tool: [] },
      }),
      todos: async () => ({ items: [], updated_at: 0 }),
      recentMainEvents: async () => [],
      permission: async () => ({ permission: null }),
      compaction: async () => ({ session_id: 's1', running: false, queued: false }),
      sessionCalls: async () => [],
      overlap: async () => ({ window_minutes: 30, sessions: {} }),
      summary: async () => { throw new Error('no summary') },
      diff: async () => ({ root: '/w', branch: 'main', stat: '', files: [] }),
    },
  }
})

vi.mock('@/lib/live', async (orig) => {
  const actual = await orig<typeof import('@/lib/live')>()
  return { ...actual, useLive: () => ({ ...actual.useLive(), conn: 'open' }), useLiveConn: () => 'open' }
})

import { Inspector } from './Inspector'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { CODEX_VIEW_KEY, resetCodexViewForTest } from '@/lib/codexBatch'
import { resetNowViewForTest } from '@/lib/subagentTree'

function agent(): SessionSummary {
  return {
    session_id: 's1', cwd: '/w', project: 'w', model: 'claude-opus-5-5', started_at: 0, last_event_at: now, status: 'active',
    transcript_path: '', has_hooks: true, has_transcript: true, git_branch: 'main', version: '', owned: true, agent: 'claude', title: 'Translate the site',
    stats: { session_id: 's1', turns: 1, tool_calls: 1, files_touched: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 0 },
    activity: { phrase: 'waiting on background work · 1 agent', at: new Date(now).toISOString(), health: 'working', background: 1 },
    live_subagents: 1,
  } as SessionSummary
}

/** Six runs on four workers: three done, one failed and run again, one at work. */
function batch(agentId?: string): CodexBatch {
  const run = (id: string, start: number, end: number | undefined, state: CodexBatch['runs'][number]['state'], lane: number) => ({
    session_id: id, started_at: now - start * min, ...(end !== undefined ? { ended_at: now - end * min } : {}), state, tokens: 70_000, cost_usd: 0.4, lane, linked_by: 'process' as const,
  })
  return {
    id: 'r1', ...(agentId ? { agent_id: agentId } : {}), cwd: '/w/.work', started_at: now - 30 * min,
    runs: [
      run('r1', 30, 25, 'done', 0), run('r2', 29, 24, 'done', 1), run('r3', 29, 27, 'retried', 2),
      run('r4', 28, 22, 'done', 3), run('r5', 27, 21, 'done', 2), run('r6', 3, undefined, 'running', 0),
    ],
    count: 6, done: 4, running: 1, failed: 0, retried: 1, parallel: 4, tokens: 420_000, cost_usd: 2.4,
  }
}

function show() {
  return render(
    <PipelineHostContext.Provider value={{ onOpenSession: (id) => h.opened.push(id) }}>
      <Inspector session={agent()} sessionId="s1" hasPermission={false} onClose={() => {}} onDetach={() => {}} />
    </PipelineHostContext.Provider>,
  )
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now })
  localStorage.clear()
  resetCodexViewForTest()
  resetNowViewForTest()
  h.opened = []
  h.subagents = { working: [], finished: 0 }
  h.codex = { batches: [] }
})

afterEach(() => { cleanup(); vi.useRealTimers() })

describe('Codex workers in Now’s subagent tree', () => {
  it('hangs a batch under the subagent that started it: a square a run, the totals, a run opened', async () => {
    h.subagents = {
      working: [{ agent_id: 'sub1', agent_type: 'general-purpose', description: 'pt-BR run', tool_calls: 5, started_at: now - 40 * min, last_at: now - 1_000, tool: 'Bash', detail: 'worker.sh 0', running: true, asking: false }],
      finished: 0,
    }
    h.codex = { batches: [batch('sub1')] }
    show()
    const section = await screen.findByRole('region', { name: 'Now' })
    const under = await within(section).findByRole('list', { name: 'Its Codex runs' })
    expect(under).toHaveAttribute('data-codex-of', 'sub1')
    const row = under.querySelector('[data-codex-batch="r1"]') as HTMLElement
    const head = within(row).getAllByRole('button')[0]!
    // Open while a run works; folds like any entry.
    expect(head).toHaveAttribute('aria-expanded', 'true')
    expect(head).toHaveTextContent('Codex× 6 · 4 in parallel')
    expect(row.querySelector('[data-codex-progress]')).toHaveTextContent(/^4\/6/)
    // Four done: when the one at work should be done, labelled an estimate.
    expect(row.querySelector('[data-codex-eta]')).toHaveTextContent(/^≈ \d\d:\d\d est\.$/)
    const squares = within(row).getByRole('group', { name: 'Codex runs' }).querySelectorAll('[data-run]')
    expect([...squares].map((s) => s.getAttribute('data-state'))).toEqual(['done', 'done', 'retried', 'done', 'done', 'running'])
    expect(row.querySelector('[data-codex-totals]')).toHaveTextContent('420k tokens · $2.40 · 1 running · 1 retry')

    fireEvent.click(within(row).getByRole('button', { name: 'Run 3: failed, run again' }))
    const detail = row.querySelector('[data-codex-run="r3"]') as HTMLElement
    expect(detail).toHaveTextContent('Run 3 · worker 3')
    expect(detail).toHaveTextContent('2m 00s')
    expect(detail).toHaveTextContent('70k tokens')
    expect(detail).toHaveTextContent('$0.40')
    fireEvent.click(within(detail).getByRole('button', { name: 'Open Codex session ›' }))
    expect(h.opened).toEqual(['r3'])

    // Lanes: one track a worker, kept for the next batch drawn.
    fireEvent.click(within(row).getByRole('button', { name: 'Lanes' }))
    const lanes = within(row).getByRole('group', { name: 'Codex runs by worker' })
    expect(lanes.querySelectorAll('[data-lane]')).toHaveLength(4)
    expect(lanes.querySelectorAll('[data-lane="2"] [data-run]')).toHaveLength(2)
    expect(localStorage.getItem(CODEX_VIEW_KEY)).toBe('lanes')

    fireEvent.click(head)
    expect(head).toHaveAttribute('aria-expanded', 'false')
    expect(row.querySelector('[data-codex-inside]')).toBeNull()
  })

  it('draws the tree for a session with Codex runs and no subagents, the batch at its root', async () => {
    h.codex = { batches: [{ ...batch(), running: 0, done: 5, runs: batch().runs.map((r) => (r.state === 'running' ? { ...r, state: 'done' as const, ended_at: now } : r)) }] }
    show()
    const section = await screen.findByRole('region', { name: 'Now' })
    await waitFor(() => expect(section.querySelector('[data-agents-head]')).toHaveTextContent('Codex runs · 6'))
    // Nothing at work: the tree is folded until asked.
    const head = section.querySelector('[data-agents-head]') as HTMLElement
    expect(head).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(head)
    const root = within(section).getByRole('list', { name: 'Subagents' })
    const row = root.querySelector(':scope > [data-codex-batch]') as HTMLElement
    expect(row).not.toBeNull()
    // Nothing at work: folded, and no estimate.
    expect(within(row).getAllByRole('button')[0]).toHaveAttribute('aria-expanded', 'false')
    expect(row.querySelector('[data-codex-eta]')).toBeNull()
    expect(row.querySelector('[data-codex-progress]')).toHaveTextContent('6/6 ✓')
  })
})
