/**
 * The dashboard's top menu (.ai/04-ui.md § The dashboard's menu; the model
 * is lib/dashnav.ts): one segmented row, every item the same — a word, no
 * icon — and exactly one filled. Six screens are named; the rest are under
 * *More*, which takes the name of the page it holds while that page is in
 * front. The row folds into the width it is given (`avail`): what does not
 * fit goes under *More* from the end, so it is one row at any width and
 * nothing is cut or scrolled.
 */
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { href, type Route } from '@/lib/router'
import { goHomeTop } from '@/lib/screenPlace'
import { MIN_IN_ROW, fitCount, isCurrent, moreLabel, rowWidth, type NavItem } from '@/lib/dashnav'
import { ChevronIcon } from './AppIcons'

/** The gap between two pills (gap-0.5) and the row's padding (p-0.5, both sides). */
const GAP = 2
const PAD = 4

const PILL = 'inline-flex items-center gap-1 whitespace-nowrap rounded-[5px] px-2.5 py-1 text-[12px] leading-[16px] no-underline hover:no-underline transition-colors motion-reduce:transition-none max-sm:py-2 max-sm:text-[13px]'
const ON = 'bg-accent text-panel font-medium'
const OFF = 'text-fg hover:text-accent'

interface Measured { items: number[]; more: Record<string, number> }

export function DashboardNav({ route, items, more, avail, center = false, hidden = false, onMinWidth }: {
  route: Route
  /** The screens always named, in order (PRIMARY). */
  items: readonly NavItem[]
  /** The screens under More (SECONDARY and the modules). */
  more: readonly NavItem[]
  /** The width the row may take, in pixels; 0 (not measured) shows every item. */
  avail: number
  /** On a row of its own: centred across it. */
  center?: boolean
  /** The header is not drawn (the phone's home): its pills have no width until it is. */
  hidden?: boolean
  /** The row's width with MIN_IN_ROW items and More, for the header to choose its layout. */
  onMinWidth?: (width: number) => void
}) {
  const probe = useRef<HTMLDivElement>(null)
  const [measured, setMeasured] = useState<Measured | null>(null)
  const [open, setOpen] = useState(false)
  const labels = [...items, ...more].map((i) => i.label).join('\n')

  // Each pill's width, read from an invisible copy of the pills (they never
  // fold), again when the fonts arrive or the labels change.
  useLayoutEffect(() => {
    const p = probe.current
    if (!p) return
    const read = () => {
      const w = [...p.querySelectorAll<HTMLElement>('[data-probe-item]')].map((e) => e.offsetWidth)
      const m: Record<string, number> = {}
      for (const e of p.querySelectorAll<HTMLElement>('[data-probe-more]')) m[e.dataset.probeMore ?? ''] = e.offsetWidth
      setMeasured((prev) => (prev && prev.items.join() === w.join() && JSON.stringify(prev.more) === JSON.stringify(m) ? prev : { items: w, more: m }))
    }
    read()
    let live = true
    void document.fonts?.ready.then(() => { if (live) read() })
    const ro = typeof ResizeObserver === 'function' ? new ResizeObserver(read) : undefined
    // Each pill, so a font arriving late is read whichever pill it widens.
    if (ro) for (const e of p.querySelectorAll('[data-probe-item], [data-probe-more]')) ro.observe(e)
    return () => { live = false; ro?.disconnect() }
  }, [labels, hidden])

  const all = [...items, ...more]
  const active = all.find((i) => isCurrent(i.route, route))
  // More is budgeted at its widest: "More", or the name it takes for the page in front.
  const moreW = measured ? Math.max(measured.more['More'] ?? 0, active ? measured.more[active.label] ?? 0 : 0) : 0
  const shown = avail > 0 && measured ? fitCount(measured.items, moreW, avail - PAD, GAP) : items.length
  const folded = items.slice(shown)
  const m = moreLabel([...folded, ...more], route)

  const min = measured ? rowWidth(measured.items, Math.min(MIN_IN_ROW, items.length), moreW, GAP, PAD) : 0
  useLayoutEffect(() => { if (min > 0) onMinWidth?.(min) }, [min, onMinWidth])

  return (
    <nav aria-label="Dashboard" data-dash-nav data-shown={shown} className={`relative flex min-w-0 ${center ? 'w-full justify-center' : ''}`}>
      <div className="inline-flex items-center gap-0.5 rounded-md bg-panel-2 p-0.5">
        {items.slice(0, shown).map((n) => {
          const on = isCurrent(n.route, route)
          return (
            <a key={n.label} href={href(n.route)}
              data-nav-item
              aria-current={on ? 'page' : undefined}
              // Home where it already is: its top. Elsewhere each screen opens where it was left (lib/screenPlace.ts).
              title={n.route.name === 'now' ? 'Home: every session, live. Again: back to its top' : undefined}
              onClick={n.route.name === 'now' && route.name === 'now' ? (e) => { e.preventDefault(); goHomeTop() } : undefined}
              className={`${PILL} ${on ? ON : OFF}`}>
              {n.label}
            </a>
          )
        })}
        <MoreMenu route={route} folded={folded} more={more} label={m.label} current={m.current} open={open} setOpen={setOpen} />
      </div>
      {/* The measuring copy: never seen, never read, never tabbed to. The
        * pills stand in a column, so none reaches past the window's edge
        * even clipped (a page-wide "nothing past the edge" check counts it). */}
      <div ref={probe} aria-hidden inert className="pointer-events-none invisible absolute inset-x-0 top-0 h-0 overflow-hidden">
        <div className="flex w-max flex-col items-start">
          {items.map((n) => <span key={n.label} data-probe-item className={`${PILL} font-medium`}>{n.label}</span>)}
          {['More', ...all.map((i) => i.label)].map((l) => (
            <span key={`more:${l}`} data-probe-more={l} className={`${PILL} font-medium`}>{l}<Chevron /></span>
          ))}
        </div>
      </div>
    </nav>
  )
}

