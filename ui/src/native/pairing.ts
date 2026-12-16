/**
 * A pairing link, from the camera, pasted, or the link iOS opened the app
 * with (the computer's QR read by the iPhone's own Camera app), handed to the
 * phone's page as if it had been opened with it: remote/boot.ts's prepare()
 * reads it on the reload, stores the machine and sends the code to the
 * pairing screen. Pure but for the navigation, so the tests can read it.
 */
import { parsePairLink, parseSessionLink } from '@/remote/boot'
import { reloadAt } from '@/lib/reloadat'

/** The `#/pair?…` part of whatever the code or the paste held, or '' when it is not a Caprock pairing link. */
export function pairHash(raw: string): string {
  const t = raw.trim()
  const hash = t.includes('#') ? t.slice(t.indexOf('#')) : ''
  return hash && parsePairLink(hash) ? hash : ''
}

/** The `#/session/…?machine=…` part of a session link (`caprock new`), or '' when it is not one. */
export function sessionHash(raw: string): string {
  const t = raw.trim()
  const hash = t.includes('#') ? t.slice(t.indexOf('#')) : ''
  return hash && parseSessionLink(hash) ? hash : ''
}

export const NOT_A_LINK = 'That is not a Caprock pairing link. On your computer: Caprock → Settings → Devices → Use on your phone → Connect a phone, then scan its code or tap Copy link.'

type Hist = Pick<History, 'replaceState'>

/**
 * Opens the link in this page; false (and nothing happens) when it is not one.
 * Through reloadAt (lib/reloadat): location.replace lost the link in the iOS
 * app, so a scanned code did nothing.
 */
export function openPairLink(raw: string, loc: Location = window.location, hist: Hist = window.history): boolean {
  const hash = pairHash(raw)
  if (!hash) return false
  reloadAt(hash, loc, hist)
  return true
}

/** The demo's flag (sessionStorage): the demo lasts until it is left or the app is closed. */
export const DEMO_KEY = 'caprock.ios.demo'
/** The last link the app was opened with (sessionStorage), so a reload does not open it again. */
export const OPENED_KEY = 'caprock.ios.opened'

type Store = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>

function session(): Store | null {
  try {
    return window.sessionStorage
  } catch {
    return null
  }
}

/**
 * A link iOS opened the app with, as a universal link (ADR-083):
 * - **a pairing link** — the QR scanned by the iPhone's Camera app opens
 *   https://m.caprock.dev/#/pair?… here. It goes through openPairLink, the
 *   path the in-app scanner's code takes, so the two behave the same.
 * - **a session link** — https://m.caprock.dev/#/session/<id>?machine=…, which
 *   `caprock new` prints and the owner taps in Slack or Mail. The page reloads
 *   at it and remote/boot.ts's prepare() selects that machine and opens the
 *   session, or says the phone is not paired with it.
 * Each link opens once: iOS keeps the launch link for the life of the app,
 * and opening reloads the page. A link opened during the demo leaves it, as
 * pairing does. False when the link is neither or was opened already.
 */
export function openOpenedLink(url: string, loc: Location = window.location, store: Store | null = session(), hist: Hist = window.history): boolean {
  const pair = pairHash(url)
  const sess = pair ? '' : sessionHash(url)
  if (!pair && !sess) return false
  try {
    if (store?.getItem(OPENED_KEY) === url) return false
    store?.setItem(OPENED_KEY, url)
    store?.removeItem(DEMO_KEY)
  } catch { /* storage refused: open it anyway */ }
  if (pair) return openPairLink(url, loc, hist)
  reloadAt(sess, loc, hist)
  return true
}
