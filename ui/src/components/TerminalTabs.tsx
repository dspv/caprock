/**
 * The one tab strip — every open tab of every project, each with its
 * project's chip, behind a pinned Dashboard tab when that is open — and every
 * open terminal behind it (WP-04). A tab never leaves the strip because
 * another project was picked. Its name is the one the sidebar gives it under
 * its project (lib/tablabels.ts). Terminals of
 * every project stay mounted — switching a tab or a project shows one that
 * is already painted — and each pane tree renders
 * through one recursive view: a split tab (F15) shows its panes side by side
 * or stacked, each with a header, behind dividers that drag or take arrows.
 */
import { Fragment, memo, useCallback, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react'
import type { SessionSummary } from '@/lib/api'
import { SLIDE_MS, clampOffset, reducedMotion, shiftFor, slotFor } from '@/lib/dragSlot'
import { namingLeaf, ownTab, type PaneLeaf, type PaneNode, type PaneSplit, type Tab } from '@/lib/tabs'
import { dotOf, sessionTitle } from '@/lib/sidebar'
import { RenameField } from './InlineRename'
import { renameOf, tabLabels, type TabLabel } from '@/lib/tablabels'
import { TerminalPane, type PaneComposer, type PaneStatus } from './TerminalPane'
import { composerFits, useComposerEnabled } from '@/lib/composer'
import { AgentGlyph, agentGlyphLabel } from './AgentMarks'
import { ChatIcon, CloseIcon, DashboardIcon, GlobeIcon, PipelineIcon, SettingsIcon, FileIcon, InspectorIcon, PlusIcon, TerminalIcon } from './AppIcons'
import { sessionHealth } from '@/lib/sessionLabels'
import { StatusDot } from './ProjectRow'
import { HotMark } from './ResourceMeter'
import { QueuedMark } from './QueuedMark'
import { MachineTag } from './MachineTag'
import { closeTitle, closeWord } from '@/lib/closeShell'
import { NewMenu, type NewMenuItem } from './NewMenu'
import { heldClass, keyChipMode, keys, revealClass, stripKey, tabKey } from '@/lib/appkeys'
import { isMacPlatform } from '@/lib/appmode'
import { ChatEnded, ChatHint, type ChatPane } from './QuickChatPane'
import { EndedNotice } from './EndedNotice'
import type { EndedAgent } from '@/lib/endedAgent'
import { LimitStrip } from './LimitStrip'
import { ApiErrorStrip } from './ApiErrorStrip'
import { atLimit, moveHeld } from '@/lib/continueOn'
import { voiceTab } from '@/lib/termvoice'
import { TAB_COLORS, TabColorAllocator, type TabColor } from '@/lib/tabcolors'
import type { Dot } from '@/lib/sidebar'
import { TabOverflow, WaitingChip, orderOverflow, type OverflowItem } from './TabJump'
import { JumpBadge } from './JumpBadge'

/** The pinned Dashboard tab: the dashboard's screens, in the strip with the terminals. */
export interface DashboardTab {
  /** It is the tab in front. */
  active: boolean
  /** Its label: "Dashboard", or the screen when that is not one of the dashboard's own (Settings). */
  label: string
  onActivate: () => void
  onClose: () => void
}


/** A pinned tab of the app's own (the Pipeline): front or not, and how to bring or close it. */
export interface SystemTab {
  active: boolean
  onActivate: () => void
  onClose: () => void
}

/**
 * Which project's colour a tab wears, by the key lib/tabcolors.ts hands
 * colours out by: its project id, or `<machine>/<folder>` for a session on
 * another computer. None for a tab that shows no project name (a file, a
 * quick chat, a browser tab, a tab with no project).
 */
function colorKey(t: Tab, label: TabLabel | undefined, project: string | undefined): string | undefined {
  if (label?.page !== undefined) return undefined
  if (label?.machine !== undefined) return label.folder ? `${label.machine}/${label.folder}` : undefined
  return label?.file === undefined && !label?.chat && project !== undefined ? t.projectId : undefined
}

export interface TabStripProps {
  /** Every open tab of every project, in strip order. */
  tabs: Tab[]
  activeTabId?: string
  /** The name each tab's project chip shows; a tab with none shows no chip. */
  projectName?: (projectId: string) => string | undefined
  /** What each tab is called, shared with the sidebar (lib/tablabels.ts); worked out here when absent. */
  labels?: ReadonlyMap<string, TabLabel>
  /** The Dashboard tab, when it is open. */
  dashboard?: DashboardTab
  /** The Pipeline tab, when it is open: right after the Dashboard tab. */
  pipeline?: SystemTab
  /** The terminals are in front, so the chat and inspector buttons apply. */
  paneTools?: boolean
  sessions: ReadonlyMap<string, SessionSummary>
  permissions: ReadonlySet<string>
  inspectorOpen: boolean
  sidebarOpen: boolean
  onActivate: (id: string) => void
  /** The pointer or the keyboard reached a tab not in front: what its inspector reads first is read ahead (lib/sessionWarm). */
  onWarm?: (id: string) => void
  onDetach: (id: string) => void
  onMove: (id: string, toIndex: number) => void
  onNewAgent: () => void
  onNewShell: () => void
  /** The + menu's rows; New agent and New terminal when absent. */
  newItems?: readonly NewMenuItem[]
  onToggleInspector: () => void
  /** Each tab's ⌘1–⌘9, by its place: 1–8, and 9 on the last. */
  digits?: ReadonlyMap<string, number>
  /** How the tab in front shows its session: its chat over the terminal, or the terminal (lib/sessionView). */
  view?: 'chat' | 'terminal'
  /** The Chat / Terminal switch; absent when the tab in front has no conversation: a shell. */
  onView?: (view: 'chat' | 'terminal') => void
  /** Each tab's jump letter (lib/tabjump.ts), listed in the overflow menu. */
  jumpCodes?: ReadonlyMap<string, string>
  /** When each session waiting on you (or finished, unseen) began to, by session id: the overflow list puts those first. */
  waitingSince?: ReadonlyMap<string, number>
  /** How many sessions wait on you: the "N waiting · ⌘J" chip, hidden at 0. */
  waitingCount?: number
  /** The chip's click: Next waiting, as ⌘J. */
  onNextWaiting?: () => void
}

/** What a tab's dot says, in its tooltip: the only states a tab shows. */
const ALERT_WORD = { waiting: 'waiting on you', looping: 'looping', error: 'failed' } as const

/**
 * A tab's state dot, before its title: amber with a halo (and a slow pulse,
 * still under reduced motion) while the session waits on you, red when it
 * loops or failed — the sidebar's dot colours. Never a bar and never a fill:
 * those say which tab you are in, and only the tab in front has them.
 */
const ALERT_DOT = { waiting: 'bg-warn app-dot-waiting app-tab-dot-pulse', looping: 'bg-danger', error: 'bg-danger' } as const

/** How fast a cut project name scrolls on hover, in px per second. */
const PROJECT_SCROLL_PX_S = 40

/**
 * A tab's project name, after its title. It takes its whole width first and
 * the title gives way before it (owner, 2026-10-14, translated: "the repo
 * name on the right doesn't fit — it must fit … give it more space"). Cut
 * only when the tab is too narrow even for that, it ends in an ellipsis at
 * rest and, under the pointer, slides the hidden part into view inside its
 * own box (`data-overflow`, tokens.css) — never wider, so nothing in the
 * strip moves; with reduced motion it stays cut and the tooltip names it.
 */
export function TabProject({ name, color }: { name: string; color: TabColor }) {
  const box = useRef<HTMLSpanElement>(null)
  const text = useRef<HTMLSpanElement>(null)
  const [hidden, setHidden] = useState(0)
  const [gone, setGone] = useState(false)
  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    // The text's own width, which a transform never changes, against the
    // box: measured at rest and on every resize, never because of a hover.
    const measure = () => {
      const over = Math.ceil((text.current?.offsetWidth ?? 0) - el.clientWidth)
      setHidden(over > 1 ? over : 0)
      // Squeezed below a few letters, it goes rather than read as "c…":
      // the project is the first thing a narrow tab drops.
      setGone((text.current?.offsetWidth ?? 0) > 0 && el.clientWidth < 28)
    }
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [name])
  // Only the hue is the project's; lightness and chroma are the ground's
  // (tokens.css), so the name reads the same on a light or a dark tab.
  const style = {
    '--tab-project-h': color.hue,
    '--tab-project-shift': `${hidden}px`,
    '--tab-project-time': `${Math.max(1.2, hidden / PROJECT_SCROLL_PX_S).toFixed(2)}s`,
  } as CSSProperties
  return (
    <span ref={box} data-tab-project data-tab-color={color.name} data-overflow={hidden > 0 || undefined} data-gone={gone || undefined} aria-hidden className={`min-w-0 shrink-[4] truncate text-[11px] ${gone ? 'invisible' : ''}`} style={style}>
      <span ref={text}>{name}</span>
    </span>
  )
}

