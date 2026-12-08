/**
 * Jarvis's conversation, read (.ai/04-ui.md § Jarvis, ADR-128): `GET
 * /v1/jarvis/thread` when shown — which also brings the day's brief when the
 * person first looks — and again on each `jarvis` live frame (the daemon
 * writes the thread every few seconds, whatever screen is open) and on a
 * reconnect. Nothing is read while the window is hidden; one read on coming
 * back.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type JarvisThreadView } from './api'
import { live } from './live'

export interface JarvisThreadRead {
  data?: JarvisThreadView
  error?: Error
  refresh: () => void
}

export function useJarvisThread(): JarvisThreadRead {
  const [state, setState] = useState<{ data?: JarvisThreadView; error?: Error }>({})
  const inFlight = useRef(false)
  const again = useRef(false)
  const read = useCallback(() => {
    if (typeof document !== 'undefined' && document.hidden) return
    if (inFlight.current) { again.current = true; return }
    inFlight.current = true
    api.jarvisThread().then(
      (data) => setState({ data }),
      (error: Error) => setState((s) => ({ ...s, error })),
    ).finally(() => {
      inFlight.current = false
      if (again.current) { again.current = false; read() }
    })
  }, [])
  useEffect(() => {
    read()
    const off = live.onFrame((f) => { if (f.type === 'jarvis' || f.type === 'reset') read() })
    const onVis = () => { if (!document.hidden) read() }
    document.addEventListener('visibilitychange', onVis)
    return () => { off(); document.removeEventListener('visibilitychange', onVis) }
  }, [read])
  return { ...state, refresh: read }
}
