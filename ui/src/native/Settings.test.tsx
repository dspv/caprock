import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'

vi.mock('@/lib/api', () => ({ api: { pairMe: vi.fn(async () => ({ role: 'controller' })), pairForgetMe: vi.fn() } }))
vi.mock('@/remote/boot', () => ({
  currentChannel: () => ({ state: 'open' }),
  currentMachine: () => ({ id: 'm1', name: 'Studio Mac' }),
  forgetMachine: vi.fn(),
  machines: () => [],
}))
vi.mock('./keychain', () => ({ keepPairing: vi.fn(), lockWanted: vi.fn(async () => false), setLockWanted: vi.fn(), wipePairing: vi.fn() }))
vi.mock('./lock', () => ({ lockKind: vi.fn(async () => ({ name: 'Face ID', available: true })), unlock: vi.fn() }))

import AppSettings, { LEARNS_LINE } from './Settings'
import { learnFromEdit, learnedCount, resetLearnedMemo } from '@/lib/dictationLearn'

describe("the iOS app's Settings, Voice", () => {
  beforeEach(() => {
    localStorage.clear()
    resetLearnedMemo()
  })

  it('says what dictation learns, and forgets the learned words on a tap', () => {
    learnFromEdit('check the cap rock dashboard', 'check the Caprock dashboard')
    learnFromEdit('ask clod to look', 'ask Claude to look')
    render(<AppSettings demo={false} onClose={() => {}} />)
    expect(screen.getByText(LEARNS_LINE)).toBeTruthy()
    expect(screen.getByText('2 from your corrections')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Forget' }))
    expect(learnedCount()).toBe(0)
    expect(screen.getByText('None yet')).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Forget' }) as HTMLButtonElement).disabled).toBe(true)
  })
})
