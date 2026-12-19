import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({ pocket: vi.fn(), key: vi.fn(), read: vi.fn(), disconnect: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, pocket: m.pocket, pocketKey: m.key, pocketRead: m.read, pocketDisconnect: m.disconnect } }
})
import { PocketSetting } from './PocketSetting'

const off = { connected: false, memories: 0, read: 0, skipped: 0, project: 'Pocket', host: 'public.heypocketai.com' }
const on = { ...off, connected: true, memories: 42, hint: 'pk_liv…a1a1', last_read_at: Date.now() - 60_000, last_ok_at: Date.now() - 60_000, where: { kind: 'keychain' as const } }

beforeEach(() => {
  vi.clearAllMocks()
  m.pocket.mockResolvedValue(off)
  m.disconnect.mockResolvedValue({ disconnected: true, removed: 42 })
})

describe('Settings → Apps & alerts → Pocket', () => {
  it('is off, says where it calls and what it sends, and where the key is made', async () => {
    render(<PocketSetting />)
    expect(await screen.findByLabelText('Pocket API key')).toBeVisible()
    expect(screen.getByText(/Settings → Developer → API Keys/)).toBeVisible()
    const sends = document.querySelector('[data-pocket-sends]')
    expect(sends).toHaveTextContent(/from public\.heypocketai\.com/)
    expect(sends).toHaveTextContent(/never asks for a transcript, never writes to Pocket/)
    expect(sends).toHaveTextContent(/does not copy them to your other computers or the cloud backup/)
  })

  it('checks a pasted key before sending it, and connects with one Pocket takes', async () => {
    m.key.mockResolvedValue(on)
    render(<PocketSetting />)
    fireEvent.change(await screen.findByLabelText('Pocket API key'), { target: { value: 'omi_mcp_something' } })
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('not a Pocket API key')
    expect(m.key).not.toHaveBeenCalled()
    fireEvent.change(screen.getByLabelText('Pocket API key'), { target: { value: 'pk_live_abcdefghijkl' } })
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }))
    await waitFor(() => expect(m.key).toHaveBeenCalledWith('pk_live_abcdefghijkl'))
    expect(await screen.findByText('42 recordings')).toBeVisible()
  })

  it('shows the counts when connected, kept apart, and asks before removing them', async () => {
    m.pocket.mockResolvedValueOnce({ ...on, read: 60, skipped: 18, skipped_by: { short: 18 } }).mockResolvedValue(off)
    render(<PocketSetting />)
    expect(await screen.findByText('42 recordings')).toBeVisible()
    expect(screen.getByText('60 read · 18 skipped as noise')).toHaveAttribute('title', 'Skipped: 18 too short')
    expect(screen.getByText(/never added to a coding session by itself/)).toHaveTextContent(/Kept apart in the project Pocket/)
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect' }))
    expect(m.disconnect).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect and remove them' }))
    await waitFor(() => expect(m.disconnect).toHaveBeenCalledWith(true))
    expect(await screen.findByLabelText('Pocket API key')).toBeVisible()
  })

  it('asks for a new key when Pocket refuses the one kept', async () => {
    m.pocket.mockResolvedValue({ ...on, key_refused: true, last_error: 'Pocket no longer accepts this key: paste a new one.' })
    render(<PocketSetting />)
    expect(await screen.findByText(/paste a new one/)).toBeVisible()
    expect(screen.getByText('Needs you')).toBeVisible()
    expect(screen.getByLabelText('Pocket API key')).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Read now' })).toBeNull()
  })
})
