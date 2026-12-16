/**
 * The dashboard's top menu (.ai/04-ui.md § The dashboard's menu): which
 * screens it names, in what order, which one is current, and how many fit.
 *
 * Owner, 2026-12-16, translated: "The top menu is very big when you go to the
 * dashboard; on the phone it wraps to almost three rows … on the computer it
 * looks very asymmetric: some things highlighted, some not, it's unclear."
 * Twelve pills (thirteen with Ops) in a row that wrapped, Home twice (the
 * back button and the pill), the page's name beside the pill that already
 * said it, and one pill with an icon. Now six screens are always named, the
 * rest sit under one *More*, and the row never wraps: what does not fit goes
 * into *More* from the end, Home last of all.
 */
import type { Route } from './router'

export interface NavItem {
  route: Route
  label: string
}

/**
 * The screens named in the row, in order: what a day of work opens. Home
 * first (it is the way back from every page), then the work on its way to a
 * release, the conversations, what it costs, the pull requests and the
 * shared memory.
 */
export const PRIMARY: readonly NavItem[] = [
  // "Home", not "Now" (owner, 2026-10-14).
  { route: { name: 'now' }, label: 'Home' },
  // What Home's Work strip opens; ⇧⌘W opens it too.
  { route: { name: 'work' }, label: 'Work' },
  // Chats (ADR-071).
  { route: { name: 'chats' }, label: 'Chats' },
  { route: { name: 'cost' }, label: 'Cost' },
  // A page of the dashboard, in place (owner, 2026-12-10); its own tab only once pinned.
  { route: { name: 'pipeline' }, label: 'Pipeline' },
  // Second Brain (ADR-063), the memory every agent shares: named, never
  // folded first-thing, but with no icon of its own any more — one item with
  // a glyph in a row of words read as a different kind of thing.
  { route: { name: 'brain' }, label: '2nd Brain' },
]

/**
 * Under *More*: the screens opened now and then. Lifetime and Week are
 * Cost's siblings (the same question over all time and over one week, made
 * to share); Memory is the prose 2nd Brain is built from; Talks (ADR-110) and
 * Tasks (the orchestrator) are opened when a Talk or a run is going. The
 * modules an admin key opens (ADR-076) come after them.
 */
export const SECONDARY: readonly NavItem[] = [
  { route: { name: 'history' }, label: 'Lifetime' },
  { route: { name: 'week' }, label: 'Week' },
  { route: { name: 'notes' }, label: 'Memory' },
  { route: { name: 'talks' }, label: 'Talks' },
  { route: { name: 'tasks' }, label: 'Tasks' },
]

/** Whether `item` is the menu's entry for the page at `route`: a page lights the screen it belongs to. */
export function isCurrent(item: Route, route: Route): boolean {
  if (item.name === 'module') return route.name === 'module' && route.id === item.id
  if (item.name === route.name) return true
  // A session's page belongs to Home, a chat to Chats, a Talk to Talks.
  if (item.name === 'now') return route.name === 'session'
  if (item.name === 'chats') return route.name === 'chat' || route.name === 'newChat'
  if (item.name === 'talks') return route.name === 'talk'
  return false
}

/**
 * Whether the header should name the page in words: only when no item of
 * the menu is the page itself (a session, the graph, Start work, another
 * computer). Where an item is, its filled pill says it, and the name beside
 * it said it twice. Settings is its own lit button.
 */
export function needsTitle(route: Route, items: readonly NavItem[]): boolean {
  if (route.name === 'now' || route.name === 'settings') return false
  return !items.some((i) => (i.route.name === 'module' ? route.name === 'module' && route.id === i.route.id : i.route.name === route.name))
}

/**
 * How many of the primary items fit beside *More* in `avail` pixels: the
 * most, from the start, whose pills, the gaps between them and *More* fit.
 * Never fewer than one (Home). `avail` 0 or less means not measured yet
 * (or a test's layout-free DOM): everything is shown.
 */
export function fitCount(widths: readonly number[], moreWidth: number, avail: number, gap: number): number {
  if (!(avail > 0)) return widths.length
  let used = moreWidth
  let n = 0
  for (const w of widths) {
    if (used + gap + w > avail) break
    used += gap + w
    n++
  }
  return Math.max(1, n)
}

/**
 * The fewest primary items the header keeps beside the mark and the tools
 * in one row (Home, Work, Chats, Cost). Where fewer would fit, the menu
 * takes a row of its own instead, so it never shrinks to Home and *More*.
 */
export const MIN_IN_ROW = 4

/** The row's width with the first `n` items and *More*: pills, gaps and its padding. */
export function rowWidth(widths: readonly number[], n: number, moreWidth: number, gap: number, pad: number): number {
  return widths.slice(0, n).reduce((a, w) => a + w + gap, 0) + moreWidth + pad
}

/**
 * The header's layout, from the natural widths of its three parts: one row
 * (`row`) when the mark, the menu with at least MIN_IN_ROW items and the
 * tools fit side by side, else the menu on a row of its own; `avail` is the
 * width the menu may fold into. A width of 0 (not measured) is one row,
 * every item shown.
 */
export function headerLayout(o: { width: number; left: number; right: number; navMin: number; gaps: number }): { row: boolean; avail: number } {
  if (!(o.width > 0) || !(o.navMin > 0)) return { row: true, avail: 0 }
  const beside = o.width - o.left - o.right - o.gaps
  return beside >= o.navMin ? { row: true, avail: beside } : { row: false, avail: o.width }
}

/** What *More* says: the page it holds when that page is in front, else *More*. */
export function moreLabel(folded: readonly NavItem[], route: Route): { label: string; current: boolean } {
  const hit = folded.find((i) => isCurrent(i.route, route))
  return hit ? { label: hit.label, current: true } : { label: 'More', current: false }
}
