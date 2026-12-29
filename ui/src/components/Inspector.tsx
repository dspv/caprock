/**
 * The inspector beside the terminal in front (WP-04). Beside an agent it is
 * the agent cockpit (components/Cockpit.tsx): who is working and in what
 * state, what the session has cost and what each call costs now, its
 * context, what it is doing this second, its recent tool calls, the plan
 * windows and a loop warning when there is one. Beside a shell it is the
 * plain inspector: the folder and what has changed — unless an agent session
 * runs in front of the shell's prompt (`claude --resume <id>` typed there,
 * lib/tablabels.ts agentInShell): then it is that session's cockpit, as on
 * an agent's tab, with a line naming the shell and the shell's own actions
 * at the bottom (owner, 2026-11-20, translated: "data went somewhere").
 * When the agent exits it is the shell's again. Open by default, closed
 * and opened with ⌘I.
 *
 * The figures come from the sessions list the sidebar already holds and the
 * day's summary — no extra polling for them. The diff is fetched while the
 * panel is open, every 20 s; an agent's events once, then from the live
 * socket.
 */
import { TeamRulesGiven } from './TeamRulesGiven'
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { KeptViews } from './KeptViews'
import { keepDiff, keptDiff } from '@/lib/sessionWarm'
import { api, errText, type DiffResult, type EditorList, type SessionSummary, type Summary } from '@/lib/api'
import { firstChangedLine, joinPath, preferredName } from '@/lib/editors'
import { sessionPlace, type Project } from '@/lib/projects'
import { agentName } from './Projects'
import { PermissionPrompt } from './PermissionPrompt'
import { NeighboursHere } from './NeighboursHere'
import { StatusDot } from './ProjectRow'
import { SubscriptionTag } from './SubscriptionPicker'
import { branchLabel } from '@/lib/sessionLabels'
import { dotOf, sessionTitle } from '@/lib/sidebar'
import { isQuickChat } from '@/lib/quickchat'
import { href } from '@/lib/router'
import { CloseIcon, ExternalIcon, StopIcon } from './AppIcons'
import { everyWhileVisible } from '@/lib/visible'
import { Cockpit, SectionLabel, useFolded } from './Cockpit'
import { StopConfirm, stopLabel, type StopWhat } from './StopConfirm'
import { keys } from '@/lib/appkeys'
import { Processes } from './ResourceMeter'
import { CockpitCI } from './CockpitCI'
import { CockpitRelease } from './ReleasePlan'
import { FitSummary } from './FitSummary'
import { fmtCountShort } from '@/lib/format'
import { LayoutSession, touchPanelLayout } from '@/lib/inspectorlayout'

const DIFF_REFRESH_MS = 20_000
const DIFF_FILES_SHOWN = 5

