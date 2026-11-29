import { useEffect, useRef, useState } from 'react'
import type { Message, UnsubWay } from './mailApi'
import { api } from './mailApi'
import { Icon } from './icons'
import { K } from './keymap'
import { longDate, sender } from './format'
import { openExternal } from '@/lib/nudges'

/** The newest message of a thread that says how to leave its mailing list. */
export function unsubOf(thread: Message[] | null): Message | null {
  if (!thread) return null
  for (let i = thread.length - 1; i >= 0; i--) if (thread[i]!.unsubscribe) return thread[i]!
  return null
}

/** The way a click takes: one-click first, then the mail, then the page. */
export function unsubWay(m: Message): UnsubWay | null {
  const u = m.unsubscribe
  if (!u) return null
  if (u.one_click && u.url) return 'one_click'
  if (u.mailto) return 'mailto'
  return u.url ? 'page' : null
}

const host = (url = '') => { try { return new URL(url).host } catch { return url } }

type Phase =
  | { k: 'idle' }
  | { k: 'confirm' }
  | { k: 'busy' }
  | { k: 'done'; text: string; inbox: number[] }
  | { k: 'error'; text: string }

/**
 * Unsubscribe, under the subject (ADR-057). Nothing leaves the machine until
 * the user confirms here: a one-click request to the address the header
 * names, or the unsubscribe mail shown in full before it is sent. A plain
 * page opens in the browser. Afterwards it offers to archive the rest of
 * that sender's inbox mail.
 */
export function UnsubBar({ m, from, kick = 0, onArchive }: {
  m: Message
  /** The account the unsubscribe mail would be sent from. */
  from: string
  /** Bumped by the toolbar button and the l key: opens the confirmation. */
  kick?: number
  onArchive: (ids: number[]) => void
}) {
  const u = m.unsubscribe!
  const way = unsubWay(m)
  const [phase, setPhase] = useState<Phase>({ k: 'idle' })
  const ref = useRef<HTMLDivElement>(null)
  const seen = useRef(kick)

  const open = () => {
    if (way === 'page') { openPage(); return }
    setPhase({ k: 'confirm' })
    ref.current?.scrollIntoView?.({ block: 'nearest' })
  }
  useEffect(() => {
    if (kick !== seen.current) { seen.current = kick; if (phase.k === 'idle' || phase.k === 'error') open() }
  }, [kick])

  const run = async (how: UnsubWay) => {
    setPhase({ k: 'busy' })
    try {
      const r = await api.unsubscribe(m.id, how)
      const text = how === 'one_click' ? `Unsubscribed from ${sender(m)}.`
        : how === 'mailto' ? `Unsubscribe mail sent to ${u.mailto}.`
        : 'Opened the sender’s page — finish unsubscribing there.'
      setPhase({ k: 'done', text, inbox: r.inbox })
    } catch (e) {
      setPhase({ k: 'error', text: 'Could not unsubscribe: ' + (e as Error).message })
    }
  }
  const openPage = () => {
    if (!u.url) return
    openExternal(u.url)
    run('page').catch(() => {})
  }

  // While the confirmation is open: Enter confirms, Esc cancels.
  useEffect(() => {
    if (phase.k !== 'confirm') return
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey) return
      if (e.key === 'Enter' && way && way !== 'page') run(way).catch(() => {})
      else if (e.key === 'Escape') setPhase({ k: 'idle' })
      else return
      e.preventDefault(); e.stopImmediatePropagation()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  })

  if (!way) return null
  return (
    <div className="unsub" ref={ref} role="region" aria-label="Unsubscribe">
      {phase.k === 'idle' && (
        u.done
          ? <div className="unsubline"><Icon name="check" size={14} /><span>You unsubscribed from Caprock on {longDate(u.done)}.</span>
              <span className="grow" /><button className="btn small" onClick={open}>Unsubscribe again</button></div>
          : <div className="unsubline"><Icon name="mail" size={14} /><span>Mailing list from <b>{sender(m)}</b>.</span>
              <span className="grow" /><button className="btn small" onClick={open}>Unsubscribe <K k="unsubscribe" /></button></div>
      )}
      {phase.k === 'confirm' && way === 'one_click' && (
        <div className="unsubask">
          <p>Unsubscribe from <b>{sender(m)}</b>? Caprock sends one unsubscribe request to <b>{host(u.url)}</b>, the address this message names. Nothing else is sent.</p>
          <div className="unsubacts">
            {u.url && <button className="link" onClick={openPage}>Open their page instead</button>}
            <span className="grow" />
            <button className="btn" onClick={() => setPhase({ k: 'idle' })}>Cancel <K k="close" /></button>
            <button className="btn primary" onClick={() => run('one_click').catch(() => {})}>Unsubscribe <kbd className="k">↩</kbd></button>
          </div>
        </div>
      )}
      {phase.k === 'confirm' && way === 'mailto' && (
        <div className="unsubask">
          <p>Unsubscribe from <b>{sender(m)}</b> by sending this mail from <b>{from}</b>:</p>
          <dl className="unsubmail">
            <dt>To</dt><dd>{u.mailto}</dd>
            <dt>Subject</dt><dd>{u.subject || 'unsubscribe'}</dd>
            <dt>Text</dt><dd>{u.body || 'unsubscribe'}</dd>
          </dl>
          <div className="unsubacts">
            {u.url && <button className="link" onClick={openPage}>Open their page instead</button>}
            <span className="grow" />
            <button className="btn" onClick={() => setPhase({ k: 'idle' })}>Cancel <K k="close" /></button>
            <button className="btn primary" onClick={() => run('mailto').catch(() => {})}>Send <kbd className="k">↩</kbd></button>
          </div>
        </div>
      )}
      {phase.k === 'busy' && <div className="unsubline muted">Unsubscribing…</div>}
      {phase.k === 'done' && (
        <div className="unsubline" role="status"><Icon name="check" size={14} /><span>{phase.text}</span><span className="grow" />
          {phase.inbox.length > 0 && <button className="btn small" onClick={() => { onArchive(phase.inbox); setPhase({ k: 'idle' }) }}>
            Archive {phase.inbox.length === 1 ? 'it' : `all ${phase.inbox.length}`} from this sender</button>}
        </div>
      )}
      {phase.k === 'error' && (
        <div className="unsubline error"><span>{phase.text}</span><span className="grow" />
          {u.url && way !== 'page' && <button className="link" onClick={openPage}>Open their page</button>}
          <button className="btn small" onClick={open}>Try again</button></div>
      )}
    </div>
  )
}
