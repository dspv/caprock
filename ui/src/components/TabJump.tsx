/**
 * The strip's ways past ⌘1–9 (owner, 2026-12-16: 10–20 sessions open, the
 * rest had no key):
 *
 * - `JumpBadge` (its own file): a tab's jump letter, on its tab and its
 *   sidebar row, only while ⇧⌘Space has the letters shown (lib/tabjump.ts).
 * - `TabOverflow`: "+N ▾" at the strip's end when tabs have no digit or are
 *   cut off; its list puts what waits on you first, the one waiting longest
 *   on top.
 * - `WaitingChip`: "N waiting · ⌘J" beside it while anything waits; a click
 *   is Next waiting.
 *
 * The list is portalled to <body>, as the + menu is (NewMenu): the strip
 * clips its tabs.
 */
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import type { Dot } from '@/lib/sidebar'
import { JUMP_KEY, keys } from '@/lib/appkeys'
import { StatusDot } from './ProjectRow'

/** One row of the overflow list. */
export interface OverflowItem {
  tabId: string
  title: string
  /** Its project, or the folder on another computer. */
  project?: string
  dot: Dot
  /** Its jump letter (lib/tabjump.ts), shown whether or not the letters are on. */
  code?: string
  /** It waits on you, or finished and was not looked at: listed first. */
  needs: boolean
}

/**
 * The tabs not reached by ⌘1–9, or cut off by the strip's end: what needs
 * you first, the longest waiting on top, then the rest in strip order.
 * `since` is when each waiting tab began to wait (ms); one with no time sorts
 * after those with one.
 */
export function orderOverflow<T extends { tabId: string; needs: boolean }>(items: readonly T[], since: (tabId: string) => number | undefined): T[] {
  const at = new Map(items.map((t, i) => [t.tabId, i]))
  return [...items].sort((a, b) => {
    if (a.needs !== b.needs) return a.needs ? -1 : 1
    if (a.needs) {
      const sa = since(a.tabId) ?? Number.MAX_SAFE_INTEGER
      const sb = since(b.tabId) ?? Number.MAX_SAFE_INTEGER
      if (sa !== sb) return sa - sb
    }
    return at.get(a.tabId)! - at.get(b.tabId)!
  })
}

