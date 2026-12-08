/**
 * Jarvis, pure (.ai/04-ui.md § Jarvis): the muted projects, what the screen
 * shows of a digest, and where a command line's `@project text` goes.
 *
 * Owner, 2026-11-15 (translated from Russian): "an orchestrator of the other
 * agents — not switching between projects, everything in one place, and from
 * there you can conveniently control it". V1 has no model: the daemon's
 * digest (GET /v1/jarvis) is deterministic, and so is everything here.
 */
import type { JarvisAgent, JarvisBrief, JarvisDigest, JarvisHandled, JarvisNeed } from './api'

/** The projects muted with a chip's ×, per browser. */
export const JARVIS_MUTED_KEY = 'caprock.jarvis.muted'

export function loadMuted(): Set<string> {
  try {
    const v = JSON.parse(localStorage.getItem(JARVIS_MUTED_KEY) ?? '[]') as unknown
    return new Set(Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [])
  } catch {
    return new Set()
  }
}

export function saveMuted(muted: ReadonlySet<string>): void {
  try {
    if (muted.size === 0) localStorage.removeItem(JARVIS_MUTED_KEY)
    else localStorage.setItem(JARVIS_MUTED_KEY, JSON.stringify([...muted]))
  } catch {
    /* private window or blocked storage: muted for this visit only */
  }
}

/** What the screen draws: muted projects hidden everywhere, one project when a chip is picked. */
export function shownOf(d: JarvisDigest, muted: ReadonlySet<string>, only?: string): { needs: JarvisNeed[]; agents: JarvisAgent[] } {
  const keep = (project: string) => !muted.has(project) && (!only || project === only)
  return {
    // A task runner's approval belongs to no project (session_id and project
    // are ''): no chip picks or mutes it.
    needs: (d.needs_you ?? []).filter((n) => (n.kind === 'approval' && !n.session_id) || keep(n.project)),
    agents: (d.agents ?? []).filter((a) => keep(a.project)),
  }
}

/** A needs-you row's identity: one session can wait on one thing of each kind; a CI row is its project's. */
export function needKey(n: JarvisNeed): string {
  if (n.kind === 'ci') return `ci:${n.project}`
  return `${n.kind}:${n.session_id}:${n.approval_id ?? ''}`
}

/** The word a needs-you row leads with. */
export function needWord(kind: JarvisNeed['kind']): string {
  switch (kind) {
    case 'permission': return 'Permission'
    case 'question': return 'Question'
    case 'approval': return 'Approval'
    case 'loop': return 'Looping'
    case 'ci': return 'CI'
  }
}

/**
 * Not now: a needs-you card hidden for NOT_NOW_MS, then back — per browser
 * (`caprock.jarvis.notnow`, needKey → until, unix ms). A card the person
 * answers in the terminal leaves the digest on its own and is not kept here.
 */
export const JARVIS_NOT_NOW_KEY = 'caprock.jarvis.notnow'
export const NOT_NOW_MS = 3600_000

export function loadNotNow(now: number): Map<string, number> {
  try {
    const v = JSON.parse(localStorage.getItem(JARVIS_NOT_NOW_KEY) ?? '{}') as unknown
    const out = new Map<string, number>()
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      for (const [k, until] of Object.entries(v as Record<string, unknown>)) {
        if (typeof until === 'number' && until > now) out.set(k, until)
      }
    }
    return out
  } catch {
    return new Map()
  }
}

export function saveNotNow(m: ReadonlyMap<string, number>): void {
  try {
    if (m.size === 0) localStorage.removeItem(JARVIS_NOT_NOW_KEY)
    else localStorage.setItem(JARVIS_NOT_NOW_KEY, JSON.stringify(Object.fromEntries(m)))
  } catch {
    /* private window or blocked storage: hidden for this visit only */
  }
}

/** The needs a Not now still hides at `now`. */
export function notNowShown(needs: readonly JarvisNeed[], hidden: ReadonlyMap<string, number>, now: number): JarvisNeed[] {
  return needs.filter((n) => !((hidden.get(needKey(n)) ?? 0) > now))
}

/** What Hand to agent sends for a red default branch. */
export function ciTask(n: JarvisNeed): string {
  const what = [n.workflow, n.job].filter(Boolean).join(' / ') || 'the failing workflow'
  const on = n.branch ? ` on ${n.branch}` : ''
  return `Fix the red CI${on}: ${what}.${n.url ? ` ${n.url}` : ''}`
}

