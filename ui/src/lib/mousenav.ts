/**
 * A mouse's side buttons (Back = button 3, Forward = button 4) do nothing in
 * the desktop app. The app routes by the URL hash, so a stray Back took the
 * window to whatever screen came before — the Pipeline, the Dashboard, another
 * session — while the user was reading a tab (owner, 2026-12-07, translated:
 * "it should do nothing, I'd say"). A browser tab keeps its Back and Forward.
 */

/** Whether a mouse event comes from a side button: Back (3) or Forward (4). */
export function isSideButton(e: Pick<MouseEvent, 'button'>): boolean {
  return e.button === 3 || e.button === 4
}

/** Swallows the side buttons on `target`; returns the undo. */
export function blockSideButtons(target: Pick<Window, 'addEventListener' | 'removeEventListener'> = window): () => void {
  const swallow = (e: Event) => {
    if (!isSideButton(e as MouseEvent)) return
    e.preventDefault()
    e.stopPropagation()
  }
  const kinds = ['mousedown', 'mouseup', 'auxclick', 'pointerdown', 'pointerup'] as const
  for (const k of kinds) target.addEventListener(k, swallow, true)
  return () => {
    for (const k of kinds) target.removeEventListener(k, swallow, true)
  }
}