export function Inspector({
  session,
  sessionId,
  hasPermission,
  showPrompt = true,
  onClose,
  onDetach,
  editors = null,
  onOpenInEditor,
  onReviewChanges,
  onOpenFile,
  summary,
  project,
  onCompare,
  onOpenPRs,
  inside,
  shellName,
  keep,
}: {
  session?: SessionSummary
  /** The sidebar's project the session belongs to: its name heads the place line. */
  project?: Pick<Project, 'name' | 'default_branch'>
  sessionId?: string
  hasPermission: boolean
  /** Draw the permission card: false while the session's terminal is in front and answers it. */
  showPrompt?: boolean
  onClose: () => void
  onDetach: () => void
  /** The editors found on this machine (F18); null hides the actions. */
  editors?: EditorList | null
  onOpenInEditor?: OpenInEditor
  /** Opens the Changes view of the worktree the session runs in. */
  onReviewChanges?: () => void
  /** Opens a changed file in a file tab; without it a click opens the editor. */
  onOpenFile?: (path: string) => void
  /** The day's summary: the plan windows the cockpit shows. */
  summary?: Summary
  /** Opens the comparison of the attempts this session is one of (ADR-052). */
  onCompare?: () => void
  /** Opens the session's Pipeline page — on a pull request's detail when given one: the cockpit's CI block is its door. */
  onOpenPRs?: (pr?: number) => void
  /**
   * The shell in front runs this agent session (lib/tablabels.ts
   * agentInShell): the inspector shows its cockpit. `hasPermission` is then
   * that session's.
   */
  inside?: SessionSummary
  /** The shell's name in its tab, "Shell 1", for the line saying where the agent runs. */
  shellName?: string
  /** False for a session whose kept body should go (no tab shows it any more). */
  keep?: (sessionId: string) => boolean
}) {
  const inner = sessionId && inside && inside.kind !== 'shell' ? inside : undefined
  const isAgent = !!sessionId && !!session && (session.kind !== 'shell' || !!inner)
  const view = sessionId ? (inner ? `${sessionId}:${inner.session_id}` : sessionId) : undefined
  const alive = useCallback((k: string) => !keep || keep(k.split(':')[0]!), [keep])
  // Each kept body keeps its own scroll: the panel is one scroller, so the
  // place is put back for the body brought in front.
  const scroller = useRef<HTMLElement | null>(null)
  const places = useRef(new Map<string, number>())
  const shownView = useRef(view)
  useLayoutEffect(() => {
    const el = scroller.current
    if (!el || shownView.current === view) return
    if (shownView.current) places.current.set(shownView.current, el.scrollTop)
    shownView.current = view
    el.scrollTop = (view && places.current.get(view)) || 0
  }, [view])
  // A session's own layout counts as used while it is shown (the newest LAYOUT_CAP are kept).
  const layoutId = inner?.session_id ?? sessionId
  useEffect(() => { touchPanelLayout(layoutId) }, [layoutId])
  return (
    <aside ref={scroller} aria-label="Inspector" className="app-scroll flex h-full min-h-0 flex-col overflow-y-auto overflow-x-hidden border-l border-[var(--app-hairline)] bg-[var(--app-chrome-bg)]">
      <div className="flex h-[40px] shrink-0 items-center gap-2 border-b border-[var(--app-hairline)] pl-4 pr-2">
        <h2 className="text-[11px] font-semibold uppercase tracking-[0.07em] text-fg-faint">{isAgent ? 'Agent' : 'Inspector'}</h2>
        <button type="button" onClick={onClose} aria-label={`Close the inspector (${keys('⌘I')})`} title={`Close (${keys('⌘I')})`} className="ml-auto flex h-[26px] w-[26px] items-center justify-center rounded-[6px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg">
          <CloseIcon size={13} />
        </button>
      </div>
      {!sessionId ? (
        <p className="px-4 py-5 text-[12.5px] leading-relaxed text-fg-muted">Open a session to see what it costs, how full its context is, and what it changed.</p>
      ) : null}
      {/* The question a session waits on stays in view however far the panel
        * is scrolled (owner's screenshot, 2026-12-26: in the agent's block at
        * the top, it was scrolled away and the session just waited). Keyed:
        * one session's card is never drawn for the next. */}
      {showPrompt && layoutId && (inner ?? session)?.kind !== 'shell' && (
        <div key={layoutId} data-inspector-prompt className="sticky top-0 z-30 max-h-[70%] shrink-0 overflow-y-auto border-b border-[var(--app-hairline)] bg-[var(--app-chrome-bg)] px-4 pb-2 empty:hidden">
          <PermissionPrompt sessionId={layoutId} />
        </div>
      )}
      {/* The bodies of the last few sessions shown here stay drawn, hidden
        * and asking nothing, so switching back draws one as it was left
        * (components/KeptViews). */}
      <KeptViews current={view} alive={alive}>
        {sessionId && (
          // Its folds, order and views: the session's own layout once changed
          // here, else the global one, read as it draws (lib/inspectorlayout).
          <LayoutSession.Provider value={inner?.session_id ?? sessionId}>
          <Body session={inner ?? session} project={project} sessionId={inner?.session_id ?? sessionId} hasPermission={hasPermission} onDetach={onDetach} editor={editors && onOpenInEditor ? { name: preferredName(editors), open: onOpenInEditor } : undefined} onReviewChanges={onReviewChanges} onOpenFile={onOpenFile} summary={summary} onCompare={onCompare} onOpenPRs={onOpenPRs}
            shell={inner ? { s: session, id: sessionId, name: shellName || 'the shell' } : undefined} />
          </LayoutSession.Provider>
        )}
      </KeptViews>
    </aside>
  )
}

type OpenInEditor = (path: string, label: string, editor?: string, line?: number) => void
interface EditorAction { name: string; open: OpenInEditor }

/** The shell an agent session runs in, when the inspector shows that session for it. */
interface HostShell { s?: SessionSummary; id: string; name: string }

