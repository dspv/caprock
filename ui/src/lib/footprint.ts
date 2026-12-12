/**
 * The footprint (.ai/03-contracts.md § Footprint): what Caprock itself costs
 * this machine — memory and CPU of every Caprock process, the data directory
 * on disk, the daemon's own disk reads and writes — and the duplicate or
 * orphaned Caprock processes that make it cost more, so a person can tell at
 * a glance whether a slow machine is Caprock or not. The status strip shows
 * the two totals and opens the rest (FootprintPanel.tsx), which is `caprock
 * doctor` in the window: *Copy report* builds the same text the command
 * prints, pinned to it by one fixture (testdata/footprint/).
 */
import { useEffect, useRef, useState } from 'react'
import { api } from './api'
import { live } from './live'
import { useApi } from './useApi'
import { fmtCPU, fmtMem, type ProcGroup, type ProcUsage } from './resources'

export interface CaprockProc {
  pid: number
  exe?: string
  /** The data directory a daemon was started with; absent for the default. */
  data_dir?: string
  mem_bytes: number
  started_at?: number
}

export interface IOWindow {
  read_bytes: number
  write_bytes: number
  seconds: number
}

/** One row of `disk_io.by_source`: `sql store.scanEventParts`, `cursor database`, `unattributed`, … */
export interface ReadSource {
  source: string
  read_bytes: number
  logical_bytes?: number
  ops: number
}

export interface FootprintVerdict {
  level: 'ok' | 'warn'
  code: string
  text: string
}

/** One process that looks abandoned (03-contracts.md § Footprint, `orphans`). */
export interface Orphan {
  pid: number
  /** With `pid`, names the process: a stop sends both, and a pid since reused is not touched. */
  started_at: number
  kind: 'caprock_daemon' | 'caprock_holder' | 'caprock_old_holder' | 'caprock_other' | 'claude' | 'codex' | 'mcp_server' | 'claude_child' | string
  label: string
  /** The command line, cut to 160 characters, credentials hidden. */
  cmd?: string
  exe?: string
  data_dir?: string
  data_dir_gone?: boolean
  /** Absent until there are two samples. */
  cpu_pct?: number
  mem_bytes: number
  /** The folder it runs in, when the OS lets it be read (2026-12-12). */
  cwd?: string
  /** The ended session a claude or codex ran (2026-12-12). */
  session_id?: string
  why: string
  /** A holder the daemon stops on its own. */
  auto?: boolean
  /**
   * Why Free up memory leaves it alone although it is listed: a test copy whose agent is still
   * running. Never ticked; Stop on its row may still stop it.
   */
  hold?: string
}

export interface OrphanReport {
  /** True when `list` was taken for this answer; otherwise the counts are the last scan's and the list is empty. */
  scanned: boolean
  at: number
  count: number
  by_kind: Record<string, number> | null
  /** Every listed process's memory together; absent from a daemon before 2026-10-18. */
  mem_bytes?: number
  list: Orphan[] | null
  note?: string
}

export interface OrphanTarget { pid: number; started_at: number }

export interface OrphanStopResult {
  stopped: Orphan[] | null
  /** Got SIGTERM and was still there 5 s later; nothing more was sent (Force stop is the second click). */
  running?: Orphan[] | null
  failed: { pid: number; error: string }[] | null
}

export interface Footprint {
  at: number
  daemon_running: boolean
  data_dir: string
  exe?: string
  memory: {
    daemon?: ProcUsage
    app?: ProcUsage
    webview?: ProcGroup
    hosts: { count: number; mem_bytes: number; cpu_pct: number; orphans: number; reapable: number }
    other_daemons_mem_bytes: number
    total_mem_bytes: number
    total_cpu_pct: number
  }
  disk: {
    total_bytes: number
    /** caprock.db with its -wal and -shm; `wal_bytes` is the -wal alone. */
    database_bytes: number
    wal_bytes: number
    pastes_bytes: number
    logs_bytes: number
    binaries_bytes: number
    other_bytes: number
    /**
     * The volume that holds the data directory: free as the user may write it, and its size.
     * Absent when it could not be read, and from a daemon before 2026-11-22.
     */
    volume_free_bytes?: number
    volume_total_bytes?: number
  }
  /** The daemon's own reads and writes; absent in an offline report. */
  disk_io?: {
    interval_s: number
    samples: number
    last_minute?: IOWindow
    last_hour?: IOWindow
    since_start?: IOWindow
    /** `last_hour`'s reads by what ran when they were made, largest first (03-contracts.md § Footprint); absent from a daemon before 2026-11-21. */
    by_source?: ReadSource[] | null
    error?: string
  }
  duplicates: {
    daemons: CaprockProc[] | null
    apps: CaprockProc[] | null
    other_install_holders: { count: number; orphans: number; exes: { exe: string; count: number }[] | null }
  }
  /** Processes that look abandoned; absent from a daemon that predates the scan. */
  orphans?: OrphanReport
  verdicts: FootprintVerdict[] | null
  /** What the daemon did about its footprint on its own, oldest first. */
  actions: { at: number; what: string }[] | null
  error?: string
}

