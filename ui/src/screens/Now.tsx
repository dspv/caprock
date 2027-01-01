import { api, errText, isPairedDevice, type SessionSummary } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { isEmptySession } from '@/lib/emptySession'
import { navigate } from '@/lib/router'
import { live, useLiveAlerts } from '@/lib/live'
import { branchLabel, projectLabels, sessionHealth } from '@/lib/sessionLabels'
import { fmtAgo, fmtPct, fmtSpan, fmtTokens, fmtUSD, fmtWhen, shortId } from '@/lib/format'
import { contextSize } from '@/lib/gaps'
import { GapDash } from '@/components/GapMark'
import { costGap, sessionCost } from '@/lib/sessionCost'
import { foldChains } from '@/lib/chains'
import { ContinueSession } from '@/components/ContinueSession'
import { InterruptedBanner } from '@/components/Interrupted'
import { Badge, Empty, Panel, Skeleton, StaleNote, Stat } from '@/components/ui'
import { ProjectsPanel, AGENTS, agentName, type AgentFilter } from '@/components/Projects'
import { BrowserProjects } from '@/components/BrowserProjects'
import { AgentGlyph } from '@/components/AgentMarks'
import { ActivityFeed } from '@/components/ActivityFeed'
import { LifetimeStrip } from '@/components/Lifetime'
import { CacheStat } from '@/components/CacheStat'
import { TodayTrend } from '@/components/TodayTrend'
import { PlanLimitsPanel } from '@/components/PlanLimits'
import { AtAGlancePanel } from '@/components/AtAGlance'
import { BreakdownPanel } from '@/components/Breakdown'
import { PulsePanel } from '@/components/Pulse'
import { ReposPanel } from '@/components/ReposPanel'
import { CICDPanel } from '@/components/CICDPanel'
import { HooksBanner } from '@/components/HooksBanner'
import { Attention } from '@/components/Attention'
import { MachineSessionsPanel } from '@/components/MachineSessionsPanel'
import { SetupChecklistCompact } from '@/components/SetupChecklist'
import { readRole } from '@/components/Computers'
import { machinePageId } from '@/lib/machinepage'
import { findAttention } from '@/lib/attention'
import { UpdateBanner } from '@/components/UpdateBanner'
import { UnpricedNote } from '@/components/Unpriced'
import { SpawnDialog } from '@/components/SpawnDialog'
import { useCanControl } from '@/lib/useCanControl'
import { spawnableAgents } from '@/components/AgentPicker'
import { LastWord } from '@/components/LastWord'
import { usePlan } from '@/components/PlanPicker'
import { costBasis, costBasisLong, costLabel } from '@/components/CostBasis'
import { CostHeroSub } from '@/components/PlanAsk'
import { href } from '@/lib/router'
import { useContext, useEffect, useState } from 'react'
import { WorkHomeCard } from '@/components/WorkHomeCard'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { useNow, useNowFor } from '@/lib/useNow'
import { STALLED_TIP, stalledAge, stalledWord } from '@/lib/stalled'
import { startChat } from '@/lib/chats'
import { useAppActions } from '@/lib/setup'
import { rememberedQuickChoice } from '@/components/QuickChat'
import { agentsHere, NO_AGENT_HERE } from '@/components/AgentPicker'
import { LivePace, NOW_LIVE_MS } from '@/lib/refresh'
import { useNarrowScreen } from '@/lib/phone'
import { EndableRow, useEndedHere } from '@/components/PhoneEnd'
import { NeedChip, NeedMove } from '@/components/NeedChip'
import { isDone, needsYou, oldestFirst } from '@/lib/needs'
import { PlanShare } from '@/components/PlanShare'
import { sessionParts } from '@/lib/planShare'
import { CopySkipped, movedPct } from '@/components/MoveNotice'
import { FirstAgentHome, StartHereChecklist, useStartHere } from '@/components/StartHere'

/** How recently a session must have spoken to belong on the Now screen.
 *
 *  Two days rather than one: a session left overnight on Friday should still be
 *  there on Monday morning if its process is alive, and a day would drop it.
 *  Everything older is reachable through the Lifetime screen and the "show
 *  ended" toggle, which is where history belongs. */
export const NOW_WINDOW_MS = 2 * 24 * 60 * 60 * 1000

/** Whether an answer is still on its way — as opposed to having arrived empty.
 *
 *  Exported so the distinction is testable: conflating the two is what made a
 *  screen full of figures announce "nothing measured yet" for the second it
 *  took the first response to land. */
export function isLoading(data: unknown, error: unknown): boolean {
  return !data && !error
}

export function recentEnough(s: { last_event_at?: number | null }, now: number): boolean {
  // A row with no timestamp is shown rather than hidden: not knowing when
  // something happened is not evidence that it was long ago, and hiding a
  // live session is the worse mistake.
  if (!s.last_event_at) return true
  return now - s.last_event_at < NOW_WINDOW_MS
}

const PAGE = 200

/** A count, with thousands separators: "6,813". */
const fmtCount = (n: number) => Math.round(n).toLocaleString('en-US')

/**
 * `inApp`: shown in the desktop app's Dashboard tab, beside a sidebar that
 * already lists every project and its sessions. There the screen keeps its
 * figures — Today, plan limits, the pulse, all time, at a glance, the feed —
 * and leaves out the projects panel and the session cards, which repeated the
 * sidebar (tester, 2026-10-09). Hidden, not removed: the browser dashboard
 * and the phone still show both.
 */
