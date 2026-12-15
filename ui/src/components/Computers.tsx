/**
 * Settings → Computers (ADR-067): the computers linked with this one, what
 * this computer is in that, and how to add one.
 *
 * Rebuilt 2026-10-20 on a mockup the owner approved, and again 2026-11-20
 * (ADR-099) after his first two-computer test, where he got lost: the role
 * cards did not say which to pick for the computer that runs agents, *access
 * from anywhere* sounded like opening the computer to the internet, nothing
 * said the PC lacked Git and Claude Code, and the laptop did not say whether
 * the PC was ready. Led by a code since 2026-12-15 (ADR-108 amended, the
 * owner's variant B). Top to bottom:
 *
 * - **+ Add a computer** and **Link this computer to another**, always
 *   shown, each opening its panel under them (AddComputer.tsx): type the code
 *   another computer shows, or show this one's. The sidebar's + opens the
 *   first (lib/addcomputer.ts).
 * - **Connected computers**: this one first, then each computer this one
 *   reaches (from `GET /v1/machines`: its state, version, when it last
 *   answered, its readiness read from it — `MachineReadiness` — **Open**,
 *   **Rename** here, **Disconnect** = the old Forget), then each computer
 *   that reaches this one (the `kind: "machine"` devices of `GET
 *   /v1/pair/state`: **Allow** while it waits, **Disconnect** = remove the
 *   device here).
 * - **More ways to link**, a plain heading over what follows.
 * - **What is this computer?** Two cards. *Run agents for another computer*
 *   is the side that shows a link and is reached (the target in ADR-067);
 *   *This is where I work* is the side that pastes a link and reaches the
 *   others (the controller). The stored values stay `secondary` and `main`.
 *   There is no such mode in the daemon: pairing is per link, one way, and a
 *   computer can be both. The cards only pick what is shown below; the
 *   choice is kept in this browser, and until one is made it follows what is
 *   linked (`defaultRole`).
 * - **Set up this computer** (the target): the checklist of `GET /v1/setup`
 *   (`SetupChecklist`) — Git, an agent, its sign-in, a project, and the link,
 *   whose item holds Turn on and Show the link. A daemon without the route
 *   gets the three steps it had (`SecondarySteps`).
 * - **Other ways to add one** (the controller): a ready server, New server,
 *   then three numbered steps for a link, whose number turns into a tick
 *   when it is done (`mainSteps`).
 * - **(i)** opens what the relay is, where access from anywhere is switched
 *   on and off, and what it sends (rule 4, ADR-047).
 *
 * Nothing about the protocol changed: the same `POST /v1/machines` with the
 * link, `POST /v1/pair/code {kind: "machine"}` (which turns access from
 * anywhere on, ADR-058 amended), `POST /v1/pair/remote`, Allow and revoke.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { api, ApiError, errText, type PairedDevice, type RemoteState } from '@/lib/api'
import { machineLook, machinesApi, orderApi, preparing, stopsOn, type Machine, type ServerOrderList } from '@/lib/machines'
import { useApi } from '@/lib/useApi'
import { useNow } from '@/lib/useNow'
import { fmtAgo } from '@/lib/format'
import { href } from '@/lib/router'
import { extTitle } from '@/lib/externalLinks'
import { live } from '@/lib/live'
import { latestByComputer, secretNames, secretsApi, type SecretArrival } from '@/lib/secretshare'
import { COMPUTERS_SECTION } from './Pairing'
import { SetupChecklist } from './SetupChecklist'
import { BrainShareToggle } from './BrainShare'
import { MachineReadiness } from './MachineReadiness'
import { Section, Toggle } from './SettingsParts'
import { Copyable } from './ui'
import { JoinWithKey } from './JoinKey'
import { AddComputerPanel, ShowCode } from './AddComputer'
import { addComputerAsked, onAddComputer, takeAddComputer } from '@/lib/addcomputer'
import { NewServer } from './NewServer'
import { ReadyServer, ServerOrderRows, orderStops, useOrdersEvent } from './ReadyServer'

/** What a failed add means, for a person. */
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