/** The open doctor asks for the orphan list this often while the page is visible; a hidden window asks nothing (lib/visible.ts). */
export const FOOTPRINT_POLL_MS = 10_000
/**
 * The strip's footprint comes as a `footprint` frame on /v1/live when it
 * changes (03-contracts.md § Footprint); it asks on mount and then this often
 * as the fallback, for a daemon before the frame. It asked every 10 s
 * (docs/app-window-footprint-2026-10-19.md).
 */
export const FOOTPRINT_FALLBACK_MS = 60_000

/** The newer of an answer and a pushed frame, by the report's own time. */
export function newerFootprint(asked: Footprint | undefined, pushed: Footprint | undefined): Footprint | undefined {
  if (!pushed) return asked
  if (!asked) return pushed
  return pushed.at >= asked.at ? pushed : asked
}

/** The latest footprint, or undefined before the first answer and from a daemon without the endpoint. */
export function useFootprint() {
  const q = useApi(() => api.footprint(), [], { live: false, intervalMs: FOOTPRINT_FALLBACK_MS, keepUnchanged: true })
  const [pushed, setPushed] = useState<Footprint>()
  useEffect(() => live.onFrame((f) => { if (f.type === 'footprint' && f.data) setPushed((cur) => newerFootprint(cur, f.data)) }), [])
  return { ...q, data: newerFootprint(q.data, pushed) }
}

/**
 * How long the open doctor waits for its list before it gives up on that
 * request and says so; the next poll asks again. A request with no end held
 * every later poll behind it (useApi never overlaps one question), and the
 * panel said "Looking…" for hours (2026-12-12).
 */
export const ORPHAN_LIST_TIMEOUT_MS = 60_000
/** After this long without the list the panel says the check is slow and names `caprock doctor`. */
export const ORPHAN_LIST_SLOW_MS = 15_000

/** `ask`, given up after `ms`: its request aborted and the promise rejected with a sentence. */
export function withTimeout<T>(ask: (signal: AbortSignal) => Promise<T>, ms: number): Promise<T> {
  const c = new AbortController()
  return new Promise<T>((resolve, reject) => {
    const t = setTimeout(() => {
      c.abort()
      reject(new Error(`no answer in ${Math.round(ms / 1000)} s`))
    }, ms)
    ask(c.signal).then(
      (v) => { clearTimeout(t); resolve(v) },
      (e: unknown) => { clearTimeout(t); reject(e instanceof Error ? e : new Error(String(e))) },
    )
  })
}

/**
 * The footprint with the orphan list: the open doctor asks for it every 10 s
 * like the strip, and only while it is open. The daemon answers with a scan
 * up to 30 s old; `checkNow` (Check now) asks it to take one at once. A
 * request with no answer in ORPHAN_LIST_TIMEOUT_MS is given up, so `error`
 * says so and the next poll asks again.
 */
export function useFootprintWithOrphans() {
  const fresh = useRef(false)
  const q = useApi(() => {
    const now = fresh.current
    fresh.current = false
    return withTimeout((signal) => api.footprint(true, now, signal), ORPHAN_LIST_TIMEOUT_MS)
  }, [], { live: false, intervalMs: FOOTPRINT_POLL_MS, keepUnchanged: true })
  return { ...q, checkNow: () => { fresh.current = true; q.refresh() } }
}

/**
 * Why a leftover is safe to stop, or worth a look before: one sentence per
 * kind, under each process in the doctor's list (2026-12-12, owner: say what
 * it is and whether stopping it is safe).
 */
export function stopAdvice(o: Orphan): string {
  switch (o.kind) {
    case 'caprock_other': return 'A Caprock command whose parent has exited: nothing waits for it. Safe to stop; left alone it only holds its memory.'
    case 'claude': return 'A Claude Code process whose session is over. Stopping it ends only this process; the session stays in Caprock.'
    case 'codex': return 'A Codex process whose session is over. Stopping it ends only this process; the session stays in Caprock.'
    case 'mcp_server': return 'An MCP server whose agent has exited: nothing talks to it now. Safe to stop; the next session starts its own.'
    case 'claude_child': return 'Started from a Claude Code session that has exited. It may be a server you left running on purpose: stop it only if you do not need it.'
    default: return o.why
  }
}

/** The row keys whose processes the panel lists one by one, each with its own Stop. */
export const LEFTOVER_ROWS: ReadonlySet<string> = new Set(['commands', 'claude', 'codex', 'helpers'])

/** "caprock" for /Users/u/dev/caprock: the folder a process runs in, as a person names it. */
export function folderName(dir: string | undefined): string | undefined {
  if (!dir) return undefined
  const parts = dir.replace(/[/\\]+$/, '').split(/[/\\]/)
  return parts[parts.length - 1] || dir
}

