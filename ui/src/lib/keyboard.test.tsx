import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render } from '@testing-library/react'

const kb = vi.hoisted(() => ({ hide: vi.fn(async () => {}), bar: vi.fn(async (_o: { isVisible: boolean }) => {}) }))
vi.mock('@capacitor/keyboard', () => ({ Keyboard: { hide: kb.hide, setAccessoryBarVisible: kb.bar } }))

import { hideKeyboard, isTypingField } from './keyboard'
import { showAccessoryBar } from '@/native/keyboard'
import { useFillViewport } from './phone'

function native(on: boolean) {
  const w = window as unknown as { Capacitor?: unknown }
  if (on) w.Capacitor = { isNativePlatform: () => true, getPlatform: () => 'ios' }
  else delete w.Capacitor
}

describe('hideKeyboard', () => {
  afterEach(() => {
    native(false)
    kb.hide.mockClear()
    document.body.innerHTML = ''
  })

  it('on a web page, the field loses the focus and no plugin is asked', async () => {
    const f = document.body.appendChild(document.createElement('textarea'))
    f.focus()
    hideKeyboard()
    expect(document.activeElement).not.toBe(f)
    await new Promise((r) => setTimeout(r, 0))
    expect(kb.hide).not.toHaveBeenCalled()
  })

  it('in the iOS app, Keyboard.hide() as well', async () => {
    native(true)
    const f = document.body.appendChild(document.createElement('input'))
    f.focus()
    hideKeyboard(f)
    await vi.waitFor(() => expect(kb.hide).toHaveBeenCalledTimes(1))
    expect(document.activeElement).not.toBe(f)
  })

  it('the app brings back the bar with Done', async () => {
    await showAccessoryBar()
    expect(kb.bar).toHaveBeenCalledWith({ isVisible: true })
  })

  it('a field is a typing field; a button or a read-only one is not', () => {
    expect(isTypingField(document.createElement('textarea'))).toBe(true)
    const ro = document.createElement('textarea')
    ro.readOnly = true
    expect(isTypingField(ro)).toBe(false)
    const b = document.createElement('input')
    b.type = 'checkbox'
    expect(isTypingField(b)).toBe(false)
    expect(isTypingField(document.createElement('button'))).toBe(false)
  })
})

function Fill({ gap = 0, pin = false }: { gap?: number; pin?: boolean }) {
  const ref = useFillViewport<HTMLDivElement>(true, gap, false, pin)
  return <div ref={ref} data-fill />
}

/**
 * A page jsdom cannot lay out, laid out by hand: `above` px of page over the
 * element, the element as tall as its style says, `under` px of page below
 * it, in a screen `screen` px tall. Only the element and the document report
 * sizes.
 */
function laidOut(screen: number, layout: { above: number; under: number }) {
  const fill = () => document.querySelector<HTMLElement>('[data-fill]')
  const height = () => parseFloat(fill()?.style.height ?? '') || 0
  const real = HTMLElement.prototype.getBoundingClientRect
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    if (!this.hasAttribute('data-fill')) return real.call(this)
    const top = layout.above - window.scrollY
    return { top, bottom: top + height(), left: 0, right: 390, width: 390, height: height(), x: 0, y: top, toJSON: () => ({}) } as DOMRect
  })
  const doc = document.scrollingElement ?? document.documentElement
  Object.defineProperty(doc, 'scrollHeight', { configurable: true, get: () => Math.max(screen, layout.above + height() + layout.under) })
  Object.defineProperty(doc, 'clientHeight', { configurable: true, get: () => screen })
  return () => {
    delete (doc as unknown as Record<string, unknown>).scrollHeight
    delete (doc as unknown as Record<string, unknown>).clientHeight
  }
}

describe('useFillViewport', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  const viewport = (height: number, offsetTop: number) => {
    const vv = Object.assign(new EventTarget(), { height, offsetTop, width: 390, pageTop: offsetTop, pageLeft: 0, offsetLeft: 0, scale: 1 })
    vi.stubGlobal('visualViewport', vv)
    return vv
  }

  it('reaches the bottom of what is visible, the visual viewport\'s pan counted', () => {
    viewport(500, 0)
    const { container } = render(<Fill />)
    const el = container.querySelector('[data-fill]') as HTMLElement
    expect(el.style.height).toBe('500px')
    cleanup()
    // iOS Safari with the keyboard up: the visual viewport panned 120px down.
    viewport(400, 120)
    const again = render(<Fill />).container.querySelector('[data-fill]') as HTMLElement
    expect(again.style.height).toBe('520px')
  })

  it('pinned, the page never scrolls past it: what lies under it comes off, wherever its top moves', async () => {
    // Owner, 2026-12-25, on the iPhone app: a 95 px switcher above the chat,
    // the shell's 12 px padding under it; scrolled to the end, the field sat
    // above the bottom with empty page below.
    viewport(844, 0)
    const layout = { above: 95, under: 12 }
    const restore = laidOut(844, layout)
    try {
      const view = render(<Fill pin />)
      const el = view.container.querySelector('[data-fill]') as HTMLElement
      const doc = document.scrollingElement ?? document.documentElement
      expect(el.style.height).toBe(`${844 - 95 - 12}px`)
      // The body's bottom inset and the shell's screen-tall minimum go while it is pinned (tokens.css).
      expect(document.documentElement.hasAttribute('data-pinned')).toBe(true)
      expect(doc.scrollHeight, 'the page is the screen').toBe(844)
      // The switcher goes (a node leaves the page above the element): the
      // element moves up and nothing it was watching changed size.
      layout.above = 0
      document.body.prepend(document.createElement('div'))
      await vi.waitFor(() => expect(el.style.height).toBe(`${844 - 12}px`))
      // And comes back.
      layout.above = 95
      document.body.prepend(document.createElement('div'))
      await vi.waitFor(() => expect(el.style.height).toBe(`${844 - 95 - 12}px`))
      expect(doc.scrollHeight).toBe(844)
      view.unmount()
      expect(document.documentElement.hasAttribute('data-pinned')).toBe(false)
    } finally {
      restore()
    }
  })

  it('not pinned, the page under it is not its business (the desktop chat keeps the site footer below)', () => {
    viewport(900, 0)
    const restore = laidOut(900, { above: 100, under: 400 })
    try {
      const el = render(<Fill gap={12} />).container.querySelector('[data-fill]') as HTMLElement
      expect(el.style.height).toBe(`${900 - 100 - 12}px`)
      expect(document.documentElement.hasAttribute('data-pinned')).toBe(false)
    } finally {
      restore()
    }
  })
})
