import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'

const m = vi.hoisted(() => ({ omi: vi.fn(), start: vi.fn(), flow: vi.fn(), key: vi.fn(), read: vi.fn(), disconnect: vi.fn(), more: vi.fn(), open: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, omi: m.omi, omiStart: m.start, omiFlow: m.flow, omiKey: m.key, omiRead: m.read, omiDisconnect: m.disconnect, omiMore: m.more } }
})
vi.mock('@/lib/nudges', async (orig) => ({ ...(await orig<typeof import('@/lib/nudges')>()), openExternal: m.open }))
import { OmiSetting } from './OmiSetting'

const off = { connected: false, memories: 0, read: 0, skipped: 0, project: 'Omi', host: 'api.omi.me', client_id: 'https://caprock.dev/oauth/omi-client.json',
  more: { on: false, conversations: 0, read: 0, skipped: 0, tasks_open: 0, tasks_done: 0 } }
const on = { ...off, connected: true, auth: 'oauth' as const, memories: 42, last_read_at: Date.now() - 60_000, last_ok_at: Date.now() - 60_000, where: { kind: 'keychain' as const } }

beforeEach(() => {
  vi.clearAllMocks()
  m.omi.mockResolvedValue(off)
  m.start.mockResolvedValue({ auth_url: 'https://api.omi.me/authorize?x=1', flow: 'f1' })
  m.flow.mockResolvedValue({ status: 'pending' })
  m.disconnect.mockResolvedValue({ disconnected: true, removed: 42 })
})

describe('Settings → Apps & alerts → Omi', () => {
  it('is off, says where it calls and what it sends, and connects with one button', async () => {
    render(<OmiSetting />)
    const button = await screen.findByRole('button', { name: 'Connect Omi' })
    expect(screen.getByText(/reads your Omi memories, conversation summaries and to-dos from api\.omi\.me/)).toHaveTextContent(/never writes to Omi/)
    fireEvent.click(button)
    await waitFor(() => expect(m.open).toHaveBeenCalledWith('https://api.omi.me/authorize?x=1'))
    expect(m.start).toHaveBeenCalledWith(true)
    expect(await screen.findByText(/Approve Caprock on Omi’s page/)).toBeVisible()
  })

  it('checks a pasted key before sending it', async () => {
    render(<OmiSetting />)
    fireEvent.click(await screen.findByRole('button', { name: /Paste a key instead/ }))
    fireEvent.change(screen.getByLabelText('Omi MCP key'), { target: { value: 'sk-something' } })
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('not an Omi MCP key')
    expect(m.key).not.toHaveBeenCalled()
  })

  it('shows the count when connected and asks before removing the memories', async () => {
    m.omi.mockResolvedValueOnce(on).mockResolvedValue(off)
    render(<OmiSetting />)
    expect(await screen.findByText('42 memories')).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect' }))
    expect(m.disconnect).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect and remove them' }))
    await waitFor(() => expect(m.disconnect).toHaveBeenCalledWith(true))
    expect(await screen.findByRole('button', { name: 'Connect Omi' })).toBeVisible()
  })

  it('says how many were read and skipped as noise, and that they are kept apart', async () => {
    m.omi.mockResolvedValue({ ...on, read: 1250, skipped: 1208, skipped_by: { short: 900, duplicate: 300, activity: 8 } })
    render(<OmiSetting />)
    const line = await screen.findByText('1,250 read · 1,208 skipped as noise')
    expect(line).toHaveAttribute('title', 'Skipped: 900 too short · 300 said twice · 8 screen activity')
    expect(screen.getByText(/never added to a coding session by itself/)).toHaveTextContent(/Kept apart in the project Omi/)
  })

  it('reads conversations on an older connection only once asked, through Omi when it must allow them', async () => {
    m.omi.mockResolvedValue({ ...on, more: { ...off.more, needs_sign_in: true } })
    render(<OmiSetting />)
    const button = await screen.findByRole('button', { name: 'Also read conversations and to-dos' })
    expect(document.querySelector('[data-omi-sends]')).not.toHaveTextContent(/conversation/)
    fireEvent.click(button)
    await waitFor(() => expect(m.start).toHaveBeenCalledWith(true))
    expect(m.more).not.toHaveBeenCalled()
  })

  it('switches them on at once for a key, and off only after asking what to keep', async () => {
    const both = { ...on, auth: 'key' as const, more: { on: true, conversations: 12, read: 30, skipped: 18, tasks_open: 3, tasks_done: 1 } }
    m.omi.mockResolvedValue({ ...on, auth: 'key' })
    m.more.mockResolvedValueOnce(both).mockResolvedValue({ ...on, auth: 'key' })
    render(<OmiSetting />)
    fireEvent.click(await screen.findByRole('button', { name: 'Also read conversations and to-dos' }))
    await waitFor(() => expect(m.more).toHaveBeenCalledWith(true, false))
    expect(await screen.findByText(/12 conversations \(18 more skipped as noise\) · 3 open to-dos/)).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Stop reading these' }))
    expect(m.more).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: 'Stop and remove them' }))
    await waitFor(() => expect(m.more).toHaveBeenLastCalledWith(false, true))
  })
})
