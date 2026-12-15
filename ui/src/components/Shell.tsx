import { useState } from 'react'
import { UpdateCheckBanner } from './UpdateCheckBanner'
import { CloseButton, DialogBackdrop } from '@/components/Dialog'
import type { ReactNode } from 'react'
import { live as liveStore, useLiveLink } from '@/lib/live'
import { href, type Route } from '@/lib/router'
import { THEME_MODE_NAME, useThemeMode } from '@/lib/theme'
import { THEMES } from '@/lib/themes'
import { ThemeMenu } from './ThemePicker'
import { goHomeTop } from '@/lib/screenPlace'
import { api, isPairedDevice, type UpdateStatus } from '@/lib/api'
import {
  PLATFORMS,
  commandContradicts,
  guessPlatform,
  platformFromCommand,
  routeFromCommand,
  routesFor,
  savePlatform,
  savedPlatform,
  type Platform,
} from '@/lib/updatesteps'
import { useApi } from '@/lib/useApi'
import { PlanChip, usePlan } from '@/components/PlanPicker'
import { FeedbackButton } from '@/components/Feedback'
import { SettingsIcon } from '@/components/AppIcons'
import { BrainGlyph } from '@/components/BrainDrop'
import { screenName } from '@/lib/feedback'
import { ShareButton } from '@/components/Share'
import { SiteFooter } from '@/components/SiteFooter'
import { StarStrip } from '@/components/StarStrip'
import { ReadyServerStrip } from '@/components/ReadyServerOffer'
import { BrainCloudStrip } from '@/components/BrainCloudOffer'
import { OfferStrip } from '@/components/OfferStrip'
import { OtherAppsStrip } from '@/components/OtherApps'
import { SetupStrip } from '@/components/SetupStrip'
import { ShareMoment } from '@/components/Nudges'
import { openExternal, usePromptSync } from '@/lib/nudges'
import { CRASH_EMAIL } from '@/lib/crashreport'
import { Prose } from './Prose'
import { ConnectionState } from './ConnectionState'
import { PhoneBar } from './PhoneBar'
import { StaleUiPill } from './StaleUiPill'
import { GitHubStatusDot } from './GitHubOutage'
import { isAppMode } from '@/lib/appmode'
import { useNarrowScreen } from '@/lib/phone'
import { documentTitle, isHome, pageTitle, useDocumentTitle } from '@/lib/pagetitle'
import { BackHome } from './WhereAmI'
import { extTitle } from '@/lib/externalLinks'
import { useModules } from '@/lib/modules'

// No *new* marks in this row (owner, 2026-12-10, translated: "the NEW tags everywhere have to go, that's certain"): four of them made a first look read as thirteen products. `phase` stays for a word a screen may need again.
const NAV: { route: Route; label: string; phase?: string; icon?: ReactNode }[] = [
  // "Home", not "Now" (owner, 2026-10-14, translated: "'Now' as the name of
  // the main button is depressing — it's not clear that it's the main one,
  // and you're always trying to get back to the main one").
  { route: { name: 'now' }, label: 'Home' },
  // Every piece of work on its way to a release (.ai/04-ui.md § Work): second,
  // because it is what Home's Work strip opens and the page the owner asked
  // to see as a project manager. ⇧⌘W opens it.
  { route: { name: 'work' }, label: 'Work' },
  // Jarvis (.ai/04-ui.md § Jarvis) left this row on 2026-12-10 (owner,
  // translated: "Jarvis, just hide it for now"): ⇧⌘J and the palette still
  // open it, and its route stays.
  // Chats (ADR-071): conversations started to ask something, kept, counted
  // and searchable apart from the work sessions.
  { route: { name: 'chats' }, label: 'Chats' },
  // Talks (ADR-110): your agent and a person's agent, talking for you two.
  { route: { name: 'talks' }, label: 'Talks' },
  { route: { name: 'cost' }, label: 'Cost' },
  // 'History' read as a log of past sessions. The screen is the opposite: one
  // set of lifetime totals — every session, every day, what it all cost —
  // which is the most quotable number the product has and was hidden behind a
  // word that promised a list. The panel inside it already said 'Lifetime'.
  { route: { name: 'history' }, label: 'Lifetime' },
  // A card of one week, to post. Beside Lifetime because it answers the same
  // question for a shorter stretch, in a form made to leave the machine.
  { route: { name: 'week' }, label: 'Week' },
  // A repository's pull requests on their way to a release (owner,
  // 2026-10-15, translated: "Pipeline is part of the Dashboard, just a
  // separate page"). In the app it opens in place, in the Dashboard tab, as
  // Cost and Week do (owner, 2026-12-10); only once pinned with *Pin as tab*
  // does it lead to the Pipeline's own tab (AppShell).
  { route: { name: 'pipeline' }, label: 'Pipeline' },
  // "Memory" rather than "Answers": this screen and the handoff a new session
  // gets are the same thing — everything the agents said on this machine —
  // and nobody looking for the second would think to open the first.
  { route: { name: 'notes' }, label: 'Memory' },
  // Second Brain (ADR-063): what Memory holds, kept as a graph. Beside it,
  // because it is built from the same words.
  { route: { name: 'brain' }, label: '2nd Brain', icon: <BrainGlyph size={14} className="-mt-px" /> },
  { route: { name: 'tasks' }, label: 'Tasks' },
  // Caprock Mail left this row on 2026-12-10: it is an app of its own
  // (ADR-057), opened from Settings.
]
// The graph is deliberately not in NAV. Without a running orchestrator it can
// only draw session ids around a hub — topology, not work — which costs a
// permanent nav slot to say nothing. The route stays live at #/graph and Tasks
// links to it while an orchestration is actually running.

