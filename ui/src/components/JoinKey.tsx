/**
 * Join keys (ADR-108, issue #1095): one paste links a new computer.
 *
 * - **AddWithKey**, folded under *Advanced* in the Connect a
 *   computer panel (ConnectComputer.tsx, since codes led it on 2026-12-15) on
 *   the computer the user works on: first what the new computer needs,
 *   ticked (ADR-108 amended
 *   2026-12-10, issue #1095 variant A) — tools for that user only, this
 *   computer's Git and GitHub sign-ins, Claude Code's bypass warning (an
 *   explicit *I accept*, never ticked by default), repositories to clone.
 *   **Add with a key** makes a key carrying that plan
 *   (`POST /v1/machines/join-key`) and shows it once, with the one PowerShell
 *   line that installs Caprock on a Windows PC and joins, `caprock join
 *   <key>` for a terminal, where to paste it in the app there instead, and
 *   the install command per system. It reads how the key stands every 2 s
 *   while open; when the new computer has joined it opens that computer's
 *   page (`#/m/<id>?joined=1`), where this computer's daemon sets it up and
 *   the page shows each step live. **Cancel** withdraws the key. The key
 *   lives in this component's state alone: never in storage, and gone on
 *   reload.
 * - **JoinWithKey**, beside it in that fold and in the link item of *Set up this computer* on the new
 *   computer: paste the key, **Join** (`POST /v1/join`), and it says what it
 *   did and what is next.
 */
import { useEffect, useState } from 'react'
import { INSTALL_COMMANDS, JOIN_TOOLS, joinApi, joinCommand, joinError, repoLines, windowsJoinLine, type JoinKeyState, type JoinPlan, type JoinResult, type JoinTool } from '@/lib/machines'
import { errText } from '@/lib/api'
import { navigate } from '@/lib/router'
import { useNow } from '@/lib/useNow'
import { CopyTickRows, copyPlan, useCopyTicks, type CopyTicks } from './CarryCopy'
import { Copyable } from './ui'

/** How often an open key is read while it waits. */
export const JOIN_POLL_MS = 2000

function relayHost(relay?: string): string {
  if (!relay) return 'its relay'
  try { return new URL(relay).host } catch { return relay }
}

/** What the open key's line says, for a state the server gave. */
export function joinLine(st: Pick<JoinKeyState, 'state' | 'relay' | 'relay_status' | 'joiner' | 'error' | 'machine'>): string {
  switch (st.state) {
    case 'waiting':
      return st.relay_status === 'online'
        ? 'Waiting for the new computer…'
        : st.relay_status === 'offline'
          ? `Cannot reach ${relayHost(st.relay)} from here${st.error ? `: ${st.error}` : ''}. Retrying.`
          : `Connecting to ${relayHost(st.relay)}…`
    case 'joining': return `${st.joiner || 'The new computer'} has the key. Linking…`
    case 'joined': return `${st.machine?.name ?? st.joiner ?? 'The new computer'} joined.`
    case 'expired': return 'The key expired unused. Make a new one.'
    case 'failed': return st.error ? `The key no longer works: ${st.error}` : 'The key no longer works. Make a new one.'
  }
  return ''
}

/** The ticks a new key starts with: every tool and the sign-ins; never the bypass warning. */
export const DEFAULT_TOOLS: readonly JoinTool[] = JOIN_TOOLS.map((t) => t.id)

/** What the user ticked, as the plan POST /v1/machines/join-key takes. */
export function planOf(tools: readonly JoinTool[], signIns: boolean, acceptBypass: boolean, repos: string, copy?: CopyTicks): JoinPlan {
  const plan: JoinPlan = { ...copyPlan(copy) }
  if (tools.length) plan.tools = JOIN_TOOLS.map((t) => t.id).filter((id) => tools.includes(id))
  if (signIns) plan.sign_ins = true
  if (acceptBypass) plan.accept_bypass = true
  const r = repoLines(repos)
  if (r.length) plan.repos = r
  return plan
}

const TICK = 'h-3.5 w-3.5 shrink-0 accent-[var(--color-accent)]'

