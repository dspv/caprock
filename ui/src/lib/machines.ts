/**
 * Other computers (ADR-067): the computers this machine reaches, their
 * sessions, and the page that shows one of their sessions.
 *
 * The dashboard only ever talks to its own daemon. That daemon holds each
 * computer's channel and token, and carries a request to it through
 * `/v1/m/{id}/…` (.ai/03-contracts.md § Other computers): `/v1/m/{id}/v1/sessions`
 * is that computer's `GET /v1/sessions`, asked as this machine's paired
 * device there, with the role its owner gave it.
 *
 * - **The list** is `GET /v1/machines`, local and cheap; `?check=1` asks
 *   each computer first (Settings → Devices → Computers does, on open and on Check).
 * - **Their sessions** are one list, `GET /v1/machines/sessions` (Phase 2):
 *   the daemon reads each computer through its channel, keeps the answer a
 *   few seconds for every window, and says on `/v1/live` (`machines`) when
 *   something there changed. One channel per computer stays up while a
 *   window is open, and closes 90 s after none is (ADR-067, connected on
 *   demand).
 * - **The machine page** is this same dashboard opened at
 *   `/?machine=<id>#/session/<sid>`, in a frame of the local one. Its
 *   requests and sockets for `/v1/…` are rewritten to `/v1/m/<id>/v1/…`
 *   before they leave (installMachineProxy), as the phone's page sends them
 *   through its relay (remote/boot.ts): the Session view and its terminal
 *   are the ordinary ones, reading the other computer.
 */
import { useEffect, useMemo } from 'react'
import { ApiError, type SessionSummary } from './api'
import { useApi, type Loaded } from './useApi'
import { live } from './live'
import { needsYou } from './needs'
import { machineBase } from './machinepage'
import { dateWords } from './dateformat'

/** One computer this machine reaches (`GET /v1/machines`). Never a token. */
export interface Machine {
  /** Its relay id: the Ed25519 key, base64url. */
  id: string
  /** This machine's label for it. */
  name: string
  relay: string
  added_at: number
  /** The channel's state, or what the computer last said about this machine:
   *  idle (no channel open), connecting, online, offline, refused, closed,
   *  pending (waiting for Allow there), revoked (removed there). */
  status: MachineStatus
  error?: string
  /** The Caprock it runs, from its last answer. */
  version?: string
  /** This machine's role there. */
  role?: 'viewer' | 'controller'
  /** `machine` when it paired this one as a computer; absent for a computer
   *  from before ADR-067's PR2, which pairs one as a phone. */
  kind?: 'machine'
  last_seen?: number
  streams: number
  /** What the channel to it has cost the relay since the daemon started or
   *  paired it (OQ-14); not shown anywhere yet. Absent from an older daemon. */
  traffic?: { msgs_out: number; msgs_in: number; bytes_out: number; bytes_in: number }
  /** The setup steps that need its own screen, marked done there by hand (issue #1088). */
  setup_done?: string[]
  /** Listed under Settings → Devices → Servers: it joined with a server's key, or the user moved it there. */
  /** One of the user's own computers, all linked with each other. */
  mine?: boolean
  server?: boolean
  /** Only Caprock was to be put there (ADR-133): nothing is set up or brought there by itself, each step waits for a click. */
  by_hand?: boolean
}

/** `timeout` is never the list's own state: it is what a read through the
 *  channel says when the channel is up but the computer did not answer in
 *  time (online, slow), handed to machineLook to word it. */
export type MachineStatus = 'idle' | 'connecting' | 'online' | 'offline' | 'refused' | 'closed' | 'pending' | 'revoked' | 'timeout'

export { machineBase, machinePageURL } from './machinepage'

/**
 * How long a read of another computer may take before it is given up, in ms.
 * The daemon gives up on one first (30 s for a read through `/v1/m/{id}/…`,
 * 8 s a computer for `/v1/machines/sessions`) and says so; this is the floor
 * under that, for a request the browser itself never finishes. A read that
 * never ended held its hook for good — `useApi` asks nothing again while one
 * is in flight — and the computer's page sat on its skeleton (Win PC1,
 * 2026-11-26).
 */
export const MACHINE_READ_MS = 35_000

/** Says a read gave up waiting, in the proxy's words: `status: 'timeout'`. */
export function readTimeout(ms: number): ApiError {
  return new ApiError(504, `No answer in ${Math.round(ms / 1000)} s`, { status: 'timeout', error: `did not answer in ${Math.round(ms / 1000)} s` })
}

/**
 * fetch, given up after `ms`: a read that never answers ends as
 * readTimeout instead of hanging whatever waits on it.
 */
