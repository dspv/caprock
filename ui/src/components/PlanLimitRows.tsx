/**
 * The inspector's Plan limits section (lib/planRows.ts), the session's own
 * subscription first and big (owner, 2026-12-02, mockup B+C, translated:
 * "these charts aren't clear — is 53% left or used?" and "important things,
 * the height can grow").
 *
 * Every figure is what is LEFT and says so; what is used is in the tooltip.
 * Over each bar a tick marks the share of the window's TIME left, from the
 * reset time the reading carries — a measured fact, never a forecast; with no
 * reset time there is no tick and no pace line.
 *
 * - **Open** (the default): the own subscription's dot, name and plan button
 *   (components/PlanLimitPlan, Claude Code only); the tighter window's percent
 *   left, big, with *of the weekly limit left* and its reset; ten segments of
 *   what is left with the time tick over them; *~20% to spare* in green or
 *   *Runs out Sat ~13:00* in amber; the other window on one line with a thin bar; then,
 *   under a solid hairline (dashed means no reading), a small tile per other subscription. Another
 *   Claude Code sign-in's tile is a move of this same conversation there
 *   (ADR-090's continue-on), asked first in one line under the block
 *   (components/AccountSwitch MoveConfirm); while the session is in a turn it
 *   says *after this turn* in its tooltip and does nothing.
 * - **Folded**: the name and plan button with *53% left · Fri 02:00* at the
 *   right, and one thin bar with its tick.
 *
 * A window with no figure says *no reading yet* over a dashed line, never an
 * empty bar — except an Ultra sign-in's 5-hour window, a limit that plan
 * does not have: while none is reported there is no 5-hour line at all, open
 * or folded, nor in the words (`fiveHidden`, lib/planRows withoutFiveHour;
 * owner, 2026-12-02). Nothing grows on hover or focus. The heading folds the block per
 * session (lib/inspectorlayout); its › opens the full Plan limits on Cost.
 */
import type { ReactNode } from 'react'
import { AFTER_TURN } from '@/lib/accountSwitch'
import { askLanding } from '@/lib/screenPlace'
import {
  WINDOW_NAME, leftCaption, noReading, pace, paceLine, resetText, rowTitle, segmentsLit, timeLeftPct, usedWords, windowTone, windowWords, paceTitle,
  type LeftTone, type PlanRow, type RowWindow,
} from '@/lib/planRows'
import { subColorOf, type SubColor, type SubColors } from '@/lib/subcolor'
import { Chevron } from './NowParts'
import { SubDot } from './SubColor'

const INK: Record<LeftTone, string> = { calm: 'text-fg', warn: 'text-warn', danger: 'text-danger' }
const FILL: Record<LeftTone, string> = { calm: 'accent', warn: 'warn', danger: 'danger' }
const SEG: Record<LeftTone, string> = { calm: 'bg-accent', warn: 'bg-warn', danger: 'bg-danger' }

/** The time tick: where the window's time left stands over a bar of what is left. */
function Tick({ at, title, left }: { at: number | undefined; title?: string; left?: string }) {
  if (at === undefined) return null
  return (
    <span aria-hidden data-plan-tick={Math.round(at)} title={title} style={{ left: left ?? `${at}%` }}
      className="absolute -bottom-[3px] -top-[3px] w-[2px] -translate-x-1/2 rounded-full bg-fg shadow-[0_0_0_1px_var(--color-panel)]" />
  )
}

function tickTitle(w: RowWindow, nowSec: number): string {
  const t = timeLeftPct(w, nowSec)
  return t === undefined ? '' : `${Math.round(t)}% of the window's time is left`
}

/** A thin bar of what is left with its time tick; a dashed line when there is no figure. */
function ThinBar({ w, nowSec }: { w: RowWindow | undefined; nowSec: number }) {
  if (!w || w.left === undefined) {
    return <span aria-hidden data-plan-dashed className="block h-[5px] border-b border-dashed border-fg-faint/70" />
  }
  return (
    <span aria-hidden data-plan-bar className="relative block h-[5px]" title={usedWords(w)}>
      <span className="cockpit-track block h-full overflow-hidden rounded-full">
        <span className="cockpit-fill block h-full rounded-full" data-tone={FILL[windowTone(w, nowSec)]} style={{ width: `${Math.max(2, w.left)}%` }} />
      </span>
      <Tick at={timeLeftPct(w, nowSec)} title={tickTitle(w, nowSec)} />
    </span>
  )
}

