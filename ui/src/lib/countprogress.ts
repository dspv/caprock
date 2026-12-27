/**
 * How far a card's count is, in words and as a share for the bar
 * (GET /v1/week/progress). The daemon counts the tool calls it has read, which
 * is nearly all of a long wait; the time left is that rate carried on, said
 * only once enough was read for it to mean something.
 */
import type { WeekProgress } from './api'

const whole = new Intl.NumberFormat('en-US')

/** The share read before a time left is said, and how long the count must have run. */
const ETA_SHARE = 0.05
const ETA_AFTER_MS = 1000

export interface CountWords {
  /** 0 to 1, or undefined while the size of the work is not known. */
  share?: number
  /** What is being done now. */
  step: string
  /** "about 4 s left", when it can be said. */
  left?: string
}

export function countWords(p: WeekProgress | undefined): CountWords {
  if (!p?.counting) return { step: 'Reading what your agents ran…' }
  if (p.total <= 0) return { step: 'Opening your history…' }
  if (p.done >= p.total) return { share: 1, step: 'Adding it up…' }
  const share = p.done / p.total
  const step = `${whole.format(p.done)} of ${whole.format(p.total)} agent calls read`
  if (share < ETA_SHARE || p.elapsed_ms < ETA_AFTER_MS) return { share, step }
  return { share, step, left: leftWords((p.elapsed_ms * (1 - share)) / share) }
}

/** "about 4 s left", "about 2 min left"; never zero while there is work. */
export function leftWords(ms: number): string {
  const s = Math.max(1, Math.ceil(ms / 1000))
  return s < 90 ? `about ${s} s left` : `about ${Math.round(s / 60)} min left`
}