/** A tab being dragged: its group laid out as it was at the start, and the slot it would land in. */
interface TabDrag {
  group: HTMLElement[]
  rects: DOMRect[]
  /** Its place in the group, and the place it would take now. */
  at: number
  slot: number
  /** How far a neighbour slides to make room: the dragged tab's width and the gap. */
  step: number
  /** The strip index of the group's first tab. */
  first: number
}

/** Whether a point is over the strip: a little give above and below, none at the ends. */
function overStrip(strip: HTMLElement | null, x: number, y: number): boolean {
  if (!strip) return false
  const r = strip.getBoundingClientRect()
  return x >= r.left && x <= r.right && y >= r.top - 8 && y <= r.bottom + 8
}

export function TabStrip(props: TabStripProps) {
  const { tabs, activeTabId } = props
  const labels = props.labels ?? tabLabels(tabs, props.sessions, props.permissions, () => undefined)
  // Each project's colour: one of ten, none repeated while ten or fewer
  // projects are on the strip, and kept by a project for as long as it is
  // there (lib/tabcolors.ts).
  const [allocator] = useState(() => new TabColorAllocator())
  const colorKeys = tabs.flatMap((t) => colorKey(t, labels.get(t.id), props.projectName?.(t.projectId)) ?? []).join('\n')
  const colors = useMemo(() => allocator.assign(colorKeys ? colorKeys.split('\n') : []), [allocator, colorKeys])
  const colorOf = (key: string): TabColor => TAB_COLORS[colors.get(key) ?? 0]!
  // Reordered by pointer events, not HTML5 drag and drop: in the desktop app
  // the shell's native drop handler takes every drag over the window (so a
  // dropped file arrives with its real path), and the page never sees a
  // dragover or a drop (.ai/21-app.md § Dropping a file). A press that moves
  // past a few pixels is a drag, and the drag is drawn as it happens (owner,
  // 2026-10-23, translated: "when dragging tabs at the top, you can't see
  // under the mouse that they are moving"): the tab follows the pointer
  // along its own group, raised over the others, which slide apart to show
  // the slot it will land in. Released over the strip it lands there;
  // released off the strip, or on Escape, it slides back and nothing moves.
  // The click that follows the release is not an activation. A tab carries
  // no data-tauri-drag-region of its own, so pressing one never drags the
  // window.
  const [dragging, setDragging] = useState<string | null>(null)
  // The tab whose name is being typed (double-click on an agent's tab).
  const [renaming, setRenaming] = useState<string | null>(null)
  const dragged = useRef(false)
  const stripRef = useRef<HTMLDivElement>(null)
  // The landing of a released tab, run once the reorder it asked for is laid
  // out (before paint, so the tab never flashes at its old offset in its new
  // place), or on the next frame when no render follows.
  const landing = useRef<(() => void) | null>(null)
  useLayoutEffect(() => { landing.current?.() })
  // The tabs the strip's end cuts off (it clips, never scrolls): measured
  // after each layout and on every resize, listed in the overflow menu.
  const rowRef = useRef<HTMLDivElement>(null)
  const [clipped, setClipped] = useState('')
  const tabKeyList = tabs.map((t) => t.id).join(' ')
  useLayoutEffect(() => {
    const row = rowRef.current
    if (!row) return
    const measure = () => {
      const edge = row.getBoundingClientRect().right
      const ids = [...row.querySelectorAll<HTMLElement>('[data-tab-id]')]
        .filter((el) => el.getBoundingClientRect().width > 0 && el.getBoundingClientRect().right > edge + 1)
        .map((el) => el.dataset.tabId!)
        .join(' ')
      setClipped((c) => (c === ids ? c : ids))
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(row)
    return () => ro.disconnect()
  }, [tabKeyList, activeTabId])
  const overflow = useMemo<OverflowItem[]>(() => {
    const cut = new Set(clipped ? clipped.split(' ') : [])
    const list: OverflowItem[] = []
    const sinceBy = new Map<string, number>()
    for (const t of tabs) {
      const label = labels.get(t.id)
      const page = label?.page !== undefined
      // No digit (a numbered tab past ⌘8 but the last), or cut off.
      const undigited = !page && !props.digits?.has(t.id)
      if (!undigited && !cut.has(t.id)) continue
      const sid = label?.inside?.session_id ?? label?.session?.session_id ?? namingLeaf(t).target.sessionId
      const since = sid ? props.waitingSince?.get(sid) : undefined
      if (since !== undefined) sinceBy.set(t.id, since)
      const dot: Dot = label?.file !== undefined || page ? 'idle' : label?.dot ?? 'idle'
      list.push({
        tabId: t.id,
        title: label?.title ?? t.title,
        project: label?.machine !== undefined ? label.folder || label.machine : props.projectName?.(t.projectId),
        dot,
        code: props.jumpCodes?.get(t.id),
        // The inbox (⌘J's list: waiting, or finished and not looked at), or a permission asked here.
        needs: since !== undefined || dot === 'waiting',
      })
    }
    return orderOverflow(list, (id) => sinceBy.get(id))
  }, [tabs, labels, clipped, props.digits, props.waitingSince, props.jumpCodes, props.projectName])
  const press = (id: string) => (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 || (e.target as Element).closest('button')) return
    const el = e.currentTarget
    const pointer = e.pointerId
    const x0 = e.clientX
    const y0 = e.clientY
    dragged.current = false
    let drag: TabDrag | null = null
    const begin = () => {
      // Only along its own group: a browser tab among the browser tabs, any
      // other tab among the rest (the `move` reducer keeps the same rule).
      const page = el.hasAttribute('data-page-tab')
      const row = el.parentElement
      if (!row) return
      const group = [...row.querySelectorAll<HTMLElement>('[data-tab-index]')].filter((t) => t.hasAttribute('data-page-tab') === page)
      const at = group.indexOf(el)
      if (at < 0) return
      const rects = group.map((t) => t.getBoundingClientRect())
      const gap = parseFloat(getComputedStyle(row).columnGap) || 4
      drag = { group, rects, at, slot: at, step: rects[at]!.width + gap, first: Number(group[0]!.dataset.tabIndex) }
      el.style.transition = 'none'
      // Raised over the others: a drop shadow (the tab's own frame is a box
      // shadow, so it stays) and, behind, an opaque fill — a tab behind is
      // see-through, and the tabs it passes would show through it.
      el.style.zIndex = '10'
      el.style.filter = 'drop-shadow(0 3px 8px rgb(0 0 0 / 0.3))'
      if (!el.classList.contains('app-tab-front')) el.style.background = 'color-mix(in srgb, var(--color-fg) 9%, var(--app-chrome-bg))'
      const smooth = reducedMotion() ? 'none' : `transform ${SLIDE_MS}ms ease-out`
      for (const t of group) if (t !== el) t.style.transition = smooth
      // Moves outside the window still reach the drag.
      try { el.setPointerCapture(pointer) } catch { /* jsdom, or the pointer is gone */ }
    }
    const follow = (d: TabDrag, x: number, y: number) => {
      const spans = d.rects.map((o) => ({ start: o.left, size: o.width }))
      const dx = clampOffset(spans, d.at, x - x0)
      el.style.transform = `translateX(${dx}px)`
      // Off the strip the slot closes: a release there moves nothing.
      const slot = overStrip(stripRef.current, x, y) ? slotFor(spans, d.at, dx) : d.at
      d.slot = slot
      d.group.forEach((t, j) => {
        if (j === d.at) return
        const shift = shiftFor(j, d.at, slot, d.step)
        t.style.transform = shift ? `translateX(${shift}px)` : ''
      })
    }
    const onMove = (m: PointerEvent) => {
      if (!dragged.current && Math.hypot(m.clientX - x0, m.clientY - y0) > 4) {
        dragged.current = true
        setDragging(id)
        begin()
      }
      if (drag) follow(drag, m.clientX, m.clientY)
    }
    const finish = (commit: boolean) => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onCancel)
      window.removeEventListener('keydown', onKey, true)
      if (!dragged.current) return
      setDragging(null)
      // A release off every tab clicks no tab, so nothing else would clear it.
      setTimeout(() => { dragged.current = false }, 0)
      const d: TabDrag | null = drag
      if (!d) return
      const slot = commit ? d.slot : d.at
      const from = el.getBoundingClientRect().left
      const quick = reducedMotion()
      landing.current = () => {
        landing.current = null
        // The tabs that made room are already where the reorder puts them;
        // after a cancel they slide back.
        for (const t of d.group) {
          if (t === el) continue
          if (commit) t.style.transition = 'none'
          t.style.transform = ''
        }
        el.style.transform = ''
        const offset = from - el.getBoundingClientRect().left
        if (offset && !quick) {
          el.style.transform = `translateX(${offset}px)`
          void el.offsetWidth
          el.style.transition = `transform ${SLIDE_MS}ms ease-out`
          el.style.transform = ''
        }
        setTimeout(() => {
          for (const t of d.group) t.style.transition = ''
          el.style.zIndex = ''
          el.style.filter = ''
          el.style.background = ''
        }, quick ? 0 : SLIDE_MS + 20)
      }
      if (slot !== d.at) props.onMove(id, d.first + slot)
      requestAnimationFrame(() => landing.current?.())
    }
    const onUp = (u: PointerEvent) => {
      if (drag) follow(drag, u.clientX, u.clientY)
      finish(overStrip(stripRef.current, u.clientX, u.clientY))
    }
    const onCancel = () => finish(false)
    const onKey = (k: KeyboardEvent) => {
      if (k.key !== 'Escape' || !drag) return
      k.preventDefault()
      k.stopPropagation()
      finish(false)
    }
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onCancel)
    window.addEventListener('keydown', onKey, true)
  }
  return (
    <div
      ref={stripRef}
      data-tauri-drag-region
      role="tablist"
      aria-label="Terminals"
      className={`app-strip flex h-[40px] shrink-0 items-end gap-0.5 bg-[var(--app-chrome-bg)] pr-2 ${props.sidebarOpen ? 'pl-2' : 'pl-[max(8px,calc(var(--caprock-traffic-lights-inset,0px)+2px))]'}`}
    >
      <div ref={rowRef} className="flex min-w-0 flex-1 items-end gap-1 overflow-hidden" data-tauri-drag-region>
        {props.dashboard && (
          <div
            role="tab"
            tabIndex={props.dashboard.active ? 0 : -1}
            aria-selected={props.dashboard.active}
            data-dashboard-tab
            onClick={props.dashboard.onActivate}
            onAuxClick={(e) => { if (e.button === 1) props.dashboard!.onClose() }}
            onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') props.dashboard!.onActivate() }}
            title={props.dashboard.label === 'Settings' ? `Settings — ${keys('⌘,')}` : `Dashboard — ${keys('⌘0')}; ${keys('⌘0')} again: Home, at its top`}
            aria-label={props.dashboard.label}
            aria-keyshortcuts={props.dashboard.label === 'Settings' ? undefined : (isMacPlatform() ? 'Meta+0' : 'Control+Shift+0')}
            className={`group relative flex h-[32px] shrink-0 cursor-default select-none items-center gap-1 rounded-t-[9px] px-2 text-[12.5px] transition-colors duration-100 motion-reduce:transition-none ${
              props.dashboard.active ? 'app-tab-front app-tab-dash bg-bg font-semibold text-fg' : 'app-tab-dash text-fg hover:text-fg'
            }`}
          >
            {/* Folded to its icon and its key, so the session tabs keep
              * their names (owner, 2026-10-13, translated: "shrink Dashboard
              * to a collapsed state"); its name is in the tooltip, and its ×
              * shows while it is in front. The key is always drawn, as on
              * every tab (2026-10-14, translated: "I must always see the key
              * combinations next to the tabs"). */}
            {props.dashboard.label === 'Settings'
              ? <SettingsIcon size={15} className="text-accent" />
              : <DashboardIcon size={15} className="text-accent" />}
            <kbd data-tab-key aria-hidden className={`app-kbd-sm${heldClass(true)}`}>{stripKey(props.dashboard.label === 'Settings' ? ',' : '0')}</kbd>
            <button
              type="button"
              aria-label={`Close tab ${props.dashboard.label}`}
              title="Close the dashboard tab"
              onClick={(e) => { e.stopPropagation(); props.dashboard!.onClose() }}
              className={`h-[20px] w-[20px] shrink-0 items-center justify-center rounded-[5px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg ${props.dashboard.active ? 'flex' : 'hidden'}`}
            >
              <CloseIcon size={12} />
            </button>
          </div>
        )}
        {props.pipeline && (
          /* The Pipeline's own tab (owner, 2026-10-15, translated: "I want
           * the Pipeline in the dashboard too, and as a separate page with
           * its own tab — among the system tabs, next to the dashboard"):
           * right after the Dashboard tab, folded to its glyph and its key. */
          <div
            role="tab"
            tabIndex={props.pipeline.active ? 0 : -1}
            aria-selected={props.pipeline.active}
            data-pipeline-tab
            onClick={props.pipeline.onActivate}
            onAuxClick={(e) => { if (e.button === 1) props.pipeline!.onClose() }}
            onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') props.pipeline!.onActivate() }}
            title={`Pipeline — ${keys('⌘P')}; ${keys('⌘P')} again: back to where you were`}
            aria-label="Pipeline"
            aria-keyshortcuts={isMacPlatform() ? 'Meta+P' : 'Control+Shift+P'}
            className={`group relative flex h-[32px] shrink-0 cursor-default select-none items-center gap-1 rounded-t-[9px] px-2 text-[12.5px] transition-colors duration-100 motion-reduce:transition-none ${
              props.pipeline.active ? 'app-tab-front app-tab-sys bg-bg font-semibold text-fg' : 'app-tab-sys text-fg-muted hover:text-fg'
            }`}
          >
            {/* Quiet while behind, so the Dashboard tab beside it is the one
              * the eye finds (owner, 2026-10-28, translated: "I constantly
              * want to look at it and I lose it"); in the accent in front. */}
            <PipelineIcon size={15} className={props.pipeline.active ? 'text-accent' : undefined} />
            {/* Closable from behind too (owner, 2026-10-28, translated: "let
              * it be removable from there"): the key and the × share one
              * slot as on a session tab — the key at rest, the × on hover —
              * so the strip never shifts; ⌘W closes it in front. */}
            <span data-tab-end className="relative flex h-[20px] min-w-[20px] shrink-0 items-center justify-end gap-0.5">
              <kbd data-tab-key aria-hidden className={`app-kbd-sm${heldClass(true)} ${props.pipeline.active ? '' : 'group-hover:invisible group-focus-within:invisible'}`}>{stripKey('P')}</kbd>
              <button
                type="button"
                aria-label="Close tab Pipeline"
                title={`Close the Pipeline tab (${keys('⌘W')} while it is in front); ${keys('⌘P')} opens it again`}
                onClick={(e) => { e.stopPropagation(); props.pipeline!.onClose() }}
                className={`flex h-[20px] w-[20px] shrink-0 items-center justify-center rounded-[5px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg ${props.pipeline.active ? '' : 'absolute right-0 top-0 invisible group-hover:visible group-focus-within:visible'}`}
              >
                <CloseIcon size={12} />
              </button>
            </span>
          </div>
        )}
        {tabs.map((t, i) => {
          const label = labels.get(t.id)
          // A browser tab (ADR-075): a globe and the page's title, in its
          // own group after every other tab — outlined, never filled, with
          // no key, no project and no state — so it never reads as an agent.
          const page = label?.page
          if (page !== undefined) {
            const title = label?.title ?? t.title
            const active = t.id === activeTabId
            const first = i > 0 && labels.get(tabs[i - 1]!.id)?.page === undefined
            return (
              <div
                key={t.id}
                role="tab"
                tabIndex={active ? 0 : -1}
                aria-selected={active}
                aria-label={`Browser · ${title}`}
                data-tab-index={i}
                data-tab-id={t.id}
                data-page-tab
                data-dragging={dragging === t.id || undefined}
                onPointerDown={press(t.id)}
                onClick={() => {
                  if (dragged.current) { dragged.current = false; return }
                  props.onActivate(t.id)
                }}
                onAuxClick={(e) => { if (e.button === 1) props.onDetach(t.id) }}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') props.onActivate(t.id) }}
                title={page ? `${title} · ${page} — a browser tab, not an agent` : 'A new browser tab'}
                className={`group relative flex h-[32px] max-w-[240px] flex-1 basis-[160px] cursor-default select-none items-center gap-1 rounded-t-[9px] pl-2 pr-1 text-[12.5px] transition-colors duration-100 motion-reduce:transition-none app-tab-page ${first ? 'app-tab-page-first' : ''} ${
                  active ? 'app-tab-front min-w-[160px] bg-bg font-semibold text-fg' : 'min-w-[92px] text-fg-muted hover:text-fg'
                }`}
              >
                <JumpBadge tabId={t.id} />
                <GlobeIcon size={13} className={active ? 'text-accent' : 'text-fg-faint'} />
                <span data-row-title className="min-w-[4ch] flex-1 truncate">{title}</span>
                <button
                  type="button"
                  aria-label={`Close browser tab ${title}`}
                  title={`Close the browser tab (${keys('⌘W')})`}
                  onClick={(e) => { e.stopPropagation(); props.onDetach(t.id) }}
                  className={`flex h-[20px] w-[20px] shrink-0 items-center justify-center rounded-[5px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg ${active ? '' : 'invisible group-hover:visible group-focus-within:visible'}`}
                >
                  <CloseIcon size={12} />
                </button>
              </div>
            )
          }
          // A file tab is named by the file; its tooltip is the whole path.
          const file = label?.file
          const s = label?.session
          const isShell = !!label?.isShell
          // A shell's tab is its icon, so the agents stand out in the strip
          // (owner, 2026-12-09, translated: "make shells more modest in size,
          // they stand out like this"; "shrink a shell down to its icon"): a
          // faint >_ and, beside it, the one word for what it holds — the
          // name the user gave it, else what runs at its prompt (a tunnel,
          // ssh); an idle shell is the icon alone. No jump key, no project:
          // both are in its tooltip. A shell with an agent in it is named
          // after that agent like any agent's tab.
          const slim = isShell && label?.file === undefined && !label?.inside
          const title = label?.title ?? t.title
          const active = t.id === activeTabId
          const project = props.projectName?.(t.projectId)
          const digit = props.digits?.get(t.id)
          // A tab is named by its session — the name is what matters (owner,
          // 2026-10-13, translated: "the session name is very important … I
          // don't care which agent it is"). The project is its short name
          // after the title, in the project's colour; the agent is in the
          // tooltip only. A file tab keeps the file name; a quick chat has
          // no project. State shows only when it asks something of you
          // (2026-10-14, translated: "the indicators tell me nothing at
          // all, literally zero"): an amber dot before the title while the
          // session waits on you, a red one when it loops or failed;
          // working and idle show nothing. Never a top bar: the bar, the
          // fill and the bold title belong to the tab in front alone
          // (2026-10-15, translated: "I don't understand where I am").
          const named = file === undefined && !label?.chat && project !== undefined && label?.machine === undefined
          // A session on another computer asks for you the same way, from its computer's list.
          const marked = s ?? label?.remote
          const alert = file !== undefined || !marked ? undefined : label?.dot === 'waiting' ? 'waiting' : sessionHealth(label?.inside ?? marked) === 'error' ? 'error' : label?.dot === 'looping' ? 'looping' : undefined
          // A shell named after the agent running in it says so on hover:
          // "… · Claude Code · in Shell 1" (owner, 2026-11-20).
          const inside = label?.inside
          const agent = file === undefined ? (inside ? `${agentGlyphLabel(inside.agent, false)} · in ${label?.shellName ?? 'a shell'}` : agentGlyphLabel(s?.agent, isShell)) : undefined
          const rename = renameOf(label)
          const tip = [file ?? title, agent, label?.branch, label?.machine !== undefined ? [label.folder, `on ${label.machine}`].filter(Boolean).join(' ') : project].filter(Boolean).join(' · ') + (alert ? ` — ${ALERT_WORD[alert]}` : '') + (digit ? ` — ${keys(`⌘${digit}`)}` : '')
          if (slim) {
            const short = label?.shellShort ?? ''
            return (
              <div
                key={t.id}
                role="tab"
                tabIndex={active ? 0 : -1}
                aria-selected={active}
                data-tab-index={i}
                data-tab-id={t.id}
                aria-label={project ? `${title} · ${project}` : title}
                aria-description={alert ? ALERT_WORD[alert] : undefined}
                data-dragging={dragging === t.id || undefined}
                onPointerDown={press(t.id)}
                onClick={() => {
                  if (dragged.current) { dragged.current = false; return }
                  props.onActivate(t.id)
                }}
                onAuxClick={(e) => { if (e.button === 1) props.onDetach(t.id) }}
                onDoubleClick={rename ? () => setRenaming(t.id) : undefined}
                onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') props.onActivate(t.id) }}
                onPointerEnter={active || !s ? undefined : () => props.onWarm?.(t.id)}
                onFocus={active || !s ? undefined : () => props.onWarm?.(t.id)}
                title={tip}
                data-project={t.projectId}
                data-session-id={s?.session_id}
                data-tab-slim=""
                className={`group relative flex h-[32px] min-w-[30px] max-w-[180px] shrink-0 cursor-default select-none items-center justify-center gap-1 rounded-t-[9px] px-2 text-[11.5px] transition-colors duration-100 motion-reduce:transition-none ${
                  active ? 'app-tab-front app-slab text-fg-muted' : 'app-tab-back text-fg-faint hover:text-fg-muted'
                }`}
              >
                <JumpBadge tabId={t.id} />
                <span data-tab-shell-icon aria-hidden className="relative flex shrink-0">
                  <TerminalIcon size={13} className="text-fg-faint" />
                  {alert && <span data-tab-alert={alert} aria-hidden className={`absolute -right-[4px] -top-[3px] inline-block h-[7px] w-[7px] rounded-full ${ALERT_DOT[alert]}`} />}
                </span>
                {renaming === t.id && rename
                  ? <RenameField of={rename} onDone={() => setRenaming(null)} />
                  : short && <span data-row-title className="min-w-0 truncate">{short}</span>}
                <HotMark sessionId={s?.session_id} />
                <QueuedMark sessionId={s?.session_id} />
                {/* × on the tab in front only. Behind, a tab this narrow has
                  * no room for one beside the icon, and one laid over it on
                  * hover sat where a click lands — closing the shell, a tunnel
                  * with it, instead of bringing it forward. Behind, a middle
                  * click closes it. */}
                {active && (
                  <button
                    type="button"
                    aria-label={`${closeWord(false, true)} ${title}`}
                    title={closeTitle(false, true, false, false)}
                    onClick={(e) => { e.stopPropagation(); props.onDetach(t.id) }}
                    className="flex h-[20px] w-[20px] shrink-0 items-center justify-center rounded-[5px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg"
                  >
                    <CloseIcon size={12} />
                  </button>
                )}
              </div>
            )
          }
          return (
            <div
              key={t.id}
              role="tab"
              tabIndex={active ? 0 : -1}
              aria-selected={active}
              data-tab-index={i}
              data-tab-id={t.id}
              aria-label={label?.machine !== undefined ? `${title} · on ${label.machine}` : project && file === undefined ? `${title} · ${project}` : undefined}
              aria-description={alert ? ALERT_WORD[alert] : undefined}
              data-dragging={dragging === t.id || undefined}
              onPointerDown={press(t.id)}
              onClick={() => {
                if (dragged.current) { dragged.current = false; return }
                props.onActivate(t.id)
              }}
              onAuxClick={(e) => { if (e.button === 1) props.onDetach(t.id) }}
              onDoubleClick={rename ? () => setRenaming(t.id) : undefined}
              onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') props.onActivate(t.id) }}
              onPointerEnter={active || !s ? undefined : () => props.onWarm?.(t.id)}
              onFocus={active || !s ? undefined : () => props.onWarm?.(t.id)}
              title={tip}
              data-project={t.projectId}
              data-remote-tab={label?.machine !== undefined ? '' : undefined}
              data-session-id={s?.session_id}
              className={`group relative flex h-[32px] max-w-[340px] flex-1 basis-[220px] cursor-default select-none items-center gap-1 rounded-t-[9px] pl-2 pr-1 text-[12.5px] transition-colors duration-100 motion-reduce:transition-none ${
                active ? (file !== undefined ? 'app-tab-front min-w-[232px] bg-bg font-semibold text-fg' : 'app-tab-front min-w-[232px] app-slab font-semibold text-fg') : 'app-tab-back min-w-[92px] text-fg-muted hover:text-fg'
              }`}
            >
              <JumpBadge tabId={t.id} />
              {file !== undefined && <FileIcon size={13} className="text-fg-faint" />}
              {/* A shell's tab says so at a glance: >_ before its name, as
                * faint as a file's icon (owner, 2026-12-07). An agent's tab
                * has none. */}
              {file === undefined && isShell && <span data-tab-shell-icon aria-hidden className="flex shrink-0"><TerminalIcon size={13} className="text-fg-faint" /></span>}
              {alert &&<span data-tab-alert={alert} aria-hidden className={`mx-0.5 inline-block h-[8px] w-[8px] shrink-0 rounded-full ${ALERT_DOT[alert]}`} />}
              {renaming === t.id && rename
                ? <RenameField of={rename} onDone={() => setRenaming(null)} />
                : <span data-row-title className={`flex-1 truncate ${active ? 'min-w-[16ch]' : 'min-w-[4ch]'}`}>{title}</span>}
              {/* Its project, faint after the name: fixed, never edited
                * (owner, 2026-10-14). Whole while the tab has room — the
                * title is cut first, down to a few letters — and it scrolls
                * on hover when even that is not enough. */}
              {/* A session on another computer: that computer's tag, as its
                * sidebar rows carry it, in place of a project (issue #1085). */}
              {/* Its folder there first, as a project is named here, then the tag. */}
              {label?.machine !== undefined
                ? <>{label.folder && <TabProject name={label.folder} color={colorOf(`${label.machine}/${label.folder}`)} />}<MachineTag name={label.machine} /></>
                : named && <TabProject name={project} color={colorOf(t.projectId)} />}
              {file === undefined && <HotMark sessionId={s?.session_id} />}
              {file === undefined && <QueuedMark sessionId={s?.session_id} />}
              {/* The jump key and the × share one slot at the right end, so
                * nothing moves the title: the key at rest, the × on hover.
                * The tab in front shows both, side by side: every tab says
                * its key (owner, 2026-10-14, translated: "not every tab
                * shows the key combination"). */}
              <span data-tab-end className="relative flex h-[20px] min-w-[20px] shrink-0 items-center justify-end gap-0.5">
                {digit && (
                  <kbd data-tab-key aria-hidden className={`app-kbd-sm${heldClass()} ${active ? '' : 'group-hover:invisible group-focus-within:invisible'}`}>{tabKey(digit)}</kbd>
                )}
                <button
                  type="button"
                  aria-label={`${closeWord(file !== undefined, isShell)} ${title}`}
                  title={closeTitle(file !== undefined, isShell, !!label?.chat, !!label?.session?.owned && label.session.status !== 'ended')}
                  onClick={(e) => { e.stopPropagation(); props.onDetach(t.id) }}
                  className={`flex h-[20px] w-[20px] shrink-0 items-center justify-center rounded-[5px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg ${active ? '' : 'absolute right-0 top-0 invisible group-hover:visible group-focus-within:visible'}`}
                >
                  <CloseIcon size={12} />
                </button>
              </span>
            </div>
          )
        })}
        <div className="mb-[5px] ml-1.5 flex shrink-0 items-center">
          <NewMenu title={`New terminal ${keys('⌘T')}`} items={props.newItems ?? [
            { id: 'agent', label: 'New agent', hint: keys('⇧⌘N'), icon: <PlusIcon size={13} />, run: props.onNewAgent },
            { id: 'shell', label: 'New terminal', hint: keys('⌘T'), icon: <TerminalIcon size={13} />, run: props.onNewShell },
          ]} />
        </div>
      </div>
      {/* Past ⌘1–9 and the strip's end (owner, 2026-12-16): the tabs with no
        * digit or cut off, behind "+N ▾", and what waits on you, a click
        * from Next waiting. Outside the clipped row, so they never go. */}
      {(overflow.length > 0 || (props.waitingCount ?? 0) > 0) && (
        <div className="mb-[5px] ml-1 flex shrink-0 items-center gap-0.5">
          <TabOverflow items={overflow} onActivate={props.onActivate} />
          {props.onNextWaiting && <WaitingChip count={props.waitingCount ?? 0} onClick={props.onNextWaiting} />}
        </div>
      )}
      <div className="mb-1 flex shrink-0 items-center gap-0.5">
        {props.paneTools !== false && props.onView && (() => {
          // One quiet icon, no words (owner, 2026-10-20, variant A): it shows
          // the other view — a terminal glyph over the chat, a chat bubble
          // over the terminal — and one click flips to it. Two views of one
          // session: the terminal stays mounted under the chat, and
          // switching types nothing into it.
          const other = (props.view ?? 'terminal') === 'chat' ? 'terminal' : 'chat'
          const label = other === 'terminal' ? 'Show as terminal' : 'Show as chat'
          return (
            <button type="button" data-view-switch data-view={other} title={label} aria-label={label} onClick={() => props.onView!(other)}
              className="flex h-[28px] w-[28px] items-center justify-center rounded-[7px] text-fg-muted transition-colors duration-100 hover:bg-[var(--app-row-hover)] hover:text-fg motion-reduce:transition-none">
              {other === 'terminal' ? <TerminalIcon size={15} /> : <ChatIcon size={15} />}
            </button>
          )
        })()}
        {props.paneTools !== false && <StripButton label={`Inspector (${keys('⌘I')})`} pressed={props.inspectorOpen} onClick={props.onToggleInspector} shortcut={keys('⌘I')}><InspectorIcon size={15} /></StripButton>}
      </div>
    </div>
  )
}

