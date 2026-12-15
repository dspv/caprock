/**
 * Add a computer by a short code (ADR-108 amended 2026-12-15, owner's
 * variant B): like pairing an Apple TV. The owner (translated) could not find
 * how to add a computer: "this should be dead simple … there's no heading that
 * says this adds a new computer".
 *
 * - **ShowCode**, on the new computer — the first-run welcome's *I use
 *   Caprock on another computer* and Settings → Computers → *Link this
 *   computer to another*: the code in big type (`POST /v1/machines/join-code`),
 *   where to type it, and a waiting line read every 2 s; a new code by itself
 *   when one expires; a burned one (three wrong tries) waits for a click.
 *   Once the other computer typed it, this computer joins with the key it
 *   handed over, says so, and lists what the other computer sets up here
 *   (`GET /v1/join/progress`). Folded under it, *Their Caprock is older?* is
 *   Join with a key.
 * - **AddComputerPanel**, on the computer the user works on — the sidebar's
 *   + beside Computers and the *Add a computer* button atop Settings →
 *   Computers: type the code, *Set it up like this computer* (folded: the
 *   plan's ticks, every tool and the sign-ins on by default, the bypass
 *   warning never), **Add** (`POST /v1/machines/add-by-code`). Then the
 *   panel follows the key the code carried (`GET /v1/machines/join-key`):
 *   linked, each step of the plan (JoinSetup), then Claude Code and its
 *   sign-in on that computer's page. Folded at its foot: *Or use a key
 *   instead* (AddWithKey, the fallback for a Caprock too old to show codes).
 */
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { errText } from '@/lib/api'
import { CODE_TRIES, INSTALL_COMMANDS, codeApi, codeError, codeGroups, joinApi, tidyCode, type AddByCodeResult, type JoinCodeState, type JoinHereProgress, type JoinKeyState, type JoinTool } from '@/lib/machines'
import { href } from '@/lib/router'
import { useNow } from '@/lib/useNow'
import { AddWithKey, DEFAULT_TOOLS, JOIN_POLL_MS, JoinWithKey, PlanForm, planOf } from './JoinKey'
import { JoinSetup, JoinStepList } from './JoinSetup'
import { Copyable } from './ui'

const PRIMARY = 'shrink-0 rounded-sm bg-accent px-3.5 py-1.5 text-[13px] font-medium text-panel disabled:opacity-50'
const QUIET = 'text-[12.5px] text-fg-faint underline hover:text-fg'

function relayHost(relay?: string): string {
  if (!relay) return 'the relay'
  try { return new URL(relay).host } catch { return relay }
}

/** The line under a shown code, for the state the daemon gave. */
export function codeLine(st: Pick<JoinCodeState, 'state' | 'relay' | 'relay_status' | 'error' | 'from'>): string {
  switch (st.state) {
    case 'waiting':
      return st.relay_status === 'online'
        ? 'Waiting for your other computer…'
        : st.relay_status === 'offline'
          ? `Cannot reach ${relayHost(st.relay)} from here${st.error ? `: ${st.error}` : ''}. Retrying.`
          : `Connecting to ${relayHost(st.relay)}…`
    case 'joining': return `${st.from || 'Your other computer'} has the code. Linking…`
    case 'joined': return 'Linked.'
    case 'expired': return 'The code expired. Showing a new one…'
    case 'failed': return st.error ? `${st.error.charAt(0).toUpperCase()}${st.error.slice(1)}.` : 'The code no longer works.'
  }
  return ''
}

/** The code in big type, a dot between its groups; read aloud symbol by symbol. */
export function BigCode({ code }: { code: string }) {
  const groups = codeGroups(code)
  return (
    <div data-join-code={code} className="mono select-all whitespace-nowrap text-[34px] font-semibold leading-none tracking-[0.14em] text-fg max-sm:text-[28px]">
      <span aria-hidden>
        {groups.map((g, i) => (
          <span key={i}>
            {i > 0 && <span className="px-1 text-fg-faint">·</span>}
            {g}
          </span>
        ))}
      </span>
      <span className="sr-only">Code: {groups.map((g) => g.split('').join(' ')).join(', ')}</span>
    </div>
  )
}