/** What the new computer needs, ticked before the key is made. */
export function PlanForm({ tools, setTools, signIns, setSignIns, bypass, setBypass, repos, setRepos, copy }: {
  tools: JoinTool[]; setTools: (t: JoinTool[]) => void
  signIns: boolean; setSignIns: (v: boolean) => void
  bypass: boolean; setBypass: (v: boolean) => void
  repos: string; setRepos: (v: string) => void
  /** The terminal and cloud CLI profiles ticks (ADR-129). */
  copy?: CopyTicks
}) {
  return (
    <fieldset className="grid min-w-0 gap-2 rounded-md border border-border px-3 py-2.5 text-[13px]" data-join-plan>
      <legend className="px-1 text-[12.5px] font-semibold text-fg">What the new computer needs</legend>
      <div className="grid min-w-0 gap-1">
        <span className="text-fg-muted">Tools, installed for that user only — no administrator prompt there:</span>
        <span className="flex min-w-0 flex-wrap gap-x-4 gap-y-1">
          {JOIN_TOOLS.map((t) => (
            <label key={t.id} className="flex items-center gap-1.5">
              <input type="checkbox" className={TICK} checked={tools.includes(t.id)} data-join-tool={t.id}
                onChange={(e) => setTools(e.target.checked ? [...tools, t.id] : tools.filter((x) => x !== t.id))} />
              {t.label}
            </label>
          ))}
        </span>
      </div>
      <label className="flex min-w-0 items-start gap-1.5">
        <input type="checkbox" className={`${TICK} mt-[3px]`} checked={signIns} onChange={(e) => setSignIns(e.target.checked)} data-join-signins />
        <span><b className="font-medium">Sign in to GitHub and Git as me</b> <span className="text-fg-muted">— this computer&apos;s Git name and email and its GitHub and GitLab sign-ins, through the end-to-end encrypted link; an SSH key made there.</span></span>
      </label>
      {copy && <CopyTickRows c={copy} />}
      <label className="flex min-w-0 items-start gap-1.5">
        <input type="checkbox" className={`${TICK} mt-[3px]`} checked={bypass} onChange={(e) => setBypass(e.target.checked)} data-join-bypass />
        <span><b className="font-medium">I accept Claude Code&apos;s bypass warning there</b> <span className="text-fg-muted">— sessions there in Bypass run commands without asking first. Left unticked, Claude Code asks there before its first Bypass session.</span></span>
      </label>
      <label className="grid min-w-0 gap-1">
        <span className="text-fg-muted">Repositories to clone there, one per line (into its dev folder):</span>
        <textarea value={repos} onChange={(e) => setRepos(e.target.value)} rows={2} spellCheck={false} placeholder="https://github.com/you/app" data-join-repos
          className="mono min-w-0 resize-y rounded-sm border border-border bg-bg px-2 py-1.5 text-[12px] text-fg placeholder:text-fg-faint focus:border-accent focus:outline-none" />
      </label>
    </fieldset>
  )
}

/** The plan's ticks and their setters, as PlanForm takes them. */
export interface PlanTicks {
  tools: JoinTool[]; setTools: (t: JoinTool[]) => void
  signIns: boolean; setSignIns: (v: boolean) => void
  bypass: boolean; setBypass: (v: boolean) => void
  repos: string; setRepos: (v: string) => void
  copy: CopyTicks
}

/** The plan's ticks, as a new key starts them. */
export function usePlanTicks(): PlanTicks {
  const [tools, setTools] = useState<JoinTool[]>([...DEFAULT_TOOLS])
  const [signIns, setSignIns] = useState(true)
  const [bypass, setBypass] = useState(false)
  const [repos, setRepos] = useState('')
  const copy = useCopyTicks()
  return { tools, setTools, signIns, setSignIns, bypass, setBypass, repos, setRepos, copy }
}

