/**
 * The status strip along the bottom of the app (.ai/21-app.md § What the user
 * sees): service things only — the connection and the plan limits at the
 * left; at the right the load group (this computer, the agent in front,
 * Caprock itself), then the terminal in front, a mark while Caprock
 * keeps the computer awake, the update, the plan and the version. Read-only.
 * The plan limits show only while the sidebar is closed. The sidebar's
 * Today line carried them until 2026-12-01; now the inspector's Plan limits
 * rows do (one per subscription used this week), and nothing in the
 * sidebar replaced the line (owner, 2026-12-01).
 */
import { useState } from 'react'
import type { SessionSummary, Summary, UpdateStatus } from '@/lib/api'
import { useUpdateStatus } from './AppUpdateNotice'
import { live, useLiveLink } from '@/lib/live'
import type { PaneStatus } from './TerminalPane'
import { ConnectionState } from './ConnectionState'
import { AppUpdateNotice } from './AppUpdateNotice'
import { LiveSharePill } from './LiveShare'
import { StaleUiPill } from './StaleUiPill'
import { KeepAwakeIndicator } from './KeepAwake'
import { DbWorkIndicator } from './DbWork'
import { SessionLoad } from './ResourceMeter'
import { MemoryBar } from './MemoryBar'
import { CaprockFootprint } from './FootprintPanel'
import { isPairedDevice } from '@/lib/api'
import { useAppUpdate } from '@/lib/appupdate'
import { VersionPanel } from './VersionPanel'
import { GitHubStatusDot } from './GitHubOutage'
import { SetupChip } from './SetupStrip'

export function StatusStrip({ summary, pane, session, front, version, figures = true, sessions, onOpenSession }: {
  summary?: Summary
  pane?: PaneStatus
  /** The agent session in the focused pane, for its processes' load; absent for a shell or a file. */
  session?: SessionSummary
  /** The session whose tab is in front, shown or not: Free up memory never offers it. */
  front?: string
  version?: string
  /** The plan limits; false while the sidebar is open. */
  figures?: boolean
  /** Every session, for the resource popover's names; and how one's tab is brought forward. */
  sessions?: SessionSummary[]
  onOpenSession?: (id: string) => void
}) {
  const link = useLiveLink()
  // In the app, its own version: the one an update changes at once. The
  // daemon's follows within a minute of the move (AppShell asks again).
  const app = useAppUpdate()
  const polled = useUpdateStatus()
  const [checked, setStatus] = useState<UpdateStatus>()
  const status = checked ?? polled
  const shown = app?.version || version
  const five = figures ? summary?.rate_limits?.five_hour : undefined
  const seven = figures ? summary?.rate_limits?.seven_day : undefined
  // The front terminal's protocol and size are for debugging, not for
  // reading: "v2 · 167×36" beside the version was noise to the owner
  // (2026-10-09). They live in the version's tooltip.
  const term = pane ? `terminal protocol ${pane.protocol ?? 'unknown'} · ${pane.cols}×${pane.rows}` : ''
  const versionTitle = [
    app?.version && version && version !== app.version ? `The app ${app.version} · the daemon ${version}` : '',
    term,
  ].filter(Boolean).join('\n')
  return (
    <footer data-status-strip className="flex h-[26px] min-w-0 shrink-0 items-center gap-4 whitespace-nowrap border-t border-[var(--app-hairline)] bg-[var(--app-chrome-bg)] px-3 text-[11.5px] text-fg-muted">
      <span className="flex min-w-0 items-center gap-4 overflow-hidden">
        <ConnectionState link={link} heardAt={live.heardAt} onReconnect={() => live.reconnectNow()} />
        {five && <Limit label="5h" pct={five.used_percentage} />}
        {seven && <Limit label="7d" pct={seven.used_percentage} />}
      </span>
      {/* The load group (owner, 2026-11-30, translated: "it doesn't separate
        * visually at all"): one segment per subject — this computer, the
        * agent in front, Caprock itself — then the service marks, each
        * segment after the first behind a short hairline (tokens.css,
        * `[data-strip-seg]`). Labels muted, figures in the ink, tabular.
        * Narrower windows drop the least telling words first (§ Status strip
        * in 04-ui.md); the strip never wraps. Nothing here clips: the
        * service marks' popovers hang above it. The left side gives way
        * instead (min-w-0, clipped). */}
      <span data-strip-load className="ml-auto flex shrink-0 items-center gap-2.5">
        {/* The machine's memory, always: a Mac froze with agents holding
          * all of it while the strip said only the front agent's share. */}
        <MemoryBar owner={!isPairedDevice()} front={front} sessions={sessions} onOpenSession={onOpenSession} />
        {/* The session in front: its processes' CPU and memory only, beside
          * the machine's (owner, 2026-11-30: it sat alone at the left). Its
          * model, context, next-call price and cost, and today's spend, left
          * the strip (owner, 2026-10-23: the cockpit carries those). */}
        {session && <SessionLoad sessionId={session.session_id} sessions={sessions} onOpenSession={onOpenSession} />}
        {/* Caprock's own memory and disk, always: whether a slow machine
          * is Caprock is a question with or without a session in front. */}
        <CaprockFootprint owner={!isPairedDevice()} front={front} sessions={sessions} />
        <span data-strip-seg className="flex items-center gap-2.5">
          {pane && pane.status !== 'live' && (
            <span title="The terminal in front">{pane.status}</span>
          )}
          {/* Only while Watch GitHub Status is ticked and GitHub reports an incident. */}
          <GitHubStatusDot />
          {/* While a session is shared live by a link (ADR-131). */}
          <LiveSharePill />
          {/* The setup strip folded by its ×: "0 of 2", a click unfolds it. */}
          <SetupChip />
          {/* Compression's progress, the offer to pack and the pack's own bar
            * (ADR-093, amended 2026-11-07); absent with nothing to say. */}
          <DbWorkIndicator />
          {/* Only while the daemon holds the machine awake (ADR-049). */}
          <KeepAwakeIndicator />
          <StaleUiPill />
        </span>
        {/* The version and its update notice get their own segment, behind
          * the same hairline as the load groups (owner, 2026-12-01,
          * translated: "awake and the version should be split the same way"). */}
        <span data-strip-seg data-strip-version className="flex items-center gap-2.5">
          <AppUpdateNotice />
          {shown && <VersionPanel shown={shown} title={versionTitle} status={status} onStatus={setStatus} />}
        </span>
      </span>
    </footer>
  )
}

function Limit({ label, pct }: { label: string; pct: number }) {
  const v = Math.max(0, Math.min(100, pct))
  const tone = v >= 90 ? 'bg-danger' : v >= 70 ? 'bg-warn' : 'bg-fg-muted'
  return (
    <span className="inline-flex items-center gap-1.5" title={`Plan usage, ${label} window`}>
      {label}
      <span className="relative h-[4px] w-[38px] overflow-hidden rounded-full bg-[var(--app-hairline-strong)]">
        <span className={`absolute inset-y-0 left-0 rounded-full ${tone}`} style={{ width: `${v}%` }} />
      </span>
      {/* Rounded as Now and the menu bar round it (readWindow), so one figure never reads 41% here and 42% there. */}
      <span className="num text-fg">{Math.round(v)}%</span>
    </span>
  )
}

/** Model, how full the context is, what the next call costs, what the session has cost, and what its processes use. */
