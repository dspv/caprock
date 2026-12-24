/**
 * The project page's one primary action (issue: a non-developer, 2026-12-24,
 * translated: "It's not intuitive how to continue an existing project … I
 * didn't understand I had to press New agent and pick the same folder").
 *
 * With a project open and no tab in front, the page leads with **Start an
 * agent here** and the agent it starts (the shared AgentPicker: the installed
 * agents first, then the ones that are not, marked). One click starts a new
 * session of that agent in the project's folder, in a tab, with every other
 * choice left at its default — the permission mode Settings keeps, the
 * agent's own model and sign-in. An agent that is not installed shows how to
 * set it up instead (AgentSetupNote: why, and Install). *More options…*
 * opens the full New agent sheet on this project, for a copy, a model, a
 * first message or another computer.
 */
import { useState } from 'react'
import type { Project } from '@/lib/projects'
import { keys } from '@/lib/appkeys'
import { AgentPicker, agentLabel, startable, useAgentCatalog, useAgentChoice, type SpawnAgent } from './AgentPicker'
import { AgentSetupNote } from './AgentSetup'
import { PlusIcon } from './AppIcons'

export function WorkHere({ project, onStart, onMore, onSetup }: {
  project: Project
  /** Starts the agent in the project's folder; resolves once it started or said why not. */
  onStart: (agent: SpawnAgent) => Promise<void>
  /** The New agent sheet on this project, every option in it. */
  onMore: () => void
  /** Types a command into a new terminal tab (an install, a sign-in). */
  onSetup?: (command: string) => void
}) {
  const catalog = useAgentCatalog()
  const agents = startable(catalog.entries)
  const [agent, setAgent, dflt] = useAgentChoice(agents)
  const [busy, setBusy] = useState(false)
  const entry = catalog.entries.find((e) => e.id === agent)
  // Not installed (or nothing is yet): its setup note in place of a start that fails.
  const missing = catalog.loaded && !!entry && !entry.installed
  const name = agentLabel(agent, catalog.entries)
  const start = () => {
    if (busy || missing) return
    setBusy(true)
    onStart(agent).finally(() => setBusy(false))
  }
  return (
    <div data-work-here className="grid min-w-0 gap-2.5 rounded-[10px] border border-[var(--app-hairline)] p-3">
      <div className="grid min-w-0 grid-cols-[minmax(0,1fr)_minmax(0,190px)] items-end gap-2.5">
        <button
          type="button"
          data-work-here-start
          disabled={busy || missing}
          onClick={start}
          title={`Start ${name} in ${project.name}: a new session that reads and changes the files in ${project.root}`}
          className="flex h-[40px] min-w-0 items-center justify-center gap-2 rounded-[8px] bg-accent px-4 text-[14px] font-semibold text-panel transition-[filter] hover:brightness-110 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60 motion-reduce:transition-none"
        >
          <PlusIcon size={15} />
          <span className="truncate">{busy ? 'Starting…' : 'Start an agent here'}</span>
        </button>
        <AgentPicker value={agent} agents={agents} entries={catalog.entries} onChange={setAgent} dflt={dflt} />
      </div>
      {missing && entry ? (
        <AgentSetupNote entry={entry} onSetup={onSetup} />
      ) : (
        <p className="text-[12.5px] leading-snug text-fg-muted">
          {name} opens in a tab, working in this folder. Tell it what you want done, or ask it where the project stands.
        </p>
      )}
      <button
        type="button"
        data-work-here-more
        onClick={onMore}
        title={`New agent with every option: a separate copy of the project, a model, a first message, another computer (${keys('⇧⌘N')})`}
        className="justify-self-start text-[12.5px] text-fg-muted underline-offset-2 hover:text-fg hover:underline"
      >
        More options…
      </button>
    </div>
  )
}