export function Shell({ route, children }: { route: Route; children: ReactNode }) {
  const link = useLiveLink()
  const [plan, savePlan] = usePlan()
  // The modules an admin key opens (ADR-076), after the fixed screens; none without one.
  const nav = [...NAV, ...useModules().map((m) => ({ route: { name: 'module', id: m.id } as Route, label: m.name, phase: undefined, icon: undefined }))]
  const active = (r: Route) => (r.name === 'module' ? route.name === 'module' && route.id === r.id : r.name === route.name) || (r.name === 'now' && route.name === 'session') || (r.name === 'chats' && (route.name === 'chat' || route.name === 'newChat')) || (r.name === 'talks' && route.name === 'talk')
  // Inside the desktop app the window already carries the link state, the
  // version and the theme (status strip, sidebar), and the website's footer
  // is the website's: a second set in the dashboard read as another app.
  const app = isAppMode()
  // Offer answers live on the daemon so the app and a browser tab agree.
  usePromptSync()
  // A session on a phone is the whole screen, as a conversation in a
  // messenger is: the header (two wrapped rows, a seventh of an iPhone),
  // the offers and the site footer are not drawn there. Its own header has
  // the way back to Now and the connection's state.
  const narrow = useNarrowScreen()
  // A chat is the same: a conversation, the whole screen (screens/Chat.tsx).
  const immersive = !app && narrow && (route.name === 'session' || route.name === 'chat' || route.name === 'newChat' || route.name === 'talk')
  // The phone home is an app's first screen: one compact bar, no offers and
  // no site footer (components/PhoneBar, PhoneHome). The Chats list is one
  // of its screens, a messenger's list, under the same bar.
  const phoneHome = !app && narrow && ((route.name === 'now' && !route.full) || route.name === 'chats' || route.name === 'talks')
  const home = isHome(route)
  const title = pageTitle(route)
  // The browser tab says it too ("Pipeline · caprock"); the app's window is not a tab.
  useDocumentTitle(documentTitle(route), !app)
  return (
    <div className="min-h-screen flex flex-col">
      {/* The answer to a check by hand; the app draws its own (AppShell). */}
      {!app && <UpdateCheckBanner />}
      {/* Wraps on a phone. One fixed-height row was 882px wide at 390, so
        * every screen on a paired phone scrolled sideways before it showed
        * anything. On a desktop it is still one row. */}
      {phoneHome && <PhoneBar link={link} heardAt={liveStore.heardAt} />}
      <header data-shell-header className={`${immersive || phoneHome ? 'hidden' : 'flex'} min-h-10 border-b border-border bg-panel flex-wrap items-center px-3 pb-1 pt-[max(0.25rem,env(safe-area-inset-top))] gap-x-4 gap-y-1 sticky top-0 z-10`}>
        {/* Where you are (.ai/04-ui.md § Where am I): off Home, the way back
          * first, where a back button is looked for; then the wordmark and
          * the page's name beside it. */}
        <span className="flex min-w-0 items-center gap-2">
          {!home && <BackHome />}
          <a href="#/" title="Home" className="flex items-center gap-2 text-fg no-underline hover:no-underline">
            <svg width="16" height="16" viewBox="0 0 32 32" aria-hidden><path d="M6 22 L16 8 L26 22 Z" fill="none" stroke="var(--color-accent)" strokeWidth="3" strokeLinejoin="round" /><rect x="6" y="22" width="20" height="3" fill="var(--color-accent)" /></svg>
            {/* Off Home the page's name takes the wordmark's place: the row
              * is one line at 1280px, and the tab's title keeps the product's
              * name ("Pipeline · caprock"). */}
            <span className={`font-medium tracking-wide text-[13px] ${home ? '' : 'sr-only'}`}>caprock</span>
          </a>
          {!home && <span data-page-title className="min-w-0 truncate text-[13px] font-semibold text-fg">{title}</span>}
        </span>
        {/* A filled pill for the current screen — the same control the agent
          * filter on Now uses, and it works for the same reason: a solid
          * accent block is read before any text is. The previous state was
          * `bg-panel-2` against the header's own `bg-panel`, a few percent of
          * lightness apart, with the label one step of grey brighter; on open
          * there was nothing saying which screen you were on. Inactive labels
          * move up to full `text-fg` too, since the row was uniformly dim. */}
        <nav className="inline-flex flex-wrap items-center gap-0.5 sm:ml-2 rounded-md bg-panel-2 p-0.5">
          {nav.map((n) => (
            <a key={n.label} href={href(n.route)}
              aria-current={active(n.route) ? 'page' : undefined}
              // Home where it already is: its top. Elsewhere each screen opens where it was left (lib/screenPlace.ts).
              title={n.route.name === 'now' ? 'Home: every session, live. Again: back to its top' : undefined}
              onClick={n.route.name === 'now' && route.name === 'now' ? (e) => { e.preventDefault(); goHomeTop() } : undefined}
              className={`whitespace-nowrap px-2.5 py-1 rounded-[5px] text-[12px] no-underline hover:no-underline transition-colors ${
                active(n.route)
                  ? 'bg-accent text-panel font-medium'
                  : 'text-fg hover:text-accent'
              }`}>
              {n.icon ? <span className="inline-flex items-center gap-1 align-middle">{n.icon}{n.label}</span> : n.label}
              {/* On the active tab's accent fill, faint ink vanished (owner, 2026-10-17):
                the tag takes the label's own ink there, on a chip of its own. */}
              {n.phase && <span data-nav-phase className={`ml-1 text-[9px] uppercase tracking-wider ${active(n.route) ? 'rounded-[3px] bg-panel/20 px-1 py-px font-semibold text-panel' : n.phase === 'new' ? 'text-accent font-semibold' : 'text-fg-faint'}`}>{n.phase}</span>}
            </a>
          ))}
        </nav>
        <div className="ml-auto flex flex-wrap items-center justify-end gap-x-3 gap-y-1 text-[11px] text-fg-muted">
          {/* The screen name rides along, so a report never has to answer
            * "where were you when this happened". */}
          {/* Beside feedback rather than buried in a panel on one screen: a
            * user asked where the button to share was, having been looking at
            * a control labelled "share these numbers" in 11px grey inside the
            * all-time panel. Available from every screen, at any time. */}
          <ShareButton />
          <FeedbackButton screen={screenName(route)} />
          {/* Live only with a round trip in the last 25 s; otherwise what is
            * being done about it (components/ConnectionState.tsx). */}
          {!app && <ConnectionState link={link} heardAt={liveStore.heardAt} onReconnect={() => liveStore.reconnectNow()} />}
          {/* Inside the app the status strip carries it (StatusStrip). */}
          {/* The browser's status bar is this header: the GitHub Status dot, opt-in. */}
          {!app && <span className="text-[12px] text-fg-muted"><GitHubStatusDot /></span>}
          {!app && <StaleUiPill />}
          {/* Setting the plan is a settings change: on the machine only (ADR-029). */}
          {!isPairedDevice() && <PlanChip plan={plan} onSave={savePlan} />}
          {!app && <ThemeToggle />}
          {!app && <VersionChip />}
          {/* A button with a gear, framed like Feedback beside it (owner,
            * 2026-10-12: "settings" in grey text was not noticeable). */}
          {/* Settings is not in the nav, so on its page this button is the one
            * item drawn as current: the same filled accent as a nav pill. */}
          <a href="#/settings" data-settings-button title="Settings"
            aria-current={route.name === 'settings' ? 'page' : undefined}
            className={`inline-flex h-[24px] items-center gap-1.5 rounded-[6px] border px-2 text-[12px] font-medium no-underline transition-colors motion-reduce:transition-none ${
              route.name === 'settings'
                ? 'border-accent bg-accent text-panel'
                : 'border-border-strong bg-panel-2/60 text-fg hover:border-accent/60 hover:text-accent'
            }`}>
            <SettingsIcon size={14} className={route.name === 'settings' ? 'text-panel' : 'text-fg-muted'} />
            <span>Settings</span>
          </a>
        </div>
      </header>
      <main className={`flex-1 p-3 max-w-[1600px] w-full mx-auto ${immersive ? 'pt-[env(safe-area-inset-top)]' : ''}`}>{children}</main>
      {/* The star strip sits above the footer, never over content; one offer
        * at a time (lib/nudges.ts), the share card's moment among them. */}
      {!immersive && !phoneHome && <SetupStrip app={app} />}
      {!immersive && !phoneHome && <ReadyServerStrip />}
      {!immersive && !phoneHome && <BrainCloudStrip />}
      {!immersive && !phoneHome && <OtherAppsStrip />}
      {!immersive && !phoneHome && <OfferStrip />}
      {!immersive && !phoneHome && <StarStrip app={app} />}
      {!immersive && !phoneHome && <ShareMoment />}
      {!app && !immersive && !phoneHome && <SiteFooter />}
    </div>
  )
}

