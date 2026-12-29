/**
 * Settings → Devices → Computers (ADR-067): the user's own computers, linked by a
 * short code. Servers — machines the user brings, and ready servers — are
 * their own section (Servers.tsx).
 *
 * Rebuilt 2026-12-16 (ADR-108 amended) on the design the owner approved,
 * after (translated) "the Computers section is a mess, nothing is clear. I
 * don't understand the difference between Add a computer and Link this
 * computer to another. I want everything big, convenient, clear, no walls of
 * text — only big strokes and choices." Top to bottom:
 *
 * - **The computers**, one large row each: this one first (*<name> · this
 *   one*, *running*), then each computer this one reaches (`GET
 *   /v1/machines`, servers left out) and each that reaches this one (the
 *   `kind: "machine"` devices of `GET /v1/pair/state`), each a dot and one
 *   word — online, offline, waiting… — and **More**, which unfolds the rest:
 *   version, relay, what to do in a state that needs something, readiness,
 *   Open, Rename, Move to Servers, Disconnect (Allow stays on the row while a
 *   computer waits for it: it is the one thing to do).
 * - **+ Connect a computer**: the one action, the same screen on both
 *   computers (ConnectComputer.tsx). The sidebar's + beside Computers, and
 *   its row with none linked, open it (lib/addcomputer.ts).
 * - **Advanced** (folded): bringing Git and forge sign-ins (ADR-113), one
 *   2nd Brain across computers (ADR-118), this computer's own checklist to
 *   run agents for another (ADR-099), linking by a pasted link (ADR-067), and
 *   what the relay carries (rule 4). Not drawn while Connect a computer is
 *   open, whose own Advanced would make it the second on screen.
 *
 * Nothing about pairing changed here: the same `POST /v1/machines` with the
 * link, `POST /v1/pair/code {kind: "machine"}`, `POST /v1/pair/remote`, Allow
 * and revoke.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { api, ApiError, errText, type PairedDevice, type RemoteState } from '@/lib/api'
import { machineLook, machinesApi, stopsOn, useMachines, type Machine } from '@/lib/machines'
import { useApi } from '@/lib/useApi'
import { useNow } from '@/lib/useNow'
import { fmtAgo } from '@/lib/format'
import { href } from '@/lib/router'
import { extTitle } from '@/lib/externalLinks'
import { live } from '@/lib/live'
import { latestByComputer, secretNames, secretsApi, type SecretArrival } from '@/lib/secretshare'
import { COMPUTERS_SECTION } from './Pairing'
import { SetupChecklist } from './SetupChecklist'
import { MyComputers } from './MyComputers'
import { BrainCopyStays, BrainShareToggle } from './BrainShare'
import { MachineReadiness } from './MachineReadiness'
import { REVEAL_EVENT, Section, Toggle } from './SettingsParts'
import { Copyable } from './ui'
import { JoinWithKey } from './JoinKey'
import { ComputersTeamLine } from './ComputersTeamLine'
import { useEnrolledSeen } from '@/lib/teamsSeen'

import { CONNECT_ROW_ID, addComputerAsked, onAddComputer, takeAddComputer } from '@/lib/addcomputer'

import { ConnectComputer, readRole } from './ConnectComputer'
export { readRole, keepRole, ROLE_KEY, type ComputerRole } from './ConnectComputer'

/** What a failed add by link means, for a person. */
export function addError(e: unknown): string {
  if (!(e instanceof ApiError)) return errText(e)
  const msg = (e.body as { error?: string } | undefined)?.error ?? e.message
  switch (e.status) {
    case 400: return `That link did not work: ${msg}. Show a new one on the other computer — a link works once, for five minutes.`
    case 409: return 'The other computer is not taking a computer now: show a new link there.'
    case 503: return `The other computer could not be reached: ${msg}. Is it awake, online, with Caprock running?`
    case 502: return `The other computer refused: ${msg}`
    case 504: return 'The other computer took too long to answer. Try again.'
  }
  return msg
}

/** The computers that paired this one as a computer (ADR-067): they reach it. */
export function reachedBy(devices: readonly PairedDevice[] | undefined): PairedDevice[] {
  return (devices ?? []).filter((d) => d.kind === 'machine')
}

/**
 * Adding by a pasted link: 1 the other computer shows its link — seen here
 * only once it was pasted; 2 paste it; 3 Allow there — any computer added
 * that no longer waits for it and was not removed or refused there.
 */
export function mainSteps(machines: readonly Pick<Machine, 'status'>[]): [boolean, boolean, boolean] {
  const added = machines.length > 0
  const allowed = machines.some((m) => m.status !== 'pending' && m.status !== 'revoked' && m.status !== 'refused')
  return [added, added, allowed]
}

