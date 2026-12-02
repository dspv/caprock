/**
 * Subscription colours on screen (lib/subcolor.ts): the sidebar's stripe on
 * a session row, and the small dot beside a subscription's name where it is
 * named — the inspector's header, Plan limits and the Subscription select —
 * so the colour explains itself without a legend.
 */
import { createContext, useContext, useMemo } from 'react'
import type { Subscription } from '@/lib/api'
import { subColors, type SubColor, type SubColors } from '@/lib/subcolor'

const NONE: SubColors = new Map()

/** The sidebar's colours, read by its rows (components/ProjectRow.tsx). */
export const SubColorContext = createContext<SubColors>(NONE)

/** The colours for a list already fetched. */
export function useSubColorsOf(all: readonly Subscription[]): SubColors {
  return useMemo(() => subColors(all), [all])
}

export function useSubColorContext(): SubColors {
  return useContext(SubColorContext)
}

/** The dot beside a subscription's name; nothing without a colour. */
export function SubDot({ sub, className = '' }: { sub?: SubColor; className?: string }) {
  if (!sub) return null
  return (
    <span
      aria-hidden
      data-sub-dot={sub.name}
      className={`inline-block h-[7px] w-[7px] shrink-0 rounded-full ${className}`}
      style={{ background: sub.color }}
    />
  )
}

/**
 * A session row's stripe at its left edge, in its subscription's colour.
 * Drawn inside the row's `<li>` (positioned), clear of the selected row's
 * edge (design/tokens.css `[data-sub-stripe]`).
 */
export function SubStripe({ sub }: { sub?: SubColor }) {
  if (!sub) return null
  return (
    <span
      aria-hidden
      data-sub-stripe={sub.name}
      className="pointer-events-none absolute bottom-[8px] left-[2px] top-[8px] w-[3px] rounded-full"
      style={{ background: sub.color }}
    />
  )
}
