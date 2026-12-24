/**
 * The hand-over card (ADR-127): one line, the task in two, a closed Details
 * holding the rest; Approve on the phone signs, on the computer it is one
 * unsigned click (amended 2026-12-08); Always allow sets a standing rule.
 * Three buttons with keys (owner, 2026-12-10), pressed as macOS and as
 * Windows and Linux spell them.
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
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
  mac: true,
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
vi.mock('@/lib/appmode', async (orig) => {
  const actual = await orig<typeof import('@/lib/appmode')>()
  return { ...actual, isMacPlatform: () => h.mac }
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

/** A key pressed on window, as a terminal tab with the keyboard would let it through. */
function press(key: string, mods: Partial<KeyboardEventInit> = {}): KeyboardEvent {
  const e = new KeyboardEvent('keydown', { key, code: key === '.' ? 'Period' : key, bubbles: true, cancelable: true, ...mods })
  act(() => { document.body.dispatchEvent(e) })
  return e
}

/** Waits until the last press is done: a key while busy is ignored. */
const idle = () => waitFor(() => expect((screen.getByRole('button', { name: 'Approve' }) as HTMLButtonElement).disabled).toBe(false))

const details = () => screen.getByTestId('handover-asks').querySelector('details[data-handover-details]') as HTMLDetailsElement

beforeEach(() => {
  h.handovers.mockReset()
  h.approve.mockReset().mockResolvedValue({ ...pending, status: 'approved' })
  h.decline.mockReset().mockResolvedValue({ ...pending, status: 'declined' })
  h.paired = false
  h.canControl = true
  h.mac = true
  try { localStorage.clear() } catch { /* */ }
})
afterEach(cleanup)