/**
 * Being added by a link: 1 access from anywhere on; 2 the other computer
 * took the link — seen here as a computer that redeemed it; 3 it is allowed.
 */
export function secondarySteps(remote: Pick<RemoteState, 'enabled'> | undefined, devices: readonly PairedDevice[] | undefined): [boolean, boolean, boolean] {
  const here = reachedBy(devices)
  return [Boolean(remote?.enabled), here.length > 0, here.some((d) => !d.pending)]
}

/** One word for a computer's state, as its row shows it. */
export function stateWord(m: Pick<Machine, 'name' | 'status' | 'error' | 'kind' | 'role'>): string {
  const label = machineLook(m).label
  return ({ 'waiting for Allow': 'waiting', 'removed there': 'removed', 'slow to answer': 'slow' } as Record<string, string>)[label] ?? label
}

function thisComputer(): string {
  const ua = typeof navigator === 'undefined' ? '' : navigator.userAgent
  if (/Macintosh/.test(ua)) return 'This Mac'
  if (/Windows/.test(ua)) return 'This PC'
  return 'This computer'
}

const ROW = 'grid min-w-0 gap-2 rounded-lg border border-border bg-panel px-4 py-3'
const SMALL_BTN = 'shrink-0 rounded-md border border-border px-2.5 py-1 text-[12.5px] text-fg-muted hover:text-fg disabled:opacity-50'
const ACCENT_BTN = 'shrink-0 rounded-md bg-accent px-3 py-1 text-[12.5px] font-medium text-panel disabled:opacity-50'
const TONE_DOT = { ok: 'bg-ok', muted: 'bg-fg-faint', warn: 'bg-warn', bad: 'bg-danger' } as const
const TONE_TEXT = { ok: 'text-ok', muted: 'text-fg-muted', warn: 'text-warn', bad: 'text-danger' } as const

/** A row's head: dot, name, a note after it, the one word, and what is on the right. */
export function RowHead({ tone, name, note, word, children }: { tone: keyof typeof TONE_DOT; name: ReactNode; note?: ReactNode; word: string; children?: ReactNode }) {
  return (
    <div className="flex min-w-0 items-center gap-3">
      <span aria-hidden className={`inline-block h-[10px] w-[10px] shrink-0 rounded-full ${TONE_DOT[tone]}`} />
      <span className="flex min-w-0 flex-1 items-baseline gap-2">
        <span className="min-w-0 truncate text-[15px] font-semibold text-fg">{name}</span>
        {note && <span className="shrink-0 text-[13px] text-fg-muted">{note}</span>}
      </span>
      <span className={`shrink-0 text-[13.5px] ${TONE_TEXT[tone]}`} data-computer-state>{word}</span>
      {children}
    </div>
  )
}

/** The More toggle at a row's end. */
export function MoreButton({ open, onClick, label }: { open: boolean; onClick: () => void; label: string }) {
  return (
    <button type="button" onClick={onClick} aria-expanded={open} aria-label={`More about ${label}`} title="More"
      className="flex h-7 shrink-0 items-center gap-1 rounded-md px-2 text-[12.5px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg" data-computer-more>
      More <span aria-hidden className={`inline-block transition-transform ${open ? 'rotate-180' : ''}`}>▾</span>
    </button>
  )
}

