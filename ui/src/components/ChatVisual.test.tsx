import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

const h = vi.hoisted(() => ({ sessionVisual: vi.fn() }))
vi.mock('@/lib/api', async (orig) => {
  const real = await orig<typeof import('@/lib/api')>()
  return { ...real, api: { ...real.api, sessionVisual: h.sessionVisual } }
})

import { ApiError } from '@/lib/api'
import { ChatVisual, visualDoc } from './ChatVisual'

afterEach(() => {
  cleanup()
  h.sessionVisual.mockReset()
})

describe('visualDoc', () => {
  it('puts the policy and the theme first, after a doctype, and drops a refresh and a base', () => {
    const doc = visualDoc('<!DOCTYPE html><html><head><meta http-equiv="refresh" content="0;url=https://x.test"><base href="https://x.test/"></head><body>hi</body></html>', '--background:#111;', 'dark')
    expect(doc.startsWith('<!DOCTYPE html><meta http-equiv="Content-Security-Policy"')).toBe(true)
    expect(doc).toContain("default-src 'none'; img-src data:")
    expect(doc).toContain(':root{color-scheme:dark;--background:#111;}')
    expect(doc).not.toMatch(/refresh|<base/i)
    expect(visualDoc('<p>x</p>', '', 'light').startsWith('<meta http-equiv="Content-Security-Policy"')).toBe(true)
  })
})

describe('ChatVisual', () => {
  it('shows the page in a frame that runs no script', async () => {
    h.sessionVisual.mockResolvedValue({ file: 's.html', html: '<img src="data:image/jpeg;base64,AA==">', missing: ['gone.png'] })
    render(<ChatVisual sessionId="s1" file="s.html" title="Three styles" />)
    const frame = (await screen.findByTitle('Three styles')) as HTMLIFrameElement
    expect(h.sessionVisual).toHaveBeenCalledWith('s1', 's.html')
    expect(frame.getAttribute('sandbox')).toBe('allow-same-origin')
    expect(frame.getAttribute('srcdoc')).toContain('data:image/jpeg;base64,AA==')
    expect(screen.getByText('One picture is not on that computer any more.')).toBeTruthy()
  })

  it('says so when the page is gone', async () => {
    h.sessionVisual.mockRejectedValue(new ApiError(404, '404', { error: 'gone' }))
    render(<ChatVisual sessionId="s1" file="s.html" title="" />)
    expect(await screen.findByText('s.html: the page is not on that computer any more.')).toBeTruthy()
  })
})
