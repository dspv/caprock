/**
 * The inspector's Plan limits section (lib/planRows.ts), the session's own
 * subscription first and big (owner, 2026-12-02, mockup B+C, translated:
 * "these charts aren't clear — is 53% left or used?" and "important things,
 * the height can grow").
 *
 * Every figure is what is LEFT and says so; what is used is in the tooltip.
 * The bars carry no time tick (owner, 2026-12-03, translated: "I still don't
 * understand what this stick means … it must be really clear"): the pace
 * line says it in words, an estimate at the pace so far, and colour means only
 * that the limit runs out before its reset (lib/planRows windowTone).
 *
 * - **Open** (the default): the own subscription's dot, name and plan button
 *   (components/PlanLimitPlan, Claude Code only); the tighter window's percent
 *   left, big, with *of the weekly limit left* and its reset; ten segments of
 *   what is left, the last filled to its share; *~20% to spare* in muted grey or
 *   *Runs out Sat ~13:00* in amber, or, once nothing is left, *Back
 *   01:00* in red and never a runs-out time; the other window on one line with a thin bar; then,
 *   under a solid hairline (dashed means no reading), a small tile per other subscription —
 *   its name, *41% left*, a thin bar and the same pace line in small type. Another
 *   Claude Code sign-in's tile is a move of this same conversation there
 *   (ADR-090's continue-on), asked first in one line under the block
 *   (components/AccountSwitch MoveConfirm); while the session is in a turn it
 *   says *after this turn* in its tooltip and does nothing.
 * - **Folded**: the name and plan button with *53% left · Fri 02:00* at the
 *   right, and one thin bar.
 *
 * A Claude subscription with under 5% left of either window has one quiet
 * *Check for a free reset ↗* line under its bar, open or folded, to claude.ai's
 * usage page (lib/planRows freeReset; owner, 2026-12-12).
 *
 * A window whose reset passed since its last reading is full again: *Full*
 * over a full calm bar, *since 04:24* beside or under it, and a tooltip that
 * the figure refreshes with the next session on it (owner, 2026-12-11: a tile's
 * "—" over a dashed line read as data gone). A window never read says *no
 * reading yet* over a dashed line, never an empty bar — except an Ultra sign-in's 5-hour window, a limit that plan
 * does not have: while none is reported there is no 5-hour line at all, open
 * or folded, nor in the words (`fiveHidden`, lib/planRows withoutFiveHour;
 * owner, 2026-12-02). Nothing grows on hover or focus. The heading folds the block per
 * session (lib/inspectorlayout); its › opens the full Plan limits on Cost.
 */
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { AFTER_TURN } from '@/lib/accountSwitch'
import { isTauri } from '@/lib/appmode'
import { extProps } from '@/lib/externalLinks'
import { openExternal } from '@/lib/nudges'
import { askLanding } from '@/lib/screenPlace'
import {
  FREE_RESET_URL, SEGMENT_GAP, WINDOW_NAME, batterySegments, deviceScale, freeReset, fullSince, fullTitle, leftCaption, leftWords, noReading, pace, paceLine, resetText, rowTitle, sameSegments, segmentFills, usedUp, usedWords, windowTone, windowWords, paceTitle,
  type LeftTone, type PlanRow, type RowWindow, type SegmentBox,
} from '@/lib/planRows'
import { subColorOf, type SubColor, type SubColors } from '@/lib/subcolor'
import { useUiScale } from '@/lib/uiscale'
import { Chevron } from './NowParts'
import { SubDot } from './SubColor'

const INK: Record<LeftTone, string> = { calm: 'text-fg', warn: 'text-warn', danger: 'text-danger' }
const FILL: Record<LeftTone, string> = { calm: 'accent', warn: 'warn', danger: 'danger' }
const SEG: Record<LeftTone, string> = { calm: 'bg-accent', warn: 'bg-warn', danger: 'bg-danger' }

/** A thin bar of what is left; full, calm, for a window reset since its reading; a dashed line when there is no figure. */
function ThinBar({ w, nowSec }: { w: RowWindow | undefined; nowSec: number }) {
  const full = !!w?.reopened
  if (!w || (!full && w.left === undefined)) {
    return <span aria-hidden data-plan-dashed className="block h-[5px] border-b border-dashed border-fg-faint/70" />
  }
  return (
    <span aria-hidden data-plan-bar data-plan-full={full || undefined} className="relative block h-[5px]" title={full ? undefined : usedWords(w)}>
      <span className="cockpit-track block h-full overflow-hidden rounded-full">
        <span className="cockpit-fill block h-full rounded-full" data-tone={full ? FILL.calm : FILL[windowTone(w, nowSec)]} style={{ width: `${full ? 100 : Math.max(2, w.left!)}%` }} />
      </span>
    </span>
  )
}