/**
 * The orphans in one figure, undefined when there are none: "Orphans: 3 ·
 * 410 MB" in the doctor, "3 orphans" on the strip (`short`), where the width
 * is already spent (NARROW_STRIP_PX) and the memory is in the tooltip.
 */
export function orphanFigure(o: OrphanReport | undefined, short = false): string | undefined {
  if (!o || o.count <= 0) return undefined
  if (short) return `${o.count} ${o.count === 1 ? 'orphan' : 'orphans'}`
  return `Orphans: ${o.count}${o.mem_bytes ? ` · ${fmtBytes(o.mem_bytes)}` : ''}`
}

/** daemon.Age: "40s", "12m", "3h", "7d" (days from 48 hours). */
export function age(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000))
  if (s >= 48 * 3600) return `${Math.floor(s / 86400)}d`
  if (s >= 3600) return `${Math.floor(s / 3600)}h`
  if (s >= 60) return `${Math.floor(s / 60)}m`
  return `${s}s`
}

/** "2.2 GB", "340 MB", "12 KB": a size on disk, in the binary units fmtMem uses, down to kilobytes. */
export function fmtBytes(bytes: number | undefined): string {
  if (bytes === undefined || !Number.isFinite(bytes) || bytes < 0) return '—'
  if (bytes >= 2 ** 20) return fmtMem(bytes)
  if (bytes >= 1024) return `${Math.round(bytes / 1024)} KB`
  return `${bytes} B`
}

export function warnings(f: Footprint | undefined): FootprintVerdict[] {
  return (f?.verdicts ?? []).filter((v) => v.level === 'warn' && !RETIRED.has(v.code))
}

/**
 * Warnings an older daemon still sends that are no longer problems. A large
 * history (`database_large`, over 2 GiB until 2026-11-22) is what keeping
 * every session looks like, and keeping it is the product (owner,
 * 2026-11-22, translated: "isn't it our strength that we keep everything?").
 */
const RETIRED = new Set(['database_large'])

/** The window: the app's own process and the web view helpers that draw it. */
export function windowUsage(f: Footprint): { mem_bytes: number; cpu_pct: number; procs: number } | undefined {
  const { app, webview } = f.memory
  if (!app && !webview) return undefined
  return {
    mem_bytes: (app?.mem_bytes ?? 0) + (webview?.mem_bytes ?? 0),
    cpu_pct: (app?.cpu_pct ?? 0) + (webview?.cpu_pct ?? 0),
    procs: (app ? 1 : 0) + (webview?.count ?? 0),
  }
}

// --- the report, as `caprock doctor` prints it (cmd/caprock/doctor.go) ----

/**
 * Go's text/tabwriter as doctor.go sets it up (minwidth 0, padding 2,
 * spaces): every cell but a row's last is padded to its column's widest plus
 * two; the last is written as it is. Trailing spaces stay, as Go writes them.
 */
function tabwrite(rows: string[][]): string[] {
  const widths: number[] = []
  for (const r of rows) r.slice(0, -1).forEach((c, i) => { widths[i] = Math.max(widths[i] ?? 0, c.length) })
  return rows.map((r) => r.map((c, i) => (i === r.length - 1 ? c : c.padEnd(widths[i]! + 2))).join(''))
}

/** daemon.Bytes: "2.1 GB", "340 MB", "12 KB", "512 B". */
export function goBytes(n: number): string {
  const k = 1024
  if (n >= k * k * k) return `${(n / (k * k * k)).toFixed(1)} GB`
  if (n >= k * k) return `${(n / (k * k)).toFixed(0)} MB`
  if (n >= k) return `${(n / k).toFixed(0)} KB`
  return `${Math.round(n)} B`
}

