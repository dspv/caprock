/**
 * A session as a conversation (WP-14, .ai/21-app.md § Phone v2): what you
 * typed, what the agent wrote, each tool call on one line that opens, and a
 * field that types into the session.
 *
 * - **Order is the server's.** Events are held merged by id and sorted by the
 *   daemon's `(ts, id)` (lib/chat.ts), so a late or replayed event lands in
 *   place and never twice. After a reconnect the newest page is fetched again
 *   and merged; whatever overlaps is dropped by id. A page that does not reach
 *   back to what is held is filled with earlier pages until it does.
 * - **The scrolling rule** (useStickToBottom): it follows only at the bottom,
 *   a reader scrolled up stays put to the pixel, and a "↓ N new" pill counts
 *   what arrived. Live events are batched to one update per frame.
 * - **Windowed.** Only the newest messages are in the DOM at first; scrolling
 *   to the top reveals the next page from memory, then from the daemon, and
 *   the hook keeps the first visible message where it was.
 * - **Bottom-anchored.** A conversation shorter than the view sits at its
 *   bottom, next to the field, as in a messenger.
 */
import { ModelChip } from './ModelChip'
import type { ModelRow } from '@/lib/sessionModel'
import { memo, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { mayHaveMessages, neighbourRows, useNeighbours, withNeighbourRows } from '@/lib/neighbours'
import { api, errText, type Event, type QueuedMessage, type QueueView } from '@/lib/api'
import { questionsOf, tappableQuestion, type Tappable } from '@/lib/question'
import { downscalePhoto } from '@/lib/downscale'
import { attachRefusal, droppedItems, goesWhole, videoParts } from '@/lib/attach'
import { dropPill, dropProgressText, sendPathsToMachine, sendTreeToMachine, treeOf, type DropProgress } from '@/lib/remoteDrop'
import { machinePageId } from '@/lib/machinepage'
import { VideoTile, videoTiles } from './VideoTile'
import { shell } from '@/lib/shell'
import { dialogOnScreen, DROP_PATHS_EVENT, DROP_ZONE_ATTR, dropZoneAt, type DroppedPaths } from '@/lib/xtermInput'
import { compareEvents, isMessageEvent, mergeEvents, toMessages, toolInputText, type ChatMessage } from '@/lib/chat'
import { CHAT_PAGE_EVENTS, followChat, followedChat, takeChatLoad, unfollow } from '@/lib/chatLoad'
import { keepChat, keptChat } from '@/lib/chatCache'
import { BrainDropButton } from './BrainDrop'
import { PhoneReply } from './PhoneReply'
import { ChatVisual } from './ChatVisual'
import { replyParts } from '@/lib/orcaVisual'
import { foldSteps, runningCount, stepsSummary } from '@/lib/toolGroups'
import { live, useLiveConn, useLiveLink } from '@/lib/live'
import type { TermState } from '@/lib/termv2'
import { useStickToBottom } from '@/lib/useStickToBottom'
import { useQueue } from '@/lib/queue'
import { drawnOutgoing, loadDismissed, loadFailed, nextChange, outLabel, outState, promptsOf, reconcile, saveDismissed, saveFailed, type Outgoing, type OutState } from '@/lib/outgoing'
import { firstMessage, forgetFirstMessage } from '@/lib/firstMessage'
import { QueuedList } from './QueuedList'
import { ChatSignIn } from './ChatSignIn'
import { onAppSend, originOf } from '@/lib/appSend'
import { UndeliveredList } from './UndeliveredList'
import { navigate } from '@/lib/router'
import { NewPill } from './NewPill'
import { LinkedText, Prose } from './Prose'
import { FileText } from './FileChip'
import { requestOpenPath } from '@/lib/mdreader'
import { TerminalKeys, type AttachIn } from './TerminalKeys'
import { ChevronIcon } from './AppIcons'
import { ChatSkeleton } from './SessionSkeleton'
import { touchScreen } from '@/lib/phone'
import { hideKeyboard, isTypingField } from '@/lib/keyboard'
import { agentDisplayName, donePhrase, fmtElapsed, openTurn, promptParts, STALL_MS, type TurnState } from '@/lib/chatActivity'
import { useNow } from '@/lib/useNow'
import { openTerminal, PermissionPrompt, usePermission } from './PermissionPrompt'
import { dateWords } from '../lib/dateformat'

/** Events fetched when the view opens, and per page back (lib/chatLoad). */
export { CHAT_PAGE_EVENTS }
/** Messages in the DOM when the view opens, and revealed per step back. */
export const CHAT_WINDOW = 120
/**
 * Messages held while the reader follows the newest. Past this many the
 * oldest go, events and rows both, down to CHAT_WINDOW; scrolling back pages
 * them in again. Without it an open chat on a busy agent kept every event it
 * was sent, whole payloads included, for as long as it stayed open.
 */
export const CHAT_HELD_MAX = CHAT_WINDOW * 2
/** Pages fetched back to close the hole a reconnect left, before starting over. */
export const CHAT_GAP_PAGES = 10
/** How near the top a reader gets before the next page is revealed. */
const REVEAL_PX = 400
/** How far a finger drags the conversation before the keyboard goes away, in px. */
const DRAG_BLUR_PX = 8
/** A tool result longer than this is cut, with the remainder counted. */
const RESULT_CAP = 20_000

type Key = Pick<Event, 'ts' | 'id'>

/** The first message at or after `key`. */
function indexFrom(messages: readonly ChatMessage[], key: Key): number {
  let lo = 0
  let hi = messages.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (compareEvents(messages[mid]!, key) < 0) lo = mid + 1
    else hi = mid
  }
  return lo
}

function keyOf(m: ChatMessage | undefined): Key | null {
  return m ? { ts: m.ts, id: m.id } : null
}

/**
 * The events between `held` (the newest event this view has) and `page` (the
 * newest page, which starts after it), by paging back with `before=` until a
 * page reaches `held`. Null when CHAT_GAP_PAGES are not enough.
 */
async function fillGap(sessionId: string, page: readonly Event[], held: Key): Promise<Event[] | null> {
  const got: Event[][] = [page.slice()]
  let oldest = page[0]!
  for (let i = 0; i < CHAT_GAP_PAGES; i++) {
    const back = await api.eventsBefore(sessionId, oldest.id, CHAT_PAGE_EVENTS)
    if (back.length === 0) return got.flat()
    got.unshift(back)
    oldest = back[0]!
    if (compareEvents(oldest, held) <= 0 || back.length < CHAT_PAGE_EVENTS) return got.flat()
  }
  return null
}

/** A file's bytes as base64, in chunks: one call over a large array blows the argument limit. */
async function base64Of(file: File): Promise<string> {
  const buf = new Uint8Array(await file.arrayBuffer())
  let bin = ''
  for (let i = 0; i < buf.length; i += 8192) bin += String.fromCharCode(...buf.subarray(i, i + 8192))
  return btoa(bin)
}

const nextFrame: (fn: () => void) => void =
  typeof requestAnimationFrame === 'function' ? (fn) => { requestAnimationFrame(fn) } : (fn) => { setTimeout(fn, 16) }

