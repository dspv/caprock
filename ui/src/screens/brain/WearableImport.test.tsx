import { beforeEach, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({ list: vi.fn(), send: vi.fn(), remove: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, brainImports: m.list, importWearable: m.send, removeBrainImport: m.remove } }
})
import { ApiError } from '@/lib/api'
import { importLine, WearableImport } from './WearableImport'

beforeEach(() => { vi.clearAllMocks() })

it('imports the picked file, says what came, and removes only after asking', async () => {
  m.list.mockResolvedValueOnce({ memories: {} }).mockResolvedValueOnce({ memories: { bee: 2 } }).mockResolvedValue({ memories: { bee: 0 } })
  m.send.mockResolvedValue({ sources: { bee: { added: 2, updated: 0, unchanged: 0, deleted: 0, skipped: 5 } } })
  m.remove.mockResolvedValue({ removed: 2 })
  render(<WearableImport onClose={() => {}} />)
  const file = new File(['x'], 'bee-sync.zip')
  fireEvent.change(screen.getByLabelText('Limitless or Bee export', { selector: 'input' }), { target: { files: [file] } })
  expect(await screen.findByText('Bee: 2 new, 5 skipped as too short or repeated')).toBeTruthy()
  expect(m.send).toHaveBeenCalledWith(file)
  expect(await screen.findByText('Bee: 2 memories')).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Remove…' }))
  expect(m.remove).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Remove them' }))
  await waitFor(() => expect(m.remove).toHaveBeenCalledWith('bee'))
  await waitFor(() => expect(screen.queryByText(/2 memories/)).toBeNull())
})

it('names every count that is not zero', () => {
  expect(importLine({ sources: { limitless: { added: 1200, updated: 1, unchanged: 3, deleted: 2, skipped: 0 } } }))
    .toBe('Limitless: 1,200 new, 1 updated, 3 already here, 2 you deleted earlier left out')
})

it('says why a file was refused', async () => {
  m.list.mockResolvedValue({ memories: {} })
  m.send.mockRejectedValue(new ApiError(400, '400 Bad Request', { error: 'this is not a Limitless or Bee export' }))
  render(<WearableImport onClose={() => {}} />)
  fireEvent.change(screen.getByLabelText('Limitless or Bee export', { selector: 'input' }), { target: { files: [new File(['x'], 'notes.md')] } })
  expect((await screen.findByRole('alert')).textContent).toContain('this is not a Limitless or Bee export')
})
