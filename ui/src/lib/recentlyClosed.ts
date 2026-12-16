/**
 * The tabs the user closed, newest first, so a conversation closed by mistake
 * — or put down an hour ago — comes back with one click in the sidebar's
 * *Recently closed* or ⇧⌘T, as in a browser (owner, 2026-10-20).
 *
 * Only agent conversations are kept — this machine's and those on another
 * computer (issue #1085) alike: a shell's tab ends its shell (nothing
 * to come back to), a file reopens from the project, a browser tab is a page.
 * Kept in localStorage like the rest of the tab state, so the list survives a
 * reload and a restart; capped, the oldest going first. An entry is dropped
 * once it is reopened, and one whose session has a tab again is not listed.
 *
 * Bringing one back (`reopenPlan`): a session whose process still runs gets
 * its tab again, as a click on its row does (its terminal, or read-only when
 * Caprock did not start it, rule 7); an ended one is continued with
 * `--resume` under its own id, in the permission mode it last ran in, as
 * *Continue here* does (components/ContinueSession.tsx).
 *
 * A session that ended unexpectedly — a signal, a crash, nobody asked
 * (lib/endedAgent.ts) — is put on the list too, though no tab closed: its
 * tab became a shell, and the owner could not find the session anywhere
 * (2026-11-20, translated). Its row says *ended unexpectedly*, its project
 * and the time; reopening it resumes it the same way.
 *
 * **Only what the user closed** (owner, 2026-12-16, translated: "the list is
 * just *new session* — now, 1 min, 1 min, 2 min — what are these?"). On a
 * machine running timers, headless runs and other tools' sessions, the
 * sidebar lists sessions that start and end every minute; each of those that
 * ended used to land here and push the user's own closed tab off the five.
 * Now a session goes on the list only by the user's hand in this window:
 * - its tab or pane closed (`closedEntries`), or it ended while it had a tab
 *   here — /exit, ■, Caprock's idle end, another terminal — noticed by
 *   comparing one poll with the next (`useRecentlyEnded`, over
 *   `runningAgents` and `endedSince`, which keep only `tab` sessions);
 * - a row with no tab the user put away by hand: hidden from its × or menu
 *   (`hiddenEntry`), or ended from here — ■, *Stop the session…*, *End* on
 *   a Home row (`markEnding`).
 * A session that never had a tab here and that nobody here ended is never
 * listed, however it ended: History keeps it. Those never displace what a
 * tab's close wrote (`recordMissing`). A list stored before 2026-12-16 is
 * read without the entries that came from the old any-session path
 * (`fromUser`).
 */
import { useEffect, useRef } from 'react'
import type { SessionSummary } from './api'
import { leaves, type Tab } from './tabs'
import { isQuickChat } from './quickchat'
import { endedClock } from './endedAgent'
import { isEmptySession } from './emptySession'
import { OTHER_FOLDERS_ID, type ProjectNode } from './sidebar'

export const RECENTLY_CLOSED_KEY = 'caprock.app.recently-closed'
/** Said on window when the list changes, so the sidebar reads it again. */
export const RECENTLY_CLOSED_EVENT = 'caprock:recently-closed'
/** How many are kept; the sidebar shows RECENTLY_CLOSED_SHOWN of them, *Closed tabs* (`CLOSED_ROUTE`) all. */
export const RECENTLY_CLOSED_MAX = 50
export const RECENTLY_CLOSED_SHOWN = 5
/** The page with every kept closed tab (screens/Closed.tsx): the sidebar section's *Show all closed tabs*. */
export const CLOSED_ROUTE = '#/closed'

