/**
 * The Inspector's **Connectors** section (issue #1345, variant A): the
 * session's MCP servers and claude.ai connectors as `claude mcp list` on its
 * computer reports them (api.sessionMCP; .ai/04-ui.md § Inspector). Folded
 * while every one is connected, open by itself when one needs the user; a
 * fold the user chose holds for that session. Rules in lib/connectors.ts.
 *
 * - **Connect** on a row that needs sign-in: a claude.ai connector is
 *   connected on claude.ai (opened in the browser); another server is signed
 *   in from a new shell tab on the session's computer with `claude mcp login
 *   "<name>" --no-browser` typed and not run (lib/setupShell; on another
 *   computer the machine page provides it, components/MachineTab). Without a
 *   tab strip (a browser, a phone) the command is shown to run.
 * - **Why** on a failed row shows Claude Code's own words for it.
 * - **Codex as a helper** (issue #1351) under the rows: a switch that lets
 *   Claude ask Codex in this project, or Install / Sign in while Codex
 *   cannot (CodexHelperRow). Toggling reads the section again.
 *
 * Read once when the session's panel is first drawn, and on ↻ (refresh=1);
 * the daemon keeps an answer a minute. A session on another computer is
 * read there (`machine`). Not drawn for an agent other than Claude Code.
 */
import { useEffect, useMemo, useRef, useState } from 'react'
import { ApiError, api, mcpReadError, type CodexHelper, type MCPServer, type SessionMCP, type SessionSummary } from '@/lib/api'
import { fetchRuns, runError, runStep, type SetupRun } from '@/lib/remotesetup'
import { DeviceCode } from './DeviceCode'
import { CODEX_HELPER_HINT, CODEX_SETUP_KEY, CONNECTORS_URL, STATE_WORD, codexHelperAction, displayName, loginCommand, needsAttention, sortServers, stateTone, summaryVariants } from '@/lib/connectors'
import { machinePageId } from '@/lib/machinepage'
import { openExternal } from '@/lib/nudges'
import { useSetupShell } from '@/lib/setupShell'
import { FoldCtx, SectionLabel } from './Cockpit'
import { FitSummary } from './FitSummary'

/** A fold the user chose, per session, for as long as the window is open. */
const chosen = new Map<string, boolean>()

/** How often Codex's install or sign-in on another computer is read again while it runs (RemoteSetup's pace). */
const RUN_POLL_MS = 2500

/** For tests: forget the folds chosen. */
export function resetConnectorFoldsForTest(): void {
  chosen.clear()
}

const DOT: Record<ReturnType<typeof stateTone>, string> = { ok: 'bg-ok', warn: 'bg-warn', danger: 'bg-danger', faint: 'bg-fg-faint' }
const WORD: Record<ReturnType<typeof stateTone>, string> = { ok: 'text-fg-faint', warn: 'text-warn', danger: 'text-danger', faint: 'text-fg-faint' }
const PART: Record<'muted' | 'warn' | 'danger', string> = { muted: 'text-fg-muted', warn: 'text-warn', danger: 'text-danger' }

/** mcpReadError can start a sentence with the name it was given: "the other computer is offline." */
function capital(t: string): string {
  return t.startsWith('the other computer') ? `T${t.slice(1)}` : t
}

