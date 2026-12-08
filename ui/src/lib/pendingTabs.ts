/**
 * Sessions started with `open_tab` (POST /v1/agents, `caprock new --open`)
 * open as a tab here in the background (.ai/03-contracts.md § Open tabs).
 * The daemon keeps each as a pending open until a window claims it, and says
 * so with a `tab_open` frame. This window reads the list when it starts, on
 * each such frame and on every (re)connect, claims each one (POST
 * …/claim: exactly one window gets it) and hands what it claimed to `open`.
 * A window that was closed opens them the next time it starts.
 */
import { useEffect, useRef } from 'react'
import { api, type PendingTab } from './api'
import { live } from './live'

export interface PendingTabSource {
  list: () => Promise<{ pending: PendingTab[] }>
  claim: (sessionId: string) => Promise<{ claimed: boolean }>
}

/**
 * The reader: `read()` lists, claims and opens; a read asked for while one
 * runs runs once more after it, so a frame arriving mid-read is not lost.
 * A session this window already has a tab for is claimed and not opened
 * again: no duplicate.
 */
export function pendingTabReader(src: PendingTabSource, open: (p: PendingTab) => void, hasTab: (sessionId: string) => boolean): { read: () => Promise<void> } {
  let running: Promise<void> | null = null
  let again = false
  const once = async () => {
    let list: PendingTab[] = []
    try {
      const ans = await src.list()
      list = Array.isArray(ans?.pending) ? ans.pending : []
    } catch { return /* an older daemon (404/501), a phone, or the daemon away: nothing to open */ }
    for (const p of list) {
      if (!p || typeof p.session_id !== 'string' || p.session_id === '') continue
      let claimed = false
      try { claimed = (await src.claim(p.session_id)).claimed === true } catch { /* left for the next read */ }
      // Claimed even when a tab is here already: the open is done, by this window.
      if (claimed && !hasTab(p.session_id)) open(p)
    }
  }
  const read = (): Promise<void> => {
    if (running) { again = true; return running }
    running = (async () => {
      do { again = false; await once() } while (again)
    })().finally(() => { running = null })
    return running
  }
  return { read }
}

/**
 * Opens this computer's pending tabs in the background, from the app
 * workspace (screens/AppShell.tsx) only; the phone's page never does.
 */
export function usePendingTabOpens(open: (p: PendingTab) => void, hasTab: (sessionId: string) => boolean, enabled = true): void {
  const openRef = useRef(open)
  openRef.current = open
  const hasRef = useRef(hasTab)
  hasRef.current = hasTab
  useEffect(() => {
    if (!enabled) return
    const r = pendingTabReader(
      { list: api.pendingTabs, claim: api.claimPendingTab },
      (p) => openRef.current(p),
      (id) => hasRef.current(id),
    )
    void r.read()
    return live.onFrame((f) => {
      if (f.type === 'tab_open' || f.type === 'hello' || f.type === 'reset') void r.read()
    })
  }, [enabled])
}
