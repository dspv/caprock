/**
 * A sidebar row's phase as a 14px sign instead of a word (owner, 2026-12-09,
 * translated: "the status words eat a lot of room; I'd like more of the
 * session's name — replace them with an indicator, a green check, something
 * for idle, and so on"; variant A of the compared mockups): a spinning ring
 * working, a check done, a grey point idle, an amber "!" needs you, a red ×
 * failed. Shape and colour both carry the phase, so it reads without colour
 * too. The word stays for screen readers (sr-only) and, with any detail, in
 * the tooltip. Colours in design/tokens.css `.app-sign`.
 */
import type { Phase } from '@/lib/phase'

export function PhaseSign({ phase, word, tip, ...data }: { phase: Phase; word: string; tip?: string } & Record<`data-${string}`, string>) {
  return (
    <span {...data} className="inline-flex shrink-0" title={tip ?? word}>
      <svg data-phase-sign={phase} data-phase={phase} aria-hidden viewBox="0 0 14 14" width={14} height={14}
        className={`app-sign ${phase === 'working' ? 'app-sign-spin' : ''}`}>
        {phase === 'working' && <>
          <circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" strokeOpacity=".25" strokeWidth="1.8" />
          <path d="M7 2a5 5 0 0 1 5 5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
        </>}
        {phase === 'done' && <path d="M3 7.3l2.6 2.6L11 4.4" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" />}
        {phase === 'idle' && <circle cx="7" cy="7" r="2.4" fill="currentColor" />}
        {phase === 'needs-you' && <>
          <circle cx="7" cy="7" r="5.5" fill="currentColor" />
          <path d="M7 4v3.4" stroke="var(--color-bg)" strokeWidth="1.7" strokeLinecap="round" />
          <circle cx="7" cy="9.8" r=".95" fill="var(--color-bg)" />
        </>}
        {phase === 'failed' && <path d="M4 4l6 6M10 4l-6 6" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" />}
      </svg>
      <span className="sr-only">{word}</span>
    </span>
  )
}