/** A strip button; one with a `shortcut` draws its key beside the icon (off macOS under it). */
function StripButton({ label, onClick, pressed, shortcut, children }: { label: string; onClick: () => void; pressed?: boolean; shortcut?: string; children: ReactNode }) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      aria-pressed={pressed}
      onClick={onClick}
      className={`relative flex h-[28px] items-center justify-center gap-1.5 rounded-[7px] transition-colors duration-100 motion-reduce:transition-none ${shortcut && keyChipMode() === 'always' ? 'px-1.5' : 'w-[28px]'} ${
        pressed ? 'bg-[var(--app-row-active)] text-fg' : 'text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg'
      }`}
    >
      {children}
      {shortcut && <kbd data-strip-key aria-hidden className={`app-kbd-key app-kbd-below ${revealClass()}`}>{shortcut}</kbd>}
    </button>
  )
}

/** Every open tab's panes; only the tab in front is visible. */
export const TerminalStack = memo(function TerminalStack({
  tabs,
  visibleTabId,
  covered = false,
  onPaneStatus,
  onPaneExit,
  onPaneGone,
  onPaneEarlyExit,
  sessions,
  permissions,
  onFocusPane,
  onClosePane,
  onResize,
  renderFile,
  renderObserve,
  renderPage,
  renderRemote,
  chats,
  onChatClose,
  onChatRestart,
  onChatHintDismiss,
  onEndedResume,
  onEndedDismiss,
}: {
  tabs: Tab[]
  /** The tab shown, or undefined when the workspace itself is hidden. */
  visibleTabId?: string
  /**
   * A view covers the tab shown (the chat, Changes, a comparison): its panel
   * is hidden as if another tab were in front — output held, no WebGL canvas
   * drawn under the cover — and shown again the same way when it goes.
   */
  covered?: boolean
  /** What a file tab shows (components/FileView.tsx); stable, as the stack is memoised. */
  renderFile?: (tab: Tab, leaf: PaneLeaf, visible: boolean) => ReactNode
  /** What a watched session's tab shows (components/ObservePane.tsx): its conversation, read-only, no terminal. */
  renderObserve?: (tab: Tab, leaf: PaneLeaf, visible: boolean) => ReactNode
  /** What a browser tab shows (components/BrowserView.tsx): a web page, apart from the agents (ADR-075). */
  renderPage?: (tab: Tab, leaf: PaneLeaf, visible: boolean) => ReactNode
  /** What a session on another computer shows (components/RemoteSessionPane.tsx): its Session view through the machine proxy. */
  renderRemote?: (tab: Tab, leaf: PaneLeaf, visible: boolean) => ReactNode
  onPaneStatus?: (sessionId: string, s: PaneStatus) => void
  /** The session's program exited; the workspace replaces it with a shell, or closes it when somebody ended it on purpose (`stopped`). */
  onPaneExit?: (sessionId: string, unexpected?: boolean, stopped?: boolean) => void
  /** The daemon no longer holds the session (TerminalPane onGone). */
  onPaneGone?: (sessionId: string) => void
  /** Its program exited at once: Try again started `newId` in its place, or Close (null) (TerminalPane onEarlyExit). */
  onPaneEarlyExit?: (sessionId: string, newId: string | null) => void
  /** For the header a pane gets once its tab is split (F15). */
  sessions?: ReadonlyMap<string, SessionSummary>
  permissions?: ReadonlySet<string>
  onFocusPane?: (tabId: string, paneId: string) => void
  onClosePane?: (tabId: string, paneId: string) => void
  onResize?: (tabId: string, splitId: string, sizes: number[]) => void
  /** Quick chats among the panes, by session id: the hint above, the ended state over (components/QuickChatPane.tsx). */
  chats?: ReadonlyMap<string, ChatPane>
  /** An ended chat's Close tab. */
  onChatClose?: (tabId: string, paneId: string) => void
  /** An ended chat's Start again: a new chat in its place. */
  onChatRestart?: (sessionId: string) => void
  onChatHintDismiss?: () => void
  /** Resume on a shell's ended-agent line (components/EndedNotice.tsx): the conversation continues in its place. */
  onEndedResume?: (shellId: string, ended: EndedAgent) => Promise<void> | void
  /** Its ×: the line goes, the shell stays. */
  onEndedDismiss?: (shellId: string) => void
}) {
  // The panes' callbacks, stable for the life of the stack: the workspace
  // hands new ones whenever its session list changes (several times a second
  // with agents at work), and a new callback would redraw every terminal pane
  // of every tab for nothing (PaneTerminal).
  const statusRef = useRef(onPaneStatus)
  statusRef.current = onPaneStatus
  const exitRef = useRef(onPaneExit)
  exitRef.current = onPaneExit
  const paneStatus = useCallback((id: string, s: PaneStatus) => statusRef.current?.(id, s), [])
  const paneExit = useCallback((id: string, unexpected?: boolean, stopped?: boolean) => exitRef.current?.(id, unexpected, stopped), [])
  const goneRef = useRef(onPaneGone)
  goneRef.current = onPaneGone
  const paneGone = useCallback((id: string) => goneRef.current?.(id), [])
  const earlyRef = useRef(onPaneEarlyExit)
  earlyRef.current = onPaneEarlyExit
  const paneEarly = useCallback((id: string, newId: string | null) => earlyRef.current?.(id, newId), [])
  const chatRef = useRef({ onChatClose, onChatRestart, onChatHintDismiss })
  chatRef.current = { onChatClose, onChatRestart, onChatHintDismiss }
  const chatClose = useCallback((tabId: string, paneId: string) => chatRef.current.onChatClose?.(tabId, paneId), [])
  const chatRestart = useCallback((id: string) => chatRef.current.onChatRestart?.(id), [])
  const hintDismiss = useCallback(() => chatRef.current.onChatHintDismiss?.(), [])
  const endedRef = useRef({ onEndedResume, onEndedDismiss })
  endedRef.current = { onEndedResume, onEndedDismiss }
  const endedResume = useCallback((id: string, e: EndedAgent) => endedRef.current.onEndedResume?.(id, e), [])
  const endedDismiss = useCallback((id: string) => endedRef.current.onEndedDismiss?.(id), [])
  const [composer] = useComposerEnabled()
  return (
    // The terminal slab is each terminal tab's own ground; a file tab reads
    // on the page's, in the app's theme.
    <div className="relative h-full w-full">
      {tabs.map((t) => {
        const shown = t.id === visibleTabId && !covered
        return (
        <div key={t.id} className={`absolute inset-0 ${t.root.type === 'pane' && ownTab(t.root.target) ? 'bg-bg' : 'app-slab'}`} hidden={!shown} data-tab-panel={t.id}>
          {t.root.type === 'pane' && t.root.target.kind === 'page' ? renderPage?.(t, t.root, shown)
            : t.root.type === 'pane' && t.root.target.kind === 'remote' ? renderRemote?.(t, t.root, shown)
            : t.root.type === 'pane' && (t.root.target.kind === 'file' || t.root.target.kind === 'files') ? renderFile?.(t, t.root, shown)
            : t.root.type === 'pane' && t.root.target.kind === 'observe' ? renderObserve?.(t, t.root, shown) : <PaneView
            node={t.root}
            visible={shown}
            ctx={{
              tab: t,
              split: t.root.type === 'split',
              onPaneStatus: onPaneStatus && paneStatus,
              onPaneExit: onPaneExit && paneExit,
              onPaneGone: onPaneGone && paneGone,
              onPaneEarlyExit: onPaneEarlyExit && paneEarly,
              sessions,
              permissions,
              onFocusPane: onFocusPane && ((paneId: string) => onFocusPane(t.id, paneId)),
              onClosePane: onClosePane && ((paneId: string) => onClosePane(t.id, paneId)),
              onResize: onResize && ((splitId: string, sizes: number[]) => onResize(t.id, splitId, sizes)),
              chats,
              onChatClose: (paneId: string) => chatClose(t.id, paneId),
              onChatRestart: chatRestart,
              onChatHintDismiss: hintDismiss,
              onEndedResume: endedResume,
              onEndedDismiss: endedDismiss,
              composer,
              renderPage,
            }}
          />}
        </div>
        )
      })}
    </div>
  )
})