export function ChatView({ sessionId, earlier = NONE, canType, ended = false, className = '', phone = false, foldKeys, chat = false, footer, boxRef, scrollRef, topInset = 0, agent, subscription, prompt = false, desk = false, onOpenTerminal, onResent, background = '', remember = false, onSwitchModel, session }: {
  sessionId: string
  /** The session's row, for its model and effort in the field (ModelChip). */
  session?: ModelRow
  /** A request the agent's sign-in refused for its model: offered as
   *  Switch model under the failure (screens/Chat). Absent, the line alone. */
  onSwitchModel?: (m: ChatMessage) => void
  /** Keep this conversation's newest page on the device (lib/chatCache) and
   *  open on the kept page while the fresh one is asked: the phone's session
   *  page and chat, where every request crosses the relay. The fresh page
   *  replaces it. Left, the conversation stays followed on the live link
   *  (lib/chatLoad followChat), and going back to it asks nothing. */
  remember?: boolean
  /** Where to go once messages this session never got were sent to a new
   *  session with another id; the session page by default. */
  onResent?: (sessionId: string) => void
  /** The sessions this one continues in the same process, oldest first
   *  (lib/clearChain.ts clearedParts): shown read-only above it once its
   *  start is reached, each with the divider a /clear leaves. */
  earlier?: readonly string[]
  /** The session's agent (Session.agent), for *Claude is thinking…*. */
  agent?: string
  /** The sign-in it runs on (Session.subscription), for ChatSignIn; absent, the agent's own. */
  subscription?: string
  /** Draw the permission card (components/PermissionPrompt) under the
   *  conversation, where the chat's reader is looking. Off where the page
   *  already draws it (the session screen, the app's inspector). */
  prompt?: boolean
  /** The session takes input from here: owned, live, and this device may control. */
  canType: boolean
  /** The session's process is gone: what waits to be sent becomes a draft. */
  ended?: boolean
  className?: string
  /** The phone's chat: dictation, the raw keys folded behind a Keys button,
   *  and a messenger's field. */
  phone?: boolean
  /** The raw keys folded behind a Keys button off a phone too: a chat
   *  (ADR-071) is a conversation, not a terminal. Defaults to folded on a
   *  phone and under a mouse; only a touch screen that is no phone shows
   *  the row open (owner, 2026-11-28: no touch keys on a desktop). */
  foldKeys?: boolean
  /** A chat (ADR-071): a messenger's field (*Message…*). */
  chat?: boolean
  /** Said where the field would be, when there is none: why, and what to do. */
  footer?: ReactNode
  /** The outer element, for a caller that sizes it (useFillViewport). */
  boxRef?: (el: HTMLDivElement | null) => void
  /** The scrolling log, for a caller that watches it (the phone's bar hides
   *  on scroll, lib/phone useHideOnScroll). */
  scrollRef?: (el: HTMLDivElement | null) => void
  /** Space kept at the top of the log, in px, for a bar drawn over it: the
   *  first message starts below the bar and scrolls under it. */
  topInset?: number
  /** The app's Chat view of a tab (.ai/04-ui.md § Chat, *Chat or Terminal*):
   *  a reading column on a wide window, each tool call in plain words
   *  (*Searched the web: …*), and a messenger's field. */
  desk?: boolean
  /** Brings this session's terminal forward in place of the chat, for what
   *  only the terminal answers (a question with options, several prompts). */
  onOpenTerminal?: () => void
  /** The turn ended but work it started in the background still runs
   *  (lib/cockpit backgroundWait): the line under the conversation says so
   *  (*Background · 1 agent*) rather than nothing, which read as done. */
  background?: string
}) {
  // Followed since it was last on screen (lib/chatLoad followChat): current,
  // shown as it is, and nothing is asked. Else the kept page, when this
  // device has one (lib/chatCache): shown from the first render, marked a
  // preview until the fresh page replaces it.
  const [followed] = useState(() => (remember ? followedChat(sessionId) : undefined))
  const [kept] = useState(() => (remember && !followed ? keptChat(sessionId)?.events : undefined))
  const opening = followed?.events ?? kept
  const [events, setEvents] = useState<readonly Event[]>(() => opening ?? [])
  const eventsRef = useRef<readonly Event[]>(opening ?? [])
  const [preview, setPreview] = useState(!!kept)
  const previewRef = useRef(!!kept)
  /** Resets of the live link this view has had, and the last of them a
   *  newest page asked after it has caught up with. Behind, what is held may
   *  have a hole, and is not followed when the view closes. */
  const resets = useRef(0)
  const caughtUp = useRef(0)
  /** Live events that arrived over a preview: the fresh page is merged with
   *  these, never with the kept page it replaces. */
  const liveOverPreview = useRef<Event[]>([])
  /** A reconnect or reset came over a preview: asked again once it is replaced. */
  const againAfterPreview = useRef(false)
  /** The session whose first page this view has asked for. */
  const loadedFor = useRef<string | undefined>(undefined)
  /** Its first page has landed: what is held is a real page, worth keeping. */
  const confirmed = useRef(false)
  const rememberRef = useRef(remember)
  rememberRef.current = remember
  const [loaded, setLoaded] = useState(!!followed)
  const [error, setError] = useState('')
  const [exhausted, setExhausted] = useState(!!followed?.complete)
  const exhaustedRef = useRef(exhausted)
  exhaustedRef.current = exhausted
  const [loadingOlder, setLoadingOlder] = useState(false)
  const [startKey, setStartKey] = useState<Key | null>(null)
  const [received, setReceived] = useState(0)
  const [sendError, setSendError] = useState('')
  const stick = useStickToBottom({ total: received })
  // A `.md` path in a reply opens in a file tab; the workspace resolves it
  // against this session's folder (lib/mdreader OPEN_PATH_EVENT).
  const onPath = useCallback((path: string) => requestOpenPath({ path, sessionId }), [sessionId])
  const box = useRef<HTMLDivElement | null>(null)

  const commit = useCallback((incoming: readonly Event[]): number => {
    const prev = eventsRef.current
    const next = mergeEvents(prev, incoming)
    if (next === prev) return 0
    eventsRef.current = next
    setEvents(next)
    // A reply rewritten in place (an `event_update`) counts when it became a
    // message: its first line had no words, so it was not one before.
    // Counted once per id: a reply's event and its update can come in one batch.
    const held = new Map(prev.map((e) => [e.id, e]))
    const now = new Map(next.map((e) => [e.id, e]))
    return new Set(incoming.map((e) => e.id).filter((id) => {
      const was = held.get(id)
      const is = now.get(id)
      return !!is && isMessageEvent(is) && (!was || !isMessageEvent(was))
    })).size
  }, [])

  const again = useRef<(first: boolean) => Promise<void>>(async () => {})
  const firstPending = useRef(false)
  const loadNewest = useCallback(async (asFirst: boolean) => {
    // Over a kept page only the first, fresh page counts: a reconnect waits
    // for it and then asks again, or is it when it failed.
    let first = asFirst
    const asOf = resets.current
    if (!first && previewRef.current) {
      if (firstPending.current) { againAfterPreview.current = true; return }
      first = true
    }
    if (first) firstPending.current = true
    try {
      // The first page may already be on its way: the session page asks for
      // it with the session's header, the phone home ahead (lib/chatLoad).
      const page = await ((first ? takeChatLoad(sessionId) : undefined) ?? api.recentEvents(sessionId, CHAT_PAGE_EVENTS))
      // Another session opened in this view while this was asked.
      if (loadedFor.current !== sessionId) return
      if (first && previewRef.current) {
        // Over a kept page: the fresh one replaces it whole, with what
        // arrived live meanwhile merged in — so nothing kept shows twice,
        // and nothing the session no longer has stays.
        const next = mergeEvents(page, liveOverPreview.current)
        liveOverPreview.current = []
        previewRef.current = false
        confirmed.current = true
        eventsRef.current = next
        setEvents(next)
        setPreview(false)
        setExhausted(page.length < CHAT_PAGE_EVENTS)
        const msgs = toMessages(next)
        setStartKey(keyOf(msgs[Math.max(0, msgs.length - CHAT_WINDOW)]))
        setLoaded(true)
        setError('')
        caughtUp.current = Math.max(caughtUp.current, asOf)
        if (rememberRef.current) keepChat(sessionId, next, CHAT_PAGE_EVENTS)
        if (againAfterPreview.current) {
          againAfterPreview.current = false
          void again.current(false)
        }
        return
      }
      const held = eventsRef.current[eventsRef.current.length - 1]
      // A full page that starts after the newest event held leaves a hole
      // between them. It is filled by paging back to what is held, so the
      // reader keeps their place; only a hole wider than CHAT_GAP_PAGES starts
      // again from this page rather than show two halves as one conversation.
      const gap = !first && held && page.length === CHAT_PAGE_EVENTS && compareEvents(page[0]!, held) > 0
      const filled = gap ? await fillGap(sessionId, page, held) : page
      const hole = gap && filled === null
      if (hole) {
        eventsRef.current = []
        setStartKey(null)
        setExhausted(false)
      }
      const added = commit(filled ?? page)
      if (!first && !hole && added > 0) setReceived((n) => n + added)
      if (first || hole) {
        if (page.length < CHAT_PAGE_EVENTS) setExhausted(true)
        const msgs = toMessages(eventsRef.current)
        setStartKey(keyOf(msgs[Math.max(0, msgs.length - CHAT_WINDOW)]))
        setLoaded(true)
        confirmed.current = true
      }
      setError('')
      caughtUp.current = Math.max(caughtUp.current, asOf)
      // Kept in memory as it moves; written to storage on a whole new page.
      if (rememberRef.current && confirmed.current) keepChat(sessionId, eventsRef.current, CHAT_PAGE_EVENTS, first || hole)
    } catch (e) {
      if (first && loadedFor.current === sessionId) setError(errText(e))
    } finally {
      if (first && loadedFor.current === sessionId) firstPending.current = false
    }
  }, [sessionId, commit])
  again.current = loadNewest

  // A kept view shown again (components/KeptViews) mounts this effect once
  // more for the same session: what it held stays and the newest page is
  // merged in, as after a dropped connection — its live listener was off
  // while it was hidden.
  useEffect(() => {
    // Followed while it was off screen: current to the last live event, so it
    // is taken as the first page and nothing is asked (lib/chatLoad). This
    // view's own listener, set up in the same commit, follows it from here.
    const tracked = rememberRef.current ? unfollow(sessionId) : undefined
    if (tracked) {
      loadedFor.current = sessionId
      eventsRef.current = tracked.events
      setEvents(tracked.events)
      previewRef.current = false
      setPreview(false)
      liveOverPreview.current = []
      againAfterPreview.current = false
      firstPending.current = false
      confirmed.current = true
      setLoaded(true)
      setExhausted(tracked.complete)
      const msgs = toMessages(tracked.events)
      setStartKey(keyOf(msgs[Math.max(0, msgs.length - CHAT_WINDOW)]))
      setError('')
      return
    }
    if (loadedFor.current === sessionId) { void loadNewest(false); return }
    loadedFor.current = sessionId
    const keptNow = rememberRef.current ? keptChat(sessionId)?.events : undefined
    eventsRef.current = keptNow ?? []
    setEvents(eventsRef.current)
    previewRef.current = !!keptNow
    setPreview(!!keptNow)
    liveOverPreview.current = []
    againAfterPreview.current = false
    firstPending.current = false
    confirmed.current = false
    setLoaded(false)
    setExhausted(false)
    if (keptNow) {
      const msgs = toMessages(keptNow)
      setStartKey(keyOf(msgs[Math.max(0, msgs.length - CHAT_WINDOW)]))
    } else setStartKey(null)
    setError('')
    void loadNewest(true)
  }, [loadNewest])
  // Live events, batched to one update per frame. They are merged by id, so
  // one that the first page already held is dropped.
  //
  // When the view closes or moves to another session, what it held is kept,
  // so going back opens on it (lib/chatCache), and followed while the live
  // link stays whole, so going back opens on it current and asks nothing
  // (lib/chatLoad followChat). Only a confirmed page, not behind a reset.
  // Both here, after the last batch is merged in, with no frame between this
  // listener going and the follower's starting.
  useEffect(() => {
    let batch: Event[] = []
    let pending = false
    let alive = true
    const flush = () => {
      pending = false
      if (!alive || batch.length === 0) return
      if (previewRef.current) liveOverPreview.current.push(...batch)
      const added = commit(batch)
      batch = []
      if (added > 0) setReceived((n) => n + added)
    }
    const off = live.onFrame((f) => {
      // The daemon no longer holds the frames this client missed (WP-12).
      if (f.type === 'reset') { resets.current++; void loadNewest(false); return }
      // An event_update is a reply's words merged into a row already held
      // (03-contracts.md § Live socket): merged by id, it replaces that row.
      if ((f.type !== 'event' && f.type !== 'event_update') || f.data.session_id !== sessionId) return
      batch.push(f.data)
      if (!pending) { pending = true; nextFrame(flush) }
    })
    return () => {
      off()
      flush()
      alive = false
      if (!rememberRef.current || !confirmed.current || loadedFor.current !== sessionId || eventsRef.current.length === 0) return
      keepChat(sessionId, eventsRef.current, CHAT_PAGE_EVENTS)
      if (!previewRef.current && caughtUp.current >= resets.current) followChat(sessionId, eventsRef.current, exhaustedRef.current)
    }
  }, [sessionId, commit, loadNewest])

  // Back from a dropped connection: the live socket replays the gap (WP-12),
  // and the newest page is merged as well — a replayed or refetched event is
  // the same id, so whatever overlaps is dropped.
  const conn = useLiveConn()
  const dropped = useRef(false)
  useEffect(() => {
    if (conn === 'closed') dropped.current = true
    else if (conn === 'open' && dropped.current) {
      dropped.current = false
      void loadNewest(false)
    }
  }, [conn, loadNewest])

  const messages = useMemo(() => toMessages(events, { ended }), [events, ended])
  const turn = useMemo(() => (loaded ? openTurn(events, ended) : null), [loaded, events, ended])
  const [permission] = usePermission(sessionId)
  const start = startKey ? indexFrom(messages, startKey) : Math.max(0, messages.length - CHAT_WINDOW)
  const shown = messages.slice(start)
  // What other sessions told this one, and what it told them (ADR-123,
  // lib/neighbours): quiet rows where they happened. A message may come from
  // another repository on this computer (issue #1267), so it is asked when
  // any other live session runs (where the app's session list is at hand;
  // elsewhere while the session runs), at the slow pace.
  const host = useContext(PipelineHostContext)
  const nearGate = host.sessions ? mayHaveMessages(host.sessions.find((x) => x.session_id === sessionId), host.sessions) : !ended
  const near = useNeighbours(sessionId, nearGate, !ended)
  const nearRows = useMemo(() => neighbourRows(near?.messages), [near])
  const shownWithNeighbours = useMemo(() => withNeighbourRows(shown, nearRows, start === 0 && exhausted), [shown, nearRows, start, exhausted])
  // A question the agent asks with options (AskUserQuestion) still open: the
  // daemon draws no card for it (its answers are not Yes and No), so the
  // chat says what is asked and where it is answered.
  const question = useMemo(() => {
    for (let i = messages.length - 1; i >= 0; i--) {
      const m = messages[i]!
      if (m.kind === 'tool' && m.tool === 'AskUserQuestion') return m.result === undefined && !m.interrupted ? m : null
      if (m.kind === 'user') return null
    }
    return null
  }, [messages])

  const busy = useRef(false)
  // Following the newest (at the bottom, nothing being paged in), the chat
  // keeps its newest CHAT_WINDOW messages once it holds CHAT_HELD_MAX. A
  // result belongs to its call, so cutting at a message's own event leaves
  // every kept call with its result; a result whose call was cut draws nothing.
  // It also asks whether the view follows now (`stick.following()`, set by
  // the scroll itself): `stick.atEdge` lags a scroll by a render, and a trim
  // run then — the first page's, still pending when a reader scrolled
  // straight up — undid the older page just revealed (CI run 44537438914;
  // 4 of 8 runs under load).
  useEffect(() => {
    if (!loaded || !stick.atEdge || busy.current || messages.length <= CHAT_HELD_MAX) return
    if (!stick.following()) return
    const cut = keyOf(messages[messages.length - CHAT_WINDOW])
    if (!cut) return
    const held = eventsRef.current
    let i = 0
    while (i < held.length && compareEvents(held[i]!, cut) < 0) i++
    if (i === 0) return
    const next = held.slice(i)
    eventsRef.current = next
    setEvents(next)
    setStartKey(cut)
    setExhausted(false)
  }, [loaded, stick.atEdge, stick.following, messages])

  const revealOlder = useCallback(async () => {
    if (busy.current || !loaded) return
    const msgs = toMessages(eventsRef.current)
    const at = startKey ? indexFrom(msgs, startKey) : 0
    if (at > 0) {
      setStartKey(keyOf(msgs[Math.max(0, at - CHAT_WINDOW)]))
      return
    }
    const oldest = eventsRef.current[0]
    if (exhausted || !oldest) return
    busy.current = true
    setLoadingOlder(true)
    try {
      const page = await api.eventsBefore(sessionId, oldest.id, CHAT_PAGE_EVENTS)
      if (page.length < CHAT_PAGE_EVENTS) setExhausted(true)
      if (page.length > 0) {
        commit(page)
        const next = toMessages(eventsRef.current)
        const from = startKey ? indexFrom(next, startKey) : 0
        setStartKey(keyOf(next[Math.max(0, from - CHAT_WINDOW)]))
      }
    } catch (e) {
      setError(errText(e))
    } finally {
      busy.current = false
      setLoadingOlder(false)
    }
  }, [loaded, startKey, exhausted, sessionId, commit])

  const onScroll = useCallback(() => {
    const el = box.current
    if (el && el.scrollTop < REVEAL_PX) void revealOlder()
  }, [revealOlder])

  // Too few messages to scroll: nothing would ever reach the top, so keep
  // revealing until the view is full or the session's start is reached.
  useEffect(() => {
    const el = box.current
    if (!el || !loaded || loadingOlder) return
    if (el.scrollHeight <= el.clientHeight && (start > 0 || !exhausted)) void revealOlder()
  }, [loaded, loadingOlder, start, exhausted, shown.length, revealOlder])

  // Input goes through the daemon one write at a time, in order: the text and
  // the Enter after it are two requests, and the Enter must not overtake.
  const queue = useRef<Promise<void>>(Promise.resolve())
  const send = useCallback((data: string) => {
    queue.current = queue.current
      .then(() => api.agentInput(sessionId, data))
      .then(() => setSendError(''))
      .catch((e: unknown) => setSendError(`Not sent: ${errText(e)}`))
  }, [sessionId])

  // The offline queue (WP-13) on the live socket's state: the chat types over
  // HTTP, and the live socket is what says the daemon is reachable now.
  const link = useLiveLink()
  const inputState: TermState = ended ? 'ended' : link.phase

  // The message queue (ADR-053): a message sent while the agent works is held
  // by the daemon and typed in when the turn ends. The daemon decides — it is
  // the one that sees the turn end — so what is sent goes to it, and a
  // message held while offline reaches it on reconnect the same way.
  // Read while it runs, and once it has ended: an ended one shows the
  // messages it never got (ADR-053, 2026-10-27).
  const msgQueue = useQueue(sessionId, canType || ended)
  const applyQueue = msgQueue.apply
  const jumpToEnd = stick.jump
  // What you sent, as your bubble at once (*Sending…*), then *Sent ✓* — or
  // *Queued — goes in after the current turn* while the agent is still in
  // the turn before it — until the session's own record of the prompt lands
  // and takes its place (lib/outgoing). A message the daemon held is the
  // queue's bubble instead (QueuedList). One that did not go stays, *Not
  // sent* with Retry, kept across a reload of the page.
  const outSeq = useRef(0)
  // The message the chat was started with is there from the start too, until
  // the session records it (lib/firstMessage).
  const openingOut = (): Outgoing[] => {
    const first = firstMessage(sessionId)
    return [
      ...(first ? [{ key: ++outSeq.current, text: first.text, phase: 'sent' as const, at: first.at, after: 0, first: true }] : []),
      ...loadFailed(sessionId).map((text) => ({ key: ++outSeq.current, text, phase: 'failed' as const, at: Date.now(), after: 0 })),
    ]
  }
  const [outgoing, setOutgoing] = useState<Outgoing[]>(openingOut)
  useEffect(() => { saveFailed(sessionId, outgoing.filter((o) => o.phase === 'failed').map((o) => o.text)) }, [sessionId, outgoing])
  // `now`: type it in even mid-turn (Send now), for a turn that stalled —
  // the daemon would hold it until a Stop that never comes.
  const submitText = useCallback(async (text: string, retry?: number, now = false): Promise<boolean> => {
    const key = retry ?? ++outSeq.current
    const after = eventsRef.current.reduce((m, e) => Math.max(m, e.id), 0)
    setOutgoing((list) => [...list.filter((o) => o.key !== key), { key, text, phase: 'sending', at: Date.now(), after }])
    nextFrame(jumpToEnd)
    try {
      let r = await api.queueSend(sessionId, text)
      if (now && r.sent === false && r.queued) r = { sent: true, queue: await api.queueSendNow(sessionId, r.queued.id) }
      applyQueue(r.queue)
      const typedId = r.typed?.id
      setOutgoing((list) => (r.sent === false
        ? list.filter((o) => o.key !== key)
        : list.map((o) => (o.key === key ? { ...o, phase: 'sent' as const, at: Date.now(), ...(typedId !== undefined ? { typedId } : {}) } : o))))
      setSendError('')
      // What you just sent is at the bottom, as in a messenger: a queued
      // bubble lands there while the field shrinks back to one line, and the
      // two moving at once could leave the view a few pixels off the edge.
      nextFrame(jumpToEnd)
      return true
    } catch (e) {
      // One place says "Not sent": the bubble, where the message would have
      // been, with Retry, Edit and Dismiss — kept across a reload. The
      // composer is told it went, so it holds no second copy.
      // Why, on the bubble's own line (hover or long-press): no second "Not
      // sent" under the conversation.
      setOutgoing((list) => list.map((o) => (o.key === key ? { ...o, phase: 'failed' as const, why: errText(e) } : o)))
      return true
    }
  }, [sessionId, applyQueue, jumpToEnd])
  // A message the app sent here from elsewhere — Fix CI, Resolve conflict in
  // the CI block (lib/appSend) — is this chat's own bubble at once, with
  // where it came from, then follows the same states as one typed here.
  const appKeys = useRef(new Map<number, number>())
  useEffect(() => onAppSend(sessionId, (ev) => {
    if (ev.phase === 'sending') {
      const key = ++outSeq.current
      appKeys.current.set(ev.id, key)
      const after = eventsRef.current.reduce((m, e) => Math.max(m, e.id), 0)
      setOutgoing((list) => [...list, { key, text: ev.text, phase: 'sending', at: Date.now(), after, origin: ev.origin }])
      nextFrame(jumpToEnd)
      return
    }
    const key = appKeys.current.get(ev.id)
    appKeys.current.delete(ev.id)
    if (key === undefined) return
    if (ev.phase === 'failed') {
      setOutgoing((list) => list.map((o) => (o.key === key ? { ...o, phase: 'failed' as const, why: errText(ev.error) } : o)))
      return
    }
    const r = ev.result
    applyQueue(r.queue)
    const typedId = r.typed?.id
    setOutgoing((list) => (r.sent === false
      ? list.filter((o) => o.key !== key)
      : list.map((o) => (o.key === key ? { ...o, phase: 'sent' as const, at: Date.now(), ...(typedId !== undefined ? { typedId } : {}) } : o))))
  }), [sessionId, applyQueue, jumpToEnd])
  // The bubbles follow the session's prompts, the daemon's typed list and
  // the clock (lib/outgoing reconcile); the clock wakes them only when a
  // bubble is due to change.
  const typedList = msgQueue.typed
  const unrecordedList = msgQueue.unrecorded
  const [outNow, setOutNow] = useState(() => Date.now())
  // Typed ids already shown as recorded here, or dismissed as unrecorded
  // (those kept across a reload): never read back from the daemon again.
  const settledTyped = useRef(new Set<number>(loadDismissed(sessionId)))
  const prompts = useMemo(() => promptsOf(events), [events])
  // The session has taken no prompt and said nothing yet: a message with no
  // record is then not queued behind a turn but not taken in (lib/outgoing).
  const fresh = useMemo(() => !events.some((e) => !e.agent_id && (e.kind === 'turn.user' || e.kind === 'turn.assistant')), [events])
  useEffect(() => { if (!fresh) forgetFirstMessage(sessionId) }, [fresh, sessionId])
  useEffect(() => {
    if (!outgoing.some((o) => o.phase === 'sent') && !(typedList && typedList.length > 0) && !(unrecordedList && unrecordedList.length > 0)) return
    const now = Date.now()
    const next = reconcile(outgoing, { typed: typedList, unrecorded: unrecordedList }, prompts, now, settledTyped.current)
    if (next !== outgoing) { setOutgoing(next); return }
    const wait = nextChange(outgoing, typedList !== null, now, unrecordedList !== null, fresh)
    if (wait === null) return
    const t = window.setTimeout(() => setOutNow(Date.now()), Math.min(wait, 60_000))
    return () => window.clearTimeout(t)
  }, [prompts, outgoing, typedList, unrecordedList, outNow, fresh])
  // What is drawn: never a bubble whose record is already in this render.
  // reconcile, above, runs after the render that first draws the prompt, and
  // that one frame showed the message twice (queue-not-sent e2e, 2026-12-01).
  const outShown = useMemo(() => drawnOutgoing(outgoing, prompts), [outgoing, prompts])
  // Another session in this view: its own failed messages, none of these.
  const [outFor, setOutFor] = useState(sessionId)
  if (outFor !== sessionId) {
    setOutFor(sessionId)
    setOutgoing(openingOut())
    settledTyped.current = new Set(loadDismissed(sessionId))
  }
  // Dismiss: a failed bubble goes; one the daemon lists as unrecorded is
  // also remembered, so its list does not draw it again.
  const dismissOut = useCallback((o: Outgoing) => {
    setOutgoing((list) => list.filter((x) => x.key !== o.key))
    if (o.typedId === undefined) return
    settledTyped.current.add(o.typedId)
    saveDismissed(sessionId, [...loadDismissed(sessionId), o.typedId])
  }, [sessionId])
  const fillIn = useRef<((text: string) => void) | null>(null)
  const [queueError, setQueueError] = useState('')
  const queueAct = useCallback(async (act: () => Promise<QueueView>): Promise<boolean> => {
    try {
      applyQueue(await act())
      setQueueError('')
      return true
    } catch (e) {
      setQueueError(errText(e))
      return false
    }
  }, [applyQueue])
  // Send to a new session: the daemon starts it (continuing this
  // conversation when it can) and the messages wait in its queue. Under
  // the same id this page becomes the live session; another id is opened.
  const resend = useCallback(async (ids?: number[]): Promise<boolean> => {
    try {
      const r = await api.queueResend(sessionId, ids)
      applyQueue(r.queue)
      setQueueError('')
      if (r.session_id !== sessionId) {
        if (onResent) onResent(r.session_id)
        else navigate({ name: 'session', id: r.session_id, tab: 'chat' })
      }
      return true
    } catch (e) {
      setQueueError(errText(e))
      return false
    }
  }, [sessionId, applyQueue, onResent])
  // Answering the open question from its card (ADR-096, re-homed onto the
  // chat 2026-12-07): only a single single-select question, in a Claude
  // Code session this device can type into. The daemon reads the screen
  // before it types and answers 409/422 for anything else.
  const tap = useMemo(() => (question && canType && (!agent || agent === 'claude') ? tappableQuestion(question.input) : null), [question, canType, agent])
  const [answer, setAnswer] = useState<QuestionAnswer | null>(null)
  const answerFor = answer && question && answer.id === question.id ? answer : null
  const answerQuestion = useCallback(async (a: { option: number } | { text: string }, chosen: string): Promise<boolean> => {
    if (!question) return false
    const id = question.id
    setAnswer({ id, chosen, phase: 'sending' })
    try {
      await api.answerQuestion(sessionId, a)
      setAnswer({ id, chosen, phase: 'sent' })
      return true
    } catch (e) {
      setAnswer({ id, chosen, phase: 'failed', why: errText(e) })
      return false
    }
  }, [question, sessionId])
  // A queued message sent as the answer (Other): typed on the Other row,
  // then taken out of the queue so it is not typed a second time.
  const sendAsAnswer = useCallback(async (m: QueuedMessage): Promise<boolean> => {
    if (!(await answerQuestion({ text: m.text }, m.text))) return false
    return queueAct(() => api.queueCancel(sessionId, m.id))
  }, [answerQuestion, queueAct, sessionId])
  const canSendAsAnswer = !!tap?.other && answerFor?.phase !== 'sending' && answerFor?.phase !== 'sent'

  // Typed while it was live, then it ended: the field stays, so what waited
  // to be sent shows as a draft rather than vanishing with it.
  const [typable, setTypable] = useState(canType)
  if (canType && !typable) setTypable(true)
  const showInput = canType || (ended && typable)

  // A photo or a file: a photo made small enough to send, then saved by the
  // daemon (the paste path a dropped file takes). The field shows it as an
  // "Image N" chip, or a file's name, one path per file ('' for one the
  // daemon refused, whose reason shows under the field), and on Send it goes
  // in before the words as the desktop terminal pastes a dropped file, so
  // Claude Code shows `[Image #N]` or reads the file by its path (sendPaths).
  //
  // In another computer's session a file Attach would turn away — an archive,
  // anything over 10 MB — goes into the session's folder there instead, as
  // one dropped on its terminal does, and the chip is that file.
  const sendWhole = useCallback(async (send: (progress: (p: DropProgress) => void) => Promise<string[]>): Promise<string[]> => {
    const pill = dropPill(box.current ?? undefined)
    try {
      return await send((p) => pill.set(dropProgressText(p)))
    } finally {
      pill.done()
    }
  }, [])
  const attachPhotos = useCallback(async (files: File[]): Promise<string[]> => {
    // A new pick replaces the last one's refusal; this pick's own stays.
    setSendError('')
    const paths: string[] = []
    for (const f of files) {
      let sent: File = f
      if (machinePageId() && goesWhole(f)) {
        try {
          const tree = await treeOf(null, [f])
          paths.push(...await sendWhole((progress) => sendTreeToMachine(sessionId, tree, progress)))
        } catch (e) {
          paths.push('')
          setSendError(`${f.name}: not added — ${errText(e)}`)
        }
        continue
      }
      try {
        sent = await downscalePhoto(f)
        const { path } = await api.paste({ name: sent.name, type: sent.type, data: await base64Of(sent) })
        paths.push(path)
      } catch (e) {
        paths.push('')
        // One short line (lib/attach), not the daemon's whole allow-list.
        setSendError(attachRefusal({ name: f.name, size: sent.size }, e))
      }
    }
    return paths
  }, [sessionId, sendWhole])
  // In the input's own order, behind any keys already on their way.
  const sendPaths = useCallback((paths: readonly string[]): Promise<void> => {
    const sent = queue.current.then(() => api.agentPaths(sessionId, paths))
    queue.current = sent.then(() => setSendError(''), (e: unknown) => setSendError(`Not sent: ${errText(e)}`))
    return sent
  }, [sessionId])

  // A file dropped anywhere on the chat attaches as Attach does (.ai/04-ui.md
  // § Chat attachments): the field's own attach (TerminalKeys attachIn), so
  // the chips, the limits, the refusal line and what the agent gets are the
  // Attach button's. Only while the session can be typed into (rule 7).
  const attachIn = useRef<AttachIn | null>(null)
  const root = useRef<HTMLDivElement | null>(null)
  const rootRef = useCallback((el: HTMLDivElement | null) => {
    root.current = el
    boxRef?.(el)
  }, [boxRef])
  const [dragging, setDragging] = useState(false)
  // The desktop app: its native handler takes every drop and hands the page
  // the real paths and the point (DROP_PATHS_EVENT). The chat marks itself a
  // drop zone, so a terminal under it (the Full dashboard lays the chat over
  // its pane's terminal) leaves the drop alone; a dialog on screen takes it.
  useEffect(() => {
    if (!canType) return
    const on = (e: globalThis.Event) => {
      const d = (e as CustomEvent<Partial<DroppedPaths> | undefined>).detail
      const paths = Array.isArray(d?.paths) ? d.paths.filter((p): p is string => typeof p === 'string' && p !== '') : []
      if (!d || paths.length === 0 || typeof d.x !== 'number' || typeof d.y !== 'number') return
      if (dialogOnScreen() || dropZoneAt({ x: d.x, y: d.y }) !== root.current) return
      const there = machinePageId()
      if (there) {
        // Paths of this machine: that computer has no such files, so the
        // bytes go there first, whatever they are (internal/api/dropsend.go).
        void sendWhole((progress) => sendPathsToMachine(there, sessionId, paths, progress))
          .then((got) => { setSendError(''); return attachIn.current?.(got) })
          .catch((e: unknown) => setSendError(`Not added: ${errText(e)}`))
        return
      }
      void (async () => {
        const { items, refusal } = await droppedItems(paths, (p) => shell.readDroppedImage(p), (p) => shell.readDroppedFile(p))
        const done = attachIn.current?.(items)
        // A file saved now clears the last refusal itself; this drop's own stays.
        if (refusal || items.every((i) => typeof i === 'string')) setSendError(refusal)
        await done
      })()
    }
    window.addEventListener(DROP_PATHS_EVENT, on)
    return () => window.removeEventListener(DROP_PATHS_EVENT, on)
  }, [canType, sessionId, sendWhole])
  // A browser: an HTML5 drop with the files' bytes, attached as picked ones.
  const hasFiles = (e: React.DragEvent) => Array.from(e.dataTransfer?.types ?? []).includes('Files')
  const onDragOver = (e: React.DragEvent) => {
    if (!canType || !hasFiles(e)) return
    e.preventDefault()
    e.dataTransfer.dropEffect = 'copy'
    setDragging(true)
  }
  const onDragLeave = (e: React.DragEvent) => {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragging(false)
  }
  const onDrop = (e: React.DragEvent) => {
    setDragging(false)
    if (!canType) return
    const files = Array.from(e.dataTransfer?.files ?? [])
    if (files.length === 0) return
    e.preventDefault()
    void attachIn.current?.(files)
  }
  if (!canType && dragging) setDragging(false)

  // Dictation on a phone or a tablet, where typing is the slow part (owner's
  // report, 2026-10-11). On a computer the Mac app has its own microphone
  // instead (deskVoice, ADR-102): hold to talk, recognised on the Mac, for
  // every agent rather than Claude Code's /voice alone. A browser tab, Windows
  // and Linux show none.
  const [voice] = useState(() => phone || touchScreen())

  // A finger dragging the conversation puts the keyboard away, as in a
  // messenger (.ai/04-ui.md § From a phone, *The keyboard goes away*): the
  // reader went back to reading. Touch only; a tap alone keeps it.
  useEffect(() => {
    const el = box.current
    if (!el || !voice) return
    let y0 = -1
    const down = (e: TouchEvent) => { y0 = e.touches.length === 1 ? e.touches[0]!.clientY : -1 }
    const move = (e: TouchEvent) => {
      if (y0 < 0 || Math.abs((e.touches[0]?.clientY ?? y0) - y0) < DRAG_BLUR_PX) return
      y0 = -1
      const f = document.activeElement
      if (isTypingField(f) && root.current?.contains(f)) hideKeyboard(f)
    }
    el.addEventListener('touchstart', down, { passive: true })
    el.addEventListener('touchmove', move, { passive: true })
    return () => {
      el.removeEventListener('touchstart', down)
      el.removeEventListener('touchmove', move)
    }
  }, [voice])

  const bubble = (o: Outgoing) => (
    <OutgoingBubble
      key={`out-${o.key}`}
      o={o}
      origin={o.origin ?? originOf(sessionId, o.text)}
      state={outState(o, !ended && !!turn, outNow, fresh)}
      phone={phone}
      onOpenTerminal={onOpenTerminal ?? (o.first ? () => openTerminal(sessionId) : undefined)}
      onRetry={canType ? () => void submitText(o.text, o.key) : undefined}
      onEdit={canType ? () => { setOutgoing((list) => list.filter((x) => x.key !== o.key)); fillIn.current?.(o.text) } : undefined}
      onDismiss={() => dismissOut(o)}
    />
  )

  const stickRef = stick.ref
  const attach = useCallback((el: HTMLDivElement | null) => {
    box.current = el
    stickRef(el)
    scrollRef?.(el)
  }, [stickRef, scrollRef])

  return (
    <div
      ref={rootRef}
      className={`flex min-h-0 flex-col ${/\b(absolute|fixed)\b/.test(className) ? '' : 'relative '}${className}`}
      data-chat-view
      data-chat-page={loaded ? 'fresh' : preview ? 'kept' : 'loading'}
      {...(canType ? { [DROP_ZONE_ATTR]: '' } : {})}
      onDragOver={onDragOver}
      onDragLeave={onDragLeave}
      onDrop={onDrop}
    >
      {dragging && (
        <div aria-hidden data-chat-drop className="pointer-events-none absolute inset-0 z-20 flex items-center justify-center rounded-[inherit] border-2 border-dashed border-accent bg-accent/10 text-[15px] font-medium text-accent">
          Drop to attach
        </div>
      )}
      <div className="relative min-h-0 flex-1">
        <div
          ref={attach}
          onScroll={onScroll}
          role="log"
          aria-label="Conversation"
          className={`absolute inset-0 flex flex-col overflow-y-auto [&>*]:shrink-0 overscroll-contain pt-9 pb-2 ${desk ? DESK_COLUMN : 'px-3'}`}
          style={topInset ? { paddingTop: 36 + topInset } : undefined}
        >
          {/* No height of its own, drawn in the padding above the first
            * message: the scrolling rule anchors on the first visible row with
            * a height, and older messages are inserted below this one — as an
            * anchor it would let them push the reader down. Its auto top
            * margin puts a short conversation at the bottom; once the log
            * overflows, the margin is zero and it scrolls as before. */}
          <div className="relative mt-auto h-0">
            <div className="absolute inset-x-0 -top-7 text-center text-[11px] text-fg-faint">
            {error ? (
              <span className="text-danger">{error} <button type="button" className="link" onClick={() => void (loaded ? revealOlder() : loadNewest(true))}>retry</button></span>
            ) : !loaded ? null
              : loadingOlder ? 'loading earlier…'
              : start === 0 && exhausted ? (earlier.length ? 'start of conversation' : messages.length ? 'start of session' : outShown.some((o) => o.first) ? '' : 'No messages yet')
              : <button type="button" className="link" onClick={() => void revealOlder()}>load earlier</button>}
            </div>
          </div>
          {/* The conversation's first page on its way, with nothing kept to
            * show meanwhile: grey bubbles where the messages will be
            * (components/SessionSkeleton), not a word in the corner. */}
          {!loaded && !preview && !error && (
            <div role="status" aria-label="Loading the conversation" data-chat-loading><ChatSkeleton /></div>
          )}
          {loaded && start === 0 && exhausted && earlier.length > 0 && <ClearedParts ids={earlier} onPath={onPath} plain={desk} phone={phone} />}
          {foldSteps(shownWithNeighbours).map((row) => row.kind === 'steps'
            ? <StepsLine key={`steps-${row.id}`} calls={row.calls} plain={desk || phone} />
            : <Message key={row.m.id} m={row.m} sessionId={sessionId} onPath={onPath} plain={desk} phone={phone} origin={row.m.kind === 'user' ? originOf(sessionId, row.m.text) : undefined} onSwitch={canType ? onSwitchModel : undefined} />)}
          {outShown.filter((o) => o.phase !== 'failed').map(bubble)}
          {loaded && fresh && canType && !ended && !turn && !permission && (
            <ChatSignIn key={sessionId} agent={agent} subscription={subscription} onOpenTerminal={onOpenTerminal ?? (() => openTerminal(sessionId))} />
          )}
          {!ended && (turn || permission) && (
            <ChatWorking
              sessionId={sessionId}
              turn={turn}
              agent={agentDisplayName(agent)}
              waiting={!!permission}
              onSendAgain={canType ? (text) => void submitText(text, undefined, true) : undefined}
              onOpenTerminal={onOpenTerminal ?? (() => openTerminal(sessionId))}
            />
          )}
          {!ended && !turn && !permission && background && (
            <div role="status" aria-live="polite" data-chat-working="background" className="flex min-w-0 items-center gap-2 py-2 text-[13px] text-fg-muted">
              <span aria-hidden className="h-3.5 w-3.5 shrink-0 animate-spin rounded-full border-2 border-border-strong border-t-accent motion-reduce:animate-none" />
              <span className="min-w-0 truncate" title="Claude Code picks the session up when it finishes">{background}</span>
            </div>
          )}
          {!ended && question && <QuestionLine m={question} tap={tap} answer={answerFor} phone={phone} onAnswer={answerQuestion} onOpenTerminal={onOpenTerminal} />}
          {prompt && !ended && <div className="py-1.5 empty:hidden" data-chat-permission><PermissionPrompt sessionId={sessionId} keys={false} onOpenTerminal={onOpenTerminal} /></div>}
          {showInput && msgQueue.messages.length > 0 && (
            <QueuedList
              messages={msgQueue.messages}
              waiting={msgQueue.waiting}
              error={queueError}
              onEdit={(m, text) => queueAct(() => api.queueEdit(sessionId, m.id, text))}
              onCancel={(m) => queueAct(() => api.queueCancel(sessionId, m.id))}
              onSendNow={(m) => queueAct(() => api.queueSendNow(sessionId, m.id))}
              onSendAsAnswer={canSendAsAnswer ? sendAsAnswer : undefined}
              originOf={(text) => originOf(sessionId, text)}
            />
          )}
          {msgQueue.undelivered.length > 0 && (
            <UndeliveredList
              messages={msgQueue.undelivered}
              live={canType}
              error={queueError}
              onResend={resend}
              onDelete={(m) => queueAct(() => api.queueCancel(sessionId, m.id))}
            />
          )}
          {/* What did not go is the newest thing you did: last, by the field. */}
          {outShown.filter((o) => o.phase === 'failed').map(bubble)}
        </div>
        <div className="pointer-events-none absolute inset-x-0 bottom-3 z-10 flex justify-center">
          <NewPill count={stick.newCount} onJump={stick.jump} />
        </div>
      </div>
      {showInput && (
        <div className={`shrink-0 ${desk ? DESK_COLUMN : ''}`}>
          {sendError && <div role="alert" className="px-3 pt-1.5 text-[12px] text-danger">{sendError}</div>}
          <TerminalKeys send={send} attach={attachPhotos} attachIn={attachIn} sendPaths={sendPaths} state={inputState} sessionId={sessionId} submitText={submitText} fillIn={fillIn} chips pickers voice={voice} deskVoice={!voice} foldKeys={foldKeys ?? (phone || !touchScreen())} messenger={phone} placeholder={chat || phone || desk ? 'Message…' : undefined}
            modelChip={session && !phone && <ModelChip field s={session} className={FIELD_CHIP} />} />
        </div>
      )}
      {!showInput && footer && <div className="shrink-0 border-t border-border px-3 py-2.5 pb-[max(0.625rem,env(safe-area-inset-bottom))] text-[13px] leading-snug text-fg-muted">{footer}</div>}
    </div>
  )
}

