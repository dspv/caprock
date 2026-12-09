/**
 * The app's sidebar (WP-06), laid out as mockup V1 since 2026-11-05 (the
 * owner and a designer, translated: "the left part is overloaded and it's
 * unclear what is open where and in which phase … Recently closed should
 * fold … the Today indicator isn't needed there — at least closable or
 * shrunk to a minimum … visually separate the New agent / Add project
 * block"; the owner chose V1 of three the same day). Top to bottom:
 *
 * - The actions block, a band of its own (.app-sidebar-actions): the brand
 *   and search, one prominent New agent (⇧⌘N), and one row of three equal
 *   small buttons — Chat (Quick chat, ⌥⌘N), Project (Add project, ⌘O) and
 *   ⋯ (New shell, Search, History, Share your week). The keys are the
 *   ones they always had.
 * - Open · N: exactly the open tabs, in the strip's order, each with its
 *   project in grey under the title, its phase as a coloured chip
 *   (lib/phase.ts: working, needs you, idle, done, failed) and its ⌘ digit.
 *   The tab in front is the one highlighted row in the whole sidebar.
 * - Every session row, here and below, carries a thin stripe in its
 *   subscription's colour once there is more than one subscription to tell
 *   apart (owner, 2026-12-02; lib/subcolor.ts, components/SubColor.tsx).
 * - Projects, each folded to one line with a short summary ("● 1 needs
 *   you", "● 2 running", "3 idle"); unfolding one lists its sessions as
 *   before (ProjectRow). Settings → Appearance → Sidebar: Tabs lists the
 *   sessions running with no tab as one list here instead.
 * - Recently closed, one folded line (RecentlyClosed).
 * - Second Brain and the modules, then the footer. The Today line that sat
 *   between them (2026-11-05 to 2026-12-01: spend and running, or from
 *   2026-11-27 the plan's Weekly limit bar alone) is gone: the plan limits
 *   are the inspector's, one row per subscription used this week, and the
 *   room went to 2nd Brain's graph (owner, 2026-12-01).
 *
 * The Projects | Tabs switch that sat beside the list's heading
 * (2026-10-14 to 2026-11-05) is gone: what it was for — the tabs in their
 * order, each with its key — is Open now, above either list.
 *
 * There is no separate Waiting on you block (owner, 2026-10-11, translated:
 * "not needed at all — everything is already visible in Projects"): what
 * waits says needs you on its Open row, or is marked on its own row under
 * its project, and the Jarvis row counts what waits.
 *
 * The projects are an accordion (owner, 2026-10-09: "which one is active,
 * which to pick, unclear", translated): under each unfolded project every
 * agent session it has, working, waiting or idle, and nothing else — no
 * shells, files or "+N more" line (owner, 2026-10-13; ProjectRow decides
 * it).
 *
 * Keyboard: Tab reaches every row; ↑ and ↓ move between rows, Enter opens
 * what the row names, ⌥⇧↑ ⌥⇧↓ move a session row within its project. A
 * row with a tab shows the tab's ⌘1–⌘9, as the strip does; projects have
 * no digit. ⌥⌘↑ ⌥⌘↓ step to the session above or below in the project in
 * front; ⌥⌘← ⌥⌘→ step along the tab strip (lib/appkeys.ts, AppShell).
 *
 * Below the projects, the Brain block: Second Brain's newest memories as
 * a small graph, folded or not (components/BrainSidebar.tsx, ADR-063).
 *
 * Rows keep their places (owner, 2026-10-13): projects by pin, the order set
 * by hand and name; the rows under a project by the order set by hand (drag,
 * or ⌥⇧↑ ⌥⇧↓) and then when each session started (lib/rowOrder.ts).
 *
 * The list stays short: projects in play (running, waiting, a tab open,
 * pinned, current) are listed. The projects hidden by hand and the session
 * rows hidden by hand wait behind one quiet More… at the end of the list,
 * which opens them as one list (owner, 2026-10-13, translated: "'More
 * projects' and 'Hidden' I'd hide in one button like 'More…', and it opens a
 * list right away"): a click brings one back. With nothing hidden there is
 * no More… line. The projects merely not in play (above eight) were listed
 * there too until 2026-12-08 (owner, translated: "just a heap of folders
 * there, I don't want that"); they are reached from ⌘K (every project, and
 * *New agent in …*) and New agent's Project field. Hidden wins over running;
 * the project in front stays listed even while hidden, and one comes back by
 * itself when it needs you again (lib/sidebar.ts projectHidden).
 *
 * A session row with no tab hidden from its × or menu goes on Recently
 * closed too, as a closed tab does; shown again from More…, it leaves it
 * (lib/recentlyClosed.ts hiddenEntry).
 *
 * Every open tab has a row, in Tree and in Flat (owner, 2026-10-16,
 * translated: "the tabs in the top strip don't match what's on the left"):
 * a tab beats hidden by hand, for a project and for a session row alike.
 * Hiding a project closes its tabs, and "Close tab and hide" a session's, so
 * that only shows what was hidden earlier and opened again — from More…, a
 * link or a restored workspace. The hidden mark is kept, not cleared: when
 * the last tab closes, the row goes back under More… by itself.
 * A project's × closes it: its tabs close and it moves under More…,
 * unless something still runs in it (components/ProjectRow.tsx). Each
 * project's ⋯ menu (or a right-click, or Shift+F10 on its row) hides it,
 * closes its tabs, opens it in an editor or removes it from Caprock. Every
 * session row can be closed or hidden from its own ×.
 */
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { groupProjects, isBackgroundSession, OTHER_FOLDERS_ID, rowHidden, type HiddenProjects, type HiddenSessions, type ProjectNode, type SidebarModel } from '@/lib/sidebar'
import { leaves, namingLeaf, type Tab } from '@/lib/tabs'
import { forgetClosed, hiddenEntry, loadRecentlyClosed, recordClosed, RECENTLY_CLOSED_EVENT, shownClosed, type ClosedTab } from '@/lib/recentlyClosed'
import { RecentlyClosed } from './RecentlyClosed'
import type { SettingsSection } from '@/lib/router'
import type { TabLabel } from '@/lib/tablabels'
import type { ProjectSource } from '@/lib/projects'
import type { ProjectShellsOutcome } from '@/lib/closeShell'
import type { EditorList, SessionSummary, Summary } from '@/lib/api'
import { buildToday } from '@/lib/today'
import { useNow } from '@/lib/useNow'
import { FLAT_ORDER, flatRows, keepsProject, leadKey, ProjectRow, SessionList, type SidebarRow } from './ProjectRow'
import { ProjectMenu, type ProjectMenuAt } from './ProjectMenu'
import { MenuBox, MenuItem, type MenuAt } from './RowMenu'
import { ShareDialog, ShareGlyph } from './Share'
import { createPortal } from 'react-dom'
import { SidebarFooter } from './SidebarFooter'
import { CaprockMark, ChatIcon, EyeIcon, ListIcon, FolderPlusIcon, MoreIcon, PlusIcon, SearchIcon, SparkIcon, TerminalIcon } from './AppIcons'
import { MachineRows } from './MachineRows'
import { BrainSidebar } from './BrainSidebar'
import { SubColorContext, useSubColorsOf } from './SubColor'
import { useSubscriptionList } from './SubscriptionPicker'
import { JARVIS_KEY, keys, revealClass } from '@/lib/appkeys'
import { loadRowOrders, ROW_ORDER_EVENT, saveRowOrder, type RowOrders } from '@/lib/rowOrder'

