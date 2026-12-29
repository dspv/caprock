import { memo, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { subagentModelLabel } from '@/lib/subagentModel'
import { api, ApiError, isPairedDevice, type CostSeries, type DiffResult, type Event, type SessionDetail, type SessionSummary } from '@/lib/api'
import { markEnding } from '@/lib/recentlyClosed'
import { useCanControl } from '@/lib/useCanControl'
import { useApi } from '@/lib/useApi'
import { NOW_LIVE_MS } from '@/lib/refresh'
import { live, useLiveLink } from '@/lib/live'
import { LoopAlertCard } from '@/components/LoopAlertCard'
import { useLoopHidden } from '@/lib/loopalert'
import { fmtAgo, fmtPct, fmtTokens, fmtUSD, basename } from '@/lib/format'
import { contextSize } from '@/lib/gaps'
import { GapDash } from '@/components/GapMark'
import { costGap, costLine, sessionCost } from '@/lib/sessionCost'
import { Badge, Empty, Panel, Skeleton, Sparkline, StaleNote, Stat } from '@/components/ui'
import { CursorOverheadPanel } from '@/components/CursorOverhead'
import { TeamRulesGiven } from '@/components/TeamRulesGiven'
import { href, navigate } from '@/lib/router'
import { useNowFor } from '@/lib/useNow'
import { SessionNotes } from '@/components/Notes'
import { TerminalView } from '@/components/Terminal'
import { PermissionPrompt } from '@/components/PermissionPrompt'
import { costBasisLong } from '@/components/CostBasis'
import { agentName } from '@/components/Projects'
import { useSessionPlan } from '@/components/AccountPlan'
import { ContinueSession } from '@/components/ContinueSession'
import { PermissionModeChip } from '@/components/PermissionModeChip'
import { RecentPRs, RepoButtons } from '@/components/RepoLinks'
import { MovedTo } from '@/components/MoveSheet'
import { RelayChain, RelayMenu } from '@/components/RelayDialog'
import { OpenInTerminal } from '@/components/OpenInTerminal'
import { DiffFiles } from '@/components/DiffFiles'
import { useFilePatches } from '@/lib/filePatches'
import { SessionCommit } from '@/components/SessionCommit'
import { NewPill } from '@/components/NewPill'
import { useStickToBottom } from '@/lib/useStickToBottom'
import { useFrameBatch } from '@/lib/framebatch'
import { setDraft } from '@/lib/draft'
import { RemoveSession } from '@/components/RemoveSession'
import { ChatView } from '@/components/ChatView'
import { startChatLoad } from '@/lib/chatLoad'
import { toolLine } from '@/lib/chat'
import { promptPlain } from '@/lib/chatActivity'
import { isAppMode } from '@/lib/appmode'
import { MoreMenu } from '@/components/MoreMenu'
import { LiveShareButton } from '@/components/LiveShare'
import { sessionTitle } from '@/lib/sidebar'
import { SubscriptionTag } from '@/components/SubscriptionPicker'
import { ConnectionState, readLink } from '@/components/ConnectionState'
import { narrowScreen, useFillViewport, useHideOnScroll, useNarrowScreen } from '@/lib/phone'
import { isNativeApp } from '@/native/platform'
import { PHONE_BAR_PX, PhoneSessionBar } from '@/components/PhoneSessionBar'
import { endState } from '@/components/PhoneEnd'
import { PlanShare } from '@/components/PlanShare'
import { sessionParts } from '@/lib/planShare'
import { MovingLine } from '@/components/MoveNotice'
import { backgroundShort, backgroundWait, phoneHealth } from '@/lib/cockpit'
import { PhoneSessionPRs } from '@/components/PhonePRFix'
import { ChatSkeleton, ComposerSkeleton, SessionBarFace, SessionBarSub } from '@/components/SessionSkeleton'
import { peekSession } from '@/lib/sessionPeek'

type Tab = 'chat' | 'timeline' | 'notes' | 'changes' | 'terminal'

/** Names the source a session's figures come from.
 *
 *  Claude Code has hooks and a transcript; Gemini has neither and is read from
 *  the OpenTelemetry file it writes when Caprock asks it to. Saying "no hooks"
 *  about a session Caprock is actively measuring is technically true and
 *  practically a lie. */
function sourceLine(s: SessionDetail): string {
  if (s.agent === 'gemini') return 'telemetry'
  if (s.agent === 'codex') return 'rollout transcript'
  if (s.agent === 'opencode') return 'OpenCode database'
  if (s.agent === 'cursor') return "Cursor's records"
  const parts = [s.has_hooks ? 'hooks' : 'no hooks', s.has_transcript ? 'transcript' : 'no transcript']
  return parts.join(' · ')
}

export function SessionScreen({ id, tab, at }: { id: string; tab?: string; at?: number }) {
  // The figures this browser last saw for this session show at once, marked
  // (lib/swr.ts), so the header and the terminal do not wait on a busy
  // daemon. Only the summary is kept: the events are about now, and their
  // payloads are most of a 500 KB response.
  //
  // On the Terminal tab the detail stops following every live event: a busy
  // session ticks several times a second, and fetching, parsing and diffing
  // half a megabyte each time took the main thread away from the keyboard
  // (owner report, 2026-10-04: typing lagged). The header there needs the
  // status and the cost, which a slow poll keeps close enough.
  const typing = tab === 'terminal'
  // 'diff' and 'files' were separate tabs answering one question between them
  // — what did this session change — so a reader had to visit both and hold
  // the two lists in their head. Old links keep working.
  // A paired device reads; the terminal is a keyboard into the session, and
  // the daemon refuses it one (ADR-029) — unless the owner made this device a
  // controller (ADR-034).
  const reader = !useCanControl()
  const tabs: Tab[] = reader ? ['chat', 'timeline', 'notes', 'changes'] : ['chat', 'timeline', 'notes', 'changes', 'terminal']
  // A phone opens a session on its conversation (WP-14), and so does the
  // desktop app: someone who clicks a session there wants what was said, not
  // the raw hook events. A browser dashboard opens on the timeline, as before.
  const app = isAppMode()
  const active: Tab =
    tab === 'changes' || tab === 'diff' || tab === 'files'
      ? 'changes'
      : (tab === 'terminal' && !reader) || tab === 'notes' || tab === 'chat' || tab === 'timeline'
        ? tab
        : narrowScreen() || app ? 'chat' : 'timeline'
  // On a phone the chat is the screen, its field at the bottom as in a
  // messenger, above the keyboard when that is up (lib/phone).
  const phone = useNarrowScreen()
  // A phone asks for the header alone (`light`) on every view but Timeline
  // and Changes, the two that read the detail's events and files: through the
  // relay the events were most of the bytes, and the chat reads its own.
  const light = phone && active !== 'timeline' && active !== 'changes'
  const detail = useApi(() => api.session(id, { light }), [id, light], {
    live: !typing,
    intervalMs: typing ? 30_000 : 5000,
    cache: `session:${id}`,
    cacheTrim: (d) => ({ ...(d as SessionDetail), events: [], files: [] }),
    // Shown under one key either way (events and files are never kept), asked under two.
    share: light ? `session-light:${id}` : `session:${id}`,
    // A busy session sends several live frames a second; at the 400 ms default
    // the whole detail was asked again on each, for a header that moves by
    // cents. The timeline follows the live socket itself (Timeline below).
    liveMs: NOW_LIVE_MS,
    keepUnchanged: true,
  })
  // The chat's first page is asked with the header, not after it: on a
  // phone each is a round trip through the relay, and one after the other
  // was two before a message showed. Only while the chat is not drawn yet —
  // once it is, it asks itself (lib/chatLoad).
  const chatWaits = phone && active === 'chat' && !detail.data
  useEffect(() => { if (chatWaits) startChatLoad(id) }, [chatWaits, id])
  // Seconds while the session is fresh, else a slower clock (lib/useNow).
  const now = useNowFor(detail.data?.last_event_at)
  // The plan this session is set against: its account's own, else the main one.
  const { plan } = useSessionPlan(detail.data?.agent, detail.data?.subscription)
  // Pinned: the page never scrolls past the chat, its field on the screen's bottom edge.
  const fillChat = useFillViewport<HTMLDivElement>(phone && active === 'chat', 8, isNativeApp(), true)
  // Over the chat the phone's bar is drawn on top of the conversation and
  // slides away while the reader scrolls down (components/PhoneSessionBar).
  const overlay = phone && active === 'chat'
  const [scroller, setScroller] = useState<HTMLDivElement | null>(null)
  const [barHidden, showBar] = useHideOnScroll(scroller, overlay, PHONE_BAR_PX)
  const link = useLiveLink()
  const s = detail.data
  // The row a list showed for this session, for the header while its own
  // read is on the way (lib/sessionPeek); asked again only for another id.
  const waiting = !s
  const peek = useMemo(() => (waiting ? peekSession(id) : undefined), [id, waiting])
  const setTab = (t: Tab) => navigate({ name: 'session', id, tab: t })
  if (detail.error && !s) {
    return <Empty title={detail.error instanceof ApiError && detail.error.status === 404 ? 'Session not found' : 'Cannot load session'}>{detail.error.message}</Empty>
  }
  // One terminal element for both layouts below, at the same place in the
  // tree (the grid's second child), so the detail arriving re-renders it
  // instead of remounting it — a remount would drop the socket and the
  // keystrokes in flight.
  const terminal = active === 'terminal' && (
    <Panel className="overflow-hidden">
      {s
        ? <TerminalView sessionId={id} owned={s.owned && s.status !== 'ended' && !s.detached} ended={s.status === 'ended'} detached={s.detached} canContinue={!!s.resume?.ok} cwd={s.cwd} resume={s.resume && <ContinueSession sessionID={s.session_id} cwd={s.cwd} live={s.status !== 'ended' && !s.detached} detached={!!s.detached && s.status !== 'ended'} resume={s.resume} />} />
        : <TerminalView sessionId={id} owned />}
    </Panel>
  )
  if (!s) {
    // The terminal never waits on the figures. On a busy daemon the detail
    // took 3.3 s to arrive in a profile (2026-10-04), and the socket was only
    // opened after it — so the keyboard was dead for as long as the stats
    // took. Connect at once and assume it is ours; the daemon only holds
    // PTYs for processes it started (rule 7), so a session it does not own
    // has no socket to reach, and the panel corrects itself when the detail
    // lands.
    if (active === 'terminal') {
      return (
        <div className="grid grid-cols-1 gap-2">
          <div className="flex items-center gap-3 flex-wrap">
            {/* Off a phone the dashboard's header carries the way back: its menu's Home (components/DashboardNav). */}
            {phone && <a href={href({ name: 'now' })} className="link text-fg-muted text-[12px]">← Home</a>}
            <span className="mono text-[11px] text-fg-faint">{id}</span>
          </div>
          {terminal}
        </div>
      )
    }
    // The header from what this page already knows, the conversation's
    // place as grey bubbles and the field where it will be: when the
    // session lands its messages take their place and nothing else moves
    // (components/SessionSkeleton; owner's variant A, 2026-12-02).
    const chat = active === 'chat'
    return (
      <div className={`grid grid-cols-1 gap-2 ${phone ? 'relative' : ''}`}>
        {phone && (
          <PhoneSessionBar
            backHref={href({ name: 'now' })}
            title={peek ? peek.description || peek.project || 'unknown project' : ''}
            lead={<SessionBarFace id={id} peek={peek} />}
            sub={peek && <SessionBarSub peek={peek} />}
            views={tabs}
            active={active}
            onPick={setTab}
            overlay={overlay}
          />
        )}
        <div role="status" aria-label="Loading the session" data-session-loading>
          {chat ? (
            <Panel className="overflow-hidden">
              <div ref={phone ? fillChat : undefined} className={`flex flex-col ${phone ? 'h-[70dvh]' : 'h-[70dvh] min-h-[360px]'}`}>
                <div className="flex min-h-0 flex-1 flex-col justify-end overflow-hidden px-3 pb-3" style={{ paddingTop: (overlay ? PHONE_BAR_PX : 0) + 12 }}>
                  <ChatSkeleton />
                </div>
                {phone && <ComposerSkeleton />}
              </div>
            </Panel>
          ) : (
            <Skeleton rows={6} />
          )}
        </div>
      </div>
    )
  }
  const total = s.stats.tokens_in + s.stats.tokens_out + s.stats.cache_read + s.stats.cache_write
  const sc = sessionCost(s.stats, s.model, s.gaps?.cost)
  const gaps = s.gaps ?? {}
  // Nothing measured, and no source that could measure it. Both halves matter:
  // a Claude session in its first second also has zeros, but it has hooks, so
  // its bar is about to fill in and the zeros are true.
  //
  // A Gemini session is read from its telemetry file, which starts empty and
  // fills on the first model call — so it looks unmeasurable for a few seconds
  // and then is not. Saying "nothing to read here" about a session that is
  // about to report would be wrong in the more annoying direction, so it is
  // told apart and given its own line.
  const unmeasurable = !s.has_hooks && !s.has_transcript && total === 0 && s.stats.turns === 0
  const waitingOnTelemetry = unmeasurable && s.agent === 'gemini'
  // Codex and OpenCode write nothing until the first message, and Caprock
  // links what they write to this session when they do (sessionlink). Until
  // then there is nothing to read, which is not the same as "not measured".
  // Claude Code is the same in its first seconds, before its first hook: a
  // session Caprock started on another computer said "does not measure it"
  // there, about the one agent it always measures (issue #1085).
  const waitingOnLink = unmeasurable && s.owned && (s.agent === 'codex' || s.agent === 'opencode' || s.agent === 'claude')
  // cursor-agent keeps its chats in a store Caprock does not read; its turns
  // arrive through Cursor's hooks, once the user has turned them on.
  const waitingOnCursorHooks = unmeasurable && s.owned && s.agent === 'cursor'
  // A session with no events yet has no activity time; Go's zero time is
  // "two thousand years ago", which is what the line under the title said.
  const activityAt = s.activity.at && !String(s.activity.at).startsWith('0001-') ? s.activity.at : s.last_event_at
  // On a phone the session has one 44px bar (components/PhoneSessionBar):
  // back, the title, a dot for its state and the views. Project, permission
  // mode, model, the controls, ids, folder, links, activity and Remove are a
  // tap on the title away, in its sheet. It was three rows, 133px of a
  // 390×844 screen (owner, 2026-10-14). Re-read every render (the clock ticks
  // each second), so turning the phone follows.
  const talking = active === 'chat' || active === 'terminal'
  const compact = phone
  // End on the bar, or the one line that says why not (components/PhoneEnd).
  const ending = endState(s, !reader)
  const controls = (
    <>
      {/* The permission mode: changeable here for a session Caprock started,
        * read-only for one started elsewhere (ADR-054). */}
      {!detail.stale && s.status !== 'ended' && <PermissionModeChip sessionId={id} agent={s.agent} />}
      {!detail.stale && s.owned && s.status !== 'ended' && !reader && <OwnedControls id={id} />}
      {/* Continue, branch, or the reason neither is possible. The server
        * decides, because what decides it is on disk: whether Claude Code
        * still has the transcript, whether the folder is still there. It
        * used to be decided here from who started the session and which
        * agent it was, which was right for 39 of 116 ended Claude Code sessions
        * (FB-036). Caprock never types into a process it did not start
        * (rule 7); a resume starts a second process on the conversation. */}
      {/* Not in a phone's one-row header: there the chat says it, with a
        * thumb-sized button, where the field would be (chatFooter). */}
      {s.resume && !compact && <ContinueSession sessionID={s.session_id} cwd={s.cwd} live={s.status !== 'ended' && !s.detached} resume={s.resume} prominent={app} />}
      {/* A relay: a new session, in any agent, started with a summary of
        * this one that the user reads first — offered next to "continue"
        * because it answers the same wish when continuing cannot (another
        * agent, a transcript gone) or is not wanted. */}
      {/* In the app the page has one main action, Resume; the other ways to
        * pick the work up are a click further, not five buttons in a row. */}
      {app ? (
        !reader && (
          <MoreMenu>
            <LiveShareButton session={{ id: s.session_id, title: sessionTitle(s) }} />
            {s.cwd && <RelayMenu sessionID={s.session_id} agent={s.agent} subscription={s.subscription} />}
            <OpenInTerminal sessionID={s.session_id} info={s.open_terminal} />
            {s.resume?.command && <CopyCommand command={s.resume.command} />}
          </MoreMenu>
        )
      ) : (
        !reader && (
          <>
            {s.cwd && <RelayMenu sessionID={s.session_id} agent={s.agent} subscription={s.subscription} />}
            <LiveShareButton session={{ id: s.session_id, title: sessionTitle(s) }} />
          </>
        )
      )}
    </>
  )
  const linkReading = readLink(link, live.heardAt(), now)
  // On a phone a turn that ended with background work still running reads
  // *Background · 1 agent*, working, never done (lib/cockpit backgroundWait).
  const bg = backgroundWait(s)
  const bgLabel = bg ? backgroundShort(bg) : ''
  const details = (
    <>
      <div className="flex items-center gap-3 flex-wrap">
        {!compact && <h1 className="text-[15px] font-medium">{s.project || 'unknown project'}</h1>}
        <span className="mono text-[11px] text-fg-faint">{s.session_id}</span>
        {s.native_id && (
          <span className="mono text-[11px] text-fg-faint" title={`${agentName(s.agent)}'s own id for this session — what its resume takes`}>
            {agentName(s.agent)} {s.native_id}
          </span>
        )}
        {s.git_branch && <span className="mono text-[11px] text-fg-muted">{s.git_branch}</span>}
        <SubscriptionTag id={s.subscription} agent={s.agent ?? 'claude'} prefix="on " className="text-[11px] text-fg-muted" />
        {subagentModelLabel(s.subagent_model) && (
          <span className="text-[11px] text-fg-muted" title="The model this session's subagents were started to run on">subagents: {subagentModelLabel(s.subagent_model)}</span>
        )}
        {/* Health and the controls are about now: never from a kept copy. */}
        {!compact && !detail.stale && <Badge health={s.activity.health} />}
        {!compact && controls}
        {detail.stale && <StaleNote at={detail.cachedAt} now={now} />}
        <span className="text-[12px] text-fg-muted ml-auto num min-w-0 [overflow-wrap:anywhere]">{s.cwd}</span>
        {!detail.stale && <RemoveSession sessionID={s.session_id} costUSD={s.stats.cost_usd} running={s.status === 'active' || (s.owned && s.status !== 'ended' && !s.detached)} />}
      </div>
      {/* The title line, with the repository and its PR at its right end, on
        * every tab — the terminal included, which is where someone is when
        * they want them. On a row of their own they pushed the terminal down
        * for nothing (owner feedback, 2026-10-04). The title gives way first
        * and ellipsizes; at phone width the buttons wrap under it. */}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 -my-0.5">
        <div
          className={`flex-1 basis-48 min-w-0 truncate text-[13px] ${s.description_source !== 'prompt' ? 'text-fg' : 'text-fg-muted'}`}
          title={s.description ? (s.description_source === 'prompt' ? `first prompt: ${s.description}` : s.description) : undefined}
        >
          {s.description ? (s.description_source !== 'prompt' ? s.description : `“${s.description}”`) : null}
        </div>
        {/* The user's own terminal app, beside the repository: both open
          * this session's work somewhere other than here, and the title row
          * is on every tab, the Terminal tab included. */}
        <span className="ml-auto flex min-w-0 max-w-full flex-wrap items-center gap-x-3 gap-y-1.5">
          {!reader && !app && <OpenInTerminal sessionID={s.session_id} info={s.open_terminal} />}
          <RepoButtons repo={s.repo} prs={s.prs} cwd={s.cwd} />
        </span>
      </div>
      <RelayChain from={s.relayed_from} to={s.relayed_to} />
      <MovedTo s={s} />
      {(!detail.stale || (s.prs?.length ?? 0) > 0) && <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[13px]">
        {!detail.stale && <span className="min-w-0 wrap-anywhere">
          <span className="text-fg">{s.activity.phrase}</span>
          <span className="text-fg-faint num text-[11px] ml-2">{fmtAgo(activityAt, now)}</span>
        </span>}
        <RecentPRs prs={s.prs} className="ml-auto" />
      </div>}
      {/* The same card as on Now and in the cockpit — "Open session" lands
        * here, so this is where "Tell the agent" has to be too. */}
      {!detail.stale && s.loop && s.status !== 'ended' && <SessionLoop s={s} now={now} />}
      <TeamRulesGiven sessionId={s.session_id} />
    </>
  )
  return (
    <div className={`grid grid-cols-1 gap-2 ${phone ? 'relative' : ''}`}>
      <>
      {phone && (
        <PhoneSessionBar
          backHref={href({ name: 'now' })}
          title={s.description || s.project || 'unknown project'}
          lead={<SessionBarFace id={id} peek={s} />}
          sub={<SessionBarSub peek={s} />}
          health={detail.stale ? undefined : phoneHealth(s)}
          healthLabel={bgLabel || undefined}
          alert={linkReading.tone === 'ok' ? undefined : { tone: linkReading.tone, label: linkReading.label }}
          views={tabs}
          active={active}
          onPick={setTab}
          overlay={overlay}
          hidden={barHidden}
          onReveal={showBar}
          end={!detail.stale && ending?.can ? { sessionId: s.session_id } : undefined}
          endWhy={!detail.stale && ending && !ending.can ? ending.why : undefined}
          onEnded={detail.refresh}
          // The chat's bar is one row on a phone; its raw keys and the
          // dictation language are here, in the ··· menu. Only into a
          // session Caprock started and this device may control (rule 7).
          keys={active === 'chat' && !reader && s.owned && s.status !== 'ended' && !s.detached
            ? (bytes) => api.agentInput(id, bytes).then(() => true, () => false)
            : undefined}
          voiceLang={active === 'chat' && !reader && s.owned && s.status !== 'ended' && !s.detached}
        >
          <div className="grid grid-cols-1 gap-2.5">
            <div className="min-w-0">
              <h1 className="text-[17px] font-medium leading-snug">{s.project || 'unknown project'}</h1>
            </div>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-[13px] text-fg-muted">
              {!detail.stale && <Badge health={phoneHealth(s)} label={bgLabel || undefined} />}
              <span className="num">{s.model || 'unknown model'}</span>
              <span className="num" title={sc.title}>{sc.value}</span>
              <ConnectionState link={link} heardAt={live.heardAt} className="text-[12px]" />
            </div>
            <div className="flex flex-wrap items-center gap-3">{controls}</div>
            {/* A failing pull request of the session, with Fix CI and Re-run
              * (owner, 2026-11-28; components/PhonePRFix). Nothing when none fails. */}
            {!detail.stale && <PhoneSessionPRs sessionId={s.session_id} s={s} />}
            <div className="grid min-w-0 grid-cols-1 gap-2 border-t border-border pt-2.5 [&_*]:max-w-full [&_*]:[overflow-wrap:anywhere]">{details}</div>
          </div>
        </PhoneSessionBar>
      )}
      {!compact && details}
      {/* An older session's events may not have moved in yet (0073). */}
      {!overlay && <MovingLine className="px-0.5" />}
      {/* A session Caprock starts but cannot read — Gemini today — produced six
        * columns of zeros with the reason in 11px grey underneath. Zeros are
        * how this bar shows "nothing happened yet", so it read as broken
        * rather than as out of scope. Say the one true thing instead. */}
      {unmeasurable ? (
        <Panel className={talking ? 'max-sm:hidden' : ''}>
          <div className="px-3 py-2.5 text-[13px] text-fg-muted">
            {waitingOnCursorHooks ? (
              <>
                Nothing measured yet — Caprock sees a cursor-agent chat through Cursor&rsquo;s hooks, which are switched on from the Cost screen; turns appear once they are on and the first message is sent. {gaps.tokens ? `${gaps.tokens}.` : ''}{' '}
                {s.status !== 'ended' && <span className="text-fg-faint">The terminal below is live.</span>}
              </>
            ) : waitingOnLink ? (
              <>
                {s.native_id
                  ? <>Nothing measured yet — linked to {agentName(s.agent)}&rsquo;s own session, and its figures appear here as it answers.{' '}</>
                  : <>Nothing measured yet — {agentName(s.agent)} writes nothing until the first message is sent, and Caprock links what it writes to this session then.{' '}</>}
                {s.status !== 'ended' && <span className="text-fg-faint">The terminal below is live.</span>}
              </>
            ) : waitingOnTelemetry ? (
              <>
                Nothing measured yet — Gemini reports its own figures, and the first
                ones arrive with its first answer.{' '}
                <span className="text-fg-faint">The terminal below is live.</span>
              </>
            ) : (
              <>
                Caprock started this {agentName(s.agent)} session but does not measure it — there are no hooks and no transcript to read, so cost, tokens and turns are not counted here.{' '}
                <span className="text-fg-faint">The terminal below is live.</span>
              </>
            )}
          </div>
        </Panel>
      ) : (
      // On a phone the chat is the page: the figures stay on the other tabs.
      <Panel className={talking ? 'max-sm:hidden' : ''}>
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 divide-x divide-border">
          {/* One of six columns, so the basis cannot fit beside the model
              name without truncating — and it is the basis that would be cut.
              The model stays visible; the basis is on hover, and stated in
              full on the screens whose whole subject is money. */}
          <Stat label="Cost" data="session-cost" value={sc.state === 'unknown' && costGap(s) ? <GapDash why={costGap(s)!} /> : sc.value} trend={<PlanShare parts={sessionParts(s)} className="mt-0.5" />}
            sub={sc.note
              ? <span title={sc.title}>{sc.state === 'unknown' ? `${sc.note} · ${s.model || 'unknown model'}` : `${s.model || 'unknown model'} · ${sc.note}`}</span>
              : <span title={costBasisLong(plan)}>{s.model || 'unknown model'}</span>} />
          {/* The total includes cache reads, which are usually 99% of it. Breaking
              out only in/out made the subtitle contradict the number above it. */}
          {/* A figure the agent does not record is "—" with the one sentence
            * every agent's gap is said in (lib/gaps.ts), in the sub-line
            * slot the Context tile uses for "no turn yet". */}
          <Stat label="Tokens" value={gaps.tokens ? <GapDash why={gaps.tokens} /> : fmtTokens(total)} sub={gaps.tokens ?? `in ${fmtTokens(s.stats.tokens_in)} · out ${fmtTokens(s.stats.tokens_out)} · cache ${fmtTokens(s.stats.cache_read + s.stats.cache_write)}`} />
          <Stat label="Cache" value={gaps.cache || gaps.tokens ? <GapDash why={(gaps.cache ?? gaps.tokens)!} /> : fmtPct((s.savings?.hit_rate ?? 0) * 100)}
            sub={gaps.cache ?? gaps.tokens ?? (gaps.cache_write ? <span title={`read ${fmtTokens(s.stats.cache_read)}`}>{gaps.cache_write}</span> : `read ${fmtTokens(s.stats.cache_read)} · write ${fmtTokens(s.stats.cache_write)}`)}
            tone={!gaps.cache && (s.savings?.hit_rate ?? 0) > 0.5 ? 'ok' : undefined} />
          <Stat label="Context" value={s.context ? fmtPct(s.context.pct) : gaps.context ? <GapDash why={gaps.context} /> : '—'} sub={s.context ? contextSize(s.context, s.context_note, fmtTokens) : (s.context_note || 'no turn yet')} tone={s.context && s.context.pct >= 85 ? 'danger' : s.context && s.context.pct >= 60 ? 'warn' : undefined} />
          {/* Cursor counts requests, not turns, for its cost: a usage record
            * is not a turn, and the requests it carries are shown beside. */}
          <Stat label="Turns" value={s.stats.turns} sub={s.stats.requests ? `${s.stats.requests.toLocaleString('en-US')} requests · ${s.stats.tool_calls} tool calls` : `${s.stats.tool_calls} tool calls`} />
          {/* What is being read, named. "no hooks · no transcript" is true of a
            * Gemini session and reads as "nothing is being measured", which
            * stopped being true once its telemetry was ingested — the row
            * above it now carries real tokens and a real cost. */}
          <Stat label="Files" value={s.stats.files_touched} sub={sourceLine(s)} />
        </div>
      </Panel>
      )}
      {s.agent === 'cursor' && <CursorOverheadPanel sessionId={s.session_id} className={talking ? 'max-sm:hidden' : ''} />}
      {/* A waiting permission prompt on every tab, not only beside the
        * terminal: a phone opens on Timeline. The Terminal tab draws its own. */}
      {/* Under the bar when it is drawn over the chat; nothing when no prompt waits. */}
      {active !== 'terminal' && s.owned && s.status !== 'ended' && (
        overlay
          ? <div className="pt-11 empty:hidden"><PermissionPrompt sessionId={id} keys={false} /></div>
          : <PermissionPrompt sessionId={id} keys={false} />
      )}
      {!phone && (
      <div className="flex items-center gap-1 border-b border-border">
        {tabs.map((t) => (
          <button key={t} onClick={() => setTab(t)} className={`px-2 sm:px-3 py-1.5 text-[12px] border-b-2 -mb-px ${active === t ? 'border-accent text-fg' : 'border-transparent text-fg-muted hover:text-fg'}`}>
            {TAB_LABEL[t]}
          </button>
        ))}
        {!s.owned && s.status !== 'ended' && !reader && <span className="ml-auto text-[11px] text-fg-faint pr-1 max-sm:hidden">observe-only — terminal is read/write for spawned sessions only</span>}
      </div>
      )}
      {/* The timeline starts from the fresh events, never from a kept copy. */}
      {active === 'timeline' && (detail.stale ? <Skeleton rows={6} /> : <Timeline id={id} initial={s.events} series={s.cost_series} unpriced={s.stats.unpriced_turns} now={now} at={at} />)}
      {active === 'chat' && (
        <Panel className="overflow-hidden">
          <ChatView
            sessionId={id}
            canType={!reader && s.owned && s.status !== 'ended' && !s.detached}
            ended={s.status === 'ended' || !!s.detached}
            agent={s.agent}
            session={s}
            subscription={s.subscription}
            background={bgLabel}
            className={phone ? 'h-[70dvh]' : 'h-[70dvh] min-h-[360px]'}
            phone={phone}
            remember={phone}
            boxRef={fillChat}
            scrollRef={overlay ? setScroller : undefined}
            topInset={overlay ? PHONE_BAR_PX : 0}
            footer={chatFooter(s, reader)}
          />
        </Panel>
      )}
      {active === 'notes' && <SessionNotes id={id} now={now} />}
      {active === 'changes' && <ChangesTab id={id} s={s} />}
      </>
      {terminal}
    </div>
  )
}

const TAB_LABEL: Record<Tab, string> = { chat: 'Chat', timeline: 'Timeline', notes: 'Answers', changes: 'Changes', terminal: 'Terminal' }

/**
 * What the chat says where its field would be. A session with no field is
 * not broken, and saying nothing read as "there is no access into that
 * session" (owner's report, 2026-10-11): it is read-only for a reason, and
 * the reason has a way round it, which is offered right here.
 */
function chatFooter(s: SessionDetail, reader: boolean): ReactNode {
  const ended = s.status === 'ended' || !!s.detached
  const cont = s.resume?.ok && (
    <div className="mt-2"><ContinueSession sessionID={s.session_id} cwd={s.cwd} live={!ended} resume={s.resume} big /></div>
  )
  if (reader) {
    return <>This phone can read but not type. To type here, open the Caprock app on your computer: Settings → Devices → <b className="font-medium text-fg">Use on your phone</b>, then press <b className="font-medium text-fg">Allow control</b> next to this phone.</>
  }
  if (ended) return <>{s.detached ? 'This session lost its terminal when Caprock restarted.' : 'This session has ended.'}{cont}</>
  if (!s.owned) {
    return (
      <>
        Started in a terminal outside Caprock, so it can be read here but not typed into — Caprock never types into a process it did not start.
        {s.resume?.ok && ' Branch it here to carry on from your phone: the original keeps running.'}
        {cont}
      </>
    )
  }
  return null
}

type Filter = 'all' | 'tools' | 'turns'

/** How much history one "load earlier" click brings back. Big enough to be
 *  worth the round trip, small enough that the page stays responsive. */
const EARLIER_PAGE = 200

/**
 * Events the timeline keeps as live ones arrive, plus what "load earlier"
 * brought back by hand. Each is a whole stored event, drawn as a row, and a
 * timeline left open on a busy session (the app keeps the dashboard's tab
 * mounted) used to reach 5,000 of them in about two and a half hours.
 */
export const TIMELINE_HELD = 1000

function Timeline({ id, initial, series, unpriced, now, at }: { id: string; initial: Event[]; series?: CostSeries; unpriced?: number; now: number; at?: number }) {
  const [events, setEvents] = useState<Event[]>(initial)
  const [filter, setFilter] = useState<Filter>('all')
  const lastId = useRef(initial.length ? initial[initial.length - 1]!.id : 0)
  // Newest rows arrive at the top: the scrolling rule keeps a reader who has
  // scrolled down where they are, and counts what arrived above (WP-11).
  const [received, setReceived] = useState(0)
  const stick = useStickToBottom({ edge: 'top', total: received })
  // The session detail ships only the newest events, so a long session opened
  // to its timeline showed a peephole of its final seconds with no way back.
  const [loadingEarlier, setLoadingEarlier] = useState(false)
  const [exhausted, setExhausted] = useState(false)
  // Rows paged in by hand are kept on top of TIMELINE_HELD: a reader who went
  // back for them must not see them cut by the next live event.
  const earlier = useRef(0)
  /** How many events are held, as setEvents will leave them. */
  const held = useRef(initial.length)
  const loadEarlier = async () => {
    const oldest = events[0]?.id
    if (oldest === undefined || loadingEarlier) return
    setLoadingEarlier(true)
    try {
      // One page back from the oldest row held. This used to ask for the first
      // thousand events of the *session* and discard everything already shown,
      // which on a sixteen-thousand-event session fetched the wrong end of the
      // history and threw nearly all of it away.
      const before = await api.eventsBefore(id, oldest, EARLIER_PAGE)
      if (before.length === 0) setExhausted(true)
      else {
        earlier.current += before.length
        held.current += before.length
        setEvents((cur) => [...before, ...cur])
      }
    } catch {
      setExhausted(true)
    } finally {
      setLoadingEarlier(false)
    }
  }
  // Append live events for this session as they arrive, a batch at a time
  // (lib/framebatch): one render per FRAME_BATCH_MS, not one per event.
  const incoming = useFrameBatch<Event>((batch) => {
    const keep = TIMELINE_HELD + earlier.current
    held.current += batch.length
    if (held.current > keep) {
      held.current = keep
      // What was cut is one "load earlier" away again.
      setExhausted(false)
    }
    setEvents((evs) => [...evs, ...batch].slice(-keep))
    setReceived((n) => n + batch.length)
  })
  useEffect(() => {
    const off = live.onFrame((f) => {
      if (f.type !== 'event' || f.data.session_id !== id || f.data.id <= lastId.current) return
      lastId.current = f.data.id
      incoming.push(f.data)
    })
    return () => { off(); incoming.cancel() }
  }, [id, incoming])
  // Seeded from the detail once per session, then it follows the live stream.
  // It used to start over on every answer to the detail: each refetch threw
  // away the live rows since and every "load earlier" page the reader asked
  // for. A later answer only adds what the socket missed (a reconnect).
  const seeded = useRef(id)
  useEffect(() => {
    if (seeded.current !== id) {
      seeded.current = id
      incoming.cancel()
      setEvents(initial)
      setExhausted(false)
      earlier.current = 0
      held.current = initial.length
      lastId.current = initial.length ? initial[initial.length - 1]!.id : 0
      return
    }
    for (const e of initial) {
      if (e.id <= lastId.current) continue
      lastId.current = e.id
      incoming.push(e)
    }
  }, [id, initial, incoming])
  // The whole session's cost, from the daemon's series (lib/sessionCost):
  // priced turns and their sum, with the unpriced ones beside them, so a
  // session on a model with no published price is not $0.00 and a Cursor
  // chat's reconciled cost is never outside the line.
  const { values: cost, caption: costCaption } = useMemo(() => costLine(series, events, unpriced), [series, events, unpriced])
  // tool.post rows from transcripts carry no tool name; resolve it via the matching tool.pre.
  const toolByUse = useMemo(() => {
    const m = new Map<string, string>()
    for (const e of events) if (e.kind === 'tool.pre' && e.tool) { const p = e.payload as { tool_use_id?: string }; if (p?.tool_use_id) m.set(p.tool_use_id, e.tool) }
    return m
  }, [events])
  // A row's age reads in seconds for its first minute and in minutes after:
  // past that it is handed a clock that moves every 15 s, so the per-second
  // tick redraws the fresh rows only (EventRow is memoised).
  const coarse = Math.floor(now / 15_000) * 15_000
  const rowNow = (ts: string) => (now - Date.parse(ts) < 90_000 ? now : coarse)
  // Newest first. The list is read the way a feed is — you arrive wanting the
  // last thing that happened, not the first — and it used to be the only place
  // in Caprock ordered the other way, so the same glance meant two different
  // things on two screens. Oldest-first suited the `follow` autoscroll that is
  // now gone: with new rows arriving at the top there is nothing to chase.
  const visible = events
    .filter((e) => filter === 'all' || (filter === 'tools' ? e.kind.startsWith('tool.') : e.kind.startsWith('turn.') || e.kind === 'agent.stop'))
    .slice()
    .reverse()
  return (
    <div className="grid gap-3 lg:grid-cols-[minmax(0,1fr)_260px]">
      <Panel title={`Events · ${events.length} shown`} className="min-w-0 overflow-hidden" right={
        <span className="inline-flex items-center gap-2">
          {(['all', 'tools', 'turns'] as Filter[]).map((f) => (
            <button key={f} onClick={() => setFilter(f)} className={`px-1.5 rounded-sm ${filter === f ? 'bg-panel-2 text-fg' : 'hover:text-fg'}`}>{f}</button>
          ))}
        </span>
      }>
        <div className="relative">
        <div className="pointer-events-none absolute inset-x-0 top-2 z-10 flex justify-center">
          <NewPill count={stick.newCount} edge="top" onJump={stick.jump} />
        </div>
        <ol ref={stick.ref} className="max-h-[70vh] overflow-auto">
          {visible.length === 0 && <Empty title="No events yet" />}
          {visible.map((e) => (
            <EventRow key={e.id} e={e} now={rowNow(e.ts)} tool={toolOf(e, toolByUse)} inMinute={at !== undefined && sameMinute(e.ts, at)} />
          ))}
          {/* History is behind a link rather than loaded up front: a long
            * session has thousands of events and nobody wants them rendered to
            * reach the one they came for. It sits at the bottom because that is
            * where the oldest row now is. */}
          {!exhausted && events.length > 0 && (
            <li className="px-3 py-1.5 border-t border-border/60">
              <button
                className="text-[11px] text-fg-muted hover:text-fg border border-border px-2 py-0.5 rounded-sm"
                onClick={() => void loadEarlier()}
                disabled={loadingEarlier}
              >
                {loadingEarlier ? 'loading…' : 'load earlier events'}
              </button>
            </li>
          )}
          {exhausted && <li className="px-3 py-1 text-[11px] text-fg-faint">start of session</li>}
        </ol>
        </div>
      </Panel>
      <div className="grid gap-3 content-start">
        <Panel title="Cost, cumulative">
          <div className="px-3 py-2"><Sparkline values={cost} width={230} height={40} tone="accent" /></div>
          <div className="px-3 pb-2 text-[11px] text-fg-muted num">{costCaption}</div>
        </Panel>
        <Panel title="Tokens per turn">
          <div className="px-3 py-2"><Sparkline values={events.filter((e) => e.tokens).map((e) => (e.tokens!.in + e.tokens!.cache_read + e.tokens!.cache_write))} width={230} height={40} /></div>
          <div className="px-3 pb-2 text-[11px] text-fg-muted">prompt size (input + cache) per assistant turn</div>
        </Panel>
      </div>
    </div>
  )
}

/** The resume command, for a terminal of one's own. */
function CopyCommand({ command }: { command: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <button
      type="button"
      title={command}
      onClick={() => {
        void navigator.clipboard.writeText(command).then(() => {
          setCopied(true)
          window.setTimeout(() => setCopied(false), 2000)
        }, () => {})
      }}
      className="text-left text-[12px] text-fg-muted hover:text-fg"
    >
      {copied ? 'Copied' : 'Copy the resume command'}
    </button>
  )
}

/** True when an event falls inside the minute the caller asked to see. */
function sameMinute(ts: string, at: number): boolean {
  const t = Date.parse(ts)
  return Number.isFinite(t) && Math.floor(t / 60_000) === Math.floor(at / 60_000)
}

/** tool.post rows from transcripts carry no tool name: the matching tool.pre's. */
function toolOf(e: Event, toolByUse: Map<string, string>): string | undefined {
  if (e.tool || e.kind !== 'tool.post') return e.tool
  return toolByUse.get(String((e.payload as { tool_use_id?: unknown } | undefined)?.tool_use_id ?? ''))
}

/** A timeline row off screen skips layout and paint (EventRow). */
const TIMELINE_ROW_STYLE = { contentVisibility: 'auto', containIntrinsicSize: 'auto 24px' } as const

/**
 * Memoised, and handed only what it shows: a new event or a clock tick redraws
 * the rows it changes, not the thousands of older ones under them.
 */
const EventRow = memo(function EventRow({ e, now, tool, inMinute }: {
  e: Event
  /** The clock for this row's age: per second while it is fresh, coarser after (Timeline rowNow). */
  now: number
  tool?: string
  /** Arrived here from the pulse: this is one of the events that was clicked. */
  inMinute?: boolean
}) {
  const [open, setOpen] = useState(false)
  const row = useRef<HTMLLIElement>(null)
  // Scroll the first event of the minute into view once, so landing here from a
  // click puts you at what you clicked rather than at the top of the session.
  useEffect(() => {
    if (inMinute) row.current?.scrollIntoView({ block: 'center' })
  }, [inMinute])
  const p = (e.payload ?? {}) as Record<string, unknown>
  const label = describe({ ...e, tool }, p)
  // The full text of what Claude (or you) wrote, for the expanded view.
  const prose = e.kind === 'turn.assistant' ? String(p.text ?? '')
    // DeepSeek Harness keeps the prompt as `text`, everyone else as `prompt`.
    : e.kind === 'turn.user' ? String(p.prompt ?? p.text ?? '')
    // A failing test tail or a stack trace is the single most useful thing in a
    // timeline, and the row shows 160 characters of it. Render it as text too,
    // rather than leaving raw JSON as the only way to read it.
    : e.kind === 'tool.post' && typeof p.tool_response === 'string' ? p.tool_response
    : ''
  const kindCls =
    e.kind === 'turn.user' ? 'text-info' :
    e.kind === 'turn.assistant' ? 'text-fg' :
    e.kind === 'agent.stop' || e.kind === 'permission.prompt' ? 'text-warn' :
    e.kind === 'context.compact' || e.kind === 'context.clear' ? 'text-warn' :
    'text-fg-muted'
  return (
    <li
      ref={row}
      className={`border-b border-border/60 last:border-0 hover:bg-panel-2 animate-flash ${
        inMinute ? 'bg-accent/10 border-l-2 border-l-accent' : ''
      }`}
      // Up to TIMELINE_HELD rows and more: the ones scrolled out of the list's
      // view are not laid out or painted. A row is one line (~24 px) folded;
      // `auto` keeps an opened row's measured height once it has been drawn.
      style={TIMELINE_ROW_STYLE}
    >
      <button className="w-full text-left flex items-baseline gap-2 px-3 py-[3px]" onClick={() => setOpen(!open)}>
        <span className="num text-[10px] text-fg-faint w-14 shrink-0">{fmtAgo(e.ts, now)}</span>
        <span className={`mono text-[10px] w-24 shrink-0 ${kindCls}`}>{e.kind}</span>
        <span className="truncate text-[12px] min-w-0" title={label}>{label}</span>
        {e.tokens && <span className="ml-auto num text-[10px] text-fg-faint shrink-0">{fmtTokens(e.tokens.in + e.tokens.cache_read + e.tokens.cache_write)}→{fmtTokens(e.tokens.out)}{e.cost_usd !== undefined ? ` · ${fmtUSD(e.cost_usd)}` : ''}</span>}
      </button>
      {open && (
        <div className="px-3 pb-2">
          {/* Prose Claude wrote is shown as prose. Expanding used to reveal raw
            * JSON, which is complete but unreadable — and the row above it is a
            * 200-character slice, so a summary had nowhere to be read at all. */}
          {prose ? (
            <div className="text-[12px] leading-[1.55] whitespace-pre-wrap break-words max-h-96 overflow-auto border-l-2 border-border-strong pl-3 mb-2">
              {prose}
            </div>
          ) : null}
          <details>
            <summary className="text-[10px] text-fg-faint cursor-pointer select-none">raw event</summary>
            <pre className="mono text-[10px] leading-[1.4] text-fg-muted pt-1 max-h-64 overflow-auto whitespace-pre-wrap break-all">{JSON.stringify({ id: e.id, ts: e.ts, source: e.source, key: e.key, agent_id: e.agent_id, model: e.model, tokens: e.tokens, cost_usd: e.cost_usd, payload: e.payload }, null, 2)}</pre>
          </details>
        </div>
      )}
    </li>
  )
})

export function describe(e: Event, p: Record<string, unknown>): string {
  switch (e.kind) {
    // The chat's line (lib/chat toolLine): a Codex exec reads as the command
    // its script ran, not the JavaScript it sent.
    case 'tool.pre':
      return toolLine(e.tool ?? String(p.tool_name ?? 'tool'), p.tool_input)
    case 'tool.post': {
      const t = e.tool ?? String(p.tool_name ?? 'tool')
      // Codex's mark for a call its turn ended without answering.
      if (p.interrupted === true) return `${t} interrupted`
      const r = p.tool_response
      const isErr = p.is_error === true
      const s = typeof r === 'string' ? r : r ? JSON.stringify(r) : ''
      return `${t} ${isErr ? 'failed' : 'done'}${s ? `  ${s.slice(0, 160)}` : ''}`
    }
    case 'turn.user':
      return `you: ${promptPlain(String(p.prompt ?? p.text ?? '')).slice(0, 200)}`
    case 'turn.assistant': {
      const text = String(p.text ?? '')
      const tools = Array.isArray(p.tools) ? (p.tools as string[]) : []
      return text ? text.slice(0, 200) : tools.length ? `→ ${tools.join(', ')}` : `${e.model ?? 'assistant'} turn`
    }
    case 'agent.stop':
      return e.agent_id ? `subagent ${e.agent_id} stopped` : `turn ended (${String(p.stop_reason ?? 'stop')})`
    case 'agent.spawn':
      return `session started (${String(p.source ?? 'startup')})`
    case 'context.compact':
      return `context compaction (${String(p.trigger ?? 'auto')})`
    case 'context.clear':
      return 'context cleared (/clear)'
    // Claude Code drew a permission dialog: the session waits for an answer.
    case 'permission.prompt':
      return e.tool === 'AskUserQuestion' ? 'waiting for your answer' : `waiting for approval: ${e.tool ?? String(p.tool_name ?? 'tool')}`
    // Escape at the prompt, or a reason Claude Code did not specify. Neither
    // ends the session; both are worth a line so a gap in the timeline has a
    // cause. Without a case here the row read as the raw kind string.
    case 'session.continue':
      return `still at the prompt (${String(p.reason ?? 'other')})`
    default:
      return e.kind
  }
}

function ChangesTab({ id, s }: { id: string; s: SessionDetail }) {
  const diff = useApi(() => api.diff(id), [id], { live: false, intervalMs: 8000 })
  // A new event in the session asks the same question again: a refresh, which
  // keeps the list on screen. It used to be a dependency of useApi, which
  // treats a change as a new question and blanks to "loading…" — so every
  // event of a live session flashed the list away and back, and a click on
  // "expand all" or a file landing in that moment went to a row no longer on
  // the page. Opening the tab over a kept (stale) copy of the session did the
  // same once, when the fresh copy arrived.
  const { refresh: refreshDiff } = diff
  const seenEventAt = useRef(s.last_event_at)
  useEffect(() => {
    if (seenEventAt.current === s.last_event_at) return
    seenEventAt.current = s.last_event_at
    refreshDiff()
  }, [s.last_event_at, refreshDiff])
  // Which files are expanded. A set rather than a single path: comparing two
  // changes means seeing both at once, and the old one-at-a-time accordion
  // made that impossible — opening the second closed the first.
  const [open, setOpen] = useState<Set<string>>(new Set())
  const files = useFilePatches(id, diff.data?.files, open)
  // Wrapped on a phone, where a sideways scroll per line is the slower read;
  // one long row per line on a desktop, as a diff is usually read there.
  const [wrap, setWrap] = useState(() => typeof window.matchMedia === 'function' && window.matchMedia('(max-width: 639px)').matches)
  // A controller phone types from the keys bar under the terminal, so a line
  // picked here can become the start of a message there (ADR-034). A viewer
  // reads; the machine itself types into the terminal directly.
  const canAsk = useCanControl() && isPairedDevice() && s.owned && s.status !== 'ended' && !s.detached
  const ask = (path: string, line: number) => {
    setDraft(id, `In ${path} around line ${line}: `)
    navigate({ name: 'session', id, tab: 'terminal' })
  }

  if (diff.error && !diff.data) {
    const e = diff.error
    if (e instanceof ApiError && e.status === 409) {
      const body = e.body as { error?: string; cwd?: string } | undefined
      return (
        <div className="grid gap-3">
          <Empty title="No git repository">{body?.cwd ? <span className="mono">{body.cwd}</span> : null} {body?.error}</Empty>
          <TouchedPanel s={s} />
        </div>
      )
    }
    return <Empty title="Cannot load diff">{e.message}</Empty>
  }
  const d: DiffResult | undefined = diff.data
  if (!d) return <div role="status" aria-label="Loading the changes"><Skeleton rows={5} /></div>

  // Files the session touched that carry no change: already committed, or
  // reverted, or only read-modified-back. They belong on the same screen —
  // "what did this session touch" and "what changed" are two halves of one
  // question — but not mixed into the diff list, where a row with no patch
  // reads as a rendering fault.
  const changed = new Set(d.files.map((f) => f.path))
  const alsoTouched = s.files.filter((f) => !changed.has(f) && !changed.has(f.replace(/^.*?\//, '')))
  const allOpen = d.files.length > 0 && d.files.every((f) => open.has(f.path))

  return (
    <div className="grid gap-3">
      {/* Commit and push what is uncommitted, without a terminal. */}
      <SessionCommit session={s} />
      {/* The base is named because the same file count means different things
        * against a branch than against HEAD: on a branch whose work is
        * committed, "vs HEAD" is zero files while the branch changed twenty. */}
      <Panel
        title={`Changes · ${d.branch || 'detached'}`}
        right={
          <span className="flex items-center gap-2">
            {d.base && <span className="text-[11px] text-fg-faint">{d.base}</span>}
            {d.files.length > 0 && (
              <button
                className={`text-[11px] hover:text-fg border px-1.5 py-0.5 min-h-11 sm:min-h-0 rounded-sm ${wrap ? 'border-accent text-fg' : 'border-border text-fg-muted'}`}
                onClick={() => setWrap((w) => !w)}
                aria-pressed={wrap}
                title="Wrap long lines instead of scrolling them sideways"
              >
                wrap
              </button>
            )}
            {d.files.length > 0 && (
              <button
                className="text-[11px] text-fg-muted hover:text-fg border border-border px-1.5 py-0.5 min-h-11 sm:min-h-0 rounded-sm"
                onClick={() => setOpen(allOpen ? new Set() : new Set(d.files.map((f) => f.path)))}
              >
                {allOpen ? 'collapse all' : 'expand all'}
              </button>
            )}
            <span className="num">{d.files.length} files</span>
          </span>
        }
      >
        {d.files.length === 0 && <Empty title="Clean working tree" />}
        <DiffFiles files={files} open={open} setOpen={setOpen} wrap={wrap} onAsk={canAsk ? ask : undefined} />
      </Panel>
      {alsoTouched.length > 0 && <TouchedPanel s={s} only={alsoTouched} />}
    </div>
  )
}

function TouchedPanel({ s, only }: { s: SessionDetail; only?: string[] }) {
  const list = only ?? s.files
  // The endpoint caps this list, so a busy session shows 100 while the stat
  // tile above says 132. Presenting a truncated list as the complete answer is
  // worst exactly here, where someone is auditing what an agent changed.
  const capped = s.files.length < s.stats.files_touched
  return (
    <Panel
      title={only ? 'Also touched, unchanged' : 'Files touched'}
      right={
        <span className="num">
          {capped ? `${list.length} of ${s.stats.files_touched} · most recent` : list.length}
        </span>
      }
    >
      {list.length === 0 && <Empty title="No Edit/Write calls yet" />}
      <ul>
        {list.map((f) => (
          <li key={f} className="px-3 py-1 border-b border-border/60 last:border-0 flex gap-2 items-baseline">
            <span className="mono text-[12px]">{basename(f)}</span>
            <span className="mono text-[10px] text-fg-faint truncate">{f}</span>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

function OwnedControls({ id }: { id: string }) {
  const [busy, setBusy] = useState('')
  const act = async (action: 'pause' | 'resume' | 'kill') => {
    setBusy(action)
    if (action === 'kill') markEnding(id)
    try { await api.signal(id, action) } catch { /* shown via live update */ } finally { setBusy('') }
  }
  return (
    <span className="inline-flex items-center gap-1">
      <span className="text-[10px] uppercase tracking-wider text-ok border border-ok/40 rounded-sm px-1">owned</span>
      <button disabled={!!busy} onClick={() => act('pause')} className="text-[11px] border border-border px-1.5 rounded-sm text-fg-muted hover:text-fg">pause</button>
      <button disabled={!!busy} onClick={() => act('resume')} className="text-[11px] border border-border px-1.5 rounded-sm text-fg-muted hover:text-fg">resume</button>
      <button disabled={!!busy} onClick={() => act('kill')} className="text-[11px] border border-danger/40 text-danger px-1.5 rounded-sm hover:bg-danger/10">kill</button>
    </span>
  )
}

/** The session's live loop alert, unless it was dismissed or muted. */
function SessionLoop({ s, now }: { s: SessionSummary; now: number }) {
  const hidden = useLoopHidden()
  if (!s.loop || hidden(s.loop)) return null
  return <LoopAlertCard alert={s.loop} project="" owned={s.owned} now={now} onDismiss={() => live.dismissAlert(s.session_id)} />
}
