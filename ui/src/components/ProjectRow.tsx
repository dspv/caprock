/**
 * One project in the app's sidebar (WP-06), as an accordion (owner,
 * 2026-10-09: "which one is active, which to pick, unclear", translated).
 *
 * A project is one line: its name and, at its right, a short grey summary —
 * "● 1 needs you" (amber), else "● 2 running" (green), else "3 idle"
 * (lib/phase.ts projectSummary; owner, 2026-11-05, mockup V1). It is
 * folded by default, since the sidebar's Open section above lists every
 * open tab with its phase; the chevron unfolds it and the choice is kept per
 * project (`PROJECT_OPEN_KEY`). Unfolded, under it, every agent session
 * of the project, working, waiting or idle (owner, 2026-10-13, translated:
 * "show ONLY the agent sessions there; let the user hide or close them
 * himself; but don't move anything, don't add any of these extra
 * elements"): its tabs and its live sessions with no tab, one row each.
 * Shells and files have no row (they are in the tab strip), an ended
 * session drops off, and one hidden by hand is gone until it is shown
 * again from the sidebar's More… (or it next waits on you). It replaced,
 * the same day, only the active rows with the rest behind "+N more", and
 * before that one row per project. Rows sit in a fixed order
 * (lib/rowOrder.ts): by hand, then by when the session started, so picking
 * a row, opening it as a tab or a new event never moves it, and a new
 * session lands last. A row is dragged, or moved with ⌥⇧↑ ⌥⇧↓ (Ctrl+Shift
 * off macOS), to set the order. Rows keep the strip's names
 * (lib/tablabels.ts). A muted row runs with no tab; a click opens it as a
 * tab, or one started in another terminal read-only
 * (components/ObservePane.tsx). The tab in front is the one highlighted row
 * in the whole sidebar. Each tab's row carries the tab's ⌘1–⌘9 (projects
 * have no digit); a click on the project row opens its page; ⌥⌘↑ ⌥⌘↓
 * walk its rows (sessionStops). The chevron folds a project by hand.
 *
 * What waits on you is marked on its own row — the word "waiting" (or
 * "asks", at a permission prompt) in amber, bold —
 * since the separate Waiting on you block is gone (owner, 2026-10-11,
 * translated: "not needed at all, everything is already visible in
 * Projects"). Never with a fill or an edge: those are the tab in front's,
 * the one selected row (a user, 2026-10-15, translated: "which tab am I
 * working in?" — the waiting row and the front tab both looked selected).
 * A folded project still lists what waits in it with no tab (a tab that
 * waits is in Open, with its amber chip).
 *
 * A session row is 38px, its title 14px (a user, 2026-10-15: the 28px rows
 * at 12.5px could not be read). It says its state as one word at its right —
 * green while it works, amber while it waits, faint when idle — with no dot
 * before the title (owner, 2026-12-02, translated: "these lamps duplicate
 * the status and take space — remove the dots"), so the title starts where
 * the dot was; its subscription's stripe stays at its left edge. On a tab's
 * row, the tab's key follows, as
 * the footer's readable chip. The flat list's rows no longer name their
 * project: it is in the tooltip and the accessible name.
 *
 * Every nested row can be got rid of (owner, 2026-10-11, translated: "in the
 * project list with nested items nothing can be done … I can't close it or
 * hide it"). A tab row's × closes the tab, as ⌘W and the strip's × do — an
 * agent keeps running; a shell closes with it, after a question when it runs
 * a program (lib/closeShell). A row with no tab has a × that hides it from
 * the list — nothing is signalled, so it is the one action offered on a
 * session another terminal started (rule 7) — and, on what Caprock started,
 * ■, which stops it after the cockpit's confirmation. Hidden rows wait last
 * inside "+N more", muted, each with an open eye that shows it again (the
 * separate "N hidden · show" line went on 2026-10-13), and each comes back
 * by itself when it next waits on you (lib/sidebar.ts rowHidden). The same actions are in each
 * row's menu: a right-click, Shift+F10 or the context-menu key. The buttons
 * show on hover and focus, always on the tab in front, and always on a touch
 * screen, where there is no hover. A project's × closes its tabs and moves
 * it under Hidden, unless something still runs or waits in it: then only
 * its tabs close and it stays, its dot green. Delete and Backspace close
 * nothing.
 */
import { Fragment, memo, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent } from 'react'
import type { SessionSummary } from '@/lib/api'
import { rowHidden, type HiddenSessions, type ProjectNode, type SessionNode } from '@/lib/sidebar'
import type { Dot } from '@/lib/sidebar'
import { branchLabel } from '@/lib/sessionLabels'
import type { Tab } from '@/lib/tabs'
import { renameOf, type RenameOf, type TabLabel } from '@/lib/tablabels'
import { closeTitle, closeWord } from '@/lib/closeShell'
import { fmtUSD } from '@/lib/format'
import { agentGlyphLabel } from './AgentMarks'
import { CloseIcon, EyeIcon, EyeOffIcon, FileIcon, FolderIcon, GlobeIcon, MoreIcon, PencilIcon, PlusIcon, StopIcon, TerminalIcon } from './AppIcons'
import { RenameField } from './InlineRename'
import { renamable } from '@/lib/sessionNames'
import { LiveShareMenuItem } from './LiveShare'
import { MoveMenuItem } from './MoveSheet'
import { sessionAbout } from '@/lib/sidebar'
import { MenuBox, MenuItem, type MenuAt } from './RowMenu'
import { StopConfirm, stopLabel, type StopWhat } from './StopConfirm'
import { heldClass, jumpTabKey, keys, tabKey } from '@/lib/appkeys'
import { useJumpCode } from '@/lib/tabjump'
import { isMacPlatform } from '@/lib/appmode'
import { moveKey, orderRows, tabRowKey } from '@/lib/rowOrder'
import { STALLED_TIP, stalledWord, useStalledAge } from '@/lib/stalled'
import { SLIDE_MS, clampOffset, reducedMotion, shiftFor, slotFor, type Span } from '@/lib/dragSlot'
import { namingLeaf } from '@/lib/tabs'
import { HotMark } from './ResourceMeter'
import { QueuedMark } from './QueuedMark'
import { MachineTag } from './MachineTag'
import { instructionsSummary } from '@/lib/projectWizard'
import { rowRepo } from '@/lib/multirepo'
import { chatRowSuffix, isQuickChat } from '@/lib/quickchat'
import { idleEndedRecently, idleEndedText, idleEndedWord } from '@/lib/idleEnd'
import { PHASE_WORD, phaseOf, projectSummary, type Phase } from '@/lib/phase'
import { subColorOf } from '@/lib/subcolor'
import { groupScriptRuns, scriptRunsLabel } from '@/lib/scriptRuns'
import { SubStripe, useSubColorContext } from './SubColor'
import { PhaseSign } from './PhaseSign'
import { JumpBadge } from './JumpBadge'

const DOT_CLASS: Record<Dot, string> = {
  working: 'bg-ok',
  waiting: 'bg-warn app-ring',
  done: 'border border-fg-faint bg-transparent',
  looping: 'bg-danger',
  idle: 'bg-fg-faint/70',
  ended: 'border border-fg-faint/70 bg-transparent',
}

const DOT_LABEL: Record<Dot, string> = {
  working: 'working',
  waiting: 'waiting on you',
  done: 'done, nothing needed',
  looping: 'looping',
  idle: 'idle',
  ended: 'ended',
}

export function StatusDot({ dot }: { dot: Dot }) {
  return <span role="img" aria-label={DOT_LABEL[dot]} className={`inline-block h-[7px] w-[7px] shrink-0 rounded-full ${DOT_CLASS[dot]}`} />
}

/**
 * An Open row's phase — the row's one status mark, since session rows carry
 * no dot (owner, 2026-12-02) — as a 14px sign, no longer a word chip (owner,
 * 2026-12-09: the words took the title's room; components/PhaseSign.tsx).
 * The word is its tooltip and accessible name; a permission prompt says so
 * there.
 */
function PhaseChip({ phase, asks }: { phase: Phase; asks?: boolean }) {
  const tip = phase === 'needs-you' ? (asks ? 'Needs you: it asks permission' : 'Needs you: your turn') : undefined
  return <PhaseSign data-phase-chip={phase} phase={phase} word={PHASE_WORD[phase]} tip={tip} />
}

/** A stalled row's words in place of its state: *no reply 2d*, amber; never dropped on a narrow row. */
function StalledWord({ age }: { age: number }) {
  return <span data-stalled className="shrink-0 whitespace-nowrap text-[12px] text-warn" title={STALLED_TIP}>{stalledWord(age)}</span>
}

/** The one word a row says about its state. */
const STATE_WORD: Record<Dot, string> = {
  working: 'working',
  waiting: 'waiting',
  done: 'done',
  looping: 'looping',
  idle: 'idle',
  ended: 'done',
}