function Chevron() {
  return <ChevronIcon size={12} className="rotate-90 opacity-70" />
}

/** *More*: the folded screens, then the rest, then the modules. */
function MoreMenu({ route, folded, more, label, current, open, setOpen }: {
  route: Route
  folded: readonly NavItem[]
  more: readonly NavItem[]
  label: string
  current: boolean
  open: boolean
  setOpen: (v: boolean | ((v: boolean) => boolean)) => void
}) {
  const box = useRef<HTMLSpanElement>(null)
  const menu = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!open) return
    const away = (e: PointerEvent) => { if (!box.current?.contains(e.target as Node)) setOpen(false) }
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { setOpen(false); button.current?.focus(); return }
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
      const list = [...(menu.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])]
      if (list.length === 0) return
      e.preventDefault()
      const at = list.indexOf(document.activeElement as HTMLElement)
      const next = e.key === 'ArrowDown' ? (at + 1) % list.length : (at <= 0 ? list.length - 1 : at - 1)
      list[next]?.focus()
    }
    document.addEventListener('pointerdown', away)
    document.addEventListener('keydown', key)
    // The page in front, else the first: where the arrows start.
    const first = menu.current?.querySelector<HTMLElement>('[aria-current="page"]') ?? menu.current?.querySelector<HTMLElement>('[role="menuitem"]')
    first?.focus()
    return () => { document.removeEventListener('pointerdown', away); document.removeEventListener('keydown', key) }
  }, [open, setOpen])
  // A page chosen elsewhere (a link, a key) closes the menu.
  const at = href(route)
  useEffect(() => { setOpen(false) }, [at, setOpen])

  const modules = more.filter((i) => i.route.name === 'module')
  const screens = more.filter((i) => i.route.name !== 'module')
  const groups = [folded, screens, modules].filter((g) => g.length > 0)
  return (
    <span ref={box} className="relative inline-flex">
      <button ref={button} type="button"
        data-nav-more
        aria-haspopup="menu"
        aria-expanded={open}
        aria-current={current ? 'page' : undefined}
        // Its words are its name: *More*, or the page's name and that it opens the other pages.
        aria-label={current ? `${label}, other pages` : undefined}
        onClick={() => setOpen((v) => !v)}
        className={`${PILL} ${current ? ON : OFF}`}>
        {label}<Chevron />
      </button>
      {open && (
        <div ref={menu} role="menu" aria-label="More pages" data-nav-menu
          className="absolute right-0 top-[calc(100%+6px)] z-30 min-w-[180px] overflow-hidden rounded-[10px] border border-border-strong bg-panel py-1 shadow-[0_16px_40px_-16px_rgba(0,0,0,0.45)]">
          {groups.map((g, gi) => (
            <div key={gi} role="group" className={gi > 0 ? 'mt-1 border-t border-border pt-1' : ''}>
              {g.map((n) => {
                const on = isCurrent(n.route, route)
                return (
                  <a key={n.label} role="menuitem" href={href(n.route)}
                    aria-current={on ? 'page' : undefined}
                    onClick={(e) => {
                      setOpen(false)
                      if (n.route.name === 'now' && route.name === 'now') { e.preventDefault(); goHomeTop() }
                    }}
                    className={`flex min-h-8 items-center justify-between gap-3 px-3 text-[13px] no-underline outline-none hover:no-underline max-sm:min-h-11 max-sm:text-[15px] ${
                      on ? 'font-medium text-accent' : 'text-fg hover:bg-panel-2 focus-visible:bg-panel-2'
                    }`}>
                    {n.label}
                    {on && <span aria-hidden className="h-1.5 w-1.5 rounded-full bg-accent" />}
                  </a>
                )
              })}
            </div>
          ))}
        </div>
      )}
    </span>
  )
}