/** One piece of a brief line: plain text, or a link to its source. */
export type BriefPart =
  | { text: string }
  | { text: string; session: string }
  | { text: string; url: string }
  | { text: string; cost: true }

/** One brief line: a category label and the line. */
export interface BriefLine { label: string; kind: 'finished' | 'broke' | 'spend'; parts: BriefPart[]; project?: string }

/**
 * The brief: short category-labelled lines from the digest's facts, written
 * here so the words can be put in another language later. Done, broke and
 * spend, nothing else — no tool calls. `muted` projects are left out of the
 * names, as everywhere on the screen; the spend is the machine's.
 */
export function briefLines(b: JarvisBrief | undefined, muted: ReadonlySet<string> = new Set(), fmtUSD: (v: number) => string = (v) => `$${v.toFixed(2)}`): BriefLine[] {
  if (!b) return []
  const out: BriefLine[] = []
  const midnight = new Date(b.since)
  const overnight = !(midnight.getHours() === 0 && midnight.getMinutes() === 0)
  const label = overnight ? 'Overnight' : 'Today'
  const named = (b.finished ?? []).filter((f) => !muted.has(f.project))
  if (b.finished_count > 0) {
    const n = b.finished_count
    // Sessions, not agents: the summary above counts the live agents done
    // at their prompt; this counts every session that finished in the window.
    const parts: BriefPart[] = [{ text: `${n} ${n === 1 ? 'session' : 'sessions'} finished` }]
    named.forEach((f, i) => {
      parts.push({ text: i === 0 ? ': ' : ', ' })
      parts.push({ text: f.title || 'untitled', session: f.session_id })
      // A session titled after its project names it once.
      if (f.project && f.project.toLowerCase() !== (f.title || '').toLowerCase()) parts.push({ text: ` (${f.project})` })
    })
    const rest = n - named.length
    if (named.length > 0 && rest > 0) parts.push({ text: ` and ${rest} more` })
    parts.push({ text: '.' })
    out.push({ label, kind: 'finished', parts })
  }
  for (const r of (b.broken ?? []).filter((x) => !muted.has(x.project))) {
    const parts: BriefPart[] = [{ text: `CI red on ${r.branch || 'the default branch'} in ${r.project}: ` }]
    parts.push(r.url ? { text: r.workflow || 'a workflow', url: r.url } : { text: r.workflow || 'a workflow' })
    parts.push({ text: '.' })
    out.push({ label: 'Broke', kind: 'broke', parts, project: r.project })
  }
  out.push({ label: 'Spend', kind: 'spend', parts: [
    { text: `${fmtUSD(b.spend_today_usd)} today, ${fmtUSD(b.spend_yesterday_usd)} yesterday`, cost: true },
    { text: ', at API list price.' },
  ] })
  return out
}

/** A Handled for you row, in plain words. */
export function handledText(h: JarvisHandled): string {
  if (h.kind === 'morning') return 'Sent the morning summary to Telegram'
  const idle = h.after_ms ? ` after ${fmtSpan(h.after_ms)} idle with no tab open` : ' idle with no tab open'
  return `Ended ${h.title || 'a session'}${h.project ? ` in ${h.project}` : ''}${idle}`
}

function fmtSpan(ms: number): string {
  const min = Math.round(ms / 60_000)
  if (min < 60) return `${min} min`
  const h = Math.round(min / 6) / 10
  return `${h % 1 === 0 ? h.toFixed(0) : h} h`
}

/** A needs-you row older than this is drawn faded: still listed, never cut off (the digest has no age limit). */
export const OLD_NEED_MS = 12 * 3600_000

/** A turn stopped on an error, which the digest sends as a question ("Stopped: rate limit"). */
export function isStopped(n: JarvisNeed): boolean {
  return n.kind === 'question' && /^stopped\b/i.test(n.title)
}

/** Why a row offers only Open terminal (rule 7). */
export const NOT_OURS_TITLE = 'Caprock did not start this session, so it will not type into it. Answer it in its own terminal.'

/** The parsed command line. */
export type JarvisCommand =
  | { kind: 'hint'; text: string }
  | { kind: 'send'; project: string; text: string }

/**
 * `@project text`: the project is the longest known name the line starts
 * with (names may hold spaces), else the first word after the @.
 */