export async function fetchWithin(url: string, init: RequestInit, ms: number): Promise<Response> {
  const ctl = new AbortController()
  let timedOut = false
  const t = setTimeout(() => { timedOut = true; ctl.abort() }, ms)
  try {
    return await fetch(url, { ...init, signal: ctl.signal })
  } catch (e) {
    throw timedOut ? readTimeout(ms) : e
  } finally {
    clearTimeout(t)
  }
}

async function call<T>(path: string, init?: RequestInit, ms = 0): Promise<T> {
  // The daemon refuses a state-changing request without a JSON content type,
  // a DELETE with no body included.
  const write = !!init?.method && init.method !== 'GET'
  const req = { ...init, headers: { Accept: 'application/json', ...(write ? { 'Content-Type': 'application/json' } : {}) } }
  const res = ms > 0 ? await fetchWithin(path, req, ms) : await fetch(path, req)
  if (!res.ok) {
    let body: unknown
    try { body = await res.json() } catch { /* not JSON */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
  }
  return (await res.json()) as T
}

/** Said on window when this page added, renamed or forgot a computer, so every list re-reads at once. */
export const MACHINES_EVENT = 'caprock:machines'

function changed<T>(p: Promise<T>): Promise<T> {
  return p.then((v) => { window.dispatchEvent(new Event(MACHINES_EVENT)); return v })
}

/** One direction between two of the user's computers, as POST /v1/machines/mine answers it. */
export interface MineLink {
  from: string
  to: string
  from_name: string
  to_name: string
  state: 'linked' | 'already' | 'failed'
  error?: string
}

export const machinesApi = {
  /** `check` asks each computer first (up to 12 s), and every list on the page re-reads what it said. */
  list: (check = false) => {
    const p = call<{ machines: Machine[] }>(`/v1/machines${check ? '?check=1' : ''}`, undefined, MACHINE_READ_MS).then((r) => r.machines ?? [])
    return check ? changed(p) : p
  },
  /** Pairs with the computer a pasted link names (60 s at most). */
  add: (link: string) => changed(call<Machine>('/v1/machines', { method: 'POST', body: JSON.stringify({ link }) })),
  rename: (id: string, name: string) => changed(call<Machine>(`/v1/machines/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ name }) })),
  /** The setup steps that need its own screen, marked done there by hand, kept here (issue #1088). */
  setSetupDone: (id: string, done: string[]) => changed(call<Machine>(`/v1/machines/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ setup_done: done }) })),
  /** Whether 2nd Brain's memories go to that computer (ADR-118): off until the user ticks it. */
  setBrainShare: (id: string, on: boolean) => changed(call<Machine>(`/v1/machines/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ brain_share: on }) })),
  /** Lists it under Settings → Devices → Servers (true) or Computers. */
  setServer: (id: string, server: boolean) => changed(call<Machine>(`/v1/machines/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ server }) })),
  /** These linked computers are the user's own: each is made to reach every other, this one included (ADR-067). */
  linkMine: (ids: string[]) => changed(call<{ links: MineLink[] }>('/v1/machines/mine', { method: 'POST', body: JSON.stringify({ machines: ids }) }).then((r) => r.links ?? [])),
  /** Removes one of the user's own from every other one, both ways; `missed` did not answer. */
  removeMine: (id: string) => changed(call<{ removed: boolean; missed: string[] }>(`/v1/machines/mine/${encodeURIComponent(id)}`, { method: 'DELETE' })),
  /** Deletes it and its token here, after asking it to drop this machine. */
  forget: (id: string) => changed(call<{ forgotten: boolean; released: boolean }>(`/v1/machines/${encodeURIComponent(id)}`, { method: 'DELETE' })),
  /** Every computer's running sessions, kept by the daemon a few seconds, so every window shares one read per computer. */
  allSessions: () => call<{ machines: MachineSessionsEntry[] }>('/v1/machines/sessions', undefined, MACHINE_READ_MS).then((r) => r.machines ?? []),
  /** That computer's sessions: the running ones, or every recent one. */
  sessions: (id: string, activeOnly = true) =>
    call<SessionSummary[]>(`${machineBase(id)}/v1/sessions?${activeOnly ? 'active=true&' : ''}chats=exclude&limit=50`, undefined, MACHINE_READ_MS),
}

/**
 * A join key (ADR-108) as `GET /v1/machines/join-key` says it stands. Never
 * the key itself: that is in `NewJoinKey`, the one answer that made it.
 */