/** Opens the theme picker: hover a palette to try it, click to keep it. */
function ThemeToggle() {
  const { mode } = useThemeMode()
  const light = THEMES.find((t) => t.id === mode)?.theme === 'light'
  return (
    <ThemeMenu label={`Theme: ${THEME_MODE_NAME[mode]}`} placement="down" className="text-fg-muted hover:text-fg inline-flex items-center">
      {light ? (
        // sun: a light palette is on
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M19.1 4.9l-1.4 1.4M6.3 17.7l-1.4 1.4" />
        </svg>
      ) : (
        // moon: a dark palette is on
        <svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
          <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
        </svg>
      )}
    </ThemeMenu>
  )
}

/**
 * The running version — and, in one click, how to move off it.
 *
 * This used to be a label: the version, and when a newer one existed, an
 * arrow to it. That answered "am I current?" and then stopped, which is the
 * half of the question nobody needs help with. The owner, on a machine with
 * a stale build, put it plainly: there is no clear update button that either
 * shows how to do it or does it.
 *
 * Doing it is not ours to do. Caprock is installed by Homebrew, `go install`
 * or a downloaded binary, and a daemon that overwrites its own executable —
 * unprompted, as root on some of those paths — is a far worse thing to own
 * than a stale version. So this shows the exact command for how *this* copy
 * was installed (the daemon already works that out) and copies it in one
 * click. One paste, and the shell does something the user can see.
 */
