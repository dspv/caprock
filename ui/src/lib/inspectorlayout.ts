/**
 * The right panel's layout, per session (owner, 2026-12-02, translated: "For
 * different sessions I may set up the right panel my own way. I'd like those
 * settings kept if I changed something, and switched together with switching
 * sessions. But it must be fast: not loading, shown at once as configured";
 * then: "not the panel's width but the order of the blocks and their state").
 *
 * A layout is what the viewer can change in the cockpit: each section folded
 * or open (lib/cockpitlooks), the sections' order (lib/cockpitorder), the
 * Spend section's choices (lib/spendview SpendPrefs) and the CI block's view
 * (PRs · Ring · By OS) and *Expand*. The global layout is those stores as
 * they were. A session draws the global one until something is changed in
 * the panel while it is in front: the change makes the session its own copy,
 * the global layout as it was with the change on top, and every later change
 * there goes to that copy alone. *Reset layout* drops the copy; *Make
 * default* makes it the global layout and drops it.
 *
 * Instant: every copy is read from localStorage once, into a map, on the
 * first read, and each hook reads it synchronously (useSyncExternalStore) —
 * the first render of a session's panel already has its layout. Bounded: the
 * LAYOUT_CAP copies used last are kept, the rest dropped.
 *
 * Not here: the panel's width (fixed, `--app-inspector-w`) and whether it is
 * open (⌘I) stay global — either one per session would move the terminal's
 * edge and resize it on every switch. The Spend section's period and scope
 * were per session already (lib/spendview useSpendPick).
 */
import { createContext, useContext, useSyncExternalStore } from 'react'
import { getLooks, normalizeLooks, setLooks, subscribeLooks, type CockpitLooks, type Look } from './cockpitlooks'
import { getOrder, normalizeOrder, setOrder, subscribeOrder, type CockpitSection } from './cockpitorder'
import { getSpendPrefs, normalizeSpendPrefs, setSpendPrefs, subscribeSpendPrefs, type SpendPrefs } from './spendview'
import { readCockpitCITall, readCockpitCIView, saveCockpitCITall, saveCockpitCIView, type CockpitCIView } from './ci'
import { onMemoryReset } from './memoryResets'

export interface PanelLayout {
  looks: CockpitLooks
  order: CockpitSection[]
  spend: SpendPrefs
  ciView: CockpitCIView
  ciTall: boolean
}

export const LAYOUTS_KEY = 'caprock.app.inspector-layouts'
/** How many sessions keep their own layout: the ones used last. */
export const LAYOUT_CAP = 200
/** A copy is marked used again at most this often, so switching tabs writes nothing most of the time. */
const TOUCH_MS = 60_000

interface Entry { at: number; layout: PanelLayout }

/** The session whose panel a component is drawn in; undefined is the global layout. */
export const LayoutSession = createContext<string | undefined>(undefined)

export function useLayoutSession(): string | undefined {
  return useContext(LayoutSession)
}

// ---- The global CI choices, which had no store of their own. ----

let ciView: CockpitCIView | undefined
let ciTall: boolean | undefined
const ciListeners = new Set<() => void>()
const globalCIView = () => (ciView ??= readCockpitCIView())
const globalCITall = () => (ciTall ??= readCockpitCITall())
function subscribeCI(fn: () => void): () => void {
  ciListeners.add(fn)
  return () => { ciListeners.delete(fn) }
}

// ---- The sessions' own copies. ----

let copies: Map<string, Entry> | undefined
const listeners = new Set<() => void>()

function normalizeLayout(raw: unknown): PanelLayout {
  const v = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>
  return {
    looks: normalizeLooks(v.looks),
    order: normalizeOrder(v.order),
    spend: normalizeSpendPrefs(v.spend),
    ciView: v.ciView === 'ring' || v.ciView === 'grid' ? v.ciView : 'dots',
    ciTall: v.ciTall === true,
  }
}

function load(): Map<string, Entry> {
  if (copies) return copies
  copies = new Map()
  try {
    const raw = JSON.parse(localStorage.getItem(LAYOUTS_KEY) ?? '{}') as unknown
    if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
      for (const [id, e] of Object.entries(raw as Record<string, unknown>)) {
        if (!id || !e || typeof e !== 'object') continue
        const { at, layout } = e as { at?: unknown; layout?: unknown }
        copies.set(id, { at: typeof at === 'number' ? at : 0, layout: normalizeLayout(layout) })
      }
    }
  } catch {
    // Nothing readable stored: every session starts on the global layout.
  }
  prune(copies)
  return copies
}

/** Keeps the LAYOUT_CAP copies used last. */
function prune(m: Map<string, Entry>): void {
  if (m.size <= LAYOUT_CAP) return
  const old = [...m].sort((a, b) => a[1].at - b[1].at).slice(0, m.size - LAYOUT_CAP)
  for (const [id] of old) m.delete(id)
}

function save(): void {
  const m = load()
  try {
    if (m.size === 0) localStorage.removeItem(LAYOUTS_KEY)
    else localStorage.setItem(LAYOUTS_KEY, JSON.stringify(Object.fromEntries(m)))
  } catch {
    // Private storage: the copies hold until the window closes.
  }
}

function notify(): void {
  for (const fn of listeners) fn()
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn)
  return () => { listeners.delete(fn) }
}

