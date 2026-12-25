/**
 * An approved hand-over that did not reach its session (ADR-127, amended
 * 2026-12-25; .ai/04-ui.md § Hand-overs). One that arrives says nothing: the
 * card that told every step — approved, delivered, taken on, finished — came
 * over the tabs with each hand-over, asking nothing of the user (owner,
 * translated: "this bar is getting on my nerves"). The asking session still
 * hears each step from Caprock, and `hand_over_status` answers for any.
 *
 * A failure needs the user, so its row stays until its × is pressed
 * (remembered on this screen) or a day after the approval. With no card
 * waiting, HandOverAsks shows this in its place. Re-read on every `handover`
 * frame.
 *
 * Kept off the phone (from 640px up only): the phone's own screens place
 * their sheets at the bottom, and the asking session already hears of it.
 */
import { useCallback, useEffect, useState } from 'react'
import { api, type Handover } from '@/lib/api'
import { live } from '@/lib/live'

/** How long after its approval a hand-over that failed is still told. */
export const FAILED_SHOWN_MS = 24 * 60 * 60 * 1000
const DISMISSED_KEY = 'caprock.handover-status.dismissed'
const MAX_ROWS = 3

/** The hand-overs to tell at now: approved within the day, not delivered, not dismissed; newest first. */
export function failedHandovers(list: Handover[], now: number, dismissed: number[]): Handover[] {
  return list
    .filter((h) => h.status === 'failed' && !!h.decided_at && now - h.decided_at < FAILED_SHOWN_MS)
    .filter((h) => !dismissed.includes(h.id))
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
    return live.onFrame((f) => {
      if (f.type === 'handover' || f.type === 'reset') read()
    })
  }, [read])

  const rows = failedHandovers(list, now, dismissed)
  if (rows.length === 0) return null

  const dismiss = (id: number) => {
    const next = [...dismissed, id].slice(-50)
    setDismissed(next)
    try { localStorage.setItem(DISMISSED_KEY, JSON.stringify(next)) } catch { /* this page only */ }
  }

  return (
    <div
      data-testid="handover-status"
      role="status"
      aria-label="Hand-overs that were not delivered"
      className="app-fade-in pointer-events-auto fixed right-3 top-[max(12px,env(safe-area-inset-top))] z-40 hidden w-[420px] max-w-[calc(100vw-24px)] gap-1.5 overflow-hidden rounded-[12px] border border-[var(--app-hairline-strong)] bg-panel px-3 pb-2.5 pt-2 text-[12.5px] text-fg shadow-[0_12px_32px_-16px_rgba(0,0,0,0.45)] sm:grid"
    >
      {rows.map((h) => (
        <div key={h.id} data-handover-status={h.id} className="flex min-w-0 items-start gap-2">
          <div className="min-w-0 flex-1">
            <p className="truncate text-fg-muted">
              <span className="text-fg-faint">#{h.id}</span>{' '}
              <span className="font-medium">{h.from_name}</span>{' → '}<span className="font-medium">{h.to_name}</span>
            </p>
            <p className="text-danger">{h.note ? `Not delivered: ${h.note}` : 'Not delivered'}</p>
          </div>
          <button
            type="button"
            onClick={() => dismiss(h.id)}
            aria-label={`Hide hand-over ${h.id}`}
            title="Hide"
            className="rounded-[6px] px-1.5 text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg"
          >
            ×
          </button>
        </div>
      ))}
    </div>
  )
}
