/**
 * The one Claude Code problem Settings shows: either Claude Code is not here,
 * or it is and some of Caprock's hooks are missing — never both.
 *
 * On a new Mac without Claude Code the home used to show "Live activity is a
 * few seconds late … run caprock hooks install" above "Claude Code was not
 * found", and the owner could not tell which to act on (2026-12-17). The first
 * is a consequence of the second, so a missing Claude Code is the whole
 * message: how to install it, and — while the hooks are missing too — a
 * Connect button that installs them (`POST /v1/hooks/install`, the code behind
 * `caprock hooks install`). Nothing installs them by itself: the desktop app
 * starts the daemon with `--no-hooks`, and a running daemon never writes
 * Claude Code's settings. With the hooks in place nothing more is needed —
 * the daemon looks for `claude` on every status read, and Claude Code reads
 * the hooks when its first session starts.
 *
 * Since 2026-12-24 it says why Claude Code has to be installed at all
 * (WHY_INSTALL: Caprock runs the agents installed here, it does not include
 * them) and, for the browser on this computer, leads with **Install**: the
 * setup checklist's own command for Claude Code run in a terminal tab here
 * (lib/installhere.ts). The command to copy stays under it.
 */
import { useState } from 'react'
import { api, isPairedDevice, type Status } from '@/lib/api'
import { machinePageId } from '@/lib/machinepage'
import { useInstallHere, WHY_INSTALL } from '@/lib/installhere'
import { Copyable } from './ui'
import { Section } from './SettingsParts'

/** Which banner Settings shows for Claude Code, if any. */
export type ClaudeProblem = 'claude-missing' | 'hooks-missing' | null

export function claudeProblem(s: Pick<Status, 'claude_available' | 'hooks'>): ClaudeProblem {
  if (!s.claude_available) return 'claude-missing'
  if ((s.hooks?.missing ?? []).length > 0) return 'hooks-missing'
  return null
}

/** Claude Code's official installer for the daemon's OS (`internal/agentcat`). */
export function claudeInstallCommand(platform: string | undefined): string {
  return platform?.startsWith('windows')
    ? 'irm https://claude.ai/install.ps1 | iex'
    : 'curl -fsSL https://claude.ai/install.sh | bash'
}

const PRIMARY = 'h-[30px] rounded-[7px] bg-accent px-3 text-[13px] font-medium text-panel hover:brightness-110 disabled:opacity-60'
const BUTTON = 'h-[30px] rounded-[7px] border border-border-strong px-3 text-[13px] text-fg hover:bg-panel-2 disabled:opacity-50'

/** Installs the hooks; says what happened. */
function useInstallHooks() {
  const [state, setState] = useState<'idle' | 'busy' | 'done' | 'failed'>('idle')
  const [error, setError] = useState('')
  const run = async () => {
    setState('busy')
    setError('')
    try {
      const r = await api.installHooks()
      const still = r.hooks.missing ?? []
      if (still.length === 0) setState('done')
      else { setState('failed'); setError(`${still.length} still missing: ${still.join(', ')}`) }
    } catch (e) {
      setState('failed')
      setError(e instanceof Error ? e.message : String(e))
    }
  }
  return { state, error, run }
}

function InstallButton({ label, busy, onClick }: { label: string; busy: boolean; onClick: () => void }) {
  return (
    <button type="button" data-hooks-install className={BUTTON} disabled={busy} onClick={onClick}>
      {busy ? 'Connecting…' : label}
    </button>
  )
}

/** `owner`: this browser is on the computer itself. A paired device's install
 *  call would only answer 403, so it is told the command instead. */
export function ClaudeSetupProblem({ s, owner = true }: { s: Pick<Status, 'claude_available' | 'hooks' | 'platform'>; owner?: boolean }) {
  const problem = claudeProblem(s)
  const install = useInstallHooks()
  const claude = useInstallHere('claude')
  if (!problem) return null
  const missing = s.hooks?.missing ?? []
  const failed = install.state === 'failed' && (
    <p className="mt-1 text-[12px] text-danger">Could not connect: {install.error}</p>
  )

  if (problem === 'claude-missing') {
    // One click installs it, from the browser on this computer only.
    const here = owner && !isPairedDevice() && !machinePageId()
    const claudeBusy = claude.state.phase === 'starting' || claude.state.phase === 'running'
    // Hooks still missing (and not just installed here): Connect does it now,
    // so nothing is left to do once Claude Code is in.
    const needsConnect = missing.length > 0 && install.state !== 'done'
    return (
      <Section title="Claude Code isn't installed on this computer" explained>
        <div data-claude-missing="" className="grid gap-2 text-fg-muted">
          <p data-why-install>{WHY_INSTALL}</p>
          {here && (
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                data-install-here="claude"
                className={PRIMARY}
                disabled={claudeBusy}
                title="Install Claude Code on this computer: its official installer runs in a terminal tab here"
                onClick={claude.install}
              >
                {claudeBusy ? 'Installing…' : 'Install Claude Code'}
              </button>
              {claude.state.phase !== 'idle' && (
                <span role="status" data-install-state={claude.state.phase} className={`text-[12px] ${claude.state.phase === 'failed' ? 'text-danger' : ''}`}>
                  {claude.state.phase === 'failed' ? claude.state.error
                    : claude.state.phase === 'finished' ? 'Finished. This note goes once Claude Code is found; if it stays, the terminal tab it ran in says why.'
                    : `In a terminal tab here…${claude.state.line ? ` ${claude.state.line}` : ''}`}
                </span>
              )}
            </div>
          )}
          <p>{here ? 'Or install it from a terminal yourself:' : 'Install it from a terminal:'}</p>
          <Copyable command={claudeInstallCommand(s.platform)} className="justify-self-start break-all" />
          {needsConnect && owner ? (
            <div className="flex flex-wrap items-center gap-2">
              <span>Then press Connect, and Caprock shows its sessions as they happen.</span>
              <InstallButton label="Connect" busy={install.state === 'busy'} onClick={() => void install.run()} />
            </div>
          ) : needsConnect ? (
            <p>Then run <span className="mono text-fg">caprock hooks install</span> there, and Caprock shows its sessions as they happen.</p>
          ) : (
            <p>Caprock connects to it by itself once it is installed.</p>
          )}
          {failed}
          <p className="text-[12px]">
            Already installed? Make sure <span className="mono">claude</span> is on the PATH Caprock was started with.
          </p>
        </div>
      </Section>
    )
  }

  if (install.state === 'done') {
    return (
      <Section title="Hooks installed" explained>
        <p className="text-fg-muted">
          Sessions started from now on report live. A session already running keeps the hooks it started with until it is restarted.
        </p>
      </Section>
    )
  }
  return (
    <Section title="Live activity is a few seconds late" explained>
      <div data-hooks-missing="" className="grid gap-2 text-fg-muted">
        <p>
          Some Claude Code hooks are missing (<span className="mono break-words">{missing.join(', ')}</span>). Install them
          to see activity as it happens.
        </p>
        <div className="flex flex-wrap items-center gap-2">
          {owner && <InstallButton label="Install hooks" busy={install.state === 'busy'} onClick={() => void install.run()} />}
          <span className="text-[12px]">{owner ? 'or run' : 'Run'} <span className="mono text-fg">caprock hooks install</span>{owner ? '' : ' on that computer'}</span>
        </div>
        {failed}
      </div>
    </Section>
  )
}