function Body({ session: s, project, sessionId, hasPermission, onDetach, editor, onReviewChanges, onOpenFile, summary, onCompare, onOpenPRs, shell }: { session?: SessionSummary; project?: Pick<Project, 'name' | 'default_branch'>; sessionId: string; hasPermission: boolean; onDetach: () => void; editor?: EditorAction; onReviewChanges?: () => void; onOpenFile?: (path: string) => void; summary?: Summary; onCompare?: () => void; onOpenPRs?: (pr?: number) => void; shell?: HostShell }) {
  const isShell = s?.kind === 'shell'
  const ended = s?.status === 'ended'
  const chat = !!s && (!!s.chat || isQuickChat(s))
  if (s && !isShell) {
    return (
      <div className="grid grid-cols-[minmax(0,1fr)] gap-[18px] px-4 pb-4 pt-3.5">
        {/* The name, the place and the state are the cockpit hero's first
          * row (owner, 2026-10-29: the name and the project said "caprock"
          * twice on two lines). */}
        <Cockpit
          s={s}
          sessionId={sessionId}
          title={sessionTitle(s)}
          place={s.cwd ? sessionPlace(s, project) : undefined}
          headExtra={<>
            {shell && (
              <p data-runs-in-shell className="text-[12px] text-fg-muted">
                Runs in {shell.name} <span className="text-fg-faint">· started at its prompt</span>
              </p>
            )}
            {/* Continue on another account is the subscription's ▾ after the
              * name, and Plan limits' rows (components/AccountSwitch). */}
            {onCompare && s.attempts && s.attempts > 1 && (
              <p className="text-[12px] text-fg-muted">
                Attempt {s.attempt} of {s.attempts} ·{' '}
                <button type="button" onClick={onCompare} className="text-accent underline-offset-2 hover:underline">Compare</button>
              </p>
            )}
          </>}
          // The other live sessions in this checkout, on any subscription
          // (ADR-123): a pill on the name row, not a line under it.
          headChip={chat ? undefined : <NeighboursHere s={s} />}
          hasPermission={hasPermission}
          summary={summary}
          // A chat's folder is Caprock's own, never a repository (ADR-071):
          // no working tree, pull requests or release to read there.
          changes={chat ? undefined : <Changes sessionId={sessionId} editor={editor} onReview={onReviewChanges} onOpenFile={onOpenFile} />}
          ci={chat ? undefined : <CockpitCI sessionId={sessionId} s={s} repoScope={s?.repo_root || s?.cwd || undefined} onOpen={onOpenPRs} />}
          release={chat ? undefined : <CockpitRelease sessionId={sessionId} session={s} repoRoot={s?.repo_root || undefined} />}
          processes={<Processes sessionId={sessionId} session={s} />}
        />
        <TeamRulesGiven sessionId={sessionId} />
        {shell ? (
          // The shell's own actions: closing or stopping it ends the agent too.
          <section aria-label={`The shell: ${shell.name}`} data-host-shell className="grid gap-1.5">
            <SectionLabel>{shell.name}</SectionLabel>
            <Actions s={shell.s} sessionId={shell.id} isShell ended={shell.s?.status === 'ended'} editor={editor} onDetach={onDetach} />
          </section>
        ) : (
          <Actions s={s} sessionId={sessionId} isShell={false} ended={ended} editor={editor} onDetach={onDetach} />
        )}
      </div>
    )
  }
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-5 px-4 py-4">
      <header className="grid gap-1">
        <div className="flex items-center gap-2">
          {s && <StatusDot dot={dotOf(s, hasPermission)} />}
          <h3 className="min-w-0 flex-1 text-[15px] font-semibold leading-snug tracking-[-0.01em] text-fg">{s ? sessionTitle(s) : 'Loading…'}</h3>
        </div>
        {s && (
          <p className="text-[12px] text-fg-muted">
            {isShell ? 'Login shell' : agentName(s.agent)}
            {!isShell && (s.model_display || s.model) ? ` · ${s.model_display || s.model}` : ''}
            {!isShell && <SubscriptionTag id={s.subscription} agent={s.agent ?? 'claude'} />}
            {branchLabel(s.git_branch) ? <> · <span className="mono">{branchLabel(s.git_branch)}</span></> : null}
          </p>
        )}
        {/* Cut from the left: the end of a path is the part that tells two
          * worktrees apart, and it was the part cut off. */}
        {s?.cwd && <p dir="rtl" className="mono truncate text-left text-[11px] text-fg-faint" title={s.cwd}><bdi dir="ltr">{s.cwd}</bdi></p>}
      </header>

      {s && <Changes sessionId={sessionId} editor={editor} onReview={onReviewChanges} onOpenFile={onOpenFile} />}

      <Processes sessionId={sessionId} />

      <Actions s={s} sessionId={sessionId} isShell={isShell} ended={ended} editor={editor} onDetach={onDetach} />
    </div>
  )
}

/**
 * The session's actions, two by two (owner, 2026-11-19, picked from a
 * one-row and a two-by-two mockup: the four 30px rows took ~160px). Short
 * words; the full name stays the button's name, on hover and for a screen
 * reader. Stop's confirmation takes the whole width.
 */
