/** The owner's side of a live link (ADR-131): said before it is made, seen while it is out. */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { LiveShare } from '@/lib/api'
import { openLiveShare, refreshLiveShares, resetLiveShares } from '@/lib/liveshare'
import { LiveShareButton, LiveShareHost, LiveSharePill } from './LiveShare'

const h = vi.hoisted(() => ({ paired: false, list: vi.fn(), start: vi.fn(), stop: vi.fn(), remove: vi.fn(), right: vi.fn(), driver: vi.fn(), decide: vi.fn(), log: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    isPairedDevice: () => h.paired,
    api: { ...actual.api, liveShares: h.list, startLiveShare: h.start, stopLiveShare: h.stop, removeLiveViewer: h.remove, setLiveRight: h.right, setLiveDriver: h.driver, decideSuggestion: h.decide, liveLog: h.log },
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
  for (const f of [h.list, h.start, h.stop, h.remove, h.right, h.driver, h.decide, h.log]) f.mockReset()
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

  it('gives a right to a confirmed teammate only, and control only after saying what it means', async () => {
    const on = { team: true, can_type: true, suggestions: [] }
    const ana = { ...viewer('v1', 'Ana', true), member: true }
    const bo = viewer('v2', 'Bo', true)
    h.list.mockResolvedValue({ shares: [share({ ...on, viewers: [ana, bo] })] })
    h.right.mockResolvedValue(share({ ...on, viewers: [{ ...ana, right: 'control' }, bo] }))
    h.driver.mockResolvedValueOnce(share({ ...on, driver: 'v1', viewers: [{ ...ana, right: 'control' }, bo] })).mockResolvedValueOnce(share({ ...on, viewers: [{ ...ana, right: 'control' }, bo] }))
    page()
    fireEvent.click((await screen.findAllByRole('button', { name: 'Shared live · 2 watching' }))[0]!)
    expect(await screen.findByRole('combobox', { name: 'What Ana can do' })).toBeTruthy()
    expect(screen.queryByRole('combobox', { name: 'What Bo can do' })).toBeNull()
    fireEvent.change(screen.getByRole('combobox', { name: 'What Ana can do' }), { target: { value: 'control' } })
    expect(h.right).not.toHaveBeenCalled()
    expect(screen.getByRole('alertdialog').textContent).toMatch(/running commands on this computer/)
    fireEvent.click(screen.getByRole('button', { name: 'Let them control it' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Let Ana drive' }))
    expect(h.right).toHaveBeenCalledWith('sh1', 'v1', 'control')
    fireEvent.click(await screen.findByRole('button', { name: 'Take back' }))
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Take back' })).toBeNull())
    expect(h.driver.mock.calls).toEqual([['sh1', 'v1'], ['sh1', '']])
  })

  it('without a team, or in a session Caprock did not start, there is nothing to give', async () => {
    h.list.mockResolvedValue({ shares: [share({ team: true, can_type: false, viewers: [{ ...viewer('v1', 'Ana', true), member: true }] })] })
    page()
    fireEvent.click((await screen.findAllByRole('button', { name: 'Shared live · 1 watching' }))[0]!)
    expect(await screen.findByText(/Nobody can type here from afar/)).toBeTruthy()
    expect(screen.queryByRole('combobox')).toBeNull()
  })

  it('a suggestion is said on the pill, and sent or not by the owner', async () => {
    const s = { id: 'g1', viewer: 'v1', name: 'Ana', text: 'Try the old name', at: 1 }
    h.list.mockResolvedValue({ shares: [share({ suggestions: [s] })] })
    h.decide.mockResolvedValue(share({ suggestions: [] }))
    h.log.mockResolvedValue({ entries: [{ id: 2, ts: 1, share_id: 'sh1', actor: '', action: 'accepted', target: 'Ana', text: 'Try the old name' }] })
    page()
    await waitFor(() => expect(pill()?.textContent).toBe('Shared live · 0 watching · 1 suggestion'))
    fireEvent.click(pill()!)
    fireEvent.click(await screen.findByRole('button', { name: 'Send to the session' }))
    await waitFor(() => expect(screen.queryByText('Suggested messages')).toBeNull())
    expect(h.decide).toHaveBeenCalledWith('sh1', 'g1', true)
    fireEvent.click(screen.getByRole('button', { name: 'Who did what' }))
    expect(await screen.findByText('You sent Ana’s suggestion: Try the old name')).toBeTruthy()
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