/** `main` (*This is where I work*) reaches the others (it pastes their links); `secondary` (*Run agents for another computer*) is reached (it shows a link). */
export type ComputerRole = 'main' | 'secondary'

export const ROLE_KEY = 'caprock.computers.role'

export const ROLE_LABEL: Record<ComputerRole, string> = { main: 'where I work', secondary: 'runs agents for another computer' }

/** The card picked in this browser, if one was. */
export function readRole(): ComputerRole | null {
  try {
    const v = localStorage.getItem(ROLE_KEY)
    return v === 'main' || v === 'secondary' ? v : null
  } catch { return null }
}

function keepRole(r: ComputerRole) {
  try { localStorage.setItem(ROLE_KEY, r) } catch { /* private window */ }
}

/**
 * The card shown as chosen before anyone chose: a computer that only is
 * reached (computers paired into it, none added here) connects to another;
 * anything else — nothing linked yet, or computers added here — is the main one.
 */
export function defaultRole(reaches: number, reachedBy: number): ComputerRole {
  return reachedBy > 0 && reaches === 0 ? 'secondary' : 'main'
}

/** The computers that paired this one as a computer (ADR-067): they reach it. */
export function reachedBy(devices: readonly PairedDevice[] | undefined): PairedDevice[] {
  return (devices ?? []).filter((d) => d.kind === 'machine')
}

/**
 * The main one's three steps, done or not: 1 install there and choose
 * *Connects to another* — seen here only once its link was pasted; 2 paste
 * the link; 3 Allow there — any computer added that no longer waits for it
 * and was not removed or refused there.
 */
export function mainSteps(machines: readonly Pick<Machine, 'status'>[]): [boolean, boolean, boolean] {
  const added = machines.length > 0
  const allowed = machines.some((m) => m.status !== 'pending' && m.status !== 'revoked' && m.status !== 'refused')
  return [added, added, allowed]
}

/**
 * The other one's three steps: 1 access from anywhere on; 2 the main one
 * chose its card and took the link — seen here as a computer that redeemed
 * it; 3 that computer is allowed here.
 */
export function secondarySteps(remote: Pick<RemoteState, 'enabled'> | undefined, devices: readonly PairedDevice[] | undefined): [boolean, boolean, boolean] {
  const here = reachedBy(devices)
  return [Boolean(remote?.enabled), here.length > 0, here.some((d) => !d.pending)]
}

function thisComputer(): string {
  const ua = typeof navigator === 'undefined' ? '' : navigator.userAgent
  if (/Macintosh/.test(ua)) return 'This Mac'
  if (/Windows/.test(ua)) return 'This PC'
  return 'This computer'
}

const SMALL_BTN = 'shrink-0 rounded-sm border border-border px-2 py-1 text-[12px] text-fg-muted disabled:opacity-50'
const ACCENT_BTN = 'shrink-0 rounded-sm border border-accent px-2 py-1 text-[12px] text-accent hover:bg-accent/10 disabled:opacity-50'