export function Computers() {
  const now = useNow(30_000)
  const [check, setCheck] = useState(0)
  // Each computer is asked how it stands on open and on Check (up to 12 s);
  // the half-minute re-read in between is the local list only.
  const asked = useRef(-1)
  const list = useApi(() => {
    const fresh = asked.current !== check
    asked.current = check
    return machinesApi.list(fresh)
  }, [check], { live: false, intervalMs: 30_000 })
  const computers = (list.data ?? []).filter((m) => !m.server)
  // Access from anywhere and the computers that reach this one.
  const [linkUp, setLinkUp] = useState(false)
  const pair = useApi(() => api.pairState(), [], { live: false, intervalMs: linkUp ? 2000 : 10_000 })
  const refreshPair = pair.refresh
  useEffect(() => live.onFrame((f) => { if (f.type === 'devices') refreshPair() }), [refreshPair])
  const [missed, setMissed] = useState('')
  const here = reachedBy(pair.data?.devices)
  // Which keys each of those computers sent here, by name (ADR-107).
  const received = useApi(() => secretsApi.received(), [], { live: false, intervalMs: 10_000, active: here.length > 0 })
  const sentHere = latestByComputer(received.data)

  // The Connect screen: the sidebar's + opens it (lib/addcomputer.ts).
  const [connecting, setConnecting] = useState(() => addComputerAsked())
  const panelRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    takeAddComputer()
    return onAddComputer(() => { takeAddComputer(); setConnecting(true) })
  }, [])
  useEffect(() => {
    // Its top in view when it would be cut: the code and what to do with it
    // come first, even in the app's smallest window (720×480), where
    // `nearest` — and Settings scrolling the section to its top after — left
    // them below the fold.
    if (!connecting) return
    const show = () => {
      const el = panelRef.current
      if (el && el.getBoundingClientRect().bottom > window.innerHeight) el.scrollIntoView?.({ block: 'start' })
    }
    show()
    const onReveal = (e: Event) => {
      const id = (e as CustomEvent<string>).detail
      const el = panelRef.current
      if (el && id && document.getElementById(id)?.contains(el)) window.setTimeout(show, 0)
    }
    window.addEventListener(REVEAL_EVENT, onReveal)
    return () => window.removeEventListener(REVEAL_EVENT, onReveal)
  }, [connecting])
  const onLinked = () => { list.refresh(); refreshPair() }
  const total = computers.length + here.length
  const enrolledSeen = useEnrolledSeen()
  // A computer that joined another (it runs agents for it) opens on its own
  // checklist: Home's *Open the checklist* lands here.
  const [advancedOpen, setAdvancedOpen] = useState(() => readRole() === 'secondary')

  return (
    <Section id={COMPUTERS_SECTION} title="Computers" aside={total > 0 ? <span className="num text-[12px] text-fg-faint">{total + 1} linked</span> : undefined}>
      <div className="grid min-w-0 gap-4 text-[13px]">
        {list.error && !list.data && <div className="text-danger">Could not read the computers: {list.error.message}</div>}
        <ul className="grid min-w-0 gap-2" data-computers>
          <li data-this-computer className={ROW}>
            <RowHead tone="ok" name={pair.data?.remote?.name || thisComputer()} note="· this one" word="running" />
          </li>
          {computers.map((m) => <ComputerRow key={m.id} m={m} now={now} onChanged={list.refresh} onMissed={setMissed} />)}
          {here.map((d) => <ReachesHereRow key={d.id} d={d} now={now} sent={sentHere.get(d.id)} onChanged={refreshPair} />)}
        </ul>
        {missed && <span role="alert" className="text-[12.5px] text-warn" data-computer-missed>{missed}</span>}
        {!connecting && <MyComputers computers={computers} onChanged={onLinked} />}
        {!connecting && <ComputersTeamLine computers={total + 1} enrolled={enrolledSeen !== false} now={now} />}

        <div ref={panelRef} id={CONNECT_ROW_ID} className="min-w-0 scroll-mt-[var(--settings-top,4rem)]" data-connect-row>
          {connecting
            ? <ConnectComputer onDone={() => { setConnecting(false); onLinked() }} />
            : (
              <button
                type="button"
                onClick={() => setConnecting(true)}
                className="flex w-full items-center justify-center gap-2 rounded-lg border border-dashed border-border-strong px-4 py-3.5 text-[15px] font-semibold text-accent hover:border-accent hover:bg-accent/5"
                data-connect-open
              >
                <span aria-hidden className="text-[18px] leading-none">+</span> Connect a computer
              </button>
            )}
        </div>

        {/* One Advanced on screen: while Connect a computer is open, its own
            Advanced is the one (owner, 2026-12-17: it read twice, inside the
            card and under it); this one is back once it closes. */}
        {!connecting && <details className="min-w-0" open={advancedOpen} onToggle={(e) => setAdvancedOpen(e.currentTarget.open)} data-computers-advanced>
          <summary className="cursor-pointer text-[12.5px] text-fg-muted hover:text-fg">Advanced</summary>
          <div className="mt-3 grid min-w-0 gap-5">
            <div className="grid min-w-0 gap-3">
              <CarryToggle />
              <BrainShareToggle />
            </div>
            {computers.length > 0 && (
              <span>
                <button type="button" onClick={() => setCheck((c) => c + 1)} disabled={list.loading} className={SMALL_BTN} title="Ask each computer this one reaches how it stands now">
                  {list.loading ? 'Checking…' : 'Check each computer now'}
                </button>
              </span>
            )}
            <div className="grid min-w-0 gap-2" data-add-computer>
              <b className="text-[13px] font-semibold text-fg">Run agents here for another computer</b>
              <SetupChecklist
                link={<LinkStep remote={pair.data?.remote} loaded={Boolean(pair.data)} onChanged={refreshPair} onLink={setLinkUp} />}
                pairKey={pairKey(pair.data?.remote, pair.data?.devices)}
                fallback={<SecondarySteps remote={pair.data?.remote} devices={pair.data?.devices} loaded={Boolean(pair.data)} onChanged={refreshPair} onLink={setLinkUp} />}
              />
            </div>
            <div className="grid min-w-0 gap-2" data-add-by-link>
              <b className="text-[13px] font-semibold text-fg">Add one with a link it shows</b>
              <MainSteps machines={list.data ?? []} onAdded={list.refresh} />
            </div>
            <RelayInfo remote={pair.data?.remote} />
          </div>
        </details>}
      </div>
    </Section>
  )
}