/** doctor.go's span: "1h05m", "12m", "40s". */
function span(sec: number): string {
  if (sec >= 3600) return `${Math.floor(sec / 3600)}h${String(Math.floor((sec % 3600) / 60)).padStart(2, '0')}m`
  if (sec >= 60) return `${Math.floor((sec + 30) / 60)}m`
  return `${sec}s`
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

/** Go's "Jan 2 15:04", in local time. */
function stamp(ms: number): string {
  const d = new Date(ms)
  return `${MONTHS[d.getMonth()]} ${d.getDate()} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

const pct = (p: number) => `${p.toFixed(1)}%`

/**
 * The footprint as `caprock doctor` prints it, line for line, so a report
 * copied from the panel is the one a terminal would have printed. A change to
 * printDoctor changes testdata/footprint/doctor.txt, and this test with it.
 */
export function footprintText(f: Footprint): string {
  const B = goBytes
  const out: string[] = []
  const m = f.memory
  out.push(`data directory  ${f.data_dir}`)
  if (f.daemon_running) out.push(m.daemon ? `daemon          running, pid ${m.daemon.pid}` : 'daemon          running')
  else out.push('daemon          not running (figures read from the process table and the disk)')

  out.push('', 'Memory and CPU')
  const mem: string[][] = []
  if (m.daemon) mem.push(['  daemon', B(m.daemon.mem_bytes), pct(m.daemon.cpu_pct), ''])
  if (m.app) mem.push(['  desktop app', B(m.app.mem_bytes), pct(m.app.cpu_pct), ''])
  if (m.webview) mem.push(['  app window', B(m.webview.mem_bytes), pct(m.webview.cpu_pct), `${m.webview.count} web view processes`])
  const h = m.hosts
  mem.push(['  terminal holders', B(h.mem_bytes), pct(h.cpu_pct), `${h.count}, ${h.orphans} orphaned, ${h.reapable} reapable`])
  const daemons = f.duplicates.daemons ?? []
  if (daemons.length) mem.push(['  other daemons', B(m.other_daemons_mem_bytes), '', String(daemons.length)])
  mem.push(['  total', B(m.total_mem_bytes), pct(m.total_cpu_pct), ''])
  out.push(...tabwrite(mem))
  if (!f.daemon_running) out.push('  (CPU needs two samples; with no daemon it is not measured)')

  const d = f.disk
  const vol = d.volume_total_bytes ? `; ${B(Math.max(d.volume_free_bytes ?? 0, 0))} free of ${B(d.volume_total_bytes)} on its disk` : ''
  out.push('', `Disk (${B(d.total_bytes)} in the data directory${vol})`)
  out.push(...tabwrite([
    ['  database', B(d.database_bytes), `write-ahead log ${B(d.wal_bytes)}`],
    ['  pastes', B(d.pastes_bytes), ''],
    ['  logs', B(d.logs_bytes), ''],
    ['  binaries', B(d.binaries_bytes), ''],
    ['  other', B(d.other_bytes), ''],
  ]))

  const io = f.disk_io
  if (io) {
    out.push('', "The daemon's disk I/O")
    const rows: string[][] = []
    const win = (label: string, x?: IOWindow) => {
      if (x) rows.push([`  ${label}`, `read ${B(x.read_bytes)}`, `written ${B(x.write_bytes)}`, `over ${span(x.seconds)}`])
    }
    win('last minute', io.last_minute)
    win('last hour', io.last_hour)
    win('since start', io.since_start)
    out.push(...tabwrite(rows))
    if (!io.last_minute) out.push('  (read once a minute; the first interval is not over yet)')
    if (io.error) out.push(`  not measured: ${io.error}`)
  }

  out.push('', 'Duplicates')
  if (!daemons.length) out.push('  other daemons: none')
  for (const p of daemons) out.push(`  other daemon: pid ${p.pid} ${p.exe ?? ''} ${B(p.mem_bytes)}${p.data_dir ? `, data ${p.data_dir}` : ''}`)
  out.push(`  desktop apps: ${(f.duplicates.apps ?? []).length}`)
  const o = f.duplicates.other_install_holders
  out.push(`  terminal holders from another install: ${o.count}${o.count > 0 ? ` (${o.orphans} orphaned)` : ''}`)
  for (const e of o.exes ?? []) out.push(`    ${e.count}  ${e.exe}`)

  const orph = f.orphans
  if (orph) {
    out.push('', orph.count > 0 ? `Orphans: ${orph.count} · ${goBytes(orph.mem_bytes ?? 0)} (processes that look abandoned)` : 'Orphans (processes that look abandoned)')
    const list = orph.list ?? []
    if (!orph.scanned && orph.count > 0) out.push(`  ${orph.count} found at the last check; \`caprock doctor\` lists them`)
    else if (orph.count === 0) out.push('  none')
    for (const p of list) out.push(...orphanLines(f.at, p, '  '))
    if (list.length) out.push('  (stop one: caprock doctor --stop <pid>)')
    if (orph.note) out.push(`  note: ${orph.note}`)
  }

  if (io) { // the daemon's own report, not one read from outside
    out.push('', 'Done on its own (since the daemon started)')
    const acts = f.actions ?? []
    if (!acts.length) out.push('  nothing needed doing')
    for (const a of acts) out.push(`  ${stamp(a.at)}  ${a.what}`)
  }

  out.push('', 'Verdict')
  for (const v of f.verdicts ?? []) out.push(`  ${v.level.toUpperCase().padEnd(4)}  ${v.text}`)
  if (f.error) out.push('', `note: ${f.error}`)
  return out.join('\n') + '\n'
}

/** doctor.go's printOrphan: what, why, the command line, where. */
function orphanLines(at: number, p: Orphan, indent: string): string[] {
  const cpu = p.cpu_pct !== undefined && p.cpu_pct !== null ? ` · ${pct(p.cpu_pct)} CPU` : ''
  const out = [`${indent}pid ${p.pid}  ${p.label} · ${age(at - p.started_at)} old · ${goBytes(p.mem_bytes)}${cpu}${p.auto ? ' · stopped on its own' : ''}`, `${indent}  ${p.why}`]
  if (p.cmd) out.push(`${indent}  $ ${p.cmd}`)
  let where = p.exe ?? ''
  if (p.data_dir) where += `${where ? ' · ' : ''}data ${p.data_dir}${p.data_dir_gone ? ' (gone)' : ''}`
  if (where) out.push(`${indent}  ${where}`)
  return out
}

