// 2nd Brain Cloud: when the offer may show, and what its button says.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'

const m = vi.hoisted(() => ({ subscribe: vi.fn(), refresh: vi.fn(), open: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, brainCloudSubscribe: m.subscribe, brainCloudRefresh: m.refresh } }
})
vi.mock('@/lib/nudges', async (orig) => {
  const actual = await orig<typeof import('@/lib/nudges')>()
  return { ...actual, openExternal: m.open }
})

import type { BrainBackupStatus } from '@/lib/api'
import { BRAIN_CLOUD_MIN_MEMORIES, BrainCloudDialog, CHECKOUT_POLL_MS, brainCloudPage, brainCloudShown, subscribeLabel } from './BrainCloudOffer'

const off: BrainBackupStatus = { on: false, pending: false, has_key: false, key_where: {}, server: 'caprock.dev', min_gap_hours: 6 }

describe('brainCloudShown', () => {
  it('shows for a brain of real size with no cloud copy', () => {
    expect(brainCloudShown(BRAIN_CLOUD_MIN_MEMORIES, off, true)).toBe(true)
  })
  it('still shows for a backup switched on without a subscription: nothing uploads until it is paid', () => {
    expect(brainCloudShown(5000, { ...off, on: true, cloud: { active: false, on_sale: true, has_token: false } }, true)).toBe(true)
  })
  it('stays quiet for a small brain, a subscription active or awaited, a key waiting, an answer still running, or nothing read yet', () => {
    expect(brainCloudShown(BRAIN_CLOUD_MIN_MEMORIES - 1, off, true)).toBe(false)
    expect(brainCloudShown(5000, { ...off, cloud: { active: true, on_sale: true, has_token: true } }, true)).toBe(false)
    expect(brainCloudShown(5000, { ...off, cloud: { active: false, waiting: true, on_sale: true, has_token: true } }, true)).toBe(false)
    expect(brainCloudShown(5000, { ...off, pending: true }, true)).toBe(false)
    expect(brainCloudShown(5000, off, false)).toBe(false)
    expect(brainCloudShown(undefined, off, true)).toBe(false)
    expect(brainCloudShown(5000, undefined, true)).toBe(false)
  })
})

describe('subscribeLabel', () => {
  it('names the charge', () => {
    expect(subscribeLabel('month')).toBe('Subscribe · $4 a month')
    expect(subscribeLabel('year')).toBe('Subscribe · $36 a year')
  })
})

describe('brainCloudPage', () => {
  it('carries the count in the fragment only, never a query', () => {
    expect(brainCloudPage(1284)).toBe('https://caprock.dev/brain-cloud/#memories=1284')
    expect(brainCloudPage(undefined)).toBe('https://caprock.dev/brain-cloud/')
    expect(brainCloudPage(0)).toBe('https://caprock.dev/brain-cloud/')
    expect(brainCloudPage(1.5)).toBe('https://caprock.dev/brain-cloud/')
  })
})

describe('Subscribe', () => {
  beforeEach(() => { vi.useFakeTimers(); for (const f of Object.values(m)) f.mockReset() })
  afterEach(() => { cleanup(); vi.useRealTimers() })

  it('opens the payment link in the browser, waits, and says when it is active', async () => {
    const url = 'https://buy.stripe.com/x?client_reference_id=brain-60e05bd1b195af2f94112fa7197a5c88'
    m.subscribe.mockResolvedValue({ url, status: { ...off, cloud: { active: false, waiting: true, on_sale: true, has_token: true } } })
    m.refresh.mockResolvedValueOnce({ ...off, cloud: { active: false, waiting: true, on_sale: true, has_token: true } })
      .mockResolvedValue({ ...off, cloud: { active: true, period: 'year', renews_at: 1827532800, on_sale: true, has_token: true } })
    render(<BrainCloudDialog memories={1284} onClose={() => {}} />)
    // Yearly is the default; Monthly switches the charge the button names.
    fireEvent.click(screen.getByText('Monthly'))
    fireEvent.click(screen.getByText('Subscribe · $4 a month'))
    await act(async () => { await Promise.resolve() })
    expect(m.subscribe).toHaveBeenCalledWith('month')
    expect(m.open).toHaveBeenCalledWith(url)
    expect(screen.getByText(/Waiting for the payment/)).toBeTruthy()
    await act(async () => { vi.advanceTimersByTime(CHECKOUT_POLL_MS); await Promise.resolve() })
    expect(screen.queryByText('2nd Brain Cloud is on.')).toBeNull()
    await act(async () => { vi.advanceTimersByTime(CHECKOUT_POLL_MS); await Promise.resolve() })
    expect(m.refresh).toHaveBeenCalledTimes(2)
    expect(screen.getByText('2nd Brain Cloud is on.')).toBeTruthy()
    // No key yet: the next step is the backup's switch.
    expect(screen.getByText(/Turn on the backup in Settings/)).toBeTruthy()
  })

  it('says why when the link cannot be had, and charges nothing', async () => {
    m.subscribe.mockRejectedValue(new Error('2nd Brain Cloud cannot be bought from caprock.dev yet; nothing was charged'))
    render(<BrainCloudDialog onClose={() => {}} />)
    fireEvent.click(screen.getByText('Subscribe · $36 a year'))
    await act(async () => { await Promise.resolve(); await Promise.resolve() })
    expect(m.open).not.toHaveBeenCalled()
    expect(screen.getByText(/cannot be bought/)).toBeTruthy()
  })

  it('carries the privacy line', () => {
    render(<BrainCloudDialog onClose={() => {}} />)
    expect(screen.getByText(/Stripe knows your email for billing\. The backup server only checks that a subscription is paid; it never records which backups it belongs to\./)).toBeTruthy()
    expect(screen.getByText(/To keep your copies in the cloud and the sync between computers, the subscription must stay paid\. If it ends, sync stops and the cloud copies are kept for at least 30 days, then deleted from the cloud only\./)).toBeTruthy()
  })
})