export function TabOverflow({ items, onActivate }: { items: readonly OverflowItem[]; onActivate: (tabId: string) => void }) {
  const [open, setOpen] = useState(false)
  const [at, setAt] = useState(0)
  const [pos, setPos] = useState<{ right: number; top: number } | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const menu = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (!open || !button.current) return
    const r = button.current.getBoundingClientRect()
    setPos({ right: Math.max(8, window.innerWidth - r.right), top: r.bottom + 4 })
  }, [open])
  useEffect(() => {
    if (!open || !pos) return
    menu.current?.querySelectorAll<HTMLElement>('[role="menuitem"]')[at]?.focus()
    const away = (e: MouseEvent) => {
      if (!menu.current?.contains(e.target as Node) && !button.current?.contains(e.target as Node)) setOpen(false)
    }
    window.addEventListener('mousedown', away, true)
    return () => window.removeEventListener('mousedown', away, true)
    // Focus on opening only; `at` moves it itself.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, pos])
  // The last hidden tab closed: nothing to list.
  useEffect(() => { if (items.length === 0) setOpen(false) }, [items.length])
  if (items.length === 0) return null
  const close = (focusBack = true) => {
    setOpen(false)
    if (focusBack) button.current?.focus()
  }
  const move = (i: number) => {
    const n = items.length
    const next = ((i % n) + n) % n
    setAt(next)
    menu.current?.querySelectorAll<HTMLElement>('[role="menuitem"]')[next]?.focus()
  }
  const onKey = (e: React.KeyboardEvent) => {
    switch (e.key) {
      case 'ArrowDown': move(at + 1); break
      case 'ArrowUp': move(at - 1); break
      case 'Home': move(0); break
      case 'End': move(items.length - 1); break
      case 'Escape': close(); break
      case 'Tab': close(); return
      default: return
    }
    e.preventDefault()
    e.stopPropagation()
  }
  const waiting = items.filter((i) => i.needs).length
  const label = `${items.length} more ${items.length === 1 ? 'tab' : 'tabs'}${waiting ? `, ${waiting} waiting on you` : ''}`
  return (
    <>
      <button
        ref={button}
        type="button"
        data-tab-overflow
        title={`${label} — the tabs ${keys('⌘1')}–9 do not reach; ${keys(JUMP_KEY)} shows a letter on every tab`}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => { setAt(0); setOpen((o) => !o) }}
        onKeyDown={(e) => { if (e.key === 'ArrowDown') { e.preventDefault(); setAt(0); setOpen(true) } }}
        className={`flex h-[26px] shrink-0 items-center gap-1 rounded-[7px] px-2 text-[12px] font-medium tabular-nums transition-colors duration-100 motion-reduce:transition-none ${open ? 'bg-[var(--app-row-active)] text-fg' : 'text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg'}`}
      >
        {waiting > 0 && <span aria-hidden className="inline-block h-[6px] w-[6px] rounded-full bg-warn" />}
        +{items.length}
        <svg aria-hidden width="9" height="9" viewBox="0 0 10 10" className="opacity-70"><path d="M2 3.5 5 6.5 8 3.5" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" /></svg>
      </button>
      {open && pos && createPortal(
        <div
          ref={menu}
          role="menu"
          aria-label="More tabs"
          data-tab-overflow-menu
          onKeyDown={onKey}
          style={{ right: pos.right, top: pos.top }}
          className="app-fade-in fixed z-50 max-h-[60vh] w-[300px] overflow-y-auto rounded-[9px] border border-[var(--app-hairline-strong)] bg-panel p-1 shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)]"
        >
          {items.map((it, i) => (
            <button
              key={it.tabId}
              type="button"
              role="menuitem"
              data-overflow-tab={it.tabId}
              tabIndex={i === at ? 0 : -1}
              onMouseEnter={() => setAt(i)}
              onClick={() => { close(false); onActivate(it.tabId) }}
              title={[it.title, it.project].filter(Boolean).join(' · ')}
              className={`flex h-[30px] w-full items-center gap-2 rounded-[6px] px-2 text-left text-[13px] text-fg outline-none ${i === at ? 'bg-[var(--app-row-active)]' : ''}`}
            >
              <span aria-hidden className="flex w-[10px] shrink-0 justify-center"><StatusDot dot={it.dot} /></span>
              <span className="min-w-0 flex-1 truncate">{it.title}</span>
              {it.project && <span className="max-w-[40%] shrink-0 truncate text-[11.5px] text-fg-faint">{it.project}</span>}
              {it.code && <kbd aria-label={`letter ${it.code.toUpperCase()}`} className="app-kbd shrink-0 !text-[11px] uppercase">{it.code}</kbd>}
            </button>
          ))}
        </div>,
        document.body,
      )}
    </>
  )
}

/** "N waiting · ⌘J": what waits on you, a click away; nothing at none. */
export function WaitingChip({ count, onClick }: { count: number; onClick: () => void }) {
  if (count <= 0) return null
  const k = keys('⌘J')
  return (
    <button
      type="button"
      data-waiting-chip
      title={`Next session waiting on you (${k})`}
      aria-label={`${count} waiting on you — next one (${k})`}
      onClick={onClick}
      className="flex h-[26px] shrink-0 items-center gap-1.5 rounded-[7px] px-2 text-[12px] text-fg-muted transition-colors duration-100 hover:bg-[var(--app-row-hover)] hover:text-fg motion-reduce:transition-none"
    >
      <span aria-hidden className="inline-block h-[7px] w-[7px] rounded-full bg-warn app-dot-waiting" />
      <span className="tabular-nums">{count} waiting</span>
      <span aria-hidden className="text-fg-faint">·</span>
      <kbd aria-hidden className="app-kbd-sm">{k}</kbd>
    </button>
  )
}
