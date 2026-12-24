/**
 * What became of the hand-overs the user just approved (ADR-127, amended
 * 2026-12-24; .ai/04-ui.md § Hand-overs). The owner, about hand-over 32
 * (translated): once approved, nobody could tell whether it was delivered or
 * taken on. With no card waiting (HandOverAsks shows this in its place), a
 * small card lists each hand-over approved in the last two hours, one line
 * each: "#32 caprock-ops → Multiplayer sessions — Approved 12:27 · delivered
 * 12:28 · taken on 12:29 · finished 12:55". A row goes 10 minutes after its
 * receiver finished, or when its × is pressed (remembered on this screen).
 * Re-read on every `handover` frame, which the daemon sends at each step.
 *
 * Kept off the phone (from 640px up only): the phone's own screens place
 * their sheets at the bottom, and the asking session already hears each step
 * from Caprock itself.
 */
import { useCallback, useEffect, useState } from 'react'
import { api, type Handover } from '@/lib/api'
import { live } from '@/lib/live'

/** How long after its approval a hand-over is listed. */
export const STATUS_SHOWN_MS = 2 * 60 * 60 * 1000
/** How long after its receiver finished a row stays. */
export const STATUS_AFTER_DONE_MS = 10 * 60 * 1000
const DISMISSED_KEY = 'caprock.handover-status.dismissed'
const MAX_ROWS = 3

function hhmm(ms: number): string {
  return new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

/**
 * One hand-over's steps after the decision, in one line: "Approved 12:27 ·
 * delivered 12:28 · taken on 12:29 · finished 12:55". Empty while it waits
 * for the user, and for one declined or expired (nothing followed).
 */
export function handoverProgress(h: Handover, at: (ms: number) => string = hhmm): string {
  if (h.status !== 'approved' && h.status !== 'failed') return ''
  const parts = [h.decided_at ? `Approved ${at(h.decided_at)}` : 'Approved']
  if (h.status === 'failed') {
    parts.push(h.note ? `not delivered: ${h.note}` : 'not delivered')
    return parts.join(' · ')
  }
  if (h.delivered_via === 'queued') parts.push(`queued ${at(h.delivered_at ?? 0)}`)
  else if (h.delivered_at) parts.push(`delivered ${at(h.delivered_at)}`)
  else parts.push('waits for its next step')
  if (h.taken_at) parts.push(`taken on ${at(h.taken_at)}`)
  if (h.finished_at) parts.push(h.finished_via === 'ended' ? `session ended ${at(h.finished_at)}` : `finished ${at(h.finished_at)}`)
  return parts.join(' · ')
}

/** The hand-overs to list at now: approved lately, not dismissed, not long finished; newest first. */
export function shownHandovers(list: Handover[], now: number, dismissed: number[]): Handover[] {
  return list
    .filter((h) => (h.status === 'approved' || h.status === 'failed') && !!h.decided_at && now - h.decided_at < STATUS_SHOWN_MS)
    .filter((h) => !dismissed.includes(h.id))
    .filter((h) => !h.finished_at || now - h.finished_at < STATUS_AFTER_DONE_MS)
    .sort((a, b) => b.id - a.id)
    .slice(0, MAX_ROWS)
}

function readDismissed(): number[] {
  try {
    const v = JSON.parse(localStorage.getItem(DISMISSED_KEY) ?? '[]') as unknown
    return Array.isArray(v) ? v.filter((x): x is number => typeof x === 'number') : []
  } catch {
    return []
  }
}

export function HandOverStatus() {
  const [list, setList] = useState<Handover[]>([])
  const [dismissed, setDismissed] = useState<number[]>(readDismissed)
  const [now, setNow] = useState(() => Date.now())

  const read = useCallback(() => {
    api.recentHandovers().then(
      (v) => {
        setList(v && Array.isArray(v.handovers) ? v.handovers : [])
        setNow(Date.now())
      },
      () => { /* the daemon is away; the next frame asks again */ },
    )
  }, [])

  useEffect(() => {
    read()
    // A minute's tick lets a row go when its time is up, with no frame.
    const tick = window.setInterval(() => setNow(Date.now()), 60_000)
    const off = live.onFrame((f) => {
      if (f.type === 'handover' || f.type === 'reset') read()
    })
    return () => {
      window.clearInterval(tick)
      off()
    }
  }, [read])

  const rows = shownHandovers(list, now, dismissed)
  if (rows.length === 0) return null

  const dismiss = (id: number) => {
    const next = [...dismissed, id].slice(-50)
    setDismissed(next)
    try { localStorage.setItem(DISMISSED_KEY, JSON.stringify(next)) } catch { /* this page only */ }
  }

  return (
    <div
      data-testid="handover-status"
      aria-label="What became of your hand-overs"
      className="pointer-events-auto fixed right-3 top-[max(12px,env(safe-area-inset-top))] z-40 hidden w-[420px] max-w-[calc(100vw-24px)] gap-1.5 rounded-[12px] border border-[var(--app-hairline-strong)] bg-panel px-3 py-2 text-[12.5px] text-fg shadow-[0_12px_32px_-16px_rgba(0,0,0,0.45)] sm:grid"
    >
      {rows.map((h) => (
        <div key={h.id} data-handover-status={h.id} className="flex min-w-0 items-start gap-2">
          <div className="min-w-0 flex-1">
            <p className="truncate text-fg-muted">
              <span className="text-fg-faint">#{h.id}</span>{' '}
              <span className="font-medium">{h.from_name}</span>{' → '}<span className="font-medium">{h.to_name}</span>
            </p>
            <p data-handover-progress className={h.status === 'failed' ? 'text-danger' : 'text-fg'} title={h.outcome || undefined}>
              {handoverProgress(h)}
            </p>
          </div>
          <button
            type="button"
            onClick={() => dismiss(h.id)}
            aria-label={`Hide hand-over ${h.id}`}
            className="rounded-[6px] px-1.5 text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg"
          >
            ×
          </button>
        </div>
      ))}
    </div>
  )
}
