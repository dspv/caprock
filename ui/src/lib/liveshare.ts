/**
 * *Share live view* (ADR-132): the live links this computer has out, for the
 * menus, the sheet and the pill that says one exists. One list per page,
 * read when the first of them shows and again on a `live_shares` frame.
 *
 * Only on the computer the sessions run on: a phone, another computer's page
 * and the phone's own build have no way to make or see a link (the daemon
 * refuses them too).
 */
import { useSyncExternalStore } from 'react'
import { api, isPairedDevice, type LiveShare } from './api'
import { live } from './live'
import { machinePageId } from './machinepage'

/** The session whose sheet is open. */
export interface ShareTarget { id: string; title: string }

interface State { shares: LiveShare[]; target: ShareTarget | null }

let state: State = { shares: [], target: null }
const subs = new Set<() => void>()
let unfollow: (() => void) | null = null

function set(p: Partial<State>) {
  state = { ...state, ...p }
  for (const fn of subs) fn()
}

export function canShareLive(): boolean {
  return import.meta.env.VITE_CAPROCK_REMOTE !== '1' && !isPairedDevice() && !machinePageId()
}

export function refreshLiveShares(): Promise<void> {
  return api.liveShares().then(
    (l) => { if (l && Array.isArray(l.shares)) set({ shares: l.shares }) },
    () => { /* the daemon is away or older; the next frame asks again */ },
  )
}

function subscribe(fn: () => void) {
  subs.add(fn)
  if (!unfollow && canShareLive()) {
    void refreshLiveShares()
    unfollow = live.onFrame((f) => { if (f.type === 'live_shares' || f.type === 'reset') void refreshLiveShares() })
  }
  return () => { subs.delete(fn) }
}

export function useLiveShares(): LiveShare[] {
  return useSyncExternalStore(subscribe, () => state.shares)
}

export function useShareTarget(): ShareTarget | null {
  return useSyncExternalStore(subscribe, () => state.target)
}

export function openLiveShare(target: ShareTarget) {
  set({ target })
  void refreshLiveShares()
}

export function closeLiveShare() { set({ target: null }) }

/** Puts a share the daemon just answered with in the list, without waiting for its frame. */
export function noteLiveShare(sh: LiveShare) {
  set({ shares: [...state.shares.filter((s) => s.id !== sh.id), sh] })
}

export function dropLiveShare(id: string) {
  set({ shares: state.shares.filter((s) => s.id !== id) })
}

export function watchingCount(shares: readonly LiveShare[]): number {
  return shares.reduce((n, s) => n + s.viewers.filter((v) => v.watching).length, 0)
}

/** The menu's words: what a click does, or that the session is already out. */
export function shareLiveLabel(share?: LiveShare): string {
  if (!share) return 'Share live view…'
  const n = watchingCount([share])
  return n ? `Shared live · ${n} watching` : 'Shared live · nobody watching'
}

/** Tests: back to nothing known. */
export function resetLiveShares() {
  unfollow?.()
  unfollow = null
  state = { shares: [], target: null }
  for (const fn of subs) fn()
}