/** Project ids hidden by hand, with when: this browser's. An older plain list of ids still reads. */
export const HIDDEN_KEY = 'caprock.app.hidden-projects'
/** Session rows hidden by hand under their project, with when: this browser's (ProjectRow). */
export const HIDDEN_SESSIONS_KEY = 'caprock.app.hidden-sessions'
/** How many hidden rows are remembered; the oldest go first. Ended sessions are not listed anyway. */
const HIDDEN_SESSIONS_MAX = 300
/** Which of the folded groups are open, and `footer` when the bottom block is collapsed. */
export const FOLDS_KEY = 'caprock.app.project-folds'

/** `footer`: the bottom block (feedback, Dashboard, Settings) collapsed to one row of icons.
 *  `background`: the Flat list's Background · N row opened.
 *  `running-folded`: the Flat list's Running, no tab folded to its one line. */
type Fold = 'footer' | 'background' | 'running-folded'

function loadIds(key: string): Set<string> {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? 'null') as unknown
    return new Set(Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [])
  } catch {
    return new Set()
  }
}

function saveIds(key: string, ids: ReadonlySet<string>) {
  try { localStorage.setItem(key, JSON.stringify([...ids])) } catch { /* not kept */ }
}

export function loadHiddenProjects(): Map<string, number> {
  try {
    const v = JSON.parse(localStorage.getItem(HIDDEN_KEY) ?? 'null') as unknown
    // Before 2026-10-13 a plain list, with no time: hidden as of now, so a
    // turn that had already ended does not bring it back.
    if (Array.isArray(v)) {
      const at = Date.now()
      return new Map(v.filter((x): x is string => typeof x === 'string').map((id) => [id, at]))
    }
    if (!v || typeof v !== 'object') return new Map()
    return new Map(Object.entries(v as Record<string, unknown>).filter((e): e is [string, number] => typeof e[1] === 'number'))
  } catch {
    return new Map()
  }
}

/** Said on window when a project is hidden or shown again, so ⌘1–⌘9 count again (AppShell). */
export const HIDDEN_PROJECTS_EVENT = 'caprock:hidden-projects'

function saveHiddenProjects(m: HiddenProjects) {
  try { localStorage.setItem(HIDDEN_KEY, JSON.stringify(Object.fromEntries(m))) } catch { /* not kept */ }
  window.dispatchEvent(new Event(HIDDEN_PROJECTS_EVENT))
}

export function loadHiddenSessions(): Map<string, number> {
  try {
    const v = JSON.parse(localStorage.getItem(HIDDEN_SESSIONS_KEY) ?? 'null') as unknown
    if (!v || typeof v !== 'object' || Array.isArray(v)) return new Map()
    return new Map(Object.entries(v as Record<string, unknown>).filter((e): e is [string, number] => typeof e[1] === 'number'))
  } catch {
    return new Map()
  }
}

function saveHiddenSessions(m: ReadonlyMap<string, number>) {
  const kept = [...m].sort((a, b) => b[1] - a[1]).slice(0, HIDDEN_SESSIONS_MAX)
  try { localStorage.setItem(HIDDEN_SESSIONS_KEY, JSON.stringify(Object.fromEntries(kept))) } catch { /* not kept */ }
  window.dispatchEvent(new Event(HIDDEN_PROJECTS_EVENT))
}

/** Says a session row was hidden from outside the sidebar (a watched session's tab, ObservePane). */
export const HIDE_SESSION_EVENT = 'caprock:hide-session'

/**
 * Hides a session's row from the sidebar from anywhere — the sidebar may be
 * closed, so the list is written here and the sidebar, when it is mounted,
 * reads it again. Unlists only: nothing is sent to the session (rule 7).
 */
export function hideSessionRow(sessionId: string) {
  const next = loadHiddenSessions()
  next.set(sessionId, Date.now())
  saveHiddenSessions(next)
  window.dispatchEvent(new CustomEvent(HIDE_SESSION_EVENT, { detail: sessionId }))
}