/** For the strip's tooltip: what the two figures are. */
export function footprintTitle(f: Footprint): string {
  return [
    `Caprock on this computer: ${fmtMem(f.memory.total_mem_bytes)} memory (${fmtCPU(f.memory.total_cpu_pct)} CPU) · ${fmtBytes(f.disk.total_bytes)} on disk`,
    ...(f.orphans && f.orphans.count > 0 ? [`${orphanFigure(f.orphans)} — processes that look abandoned`] : []),
    ...warnings(f).map((v) => v.text),
    'Click for what it is spent on — caprock doctor.',
  ].join('\n')
}

// --- the doctor in plain words (owner, 2026-10-15) --------------------------
//
// The owner opened the doctor on a day with three test daemons, four
// leftover servers and a busy disk, and read a wall of pids and paths
// (translated): "nothing is understandable". The panel now says one verdict
// line, then one row per kind of problem in words a non-engineer reads in
// three seconds; pids, paths and the daemon's own sentences are one click
// down, under Details.

/** A temporary folder or an agent's worktree: where agent work starts throwaway daemons. */
const THROWAWAY = [
  /[/\\]\.claude[/\\]worktrees[/\\]/,
  /[/\\]\.claude[/\\]jobs[/\\]/,
  /[/\\]scratchpad[/\\]/,
  /^\/(private\/)?tmp\//,
  /^\/(private\/)?var\/folders\//,
  /[/\\]Temp[/\\]/i,
]

export function isThrowawayPath(p: string | undefined): boolean {
  return Boolean(p) && THROWAWAY.some((r) => r.test(p!))
}

/** A Caprock started from a temporary folder or a worktree: agent work, not the person's app. */
export function isTestCopy(o: { exe?: string; data_dir?: string; data_dir_gone?: boolean }): boolean {
  return Boolean(o.data_dir_gone) || isThrowawayPath(o.data_dir) || isThrowawayPath(o.exe)
}

/**
 * Where a process came from, in words: "worktree phone-end", "agent
 * scratchpad caprock-triage", "a temporary folder". Undefined for a path
 * that is none of those.
 */
export function startedFrom(...paths: (string | undefined)[]): string | undefined {
  for (const p of paths) {
    if (!p) continue
    const wt = /[/\\]\.claude[/\\]worktrees[/\\]([^/\\]+)/.exec(p)
    if (wt) return `worktree ${wt[1]}`
    const job = /[/\\]\.claude[/\\]jobs[/\\]([^/\\]+)/.exec(p)
    if (job) return `agent job ${job[1]!.slice(0, 8)}`
    const sp = /[/\\]scratchpad[/\\]([^/\\]+)/.exec(p)
    if (sp) return `agent scratchpad ${sp[1]}`
  }
  return paths.some(isThrowawayPath) ? 'a temporary folder' : undefined
}

/**
 * Whether Clean up ticks it by default. Everything the doctor lists may be
 * stopped (ADR-059); these are the ones that are safe to stop without
 * reading further. Left unticked: a terminal holder something still runs in
 * (stopping it closes that terminal) — an old install's above all, whose
 * session this Caprock still lists — a Caprock daemon for a data folder
 * that is not a temporary one (it may be a second install someone uses),
 * and a Caprock command inside an app bundle — and anything the daemon
 * holds (`hold`): a test copy whose agent is still running (2026-10-25:
 * Clean up offered two preview daemons agents were still using).
 */
export function safeToStop(o: Orphan): boolean {
  if (o.hold) return false
  switch (o.kind) {
    case 'caprock_daemon': return isTestCopy(o)
    case 'caprock_holder': return Boolean(o.auto)
    case 'caprock_old_holder': return false
    case 'caprock_other': return !/\.app[/\\]/.test(o.exe ?? '')
    default: return true
  }
}

export type DoctorRowKey = 'copies' | 'apps' | 'terminals' | 'old-terminals' | 'commands' | 'claude' | 'codex' | 'helpers' | 'reads' | 'disk' | 'wal' | 'daemon' | string

/** One row of the doctor: what, why in a line, how big, and what can be stopped. */
export interface DoctorRow {
  key: DoctorRowKey
  title: string
  count?: number
  /** One line, in words. */
  reason: string
  /** What the person can do about it, in words: a second line under the reason. */
  help?: string
  /** A button beside the value that does it: `storage` opens Settings → Storage. */
  action?: { key: 'storage'; label: string }
  /** "66 MB", "1.6 GB / hour". */
  value?: string
  /** Amber only for a real problem: a warning verdict. */
  warn: boolean
  /** What its Stop and Clean up may stop: listed by the doctor's scan, on the machine. */
  stoppable: Orphan[]
  /** The processes behind it, for Details: from the scan, or the duplicates when the scan has not landed. */
  procs: { pid: number; mem_bytes: number; cpu_pct?: number; started_at?: number; exe?: string; cmd?: string; data_dir?: string; data_dir_gone?: boolean; why?: string; label?: string }[]
  /**
   * Details' bullets: short facts the title, reason and help do not already
   * say — a threshold, the largest reader, a folder — built from the report's
   * fields, never a paraphrase of the reason. The daemon's own sentence stays
   * in the copied report and the CLI.
   */
  facts?: string[]
}