export interface JoinKeyState {
  state: 'none' | 'waiting' | 'joining' | 'joined' | 'expired' | 'failed'
  /** Unix ms, this machine's clock. */
  expires_at?: number
  relay?: string
  /** This machine's wait at its relay: connecting, online, offline. */
  relay_status?: string
  /** The name the new computer gave, once it proved the key. */
  joiner?: string
  /** The computer that joined, as `GET /v1/machines` lists it. */
  machine?: Machine
  error?: string
  /** The key was made by New server (60 minutes, ADR-109), not Add with a key. */
  server?: boolean
  /** The key carries a plan: this computer sets the new one up once it joins. */
  setup?: boolean
}

export interface NewJoinKey extends JoinKeyState {
  key: string
}

/** A tool a key installs there, for that user only (no administrator prompt on Windows). */
export type JoinTool = 'git' | 'node' | 'gh' | 'python'

/** The tools a key may install, in the order they run, with their names. */
export const JOIN_TOOLS: readonly { id: JoinTool; label: string }[] = [
  { id: 'git', label: 'Git' },
  { id: 'node', label: 'Node.js' },
  { id: 'gh', label: 'GitHub CLI' },
  { id: 'python', label: 'Python' },
]

/**
 * What the user ticked when making a key (ADR-108 amended 2026-12-10): this
 * computer carries it out on the new one once it joins.
 */
export interface JoinPlan {
  tools?: JoinTool[]
  /** Bring this computer's Git name and email and GitHub/GitLab sign-ins, and make an SSH key there. */
  sign_ins?: boolean
  /** The user's own "I accept" of Claude Code's bypass warning there. Never a default. */
  accept_bypass?: boolean
  repos?: string[]
  /** Bring this terminal there (ADR-129): zsh, Oh My Zsh and its plugins, Nerd Fonts, iTerm2 and its settings. */
  terminal?: boolean
  /** Dotfile lines that look like secrets, brought anyway by their IDs; every other stays here. */
  include_lines?: string[]
  /** The cloud CLIs whose profile files go there: aws, hcloud, wrangler. */
  cloud?: string[]
}

/** One step of a key's plan, as it stands. */
export interface JoinStep {
  id: string
  /** `copy` (ADR-129): `copy:terminal`, or one cloud CLI's profiles (`copy:aws`, `copy:hcloud`, `copy:wrangler`). */
  kind: 'tool' | 'sign_in' | 'bypass' | 'repo' | 'copy'
  label: string
  state: 'pending' | 'running' | 'ok' | 'failed' | 'skipped'
  detail?: string
  /** A pending step's wait: `git`, `gh`, `glab`, `homebrew`, `command_line_tools`. Runs by itself once it is there. */
  waits?: string
}

/** `GET /v1/machines/<id>/join-setup`: the setup this computer drives there. */
export interface JoinProgress {
  steps: JoinStep[]
  done: boolean
  failed?: number
  /** Every step left waits for the person's own steps there (`needs`); it goes on by itself. */
  waiting?: boolean
  /** The person's own steps there, in order: `command_line_tools`, `homebrew`. */
  needs?: string[]
  started_at?: number
  updated_at?: number
}

/** The repositories typed one per line (or separated by spaces or commas), blanks dropped. */
export function repoLines(text: string): string[] {
  return text.split(/[\s,]+/).map((s) => s.trim()).filter(Boolean)
}

/**
 * `POST /v1/machines/server-script`'s answer (ADR-109): the setup script for a
 * new server, a server key (60 minutes) inside it. The script is the only
 * place the key is; it lives in the screen's state alone.
 */
export interface ServerScript extends JoinKeyState {
  script: string
  /** The Caprock release the script installs. */
  version: string
  /** The script checks the archive's minisign signature, not its SHA-256 alone. */
  signed: boolean
}

/**
 * `POST /v1/machines/server-ssh`'s answer (I already have a server): a server
 * key, and the ssh command for this computer's terminal, which reads the
 * script from a 0600 file the daemon keeps until the key is spent.
 */
export interface ServerSSH extends JoinKeyState {
  command: string
  /** This computer's OS, whose shell the command is spelled for. */
  os: string
  version: string
  signed: boolean
  /** Only install Caprock, change nothing else (ADR-133). */
  light?: boolean
  /** The folder the terminal tab opens in. */
  home?: string
}

export const serverApi = {
  /** I already have a server: the user's own ssh command, typed and not run. */
  ssh: (target: { address: string; user: string; port?: number; light?: boolean; trust_others?: boolean }) =>
    call<ServerSSH>('/v1/machines/server-ssh', { method: 'POST', body: JSON.stringify(target) }),
  /** Makes a server key here (withdrawing any open key) and the script with it. */
  make: (sshKey: boolean) =>
    call<ServerScript>('/v1/machines/server-script', { method: 'POST', body: JSON.stringify({ ssh_key: sshKey }) }),
}

