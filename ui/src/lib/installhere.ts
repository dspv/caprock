/**
 * Install, for an agent that is not on this computer (issue: a non-developer,
 * 2026-12-24, translated: "the app asked me to install Claude and Codex
 * through a terminal so I could pick them in selectors and I didn't
 * understand why").
 *
 * Caprock does not ship the agents; it runs the ones installed here. Where
 * this computer's own setup checklist already has the install for an agent
 * (internal/agentcat: Claude Code's official installer from claude.ai,
 * Codex through npm or `caprock setup install codex` — OpenAI's standalone
 * build from github.com, kept only when its SHA-256 is the one the release
 * lists — and the others' official commands), one click runs it:
 * `POST /v1/setup/run {step: "agent", agent}`, the route a linked laptop's
 * Install already used (ADR-099, ADR-108). The command is always the
 * checklist's own, never the page's; it is typed and run in a shell started
 * for it, which opens as a tab with *Show output* and not by itself. A row that is switched off answers
 * 409: switching it on (`PUT /v1/setup/agents/<id>`) is part of asking to
 * install it, and the run is asked once more.
 *
 * Only the browser on this computer offers it: a paired phone and another
 * computer's page are told the command instead. Once the run ends, every
 * agent list on the page reads the catalog again (AGENTS_CHANGED), and so does
 * this: a run that ended says nothing of success (no network, npm missing), so
 * an agent still not found after INSTALL_LOOKS reads did not install.
 */
import { useEffect, useState } from 'react'
import { ApiError, api, errText, isPairedDevice, type CatalogEntry } from './api'
import { machinePageId } from './machinepage'
import { setAgentSwitch } from './setup'

/** The plain reason an agent has to be installed at all. */
export const WHY_INSTALL = 'Caprock runs the agents you install on this computer; it doesn’t include them.'

/** Fired on window when an install here ends: agent lists read the catalog again. */
export const AGENTS_CHANGED = 'caprock:agents-changed'

/** How often a running install is looked at. */
export const INSTALL_POLL_MS = 2000

/** Whether this page can install the agent on this computer with one click. */
export function canInstallHere(entry: Pick<CatalogEntry, 'id' | 'setup'>): boolean {
  if (isPairedDevice() || machinePageId()) return false
  if (entry.id.startsWith('custom:')) return false
  return entry.setup?.reason === 'not_installed' && !!entry.setup.command
}

/** How many times the catalog is read, INSTALL_POLL_MS apart, before an agent
 *  whose install ended counts as not installed: the daemon reads the login
 *  shell's new PATH in the meantime. */
export const INSTALL_LOOKS = 3

/**
 * `checking`: the run ended, the agent is being looked for. `installed`: it is
 * here. `missing`: it is not. `failed`: the run never started.
 */
export type InstallPhase = 'idle' | 'starting' | 'running' | 'checking' | 'installed' | 'missing' | 'failed'

export interface InstallState {
  phase: InstallPhase
  /** The last line the install printed. */
  line?: string
  /** The shell it runs in: *Show output* opens it. */
  shell?: string
  error?: string
}

/** Busy: the button waits. */
export function installBusy(s: InstallState): boolean {
  return s.phase === 'starting' || s.phase === 'running' || s.phase === 'checking'
}

/** The run, asked of this computer's checklist; a switched-off row is switched on first. */
export async function startInstall(agent: string) {
  try {
    return await api.setupRun('agent', agent)
  } catch (e) {
    if (!(e instanceof ApiError) || e.status !== 409) throw e
    await setAgentSwitch(agent, true)
    return api.setupRun('agent', agent)
  }
}

/** Words for an install this computer would not start. */
export function installError(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.status === 404 || e.status === 405 || e.status === 501) return 'This Caprock cannot install it from here: copy the command into a terminal.'
    if (e.status === 403) return 'Only the computer itself can install it: run the command there.'
    if (e.status === 409) return 'Nothing to install: it may already be there. Look again in a moment.'
  }
  return `Could not start the install: ${errText(e)}`
}

function agentsChanged() {
  window.dispatchEvent(new Event(AGENTS_CHANGED))
}

/** One agent's Install: its state, and the click. */
export function useInstallHere(agent: string): { state: InstallState; install: () => void } {
  const [state, setState] = useState<InstallState>({ phase: 'idle' })
  useEffect(() => { setState({ phase: 'idle' }) }, [agent])
  const running = state.phase === 'running'
  useEffect(() => {
    if (!running) return
    let alive = true
    const t = setInterval(() => {
      api.setupRuns()
        .then((r) => {
          if (!alive) return
          const run = (r.runs ?? []).find((x) => x.key === `agent:${agent}`)
          if (run && run.state === 'running') { setState((s) => ({ ...s, line: run.line })); return }
          setState((s) => ({ phase: 'checking', line: run?.line, shell: run?.shell ?? s.shell }))
          agentsChanged()
        })
        .catch(() => { /* asked again on the next beat */ })
    }, INSTALL_POLL_MS)
    return () => { alive = false; clearInterval(t) }
  }, [running, agent])
  const checking = state.phase === 'checking'
  useEffect(() => {
    if (!checking) return
    let alive = true
    let looks = 0
    let t: ReturnType<typeof setTimeout> | undefined
    const look = () => {
      api.agentCatalog().then((c) => {
        if (!alive) return
        if (c.agents.find((a) => a.id === agent)?.installed) {
          setState((s) => ({ ...s, phase: 'installed' }))
          agentsChanged()
          return
        }
        if (++looks >= INSTALL_LOOKS) { setState((s) => ({ ...s, phase: 'missing' })); return }
        t = setTimeout(look, INSTALL_POLL_MS)
      }, () => { if (alive) t = setTimeout(look, INSTALL_POLL_MS) })
    }
    look()
    return () => { alive = false; clearTimeout(t) }
  }, [checking, agent])
  const install = () => {
    setState({ phase: 'starting' })
    startInstall(agent).then(
      (run) => {
        if (run.state === 'finished') { setState({ phase: 'checking', line: run.line, shell: run.shell }); agentsChanged(); return }
        setState({ phase: 'running', line: run.line, shell: run.shell })
      },
      (e: unknown) => setState({ phase: 'failed', error: installError(e) }),
    )
  }
  return { state, install }
}