/** The global layout as it stands. */
export function globalLayout(): PanelLayout {
  return { looks: getLooks(), order: getOrder(), spend: getSpendPrefs(), ciView: globalCIView(), ciTall: globalCITall() }
}

/** The session's own layout, or undefined while it draws the global one. */
export function ownLayout(sessionId: string | undefined): PanelLayout | undefined {
  return sessionId ? load().get(sessionId)?.layout : undefined
}

/** The layout a session's panel draws: its own, else the global one. */
export function layoutFor(sessionId: string | undefined): PanelLayout {
  return ownLayout(sessionId) ?? globalLayout()
}

/**
 * A change made in a session's panel: to its own copy, made from the global
 * layout on the first change. Without a session it is the global layout's.
 */
function edit(sessionId: string | undefined, change: (l: PanelLayout) => PanelLayout, global: () => void): void {
  if (!sessionId) { global(); return }
  const m = load()
  const base = m.get(sessionId)?.layout ?? globalLayout()
  m.delete(sessionId)
  m.set(sessionId, { at: Date.now(), layout: normalizeLayout(change(base)) })
  prune(m)
  save()
  notify()
}

export function setPanelLook(sessionId: string | undefined, section: keyof CockpitLooks, look: Look): void {
  edit(sessionId, (l) => ({ ...l, looks: { ...l.looks, [section]: look } }), () => setLooks({ ...getLooks(), [section]: look }))
}

export function setPanelOrder(sessionId: string | undefined, order: readonly CockpitSection[]): void {
  edit(sessionId, (l) => ({ ...l, order: [...order] }), () => setOrder(order))
}

export function setPanelSpend(sessionId: string | undefined, patch: Partial<SpendPrefs>): void {
  edit(sessionId, (l) => ({ ...l, spend: { ...l.spend, ...patch } }), () => setSpendPrefs(patch))
}

export function setPanelCIView(sessionId: string | undefined, v: CockpitCIView): void {
  edit(sessionId, (l) => ({ ...l, ciView: v }), () => { ciView = v; saveCockpitCIView(v); for (const fn of ciListeners) fn() })
}

export function setPanelCITall(sessionId: string | undefined, v: boolean): void {
  edit(sessionId, (l) => ({ ...l, ciTall: v }), () => { ciTall = v; saveCockpitCITall(v); for (const fn of ciListeners) fn() })
}

/** *Reset layout*: the session draws the global layout again. */
export function resetPanelLayout(sessionId: string): void {
  if (!load().delete(sessionId)) return
  save()
  notify()
}

/** *Make default*: the session's layout becomes the global one, which it then draws like any other. */
export function makeDefaultLayout(sessionId: string): void {
  const own = ownLayout(sessionId)
  if (!own) return
  setLooks(own.looks)
  setOrder(own.order)
  setSpendPrefs(own.spend)
  ciView = own.ciView; saveCockpitCIView(own.ciView)
  ciTall = own.ciTall; saveCockpitCITall(own.ciTall)
  for (const fn of ciListeners) fn()
  resetPanelLayout(sessionId)
}

/** The session's panel was shown: its copy, if it has one, counts as used now (for LAYOUT_CAP). Draws nothing. */
export function touchPanelLayout(sessionId: string | undefined): void {
  const e = sessionId ? load().get(sessionId) : undefined
  if (!e || Date.now() - e.at < TOUCH_MS) return
  e.at = Date.now()
  save()
}

/** For tests: forget what was read, so the next read is from storage. */
export function resetPanelLayoutsForTest(): void {
  copies = undefined
  ciView = undefined
  ciTall = undefined
}
onMemoryReset(resetPanelLayoutsForTest)

type Subscribe = (fn: () => void) => () => void

/** Listens to the copies and to one global store. */
function withCopies(global: Subscribe): Subscribe {
  return (fn) => { const a = subscribe(fn); const b = global(fn); return () => { a(); b() } }
}
const subLooks = withCopies(subscribeLooks)
const subOrder = withCopies(subscribeOrder)
const subSpend = withCopies(subscribeSpendPrefs)
const subCI = withCopies(subscribeCI)

function useLayoutPart<T>(pick: (l: PanelLayout) => T, global: () => T, sub: Subscribe): T {
  const id = useLayoutSession()
  return useSyncExternalStore(
    sub,
    () => { const own = ownLayout(id); return own ? pick(own) : global() },
  )
}

export function usePanelLooks(): CockpitLooks {
  return useLayoutPart((l) => l.looks, getLooks, subLooks)
}

export function usePanelOrder(): CockpitSection[] {
  return useLayoutPart((l) => l.order, getOrder, subOrder)
}

export function usePanelSpend(): SpendPrefs {
  return useLayoutPart((l) => l.spend, getSpendPrefs, subSpend)
}

export function usePanelCIView(): CockpitCIView {
  return useLayoutPart((l) => l.ciView, globalCIView, subCI)
}

export function usePanelCITall(): boolean {
  return useLayoutPart((l) => l.ciTall, globalCITall, subCI)
}

/** Whether the panel this is drawn in has a layout of its own (*Reset layout* shows then). */
export function useOwnLayout(): boolean {
  const id = useLayoutSession()
  return useSyncExternalStore(subscribe, () => !!ownLayout(id))
}
