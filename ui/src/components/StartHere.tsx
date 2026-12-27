/**
 * Start here: a newcomer's home and checklist (lib/starthere.ts has the
 * rules; .ai/04-ui.md § Start here the written version).
 *
 * - **FirstAgentHome**: one heading, *What should we work on?*, and one box.
 *   Typing a task and pressing Enter starts a chat on it at once, with no
 *   folder asked — the same start as Quick chat, where the daemon gives the
 *   chat a folder of its own (ADR-071) — and opens it as a chat. *Work in a
 *   folder…* under it opens the existing New agent sheet (the app) or New
 *   session dialog (a browser) for someone who wants one of their own.
 * - **StartHereChecklist**: four steps that tick themselves from what this
 *   computer's sessions and paired devices say, in the app's sidebar and on
 *   the browser's Home; it holds the one-offer slot (lib/nudges.ts,
 *   `start-here`), so it never stacks with another card, and it sits in the
 *   flow, never over content.
 *
 * Only a newcomer sees either; everyone else's screen is as it was.
 */
import { useEffect, useRef, useState } from 'react'
import { api, errText, isPairedDevice, isPhoneDevice, type CatalogEntry } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { useNarrowScreen } from '@/lib/phone'
import { machinePageId } from '@/lib/machinepage'
import { useNudgeSlot } from '@/lib/nudges'
import { isFreshInstall, markAnswered, notePrompt, promptAt, usePromptStore, usePromptsHydrated } from '@/lib/prompts'
import { projectsApi } from '@/lib/projects'
import { EXAMPLE_TASKS, STEPS, addedProjects, qualifiesAsNewcomer, startHereState, stepMark, stepsSeen, type StepKey } from '@/lib/starthere'
import { readRole } from './ConnectComputer'
import { openPhoneSettings } from './Pairing'
import { AgentSetupNote } from './AgentSetup'
import { NO_AGENT_HERE, startable, useAgentCatalog } from './AgentPicker'

/**
 * Notes `start-here-new` on a newcomer's first open (lib/starthere.ts
 * qualifiesAsNewcomer). Mounted once by the dashboard's Shell and the app's
 * AppShell, beside usePromptSync. An answer that does not come (an older
 * daemon without the projects API, an error) notes nothing: when in doubt,
 * today's screen.
 */
export function useStartHereMark() {
  const hydrated = usePromptsHydrated()
  useEffect(() => {
    if (!hydrated || !isFreshInstall() || promptAt('start-here-new') || isPairedDevice() || machinePageId()) return
    let live = true
    void Promise.all([
      projectsApi.list().catch(() => null),
      api.sessionsWithTotal(false, '', 200).catch(() => null),
    ]).then(([projects, sessions]) => {
      if (!live || !projects || !sessions) return
      const ok = qualifiesAsNewcomer({
        fresh: true,
        projects: addedProjects(projects),
        ownedSessions: sessions.items.filter((s) => s.owned).length,
        secondary: readRole() === 'secondary',
      })
      if (ok) notePrompt('start-here-new', Date.now())
    })
    return () => { live = false }
  }, [hydrated])
}

/** How often the checklist looks at the sessions while it is up. */
const LOOK_MS = 10_000

export interface StartHere {
  /** Home leads with the one box: a newcomer who has not started an agent. */
  home: boolean
  /** The checklist is up: after the first agent, until every step is done or Hide. */
  checklist: boolean
  /** A newcomer's computer, in a window that shows Start here: for good, whatever is ticked or hidden. */
  newcomer: boolean
  done: Record<StepKey, boolean>
}

/** Who sees Start here in this window, and what it has ticked. */
export function useStartHere(): StartHere {
  usePromptStore() // a mark from another component or window re-reads all of it
  const narrow = useNarrowScreen()
  const marked = !!promptAt('start-here-new')
  const here = !narrow && !isPairedDevice() && !machinePageId() && readRole() !== 'secondary'
  const kept = Object.fromEntries(STEPS.map((s) => [s.key, !!promptAt(stepMark(s.key))])) as Record<StepKey, boolean>
  const hidden = !!promptAt('start-here-hidden')
  const pre = startHereState({ marked, here, hidden, done: kept })
  // Looked at only while there is something to tick: never for anyone else.
  const looking = pre.home || pre.checklist
  const sessions = useApi(() => (looking ? api.sessionsWithTotal(false, '', 50) : Promise.resolve(null)), [looking], { live: false, intervalMs: looking ? LOOK_MS : 0, share: 'start-here:sessions' })
  const pair = useApi(() => (looking && !kept.phone ? api.pairState() : Promise.resolve(null)), [looking, kept.phone], { live: false, intervalMs: looking && !kept.phone ? 3 * LOOK_MS : 0, share: 'start-here:pair' })
  const phones = (pair.data?.devices ?? []).filter(isPhoneDevice).length + (promptAt('setup-phone-done') ? 1 : 0)
  const seen = sessions.data ? stepsSeen(sessions.data.items, phones) : stepsSeen([], phones)
  const fresh = STEPS.filter((s) => seen[s.key] && !kept[s.key]).map((s) => s.key).join(',')
  useEffect(() => {
    if (!looking || !fresh) return
    const now = Date.now()
    for (const k of fresh.split(',') as StepKey[]) notePrompt(stepMark(k), now)
  }, [looking, fresh])
  const done = Object.fromEntries(STEPS.map((s) => [s.key, kept[s.key] || seen[s.key]])) as Record<StepKey, boolean>
  return { ...startHereState({ marked, here, hidden, done }), newcomer: marked && here, done }
}