/** *Full · since 04:24*: a window whose reset passed since its last reading (lib/planRows noReading). */
function Full({ w, now, hideAt }: { w: RowWindow; now: number; hideAt: string }) {
  const since = fullSince(w, now)
  return (
    <span data-plan-full title={fullTitle(w, now)} className="flex min-w-0 items-baseline gap-1 whitespace-nowrap">
      <span data-plan-left className={`shrink-0 font-medium ${INK.calm}`}>{noReading(w)}</span>
      {since && <span data-plan-full-since className={`num min-w-0 truncate text-fg-faint ${hideAt}`}>· {since}</span>}
    </span>
  )
}

/**
 * Ten segments of what is left, the last one filled to its share (lib/planRows
 * segmentFills), laid out in device pixels (lib/planRows batterySegments):
 * every edge on a whole device pixel, every gap the same number of them, the
 * few left over after the last segment. Ten equal fractions came out 29 and
 * 30 px wide side by side (owner, 2026-12-11), and whole CSS pixels still gave
 * gaps of 6 and 7 device pixels in the desktop app, where its 110% makes a CSS
 * pixel 2.2 of them (owner, 2026-12-15, issue #1411). It is measured from the
 * bar's place on screen and the device pixel ratio (with the app's interface
 * size where WebKit leaves it out, lib/planRows deviceScale), again when the
 * bar is resized, the window, ratio or size changes, and after every render
 * (a bar moved without resizing starts between two device pixels). The
 * segments are placed
 * absolutely, so the bar never holds its panel wide; until it is measured they
 * stand at equal fractions.
 */
function Battery({ w, nowSec }: { w: RowWindow; nowSec: number }) {
  const fills = segmentFills(w.left ?? 0)
  const n = fills.length
  const tone = windowTone(w, nowSec)
  const ref = useRef<HTMLSpanElement>(null)
  const [boxes, setBoxes] = useState<readonly SegmentBox[]>([])
  // The app's own zoom, which a WebKit webview may leave out of its ratio.
  const uiScale = useUiScale()
  const zoom = isTauri() && !/\b(Chrome|Edg)\//.test(navigator.userAgent) ? uiScale : 1
  const measure = useRef<() => void>(() => {})
  measure.current = () => {
    const el = ref.current
    if (!el) return
    const r = el.getBoundingClientRect()
    const next = batterySegments(r.left, r.width, deviceScale(window.devicePixelRatio, zoom), n)
    setBoxes((prev) => (sameSegments(prev, next) ? prev : next))
  }
  useLayoutEffect(() => measure.current())
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const again = () => measure.current()
    // A zoom or a move to another screen changes the ratio; the query names
    // the ratio now, so it is asked anew each time it stops matching.
    let mq: MediaQueryList | undefined
    const onRatio = () => {
      mq?.removeEventListener('change', onRatio)
      mq = typeof window.matchMedia === 'function' ? window.matchMedia(`(resolution: ${window.devicePixelRatio}dppx)`) : undefined
      mq?.addEventListener?.('change', onRatio)
      again()
    }
    onRatio()
    window.addEventListener('resize', again)
    const ro = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(again)
    ro?.observe(el)
    return () => {
      mq?.removeEventListener?.('change', onRatio)
      window.removeEventListener('resize', again)
      ro?.disconnect()
    }
  }, [])
  const place = (i: number) => {
    const b = boxes.length === n ? boxes[i] : undefined
    return b
      ? { left: `${b.left}px`, width: `${b.width}px` }
      : { left: `calc((100% + ${SEGMENT_GAP}px) * ${i} / ${n})`, width: `calc((100% - ${SEGMENT_GAP * (n - 1)}px) / ${n})` }
  }
  return (
    <span ref={ref} aria-hidden data-plan-battery={w.left ?? 0} data-tone={tone} title={usedWords(w)} className="relative block h-[12px]">
      {fills.map((f, i) => (
        f === 1
          ? <span key={i} data-lit="" className={`absolute inset-y-0 rounded-[2px] ${SEG[tone]}`} style={place(i)} />
          : (
            <span key={i} data-part={f > 0 ? f : undefined} className="cockpit-track absolute inset-y-0 overflow-hidden rounded-[2px]" style={place(i)}>
              {f > 0 && <span className={`block h-full ${SEG[tone]}`} style={{ width: `${f * 100}%` }} />}
            </span>
          )
      ))}
    </span>
  )
}