/** The gap between the ten segments, px: `gap-[3px]` below. */
const SEG_GAP = 3

/**
 * Where the time tick stands over the ten segments: the middle of the gap
 * nearest to `at`, so a segment is never cut and the space on either side of
 * the tick is the same (owner, 2026-12-03, translated: "the spacing by the
 * vertical stick looks different — asymmetric"). Gap k (1–9) sits after k
 * segments of (100% − 9 gaps) / 10 and k − 1 whole gaps: k·10% +
 * (k·0.3 − 1.5)px for a 3px gap. 0 and 10 are the edges. The exact share
 * stays in the tick's title and the pace line.
 */
export function segmentTickLeft(at: number): string {
  const k = Math.max(0, Math.min(10, Math.round(at / 10)))
  if (k === 0) return '0%'
  if (k === 10) return '100%'
  // k·c + (k − 1)·gap + gap/2 with c = (100% − 9·gap) / 10.
  const px = Math.round((k * SEG_GAP / 10 - SEG_GAP / 2) * 100) / 100
  return `calc(${k * 10}% + ${px}px)`
}

/** Ten segments of what is left, the time tick in the gap nearest its share. */
function Battery({ w, nowSec }: { w: RowWindow; nowSec: number }) {
  const lit = segmentsLit(w.left ?? 0)
  const tone = windowTone(w, nowSec)
  const at = timeLeftPct(w, nowSec)
  return (
    <span aria-hidden data-plan-battery={lit} data-tone={tone} title={usedWords(w)} className="relative grid h-[12px] grid-cols-10 gap-[3px]">
      {Array.from({ length: 10 }, (_, i) => (
        <span key={i} data-lit={i < lit ? '' : undefined} className={`rounded-[2px] ${i < lit ? SEG[tone] : 'cockpit-track'}`} />
      ))}
      <Tick at={at} title={tickTitle(w, nowSec)} left={at === undefined ? undefined : segmentTickLeft(at)} />
    </span>
  )
}

/** A window on one line, its name and what is left (or *no reading yet*), a thin bar under it. */
function WindowLine({ kind, w, now }: { kind: RowWindow['window']; w: RowWindow | undefined; now: number }) {
  const nowSec = now / 1000
  const at = resetText(w, now)
  return (
    <div data-plan-window={kind} className="grid gap-1">
      <div className="flex min-w-0 items-baseline justify-between gap-2 text-[11.5px] leading-[15px]">
        <span className="shrink-0 text-fg-muted">{WINDOW_NAME[kind]}</span>
        {w && w.left !== undefined
          ? (
            <span className="flex min-w-0 items-baseline gap-1 whitespace-nowrap" title={`${usedWords(w)}${at ? `, resets ${at}` : ''}`}>
              <span className={`num shrink-0 font-medium ${INK[windowTone(w, nowSec)]}`}>{w.left}% left</span>
              {/* The reset gives way first: hidden in a narrow section, and never wider than the room left. */}
              {at && <span data-plan-window-reset className="num min-w-0 truncate text-fg-faint @max-[300px]:hidden">· {at}</span>}
            </span>
          )
          : <span data-plan-no-reading className="truncate text-fg-faint">{noReading(w, now)}</span>}
      </div>
      <ThinBar w={w} nowSec={nowSec} />
    </div>
  )
}

/** A row in words, for its accessible name. */
function rowWords(r: PlanRow, now: number): string {
  return [
    r.name,
    r.fiveHidden ? '' : windowWords('5-hour', r.five, now),
    windowWords('weekly', r.week, now),
    r.sessions7d !== undefined ? `7 days: ${r.sessions7d} ${r.sessions7d === 1 ? 'session' : 'sessions'}` : '',
  ].filter(Boolean).join('. ')
}

