/**
 * A session's one bar on a phone: back, the title, a dot for its state, and
 * the view switch — 44px, nothing else above the conversation.
 *
 * The owner, 2026-10-14, translated: "When I scroll, a lot of space is taken
 * by the header — project name, work mode etc. — and these tabs Terminal,
 * Chat and so on. It's inconvenient on mobile; I want the header to take
 * minimum space because I need to read this chat." The header was three rows
 * (project and title, the controls, the tabs), 133px of a 390×844 screen,
 * under the remote page's 45px machine bar: the conversation began at 178px. Project, permission mode, model, the controls and
 * the details are one tap away on the title (the sheet); the views are Chat |
 * Terminal and a third segment for the rest.
 *
 * Over the chat (`overlay`) the bar is drawn on top of the conversation, which
 * keeps its first 44px free, and slides away while the reader scrolls down
 * (lib/phone useHideOnScroll): the chat never moves when it does. A strip at
 * the top brings it back. On the other views the page scrolls and the bar
 * stays at the top (sticky), over the safe area, so the way back is always a
 * thumb away (owner, 2026-10-15).
 *
 * **End** (owner, 2026-10-15: end the current session quickly): for a session
 * Caprock started and still holds, on a device allowed to control it — rule
 * 7, and `POST /v1/agents/{id}/signal` is a controller's route only. One
 * confirm sheet, then the polite stop (`end`): SIGTERM, a kill after the grace.
 * Where a live session cannot be ended here, the sheet's first line says why
 * (owner, 2026-10-16: never silently unavailable; components/PhoneEnd).
 *
 * **Keys** and the **voice language** are in the ··· menu too (owner's
 * variant D, 2026-10-17), beside the chat field's own Keys button and
 * language chip: Esc, Tab, the arrows, Enter and Ctrl+C are the rare case
 * on a phone. Keys open a panel under
 * the bar that stays while they are pressed; each goes to the session as the
 * chat's own input does (rule 7: only a session Caprock started).
 */
import { useState, type ReactNode } from 'react'
import { EndSheet } from './PhoneEnd'
import { KeyGrid, LangList } from './TerminalKeys'
import { langChip, langName, setSpeechLang, speechLang } from '@/lib/speechlang'
import { HealthDot } from './ui'
import { machineSwitch } from '@/lib/machineswitch'
import type { Health } from '@/lib/api'

export type PhoneView = 'chat' | 'terminal' | 'changes' | 'timeline' | 'notes'

const LABEL: Record<PhoneView, string> = { chat: 'Chat', terminal: 'Terminal', changes: 'Changes', timeline: 'Timeline', notes: 'Answers' }

/** The bar's height, in px, without the safe area: what a chat keeps free under it. */
export const PHONE_BAR_PX = 44