/**
 * A ready server Caprock sells (ADR-114), with its Stripe prices in US
 * dollars: `price_usd` a month, `year_usd` a year. The daemon names them
 * (`serverorder.Sizes`, the one place the app states them, sourced from
 * Stripe: monthly 2026-11-28, yearly 2026-11-29); nothing here writes a price.
 */
export interface ServerSize {
  id: string
  memory: string
  price_usd: number
  /** Absent from a daemon before yearly: then only monthly is offered. */
  year_usd?: number
}

/** How often a ready server is paid. */
export type ServerPeriod = 'month' | 'year'

/** "$32.50": dollars with cents, or none when whole. */
function usd(n: number): string {
  return Number.isInteger(n) ? `$${n}` : `$${n.toFixed(2)}`
}

/**
 * What a size costs paid `period`, in the screen's words: the price as the
 * card's headline ("$390 / year"), the line under it for a year ("$32.50 a
 * month · 2 months free", both worked out from the two Stripe prices), and
 * what Continue charges ("$390 a year").
 */
export function serverPrice(s: ServerSize, period: ServerPeriod): { price: string; under?: string; charge: string } {
  if (period === 'year' && s.year_usd) {
    const monthly = Math.round((s.year_usd / 12) * 100) / 100
    const free = Math.round((12 * s.price_usd - s.year_usd) / s.price_usd)
    return {
      price: `${usd(s.year_usd)} / year`,
      under: `${usd(monthly)} a month${free > 0 ? ` · ${free} month${free === 1 ? '' : 's'} free` : ''}`,
      charge: `${usd(s.year_usd)} a year`,
    }
  }
  return { price: `${usd(s.price_usd)} / month`, charge: `${usd(s.price_usd)} a month` }
}

/** Months a year saves against twelve monthly payments, across the sizes (the switch's tag), or 0. */
export function monthsFree(sizes: readonly ServerSize[]): number {
  const free = sizes.map((s) => (s.year_usd ? Math.round((12 * s.price_usd - s.year_usd) / s.price_usd) : 0))
  const first = free[0] ?? 0
  return free.every((n) => n === first) ? Math.max(0, first) : 0
}

/**
 * One ready server ordered here, as `GET /v1/machines/server-orders` says it
 * stands: caprock.dev's status, or `joined` once it joined, `key_lost` once
 * its key stopped waiting before it could.
 */
export interface ServerOrder {
  id: string
  size: string
  /** How often it is paid; a daemon before yearly sends none (monthly). */
  period?: ServerPeriod
  status: 'waiting_payment' | 'creating' | 'booting' | 'running' | 'failed' | 'stopped' | 'unknown' | 'joined' | 'expired' | 'key_lost'
  reason?: string
  /** Unix seconds: the subscription is cancelled and the server stops then. */
  stops_at?: number
  /** The computer that joined, as `GET /v1/machines` lists it. */
  machine?: string
  created_at: number
  expires_at: number
  /** The Stripe payment link, while the order waits for its payment. */
  pay_url?: string
  /** caprock.dev could not be read just now. */
  read_error?: string
}

export interface ServerOrderList {
  sizes: ServerSize[]
  orders: ServerOrder[]
}

/** `POST /v1/machines/server-order`'s answer. Never the key or the script. */
export interface ServerOrderMade {
  id: string
  size: string
  period?: ServerPeriod
  pay_url: string
  expires_at: number
}

/**
 * `GET /v1/machines/server-advice`: which ready server fits this computer's
 * load over the last week, measured here (ADR-114, amended 2026-11-29), and
 * whether the overload banner may show now.
 */
export interface ServerAdvice {
  stats: {
    days: number
    minutes: number
    peak_agents: number
    typical_agents: number
    peak_agent_bytes: number
    total?: number
    short_times: number
    short_minutes: number
  }
  /** A size's id; absent with too little history (`no_advice` says why). */
  recommend?: string
  reason?: string
  no_advice?: string
  /** The banner may show: this computer ran short of memory repeatedly today, nothing is linked, ready servers are on sale. */
  suggest: boolean
  suggest_reason?: string
}

export const orderApi = {
  list: () => call<ServerOrderList>('/v1/machines/server-orders'),
  /** The recommendation and the banner's yes, from this computer's own load history. */
  advice: () => call<ServerAdvice>('/v1/machines/server-advice'),
  /** Makes the order and its key here, registers it with caprock.dev and answers its Stripe payment link. */
  order: (size: string, period: ServerPeriod = 'month') =>
    call<ServerOrderMade>('/v1/machines/server-order', { method: 'POST', body: JSON.stringify({ size, period }) }),
  /** Withdraws an unpaid order, or takes a finished one off the list. */
  drop: (id: string) => call<{ dropped: boolean }>(`/v1/machines/server-orders/${encodeURIComponent(id)}`, { method: 'DELETE', body: '{}' }),
}