export function NowScreen({ inApp = false }: { inApp?: boolean } = {}) {
  const [showEnded, setShowEnded] = useState(false)
  // In the app a Work row brings the session's tab forward (lib/pipelineHost).
  const workHost = useContext(PipelineHostContext)
  // Which agent this whole screen is about. It reaches every panel, so the
  // figure at the top and the rows underneath always answer the same question
  // — a filtered list beside an unfiltered total is how a reader ends up
  // quoting the wrong number.
  const [agent, setAgent] = useState<AgentFilter>('all')
  const [spawning, setSpawning] = useState(false)
  const canControl = useCanControl()
  const phone = useNarrowScreen()
  // Finding one ended session among hundreds (FB-035). The search goes to the
  // server, which also reads every prompt typed in a session — not only what
  // is on its card — and the list grows in pages rather than stopping at the
  // first 200 with the rest unreachable.
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [pageSize, setPageSize] = useState(PAGE)
  useEffect(() => {
    const t = window.setTimeout(() => { setQuery(search.trim()); setPageSize(PAGE) }, 250)
    return () => window.clearTimeout(t)
  }, [search])
  const sessions = useApi(
    // The work: chats are listed on their own screen (ADR-071).
    () => api.sessionsWithTotal(!showEnded, showEnded ? query : '', showEnded ? pageSize : 0, 'exclude'),
    [showEnded, query, pageSize],
    { intervalMs: 5000, liveMs: NOW_LIVE_MS },
  )
  const status = useApi(() => api.status(), [], { live: false, intervalMs: 30000 })
  // The last figures this browser kept show at once, marked, while today's are
  // read (lib/swr.ts): on a busy daemon the first answer can take seconds.
  const summary = useApi(() => api.summary('today', agent), [agent], { intervalMs: 5000, cache: `summary:today:${agent}`, liveMs: NOW_LIVE_MS })
  // All-time totals, for the one line that mentions the paid version. Slow
  // enough to be worth a long interval and cheap enough to share with the
  // strip below, which asks for the same thing.
  // The Today cells' 14-day trends, through the same agent filter. The past
  // days do not move, so a slow poll; today's point is drawn from the live
  // summary above, not from this.
  const trends = useApi(() => api.trends(agent), [agent], { live: false, intervalMs: 5 * 60000, cache: `trends:${agent}` })
  // An answer without a series (an older daemon, a stub) draws nothing rather than throwing.
  const trendData = Array.isArray(trends.data?.series) ? trends.data : undefined
  // The plan-window stop: what it has paused, and whether this install has
  // it — the free plan-limit row offers it only when it does not.
  const windowStop = useApi(() => api.windowStop(), [], { intervalMs: 15000, liveMs: NOW_LIVE_MS })
  const alerts = useLiveAlerts()
  const everySession = sessions.data?.items ?? []
  // How many the server holds, against how many it sent. The list is capped at
  // 200; past that the "Ended" label would otherwise count the page.
  const sessionTotal = sessions.data?.total ?? everySession.length
  // Sessions carry their own agent, so this needs no second request. An
  // empty session — no turn, no tokens, no title — is not a card (lib/emptySession.ts).
  const readable = everySession.filter((s) => !isEmptySession(s))
  const list = agent === 'all'
    ? readable
    : readable.filter((s) => (s.agent ?? 'claude') === agent)
  // Every second while something on the screen is under a minute old ("42s
  // ago"), else every 15 s: an idle Now redrew every card each second.
  const now = useNowFor(newestOf(list, alerts))
  // Only offer a filter for an agent this machine actually runs: a chip that
  // always finds nothing is a control that lies about what is here. The
  // session list cannot answer this on its own — it holds only live sessions
  // unless "show ended" is ticked, and an agent's history is usually all
  // ended. So each is detected where it exists: the daemon reports whether it
  // reads OpenCode at all, and whether a gemini binary is on PATH.
  // A filter chip is offered when there is something to filter — a session
  // from that agent — not when the machine merely could run one. Having the
  // gemini binary on PATH is what decides whether the New Session dialog
  // offers Gemini; it says nothing about whether any Gemini session exists,
  // and a first run showed `all · claude · gemini` above an empty screen with
  // nothing to sort.
  //
  // OpenCode and Codex are the exceptions, and for a reason rather than by
  // accident: their sessions are usually all ended and older than the visible
  // window, so the list genuinely cannot answer "is this agent here" — the
  // daemon reporting that it reads them at all is the honest test.
  const agentsHere = AGENTS.filter(
    (a) => a.key === 'all' || a.key === 'claude' ||
      (a.key === 'opencode' && !!status.data?.opencode) ||
      (a.key === 'codex' && !!status.data?.codex) ||
      (a.key === 'deepseek' && !!status.data?.deepseek) ||
      (a.key === 'antigravity' && !!status.data?.antigravity) ||
      (a.key === 'hermes' && !!status.data?.hermes) ||
      (a.key === 'cursor' && !!status.data?.cursor) ||
      (a.key === 'gemini' && everySession.some((s) => s.agent === 'gemini')),
  )
  const hasBoth = agentsHere.length > 2
  // A /clear or a fork is a new session id in the same conversation; its
  // earlier parts ride on the latest one instead of each being a card (FB-039).
  const { shown, earlier } = foldChains(list)
  // Needs you, oldest first, then the work in progress; a Done turn asks
  // nothing and goes below them, quieter (§ Needs you and Done).
  const needs = oldestFirst(shown.filter((s) => needsYou(s)))
  const busy = shown.filter((s) => s.activity.health === 'working' || s.activity.health === 'looping' || s.activity.health === 'error')
  const working = [...needs, ...busy]
  const done = shown.filter((s) => isDone(s) && recentEnough(s, now))
  // "Now" is a screen about now. A session that has not made a sound in two
  // days is history, whatever its status column says — and status alone is not
  // enough to tell them apart, because an observed agent's sessions are read
  // out of its own database and arrive already weeks old. Without this, opening
  // the screen after connecting OpenCode filled it with 97-day-old rows marked
  // idle, which is technically true and useless.
  //
  // Anything working shows regardless of age: a long-running agent that has
  // been quiet while it thinks is exactly what this screen is for.
  const rest = shown.filter((s) => !working.includes(s) && !done.includes(s) && s.status !== 'ended' && recentEnough(s, now))
  const ended = shown.filter((s) => s.status === 'ended')
  const [plan, savePlan] = usePlan()
  const attention = findAttention({ sessions: list, alerts, now, limits: summary.data?.rate_limits, windowStop: windowStop.data })
  // Defect: before any session exists the API returns Go zero values, so a new
  // user's first screen was a $0.00 hero, three zeroes, and a *warn*-toned
  // "Cache hit 0%" — the only coloured thing on the page was a warning about a
  // cache that had never been used. Nothing measured means no number to show.
  const measured = !!summary.data && summary.data.turns > 0
  // Not the same as "nothing measured", and saying so was a lie the first
  // screen told on every load: until the first response lands there is no
  // answer yet, and "nothing measured yet" is an answer. On a large database
  // the all-time query takes about half a second — long enough to read.
  const loading = isLoading(summary.data, summary.error)
  const ingestError = status.data?.ingest_error
  const move = status.data?.events_move
  // A newcomer who has not started an agent yet (components/StartHere.tsx):
  // Home leads with one box, and the figures, which have nothing to say yet,
  // wait for the first session. Anyone else: this screen as it always was.
  const startHere = useStartHere()
  const firstHome = startHere.home
  const appActions = useAppActions()
  const startFirst = async (prompt: string): Promise<boolean> => {
    if (inApp && appActions.startChatWith) return appActions.startChatWith(prompt)
    const id = await startChat(await quickChoiceHere(), prompt)
    navigate({ name: 'chat', id })
    return true
  }
  const inFolder = () => { if (inApp && appActions.newAgent) appActions.newAgent(); else setSpawning(true) }
  // Every section below refreshes on one shared tick, at most every
  // NOW_LIVE_MS (lib/refresh.ts): each used to ask on every live event.
  return (
    <LivePace.Provider value={NOW_LIVE_MS}>
    <div className="grid grid-cols-1 gap-3">
      {/* A dead tailer used to be a log line: the daemon reported healthy, the
        * status said "backfill done", and this screen told the user to start
        * `claude` and wait for sessions that could never arrive. */}
      {ingestError && (
        <div className="border border-danger/50 bg-danger/10 px-3 py-2 text-[12px] rounded-[var(--radius-panel)] flex items-center gap-3">
          <span className="text-danger font-medium">Ingest stopped</span>
          <span className="text-fg-muted">
            No new sessions are being captured. <span className="mono text-fg">{ingestError}</span> — check that
            <span className="mono text-fg"> ~/.claude</span> is readable, then restart with
            <span className="mono text-fg"> caprock down &amp;&amp; caprock up</span>.
          </span>
        </div>
      )}
      {move && (
        <div className="border border-border bg-panel px-3 py-2 text-[12px] rounded-[var(--radius-panel)] flex items-center gap-3">
          <span className="text-fg font-medium">Upgrading the database</span>
          <span className="text-fg-muted">
            Older history is moving in, newest first:{' '}
            <span className="num text-fg">{movedPct(move)}%</span>. Until it is
            done, older sessions and totals over them are incomplete. New work is recorded as usual.
          </span>
        </div>
      )}
      {/* Beside the move it came with; after it, Status keeps saying so. */}
      {move && status.data?.upgrade_copy_skipped && <CopySkipped skip={status.data.upgrade_copy_skipped} />}
      {firstHome && <FirstAgentHome onStart={startFirst} onFolder={inFolder} />}
      {/* Tablets and wider (#752). The phone keeps the Home it had in 0.134.0
        * (owner, 2026-10-19: the projects list there showed long-unused ones). */}
      {!inApp && !phone && <BrowserProjects />}
      {/* First on a phone: what someone opens Caprock there for. */}
      {phone && !inApp && <PhoneSessions sessions={[...working, ...done, ...rest]} now={now} canControl={canControl} />}
      {/* Installing hooks is done on the machine; on a phone the button would only answer 403.
        * Not while Claude Code itself is missing: Settings says how to install
        * it, and "hooks not installed" read as the thing to fix. */}
      {status.data?.hooks && status.data.claude_available && !isPairedDevice() && <HooksBanner missing={status.data?.hooks?.missing ?? []} settingsPath={status.data?.hooks?.settings_path ?? ''} partial={(status.data?.hooks?.installed?.length ?? 0) > 0} />}
      {/* Only sessions Caprock spawned end with the daemon; the ones the user
        * started themselves are untouched by an upgrade. */}
      <UpdateBanner plan={plan} onSave={savePlan} now={now} owned={list.filter((s) => s.owned && s.status !== 'ended' && !s.detached && !s.survives_restart).length} />
      <InterruptedBanner info={status.data?.interrupted} now={now} />
      <Attention items={attention} now={now} onDismiss={(id) => live.dismissAlert(id)} sessions={list} />
      {/* The sessions on the other computers this one reaches (ADR-067,
        * Phase 2), needing you first; nothing with none linked. */}
      <MachineSessionsPanel now={now} />
      {/* On a computer set to run agents for another, what it still needs
        * (ADR-099); nothing once it is ready, and nothing on any other. */}
      {!isPairedDevice() && !machinePageId() && readRole() === 'secondary' && <SetupChecklistCompact />}
      {/* The newcomer's checklist, after the first agent; the app keeps it in its sidebar. */}
      {!inApp && <StartHereChecklist variant="home" onAnother={() => setSpawning(true)} />}

      {!firstHome && (<>

      {/* Above Today because it is the wider frame Today sits inside: what all
        * of this has come to, before what happened in the last few hours. */}
      {/* items-stretch, not items-start: the two buttons are the same control
        * as the strip beside them and read as ragged when they are shorter.
        * Stretching makes their height follow the strip's rather than being a
        * second padding value kept in sync by hand. */}
      {/* Wraps on a phone: the buttons go under the strip rather than
        * squeezing it to a column of clipped figures. */}
      <div className="flex flex-wrap items-stretch gap-3">
        <div className="min-w-0 flex-1 basis-[320px]"><LifetimeStrip plan={plan} /></div>
        {/* Starting a session is the only thing on this screen that DOES
          * something, and it used to sit at the very bottom in 11px grey,
          * sharing a row with a checkbox and a "refreshed 3s ago" timestamp —
          * the last place anyone reading top-down would look. A user who had
          * moved onto Caprock full-time still could not find it. Top of the
          * screen, at the size of an action. */}
        {/* A paired device reads, unless the owner made it a controller
          * (ADR-034); then it starts sessions in known projects. A quick chat
          * picks its own folder, which a phone may not, so it stays here. */}
        {!isPairedDevice() && <QuickChatButton available={status.data?.claude_available} />}
        {canControl && (
          <NewSessionButton available={status.data ? spawnableAgents(status.data).length > 0 : undefined} onClick={() => setSpawning(true)} />
        )}
      </div>
      {/* A controller phone can also start work, not only sessions (WP-15):
        * clone, a new project, a worktree. A row of its own, thumb-sized. */}
      {canControl && isPairedDevice() && (
        <a
          href="#/start"
          className="flex min-h-12 items-center justify-center rounded-[var(--radius-panel)] border border-accent/60 bg-accent/15 px-3 text-center text-[15px] font-medium text-accent"
        >
          + Start work · clone, new project, worktree
        </a>
      )}

      {/* The share offer lives beside the figures it is about, in the ALL TIME
        * panel and the ShareMoment strip. It used to be a second banner here, which put
        * two invitations one above the other and made the screen read as a
        * page that wants something from you. */}

      <Panel
        fold="now.today"
        title="Today"
        center={
          hasBoth ? (
            /* Centred on the panel rather than tucked beside the pricing
              * note: this control governs every figure below it, and a
              * governing control belongs where the eye lands.
              *
              * Larger than the range buttons, with the selection as a filled
              * pill. At 11px in a bordered strip the active state was a
              * slightly lighter grey — a control whose state you have to
              * squint at is one people misread. */
            <span className="inline-flex items-center gap-0.5 rounded-md bg-panel-2 p-0.5">
              {agentsHere.map((a) => (
                <button
                  key={a.key}
                  onClick={() => setAgent(a.key)}
                  title={a.key === 'all' ? 'Every agent' : `Only ${a.label}`}
                  className={`px-2.5 py-1 text-[12px] mono rounded-[5px] transition-colors ${
                    agent === a.key
                      ? 'bg-accent text-panel font-medium'
                      : 'text-fg-muted hover:text-fg'
                  }`}
                >
                  {a.label}
                </button>
              ))}
            </span>
          ) : null
        }
        right={
          summary.stale ? (
            <StaleNote at={summary.cachedAt} now={now} />
          ) : summary.data ? (
            <span className="num">pricing {summary.data.pricing_version} · at API list price</span>
          ) : null
        }
      >
        {/* Cost leads and dominates. It sat fourth of six at the same size as
          * a turn counter, while the two tinted cells were cache hit (a
          * permanent ~99%) and burn (tinted whenever anything runs) — so
          * colour pointed away from the money. The rest are reference figures
          * and step down, which is what makes room for the headline. */}
        <div className="grid grid-cols-2 lg:grid-cols-[1.6fr_1fr_1fr_1fr_1fr] divide-x divide-border">
          {/* Each cell carries its last 14 days and one word against the
            * viewer's own median (lib/trend.ts): a number alone did not say
            * whether it was a normal day (owner, 2026-10-14). */}
          <Stat label={`${costLabel(plan)} today`} value={measured ? fmtUSD(summary.data?.cost_usd) : '—'} sub={<CostHeroSub plan={plan} onSave={savePlan} limits={summary.data?.rate_limits} measured={measured}
            basis={<span title={costBasisLong(plan)}>{measured ? costBasis(plan) : loading ? 'reading your figures…' : 'nothing measured yet'}</span>} />} tone="info" size="hero"
            trend={<TodayTrend metric="cost" trends={trendData} live={measured ? summary.data!.cost_usd : undefined} fmt={fmtUSD} label="Cost by this time of day" />} />
          {/* While the daemon has been up for less than the window, the rate
            * is arithmetic on a handful of seconds — correct, and alarming:
            * twenty seconds of a busy minute extrapolates to hundreds of
            * dollars an hour. Say it is still measuring instead. */}
          <Stat
            label="Burn now"
            value={measured && !summary.stale && !summary.data!.burn.filling ? `${fmtUSD(summary.data!.burn.usd_per_hour)}/h` : '—'}
            sub={
              !measured
                ? undefined
                : summary.stale
                  ? 'refreshing' // a rate is about now; a kept copy of one is not
                : summary.data!.burn.filling
                  ? `measuring — needs ${summary.data!.burn.window_min} minutes of running`
                  : `${fmtTokens(Math.round(summary.data!.burn.tokens_per_min))} tok/min · last ${summary.data!.burn.window_min}m`
            }
            trend={<TodayTrend metric="burn" trends={trendData} now={measured && !summary.stale && !summary.data!.burn.filling ? summary.data!.burn.usd_per_hour : undefined} fmt={fmtUSD} label="Each day's typical burn" />}
          />
          <Stat label="Sessions" value={measured ? summary.data!.sessions : '—'} sub={measured && !summary.stale ? `${summary.data!.active_sessions} active` : undefined} size="compact"
            trend={<TodayTrend metric="sessions" trends={trendData} live={measured ? summary.data!.sessions : undefined} fmt={fmtCount} label="Sessions by this time of day" />} />
          <Stat label="Turns" value={measured ? summary.data!.turns : '—'} sub={measured ? `${summary.data!.tool_calls} tool calls` : undefined} size="compact"
            trend={<TodayTrend metric="turns" trends={trendData} live={measured ? summary.data!.turns : undefined} fmt={fmtCount} label="Turns by this time of day" />} />
          {/* Cache hit is ~99% forever on Claude Code, so it is reassurance
            * rather than news: it keeps its place but not a colour, and only
            * speaks up when it drops far enough to mean something broke. */}
          {/* The warn tone fires below 90%, which is true of a zero — so an
            * untouched cache was styled as a fault on a brand-new install. */}
          {/* "Can I keep going" belongs beside "what is it costing me",
            * at the size of its neighbours — it had a full-width panel of its
            * own above this row, which made two stale percentages look like a
            * headline. */}
          <CacheStat hitRate={summary.data?.savings.hit_rate} cutPct={summary.data?.savings.cut_pct} measured={measured}
            trend={<TodayTrend metric="cache" trends={trendData} live={measured && summary.data!.savings ? summary.data!.savings.hit_rate * 100 : undefined} fmt={(n) => `${n.toFixed(1)}%`} label="Cache hit rate by this time of day" />} />
        </div>
        <UnpricedNote u={summary.data?.unpriced} background={summary.data?.background} className="mx-3 mb-2.5" />
      </Panel>

      {/* Directly under Today, full width: "can I keep going" is the question
        * that stops the work, and as one cell in the Today row it was the
        * smallest thing on the screen. Every window the product tracks, by
        * agent, as gauges with the reset counting down. */}
      <PlanLimitsPanel limits={summary.data?.rate_limits} codex={summary.data?.codex_rate_limits} now={now}
        seatLine={{ enrolled: !status.data || !!status.data.teams }} />

      {/* Work, as a strip above the pulse (.ai/04-ui.md § Work): the headline
        * and the first rows that need you or are working, with the way to
        * the page. Nothing until an agent is live; hidden, it asks nothing. */}
      <WorkHomeCard onOpenSession={workHost.onOpenSession} />

      {/* The shape of the work, above the detail of it: a glance says which
        * sessions are busy, which are grinding, and which have gone quiet. */}
      <PulsePanel sessions={list} now={now} />

      {/* The repositories the sessions work in, under the sessions themselves:
        * commits, lines and what is not committed, read locally, and the
        * GitHub figures the deck already read. Folded, it asks nothing. */}
      <ReposPanel />

      {/* CI/CD beside the repositories: Actions minutes, CI time, red and stuck
        * runs, GitHub's status, the newest release, and what each pull request
        * cost the agents and who opened it. Folded, it asks nothing. */}
      <CICDPanel sessions={everySession} />

      {/* The all-time figures as pictures: donuts with the share printed
        * big, and the agents drawn as the Week card's characters. Collapsible,
        * with a Numbers view that is also the charts' text alternative. Above
        * the exact table since 2026-10-11: the owner reads the pictures first
        * and opens the numbers after. */}
      <AtAGlancePanel />

      {/* Under the pulse and the pictures, not at the bottom of the screen.
        *
        * It was last, below the activity feed and the project list, and the
        * feed is tall — so the most legible thing on this screen was the thing
        * you had to scroll to find. It reads as a continuation of the pulse:
        * that shows the shape of the work, this shows what the work was.
        *
        * It was moved out of the all-time line at the top for a reason that
        * still holds — expanded up there it pushed Today and the pulse below
        * the fold — so it goes under the pulse rather than above it. */}
      <BreakdownPanel />

      {/* What is happening (left) beside what it costs (right). */}
      <div className={`grid gap-3 ${inApp ? '' : 'lg:grid-cols-2'}`}>
        <ActivityFeed
          sessions={list}
          now={now}
          emptyHint={
            agent === 'all' ? undefined : (
              <>
                Nothing from {agentName(agent)} yet.
              </>
            )
          }
        />
        {!inApp && <ProjectsPanel sessions={list} agent={agent} />}
      </div>
      </>)}

      {sessions.error && !sessions.data && (
        <Empty title="Cannot reach the daemon">{sessions.error.message} — is <span className="mono">caprock up</span> running?</Empty>
      )}
      {!sessions.data && !sessions.error && <Skeleton rows={4} className="border border-border rounded-[var(--radius-panel)] bg-panel" />}
      {sessions.data && list.length === 0 && !firstHome && (
        agent === 'all' ? (
          <Empty title="No sessions yet">Start <span className="mono">claude</span> in any terminal — it will show up here within seconds.</Empty>
        ) : (
          /* Under a filter this is not "nothing has ever run" but "nothing
           * from this agent, in this window" — and telling a reader to start
           * `claude` when they filtered for OpenCode is advice for the wrong
           * program. */
          <Empty title={`No ${agentName(agent)} sessions here`}>
            Nothing from this agent in the current view. Switch to{' '}
            <button className="link underline" onClick={() => setAgent('all')}>all</button>{' '}
            to see everything.
          </Empty>
        )
      )}

      {/* One grid, not three.
        *
        * Each state used to open its own section with its own grid, so on a
        * machine running one busy session and one idle one — the ordinary
        * case — "Active · 1" took a third of a row and left the rest empty,
        * then "Idle · 1" did it again below. Two cards, three columns, and a
        * screen of dead space between them and the panels above.
        *
        * The cards now flow through a single grid in the same order, with the
        * state label riding on the first card of each run. Grouping survives —
        * it just stops reserving a row per group. */}
      {!inApp && !(firstHome && list.length === 0) && (<>
      <SessionGrid
        groups={[
          { label: 'Needs you', items: needs },
          { label: 'Active', items: busy },
          { label: 'Done · nothing needed', items: done, dim: true },
          { label: 'Idle', items: rest, dim: true },
          ...(showEnded
            ? [{
                label: 'Ended',
                items: ended,
                dim: true,
                // The cap applies to the whole list, and the ended sessions are
                // what fills it — the live ones are a handful.
                total: sessionTotal - working.length - done.length - rest.length,
              }]
            : []),
        ]}
        earlier={earlier}
        now={now}
      />
      <div className="flex items-center gap-3 text-[11px] text-fg-faint px-0.5">
        <label className="inline-flex items-center gap-1.5 cursor-pointer select-none">
          <input type="checkbox" className="accent-[var(--color-accent)]" checked={showEnded} onChange={(e) => setShowEnded(e.target.checked)} />
          show ended sessions
        </label>
        {showEnded && (
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="find a session: what it was about, a prompt, a project…"
            className="w-[min(28rem,100%)] bg-panel border border-border rounded-sm px-2 py-0.5 text-[12px] text-fg placeholder:text-fg-faint"
          />
        )}
        {showEnded && query && <span className="num">{sessionTotal} matching</span>}
        {showEnded && everySession.length < sessionTotal && (
          <button className="link text-[11px]" onClick={() => setPageSize((n) => n + PAGE)}>
            show {Math.min(PAGE, sessionTotal - everySession.length)} more
          </button>
        )}
        {sessions.loadedAt > 0 && <RefreshedAgo at={sessions.loadedAt} />}
      </div>
      </>)}
      {spawning && (
        <SpawnDialog
          available={status.data?.claude_available ?? false}
          geminiAvailable={status.data?.gemini_available ?? false}
          agents={status.data ? spawnableAgents(status.data) : undefined}
          onClose={() => { setSpawning(false); sessions.refresh() }}
        />
      )}
    </div>
    </LivePace.Provider>
  )
}

