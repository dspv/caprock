/**
 * A session continued on another of the owner's computers (ADR-137;
 * docs/machines.md § Continue a session on another computer): what the menus
 * offer, the sheet's target, and the two requests to this computer's daemon,
 * which runs the move whichever way it goes.
 *
 * Only on the computer the user sits at: a phone and another computer's page
 * have no way to ask (the daemon refuses them too).
 */
import { useSyncExternalStore } from 'react'
import { ApiError, type SessionSummary } from './api'
import { canShareLive } from './liveshare'
import { machineLook, type Machine } from './machines'

/** The session whose sheet is open; `from` is the computer it is on, '' for this one. */
export interface MoveTarget { session: string; from: string; title: string }

/** `POST /v1/moves/check` (internal/api/movesessionrun.go MoveCheck). */
export interface MoveCheck {
  from: string
  to: string
  branch?: string
  unpushed: number
  changed: number
  new: number
  nested?: number
  hidden?: number
  live: boolean
  owned: boolean
  shells?: number
  monitors?: number
  repo?: string
  clone_url?: string
  asks?: boolean
  signed_out?: boolean
  refusal?: string
  state?: '' | 'wait' | 'missing' | 'update' | 'offline' | 'timeout' | 'unknown' | 'error'
}

/** The move's last line when it came off (MoveResult). */
export interface MoveResult {
  session_id: string
  cwd: string
  branch: string
  renamed?: '' | 'in use' | 'ahead' | 'detached'
  asks?: boolean
  /** The computer it runs on now, '' for this one. */
  machine: string
  name: string
  stopped: boolean
  left_running?: boolean
  used_meanwhile?: boolean
}

export type MoveStep = 'reading' | 'cloning' | 'packing' | 'sending' | 'starting'
export interface MoveProgress { step: MoveStep; sent?: number; total?: number }

let target: MoveTarget | null = null
const subs = new Set<() => void>()
function set(t: MoveTarget | null) { target = t; for (const fn of subs) fn() }

export function openMove(t: MoveTarget) { set(t) }
export function closeMove() { set(null) }
export function useMoveTarget(): MoveTarget | null {
  return useSyncExternalStore((fn) => { subs.add(fn); return () => { subs.delete(fn) } }, () => target)
}

/** Can this session go anywhere at all: a Claude Code session, asked from its owner's own screen. */
export function movable(s: Pick<SessionSummary, 'agent' | 'kind' | 'cwd'> | undefined): boolean {
  return !!s && canShareLive() && s.kind !== 'shell' && (s.agent ?? 'claude') === 'claude' && !!s.cwd
}

/** The linked computers a session can go to or come from: allowed to start sessions there, and not known to be out of reach. */
export function moveMachines(list: readonly Machine[] | undefined): Machine[] {
  return (list ?? []).filter((m) => m.kind === 'machine' && m.role !== 'viewer' && machineLook(m).reachable)
}

/** The menu item: the one computer by name, or the choice; '' when there is nowhere to go. */
export function moveLabel(machines: readonly Machine[], from: string): string {
  if (from) return 'Continue on this computer…'
  if (machines.length === 0) return ''
  return machines.length === 1 ? `Continue on ${machines[0]!.name}…` : 'Continue on another computer…'
}

const n = (k: number, one: string, many = `${one}s`) => `${k} ${k === 1 ? one : many}`

/** What goes along, a line each. */
export function goesAlong(c: MoveCheck): string[] {
  const out = ['The conversation, with its full history']
  if (c.branch) out.push(`Branch ${c.branch}${c.unpushed ? `, with ${n(c.unpushed, 'commit')} not pushed anywhere` : ''}`)
  else out.push(`The commit it is on${c.unpushed ? `, with ${n(c.unpushed, 'commit')} not pushed anywhere` : ''}`)
  const edits = [c.changed ? n(c.changed, 'changed file') : '', c.new ? n(c.new, 'new file') : ''].filter(Boolean)
  if (edits.length) out.push(`What is not committed yet: ${edits.join(' and ')}`)
  return out
}

/** What does not go, and what happens to the session where it is now. */
export function staysBehind(c: MoveCheck): string[] {
  const out = ['Files git ignores: .env, installed packages, build output']
  if (c.nested) out.push(`${n(c.nested, 'repository', 'repositories')} inside this one`)
  if (c.hidden) out.push(`${n(c.hidden, 'changed file')} git was told to ignore changes in`)
  if (c.live && c.owned) out.push(`The original, with its files and conversation. It ends once the session runs on ${c.to}`)
  else if (c.live) out.push(`The original, still open: Caprock did not start it, so close it yourself`)
  return out
}

