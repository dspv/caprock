/**
 * The app workspace (WP-04, WP-06): sidebar, terminal tabs, inspector and
 * status strip — what the desktop app opens on (.ai/21-app.md § What the
 * user sees). Served at `#/app` or `?app=1`, and inside the Tauri shell.
 *
 * One tab strip holds every open tab of every project, and the dashboard's
 * screens open in a Dashboard tab pinned at its left, at their usual hash
 * routes; the terminals stay mounted behind them, so switching back is one
 * click, never repaints from nothing and never drops a socket that was in use.
 */
import { Activity, lazy, Suspense, useCallback, useEffect, useLayoutEffect, useMemo, useReducer, useRef, useState } from 'react'
import { api, ApiError, errText, isPairedDevice, type PendingTab, type SessionSummary, type SpawnRequest } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { talksApi } from '@/lib/talks'
import { APP_ROUTE, isMacPlatform, isTauri, isWorkspaceHash } from '@/lib/appmode'
import { stepUiScale } from '@/lib/uiscale'
import { installExternalLinks } from '@/lib/externalLinks'
import { installKeyReveal } from '@/lib/keyreveal'
import { pageTitle } from '@/lib/pagetitle'
import { TabPageBar } from '@/components/WhereAmI'
import { SETTINGS_FIND_EVENT } from '@/lib/settingsSearch'
import { DASHBOARD_KEY, FILES_KEY, FIND_EVENT, INPUT_HIGHLIGHT_KEY, PIPELINE_KEY, REOPEN_TAB_KEY, THEME_KEY, THEME_MENU_EVENT, WORK_KEY, JARVIS_KEY, JUMP_KEY, isArrowCommand, keyChipMode, keys, matchAppShortcut, tabDigit, type AppCommand } from '@/lib/appkeys'
import { assignJumpCodes, jumpMode, jumpStep, loadJumpCodes, narrowJump, publishJumpCodes, saveJumpCodes, startJump, stopJump, useJumpOn } from '@/lib/tabjump'
import { loadRowOrders, ROW_ORDER_EVENT, tabRowKey } from '@/lib/rowOrder'
import { href, parseHash, type SettingsSection } from '@/lib/router'
import { goHomeTop, isHomeHash } from '@/lib/screenPlace'
import { NotSupportedError, projectsApi, type Project } from '@/lib/projects'
import { useTemplateJob } from '@/lib/useTemplateJob'
import { TemplateProjectSheet } from '@/components/TemplateProjectSheet'
import { buildSidebar, dotOf, groupProjects, OTHER_FOLDERS_ID, sessionTitle, type InboxItem, type ProjectNode, type WorktreeNode } from '@/lib/sidebar'
import {
  activeTab,
  findTabBySession,
  focusedLeaf,
  isPageTab,
  isRemoteTab,
  OUTSIDE_PROJECTS,
  remoteKey,
  remoteTarget,
  leaves,
  namingLeaf,
  loadWorkspace,
  numberedTabs,
  saveWorkspace,
  stepStrip,
  stripStops,
  tabsOf,
  workspaceReducer,
  type PaneLeaf,
  type StripStop,
  type Tab,
  type TabTarget,
} from '@/lib/tabs'
import { agentInShell, tabLabels, type RemoteLabels } from '@/lib/tablabels'
import { useMachines, useMachineSessions } from '@/lib/machines'
import type { MachineTabAsk } from '@/lib/machinepage'
import { RemoteSessionPane } from '@/components/RemoteSessionPane'
import { onShellNamed } from '@/lib/sessionNames'
import { idleEnded } from '@/lib/idleEnd'
import { useReportTabs } from '@/lib/reportTabs'
import { usePendingTabOpens } from '@/lib/pendingTabs'
import { clearMoves, clearedParts } from '@/lib/clearChain'
import { endedClosedToast, endedUnexpectedly, unusedEndedShells, type EndedAgent } from '@/lib/endedAgent'
import { endedElsewhereToast, endedTabAction, endedTabSessions } from '@/lib/endedTabs'
import { closedEntries, forgetClosed, loadRecentlyClosed, markEnding, recordClosed, reopenPlan, shownClosed, useRecentlyEnded, type ClosedTab } from '@/lib/recentlyClosed'
import { AGENT_SAVED_TOAST, isShellLeaf, liveShells, planAgentClose, planChatClose, planClose, planProjectClose, planTabsChatClose, shellNames, type AgentClosePlan, type ChatClosePlan, type ClosePlan, type ClosingShell, type ProjectShellsOutcome } from '@/lib/closeShell'
import { baseName, fileKey } from '@/lib/files'
import { useWorkspaceData } from '@/lib/useWorkspaceData'
import { useShellTray } from '@/lib/tray'
import { CLOSE_TAB_EVENT, OPEN_SESSION_EVENT } from '@/lib/shell'
import { mailWindowURL, openCaprockMail, openMailBrowserWindow } from '@/lib/mailwindow'
import { useOsNotifications } from '@/lib/notify'
import { useTheme } from '@/lib/theme'
import { useDaemonVersion } from '@/lib/useDaemonVersion'
import { HIDDEN_PROJECTS_EVENT, hideSessionRow, loadHiddenProjects, loadHiddenSessions, Sidebar } from '@/components/Sidebar'
import { TabStrip, TerminalStack } from '@/components/TerminalTabs'
import { Inspector } from '@/components/Inspector'
import { KeptViews } from '@/components/KeptViews'
import { warmSession } from '@/lib/sessionWarm'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { FeedbackDialog } from '@/components/Feedback'
import { BugReportSheet } from '@/components/BugReportSheet'
import { currentScreen } from '@/lib/feedback'
import { StatusStrip } from '@/components/StatusStrip'
import { openCaprockDoctor } from '@/components/FootprintPanel'
import { StarStrip } from '@/components/StarStrip'
import { ReadyServerStrip } from '@/components/ReadyServerOffer'
import { BrainCloudStrip } from '@/components/BrainCloudOffer'
import { OfferStrip } from '@/components/OfferStrip'
import { OtherAppsStrip } from '@/components/OtherApps'
import { FirstRunWelcome } from '@/components/FirstRun'
import { FirstAgentHome, StartHereChecklist, useStartHere, useStartHereMark } from '@/components/StartHere'
import { BrainCaptureHost } from '@/components/BrainCapture'
import { BrainGlyph } from '@/components/BrainDrop'
import { moduleAt } from '@/lib/modules'
import { openBrainCapture } from '@/lib/brain'
import { SetupStrip } from '@/components/SetupStrip'
import { ShareMoment } from '@/components/Nudges'
import { SHARE_EVENT, ShareDialog } from '@/components/Share'
import { usePromptSync } from '@/lib/nudges'
import { AppUpdateToast } from '@/components/AppUpdateToast'
import { ContinuedToast } from '@/components/ContinuedToast'
import { SentToast, type SentNote } from '@/components/SentToast'
import { StartExitToast } from '@/components/StartExitToast'
import { announceContinued, arrivedByMove, movedAway, onContinued } from '@/lib/continueOn'
import { live } from '@/lib/live'
import { ComputerAsks } from '@/components/ComputerAsks'
import { HandOverAsks } from '@/components/HandOverAsks'
import { LiveShareHost } from '@/components/LiveShare'
import { MoveHost } from '@/components/MoveSheet'
import type { MoveResult } from '@/lib/moveSession'
import { AppUpdateAsk } from '@/components/AppUpdateAsk'
import { AppAutoUpdate } from '@/components/AppAutoUpdate'
import { checkByHand } from '@/lib/checkbanner'
import { PermissionPrompt } from '@/components/PermissionPrompt'
import { ChatView } from '@/components/ChatView'
import { ChangesView } from '@/components/ChangesView'
import { AttemptsCompare } from '@/components/AttemptsCompare'
import { FileView } from '@/components/FileView'
import { FilesCommander, type FilesRoot } from '@/components/FilesCommander'
import { BrowserView } from '@/components/BrowserView'
import { browserAct, browserAvailable, browserOn, looksLikeAddress, newPageKey, OPEN_BROWSER_EVENT, pageId, pageTitle as browserTitle, pageUrl, useBrowserPrefs, type OpenBrowserDetail } from '@/lib/browsertab'
import { openLink } from '@/lib/termlinks'
import { PHONE_PREVIEW_EVENT, type PhonePreviewDetail } from '@/lib/devservers'
import { pageKeysOf, startPhonePreview } from '@/lib/phonemode'
import { PhonePreviewPalette } from '@/components/PhonePreviewPalette'
import { attachable, detachedSession, ObservePane } from '@/components/ObservePane'
import { PipelineHostContext, type PipelineHost } from '@/lib/pipelineHost'
import { ScreenShown } from '@/lib/refresh'
import { FilePicker } from '@/components/FilePicker'
import { machineToOpen, NewAgentSheet, readMachine, writeMachine } from '@/components/NewAgentSheet'
import { far, remoteStartError } from '@/components/RemoteAgentSheet'
import { watchStart } from '@/lib/startwatch'
import type { HandoffTarget } from '@/components/AgentHandoff'
import { liveOwnedSession } from '@/lib/handoff'
import { locateFile, OPEN_PATH_EVENT, type FileRoot, type OpenPathDetail } from '@/lib/mdreader'
import { OPEN_SHELL_BESIDE_EVENT } from '@/lib/termupdate'
import type { SendTarget } from '@/components/FileTools'
import { CloseSettingsContext } from '@/lib/settingsClose'
import { SetupShellContext, ShowShellContext } from '@/lib/setupShell'
import { AppActionsContext, type AppActions } from '@/lib/setup'
import { isBypassConsentError } from '@/components/BypassConsent'
import { availableChoice, QuickChatSheet, quickChatRequest, quickChoiceLabel, rememberQuickChoice, rememberedQuickChoice, type QuickChoice } from '@/components/QuickChat'
import { dismissHint, hintDismissed, isQuickChat, quickChatHint, rememberStartedChat, startedChat } from '@/lib/quickchat'
import { isChat } from '@/lib/chats'
import { rememberedViews, rememberView, viewOf, type SessionView } from '@/lib/sessionView'
import { heldAtPrompt } from '@/lib/needs'
import { ChatEnded, ChatHint, type ChatPane } from '@/components/QuickChatPane'
import { agentLabel, agentsHere, knownCatalogEntry, recordsPrompts, useSpawnableAgents, type SpawnAgent } from '@/components/AgentPicker'
import { rememberFirstMessage } from '@/lib/firstMessage'
import { WorkHere } from '@/components/WorkHere'
import { AddProjectSheet } from '@/components/AddProjectSheet'
import { CommandPalette, type PaletteItem } from '@/components/CommandPalette'
import { BranchIcon, ChatIcon, DashboardIcon, DeckIcon, GlobeIcon, ExternalIcon, FileIcon, FolderIcon, FolderPlusIcon, InspectorIcon, PhoneIcon, PlusIcon, SearchIcon, SettingsIcon, SparkIcon, TerminalIcon } from '@/components/AppIcons'
import type { PaneStatus } from '@/components/TerminalPane'
import { EditorMenu, type EditorMenuAt } from '@/components/EditorMenu'
import { joinPath, preferredName, useEditors } from '@/lib/editors'
import { applyTerminalChrome, getTerminalPrefs, subscribeTerminalPrefs, toggleInputHighlight } from '@/lib/termprefs'
import { warmTerminal } from '@/lib/termwarm'
import { StatusDot, fmtCostShort, leadKey, projectRows, type SidebarRow } from '@/components/ProjectRow'
import { fmtAgo } from '@/lib/format'
import { RecentInProject } from '@/components/RecentInProject'
import { ProjectRepos } from '@/components/ProjectRepos'
import { ProjectWizard } from '@/components/ProjectWizard'
import { ProjectInstructions } from '@/components/ProjectInstructions'
import { ProjectTeam } from '@/components/ProjectTeam'
import { isMultiRepo } from '@/lib/multirepo'
import { CloseAgentChoice, CloseChatConfirm, CloseShellConfirm } from '@/components/CloseShellConfirm'
import { ShortcutsSheet } from '@/components/ShortcutsSheet'
import { KeysHint, keysHintDue } from '@/components/KeysHint'
import { loadAgentClose, loadAlwaysAsk } from '@/lib/agentClose'
import { useSidebarMode } from '@/lib/sidebarMode'
import { CopiesSheet } from '@/components/CopiesSheet'
import { AddRepoSheet } from '@/components/AddRepoSheet'
import { CleanupLine } from '@/components/CleanupLine'
import { worktreeSlug } from '@/lib/slug'
import { openPhoneSettings, openSettings, openSettingsSection } from '@/components/Pairing'
import { reloadSaved, savedFor, sendPrompt, useSavedPrompts, type SavedPrompt } from '@/lib/saved'
import { SAVED_SECTION_ID } from '@/components/SavedPromptsSetting'

export { worktreeSlug }

const Dashboard = lazy(() => import('@/App').then((m) => ({ default: m.Dashboard })))
const PipelineScreen = lazy(() => import('@/screens/Pipeline').then((m) => ({ default: m.PipelineScreen })))
const PairScreen = lazy(() => import('@/screens/Pair').then((m) => ({ default: m.PairScreen })))

const UI_KEY = 'caprock.app.ui'

/**
 * planChatClose's two tests, for any close: a session is a quick chat Caprock
 * started whose agent has not exited in this window (its folder, or this
 * window started it); one this window started a moment ago, before the
 * session list has it, counts too.
 */
function chatTests(endedChats: ReadonlySet<string>): [(s: SessionSummary) => boolean, (id: string) => boolean] {
  return [
    (s) => !endedChats.has(s.session_id) && (isQuickChat(s) || !!startedChat(s.session_id)),
    (id) => !endedChats.has(id) && !!startedChat(id),
  ]
}

/** A route that is a pinned system tab of its own (the Pipeline, once pinned), not a dashboard screen. */
function isSystemTabHash(h: string, pipelinePinned: boolean): boolean {
  return pipelinePinned && parseHash(h).name === 'pipeline'
}

interface UiPrefs {
  sidebar: boolean
  inspector: boolean
}

/** What is kept: `cockpit` is the inspector's open state since it became the
 *  agent cockpit, open by default. The older `inspector` flag (closed by
 *  default, so stored false by nearly everyone) is no longer read. */
interface StoredPrefs { sidebar?: boolean; cockpit?: boolean }

export function loadPrefs(): UiPrefs {
  try {
    const v = JSON.parse(localStorage.getItem(UI_KEY) ?? '{}') as StoredPrefs
    return { sidebar: v.sidebar !== false, inspector: v.cockpit !== false }
  } catch {
    return { sidebar: true, inspector: true }
  }
}

/** The worktree whose Changes view covers the terminals. */
interface ChangesTarget {
  projectId: string
  /** git's name for a linked worktree; '' for the main checkout. */
  worktree: string
  title: string
  /** Its latest agent session, for "Use the agent's summary". */
  sessionId?: string
}

/** The Changes target for a worktree of a project in the sidebar: the main checkout when none is named. */
export function changesTargetOf(node: ProjectNode, w?: WorktreeNode): ChangesTarget {
  const wt = w ?? node.worktrees.find((x) => x.isMain)
  const latest = wt?.sessions.find((x) => !x.isShell)
  const branch = wt?.branch || node.project.branch || ''
  return {
    projectId: node.project.id,
    worktree: wt && !wt.isMain ? wt.key : '',
    title: branch ? `${node.project.name} · ${branch}` : node.project.name,
    sessionId: latest?.session.session_id,
  }
}

type SheetState =
  | {
      kind: 'agent'; projectId?: string; cwd?: string; prompt?: string; worktree?: string
      /** Open on another computer (ADR-099: *Start an agent there*). */
      machine?: string
      /** Open on the computer the last agent started on (NewAgentSheet's lastMachine). */
      lastMachine?: boolean
      /** Start in `cwd` itself (This folder for the main checkout), not the remembered choice. */
      here?: boolean
      /** Open on the From GitHub picker: an open issue or pull request to start from. */
      fromGitHub?: boolean
      /** Runs once the agent has started: a handed-off prompt was delivered. */
      onStarted?: () => void
    }
  /** Add project; `mode: 'clone'` from the wizard's *Clone, or start an empty folder…*. */
  | { kind: 'project'; mode?: 'clone' }
  /** New project, tap-tap-tap (components/ProjectWizard.tsx); `prompt` is a first message typed in New agent before it, handed back. */
  | { kind: 'new-project'; prompt?: string }
  /** New project from a template (components/TemplateProjectSheet.tsx, ADR-065); the job it starts lives on in `tplJob`. */
  | { kind: 'template' }
  | { kind: 'palette' }
  /** ⌘K *Report a bug…*: the report to Caprock support (components/BugReportSheet.tsx, ADR-073). */
  | { kind: 'bug' }
  | { kind: 'keys' }
  /** ⌘K "Share my numbers": the share sheet. */
  | { kind: 'share' }
  /** Quick chat's vendor and model chooser (components/QuickChat.tsx); `consent`
   *  when a start was refused for Bypass's one-time consent on this computer. */
  | { kind: 'quick-chat'; consent?: boolean; machine?: string }
  /** *Run saved…*: the palette narrowed to the saved prompts and commands (ADR-051). */
  | { kind: 'saved' }
  /** ⌘K → Preview on phone…: the local servers seen, or (`url`) an address to type. */
  | { kind: 'preview'; mode: 'list' | 'url' }
  /** The palette's "Open file…": the files of one worktree. */
  | { kind: 'files'; projectId: string; worktree: string; title: string }
  /** *Clean up copies…*: a project's worktrees, their state and size (components/CopiesSheet). */
  | { kind: 'copies'; projectId: string; name: string; preselect?: string[] }
  /** *Add a repository…*: more repositories in one project (components/AddRepoSheet, ADR-077). */
  | { kind: 'add-repo'; projectId: string }
  | null


/** The dashboard's screens, reachable from the palette by name: [route, label, what is on it]. */
const SCREENS: [string, string, string][] = [
  ['home', 'Home', 'every session on the machine, live'],
  ['jarvis', 'Jarvis', 'every agent, what needs you, one command line'],
  ['work', 'Open Work', 'every piece of work on its way to a release'],
  ['cost', 'Cost', 'spend by day, project and model'],
  ['history', 'Lifetime', 'every session, every day, in totals'],
  ['week', 'Week', 'one week, as a card'],
  ['notes', 'Memory', 'what the agents said, searchable'],
  ['brain', '2nd Brain', 'what your sessions decided and found, as a graph'],
  ['tasks', 'Tasks', 'the board'],
  ['queue', 'Queue', 'what each agent is doing, what waits, roughly when it is done'],
]

/** The next session waiting on you after the one in front, wrapping; the first when the one in front is not waiting. Stale ones are skipped. */
export function nextWaiting(all: InboxItem[], currentSessionId?: string): InboxItem | undefined {
  const inbox = all.filter((i) => !i.stale)
  if (inbox.length === 0) return undefined
  const at = inbox.findIndex((i) => i.session.session_id === currentSessionId)
  return inbox[(at + 1) % inbox.length]
}

/**
 * The location hash, and a way to move it that the next render already sees.
 * `hashchange` arrives after React has rendered the click that changed the
 * hash; closing the front Dashboard tab rendered once more on the old hash,
 * and that render opened the tab again (the strip kept a "Settings" tab after
 * its × was clicked).
 */
function useHash(): [string, (h: string) => void] {
  const [hash, setHash] = useState(() => location.hash)
  useEffect(() => {
    const on = () => setHash(location.hash)
    window.addEventListener('hashchange', on)
    return () => window.removeEventListener('hashchange', on)
  }, [])
  const go = useCallback((h: string) => {
    location.hash = h
    setHash(location.hash)
  }, [])
  return [hash, go]
}

/** Asks, as the dashboard does, whether this browser may see anything at all. */
export default function AppRoot() {
  const [access, setAccess] = useState<'checking' | 'ok' | 'needs-pairing'>('checking')
  useEffect(() => {
    let alive = true
    api.status()
      .then(() => alive && setAccess('ok'))
      .catch((e: unknown) => alive && setAccess(e instanceof ApiError && e.status === 401 ? 'needs-pairing' : 'ok'))
    return () => { alive = false }
  }, [])
  // The first tab of a launch opens on a warm terminal (lib/termwarm.ts).
  useEffect(() => warmTerminal(), [])
  // Links meant for the browser open there, never in the webview.
  useEffect(() => installExternalLinks(), [])
  // Off macOS the key chips are drawn on demand; holding Ctrl shows them all.
  useEffect(() => (keyChipMode() === 'on-demand' ? installKeyReveal() : undefined), [])
  useEffect(() => {
    const root = document.documentElement
    root.setAttribute('data-app', '')
    if (isTauri()) root.setAttribute('data-tauri', '')
    // Only the macOS window is transparent with a material behind the page
    // (app/src-tauri/src/shell.rs); elsewhere a transparent page shows the
    // webview's own white through the translucent sidebar.
    if (isTauri() && isMacPlatform()) root.setAttribute('data-vibrancy', '')
    return () => {
      root.removeAttribute('data-app')
      root.removeAttribute('data-tauri')
      root.removeAttribute('data-vibrancy')
    }
  }, [])
  if (access === 'checking') return null
  if (access === 'needs-pairing') return <Suspense fallback={null}><PairScreen /></Suspense>
  return <AppShell />
}