/** What a chat started from Home runs on: the last choice, or an agent this
 *  computer has. With an empty list it was Claude Code whether or not it was
 *  installed, and a computer with Codex alone read `exec: "claude":
 *  executable file not found` (2026-12-26). */
async function quickChoiceHere() {
  const agents = await agentsHere()
  if (agents?.length === 0) throw new Error(NO_AGENT_HERE)
  return rememberedQuickChoice(agents ?? [])
}

/**
 * Ask something, without first answering where.
 *
 * "New session" demands an absolute path to a repository, which is the right
 * question for work and a wall for "look this up for me" — the way at least
 * one user spends much of his time in Claude. This starts a session Caprock
 * has found a home for, in the data directory, on the default model; the model
 * can still be changed inside the session afterwards.
 */
function QuickChatButton({ available }: { available: boolean | undefined }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const app = useAppActions()
  if (available === false) return null
  // A chat (ADR-071): on the vendor and model picked last, opened as a
  // conversation on the Chats screen, not in a terminal. In the app it is the
  // sidebar's Quick chat, which starts on the computer the last agent was
  // started on: this one started here even when the user works on a linked
  // computer (a user's report, 2026-12-23).
  const start = async () => {
    if (app.quickChat) { app.quickChat(); return }
    setBusy(true); setError('')
    try {
      const id = await startChat(await quickChoiceHere())
      navigate({ name: 'chat', id })
    } catch (e) {
      setError(errText(e))
    } finally { setBusy(false) }
  }
  return (
    <>
      {/* No wrapper div around the button.
        *
        * It sat in a `shrink-0` div beside a bare `+ New session` button, so
        * the two were different boxes in the same flex row and did not line
        * up. The error, which is the only reason a wrapper existed, is
        * positioned absolutely instead — it appears rarely and must not
        * change the height of the row when it does. */}
      <button
        onClick={start}
        disabled={busy}
        title="start a session without picking a folder"
        className="relative flex shrink-0 items-center rounded-[var(--radius-panel)] border border-accent/35 px-3 text-[13px] leading-5 text-fg-muted hover:text-fg hover:border-accent/60 disabled:opacity-50"
      >
        {busy ? 'starting…' : 'Quick chat'}
        {error && (
          <span className="absolute right-0 top-full mt-1 block max-w-[220px] text-right text-[11px] text-danger">
            {error}
          </span>
        )}
      </button>
    </>
  )
}