/** A chat started from the one box: an agent, and its first message sent. */
export function noteFirstChat(now = Date.now()) {
  notePrompt('start-here-agent', now)
  notePrompt('start-here-message', now)
}

/**
 * *What should we work on?* and one box. `onStart` starts a chat with the
 * task as its first message and resolves true once it started (false: it
 * said why itself, as the app's toast does); `onFolder` opens the existing
 * way to start in a folder.
 *
 * With no agent installed here the box says so and offers the install
 * (AgentSetupNote), and Start waits for one; what was typed stays.
 * `elsewhere`: the chat would start on a linked computer, so what is
 * installed here does not matter.
 */
export function FirstAgentHome({ onStart, onFolder, onSetup, elsewhere = false, className = '' }: {
  onStart: (prompt: string) => Promise<boolean>
  onFolder: () => void
  /** Opens a shell tab with a command typed, not run (the app). */
  onSetup?: (command: string, home?: string) => void
  elsewhere?: boolean
  className?: string
}) {
  const catalog = useAgentCatalog()
  const none = !elsewhere && catalog.loaded && catalog.entries.length > 0 && startable(catalog.entries).length === 0
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const box = useRef<HTMLTextAreaElement>(null)
  useEffect(() => { box.current?.focus({ preventScroll: true }) }, [])
  const task = text.trim()
  const send = async () => {
    if (!task || busy || none) return
    setBusy(true); setError('')
    try {
      if (await onStart(task)) { noteFirstChat(); setText('') }
    } catch (e) {
      setError(errText(e))
    } finally { setBusy(false) }
  }
  return (
    <section data-start-here="home" aria-labelledby="start-here-title" className={`grid justify-items-center px-4 py-10 ${className}`}>
      <div className="grid w-full max-w-[680px] grid-cols-[minmax(0,1fr)] gap-4">
        <h1 id="start-here-title" className="text-center text-[30px] font-semibold leading-tight tracking-[-0.02em] text-fg">What should we work on?</h1>
        <p className="text-center text-[13.5px] leading-relaxed text-fg-muted">
          Say it in your own words. An agent starts on it right away, in a new folder Caprock makes for it.
        </p>
        <div className="flex items-end gap-2 rounded-[14px] border border-border-strong bg-panel p-2.5 pl-4 shadow-[0_6px_24px_rgba(0,0,0,0.08)] focus-within:border-accent/70">
          <textarea
            ref={box}
            aria-label="What should we work on?"
            value={text}
            rows={3}
            disabled={busy}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); void send() }
            }}
            placeholder="Describe a task, an idea or a question…"
            className="min-h-[76px] min-w-0 flex-1 resize-none bg-transparent py-1.5 text-[15px] leading-[22px] text-fg outline-none placeholder:text-fg-faint"
          />
          <button
            type="button"
            onClick={() => void send()}
            disabled={!task || busy || none}
            className="h-9 shrink-0 rounded-[10px] bg-accent px-4 text-[14px] font-medium text-panel disabled:opacity-40"
          >
            {busy ? 'Starting…' : 'Start'}
          </button>
        </div>
        {error && <p role="alert" className="text-[12.5px] text-danger">{error}</p>}
        {none && <InstallFirst entries={catalog.entries} onSetup={onSetup && ((c) => onSetup(c, catalog.home))} />}
        <div className="flex flex-wrap justify-center gap-1.5" aria-label="Examples">
          {EXAMPLE_TASKS.map((t) => (
            <button key={t} type="button" onClick={() => { setText(t); box.current?.focus() }}
              className="rounded-full border border-border px-3 py-1 text-[12px] text-fg-muted hover:border-accent/50 hover:text-fg">
              {t}
            </button>
          ))}
        </div>
        <p className="text-center text-[12.5px] text-fg-faint">
          Enter starts it · Shift+Enter for a new line ·{' '}
          <button type="button" onClick={onFolder} className="text-fg-muted underline underline-offset-2 hover:text-fg">Work in a folder…</button>
        </p>
      </div>
    </section>
  )
}