function VersionChip() {
  const st = useApi(() => api.status(), [], { live: false, intervalMs: 60000 })
  const upd = useApi(() => api.update().catch(() => undefined), [], { live: false, intervalMs: 60000 })
  const [open, setOpen] = useState(false)
  const [notes, setNotes] = useState(false)
  const version = st.data?.version
  if (!version) return null
  // A source build reports a `git describe` string or "dev"; showing that
  // verbatim in the header is noise, and it is never "out of date" anyway.
  const release = /^v?\d+\.\d+\.\d+$/.test(version)
  const newer = release && upd.data?.update_available ? upd.data.latest : undefined
  return (
    <>
      <button
        onClick={() => setOpen(true)}
        className={
          newer
            ? 'mono text-[11px] text-accent hover:text-accent-strong'
            : 'mono text-[11px] text-fg-faint hover:text-fg'
        }
        title={newer ? `${newer} is available — you are on ${version}` : 'version and updates'}
      >
        {newer ? `${version} → ${newer}` : release ? version : 'dev build'}
      </button>
      {/* "What's new" beside the version, always — not only on the day a
        * release lands. Someone who has just upgraded wants to read what they
        * got, and that is exactly the moment they go looking. It never opens
        * on its own: a modal that appears uninvited on a dashboard someone
        * keeps open all day is a tax, not a courtesy. */}
      {upd.data?.notes && (
        <button
          onClick={() => setNotes(true)}
          className="text-[11px] text-fg-faint hover:text-accent"
          title={`what changed in ${upd.data.notes_for ?? 'the latest release'}`}
        >
          what&apos;s new
        </button>
      )}
      {open && <UpdateDialog onClose={() => setOpen(false)} />}
      {notes && upd.data && <NotesDialog u={upd.data} onClose={() => setNotes(false)} />}
    </>
  )
}