/** Said on window when an order was made or dropped here, so the Computers list re-reads at once. */
export const ORDERS_EVENT = 'caprock:server-orders'

/** The statuses of an order still on its way to joining: the list is read every few seconds while one is. */
export function preparing(o: Pick<ServerOrder, 'status'>): boolean {
  return o.status === 'waiting_payment' || o.status === 'creating' || o.status === 'booting' || o.status === 'running' || o.status === 'unknown'
}

/** What a ready server's row says while it is on its way, or after it went wrong. */
export function orderLine(o: ServerOrder): string {
  switch (o.status) {
    case 'waiting_payment':
    case 'unknown':
      return 'Waiting for your payment: finish it on the Stripe page that opened.'
    case 'creating': return 'Paid. Your server is being created…'
    case 'booting': return 'Your server is starting…'
    case 'running': return 'Your server is up and installing Caprock. It joins here by itself in a few minutes.'
    case 'failed': return `The server could not be prepared${o.reason ? `: ${o.reason}` : ''}. We were told and will write to you.`
    case 'stopped': return 'This server was stopped: its subscription ended.'
    case 'key_lost': return 'This computer no longer holds the key the server joins with, so it cannot join here. Write to hi@caprock.dev and we will sort it out.'
    case 'expired': return 'This order was never paid, and its key has expired.'
    case 'joined': return 'Joined.'
  }
}

/** "December 3, 2026", local time, for a unix-seconds date. */
export function stopsOn(unixSeconds: number): string {
  return dateWords(new Date(unixSeconds * 1000), 'en-US', { year: 'numeric', month: 'long', day: 'numeric' })
}

/** The systems the setup script supports, as the screen says it (internal/serverscript). */
export const SERVER_SYSTEMS = 'For the Debian family (Debian, Ubuntu, Kali and the systems built on them) or the Red Hat family (Fedora, Rocky Linux, AlmaLinux, CentOS Stream, RHEL)'

/**
 * "Need a Mac server? Ask for it": a new GitHub issue, filled in. The user
 * reads it and submits it themselves; nothing about them or this computer is
 * in it.
 */
export const MAC_SERVER_ISSUE = 'https://github.com/dspv/caprock/issues/new?' + new URLSearchParams({
  title: 'New server: set up a Mac server',
  body: "I'd like New server to set up a Mac (for example a rented Mac mini) the way it sets up a Linux server.\n\nWhere I would rent it:\n\nWhat I would run on it:\n",
}).toString()

/** Where each provider's create form takes the script, and its own price page (ADR-109: no price here). */
export const SERVER_PROVIDERS: readonly { name: string; field: string; prices: string }[] = [
  { name: 'Hetzner Cloud', field: 'Cloud config', prices: 'https://www.hetzner.com/cloud' },
  { name: 'DigitalOcean', field: 'User data', prices: 'https://www.digitalocean.com/pricing/droplets' },
]

/** `POST /v1/join`'s answer, on the new computer. */
export interface JoinResult {
  controller: string
  controller_name: string
  status: string
  name: string
  turned_on_remote: boolean
  relay: string
  /** What the other computer sets up here now, for a key made with a plan. */
  steps?: JoinStep[]
}

export const joinApi = {
  /** Makes a key here (withdrawing any open one); the answer is the only place it is ever shown. */
  make: (plan?: JoinPlan) => call<NewJoinKey>('/v1/machines/join-key', { method: 'POST', body: JSON.stringify(plan ?? {}) }),
  state: () => call<JoinKeyState>('/v1/machines/join-key'),
  withdraw: () => call<{ withdrawn: boolean }>('/v1/machines/join-key', { method: 'DELETE', body: '{}' }),
  /** Uses a key made on another computer, here (two minutes at most). */
  join: (key: string) => call<JoinResult>('/v1/join', { method: 'POST', body: JSON.stringify({ key }) }),
  /** The setup this computer drives on computer `id` after it joined with a planned key; null when none. */
  setup: (id: string) => call<JoinProgress>(`/v1/machines/${encodeURIComponent(id)}/join-setup`).then(
    (p) => (Array.isArray(p?.steps) && p.steps.length > 0 ? p : null),
    (e: unknown) => {
      if (e instanceof ApiError && e.status === 404) return null // a Caprock from before it
      throw e
    }),
}

/**
 * A join code (ADR-108 amended 2026-12-15 and 2026-12-16) as this computer
 * shows it, `GET /v1/machines/join-code`: the code itself while it waits
 * (this screen shows it), then how the link it ended in stands — this
 * computer joining the other (`joining`, `joined`), or the other handed this
 * one's key (`hosted`: `GET /v1/machines/join-key` follows it).
 */