/** `ticks`: a plan drawn elsewhere on the screen (Connect a computer's), so it is not drawn twice. */
export function AddWithKey({ ticks }: { ticks?: PlanTicks } = {}) {
  const own = usePlanTicks()
  const { tools, setTools, signIns, setSignIns, bypass, setBypass, repos, setRepos, copy } = ticks ?? own
  const [key, setKey] = useState<string | null>(null)
  const [st, setSt] = useState<JoinKeyState | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const now = useNow(1000)
  const open = key !== null && (st?.state === 'waiting' || st?.state === 'joining')

  useEffect(() => {
    if (!open) return
    let gone = false
    const t = window.setInterval(() => {
      // A server key (New server) withdrew this one: it reads as gone.
      joinApi.state().then((s) => { if (!gone) setSt(s.server ? { state: 'none' } : s) }, () => { /* the next read says */ })
    }, JOIN_POLL_MS)
    return () => { gone = true; window.clearInterval(t) }
  }, [open])

  // Joined: its page, where what is left there is offered as clicks.
  const joined = st?.state === 'joined' ? st.machine?.id : undefined
  useEffect(() => {
    if (joined) navigate({ name: 'machine', id: joined, joined: true })
  }, [joined])

  const make = async () => {
    setBusy(true)
    setErr('')
    try {
      const k = await joinApi.make(planOf(tools, signIns, bypass, repos, copy))
      setKey(k.key)
      setSt(k)
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  const cancel = async () => {
    setKey(null)
    setSt(null)
    try { await joinApi.withdraw() } catch (e) { setErr(errText(e)) }
  }

  if (!key || !st || st.state === 'none') {
    return (
      <div className="grid min-w-0 gap-1.5" data-join-key="none">
        {!ticks && <PlanForm tools={tools} setTools={setTools} signIns={signIns} setSignIns={setSignIns} bypass={bypass} setBypass={setBypass} repos={repos} setRepos={setRepos} copy={copy} />}
        <span className="flex min-w-0 flex-wrap items-center gap-2">
          <button type="button" onClick={() => void make()} disabled={busy} className="shrink-0 rounded-sm bg-accent px-3 py-1.5 text-[13px] font-medium text-panel disabled:opacity-50" data-join-key-make>
            {busy ? 'Making a key…' : 'Add with a key'}
          </button>
          <span className="text-[12.5px] text-fg-muted">One key, pasted on the new computer, links it and sets it up as ticked. No link to carry back, no Allow to press there, nothing to watch there.</span>
        </span>
        {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
      </div>
    )
  }

  if (!open) {
    // Expired, burned, or joined (its page opens): the key is gone.
    return (
      <div className="grid min-w-0 gap-1.5" data-join-key={st.state}>
        <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px]">
          <span role="status" className={st.state === 'joined' ? 'text-ok' : 'text-danger'} data-join-key-line>{joinLine(st)}</span>
          <button type="button" onClick={() => void make()} disabled={busy} className="text-accent hover:underline disabled:opacity-50">Make a new key</button>
        </span>
        {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
      </div>
    )
  }
  const left = st.expires_at ? Math.max(0, Math.ceil((st.expires_at - now) / 60_000)) : 0
  const cmd = joinCommand(key)
  return (
    <div className="grid min-w-0 gap-2.5 rounded-md border border-border bg-panel-2 px-3 py-2.5" data-join-key={st.state}>
      <div className="grid min-w-0 gap-1 text-[13px] text-fg" data-join-windows>
        <span><b className="font-semibold">A Windows PC?</b> Paste this one line into PowerShell there, once: it installs Caprock and joins.</span>
        <Copyable command={windowsJoinLine(key)} className="block min-w-0 break-all" />
      </div>
      <ol className="grid min-w-0 list-decimal gap-2 pl-5 text-[13px] text-fg">
        <li className="grid min-w-0 gap-1">
          <span>Otherwise, no Caprock on the new computer yet? Install it there first:</span>
          <span className="grid min-w-0 gap-1 text-[12.5px] text-fg-muted" data-join-install>
            {INSTALL_COMMANDS.map((c) => (
              <span key={c.os} className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="w-16 shrink-0">{c.os}</span>
                <Copyable command={c.command} className="min-w-0 break-all" />
              </span>
            ))}
          </span>
        </li>
        <li className="grid min-w-0 gap-1">
          <span>On the new computer, run this in a terminal:</span>
          <Copyable command={cmd} className="block min-w-0 break-all" />
          <span className="text-[12.5px] text-fg-muted">
            Or, in the Caprock app there, paste the key in Settings → Devices → Computers → <b>Connect a computer</b> → Advanced → <b>Join with a key</b>:
          </span>
          <code data-join-key-value className="mono block min-w-0 select-all break-all rounded-sm border border-border bg-bg px-2 py-1.5 text-[11.5px] text-fg">{key}</code>
        </li>
      </ol>
      <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px]">
        <span role="status" className="text-fg" data-join-key-line>{joinLine(st)}</span>
        <span className="text-fg-muted" data-join-key-left>works once, {left} more min ·</span>
        <button type="button" onClick={() => void cancel()} className="text-fg-faint underline hover:text-danger" data-join-key-cancel>Cancel</button>
      </span>
      <span className="text-[12px] text-fg-muted" data-join-key-safe>
        While the key is open, this computer waits for the new one at {relayHost(st.relay)}, end-to-end encrypted: the relay sees that two computers talk, never what.
        The key carries no secrets, and lets the new computer be started and watched from here — nothing more than a link and Allow.
        {st.setup && ' Once it joins, this computer sets it up as you ticked, and its page here shows each step.'}
      </span>
      {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
    </div>
  )
}

export function JoinWithKey({ onJoined }: { onJoined: () => void }) {
  const [key, setKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [done, setDone] = useState<JoinResult | null>(null)

  const join = async () => {
    const k = key.trim()
    if (!k) return
    setBusy(true)
    setErr('')
    try {
      const r = await joinApi.join(k)
      setDone(r)
      setKey('')
      onJoined()
    } catch (e) {
      setErr(joinError(e))
    } finally {
      setBusy(false)
    }
  }

  if (done) {
    const main = done.controller_name || 'The other computer'
    const steps = done.steps?.length ?? 0
    if (steps > 0) {
      return (
        <div role="status" className="grid min-w-0 gap-1 text-[13px]" data-joined>
          <span className="text-ok">✓ Joined. {main} can now start and watch agents on this computer.</span>
          <span className="text-[12.5px] text-fg-muted">
            {done.turned_on_remote ? `Access from anywhere is on now, through ${relayHost(done.relay)}. ` : ''}
            {main} now sets this computer up as you chose there ({steps} {steps === 1 ? 'step' : 'steps'}); its page there shows each one. No secret came with the key.
          </span>
        </div>
      )
    }
    return (
      <div role="status" className="grid min-w-0 gap-1 text-[13px]" data-joined>
        <span className="text-ok">✓ Joined. {main} can now start and watch agents on this computer.</span>
        <span className="text-[12.5px] text-fg-muted">
          {done.turned_on_remote ? `Access from anywhere is on now, through ${relayHost(done.relay)}. ` : ''}
          Nothing was installed and no secret came with the key. Next, on {main}: this computer&apos;s page lists what is still missing here, each step run here on a click there, and Send secrets.
        </span>
      </div>
    )
  }
  return (
    <div className="grid min-w-0 gap-1.5" data-join-with-key>
      <label htmlFor="join-key" className="text-[13px]"><b>Join with a key</b> — have one from the computer you work on? Paste it here:</label>
      <div className="flex min-w-0 flex-wrap gap-2">
        <input
          id="join-key"
          value={key}
          onChange={(e) => setKey(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') void join() }}
          placeholder="cj1-…"
          spellCheck={false}
          autoComplete="off"
          className="mono min-w-0 flex-1 basis-56 rounded-sm border border-border bg-bg px-2.5 py-1.5 text-[12.5px] text-fg placeholder:text-fg-faint focus:border-accent focus:outline-none"
        />
        <button type="button" onClick={() => void join()} disabled={busy || !key.trim()} className="shrink-0 rounded-sm bg-accent px-3 py-1.5 text-[13px] font-medium text-panel disabled:opacity-50" data-join-go>
          {busy ? 'Joining…' : 'Join'}
        </button>
      </div>
      <span className="text-[12px] text-fg-muted">Turns on access from anywhere here and lets that one computer in. It can take up to a minute.</span>
      {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
    </div>
  )
}