/** The model in the chat's row of 44px buttons. */
const FIELD_CHIP = 'flex min-h-[44px] min-w-0 max-w-[15rem] items-center gap-1.5 whitespace-nowrap rounded-sm border border-border-strong bg-panel-2 px-3 text-[13px] text-fg-muted'

const NONE: readonly string[] = []

/** The words under each part a /clear left behind. */
export const CLEARED_DIVIDER = 'Context cleared — Claude no longer remembers the part above'

/**
 * The parts of the conversation before each /clear (.ai/04-ui.md § One card
 * per conversation): the newest page of each, read-only, with the divider
 * that says the model no longer has it. Fetched once per set of parts.
 */
function ClearedParts({ ids, onPath, plain, phone }: { ids: readonly string[]; onPath?: (path: string) => void; plain?: boolean; phone?: boolean }) {
  const key = ids.join('\n')
  const [parts, setParts] = useState<{ id: string; messages: ChatMessage[] }[] | null>(null)
  useEffect(() => {
    let alive = true
    const list = key ? key.split('\n') : []
    void Promise.all(list.map((id) => api.recentEvents(id, CHAT_PAGE_EVENTS)
      .then((evs) => ({ id, messages: toMessages(evs, { ended: true }).slice(-CHAT_WINDOW) }))
      .catch(() => ({ id, messages: [] as ChatMessage[] }))))
      .then((p) => { if (alive) setParts(p) })
    return () => { alive = false }
  }, [key])
  if (!parts) return null
  return (
    <>
      {parts.map((p) => (
        <div key={p.id} data-cleared-part={p.id}>
          {foldSteps(p.messages).map((row) => row.kind === 'steps'
            ? <StepsLine key={`steps-${row.id}`} calls={row.calls} plain={!!plain || !!phone} />
            : <Message key={row.m.id} m={row.m} sessionId={p.id} onPath={onPath} plain={plain} phone={phone} />)}
          <div role="separator" data-cleared-divider className="my-3 flex items-center gap-2 text-[11px] text-fg-faint">
            <span className="h-px flex-1 bg-border" />
            <span className="shrink-0">{CLEARED_DIVIDER}</span>
            <span className="h-px flex-1 bg-border" />
          </div>
        </div>
      ))}
    </>
  )
}

