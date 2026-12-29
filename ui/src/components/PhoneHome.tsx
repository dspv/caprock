/**
 * The phone home: what Caprock opens to at phone width — the home-screen app
 * above all (owner, 2026-10-13: "I really miss a Caprock app on the phone
 * with quick access — to start new chats, save stuff", translated).
 *
 * Layout B of the two drawn that day, picked by the owner: what waits on you
 * at the top, then the sessions to continue and what was saved. There is no
 * chat field here (owner, 2026-12-10): **New chat** beside the Chats fold
 * opens the new chat's own screen (screens/NewChat), where the model is
 * picked and Save to Inbox is under +. **New agent**, one full-width button
 * above Chats (owner, 2026-12-16, translated: "On my phone I can't start an
 * agent session, only a chat — that's very, very bad"), opens the New agent
 * sheet: computer, project, agent, first message, Start — a real Claude Code
 * or Codex session on the computer, opened on the phone at once. Save opens
 * from a shortcut and from another app's share.
 *
 * Light on purpose: the sessions list, the projects, the Inbox, the release
 * plan and the plan windows — no charts. Continue, Releases and Saved fold to
 * one line each, kept per device (owner, 2026-10-21); the Limits line is read
 * on opening and on a pull only. Share your week (the Week card to the
 * phone's share menu) and the full dashboard are the last two rows. Spec:
 * .ai/04-ui.md § The phone home.
 */
import { useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { NOW_LIVE_MS, ScreenShown } from '@/lib/refresh'
import { useLiveLink } from '@/lib/live'
import { PREFETCH_TOP, prefetchChats } from '@/lib/chatLoad'
import { api, errText, isPairedDevice, type ChatList, type InboxItem, type SessionSummary, type SpawnRequest, type Subscription } from '@/lib/api'
import { chatModelLabel, chatTitle, isChat } from '@/lib/chats'
import { href, navigate } from '@/lib/router'
import { useApi } from '@/lib/useApi'
import { useCanControl } from '@/lib/useCanControl'
import { useNow } from '@/lib/useNow'
import { PULL_PX, usePullToRefresh } from '@/lib/phone'
import { fmtAgo } from '@/lib/format'
import { projectLabels } from '@/lib/sessionLabels'
import { projectsApi, type Project } from '@/lib/projects'
import { downscalePhoto } from '@/lib/downscale'
import { attachRefusal, attachRefusalOf, isPhotoFile } from '@/lib/attach'
import { AttachPicker } from './AttachPicker'
import { isInboxImage, useInbox, useInboxThumb } from '@/lib/inbox'
import {
  continueCounts, continueRows, INSTALL_HINT_KEY, installWay, isStandalone, keepFolds, limitsGlance, messageWith, openFromHash,
  readFolds, rowMeta, savedSummary, sharedFromSearch, waitingOnYou,
  type ContinueSource, type FoldKey, type InstallWay, type LimitPart, type LimitsGlance, type Tone,
} from '@/lib/phonehome'
import { AgentGlyph } from './AgentMarks'
import { NeedChip } from './NeedChip'
import { sessionTitle } from '@/lib/sidebar'
import { rememberSessions } from '@/lib/sessionPeek'
import { needsYou, reasonsSentence } from '@/lib/needs'
import { STALLED_TIP, stalledAge, stalledWord } from '@/lib/stalled'
import { backgroundShort, backgroundWait, phoneHealth } from '@/lib/cockpit'
import { agentLabel, isCustomAgent, startable, useAgentCatalog, type SpawnAgent } from './AgentPicker'
import { CaprockMark, ChatIcon, ChatPlusIcon, ChevronIcon, CloseIcon, FolderIcon, InboxIcon, PaperclipIcon, SearchIcon, TerminalIcon } from './AppIcons'
import { FileKindIcon } from './FileChip'
import { fileKind } from '@/lib/filepaths'
import { PermissionPrompt } from './PermissionPrompt'
import { EndableRow, useEndedHere, type EndedHere } from './PhoneEnd'
import { BottomSheet, FoldHeader } from './PhoneParts'
import { PhoneShareWeek } from './PhoneShareWeek'
import { PhoneReleases } from './PhoneReleases'
import { AddSubscriptionHint, subscriptionsFor, useSubscriptionList } from './SubscriptionPicker'
import { chosenId, hasSubscriptions, leftText } from '@/lib/subscriptions'
import { SUBAGENT_MODELS, rememberSubagentModel, rememberedSubagentModel, type SubagentModel } from '@/lib/subagentModel'
import { agentChoices, computerChoices, defaultAgent, newAgentAccess, REOPEN_NEW_AGENT, searchProjects, startLabel, VIEW_ONLY_WHY } from '@/lib/phoneAgent'
import { machineSwitch } from '@/lib/machineswitch'
import { modeWords, useSpawnModePreference } from '@/lib/permissionMode'

/** The last project, agent and sign-in a chat was started on from here. */
const CHOICE_KEY = 'caprock.phone.choice'
interface Choice { root: string; agent: SpawnAgent; subscription: string }

function readChoice(): Partial<Choice> {
  try { return JSON.parse(localStorage.getItem(CHOICE_KEY) ?? '{}') as Partial<Choice> } catch { return {} }
}
function keepChoice(c: Choice) {
  try { localStorage.setItem(CHOICE_KEY, JSON.stringify(c)) } catch { /* not remembering is fine */ }
}

/** A photo or file picked to go with a message or a save, before it is sent.
 *  `url` is a photo's preview; '' for any other file, shown by its name. */
export interface Picked { file: File; url: string }

/** A file's bytes as base64, in chunks: one call over a large array blows the argument limit. */
async function base64Of(file: Blob): Promise<string> {
  const buf = new Uint8Array(await file.arrayBuffer())
  let bin = ''
  for (let i = 0; i < buf.length; i += 8192) bin += String.fromCharCode(...buf.subarray(i, i + 8192))
  return btoa(bin)
}

async function uploads(photos: readonly Picked[]): Promise<{ name: string; type: string; data: string }[]> {
  const out = []
  for (const p of photos) {
    const f = await downscalePhoto(p.file)
    out.push({ name: f.name || 'photo.jpg', type: f.type, data: await base64Of(f) })
  }
  return out
}

/** A project's id as the Inbox stores it: a listed project's number, else 0. */
function projectNumber(p?: Project): number {
  return p && /^\d+$/.test(p.id) ? Number(p.id) : 0
}

/** Projects with the most recently used first, pinned ahead of the rest. */
function byUse(list: readonly Project[]): Project[] {
  return list
    .filter((p) => !p.archived_at)
    .slice()
    .sort((a, b) => Number(!!b.pinned) - Number(!!a.pinned) || (b.last_activity ?? 0) - (a.last_activity ?? 0) || a.name.localeCompare(b.name))
}

/**
 * The agents this screen offers: installed and ready, and on a phone only the
 * ones Caprock knows by name — the daemon refuses a phone a custom one.
 */
function useAgents() {
  const catalog = useAgentCatalog()
  const paired = isPairedDevice()
  const agents = startable(catalog.entries).filter((a) => !(paired && isCustomAgent(a)))
  return { agents, entries: catalog.entries, loaded: catalog.loaded }
}

/** The photos and files, pasted where the agent can read them, as the paths a
 *  message names. A refused one stops the start, with its name and the
 *  daemon's reason (an unsupported type, over 10 MB). */
export async function pastedPaths(photos: readonly Picked[]): Promise<string[]> {
  const paths: string[] = []
  for (const p of photos) {
    const f = await downscalePhoto(p.file)
    try {
      const { path } = await api.paste({ name: f.name || 'photo.jpg', type: f.type, data: await base64Of(f) })
      paths.push(path)
    } catch (e) {
      throw new Error(attachRefusal({ name: p.file.name || 'photo', size: f.size }, e))
    }
  }
  return paths
}

/**
 * Where a session starts: a listed project, or any folder under home — one
 * the folder browser picked, or a new one the spawn makes (`create`, one
 * level, its parent already there: the daemon's makeProjectDir).
 */
interface Place { cwd: string; create?: boolean; project?: boolean }

/** Starts an agent session in a place and opens it on the phone; the error, if any, for the caller to show.
 *  No mode, model or worktree is named: the computer's own defaults apply (the daemon
 *  starts a session that names no mode in Settings → Agents → New sessions → Start in). */
async function startAgent(place: Place, agent: SpawnAgent, subscription: string, text: string, photos: readonly Picked[], model = ''): Promise<void> {
  const paths = await pastedPaths(photos)
  const req: SpawnRequest = { cwd: place.cwd }
  if (place.create) req.create = true
  if (agent !== 'claude') req.agent = agent
  if (model) req.model = model
  if (subscription && hasSubscriptions(agent)) req.subscription = subscription
  // Where subagents run is remembered per folder.
  const subagents = agent === 'claude' ? rememberedSubagentModel(place.cwd) : ''
  if (subagents) req.subagent_model = subagents
  const prompt = messageWith(text, paths)
  if (prompt) req.prompt = prompt
  const res = await api.spawn(req)
  // A folder outside the projects keeps the project remembered last.
  keepChoice({ root: place.project ? place.cwd : (readChoice().root ?? ''), agent, subscription })
  navigate({ name: 'session', id: res.session_id, tab: 'chat' })
}

/** A folder's last name, whichever separator the computer uses. */
function baseName(p: string): string {
  const parts = p.replace(/[\\/]+$/, '').split(/[\\/]/)
  return parts[parts.length - 1] || p
}

/** A child of dir, joined with the separator dir already uses. */
function childPath(dir: string, name: string): string {
  const sep = dir.includes('\\') && !dir.includes('/') ? '\\' : '/'
  return dir.replace(/[\\/]+$/, '') + sep + name
}

/** Why a typed new folder name cannot be made, or '' when it can. */
export function newFolderProblem(name: string): string {
  const n = name.trim()
  if (!n) return ''
  if (/[\\/:]/.test(n)) return 'A folder name, not a path.'
  if (n.startsWith('.')) return 'A name that does not start with a dot.'
  return ''
}

/** The picks a session starts on in New agent. */
function useChatPicks(projects: readonly Project[]) {
  const { agents, entries, loaded } = useAgents()
  const subs = useSubscriptionList()
  const remembered = useMemo(readChoice, [])
  const [root, setRoot] = useState(remembered.root ?? '')
  const [agent, setAgent] = useState<SpawnAgent>((remembered.agent as SpawnAgent) ?? 'claude')
  const [sub, setSub] = useState(remembered.subscription ?? '')
  const project = projects.find((p) => p.root === root) ?? projects[0]
  // The last agent started from here while it is installed, else Claude Code, else Codex (lib/phoneAgent).
  const agentNow = (defaultAgent(agent, agents) || 'claude') as SpawnAgent
  const subsNow = subscriptionsFor(subs.all, agentNow)
  const subNow = subsNow.length ? chosenId(subsNow, sub) : ''
  return {
    project, setRoot, agent: agentNow, setAgent, agents, entries, loaded,
    subs: subsNow, sub: subNow, setSub,
  }
}

export function PhoneHome() {
  const canControl = useCanControl()
  const sessions = useApi(() => api.sessionsWithTotal(false, '', 60), [], { intervalMs: 5000, liveMs: NOW_LIVE_MS, keepUnchanged: true })
  const projectsRes = useApi(() => projectsApi.list(), [], { intervalMs: 60000 })
  const projects = useMemo(() => byUse(projectsRes.data ?? []), [projectsRes.data])
  const inbox = useInbox()
  const list = useMemo(() => sessions.data?.items ?? [], [sessions.data])
  const now = useNow(15000)
  const waiting = waitingOnYou(list)
  // Continue mirrors the computer's tabs, in their order (GET /v1/tabs, read
  // as often as the sessions, so a tab opened, closed or dragged on the Mac
  // follows within seconds); kept in this browser so a reopened page draws
  // the rows where they were instead of reading them anew.
  const tabs = useApi(() => api.tabs(), [], { intervalMs: 5000, cache: 'tabs:phone', liveMs: NOW_LIVE_MS, keepUnchanged: true })
  // Chats have their own section and screen (ADR-071); Continue is the work.
  const cont = useMemo(() => {
    const t = tabs.data && { ...tabs.data, items: (tabs.data.items ?? []).filter((s) => !isChat(s)) }
    return continueRows(t, !!tabs.error && !tabs.data, list.filter((s) => !isChat(s)))
  }, [tabs.data, tabs.error, list])
  const chats = useApi(() => api.chats({ limit: CHATS_READ }), [], { intervalMs: 5000, cache: 'chats:home', liveMs: NOW_LIVE_MS, keepUnchanged: true })
  // A row tapped here opens with its header already drawn (lib/sessionPeek).
  useEffect(() => { rememberSessions(list) }, [list])
  useEffect(() => { rememberSessions(tabs.data?.items) }, [tabs.data])
  useEffect(() => { rememberSessions(chats.data?.items) }, [chats.data])
  // The conversations at the top of Continue are asked for ahead while the
  // list is in sight, so opening one is often already answered (lib/chatLoad):
  // a paired phone only, where each open is a round trip through the relay —
  // never the computer's own dashboard. Asked again when the list's top
  // changes or it comes back into sight, each at most once a minute; never
  // on a timer.
  const shown = useContext(ScreenShown)
  const linkUp = useLiveLink().phase === 'live'
  const topIds = useMemo(() => cont.rows.slice(0, PREFETCH_TOP).map((s) => s.session_id).join('\n'), [cont.rows])
  // Ended from a row here: shown ended until the next read says so (components/PhoneEnd).
  const endedHere = useEndedHere()
  // A pull at the top of the home-screen app reads Releases and the Inbox
  // again (the sessions are read every few seconds anyway).
  const [pull, setPull] = useState(0)
  const reloadInbox = inbox.refresh
  // The plan windows: read on opening and on a pull, never on a timer or a
  // live tick (a phone pays for every read); the last answer is kept here.
  const limits = useApi(() => api.limits(), [], { live: false, cache: 'limits:phone' })
  const reloadLimits = limits.refresh
  const pulled = usePullToRefresh(() => { setPull((n) => n + 1); reloadInbox(); reloadLimits() }, useMemo(isStandalone, []))
  // Continue, Releases and Saved fold; kept on this device (lib/phonehome).
  const [folds, setFolds] = useState(readFolds)
  const toggle = (k: FoldKey) => setFolds((f) => { const next = { ...f, [k]: !f[k] }; keepFolds(next); return next })
  useEffect(() => {
    if (!shown || folds.continue || !linkUp || !topIds || !isPairedDevice()) return
    prefetchChats(topIds.split('\n'))
  }, [shown, folds.continue, linkUp, topIds])

  // A home-screen shortcut (#/?open=…) or another app's share (/?share=1…)
  // opens its sheet once, and the address is put back so a reload does not.
  const [sheet, setSheet] = useState<null | { kind: 'agent' } | { kind: 'save'; text: string; photos: Picked[] }>(() => {
    const shared = sharedFromSearch(window.location.search)
    if (shared) return { kind: 'save', text: shared.text, photos: [] }
    const open = openFromHash(window.location.hash)
    if (open === 'agent') return { kind: 'agent' }
    if (open === 'save') return { kind: 'save', text: '', photos: [] }
    return null
  })
  useEffect(() => {
    const clean = () => {
      const hash = window.location.hash
      const atHome = !hash || hash === '#' || hash === '#/' || hash.startsWith('#/?')
      // This kept screen can mount hidden when a tablet becomes narrow.
      // Only consume its own share or shortcut, never a session's tab query.
      if (atHome && (sharedFromSearch(window.location.search) || openFromHash(hash))) {
        try { window.history.replaceState(null, '', `${window.location.pathname}#/`) } catch { /* a sandboxed frame */ }
      }
    }
    clean()
    // A shortcut taken while the page is already open changes only the hash.
    const onHash = () => {
      const open = openFromHash(window.location.hash)
      if (!open) return
      setSheet(open === 'agent' ? { kind: 'agent' } : { kind: 'save', text: '', photos: [] })
      clean()
    }
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-4 pb-6">
      {pulled > 0 && (
        <div data-pull-hint aria-hidden style={{ height: Math.min(pulled, PULL_PX) }}
          className="-mb-4 flex items-end justify-center overflow-hidden text-[12px] text-fg-faint">
          {pulled >= PULL_PX ? 'Release to refresh' : 'Pull to refresh'}
        </div>
      )}
      {waiting[0] && <Waiting session={waiting[0]} others={waiting.slice(1)} now={now} />}
      <LimitsLine glance={limitsGlance(limits.data, now)} />
      <NewAgentButton canControl={canControl} onOpen={() => setSheet({ kind: 'agent' })} />
      <ChatsSection list={chats.data} now={now} canControl={canControl} ended={endedHere} />
      <Continue rows={cont.rows} tabbed={cont.tabbed} source={cont.source} now={now} loading={cont.source === 'reading' || (cont.source === 'live' && !sessions.data && !sessions.error)} canControl={canControl} ended={endedHere}
        folded={folds.continue} onToggle={() => toggle('continue')} />
      <PhoneReleases pull={pull} folded={folds.releases} onToggle={() => toggle('releases')} />
      <Saved items={inbox.items} now={now} canDelete={canControl} folded={folds.saved} onToggle={() => toggle('saved')} />
      {/* The Week card to the share menu: Threads, X, any app, with the
        * picture attached and nothing uploaded (components/PhoneShareWeek). */}
      <PhoneShareWeek />
      <a href="#/home" data-full-dashboard
        className="flex min-h-[56px] min-w-0 items-center gap-3 rounded-[12px] border border-border bg-panel px-3 py-2 text-fg no-underline active:bg-panel-2">
        <span className="min-w-0 flex-1">
          <span className="block text-[16px] font-medium leading-[1.3]">Full dashboard</span>
          <span className="block truncate text-[13px] text-fg-muted">New session, all projects and sessions, settings</span>
        </span>
        <span aria-hidden="true" className="shrink-0 text-fg-faint"><ChevronIcon size={16} /></span>
      </a>
      {sheet?.kind === 'agent' && <NewAgentSheet projects={projects} canControl={canControl} onClose={() => setSheet(null)} />}
      {sheet?.kind === 'save' && (
        <SaveSheet projects={projects} text={sheet.text} photos={sheet.photos} canSave={canControl} onClose={() => setSheet(null)} onSaved={() => { setSheet(null); inbox.refresh() }} />
      )}
      <InstallHint />
    </div>
  )
}

/**
 * The session that has needed you longest, answered here when it is a
 * permission prompt; the count is Needs you only, never Done, and the rest
 * are named by what they want (§ Needs you and Done).
 */
function Waiting({ session, others, now }: { session: SessionSummary; others: SessionSummary[]; now: number }) {
  const need = session.activity?.need
  return (
    <section aria-label="Needs you" className="rounded-[12px] border border-warn/50 bg-warn/10 p-3">
      <div className="flex items-center gap-2 text-[12px] font-medium uppercase tracking-[0.08em] text-warn">
        <span className="h-2 w-2 rounded-full bg-warn" /> Needs you · {others.length + 1}
      </div>
      <a href={href(isChat(session) ? { name: 'chat', id: session.session_id } : { name: 'session', id: session.session_id, tab: 'chat' })} className="mt-2 flex min-w-0 items-center gap-2 text-fg no-underline">
        <span data-needs-title className="min-w-0 truncate text-[16px] font-medium">{isChat(session) ? chatTitle(session) : sessionTitle(session)}</span>
        <NeedChip need={need} small />
        <span className="shrink-0 text-[12px] text-fg-faint">{fmtAgo(session.activity?.at || session.last_event_at, now)}</span>
        <span className="ml-auto shrink-0 text-[15px] font-medium text-accent">Open</span>
      </a>
      {/* Named as the Continue row below names it: the session's own name, then where it runs. */}
      {!isChat(session) && <div data-needs-project className="mt-0.5 truncate text-[14px] text-fg-muted">{session.project || 'unknown project'}</div>}
      {need?.text && <div className="mt-0.5 line-clamp-2 text-[14px] italic text-fg-muted [overflow-wrap:anywhere]">“{need.text}”</div>}
      <div className="mt-2"><PermissionPrompt sessionId={session.session_id} keys={false} /></div>
      {others.length > 0 && (
        <div data-needs-more className="mt-2 text-[13px] text-fg-muted">{others.length} more: {reasonsSentence(others)}</div>
      )}
    </section>
  )
}

const toneText = (t: Tone) => (t === 'danger' ? 'text-danger' : t === 'warn' ? 'text-warn' : '')
const toneBar = (t: Tone) => (t === 'danger' ? 'bg-danger' : t === 'warn' ? 'bg-warn' : 'bg-ok')

/**
 * One line, *Limits*: the plan's 5-hour window with its reset, and the weekly
 * one — amber from 80%, red from 95% — Codex's when Claude Code has none. A
 * tap opens Cost at its plan limits. Nothing is drawn while no window is known.
 */
function LimitsLine({ glance }: { glance?: LimitsGlance }) {
  if (!glance) return null
  const main: LimitPart = (glance.five ?? glance.week)!
  const mainLabel = glance.five ? '5h' : 'week'
  const week = glance.five ? glance.week : undefined
  return (
    <a href={href({ name: 'cost', section: 'limits' })} data-phone-limits aria-label="Plan limits: open Cost, limits"
      className="flex min-h-12 min-w-0 items-center gap-2.5 rounded-[12px] border border-border bg-panel px-3 text-fg no-underline active:bg-panel-2">
      <span className="shrink-0 text-[12px] font-medium uppercase tracking-[0.08em] text-fg-faint">Limits</span>
      <span className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden whitespace-nowrap text-[14px]">
        {glance.agent === 'codex' && <span className="shrink-0 text-fg-muted">Codex</span>}
        <span aria-hidden="true" className="h-1.5 w-[34px] shrink-0 overflow-hidden rounded-full bg-border-strong">
          <span className={`block h-full ${toneBar(main.tone)}`} style={{ width: `${Math.min(100, Math.max(0, main.pct))}%` }} />
        </span>
        <span data-limit-main className={`num shrink-0 font-medium ${toneText(main.tone)}`}>{mainLabel} {main.pct}%</span>
        {main.resetIn && <span className="min-w-0 flex-1 truncate text-fg-muted" title={`resets in ${main.resetIn}`}>· ↻ {main.resetIn}</span>}
        {week && <span data-limit-week className={`num ml-auto shrink-0 ${week.tone ? `font-medium ${toneText(week.tone)}` : 'text-fg-muted'}`}>week {week.pct}%</span>}
      </span>
      <span aria-hidden="true" className="shrink-0 text-fg-faint"><ChevronIcon size={14} /></span>
    </a>
  )
}

function healthDot(s: SessionSummary): string {
  if (s.status === 'ended') return 'bg-fg-faint'
  // Waiting on background work it started reads as working, never done (lib/cockpit backgroundWait).
  const h = phoneHealth(s)
  if (h === 'working') return 'bg-ok animate-pulse'
  if (h === 'waiting-on-you') return s.activity?.need?.reason === 'error' ? 'bg-danger' : 'bg-warn'
  if (h === 'done') return 'border-[1.5px] border-fg-faint bg-transparent'
  if (h === 'looping' || h === 'error') return 'bg-danger'
  return 'bg-fg-faint'
}

function healthWord(s: SessionSummary): string {
  if (s.status === 'ended') return 'ended'
  const bg = backgroundWait(s)
  if (bg) return backgroundShort(bg)
  const h = s.activity?.health
  return h === 'waiting-on-you' ? 'needs you' : h === 'done' ? 'done' : h === 'working' ? 'working' : h === 'looping' ? 'looping' : h === 'error' ? 'error' : 'idle'
}

/**
 * New agent: one full-width button above Chats that starts a real agent
 * session on the computer (owner, 2026-12-16, translated: "On my phone I
 * can't start an agent session, only a chat"). Always drawn; on a phone that
 * may only watch it is off, with the one line that says where control is
 * granted (lib/phoneAgent newAgentAccess).
 */
function NewAgentButton({ canControl, onOpen }: { canControl: boolean; onOpen: () => void }) {
  const access = newAgentAccess(canControl)
  return (
    <div>
      <button type="button" onClick={onOpen} disabled={!access.enabled} data-new-agent
        aria-describedby={access.why ? 'phone-new-agent-why' : undefined}
        className="flex min-h-12 w-full min-w-0 items-center justify-center gap-2 rounded-[12px] bg-accent px-3 text-[16px] font-semibold text-bg shadow-[0_6px_16px_-8px_var(--color-accent)] disabled:opacity-50 disabled:shadow-none">
        <TerminalIcon size={18} className="shrink-0" /> <span className="truncate">New agent</span>
      </button>
      {access.why && <p id="phone-new-agent-why" data-new-agent-why className="mt-1.5 px-1 text-[13px] leading-[1.4] text-fg-muted">{access.why}</p>}
    </div>
  )
}

/** Chats on the home: the newest few that are still running. */
const CHATS_SHOWN = 3
/** Chats read for the home, so a few ended ones at the top do not hide the running ones below. */
const CHATS_READ = 12

/**
 * Chats apart from the work, folded by default (owner, 2026-10-19: "chats
 * separately — a tab or a collapsible list", translated). Beside the fold,
 * New chat opens the new chat's screen (#/chats/new); an agent session
 * starts from New agent above. Unfolded: the running chats only, newest
 * first, and an Earlier row to the full list, where the ended ones are
 * (owner, 2026-12-10, translated: "from the home screen I want to see only
 * the active chats; the ended ones open by some tap").
 */
function ChatsSection({ list, now, canControl, ended }: { list?: ChatList; now: number; canControl: boolean; ended: EndedHere }) {
  const [open, setOpen] = useState(false)
  return (
    <section aria-label="Chats">
      <div className="flex items-stretch gap-1.5">
        <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}
          className="flex min-h-11 min-w-0 flex-1 items-center gap-2 rounded-[12px] border border-border bg-panel px-3 text-left text-[16px] font-medium text-fg">
          {/* The icon gives its room to the count on a phone narrower than 400px. */}
          <span className="inline-flex shrink-0 max-[399px]:hidden"><ChatIcon size={16} /></span>
          <span className="min-w-0 flex-1 truncate">Chats{list && list.chats > 0 ? ` · ${list.chats}` : ''}</span>
          <span aria-hidden="true" className={`text-fg-muted transition-transform ${open ? 'rotate-90' : ''}`}><ChevronIcon size={14} /></span>
        </button>
        <a href={href({ name: 'newChat' })}
          className="inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-full bg-accent pl-3 pr-4 text-[15px] font-semibold text-bg no-underline shadow-[0_6px_16px_-8px_var(--color-accent)]">
          <ChatPlusIcon size={18} /> New chat
        </a>
      </div>
      {open && (
        <div className="mt-2 grid grid-cols-[minmax(0,1fr)] gap-2">
          {list && <RecentChats list={list} now={now} canControl={canControl} ended={ended} />}
          {!canControl && (
            <p className="rounded-[12px] border border-border bg-panel p-3 text-[14px] leading-[1.4] text-fg-muted">
              This phone can read Caprock. To start chats and save from it, open the Caprock app on your computer: <span className="text-fg">Settings → Devices → Use on your phone</span>, then press <span className="text-fg">Allow control</span> next to this phone.
            </p>
          )}
        </div>
      )}
    </section>
  )
}

/** The running chats, and Earlier: the full list, with the ended ones (counted when all were read). */
function RecentChats({ list, now, canControl, ended }: { list: ChatList; now: number; canControl: boolean; ended: EndedHere }) {
  const active = list.items.map(ended.view).filter((s) => s.status !== 'ended')
  const earlier = list.items.length >= list.chats ? list.chats - active.length : -1
  return (
    <>
      {active.length === 0 ? (
        <p data-no-active-chats className="px-1 text-[14px] text-fg-muted">No active chats</p>
      ) : (
      <ul className="overflow-hidden rounded-[12px] border border-border bg-panel">
        {active.slice(0, CHATS_SHOWN).map((s) => (
          <EndableRow key={s.session_id} s={s} title={chatTitle(s)} canControl={canControl} onEnded={() => ended.mark(s.session_id)}>
            <a href={href({ name: 'chat', id: s.session_id })} className="flex min-h-[56px] items-center gap-3 px-3 py-2 text-fg no-underline active:bg-panel-2">
              <span className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-panel-2 text-fg-muted"><ChatIcon size={16} /></span>
              <span className="min-w-0 flex-1">
                <span className="flex min-w-0 items-baseline gap-2">
                  <span className="truncate text-[15px] font-medium">{chatTitle(s)}</span>
                  <span className="ml-auto shrink-0 text-[12px] text-fg-faint">{fmtAgo(s.worked_at || s.last_event_at, now)}</span>
                </span>
                <span className="block truncate text-[13px] text-fg-muted">{[chatModelLabel(s), s.status === 'ended' ? 'ended' : ''].filter(Boolean).join(' · ')}</span>
              </span>
            </a>
          </EndableRow>
        ))}
      </ul>
      )}
      <a href={href({ name: 'chats' })} data-earlier-chats
        className="flex min-h-11 min-w-0 items-center gap-2 rounded-[12px] px-3 text-[14px] text-fg-muted no-underline active:bg-panel-2">
        <span className="min-w-0 flex-1 truncate">Earlier{earlier > 0 ? ` · ${earlier}` : ''}</span>
        <span aria-hidden="true" className="shrink-0 text-fg-faint"><ChevronIcon size={14} /></span>
      </a>
    </>
  )
}

/** Continue's line: *5 need you · 2 working · 1 no reply · 3 done · 1 idle*, the counts that are not zero. */
function ContinueSummary({ rows, source, loading, now }: { rows: SessionSummary[]; source: ContinueSource; loading: boolean; now: number }) {
  if (rows.length === 0) return <>{loading ? 'Reading your sessions…' : emptyContinue(source)}</>
  const n = continueCounts(rows, now)
  const parts = [
    n.waiting ? <span key="w" className="font-medium text-fg">{n.waiting} need you</span> : null,
    n.working ? <span key="k">{n.working} working</span> : null,
    n.stalled ? <span key="s" data-continue-stalled className="text-warn" title={STALLED_TIP}>{n.stalled} no reply</span> : null,
    n.done ? <span key="d">{n.done} done</span> : null,
    n.idle ? <span key="i">{n.idle} idle</span> : null,
  ].filter(Boolean)
  if (parts.length === 0) return <>{rows.length} ended</>
  return <>{parts.map((p, i) => <span key={i}>{i > 0 ? ' · ' : ''}{p}</span>)}</>
}

/** A live row's context used and subagents at work; the context amber from 80%. */
function RowMetaLine({ s }: { s: SessionSummary }) {
  const m = rowMeta(s)
  if (!m) return null
  return (
    <span data-row-meta className="flex min-w-0 items-center gap-1.5 text-[12px] text-fg-faint">
      {m.ctx !== undefined && (
        <span className={`inline-flex shrink-0 items-center gap-1.5 ${m.hot ? 'text-warn' : ''}`}>
          <span aria-hidden="true" className="h-[5px] w-7 overflow-hidden rounded-full bg-border-strong">
            <span className={`block h-full ${m.hot ? 'bg-warn' : 'bg-fg-muted'}`} style={{ width: `${Math.min(100, Math.max(0, m.ctx))}%` }} />
          </span>
          context {m.ctx}%
        </span>
      )}
      {m.subagents > 0 && <span className="truncate">{m.ctx !== undefined ? '· ' : ''}{m.subagents} subagent{m.subagents === 1 ? '' : 's'}</span>}
    </span>
  )
}

/** What an empty Continue says: no tab open on the computer, or nothing running. */
function emptyContinue(source: ContinueSource): string {
  return source === 'tabs' ? 'No sessions open on your computer' : 'Nothing running'
}

/**
 * Continue: the computer's tabs in their order, or the live sessions oldest
 * first (lib/phonehome continueRows). Keyed by session, so a row that
 * changes state redraws in place and never moves. The live sessions that are
 * no tab there come after *Running, no tab*, as on the Mac's sidebar.
 */
function Continue({ rows, tabbed, source, now, loading, canControl, ended, folded, onToggle }: { rows: SessionSummary[]; tabbed: number; source: ContinueSource; now: number; loading: boolean; canControl: boolean; ended: EndedHere; folded: boolean; onToggle: () => void }) {
  const labels = projectLabels(rows)
  return (
    <section aria-label="Continue" data-continue-source={source}>
      <FoldHeader label="Continue" folded={folded} onToggle={onToggle} controls="phone-continue-body"
        summary={<ContinueSummary rows={rows.map(ended.view)} source={source} loading={loading} now={now} />}
        right={<a href="#/home" className="text-accent no-underline">All sessions</a>} />
      {folded ? null : rows.length === 0 ? (
        <div className="rounded-[12px] border border-border bg-panel px-3 py-4 text-[14px] text-fg-muted">
          {loading ? 'Reading your sessions…' : `${emptyContinue(source)}.`}
        </div>
      ) : (
        <ul id="phone-continue-body" className="overflow-hidden rounded-[12px] border border-border bg-panel">
          {rows.map(ended.view).map((s, i) => {
            const waiting = needsYou(s)
            const when = s.worked_at || s.last_event_at
            // The tab's own name on the computer (lib/tablabels), then where it runs.
            const title = sessionTitle(s)
            const project = labels.get(s.session_id) || s.project || 'unknown project'
            // What it is doing, unless that only repeats the word at the right
            // ("idle", or *Background · 1 agent* for "waiting on background work · 1 agent").
            const phrase = s.activity?.phrase && s.activity.phrase !== healthWord(s) && !backgroundWait(s) ? s.activity.phrase : ''
            const about = phrase || (s.description && s.description !== title ? s.description : '')
            // A turn with no reply for STALL_MS: an amber dot and *no reply 2d* (lib/stalled.ts).
            const stall = stalledAge(s, now)
            const row = (
              <EndableRow key={s.session_id} s={s} title={title} canControl={canControl} onEnded={() => ended.mark(s.session_id)}>
                <a
                  href={href({ name: 'session', id: s.session_id, tab: 'chat' })}
                  data-continue-row={s.session_id}
                  className={`flex min-h-[60px] items-center gap-3 px-3 py-2 text-fg no-underline active:bg-panel-2 ${s.status === 'ended' ? 'opacity-75' : ''}`}
                >
                  <span data-stalled-dot={stall !== null || undefined} className={`h-2.5 w-2.5 shrink-0 rounded-full ${stall !== null ? 'bg-warn' : healthDot(s)}`} />
                  <span className="min-w-0 flex-1">
                    <span className="flex min-w-0 items-center gap-1.5">
                      <span className="truncate text-[15px] font-medium">{title}</span>
                      {s.agent && s.agent !== 'claude' && <AgentGlyph agent={s.agent} size={12} />}
                      {stall !== null ? (
                        <span data-stalled className="ml-auto shrink-0 text-[12px] text-warn" title={STALLED_TIP}>{stalledWord(stall)}</span>
                      ) : (
                        <span className={`ml-auto shrink-0 text-[12px] ${waiting ? 'text-warn' : 'text-fg-faint'}`}>
                          {waiting && s.activity?.need ? '' : healthWord(s)}{when ? `${waiting && s.activity?.need ? '' : ' · '}${fmtAgo(when, now)}` : ''}
                        </span>
                      )}
                    </span>
                    {waiting && s.activity?.need && <span className="mt-0.5 flex min-w-0"><NeedChip need={s.activity.need} small /></span>}
                    <span className="block truncate text-[13px] text-fg-muted">{project}{about ? ` · ${about}` : ''}</span>
                    <RowMetaLine s={s} />
                  </span>
                  {/* A live row has its ⋯ (End) where the chevron was. */}
                  {s.status === 'ended' && <span className="text-fg-faint"><ChevronIcon size={16} /></span>}
                </a>
              </EndableRow>
            )
            // The Mac's sidebar heads the same sessions so: open there as
            // tabs above, running with no tab below.
            if (i !== tabbed) return row
            return [
              <li key="untabbed-heading" data-untabbed-heading className="px-3 pb-1 pt-3 text-[11px] font-medium uppercase tracking-[0.06em] text-fg-faint">Running, no tab</li>,
              row,
            ]
          })}
        </ul>
      )}
    </section>
  )
}

/** An item's first image: fetched with the device's token on a phone (lib/inbox). */
function Thumb({ item }: { item: InboxItem }) {
  const n = item.files.findIndex(isInboxImage)
  return n < 0 ? <ThumbIcon /> : <ThumbImage id={item.id} n={n} />
}

function ThumbImage({ id, n }: { id: number; n: number }) {
  const url = useInboxThumb(id, n)
  return url ? <img src={url} alt="" className="h-10 w-10 shrink-0 rounded-[6px] object-cover" /> : <ThumbIcon />
}

function ThumbIcon() {
  return <span className="grid h-10 w-10 shrink-0 place-items-center rounded-[6px] bg-panel-2 text-fg-faint"><InboxIcon size={18} /></span>
}

const SAVED_FOLDED = 3

function Saved({ items, now, canDelete, folded, onToggle }: { items: InboxItem[]; now: number; canDelete: boolean; folded: boolean; onToggle: () => void }) {
  const [all, setAll] = useState(false)
  const [gone, setGone] = useState<number[]>([])
  const shown = items.filter((i) => !gone.includes(i.id))
  if (shown.length === 0) return null
  const rows = all ? shown : shown.slice(0, SAVED_FOLDED)
  const remove = async (id: number) => {
    setGone((g) => [...g, id])
    try { await api.removeInbox(id) } catch { setGone((g) => g.filter((x) => x !== id)) }
  }
  const sum = savedSummary(shown)
  return (
    <section aria-label="Saved">
      <FoldHeader label={folded ? 'Saved' : 'Saved · on your Mac in Quick chat'} folded={folded} onToggle={onToggle} controls="phone-saved-body"
        summary={<><span className="font-medium text-fg">{sum.count}</span>{sum.newest && <> · newest {fmtAgo(sum.newest.created_at, now)}: “{sum.text}”</>}</>}
        right={shown.length > SAVED_FOLDED && (
          <button type="button" className="min-h-11 text-accent" onClick={() => setAll((v) => !v)}>{all ? 'Fewer' : `All ${shown.length}`}</button>
        )} />
      {!folded && <ul id="phone-saved-body" className="overflow-hidden rounded-[12px] border border-border bg-panel">
        {rows.map((r) => (
          <li key={r.id} className="flex min-h-[56px] items-center gap-3 border-b border-border px-3 py-2 last:border-b-0">
            <Thumb item={r} />
            <span className="min-w-0 flex-1">
              <span className="line-clamp-2 break-words text-[14px] leading-[1.3]">{r.text || filesText(r.files)}</span>
              <span className="block truncate text-[12px] text-fg-faint">{r.project_name || 'Inbox'} · {fmtAgo(r.created_at, now)}</span>
            </span>
            {canDelete && (
              <button type="button" aria-label="Delete" className="grid h-10 w-10 shrink-0 place-items-center rounded-full text-fg-faint" onClick={() => void remove(r.id)}>
                <CloseIcon size={16} />
              </button>
            )}
          </li>
        ))}
      </ul>}
    </section>
  )
}

/** A saved item with no words, by what it holds: "2 photos", "1 file". */
function filesText(files: readonly string[]): string {
  const what = files.every(isInboxImage) ? 'photo' : 'file'
  return `${files.length} ${what}${files.length === 1 ? '' : 's'}`
}

/** What one picked item is called on its × button. */
function removeLabel(p: Picked): string {
  return p.url ? 'Remove photo' : `Remove ${p.file.name}`
}

/**
 * Photos and files picked from the camera roll, the camera or Files, with
 * object URLs for the photos' previews. Every pick is kept, whatever its
 * type: the daemon decides, and says why when it refuses one.
 */
function usePhotos(initial: Picked[] = []) {
  const [photos, setPhotos] = useState<Picked[]>(initial)
  const latest = useRef(photos)
  latest.current = photos
  useEffect(() => () => { for (const p of latest.current) if (p.url) URL.revokeObjectURL(p.url) }, [])
  const add = (files: Iterable<File> | null) => {
    if (!files) return
    const next = [...files].map((file) => ({ file, url: isPhotoFile(file) ? URL.createObjectURL(file) : '' }))
    setPhotos((p) => [...p, ...next].slice(0, 4))
  }
  const remove = (i: number) => setPhotos((p) => { const x = p[i]; if (x?.url) URL.revokeObjectURL(x.url); return p.filter((_, j) => j !== i) })
  // Handing them on to a sheet: the sheet revokes them, this hook forgets them.
  const take = () => { const p = latest.current; latest.current = []; setPhotos([]); return p }
  return { photos, add, remove, take }
}

/** A picked file that is not a photo: its document icon and name, as tall as a thumbnail. */
function FileTile({ file, size }: { file: File; size: string }) {
  return (
    <span data-file-chip title={file.name} className={`flex ${size} max-w-[160px] items-center gap-1.5 rounded-[8px] border border-border-strong bg-bg pl-2 pr-3 text-[13px] text-fg`}>
      <span className="text-fg-muted"><FileKindIcon kind={fileKind(file.name)} size={18} /></span>
      <span className="min-w-0 truncate">{file.name}</span>
    </span>
  )
}

function subText(s: Subscription): string {
  if (s.provider) return s.label
  return `${s.label} · ${leftText(s)}`
}

function FieldLabel({ children }: { children: ReactNode }) {
  return <div className="mb-1.5 mt-4 text-[12px] font-medium uppercase tracking-[0.08em] text-fg-faint first:mt-1">{children}</div>
}

function Chip({ on, off, onClick, children }: { on?: boolean; off?: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      disabled={off}
      onClick={onClick}
      className={`inline-flex min-h-10 max-w-full disabled:border-border disabled:text-fg-faint shrink-0 items-center gap-1.5 rounded-full border px-3.5 text-[15px] ${on ? 'border-accent bg-accent/15 font-medium text-accent' : 'border-border-strong bg-bg text-fg'}`}
    >
      {children}
    </button>
  )
}

const SHEET_PROJECTS = 6

/** One row of the sheet's radio list: a dot, a name, a line under it. */
function PlaceRow({ on, onClick, name, sub }: { on: boolean; onClick: () => void; name: string; sub: string }) {
  return (
    <li className="border-b border-border last:border-b-0">
      <button type="button" aria-pressed={on} onClick={onClick} className={`flex min-h-[52px] w-full items-center gap-3 px-3 text-left ${on ? 'bg-accent/10' : ''}`}>
        <span className={`grid h-5 w-5 shrink-0 place-items-center rounded-full border-2 ${on ? 'border-accent' : 'border-border-strong'}`}>
          {on && <span className="h-2.5 w-2.5 rounded-full bg-accent" />}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[15px] font-medium text-fg">{name}</span>
          <span className="mono block truncate text-[12px] text-fg-faint">{sub}</span>
        </span>
      </button>
    </li>
  )
}

/**
 * Walks the computer's folders under home (GET /v1/browse, rooted as the
 * phone's start form is): Up, a tap to go into a folder, and Use this folder.
 */
function FolderBrowser({ start, onUse }: { start: string; onUse: (dir: string) => void }) {
  const [dir, setDir] = useState(start)
  const listing = useApi(() => api.browse(dir), [dir], { live: false })
  const data = listing.data
  return (
    <div className="mt-2 rounded-[12px] border border-border bg-bg" data-folder-browser>
      <p className="mono truncate border-b border-border px-3 py-2 text-[12px] text-fg-faint">{data?.dir ?? (dir || '…')}</p>
      {listing.error ? (
        <p className="px-3 py-3 text-[14px] text-danger">Could not read this folder: {errText(listing.error)}</p>
      ) : !data ? (
        <p className="px-3 py-3 text-[14px] text-fg-muted">Reading the folders…</p>
      ) : (
        <ul className="max-h-[320px] overflow-y-auto overscroll-contain">
          {data.parent && (
            <li className="border-b border-border">
              <button type="button" onClick={() => setDir(data.parent)} className="flex min-h-12 w-full items-center gap-3 px-3 text-left text-[15px] text-accent">
                <ChevronIcon size={16} className="shrink-0 -rotate-90" /> <span className="min-w-0 truncate">Up to {baseName(data.parent)}</span>
              </button>
            </li>
          )}
          {data.entries.length === 0 && <li className="px-3 py-3 text-[14px] text-fg-muted">No folders in here.</li>}
          {data.entries.map((e) => (
            <li key={e.path} className="border-b border-border last:border-b-0">
              <button type="button" onClick={() => setDir(e.path)} className="flex min-h-12 w-full items-center gap-3 px-3 text-left">
                <FolderIcon size={16} className="shrink-0 text-fg-faint" />
                <span className="min-w-0 flex-1 truncate text-[15px] text-fg">{e.name}</span>
                <ChevronIcon size={14} className="shrink-0 text-fg-faint" />
              </button>
            </li>
          ))}
        </ul>
      )}
      {data && (
        <div className="border-t border-border p-2">
          <button type="button" onClick={() => onUse(data.dir)} className="min-h-11 w-full rounded-[10px] border border-accent text-[15px] font-medium text-accent">
            Use this folder
          </button>
        </div>
      )}
    </div>
  )
}

type Where = 'project' | 'new' | 'other'

/** An agent's name on the sheet's buttons: *Claude Code*, *Codex*. */
function agentShort(a: string, entries: Parameters<typeof agentLabel>[1]): string {
  return agentLabel(a as SpawnAgent, entries).replace(/ CLI$/, '')
}

/** One agent as a big two-line button: its mark and its name. */
function AgentButton({ a, on, entries, onPick }: { a: string; on: boolean; entries: Parameters<typeof agentLabel>[1]; onPick: () => void }) {
  return (
    <button type="button" aria-pressed={on} onClick={onPick}
      className={`flex min-h-[52px] min-w-0 items-center justify-center gap-2 rounded-[10px] border px-2 text-[15px] ${on ? 'border-accent bg-accent/15 font-medium text-accent' : 'border-border-strong bg-bg text-fg'}`}>
      <span aria-hidden="true" className="inline-flex shrink-0"><AgentGlyph agent={a} size={18} /></span>
      <span className="min-w-0 truncate">{agentShort(a, entries)}</span>
    </button>
  )
}

/**
 * New agent (owner, 2026-12-16, translated: "Let the choices there be fewer
 * and simpler, but this must be done"): a real agent session on the
 * computer, the same one the desktop's New agent starts, opened on the
 * phone as soon as it starts. Four things asked — Computer (only with two or
 * more paired), Project (recent first, searchable), Agent (Claude Code or
 * Codex, installed ones only, the last one used), an optional first
 * message — and everything else is the computer's own default. *More* holds
 * a new or any other folder, the other installed agents, the sign-in and
 * where subagents run. Spec: .ai/04-ui.md § The phone home, *New agent*.
 */
export function NewAgentSheet({ projects, canControl, onClose }: { projects: Project[]; canControl: boolean; onClose: () => void }) {
  const picks = useChatPicks(projects)
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  const [allShown, setAllShown] = useState(false)
  const [more, setMore] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const found = searchProjects(projects, query)
  const list = query.trim() || allShown ? found : found.slice(0, SHEET_PROJECTS)
  // The computers this phone is paired with, when it has two or more: a
  // pick switches the phone to that computer and reopens this sheet there.
  const sw = machineSwitch()
  const computers = computerChoices(sw?.list())
  const unreached = sw?.more?.() ?? 0
  const agents = agentChoices(picks.agents)
  // Mode, model and the rest: the computer's (Settings → Agents → New sessions).
  const modePref = useSpawnModePreference()
  // A listed project, a new folder, or any folder under home (owner,
  // 2026-12-11: start on the computer from the phone wherever the work is).
  const [where, setWhere] = useState<Where>('project')
  const [folderName, setFolderName] = useState('')
  // Where a new folder goes: the folder picker's root, read when New folder is picked.
  const [newParent, setNewParent] = useState('')
  const [chosen, setChosen] = useState('')
  const [browsing, setBrowsing] = useState(false)
  useEffect(() => {
    if (where !== 'new' || newParent) return
    let live = true
    api.browse().then((r) => { if (live) setNewParent(r.dir) }, (e: unknown) => { if (live) setError(`Could not read the computer's folders: ${errText(e)}`) })
    return () => { live = false }
  }, [where, newParent])
  const problem = newFolderProblem(folderName)
  const place: Place | null =
    where === 'project' ? (picks.project ? { cwd: picks.project.root, project: true } : null)
      : where === 'new' ? (newParent && folderName.trim() && !problem ? { cwd: childPath(newParent, folderName.trim()), create: true } : null)
        : chosen ? { cwd: chosen } : null
  const placeName = !place ? '' : where === 'project' ? picks.project?.name ?? '' : baseName(place.cwd)
  // Per folder, kept for the next start (startAgent reads it back).
  const [subPicked, setSubPicked] = useState<Record<string, SubagentModel>>({})
  const placeRoot = place?.cwd ?? ''
  const subagents = subPicked[placeRoot] ?? rememberedSubagentModel(placeRoot)
  const pickSubagents = (v: SubagentModel) => { rememberSubagentModel(placeRoot, v); setSubPicked((p) => ({ ...p, [placeRoot]: v })) }
  const pick = (w: Where) => { setWhere(w); setError(''); if (w === 'other' && !chosen) setBrowsing(true) }
  const start = async () => {
    if (!place || !canControl) return
    setBusy(true)
    setError('')
    try {
      await startAgent(place, picks.agent, picks.sub, text, [])
      onClose()
    } catch (e) {
      setError(errText(e))
      setBusy(false)
    }
  }
  const agentName = picks.agents.length ? agentShort(picks.agent, picks.entries) : ''
  const defaults = modePref === undefined ? '' : `Starts with your computer's defaults: ${modePref ? modeWords(modePref) : "the agent's own permission mode"}, its default model, in the folder itself.`
  return (
    <BottomSheet
      title="New agent"
      onClose={onClose}
      footer={
        <>
          {error && <p role="alert" className="mb-2 text-[13px] text-danger [overflow-wrap:anywhere]">{error}</p>}
          <button type="button" data-start-agent disabled={busy || !place || picks.agents.length === 0 || !canControl} onClick={() => void start()} className="inline-flex min-h-12 w-full min-w-0 items-center justify-center gap-2 rounded-[12px] bg-accent px-3 text-[16px] font-semibold text-bg disabled:opacity-60">
            <TerminalIcon size={18} className="shrink-0" /> <span className="min-w-0 truncate">{busy ? 'Starting…' : startLabel(agentName, placeName)}</span>
          </button>
        </>
      }
    >
      {!canControl && <p data-new-agent-why className="mb-2 mt-1 text-[14px] leading-[1.4] text-warn">{VIEW_ONLY_WHY}</p>}
      {computers.length > 0 && sw && (
        <>
          <FieldLabel>Computer</FieldLabel>
          <div className="flex flex-wrap gap-2" role="group" aria-label="Computer">
            {computers.map((m) => (
              // One that is off stays, grey, with why (hand-over 87).
              <Chip key={m.id} on={m.current} off={!m.current && (!m.paired || !!m.why)} onClick={() => { if (!m.current) sw.select(m.id, REOPEN_NEW_AGENT) }}>
                <span className="min-w-0 truncate">{m.name}</span>
                {m.why && !m.current && <span className="min-w-0 truncate text-[13px]">{m.why}</span>}
              </Chip>
            ))}
          </div>
        </>
      )}
      {unreached > 0 && (
        <p data-more-computers className="mb-2 mt-1 text-[14px] leading-[1.4] text-fg-muted">
          {unreached === 1 ? 'One more computer of yours is' : `${unreached} more computers of yours are`} linked. To reach {unreached === 1 ? 'it' : 'them'} from here, open Settings → Devices → Use on your phone on {sw?.list().find((m) => m.current)?.name ?? 'your computer'} and press <b className="font-medium text-fg">Reach all my computers</b> beside this phone.
        </p>
      )}
      <FieldLabel>Project</FieldLabel>
      {projects.length === 0 ? (
        <p className="mb-2 text-[14px] text-fg-muted">No projects yet. <a href="#/start" className="text-accent">Add one</a> — a folder, a clone or a new repository — or pick a folder under More.</p>
      ) : (
        <>
          {projects.length > SHEET_PROJECTS && (
            <label className="mb-2 flex min-h-12 items-center gap-2 rounded-[12px] border border-border-strong bg-bg px-3.5 text-fg-faint focus-within:border-accent">
              <SearchIcon size={16} className="shrink-0" />
              <input
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                aria-label="Search projects"
                placeholder="Search projects"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                className="min-w-0 flex-1 bg-transparent text-[16px] text-fg outline-none placeholder:text-fg-faint"
              />
            </label>
          )}
          <ul className="mb-2 overflow-hidden rounded-[12px] border border-border bg-bg">
            {list.map((p) => (
              <PlaceRow key={p.id} on={where === 'project' && p.root === picks.project?.root} onClick={() => { picks.setRoot(p.root); pick('project') }} name={p.name} sub={p.root} />
            ))}
            {list.length === 0 && <li className="px-3 py-3 text-[14px] text-fg-muted">No project matches “{query.trim()}”.</li>}
            {!query.trim() && !allShown && projects.length > SHEET_PROJECTS && (
              <li><button type="button" onClick={() => setAllShown(true)} className="min-h-11 w-full text-[14px] text-accent">All {projects.length} projects</button></li>
            )}
          </ul>
        </>
      )}
      <FieldLabel>Agent</FieldLabel>
      {picks.agents.length === 0 ? (
        <p className="text-[14px] text-fg-muted">{picks.loaded ? 'No coding agent is installed on this computer.' : 'Reading the agents…'}</p>
      ) : (
        <div className="grid grid-cols-2 gap-2" role="group" aria-label="Agent">
          {agents.main.map((a) => <AgentButton key={a} a={a} on={a === picks.agent} entries={picks.entries} onPick={() => picks.setAgent(a as SpawnAgent)} />)}
        </div>
      )}
      <FieldLabel>First message · optional</FieldLabel>
      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={3}
        placeholder="What should it do?"
        aria-label="First message"
        className="w-full resize-none rounded-[12px] border border-border-strong bg-bg px-3.5 py-3 text-[16px] leading-[1.4] text-fg outline-none placeholder:text-fg-faint focus:border-accent"
      />
      <button type="button" aria-expanded={more || where !== 'project'} onClick={() => setMore(!(more || where !== 'project'))} data-new-agent-more
        className="mt-3 flex min-h-11 w-full items-center gap-2 rounded-[10px] px-1 text-left text-[15px] text-fg-muted">
        <span className="min-w-0 flex-1 truncate">More: another folder, sign-in, subagents</span>
        <span aria-hidden="true" className={`shrink-0 transition-transform ${more || where !== 'project' ? 'rotate-90' : ''}`}><ChevronIcon size={14} /></span>
      </button>
      {(more || where !== 'project') && (
        <div data-new-agent-more-body>
          <FieldLabel>Folder</FieldLabel>
          <ul className="overflow-hidden rounded-[12px] border border-border bg-bg">
            <PlaceRow on={where === 'new'} onClick={() => pick('new')} name="New folder…" sub={newParent ? `In ${newParent}` : 'Made when the session starts'} />
            <PlaceRow on={where === 'other'} onClick={() => pick('other')} name="Other folder…" sub={chosen || 'Any folder on the computer'} />
          </ul>
          {where === 'new' && (
            <div className="mt-2">
              <input
                value={folderName}
                onChange={(e) => setFolderName(e.target.value)}
                aria-label="New folder name"
                placeholder="Folder name"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                className="min-h-12 w-full rounded-[12px] border border-border-strong bg-bg px-3.5 text-[16px] text-fg outline-none placeholder:text-fg-faint focus:border-accent"
              />
              {problem && <p className="mt-1.5 text-[13px] text-danger">{problem}</p>}
            </div>
          )}
          {where === 'other' && (browsing ? (
            <FolderBrowser start={chosen} onUse={(d) => { setChosen(d); setBrowsing(false) }} />
          ) : chosen && (
            <button type="button" onClick={() => setBrowsing(true)} className="mt-2 min-h-11 w-full rounded-[10px] border border-border-strong text-[15px] text-fg">Choose another folder</button>
          ))}
          {agents.more.length > 0 && (
            <>
              <FieldLabel>Other agents</FieldLabel>
              <div className="flex flex-wrap gap-2" role="group" aria-label="Other agents">
                {agents.more.map((a) => (
                  <Chip key={a} on={a === picks.agent} onClick={() => picks.setAgent(a as SpawnAgent)}>
                    <span aria-hidden="true" className="inline-flex shrink-0"><AgentGlyph agent={a} size={14} /></span> <span className="min-w-0 truncate">{agentShort(a, picks.entries)}</span>
                  </Chip>
                ))}
              </div>
            </>
          )}
          {picks.subs.length > 1 && (
            <>
              <FieldLabel>Runs on</FieldLabel>
              <div className="flex flex-wrap gap-2">
                {picks.subs.map((s) => <Chip key={s.id} on={s.id === picks.sub} onClick={() => picks.setSub(s.id)}><span className="min-w-0 truncate">{subText(s)}</span></Chip>)}
              </div>
              {picks.sub === 'deepseek' && (
                <p className="mt-2 text-[13px] leading-[1.4] text-fg-muted">This session runs on DeepSeek: its prompts, files and tool output go to api.deepseek.com on your DeepSeek key.</p>
              )}
              {picks.sub === 'openrouter' && (
                <p className="mt-2 text-[13px] leading-[1.4] text-fg-muted">This session runs on OpenRouter: its prompts, files and tool output go to openrouter.ai on your OpenRouter key.</p>
              )}
            </>
          )}
          {/* Where New agent offers Add subscription: under Runs on, or here
            * with one sign-in or none read. A line, not a button. */}
          {picks.agents.length > 0 && hasSubscriptions(picks.agent) && <AddSubscriptionHint className="mt-2" />}
          {picks.agent === 'claude' && place && (
            <>
              <FieldLabel>Subagents run on</FieldLabel>
              <div className="flex flex-wrap gap-2" role="group" aria-label="Subagents run on">
                {SUBAGENT_MODELS.map((m) => <Chip key={m.value} on={m.value === subagents} onClick={() => pickSubagents(m.value)}>{m.label}</Chip>)}
              </div>
            </>
          )}
        </div>
      )}
      {defaults && <p data-new-agent-defaults className="mt-3 text-[13px] leading-[1.4] text-fg-faint">{defaults}</p>}
    </BottomSheet>
  )
}

export function SaveSheet({ projects, text: initialText, photos: initialPhotos, canSave, onClose, onSaved }: {
  projects: Project[]
  text: string
  photos: Picked[]
  canSave: boolean
  onClose: () => void
  onSaved: () => void
}) {
  const [text, setText] = useState(initialText)
  const { photos, add, remove } = usePhotos(initialPhotos)
  const [to, setTo] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const listed = projects.filter((p) => projectNumber(p) > 0)
  const chips = listed.slice(0, 4)
  const rest = listed.slice(4)
  const target = listed.find((p) => projectNumber(p) === to)
  const save = useCallback(async () => {
    setBusy(true)
    setError('')
    try {
      await api.addInbox({ text, project_id: to, files: await uploads(photos) })
      onSaved()
    } catch (e) {
      // A refused file in one short line (lib/attach); anything else as the daemon said it.
      setError(attachRefusalOf(photos.map((p) => p.file), e))
      setBusy(false)
    }
  }, [text, to, photos, onSaved])
  const empty = !text.trim() && photos.length === 0
  return (
    <BottomSheet
      title="Save"
      onClose={onClose}
      footer={
        <>
          {error && <p role="alert" className="mb-2 text-[13px] text-danger">{error}</p>}
          <button type="button" disabled={busy || empty || !canSave} onClick={() => void save()} className="min-h-12 w-full rounded-[12px] bg-accent text-[16px] font-semibold text-bg disabled:opacity-60">
            {busy ? 'Saving…' : `Save to ${target ? target.name : 'Inbox'}`}
          </button>
        </>
      }
    >
      {!canSave && <p className="mb-2 text-[14px] text-warn">This phone can read Caprock but not save to it. Open the Caprock app on your computer: Settings → Devices → Use on your phone, then press Allow control next to this phone.</p>}
      <FieldLabel>What</FieldLabel>
      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={5}
        placeholder="A note, an idea, a link…"
        aria-label="What to save"
        className="w-full resize-none rounded-[12px] border border-border-strong bg-bg px-3.5 py-3 text-[16px] leading-[1.4] text-fg outline-none placeholder:text-fg-faint focus:border-accent"
      />
      <FieldLabel>Photos and files</FieldLabel>
      <div className="flex flex-wrap gap-2">
        {photos.map((p, i) => (
          <span key={`${i}-${p.url || p.file.name}`} className="relative min-w-0">
            {p.url
              ? <img src={p.url} alt="" className="h-[72px] w-[72px] rounded-[10px] object-cover" />
              : <FileTile file={p.file} size="h-[72px]" />}
            <button type="button" aria-label={removeLabel(p)} onClick={() => remove(i)} className="absolute -right-1.5 -top-1.5 grid h-6 w-6 place-items-center rounded-full border border-border-strong bg-panel text-fg-muted"><CloseIcon size={12} /></button>
          </span>
        ))}
        {photos.length < 4 && (
          <AttachPicker onFiles={add} testId="save-picker" className="grid h-[72px] w-[72px] place-items-center rounded-[10px] border border-dashed border-border-strong text-fg-muted">
            <span className="grid justify-items-center gap-0.5 text-[12px]"><PaperclipIcon size={20} />Add</span>
          </AttachPicker>
        )}
      </div>
      <FieldLabel>Save to</FieldLabel>
      <div className="flex flex-wrap gap-2">
        <Chip on={to === 0} onClick={() => setTo(0)}><InboxIcon size={15} /> Inbox</Chip>
        {chips.map((p) => <Chip key={p.id} on={to === projectNumber(p)} onClick={() => setTo(projectNumber(p))}>{p.name}</Chip>)}
        {rest.length > 0 && (
          <label className={`relative inline-flex min-h-10 items-center rounded-full border px-3.5 text-[15px] ${rest.some((p) => projectNumber(p) === to) ? 'border-accent bg-accent/15 text-accent' : 'border-border-strong bg-bg text-fg'}`}>
            {rest.find((p) => projectNumber(p) === to)?.name ?? 'More…'}
            <select aria-label="Another project" value={String(to)} onChange={(e) => setTo(Number(e.target.value))} className="absolute inset-0 opacity-0">
              <option value="0">Inbox</option>
              {rest.map((p) => <option key={p.id} value={projectNumber(p)}>{p.name}</option>)}
            </select>
          </label>
        )}
      </div>
      <p className="mt-3 text-[13px] leading-[1.4] text-fg-faint">Kept on your Mac, in Caprock: open Quick chat there to start a chat from it.</p>
    </BottomSheet>
  )
}

/**
 * Once, in a phone's browser: how to put Caprock on the home screen, where it
 * opens full screen and to this page. Gone for good once dismissed.
 */
function InstallHint() {
  const [way, setWay] = useState<InstallWay>(null)
  useEffect(() => {
    // The phone's page from anywhere has its own install offer (remote/install).
    if (import.meta.env.VITE_CAPROCK_REMOTE === '1') return
    let seen = false
    try { seen = localStorage.getItem(INSTALL_HINT_KEY) === '1' } catch { /* show it */ }
    if (seen) return
    const w = installWay(navigator.userAgent, isStandalone(), navigator.maxTouchPoints ?? 0)
    if (!w) return
    let live = true
    // A phone on the Wi-Fi link while access from anywhere is on is told to
    // move to the app (LanOnlyNotice); putting this link on the home screen
    // too would leave two icons named Caprock, one of them dead off Wi-Fi.
    api.pairMe().then(
      (me) => { if (live && !(me.via === 'lan' && me.anywhere)) setWay(w) },
      () => { if (live) setWay(w) },
    )
    return () => { live = false }
  }, [])
  if (!way) return null
  const done = () => {
    try { localStorage.setItem(INSTALL_HINT_KEY, '1') } catch { /* it comes back next time */ }
    setWay(null)
  }
  return (
    <div role="note" aria-label="Add to Home Screen" className="fixed inset-x-3 top-[max(12px,env(safe-area-inset-top))] z-30 rounded-[14px] border border-border-strong bg-panel p-3.5 text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.6)]">
      <div className="flex items-start gap-3">
        <CaprockMark size={28} />
        <div className="min-w-0 flex-1">
          <div className="text-[15px] font-semibold">Put Caprock on your Home Screen</div>
          <p className="mt-0.5 text-[14px] leading-[1.4] text-fg-muted">
            {way === 'ios'
              ? <>In Safari tap <span className="font-medium text-fg">Share</span>, then <span className="font-medium text-fg">Add to Home Screen</span>. It opens here, full screen, like an app.</>
              : <>Open the browser menu <span className="font-medium text-fg">⋮</span>, then <span className="font-medium text-fg">Add to Home screen</span>. It opens here, full screen, like an app.</>}
          </p>
        </div>
      </div>
      <div className="mt-3 flex justify-end gap-2">
        <button type="button" onClick={done} className="min-h-11 rounded-[10px] bg-accent px-4 text-[15px] font-semibold text-bg">Got it</button>
      </div>
    </div>
  )
}