interface PaneCtx {
  tab: Tab
  /** The tab holds more than one pane: each gets a header and the focused one a ring. */
  split: boolean
  onPaneStatus?: (sessionId: string, s: PaneStatus) => void
  sessions?: ReadonlyMap<string, SessionSummary>
  permissions?: ReadonlySet<string>
  /** The session's program exited; the workspace replaces it with a shell, or closes it when somebody ended it on purpose (`stopped`). */
  onPaneExit?: (sessionId: string, unexpected?: boolean, stopped?: boolean) => void
  onPaneGone?: (sessionId: string) => void
  onPaneEarlyExit?: (sessionId: string, newId: string | null) => void
  onFocusPane?: (paneId: string) => void
  onClosePane?: (paneId: string) => void
  onResize?: (splitId: string, sizes: number[]) => void
  chats?: ReadonlyMap<string, ChatPane>
  onChatClose?: (paneId: string) => void
  onChatRestart?: (sessionId: string) => void
  onChatHintDismiss?: () => void
  onEndedResume?: (shellId: string, ended: EndedAgent) => Promise<void> | void
  onEndedDismiss?: (shellId: string) => void
  /** The composer is switched on (Settings → Look & input → Terminal). */
  composer?: boolean
  /** A phone preview in the split: its browser view (lib/devservers, components/BrowserView.tsx). */
  renderPage?: (tab: Tab, leaf: PaneLeaf, visible: boolean) => ReactNode
}

