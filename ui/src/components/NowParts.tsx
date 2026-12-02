/**
 * Small pieces the cockpit and its Codex batch rows (CodexBatch) both draw:
 * a disclosure's chevron and a segmented choice. Kept apart from Cockpit so a
 * part of Now can use them without importing the cockpit itself.
 */
import type { ReactNode } from 'react'

/**
 * A disclosure's mark: pointing right when closed, down when open. `head` is
 * an inspector block's fold (its section heading): 14px in the full text
 * colour, so whether a block is open or folded reads at a glance (owner,
 * 2026-12-02, translated: "I must always see whether it is open or
 * folded"). Rows inside a block keep the quieter 12px mark.
 */
export function Chevron({ open, head }: { open: boolean; head?: boolean }) {
  const px = head ? 14 : 12
  return (
    <svg aria-hidden width={px} height={px} viewBox="0 0 12 12" data-chevron={open ? 'down' : 'right'}
      className={`shrink-0 ${head ? 'text-fg' : 'text-fg-muted'} transition-transform duration-150 motion-reduce:transition-none ${open ? 'rotate-90' : ''}`}>
      <path d="M4.5 2.5L8 6l-3.5 3.5" fill="none" stroke="currentColor" strokeWidth={head ? 1.8 : 1.6} strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

/**
 * A small segmented choice: toggle buttons in one hairline frame, the picked
 * one filled. An option's third field names it on hover, and for a screen
 * reader when its face is not a word — or, with `spoken`, always: a short
 * face (*all*, *7d*) is read by its full name.
 */
export function Segmented<T extends string>({ label, value, options, onPick, spoken, dense }: { label: string; value: T; options: readonly (readonly [T, ReactNode, string?])[]; onPick: (v: T) => void; spoken?: boolean; dense?: boolean }) {
  return (
    <div role="group" aria-label={label} className="flex shrink-0 items-center rounded-[6px] border border-[var(--app-hairline)] p-px">
      {options.map(([id, name, title]) => (
        <button key={id} type="button" aria-pressed={id === value} onClick={() => onPick(id)}
          aria-label={typeof name === 'string' && !spoken ? undefined : title} title={title}
          className={`grid h-[18px] place-items-center rounded-[5px] px-1.5 text-[11px] leading-[16px] ${dense ? '@max-[300px]:px-1' : ''} outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] ${id === value ? 'bg-panel-2 font-medium text-fg' : 'text-fg-muted hover:text-fg'}`}>
          {name}
        </button>
      ))}
    </div>
  )
}
