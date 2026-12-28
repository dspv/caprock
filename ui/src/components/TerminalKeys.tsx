import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { INPUT_HIGHLIGHT_KEY, keys } from '@/lib/appkeys'
import type { TermState } from '@/lib/termv2'
import { useSavedPromptsFor } from '@/lib/saved'
import { attachLabels, isImageName } from '@/lib/attach'
import { fileKind } from '@/lib/filepaths'
import { FileKindIcon } from './FileChip'
import { AttachMenuItems, AttachPicker, MenuItem, useAttachInputs } from './AttachPicker'
import { ChatPickerList, useChatPicker } from './ChatPicker'
import { joinDictation, speechHint, speechSupport, speechWhere, startDictation, type Dictation } from '@/lib/speech'
import { DeskMic, DeskVoiceLine, useDeskVoice } from './DeskVoice'
import { fieldCapPx, touchScreen } from '@/lib/phone'
import { hideKeyboard } from '@/lib/keyboard'
import { COMMON_SPEECH_LANGS, langChip, langIntroDue, langName, markLangIntroSeen, myLangs, nextSpeechLang, setSpeechLang, speechLang } from '@/lib/speechlang'
import { isNativeApp } from '@/native/platform'
import { learnFromEdit } from '@/lib/dictationLearn'

/** A newline inside the prompt: ESC CR, what a terminal sends for Alt+Enter
 *  (see Terminal.tsx — a bare line feed submits once text is typed). */
const NEWLINE = '\x1b\r'

/** How long to wait between the text and the Enter that submits it. Sent in
 *  one write, a TUI reads the pair as a paste and keeps the Enter as a line. */
const SUBMIT_DELAY_MS = 80

/** The field's tallest: five 22px lines, its 10px padding and border. */
const FIELD_MAX_PX = 5 * 22 + 20 + 2

/** fieldCapPx, kept current as the keyboard comes and goes. */
function useFieldCap(on: boolean): number {
  const visible = () => (typeof window === 'undefined' ? 0 : window.visualViewport?.height ?? window.innerHeight)
  const [cap, setCap] = useState(() => fieldCapPx(on, visible(), FIELD_MAX_PX))
  useEffect(() => {
    const fit = () => setCap(fieldCapPx(on, visible(), FIELD_MAX_PX))
    fit()
    if (!on) return
    const vv = window.visualViewport
    vv?.addEventListener('resize', fit)
    window.addEventListener('resize', fit)
    return () => {
      vv?.removeEventListener('resize', fit)
      window.removeEventListener('resize', fit)
    }
  }, [on])
  return cap
}

const KEYS: [label: string, bytes: string, title: string][] = [
  ['Esc', '\x1b', 'Escape — close a menu, interrupt Claude Code'],
  ['Tab', '\t', 'Tab — complete, switch mode'],
  ['↑', '\x1b[A', 'Up — previous prompt, move in a menu'],
  ['↓', '\x1b[B', 'Down — move in a menu'],
  ['⏎', '\r', 'Enter — choose in a menu, submit'],
  ['Ctrl+C', '\x03', 'Ctrl+C — interrupt'],
]

/** A message sent from the field while the terminal was not live (WP-13). */
interface Held {
  id: number
  text: string
  /** Photos attached to it: saved files' paths, pasted in before the text. */
  paths?: string[]
  /** Set once it was not sent on reconnect: why, and it waits for Send now. */
  draft?: string
  /** It failed on its way (the daemon or the relay did not take it): its
   *  button says Retry rather than Send now. */
  failed?: boolean
  /** On its way to the daemon and not yet confirmed: kept in storage so a
   *  tab discarded mid-send still has it (as a draft) when it comes back. */
  inflight?: boolean
}

/** Why a message found on its way after a reload is a draft: it may have arrived. */
export const MAYBE_SENT = 'it may not have arrived — check the chat before you retry'

/** A message ending in an @file mention, with a space after it (see deliver). */
export function endMention(message: string): string {
  return /(^|\s)@\S+$/.test(message) ? `${message} ` : message
}

/** How long a send waits for the speech service's last words after stop(). */
const END_WAIT_MS = 3000

/** How long a "not sent" notice for a raw key stays up. */
const NOTICE_MS = 4000

function heldKey(sessionId: string): string {
  return `caprock.keys.held.${sessionId}`
}

/** Held messages survive the page being reloaded (a phone discards a tab in the background). */
function loadHeld(sessionId?: string): Held[] {
  if (!sessionId) return []
  try {
    const raw = sessionStorage.getItem(heldKey(sessionId))
    const list: unknown = raw ? JSON.parse(raw) : []
    return Array.isArray(list)
      ? (list as Held[]).filter((h) => typeof h?.text === 'string').map((h) => {
        const m = Array.isArray(h.paths) ? { ...h, paths: h.paths.filter((p) => typeof p === 'string') } : { ...h }
        // Left on its way when the page went: never sent twice by itself.
        if (m.inflight) { delete m.inflight; m.draft = MAYBE_SENT; m.failed = true }
        return m
      })
      : []
  } catch {
    return []
  }
}

function saveHeld(sessionId: string | undefined, held: readonly Held[]): void {
  if (!sessionId) return
  try {
    if (held.length === 0) sessionStorage.removeItem(heldKey(sessionId))
    else sessionStorage.setItem(heldKey(sessionId), JSON.stringify(held))
  } catch { /* storage refused: the list still shows until the page goes */ }
}

function draftKey(sessionId: string): string {
  return `caprock.keys.draft.${sessionId}`
}

/** What was in the field, dictated or typed, when the page went: a phone
 *  discards a background tab, and a dictated message must not go with it. */
function loadDraft(sessionId?: string): string {
  if (!sessionId) return ''
  try {
    return sessionStorage.getItem(draftKey(sessionId)) ?? ''
  } catch {
    return ''
  }
}

function saveDraft(sessionId: string | undefined, text: string): void {
  if (!sessionId) return
  try {
    if (text) sessionStorage.setItem(draftKey(sessionId), text)
    else sessionStorage.removeItem(draftKey(sessionId))
  } catch { /* storage refused: the field still holds it while the page lives */ }
}

/**
 * Typing into a session from a phone.
 *
 * A phone's keyboard has no Esc, Tab, arrows or Ctrl, and Claude Code's menus
 * — the permission prompt above all — are answered with exactly those. So the
 * keys are buttons, and the text goes in a field big enough to read what is
 * being sent before sending it, rather than letter by letter into a canvas.
 */
