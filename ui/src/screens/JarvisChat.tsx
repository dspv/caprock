/**
 * Jarvis — one conversation that writes to you first (.ai/04-ui.md § Jarvis,
 * ADR-128; owner, 2026-12-08, translated: "Jarvis is not a screen but a
 * conversation partner; one conversation on the Mac and the phone; it writes
 * first; you answer with a word or a button; it hands work to agents and
 * reports done; everything else stays hidden until needed").
 *
 * The daemon writes the thread (GET /v1/jarvis/thread, lib/useJarvisThread):
 * the morning brief, one message per thing that needs you — edited in place
 * and resolved where it stands — and "done" when work you gave finishes. The
 * words are the daemon's, in the person's language; this screen draws them
 * as a messenger does — Jarvis on the left, you on the right — and runs each
 * button through the path the app already answers it by: the permission
 * answer, the question answer, the agent's queue, the task approvals, the
 * stop signal, and the command line's route for a task (the project's live
 * agent Caprock started, else a new session). Caprock never types into a
 * process it did not start (rule 7): such an item offers Open alone.
 *
 * V1's screen of every agent stays one link away: Overview in the header.
 */
import { useCallback, useContext, useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { api, ApiError, errText, type JarvisAction, type JarvisDigest, type JarvisLine, type JarvisMessage, type JarvisSay, type JarvisSource, type JarvisThreadView } from '@/lib/api'
import { acts, ciTask, clock, planLine, withDays } from '@/lib/jarvisChat'
import { suggest } from '@/lib/jarvis'
import { useJarvisThread } from '@/lib/useJarvisThread'
import { useNow } from '@/lib/useNow'
import { useCanControl } from '@/lib/useCanControl'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { href, navigate } from '@/lib/router'
import { markEnding } from '@/lib/recentlyClosed'
import { openExternal } from '@/lib/nudges'
import { extProps } from '@/lib/externalLinks'
import { projectsApi } from '@/lib/projects'
import { useAgentChoice, useSpawnableAgents } from '@/components/AgentPicker'
import { useBypassConsent } from '@/components/BypassConsent'
import { useInitialMode } from '@/lib/permissionMode'
import { DEFAULT_MODE } from '@/components/SpawnDialog'
import { Empty, Skeleton } from '@/components/ui'

export function JarvisChatScreen({ onOpenSession }: { onOpenSession?: (id: string) => void }) {
  const host = useContext(PipelineHostContext)
  const read = useJarvisThread()
  const now = useNow(30_000)
  if (!read.data) {
    return read.error ? <Empty title="Cannot reach the daemon">{read.error.message}</Empty>
      : <Skeleton rows={4} className="rounded-[var(--radius-panel)] border border-border bg-panel" />
  }
  return <JarvisThread view={read.data} now={now} onOpenSession={onOpenSession ?? host.onOpenSession} onChanged={read.refresh} />
}

/** Sends a task to a project by the command line's route; what the reply then says. */
type RouteTask = (project: string, text: string, dir?: string) => Promise<JarvisSay>

/** The thread from one read: what the tests mount. */
export function JarvisThread({ view, now, onOpenSession, onChanged }: {
  view: JarvisThreadView
  now: number
  onOpenSession?: (id: string) => void
  onChanged?: () => void
}) {
  const open = useCallback((id: string) => {
    if (onOpenSession) onOpenSession(id)
    else navigate({ name: 'session', id, tab: 'terminal' })
  }, [onOpenSession])
  const canControl = useCanControl()
  const { routeTask, names, loadNames } = useRouteTask(canControl)
  const s = view.strings ?? {}
  const rows = withDays(view.messages ?? [], now, s, view.voice?.lang)
  const changed = onChanged ?? noop

  // Stay at the newest message: on the first read, and when one arrives.
  const end = useRef<HTMLDivElement>(null)
  const count = (view.messages ?? []).length
  const lastId = view.messages?.[count - 1]?.id ?? 0
  const [firstId] = useState(lastId)
  useEffect(() => { end.current?.scrollIntoView?.({ block: 'end' }) }, [lastId])

  return (
    <div data-jarvis-chat className="mx-auto grid w-full min-w-0 max-w-[760px] grid-cols-[minmax(0,1fr)] gap-2">
      <header className="flex min-w-0 items-baseline gap-2 px-1">
        <h1 className="text-[15px] font-semibold text-fg">{s.title || 'Jarvis'}</h1>
        <span className="min-w-0 flex-1 truncate text-[12px] text-fg-muted">{s.subtitle}</span>
        <a href={href({ name: 'jarvis', overview: true })} data-jarvis-overview className="shrink-0 text-[12px] text-fg-muted hover:text-fg hover:underline">{s.overview || 'Overview'}</a>
      </header>

      {rows.length === 0 ? (
        <p data-jarvis-empty className="px-1 py-8 text-center text-[13px] text-fg-muted">{s.empty}</p>
      ) : (
        <ol aria-label="Conversation" className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2">
          {rows.map((r) => r.kind === 'day' ? (
            <li key={r.key} className="py-1 text-center text-[11.5px] text-fg-faint">{r.label}</li>
          ) : (
            <Bubble key={r.key} m={r.message} fresh={r.message.id > firstId} strings={s} canControl={canControl}
              onOpen={open} onChanged={changed} routeTask={routeTask} />
          ))}
        </ol>
      )}
      <div ref={end} />
      <Composer strings={s} names={names} loadNames={loadNames} canControl={canControl} routeTask={routeTask} onChanged={changed} />
    </div>
  )
}

function noop() {}

const btn = 'inline-flex min-h-[30px] max-w-full items-center rounded-[8px] border px-3 py-1 text-left text-[13px] [overflow-wrap:anywhere] disabled:opacity-50'
const btnPlain = `${btn} border-border-strong bg-panel text-fg hover:bg-panel-2`
const btnPrimary = `${btn} border-accent bg-accent/15 font-medium text-fg hover:bg-accent/25`
const btnDanger = `${btn} border-danger/60 text-danger hover:bg-danger/10`
const btnQuiet = 'inline-flex min-h-[30px] items-center rounded-[8px] px-2 text-[12.5px] text-fg-muted hover:bg-panel-2 hover:text-fg disabled:opacity-50'

/** One message: Jarvis's on the left, the person's on the right. */
function Bubble({ m, fresh, strings, canControl, onOpen, onChanged, routeTask }: {
  m: JarvisMessage
  fresh: boolean
  strings: Record<string, string>
  canControl: boolean
  onOpen: (id: string) => void
  onChanged: () => void
  routeTask: RouteTask
}) {
  const mine = m.role === 'user'
  const settled = m.status === 'resolved' || m.status === 'snoozed'
  const act = useAct(m, onOpen, onChanged, routeTask)
  if (mine) {
    return (
      <li data-jarvis-msg={m.kind} data-id={m.id} className={`flex min-w-0 justify-end ${fresh ? 'jarvis-in' : ''}`}>
        <div className="grid max-w-[85%] min-w-0 gap-0.5 rounded-[14px] rounded-br-[4px] border border-accent/30 bg-accent/12 px-3 py-1.5">
          <p className="whitespace-pre-wrap text-[14px] leading-snug text-fg [overflow-wrap:anywhere]">{m.text}</p>
          <time className="num justify-self-end text-[10.5px] text-fg-faint">{clock(m.at)}</time>
        </div>
      </li>
    )
  }
  const actions = (m.actions ?? []).filter((a) => canControl || !acts(a))
  const tone = m.kind === 'need' && !settled ? (m.need?.kind === 'loop' || m.need?.kind === 'ci' ? 'border-l-danger' : 'border-l-warn') : 'border-l-transparent'
  return (
    <li data-jarvis-msg={m.kind} data-id={m.id} data-status={m.status} data-need={m.need?.kind} className={`flex min-w-0 justify-start ${fresh ? 'jarvis-in' : ''}`}>
      <div className={`grid w-full max-w-[92%] min-w-0 grid-cols-[minmax(0,1fr)] gap-1.5 rounded-[14px] rounded-bl-[4px] border border-border border-l-[3px] ${tone} bg-panel px-3 py-2 ${settled ? 'opacity-75' : ''}`}>
        <div className="flex min-w-0 items-baseline gap-2">
          {m.label && <span className={`shrink-0 text-[11.5px] font-medium ${settled ? 'text-fg-muted' : m.kind === 'done' ? 'text-ok' : m.kind === 'need' ? 'text-warn' : 'text-fg-muted'}`}>{m.label}</span>}
          <span className="min-w-0 flex-1" />
          <time className="num shrink-0 text-[10.5px] text-fg-faint" title={new Date(m.at).toLocaleString()}>{clock(m.at)}</time>
        </div>
        <p data-jarvis-text className="text-[14px] leading-snug text-fg [overflow-wrap:anywhere]">{m.text}</p>
        {m.detail && (m.detail_code ? (
          <pre className={`${settled ? 'line-clamp-1' : 'max-h-[8rem]'} overflow-auto whitespace-pre-wrap rounded-[8px] bg-bg px-2 py-1 font-mono text-[12px] text-fg [overflow-wrap:anywhere]`}>{m.detail}</pre>
        ) : (
          <p className={`${settled ? 'line-clamp-1' : 'line-clamp-6'} whitespace-pre-line text-[13px] text-fg-muted [overflow-wrap:anywhere]`} title={m.detail}>{m.detail}</p>
        ))}
        {(m.lines ?? []).length > 0 && (
          <ul className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-1.5">
            {m.lines!.map((l, i) => <LineRow key={`${l.kind}:${i}`} line={l} canControl={canControl} act={act} onOpen={onOpen} />)}
          </ul>
        )}
        {actions.length > 0 && (
          <div data-jarvis-actions className="flex min-w-0 flex-wrap gap-1.5">
            {actions.map((a, i) => <ActionButton key={`${a.id}:${i}`} a={a} act={act} />)}
          </div>
        )}
        {m.reply && canControl && <ReplyBox hint={m.reply_hint ?? ''} send={strings.send || 'Send'} busy={act.busy} onSend={(t) => act.run({ id: 'reply', label: t })} />}
        {act.error && <p role="alert" className="text-[12px] text-danger">{act.error}</p>}
        {m.note && <p data-jarvis-note className="text-[12px] text-fg-muted">{m.note}</p>}
        {(m.sources ?? []).length > 0 && <Sources list={m.sources!} onOpen={onOpen} />}
      </div>
    </li>
  )
}

function LineRow({ line, canControl, act, onOpen }: { line: JarvisLine; canControl: boolean; act: Act; onOpen: (id: string) => void }) {
  const actions = (line.actions ?? []).filter((a) => canControl || !acts(a))
  return (
    <li data-jarvis-line={line.kind} className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-1">
      <p className="text-[13.5px] leading-snug text-fg [overflow-wrap:anywhere]">
        {line.label && <span className={`mr-1.5 text-[12px] font-medium ${line.kind === 'broke' ? 'text-danger' : 'text-fg-muted'}`}>{line.label}</span>}
        {line.text}
      </p>
      {(actions.length > 0 || (line.sources ?? []).length > 0) && (
        <div className="flex min-w-0 flex-wrap items-center gap-1.5">
          {actions.map((a, i) => <ActionButton key={`${a.id}:${i}`} a={a} act={act} need={line.need} />)}
          {(line.sources ?? []).length > 0 && <Sources list={line.sources!} onOpen={onOpen} />}
        </div>
      )}
    </li>
  )
}

/** Small links to where a fact came from. */
function Sources({ list, onOpen }: { list: JarvisSource[]; onOpen: (id: string) => void }) {
  return (
    <p data-jarvis-sources className="flex min-w-0 flex-wrap gap-x-2 gap-y-0.5 text-[11.5px] text-fg-muted">
      {list.map((src, i) => {
        const cls = 'min-w-0 max-w-full truncate underline decoration-border-strong underline-offset-2 hover:text-fg'
        if (src.session_id) return <button key={i} type="button" onClick={() => onOpen(src.session_id!)} className={cls}>{src.label}</button>
        if (src.url) return <button key={i} type="button" onClick={() => openExternal(src.url!)} {...extProps(src.label)} className={cls}>{src.label}</button>
        if (src.route === 'cost') return <a key={i} href={href({ name: 'cost' })} className={cls}>{src.label}</a>
        if (src.route === 'tasks') return <a key={i} href={href({ name: 'tasks' })} className={cls}>{src.label}</a>
        if (src.route === 'overview') return <a key={i} href={href({ name: 'jarvis', overview: true })} className={cls}>{src.label}</a>
        return <span key={i}>{src.label}</span>
      })}
    </p>
  )
}

function ActionButton({ a, act, need }: { a: JarvisAction; act: Act; need?: JarvisLine['need'] }) {
  const [armed, setArmed] = useState(false)
  useEffect(() => {
    if (!armed) return
    const t = setTimeout(() => setArmed(false), 4000)
    return () => clearTimeout(t)
  }, [armed])
  const cls = a.id === 'not_now' ? btnQuiet : a.danger ? btnDanger : a.primary ? btnPrimary : btnPlain
  const press = () => {
    // Stop asks once more, as the Overview's does.
    if (a.id === 'stop' && !armed) { setArmed(true); return }
    setArmed(false)
    void act.run(a, need)
  }
  return (
    <button type="button" data-jarvis-action={a.id} data-star={a.star ? 'true' : undefined} disabled={act.busy} onClick={press}
      className={armed ? `${btn} border-danger bg-danger text-on-danger` : cls}>
      {a.star && <span aria-label="recommended" className="mr-1 text-accent">★</span>}
      {armed ? `${a.label}?` : a.label}
    </button>
  )
}

function ReplyBox({ hint, send, busy, onSend }: { hint: string; send: string; busy: boolean; onSend: (text: string) => Promise<boolean> }) {
  const [text, setText] = useState('')
  return (
    <form data-jarvis-reply className="flex min-w-0 gap-1.5" onSubmit={(e) => { e.preventDefault(); const t = text.trim(); if (t) void onSend(t).then((ok) => { if (ok) setText('') }) }}>
      <input value={text} onChange={(e) => setText(e.target.value)} placeholder={hint} aria-label={hint}
        className="h-[32px] min-w-0 flex-1 rounded-[8px] border border-border bg-bg px-2 text-[13px] text-fg placeholder:text-fg-faint focus:border-accent focus:outline-none" />
      <button type="submit" disabled={busy || !text.trim()} className={btnPrimary}>{send}</button>
    </form>
  )
}

interface Act {
  busy: boolean
  error: string
  run: (a: Pick<JarvisAction, 'id' | 'label'> & Partial<JarvisAction>, need?: JarvisLine['need']) => Promise<boolean>
}

/**
 * What each button does, by the path the app already answers it by; after
 * one that acted on a waiting item, the daemon is told what was pressed so
 * the message says so when the item goes away.
 */
function useAct(m: JarvisMessage, onOpen: (id: string) => void, onChanged: () => void, routeTask: RouteTask): Act {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const run: Act['run'] = async (a, lineNeed) => {
    const n = lineNeed ?? m.need
    const sid = n?.session_id ?? a.session_id ?? ''
    switch (a.id) {
      case 'open': if (a.session_id || sid) onOpen(a.session_id || sid); return true
      case 'open_url': if (a.url) openExternal(a.url); return true
      case 'overview': navigate({ name: 'jarvis', overview: true }); return true
    }
    setBusy(true); setError('')
    try {
      switch (a.id) {
        case 'not_now':
          await api.jarvisNotNow(m.id)
          onChanged()
          return true
        case 'allow':
        case 'deny': {
          const p = await api.permission(sid)
          if (!p.permission) throw new Error('It no longer waits: answered somewhere else.')
          await api.answerPermission(sid, p.permission.id, a.id)
          break
        }
        case 'option':
          await api.answerQuestion(sid, { option: a.option ?? 0 })
          break
        case 'reply':
          // A question dialog's Other row takes the text; anything else
          // goes in through the agent's queue when it is ready.
          if (n?.kind === 'question' && n.reason === 'dialog') await api.answerQuestion(sid, { text: a.label })
          else await api.queueSend(sid, a.label)
          break
        case 'continue':
          await api.queueSend(sid, 'continue')
          break
        case 'approve':
        case 'reject':
          await api.approve(n?.approval_id ?? '', a.id === 'approve')
          break
        case 'stop':
          markEnding(sid)
          await api.signal(sid, 'kill')
          break
        case 'hand_off': {
          if (!n) return false
          const r = await routeTask(n.project ?? '', ciTask(n), n.dir)
          await api.jarvisSay({ ...r, text: `@${n.project} ${ciTask(n)}` })
          if (r.outcome === 'error') { setError(r.note ?? ''); return false }
          break
        }
      }
      if (m.kind === 'need') await api.jarvisActed(m.id, a.id, a.id === 'option' ? a.label : undefined).catch(() => {})
      onChanged()
      return true
    } catch (e) {
      setError(e instanceof ApiError && e.status === 409 ? 'It no longer waits: answered somewhere else.' : errText(e))
      onChanged()
      return false
    } finally { setBusy(false) }
  }
  return { busy, error, run }
}

/**
 * The command line's route, shared by the reply box and Hand to agent: the
 * project's live agent Caprock started gets the text through its queue (the
 * most recently active one when several); with none, a new session starts in
 * the project's folder with it as its task, as the New agent sheet starts
 * one (its agent, mode and bypass consent).
 */
function namesOf(digest: JarvisDigest | null, known: { name: string }[]): string[] {
  const s = new Set<string>((digest?.projects ?? []).map((p) => p.name))
  for (const a of digest?.agents ?? []) s.add(a.project)
  for (const k of known) s.add(k.name)
  return [...s]
}

function useRouteTask(canControl: boolean): { routeTask: RouteTask; names: string[]; loadNames: () => Promise<string[]> } {
  const [known, setKnown] = useState<{ name: string; root: string }[]>([])
  const [digest, setDigest] = useState<JarvisDigest | null>(null)
  const loadNames = useCallback(async () => {
    const [ps, d] = await Promise.all([projectsApi.list().catch(() => []), api.jarvis().catch(() => null)])
    const k = ps.map((p) => ({ name: p.name, root: p.root }))
    setKnown(k)
    if (d) setDigest(d)
    return namesOf(d, k)
  }, [])
  useEffect(() => { void loadNames() }, [loadNames])
  const agents = useSpawnableAgents()
  const [agent] = useAgentChoice(agents)
  const [mode] = useInitialMode(DEFAULT_MODE)
  const consent = useBypassConsent(agent, mode)
  const names = useMemo(() => namesOf(digest, known), [digest, known])
  const routeTask: RouteTask = async (project, text, fallbackDir) => {
    if (!canControl) return { text, outcome: 'error', project, note: 'this device only watches' }
    try {
      // The newest digest: who is live and Caprock's now.
      const d = await api.jarvis().catch(() => digest)
      if (d) setDigest(d)
      const plan = planLine(`@${project} ${text}`, [project], d)
      if (plan.kind !== 'route') return { text, outcome: 'hint' }
      const route = plan.route
      if (route.kind === 'queue') {
        await api.queueSend(route.agent.session_id, text)
        return { text, outcome: 'queued', project, session_id: route.agent.session_id, title: route.agent.title, of: route.of }
      }
      const dir = route.dir ?? known.find((k) => k.name === project)?.root ?? fallbackDir
      if (!dir) return { text, outcome: 'error', project, note: `Caprock does not know ${project}'s folder yet: add it as a project first.` }
      if (consent.needed) return { text, outcome: 'error', project, note: 'new sessions start in bypass, which needs a one-time consent on this computer: start this one from New agent.' }
      const req: Parameters<typeof api.spawn>[0] = { cwd: dir, prompt: text }
      if (agent !== 'claude') req.agent = agent
      if (mode) req.permission_mode = mode
      const { session_id } = await api.spawn(req)
      return { text, outcome: 'started', project, session_id }
    } catch (e) {
      if (consent.noteRefusal(e)) return { text, outcome: 'error', project, note: 'bypass needs a one-time consent on this computer: start this one from New agent.' }
      return { text, outcome: 'error', project, note: errText(e) }
    }
  }
  return { routeTask, names, loadNames }
}

/** The reply box at the bottom: `@project text` gives a task; anything else is said to Jarvis. */
function Composer({ strings, names, loadNames, canControl, routeTask, onChanged }: {
  strings: Record<string, string>
  names: string[]
  /** The project names read again, for a line sent before they arrived. */
  loadNames: () => Promise<string[]>
  canControl: boolean
  routeTask: RouteTask
  onChanged: () => void
}) {
  const [line, setLine] = useState('')
  const [pick, setPick] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const options = suggest(line, names)
  const complete = (name: string) => { setLine(`@${name} `); setPick(0) }
  const submit = async () => {
    const t = line.trim()
    if (!t || busy) return
    setBusy(true); setError('')
    try {
      let plan = planLine(t, names, null)
      if (plan.kind === 'hint') plan = planLine(t, await loadNames(), null)
      let say: JarvisSay
      if (plan.kind === 'route') say = { ...(await routeTask(plan.project, plan.text)), text: t }
      else say = plan.say
      await api.jarvisSay(say)
      setLine('')
      onChanged()
    } catch (e) {
      setError(errText(e))
    } finally { setBusy(false) }
  }
  const onKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (options.length > 0 && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      e.preventDefault()
      setPick((p) => (p + (e.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length)
      return
    }
    if (options.length > 0 && (e.key === 'Tab' || (e.key === 'Enter' && !e.shiftKey))) {
      e.preventDefault()
      complete(options[Math.min(pick, options.length - 1)]!)
      return
    }
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); void submit() }
  }
  if (!canControl) {
    return <p data-jarvis-watch className="sticky bottom-0 bg-bg px-1 py-2 text-center text-[12px] text-fg-muted">{strings.watch_only}</p>
  }
  return (
    <div data-jarvis-composer className="sticky bottom-0 z-10 -mx-1 grid grid-cols-[minmax(0,1fr)] gap-1 bg-bg px-1 pb-2 pt-1">
      {error && <p role="alert" className="text-[12px] text-warn">{error}</p>}
      <div className="relative">
        {options.length > 0 && (
          <ul role="listbox" aria-label="Projects" className="absolute bottom-full left-0 z-20 mb-1 max-h-[12rem] w-[16rem] max-w-full overflow-y-auto rounded-[8px] border border-border-strong bg-panel py-1 shadow-lg">
            {options.map((o, i) => (
              <li key={o} role="option" aria-selected={i === pick}>
                <button type="button" onMouseDown={(e) => { e.preventDefault(); complete(o) }}
                  className={`block w-full truncate px-2.5 py-1 text-left text-[12.5px] ${i === pick ? 'bg-accent/15 text-fg' : 'text-fg-muted hover:bg-panel-2'}`}>@{o}</button>
              </li>
            ))}
          </ul>
        )}
        <form className="flex min-w-0 items-end gap-1.5 rounded-[14px] border border-border-strong bg-panel py-1 pl-3 pr-1 focus-within:border-accent"
          onSubmit={(e) => { e.preventDefault(); void submit() }}>
          <textarea value={line} rows={1} onChange={(e) => { setLine(e.target.value); setPick(0) }} onKeyDown={onKey} disabled={busy}
            aria-label={strings.placeholder || 'Message'} placeholder={strings.placeholder}
            className="max-h-[8rem] min-h-[32px] min-w-0 flex-1 resize-none bg-transparent py-1.5 text-[14px] leading-snug text-fg placeholder:text-fg-faint focus:outline-none" />
          <button type="submit" data-jarvis-send disabled={busy || !line.trim()} className={`${btnPrimary} shrink-0 rounded-[10px]`}>{busy ? (strings.sending || '…') : (strings.send || 'Send')}</button>
        </form>
      </div>
    </div>
  )
}