function Actions({ s, sessionId, isShell, ended, editor, onDetach }: { s?: SessionSummary; sessionId: string; isShell: boolean; ended: boolean; editor?: EditorAction; onDetach: () => void }) {
  const cell = 'app-row flex h-[28px] min-w-0 items-center gap-1.5 rounded-[7px] px-1.5 text-left text-[12px] text-fg-muted hover:text-fg'
  const close = isShell ? 'Close the shell' : 'Close the tab'
  return (
      <div data-inspector-actions className="grid grid-cols-2 gap-x-1.5 gap-y-0.5 border-t border-[var(--app-hairline)] pt-3">
        {editor && s?.cwd && (
          <button type="button" onClick={() => editor.open(s.cwd!, 'the folder')} aria-label={`Open in ${editor.name}`} className={cell} title={`Open in ${editor.name}: ${s.cwd}`}>
            <ExternalIcon size={14} className="shrink-0" /><span className="truncate">{editor.name}</span>
          </button>
        )}
        <button type="button" onClick={onDetach} aria-label={close} title={close} className={cell}>
          <CloseIcon size={14} className="shrink-0" />
          <span className="min-w-0 flex-1 truncate">{isShell ? 'Close shell' : 'Close tab'}</span>
          <kbd className="mono shrink-0 text-[10.5px] text-fg-faint">{keys('⌘W')}</kbd>
        </button>
        {s?.owned && !ended && <StopButton sessionId={sessionId} what={isShell ? 'shell' : 'session'} />}
      </div>
  )
}

function Changes({ sessionId, editor, onReview, onOpenFile }: { sessionId: string; editor?: EditorAction; onReview?: () => void; onOpenFile?: (path: string) => void }) {
  const [diff, setDiff] = useState<DiffResult | undefined>(() => keptDiff(sessionId))
  const [error, setError] = useState('')
  useEffect(() => {
    let alive = true
    const load = () => api.diff(sessionId)
      .then((d) => { keepDiff(sessionId, d); if (alive) { setDiff(d); setError('') } })
      .catch((e: unknown) => { if (alive) setError(errText(e)) })
    void load()
    const stop = everyWhileVisible(() => { void load() }, DIFF_REFRESH_MS)
    return () => { alive = false; stop() }
  }, [sessionId])
  const files = diff?.files ?? []
  const add = files.reduce((n, f) => n + (f.additions ?? 0), 0)
  const del = files.reduce((n, f) => n + (f.deletions ?? 0), 0)
  const folded = useFolded()
  // One shrinkable column: an auto grid column took the longest path's
  // width and pushed the counts, the bar and Review and commit past the
  // panel's edge (owner, 2026-10-17).
  return (
    <section aria-label="Changes" className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2">
      <SectionLabel right={<ChangesSummary files={folded && diff ? files.length : undefined} add={add} del={del} onReview={onReview} />}>Changes</SectionLabel>
      {error ? (
        <p className="text-[11.5px] text-fg-faint">{error}</p>
      ) : !diff ? (
        <p className="text-[11.5px] text-fg-faint">Reading the working tree…</p>
      ) : files.length === 0 ? (
        <p className="text-[11.5px] text-fg-faint">No uncommitted changes{diff.branch ? ` on ${diff.branch}` : ''}.</p>
      ) : (
        <>
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="num text-[13px] font-medium text-fg">{files.length} {files.length === 1 ? 'file' : 'files'}</span>
            <span className="num text-[12px] text-ok">+{add}</span>
            <span className="num text-[12px] text-danger">−{del}</span>
            {add + del > 0 && (
              <span className="ml-auto flex h-[5px] w-[72px] overflow-hidden rounded-full bg-[var(--app-hairline)]" aria-hidden>
                <span className="h-full bg-ok" style={{ width: `${(add / (add + del)) * 100}%` }} />
                <span className="h-full bg-danger" style={{ width: `${(del / (add + del)) * 100}%` }} />
              </span>
            )}
          </div>
          <ul className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-px">
            {files.slice(0, DIFF_FILES_SHOWN).map((f) => (
              <li key={f.path} className="flex min-w-0 items-center gap-2 text-[11.5px]" title={f.path}>
                <span className={`mono w-3 text-center ${f.status === 'deleted' ? 'text-danger' : f.status === 'added' || f.status === 'untracked' ? 'text-ok' : 'text-fg-faint'}`}>{STATUS[f.status] ?? '·'}</span>
                {onOpenFile && f.status !== 'deleted' ? (
                  <button type="button" onClick={() => onOpenFile(f.path)} className="mono min-w-0 flex-1 truncate text-left text-fg hover:text-accent hover:underline" title={`Open ${f.path}`}>
                    {tail(f.path)}
                  </button>
                ) : editor && diff.root && f.status !== 'deleted' ? (
                  <button
                    type="button"
                    onClick={() => editor.open(joinPath(diff.root, f.path), f.path, undefined, f.line ?? firstChangedLine(f.patch))}
                    className="mono min-w-0 flex-1 truncate text-left text-fg hover:text-accent hover:underline"
                    title={`Open ${f.path} in ${editor.name}`}
                  >
                    {tail(f.path)}
                  </button>
                ) : (
                  <span className="mono min-w-0 flex-1 truncate text-fg">{tail(f.path)}</span>
                )}
                {!f.binary && <span className="num text-ok">+{f.additions}</span>}
                {!f.binary && <span className="num text-danger">−{f.deletions}</span>}
              </li>
            ))}
            {files.length > DIFF_FILES_SHOWN && (
              <li>
                {onReview ? (
                  <button type="button" onClick={onReview} className="text-[11.5px] text-fg-muted hover:text-fg">{files.length - DIFF_FILES_SHOWN} more — review them</button>
                ) : (
                  <a href={href({ name: 'session', id: sessionId, tab: 'changes' })} className="text-[11.5px] text-fg-muted no-underline hover:text-fg">
                    {files.length - DIFF_FILES_SHOWN} more — open the diff
                  </a>
                )}
              </li>
            )}
          </ul>
        </>
      )}
    </section>
  )
}

