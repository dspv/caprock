/**
 * A session somebody shared by a live link (ADR-132), in any browser: a name,
 * then the conversation as it goes. No Caprock, no account. Read-only, unless
 * the owner let this person, confirmed by the team's server, suggest or type.
 *
 * It draws words and nothing else: the text comes from an agent and whatever
 * it read, so it goes through components/Prose, which builds elements and
 * never HTML, loads no image and links http(s) alone.
 */
import { memo, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type FormEvent, type ReactNode } from 'react'
import { ProseDoc } from '@/components/Prose'
import { extTitle } from '@/lib/externalLinks'
import { fmtUSD } from '@/lib/format'
import { parseWatchLink, passName } from './link'
import { Watcher, type EndWhy, type InputError, type JoinError, type WatchMessage, type WatchState, type WatchView } from './watcher'
import { dateWords } from '../../lib/dateformat'

const link = parseWatchLink(window.location.hash)
const watcher = link ? new Watcher(link) : null
const member = link ? passName(link.pass) : ''

// Another link opened in this tab changes only the hash.
window.addEventListener('hashchange', () => window.location.reload())

export default function WatchPage() {
  useEffect(() => {
    if (!watcher) return
    watcher.start()
    const shown = () => { if (document.visibilityState === 'visible') watcher.wake() }
    const online = () => watcher.wake()
    const offline = () => watcher.wentOffline()
    document.addEventListener('visibilitychange', shown)
    window.addEventListener('online', online)
    window.addEventListener('offline', offline)
    return () => {
      document.removeEventListener('visibilitychange', shown)
      window.removeEventListener('online', online)
      window.removeEventListener('offline', offline)
    }
  }, [])
  if (!watcher) {
    return (
      <Notice title="This link is not whole">
        <p>Part of it was cut off, perhaps by the app it was sent in. Ask for it again, and copy all of it.</p>
      </Notice>
    )
  }
  return <Watch w={watcher} member={member} />
}

export function Watch({ w, member = '' }: { w: Watcher; member?: string }) {
  const v = useSyncExternalStore(w.subscribe, w.get)
  useEffect(() => {
    document.title = v.state?.title ? `${v.state.title} · live` : 'Live session · Caprock'
  }, [v.state?.title])
  if (v.phase === 'ended') return <Ended why={v.why ?? 'stopped'} />
  if (v.phase === 'name') return <NameForm v={v} member={v.joinError === 'pass' ? '' : member} onJoin={(n) => { void w.join(n) }} onRetry={() => w.retry()} />
  return <Live w={w} v={v} onEarlier={() => { void w.earlier() }} onRetry={() => w.retry()} />
}

function Notice({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="mx-auto grid min-h-dvh max-w-[440px] content-center gap-3 px-5 py-10 text-[16px] leading-[1.55] text-fg-muted">
      <h1 className="text-[24px] font-semibold leading-tight tracking-[-0.01em] text-fg">{title}</h1>
      {children}
      <Credit />
    </main>
  )
}

function Credit() {
  return (
    <p className="mt-4 text-[13px] text-fg-faint">
      Shared with <a className="text-fg-muted underline hover:text-fg" href="https://caprock.dev" target="_blank" rel="noopener noreferrer" title={extTitle('caprock.dev')}>Caprock</a>, encrypted from their computer to this page.
    </p>
  )
}

const ENDED: Record<EndWhy, { title: string; text: string }> = {
  stopped: { title: 'Sharing has stopped', text: 'The owner stopped sharing this session. Ask them for a new link to go on watching.' },
  expired: { title: 'This link has expired', text: 'Its time ran out. Ask the owner for a new one to go on watching.' },
  removed: { title: 'You can’t watch this any more', text: 'The owner removed you from this session.' },
}

function Ended({ why }: { why: EndWhy }) {
  return <Notice title={ENDED[why].title}><p>{ENDED[why].text}</p></Notice>
}

const JOIN_ERROR: Record<JoinError, string> = {
  closed: 'This link takes nobody new any more. Ask the owner for the current one.',
  full: 'Too many people have joined by this link. Ask the owner for a new one.',
  name: 'Type a name first.',
  pass: 'Your team’s word for who you are was too old, or not from the owner’s team. Open the link again from your Caprock, or just watch under a name.',
  unreachable: 'The computer did not answer. Try again.',
}

/** What is wrong with the connection, in a person's words; '' while it is fine or still being made. */
export function linkTrouble(v: Pick<WatchView, 'link' | 'problem'>): string {
  if (v.link === 'open') return ''
  switch (v.problem) {
    case 'no-internet': return 'This device is offline.'
    case 'relay-unreachable': return 'The relay can’t be reached. A VPN or a company network may be blocking it.'
    case 'machine-offline':
    case 'wrong-machine': return 'Either the link has ended, or the computer sharing this session is asleep or offline.'
    case 'no-answer': return 'The computer sharing this session is not answering. It may be asleep.'
    case 'lost': return 'Reconnecting…'
    default: return ''
  }
}