/** A photo or file attached in the field: the saved file's path, sent as a
 *  paste (never shown), and a photo's preview while the picked file is at hand. */
export interface Attached {
  path: string
  /** An object URL of the picked file; absent for one restored from a draft. */
  url?: string
}

/**
 * What else may attach in the field besides its Attach button: the chat's
 * drop (ChatView). Each item is a File, which goes as one picked with Attach
 * does, or a path already on disk, which becomes a chip as it is. The order
 * of the items is the order of the chips.
 */
export type AttachIn = (items: readonly (File | string)[]) => Promise<void>

/** A message as it is held or shown: the words, with "[Image N]" for each
 *  photo and the name of each other file (lib/attach attachLabels). */
export function heldLabel(h: { text: string; paths?: readonly string[] }): string {
  const paths = h.paths ?? []
  if (paths.length === 0) return h.text
  const files = attachLabels(paths).map((l, i) => (isImageName(paths[i] ?? '') ? `[${l}]` : l)).join(' ')
  return h.text ? `${files} ${h.text}` : files
}

export function TerminalKeys({ send, attach, attachIn, fillIn, sendPaths, initial = '', state, isPromptWaiting, sessionId, chips = false, submitText, pickers = false, voice = false, deskVoice = false, foldKeys = false, placeholder, messenger = false, rawKeys = true, extraItem, modelChip }: {
  send: (bytes: string) => void
  /** Set to a function that puts words back into the field (after what it
   *  holds), for a message that was not sent and is taken back to edit. */
  fillIn?: { current: ((text: string) => void) | null }
  /** Attaches photos. Where it returns the saved paths (the chat; one per
   *  file, '' for one that failed), each shows as an "Image N" chip over the
   *  field and goes to sendPaths before the words on Send. */
  attach?: (files: File[]) => Promise<void | readonly string[]>
  /** Set to the field's own attach while it is mounted, for a drop (AttachIn). */
  attachIn?: { current: AttachIn | null }
  /** Pastes the attached photos into the session as the desktop terminal
   *  pastes a dropped image, so Claude Code shows `[Image #N]`. */
  sendPaths?: (paths: readonly string[]) => Promise<void>
  initial?: string
  /** The terminal's connection; absent, it is taken as live. */
  state?: TermState
  /** Whether a permission prompt waits right now, asked before a held message is sent. */
  isPromptWaiting?: () => Promise<boolean>
  /** Keys the held messages kept across a reload. */
  sessionId?: string
  /** Show the saved prompts for this session as chips above the field (ADR-051). */
  chips?: boolean
  /** Sends a message instead of typing it here: the chat's queue (ADR-053).
   *  False when it was not sent; the text goes back into an empty field. */
  submitText?: (text: string) => Promise<boolean>
  /** The `/` and `@` pickers over the field (ADR-053); needs sessionId. */
  pickers?: boolean
  /** A microphone button that dictates into the field (lib/speech). */
  voice?: boolean
  /** The desktop app's microphone (ADR-102, components/DeskVoice): hold to
   *  talk, recognised on this Mac. Shown only where the shell can do it;
   *  never together with `voice`, the phone's. */
  deskVoice?: boolean
  /** The six raw keys behind a Keys button: the phone's chat, where a message
   *  is the common case and Esc or an arrow the rare one. */
  foldKeys?: boolean
  /** The field's hint, in place of the terminal's *Type · / commands · @ files*. */
  placeholder?: string
  /** The phone's chat: one row, as in a messenger — **+** (Photos, Files,
   *  Keys, the dictation language), the field as a pill, the mic while it
   *  is empty and Send once it is not (.ai/04-ui.md § From a phone). */
  messenger?: boolean
  /** False where there is no session yet to send a key to (the phone's New
   *  chat): no Keys in the + menu and no key grid. */
  rawKeys?: boolean
  /** One more row in the messenger's + menu, handed what the field holds:
   *  the words and the attached files' paths (the New chat's Save to Inbox). */
  /** The session's model and effort, changed from the field (components/ModelChip); the messenger's one row has no room for it. */
  modelChip?: React.ReactNode
  extraItem?: { title: string; note: string; icon: React.ReactNode; onPick: (text: string, paths: readonly string[]) => void }
}) {
  // A started message, else what was in the field when the page went.
  const [text, setText] = useState(() => initial || loadDraft(sessionId))
  useEffect(() => { saveDraft(sessionId, text) }, [sessionId, text])
  // The photos attached in the field: chips, never their paths in the text.
  const [attached, setAttached] = useState<Attached[]>([])
  const attachedNow = useRef(attached)
  attachedNow.current = attached
  useEffect(() => () => { for (const a of attachedNow.current) if (a.url) URL.revokeObjectURL(a.url) }, [])
  const dropAttached = (i: number) => setAttached((list) => {
    const a = list[i]
    if (a?.url) URL.revokeObjectURL(a.url)
    return list.filter((_, j) => j !== i)
  })
  /** Empties the chips, letting their previews go; returns the paths. */
  const takeAttached = (): string[] => {
    const list = attachedNow.current
    for (const a of list) if (a.url) URL.revokeObjectURL(a.url)
    attachedNow.current = []
    setAttached([])
    return list.map((a) => a.path)
  }
  // What the field holds now, for a send that runs after the render that
  // set it (the microphone's release, when the last words arrive late).
  const textNow = useRef(text)
  textNow.current = text
  const desk = useDeskVoice({ enabled: deskVoice && !voice, getText: () => textNow.current, setText })
  const [keysOpen, setKeysOpen] = useState(!foldKeys)
  // Dictation (lib/speech): what was in the field when it started, so what is
  // heard is shown after it, live, and the person reads it before Send.
  const [listening, setListening] = useState(false)
  const [voiceNote, setVoiceNote] = useState('')
  const dictation = useRef<Dictation | null>(null)
  // The language it listens for (lib/speechlang): the speech service cannot
  // tell, so the chip beside the mic says it and a tap changes it.
  const [lang, setLang] = useState(speechLang)
  const [langMenu, setLangMenu] = useState(false)
  const [langIntro, setLangIntro] = useState(() => voice && langIntroDue())
  const pickLang = (tag: string) => {
    setSpeechLang(tag)
    setLang(speechLang())
    setLangMenu(false)
  }
  const tapLang = () => {
    if (langIntro) {
      markLangIntroSeen()
      setLangIntro(false)
    }
    const next = nextSpeechLang(lang, myLangs())
    if (next === 'more') setLangMenu((v) => !v)
    else pickLang(next)
  }
  const beforeVoice = useRef('')
  useEffect(() => () => dictation.current?.stop(), [])
  const toggleVoice = () => {
    if (dictation.current) {
      stopAsked.current = true
      dictation.current.stop()
      return
    }
    const why = speechSupport()
    if (why !== 'ok') {
      setVoiceNote(speechHint(why))
      return
    }
    if (langIntro) {
      markLangIntroSeen()
      setLangIntro(false)
    }
    startRec()
  }
  const live = state === undefined || state === 'live'
  // The offline queue (.ai/21-app.md § Phone v2): a message sent while the
  // terminal is not live is held and shown as "will send"; on reconnect it is
  // sent only if the session is still live and no permission prompt waits,
  // otherwise it stays as a draft with Send now. Raw keys are never queued:
  // an Esc or an Enter landing a minute late answers a different question.
  const [held, setHeld] = useState<Held[]>(() => loadHeld(sessionId))
  const heldRef = useRef(held)
  heldRef.current = held
  const [notice, setNotice] = useState('')
  // Messages on their way to the daemon, not yet confirmed (see deliver).
  const inflight = useRef<Held[]>([])
  const persistHeld = () => saveHeld(sessionId, [...heldRef.current, ...inflight.current])
  useEffect(() => { saveHeld(sessionId, [...held, ...inflight.current]) }, [sessionId, held])
  /** A message the daemon did not take: a draft with Retry, never dropped. */
  const holdFailed = (message: string, paths: readonly string[], why: string) => {
    const h: Held = { id: Date.now() + Math.random(), text: message, ...(paths.length ? { paths: [...paths] } : {}), draft: why, failed: true }
    heldRef.current = [...heldRef.current, h]
    setHeld((list) => [...list, h])
    persistHeld()
  }
  useEffect(() => {
    if (!notice) return
    const id = window.setTimeout(() => setNotice(''), NOTICE_MS)
    return () => window.clearTimeout(id)
  }, [notice])
  // Why a message cannot wait for a reconnect: none is coming.
  const finalReason = state === 'ended' ? 'the session ended' : state === 'revoked' ? 'this device can no longer type' : ''
  useEffect(() => {
    const toDraft = (reason: string) => setHeld((list) => list.map((h) => (h.draft ? h : { ...h, draft: reason })))
    if (!heldRef.current.some((h) => !h.draft)) return
    if (finalReason) { toDraft(finalReason); return }
    if (!live) return
    let current = true
    void (async () => {
      let prompt: boolean
      try {
        prompt = isPromptWaiting ? await isPromptWaiting() : false
      } catch {
        prompt = true // could not tell: never guess into a prompt
      }
      if (!current) return // dropped again meanwhile: still held, retried on the next reconnect
      if (prompt) { toDraft('a permission prompt is waiting'); return }
      for (const h of heldRef.current.filter((m) => !m.draft)) {
        setHeld((list) => list.filter((m) => m.id !== h.id))
        await deliver(h.text, h.paths)
      }
    })()
    return () => { current = false }
    // Only a change of connection starts a flush; the list is read through its ref.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state, live])
  const [attaching, setAttaching] = useState(false)
  const field = useRef<HTMLTextAreaElement>(null)
  // A phone or a tablet: Return is a new line and Send sends, the keyboard
  // goes down after Send, and while it is up a button puts it away (.ai/04-ui.md
  // § From a phone, *The keyboard goes away*). Read once: a desktop never is.
  const [touch] = useState(touchScreen)
  const [focused, setFocused] = useState(false)
  // The messenger's + menu, and which of its two lists it shows.
  const [plus, setPlus] = useState(false)
  const [plusView, setPlusView] = useState<'main' | 'lang'>('main')
  useEffect(() => {
    if (!plus) return
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setPlus(false) }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [plus])
  // One line idle, growing with what is typed up to MAX_LINES, then scrolling:
  // a fixed two-line box hid most of a pre-filled "In <file> around line N: ".
  //
  // On a phone or a tablet the cap is 40% of what is visible above the
  // keyboard (fieldCapPx), so a long dictation shows several lines at once
  // (owner, 2026-12-01, translated: "when dictating from the phone the text
  // field has no scroll, so I can't see what's being written"). Measuring
  // set the height to `auto` first, which put the field's scroll back at the
  // top on every word dictation added: the newest words were always below
  // the box, and a finger's scroll was undone by the next word. The scroll
  // is now kept, and follows the end while dictation fills the field or
  // when words were added at the end with the caret there.
  const fieldCap = useFieldCap(touch || messenger)
  const lastText = useRef(text)
  useLayoutEffect(() => {
    const el = field.current
    const prev = lastText.current
    lastText.current = text
    if (!el) return
    const top = el.scrollTop
    const atEnd = top + el.clientHeight >= el.scrollHeight - 4
    el.style.height = 'auto'
    // Hidden (the bar is display:none on a wide window) it measures 0; leave
    // it at its one-row height rather than pin it to nothing.
    if (el.scrollHeight === 0) return
    el.style.height = `${Math.min(el.scrollHeight + 2, fieldCap)}px`
    const grew = text.length > prev.length && text.startsWith(prev.trimEnd().slice(0, Math.max(0, prev.trimEnd().length - 40)))
    const caretAtEnd = (el.selectionEnd ?? 0) >= text.length || document.activeElement !== el
    if (listening || (grew && (caretAtEnd || atEnd))) el.scrollTop = el.scrollHeight
    else el.scrollTop = top
  }, [text, fieldCap, listening])
  // Arriving with a started message means the next thing is to finish it.
  useEffect(() => {
    const el = field.current
    if (!initial || !el) return
    el.focus()
    el.setSelectionRange(initial.length, initial.length)
  }, [initial])

  // The `/` and `@` pickers. A pick sets the text; the caret goes after
  // what was inserted once the field has it.
  const caretAfter = useRef<number | null>(null)
  const chooser = useChatPicker(sessionId, pickers, (t, caret) => {
    caretAfter.current = caret
    setText(t)
  })
  useLayoutEffect(() => {
    const el = field.current
    const at = caretAfter.current
    if (!el || at === null) return
    caretAfter.current = null
    el.focus()
    el.setSelectionRange(at, at)
  }, [text])
  const trackCaret = (el: HTMLTextAreaElement) => chooser.track(el.value, el.selectionStart ?? el.value.length)
  const listId = `chat-picker-${sessionId ?? 'field'}`

  // The picked photos' paths are typed into the session, as a drop's are;
  // what to say about them goes in the field and is sent after. Where attach
  // returns the paths instead (the chat), each becomes an "Image N" chip over
  // the field — never the path in the text, which on a phone was a line of
  // "/Users/…/Application Support/caprock/paste/…" (owner, 2026-10-18).
  //
  // A drop on the chat comes the same way (attachIn): its files are saved
  // as picked ones are, and a path already on disk (the desktop app's drop
  // of a document) becomes a chip as it is, each in the order dropped.
  const onPicked = (files: File[]) => addAttachments(files)
  const attachInputs = useAttachInputs((files) => void onPicked(files), 'photo-picker', touch)
  const attachPick = messenger && attach ? attachInputs : null
  const addAttachments: AttachIn = async (items) => {
    const files = items.filter((i): i is File => typeof i !== 'string')
    if (!attach || items.length === 0) return
    setAttaching(true)
    try {
      const paths = files.length > 0 ? await attach(files) : []
      // An attach that typed the paths itself (no chips) returns nothing.
      if (files.length > 0 && !(paths && paths.length > 0)) return
      const saved = paths ?? []
      const aligned = saved.length === files.length
      const next: Attached[] = []
      const chip = (p: string | undefined, f?: File) => {
        if (!p) return
        const preview = f && isImageName(p) && typeof URL.createObjectURL === 'function'
        next.push({ path: p, ...(preview ? { url: URL.createObjectURL(f) } : {}) })
      }
      let at = 0
      for (const it of items) {
        if (typeof it === 'string') { chip(it); continue }
        if (aligned) chip(saved[at], it)
        else if (at === 0) saved.forEach((p) => chip(p))
        at++
      }
      if (next.length > 0) {
        setAttached((list) => [...list, ...next])
        field.current?.focus()
      }
    } finally {
      setAttaching(false)
    }
  }
  useEffect(() => {
    if (!attachIn) return
    attachIn.current = addAttachments
    return () => { if (attachIn.current === addAttachments) attachIn.current = null }
  })
  useEffect(() => {
    if (!fillIn) return
    const fill = (t: string) => {
      setText((cur) => (cur.trim() ? `${cur.replace(/\s+$/, '')}\n${t}` : t))
      field.current?.focus()
    }
    fillIn.current = fill
    return () => { if (fillIn.current === fill) fillIn.current = null }
  }, [fillIn])

  // The text, then Enter on its own after a pause. A message ending in an
  // @file mention gets a space first: Claude Code's file menu is open after
  // it, and Enter would pick from the menu rather than send.
  //
  // Attached photos go first, each pasted on its own (sendPaths), so Claude
  // Code shows `[Image #1]` `[Image #2]` and the words follow — what the
  // desktop terminal does with a dropped image. Where nothing can paste them,
  // their quoted paths lead the text, as before.
  //
  // Until the daemon says it has the message, it is kept in storage as on
  // its way; if the daemon does not take it, it becomes a draft with Retry
  // (.ai/04-ui.md § Voice input, *Never lost*). Nothing is put back into a
  // field that holds something else, where it would be dropped.
  const deliver = async (message: string, paths?: readonly string[]): Promise<boolean> => {
    const imgs = paths?.filter(Boolean) ?? []
    const entry: Held = { id: Date.now() + Math.random(), text: message, ...(imgs.length ? { paths: imgs } : {}), inflight: true }
    inflight.current = [...inflight.current, entry]
    persistHeld()
    try {
      return await deliverNow(message, imgs)
    } finally {
      inflight.current = inflight.current.filter((h) => h.id !== entry.id)
      persistHeld()
    }
  }
  const deliverNow = async (message: string, imgs: readonly string[]): Promise<boolean> => {
    if (imgs.length > 0 && !sendPaths) {
      message = `${imgs.map((p) => `"${p}" `).join('')}${message}`
    } else if (imgs.length > 0 && sendPaths) {
      try {
        await sendPaths(imgs)
      } catch {
        holdFailed(message, imgs, 'the attachments did not reach Caprock')
        return false
      }
      if (!message) {
        // Attachments alone: Enter, as after a drop in the terminal.
        await new Promise<void>((resolve) => window.setTimeout(() => { send('\r'); resolve() }, SUBMIT_DELAY_MS))
        return true
      }
    }
    if (submitText) {
      let ok = false
      try {
        ok = await submitText(message)
      } catch {
        ok = false
      }
      // The photos went in already: only the words wait for Retry.
      if (!ok) holdFailed(message, [], 'Caprock did not confirm it')
      return ok
    }
    return new Promise<boolean>((resolve) => {
      send(endMention(message).replace(/\r?\n/g, NEWLINE))
      window.setTimeout(() => { send('\r'); resolve(true) }, SUBMIT_DELAY_MS)
    })
  }

  const sendKey = (bytes: string, label: string) => {
    if (live) { send(bytes); return }
    setNotice(`Not connected — ${label} was not sent. Keys are never queued.`)
  }

  const submit = (said?: string) => {
    // The desktop microphone: what the field shows goes, the rest is dropped.
    if (desk.busy) desk.cancel()
    if (said === undefined && dictation.current) {
      // Send while it listens: the last words come after stop(), so it is
      // sent when the speech service ends (or after END_WAIT_MS), with them.
      sendOnEnd.current = true
      stopAsked.current = true
      window.clearTimeout(endTimer.current)
      endTimer.current = window.setTimeout(finishSend, END_WAIT_MS)
      dictation.current.stop()
      return
    }
    const text = said ?? textNow.current
    // What the user changed in dictated words before sending is what the
    // recogniser got wrong (lib/dictationLearn): the iOS app learns it.
    if (dictatedAs.current !== null) {
      if (isNativeApp()) learnFromEdit(dictatedAs.current, text)
      dictatedAs.current = null
    }
    if (dictation.current) {
      // Sent on the timer while the service is still finishing: what it
      // still hands back is checked against what went (see startRec).
      sentAs.current = text
      stopAsked.current = true
      dictation.current.stop()
    }
    setVoiceNote('')
    const paths = takeAttached()
    const some = text || paths.length > 0
    if (some && !live) {
      // Sent after the end: a draft at once, never "will send".
      setHeld((list) => [...list, { id: Date.now() + Math.random(), text, ...(paths.length ? { paths } : {}), ...(finalReason ? { draft: finalReason } : {}) }])
    } else if (some) {
      void deliver(text, paths)
    } else {
      sendKey('\r', 'Enter')
    }
    setText('')
    chooser.track('', 0)
    // On a phone the answer is what comes next, and the keyboard would cover it.
    if (touch) hideKeyboard(field.current)
    else field.current?.focus()
  }

  // Back into the field, to change or drop.
  const edit = (h: Held) => {
    setHeld((list) => list.filter((m) => m.id !== h.id))
    setText((t) => (t ? `${t}\n${h.text}` : h.text))
    const paths = h.paths ?? []
    if (paths.length) setAttached((list) => [...list, ...paths.map((path) => ({ path }))])
    field.current?.focus()
  }

  const sendNow = (h: Held) => {
    setHeld((list) => list.filter((m) => m.id !== h.id))
    void deliver(h.text, h.paths)
  }

  // A send while dictation listens waits for the last words (see submit).
  const submitLatest = useRef(submit)
  submitLatest.current = submit
  const sendOnEnd = useRef(false)
  // Set when Caprock stopped the listening (Send, the mic's second tap), so
  // an end the speech service chose itself is told apart.
  const stopAsked = useRef(false)
  // What was sent while the service was still finishing; words it hands
  // back after that go into the field rather than vanish or go twice.
  const sentAs = useRef<string | null>(null)
  // The field as dictation last left it, until the message goes.
  const dictatedAs = useRef<string | null>(null)
  const [recLang, setRecLang] = useState(lang)
  const endTimer = useRef(0)
  const flashTimer = useRef(0)
  useEffect(() => () => { window.clearTimeout(endTimer.current); window.clearTimeout(flashTimer.current) }, [])
  const flash = (msg: string) => {
    window.clearTimeout(flashTimer.current)
    setVoiceNote(msg)
    flashTimer.current = window.setTimeout(() => setVoiceNote((v) => (v === msg ? '' : v)), NOTICE_MS)
  }
  const finishSend = () => {
    window.clearTimeout(endTimer.current)
    if (!sendOnEnd.current) return
    sendOnEnd.current = false
    const said = textNow.current
    if (!said.trim() && attachedNow.current.length === 0) { flash(speechHint('no-speech')); return }
    if (!dictation.current) sentAs.current = null
    submitLatest.current(said)
  }
  const startRec = (): boolean => {
    beforeVoice.current = textNow.current
    sendOnEnd.current = false
    stopAsked.current = false
    sentAs.current = null
    const tag = speechLang()
    const d = startDictation({
      lang: tag,
      sessionId,
      onText: (heard) => {
        const t = joinDictation(beforeVoice.current, heard)
        const sent = sentAs.current
        if (sent === null) dictatedAs.current = t
        if (sent !== null) {
          const rest = t.startsWith(sent) ? t.slice(sent.length).trim() : ''
          if (rest) {
            textNow.current = rest
            setText(rest)
            flash('More words came after it was sent — they are in the field.')
          }
          return
        }
        textNow.current = t
        setText(t)
      },
      onEnd: (err) => {
        dictation.current = null
        setListening(false)
        const asked = stopAsked.current
        stopAsked.current = false
        if (sendOnEnd.current) finishSend()
        else if (err) setVoiceNote(speechHint(err))
        else if (!asked && textNow.current.trim()) setVoiceNote('Stopped listening — what was heard is in the field. Send it, or tap the mic to go on.')
      },
    })
    if (!d) { setVoiceNote(speechHint('missing')); return false }
    dictation.current = d
    setListening(true)
    setRecLang(tag)
    setVoiceNote('')
    return true
  }
  const heldList = (held.length > 0 || notice) && (
    <ul aria-live="polite" aria-label="Messages waiting" className="grid gap-1.5">
      {notice && <li className="rounded-sm border border-warn/50 bg-warn/10 px-2.5 py-1.5 text-[13px] text-fg">{notice}</li>}
      {held.map((h) => (
        <li key={h.id} className="flex min-w-0 items-center gap-2 rounded-sm border border-border-strong bg-panel-2 px-2.5 py-1.5 text-[13px]">
          <span className="min-w-0 flex-1">
            <span className={h.draft ? 'text-warn' : 'text-fg-muted'}>{h.draft ? `Not sent — ${h.draft}` : 'Will send when connected'}</span>
            <span className="block truncate mono text-fg">{heldLabel(h)}</span>
          </span>
          {h.draft && (
            <button
              type="button"
              disabled={!live}
              onClick={() => sendNow(h)}
              className="shrink-0 rounded-sm bg-accent px-3 py-2 min-h-[44px] text-[13px] font-medium text-bg hover:brightness-110 disabled:opacity-50"
            >
              {h.failed ? 'Retry' : 'Send now'}
            </button>
          )}
          <button
            type="button"
            onClick={() => edit(h)}
            aria-label={`Edit the message: ${heldLabel(h)}`}
            className="shrink-0 rounded-sm border border-border-strong px-3 py-2 min-h-[44px] text-[13px] text-fg hover:border-accent"
          >
            Edit
          </button>
        </li>
      ))}
    </ul>
  )

  const renderField = (cls: string, style: React.CSSProperties) => (
  <textarea
    ref={field}
    value={text}
    onChange={(e) => { setText(e.target.value); trackCaret(e.target); desk.dismiss() }}
    readOnly={desk.busy}
    onSelect={(e) => trackCaret(e.currentTarget)}
    onKeyDown={(e) => {
      if (chooser.onKeyDown(e)) return
      // On a touch screen Return is a new line, as in a messenger with
      // more than one line to say; Send sends, and so does ⌘/Ctrl+Return
      // from a tablet's keyboard.
      if (e.key === 'Enter' && !e.shiftKey && (!touch || e.metaKey || e.ctrlKey)) {
        e.preventDefault()
        submit()
      }
    }}
    onFocus={() => setFocused(true)}
    onBlur={() => setFocused(false)}
    enterKeyHint={touch ? 'enter' : undefined}
    rows={1}
    placeholder={placeholder ?? (pickers ? 'Type · / commands · @ files' : 'Type to the session…')}
    aria-label="Type to the session"
    {...(pickers ? {
      'aria-autocomplete': 'list' as const,
      'aria-expanded': chooser.open,
      'aria-controls': listId,
      'aria-activedescendant': chooser.open && chooser.rows.length > 0 ? `${listId}-${chooser.active}` : undefined,
    } : {})}
    // The phone keyboard's own help stays on (owner, 2026-11-20,
    // translated: "I can hardly type one word right"). The field was
    // born as a terminal's keys bar, with autocorrect, capitals and
    // spelling off, and what is typed here is a message to an agent.
    autoCapitalize="sentences"
    autoCorrect="on"
    spellCheck
    data-filled={text.trim() || attached.length > 0 ? '' : undefined}
    title={`${keys(INPUT_HIGHLIGHT_KEY)} turns the highlight off or on`}
    className={cls}
    style={style}
  />
  )

  const chipRow = attached.length > 0 && (
    <AttachedChips attached={attached} onRemove={(i) => { dropAttached(i); field.current?.focus() }} />
  )

  const typed = !!text.trim()
  const hasText = typed || attached.length > 0
  const hideButton = touch && focused && (
    <button
      type="button"
      data-hide-keyboard
      // The field keeps the focus until the click, so the button is
      // still there to take it (a press would blur it first elsewhere).
      onMouseDown={(e) => e.preventDefault()}
      onClick={() => hideKeyboard(field.current)}
      aria-label="Hide the keyboard"
      title="Hide the keyboard"
      className={messenger ? 'grid h-11 w-9 shrink-0 place-items-center rounded-full text-fg-muted active:bg-panel-2' : 'mr-auto grid h-11 w-11 shrink-0 place-items-center rounded-sm border border-border-strong bg-panel-2 text-fg-muted hover:border-accent'}
    >
      <KeyboardDownIcon />
    </button>
  )
  const voiceLines = (
    <>
      {langIntro && !listening && !voiceNote && (
        <div role="status" className="text-[13px] leading-snug text-fg-muted">
          {messenger
            ? <>Dictation listens for <b className="font-medium text-fg">{langName(lang)}</b>. Switch it under <b className="font-medium text-accent">+</b>.</>
            : <>Dictation listens for <b className="font-medium text-fg">{langName(lang)}</b>. Tap <b className="font-medium text-accent">{langChip(lang)}</b> beside the mic to switch.</>}
        </div>
      )}
      <DeskVoiceLine v={desk} />
      {(listening || voiceNote) && (
        <div role="status" aria-live="polite" className={`text-[13px] leading-snug ${listening ? 'text-fg' : 'text-fg-muted'}`}>
          {listening
            ? <><span className="text-danger">●</span> Listening in {langName(recLang)} — tap the mic again to stop, then Send. {speechWhere()}</>
            : voiceNote}
        </div>
      )}
    </>
  )

  if (messenger) {
    // The phone's chat as a messenger (.ai/04-ui.md § From a phone, *One row*):
    // + for what is rare (Photos, Files, Keys, the dictation language), the
    // field as a pill in the text's own face, then the mic while it is empty
    // and Send once it is not.
    return (
      <div className="grid gap-2 border-t border-border px-2 pt-2 pb-[max(8px,env(safe-area-inset-bottom))]" data-composer="messenger">
        {heldList}
        {chips && sessionId && (
          <SavedChips sessionId={sessionId} onPick={(t) => setText((cur) => (cur.trim() ? `${cur.replace(/\s+$/, '')}\n${t}` : t))} />
        )}
        <div className="relative grid gap-2">
          {pickers && <ChatPickerList p={chooser} listId={listId} />}
          {chipRow}
          {voiceLines}
          <div className="flex min-w-0 items-end gap-1.5">
            <span className="relative shrink-0">
              <button
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => { setPlusView('main'); setPlus((v) => !v) }}
                disabled={attaching}
                aria-haspopup="menu"
                aria-expanded={plus}
                aria-label="More: attach, keys, dictation language"
                title="Photos, Files, Keys and the dictation language"
                data-testid="composer-plus"
                className={`grid h-11 w-11 place-items-center rounded-full border text-fg disabled:opacity-50 ${plus || keysOpen ? 'border-accent text-accent' : 'border-border-strong bg-panel-2'}`}
              >
                {attaching ? <span aria-hidden className="h-4 w-4 animate-spin rounded-full border-2 border-border-strong border-t-accent motion-reduce:animate-none" /> : <PlusIcon open={plus} />}
              </button>
              {attachPick?.inputs}
              {plus && (
                <>
                  <div className="fixed inset-0 z-40" aria-hidden onClick={() => setPlus(false)} />
                  <div role="menu" aria-label={plusView === 'lang' ? 'Dictation language' : 'More'} data-composer-plus
                    className="absolute bottom-full left-0 z-50 mb-2 max-h-[50dvh] w-64 overflow-y-auto rounded-[14px] border border-border-strong bg-panel py-1 shadow-lg">
                    {plusView === 'lang' ? (
                      <LangList current={lang} onPick={(t) => { pickLang(t); setPlus(false) }} />
                    ) : (
                      <>
                        {attachPick && <AttachMenuItems onPick={(which) => { setPlus(false); attachPick.open(which) }} />}
                        {rawKeys && <MenuItem onClick={() => { setPlus(false); setKeysOpen((v) => !v) }} icon={<KeysIcon />} title={keysOpen ? 'Hide keys' : 'Keys'} note="Esc, Tab, arrows, Enter, Ctrl+C" />}
                        {extraItem && <MenuItem onClick={() => { setPlus(false); extraItem.onPick(textNow.current, attachedNow.current.map((a) => a.path)) }} icon={extraItem.icon} title={extraItem.title} note={extraItem.note} />}
                        {voice && (
                          <MenuItem
                            onClick={() => {
                              if (langIntro) { markLangIntroSeen(); setLangIntro(false) }
                              setPlusView('lang')
                            }}
                            icon={<span className="grid w-[22px] shrink-0 place-items-center text-[12px] font-semibold text-fg-muted">{langChip(lang)}</span>}
                            title="Dictation language"
                            note={langName(lang)}
                          />
                        )}
                      </>
                    )}
                  </div>
                </>
              )}
            </span>
            <div className="min-w-0 flex-1">
              {renderField('input composer-field composer-pill w-full min-w-0 resize-none overflow-y-auto', { fontSize: 16, lineHeight: '22px', paddingTop: 10, paddingBottom: 10, paddingLeft: 14, paddingRight: 14, maxHeight: fieldCap, overscrollBehavior: 'contain' })}
            </div>
            {hideButton}
            {/* The mic stays beside an attachment until words are typed: it
              * went with the first photo, so a photo could not be dictated
              * about (owner, 2026-12-10, translated: "when you attach a file
              * the microphone disappears; it should stay"). */}
            {voice && (!typed || listening) && (
              <button
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={toggleVoice}
                aria-pressed={listening}
                aria-label={listening ? 'Stop dictating' : 'Dictate'}
                title={listening ? 'Stop dictating' : 'Dictate: speak, read it in the field, then Send'}
                className={`grid h-11 w-11 shrink-0 place-items-center rounded-full border ${listening ? 'border-danger bg-danger/15 text-danger' : 'border-border-strong bg-panel-2 text-fg'}`}
              >
                <MicIcon />
              </button>
            )}
            {(hasText || !voice) && (
              <button
                type="button"
                onClick={() => submit()}
                aria-label="Send"
                title="Send"
                data-composer-send
                className="grid h-11 w-11 shrink-0 place-items-center rounded-full bg-accent text-bg hover:brightness-110 composer-send-in"
              >
                <SendIcon />
              </button>
            )}
          </div>
        </div>
        {keysOpen && rawKeys && <KeyGrid onKey={sendKey} />}
      </div>
    )
  }

  return (
    <div className="grid gap-2 border-t border-border px-2 py-2">
      {heldList}
      {chips && sessionId && (
        <SavedChips
          sessionId={sessionId}
          onPick={(t) => {
            // Into the field, not sent: one more tap on Send, with a chance
            // to add a file name or take a word out first.
            setText((cur) => (cur.trim() ? `${cur.replace(/\s+$/, '')}\n${t}` : t))
          }}
        />
      )}
      {/* The field on a row of its own, full width: beside Photo and Send it
        * was a third of a 320px screen. */}
      <div className="relative grid gap-2">
        {/* 16px: iOS zooms the page into any field set smaller, and the
          * terminal above would be cut off when it did. Inline, because
          * .input's own 12px outranked the text-[16px] utility; the padding
          * likewise, and it makes one line a 44px target. */}
        {pickers && <ChatPickerList p={chooser} listId={listId} />}
        {chipRow}
        {renderField('input composer-field w-full min-w-0 resize-none overflow-y-auto leading-snug', { fontSize: 16, lineHeight: '22px', paddingTop: 10, paddingBottom: 10, maxHeight: fieldCap, overscrollBehavior: 'contain' })}
        {voiceLines}
        <div className="flex min-w-0 flex-wrap items-center justify-end gap-2">
        {/* In Keys' place while typing: a row of six did not fit 390px, and
          * the keys are in the ··· menu too. */}
        {hideButton}
        {foldKeys && !(touch && focused) && (
          <button
            type="button"
            aria-expanded={keysOpen}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => setKeysOpen((v) => !v)}
            title="Esc, Tab, arrows, Enter and Ctrl+C, for the agent's menus"
            className={`mr-auto shrink-0 rounded-sm border px-3 py-2 min-h-[44px] text-[14px] hover:border-accent ${keysOpen ? 'border-accent text-fg' : 'border-border-strong text-fg-muted'}`}
          >
            Keys
          </button>
        )}
        {attach && (
          <AttachPicker
            onFiles={(files) => void onPicked(files)}
            disabled={attaching}
            title="Attach a photo or a file: Photos or Files"
            testId="photo-picker"
            up
            className="shrink-0 rounded-sm border border-border-strong bg-panel-2 px-3 py-2 min-h-[44px] text-[14px] text-fg hover:border-accent disabled:opacity-50"
          >
            {attaching ? 'Adding…' : 'Attach'}
          </AttachPicker>
        )}
        {modelChip}
        {voice && (
          <span className="relative shrink-0">
            <button
              type="button"
              onMouseDown={(e) => e.preventDefault()}
              onClick={tapLang}
              disabled={listening}
              aria-haspopup="menu"
              aria-expanded={langMenu}
              aria-label={`Dictation language: ${langName(lang)}. Tap to change`}
              title={`Dictation language: ${langName(lang)}`}
              data-testid="speech-lang"
              className={`flex h-12 w-11 items-center justify-center rounded-sm border text-[13px] font-medium disabled:opacity-50 ${langIntro || langMenu ? 'border-accent text-accent' : 'border-border-strong bg-panel-2 text-fg-muted hover:border-accent'}`}
            >
              {langChip(lang)}
            </button>
            {langMenu && <LangMenu current={lang} onPick={pickLang} onClose={() => setLangMenu(false)} />}
          </span>
        )}
        {voice && (
          <button
            type="button"
            onMouseDown={(e) => e.preventDefault()}
            onClick={toggleVoice}
            aria-pressed={listening}
            aria-label={listening ? 'Stop dictating' : 'Dictate'}
            title={listening ? 'Stop dictating' : 'Dictate: speak, read it in the field, then Send'}
            className={`flex h-12 w-14 shrink-0 items-center justify-center rounded-sm border ${listening ? 'border-danger bg-danger/15 text-danger' : 'border-border-strong bg-panel-2 text-fg hover:border-accent'}`}
          >
            <MicIcon />
          </button>
        )}
        <DeskMic v={desk} />
        <button
          type="button"
          onClick={() => submit()}
          className="shrink-0 rounded-sm bg-accent px-4 py-2 min-h-[44px] text-[14px] font-medium text-bg hover:brightness-110"
        >
          Send
        </button>
        </div>
      </div>
      {/* Two rows of three below `sm`: in one row of six, "Ctrl+C" filled its
        * button edge to edge even at 390px. */}
      {keysOpen && <KeyGrid onKey={sendKey} />}
    </div>
  )
}