/** The new computer's side: show a code and wait for it. */
export function ShowCode({ onDone }: { onDone?: () => void }) {
  const [st, setSt] = useState<JoinCodeState | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [older, setOlder] = useState(false)
  const now = useNow(1000)

  const fresh = async () => {
    setBusy(true)
    setErr('')
    try { setSt(await codeApi.show()) } catch (e) { setErr(errText(e)) } finally { setBusy(false) }
  }

  // On open: the code already shown, or a new one.
  useEffect(() => {
    let gone = false
    codeApi.state().then(
      (s) => {
        if (gone) return
        if (s.state === 'waiting' || s.state === 'joining') setSt(s)
        else void fresh()
      },
      (e: unknown) => { if (!gone) setErr(errText(e)) },
    )
    return () => { gone = true }
  }, [])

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
  useEffect(() => { if (expired) void fresh() }, [expired])

  // Joined: what the other computer sets up here, read until it is over.
  const joined = st?.state === 'joined'
  const [progress, setProgress] = useState<JoinHereProgress | null>(null)
  const over = !!progress?.done
  useEffect(() => {
    if (!joined || over) return
    let gone = false
    const read = () => codeApi.progress().then((p) => { if (!gone) setProgress(p) }, () => { /* an older daemon: no list */ })
    void read()
    const t = window.setInterval(read, JOIN_POLL_MS)
    return () => { gone = true; window.clearInterval(t) }
  }, [joined, over])

  const cancel = async () => {
    try { await codeApi.withdraw() } catch { /* gone either way */ }
    setSt({ state: 'none' })
    onDone?.()
  }

  if (joined) {
    const main = st?.joined?.controller_name || st?.from || 'Your other computer'
    const steps = progress?.steps ?? []
    return (
      <div className="grid min-w-0 gap-2.5" data-show-code="joined">
        <span role="status" className="text-[14px] font-medium text-ok">✓ Linked to {main}.</span>
        <span className="text-[13px] text-fg-muted">{main} can now start and watch agents on this computer. Access from anywhere is on here, end-to-end encrypted.</span>
        {steps.length > 0 && (
          <div className="grid min-w-0 gap-1.5 rounded-md border border-border px-3 py-2.5 text-[13px]" data-join-here>
            <b className="font-semibold text-fg">{over ? `Set up from ${main}` : `${main} is setting this computer up`}</b>
            <JoinStepList steps={steps} />
          </div>
        )}
        <span className="text-[12.5px] text-fg-muted">Next, on {main}: this computer&apos;s page there installs Claude Code here and asks you to sign in to Claude here.</span>
        {onDone && <span><button type="button" className={PRIMARY} onClick={onDone} data-show-code-done>Done</button></span>}
      </div>
    )
  }

  if (st?.state === 'failed') {
    return (
      <div className="grid min-w-0 gap-2" data-show-code="failed">
        <span role="alert" className="text-[13px] text-danger" data-code-line>{codeLine(st)}</span>
        <span><button type="button" className={PRIMARY} onClick={() => void fresh()} disabled={busy}>{busy ? 'Making a code…' : 'Show a new code'}</button></span>
      </div>
    )
  }

  const left = st?.expires_at ? Math.max(0, Math.ceil((st.expires_at - now) / 60_000)) : 0
  return (
    <div className="grid min-w-0 gap-3" data-show-code={st?.state ?? 'loading'}>
      {st?.code ? <BigCode code={st.code} /> : <div className="mono text-[34px] leading-none text-fg-faint" aria-hidden>···</div>}
      <span className="text-[13.5px] text-fg">
        Type this code on your other computer: <b>Computers → + Add a computer</b>.
      </span>
      <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px]">
        {st && <span role="status" className="text-fg" data-code-line>{codeLine(st)}</span>}
        {st?.state === 'waiting' && <span className="text-fg-muted" data-code-left>works once, {left} more min</span>}
        {st?.state === 'waiting' && (st.wrong ?? 0) > 0 && (
          <span className="text-warn" data-code-wrong>{st.wrong} wrong {st.wrong === 1 ? 'try' : 'tries'} of {CODE_TRIES}</span>
        )}
        {open && <button type="button" onClick={() => void cancel()} className={QUIET} data-show-code-cancel>Cancel</button>}
      </span>
      <span className="text-[12px] text-fg-muted">
        Nothing here is sent anywhere but your other computer: the two meet at {relayHost(st?.relay)} and check the code between themselves, end-to-end encrypted, so the relay cannot use it.
      </span>
      {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
      <details className="min-w-0" open={older} onToggle={(e) => setOlder(e.currentTarget.open)} data-code-older>
        <summary className="cursor-pointer text-[12.5px] text-fg-muted hover:text-fg">Caprock there is older? Paste a key instead</summary>
        <div className="mt-2 grid min-w-0 gap-1.5">
          <span className="text-[12px] text-fg-muted">On the other computer: Settings → Computers → <b>Add with a key</b>, then paste the key here.</span>
          <JoinWithKey onJoined={() => { void codeApi.withdraw().catch(() => {}) }} />
        </div>
      </details>
    </div>
  )
}