export function AppShell() {
  const isMac = isMacPlatform()
  const [hash, goHash] = useHash()
  const workspaceShown = isWorkspaceHash(hash)
  // #/mail: Caprock Mail, an app of its own (ADR-057, amended 2026-12-10);
  // it opens outside this window, never as a tab (below).
  const mailShown = !workspaceShown && parseHash(hash).name === 'mail'
  // The Pipeline is a page of the Dashboard tab, as Cost and Week are (owner,
  // 2026-12-10, after a first-time user's review, reversing 2026-10-15's tab
  // of its own every visit pinned). Only after *Pin as tab* does #/pipeline
  // bring a Pipeline tab of its own to the front (`pipelineShown`).
  const pipelineOnScreen = !workspaceShown && parseHash(hash).name === 'pipeline'
  // A session on another computer opens in a tab of its own, as one of this
  // machine's does (issue #1085): #/m/<id>/session/<sid>, from any link —
  // its sidebar row, Home's panel, its computer's page, New agent there —
  // becomes that tab, never a frame in the Dashboard tab.
  const hashRoute = parseHash(hash)
  const remoteRoute = !workspaceShown && hashRoute.name === 'machine' && hashRoute.session ? hashRoute : undefined
  const data = useWorkspaceData()
  const [ws, dispatch] = useReducer(workspaceReducer, undefined, loadWorkspace)
  const pipelineShown = pipelineOnScreen && !!ws.pipelinePinned
  const pipelinePinnedRef = useRef(false)
  pipelinePinnedRef.current = !!ws.pipelinePinned
  const dashboardShown = !workspaceShown && !mailShown && !pipelineShown && !remoteRoute
  // A shell's tab named in place (the strip, the sidebar): kept in the workspace.
  useEffect(() => onShellNamed((sessionId, name) => dispatch({ type: 'name-shell', sessionId, name })), [])
  const [prefs, setPrefs] = useState<UiPrefs>(loadPrefs)
  const [sheet, setSheet] = useState<SheetState>(null)
  // File → Share Your Figures… in the desktop app's menu (app/src-tauri
  // main.rs, SHARE_JS) opens the share sheet over whatever tab is in front.
  useEffect(() => {
    const on = () => setSheet({ kind: 'share' })
    window.addEventListener(SHARE_EVENT, on)
    return () => window.removeEventListener(SHARE_EVENT, on)
  }, [])
  // Offer answers live on the daemon so the app and a browser tab agree.
  usePromptSync()
  // A newcomer's first open is noted once; who sees Start here (components/StartHere.tsx).
  useStartHereMark()
  const startHere = useStartHere()
  const [toast, setToast] = useState('')
  // Where a fix went, with Show (components/SentToast): one toast at a time,
  // so the plain one gives way to it.
  const [sentNote, setSentNote] = useState<SentNote | null>(null)
  const onSent = useCallback((text: string, sessionId?: string) => { setToast(''); setSentNote({ text, sessionId, at: Date.now() }) }, [])
  const closeSent = useCallback(() => setSentNote(null), [])
  // Send feedback opened by its key (⇧⌘F): the screen it was asked from, or null.
  const [feedbackAt, setFeedbackAt] = useState<string | null>(null)
  /** A close that waits on the question about a busy shell. */
  const [closing, setClosing] = useState<
    | { kind: 'tab'; tabId: string; paneId?: string; plan: ClosePlan; chats: readonly string[] }
    | { kind: 'chat'; tabId: string; paneId?: string; chat: ChatClosePlan }
    | { kind: 'agent'; tabId: string; paneId?: string; chats: readonly string[]; agents: AgentClosePlan; title: string; idle?: boolean }
    | { kind: 'agent-busy'; tabId: string; paneId?: string; chats: readonly string[]; agents: AgentClosePlan }
    | { kind: 'project'; name: string; plan: ClosePlan; resolve: (o: ProjectShellsOutcome) => void }
    | { kind: 'chats'; busy: readonly string[] }
    | null
  >(null)
  const [paneStatus, setPaneStatus] = useState<Record<string, PaneStatus>>({})
  // Quick chats whose agent exited in this window: their tab shows that, in place.
  const [endedChats, setEndedChats] = useState<ReadonlySet<string>>(() => new Set())
  // How each agent tab is shown, where it was switched (lib/sessionView):
  // the chat over the terminal, which stays mounted behind it, or the
  // terminal. Remembered per session in this window's storage.
  const [views, setViews] = useState<Readonly<Record<string, SessionView>>>(rememberedViews)
  const [changesView, setChangesView] = useState<ChangesTarget | null>(null)
  // Compare attempts (ADR-052): over the terminals, as the Changes view is.
  const [compare, setCompare] = useState<{ group: string; title: string } | null>(null)
  const version = useDaemonVersion()
  const [, toggleTheme] = useTheme()
  const editors = useEditors()
  const [folderMenu, setFolderMenu] = useState<EditorMenuAt | null>(null)

  useEffect(() => { saveWorkspace(ws) }, [ws])
  // The slab around the terminals follows their palette (Settings → Look & input → Terminal).
  useEffect(() => {
    applyTerminalChrome(getTerminalPrefs())
    return subscribeTerminalPrefs((p) => applyTerminalChrome(p))
  }, [])
  // The sidebar and tab strip lay out around the macOS traffic lights and
  // carry their own drag regions, so the shell's padding and strip go
  // (app/README.md § Title bar).
  useEffect(() => {
    const root = document.documentElement
    root.setAttribute('data-caprock-chrome', '')
    return () => root.removeAttribute('data-caprock-chrome')
  }, [])
  useEffect(() => {
    const stored: StoredPrefs = { sidebar: prefs.sidebar, cockpit: prefs.inspector }
    try { localStorage.setItem(UI_KEY, JSON.stringify(stored)) } catch { /* not kept */ }
  }, [prefs])
  useEffect(() => {
    if (!toast) return
    const id = window.setTimeout(() => setToast(''), 6000)
    return () => window.clearTimeout(id)
  }, [toast])

  const openSessions = useMemo(() => new Set(ws.tabs.flatMap((t) => leaves(t.root).map((l) => l.target.sessionId))), [ws.tabs])
  // A kept view (components/KeptViews) goes with the last tab showing its session.
  const keepView = useCallback((id: string) => openSessions.has(id), [openSessions])
  // The daemon is told which sessions have a tab here: none of them is ever
  // ended for sitting idle (lib/reportTabs.ts).
  const tabbedIds = useMemo(() => [...openSessions].filter((id): id is string => typeof id === 'string' && id !== ''), [openSessions])
  useReportTabs(tabbedIds)
  // The sidebar's per-project sparkline: one small query a minute, resting
  // while the window is hidden.
  const activity = useApi(() => api.activity(), [], { live: false, intervalMs: 60_000, keepUnchanged: true })
  // An agent session running in a shell tab (`claude --resume <id>` typed
  // there) is open in that tab: the sidebar lists it once, as the tab
  // (lib/tablabels.ts `inside`), not again as a session with no tab.
  const inShells = useMemo(() => {
    const ids = new Set<string>()
    for (const s of data.sessions) if (s.kind === 'shell' && s.agent_session_id && openSessions.has(s.session_id)) ids.add(s.agent_session_id)
    return ids
  }, [data.sessions, openSessions])
  const sidebarOpen = useMemo(() => (inShells.size === 0 ? openSessions : new Set([...openSessions, ...inShells])), [openSessions, inShells])
  const model = useMemo(
    () => buildSidebar({ projects: data.projects, sessions: data.sessions, permissions: data.permissions, costs: data.costs, openSessions: sidebarOpen, activity: activity.data?.sessions }),
    [data.projects, data.sessions, data.permissions, data.costs, sidebarOpen, activity.data],
  )
  const sessionsById = useMemo(() => new Map(data.sessions.map((s) => [s.session_id, s])), [data.sessions])
  // A tab under the pointer or the keyboard: what its inspector draws first
  // is read ahead, so a click shows it on the first frame (lib/sessionWarm).
  const onWarmTab = useCallback((tabId: string) => {
    const t = ws.tabs.find((x) => x.id === tabId)
    const target = t && focusedLeaf(t).target
    if (!target || (target.kind !== 'session' && target.kind !== 'shell')) return
    const s = sessionsById.get(target.sessionId)
    if (!s || s.status === 'ended') return
    warmSession(target.sessionId, s.kind !== 'shell')
  }, [ws.tabs, sessionsById])
  // From the model, so Other folders resolves like a project.
  const projectsById = useMemo(() => new Map(model.projects.map((n) => [n.project.id, n.project])), [model.projects])

  const activeProjectId = ws.activeProject && (projectsById.has(ws.activeProject) || ws.tabs.some((t) => t.projectId === ws.activeProject))
    ? ws.activeProject
    : model.projects[0]?.project.id ?? ''
  const shownWs = activeProjectId === ws.activeProject ? ws : { ...ws, activeProject: activeProjectId }
  // The strip shows every open tab of every project — a tab never leaves it
  // because another project was picked — and the sidebar lists the current
  // project's under the same names (lib/tablabels.ts).
  const tabs = ws.tabs
  // The other computers and their running sessions: the sidebar's one
  // shared read (lib/machines.ts), so their tabs are named and marked as
  // one of this machine's are, at no request of their own.
  const machineList = useMachines().data
  const machineReads = useMachineSessions(machineList)
  const remoteLabels = useMemo<RemoteLabels>(() => {
    const names = new Map((machineList ?? []).map((m) => [m.id, m.name] as const))
    const sessions = new Map<string, SessionSummary>()
    for (const [id, r] of machineReads) for (const x of r.sessions) sessions.set(remoteKey(id, x.session_id), x)
    return { names, sessions }
  }, [machineList, machineReads])
  const labels = useMemo(
    () => tabLabels(ws.tabs, sessionsById, data.permissions, (id) => projectsById.get(id)?.branch, remoteLabels),
    [ws.tabs, sessionsById, data.permissions, projectsById, remoteLabels],
  )
  const current = activeTab(shownWs)
  const focused = current ? focusedLeaf(current).target : undefined
  const focusedSession = focused ? sessionsById.get(focused.sessionId) : undefined
  const inspectedId = focused?.sessionId
  const inspectedSession = focusedSession
  // An agent session typed into the shell in front (`claude --resume <id>`):
  // the inspector shows its cockpit, as on an agent's tab (owner, 2026-11-20).
  const inspectedInside = agentInShell(focusedSession, sessionsById)
  const inspectedAgent = inspectedInside ?? (inspectedSession?.kind !== 'shell' ? inspectedSession : undefined)
  // An agent's session is in front: what the chat applies to.
  const frontIsAgent = !!focused && focused.kind === 'session' && focusedSession?.kind !== 'shell'
  const activeProject = projectsById.get(activeProjectId)
  // A newcomer's one box leads until they open a project themselves: the
  // first project found in their past Claude Code sessions, which the app
  // falls back to, does not hide it (components/StartHere.tsx). With no
  // project at all it stays the empty workspace after their first chat too:
  // a restart ends the chat and its tab, and "Add a project to begin" was
  // then all there was to someone who had only chatted (2026-12-27).
  const newcomerBox = (startHere.home && !ws.activeProject) || (startHere.newcomer && !model.projects.some((n) => n.project.id !== OTHER_FOLDERS_ID))
  const shownRoute = parseHash(hash)
  // OS notifications in the Tauri shell (WP-09), quiet for the session in front.
  useOsNotifications(workspaceShown ? focused?.sessionId : shownRoute.name === 'session' ? shownRoute.id : undefined)

  // Keep tab titles current, so a restored tab is named before the list answers.
  useEffect(() => {
    for (const t of ws.tabs) {
      const key = focusedLeaf(t).target.sessionId
      const s = sessionsById.get(key)
      if (s && sessionTitle(s) !== t.title) dispatch({ type: 'retitle', sessionId: s.session_id, title: sessionTitle(s) })
      const r = remoteLabels.sessions.get(key)
      if (r && sessionTitle(r) !== t.title) dispatch({ type: 'retitle', sessionId: key, title: sessionTitle(r) })
    }
  }, [sessionsById, remoteLabels, ws.tabs])

  // A /clear carries the conversation on under a new session id in the same
  // process: the tab follows it, terminal and all (lib/clearChain.ts). A fork
  // runs in a process of its own and never takes the tab.
  useEffect(() => {
    for (const m of clearMoves(ws.tabs, sessionsById)) {
      const s = sessionsById.get(m.target.sessionId)
      dispatch({ type: 'replace-session', sessionId: m.from, target: m.target, title: s ? sessionTitle(s) : '' })
    }
  }, [sessionsById, ws.tabs])
  // Above the chat: what the /clears before it wiped from the model's context.
  const clearedBefore = useMemo(
    () => (focused && (focused.kind === 'session' || focused.kind === 'observe') ? clearedParts(focused.sessionId, sessionsById) : []),
    [focused, sessionsById],
  )

  const showWorkspace = useCallback(() => {
    if (!isWorkspaceHash(location.hash)) location.hash = APP_ROUTE
  }, [])

  // The Dashboard tab: in the strip from the moment a dashboard screen is
  // shown until it is closed, and it brings back the screen last shown in it.
  const lastDashboard = useRef<string>('#/')
  if (dashboardShown) lastDashboard.current = hash
  useEffect(() => {
    if (dashboardShown && !ws.dashboard) dispatch({ type: 'dashboard', open: true })
  }, [dashboardShown, ws.dashboard])
  const dashboardRoute = parseHash(dashboardShown ? hash : lastDashboard.current ?? '#/')
  // The Pipeline, pinned or not, opens on the repository and pull request
  // last shown in it.
  const lastPipeline = useRef('#/pipeline')
  if (pipelineOnScreen) lastPipeline.current = hash
  // How each pinned tab comes to the front: a click on it in the strip, and ⌥⌘← ⌥⌘→.
  const activateDashboardTab = useCallback(() => { if (!dashboardShown) goHash(lastDashboard.current || '#/') }, [dashboardShown, goHash])
  const activatePipelineTab = useCallback(() => { if (!pipelineShown) goHash(lastPipeline.current || '#/pipeline') }, [pipelineShown, goHash])
  const closeDashboard = useCallback(() => {
    dispatch({ type: 'dashboard', open: false })
    lastDashboard.current = '#/'
    // In the same render as the dispatch: on the old hash the tab reopened.
    if (!isWorkspaceHash(location.hash) && !isSystemTabHash(location.hash, pipelinePinnedRef.current)) goHash(APP_ROUTE)
  }, [goHash])
  // Caprock Mail is an app of its own (owner, 2026-12-10; ADR-057): no tab,
  // no key, no sidebar row here. A #/mail link (the morning summary's *Open
  // mail*, an old bookmark) opens it outside (lib/mailwindow.ts) and the page
  // goes back to where it was. A browser that blocks the window shows Mail
  // alone in this one (`/?mail=1`).
  const beforeMail = useRef(APP_ROUTE)
  useEffect(() => { if (!mailShown) beforeMail.current = hash }, [hash, mailShown])
  useEffect(() => {
    if (!mailShown) return
    const back = () => { if (parseHash(location.hash).name === 'mail') goHash(beforeMail.current || APP_ROUTE) }
    if (isTauri()) { void openCaprockMail().then(back); return }
    if (openMailBrowserWindow()) back()
    else location.replace(mailWindowURL())
  }, [mailShown, goHash])
  const projectName = useCallback((id: string) => projectsById.get(id)?.name, [projectsById])
  /** A tab picked in the strip or in the sidebar's list. */
  const onActivateTab = useCallback((id: string) => {
    setChangesView(null)
    setCompare(null)
    dispatch({ type: 'activate', tabId: id })
    showWorkspace()
  }, [showWorkspace])

  /** `at`: an index into the strip, or 'next' for right after the tab in front; last when absent. */
  const openTab = useCallback((target: TabTarget, projectId: string, title: string, at?: number | 'next') => {
    setChangesView(null)
    setCompare(null)
    dispatch({ type: 'open', target, projectId, title, ...(at === 'next' ? { next: true } : at !== undefined ? { at } : {}) })
    showWorkspace()
  }, [showWorkspace])

  /** Beside the focused pane of the tab in front (F15); a new tab when there is none. */
  const openSplit = useCallback((target: TabTarget, projectId: string, title: string, direction: 'row' | 'column' = 'row') => {
    setChangesView(null)
    setCompare(null)
    dispatch({ type: 'split', target, projectId, title, direction })
    showWorkspace()
  }, [showWorkspace])

  /** A project's file, read-only, in a tab of its own; the same file opens once. */
  const openFile = useCallback((projectId: string, worktree: string, path: string) => {
    openTab({ kind: 'file', sessionId: fileKey(projectId, worktree, path), path, worktree }, projectId, baseName(path))
  }, [openTab])
  /** A project's Files tab (ADR-089), one per project; `worktree` is where its right panel opens. */
  const openFiles = useCallback((projectId: string, worktree?: string) => {
    openTab({ kind: 'files', sessionId: `files:${projectId}`, ...(worktree ? { worktree } : {}) }, projectId, `Files · ${projectsById.get(projectId)?.name ?? 'project'}`)
  }, [openTab, projectsById])

  /**
   * Browser tabs: the in-app browser, beta, off until Settings turns it on
   * (ADR-075). A page loads only on a click (rule 4): one opened by hand is
   * armed at once, a restored one when it is brought to the front — except
   * the tab that was in front when the window loaded, which waits on its
   * *Load the page* button.
   */
  const [browserPrefs] = useBrowserPrefs()
  const browserEnabled = isTauri() && browserPrefs.on
  const pageCtx = useRef({ tabs: ws.tabs, activeProjectId, projects: model.projects })
  pageCtx.current = { tabs: ws.tabs, activeProjectId, projects: model.projects }
  const [armedPages, setArmedPages] = useState<ReadonlySet<string>>(() => new Set())
  const armPage = useCallback((key: string) => {
    setArmedPages((cur) => (cur.has(key) ? cur : new Set(cur).add(key)))
  }, [])
  /**
   * A browser tab: on `raw`, the one already showing that address, else a
   * new tab after every other, in the project of the session it came from;
   * with no address, a new empty tab whose address box takes the cursor.
   * With the in-app browser off, an address goes to your browser instead.
   */
  const openPage = useCallback((raw?: string, sessionId?: string) => {
    const { tabs, activeProjectId: pid, projects } = pageCtx.current
    // Read now, not from the last render: the link chooser turns the setting
    // on and asks for the tab in the same breath.
    const enabled = browserOn()
    const url = raw === undefined ? '' : pageUrl(raw)
    if (url === null) { setToast(`“${raw}” is not a web address.`); return }
    if (!enabled) {
      if (url) openLink(url)
      else setToast('Turn on the in-app browser in Settings first.')
      return
    }
    const open = url ? tabs.find((t) => isPageTab(t) && t.root.type === 'pane' && t.root.target.url === url) : undefined
    if (open) {
      armPage(focusedLeaf(open).target.sessionId)
      setChangesView(null)
      setCompare(null)
      dispatch({ type: 'activate', tabId: open.id })
      showWorkspace()
      return
    }
    const key = newPageKey()
    armPage(key)
    const from = sessionId ? projects.find((n) => n.worktrees.some((w) => w.sessions.some((y) => y.session.session_id === sessionId)))?.project.id : undefined
    openTab({ kind: 'page', sessionId: key, url, ...(sessionId ? { of: sessionId } : {}) }, from ?? pid, browserTitle(url))
  }, [armPage, openTab, showWorkspace])
  useEffect(() => {
    const on = (e: Event) => {
      const d = (e as CustomEvent<OpenBrowserDetail>).detail
      openPage(d?.url, d?.sessionId)
      if (d?.notice) setToast(d.notice)
    }
    window.addEventListener(OPEN_BROWSER_EVENT, on)
    return () => window.removeEventListener(OPEN_BROWSER_EVENT, on)
  }, [openPage])
  /**
   * A phone preview (lib/devservers): `raw` in a browser tab split beside the
   * terminal it was printed in (else beside the pane in front), in Phone
   * mode on the device used last, with Touch on. It needs no setting: the
   * click is the consent, and the in-app browser's switch in Settings still
   * governs every other page (ADR-075). The same address already previewed
   * is brought forward rather than opened twice.
   */
  const openPreview = useCallback((raw: string, sessionId?: string) => {
    const url = pageUrl(raw)
    if (!url) { setToast(`“${raw}” is not a web address.`); return }
    if (!browserAvailable()) { setToast('Phone preview is part of the desktop app.'); return }
    const { tabs, activeProjectId: pid } = pageCtx.current
    for (const t of tabs) {
      const leaf = leaves(t.root).find((l) => l.target.kind === 'page' && l.target.preview && l.target.url === url)
      if (!leaf) continue
      armPage(leaf.target.sessionId)
      setChangesView(null)
      setCompare(null)
      dispatch({ type: 'activate', tabId: t.id })
      dispatch({ type: 'focus-pane', tabId: t.id, paneId: leaf.id })
      showWorkspace()
      return
    }
    const key = newPageKey()
    startPhonePreview(key)
    armPage(key)
    const home = sessionId ? tabs.find((t) => leaves(t.root).some((l) => l.target.sessionId === sessionId)) : undefined
    if (home) {
      const pane = leaves(home.root).find((l) => l.target.sessionId === sessionId)!
      dispatch({ type: 'activate', tabId: home.id })
      dispatch({ type: 'focus-pane', tabId: home.id, paneId: pane.id })
    }
    openSplit({ kind: 'page', sessionId: key, url, preview: true }, home?.projectId ?? pid, browserTitle(url), 'row')
  }, [armPage, openSplit, showWorkspace])
  useEffect(() => {
    const on = (e: Event) => {
      const d = (e as CustomEvent<PhonePreviewDetail>).detail
      if (d?.url) openPreview(d.url, d.sessionId)
    }
    window.addEventListener(PHONE_PREVIEW_EVENT, on)
    return () => window.removeEventListener(PHONE_PREVIEW_EVENT, on)
  }, [openPreview])
  // The tab in front when the window loaded is the one not armed by coming
  // to the front: everything after that is a click or a key.
  const loadedFront = useRef<string | undefined>(current?.id)
  useEffect(() => {
    if (!current || current.id === loadedFront.current) return
    loadedFront.current = undefined
    for (const l of leaves(current.root)) if (l.target.kind === 'page') armPage(l.target.sessionId)
  }, [current, armPage])
  // After a reload the shell may still hold pages from before: every one
  // whose tab is gone is closed; the others wait, hidden, for their tab.
  const retained = useRef(false)
  useEffect(() => {
    const pages = ws.tabs.flatMap((t) => leaves(t.root)).filter((l) => l.target.kind === 'page')
    // A phone preview shows with the setting off, so its pages are kept the same way.
    if (retained.current || !(browserEnabled || (isTauri() && pages.some((l) => l.target.preview)))) return
    retained.current = true
    // A tab's side-by-side phones (lib/phonemode) are its pages too.
    const ids = pages.flatMap((l) => pageKeysOf(l.target.sessionId)).map(pageId)
    void browserAct('page:all', { do: 'retain', ids }).catch(() => {})
  }, [browserEnabled, ws.tabs])

  /**
   * A session in a tab: its terminal when Caprock holds one; otherwise — one
   * started in another terminal, or one that ended — its conversation,
   * read-only, in a tab of its own (components/ObservePane.tsx; rule 7). It
   * opened the Dashboard tab on the session's page until 2026-10-13 (owner,
   * translated: "why am I taken to something like the web version of the
   * dashboard instead of into the session?").
   */
  const openSession = useCallback((s: SessionSummary, projectId: string, at?: number) => {
    const kind = s.kind === 'shell' ? 'shell' : attachable(s) ? 'session' : 'observe'
    openTab({ kind, sessionId: s.session_id }, projectId, sessionTitle(s), at)
  }, [openTab])

  /**
   * A session on another computer in a tab (issue #1085), in the project in
   * front, as a browser tab is: it belongs to no project here. The same
   * session opens once.
   */
  const remoteCtx = useRef({ remoteLabels, activeProjectId })
  remoteCtx.current = { remoteLabels, activeProjectId }
  const openRemote = useCallback((machine: string, session: string, title?: string) => {
    const { remoteLabels: rl, activeProjectId: pid } = remoteCtx.current
    const name = rl.names.get(machine) ?? ''
    const r = rl.sessions.get(remoteKey(machine, session))
    openTab(remoteTarget(machine, session, name || undefined), pid || OUTSIDE_PROJECTS, r ? sessionTitle(r) : title || `session on ${name || 'another computer'}`)
  }, [openTab])
  useEffect(() => {
    if (remoteRoute?.session) openRemote(remoteRoute.id, remoteRoute.session)
  }, [remoteRoute?.id, remoteRoute?.session, openRemote])

  const onOpenInbox = useCallback((i: InboxItem) => openSession(i.session, i.projectId), [openSession])
  const jumpToWaiting = useCallback(() => {
    const item = nextWaiting(model.inbox, focused?.sessionId)
    if (item) onOpenInbox(item)
    else setToast('Nothing is waiting on you.')
  }, [model.inbox, focused?.sessionId, onOpenInbox])

  // The menu bar or tray and the badge (WP-10); a waiting session clicked
  // there arrives as an event from the shell.
  useShellTray(model.inbox, model.done, focused?.sessionId)
  useEffect(() => {
    const onOpen = (e: Event) => {
      const id = (e as CustomEvent<unknown>).detail
      if (typeof id !== 'string') return
      const item = model.inbox.find((i) => i.session.session_id === id)
      if (item) onOpenInbox(item)
      else location.hash = `#/session/${encodeURIComponent(id)}`
    }
    window.addEventListener(OPEN_SESSION_EVENT, onOpen)
    return () => window.removeEventListener(OPEN_SESSION_EVENT, onOpen)
  }, [model.inbox, onOpenInbox])
  const onSelectProject = useCallback((id: string) => {
    setChangesView((cur) => (cur && cur.projectId !== id ? null : cur))
    dispatch({ type: 'project', projectId: id })
    showWorkspace()
  }, [showWorkspace])
  /** A click on a project in the sidebar: its page, whatever tab it had in front. */
  const onOpenProjectView = useCallback((id: string) => {
    setChangesView((cur) => (cur && cur.projectId !== id ? null : cur))
    setCompare(null)
    dispatch({ type: 'project', projectId: id, view: true })
    showWorkspace()
  }, [showWorkspace])

  // Tabs are the navigation (owner, 2026-10-14): ⌘N is the strip's Nth tab,
  // the strip is in the order the tabs were opened — a new one goes last
  // and takes the next number; only a close or a drag changes the numbers
  // — every tab shows its N, and the sidebar row of that tab shows the same
  // N. The Flat sidebar lists the tabs in the strip's order; Tree lists
  // them under their projects, numbers and all. Projects have no digit.
  // Hiding a project or a row, or ordering rows by hand, says so on
  // window, and all of it is asked again.
  const [orderTick, setOrderTick] = useState(0)
  useEffect(() => {
    const bump = () => setOrderTick((n) => n + 1)
    window.addEventListener(HIDDEN_PROJECTS_EVENT, bump)
    window.addEventListener(ROW_ORDER_EVENT, bump)
    return () => {
      window.removeEventListener(HIDDEN_PROJECTS_EVENT, bump)
      window.removeEventListener(ROW_ORDER_EVENT, bump)
    }
  }, [])
  // Tree (projects under Open) unless Settings → Look & input → Appearance says Tabs (lib/sidebarMode.ts).
  const [sidebarMode] = useSidebarMode()
  const grouped = sidebarMode === 'tree'
  const tabbedProjects = useMemo(() => new Set(ws.tabs.map((t) => t.projectId)), [ws.tabs])
  // What the sidebar lists, as it lists it (components/Sidebar.tsx `listed`).
  const sidebarState = useMemo(() => {
    const groups = groupProjects(model.projects, { hidden: loadHiddenProjects(), activeProjectId, tabbed: tabbedProjects })
    const front = [...groups.more, ...groups.hidden].find((n) => n.project.id === activeProjectId)
    return { listed: front ? [...groups.shown, front] : groups.shown, orders: loadRowOrders(), hiddenRows: loadHiddenSessions() }
    // orderTick: the hidden lists and the orders live in localStorage, read again when they change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [model.projects, activeProjectId, tabbedProjects, orderTick])
  /** A project's rows as the sidebar lists them. */
  const rowsOf = useCallback((pid: string) => {
    const node = model.projects.find((n) => n.project.id === pid)
    return node ? projectRows(node, tabsOf(ws, pid), labels, sidebarState.orders[pid], sidebarState.hiddenRows) : []
  }, [model.projects, ws, labels, sidebarState])
  // Every tab's ⌘N, by its place in the strip: 1–8, and 9 on the last.
  // Browser tabs take no digit: they are not among the agents (ADR-075).
  const stripDigits = useMemo(() => {
    const m = new Map<string, number>()
    const list = numberedTabs(ws.tabs)
    list.forEach((t, i) => {
      const d = tabDigit(i, list.length)
      if (d) m.set(t.id, d)
    })
    return m
  }, [ws.tabs])
  // Every open tab's jump letter (lib/tabjump.ts): its own until it closes,
  // kept beside the workspace so a restart brings the same letters back.
  const jumpPrev = useRef<Record<string, string> | null>(null)
  const jumpRecord = useMemo(() => {
    const next = assignJumpCodes(jumpPrev.current ?? loadJumpCodes(), ws.tabs.map((t) => t.id))
    jumpPrev.current = next
    return next
  }, [ws.tabs])
  useEffect(() => saveJumpCodes(jumpRecord), [jumpRecord])
  const jumpCodes = useMemo(() => new Map(Object.entries(jumpRecord)), [jumpRecord])
  useEffect(() => publishJumpCodes(jumpCodes), [jumpCodes])
  // The letters go on a click anywhere or when the window loses the focus.
  const jumpOn = useJumpOn()
  useEffect(() => {
    if (!jumpOn) return
    const off = () => stopJump()
    window.addEventListener('pointerdown', off, true)
    window.addEventListener('blur', off)
    return () => {
      window.removeEventListener('pointerdown', off, true)
      window.removeEventListener('blur', off)
    }
  }, [jumpOn])
  // What the strip's waiting chip counts (⌘J's list), and what its overflow
  // list puts first: those, and the sessions that finished a turn lately.
  const waitingCount = useMemo(() => model.inbox.filter((i) => !i.stale).length, [model.inbox])
  const waitingSince = useMemo(() => new Map([...model.done, ...model.inbox].filter((i) => !i.stale).map((i) => [i.session.session_id, i.since] as const)), [model.inbox, model.done])
  /** A sidebar row brought to the front: its tab, or a tab for it, as a click does. */
  const openRow = useCallback((r: SidebarRow) => {
    if (r.tab) onActivateTab(r.tab.id)
    else if (r.node) openSession(r.node.session, r.projectId)
  }, [onActivateTab, openSession])
  /** ⌘1–⌘9: the strip's tab at that place, ⌘9 the last; nothing past the end. */
  const focusTab = useCallback((index: number) => {
    const list = numberedTabs(ws.tabs)
    const t = index === 8 ? list[list.length - 1] : list[index]
    if (t) onActivateTab(t.id)
  }, [ws.tabs, onActivateTab])
  /**
   * ⌥⌘← ⌥⌘→ and ⌃Tab: the tab before or after the one in front, in the strip
   * as it is drawn — the pinned Dashboard and Pipeline tabs, then every
   * agent, shell, file and page tab of every project — round the end. Until
   * 2026-12-01 the arrows stepped the projects and ⌃Tab skipped the pinned
   * tabs, so neither visited what the strip shows.
   */
  const stepTab = useCallback((delta: 1 | -1) => {
    const stops = stripStops(ws.tabs, { dashboard: ws.dashboard || dashboardShown, pipeline: !!ws.pipelinePinned })
    const front: StripStop | undefined = dashboardShown ? { pinned: 'dashboard' }
      : pipelineShown ? { pinned: 'pipeline' }
        : workspaceShown && current ? { tab: current.id } : undefined
    const next = stepStrip(stops, front, delta)
    if (!next) return
    if ('tab' in next) onActivateTab(next.tab)
    else if (next.pinned === 'dashboard') activateDashboardTab()
    else activatePipelineTab()
  }, [ws.tabs, ws.dashboard, ws.pipelinePinned, dashboardShown, pipelineShown, workspaceShown, current, onActivateTab, activateDashboardTab, activatePipelineTab])
  /**
   * ⌥⌘↓ ⌥⌘↑: the row below or above under the project in front (the front
   * tab's), round the end, in either sidebar mode. A tab comes to the
   * front; a session with no tab opens in one, as a click on its row does.
   */
  const stepSession = useCallback((delta: 1 | -1) => {
    const rows = rowsOf(activeProjectId)
    if (rows.length === 0) { setToast(`Nothing is open in ${projectsById.get(activeProjectId)?.name ?? 'this project'}.`); return }
    const front = workspaceShown && current ? tabRowKey(current) : undefined
    const at = rows.findIndex((r) => leadKey(r) === front)
    const n = rows.length
    openRow(rows[at < 0 ? (delta === 1 ? 0 : n - 1) : (at + delta + n) % n]!)
  }, [rowsOf, activeProjectId, projectsById, workspaceShown, current, openRow])
  /** A tab dragged in the strip: it takes that place, and the numbers follow. */
  const onStripMove = useCallback((id: string, to: number) => dispatch({ type: 'move', tabId: id, toIndex: to }), [])
  /**
   * Tabbed rows dragged in the Flat sidebar, in their new order: they take
   * the strip's places the same tabs held, so a shell or file tab the list
   * does not show keeps its own.
   */
  const onOrderTabs = useCallback((ids: string[]) => {
    const moved = new Set(ids)
    let k = 0
    dispatch({ type: 'order', ids: ws.tabs.map((t) => (moved.has(t.id) ? ids[k++]! : t.id)) })
  }, [ws.tabs])

  const { source, refresh } = data
  /** The Changes view of a worktree (the main checkout when none is named); needs the projects API. */
  const onOpenChanges = useCallback((projectId: string, w?: WorktreeNode) => {
    const node = model.projects.find((n) => n.project.id === projectId)
    if (!node || source !== 'api') return
    setChangesView(changesTargetOf(node, w))
    dispatch({ type: 'project', projectId })
    showWorkspace()
  }, [model.projects, source, showWorkspace])
  const closeSheet = useCallback(() => setSheet(null), [])

  /**
   * Where the Changes view's prompts go (components/AgentHandoff.tsx): the
   * newest running session Caprock started in that worktree — the only kind
   * it may type into (rule 7) — else New agent opened in the worktree with
   * the prompt as its first message.
   */
  const changesHandoff = useMemo<HandoffTarget | undefined>(() => {
    if (!changesView) return undefined
    const node = model.projects.find((n) => n.project.id === changesView.projectId)
    const wt = node?.worktrees.find((w) => (changesView.worktree ? !w.isMain && w.key === changesView.worktree : w.isMain))
    if (!node || !wt) return undefined
    const live = liveOwnedSession(wt.sessions.map((x) => x.session))
    const projectId = node.project.id
    return {
      session: live ? { id: live.session_id, title: sessionTitle(live) } : undefined,
      startAgent: (prompt, onStarted) => setSheet({ kind: 'agent', projectId, cwd: wt.path, here: true, prompt, onStarted }),
      openSession: (id) => {
        const s = wt.sessions.find((x) => x.session.session_id === id)?.session
        if (s) openSession(s, projectId)
      },
    }
  }, [changesView, model.projects, openSession])
  const onProjectAdded = useCallback((projectId: string, first?: { root: string; task: string }) => {
    refresh()
    dispatch({ type: 'project', projectId })
    if (!first) return
    // A first task starts an agent on the new project straight away, in a tab.
    api.spawn({ cwd: first.root, prompt: first.task })
      .then(({ session_id }) => { openTab({ kind: 'session', sessionId: session_id }, projectId, first.task.slice(0, 60)); refresh() })
      .catch((e) => setToast(`The project is added, but the agent did not start: ${errText(e)}`))
  }, [refresh, openTab])

  // New project from a template (ADR-065): the job outlives its sheet
  // (lib/useTemplateJob.ts); its agent starts in a tab, as a first task's does.
  const sheetKind = useRef(sheet?.kind)
  sheetKind.current = sheet?.kind
  const tpl = useTemplateJob(data.ops, {
    onStarted: (sessionId, projectId, job) => { openTab({ kind: 'session', sessionId }, projectId, job.name); refresh() },
    onMade: (projectId) => { refresh(); dispatch({ type: 'project', projectId }) },
    toast: setToast,
    sheetOpen: () => sheetKind.current === 'template',
    closeSheet: () => setSheet((s) => (s?.kind === 'template' ? null : s)),
  })
  const onFromTemplate = useCallback(() => setSheet({ kind: 'template' }), [])

  /** `next`: the tab opens right after the tab in front (the user's ⌘T), not last. */
  const newShell = useCallback(async (projectId?: string, cwd?: string, split?: 'row' | 'column', next?: boolean) => {
    const pid = projectId ?? activeProjectId
    const p: Project | undefined = projectsById.get(pid)
    // A folder is enough: a quick chat's tab has no project, but its folder takes a shell.
    if (!cwd && !p?.root) { setSheet({ kind: 'project' }); return }
    try {
      const projectNumber = Number(p?.id)
      const req = source === 'api' && !cwd && Number.isInteger(projectNumber)
        ? { project_id: projectNumber, cols: 120, rows: 32 }
        : { cwd: cwd ?? p!.root, cols: 120, rows: 32 }
      const shell = await projectsApi.startShell(req)
      if (split) openSplit({ kind: 'shell', sessionId: shell.id }, pid, 'shell', split)
      else openTab({ kind: 'shell', sessionId: shell.id }, pid, 'shell', next ? 'next' : undefined)
      refresh()
    } catch (e) {
      setToast(e instanceof NotSupportedError ? `${e.message} Start an agent with ${keys('⇧⌘N')} meanwhile.` : `Could not start a shell: ${errText(e)}`)
    }
  }, [projectsById, activeProjectId, source, refresh, openTab, openSplit])

  /** Sessions whose exit is being settled now: the pane's exit and the list's watch (lib/endedTabs.ts) settle each once. */
  const settlingRef = useRef(new Set<string>())
  /** Closes the tab of a session ended on purpose elsewhere (closeEndedTab, below). */
  const closeEndedRef = useRef<(sessionId: string) => void>(() => {})
  /**
   * A session's program exited — `/exit`, `exit`, a crash. The tab is the
   * user's place to work, so it becomes a shell in the same folder instead of
   * a terminal showing a process that is gone. The tab keeps its position,
   * and a shell that was already a shell is simply left closed. Every
   * window showing the tab asks (the app, a browser, a phone); `replaces`
   * makes the daemon start one shell for them all.
   *
   * Ended on purpose (`stopped`: End on a phone, in another window) is not
   * an exit the tab chose: the tab closes, as the tab of the window that
   * ended it did (closeEndedTab, lib/endedTabs.ts).
   */
  const onPaneExit = useCallback(async (sessionId: string, unexpected?: boolean, stopped?: boolean) => {
    if (settlingRef.current.has(sessionId)) return
    settlingRef.current.add(sessionId)
    try {
      await settle()
    } finally {
      settlingRef.current.delete(sessionId)
    }
    async function settle() {
      const s = sessionsById.get(sessionId)
      // Stopped at its limit and continued elsewhere (ADR-090): the original's
      // process is ended once the new one has started, and the move may land
      // a moment after the exit. The tab follows the move, never a shell.
      if (s?.limit_hit && await movedAway(sessionId, 3000)) return
      // A quick chat's folder is Caprock's own, under its data directory: a
      // shell there is a terminal in a place nobody chose, and it looked just
      // like the chat (owner, 2026-10-12: "now I can't get out of there",
      // translated). The tab says the chat ended, with Close tab and Start again.
      if (isQuickChat(s) || startedChat(sessionId)) {
        setEndedChats((cur) => (cur.has(sessionId) ? cur : new Set(cur).add(sessionId)))
        return
      }
      const cwd = s?.cwd
      if (s?.kind === 'shell') { dispatch({ type: 'drop-session', sessionId }); return }
      if (stopped) { closeEndedRef.current(sessionId); return }
      // Ended and nobody asked it to — a signal, a crash (lib/endedAgent.ts;
      // owner, 2026-11-20: "ops" died when he quit Chrome, its tab silently
      // became a shell, and the session was nowhere, not in Recently closed).
      // The session goes on Recently closed with Resume, and its tab closes
      // with a toast that says so (owner, 2026-12-22: the shells such tabs
      // became stayed under Open for days). A clean /exit leaves a shell and
      // says nothing, unless the session had only just moved here from
      // another subscription: then the shell's line says so, with Resume
      // (issue #1405).
      // The exit frame says whether it was (`unexpected`): only then is the
      // report asked for. Asked on every exit, a session with none recorded —
      // one stopped after a /clear — was a 404 in the console.
      const rep = unexpected ? await api.agentExit(sessionId).catch(() => null) : null
      const tab = findTabBySession(wsRef.current, sessionId)
      let ended: EndedAgent | undefined
      if (endedUnexpectedly(rep) && rep) {
        const title = (s && sessionTitle(s)) || tab?.title || 'session'
        ended = { sessionId, title, code: rep.code, at: rep.at || Date.now(), ...(cwd ? { cwd } : {}) }
        const projectId = tab?.projectId ?? activeProjectId
        const project = projectsById.get(projectId)?.name
        recordClosed([{ sessionId, title, projectId, ...(cwd ? { cwd } : {}), closedAt: ended.at, unexpected: true, ...(project ? { project } : {}) }])
      }
      if (ended) {
        const leaf = tab && leaves(tab.root).find((l) => l.target.sessionId === sessionId)
        if (tab && leaf) dispatch(leaves(tab.root).length === 1 ? { type: 'close', tabId: tab.id } : { type: 'close-pane', tabId: tab.id, paneId: leaf.id })
        setToast(endedClosedToast(ended))
        return
      }
      if (arrivedByMove(sessionId)) {
        ended = { sessionId, title: tab?.title || (s && sessionTitle(s)) || 'session', code: 0, at: Date.now(), moved: true, ...(cwd ? { cwd } : {}) }
      }
      if (!cwd) { dispatch({ type: 'drop-session', sessionId }); return }
      try {
        const shell = await projectsApi.startShell({ cwd, cols: 120, rows: 32, replaces: sessionId })
        dispatch({ type: 'replace-session', sessionId, target: { kind: 'shell', sessionId: shell.id, ...(ended ? { ended } : {}) }, title: ended ? ended.title : 'shell' })
        refresh()
      } catch {
        // Nothing to put in its place; closing beats a tab that cannot talk to
        // anything, and the session's record is on the dashboard either way.
        dispatch({ type: 'drop-session', sessionId })
      }
    }
  }, [sessionsById, refresh, activeProjectId, projectsById])

  /**
   * Resume on a shell's ended-agent line (components/EndedNotice.tsx): the
   * conversation continued with --resume under its own id, in the
   * permission mode it last ran in, as *Continue here* and a Recently closed
   * row do — and in this tab: the session takes the shell's place, and the
   * shell, idle, is ended with it. A shell running a program is left as it
   * is, and the session opens in a tab of its own.
   */
  const resumeEnded = useCallback(async (shellId: string, e: EndedAgent) => {
    const d = await api.session(e.sessionId).catch(() => null)
    if (d?.resume && !d.resume.ok) { setToast(`Could not resume “${e.title}”: ${d.resume.reason ?? 'its conversation cannot be continued here'}`); return }
    const cwd = d?.cwd || e.cwd
    if (!cwd) { setToast(`Could not resume “${e.title}”: its folder is not known`); return }
    const mode = d?.resume?.permission_mode
    let id: string
    try {
      id = (await api.spawn({ cwd, resume: e.sessionId, fork: false, ...(mode ? { permission_mode: mode } : {}) })).session_id
    } catch (err) {
      setToast(`Could not resume “${e.title}”: ${errText(err)}`)
      return
    }
    forgetClosed(e.sessionId)
    const tab = findTabBySession(wsRef.current, shellId)
    const busy = !!closeCtx.current.sessionsById.get(shellId)?.program
    if (busy || !tab) {
      dispatch({ type: 'dismiss-ended', sessionId: shellId })
      openTab({ kind: 'session', sessionId: id }, tab?.projectId ?? activeProjectId, e.title)
    } else {
      dispatch({ type: 'replace-session', sessionId: shellId, target: { kind: 'session', sessionId: id }, title: e.title })
      void api.signal(shellId, 'kill').catch(() => { /* already gone */ })
    }
    refresh()
  }, [openTab, refresh, activeProjectId])
  const onEndedDismiss = useCallback((shellId: string) => dispatch({ type: 'dismiss-ended', sessionId: shellId }), [])
  /**
   * The shells an end nobody asked for left in agents' tabs, before such a
   * tab closed instead (owner, 2026-12-22, translated: closed sessions, even
   * their Claude closed, stayed in the sidebar), that nobody used since
   * (lib/endedAgent.ts unusedEndedShells): each closes and its idle shell
   * ends. Their sessions are on Recently closed already.
   */
  const sweptShells = useRef(new Set<string>())
  useEffect(() => {
    const ids = unusedEndedShells(ws.tabs, sessionsById).filter((id) => !sweptShells.current.has(id))
    if (ids.length === 0) return
    for (const id of ids) {
      sweptShells.current.add(id)
      dispatch({ type: 'drop-session', sessionId: id })
      void api.signal(id, 'kill').catch(() => { /* already gone */ })
    }
    setToast(ids.length === 1
      ? 'Closed a tab whose agent had ended. Resume it from Recently closed.'
      : `Closed ${ids.length} tabs whose agents had ended. Resume them from Recently closed.`)
    refresh()
  }, [ws.tabs, sessionsById, refresh])

  /** Continued on another computer, or here (ADR-137): its tab, wherever it is now. */
  const onSessionMoved = useCallback((r: MoveResult, title: string) => {
    if (r.machine) openRemote(r.machine, r.session_id, title)
    else openTab({ kind: 'session', sessionId: r.session_id }, remoteCtx.current.activeProjectId || OUTSIDE_PROJECTS, title)
    refresh()
  }, [openRemote, openTab, refresh])

  // A session continued on another provider or sign-in (ADR-090), by the
  // limit strip or by Caprock: its tab shows the new session in its place.
  useEffect(() => live.onFrame((f) => { if (f.type === 'continued') announceContinued(f.data) }), [])
  useEffect(() => onContinued((r) => {
    const tab = findTabBySession(wsRef.current, r.continued_from)
    if (tab) dispatch({ type: 'replace-session', sessionId: r.continued_from, target: { kind: 'session', sessionId: r.session_id }, title: tab.title })
    refresh()
  }), [refresh])

  /**
   * A pane whose session the daemon no longer holds — its process died, say
   * with a restart of the background service — and whose terminal stopped
   * retrying (lib/termv2 `gone`). It spun "Reconnecting…" for good before
   * (0.147.0). An agent becomes its conversation, read-only, with Continue
   * here (ObservePane); a quick chat says it ended; a shell, which has
   * nothing to continue, closes as one that exited does.
   */
  const onPaneGone = useCallback((sessionId: string) => {
    const s = sessionsById.get(sessionId)
    if (isQuickChat(s) || startedChat(sessionId)) {
      setEndedChats((cur) => (cur.has(sessionId) ? cur : new Set(cur).add(sessionId)))
      return
    }
    const tab = findTabBySession(wsRef.current, sessionId)
    const leaf = tab && leaves(tab.root).find((l) => l.target.sessionId === sessionId)
    if (!tab || !leaf) return
    if (s?.kind === 'shell' || leaf.target.kind === 'shell') { dispatch({ type: 'drop-session', sessionId }); return }
    const title = s ? sessionTitle(s) : tab.title
    if (tab.root.type === 'pane') {
      dispatch({ type: 'replace-session', sessionId, target: { kind: 'observe', sessionId }, title })
      return
    }
    // A watched session is a tab of its own: out of the split, into one.
    dispatch({ type: 'drop-session', sessionId })
    dispatch({ type: 'open', target: { kind: 'observe', sessionId }, projectId: tab.projectId, title })
  }, [sessionsById])

  /**
   * A pane whose program exited at once (components/EarlyExit.tsx): Try
   * again started `newId`, which takes the pane's place with the tab's
   * title; Close drops the pane, as closing a tab whose session has ended
   * does.
   */
  const onPaneEarlyExit = useCallback((sessionId: string, newId: string | null) => {
    if (newId === null) { dispatch({ type: 'drop-session', sessionId }); return }
    const tab = findTabBySession(wsRef.current, sessionId)
    dispatch({ type: 'replace-session', sessionId, target: { kind: 'session', sessionId: newId }, title: tab?.title ?? 'session' })
    refresh()
  }, [refresh])

  /**
   * An agent's install or sign-in (ADR-046): a shell tab in the home folder —
   * or the current project, when the daemon did not say where home is — with
   * the command typed at the prompt and not run. The user reads it and
   * presses Enter.
   *
   * A shell in the home folder is filed under Outside projects, where the
   * sidebar lists it. Filed under the project in front, a computer with no
   * project put it under none (''), and as soon as the shell reached the
   * session list Outside projects became the project in front with no tab
   * of its own: the first Install opened nothing to see (owner, 2026-11-20).
   */
  const setupAgent = useCallback(async (command: string, home?: string) => {
    const p = projectsById.get(activeProjectId)
    const cwd = home || p?.root
    if (!cwd) { setToast(`Run this in a terminal: ${command}`); return }
    try {
      const shell = await projectsApi.startShell({ cwd, cols: 120, rows: 32, type: command })
      openTab({ kind: 'shell', sessionId: shell.id }, home || !p ? OTHER_FOLDERS_ID : p.id, 'setup')
      refresh()
    } catch (e) {
      setToast(`Could not open a shell: ${errText(e)}. Run this in a terminal: ${command}`)
    }
  }, [projectsById, activeProjectId, openTab, refresh])
  // *Show output* of an agent's install (components/InstallStatus.tsx): the
  // shell it runs in, in a tab where setupAgent files its own. A sheet it was
  // pressed in would cover the tab, so it closes.
  const showShell = useCallback((shell: string, title: string) => {
    setSheet(null)
    openTab({ kind: 'shell', sessionId: shell }, OTHER_FOLDERS_ID, title)
    refresh()
  }, [openTab, refresh])
  const onSetupAgent = useCallback((command: string, home?: string) => { void setupAgent(command, home) }, [setupAgent])

  // The user's own New shell opens right after the tab in front; a new
  // agent, like every tab opened for him (a run, a handoff, a template),
  // goes last (owner, 2026-12-11).
  // With no project or folder named (the New agent button, ⌘N), on the
  // computer the last agent started on (NewAgentSheet's machineToOpen).
  const onNewAgent = useCallback((projectId?: string, cwd?: string) => setSheet({ kind: 'agent', projectId: projectId ?? activeProjectId, cwd, lastMachine: projectId === undefined && cwd === undefined }), [activeProjectId])
  const onNewShell = useCallback((projectId?: string, cwd?: string) => { void newShell(projectId, cwd, undefined, true) }, [newShell])
  // The project page's Start an agent here (components/WorkHere.tsx): a new
  // session of that agent in the project's folder, every other choice at its
  // default. Bypass not yet accepted here: the New agent sheet, which asks.
  const startAgentHere = useCallback(async (projectId: string, cwd: string, agent: SpawnAgent) => {
    try {
      const { session_id } = await api.spawn(agent === 'claude' ? { cwd } : { cwd, agent })
      openTab({ kind: 'session', sessionId: session_id }, projectId, 'new session')
      refresh()
    } catch (e) {
      if (isBypassConsentError(e) && !isPairedDevice()) { setSheet({ kind: 'agent', projectId }); return }
      setToast(`Could not start ${agentLabel(agent)}: ${errText(e)}`)
    }
  }, [openTab, refresh])
  // The wizard needs the projects API (scan); without it, the plain sheet.
  const onAddProject = useCallback(() => setSheet(source === 'api' ? { kind: 'new-project' } : { kind: 'project' }), [source])
  const onPalette = useCallback(() => setSheet({ kind: 'palette' }), [])
  // Home's Quick chat in the app: the same start as the sidebar's, which is
  // defined further down (onQuickChatNow), reached through a ref set there.
  const quickChatRef = useRef<(() => void) | undefined>(undefined)
  // Start here's one box: a quick chat with its first message (startQuickChat, below).
  const startChatRef = useRef<((prompt: string) => Promise<boolean>) | undefined>(undefined)
  const appActions = useMemo<AppActions>(() => ({
    newAgentOn: (machine: string) => setSheet({ kind: 'agent', projectId: activeProjectId, machine }),
    addProject: onAddProject,
    // The checklist's Projects here → Clone: the sheet on Clone, into ~/dev.
    cloneProject: () => setSheet({ kind: 'project', mode: 'clone' }),
    openRemote,
    quickChat: () => quickChatRef.current?.(),
    startChatWith: (prompt: string) => startChatRef.current?.(prompt) ?? Promise.resolve(false),
    newAgent: () => onNewAgent(),
  }), [activeProjectId, onAddProject, openRemote, onNewAgent])
  /**
   * To the dashboard where it was left (lib/screenPlace.ts); from the
   * dashboard itself, Home at its top — the quick way home (owner,
   * 2026-10-14, translated: "at worst, be able to quickly go back to the main
   * screen").
   */
  const dashScroll = useRef<HTMLDivElement>(null)
  const getDashScroll = useCallback(() => dashScroll.current, [])
  const onDashboard = useCallback(() => {
    if (!isWorkspaceHash(location.hash) && !isSystemTabHash(location.hash, pipelinePinnedRef.current)) goHomeTop(goHash)
    else goHash(lastDashboard.current || '#/')
  }, [goHash])
  /**
   * A session that needs no folder — the Now screen's Quick chat — in a tab
   * of the strip. The daemon finds it a home in its data directory; it shows
   * under Outside projects, its tab named "Quick chat · <model>"
   * (lib/quickchat.ts). Every way in, ⌥⌘N included, opens the chooser with
   * the last agent and model picked (components/QuickChat.tsx says why).
   * `replaces` is an ended chat whose tab the new one takes: Start again.
   */
  const spawnable = useSpawnableAgents()
  // Where a quick chat runs when nothing picked it: the computer the last
  // agent started on, as New agent opens (machineToOpen; owner, 2026-12-23 —
  // a quick chat opened on a Windows PC whose user works on a linked station).
  const quickMachines = useMemo(() => machineList ?? [], [machineList])
  const localProjectCount = useMemo(() => model.projects.filter((n) => n.project.root).length, [model.projects])
  const quickTarget = useCallback(() => machineToOpen(quickMachines, readMachine(), localProjectCount), [quickMachines, localProjectCount])
  const startQuickChat = useCallback(async (choice: QuickChoice, replaces?: string): Promise<boolean> => {
    const on = choice.machine && quickMachines.some((m) => m.id === choice.machine) ? choice.machine : ''
    if (on) {
      const name = quickMachines.find((m) => m.id === on)?.name ?? on
      try {
        const { session_id } = await far<{ session_id: string }>(on, '/v1/agents', { method: 'POST', body: JSON.stringify(quickChatRequest(choice)) })
        rememberQuickChoice(choice)
        if (choice.prompt && recordsPrompts(choice.agent)) rememberFirstMessage(session_id, choice.prompt)
        writeMachine(on)
        watchStart({ machine: on, name, sessionId: session_id })
        // A chat opens on the conversation, wherever it runs: a linked
        // computer's tab opens on its terminal unless told (2026-12-23: the
        // first chat on a station opened as a terminal, "the chat is gone").
        const key = remoteKey(on, session_id)
        rememberView(key, 'chat')
        setViews((cur) => ({ ...cur, [key]: 'chat' }))
        openRemote(on, session_id, 'Quick chat')
        return true
      } catch (e) {
        if (isBypassConsentError(e)) { setSheet({ kind: 'quick-chat', consent: true, machine: on }); return false }
        setToast(`Could not start a quick chat on ${name}: ${remoteStartError(e, name)}`)
      }
      return false
    }
    try {
      const { session_id } = await api.spawn(quickChatRequest(choice))
      rememberQuickChoice(choice)
      if (quickMachines.length > 0) writeMachine('')
      rememberStartedChat(session_id, { agent: choice.agent, model: choice.model, label: quickChoiceLabel(choice) })
      if (choice.prompt && recordsPrompts(choice.agent)) rememberFirstMessage(session_id, choice.prompt)
      if (replaces) {
        dispatch({ type: 'replace-session', sessionId: replaces, target: { kind: 'session', sessionId: session_id }, title: 'Quick chat' })
        setEndedChats((cur) => { const next = new Set(cur); next.delete(replaces); return next })
      } else {
        openTab({ kind: 'session', sessionId: session_id }, OTHER_FOLDERS_ID, 'Quick chat')
      }
      refresh()
      return true
    } catch (e) {
      // New sessions here start in Bypass and its one-time warning was not
      // accepted on this computer (accepted on a linked one, say): the
      // chooser shows the warning with Accept and start, as New agent does,
      // rather than a toast telling the user to go elsewhere (22.12: a
      // Windows user who had accepted it on her Linux station).
      if (isBypassConsentError(e) && !isPairedDevice()) { setSheet({ kind: 'quick-chat', consent: true }); return false }
      setToast(`Could not start a quick chat: ${errText(e)}`)
    }
    return false
  }, [openTab, refresh, quickMachines, openRemote])
  const onQuickChatChooser = useCallback(() => setSheet({ kind: 'quick-chat' }), [])
  /**
   * Quick chat in one keystroke (ADR-071; owner, 2026-10-16, translated:
   * "one button and a chat starts at once; at most a model choice"): the
   * sidebar's Quick chat and ⌥⌘N start one on the vendor and model picked
   * last, and its tab opens on the conversation, not on a terminal — which
   * is what the chooser of 2026-10-12 was answering ("a terminal, without
   * being asked with whom"). The chat's own header names the model; the
   * chooser stays as *Quick chat with…* in the + menu and the palette.
   */
  /** The agents a quick chat started here may run on. The list read at the
   *  start can still be on its way, or older than an install, so an empty one
   *  is asked again; with none installed the chooser opens, which says how to
   *  install one, instead of a start that can only fail. */
  const agentsForChat = useCallback(async (on: string): Promise<SpawnAgent[] | null> => {
    if (on || spawnable.length > 0) return spawnable
    const now = await agentsHere()
    if (now?.length === 0) { setSheet({ kind: 'quick-chat' }); return null }
    return now ?? []
  }, [spawnable])
  const onQuickChatNow = useCallback(async () => {
    const on = quickTarget().id
    const agents = await agentsForChat(on)
    if (agents) void startQuickChat({ ...rememberedQuickChoice(agents), ...(on ? { machine: on } : {}) })
  }, [startQuickChat, agentsForChat, quickTarget])
  useEffect(() => { quickChatRef.current = onQuickChatNow }, [onQuickChatNow])
  // The one box's task as the chat's first message, where Quick chat starts.
  const onFirstChat = useCallback(async (prompt: string) => {
    const on = quickTarget().id
    const agents = await agentsForChat(on)
    if (!agents) return false
    return startQuickChat({ ...rememberedQuickChoice(agents), prompt, ...(on ? { machine: on } : {}) })
  }, [startQuickChat, agentsForChat, quickTarget])
  useEffect(() => { startChatRef.current = onFirstChat }, [onFirstChat])
  // What a quick chat's pane shows around its terminal (components/QuickChatPane.tsx).
  const [hintOff, setHintOff] = useState(hintDismissed)
  const onChatHintDismiss = useCallback(() => { dismissHint(); setHintOff(true) }, [])
  const chatPanesNow = new Map<string, ChatPane>()
  for (const t of ws.tabs) {
    for (const l of leaves(t.root)) {
      if (l.target.kind !== 'session') continue
      const id = l.target.sessionId
      const s = sessionsById.get(id)
      if (!isQuickChat(s) && !startedChat(id)) continue
      const ended = endedChats.has(id) || s?.status === 'ended'
      chatPanesNow.set(id, { ended, ...(hintOff ? {} : { hint: quickChatHint(s ?? { session_id: id }, keys('⌘W')) }) })
    }
  }
  // The same map until what it says changes: the terminal stack is memoised,
  // and the session list answers several times a second.
  const chatKey = JSON.stringify([...chatPanesNow])
  const chatPanesRef = useRef<{ key: string; map: ReadonlyMap<string, ChatPane> }>({ key: '', map: new Map() })
  if (chatPanesRef.current.key !== chatKey) chatPanesRef.current = { key: chatKey, map: chatPanesNow }
  const chatPanes = chatPanesRef.current.map
  /** An ended chat's Start again: the agent and model it was started on, else the last ones picked. */
  const onChatRestart = useCallback((sessionId: string) => {
    const was = startedChat(sessionId)
    const s = sessionsById.get(sessionId)
    const agent = (was?.agent ?? s?.agent ?? 'claude') as QuickChoice['agent']
    // The model it ran on only while the catalog still offers it (availableChoice).
    void startQuickChat(was ? availableChoice({ agent, model: was.model }, knownCatalogEntry(agent)) : { ...rememberedQuickChoice(spawnable), agent }, sessionId)
  }, [sessionsById, startQuickChat, spawnable])
  // The strip's + menu (components/NewMenu.tsx): what opens a tab, with its key.
  const fileScopeRef = useRef<{ projectId: string; worktree: string; title: string } | undefined>(undefined)
  const newItems = useMemo(() => [
    { id: 'agent', label: 'New agent', hint: keys('⇧⌘N'), icon: <PlusIcon size={13} />, run: () => onNewAgent() },
    { id: 'quick-chat', label: 'Quick chat', hint: keys('⌥⌘N'), icon: <ChatIcon size={13} />, run: onQuickChatNow },
    { id: 'quick-chat-with', label: 'Quick chat with…', icon: <ChatIcon size={13} />, run: onQuickChatChooser },
    { id: 'shell', label: 'New terminal', hint: keys('⌘T'), icon: <TerminalIcon size={13} />, run: () => onNewShell() },
    { id: 'saved', label: 'Run saved…', icon: <SparkIcon size={13} />, run: () => setSheet({ kind: 'saved' }) },
    { id: 'file', label: 'Open file…', icon: <FileIcon size={13} />, run: () => { const f = fileScopeRef.current; if (f) setSheet({ kind: 'files', ...f }); else setToast('Open a project first: files are opened from one.') } },
    ...(browserEnabled ? [{ id: 'browser', label: 'New browser tab', icon: <GlobeIcon size={13} />, run: () => openPage() }] : []),
    { id: 'project', label: 'Add project', hint: keys('⌘O'), icon: <FolderPlusIcon size={13} />, run: onAddProject },
  ], [onNewAgent, onQuickChatNow, onQuickChatChooser, onNewShell, onAddProject, browserEnabled, openPage])
  const onSettings = useCallback(() => { location.hash = '#/settings' }, [])
  // The sidebar's "phone" shows the pairing code at once; "Telegram" only
  // scrolls (owner, 2026-10-13).
  const onSettingsSection = useCallback((section: SettingsSection) => openSettingsSection(section, { showCode: section === 'phone' }), [])

  /**
   * One prompt, N attempts (ADR-052). Each attempt opens in a tab, in order,
   * and the first comes to the front; Compare is a click away in ⌘K and the
   * inspector. An attempt that did not start is said, beside the ones that did.
   */
  const onAttempts = useCallback((ids: string[], projectId: string, title: string, error?: string) => {
    ids.forEach((id, i) => openTab({ kind: 'session', sessionId: id }, projectId, `attempt ${i + 1}/${ids.length} · ${title}`))
    if (ids[0]) openTab({ kind: 'session', sessionId: ids[0] }, projectId, `attempt 1/${ids.length} · ${title}`)
    refresh()
    setToast(error
      ? `${ids.length} attempts started; ${error}`
      : `${ids.length} attempts started, one copy each. Compare them from ${keys('⌘K')} or the inspector.`)
  }, [openTab, refresh])
  /** The comparison of a session's group of attempts. */
  const onCompare = useCallback((s: SessionSummary) => {
    if (!s.attempt_group) return
    setChangesView(null)
    setCompare({ group: s.attempt_group, title: sessionTitle({ ...s, attempts: 0 }) })
    showWorkspace()
  }, [showWorkspace])
  /** The project and worktree a session runs in, from the sidebar's model. */
  const placeOf = useCallback((id: string): { node: ProjectNode; w: WorktreeNode } | undefined => {
    for (const node of model.projects) {
      const w = node.worktrees.find((x) => x.sessions.some((y) => y.session.session_id === id))
      if (w) return { node, w }
    }
    return undefined
  }, [model.projects])

  /**
   * Saved prompts and commands (ADR-051). A prompt goes to the session in
   * front when Caprock started it and it runs — typed as the message field
   * types, then Enter; otherwise New agent opens with it as the first
   * message, never into a session Caprock did not start (rule 7). A command
   * runs in a new shell tab in the folder in front: the focused session's
   * worktree, else the project's root.
   */
  const saved = useSavedPrompts()
  // Asked again as a list of them opens: one may have been saved in another window.
  useEffect(() => { if (sheet?.kind === 'saved' || sheet?.kind === 'palette') void reloadSaved() }, [sheet?.kind])
  const runSaved = useCallback(async (v: SavedPrompt) => {
    const s = workspaceShown ? focusedSession : undefined
    const pid = current?.projectId ?? activeProjectId
    if (v.kind === 'command') {
      const cwd = s?.cwd || projectsById.get(pid)?.root
      if (!cwd) { setToast(`Open a project first: “${v.name}” runs in one.`); return }
      try {
        const shell = await projectsApi.startShell({ cwd, cols: 120, rows: 32, type: v.text, run: true })
        openTab({ kind: 'shell', sessionId: shell.id }, pid, 'shell')
        refresh()
      } catch (e) {
        setToast(`Could not run “${v.name}”: ${errText(e)}`)
      }
      return
    }
    if (s && s.owned && s.kind !== 'shell' && s.status !== 'ended' && !s.detached) {
      try {
        await sendPrompt(s.session_id, v.text)
        setToast(`Sent “${v.name}” to ${sessionTitle(s)}.`)
      } catch (e) {
        setToast(`“${v.name}” was not sent: ${errText(e)}`)
      }
      return
    }
    setSheet({ kind: 'agent', projectId: pid, prompt: v.text })
  }, [workspaceShown, focusedSession, current?.projectId, activeProjectId, projectsById, openTab, refresh])
  const savedItems = useMemo<PaletteItem[]>(() => {
    const scope = savedFor(saved.items, { dir: workspaceShown ? focusedSession?.cwd : undefined, projectId: current?.projectId ?? activeProjectId })
    return scope.map((v) => ({
      id: `saved-${v.id}`,
      group: 'Saved' as const,
      label: v.name,
      detail: v.kind === 'command' ? `run: ${v.text}` : v.text.replace(/\s+/g, ' '),
      icon: v.kind === 'command' ? <TerminalIcon size={14} /> : <ChatIcon size={14} />,
      run: () => { void runSaved(v) },
    }))
  }, [saved.items, workspaceShown, focusedSession?.cwd, current?.projectId, activeProjectId, runSaved])
  const manageSaved = useMemo<PaletteItem>(() => ({
    id: 'a-saved-manage', group: 'Actions', label: 'Add or edit saved prompts and commands', detail: 'Settings', icon: <SettingsIcon size={14} />, run: () => openSettings(SAVED_SECTION_ID),
  }), [])
  const onPaneStatus = useCallback((sessionId: string, s: PaneStatus) => setPaneStatus((cur) => ({ ...cur, [sessionId]: s })), [])
  const onFocusPane = useCallback((tabId: string, paneId: string) => dispatch({ type: 'focus-pane', tabId, paneId }), [])
  const stopShells = useCallback((stop: readonly ClosingShell[]) => {
    if (stop.length === 0) return
    void Promise.all(stop.map((sh) => api.signal(sh.sessionId, 'kill').catch((e) => setToast(`Could not stop the shell: ${errText(e)}`))))
      .then(() => refresh())
  }, [refresh])
  /**
   * End the quick chats and agents whose tab closed: `end`, a SIGTERM first,
   * so Claude Code writes its transcript and the conversation can be
   * continued (--resume); killed only if it will not stop. Never asked twice.
   */
  const stopChats = useCallback((ids: readonly string[]) => {
    if (ids.length === 0) return
    for (const id of ids) markEnding(id)
    void Promise.all(ids.map((id) => api.signal(id, 'end').catch((e) => setToast(`Could not stop the session: ${errText(e)}`))))
      .then(() => refresh())
  }, [refresh])
  /** Puts the agent conversations a closing tab or pane shows on the sidebar's Recently closed (lib/recentlyClosed.ts). */
  const noteClosed = useCallback((tabId: string, paneId?: string) => {
    const { tabs, sessionsById, labels } = closeCtx.current
    const tab = tabs.find((t) => t.id === tabId)
    // A whole tab remembers its place in the strip; a pane of a split reopens as a tab beside where the split is.
    if (tab) recordClosed(closedEntries(tab, paneId, sessionsById, labels.get(tabId)?.title ?? tab.title, sessionTitle, Date.now(), tabs.indexOf(tab) + (paneId ? 1 : 0)))
  }, [])
  const finishClose = useCallback((tabId: string, paneId: string | undefined, stop: readonly ClosingShell[], chats: readonly string[] = []) => {
    noteClosed(tabId, paneId)
    dispatch(paneId ? { type: 'close-pane', tabId, paneId } : { type: 'close', tabId })
    stopShells(stop)
    stopChats(chats)
  }, [noteClosed, stopShells, stopChats])
  // What requestClose reads, kept current without making it, and so every
  // close button, a new function on each poll.
  const closeCtx = useRef({ tabs: ws.tabs, sessionsById, sessions: data.sessions, labels, model, endedChats, permissions: data.permissions })
  closeCtx.current = { tabs: ws.tabs, sessionsById, sessions: data.sessions, labels, model, endedChats, permissions: data.permissions }
  /**
   * A session somebody ended on purpose somewhere else — End on a phone, in
   * another window (owner, 2026-12-03) — closes its pane here, the whole tab
   * when it is the tab's only pane: what ending it from this window does
   * (closing its tab, a Home row's End). It goes on Recently closed and a
   * toast says the conversation is saved (lib/endedTabs.ts).
   */
  const closeEndedTab = useCallback((sessionId: string) => {
    const { tabs, sessionsById, labels } = closeCtx.current
    const tab = tabs.find((t) => leaves(t.root).some((l) => l.target.sessionId === sessionId))
    const leaf = tab && leaves(tab.root).find((l) => l.target.sessionId === sessionId)
    if (!tab || !leaf) return
    const s = sessionsById.get(sessionId)
    const title = (s && sessionTitle(s)) || labels.get(tab.id)?.title || tab.title
    const whole = leaves(tab.root).length === 1
    noteClosed(tab.id, whole ? undefined : leaf.id)
    dispatch(whole ? { type: 'close', tabId: tab.id } : { type: 'close-pane', tabId: tab.id, paneId: leaf.id })
    setToast(endedElsewhereToast(title))
  }, [noteClosed])
  closeEndedRef.current = closeEndedTab
  /**
   * A terminal tab out of sight lets its socket go (TerminalPane
   * HIDDEN_DISCONNECT_MS) and never hears its session end: it went on looking
   * live and, opened, showed a connection error. The session list says it
   * ended; the tab is settled from how (lib/endedTabs.ts), once per end.
   */
  const watchedEnds = useRef(new Set<string>())
  useEffect(() => {
    const ended = endedTabSessions(ws.tabs, sessionsById)
    for (const id of [...watchedEnds.current]) if (!ended.includes(id)) watchedEnds.current.delete(id)
    for (const id of ended) {
      if (watchedEnds.current.has(id) || settlingRef.current.has(id)) continue
      watchedEnds.current.add(id)
      const s = sessionsById.get(id)
      if (isQuickChat(s) || startedChat(id)) { setEndedChats((cur) => (cur.has(id) ? cur : new Set(cur).add(id))); continue }
      if (s?.kind === 'shell') { dispatch({ type: 'drop-session', sessionId: id }); continue }
      void api.agentExitQuiet(id).catch(() => null).then((rep) => {
        // The pane heard the exit meanwhile and settles it itself.
        if (settlingRef.current.has(id)) return
        switch (endedTabAction(rep)) {
          case 'close': closeEndedTab(id); break
          case 'unexpected': void onPaneExit(id, true); break
          case 'observe': onPaneGone(id); break
          case 'wait': break
        }
      })
    }
  }, [ws.tabs, sessionsById, closeEndedTab, onPaneExit, onPaneGone])
  /**
   * An agent conversation that had a tab here, or that this window asked to
   * end (■, Stop…, End on a Home row), goes on Recently closed once it ends
   * (lib/recentlyClosed.ts `endedSince`; owner, 2026-12-08 and 2026-12-16):
   * /exit, Caprock's idle end, another terminal closing it. A session that
   * never had a tab — a timer's run, a headless job — never does. What a
   * tab's close already wrote stays as it is (`recordMissing`). The first
   * poll only takes note.
   */
  useRecentlyEnded(model.projects, sessionsById, data.loaded)
  /** The daemon's shells now, id to program; the last poll's when it cannot answer. */
  const liveNow = useCallback(async () => {
    try {
      return liveShells(await projectsApi.shells())
    } catch {
      return liveShells(closeCtx.current.sessions.filter((s) => s.kind === 'shell').map((s) => ({ id: s.session_id, program: s.program })))
    }
  }, [])
  /** The shells' half of a close, once the quick chats' is decided: `chats` end with the tab. */
  const closeShells = useCallback(async (tabId: string, paneId: string | undefined, chats: readonly string[]) => {
    const { tabs, sessionsById, labels } = closeCtx.current
    const tab = tabs.find((t) => t.id === tabId)
    if (!tab) return
    const panes = paneId ? leaves(tab.root).filter((l) => l.id === paneId) : leaves(tab.root)
    if (!panes.some((l) => isShellLeaf(l, sessionsById))) { finishClose(tabId, paneId, [], chats); return }
    const plan = planClose(tab, paneId, sessionsById, await liveNow(), labels.get(tabId)?.shellName)
    if (plan.busy.length === 0) finishClose(tabId, paneId, plan.stop, chats)
    else setClosing({ kind: 'tab', tabId, paneId, plan, chats })
  }, [finishClose, liveNow])
  /** Closes the tab and ends `ended` of its agents, saying the conversation is kept. */
  const closeEnding = useCallback(async (tabId: string, paneId: string | undefined, chats: readonly string[], ended: readonly string[]) => {
    await closeShells(tabId, paneId, [...chats, ...ended])
    if (ended.length > 0) setToast(AGENT_SAVED_TOAST)
  }, [closeShells])
  /** Ends the chosen agents with their tab (*End the agent* in Settings): one more question when any is still answering. */
  const endAgents = useCallback((tabId: string, paneId: string | undefined, chats: readonly string[], agents: AgentClosePlan) => {
    if (agents.busy.length > 0) setClosing({ kind: 'agent-busy', tabId, paneId, chats, agents })
    else void closeEnding(tabId, paneId, chats, agents.all)
  }, [closeEnding])
  /**
   * The agents' half of a close, once the quick chats' is decided
   * (lib/agentClose.ts). One decision at most (owner, 2026-10-15,
   * translated: "I never understand whether data is kept and which button
   * to pick — one button"): an agent Caprock started that is idle ends with
   * its tab, no question, and a toast says the conversation is saved; one
   * working or waiting on you gets one sentence and two equal buttons,
   * *Keep it running* (focused) and *Stop it* (owner, 2026-10-17).
   * Settings → Agents → Closing a tab can make it always keep or always end, or,
   * with *Always ask before closing an agent's tab*, put the same question
   * to an idle agent too (Keep then keeps all of them). An agent another
   * terminal started only loses its tab (rule 7).
   */
  const closeAgents = useCallback(async (tabId: string, paneId: string | undefined, chats: readonly string[]) => {
    const { tabs, sessionsById, endedChats, labels, permissions } = closeCtx.current
    const tab = tabs.find((t) => t.id === tabId)
    if (!tab) return
    const agents = planAgentClose(tab, paneId, sessionsById, (s) => endedChats.has(s.session_id) || isQuickChat(s) || !!startedChat(s.session_id), (id) => permissions.has(id))
    const how = agents.all.length > 0 ? loadAgentClose() : 'keep'
    if (how === 'keep') { await closeShells(tabId, paneId, chats); return }
    if (how === 'end') { endAgents(tabId, paneId, chats, agents); return }
    const title = labels.get(tabId)?.title ?? tab.title
    if (agents.active.length === 0) {
      if (!loadAlwaysAsk()) { await closeEnding(tabId, paneId, chats, agents.all); return }
      // All idle and Settings says always ask: the same question, about every one.
      setClosing({ kind: 'agent', tabId, paneId, chats, agents: { ...agents, active: agents.all }, title, idle: true })
      return
    }
    setClosing({ kind: 'agent', tabId, paneId, chats, agents, title })
  }, [closeShells, closeEnding, endAgents])
  /**
   * Close a tab, or one pane of it (.ai/21-app.md § Shell tabs, § Quick
   * chat). An agent Caprock started is asked about (closeAgents): *Close
   * tab*, the default, leaves it running; *Close and end the agent* stops it.
   * One another terminal started runs on, never signalled. A quick
   * chat Caprock started has nothing to come back to and ends with its
   * tab (idle at once; still answering, after one question). A shell is
   * closed for real, as in any terminal app: idle, it ends with its tab;
   * running a program, it asks first. The daemon's shell list is read at this
   * moment, so the answer is about now, not the last poll; only shells on
   * that list and chats Caprock owns are ever stopped (rule 7).
   */
  const requestClose = useCallback(async (tabId: string, paneId?: string) => {
    const { tabs, sessionsById, endedChats } = closeCtx.current
    const tab = tabs.find((t) => t.id === tabId)
    if (!tab) return
    // A browser tab has nothing running to ask about: it goes with its page.
    if (isPageTab(tab)) { dispatch({ type: 'close', tabId }); return }
    // Nor has a session on another computer: it runs on there, as it would
    // with its page closed (rule 7 there is that computer's daemon's). It
    // goes on Recently closed as one of this machine's does.
    if (isRemoteTab(tab)) { noteClosed(tabId); dispatch({ type: 'close', tabId }); return }
    // Nor has a phone preview beside a terminal.
    if (paneId && leaves(tab.root).some((l) => l.id === paneId && l.target.kind === 'page')) { dispatch({ type: 'close-pane', tabId, paneId }); return }
    // A chat whose agent already exited (its tab says so) has nothing to stop.
    const chat = planChatClose(tab, paneId, sessionsById, ...chatTests(endedChats))
    if (chat.busy.length > 0) { setClosing({ kind: 'chat', tabId, paneId, chat }); return }
    await closeAgents(tabId, paneId, chat.stop)
  }, [closeAgents, noteClosed])
  /**
   * *Close project* ends the project's shells too, tab or no tab, the way a
   * shell's tab does: idle ones without asking, busy ones after one question
   * listing them all. Its agents are not touched. The sidebar then closes
   * the tabs and decides whether to hide the project.
   */
  const onStopProjectShells = useCallback(async (projectId: string): Promise<ProjectShellsOutcome> => {
    const { tabs, labels, model } = closeCtx.current
    const node = model.projects.find((n) => n.project.id === projectId)
    const ids = (node?.worktrees ?? []).flatMap((w) => w.sessions).filter((x) => x.isShell && x.session.status !== 'ended').map((x) => x.session.session_id)
    if (!node || ids.length === 0) return { cancelled: false, stopped: 0 }
    const plan = planProjectClose(ids, await liveNow(), shellNames(tabs, labels), closeCtx.current.sessionsById)
    if (plan.busy.length === 0) {
      stopShells(plan.stop)
      return { cancelled: false, stopped: plan.stop.length }
    }
    return new Promise((resolve) => setClosing({ kind: 'project', name: node.project.name, plan, resolve }))
  }, [liveNow, stopShells])
  const onClosePane = useCallback((tabId: string, paneId: string) => { void requestClose(tabId, paneId) }, [requestClose])
  /** A tab's ×, in the strip and in the sidebar alike. */
  const onCloseTab = useCallback((tabId: string) => { void requestClose(tabId) }, [requestClose])
  /**
   * A Recently closed row, or ⇧⌘T for the newest (lib/recentlyClosed.ts
   * reopenPlan): its tab again while its process runs — read-only when
   * another terminal started it (rule 7) — else the conversation continued
   * with --resume under its own id, as *Continue here* does. Dropped from the
   * list once reopened; put back if continuing fails.
   */
  const reopenClosed = useCallback((entry: ClosedTab) => {
    const { tabs, sessionsById } = closeCtx.current
    const s = sessionsById.get(entry.sessionId)
    const open = tabs.find((t) => leaves(t.root).some((l) => l.target.sessionId === entry.sessionId))
    // Ended unexpectedly, and its shell still says so: resumed in that tab.
    const shell = tabs.flatMap((t) => leaves(t.root)).find((l) => l.target.kind === 'shell' && l.target.ended?.sessionId === entry.sessionId)
    if (shell?.target.ended && !open) { void resumeEnded(shell.target.sessionId, shell.target.ended); return }
    forgetClosed(entry.sessionId)
    // A session on another computer: its tab again, which offers Continue
    // there once it has ended (components/MachineTab.tsx).
    if (entry.machine && entry.remote) {
      if (open) onActivateTab(open.id)
      else openRemote(entry.machine, entry.remote, entry.title)
      return
    }
    const go = (plan: ReturnType<typeof reopenPlan>) => {
      if (plan.do === 'tab') { onActivateTab(open!.id); return }
      if (plan.do === 'open') { openSession(plan.session, entry.projectId, entry.at); return }
      if (plan.do === 'page') { goHash(`#/session/${encodeURIComponent(entry.sessionId)}`); return }
      const req: SpawnRequest = { cwd: plan.cwd, resume: entry.sessionId, fork: false, ...(plan.permissionMode ? { permission_mode: plan.permissionMode } : {}) }
      api.spawn(req)
        .then((res) => { openTab({ kind: 'session', sessionId: res.session_id }, entry.projectId, entry.title, entry.at); refresh() })
        // Refused after all: its conversation, read-only, says why (ObservePane).
        .catch((e) => { openTab({ kind: 'observe', sessionId: entry.sessionId }, entry.projectId, entry.title, entry.at); setToast(`Could not continue “${entry.title}”: ${errText(e)}`) })
    }
    const plan = reopenPlan(entry, s, !!open)
    // Nothing yet said it can be continued: ask its page first, so one with
    // no transcript opens read-only instead of a start the daemon refuses.
    if (plan.do === 'resume' && !plan.checked) {
      api.session(entry.sessionId)
        .then((d) => go(reopenPlan(entry, d, false)))
        .catch(() => go({ do: 'page' }))
      return
    }
    go(plan)
  }, [onActivateTab, openSession, goHash, openTab, refresh, resumeEnded, openRemote])
  /**
   * A row with no tab: opened as a tab (openSession) — unless Caprock ended it
   * for sitting idle (lib/idleEnd.ts), when the click continues it the way a
   * Recently closed row does.
   */
  const openLiveRow = useCallback((s: SessionSummary, projectId: string) => {
    if (!idleEnded(s)) { openSession(s, projectId); return }
    reopenClosed({ sessionId: s.session_id, title: sessionTitle(s), projectId, ...(s.cwd ? { cwd: s.cwd } : {}), closedAt: Date.now() })
  }, [openSession, reopenClosed])
  const reopenLastClosed = useCallback(() => {
    const open = new Set(closeCtx.current.tabs.flatMap((t) => leaves(t.root).map((l) => l.target.sessionId)))
    const last = shownClosed(loadRecentlyClosed(), open, 1)[0]
    if (last) reopenClosed(last)
    else setToast('No closed tab to reopen.')
  }, [reopenClosed])
  const onResizePanes = useCallback((tabId: string, splitId: string, sizes: number[]) => dispatch({ type: 'resize', tabId, splitId, sizes }), [])

  // ⌘W closes the focused pane of a split tab, else the tab.
  const detach = useCallback(() => {
    if (!current) return
    void requestClose(current.id, current.root.type === 'split' ? focusedLeaf(current).id : undefined)
  }, [current, requestClose])
  /** A new shell beside the focused pane, in the same folder, as a terminal's split does. */
  const splitShell = useCallback((direction: 'row' | 'column') => {
    if (!current) { onNewShell(); return }
    const cwd = focusedSession?.cwd || undefined
    void newShell(current.projectId, cwd, direction)
  }, [current, focusedSession, newShell, onNewShell])

  // ⇧⌘G opens the diff of the session in front; what that is is known further
  // down (focusedWorktree), so it is reached through a ref set there.
  const openChangesRef = useRef<(() => void) | undefined>(undefined)
  // ⌘P: the Pipeline page, and from it back — set further down, where both
  // are known (openPipeline, pipelineBack). ⇧⌘W the same for Work.
  const expandRef = useRef<(() => void) | undefined>(undefined)
  const workRef = useRef<(() => void) | undefined>(undefined)
  const jarvisRef = useRef<(() => void) | undefined>(undefined)
  // ⌘W with the Pipeline tab in front closes it as its × does (closePipeline, further down).
  const closePipelineRef = useRef<(() => void) | undefined>(undefined)
  // ⇧⌘X: the Files tab of the project in front, its right panel on the
  // focused session's worktree — known further down (focusedWorktree).
  const filesRef = useRef<(() => void) | undefined>(undefined)
  const run = useCallback((c: AppCommand) => {
    switch (c.kind) {
      // In the folder of the session in front — its worktree, not the project's root.
      case 'new-shell': if (workspaceShown && current) onNewShell(current.projectId, focusedSession?.cwd || undefined); else onNewShell(); break
      case 'new-agent': onNewAgent(); break
      case 'quick-chat': onQuickChatNow(); break
      case 'brain-capture': openBrainCapture(); break
      case 'add-project': onAddProject(); break
      case 'detach-tab': if (workspaceShown) detach(); else closePipelineRef.current?.(); break
      case 'palette': onPalette(); break
      case 'inspector': setPrefs((p) => ({ ...p, inspector: !p.inspector })); showWorkspace(); break
      case 'sidebar': setPrefs((p) => ({ ...p, sidebar: !p.sidebar })); break
      case 'pipeline':
        expandRef.current?.()
        break
      case 'work':
        workRef.current?.()
        break
      case 'jarvis':
        jarvisRef.current?.()
        break
      // The picker at the foot of the sidebar (SidebarFooter's ThemeButton):
      // the sidebar is shown first when it was hidden, so the picker has
      // somewhere to open from.
      case 'theme':
        if (!prefs.sidebar) {
          setPrefs((p) => ({ ...p, sidebar: true }))
          window.setTimeout(() => window.dispatchEvent(new Event(THEME_MENU_EVENT)), 0)
        } else window.dispatchEvent(new Event(THEME_MENU_EVENT))
        break
      case 'reopen-tab': reopenLastClosed(); break
      case 'files': filesRef.current?.(); break
      // ⇧⌘Space: a letter on every open tab; again, they go (lib/tabjump.ts).
      case 'jump-tabs':
        if (jumpMode().on) stopJump()
        else if (jumpCodes.size === 0) setToast('No tabs open to jump to.')
        else startJump(jumpCodes)
        break
      case 'changes':
        if (openChangesRef.current) openChangesRef.current()
        else setToast('Changes shows a git project’s diff: bring a session in one to the front.')
        break
      // From a terminal or the Pipeline tab to the dashboard, where it was left;
      // there, to Home at its top; from Home at its top, back to the terminals.
      case 'dashboard':
        if (dashboardShown && isHomeHash(location.hash) && (dashScroll.current?.scrollTop ?? 0) < 4) goHash(APP_ROUTE)
        else onDashboard()
        break
      case 'next-tab': stepTab(1); break
      case 'prev-tab': stepTab(-1); break
      case 'tab': focusTab(c.index); break
      case 'step-tab': stepTab(c.delta); break
      case 'session': stepSession(c.delta); break
      case 'split': if (workspaceShown) splitShell(c.direction); break
      case 'next-pane': dispatch({ type: 'cycle-pane', delta: 1 }); break
      case 'prev-pane': dispatch({ type: 'cycle-pane', delta: -1 }); break
      case 'next-waiting': jumpToWaiting(); break
      // ⌘F finds in the terminal in front; with Settings in front, in its
      // search field (SettingsSearch). Other dashboard pages have no find.
      case 'find':
        if (workspaceShown) window.dispatchEvent(new Event(FIND_EVENT))
        else if (parseHash(location.hash).name === 'settings') window.dispatchEvent(new Event(SETTINGS_FIND_EVENT))
        break
      case 'settings': onSettings(); break
      case 'feedback': setFeedbackAt(currentScreen(location.hash, true)); break
      // A private module's screen on the dashboard (ADR-076, ModuleButtons).
      case 'module': { const m = moduleAt(c.index); if (m) onRoute(`#/x/${m.id}`); break }
      case 'zoom': stepUiScale(c.step); break
      // Every open terminal and chat field at once, and remembered (lib/termprefs).
      case 'input-highlight': {
        const on = toggleInputHighlight()
        const k = keys(INPUT_HIGHLIGHT_KEY)
        setToast(on ? `Input highlight on · ${k} hides it` : `Input highlight off · ${k} to turn back on`)
        break
      }
    }
  }, [onNewShell, onNewAgent, onQuickChatNow, onAddProject, workspaceShown, detach, onPalette, showWorkspace, onDashboard, splitShell, jumpToWaiting, current, focusedSession?.cwd, onSettings, frontIsAgent, focusTab, stepTab, stepSession, dashboardShown, goHash, prefs.sidebar, reopenLastClosed, jumpCodes])

  // The app's keys, before anything else on the page sees them. The terminal
  // already lets them through (xtermInput), and they are never its keys.
  //
  // A layout effect, so the listener is swapped in the same commit that paints
  // new state. As a passive effect it ran a beat after the paint, and a key
  // pressed in that beat acted on the state before it: ⌘J with the waiting
  // session already in the sidebar said "Nothing is waiting on you", and ⌘T
  // with a project on screen asked to add one. A busy main thread (a terminal
  // streaming) widens the beat.
  useLayoutEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.type !== 'keydown') return
      // While the jump letters are shown every key is theirs first, and a
      // letter never reaches the terminal (lib/tabjump.ts jumpStep).
      const jm = jumpMode()
      if (jm.on) {
        const own = matchAppShortcut(e, isMac)?.kind === 'jump-tabs'
        // The chord held down repeats: still the press that showed them.
        if (own && e.repeat) { e.preventDefault(); e.stopPropagation(); return }
        const step = jumpStep(e, jm.typed, jm.codes, own)
        if (step.kind === 'ignore') return
        if (step.kind !== 'cancel' || !step.pass) {
          e.preventDefault()
          e.stopPropagation()
        }
        if (step.kind === 'narrow') { narrowJump(step.typed); return }
        stopJump()
        if (step.kind === 'focus') { onActivateTab(step.tabId); return }
        if (!step.pass) return
      }
      const c = matchAppShortcut(e, isMac)
      if (!c) return
      // Held down, only the digits and the arrow chords repeat.
      if (e.repeat && c.kind !== 'tab' && !isArrowCommand(c)) return
      // In a text field the arrow chords select by word and line there
      // (Alt+Shift+← off macOS): the field keeps them. The terminal's own
      // textarea is not a text field here.
      if (isArrowCommand(c) && isTextField(e.target)) return
      // In a browser ⌘+ and ⌘− are the browser's own zoom.
      if (c.kind === 'zoom' && !isTauri()) return
      // A sheet owns the keyboard, except to close itself or switch to the palette.
      if (sheet && c.kind !== 'palette') return
      e.preventDefault()
      e.stopPropagation()
      run(c)
    }
    // ⌘W in the desktop app on macOS: its menu's Close Tab holds the key
    // and tells the page, which closes as the tab's × does (the same
    // confirm for a running agent or shell). With a sheet up, as for the key.
    const onCloseTab = () => { if (!sheet) run({ kind: 'detach-tab' }) }
    window.addEventListener('keydown', onKey, true)
    window.addEventListener(CLOSE_TAB_EVENT, onCloseTab)
    return () => {
      window.removeEventListener('keydown', onKey, true)
      window.removeEventListener(CLOSE_TAB_EVENT, onCloseTab)
    }
  }, [isMac, run, sheet, onActivateTab])

  // The dashboard's "open the terminal" links land on a tab here instead.
  useEffect(() => {
    const r = parseHash(hash)
    if (r.name !== 'session' || r.tab !== 'terminal') return
    const s = sessionsById.get(r.id)
    if (!s || !s.owned || s.status === 'ended') return
    const node = model.projects.find((n) => n.worktrees.some((w) => w.sessions.some((x) => x.session.session_id === s.session_id)))
    openTab({ kind: s.kind === 'shell' ? 'shell' : 'session', sessionId: s.session_id }, node?.project.id ?? activeProjectId, sessionTitle(s))
  }, [hash, sessionsById, model.projects, activeProjectId, openTab])

  const openInEditor = useCallback((path: string, label: string, editor?: string, line?: number) => {
    api.openInEditor({ path, editor, line: line || undefined }).catch((e: unknown) => setToast(`Could not open ${label}: ${errText(e)}`))
  }, [])
  const onFolderMenu = useCallback((e: React.MouseEvent, path: string, label: string) => {
    if (!editors) return
    e.preventDefault()
    setFolderMenu({ x: e.clientX, y: e.clientY, path, label })
  }, [editors])
  const closeFolderMenu = useCallback(() => setFolderMenu(null), [])

  // The project menu (components/ProjectMenu.tsx).
  const tabCounts = useMemo(() => {
    const m = new Map<string, number>()
    for (const t of ws.tabs) m.set(t.projectId, (m.get(t.projectId) ?? 0) + 1)
    return m
  }, [ws.tabs])
  /**
   * Closes a project's tabs — its menu's *Close tabs*, its ×, Hide, Remove
   * from list. Agents and shells in them keep running (rule 7; the × ends
   * the shells first, onStopProjectShells). The quick chats Caprock started
   * end as with ⌘W (planTabsChatClose, owner 2026-10-20): idle ones at once;
   * ones still answering after one question, asked once the tabs are gone.
   */
  const onCloseProjectTabs = useCallback((projectId: string) => {
    const { tabs, sessionsById, endedChats } = closeCtx.current
    const chats = planTabsChatClose(tabs.filter((t) => t.projectId === projectId), sessionsById, ...chatTests(endedChats))
    setChangesView((cur) => (cur?.projectId === projectId ? null : cur))
    // Each agent conversation in them goes on Recently closed, as with ⌘W.
    for (const t of tabs) if (t.projectId === projectId) noteClosed(t.id)
    dispatch({ type: 'close-project', projectId })
    stopChats(chats.stop)
    if (chats.busy.length > 0) setClosing({ kind: 'chats', busy: chats.busy })
  }, [stopChats, noteClosed])
  const onOpenProjectInEditor = useCallback((path: string, label: string, editorId: string) => openInEditor(path, label, editorId), [openInEditor])
  const { archiveLocal } = data
  /** Unlists a project — the daemon's list, or this page's when it keeps none. Its files are never touched. */
  const onRemoveProject = useCallback(async (projectId: string) => {
    const p = projectsById.get(projectId)
    if (!p) return
    if (source === 'api') await projectsApi.unlist(projectId)
    else archiveLocal(p.root)
    onCloseProjectTabs(projectId)
    setToast(`${p.name} is off the list. Its files and sessions are untouched; Add project brings it back.`)
    refresh()
  }, [projectsById, source, archiveLocal, onCloseProjectTabs, refresh])
  /** *Clean up copies…* for a repository: its worktrees, what each would lose and its size. */
  const onCleanCopies = useCallback((projectId: string) => {
    const p = projectsById.get(projectId)
    if (p?.kind === 'repo') setSheet({ kind: 'copies', projectId, name: p.name })
  }, [projectsById])
  /** *Add a repository…* from a project's menu (ADR-077). */
  const onAddRepo = useCallback((projectId: string) => {
    if (projectsById.get(projectId)?.root) setSheet({ kind: 'add-repo', projectId })
  }, [projectsById])
  /** *Review* on the cleanup line: the copies sheet with the finished ones ticked. */
  const onReviewCopies = useCallback((projectId: string, preselect: string[]) => {
    const p = projectsById.get(projectId)
    if (p?.kind === 'repo') setSheet({ kind: 'copies', projectId, name: p.name, preselect })
  }, [projectsById])
  /** Copies were cleaned up: a tab on a session that ran in one closes
   * (nothing runs there: a copy with a live session is never finished). */
  const onCopiesRemoved = useCallback((paths: string[]) => {
    const inside = (cwd?: string) => !!cwd && paths.some((p) => cwd === p || cwd.startsWith(`${p}/`) || cwd.startsWith(`${p}\\`))
    for (const x of data.sessions) {
      if (openSessions.has(x.session_id) && inside(x.cwd)) dispatch({ type: 'drop-session', sessionId: x.session_id })
    }
  }, [data.sessions, openSessions])
  const onRoute = useCallback((h: string) => { location.hash = h }, [])

  // The worktree "Open file…" lists: the file tab's in front, else the
  // focused session's, else the shown project's main checkout.
  const fileScope = useMemo(() => {
    if (source !== 'api') return undefined
    const scope = (n: ProjectNode, w?: WorktreeNode) => {
      const t = changesTargetOf(n, w)
      return { projectId: t.projectId, worktree: t.worktree, title: t.title }
    }
    if (focused?.kind === 'file' && current) {
      const n = model.projects.find((x) => x.project.id === current.projectId)
      const wt = focused.worktree ?? ''
      if (n) return scope(n, wt ? n.worktrees.find((w) => !w.isMain && w.key === wt) : undefined)
    }
    if (focused) {
      for (const n of model.projects) {
        const w = n.worktrees.find((x) => x.sessions.some((y) => y.session.session_id === focused.sessionId))
        if (w) return scope(n, w)
      }
    }
    const n = model.projects.find((x) => x.project.id === activeProjectId)
    return n?.project.root ? scope(n) : undefined
  }, [source, focused, current, model.projects, activeProjectId])
  fileScopeRef.current = fileScope

  // Talks (ADR-110): one palette row per person linked, two actions to a Talk.
  const talkPeople = useApi(() => talksApi.people().catch(() => []), [], { live: false, intervalMs: 60_000, keepUnchanged: true }).data
  const paletteItems = useMemo<PaletteItem[]>(() => {
    const items: PaletteItem[] = model.inbox.map((i) => ({
      id: `w-${i.session.session_id}`,
      group: 'Waiting' as const,
      label: i.title,
      detail: `${i.projectName} · ${i.reason === 'permission' ? 'asks for permission' : 'your turn'}`,
      icon: <StatusDot dot="waiting" />,
      run: () => onOpenInbox(i),
    }))
    const split = current && current.root.type === 'split'
    items.push(
      { id: 'a-agent', group: 'Actions', label: 'New agent', hint: keys('⇧⌘N'), icon: <PlusIcon size={14} />, run: () => onNewAgent() },
      { id: 'a-agent-issue', group: 'Actions', label: 'New agent from issue…', detail: 'an open GitHub issue or pull request: its own copy, its text as the first message', icon: <BranchIcon size={14} />, run: () => setSheet({ kind: 'agent', projectId: activeProjectId, fromGitHub: true }) },
      { id: 'a-shell', group: 'Actions', label: 'New terminal', detail: 'a shell in the folder in front', hint: keys('⌘T'), icon: <TerminalIcon size={14} />, run: () => onNewShell() },
      { id: 'a-quick-chat', group: 'Actions', label: 'Quick chat', detail: 'starts at once on the agent and model used last', hint: keys('⌥⌘N'), icon: <ChatIcon size={14} />, run: onQuickChatNow },
      { id: 'a-quick-chat-with', group: 'Actions', label: 'Quick chat with…', detail: 'pick the agent and model; Enter starts the last one used', icon: <ChatIcon size={14} />, run: onQuickChatChooser },
      { id: 'a-talk', group: 'Actions', label: 'Talk with…', detail: 'your agent and someone else’s, talking for you two: invite, accept, people', icon: <ChatIcon size={14} />, run: () => goHash('#/talks') },
      ...(talkPeople ?? []).map((p) => ({ id: `a-talk-${p.id}`, group: 'Actions' as const, label: `Talk with ${p.name || 'them'}`, detail: `a new Talk: ${p.status === 'online' ? 'online' : 'offline, it goes when they are back'}`, icon: <ChatIcon size={14} />, run: () => goHash(`#/talks?with=${encodeURIComponent(p.id)}`) })),
      { id: 'a-chats', group: 'Actions', label: 'Chats', detail: 'every chat, searchable; archive or delete one', icon: <ChatIcon size={14} />, run: () => goHash('#/chats') },
      { id: 'a-project', group: 'Actions', label: 'Add a project', hint: keys('⌘O'), icon: <FolderPlusIcon size={14} />, run: onAddProject },
      ...(source === 'api' && !isPairedDevice()
        ? [{ id: 'a-project-template', group: 'Actions' as const, label: 'New project from a template…', detail: 'a GitHub template repository or a folder, your brief, an agent', icon: <FolderPlusIcon size={14} />, run: onFromTemplate }]
        : []),
      { id: 'a-brain', group: 'Actions', label: 'Add to 2nd Brain…', detail: 'keep a line of your own', hint: keys('⇧⌘H'), icon: <BrainGlyph size={14} />, run: () => openBrainCapture() },
      { id: 'a-pipeline', group: 'Actions', label: 'Open Pipeline', detail: 'every pull request on its way — open, CI, merged, released', hint: keys(PIPELINE_KEY), icon: <DeckIcon size={14} />, run: () => run({ kind: 'pipeline' }) },
      { id: 'a-inspector', group: 'Actions', label: prefs.inspector ? 'Hide the inspector' : 'Show the inspector', hint: keys('⌘I'), icon: <InspectorIcon size={14} />, run: () => run({ kind: 'inspector' }) },
      ...(browserAvailable() ? [{ id: 'a-phone-preview', group: 'Actions' as const, label: 'Preview on phone…', detail: 'a local dev server or an address, beside the terminal as a phone shows it', icon: <PhoneIcon size={14} />, run: () => setSheet({ kind: 'preview', mode: 'list' }) }] : []),
      ...(browserEnabled ? [{ id: 'a-browser', group: 'Actions' as const, label: 'New browser tab', detail: 'an address or a search, in a tab after your agents (beta)', icon: <GlobeIcon size={14} />, run: () => openPage() }] : []),
      { id: 'a-files', group: 'Actions', label: 'Open Files', detail: 'two panels over the project and its agents’ worktrees: compare, copy, move, trash', hint: keys(FILES_KEY), icon: <FolderIcon size={14} />, run: () => run({ kind: 'files' }) },
      ...(fileScope ? [{ id: 'a-open-file', group: 'Actions' as const, label: 'Open file…', detail: fileScope.title, icon: <FileIcon size={14} />, run: () => setSheet({ kind: 'files', ...fileScope }) }] : []),
      ...(source === 'api' && activeProject?.kind === 'repo'
        ? [{ id: 'a-copies', group: 'Actions' as const, label: 'Clean up copies…', detail: `${activeProject.name}: worktrees, sizes, merged`, icon: <BranchIcon size={14} />, run: () => onCleanCopies(activeProject.id) }]
        : []),
      { id: 'a-dashboard', group: 'Actions', label: 'Open the dashboard', hint: keys(DASHBOARD_KEY), icon: <DashboardIcon size={14} />, run: onDashboard },
      { id: 'a-settings', group: 'Actions', label: 'Settings', detail: 'permission mode, theme, terminal, notifications, phone', hint: keys('⌘,'), icon: <SettingsIcon size={14} />, run: onSettings },
      { id: 'a-phone', group: 'Actions', label: 'Open Caprock on your phone', detail: 'pair with a QR code, then add it to the home screen', icon: <SettingsIcon size={14} />, run: openPhoneSettings },
      { id: 'a-telegram', group: 'Actions', label: 'Connect Telegram', detail: 'messages when a session needs you; reply from the chat', icon: <SettingsIcon size={14} />, run: () => openSettingsSection('telegram') },
      // `caprock doctor` in the window: the status strip's panel. No chord (rule 12).
      { id: 'a-doctor', group: 'Actions', label: 'Caprock doctor', detail: 'what Caprock costs this computer: memory, disk, duplicates', icon: <SparkIcon size={14} />, run: openCaprockDoctor },
      { id: 'a-bug', group: 'Actions', label: 'Report a bug…', detail: 'to Caprock support at caprock.dev, not GitHub: your words, screenshots, an email for a reply', icon: <SparkIcon size={14} />, run: () => setSheet({ kind: 'bug' }) },
      { id: 'a-keys', group: 'Actions', label: 'Keyboard shortcuts', detail: 'every key the app answers to', icon: <SearchIcon size={14} />, run: () => setSheet({ kind: 'keys' }) },
      { id: 'a-theme', group: 'Actions', label: 'Switch theme', icon: <SparkIcon size={14} />, run: toggleTheme },
      { id: 'a-reopen-tab', group: 'Actions', label: 'Reopen closed tab', detail: 'the last tab you closed: its conversation back in a tab', hint: keys(REOPEN_TAB_KEY), icon: <PlusIcon size={14} />, run: () => run({ kind: 'reopen-tab' }) },
      { id: 'a-theme-pick', group: 'Actions', label: 'Choose a theme…', detail: 'the eight palettes: hover one to try it', hint: keys(THEME_KEY), icon: <SparkIcon size={14} />, run: () => run({ kind: 'theme' }) },
      { id: 'a-input-highlight', group: 'Actions', label: 'Toggle input highlight', detail: 'the band where you type in the terminal and the chat field’s tint, on or off', hint: keys(INPUT_HIGHLIGHT_KEY), icon: <SparkIcon size={14} />, run: () => run({ kind: 'input-highlight' }) },
      ...(isTauri() ? [{ id: 'a-zoom-reset', group: 'Actions' as const, label: 'Interface size: back to the default', hint: isMacPlatform() ? keys('⇧⌘0') : undefined, icon: <SparkIcon size={14} />, run: () => stepUiScale(0) }] : []),
      { id: 'a-share', group: 'Actions', label: 'Share my numbers', detail: 'a card of your figures: copy, save or post to X', icon: <SparkIcon size={14} />, run: () => setSheet({ kind: 'share' }) },
      ...SCREENS.map(([route, label, detail]) => ({ id: `a-screen-${route}`, group: 'Actions' as const, label, detail, ...(route === 'work' ? { hint: keys(WORK_KEY) } : route === 'jarvis' ? { hint: keys(JARVIS_KEY) } : {}), icon: route === 'brain' ? <BrainGlyph size={14} /> : <DashboardIcon size={14} />, run: () => { location.hash = `#/${route}` } })),
      { id: 'a-waiting', group: 'Actions', label: 'Next session waiting on you', hint: keys('⌘J'), icon: <SparkIcon size={14} />, run: jumpToWaiting },
      { id: 'a-jump', group: 'Actions', label: 'Jump to a tab…', detail: 'a letter on every open tab: type it to bring that tab to the front', hint: keys(JUMP_KEY), icon: <SparkIcon size={14} />, run: () => run({ kind: 'jump-tabs' }) },
      { id: 'a-saved', group: 'Actions', label: 'Run saved…', detail: 'a saved prompt or command', icon: <SparkIcon size={14} />, run: () => setSheet({ kind: 'saved' }) },
      manageSaved,
      ...savedItems,
    )
    // F20: the app's own updater; the answer shows in the status strip.
    if (isTauri()) items.push({ id: 'a-update', group: 'Actions', label: 'Check for updates', icon: <SparkIcon size={14} />, run: () => { void checkByHand() } })
    if (current && focused?.kind !== 'page') {
      items.push(
        { id: 'a-find', group: 'Actions', label: focused?.kind === 'file' ? 'Find in the file' : 'Find in the terminal', hint: keys('⌘F'), icon: <SearchIcon size={14} />, run: () => window.dispatchEvent(new Event(FIND_EVENT)) },
        { id: 'a-split-right', group: 'Actions', label: 'Split right: a new terminal beside', hint: keys('⌘E'), icon: <TerminalIcon size={14} />, run: () => splitShell('row') },
        { id: 'a-split-down', group: 'Actions', label: 'Split down: a new terminal below', hint: keys('⇧⌘E'), icon: <TerminalIcon size={14} />, run: () => splitShell('column') },
      )
    }
    if (split) {
      items.push(
        { id: 'a-pane-next', group: 'Actions', label: 'Focus the next pane', hint: keys('⌘]'), icon: <TerminalIcon size={14} />, run: () => dispatch({ type: 'cycle-pane', delta: 1 }) },
        { id: 'a-pane-close', group: 'Actions', label: 'Close the pane', hint: keys('⌘W'), icon: <TerminalIcon size={14} />, run: detach },
      )
    }
    if (editors) {
      const name = preferredName(editors)
      const folder = focusedSession?.cwd
      if (folder) items.push({ id: 'a-editor-cwd', group: 'Actions', label: `Open this folder in ${name}`, detail: folder, icon: <ExternalIcon size={14} />, run: () => openInEditor(folder, 'the folder') })
    }
    // Compare attempts (ADR-052): one row per group the session list holds.
    const groups = new Map<string, SessionSummary[]>()
    for (const x of data.sessions) {
      if (!x.attempt_group || !x.attempts || x.attempts < 2) continue
      groups.set(x.attempt_group, [...(groups.get(x.attempt_group) ?? []), x])
    }
    for (const [group, list] of groups) {
      const first = [...list].sort((a, b) => (a.attempt ?? 0) - (b.attempt ?? 0))[0]!
      items.push({ id: `cmp-${group}`, group: 'Actions', label: `Compare attempts: ${sessionTitle({ ...first, attempts: 0 })}`, detail: `${first.attempts} attempts${first.project ? ` · ${first.project}` : ''}`, icon: <BranchIcon size={14} />, run: () => onCompare(first) })
    }
    for (const t of ws.tabs) {
      const leaf = focusedLeaf(t)
      const s = sessionsById.get(leaf.target.sessionId)
      const file = leaf.target.kind === 'file' ? leaf.target.path : undefined
      const page = leaf.target.kind === 'page' ? leaf.target.url ?? '' : undefined
      const on = labels.get(t.id)?.machine
      items.push({ id: `t-${t.id}`, group: 'Tabs', label: s ? sessionTitle(s) : page !== undefined ? browserTitle(page, t.title) : labels.get(t.id)?.title ?? t.title, detail: page || (file ?? (on !== undefined ? `on ${on}` : projectsById.get(t.projectId)?.name)), icon: page !== undefined ? <GlobeIcon size={14} /> : file ? <FileIcon size={14} /> : leaf.target.kind === 'files' ? <FolderIcon size={14} /> : <TerminalIcon size={14} />, run: () => { dispatch({ type: 'activate', tabId: t.id }); showWorkspace() } })
    }
    for (const n of model.projects) {
      for (const w of n.worktrees) {
        for (const x of w.sessions) {
          if (x.dot === 'ended' || openSessions.has(x.session.session_id)) continue
          const attachable = x.session.owned && !x.session.detached
          items.push({
            id: `s-${x.session.session_id}`, group: 'Sessions', label: x.title, detail: `${n.project.name} · ${w.branch}`, icon: <SparkIcon size={14} />,
            run: () => openSession(x.session, n.project.id),
            runAlt: attachable && current ? () => openSplit({ kind: x.isShell ? 'shell' : 'session', sessionId: x.session.session_id }, n.project.id, x.title) : undefined,
          })
        }
      }
      items.push({ id: `p-${n.project.id}`, group: 'Projects', label: n.project.name, detail: n.project.root, icon: <FolderIcon size={14} />, run: () => onSelectProject(n.project.id) })
      if (source === 'api' && n.project.kind === 'repo') {
        const wts = n.worktrees.length > 0 ? n.worktrees : [undefined]
        for (const w of wts) {
          const t = changesTargetOf(n, w)
          const changed = w?.changed ?? n.project.changed ?? 0
          items.push({ id: `pc-${n.project.id}-${t.worktree}`, group: 'Projects', label: `Review changes: ${t.title}`, detail: changed ? `±${changed}` : 'clean', icon: <BranchIcon size={14} />, run: () => onOpenChanges(n.project.id, w) })
        }
      }
      if (n.project.root) {
        items.push({ id: `pa-${n.project.id}`, group: 'Projects', label: `New agent in ${n.project.name}`, detail: n.project.branch, icon: <PlusIcon size={14} />, run: () => onNewAgent(n.project.id) })
        if (editors) {
          const root = n.project.root
          items.push({ id: `pe-${n.project.id}`, group: 'Projects', label: `Open ${n.project.name} in ${preferredName(editors)}`, detail: root, icon: <ExternalIcon size={14} />, run: () => openInEditor(root, n.project.name) })
        }
      }
    }
    return items
  }, [data.sessions, onCompare, savedItems, manageSaved, ws.tabs, labels, model.projects, model.inbox, sessionsById, projectsById, openSessions, prefs.inspector, current, onNewAgent, onNewShell, onQuickChatNow, onQuickChatChooser, goHash, onAddProject, onDashboard, toggleTheme, onSettings, run, showWorkspace, openSession, openSplit, onSelectProject, onOpenInbox, jumpToWaiting, splitShell, detach, editors, focusedSession?.cwd, openInEditor, source, onOpenChanges, fileScope, focused?.kind, activeProject, activeProjectId, onCleanCopies, onFromTemplate, talkPeople])

  // Every session the daemon knows, by what it was about; one that is open or
  // live is already in the list above under its own id.
  const paletteSearch = useCallback(async (q: string): Promise<PaletteItem[]> => {
    const { items } = await api.sessionsWithTotal(false, q, 20)
    const live = new Set(model.projects.flatMap((n) => n.worktrees.flatMap((w) => w.sessions.map((x) => x.session.session_id))))
    return items
      .filter((s) => s.kind !== 'shell' && !live.has(s.session_id) && !openSessions.has(s.session_id))
      .map((s) => {
        const project = model.projects.find((n) => n.project.root && (s.cwd === n.project.root || s.cwd.startsWith(`${n.project.root}/`)))
        const cost = fmtCostShort(s.stats?.cost_usd ?? 0)
        return {
          id: `s-${s.session_id}`,
          group: 'History' as const,
          label: sessionTitle(s),
          detail: [s.project, fmtAgo(s.worked_at || s.last_event_at), cost].filter(Boolean).join(' · '),
          icon: <StatusDot dot={dotOf(s, false)} />,
          run: () => openSession(s, project?.project.id ?? activeProjectId),
        }
      })
  }, [model.projects, openSessions, openSession, activeProjectId])

  // Orca's "new task": text that matches nothing starts an agent on it, in a worktree named after it.
  const paletteFallback = useCallback((q: string): PaletteItem | undefined => {
    // An address typed into ⌘K opens it in a browser tab while the in-app browser is on (ADR-075).
    const url = browserEnabled && looksLikeAddress(q) ? pageUrl(q) : null
    if (url) return { id: 'open-page', group: 'Actions', label: `Open ${url}`, detail: 'in a browser tab', icon: <GlobeIcon size={14} />, run: () => openPage(url) }
    const project = projectsById.get(activeProjectId)
    if (!project?.root) return undefined
    const worktree = worktreeSlug(q)
    return {
      id: 'new-task', group: 'Actions', label: `New agent on “${q}”`,
      detail: worktree ? `${project.name} · new worktree ${worktree}` : project.name,
      icon: <PlusIcon size={14} />,
      run: () => setSheet({ kind: 'agent', projectId: project.id, prompt: q, worktree: worktree || undefined }),
    }
  }, [projectsById, activeProjectId, browserEnabled, openPage])

  // The worktree the focused session runs in, for the inspector's "Review and commit".
  const focusedWorktree = useMemo(() => {
    if (!focused || source !== 'api') return undefined
    for (const n of model.projects) {
      for (const w of n.worktrees) {
        if (w.sessions.some((x) => x.session.session_id === inspectedId)) return { projectId: n.project.id, w, repo: n.project.kind === 'repo' }
      }
    }
    return undefined
  }, [focused, inspectedId, model.projects, source])

  useEffect(() => {
    filesRef.current = () => {
      const pid = focusedWorktree?.projectId ?? activeProjectId
      if (source !== 'api' || !projectsById.get(pid)?.root) { setToast('Files opens a project’s folder: bring a project to the front first.'); return }
      openFiles(pid, focusedWorktree && !focusedWorktree.w.isMain ? focusedWorktree.w.key : undefined)
    }
  }, [focusedWorktree, activeProjectId, source, projectsById, openFiles])
  useEffect(() => {
    openChangesRef.current = focusedWorktree?.repo
      ? () => onOpenChanges(focusedWorktree.projectId, focusedWorktree.w)
      : undefined
  }, [focusedWorktree, onOpenChanges])

  // The project the focused session is listed under, named as the sidebar names it.
  const focusedProject = useMemo(() => {
    if (!focused) return undefined
    const p = model.projects.find((n) => n.worktrees.some((w) => w.sessions.some((x) => x.session.session_id === inspectedId)))?.project
    // "Other folders" is a heading, not a project: the session's own folder names it.
    return p && p.id !== OTHER_FOLDERS_ID ? p : undefined
  }, [focused, inspectedId, model.projects])

  const focusedIsAgent = frontIsAgent
  // A chat's tab opens on the conversation (ADR-071), a project session's
  // on its terminal, until the tab's Chat / Terminal switch says otherwise.
  // Held at a prompt before its first hook (#1118), the terminal is where the prompt is.
  const showChat = focusedIsAgent && !!focused && !heldAtPrompt(focusedSession) && viewOf(views[focused.sessionId], isChat(focusedSession) || !!startedChat(focused.sessionId)) === 'chat'
  // The permission card shows for the focused agent whether or not its
  // terminal is in front. 0.78.2 hid it behind the terminal as a duplicate
  // (owner, 2026-10-06); the next day he wanted it back — it names the call
  // in full, its keys (Y, A, N) work from the terminal, and it is the only
  // surface with a working "don't ask again" by key. Other tabs are reached
  // through their badge, the Inbox, the menu bar and the notification.
  const promptCard = focusedIsAgent && !!focused
  // Chat / Terminal: which view is in front, and nothing else — the
  // terminal stays mounted under the chat, so the session is not started,
  // signalled or typed into by the switch.
  const setView = useCallback((view: SessionView) => {
    if (!focused) return
    const id = focused.sessionId
    rememberView(id, view)
    setViews((cur) => (cur[id] === view ? cur : { ...cur, [id]: view }))
  }, [focused])
  const openTerminalView = useCallback(() => setView('terminal'), [setView])

  /** The folder a worktree's files live in, for "Open in editor". */
  const folderOf = useCallback((projectId: string, worktree: string): string | undefined => {
    const n = model.projects.find((x) => x.project.id === projectId)
    if (!n) return undefined
    const w = n.worktrees.find((x) => (worktree ? !x.isMain && x.key === worktree : x.isMain))
    return w?.path || (worktree ? undefined : n.project.root || undefined)
  }, [model.projects])
  /**
   * The sessions a file's reference may be typed into from its tab: agents
   * Caprock started that still run (rule 7), newest first. The same array
   * until what it lists changes, as the session list answers often.
   */
  const sendRows: { t: SendTarget; at: number }[] = []
  for (const n of model.projects) {
    for (const w of n.worktrees) {
      for (const x of w.sessions) {
        if (x.isShell || !attachable(x.session)) continue
        sendRows.push({ t: { id: x.session.session_id, title: x.title, where: w.isMain ? n.project.name : `${n.project.name} · ${w.branch || w.key}` }, at: x.session.worked_at ?? 0 })
      }
    }
  }
  sendRows.sort((a, b) => b.at - a.at)
  const sendKey = JSON.stringify(sendRows.map(({ t }) => [t.id, t.title, t.where]))
  const sendTargetsRef = useRef<{ key: string; list: readonly SendTarget[] }>({ key: '', list: [] })
  if (sendTargetsRef.current.key !== sendKey) sendTargetsRef.current = { key: sendKey, list: sendRows.map(({ t }) => t) }
  const sendTargets = sendTargetsRef.current.list
  /** A reference typed into a session from a file tab: that session comes to the front, its prompt waiting. */
  const onSentRef = useCallback((sessionId: string) => {
    const s = sessionsById.get(sessionId)
    const pid = model.projects.find((n) => n.worktrees.some((w) => w.sessions.some((x) => x.session.session_id === sessionId)))?.project.id
    if (s && pid) openSession(s, pid)
  }, [sessionsById, model.projects, openSession])
  /** The folders a project's Files tab offers: its checkout, then its worktrees, each with the agent working there. */
  const filesRoots = useCallback((projectId: string): FilesRoot[] => {
    const n = model.projects.find((x) => x.project.id === projectId)
    if (!n) return []
    const agentIn = (w?: WorktreeNode) => {
      const x = w?.sessions.find((y) => !y.isShell && y.dot !== 'ended')
      return x ? { title: x.title, state: x.dot } : undefined
    }
    const main = n.worktrees.find((w) => w.isMain && !w.repo)
    const out: FilesRoot[] = [{ key: '', name: n.project.name, branch: main?.branch ?? n.project.branch ?? '', path: main?.path || n.project.root, agent: agentIn(main) }]
    for (const w of n.worktrees) {
      if (w.isMain || w.repo || !w.key) continue
      out.push({ key: w.key, name: w.path.split(/[\\/]/).filter(Boolean).pop() ?? w.key, branch: w.branch, path: w.path, agent: agentIn(w) })
    }
    return out
  }, [model.projects])
  const renderFile = useCallback((tab: Tab, leaf: PaneLeaf, visible: boolean) => {
    if (leaf.target.kind === 'files') {
      // Only the tab in front reads its folders: a tab behind costs nothing.
      return (
        <FilesCommander
          projectId={tab.projectId}
          projectName={projectsById.get(tab.projectId)?.name ?? 'project'}
          roots={filesRoots(tab.projectId)}
          startRight={leaf.target.worktree}
          visible={visible}
          editorName={editors ? preferredName(editors) : undefined}
          onOpenEditor={editors ? (p, label) => openInEditor(p, label) : undefined}
        />
      )
    }
    const wt = leaf.target.worktree ?? ''
    const path = leaf.target.path ?? ''
    const folder = folderOf(tab.projectId, wt)
    return (
      <FileView
        projectId={tab.projectId}
        worktree={wt}
        path={path}
        visible={visible}
        onOpenFile={(p) => openFile(tab.projectId, wt, p)}
        editor={editors && folder ? { name: preferredName(editors), open: () => openInEditor(joinPath(folder, path), path) } : undefined}
        absPath={folder ? joinPath(folder, path) : undefined}
        sendTargets={sendTargets}
        onSent={onSentRef}
      />
    )
  }, [folderOf, openFile, editors, openInEditor, sendTargets, onSentRef, filesRoots, projectsById])

  // A `.md` path an agent printed, clicked in its chat or terminal: open it
  // in a file tab when it lies inside a project Caprock knows (lib/mdreader).
  const openPathCtx = useRef({ projects: model.projects, sessionsById })
  openPathCtx.current = { projects: model.projects, sessionsById }
  useEffect(() => {
    const onOpenPath = (e: Event) => {
      const d = (e as CustomEvent<OpenPathDetail>).detail
      if (!d?.path) return
      const { projects, sessionsById: byId } = openPathCtx.current
      const roots: FileRoot[] = []
      for (const n of projects) {
        if (n.project.root) roots.push({ projectId: n.project.id, worktree: '', folder: n.project.root })
        for (const w of n.worktrees) if (w.path) roots.push({ projectId: n.project.id, worktree: w.isMain ? '' : w.key, folder: w.path })
      }
      const hit = locateFile(d.path, byId.get(d.sessionId)?.cwd ?? '', roots)
      if (hit) openFile(hit.projectId, hit.worktree, hit.path)
      else setToast(`${d.path} is not inside a project Caprock knows, so it cannot open in a tab.`)
    }
    window.addEventListener(OPEN_PATH_EVENT, onOpenPath)
    return () => window.removeEventListener(OPEN_PATH_EVENT, onOpenPath)
  }, [openFile])
  const focusedFile = focused?.kind === 'file'
  const focusedPage = focused?.kind === 'page'
  // A session on another computer: its tab in the frame draws its own pane,
  // chat and cockpit (components/MachineTab.tsx); the strip's switch and ⌘I
  // are this window's and told to it, and this machine's inspector is not
  // drawn beside it.
  // A session on another computer's view as the strip has it; held at a prompt before its first hook, the terminal (#1118).
  const remoteViewOf = useCallback((key: string): SessionView => (heldAtPrompt(remoteLabels.sessions.get(key)) ? 'terminal' : viewOf(views[key], false)), [remoteLabels, views])
  const focusedRemote = focused?.kind === 'remote'
  const remoteView = focusedRemote && focused ? remoteViewOf(focused.sessionId) : undefined
  // The Files tab has no session to inspect and wants the width for its two panels.
  const focusedFiles = focused?.kind === 'files'
  // A page's *from* chip and its nudge bring a session forward; that is known further down.
  const openSessionRef = useRef<(id: string) => void>(() => {})
  const waitingAgents = useMemo(() => model.inbox.filter((i) => !i.stale).map((i) => ({ id: i.session.session_id, title: sessionTitle(i.session) })), [model.inbox])
  // A browser tab's ⌥← ⌥→ walk the strip as ⌥⌘← ⌥⌘→ do; through a ref, so a
  // page is not drawn again each time the tab in front changes.
  const stepTabRef = useRef(stepTab)
  stepTabRef.current = stepTab
  const onStepTab = useCallback((delta: 1 | -1) => stepTabRef.current(delta), [])
  /** A browser tab's content (components/BrowserView.tsx, ADR-075). */
  const renderPage = useCallback((tab: Tab, leaf: PaneLeaf, visible: boolean) => {
    const key = leaf.target.sessionId
    const of = leaf.target.of
    const src = of ? sessionsById.get(of) : undefined
    const preview = !!leaf.target.preview
    const inSplit = tab.root.type === 'split'
    return (
      <BrowserView
        pageKey={key}
        url={leaf.target.url ?? ''}
        visible={visible}
        enabled={browserEnabled || preview}
        focused={!inSplit || tab.focusedPaneId === leaf.id}
        phoneFirst={preview}
        armed={armedPages.has(key)}
        onArm={() => armPage(key)}
        onNav={(url, title) => dispatch({ type: 'page-nav', sessionId: key, ...(url !== undefined ? { url } : {}), ...(title !== undefined ? { title } : {}) })}
        onOpenPage={(url) => openPage(url, of)}
        onClose={() => dispatch(inSplit ? { type: 'close-pane', tabId: tab.id, paneId: leaf.id } : { type: 'close', tabId: tab.id })}
        onStep={onStepTab}
        from={src && of ? { title: sessionTitle(src), show: () => openSessionRef.current(of) } : undefined}
        engine={browserPrefs.engine}
        pause={browserPrefs.pause}
        waiting={waitingAgents}
        onGoWaiting={(id) => openSessionRef.current(id)}
      />
    )
  }, [armedPages, armPage, openPage, sessionsById, browserEnabled, browserPrefs.engine, browserPrefs.pause, waitingAgents, onStepTab])
  /**
   * A session on another computer's content (components/RemoteSessionPane.tsx,
   * issue #1085): this window's own tab drawn in a frame, read from there
   * (components/MachineTab.tsx). The strip's Chat/Terminal switch and ⌘I
   * are told to it; what it asks back is done here as for a tab of this
   * machine's — the keys pressed in it included.
   */
  const remoteAsk = useRef<(tab: Tab, leaf: PaneLeaf, ask: MachineTabAsk) => void>(() => {})
  remoteAsk.current = (tab, leaf, ask) => {
    const key = leaf.target.sessionId
    switch (ask.ask) {
      case 'view':
        rememberView(key, ask.view)
        setViews((cur) => (cur[key] === ask.view ? cur : { ...cur, [key]: ask.view }))
        break
      case 'inspector': setPrefs((p) => (p.inspector === ask.open ? p : { ...p, inspector: ask.open })); break
      case 'close': onCloseTab(tab.id); break
      case 'open': openRemote(leaf.target.machine ?? '', ask.session, ask.title); break
      case 'key':
        window.dispatchEvent(new KeyboardEvent('keydown', { key: ask.key, code: ask.code, metaKey: ask.meta, ctrlKey: ask.ctrl, shiftKey: ask.shift, altKey: ask.alt, repeat: ask.repeat, bubbles: true, cancelable: true }))
        break
    }
  }
  const renderRemote = useCallback((tab: Tab, leaf: PaneLeaf, visible: boolean) => {
    const id = leaf.target.machine ?? ''
    const m = machineList?.find((x) => x.id === id)
    return (
      <RemoteSessionPane
        machine={id}
        machineName={m?.name || leaf.target.machineName || 'another computer'}
        session={leaf.target.remote ?? ''}
        visible={visible}
        m={m}
        view={remoteViewOf(leaf.target.sessionId)}
        inspector={prefs.inspector}
        onAsk={(ask) => remoteAsk.current(tab, leaf, ask)}
      />
    )
  }, [machineList, prefs.inspector, remoteViewOf])
  /** The session a dev server was seen in, as ⌘K's *Preview on phone…* names it. */
  const previewSessionName = useCallback((id: string) => {
    const x = sessionsById.get(id)
    return x ? sessionTitle(x) : undefined
  }, [sessionsById])

  // A watched session that Caprock now holds a terminal for — continued here
  // under its own id — becomes an ordinary session tab, in the same place.
  useEffect(() => {
    for (const t of ws.tabs) {
      for (const l of leaves(t.root)) {
        if (l.target.kind !== 'observe') continue
        const s = sessionsById.get(l.target.sessionId)
        if (s && s.kind !== 'shell' && attachable(s)) dispatch({ type: 'replace-session', sessionId: s.session_id, target: { kind: 'session', sessionId: s.session_id }, title: sessionTitle(s) })
      }
    }
  }, [ws.tabs, sessionsById])
  // And the other way: a session tab whose terminal this daemon does not hold
  // — restored from the stored workspace after a crash or a restart of the
  // background service, its pty-host gone — becomes its conversation,
  // read-only, which says why and offers Continue here. As a terminal it
  // could only be refused, and read "Reconnecting…" for good (0.147.0). A
  // watched session is a tab of its own, so only a tab with no split is
  // turned; a pane in a split says why its terminal is refused (lib/termv2).
  useEffect(() => {
    for (const t of ws.tabs) {
      const l = t.root
      if (l.type !== 'pane' || l.target.kind !== 'session') continue
      const s = sessionsById.get(l.target.sessionId)
      if (s && detachedSession(s)) dispatch({ type: 'replace-session', sessionId: s.session_id, target: { kind: 'observe', sessionId: s.session_id }, title: sessionTitle(s) })
    }
  }, [ws.tabs, sessionsById])
  const renderObserve = useCallback((tab: Tab, leaf: PaneLeaf, visible: boolean) => {
    // Only the tab in front reads the conversation: a tab behind costs nothing.
    if (!visible) return null
    const id = leaf.target.sessionId
    return (
      <ObservePane
        sessionId={id}
        session={sessionsById.get(id)}
        title={tab.title}
        hasPermission={data.permissions.has(id)}
        onContinued={(newId, title, sameId) => {
          if (sameId) dispatch({ type: 'replace-session', sessionId: id, target: { kind: 'session', sessionId: id }, title })
          else openTab({ kind: 'session', sessionId: newId }, tab.projectId, title)
          refresh()
        }}
        onOpenDashboard={() => { location.hash = `#/session/${encodeURIComponent(id)}` }}
        onHide={() => { noteClosed(tab.id); dispatch({ type: 'close', tabId: tab.id }); hideSessionRow(id) }}
        onClose={() => { noteClosed(tab.id); dispatch({ type: 'close', tabId: tab.id }) }}
      />
    )
  }, [sessionsById, data.permissions, openTab, refresh, noteClosed])

  // The Pipeline (screens/Pipeline.tsx, .ai/04-ui.md § Pipeline): a page of
  // the Dashboard tab at #/pipeline, or, once pinned, a system tab of its own
  // right after the Dashboard tab.
  const projectOfSession = useCallback((id: string) => model.projects.find((n) => n.worktrees.some((w) => w.sessions.some((y) => y.session.session_id === id))), [model.projects])
  const wsRef = useRef(ws)
  wsRef.current = ws
  // An agent's update notice in its terminal (lib/termupdate): *Open a
  // terminal* is a plain shell tab in the session's folder, in front. Nothing
  // is typed into it; the user pastes the command he copied (rule 7).
  const shellBesideCtx = useRef({ sessionsById, projectOfSession, newShell, activeProjectId })
  shellBesideCtx.current = { sessionsById, projectOfSession, newShell, activeProjectId }
  useEffect(() => {
    const on = (e: Event) => {
      const id = (e as CustomEvent<{ sessionId?: string }>).detail?.sessionId
      if (!id) return
      const c = shellBesideCtx.current
      const pid = findTabBySession(wsRef.current, id)?.projectId ?? c.projectOfSession(id)?.project.id ?? c.activeProjectId
      void c.newShell(pid, c.sessionsById.get(id)?.cwd || undefined)
    }
    window.addEventListener(OPEN_SHELL_BESIDE_EVENT, on)
    return () => window.removeEventListener(OPEN_SHELL_BESIDE_EVENT, on)
  }, [])
  // ⌘P (⇧⌘B until 2026-10-15) is the Pipeline one keystroke away (owner, 2026-10-14, translated:
  // "it feels like quick access to the CI/CD page is missing"): it brings
  // the Pipeline to the front — for the agent in front, else where it
  // was left — and, from there, goes back to the tab or screen before it,
  // however the Pipeline was reached (the key, the nav, Home's card).
  const pipelineBackRef = useRef<{ tab?: string; hash: string } | undefined>(undefined)
  if (!pipelineOnScreen) pipelineBackRef.current = { tab: workspaceShown ? current?.id : undefined, hash }
  const pipelineRoute = parseHash(pipelineShown ? hash : lastPipeline.current)
  // *Pin as tab* on the page: the tab it was before 2026-12-10, kept across
  // restarts until its × closes it. The Dashboard tab, which was showing it,
  // goes back to Home behind it.
  const pinPipeline = useCallback(() => {
    if (parseHash(lastDashboard.current).name === 'pipeline') lastDashboard.current = '#/'
    dispatch({ type: 'pipeline', open: true })
  }, [])
  // `pr`: opened on that pull request's detail (the inspector's *Log in Pipeline →*).
  const openPipeline = useCallback((of?: SessionSummary, pr?: number) => {
    const target = of ?? (workspaceShown && frontIsAgent ? focusedSession : undefined)
    goHash(target ? href({ name: 'pipeline', of: target.session_id, ...(pr ? { pr } : {}) }) : lastPipeline.current || '#/pipeline')
  }, [workspaceShown, frontIsAgent, focusedSession, goHash])
  // Back from the Pipeline: the tab or screen before it, else the terminals
  // (Home when no tab is open).
  const pipelineBack = useCallback(() => {
    const back = pipelineBackRef.current
    if (back?.tab && wsRef.current.tabs.some((t) => t.id === back.tab)) {
      dispatch({ type: 'activate', tabId: back.tab })
      goHash(isWorkspaceHash(back.hash) ? back.hash : APP_ROUTE)
      return
    }
    if (back && parseHash(back.hash).name !== 'pipeline' && !(isWorkspaceHash(back.hash) && wsRef.current.tabs.length === 0)) { goHash(back.hash); return }
    goHash(wsRef.current.tabs.length > 0 ? APP_ROUTE : '#/')
  }, [goHash])
  // Its ×: out of the strip, and back to where it was opened from.
  const closePipeline = useCallback(() => {
    dispatch({ type: 'pipeline', open: false })
    lastPipeline.current = '#/pipeline'
    if (parseHash(location.hash).name === 'pipeline') pipelineBack()
  }, [pipelineBack])
  // Work (⇧⌘W) the same way: the Dashboard tab at #/work, and from it back
  // to the tab or screen it was pressed on.
  const workBackRef = useRef<{ tab?: string; hash: string } | undefined>(undefined)
  const workShown = dashboardShown && shownRoute.name === 'work'
  const openWork = useCallback(() => {
    if (!workShown) workBackRef.current = { tab: workspaceShown ? current?.id : undefined, hash: location.hash }
    goHash(href({ name: 'work' }))
  }, [workShown, workspaceShown, current?.id, goHash])
  const workBack = useCallback(() => {
    const back = workBackRef.current
    workBackRef.current = undefined
    if (back?.tab && wsRef.current.tabs.some((t) => t.id === back.tab)) {
      dispatch({ type: 'activate', tabId: back.tab })
      goHash(isWorkspaceHash(back.hash) ? back.hash : APP_ROUTE)
      return
    }
    if (back && parseHash(back.hash).name !== 'work') { goHash(back.hash); return }
    goHash(wsRef.current.tabs.length > 0 ? APP_ROUTE : '#/')
  }, [goHash])
  // Jarvis (⇧⌘J) the same way again: the Dashboard tab at #/jarvis, and back.
  const jarvisBackRef = useRef<{ tab?: string; hash: string } | undefined>(undefined)
  const jarvisShown = dashboardShown && shownRoute.name === 'jarvis'
  const openJarvis = useCallback(() => {
    if (!jarvisShown) jarvisBackRef.current = { tab: workspaceShown ? current?.id : undefined, hash: location.hash }
    goHash(href({ name: 'jarvis' }))
  }, [jarvisShown, workspaceShown, current?.id, goHash])
  const jarvisBack = useCallback(() => {
    const back = jarvisBackRef.current
    jarvisBackRef.current = undefined
    if (back?.tab && wsRef.current.tabs.some((t) => t.id === back.tab)) {
      dispatch({ type: 'activate', tabId: back.tab })
      goHash(isWorkspaceHash(back.hash) ? back.hash : APP_ROUTE)
      return
    }
    if (back && parseHash(back.hash).name !== 'jarvis') { goHash(back.hash); return }
    goHash(wsRef.current.tabs.length > 0 ? APP_ROUTE : '#/')
  }, [goHash])
  // In a layout effect, so a key pressed right after a switch acts on what is now in front.
  useLayoutEffect(() => {
    expandRef.current = pipelineOnScreen ? pipelineBack : () => openPipeline()
    workRef.current = workShown ? workBack : openWork
    jarvisRef.current = jarvisShown ? jarvisBack : openJarvis
    closePipelineRef.current = pipelineShown ? closePipeline : undefined
  }, [pipelineOnScreen, pipelineShown, pipelineBack, openPipeline, workShown, workBack, openWork, jarvisShown, jarvisBack, openJarvis, closePipeline])
  const onPipelineButton = useCallback(() => run({ kind: 'pipeline' }), [run])
  // A session row on Work or Home's Work strip: its tab, brought forward
  // (opened when it has none); a session not in the list, its page.
  const openSessionById = useCallback((id: string) => {
    const s = sessionsById.get(id)
    if (!s) { goHash(`#/session/${encodeURIComponent(id)}`); return }
    openSession(s, placeOf(id)?.node.project.id ?? activeProjectId)
  }, [sessionsById, openSession, placeOf, activeProjectId, goHash])
  openSessionRef.current = openSessionById
  // A session started with open_tab (POST /v1/agents, `caprock new --open`;
  // lib/pendingTabs.ts) gets a tab at the end of the strip, in the
  // background: the tab in front, the project in front and the route stay.
  // One this window does not list yet waits for the list; one that ended
  // meanwhile is left to Recently closed.
  const [toOpen, setToOpen] = useState<readonly PendingTab[]>([])
  const queueOpen = useCallback((p: PendingTab) => {
    setToOpen((q) => (q.some((x) => x.session_id === p.session_id) ? q : [...q, p]))
    refresh()
  }, [refresh])
  const hasTabHere = useCallback((id: string) => !!findTabBySession(wsRef.current, id), [])
  // A paired device's browser never takes one: the daemon refuses it anyway.
  usePendingTabOpens(queueOpen, hasTabHere, !isPairedDevice())
  useEffect(() => {
    if (toOpen.length === 0) return
    const waiting: PendingTab[] = []
    for (const p of toOpen) {
      const s = sessionsById.get(p.session_id)
      if (!s) { waiting.push(p); continue }
      if (s.status === 'ended') continue
      const kind = s.kind === 'shell' ? 'shell' : attachable(s) ? 'session' : 'observe'
      dispatch({ type: 'open', background: true, target: { kind, sessionId: s.session_id }, projectId: placeOf(s.session_id)?.node.project.id ?? activeProjectId, title: sessionTitle(s) })
    }
    if (waiting.length !== toOpen.length) setToOpen(waiting)
  }, [toOpen, sessionsById, placeOf, activeProjectId])
  // *End* on a Home row (lib/sessionJump.ts): what *Close and end the agent*
  // does — the cockpit's `kill` — and a tab that shows only this session
  // closes with it. Only a session Caprock started is ever offered (rule 7).
  const endSessionFromRow = useCallback((id: string) => {
    const s = sessionsById.get(id)
    if (!s?.owned) return
    const t = findTabBySession(wsRef.current, id)
    if (t && leaves(t.root).length === 1) { noteClosed(t.id); dispatch({ type: 'close', tabId: t.id }) }
    stopChats([id])
  }, [sessionsById, stopChats, noteClosed])
  // What the page gets from the app (lib/pipelineHost): the sessions already
  // held, an agent's worktrees for its fix actions, a toast, and the way back.
  const pipelineHost = useMemo<PipelineHost>(() => ({
    sessions: data.sessions,
    worktreesOf: (of) => projectOfSession(of)?.worktrees.map((w) => ({ branch: w.branch, path: w.path, agents: w.sessions.filter((y) => !y.isShell).map((y) => ({ session: y.session, dot: y.dot })) })),
    onStartAgent: async (req, title, of) => {
      const { session_id } = await api.spawn(req)
      openTab({ kind: 'session', sessionId: session_id }, projectOfSession(of)?.project.id ?? activeProjectId, title)
      data.refresh()
      return session_id
    },
    onToast: setToast,
    onSent,
    onBack: pipelineBack,
    onOpenSession: openSessionById,
    tabDigitOf: (id) => {
      const t = findTabBySession(ws, id)
      return t ? stripDigits.get(t.id) ?? null : undefined
    },
    onEndSession: endSessionFromRow,
    pipelinePinned: !!ws.pipelinePinned,
    onPinPipeline: pinPipeline,
    onReopenClosed: reopenClosed,
  }), [data, projectOfSession, openTab, activeProjectId, pipelineBack, openSessionById, ws, stripDigits, endSessionFromRow, onSent, pinPipeline, reopenClosed])

  return (
    <ShowShellContext.Provider value={showShell}>
    <div className="flex h-dvh flex-col text-fg">
      <div className="flex min-h-0 flex-1">
        {prefs.sidebar && (
          <div className="h-full shrink-0" style={{ width: 'var(--app-sidebar-w)' }}>
            <Sidebar
              model={model}
              source={data.source}
              activeProjectId={activeProjectId}
              dashboardActive={!workspaceShown}
              tabs={ws.tabs}
              tabLabels={labels}
              activeTabId={current?.id}
              onActivateTab={onActivateTab}
              onCloseTab={onCloseTab}
              onOpenLive={openLiveRow}
              onSelectProject={onOpenProjectView}
              onNewAgent={onNewAgent}
              onNewShell={onNewShell}
              onQuickChat={onQuickChatNow}
              startHere={<StartHereChecklist variant="sidebar" onAnother={onQuickChatNow} />}
              onFolderMenu={editors ? onFolderMenu : undefined}
              onAddProject={onAddProject}
              onDashboard={onDashboard}
              onSettings={onSettings}
              onSettingsSection={onSettingsSection}
              onPalette={onPalette}
              summary={data.summary}
              loaded={data.loaded}
              onRoute={onRoute}
              tabCounts={tabCounts}
              onCloseProjectTabs={onCloseProjectTabs}
              onStopProjectShells={onStopProjectShells}
              editors={editors}
              onOpenInEditor={editors ? onOpenProjectInEditor : undefined}
              onRemoveProject={onRemoveProject}
              onCleanCopies={source === 'api' ? onCleanCopies : undefined}
              onOpenFiles={source === 'api' ? openFiles : undefined}
              onAddRepo={source === 'api' ? onAddRepo : undefined}
              grouped={grouped}
              tabDigits={stripDigits}
              onOrderTabs={onOrderTabs}
              onReopenClosed={reopenClosed}
              onPipeline={onPipelineButton}
              pipelineActive={pipelineOnScreen}
              jarvisActive={jarvisShown}
            />
          </div>
        )}
        <main className="flex min-w-0 flex-1 flex-col bg-[var(--app-chrome-bg)]">
          <div role="status" aria-live="polite" className="sr-only">{jumpOn ? 'Jump letters shown on every tab: type one to bring that tab to the front, Escape to put them away.' : ''}</div>
          <TabStrip
              tabs={tabs}
              activeTabId={workspaceShown ? current?.id : undefined}
              labels={labels}
              projectName={projectName}
              dashboard={ws.dashboard || dashboardShown ? {
                active: dashboardShown,
                label: dashboardRoute.name === 'settings' ? 'Settings' : 'Dashboard',
                // A tab click brings it back where it was; ⌘0 and the sidebar's row go on to Home.
                onActivate: activateDashboardTab,
                onClose: closeDashboard,
              } : undefined}
              pipeline={ws.pipelinePinned ? { active: pipelineShown, onActivate: activatePipelineTab, onClose: closePipeline } : undefined}
              paneTools={workspaceShown && !focusedPage}
              sessions={sessionsById}
              permissions={data.permissions}
              inspectorOpen={prefs.inspector}
              sidebarOpen={prefs.sidebar}
              onActivate={onActivateTab}
              onWarm={onWarmTab}
              onDetach={onCloseTab}
              digits={stripDigits}
              jumpCodes={jumpCodes}
              waitingSince={waitingSince}
              waitingCount={waitingCount}
              onNextWaiting={jumpToWaiting}
              onMove={onStripMove}
              onNewAgent={() => onNewAgent()}
              onNewShell={() => onNewShell()}
              newItems={newItems}
              onToggleInspector={() => setPrefs((p) => ({ ...p, inspector: !p.inspector }))}
              view={remoteView ?? (showChat ? 'chat' : 'terminal')}
              onView={focusedIsAgent || focusedRemote ? setView : undefined}
            />
          <div className="flex min-h-0 flex-1">
            <div className="relative min-w-0 flex-1">
              <div className="absolute inset-0 flex flex-col" hidden={!workspaceShown}>
                <div className="relative min-h-0 flex-1">
                  <TerminalStack
                    tabs={ws.tabs}
                    visibleTabId={workspaceShown ? current?.id : undefined}
                    covered={showChat || !!changesView || !!compare}
                    onPaneStatus={onPaneStatus}
                    onPaneExit={onPaneExit}
                    onPaneGone={onPaneGone}
                    onPaneEarlyExit={onPaneEarlyExit}
                    sessions={sessionsById}
                    permissions={data.permissions}
                    onFocusPane={onFocusPane}
                    onClosePane={onClosePane}
                    onResize={onResizePanes}
                    renderFile={renderFile}
                    renderObserve={renderObserve}
                    renderPage={renderPage}
                    renderRemote={renderRemote}
                    chats={chatPanes}
                    onChatClose={onClosePane}
                    onChatRestart={onChatRestart}
                    onChatHintDismiss={onChatHintDismiss}
                    onEndedResume={resumeEnded}
                    onEndedDismiss={onEndedDismiss}
                  />
                  {/* The chats of the last few tabs shown as chats stay drawn,
                    * hidden and asking nothing (components/KeptViews): back to
                    * one, it is as it was left, not read again from the top. */}
                  <KeptViews current={showChat && focused ? focused.sessionId : undefined} alive={keepView}>
                  {showChat && focused && (chatPanes.has(focused.sessionId) && current ? (
                    // A chat on its conversation (ADR-071): the way out above
                    // it, and the ended state over it, as its terminal had.
                    <div className="app-slab absolute inset-0 z-10 flex flex-col">
                      {chatPanes.get(focused.sessionId)?.hint && !chatPanes.get(focused.sessionId)?.ended && (
                        <ChatHint text={chatPanes.get(focused.sessionId)!.hint!} onDismiss={onChatHintDismiss} />
                      )}
                      <div className="relative min-h-0 flex-1">
                        <ChatView
                          key={focused.sessionId}
                          sessionId={focused.sessionId}
                          earlier={clearedBefore}
                          canType={!!focusedSession && focusedSession.owned && focusedSession.status !== 'ended' && !focusedSession.detached}
                          ended={!!focusedSession && (focusedSession.status === 'ended' || !!focusedSession.detached)}
                          foldKeys
                          chat
                          agent={focusedSession?.agent}
                          session={focusedSession}
                          subscription={focusedSession?.subscription}
                          prompt
                          desk
                          onOpenTerminal={openTerminalView}
                          className="absolute inset-0"
                        />
                        {chatPanes.get(focused.sessionId)?.ended && (
                          <ChatEnded visible onClose={() => onClosePane(current.id, focusedLeaf(current).id)} onRestart={() => onChatRestart(focused.sessionId)} />
                        )}
                      </div>
                    </div>
                  ) : (
                    <ChatView
                      key={focused.sessionId}
                      sessionId={focused.sessionId}
                      earlier={clearedBefore}
                      canType={!!focusedSession && focusedSession.owned && focusedSession.status !== 'ended' && !focusedSession.detached}
                      ended={!!focusedSession && (focusedSession.status === 'ended' || !!focusedSession.detached)}
                      agent={focusedSession?.agent}
                      session={focusedSession}
                      subscription={focusedSession?.subscription}
                      prompt
                      desk
                      // The raw keys behind a Keys button, as in a chat: a
                      // menu only the terminal draws is a switch away.
                      foldKeys
                      onOpenTerminal={openTerminalView}
                      className="app-slab absolute inset-0 z-10"
                    />
                  ))}
                  </KeptViews>
                  {changesView && (
                    <ChangesView
                      key={`${changesView.projectId}:${changesView.worktree}`}
                      target={changesView}
                      title={changesView.title}
                      sessionId={changesView.sessionId}
                      onClose={() => setChangesView(null)}
                      onOpenFile={(p) => openFile(changesView.projectId, changesView.worktree, p)}
                      handoff={changesHandoff}
                      className="absolute inset-0 z-20"
                    />
                  )}
                  {compare && (
                    <AttemptsCompare
                      key={compare.group}
                      group={compare.group}
                      title={compare.title}
                      dotFor={(id) => { const x = sessionsById.get(id); return x ? dotOf(x, data.permissions.has(id)) : undefined }}
                      onClose={() => setCompare(null)}
                      onOpen={(v) => {
                        const at = placeOf(v.session_id)
                        const s = sessionsById.get(v.session_id)
                        if (s) openSession(s, at?.node.project.id ?? activeProjectId)
                        else location.hash = `#/session/${encodeURIComponent(v.session_id)}`
                      }}
                      onReview={source === 'api' ? (v) => {
                        const at = placeOf(v.session_id)
                        if (!at) { setToast('Its copy is not in the sidebar any more.'); return }
                        setCompare(null)
                        onOpenChanges(at.node.project.id, at.w)
                      } : undefined}
                      className="absolute inset-0 z-20"
                    />
                  )}
                  {!current && (
                    <EmptyWorkspace
                      first={newcomerBox ? <FirstAgentHome onStart={onFirstChat} onFolder={() => onNewAgent()} onSetup={onSetupAgent} elsewhere={!!quickTarget().id} /> : undefined}
                      project={activeProject}
                      hasProjects={model.projects.length > 0}
                      onNewAgent={() => onNewAgent()}
                      onNewShell={() => onNewShell()}
                      onAddProject={onAddProject}
                      work={source === 'api' && activeProject?.root ? (
                        <WorkHere
                          key={activeProject.id}
                          project={activeProject}
                          onStart={(agent) => startAgentHere(activeProject.id, activeProject.root, agent)}
                          onMore={() => onNewAgent(activeProject.id)}
                          onSetup={onSetupAgent}
                        />
                      ) : undefined}
                      terminal={!startHere.home && !startHere.checklist}
                      instructions={source === 'api' && activeProject?.root ? (
                        <>
                          <ProjectInstructions key={activeProject.id} project={activeProject} />
                          {/* A project's Team (ADR-131): its own component, one mount point. */}
                          <ProjectTeam key={`team:${activeProject.id}`} project={activeProject} onOpen={(id, title) => { openTab({ kind: 'session', sessionId: id }, activeProject.id, title); data.refresh() }} />
                        </>
                      ) : undefined}
                      repos={source === 'api' && activeProject && isMultiRepo(activeProject) ? (
                        <ProjectRepos project={activeProject} projects={model.projects.map((n) => n.project)} />
                      ) : undefined}
                      cleanup={source === 'api' && activeProject?.kind === 'repo' ? (
                        <CleanupLine
                          projectId={activeProject.id}
                          refreshKey={worktreesKey(activeProject)}
                          onReview={(paths) => onReviewCopies(activeProject.id, paths)}
                          onRemoved={onCopiesRemoved}
                          className="px-3"
                        />
                      ) : undefined}
                      recent={activeProject?.root ? (
                        <RecentInProject
                          key={`${activeProject.root}:${data.sessions.length}`}
                          root={activeProject.root}
                          repos={activeProject.repos?.map((r) => r.path)}
                          permissions={data.permissions}
                          onOpen={(s) => openSession(s, activeProject.id)}
                          onContinued={(id, title) => { openTab({ kind: 'session', sessionId: id }, activeProject.id, title); data.refresh() }}
                        />
                      ) : undefined}
                    />
                  )}
                </div>
                {promptCard && !showChat && !prefs.inspector && focused && (
                  <div className="shrink-0 border-t border-[var(--app-hairline)] px-3 empty:hidden [&>*]:mb-2">
                    <PermissionPrompt sessionId={focused.sessionId} />
                  </div>
                )}
              </div>
              {/* Pinned, the Pipeline fills its tab: no dashboard header, the
                * page at the dashboard's width. Kept mounted while its tab is
                * in the strip, so it comes back where it was left; hidden, it
                * asks nothing (ScreenShown, PipelineView's visible). */}
              {ws.pipelinePinned && (
                <div data-pipeline-view className="app-scroll absolute inset-0 overflow-y-auto bg-bg" hidden={!pipelineShown}>
                  {/* No dashboard header here: the bar says where this is and leads back. */}
                  <TabPageBar title={pageTitle(pipelineRoute)} onDashboard={onDashboard} />
                  <ErrorBoundary label="Pipeline">
                    <ScreenShown.Provider value={pipelineShown}>
                      <PipelineHostContext.Provider value={pipelineHost}>
                        <div className="mx-auto w-full max-w-[1600px] p-3">
                          <Suspense fallback={null}>
                          <PipelineScreen
                            repo={pipelineRoute.name === 'pipeline' ? pipelineRoute.repo : undefined}
                            of={pipelineRoute.name === 'pipeline' ? pipelineRoute.of : undefined}
                            pr={pipelineRoute.name === 'pipeline' ? pipelineRoute.pr : undefined}
                          />
                          </Suspense>
                        </div>
                      </PipelineHostContext.Provider>
                    </ScreenShown.Provider>
                  </ErrorBoundary>
                </div>
              )}
              {/* Kept mounted behind the terminals once opened, so it comes
                * back where it was left (lib/screenPlace.ts); hidden, it asks
                * nothing and its clocks stop. */}
              {(ws.dashboard || dashboardShown) && (
                <div ref={dashScroll} data-dashboard-view className="app-scroll absolute inset-0 overflow-y-auto bg-bg" hidden={!dashboardShown}>
                  {/* Settings' own × and Escape close it as its tab's × does (lib/settingsClose.ts). */}
                  <CloseSettingsContext.Provider value={closeDashboard}>
                    {/* Settings → Agents → Subscriptions types a sign-in into a shell tab (ADR-048). */}
                    <SetupShellContext.Provider value={onSetupAgent}>
                      {/* The setup checklist's Add and Start an agent there (ADR-099). */}
                      <AppActionsContext.Provider value={appActions}>
                        <Suspense fallback={null}>
                          <PipelineHostContext.Provider value={pipelineHost}>
                            <Dashboard route={dashboardRoute} inApp shown={dashboardShown} scroller={getDashScroll} />
                          </PipelineHostContext.Provider>
                        </Suspense>
                      </AppActionsContext.Provider>
                    </SetupShellContext.Provider>
                  </CloseSettingsContext.Provider>
                </div>
              )}
            </div>
            {/* Hidden, not unmounted, behind the Dashboard or a page or
              * files tab: its kept bodies wait there (components/KeptViews). */}
            {/* A newcomer's one box stands alone: no empty inspector beside it. */}
            {prefs.inspector && !(newcomerBox && !current) && (
              <Activity mode={workspaceShown && !focusedPage && !focusedFiles && !focusedRemote ? 'visible' : 'hidden'}>
              <div className="h-full shrink-0" style={{ width: 'var(--app-inspector-w)' }}>
                {/* The cockpit's Release rows open a session's tab, as the Pipeline's do. */}
                <PipelineHostContext.Provider value={pipelineHost}>
                {/* The Connectors section's Connect types a sign-in into a shell tab. */}
                <SetupShellContext.Provider value={onSetupAgent}>
                <Inspector
                  session={inspectedSession}
                  project={focusedProject}
                  sessionId={focusedFile ? undefined : inspectedId}
                  hasPermission={inspectedInside ? data.permissions.has(inspectedInside.session_id) : !!inspectedId && data.permissions.has(inspectedId)}
                  showPrompt={inspectedInside ? true : promptCard && !showChat}
                  inside={focusedFile ? undefined : inspectedInside}
                  shellName={current && focused && namingLeaf(current).target.sessionId === focused.sessionId ? labels.get(current.id)?.shellName : undefined}
                  onClose={() => setPrefs((p) => ({ ...p, inspector: false }))}
                  onDetach={detach}
                  editors={editors}
                  onOpenInEditor={openInEditor}
                  onReviewChanges={focusedWorktree?.repo ? () => onOpenChanges(focusedWorktree.projectId, focusedWorktree.w) : undefined}
                  onOpenFile={focusedWorktree?.repo ? (p) => openFile(focusedWorktree.projectId, focusedWorktree.w.isMain ? '' : focusedWorktree.w.key, p) : undefined}
                  summary={data.summary}
                  onCompare={inspectedAgent?.attempt_group ? () => onCompare(inspectedAgent) : undefined}
                  onOpenPRs={inspectedAgent ? (pr?: number) => openPipeline(inspectedAgent, pr) : undefined}
                  keep={keepView}
                />
                </SetupShellContext.Provider>
                </PipelineHostContext.Provider>
              </div>
              </Activity>
            )}
          </div>
        </main>
      </div>
      {/* With the sidebar open the strip leaves the plan windows out (the inspector has them, one row per subscription); the day's spend is never here. */}
      {/* The GitHub star ask sits above the status strip, never over a
        * terminal; the share toast floats (lib/nudges.ts, one at a time). */}
      {/* How to move around, once, when there is somewhere to move: two
        * tabs or more (owner, 2026-12-16: never on the first open). A line in
        * the flow above the strips, so it covers neither a terminal nor a banner. */}
      {workspaceShown && keysHintDue(numberedTabs(ws.tabs).length) && <KeysHint isMac={isMac} onAllKeys={() => setSheet({ kind: 'keys' })} />}
      <SetupStrip app />
      <ReadyServerStrip />
      <BrainCloudStrip />
      {/* The first open of a new install: first Caprock, or link this one to another. */}
      <FirstRunWelcome />
      {/* The sessions already here from other agent tools: a new install's first open only. */}
      <OtherAppsStrip busy={data.permissions.size > 0} sessions={data.sessions.length} />
      {/* A survey question, never while a session waits on a permission prompt (ADR-062). */}
      <OfferStrip busy={data.permissions.size > 0} />
      <StarStrip app />
      <BrainCaptureHost />
      <ShareMoment />
      <StatusStrip summary={data.summary} pane={focused ? paneStatus[focused.sessionId] : undefined} session={focused?.kind === 'session' && workspaceShown ? focusedSession : undefined} front={focused?.kind === 'session' ? focused.sessionId : undefined} version={version} figures={!prefs.sidebar} sessions={data.sessions} onOpenSession={openSessionById} />
      <AppUpdateToast />
      <ContinuedToast />
      {/* A start that ended in its first seconds (#1086). */}
      <StartExitToast />
      {/* Another computer asking to control this one (ADR-067). */}
      <ComputerAsks />
      {/* A session asking to hand another a task on the user's behalf (ADR-127). */}
      <HandOverAsks />
      <LiveShareHost />
      <MoveHost onMoved={onSessionMoved} />
      {isTauri() && <AppUpdateAsk />}
      {isTauri() && <AppAutoUpdate />}

      {feedbackAt !== null && <FeedbackDialog screen={feedbackAt} onClose={() => setFeedbackAt(null)} />}
      {!toast && <SentToast note={sentNote} onShow={openSessionById} onClose={closeSent} />}
      {toast && (
        <div role="status" className="app-fade-in pointer-events-none fixed inset-x-0 bottom-10 z-50 flex justify-center px-4">
          <p className="pointer-events-auto max-w-[560px] rounded-[10px] border border-[var(--app-hairline-strong)] bg-panel px-4 py-2.5 text-[12.5px] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)]">{toast}</p>
        </div>
      )}
      {sheet?.kind === 'agent' && (
        <NewAgentSheet
          projects={model.projects.map((n) => n.project).filter((p) => p.root || p.id === sheet.projectId)}
          projectId={sheet.projectId}
          cwd={sheet.cwd}
          prompt={sheet.prompt}
          worktree={sheet.worktree}
          here={sheet.here}
          fromGitHub={sheet.fromGitHub}
          machine={sheet.machine}
          lastMachine={sheet.lastMachine}
          onStartedOn={(machine, sessionId, title) => openRemote(machine, sessionId, title)}
          onClose={() => setSheet(null)}
          onSetup={onSetupAgent}
          onProjectAdded={() => refresh()}
          onNewProject={source === 'api' ? (prompt) => setSheet({ kind: 'new-project', prompt }) : undefined}
          onStarted={(id, projectId, title) => { sheet.onStarted?.(); openTab({ kind: 'session', sessionId: id }, projectId, title); data.refresh() }}
          onAttempts={onAttempts}
        />
      )}
      {sheet?.kind === 'quick-chat' && (
        <QuickChatSheet
          agents={spawnable}
          machines={quickMachines}
          machine={sheet.machine ?? quickTarget().id}
          machineHint={sheet.machine === undefined ? quickTarget().why : undefined}
          consentAsked={sheet.consent}
          onClose={closeSheet}
          onSetup={onSetupAgent}
          onStart={(c) => { setSheet(null); void startQuickChat(c) }}
        />
      )}
      {sheet?.kind === 'new-project' && (
        <ProjectWizard
          projects={model.projects.map((n) => n.project)}
          onClose={closeSheet}
          onCreated={(id) => { refresh(); dispatch({ type: 'project', projectId: id }) }}
          onStartAgent={(id) => setSheet({ kind: 'agent', projectId: id, prompt: sheet.prompt })}
          onMoreWays={() => setSheet({ kind: 'project', mode: 'clone' })}
          onFromTemplate={isPairedDevice() ? undefined : onFromTemplate}
        />
      )}
      {sheet?.kind === 'template' && (
        <TemplateProjectSheet
          projects={model.projects.map((n) => n.project)}
          job={tpl.job}
          op={tpl.op}
          onClose={closeSheet}
          onSubmitted={tpl.submit}
          onOp={tpl.setOp}
          onStartAgent={(job) => { tpl.reset(); setSheet({ kind: 'agent', projectId: job.projectId, cwd: job.cwd, here: true, prompt: job.prompt }) }}
          onReset={tpl.reset}
        />
      )}
      {sheet?.kind === 'project' && (
        <AddProjectSheet
          source={data.source}
          projects={model.projects.map((n) => n.project)}
          initialMode={sheet.mode}
          ops={data.ops}
          onClose={closeSheet}
          onAdded={onProjectAdded}
          onAddLocal={(p) => { data.addLocal(p); dispatch({ type: 'project', projectId: `dir:${p.root}` }) }}
        />
      )}
      {folderMenu && <EditorMenu at={folderMenu} editors={editors} onClose={closeFolderMenu} onError={setToast} />}
      {sheet?.kind === 'copies' && <CopiesSheet key={sheet.projectId} projectId={sheet.projectId} name={sheet.name} preselect={sheet.preselect} onClose={closeSheet} onChanged={refresh} />}
      {sheet?.kind === 'add-repo' && projectsById.get(sheet.projectId) && (
        <AddRepoSheet key={sheet.projectId} project={projectsById.get(sheet.projectId)!} onClose={closeSheet} onChanged={refresh} />
      )}
      {sheet?.kind === 'keys' && <ShortcutsSheet isMac={isMac} onClose={closeSheet} />}
      {sheet?.kind === 'share' && <ShareDialog onClose={closeSheet} />}
      {sheet?.kind === 'files' && (
        <FilePicker
          target={sheet}
          title={sheet.title}
          onClose={closeSheet}
          onOpen={(p) => openFile(sheet.projectId, sheet.worktree, p)}
        />
      )}
      {closing?.kind === 'tab' && (
        <CloseShellConfirm
          busy={closing.plan.busy}
          onStop={() => { setClosing(null); finishClose(closing.tabId, closing.paneId, [...closing.plan.stop, ...closing.plan.busy], closing.chats) }}
          onKeep={() => { setClosing(null); finishClose(closing.tabId, closing.paneId, closing.plan.stop, closing.chats) }}
          onCancel={() => setClosing(null)}
        />
      )}
      {closing?.kind === 'chat' && (
        <CloseChatConfirm
          onStop={() => { setClosing(null); void closeAgents(closing.tabId, closing.paneId, [...closing.chat.stop, ...closing.chat.busy]) }}
          onKeep={() => { setClosing(null); void closeAgents(closing.tabId, closing.paneId, closing.chat.stop) }}
          onCancel={() => setClosing(null)}
        />
      )}
      {closing?.kind === 'agent' && (
        <CloseAgentChoice
          title={closing.title}
          many={closing.agents.active.length > 1}
          idle={closing.idle}
          onKeep={() => {
            // The ones working or waiting keep on; an idle one beside them in a split ends.
            setClosing(null); void closeEnding(closing.tabId, closing.paneId, closing.chats, closing.agents.all.filter((id) => !closing.agents.active.includes(id)))
          }}
          onEnd={() => { setClosing(null); void closeEnding(closing.tabId, closing.paneId, closing.chats, closing.agents.all) }}
          onCancel={() => setClosing(null)}
        />
      )}
      {closing?.kind === 'agent-busy' && (
        <CloseChatConfirm
          agent
          onStop={() => { setClosing(null); void closeEnding(closing.tabId, closing.paneId, closing.chats, closing.agents.all) }}
          onKeep={() => { setClosing(null); void closeShells(closing.tabId, closing.paneId, closing.chats) }}
          onCancel={() => setClosing(null)}
        />
      )}
      {closing?.kind === 'chats' && (
        <CloseChatConfirm
          closed={closing.busy.length}
          onStop={() => { setClosing(null); stopChats(closing.busy) }}
          onKeep={() => setClosing(null)}
          onCancel={() => setClosing(null)}
        />
      )}
      {closing?.kind === 'project' && (
        <CloseShellConfirm
          busy={closing.plan.busy}
          project={closing.name}
          onStop={() => {
            const all = [...closing.plan.stop, ...closing.plan.busy]
            setClosing(null); stopShells(all); closing.resolve({ cancelled: false, stopped: all.length })
          }}
          onKeep={() => { setClosing(null); stopShells(closing.plan.stop); closing.resolve({ cancelled: false, stopped: closing.plan.stop.length }) }}
          onCancel={() => { setClosing(null); closing.resolve({ cancelled: true, stopped: 0 }) }}
        />
      )}
      <BugReportSheet open={sheet?.kind === 'bug'} onClose={closeSheet} />
      {sheet?.kind === 'palette' && <CommandPalette items={paletteItems} fallback={paletteFallback} search={paletteSearch} onClose={closeSheet} />}
      {sheet?.kind === 'preview' && (
        <PhonePreviewPalette
          key={sheet.mode}
          mode={sheet.mode}
          onPreview={openPreview}
          onAskUrl={() => setSheet({ kind: 'preview', mode: 'url' })}
          onClose={closeSheet}
          sessionName={previewSessionName}
        />
      )}
      {sheet?.kind === 'saved' && <CommandPalette label="Run saved" placeholder="Run a saved prompt or command…" items={[...savedItems, { ...manageSaved, group: 'Saved' }]} onClose={closeSheet} />}
    </div>
    </ShowShellContext.Provider>
  )
}