/**
 * The photos and files attached in the field, as Claude Code will show them
 * once sent: "Image 1", "Image 2" with a preview, any other file by its name
 * with its kind's icon (FileKindIcon: a PDF says PDF), each with an × to take
 * it out. The path is the file
 * Caprock saved; it is pasted on Send, never typed here.
 */
function AttachedChips({ attached, onRemove }: { attached: readonly Attached[]; onRemove: (i: number) => void }) {
  const labels = attachLabels(attached.map((a) => a.path))
  return (
    <ul aria-label="Attachments" data-attached className="flex flex-wrap gap-1.5 px-0.5">
      {attached.map((a, i) => (
        <li key={`${a.path}-${i}`} className="flex h-9 min-w-0 max-w-full items-center gap-1.5 rounded-[12px] border border-border-strong bg-panel-2 pl-1 pr-0.5 text-[14px] text-fg">
          {a.url
            ? <img src={a.url} alt="" className="h-7 w-7 rounded-[8px] object-cover" />
            : isImageName(a.path)
              ? <span className="grid h-7 w-7 shrink-0 place-items-center"><PhotoIcon /></span>
              : <span data-doc-icon className="grid h-7 w-7 shrink-0 place-items-center"><FileKindIcon kind={fileKind(a.path)} size={22} /></span>}
          <span className="min-w-0 max-w-[14rem] truncate" title={labels[i]}>{labels[i]}</span>
          <button
            type="button"
            aria-label={`Remove ${labels[i]}`}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => onRemove(i)}
            className="grid h-8 w-8 place-items-center rounded-full text-fg-muted hover:text-fg active:bg-panel"
          >
            <svg {...ICON} width={14} height={14}><path d="M6 6l12 12M18 6L6 18" /></svg>
          </button>
        </li>
      ))}
    </ul>
  )
}

