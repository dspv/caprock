import { afterEach, describe, expect, it, vi } from 'vitest'
import { installExternalLinks, isExternalLink } from './externalLinks'
import { shellWindow } from './appmode'

const link = (href: string, target = '') => {
  const a = document.createElement('a')
  a.setAttribute('href', href)
  if (target) a.target = target
  return a
}

describe('external links in the app', () => {
  it('sends a new-window link or another origin to the browser', () => {
    expect(isExternalLink(link('https://github.com/dspv/caprock/releases/latest', '_blank'), 'http://127.0.0.1:4173')).toBe(true)
    expect(isExternalLink(link('https://caprock.dev/changelog'), 'http://127.0.0.1:4173')).toBe(true)
    expect(isExternalLink(link('mailto:hi@caprock.dev'), 'http://127.0.0.1:4173')).toBe(true)
  })
  it('keeps the dashboard own routes and odd schemes in the page', () => {
    expect(isExternalLink(link('#/history'), 'http://127.0.0.1:4173')).toBe(false)
    expect(isExternalLink(link('/v1/export'), 'http://127.0.0.1:4173')).toBe(false)
    expect(isExternalLink(link('javascript:void(0)', '_blank'), 'http://127.0.0.1:4173')).toBe(false)
  })
})

// 2026-12-28: a Windows user could open no link in a session running on
// another computer. Such a session is a frame of the app, with a document of
// its own that the window's handler never sees.
describe('a link in a frame of the app (another computer\'s session)', () => {
  const real = window.parent
  const around = (w: unknown) => Object.defineProperty(window, 'parent', { value: w, configurable: true })
  afterEach(() => {
    around(real)
    delete (window as unknown as Record<string, unknown>).__TAURI_INTERNALS__
    document.body.replaceChildren()
  })

  it('opens through the window around it, whether or not the frame has a bridge of its own', () => {
    const invoke = vi.fn(() => Promise.resolve())
    const own = vi.fn(() => new Promise(() => {}))
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    around({ location: { origin: location.origin }, __TAURI_INTERNALS__: { invoke } })
    for (const bridged of [false, true]) {
      if (bridged) (window as unknown as Record<string, unknown>).__TAURI_INTERNALS__ = { invoke: own }
      invoke.mockClear()
      const stop = installExternalLinks()
      const a = link('https://example.com/doc', '_blank')
      document.body.append(a)
      const click = new MouseEvent('click', { bubbles: true, cancelable: true })
      a.dispatchEvent(click)
      stop()
      expect(click.defaultPrevented).toBe(true)
      expect(invoke).toHaveBeenCalledWith('open_external', { url: 'https://example.com/doc' })
    }
    expect(own).not.toHaveBeenCalled()
    expect(open).not.toHaveBeenCalled()
    open.mockRestore()
  })

  it('is the browser\'s own on a page that is not the app', () => {
    expect(shellWindow()).toBeNull()
    around({ get location(): never { throw new DOMException('cross-origin', 'SecurityError') } })
    expect(shellWindow()).toBeNull()
    around({ location: { origin: 'https://elsewhere.example' }, __TAURI_INTERNALS__: {} })
    expect(shellWindow()).toBeNull()
  })
})