/** A project's worktrees as one string: the cleanup line asks again when it changes. */
function worktreesKey(p?: Project): string {
  return (p?.worktrees ?? []).map((w) => `${w.path}@${w.branch}:${w.changed ?? 0}`).join('|')
}

function EmptyWorkspace({
  first,
  project,
  hasProjects,
  onNewAgent,
  onNewShell,
  onAddProject,
  work,
  terminal = true,
  repos,
  instructions,
  recent,
  cleanup,
}: {
  /** A newcomer's one box (components/StartHere.tsx), in place of the page's own content. */
  first?: React.ReactNode
  project?: Project
  hasProjects: boolean
  onNewAgent: () => void
  onNewShell: () => void
  onAddProject: () => void
  /** The project's one primary action, Start an agent here (components/WorkHere.tsx):
   *  New terminal and Add a project become small links under it. */
  work?: React.ReactNode
  /** New terminal is offered; hidden while Start here guides a newcomer (⌘T still works). */
  terminal?: boolean
  /** A multi-repo project's repositories and their split (ADR-055). */
  repos?: React.ReactNode
  /** What the project's agents are told: Caprock's instructions and the repository's own files. */
  instructions?: React.ReactNode
  /** The project's recent sessions, to carry one on from here. */
  recent?: React.ReactNode
  /** Finished copies: "3 copies done · Clean up" (components/CleanupLine). */
  cleanup?: React.ReactNode
}) {
  if (first) {
    return <div className="app-slab app-scroll absolute inset-0 flex items-center justify-center overflow-y-auto px-8 py-8">{first}</div>
  }
  return (
    <div className="app-slab app-scroll absolute inset-0 flex items-center justify-center overflow-y-auto px-8 py-8">
      <div className="grid w-full max-w-[520px] grid-cols-[minmax(0,1fr)] gap-6">
        <div className="grid gap-1.5">
          <h1 className="text-[28px] font-semibold leading-tight tracking-[-0.02em] text-fg">
            {project ? project.name : hasProjects ? 'Pick a project' : 'Add a project to begin'}
          </h1>
          <p className="mono truncate text-[12px] text-fg-faint">
            {project ? `${project.root}${project.branch ? ` · ${project.branch}` : ''}` : 'Every folder you work in, its branches and its sessions, in one place.'}
          </p>
        </div>
        {project && work ? (
          <>
            {work}
            <div data-project-links className="-mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 px-1">
              {terminal && <EmptyLink icon={<TerminalIcon size={13} />} label="New terminal" hint={keys('⌘T')} title={TERMINAL_TIP} onClick={onNewShell} />}
              <EmptyLink icon={<FolderPlusIcon size={13} />} label="Add a project" hint={keys('⌘O')} title={ADD_PROJECT_TIP} onClick={onAddProject} />
            </div>
          </>
        ) : (
          <div className="grid gap-1">
            {project && <EmptyAction icon={<PlusIcon size={15} />} label="New agent" hint={keys('⇧⌘N')} title={`Start an agent in ${project.name}: a new session that works in its folder`} onClick={onNewAgent} />}
            {project && terminal && <EmptyAction icon={<TerminalIcon size={15} />} label="New terminal" hint={keys('⌘T')} title={TERMINAL_TIP} onClick={onNewShell} />}
            <EmptyAction icon={<FolderPlusIcon size={15} />} label="Add a project" hint={keys('⌘O')} title={ADD_PROJECT_TIP} onClick={onAddProject} />
          </div>
        )}
        {instructions}
        {repos}
        {cleanup}
        {recent}
      </div>
    </div>
  )
}