/*
 * Disk reads and Disk is nearly full say what they mean for the person and
 * what they can do (owner, 2026-11-20, translated: "it's not clear what to do
 * with this — can anything be done or not?"). `caprock doctor` says it in
 * longer sentences in its Verdict lines (internal/daemon/footprint.go,
 * diskReadsHighText and diskLowText), which the copied report keeps.
 *
 * The reads are the open window's screens refreshing from the database; while
 * the window is hidden its polls rest (lib/visible.ts) and the reads all but
 * stop (docs/resource-usage-audit-2026-10-18.md, F16).
 *
 * The history's size is never a warning (owner, 2026-11-22: keeping every
 * session is the product); the panel says it as a plain muted line.
 * A low disk under it is: the daemon warns under 5 GiB free on the data
 * directory's volume, and the row names the history as Caprock's share of it
 * without advising to delete it.
 *
 * Each row reads in three seconds (owner approved variant A, 2026-11-29): the
 * title with its figure on the same line, one or two short sentences of what
 * it is and what to do, and Details folded — a few bullets of facts not said
 * above it, built from the report's fields.
 */
export const READS_REASON = 'Caprock re-reads its own history for the open window. Safe for the disk, costs a little battery.'
export const READS_HELP = 'Nothing to do: it almost stops when the window is minimized.'

/** Disk is nearly full: how much is free, then Caprock's history on it, kept on purpose. */
export function diskLowReason(f: Footprint): string {
  const d = f.disk
  const free = fmtBytes(Math.max(d.volume_free_bytes ?? 0, 0))
  return d.volume_total_bytes ? `${free} free of ${fmtBytes(d.volume_total_bytes)} on the disk that holds Caprock's data.` : `${free} free on the disk that holds Caprock's data.`
}
export function diskLowHelp(f: Footprint): string {
  const d = f.disk
  const largest = d.database_bytes >= Math.max(d.pastes_bytes, d.logs_bytes, d.binaries_bytes, d.other_bytes)
  return `${largest ? "Caprock's largest item there is its history," : "Caprock's history there is"} ${fmtBytes(d.database_bytes)}, kept on purpose.`
}

/** The threshold a daemon's sentence names, "(over 500 MB)" or "(under 5.0 GB)"; undefined when it names none. */
function threshold(text: string | undefined, word: 'over' | 'under'): string | undefined {
  return new RegExp(`\\(${word} ([0-9.]+ [KMG]?B)\\)`).exec(text ?? '')?.[1]
}

const AGENTS: Record<string, string> = { claude: 'Claude', codex: 'Codex', cursor: 'Cursor', opencode: 'OpenCode', hermes: 'Hermes', gemini: 'Gemini' }
const agentName = (s: string) => AGENTS[s] ?? s.charAt(0).toUpperCase() + s.slice(1)

/**
 * What read the most in the hour, as Details' bullet says it: "Most of it:
 * Cursor database, 410 MB". Undefined when nothing was counted or the top row
 * is the sum of the rest (`other sources`). The names are
 * internal/diskio's (03-contracts.md § Footprint, `disk_io.by_source`).
 */
export function topReaderFact(by: ReadSource[] | null | undefined): string | undefined {
  const top = by?.[0]
  if (!top || top.read_bytes <= 0 || top.source === 'other sources') return undefined
  const size = fmtBytes(top.read_bytes)
  const n = top.source
  if (n === 'unattributed') return `Most of it (${size}): read while nothing Caprock counts was running`
  if (n.startsWith('paging')) return `Most of it (${size}): the system paging Caprock back into memory; this computer is short of memory`
  let name = n
  const sql = /^sql (.+)$/.exec(n)
  const tr = /^transcripts (\S+)(?:: (.+))?$/.exec(n)
  const db = /^(\S+) database$/.exec(n)
  if (sql) name = `Caprock's history (${sql[1]})`
  else if (tr) name = `${agentName(tr[1]!)} transcripts${tr[2] ? ` (${tr[2]})` : ''}`
  else if (db) name = `${agentName(db[1]!)} database`
  else if (n === 'dashboard files') name = 'Dashboard files'
  return `Most of it: ${name}, ${size}`
}

const STRAY_FACTS = ['Caprock never stops these on its own', 'From a terminal: caprock doctor --stop <pid>']

