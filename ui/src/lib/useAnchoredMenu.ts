/**
 * A small menu under a button on the inspector's name row, drawn on the
 * page's top layer and kept inside the inspector: under the button, moved
 * left as far as it must to fit, at most `maxWidth` wide. Escape, a click
 * away, a scroll or a resize close it; the arrow keys move between its rows;
 * the focus goes into it once placed and back to the button on Escape. The
 * subscription's ▾ (components/AccountSwitch HeroAccount) and the *N here*
 * pill (components/NeighboursHere) share it.
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent, type RefObject } from 'react'

export interface AnchoredMenu {
  open: boolean
  setOpen: (v: boolean | ((o: boolean) => boolean)) => void
  close: (refocus: boolean) => void
  /** Where the menu is drawn; null until it is placed (draw it hidden meanwhile). */
  place: CSSProperties | null
  button: RefObject<HTMLButtonElement | null>
  menu: RefObject<HTMLDivElement | null>
  /** The menu's keys: Escape closes, ↑ ↓ move between `[role^="menuitem"]` rows. */
  onKey: (e: ReactKeyboardEvent<HTMLElement>) => void
}

/** `focusFirst`: the row the focus lands on when the menu opens. */
export function useAnchoredMenu(maxWidth: number, focusFirst = '[role^="menuitem"]'): AnchoredMenu {
  const [open, setOpen] = useState(false)
  const [place, setPlace] = useState<CSSProperties | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const menu = useRef<HTMLDivElement>(null)
  const close = useCallback((refocus: boolean) => {
    setOpen(false)
    if (refocus) button.current?.focus()
  }, [])

  useLayoutEffect(() => {
    if (!open) return
    const b = button.current?.getBoundingClientRect()
    if (!b) return
    const box = button.current?.closest('aside')?.getBoundingClientRect() ?? { left: 0, right: window.innerWidth }
    const width = Math.min(maxWidth, Math.max(0, box.right - box.left - 16))
    const left = Math.max(box.left + 8, Math.min(b.left, box.right - 8 - width))
    setPlace({ position: 'fixed', top: b.bottom + 4, left, width })
  }, [open, maxWidth])
  // Into the menu once it is placed (a hidden one cannot take the focus).
  useEffect(() => {
    if (open && place) menu.current?.querySelector<HTMLElement>(focusFirst)?.focus()
  }, [open, place, focusFirst])
  useEffect(() => {
    if (!open) { setPlace(null); return }
    const away = (e: MouseEvent) => {
      const t = e.target as Node
      if (!menu.current?.contains(t) && !button.current?.contains(t)) close(false)
    }
    const gone = () => close(false)
    document.addEventListener('mousedown', away)
    window.addEventListener('resize', gone)
    // The inspector scrolls under a menu fixed to the page: it goes.
    document.addEventListener('scroll', gone, true)
    return () => {
      document.removeEventListener('mousedown', away)
      window.removeEventListener('resize', gone)
      document.removeEventListener('scroll', gone, true)
    }
  }, [open, close])

  const onKey = useCallback((e: ReactKeyboardEvent<HTMLElement>) => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); return }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const items = [...(menu.current?.querySelectorAll<HTMLElement>('[role^="menuitem"]') ?? [])]
    const at = items.indexOf(document.activeElement as HTMLElement)
    const next = items[(at + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]
    next?.focus()
  }, [close])

  return { open, setOpen, close, place, button, menu, onKey }
}