/**
 * Bring my Git and GitHub/GitLab sign-ins to computers I link (ADR-113): on
 * unless turned off. Named here with what it sends, always (rule 4).
 */
export function CarryToggle() {
  const cfg = useApi(() => api.settings(), [], { live: false })
  const [picked, setPicked] = useState<boolean | null>(null)
  const [error, setError] = useState('')
  if (!cfg.data) return null
  const on = picked ?? cfg.data.carry_sign_ins !== false
  const set = async (v: boolean) => {
    setError('')
    setPicked(v)
    try {
      await api.saveSettings({ carry_sign_ins: v } as Parameters<typeof api.saveSettings>[0])
      cfg.refresh()
    } catch (e) {
      setPicked(null)
      setError(errText(e))
    }
  }
  return (
    <div className="grid gap-1" data-carry-toggle>
      <Toggle
        keep
        checked={on}
        onChange={(v) => void set(v)}
        label="Bring my Git and GitHub/GitLab sign-ins to computers I link"
        hint={<>When a computer you link here opens with them missing, Caprock sends it, through your end-to-end encrypted link and nowhere else: your Git name and email, and the GitHub CLI&apos;s and GitLab CLI&apos;s sign-ins on this computer (their tokens, handed to the same CLIs there), then makes an SSH key there and adds it to them. Never stored or logged by Caprock; each is removable from that computer&apos;s page. Off, each is a click there.</>}
      />
      {error && <span role="alert" className="text-[12.5px] text-danger">{error}</span>}
    </div>
  )
}

/** One numbered step; the number is a tick once it is done. */
function Step({ n, done, children }: { n: number; done: boolean; children: ReactNode }) {
  return (
    <li data-step={n} data-done={done ? 'yes' : 'no'} className="flex min-w-0 gap-2.5">
      <span
        aria-label={done ? `Step ${n}, done` : `Step ${n}`}
        className={`mt-[1px] flex h-[22px] w-[22px] shrink-0 items-center justify-center rounded-full text-[12px] font-semibold ${done ? 'bg-ok text-panel' : 'bg-panel-2 text-fg-muted'}`}
      >
        {done ? '✓' : n}
      </span>
      <div className="grid min-w-0 flex-1 gap-1.5 pt-[2px] text-[13px] text-fg">{children}</div>
    </li>
  )
}

