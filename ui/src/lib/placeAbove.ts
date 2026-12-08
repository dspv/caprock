/**
 * Where a status-strip card opens: right above the item that was clicked,
 * its left edge on the item's left edge, moved left only as far as it must
 * to stay 8px inside the window, its bottom a few pixels over the item
 * (owner, 2026-12-09, translated: "they must open above the place I click").
 * The memory bar, the agent's figures, caprock and its orphans chip, keep
 * awake, the database, the update notice and the version all share it
 * (.ai/04-ui.md § Status strip). The inspector's menus open under their
 * button instead (useAnchoredMenu).
 */
import { useLayoutEffect, useState, type CSSProperties, type RefObject } from 'react'

/** The card's least distance from the window's sides. */
export const EDGE_PX = 8
/** The gap between the card's bottom and the item's top. */
export const GAP_PX = 6

export interface AbovePlace { left: number; bottom: number; width: number; maxHeight: number }

/**
 * A card `want` px wide over an item at `r` in a `vw`×`vh` window. An item
 * with no box (hidden, or a page without layout) places the card at the
 * window's bottom right, over the strip.
 */
export function placeAbove(r: { left: number; top: number; width: number; height: number }, want: number, vw: number, vh: number): AbovePlace {
  const width = Math.max(0, Math.min(want, vw - 2 * EDGE_PX))
  const boxless = r.width === 0 && r.height === 0
  const top = boxless ? vh - 26 : r.top
  const at = boxless ? vw : r.left
  const left = Math.max(EDGE_PX, Math.min(at, vw - EDGE_PX - width))
  return { left, bottom: vh - top + GAP_PX, width, maxHeight: Math.max(0, top - GAP_PX - EDGE_PX) }
}

/**
 * The style that puts a card above `anchor`: fixed to the window, placed
 * before it paints and again when the window resizes. Call it in the card,
 * or beside it with `open` saying whether the card is drawn. Until placed the
 * card is fixed and hidden, so it never takes room in the strip and shifts
 * the item it measures. No `anchor` (a card drawn alone, in a unit test):
 * no style.
 */
export function useAbove(anchor: RefObject<HTMLElement | null> | undefined, want: number, open = true): CSSProperties | undefined {
  const [pos, setPos] = useState<CSSProperties>(HIDDEN)
  useLayoutEffect(() => {
    if (!anchor || !open) { setPos(HIDDEN); return }
    const place = () => {
      const el = anchor.current
      if (!el) return
      setPos({ position: 'fixed', ...placeAbove(el.getBoundingClientRect(), want, window.innerWidth, window.innerHeight) })
    }
    place()
    window.addEventListener('resize', place)
    return () => window.removeEventListener('resize', place)
  }, [anchor, want, open])
  return anchor ? pos : undefined
}

const HIDDEN: CSSProperties = { position: 'fixed', visibility: 'hidden' }