/**
 * Esc, Tab, the arrows, Enter and Ctrl+C as buttons: what a phone's keyboard
 * does not have and an agent's menus are answered with. Two rows of three
 * below `sm`: in one row of six, "Ctrl+C" filled its button edge to edge
 * even at 390px.
 */
export function KeyGrid({ onKey, className = '' }: { onKey: (bytes: string, label: string) => void; className?: string }) {
  return (
    <div className={`grid grid-cols-3 sm:grid-cols-6 gap-1.5 ${className}`} role="group" aria-label="Keys">
      {KEYS.map(([label, bytes, title]) => (
        <button
          key={label}
          type="button"
          title={title}
          aria-label={title}
          // Keep the field focused, so the keyboard does not drop and rise
          // between a key and the next word.
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => onKey(bytes, label)}
          className="min-h-[44px] min-w-0 rounded-sm border border-border-strong bg-panel-2 px-1 text-[13px] mono text-fg hover:border-accent active:bg-accent/15"
        >
          {label}
        </button>
      ))}
    </div>
  )
}

/** The dictation languages as a list of choices: this viewer's first, then the common ones. */
export function LangList({ current, onPick }: { current: string; onPick: (tag: string) => void }) {
  const mine = myLangs()
  const more = COMMON_SPEECH_LANGS.filter(([t]) => !mine.some((m) => m.split('-')[0] === t.split('-')[0]))
  const row = (tag: string, name: string) => (
    <button
      key={tag}
      type="button"
      role="menuitemradio"
      aria-checked={tag.toLowerCase() === current.toLowerCase()}
      onMouseDown={(e) => e.preventDefault()}
      onClick={() => onPick(tag)}
      className={`flex min-h-11 w-full items-center gap-3 px-3 text-left text-[15px] hover:bg-panel-2 ${tag.toLowerCase() === current.toLowerCase() ? 'font-medium text-accent' : 'text-fg'}`}
    >
      <span className="w-7 shrink-0 text-[12px] text-fg-faint">{langChip(tag)}</span>
      {name}
    </button>
  )
  return (
    <>
      {mine.map((t) => row(t, langName(t)))}
      {more.length > 0 && <div className="border-t border-border px-3 pb-1 pt-2 text-[11px] uppercase tracking-wide text-fg-faint">More</div>}
      {more.map(([t, name]) => row(t, name))}
    </>
  )
}

