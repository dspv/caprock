/**
 * Caprock's own cost on the status strip — *caprock 1.0 GB disk 2.2 GB*, memory
 * then disk, and a *2 orphans* chip while any — and the doctor a click opens: one verdict line, Free up memory, a row
 * per kind of problem in plain words, and what the memory and disk are spent
 * on behind the breakdown. The
 * owner asked (2026-10-13, translated): show the memory Caprock takes and
 * what it is spent on, so a user can tell at a glance whether a slowdown is
 * Caprock or not; and disk.
 *
 * One source for every figure: GET /v1/footprint (lib/footprint.ts), pushed
 * as a `footprint` frame when it changes and asked on mount and once a minute
 * while the page is visible. Before its first answer, and from a
 * daemon without it, the strip falls back to the resource meter's memory.
 */
import { createContext, useContext, useEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { api, errText, type SessionSummary } from '@/lib/api'
import { fmtAgo } from '@/lib/format'
import { fmtCPU, fmtMem, useResources } from '@/lib/resources'
import { age, doctorHeadline, doctorRows, fmtBytes, folderName, footprintText, footprintTitle, LEFTOVER_ROWS, ORPHAN_LIST_SLOW_MS, orphanFigure, plainName, safeToStop, startedFrom, stopAdvice, useFootprint, useFootprintWithOrphans, warnings, windowUsage, type DoctorRow, type DoctorRowKey, type Footprint, type Orphan, type OrphanStopResult } from '@/lib/footprint'
import { useNow } from '@/lib/useNow'
import { useAbove } from '@/lib/placeAbove'
import { useMenuDismiss } from './Cockpit'
import { FreeUpMemory } from './FreeUpMemory'

/**
 * Below this window width the strip says memory alone, "caprock 1.1 GB", and
 * the disk figure moves to the tooltip and the panel. Measured 2026-10-13: an
 * agent tab in front with the sidebar closed needs about 1,250 px for the
 * session's figures and "caprock 1.1 GB · 2.2 GB" side by side; narrower,
 * the session's figures were the part cut off. Since 2026-11-30 the session's
 * figures sit in the same load group, and narrower windows drop more words
 * by CSS (StatusStrip.tsx; .ai/04-ui.md § Status strip).
 */
export const NARROW_STRIP_PX = 1250

function useNarrow(): boolean {
  const query = `(max-width: ${NARROW_STRIP_PX - 1}px)`
  const mq = typeof window !== 'undefined' && typeof window.matchMedia === 'function' ? window.matchMedia(query) : undefined
  const [narrow, setNarrow] = useState(() => mq?.matches ?? false)
  useEffect(() => {
    if (!mq) return
    const on = () => setNarrow(mq.matches)
    on()
    mq.addEventListener?.('change', on)
    return () => mq.removeEventListener?.('change', on)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query])
  return narrow
}

/** The palette's *Caprock doctor* opens the panel (AppShell); no chord of its own. */
export const DOCTOR_EVENT = 'caprock:doctor'
export function openCaprockDoctor() {
  window.dispatchEvent(new Event(DOCTOR_EVENT))
}

/** Settings' Storage section, scrolled into view once the screen has drawn it. */
export function openStorageSettings() {
  location.hash = '#/settings'
  let tries = 0
  const look = () => {
    // The retries outlive the click by up to two seconds; a page (or a test's
    // DOM) gone by then has nothing left to scroll.
    if (typeof document === 'undefined') return
    const el = document.getElementById('settings-storage')
    if (el) { el.scrollIntoView({ block: 'start', behavior: 'smooth' }); return }
    if (++tries < 40) window.setTimeout(look, 50)
  }
  window.setTimeout(look, 0)
}

/**
 * The strip's figure. `owner` is false on a paired device, which may read the
 * footprint but not stop orphans.
 */
export function CaprockFootprint({ owner, front, sessions }: { owner: boolean; front?: string; sessions?: SessionSummary[] }) {
  const fp = useFootprint()
  const rep = useResources()
  const narrow = useNarrow()
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLSpanElement>(null)
  // What the panel opens over: the figure or the orphans chip clicked, or
  // the whole segment when the palette's *Caprock doctor* opens it.
  const at = useRef<HTMLElement | null>(null)
  const toggle = (e: { currentTarget: HTMLElement }) => { at.current = e.currentTarget; setOpen((o) => !o) }
  useMenuDismiss(open, box, () => setOpen(false))
  const f = fp.data
  const has = Boolean(f)
  useEffect(() => {
    if (!has) return
    const show = () => { at.current = box.current; setOpen(true) }
    window.addEventListener(DOCTOR_EVENT, show)
    return () => window.removeEventListener(DOCTOR_EVENT, show)
  }, [has])
  if (!f) {
    // A daemon without /v1/footprint: memory alone, from the meter.
    if (!rep) return null
    const c = rep.caprock
    const mem = c.daemon.mem_bytes + (c.app?.mem_bytes ?? 0) + (c.webview?.mem_bytes ?? 0) + c.hosts.mem_bytes
    return (
      <span data-strip-seg className="inline-flex items-center max-[819px]:hidden">
        <span data-caprock-load className="inline-flex items-center gap-1.5 whitespace-nowrap text-fg-muted" title={`Caprock itself: ${fmtMem(mem)} memory`}>
          caprock <span className="num text-fg">{fmtMem(mem)}</span>
        </span>
      </span>
    )
  }
  const warn = warnings(f).length > 0
  const orphans = orphanFigure(f.orphans, true)
  // The figures in the ink while all is well; the whole segment in the
  // warning colour, one accent, while a verdict warns.
  const ink = warn ? '' : 'text-fg'
  return (
    // Under 820 px the memory and disk go, an orphans chip stays: the
    // segment then holds nothing without one.
    <span ref={box} data-strip-seg className={`relative inline-flex items-center gap-2.5 ${orphans ? '' : 'max-[819px]:hidden'}`}>
      <button type="button" data-caprock-load data-warn={warn || undefined} aria-expanded={open} aria-haspopup="dialog"
        onClick={toggle} title={open ? undefined : footprintTitle(f)}
        className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-[4px] outline-none focus-visible:ring-1 focus-visible:ring-accent max-[819px]:hidden ${warn ? 'text-warn' : 'text-fg-muted hover:text-fg'}`}>
        {warn && <span aria-hidden data-warn-dot className="h-[6px] w-[6px] rounded-full bg-warn" />}
        caprock <span className={`num ${ink}`}>{fmtMem(f.memory.total_mem_bytes)}</span>
        {/* The disk said as disk (owner, 2026-11-30: a bare "2.9 GB" after the
          * memory read as a second memory figure). */}
        {!narrow && (
          <>
            {' '}<span className={`ml-1 ${warn ? '' : 'text-fg-faint'}`}>disk</span>{' '}
            <span data-disk-figure className={`num ${ink}`}>{fmtBytes(f.disk.total_bytes)}</span>
          </>
        )}
      </button>
      {/* Leftover processes, a chip of their own: a thing to act on, not a
        * figure. Opens the same doctor, which lists them. */}
      {orphans && (
        <button type="button" data-orphan-figure aria-expanded={open} aria-haspopup="dialog"
          onClick={toggle}
          title={open ? undefined : `${orphanFigure(f.orphans)} — processes that look abandoned. Click to review them.`}
          className="num inline-flex h-[18px] items-center gap-1 whitespace-nowrap rounded-full border border-warn/40 bg-warn/10 px-2 text-[11px] text-warn outline-none hover:bg-warn/20 focus-visible:ring-1 focus-visible:ring-accent">
          <span aria-hidden className="h-[5px] w-[5px] rounded-full bg-warn" />
          {orphans}
        </button>
      )}
      {open && <FootprintPanel f={f} owner={owner} front={front} sessions={sessions} onCheck={fp.refresh} onClose={() => setOpen(false)} anchor={at} />}
    </span>
  )
}

const BUTTON = 'h-[32px] shrink-0 rounded-[7px] border border-[var(--app-hairline-strong)] px-3 text-[14px] text-fg hover:border-accent disabled:opacity-50'
const PRIMARY = 'min-h-[34px] shrink-0 rounded-[7px] bg-accent px-3 text-[14px] font-medium text-bg hover:brightness-110 disabled:opacity-50'
const SMALL = 'h-[32px] shrink-0 rounded-[6px] border border-[var(--app-hairline-strong)] px-3 text-[14px] text-fg hover:border-accent hover:text-fg disabled:opacity-50'

/** Where a row's Stop confirmation is open: under that row. */
type Confirming = { at: DoctorRowKey; items: Orphan[]; /** One process's own Stop: it is ticked, whatever its kind. */ one?: boolean }

/**
 * The panel above the strip: `caprock doctor` in the window, in plain words
 * (owner, 2026-10-15: "nothing is understandable"). One verdict line; when
 * anything can be freed safely, Free up memory (FreeUpMemory.tsx, the memory
 * popover's too); a row per kind of problem, its size on the title line, a
 * short line of why, and Stop on a line of its own; pids, paths and a few
 * bullets of facts under each row's Details; the memory and disk breakdown behind
 * *Show breakdown*. Nothing is stopped without the confirmation, which lists
 * every process with its own checkbox (ADR-059).
 */
export function FootprintPanel({ f: strip, owner, front, sessions, onCheck: onStripCheck, onClose, anchor, className = anchor ? 'z-40' : 'fixed bottom-[30px] right-3 z-40' }: {
  f: Footprint
  owner: boolean
  /** The session whose tab is in front: Free up memory never offers it. */
  front?: string
  /** Every session, for Free up memory's agent names. */
  sessions?: SessionSummary[]
  /** Ask the daemon again now: *Check now*, and after a stop. */
  onCheck?: () => void
  onClose?: () => void
  /** The strip's item clicked: the panel opens right above it (lib/placeAbove). */
  anchor?: RefObject<HTMLElement | null>
  className?: string
}) {
  const place = useAbove(anchor, 462)
  // While open, the panel asks for the footprint with the orphan list taken
  // now; the strip's answer (counts only) stands in until it lands. Once it
  // has, the panel shows its own answer whole — the count, the rows and the
  // list from one check — however much newer the strip's pushed figures are.
  // It used to fall back to the strip's when its own was over 30 s older, and
  // on a loaded machine, where the scan took that long, every answer was
  // thrown away: "Looking at them now…" for hours (2026-12-12).
  const full = useFootprintWithOrphans()
  const f = full.data ?? strip
  const onCheck = (fresh = false) => {
    onStripCheck?.()
    if (fresh) full.checkNow()
    else full.refresh()
  }
  // The strip's chip says the newest scan's count: when this panel's own
  // scan counts differently, the strip asks again (the daemon keeps the
  // newest scan's counts), so the two never disagree for long.
  const listed = full.data?.orphans?.scanned ? full.data.orphans.count : undefined
  const stripCount = strip.orphans?.count ?? 0
  useEffect(() => {
    if (listed !== undefined && listed !== stripCount) onStripCheck?.()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [listed, full.data?.at])
  const opened = useRef(Date.now())
  const openedWith = useRef(stripCount)
  const now = useNow(5_000)
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState<string>()
  const [confirm, setConfirm] = useState<Confirming>()
  // What outlived SIGTERM: offered a Force stop, the second click (ADR-059, amended 2026-10-18).
  const [stubborn, setStubborn] = useState<Orphan[]>([])
  const [breakdown, setBreakdown] = useState(false)
  // *Check now*: "Checking…" until an answer newer than the one shown lands.
  const [checking, setChecking] = useState<number>()
  useEffect(() => {
    if (checking === undefined) return
    if (f.at > checking) { setChecking(undefined); return }
    const t = window.setTimeout(() => setChecking(undefined), 5_000)
    return () => window.clearTimeout(t)
  }, [checking, f.at])
  const check = () => {
    setChecking(f.at)
    onCheck(true)
  }
  const sinceCheck = now - f.at
  const checked = checking !== undefined ? 'Checking…' : sinceCheck < 10_000 ? 'Checked just now' : `Checked ${fmtAgo(f.at, now)}`
  const rows = doctorRows(f)
  const head = doctorHeadline(f)
  const stop = async (items: Orphan[], force = false) => {
    if (!items.length) { setConfirm(undefined); return }
    setBusy(true)
    setNote(undefined)
    try {
      const r: OrphanStopResult = await api.stopOrphans(items.map((x) => ({ pid: x.pid, started_at: x.started_at })), force)
      const ok = r.stopped ?? []
      const still = r.running ?? []
      const bad = r.failed ?? []
      const freed = ok.reduce((s, x) => s + x.mem_bytes, 0)
      setStubborn(force ? [] : still)
      setNote([
        ok.length ? `Stopped ${ok.length}${freed ? `, about ${fmtBytes(freed)} freed` : ''}.` : '',
        force && still.length ? `${still.length} still running after a force stop.` : '',
        bad.length ? `${bad.length} could not be stopped${bad.length === 1 ? `: ${bad[0]!.error}` : ''}.` : '',
      ].filter(Boolean).join(' '))
      onCheck()
    } catch (e) {
      setNote(errText(e))
    } finally {
      setBusy(false)
      setConfirm(undefined)
    }
  }
  const copy = () => {
    void navigator.clipboard?.writeText(footprintText(f)).then(() => setNote('Report copied.'), () => setNote('Could not reach the clipboard.'))
  }
  const confirmBox = (at: Confirming['at']) => confirm?.at === at && (
    <StopConfirm key={confirm.items.map((x) => x.pid).join(',')} items={confirm.items} one={confirm.one} at={f.at} busy={busy} onStop={(xs) => void stop(xs)} onCancel={() => setConfirm(undefined)} />
  )
  // Until the panel's own list lands: looking, then slow, or why it failed.
  // Never a "Looking…" that cannot end: the request gives up after a minute
  // (ORPHAN_LIST_TIMEOUT_MS) and the next poll asks again.
  const waiting = !f.orphans?.scanned && (f.orphans?.count ?? 0) > 0
  const listState = !waiting ? undefined : full.error ? 'failed' : now - opened.current >= ORPHAN_LIST_SLOW_MS ? 'slow' : 'looking'
  // Scanned and nothing found: said plainly, so an empty panel is an answer.
  const nothingLeft = Boolean(f.orphans?.scanned) && f.orphans!.count === 0 && (stripCount > 0 || openedWith.current > 0)
  const leftovers = rows.filter((r) => LEFTOVER_ROWS.has(r.key)).flatMap((r) => r.stoppable)
  return (
    <ClosePanel.Provider value={onClose}>
      <div role="dialog" aria-label="Caprock on this computer" data-footprint-panel style={place}
        className={`app-fade-in flex flex-col whitespace-normal max-h-[calc(100vh-48px)] w-[462px] max-w-[calc(100vw-24px)] gap-4 overflow-y-auto rounded-[12px] border border-[var(--app-hairline-strong)] bg-panel p-4 text-[15px] leading-[1.45] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)] ${className}`}>
        <div className="flex flex-col gap-0.5">
          <div className="flex items-baseline justify-between gap-2">
            <span className="text-[16px] font-semibold">Caprock resources</span>
            {onClose && (
              <button type="button" aria-label="Close" onClick={onClose} className="flex h-7 w-7 items-center justify-center rounded text-[20px] text-fg-muted hover:bg-panel-2 hover:text-fg">×</button>
            )}
          </div>
          <div className="flex items-baseline justify-between gap-2 text-[13px] text-fg-muted">
            <span data-checked title="caprock doctor, in the window">{checked}</span>
            <button type="button" data-check-now onClick={check} disabled={checking !== undefined} className="text-fg-muted hover:text-accent disabled:opacity-50">Check now</button>
          </div>
        </div>

        <div className="flex flex-col gap-2">
          <p data-verdict-summary data-ok={head.ok || undefined} className={`flex items-center gap-2 text-[19px] font-semibold leading-[25px] ${head.ok ? 'text-ok' : 'text-fg'}`}>
            {head.ok ? <span aria-hidden>✓</span> : <span aria-hidden className="h-[7px] w-[7px] shrink-0 rounded-full bg-warn" />}
            {head.text}
          </p>
          <p data-resource-totals className="flex flex-wrap gap-x-4 gap-y-1 text-[14px] text-fg-muted">
            <span>Memory <span className="num font-medium text-fg">{fmtMem(f.memory.total_mem_bytes)}</span></span>
            <span>On disk <span className="num font-medium text-fg">{fmtBytes(f.disk.total_bytes)}</span></span>
          </p>
          {/* Said, never warned: keeping every session is the product (owner, 2026-11-22). */}
          <p data-history-size className="text-[14px] text-fg-muted" title="Every session's prompts, replies, tool calls and images, kept for spend, search and 2nd Brain">
            History · <span className="num">{fmtBytes(f.disk.database_bytes)}</span>
          </p>
          {/* Free up memory: leftovers and idle agents, the same component the memory popover shows. */}
          {owner && <FreeUpMemory footprint={f} front={front} sessions={sessions} onDone={() => onCheck()} />}
          {listState === 'looking' && <p data-orphan-state="looking" className="text-[14px] text-fg-muted">Looking for what can be stopped…</p>}
          {listState === 'slow' && (
            <p data-orphan-state="slow" className="text-[14px] text-fg-muted">
              Still looking: this computer is busy, so the check is slow. <code className="font-mono text-[13px]">caprock doctor</code> in a terminal lists them too.
            </p>
          )}
          {listState === 'failed' && (
            <p data-orphan-state="failed" className="text-[14px] text-fg-muted">
              Could not list them: {errText(full.error)}.{' '}
              <button type="button" data-orphan-retry onClick={check} disabled={checking !== undefined} className="text-accent hover:underline disabled:opacity-50">Try again</button>
              {' '}or run <code className="font-mono text-[13px]">caprock doctor</code> in a terminal.
            </p>
          )}
          {nothingLeft && <p data-orphan-state="none" className="text-[14px] text-fg-muted">Nothing left running to stop: the processes counted earlier have exited.</p>}
          {!owner && leftovers.length > 0 && <p data-orphan-state="remote" className="text-[14px] text-fg-muted">They can be stopped only on the computer itself.</p>}
          {orphanFigure(f.orphans) && (
            <p data-orphan-summary className="text-[14px] text-fg-muted" title="Processes that look abandoned: Caprock's own, claude and codex sessions that ended, MCP servers whose agent is gone">
              {f.orphans!.count} {f.orphans!.count === 1 ? 'process' : 'processes'} to review{f.orphans!.mem_bytes ? ` · ${fmtBytes(f.orphans!.mem_bytes)}` : ''}
            </p>
          )}
        </div>

        {owner && stubborn.length > 0 && (
          <ForceStop items={stubborn} busy={busy} onForce={(xs) => void stop(xs, true)} onDismiss={() => setStubborn([])} />
        )}

        {rows.length > 0 && (
          <ul data-doctor-rows className="flex flex-col divide-y divide-[var(--app-hairline)] border-y border-[var(--app-hairline)]">
            {rows.map((r) => (
              <DoctorRowView key={r.key} r={r} at={f.at} canStop={owner && r.stoppable.length > 0} busy={busy}
                onStop={() => { setNote(undefined); setConfirm({ at: r.key, items: r.stoppable }) }}
                items={LEFTOVER_ROWS.has(r.key) ? r.stoppable : undefined} sessions={sessions}
                onStopOne={owner ? (o) => { setNote(undefined); setConfirm({ at: r.key, items: [o], one: true }) } : undefined}>
                {confirmBox(r.key)}
              </DoctorRowView>
            ))}
          </ul>
        )}

        {note && <p role="status" data-doctor-note className="text-[14px] text-fg-muted">{note}</p>}

        {breakdown && <Breakdown f={f} now={now} />}

        <div className="flex flex-wrap items-center justify-between gap-2">
          <button type="button" data-breakdown aria-expanded={breakdown} onClick={() => setBreakdown((b) => !b)}
            className="flex items-center gap-1 text-[14px] text-fg-muted hover:text-accent">
            <span aria-hidden className={`inline-block text-[10px] transition-transform ${breakdown ? 'rotate-90' : ''}`}>›</span>
            {breakdown ? 'Hide breakdown' : 'Resource breakdown'}
          </button>
          <button type="button" data-copy-report className={BUTTON} onClick={copy} title="The same report `caprock doctor` prints, as text">Copy report</button>
        </div>
      </div>
    </ClosePanel.Provider>
  )
}

/** One row: title with its value on the right, the reason, then Stop; technical details stay folded. */
function DoctorRowView({ r, at, canStop: canStopRow, busy, onStop, items, sessions, onStopOne, children }: {
  r: DoctorRow
  at: number
  canStop: boolean
  busy: boolean
  onStop: () => void
  /** Leftover processes, listed one by one with their own Stop. */
  items?: Orphan[]
  sessions?: SessionSummary[]
  onStopOne?: (o: Orphan) => void
  children?: ReactNode
}) {
  const listed = items && items.length > 0 ? items : undefined
  // A listed row's one process has its own Stop; Stop all is for two or more.
  const canStop = canStopRow && (!listed || listed.length > 1)
  const facts = r.facts ?? []
  const hasDetails = r.procs.length > 0 || facts.length > 0
  const close = useContext(ClosePanel)
  const act = r.action && (() => {
    close?.()
    if (r.action!.key === 'storage') openStorageSettings()
  })
  return (
    <li data-doctor-row={r.key} data-warn={r.warn || undefined} className="flex flex-col gap-2 py-3">
      <div className="flex items-start gap-2">
        <span aria-hidden className={`mt-[8px] h-[7px] w-[7px] shrink-0 rounded-full ${r.warn ? 'bg-warn' : 'bg-[var(--app-hairline-strong)]'}`} />
        <div className="min-w-0 flex-1">
          {/* The figure on the title line, right-aligned (owner's variant A, 2026-11-29). */}
          <div className="flex items-baseline justify-between gap-3">
            <p className="min-w-0 text-[15px] font-medium leading-[21px] text-fg">
              {r.title}{r.count !== undefined && <span className="num font-normal text-fg-muted"> ({r.count})</span>}
            </p>
            {r.value && <span data-row-value className={`num shrink-0 whitespace-nowrap text-[15px] font-medium leading-[21px] ${(r.key === 'reads' || r.key === 'disk') && r.warn ? 'text-warn' : 'text-fg'}`}>{r.value}</span>}
          </div>
          {r.reason && <p data-row-reason className="mt-1 text-[14px] leading-[20px] text-fg-muted">{r.reason}</p>}
          {r.help && <p data-row-help className="mt-1 text-[14px] leading-[20px] text-fg">{r.help}</p>}
        </div>
      </div>
      {listed && (
        <ul data-leftover-list className="flex flex-col gap-2 pl-[15px]">
          {listed.map((o) => <LeftoverItem key={o.pid} o={o} at={at} sessions={sessions} busy={busy} onStop={onStopOne && (() => onStopOne(o))} />)}
        </ul>
      )}
      {(canStop || act) && (
        <div className="flex flex-wrap items-center justify-end gap-2 pl-[15px]">
          {act && <button type="button" data-row-action={r.action!.key} onClick={act} className={SMALL}>{r.action!.label}</button>}
          {canStop && <button type="button" data-row-stop disabled={busy} onClick={onStop} aria-label={`Stop: ${r.title}`} className={SMALL}>{listed ? `Stop all ${listed.length}…` : 'Stop…'}</button>}
        </div>
      )}
      {hasDetails && (
        <details data-row-details className="group pl-[14px]">
          <summary className="inline-flex cursor-pointer list-none items-center gap-1 text-[13px] text-fg-muted hover:text-fg [&::-webkit-details-marker]:hidden">
            <span aria-hidden className="inline-block text-[9px] transition-transform group-open:rotate-90">›</span>Details
          </summary>
          {facts.length > 0 && (
            <ul data-row-facts className="mt-1 flex list-disc flex-col gap-0.5 pl-[18px] text-[13px] leading-[19px] text-fg-muted marker:text-fg-faint">
              {facts.map((x) => <li key={x}>{x}</li>)}
            </ul>
          )}
          {r.procs.length > 0 && <div className="mt-1 flex flex-col gap-1.5 rounded-[6px] bg-[var(--app-hairline)] px-2 py-1.5 font-mono text-[12px] leading-[18px] text-fg-muted">
            {r.procs.map((p) => {
              const from = startedFrom(p.data_dir, p.exe)
              return (
                <div key={p.pid} data-orphan={p.pid} className="flex flex-col">
                  <span className="text-fg">{p.label ? `${p.label} · ` : ''}pid {p.pid} · {fmtMem(p.mem_bytes)}{p.cpu_pct !== undefined && p.cpu_pct !== null ? ` · ${fmtCPU(p.cpu_pct)} CPU` : ''}{p.started_at ? ` · ${age(at - p.started_at)}` : ''}</span>
                  {from && <span>started by: {from}</span>}
                  {p.cmd && <span data-orphan-cmd className="break-all" title={p.cmd}>$ {p.cmd}</span>}
                  {p.exe && <span className="break-all">{p.exe}</span>}
                  {p.data_dir && <span className="break-all">data {p.data_dir}{p.data_dir_gone ? ' (gone)' : ''}</span>}
                  {p.why && <span className="font-sans text-[13px]">{p.why}</span>}
                </div>
              )
            })}
          </div>}
        </details>
      )}
      {children}
    </li>
  )
}

/**
 * One leftover process, said in full without opening Details: what it is,
 * how old and how big, its command, the folder and session it came from when
 * known, why stopping it is safe or worth a look, and its own Stop — which
 * opens the same in-page confirmation as every stop (ADR-059).
 */
function LeftoverItem({ o, at, sessions, busy, onStop }: { o: Orphan; at: number; sessions?: SessionSummary[]; busy: boolean; onStop?: () => void }) {
  const s = o.session_id ? sessions?.find((x) => x.session_id === o.session_id) : undefined
  const session = s ? (s.name || s.title || s.description || s.project) : undefined
  const folder = folderName(o.cwd)
  const name = plainName(o)
  return (
    <li data-leftover={o.pid} className="flex flex-col gap-0.5 rounded-[6px] border border-[var(--app-hairline)] px-2.5 py-2">
      <div className="flex items-baseline justify-between gap-2">
        <span className="min-w-0 text-[14px] text-fg">{name}</span>
        <span className="num shrink-0 whitespace-nowrap text-[13px] text-fg-muted">
          {o.started_at ? `${age(at - o.started_at)} old · ` : ''}{fmtMem(o.mem_bytes)}
        </span>
      </div>
      {o.cmd && <span data-leftover-cmd className="truncate font-mono text-[12px] text-fg-muted" title={o.cmd}>$ {o.cmd}</span>}
      {(folder || o.session_id) && (
        <span data-leftover-from className="text-[13px] text-fg-muted">
          {folder && <>in <span className="text-fg" title={o.cwd}>{folder}</span></>}
          {folder && o.session_id && ' · '}
          {o.session_id && <>session <span className="text-fg" title={o.session_id}>{session ?? o.session_id.slice(0, 8)}</span></>}
        </span>
      )}
      <span data-leftover-advice className="text-[13px] leading-[18px] text-fg-muted">{stopAdvice(o)}</span>
      {onStop && (
        <div className="mt-1 flex justify-end">
          <button type="button" data-leftover-stop={o.pid} disabled={busy} onClick={onStop} aria-label={`Stop ${name}, pid ${o.pid}`} className={SMALL}>Stop…</button>
        </div>
      )}
    </li>
  )
}

/**
 * The one confirmation every stop goes through (ADR-059): each process on
 * its own line with its own checkbox, the safe ones ticked, so the person
 * sees and can untick each before the one click that stops them.
 */
function StopConfirm({ items, one, at, busy, onStop, onCancel }: { items: Orphan[]; one?: boolean; at: number; busy: boolean; onStop: (xs: Orphan[]) => void; onCancel: () => void }) {
  const [picked, setPicked] = useState<Set<number>>(() => new Set(items.filter((x) => one || safeToStop(x)).map((x) => x.pid)))
  const chosen = items.filter((x) => picked.has(x.pid))
  const freed = chosen.reduce((s, x) => s + x.mem_bytes, 0)
  const toggle = (pid: number) => setPicked((s) => {
    const n = new Set(s)
    if (n.has(pid)) n.delete(pid)
    else n.add(pid)
    return n
  })
  return (
    <div role="alertdialog" aria-label="Stop these processes" data-stop-confirm
      onKeyDown={(e) => { if (e.code === 'Escape') { e.stopPropagation(); onCancel() } }}
      className="mt-1 flex flex-col gap-2 rounded-[8px] border border-[var(--app-hairline-strong)] bg-[var(--app-hairline)] px-2.5 py-2">
      <p className="text-[14px] text-fg">Stop these? <span className="text-fg-muted">Untick any you want to keep. Anything unsaved in them is lost.</span></p>
      <ul className="flex flex-col gap-1">
        {items.map((x) => {
          const from = startedFrom(x.data_dir, x.exe)
          const careful = !safeToStop(x)
          return (
            <li key={x.pid}>
              <label className="flex cursor-pointer items-start gap-2 text-[14px]">
                <input type="checkbox" data-stop-pick={x.pid} checked={picked.has(x.pid)} onChange={() => toggle(x.pid)} disabled={busy} className="mt-[2px] h-3.5 w-3.5 shrink-0 accent-accent" />
                <span className="min-w-0 flex-1">
                  <span className="text-fg">{plainName(x)}</span>
                  <span className="text-fg-faint"> · {from ?? `running ${age(at - x.started_at)}`}</span>
                  {careful && <span className="block text-[13px] text-fg-muted">{carefulWhy(x)}</span>}
                </span>
                <span className="num shrink-0 text-fg-muted">{fmtMem(x.mem_bytes)}</span>
              </label>
            </li>
          )
        })}
      </ul>
      <div className="flex items-center gap-2">
        <button type="button" data-stop-confirm-yes autoFocus className={PRIMARY} disabled={busy || chosen.length === 0} onClick={() => onStop(chosen)}>
          {busy ? 'Stopping…' : chosen.length ? `Stop ${chosen.length}${freed ? ` · frees ~${fmtBytes(freed)}` : ''}` : 'Stop'}
        </button>
        <button type="button" data-stop-confirm-no className={BUTTON} disabled={busy} onClick={onCancel}>Cancel</button>
      </div>
    </div>
  )
}

/**
 * What outlived SIGTERM. Nothing more was sent; **Force stop** is the second
 * click, which sends SIGKILL to each one named here (ADR-059, amended
 * 2026-10-18).
 */
function ForceStop({ items, busy, onForce, onDismiss }: { items: Orphan[]; busy: boolean; onForce: (xs: Orphan[]) => void; onDismiss: () => void }) {
  return (
    <div role="alertdialog" aria-label="Still running" data-force-stop-box
      className="flex flex-col gap-2 rounded-[8px] border border-[var(--app-hairline-strong)] bg-[var(--app-hairline)] px-2.5 py-2">
      <p className="text-[14px] text-fg">Still running after a polite stop. <span className="text-fg-muted">Force stop ends {items.length === 1 ? 'it' : 'them'} at once; nothing in {items.length === 1 ? 'it' : 'them'} gets to save.</span></p>
      <ul className="flex flex-col gap-0.5 text-[14px]">
        {items.map((x) => (
          <li key={x.pid} data-still-running={x.pid} className="flex items-baseline gap-2">
            <span className="min-w-0 flex-1 text-fg">{plainName(x)} <span className="text-fg-faint">· pid {x.pid}</span></span>
            <span className="num shrink-0 text-fg-muted">{fmtMem(x.mem_bytes)}</span>
          </li>
        ))}
      </ul>
      <div className="flex items-center gap-2">
        <button type="button" data-force-stop className={PRIMARY} disabled={busy} onClick={() => onForce(items)}>
          {busy ? 'Stopping…' : `Force stop ${items.length}`}
        </button>
        <button type="button" className={BUTTON} disabled={busy} onClick={onDismiss}>Leave running</button>
      </div>
    </div>
  )
}

/** Why a listed process is not ticked for you. */
function carefulWhy(o: Orphan): string {
  if (o.hold) return `Kept: ${o.hold}.`
  switch (o.kind) {
    case 'caprock_daemon': return 'Not a test folder: it may be a Caprock you use.'
    case 'caprock_holder': return 'Something still runs in it; stopping closes that terminal.'
    case 'caprock_old_holder': return 'A session still runs in it; stopping ends that session.'
    case 'caprock_other': return 'Part of an app; it may still be in use.'
    default: return 'Check it before stopping.'
  }
}

// --- the pieces ------------------------------------------------------------
type Line = { key: string; label: ReactNode; value: string; aside?: string; tone?: 'warn' }

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

function memoryLines(f: Footprint): Line[] {
  const m = f.memory
  const lines: Line[] = []
  if (m.daemon) lines.push({ key: 'daemon', label: 'daemon', value: fmtMem(m.daemon.mem_bytes), aside: fmtCPU(m.daemon.cpu_pct)})
  const w = windowUsage(f)
  if (w) {
    const what = m.webview ? `${m.app ? 'app + ' : ''}${plural(m.webview.count, 'web view')}` : 'app'
    lines.push({ key: 'window', label: <>window <Faint>· {what}</Faint></>, value: fmtMem(w.mem_bytes), aside: fmtCPU(w.cpu_pct)})
  }
  const h = m.hosts
  lines.push({ key: 'hosts', label: <>terminal holders <Faint>· {h.count}</Faint></>, value: fmtMem(h.mem_bytes), aside: fmtCPU(h.cpu_pct)})
  if (h.orphans > 0) lines.push({ key: 'orphans', label: <span className="pl-3">of them orphaned</span>, value: String(h.orphans), tone: 'warn' })
  const others = f.duplicates.daemons ?? []
  if (others.length) lines.push({ key: 'others', label: <>other daemons <Faint>· {others.length}</Faint></>, value: fmtMem(m.other_daemons_mem_bytes), tone: 'warn' })
  return lines
}

function diskLines(f: Footprint): Line[] {
  const d = f.disk
  // The WAL is worth naming only when it has grown; the daemon folds it back at 256 MB.
  const rows: [string, ReactNode, number][] = [
    ['db', <>history database {d.wal_bytes >= 64 * 2 ** 20 && <Faint>· WAL {fmtBytes(d.wal_bytes)}</Faint>}</>, d.database_bytes],
    ['pastes', 'pastes', d.pastes_bytes],
    ['logs', 'logs', d.logs_bytes],
    ['bin', 'programs', d.binaries_bytes],
    ['other', 'other', d.other_bytes],
  ]
  return rows.map(([key, label, b]) => ({ key, label, value: fmtBytes(b)}))
}

/** Read and written in the last hour; the last minute beside each, small. */
function ioLines(f: Footprint): Line[] | undefined {
  const io = f.disk_io
  const hr = io?.last_hour
  if (!io || !hr) return undefined
  const reads = warnings(f).some((v) => v.code === 'disk_reads_high')
  const min = io.last_minute
  return [
    { key: 'read', label: 'read', value: fmtBytes(hr.read_bytes), aside: min ? fmtBytes(min.read_bytes) : '', tone: reads ? 'warn' : undefined },
    { key: 'write', label: 'written', value: fmtBytes(hr.write_bytes), aside: min ? fmtBytes(min.write_bytes) : ''},
  ]
}

/** The window the hour figures cover while the daemon is younger than an hour. */
function ioSpan(f: Footprint): string {
  const s = f.disk_io?.last_hour?.seconds ?? 3600
  return s >= 3540 ? 'hour' : `${Math.max(1, Math.round(s / 60))} min`
}

function Faint({ children }: { children: ReactNode }) {
  return <span className="text-fg-faint">{children}</span>
}

function Header({ title, right }: { title: string; right?: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-2 border-b border-[var(--app-hairline)] pb-0.5">
      <span className="text-[10.5px] font-semibold uppercase tracking-[0.06em] text-fg-faint">{title}</span>
      {right}
    </div>
  )
}

function Row({ l }: { l: Line }) {
  return (
    <li data-row={l.key} className="flex h-[19px] items-baseline gap-2 leading-[19px]">
      <span className={`min-w-0 flex-1 truncate ${l.tone === 'warn' ? 'text-warn' : 'text-fg-muted'}`}>{l.label}</span>
      <span className="num w-[7ch] shrink-0 text-right text-[11px] text-fg-faint">{l.aside ?? ''}</span>
      <span className={`num w-[7ch] shrink-0 text-right ${l.tone === 'warn' ? 'text-warn' : 'text-fg'}`}>{l.value}</span>
    </li>
  )
}

/**
 * An executable as a person names the install: the app bundle
 * ("Caprock 0.104.app") when it is in one, else the path. The whole path is
 * in the tooltip and in the copied report.
 */
export function shortExe(p: string): string {
  const m = /([^/\\]+\.app)[/\\]/.exec(p)
  return m ? m[1]! : p
}

const ClosePanel = createContext<(() => void) | undefined>(undefined)

/** To Settings' Storage section: what fills the database, and the retention that trims it. */
function StorageLink() {
  const close = useContext(ClosePanel)
  return (
    <button type="button" data-storage-link onClick={() => { close?.(); openStorageSettings() }} className="text-[11px] font-normal normal-case tracking-normal text-fg-muted hover:text-accent">
      Storage settings →
    </button>
  )
}

function Actions({ f, now, limit = 2 }: { f: Footprint; now: number; limit?: number }) {
  const acts = (f.actions ?? []).slice(-limit).reverse()
  if (!acts.length) return null
  return (
    <ul data-actions className="flex flex-col gap-0.5">
      {acts.map((a) => (
        <li key={`${a.at}-${a.what}`} className="flex gap-2 text-[11.5px]">
          <span className="num w-[7ch] shrink-0 whitespace-nowrap text-fg-faint">{fmtAgo(a.at, now)}</span>
          <span className="min-w-0 text-fg-muted">{a.what}</span>
        </li>
      ))}
    </ul>
  )
}


// --- the breakdown: sections stacked under headers (owner's pick, 2026-10-13) ---

function Breakdown({ f, now }: { f: Footprint; now: number }) {
  const io = ioLines(f)
  return (
    <div data-breakdown-body className="flex flex-col gap-2.5">
      <section data-memory className="flex flex-col gap-1">
        <Header title="Memory" right={<span className="flex items-baseline gap-2"><span className="num text-[11px] text-fg-faint">{fmtCPU(f.memory.total_cpu_pct)} CPU</span><span className="num font-semibold">{fmtMem(f.memory.total_mem_bytes)}</span></span>} />
        <ul className="flex flex-col">{memoryLines(f).map((l) => <Row key={l.key} l={l} />)}</ul>
      </section>
      <section data-disk className="flex flex-col gap-1">
        <Header title="Disk" right={<span className="flex items-baseline gap-2"><StorageLink /><span className="num font-semibold">{fmtBytes(f.disk.total_bytes)}</span></span>} />
        <ul className="flex flex-col">{diskLines(f).map((l) => <Row key={l.key} l={l} />)}</ul>
      </section>
      {io && (
        <section data-disk-io className="flex flex-col gap-1">
          <Header title="Disk activity" right={<span className="flex gap-2 whitespace-nowrap text-[10.5px] text-fg-faint"><span className="w-[7ch] text-right">minute</span><span className="w-[7ch] text-right">{ioSpan(f)}</span></span>} />
          <ul className="flex flex-col">{io.map((l) => <Row key={l.key} l={l} />)}</ul>
        </section>
      )}
      {(f.actions ?? []).length > 0 && (
        <section className="flex flex-col gap-1">
          <Header title="Done on its own" />
          <Actions f={f} now={now} />
        </section>
      )}
    </div>
  )
}