/** A Claude Code session (an absent agent is one): its terminal shows the input-box band. */
const isClaude = (agent?: string) => !agent || agent === 'claude'

function PaneView({ node, visible, ctx }: { node: PaneNode; visible: boolean; ctx: PaneCtx }) {
  if (node.type === 'pane' && node.target.kind === 'page') {
    // A phone preview beside a terminal: its own toolbar is its header.
    const focused = ctx.tab.focusedPaneId === node.id
    return (
      <div
        className="flex h-full w-full flex-col bg-bg"
        data-pane={node.id}
        data-focused={focused || undefined}
        onFocusCapture={() => { if (!focused) ctx.onFocusPane?.(node.id) }}
        onMouseDown={() => { if (!focused) ctx.onFocusPane?.(node.id) }}
      >
        {ctx.renderPage?.(ctx.tab, node, visible)}
      </div>
    )
  }
  if (node.type === 'pane') {
    const id = node.target.sessionId
    const focused = ctx.tab.focusedPaneId === node.id || (!ctx.split)
    // The composer: switched on, and an agent Caprock started (rule 7).
    const cs = ctx.composer ? ctx.sessions?.get(id) : undefined
    const withComposer = !!cs && node.target.kind !== 'shell' && composerFits(cs)
    // An agent Caprock started, live, whatever the composer (rule 7).
    const own = ctx.sessions?.get(id)
    const owned = !!own && node.target.kind !== 'shell' && composerFits(own)
    const term = <PaneTerminal id={id} visible={visible} focused={focused} onPaneStatus={ctx.onPaneStatus} onPaneExit={ctx.onPaneExit} onPaneGone={ctx.onPaneGone} onPaneEarlyExit={ctx.onPaneEarlyExit}
      composer={withComposer} agent={cs?.agent} asking={withComposer && !!ctx.permissions?.has(id)}
      status={cs?.status} model={cs?.model} modelName={cs?.model_display} effort={cs?.effort}
      inputBox={node.target.kind !== 'shell' && isClaude(ctx.sessions?.get(id)?.agent)} shellHint={node.target.kind === 'shell'}
      voiceRestart={node.target.kind === 'session' && voiceTab({ shell: false, agent: own?.agent, owned })} queue={owned} />
    // A session stopped at its plan's limit, or whose automatic move is held
    // back by background work: the one-line strip under it (ADR-090).
    const limited = node.target.kind === 'session' && own && (atLimit(own) || moveHeld(own)) ? <LimitStrip session={own} /> : null
    // A turn ended on an API error Caprock resumed, or gave up on (ADR-105).
    const apiErr = node.target.kind === 'session' && own?.api_error ? <ApiErrorStrip session={own} /> : null
    // A shell that took over an agent that ended unexpectedly: its line on top (lib/endedAgent.ts).
    const gone = node.target.kind === 'shell' && node.target.ended && !node.target.ended.dismissed ? node.target.ended : undefined
    const notice = gone && (
      <EndedNotice ended={gone} onResume={() => ctx.onEndedResume?.(id, gone)} onDismiss={() => ctx.onEndedDismiss?.(id)} />
    )
    const chat = ctx.chats?.get(id)
    const ended = chat?.ended && (
      <ChatEnded visible={visible && focused} onClose={() => ctx.onChatClose?.(node.id)} onRestart={() => ctx.onChatRestart?.(id)} />
    )
    // One shape whether or not the pane is a chat: the terminal's place in
    // the tree never changes, so learning that it is one (the session list
    // answers after the tab opens) does not remount and reconnect it.
    if (!ctx.split) {
      return (
        <div className="flex h-full w-full flex-col">
          {chat?.hint && !chat.ended && <ChatHint text={chat.hint} onDismiss={() => ctx.onChatHintDismiss?.()} />}
          {notice}
          <div className="relative min-h-0 flex-1">
            {term}
            {ended}
          </div>
          {apiErr}
          {limited}
        </div>
      )
    }
    const s = ctx.sessions?.get(id)
    const isShell = node.target.kind === 'shell' || s?.kind === 'shell'
    // A shell is named as its tab is (lib/tablabels.ts): after the agent in it, else its own name.
    const inner = isShell && s?.agent_session_id ? ctx.sessions?.get(s.agent_session_id) : undefined
    const title = inner && inner.status !== 'ended'
      ? sessionTitle(inner)
      : `${isShell && node.target.name ? node.target.name : s ? sessionTitle(s) : isShell ? 'shell' : 'session'}${isShell && s?.program ? ` · ${s.program}` : ''}`
    return (
      <div
        className="flex h-full w-full flex-col"
        data-pane={node.id}
        data-focused={focused || undefined}
        onFocusCapture={() => { if (!focused) ctx.onFocusPane?.(node.id) }}
        onMouseDown={() => { if (!focused) ctx.onFocusPane?.(node.id) }}
      >
        <div className={`flex h-[24px] shrink-0 items-center gap-1.5 bg-term-bg pl-3 pr-1 text-[11.5px] ${focused ? 'text-fg' : 'text-fg-faint'}`}>
          <StatusDot dot={s ? dotOf(s, !!ctx.permissions?.has(s.session_id)) : 'idle'} />
          <AgentGlyph agent={s?.agent} shell={isShell} />
          <span className="min-w-0 flex-1 truncate">{title}</span>
          <button
            type="button"
            aria-label={isShell ? `Close shell ${title}` : `Close pane ${title} — ${s?.owned && s.status !== 'ended' ? 'keep the agent running or end it' : 'the agent keeps running'}`}
            title={isShell ? `Close shell (${keys('⌘W')})` : `Close pane (${keys('⌘W')}) — ${s?.owned && s.status !== 'ended' ? 'keep the agent running or end it' : 'the agent keeps running'}`}
            onClick={(e) => { e.stopPropagation(); ctx.onClosePane?.(node.id) }}
            className="flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-[4px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg"
          >
            <CloseIcon size={11} />
          </button>
        </div>
        {notice}
        <div className="relative min-h-0 flex-1">
          {term}
          {ended}
          {/* The focused pane carries a ring; the others dim a little, as in Ghostty. */}
          <div aria-hidden className={`pointer-events-none absolute inset-0 ${focused ? 'shadow-[inset_0_0_0_1px_rgba(231,187,99,0.45)]' : 'bg-black/15'}`} />
        </div>
        {apiErr}
        {limited}
      </div>
    )
  }
  return <SplitView node={node} visible={visible} ctx={ctx} />
}