/**
 * The one control on this screen that starts something.
 *
 * It is shown even when `claude` is missing rather than hidden: the dialog
 * explaining why spawning is unavailable was only reachable from this button,
 * so hiding it hid the explanation too.
 */
function NewSessionButton({ available, onClick }: { available: boolean | undefined; onClick: () => void }) {
  const missing = available === false
  return (
    <button
      onClick={onClick}
      title={missing ? 'no coding agent was found on this machine — click for details' : 'start a session Caprock owns'}
      className={`flex shrink-0 items-center rounded-[var(--radius-panel)] border px-3 text-[13px] leading-5 font-medium transition-colors ${
        missing
          ? 'border-border text-fg-faint hover:text-fg-muted'
          : 'border-accent/60 bg-accent/15 text-accent hover:bg-accent/25'
      }`}
    >
      + New session{missing ? ' (no agent found)' : ''}
    </button>
  )
}

/**
 * A phone's way into its sessions: the running ones, at the top of Now, one
 * tap each into the session's chat.
 *
 * On a phone the session cards come last, under Today, the pulse, the
 * pictures and the feed — eight panels of scrolling — and someone who opened
 * Caprock on an iPhone to talk to a session did not find one (owner's report,
 * 2026-10-11). These rows are only the way in; the cards below still carry
 * the figures. A session Caprock did not start says it can only be read, so
 * the missing field is not a surprise on the other side of the tap. A live
 * row's ⋯ (or a swipe left) ends it, or says why it cannot be ended here
 * (components/PhoneEnd).
 */
