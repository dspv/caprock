/**
 * One person watching one session by a live link (ADR-132): joins with a
 * name, keeps the stream open through drops, and holds what the page draws.
 * It can ask the computer three things — let me in, what is new, what came
 * before — because the link's handler there answers nothing else
 * (internal/liveshare/serve.go).
 */
import { Channel, channelFetch, type ChannelState, type Problem } from '../transport'
import { forgetSeen } from '../lastseen'
import type { WatchLink } from './link'

export interface WatchState {
  title: string
  project?: string
  agent?: string
  model?: string
  health: string
  phrase?: string
  waiting?: { reason: string; tool?: string; detail?: string; prompt?: string; whole?: boolean }
  cost_usd?: number
}

export interface WatchMessage {
  id: number
  kind: 'user' | 'assistant' | 'tool'
  text: string
  at: string
}

/** What this person may do now (internal/liveshare/people.go You). */
export interface You {
  member?: boolean
  right?: 'suggest' | 'control'
  may_type?: boolean
  driving?: boolean
  driver?: string
  pass?: { id: string; name: string }[]
  waiting?: string[]
}

/** Why something sent did not count. */
export type InputError = 'right' | 'driving' | 'waiting' | 'input' | 'session' | 'gone' | 'partly' | 'unreachable'

/** Why nothing is shown any more. */
export type EndWhy = 'stopped' | 'expired' | 'removed'
/** Why a name was not let in. */
export type JoinError = 'closed' | 'full' | 'name' | 'pass' | 'unreachable'

export interface WatchView {
  phase: 'name' | 'watching' | 'ended'
  why?: EndWhy
  name: string
  joining: boolean
  joinError?: JoinError
  state?: WatchState
  messages: WatchMessage[]
  more: boolean
  loadingMore: boolean
  expiresAt?: string
  link: ChannelState
  problem: Problem
  you: You
  /** Something of theirs is on its way. */
  sending: boolean
  inputError?: InputError
}

interface Frame {
  type: 'view' | 'beat' | 'end'
  reset?: boolean
  more?: boolean
  state?: WatchState
  messages?: WatchMessage[]
  expires_at?: string
  why?: EndWhy
  you?: You
}

/** The computer says something every 5 s; silence this long is a dead stream. */
export const SILENT_MS = 20_000
/** Between two tries of a stream that ended without saying why. */
export const AGAIN_MS = 1_500

const NAME_KEY = 'caprock.watch.name'
const tokenKey = (id: string) => `caprock.watch.${id}`

function kept(key: string): string {
  try { return localStorage.getItem(key) ?? '' } catch { return '' }
}
function keep(key: string, v: string) {
  try {
    if (v) localStorage.setItem(key, v)
    else localStorage.removeItem(key)
  } catch { /* private window: the name is asked again after a reload */ }
}

export function mergeMessages(have: readonly WatchMessage[], got: readonly WatchMessage[]): WatchMessage[] {
  const by = new Map(have.map((m) => [m.id, m]))
  for (const m of got) by.set(m.id, m)
  return [...by.values()].sort((a, b) => a.id - b.id)
}

const INPUT_ERRORS: readonly string[] = ['right', 'driving', 'waiting', 'input', 'session', 'gone', 'partly']
const isInputError = (w: unknown): w is InputError => typeof w === 'string' && INPUT_ERRORS.includes(w)
const isEnd = (w: unknown): w is EndWhy => w === 'stopped' || w === 'expired' || w === 'removed'

export class Watcher {
  view: WatchView
  private token: string
  private readonly ch: Channel
  private readonly subs = new Set<() => void>()
  private abort: AbortController | null = null
  private again: ReturnType<typeof setTimeout> | null = null
  private closed = false
  private off: () => void

  /** The team's word for who this is, until it is used. */
  private pass: string

