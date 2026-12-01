/**
 * The inspector's Plan limits section (owner, 2026-12-01; lib/planRows.ts):
 * one thin row per subscription used in the last seven days — the session
 * in front's first, with a dot and "this session", the rest muted in a fixed
 * order. Each row: its name, a 5-hour bar and a weekly bar of what is LEFT,
 * and at the right the percent left of the tighter window. Hover or focus
 * shows the resets and "7 days: N sessions". The heading's › opens the full
 * Plan limits on Cost. Nothing here picks or switches a subscription
 * (ADR-048).
 */
import { resetClock } from '@/lib/limitclock'
import { askLanding } from '@/lib/screenPlace'
import type { LeftTone, PlanRow, RowWindow } from '@/lib/planRows'

const INK: Record<LeftTone, string> = { calm: 'text-fg', warn: 'text-warn', danger: 'text-danger' }
const FILL: Record<LeftTone, string> = { calm: 'accent', warn: 'warn', danger: 'danger' }

function winName(w: RowWindow['window']): string {
  return w === 'five_hour' ? '5-hour' : 'weekly'
}

/** "5-hour 62% left, resets 13:40", "weekly reopened 11:40", "5-hour not reported". */
function windowWords(name: string, w: RowWindow | undefined, now: number): string {
  if (!w) return `${name} not reported`
  const at = w.resetsAt ? resetClock(w.resetsAt * 1000, now) : ''
  if (w.reopened) return `${name} reopened${at ? ` ${at}` : ''}`
  return `${name} ${w.left}% left${at ? `, resets ${at}` : ''}`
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
      <span className="shrink-0 text-fg-faint">{label}</span>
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

function Row({ r, now }: { r: PlanRow; now: number }) {
  const hint = rowHint(r, now)
  const said = [
    `${r.name}${r.current ? ', this session' : ''}`,
    windowWords('5-hour', r.five, now),
    windowWords('weekly', r.week, now),
    r.sessions7d !== undefined ? `7 days: ${r.sessions7d} ${r.sessions7d === 1 ? 'session' : 'sessions'}` : '',
  ].filter(Boolean).join('. ')
  const right = r.tight
    ? <span className={`num shrink-0 text-[12px] font-semibold ${INK[r.tight.tone ?? 'calm']}`} data-plan-left>{r.tight.left}%</span>
    : r.reopenedWin
      ? <span className="num shrink-0 whitespace-nowrap text-[11px] text-fg-faint" data-plan-left>reopened {resetClock(r.reopenedWin.resetsAt * 1000, now)}</span>
      : <span className="shrink-0 text-[12px] text-fg-faint" data-plan-left>—</span>
  return (
    <li
      tabIndex={0}
      aria-label={said}
      title={[r.account, hint].filter(Boolean).join('\n') || undefined}
      data-plan-row={r.key}
      data-current={r.current ? 'true' : undefined}
      className="group grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 rounded-[6px] px-1.5 py-1 outline-none hover:bg-panel-2 focus-visible:bg-panel-2 focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]"
    >
      <span className="flex min-w-0 items-baseline gap-1 text-[12px]">
        {r.current && <span aria-hidden className="shrink-0 text-[9px] leading-none text-accent">●</span>}
        <span className={`truncate ${r.current ? 'font-medium text-fg' : 'text-fg-muted'}`}>{r.name}</span>
        {r.current && <span className="shrink-0 whitespace-nowrap text-fg-faint">· this session</span>}
      </span>
      {right}
      <span aria-hidden className="col-span-2 grid min-w-0 grid-cols-[auto_minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-x-1.5 text-[10px] leading-none">
        <Bar label="5h" w={r.five} />
        <Bar label="week" w={r.week} />
      </span>
      {hint && (
        <span aria-hidden data-plan-hint className="col-span-2 hidden min-w-0 break-words text-[11px] leading-snug text-fg-muted group-hover:block group-focus-visible:block">{hint}</span>
      )}
    </li>
  )
}

export function PlanLimitRows({ rows, now }: { rows: readonly PlanRow[]; now: number }) {
  return (
    <section aria-label="Plan limits" data-plan-rows className="grid min-w-0 gap-1">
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
        {rows.map((r) => <Row key={r.key} r={r} now={now} />)}
      </ul>
    </section>
  )
}
