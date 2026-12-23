/**
 * The version in the status strip, and what a click on it opens: whether an
 * update is out, when Caprock last looked, the update itself in one click
 * where this install can replace itself, and a link to the release notes
 * (owner, 2026-10-11, translated: "why do I need what's new — I want to see
 * whether there is an update and when it was last checked, a small dialog").
 * The notes themselves were in the panel too until the same evening, wrapped
 * as raw markdown, and the owner found them unreadable: "keep it simple about
 * the version; whoever needs the release notes will click".
 *
 * Reading /v1/update never touches the network; *Check now* asks the daemon
 * to look (and, in the app, the app's own updater), as the menu's Check for
 * Updates does.
 */
import { useEffect, useRef, useState } from 'react'
import type { UpdateStatus } from '@/lib/api'
import { appUpdate, gapRechecking, knownLatest, newerVersion, offerFor, recheckOnOpen, useAppUpdate, useGapRecheck, v } from '@/lib/appupdate'
import { openExternal } from '@/lib/nudges'
import { checkByHand } from '@/lib/checkbanner'
import { fmtAgo } from '@/lib/format'
import { useNow } from '@/lib/useNow'
import { useAbove } from '@/lib/placeAbove'
import { upgradeCommands } from './AppUpdateNotice'
import { AppUpdateProgress, UpdateCommands } from './AppUpdateState'
import { CloseIcon } from './AppIcons'
import { extProps } from '@/lib/externalLinks'

/** The strip's label: `0.208.0` stays as it is; a build from source,
 *  `v0.208.0-42-g87817248a-dirty`, reads `0.208.0+` (the `+` says "past this
 *  release"). */
export function stripVersion(v: string): string {
  const m = /^v?(\d+\.\d+\.\d+)(.*)$/.exec(v)
  if (!m || !m[1]) return v
  return m[2] ? `${m[1]}+` : m[1]
}