/** A finished message never changes, so it renders once. */
const Message = memo(function Message({ m, sessionId, onPath, plain = false, phone = false, origin, onSwitch }: { m: ChatMessage; sessionId?: string; onPath?: (path: string) => void; plain?: boolean; phone?: boolean; origin?: string; onSwitch?: (m: ChatMessage) => void }) {
  if (m.kind === 'failure') return <FailureLine m={m} onSwitch={onSwitch} />

  if (m.kind === 'user') {
    return (
      <div data-msg-id={m.id} className="flex flex-col items-end py-1.5">
        <div className={`grid max-w-[85%] min-w-0 grid-cols-[minmax(0,1fr)] gap-1.5 whitespace-pre-wrap rounded-[12px] rounded-br-[4px] bg-panel-2 px-3 py-2 ${phone ? 'text-[16px] leading-[1.5]' : 'text-[14px] leading-relaxed'} text-fg [overflow-wrap:anywhere]`} title={m.ts}>
          <PromptText text={m.text} eventId={m.id} />
        </div>
        {origin && <div className="mt-0.5 text-[11px] text-fg-faint" data-msg-origin>{origin}</div>}
        {m.via === 'telegram' && <div className="mt-0.5 text-[11px] text-fg-faint" data-via="telegram">from Telegram</div>}
        {m.via === 'live' && <div className="mt-0.5 text-[11px] text-fg-faint" data-via="live">from somebody on your live link</div>}
        {m.via === 'auto_resume' && <div className="mt-0.5 text-[11px] text-fg-faint" data-via="auto_resume">sent by Caprock after an API error</div>}
        {m.via === 'neighbour' && <div className="mt-0.5 text-[11px] text-fg-faint" data-via="neighbour">from another session in this repository</div>}
        {m.via === 'neighbour_elsewhere' && <div className="mt-0.5 text-[11px] text-fg-faint" data-via="neighbour_elsewhere">from a session in another repository</div>}
        {/* A hand-over the user approved on their phone (ADR-127): typed in as theirs. */}
        {m.via === 'assignment' && <div className="mt-0.5 text-[11px] text-ok" data-via="assignment">assignment · approved by you</div>}
        {/* Caprock's news of a hand-over this session asked for, typed in when it closed (decided, finished). */}
        {m.via === 'handover_status' && <div className="mt-0.5 text-[11px] text-fg-faint" data-via="handover_status">from Caprock · news of a hand-over</div>}
      </div>
    )
  }
  if (m.kind === 'assistant') {
    // An Orca agent's page shown where its line was (lib/orcaVisual.ts).
    const parts = sessionId ? replyParts(m.text) : [{ kind: 'text' as const, text: m.text }]
    // The phone's: Markdown as a document, the hold's menu for Copy and 2nd Brain.
    if (phone) {
      if (parts.length === 1 && parts[0]!.kind === 'text') return <PhoneReply id={m.id} text={m.text} onPath={onPath} />
      return (
        <div data-msg-id={m.id}>
          {parts.map((p, i) => p.kind === 'visual'
            ? <ChatVisual key={i} sessionId={sessionId!} file={p.file} title={p.title} />
            : <PhoneReply key={i} id={m.id} text={p.text} onPath={onPath} />)}
        </div>
      )
    }
    return (
      <div data-msg-id={m.id} className="group py-1.5 [&_div]:text-fg [&>div]:text-[14px]">
        {parts.map((p, i) => p.kind === 'visual'
          ? <ChatVisual key={i} sessionId={sessionId!} file={p.file} title={p.title} />
          : <Prose key={i} text={p.text} onPath={onPath} />)}
        {/* Keep it in 2nd Brain (ADR-063): quiet until the reply is hovered or focused. */}
        <span className="flex opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100 motion-reduce:transition-none">
          <BrainDropButton eventId={m.id} className="-ml-1 mt-0.5" />
        </span>
      </div>
    )
  }
  if (m.kind === 'notice' && m.neighbour) return <NeighbourLine m={m} />
  if (m.kind === 'notice') return <NoticeLine m={m} />
  // On a phone, as in the app's Chat view: each call in plain words, in the text's face.
  return <ToolLine m={m} plain={plain || phone} />
}, (a, b) => a.sessionId === b.sessionId && a.origin === b.origin && a.plain === b.plain && a.phone === b.phone && !a.onSwitch === !b.onSwitch && a.m.id === b.m.id && a.m.text === b.m.text && a.m.result === b.m.result && a.m.failed === b.m.failed && a.m.exitCode === b.m.exitCode && a.m.neighbour?.waiting === b.m.neighbour?.waiting)

