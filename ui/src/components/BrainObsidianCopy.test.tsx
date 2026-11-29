import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({ vaults: vi.fn(), list: vi.fn(), add: vi.fn(), patch: vi.fn(), write: vi.fn(), remove: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, brainVaults: m.vaults, brainCopies: m.list, addBrainCopy: m.add, patchBrainCopy: m.patch, writeBrainCopy: m.write, removeBrainCopy: m.remove } }
})
import { BrainObsidianCopy, copyOutcome } from './BrainObsidianCopy'

const vault = { id: 7, name: 'My notes', path: '/notes/vault', agents: false, notes: 12, scan_ms: 10, scanned_at: 1, created_at: 1 }
const copy = { id: 3, dir: '/notes/vault', subfolder: 'Caprock 2nd Brain', on: true, personal: false, written_at: Date.now(), memories: 41,
  kept: [{ path: 'Caprock 2nd Brain/Memories/Mine (4).md', why: 'edited' as const }], created_at: 1 }
const result = { memories: 41, index: 5, written: 46, unchanged: 0, removed: 0, kept: [], ms: 3 }

beforeEach(() => {
  vi.clearAllMocks()
  m.vaults.mockResolvedValue({ vaults: [vault] })
  m.list.mockResolvedValue({ copies: [] })
  m.add.mockResolvedValue({ copy, result })
  m.patch.mockResolvedValue({ copy })
  m.write.mockResolvedValue({ copy, result })
  m.remove.mockResolvedValue({ removed: 40, kept: copy.kept })
})

describe('2nd Brain in Obsidian', () => {
  it('is off for an imported vault until switched on, and says what it writes', async () => {
    render(<BrainObsidianCopy />)
    const sw = await screen.findByRole('switch', { name: 'Keep a copy of 2nd Brain in My notes' })
    expect(sw).not.toBeChecked()
    expect(screen.getByText(/never touches a note outside that folder/)).toHaveTextContent(/Nothing leaves this computer/)
    fireEvent.click(sw)
    await waitFor(() => expect(m.add).toHaveBeenCalledWith('/notes/vault'))
    expect(await screen.findByText('46 written, 0 removed')).toBeVisible()
  })

  it('shows the copy, writes now, pauses, and removes only on a confirm', async () => {
    m.list.mockResolvedValue({ copies: [copy] })
    render(<BrainObsidianCopy />)
    const sw = await screen.findByRole('switch', { name: 'Keep a copy of 2nd Brain in My notes' })
    await waitFor(() => expect(sw).toBeChecked())
    expect(screen.getByText(/41 memories/)).toBeVisible()
    expect(screen.getByText('1 file left alone')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Write now' }))
    await waitFor(() => expect(m.write).toHaveBeenCalledWith(3))
    await waitFor(() => expect(sw).toBeEnabled())
    fireEvent.click(sw)
    await waitFor(() => expect(m.patch).toHaveBeenCalledWith(3, { on: false }))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Remove copy…' })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Remove copy…' }))
    expect(m.remove).not.toHaveBeenCalled()
    expect(screen.getByText(/Files you edited or added stay/)).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Remove copy' }))
    await waitFor(() => expect(m.remove).toHaveBeenCalledWith(3))
    expect(await screen.findByText('40 removed, 1 left alone')).toBeVisible()
  })

  it('includes Personal folders only when asked, and copies into another folder', async () => {
    m.list.mockResolvedValue({ copies: [copy] })
    render(<BrainObsidianCopy />)
    const personal = await screen.findByRole('checkbox', { name: 'Include Personal folders in My notes' })
    expect(personal).not.toBeChecked()
    fireEvent.click(personal)
    await waitFor(() => expect(m.patch).toHaveBeenCalledWith(3, { personal: true }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Folder for a copy of 2nd Brain' }), { target: { value: ' /elsewhere ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Keep a copy here' }))
    await waitFor(() => expect(m.add).toHaveBeenCalledWith('/elsewhere'))
  })

  it('says what a write did', () => {
    expect(copyOutcome({ written: 2, removed: 1, kept: [] })).toBe('2 written, 1 removed')
  })
})
