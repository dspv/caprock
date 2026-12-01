import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({
  conflicts: vi.fn(),
  keep: vi.fn(),
  dismiss: vi.fn(),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, brainConflicts: m.conflicts, keepBrainConflict: m.keep, dismissBrainConflict: m.dismiss } }
})

import type { BrainConflict, BrainNode } from '@/lib/api'
import { BrainConflicts } from './BrainConflicts'

const node = (over: Partial<BrainNode>): BrainNode => ({
  id: 1, kind: 'decision', title: '', summary: '', source: { project: 'acme-api' }, manual: false, pinned: false, created_at: 1, updated_at: 1, ...over,
})
const conflict: BrainConflict = {
  id: 7, reason: '400 for every error vs 422 for validation errors', state: 'open', found_at: Date.now() - 60_000,
  a: node({ id: 3, title: 'All API errors return 400' }),
  b: node({ id: 9, title: 'Validation errors return 422' }),
}

describe('Conflicts on the 2nd Brain screen', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('shows nothing while no conflict is open', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [], open: 0 })
    const { container } = render(<BrainConflicts owner onSelect={() => {}} now={Date.now()} />)
    await waitFor(() => expect(m.conflicts).toHaveBeenCalled())
    expect(container.querySelector('[data-brain-conflicts]')).toBeNull()
  })

  it('lists each pair with its count and reason; Keep A, Keep B and Dismiss resolve it', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1 })
    m.keep.mockResolvedValue({ conflict: { ...conflict, state: 'resolved', kept: 3 } })
    m.dismiss.mockResolvedValue({ conflict: { ...conflict, state: 'dismissed' } })
    const onSelect = vi.fn()
    render(<BrainConflicts owner onSelect={onSelect} now={Date.now()} />)
    expect(await screen.findByRole('heading', { name: 'Conflicts' })).toBeVisible()
    expect(document.querySelector('[data-brain-conflicts-count]')!.textContent).toBe('1')
    expect(screen.getByText('400 for every error vs 422 for validation errors')).toBeVisible()

    fireEvent.click(screen.getByRole('button', { name: 'Validation errors return 422' }))
    expect(onSelect).toHaveBeenCalledWith(9)

    fireEvent.click(screen.getByRole('button', { name: 'Keep A' }))
    await waitFor(() => expect(m.keep).toHaveBeenCalledWith(7, 3))
    fireEvent.click(screen.getByRole('button', { name: 'Keep B' }))
    await waitFor(() => expect(m.keep).toHaveBeenCalledWith(7, 9))
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    await waitFor(() => expect(m.dismiss).toHaveBeenCalledWith(7))
  })

  it('a paired device reads the list but resolves nothing', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1 })
    render(<BrainConflicts owner={false} onSelect={() => {}} now={Date.now()} />)
    expect(await screen.findByRole('heading', { name: 'Conflicts' })).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Keep A' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Dismiss' })).toBeNull()
  })
})