export function CockpitConnectors({ s, sessionId }: { s: SessionSummary; sessionId: string }) {
  const machine = machinePageId() || undefined
  const [data, setData] = useState<SessionMCP | undefined>(undefined)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(true)
  const [tick, setTick] = useState(0)
  const refresh = useRef(false)
  useEffect(() => {
    let alive = true
    setBusy(true)
    const fresh = refresh.current
    refresh.current = false
    // Through a promise, so a reader missing from an older page's api is an error line, never a crash.
    Promise.resolve()
      .then(() => api.sessionMCP(sessionId, { refresh: fresh, machine }))
      .then((r) => { if (alive) { setData(r); setError('') } })
      .catch((e: unknown) => { if (alive) setError(capital(mcpReadError(e, machine ? 'the other computer' : undefined))) })
      .finally(() => { if (alive) setBusy(false) })
    return () => { alive = false }
  }, [sessionId, machine, tick])

  const servers = useMemo(() => sortServers(data?.servers ?? []), [data])
  const attention = !!error || servers.some((x) => needsAttention(x.state))
  const [pick, setPick] = useState<boolean | undefined>(() => chosen.get(sessionId))
  const open = pick ?? attention
  const fold = useMemo(() => ({
    full: open,
    toggle: () => { chosen.set(sessionId, !open); setPick(!open) },
  }), [open, sessionId])

  // Another agent: Claude Code is the one `claude mcp list` speaks for. The
  // empty fold hides the section's frame (SectionFrames).
  if (data && !data.supported) return <div data-fold="connectors" />

  const again = () => { refresh.current = true; setTick((t) => t + 1) }
  const right = (
    <>
      {/* Widest wording first; a narrow panel shortens it rather than pushing past its edge (FitSummary). */}
      {busy ? <FitSummary variants={[<span data-connectors-checking className="text-fg-faint">checking…</span>]} />
        : error ? null
          : <FitSummary variants={summaryVariants(servers).map((parts) => parts.map((p) => (
              <span key={p.text} data-connectors-part={p.tone} className={`num whitespace-nowrap ${PART[p.tone]}`}>{p.text}</span>
            )))} />}
      <button type="button" data-connectors-refresh onClick={again} disabled={busy} aria-label="Check the connectors again" title="Check the connectors again"
        className="grid size-[18px] shrink-0 place-items-center self-center rounded-[5px] text-[12px] leading-none text-fg-faint outline-none hover:bg-panel-2 hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] disabled:opacity-50 disabled:hover:bg-transparent">
        ↻
      </button>
    </>
  )
  return (
    <FoldCtx.Provider value={fold}>
      <div data-fold="connectors" data-folded={open ? undefined : ''} className="grid min-w-0 grid-cols-[minmax(0,1fr)]">
        <section aria-label="Connectors" data-connectors className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2">
          <SectionLabel right={right}>Connectors{data ? <span className="num"> · {servers.length}</span> : null}</SectionLabel>
          {error ? (
            <p data-connectors-error className="text-[11.5px] text-fg-faint">{error}</p>
          ) : !data ? null : servers.length === 0 ? (
            <p className="text-[11.5px] text-fg-faint">No MCP servers or connectors here.</p>
          ) : (
            <ol className="grid min-w-0 grid-cols-[minmax(0,1fr)]">
              {servers.map((x, i) => <ConnectorRow key={`${x.name}\u0000${i}`} x={x} cwd={s.cwd} />)}
            </ol>
          )}
          {!error && data?.codex_helper && (
            <CodexHelperRow h={data.codex_helper} sessionId={sessionId} machine={machine} cwd={s.cwd} onChanged={again} />
          )}
        </section>
      </div>
    </FoldCtx.Provider>
  )
}