/**
 * A pane's terminal, redrawn only when what it shows changes: its session,
 * whether its tab is in front, whether it has the keyboard. The stack's
 * callbacks are stable (TerminalStack), so a new session list — the sidebar's
 * dots moving — does not reach a terminal.
 */
const PaneTerminal = memo(function PaneTerminal({ id, visible, focused, onPaneStatus, onPaneExit, onPaneGone, onPaneEarlyExit, composer = false, agent, asking = false, status, model, modelName, effort, inputBox = false, shellHint = false, voiceRestart = false, queue = false }: {
  id: string
  visible: boolean
  focused: boolean
  onPaneStatus?: (sessionId: string, s: PaneStatus) => void
  onPaneExit?: (sessionId: string, unexpected?: boolean, stopped?: boolean) => void
  onPaneGone?: (sessionId: string) => void
  onPaneEarlyExit?: (sessionId: string, newId: string | null) => void
  /** Primitives, so the memo still holds while the session list moves. */
  composer?: boolean
  agent?: string
  asking?: boolean
  status?: SessionSummary['status']
  model?: string
  modelName?: string
  effort?: string
  /** A Claude Code session: the faint band behind its input box. */
  inputBox?: boolean
  /** A shell: the hint under its prompt while it is empty (lib/newshellhint). */
  shellHint?: boolean
  /** An agent tab on a Claude Code session Caprock started: the voice restart strip (lib/termvoice). */
  voiceRestart?: boolean
  /** An agent Caprock started: its queue under the terminal (components/TerminalQueue). */
  queue?: boolean
}) {
  const onStatus = useMemo(() => onPaneStatus && ((s: PaneStatus) => onPaneStatus(id, s)), [onPaneStatus, id])
  const onExit = useMemo(() => onPaneExit && ((_code: number, unexpected?: boolean, stopped?: boolean) => onPaneExit(id, unexpected, stopped)), [onPaneExit, id])
  const onGone = useMemo(() => onPaneGone && (() => onPaneGone(id)), [onPaneGone, id])
  const onEarlyExit = useMemo(() => onPaneEarlyExit && ((newId: string | null) => onPaneEarlyExit(id, newId)), [onPaneEarlyExit, id])
  const box = useMemo<PaneComposer | undefined>(() => (composer
    // composerFits: the session is owned, live and attached.
    ? { agent, asking, model: status && model ? { session_id: id, agent, status, owned: true, detached: false, model, model_display: modelName, effort } : undefined }
    : undefined), [composer, agent, asking, id, status, model, modelName, effort])
  return <TerminalPane sessionId={id} active={visible} focused={focused} onStatus={onStatus} onExit={onExit} onGone={onGone} onEarlyExit={onEarlyExit} composer={box} inputBox={inputBox} shellHint={shellHint} voiceRestart={voiceRestart} queue={queue} />
})