const TERMINAL_TIP = 'A command line in this project’s folder, for typing commands yourself'
const ADD_PROJECT_TIP = 'Add another folder to work in: one on this computer, a new one, or a copy of a repository'

/** A small secondary action under Start an agent here. */
function EmptyLink({ icon, label, hint, title, onClick }: { icon: React.ReactNode; label: string; hint: string; title: string; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} title={`${title} (${hint})`} className="flex h-[26px] items-center gap-1.5 rounded-[6px] px-1 text-[12.5px] text-fg-muted hover:text-fg">
      <span className="text-fg-faint">{icon}</span>
      <span>{label}</span>
      <kbd className="mono text-[11px] text-fg-faint">{hint}</kbd>
    </button>
  )
}

function EmptyAction({ icon, label, hint, title, onClick }: { icon: React.ReactNode; label: string; hint: string; title?: string; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} title={title} className="app-row flex h-[38px] items-center gap-3 rounded-[8px] px-3 text-left text-[13.5px] text-fg">
      <span className="text-fg-muted">{icon}</span>
      <span className="flex-1">{label}</span>
      <kbd className="mono text-[11.5px] text-fg-faint">{hint}</kbd>
    </button>
  )
}

/** A field the user types text into, other than a terminal's own input. */
function isTextField(t: EventTarget | null): boolean {
  if (!(t instanceof HTMLElement)) return false
  if (t.classList.contains('xterm-helper-textarea')) return false
  return t.isContentEditable || t instanceof HTMLTextAreaElement || (t instanceof HTMLInputElement && !['checkbox', 'radio', 'button', 'submit', 'range', 'color'].includes(t.type))
}

/** Whether the sidebar groups sessions by project ('on', the default) or lists them flat ('off'): this viewer's. */