/** A short cost: "$0.42", "$12", "$1.2k". Nothing at all below a cent. */
export function fmtCostShort(v: number): string {
  if (!(v >= 0.005)) return ''
  if (v >= 1000) return `$${(v / 1000).toFixed(1)}k`
  if (v >= 100) return `$${Math.round(v)}`
  return fmtUSD(v)
}

/** "2 running", "1 running". Sessions and shells alike: both are work in the project. */
export function runningLabel(n: number): string {
  return `${n} running`
}

/** Whether a project's × only closes its tabs: something runs or waits in it, and hiding it would lose it. */
export function keepsProject(node: ProjectNode, stopped = 0): boolean {
  return node.live - stopped > 0 || node.waiting > 0
}

/**
 * Room at a nested row's right for its buttons, so they never sit on the
 * title: none, one or two 26px buttons. On hover and focus only, or always
 * (the tab in front; a touch screen, which has no hover).
 */
const PAD_ON_HOVER = [
  'pr-2',
  'pr-2 group-hover/row:pr-[36px] group-focus-within/row:pr-[36px] pointer-coarse:pr-[36px]',
  'pr-2 group-hover/row:pr-[64px] group-focus-within/row:pr-[64px] pointer-coarse:pr-[64px]',
] as const
const PAD_ALWAYS = ['pr-2', 'pr-[36px]', 'pr-[64px]'] as const
const ACTIONS_ON_HOVER = 'hidden group-hover/row:flex group-focus-within/row:flex pointer-coarse:flex'

type RowMenuState = MenuAt & { from: HTMLElement | null; kind: 'tab' | 'live'; id: string }

export interface ProjectRowProps {
  node: ProjectNode
  /** The project in front: open, its name bold. */
  current: boolean
  /** Its tabs, in strip order, with their labels; drawn when the project is open (current, or something runs or waits in it). */
  tabs: readonly Tab[]
  /** Each tab's ⌘1–⌘9, by tab id, drawn on its row as the strip draws it. */
  tabDigits?: ReadonlyMap<string, number>
  /** The rows' order set by hand, as row keys (lib/rowOrder.ts). */
  rowOrder?: readonly string[]
  /** Keeps a new order set by hand: every row's key, top to bottom. Absent, rows cannot be moved. */
  onReorder?: (projectId: string, keys: string[]) => void
  labels: ReadonlyMap<string, TabLabel>
  /** The tab in front, when the terminals are on screen. */
  activeTabId?: string
  onSelect: (id: string) => void
  onActivateTab: (tabId: string) => void
  /** Closes a tab exactly as ⌘W and the strip's × do; what runs in it keeps running. */
  onCloseTab?: (tabId: string) => void
  /** Opens, as a tab, a live session or shell of the project that has none. */
  onOpenLive?: (s: SessionSummary, projectId: string) => void
  onNewAgent: (projectId: string, cwd?: string) => void
  onNewShell: (projectId: string, cwd?: string) => void
  /** Right-click on a project row with no menu: the folder, for the editor menu (F18). */
  onFolderMenu?: (e: React.MouseEvent, path: string, label: string) => void
  /** Hidden by hand: its row action shows it again instead of closing it. */
  hidden?: boolean
  /** Shows a hidden project in the list again; absent, no such action. */
  onHide?: (id: string, hide: boolean) => void
  /** The project's ×: closes its tabs, and hides it when nothing runs in it. */
  onCloseProject?: (id: string) => void
  /** Opens the project menu at a point; `from` gets focus back when it closes. Absent, no menu. */
  onMenu?: (id: string, at: { x: number; y: number }, from: HTMLElement | null) => void
  /** Session rows hidden by hand, and when (lib/sidebar.ts rowHidden). */
  hiddenSessions?: HiddenSessions
  /** Hides a session's row from the list, or shows it again. Never signals anything (rule 7). Absent, no such action. */
  onHideSession?: (sessionId: string, hide: boolean) => void
}

export const ProjectRow = memo(function ProjectRow({
  node,
  current,
  tabs,
  tabDigits,
  rowOrder,
  onReorder,
  labels,
  activeTabId,
  onSelect,
  onActivateTab,
  onCloseTab,
  onOpenLive,
  onNewAgent,
  onNewShell,
  onFolderMenu,
  hidden = false,
  onHide,
  onCloseProject,
  onMenu,
  hiddenSessions,
  onHideSession,
}: ProjectRowProps) {
  const p = node.project
  const id = p.id
  // Every agent session of the project, in one fixed order (see above);
  // folded by hand, only what waits on you, so a fold never hides it.
  const [folded, setFolded] = useFolded(id)
  const live = useMemo(() => liveWithoutTab(node, hiddenSessions), [node, hiddenSessions])
  const nodes = useMemo(() => new Map(node.worktrees.flatMap((w) => w.sessions).map((x) => [x.session.session_id, x] as const)), [node])
  // In a project of several repositories each row names its repository
  // (ADR-077): the list stays one row per session, no repository rows.
  const items = useMemo(() => agentRows(tabs, labels, nodes, live, rowOrder, hiddenSessions).map((it) => ({ ...it, projectId: id, ownBranch: p.branch, repo: rowRepo(p, (it.node?.session ?? it.label?.session)?.cwd) })), [tabs, labels, nodes, live, rowOrder, hiddenSessions, id, p])
  const open = !folded
  const waitingOnly = folded && node.waiting > 0
  const visible = waitingOnly ? items.filter((it) => !!it.node?.waiting && !it.tab) : items
  const summary = projectSummary(node)
  // Other folders is a group, not a folder: no menu, no new agent in it.
  const isGroup = p.root === ''
  const menu = !isGroup && onMenu
  // Its shells end with it; only agents and what waits keep it listed.
  const keeps = node.agents > 0 || node.waiting > 0
  const openMenuFrom = (el: HTMLElement) => {
    const r = el.getBoundingClientRect()
    onMenu?.(id, { x: r.right - 4, y: r.bottom + 2 }, el)
  }
  return (
    <li className="grid grid-cols-1" data-project={id}>
      <div className="group relative">
        {/* The chevron folds it by hand: one line, what waits still listed. */}
        {items.length > 0 && (
          <button
            type="button"
            data-project-fold
            aria-label={`${folded ? 'Unfold' : 'Fold'} ${p.name}`}
            title={folded ? 'Unfold: list its sessions' : 'Fold: one line, what runs in it keeps running'}
            aria-expanded={!folded}
            onClick={() => setFolded(!folded)}
            className="absolute left-0 top-1/2 z-[1] flex h-[26px] w-[20px] -translate-y-1/2 items-center justify-center rounded-[5px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg"
          >
            <Chevron open={open} />
          </button>
        )}
        <button
          type="button"
          data-nav-row
          data-project-row={id}
          data-project-name={p.name}
          data-current={current || undefined}
          aria-expanded={items.length > 0 ? open : undefined}
          onClick={() => onSelect(id)}
          onContextMenu={menu
            ? (e) => { e.preventDefault(); onMenu(id, { x: e.clientX, y: e.clientY }, e.currentTarget) }
            : onFolderMenu && p.root ? (e) => onFolderMenu(e, p.root, p.name) : undefined}
          onKeyDown={menu ? (e) => {
            if (e.key === 'ContextMenu' || (e.key === 'F10' && e.shiftKey)) { e.preventDefault(); openMenuFrom(e.currentTarget) }
          } : undefined}
          aria-haspopup={menu ? 'menu' : undefined}
          aria-keyshortcuts={menu ? 'Shift+F10' : undefined}
          className={`app-row flex h-[32px] w-full min-w-0 items-center gap-2 rounded-[7px] pl-[22px] text-left ${isGroup ? 'pr-2 pointer-coarse:pr-[36px]' : 'pr-9 pointer-coarse:pr-[64px]'}`}
          title={`${isGroup ? 'Sessions in folders you have not added as a project. Add one with Add project.' : `${p.repos?.length ? `${p.root} · ${p.repos.map((r) => r.name).join(', ')}` : p.root || p.name}${p.root ? `\n${instructionsSummary(p).text}` : ''}`}`}
        >
          <span className={`min-w-0 flex-1 truncate text-[13px] ${current ? 'font-semibold text-fg' : 'text-fg-muted'}`}>
            {p.name}
            {/* A multi-repo project (ADR-055) says how many it holds. */}
            {!!p.repos?.length && <span className="ml-1.5 text-[11px] font-normal text-fg-faint">{p.repos.length} repos</span>}
          </span>
          {summary && (
            <span data-project-summary className="inline-flex min-w-0 shrink items-center gap-[5px] whitespace-nowrap text-[11.5px] text-fg-faint group-hover:invisible" title={summary.text}>
              {summary.tone && <span aria-hidden className={`inline-block h-[6px] w-[6px] shrink-0 rounded-full ${summary.tone === 'warn' ? 'bg-warn' : 'bg-ok'}`} />}
              <span className={`truncate ${summary.tone === 'warn' ? 'text-warn' : ''}`}>{summary.text}</span>
            </span>
          )}
        </button>
        {/* New agent here, in reach without a hover: the one action asked for
          * from the row itself (owner, 2026-10-11). The hover strip covers it.
          * On a touch screen, which has no hover, the menu sits beside it. */}
        {!isGroup && (
          <span className="absolute right-1 top-1/2 flex -translate-y-1/2 items-center gap-0.5 group-hover:invisible">
            {menu && (
              <span className="hidden pointer-coarse:flex">
                <RowAction label={`Project menu for ${p.name}`} title={`${p.name}: hide, close its tabs, remove`} popup onClick={(el) => openMenuFrom(el)}><MoreIcon size={15} /></RowAction>
              </span>
            )}
            <button type="button" data-project-new aria-label={`New agent in ${p.name}`} title={startAgentTip(p.name)} onClick={() => onNewAgent(id)}
              className="flex h-[26px] w-[26px] items-center justify-center rounded-[6px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-accent">
              <PlusIcon size={14} />
            </button>
          </span>
        )}
        {/* Outside projects is a group, not a folder: only hide and show,
          * so it can leave the list like any project (owner, 2026-10-11). */}
        {isGroup && onHide && (
          <span className="absolute right-1 top-1/2 hidden -translate-y-1/2 items-center gap-0.5 group-hover:flex group-focus-within:flex pointer-coarse:flex">
            {hidden
              ? <RowAction label={`Show ${p.name} in the list again`} onClick={() => onHide(id, false)}><EyeIcon size={14} /></RowAction>
              : <RowAction label={`Hide ${p.name}: it moves under Hidden; a quick chat ends with its tab, the rest keeps running`} onClick={() => onHide(id, true)}><EyeOffIcon size={14} /></RowAction>}
          </span>
        )}
        {/* Actions on hover or focus, where the figures sit: the row stays one line. */}
        {!isGroup && (
          <span className="absolute right-1 top-1/2 hidden -translate-y-1/2 items-center gap-0.5 group-hover:flex group-focus-within:flex">
            <RowAction label={`New agent in ${p.name}`} title={startAgentTip(p.name)} onClick={() => onNewAgent(id)}><PlusIcon size={14} /></RowAction>
            <RowAction label={`New terminal in ${p.name}`} title={`New terminal in ${p.name}: a command line in its folder`} onClick={() => onNewShell(id)}><TerminalIcon size={14} /></RowAction>
            {!hidden && onHide && !isGroup && (
              <RowAction label={`Hide ${p.name}: it moves under Hidden; what runs in it keeps running`} onClick={() => onHide(id, true)}><EyeOffIcon size={14} /></RowAction>
            )}
            {menu && (
              <RowAction label={`More for ${p.name}: hide, close its tabs, remove`} popup onClick={(el) => openMenuFrom(el)}><MoreIcon size={15} /></RowAction>
            )}
            {hidden ? (
              onHide && <RowAction label={`Show ${p.name} in the list again`} onClick={() => onHide(id, false)}><EyeIcon size={14} /></RowAction>
            ) : onCloseProject && (
              <RowAction
                label={`Close project ${p.name}`}
                title={keeps
                  ? `Close project: its tabs and shells close. Its agents keep running, so it stays in the list (${runningLabel(Math.max(node.agents, node.waiting))}).`
                  : 'Close project: its tabs and shells close and it moves under Hidden. A shell running a program asks first.'}
                onClick={() => onCloseProject(id)}
              >
                <CloseIcon size={14} />
              </RowAction>
            )}
          </span>
        )}
      </div>
      {visible.length > 0 && (open || waitingOnly) && (
        <SessionList
          items={items}
          visible={visible}
          orderId={id}
          ariaLabel={`${p.name}: sessions`}
          activeTabId={activeTabId}
          onActivateTab={onActivateTab}
          onCloseTab={onCloseTab}
          onOpenLive={onOpenLive}
          onHideSession={onHideSession}
          onReorder={onReorder}
          digits={tabDigits}
        />
      )}
    </li>
  )
})

