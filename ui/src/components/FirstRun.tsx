/**
 * The first open's welcome: one screen, and nothing else asked on day one
 * (owner, 2026-12-16: a fresh install asked far too much at once).
 *
 * In the desktop app the welcome is the app's own first page
 * (app/fallback/index.html), shown before the daemon first starts: the
 * background switch, the update switch, and the one question —
 *
 * - **This is my first Caprock**: start fresh; nothing more is asked.
 * - **I use Caprock on another computer**: link this one to it. The sheet
 *   below opens Connect a computer (ConnectComputer): this computer's code,
 *   and a field for the other's; the code says this one joins.
 *
 * The shell hands those answers over once (`app_welcome`): this component
 * turns the release check on when the update switch was on (the shell has
 * already marked the update question answered, so AppUpdateAsk never asks),
 * keeps `welcome-done`, and opens the linking sheet for the second answer.
 *
 * Where the app's page was not shown — a browser tab, or an app that found a
 * daemon already running — the same welcome is this sheet: the question,
 * and in the app the update switch too. Shown only on a new install's first
 * open (lib/prompts.ts isFreshInstall: the daemon had kept no answer to any
 * card), never on a paired device or a phone-width window, and once: either
 * answer, or closing it, is kept as `welcome-done`. It holds the one-offer
 * slot (lib/nudges.ts, `welcome`), so no strip shows under it. Settings →
 * Computers has the same screen for later.
 */
import { useEffect, useState } from 'react'
import { isPairedDevice } from '@/lib/api'
import { isTauri } from '@/lib/appmode'
import { appUpdate, useAppUpdate } from '@/lib/appupdate'
import { useNudgeSlot } from '@/lib/nudges'
import { isFreshInstall, markAnswered, usePromptDue, usePromptsHydrated } from '@/lib/prompts'
import { useNarrowScreen } from '@/lib/phone'
import { codeApi } from '@/lib/machines'
import { shell } from '@/lib/shell'
import { Sheet } from './Sheet'
import { ConnectComputer } from './ConnectComputer'
import { usePlan } from './PlanPicker'

/** Whether the welcome is due: a new install's first open, on this computer's own screen. */
export function useWelcomeDue(): boolean {
  const hydrated = usePromptsHydrated()
  const due = usePromptDue('welcome-done', Date.now())
  const narrow = useNarrowScreen()
  return hydrated && due && isFreshInstall() && !narrow && !isPairedDevice()
}

/** What the app's own welcome answered; null when it was not shown. */
export type Handover = { updates: boolean; link: boolean } | null

let handover: Promise<Handover> | undefined
let applied = false

/** The shell's answers, asked once per page; null outside the app or from a shell that predates them. */
function takeHandover(): Promise<Handover> {
  handover ??= isTauri() ? shell.welcome().then((h) => h ?? null, () => null) : Promise.resolve(null)
  return handover
}

/** For tests: ask the shell again. */
export function resetWelcomeHandover() {
  handover = undefined
  applied = false
}

/** Update checks, said where they are switched on (rule 4). */
export const UPDATE_CHECKS_LINE =
  'Every 15 minutes Caprock asks caprock.dev for the newest version number. Nothing about you or your work is sent; caprock.dev counts how many copies check each day, without keeping your IP address, and nothing installs until you click Update.'