describe('the hand-over card', () => {
  // Owner, 2026-12-24 (translated): "the window is so high up it's awful;
  // make it beautiful" — the task was cut to its first sentence.
  it('leads with where it goes and the task in full, why under it, the rest in a closed More', async () => {
    h.handovers.mockResolvedValue({ ...view('computer'), handovers: [pending, { ...pending, id: 13 }] })
    render(<HandOverAsks />)
    const card = await screen.findByTestId('handover-asks')
    expect(card.getAttribute('aria-label')).toBe('Checkout page hands Migrations a task')
    expect(card.querySelector('[data-handover-route]')?.textContent).toBe('Checkout page→Migrations')
    expect(card.querySelector('[data-handover-label]')?.textContent).toBe('Hand-over #12')
    // The whole task, outside any toggle.
    const task = card.querySelector('[data-handover-task]')!
    expect(task.textContent).toBe(pending.task.trim())
    expect(task.closest('details')).toBeNull()
    expect(card.querySelector('[data-handover-why]')?.textContent).toBe('it owns the migrations')
    // In the middle of the window from 640px up, not at the top.
    expect(document.querySelector('[data-handover-layer]')!.className).toContain('sm:items-center')
    // Closed by default; what it holds is there to open.
    expect(details().open).toBe(false)
    expect(details().querySelector('summary')?.textContent).toBe('More')
    expect(details().querySelector('[data-handover-prompt]')?.textContent).toContain(pending.owner_prompt)
    expect(details().textContent).toContain('numbered 12')
    expect(details().textContent).toContain('1 more waiting after this one')
    expect(details().textContent).toContain('rules are listed in Settings → Agents → Sessions in one repository')
    // No hour's tick any more.
    expect(screen.queryByRole('checkbox')).toBeNull()
  })

  it('has exactly three buttons, each with its key, and the hour is never sent', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    await screen.findByTestId('handover-asks')
    const row = screen.getByRole('button', { name: 'Approve' }).parentElement!
    const buttons = [...row.querySelectorAll('button')]
    expect(buttons.map((b) => b.textContent)).toEqual(['Decline⌘.', 'Always allow⇧⌘↩', 'Approve⌘↩'])
    expect(screen.getByRole('button', { name: 'Always allow' }).title).toBe('Approve and never ask again for Checkout page → Migrations')
    fireEvent.click(screen.getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledWith(12, { trust_minutes: 0 }))
    // Nothing signs on the computer: no key is made or kept here.
    expect(localStorage.getItem('caprock.handover.key')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Decline' }))
    await waitFor(() => expect(h.decline).toHaveBeenCalledWith(12))
  })

  it('on the computer: Always allow sets the pair’s rule, and the one in Details the repository’s', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    await screen.findByTestId('handover-asks')
    fireEvent.click(screen.getByRole('button', { name: 'Always allow' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledWith(12, { trust_minutes: 0, always: 'pair' }))
    fireEvent.click(screen.getByRole('button', { name: 'Always allow anything in shop', hidden: true }))
    await waitFor(() => expect(h.approve).toHaveBeenLastCalledWith(12, { trust_minutes: 0, always: 'repository' }))
  })

  it('opens Details for one card and closes it again for the next', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    await screen.findByTestId('handover-asks')
    details().open = true
    fireEvent(details(), new Event('toggle'))
    expect(details().open).toBe(true)
    h.handovers.mockResolvedValue({ ...view('computer'), handovers: [{ ...pending, id: 14 }] })
    for (const fn of h.subs) fn({ type: 'handover', data: { id: 14, status: 'pending' } })
    await waitFor(() => expect(details().textContent).toContain('numbered 14'))
    expect(details().open).toBe(false)
  })

  it('on macOS: ⌘↩ approves, ⇧⌘↩ always allows, ⌘. declines, and each key stays the card’s', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    await screen.findByTestId('handover-asks')
    const e = press('Enter', { metaKey: true })
    expect(e.defaultPrevented).toBe(true)
    await waitFor(() => expect(h.approve).toHaveBeenLastCalledWith(12, { trust_minutes: 0 }))
    await idle()
    press('Enter', { metaKey: true, shiftKey: true })
    await waitFor(() => expect(h.approve).toHaveBeenLastCalledWith(12, { trust_minutes: 0, always: 'pair' }))
    await idle()
    press('.', { metaKey: true })
    await waitFor(() => expect(h.decline).toHaveBeenCalledWith(12))
    // The Windows spelling is nothing on a Mac.
    const off = press('Enter', { ctrlKey: true, altKey: true })
    expect(off.defaultPrevented).toBe(false)
    expect(h.approve).toHaveBeenCalledTimes(2)
  })

  it('on Windows and Linux: Ctrl+Alt+Enter, Ctrl+Alt+Shift+Enter and Ctrl+Alt+., never a bare Ctrl+Enter', async () => {
    h.mac = false
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    await screen.findByTestId('handover-asks')
    const row = screen.getByRole('button', { name: 'Approve' }).parentElement!
    expect([...row.querySelectorAll('kbd')].map((k) => k.textContent)).toEqual(['Ctrl+Alt+.', 'Ctrl+Alt+Shift+Enter', 'Ctrl+Alt+Enter'])
    // Ctrl+Enter is the terminal's new line: it goes through untouched.
    expect(press('Enter', { ctrlKey: true }).defaultPrevented).toBe(false)
    expect(press('Enter', { ctrlKey: true, shiftKey: true }).defaultPrevented).toBe(false)
    expect(h.approve).not.toHaveBeenCalled()
    expect(press('Enter', { ctrlKey: true, altKey: true }).defaultPrevented).toBe(true)
    await waitFor(() => expect(h.approve).toHaveBeenLastCalledWith(12, { trust_minutes: 0 }))
    await idle()
    press('Enter', { ctrlKey: true, altKey: true, shiftKey: true })
    await waitFor(() => expect(h.approve).toHaveBeenLastCalledWith(12, { trust_minutes: 0, always: 'pair' }))
    await idle()
    press('.', { ctrlKey: true, altKey: true })
    await waitFor(() => expect(h.decline).toHaveBeenCalledWith(12))
  })

  it('keys do nothing with no card, and leave a sheet its own ⌘↩', async () => {
    h.handovers.mockResolvedValue({ ...view('computer'), handovers: [] })
    render(<HandOverAsks />)
    await waitFor(() => expect(h.handovers).toHaveBeenCalledTimes(1))
    expect(press('Enter', { metaKey: true }).defaultPrevented).toBe(false)
    expect(press('.', { metaKey: true }).defaultPrevented).toBe(false)
    expect(h.approve).not.toHaveBeenCalled()
    expect(h.decline).not.toHaveBeenCalled()
    cleanup()
    h.handovers.mockResolvedValue(view('computer'))
    render(<><div role="dialog"><textarea data-testid="sheet-field" /></div><HandOverAsks /></>)
    await screen.findByTestId('handover-asks')
    const e = new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, bubbles: true, cancelable: true })
    act(() => { screen.getByTestId('sheet-field').dispatchEvent(e) })
    expect(e.defaultPrevented).toBe(false)
    expect(h.approve).not.toHaveBeenCalled()
  })

  it('on the phone: Always allow signs the rule with the hand-over', async () => {
    h.paired = true
    h.handovers.mockResolvedValue(view('phone'))
    render(<HandOverAsks />)
    await screen.findByTestId('handover-asks')
    fireEvent.click(screen.getByRole('button', { name: 'Always allow' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledTimes(1))
    const [, body] = h.approve.mock.calls[0] as [number, { public_key: string; signature: string; trust_minutes: number; always: string }]
    expect(body.always).toBe('pair')
    const pub = Uint8Array.from(atob(body.public_key.replace(/-/g, '+').replace(/_/g, '/') + '='), (c) => c.charCodeAt(0))
    const sig = Uint8Array.from(atob(body.signature.replace(/-/g, '+').replace(/_/g, '/') + '=='), (c) => c.charCodeAt(0))
    expect(ed25519.verify(sig, new TextEncoder().encode(approvalMessage(pending, 0, 'pair')), pub)).toBe(true)
    expect(ed25519.verify(sig, new TextEncoder().encode(approvalMessage(pending, 0)), pub)).toBe(false)
  })

  it('on the phone: Approve signs exactly the hand-over shown, with no trust', async () => {
    h.paired = true
    h.handovers.mockResolvedValue(view('phone'))
    render(<HandOverAsks />)
    await screen.findByTestId('handover-asks')
    fireEvent.click(screen.getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(h.approve).toHaveBeenCalledTimes(1))
    const [id, body] = h.approve.mock.calls[0] as [number, { public_key: string; signature: string; trust_minutes: number }]
    expect(id).toBe(12)
    expect(body.trust_minutes).toBe(0)
    const pub = Uint8Array.from(atob(body.public_key.replace(/-/g, '+').replace(/_/g, '/') + '='), (c) => c.charCodeAt(0))
    const sig = Uint8Array.from(atob(body.signature.replace(/-/g, '+').replace(/_/g, '/') + '=='), (c) => c.charCodeAt(0))
    expect(ed25519.verify(sig, new TextEncoder().encode(approvalMessage(pending, 0)), pub)).toBe(true)
    // The key stays on the phone: the next approval signs with the same one.
    expect(localStorage.getItem('caprock.handover.key')).toBeTruthy()
  })

  it('on a phone that only views: no buttons, no keys, and why it cannot approve in sight', async () => {
    h.paired = true
    h.canControl = false
    h.handovers.mockResolvedValue({ ...view('phone'), here: { can_approve: false, why: 'this phone can read Caprock, not control it.', enrolled: false } })
    render(<HandOverAsks />)
    const card = await screen.findByTestId('handover-asks')
    expect(screen.queryByRole('button')).toBeNull()
    const where = card.querySelector('[data-handover-where]')!
    expect(where.closest('details')).toBeNull()
    expect(where.textContent).toBe('this phone can read Caprock, not control it. Approves: iPhone.')
    expect(press('Enter', { metaKey: true }).defaultPrevented).toBe(false)
    expect(press('.', { metaKey: true }).defaultPrevented).toBe(false)
    expect(h.approve).not.toHaveBeenCalled()
    expect(h.decline).not.toHaveBeenCalled()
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

  it('reads on any surface: a Hand-over label, theme colours, dark text on Approve, no key chips on a touch screen, Approve on top on a phone', async () => {
    h.handovers.mockResolvedValue(view('computer'))
    render(<HandOverAsks />)
    const card = await screen.findByTestId('handover-asks')
    expect(card.querySelector('[data-handover-label]')?.textContent).toBe('Hand-over #12')
    // The app-only hairline variables drew a white frame on the phone (2026-12-24).
    expect(card.outerHTML).not.toMatch(/--app-hairline|--app-row-hover|accent-fg/)
    const approve = screen.getByRole('button', { name: 'Approve' })
    expect(approve.className).toContain('text-bg')
    for (const k of card.querySelectorAll('kbd')) expect(k.parentElement!.className).toContain('pointer-coarse:hidden')
    // DOM order Decline, Always allow, Approve; reversed into a column on a phone.
    expect(card.querySelector('[data-handover-buttons]')!.className).toMatch(/flex-col-reverse .*sm:flex-row/)
    expect(card.querySelector('[data-handover-means]')?.textContent).toBe('Approve, and Migrations gets it as a message from you.')
  })
})
