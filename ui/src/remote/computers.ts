/**
 * The user's other computers on this phone (ADR-067, amended 2026-12-30):
 * linked with each other once, and this phone ticked on one of them, every
 * one is listed here with nothing scanned. The computer the phone reads says
 * which they are and whether each is on (`GET /v1/computers/mine`); one this
 * phone has no pairing with is paired with by itself: that computer asks the
 * other for a link made for this phone, and the phone redeems it there over
 * its own channel, so the token never passes through a third computer.
 *
 * One that is off stays listed, grey, with the reason. A computer the list no
 * longer names, or a tick taken away, removes what came this way and nothing
 * the user paired by hand. One they forgot on this phone stays forgotten
 * until they pair with it again.
 */
import type { MachineChoice } from '@/lib/machineswitch'
import { currentId, declined, machines, parsePairLink, saveMachines } from './boot'
import { forgetSeen } from './lastseen'
import { Channel, channelFetch, type Machine } from './transport'

const KEY = 'caprock.phone.computers'

export interface MyComputer {
  id: string
  name: string
  /** online, offline, or what else the link says (refused, revoked, pending). */
  status: string
  version?: string
}

interface Answer {
  allowed: boolean
  computers: MyComputer[]
  more?: number
}

/** The last answer kept, so an offline computer is listed before the next. */
interface Kept {
  computers: MyComputer[]
  more: number
  /** The computer read lets this phone into them; false on one it was itself let into. */
  allowed?: boolean
}

let version = 0
const listeners = new Set<() => void>()
const failed = new Map<string, string>()

function changed() {
  version++
  for (const f of listeners) f()
}

export function onComputers(f: () => void): () => void {
  listeners.add(f)
  return () => { listeners.delete(f) }
}

export function computersVersion(): number {
  return version
}

function kept(): Kept {
  try {
    const k = JSON.parse(localStorage.getItem(KEY) ?? 'null') as Kept | null
    return k && Array.isArray(k.computers) ? k : { computers: [], more: 0 }
  } catch {
    return { computers: [], more: 0 }
  }
}

/** How many more computers the user has that this phone was not let into. */
export function moreComputers(): number {
  return kept().more
}

/** Why a computer cannot be picked, in a word or two; '' when it can. */
export function whyOff(status: string | undefined, error?: string): string {
  switch (status) {
    case undefined:
    case '':
    case 'online':
      return error ?? ''
    case 'revoked':
    case 'refused':
      return 'removed there'
    case 'pending':
      return 'waits for Allow there'
    default:
      return 'offline'
  }
}

/** Every computer this phone knows: those it is paired with, then the user's others. */
export function computerList(): MachineChoice[] {
  const cur = currentId()
  const last = kept()
  const mine = new Map(last.computers.map((c) => [c.id, c]))
  const ms = machines()
  const out: MachineChoice[] = ms.map((m) => {
    const why = m.id === cur ? '' : whyOff(mine.get(m.id)?.status)
    return { id: m.id, name: m.name, current: m.id === cur, paired: !!m.token, ...(why ? { why } : {}) }
  })
  const skip = declined()
  for (const c of mine.values()) {
    if (ms.some((m) => m.id === c.id) || skip.includes(c.id)) continue
    out.push({ id: c.id, name: c.name, current: false, paired: false, why: whyOff(c.status, failed.get(c.id)) || (last.allowed ? 'being added…' : 'not added yet') })
  }
  return out
}

type Ask = (path: string, init?: RequestInit) => Promise<Response>

/** Pairs this phone with the computer link names, over a channel of its own. */
async function redeem(link: string, id: string, label: string, open: (m: Machine) => Pick<Channel, 'close'> & { ask: Ask }): Promise<Machine> {
  const at = link.indexOf('#')
  const parsed = at < 0 ? null : parsePairLink(link.slice(at))
  if (!parsed || !parsed.code || parsed.machine.id !== id) throw new Error('its link could not be read')
  const ch = open(parsed.machine)
  try {
    const res = await ch.ask('/v1/pair', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: parsed.code, name: label }) })
    const got = (await res.json()) as { token?: string; error?: string }
    if (!res.ok || !got.token) throw new Error(got.error || 'it did not let this phone in')
    return { ...parsed.machine, token: got.token }
  } finally {
    ch.close()
  }
}

function openChannel(m: Machine): Pick<Channel, 'close'> & { ask: Ask } {
  const ch = new Channel(m)
  return { close: () => ch.close(), ask: (path, init) => channelFetch(ch, new URL(path, window.location.origin).href, init) }
}

let running = false

/**
 * Reads the list from the computer this phone is on, and pairs with those it
 * is not paired with yet. Quiet: a failure is the computer's reason in the
 * list, tried again at the next read.
 */
export async function refreshComputers(home: string, ask: Ask, label: string, open: typeof openChannel = openChannel): Promise<void> {
  if (running) return
  running = true
  try {
    const res = await ask('/v1/computers/mine')
    if (!res.ok) return // an older Caprock: nothing to list
    const a = (await res.json()) as Answer
    const computers = (Array.isArray(a.computers) ? a.computers : []).filter((c) => c && c.id && c.id !== home)
    localStorage.setItem(KEY, JSON.stringify({ computers, more: a.more ?? 0, allowed: a.allowed } satisfies Kept))
    // What came through this computer goes when it no longer lets this phone
    // in there.
    const ids = new Set(a.allowed ? computers.map((c) => c.id) : [])
    const gone = machines().filter((m) => m.via === home && !ids.has(m.id))
    if (gone.length) {
      saveMachines(machines().filter((m) => !gone.includes(m) && !gone.some((g) => g.id === m.id)))
      for (const g of gone) forgetSeen(g.id)
    }
    changed()
    if (!a.allowed) return
    for (const c of computers) {
      if (c.status !== 'online' || declined().includes(c.id) || machines().some((m) => m.id === c.id && m.token)) continue
      try {
        const r = await ask(`/v1/computers/mine/${encodeURIComponent(c.id)}/phone`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })
        const got = (await r.json()) as { link?: string; error?: string }
        if (!r.ok || !got.link) throw new Error(got.error || 'it gave no link')
        const m = await redeem(got.link, c.id, label, open)
        saveMachines([...machines().filter((x) => x.id !== c.id), { ...m, name: c.name || m.name, via: home }])
        failed.delete(c.id)
      } catch (e) {
        failed.set(c.id, e instanceof Error && e.message ? e.message : 'could not be added')
      }
      changed()
    }
  } catch { /* the channel dropped, or storage is blocked: read again next time */ } finally {
    running = false
  }
}