export function FirstRunWelcome() {
  const hydrated = usePromptsHydrated()
  const due = useWelcomeDue()
  const [handed, setHanded] = useState<Handover | undefined>(undefined)
  const [linking, setLinking] = useState(false)
  // The app's welcome chose another computer: the sheet stays up until this
  // one is linked or the sheet is answered, even on an install that is not new.
  const [keep, setKeep] = useState(false)
  const [updates, setUpdates] = useState(true)
  const [plan, savePlan] = usePlan()
  const info = useAppUpdate()

  // The app's own welcome answered already: apply it once, whether or not
  // this install still looks new (its app.json may be new beside old data).
  useEffect(() => {
    if (!hydrated) return
    let live = true
    void takeHandover().then((h) => {
      if (!live) return
      setHanded(h)
      if (!h || applied) return
      applied = true
      if (h.updates) savePlan({ update_checks: true })
      void appUpdate.refresh()
      if (h.link) { setLinking(true); setKeep(true) } else markAnswered('welcome-done', Date.now())
    })
    return () => { live = false }
    // savePlan is a fresh function each render; the answers apply once.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hydrated])

  const mine = useNudgeSlot('welcome', (due || keep) && handed !== undefined)
  if (!mine) return null
  // The update switch: only in the app, and only while its question is open.
  const askUpdates = isTauri() && !!info && !info.asked && !!plan && !plan.update_checks
  const answerUpdates = () => {
    if (!askUpdates) return
    if (updates) savePlan({ update_checks: true })
    void appUpdate.asked()
  }
  const done = () => { setKeep(false); markAnswered('welcome-done', Date.now()) }
  const close = () => {
    // Closed while a code waits: it stops working (Settings → Devices → Computers shows a new one).
    if (linking) void codeApi.state().then((s) => { if (s.state === 'waiting') void codeApi.withdraw() }, () => {})
    done()
  }
  return (
    <Sheet label="Welcome to Caprock" title="Welcome to Caprock" onClose={close} width={560}>
      <div className="grid min-w-0 gap-4 px-5 py-4" data-first-run={linking ? 'link' : 'choose'}>
        {!linking ? (
          <>
            {askUpdates && (
              <div className="flex min-w-0 items-start gap-3 rounded-md border border-border px-4 py-3" data-first-run-updates>
                <span className="grid min-w-0 flex-1 gap-0.5">
                  <b className="text-[13.5px] font-semibold text-fg">Check for updates</b>
                  <span className="text-[12.5px] text-fg-muted">{UPDATE_CHECKS_LINE}</span>
                </span>
                <button
                  type="button"
                  role="switch"
                  aria-checked={updates}
                  aria-label="Check for updates"
                  onClick={() => setUpdates((v) => !v)}
                  className={`relative mt-0.5 h-[18px] w-[32px] shrink-0 rounded-full transition-colors ${updates ? 'bg-accent' : 'bg-panel-2 border border-[var(--app-hairline-strong)]'}`}
                >
                  <span aria-hidden="true" className={`absolute top-[2px] h-[14px] w-[14px] rounded-full bg-panel shadow-sm transition-[left] ${updates ? 'left-[16px]' : 'left-[2px]'}`} />
                </button>
              </div>
            )}
            <p className="text-[13.5px] text-fg">Is this your first Caprock?</p>
            <div role="group" aria-label="Is this your first Caprock?" className="grid min-w-0 gap-2.5 sm:grid-cols-2">
              <button
                type="button"
                onClick={() => { answerUpdates(); done() }}
                data-first-run-fresh
                className="grid min-w-0 gap-1 rounded-md border border-border px-4 py-3.5 text-left hover:border-accent"
              >
                <b className="text-[14px] font-semibold text-fg">This is my first Caprock</b>
                <span className="text-[12.5px] text-fg-muted">Start fresh on this computer.</span>
              </button>
              <button
                type="button"
                onClick={() => { answerUpdates(); setLinking(true) }}
                data-first-run-link
                className="grid min-w-0 gap-1 rounded-md border border-border px-4 py-3.5 text-left hover:border-accent"
              >
                <b className="text-[14px] font-semibold text-fg">I use Caprock on another computer</b>
                <span className="text-[12.5px] text-fg-muted">Connect this one to it with a short code.</span>
              </button>
            </div>
            <p className="text-[12px] text-fg-muted">{askUpdates ? 'Change these later in Settings.' : 'Settings → Devices → Computers connects computers later.'}</p>
          </>
        ) : (
          <>
            <ConnectComputer join onDone={done} />
            <span>
              <button type="button" onClick={() => setLinking(false)} className="text-[12.5px] text-fg-faint underline hover:text-fg" data-first-run-back>Back</button>
            </span>
          </>
        )}
      </div>
    </Sheet>
  )
}