export interface ClosedTab {
  sessionId: string
  /** What its tab was called when it closed. */
  title: string
  /** The project the tab belonged to: where it reopens. */
  projectId: string
  /** Its folder, so an ended session can be continued even once the list no longer carries it. */
  cwd?: string
  /** When the tab closed (unix ms); for one that ended unexpectedly, when it ended. */
  closedAt: number
  /** It ended and nobody asked it to (lib/endedAgent.ts): no tab closed, its tab became a shell. */
  unexpected?: boolean
  /** The project's name when it was put on the list, for the row. */
  project?: string
  /** The tab's place in the strip when it closed (an index into the tabs), so it reopens there. */
  at?: number
  /**
   * A session on another computer (lib/tabs.ts `remote`): that computer's
   * id, the session's id there and the computer's name. `sessionId` is then
   * the tab's key (remoteKey). It reopens as its tab again, which shows
   * *Continue* there once the session has ended (components/MachineTab.tsx).
   */
  machine?: string
  remote?: string
  machineName?: string
  /**
   * How it got here when no tab of it closed: `tab`, it ended while it had a
   * tab here; `row`, the user put its row away or ended it from here. A tab's
   * close carries `at` instead.
   */
  from?: 'tab' | 'row'
}

function valid(x: unknown): x is ClosedTab {
  const c = x as ClosedTab
  return !!c && typeof c === 'object' && typeof c.sessionId === 'string' && c.sessionId !== '' &&
    typeof c.title === 'string' && typeof c.projectId === 'string' && typeof c.closedAt === 'number'
}

/**
 * Whether an entry came from the user's own hand (module comment): a tab's
 * close (its place in the strip, `at`), an unexpected end of a tab's agent,
 * a tab on another computer, or one marked `from`. An entry with none of
 * these was written before 2026-12-16 by the any-session path — a timer's
 * run, a headless job — and is dropped on read.
 */
export function fromUser(e: ClosedTab): boolean {
  return e.at !== undefined || !!e.unexpected || !!e.machine || e.from === 'tab' || e.from === 'row'
}

export function parseRecentlyClosed(raw: string | null): ClosedTab[] {
  try {
    const v = JSON.parse(raw ?? 'null') as unknown
    // Sorted on read too: a list stored before 2026-11-27 kept the order things were added.
    return Array.isArray(v) ? withClosed([], v.filter(valid).filter(fromUser)) : []
  } catch {
    return []
  }
}

export function loadRecentlyClosed(): ClosedTab[] {
  try { return parseRecentlyClosed(localStorage.getItem(RECENTLY_CLOSED_KEY)) } catch { return [] }
}

function save(list: readonly ClosedTab[]) {
  try { localStorage.setItem(RECENTLY_CLOSED_KEY, JSON.stringify(list.slice(0, RECENTLY_CLOSED_MAX))) } catch { /* not kept */ }
  try { window.dispatchEvent(new Event(RECENTLY_CLOSED_EVENT)) } catch { /* no window */ }
}

/**
 * `entries` merged into `list`, each session once (the new entry wins),
 * ordered by when it closed, newest first, capped. Sorted rather than put in
 * front: a session that ended unexpectedly is recorded when the app notices,
 * with the time it ended, and must not sit above tabs closed after it
 * (owner, 2026-11-27: "in Recently closed, at the top, by the time they were
 * closed", translated). Pure; equal times keep the new entries first.
 */
export function withClosed(list: readonly ClosedTab[], entries: readonly ClosedTab[]): ClosedTab[] {
  const ids = new Set(entries.map((e) => e.sessionId))
  const all = [...entries, ...list.filter((e) => !ids.has(e.sessionId))]
  return all
    .map((e, i) => ({ e, i }))
    .sort((a, b) => b.e.closedAt - a.e.closedAt || a.i - b.i)
    .map((x) => x.e)
    .slice(0, RECENTLY_CLOSED_MAX)
}

/** Keeps the closed tabs at the front of the stored list. */
export function recordClosed(entries: readonly ClosedTab[]): void {
  if (entries.length === 0) return
  save(withClosed(loadRecentlyClosed(), entries))
}

/**
 * `entries` added to `list` only where the list does not carry that session
 * yet: a session that ended after its tab closed keeps the entry the close
 * wrote (its title and its place in the strip). Pure.
 */