export interface JoinCodeState {
  state: 'none' | 'waiting' | 'joining' | 'joined' | 'hosted' | 'expired' | 'failed'
  /** Shown to join another computer (the welcome's answer). */
  join?: boolean
  /** Why the last try stopped without linking, in one sentence; the code still waits. */
  notice?: string
  /** Nine symbols in three groups, K7Q-4MZ-8PX; only while waiting. */
  code?: string
  /** Unix ms, this machine's clock. */
  expires_at?: number
  relay?: string
  relay_status?: string
  /** Exchanges that ended without the right code; the third burns it. */
  wrong?: number
  /** The computer that typed it, once the code matched. */
  from?: string
  joined?: { controller_name?: string; status?: string; steps?: JoinStep[] }
  error?: string
}

/**
 * `POST /v1/machines/add-by-code`'s answer: the other computer's name and
 * which way they linked — `host`, it holds this computer's key (follow
 * `GET /v1/machines/join-key`), or `join`, this computer joins it (follow
 * `GET /v1/machines/join-code`). Absent from a daemon before 2026-12-16: host.
 */
export interface AddByCodeResult extends JoinKeyState {
  name: string
  direction?: 'host' | 'join'
}

/** `GET /v1/join/progress` on the new computer: what the other one sets up here. */
export interface JoinHereProgress {
  steps: JoinStep[]
  done?: boolean
  from?: string
}

/** How many wrong exchanges burn a code (peers.CodeTries). */
export const CODE_TRIES = 3

export const codeApi = {
  /** Shows a new code here, withdrawing any shown one: `join` from the welcome's answer, `plan` what this computer's key carries if it hosts. */
  show: (join = false, plan?: JoinPlan) => call<JoinCodeState>('/v1/machines/join-code', { method: 'POST', body: JSON.stringify({ ...(plan ?? {}), ...(join ? { join: true } : {}) }) }),
  /** Changes what this computer's key carries if it hosts; the code stays. */
  setPlan: (plan: JoinPlan) => call<JoinCodeState>('/v1/machines/join-code', { method: 'PUT', body: JSON.stringify(plan) }),
  state: () => call<JoinCodeState>('/v1/machines/join-code'),
  withdraw: () => call<{ withdrawn: boolean }>('/v1/machines/join-code', { method: 'DELETE', body: '{}' }),
  /** Types a code another computer shows: the two choose which hosts, and the host's key carries its plan. */
  add: (code: string, plan?: JoinPlan) => call<AddByCodeResult>('/v1/machines/add-by-code', { method: 'POST', body: JSON.stringify({ ...(plan ?? {}), code }) }),
  /** What the computer this one joined sets up here; `{steps: []}` before any. */
  progress: () => call<JoinHereProgress>('/v1/join/progress'),
}

/** The code as the screen shows it: three groups, a middle dot between. */
export function codeGroups(code: string): string[] {
  const s = code.replace(/[^0-9A-Za-z]/g, '').toUpperCase()
  return [s.slice(0, 3), s.slice(3, 6), s.slice(6, 9)].filter(Boolean)
}

/** A typed code, tidied as it is typed: upper case, groups of three. */
export function tidyCode(typed: string): string {
  const s = typed.replace(/[^0-9A-Za-z]/g, '').toUpperCase().slice(0, 9)
  return s.replace(/(.{3})(?=.)/g, '$1-')
}

/** What a failed Add by code means, for a person. */
export function codeError(e: unknown): string {
  if (!(e instanceof ApiError)) return e instanceof Error ? e.message : String(e)
  const msg = (e.body as { error?: string } | undefined)?.error ?? e.message
  const said = `${msg.charAt(0).toUpperCase()}${msg.slice(1)}${/[.!?]$/.test(msg) ? '' : '.'}`
  switch (e.status) {
    case 400: return msg.startsWith('send ') ? 'Type the code the other computer shows: nine letters and digits.' : said
    case 403: return 'That code did not match. Check it on the other computer and type it again.'
    case 404:
      // A daemon from before codes answers the route itself with 404 and no
      // word of codes: the fallback is a key.
      return /code/i.test(msg) ? 'No computer is showing that code now. Check it on the other computer — or, if Caprock there is older, use a key (Advanced).' : 'This Caprock cannot connect by code yet: use a key (Advanced).'
    case 405: return 'This Caprock cannot connect by code yet: use a key (Advanced).'
    // Two computers that cannot be linked this way (ADR-108 amended
    // 2026-12-16), or one with no relay key yet: the daemon's one sentence.
    case 409: return said
    case 410: return said
    case 504: return 'It took too long. Check that both computers are online, then try again.'
  }
  return msg
}

