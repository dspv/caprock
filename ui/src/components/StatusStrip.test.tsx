/**
 * "v2 · 167×36" beside the version was, to the owner, incomprehensible junk
 * (2026-10-09, translated): the front terminal's protocol and size. They are
 * for debugging, so they live in the version's tooltip and nowhere on the bar.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen } from '@testing-library/react'
import { StatusStrip } from './StatusStrip'
import { resetResourcesForTest } from '@/lib/resources'

afterEach(() => vi.unstubAllGlobals())

describe('the status strip', () => {
  it('keeps the terminal protocol and size off the bar and in the version tooltip', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
    const { container } = render(<StatusStrip version="0.94.1" figures={false} pane={{ status: 'live', protocol: 'v2', cols: 167, rows: 36 }} />)
    const bar = container.querySelector('footer')!
    expect(bar.textContent).not.toMatch(/167×36|\bv2\b/)
    expect(screen.getByText('0.94.1').closest('button')).toHaveAttribute('title', 'Version and updates\nterminal protocol v2 · 167×36')
  })

  // Service things only (owner, 2026-10-23): the session's model, context,
  // next-call price and cost live in the cockpit, and today's spend with them.
  it('carries no session figures and no spend', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
    const session = {
      session_id: 's1',
      model_display: 'Opus 5.5',
      context: { tokens: 84_000, window: 200_000, pct: 42, next_call_usd: 0.12 },
      stats: { cost_usd: 3.4 },
    } as unknown as Parameters<typeof StatusStrip>[0]['session']
    const { container } = render(<StatusStrip version="0.94.1" session={session} summary={{ cost_usd: 12.5 } as Parameters<typeof StatusStrip>[0]['summary']} />)
    expect(container.querySelector('[data-session-figures]')).toBeNull()
    const text = container.textContent ?? ''
    expect(text).not.toContain('Opus 5.5')
    expect(text).not.toContain('$3.40')
    expect(text).not.toContain('$12.50')
    expect(text).not.toContain('Today')
  })

  it('names the terminal state only while it is not live', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
    const { container } = render(<StatusStrip version="0.94.1" figures={false} pane={{ status: 'reconnecting', protocol: 'v2', cols: 100, rows: 37 }} />)
    const bar = container.querySelector('footer')!
    expect(bar.textContent).toContain('reconnecting')
    expect(bar.textContent).not.toContain('100×37')
  })

  // The owner, 2026-11-30 (translated): "agent cpu" sat alone at the left
  // while every load figure was at the right, and the right side read as one
  // run of text. It is now one load group: this computer | the agent | …
  it('puts the agent in front into the load group, after this computer, each its own segment', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
    const GB = 2 ** 30
    act(() => resetResourcesForTest({
      at: Date.now(),
      sessions: [{ session_id: 's1', pid: 10, cpu_pct: 42, mem_bytes: 0.87 * GB, procs: 3, warm: true, top: [], hot: false }],
      caprock: { daemon: { pid: 1, name: 'caprock', cpu_pct: 1, mem_bytes: 0.3 * GB }, hosts: { count: 0, mem_bytes: 0, cpu_pct: 0, orphans: 0, reapable: 0, list: [] } },
      thresholds: { cpu_pct: 100, mem_bytes: 2 * GB, after_s: 60, interval_s: 5 },
      memory: { label: 'Mac', total: 16 * GB, used: 9.1 * GB, level: 'normal', agents: 3 * GB, agent_count: 2, caprock: 0.3 * GB, other: 5 * GB },
    }))
    try {
      const session = { session_id: 's1' } as unknown as Parameters<typeof StatusStrip>[0]['session']
      const { container } = render(<StatusStrip version="0.94.1" session={session} figures={false} />)
      const group = container.querySelector('[data-strip-load]')!
      const load = container.querySelector('[data-session-load]')!
      expect(group.contains(load)).toBe(true)
      const segs = [...group.querySelectorAll(':scope > [data-strip-seg]')]
      const at = (sel: string) => segs.findIndex((s) => s.querySelector(sel))
      expect(at('[data-memory-bar]')).toBe(0)
      expect(at('[data-session-load]')).toBe(1)
      expect(at('[data-caprock-load]')).toBe(2)
      // The version is its own segment, apart from the service marks
      // (owner, 2026-12-01): nothing else shares it.
      expect(segs.at(-1)!.hasAttribute('data-strip-version')).toBe(true)
      expect(segs.at(-1)!.textContent).toContain('0.94.1')
      expect(segs.at(-2)!.textContent).not.toContain('0.94.1')
      expect(load.textContent).toBe('agent cpu 42% ram 891 MB')
    } finally {
      act(() => resetResourcesForTest())
    }
  })

  // Nothing is sold (2026-11-27, ADR-022 amended): no Premium chip, no
  // "pause before the limit" offer, however close a window is.
  it('carries no way to buy, even with a window nearly spent', async () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})))
    const summary = { cost_usd: 1, rate_limits: { five_hour: { used_percentage: 95 } } } as unknown as Parameters<typeof StatusStrip>[0]['summary']
    const { container } = render(<StatusStrip version="0.94.1" summary={summary} />)
    expect(container.querySelector('[data-premium-chip]')).toBeNull()
    expect(container.querySelector('[data-window-hint]')).toBeNull()
    expect(screen.queryByRole('button', { name: /premium/i })).toBeNull()
  })
})