/** One line of the panel's progress, a tick once done. */
function ProgressRow({ state, children }: { state: 'done' | 'running' | 'failed' | 'waiting'; children: ReactNode }) {
  const mark = { done: ['✓', 'text-ok'], running: ['◐', 'text-accent'], failed: ['✗', 'text-danger'], waiting: ['○', 'text-fg-faint'] }[state]
  return (
    <li className="flex min-w-0 items-baseline gap-2" data-add-step-state={state}>
      <span aria-hidden className={`w-4 shrink-0 text-center ${mark[1]}`}>{mark[0]}</span>
      <span className="min-w-0">{children}</span>
    </li>
  )
}

/** The computer the user works on: type the code another computer shows. */
export function AddComputerPanel({ autoFocus = false }: { autoFocus?: boolean }) {
  const [code, setCode] = useState('')
  const [tools, setTools] = useState<JoinTool[]>([...DEFAULT_TOOLS])
  const [signIns, setSignIns] = useState(true)
  const [bypass, setBypass] = useState(false)
  const [repos, setRepos] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [added, setAdded] = useState<AddByCodeResult | null>(null)
  const [st, setSt] = useState<JoinKeyState | null>(null)
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => { if (autoFocus) input.current?.focus() }, [autoFocus])

  const following = !!added && (st?.state === 'waiting' || st?.state === 'joining')
  useEffect(() => {
    if (!following) return
    let gone = false
    const t = window.setInterval(() => {
      joinApi.state().then((s) => { if (!gone) setSt(s) }, () => { /* the next read says */ })
    }, JOIN_POLL_MS)
    return () => { gone = true; window.clearInterval(t) }
  }, [following])

  const ready = code.replace(/-/g, '').length === 9
  const add = async () => {
    if (!ready || busy) return
    setBusy(true)
    setErr('')
    try {
      const r = await codeApi.add(code, planOf(tools, signIns, bypass, repos))
      setAdded(r)
      setSt(r)
    } catch (e) {
      setErr(codeError(e))
    } finally {
      setBusy(false)
    }
  }
  const again = () => {
    setAdded(null)
    setSt(null)
    setCode('')
    setErr('')
    window.setTimeout(() => input.current?.focus(), 0)
  }

  if (added && st) {
    const name = st.machine?.name || added.name || 'The new computer'
    const linked = st.state === 'joined' ? 'done' : st.state === 'joining' || st.state === 'waiting' ? 'running' : 'failed'
    return (
      <div className="grid min-w-0 gap-2.5" data-add-computer-progress={st.state}>
        <ol className="grid min-w-0 gap-1 text-[13px] text-fg">
          <ProgressRow state="done">The code matched: {added.name || 'the new computer'} has a key from this computer.</ProgressRow>
          <ProgressRow state={linked}>
            {linked === 'done' ? `Linked with ${name}.` : linked === 'running' ? `Linking with ${name}…` : `Not linked: ${st.error || (st.state === 'expired' ? 'the key expired' : 'the key was withdrawn')}.`}
          </ProgressRow>
          {st.machine && (
            <ProgressRow state="waiting">
              Then on {name}&apos;s page: Claude Code installed there, and <b>Sign in to Claude there</b>.{' '}
              <a href={href({ name: 'machine', id: st.machine.id, joined: true })} className="text-accent hover:underline" data-add-open>Open {name}</a>
            </ProgressRow>
          )}
        </ol>
        {st.machine && st.setup && <JoinSetup id={st.machine.id} name={name} />}
        <span><button type="button" onClick={again} className={QUIET} data-add-another>Add another computer</button></span>
      </div>
    )
  }

  return (
    <div className="grid min-w-0 gap-3" data-add-computer-panel>
      <div className="grid min-w-0 gap-1">
        <h3 className="text-[15px] font-semibold text-fg">Add a computer</h3>
        <label htmlFor="add-computer-code" className="text-[13px] text-fg-muted">Type the code the new computer shows.</label>
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        <input
          id="add-computer-code"
          ref={input}
          value={code}
          onChange={(e) => setCode(tidyCode(e.target.value))}
          onKeyDown={(e) => { if (e.key === 'Enter') void add() }}
          placeholder="K7Q-4MZ-8PX"
          spellCheck={false}
          autoComplete="off"
          autoCapitalize="characters"
          inputMode="text"
          maxLength={11}
          aria-describedby="add-computer-where"
          className="mono w-[13ch] min-w-0 rounded-sm border border-border bg-bg px-2.5 py-1.5 text-[20px] tracking-[0.12em] text-fg placeholder:text-fg-faint focus:border-accent focus:outline-none"
          data-add-code
        />
        <button type="button" onClick={() => void add()} disabled={!ready || busy} className={PRIMARY} data-add-go>
          {busy ? 'Adding…' : 'Add'}
        </button>
      </div>
      <span id="add-computer-where" className="text-[12px] text-fg-muted">
        On the new computer, open Caprock and choose <b>I use Caprock on another computer</b> (or Settings → Computers → <b>Link this computer to another</b>): it shows the code.
      </span>
      {err && <span role="alert" className="text-[12.5px] text-danger" data-add-error>{err}</span>}
      <details className="min-w-0" data-add-plan>
        <summary className="cursor-pointer text-[13px] text-fg hover:text-accent">Set it up like this computer</summary>
        <div className="mt-2">
          <PlanForm tools={tools} setTools={setTools} signIns={signIns} setSignIns={setSignIns} bypass={bypass} setBypass={setBypass} repos={repos} setRepos={setRepos} />
        </div>
      </details>
      <details className="min-w-0" data-add-install>
        <summary className="cursor-pointer text-[12.5px] text-fg-muted hover:text-fg">No Caprock on the new computer yet?</summary>
        <div className="mt-2 grid min-w-0 gap-1 text-[12.5px] text-fg-muted">
          <span>Install it there, open it, and choose <b>I use Caprock on another computer</b>:</span>
          {INSTALL_COMMANDS.map((c) => (
            <span key={c.os} className="flex min-w-0 flex-wrap items-center gap-2">
              <span className="w-16 shrink-0">{c.os}</span>
              <Copyable command={c.command} className="min-w-0 break-all" />
            </span>
          ))}
        </div>
      </details>
      <details className="min-w-0" data-use-key>
        <summary className="cursor-pointer text-[12.5px] text-fg-muted hover:text-fg">Or use a key instead</summary>
        <div className="mt-2 grid min-w-0 gap-1.5">
          <span className="text-[12px] text-fg-muted">For a computer whose Caprock is too old to show a code, or a terminal with no screen: one key, pasted there.</span>
          <AddWithKey />
        </div>
      </details>
    </div>
  )
}