/**
 * The one PowerShell line for a Windows PC without Caprock: the site's
 * installer (the app, for this user, opened), then `caprock join` by the path
 * it puts the daemon at, so no PATH change or second window is needed.
 */
export function windowsJoinLine(key: string): string {
  return `irm https://caprock.dev/win.ps1 | iex; & "$env:LOCALAPPDATA\\Caprock\\caprock.exe" join ${key}`
}

/** `caprock join <key>`, as the new computer's terminal takes it. */
export function joinCommand(key: string): string {
  return `caprock join ${key}`
}

/** The install commands the site's button and docs/install-agent.md give, per system. */
export const INSTALL_COMMANDS: readonly { os: string; command: string }[] = [
  { os: 'macOS', command: 'curl -fsSL https://caprock.dev/mac.sh | sh' },
  { os: 'Windows', command: 'irm https://caprock.dev/win.ps1 | iex' },
  { os: 'Linux', command: 'curl -fsSL https://caprock.dev/linux.sh | sh' },
]

/** What a failed join means, for a person on the new computer. */
export function joinError(e: unknown): string {
  if (!(e instanceof ApiError)) return e instanceof Error ? e.message : String(e)
  const msg = (e.body as { error?: string } | undefined)?.error ?? e.message
  switch (e.status) {
    case 400: return `That is not a join key. Copy it again from the computer you work on: Settings → Devices → Computers → Connect a computer → Advanced → Add with a key.`
    case 404: return 'The computer that made this key is not waiting for it: the key expired (15 minutes), was used or cancelled, or that computer is off. Make a new key there.'
    case 403: return `That computer did not accept the key: ${msg}`
    case 504: return 'It took too long. Check that both computers are online, then try again with a new key.'
  }
  return msg
}

/**
 * The computers this machine reaches, re-read every `intervalMs`, and again
 * (debounced) when the daemon says one of them changed — a `machines` frame
 * on `/v1/live`, sent when a computer's channel comes up or goes down — so
 * the channel's state, which every view reads (lib/machinespec.ts
 * machineState), is never half a minute behind.
 */
export function useMachines(intervalMs = 30_000): Loaded<Machine[]> {
  const got = useApi(() => machinesApi.list(), [], { live: false, intervalMs, share: 'machines' })
  const { refresh } = got
  useEffect(() => {
    let t: number | undefined
    const soon = () => { window.clearTimeout(t); t = window.setTimeout(refresh, 300) }
    const off = live.onFrame((f) => { if (f.type === 'machines') soon() })
    window.addEventListener(MACHINES_EVENT, refresh)
    return () => { off(); window.clearTimeout(t); window.removeEventListener(MACHINES_EVENT, refresh) }
  }, [refresh])
  return got
}

/** How a computer's state reads: a word, a tone and, when there is one, what to do. */
export interface MachineLook {
  label: string
  tone: 'ok' | 'muted' | 'warn' | 'bad'
  detail?: string
  /** Its sessions can be asked for now. */
  reachable: boolean
}

export function machineLook(m: Pick<Machine, 'name' | 'status' | 'error' | 'kind' | 'role'>): MachineLook {
  switch (m.status) {
    case 'online':
      return m.kind !== 'machine' && m.role
        ? { label: 'online', tone: 'warn', reachable: true, detail: `${m.name} runs a Caprock from before computers could control each other, so this one has a phone's limits there. Update Caprock on ${m.name} for full control.` }
        : { label: 'online', tone: 'ok', reachable: true }
    case 'idle':
    case 'closed':
      return { label: 'linked', tone: 'muted', reachable: true, detail: 'Connects when you open it.' }
    case 'connecting':
      return { label: 'connecting', tone: 'muted', reachable: true }
    case 'pending':
      return { label: 'waiting for Allow', tone: 'warn', reachable: false, detail: `Allow this computer on ${m.name}: the card on its screen, or \`caprock machines allow <name>\` there.` }
    case 'revoked':
      return { label: 'removed there', tone: 'bad', reachable: false, detail: `${m.name} removed this computer. Show a new link there and add it again, or forget it here.` }
    case 'refused':
      return { label: 'refused', tone: 'bad', reachable: false, detail: `${m.name} answered with another key: it was reset, or the link is for another computer. Add it again with a new link.` }
    case 'timeout':
      return { label: 'slow to answer', tone: 'warn', reachable: true, detail: `${m.name} is online but did not answer in time. It is asked again by itself.` }
    case 'offline':
      return { label: 'offline', tone: 'bad', reachable: true, detail: m.error ? offlineWhy(m.error) : `${m.name} is not reachable: asleep, off the internet, Caprock not running there, or its access from anywhere is off.` }
  }
  return { label: m.status, tone: 'muted', reachable: true }
}