/**
 * The dictation languages: this viewer's first, then the common ones. Opens
 * upwards from the chip, which sits at the bottom of the screen.
 */
function LangMenu({ current, onPick, onClose }: { current: string; onPick: (tag: string) => void; onClose: () => void }) {
  return (
    <>
      <div className="fixed inset-0 z-40" aria-hidden onClick={onClose} />
      <div role="menu" aria-label="Dictation language" className="absolute bottom-full right-0 z-50 mb-2 max-h-[50dvh] w-56 overflow-y-auto rounded-md border border-border-strong bg-panel py-1 shadow-lg">
        <LangList current={current} onPick={onPick} />
      </div>
    </>
  )
}

const ICON = { width: 22, height: 22, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const, 'aria-hidden': true }

function PhotoIcon() {
  return <svg {...ICON} className="text-fg-muted"><rect x="3" y="5" width="18" height="14" rx="2" /><circle cx="9" cy="10" r="1.6" /><path d="M21 16l-5-5-8 8" /></svg>
}

/** + that turns to × while its menu is open. */
function PlusIcon({ open }: { open: boolean }) {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden
      className={`transition-transform duration-150 motion-reduce:transition-none ${open ? 'rotate-45' : ''}`}>
      <path d="M12 5v14M5 12h14" />
    </svg>
  )
}

