/**
 * The app mode: the terminal-first workspace the desktop app loads (WP-04).
 *
 * The same `ui/` serves three layouts — browser, app, phone — switched on by
 * detection, never forked (ADR-038). The app is on when the page is opened at
 * `#/app`, with `?app=1`, or inside the Tauri shell. Once on, it stays on for
 * the life of the page and the tab: the dashboard screens are hash routes
 * (`#/cost`, `#/session/…`) opened inside the app, and following one of those
 * links must not drop the reader out of the workspace.
 */

/** The hash route of the workspace. The Tauri shell loads `<daemon>/#/app`. */
export const APP_ROUTE = '#/app'

/** The menu bar popover's route (macOS): the shell loads `<daemon>/?app=1#/tray` in its own small window. */
export const TRAY_ROUTE = '#/tray'

/** Whether this page is the menu bar popover rather than the workspace. */
export function isTrayRoute(hash: string = typeof location === 'undefined' ? '' : location.hash): boolean {
  return hash === TRAY_ROUTE || hash.startsWith(`${TRAY_ROUTE}?`)
}

/**
 * The query flag of Mail on its own: `<daemon>/?mail=1` is the inbox and
 * nothing else, no sidebar or tabs. The Mac preview of Caprock Mail
 * (app/mail-mac) loads it.
 */
export const MAIL_QUERY = 'mail'

/** Whether this page is Mail on its own rather than Caprock. */
export function isMailApp(search: string = typeof location === 'undefined' ? '' : location.search): boolean {
  const flag = new URLSearchParams(search).get(MAIL_QUERY)
  return flag === '1' || flag === 'true'
}

/** The query flag that turns the app mode on for any route. */
export const APP_QUERY = 'app'

const LATCH_KEY = 'caprock.app.mode'

/** Whether the page runs inside the Tauri shell. */
export function isTauri(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
}

/**
 * The window that holds the shell's bridge: this one, or the app's window
 * around it when this page is a frame of it (another computer's session,
 * lib/machinepage). Tauri means the bridge for the window alone, and only
 * macOS holds to it: on Windows the frame gets a copy. So a frame always asks
 * the window around it, the same way on every system.
 * Null outside the app, and in a frame of somebody else's page.
 */
export function shellWindow(w: Window | undefined = typeof window === 'undefined' ? undefined : window): Window | null {
  if (!w) return null
  try {
    if (w.parent !== w && w.parent.location.origin === w.location.origin && '__TAURI_INTERNALS__' in w.parent) return w.parent
  } catch { /* another site's page around this one */ }
  return '__TAURI_INTERNALS__' in w ? w : null
}

/** Whether a location asks for the app, read from its hash and query alone. */
export function asksForApp(hash: string, search: string): boolean {
  if (hash === APP_ROUTE || hash.startsWith(`${APP_ROUTE}/`) || hash.startsWith(`${APP_ROUTE}?`)) return true
  const flag = new URLSearchParams(search).get(APP_QUERY)
  return flag === '1' || flag === 'true'
}

/** Whether this page shows the app workspace rather than the dashboard. */
export function isAppMode(): boolean {
  if (typeof window === 'undefined') return false
  // Another computer's session in a frame of the app (screens/MachinePage,
  // ADR-067): drawn as an app tab (`as=tab`, components/MachineTab.tsx), it
  // is the app's; otherwise the dashboard's Session view, whatever the
  // window around it. Never latched: the frame is not the window.
  const q = new URLSearchParams(location.search)
  if (q.has('machine')) return q.get('as') === 'tab'
  if (isTauri() || asksForApp(location.hash, location.search)) {
    try { sessionStorage.setItem(LATCH_KEY, '1') } catch { /* private mode: the URL still says so */ }
    return true
  }
  try {
    return sessionStorage.getItem(LATCH_KEY) === '1'
  } catch {
    return false
  }
}

/** Whether the hash shows the workspace (as opposed to a dashboard screen inside the app). */
export function isWorkspaceHash(hash: string): boolean {
  // No hash at all is the app opened bare (`/?app=1`): the workspace. `#/` is
  // the Now screen, a dashboard route like any other.
  if (hash === '' || hash === '#') return true
  return hash === APP_ROUTE || hash.startsWith(`${APP_ROUTE}/`) || hash.startsWith(`${APP_ROUTE}?`)
}

/** Whether the platform's app modifier is Cmd (macOS) rather than Ctrl+Shift. */
export function isMacPlatform(): boolean {
  if (typeof navigator === 'undefined') return false
  return /Mac|iP(hone|ad)/.test(navigator.platform || navigator.userAgent)
}
