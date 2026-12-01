/**
 * A sheet: the app's modal, dropped from the top of the window as a macOS
 * sheet is. The × in its corner, Escape or a click outside closes it
 * (components/Dialog.tsx, shared with every other dialog); focus returns to
 * whatever had it before, so closing a sheet hands the keyboard back to the
 * terminal.
 */
import { useEffect, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { CloseButton, useBackdropClose, useEscapeToClose } from './Dialog'

const SHEET_TOP = 'min(10vh, 64px)'

export function Sheet({
  title,
  onClose,
  children,
  footer,
  width = 520,
  label,
  closeKeyHint,
}: {
  title?: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  width?: number
  label: string
  /**
   * The key that closes the sheet, drawn as a chip just left of the × (the
   * close-agent question's Esc). A sheet without a title then leaves its
   * first row `SHEET_CLOSE_KEY_ROOM`, not `SHEET_CLOSE_ROOM`.
   */
  closeKeyHint?: string
}) {
  const panel = useRef<HTMLDivElement>(null)
  // Escape and the backdrop read the latest onClose (components/Dialog.tsx),
  // so the focus effect below depends on nothing. Callers pass an inline
  // arrow, so it is a new function on every render of theirs — and the app
  // shell re-renders on every poll and live event. While it was this effect's
  // dependency, each of those re-ran the effect: the cleanup handed focus back
  // to whatever had it before the sheet, and the set-up then focused the
  // sheet's first field. Someone typing the first message found the caret in
  // Project a moment later (owner, 2026-10-09: "focus sometimes jumps
  // between fields"). Focus moves on open and on close, never in between.
  useEscapeToClose(onClose)
  const backdrop = useBackdropClose(onClose)
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null
    // Focus the first field unless something inside already took it. Never
    // the ×: Enter on an opened sheet must not close it.
    if (!panel.current?.contains(document.activeElement)) {
      panel.current?.querySelector<HTMLElement>('[autofocus], input, textarea, select, button:not([data-dialog-close])')?.focus()
    }
    return () => {
      before?.focus?.()
    }
  }, [])
  // On document.body, as every dialog's backdrop is (components/Dialog.tsx).
  // The top gap and the height leave a short window most of its height: at
  // 10vh down and 78vh tall, New agent's First message sat under the footer
  // in a 690px window (owner, 2026-10-19).
  return createPortal(
    <div data-dialog-backdrop="" className="fixed inset-0 z-40 flex items-start justify-center bg-black/25 px-4" style={{ paddingTop: SHEET_TOP }} {...backdrop}>
      <div
        ref={panel}
        role="dialog"
        aria-modal="true"
        aria-label={label}
        style={{ maxWidth: width, maxHeight: `calc(100vh - ${SHEET_TOP} - 16px)` }}
        className="app-fade-in relative flex w-full flex-col overflow-hidden rounded-[12px] border border-[var(--app-hairline-strong)] bg-panel shadow-[0_24px_64px_-20px_rgba(0,0,0,0.55)]"
      >
        {title ? (
          <div className="flex shrink-0 items-center gap-3 border-b border-[var(--app-hairline)] py-2 pl-5 pr-2.5">
            <h2 className="min-w-0 flex-1 truncate text-[14px] font-semibold tracking-[-0.01em] text-fg">{title}</h2>
            {closeKeyHint && <KeyChip>{closeKeyHint}</KeyChip>}
            <CloseButton onClick={onClose} title={closeKeyHint ? `Close (${closeKeyHint})` : undefined} />
          </div>
        ) : closeKeyHint ? (
          <div className="absolute right-2.5 top-2.5 z-10 flex items-center gap-1.5" data-sheet-close-key>
            <KeyChip>{closeKeyHint}</KeyChip>
            <CloseButton onClick={onClose} title={`Close (${closeKeyHint})`} />
          </div>
        ) : (
          // A sheet without a title (the palette, the file picker, a
          // question) keeps the × in the same corner, over its first row;
          // that row leaves room for it (`SHEET_CLOSE_ROOM`).
          <CloseButton onClick={onClose} className="absolute right-2.5 top-2.5 z-10" />
        )}
        {/* Scrolls down, never sideways. overflow-y alone makes x `auto`
          * too, and a dropdown reaching past the right edge, with a
          * scrollIntoView inside it, slid New agent's whole body left
          * (owner, 2026-11-26). Hidden still yields to a script, so a
          * sideways scroll is also put back at once. */}
        <div
          className="app-scroll min-h-0 flex-1 overflow-y-auto overflow-x-hidden"
          onScroll={(e) => { if (e.currentTarget.scrollLeft !== 0) e.currentTarget.scrollLeft = 0 }}
        >
          {children}
        </div>
        {footer && <div className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-[var(--app-hairline)] px-5 py-3">{footer}</div>}
      </div>
    </div>,
    document.body,
  )
}

