/**
 * The move's one-line question (MoveConfirm): under it, muted, what the
 * first reply on the other sign-in costs with no prompt cache there — an
 * estimate from the daemon's pricing-table figure, or no line at all.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render } from '@testing-library/react'
import type { ContextFill, Subscription } from '@/lib/api'
import { MoveConfirm } from './AccountSwitch'

afterEach(cleanup)

const zen = { id: 'zen', agent: 'claude', label: 'Zen', signed_in: true } as Subscription

function confirmWith(context?: ContextFill) {
  // An idle session with no background work: only the cost line can show.
  const s = { agent: 'claude', subscription: '', cwd: '/w', owned: true, status: 'idle', context } as unknown as Parameters<typeof MoveConfirm>[0]['s']
  render(<MoveConfirm sessionId="s1" s={s} sub={zen} busy={false} onDone={() => {}} />)
  return document.querySelector('[data-move-cost]')
}

describe('MoveConfirm', () => {
  it('names the move’s cost on its own muted line, as an estimate', () => {
    const line = confirmWith({ tokens: 262_000, window: 1_000_000, pct: 26.2, next_call_usd: 0.131, cold_call_usd: 1.6375 })
    expect(line?.textContent).toBe('First reply re-reads 262k tokens of context: about $1.64 at API prices (estimate).')
    expect(line?.className).toContain('text-fg-muted')
    expect(line?.className).toContain('break-words')
  })

  it('draws no cost line when the price is unknown', () => {
    expect(confirmWith({ tokens: 262_000, window: 1_000_000, pct: 26.2, next_call_usd: 0 })).toBeNull()
    cleanup()
    expect(confirmWith(undefined)).toBeNull()
  })
})
