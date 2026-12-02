/**
 * The inspector's Plan limits section (owner, 2026-12-01; lib/planRows.ts):
 * one thin row per subscription used in the last seven days — the session
 * in front's first, with a dot and a muted *now*, the rest muted in a fixed
 * order. Each row is ONE line (owner, 2026-12-01, translated: "shorten this
 * a little in height without losing information"): its name, a 5-hour bar
 * and a weekly bar of what is LEFT, the percent left of the tighter window
 * and, when the section has room, that window's reset muted after it
 * (*62% · 13:40*). Narrower, the reset gives way first; the percent never
 * does. The tooltip says all of it in words, and hover or focus shows the
 * resets and "7 days: N sessions" under the row. The heading's › opens the
 * full Plan limits on Cost.
 *
 * Another Claude Code sign-in's row, hovered or focused, puts *Continue
 * here →* where its percent was (owner, 2026-12-01, variant 2: pick where
 * you see what is left): a move of this same conversation there, with its
 * whole history (ADR-090's continue-on), asked first in one line under the
 * row (components/AccountSwitch MoveConfirm). While the session is in a
 * turn it reads *after this turn* and does nothing. A Codex row offers
 * nothing (lib/accountSwitch.ts).
 */
import { useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { AFTER_TURN } from '@/lib/accountSwitch'
import { resetClock } from '@/lib/limitclock'
import { askLanding } from '@/lib/screenPlace'
import { rowEnd, rowTitle, windowWords, type LeftTone, type PlanRow, type RowWindow } from '@/lib/planRows'
import { subColorOf, type SubColor, type SubColors } from '@/lib/subcolor'
import { SubDot } from './SubColor'

const INK: Record<LeftTone, string> = { calm: 'text-fg', warn: 'text-warn', danger: 'text-danger' }
const FILL: Record<LeftTone, string> = { calm: 'accent', warn: 'warn', danger: 'danger' }

function winName(w: RowWindow['window']): string {
  return w === 'five_hour' ? '5-hour' : 'weekly'
}

/** What hovering a row shows: the resets, then the week's sessions. */
export function rowHint(r: PlanRow, now: number): string {
  const parts: string[] = []
  for (const w of [r.five, r.week]) {
    if (!w) continue
    const at = w.resetsAt ? resetClock(w.resetsAt * 1000, now) : ''
    if (!at) continue
    parts.push(w.reopened ? `${winName(w.window)} reopened ${at}` : `${winName(w.window)} resets ${at}`)
  }
  if (r.sessions7d !== undefined) parts.push(`7 days: ${r.sessions7d} ${r.sessions7d === 1 ? 'session' : 'sessions'}`)
  return parts.join(' · ')
}

function Bar({ label, w }: { label: string; w: RowWindow | undefined }) {
  return (
    <>
      <span className="shrink-0 whitespace-nowrap text-fg-faint">{label}</span>
      {w?.reopened
        ? <span aria-hidden data-bar-reopened className="block h-[4px] min-w-0 rounded-full border border-dashed border-fg-faint/70" />
        : (
          <span aria-hidden className="cockpit-track block h-[4px] min-w-0 overflow-hidden rounded-full">
            {w && w.left !== undefined && (
              <span className="cockpit-fill block h-full rounded-full" data-tone={FILL[w.tone ?? 'calm']} style={{ width: `${Math.max(2, w.left)}%` }} />
            )}
          </span>
        )}
    </>
  )
}

/** The section's width in px, as laid out; 0 until measured (and in tests, where nothing lays out). */
function useWidth<T extends HTMLElement>(): [RefObject<T | null>, number] {
  const ref = useRef<T>(null)
  const [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const read = () => setWidth(el.clientWidth)
    read()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(read)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return [ref, width]
}

function Row({ r, now, width, onContinue, busy, confirm, sub }: { r: PlanRow; now: number; width: number; onContinue?: () => void; busy?: boolean; confirm?: ReactNode; sub?: SubColor }) {
  const hint = rowHint(r, now)
  const said = [
    `${r.name}${r.current ? ', this session is on it now' : ''}`,
    windowWords('5-hour', r.five, now),
    windowWords('weekly', r.week, now),
    r.sessions7d !== undefined ? `7 days: ${r.sessions7d} ${r.sessions7d === 1 ? 'session' : 'sessions'}` : '',
  ].filter(Boolean).join('. ')
  const e = rowEnd(r, now, width)
  // Each piece is whole or absent: nothing in the end wraps or is cut.
  const right = (
    <span className="flex shrink-0 items-baseline gap-1 whitespace-nowrap">
      {r.tight
        ? <span className={`num text-[12px] font-semibold ${INK[r.tight.tone ?? 'calm']}`} data-plan-left>{e.figure}</span>
        : <span className={`num ${r.reopenedWin ? 'text-[11px]' : 'text-[12px]'} text-fg-faint`} data-plan-left>{e.figure}</span>}
      {e.reset && <span className="num text-[11px] text-fg-faint" data-plan-reset><span aria-hidden>· </span>{e.reset}</span>}
    </span>
  )
  // The percent gives way to the action while the row is hovered or has the
  // focus — the row itself or the action, so Tab reaches it.
  const end = onContinue ? (
    <span className="flex shrink-0 justify-end">
      <span className="flex group-hover:hidden group-focus-within:hidden">{right}</span>
      <button
        type="button"
        data-plan-continue
        onClick={busy ? undefined : onContinue}
        aria-disabled={busy || undefined}
        aria-label={busy ? `Continue on ${r.name}, ${AFTER_TURN}` : `Continue on ${r.name}`}
        title={busy ? `Moves ${AFTER_TURN}` : `Move this conversation to ${r.name}, with its full history`}
        className="hidden whitespace-nowrap rounded-[5px] px-1 text-[11px] leading-[16px] text-accent outline-none hover:underline focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] group-hover:inline-flex group-focus-within:inline-flex aria-disabled:cursor-default aria-disabled:text-fg-faint aria-disabled:no-underline"
      >
        {busy ? AFTER_TURN : 'Continue here →'}
      </button>
    </span>
  ) : right
  return (
    <li
      tabIndex={0}
      aria-label={said}
      title={rowTitle(r, now) || undefined}
      data-plan-row={r.key}
      data-current={r.current ? 'true' : undefined}
      className="group grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-y-1 rounded-[6px] px-1.5 py-1 outline-none hover:bg-panel-2 focus-visible:bg-panel-2 focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] focus-within:bg-panel-2"
    >
      <span data-plan-line className="col-span-2 flex min-w-0 items-center gap-2">
        <span className="flex min-w-0 shrink items-baseline gap-1 text-[12px]">
          {sub ? <SubDot sub={sub} className="self-center" />
            : r.current && <span aria-hidden className="shrink-0 text-[9px] leading-none text-accent">●</span>}
          <span className={`truncate ${r.current ? 'font-medium text-fg' : 'text-fg-muted'}`}>{r.name}</span>
          {r.current && <span data-plan-now className="shrink-0 whitespace-nowrap text-[10.5px] text-fg-faint">now</span>}
        </span>
        <span aria-hidden data-plan-bars className="grid min-w-[64px] flex-1 grid-cols-[auto_minmax(8px,1fr)_auto_minmax(8px,1fr)] items-center gap-x-1.5 text-[10px] leading-none">
          <Bar label="5h" w={r.five} />
          <Bar label="week" w={r.week} />
        </span>
        {end}
      </span>
      {hint && (
        <span aria-hidden data-plan-hint className="col-span-2 hidden min-w-0 break-words text-[11px] leading-snug text-fg-muted group-hover:block group-focus-visible:block group-focus-within:block">{hint}</span>
      )}
      {confirm}
    </li>
  )
}

export function PlanLimitRows({ rows, now, offers, onContinue, busy, confirmKey, confirm, colors }: {
  rows: readonly PlanRow[]
  now: number
  /** The subscription colours (lib/subcolor.ts): each row's dot before its name, the sidebar's stripe colour. */
  colors?: SubColors
  /** Whether a row offers *Continue here →* (lib/accountSwitch.ts offersContinue); none without. */
  offers?: (r: PlanRow) => boolean
  onContinue?: (r: PlanRow) => void
  /** The session is in a turn: Continue here reads *after this turn* and waits. */
  busy?: boolean
  /** The row whose move is being asked, and the question to draw under it. */
  confirmKey?: string
  confirm?: ReactNode
}) {
  const [ref, width] = useWidth<HTMLElement>()
  return (
    <section ref={ref} aria-label="Plan limits" data-plan-rows className="grid min-w-0 gap-1">
      <div className="flex min-w-0 items-center gap-2">
        <h4 className="text-[10.5px] font-semibold uppercase tracking-[0.08em] text-fg-faint">Plan limits</h4>
        <a
          href="#/cost?section=limits"
          onClick={() => askLanding()}
          aria-label="Open plan limits"
          title="Every subscription's plan limits, in full"
          className="ml-auto grid h-5 w-5 shrink-0 place-items-center rounded-[5px] text-[14px] leading-none text-fg-faint outline-none hover:bg-panel-2 hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]"
        >
          ›
        </a>
      </div>
      <ul className="grid min-w-0">
        {rows.map((r) => (
          <Row key={r.key} r={r} now={now} width={width} busy={busy} sub={colors ? subColorOf(colors, r.agent, r.id) : undefined}
            onContinue={onContinue && offers?.(r) ? () => onContinue(r) : undefined}
            confirm={confirmKey === r.key ? confirm : undefined} />
        ))}
      </ul>
    </section>
  )
}