  constructor(private readonly link: WatchLink, channel?: Channel) {
    this.pass = link.pass
    this.token = kept(tokenKey(link.id))
    this.ch = channel ?? new Channel({ id: link.id, key: link.key, relay: link.relay, name: 'Caprock', token: '' })
    this.view = {
      phase: this.token && !link.pass ? 'watching' : 'name', name: kept(NAME_KEY), joining: false,
      messages: [], more: false, loadingMore: false, link: this.ch.state, problem: this.ch.problem, you: {}, sending: false,
    }
    this.off = this.ch.onState(() => {
      this.set({ link: this.ch.state, problem: this.ch.problem })
      if (this.ch.state === 'open') this.follow()
    })
  }

  start() {
    void this.ch.connect().catch(() => { /* the channel tries again and says why */ })
  }

  close() {
    this.closed = true
    this.off()
    this.stopStream()
    this.ch.close()
    // The channel notes when it last heard each computer; a link is not one of this browser's.
    forgetSeen(this.link.id)
  }

  subscribe = (fn: () => void) => {
    this.subs.add(fn)
    return () => { this.subs.delete(fn) }
  }
  get = () => this.view

  wake() { this.ch.wake() }
  wentOffline() { this.ch.wentOffline() }
  retry() { void this.ch.retryNow().catch(() => { /* scheduled again */ }) }

  private set(p: Partial<WatchView>) {
    if (this.closed) return
    this.view = { ...this.view, ...p }
    for (const fn of this.subs) fn()
  }

  private ask(path: string, init: RequestInit = {}): Promise<Response> {
    return channelFetch(this.ch, `https://machine${path}`, { ...init, headers: { ...init.headers, ...(this.token ? { 'X-Caprock-Device': this.token } : {}) } })
  }