/**
 * A message between this session and another in the same checkout (ADR-123):
 * one quiet system line, "From Fix login: …" or "To Fix login: …", the whole
 * message behind it. One with a session in another repository on this
 * computer names it, "From Fix login (site): …" (issue #1267). A sent one
 * the other has not been given yet says so.
 */
export function NeighbourLine({ m }: { m: ChatMessage }) {
  const [open, setOpen] = useState(false)
  const n = m.neighbour!
  const long = (m.raw ?? '').trim() !== m.text
  const who = n.repo ? `${n.name} (${n.repo})` : n.name
  const head = n.dir === 'received' ? `From ${who}` : `To ${who}`
  const about = n.repo
    ? n.dir === 'received' ? `A message from a session in repository ${n.repo}, through Caprock` : `A message this session left for a session in repository ${n.repo}`
    : n.dir === 'received' ? 'A message from another session in this repository, through Caprock' : 'A message this session left for another in this repository'
  return (
    <div data-msg-id={m.id} data-neighbour-msg={n.dir} data-neighbour-repo={n.repo || undefined} className="py-0.5">
      <button
        type="button"
        aria-expanded={long ? open : undefined}
        onClick={() => long && setOpen((v) => !v)}
        title={`${about} · ${m.ts}`}
        className="flex w-full min-w-0 items-baseline gap-1.5 rounded-[6px] border-l-2 border-accent/50 px-2 py-1 max-sm:min-h-11 text-left text-[12px] text-fg-muted hover:bg-panel-2"
      >
        <span className="shrink-0 font-medium text-fg">{head}:</span>{' '}
        <span className="min-w-0 flex-1 truncate">{m.text}</span>
        {n.waiting && <>{' '}<span className="shrink-0 text-[11px] text-fg-faint" data-neighbour-waiting>waiting for its next step</span></>}
      </button>
      {open && (
        <p className="ml-3 whitespace-pre-wrap border-l border-border pl-2.5 text-[12px] text-fg-muted [overflow-wrap:anywhere]">{m.raw}</p>
      )}
    </div>
  )
}