/** What to know before pressing Move. */
export function moveWarnings(c: MoveCheck): string[] {
  const out: string[] = []
  const work = [c.shells ? n(c.shells, 'command') : '', c.monitors ? n(c.monitors, 'monitor') : ''].filter(Boolean)
  if (work.length && c.owned) out.push(`Its background work stops: ${work.join(' and ')}.`)
  if (c.signed_out) out.push(`No Claude Code sign-in was found on ${c.to}: it may ask you to sign in there.`)
  if (c.asks) out.push(`It skips permission questions here. ${c.to} has not agreed to that, so it asks there.`)
  return out
}

/** What is worth saying once it moved; nothing when all went as asked. */
export function moveNotes(r: MoveResult, from: string): string[] {
  const out: string[] = []
  if (r.renamed === 'in use') out.push(`Its branch is open in another folder on ${r.name}, so it works on ${r.branch}.`)
  else if (r.renamed === 'ahead') out.push(`The branch on ${r.name} has commits of its own, so it works on ${r.branch}.`)
  else if (r.renamed === 'detached') out.push(`It was on no branch, so it works on ${r.branch}.`)
  if (r.used_meanwhile) out.push(`The session on ${from} was used while it moved, so it was left running: what was said since is only there.`)
  else if (r.left_running) out.push(`The session on ${from} is still open: close it there.`)
  if (r.asks) out.push('It asks before it acts there: skipping permission questions was not agreed to on that computer.')
  return out
}

export function stepText(p: MoveProgress, to: string): string {
  switch (p.step) {
    case 'reading': return 'Looking at both computers…'
    case 'cloning': return `Cloning the repository on ${to}…`
    case 'packing': return 'Packing the changes and the conversation…'
    case 'sending': return p.total ? `Sending: ${Math.floor(((p.sent ?? 0) / p.total) * 100)}%` : 'Sending…'
    case 'starting': return `Starting it on ${to}… If the project has a setup command, that runs first and can take minutes.`
  }
}

/** A move that stopped, with what it was (`state`). */
export class MoveError extends Error {
  constructor(message: string, readonly state: string) { super(message) }
}

async function post(path: string, body: unknown, signal?: AbortSignal): Promise<Response> {
  const res = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal })
  if (!res.ok) {
    let b: unknown
    try { b = await res.json() } catch { /* not JSON */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, b)
  }
  return res
}

export async function checkMove(t: Pick<MoveTarget, 'session' | 'from'>, to: string, signal?: AbortSignal): Promise<MoveCheck> {
  return (await post('/v1/moves/check', { session: t.session, from: t.from, to }, signal)).json() as Promise<MoveCheck>
}

/** Moves it. Aborting cancels until the session is starting there; from then the daemon carries it through. */
export async function runMove(t: Pick<MoveTarget, 'session' | 'from'>, to: string, clone: boolean, onProgress: (p: MoveProgress) => void, signal?: AbortSignal): Promise<MoveResult> {
  const res = await post('/v1/moves', { session: t.session, from: t.from, to, ...(clone ? { clone: true } : {}) }, signal)
  let moved: MoveResult | undefined
  const take = (line: string) => {
    if (!line.trim()) return
    const m = JSON.parse(line) as Partial<MoveProgress> & { moved?: MoveResult; error?: string; state?: string }
    if (typeof m.error === 'string') throw new MoveError(m.error, m.state ?? 'error')
    if (m.moved) moved = m.moved
    else if (m.step) onProgress(m as MoveProgress)
  }
  const reader = res.body?.getReader()
  if (!reader) {
    for (const line of (await res.text()).split('\n')) take(line)
  } else {
    const dec = new TextDecoder()
    let buf = ''
    for (;;) {
      const { done, value } = await reader.read()
      if (value) buf += dec.decode(value, { stream: true })
      for (let nl = buf.indexOf('\n'); nl >= 0; nl = buf.indexOf('\n')) {
        take(buf.slice(0, nl))
        buf = buf.slice(nl + 1)
      }
      if (done) break
    }
    take(buf)
  }
  if (!moved) throw new MoveError('Caprock stopped before it could say whether the session moved. Look on both computers before you go on.', 'unknown')
  return moved
}
