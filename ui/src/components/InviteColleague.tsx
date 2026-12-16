/**
 * "Send Caprock to a colleague" (.ai/04-ui.md § Settings → About this
 * install, § The share sheet): a row in Settings and one in the share sheet.
 * The words and the link are lib/invite.ts's; nothing here talks to the
 * network — Copy puts the message on the clipboard, Share… hands it to the
 * operating system's share menu, and the person sends it.
 */
import { useEffect, useRef, useState } from 'react'
import { INVITE_LINE, INVITE_SHORT_URL, canShareText, copyInvite, shareInvite } from '@/lib/invite'

/** How long "Copied" stays on the button. */
const COPIED_MS = 2000

/** Copy, then say so on the button for a moment; a refused clipboard is said too. */
function useCopied() {
  const [state, setState] = useState<'' | 'copied' | 'refused'>('')
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => { if (timer.current) clearTimeout(timer.current) }, [])
  const copy = async () => {
    const ok = await copyInvite()
    setState(ok ? 'copied' : 'refused')
    if (timer.current) clearTimeout(timer.current)
    timer.current = setTimeout(() => setState(''), COPIED_MS)
  }
  return [state, copy] as const
}

/** The row in Settings → Updates & privacy → About this install. */
export function InviteSetting() {
  const [copied, copy] = useCopied()
  const native = canShareText()
  // The share menu failing for a reason other than being closed: copy instead.
  const share = async () => { if ((await shareInvite()) === 'failed') await copy() }
  const primary = 'h-[30px] rounded-[7px] bg-accent px-3 text-[12.5px] font-medium text-panel hover:brightness-110'
  const outline = 'h-[30px] rounded-[7px] border border-border-strong px-3 text-[12.5px] text-fg hover:bg-panel-2'
  return (
    <div data-invite-setting className="grid gap-1.5">
      <div className="font-semibold text-fg">Send Caprock to a colleague</div>
      {/* data-keep: the message and the hint are the row, not an explanation
        * that Settings folds away behind the section's ?. */}
      <p data-invite-message data-keep className="rounded-md border border-border bg-panel-2 px-3 py-2 text-[12.5px] text-fg-muted">
        {INVITE_LINE} <span className="whitespace-nowrap">{INVITE_SHORT_URL}</span>
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" onClick={() => void copy()} className={primary}>
          {copied === 'copied' ? 'Copied' : 'Copy link and message'}
        </button>
        {native && <button type="button" onClick={() => void share()} className={outline}>Share…</button>}
        <span role="status" aria-live="polite" className="text-[12px] text-fg-muted">
          {copied === 'refused' ? 'Copying was refused — select the message and copy it.' : ''}
        </span>
      </div>
      <p data-keep className="text-[12px] text-fg-faint">Copies to your clipboard. Caprock sends nothing.</p>
    </div>
  )
}

/**
 * The row under the share sheet's buttons: the system share menu where the
 * browser has one, else the clipboard — the same message as Settings.
 */
export function InviteSheetRow() {
  const [copied, copy] = useCopied()
  const native = canShareText()
  const send = async () => {
    if (!native) return copy()
    if ((await shareInvite()) === 'failed') await copy()
  }
  return (
    <div data-share-invite className="mt-3 flex flex-wrap items-center gap-2 border-t border-dashed border-border pt-3">
      <span className="text-[12px] text-fg-muted">Know someone who runs agents?</span>
      <button type="button" onClick={() => void send()}
        className="inline-flex items-center rounded-md border border-border px-3 py-1.5 text-[13px] text-fg transition-colors hover:border-border-strong hover:bg-panel-2"
        title={native ? 'Opens your share menu with a line about Caprock and a link to caprock.dev' : 'Copies a line about Caprock and a link to caprock.dev to your clipboard'}>
        {copied === 'copied' ? 'Copied' : 'Send Caprock to a colleague'}
      </button>
      <span role="status" aria-live="polite" className="text-[12px] text-fg-muted">
        {copied === 'copied' ? 'Paste it to them anywhere. Caprock sends nothing.' : copied === 'refused' ? 'Copying was refused.' : ''}
      </span>
    </div>
  )
}
