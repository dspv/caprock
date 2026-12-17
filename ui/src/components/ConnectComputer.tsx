/**
 * Connect a computer (ADR-108 amended 2026-12-16): one screen, the same on
 * both computers. The owner (translated) could not tell *Add a computer* from
 * *Link this computer to another* and asked for one action, big and clear:
 *
 *     This computer's code
 *           K7Q · 4MZ · 8PX
 *     Type this code on your other computer
 *     There: Caprock → + beside Computers (or + Connect a computer) in the sidebar.
 *     Waiting for the code to be typed on the other computer…
 *
 *     The other computer is showing a code?      (folded: the field)
 *
 * One code, typed once, on one computer (owner, 2026-12-17, translated: "I
 * just see the code and waiting for the other computer, I don't understand
 * what I'm supposed to do" — and he took it that both computers needed each
 * other's code). So the screen has one primary action, reading this code
 * out to the other computer; the field for the other's code is folded under
 * a quiet *The other computer is showing a code?* and never shown as a second
 * step. After a minute of waiting, one faint hint says what to check there.
 *
 * - **This computer's code** is shown as the screen opens (`POST
 *   /v1/machines/join-code`, or the one already shown), in big type, read
 *   every 2 s; a new one by itself when one expires; a burned one (three
 *   wrong tries) waits for **New code**.
 * - **The other computer's code** is typed here (`POST
 *   /v1/machines/add-by-code`). Whichever side types it, the two daemons
 *   choose which one hosts (peers.ChooseHost: the one already linked with
 *   others; between two fresh ones, the one whose welcome said it joins
 *   another does not, else the one showing the code); this screen only
 *   follows: hosting, the join key's progress (`GET /v1/machines/join-key`,
 *   the plan's steps, **Open <name>**); joining, *Connected to <name>* and
 *   what it sets up here (`GET /v1/join/progress`).
 * - **Advanced** (folded): what this computer's key carries when it hosts
 *   (*Set it up like this computer*: every tool and the sign-ins ticked, the
 *   bypass warning never, the terminal and cloud CLI profiles as this
 *   computer has them, ADR-129; changes go to `PUT /v1/machines/join-code`), the
 *   key for a Caprock too old for codes (Add with a key, Join with a key),
 *   the install commands, and what goes through the relay (rule 4).
 *
 * `join` is the first open's *I use Caprock on another computer*: the code
 * says this computer joins the other.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { errText } from '@/lib/api'
import { CODE_TRIES, INSTALL_COMMANDS, codeApi, codeError, codeGroups, joinApi, machinesApi, tidyCode, type JoinCodeState, type JoinHereProgress, type JoinKeyState } from '@/lib/machines'
import { href } from '@/lib/router'
import { useNow } from '@/lib/useNow'
import { AddWithKey, JOIN_POLL_MS, JoinWithKey, PlanForm, planOf, usePlanTicks } from './JoinKey'
import { JoinSetup, JoinStepList } from './JoinSetup'
import { Copyable } from './ui'

const PRIMARY = 'shrink-0 rounded-md bg-accent px-5 py-2.5 text-[15px] font-semibold text-panel disabled:opacity-50'
const QUIET = 'text-[12.5px] text-fg-faint underline hover:text-fg'

/** Kept in this browser: which side this computer took (Now's setup card reads it). */
export const ROLE_KEY = 'caprock.computers.role'

/** `main` reaches the others; `secondary` is reached (it joined one). */
export type ComputerRole = 'main' | 'secondary'

/** The side this computer took, if one was kept. */
export function readRole(): ComputerRole | null {
  try {
    const v = localStorage.getItem(ROLE_KEY)
    return v === 'main' || v === 'secondary' ? v : null
  } catch { return null }
}

export function keepRole(r: ComputerRole) {
  try { localStorage.setItem(ROLE_KEY, r) } catch { /* private window */ }
}

function relayHost(relay?: string): string {
  if (!relay) return 'the relay'
  try { return new URL(relay).host } catch { return relay }
}