export function VersionPanel({ shown, title, status, onStatus }: {
  /** The version on screen: the app's own, else the daemon's. */
  shown: string
  title: string
  status?: UpdateStatus
  onStatus: (s: UpdateStatus) => void
}) {
  const info = useAppUpdate()
  const [open, setOpen] = useState(false)
  const [checking, setChecking] = useState(false)
  const [error, setError] = useState('')
  const box = useRef<HTMLSpanElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  // Right above the version, moved in from the window's edge (lib/placeAbove).
  const place = useAbove(button, 320, open)
  const now = useNow(open ? 15_000 : 3_600_000)
  // The update card sits in the same corner; while this panel is open it says
  // the same thing with its own Update button, so the card steps aside
  // (owner, 2026-10-12: the two stacked on top of each other).
  useEffect(() => {
    const root = document.documentElement
    root.toggleAttribute('data-version-open', open)
    return () => root.removeAttribute('data-version-open')
  }, [open])
  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) setOpen(false) }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false) }
    window.addEventListener('mousedown', onDown, true)
    window.addEventListener('keydown', onKey, true)
    return () => { window.removeEventListener('mousedown', onDown, true); window.removeEventListener('keydown', onKey, true) }
  }, [open])

  const st = status
  // The release is out and its app update is not yet (latest.json comes
  // minutes after it): ask again on opening, and every few minutes while
  // that lasts (lib/appupdate, owner 2026-11-23).
  useGapRecheck(info, st)
  const opened = useRef({ info, st })
  opened.current = { info, st }
  useEffect(() => {
    if (open) recheckOnOpen(opened.current.info, opened.current.st)
  }, [open])
  const offer = offerFor(info, st, '')
  // The app's own updater can find a release before the daemon's check does
  // (that one runs every few hours): the panel then said *You're on the
  // latest version* over *Update to v… — Restart* (2026-12-23, a Windows
  // user). Either one finding a newer version makes it available.
  const daemonLatest = st?.latest ? v(st.latest) : undefined
  const appNext = (offer.kind === 'install' || offer.kind === 'progress' || offer.kind === 'installing') && newerVersion(offer.next, shown) ? offer.next : undefined
  const latest = appNext && !(daemonLatest && newerVersion(daemonLatest, appNext)) ? appNext : daemonLatest
  const available = Boolean(latest && newerVersion(latest, shown))
  const preparing = available && offer.kind === 'preparing'
  const commands = st ? upgradeCommands(st) : []
  // The app and the daemon behind it should run one version: the app replaces
  // its own daemon on launch (ADR-040). When they still differ, say so.
  const daemon = st?.current ? v(st.current) : undefined
  const apart = Boolean(info?.version && daemon && v(info.version) !== daemon)
  // Up to date: checks on, an answer in, nothing newer. Fresh: under 10 minutes
  // old, when a second check would only say the same.
  const upToDate = !available && st?.enabled !== false && Boolean(latest)
  const freshCheck = Boolean(st?.checked_at) && now - st!.checked_at! < 10 * 60_000
  const check = async () => {
    setChecking(true)
    setError('')
    try {
      // The answer is the banner's (lib/checkbanner): up to date, or the error with Retry.
      const s = await checkByHand()
      if (s) onStatus(s)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setChecking(false)
    }
  }

  return (
    <span ref={box} className="relative inline-flex">
      <button ref={button} type="button" data-version onClick={() => setOpen((o) => !o)} aria-expanded={open}
        className="flex items-center gap-1.5 text-fg-faint hover:text-accent" title={open ? undefined : [apart ? `The daemon runs ${daemon}` : available ? `Caprock ${latest} is available` : 'Version and updates', title].filter(Boolean).join('\n')}>
        {(available || apart) && <span aria-hidden data-version-apart={apart || undefined} className={`h-[6px] w-[6px] rounded-full ${apart ? 'bg-warn' : 'bg-accent'}`} />}
        {/* The strip shows the release part only: a build from source reads
          * `v0.208.0-42-g87817248a-dirty`, and since the version is a segment
          * of its own (2026-12-01) those 20 characters pushed the strip past
          * a 900px window. The panel and the hover keep the whole string. */}
        <span className="mono" data-version-short>{stripVersion(shown)}</span>
      </button>
      {open && (
        <div role="dialog" aria-label="Caprock version" data-version-panel style={place}
          className="app-fade-in z-40 grid gap-3 overflow-y-auto whitespace-normal rounded-[12px] border border-[var(--app-hairline-strong)] bg-panel p-4 text-[13.5px] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)]">
          <div className="flex items-center gap-2">
            <span className="mr-auto text-[16px] font-semibold">Caprock <span className="mono">{shown}</span></span>
            {available
              ? <span className="font-medium text-accent">{latest} is out</span>
              : st?.enabled === false
                ? <span className="text-fg-faint">checks are off</span>
                : null}
            {/* A close button too: clicking outside or Esc closed it, but
                nothing said so (owner, 2026-10-14). */}
            <button type="button" aria-label="Close" title="Close (Esc)" onClick={() => setOpen(false)}
              className="-mr-1.5 ml-1 self-center rounded-[6px] p-1 text-fg-faint hover:bg-panel-2 hover:text-fg">
              <CloseIcon size={14} />
            </button>
          </div>
          {/* Up to date says so in a sentence, not a small green tag beside
            * the title (owner, 2026-10-16: "still no clear message that it's
            * up to date, all good"). */}
          {upToDate
            ? <p data-up-to-date className="text-[15px] font-medium text-ok">✓ You’re on the latest version</p>
            : null}
          <p className="text-fg-muted" data-checked>
            {st?.enabled === false
              ? 'Release checks are off in Settings → Updates & privacy → Updates.'
              : st?.checked_at ? `Checked ${fmtAgo(st.checked_at, now)}` : 'Not checked yet'}
            {/* Checking again is the button used most; what is new is a link
              * here (owner, 2026-10-19: "Check again should be the main
              * button, I press it far more often than What's new"). */}
            {upToDate && freshCheck && (
              <>
                {' · '}
                <button type="button" data-whats-new onClick={() => openExternal('https://caprock.dev/changelog')} {...extProps()}
                  className="text-fg-muted underline decoration-dotted underline-offset-2 hover:text-accent">
                  What’s new in {shown}
                </button>
              </>
            )}
          </p>
          {apart && (
            <p data-apart className="rounded-[7px] border border-warn/40 bg-warn/10 px-2.5 py-2 text-[13px] text-fg">
              The app is <span className="mono">{v(info!.version)}</span>, its daemon <span className="mono">{daemon}</span>. Quit and reopen Caprock to update the daemon — sessions keep running.
            </p>
          )}
          {/* Between the release and its app update (latest.json is uploaded
            * minutes later): say so, and offer nothing older under the newer
            * version's name (owner, 2026-11-23). "Within 5 minutes" is
            * measured: .ai/21-app.md § Updates. */}
          {preparing && (
            <p data-preparing role="status" className="rounded-[7px] border border-[var(--app-hairline-strong)] bg-panel-2 px-2.5 py-2 text-[13px] text-fg">
              {gapRechecking(offer.latest)
                ? <><span className="mono">{offer.latest}</span> is being prepared — the app update is usually ready within half an hour of the release. Caprock keeps checking.</>
                : <><span className="mono">{offer.latest}</span>’s app update isn’t ready yet. Check now to look again.</>}
            </p>
          )}
          {/* The app checking, downloading or installing by itself: say
            * that, never the terminal commands (owner, 2026-11-23). */}
          {(offer.kind === 'checking' ? available : true) && <AppUpdateProgress offer={offer} />}
          {offer.kind === 'failed' && (
            <div data-update-failed className="grid gap-1">
              <p><span className="font-medium text-warn">The update did not install.</span> Caprock <span className="mono">{shown}</span> keeps running.</p>
              <p className="break-words text-[12.5px] text-fg-muted">{offer.error}</p>
              <button type="button" onClick={() => { setOpen(false); void appUpdate.install(knownLatest(st)) }}
                className="justify-self-start rounded-[7px] border border-accent/50 bg-accent/10 px-3 py-1 text-[13px] text-accent hover:bg-accent/20">
                Try again
              </button>
            </div>
          )}
          {available && offer.kind === 'install' && (
            <div className="grid gap-1">
              <button type="button" onClick={() => { setOpen(false); void appUpdate.install(knownLatest(st)) }}
                className="rounded-[7px] bg-accent px-3 py-1.5 text-center text-[14px] font-semibold text-panel hover:opacity-90">
                Update to {offer.next}
              </button>
              <p className="text-center text-[12px] text-fg-muted">Restarts the app · sessions keep running</p>
            </div>
          )}
          {/* Only where this install cannot replace itself, and as the other
            * way under a failed update. */}
          {available && offer.kind === 'commands' && <UpdateCommands commands={commands} />}
          {offer.kind === 'failed' && <UpdateCommands commands={commands} fallback />}
          {error && <p className="break-words text-warn">{error}</p>}
          {/* One button, the useful one (owner, 2026-10-16): an update to
            * install has its own above; otherwise, check (again). */}
          {available && (
            <button type="button" onClick={() => openExternal('https://caprock.dev/changelog')} className="justify-self-start text-fg-muted hover:text-accent" {...extProps()}>
              Release notes
            </button>
          )}
          {(!available || (preparing && !gapRechecking(offer.latest))) && (
            <div className="flex items-center gap-3">
              <button type="button" data-check-again onClick={() => void check()} disabled={checking || st?.enabled === false}
                className="rounded-[7px] border border-[var(--app-hairline-strong)] px-3 py-1.5 text-fg hover:border-accent disabled:opacity-50">
                {checking ? 'Checking…' : upToDate && freshCheck ? 'Check again' : 'Check now'}
              </button>
            </div>
          )}
        </div>
      )}
    </span>
  )
}