/** Version, what is published, and the one command that closes the gap. */
/**
 * What changed in the published release, in the release's own words.
 *
 * The text comes from GitHub, in the same response that already tells us the
 * latest tag — so this costs no extra request and no further exposure, and it
 * is never fetched at all unless the user turned release checks on.
 *
 * It used to be shown as preformatted text, on the reasoning that a
 * local-first tool should not render remote markup. The caution was right and
 * the conclusion was wrong: what a reader got was `### Fixed` as a literal
 * heading and asterisks around every bold phrase, in a dialog whose only job
 * is to be read. See ReleaseNotes — it recognises the few shapes our own notes
 * use and builds elements from strings, so nothing remote can become markup.
 */
/** A half-written letter to the developer about a team. Opened in the user's mail app; nothing is sent from here. */
export const TEAM_RELEASE_MAIL =
  `mailto:${CRASH_EMAIL}?subject=${encodeURIComponent('Caprock Teams release question')}` +
  `&body=${encodeURIComponent('How many developers use coding agents:\nWhat we want to know:\n')}`

export function NotesDialog({ u, onClose }: { u: UpdateStatus; onClose: () => void }) {
  return (
    <DialogBackdrop onClose={onClose} className="fixed inset-0 z-30 bg-black/50 flex items-start justify-center pt-[10vh] px-4">
      <div
        className="w-full max-w-[620px] max-h-[76vh] flex flex-col border border-border-strong bg-panel rounded-[var(--radius-panel)] shadow-lg"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-label="What's new"
      >
        <div className="px-4 pt-3 pb-2 border-b border-border flex items-baseline gap-2">
          <span className="text-[15px] font-medium">What&apos;s new</span>
          {u.notes_for && <span className="mono text-[12px] text-accent">{u.notes_for}</span>}
          <CloseButton onClick={onClose} className="-my-1 ml-auto" />
        </div>
        <div className="overflow-y-auto px-4 py-3">
          <Prose text={u.notes ?? ''} />
        </div>
        <div className="border-t border-border px-4 py-2.5 flex items-baseline justify-between gap-3">
          {/* The changelog on the site, not the release on GitHub. Somebody
            * reading what they just upgraded into wants the list of releases
            * written for readers, not a tag page with build artefacts on it —
            * and sending a person to a repository to find out what changed in
            * a product they already paid for is an odd thing to do. */}
          <a
            href="https://caprock.dev/changelog"
            target="_blank" title={extTitle()}
            rel="noopener noreferrer"
            onClick={(e) => { e.preventDefault(); openExternal('https://caprock.dev/changelog') }}
            className="text-[12px] text-fg-faint no-underline hover:text-accent"
          >
            every release
          </a>
          <a
            href={TEAM_RELEASE_MAIL}
            data-team-mail
            title={extTitle()}
            onClick={(e) => { e.preventDefault(); openExternal(TEAM_RELEASE_MAIL) }}
            className="text-[12px] text-fg-faint no-underline hover:text-accent"
          >
            Agents in a team? Write to the developer
          </a>
        </div>
      </div>
    </DialogBackdrop>
  )
}