/** Adding by a pasted link: show it there, paste it here, allow this one there. */
function MainSteps({ machines, onAdded }: { machines: Machine[]; onAdded: () => void }) {
  const [link, setLink] = useState('')
  const [adding, setAdding] = useState(false)
  const [addErr, setAddErr] = useState('')
  const [added, setAdded] = useState<Machine | null>(null)
  const done = mainSteps(machines)

  const add = async () => {
    const l = link.trim()
    if (!l) return
    setAdding(true)
    setAddErr('')
    setAdded(null)
    try {
      const m = await machinesApi.add(l)
      setAdded(m)
      setLink('')
      onAdded()
    } catch (e) {
      setAddErr(addError(e))
    } finally {
      setAdding(false)
    }
  }

  return (
    <ol className="grid min-w-0 gap-3" data-steps="main">
      <Step n={1} done={done[0]}>
        <span>On the other computer: Settings → Devices → Computers → Advanced → <b>Show the link</b>.</span>
        <OtherComputerSteps />
      </Step>
      <Step n={2} done={done[1]}>
        <label htmlFor="computer-link">Paste the link it shows:</label>
        <div className="flex min-w-0 flex-wrap gap-2">
          <input
            id="computer-link"
            value={link}
            onChange={(e) => setLink(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') void add() }}
            placeholder="Paste the link here"
            spellCheck={false}
            autoComplete="off"
            className="mono min-w-0 flex-1 basis-56 rounded-sm border border-border bg-bg px-2.5 py-1.5 text-[12.5px] text-fg placeholder:text-fg-faint focus:border-accent focus:outline-none"
          />
          <button type="button" onClick={() => void add()} disabled={adding || !link.trim()}
            className="shrink-0 rounded-sm bg-accent px-3 py-1.5 text-[13px] font-medium text-panel disabled:opacity-50">
            {adding ? 'Adding…' : 'Add'}
          </button>
        </div>
        {addErr && <span role="alert" className="text-[12.5px] text-danger">{addErr}</span>}
      </Step>
      <Step n={3} done={done[2]}>
        <span>Allow this computer there: press <b>Allow</b> on the card its screen shows, or run <span className="mono">caprock machines allow</span> with this computer&apos;s name.</span>
        {added && machines.find((x) => x.id === added.id)?.status !== 'online' && (
          <span role="status" className="text-[12.5px] text-fg-muted">
            {added.status === 'pending'
              ? <>Added <b className="text-fg">{added.name}</b>. Now allow it there.</>
              : <>Added <b className="text-fg">{added.name}</b> — {machineLook(added).label}.</>}
          </span>
        )}
      </Step>
    </ol>
  )
}

/** For a daemon without the checklist: access from anywhere, the other computer, this link. */
function SecondarySteps({ remote, devices, loaded, onChanged, onLink }: { remote?: RemoteState; devices?: PairedDevice[]; loaded: boolean; onChanged: () => void; onLink: (up: boolean) => void }) {
  const done = secondarySteps(remote, devices)
  const { busy, err, shown, copied, left, up, turn, show, copy } = useComputerLink(onChanged, onLink)
  const status = remoteStatus(remote)

  return (
    <ol className="grid min-w-0 gap-3" data-steps="secondary">
      <Step n={1} done={done[0]}>
        <AnywhereLine remote={remote} loaded={loaded} busy={busy} turn={turn} status={status} />
      </Step>
      <Step n={2} done={done[1]}>
        <span>On the other computer, open Settings → Devices → Computers → Advanced → <b>Add one with a link it shows</b>.</span>
      </Step>
      <Step n={3} done={done[2]}>
        <LinkShown remote={remote} busy={busy} shown={up ? shown : null} left={left} copied={copied} copy={copy} show={show} />
      </Step>
      {err && <li role="alert" className="text-[12.5px] text-danger">{err}</li>}
    </ol>
  )
}

/** Access from anywhere and the one-time link, as a hook the steps and the checklist use. */
function useComputerLink(onChanged: () => void, onLink: (up: boolean) => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [shown, setShown] = useState<{ link: string; until: number } | null>(null)
  const [copied, setCopied] = useState(false)
  const tick = useNow(1000)
  const left = shown ? Math.max(0, Math.round((shown.until - tick) / 1000)) : 0
  const up = Boolean(shown && left > 0)
  useEffect(() => { onLink(up) }, [up, onLink])
  useEffect(() => () => onLink(false), [onLink])

  const turn = async (on: boolean) => {
    setBusy(true)
    setErr('')
    try { await api.setRemote(on); onChanged() } catch (e) { setErr(errText(e)) } finally { setBusy(false) }
  }
  const show = async () => {
    setBusy(true)
    setErr('')
    try {
      const r = await api.pairComputerCode()
      const link = r.remote?.link || `${r.url}/#/pair?code=${r.code}`
      setShown({ link, until: Date.now() + r.expires_in_sec * 1000 })
      onChanged()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  const copy = () => {
    if (!shown) return
    void navigator.clipboard?.writeText(shown.link).then(() => {
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    })
  }
  return { busy, err, shown, copied, left, up, turn, show, copy }
}

function remoteStatus(remote?: RemoteState): string {
  return remote?.status === 'online' ? '' : remote?.status === 'connecting' ? ' · connecting…' : remote?.enabled ? ` · offline${remote.error ? `: ${remote.error}` : ', retrying'}` : ''
}

/** The rule-4 line beside Turn on (ADR-047, ADR-058): what turning it on lets in, and what not. */
export const ANYWHERE_SAFE = 'End-to-end encrypted. The relay sees that your computers talk, never what. Nothing reaches this computer until you press Allow here.'

function AnywhereLine({ remote, loaded, busy, turn, status }: { remote?: RemoteState; loaded: boolean; busy: boolean; turn: (on: boolean) => Promise<void>; status: string }) {
  if (!loaded) return <span>Turn on access from anywhere</span>
  if (!remote) return <span>Access from anywhere is not in this build of Caprock, so this computer cannot be reached from another. Update Caprock here.</span>
  return (
    <span className="grid min-w-0 gap-1">
      {remote.enabled ? (
        <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1" data-anywhere="on">
          <span>Turn on access from anywhere <span className="text-ok">— on</span><span className="text-fg-muted">{status}</span></span>
          <button type="button" onClick={() => void turn(false)} disabled={busy} className="text-[12px] text-fg-faint underline hover:text-danger disabled:opacity-50">Turn off</button>
        </span>
      ) : (
        <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1" data-anywhere="off">
          <span>Turn on access from anywhere</span>
          <button type="button" onClick={() => void turn(true)} disabled={busy} className="shrink-0 rounded-sm border border-accent px-2 py-1 text-[12px] text-accent hover:bg-accent/10 disabled:opacity-50">Turn on</button>
        </span>
      )}
      <span className="text-[12px] text-fg-muted" data-anywhere-safe>{ANYWHERE_SAFE}</span>
    </span>
  )
}

function LinkShown({ remote, busy, shown, left, copied, copy, show, quiet }: { remote?: RemoteState; busy: boolean; shown: { link: string } | null; left: number; copied: boolean; copy: () => void; show: () => Promise<void>; quiet?: boolean }) {
  if (shown) {
    return (
      <>
        <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <span>Paste this link on your other computer, in Settings → Devices → Computers → Advanced → <b>Add one with a link it shows</b>:</span>
          <span className="text-[12px] text-fg-muted" data-link-valid>valid {Math.ceil(left / 60)} more min, once ·</span>
          <button type="button" onClick={copy} className="text-[12px] text-accent hover:underline">{copied ? 'Copied ✓' : 'Copy'}</button>
        </span>
        <code data-computer-link className="mono block min-w-0 select-all break-all rounded-sm border border-border bg-panel-2 px-2 py-1.5 text-[11.5px] text-fg">{shown.link}</code>
        <span className="text-[12px] text-fg-muted">When it arrives, this screen asks you to <b>Allow</b> it by name. Until then it reaches nothing.</span>
      </>
    )
  }
  return (
    <>
      {!quiet && <span>Show this computer&apos;s link, paste it on your other computer, then allow that one here.</span>}
      <span className="flex min-w-0 flex-wrap items-center gap-2">
        <button type="button" onClick={() => void show()} disabled={busy} className="rounded-sm border border-border px-2.5 py-1 text-[12.5px] text-fg hover:border-accent hover:text-accent disabled:opacity-50">
          {busy ? 'Making a link…' : 'Show the link'}
        </button>
        {remote && !remote.enabled && <span className="text-[12px] text-fg-faint">Turns on access from anywhere for this computer, if it is off.</span>}
      </span>
    </>
  )
}

/** The checklist's last item: a key, or access from anywhere, the link, Allow. */
function LinkStep({ remote, loaded, onChanged, onLink }: { remote?: RemoteState; loaded: boolean; onChanged: () => void; onLink: (up: boolean) => void }) {
  const { busy, err, shown, copied, left, up, turn, show, copy } = useComputerLink(onChanged, onLink)
  return (
    <div className="grid min-w-0 gap-2" data-link-step>
      <JoinWithKey onJoined={onChanged} />
      <span className="text-[12.5px] text-fg-muted">Or turn on access from anywhere, show this computer&apos;s link, and allow your other computer here:</span>
      <AnywhereLine remote={remote} loaded={loaded} busy={busy} turn={turn} status={remoteStatus(remote)} />
      <div className="grid min-w-0 gap-1.5">
        <LinkShown quiet remote={remote} busy={busy} shown={up ? shown : null} left={left} copied={copied} copy={copy} show={show} />
      </div>
      {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
    </div>
  )
}

/** Changes when access from anywhere or the computers that reach this one change: the checklist reads again at once. */
function pairKey(remote?: RemoteState, devices?: PairedDevice[]): string {
  return `${remote?.enabled ? 1 : 0}:${reachedBy(devices).map((d) => `${d.id}${d.pending ? 'p' : ''}`).join(',')}`
}

/** What the relay is, where access from anywhere is switched on and off, and what it carries (rule 4, ADR-047, ADR-058). */
function RelayInfo({ remote }: { remote?: RemoteState }) {
  let relayHost = remote?.relay ?? ''
  try { if (relayHost) relayHost = new URL(relayHost).host } catch { /* shown as given */ }
  return (
    <div id="computers-relay-info" data-relay-info className="grid min-w-0 gap-2 rounded-md border border-border bg-panel-2 px-3 py-2.5 text-[12.5px] leading-snug text-fg-muted">
      <div>
        Each link is one way: the computer that adds another reaches it, and the one added does not reach back. A computer can be both.
      </div>
      <div>
        The two talk through a relay. A computer that is reached waits there with access from anywhere on — switched on by connecting it,
        by its checklist here, by <b>Connect a phone</b> in Settings → Devices → Use on your phone, or by <span className="mono">caprock remote on</span>;
        off the same way, or <span className="mono">caprock remote off</span>.{relayHost && <> This computer&apos;s relay is <span className="mono">{relayHost}</span>.</>}
      </div>
      <div data-relay-sends>
        What goes through it is end-to-end encrypted: the relay sees that two machines talk, when and how much, never what.
      </div>
    </div>
  )
}

/** A computer this one reaches: one big row, the rest under More. */
export function ComputerRow({ m, now, onChanged, onMissed, stops }: { m: Machine; now: number; onChanged: () => void; onMissed?: (line: string) => void; stops?: number }) {
  const look = machineLook(m)
  const [more, setMore] = useState(false)
  const [renaming, setRenaming] = useState(false)
  const [name, setName] = useState(m.name)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  useEffect(() => { if (!renaming) setName(m.name) }, [m.name, renaming])

  const rename = async () => {
    const n = name.trim()
    setRenaming(false)
    if (!n || n === m.name) return
    try { await machinesApi.rename(m.id, n); onChanged() } catch (e) { setErr(errText(e)) }
  }
  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setErr('')
    try { await fn(); onChanged() } catch (e) { setErr(errText(e)) } finally { setBusy(false); setConfirm(false) }
  }
  // Removed on every one of the user's computers; its row goes, so what did
  // not answer is said under the list.
  const removeMine = async () => {
    const { missed } = await machinesApi.removeMine(m.id)
    onMissed?.(missed.length ? `${missed.join(', ')} did not answer and may still list ${m.name}: disconnect it there too.` : '')
  }
  let relayHost = m.relay
  try { relayHost = new URL(m.relay).host } catch { /* shown as given */ }
  const nameEl = renaming
    ? (
      <input
        autoFocus
        aria-label="Computer name"
        value={name}
        maxLength={40}
        onChange={(e) => setName(e.target.value)}
        onBlur={() => void rename()}
        onKeyDown={(e) => {
          if (e.key === 'Enter') void rename()
          if (e.key === 'Escape') { setName(m.name); setRenaming(false) }
        }}
        className="min-w-0 rounded-md border border-accent bg-bg px-2 py-0.5 text-[14px] text-fg focus:outline-none"
      />
    )
    : <span title={m.name}>{m.name}</span>
  return (
    <li data-computer={m.id} data-status={m.status} className={ROW}>
      <RowHead tone={look.tone} name={nameEl} word={stateWord(m)}>
        <MoreButton open={more} onClick={() => setMore((v) => !v)} label={m.name} />
      </RowHead>
      {stops ? <span className="text-[12.5px] text-warn" data-computer-stops>A ready server: its subscription is cancelled, and it stops on {stopsOn(stops)}. Copy your work off before then.</span> : null}
      {more && (
        <div className="grid min-w-0 gap-2 border-t border-border pt-2.5 text-[12.5px]" data-computer-details>
          <span className="break-words text-fg-faint">
            {m.version ? `Caprock ${m.version} · ` : ''}
            {m.last_seen ? `answered ${fmtAgo(m.last_seen, now)}` : 'not heard from since this Caprock started'}
            {` · through ${relayHost}`}
          </span>
          {look.detail && <span className="text-fg-muted" data-computer-detail>{look.detail}</span>}
          {look.reachable && m.status !== 'offline' && <MachineReadiness m={m} />}
          {confirm ? (
            <span className="flex min-w-0 flex-wrap items-center gap-2">
              <span className="text-fg-muted">{m.mine ? `Disconnect ${m.name} from all your computers?` : `Disconnect ${m.name}?`}</span>
              <BrainCopyStays machine={m.id} />
              <button type="button" onClick={() => void act(() => (m.mine ? removeMine() : machinesApi.forget(m.id)))} disabled={busy} className="rounded-md border border-danger px-2.5 py-1 text-danger disabled:opacity-50">{busy ? 'Disconnecting…' : 'Disconnect'}</button>
              <button type="button" onClick={() => setConfirm(false)} className={SMALL_BTN}>Cancel</button>
            </span>
          ) : (
            <span className="flex min-w-0 flex-wrap items-center gap-1.5">
              {look.reachable && (
                <a href={href({ name: 'machine', id: m.id })} className={`${SMALL_BTN} hover:border-accent hover:text-accent`}>Open</a>
              )}
              <button type="button" onClick={() => setRenaming(true)} className={SMALL_BTN}>Rename</button>
              <button type="button" onClick={() => void act(() => machinesApi.setServer(m.id, !m.server))} disabled={busy} className={SMALL_BTN} data-computer-move>
                {m.server ? 'Move to Computers' : 'Move to Servers'}
              </button>
              <button type="button" onClick={() => setConfirm(true)} title="Forgets it and its key here, and asks it to drop this computer" className={`${SMALL_BTN} hover:border-danger hover:text-danger`}>Disconnect</button>
            </span>
          )}
        </div>
      )}
      {err && <span role="alert" className="text-[12px] text-danger">{err}</span>}
    </li>
  )
}

/** A computer that paired this one as a computer: it reaches this one. */
function ReachesHereRow({ d, now, sent, onChanged }: { d: PairedDevice; now: number; sent?: SecretArrival; onChanged: () => void }) {
  const [more, setMore] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setErr('')
    try { await fn(); onChanged() } catch (e) { setErr(errText(e)) } finally { setBusy(false); setConfirm(false) }
  }
  return (
    <li data-reaches-here={d.id} data-pending={d.pending ? 'yes' : undefined} className={ROW}>
      <RowHead tone={d.pending ? 'warn' : 'ok'} name={d.name} note={d.pending ? undefined : '· reaches this one'} word={d.pending ? 'waiting' : 'linked'}>
        {d.pending && <button type="button" onClick={() => void act(() => api.pairAllow(d.id))} disabled={busy} className={ACCENT_BTN}>Allow</button>}
        <MoreButton open={more} onClick={() => setMore((v) => !v)} label={d.name} />
      </RowHead>
      {more && (
        <div className="grid min-w-0 gap-2 border-t border-border pt-2.5 text-[12.5px]" data-computer-details>
          <span className="text-fg-faint">
            {d.last_seen ? `connected ${fmtAgo(d.last_seen, now)}` : d.paired_at ? `paired ${fmtAgo(d.paired_at, now)}` : 'not connected yet'}
          </span>
          {sent && (
            <span className="text-fg-muted" data-secrets-arrived title="Kept in this computer's secret store; the values are never shown">
              sent the {secretNames(sent.names)} here {fmtAgo(sent.at, now)}
            </span>
          )}
          {confirm ? (
            <span className="flex min-w-0 flex-wrap items-center gap-2">
              <span className="text-fg-muted">Disconnect {d.name}? It stops reaching this one at once.</span>
              <button type="button" onClick={() => void act(() => api.pairRevoke(d.id))} disabled={busy} className="rounded-md border border-danger px-2.5 py-1 text-danger disabled:opacity-50">{busy ? 'Disconnecting…' : 'Disconnect'}</button>
              <button type="button" onClick={() => setConfirm(false)} className={SMALL_BTN}>Cancel</button>
            </span>
          ) : (
            <span><button type="button" onClick={() => setConfirm(true)} title="Removes it here: it stops reaching this computer on its next request" className={`${SMALL_BTN} hover:border-danger hover:text-danger`}>Disconnect</button></span>
          )}
        </div>
      )}
      {err && <span role="alert" className="text-[12px] text-danger">{err}</span>}
    </li>
  )
}

/** The same on the other computer, from a terminal there (SSH is fine). */
function OtherComputerSteps() {
  return (
    <details className="group min-w-0 rounded-md border border-border px-3 py-2" data-computer-steps>
      <summary className="cursor-pointer text-[12.5px] text-fg-muted hover:text-fg">How to install, or do it from its terminal</summary>
      <ol className="mt-2 grid list-decimal gap-2 pl-5 text-[12.5px] text-fg-muted">
        <li>
          Install Caprock there — the app, or the daemon alone on a machine with no screen:{' '}
          <Copyable command="brew install dspv/tap/caprock" /> (macOS, Linux), <Copyable command="scoop install caprock" /> (Windows), or a build from{' '}
          <a href="https://github.com/dspv/caprock/releases" target="_blank" rel="noreferrer" title={extTitle()} className="text-accent hover:underline">Releases</a>.
          Then <Copyable command="caprock up" />.
        </li>
        <li>Turn on access from anywhere: <Copyable command="caprock remote on" /></li>
        <li>
          Show the link: <Copyable command="caprock pair --computer" /> — it prints a link, valid five minutes, once. Paste it here. Or do it
          all at once there: <Copyable command="caprock setup --link" /> lists what that computer still needs and ends with the link.
        </li>
        <li>Allow this computer there by name: answer the question in that terminal, press <b>Allow</b> on its screen, or run <span className="mono">caprock machines allow &lt;name&gt;</span>.</li>
      </ol>
      <div className="mt-2 text-[12px] text-fg-faint">
        On Linux, a computer that should stay reachable with nobody logged in needs <span className="mono">loginctl enable-linger &lt;user&gt;</span> once.
      </div>
    </details>
  )
}

/** For the Servers section: the machines it lists, read as the sidebar reads them. */
export function useServerMachines(): { servers: Machine[]; refresh: () => void } {
  const list = useMachines(15_000)
  return { servers: (list.data ?? []).filter((m) => m.server), refresh: list.refresh }
}
