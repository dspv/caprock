import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({ brainSync: vi.fn(), settings: vi.fn(), saveSettings: vi.fn(), setBrainHome: vi.fn(), brainSyncNow: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, ...m } }
})

const mm = vi.hoisted(() => ({ setBrainShare: vi.fn() }))
vi.mock('@/lib/machines', async (orig) => {
  const actual = await orig<typeof import('@/lib/machines')>()
  return { ...actual, machinesApi: { ...actual.machinesApi, ...mm } }
})

import type { BrainSyncStatus } from '@/lib/api'
import { BrainShareLine, BrainShareToggle, brainShareLine, brainShareProblems } from './BrainShare'

const base: BrainSyncStatus = { on: true, self: { id: 'a', name: 'PC1' }, homes: [], readers: [] }
const now = 1_800_000_000_000

describe('One 2nd Brain across computers', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('names the home on a reader, and says when it is offline', () => {
    expect(brainShareLine({ ...base, home: { device: 'd', name: 'MacBook', last_heard: now - 120_000, stale: false, memories: 3, picked: false } }, now))
      .toBe('Home: MacBook · synced 2m ago')
    expect(brainShareLine({ ...base, home: { device: 'd', name: 'MacBook', last_heard: now - 3 * 3600_000, stale: true, memories: 3, picked: false } }, now))
      .toBe("Home: MacBook · offline, answering from this computer's copy (synced 3h ago)")
    expect(brainShareLine({ ...base, home: { device: 'd', name: 'MacBook', stale: true, memories: 0, picked: false } }, now))
      .toContain('not reached yet')
  })

  it('names the computers the home learns from, and nothing when off or alone', () => {
    const readers: BrainSyncStatus['readers'] = [
      { machine: 'm1', name: 'PC1', state: 'sharing', sent: 1, taken: 2 },
      { machine: 'm2', name: 'server', state: 'sharing', sent: 0, taken: 0 },
      { machine: 'm3', name: 'old box', state: 'old', sent: 0, taken: 0 },
    ]
    expect(brainShareLine({ ...base, readers }, now)).toBe('Also learning from: PC1, server')
    expect(brainShareLine({ ...base, on: false, readers }, now)).toBe('')
    expect(brainShareLine(base, now)).toBe('')
  })

  it('says which computer nothing moves with, and why', () => {
    const r = (name: string, state: BrainSyncStatus['readers'][number]['state'], more = {}) => ({ machine: name, name, state, sent: 0, taken: 0, ...more })
    const got = brainShareProblems({ ...base, readers: [
      r('PC1', 'sharing'), r('mini', 'other_home', { home_name: 'Mac · Chrome' }), r('box', 'old'), r('server', 'off'),
      r('asleep', 'offline', { last_ok: now - 3600_000 }), r('gone', 'offline', { last_ok: now - 5 * 86_400_000 }),
    ] }, now)
    expect(got.map((l) => l.split(' ')[0])).toEqual(['mini', 'box', 'server', 'gone'])
    expect(got[0]).toContain('Mac · Chrome')
    expect(got[3]).toBe('gone is offline. Last synced 5d ago.')
    expect(brainShareProblems({ ...base, on: false, readers: [r('box', 'old')] }, now)).toEqual([])
  })

  it('shares with a linked computer only once it is ticked', async () => {
    const readers: BrainSyncStatus['readers'] = [
      { machine: 'm1', name: 'PC1', state: 'sharing', sent: 1, taken: 2 },
      { machine: 'm2', name: 'stand', state: 'not_shared', sent: 0, taken: 0 },
    ]
    m.settings.mockResolvedValue({ brain_share: true })
    m.brainSync.mockResolvedValue({ ...base, readers })
    m.brainSyncNow.mockResolvedValue(base)
    mm.setBrainShare.mockResolvedValue({})
    render(<BrainShareToggle />)
    const stand = await screen.findByRole<HTMLInputElement>('checkbox', { name: 'stand' })
    expect(stand.checked).toBe(false)
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'PC1' }).checked).toBe(true)
    expect(brainShareProblems({ ...base, readers }, now)).toEqual([])
    fireEvent.click(stand)
    await waitFor(() => expect(mm.setBrainShare).toHaveBeenCalledWith('m2', true))
    await waitFor(() => expect(m.brainSyncNow).toHaveBeenCalled())
    fireEvent.click(screen.getByRole('checkbox', { name: 'PC1' }))
    await waitFor(() => expect(mm.setBrainShare).toHaveBeenCalledWith('m1', false))
  })

  it('says that sharing from before the choice waits for it', async () => {
    m.brainSync.mockResolvedValue({ ...base, readers: [{ machine: 'm1', name: 'PC1', state: 'paused', sent: 0, taken: 0 }] })
    render(<BrainShareLine />)
    await waitFor(() => expect(document.querySelector('[data-brain-share-paused]')?.textContent).toMatch(/with PC1 is paused.*Tick the ones that are yours/))
    cleanup()
    m.settings.mockResolvedValue({ brain_share: true })
    render(<BrainShareToggle />)
    expect((await screen.findByRole<HTMLInputElement>('checkbox', { name: 'PC1' })).checked).toBe(false)
  })

  it('draws the line on the 2nd Brain screen', async () => {
    m.brainSync.mockResolvedValue({ ...base, home: { device: 'd', name: 'MacBook', last_heard: Date.now(), stale: false, memories: 1, picked: false } })
    render(<BrainShareLine />)
    await waitFor(() => expect(document.querySelector('[data-brain-share-line]')?.textContent).toMatch(/^Home: MacBook · synced/))
  })

  it('switches sharing in Settings, saying what moves, and picks the home when several reach this computer', async () => {
    m.settings.mockResolvedValue({ brain_share: true })
    m.saveSettings.mockResolvedValue({})
    m.setBrainHome.mockResolvedValue(base)
    m.brainSync.mockResolvedValue({ ...base, homes: [{ device: 'book', name: 'MacBook' }, { device: 'mini', name: 'Mac mini' }] })
    render(<BrainShareToggle />)
    const toggle = await screen.findByRole('checkbox', { name: /One 2nd Brain across my computers/ })
    expect(document.body.textContent).toMatch(/end-to-end encrypted link and nowhere else/)
    expect(document.body.textContent).toMatch(/labelled Personal/)
    fireEvent.click(toggle)
    await waitFor(() => expect(m.saveSettings).toHaveBeenCalledWith({ brain_share: false }))
    fireEvent.click(toggle)
    const pick = await screen.findByRole('combobox')
    fireEvent.change(pick, { target: { value: 'mini' } })
    await waitFor(() => expect(m.setBrainHome).toHaveBeenCalledWith('mini'))
  })
})
