/**
 * Caprock Mail is an app of its own, on the same local daemon (ADR-057,
 * amended 2026-12-10: the owner took Mail out of Caprock's window). Caprock
 * keeps one quiet way to it — Settings' *Open Caprock Mail* — and a `#/mail`
 * link (the morning summary's *Open mail*, an old bookmark) leads here too.
 *
 * In the desktop app, in order: the installed Caprock Mail preview (macOS,
 * app/mail-mac), else a second native window of the app on `/?mail=1`, else
 * — an older shell without the commands — `/?mail=1` in the system browser.
 * In a browser: `/?mail=1` in a browser window of its own.
 */
import { isTauri, MAIL_QUERY } from './appmode'
import { openExternal } from './nudges'
import { shell } from './shell'

/** Mail alone on this daemon (`ui/src/screens/mail/MailApp.tsx`). */
export function mailWindowURL(origin: string = location.origin): string {
  return `${origin}/?${MAIL_QUERY}=1`
}

/**
 * The desktop app's own ways: true when Mail was shown in the preview app or
 * the app's Mail window, false when neither is there (not in the app, or a
 * shell without the commands).
 */
export async function openMailOutside(): Promise<boolean> {
  if (!isTauri()) return false
  try {
    if (await shell.openMailApp()) return true
  } catch { /* an older shell: no such command */ }
  try {
    if (await shell.openMailWindow()) return true
  } catch { /* an older shell: no such command */ }
  return false
}

/** The browser's window name, so a second click brings the same window up. */
export const MAIL_WINDOW_NAME = 'caprock-mail'

/** In a browser: Mail alone in a window of its own, reused when already open; false when the browser blocked it. */
export function openMailBrowserWindow(): boolean {
  const w = window.open(mailWindowURL(), MAIL_WINDOW_NAME, 'popup,width=1100,height=720')
  w?.focus()
  return !!w
}

/** Opens Caprock Mail, never inside Caprock's window: the app's own ways first, else Mail alone in a window. */
export async function openCaprockMail(): Promise<void> {
  if (isTauri()) {
    if (await openMailOutside()) return
    openExternal(mailWindowURL())
    return
  }
  openMailBrowserWindow()
}