export function Computers() {
  const now = useNow(30_000)
  const [check, setCheck] = useState(0)
  // Each computer is asked how it stands on open and on Check (up to 12 s);
  // the half-minute re-read in between is the local list only, so an open
  // Settings page does not hold every computer's channel up.
  const asked = useRef(-1)
  const list = useApi(() => {
    const fresh = asked.current !== check
    asked.current = check
    return machinesApi.list(fresh)
  }, [check], { live: false, intervalMs: 30_000 })
  const machines = list.data ?? []
  // Ready servers bought here (ADR-114): read every few seconds while one is
  // on its way, so its row moves on and the server shows the moment it joins.
  const [ordering, setOrdering] = useState(false)
  const orders = useApi(() => orderApi.list(), [], { live: false, intervalMs: ordering ? 4000 : 60_000 })
  const anyPreparing = (orders.data?.orders ?? []).some(preparing)
  useEffect(() => { setOrdering(anyPreparing) }, [anyPreparing])
  const refreshOrders = orders.refresh
  const refreshList = list.refresh
  const onOrdersChanged = () => { refreshOrders(); refreshList() }
  useOrdersEvent(refreshOrders)
  const joinedCount = (orders.data?.orders ?? []).filter((o) => o.status === 'joined').length
  useEffect(() => { if (joinedCount > 0) refreshList() }, [joinedCount, refreshList])
  // Access from anywhere and the computers that reach this one; read fast
  // while a link is on screen, so the arriving computer shows at once.
  const [linkUp, setLinkUp] = useState(false)
  const pair = useApi(() => api.pairState(), [], { live: false, intervalMs: linkUp ? 2000 : 10_000 })
  const refreshPair = pair.refresh
  useEffect(() => live.onFrame((f) => { if (f.type === 'devices') refreshPair() }), [refreshPair])
  const here = reachedBy(pair.data?.devices)
  // Which keys each of those computers sent here, by name (ADR-107).
  const received = useApi(() => secretsApi.received(), [], { live: false, intervalMs: 10_000, active: here.length > 0 })
  const sentHere = latestByComputer(received.data)

  const [chosen, setChosen] = useState<ComputerRole | null>(readRole)
  const role = chosen ?? defaultRole(machines.length, here.length)
  const choose = (r: ComputerRole) => { setChosen(r); keepRole(r) }
  const [info, setInfo] = useState(false)
  const total = machines.length + here.length
  // The panel atop the section: Add a computer (type a code) on the computer
  // the user works on, or this computer's own code for another to type. The
  // sidebar's + opens the first (lib/addcomputer.ts).
  const [panel, setPanel] = useState<'add' | 'code' | null>(() => (addComputerAsked() ? 'add' : null))
  const panelRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    takeAddComputer()
    return onAddComputer(() => { takeAddComputer(); setPanel('add') })
  }, [])
  useEffect(() => {
    if (panel) panelRef.current?.scrollIntoView?.({ block: 'nearest' })
  }, [panel])
  const onLinked = () => { list.refresh(); refreshPair() }

  return (
    <Section id={COMPUTERS_SECTION} title="Computers" aside={total > 0 ? <span className="num text-[12px] text-fg-faint">{total} linked</span> : undefined}>
      <div className="grid min-w-0 gap-5 text-[13px]">
        <div className="grid min-w-0 gap-2.5" data-add-row>
          <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
            <button
              type="button"
              onClick={() => setPanel((p) => (p === 'add' ? null : 'add'))}
              aria-expanded={panel === 'add'}
              className="shrink-0 rounded-sm bg-accent px-3.5 py-1.5 text-[13px] font-medium text-panel"
              data-add-computer-open
            >
              + Add a computer
            </button>
            <button
              type="button"
              onClick={() => setPanel((p) => (p === 'code' ? null : 'code'))}
              aria-expanded={panel === 'code'}
              className="shrink-0 rounded-sm border border-border px-3 py-1.5 text-[13px] text-fg hover:border-accent hover:text-accent"
              data-show-code-open
            >
              Link this computer to another
            </button>
          </span>
          {panel && (
            <div ref={panelRef} className="relative grid min-w-0 gap-2 rounded-md border border-border bg-panel-2 px-4 py-3.5" data-computers-panel={panel}>
              <button type="button" onClick={() => setPanel(null)} aria-label="Close" title="Close" className="absolute right-2 top-1.5 px-1.5 text-[16px] leading-none text-fg-faint hover:text-fg">×</button>
              {panel === 'add'
                ? <AddComputerPanel autoFocus />
                : (
                  <>
                    <h3 className="text-[15px] font-semibold text-fg">Link this computer to another</h3>
                    <ShowCode onDone={() => { setPanel(null); onLinked() }} />
                  </>
                )}
            </div>
          )}
        </div>

        <div className="grid min-w-0 gap-1.5" data-connected-computers>
          <div className="flex items-center justify-between gap-2">
            <span className="text-[13.5px] font-medium text-fg">Connected computers</span>
            {machines.length > 0 && (
              <button type="button" onClick={() => setCheck((c) => c + 1)} disabled={list.loading} className="text-[12px] text-accent hover:underline disabled:opacity-50" title="Ask each computer this one reaches how it stands now">
                {list.loading ? 'checking…' : 'Check'}
              </button>
            )}
          </div>
          {list.error && !list.data && <div className="text-danger">Could not read the computers: {list.error.message}</div>}
          <ul className="grid min-w-0 gap-1.5" data-computers>
            <li data-this-computer className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 rounded-md border border-border px-3 py-2">
              <span aria-hidden className="inline-block h-[7px] w-[7px] shrink-0 rounded-full bg-ok" />
              <span className="font-medium text-fg">{thisComputer()}</span>
              <span className="text-fg-muted" data-this-role>· this one · {ROLE_LABEL[role]}</span>
            </li>
            {machines.map((m) => <ComputerRow key={m.id} m={m} now={now} onChanged={list.refresh} stops={orderStops(orders.data?.orders, m.id)} />)}
            <ServerOrderRows orders={orders.data?.orders ?? []} onChanged={onOrdersChanged} />
            {here.map((d) => <ReachesHereRow key={d.id} d={d} now={now} sent={sentHere.get(d.id)} onChanged={refreshPair} />)}
          </ul>
          {total === 0 && list.data && <div className="text-[12.5px] text-fg-faint">No other computer yet. Add one with <b className="font-medium">+ Add a computer</b> above.</div>}
        </div>

        <h3 className="-mb-2 border-t border-border pt-4 text-[13.5px] font-medium text-fg" data-more-ways>More ways to link</h3>
        <div className="grid min-w-0 gap-2" data-computer-role>
          <span className="text-[12.5px] text-fg-muted" id="computer-role-label">What is this computer?</span>
          <div role="radiogroup" aria-labelledby="computer-role-label" className="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-2">
            <RoleCard role="secondary" on={role === 'secondary'} onPick={choose} title="Run agents for another computer">Agents work here. You start and watch them from another computer or your phone.</RoleCard>
            <RoleCard role="main" on={role === 'main'} onPick={choose} title="This is where I work">Other computers and your phone connect to this one.</RoleCard>
          </div>
        </div>

        <div className="grid min-w-0 gap-2" data-add-computer>
          <div className="flex items-center gap-1.5">
            <span className="text-[13.5px] font-medium text-fg">{role === 'main' ? 'Other ways to add one' : 'Set up this computer'}</span>
            <button
              type="button"
              data-relay-info-toggle
              onClick={() => setInfo((v) => !v)}
              aria-expanded={info}
              aria-controls="computers-relay-info"
              aria-label="How computers connect, and what goes through the relay"
              title="How computers connect, and what goes through the relay"
              className={`flex h-[18px] w-[18px] items-center justify-center rounded-full border text-[11px] font-semibold ${info ? 'border-accent text-accent' : 'border-border-strong text-fg-faint hover:text-fg'}`}
            >
              i
            </button>
          </div>
          {info && <RelayInfo remote={pair.data?.remote} />}
          {role === 'main'
            ? <><MainSteps machines={machines} onAdded={list.refresh} orders={orders.data} onOrdered={() => { setOrdering(true); refreshOrders() }} /><CarryToggle /><BrainShareToggle /></>
            : (
              <SetupChecklist
                link={<LinkStep remote={pair.data?.remote} loaded={Boolean(pair.data)} onChanged={refreshPair} onLink={setLinkUp} />}
                pairKey={pairKey(pair.data?.remote, pair.data?.devices)}
                fallback={<SecondarySteps remote={pair.data?.remote} devices={pair.data?.devices} loaded={Boolean(pair.data)} onChanged={refreshPair} onLink={setLinkUp} />}
              />
            )}
          {role !== 'main' && <BrainShareToggle />}
        </div>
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

function RoleCard({ role, on, onPick, title, children }: { role: ComputerRole; on: boolean; onPick: (r: ComputerRole) => void; title: string; children: ReactNode }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      data-role={role}
      onClick={() => onPick(role)}
      className={`grid min-w-0 gap-0.5 rounded-md border px-3 py-2.5 text-left ${on ? 'border-accent bg-accent/10' : 'border-border hover:border-border-strong'}`}
    >
      <b className="font-semibold text-fg">{title}</b>
      <span className="text-[12.5px] text-fg-muted">{children}</span>
    </button>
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

/** On the main one: install there, paste its link, allow this one there. */
function MainSteps({ machines, onAdded, orders, onOrdered }: { machines: Machine[]; onAdded: () => void; orders?: ServerOrderList; onOrdered: () => void }) {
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
    <div className="grid min-w-0 gap-3">
    {orders && orders.sizes.length > 0 && <ReadyServer sizes={orders.sizes} onOrdered={onOrdered} />}
    <NewServer />
    <span className="text-[12.5px] text-fg-muted" data-steps-or>Or with a link the other computer shows:</span>
    <ol className="grid min-w-0 gap-3" data-steps="main">
      <Step n={1} done={done[0]}>
        <span>On the other computer, install Caprock and choose <b>Run agents for another computer</b> in Settings → Computers. It lists what that computer still needs, each with its button.</span>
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
    </div>
  )
}

/** On the computer that runs agents, for a daemon without the checklist: access from anywhere, the other card, this link. */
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
        <span>On the main computer, open Settings → Computers and choose <b>This is where I work</b>.</span>
      </Step>
      <Step n={3} done={done[2]}>
        <LinkShown remote={remote} busy={busy} shown={up ? shown : null} left={left} copied={copied} copy={copy} show={show} />
      </Step>
      {err && <li role="alert" className="text-[12.5px] text-danger">{err}</li>}
    </ol>
  )
}