/** Unused terminals' Details: how many of all, their memory, and the ones left alone. */
function terminalFacts(h: Footprint['memory']['hosts']): string[] | undefined {
  if (h.orphans <= 0) return undefined
  const kept = h.orphans - h.reapable
  return [
    `${h.orphans} of ${h.count} terminal ${h.count === 1 ? 'holder' : 'holders'} unused`,
    `All terminal holders together: ${fmtBytes(h.mem_bytes)}`,
    ...(kept > 0 ? [`${kept} still ${kept === 1 ? 'runs' : 'run'} an agent or a command and ${kept === 1 ? 'is' : 'are'} left alone`] : []),
  ]
}

/** The rows, problems first, in the order a person would act on them. */
export function doctorRows(f: Footprint): DoctorRow[] {
  const verdict = (code: string) => (f.verdicts ?? []).find((v) => v.code === code)
  const isWarn = (code: string) => verdict(code)?.level === 'warn'
  const list = f.orphans?.scanned ? (f.orphans.list ?? []) : []
  const of = (...kinds: string[]) => list.filter((o) => kinds.includes(o.kind))
  const mem = (xs: { mem_bytes: number }[]) => xs.reduce((s, x) => s + x.mem_bytes, 0)
  const rows: DoctorRow[] = []

  if (verdict('daemon_not_running')) {
    rows.push({ key: 'daemon', title: 'Caprock is not running', reason: 'Start it from the desktop app or with caprock up.', warn: true, stoppable: [], procs: [], facts: f.data_dir ? [`Data folder: ${f.data_dir}`] : undefined })
  }

  // Other daemons: from the scan when it is in (with what Stop needs), else the duplicates.
  const daemons = of('caprock_daemon')
  const dups = f.duplicates.daemons ?? []
  const copies = daemons.length ? daemons : dups
  if (copies.length) {
    const test = copies.every(isTestCopy)
    rows.push({
      key: 'copies',
      title: test ? 'Test copies of Caprock' : 'Other copies of Caprock',
      count: copies.length,
      reason: test ? 'Started by agent work, not your app.' : `Running for ${copies.length === 1 ? 'a different data folder' : 'different data folders'}, beside your app.`,
      value: fmtBytes(daemons.length ? mem(daemons) : f.memory.other_daemons_mem_bytes || mem(dups)),
      warn: isWarn('duplicate_daemon'),
      stoppable: daemons,
      procs: copies,
      facts: verdict('duplicate_daemon') ? ['Caprock never stops another copy on its own'] : undefined,
    })
  }

  const apps = f.duplicates.apps ?? []
  if (apps.length > 1) {
    rows.push({ key: 'apps', title: 'The desktop app is open twice', count: apps.length, reason: 'Quit all but one.', value: fmtBytes(mem(apps)), warn: isWarn('duplicate_app'), stoppable: [], procs: apps })
  }

  const holders = of('caprock_holder')
  const h = f.memory.hosts
  if (holders.length || h.orphans > 0) {
    const n = holders.length || h.orphans
    rows.push({
      key: 'terminals',
      title: 'Unused Caprock terminals',
      count: n,
      reason: h.reapable > 0 || holders.some((o) => o.auto) ? 'Nothing is attached to them. Caprock clears these on its own.' : 'Nothing is attached to them, but something still runs inside.',
      value: holders.length ? fmtBytes(mem(holders)) : undefined,
      warn: isWarn('orphans'),
      stoppable: holders,
      procs: holders,
      facts: terminalFacts(h),
    })
  }

  // Said, never warned: a session this Caprock still lists, run by an install it moved away from.
  const oldHolders = of('caprock_old_holder')
  if (oldHolders.length) {
    rows.push({
      key: 'old-terminals',
      title: 'Older install sessions',
      count: oldHolders.length,
      reason: 'Still running from a previous Caprock install.',
      value: fmtBytes(mem(oldHolders)),
      warn: false,
      stoppable: oldHolders,
      procs: oldHolders,
    })
  }

  const strayWarn = isWarn('stray_processes')
  const commands = of('caprock_other')
  if (commands.length) {
    rows.push({ key: 'commands', title: 'Background commands', count: commands.length, reason: 'Their window or script has closed.', value: fmtBytes(mem(commands)), warn: strayWarn, stoppable: commands, procs: commands })
  }
  const claudes = of('claude')
  if (claudes.length) {
    rows.push({ key: 'claude', title: 'Leftover Claude sessions', count: claudes.length, reason: 'Their session has ended; the process did not.', value: fmtBytes(mem(claudes)), warn: strayWarn, stoppable: claudes, procs: claudes })
  }
  const codexes = of('codex')
  if (codexes.length) {
    rows.push({ key: 'codex', title: 'Leftover Codex sessions', count: codexes.length, reason: 'Their session has ended; the process did not.', value: fmtBytes(mem(codexes)), warn: strayWarn, stoppable: codexes, procs: codexes })
  }
  const helpers = of('mcp_server', 'claude_child')
  if (helpers.length) {
    rows.push({ key: 'helpers', title: 'Leftover helpers', count: helpers.length, reason: 'Servers left running by finished agent sessions.', value: fmtBytes(mem(helpers)), warn: strayWarn && helpers.some((o) => o.kind === 'mcp_server'), stoppable: helpers, procs: helpers, facts: verdict('stray_processes') ? STRAY_FACTS : undefined })
  }
  // Before the scan lands: the strip's counts, so the row is not missing for ten seconds.
  if (!f.orphans?.scanned && f.orphans && f.orphans.count > 0) {
    const k = f.orphans.by_kind ?? {}
    const n = (k.claude ?? 0) + (k.codex ?? 0) + (k.mcp_server ?? 0) + (k.claude_child ?? 0) + (k.caprock_other ?? 0) + (k.caprock_old_holder ?? 0)
    if (n) rows.push({ key: 'helpers', title: 'Leftover processes', count: n, reason: 'Left running by finished sessions.', warn: strayWarn, stoppable: [], procs: [], facts: verdict('stray_processes') ? STRAY_FACTS : undefined })
  }

  const io = f.disk_io?.last_hour
  if (io) {
    const high = isWarn('disk_reads_high')
    const span = io.seconds >= 3540 ? 'hour' : `${Math.max(1, Math.round(io.seconds / 60))} min`
    // The daemon's own threshold, as its sentence says it: "(over 500 MB)".
    const over = threshold(verdict('disk_reads_high')?.text, 'over') ?? '500 MB'
    const top = topReaderFact(f.disk_io?.by_source)
    rows.push({
      key: 'reads',
      title: 'Disk reads',
      reason: high ? READS_REASON : 'Normal for Caprock.',
      help: high ? READS_HELP : undefined,
      value: `${fmtBytes(io.read_bytes)} / ${span}`,
      warn: high, stoppable: [], procs: [],
      facts: high ? [
        `${fmtBytes(io.read_bytes)} in ${span === 'hour' ? 'the last hour' : span} (usual: under ${over} an hour)`,
        ...(top ? [top] : []),
        'A fix that reads less is on the way',
      ] : undefined,
    })
  }
  if (verdict('disk_low')) {
    rows.push({
      key: 'disk', title: 'Disk is nearly full',
      reason: diskLowReason(f), help: diskLowHelp(f), action: { key: 'storage', label: 'Storage settings' },
      value: `${fmtBytes(Math.max(f.disk.volume_free_bytes ?? 0, 0))} free`, warn: isWarn('disk_low'), stoppable: [], procs: [],
      facts: ['The history holds every session, for spend, search and 2nd Brain', `Caprock warns under ${threshold(verdict('disk_low')!.text, 'under') ?? '5.0 GB'} free`],
    })
  }
  if (verdict('wal_large')) {
    rows.push({ key: 'wal', title: 'A database file has grown', reason: 'Caprock folds it back on its own within minutes.', value: fmtBytes(f.disk.wal_bytes), warn: isWarn('wal_large'), stoppable: [], procs: [],
      facts: [`File: caprock.db-wal (usual: under ${threshold(verdict('wal_large')!.text, 'over') ?? '256 MB'})`] })
  }
  // A warning this build does not know: the daemon's sentence as it is. A retired one is not shown.
  const known = new Set(['ok', 'daemon_not_running', 'duplicate_daemon', 'duplicate_app', 'orphans', 'stray_processes', 'disk_reads_high', 'disk_low', 'wal_large', 'other_install_holders'])
  for (const v of warnings(f)) {
    if (!known.has(v.code)) rows.push({ key: v.code, title: v.text, reason: '', warn: true, stoppable: [], procs: [] })
  }
  // Problems first; the rest keep their order.
  return [...rows.filter((r) => r.warn), ...rows.filter((r) => !r.warn)]
}