/** The newest moment the screen shows, unix ms: what decides its clock's pace. */
export function newestOf(list: SessionSummary[], alerts: { ts?: string }[]): number {
  let at = 0
  for (const s of list) at = Math.max(at, s.worked_at || 0, s.last_event_at || 0)
  for (const a of alerts) { const t = a.ts ? Date.parse(a.ts) : NaN; if (Number.isFinite(t)) at = Math.max(at, t) }
  return at
}

/** "refreshed 5s ago": its own clock, so its ticking redraws this line and nothing else. */
function RefreshedAgo({ at }: { at: number }) {
  const now = useNow(5000)
  return <span className="num ml-auto">refreshed {fmtAgo(at, now)}</span>
}

function PhoneSessions({ sessions, now, canControl }: { sessions: SessionSummary[]; now: number; canControl: boolean }) {
  // A row ended from here stays, *ended*, rather than vanishing on the next
  // read (this list holds live sessions only): the tap is seen to have worked.
  const ended = useEndedHere()
  const [kept, setKept] = useState<SessionSummary[]>([])
  const rows = [...sessions, ...kept.filter((k) => !sessions.some((s) => s.session_id === k.session_id))].map(ended.view)
  if (rows.length === 0) return null
  const labels = projectLabels(rows)
  return (
    <section aria-label="Running sessions" className="grid gap-1.5">
      <div className="px-0.5 text-[11px] uppercase tracking-[0.08em] text-fg-faint">Sessions · tap to chat</div>
      <ul className="grid overflow-hidden rounded-[var(--radius-panel)] border border-border bg-panel">
        {rows.map((s) => {
          const waiting = needsYou(s)
          const typable = s.owned && s.status !== 'ended' && !s.detached
          // Go's zero time is what a session with no event yet reports.
          const at = [s.activity.at, s.last_event_at, s.started_at].find((t) => t && !String(t).startsWith('0001-'))
          const title = labels.get(s.session_id) || s.project || 'unknown project'
          // A turn with no reply for STALL_MS: the amber dot and *no reply 2h* where the badge was (lib/stalled.ts).
          const stall = stalledAge(s, now)
          return (
            <EndableRow key={s.session_id} s={s} title={title} canControl={canControl}
              onEnded={() => { ended.mark(s.session_id); setKept((k) => [...k.filter((x) => x.session_id !== s.session_id), s]) }}>
              <a
                href={href({ name: 'session', id: s.session_id, tab: 'chat' })}
                className={`flex min-h-14 items-center gap-3 px-3 py-2 text-fg no-underline hover:no-underline active:bg-panel-2 ${waiting ? 'bg-warn/10' : ''}`}
              >
                <span className="min-w-0 flex-1">
                  <span className="flex min-w-0 items-baseline gap-2">
                    <span className="truncate text-[15px] font-medium">{title}</span>
                    {s.agent && s.agent !== 'claude' && <AgentGlyph agent={s.agent} />}
                    {!typable && s.status !== 'ended' && <span className="shrink-0 text-[11px] text-fg-faint">read only</span>}
                  </span>
                  <span className={`flex min-w-0 items-center gap-1.5 truncate text-[13px] ${waiting ? 'text-warn' : 'text-fg-muted'}`}>
                    {waiting || isDone(s) ? <NeedChip need={s.activity.need} small /> : null}
                    <span className="min-w-0 truncate">{waiting ? (s.activity.need ? '' : 'waiting for you') : s.description || s.activity.phrase}</span>
                    {at && <span className="ml-2 text-[11px] text-fg-faint num">{fmtAgo(at, now)}</span>}
                  </span>
                </span>
                {stall !== null ? (
                  <span data-stalled title={STALLED_TIP} className="inline-flex shrink-0 items-center gap-1.5 text-[12px] text-warn">
                    <span data-stalled-dot aria-hidden="true" className="h-2 w-2 rounded-full bg-warn" />
                    {stalledWord(stall)}
                  </span>
                ) : <Badge health={sessionHealth(s)} />}
                {/* A live row has its ⋯ (End) where the chevron was. */}
                {s.status === 'ended' && <span aria-hidden className="text-[18px] text-fg-faint">›</span>}
              </a>
            </EndableRow>
          )
        })}
      </ul>
    </section>
  )
}

