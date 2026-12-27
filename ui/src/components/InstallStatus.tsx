/**
 * How an agent's Install is going, under its button: in New agent, Quick chat
 * and Home (AgentSetup.tsx) and in Settings (ClaudeSetupProblem.tsx).
 *
 * An install that failed used to read "Finished … the terminal tab it ran in
 * says why", and there was no such tab to find (a first run on a clean Linux,
 * 2026-12-27). It now says the agent did not install and the last line the
 * install printed, with **Show output** to open its terminal in a tab.
 */
import type { InstallState } from '@/lib/installhere'
import { useShowShell } from '@/lib/setupShell'

export function InstallStatus({ label, state }: { label: string; state: InstallState }) {
  const show = useShowShell()
  if (state.phase === 'idle') return null
  const bad = state.phase === 'failed' || state.phase === 'missing'
  const { shell, line } = state
  return (
    <div role="status" data-install-state={state.phase} className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1 text-[12px] leading-snug">
      <span className={`min-w-0 break-words ${bad ? 'text-danger' : 'text-fg-muted'}`}>
        {state.phase === 'failed' ? state.error
          : state.phase === 'missing' ? `${label} did not install: it is still not found on this computer.${line ? '' : ' The install printed nothing.'}`
          : state.phase === 'installed' ? `${label} is installed.`
          : state.phase === 'checking' ? `Looking for ${label}…`
          : `Installing ${label}…`}
      </span>
      {shell && show && state.phase !== 'installed' && (
        <button type="button" className="shrink-0 text-accent hover:underline" title="Open the terminal the install ran in" onClick={() => show(shell, `Install ${label}`)}>
          Show output
        </button>
      )}
      {line && state.phase !== 'failed' && state.phase !== 'installed' && (
        <span data-install-line className="mono w-full min-w-0 break-words text-[11.5px] text-fg-muted">{line}</span>
      )}
    </div>
  )
}