export function withMissing(list: readonly ClosedTab[], entries: readonly ClosedTab[]): ClosedTab[] {
  const have = new Set(list.map((e) => e.sessionId))
  const fresh = entries.filter((e) => !have.has(e.sessionId))
  return fresh.length === 0 ? [...list] : withClosed(list, fresh)
}

/** Adds the sessions the list does not carry yet (`withMissing`). */
export function recordMissing(entries: readonly ClosedTab[]): void {
  if (entries.length === 0) return
  const list = loadRecentlyClosed()
  const next = withMissing(list, entries)
  if (next.length !== list.length || next.some((e, i) => e !== list[i])) save(next)
}

/**
 * What hiding a row with no tab puts on the list: hidden from its × or menu,
 * it is gone from the sidebar as a closed tab is, and the user looks for it
 * here. Only an agent conversation: never a shell, and never a quick chat
 * (`skip`), which lives on the Chats screen.
 */
export function hiddenEntry(projects: readonly ProjectNode[], sessionId: string, skip: (s: SessionSummary) => boolean = isQuickChat, now = Date.now()): ClosedTab | undefined {
  for (const n of projects) {
    for (const w of n.worktrees) {
      const x = w.sessions.find((y) => y.session.session_id === sessionId)
      if (!x) continue
      if (x.isShell || x.open || x.session.chat || skip(x.session)) return undefined
      return { sessionId, title: x.title || 'session', projectId: n.project.id, ...(x.session.cwd ? { cwd: x.session.cwd } : {}), closedAt: now, ...(n.project.name ? { project: n.project.name } : {}), from: 'row' }
    }
  }
  return undefined
}

/** An agent conversation the sidebar lists as running, as one poll saw it (`runningAgents`). */
export interface RunningAgent {
  title: string
  projectId: string
  project?: string
  cwd?: string
  /** It has a tab in this window. One with none is listed once it ends only when this window asked it to end. */
  tab: boolean
}

/**
 * The agent conversations the sidebar lists as running now, by session id:
 * no shell, no quick chat or chat (`skip`), nothing ended, each with whether
 * it has a tab here. The next poll reads it against the sessions
 * (`endedSince`).
 */
export function runningAgents(projects: readonly ProjectNode[], skip: (s: SessionSummary) => boolean = isQuickChat): Map<string, RunningAgent> {
  const out = new Map<string, RunningAgent>()
  for (const n of projects) {
    for (const w of n.worktrees) {
      for (const x of w.sessions) {
        const s = x.session
        if (x.isShell || s.status === 'ended' || s.chat || skip(s)) continue
        out.set(s.session_id, {
          title: x.title || 'session',
          projectId: n.project.id,
          ...(n.project.name && n.project.id !== OTHER_FOLDERS_ID ? { project: n.project.name } : {}),
          ...(s.cwd ? { cwd: s.cwd } : {}),
          tab: x.open,
        })
      }
    }
  }
  return out
}

/**
 * The sessions `before` listed as running that have ended now, as entries
 * for the list, at the time they ended (Caprock's idle end says when) or
 * `now` — only one that had a tab here, or that this window asked to end
 * (`asked`: ■, Stop…, End). A session that never had a tab — a timer's run,
 * a headless job, another tool's session, a scout — is never listed however
 * it ended (owner, 2026-12-16). One stopped at its limit and continued
 * elsewhere (ADR-090) is left out: the conversation goes on under the new
 * session.
 */
