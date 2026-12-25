/**
 * The ring that says when something closes by itself: a × inside a circle
 * that empties as the time runs out (.ai/04-ui.md § Hand-overs, § the
 * *Updated to X* line). One drawing for every note that hides on a timer, so
 * a person learns it once (owner, 2026-12-25, translated: "it needs our
 * standard round indicator, so I see when what closes").
 */
import { useEffect, useState } from 'react'

/** How often the ring moves. */
export const RING_STEP_MS = 100

/**
 * Milliseconds left of `ms`, counting down while `run` and while the page is
 * visible; a new `key` starts it over.
 */
export function useCountdown(ms: number, key: string, run: boolean): number {
  const [state, setState] = useState({ key, left: ms })
  // Another key is another count: full at once, not one step late.
  if (state.key !== key) setState({ key, left: ms })
  const left = state.key === key ? state.left : ms
  const over = left <= 0
  useEffect(() => {
    if (!run || over) return
    // By the clock, not by ticks: a busy page runs an interval late.
    let last = Date.now()
    const t = window.setInterval(() => {
      const now = Date.now()
      const gone = Math.max(0, now - last)
      last = now
      if (document.hidden) return
      setState((s) => ({ ...s, left: Math.max(0, s.left - gone) }))
    }, RING_STEP_MS)
    return () => window.clearInterval(t)
  }, [run, over, key])
  return left
}

/** The × in its ring; `left` is the share of the time still to go, 0 to 1. */
export function CloseRing({ left }: { left: number }) {
  const r = 9
  const len = 2 * Math.PI * r
  // One drawing, so the cross sits at the ring's centre on every OS and font.
  return (
    <svg aria-hidden data-note-ring viewBox="0 0 24 24" className="size-6">
      <circle cx="12" cy="12" r={r} fill="none" stroke="var(--app-hairline-strong)" strokeWidth="1.5" />
      <circle cx="12" cy="12" r={r} fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round"
        transform="rotate(-90 12 12)" strokeDasharray={len} strokeDashoffset={len * (1 - left)}
        style={{ transition: `stroke-dashoffset ${RING_STEP_MS}ms linear` }} />
      <path d="M9.25 9.25l5.5 5.5M14.75 9.25l-5.5 5.5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
    </svg>
  )
}
