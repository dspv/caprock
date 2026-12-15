/**
 * "Open Add a computer": the sidebar's + beside Computers (and its *Add a
 * computer* row with none linked) asks Settings → Computers to open its
 * Add a computer panel. Settings may not be drawn yet when asked, so the ask
 * is kept until Computers takes it, and said as an event for one already on
 * screen.
 */
const EVENT = 'caprock:add-computer'

let pending = false

/** Ask Settings → Computers to open Add a computer. */
export function requestAddComputer(): void {
  pending = true
  if (typeof window !== 'undefined') window.dispatchEvent(new Event(EVENT))
}

/** Whether an ask waits, without spending it (a state initializer may run twice). */
export function addComputerAsked(): boolean {
  return pending
}

/** True once per ask: Computers opens the panel and the ask is spent. */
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