function NameForm({ v, member, onJoin, onRetry }: { v: WatchView; member: string; onJoin: (name: string) => void; onRetry: () => void }) {
  const [name, setName] = useState(v.name)
  const trouble = linkTrouble(v)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (member) onJoin(member)
    else if (name.trim()) onJoin(name.trim())
  }
  return (
    <Notice title="Watch a session live">
      <p>Someone shared a coding agent’s session with you. You will see it as it goes; you can’t type into it or change anything unless the owner lets you.</p>
      <form onSubmit={submit} className="mt-1 grid gap-2">
        {member ? <p className="text-fg">You join as <b className="font-semibold">{member}</b>, confirmed by your team’s server.</p> : <label className="grid gap-1.5 text-[14px] font-medium text-fg">
          Your name
          <input
            autoFocus
            value={name}
            maxLength={40}
            autoComplete="name"
            onChange={(e) => setName(e.target.value)}
            className="h-[46px] rounded-[9px] border border-border-strong bg-panel px-3 text-[16px] font-normal text-fg outline-none focus:border-accent"
          />
        </label>}
        <p className="text-[13px] text-fg-faint">The owner sees this name and when you are watching.</p>
        <button type="submit" disabled={!(member || name.trim()) || v.joining || v.link !== 'open'} className="h-[46px] rounded-[9px] bg-accent text-[16px] font-semibold text-panel hover:brightness-110 disabled:opacity-50">
          {v.joining ? 'Joining…' : v.link === 'open' || trouble ? 'Watch' : 'Connecting…'}
        </button>
      </form>
      {v.joinError && <p role="alert" className="text-danger">{JOIN_ERROR[v.joinError]}</p>}
      {trouble && <Trouble text={trouble} onRetry={onRetry} />}
    </Notice>
  )
}

function Trouble({ text, onRetry }: { text: string; onRetry: () => void }) {
  return (
    <p role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[14px] text-warn">
      <span className="min-w-0 flex-1 basis-[220px]">{text}</span>
      <button type="button" onClick={onRetry} className="min-h-[36px] rounded-[8px] border border-border-strong px-3 text-fg hover:bg-panel-2">Try now</button>
    </p>
  )
}

export function agentWord(agent?: string): string {
  if (!agent) return 'Claude'
  return agent.charAt(0).toUpperCase() + agent.slice(1)
}

const HEALTH: Record<string, { text: string; dot: string }> = {
  working: { text: 'Working', dot: 'bg-ok' },
  idle: { text: 'Idle', dot: 'bg-fg-faint' },
  done: { text: 'Finished its turn', dot: 'bg-ok' },
  looping: { text: 'Repeating itself', dot: 'bg-danger' },
  error: { text: 'Stopped on an error', dot: 'bg-danger' },
  ended: { text: 'Session ended', dot: 'bg-fg-faint' },
  'waiting-on-you': { text: 'Waiting for the owner', dot: 'bg-warn' },
}

/** What the session waits for, or '' when it waits for nobody. */
export function waitingLine(s?: WatchState): string {
  const w = s?.waiting
  if (!w) return ''
  switch (w.reason) {
    case 'permission': return w.tool ? `Waiting for the owner to allow ${w.tool}` : 'Waiting for the owner’s permission'
    case 'plan': return 'Waiting for the owner to approve a plan'
    case 'error': return 'Stopped, waiting for the owner'
    default: return 'Waiting for the owner to answer'
  }
}

function when(iso: string): string {
  const d = new Date(iso)
  const time = dateWords(d, [], { hour: '2-digit', minute: '2-digit' })
  return d.toDateString() === new Date().toDateString() ? time : `${dateWords(d, [], { day: 'numeric', month: 'short' })}, ${time}`
}