export interface SidebarProps {
  model: SidebarModel
  source: ProjectSource
  /** The current project: the one open, its tabs listed under it. */
  activeProjectId: string
  dashboardActive: boolean
  /** Every open tab, in strip order; the current project's are listed under it. */
  tabs?: readonly Tab[]
  /** What each tab is called: the strip's own labels (lib/tablabels.ts). */
  tabLabels?: ReadonlyMap<string, TabLabel>
  /** The tab in front: the one highlighted row. */
  activeTabId?: string
  onActivateTab?: (tabId: string) => void
  /** Closes a tab, as ⌘W and the strip's × do; what runs in it keeps running. */
  onCloseTab?: (tabId: string) => void
  /** Opens, as a tab, a live session or shell of the current project that has none. */
  onOpenLive?: (s: SessionSummary, projectId: string) => void
  onSelectProject: (id: string) => void
  onNewAgent: (projectId: string, cwd?: string) => void
  onNewShell: (projectId: string, cwd?: string) => void
  /** Starts a Claude session that needs no folder, in a tab (⌥⌘N). */
  onQuickChat?: () => void
  /** Right-click on a project row with no menu (F18's editor menu). */
  onFolderMenu?: (e: React.MouseEvent, path: string, label: string) => void
  onAddProject: () => void
  onDashboard: () => void
  /** Opens Mail in its own window (⇧⌘M; lib/mailwindow.ts); absent, the footer has no Mail row. */
  onMail?: () => void
  /** The Mail tab is in front (then `dashboardActive` is true too: no terminal is). */
  mailActive?: boolean
  onSettings?: () => void
  /** Settings on the phone or Telegram section: the row's "phone, Telegram"
   *  words, and the row itself (owner, 2026-10-13). Absent: plain Settings. */
  onSettingsSection?: (section: SettingsSection) => void
  /** The footer's Pipeline button (⌘P), and whether the Pipeline tab is in
   *  front (components/SidebarFooter). */
  onPipeline?: () => void
  pipelineActive?: boolean
  /** Jarvis (⇧⌘J), the list's first row, and whether it is in front (.ai/04-ui.md § Jarvis). */
  onJarvis?: () => void
  jarvisActive?: boolean
  onPalette: () => void
  /** The day's summary, for what runs and waits; absent until it answers. */
  summary?: Summary
  /** The session list has answered once. */
  loaded?: boolean
  /** Opens a dashboard screen by its hash route ("#/cost"). */
  onRoute?: (hash: string) => void
  /** Tabs open per project, for the menu's "Close its tabs". */
  tabCounts?: ReadonlyMap<string, number>
  /** Closes every tab of a project; the sessions keep running. */
  onCloseProjectTabs?: (projectId: string) => void
  /**
   * Before *Close project* closes the tabs: end the project's shells — idle
   * ones at once, busy ones after asking (lib/closeShell). Resolves with
   * whether the user cancelled and how many shells were stopped.
   */
  onStopProjectShells?: (projectId: string) => Promise<ProjectShellsOutcome>
  /** The editors found on this machine, for the menu's "Open in …"; null when none can be asked. */
  editors?: EditorList | null
  onOpenInEditor?: (path: string, label: string, editorId: string) => void
  /** Removes a project from Caprock's list; never touches its files. */
  onRemoveProject?: (projectId: string) => Promise<void> | void
  /** Opens Add a repository for a project (components/AddRepoSheet, ADR-077). */
  onAddRepo?: (projectId: string) => void
  /** Opens Clean up copies for a repository (components/CopiesSheet). */
  onCleanCopies?: (projectId: string) => void
  /** A project's Files tab (ADR-089). */
  onOpenFiles?: (projectId: string) => void
  /**
   * Sessions under their projects (Tree, when absent), or every session in one
   * flat list; AppShell keeps it per viewer.
   */
  grouped?: boolean
  /** Each tab's ⌘1–⌘9, by tab id, as the strip shows it: drawn on that tab's row too. */
  tabDigits?: ReadonlyMap<string, number>
  /** The flat list's tabbed rows, dragged into this order: the strip takes it (AppShell). */
  onOrderTabs?: (tabIds: string[]) => void
  /** Brings a Recently closed row's conversation back in a tab (AppShell, as ⇧⌘T); absent, the section is not drawn. */
  onReopenClosed?: (entry: ClosedTab) => void
}