export function endedSince(
  before: ReadonlyMap<string, RunningAgent>,
  sessions: ReadonlyMap<string, SessionSummary>,
  asked: ReadonlySet<string> = new Set(),
  now = Date.now(),
): ClosedTab[] {
  const out: ClosedTab[] = []
  for (const [id, r] of before) {
    const s = sessions.get(id)
    if (!s || s.status !== 'ended' || s.limit_hit) continue
    if (!r.tab && !asked.has(id)) continue
    // Nothing was said in it: nothing to bring back (lib/emptySession.ts).
    if (isEmptySession(s)) continue
    out.push({
      sessionId: id,
      title: r.title,
      projectId: r.projectId,
      ...(s.cwd || r.cwd ? { cwd: s.cwd || r.cwd } : {}),
      closedAt: s.idle_ended_at || now,
      ...(r.project ? { project: r.project } : {}),
      from: r.tab ? 'tab' : 'row',
    })
  }
  return out
}

/** The sessions this window asked to end (`markEnding`), read by `endedSince`; in memory only. */
const endingAsked = new Set<string>()
const ENDING_ASKED_MAX = 200

/** Says this window asked a session to end (■, Stop…, End, a closing tab): it goes on the list once it has, background or not. */
export function markEnding(sessionId: string): void {
  endingAsked.delete(sessionId)
  endingAsked.add(sessionId)
  if (endingAsked.size > ENDING_ASKED_MAX) endingAsked.delete(endingAsked.values().next().value as string)
}

/** The sessions asked to end so far (`markEnding`). */
export function endingMarked(): ReadonlySet<string> {
  return endingAsked
}

/**
 * Puts on the list every agent conversation the sidebar listed as running
 * that has ended since the last poll (`runningAgents`, `endedSince`), without
 * displacing what a tab's close wrote (`recordMissing`). Nothing until the
 * session list has answered (`ready`); the first list only takes note, so
 * what ended before the window opened stays History's.
 */
export function useRecentlyEnded(projects: readonly ProjectNode[], sessions: ReadonlyMap<string, SessionSummary>, ready: boolean): void {
  const before = useRef<Map<string, RunningAgent> | null>(null)
  useEffect(() => {
    if (!ready) return
    const prev = before.current
    before.current = runningAgents(projects)
    if (prev) recordMissing(endedSince(prev, sessions, endingMarked()))
  }, [projects, sessions, ready])
}

/** Drops a session from the list: it was reopened. */
export function forgetClosed(sessionId: string): void {
  const list = loadRecentlyClosed()
  if (!list.some((e) => e.sessionId === sessionId)) return
  save(list.filter((e) => e.sessionId !== sessionId))
}

/**
 * What closing `tab` (or only its pane `paneId`) puts on the list: each agent
 * conversation in it — a session's or a watched session's pane — never a
 * shell, a file or a page. `title` is the tab's name, used for a tab of one
 * pane; a split names each pane by its session.
 */
export function closedEntries(
  tab: Tab,
  paneId: string | undefined,
  sessions: ReadonlyMap<string, SessionSummary>,
  title: string,
  name: (s: SessionSummary) => string,
  now = Date.now(),
  at?: number,
): ClosedTab[] {
  const all = leaves(tab.root)
  const closing = paneId ? all.filter((l) => l.id === paneId) : all
  const out: ClosedTab[] = []
  for (const l of closing) {
    if (l.target.kind === 'remote' && l.target.machine && l.target.remote) {
      out.push({
        sessionId: l.target.sessionId,
        title: title || 'session',
        projectId: tab.projectId,
        closedAt: now,
        machine: l.target.machine,
        remote: l.target.remote,
        ...(l.target.machineName ? { machineName: l.target.machineName } : {}),
        ...(at !== undefined && at >= 0 ? { at } : {}),
      })
      continue
    }
    if (l.target.kind !== 'session' && l.target.kind !== 'observe') continue
    const s = sessions.get(l.target.sessionId)
    if (s?.kind === 'shell') continue
    // A tab on a conversation nobody typed into: nothing to reopen (lib/emptySession.ts).
    if (s && isEmptySession({ ...s, status: 'ended' })) continue
    const one = all.length === 1
    out.push({
      sessionId: l.target.sessionId,
      title: (one && title) || (s ? name(s) : '') || title || 'session',
      projectId: tab.projectId,
      ...(s?.cwd ? { cwd: s.cwd } : {}),
      closedAt: now,
      ...(at !== undefined && at >= 0 ? { at } : {}),
    })
  }
  return out
}