/** Everything the doctor's rows may stop: each row's stoppable processes, in row order. */
export function cleanupList(rows: DoctorRow[]): Orphan[] {
  const seen = new Set<number>()
  return rows.flatMap((r) => r.stoppable).filter((o) => !seen.has(o.pid) && seen.add(o.pid))
}

/** The one line at the top. */
export function doctorHeadline(f: Footprint): { ok: boolean; text: string } {
  if ((f.verdicts ?? []).some((v) => v.code === 'daemon_not_running')) return { ok: false, text: 'Caprock is not running' }
  if (!warnings(f).length) return { ok: true, text: 'All good' }
  return { ok: false, text: 'Needs attention' }
}

/** "3 test copies of Caprock", for the confirmation and the note after a stop. */
export function plainName(o: Orphan): string {
  switch (o.kind) {
    case 'caprock_daemon': return isTestCopy(o) ? 'Test copy of Caprock' : 'Other copy of Caprock'
    case 'caprock_holder': return 'Unused Caprock terminal'
    case 'caprock_old_holder': return 'Terminal from an older Caprock install'
    case 'codex': return 'Finished Codex session'
    case 'caprock_other': {
      const app = /([^/\\]+)\.app[/\\]/.exec(o.exe ?? '')?.[1]
      return app ? `${app} helper` : `Leftover ${o.label}`
    }
    case 'claude': return 'Finished Claude session'
    default: return `Leftover ${o.label}`
  }
}
