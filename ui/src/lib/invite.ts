/**
 * "Send Caprock to a colleague" (.ai/04-ui.md § Settings → About this
 * install, § The share sheet): one link and one line, kept here so Settings
 * and the share sheet say the same thing.
 *
 * The link carries `ref=invite` and nothing else: no name, no id, nothing
 * that says who sent it. Caprock itself sends nothing — the words go on the
 * clipboard, or to the operating system's own share menu, and the person
 * sends them (rule 4).
 */
import { copyText } from '@/lib/mdreader'
import { notePrompt } from '@/lib/prompts'

/** Where the colleague lands; `ref=invite` is the only attribution. */
export const INVITE_URL = 'https://caprock.dev/?ref=invite'

/** The words before the link. */
export const INVITE_LINE = 'I use Caprock to see what my coding agents do and what they cost, on my own machine. It\'s free:'

/** What is copied or shared: the line with the full link. */
export const INVITE_MESSAGE = `${INVITE_LINE} ${INVITE_URL}`

/** The link as the screen shows it, without its scheme. */
export const INVITE_SHORT_URL = INVITE_URL.replace(/^https:\/\//, '')

/** What the screen shows of the message. */
export const INVITE_SHOWN = `${INVITE_LINE} ${INVITE_SHORT_URL}`

/**
 * Whether this browser has the operating system's share menu for words
 * (`navigator.share`). WebKit has it (Safari, the macOS app); where it does
 * not, only Copy is offered.
 */
export function canShareText(): boolean {
  try {
    if (typeof navigator === 'undefined' || typeof navigator.share !== 'function') return false
    return typeof navigator.canShare !== 'function' || navigator.canShare({ text: INVITE_MESSAGE })
  } catch {
    return false
  }
}

/**
 * `invite-used` is kept here only: it lets the team question be asked once
 * (lib/offer.ts). Noted, not an answer: sending Caprock to a colleague answers
 * no strip, so it starts no "one strip a day" pause (lib/nudges.ts).
 */
function noteInvite() {
  notePrompt('invite-used', Date.now())
}

/** The message on the clipboard; false when the page may not write it. */
export async function copyInvite(): Promise<boolean> {
  const ok = await copyText(INVITE_MESSAGE)
  if (ok) noteInvite()
  return ok
}

/**
 * The message to the share menu, the text alone: the link is in it, and an
 * app given `{text, url}` can show the link twice. `'shared'`, `'cancelled'`
 * (the person closed the menu) or `'failed'`.
 */
export async function shareInvite(): Promise<'shared' | 'cancelled' | 'failed'> {
  try {
    await navigator.share({ text: INVITE_MESSAGE })
    noteInvite()
    return 'shared'
  } catch (e) {
    return (e as Error)?.name === 'AbortError' ? 'cancelled' : 'failed'
  }
}