/** One server: its dot, its name, its state, and what the user can do about it. */
function ConnectorRow({ x, cwd }: { x: MCPServer; cwd?: string }) {
  const setup = useSetupShell()
  const [shown, setShown] = useState<'' | 'why' | 'hint'>('')
  const tone = stateTone(x.state)
  const connector = x.kind === 'connector'
  const command = loginCommand(x.name)
  const connect = () => {
    if (connector) openExternal(CONNECTORS_URL)
    else if (setup) setup(command, cwd)
    setShown('hint')
  }
  const hint = connector
    ? 'Connect it on claude.ai, then start a new session.'
    : setup
      ? 'Open the link it prints, sign in, and paste the address you land on back into that tab.'
      : null
  return (
    <li data-connector-row={x.state} className={`cockpit-row grid min-w-0 grid-cols-[minmax(0,1fr)] rounded-[5px] ${needsAttention(x.state) ? `-mx-1 px-1 ${tone === 'danger' ? 'bg-danger/10' : 'bg-warn/10'}` : ''}`}>
      <div className="grid min-w-0 grid-cols-[7px_minmax(0,1fr)_auto] items-center gap-2 py-[4px]" title={x.detail ? `${x.name}: ${x.detail}` : x.name}>
        <span aria-hidden data-connector-dot={tone} className={`size-[7px] rounded-full ${DOT[tone]}`} />
        <span className="flex min-w-0 items-baseline gap-1.5 text-[12px]">
          <span className="min-w-0 truncate text-fg">{displayName(x)}</span>
          {connector && <span data-connector-hint className="shrink-0 text-[11px] text-fg-faint">claude.ai</span>}
        </span>
        <span className="flex shrink-0 items-center gap-1.5">
          <span className={`whitespace-nowrap text-[11px] ${WORD[tone]}`}>{STATE_WORD[x.state] ?? x.state}</span>
          {x.state === 'needs-auth' && (
            <button type="button" data-connector-connect onClick={connect} title={connector ? 'Connect it on claude.ai' : `Type ${command} into a new shell tab`}
              className="rounded-[5px] border border-accent bg-accent/15 px-1.5 text-[11px] font-medium leading-[18px] text-accent outline-none hover:bg-accent/25 focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
              Connect
            </button>
          )}
          {x.state === 'failed' && x.detail && (
            <button type="button" data-connector-why aria-expanded={shown === 'why'} onClick={() => setShown(shown === 'why' ? '' : 'why')} title="What Claude Code said"
              className="rounded-[5px] border border-border-strong px-1.5 text-[11px] leading-[18px] text-fg-muted outline-none hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
              Why
            </button>
          )}
        </span>
      </div>
      {shown === 'why' && x.detail && <p data-connector-detail className="pb-1 pl-[15px] text-[11px] text-fg-muted [overflow-wrap:anywhere]">{x.detail}</p>}
      {shown === 'hint' && (
        <p data-connector-help className="pb-1 pl-[15px] text-[11px] text-fg-muted [overflow-wrap:anywhere]">
          {hint ?? <>Run <span className="mono text-fg">{command}</span> in a terminal on that computer, open the link it prints, sign in, and paste the address you land on back.</>}
        </p>
      )}
    </li>
  )
}

/**
 * *Codex as a helper* (issue #1351, variant A): a switch that registers
 * Codex as an MCP helper for Claude Code in this session's project, on the
 * session's computer (api.setCodexHelper), with one line under it. While
 * Codex is not installed or not signed in there, **Install** or **Sign in**
 * stands in its place: the setup checklist's command typed into a new shell
 * tab here; for a session on another computer, that computer's own
 * checklist step run there (#1353: Codex's install, or its sign-in by a
 * one-time code shown in the row), or its page when that checklist would
 * run nothing (Codex switched off there).
 */