/** Which agent to install, and its install: Claude Code unless another is picked. */
function InstallFirst({ entries, onSetup }: { entries: readonly CatalogEntry[]; onSetup?: (command: string) => void }) {
  const offered = entries.filter((e) => e.setup?.reason === 'not_installed' && e.setup.command)
  const [picked, setPicked] = useState('claude')
  const entry = offered.find((e) => e.id === picked) ?? offered[0]
  if (!entry) return <p role="status" className="text-center text-[13px] text-fg">{NO_AGENT_HERE}</p>
  return (
    <div data-install-first className="grid gap-2">
      <p role="status" className="text-[13px] text-fg">{NO_AGENT_HERE} Install one to start:</p>
      <div role="radiogroup" aria-label="Agent to install" className="flex flex-wrap gap-1.5">
        {offered.map((e) => (
          <button key={e.id} type="button" role="radio" aria-checked={e.id === entry.id} onClick={() => setPicked(e.id)}
            className={`rounded-full border px-3 py-1 text-[12.5px] ${e.id === entry.id ? 'border-accent bg-accent/15 text-fg' : 'border-border text-fg-muted hover:text-fg'}`}>
            {e.label}
          </button>
        ))}
      </div>
      <AgentSetupNote entry={entry} onSetup={onSetup} />
    </div>
  )
}

/**
 * The checklist. `variant`: `sidebar` (the app, above 2nd Brain) or `home`
 * (the browser's Home, under the banners). `onAnother` starts another agent
 * as the place it sits does (Quick chat in the app, New session in a browser).
 */
export function StartHereChecklist({ variant, onAnother }: { variant: 'sidebar' | 'home'; onAnother?: () => void }) {
  const s = useStartHere()
  const mine = useNudgeSlot('start-here', s.checklist)
  if (!mine) return null
  const count = STEPS.filter((x) => s.done[x.key]).length
  const next = STEPS.find((x) => !s.done[x.key])?.key
  const action = (k: StepKey) => {
    if (k === 'phone') return { label: 'Connect', run: openPhoneSettings }
    if ((k === 'agent' || k === 'two') && onAnother) return { label: 'Start', run: onAnother }
    return undefined
  }
  const hide = () => markAnswered('start-here-hidden', Date.now())
  const side = variant === 'sidebar'
  return (
    <section
      data-start-here="checklist"
      aria-label="Start here"
      className={side
        ? 'mx-2 mb-2 shrink-0 rounded-[10px] border border-[var(--app-hairline,var(--color-border))] bg-panel/60 px-2.5 py-2'
        : 'w-full max-w-[560px] justify-self-end rounded-[var(--radius-panel)] border border-border bg-panel px-3 py-2.5'}
    >
      <div className="flex items-center gap-2">
        <h2 className="text-[12.5px] font-semibold text-fg">Start here</h2>
        <span className="num text-[11.5px] text-fg-faint">{count} of {STEPS.length}</span>
        <button type="button" onClick={hide} className="ml-auto text-[11.5px] text-fg-faint hover:text-fg">Hide</button>
      </div>
      <ol className={side ? 'mt-1.5 grid gap-1' : 'mt-2 grid gap-x-4 gap-y-1.5 sm:grid-cols-2'}>
        {STEPS.map((x) => {
          const ok = s.done[x.key]
          const act = !ok && x.key === next ? action(x.key) : undefined
          return (
            <li key={x.key} data-step={x.key} data-done={ok || undefined} className="flex min-w-0 items-center gap-2 text-[12px]">
              <span aria-hidden className={`flex h-[15px] w-[15px] shrink-0 items-center justify-center rounded-full border text-[10px] leading-none ${ok ? 'border-ok bg-ok text-panel' : 'border-border-strong text-transparent'}`}>✓</span>
              <span className={`min-w-0 flex-1 leading-snug ${ok ? 'text-fg-faint line-through' : x.key === next ? 'text-fg' : 'text-fg-muted'}`} title={x.label}>
                {x.label}<span className="sr-only">{ok ? ' (done)' : ''}</span>
              </span>
              {act && (
                <button type="button" onClick={act.run} className="shrink-0 rounded-[6px] border border-accent/50 px-1.5 py-[1px] text-[11.5px] text-accent hover:bg-accent/10">{act.label}</button>
              )}
            </li>
          )
        })}
      </ol>
    </section>
  )
}
