/**
 * The first open's welcome (ADR-108 amended 2026-12-15, the owner's variant
 * B): on a new install, before anything else is offered, one question —
 *
 * - **This is my first Caprock**: start fresh, today's first run; the sheet
 *   closes and the rest of the first open (sessions from other apps, the
 *   first-run question, the setup strip) follows.
 * - **I use Caprock on another computer**: link this one to it. The sheet
 *   shows a short code (ShowCode) to type on the other computer under
 *   Computers → + Add a computer, and follows the join to its end.
 *
 * Shown only on a new install's first open (lib/prompts.ts isFreshInstall:
 * the daemon had kept no answer to any card), never on a paired device or a
 * phone-width window, and once: either answer, or closing it, is kept as
 * `welcome-done`. It holds the one-offer slot (lib/nudges.ts, `welcome`), so
 * no strip shows under it. Settings → Computers has the same code for later.
 */
import { useState } from 'react'
import { isPairedDevice } from '@/lib/api'
import { useNudgeSlot } from '@/lib/nudges'
import { isFreshInstall, markAnswered, usePromptDue, usePromptsHydrated } from '@/lib/prompts'
import { useNarrowScreen } from '@/lib/phone'
import { codeApi } from '@/lib/machines'
import { Sheet } from './Sheet'
import { ShowCode } from './AddComputer'

/** Whether the welcome is due: a new install's first open, on this computer's own screen. */
export function useWelcomeDue(): boolean {
  const hydrated = usePromptsHydrated()
  const due = usePromptDue('welcome-done', Date.now())
  const narrow = useNarrowScreen()
  return hydrated && due && isFreshInstall() && !narrow && !isPairedDevice()
}

export function FirstRunWelcome() {
  const due = useWelcomeDue()
  const mine = useNudgeSlot('welcome', due)
  const [linking, setLinking] = useState(false)
  if (!mine) return null
  const done = () => markAnswered('welcome-done', Date.now())
  const close = () => {
    // Closed while a code waits: it stops working (Settings → Computers shows a new one).
    if (linking) void codeApi.state().then((s) => { if (s.state === 'waiting') void codeApi.withdraw() }, () => {})
    done()
  }
  return (
    <Sheet label="Welcome to Caprock" title="Welcome to Caprock" onClose={close} width={560}>
      <div className="grid min-w-0 gap-4 px-5 py-4" data-first-run={linking ? 'link' : 'choose'}>
        {!linking ? (
          <>
            <p className="text-[13.5px] text-fg">Is this your first Caprock?</p>
            <div role="group" aria-label="Is this your first Caprock?" className="grid min-w-0 gap-2.5 sm:grid-cols-2">
              <button
                type="button"
                onClick={done}
                data-first-run-fresh
                className="grid min-w-0 gap-1 rounded-md border border-border px-4 py-3.5 text-left hover:border-accent"
              >
                <b className="text-[14px] font-semibold text-fg">This is my first Caprock</b>
                <span className="text-[12.5px] text-fg-muted">Start fresh on this computer.</span>
              </button>
              <button
                type="button"
                onClick={() => setLinking(true)}
                data-first-run-link
                className="grid min-w-0 gap-1 rounded-md border border-border px-4 py-3.5 text-left hover:border-accent"
              >
                <b className="text-[14px] font-semibold text-fg">I use Caprock on another computer</b>
                <span className="text-[12.5px] text-fg-muted">Link this one to it: you type a short code there, and start and watch agents here from it.</span>
              </button>
            </div>
            <p className="text-[12px] text-fg-muted">Either way, Settings → Computers links computers later.</p>
          </>
        ) : (
          <>
            <ShowCode onDone={done} />
            <span>
              <button type="button" onClick={() => setLinking(false)} className="text-[12.5px] text-fg-faint underline hover:text-fg" data-first-run-back>Back</button>
            </span>
          </>
        )}
      </div>
    </Sheet>
  )
}