export function Sidebar(props: SidebarProps) {
  const { model, activeProjectId } = props
  const [hidden, setHidden] = useState<HiddenProjects>(() => loadHiddenProjects())
  const [folds, setFolds] = useState<Set<string>>(() => loadIds(FOLDS_KEY))
  const [hiddenSessions, setHiddenSessions] = useState<HiddenSessions>(() => loadHiddenSessions())
  // Hiding a row unlists it here and nowhere else: nothing is signalled, so
  // it is safe on a session another terminal started (rule 7). A row with no
  // tab hidden from its × or menu goes on Recently closed, where a closed
  // tab goes (owner, 2026-12-08); shown again from More…, it leaves it.
  const projectsRef = useRef(model.projects)
  projectsRef.current = model.projects
  const onHideSession = useCallback((sessionId: string, hide: boolean) => {
    if (hide) {
      const entry = hiddenEntry(projectsRef.current, sessionId)
      // Newest first, as it was just put away; a place in the strip from an earlier close is kept.
      const at = entry && loadRecentlyClosed().find((e) => e.sessionId === sessionId)?.at
      if (entry) recordClosed([at === undefined ? entry : { ...entry, at }])
    } else {
      forgetClosed(sessionId)
    }
    setHiddenSessions((cur) => {
      const next = new Map(cur)
      if (hide) next.set(sessionId, Date.now())
      else next.delete(sessionId)
      saveHiddenSessions(next)
      return next
    })
  }, [])
  useEffect(() => {
    const reload = () => setHiddenSessions(loadHiddenSessions())
    window.addEventListener(HIDE_SESSION_EVENT, reload)
    return () => window.removeEventListener(HIDE_SESSION_EVENT, reload)
  }, [])
  // The rows' order set by hand, per project (lib/rowOrder.ts).
  const [rowOrders, setRowOrders] = useState<RowOrders>(() => loadRowOrders())
  useEffect(() => {
    const reload = () => setRowOrders(loadRowOrders())
    window.addEventListener(ROW_ORDER_EVENT, reload)
    return () => window.removeEventListener(ROW_ORDER_EVENT, reload)
  }, [])
  const onReorder = useCallback((projectId: string, keys: string[]) => saveRowOrder(projectId, keys), [])
  // Each session row's subscription stripe (components/SubColor.tsx): on
  // only while there is more than one subscription to tell apart.
  const subColorMap = useSubColorsOf(useSubscriptionList().all)
  const allTabs = props.tabs
  const tabbed = useMemo(() => new Set((allTabs ?? []).map((t) => t.projectId)), [allTabs])
  const groups = useMemo(() => groupProjects(model.projects, { hidden, activeProjectId, tabbed }), [model.projects, hidden, activeProjectId, tabbed])
  // The project in front is listed even while hidden or among the rest.
  const listed = useMemo(() => {
    const front = [...groups.more, ...groups.hidden].find((n) => n.project.id === activeProjectId)
    return front ? [...groups.shown, front] : groups.shown
  }, [groups, activeProjectId])
  const hiddenProjects = groups.hidden.filter((n) => n.project.id !== activeProjectId)
  // Session rows hidden by hand that are still live: More… shows them again.
  const hiddenRows = useMemo(() => model.projects.flatMap((n) => n.worktrees.flatMap((w) => w.sessions)
    .filter((x) => !x.isShell && x.session.status !== 'ended' && rowHidden(x, hiddenSessions))
    .map((x) => ({ x, project: n.project.name }))), [model.projects, hiddenSessions])
  // More… holds only what was hidden by hand; the projects not in play are
  // not listed there (owner, 2026-12-08, translated: "just a heap of folders
  // there, I don't want that") — ⌘K and a new agent's folder picker reach them.
  const moreCount = hiddenProjects.length + hiddenRows.length
  const moreTitle = `${moreCount} hidden`
  const [moreAt, setMoreAt] = useState<MenuAt | null>(null)
  // Flat or Tree (lib/sidebarMode.ts; Tree for a viewer from before 2026-10-14): Flat
  // is every listed project's sessions as one list in the tabs' order
  // (owner, 2026-10-13, translated: "make a switch like 'group by
  // projects' or not … that frees lots of room").
  const grouped = props.grouped ?? true
  const flat = useMemo(
    () => (grouped ? [] : flatRows(listed, allTabs ?? [], props.tabLabels ?? new Map(), rowOrders, hiddenSessions)),
    [grouped, listed, allTabs, props.tabLabels, rowOrders, hiddenSessions],
  )
  // A row moved in the flat list moves its tab in the strip, which the list
  // follows; the rows with no tab keep an order of their own after them.
  const onFlatReorder = useCallback((_: string, keys: string[]) => {
    const byKey = new Map(flat.map((r) => [leadKey(r), r] as const))
    const rows = keys.map((k) => byKey.get(k)).filter((r): r is NonNullable<typeof r> => !!r)
    const tabIds = rows.flatMap((r) => (r.tab ? [r.tab.id] : []))
    if (tabIds.length) props.onOrderTabs?.(tabIds)
    saveRowOrder(FLAT_ORDER, rows.filter((r) => !r.tab).map(leadKey))
  }, [flat, props.onOrderTabs])
  const real = model.projects.filter((n) => n.project.root !== '')
  const projectCount = real.length
  const busyCount = real.filter((n) => n.live > 0 || n.waiting > 0).length
  // Every project's tabs: the current one lists them, and so does any
  // project where something runs or waits (ProjectRow decides it is open).
  const tabsByProject = useMemo(() => {
    const m = new Map<string, Tab[]>()
    for (const t of allTabs ?? []) {
      const list = m.get(t.projectId)
      if (list) list.push(t)
      else m.set(t.projectId, [t])
    }
    return m
  }, [allTabs])
  const noLabels = useMemo(() => new Map<string, TabLabel>(), [])
  const noTabs = useMemo<Tab[]>(() => [], [])
  const now = useNow(30_000)
  const today = useMemo(() => buildToday(model, props.summary, now), [model, props.summary, now])
  // Recently closed (lib/recentlyClosed.ts): written by AppShell as tabs
  // close, read again whenever it says the list changed.
  const [closedList, setClosedList] = useState<ClosedTab[]>(() => loadRecentlyClosed())
  useEffect(() => {
    const reload = () => setClosedList(loadRecentlyClosed())
    window.addEventListener(RECENTLY_CLOSED_EVENT, reload)
    return () => window.removeEventListener(RECENTLY_CLOSED_EVENT, reload)
  }, [])
  const tabSessions = useMemo(() => new Set((allTabs ?? []).flatMap((t) => leaves(t.root).map((l) => l.target.sessionId))), [allTabs])
  const closed = useMemo(() => (props.onReopenClosed ? shownClosed(closedList, tabSessions) : []), [props.onReopenClosed, closedList, tabSessions])
  const closedSection = props.onReopenClosed && closed.length > 0 && (
    <RecentlyClosed items={closed} now={now} flat={!grouped} onReopen={props.onReopenClosed} onShowAll={props.onRoute ? () => props.onRoute!('#/history') : undefined} />
  )
  // The Flat list in its three parts: the tabbed rows, then under *Running,
  // no tab* what the user started by hand, then one folded Background · N
  // row for scouts, ops runs and helpers (lib/sidebar.ts isBackgroundSession).
  const flatParts = useMemo(() => {
    const fg: typeof flat = []
    const bg: typeof flat = []
    // A tab just closed is listed once, under Recently closed, unless it
    // waits on the user: then its row here says so.
    const closedIds = new Set(closed.map((c) => c.sessionId))
    for (const r of flat) {
      if (r.tab) continue
      const x = r.node
      if (x && closedIds.has(x.session.session_id) && !x.asks && !x.waiting) continue
      if (x && isBackgroundSession(x.session, { now, hasPermission: !!x.asks, inProject: r.projectId !== OTHER_FOLDERS_ID })) bg.push(r)
      else fg.push(r)
    }
    return { fg, bg, fgWaiting: fg.filter((r) => r.node?.waiting).length, bgWaiting: bg.filter((r) => r.node?.waiting).length }
  }, [flat, now, closed])
  // The Open section: every tab, in the strip's order, with its project's
  // name and its phase (mockup V1, owner, 2026-11-05).
  const openRows = useMemo<SidebarRow[]>(() => {
    const names = new Map(model.projects.map((n) => [n.project.id, n.project.name] as const))
    const nodes = new Map(model.projects.flatMap((n) => n.worktrees.flatMap((w) => w.sessions)).map((x) => [x.session.session_id, x] as const))
    return (allTabs ?? []).map((t) => {
      const label = props.tabLabels?.get(t.id)
      const node = nodes.get(namingLeaf(t).target.sessionId)
      return { key: t.id, tab: t, label, node, projectId: t.projectId, projectName: label?.chat ? 'Quick chat' : names.get(t.projectId) ?? '' }
    })
  }, [allTabs, props.tabLabels, model.projects])
  const { onOrderTabs } = props
  const onOpenReorder = useCallback((_: string, keys: string[]) => {
    const byKey = new Map(openRows.map((r) => [leadKey(r), r.tab!.id] as const))
    const tabIds = keys.map((k) => byKey.get(k)).filter((id): id is string => !!id)
    if (tabIds.length) onOrderTabs?.(tabIds)
  }, [openRows, onOrderTabs])
  const backgroundOpen = folds.has('background')
  const runningOpen = !folds.has('running-folded')
  const [menuAt, setMenuAt] = useState<ProjectMenuAt | null>(null)
  const menuFrom = useRef<HTMLElement | null>(null)
  const onMenu = useCallback((projectId: string, at: { x: number; y: number }, from: HTMLElement | null) => {
    menuFrom.current = from
    setMenuAt({ projectId, ...at })
  }, [])
  const closeMenu = useCallback(() => {
    setMenuAt(null)
    // Focus goes back to what opened it, unless a choice moved it elsewhere.
    const from = menuFrom.current
    menuFrom.current = null
    if (!from) return
    requestAnimationFrame(() => {
      const at = document.activeElement
      if (from.isConnected && (!at || at === document.body)) from.focus()
    })
  }, [])
  const menuNode = menuAt ? model.projects.find((n) => n.project.id === menuAt.projectId) : undefined
  // Hide closes the project's tabs: every open tab has a row in the sidebar,
  // so a hidden project with a tab would stay listed (lib/sidebar.ts
  // groupProjects). Its sessions keep running, as with ⌘W.
  // markHidden only sets the mark: the project's × has closed the tabs
  // already, and closing them twice would run ⌘W's work twice.
  const closeTabsOf = props.onCloseProjectTabs
  const markHidden = useCallback((id: string, hide: boolean) => {
    setHidden((cur) => {
      const next = new Map(cur)
      if (hide) next.set(id, Date.now())
      else next.delete(id)
      saveHiddenProjects(next)
      return next
    })
  }, [])
  const onHide = useCallback((id: string, hide: boolean) => {
    if (hide) closeTabsOf?.(id)
    markHidden(id, hide)
  }, [closeTabsOf, markHidden])
  const toggleFold = (f: Fold) => {
    setFolds((cur) => {
      const next = new Set(cur)
      if (next.has(f)) next.delete(f)
      else next.add(f)
      saveIds(FOLDS_KEY, next)
      return next
    })
  }
  const noop = useCallback(() => {}, [])
  const flatListProps = {
    orderId: FLAT_ORDER,
    digits: props.tabDigits,
    activeTabId: props.dashboardActive ? undefined : props.activeTabId,
    onActivateTab: props.onActivateTab ?? noop,
    onCloseTab: props.onCloseTab,
    onOpenLive: props.onOpenLive,
    onHideSession,
    onReorder: onFlatReorder,
  }
  /**
   * A project's ×: its tabs close, and it moves under Hidden — unless
   * something still runs or waits in it, which hiding would lose: then it
   * stays, its dot green. Its shells end first, as a shell's tab does —
   * idle ones at once, busy ones after one question (`onStopProjectShells`);
   * its agents are never stopped. Closing the project
   * in front moves the front to the next tab, else the next project listed.
   */
  const { onCloseProjectTabs, onStopProjectShells, onActivateTab, onSelectProject, dashboardActive } = props
  const onCloseProject = useCallback((id: string) => {
    const node = model.projects.find((n) => n.project.id === id)
    if (!node) return
    const close = (stopped: number) => {
      onCloseProjectTabs?.(id)
      if (keepsProject(node, stopped)) return
      markHidden(id, true)
      if (id !== activeProjectId || dashboardActive) return
      const nextTab = (allTabs ?? []).find((t) => t.projectId !== id)
      if (nextTab && onActivateTab) { onActivateTab(nextTab.id); return }
      const nextProject = groups.shown.find((n) => n.project.id !== id && n.project.root !== '')
      if (nextProject) onSelectProject(nextProject.project.id)
    }
    if (!onStopProjectShells) { close(0); return }
    void onStopProjectShells(id).then((o) => { if (!o.cancelled) close(o.stopped) })
  }, [model.projects, onCloseProjectTabs, onStopProjectShells, markHidden, activeProjectId, dashboardActive, allTabs, onActivateTab, groups.shown, onSelectProject])
  const row = (n: ProjectNode) => {
    const current = n.project.id === activeProjectId
    return (
      <ProjectRow
        key={n.project.id}
        node={n}
        current={current}
        tabs={tabsByProject.get(n.project.id) ?? noTabs}
        tabDigits={props.tabDigits}
        rowOrder={rowOrders[n.project.id]}
        onReorder={onReorder}
        labels={props.tabLabels ?? noLabels}
        // The tab in front is highlighted once, in Open: the one selected row.
        activeTabId={undefined}
        onSelect={props.onSelectProject}
        onActivateTab={props.onActivateTab ?? noop}
        onOpenLive={props.onOpenLive}
        onNewAgent={props.onNewAgent}
        onNewShell={props.onNewShell}
        onFolderMenu={props.onFolderMenu}
        hidden={hidden.has(n.project.id)}
        onHide={onHide}
        onCloseProject={onCloseProject}
        onCloseTab={props.onCloseTab}
        onMenu={onMenu}
        hiddenSessions={hiddenSessions}
        onHideSession={onHideSession}
      />
    )
  }

  const onKeyDown = (e: KeyboardEvent<HTMLElement>) => {
    const target = e.target as HTMLElement
    if (!target.matches('[data-nav-row]')) return
    const rows = Array.from(e.currentTarget.querySelectorAll<HTMLElement>('[data-nav-row]'))
    const at = rows.indexOf(target)
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      rows[Math.max(0, Math.min(rows.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))]?.focus()
    }
  }

  // The ⋯ beside Chat and Project: what else lived up there.
  const [actionsAt, setActionsAt] = useState<MenuAt | null>(null)
  const [sharing, setSharing] = useState(false)
  const pickAction = (fn: () => void) => () => { setActionsAt(null); fn() }
  const smallAction = 'relative flex h-[28px] min-w-0 items-center justify-center gap-1.5 rounded-[7px] border border-[var(--app-hairline)] bg-[var(--color-panel)] px-1.5 text-[12px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg'
  // Off macOS a key chip shows above its button on focus or held Ctrl; on a
  // Mac the buttons are too narrow for one, and the key is in the tooltip.
  const reveal = revealClass()

  return (
    <SubColorContext.Provider value={subColorMap}>
    <aside className="app-sidebar flex h-full min-h-0 flex-col border-r border-[var(--app-hairline)]" aria-label="Projects" data-sub-stripes={subColorMap.size > 0 ? '' : undefined}>
      {/* The actions block, a band of its own (owner and a designer,
        * 2026-11-05, translated: "visually separate the New agent / Add
        * project block"): the brand and search, one prominent New agent,
        * and one row of small equal buttons under it. */}
      <div data-sidebar-actions className="app-sidebar-actions shrink-0 px-2 pb-2">
        <div
          data-tauri-drag-region
          className="flex h-[44px] items-center gap-2 pl-[max(6px,calc(var(--caprock-traffic-lights-inset,0px)-6px))]"
        >
          <span data-tauri-drag-region className="flex min-w-0 flex-1 items-center gap-2">
            <CaprockMark size={15} />
            <span data-tauri-drag-region className="text-[13px] font-semibold tracking-[-0.01em] text-fg">Caprock</span>
          </span>
          <IconButton label={`Search projects, sessions and actions (${keys('⌘K')})`} onClick={props.onPalette}><SearchIcon size={15} /></IconButton>
        </div>
        <button
          type="button"
          onClick={() => props.onNewAgent(activeProjectId)}
          aria-label="New agent"
          aria-keyshortcuts="Shift+Meta+N"
          title={`Start an agent in the project in front (${keys('⇧⌘N')})`}
          className="app-primary relative flex h-[34px] w-full items-center gap-2 rounded-[8px] border pl-2.5 pr-2 text-left text-[13px] font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent motion-reduce:transition-none"
        >
          <PlusIcon size={15} />
          <span className="flex-1">New agent</span>
          <kbd className={`app-kbd ${revealClass()}`}>{keys('⇧⌘N')}</kbd>
        </button>
        <div className="mt-1.5 grid grid-cols-3 gap-1.5">
          {props.onQuickChat ? (
            <button
              type="button"
              onClick={props.onQuickChat}
              aria-label="Quick chat"
              aria-keyshortcuts="Alt+Meta+N"
              title={`Quick chat: ask Claude something without picking a folder (${keys('⌥⌘N')})`}
              className={smallAction}
            >
              <ChatIcon size={13} />
              <span className="truncate">Chat</span>
              {reveal && <kbd className={`app-kbd ${reveal}`}>{keys('⌥⌘N')}</kbd>}
            </button>
          ) : <span />}
          <button
            type="button"
            onClick={props.onAddProject}
            aria-label="Add project"
            aria-keyshortcuts="Meta+O"
            title={`Add a project — a folder, a new one, or a clone (${keys('⌘O')})`}
            className={smallAction}
          >
            <FolderPlusIcon size={13} />
            <span className="truncate">Project</span>
            {reveal && <kbd className={`app-kbd ${reveal}`}>{keys('⌘O')}</kbd>}
          </button>
          <button
            type="button"
            data-sidebar-actions-more
            aria-label="More actions"
            aria-haspopup="menu"
            aria-expanded={!!actionsAt}
            title="More: a new shell, search, history, share your week"
            onClick={(e) => { const r = e.currentTarget.getBoundingClientRect(); setActionsAt({ x: r.left, y: r.bottom + 4 }) }}
            className={smallAction}
          >
            <MoreIcon size={15} />
          </button>
        </div>
      </div>

      {/* The list scrolls here and ends above 2nd Brain and the footer,
        * its siblings below: nothing is drawn under either, and the bottom
        * padding leaves the last row whole when scrolled to the end. Sized
        * by its content (flex-auto), so a long list presses on Second Brain,
        * which shrinks its orb first (components/BrainSidebar.tsx). */}
      <div data-sidebar-scroll className="app-scroll min-h-0 flex-auto overflow-y-auto px-2 pb-4" onKeyDown={onKeyDown}>
        {/* Jarvis first: every agent on one screen, and acting on them from
          * it (owner, 2026-11-15), with the count of what waits on you. */}
        {props.onJarvis && (
          <button
            type="button"
            data-nav-row
            data-sidebar-jarvis
            aria-current={props.jarvisActive ? 'page' : undefined}
            aria-keyshortcuts="Shift+Meta+J"
            title={`Jarvis: every agent, what needs you, one command line (${keys(JARVIS_KEY)})`}
            onClick={props.onJarvis}
            className={`app-row mt-1.5 flex h-[28px] w-full min-w-0 items-center gap-2 rounded-[6px] pl-[10px] pr-2 text-left text-[13px] ${props.jarvisActive ? 'app-row-selected font-semibold text-fg' : 'text-fg'}`}
          >
            <SparkIcon size={14} />
            <span className="flex-1 truncate">Jarvis</span>
            {today.waiting > 0 && <span className="num shrink-0 text-[11.5px] text-warn" aria-label={`${today.waiting} waiting on you`}>{today.waiting}</span>}
            <kbd className={`app-kbd ${revealClass()}`}>{keys(JARVIS_KEY)}</kbd>
          </button>
        )}
        {/* Open: exactly the open tabs, in the strip's order, each with its
          * project, its phase and its ⌘ digit (mockup V1). */}
        {openRows.length > 0 && (
          <section data-open-section aria-label="Open">
            <SectionHead label={`Open · ${openRows.length}`} />
            <SessionList
              items={openRows}
              variant="open"
              orderId="open"
              ariaLabel="Open tabs"
              digits={props.tabDigits}
              activeTabId={props.dashboardActive ? undefined : props.activeTabId}
              onActivateTab={props.onActivateTab ?? noop}
              onCloseTab={props.onCloseTab}
              onHideSession={onHideSession}
              onReorder={props.onOrderTabs ? onOpenReorder : undefined}
            />
          </section>
        )}

        {/* How many, and how many have something running, so the heading
          * says something (owner, 2026-10-11: "nothing on the right"). */}
        {grouped && (
          <SectionHead label="Projects" action={projectCount > 0 ? (
            <span className="num whitespace-nowrap text-[11.5px] text-fg-faint" title={`${projectCount} ${projectCount === 1 ? 'project' : 'projects'}, ${busyCount} with something running`}>
              {busyCount > 0 && <><span aria-hidden className="mr-1 inline-block h-[6px] w-[6px] rounded-full bg-ok align-middle" />{busyCount} of </>}{projectCount}
            </span>
          ) : undefined} />
        )}
        {model.projects.length === 0 ? (
          <div className="px-2 py-2 text-[12.5px] leading-relaxed text-fg-muted">
            No projects yet.{' '}
            <button type="button" onClick={props.onAddProject} className="text-accent hover:underline">Add a folder</button>{' '}
            or start an agent anywhere.
          </div>
        ) : (
          <>
            {grouped ? (
              <ul className="grid grid-cols-1 gap-px">{listed.map(row)}</ul>
            ) : (
              <>
                {/* Settings → Appearance → Sidebar: Tabs. Open carries the
                  * tabs; below it, what runs with no tab as one list, not by
                  * project. Each part is a view of the one flat order
                  * (`visible`), so a row moved in any of them keeps it. */}
                {/* Running, no tab folds to its one line, Background and all
                  * (owner, 2026-11-18); folded, it keeps the count and an
                  * amber dot when a row in it waits on you. */}
                {(flatParts.fg.length > 0 || flatParts.bg.length > 0) && (
                  <button
                    type="button"
                    data-untabbed-heading
                    data-running-toggle
                    aria-expanded={runningOpen}
                    title={runningOpen ? 'Fold the sessions running with no tab' : 'Show the sessions running with no tab'}
                    onClick={() => toggleFold('running-folded')}
                    className="flex w-full min-w-0 items-center gap-1 px-2 pb-0.5 pt-2.5 text-left text-[10.5px] font-medium uppercase tracking-[0.06em] text-fg-faint hover:text-fg-muted"
                  >
                    <svg width="9" height="9" viewBox="0 0 10 10" aria-hidden className={`shrink-0 transition-transform duration-100 motion-reduce:transition-none ${runningOpen ? 'rotate-90' : ''}`}>
                      <path d="M3.5 2 7 5 3.5 8" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
                    </svg>
                    <span>Running, no tab</span>
                    {!runningOpen && <span className="num normal-case tracking-normal">· {flatParts.fg.length + flatParts.bg.length}</span>}
                    {!runningOpen && flatParts.fgWaiting + flatParts.bgWaiting > 0 && <span aria-label={`${flatParts.fgWaiting + flatParts.bgWaiting} waiting on you`} className="inline-block h-[6px] w-[6px] shrink-0 rounded-full bg-warn" />}
                  </button>
                )}
                {runningOpen && flatParts.fg.length > 0 && (
                  <SessionList items={flat} visible={flatParts.fg} ariaLabel="Running, no tab" {...flatListProps} />
                )}
                {runningOpen && flatParts.bg.length > 0 && (
                  <div data-background-fold>
                    <button
                      type="button"
                      data-nav-row
                      data-background-toggle
                      aria-expanded={backgroundOpen}
                      title={`${flatParts.bg.length} running in the background: in a temporary folder, started by another tool with a scripted brief, untitled, or untouched for a day. ${backgroundOpen ? 'Fold them away' : 'Show them'}`}
                      onClick={() => toggleFold('background')}
                      className="flex h-[26px] w-full min-w-0 items-center gap-1.5 rounded-[6px] pl-[10px] pr-2 text-left text-[12px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg-muted"
                    >
                      <svg width="11" height="11" viewBox="0 0 10 10" aria-hidden className={`shrink-0 transition-transform duration-100 motion-reduce:transition-none ${backgroundOpen ? 'rotate-90' : ''}`}>
                        <path d="M3.5 2 7 5 3.5 8" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
                      </svg>
                      <span className="num shrink-0">Background · {flatParts.bg.length}</span>
                      {flatParts.bgWaiting > 0 && <span aria-label={`${flatParts.bgWaiting} waiting on you`} className="inline-block h-[6px] w-[6px] shrink-0 rounded-full bg-warn" />}
                      <span className="ml-auto min-w-0 truncate pl-2 text-[11px]">scouts, ops, helpers</span>
                    </button>
                    {backgroundOpen && <SessionList items={flat} visible={flatParts.bg} ariaLabel="Background" {...flatListProps} />}
                  </div>
                )}
                {flat.length === 0 && openRows.length === 0 && !closedSection && <p className="px-2 py-1 text-[12px] text-fg-faint">No agent sessions running.</p>}
              </>
            )}
            {/* One quiet line for what was hidden by hand (owner,
              * 2026-10-13); none hidden, no line (2026-12-08). */}
            {moreCount > 0 && (
              <button
                type="button"
                data-nav-row
                data-sidebar-more
                aria-haspopup="menu"
                aria-expanded={!!moreAt}
                title={moreTitle}
                onClick={(e) => { const r = e.currentTarget.getBoundingClientRect(); setMoreAt({ x: r.left, y: r.bottom + 2 }) }}
                className="mt-1 flex h-[26px] w-full items-center rounded-[6px] pl-[22px] pr-2 text-left text-[12px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg-muted"
              >
                More…
              </button>
            )}
          </>
        )}
        {/* Recently closed, folded to one line under the list (mockup V1). */}
        {closedSection}
        {props.source === 'derived' && model.projects.length > 0 && (
          <p className="px-2 pt-3 text-[11px] leading-snug text-fg-faint">
            Listed from where your sessions ran. Git state and clone arrive with the projects API.
          </p>
        )}
        {/* The other computers and what runs there, each row tagged by its
          * computer; with none linked, one quiet "+ Add a machine" (ADR-067). */}
        {props.onRoute && <MachineRows onOpen={props.onRoute} onSettingsSection={props.onSettingsSection} dashboardActive={props.dashboardActive && !props.mailActive && !props.pipelineActive} />}
      </div>

      {/* 2nd Brain under the list (ADR-063), never in its scroll, so its
        * status line is never cut off by the footer; folds, remembers it.
        * Its orb sparks for the sessions working now, from this model. It
        * sits right on the footer: the Weekly limit line that was between
        * them moved to the inspector's Plan limits, every subscription used
        * this week a row there (owner, 2026-12-01). */}
      {props.onRoute && <BrainSidebar onOpen={props.onRoute} working={today.working} />}

      <SidebarFooter
        folded={folds.has('footer')}
        onToggleFold={() => toggleFold('footer')}
        dashboardActive={props.dashboardActive && !props.mailActive && !props.pipelineActive && !props.jarvisActive}
        onDashboard={props.onDashboard}
        mailActive={props.mailActive}
        onMail={props.onMail}
        onSettings={props.onSettings}
        onSettingsSection={props.onSettingsSection}
        onPipeline={props.onPipeline}
        pipelineActive={props.pipelineActive}
        // Private modules an admin key opens (ADR-076), as square buttons
        // beside Settings; nothing without one.
        onModule={props.onRoute}
        moduleActive={props.dashboardActive && !props.mailActive && !props.pipelineActive}
      />
      {actionsAt && (
        <MenuBox at={actionsAt} label="More actions" width={240} onClose={() => setActionsAt(null)}>
          <MenuItem icon={<TerminalIcon size={14} />} label="New shell" hint={keys('⌘T')} onClick={pickAction(() => props.onNewShell(activeProjectId))} />
          <MenuItem icon={<SearchIcon size={14} />} label="Search…" hint={keys('⌘K')} onClick={pickAction(props.onPalette)} />
          {props.onRoute && <MenuItem icon={<ListIcon size={14} />} label="History" onClick={pickAction(() => props.onRoute!('#/history'))} />}
          <MenuItem icon={<ShareGlyph size={13} />} label="Share your week" onClick={pickAction(() => setSharing(true))} />
        </MenuBox>
      )}
      {sharing && createPortal(<ShareDialog onClose={() => setSharing(false)} />, document.body)}
      {moreAt && (
        <MenuBox at={moreAt} label="Hidden projects and rows" width={260} onClose={() => setMoreAt(null)}>
          {hiddenProjects.map((n) => (
            <MenuItem key={n.project.id} icon={<EyeIcon size={14} />} label={n.project.name} hint="show" onClick={() => { setMoreAt(null); onHide(n.project.id, false) }} />
          ))}
          {hiddenRows.map(({ x, project }) => (
            <MenuItem key={x.session.session_id} icon={<EyeIcon size={14} />} label={`${x.title} · ${project}`} hint="show" onClick={() => { setMoreAt(null); onHideSession(x.session.session_id, false) }} />
          ))}
        </MenuBox>
      )}
      {menuAt && menuNode && (
        <ProjectMenu
          at={menuAt}
          name={menuNode.project.name}
          root={menuNode.project.root}
          hidden={hidden.has(menuNode.project.id)}
          tabs={props.tabCounts?.get(menuNode.project.id) ?? 0}
          chats={(allTabs ?? []).filter((t) => t.projectId === menuNode.project.id && props.tabLabels?.get(t.id)?.chat).length}
          editors={props.editors ?? null}
          onHide={(hide) => onHide(menuNode.project.id, hide)}
          onCloseTabs={() => props.onCloseProjectTabs?.(menuNode.project.id)}
          onOpenInEditor={props.onOpenInEditor ? (editorId) => props.onOpenInEditor!(menuNode.project.root, menuNode.project.name, editorId) : undefined}
          onAddRepo={props.onAddRepo && menuNode.project.root ? () => props.onAddRepo!(menuNode.project.id) : undefined}
          repos={menuNode.project.repos?.length ?? 0}
          onCopies={props.onCleanCopies && menuNode.project.kind === 'repo' ? () => props.onCleanCopies!(menuNode.project.id) : undefined}
          onFiles={props.onOpenFiles && menuNode.project.root ? () => props.onOpenFiles!(menuNode.project.id) : undefined}
          copies={menuNode.project.worktrees?.length ?? 0}
          onRemove={props.onRemoveProject ? () => props.onRemoveProject!(menuNode.project.id) : undefined}
          onClose={closeMenu}
        />
      )}
    </aside>
    </SubColorContext.Provider>
  )
}

function SectionHead({ label, action }: { label: string; action?: ReactNode }) {
  return (
    <div className="flex h-[28px] items-center gap-1.5 px-2 pt-1.5">
      <h2 className="text-[11px] font-semibold uppercase tracking-[0.07em] text-fg-faint">{label}</h2>
      <span className="ml-auto">{action}</span>
    </div>
  )
}

function IconButton({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      onClick={onClick}
      className="flex h-[26px] w-[26px] items-center justify-center rounded-[6px] text-fg-muted transition-colors hover:bg-[var(--app-row-hover)] hover:text-fg motion-reduce:transition-none"
    >
      {children}
    </button>
  )
}

