/**
 * The desktop app's question about updates (F20), for an install the
 * welcome did not ask: "Check for updates automatically?", Yes highlighted.
 * It is the release check that already exists (Settings → Updates & privacy → Updates,
 * `update_checks`), asked in the app instead of in a banner, and never an
 * OS dialog. Answered once either way; with checks already on it is not
 * asked at all.
 *
 * A new install answers it on the welcome (owner, 2026-12-16: one screen):
 * the app's own first page or the welcome sheet (components/FirstRun) carry
 * the update switch and mark it answered, and while the welcome is still up
 * this card waits rather than pile on top of it.
 */
import { useEffect, useRef } from 'react'
import { appUpdate, useAppUpdate } from '@/lib/appupdate'
import { usePlan } from './PlanPicker'
import { useWelcomeDue } from './FirstRun'

export function AppUpdateAsk() {
  const info = useAppUpdate()
  const [plan, savePlan] = usePlan()
  const welcome = useWelcomeDue()
  const yes = useRef<HTMLButtonElement>(null)
  const pending = !!info && !info.asked && !!plan && !welcome
  const alreadyOn = pending && plan.update_checks

  useEffect(() => {
    if (alreadyOn) void appUpdate.asked()
  }, [alreadyOn])
  useEffect(() => {
    if (pending && !alreadyOn) yes.current?.focus({ preventScroll: true })
  }, [pending, alreadyOn])

  if (!pending || alreadyOn) return null
  const answer = (on: boolean) => {
    // Switching it on makes the daemon check at once (settingsAdapter.Set).
    if (on) savePlan({ update_checks: true })
    void appUpdate.asked()
  }
  return (
    <div
      role="dialog"
      aria-label="Check for updates automatically?"
      className="app-fade-in fixed bottom-10 right-4 z-50 grid w-[340px] max-w-[calc(100vw-32px)] gap-2.5 rounded-[10px] border border-[var(--app-hairline-strong)] bg-panel p-3.5 text-[12.5px] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)]"
    >
      <p className="font-medium">Check for updates automatically?</p>
      <p className="text-[12px] leading-relaxed text-fg-muted">
        Every 15 minutes, and when you come back to the window, Caprock asks caprock.dev for the newest version number. Nothing about you or your work is sent;
        caprock.dev counts how many copies check each day, without keeping your IP address, and nothing installs until you click Update. Change it any time in Settings → Updates & privacy → Updates.
      </p>
      <div className="flex items-center justify-end gap-2">
        <button
          type="button"
          onClick={() => answer(false)}
          className="rounded-[6px] border border-[var(--app-hairline-strong)] px-2.5 py-1 text-[12px] text-fg-muted hover:text-fg"
        >
          No
        </button>
        <button
          ref={yes}
          type="button"
          onClick={() => answer(true)}
          className="rounded-[6px] bg-accent px-3 py-1 text-[12px] font-medium text-bg hover:brightness-110"
        >
          Yes
        </button>
      </div>
    </div>
  )
}
