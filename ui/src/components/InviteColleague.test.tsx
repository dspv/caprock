/**
 * Send Caprock to a colleague: Settings and the share sheet copy the same
 * message with the full `?ref=invite` link, offer Share… only where the
 * operating system's share menu exists and hand it the same words, and never
 * call the network themselves.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { INVITE_MESSAGE, INVITE_SHOWN, INVITE_URL, canShareText } from '@/lib/invite'
import { InviteSetting, InviteSheetRow } from './InviteColleague'

const nav = navigator as unknown as Record<string, unknown>
const orig = { share: nav.share, canShare: nav.canShare, clipboard: Object.getOwnPropertyDescriptor(navigator, 'clipboard') }
let written: string[]
let fetchSpy: ReturnType<typeof vi.fn>

beforeEach(() => {
  written = []
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: vi.fn(async (t: string) => { written.push(t) }) } })
  fetchSpy = vi.fn(() => Promise.reject(new Error('no network here')))
  vi.stubGlobal('fetch', fetchSpy)
})
afterEach(() => {
  nav.share = orig.share
  nav.canShare = orig.canShare
  if (orig.clipboard) Object.defineProperty(navigator, 'clipboard', orig.clipboard)
  else delete nav.clipboard
  vi.unstubAllGlobals()
})

describe('the invite message', () => {
  it('carries only ref=invite and ends with the full link', () => {
    const u = new URL(INVITE_URL)
    expect(u.origin).toBe('https://caprock.dev')
    expect([...u.searchParams.keys()]).toEqual(['ref'])
    expect(u.searchParams.get('ref')).toBe('invite')
    expect(INVITE_MESSAGE.endsWith(` ${INVITE_URL}`)).toBe(true)
    expect(INVITE_SHOWN).toBe(INVITE_MESSAGE.replace('https://', ''))
  })

  it('finds the share menu only where navigator.share exists and takes words', () => {
    nav.share = undefined
    expect(canShareText()).toBe(false)
    nav.share = async () => {}
    nav.canShare = () => false
    expect(canShareText()).toBe(false)
    nav.canShare = undefined
    expect(canShareText()).toBe(true)
    nav.canShare = (d: { text?: string }) => d.text === INVITE_MESSAGE
    expect(canShareText()).toBe(true)
  })
})

describe('InviteSetting', () => {
  it('copies exactly the message with the full link, and offers no Share… without a share menu', async () => {
    nav.share = undefined
    render(<InviteSetting />)
    expect(screen.getByText('Send Caprock to a colleague')).toBeTruthy()
    expect(document.querySelector('[data-invite-message]')?.textContent).toBe(INVITE_SHOWN)
    expect(screen.getByText('Copies to your clipboard. Caprock sends nothing.')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Share…' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Copy link and message' }))
    await waitFor(() => expect(written).toEqual([INVITE_MESSAGE]))
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeTruthy()
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('hands the share menu the same words, alone', async () => {
    const shared: unknown[] = []
    nav.canShare = () => true
    nav.share = async (p: unknown) => { shared.push(p) }
    render(<InviteSetting />)
    fireEvent.click(screen.getByRole('button', { name: 'Share…' }))
    await waitFor(() => expect(shared).toEqual([{ text: INVITE_MESSAGE }]))
    expect(written).toEqual([])
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('copies instead when the share menu fails, and not when it is closed', async () => {
    nav.canShare = () => true
    const closed = vi.fn(async () => { throw new DOMException('closed', 'AbortError') })
    nav.share = closed
    const { unmount } = render(<InviteSetting />)
    fireEvent.click(screen.getByRole('button', { name: 'Share…' }))
    await waitFor(() => expect(closed).toHaveBeenCalledTimes(1))
    await new Promise((r) => setTimeout(r, 0))
    expect(written).toEqual([])
    unmount()
    nav.share = async () => { throw new DOMException('no', 'NotAllowedError') }
    render(<InviteSetting />)
    fireEvent.click(screen.getByRole('button', { name: 'Share…' }))
    await waitFor(() => expect(written).toEqual([INVITE_MESSAGE]))
  })
})

describe('InviteSheetRow', () => {
  it('copies the message where there is no share menu', async () => {
    nav.share = undefined
    render(<InviteSheetRow />)
    expect(screen.getByText('Know someone who runs agents?')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Send Caprock to a colleague' }))
    await waitFor(() => expect(written).toEqual([INVITE_MESSAGE]))
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('opens the share menu with the same words where there is one', async () => {
    const shared: unknown[] = []
    nav.canShare = () => true
    nav.share = async (p: unknown) => { shared.push(p) }
    render(<InviteSheetRow />)
    fireEvent.click(screen.getByRole('button', { name: 'Send Caprock to a colleague' }))
    await waitFor(() => expect(shared).toEqual([{ text: INVITE_MESSAGE }]))
    expect(written).toEqual([])
    expect(fetchSpy).not.toHaveBeenCalled()
  })
})