function Live({ w, v, onEarlier, onRetry }: { w: Watcher; v: WatchView; onEarlier: () => void; onRetry: () => void }) {
  const s = v.state
  const health = HEALTH[s?.health ?? ''] ?? { text: s ? 'Running' : 'Connecting…', dot: 'bg-fg-faint' }
  const waiting = waitingLine(s)
  const trouble = linkTrouble(v)
  const facts = [s?.project, s && agentWord(s.agent), s?.model, s?.cost_usd !== undefined ? fmtUSD(s.cost_usd) : ''].filter(Boolean)

  // At the end the page follows what arrives; scrolled up it stays where it
  // is, also when an earlier page is put above.
  const box = useRef<HTMLDivElement>(null)
  const atEnd = useRef(true)
  const before = useRef({ first: 0, height: 0 })
  const first = v.messages[0]?.id ?? 0
  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    if (atEnd.current) el.scrollTop = el.scrollHeight
    else if (before.current.first && first < before.current.first) el.scrollTop += el.scrollHeight - before.current.height
    before.current = { first, height: el.scrollHeight }
  }, [v.messages, first, waiting])
  const [behind, setBehind] = useState(false)
  const onScroll = () => {
    const el = box.current
    if (!el) return
    atEnd.current = el.scrollHeight - el.scrollTop - el.clientHeight < 60
    setBehind(!atEnd.current)
  }

  return (
    <div className="flex h-dvh flex-col bg-bg text-fg">
      <header className="shrink-0 border-b border-border bg-panel px-4 pb-2.5 pt-[max(10px,env(safe-area-inset-top))]">
        <div className="mx-auto grid max-w-[780px] gap-1">
          <div className="flex min-w-0 items-center gap-2.5">
            <h1 className="min-w-0 flex-1 truncate text-[16px] font-semibold" title={s?.title}>{s?.title || 'Live session'}</h1>
            <span className="shrink-0 rounded-full border border-border-strong px-2 py-0.5 text-[12px] text-fg-muted">{rightWord(v)}</span>
          </div>
          <p role="status" className="flex min-w-0 items-center gap-2 text-[13.5px]">
            <span aria-hidden className={`h-2 w-2 shrink-0 rounded-full ${trouble ? 'bg-fg-faint' : health.dot}`} />
            <span className="shrink-0">{trouble ? 'Not live' : health.text}</span>
            {!trouble && s?.health === 'working' && s.phrase && <span className="min-w-0 truncate text-fg-muted">{s.phrase}</span>}
          </p>
          {facts.length > 0 && <p className="truncate text-[12.5px] text-fg-faint">{facts.join(' · ')}</p>}
        </div>
      </header>

      <div ref={box} onScroll={onScroll} data-watch-scroll className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 py-4">
        <div className="mx-auto grid max-w-[780px] grid-cols-[minmax(0,1fr)] gap-3">
          {v.more && (
            <button type="button" onClick={onEarlier} disabled={v.loadingMore} className="mx-auto min-h-[36px] rounded-[8px] border border-border-strong px-3 text-[13.5px] text-fg-muted hover:text-fg">
              {v.loadingMore ? 'Loading…' : 'Show earlier'}
            </button>
          )}
          {v.messages.map((m) => <Line key={m.id} m={m} agent={agentWord(s?.agent)} />)}
          {s && v.messages.length === 0 && <p className="text-[14px] text-fg-muted">Nothing said yet since this was shared. It appears here as it happens.</p>}
          {waiting && !trouble && (
            <div className="grid gap-1 rounded-[10px] border border-warn/50 bg-warn/10 px-3.5 py-2.5 text-[14px]">
              <b className="font-semibold">{v.you.may_type && s?.waiting?.prompt ? `The agent asks to use ${s.waiting.tool || 'a tool'}` : waiting}</b>
              {s?.waiting?.detail && <span className="mono whitespace-pre-wrap text-[13px] text-fg-muted [overflow-wrap:anywhere]">{s.waiting.detail}</span>}
              {v.you.may_type && s?.waiting?.prompt && <Answer key={s.waiting.prompt} w={w} v={v} prompt={s.waiting.prompt} whole={!!s.waiting.whole} />}
            </div>
          )}
        </div>
      </div>

      {behind && (
        <div className="relative">
          <button type="button" onClick={() => { const el = box.current; if (el) el.scrollTop = el.scrollHeight }} className="absolute bottom-2 left-1/2 min-h-[36px] -translate-x-1/2 rounded-full border border-border-strong bg-panel-2 px-4 text-[13.5px] shadow-lg">Newest ↓</button>
        </div>
      )}
      <footer className="shrink-0 border-t border-border bg-panel px-4 pb-[max(8px,env(safe-area-inset-bottom))] pt-2 text-[12.5px] text-fg-faint">
        <div className="mx-auto grid max-w-[780px] gap-1">
          {trouble && <Trouble text={trouble} onRetry={onRetry} />}
          {v.you.right && <Compose w={w} v={v} off={!!trouble} />}
          <p className="flex flex-wrap gap-x-3">
            <span>Watching{v.name ? ` as ${v.name}` : ''}</span>
            {v.expiresAt && <span>Link ends {when(v.expiresAt)}</span>}
            <a className="ml-auto hover:text-fg hover:underline" href="https://caprock.dev" target="_blank" rel="noopener noreferrer" title={extTitle('caprock.dev')}>Shared with Caprock</a>
          </p>
        </div>
      </footer>
    </div>
  )
}