function NameLine({ r, sub, plan, children }: { r: PlanRow; sub?: SubColor; plan?: ReactNode; children?: ReactNode }) {
  return (
    <span data-plan-line className="flex min-w-0 items-center gap-2">
      <span className="flex min-w-0 shrink items-center gap-1.5 text-[12px]">
        {sub ? <SubDot sub={sub} /> : <span aria-hidden className="shrink-0 text-[9px] leading-none text-accent">●</span>}
        <span className="truncate font-medium text-fg">{r.name}</span>
        {plan}
      </span>
      {children}
    </span>
  )
}

/** Folded: the name line with *53% left · Fri 02:00* at its right, one thin bar under it. */
function OwnFolded({ r, now }: { r: PlanRow; now: number }) {
  const nowSec = now / 1000
  const w = r.tight
  const at = resetText(w, now)
  return (
    <span className="ml-auto flex shrink-0 items-baseline gap-1 whitespace-nowrap text-[12px]">
      {w
        ? (
          <>
            <span data-plan-left title={usedWords(w)} className={`num font-semibold ${INK[windowTone(w, nowSec)]}`}>{w.left}%</span>
            <span className="text-fg-muted">left</span>
            {at && <span data-plan-reset className="num text-[11px] text-fg-faint @max-[270px]:hidden">· {at}</span>}
          </>
        )
        : <span data-plan-left data-plan-no-reading className="text-[11px] text-fg-faint">{noReading(r.reopenedWin, now)}</span>}
    </span>
  )
}

/** Open: the big percent left of the tighter window, its segments and pace, then the other window. */
function OwnOpen({ r, now }: { r: PlanRow; now: number }) {
  const nowSec = now / 1000
  const w = r.tight
  if (!w) {
    return (
      <div className="grid gap-2 pt-1">
        {!r.fiveHidden && <WindowLine kind="five_hour" w={r.five} now={now} />}
        <WindowLine kind="seven_day" w={r.week} now={now} />
      </div>
    )
  }
  const tone = windowTone(w, nowSec)
  const at = resetText(w, now)
  const p = pace(w, nowSec)
  const line = paceLine(w, nowSec)
  const other = w.window === 'five_hour' ? 'seven_day' : 'five_hour'
  return (
    <div className="grid gap-2 pt-1">
      <div data-plan-big={w.window} className="flex min-w-0 items-center gap-2.5">
        <span data-plan-left title={`${usedWords(w)}, ${w.left}% left`} className={`mono num text-[34px] font-bold leading-none tracking-[-0.02em] ${INK[tone]}`}>{w.left}%</span>
        <span className="grid min-w-0 text-[12px] leading-[16px]">
          <span data-plan-caption className="truncate text-fg">{leftCaption(w)}</span>
          {at && <span data-plan-reset className="num truncate text-fg-faint">resets {at}</span>}
        </span>
      </div>
      <Battery w={w} nowSec={nowSec} />
      {/* One line, whole at the 324px block; narrower (a scrollbar, a 280px inspector) it truncates, the full line in its title, never pushing the block past its edge. */}
      {line && <p data-plan-pace={p} title={paceTitle(w, nowSec)} className={`min-w-0 truncate text-[11.5px] leading-[15px] ${p === 'behind' ? 'text-warn' : 'text-ok'}`}>{line}</p>}
      {!(other === 'five_hour' && r.fiveHidden) && <WindowLine kind={other} w={other === 'five_hour' ? r.five : r.week} now={now} />}
    </div>
  )
}