/**
 * *Check for a free reset ↗*, one quiet line under a Claude subscription's bar
 * while a window has under 5% left (lib/planRows freeReset): claude.ai's usage
 * page, where a free reset is redeemed when Anthropic offers one.
 */
function FreeReset({ r, tile }: { r: PlanRow; tile?: boolean }) {
  if (!freeReset(r)) return null
  // A tile is half the block: a half-point smaller, it stays whole in a 280px inspector.
  return (
    <button type="button" data-plan-free-reset onClick={() => openExternal(FREE_RESET_URL)} {...extProps('claude.ai → Settings → Usage')}
      className={`min-w-0 max-w-full justify-self-start truncate text-left ${tile ? 'text-[11px]' : 'text-[11.5px]'} leading-[15px] text-fg-muted outline-none hover:text-fg hover:underline focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]`}>
      Check for a free reset
    </button>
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
          : w?.reopened
            ? <Full w={w} now={now} hideAt="@max-[300px]:hidden" />
            : <span data-plan-no-reading className="truncate text-fg-faint">{noReading(w)}</span>}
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
            <span data-plan-left-words className="text-fg-muted">{leftWords(w)}</span>
            {at && <span data-plan-reset className="num text-[11px] text-fg-faint @max-[270px]:hidden">· {at}</span>}
          </>
        )
        : r.reopenedWin
          ? <Full w={r.reopenedWin} now={now} hideAt="@max-[270px]:hidden" />
          : <span data-plan-left data-plan-no-reading className="text-[11px] text-fg-faint">{noReading(undefined)}</span>}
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
      {line && <p data-plan-pace={usedUp(w) ? 'used-up' : p} title={paceTitle(w, nowSec)} className={`min-w-0 truncate text-[11.5px] leading-[15px] ${usedUp(w) || p === 'behind' ? INK[tone] : 'text-fg-muted'}`}>{line}</p>}
      {!(other === 'five_hour' && r.fiveHidden) && <WindowLine kind={other} w={other === 'five_hour' ? r.five : r.week} now={now} />}
    </div>
  )
}

function Tile({ r, now, sub, onContinue, busy }: { r: PlanRow; now: number; sub?: SubColor; onContinue?: () => void; busy?: boolean }) {
  const nowSec = now / 1000
  const w = r.tight
  const full = w ? undefined : r.reopenedWin
  const details = rowTitle(r, now)
  const p = pace(w, nowSec)
  const line = paceLine(w, nowSec)
  const inner = (
    <>
      <span className="flex min-w-0 items-center gap-1.5">
        <SubDot sub={sub} />
        <span className="min-w-0 flex-1 truncate text-left">{r.name}</span>
        {w
          ? <span title={usedWords(w)} className="shrink-0 whitespace-nowrap"><span data-plan-left className={`num font-medium ${INK[windowTone(w, nowSec)]}`}>{w.left}%</span> <span data-plan-left-words className="text-fg-faint">{leftWords(w)}</span></span>
          : full
            ? <span data-plan-full title={fullTitle(full, now)} className="shrink-0 whitespace-nowrap"><span data-plan-left className={`font-medium ${INK.calm}`}>{noReading(full)}</span></span>
            : <span data-plan-left className="shrink-0 text-fg-faint">—</span>}
      </span>
      <ThinBar w={w ?? full} nowSec={nowSec} />
      {full && fullSince(full, now) && <span data-plan-full-since title={fullTitle(full, now)} className="num min-w-0 truncate text-left text-fg-faint">{fullSince(full, now)}</span>}
      {/* The same question the big block answers: does it last until the reset (owner, 2026-12-03). */}
      {line &&<span data-plan-tile-pace={usedUp(w) ? 'used-up' : p} title={paceTitle(w, nowSec)} className={`min-w-0 truncate text-left ${usedUp(w) || p === 'behind' ? INK[windowTone(w!, nowSec)] : 'text-fg-faint'}`}>{line}</span>}
    </>
  )
  const look = 'grid w-full min-w-0 gap-1 rounded-[6px] border border-[var(--app-hairline)] px-2 py-1.5 text-[11.5px] leading-[15px]'
  if (onContinue) {
    return (
      <li data-plan-row={r.key} className="grid min-w-0 gap-1">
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
        <FreeReset r={r} tile />
      </li>
    )
  }
  return (
    <li data-plan-row={r.key} aria-label={rowWords(r, now)} title={details || undefined} className={`${look} text-fg-muted`}>
      {inner}
      <FreeReset r={r} tile />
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
            {open ? <OwnOpen r={own} now={now} /> : <ThinBar w={own.tight ?? own.reopenedWin} nowSec={now / 1000} />}
            <FreeReset r={own} />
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