/** What Claude Code told itself (a background task done, a reminder): one quiet line, the text behind it. */
/**
 * A request the agent ended on an error, under the prompt it failed on: the
 * reason in a line, and for a model the sign-in refused, Switch model.
 */
function FailureLine({ m, onSwitch }: { m: ChatMessage; onSwitch?: (m: ChatMessage) => void }) {
  return (
    <div data-msg-id={m.id} data-chat-failure className="flex flex-wrap items-center gap-x-3 gap-y-1.5 py-1.5" title={m.raw}>
      <p role="status" className="min-w-0 flex-1 text-[13px] leading-snug text-danger">{m.text}</p>
      {m.refusedModel && onSwitch && (
        <button type="button" data-chat-switch-model onClick={() => onSwitch(m)} className="min-h-10 shrink-0 rounded-full border border-border-strong bg-bg px-3.5 text-[14px] font-medium text-fg hover:bg-panel-2">
          Switch model
        </button>
      )}
    </div>
  )
}

function NoticeLine({ m }: { m: ChatMessage }) {
  const [open, setOpen] = useState(false)
  return (
    <div data-msg-id={m.id} className="py-0.5">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className="flex w-full min-w-0 items-center gap-1.5 rounded-[6px] px-1.5 py-1 max-sm:min-h-11 text-left text-[12px] text-fg-faint hover:bg-panel-2"
      >
        <ChevronIcon size={12} className={`transition-transform motion-reduce:transition-none ${open ? 'rotate-90' : ''}`} />
        <span className="min-w-0 flex-1 truncate">{m.text}</span>
      </button>
      {open && (
        <pre className="mono ml-5 max-h-[240px] overflow-auto whitespace-pre-wrap border-l border-border pl-2.5 text-[11.5px] text-fg-muted [overflow-wrap:anywhere]">{m.raw}</pre>
      )}
    </div>
  )
}

