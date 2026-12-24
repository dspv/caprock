/** The owner's side of a live link (ADR-131): said before it is made, seen while it is out. */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { LiveShare } from '@/lib/api'
import { openLiveShare, refreshLiveShares, resetLiveShares } from '@/lib/liveshare'
import { LiveShareButton, LiveShareHost, LiveSharePill } from './LiveShare'

const h = vi.hoisted(() => ({ paired: false, list: vi.fn(), start: vi.fn(), stop: vi.fn(), remove: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    isPairedDevice: () => h.paired,
    api: { ...actual.api, liveShares: h.list, startLiveShare: h.start, stopLiveShare: h.stop, removeLiveViewer: h.remove },
  }
})
vi.mock('@/lib/live', async (orig) => ({ ...(await orig<typeof import('@/lib/live')>()), live: { onFrame: () => () => {} } }))

const viewer = (id: string, name: string, watching: boolean) => ({ id, name, watching, joined_at: '2026-12-24T10:00:00Z', last_seen: '2026-12-24T10:00:00Z' })
const share = (o: Partial<LiveShare> = {}): LiveShare => ({
  id: 'sh1', session_id: 's1', title: 'Fix the build', link: 'https://m.example/#/watch?old', created_at: '2026-12-24T10:00:00Z', expires_at: '2026-12-25T10:00:00Z',
  cost: false, history: true, status: 'online', viewers: [], ...o,
})
const page = () => render(<><LiveShareButton session={{ id: 's1', title: 'Fix the build' }} /><LiveSharePill /><LiveShareHost /></>)
const pill = () => document.querySelector('[data-live-share-pill]')

beforeEach(() => {
  h.paired = false
  for (const f of [h.list, h.start, h.stop, h.remove]) f.mockReset()
  h.list.mockResolvedValue({ shares: [] })
  resetLiveShares()
})
afterEach(cleanup)

describe('Share live view', () => {
  it('says what leaves the computer, and shares only on Make the link', async () => {
    h.start.mockResolvedValue(share())
    page()
    expect(pill()).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Share live view…' }))
    const sheet = await screen.findByRole('dialog', { name: 'Share live view' })
    expect(sheet.textContent).toMatch(/can’t type, answer or change anything/)
    expect(sheet.textContent).toMatch(/can’t recognise all of them/)
    expect(h.start).not.toHaveBeenCalled()
    expect(screen.getByRole('combobox')).toHaveProperty('value', '24')
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '4' } })
    fireEvent.click(screen.getByLabelText('Include what was said before now'))
    fireEvent.click(screen.getByRole('button', { name: 'Make the link' }))
    await screen.findByLabelText('The link')
    expect(h.start).toHaveBeenCalledWith('s1', { hours: 4, history: false, cost: false })
    expect(pill()?.textContent).toBe('Shared live · 0 watching')
  })

  it('lists who watches, removes one with a new link, and stops', async () => {
    h.list.mockResolvedValue({ shares: [share({ viewers: [viewer('v1', 'Ana', true), viewer('v2', 'Li', false)] })] })
    h.remove.mockResolvedValue(share({ link: 'https://m.example/#/watch?new', viewers: [viewer('v2', 'Li', false)] }))
    h.stop.mockResolvedValue(undefined)
    page()
    fireEvent.click((await screen.findAllByRole('button', { name: 'Shared live · 1 watching' }))[0]!)
    expect(await screen.findByText('Ana')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Remove Ana' }))
    await waitFor(() => expect(screen.getByLabelText('The link')).toHaveProperty('value', 'https://m.example/#/watch?new'))
    expect(h.remove).toHaveBeenCalledWith('sh1', 'v1')
    expect(screen.getByText(/Ana can’t watch any more/)).toBeTruthy()
    h.list.mockResolvedValue({ shares: [] })
    fireEvent.click(screen.getByRole('button', { name: 'Stop sharing' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(h.stop).toHaveBeenCalledWith('sh1')
    expect(pill()).toBeNull()
  })

  it('a failure is said and nothing is shown as shared', async () => {
    h.start.mockRejectedValue(new Error('the daemon is not serving'))
    page()
    act(() => openLiveShare({ id: 's1', title: '' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Make the link' }))
    expect((await screen.findByRole('alert')).textContent).toMatch(/not serving/)
    expect(pill()).toBeNull()
  })

  it('is not offered on a phone', async () => {
    h.paired = true
    h.list.mockResolvedValue({ shares: [share()] })
    page()
    await act(() => refreshLiveShares())
    expect(screen.queryByRole('button')).toBeNull()
  })
})
