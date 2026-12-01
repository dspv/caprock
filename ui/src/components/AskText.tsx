/**
 * A fix's confirm question, naming who gets it (lib/usePRForce Ask): *Ask
 * caprock to fix #977 CI?* on one line, the session's name cut first where
 * the row is narrow and never the words around it; *New agent to fix #977
 * CI?*; or the whole reason a new agent would start instead (*This session
 * was started outside Caprock, …*), which wraps and is never cut. The whole
 * sentence is the hover.
 */
import type { Ask } from '@/lib/usePRForce'

export function AskText({ ask, title, className = '', ...data }: { ask: Ask; title?: string; className?: string } & Record<`data-${string}`, string | undefined>) {
  if (ask.wrap || !ask.name) {
    return <span {...data} title={title} className={`min-w-0 flex-1 text-fg ${ask.wrap ? 'whitespace-normal [overflow-wrap:anywhere]' : 'truncate'} ${className}`}>{ask.lead}</span>
  }
  return (
    <span {...data} title={title} className={`flex min-w-0 flex-1 items-baseline whitespace-nowrap text-fg ${className}`}>
      <span className="shrink-0">{ask.lead}</span>
      <span data-ask-name className="min-w-0 truncate font-medium">{ask.name}</span>
      <span className="shrink-0">{ask.rest}</span>
    </span>
  )
}
