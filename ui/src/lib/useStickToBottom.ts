/**
 * The scrolling rule (.ai/21-app.md § The scrolling rule, WP-11): the content
 * never moves under someone reading it.
 *
 * - **Follow only at the edge.** Within 4 px of the live edge (the bottom of a
 *   list that grows downwards, the top of a newest-first feed) the view
 *   follows new content. Anywhere else it stays exactly where it is.
 * - **Anchor preserved.** Before any change the first visible row and its
 *   offset are known; after it, the offset is restored. Rows inserted above,
 *   rows trimmed off the start, a row growing as it streams — none of them
 *   move what is on screen. The browser's own `overflow-anchor` is switched
 *   off for the container so the two never correct the same shift twice, and
 *   Safari, which has none, behaves the same.
 * - **A pill, not a jump.** Away from the edge, `newCount` says how many rows
 *   arrived; `jump()` goes to the edge and resumes following.
 *
 * - **Only the reader leaves the edge.** A scroll event that finds the view
 *   off the edge while it has not moved away from it — the box got shorter
 *   (a keyboard rising, eased over a quarter second), a row grew between the
 *   correction and the event — is the content's doing, not the reader's: the
 *   view stays following and catches up. Before this, an eased keyboard left
 *   the phone's chat 100 px short of the bottom, no longer following, and the
 *   long reply after it was never shown (2026-11-29). The box growing back (the
 *   keyboard going down) pulls scrollTop up with it, and a row that grows
 *   before that scroll event arrives looked like the reader scrolling up; so
 *   the test is whether the visible area's bottom moved up (2026-12-12).
 *
 * The correction runs from a MutationObserver, which fires after the DOM
 * changes and before the frame is painted, so a shift is never drawn, and
 * from a ResizeObserver on the container and on each of its rows: a row that
 * grows by layout alone — a picture loading, a font arriving, a style that
 * changes — changes no node the MutationObserver sees.
 */
import { useCallback, useEffect, useRef, useState } from 'react'

/** How close to the edge still counts as at it. */
export const FOLLOW_SLACK_PX = 4

export type LiveEdge = 'bottom' | 'top'

export interface StickOptions {
  /** Where new rows arrive. */
  edge?: LiveEdge
  /**
   * A count that grows by one per row received — not the rows held, which a
   * capped list keeps level — so `newCount` keeps counting after a trim.
   */
  total: number
}

export interface Stick {
  /** Attach to the scrolling element. */
  ref: (el: HTMLElement | null) => void
  atEdge: boolean
  /**
   * Following the edge as of the last scroll event, not the last render:
   * `atEdge` lags a scroll by a render.
   */
  following: () => boolean
  /** Rows received since the reader left the edge. */
  newCount: number
  /** Go to the edge and follow again. */
  jump: () => void
}

interface Anchor {
  el: Element
  offset: number
}

/** Distance from the live edge, in px. */
export function edgeDistance(el: HTMLElement, edge: LiveEdge): number {
  return edge === 'bottom' ? el.scrollHeight - el.scrollTop - el.clientHeight : el.scrollTop
}

/** The first row whose bottom is below the container's top: what the reader's eye is on. */
export function findAnchor(el: HTMLElement): Anchor | undefined {
  const top = el.getBoundingClientRect().top
  for (const child of Array.from(el.children)) {
    const r = child.getBoundingClientRect()
    if (r.bottom > top + 0.5 && r.height > 0) return { el: child, offset: r.top - top }
  }
  return undefined
}

/**
 * Whether a scroll of `dy` px (scrollTop now less scrollTop before) went away
 * from the edge: up from the bottom, down from the top. Sub-pixel noise does
 * not count.
 *
 * At the bottom it is the visible area's bottom that has to move up, not
 * scrollTop alone: `dh` is how much taller the box got meanwhile. A box that
 * grows at the bottom of its content (a keyboard going down, eased) has the
 * browser pull scrollTop up by as much, and the scroll event for that can
 * arrive after a row has grown below — off the bottom, scrollTop up, yet the
 * reader did nothing (2026-12-12).
 */