/**
 * Access from anywhere and the one-time link, as a hook both the three steps
 * and the checklist's last item use.
 */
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
          <button type="button" onClick={() => void turn(true)} disabled={busy} className={ACCENT_BTN}>Turn on</button>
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
          <span>Enter this link on your laptop, in Settings → Computers → <b>This is where I work</b>:</span>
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
      {!quiet && <span>Show this computer&apos;s link, enter it on your laptop, then allow the laptop here.</span>}
      <span className="flex min-w-0 flex-wrap items-center gap-2">
        <button type="button" onClick={() => void show()} disabled={busy} className="rounded-sm border border-border px-2.5 py-1 text-[12.5px] text-fg hover:border-accent hover:text-accent disabled:opacity-50">
          {busy ? 'Making a link…' : 'Show the link'}
        </button>
        {remote && !remote.enabled && <span className="text-[12px] text-fg-faint">Turns on access from anywhere for this computer, if it is off.</span>}
      </span>
    </>
  )
}

/** The checklist's last item: access from anywhere, the link, Allow (in the list above, or the card). */
function LinkStep({ remote, loaded, onChanged, onLink }: { remote?: RemoteState; loaded: boolean; onChanged: () => void; onLink: (up: boolean) => void }) {
  const { busy, err, shown, copied, left, up, turn, show, copy } = useComputerLink(onChanged, onLink)
  return (
    <div className="grid min-w-0 gap-2" data-link-step>
      <JoinWithKey onJoined={onChanged} />
      <span className="text-[12.5px] text-fg-muted">Or turn on access from anywhere, show this computer&apos;s link, and allow your laptop here:</span>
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

/**
 * Behind the (i): how the two connect, where access from anywhere is switched
 * on and off, and what the relay carries (rule 4, ADR-047, ADR-058). Divs, so
 * Settings' explanations switch does not hide what the reader opened.
 */
function RelayInfo({ remote }: { remote?: RemoteState }) {
  let relayHost = remote?.relay ?? ''
  try { if (relayHost) relayHost = new URL(relayHost).host } catch { /* shown as given */ }
  return (
    <div id="computers-relay-info" data-relay-info className="grid min-w-0 gap-2 rounded-md border border-border bg-panel-2 px-3 py-2.5 text-[12.5px] leading-snug text-fg-muted">
      <div>
        Start and watch agents on another computer — a Mac mini, a Linux box, a Windows PC, a server — from the one you work on. Each link is
        one way: the computer you work on reaches the one that showed the link, which does not reach back. A computer can be both.
      </div>
      <div>
        The two talk through a relay. The computer that runs agents waits there with access from anywhere on — switched on in its checklist
        here, by <b>Show the link</b>, by <b>Connect a phone</b> in Settings → Use on your phone, or by <span className="mono">caprock remote on</span>;
        off the same way, or <span className="mono">caprock remote off</span>.{relayHost && <> This computer&apos;s relay is <span className="mono">{relayHost}</span>.</>}
      </div>
      <div data-relay-sends>
        Adding dials the relay the link names, the one the other computer chose. What goes through it is end-to-end encrypted: the relay sees
        that two machines talk, when and how much, never what.
      </div>
    </div>
  )
}

function ComputerRow({ m, now, onChanged, stops }: { m: Machine; now: number; onChanged: () => void; stops?: number }) {
  const look = machineLook(m)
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
  const forget = async () => {
    setBusy(true)
    try { await machinesApi.forget(m.id); onChanged() } catch (e) { setErr(errText(e)) } finally { setBusy(false); setConfirm(false) }
  }
  const tone = { ok: 'text-ok', muted: 'text-fg-muted', warn: 'text-warn', bad: 'text-danger' }[look.tone]
  const dot = { ok: 'bg-ok', muted: 'bg-fg-faint', warn: 'bg-warn', bad: 'bg-danger' }[look.tone]
  let relayHost = m.relay
  try { relayHost = new URL(m.relay).host } catch { /* shown as given */ }
  return (
    <li data-computer={m.id} data-status={m.status} className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 rounded-md border border-border px-3 py-2">
      <span className="min-w-0 flex-1 basis-48">
        <span className="flex min-w-0 items-center gap-1.5">
          <span aria-hidden className={`inline-block h-[7px] w-[7px] shrink-0 rounded-full ${dot}`} />
          {renaming ? (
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
              className="min-w-0 flex-1 rounded-sm border border-accent bg-bg px-1.5 py-0.5 text-[13px] text-fg focus:outline-none"
            />
          ) : (
            <span className="min-w-0 truncate font-medium text-fg" title={m.name}>{m.name}</span>
          )}
          <span className={`shrink-0 text-[12px] ${tone}`} data-computer-state>{look.label}</span>
        </span>
        <span className="block break-words text-[11px] text-fg-faint">
          {'reached from here · '}
          {m.version ? `Caprock ${m.version} · ` : ''}
          {m.last_seen ? `answered ${fmtAgo(m.last_seen, now)}` : 'not heard from since this Caprock started'}
          {` · through ${relayHost}`}
        </span>
        {look.detail && <span className={`mt-0.5 block text-[12px] ${look.tone === 'muted' ? 'text-fg-faint' : 'text-fg-muted'}`} data-computer-detail>{look.detail}</span>}
        {stops ? <span className="mt-0.5 block text-[12px] text-warn" data-computer-stops>A ready server: its subscription is cancelled, and it stops on {stopsOn(stops)}. Copy your work off before then.</span> : null}
        {look.reachable && m.status !== 'offline' && <MachineReadiness m={m} />}
        {err && <span role="alert" className="mt-0.5 block text-[12px] text-danger">{err}</span>}
      </span>
      {confirm ? (
        <span className="flex min-w-0 flex-wrap items-center gap-2 text-[12px]">
          <span className="text-fg-muted">Disconnect {m.name}?</span>
          <button type="button" onClick={() => void forget()} disabled={busy} className="rounded-sm border border-danger px-2 py-1 text-danger disabled:opacity-50">{busy ? 'Disconnecting…' : 'Disconnect'}</button>
          <button type="button" onClick={() => setConfirm(false)} className="rounded-sm border border-border px-2 py-1 text-fg-muted">Cancel</button>
        </span>
      ) : (
        <span className="flex shrink-0 items-center gap-1.5">
          {look.reachable && (
            <a href={href({ name: 'machine', id: m.id })} className="rounded-sm border border-border px-2 py-1 text-[12px] text-fg-muted hover:border-accent hover:text-accent">Open</a>
          )}
          <button type="button" onClick={() => setRenaming(true)} className={`${SMALL_BTN} hover:text-fg`}>Rename</button>
          <button type="button" onClick={() => setConfirm(true)} title="Forgets it and its key here, and asks it to drop this computer" className={`${SMALL_BTN} hover:border-danger hover:text-danger`}>Disconnect</button>
        </span>
      )}
    </li>
  )
}

/** A computer that paired this one as a computer: it reaches this one. */
function ReachesHereRow({ d, now, sent, onChanged }: { d: PairedDevice; now: number; sent?: SecretArrival; onChanged: () => void }) {
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setErr('')
    try { await fn(); onChanged() } catch (e) { setErr(errText(e)) } finally { setBusy(false); setConfirm(false) }
  }
  return (
    <li data-reaches-here={d.id} data-pending={d.pending ? 'yes' : undefined} className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 rounded-md border border-border px-3 py-2">
      <span className="min-w-0 flex-1 basis-48">
        <span className="flex min-w-0 items-center gap-1.5">
          <span aria-hidden className={`inline-block h-[7px] w-[7px] shrink-0 rounded-full ${d.pending ? 'bg-warn' : 'bg-ok'}`} />
          <span className="min-w-0 truncate font-medium text-fg" title={d.name}>{d.name}</span>
          <span className={`shrink-0 text-[12px] ${d.pending ? 'text-warn' : 'text-fg-muted'}`}>{d.pending ? 'waiting for Allow' : 'reaches this one'}</span>
        </span>
        <span className="block text-[11px] text-fg-faint">
          {d.last_seen ? `connected ${fmtAgo(d.last_seen, now)}` : d.paired_at ? `paired ${fmtAgo(d.paired_at, now)}` : 'not connected yet'}
        </span>
        {sent && (
          <span className="block text-[11px] text-fg-muted" data-secrets-arrived title="Kept in this computer's secret store; the values are never shown">
            sent the {secretNames(sent.names)} here {fmtAgo(sent.at, now)}
          </span>
        )}
        {err && <span role="alert" className="mt-0.5 block text-[12px] text-danger">{err}</span>}
      </span>
      {confirm ? (
        <span className="flex min-w-0 flex-wrap items-center gap-2 text-[12px]">
          <span className="text-fg-muted">Disconnect {d.name}? It stops reaching this one at once.</span>
          <button type="button" onClick={() => void act(() => api.pairRevoke(d.id))} disabled={busy} className="rounded-sm border border-danger px-2 py-1 text-danger disabled:opacity-50">{busy ? 'Disconnecting…' : 'Disconnect'}</button>
          <button type="button" onClick={() => setConfirm(false)} className="rounded-sm border border-border px-2 py-1 text-fg-muted">Cancel</button>
        </span>
      ) : (
        <span className="flex shrink-0 items-center gap-1.5">
          {d.pending && (
            <button type="button" onClick={() => void act(() => api.pairAllow(d.id))} disabled={busy} className={ACCENT_BTN}>Allow</button>
          )}
          <button type="button" onClick={() => setConfirm(true)} title="Removes it here: it stops reaching this computer on its next request" className={`${SMALL_BTN} hover:border-danger hover:text-danger`}>Disconnect</button>
        </span>
      )}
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
          Show the link: <Copyable command="caprock pair --computer" /> — it prints a link, valid five minutes, once (or, on its screen,
          Settings → Computers → <b>Run agents for another computer</b> → <b>Show the link</b>). Paste it here. Or do it all at once there:{' '}
          <Copyable command="caprock setup --link" /> lists what that computer still needs and ends with the link.
        </li>
        <li>Allow this computer there by name: answer the question in that terminal, press <b>Allow</b> on its screen, or run <span className="mono">caprock machines allow &lt;name&gt;</span>.</li>
      </ol>
      <div className="mt-2 text-[12px] text-fg-faint">
        On Linux, a computer that should stay reachable with nobody logged in needs <span className="mono">loginctl enable-linger &lt;user&gt;</span> once.
      </div>
    </details>
  )
}
