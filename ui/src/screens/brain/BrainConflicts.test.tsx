import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({
  conflicts: vi.fn(),
  keep: vi.fn(),
  dismiss: vi.fn(),
  draft: vi.fn(),
  rule: vi.fn(),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api, brainConflictsTurn: m.conflicts, keepBrainConflict: m.keep, dismissBrainConflict: m.dismiss,
      draftBrainRule: m.draft, ruleBrainConflict: m.rule,
    },
  }
})

import type { BrainConflict, BrainNode } from '@/lib/api'
import { BrainConflicts } from './BrainConflicts'

const node = (over: Partial<BrainNode>): BrainNode => ({
  id: 1, kind: 'decision', title: '', summary: '', source: { project: 'acme-api' }, manual: false, pinned: false, created_at: 1, updated_at: 1, ...over,
})
const conflict: BrainConflict = {
  id: 7, reason: '400 for every error vs 422 for validation errors', state: 'open', found_at: Date.now() - 60_000,
  a: node({ id: 3, title: 'All API errors return 400', summary: 'One status for every client error.' }),
  b: node({ id: 9, title: 'Validation errors return 422' }),
}
const editor = () => document.querySelector('[data-brain-rule-editor]')

describe('Conflicts on the 2nd Brain screen', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('shows nothing while no conflict is open', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [], open: 0, shown: 2 })
    const { container } = render(<BrainConflicts owner onSelect={() => {}} now={Date.now()} />)
    await waitFor(() => expect(m.conflicts).toHaveBeenCalled())
    expect(container.querySelector('[data-brain-conflicts]')).toBeNull()
  })

  it('lists each pair with its count and reason; Keep A, Keep B and Dismiss resolve it', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1, shown: 2 })
    m.keep.mockResolvedValue({ conflict: { ...conflict, state: 'resolved', kept: 3 } })
    m.dismiss.mockResolvedValue({ conflict: { ...conflict, state: 'dismissed' } })
    const onSelect = vi.fn()
    render(<BrainConflicts owner onSelect={onSelect} now={Date.now()} />)
    expect(await screen.findByRole('heading', { name: 'Conflicts' })).toBeVisible()
    expect(document.querySelector('[data-brain-conflicts-count]')!.textContent).toBe('1')
    expect(screen.getByText('400 for every error vs 422 for validation errors')).toBeVisible()
    expect(document.querySelector('[data-brain-conflicts-waiting]')).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'Validation errors return 422' }))
    expect(onSelect).toHaveBeenCalledWith(9)

    fireEvent.click(screen.getByRole('button', { name: 'Keep A' }))
    await waitFor(() => expect(m.keep).toHaveBeenCalledWith(7, 3))
    fireEvent.click(screen.getByRole('button', { name: 'Keep B' }))
    await waitFor(() => expect(m.keep).toHaveBeenCalledWith(7, 9))
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    await waitFor(() => expect(m.dismiss).toHaveBeenCalledWith(7))
  })

  it('shows only the conflicts in turn and says how many more wait', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict, { ...conflict, id: 8 }], open: 5, shown: 2 })
    render(<BrainConflicts owner onSelect={() => {}} now={Date.now()} />)
    expect(await screen.findByText('3 more wait their turn.')).toBeVisible()
    expect(document.querySelectorAll('[data-brain-conflict]')).toHaveLength(2)
    expect(document.querySelector('[data-brain-conflicts-count]')!.textContent).toBe('5')
  })

  it('Write a new rule opens at once while drafting, fills the draft, and saves it in one click', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1, shown: 2 })
    let answer!: (v: unknown) => void
    m.draft.mockReturnValue(new Promise((r) => { answer = r }))
    m.rule.mockResolvedValue({ conflict: { ...conflict, state: 'resolved', kept: 12 }, node: node({ id: 12 }) })
    render(<BrainConflicts owner onSelect={() => {}} now={Date.now()} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Write a new rule' }))
    expect(editor()!.getAttribute('data-brain-rule-state')).toBe('drafting')
    expect(screen.getByText('Writing a draft that merges both…')).toBeVisible()
    expect(screen.getByRole('textbox', { name: 'Rule' })).not.toBeDisabled()
    expect(screen.getByRole('button', { name: 'Save rule' })).toBeDisabled()
    expect(m.draft).toHaveBeenCalledWith(7)

    answer({ draft: { title: 'Validation errors return 422; the rest 400', summary: '422 names the field.', drafted: true } })
    await waitFor(() => expect(editor()!.getAttribute('data-brain-rule-state')).toBe('drafted'))
    expect(screen.getByRole('textbox', { name: 'Rule' })).toHaveValue('Validation errors return 422; the rest 400')
    expect(document.querySelector('[data-brain-rule-quote]')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))
    await waitFor(() => expect(m.rule).toHaveBeenCalledWith(7, 'Validation errors return 422; the rest 400', '422 names the field.'))
  })

  it('edits the draft inline before saving; typing first keeps what was typed', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1, shown: 2 })
    let answer!: (v: unknown) => void
    m.draft.mockReturnValue(new Promise((r) => { answer = r }))
    m.rule.mockResolvedValue({ conflict: { ...conflict, state: 'resolved' }, node: node({ id: 12 }) })
    render(<BrainConflicts owner onSelect={() => {}} now={Date.now()} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Write a new rule' }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Rule' }), { target: { value: 'Mine' } })
    answer({ draft: { title: 'The draft', summary: 'x', drafted: true } })
    await waitFor(() => expect(editor()!.getAttribute('data-brain-rule-state')).toBe('drafted'))
    expect(screen.getByRole('textbox', { name: 'Rule' })).toHaveValue('Mine')
    fireEvent.change(screen.getByRole('textbox', { name: 'Why' }), { target: { value: 'Because.' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))
    await waitFor(() => expect(m.rule).toHaveBeenCalledWith(7, 'Mine', 'Because.'))
  })

  it('without a draft opens an empty editor with both decisions quoted and says why', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1, shown: 2 })
    m.draft.mockResolvedValue({ draft: { title: '', summary: '', drafted: false, why: 'limit' } })
    render(<BrainConflicts owner onSelect={() => {}} now={Date.now()} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Write a new rule' }))
    await waitFor(() => expect(editor()!.getAttribute('data-brain-rule-state')).toBe('empty'))
    expect(screen.getByText(/Today’s limit is reached/)).toBeVisible()
    expect(screen.getByRole('textbox', { name: 'Rule' })).toHaveValue('')
    expect(document.querySelector('[data-brain-rule-quote="A"]')!.textContent).toContain('All API errors return 400 — One status for every client error.')
    expect(document.querySelector('[data-brain-rule-quote="B"]')!.textContent).toContain('Validation errors return 422')
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(editor()).toBeNull()
  })

  it('a failed draft request is an empty editor too, never a block', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1, shown: 2 })
    m.draft.mockRejectedValue(new Error('offline'))
    render(<BrainConflicts owner onSelect={() => {}} now={Date.now()} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Write a new rule' }))
    await waitFor(() => expect(editor()!.getAttribute('data-brain-rule-state')).toBe('empty'))
    expect(screen.getByText(/The draft could not be written/)).toBeVisible()
  })

  it('a paired device reads the list but resolves nothing', async () => {
    m.conflicts.mockResolvedValue({ conflicts: [conflict], open: 1, shown: 2 })
    render(<BrainConflicts owner={false} onSelect={() => {}} now={Date.now()} />)
    expect(await screen.findByRole('heading', { name: 'Conflicts' })).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Keep A' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Dismiss' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Write a new rule' })).toBeNull()
  })
})
