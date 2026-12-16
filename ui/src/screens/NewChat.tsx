/**
 * A new chat before it starts (#/chats/new, .ai/04-ui.md § Chats): what the
 * phone home's New chat opens, as a messenger opens a new conversation
 * (owner, 2026-12-10, translated: "when opening a new chat there are
 * duplicate New chat buttons, and the input field is tiny and awkward ...
 * choosing the model before starting is not necessary if it can be chosen
 * once the chat screen is open").
 *
 * The bar has the way Home and the model chip, where the model is chosen; the
 * conversation is empty; the field at the bottom is the chat's own composer
 * (TerminalKeys, messenger). The first message starts the chat on the chosen
 * model, with what was attached, and opens it. There is no session yet, so
 * there are no raw keys; the + menu has Save to Inbox instead, which keeps
 * the words and files in the Inbox as the home's Save did.
 */
import { useRef, useState } from 'react'
import { errText } from '@/lib/api'
import { startChat } from '@/lib/chats'
import { isPhotoFile } from '@/lib/attach'
import { messageWith } from '@/lib/phonehome'
import { projectsApi } from '@/lib/projects'
import { href, navigate } from '@/lib/router'
import { useApi } from '@/lib/useApi'
import { useCanControl } from '@/lib/useCanControl'
import { touchScreen, useFillViewport, useNarrowScreen } from '@/lib/phone'
import { isNativeApp } from '@/native/platform'
import { ModelChip, useChatChoice } from '@/components/ChatStart'
import { ChevronIcon, InboxIcon } from '@/components/AppIcons'
import { TerminalKeys, type AttachIn } from '@/components/TerminalKeys'
import { pastedPaths, SaveSheet, type Picked } from '@/components/PhoneHome'

export function NewChatScreen() {
  const phone = useNarrowScreen()
  const canControl = useCanControl()
  const chat = useChatChoice()
  // In the iOS app the screen rides with the keyboard rather than jumping (lib/phone).
  const fill = useFillViewport<HTMLDivElement>(true, phone ? 0 : 12, phone && isNativeApp())
  const [voice] = useState(() => phone || touchScreen())
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  // The files picked, by the path Caprock saved each under: Save to Inbox
  // sends the files themselves, as the home's Save did.
  const picked = useRef(new Map<string, File>())
  // The attachments' paths, handed over just before the words (sendPaths).
  const pending = useRef<string[]>([])
  const fillIn = useRef<((text: string) => void) | null>(null)
  const attachIn = useRef<AttachIn | null>(null)
  const [save, setSave] = useState<null | { text: string; photos: Picked[] }>(null)
  // A new composer, empty, once its words were saved.
  const [round, setRound] = useState(0)

  /** Each file saved where the agent can read it; '' and the reason for one refused. */
  const attach = async (files: File[]): Promise<string[]> => {
    setError('')
    const out: string[] = []
    for (const f of files) {
      try {
        const [path = ''] = await pastedPaths([{ file: f, url: '' }])
        if (path) picked.current.set(path, f)
        out.push(path)
      } catch (e) {
        out.push('')
        setError(errText(e))
      }
    }
    return out
  }

  /**
   * Starts the chat on the chosen model with the message and opens it. Not
   * started, the words and the files go back into the field, with why.
   * Always "taken": the field never holds a second, failed copy.
   */
  const begin = async (text: string): Promise<boolean> => {
    const paths = pending.current
    pending.current = []
    setBusy(true)
    setError('')
    try {
      const id = await startChat(chat.choice, messageWith(text, paths))
      navigate({ name: 'chat', id })
    } catch (e) {
      setError(errText(e))
      if (text) fillIn.current?.(text)
      if (paths.length) void attachIn.current?.(paths)
      setBusy(false)
    }
    return true
  }

  const saveToInbox = (text: string, paths: readonly string[]) => {
    const photos = paths.flatMap((p) => {
      const file = picked.current.get(p)
      return file ? [{ file, url: isPhotoFile(file) ? URL.createObjectURL(file) : '' }] : []
    })
    setSave({ text, photos })
  }

  return (
    // Full-bleed on a phone, as a chat is (screens/Chat.tsx).
    <div className={`grid grid-cols-1 ${phone ? '-mx-3 -mt-[env(safe-area-inset-top)] w-[calc(100%+1.5rem)]' : 'mx-auto w-full max-w-[900px]'}`}>
      <div ref={fill} data-new-chat className={`flex min-h-0 flex-col overflow-hidden bg-panel ${phone ? '' : 'rounded-[12px] border border-border'}`}>
        <header className={`relative flex min-h-12 shrink-0 items-center justify-center border-b border-border px-14 ${phone ? 'pt-[env(safe-area-inset-top)]' : ''}`}>
          <a href={href(phone ? { name: 'now' } : { name: 'chats' })} aria-label={phone ? 'Home' : 'All chats'}
            className="absolute bottom-0.5 left-1.5 grid h-11 w-11 place-items-center rounded-full text-fg-muted no-underline hover:text-fg">
            <span className="rotate-180"><ChevronIcon size={18} /></span>
          </a>
          <ModelChip chat={chat} />
        </header>
        <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-1.5 px-6 text-center">
          {busy ? (
            <p role="status" className="text-[16px] text-fg-muted">Starting…</p>
          ) : (
            <>
              <h1 className="text-[24px] font-semibold leading-tight text-fg">What can I help with?</h1>
              <p className="text-[15px] text-fg-muted">{canControl ? 'Type or dictate' : 'This device can read Caprock, not start chats.'}</p>
            </>
          )}
        </div>
        {error && <p role="alert" className="shrink-0 px-3 py-1.5 text-[13px] text-danger">{error}</p>}
        {canControl ? (
          <TerminalKeys
            key={round}
            send={(bytes) => { if (bytes === '\r' && pending.current.length > 0) void begin('') }}
            attach={attach}
            attachIn={attachIn}
            sendPaths={async (paths) => { pending.current = [...paths] }}
            submitText={begin}
            fillIn={fillIn}
            voice={voice}
            deskVoice={!voice}
            foldKeys
            messenger
            rawKeys={false}
            placeholder="Message…"
            extraItem={{ title: 'Save to Inbox', note: 'Keep it for later, on your Mac', icon: <span className="grid w-[22px] shrink-0 place-items-center text-fg-muted"><InboxIcon size={20} /></span>, onPick: saveToInbox }}
          />
        ) : (
          <p className="shrink-0 border-t border-border px-3 py-2.5 pb-[max(10px,env(safe-area-inset-bottom))] text-[13px] leading-snug text-fg-muted">
            To start chats from here, open Caprock on your computer: Settings → Devices → <b className="font-medium text-fg">Use on your phone</b>, then <b className="font-medium text-fg">Allow control</b>.
          </p>
        )}
      </div>
      {save && <InboxSave text={save.text} photos={save.photos} canSave={canControl} onClose={() => setSave(null)} onSaved={() => { setSave(null); picked.current.clear(); setRound((n) => n + 1) }} />}
    </div>
  )
}

/** The Save sheet, with the projects it offers read when it opens. */
function InboxSave(props: { text: string; photos: Picked[]; canSave: boolean; onClose: () => void; onSaved: () => void }) {
  const projects = useApi(() => projectsApi.list(), [])
  const list = (projects.data ?? []).filter((p) => !p.archived_at)
  return <SaveSheet projects={list} {...props} />
}