function Tile({ r, now, sub, onContinue, busy }: { r: PlanRow; now: number; sub?: SubColor; onContinue?: () => void; busy?: boolean }) {
  const nowSec = now / 1000
  const w = r.tight
  const details = rowTitle(r, now)
  const inner = (
    <>
      <span className="flex min-w-0 items-center gap-1.5">
        <SubDot sub={sub} />
        <span className="min-w-0 flex-1 truncate text-left">{r.name}</span>
        {w
          ? <span data-plan-left title={usedWords(w)} className={`num shrink-0 font-medium ${INK[windowTone(w, nowSec)]}`}>{w.left}%</span>
          : <span data-plan-left className="shrink-0 text-fg-faint">—</span>}
      </span>
      <ThinBar w={w} nowSec={nowSec} />
    </>
  )
  const look = 'grid w-full min-w-0 gap-1 rounded-[6px] border border-[var(--app-hairline)] px-2 py-1.5 text-[11.5px] leading-[15px]'
  if (onContinue) {
    return (
      <li data-plan-row={r.key} className="min-w-0">
        <button
          type="button"
          data-plan-continue
          onClick={busy ? undefined : onContinue}
          aria-disabled={busy || undefined}
          aria-label={`${busy ? `Continue on ${r.name}, ${AFTER_TURN}` : `Continue on ${r.name}`}. ${rowWords(r, now)}`}
          title={`${details}\n${busy ? `Moves ${AFTER_TURN}` : 'Click to move this conversation here, with its full history'}`}
          className={`${look} text-fg-muted outline-none hover:border-fg-faint hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] aria-disabled:cursor-default aria-disabled:hover:border-[var(--app-hairline)] aria-disabled:hover:text-fg-muted`}
        >
          {inner}
        </button>
      </li>
    )
  }
  return (
    <li data-plan-row={r.key} aria-label={rowWords(r, now)} title={details || undefined} className={`${look} text-fg-muted`}>
      {inner}
    </li>
  )
}

export function PlanLimitRows({ rows, now, open = true, onToggle, offers, onContinue, busy, confirmKey, confirm, colors, plan }: {
  rows: readonly PlanRow[]
  now: number
  /** Open (the big figure, the other window, the tiles) or folded to the own line and one bar. */
  open?: boolean
  /** The heading's fold; without it the heading is a plain label. */
  onToggle?: () => void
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
  // The session's own: the row marked current, else (a subscription since
  // removed) the first, drawn the same without a plan button.
  const ownAt = Math.max(0, rows.findIndex((r) => r.current))
  const own = rows[ownAt]
  const others = rows.filter((_, i) => i !== ownAt)
  const colorOf = (r: PlanRow) => (colors ? subColorOf(colors, r.agent, r.id) : undefined)
  const asking = open && !!confirmKey && others.some((r) => r.key === confirmKey)
  const heading = <h4 className="truncate text-[10.5px] font-semibold uppercase tracking-[0.08em] text-fg-faint">Plan limits</h4>
  return (
    <section aria-label="Plan limits" data-plan-rows data-plan-open={open ? 'true' : 'false'} className="@container grid min-w-0 gap-1.5">
      <div className="flex min-w-0 items-center gap-2">
        {onToggle
          ? (
            <button type="button" data-plan-fold aria-expanded={open} onClick={onToggle} title={open ? 'Fold this section' : 'Show the whole section'}
              className="-mx-1 flex min-w-0 shrink-0 items-center gap-1 rounded-[6px] px-1 py-0.5 text-left outline-none hover:bg-panel-2 focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
              <Chevron open={open} head />
              {heading}
            </button>
          )
          : heading}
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
          <li aria-label={rowWords(own, now)} title={rowTitle(own, now) || undefined} data-plan-row={own.key} data-current={own.current ? 'true' : undefined}
            className="grid min-w-0 gap-1.5">
            <NameLine r={own} sub={colorOf(own)} plan={own.current ? plan : undefined}>
              {!open && <OwnFolded r={own} now={now} />}
            </NameLine>
            {open ? <OwnOpen r={own} now={now} /> : <ThinBar w={own.tight} nowSec={now / 1000} />}
          </li>
        </ul>
      )}
      {open && others.length > 0 && (
        <ul aria-label="Other subscriptions" data-plan-others
          className="mt-1 grid min-w-0 grid-cols-2 gap-1.5 border-t border-[var(--app-hairline)] pt-2.5">
          {others.map((r) => (
            <Tile key={r.key} r={r} now={now} sub={colorOf(r)} busy={busy}
              onContinue={onContinue && offers?.(r) ? () => onContinue(r) : undefined} />
          ))}
        </ul>
      )}
      {asking && confirm}
    </section>
  )
}