/** An arrow up: send. */
function SendIcon() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M12 19V5M6 11l6-6 6 6" />
    </svg>
  )
}

/** Keys on a keyboard: the raw keys. */
function KeysIcon() {
  return <svg {...ICON} className="shrink-0 text-fg-muted"><rect x="3" y="6" width="18" height="12" rx="2" /><path d="M7 10h.01M11 10h.01M15 10h.01M7 14h10" /></svg>
}

/** A keyboard over a chevron pointing down: put the keyboard away. */
function KeyboardDownIcon() {
  return (
    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <rect x="3" y="3.5" width="18" height="11" rx="2" />
      <path d="M7 7h.01M10.5 7h.01M14 7h.01M17 7h.01M7 10.5h.01M17 10.5h.01M10 10.5h4" />
      <path d="M9 18l3 3 3-3" />
    </svg>
  )
}

function MicIcon() {
  return (
    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <rect x="9" y="3" width="6" height="11" rx="3" />
      <path d="M5 11a7 7 0 0 0 14 0" />
      <path d="M12 18v3" />
    </svg>
  )
}

/**
 * The saved prompts for a session — every project's and its own project's —
 * as a row of chips above the field (ADR-051). A tap puts the prompt in the
 * field; Send sends it. Nothing when there are none: the row is not an
 * advertisement for the feature.
 */
function SavedChips({ sessionId, onPick }: { sessionId: string; onPick: (text: string) => void }) {
  const items = useSavedPromptsFor(sessionId)
  if (items.length === 0) return null
  return (
    <div role="group" aria-label="Saved prompts" className="-mx-2 flex gap-1.5 overflow-x-auto px-2 pb-0.5 [scrollbar-width:none]">
      {items.map((v) => (
        <button
          key={v.id}
          type="button"
          title={v.text}
          // Keep the field's focus (and a phone's keyboard) where it was.
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => onPick(v.text)}
          className="min-h-[36px] max-w-[220px] shrink-0 truncate rounded-full border border-border-strong bg-panel-2 px-3 text-[13px] text-fg hover:border-accent active:bg-accent/15"
        >
          {v.name}
        </button>
      ))}
    </div>
  )
}