/**
 * A run of tool calls as one line (lib/toolGroups.ts; .ai/04-ui.md § Chat,
 * *Steps folded*): how many, what they did in plain words, one still
 * running or failed said at the end. A click opens them, each a ToolLine.
 */
function StepsLine({ calls, plain }: { calls: ChatMessage[]; plain: boolean }) {
  const [open, setOpen] = useState(false)
  const running = runningCount(calls)
  const failed = calls.filter((c) => c.failed).length
  return (
    <div data-steps={calls.length} data-steps-from={calls[0]!.id} className="py-0.5">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className="flex w-full min-w-0 items-center gap-1.5 rounded-[6px] px-1.5 py-1 max-sm:min-h-11 text-left text-[12.5px] text-fg-muted hover:bg-panel-2"
      >
        <ChevronIcon size={12} className={`transition-transform motion-reduce:transition-none ${open ? 'rotate-90' : ''}`} />
        <span className="min-w-0 flex-1 truncate">
          <span className="text-fg">{calls.length} steps</span>
          <span aria-hidden> · </span>
          {stepsSummary(calls)}
        </span>
        {running > 0 && <span className="shrink-0 text-[11px] text-fg-faint">running</span>}
        {failed > 0 && <span className="shrink-0 text-[11px] text-danger">{failed} failed</span>}
      </button>
      {open && (
        <div className="ml-3 border-l border-border pl-1.5">
          {calls.map((c) => <ToolLine key={c.id} m={c} plain={plain} />)}
        </div>
      )}
    </div>
  )
}

function ToolLine({ m, plain = false }: { m: ChatMessage; plain?: boolean }) {
  const [open, setOpen] = useState(false)
  const shownInput = toolInputText(m.tool ?? '', m.input)
  const result = m.result ?? ''
  return (
    <div data-msg-id={m.id} className="py-0.5">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className={`flex w-full min-w-0 items-center gap-1.5 rounded-[6px] px-1.5 py-1 max-sm:min-h-11 text-left text-[12.5px] hover:bg-panel-2 ${m.failed ? 'text-danger' : 'text-fg-muted'}`}
      >
        <ChevronIcon size={12} className={`transition-transform motion-reduce:transition-none ${open ? 'rotate-90' : ''}`} />
        {plain
          ? <span className="min-w-0 flex-1 truncate" title={m.text}>{donePhrase(m.tool ?? '', m.input)}</span>
          : <span className="mono min-w-0 flex-1 truncate">{m.text}</span>}
        {m.interrupted ? (
          <span className="shrink-0 text-[11px] text-fg-faint">interrupted</span>
        ) : m.result === undefined && <span className="shrink-0 text-[11px] text-fg-faint">running</span>}
        {m.failed && <span className="shrink-0 text-[11px]">{m.exitCode ? `exit ${m.exitCode}` : 'failed'}</span>}
      </button>
      {open && (
        <div className="ml-5 grid gap-1.5 border-l border-border pl-2.5 pb-1">
          <pre className="mono max-h-[240px] overflow-auto whitespace-pre-wrap text-[12px] text-fg [overflow-wrap:anywhere]">{shownInput}</pre>
          {result && (
            <pre className="mono max-h-[320px] overflow-auto whitespace-pre-wrap text-[12px] text-fg-muted [overflow-wrap:anywhere]">
              {result.length > RESULT_CAP ? `${result.slice(0, RESULT_CAP)}\n… ${result.length - RESULT_CAP} more characters` : result}
            </pre>
          )}
        </div>
      )}
    </div>
  )
}

/**
 * The agent at work (.ai/04-ui.md § Chat, *Working*): from the prompt until
 * its Stop, one line under the conversation says it is working, for how
 * long, and the call it runs — or that it waits on your permission. Its own
 * one-second clock, so the conversation does not redraw with it. A turn with
 * no event for STALL_MS is not called work: it says when the agent last
 * answered, with *Send again* and *Open terminal* (*Stalled*) — unless a
 * call is running: a build or a test suite can run for half an hour with
 * nothing logged, and *Running make e2e 23:10* is the honest line for it.
 */
function ChatWorking({ sessionId, turn, agent, waiting, onSendAgain, onOpenTerminal }: {
  sessionId: string
  turn: TurnState | null
  agent: string
  waiting: boolean
  onSendAgain?: (text: string) => void
  onOpenTerminal: () => void
}) {
  const now = useNow(1000)
  const since = turn ? Date.parse(turn.since) : NaN
  const [, redraw] = useState(0)
  if (!waiting && turn && !turn.step && turn.last > 0 && now - turn.last >= STALL_MS) {
    const key = stallKey(sessionId, turn)
    if (dismissedStalls.has(key)) {
      return (
        <div role="status" data-chat-working="stalled-dismissed" className="flex min-w-0 items-center gap-2 py-2 text-[13px] text-fg-faint">
          <span aria-hidden className="h-2 w-2 shrink-0 rounded-full bg-warn/60" />
          <span className="min-w-0 truncate">No reply from {agent} since {clockOrDate(turn.last, now)}</span>
        </div>
      )
    }
    return (
      <ChatStalled
        turn={turn}
        agent={agent}
        now={now}
        onSendAgain={onSendAgain}
        onOpenTerminal={onOpenTerminal}
        onDismiss={() => { dismissedStalls.add(key); redraw((n) => n + 1) }}
      />
    )
  }
  const clock = Number.isFinite(since) ? fmtElapsed(now - since) : ''
  const text = waiting ? 'Waiting for your permission' : turn?.step ? turn.step : `${agent} is thinking…`
  return (
    <div role="status" aria-live="polite" data-chat-working={waiting ? 'permission' : 'working'} className="flex min-w-0 items-center gap-2 py-2 text-[13px] text-fg-muted">
      {waiting ? (
        <span aria-hidden className="h-2 w-2 shrink-0 rounded-full bg-warn" />
      ) : (
        <span aria-hidden className="h-3.5 w-3.5 shrink-0 animate-spin rounded-full border-2 border-border-strong border-t-accent motion-reduce:animate-none" />
      )}
      <span className={`min-w-0 truncate ${waiting ? 'font-medium text-warn' : ''}`}>{text}</span>
      {clock && <span className="num shrink-0 text-fg-faint">{clock}</span>}
    </div>
  )
}

/** "22:20" today, else "20 Nov 22:20". */
function clockOrDate(ms: number, now: number): string {
  const d = new Date(ms)
  const time = dateWords(d, 'en-GB', { hour: '2-digit', minute: '2-digit' })
  return d.toDateString() === new Date(now).toDateString() ? time : `${dateWords(d, 'en-GB', { day: 'numeric', month: 'short' })} ${time}`
}

/** How long it has been quiet, in the largest whole unit: "20 minutes", "3 hours", "2 days". */
function quietFor(ms: number): string {
  const m = Math.floor(ms / 60_000)
  const [n, unit] = m < 60 ? [m, 'minute'] : m < 48 * 60 ? [Math.floor(m / 60), 'hour'] : [Math.floor(m / 1440), 'day']
  return `${n} ${unit}${n === 1 ? '' : 's'}`
}

/**
 * Stalled cards put away with Dismiss, by the quiet stretch they named: kept
 * for the life of the page, so the card stays away when the chat is opened
 * again, and comes back only when the agent stirs and then falls quiet anew.
 */
const dismissedStalls = new Set<string>()

function stallKey(sessionId: string, turn: TurnState): string {
  return `${sessionId}|${turn.since}|${turn.last}`
}

/** An open turn with no sign of life: what happened, the two ways on, and Dismiss. */
function ChatStalled({ turn, agent, now, onSendAgain, onOpenTerminal, onDismiss }: {
  turn: TurnState
  agent: string
  now: number
  onSendAgain?: (text: string) => void
  onOpenTerminal: () => void
  onDismiss: () => void
}) {
  const [sent, setSent] = useState(false)
  return (
    <div role="status" data-chat-working="stalled" className="my-1.5 grid gap-1.5 rounded-[10px] border border-warn/40 bg-warn/10 px-3 py-2.5 text-[13px]">
      <p className="font-medium text-warn">No reply from {agent} since {clockOrDate(turn.last, now)}</p>
      <p className="text-[12.5px] text-fg-muted">Nothing has happened in this session for {quietFor(now - turn.last)}. The request may have stalled.</p>
      <div className="mt-0.5 flex flex-wrap gap-2">
        {onSendAgain && turn.text.trim() && (
          <button
            type="button"
            className="min-h-[32px] rounded-[7px] bg-accent px-3 text-[13px] font-medium text-bg hover:brightness-110 disabled:opacity-50 max-sm:min-h-11"
            disabled={sent}
            onClick={() => { setSent(true); onSendAgain(turn.text) }}
          >
            {sent ? 'Sent' : 'Send again'}
          </button>
        )}
        <button type="button" className="min-h-[32px] rounded-[7px] border border-border px-3 text-[13px] text-fg hover:bg-panel-2 max-sm:min-h-11" onClick={onOpenTerminal}>Open terminal</button>
        <button type="button" className="ml-auto min-h-[32px] rounded-[7px] px-3 text-[13px] text-fg-muted hover:bg-panel-2 hover:text-fg max-sm:min-h-11" aria-label="Dismiss the no-reply notice" onClick={onDismiss}>Dismiss</button>
      </div>
    </div>
  )
}

/**
 * The app's chat as a reading column: no wider than a comfortable line on a
 * wide window, centred by its padding so the scrollbar stays at the edge.
 */
const DESK_COLUMN = 'px-[max(12px,calc((100%-780px)/2))]'

/** An answer given from the question's card: what was chosen, and how it went. */
interface QuestionAnswer {
  /** The AskUserQuestion message it answers. */
  id: number
  /** The option's label, or the text sent on the Other row. */
  chosen: string
  phase: 'sending' | 'sent' | 'failed'
  why?: string
}

/**
 * A question the agent asks with options (AskUserQuestion), while it waits.
 * A single single-select question in a Claude Code session this device can
 * type into is answered here (ADR-096, on the chat since 2026-12-07): each
 * option a button, and *Other…* for an answer in words. The daemon reads the
 * screen before it presses anything; when it refuses, the card says why and
 * keeps the way to the terminal. Several questions, a multi-select, or a
 * session the chat cannot type into stay read-only: answered in the terminal.
 */
