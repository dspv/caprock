/**
 * Settings → Apps & alerts → Caprock Mail: since 2026-12-10 (ADR-057) the one way from
 * Caprock to Mail, which opens Mail outside Caprock's window.
 */
import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { CaprockMailSetting } from './CaprockMailSetting'

afterEach(() => {
  vi.restoreAllMocks()
  delete (window as unknown as { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__
})

describe('CaprockMailSetting', () => {
  it('opens Mail alone in a browser window of its own', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    render(<CaprockMailSetting />)
    fireEvent.click(screen.getByRole('button', { name: 'Open Caprock Mail' }))
    expect(open).toHaveBeenCalledWith(`${location.origin}/?mail=1`, 'caprock-mail', expect.any(String))
  })

  it('asks the desktop app for the installed Caprock Mail first', async () => {
    const calls: string[] = []
    ;(window as unknown as { __TAURI_INTERNALS__: unknown }).__TAURI_INTERNALS__ = {
      invoke: async (c: string) => { calls.push(c); return c === 'open_mail_app' },
    }
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    render(<CaprockMailSetting />)
    fireEvent.click(screen.getByRole('button', { name: 'Open Caprock Mail' }))
    await vi.waitFor(() => expect(calls).toEqual(['open_mail_app']))
    expect(open).not.toHaveBeenCalled()
  })
})
