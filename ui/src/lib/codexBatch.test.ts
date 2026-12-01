import { beforeEach, describe, expect, it } from 'vitest'
import type { CodexBatch, CodexRun } from './api'
import { CODEX_VIEW_KEY, batchEta, batchProgress, batchTitle, batchTotals, getCodexView, laneBlocks, placeBatches, resetCodexViewForTest, setCodexView } from './codexBatch'

const min = 60_000
const now = 100 * min

function run(id: string, start: number, end: number | undefined, state: CodexRun['state'], lane = 0): CodexRun {
  return { session_id: id, started_at: start * min, ...(end !== undefined ? { ended_at: end * min } : {}), state, tokens: 1000, lane, linked_by: 'bash' }
}

function batch(runs: CodexRun[], p: Partial<CodexBatch> = {}): CodexBatch {
  const n = (s: CodexRun['state']) => runs.filter((r) => r.state === s).length
  return {
    id: runs[0]!.session_id, cwd: '/w', started_at: runs[0]!.started_at, runs, count: runs.length,
    done: n('done'), running: n('running'), failed: n('failed'), retried: n('retried'),
    parallel: Math.max(...runs.map((r) => r.lane + 1)), tokens: runs.length * 1000, ...p,
  }
}

describe('codex batches', () => {
  beforeEach(() => { localStorage.clear(); resetCodexViewForTest() })

  it('hangs a batch under a listed subagent, else at the root', () => {
    const a = batch([run('a', 1, 2, 'done')], { agent_id: 'sub1' })
    const b = batch([run('b', 1, 2, 'done')])
    const c = batch([run('c', 1, 2, 'done')], { agent_id: 'gone' })
    const { byAgent, root } = placeBatches([a, b, c], new Set(['sub1']))
    expect(byAgent.get('sub1')).toEqual([a])
    expect(root).toEqual([b, c])
  })

  it('estimates the end only from three finished runs, while one runs, never before now', () => {
    const two = batch([run('a', 0, 10, 'done'), run('b', 0, 10, 'done'), run('c', 95, undefined, 'running', 1)])
    expect(batchEta(two, now)).toBeUndefined()
    const three = batch([run('a', 0, 10, 'done'), run('b', 0, 10, 'done'), run('d', 10, 20, 'done'), run('c', 95, undefined, 'running', 1)])
    expect(batchEta(three, now)).toBe(105 * min)
    const late = batch([run('a', 0, 10, 'done'), run('b', 0, 10, 'done'), run('d', 10, 20, 'done'), run('c', 50, undefined, 'running', 1)])
    expect(batchEta(late, now)).toBe(now)
    const over = batch([run('a', 0, 10, 'done'), run('b', 0, 10, 'done'), run('d', 10, 20, 'done')])
    expect(batchEta(over, now)).toBeUndefined()
  })

  it('names the batch, its progress and its totals', () => {
    const b = batch([run('a', 0, 5, 'done'), run('b', 0, 5, 'retried', 1), run('c', 5, 9, 'done', 1), run('d', 6, undefined, 'running', 2)], { cost_usd: 1.5, tokens: 1_234_000 })
    expect(batchTitle(b)).toBe('× 4 · 3 in parallel')
    expect(batchProgress(b)).toBe('2/4')
    expect(batchTotals(b)).toBe('1.23M tokens · $1.50 · 1 running · 1 retry')
    const one = batch([run('a', 0, 5, 'done')])
    expect(batchTitle(one)).toBe('× 1')
    expect(batchProgress(one)).toBe('1/1 ✓')
    expect(batchTotals(one)).toBe('1,000 tokens · 0 retries')
    const failed = batch([run('a', 0, 5, 'failed')])
    expect(batchProgress(failed)).toBe('0/1')
    expect(batchTotals(failed)).toBe('1,000 tokens · 0 retries · 1 failed')
  })

  it('lays the runs out on their lanes in percent of the batch’s span', () => {
    const b = batch([run('a', 0, 50, 'done', 0), run('b', 50, 100, 'done', 0), run('c', 25, 75, 'failed', 1)], { ended_at: 100 * min })
    const { lanes, from, to } = laneBlocks(b, now)
    expect([from, to]).toEqual([0, 100 * min])
    expect(lanes).toHaveLength(2)
    expect(lanes[0]!.map((x) => [x.run.session_id, x.left, x.width])).toEqual([['a', 0, 50], ['b', 50, 50]])
    expect(lanes[1]!.map((x) => [x.left, x.width])).toEqual([[25, 50]])
    // A running batch's span ends now; a moment's run is still 1% wide.
    const live = batch([run('a', 0, 0.001, 'done', 0), run('b', 50, undefined, 'running', 1)])
    const l = laneBlocks(live, now)
    expect(l.to).toBe(now)
    expect(l.lanes[0]![0]!.width).toBe(1)
    expect(l.lanes[1]![0]!.width).toBe(50)
  })

  it('keeps the view per viewer', () => {
    expect(getCodexView()).toBe('squares')
    setCodexView('lanes')
    resetCodexViewForTest()
    expect(localStorage.getItem(CODEX_VIEW_KEY)).toBe('lanes')
    expect(getCodexView()).toBe('lanes')
  })
})