/**
 * Why a computer is offline, said for a person: the channel's error
 * (internal/remote: "could not reach the relay: …", "the computer is
 * offline …") turned into what to check. The raw error stays in a tooltip.
 */
export function offlineWhy(err: string): string {
  if (/could not reach the relay/i.test(err)) return 'The relay could not be reached: this computer is off the internet, or the relay is down.'
  if (/computer is offline|not at the relay/i.test(err)) return 'It is not at its relay: asleep, off the internet, Caprock not running there, or its access from anywhere is off.'
  if (/closed/i.test(err)) return 'The connection was closed. It reconnects when you open it.'
  return `Not reachable (${err}): asleep, off the internet, Caprock not running there, or its access from anywhere is off.`
}
/** A computer's sessions as the sidebar and its screen read them. */
export interface MachineSessions {
  sessions: SessionSummary[]
  /** When they were last read, unix ms; 0 not yet. */
  at: number
  /** The proxy's answer when the read failed: offline, revoked, refused. */
  error?: string
  status?: string
  /** When a read last succeeded, unix ms; 0 never. */
  lastOk?: number
}

/** One computer in `GET /v1/machines/sessions` (ADR-067, Phase 2). */
export interface MachineSessionsEntry {
  id: string
  name: string
  /** online, or why its sessions are not listed: offline, timeout (online but slow), pending, revoked, refused, error. */
  status: string
  error?: string
  /** Absent when the last read failed: a list from before is not what runs there now. */
  sessions?: SessionSummary[]
  at?: number
  last_ok?: number
}

/**
 * The one list across computers: `GET /v1/machines/sessions`, every
 * `intervalMs` while the window is in view, and again (debounced) when the
 * daemon says something changed on one of them — a `machines` frame on
 * `/v1/live`, sent when a prompt begins or ends there, a notification comes,
 * or a computer comes up or goes down. Every hook on the page shares one
 * request (`share`), and the daemon shares one read per computer between
 * windows, so N windows and M computers are still M reads at most every 10 s.
 */
export function useAllMachineSessions(enabled: boolean, intervalMs = 15_000): Loaded<MachineSessionsEntry[]> {
  const got = useApi(() => (enabled ? machinesApi.allSessions() : Promise.resolve([])), [enabled], { live: false, intervalMs, share: enabled ? 'machine-sessions' : false, keepUnchanged: true })
  const { refresh } = got
  useEffect(() => {
    if (!enabled) return
    let t: number | undefined
    const soon = () => { window.clearTimeout(t); t = window.setTimeout(refresh, 300) }
    const off = live.onFrame((f) => { if (f.type === 'machines') soon() })
    window.addEventListener(MACHINES_EVENT, soon)
    return () => { off(); window.clearTimeout(t); window.removeEventListener(MACHINES_EVENT, soon) }
  }, [enabled, refresh])
  return got
}

/**
 * The running sessions of each computer, by id, as the sidebar reads them.
 * A computer that answered with its state (offline, revoked) lists none.
 */
export function useMachineSessions(machines: readonly Machine[] | undefined, intervalMs = 15_000): ReadonlyMap<string, MachineSessions> {
  const got = useAllMachineSessions(!!machines && machines.length > 0, intervalMs)
  return useMemo(() => {
    const out = new Map<string, MachineSessions>()
    for (const e of got.data ?? []) {
      out.set(e.id, {
        sessions: e.sessions ?? [],
        at: e.at ?? 0,
        lastOk: e.last_ok ?? 0,
        status: e.status,
        error: e.sessions ? undefined : e.error,
      })
    }
    return out
  }, [got.data])
}

/** A session on another computer, with which computer: what the merged lists draw. */
export interface RemoteSession {
  machine: { id: string; name: string }
  session: SessionSummary
}

/** Every running session on the other computers, needing you first and oldest first among those, then newest. */
export function remoteRunning(entries: readonly MachineSessionsEntry[] | undefined): RemoteSession[] {
  const out: RemoteSession[] = []
  for (const e of entries ?? []) {
    for (const s of e.sessions ?? []) {
      if (s.status !== 'ended') out.push({ machine: { id: e.id, name: e.name }, session: s })
    }
  }
  const waits = (r: RemoteSession) => needsYou(r.session)
  return out.sort((a, b) => {
    if (waits(a) !== waits(b)) return waits(a) ? -1 : 1
    const at = a.session.last_event_at ?? 0
    const bt = b.session.last_event_at ?? 0
    return waits(a) ? at - bt : bt - at
  })
}

/** The route of a session on another computer. */
export function machineSessionRoute(machine: string, session: string): string {
  return `#/m/${machine}/session/${encodeURIComponent(session)}`
}