/** The short line under this computer's code, for the state the daemon gave. */
export function codeLine(st: Pick<JoinCodeState, 'state' | 'relay' | 'relay_status' | 'error' | 'from'>): string {
  switch (st.state) {
    case 'waiting':
      return st.relay_status === 'online'
        ? 'Waiting for the code to be typed on the other computer…'
        : st.relay_status === 'offline'
          ? `Cannot reach ${relayHost(st.relay)}${st.error ? `: ${st.error}` : ''}. Retrying.`
          : 'Connecting…'
    case 'joining': return `Connecting to ${st.from || 'the other computer'}…`
    case 'joined': return 'Connected.'
    case 'hosted': return `${st.from || 'The other computer'} has the code.`
    case 'expired': return 'The code expired. Showing a new one…'
    case 'failed': return st.error ? `${st.error.charAt(0).toUpperCase()}${st.error.slice(1)}.` : 'The code no longer works.'
  }
  return ''
}

/** The code in big type, a dot between its groups; read aloud symbol by symbol. */
export function BigCode({ code }: { code: string }) {
  const groups = codeGroups(code)
  return (
    <div data-join-code={code} className="mono select-all whitespace-nowrap text-[44px] font-semibold leading-none tracking-[0.12em] text-fg max-sm:text-[30px] @max-[30rem]/connect:text-[34px]">
      <span aria-hidden>
        {groups.map((g, i) => (
          <span key={i}>
            {i > 0 && <span className="px-1.5 text-fg-faint max-sm:px-1">·</span>}
            {g}
          </span>
        ))}
      </span>
      <span className="sr-only">Code: {groups.map((g) => g.split('').join(' ')).join(', ')}</span>
    </div>
  )
}

/** Kept in this browser: *Click the name to rename it* was shown once. */
export const RENAME_HINT_KEY = 'caprock.computers.rename-hint'

function renameHintSeen(): boolean {
  try { return localStorage.getItem(RENAME_HINT_KEY) === '1' } catch { return false }
}

function keepRenameHintSeen() {
  try { localStorage.setItem(RENAME_HINT_KEY, '1') } catch { /* private window */ }
}

/**
 * The linked computer's name in *Connected to <name>*, quietly editable: a
 * faint pencil on hover or focus; a click makes it an input of the same size
 * and font; Enter or leaving it saves (`PATCH /v1/machines/{id}`, the rename
 * Computers' rows use), Esc cancels, and an empty name keeps the old one.
 */
export function EditableName({ id, name, onRenamed }: { id: string; name: string; onRenamed: (name: string) => void }) {
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(name)
  const [err, setErr] = useState('')
  const settled = useRef(false)
  const open = () => { setDraft(name); setErr(''); settled.current = false; setEditing(true) }
  const save = async () => {
    if (settled.current) return
    settled.current = true
    setEditing(false)
    const n = draft.trim()
    if (!n || n === name) return
    try { await machinesApi.rename(id, n); onRenamed(n) } catch (e) { setErr(errText(e)) }
  }
  const cancel = () => { settled.current = true; setDraft(name); setEditing(false) }
  if (editing) {
    return (
      <input
        autoFocus
        aria-label="Computer name"
        value={draft}
        maxLength={40}
        size={Math.max(4, draft.length + 1)}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => void save()}
        onKeyDown={(e) => {
          if (e.key === 'Enter') void save()
          if (e.key === 'Escape') cancel()
        }}
        className="m-0 min-w-0 max-w-full border-0 border-b border-accent bg-transparent p-0 font-[inherit] text-[length:inherit] text-[inherit] leading-[inherit] focus:outline-none"
        data-connect-name-input
      />
    )
  }
  return (
    <>
      <button type="button" onClick={open} title="Rename" className="group/name inline-flex items-baseline gap-1 rounded-sm text-left font-[inherit] text-[inherit] hover:underline hover:decoration-dotted hover:underline-offset-4 focus-visible:outline-none focus-visible:underline" data-connect-name>
        {name}
        <svg aria-hidden viewBox="0 0 16 16" width="13" height="13" className="shrink-0 self-center text-fg-faint opacity-0 transition-opacity group-hover/name:opacity-100 group-focus-visible/name:opacity-100">
          <path d="M11.5 2.5l2 2L6 12H4v-2z" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" />
        </svg>
      </button>
      {err && <span role="alert" className="ml-2 text-[12.5px] font-normal text-danger" data-connect-name-error>{err}</span>}
    </>
  )
}

