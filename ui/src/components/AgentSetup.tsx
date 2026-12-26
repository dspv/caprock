/**
 * What an agent is missing, and the way to fix it (ADR-046).
 *
 * The owner, 2026-10-10 (translated): "there's a model choice, and OpenCode
 * there is empty — either give buttons to connect it or remove it." An agent
 * that is not installed, or has no provider connected, now says so in a
 * sentence and offers the command that fixes it: copied with a click, or
 * typed into a new terminal tab where the user reads it and presses Enter
 * themselves.
 *
 * Since 2026-12-24 (a non-developer, translated: "the app asked me to install
 * Claude and Codex through a terminal … and I didn't understand why") an
 * agent that is not installed also says why in one plain line (WHY_INSTALL),
 * and, in the browser on this computer, offers **Install**: this computer's
 * own checklist command for it, run in a terminal tab here on that click
 * (lib/installhere.ts, `POST /v1/setup/run`). The copy button and the
 * typed-not-run tab stay beside it for whoever wants to read it first.
 */
import type { CatalogEntry } from '@/lib/api'
import { canInstallHere, useInstallHere, WHY_INSTALL } from '@/lib/installhere'
import { Copyable } from './ui'
import { extTitle } from '@/lib/externalLinks'

const PRIMARY = 'h-[28px] rounded-[7px] bg-accent px-3 text-[12.5px] font-medium text-panel hover:brightness-110 disabled:opacity-60'
const QUIET = 'text-[12px] text-fg-muted underline-offset-2 hover:text-fg hover:underline'

export function AgentSetupNote({
  entry,
  onSetup,
}: {
  entry: CatalogEntry
  /** Opens a shell tab with the command typed, not run. Absent where there are no tabs (the dashboard). */
  onSetup?: (command: string) => void
}) {
  const s = entry.setup
  const here = !!s && canInstallHere(entry)
  const inst = useInstallHere(entry.id)
  if (!s) return null
  const blocking = s.reason === 'not_installed'
  const busy = inst.state.phase === 'starting' || inst.state.phase === 'running'
  const typeIt = s.command && onSetup ? () => onSetup(s.command!) : undefined
  return (
    <div role="note" aria-label={`${entry.label} setup`} className={`grid min-w-0 gap-2 rounded-[8px] border px-3 py-2.5 ${blocking ? 'border-[var(--app-hairline-strong,var(--color-border-strong))] bg-[var(--app-row-hover,var(--color-panel))]' : 'border-[var(--app-hairline,var(--color-border))]'}`}>
      <p className="text-[12.5px] leading-snug text-fg">{s.text}</p>
      {blocking && <p data-why-install className="text-[12px] leading-snug text-fg-muted">{WHY_INSTALL}</p>}
      {s.command && <Copyable command={s.command} className="min-w-0 max-w-full truncate" />}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        {here ? (
          <button
            type="button"
            data-install-here={entry.id}
            disabled={busy}
            onClick={inst.install}
            title={`Install ${entry.label} on this computer: its official command runs in a terminal tab here`}
            className={PRIMARY}
          >
            {busy ? 'Installing…' : inst.state.phase === 'finished' ? 'Install again' : 'Install'}
          </button>
        ) : typeIt && (
          <button type="button" onClick={typeIt} className={PRIMARY}>
            {s.reason === 'not_installed' ? 'Install in a terminal tab' : s.reason === 'no_provider' ? 'Connect a provider' : 'Sign in in a terminal tab'}
          </button>
        )}
        {here && typeIt && !busy && (
          <button type="button" onClick={typeIt} className={QUIET} title="Opens a terminal tab with the command typed, not run: read it, then press Enter">
            Type it in a terminal instead
          </button>
        )}
        {s.docs && (
          <a href={s.docs} target="_blank" title={extTitle()} rel="noreferrer" className={QUIET}>
            {entry.label} docs
          </a>
        )}
      </div>
      {here && inst.state.phase !== 'idle' && (
        <p data-install-state={inst.state.phase} role="status" className={`text-[11.5px] leading-snug ${inst.state.phase === 'failed' ? 'text-danger' : 'text-fg-faint'}`}>
          {inst.state.phase === 'failed' ? inst.state.error
            : inst.state.phase === 'finished' ? `Finished. Once ${entry.label} is found it can be picked here; if not, the terminal tab it ran in says why.`
            : `Installing ${entry.label} in a terminal tab…${inst.state.line ? ` ${inst.state.line}` : ''}`}
        </p>
      )}
      {!here && typeIt && (
        <p className="text-[11.5px] leading-snug text-fg-faint">
          The command is typed into a new terminal tab, not run: read it, then press Enter.{blocking ? ' Come back here once it is installed.' : ''}
        </p>
      )}
    </div>
  )
}

/** Says, for an agent whose sessions Caprock does not read, what it does and does not show. */
export function AgentObservedNote({ entry }: { entry?: CatalogEntry }) {
  if (!entry || entry.observed || !entry.installed) return null
  return (
    <p className="text-[11.5px] leading-snug text-fg-faint">
      Caprock starts {entry.label} in a terminal tab and keeps the session in your list; it does not read its turns or cost.
    </p>
  )
}
