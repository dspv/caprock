import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({
  status: vi.fn(),
  on: vi.fn(),
  confirm: vi.fn(),
  off: vi.fn(),
  list: vi.fn(),
  restore: vi.fn(),
  del: vi.fn(),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api, brainBackup: m.status, brainBackupOn: m.on, brainBackupConfirm: m.confirm, brainBackupOff: m.off,
      brainBackupList: m.list, brainBackupRestore: m.restore, brainBackupDelete: m.del,
    },
  }
})

import type { BrainBackupStatus } from '@/lib/api'
import { BrainBackupSetting, backupDisclosure, backupWhen } from './BrainBackupSetting'

const st = (over: Partial<BrainBackupStatus> = {}): BrainBackupStatus => ({
  on: false, pending: false, has_key: false, key_where: { kind: 'keychain' }, server: 'caprock.dev', min_gap_hours: 6, ...over,
})
const KEY = 'ABCD-EFGH-JKMN-PQRS-TVWX-YZ01-2345-6789-ABCD-EFGH-JKMN-PQRS-TVWX-YZ01'

describe('2nd Brain cloud backup', () => {
  beforeEach(() => { for (const f of Object.values(m)) f.mockReset() })
  afterEach(cleanup)

  it('says what it sends, and where, before it is on', async () => {
    m.status.mockResolvedValue(st())
    render(<BrainBackupSetting />)
    const toggle = await screen.findByLabelText(/Back up 2nd Brain to the cloud \(encrypted\)/)
    expect((toggle as HTMLInputElement).checked).toBe(false)
    expect(screen.getByText(/receives only ciphertext/)).toBeTruthy()
    expect(backupDisclosure('caprock.dev', 6)).toMatch(/never leaves this computer/)
    expect(backupDisclosure('caprock.dev', 6)).toMatch(/Sessions, prose and Obsidian notes are never in it/)
  })

  it('shows the new key once and uploads only after I saved it', async () => {
    m.status.mockResolvedValueOnce(st()).mockResolvedValue(st({ pending: true, has_key: true }))
    m.on.mockResolvedValue({ key: KEY, status: st({ pending: true, has_key: true }) })
    m.confirm.mockResolvedValue(st({ on: true, has_key: true }))
    render(<BrainBackupSetting />)
    fireEvent.click(await screen.findByLabelText(/Back up 2nd Brain/))
    expect(await screen.findByText(KEY)).toBeTruthy()
    expect(m.confirm).not.toHaveBeenCalled()
    m.status.mockResolvedValue(st({ on: true, has_key: true }))
    fireEvent.click(screen.getByText('I saved it'))
    await waitFor(() => expect(m.confirm).toHaveBeenCalled())
    await waitFor(() => expect(screen.queryByText(KEY)).toBeNull())
    expect(await screen.findByText(/No backup yet/)).toBeTruthy()
  })

  it('deletes from the cloud only on the in-page confirm', async () => {
    m.status.mockResolvedValue(st({ on: true, has_key: true, last_at: Date.now() - 3_600_000, last_size: 2048 }))
    m.del.mockResolvedValue(st())
    render(<BrainBackupSetting />)
    fireEvent.click(await screen.findByText('Delete from the cloud…'))
    expect(m.del).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Delete from the cloud'))
    await waitFor(() => expect(m.del).toHaveBeenCalled())
  })

  it('restores a picked backup with the typed key after the confirm', async () => {
    m.status.mockResolvedValue(st())
    m.list.mockResolvedValue({ backups: [{ id: '20261129T101500Z', size: 4096 }, { id: '20261128T090000Z', size: 4000 }] })
    m.restore.mockResolvedValue({ removed: 0, added: 12, kept: 0, edges: 9, skipped: 0, before: '/data/brain-backups/before.json.gz', kept_key: true })
    render(<BrainBackupSetting />)
    fireEvent.click(await screen.findByText('Restore 2nd Brain from the cloud…'))
    fireEvent.change(screen.getByPlaceholderText('XXXX-XXXX-…'), { target: { value: KEY } })
    fireEvent.click(screen.getByText('Find backups'))
    await screen.findByText(backupWhen('20261129T101500Z'))
    fireEvent.click(screen.getByLabelText(/Replace: the brain here becomes the backup/))
    fireEvent.click(screen.getByText('Restore…'))
    expect(m.restore).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Replace'))
    await waitFor(() => expect(m.restore).toHaveBeenCalledWith({ key: KEY, id: '20261129T101500Z', mode: 'replace', keep: true }))
    expect(await screen.findByText(/12 added/)).toBeTruthy()
  })
})