/** What this person may do, in the header. */
export function rightWord(v: Pick<WatchView, 'you'>): string {
  if (v.you.driving) return 'You drive'
  if (v.you.right === 'control') return 'You can control'
  if (v.you.right === 'suggest') return 'You can suggest'
  return 'Read-only'
}

const INPUT_ERROR: Record<InputError, string> = {
  right: 'The owner changed what you can do.',
  driving: 'Somebody else drives now, so this was not sent.',
  waiting: 'Several of your suggestions still wait for the owner.',
  input: 'That message can’t be sent. It may be too long.',
  session: 'The session did not take it. It may have ended.',
  gone: 'That question is not open any more.',
  partly: 'Part of this question is hidden here, so only the owner can say Yes.',
  unreachable: 'The computer did not answer. Try again.',
}

const BTN = 'min-h-[40px] rounded-[8px] border border-border-strong px-4 text-[14px] text-fg hover:bg-panel-2 disabled:opacity-50'

/** Yes or No to the question on the screen. Yes asks for a question seen whole. */
function Answer({ w, v, prompt, whole }: { w: Watcher; v: WatchView; prompt: string; whole: boolean }) {
  return (
    <div className="mt-1 flex flex-wrap items-center gap-2">
      {whole && <button type="button" className={BTN} disabled={v.sending} onClick={() => { void w.answer(prompt, true) }}>Yes, once</button>}
      <button type="button" className={BTN} disabled={v.sending} onClick={() => { void w.answer(prompt, false) }}>No</button>
      {!whole && <span className="text-[13px] text-fg-muted">Part of it is hidden here, so only the owner can say Yes.</span>}
    </div>
  )
}

/** The message field of somebody the owner let in, and the driver's place. */
function Compose({ w, v, off }: { w: Watcher; v: WatchView; off: boolean }) {
  const [text, setText] = useState('')
  const [to, setTo] = useState('')
  const y = v.you
  const suggest = y.right === 'suggest'
  const send = async () => {
    const t = text.trim()
    if (t && await w.say(t)) setText('')
  }
  const waiting = y.waiting?.length ?? 0
  return (
    <div className="grid gap-1.5 pb-1.5 text-[13.5px] text-fg-muted">
      {y.driving && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="min-w-0 flex-1 basis-[160px]">You drive: only you and the owner can type.</span>
          {(y.pass ?? []).length > 0 && (
            <select aria-label="Hand over to" className="input h-9 w-auto" value={to} onChange={(e) => setTo(e.target.value)}>
              <option value="">the owner</option>
              {y.pass!.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          )}
          <button type="button" className={BTN} disabled={v.sending || off} onClick={() => { void w.passTo(to) }}>{y.pass?.length ? 'Hand over' : 'Give it back'}</button>
        </div>
      )}
      {!suggest && !y.may_type ? <p role="status">{y.driver || 'Somebody else'} drives now. You can type again when they hand over.</p> : (
        <form className="flex items-end gap-2" onSubmit={(e) => { e.preventDefault(); void send() }}>
          <textarea
            aria-label={suggest ? 'Suggest a message' : 'Message to the agent'}
            placeholder={suggest ? 'Suggest a message. The owner decides whether to send it' : 'Message to the agent, sent under your name'}
            value={text} rows={2} maxLength={8000}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); void send() } }}
            className="min-h-[46px] min-w-0 flex-1 resize-y rounded-[9px] border border-border-strong bg-bg px-3 py-2 text-[16px] text-fg outline-none focus:border-accent"
          />
          <button type="submit" className={BTN} disabled={!text.trim() || v.sending || off}>{suggest ? 'Suggest' : 'Send'}</button>
        </form>
      )}
      {waiting > 0 && <p role="status">{waiting === 1 ? '1 suggestion waits' : `${waiting} suggestions wait`} for the owner.</p>}
      {v.inputError && <p role="alert" className="text-danger">{INPUT_ERROR[v.inputError]}</p>}
    </div>
  )
}

const Line = memo(function Line({ m, agent }: { m: WatchMessage; agent: string }) {
  if (m.kind === 'tool') return <p data-watch="tool" className="mono truncate text-[12.5px] text-fg-faint" title={m.text}>{m.text}</p>
  const mine = m.kind === 'user'
  return (
    <div data-watch={m.kind} className={mine ? 'grid gap-1 rounded-[10px] border border-border bg-panel-2 px-3.5 py-2.5' : 'grid gap-1'}>
      <span className="text-[12px] text-fg-faint">{mine ? 'Prompt' : agent} · {when(m.at)}</span>
      {mine
        ? <p className="whitespace-pre-wrap text-[15px] leading-[1.6] [overflow-wrap:anywhere]">{m.text}</p>
        : <ProseDoc text={m.text} size="chat" className="text-[15px] leading-[1.6]" />}
    </div>
  )
})