/**
 * Every session as a full-width row, grouped without a row per group.
 *
 * Tiles three to a viewport made the figures small enough to be reference
 * material — you read the project name and moved on. A session is the unit
 * this screen is about, so it gets the width: the numbers come up to the size
 * of the ones in Today, and the narration sits beside them instead of above a
 * cramped four-column strip.
 *
 * The group label is drawn above the row that starts each run rather than
 * above the run itself, and absolutely positioned so it costs no height.
 */
function SessionGrid({
  groups,
  earlier,
  now,
}: {
  groups: { label: string; items: SessionSummary[]; dim?: boolean; total?: number }[]
  earlier?: Map<string, SessionSummary[]>
  now: number
}) {
  // Two folders with one name ("caprock" in ~/dev and in ~/Downloads) read as
  // one project counted twice; each gets the path suffix that tells it apart.
  const labels = projectLabels(groups.flatMap((g) => g.items))
  const cells = groups.flatMap((g) =>
    g.items.map((s, i) => ({
      s,
      dim: g.dim,
      // Only the first card of a run is labelled; the count goes with it so
      // "Active · 3" still reads as a count rather than a repeated tag.
      //
      // When the server had more than it sent, the label says so. The list is
      // capped at 200, and "Ended · 200" beside a lifetime strip reading 431
      // sessions is a number that looks authoritative and counts the page.
      label:
        i === 0
          ? g.total && g.total > g.items.length
            ? `${g.label} · ${g.items.length} of ${g.total}`
            : `${g.label} · ${g.items.length}`
          : null,
    })),
  )
  if (cells.length === 0) return null
  return (
    <div data-testid="session-grid" className="mt-3 grid grid-cols-1 gap-2 gap-y-6">
      {cells.map(({ s, dim, label }) => (
        <div key={s.session_id} className={`relative ${dim ? 'opacity-80' : ''}`}>
          {label && (
            <div className="absolute -top-4 left-0.5 text-[11px] uppercase tracking-[0.08em] text-fg-faint">
              {label}
            </div>
          )}
          <SessionCard s={s} now={now} earlier={earlier?.get(s.session_id)} projectLabel={labels.get(s.session_id)} />
        </div>
      ))}
    </div>
  )
}

