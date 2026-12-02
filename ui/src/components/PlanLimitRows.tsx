/**
 * The inspector's Plan limits section (lib/planRows.ts), the session's own
 * subscription first (owner, 2026-12-02, variant B, translated: "hovering a
 * row makes the whole block jump; the other subscriptions take as much room
 * as mine; and I cannot see or choose the plan here").
 *
 * - **The session's own subscription, one full row:** its colour dot, its
 *   name, the plan button (components/PlanLimitPlan, Claude Code only), a
 *   5-hour bar and a weekly bar of what is LEFT, the percent left of the
 *   tighter window and, when the section has room, that window's reset muted
 *   after it (*62% · 13:40*). Narrower, the reset gives way first.
 * - **The others, one quiet line** under a dashed hairline: a dot, the name
 *   and the same percent left each, muted, wrapping when there are many.
 *   Another Claude Code sign-in's entry is a button: a move of this same
 *   conversation there (ADR-090's continue-on), asked first in one line
 *   under the block (components/AccountSwitch MoveConfirm); while the
 *   session is in a turn it says *after this turn* in its tooltip and does
 *   nothing. The rest are plain text.
 *
 * Nothing grows on hover or focus: the resets and "7 days: N sessions" are
 * in each entry's tooltip and accessible name. The heading's › opens the
 * full Plan limits on Cost.
 */
import { useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { AFTER_TURN } from '@/lib/accountSwitch'
import { askLanding } from '@/lib/screenPlace'
import { rowEnd, rowTitle, windowWords, type LeftTone, type PlanRow, type RowWindow } from '@/lib/planRows'
import { subColorOf, type SubColor, type SubColors } from '@/lib/subcolor'
import { SubDot } from './SubColor'

const INK: Record<LeftTone, string> = { calm: 'text-fg', warn: 'text-warn', danger: 'text-danger' }
const FILL: Record<LeftTone, string> = { calm: 'accent', warn: 'warn', danger: 'danger' }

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

/** A row in words, for its accessible name. */
function rowWords(r: PlanRow, now: number): string {
  return [
    r.name,
    windowWords('5-hour', r.five, now),
    windowWords('weekly', r.week, now),
    r.sessions7d !== undefined ? `7 days: ${r.sessions7d} ${r.sessions7d === 1 ? 'session' : 'sessions'}` : '',
  ].filter(Boolean).join('. ')
}

function OwnRow({ r, now, width, sub, plan }: { r: PlanRow; now: number; width: number; sub?: SubColor; plan?: ReactNode }) {
  const e = rowEnd(r, now, width)
  return (
    <li
      aria-label={rowWords(r, now)}
      title={rowTitle(r, now) || undefined}
      data-plan-row={r.key}
      data-current={r.current ? 'true' : undefined}
      className="min-w-0 py-0.5"
    >
      <span data-plan-line className="flex min-w-0 items-center gap-2">
        <span className="flex min-w-0 shrink items-center gap-1.5 text-[12px]">
          {sub ? <SubDot sub={sub} /> : <span aria-hidden className="shrink-0 text-[9px] leading-none text-accent">●</span>}
          <span className="truncate font-medium text-fg">{r.name}</span>
          {plan}
        </span>
        <span aria-hidden data-plan-bars className="grid min-w-[64px] flex-1 grid-cols-[auto_minmax(8px,1fr)_auto_minmax(8px,1fr)] items-center gap-x-1.5 text-[10px] leading-none">
          <Bar label="5h" w={r.five} />
          <Bar label="wk" w={r.week} />
        </span>
        {/* Each piece is whole or absent: nothing in the end wraps or is cut. */}
        <span className="flex shrink-0 items-baseline gap-1 whitespace-nowrap">
          {r.tight
            ? <span className={`num text-[12px] font-semibold ${INK[r.tight.tone ?? 'calm']}`} data-plan-left>{e.figure}</span>
            : <span className={`num ${r.reopenedWin ? 'text-[11px]' : 'text-[12px]'} text-fg-faint`} data-plan-left>{e.figure}</span>}
          {e.reset && <span className="num text-[11px] text-fg-faint" data-plan-reset><span aria-hidden>· </span>{e.reset}</span>}
        </span>
      </span>
    </li>
  )
}

const OTHER_INK: Record<LeftTone, string> = { calm: '', warn: 'text-warn', danger: 'text-danger' }

function Other({ r, now, sub, onContinue, busy }: { r: PlanRow; now: number; sub?: SubColor; onContinue?: () => void; busy?: boolean }) {
  const figure = rowEnd(r, now, 1).figure
  const details = rowTitle(r, now)
  const inner = (
    <>
      <SubDot sub={sub} />
      <span className="max-w-[12em] truncate">{r.name}</span>
      <span data-plan-left className={`num ${r.tight ? OTHER_INK[r.tight.tone ?? 'calm'] : ''}`}>{figure}</span>
    </>
  )
  const look = 'inline-flex min-w-0 max-w-full items-center gap-1 whitespace-nowrap'
  if (onContinue) {
    return (
      <li data-plan-row={r.key} className="min-w-0 max-w-full">
        <button
          type="button"
          data-plan-continue
          onClick={busy ? undefined : onContinue}
          aria-disabled={busy || undefined}
          aria-label={`${busy ? `Continue on ${r.name}, ${AFTER_TURN}` : `Continue on ${r.name}`}. ${rowWords(r, now)}`}
          title={`${details}\n${busy ? `Moves ${AFTER_TURN}` : 'Click to move this conversation here, with its full history'}`}
          className={`${look} rounded-[4px] text-fg-muted outline-none hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] aria-disabled:cursor-default aria-disabled:hover:text-fg-muted`}
        >
          {inner}
        </button>
      </li>
    )
  }
  return (
    <li data-plan-row={r.key} aria-label={rowWords(r, now)} title={details || undefined} className={`${look} text-fg-faint`}>
      {inner}
    </li>
  )
}

export function PlanLimitRows({ rows, now, offers, onContinue, busy, confirmKey, confirm, colors, plan }: {
  rows: readonly PlanRow[]
  now: number
  /** The subscription colours (lib/subcolor.ts): each name's dot, the sidebar's stripe colour. */
  colors?: SubColors
  /** Whether another subscription offers the move (lib/accountSwitch.ts offersContinue); none without. */
  offers?: (r: PlanRow) => boolean
  onContinue?: (r: PlanRow) => void
  /** The session is in a turn: a move waits, *after this turn*. */
  busy?: boolean
  /** The subscription whose move is being asked, and the question to draw under the block. */
  confirmKey?: string
  confirm?: ReactNode
  /** The plan button after the session's own name (components/PlanLimitPlan); Claude Code only. */
  plan?: ReactNode
}) {
  const [ref, width] = useWidth<HTMLElement>()
  // The session's own: the row marked current, else (a subscription since
  // removed) the first, drawn the same without a plan button.
  const ownAt = Math.max(0, rows.findIndex((r) => r.current))
  const own = rows[ownAt]
  const others = rows.filter((_, i) => i !== ownAt)
  const colorOf = (r: PlanRow) => (colors ? subColorOf(colors, r.agent, r.id) : undefined)
  const asking = !!confirmKey && others.some((r) => r.key === confirmKey)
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
      {own && (
        <ul className="grid min-w-0" data-plan-own>
          <OwnRow r={own} now={now} width={width} sub={colorOf(own)} plan={own.current ? plan : undefined} />
        </ul>
      )}
      {others.length > 0 && (
        <ul aria-label="Other subscriptions" data-plan-others
          className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 border-t border-dashed border-border pt-1.5 text-[11px] leading-[16px]">
          {others.map((r) => (
            <Other key={r.key} r={r} now={now} sub={colorOf(r)} busy={busy}
              onContinue={onContinue && offers?.(r) ? () => onContinue(r) : undefined} />
          ))}
        </ul>
      )}
      {asking && confirm}
    </section>
  )
}