/** One line of the hosting progress, a mark before it. */
function ProgressRow({ state, children }: { state: 'done' | 'running' | 'failed' | 'waiting'; children: ReactNode }) {
  const mark = { done: ['✓', 'text-ok'], running: ['◐', 'text-accent'], failed: ['✗', 'text-danger'], waiting: ['○', 'text-fg-faint'] }[state]
  return (
    <li className="flex min-w-0 items-baseline gap-2.5" data-add-step-state={state}>
      <span aria-hidden className={`w-4 shrink-0 text-center ${mark[1]}`}>{mark[0]}</span>
      <span className="min-w-0">{children}</span>
    </li>
  )
}

/** After this long showing a code nobody typed, one faint line says what to check there. */
export const STILL_WAITING_MS = 60_000

export function ConnectComputer({ join = false, onDone }: { join?: boolean; onDone?: () => void }) {
  const [st, setSt] = useState<JoinCodeState | null>(null)
  const [typed, setTyped] = useState('')
  const [busy, setBusy] = useState(false)
  const [showing, setShowing] = useState(false)
  const [err, setErr] = useState('')
  // Hosting: the other computer holds this one's key, followed here.
  const [hosting, setHosting] = useState<string | null>(null)
  const [keySt, setKeySt] = useState<JoinKeyState | null>(null)
  // What this computer's key carries if it hosts (Advanced), the key's too.
  const ticks = usePlanTicks()
  const { tools, setTools, signIns, setSignIns, bypass, setBypass, repos, setRepos, copy } = ticks
  const plan = planOf(tools, signIns, bypass, repos, copy)
  const planKey = JSON.stringify(plan)
  const planRef = useRef(plan)
  planRef.current = plan
  const now = useNow(1000)
  // The other computer's code: folded until asked for, focused when unfolded.
  const [theirs, setTheirs] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => { if (theirs) input.current?.focus() }, [theirs])

  const fresh = async () => {
    setShowing(true)
    try { setSt(await codeApi.show(join, planRef.current)) } catch (e) { setErr(errText(e)) } finally { setShowing(false) }
  }

  // On open: the code already shown (for the same purpose), or a new one.
  useEffect(() => {
    let gone = false
    codeApi.state().then(
      (s) => {
        if (gone) return
        if ((s.state === 'waiting' && !!s.join === join) || s.state === 'joining') setSt(s)
        // Hosted: followed only while its key is still on its way; a link
        // finished earlier opens on a new code.
        else if (s.state === 'hosted') {
          void joinApi.state().then(
            (k) => { if (gone) return; if (k.state === 'waiting' || k.state === 'joining') setSt(s); else void fresh() },
            () => { if (!gone) void fresh() },
          )
        } else void fresh()
      },
      (e: unknown) => { if (!gone) setErr(errText(e)) },
    )
    return () => { gone = true }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // The plan changed: the shown code keeps its number and carries the new one.
  const firstPlan = useRef(true)
  useEffect(() => {
    if (firstPlan.current) { firstPlan.current = false; return }
    void codeApi.setPlan(planRef.current).catch(() => { /* a daemon before 2026-12-16: the plan sent with the code stands */ })
  }, [planKey])

  const open = st?.state === 'waiting' || st?.state === 'joining'
  useEffect(() => {
    if (!open) return
    let gone = false
    const t = window.setInterval(() => {
      codeApi.state().then((s) => { if (!gone) setSt(s) }, () => { /* the next read says */ })
    }, JOIN_POLL_MS)
    return () => { gone = true; window.clearInterval(t) }
  }, [open])

  // Expired unused: a new one, by itself. A burned one waits for a click.
  const expired = st?.state === 'expired'
  useEffect(() => { if (expired) void fresh() }, [expired]) // eslint-disable-line react-hooks/exhaustive-deps

  // A minute showing the same code with nobody typing it: one faint hint.
  const waitingCode = st?.state === 'waiting' && st.relay_status === 'online' ? st.code ?? '' : ''
  const [stillWaiting, setStillWaiting] = useState(false)
  useEffect(() => {
    setStillWaiting(false)
    if (!waitingCode) return
    const t = window.setTimeout(() => setStillWaiting(true), STILL_WAITING_MS)
    return () => window.clearTimeout(t)
  }, [waitingCode])

  // The other computer typed this one's code, and this one hosts.
  useEffect(() => {
    if (st?.state === 'hosted' && hosting === null) {
      setHosting(st.from || 'The other computer')
      void joinApi.state().then(setKeySt, () => {})
    }
  }, [st?.state, st?.from, hosting])

  const following = hosting !== null && (!keySt || keySt.state === 'waiting' || keySt.state === 'joining')
  useEffect(() => {
    if (!following) return
    let gone = false
    const t = window.setInterval(() => {
      joinApi.state().then((s) => { if (!gone) setKeySt(s) }, () => { /* the next read says */ })
    }, JOIN_POLL_MS)
    return () => { gone = true; window.clearInterval(t) }
  }, [following])

  // Joined the other: what it sets up here, read until it is over.
  const joined = st?.state === 'joined'
  const [progress, setProgress] = useState<JoinHereProgress | null>(null)
  const over = !!progress?.done
  useEffect(() => {
    if (!joined) return
    keepRole('secondary')
    if (over) return
    let gone = false
    const read = () => codeApi.progress().then((p) => { if (!gone) setProgress(p) }, () => { /* an older daemon: no list */ })
    void read()
    const t = window.setInterval(read, JOIN_POLL_MS)
    return () => { gone = true; window.clearInterval(t) }
  }, [joined, over])
  useEffect(() => { if (keySt?.state === 'joined') keepRole('main') }, [keySt?.state])

  // Connected, the new computer's name is quietly editable; the hint under
  // it shows the first time only.
  const [renamed, setRenamed] = useState('')
  const [renameHint] = useState(() => !renameHintSeen())
  const named = keySt?.state === 'joined' && !!keySt.machine
  useEffect(() => { if (named) keepRenameHintSeen() }, [named])

  const ready = typed.replace(/-/g, '').length === 9
  const connect = async () => {
    if (!ready || busy) return
    setBusy(true)
    setErr('')
    try {
      const r = await codeApi.add(typed, plan)
      if (r.direction === 'join') {
        setSt({ state: 'joining', from: r.name })
      } else {
        setHosting(r.name || 'The other computer')
        setKeySt(r)
      }
      setTyped('')
    } catch (e) {
      setErr(codeError(e))
    } finally {
      setBusy(false)
    }
  }
  const close = () => {
    if (st?.state === 'waiting') void codeApi.withdraw().catch(() => {})
    onDone?.()
  }
  const again = () => {
    setHosting(null)
    setKeySt(null)
    setProgress(null)
    setErr('')
    void fresh()
  }

  const frame = (state: string, body: ReactNode) => (
    <div className="@container/connect relative grid min-w-0 gap-5 rounded-lg border border-border bg-panel-2 px-5 py-5 max-sm:px-4" data-connect-computer={state}>
      {onDone && (
        <button type="button" onClick={close} aria-label="Close" title="Close" className="absolute right-2.5 top-2 px-1.5 text-[18px] leading-none text-fg-faint hover:text-fg" data-connect-close>×</button>
      )}
      {body}
    </div>
  )

  if (hosting !== null) {
    const name = renamed || keySt?.machine?.name || hosting
    const linked = !keySt ? 'running' : keySt.state === 'joined' ? 'done' : keySt.state === 'joining' || keySt.state === 'waiting' ? 'running' : 'failed'
    const machineId = linked === 'done' ? keySt?.machine?.id : undefined
    return frame('hosting', (
      <div className="grid min-w-0 gap-3" data-add-computer-progress={keySt?.state ?? 'waiting'}>
        <span className="grid min-w-0 gap-0.5">
          <span role="status" className={`min-w-0 text-[20px] font-semibold ${linked === 'done' ? 'text-ok' : 'text-fg'}`} data-connect-result>
            {linked === 'done'
              ? <>✓ Connected to {machineId ? <EditableName id={machineId} name={name} onRenamed={setRenamed} /> : name}</>
              : linked === 'running' ? `Connecting ${name}…` : `Not connected`}
          </span>
          {machineId && renameHint && <span className="text-[12px] font-normal text-fg-faint" data-connect-rename-hint>Click the name to rename it.</span>}
        </span>
        <ol className="grid min-w-0 gap-1 text-[13.5px] text-fg">
          <ProgressRow state="done">The code matched.</ProgressRow>
          <ProgressRow state={linked}>
            {linked === 'done' ? `${name} is linked: start and watch agents there from here.` : linked === 'running' ? `Linking ${name}…` : `${keySt?.error || (keySt?.state === 'expired' ? 'The key expired' : 'The key was withdrawn')}.`}
          </ProgressRow>
        </ol>
        {keySt?.machine && keySt.setup && <JoinSetup id={keySt.machine.id} name={name} />}
        <span className="flex min-w-0 flex-wrap items-center gap-3">
          {keySt?.machine && (
            <a href={href({ name: 'machine', id: keySt.machine.id, joined: true })} className={PRIMARY} data-add-open>Open {name}</a>
          )}
          {linked === 'failed' && <button type="button" onClick={again} className={PRIMARY}>Try again</button>}
          {onDone && linked !== 'running' && <button type="button" onClick={onDone} className={QUIET} data-connect-done>Done</button>}
        </span>
      </div>
    ))
  }

  if (st?.state === 'joining' || joined) {
    const main = st?.joined?.controller_name || st?.from || 'the other computer'
    const steps = progress?.steps ?? []
    return frame(joined ? 'joined' : 'joining', (
      <div className="grid min-w-0 gap-3" data-show-code={st?.state}>
        <span role="status" className={`text-[20px] font-semibold ${joined ? 'text-ok' : 'text-fg'}`} data-connect-result>
          {joined ? `✓ Connected to ${main}` : `Connecting to ${main}…`}
        </span>
        {joined && <span className="text-[13.5px] text-fg-muted">{main} can start and watch agents on this computer.</span>}
        {steps.length > 0 && (
          <div className="grid min-w-0 gap-1.5 rounded-md border border-border px-3 py-2.5 text-[13px]" data-join-here>
            <b className="font-semibold text-fg">{over ? `Set up from ${main}` : `${main} is setting this computer up`}</b>
            <JoinStepList steps={steps} />
          </div>
        )}
        {joined && onDone && <span><button type="button" className={PRIMARY} onClick={onDone} data-show-code-done>Done</button></span>}
      </div>
    ))
  }

  const burned = st?.state === 'failed'
  const left = st?.expires_at ? Math.max(0, Math.ceil((st.expires_at - now) / 60_000)) : 0
  return frame(st?.state ?? 'loading', (
    <>
      <h3 className="text-[17px] font-semibold text-fg">Connect a computer</h3>
      <div className="grid min-w-0 justify-items-center gap-2.5 text-center" data-connect-mine data-show-code={st?.state ?? 'loading'}>
        <span className="text-[13px] font-medium uppercase tracking-[0.06em] text-fg-muted">This computer&apos;s code</span>
        {st?.code && !burned
          ? <BigCode code={st.code} />
          : <div className="mono text-[44px] leading-none text-fg-faint max-sm:text-[30px] @max-[30rem]/connect:text-[34px]" aria-hidden>··· · ··· · ···</div>}
        {!burned && (
          <span className="mt-1 grid min-w-0 gap-0.5" data-code-how>
            <b className="text-[16px] font-semibold text-fg">Type this code on your other computer</b>
            <span className="text-[13px] text-fg-muted">There: Caprock → <b className="font-semibold text-fg">+</b> beside <i>Computers</i> (or <b className="font-semibold text-fg">+ Connect a computer</b>) in the sidebar.</span>
          </span>
        )}
        {st && (
          <span className="flex min-w-0 flex-wrap items-center justify-center gap-x-2.5 gap-y-1 text-[12.5px]">
            <span role="status" className={burned ? 'text-danger' : 'text-fg-muted'} data-code-line>{codeLine(st)}</span>
            {st.state === 'waiting' && <span className="text-fg-faint" data-code-left>· {left} min</span>}
            {st.state === 'waiting' && (st.wrong ?? 0) > 0 && (
              <span className="text-warn" data-code-wrong>· {st.wrong} wrong {st.wrong === 1 ? 'try' : 'tries'} of {CODE_TRIES}</span>
            )}
          </span>
        )}
        {stillWaiting && st?.state === 'waiting' && (
          <span className="max-w-[52ch] text-[12.5px] text-fg-faint" data-code-still-waiting>
            Nothing yet? Check that Caprock is open on the other computer. No Caprock there yet: Advanced below has how to install it.
          </span>
        )}
        {burned && <button type="button" className={PRIMARY} onClick={() => void fresh()} disabled={showing}>{showing ? 'Making a code…' : 'New code'}</button>}
      </div>

      {st?.notice && !err && <span role="status" className="mx-auto max-w-[46ch] text-center text-[13px] text-warn" data-connect-notice>{st.notice.charAt(0).toUpperCase()}{st.notice.slice(1)}.</span>}

      <div className="grid min-w-0 justify-items-center gap-2.5 text-center" data-connect-theirs={theirs ? 'open' : 'folded'}>
        {!theirs
          ? (
            <button type="button" onClick={() => setTheirs(true)} aria-expanded={false} className={QUIET} data-connect-theirs-open>
              The other computer is showing a code?
            </button>
          )
          : (
            <>
              <label htmlFor="connect-code" className="text-[13px] font-medium text-fg-muted">Type the other computer&apos;s code</label>
              <div className="flex min-w-0 max-w-full flex-wrap items-center justify-center gap-2.5">
                <input
                  id="connect-code"
                  ref={input}
                  value={typed}
                  onChange={(e) => setTyped(tidyCode(e.target.value))}
                  onKeyDown={(e) => { if (e.key === 'Enter') void connect() }}
                  placeholder="___-___-___"
                  spellCheck={false}
                  autoComplete="off"
                  autoCapitalize="characters"
                  inputMode="text"
                  maxLength={11}
                  className="mono w-[15.5ch] min-w-0 max-w-full rounded-md border border-border-strong bg-bg px-3 py-2 text-center text-[26px] tracking-[0.1em] text-fg placeholder:text-fg-faint focus:border-accent focus:outline-none max-sm:text-[22px]"
                  data-add-code
                />
                <button type="button" onClick={() => void connect()} disabled={!ready || busy} className={PRIMARY} data-add-go>
                  {busy ? 'Connecting…' : 'Connect'}
                </button>
              </div>
              <span className="max-w-[52ch] text-[12.5px] text-fg-faint" data-connect-once>Either way, one code typed once is enough.</span>
              {err && <span role="alert" className="max-w-[46ch] text-[13px] text-danger" data-add-error>{err}</span>}
            </>
          )}
      </div>

      <span className="text-center text-[12px] text-fg-faint" data-connect-safe>End-to-end encrypted through {relayHost(st?.relay)}.</span>

      <details className="min-w-0 border-t border-border pt-3" data-connect-advanced>
        <summary className="cursor-pointer text-[12.5px] text-fg-muted hover:text-fg">Advanced</summary>
        <div className="mt-3 grid min-w-0 gap-4 text-[12.5px] text-fg-muted">
          <div className="grid min-w-0 gap-1.5" data-add-plan>
            <b className="text-[13px] font-semibold text-fg">Set it up like this computer</b>
            <span>When this computer adds the other one, it installs and signs in there what is ticked.</span>
            <PlanForm tools={tools} setTools={setTools} signIns={signIns} setSignIns={setSignIns} bypass={bypass} setBypass={setBypass} repos={repos} setRepos={setRepos} copy={copy} />
          </div>
          <div className="grid min-w-0 gap-1.5" data-use-key>
            <b className="text-[13px] font-semibold text-fg">Use a key instead</b>
            <span>For a Caprock too old to show a code, or a computer with no screen: one key, pasted there, carrying what is ticked above.</span>
            <AddWithKey ticks={ticks} />
            <JoinWithKey onJoined={() => { void codeApi.withdraw().catch(() => {}) }} />
          </div>
          <div className="grid min-w-0 gap-1" data-add-install>
            <b className="text-[13px] font-semibold text-fg">No Caprock on the other computer yet?</b>
            <span>Install it there, open it, and type this computer&apos;s code there:</span>
            {INSTALL_COMMANDS.map((c) => (
              <span key={c.os} className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="w-16 shrink-0">{c.os}</span>
                <Copyable command={c.command} className="min-w-0 break-all" />
              </span>
            ))}
          </div>
          <span data-connect-sends>
            Nothing here goes anywhere but your other computer: the two meet at {relayHost(st?.relay)} and check the code between themselves,
            end-to-end encrypted, so the relay cannot use it. The computer already linked with others adds the other one; between two new ones,
            the one showing the code does, unless the other was opened with <i>I use Caprock on another computer</i>.
          </span>
        </div>
      </details>
    </>
  ))
}