export function parseCommand(line: string, projects: readonly string[]): JarvisCommand {
  const t = line.trim()
  if (!t.startsWith('@')) return { kind: 'hint', text: 'Start with @project, then what to do' }
  const rest = t.slice(1)
  const lower = rest.toLowerCase()
  let project = ''
  for (const p of projects) {
    const pl = p.toLowerCase()
    if ((lower === pl || lower.startsWith(`${pl} `)) && p.length > project.length) project = p
  }
  if (!project) {
    const word = rest.split(/\s+/)[0] ?? ''
    if (!word) return { kind: 'hint', text: 'Name a project after the @' }
    return { kind: 'hint', text: `No project named ${word}` }
  }
  const text = rest.slice(project.length).trim()
  if (!text) return { kind: 'hint', text: `Say what ${project} should do` }
  return { kind: 'send', project, text }
}

/** The project names `@` offers while the first word is typed, best first. */
export function suggest(line: string, projects: readonly string[], limit = 6): string[] {
  const m = /^@(\S*)$/.exec(line.trimStart())
  if (!m) return []
  const q = m[1]!.toLowerCase()
  const starts = projects.filter((p) => p.toLowerCase().startsWith(q))
  const inside = projects.filter((p) => !p.toLowerCase().startsWith(q) && p.toLowerCase().includes(q))
  return [...starts, ...inside].slice(0, limit)
}

/** Where a command goes: the queue of a live agent Caprock started, or a new session in the project's folder. */
export type JarvisRoute =
  | { kind: 'queue'; agent: JarvisAgent; of: number; skipped: number }
  | { kind: 'spawn'; dir?: string; skipped: number }

/**
 * The project's live agent Caprock started, the most recently active one
 * when there are several (`of` says how many, for the toast). With none, a
 * new session; `skipped` counts the live ones it may not type into (rule 7).
 * The folder is any of its agents' (the digest carries no project folder).
 */
export function routeCommand(d: JarvisDigest, project: string): JarvisRoute {
  const mine = (d.agents ?? []).filter((a) => a.project === project)
  const ours = mine.filter((a) => a.controllable).sort((a, b) => b.last_activity_at - a.last_activity_at)
  const skipped = mine.length - ours.length
  if (ours[0]) return { kind: 'queue', agent: ours[0], of: ours.length, skipped }
  return { kind: 'spawn', dir: mine.find((a) => a.dir)?.dir, skipped }
}

/** The headline, in the order the owner reads it. */
export function headlineParts(h: JarvisDigest['headline']): { text: string; tone?: 'warn' | 'danger' }[] {
  const parts: { text: string; tone?: 'warn' | 'danger' }[] = [
    { text: `${h.working} working` },
    { text: `${h.waiting_you} waiting for you`, tone: h.waiting_you > 0 ? 'warn' : undefined },
  ]
  if (h.stuck > 0) parts.push({ text: `${h.stuck} stuck`, tone: 'danger' })
  parts.push({ text: `${h.sessions_today} ${h.sessions_today === 1 ? 'session' : 'sessions'} today` })
  return parts
}

/** Agents by project, in first-seen order (the daemon's: waiting, stuck, working). */
export function byProject(agents: readonly JarvisAgent[]): [string, JarvisAgent[]][] {
  const m = new Map<string, JarvisAgent[]>()
  for (const a of agents) {
    const list = m.get(a.project)
    if (list) list.push(a)
    else m.set(a.project, [a])
  }
  return [...m]
}

/** The screen's first sentence: the state of things in plain words. */
export function summaryLine(needs: number, active: readonly JarvisAgent[], finished: number): string {
  const projects = [...new Set(active.map((a) => a.project))]
  const named = projects.length <= 3 ? projects.join(', ') : `${projects.slice(0, 3).join(', ')} and ${projects.length - 3} more`
  const work = active.length === 0 ? 'No agent is working right now'
    : `${active.length} ${active.length === 1 ? 'agent is' : 'agents are'} working, in ${named}`
  const you = needs === 0 ? 'nothing needs you' : `${needs} ${needs === 1 ? 'thing needs' : 'things need'} you`
  const rest = finished > 0 ? ` ${finished} finished and ${finished === 1 ? 'waits' : 'wait'} for a next task.` : ''
  return `${work}; ${you}.${rest}`
}
