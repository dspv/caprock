/**
 * The hand-over card (ADR-127): the task, the asker's reason and the user's
 * own latest prompt to it; Approve on the phone signs, on the computer it is
 * one unsigned click (amended 2026-12-08); Always allow sets a standing rule.
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ed25519 } from '@noble/curves/ed25519.js'
import type { Frame } from '@/lib/live'
import type { HandoversView } from '@/lib/api'
import { approvalMessage } from '@/lib/handover'
import { HandOverAsks } from './HandOverAsks'

const h = vi.hoisted(() => ({
  handovers: vi.fn(),
  approve: vi.fn(),
  decline: vi.fn(),
  paired: false,
  canControl: true,
  subs: new Set<(f: Frame) => void>(),
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    isPairedDevice: () => h.paired,
    api: { ...actual.api, handovers: h.handovers, approveHandover: h.approve, declineHandover: h.decline },
  }
})
vi.mock('@/lib/live', () => ({
  live: { onFrame: (fn: (f: Frame) => void) => { h.subs.add(fn); return () => { h.subs.delete(fn) } } },
}))
vi.mock('@/lib/useCanControl', () => ({ useCanControl: () => h.canControl }))

const pending = {
  id: 12, ts: 1_765_000_000_000, from: 'sess-a', from_name: 'Checkout page', to: 'sess-b', to_name: 'Migrations',
  repository: 'shop', task: 'Run the migration tests and report what fails.', task_sha256: 'x', why: 'it owns the migrations',
  owner_prompt: 'ask Migrations to run the migration tests', status: 'pending' as const, expires_at: 1_765_086_400_000, approved_by_owner: false,
}

function view(via: 'computer' | 'phone'): HandoversView {
  return {
    handovers: [pending],
    approvers: [{ device_id: 'd1', name: 'iPhone', enrolled_at: 1 }],
    here: { can_approve: true, via, enrolled: via === 'phone' },
  }
}

beforeEach(() => {
  h.handovers.mockReset()
  h.approve.mockReset().mockResolvedValue({ ...pending, status: 'approved' })
  h.decline.mockReset().mockResolvedValue({ ...pending, status: 'declined' })
  h.paired = false
  h.canControl = true
  try { localStorage.clear() } catch { /* */ }
})
afterEach(cleanup)

describe('the hand-over card', () => {
  it('on the computer: shows the task and the user’s own prompt, and approves with one click, unsigned', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    expect(await screen.findByText(pending.task)).toBeTruthy()
    expect(screen.getByText(/wants to hand/).textContent).toContain('Checkout page wants to hand Migrations a task on your behalf')
    expect(screen.getByText(/Your latest prompt to Checkout page/).textContent).toContain(pending.owner_prompt)
    expect(screen.getByText(/Why: it owns the migrations/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledWith(12, { trust_minutes: 0 }))
    // Nothing signs on the computer: no key is made or kept here.
    expect(localStorage.getItem('caprock.handover.key')).toBeNull()
  })

  it('on the computer: the hour’s trust, and Decline', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    expect(await screen.findByText(pending.task)).toBeTruthy()
    fireEvent.click(screen.getByRole('checkbox'))
    fireEvent.click(screen.getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledWith(12, { trust_minutes: 60 }))
    fireEvent.click(screen.getByRole('button', { name: 'Decline' }))
    await waitFor(() => expect(h.decline).toHaveBeenCalledWith(12))
  })

  it('on the computer: Always allow sets the pair’s rule, or the repository’s', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    expect(await screen.findByText(pending.task)).toBeTruthy()
    fireEvent.click(screen.getByRole('checkbox')) // a rule is its own choice: the hour's tick is not sent with it
    fireEvent.click(screen.getByRole('button', { name: 'Always allow Checkout page → Migrations' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledWith(12, { trust_minutes: 0, always: 'pair' }))
    fireEvent.click(screen.getByRole('button', { name: 'Always allow anything in shop' }))
    await waitFor(() => expect(h.approve).toHaveBeenLastCalledWith(12, { trust_minutes: 0, always: 'repository' }))
    expect(screen.getByText(/rules are listed in Settings → Sessions in one repository/)).toBeTruthy()
  })

  it('on the phone: Always allow signs the rule with the hand-over', async () => {
    h.paired = true
    h.handovers.mockResolvedValue(view('phone'))
    render(<HandOverAsks />)
    expect(await screen.findByText(pending.task)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Always allow Checkout page → Migrations' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledTimes(1))
    const [, body] = h.approve.mock.calls[0] as [number, { public_key: string; signature: string; trust_minutes: number; always: string }]
    expect(body.always).toBe('pair')
    const pub = Uint8Array.from(atob(body.public_key.replace(/-/g, '+').replace(/_/g, '/') + '='), (c) => c.charCodeAt(0))
    const sig = Uint8Array.from(atob(body.signature.replace(/-/g, '+').replace(/_/g, '/') + '=='), (c) => c.charCodeAt(0))
    expect(ed25519.verify(sig, new TextEncoder().encode(approvalMessage(pending, 0, 'pair')), pub)).toBe(true)
    expect(ed25519.verify(sig, new TextEncoder().encode(approvalMessage(pending, 0)), pub)).toBe(false)
  })

  it('on the phone: Approve signs exactly the hand-over shown, with the hour’s trust when ticked', async () => {
    h.paired = true
    h.handovers.mockResolvedValue(view('phone'))
    render(<HandOverAsks />)
    expect(await screen.findByText(pending.task)).toBeTruthy()
    fireEvent.click(screen.getByRole('checkbox'))
    fireEvent.click(screen.getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledTimes(1))
    const [id, body] = h.approve.mock.calls[0] as [number, { public_key: string; signature: string; trust_minutes: number }]
    expect(id).toBe(12)
    expect(body.trust_minutes).toBe(60)
    const pub = Uint8Array.from(atob(body.public_key.replace(/-/g, '+').replace(/_/g, '/') + '='), (c) => c.charCodeAt(0))
    const sig = Uint8Array.from(atob(body.signature.replace(/-/g, '+').replace(/_/g, '/') + '=='), (c) => c.charCodeAt(0))
    const msg = new TextEncoder().encode(approvalMessage(pending, 60))
    expect(ed25519.verify(sig, msg, pub)).toBe(true)
    // The key stays on the phone: the next approval signs with the same one.
    expect(localStorage.getItem('caprock.handover.key')).toBeTruthy()
  })

  it('on a phone that only views: no buttons', async () => {
    h.paired = true
    h.canControl = false
    h.handovers.mockResolvedValue({ ...view('phone'), here: { can_approve: false, why: 'this phone can read Caprock, not control it', enrolled: false } })
    render(<HandOverAsks />)
    expect(await screen.findByText(pending.task)).toBeTruthy()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('goes when nothing waits, and comes back on a handover frame', async () => {
    h.handovers.mockResolvedValue({ ...view('computer'), handovers: [] })
    render(<HandOverAsks />)
    await waitFor(() => expect(h.handovers).toHaveBeenCalledTimes(1))
    expect(screen.queryByTestId('handover-asks')).toBeNull()
    h.handovers.mockResolvedValue(view('computer'))
    for (const fn of h.subs) fn({ type: 'handover', data: { id: 12, status: 'pending' } })
    expect(await screen.findByTestId('handover-asks')).toBeTruthy()
  })
})