export function SessionCard({ s, now, earlier, projectLabel }: { s: SessionSummary; now: number; earlier?: SessionSummary[]; projectLabel?: string }) {
  const ctx = s.context
  const ctxTone = ctx ? (ctx.pct >= 85 ? 'danger' : ctx.pct >= 60 ? 'warn' : undefined) : undefined
  const [asking, setAsking] = useState(false)
  // A session waiting on you is the one case where the terminal is the only
  // place the answer lives — and the text is already here.
  const waiting = s.activity?.health === 'waiting-on-you'
  const need = s.status !== 'ended' && (waiting || s.activity?.health === 'done') ? s.activity.need : undefined
  const cost = sessionCost(s.stats, s.model, s.gaps?.cost)
  return (
    <a href={href({ name: 'session', id: s.session_id })} className="block border border-border bg-panel rounded-[var(--radius-panel)] hover:border-border-strong no-underline hover:no-underline text-fg">
      <div className="px-3 pt-2 pb-1 flex items-center gap-2">
        <span className="font-medium truncate text-[15px]" title={s.repo_root || s.cwd}>{projectLabel || s.project || 'unknown project'}</span>
        <span className="mono text-[11px] text-fg-faint">{shortId(s.session_id)}</span>
        {s.agent && s.agent !== 'claude' && <AgentGlyph agent={s.agent} />}
        {branchLabel(s.git_branch) && <span className="mono text-[11px] text-fg-muted truncate">{branchLabel(s.git_branch)}</span>}
        <span className="ml-auto flex items-center gap-2">
          {need && <NeedChip need={need} small />}
          <NeedMove s={s} />
          {waiting && (
            <button
              className="text-[11px] border border-warn/50 text-warn bg-warn/10 px-1.5 py-0.5 rounded-sm hover:bg-warn/20"
              onClick={(e) => {
                e.preventDefault()
                setAsking(true)
              }}
            >
              what did it ask?
            </button>
          )}
          {/* 1-click terminal: a session Caprock holds opens straight in its
            * terminal, rather than in the timeline with the terminal a tab
            * away. Only Caprock's own — rule 7 — and only while it runs here. */}
          {s.owned && s.status !== 'ended' && !s.detached && (
            <button
              title="Open its terminal"
              className="mono text-[11px] text-fg-faint hover:text-accent border border-border hover:border-accent rounded-sm px-1.5 py-0.5"
              onClick={(e) => {
                e.preventDefault()
                e.stopPropagation()
                navigate({ name: 'session', id: s.session_id, tab: 'terminal' })
              }}
            >
              &gt;_
            </button>
          )}
          <Badge health={sessionHealth(s)} />
        </span>
      </div>
      {asking && <LastWord session={s} now={now} onClose={() => setAsking(false)} />}
      {/* What the session was about. Without it a list of ended sessions is a
        * list of identical rows — same project, a short id, "ended" (FB-035).
        * A title is the agent's own name and reads as one; a first prompt is
        * a quotation and is shown as one. */}
      {s.description && (
        <div
          className={`px-3 pb-0.5 text-[14px] truncate ${s.description_source !== 'prompt' ? 'text-fg font-medium' : 'text-fg'}`}
          title={s.description_source !== 'prompt' ? s.description : `first prompt: ${s.description}`}
        >
          {s.description_source !== 'prompt' ? s.description : `“${s.description}”`}
        </div>
      )}
      {s.status === 'ended' ? (
        // An ended session is not "waiting at the prompt", whatever its last
        // narrated state was — that line read as live on a card for a session
        // that stopped weeks ago. When it ended, and whether it can go on.
        <div className="px-3 pb-2 text-[13px] flex items-center gap-2 min-w-0" title={s.activity.phrase}>
          {/* When it was worked in, not when it was closed: a restart closes
            every session at the same minute (FB-037). */}
          <span className="text-fg-muted shrink-0">worked</span>
          <span className="text-fg-faint num text-[11px] shrink-0" title={`ended ${fmtWhen(s.last_event_at, now)}`}>
            {fmtSpan(s.started_at, s.worked_at || s.last_event_at, now)} · {fmtAgo(s.worked_at || s.last_event_at, now)}
          </span>
          {s.resume && (
            <span className="ml-auto min-w-0" onClick={(e) => { e.preventDefault(); e.stopPropagation() }}>
              <ContinueSession sessionID={s.session_id} cwd={s.cwd} live={false} resume={s.resume} compact />
            </span>
          )}
        </div>
      ) : (
        <div className="px-3 pb-2 text-[13px] truncate" title={need?.text || s.activity.phrase}>
          {/* A turn that ended says the line it ended on — the question, or
            * the last thing it reported — rather than "waiting for you". */}
          {need?.text
            ? <span className="italic text-fg-muted">“{need.text}”</span>
            : <span className={s.activity.health === 'working' ? 'text-fg' : 'text-fg-muted'}>{s.activity.phrase}</span>}
          <span className="text-fg-faint num text-[11px] ml-2">{fmtAgo(s.activity.at || s.last_event_at, now)}</span>
        </div>
      )}
      {earlier && earlier.length > 0 && <EarlierParts parts={earlier} now={now} />}
      {s.activity.plan && s.activity.plan.total > 0 && (
        <div className="px-3 pb-2 flex items-center gap-2 text-[11px] text-fg-muted">
          <div className="h-1 flex-1 bg-panel-2 rounded-sm overflow-hidden"><div className="h-full bg-accent" style={{ width: `${Math.min(100, Math.max(0, (100 * s.activity.plan.done) / s.activity.plan.total))}%` }} /></div>
          <span className="num">{s.activity.plan.done}/{s.activity.plan.total}</span>
          {s.activity.plan.next && <span className="truncate max-w-[50%]">→ {s.activity.plan.next}</span>}
        </div>
      )}
      {/* Default size, not compact. Across a full row there is space for the
        * figures to be read rather than referred to, and a session's own cost
        * is the number this screen exists to surface. Cost keeps the accent so
        * the money is still what the eye lands on first. */}
      {/* data-session-figures: one session's own figures, where $0.00 can be
        * true (scripts/shots.py tells it from a screen still loading). */}
      <div data-session-figures className="grid grid-cols-2 sm:grid-cols-4 divide-x divide-border border-t border-border">
        <Stat label="Cost" data="session-cost" value={cost.state === 'unknown' && costGap(s) ? <GapDash why={costGap(s)!} /> : cost.value} trend={<PlanShare parts={sessionParts(s)} className="mt-0.5" />}
          sub={cost.note
            ? <span title={cost.title}>{cost.state === 'unknown' ? `${cost.note} · ${s.model || '—'}` : `${s.model || '—'} · ${cost.note}`}</span>
            : s.model || '—'} tone="info" />
        <Stat label="Tokens" value={s.gaps?.tokens ? <GapDash why={s.gaps.tokens} /> : fmtTokens(s.stats.tokens_in + s.stats.tokens_out + s.stats.cache_read + s.stats.cache_write)} sub={s.gaps?.tokens ?? s.gaps?.cache ?? `${fmtPct((s.savings?.hit_rate ?? 0) * 100)} cache hit`} />
        {/* The caption carries the price of the NEXT call, not the window size
          * the percentage above already states. Every call re-reads the whole
          * context before it does anything, so a full context is not merely
          * near a limit — it is charging for itself on every call, and the
          * marginal figure is the one that says so. */}
        <Stat
          label="Context"
          value={ctx ? fmtPct(ctx.pct) : s.gaps?.context ? <GapDash why={s.gaps.context} /> : '—'}
          sub={ctx ? ctx.next_call_usd > 0 ? <><span title="what the next tool call costs at this context, before it does any work">{fmtUSD(ctx.next_call_usd)}/call</span> <span className="text-fg-faint">· {fmtTokens(ctx.tokens)}</span></> : ctx.window > 0 ? fmtTokens(ctx.tokens) : contextSize(ctx, s.context_note, fmtTokens) : (s.context_note || 'no turn yet')}
          tone={ctxTone}
        />
        <Stat label="Activity" value={s.stats.tool_calls} sub={`${s.stats.turns} turns · ${s.stats.files_touched} files`} />
      </div>
    </a>
  )
}

export { useNow }

/**
 * The earlier parts of this card's conversation — what a /clear or a fork left
 * behind — each still one click away. Links would nest inside the card's own
 * link, which is invalid; these navigate by hand.
 */
function EarlierParts({ parts, now }: { parts: SessionSummary[]; now: number }) {
  return (
    <div className="px-3 pb-2 text-[11px] text-fg-muted flex flex-wrap items-center gap-x-2 gap-y-0.5 min-w-0">
      <span className="shrink-0">continues {parts.length === 1 ? 'an earlier session' : `${parts.length} earlier sessions`}:</span>
      {parts.map((p) => (
        <button
          key={p.session_id}
          type="button"
          className="truncate max-w-[18rem] underline decoration-dotted hover:text-fg"
          title={`${p.description || shortId(p.session_id)} · worked ${fmtSpan(p.started_at, p.worked_at || p.last_event_at, now)}`}
          onClick={(e) => {
            e.preventDefault()
            e.stopPropagation()
            navigate({ name: 'session', id: p.session_id })
          }}
        >
          {p.description || shortId(p.session_id)}
        </button>
      ))}
    </div>
  )
}