function QuestionLine({ m, tap, answer, phone, onAnswer, onOpenTerminal }: {
  m: ChatMessage
  tap: Tappable | null
  answer: QuestionAnswer | null
  phone: boolean
  onAnswer: (a: { option: number } | { text: string }, chosen: string) => Promise<boolean>
  onOpenTerminal?: () => void
}) {
  const [otherOpen, setOtherOpen] = useState(false)
  const [draft, setDraft] = useState('')
  const terminal = onOpenTerminal && <button type="button" className="link" onClick={onOpenTerminal}>Open in Terminal</button>
  if (!tap) {
    const qs = questionsOf(m.input)
    return (
      <div data-chat-question className="my-1.5 grid gap-1 rounded-[10px] border border-accent/50 bg-accent/10 px-3 py-2 text-[13px] text-fg">
        {qs.length ? qs.map((q, i) => (
          <div key={i} className="grid gap-0.5">
            <p className="font-medium">{q.question}</p>
            {q.options.length > 0 && <p className="text-[12.5px] text-fg-muted">{q.options.join(' · ')}</p>}
          </div>
        )) : <p className="font-medium">The agent asks you a question.</p>}
        <p className="text-[12px] text-fg-muted">
          Answered in the terminal{terminal ? ' · ' : '.'}
          {terminal}
        </p>
      </div>
    )
  }
  const sending = answer?.phase === 'sending'
  const sent = answer?.phase === 'sent'
  const tall = phone ? 'min-h-[44px]' : 'min-h-[32px]'
  const sendOther = () => {
    const text = draft.trim()
    if (!text) return
    void onAnswer({ text }, text).then((ok) => { if (ok) { setDraft(''); setOtherOpen(false) } })
  }
  return (
    <div data-chat-question data-answerable className="my-1.5 grid min-w-0 gap-2 rounded-[10px] border border-accent/50 bg-accent/10 px-3 py-2 text-[13px] text-fg">
      <p className="font-medium [overflow-wrap:anywhere]">{tap.question}</p>
      {sent ? (
        <p role="status" className="text-[13px] [overflow-wrap:anywhere]" data-question-chosen>
          <span className="text-fg-muted">Answered: </span>{answer.chosen}
        </p>
      ) : (
        <div role="group" aria-label="Answer the question" className="flex min-w-0 flex-wrap gap-1.5">
          {tap.options.map((o, i) => (
            <button
              key={i}
              type="button"
              disabled={sending}
              aria-busy={sending && answer.chosen === o.label}
              onClick={() => void onAnswer({ option: i }, o.label)}
              className={`${tall} max-w-full rounded-[8px] border ${o.recommended ? 'border-accent' : 'border-border-strong'} bg-panel px-3 py-1 text-left text-[13px] text-fg [overflow-wrap:anywhere] hover:bg-panel-2 disabled:opacity-60`}
            >
              {o.label}{o.recommended && <span className="text-fg-muted"> · Recommended</span>}
            </button>
          ))}
          {tap.other && !otherOpen && (
            <button type="button" disabled={sending} onClick={() => setOtherOpen(true)} className={`${tall} rounded-[8px] border border-dashed border-border-strong px-3 py-1 text-[13px] text-fg-muted hover:text-fg disabled:opacity-60`}>
              Other…
            </button>
          )}
        </div>
      )}
      {tap.other && otherOpen && !sent && (
        <form className="flex min-w-0 gap-1.5" onSubmit={(e) => { e.preventDefault(); sendOther() }}>
          <input
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Escape') { e.preventDefault(); setOtherOpen(false) } }}
            aria-label="Your answer"
            placeholder="Your answer"
            autoFocus
            disabled={sending}
            className={`input ${tall} min-w-0 flex-1`}
            style={{ fontSize: 16 }}
          />
          <button type="submit" disabled={sending || !draft.trim()} className={`${tall} shrink-0 rounded-sm bg-accent px-3 text-[13px] font-medium text-bg hover:brightness-110 disabled:opacity-50`}>
            Send
          </button>
        </form>
      )}
      <p role="status" aria-live="polite" className={`text-[12px] ${answer?.phase === 'failed' ? 'text-danger' : 'text-fg-muted'}`}>
        {sending ? 'Answering…'
          : sent ? 'Sent to the agent.'
          : answer?.phase === 'failed' ? <>Not answered: {answer.why}{terminal ? ' · ' : ''}{terminal}</>
          : <>Or answer in the terminal{terminal ? ' · ' : '.'}{terminal}</>}
      </p>
    </div>
  )
}

/** A pasted block longer than this many lines is folded. */
const PASTE_FOLD_LINES = 6

/** A prompt as typed: the person's words as they are, each paste as a quiet block. */
function PromptText({ text, eventId }: { text: string; eventId: number }) {
  const parts = promptParts(text)
  if (parts.length === 0) return <LinkedText text={text} />
  return (
    <>
      {parts.map((p, i) => (p.kind === 'text' ? <PromptWords key={i} text={p.text} eventId={eventId} /> : <PastedBlock key={i} text={p.text} lines={p.lines} />))}
    </>
  )
}

/** The person's own words, each video path in them a tile (VideoTile) and
 *  any other file a chip (FileChip, .ai/04-ui.md § File chips). */
function PromptWords({ text, eventId }: { text: string; eventId: number }) {
  const parts = videoTiles() ? videoParts(text) : []
  if (!parts.some((p) => p.kind === 'video')) return <span><FileText text={text} /></span>
  return (
    <>
      {parts.map((p, i) => {
        if (p.kind === 'video') return <VideoTile key={i} eventId={eventId} path={p.path} raw={p.raw} />
        const t = p.text.trim()
        return t ? <span key={i}><FileText text={t} /></span> : null
      })}
    </>
  )
}

function PastedBlock({ text, lines }: { text: string; lines: number }) {
  const [open, setOpen] = useState(false)
  const long = lines > PASTE_FOLD_LINES
  const shown = long && !open ? text.split('\n').slice(0, PASTE_FOLD_LINES).join('\n') : text
  return (
    <div data-pasted className="min-w-0 rounded-[8px] border border-border bg-bg/60 px-2.5 py-1.5 text-[12.5px] leading-snug text-fg-muted">
      <div className="text-[11px] uppercase tracking-wide text-fg-faint">Pasted{lines ? ` · ${lines} line${lines === 1 ? '' : 's'}` : ''}</div>
      {text && <div className="mono mt-0.5 whitespace-pre-wrap [overflow-wrap:anywhere]">{shown}</div>}
      {long && (
        <button type="button" className="link mt-0.5 text-[12px]" onClick={() => setOpen((v) => !v)}>
          {open ? 'Show less' : `Show ${lines - PASTE_FOLD_LINES} more lines`}
        </button>
      )}
    </div>
  )
}

/** Your message the moment you send it, with its state under it (lib/outgoing). */
function OutgoingBubble({ o, origin, state, onRetry, onEdit, onDismiss, onOpenTerminal, phone = false }: {
  origin?: string
  /** Shows the session's terminal, where an agent that never took a message in shows why. */
  onOpenTerminal?: () => void
  o: Outgoing
  state: OutState
  onRetry?: () => void
  onEdit?: () => void
  onDismiss: () => void
  phone?: boolean
}) {
  const queued = state === 'queued'
  const untaken = state === 'untaken'
  const failed = state === 'failed'
  // Its turn ended and no record carries it: it went, and the transcript
  // will not show it (lib/outgoing). An end state, said plainly, not a wait.
  const unrecorded = state === 'unrecorded'
  const btn = `min-h-[32px] px-1 text-[12px] underline underline-offset-2 ${phone ? 'max-sm:min-h-11' : ''}`
  return (
    <div data-outgoing={state} className={`flex justify-end py-1.5 ${phone ? 'chat-sent-in' : ''}`}>
      <div className={`grid max-w-[85%] min-w-0 gap-1 rounded-[12px] rounded-br-[4px] px-3 py-2 ${failed ? 'border border-dashed border-danger/60 bg-panel-2' : unrecorded || untaken ? 'border border-dashed border-border-strong bg-panel-2' : queued ? 'border border-border-strong bg-panel-2' : 'bg-panel-2'} ${phone ? 'text-[16px] leading-[1.5]' : 'text-[14px] leading-relaxed'} text-fg`}>
        {origin && <div className="text-[11px] text-fg-faint" data-outgoing-origin>{origin}</div>}
        <div className="whitespace-pre-wrap [overflow-wrap:anywhere]"><FileText text={o.text} /></div>
        <div role="status" aria-live="polite" className={`flex flex-wrap items-center justify-end gap-x-2 text-[11.5px] ${failed ? 'text-danger' : queued || unrecorded || untaken ? 'text-fg-muted' : 'text-fg-faint'}`}>
          {queued && <span aria-hidden className="h-1.5 w-1.5 shrink-0 rounded-full bg-warn" />}
          {failed ? (
            <>
              <span className="mr-auto" title={o.why}>Not sent</span>
              {onRetry && <button type="button" className={`${btn} font-medium text-accent no-underline`} onClick={onRetry}>Retry</button>}
              {onEdit && <button type="button" className={`${btn} text-fg-muted`} onClick={onEdit}>Edit</button>}
              <button type="button" className={`${btn} text-fg-muted`} onClick={onDismiss}>Dismiss</button>
            </>
          ) : untaken ? (
            <>
              <span className="mr-auto" title="No turn is running and the session recorded no prompt: the agent is likely on a screen of its own, such as signing in">{outLabel(state)}</span>
              {onOpenTerminal && <button type="button" className={`${btn} font-medium text-accent no-underline`} onClick={onOpenTerminal}>Show terminal</button>}
            </>
          ) : unrecorded ? (
            <>
              <span className="mr-auto" title="Its turn ended and the session recorded no prompt with these words: Claude Code took it in, or dropped it">{outLabel(state)}</span>
              <button type="button" className={`${btn} text-fg-muted`} onClick={onDismiss}>Dismiss</button>
            </>
          ) : <span>{outLabel(state)}</span>}
        </div>
        {failed && o.why && <div className="truncate text-right text-[11px] text-fg-faint" title={o.why}>{o.why}</div>}
      </div>
    </div>
  )
}