/** A split's children with a divider between each pair, dragged or moved with the arrow keys. */
function SplitView({ node, visible, ctx }: { node: PaneSplit; visible: boolean; ctx: PaneCtx }) {
  const box = useRef<HTMLDivElement>(null)
  // While dragging, the sizes live here and reach the workspace on release.
  const [draft, setDraft] = useState<number[] | null>(null)
  const sizes = draft ?? node.sizes
  const row = node.direction === 'row'
  const moved = (i: number, at: number): number[] | null => {
    const before = sizes.slice(0, i - 1).reduce((a, v) => a + v, 0)
    const pair = sizes[i - 1]! + sizes[i]!
    const left = Math.min(pair - 0.1, Math.max(0.1, at - before))
    const next = sizes.slice()
    next[i - 1] = left
    next[i] = pair - left
    return next
  }
  const drag = (i: number) => (e: ReactPointerEvent<HTMLDivElement>) => {
    const el = box.current
    if (!el) return
    e.preventDefault()
    const r = el.getBoundingClientRect()
    let last: number[] | null = null
    const onMove = (m: PointerEvent) => {
      const at = row ? (m.clientX - r.left) / r.width : (m.clientY - r.top) / r.height
      last = moved(i, at)
      setDraft(last)
    }
    const onUp = () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      if (last) ctx.onResize?.(node.id, last)
      setDraft(null)
    }
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
  }
  const nudge = (i: number) => (e: ReactKeyboardEvent<HTMLDivElement>) => {
    const step = { ArrowLeft: -0.05, ArrowUp: -0.05, ArrowRight: 0.05, ArrowDown: 0.05 }[e.key]
    if (step === undefined) return
    e.preventDefault()
    const at = sizes.slice(0, i).reduce((a, v) => a + v, 0) + step
    const next = moved(i, at)
    if (next) ctx.onResize?.(node.id, next)
  }
  return (
    <div ref={box} className={`flex h-full w-full ${row ? 'flex-row' : 'flex-col'}`}>
      {node.children.map((c, i) => (
        <Fragment key={c.id}>
          {i > 0 && (
            <div
              role="separator"
              aria-orientation={row ? 'vertical' : 'horizontal'}
              aria-label="Resize panes"
              aria-valuenow={Math.round(sizes.slice(0, i).reduce((a, v) => a + v, 0) * 100)}
              tabIndex={0}
              onPointerDown={drag(i)}
              onKeyDown={nudge(i)}
              className={`group relative z-10 shrink-0 bg-[var(--app-hairline-strong)] outline-none focus-visible:bg-accent ${row ? 'w-px cursor-col-resize' : 'h-px cursor-row-resize'}`}
            >
              <span aria-hidden className={`absolute ${row ? '-left-[3px] -right-[3px] inset-y-0' : '-top-[3px] -bottom-[3px] inset-x-0'}`} />
            </div>
          )}
          <div style={{ flex: `${sizes[i] ?? 1 / node.children.length} 1 0px` }} className="relative min-h-0 min-w-0">
            <PaneView node={c} visible={visible} ctx={ctx} />
          </div>
        </Fragment>
      ))}
    </div>
  )
}