function CodexHelperRow({ h, sessionId, machine, cwd, onChanged }: { h: CodexHelper; sessionId: string; machine?: string; cwd?: string; onChanged: () => void }) {
  const setup = useSetupShell()
  // The position asked for, shown from the click until the section's next read arrives.
  const [want, setWant] = useState<boolean | undefined>(undefined)
  const [busy, setBusy] = useState(false)
  const inFlight = useRef(false)
  const [note, setNote] = useState('')
  const [failed, setFailed] = useState('')
  const action = codexHelperAction(h, !!machine)
  useEffect(() => { if (!inFlight.current) setWant(undefined) }, [h])
  const flip = (on: boolean) => {
    setWant(on)
    setBusy(true)
    setFailed('')
    inFlight.current = true
    Promise.resolve()
      .then(() => api.setCodexHelper(sessionId, on, { machine }))
      .then(() => { inFlight.current = false; onChanged() })
      .catch((e: unknown) => {
        inFlight.current = false
        setWant(undefined)
        setFailed(mcpReadError(e, machine ? 'the other computer' : undefined))
      })
      .finally(() => setBusy(false))
  }
  // A session on another computer: that computer's own checklist step, run
  // there (lib/remotesetup, as its page runs it), read again while it runs.
  const [run, setRun] = useState<SetupRun | undefined>(undefined)
  const running = run?.state === 'running'
  const changed = useRef(onChanged)
  useEffect(() => { changed.current = onChanged })
  useEffect(() => {
    if (!running || !machine) return
    let alive = true
    const t = setInterval(() => {
      fetchRuns(machine)
        .then((rs) => {
          if (!alive) return
          const r = rs.find((x) => x.key === CODEX_SETUP_KEY)
          setRun(r)
          if (!r || r.state !== 'running') changed.current()
        })
        .catch(() => { /* asked again on the next beat */ })
    }, RUN_POLL_MS)
    return () => { alive = false; clearInterval(t) }
  }, [running, machine])
  const fix = () => {
    if (action.kind === 'switch') return
    if (action.remote && machine) {
      setFailed('')
      setNote('')
      Promise.resolve()
        .then(() => runStep(machine, 'agent', 'codex'))
        .then((r) => setRun(r))
        .catch((e: unknown) => {
          // 409: nothing that checklist would run (Codex switched off there):
          // that computer's page, in the window around this one, where it can be.
          if (e instanceof ApiError && e.status === 409) {
            if (window.parent !== window) window.parent.location.hash = `#/m/${machine}`
            else window.location.hash = `#/m/${machine}`
            return
          }
          setFailed(runError(e, 'The other computer'))
        })
      return
    }
    if (setup && action.command) setup(action.command, cwd)
    setNote(action.command
      ? setup ? 'Press Enter in the new tab, then ↻ here.' : `Run ${action.command} in a terminal on this computer, then ↻ here.`
      : 'Install Codex on this computer, then ↻ here.')
  }
  const on = want ?? (action.kind === 'switch' && action.on)
  return (
    <div data-codex-helper={action.kind === 'switch' ? (on ? 'on' : 'off') : action.kind} className="cockpit-row grid min-w-0 grid-cols-[minmax(0,1fr)]">
      <div className="grid min-w-0 grid-cols-[7px_minmax(0,1fr)_auto] items-center gap-2 py-[4px]">
        <span aria-hidden />
        <span className="min-w-0 truncate text-[12px] text-fg">Codex as a helper</span>
        {action.kind === 'switch' ? (
          <button type="button" role="switch" aria-checked={on} aria-label={`Codex as a helper: ${on ? 'on' : 'off'}`} disabled={busy} onClick={() => flip(!on)}
            className={`relative h-[18px] w-[32px] shrink-0 rounded-full outline-none transition-colors focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] disabled:opacity-60 ${on ? 'bg-accent' : 'bg-panel-2 border border-[var(--app-hairline-strong)]'}`}>
            <span aria-hidden="true" className={`absolute top-[2px] h-[14px] w-[14px] rounded-full bg-panel shadow-sm transition-[left] ${on ? 'left-[16px]' : 'left-[2px]'}`} />
          </button>
        ) : (
          <button type="button" data-codex-helper-fix onClick={fix} disabled={running}
            title={action.remote ? `${action.kind === 'install' ? 'Install' : 'Sign in to'} Codex on that computer` : action.command ? `Type ${action.command} into a new shell tab` : undefined}
            className="rounded-[5px] border border-accent bg-accent/15 px-1.5 text-[11px] font-medium leading-[18px] text-accent outline-none hover:bg-accent/25 focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] disabled:opacity-60">
            {action.kind === 'install' ? 'Install' : 'Sign in'}
          </button>
        )}
      </div>
      {running && run?.code && run.url ? (
        <div data-codex-helper-code className="pb-1 pl-[15px]"><DeviceCode code={run.code} url={run.url} /></div>
      ) : running ? (
        <p data-codex-helper-run className="mono pb-1 pl-[15px] text-[11px] text-fg-muted [overflow-wrap:anywhere]">{run?.line || 'Working on the other computer…'}</p>
      ) : null}
      {run?.note && running && <p className="pb-1 pl-[15px] text-[11px] text-fg-muted [overflow-wrap:anywhere]">{run.note}</p>}
      <p data-codex-helper-hint className="pb-1 pl-[15px] text-[11px] text-fg-muted [overflow-wrap:anywhere]">{note || CODEX_HELPER_HINT}</p>
      {failed && <p data-codex-helper-error className="pb-1 pl-[15px] text-[11px] text-danger [overflow-wrap:anywhere]">{failed}</p>}
    </div>
  )
}