export function movedAway(dy: number, edge: LiveEdge, dh = 0): boolean {
  return edge === 'bottom' ? dy < -0.5 && dy + dh < -0.5 : dy > 0.5
}

/** Scroll so the edge is in view. */
export function scrollToEdge(el: HTMLElement, edge: LiveEdge): void {
  el.scrollTop = edge === 'bottom' ? el.scrollHeight : 0
}

export function useStickToBottom({ edge = 'bottom', total }: StickOptions): Stick {
  const [node, setNode] = useState<HTMLElement | null>(null)
  const [atEdge, setAtEdge] = useState(true)
  const [leftAt, setLeftAt] = useState(total)
  const following = useRef(true)
  const anchor = useRef<Anchor | undefined>(undefined)
  const totalRef = useRef(total)
  totalRef.current = total

  const ref = useCallback((el: HTMLElement | null) => setNode(el), [])

  /** Where the view was when last remembered: a scroll that left the edge moved from here. */
  const lastTop = useRef(0)
  /** The box's height then: a box that grew pulls scrollTop up without the reader. */
  const lastHeight = useRef(0)
  const remember = useCallback((el: HTMLElement) => {
    anchor.current = findAnchor(el)
    lastTop.current = el.scrollTop
    lastHeight.current = el.clientHeight
  }, [])

  useEffect(() => {
    if (!node) return
    node.style.overflowAnchor = 'none'
    // A list that grows downwards opens at its bottom, following. A
    // newest-first one opens where it is: at its top, unless something already
    // scrolled it to a row the reader asked for (a minute picked on the pulse).
    if (edge === 'bottom') scrollToEdge(node, edge)
    following.current = edgeDistance(node, edge) <= FOLLOW_SLACK_PX
    setAtEdge(following.current)
    remember(node)

    const onScroll = () => {
      const at = edgeDistance(node, edge) <= FOLLOW_SLACK_PX
      if (following.current && !at && !movedAway(node.scrollTop - lastTop.current, edge, node.clientHeight - lastHeight.current)) {
        // Off the edge, but not by scrolling: the content or the box changed
        // under a view that follows. Catch up instead of letting go.
        scrollToEdge(node, edge)
      } else if (at !== following.current) {
        following.current = at
        setAtEdge(at)
        if (!at) setLeftAt(totalRef.current)
      }
      remember(node)
    }

    // The rows themselves, so one growing by layout is a change too.
    const rows = new Set<Element>()
    let ro: ResizeObserver | undefined
    const watchRows = () => {
      if (!ro) return
      for (const r of rows) if (r.parentElement !== node) { ro.unobserve(r); rows.delete(r) }
      for (const r of Array.from(node.children)) if (!rows.has(r)) { ro.observe(r, { box: 'border-box' }); rows.add(r) }
    }

    const restore = () => {
      watchRows()
      if (following.current) {
        scrollToEdge(node, edge)
      } else {
        const a = anchor.current
        if (a && a.el.isConnected) {
          const now = a.el.getBoundingClientRect().top - node.getBoundingClientRect().top
          const delta = now - a.offset
          if (Math.abs(delta) >= 0.5) node.scrollTop += delta
        }
      }
      remember(node)
    }

    node.addEventListener('scroll', onScroll, { passive: true })
    const mo = new MutationObserver(restore)
    mo.observe(node, { childList: true, subtree: true, characterData: true })
    // The container itself resizing (a window resize, a panel opening, the
    // keyboard) is a change too, and so is a row resizing: following stays at
    // the edge, reading keeps its row.
    ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(restore) : undefined
    ro?.observe(node)
    watchRows()
    return () => {
      node.removeEventListener('scroll', onScroll)
      mo.disconnect()
      ro?.disconnect()
      rows.clear()
    }
  }, [node, edge, remember])

  const jump = useCallback(() => {
    if (!node) return
    following.current = true
    setAtEdge(true)
    scrollToEdge(node, edge)
    remember(node)
  }, [node, edge, remember])

  const isFollowing = useCallback(() => following.current, [])

  return { ref, atEdge, following: isFollowing, newCount: atEdge ? 0 : Math.max(0, total - leftAt), jump }
}