/** The rows the sidebar lists: the newest, leaving out any whose session has a tab again. */
export function shownClosed(list: readonly ClosedTab[], open: ReadonlySet<string>, n = RECENTLY_CLOSED_SHOWN): ClosedTab[] {
  return list.filter((e) => !open.has(e.sessionId)).slice(0, n)
}

/**
 * How bringing a closed tab back goes:
 * - `tab`: the session has a tab already; bring it to the front.
 * - `open`: it still runs (or is listed and cannot be continued): open it as
 *   a click on its row does — its terminal, or its conversation read-only.
 * - `resume`: it ended and can be continued: `--resume` under its own id.
 *   `checked` is false when nothing said it can be — the list does not
 *   carry it, or carries it without its `resume` answer yet (the poll right
 *   after it ended): the session's own page is asked first (`GET
 *   /v1/sessions/{id}`), and the plan made again from that, so a session
 *   with no transcript opens read-only rather than a refused start (a 400 on
 *   Linux CI, 2026-10-21).
 * - `page`: the list no longer carries it and its folder is unknown: its
 *   session page, which has *Continue here*.
 */
export type ReopenPlan =
  | { do: 'tab' }
  | { do: 'open'; session: SessionSummary }
  | { do: 'resume'; cwd: string; permissionMode?: string; checked: boolean }
  | { do: 'page' }

export function reopenPlan(entry: ClosedTab, session: SessionSummary | undefined, hasTab: boolean): ReopenPlan {
  if (hasTab) return { do: 'tab' }
  if (session && session.status !== 'ended') return { do: 'open', session }
  // A session the list says cannot be continued here opens read-only, its reason in the pane.
  if (session && session.resume && !session.resume.ok) return { do: 'open', session }
  const cwd = session?.cwd || entry.cwd
  if (!cwd) return session ? { do: 'open', session } : { do: 'page' }
  const mode = session?.resume?.permission_mode
  const checked = !!session?.resume?.ok
  return mode ? { do: 'resume', cwd, permissionMode: mode, checked } : { do: 'resume', cwd, checked }
}

/** A quiet age for a row: "now", "2 min", "1 h", "3 d". */
export function closedAgo(at: number, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - at) / 1000))
  if (s < 60) return 'now'
  const m = Math.floor(s / 60)
  if (m < 60) return `${m} min`
  const h = Math.floor(m / 60)
  if (h < 48) return `${h} h`
  return `${Math.floor(h / 24)} d`
}

/** Titles that say nothing about which conversation it was (lib/sidebar.ts sessionTitle's last resort). */
const NAMELESS = new Set(['', 'session', 'new session'])

/** The last part of a folder, on either kind of path. */
function folderName(cwd: string | undefined): string {
  return (cwd ?? '').replace(/[\\/]+$/, '').split(/[\\/]/).pop() ?? ''
}

/** Where a closed tab belonged, for a row's second line: its project's name, else its folder's. */
export function closedProject(e: Pick<ClosedTab, 'project' | 'cwd'>, project?: string): string {
  return e.project || project || folderName(e.cwd)
}

/**
 * What a row is called: the name its tab had, else — when the session had no
 * title yet — its project (else its folder) and the time it closed,
 * "caprock · 15:42", never a bare *new session* (owner, 2026-12-16: five
 * rows of *new session* could not be told apart). `project` is the project's
 * name when the entry does not carry one.
 */
export function closedName(e: Pick<ClosedTab, 'title' | 'project' | 'cwd' | 'closedAt'>, now = Date.now(), project?: string): string {
  const title = e.title.trim()
  if (!NAMELESS.has(title.toLowerCase())) return title
  const where = closedProject(e, project) || 'session'
  return `${where} · ${endedClock(e.closedAt, now)}`
}