function UpdateDialog({ onClose }: { onClose: () => void }) {
  const st = useApi(() => api.status(), [], { live: false, intervalMs: 0 })
  const upd = useApi(() => api.update().catch(() => undefined), [], { live: false, intervalMs: 0 })
  const [checking, setChecking] = useState(false)
  const [fresh, setFresh] = useState<UpdateStatus | undefined>(undefined)
  const [copied, setCopied] = useState('')
  // The opening tab is a guess the user can overrule, and their choice sticks:
  // a person who runs Caprock on a Linux box from a Mac browser should not
  // re-pick Linux every time.
  const [platform, setPlatform] = useState<Platform>(
    () => savedPlatform() ?? guessPlatform(navigator.userAgent, (navigator as { userAgentData?: { platform?: string } }).userAgentData?.platform),
  )
  const [picked, setPicked] = useState(false)
  const u = fresh ?? upd.data
  const version = st.data?.version ?? ''
  const release = /^v?\d+\.\d+\.\d+$/.test(version)

  // The daemon read the binary's real path; the browser only guessed. When the
  // guess cannot be right — a `brew` command on a tab showing Scoop — the
  // daemon wins, unless the reader has deliberately picked a platform, in
  // which case they are looking up another machine and should be left alone.
  const contradicted = !picked && commandContradicts(u?.command, platform)
  const shown: Platform = contradicted
    ? (platformFromCommand(u?.command) ?? (platform === 'windows' ? 'macos' : platform))
    : platform
  const routes = routesFor(shown)
  // The daemon knows the binary's real path and derives a command from it, so
  // when it has an opinion the dialog opens on the way this copy was actually
  // installed rather than on whatever is first in the list.
  const guessed = routeFromCommand(u?.command, routes)
  const [routeLabel, setRouteLabel] = useState<string | undefined>(undefined)
  const route = routes.find((r) => r.label === routeLabel) ?? guessed ?? routes[0]

  const pick = (p: Platform) => {
    setPlatform(p)
    setPicked(true)
    savePlatform(p)
    // The chosen route belongs to the old platform's list; drop it so the new
    // tab opens on its own first route rather than falling through to one that
    // does not exist there.
    setRouteLabel(undefined)
  }

  const check = async () => {
    setChecking(true)
    try {
      setFresh(await api.checkUpdate())
    } catch {
      // A failed check is never fatal; the dialog keeps showing what it knew.
    } finally {
      setChecking(false)
    }
  }

  const copy = (cmd: string) => {
    void navigator.clipboard.writeText(cmd)
    setCopied(cmd)
    setTimeout(() => setCopied(''), 1600)
  }

  return (
    <DialogBackdrop onClose={onClose} className="fixed inset-0 z-30 bg-black/50 flex items-start justify-center pt-[10vh] px-4">
      <div
        className="w-full max-w-[560px] max-h-[80vh] overflow-y-auto border border-border-strong bg-panel rounded-[var(--radius-panel)] shadow-lg"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-label="Version and updates"
      >
        <div className="px-4 pt-3 pb-2 border-b border-border flex items-center">
          <span className="text-[15px] font-medium">Version</span>
          <CloseButton onClick={onClose} className="-my-1 ml-auto" />
        </div>
        <div className="p-4 grid gap-3.5">
          <div className="flex items-baseline gap-2 text-[13px]">
            <span className="text-fg-muted">running</span>
            <span className="mono text-fg">{release ? version : `${version} (local build)`}</span>
            {u?.update_available && <span className="mono text-accent">→ {u.latest} is out</span>}
          </div>

          {u?.enabled === false ? (
            <div className="text-[13px] text-fg-muted">
              Release checks are off, so this copy never asks GitHub what the latest version is. Turn them on in{' '}
              <a href="#/settings" onClick={onClose} className="text-accent no-underline hover:text-accent-strong">Settings</a>.
            </div>
          ) : !u?.update_available ? (
            <div className="text-[13px] text-fg-muted">
              {u?.latest ? `Up to date — ${u.latest} is the latest release.` : 'No newer release found.'}
            </div>
          ) : null}

          {/* The steps are shown whether or not an update is pending: someone
            * who opens this dialog wants to know how updating works, and
            * hiding the answer until the day a release lands means they read
            * it for the first time in a hurry. */}
          <div className="grid gap-2">
            <div className="flex items-center gap-1">
              {PLATFORMS.map((p) => (
                <button
                  key={p.id}
                  onClick={() => pick(p.id)}
                  className={`rounded-sm px-2.5 py-1 text-[12px] transition-colors ${
                    shown === p.id ? 'bg-accent text-panel font-medium' : 'text-fg-muted hover:text-fg'
                  }`}
                >
                  {p.label}
                </button>
              ))}
              {routes.length > 1 && (
                <span className="ml-auto flex items-center gap-1">
                  {routes.map((r) => (
                    <button
                      key={r.label}
                      onClick={() => setRouteLabel(r.label)}
                      className={`rounded-sm px-2 py-1 text-[12px] transition-colors ${
                        route.label === r.label ? 'text-accent' : 'text-fg-muted hover:text-fg'
                      }`}
                      title={r.label === guessed?.label ? 'how this copy appears to be installed' : undefined}
                    >
                      {r.label}
                      {r.label === guessed?.label ? ' ·' : ''}
                    </button>
                  ))}
                </span>
              )}
            </div>

            <ol className="grid gap-2.5">
              {route.steps.map((step, i) => (
                <li key={i} className="grid gap-1">
                  <div className="flex items-baseline gap-2">
                    <span className="mono text-[11px] text-fg-faint">{i + 1}</span>
                    {step.cmd ? (
                      <>
                        <code className="mono flex-1 truncate rounded-sm border border-border bg-bg px-2 py-1.5 text-[13px] text-fg">
                          {step.cmd}
                        </code>
                        <button
                          onClick={() => copy(step.cmd)}
                          className="shrink-0 rounded-md border border-accent/45 bg-accent/[0.08] px-2.5 py-1.5 text-[12px] text-accent hover:bg-accent/[0.16]"
                        >
                          {copied === step.cmd ? 'copied' : 'copy'}
                        </button>
                      </>
                    ) : (
                      <a
                        href={u?.url ?? 'https://github.com/dspv/caprock/releases/latest'}
                        target="_blank" title={extTitle()}
                        rel="noopener noreferrer"
                        className="flex-1 rounded-sm border border-border bg-bg px-2 py-1.5 text-[13px] text-accent no-underline hover:text-accent-strong"
                      >
                        Open the release page
                      </a>
                    )}
                  </div>
                  {/* The reason each step exists, and the part people skip a
                    * step without. At 11px in the faintest grey it was set
                    * like a caption — decoration you are meant to slide past —
                    * when it is the half of this dialog that explains why the
                    * update is three commands and not one. */}
                  <p className="pl-5 text-[12px] leading-relaxed text-fg-muted">{step.note}</p>
                </li>
              ))}
            </ol>
          </div>

          {/* Said once, plainly. Without it people look for the button that
            * does this for them and conclude it is hidden. */}
          <div className="text-[12px] leading-relaxed text-fg-muted border-t border-border pt-3">
            Caprock does not update itself: it would have to overwrite its own binary while running, and where a
            package manager owns that binary, replacing it behind their back breaks the next upgrade.
          </div>

          <div className="flex items-center gap-3">
            <button
              onClick={check}
              disabled={checking}
              className="rounded-md border border-border px-3 py-1.5 text-[13px] text-fg-muted hover:text-fg disabled:opacity-50"
            >
              {checking ? 'checking…' : 'check now'}
            </button>
            <a
              href={u?.url ?? 'https://github.com/dspv/caprock/releases/latest'}
              target="_blank" title={extTitle()}
              rel="noopener noreferrer"
              className="text-[12px] text-fg-faint no-underline hover:text-accent"
            >
              release notes
            </a>
          </div>
        </div>
      </div>
    </DialogBackdrop>
  )
}