/** Right padding for the first row of a sheet without a title, clear of its ×. */
export const SHEET_CLOSE_ROOM = 'pr-12'
/** The same with a `closeKeyHint` chip beside the × (44px wide on a phone). */
export const SHEET_CLOSE_KEY_ROOM = 'pr-[96px] max-sm:pr-[110px]'

/** The sheet's buttons: one primary, the rest quiet. `keyHint` is the key
 * that presses it, shown on the button as a chip big enough to read (owner,
 * 2026-10-10: "the combos are too small, both need to be visible"). The
 * accessible name stays the label; pass aria-keyshortcuts for the key. */
export function SheetButton({ primary, danger, keyHint, children, ...rest }: { primary?: boolean; danger?: boolean; keyHint?: string; children: ReactNode } & React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      {...rest}
      className={`inline-flex h-[34px] shrink-0 items-center gap-2 whitespace-nowrap rounded-[7px] px-4 text-[14px] font-medium disabled:opacity-50 ${
        danger ? 'bg-danger text-on-danger hover:brightness-110'
          : primary ? 'bg-accent text-panel hover:brightness-110' : 'border border-[var(--app-hairline-strong)] text-fg hover:bg-[var(--app-row-hover)]'
      }`}
    >
      {children}
      {keyHint && <KeyChip primary={primary} danger={danger}>{keyHint}</KeyChip>}
    </button>
  )
}

/** A key on a button: bordered, full contrast, the label's own colour. */
export function KeyChip({ primary, danger, children }: { primary?: boolean; danger?: boolean; children: ReactNode }) {
  return (
    <kbd
      aria-hidden="true"
      data-key-chip
      className={`rounded-[5px] border px-2 py-px font-sans text-[15px] font-semibold leading-[20px] tracking-[0.04em] ${
        danger ? 'border-on-danger/45 bg-on-danger/10 text-on-danger'
          : primary ? 'border-transparent bg-panel text-accent' : 'border-fg/35 bg-fg/10 text-fg'
      }`}
    >
      {children}
    </kbd>
  )
}

/** A labelled field inside a sheet. `action` is a quiet link at the right
 *  end of the label row (New agent's *From an issue or PR…*), so it takes no
 *  row of its own. It sits outside the <label>, so its words are not part of
 *  the field's name, and it comes after the field in Tab order. */
export function SheetField({ label, hint, action, children }: { label: string; hint?: ReactNode; action?: ReactNode; children: ReactNode }) {
  const field = (
    <label className="grid min-w-0 gap-1.5">
      <span className="flex items-baseline gap-2 text-[13px] font-medium text-fg-muted">
        {label}
        {hint && <span className="font-normal text-fg-faint">{hint}</span>}
      </span>
      {children}
    </label>
  )
  if (!action) return field
  return (
    <div className="relative grid min-w-0">
      {field}
      <span className="absolute right-0 top-0 max-w-[60%] truncate text-[13px]">{action}</span>
    </div>
  )
}
