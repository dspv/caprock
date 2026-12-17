/**
 * "Open Connect a computer": the sidebar's + beside Computers (and its
 * *Connect a computer* row with none linked) asks Settings → Devices → Computers to
 * open its Connect screen (components/ConnectComputer.tsx, ADR-108 amended
 * 2026-12-16). Settings may not be drawn yet when asked, so the ask is kept
 * until Computers takes it, and said as an event for one already on screen.
 */
const EVENT = 'caprock:add-computer'

/**
 * The element id of the Connect screen's row in Computers: a link that lands
 * on Computers with an ask waiting scrolls to it, not to the section's top,
 * so the code is in view even in the app's smallest window.
 */
export const CONNECT_ROW_ID = 'settings-computers-connect'

let pending = false

/** Ask Settings → Devices → Computers to open Connect a computer. */
export function requestAddComputer(): void {
  pending = true
  if (typeof window !== 'undefined') window.dispatchEvent(new Event(EVENT))
}

/** Whether an ask waits, without spending it (a state initializer may run twice). */
export function addComputerAsked(): boolean {
  return pending
}

/** True once per ask: Computers opens the screen and the ask is spent. */
export function takeAddComputer(): boolean {
  const was = pending
  pending = false
  return was
}

/** Calls fn on each ask while mounted; returns the unsubscribe. */
export function onAddComputer(fn: () => void): () => void {
  window.addEventListener(EVENT, fn)
  return () => window.removeEventListener(EVENT, fn)
}
