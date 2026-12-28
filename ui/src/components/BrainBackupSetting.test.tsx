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
  refresh: vi.fn(),
  subscribe: vi.fn(),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api, brainBackup: m.status, brainBackupOn: m.on, brainBackupConfirm: m.confirm, brainBackupOff: m.off,
      brainBackupList: m.list, brainBackupRestore: m.restore, brainBackupDelete: m.del, brainCloudRefresh: m.refresh, brainCloudSubscribe: m.subscribe,
    },
  }
})

import type { BrainBackupStatus } from '@/lib/api'
import { BrainBackupSetting, backupDisclosure, backupWhen, cloudLine } from './BrainBackupSetting'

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
    expect(backupDisclosure('caprock.dev', 6)).toMatch(/Sync and cloud copies work while you're subscribed\. If you cancel, your copies stay in the cloud for at least 30 days\./)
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

  it('names the subscription, its renewal and where billing is managed', async () => {
    m.status.mockResolvedValue(st({ on: true, has_key: true, last_at: Date.now() - 60_000, last_size: 2048,
      cloud: { active: true, status: 'active', period: 'year', renews_at: 1827532800, manage_url: 'https://billing.stripe.com/p/login/x', on_sale: true, has_token: true, sync_at: Date.now() - 120_000, sync_computers: 1 } }))
    render(<BrainBackupSetting />)
    expect(await screen.findByText('2nd Brain Cloud · yearly · renews 30 Nov 2027')).toBeTruthy()
    expect((screen.getByText('Manage billing') as HTMLAnchorElement).href).toBe('https://billing.stripe.com/p/login/x')
    expect(screen.getByText(/with 1 other computer\./)).toBeTruthy()
    expect(screen.getByText('Back up now')).toBeTruthy()
  })

  it('points to the receipt when there is no billing page', async () => {
    m.status.mockResolvedValue(st({ on: true, has_key: true, cloud: { active: true, period: 'month', renews_at: 1827532800, on_sale: true, has_token: true } }))
    render(<BrainBackupSetting />)
    expect(await screen.findByText(/Stripe’s receipt email/)).toBeTruthy()
    expect(screen.queryByText('Manage billing')).toBeNull()
  })

  it('shows the offer instead of uploading when not subscribed', async () => {
    m.status.mockResolvedValue(st({ on: true, has_key: true, cloud: { active: false, on_sale: true, has_token: false } }))
    render(<BrainBackupSetting />)
    expect(await screen.findByText('Subscribe…')).toBeTruthy()
    expect(screen.getByText(/Nothing is uploaded until it is active/)).toBeTruthy()
    expect(screen.queryByText('Back up now')).toBeNull()
    expect(screen.queryByText(/No backup yet/)).toBeNull()
    // Restore stays.
    expect(screen.getByText('Restore 2nd Brain from the cloud…')).toBeTruthy()
  })

  describe('opened by a Subscribe link on caprock.dev', () => {
    const cloud = { active: false, on_sale: true, has_token: false }
    afterEach(() => { location.hash = '' })

    it.each([['month', 'Subscribe · $4 a month'], ['year', 'Subscribe · $36 a year']])('opens the dialog on %s, once, and asks for nothing', async (period, label) => {
      location.hash = `#/settings/brain/subscribe-${period}`
      m.status.mockResolvedValue(st({ cloud }))
      render(<BrainBackupSetting />)
      expect(await screen.findByRole('button', { name: label })).toBeTruthy()
      expect(location.hash).toBe('#/settings/brain')
      expect(m.subscribe).not.toHaveBeenCalled()
      fireEvent.click(screen.getAllByRole('button', { name: 'Close' }).at(-1)!)
      await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    })

    it.each([['active', { ...cloud, active: true, period: 'year' as const }], ['waiting for a payment', { ...cloud, waiting: true }]])('shows the setting alone when %s', async (_, c) => {
      location.hash = '#/settings/brain/subscribe-year'
      m.status.mockResolvedValue(st({ cloud: c }))
      render(<BrainBackupSetting />)
      await screen.findByLabelText(/Back up 2nd Brain to the cloud/)
      await waitFor(() => expect(location.hash).toBe('#/settings/brain'))
      expect(screen.queryByRole('dialog')).toBeNull()
    })
  })

  it('says how long ended copies stay', async () => {
    m.status.mockResolvedValue(st({ on: true, has_key: true, cloud: { active: false, status: 'canceled', ended_at: 1824940800, restore_until: 1832716800, restore_promised_until: 1827532800, on_sale: true, has_token: true } }))
    render(<BrainBackupSetting />)
    // The promised date (ended_at + 30 days), never the server's own 90-day restore_until.
    expect(await screen.findByText(/2nd Brain Cloud ended\. Sync stopped; your cloud copies stay until at least 30 Nov 2027\. Subscribe again to keep them\. This computer keeps everything\./)).toBeTruthy()
    expect(screen.queryByText(/2028/)).toBeNull()
  })

  it('reads a cancelled or failing subscription', () => {
    expect(cloudLine({ active: true, period: 'year', renews_at: 1827532800, cancel_at_period_end: true, on_sale: true, has_token: true })).toBe('2nd Brain Cloud · yearly · ends 30 Nov 2027')
    expect(cloudLine({ active: true, status: 'past_due', period: 'month', renews_at: 1827532800, on_sale: true, has_token: true })).toBe('2nd Brain Cloud · monthly · payment failed, Stripe retries')
  })
})