/**
 * The Changes label's right side. Folded, it is the section's one line: how
 * much is uncommitted, and Review and commit. Its wordings, widest first, so
 * a narrow inspector shortens it rather than cutting it at the edge: the
 * counts compacted (+35.2k), then *Review* for the action, then no action,
 * then the file count alone (FitSummary).
 */
export function ChangesSummary({ files, add, del, onReview }: { files?: number; add: number; del: number; onReview?: () => void }) {
  const review = (label: string) => onReview && (
    <button type="button" onClick={onReview} title="Review and commit" className="text-[11.5px] text-accent underline-offset-2 hover:underline">{label}</button>
  )
  if (files === undefined) return onReview ? <FitSummary variants={[review('Review and commit'), review('Review')]} /> : null
  const count = <span className="text-fg-muted">{files} {files === 1 ? 'file' : 'files'}</span>
  // Nothing uncommitted: nothing to review, so no action (owner, 2026-11-18:
  // "none  Review and commit" offered a review of nothing).
  if (files === 0) {
    return <FitSummary variants={[<span data-fold-only className="text-fg-muted">nothing to commit</span>, <span data-fold-only className="text-fg-muted">none</span>]} />
  }
  const lines = (short: boolean) => (
    <span data-fold-only className="text-fg-muted">
      {files} {files === 1 ? 'file' : 'files'} <span className="text-ok">+{short ? fmtCountShort(add) : add}</span> <span className="text-danger">−{short ? fmtCountShort(del) : del}</span>
    </span>
  )
  return (
    <FitSummary className="num" title={`${files} ${files === 1 ? 'file' : 'files'}, +${add} −${del} uncommitted`} variants={[
      <>{lines(false)}{review('Review and commit')}</>,
      <>{lines(true)}{review('Review and commit')}</>,
      <>{lines(true)}{review('Review')}</>,
      lines(true),
      count,
    ]} />
  )
}

const STATUS: Record<string, string> = { added: 'A', untracked: 'U', deleted: 'D', modified: 'M', renamed: 'R', copied: 'C' }

/** The last two segments of a path: the file and the folder it is in. */
function tail(path: string): string {
  const parts = path.split('/')
  return parts.length <= 2 ? path : `…/${parts.slice(-2).join('/')}`
}

/** Stopping is separate from closing a tab, and asks first (components/StopConfirm.tsx). */
function StopButton({ sessionId, what }: { sessionId: string; what: StopWhat }) {
  const [confirming, setConfirming] = useState(false)
  if (!confirming) {
    return (
      <button type="button" onClick={() => setConfirming(true)} aria-label={stopLabel(what)} title={stopLabel(what)} className="app-row flex h-[28px] min-w-0 items-center gap-1.5 rounded-[7px] px-1.5 text-left text-[12px] text-danger">
        <StopIcon size={14} className="shrink-0" /><span className="truncate">Stop {what}…</span>
      </button>
    )
  }
  return <div className="col-span-2"><StopConfirm sessionId={sessionId} what={what} onDone={() => setConfirming(false)} /></div>
}