/** A session row with the project it belongs to: what SessionList draws. */
export type SidebarRow = LeadItem & {
  projectId: string
  /** The project's own branch: a row names its branch only when it differs. */
  ownBranch?: string
  /** The flat list's: not drawn on the row, said in its tooltip and accessible name. */
  projectName?: string
  /** Its repository, in a project of several (ADR-077): drawn where the branch goes, before it. */
  repo?: string
}

/**
 * Session rows, one line each (38px), in their fixed order: under a
 * project, or every project's in one flat list (the sidebar's *Group by
 * project* off). A row opens on a click, closes its tab or hides itself
 * from its ×, has a menu (right-click, Shift+F10) with Stop…, and moves by
 * hand: dragged within its own list, drawn as it happens (pointer events,
 * as the strip's tabs, since the desktop shell takes HTML5 drops), or with
 * ⌥⇧↑ ⌥⇧↓ (Ctrl+Shift off macOS) on a focused row; the order is kept
 * under `orderId`.
 */
export function SessionList({ items, visible = items, orderId, ariaLabel, activeTabId, onActivateTab, onCloseTab, onOpenLive, onHideSession, onReorder, digits, untabbedHeading, variant }: {
  items: readonly SidebarRow[]
  /**
   * `open`: the sidebar's Open section (owner, 2026-11-05, mockup V1) — every
   * tab on two lines, its title and its project under it in grey, with its
   * phase as a coloured chip (lib/phase.ts) and its ⌘ digit.
   */
  variant?: 'open'
  /**
   * A quiet line above the rows with no tab, where the tabbed ones end: the
   * flat list's "Running, no tab" (owner, 2026-10-14). There the tabbed rows
   * come first; under a project the two are mixed in a kept order, so none.
   */
  untabbedHeading?: string
  /** The rows on screen; `items` when absent. Moving keeps the whole order. */
  visible?: readonly SidebarRow[]
  /** Where the order set by hand is kept: a project's id, or '*' for the flat list. */
  orderId: string
  ariaLabel: string
  activeTabId?: string
  onActivateTab: (tabId: string) => void
  onCloseTab?: (tabId: string) => void
  onOpenLive?: (s: SessionSummary, projectId: string) => void
  onHideSession?: (sessionId: string, hide: boolean) => void
  onReorder?: (orderId: string, keys: string[]) => void
  /** Each tab's ⌘ digit, by tab id, as the strip numbers it; a row with no tab has none. */
  digits?: ReadonlyMap<string, number>
}) {
  const allKeys = useMemo(() => items.map(leadKey), [items])
  // A project's runs a script started fold into one row (lib/scriptRuns.ts);
  // a click opens it to the rows. Open or not is this list's, not kept.
  const entries = useMemo(() => groupScriptRuns(visible), [visible])
  const [openRuns, setOpenRuns] = useState<ReadonlySet<string>>(() => new Set())
  const toggleRuns = (projectId: string) => setOpenRuns((cur) => {
    const next = new Set(cur)
    if (next.has(projectId)) next.delete(projectId)
    else next.add(projectId)
    return next
  })
  const shown = useMemo(() => entries.flatMap((e) => (e.kind === 'row' ? [e.row] : openRuns.has(e.projectId) ? e.rows : [])), [entries, openRuns])
  const [dragKey, setDragKey] = useState<string | null>(null)
  const dragged = useRef(false)
  const listRef = useRef<HTMLUListElement>(null)
  // The landing of a released row, run once the reorder it asked for is laid
  // out (before paint, so the row never flashes at its old offset in its new
  // place), or on the next frame when no render follows.
  const landing = useRef<(() => void) | null>(null)
  useLayoutEffect(() => { landing.current?.() })
  const reorder = (key: string, target: string, where: 'before' | 'after') => {
    const next = moveKey(allKeys, key, target, where)
    if (next.join('\n') !== allKeys.join('\n')) onReorder?.(orderId, next)
  }
  // A press that moves past 4px is a drag, drawn as it happens, as the
  // strip's tabs are (owner, 2026-10-23): the row follows the pointer up and
  // down its own list, raised over the others, which slide apart by its own
  // height to open the slot it will land in. Released over the list it
  // lands there; released off the list, or on Escape, it slides back and
  // nothing moves. Pointer events, never HTML5 drag and drop (the desktop
  // shell takes those).
  const pressRow = (key: string) => (e: ReactPointerEvent<HTMLElement>) => {
    if (!onReorder || e.button !== 0 || (e.target as Element).closest('[data-row-actions]')) return
    const el = e.currentTarget
    const pointer = e.pointerId
    const x0 = e.clientX
    const y0 = e.clientY
    dragged.current = false
    let drag: RowDragState | null = null
    const begin = () => {
      // Only along its own list: the rows of this <ul> under this order.
      const list = listRef.current
      if (!list) return
      const group = [...list.querySelectorAll<HTMLElement>(':scope > [data-row-key]')].filter((r) => r.dataset.rowProject === orderId)
      const at = group.indexOf(el)
      if (at < 0) return
      const spans = group.map((r) => { const b = r.getBoundingClientRect(); return { start: b.top, size: b.height } })
      const gap = parseFloat(getComputedStyle(list).rowGap) || 0
      // Rows differ in height: the slot is the dragged row's own.
      drag = { group, spans, at, slot: at, step: spans[at]!.size + gap }
      el.style.transition = 'none'
      // Raised over the others, with an opaque fill: the sidebar is
      // see-through in the app, and the rows it passes would show through.
      el.style.zIndex = '10'
      el.style.borderRadius = '7px'
      el.style.boxShadow = '0 4px 12px rgb(0 0 0 / 0.22), 0 0 0 1px color-mix(in srgb, var(--color-fg) 10%, transparent)'
      el.style.background = 'color-mix(in srgb, var(--color-fg) 7%, var(--color-panel))'
      const smooth = reducedMotion() ? 'none' : `transform ${SLIDE_MS}ms ease-out`
      for (const r of group) if (r !== el) r.style.transition = smooth
      // Moves outside the window still reach the drag.
      try { el.setPointerCapture(pointer) } catch { /* jsdom, or the pointer is gone */ }
    }
    const follow = (d: RowDragState, x: number, y: number) => {
      const dy = clampOffset(d.spans, d.at, y - y0)
      el.style.transform = `translateY(${dy}px)`
      // Off the list the slot closes: a release there moves nothing.
      const slot = overList(listRef.current, x, y) ? slotFor(d.spans, d.at, dy) : d.at
      d.slot = slot
      d.group.forEach((row, j) => {
        if (j === d.at) return
        const shift = shiftFor(j, d.at, slot, d.step)
        row.style.transform = shift ? `translateY(${shift}px)` : ''
      })
    }
    const onMove = (m: PointerEvent) => {
      if (!dragged.current && Math.hypot(m.clientX - x0, m.clientY - y0) > 4) {
        dragged.current = true
        setDragKey(key)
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
      setDragKey(null)
      // A release off every row clicks no row, so nothing else would clear it.
      setTimeout(() => { dragged.current = false }, 0)
      const d: RowDragState | null = drag
      if (!d) return
      const slot = commit ? d.slot : d.at
      const from = el.getBoundingClientRect().top
      const quick = reducedMotion()
      landing.current = () => {
        landing.current = null
        // The rows that made room are already where the reorder puts them;
        // after a cancel they slide back.
        for (const row of d.group) {
          if (row === el) continue
          if (slot !== d.at) row.style.transition = 'none'
          row.style.transform = ''
        }
        el.style.transform = ''
        const offset = from - el.getBoundingClientRect().top
        if (offset && !quick) {
          el.style.transform = `translateY(${offset}px)`
          void el.offsetHeight
          el.style.transition = `transform ${SLIDE_MS}ms ease-out`
          el.style.transform = ''
        }
        setTimeout(() => {
          for (const row of d.group) row.style.transition = ''
          el.style.zIndex = ''
          el.style.borderRadius = ''
          el.style.boxShadow = ''
          el.style.background = ''
        }, quick ? 0 : SLIDE_MS + 20)
      }
      const target = d.group[slot]?.dataset.rowKey
      if (slot !== d.at && target) reorder(key, target, slot > d.at ? 'after' : 'before')
      requestAnimationFrame(() => landing.current?.())
    }
    const onUp = (u: PointerEvent) => {
      if (drag) follow(drag, u.clientX, u.clientY)
      finish(overList(listRef.current, u.clientX, u.clientY))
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
  // The click that ends a drag opens nothing.
  const onClickCapture = (e: React.MouseEvent) => {
    if (dragged.current) { dragged.current = false; e.preventDefault(); e.stopPropagation() }
  }
  // ⌥⇧↑ ⌥⇧↓ on macOS; Ctrl+Shift off it, where Alt+Shift arrows are the app's (lib/appkeys.ts).
  const onMoveKey = (e: ReactKeyboardEvent<HTMLElement>) => {
    const mods = isMacPlatform() ? e.altKey && !e.ctrlKey : e.ctrlKey && !e.altKey
    if (!onReorder || !mods || !e.shiftKey || e.metaKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return
    const key = (e.target as HTMLElement).closest<HTMLElement>('[data-row-key]')?.dataset.rowKey
    if (!key) return
    e.preventDefault()
    e.stopPropagation()
    const on = shown.map(leadKey)
    const at = on.indexOf(key)
    const to = on[at + (e.key === 'ArrowUp' ? -1 : 1)]
    if (at < 0 || !to) return
    reorder(key, to, e.key === 'ArrowUp' ? 'before' : 'after')
  }
  const [rowMenu, setRowMenu] = useState<RowMenuState | null>(null)
  const [stopping, setStopping] = useState<{ sessionId: string; what: StopWhat } | null>(null)
  const closeRowMenu = () => {
    const from = rowMenu?.from
    setRowMenu(null)
    if (from?.isConnected) requestAnimationFrame(() => { if (document.activeElement === document.body) from.focus() })
  }
  const confirm = (sessionId: string) => stopping?.sessionId === sessionId && (
    <li className="py-1 pl-[22px] pr-1">
      <StopConfirm sessionId={stopping.sessionId} what={stopping.what} onDone={() => setStopping(null)} />
    </li>
  )
  // The session (or shell tab) whose name is being typed in place of its row.
  const [renaming, setRenaming] = useState<string | null>(null)
  const renameRow = (of: RenameOf) => (
    <li className="flex h-[38px] items-center pl-[22px] pr-1">
      <RenameField of={of} onDone={() => setRenaming(null)} />
    </li>
  )
  const itemRow = (it: SidebarRow) => {
    const k = leadKey(it)
    const drag: RowDrag = { rowKey: k, projectId: orderId, dragging: dragKey === k, onPress: onReorder ? pressRow(k) : undefined }
    const proj = it.projectName !== undefined ? { name: it.projectName, id: it.projectId } : undefined
    const flat = proj !== undefined
    const digit = it.tab ? digits?.get(it.tab.id) : undefined
    if (!it.tab) {
      const x = it.node!
      const named = renamable(x.session, x.isShell)
      if (named && renaming === x.session.session_id) {
        return renameRow({ kind: 'session', id: x.session.session_id, initial: x.session.name?.trim() || sessionAbout(x.session), current: x.session.name ?? '' })
      }
      return (
        <>
          <LiveRow
            onRename={named ? () => setRenaming(x.session.session_id) : undefined}
            item={x}
            flat={flat}
            drag={drag}
            project={proj}
            ownBranch={it.ownBranch}
            repo={it.repo}
            onOpen={() => onOpenLive?.(x.session, it.projectId)}
            onStop={x.session.owned ? () => setStopping({ sessionId: x.session.session_id, what: 'session' }) : undefined}
            onHide={onHideSession ? () => onHideSession(x.session.session_id, true) : undefined}
            onMenu={(at, from) => setRowMenu({ ...at, from, kind: 'live', id: k })}
          />
          {confirm(x.session.session_id)}
        </>
      )
    }
    const t = it.tab
    const l = it.label
    // An agent's tab renames its session; a shell's, the agent in it or the tab itself (lib/tablabels.ts).
    const named = renameOf(l)
    if (named && renaming === named.id) return renameRow(named)
    return (
      <>
        <TabRow
          onRename={named ? () => setRenaming(named.id) : undefined}
          drag={drag}
          project={proj}
          flat={flat}
          digit={digit}
          tab={t}
          label={l}
          variant={variant}
          repo={it.repo}
          waiting={!!it.node?.waiting}
          asks={!!it.node?.asks}
          active={t.id === activeTabId}
          onOpen={() => onActivateTab(t.id)}
          onClose={onCloseTab ? () => onCloseTab(t.id) : undefined}
          onMenu={(at, from) => setRowMenu({ ...at, from, kind: 'tab', id: k })}
        />
        {l?.session && confirm(l.session.session_id)}
      </>
    )
  }
  const rowMenuContent = () => {
    if (!rowMenu) return null
    const it = items.find((x) => leadKey(x) === rowMenu.id)
    if (!it) return null
    if (it.tab) {
      const tab = it.tab
      const l = it.label
      const stop = stoppable(l)
      const rename = renameOf(l)
      const sid = l?.session?.session_id
      const hideable = !!onHideSession && !!sid && l?.file === undefined && !l?.isShell && l?.session?.status !== 'ended'
      return (
        <MenuBox at={rowMenu} label={`${l?.title ?? tab.title}: tab actions`} width={232} onClose={closeRowMenu}>
          {rename && (
            <MenuItem icon={<PencilIcon size={14} />} label="Rename…" onClick={() => { setRowMenu(null); setRenaming(rename.id) }} />
          )}
          {sid && l?.file === undefined && !l?.isShell && <LiveShareMenuItem session={{ id: sid, title: l?.title ?? tab.title }} onPick={() => setRowMenu(null)} />}
          {l?.session && l.file === undefined && !l.isShell && <MoveMenuItem session={l.session} title={l.title} onPick={() => setRowMenu(null)} />}
          {l?.remote && l.machineId && <MoveMenuItem session={l.remote} from={l.machineId} title={l.title} onPick={() => setRowMenu(null)} />}
          {onCloseTab && <MenuItem icon={<CloseIcon size={14} />} label={closeWord(l?.file !== undefined, !!l?.isShell)} hint={keys('⌘W')} onClick={() => { setRowMenu(null); onCloseTab(tab.id) }} />}
          {onCloseTab && hideable && (
            <MenuItem icon={<EyeOffIcon size={14} />} label="Close tab and hide from the list" onClick={() => { setRowMenu(null); onCloseTab(tab.id); onHideSession!(sid!, true) }} />
          )}
          {stop && <MenuItem icon={<StopIcon size={14} />} label={stopLabel(stop.what)} tone="danger" onClick={() => { setRowMenu(null); setStopping(stop) }} />}
        </MenuBox>
      )
    }
    const x = it.node!
    const canStop = x.session.owned && x.session.status !== 'ended'
    return (
      <MenuBox at={rowMenu} label={`${x.title}: actions`} width={232} onClose={closeRowMenu}>
        <MenuItem icon={<PlusIcon size={14} />} label={x.session.owned ? 'Open as a tab' : 'Open in a tab, read-only'} onClick={() => { setRowMenu(null); onOpenLive?.(x.session, it.projectId) }} />
        {renamable(x.session, x.isShell) && <MenuItem icon={<PencilIcon size={14} />} label="Rename…" onClick={() => { setRowMenu(null); setRenaming(x.session.session_id) }} />}
        {!x.isShell && <LiveShareMenuItem session={{ id: x.session.session_id, title: x.title }} onPick={() => setRowMenu(null)} />}
        {!x.isShell && <MoveMenuItem session={x.session} title={x.title} onPick={() => setRowMenu(null)} />}
        {onHideSession &&<MenuItem icon={<EyeOffIcon size={14} />} label="Hide from the list" onClick={() => { setRowMenu(null); onHideSession(x.session.session_id, true) }} />}
        {canStop && <MenuItem icon={<StopIcon size={14} />} label={stopLabel('session')} tone="danger" onClick={() => { setRowMenu(null); setStopping({ sessionId: x.session.session_id, what: 'session' }) }} />}
      </MenuBox>
    )
  }
  return (
    <>
      <ul ref={listRef} className="grid grid-cols-1 pb-1" role="group" aria-label={ariaLabel} onKeyDown={onMoveKey} onClickCapture={onClickCapture}>
        {/* Every agent session in its fixed place (lib/rowOrder.ts). */}
        {entries.map((e, i) => {
          const prev = entries[i - 1]
          const heading = untabbedHeading && (e.kind === 'runs' || !e.row.tab) && (!prev || (prev.kind === 'row' && !!prev.row.tab)) && (
            <li data-untabbed-heading className="px-2 pb-0.5 pt-2.5 text-[10.5px] font-medium uppercase tracking-[0.06em] text-fg-faint">
              {untabbedHeading}
            </li>
          )
          if (e.kind === 'row') {
            return (
              <Fragment key={leadKey(e.row)}>
                {heading}
                {itemRow(e.row)}
              </Fragment>
            )
          }
          const open = openRuns.has(e.projectId)
          return (
            <Fragment key={`runs:${e.projectId}`}>
              {heading}
              <ScriptRunsRow projectId={e.projectId} count={e.rows.length} working={e.working} projectName={e.projectName} open={open} onToggle={() => toggleRuns(e.projectId)} />
              {open && e.rows.map((r) => <Fragment key={leadKey(r)}>{itemRow(r)}</Fragment>)}
            </Fragment>
          )
        })}
      </ul>
      {rowMenuContent()}
    </>
  )
}

/**
 * A project's runs a script started, folded into one row (lib/scriptRuns.ts):
 * *7 background runs · caprock-web*, a spinner while any of them works. A
 * click opens it to the rows, which are the usual ones; a second folds them.
 */
function ScriptRunsRow({ projectId, count, working, projectName, open, onToggle }: {
  projectId: string
  count: number
  working: number
  /** The flat list's: the row names its project, the list mixing projects. */
  projectName?: string
  open: boolean
  onToggle: () => void
}) {
  const label = scriptRunsLabel(count, projectName)
  return (
    <li>
      <button
        type="button"
        data-nav-row
        data-script-runs={projectId}
        aria-expanded={open}
        onClick={onToggle}
        title={`${count} runs a script or another program started (codex exec, claude -p)${projectName ? ` in ${projectName}` : ''}${working ? `, ${working} working` : ''}. Each leaves the list when it ends; History keeps it. ${open ? 'Fold them' : 'Show them'}`}
        className={`app-row flex h-[32px] w-full min-w-0 items-center gap-1.5 rounded-[7px] pr-2 text-left text-[12.5px] text-fg-muted ${rowPad(projectName !== undefined)}`}
      >
        <Chevron open={open} />
        <span className="num min-w-0 flex-1 truncate">{label}</span>
        {working > 0 && (
          <span data-script-runs-working role="img" aria-label={`${working} working`} className="h-3 w-3 shrink-0 animate-spin rounded-full border-[1.5px] border-border-strong border-t-accent motion-reduce:animate-none" />
        )}
      </button>
    </li>
  )
}

/** A flat row's project, for a screen reader only: the row has no room to draw it, its tooltip says it too. */
function ProjectName({ project }: { project: { name: string; id: string } }) {
  return <span data-row-project className="sr-only">{`, ${project.name}`}</span>
}

/** A row's left padding: under a project it sits in from the chevron; the flat list has none to clear. */
const rowPad = (flat?: boolean) => (flat ? 'pl-[10px]' : 'pl-[22px]')

/** What a tab's Stop… would stop: its session, when Caprock started it and it still runs (rule 7). */
function stoppable(l?: TabLabel): { sessionId: string; what: StopWhat } | undefined {
  const s = l?.session
  if (!s || l?.file !== undefined || !s.owned || s.status === 'ended') return undefined
  return { sessionId: s.session_id, what: l!.isShell ? 'shell' : 'session' }
}

/** A tab row's agent, for its tooltip; a shell named after the agent in it says which shell: "Claude Code · in Shell 1". */
function tabAgent(l?: TabLabel): string {
  if (l?.inside) return `${agentGlyphLabel(l.inside.agent, false)} · in ${l.shellName ?? 'a shell'}`
  return l?.session ? agentGlyphLabel(l.session.agent, l.isShell) : ''
}

/**
 * The state at a row's right — the row's one status mark, since session
 * rows carry no dot (owner, 2026-12-02) — as the Open rows' sign (owner,
 * 2026-12-09; components/PhaseSign.tsx), its word the tooltip and accessible
 * name. None for a file; a shell says only what is happening in it. "asks"
 * for a permission prompt.
 */
function StateWord({ dot, asks }: { dot: Dot; asks?: boolean }) {
  const tip = dot === 'waiting' ? (asks ? 'Waiting on you: it asks permission' : 'Waiting on you: your turn') : undefined
  return <PhaseSign data-state={dot} phase={phaseOf(dot)} word={dot === 'waiting' && asks ? 'asks' : STATE_WORD[dot]} tip={tip} />
}

/**
 * Whether a row says its state in words: an agent's always; a plain shell
 * only while something happens in it (its dot used to say so alone) — an
 * idle or finished shell says nothing, its title naming it a shell.
 */
function shellSays(isShell: boolean, dot: Dot): boolean {
  return !isShell || dot === 'working' || dot === 'waiting' || dot === 'looping'
}

/** A row's right-click, Shift+F10 and context-menu key: its menu, at the pointer or under the row. */
function menuHandlers(onMenu: (at: MenuAt, from: HTMLElement | null) => void) {
  return {
    onContextMenu: (e: React.MouseEvent<HTMLElement>) => { e.preventDefault(); onMenu({ x: e.clientX, y: e.clientY }, e.currentTarget) },
    onKeyDown: (e: React.KeyboardEvent<HTMLElement>) => {
      if (e.key === 'ContextMenu' || (e.key === 'F10' && e.shiftKey)) {
        e.preventDefault()
        const r = e.currentTarget.getBoundingClientRect()
        onMenu({ x: r.right - 4, y: r.bottom + 2 }, e.currentTarget)
      }
    },
  }
}

/** A row's place for moving it by hand: its key, its project, and the press that starts a drag. */
interface RowDrag {
  rowKey: string
  projectId: string
  dragging: boolean
  onPress?: (e: ReactPointerEvent<HTMLElement>) => void
}

/** A row being dragged: its list laid out as it was at the start, and the slot it would land in. */
interface RowDragState {
  group: HTMLElement[]
  spans: Span[]
  /** Its place in the list, and the place it would take now. */
  at: number
  slot: number
  /** How far a neighbour slides to make room: the dragged row's height and the gap. */
  step: number
}

/** Whether a point is over a list: a little give at the sides, about half a row above and below. */
function overList(list: HTMLElement | null, x: number, y: number): boolean {
  if (!list) return false
  const r = list.getBoundingClientRect()
  return x >= r.left - 8 && x <= r.right + 8 && y >= r.top - 20 && y <= r.bottom + 20
}

/** The attributes that make a row's <li> a drop target and a drag handle. */
function dragProps(drag?: RowDrag) {
  if (!drag) return {}
  return {
    'data-row-key': drag.rowKey,
    'data-row-project': drag.projectId,
    'data-dragging': drag.dragging || undefined,
    onPointerDown: drag.onPress,
  }
}

function TabRow({ tab, label, repo, active, waiting, asks, onOpen, onClose, onMenu, onRename, drag, project, flat, digit, variant }: {
  tab: Tab
  /** The Open section's two-line row with its phase chip (SessionList). */
  variant?: 'open'
  /** Its repository in a project of several (ADR-077). */
  repo?: string
  /** In the flat list: no indent under a project. */
  flat?: boolean
  /** Double-click names it: an agent's tab only. */
  onRename?: () => void
  label?: TabLabel
  drag?: RowDrag
  project?: { name: string; id: string }
  digit?: number
  active: boolean
  /** Waits on you now: the amber mark (lib/sidebar.ts SessionNode.waiting). */
  waiting: boolean
  asks: boolean
  onOpen: () => void
  onClose?: () => void
  onMenu: (at: MenuAt, from: HTMLElement | null) => void
}) {
  const title = label?.title ?? tab.title
  const isFile = label?.file !== undefined
  // A quick chat's tab: its model after the title, when the title does not say it.
  const chatModelName = label?.chat && label.session ? chatRowSuffix(label.session, title, false).model : undefined
  const word = !isFile && label?.session && (label.inside || shellSays(!!label.isShell, label.dot)) ? label.dot : undefined
  // An agent's turn with no reply for STALL_MS says so (lib/stalled.ts); a shell's only with an agent inside it.
  const stall = useStalledAge(isFile ? undefined : label?.inside ?? (label?.isShell ? undefined : label?.session), asks || label?.dot === 'waiting')
  const closeTip = closeTitle(isFile, !!label?.isShell, !!label?.chat, !!label?.session?.owned && label.session.status !== 'ended')
  const n = onClose ? 1 : 0
  // ⌘1–9 do not reach it: its jump letter stands where the digit would (owner, 2026-12-28).
  const jumpCode = useJumpCode(tab.id)
  const keyChip = digit ? tabKey(digit) : jumpCode ? jumpTabKey(jumpCode) : ''
  // Its subscription's stripe: an agent's session, or the agent inside a shell (lib/subcolor.ts).
  const subOf = isFile || label?.machine !== undefined ? undefined : label?.inside ?? (label?.isShell ? undefined : label?.session)
  const colors = useSubColorContext()
  // No session, no colour: subColorOf reads a missing agent as Claude, which painted a shell or file in the default subscription's.
  const sub = subOf ? subColorOf(colors, subOf.agent, subOf.subscription) : undefined
  const subTip = sub ? `on ${sub.name}` : ''
  if (variant === 'open') {
    // A file, a page or the Files tab has no phase; an agent's tab before the list answers is idle.
    const kind = namingLeaf(tab).target.kind
    const phase = kind === 'session' || kind === 'shell' || kind === 'observe' || kind === 'remote' ? phaseOf(label?.dot ?? 'idle') : undefined
    // A session on another computer: that computer's tag where the project
    // goes, as its row under Computers has it (issue #1085).
    const on = label?.machine
    const under = on !== undefined ? '' : [project?.name, label?.branch, chatModelName].filter(Boolean).join(' · ')
    return (
      <li className="@container/srow group/row relative" {...dragProps(drag)}>
        <button
          type="button"
          data-nav-row
          data-tab-row={tab.id}
          data-open-row={tab.id}
          data-remote-row={on !== undefined ? '' : undefined}
          data-session-id={label?.session?.session_id}
          data-waiting={waiting || undefined}
          data-selected={active || undefined}
          data-sub={sub?.name}
          aria-current={active ? 'true' : undefined}
          aria-haspopup="menu"
          aria-keyshortcuts="Shift+F10"
          onClick={onOpen}
          onDoubleClick={onRename}
          {...menuHandlers(onMenu)}
          className={`app-row flex min-h-[42px] w-full min-w-0 items-center gap-2 rounded-[7px] py-1 pl-[10px] text-left ${active ? `app-row-selected ${PAD_ALWAYS[n]}` : PAD_ON_HOVER[n]}`}
          title={[label?.file ?? title, tabAgent(label), subTip, repo, label?.branch, on !== undefined ? [label?.folder, `on ${on}`].filter(Boolean).join(' ') : project?.name, stall !== null ? stalledWord(stall) : phase ? PHASE_WORD[phase] : ''].filter(Boolean).join(' · ') + (stall !== null ? `\n${STALLED_TIP}` : '')}
        >
          {/* No status dot: the chip at the right says it (owner, 2026-12-02). A file, a page and the Files tab keep their icon. */}
          {phase === undefined && stall === null && (
            kind === 'page' ? <GlobeIcon size={12} className="shrink-0 text-fg-faint" />
            : kind === 'files' ? <FolderIcon size={12} className="shrink-0 text-fg-faint" />
            : <FileIcon size={12} className="shrink-0 text-fg-faint" />)}
          <span className="flex min-w-0 flex-1 flex-col">
            <span data-row-title className={`truncate text-[13.5px] leading-[18px] ${active ? 'font-semibold text-fg' : 'font-medium text-fg'}`}>{title}</span>
            {under && <span data-row-project-name className="truncate text-[11.5px] leading-[15px] text-fg-faint">{under}</span>}
            {on !== undefined && (
              <span className="flex min-w-0 items-center gap-1.5 leading-[15px]">
                {label?.folder && <span data-row-project-name className="min-w-0 truncate text-[11.5px] text-fg-faint">{label.folder}</span>}
                <MachineTag name={on} className="max-w-full" />
              </span>
            )}
          </span>
          {sub && <span className="sr-only">{`, ${subTip}`}</span>}
          {!isFile && <HotMark sessionId={label?.session?.session_id} />}
          {!isFile && <QueuedMark sessionId={label?.session?.session_id} />}
          {stall !== null ? <StalledWord age={stall} /> : phase && <PhaseChip phase={phase} asks={asks} />}
          {stall === null && phase === 'needs-you' && asks && <span className="sr-only">, it asks permission</span>}
          {keyChip && <kbd {...(digit ? { 'data-row-key-digit': '' } : { 'data-row-key-jump': jumpCode })} aria-hidden className={`app-kbd-key shrink-0${heldClass()} ${onClose && !active ? 'group-hover/row:hidden group-focus-within/row:hidden' : ''}`}>{keyChip}</kbd>}
        </button>
        <SubStripe sub={sub} />
        <JumpBadge tabId={tab.id} row />
        {onClose && (
          <span data-row-actions className={`absolute right-1 top-1/2 -translate-y-1/2 items-center gap-0.5 ${active ? 'flex' : ACTIONS_ON_HOVER}`}>
            <RowAction label={`${closeWord(isFile, !!label?.isShell)} ${title}`} title={closeTip} onClick={onClose}><CloseIcon size={14} /></RowAction>
          </span>
        )}
      </li>
    )
  }
  return (
    <li className="@container/srow group/row relative" {...dragProps(drag)}>
      <button
        type="button"
        data-nav-row
        data-tab-row={tab.id}
        data-session-id={label?.session?.session_id}
        data-waiting={waiting || undefined}
        data-selected={active || undefined}
        data-sub={sub?.name}
        aria-current={active ? 'true' : undefined}
        aria-haspopup="menu"
        aria-keyshortcuts="Shift+F10"
        onClick={onOpen}
        onDoubleClick={onRename}
        {...menuHandlers(onMenu)}
        className={`app-row flex h-[38px] w-full min-w-0 items-center gap-2 rounded-[7px] text-left ${rowPad(flat)} ${active ? `app-row-selected ${PAD_ALWAYS[n]}` : PAD_ON_HOVER[n]}`}
        title={[label?.file ?? title, tabAgent(label), subTip, repo, label?.branch, project?.name].filter(Boolean).join(' · ') + (stall !== null ? `\n${STALLED_TIP}` : '')}
      >
        {/* No status dot: the word at the right says it (owner, 2026-12-02). A file keeps its icon. */}
        {isFile && <FileIcon size={12} className="text-fg-faint" />}
        <TitleAndBranch title={title} branch={project ? chatModelName : [repo, label?.branch, chatModelName].filter(Boolean).join(' · ') || undefined} className={active ? 'font-semibold text-fg' : 'text-fg'} />
        {project && <ProjectName project={project} />}
        {sub && <span className="sr-only">{`, ${subTip}`}</span>}
        {!isFile && <HotMark sessionId={label?.session?.session_id} />}
        {!isFile && <QueuedMark sessionId={label?.session?.session_id} />}
        {stall !== null ? <StalledWord age={stall} /> : word && <StateWord dot={word} asks={asks} />}
        {/* Every tab's key, the one in front included (owner, 2026-10-14), as the footer's readable chip. */}
        {keyChip && <kbd {...(digit ? { 'data-row-key-digit': '' } : { 'data-row-key-jump': jumpCode })} aria-hidden className={`app-kbd-key shrink-0${heldClass()} ${onClose && !active ? 'group-hover/row:hidden group-focus-within/row:hidden' : ''}`}>{keyChip}</kbd>}
      </button>
      <SubStripe sub={sub} />
      <JumpBadge tabId={tab.id} row />
      {onClose && (
        <span data-row-actions className={`absolute right-1 top-1/2 -translate-y-1/2 items-center gap-0.5 ${active ? 'flex' : ACTIONS_ON_HOVER}`}>
          <RowAction label={`${closeWord(isFile, !!label?.isShell)} ${title}`} title={closeTip} onClick={onClose}><CloseIcon size={14} /></RowAction>
        </span>
      )}
    </li>
  )
}

export interface LiveWithoutTab {
  /** Caprock started them: rows. */
  own: SessionNode[]
  /** Started in another terminal and waiting on you now: rows too. */
  waitingOther: SessionNode[]
  /** Started in another terminal, not waiting: behind one line. */
  other: SessionNode[]
  /** Hidden by hand, whoever started them: last inside "+N more". */
  hidden: SessionNode[]
}

/**
 * The project's live sessions and shells that no tab shows: those Caprock
 * started (`own`, listed as rows), those started in another terminal (rows
 * while they wait on you, `waitingOther`; the rest behind one line,
 * `other`), and those hidden by hand (`hidden`, whatever started them). In
 * the order they started, so a status change never moves a row and a new
 * one lands at the end.
 */
export function liveWithoutTab(node: ProjectNode, hiddenSessions?: HiddenSessions): LiveWithoutTab {
  const all = node.worktrees
    .flatMap((w) => w.sessions)
    .filter((x) => !x.open && (x.session.status !== 'ended' || idleEndedRecently(x.session)))
    .sort((a, b) => (a.session.started_at ?? 0) - (b.session.started_at ?? 0) || a.session.session_id.localeCompare(b.session.session_id))
  const out: LiveWithoutTab = { own: [], waitingOther: [], other: [], hidden: [] }
  for (const x of all) {
    if (rowHidden(x, hiddenSessions)) out.hidden.push(x)
    else if (x.session.owned) out.own.push(x)
    else if (x.waiting) out.waitingOther.push(x)
    else out.other.push(x)
  }
  return out
}

/**
 * A live session or shell with no tab: muted, so it reads as not open (not
 * while it waits on you: then it carries the amber mark); a click opens it.
 * × hides it from the list, ■ stops it when Caprock started it, and a hidden
 * one shown on demand has the open eye that brings it back.
 */
function LiveRow({ item, ownBranch, repo, hidden = false, onOpen, onStop, onHide, onShow, onMenu, onRename, drag, project, flat }: {
  item: SessionNode
  /** Its repository in a project of several (ADR-077). */
  repo?: string
  /** In the flat list: no indent under a project. */
  flat?: boolean
  /** Double-click names it: an agent's session only. */
  onRename?: () => void
  drag?: RowDrag
  project?: { name: string; id: string }
  ownBranch?: string
  /** Hidden by hand and shown on demand last inside "+N more". */
  hidden?: boolean
  onOpen: () => void
  onStop?: () => void
  onHide?: () => void
  onShow?: () => void
  onMenu: (at: MenuAt, from: HTMLElement | null) => void
}) {
  const s = item.session
  const own = branchLabel(ownBranch ?? '')
  const b = branchLabel(s.git_branch ?? '')
  const branch = [repo, b && b !== own ? b : ''].filter(Boolean).join(' · ') || undefined
  const title = item.isShell ? `Shell${s.program ? ` · ${s.program}` : ''}` : item.title
  // A quick chat: its model and start time after the title (lib/quickchat chatRowSuffix).
  const chat = !item.isShell && isQuickChat(s) ? chatRowSuffix(s, title, true) : undefined
  const canStop = !!onStop && s.owned && s.status !== 'ended'
  const n = (onHide || onShow ? 1 : 0) + (canStop ? 1 : 0)
  // Ended by Caprock for sitting idle (lib/idleEnd.ts): one line says so, and a click continues it.
  const idle = idleEndedText(s)
  const stall = useStalledAge(item.isShell ? undefined : s, !!item.asks || item.dot === 'waiting')
  const sub = subColorOf(useSubColorContext(), item.isShell ? 'shell' : s.agent, s.subscription)
  return (
    <li className="@container/srow group/row relative" {...dragProps(drag)}>
      <button
        type="button"
        data-nav-row
        data-live-row={s.session_id}
        data-waiting={item.waiting || undefined}
        data-hidden-row={hidden || undefined}
        data-sub={sub?.name}
        aria-haspopup="menu"
        aria-keyshortcuts="Shift+F10"
        onClick={onOpen}
        onDoubleClick={onRename}
        {...menuHandlers(onMenu)}
        className={`app-row flex h-[38px] w-full min-w-0 items-center gap-2 rounded-[7px] text-left ${rowPad(flat)} ${hidden ? 'opacity-55' : ''} ${PAD_ON_HOVER[n]}`}
        title={`${[title, agentGlyphLabel(s.agent, item.isShell), sub ? `on ${sub.name}` : '', chat?.model, chat?.when ? `started ${chat.when}` : '', branch, project?.name].filter(Boolean).join(' · ')}: ${idle ? `${idle} — click to continue it.` : s.owned ? 'running, no tab. Open it as a tab.' : 'started in another terminal. Open it in a tab, read-only, with Continue here.'}${stall !== null ? `\n${STALLED_TIP}` : ''}`}
      >
        {/* No status dot: the word at the right says it (owner, 2026-12-02). No tab: muted, so it reads as not open; while it waits, as plain as a tab's. */}
        <TitleAndBranch title={title} branch={chat ? chat.model : project ? undefined : branch} when={chat?.when} className={item.waiting ? 'text-fg' : 'text-fg-muted'} />
        {project && <ProjectName project={project} />}
        {sub && <span className="sr-only">{`, on ${sub.name}`}</span>}
        <HotMark sessionId={s.session_id} />
        <QueuedMark sessionId={s.session_id} />
        {idle ? (
          <span data-idle-ended className="min-w-0 max-w-[55%] shrink truncate text-[12px] text-fg-faint">{idleEndedWord(s)}</span>
        ) : stall !== null ? <StalledWord age={stall} /> : shellSays(item.isShell, item.dot) && <StateWord dot={item.dot} asks={item.asks} />}
      </button>
      <SubStripe sub={sub} />
      {n > 0 && (
        <span data-row-actions className={`absolute right-1 top-1/2 -translate-y-1/2 items-center gap-0.5 ${ACTIONS_ON_HOVER}`}>
          {onShow && <RowAction label={`Show ${title} in the list again`} onClick={onShow}><EyeIcon size={14} /></RowAction>}
          {onHide && (
            <RowAction label={`Hide ${title} from the list`} title={`Hide from the list: ${s.owned ? 'it keeps running' : 'nothing is sent to it'}; More… at the end of the list shows it again`} onClick={onHide}>
              <CloseIcon size={14} />
            </RowAction>
          )}
          {canStop && (
            <RowAction label={item.isShell ? stopLabel('shell') : stopLabel('session')} title={`${item.isShell ? stopLabel('shell') : stopLabel('session')} Asks first.`} onClick={onStop!}>
              <StopIcon size={12} />
            </RowAction>
          )}
        </span>
      )}
    </li>
  )
}

/**
 * A row's title and, after it, the branch it runs on — the title wins.
 *
 * Both used to shrink together, and the title was `flex-1` (a basis of zero),
 * so a long branch kept its ten characters while the title went to "Fix…":
 * the row said where the work was and not what it was. Now the title never
 * shrinks while the branch has any width left: it is sized to its text up to
 * the whole row, and the branch takes only what is left over, truncating to
 * nothing first. The title is cut only once the branch is gone. The full
 * text of both is in the row's tooltip.
 */
export function TitleAndBranch({ title, branch, when, className }: { title: string; branch?: string; when?: string; className: string }) {
  return (
    <span className="flex min-w-0 flex-1 items-center overflow-hidden">
      {/* With a start time (a quick chat with no tab), the title gives way to it: the time is what tells two chats apart. */}
      <span data-row-title className={`max-w-full truncate text-[14px] font-medium ${when ? 'min-w-0 shrink' : 'shrink-0'} ${className}`}>{title}</span>
      {when && <span data-row-when className="mono ml-2 shrink-0 text-[11px] text-fg-faint">{when}</span>}
      {branch && <span data-row-branch className="mono ml-2 min-w-0 max-w-[10ch] shrink truncate text-[11px] text-fg-faint">{branch}</span>}
    </span>
  )
}

/** A row's button: 26px, big enough to hit without aiming (owner, 2026-10-11: "big, clear"). */
/** The project row's +: what it does, in plain words (a newcomer did not know
 *  that continuing a project is starting an agent in it, 2026-12-24). */
export function startAgentTip(name: string): string {
  return `Start an agent in ${name}: a new session that works in this project’s folder`
}

function RowAction({ label, title, onClick, popup, children }: { label: string; title?: string; onClick: (el: HTMLButtonElement) => void; popup?: boolean; children: React.ReactNode }) {
  return (
    <button
      type="button"
      title={title ?? label}
      aria-label={label}
      aria-haspopup={popup ? 'menu' : undefined}
      onClick={(e) => { e.stopPropagation(); onClick(e.currentTarget) }}
      className="flex h-[26px] min-w-[26px] items-center justify-center rounded-[6px] px-0.5 text-fg-muted hover:bg-[var(--app-row-hover-strong)] hover:text-fg"
    >
      {children}
    </button>
  )
}

function readIds(store: Storage, key: string): Set<string> {
  try { return new Set(JSON.parse(store.getItem(key) ?? '[]') as string[]) } catch { return new Set() }
}

/** One project's yes/no kept under `key` in `store`: folded by hand, its "+N more" open. */
function useIdFlag(store: () => Storage, key: string, id: string): [boolean, (v: boolean) => void] {
  const [v, setV] = useState(() => { try { return readIds(store(), key).has(id) } catch { return false } })
  const set = (next: boolean) => {
    setV(next)
    try {
      const all = readIds(store(), key)
      if (next) all.add(id); else all.delete(id)
      store().setItem(key, JSON.stringify([...all]))
    } catch { /* private window: for this page only */ }
  }
  return [v, set]
}

/**
 * The projects unfolded by hand, kept per viewer: folded is the default
 * since 2026-11-05 (mockup V1), so the key that kept the ones folded by hand
 * (`caprock-sidebar-folded`) is no longer read.
 */
export const PROJECT_OPEN_KEY = 'caprock.app.project-open'

/** A project folded (the default) or unfolded by hand. */
function useFolded(id: string): [boolean, (v: boolean) => void] {
  const [open, setOpen] = useIdFlag(() => localStorage, PROJECT_OPEN_KEY, id)
  return [!open, (folded) => setOpen(!folded)]
}

/** A row under a project: a tab (with the session it shows, if any), or a live session or shell with no tab. */
export interface LeadItem {
  key: string
  tab?: Tab
  label?: TabLabel
  node?: SessionNode
}

/** A row's place key: the session it shows, tab or not (lib/rowOrder.ts tabRowKey). */
export function leadKey(it: LeadItem): string {
  return it.tab ? tabRowKey(it.tab) : it.key
}

/** When a row's session started; unknown (a file, a tab before the list answers) sorts last. */
function leadStarted(it: LeadItem): number | undefined {
  return it.node?.session.started_at ?? it.label?.session?.started_at
}

/** One stop of ⌥⌘↑ ⌥⌘↓: a tab, or a live session with no tab, opened when reached. */
export interface SessionStop {
  key: string
  tabId?: string
  session?: SessionSummary
}

/**
 * The rows under a project, in their fixed order: every agent session —
 * its tabs (not shells, not files, not an ended session's) and its live
 * sessions with no tab — leaving out what was hidden by hand. A shell with
 * an agent session running in it is that session's row (lib/tablabels.ts
 * `inside`), so the session is listed once, as its tab.
 */
function agentRows(tabs: readonly Tab[], labels: ReadonlyMap<string, TabLabel>, nodes: ReadonlyMap<string, SessionNode>, live: LiveWithoutTab, rowOrder?: readonly string[], hiddenSessions?: HiddenSessions): LeadItem[] {
  const tabRows = tabs.flatMap((t): LeadItem[] => {
    const kind = namingLeaf(t).target.kind
    const l = labels.get(t.id)
    if (kind !== 'session' && kind !== 'observe' && !(kind === 'shell' && l?.inside)) return []
    if ((l?.isShell && !l.inside) || l?.file !== undefined || l?.session?.status === 'ended') return []
    const sid = l?.inside?.session_id ?? l?.session?.session_id
    const n = sid ? nodes.get(sid) : undefined
    if (n && rowHidden(n, hiddenSessions)) return []
    return [{ key: t.id, tab: t, label: l, node: n }]
  })
  const liveRows = [...live.own, ...live.waitingOther, ...live.other].filter((x) => !x.isShell).map((x) => ({ key: x.session.session_id, node: x }))
  return orderRows([...tabRows, ...liveRows], leadKey, leadStarted, rowOrder)
}

/** A project's session rows as the sidebar lists them, with the project on each. */
export function projectRows(node: ProjectNode, tabs: readonly Tab[], labels: ReadonlyMap<string, TabLabel>, rowOrder?: readonly string[], hiddenSessions?: HiddenSessions): SidebarRow[] {
  const nodes = new Map(node.worktrees.flatMap((w) => w.sessions).map((x) => [x.session.session_id, x] as const))
  return agentRows(tabs, labels, nodes, liveWithoutTab(node, hiddenSessions), rowOrder, hiddenSessions)
    .map((it) => ({ ...it, projectId: node.project.id, ownBranch: node.project.branch }))
}

/** The order the flat list keeps by hand, among the per-project ones (lib/rowOrder.ts). */
export const FLAT_ORDER = '*'

/**
 * Every listed project's session rows as one list (the Flat sidebar, "Tabs"
 * on the switch): the rows with a tab in the strip's order — the order the tabs
 * were opened, so ⌘1, ⌘2 … run down the list — then the sessions running
 * with no tab, in the order set by hand in the flat list, then by when each
 * started (owner, 2026-10-14).
 */
export function flatRows(projects: readonly ProjectNode[], tabs: readonly Tab[], labels: ReadonlyMap<string, TabLabel>, rowOrders: Readonly<Record<string, readonly string[]>>, hiddenSessions?: HiddenSessions): SidebarRow[] {
  const all = projects.flatMap((n) => projectRows(n, tabs.filter((t) => t.projectId === n.project.id), labels, undefined, hiddenSessions)
    .map((it) => ({ ...it, projectName: n.project.name })))
  const at = new Map(tabs.map((t, i) => [t.id, i] as const))
  const tabbed = all.filter((r) => r.tab).sort((a, b) => (at.get(a.tab!.id) ?? 0) - (at.get(b.tab!.id) ?? 0))
  return [...tabbed, ...orderRows(all.filter((r) => !r.tab), leadKey, leadStarted, rowOrders[FLAT_ORDER])]
}

/**
 * The rows ⌥⌘↑ ⌥⌘↓ walk under a project: the rows the sidebar lists, in
 * the same order (a session with no tab opens in one when reached).
 */
export function sessionStops(node: ProjectNode | undefined, tabs: readonly Tab[], labels: ReadonlyMap<string, TabLabel>, rowOrder?: readonly string[], hiddenSessions?: HiddenSessions): SessionStop[] {
  const nodes = new Map((node?.worktrees ?? []).flatMap((w) => w.sessions).map((x) => [x.session.session_id, x] as const))
  const live: LiveWithoutTab = node ? liveWithoutTab(node, hiddenSessions) : { own: [], waitingOther: [], other: [], hidden: [] }
  return agentRows(tabs, labels, nodes, live, rowOrder, hiddenSessions).map((it) => (it.tab ? { key: leadKey(it), tabId: it.tab.id } : { key: it.key, session: it.node!.session }))
}

function Chevron({ open }: { open: boolean }) {
  return (
    <svg width="11" height="11" viewBox="0 0 10 10" aria-hidden className={`transition-transform duration-100 motion-reduce:transition-none ${open ? 'rotate-90' : ''}`}>
      <path d="M3.5 2 7 5 3.5 8" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