export function PhoneSessionBar({
  backHref, title, lead, sub, health, healthLabel, alert, views, active, onPick, overlay = false, hidden = false, onReveal, end, endWhy, onEnded, keys, voiceLang = false, children,
}: {
  backHref: string
  /** Empty while nothing is known of the session yet: a grey bar in its place. */
  title: string
  /** Before the title: the session's face (components/SessionSkeleton SessionBarFace). */
  lead?: ReactNode
  /** Under the title, small: the project and the subscription. */
  sub?: ReactNode
  /** The session's state, as a dot; none while the figures are a kept copy. */
  health?: Health
  /** The dot's word in place of the health's own (*Background · 1 agent*). */
  healthLabel?: string
  /** Something about the connection worth a glance (a reconnect), as a dot. */
  alert?: { tone: 'warn' | 'danger' | 'muted'; label: string }
  views: PhoneView[]
  active: PhoneView
  onPick: (v: PhoneView) => void
  /** Drawn over the chat rather than above it. */
  overlay?: boolean
  /** Slid away (overlay only). */
  hidden?: boolean
  onReveal?: () => void
  /** The session to offer to end; absent, no End (not ours, ended, or a reader). */
  end?: { sessionId: string }
  /** Why a live session cannot be ended here: the sheet's first line. */
  endWhy?: string
  /** Told once the end was sent. */
  onEnded?: () => void
  /** Sends a raw key to the session; absent, no Keys in the ··· menu.
   *  Resolves false when it was not sent. */
  keys?: (bytes: string, label: string) => Promise<boolean>
  /** Offer the dictation language in the ··· menu (the chat's microphone). */
  voiceLang?: boolean
  /** The sheet: what the bar does not say. */
  children?: ReactNode
}) {
  const [sheet, setSheet] = useState(false)
  const [menu, setMenu] = useState(false)
  const [panel, setPanel] = useState<null | 'keys' | 'lang'>(null)
  const [lang, setLang] = useState(speechLang)
  const [keyNote, setKeyNote] = useState('')
  const [ending, setEnding] = useState(false)
  const talk = (['chat', 'terminal'] as PhoneView[]).filter((v) => views.includes(v))
  const rest = (['changes', 'timeline', 'notes'] as PhoneView[]).filter((v) => views.includes(v))
  const restActive = rest.includes(active)
  const away = overlay && hidden && !sheet && !menu && !panel
  const extras = !!keys || voiceLang
  // Each segment is the bar's full 44px to a finger; the pill drawn inside
  // it stays 32px, so the bar keeps its height (audit, 2026-11-26: 32px
  // targets were missed).
  const seg = 'relative grid h-11 place-items-center px-0.5'
  const pill = (on: boolean) => `grid h-8 place-items-center rounded-[7px] px-2.5 text-[13px] ${on ? 'bg-accent font-medium text-panel' : 'text-fg'}`
  return (
    <>
      <div
        data-phone-bar
        data-hidden={away ? '' : undefined}
        data-sticky={overlay ? undefined : ''}
        className={`${overlay ? 'absolute -left-3 -right-3 top-0 h-11' : 'sticky top-[var(--top-chrome)] -mx-3 -mt-[var(--safe-top)] bg-panel pt-[var(--safe-top)]'} z-30 overflow-hidden ${away ? 'pointer-events-none' : ''}`}
      >
        <div className={`flex h-11 items-center gap-1 border-b border-border bg-panel pl-0.5 pr-1.5 transition-transform duration-200 motion-reduce:transition-none ${away ? '-translate-y-full' : ''}`}>
          <a href={backHref} aria-label="Back to Home" className="flex h-11 w-11 shrink-0 items-center justify-center text-[24px] leading-none text-fg-muted no-underline hover:no-underline">
            ‹
          </a>
          <button
            type="button"
            aria-expanded={sheet}
            aria-label={title ? `${title} — session details` : 'Session details'}
            onClick={() => { setMenu(false); setSheet((v) => !v) }}
            className="flex h-11 min-w-0 flex-1 items-center gap-1.5 text-left"
          >
            {lead}
            <span className="grid min-w-0 leading-tight">
              <span className="flex min-w-0 items-center gap-1.5">
                {title
                  ? <span className="min-w-0 truncate text-[15px] font-medium text-fg">{title}</span>
                  : <span aria-hidden data-title-placeholder className="chat-shimmer h-3 w-28 max-w-full rounded-full bg-panel-2" />}
                {health && <HealthDot health={health} label={healthLabel} />}
                {alert && <span role="img" aria-label={alert.label} title={alert.label} className={`inline-block h-2 w-2 shrink-0 rounded-full ring-2 ring-offset-1 ring-offset-panel ${alert.tone === 'danger' ? 'bg-danger ring-danger/40' : alert.tone === 'warn' ? 'bg-warn ring-warn/40' : 'bg-fg-faint ring-border'}`} />}
              </span>
              {sub && <span data-phone-bar-sub className="min-w-0 truncate text-[11px] text-fg-muted">{sub}</span>}
            </span>
            <span aria-hidden className={`shrink-0 text-[10px] text-fg-faint transition-transform motion-reduce:transition-none ${sheet ? 'rotate-180' : ''}`}>▾</span>
          </button>
          <span role="tablist" aria-label="Session views" className="relative inline-flex h-11 shrink-0 items-center px-0.5">
            <span aria-hidden className="absolute inset-x-0 top-1/2 h-9 -translate-y-1/2 rounded-[9px] bg-panel-2" />
            {talk.map((v) => (
              <button key={v} type="button" role="tab" aria-selected={active === v} onClick={() => { setMenu(false); setSheet(false); onPick(v) }} className={seg}>
                <span className={pill(active === v)}>{LABEL[v]}</span>
              </button>
            ))}
            {(rest.length > 0 || extras) && (
              <button
                type="button"
                role="tab"
                aria-selected={restActive}
                aria-haspopup="menu"
                aria-expanded={menu}
                aria-label={restActive ? `${LABEL[active]} — other views` : 'Other views'}
                onClick={() => { setSheet(false); setPanel(null); setMenu((v) => !v) }}
                className={seg}
              >
                <span className={pill(restActive)}>
                  {restActive ? <span>{LABEL[active]} <span aria-hidden className="text-[10px]">▾</span></span> : <span aria-hidden className="tracking-[1px]">···</span>}
                </span>
              </button>
            )}
          </span>
          {end && (
            <button type="button" data-phone-end onClick={() => { setSheet(false); setMenu(false); setEnding(true) }}
              aria-label={`End ${title}`} className="h-11 shrink-0 px-2 text-[13px] font-medium text-danger">
              End
            </button>
          )}
        </div>
      </div>
      {end && ending && <EndSheet sessionId={end.sessionId} title={title} onClose={() => setEnding(false)} onEnded={onEnded} />}
      {away && (
        <button
          type="button"
          aria-label="Show the session bar"
          onClick={onReveal}
          className="absolute -left-3 -right-3 top-0 z-30 h-5"
        />
      )}
      {panel && (
        <>
          <div aria-hidden className="fixed inset-0 z-20" onClick={() => setPanel(null)} />
          <div data-phone-panel={panel} role={panel === 'lang' ? 'menu' : 'dialog'} aria-label={panel === 'keys' ? 'Keys' : 'Dictation language'}
            className="fixed inset-x-2 top-[calc(var(--top-chrome)+var(--safe-top)+3rem)] z-40 max-h-[60dvh] overflow-y-auto rounded-md border border-border-strong bg-panel p-2 shadow-lg">
            <div className="flex items-center pb-1.5 pl-1">
              <span className="text-[13px] font-medium text-fg">{panel === 'keys' ? 'Keys' : 'Dictation language'}</span>
              <button type="button" onClick={() => setPanel(null)} className="ml-auto h-9 px-2 text-[13px] text-fg-muted">Done</button>
            </div>
            {panel === 'keys' && keys ? (
              <>
                <KeyGrid onKey={(bytes, label) => {
                  void keys(bytes, label).then((ok) => setKeyNote(ok ? '' : `Not connected — ${label} was not sent. Keys are never queued.`))
                }} />
                {keyNote && <p role="alert" className="pt-1.5 text-[13px] text-warn">{keyNote}</p>}
              </>
            ) : (
              <LangList current={lang} onPick={(t) => { setSpeechLang(t); setLang(speechLang()); setPanel(null) }} />
            )}
          </div>
        </>
      )}
      {(sheet || menu) && (
        <>
          <div aria-hidden className="fixed inset-0 z-20 bg-black/30" onClick={() => { setSheet(false); setMenu(false) }} />
          {menu ? (
            <div role="menu" aria-label="Other views" className="fixed right-2 top-[calc(var(--top-chrome)+var(--safe-top)+3rem)] z-40 w-44 overflow-hidden rounded-md border border-border-strong bg-panel py-1 shadow-lg">
              {rest.map((v) => (
                <button
                  key={v}
                  type="button"
                  role="menuitemradio"
                  aria-checked={active === v}
                  onClick={() => { setMenu(false); onPick(v) }}
                  className={`flex min-h-11 w-full items-center px-3 text-left text-[15px] hover:bg-panel-2 ${active === v ? 'font-medium text-accent' : 'text-fg'}`}
                >
                  {LABEL[v]}
                </button>
              ))}
              {extras && rest.length > 0 && <div className="my-1 h-px bg-border" />}
              {keys && (
                <button type="button" role="menuitem" data-phone-keys onClick={() => { setMenu(false); setKeyNote(''); setPanel('keys') }}
                  title="Esc, Tab, arrows, Enter and Ctrl+C, for the agent's menus"
                  className="flex min-h-11 w-full items-center px-3 text-left text-[15px] text-fg hover:bg-panel-2">
                  Keys
                </button>
              )}
              {voiceLang && (
                <button type="button" role="menuitem" data-phone-lang onClick={() => { setMenu(false); setLang(speechLang()); setPanel('lang') }}
                  aria-label={`Dictation language: ${langName(lang)}. Change`}
                  className="flex min-h-11 w-full items-center gap-2 px-3 text-left text-[15px] text-fg hover:bg-panel-2">
                  Voice <span className="ml-auto text-[13px] font-medium text-fg-muted">{langChip(lang)}</span>
                </button>
              )}
            </div>
          ) : (
            <div data-phone-sheet className="fixed inset-x-0 top-[calc(var(--top-chrome)+var(--safe-top)+2.75rem)] z-40 max-h-[75dvh] overflow-y-auto overflow-x-hidden border-b border-border bg-panel px-3 pb-3 pt-2.5 shadow-lg">
              {endWhy && (
                <p data-phone-end-why className="mb-2.5 border-b border-border pb-2.5 text-[13px] leading-snug text-fg-muted">
                  <span className="font-medium text-fg">End</span> · {endWhy}
                </p>
              )}
              {children}
              <MachineList />
            </div>
          )}
        </>
      )}
    </>
  )
}

/** The paired machines, when there are several (lib/machineswitch). */
function MachineList() {
  const sw = machineSwitch()
  const list = sw?.list() ?? []
  if (!sw || list.length < 2) return null
  return (
    <div className="mt-3 border-t border-border pt-2">
      <div className="pb-1 text-[11px] uppercase tracking-wide text-fg-faint">Computer</div>
      {list.map((m) => (
        <button
          key={m.id}
          type="button"
          disabled={!m.current && !m.paired}
          onClick={() => { if (!m.current) sw.select(m.id) }}
          aria-current={m.current ? 'true' : undefined}
          className={`flex min-h-11 w-full items-center gap-2 text-left text-[15px] ${m.current ? 'font-medium text-fg' : 'text-fg-muted'}`}
        >
          <span aria-hidden className={`h-2 w-2 shrink-0 rounded-full ${m.current ? 'bg-ok' : 'bg-transparent'}`} />
          {m.name}
          {m.why && !m.current ? <span className="min-w-0 truncate text-[13px] text-fg-faint">{m.why}</span> : !m.paired && <span className="text-[13px] text-warn">not paired</span>}
        </button>
      ))}
    </div>
  )
}