  async join(name: string): Promise<void> {
    if (this.view.joining) return
    this.set({ joining: true, joinError: undefined })
    try {
      const res = await this.ask('/v1/watch/join', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ secret: this.link.secret, name, ...(this.pass ? { pass: this.pass } : {}) }) })
      const out = (await res.json().catch(() => ({}))) as { token?: string; name?: string; error?: string }
      if (res.ok && out.token) {
        this.token = out.token
        keep(tokenKey(this.link.id), out.token)
        if (this.pass) this.dropPass()
        else keep(NAME_KEY, name)
        this.set({ phase: 'watching', name: out.name ?? name, joining: false })
        this.follow()
        return
      }
      if (isEnd(out.error)) { this.end(out.error); return }
      if (out.error === 'pass') {
        // Old, used or not this team's: they can still watch under a name.
        this.dropPass()
        this.set({ joining: false, joinError: 'pass', ...(this.token ? { phase: 'watching' as const } : {}) })
        this.follow()
        return
      }
      this.set({ joining: false, joinError: out.error === 'closed' || out.error === 'full' || out.error === 'name' ? out.error : 'unreachable' })
    } catch {
      this.set({ joining: false, joinError: 'unreachable' })
    }
  }

  private dropPass() {
    this.pass = ''
    // Out of the address too: a reload must not offer it again.
    try { history.replaceState(null, '', location.href.replace(/([?&])p=[^&]*&?/, '$1').replace(/[?&]$/, '')) } catch { /* no history here */ }
  }

  /** Posts one input; true when it was taken. */
  private async input(path: string, body: unknown): Promise<boolean> {
    if (this.view.sending) return false
    this.set({ sending: true, inputError: undefined })
    try {
      const res = await this.ask(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      const out = (await res.json().catch(() => ({}))) as { error?: string }
      if (isEnd(out.error)) { this.end(out.error); return false }
      this.set({ sending: false, inputError: res.ok ? undefined : isInputError(out.error) ? out.error : 'unreachable' })
      return res.ok
    } catch {
      this.set({ sending: false, inputError: 'unreachable' })
      return false
    }
  }
  say(text: string) { return this.input('/v1/watch/say', { text }) }
  answer(prompt: string, allow: boolean) { return this.input('/v1/watch/answer', { prompt, allow }) }
  /** Hands the driver's place to another person, or back to the owner (''). */
  passTo(to: string) { return this.input('/v1/watch/driver', { to }) }

  private end(why: EndWhy) {
    this.token = ''
    keep(tokenKey(this.link.id), '')
    this.stopStream()
    // Nothing of the session stays on the page once it may not be seen.
    this.set({ phase: 'ended', why, joining: false, sending: false, you: {}, state: undefined, messages: [], more: false })
    this.ch.close()
    forgetSeen(this.link.id)
  }

  private stopStream() {
    this.abort?.abort()
    this.abort = null
    if (this.again) clearTimeout(this.again)
    this.again = null
  }

  /** Opens the stream when there is none: on every connection and after a drop. */
  private follow() {
    if (this.closed || !this.token || this.view.phase !== 'watching' || this.abort || this.ch.state !== 'open') return
    if (this.again) { clearTimeout(this.again); this.again = null }
    const abort = new AbortController()
    this.abort = abort
    void this.read(abort).catch(() => { /* dropped */ }).finally(() => {
      if (this.abort !== abort) return
      this.abort = null
      if (this.closed || this.view.phase !== 'watching') return
      this.again = setTimeout(() => { this.again = null; this.follow() }, AGAIN_MS)
    })
  }

  private async read(abort: AbortController) {
    const res = await this.ask('/v1/watch/stream', { signal: abort.signal })
    if (!res.ok || !res.body) {
      const out = (await res.json().catch(() => ({}))) as { error?: string }
      if (isEnd(out.error)) this.end(out.error)
      return
    }
    const reader = res.body.getReader()
    const dec = new TextDecoder()
    let rest = ''
    let quiet: ReturnType<typeof setTimeout> | undefined
    const heard = () => {
      clearTimeout(quiet)
      quiet = setTimeout(() => { void reader.cancel().catch(() => {}); this.ch.wake() }, SILENT_MS)
    }
    const stop = () => { void reader.cancel().catch(() => {}) }
    abort.signal.addEventListener('abort', stop)
    try {
      heard()
      for (;;) {
        const { done, value } = await reader.read()
        if (done || abort.signal.aborted) return
        heard()
        rest += dec.decode(value, { stream: true })
        const lines = rest.split('\n')
        rest = lines.pop() ?? ''
        for (const l of lines) if (l) this.apply(JSON.parse(l) as Frame)
      }
    } finally {
      clearTimeout(quiet)
      abort.signal.removeEventListener('abort', stop)
    }
  }

  private apply(f: Frame) {
    if (f.type === 'end') { this.end(f.why ?? 'stopped'); return }
    if (f.type !== 'view') return
    if (f.you) this.set({ you: f.you })
    const got = f.messages ?? []
    if (f.reset) {
      // A reconnect: earlier pages already read stay when the new page
      // reaches them, and go when messages in between were missed.
      const first = got[0]?.id
      const last = this.view.messages[this.view.messages.length - 1]?.id
      const joined = first !== undefined && last !== undefined && last >= first
      const older = joined ? this.view.messages.filter((m) => m.id < first) : []
      this.set({
        messages: mergeMessages(older, got), more: older.length ? this.view.more : !!f.more,
        expiresAt: f.expires_at, ...(f.state ? { state: f.state } : {}),
      })
      return
    }
    this.set({ ...(got.length ? { messages: mergeMessages(this.view.messages, got) } : {}), ...(f.state ? { state: f.state } : {}) })
  }

  /** One page of what was said earlier. */
  async earlier(): Promise<void> {
    const first = this.view.messages[0]?.id
    if (first === undefined || this.view.loadingMore || !this.view.more) return
    this.set({ loadingMore: true })
    try {
      const res = await this.ask(`/v1/watch/messages?before=${first}`)
      const out = (await res.json().catch(() => ({}))) as { messages?: WatchMessage[]; more?: boolean; error?: string }
      if (res.ok) this.set({ messages: mergeMessages(this.view.messages, out.messages ?? []), more: !!out.more, loadingMore: false })
      else if (isEnd(out.error)) this.end(out.error)
      else this.set({ loadingMore: false })
    } catch {
      this.set({ loadingMore: false })
    }
  }
}
