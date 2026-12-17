/**
 * Who pays the phone's top safe area (the status bar, the notch, the Dynamic
 * Island) — exactly one element: the topmost bar on the screen.
 *
 * Every in-flow header pads itself by `var(--safe-top)` and sticks at
 * `var(--top-chrome)` (design/tokens.css). Alone on the screen, `--safe-top`
 * is the inset and `--top-chrome` is 0, as before. When a bar is drawn above
 * them — the remote page's computer switcher (remote/RemoteRoot MachineBar) —
 * that bar pads itself by the raw `var(--inset-top)` and calls this hook: the
 * page's `--safe-top` drops to 0 and `--top-chrome` becomes the bar's height,
 * so the header under it starts at its bottom and sticks there, instead of
 * paying the inset a second time (owner, 2026-12-17: a status bar's height of
 * empty band under the switcher once a second computer was paired).
 */
import { useLayoutEffect, type RefObject } from 'react'

/** Set on `<html>` while a top bar is drawn (design/tokens.css). */
export const TOP_BAR_ATTR = 'data-top-bar'

export function useTopBar(bar: RefObject<HTMLElement | null>): void {
  useLayoutEffect(() => {
    const root = document.documentElement
    const el = bar.current
    root.setAttribute(TOP_BAR_ATTR, '')
    const size = () => root.style.setProperty('--top-chrome', `${el?.offsetHeight ?? 0}px`)
    size()
    const ro = typeof ResizeObserver === 'undefined' || !el ? null : new ResizeObserver(size)
    if (ro && el) ro.observe(el)
    return () => {
      ro?.disconnect()
      root.removeAttribute(TOP_BAR_ATTR)
      root.style.removeProperty('--top-chrome')
    }
  }, [bar])
}
