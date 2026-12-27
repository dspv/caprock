import { useEffect, useState } from 'react'

/** The height of the dashboard's sticky header, which wraps to two or three
 *  rows on a phone: what sticks below it sticks just under, not behind it. */
export function useShellHeight(): number {
  const [height, setHeight] = useState(0)
  useEffect(() => {
    const el = document.querySelector<HTMLElement>('[data-shell-header]')
    if (!el) return
    setHeight(el.offsetHeight)
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => setHeight(el.offsetHeight))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return height
}
